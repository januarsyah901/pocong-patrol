package geocoder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

type Point struct {
	Lat, Lng float64
	Label    string
}

func (p Point) Within(b config.BBox) bool {
	return p.Lat >= b.MinLat && p.Lat <= b.MaxLat && p.Lng >= b.MinLng && p.Lng <= b.MaxLng
}

type Geocoder interface {
	Geocode(context.Context, string) (Point, bool, error)
}

type Nominatim struct {
	cache     *sqlc.Queries
	bbox      config.BBox
	userAgent string
	client    *http.Client
}

var monjaliAlias = regexp.MustCompile(`\bmonjali\b`)
var locationToken = regexp.MustCompile(`[\p{L}\p{N}]+`)

var requestSlot = make(chan struct{}, 1)

// A bare alley number is not a unique address in the pilot area.
var unnamedAlley = regexp.MustCompile(`^(?:(?:depan|dekat|dpn|dkt) )?(?:gang|gg\.?) *(?:[0-9]+[a-z]?|[ivxlcdm]+)?$`)

func NewNominatim(cache *sqlc.Queries, bbox config.BBox, userAgent string) *Nominatim {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "Pocong Patrol (https://github.com/januarsyah901/pocong-patrol)"
	}
	return &Nominatim{cache: cache, bbox: bbox, userAgent: userAgent, client: &http.Client{Timeout: 5 * time.Second}}
}

func (n *Nominatim) Geocode(ctx context.Context, query string) (Point, bool, error) {
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	if query == "" || unnamedAlley.MatchString(query) {
		return Point{}, false, nil
	}
	entry, err := n.cache.LookupGeocode(ctx, query)
	switch {
	case err == nil:
		point := Point{entry.Lat.Float64, entry.Lng.Float64, entry.DisplayName.String}
		return point, entry.Found && point.Within(n.bbox), nil
	case !errors.Is(err, pgx.ErrNoRows):
		return Point{}, false, err
	}
	point, found, err := n.lookup(ctx, query)
	if err != nil {
		return Point{}, false, err
	}
	ttl := 24 * time.Hour
	if found {
		ttl = 30 * 24 * time.Hour
	}
	err = n.cache.UpsertGeocode(ctx, sqlc.UpsertGeocodeParams{
		QueryNorm: query, Found: found,
		Lat:         pgtype.Float8{Float64: point.Lat, Valid: found},
		Lng:         pgtype.Float8{Float64: point.Lng, Valid: found},
		DisplayName: pgtype.Text{String: point.Label, Valid: found},
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().Add(ttl), Valid: true},
	})
	return point, found, err
}

func (n *Nominatim) lookup(ctx context.Context, query string) (Point, bool, error) {
	query = monjaliAlias.ReplaceAllString(query, "monumen jogja kembali")
	tokens := locationToken.FindAllString(query, -1)
	keywords := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		switch token {
		case "depan", "dekat", "dpn", "dkt", "jalan", "jl", "gang", "gg", "km", "kilometer":
			continue
		}
		keywords[token] = struct{}{}
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var best Point
	bestScore := -1
	for _, suffix := range []string{"", ", Depok, Sleman, Yogyakarta", ", Sleman, Daerah Istimewa Yogyakarta"} {
		point, score, err := n.search(ctx, query+suffix, keywords)
		if err != nil {
			return Point{}, false, err
		}
		if score > bestScore {
			best, bestScore = point, score
		}
		if score >= 2*len(keywords)+1 {
			break
		}
	}
	return best, bestScore >= 0, nil
}

func (n *Nominatim) search(ctx context.Context, query string, keywords map[string]struct{}) (Point, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b := n.bbox
	params := url.Values{
		"q": {query}, "viewbox": {fmt.Sprintf("%g,%g,%g,%g", b.MinLng, b.MinLat, b.MaxLng, b.MaxLat)},
		"bounded": {"1"}, "countrycodes": {"id"}, "format": {"jsonv2"}, "limit": {"5"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://nominatim.openstreetmap.org/search?"+params.Encode(), nil)
	if err != nil {
		return Point{}, -1, err
	}
	req.Header.Set("User-Agent", n.userAgent)
	req.Header.Set("Accept-Language", "id")
	select {
	case requestSlot <- struct{}{}:
		time.AfterFunc(time.Second, func() { <-requestSlot })
	case <-ctx.Done():
		return Point{}, -1, ctx.Err()
	}

	response, err := n.client.Do(req)
	if err != nil {
		return Point{}, -1, errors.New("Nominatim request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Point{}, -1, fmt.Errorf("Nominatim returned HTTP %d", response.StatusCode)
	}
	var results []struct {
		Lat  string `json:"lat"`
		Lon  string `json:"lon"`
		Name string `json:"display_name"`
		Type string `json:"addresstype"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&results); err != nil {
		return Point{}, -1, errors.New("invalid Nominatim response")
	}
	var best Point
	bestScore := -1
	for _, result := range results {
		lat, latErr := strconv.ParseFloat(result.Lat, 64)
		lng, lngErr := strconv.ParseFloat(result.Lon, 64)
		point := Point{Lat: lat, Lng: lng, Label: result.Name}
		if latErr != nil || lngErr != nil || !point.Within(b) {
			continue
		}
		// Use the feature name before the administrative address to avoid
		// selecting a different feature on a road with a matching name.
		name, _, _ := strings.Cut(result.Name, ",")
		matches := make(map[string]struct{}, len(keywords))
		for _, token := range locationToken.FindAllString(strings.ToLower(name), -1) {
			if _, ok := keywords[token]; ok {
				matches[token] = struct{}{}
			}
		}
		if len(matches) == 0 {
			continue
		}
		score := 2 * len(matches)
		switch result.Type {
		case "road", "residential", "city", "town", "village", "suburb", "neighbourhood":
		default:
			score++
		}
		if score > bestScore {
			best, bestScore = point, score
		}
	}
	return best, bestScore, nil
}

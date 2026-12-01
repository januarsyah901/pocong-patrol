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
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b := n.bbox
	params := url.Values{
		"q": {query}, "viewbox": {fmt.Sprintf("%g,%g,%g,%g", b.MinLng, b.MinLat, b.MaxLng, b.MaxLat)},
		"bounded": {"1"}, "countrycodes": {"id"}, "format": {"jsonv2"}, "limit": {"1"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://nominatim.openstreetmap.org/search?"+params.Encode(), nil)
	if err != nil {
		return Point{}, false, err
	}
	req.Header.Set("User-Agent", n.userAgent)
	req.Header.Set("Accept-Language", "id")
	select {
	case requestSlot <- struct{}{}:
		time.AfterFunc(time.Second, func() { <-requestSlot })
	case <-ctx.Done():
		return Point{}, false, ctx.Err()
	}

	response, err := n.client.Do(req)
	if err != nil {
		return Point{}, false, errors.New("Nominatim request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Point{}, false, fmt.Errorf("Nominatim returned HTTP %d", response.StatusCode)
	}
	var results []struct {
		Lat  string `json:"lat"`
		Lon  string `json:"lon"`
		Name string `json:"display_name"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&results); err != nil {
		return Point{}, false, errors.New("invalid Nominatim response")
	}
	if len(results) == 0 {
		return Point{}, false, nil
	}
	lat, latErr := strconv.ParseFloat(results[0].Lat, 64)
	lng, lngErr := strconv.ParseFloat(results[0].Lon, 64)
	if latErr != nil || lngErr != nil {
		return Point{}, false, errors.New("invalid Nominatim coordinates")
	}
	point := Point{Lat: lat, Lng: lng, Label: results[0].Name}
	return point, point.Within(b), nil
}

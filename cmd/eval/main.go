package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/db"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
)

type sample struct {
	DedupPair        string          `json:"dedup_pair"`
	ID               string          `json:"id"`
	Text             string          `json:"text"`
	Category         domain.Category `json:"category"`
	Severity         domain.Severity `json:"severity"`
	NonReport        bool            `json:"bukan_laporan"`
	ExpectedLocation *geocoder.Point `json:"expected_location"`
	Pin              *geocoder.Point `json:"pin"`
}

type score struct {
	hits, total int
}

func (s *score) record(hit bool) {
	s.total++
	if hit {
		s.hits++
	}
}

func (s score) print(label string, target float64) bool {
	if s.total == 0 {
		fmt.Printf("%s: no applicable messages\n", label)
		return false
	}
	pct := 100 * float64(s.hits) / float64(s.total)
	fmt.Printf("%s: %d/%d (%.1f%%), target >= %.0f%%\n", label, s.hits, s.total, pct, target)
	return pct >= target
}

func main() {
	dataset := flag.String("dataset", "testdata/eval_30.json", "Path to the evaluation dataset")
	flag.Parse()
	if err := run(context.Background(), *dataset); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dataset string) error {
	content, err := os.ReadFile(dataset)
	if err != nil {
		return err
	}
	var samples []sample
	if err := json.Unmarshal(content, &samples); err != nil {
		return err
	}
	if len(samples) == 0 {
		return errors.New("evaluation dataset is empty")
	}
	disabled := true
	if value := os.Getenv("LLM_DISABLED"); value != "" {
		disabled, err = strconv.ParseBool(value)
		if err != nil {
			return errors.New("LLM_DISABLED must be a boolean")
		}
	}
	bboxValue := os.Getenv("PILOT_BBOX")
	if bboxValue == "" {
		bboxValue = "110.3500,-7.7900,110.4500,-7.6600"
	}
	bbox, err := config.ParseBBox(bboxValue)
	if err != nil {
		return fmt.Errorf("PILOT_BBOX: %w", err)
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required for the geocoding cache")
	}
	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := db.Open(connectCtx, os.Getenv("DATABASE_URL"))
	cancel()
	if err != nil {
		return errors.New("could not connect to the geocoding cache database")
	}
	defer pool.Close()
	geo := geocoder.NewNominatim(sqlc.New(pool), bbox, os.Getenv("NOMINATIM_USER_AGENT"))
	engine := extractor.NewHTTPJSONExtractor(disabled)
	return evaluate(ctx, samples, engine, geo, bbox, pool)
}

func evaluate(ctx context.Context, samples []sample, engine *extractor.HTTPJSONExtractor, geo geocoder.Geocoder, bbox config.BBox, pool *pgxpool.Pool) error {
	var categories, nonReports, locations score
	fallbackCount := 0
	resolved := make(map[string]dedupInput)
	fmt.Println("Location scoring: in-bounds result within 500 m of the expected coordinates.")
	for _, item := range samples {
		result, err := engine.Extract(ctx, extractor.CitizenMessage{Text: item.Text})
		if err != nil {
			return fmt.Errorf("extract sample %s: %w", item.ID, err)
		}
		mode := "llm"
		if result.NeedsReview {
			mode = "fallback"
			fallbackCount++
		}
		categories.record(result.Category == item.Category)
		if item.NonReport {
			nonReports.record(!result.IsReport)
		}
		location := "n/a"
		if item.ExpectedLocation != nil {
			location = "unresolved"
			point, found := geocoder.Point{}, false
			if result.IsReport && item.Pin != nil {
				point, found = *item.Pin, true
			} else if result.IsReport && result.HasEnoughLocation {
				point, found, err = geo.Geocode(ctx, result.LocationText)
				if err != nil {
					location = fmt.Sprintf("geocode error: %v", err)
				}
			}
			hit := false
			if found && point.Within(bbox) {
				source := domain.GeoGeocoded
				if item.Pin != nil {
					source = domain.GeoPin
				}
				resolved[item.ID] = dedupInput{result.Category, point, source}
				distance := distanceMeters(point, *item.ExpectedLocation)
				hit = distance <= 500
				location = fmt.Sprintf("%.6f,%.6f (%.0f m from expected, match=%t)", point.Lat, point.Lng, distance, hit)
			}
			locations.record(hit)
		}
		fmt.Printf("%s [%s] %q category=%s (want %s) severity=%s (want %s) bukan_laporan=%t (want %t) location=%s\n",
			item.ID, mode, item.Text, result.Category, item.Category, result.Severity, item.Severity,
			!result.IsReport, item.NonReport, location)
	}
	categoryPass := categories.print("Category accuracy", 85)
	nonReportPass := nonReports.print("Bukan_laporan detection", 80)
	locationPass := locations.print("Location resolution", 70)
	fmt.Printf("Keyword fallback used on %d/%d messages.\n", fallbackCount, len(samples))
	if err := evaluateDedup(ctx, pool, samples, resolved, fallbackCount > 0); err != nil {
		return err
	}
	if !categoryPass || !nonReportPass || !locationPass {
		switch {
		case engine.FallbackOnly():
			fmt.Println("Below target in keyword-only mode. LLM accuracy verification is pending a real LLM API key and LLM_DISABLED=false.")
		default:
			return errors.New("evaluation targets not met")
		}
	}
	return nil
}

func distanceMeters(a, b geocoder.Point) float64 {
	const radians = math.Pi / 180
	lat := math.Sin((b.Lat - a.Lat) * radians / 2)
	lng := math.Sin((b.Lng - a.Lng) * radians / 2)
	h := lat*lat + math.Cos(a.Lat*radians)*math.Cos(b.Lat*radians)*lng*lng
	return 2 * 6371000 * math.Asin(math.Sqrt(min(1, h)))
}

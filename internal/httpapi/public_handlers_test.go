package httpapi

import (
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

const testPhoto = "550e8400-e29b-41d4-a716-446655440000.jpg"

func publicRequest(t *testing.T, router http.Handler, path string, code int, output any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != code {
		t.Fatalf("GET %s: got %d, want %d: %s", path, rec.Code, code, rec.Body)
	}
	for _, forbidden := range []string{"phone", "phone_hash", "reporter_id", "wamid", "raw_text", "private-test-value"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Fatalf("GET %s: contains %q", path, forbidden)
		}
	}
	if output != nil {
		if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Fatalf("GET %s: content type %q", path, got)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), output); err != nil {
			t.Fatal(err)
		}
	}
	return rec
}

func TestPublicInvalidParameters(t *testing.T) {
	router := chi.NewRouter()
	mountPublicRoutes(router, nil, t.TempDir())
	for _, path := range []string{
		"/api/issues?bbox=1,2,3", "/api/issues?bbox=10,0,9,1",
		"/api/issues?bbox=NaN,0,9,1", "/api/issues?bbox=0,-91,9,1",
		"/api/issues?bbox=0,0,181,1", "/api/heatmap?bbox=0,0,9,0",
		"/api/issues?category=unknown", "/api/issues?status=baru,invalid",
		"/api/issues?severity=", "/api/issues?limit=501", "/api/issues?offset=-1",
	} {
		var body struct{ Error errorDetail }
		publicRequest(t, router, path, http.StatusBadRequest, &body)
		if body.Error.Code != "INVALID_PARAMETER" {
			t.Fatalf("GET %s: wrong error code %q", path, body.Error.Code)
		}
	}
}

func TestPublicUploads(t *testing.T) {
	dir := t.TempDir()
	router := chi.NewRouter()
	mountPublicRoutes(router, nil, dir)
	file, err := os.Create(filepath.Join(dir, testPhoto))
	if err != nil {
		t.Fatal(err)
	}
	err = jpeg.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("write fixture: %v, close: %v", err, closeErr)
	}
	link := "00000000-0000-0000-0000-000000000000.jpg"
	if err := os.Symlink(filepath.Join(dir, testPhoto), filepath.Join(dir, link)); err != nil {
		t.Fatal(err)
	}
	rec := publicRequest(t, router, "/uploads/"+testPhoto, http.StatusOK, nil)
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Cache-Control") != "public, max-age=86400" ||
		rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("unexpected headers: %v", rec.Header())
	}
	for _, path := range []string{
		"/uploads/../.env", "/uploads/%2e%2e%2f" + testPhoto, "/uploads/nested/" + testPhoto,
		"/uploads/evil.exe", "/uploads/" + link, "/uploads/11111111-1111-1111-1111-111111111111.jpg",
	} {
		publicRequest(t, router, path, http.StatusNotFound, nil)
	}
}

// Run with POCONG_TEST_DB_URL pointed at PostGIS. The test rolls back its schema and fixtures.
func TestPublicAPIContract(t *testing.T) {
	url := os.Getenv("POCONG_TEST_DB_URL")
	if url == "" {
		t.Skip("set POCONG_TEST_DB_URL to run the public PostGIS contract test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("connect to POCONG_TEST_DB_URL failed")
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	exec := func(query string) {
		t.Helper()
		if _, err := tx.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA phase7_test; SET LOCAL search_path = phase7_test, public")
	migration, err := os.ReadFile("../db/migrations/001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	exec(`
		INSERT INTO issues (ticket_code, category, severity, status, centroid, centroid_source,
		    report_count, summary, location_label, created_at, resolved_at)
		VALUES
		    ('PP-2222', 'lampu_jalan', 'rendah', 'baru', 'SRID=4326;POINT(110 -7)', 'pin', 1, 'Lampu mati', 'Sleman', '2026-01-01T07:00:00+07', NULL),
		    ('PP-2223', 'jalan_rusak', 'tinggi', 'diproses', 'SRID=4326;POINT(111 -8)', 'pin', 4, 'Jalan rusak', 'Sleman', '2026-01-02T00:00:00Z', NULL),
		    ('PP-2224', 'drainase', 'sedang', 'selesai', 'SRID=4326;POINT(112 -9)', 'pin', 2, 'Saluran tersumbat', 'Sleman', '2026-01-03T00:00:00Z', '2026-01-03T03:00:00Z');
		INSERT INTO reporters (phone_hash) VALUES (repeat('a', 64));
		INSERT INTO reports (issue_id, reporter_id, wamid, raw_text, geo_source, photo_url, confidence)
		    SELECT issues.id, reporters.id, media.id, 'private-test-value', 'pin', media.url, 1
		    FROM issues CROSS JOIN reporters CROSS JOIN (VALUES
		        ('private-test-value-a', '/uploads/` + testPhoto + `'),
		        ('private-test-value-b', '/uploads/../.env'),
		        ('private-test-value-c', 'https://example.invalid/evil.jpg')
		    ) AS media(id, url) WHERE issues.ticket_code = 'PP-2222';
		INSERT INTO status_events (issue_id, to_status, actor, note)
		    SELECT id, 'baru', 'private-test-value', 'Laporan masuk' FROM issues WHERE ticket_code = 'PP-2222';`)
	router := chi.NewRouter()
	mountPublicRoutes(router, sqlc.New(tx), t.TempDir())

	for _, tc := range []struct {
		query string
		total int
		codes string
	}{
		{"", 3, "PP-2224,PP-2223,PP-2222"},
		{"?category=lampu_jalan,jalan_rusak", 2, "PP-2223,PP-2222"},
		{"?status=diproses", 1, "PP-2223"},
		{"?severity=sedang,tinggi", 2, "PP-2224,PP-2223"},
		{"?bbox=109,-8,110.5,-6", 1, "PP-2222"},
		{"?bbox=109,-8,110.5,-6&category=drainase", 0, ""},
		{"?limit=1&offset=1", 3, "PP-2223"},
		{"?offset=100", 3, ""},
	} {
		var body struct {
			Items []publicIssue
			Total int
		}
		publicRequest(t, router, "/api/issues"+tc.query, http.StatusOK, &body)
		codes := make([]string, 0, len(body.Items))
		for _, issue := range body.Items {
			codes = append(codes, issue.TicketCode)
		}
		if body.Items == nil || body.Total != tc.total || strings.Join(codes, ",") != tc.codes {
			t.Fatalf("query %q: total %d, codes %v", tc.query, body.Total, codes)
		}
	}

	var detail struct {
		publicIssue
		Photos   []string
		Timeline []publicTimelineEvent
	}
	rec := publicRequest(t, router, "/api/issues/PP-2222", http.StatusOK, &detail)
	if detail.TicketCode != "PP-2222" || len(detail.Photos) != 1 ||
		detail.Photos[0] != "/uploads/"+testPhoto || detail.PhotoURL == nil || *detail.PhotoURL != detail.Photos[0] ||
		len(detail.Timeline) != 1 || detail.Timeline[0].ToStatus != "baru" ||
		detail.Timeline[0].Note == nil || *detail.Timeline[0].Note != "Laporan masuk" ||
		!strings.Contains(rec.Body.String(), "2026-01-01T00:00:00Z") {
		t.Fatalf("unexpected detail: %s", rec.Body)
	}
	byID := publicRequest(t, router, "/api/issues/"+detail.ID, http.StatusOK, nil)
	if byID.Body.String() != rec.Body.String() {
		t.Fatal("UUID lookup differs from ticket lookup")
	}
	publicRequest(t, router, "/api/issues/PP-ZZZZ", http.StatusNotFound, nil)

	for _, tc := range []struct {
		query string
		want  map[float64]float64
	}{
		{"", map[float64]float64{1: 0.15, 14: 1}},
		{"?category=lampu_jalan&bbox=109,-8,110.5,-6", map[float64]float64{1: 1}},
		{"?status=selesai", map[float64]float64{4: 1}},
	} {
		var body struct{ Points []publicHeatPoint }
		publicRequest(t, router, "/api/heatmap"+tc.query, http.StatusOK, &body)
		got := make(map[float64]float64)
		for _, point := range body.Points {
			got[point.RawWeight] = point.Weight
		}
		if len(body.Points) != len(tc.want) {
			t.Fatalf("heatmap %q: got %v, want %v", tc.query, got, tc.want)
		}
		for raw, weight := range tc.want {
			if got[raw] != weight {
				t.Fatalf("heatmap %q: got %v, want %v", tc.query, got, tc.want)
			}
		}
	}
	var stats struct {
		Total      int            `json:"total_issues"`
		ByStatus   map[string]int `json:"by_status"`
		ByCategory map[string]int `json:"by_category"`
		Average    float64        `json:"avg_resolution_hours"`
	}
	publicRequest(t, router, "/api/stats", http.StatusOK, &stats)
	if stats.Total != 3 || stats.ByStatus["selesai"] != 1 || len(stats.ByStatus) != 6 ||
		stats.ByCategory["lampu_jalan"] != 1 || len(stats.ByCategory) != 4 || stats.Average != 3 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

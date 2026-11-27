package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

func adminRequest(t *testing.T, router http.Handler, method, path, body, token string, cookie *http.Cookie, want int, output any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/admin"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	if output != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), output); err != nil {
			t.Fatal(err)
		}
	}
	return rec
}

func TestAdminRequiresAuthentication(t *testing.T) {
	router := chi.NewRouter()
	mountAdminRoutes(router, &adminAuth{secret: "contract-secret"}, adminHandler{})
	for _, tc := range []struct{ method, path, token string }{
		{http.MethodGet, "/issues", ""},
		{http.MethodGet, "/issues/PP-2222", "not-a-jwt"},
		{http.MethodPatch, "/issues/PP-2222/status", ""},
	} {
		adminRequest(t, router, tc.method, tc.path, "", tc.token, nil, http.StatusUnauthorized, nil)
	}
}

// POCONG_TEST_DB_URL points at PostGIS. The outer transaction rolls back the schema and fixtures.
func TestAdminAPIContract(t *testing.T) {
	url := os.Getenv("POCONG_TEST_DB_URL")
	if url == "" {
		t.Skip("set POCONG_TEST_DB_URL to run the admin PostGIS contract test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA phase8_test; SET LOCAL search_path = phase8_test, public")
	migration, err := os.ReadFile("../db/migrations/001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	hash, err := crypto.HashPassword("contract-password")
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO admins (username, password_hash) VALUES ('tester', $1)", string(hash))
	exec(`
		INSERT INTO issues (ticket_code, category, severity, status, centroid, centroid_source,
		    report_count, summary, location_label, needs_review, created_at)
		VALUES
		    ('PP-2222', 'lampu_jalan', 'sedang', 'terverifikasi', 'SRID=4326;POINT(110 -7)', 'pin', 2, 'Lampu mati', 'Sleman', true, now() - interval '2 hours'),
		    ('PP-2223', 'drainase', 'tinggi', 'baru', 'SRID=4326;POINT(111 -8)', 'pin', 1, 'Saluran buntu', 'Sleman', false, now() - interval '1 hour');
		INSERT INTO reporters (phone_hash) VALUES (repeat('a', 64));
		INSERT INTO reports (issue_id, reporter_id, wamid, raw_text, geom, geo_source, photo_url, confidence, needs_review, created_at)
		    SELECT issues.id, reporters.id, media.id, 'private-test-value', media.geom::geography, 'pin', media.url, 0.75, true, media.created_at
		    FROM issues CROSS JOIN reporters CROSS JOIN (VALUES
		        ('private-test-value-a', '/uploads/` + testPhoto + `', NULL, now() - interval '2 hours'),
		        ('private-test-value-b', '/uploads/11111111-1111-1111-1111-111111111111.png', 'SRID=4326;POINT(110 -7)', now() - interval '1 hour')
		    ) AS media(id, url, geom, created_at) WHERE issues.ticket_code = 'PP-2222';
		INSERT INTO status_events (issue_id, to_status, actor)
		    SELECT id, status, 'system:intake' FROM issues;`)
	queries := sqlc.New(tx)
	router := chi.NewRouter()
	mountPublicRoutes(router, queries, t.TempDir())
	mountAdminRoutes(router, &adminAuth{queries: queries, secret: "contract-secret"}, adminHandler{queries: queries, db: tx})

	const bad = `{"username":"tester","password":"incorrect"}`
	const good = `{"username":"tester","password":"contract-password"}`
	for range 4 {
		adminRequest(t, router, http.MethodPost, "/login", bad, "", nil, http.StatusUnauthorized, nil)
	}
	var loggedIn struct {
		Token     string
		Username  string
		ExpiresAt time.Time `json:"expires_at"`
	}
	login := adminRequest(t, router, http.MethodPost, "/login", good, "", nil, http.StatusOK, &loggedIn)
	cookies := login.Result().Cookies()
	if loggedIn.Token == "" || loggedIn.Username != "tester" || time.Until(loggedIn.ExpiresAt) < 119*time.Minute ||
		len(cookies) != 1 || cookies[0].Name != adminCookie || cookies[0].Value != loggedIn.Token ||
		!cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid login response or session cookie")
	}

	for _, tc := range []struct {
		query, first string
		total        int
	}{
		{"", "PP-2223", 2},
		{"?sort=reports_desc", "PP-2222", 2},
		{"?sort=oldest", "PP-2222", 2},
		{"?sort=newest", "PP-2223", 2},
		{"?sort=needs_review", "PP-2222", 2},
		{"?category=lampu_jalan&status=terverifikasi&severity=sedang&needs_review=true", "PP-2222", 1},
		{"?needs_review=false", "PP-2223", 1},
		{"?limit=1&offset=1", "PP-2222", 2},
	} {
		var list struct {
			Items []adminListItem
			Total int
		}
		adminRequest(t, router, http.MethodGet, "/issues"+tc.query, "", "", cookies[0], http.StatusOK, &list)
		if list.Total != tc.total || len(list.Items) == 0 || list.Items[0].TicketCode != tc.first {
			t.Fatalf("unexpected triage list for query %q", tc.query)
		}
		if item := list.Items[0]; item.TicketCode == "PP-2222" &&
			(!item.NeedsReview || item.AgeHours < 1.99 || item.LatestPhotoURL == nil ||
				*item.LatestPhotoURL != "/uploads/11111111-1111-1111-1111-111111111111.png") {
			t.Fatal("triage metadata is missing or stale")
		}
	}

	var issue adminDetail
	adminRequest(t, router, http.MethodGet, "/issues/PP-2222", "", loggedIn.Token, nil, http.StatusOK, &issue)
	if !issue.NeedsReview || len(issue.Reports) != 2 || len(issue.Photos) != 2 || len(issue.StatusEvents) != 1 ||
		issue.Reports[0].RawText == nil || *issue.Reports[0].RawText != "private-test-value" || issue.Reports[0].Lat != nil ||
		issue.Reports[1].Lng == nil || *issue.Reports[1].Lng != 110 || issue.Reports[1].Confidence != 0.75 {
		t.Fatal("admin issue detail is incomplete")
	}

	const patch = `{"status":"diproses","note":"Tim teknisi dijadwalkan","clear_needs_review":true}`
	adminRequest(t, router, http.MethodPatch, "/issues/PP-2223/status", patch, loggedIn.Token, nil, http.StatusConflict, nil)
	var unchanged adminDetail
	adminRequest(t, router, http.MethodGet, "/issues/PP-2223", "", loggedIn.Token, nil, http.StatusOK, &unchanged)
	if unchanged.Status != "baru" || len(unchanged.StatusEvents) != 1 {
		t.Fatal("invalid transition changed the issue or audit trail")
	}
	statusPath := "/issues/" + issue.ID + "/status"
	adminRequest(t, router, http.MethodPatch, statusPath, `{"status":"invalid"}`, loggedIn.Token, nil, http.StatusBadRequest, nil)
	adminRequest(t, router, http.MethodPatch, statusPath, patch, loggedIn.Token, nil, http.StatusOK, &issue)
	if issue.Status != "diproses" || issue.NeedsReview || !issue.Reports[0].NeedsReview || len(issue.StatusEvents) != 2 {
		t.Fatal("status, review flag, or audit length are incorrect after patch")
	}
	event := issue.StatusEvents[1]
	if event.FromStatus == nil || *event.FromStatus != "terverifikasi" || event.ToStatus != "diproses" ||
		event.ID == "" || event.Actor != "admin:tester" || event.Note == nil || *event.Note != "Tim teknisi dijadwalkan" || event.CreatedAt.IsZero() {
		t.Fatalf("incorrect audit event: %+v", event)
	}
	var public struct{ Items []publicIssue }
	publicRequest(t, router, "/api/issues?status=diproses", http.StatusOK, &public)
	if len(public.Items) != 1 || public.Items[0].ID != issue.ID || public.Items[0].Status != "diproses" {
		t.Fatal("public map did not reflect the patched status")
	}
	adminRequest(t, router, http.MethodPatch, statusPath, `{"status":"selesai"}`, "", cookies[0], http.StatusOK, &issue)
	if issue.ResolvedAt == nil {
		t.Fatal("completion did not set resolved_at")
	}
	adminRequest(t, router, http.MethodPatch, statusPath, `{"status":"dibuka_kembali"}`, "", cookies[0], http.StatusOK, &issue)
	if issue.ResolvedAt != nil {
		t.Fatal("reopening did not clear resolved_at")
	}
	logout := adminRequest(t, router, http.MethodPost, "/logout", "", "", cookies[0], http.StatusNoContent, nil)
	if cleared := logout.Result().Cookies(); len(cleared) != 1 || cleared[0].Name != adminCookie || cleared[0].MaxAge >= 0 {
		t.Fatal("logout did not clear the session cookie")
	}
	for range 5 {
		adminRequest(t, router, http.MethodPost, "/login", bad, "", nil, http.StatusUnauthorized, nil)
	}
	adminRequest(t, router, http.MethodPost, "/login", good, "", nil, http.StatusTooManyRequests, nil)
}

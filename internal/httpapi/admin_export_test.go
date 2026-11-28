package httpapi

import (
	"context"
	"encoding/csv"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

func TestAdminExportRequiresAuthentication(t *testing.T) {
	router := chi.NewRouter()
	mountAdminRoutes(router, &adminAuth{}, adminHandler{})
	adminRequest(t, router, http.MethodGet, "/export.csv", "", "", nil, http.StatusUnauthorized, nil)
}

func TestAdminExportContract(t *testing.T) {
	url := os.Getenv("POCONG_TEST_DB_URL")
	if url == "" {
		t.Skip("set POCONG_TEST_DB_URL to run the CSV PostGIS contract test")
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
	exec("CREATE SCHEMA phase10_export_test; SET LOCAL search_path = phase10_export_test, public")
	migration, err := os.ReadFile("../db/migrations/001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	exec(`
		INSERT INTO issues (ticket_code, category, severity, status, centroid, centroid_source,
		    report_count, summary, location_label, needs_review, created_at, resolved_at)
		VALUES
		    ('PP-2222', 'lampu_jalan', 'sedang', 'selesai', 'SRID=4326;POINT(110 -7)', 'pin',
		        2, E'Lampu, "mati"\nJalan gelap', 'Sleman', true, '2026-11-25T00:00:00Z', '2026-11-26T00:00:00Z'),
		    ('PP-2223', 'lampu_jalan', 'sedang', 'selesai', 'SRID=4326;POINT(110 -7)', 'pin',
		        1, 'Lampu mati +62 812-3456-7890', 'Andi', true, '2026-11-24T00:00:00Z', '2026-11-26T00:00:00Z'),
		    ('PP-2224', 'drainase', 'tinggi', 'baru', 'SRID=4326;POINT(111 -8)', 'pin',
		        1, 'Saluran buntu', 'Sleman', false, '2026-11-27T00:00:00Z', NULL);
		INSERT INTO reporters (id, phone_hash) VALUES ('d1ed04a1-0fa1-4714-b816-671cfe5fb548', repeat('a', 64));
		INSERT INTO reports (issue_id, reporter_id, wamid, raw_text, geo_source, confidence)
		    SELECT id, 'd1ed04a1-0fa1-4714-b816-671cfe5fb548', 'wamid.private-fixture', 'raw-private-fixture', 'pin', 0.75
		    FROM issues WHERE ticket_code = 'PP-2222';`)
	const secret = "export-contract-secret"
	token, err := crypto.SignJWT("tester", secret)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	mountAdminRoutes(router, &adminAuth{secret: secret}, adminHandler{queries: sqlc.New(tx), exportDB: tx})
	const query = "?category=lampu_jalan&status=selesai&severity=sedang&needs_review=true&sort=oldest"
	response := adminRequest(t, router, http.MethodGet, "/export.csv"+query, "", token, nil, http.StatusOK, nil)
	if response.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		response.Header().Get("Content-Disposition") != `attachment; filename="pocong-patrol-issues.csv"` {
		t.Fatal("incorrect download headers")
	}
	body := response.Body.String()
	for _, value := range []string{
		"phone", "phone_hash", "reporter_id", "wamid", "raw_text", "raw-private-fixture",
		"d1ed04a1-0fa1-4714-b816-671cfe5fb548", strings.Repeat("a", 64), "812", "Andi",
	} {
		if strings.Contains(body, value) {
			t.Errorf("CSV leaked fixture identifier %q", value)
		}
	}
	const header = "ticket_code,category,severity,status,report_count,summary,location_label,lat,lng,needs_review,created_at,resolved_at\r\n"
	if !strings.HasPrefix(body, header) || strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatal("incorrect CSV headers or line endings")
	}
	records, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var list struct{ Items []adminListItem }
	adminRequest(t, router, http.MethodGet, "/issues"+query, "", token, nil, http.StatusOK, &list)
	if len(records) != 3 || len(list.Items) != 2 ||
		records[1][0] != list.Items[0].TicketCode || records[2][0] != list.Items[1].TicketCode {
		t.Fatal("CSV and list differ in filtered rows or ordering")
	}
	want := []string{"PP-2222", "lampu_jalan", "sedang", "selesai", "2", "Lampu, \"mati\"\nJalan gelap",
		"Sleman", "-7", "110", "true", "2026-11-25T00:00:00Z", "2026-11-26T00:00:00Z"}
	if !slices.Equal(records[2], want) || records[1][5] != "[disunting]" || records[1][6] != "[disunting]" {
		t.Fatalf("unexpected CSV records: %q", records)
	}

	page := adminRequest(t, router, http.MethodGet, "/export.csv"+query+"&limit=1&offset=1", "", token, nil, http.StatusOK, nil)
	if !strings.Contains(page.Body.String(), "PP-2222") || strings.Contains(page.Body.String(), "PP-2223") {
		t.Fatal("CSV did not apply explicit pagination")
	}
	adminRequest(t, router, http.MethodGet, "/export.csv?needs_review=no", "", token, nil, http.StatusBadRequest, nil)
}

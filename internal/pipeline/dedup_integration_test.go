package pipeline

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
)

// POCONG_TEST_DB_URL must point to a PostGIS database (the Compose DB works).
// Each case applies the migration in a private schema and rolls back all writes.
func TestDedupPostGIS(t *testing.T) {
	url := os.Getenv("POCONG_TEST_DB_URL")
	if url == "" {
		t.Skip("set POCONG_TEST_DB_URL to run the PostGIS dedup integration tests")
	}
	migration, err := os.ReadFile("../db/migrations/001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	replyMigration, err := os.ReadFile("../db/migrations/002_report_reply.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	type fixture struct {
		ctx  context.Context
		tx   pgx.Tx
		q    *sqlc.Queries
		a, b pgtype.UUID
	}
	run := func(name string, test func(*testing.T, fixture)) {
		t.Run(name, func(t *testing.T) {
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
			if _, err := tx.Exec(ctx, "CREATE SCHEMA phase6_test; SET LOCAL search_path = phase6_test, public"); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, string(migration)+"\n"+string(replyMigration)); err != nil {
				t.Fatal(err)
			}
			f := fixture{ctx: ctx, tx: tx, q: sqlc.New(tx)}
			for i, id := range []*pgtype.UUID{&f.a, &f.b} {
				if err := tx.QueryRow(ctx, "INSERT INTO reporters (phone_hash) VALUES (repeat($1, 64)) RETURNING id", []string{"a", "b"}[i]).Scan(id); err != nil {
					t.Fatal(err)
				}
			}
			test(t, f)
		})
	}
	point := geocoder.Point{Lat: -7.71, Lng: 110.41}
	east := func(m float64) geocoder.Point {
		return geocoder.Point{Lat: point.Lat, Lng: point.Lng + m/110320}
	}
	record := func(t *testing.T, f fixture, wamid string, reporter pgtype.UUID, category domain.Category, severity domain.Severity, p geocoder.Point, source domain.GeoSource) ReportReceipt {
		t.Helper()
		r, err := (DedupEngine{}).Record(f.ctx, f.q, sqlc.Job{Wamid: wamid, ReporterID: reporter},
			extractor.Extraction{Category: category, Severity: severity}, "", p, source, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	lamp := domain.CategoryLampuJalan
	medium := domain.SeveritySedang
	run("merge verify repeat separation severity and centroid", func(t *testing.T, f fixture) {
		a := record(t, f, "a", f.a, lamp, medium, point, domain.GeoGeocoded)
		b := record(t, f, "b", f.b, lamp, domain.SeverityTinggi, east(29.9), domain.GeoPin)
		c := record(t, f, "c", f.a, lamp, medium, east(10), domain.GeoGeocoded)
		d := record(t, f, "d", f.a, domain.CategoryJalanRusak, medium, east(29.9), domain.GeoPin)
		if a.Merged || a.ReportCount != 1 || !b.Merged || b.TicketCode != a.TicketCode || b.ReportCount != 2 || c != b || d.Merged || d.TicketCode == a.TicketCode {
			t.Fatalf("unexpected receipts: A=%+v B=%+v C=%+v D=%+v", a, b, c, d)
		}
		var status, severity, source string
		var lng float64
		var count, reports, events int
		err := f.tx.QueryRow(f.ctx, `SELECT status, severity, centroid_source, ST_X(centroid::geometry), report_count,
			(SELECT count(*) FROM reports WHERE issue_id = issues.id),
			(SELECT count(*) FROM status_events WHERE issue_id = issues.id AND (from_status, to_status, actor) = ('baru', 'terverifikasi', 'system:auto_verify'))
			FROM issues WHERE ticket_code = $1`, a.TicketCode).Scan(&status, &severity, &source, &lng, &count, &reports, &events)
		if err != nil || status != "terverifikasi" || severity != "tinggi" || source != "pin" || lng != east(29.9).Lng || count != 2 || reports != 3 || events != 1 {
			t.Fatalf("status=%s severity=%s source=%s lng=%f count=%d reports=%d events=%d err=%v", status, severity, source, lng, count, reports, events, err)
		}
	})
	run("nearest of two", func(t *testing.T, f fixture) {
		a := record(t, f, "a", f.a, lamp, medium, point, domain.GeoPin)
		b := record(t, f, "b", f.a, lamp, medium, east(40), domain.GeoPin)
		c := record(t, f, "c", f.b, lamp, medium, east(26), domain.GeoPin)
		if a.Merged || b.Merged || !c.Merged || c.TicketCode != b.TicketCode {
			t.Fatalf("unexpected receipts: A=%+v B=%+v C=%+v", a, b, c)
		}
	})
	run("regression cutoff", func(t *testing.T, f fixture) {
		for _, item := range []struct {
			age    string
			reopen bool
		}{{"3 days", true}, {"7 days", false}, {"8 days", false}} {
			a := record(t, f, item.age+"-a", f.a, lamp, medium, point, domain.GeoPin)
			if a.Merged {
				t.Fatal("expected fresh issue")
			}
			if _, err := f.tx.Exec(f.ctx, "UPDATE issues SET status='selesai', resolved_at=now()-$2::text::interval WHERE ticket_code=$1", a.TicketCode, item.age); err != nil {
				t.Fatal(err)
			}
			b := record(t, f, item.age+"-b", f.b, lamp, medium, point, domain.GeoPin)
			if b.Merged != item.reopen || (a.TicketCode == b.TicketCode) != item.reopen {
				t.Fatalf("age %s: unexpected receipt %+v", item.age, b)
			}
			var status string
			var resolved bool
			var events int
			if err := f.tx.QueryRow(f.ctx, `SELECT status, resolved_at IS NOT NULL,
				(SELECT count(*) FROM status_events WHERE issue_id=issues.id AND (from_status,to_status,actor)=('selesai','dibuka_kembali','system:regression'))
				FROM issues WHERE ticket_code=$1`, a.TicketCode).Scan(&status, &resolved, &events); err != nil {
				t.Fatal(err)
			}
			if item.reopen && (status != "dibuka_kembali" || resolved || events != 1) || !item.reopen && (status != "selesai" || !resolved || events != 0) {
				t.Fatalf("age %s: status=%s resolved=%t events=%d", item.age, status, resolved, events)
			}
			if _, err := f.tx.Exec(f.ctx, "UPDATE issues SET status='ditolak' WHERE ticket_code=$1", b.TicketCode); err != nil {
				t.Fatal(err)
			}
		}
	})
	run("GiST query under 50 ms", func(t *testing.T, f fixture) {
		if _, err := f.tx.Exec(f.ctx, `INSERT INTO issues (ticket_code, category, severity, centroid, centroid_source, summary, location_label)
			SELECT 'PP-2' || substr(alphabet, 1+i/31/31, 1) || substr(alphabet, 1+i/31%31, 1) || substr(alphabet, 1+i%31, 1),
				'lampu_jalan', 'sedang', ST_SetSRID(ST_MakePoint(110.15+i%100*0.001, -7.79+i/100*0.001),4326)::geography,
				'pin', '', ''
			FROM generate_series(0,9999) i CROSS JOIN (VALUES ('23456789ABCDEFGHJKMNPQRSTUVWXYZ')) AS chars(alphabet);
			ANALYZE issues`); err != nil {
			t.Fatal(err)
		}
		a := record(t, f, "a", f.a, lamp, medium, point, domain.GeoPin)
		query := &dedupQueryCapture{DBTX: f.tx}
		candidate, err := sqlc.New(query).FindDedupCandidate(f.ctx, sqlc.FindDedupCandidateParams{Category: string(lamp), Lng: point.Lng, Lat: point.Lat})
		if err != nil || candidate.TicketCode != a.TicketCode {
			t.Fatalf("candidate=%+v err=%v", candidate, err)
		}
		var plan []byte
		if err := f.tx.QueryRow(f.ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+query.statement, query.args...).Scan(&plan); err != nil {
			t.Fatal(err)
		}
		checkDedupPlan(t, plan)
	})
}

type dedupQueryCapture struct {
	sqlc.DBTX
	statement string
	args      []any
}

func (q *dedupQueryCapture) QueryRow(ctx context.Context, statement string, args ...any) pgx.Row {
	q.statement, q.args = statement, args
	return q.DBTX.QueryRow(ctx, statement, args...)
}

func checkDedupPlan(t *testing.T, plan []byte) {
	t.Helper()
	var result []struct {
		ExecutionMS float64 `json:"Execution Time"`
	}
	if err := json.Unmarshal(plan, &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || result[0].ExecutionMS >= 50 || !strings.Contains(string(plan), "idx_issues_centroid_gist") {
		t.Fatalf("expected GiST and execution under 50 ms, got %s", plan)
	}
	t.Logf("GiST query over 10,001 issues executed in %.3f ms", result[0].ExecutionMS)
}

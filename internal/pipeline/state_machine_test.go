package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
	"github.com/januarsyah901/pocong-patrol/internal/media"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

const vagueReport = "ada lubang gede di jalan"
const testAddress = "Jalan Melati"

func TestGuidedLocationFollowUp(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		second whatsapp.Payload
		source string
	}{
		{"hold vague report", whatsapp.Payload{}, ""},
		{"complete with pin", whatsapp.Payload{Type: "location", Location: &whatsapp.Location{Latitude: 1.25, Longitude: 1.5}}, "pin"},
		{"complete with address", whatsapp.Payload{Type: "text", Text: testAddress}, "geocoded"},
		{"reprompt outside pilot", whatsapp.Payload{Type: "text", Text: "Jalan Di Luar"}, ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			p, db, client, job := newConversationTest(t)
			send := func(payload whatsapp.Payload) {
				t.Helper()
				job.Payload, _ = json.Marshal(payload)
				if err := p.HandleJob(context.Background(), sqlc.New(db), job); err != nil {
					t.Fatal(err)
				}
			}
			send(whatsapp.Payload{Type: "text", Text: vagueReport})
			if db.draft.State != "AWAITING_LOCATION" || db.draft.DraftText.String != vagueReport ||
				!db.draft.DraftNeedsReview || len(db.draft.DraftExtraction) == 0 ||
				string(db.draft.ReplyToEnc) != string(job.ReplyToEnc) || db.issues != 0 || client.text != persona.PinPrompt {
				t.Fatalf("first turn failed: state=%s issues=%d reply=%q", db.draft.State, db.issues, client.text)
			}
			if scenario.second.Type == "" {
				return
			}
			db.now = db.now.Add(time.Minute)
			send(scenario.second)
			if scenario.source == "" {
				if db.draft.State != "AWAITING_LOCATION" || db.draft.DraftText.String != vagueReport ||
					!db.draft.ExpiresAt.Time.Equal(db.now.Add(15*time.Minute)) || db.issues != 0 || client.text != persona.PinPrompt {
					t.Fatalf("reprompt failed: state=%s issues=%d reply=%q", db.draft.State, db.issues, client.text)
				}
				return
			}
			if db.issues != 1 || db.events != 1 || db.rawText != vagueReport || db.source != scenario.source ||
				db.lat != 1.25 || db.lng != 1.5 || !db.needsReview || !strings.HasPrefix(client.text, "Laporan PP-") {
				t.Fatalf("confirmation failed: report=%q source=%q coords=(%g,%g) reply=%q", db.rawText, db.source, db.lat, db.lng, client.text)
			}
			assertCleared(t, db.draft, "CONFIRMED")
		})
	}
}

func TestPhotoWithoutCaption(t *testing.T) {
	p, db, client, job := newConversationTest(t)
	send := func(payload whatsapp.Payload) {
		t.Helper()
		job.Payload, _ = json.Marshal(payload)
		if err := p.HandleJob(context.Background(), sqlc.New(db), job); err != nil {
			t.Fatal(err)
		}
	}
	send(whatsapp.Payload{Type: "image", MediaID: "fixture"})
	photo := db.draft.DraftMedia.String
	if client.text != persona.DescriptionPrompt || db.draft.State != "AWAITING_LOCATION" || db.draft.DraftText.Valid || photo == "" || db.issues != 0 {
		t.Fatalf("photo draft failed: state=%s photo=%q reply=%q", db.draft.State, photo, client.text)
	}
	if _, err := os.Stat(filepath.Join(p.media.(media.LocalStore).Directory, filepath.Base(photo))); err != nil {
		t.Fatal(err)
	}
	send(whatsapp.Payload{Type: "text", Text: vagueReport})
	send(whatsapp.Payload{Type: "location", Location: &whatsapp.Location{Latitude: 1.25, Longitude: 1.5}})
	if db.photo != "/uploads/"+photo || db.rawText != vagueReport || db.issues != 1 {
		t.Fatalf("photo follow-up failed: photo=%q text=%q issues=%d", db.photo, db.rawText, db.issues)
	}
	assertCleared(t, db.draft, "CONFIRMED")
}

func TestExpirySweeperClearsFifteenMinuteDraft(t *testing.T) {
	p, db, client, job := newConversationTest(t)
	job.Payload, _ = json.Marshal(whatsapp.Payload{Type: "text", Text: vagueReport})
	ctx := context.Background()
	q := sqlc.New(db)
	if err := p.HandleJob(ctx, q, job); err != nil {
		t.Fatal(err)
	}
	if got := db.draft.ExpiresAt.Time.Sub(db.now); got != 15*time.Minute {
		t.Fatalf("draft lifetime = %s", got)
	}
	db.now = db.now.Add(15*time.Minute - time.Nanosecond)
	if err := p.sweepDraft(ctx, q, job.ReporterID); err != nil || client.text != persona.PinPrompt {
		t.Fatalf("early sweep: reply=%q error=%v", client.text, err)
	}
	db.now = db.now.Add(time.Nanosecond)
	if err := p.sweepDraft(ctx, q, job.ReporterID); err != nil {
		t.Fatal(err)
	}
	if client.text != persona.Timeout || client.to != "62000000000" {
		t.Fatalf("unexpected expiry reply %q", client.text)
	}
	assertCleared(t, db.draft, "IDLE")
}

func assertCleared(t *testing.T, c sqlc.Conversation, state string) {
	t.Helper()
	if c.State != state || c.DraftText.Valid || c.DraftMedia.Valid || c.DraftExtraction != nil ||
		c.DraftNeedsReview || c.ReplyToEnc != nil || c.ExpiresAt.Valid {
		t.Fatalf("draft not cleared in state %s", c.State)
	}
}

func newConversationTest(t *testing.T) (*Processor, *conversationDB, *testWhatsApp, sqlc.Job) {
	t.Helper()
	client := &testWhatsApp{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	p := NewProcessor(client, [32]byte{}, extractor.NewHTTPJSONExtractor(true), testGeocoder{},
		media.LocalStore{Directory: t.TempDir()}, config.BBox{MaxLat: 2, MaxLng: 2}, logger)
	encrypted, err := crypto.EncryptReply([32]byte{}, "62000000000")
	if err != nil {
		t.Fatal(err)
	}
	id := pgtype.UUID{Valid: true}
	return p, &conversationDB{now: time.Now(), draft: sqlc.Conversation{ReporterID: id, State: "IDLE"}},
		client, sqlc.Job{ReporterID: id, ReplyToEnc: encrypted}
}

type testGeocoder struct{}

func (testGeocoder) Geocode(_ context.Context, address string) (geocoder.Point, bool, error) {
	if address == testAddress {
		return geocoder.Point{Lat: 1.25, Lng: 1.5, Label: address}, true, nil
	}
	return geocoder.Point{Lat: 3, Lng: 3, Label: address}, true, nil
}

type testWhatsApp struct{ to, text string }

func (c *testWhatsApp) SendText(_ context.Context, to, text string) error {
	c.to, c.text = to, text
	return nil
}

func (*testWhatsApp) DownloadMedia(context.Context, string) ([]byte, error) {
	return []byte{0xff, 0xd8, 0xff}, nil
}

type conversationDB struct {
	sqlc.DBTX
	now                    time.Time
	draft                  sqlc.Conversation
	issues, events         int
	rawText, source, photo string
	lat, lng               float64
	needsReview            bool
}

func (db *conversationDB) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	switch strings.Fields(query)[2] {
	case "SaveConversationDraft":
		db.draft = sqlc.Conversation{
			ReporterID: args[0].(pgtype.UUID), State: "AWAITING_LOCATION",
			DraftText: args[1].(pgtype.Text), DraftMedia: args[2].(pgtype.Text),
			DraftExtraction: args[3].([]byte), DraftNeedsReview: args[4].(bool),
			ReplyToEnc: args[5].([]byte), ExpiresAt: pgtype.Timestamptz{Time: db.now.Add(15 * time.Minute), Valid: true},
		}
	case "ResetConversation":
		db.draft = sqlc.Conversation{ReporterID: args[0].(pgtype.UUID), State: args[1].(string)}
	case "InsertIntakeReport":
		db.rawText = args[3].(pgtype.Text).String
		db.lng, db.lat = args[4].(float64), args[5].(float64)
		db.source, db.photo = args[6].(string), args[7].(pgtype.Text).String
		db.needsReview = args[9].(bool)
	case "InsertIntakeStatusEvent":
		db.events++
	}
	return pgconn.CommandTag{}, nil
}

func (db *conversationDB) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	switch strings.Fields(query)[2] {
	case "LockExpiredConversation":
		if db.draft.State != "AWAITING_LOCATION" || db.draft.ExpiresAt.Time.After(db.now) {
			return scanRow(func(...any) error { return pgx.ErrNoRows })
		}
		fallthrough
	case "LockConversation":
		return scanRow(func(dest ...any) error {
			c := db.draft
			*dest[0].(*pgtype.UUID), *dest[1].(*string) = c.ReporterID, c.State
			*dest[2].(*pgtype.Text), *dest[3].(*pgtype.Text) = c.DraftText, c.DraftMedia
			*dest[4].(*[]byte), *dest[5].(*bool), *dest[6].(*[]byte) = c.DraftExtraction, c.DraftNeedsReview, c.ReplyToEnc
			*dest[7].(*pgtype.Timestamptz) = c.ExpiresAt
			return nil
		})
	case "FindDedupCandidate":
		return scanRow(func(...any) error { return pgx.ErrNoRows })
	case "CreateIntakeIssue":
		db.issues++
		return scanRow(func(dest ...any) error {
			*dest[0].(*pgtype.UUID) = pgtype.UUID{Valid: true}
			return nil
		})
	default:
		return reportCountRow(0)
	}
}

type scanRow func(...any) error

func (f scanRow) Scan(dest ...any) error { return f(dest...) }

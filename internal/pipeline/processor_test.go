package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

func TestProcessorGuardrails(t *testing.T) {
	for _, tt := range []struct {
		name, messageType, text string
		reportCount             int64
		count                   int
		reply                   string
		fallback                int
	}{
		{"message limit", "text", "lampu mati", 0, 11, throttleReply, 10},
		{"daily limit", "text", "lampu mati", 30, 1, throttleReply, 0},
		{"long caption", "image", strings.Repeat("é", 1001), 0, 1, longMessageReply, 0},
		{"text at limit", "text", "lampu " + strings.Repeat("é", 994), 29, 1, persona.PinPrompt, 1},
		{"sticker", "sticker", "", 0, 1, persona.UnsupportedMedia, 0},
		{"audio", "audio", "", 0, 1, persona.UnsupportedMedia, 0},
		{"voice", "voice", "", 0, 1, persona.UnsupportedMedia, 0},
		{"document", "document", "", 0, 1, persona.UnsupportedMedia, 0},
		{"video", "video", "", 0, 1, persona.UnsupportedMedia, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var key [32]byte
			reply, err := crypto.EncryptReply(key, "62000000000")
			if err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(whatsapp.Payload{Type: tt.messageType, Text: tt.text, Caption: tt.text})
			if err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			processor := NewProcessor(whatsapp.DryRunClient{Logger: logger}, key, extractor.NewHTTPJSONExtractor(true), nil, nil, config.BBox{}, logger)
			job := sqlc.Job{ReporterID: pgtype.UUID{Valid: true}, Payload: payload, ReplyToEnc: reply}
			for range tt.count {
				if err := processor.HandleJob(context.Background(), sqlc.New(reportCountDB{count: tt.reportCount}), job); err != nil {
					t.Fatal(err)
				}
			}
			lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
			var last struct {
				Text string
			}
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil || last.Text != tt.reply {
				t.Fatalf("last reply = %q, %v, want %q", last.Text, err, tt.reply)
			}
			if count := strings.Count(logs.String(), "WhatsApp keyword fallback"); count != tt.fallback {
				t.Fatalf("fallback calls = %d, want %d", count, tt.fallback)
			}
		})
	}
}

type reportCountDB struct {
	sqlc.DBTX
	count int64
}

func (db reportCountDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (db reportCountDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return reportCountRow(db.count)
}

type reportCountRow int64

func (r reportCountRow) Scan(dest ...any) error {
	switch out := dest[0].(type) {
	case *int64:
		*out = int64(r)
	case *pgtype.Bool:
		*out = pgtype.Bool{Valid: true}
	}
	return nil
}

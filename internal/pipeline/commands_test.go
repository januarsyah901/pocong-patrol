package pipeline

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

type commandDB struct {
	*conversationDB
}

func (db commandDB) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	if strings.Fields(query)[2] != "GetPublicIssue" {
		return db.conversationDB.QueryRow(ctx, query, args...)
	}
	return scanRow(func(dest ...any) error {
		if args[1] != "PP-7K3Q" {
			return pgx.ErrNoRows
		}
		*dest[1].(*string) = "PP-7K3Q"
		*dest[4].(*string) = "dibuka_kembali"
		*dest[7].(*int32) = 2
		return nil
	})
}

func TestCommandsAndNonReport(t *testing.T) {
	p, db, client, job := newConversationTest(t)
	send := func(text string) {
		t.Helper()
		job.Payload, _ = json.Marshal(whatsapp.Payload{Type: "text", Text: text})
		if err := p.HandleJob(context.Background(), sqlc.New(commandDB{db}), job); err != nil {
			t.Fatal(err)
		}
	}

	send(vagueReport)
	if db.draft.State != "AWAITING_LOCATION" || len(db.draft.ReplyToEnc) == 0 {
		t.Fatal("expected a draft with an encrypted reply address")
	}
	// Commands must work even when extraction is unavailable.
	engine := p.extractor
	p.extractor = nil
	for _, tt := range []struct{ text, want string }{
		{"  StAtUs  pp-7k3q ", "Tiket PP-7K3Q sekarang dibuka kembali.\n2 warga sudah melaporkan lokasi ini."},
		{"status PP-XXXX", persona.TicketNotFound},
		{"status", persona.StatusUsage},
		{"BANTUAN", persona.Help},
	} {
		send(tt.text)
		if client.text != tt.want || db.draft.State != "AWAITING_LOCATION" || db.draft.DraftText.String != vagueReport {
			t.Fatalf("%q produced %q and state %s", tt.text, client.text, db.draft.State)
		}
	}
	send("batal")
	if client.text != persona.Cancelled {
		t.Fatalf("unexpected cancellation reply: %q", client.text)
	}
	assertCleared(t, db.draft, "IDLE")
	send("batal")
	if client.text != persona.NoDraft {
		t.Fatalf("unexpected empty cancellation reply: %q", client.text)
	}

	p.extractor = engine
	send("halo bro lagi apa")
	if client.text != persona.NotAReport || db.issues != 0 {
		t.Fatalf("non-report produced %q and %d issues", client.text, db.issues)
	}
	assertCleared(t, db.draft, "IDLE")
}

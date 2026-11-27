package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

func TestEnqueueReplay(t *testing.T) {
	db := &replayDB{jobs: make(map[string]bool)}
	handler := webhookHandler{db: db, cfg: config.Config{PhonePepper: "test-pepper"}}
	message := whatsapp.Message{WAMID: "wamid.test", From: "62000000000", Payload: whatsapp.Payload{
		Type: "text", Text: "lampu mati",
	}}
	for range 2 {
		if err := handler.enqueue(context.Background(), message); err != nil {
			t.Fatal(err)
		}
	}
	if len(db.jobs) != 1 || db.commits != 1 || db.rollbacks != 1 {
		t.Fatalf("jobs=%d commits=%d rollbacks=%d", len(db.jobs), db.commits, db.rollbacks)
	}
	if db.hash != crypto.HashPhone(message.From, "test-pepper") || strings.Contains(db.payload, message.From) {
		t.Fatal("expected hashed reporter and a payload without the sender")
	}
	if to, err := crypto.DecryptReply(handler.cfg.ReplyEncKey, db.reply); err != nil || to != message.From {
		t.Fatal("queued reply address could not be decrypted")
	}
}

type replayDB struct {
	jobs               map[string]bool
	commits, rollbacks int
	hash, payload      string
	reply              []byte
}

func (db *replayDB) Begin(context.Context) (pgx.Tx, error) {
	return &replayTx{db: db}, nil
}

type replayTx struct {
	pgx.Tx
	db    *replayDB
	wamid string
	done  bool
}

func (tx *replayTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	switch {
	case strings.Contains(query, "INSERT INTO reporters"):
		tx.db.hash = args[0].(string)
		return webhookRow(func(dest ...any) error {
			*dest[0].(*pgtype.UUID) = pgtype.UUID{Valid: true}
			return nil
		})
	case strings.Contains(query, "INSERT INTO jobs") && strings.Contains(query, "ON CONFLICT (wamid) DO NOTHING"):
		wamid := args[0].(string)
		if tx.db.jobs[wamid] {
			return webhookRow(func(...any) error { return pgx.ErrNoRows })
		}
		tx.wamid = wamid
		tx.db.payload = string(args[2].([]byte))
		tx.db.reply = args[3].([]byte)
		return webhookRow(func(...any) error { return nil })
	default:
		panic("unexpected enqueue query")
	}
}

func (tx *replayTx) Commit(context.Context) error {
	tx.db.jobs[tx.wamid] = true
	tx.db.commits++
	tx.done = true
	return nil
}

func (tx *replayTx) Rollback(context.Context) error {
	if tx.done {
		return pgx.ErrTxClosed
	}
	tx.done = true
	tx.db.rollbacks++
	return nil
}

type webhookRow func(...any) error

func (r webhookRow) Scan(dest ...any) error { return r(dest...) }

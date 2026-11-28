package pipeline

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

func TestStatusReplyWindow(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		name string
		age  time.Duration
		want bool
	}{
		{"future", -time.Nanosecond, false},
		{"just reported", 0, true},
		{"just inside", 24*time.Hour - time.Nanosecond, true},
		{"at cutoff", 24 * time.Hour, false},
		{"outside", 25 * time.Hour, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := withinStatusReplyWindow(now, now.Add(-tt.age)); got != tt.want {
				t.Fatalf("eligibility = %v, want %v", got, tt.want)
			}
		})
	}
}

type statusTextSender func(context.Context, string, string) error

func (s statusTextSender) SendText(ctx context.Context, to, text string) error {
	return s(ctx, to, text)
}

func TestStatusNotifierSendsOnlyWithinWindow(t *testing.T) {
	var key [32]byte
	const address = "6281234567890"
	reply, err := crypto.EncryptReply(key, address)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name          string
		report, inbox time.Duration
		wantSends     int
	}{
		{"recent", time.Hour, time.Hour, 1},
		{"old report", 25 * time.Hour, time.Hour, 0},
		{"old message", time.Hour, 25 * time.Hour, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			calls := 0
			notifier := StatusNotifier{
				ReplyKey: key,
				Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
				Client: statusTextSender(func(_ context.Context, to, text string) error {
					calls++
					if to != address || text != "Tiket PP-2222 sekarang dibuka kembali." {
						t.Error("incorrect status reply")
					}
					return nil
				}),
			}
			now := time.Now()
			notifier.send(context.Background(), sqlc.ListStatusNotificationRecipientsRow{
				ReportedAt: pgtype.Timestamptz{Time: now.Add(-tt.report), Valid: true},
				MessageAt:  pgtype.Timestamptz{Time: now.Add(-tt.inbox), Valid: true},
				ReplyToEnc: reply,
			}, "PP-2222", "dibuka_kembali")
			if calls != tt.wantSends {
				t.Fatalf("got %d sends, want %d", calls, tt.wantSends)
			}
			if tt.wantSends == 0 && !strings.Contains(logs.String(), "outside 24-hour window") {
				t.Fatal("missing skip log")
			}
			if strings.Contains(logs.String(), address) {
				t.Fatal("recipient leaked in logs")
			}
		})
	}
}

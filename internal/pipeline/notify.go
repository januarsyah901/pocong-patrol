package pipeline

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
)

const statusReplyWindow = 24 * time.Hour

type StatusNotifier struct {
	Queries *sqlc.Queries
	Client  interface {
		SendText(context.Context, string, string) error
	}
	ReplyKey [32]byte
	Logger   *slog.Logger
}

func withinStatusReplyWindow(now, reportedAt time.Time) bool {
	age := now.Sub(reportedAt)
	return age >= 0 && age < statusReplyWindow
}

// Send makes one best-effort notification per reporter after the status commits.
func (n StatusNotifier) Send(ctx context.Context, issueID pgtype.UUID, ticket, status string) {
	recipients, err := n.Queries.ListStatusNotificationRecipients(ctx, issueID)
	if err != nil {
		n.Logger.WarnContext(ctx, "WhatsApp status notification lookup failed", "ticket", ticket)
		return
	}
	for _, recipient := range recipients {
		n.send(ctx, recipient, ticket, status)
	}
}

func (n StatusNotifier) send(ctx context.Context, recipient sqlc.ListStatusNotificationRecipientsRow, ticket, status string) {
	now := time.Now()
	if !withinStatusReplyWindow(now, recipient.ReportedAt.Time) ||
		(recipient.MessageAt.Valid && !withinStatusReplyWindow(now, recipient.MessageAt.Time)) {
		n.Logger.InfoContext(ctx, "WhatsApp status notification skipped: outside 24-hour window", "ticket", ticket)
		return
	}
	if len(recipient.ReplyToEnc) == 0 || !recipient.MessageAt.Valid {
		n.Logger.InfoContext(ctx, "WhatsApp status notification skipped: reply address unavailable", "ticket", ticket)
		return
	}
	if ctx.Err() != nil {
		n.Logger.WarnContext(ctx, "WhatsApp status notification timed out", "ticket", ticket)
		return
	}
	to, err := crypto.DecryptReply(n.ReplyKey, recipient.ReplyToEnc)
	if err != nil {
		n.Logger.WarnContext(ctx, "WhatsApp status notification could not open reply address", "ticket", ticket)
		return
	}
	deadline := recipient.ReportedAt.Time.Add(statusReplyWindow)
	if messageDeadline := recipient.MessageAt.Time.Add(statusReplyWindow); messageDeadline.Before(deadline) {
		deadline = messageDeadline
	}
	sendCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if sendCtx.Err() != nil {
		return
	}
	if err := n.Client.SendText(sendCtx, to, (persona.PersonaFormatter{}).StatusUpdate(ticket, status)); err != nil {
		n.Logger.WarnContext(ctx, "WhatsApp status notification send failed", "ticket", ticket)
	}
}

package pipeline

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
)

func handleCommand(ctx context.Context, q *sqlc.Queries, job sqlc.Job,
	text string, reply func(string) error) (bool, error) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return false, nil
	}
	switch strings.ToLower(words[0]) {
	case "status":
		if len(words) != 2 || !strings.HasPrefix(strings.ToUpper(words[1]), "PP-") {
			return true, reply(persona.StatusUsage)
		}
		issue, err := q.GetPublicIssue(ctx, sqlc.GetPublicIssueParams{TicketCode: strings.ToUpper(words[1])})
		if errors.Is(err, pgx.ErrNoRows) {
			return true, reply(persona.TicketNotFound)
		}
		if err != nil {
			return true, errors.New("look up WhatsApp ticket status")
		}
		return true, reply((persona.PersonaFormatter{}).Status(issue.TicketCode, issue.Status, issue.ReportCount))
	case "batal":
		if len(words) == 1 {
			return true, cancelDraft(ctx, q, job, reply)
		}
	case "bantuan":
		if len(words) == 1 {
			return true, reply(persona.Help)
		}
	}
	return false, nil
}

func cancelDraft(ctx context.Context, q *sqlc.Queries, job sqlc.Job, reply func(string) error) error {
	draft, err := q.LockConversation(ctx, job.ReporterID)
	if errors.Is(err, pgx.ErrNoRows) {
		return reply(persona.NoDraft)
	}
	if err != nil {
		return errors.New("lock conversation to cancel draft")
	}
	if draft.State != string(domain.StateAwaitingLocation) {
		return reply(persona.NoDraft)
	}
	if err := resetConversation(ctx, q, job.ReporterID, domain.StateIdle); err != nil {
		return err
	}
	if draft.ExpiresAt.Valid && !draft.ExpiresAt.Time.After(time.Now()) {
		return reply(persona.NoDraft)
	}
	return reply(persona.Cancelled)
}

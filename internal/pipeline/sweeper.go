package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/persona"
)

// RunExpirySweeper clears expired reply addresses and handles draft deadlines.
func (p *Processor) RunExpirySweeper(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		cleanupCtx, cancel := context.WithTimeout(ctx, updateTimeout)
		err := sqlc.New(pool).ClearExpiredReportReplies(cleanupCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			p.logger.WarnContext(ctx, "could not clear expired report reply addresses")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.sweepExpiredDrafts(ctx, pool)
		}
	}
}

func (p *Processor) sweepExpiredDrafts(ctx context.Context, pool *pgxpool.Pool) {
	listCtx, cancel := context.WithTimeout(ctx, updateTimeout)
	ids, err := sqlc.New(pool).ListExpiredConversationIDs(listCtx)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			p.logger.WarnContext(ctx, "could not list expired drafts")
		}
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		// Finish an in-flight expiry on shutdown so its reply and reset stay together.
		expiryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jobTimeout)
		err := pgx.BeginFunc(expiryCtx, pool, func(tx pgx.Tx) error {
			return p.sweepDraft(expiryCtx, sqlc.New(tx), id)
		})
		cancel()
		if err != nil {
			p.logger.WarnContext(ctx, "could not clear expired draft", "reporter_id", id)
		}
	}
}

func (p *Processor) sweepDraft(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) error {
	draft, err := q.LockExpiredConversation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return p.expireDraft(ctx, q, draft)
}

func (p *Processor) expireDraft(ctx context.Context, q *sqlc.Queries, draft sqlc.Conversation) error {
	if err := resetConversation(ctx, q, draft.ReporterID, domain.StateIdle); err != nil {
		return err
	}
	to, err := crypto.DecryptReply(p.replyKey, draft.ReplyToEnc)
	if err == nil {
		sendCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
		err = p.client.SendText(sendCtx, to, persona.Timeout)
		cancel()
	}
	if err != nil {
		p.logger.WarnContext(ctx, "could not send draft timeout reply", "reporter_id", draft.ReporterID)
	}
	return nil
}

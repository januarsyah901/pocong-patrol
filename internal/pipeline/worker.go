package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

const (
	workerCount   = 4
	pollInterval  = 250 * time.Millisecond
	jobTimeout    = 30 * time.Second
	updateTimeout = 5 * time.Second
)

// JobHandler processes a claimed job. Errors must be safe to persist in last_error.
type JobHandler interface {
	HandleJob(context.Context, *sqlc.Queries, sqlc.Job) error
}

type JobHandlerFunc func(context.Context, *sqlc.Queries, sqlc.Job) error

func (f JobHandlerFunc) HandleJob(ctx context.Context, queries *sqlc.Queries, job sqlc.Job) error {
	return f(ctx, queries, job)
}

// RunWorkers polls for work until ctx is canceled, then waits for claimed jobs to finish.
func RunWorkers(ctx context.Context, pool *pgxpool.Pool, handler JobHandler, logger *slog.Logger) {
	var workers sync.WaitGroup
	for range workerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				err := processNext(ctx, pool, handler)
				if err == nil {
					continue
				}
				if ctx.Err() != nil {
					return
				}
				if !errors.Is(err, pgx.ErrNoRows) {
					logger.Error("job queue transaction failed", "error", err)
				}
				timer := time.NewTimer(pollInterval)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	workers.Wait()
}

func processNext(ctx context.Context, pool *pgxpool.Pool, handler JobHandler) error {
	claimCtx, cancelClaim := context.WithTimeout(ctx, updateTimeout)
	defer cancelClaim()
	tx, err := pool.Begin(claimCtx)
	if err != nil {
		return err
	}
	// Holding the row lock through completion lets PostgreSQL return the job to
	// pending on a crash without requiring a separate recovery process.
	drainCtx := context.WithoutCancel(ctx)
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(drainCtx, updateTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	queries := sqlc.New(tx)
	job, err := queries.ClaimJob(claimCtx)
	if err != nil {
		return err
	}

	jobCtx, cancel := context.WithTimeout(drainCtx, jobTimeout)
	work, err := tx.Begin(jobCtx)
	if err != nil {
		cancel()
		return err
	}
	jobErr := handler.HandleJob(jobCtx, sqlc.New(work), job)
	cancel()

	updateCtx, cancelUpdate := context.WithTimeout(drainCtx, updateTimeout)
	defer cancelUpdate()
	if jobErr != nil {
		if err := work.Rollback(updateCtx); err != nil {
			return err
		}
		err = queries.FailJob(updateCtx, sqlc.FailJobParams{ID: job.ID, LastError: pgtype.Text{String: jobErr.Error(), Valid: true}})
	} else {
		if err := work.Commit(updateCtx); err != nil {
			return err
		}
		err = queries.CompleteJob(updateCtx, job.ID)
	}
	if err != nil {
		return err
	}
	return tx.Commit(updateCtx)
}

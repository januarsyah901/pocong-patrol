package ratelimit

import (
	"context"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

const (
	messagesPerMinute = 10
	reportsPerDay     = 30
	maxMessageChars   = 1000
)

type bucket struct {
	tokens float64
	last   time.Time
}

type ReporterLimiter struct {
	mu        sync.Mutex
	buckets   map[pgtype.UUID]bucket
	nextSweep time.Time
}

func (l *ReporterLimiter) Allow(ctx context.Context, queries *sqlc.Queries, reporter pgtype.UUID) (bool, error) {
	if !l.take(reporter) {
		return false, nil
	}
	count, err := queries.CountRecentReports(ctx, reporter)
	return err == nil && count < reportsPerDay, err
}

func (l *ReporterLimiter) take(reporter pgtype.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.buckets == nil {
		l.buckets = make(map[pgtype.UUID]bucket)
	}
	if !now.Before(l.nextSweep) {
		for id, previous := range l.buckets {
			if now.Sub(previous.last) >= time.Minute {
				delete(l.buckets, id)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}
	previous, exists := l.buckets[reporter]
	tokens := float64(messagesPerMinute)
	if exists {
		tokens = min(tokens, previous.tokens+now.Sub(previous.last).Minutes()*messagesPerMinute)
	}
	allowed := tokens >= 1
	if allowed {
		tokens--
	}
	l.buckets[reporter] = bucket{tokens: tokens, last: now}
	return allowed
}

func MessageTooLong(text string) bool {
	return utf8.RuneCountInString(text) > maxMessageChars
}

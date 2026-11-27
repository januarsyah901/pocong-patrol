package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
	"github.com/januarsyah901/pocong-patrol/internal/pipeline"
)

type dedupInput struct {
	category domain.Category
	point    geocoder.Point
	source   domain.GeoSource
}

func evaluateDedup(ctx context.Context, pool *pgxpool.Pool, samples []sample, resolved map[string]dedupInput, usedFallback bool) error {
	pairs := make(map[string][]sample)
	for _, item := range samples {
		if item.DedupPair != "" {
			pairs[item.DedupPair] = append(pairs[item.DedupPair], item)
		}
	}
	if len(pairs) == 0 {
		fmt.Println("Spatial dedup evaluation skipped because the dataset has no labeled pairs.")
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	// Shadow the live tables on this connection. Even successful evaluation
	// leaves the existing reports, issues, and audit history alone.
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE issues (LIKE public.issues INCLUDING ALL) ON COMMIT DROP;
		CREATE TEMP TABLE reports (LIKE public.reports INCLUDING ALL) ON COMMIT DROP;
		CREATE TEMP TABLE status_events (LIKE public.status_events INCLUDING ALL) ON COMMIT DROP;
	`); err != nil {
		return err
	}
	var precision, recall, extractedMerges score
	var repeatErrors, crossErrors, runnable int
	names := make([]string, 0, len(pairs))
	for name := range pairs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		pair := pairs[name]
		if len(pair) != 2 || pair[0].ExpectedLocation == nil || pair[1].ExpectedLocation == nil {
			return fmt.Errorf("dedup pair %s requires two labeled locations", name)
		}
		a := dedupInput{pair[0].Category, *pair[0].ExpectedLocation, domain.GeoGeocoded}
		b := dedupInput{pair[1].Category, *pair[1].ExpectedLocation, domain.GeoGeocoded}
		cross := a
		cross.category = domain.CategoryJalanRusak
		if a.category == cross.category {
			cross.category = domain.CategoryLampuJalan
		}
		far := a
		far.point.Lat += 0.001
		receipts, err := evalDedupSequence(ctx, tx, []dedupInput{a, b, a, cross, far})
		if err != nil {
			return fmt.Errorf("dedup pair %s: %w", name, err)
		}
		match := receipts[1].Merged && receipts[1].TicketCode == receipts[0].TicketCode
		recall.record(match)
		if receipts[1].Merged {
			precision.record(match)
		}
		if !receipts[2].Merged || receipts[2].TicketCode != receipts[0].TicketCode {
			return fmt.Errorf("dedup pair %s: same-reporter control did not merge", name)
		}
		if receipts[2].ReportCount > receipts[1].ReportCount {
			repeatErrors++
		}
		if receipts[3].Merged {
			crossErrors++
		}
		for _, control := range receipts[3:] {
			if control.Merged {
				precision.record(false)
			}
		}

		actualA, foundA := resolved[pair[0].ID]
		actualB, foundB := resolved[pair[1].ID]
		extractedMatch := false
		if foundA && foundB {
			runnable++
			actual, err := evalDedupSequence(ctx, tx, []dedupInput{actualA, actualB})
			if err != nil {
				return fmt.Errorf("extracted dedup pair %s: %w", name, err)
			}
			extractedMatch = actual[1].Merged && actual[1].TicketCode == actual[0].TicketCode
		} else {
			fmt.Printf("Extracted dedup pair %s unavailable because at least one report lacks an in-bounds location.\n", name)
		}
		extractedMerges.record(extractedMatch)
		fmt.Printf("Dedup pair %s: labeled match=%t, extracted match=%t\n", name, match, extractedMatch)
	}
	precisionPass := precision.print("Spatial dedup precision (labeled inputs and controls)", 90)
	recall.print("Labeled positive pairs merged", 90)
	fmt.Printf("Same-reporter false increments: %d/%d (%.1f%%), target 0%%\n", repeatErrors, len(pairs), 100*float64(repeatErrors)/float64(len(pairs)))
	fmt.Printf("Cross-category merges: %d/%d (%.1f%%), target 0%%\n", crossErrors, len(pairs), 100*float64(crossErrors)/float64(len(pairs)))
	fmt.Printf("Extracted pairs with two resolved locations: %d/%d. Extracted positive pairs merged: %d/%d.\n", runnable, len(pairs), extractedMerges.hits, extractedMerges.total)
	if usedFallback && extractedMerges.hits != extractedMerges.total {
		fmt.Println("Keyword fallback and location resolution limit end-to-end pair coverage. The spatial precision score uses the fixture categories and coordinates.")
	}
	if !precisionPass || recall.hits != recall.total || repeatErrors != 0 || crossErrors != 0 {
		return errors.New("spatial dedup targets not met")
	}
	return nil
}

func evalDedupSequence(ctx context.Context, tx pgx.Tx, inputs []dedupInput) ([]pipeline.ReportReceipt, error) {
	work, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer work.Rollback(context.WithoutCancel(ctx))
	receipts := make([]pipeline.ReportReceipt, 0, len(inputs))
	for i, input := range inputs {
		reporter := pgtype.UUID{Bytes: [16]byte{byte(i + 1)}, Valid: true}
		if i == 2 {
			reporter.Bytes[0] = 1
		}
		receipt, err := (pipeline.DedupEngine{}).Record(ctx, sqlc.New(work),
			sqlc.Job{ReporterID: reporter, Wamid: fmt.Sprintf("eval-%d", i)},
			extractor.Extraction{Category: input.category, Severity: domain.SeveritySedang},
			"", input.point, input.source, "")
		if err != nil {
			return nil, err
		}
		receipts = append(receipts, receipt)
	}
	return receipts, nil
}

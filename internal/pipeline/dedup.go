package pipeline

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
)

type DedupEngine struct{}

type ReportReceipt struct {
	TicketCode  string
	ReportCount int32
	Merged      bool
	Severity    domain.Severity
}

// Record persists the report and its issue and audit changes. The caller must
// supply queries bound to the same READ COMMITTED transaction for all writes.
func (DedupEngine) Record(ctx context.Context, q *sqlc.Queries, job sqlc.Job, result extractor.Extraction,
	text string, point geocoder.Point, source domain.GeoSource, photo string) (ReportReceipt, error) {
	for _, key := range dedupLockKeys(result.Category, point) {
		if err := q.LockDedupCell(ctx, key); err != nil {
			return ReportReceipt{}, errors.New("lock intake dedup grid")
		}
	}
	candidate, err := q.FindDedupCandidate(ctx, sqlc.FindDedupCandidateParams{
		Category: string(result.Category), Lng: point.Lng, Lat: point.Lat,
	})
	var receipt ReportReceipt
	var id pgtype.UUID
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		id, receipt.TicketCode, err = createIntakeIssue(ctx, q, result, point, source)
		receipt.ReportCount = 1
		receipt.Severity = result.Severity
	case err == nil:
		id = candidate.ID
		receipt, err = mergeIntakeIssue(ctx, q, candidate, job.ReporterID, result, point, source)
	default:
		err = errors.New("find intake dedup candidate")
	}
	if err != nil {
		return ReportReceipt{}, err
	}
	if err := q.InsertIntakeReport(ctx, sqlc.InsertIntakeReportParams{
		IssueID: id, ReporterID: job.ReporterID, Wamid: job.Wamid,
		RawText: pgtype.Text{String: text, Valid: true}, Lat: point.Lat, Lng: point.Lng,
		GeoSource: string(source), PhotoUrl: pgtype.Text{String: photo, Valid: photo != ""},
		Confidence: result.Confidence, NeedsReview: result.NeedsReview, ReplyToEnc: job.ReplyToEnc,
	}); err != nil {
		return ReportReceipt{}, errors.New("insert intake report")
	}
	return receipt, nil
}

func createIntakeIssue(ctx context.Context, q *sqlc.Queries, result extractor.Extraction,
	point geocoder.Point, source domain.GeoSource) (pgtype.UUID, string, error) {
	for range 10 {
		code, err := domain.GenerateTicketCode()
		if err != nil {
			return pgtype.UUID{}, "", errors.New("generate intake ticket")
		}
		id, err := q.CreateIntakeIssue(ctx, sqlc.CreateIntakeIssueParams{
			TicketCode: code, Category: string(result.Category), Severity: string(result.Severity),
			Lng: point.Lng, Lat: point.Lat, CentroidSource: string(source), Summary: result.Summary,
			LocationLabel: point.Label, NeedsReview: result.NeedsReview,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return pgtype.UUID{}, "", errors.New("create intake issue")
		}
		if err := q.InsertIntakeStatusEvent(ctx, id); err != nil {
			return pgtype.UUID{}, "", errors.New("insert intake status event")
		}
		return id, code, nil
	}
	return pgtype.UUID{}, "", errors.New("could not allocate unique intake ticket")
}

func mergeIntakeIssue(ctx context.Context, q *sqlc.Queries, issue sqlc.FindDedupCandidateRow, reporter pgtype.UUID,
	result extractor.Extraction, point geocoder.Point, source domain.GeoSource) (ReportReceipt, error) {
	previouslyReported, err := q.HasIssueReporter(ctx, sqlc.HasIssueReporterParams{IssueID: issue.ID, ReporterID: reporter})
	if err != nil {
		return ReportReceipt{}, errors.New("check previous issue reporter")
	}
	count := issue.ReportCount
	if !previouslyReported {
		count++
	}
	severity := domain.Severity(issue.Severity)
	if domain.CompareSeverity(result.Severity, severity) > 0 {
		severity = result.Severity
	}
	from := domain.IssueStatus(issue.Status)
	to, actor := from, ""
	switch {
	case from == domain.StatusBaru && count >= 2:
		to, actor = domain.StatusTerverifikasi, "system:auto_verify"
	case from == domain.StatusSelesai:
		to, actor = domain.StatusDibukaKembali, "system:regression"
	}
	if to != from && !domain.CanTransition(from, to) {
		return ReportReceipt{}, errors.New("invalid automatic issue status transition")
	}
	if err := q.UpdateMergedIssue(ctx, sqlc.UpdateMergedIssueParams{
		ID: issue.ID, ReportCount: count, Severity: string(severity), Status: string(to),
		RefineCentroid: source == domain.GeoPin && domain.GeoSource(issue.CentroidSource) == domain.GeoGeocoded,
		Lat:            point.Lat, Lng: point.Lng, ReportNeedsReview: result.NeedsReview,
	}); err != nil {
		return ReportReceipt{}, errors.New("update merged issue")
	}
	if to != from {
		if err := q.InsertDedupStatusEvent(ctx, sqlc.InsertDedupStatusEventParams{
			IssueID: issue.ID, FromStatus: pgtype.Text{String: string(from), Valid: true}, ToStatus: string(to), Actor: actor,
		}); err != nil {
			return ReportReceipt{}, errors.New("insert dedup status event")
		}
	}
	return ReportReceipt{TicketCode: issue.TicketCode, ReportCount: count, Merged: true, Severity: severity}, nil
}

func dedupLockKeys(category domain.Category, point geocoder.Point) []int64 {
	// In WGS84 Earth-centered Cartesian coordinates, each axis changes by
	// at most 30 m for reports within 30 m along the surface. Covering 15 m
	// on either side of each point makes their lock sets overlap at cell boundaries.
	const semiMajor = 6378137
	const eccentricitySquared = 0.00669437999014
	const cellSize = 64
	const padding = 15.01
	sinLat, cosLat := math.Sincos(point.Lat * math.Pi / 180)
	sinLng, cosLng := math.Sincos(point.Lng * math.Pi / 180)
	radius := semiMajor / math.Sqrt(1-eccentricitySquared*sinLat*sinLat)
	x, y, z := radius*cosLat*cosLng, radius*cosLat*sinLng, radius*(1-eccentricitySquared)*sinLat
	cell := func(meters float64) int64 { return int64(math.Floor(meters / cellSize)) }
	keys := make([]int64, 0, 8)
	for i := cell(x - padding); i <= cell(x+padding); i++ {
		for j := cell(y - padding); j <= cell(y+padding); j++ {
			for k := cell(z - padding); k <= cell(z+padding); k++ {
				hash := fnv.New64a()
				fmt.Fprintf(hash, "dedup:%s:%d:%d:%d", category, i, j, k)
				keys = append(keys, int64(hash.Sum64()))
			}
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

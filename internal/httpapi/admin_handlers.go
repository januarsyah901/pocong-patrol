package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

type adminHandler struct {
	queries  *sqlc.Queries
	exportDB sqlc.DBTX
	notify   func(context.Context, pgtype.UUID, string, string)
	db       interface {
		Begin(context.Context) (pgx.Tx, error)
	}
}

type adminListItem struct {
	publicIssue
	NeedsReview    bool    `json:"needs_review"`
	AgeHours       float64 `json:"age_hours"`
	LatestPhotoURL *string `json:"latest_photo_url"`
}

func adminIssueFilters(w http.ResponseWriter, r *http.Request) (sqlc.ListAdminIssuesParams, bool) {
	var params sqlc.ListAdminIssuesParams
	query, ok := publicQuery(w, r)
	if !ok {
		return params, false
	}
	for _, filter := range []struct {
		key     string
		allowed []string
		values  *[]string
	}{
		{"category", publicCategories, &params.Categories},
		{"status", publicStatuses, &params.Statuses},
		{"severity", publicSeverities, &params.Severities},
	} {
		values, err := publicFilter(query, filter.key, filter.allowed)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", err.Error())
			return params, false
		}
		*filter.values = values
	}
	if query.Has("needs_review") {
		value := query.Get("needs_review")
		if value != "true" && value != "false" {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "needs_review must be true or false")
			return params, false
		}
		params.NeedsReview = pgtype.Bool{Bool: value == "true", Valid: true}
	}
	params.SortKey = "severity_desc"
	if query.Has("sort") {
		params.SortKey = query.Get("sort")
		if !slices.Contains([]string{"severity_desc", "reports_desc", "oldest", "newest", "needs_review"}, params.SortKey) {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "Invalid sort")
			return params, false
		}
	}
	params.PageLimit = 200
	if query.Has("limit") {
		limit, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 || limit > 500 {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "limit must be an integer from 1 to 500")
			return params, false
		}
		params.PageLimit = int32(limit)
	}
	if query.Has("offset") {
		offset, err := strconv.ParseInt(query.Get("offset"), 10, 64)
		if err != nil || offset < 0 {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "offset must be a nonnegative integer")
			return params, false
		}
		params.PageOffset = offset
	}

	return params, true
}

func (h adminHandler) issues(w http.ResponseWriter, r *http.Request) {
	params, ok := adminIssueFilters(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	total, err := h.queries.CountAdminIssues(ctx, sqlc.CountAdminIssuesParams{
		Categories: params.Categories, Statuses: params.Statuses, Severities: params.Severities, NeedsReview: params.NeedsReview,
	})
	if err != nil {
		publicInternalError(w)
		return
	}
	rows, err := h.queries.ListAdminIssues(ctx, params)
	if err != nil {
		publicInternalError(w)
		return
	}
	items := make([]adminListItem, 0, len(rows))
	for _, row := range rows {
		issue := publicIssueDTO(sqlc.GetPublicIssueRow{
			ID: row.ID, TicketCode: row.TicketCode, Category: row.Category, Severity: row.Severity,
			Status: row.Status, Lat: row.Lat, Lng: row.Lng, ReportCount: row.ReportCount,
			Summary: row.Summary, LocationLabel: row.LocationLabel, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}, row.LatestPhotoUrl)
		items = append(items, adminListItem{issue, row.NeedsReview, row.AgeHours, issue.PhotoURL})
	}
	writeJSON(w, http.StatusOK, struct {
		Items []adminListItem `json:"items"`
		Total int64           `json:"total"`
	}{items, total})
}

type adminReport struct {
	ID          string    `json:"id"`
	RawText     *string   `json:"raw_text"`
	Lat         *float64  `json:"lat"`
	Lng         *float64  `json:"lng"`
	GeoSource   string    `json:"geo_source"`
	PhotoURL    *string   `json:"photo_url"`
	Confidence  float64   `json:"confidence"`
	NeedsReview bool      `json:"needs_review"`
	CreatedAt   time.Time `json:"created_at"`
}

type adminStatusEvent struct {
	publicTimelineEvent
	ID    string `json:"id"`
	Actor string `json:"actor"`
}

type adminDetail struct {
	publicIssue
	CentroidSource string                `json:"centroid_source"`
	NeedsReview    bool                  `json:"needs_review"`
	ResolvedAt     *time.Time            `json:"resolved_at"`
	Photos         []string              `json:"photos"`
	Timeline       []publicTimelineEvent `json:"timeline"`
	Reports        []adminReport         `json:"reports"`
	StatusEvents   []adminStatusEvent    `json:"status_events"`
}

func loadAdminDetail(ctx context.Context, q *sqlc.Queries, params sqlc.GetAdminIssueParams) (adminDetail, error) {
	row, err := q.GetAdminIssue(ctx, params)
	if err != nil {
		return adminDetail{}, err
	}
	reports, err := q.ListAdminReports(ctx, row.ID)
	if err != nil {
		return adminDetail{}, err
	}
	events, err := q.ListAdminStatusEvents(ctx, row.ID)
	if err != nil {
		return adminDetail{}, err
	}
	detail := adminDetail{
		CentroidSource: row.CentroidSource, NeedsReview: row.NeedsReview,
		Photos: []string{}, Reports: make([]adminReport, 0, len(reports)),
		Timeline: make([]publicTimelineEvent, 0, len(events)), StatusEvents: make([]adminStatusEvent, 0, len(events)),
	}
	if row.ResolvedAt.Valid {
		resolved := row.ResolvedAt.Time.UTC()
		detail.ResolvedAt = &resolved
	}
	for _, row := range reports {
		report := adminReport{
			ID: row.ID.String(), RawText: publicText(row.RawText), GeoSource: row.GeoSource,
			Confidence: row.Confidence, NeedsReview: row.NeedsReview, CreatedAt: row.CreatedAt.Time.UTC(),
		}
		if row.HasLocation {
			report.Lat, report.Lng = &row.Lat, &row.Lng
		}
		if row.PhotoUrl != "" {
			report.PhotoURL = &row.PhotoUrl
			detail.Photos = append(detail.Photos, row.PhotoUrl)
		}
		detail.Reports = append(detail.Reports, report)
	}
	for _, event := range events {
		entry := publicTimelineEvent{
			FromStatus: publicText(event.FromStatus), ToStatus: event.ToStatus,
			Note: publicText(event.Note), CreatedAt: event.CreatedAt.Time.UTC(),
		}
		detail.Timeline = append(detail.Timeline, entry)
		detail.StatusEvents = append(detail.StatusEvents, adminStatusEvent{entry, event.ID.String(), event.Actor})
	}
	firstPhoto := ""
	if len(detail.Photos) > 0 {
		firstPhoto = detail.Photos[0]
	}
	detail.publicIssue = publicIssueDTO(sqlc.GetPublicIssueRow{
		ID: row.ID, TicketCode: row.TicketCode, Category: row.Category, Severity: row.Severity,
		Status: row.Status, Lat: row.Lat, Lng: row.Lng, ReportCount: row.ReportCount,
		Summary: row.Summary, LocationLabel: row.LocationLabel, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, firstPhoto)
	return detail, nil
}

func adminIssueID(r *http.Request) sqlc.GetAdminIssueParams {
	id := chi.URLParam(r, "id")
	params := sqlc.GetAdminIssueParams{TicketCode: id}
	_ = params.IssueID.Scan(id)
	return params
}

func adminIssueError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Issue not found")
		return
	}
	publicInternalError(w)
}

func (h adminHandler) issue(w http.ResponseWriter, r *http.Request) {
	detail, err := loadAdminDetail(r.Context(), h.queries, adminIssueID(r))
	if err != nil {
		adminIssueError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h adminHandler) updateStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status           string  `json:"status"`
		Note             *string `json:"note"`
		ClearNeedsReview bool    `json:"clear_needs_review"`
	}
	if !adminJSON(w, r, &input) {
		return
	}
	if !slices.Contains(publicStatuses, input.Status) {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "Invalid status")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		publicInternalError(w)
		return
	}
	defer tx.Rollback(ctx)
	q := h.queries.WithTx(tx)
	params := adminIssueID(r)
	issue, err := q.LockAdminIssue(ctx, sqlc.LockAdminIssueParams(params))
	if err != nil {
		adminIssueError(w, err)
		return
	}
	if !domain.CanTransition(domain.IssueStatus(issue.Status), domain.IssueStatus(input.Status)) {
		WriteError(w, http.StatusConflict, "INVALID_TRANSITION", "Status transition is not allowed")
		return
	}
	if err := q.UpdateAdminIssueStatus(ctx, sqlc.UpdateAdminIssueStatusParams{
		IssueID: issue.ID, Status: input.Status, ClearNeedsReview: input.ClearNeedsReview,
	}); err != nil {
		publicInternalError(w)
		return
	}
	var note pgtype.Text
	if input.Note != nil {
		note = pgtype.Text{String: *input.Note, Valid: true}
	}
	username, _ := ctx.Value(adminUsernameKey{}).(string)
	if err := q.InsertAdminStatusEvent(ctx, sqlc.InsertAdminStatusEventParams{
		IssueID: issue.ID, FromStatus: pgtype.Text{String: issue.Status, Valid: true},
		ToStatus: input.Status, Actor: "admin:" + username, Note: note,
	}); err != nil {
		publicInternalError(w)
		return
	}
	detail, err := loadAdminDetail(ctx, q, sqlc.GetAdminIssueParams{IssueID: issue.ID})
	if err != nil {
		publicInternalError(w)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		publicInternalError(w)
		return
	}
	if h.notify != nil {
		notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		h.notify(notifyCtx, issue.ID, detail.TicketCode, input.Status)
	}
	writeJSON(w, http.StatusOK, detail)
}

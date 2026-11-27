package httpapi

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
)

var publicCategories = []string{"lampu_jalan", "jalan_rusak", "drainase", "infrastruktur_lain"}
var publicStatuses = []string{"baru", "terverifikasi", "diproses", "selesai", "ditolak", "dibuka_kembali"}
var publicSeverities = []string{"rendah", "sedang", "tinggi"}

type publicHandler struct {
	queries *sqlc.Queries
}

type publicIssue struct {
	ID            string    `json:"id"`
	TicketCode    string    `json:"ticket_code"`
	Category      string    `json:"category"`
	Severity      string    `json:"severity"`
	Status        string    `json:"status"`
	Lat           float64   `json:"lat"`
	Lng           float64   `json:"lng"`
	ReportCount   int32     `json:"report_count"`
	Summary       string    `json:"summary"`
	LocationLabel string    `json:"location_label"`
	PhotoURL      *string   `json:"photo_url"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type publicTimelineEvent struct {
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

type publicHeatPoint struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Weight    float64 `json:"weight"`
	RawWeight float64 `json:"raw_weight"`
}

func publicIssueDTO(row sqlc.GetPublicIssueRow, photo string) publicIssue {
	issue := publicIssue{
		ID: row.ID.String(), TicketCode: row.TicketCode, Category: row.Category,
		Severity: row.Severity, Status: row.Status, Lat: row.Lat, Lng: row.Lng,
		ReportCount: row.ReportCount, Summary: row.Summary, LocationLabel: row.LocationLabel,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if photo != "" {
		issue.PhotoURL = &photo
	}
	return issue
}

func publicText(text pgtype.Text) *string {
	if text.Valid {
		return &text.String
	}
	return nil
}

func publicFilters(query url.Values) (sqlc.ListPublicHeatmapPointsParams, error) {
	var filters sqlc.ListPublicHeatmapPointsParams
	if query.Has("bbox") {
		parts := strings.Split(query.Get("bbox"), ",")
		if len(parts) != 4 {
			return filters, errors.New("bbox must contain minLng,minLat,maxLng,maxLat")
		}
		var bounds [4]float64
		for i, part := range parts {
			value, err := strconv.ParseFloat(part, 64)
			limit := [4]float64{180, 90, 180, 90}[i]
			if err != nil || math.IsNaN(value) || math.Abs(value) > limit {
				return filters, errors.New("bbox coordinates must be within WGS84 bounds")
			}
			bounds[i] = value
		}
		if bounds[0] >= bounds[2] || bounds[1] >= bounds[3] {
			return filters, errors.New("bbox minimums must be less than maximums")
		}
		filters.HasBbox = true
		filters.MinLng, filters.MinLat, filters.MaxLng, filters.MaxLat = bounds[0], bounds[1], bounds[2], bounds[3]
	}
	var err error
	filters.Categories, err = publicFilter(query, "category", publicCategories)
	if err != nil {
		return filters, err
	}
	filters.Statuses, err = publicFilter(query, "status", publicStatuses)
	return filters, err
}

func publicFilter(query url.Values, key string, allowed []string) ([]string, error) {
	if !query.Has(key) {
		return []string{}, nil
	}
	values := strings.Split(query.Get(key), ",")
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			return nil, errors.New("invalid " + key + " filter")
		}
	}
	return values, nil
}

func publicQuery(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "Invalid query string")
	}
	return query, err == nil
}

func (h publicHandler) issues(w http.ResponseWriter, r *http.Request) {
	query, ok := publicQuery(w, r)
	if !ok {
		return
	}
	filters, err := publicFilters(query)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", err.Error())
		return
	}
	severities, err := publicFilter(query, "severity", publicSeverities)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", err.Error())
		return
	}
	limit, offset := int64(200), int64(0)
	if query.Has("limit") {
		limit, err = strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 || limit > 500 {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "limit must be an integer from 1 to 500")
			return
		}
	}
	if query.Has("offset") {
		offset, err = strconv.ParseInt(query.Get("offset"), 10, 64)
		if err != nil || offset < 0 {
			WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", "offset must be a nonnegative integer")
			return
		}
	}
	ctx := r.Context()
	params := sqlc.CountPublicIssuesParams{
		HasBbox: filters.HasBbox, MinLng: filters.MinLng, MinLat: filters.MinLat,
		MaxLng: filters.MaxLng, MaxLat: filters.MaxLat,
		Categories: filters.Categories, Statuses: filters.Statuses, Severities: severities,
	}
	total, err := h.queries.CountPublicIssues(ctx, params)
	if err != nil {
		publicInternalError(w)
		return
	}
	rows, err := h.queries.ListPublicIssues(ctx, sqlc.ListPublicIssuesParams{
		HasBbox: params.HasBbox, MinLng: params.MinLng, MinLat: params.MinLat,
		MaxLng: params.MaxLng, MaxLat: params.MaxLat,
		Categories: params.Categories, Statuses: params.Statuses, Severities: params.Severities,
		PageLimit: int32(limit), PageOffset: offset,
	})
	if err != nil {
		publicInternalError(w)
		return
	}
	items := make([]publicIssue, 0, len(rows))
	for _, row := range rows {
		items = append(items, publicIssueDTO(sqlc.GetPublicIssueRow{
			ID: row.ID, TicketCode: row.TicketCode, Category: row.Category, Severity: row.Severity,
			Status: row.Status, Lat: row.Lat, Lng: row.Lng, ReportCount: row.ReportCount,
			Summary: row.Summary, LocationLabel: row.LocationLabel, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}, row.PhotoUrl))
	}
	writeJSON(w, http.StatusOK, struct {
		Items []publicIssue `json:"items"`
		Total int64         `json:"total"`
	}{items, total})
}

func (h publicHandler) issue(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	params := sqlc.GetPublicIssueParams{TicketCode: id}
	_ = params.IssueID.Scan(id)
	ctx := r.Context()
	row, err := h.queries.GetPublicIssue(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Issue not found")
		return
	}
	if err != nil {
		publicInternalError(w)
		return
	}
	photos, err := h.queries.ListPublicIssuePhotos(ctx, row.ID)
	if err != nil {
		publicInternalError(w)
		return
	}
	photoURLs := make([]string, 0, len(photos))
	for _, photo := range photos {
		photoURLs = append(photoURLs, photo)
	}
	var firstPhoto string
	if len(photoURLs) > 0 {
		firstPhoto = photoURLs[0]
	}
	events, err := h.queries.ListPublicIssueTimeline(ctx, row.ID)
	if err != nil {
		publicInternalError(w)
		return
	}
	timeline := make([]publicTimelineEvent, 0, len(events))
	for _, event := range events {
		timeline = append(timeline, publicTimelineEvent{
			FromStatus: publicText(event.FromStatus), ToStatus: event.ToStatus,
			Note: publicText(event.Note), CreatedAt: event.CreatedAt.Time.UTC(),
		})
	}
	writeJSON(w, http.StatusOK, struct {
		publicIssue
		Photos   []string              `json:"photos"`
		Timeline []publicTimelineEvent `json:"timeline"`
	}{publicIssueDTO(row, firstPhoto), photoURLs, timeline})
}

func (h publicHandler) heatmap(w http.ResponseWriter, r *http.Request) {
	query, ok := publicQuery(w, r)
	if !ok {
		return
	}
	filters, err := publicFilters(query)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PARAMETER", err.Error())
		return
	}
	if len(filters.Statuses) == 0 {
		filters.Statuses = []string{"baru", "terverifikasi", "diproses", "dibuka_kembali"}
	}
	rows, err := h.queries.ListPublicHeatmapPoints(r.Context(), filters)
	if err != nil {
		publicInternalError(w)
		return
	}
	var maxWeight float64
	for _, row := range rows {
		maxWeight = max(maxWeight, row.RawWeight)
	}
	points := make([]publicHeatPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, publicHeatPoint{row.Lat, row.Lng, max(0.15, row.RawWeight/maxWeight), row.RawWeight})
	}
	writeJSON(w, http.StatusOK, struct {
		Points []publicHeatPoint `json:"points"`
	}{points})
}

func (h publicHandler) stats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := h.queries.GetPublicResolutionStats(ctx)
	if err != nil {
		publicInternalError(w)
		return
	}
	rows, err := h.queries.GetPublicIssueCounts(ctx)
	if err != nil {
		publicInternalError(w)
		return
	}
	byStatus, byCategory := make(map[string]int64), make(map[string]int64)
	for _, status := range publicStatuses {
		byStatus[status] = 0
	}
	for _, category := range publicCategories {
		byCategory[category] = 0
	}
	for _, row := range rows {
		byStatus[row.Status] += row.IssueCount
		byCategory[row.Category] += row.IssueCount
	}
	writeJSON(w, http.StatusOK, struct {
		TotalIssues        int64            `json:"total_issues"`
		ByStatus           map[string]int64 `json:"by_status"`
		ByCategory         map[string]int64 `json:"by_category"`
		AvgResolutionHours float64          `json:"avg_resolution_hours"`
	}{stats.TotalIssues, byStatus, byCategory, stats.AvgResolutionHours})
}

func publicInternalError(w http.ResponseWriter) {
	WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
}

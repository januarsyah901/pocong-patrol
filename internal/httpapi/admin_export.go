package httpapi

import (
	"encoding/csv"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var exportHeader = []string{
	"ticket_code", "category", "severity", "status", "report_count", "summary",
	"location_label", "lat", "lng", "needs_review", "created_at", "resolved_at",
}

// Keep these predicates and ordering aligned with ListAdminIssues. The export
// selects issue fields only and consumes the result without buffering all rows.
const exportIssuesSQL = `
SELECT i.ticket_code, i.category, i.severity, i.status, i.report_count, i.summary, i.location_label,
    ST_Y(i.centroid::geometry), ST_X(i.centroid::geometry), i.needs_review, i.created_at, i.resolved_at
FROM issues i
WHERE (cardinality($1::text[]) = 0 OR i.category = ANY($1))
    AND (cardinality($2::text[]) = 0 OR i.status = ANY($2))
    AND (cardinality($3::text[]) = 0 OR i.severity = ANY($3))
    AND ($4::boolean IS NULL OR i.needs_review = $4)
ORDER BY
    CASE WHEN $5::text = 'severity_desc' THEN
        CASE i.severity WHEN 'tinggi' THEN 3 WHEN 'sedang' THEN 2 ELSE 1 END END DESC,
    CASE WHEN $5 = 'reports_desc' THEN i.report_count END DESC,
    CASE WHEN $5 = 'oldest' THEN i.created_at END ASC,
    CASE WHEN $5 = 'needs_review' THEN i.needs_review END DESC,
    i.created_at DESC, i.id
LIMIT $6::integer OFFSET $7::bigint`

// Summaries and location labels can include citizen text even though they live
// on issues. Export only recognized infrastructure terms and public place names.
var exportVocabulary = regexp.MustCompile(`(?i)^(?:[\t\r\n ,."':;()/\-]|\b(?:` +
	`ada|air|amblas|aspal|bahaya|bekas|bocor|bolong|buntu|dalam|dan|dekat|depan|di|drainase|fasilitas|gang|gelap|got|hilang|infrastruktur|jalan|jembatan|jl|kabel|kecil|lain|lampu|longsor|lubang|mati|mampet|patah|pin|pju|rambu|retak|ringan|roboh|rusak|saluran|selokan|sudah|terbuka|tersumbat|tiang|tidak|trotoar|tutup|umum|whatsapp|` +
	`condongcatur|depok|gamping|kaliurang|maguwoharjo|mlati|ngaglik|ngemplak|pakem|sleman|yogyakarta` +
	`)\b)+$`)

func exportText(text string) string {
	if text == "" {
		return ""
	}
	if !exportVocabulary.MatchString(text) {
		return "[disunting]"
	}
	// A leading minus sign can turn otherwise safe text into a spreadsheet formula.
	if strings.HasPrefix(strings.TrimSpace(text), "-") {
		return "'" + text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func (h adminHandler) exportCSV(w http.ResponseWriter, r *http.Request) {
	params, ok := adminIssueFilters(w, r)
	if !ok {
		return
	}
	// A NULL limit exports all matching rows unless the caller asks for a page.
	limit := pgtype.Int4{Int32: params.PageLimit, Valid: r.URL.Query().Has("limit")}
	rows, err := h.exportDB.Query(r.Context(), exportIssuesSQL, params.Categories, params.Statuses,
		params.Severities, params.NeedsReview, params.SortKey, limit, params.PageOffset)
	if err != nil {
		publicInternalError(w)
		return
	}
	defer rows.Close()
	hasRow := rows.Next()
	if !hasRow && rows.Err() != nil {
		publicInternalError(w)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pocong-patrol-issues.csv"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	writer := csv.NewWriter(w)
	writer.UseCRLF = true
	if err := writer.Write(exportHeader); err != nil {
		panic(http.ErrAbortHandler)
	}
	for ; hasRow; hasRow = rows.Next() {
		var ticket, category, severity, status, summary, location string
		var count int32
		var lat, lng float64
		var review bool
		var created time.Time
		var resolved pgtype.Timestamptz
		if err := rows.Scan(&ticket, &category, &severity, &status, &count, &summary, &location,
			&lat, &lng, &review, &created, &resolved); err != nil {
			panic(http.ErrAbortHandler)
		}
		resolvedAt := ""
		if resolved.Valid {
			resolvedAt = resolved.Time.UTC().Format(time.RFC3339Nano)
		}
		if err := writer.Write([]string{
			ticket, category, severity, status, strconv.FormatInt(int64(count), 10),
			exportText(summary), exportText(location),
			strconv.FormatFloat(lat, 'f', -1, 64), strconv.FormatFloat(lng, 'f', -1, 64),
			strconv.FormatBool(review), created.UTC().Format(time.RFC3339Nano), resolvedAt,
		}); err != nil {
			panic(http.ErrAbortHandler)
		}
	}
	if rows.Err() != nil {
		panic(http.ErrAbortHandler)
	}
	writer.Flush()
	if writer.Error() != nil {
		panic(http.ErrAbortHandler)
	}
}

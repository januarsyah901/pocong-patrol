-- name: GetAdminCredentials :one
SELECT username, password_hash FROM admins WHERE username = $1;

-- name: ListAdminIssues :many
SELECT i.id, i.ticket_code, i.category, i.severity, i.status,
    ST_Y(i.centroid::geometry)::float8 AS lat, ST_X(i.centroid::geometry)::float8 AS lng,
    i.report_count, i.summary, i.location_label, i.created_at, i.updated_at, i.needs_review,
    (extract(epoch FROM (now() - i.created_at)) / 3600)::float8 AS age_hours,
    coalesce((SELECT r.photo_url FROM reports r WHERE r.issue_id = i.id
        AND r.photo_url ~ '^/uploads/[a-f0-9-]{36}\.(jpg|png|webp)$'
        ORDER BY r.created_at DESC, r.id DESC LIMIT 1), '')::text AS latest_photo_url
FROM issues i
WHERE (cardinality(sqlc.arg(categories)::text[]) = 0 OR i.category = ANY(sqlc.arg(categories)::text[]))
    AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR i.status = ANY(sqlc.arg(statuses)::text[]))
    AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR i.severity = ANY(sqlc.arg(severities)::text[]))
    AND (sqlc.narg(needs_review)::boolean IS NULL OR i.needs_review = sqlc.narg(needs_review)::boolean)
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'severity_desc' THEN
        CASE i.severity WHEN 'tinggi' THEN 3 WHEN 'sedang' THEN 2 ELSE 1 END END DESC,
    CASE WHEN sqlc.arg(sort_key)::text = 'reports_desc' THEN i.report_count END DESC,
    CASE WHEN sqlc.arg(sort_key)::text = 'oldest' THEN i.created_at END ASC,
    CASE WHEN sqlc.arg(sort_key)::text = 'needs_review' THEN i.needs_review END DESC,
    i.created_at DESC, i.id
LIMIT sqlc.arg(page_limit)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: CountAdminIssues :one
SELECT count(*) FROM issues i
WHERE (cardinality(sqlc.arg(categories)::text[]) = 0 OR i.category = ANY(sqlc.arg(categories)::text[]))
    AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR i.status = ANY(sqlc.arg(statuses)::text[]))
    AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR i.severity = ANY(sqlc.arg(severities)::text[]))
    AND (sqlc.narg(needs_review)::boolean IS NULL OR i.needs_review = sqlc.narg(needs_review)::boolean);

-- name: GetAdminIssue :one
SELECT id, ticket_code, category, severity, status, report_count, summary, location_label,
    centroid_source, needs_review, created_at, updated_at, resolved_at,
    ST_Y(centroid::geometry)::float8 AS lat, ST_X(centroid::geometry)::float8 AS lng
FROM issues WHERE id = sqlc.narg(issue_id)::uuid OR ticket_code = sqlc.arg(ticket_code)::text;

-- name: ListAdminReports :many
SELECT id, raw_text,
    (geom IS NOT NULL)::boolean AS has_location, coalesce(ST_Y(geom::geometry), 0)::float8 AS lat,
    coalesce(ST_X(geom::geometry), 0)::float8 AS lng,
    geo_source, CASE WHEN photo_url ~ '^/uploads/[a-f0-9-]{36}\.(jpg|png|webp)$'
        THEN photo_url ELSE '' END::text AS photo_url,
    confidence, needs_review, created_at
FROM reports WHERE issue_id = $1 ORDER BY created_at, id;

-- name: ListAdminStatusEvents :many
SELECT id, from_status, to_status, actor, note, created_at
FROM status_events WHERE issue_id = $1 ORDER BY created_at, id;

-- name: LockAdminIssue :one
SELECT id, status FROM issues
WHERE id = sqlc.narg(issue_id)::uuid OR ticket_code = sqlc.arg(ticket_code)::text FOR UPDATE;

-- name: UpdateAdminIssueStatus :exec
UPDATE issues SET status = sqlc.arg(status)::text, updated_at = statement_timestamp(),
    resolved_at = CASE WHEN sqlc.arg(status)::text = 'selesai' THEN statement_timestamp() ELSE NULL END,
    needs_review = needs_review AND NOT sqlc.arg(clear_needs_review)::boolean
WHERE id = sqlc.arg(issue_id);

-- name: InsertAdminStatusEvent :exec
INSERT INTO status_events (issue_id, from_status, to_status, actor, note, created_at)
VALUES ($1, $2, $3, $4, $5, statement_timestamp());

-- name: ListPublicIssues :many
SELECT i.id, i.ticket_code, i.category, i.severity, i.status,
    ST_Y(i.centroid::geometry)::float8 AS lat, ST_X(i.centroid::geometry)::float8 AS lng,
    i.report_count, i.summary, i.location_label, i.created_at, i.updated_at,
    coalesce((SELECT r.photo_url FROM reports r WHERE r.issue_id = i.id
        AND r.photo_url ~ '^/uploads/[a-f0-9-]{36}\.(jpg|png|webp)$'
        ORDER BY r.created_at, r.id LIMIT 1), '')::text AS photo_url
FROM issues i
WHERE (NOT sqlc.arg(has_bbox)::boolean OR i.centroid::geometry && ST_MakeEnvelope(
    sqlc.arg(min_lng)::float8, sqlc.arg(min_lat)::float8, sqlc.arg(max_lng)::float8, sqlc.arg(max_lat)::float8, 4326))
    AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR i.category = ANY(sqlc.arg(categories)::text[]))
    AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR i.status = ANY(sqlc.arg(statuses)::text[]))
    AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR i.severity = ANY(sqlc.arg(severities)::text[]))
ORDER BY i.created_at DESC, i.id
LIMIT sqlc.arg(page_limit)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: CountPublicIssues :one
SELECT count(*) FROM issues i
WHERE (NOT sqlc.arg(has_bbox)::boolean OR i.centroid::geometry && ST_MakeEnvelope(
    sqlc.arg(min_lng)::float8, sqlc.arg(min_lat)::float8, sqlc.arg(max_lng)::float8, sqlc.arg(max_lat)::float8, 4326))
    AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR i.category = ANY(sqlc.arg(categories)::text[]))
    AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR i.status = ANY(sqlc.arg(statuses)::text[]))
    AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR i.severity = ANY(sqlc.arg(severities)::text[]));

-- name: GetPublicIssue :one
SELECT id, ticket_code, category, severity, status,
    ST_Y(centroid::geometry)::float8 AS lat, ST_X(centroid::geometry)::float8 AS lng,
    report_count, summary, location_label, created_at, updated_at
FROM issues
WHERE id = sqlc.narg(issue_id)::uuid OR ticket_code = sqlc.arg(ticket_code)::text;

-- name: ListPublicIssuePhotos :many
SELECT photo_url::text FROM reports
WHERE issue_id = $1 AND photo_url ~ '^/uploads/[a-f0-9-]{36}\.(jpg|png|webp)$'
ORDER BY created_at, id;

-- name: ListPublicIssueTimeline :many
SELECT from_status, to_status, note, created_at FROM status_events
WHERE issue_id = $1 ORDER BY created_at, id;

-- name: ListPublicHeatmapPoints :many
SELECT ST_Y(centroid::geometry)::float8 AS lat, ST_X(centroid::geometry)::float8 AS lng,
    (report_count * CASE severity WHEN 'tinggi' THEN 3.5 WHEN 'sedang' THEN 2.0 ELSE 1.0 END)::float8 AS raw_weight
FROM issues
WHERE (NOT sqlc.arg(has_bbox)::boolean OR centroid::geometry && ST_MakeEnvelope(
    sqlc.arg(min_lng)::float8, sqlc.arg(min_lat)::float8, sqlc.arg(max_lng)::float8, sqlc.arg(max_lat)::float8, 4326))
    AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR category = ANY(sqlc.arg(categories)::text[]))
    AND status = ANY(sqlc.arg(statuses)::text[]);

-- name: GetPublicResolutionStats :one
SELECT count(*) AS total_issues,
    coalesce(avg(extract(epoch FROM (resolved_at - created_at)) / 3600), 0)::float8 AS avg_resolution_hours
FROM issues;

-- name: GetPublicIssueCounts :many
SELECT category, status, count(*) AS issue_count
FROM issues GROUP BY category, status;

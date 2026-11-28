-- name: CreateIntakeIssue :one
INSERT INTO issues (ticket_code, category, severity, status, centroid, centroid_source,
    report_count, summary, location_label, needs_review)
VALUES (sqlc.arg(ticket_code), sqlc.arg(category), sqlc.arg(severity), 'baru',
    ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::double precision, sqlc.arg(lat)::double precision), 4326)::geography,
    sqlc.arg(centroid_source), 1, sqlc.arg(summary), sqlc.arg(location_label), sqlc.arg(needs_review))
ON CONFLICT (ticket_code) DO NOTHING
RETURNING id;

-- name: InsertIntakeReport :exec
INSERT INTO reports (issue_id, reporter_id, wamid, raw_text, geom, geo_source, photo_url, confidence, needs_review, reply_to_enc)
VALUES (sqlc.arg(issue_id), sqlc.arg(reporter_id), sqlc.arg(wamid), sqlc.narg(raw_text),
    ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::double precision, sqlc.arg(lat)::double precision), 4326)::geography,
    sqlc.arg(geo_source), sqlc.narg(photo_url), sqlc.arg(confidence), sqlc.arg(needs_review), sqlc.narg(reply_to_enc));

-- name: InsertIntakeStatusEvent :exec
INSERT INTO status_events (issue_id, from_status, to_status, actor)
VALUES ($1, NULL, 'baru', 'system:intake');

-- name: IsFirstReporterJob :one
SELECT NOT EXISTS (
    SELECT 1 FROM jobs WHERE reporter_id = sqlc.arg(reporter_id) AND id < sqlc.arg(job_id)
)::boolean;

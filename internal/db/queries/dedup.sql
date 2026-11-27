-- name: LockDedupCell :exec
SELECT pg_advisory_xact_lock(sqlc.arg(lock_key)::bigint);

-- name: FindDedupCandidate :one
SELECT id, ticket_code, severity, status, centroid_source, report_count
FROM issues
WHERE category = sqlc.arg(category)
  AND (status NOT IN ('selesai', 'ditolak')
       OR (status = 'selesai' AND resolved_at > NOW() - INTERVAL '7 days'))
  AND ST_DWithin(centroid,
      ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::double precision, sqlc.arg(lat)::double precision), 4326)::geography, 30)
ORDER BY ST_Distance(centroid,
    ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::double precision, sqlc.arg(lat)::double precision), 4326)::geography), id
LIMIT 1 FOR UPDATE;

-- name: HasIssueReporter :one
SELECT EXISTS (
    SELECT 1 FROM reports WHERE issue_id = sqlc.arg(issue_id) AND reporter_id = sqlc.arg(reporter_id)
)::boolean;

-- name: UpdateMergedIssue :exec
UPDATE issues
SET report_count = sqlc.arg(report_count),
    severity = sqlc.arg(severity),
    centroid = CASE WHEN sqlc.arg(refine_centroid)::boolean THEN
        ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::double precision, sqlc.arg(lat)::double precision), 4326)::geography
        ELSE centroid END,
    centroid_source = CASE WHEN sqlc.arg(refine_centroid) THEN 'pin' ELSE centroid_source END,
    needs_review = needs_review OR sqlc.arg(report_needs_review)::boolean,
    status = sqlc.arg(status),
    resolved_at = CASE WHEN sqlc.arg(status) = 'dibuka_kembali' THEN NULL ELSE resolved_at END,
    updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: InsertDedupStatusEvent :exec
INSERT INTO status_events (issue_id, from_status, to_status, actor)
VALUES ($1, $2, $3, $4);

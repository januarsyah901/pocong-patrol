-- name: CountRecentReports :one
SELECT count(*) FROM reports
WHERE reporter_id = $1 AND created_at >= now() - interval '24 hours';

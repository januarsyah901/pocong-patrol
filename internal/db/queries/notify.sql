-- name: ListStatusNotificationRecipients :many
SELECT DISTINCT ON (r.reporter_id)
    r.created_at AS reported_at, j.created_at AS message_at, r.reply_to_enc
FROM reports r
LEFT JOIN jobs j ON j.wamid = r.wamid AND j.reporter_id = r.reporter_id
WHERE r.issue_id = $1
ORDER BY r.reporter_id, r.created_at DESC, r.id DESC;

-- name: ClearExpiredReportReplies :exec
UPDATE reports SET reply_to_enc = NULL
WHERE reply_to_enc IS NOT NULL AND (
    created_at <= statement_timestamp() - interval '24 hours'
    OR EXISTS (SELECT 1 FROM jobs j WHERE j.wamid = reports.wamid
        AND j.created_at <= statement_timestamp() - interval '24 hours')
);

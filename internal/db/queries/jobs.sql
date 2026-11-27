-- name: UpsertReporter :one
INSERT INTO reporters (phone_hash)
VALUES ($1)
ON CONFLICT (phone_hash) DO UPDATE SET phone_hash = EXCLUDED.phone_hash
RETURNING *;

-- name: EnqueueJob :one
INSERT INTO jobs (wamid, reporter_id, payload, reply_to_enc)
VALUES ($1, $2, $3, $4)
ON CONFLICT (wamid) DO NOTHING
RETURNING *;

-- name: ClaimJob :one
UPDATE jobs
SET status = 'processing', attempts = attempts + 1
WHERE id = (
    SELECT candidate.id FROM jobs AS candidate
    WHERE candidate.status = 'pending' AND candidate.attempts < 3
      AND NOT EXISTS (
          SELECT 1 FROM jobs AS earlier
          WHERE earlier.reporter_id = candidate.reporter_id AND earlier.id < candidate.id
            AND earlier.status = 'pending' AND earlier.attempts < 3
      )
    ORDER BY candidate.id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: CompleteJob :exec
UPDATE jobs
SET status = 'done', last_error = NULL, processed_at = now(), reply_to_enc = NULL
WHERE id = $1 AND status = 'processing';

-- name: FailJob :exec
UPDATE jobs
SET status = CASE WHEN attempts >= 3 THEN 'failed' ELSE 'pending' END,
    last_error = $2,
    processed_at = CASE WHEN attempts >= 3 THEN now() ELSE NULL END,
    reply_to_enc = CASE WHEN attempts >= 3 THEN NULL ELSE reply_to_enc END
WHERE id = $1 AND status = 'processing';

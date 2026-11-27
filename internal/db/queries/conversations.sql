-- name: EnsureConversation :exec
INSERT INTO conversations (reporter_id) VALUES ($1)
ON CONFLICT (reporter_id) DO NOTHING;

-- name: LockConversation :one
SELECT * FROM conversations WHERE reporter_id = $1 FOR UPDATE;

-- name: SaveConversationDraft :exec
UPDATE conversations
SET state = 'AWAITING_LOCATION',
    draft_text = $2,
    draft_media = $3,
    draft_extraction = $4,
    draft_needs_review = $5,
    reply_to_enc = $6,
    expires_at = statement_timestamp() + interval '15 minutes',
    updated_at = statement_timestamp()
WHERE reporter_id = $1;

-- name: ResetConversation :exec
UPDATE conversations
SET state = $2,
    draft_text = NULL,
    draft_media = NULL,
    draft_extraction = NULL,
    draft_needs_review = false,
    reply_to_enc = NULL,
    expires_at = NULL,
    updated_at = statement_timestamp()
WHERE reporter_id = $1;

-- name: ListExpiredConversationIDs :many
SELECT reporter_id FROM conversations
WHERE state = 'AWAITING_LOCATION' AND expires_at <= NOW()
ORDER BY expires_at;

-- name: LockExpiredConversation :one
SELECT * FROM conversations
WHERE reporter_id = $1 AND state = 'AWAITING_LOCATION' AND expires_at <= NOW()
FOR UPDATE SKIP LOCKED;

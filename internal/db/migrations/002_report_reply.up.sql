ALTER TABLE reports ADD COLUMN reply_to_enc bytea;
CREATE INDEX idx_reports_reply_expiry ON reports (created_at) WHERE reply_to_enc IS NOT NULL;

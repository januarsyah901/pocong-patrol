CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE reporters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_hash text NOT NULL UNIQUE CHECK (phone_hash ~ '^[0-9a-f]{64}$'),
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE conversations (
    reporter_id uuid PRIMARY KEY REFERENCES reporters(id),
    state text NOT NULL DEFAULT 'IDLE'
        CHECK (state IN ('IDLE', 'EXTRACTING', 'AWAITING_LOCATION', 'CONFIRMED')),
    draft_text text,
    draft_media text,
    draft_extraction jsonb,
    draft_needs_review boolean NOT NULL DEFAULT false,
    reply_to_enc bytea CHECK (reply_to_enc IS NULL OR state = 'AWAITING_LOCATION'),
    expires_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE issues (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_code text NOT NULL CHECK (ticket_code ~ '^PP-[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}$'),
    category text NOT NULL CHECK (category IN ('lampu_jalan', 'jalan_rusak', 'drainase', 'infrastruktur_lain')),
    severity text NOT NULL CHECK (severity IN ('rendah', 'sedang', 'tinggi')),
    status text NOT NULL DEFAULT 'baru'
        CHECK (status IN ('baru', 'terverifikasi', 'diproses', 'selesai', 'ditolak', 'dibuka_kembali')),
    centroid geography(Point, 4326) NOT NULL,
    centroid_source text NOT NULL CHECK (centroid_source IN ('pin', 'geocoded', 'unknown')),
    report_count integer NOT NULL DEFAULT 1 CHECK (report_count >= 1),
    summary text NOT NULL,
    location_label text NOT NULL,
    needs_review boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz
);

CREATE TABLE reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id uuid NOT NULL REFERENCES issues(id),
    reporter_id uuid NOT NULL REFERENCES reporters(id),
    wamid text NOT NULL,
    raw_text text,
    geom geography(Point, 4326),
    geo_source text NOT NULL CHECK (geo_source IN ('pin', 'geocoded', 'unknown')),
    photo_url text,
    confidence double precision NOT NULL CHECK (confidence BETWEEN 0 AND 1),
    needs_review boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE status_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id uuid NOT NULL REFERENCES issues(id),
    from_status text CHECK (from_status IN ('baru', 'terverifikasi', 'diproses', 'selesai', 'ditolak', 'dibuka_kembali')),
    to_status text NOT NULL CHECK (to_status IN ('baru', 'terverifikasi', 'diproses', 'selesai', 'ditolak', 'dibuka_kembali')),
    actor text NOT NULL,
    note text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admins (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username text UNIQUE NOT NULL,
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE jobs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    wamid text NOT NULL,
    reporter_id uuid NOT NULL REFERENCES reporters(id),
    payload jsonb NOT NULL,
    reply_to_enc bytea,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'done', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    CHECK (status NOT IN ('done', 'failed') OR reply_to_enc IS NULL)
);

CREATE TABLE geocode_cache (
    query_norm text PRIMARY KEY,
    found boolean NOT NULL,
    lat double precision CHECK (lat BETWEEN -90 AND 90),
    lng double precision CHECK (lng BETWEEN -180 AND 180),
    display_name text,
    expires_at timestamptz NOT NULL,
    CHECK (NOT found OR (lat IS NOT NULL AND lng IS NOT NULL))
);

CREATE INDEX idx_issues_centroid_gist ON issues USING gist (centroid);
CREATE INDEX idx_reports_geom_gist ON reports USING gist (geom);
CREATE INDEX idx_issues_cat_status ON issues (category, status);
CREATE INDEX idx_issues_severity_created ON issues (severity, created_at DESC);
CREATE UNIQUE INDEX idx_issues_ticket_code ON issues (ticket_code);
CREATE UNIQUE INDEX idx_reports_wamid ON reports (wamid);
CREATE INDEX idx_reports_issue_reporter ON reports (issue_id, reporter_id);
CREATE INDEX idx_reports_reporter_created ON reports (reporter_id, created_at DESC);
CREATE INDEX idx_status_events_issue_created ON status_events (issue_id, created_at ASC);
CREATE INDEX idx_jobs_pending ON jobs (id) WHERE status = 'pending';
CREATE INDEX idx_conversations_expiring ON conversations (expires_at) WHERE state = 'AWAITING_LOCATION';
CREATE UNIQUE INDEX idx_jobs_wamid ON jobs (wamid);

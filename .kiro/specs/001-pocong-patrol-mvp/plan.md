# Implementation Plan: Pocong Patrol MVP

**Feature Directory**: .kiro/specs/001-pocong-patrol-mvp
**Spec Reference**: .kiro/specs/001-pocong-patrol-mvp/spec.md
**Created**: 2026-11-27
**Status**: Ready for Task Breakdown (/speckit-tasks)
**Target Category**: Kiroween 2026 — Frankenstein (Go + PostgreSQL/PostGIS + LLM + WhatsApp Cloud API)

# 1. Summary

Pocong Patrol is a single-binary Go web service paired with PostgreSQL 16 + PostGIS 3 and a lightweight vanilla HTML/JS + Leaflet frontend. Incoming WhatsApp Cloud API webhooks are cryptographically verified, acknowledged immediately (200 OK), and persisted into a durable PostgreSQL job queue (FOR UPDATE SKIP LOCKED) processed by a bounded Go worker pool. Workers run a pluggable structured-output LLM extractor (with keyword-based degraded fallback), resolve coordinates via WhatsApp location pin or bounding-box-constrained Nominatim geocoding, perform transactional PostGIS ST_DWithin(30m) spatial deduplication and auto-verification, and publish results to a public "ronda malam" map and JWT-protected admin dashboard.

# 2. Technical Context

| Dimension | Decision |
| --- | --- |
| **Language / Runtime** | Go 1.23+ (net/http + go-chi/chi/v5) |
| **Database & Spatial Engine** | PostgreSQL 16 + PostGIS 3.4 (postgis/postgis:16-3.4-alpine) |
| **DB Driver & Query Layer** | pgx/v5 (pgxpool) + sqlc generated type-safe queries + golang-migrate (or goose) SQL migrations |
| **Async Processing & Queue** | PostgreSQL jobs table (FOR UPDATE SKIP LOCKED) + bounded Go worker pool (4 workers) + 60s expiry sweeper goroutine |
| **Messaging Channel** | WhatsApp Cloud API (Meta Graph API v21.0+) with HMAC-SHA256 webhook verification |
| **LLM Extraction** | Pluggable Extractor interface; fast structured-output model (configurable via OpenAI-compatible/Anthropic/Gemini adapter) + deterministic keyword fallback |
| **Geocoding** | OpenStreetMap Nominatim (viewbox + bounded=1 restricted to pilot area), 1 req/s limiter + PostgreSQL geocode_cache |
| **Frontend** | Vanilla HTML5, CSS3, ES6 JS + Leaflet 1.9 + leaflet.heat (embedded via Go embed.FS, zero npm build pipeline) |
| **Media Storage** | Local volume (/data/uploads) behind MediaStore interface (JPEG/PNG/WebP, ≤ 5 MB, UUIDv4 filenames) |
| **Authentication & Hashing** | bcrypt (cost 12) for admin passwords; HS256 JWT (2h TTL) for admin sessions; HMAC-SHA256 + server pepper for citizen phone_hash |
| **Deployment & Local Dev** | Docker Compose (app + db) + Cloudflare Tunnel / ngrok for live Meta webhook; local signed-webhook CLI simulator (cmd/sim) |
| **Testing Strategy** | Go testing unit tests, PostGIS integration tests (Docker test DB), 30-message Indonesian extraction/dedup eval harness (cmd/eval) |
| **Performance Targets** | Webhook ack < 500 ms p95; citizen reply ≤ 10 s p95; map publish ≤ 30 s; public map load < 2 s (≤ 500 issues); ST_DWithin < 50 ms at 10k issues |
| **Pilot Area Default** | Sleman / Jl. Kaliurang corridor, Yogyakarta (configurable bbox: 110.3500,-7.7900,110.4500,-7.6600) |

# 3. Constitution Check

## Pre-Design & Post-Design Gate Evaluation

| Constitution Principle | Pre-Design Status | Post-Design Status | Enforcement Mechanism |
| --- | --- | --- | --- |
| **Kiroween 2026 Compliance** |  |  | New public GitHub repo + OSI LICENSE; specs tracked in .kiro/specs/001-pocong-patrol-mvp/; built with Kiro CLI ahead of 4 Dec 2026 14:00 PT. |
| **Frankenstein Architecture** |  |  | Go backend, PostgreSQL/PostGIS spatial engine, pluggable LLM extractor, and WhatsApp Cloud API wired in one Docker Compose stack. |
| **Solo Dev & 7-Day Scope** |  |  | Zero frontend build tooling; Postgres doubles as DB, spatial engine, queue, and geocode cache (no Redis/RabbitMQ/S3 overhead). P1 Must items isolated from P2/P3. |
| **Demo-First Reliability** |  |  | LLM_DISABLED=true toggle for live degraded-mode demo; WHATSAPP_DRY_RUN=true + signed cmd/sim CLI for offline fallback; cmd/seed loads ≥ 20 realistic Sleman issues. |
| **Privacy & Accessibility** |  |  | phone_hash everywhere in domain tables; ephemeral AES-256-GCM encrypted reply address purged after send/expiry; WCAG AA ≥ 4.5:1 dark palette; shape+icon SVG markers; 360 px responsive layout. |

*No violations or complexity waivers required.*

# 4. Phase 0: Architecture & Technical Research Decisions

## R-01: Async Job Queue Strategy

- **Decision**: Use a PostgreSQL jobs table polled via SELECT ... FOR UPDATE SKIP LOCKED by a bounded Go worker pool (4 workers).

- **Rationale**: Eliminates external broker ops (Redis/RabbitMQ) for a solo 7-day build while guaranteeing durability across container restarts (unlike in-memory Go channels) and supporting graceful shutdown.

- **Alternatives Considered**: In-memory Go buffered channel (loses queued reports on restart); Redis Streams / Asynq (extra container and dependency for zero hackathon gain).

## R-02: Zero-Plaintext Phone Privacy vs. Async Reply & 15-Minute Timeout

- **Decision**: Never store raw phone numbers in reporters, issues, reports, status_events, or public APIs (use phone_hash = HMAC-SHA256(PHONE_PEPPER, e164_phone)). To support durable async worker replies and 15-minute AWAITING_LOCATION timeout alerts without breaking zero-plaintext rules, store an **AES-256-GCM encrypted** reply_to_enc (using REPLY_ENC_KEY) transiently on the jobs row (zeroed/deleted when job completes) and on conversations ONLY while state = 'AWAITING_LOCATION' (cleared to NULL on completion, cancel, or expiry).

- **Rationale**: Satisfies strict PII non-storage in all domain/public tables while preserving restart-safe async delivery and FR-005 timeout notifications.

- **Alternatives Considered**: Keeping phone purely in process RAM map (fails if app restarts during a 15-minute AWAITING_LOCATION wait); storing raw phone in reporters (violates PRD 5.3 & FR-024).

## R-03: LLM Provider Abstraction & Prompt-Injection Defense

- **Decision**: Define a minimal Go Extractor interface with two implementations: HTTPJSONExtractor (provider-agnostic via env config supporting OpenAI-compatible JSON Schema / Gemini / Claude Haiku structured outputs) and KeywordFallbackExtractor. Wrap raw citizen input inside explicit XML-style data delimiters (<citizen_message>...</citizen_message>) in the user prompt, keep system instructions strictly separated, grant the LLM zero tools/DB access, validate every field/enum in Go, enforce an 8 s timeout + 1 retry, and fall back to KeywordFallbackExtractor (needs_review = true).

- **Rationale**: Allows instant provider swapping based on available hackathon credits/latency while guaranteeing FR-011 degraded continuity and FR-026 injection isolation.

- **Alternatives Considered**: Function-calling/agentic LLM with DB tools (high prompt-injection blast radius, violates FR-026); hardcoded single-vendor SDK (fragile if quota runs out).

## R-04: Spatial Deduplication Concurrency & Centroid Anchor

- **Decision**: Execute deduplication inside a PostgreSQL transaction using ST_DWithin(centroid, ST_SetSRID(ST_MakePoint($lon,$lat),4326)::geography, 30) ordered by ST_Distance ASC LIMIT 1 FOR UPDATE, preceded by a coarse category-level or geohash-grid pg_advisory_xact_lock when creating new issues. If a pin-sourced report merges into a geocoded-sourced issue, refine issues.centroid to the pin coordinate; otherwise retain the representative point.

- **Rationale**: Prevents race conditions when two citizens report the same streetlight simultaneously, guarantees < 50 ms GiST lookup even at 10k issues, and progressively improves spatial accuracy when pins arrive.

- **Alternatives Considered**: Application-layer Haversine scan (slow, defeats PostGIS Frankenstein showcase); PostGIS ST_ClusterDBSCAN batch job (not real-time per incoming report).

## R-05: Geocoding Reliability & Rate-Limit Stewardship

- **Decision**: Query OpenStreetMap Nominatim with viewbox=<pilot_bbox>&bounded=1&countrycodes=id&format=jsonv2&limit=1, a compliant custom User-Agent, a global token-bucket limiter (1 req/sec), a 5 s HTTP timeout, and a normalized text lookup cache (geocode_cache table, 30-day TTL). Verify the returned (lat, lon) lies inside the configured pilot polygon/bbox before accepting; otherwise transition to AWAITING_LOCATION.

- **Rationale**: Respects Nominatim's free-tier policy, slashes repeat-street latency (e.g., *"Jl. Kaliurang km 5"*), and prevents wild cross-island mis-geocoding.

- **Alternatives Considered**: Paid Google Maps Geocoding API (billing friction for solo hackathon); uncached Nominatim calls (risks HTTP 429 during demo/eval).

## R-06: Frontend Rendering & "Ronda Malam" Accessibility

- **Decision**: Serve static HTML/CSS/JS directly from the Go binary (/ public map, /admin dashboard) using Leaflet 1.9 + leaflet.heat and dark-mode OSM tiles (CartoDB Dark Matter with fallback to CSS-inverted OSM tiles). Use inline custom SVG markers combining distinct shapes + symbols per status (e.g., glowing lantern/ghost silhouettes with circle/triangle/square/check badges) scaled by report_count (1, 2–4, 5+), paired with a high-contrast palette (primary text #F8FAFC on #0F172A, ratio > 13:1; secondary #CBD5E1, ratio > 9:1; accent streetlight yellow #FACC15 on dark surfaces).

- **Rationale**: Zero build-tool friction, sub-second asset delivery, guaranteed WCAG AA ≥ 4.5:1 contrast, grayscale-distinguishable markers, and responsive drawer layout down to 360 px.

- **Alternatives Considered**: React/Next.js SPA (adds Node build complexity and wastes Day 4–5 budget); color-only Leaflet circle markers (fails AC-13 grayscale requirement).

## R-07: Local Demo & Offline Simulator Strategy

- **Decision**: Build a lightweight CLI simulator (cmd/sim) that constructs genuine Meta webhook JSON payloads, signs them with WHATSAPP_APP_SECRET (X-Hub-Signature-256), and posts directly to POST /webhook/whatsapp. Pair with an optional WHATSAPP_DRY_RUN=true mode that logs outbound Graph API messages to structured JSON logs (and optionally an in-memory/DB dev transcript) when Meta connectivity is unavailable.

- **Rationale**: Exercises 100% of the real webhook authentication, idempotency, worker, LLM, and PostGIS pipeline during rehearsal or offline fallback without exposing unauthenticated backdoor routes.

- **Alternatives Considered**: Adding an unauthenticated /dev/fake-report endpoint (bypasses webhook signature & idempotency paths and risks accidental exposure).

# 5. System Architecture & Processing Flows

## 5.1 High-Level Component Architecture

                      ┌──────────────────────────────────────────┐

                      │         Citizen (WhatsApp App)           │

                      │    text / image+caption / location pin   │

                      └─────────────┬────────────────▲───────────┘

                                    │                │ Graph API Reply

                         Webhook    │                │ (POST /messages)

                     (Signed POST)  ▼                │

┌───────────────────────┐   ┌───────┴────────────────┴───────────────────────┐

│ Public Web & Admin UI │   │              Go Backend Service                │

│  /       (Leaflet Map)│   │  ┌──────────────────────────────────────────┐  │

│  /admin  (Dashboard)  │◄──┼─►│ HTTP Layer (chi)                         │  │

│  Vanilla HTML/CSS/JS  │   │  │ • /webhook/whatsapp (HMAC + fast 200 OK) │  │

└───────────────────────┘   │  │ • /api/* (Public read-only, zero PII)    │  │

                            │  │ • /api/admin/* (JWT + login rate limit)  │  │

                            │  │ • /uploads/* (Safe static photo serve)   │  │

                            │  │ • /healthz, /readyz                      │  │

                            │  └──────────┬──────────────────┬────────────┘  │

                            │             │ Enqueue          │ Query/Mutate  │

                            │             ▼                  ▼               │

                            │  ┌───────────────────┐  ┌───────────────────┐  │

                            │  │ Worker Pool (4x)  │  │ Domain Services   │  │

                            │  │ + 60s Expiry      │─►│ • ChatStateMachine│  │

                            │  │   Sweeper         │  │ • DedupEngine     │  │

                            │  └─────────┬─────────┘  │ • PersonaFormatter│  │

                            │            │            │ • RateLimiter     │  │

                            │    ┌───────┼────────┐   └─────────┬─────────┘  │

                            │    ▼       ▼        ▼             │            │

                            │ ┌─────┐ ┌──────┐ ┌───────┐        │            │

                            │ │ LLM │ │Nomi- │ │ Local │        │            │

                            │ │Extr.│ │natim │ │ Media │        │            │

                            │ │(+FB)│ │(+Cac)│ │ Store │        │            │

                            │ └─────┘ └──────┘ └───────┘        │            │

                            └───────────────────────────────────┼────────────┘

                                                                ▼

                                           ┌─────────────────────────────────┐

                                           │   PostgreSQL 16 + PostGIS 3.4   │

                                           │ • reporters / conversations     │

                                           │ • issues / reports              │

                                           │ • status_events / admins        │

                                           │ • jobs / geocode_cache          │

                                           │ • GiST + B-tree + Unique Index  │

                                           └─────────────────────────────────┘

## 5.2 Webhook Ingestion & Async Worker Sequence

1. **Receive (****POST /webhook/whatsapp****)**: Read raw body (capped at 1 MB) → compute HMAC-SHA256 with WHATSAPP_APP_SECRET → constant-time compare against X-Hub-Signature-256 (reject 401 on mismatch/missing).

1. **Parse & Filter**: Ignore non-message webhook events (e.g., delivery receipts/status updates) with 200 OK. For each incoming message (wamid, sender from, type, body/media/location):

  - Compute phone_hash = HMAC-SHA256(PHONE_PEPPER, from).

  - Upsert reporters row (phone_hash) and detect is_first_interaction.

  - Attempt idempotent insert into jobs using UNIQUE (wamid) with reply_to_enc = AES-GCM(from). On unique violation (Meta retry), acknowledge 200 OK without re-enqueueing.

1. **Immediate Ack**: Return 200 OK in < 500 ms.

1. **Worker Pickup**: Worker claims oldest pending job (FOR UPDATE SKIP LOCKED), marks processing.

1. **Rate Limit Check**: Evaluate per-reporter_id sliding counters (10 messages/min, 30 created reports/day). If exceeded, reply politely with throttle message, mark job done, wipe reply_to_enc.

1. **Command Intercept**: Check trimmed, lowercased text for bantuan, batal, or status <ticket_code> before LLM invocation.

  - bantuan → send concise usage guide (≤ 4 lines).

  - batal → reset conversations to IDLE, clear draft/encrypted reply, confirm cancellation.

  - status PP-XXXX → query issues by ticket_code, reply with current status + report_count (or polite "not found").

1. **Media Validation & Download (if ****image****)**: Fetch media URL from Meta Graph API → stream-check Content-Length ≤ 5 MB and sniff magic bytes (image/jpeg, image/png, image/webp) → persist to /data/uploads/{uuid}.{ext}. Reject invalid/oversized files politely.

1. **Unsupported Types**: For sticker, audio, voice, document, video, reply politely that only text, photo, and location pin are supported; mark job done.

1. **Conversation State Machine**:

  - **If ****IDLE**** + ****location**** pin only**: Prompt citizen to briefly describe the problem (store pin in draft, or politely ask for description + pin).

  - **If ****IDLE**** + ****image**** with empty caption**: Save draft_media, transition to AWAITING_LOCATION (or await description + pin) with 15-min TTL, prompt citizen for brief description and location pin.

  - **If ****IDLE**** + ****text**** (or ****image**** + caption)**:

    - Transition to EXTRACTING.

    - Run Extractor.Extract(ctx, rawText) (8 s timeout, 1 retry; on failure → KeywordFallbackExtractor with needs_review = true).

    - If is_report == false (bukan_laporan) → reply politely explaining scope, reset to IDLE.

    - Resolve location: (a) if pin present → geo_source = 'pin'; (b) else if has_enough_location && location_text != "" → run Geocoder.Geocode(ctx, location_text) within pilot bbox → if hit, geo_source = 'geocoded'; (c) else → persist draft_text, draft_media, draft_extraction_json, reply_to_enc, expires_at = NOW() + 15m, set state = 'AWAITING_LOCATION', prompt for WhatsApp location pin.

  - **If ****AWAITING_LOCATION**:

    - If incoming message is location pin → validate within pilot bbox (if out of bounds, inform citizen politely); combine with saved draft → proceed to Step 10.

    - If incoming message is text → attempt geocode within pilot bbox; if resolved → combine with saved draft → proceed to Step 10; if unresolved → re-prompt once for location pin and refresh 15-min TTL.

1. **Spatial Deduplication & Issue Persistence (Single DB Transaction)**:

  - Query candidate issue matching category, ST_DWithin(centroid, point, 30), and (status NOT IN ('selesai','ditolak') OR status = 'selesai' AND resolved_at > NOW() - 7 days), ordered by ST_Distance ASC LIMIT 1 FOR UPDATE.

  - **If Match Found (Merge)**:

    - Check whether reporter_id already submitted a report on issue.id.

    - Insert new reports row (issue_id, wamid, raw_text, geom, geo_source, photo_url, confidence, needs_review).

    - If distinct reporter: increment issues.report_count += 1.

    - Upgrade issues.severity = MAX(current, incoming).

    - If issues.status == 'baru' AND report_count >= 2 → update status to terverifikasi, insert status_events (actor = 'system:auto_verify').

    - If issues.status == 'selesai' → update status to dibuka_kembali, set resolved_at = NULL, insert status_events (actor = 'system:regression').

  - **If No Match (Create)**:

    - Generate unique ticket_code (PP-XXXX).

    - Insert issues row (status = 'baru', report_count = 1), insert reports row, insert initial status_events (NULL -> baru, actor = 'system:intake').

  - Reset conversations row to IDLE, clear drafts and reply_to_enc.

1. **Persona Reply & Cleanup**:

  - Format concise Indonesian reply (≤ 4 lines). Include first-time privacy line if is_first_interaction. Suppress all humor/jokes when severity == 'tinggi'.

  - Send via WhatsApp Graph API (retry transient 5xx once).

  - Mark job done and wipe reply_to_enc = NULL.

## 5.3 Background Expiry Sweeper

- Runs every **60 seconds** inside the Go process (shutdown-aware via ctx.Done()).

- Finds conversations where state = 'AWAITING_LOCATION' AND expires_at <= NOW().

- For each expired draft: sends polite timeout message using reply_to_enc, resets state = 'IDLE', clears draft_text, draft_media, draft_extraction, reply_to_enc, and expires_at.

# 6. Phase 1: Data Model (data-model)

## 6.1 Entity Relationship Overview

reporters (1) ──────── (0..1) conversations

    │

    │ (1)

    ▼ (N)

 reports (N) ──────── (1) issues (1) ──────── (N) status_events

Standalone operational tables:

• admins          (admin authentication)

• jobs            (durable webhook queue + idempotency + ephemeral encrypted reply address)

• geocode_cache   (Nominatim lookup cache within pilot bbox)

## 6.2 Table Definitions

### reporters

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  |  | Internal reporter key |
| phone_hash |  |  | Hex-encoded HMAC-SHA256(pepper, e164_phone) |
| first_seen_at |  |  | Used to trigger first-interaction privacy notice |
| created_at |  |  |  |

### conversations

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| reporter_id |  |  | 1 active state row per reporter |
| state |  |  | Default 'IDLE' |
| draft_text |  |  | Saved report text awaiting location |
| draft_media |  |  | Relative filename of saved photo |
| draft_extraction |  |  | Cached extraction JSON from turn 1 |
| draft_needs_review |  |  | Preserves fallback flag across turns |
| reply_to_enc |  |  | Ephemeral AES-256-GCM phone ONLY while AWAITING_LOCATION; wiped on IDLE |
| expires_at |  |  | NOW() + INTERVAL '15 minutes' when AWAITING_LOCATION |
| updated_at |  |  |  |

### issues

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  |  |  |
| ticket_code |  |  | Format PP-XXXX (unambiguous uppercase alnum) |
| category |  |  | Never stores bukan_laporan |
| severity |  |  | Upgraded via max severity on merge |
| status |  |  | Default 'baru' |
| centroid |  |  | Representative spatial point (meters) |
| centroid_source |  |  | Allows pin-refinement on merge |
| report_count |  |  | Distinct reporters count |
| summary |  |  | Concise Indonesian summary |
| location_label |  |  | Human-readable street/landmark label |
| needs_review |  |  | True if any linked report came from degraded mode and not yet cleared by admin |
| created_at |  |  |  |
| updated_at |  |  |  |
| resolved_at |  |  | Set when status becomes selesai; cleared on dibuka_kembali |

### reports

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  |  |  |
| issue_id |  |  |  |
| reporter_id |  |  | Never exposed publicly |
| wamid |  |  | WhatsApp message ID (idempotency guarantee) |
| raw_text |  |  | Original citizen message |
| geom |  |  | Exact reported coordinate |
| geo_source |  |  |  |
| photo_url |  |  | Relative path /uploads/{uuid}.{ext} |
| confidence |  |  | LLM extraction confidence |
| needs_review |  |  | True when degraded fallback used |
| created_at |  |  |  |

### status_events

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  |  |  |
| issue_id |  |  |  |
| from_status |  |  | NULL on initial creation |
| to_status |  |  | Valid issue status |
| actor |  |  | system:intake, system:auto_verify, system:regression, or admin:<username> |
| note |  |  | Optional admin/system note |
| created_at |  |  | Immutable audit timestamp |

### admins

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  | PK, default gen_random_uuid() |  |
| username |  | UNIQUE NOT NULL |  |
| password_hash |  | NOT NULL | bcrypt hash (cost 12) |
| created_at |  | NOT NULL DEFAULT NOW() |  |

### jobs (Durable Async Queue)

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| id |  |  | FIFO ordering |
| wamid |  |  | First-line webhook deduplication |
| reporter_id |  |  |  |
| payload |  |  | Normalized message content (type, text, media_id, lat/lng; no raw phone) |
| reply_to_enc |  |  | Ephemeral AES-256-GCM phone; wiped to NULL on completion |
| status |  |  | Default 'pending' |
| attempts |  |  | Max 3 attempts before failed |
| last_error |  |  | Diagnostic error message |
| created_at |  |  |  |
| processed_at |  |  |  |

### geocode_cache

| Column | Type | Constraints | Notes |
| --- | --- | --- | --- |
| query_norm |  |  | Lowercased, whitespace-normalized location_text |
| found |  |  | Caches negative lookups too (prevents repeat misses) |
| lat |  |  |  |
| lng |  |  |  |
| display_name |  |  |  |
| expires_at |  |  | 30-day TTL (24h for negative hits) |

## 6.3 Required Indexes

- idx_issues_centroid_gist — GIST (centroid) on issues (powers < 50 ms ST_DWithin and bbox map queries)

- idx_reports_geom_gist — GIST (geom) on reports

- idx_issues_cat_status — BTREE (category, status) on issues

- idx_issues_severity_created — BTREE (severity, created_at DESC) on issues

- idx_issues_ticket_code — UNIQUE (ticket_code) on issues

- idx_reports_wamid — UNIQUE (wamid) on reports

- idx_reports_issue_reporter — BTREE (issue_id, reporter_id) on reports (fast distinct-reporter check during dedup)

- idx_reports_reporter_created — BTREE (reporter_id, created_at DESC) on reports (fast daily 30-report rate-limit check)

- idx_status_events_issue_created — BTREE (issue_id, created_at ASC) on status_events

- idx_jobs_pending — Partial BTREE (id) on jobs WHERE status = 'pending'

- idx_conversations_expiring — Partial BTREE (expires_at) on conversations WHERE state = 'AWAITING_LOCATION'

## 6.4 Issue Status Transition Matrix

| From \ To | baru | terverifikasi | diproses | selesai | ditolak | dibuka_kembali |
| --- | --- | --- | --- | --- | --- | --- |
| baru |  |  |  |  |  |  |
| terverifikasi |  |  |  |  |  |  |
| diproses |  |  |  |  |  |  |
| selesai |  |  |  |  |  |  |
| dibuka_kembali |  |  |  |  |  |  |
| ditolak |  |  |  |  |  |  |

# 7. Phase 1: Interface & API Contracts (contracts)

All JSON responses use Content-Type: application/json; charset=utf-8 and ISO-8601 UTC timestamps (RFC3339). Error responses follow a uniform envelope:n
{
"error": {
"code": "INVALID_PARAMETER",
"message": "Human-readable error description"
}
}



### 7.1 WhatsApp Cloud API Webhook

#### `GET /webhook/whatsapp` (Meta Challenge Verification)

* **Query Params**: `hub.mode`, `hub.verify_token`, `hub.challenge`

* **Behavior**: If `hub.mode == "subscribe"` and constant-time match `hub.verify_token == WHATSAPP_VERIFY_TOKEN`, respond `200 OK` with raw `hub.challenge` (`text/plain`). Otherwise `403 Forbidden`.

#### `POST /webhook/whatsapp` (Inbound Event Delivery)

* **Required Header**: `X-Hub-Signature-256: sha256=<hex_hmac>`

* **Validation**: Reject `401 Unauthorized` if header is missing or HMAC mismatch; `400 Bad Request` on malformed JSON.

* **Success**: Enqueue normalized message job(s) idempotently by `wamid` and immediately return `200 OK` (`{"status":"accepted"}`).

### 7.2 Public Read-Only REST API (Zero PII)

#### `GET /api/issues`

* **Query Params**:

  * `bbox` (optional): `minLng,minLat,maxLng,maxLat` (validated WGS84 bounds)

  * `category` (optional): comma-separated subset of `lampu_jalan,jalan_rusak,drainase,infrastruktur_lain`

  * `status` (optional): comma-separated valid statuses

  * `severity` (optional): comma-separated subset of `rendah,sedang,tinggi`

  * `limit` (optional, default `200`, max `500`), `offset` (optional, default `0`)

* **Response `200 OK`**:

```json

{

  "items": [

    {

      "id": "550e8400-e29b-41d4-a716-446655440000",

      "ticket_code": "PP-7K3Q",

      "category": "lampu_jalan",

      "severity": "tinggi",

      "status": "terverifikasi",

      "lat": -7.74712,

      "lng": 110.38845,

      "report_count": 3,

      "summary": "Lampu PJU mati depan gang 3 Jl. Kaliurang, gelap total",

      "location_label": "Depan Gang 3 Jl. Kaliurang KM 5",

      "photo_url": "/uploads/9f8e7d6c.jpg",

      "created_at": "2026-11-27T11:20:00Z",

      "updated_at": "2026-11-27T12:05:00Z"

    }

  ],

  "total": 24

}



- PII Contract: Response MUST NEVER contain phone, phone_hash, reporter_id, wamid, or raw_text.

### GET /api/issues/{id}

- Path Param: Issue UUID or ticket_code (PP-XXXX).

- Response 200 OK: Single public issue object plus photos (array of sanitized /uploads/... URLs) and timeline (array of {from_status, to_status, note, created_at} excluding internal admin usernames if desired or showing "Petugas" / "Sistem"). Returns 404 Not Found if unknown.

### GET /api/heatmap

- Query Params: Optional bbox, category, status (default excludes selesai and ditolak).

- Weight Formula: raw_weight = report_count * severity_weight (rendah=1.0, sedang=2.0, tinggi=3.5), normalized relative to max weight (range 0.15 to 1.0).

- Response 200 OK:

{

  "points": [

    { "lat": -7.74712, "lng": 110.38845, "weight": 0.85, "raw_weight": 10.5 }

  ]

}

### GET /api/stats

- Response 200 OK:

{

  "total_issues": 24,

  "by_status": {

    "baru": 8,

    "terverifikasi": 6,

    "diproses": 4,

    "selesai": 5,

    "ditolak": 0,

    "dibuka_kembali": 1

  },

  "by_category": {

    "lampu_jalan": 11,

    "jalan_rusak": 8,

    "drainase": 3,

    "infrastruktur_lain": 2

  },

  "avg_resolution_hours": 18.4

}

## 7.3 Admin REST API (JWT-Protected)

All /api/admin/* endpoints except /api/admin/login require Authorization: Bearer <jwt> (or HttpOnly; SameSite=Strict cookie pp_admin_token). Missing/expired/invalid tokens return 401 Unauthorized.

### POST /api/admin/login

- **Rate Limit**: Max 5 failed attempts per IP per 5 minutes (429 Too Many Requests).

- **Request**: {"username": "pakharjo", "password": "..."}

- **Response ****200 OK**: {"token": "<jwt>", "expires_at": "2026-11-27T14:00:00Z", "username": "pakharjo"}

### GET /api/admin/issues

- **Query Params**: category, status, severity, needs_review (true|false), sort (severity_desc, reports_desc, oldest, newest; default severity_desc), limit, offset.

- **Response ****200 OK**: Paginated issue list including needs_review boolean, report_count, age_hours, and latest_photo_url.

### GET /api/admin/issues/{id}

- **Response ****200 OK**: Full admin issue object including:

  - All fields from public detail + needs_review

  - reports: array of {id, raw_text, lat, lng, geo_source, photo_url, confidence, needs_review, created_at} (still **zero** raw phone numbers)

  - status_events: full audit trail {id, from_status, to_status, actor, note, created_at}

### PATCH /api/admin/issues/{id}/status

- **Request**:

{

  "status": "diproses",

  "note": "Tim teknisi dijadwalkan ganti bohlam malam ini",

  "clear_needs_review": true

}



- **Validation**: Rejects invalid status or disallowed state transition with 400 Bad Request / 409 Conflict.

- **Side Effects**: Updates issues.status (sets resolved_at = NOW() if selesai), clears needs_review if requested, inserts status_events with actor = "admin:<username>". (P3 optional: triggers WhatsApp status notification if reporter is within 24h window.)

- **Response ****200 OK**: Updated admin issue object.

### GET /api/admin/export.csv *(P3 — Could)*

- **Query Params**: Same filter params as GET /api/admin/issues.

- **Response ****200 OK**: Content-Type: text/csv; charset=utf-8, Content-Disposition: attachment; filename="pocong-patrol-issues.csv".

- **Columns**: ticket_code,category,severity,status,report_count,summary,location_label,lat,lng,needs_review,created_at,resolved_at (strictly zero PII).

## 7.4 Operational & Static Endpoints

- GET /healthz → 200 OK ({"status":"ok"})

- GET /readyz → Executes SELECT PostGIS_Version() against DB pool; returns 200 OK ({"status":"ready","postgis":"3.4"}) or 503 Service Unavailable.

- GET /uploads/{filename} → Validates strict regex ^[a-f0-9-]{36}\.(jpg|png|webp)$, sets X-Content-Type-Options: nosniff and Cache-Control: public, max-age=86400.

## 7.5 External Service Contracts

### LLM Extractor Contract (Extractor Interface)

- **Input**: Raw citizen text isolated inside <citizen_message> tags + static Indonesian system prompt defining category definitions and severity guidelines.

- **Strict Output JSON Schema**:

{

  "is_report": true,

  "category": "lampu_jalan | jalan_rusak | drainase | infrastruktur_lain | bukan_laporan",

  "severity": "rendah | sedang | tinggi",

  "summary": "Ringkasan maksimal 120 karakter",

  "location_text": "Teks lokasi apa adanya atau string kosong",

  "has_enough_location": true,

  "duration_hint": "seminggu | null",

  "confidence": 0.92

}



- **Validation & Fallback**: Go validator verifies enum membership, confidence between 0 and 1, non-empty summary when is_report == true. Timeout 8 s, 1 retry. On final failure → KeywordFallbackExtractor:

  - lampu|pju|gelap|tiang|listrik|mati → lampu_jalan

  - lubang|bolong|aspal|jalan|rusak|retak|amblas → jalan_rusak

  - got|selokan|drainase|saluran|mampet|tersumbat → drainase

  - Default → infrastruktur_lain

  - Default severity: sedang (elevated to tinggi on keywords bahaya|jatuh|kecelakaan|gelap total|lubang gede|tutup got hilang), needs_review = true, confidence = 0.0.

### WhatsApp Outbound Reply Contract (WhatsAppClient Interface)

- **Endpoint**: POST https://graph.facebook.com/v21.0/{WHATSAPP_PHONE_NUMBER_ID}/messages

- **Persona Rules (****PersonaFormatter****)**:

  - Max **4 lines** per reply, informal polite Indonesian, zero technical jargon.

  - Light "pocong ronda" flavor for rendah/sedang (e.g., *"Siap, pocong ronda udah catat!"*).

  - **Strictly serious, calm, zero jokes** for tinggi severity (e.g., *"Laporan prioritas tinggi diterima. Tim akan segera menindaklanjuti titik rawan ini."*).

  - First-time reporter appends: *"Privasi aman: laporan tampil di peta tanpa nomor HP kamu."*

# 8. Security, Privacy & Abuse Mitigation

| Threat / Requirement | Control Design |
| --- | --- |
| **Spoofed Webhooks (FR-001)** | Mandatory X-Hub-Signature-256 HMAC-SHA256 verification on raw body bytes before parsing or DB writes. |
| **Meta Retries / Replay (FR-002)** | UNIQUE (wamid) constraint on both jobs and reports; duplicate deliveries short-circuit with 200 OK. |
| **Phone Number Exposure (FR-024)** | phone_hash = HMAC-SHA256(pepper, phone) in all domain tables; public DTO structs physically omit reporter fields; ephemeral AES-256-GCM encryption on jobs/conversations wiped immediately after use. |
| **Spam & LLM Cost Drain (FR-025)** | Per-reporter token bucket (10 msg/min in memory) + DB check (30 reports/24h per reporter_id) + 1,000-char text cap BEFORE calling LLM. |
| **Prompt Injection (FR-026)** | Strict XML data fencing, zero LLM tool/DB access, Go-side schema & enum validation. |
| **Malicious Media Uploads (FR-027)** | 5 MB streaming limit, magic-byte inspection (http.DetectContentType for JPEG/PNG/WebP), UUIDv4 filenames, nosniff header, no script execution. |
| **Admin Brute Force (FR-021)** | bcrypt cost 12, IP-based login rate limit (5 fails / 5 min), short-lived HS256 JWT (2h). |
| **Secrets Leakage** | All keys (WHATSAPP_APP_SECRET, WHATSAPP_ACCESS_TOKEN, LLM_API_KEY, PHONE_PEPPER, REPLY_ENC_KEY, ADMIN_JWT_SECRET) injected via env vars only; .env gitignored; .env.example committed with placeholders. |

# 9. Project Structure & Module Boundaries

pocong-patrol/

├── .kiro/

│   └── specs/

│       └── 001-pocong-patrol-mvp/

│           ├── spec.md

│           ├── plan.md

│           └── tasks.md

├── cmd/

│   ├── server/           # Main HTTP API + worker pool + expiry sweeper entrypoint

│   ├── seed/             # Idempotent pilot data seeder (≥ 20 realistic Sleman issues + default admin)

│   ├── sim/              # Signed local WhatsApp webhook simulator CLI (for dev & backup demo)

│   └── eval/             # 30-message informal Indonesian extraction & dedup accuracy runner

├── internal/

│   ├── config/           # Env loader & pilot bounding-box validation

│   ├── db/               # pgxpool setup, migrations runner, sqlc generated queries

│   │   ├── migrations/   # Numbered up/down SQL migration files

│   │   └── queries/      # sqlc SQL query definitions

│   ├── crypto/           # HMAC phone hashing, AES-256-GCM ephemeral encrypt/decrypt, bcrypt, JWT

│   ├── domain/           # Core types, status transition validator, ticket code generator

│   ├── whatsapp/         # Webhook signature verifier, payload parser, Graph API sender (+ dry-run)

│   ├── extractor/        # Extractor interface, HTTP JSON LLM adapter, KeywordFallbackExtractor

│   ├── geocoder/         # Geocoder interface, Nominatim client (rate-limited + bbox + DB cache)

│   ├── media/            # MediaStore interface, local disk store with size/MIME magic validation

│   ├── pipeline/         # Durable job queue, worker pool, conversation state machine, dedup engine, sweeper

│   ├── persona/          # Indonesian "pocong ronda" reply templates (severity-aware tone guard)

│   ├── ratelimit/        # Per-reporter & login IP rate limiters

│   └── httpapi/          # chi router, middleware (request_id, JSON logging, JWT auth), handlers

├── web/                  # Embedded static assets (embed.FS)

│   ├── index.html        # Public "ronda malam" Leaflet map + weighted heatmap + issue drawer

│   ├── admin.html        # Admin login + sortable triage table + detail/audit panel + stats

│   ├── css/              # Dark theme tokens (WCAG AA), 360px responsive styles

│   ├── js/               # Vanilla ES6 map.js, admin.js, api.js

│   └── assets/           # Custom SVG pocong status markers (grayscale-distinguishable)

├── testdata/

│   └── eval_30.json      # 30-message benchmark dataset (25 informal reports + 5 bukan_laporan)

├── docker-compose.yml    # Go app + PostGIS 16-3.4 + named volumes (pgdata, uploads)

├── Dockerfile            # Multi-stage Go build (minimal distroless/alpine runtime)

├── Makefile              # Common targets: up, migrate, seed, test, eval, sim-demo

├── .env.example          # Documented required & optional env vars

├── LICENSE               # MIT License (Kiroween requirement)

└── README.md             # Setup, env vars, webhook tunnel, simulator & 3-min demo guide

# 10. Quickstart & Validation Plan (quickstart)

## 10.1 Prerequisites & Environment Configuration

- **Prerequisites**: Docker + Docker Compose, Go 1.23+, Kiro CLI, Cloudflare Tunnel (cloudflared) or ngrok (for live Meta webhook testing).

- **Required Env Vars** (.env, copied from .env.example):

  - DATABASE_URL, PORT (8080)

  - WHATSAPP_VERIFY_TOKEN, WHATSAPP_APP_SECRET, WHATSAPP_ACCESS_TOKEN, WHATSAPP_PHONE_NUMBER_ID, WHATSAPP_DRY_RUN (false in live demo, true in offline sim)

  - LLM_PROVIDER, LLM_BASE_URL, LLM_API_KEY, LLM_MODEL, LLM_DISABLED (false; toggle true for AC-7 demo)

  - PILOT_BBOX (110.3500,-7.7900,110.4500,-7.6600), NOMINATIM_USER_AGENT

  - PHONE_PEPPER, REPLY_ENC_KEY (32-byte hex), ADMIN_JWT_SECRET, SEED_ADMIN_USER, SEED_ADMIN_PASS

## 10.2 End-to-End Validation Scenarios

| Validation Step | Command / Action | Expected Outcome | Maps To |
| --- | --- | --- | --- |
| **1. Boot & Health** | docker compose up --build -d then check /healthz & /readyz | Both return 200 OK; PostGIS 3.4 reported ready; migrations applied cleanly. | NFR 5.5 |
| **2. Seed Pilot Data** | Run cmd/seed | Inserts ≥ 20 realistic Sleman issues across all 4 categories + default admin; public map / loads < 2 s with markers & heatmap. | AC-8, AC-14 |
| **3. Webhook Security & Replay** | Send unsigned POST & duplicate wamid via cmd/sim | Unsigned returns 401 with 0 DB changes; duplicate wamid creates exactly 1 report & 1 reply. | AC-5, AC-6 |
| **4. Text + Pin Multi-Turn** | Send *"ada lubang gede di jalan"* → receive pin prompt → send pin | Draft held across turns without retyping; ticket PP-XXXX issued in ≤ 10 s; marker appears on map. | AC-1, AC-2 |
| **5. Photo Attachment** | Send image (JPEG ≤ 5 MB) + caption + pin | Photo stored under UUID filename, served via /uploads/..., rendered in public & admin issue detail. | AC-3 |
| **6. Spatial Dedup & Auto-Verify** | Send same-category report from reporter B within 30 m; repeat from reporter A; send different category at same spot | Reporter B merges (report_count = 2, status auto-transitions baru -> terverifikasi); reporter A repeat does not increment; different category creates separate issue. | AC-4, AC-10 |
| **7. Admin Triage & Audit** | Call /api/admin/issues without JWT → 401; login → PATCH status to diproses with note | status_events logs transition with admin actor & note; public map marker updates immediately; public API contains zero phone_hash/PII. | AC-8, AC-9 |
| **8. Degraded Mode** | Set LLM_DISABLED=true (or force timeout), send *"lampu mati dekat masjid"* + pin | Keyword fallback categorizes lampu_jalan, flags needs_review = true, issues ticket, highlights badge in admin UI. | AC-7 |
| **9. Commands & Persona** | Send status PP-XXXX, batal, bantuan, *"halo bro"*, and a tinggi hazard | Commands return accurate state; non-report rejected politely; tinggi reply contains zero jokes. | AC-11, FR-028 |
| **10. Extraction Eval Set** | Run cmd/eval against testdata/eval_30.json | Category accuracy ≥ 85%, bukan_laporan detection ≥ 80%, location resolution ≥ 70%, dedup precision ≥ 90%. | AC-12, SC-004 |
| **11. Accessibility & Mobile** | Inspect / & /admin at 360 px viewport, grayscale filter, and contrast checker | Primary text contrast ≥ 4.5:1; all status markers distinguishable in grayscale; zero horizontal overflow at 360 px. | AC-13 |
| **12. 3-Minute Demo Rehearsal** | Execute PRD Appendix D 7-step demo script 3 consecutive times | 3/3 clean passes with zero errors (verified both live via Meta sandbox and offline via cmd/sim). | AC-14, SC-011 |

## 10.3 7-Day Solo Kiroween Execution Alignment

- **Day 1 — Foundation & WhatsApp**: Init public GitHub repo + LICENSE + .kiro/specs/, Docker Compose (Go + PostGIS), SQL migrations, /healthz, /readyz, signed webhook verification, durable jobs table + worker pool, basic WhatsApp echo via tunnel.

- **Day 2 — Extraction & Conversation State**: Pluggable Extractor + strict JSON validator + KeywordFallbackExtractor, conversations state machine + 15-min sweeper, media download/validation, testdata/eval_30.json + cmd/eval.

- **Day 3 — PostGIS Geospatial & Dedup**: Nominatim Geocoder with bbox + cache, transactional ST_DWithin(30m) dedup engine, distinct-reporter counting, severity escalation, baru -> terverifikasi auto-verify, < 7d regression reopen, status_events audit log.

- **Day 4 — Public API & Night-Patrol Map**: /api/issues, /api/issues/{id}, /api/heatmap, /api/stats (PII-stripped DTOs), Leaflet public map with filters, weighted heatmap toggle, and issue detail drawer.

- **Day 5 — Admin Auth & Triage Dashboard**: admins bcrypt + JWT + login rate limiter, /api/admin/* endpoints, /admin dashboard UI (sort/filter, needs_review highlight, raw texts/photos, audit history, status update form, stats cards).

- **Day 6 — Persona, Theme & Hardening**: "Pocong ronda" reply formatter (serious tone guard for tinggi), commands (status, batal, bantuan), dark "ronda malam" CSS + grayscale-safe SVG markers + 360 px polish, per-reporter rate limits, cmd/seed (≥ 20 issues), cmd/sim. *(Kiro credit request checkpoint before 1 Dec 12:00 PT / 2 Dec 03:00 WIB).*

- **Day 7 — QA, Optional P3 & Submission**: Full AC-1 to AC-14 verification, optional P3 CSV export if time permits, README + .env.example, 3 consecutive dry runs of the 3-minute demo, backup demo recording, Devpost submission ahead of **4 Dec 2026, 14:00 PT (5 Dec, 05:00 WIB)**.

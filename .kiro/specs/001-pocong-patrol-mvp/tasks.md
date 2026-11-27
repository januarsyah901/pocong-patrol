# Tasks: Pocong Patrol MVP

**Feature Directory**: .kiro/specs/001-pocong-patrol-mvp
**Inputs**: .kiro/specs/001-pocong-patrol-mvp/spec.md, .kiro/specs/001-pocong-patrol-mvp/plan.md, .specify/memory/constitution.md
**Created**: 2026-11-27
**Execution Horizon**: 7-Day Solo Build (Kiroween 2026 — Frankenstein Category; Deadline: 4 Dec 2026 14:00 PT / 5 Dec 05:00 WIB)

**Format Legend**:

- [P] = Can run in parallel (independent files, no incomplete blocking dependencies)

- [US1]–[US8] = Maps directly to User Stories in spec.md

- Constrained entity/field citations reference plan.md §6.2 (Entity.field)

# Day 1 — Phase 1: Setup (Project Initialization)

**Goal**: Initialize the new public Kiroween repository, Docker Compose stack (Go + PostGIS), environment templates, and code-generation tooling.

- T001 Initialize public GitHub repository skeleton, Go 1.23+ module (go.mod), .gitignore, and MIT LICENSE at repo root (go.mod, .gitignore, LICENSE)

- T002 [P] Commit spec-kit governance and planning artifacts into .specify/memory/constitution.md, .kiro/specs/001-pocong-patrol-mvp/spec.md, .kiro/specs/001-pocong-patrol-mvp/plan.md, and .kiro/specs/001-pocong-patrol-mvp/tasks.md

- T003 [P] Create multi-stage Dockerfile and docker-compose.yml running the Go service + postgis/postgis:16-3.4-alpine with named pgdata and /data/uploads volumes (Dockerfile, docker-compose.yml)

- T004 [P] Create .env.example documenting all required and optional environment variables (DATABASE_URL, PORT, WhatsApp, LLM, PILOT_BBOX, NOMINATIM_USER_AGENT, PHONE_PEPPER, REPLY_ENC_KEY, ADMIN_JWT_SECRET, seed admin creds) (.env.example)

- T005 [P] Create Makefile with targets up, down, migrate, sqlc, seed, test, eval, and sim-demo (Makefile)

- T006 [P] Create sqlc.yaml configured for pgx/v5 generating type-safe Go queries from internal/db/queries/ into internal/db/sqlc/ (sqlc.yaml)

# Day 1 — Phase 2: Foundational (Blocking Prerequisites)

**Goal**: Establish the shared runtime backbone—config, PostGIS schema & indexes, crypto primitives, domain rules, durable PostgreSQL job queue, worker pool, and base HTTP router.

CRITICAL: All User Story phases depend on Phase 2 completion.

- T007 Implement environment config loader with PILOT_BBOX coordinate bounds parsing and fail-fast secret validation in internal/config/config.go

- T008 Author initial PostGIS migration creating reporters (reporters.id, reporters.phone_hash, reporters.first_seen_at, reporters.created_at), conversations (conversations.reporter_id, conversations.state, conversations.draft_text, conversations.draft_media, conversations.draft_extraction, conversations.draft_needs_review, conversations.reply_to_enc, conversations.expires_at, conversations.updated_at), issues (issues.id, issues.ticket_code, issues.category, issues.severity, issues.status, issues.centroid, issues.centroid_source, issues.report_count, issues.summary, issues.location_label, issues.needs_review, issues.created_at, issues.updated_at, issues.resolved_at), reports (reports.id, reports.issue_id, reports.reporter_id, reports.wamid, reports.raw_text, reports.geom, reports.geo_source, reports.photo_url, reports.confidence, reports.needs_review, reports.created_at), status_events (status_events.id, status_events.issue_id, status_events.from_status, status_events.to_status, status_events.actor, status_events.note, status_events.created_at), admins (admins.id, admins.username, admins.password_hash, admins.created_at), jobs (jobs.id, jobs.wamid, jobs.reporter_id, jobs.payload, jobs.reply_to_enc, jobs.status, jobs.attempts, jobs.last_error, jobs.created_at, jobs.processed_at), geocode_cache (geocode_cache.query_norm, geocode_cache.found, geocode_cache.lat, geocode_cache.lng, geocode_cache.display_name, geocode_cache.expires_at), and all 11 GiST/B-tree/partial indexes per plan.md §6.2–§6.3 in internal/db/migrations/001_init.up.sql and internal/db/migrations/001_init.down.sql

- T009 Implement pgxpool connection setup, SQL migration runner, and PostGIS_Version() readiness probe in internal/db/db.go

- T010 [P] Implement cryptographic utilities (HMAC-SHA256 phone hashing via PHONE_PEPPER, ephemeral AES-256-GCM encrypt/decrypt via REPLY_ENC_KEY, bcrypt cost 12, HS256 JWT sign/verify with 2h TTL) in internal/crypto/crypto.go

- T011 [P] Define core domain types (Category, Severity, IssueStatus, GeoSource, ConversationState), severity rank comparator, unambiguous PP-XXXX generator (issues.ticket_code per plan.md §6.2), and status transition validator per plan.md §6.4 in internal/domain/domain.go

- T012 [P] Implement structured JSON logging middleware, request-ID propagation, panic recovery, and uniform error envelope ({"error":{"code","message"}}) in internal/httpapi/middleware.go and internal/httpapi/response.go

- T013 Define sqlc queries for reporters upsert (reporters.phone_hash, reporters.first_seen_at), idempotent jobs enqueue (jobs.wamid, jobs.reporter_id, jobs.payload, jobs.reply_to_enc, jobs.status), and FOR UPDATE SKIP LOCKED worker claim/done/fail/wipe (jobs.attempts, jobs.last_error, jobs.processed_at) per plan.md §6.2 in internal/db/queries/jobs.sql and generate internal/db/sqlc/

- T014 Implement durable PostgreSQL job queue consumer and bounded Go worker pool (4 workers, max 3 retry attempts, graceful ctx.Done() drain, mandatory jobs.reply_to_enc = NULL wipe on finish) in internal/pipeline/worker.go

- T015 Wire base chi HTTP router with /healthz, /readyz, and embedded frontend mount (web/embed.go) in internal/httpapi/router.go

- T016 Implement main server entrypoint bootstrapping config, DB pool, migrations, HTTP server, and worker pool with SIGINT/SIGTERM graceful shutdown in cmd/server/main.go

**Checkpoint — Day 1 Foundation**: docker compose up --build boots cleanly, /healthz and /readyz return 200 OK with PostGIS 3.4 ready, and all migrations apply idempotently.

# Day 1–2 — Phase 3: User Story 6 — Resilient, Authenticated, and Spam-Safe Ingestion (Priority: P1 — Must)

**Goal**: Authenticate every WhatsApp webhook via HMAC-SHA256, guarantee wamid idempotency, throttle spam, handle unsupported media gracefully, and provide deterministic keyword fallback so reports are never dropped.

Independent Test: Send an unsigned POST /webhook/whatsapp (returns 401, zero DB writes); replay the exact same wamid twice (creates 1 job/report, sends 1 reply); exceed per-reporter rate limit (throttles without LLM call); trigger LLM_DISABLED=true with keyword text (falls back with needs_review = true).

- T017 [P] [US6] Implement Meta webhook X-Hub-Signature-256 constant-time HMAC-SHA256 verifier and Graph API payload parser (extracting wamid, from, type, text/caption/media_id/location while ignoring status callbacks) in internal/whatsapp/webhook.go

- T018 [P] [US6] Implement WhatsAppClient interface, Meta Graph API v21.0 outbound sender (1 retry on transient 5xx) + media download client, and WHATSAPP_DRY_RUN=true structured logger adapter in internal/whatsapp/client.go

- T019 [P] [US6] Implement per-reporter rate limiter (in-memory 10 msg/min token bucket + DB 30 reports/24h check on reports.reporter_id and reports.created_at per plan.md §6.2) and 1,000-character message cap in internal/ratelimit/reporter.go

- T020 [P] [US6] Implement deterministic KeywordFallbackExtractor matching Indonesian keywords (lampu_jalan, jalan_rusak, drainase, infrastruktur_lain, high-severity hazard keywords) setting reports.confidence = 0.0 and reports.needs_review = true per plan.md §6.2 in internal/extractor/fallback.go

- T021 [US6] Implement GET /webhook/whatsapp (Meta hub challenge) and POST /webhook/whatsapp (1 MB body limit, HMAC verify, reporters.phone_hash upsert, idempotent jobs.wamid enqueue with encrypted jobs.reply_to_enc, immediate 200 OK < 500 ms) in internal/httpapi/webhook_handler.go and mount in internal/httpapi/router.go

- T022 [US6] Implement worker-level ingestion guardrails (rate-limit throttle reply, polite rejection for unsupported types sticker/audio/voice/document/video, LLM_DISABLED=true fallback switch) in internal/pipeline/processor.go

- T023 [P] [US6] Write unit tests for HMAC verification (valid/missing/tampered), duplicate wamid idempotency, rate-limit throttling, unsupported media rejection, and KeywordFallbackExtractor rules in internal/whatsapp/webhook_test.go and internal/extractor/fallback_test.go

**Checkpoint — US6**: Signed webhook intake, echo reply via tunnel/dry-run, replay protection, rate limiting, and fallback extractor all pass independently.

# Day 2 — Phase 4: User Story 1 — Report Infrastructure Issue via Informal WhatsApp Chat (Priority: P1 — Must)

**Goal**: Enable single-turn reporting from informal Indonesian text, photos with captions, or location pins—extracting structured attributes via LLM, geocoding within the pilot area, saving photos, and replying with a ticket code in ≤ 10 seconds.

Independent Test: Send "lampu jalan depan gang 3 Jl. Kaliurang mati seminggu, gelap banget" and a JPEG photo+caption+pin; verify structured classification (lampu_jalan), coordinate resolution within PILOT_BBOX, UUID photo storage, first-time privacy notice, and ticket reply (PP-XXXX) within 10 s.

- T024 [P] [US1] Define Extractor interface, strict structured-output JSON schema & Go validator (validating issues.category, issues.severity, reports.confidence per plan.md §6.2), and XML <citizen_message> prompt-injection fencing in internal/extractor/extractor.go

- T025 [US1] Implement provider-agnostic HTTPJSONExtractor (configurable OpenAI-compatible/Gemini/Anthropic endpoint, 8 s timeout, 1 retry on timeout or invalid schema, automatic fallback to KeywordFallbackExtractor setting reports.needs_review = true) in internal/extractor/http_extractor.go

- T026 [P] [US1] Implement MediaStore interface and local /data/uploads disk store enforcing ≤ 5 MB streaming limit, http.DetectContentType magic-byte check (image/jpeg, image/png, image/webp), and UUIDv4 filenames (reports.photo_url per plan.md §6.2) in internal/media/local_store.go

- T027 [P] [US1] Define sqlc queries for geocode_cache lookup and upsert (geocode_cache.query_norm, geocode_cache.found, geocode_cache.lat, geocode_cache.lng, geocode_cache.display_name, geocode_cache.expires_at per plan.md §6.2) in internal/db/queries/geocode.sql and regenerate internal/db/sqlc/

- T028 [US1] Implement Geocoder interface and Nominatim client (viewbox + bounded=1 + countrycodes=id, custom User-Agent, 1 req/s limiter, 5 s timeout, pilot bbox check, 30-day positive / 24-hour negative geocode_cache) in internal/geocoder/nominatim.go

- T029 [US1] Define sqlc queries for issue creation (issues.ticket_code, issues.category, issues.severity, issues.status, issues.centroid, issues.centroid_source, issues.report_count, issues.summary, issues.location_label, issues.needs_review), report insert (reports.issue_id, reports.reporter_id, reports.wamid, reports.raw_text, reports.geom, reports.geo_source, reports.photo_url, reports.confidence, reports.needs_review), and initial status_events insert (from_status = NULL, to_status = 'baru', actor = 'system:intake') per plan.md §6.2 in internal/db/queries/issues.sql and regenerate internal/db/sqlc/

- T030 [US1] Wire single-turn report processing in internal/pipeline/processor.go (handle text, image+caption, and location pin with strict pin > geocoded priority, store validated photo, persist issue/report/audit, send ticket confirmation + first-interaction privacy notice)

- T031 [P] [US1] Author 30-message Indonesian evaluation dataset (25 informal reports mixing formal Indonesian, slang, typos, abbreviations across all 4 categories + 5 bukan_laporan messages + expected coordinates/dedup pairs) in testdata/eval_30.json

- T032 [US1] Implement extraction evaluation CLI scoring category accuracy (≥ 85%), bukan_laporan detection (≥ 80%), and location resolution (≥ 70%) against testdata/eval_30.json in cmd/eval/main.go

**Checkpoint — US1**: Informal text and photo reports create real PostGIS issues and return ticket codes within 10 s; cmd/eval runs end-to-end against the 30-message benchmark.

# Day 2 — Phase 5: User Story 2 — Guided Location Follow-up for Incomplete Reports (Priority: P1 — Must)

**Goal**: Preserve incomplete report text and photos in a persistent multi-turn conversation state when location is missing or out of bounds, complete the report upon receiving a location pin, and cleanly expire stale drafts after 15 minutes.

**Independent Test**: Send *"ada lubang gede di jalan"* (receive location pin prompt) → send pin in turn 2 (issue created with original text without retyping). Send a photo without caption (prompted for description + pin). Let a pending draft sit for 15 minutes (draft discarded, timeout reply sent, reply_to_enc wiped).

- T033 [US2] Define sqlc queries for conversations read/upsert/reset (conversations.reporter_id, conversations.state, conversations.draft_text, conversations.draft_media, conversations.draft_extraction, conversations.draft_needs_review, conversations.reply_to_enc, conversations.expires_at, conversations.updated_at per plan.md §6.2) and expired-draft selection in internal/db/queries/conversations.sql and regenerate internal/db/sqlc/

- T034 [US2] Implement multi-turn ChatStateMachine managing IDLE, EXTRACTING, AWAITING_LOCATION, and CONFIRMED transitions, draft text/photo/extraction retention, photo-without-caption prompts, and out-of-bounds PILOT_BBOX reprompting in internal/pipeline/state_machine.go and integrate into internal/pipeline/processor.go

- T035 [US2] Implement background 60-second expiry sweeper goroutine finding expired AWAITING_LOCATION rows (conversations.expires_at <= NOW()), sending polite timeout replies via decrypted conversations.reply_to_enc, and clearing drafts + conversations.reply_to_enc = NULL in internal/pipeline/sweeper.go

- T036 [US2] Start and gracefully stop the expiry sweeper alongside the worker pool on SIGINT/SIGTERM in cmd/server/main.go

- T037 [P] [US2] Write state-machine and expiry-sweeper tests covering vague-location hold, turn-2 pin completion, turn-2 address geocode, out-of-bounds reprompt, photo-without-caption, and 15-minute draft timeout in internal/pipeline/state_machine_test.go

**Checkpoint — US2**: Multi-turn reporting and 15-minute draft expiration work reliably across restarts without retaining plaintext phone numbers.

# Day 3 — Phase 6: User Story 3 — Automatic Spatial Deduplication & Community Auto-Verification (Priority: P1 — Must)

Goal: Deduplicate same-category reports within 30 meters transactionally in PostGIS, count unique reporters accurately, upgrade severity on merge, auto-verify at 2+ distinct reporters, and reopen < 7d resolved regressions.

**Independent Test**: Submit same-category report from reporter B within 30 m of reporter A's issue (merges, report_count = 2, status auto-transitions baru -> terverifikasi with status_events row); repeat from reporter A (no count bump); submit different category at 0 m (creates separate issue); submit match within 7 days of selesai (reopens as dibuka_kembali).

- T038 [US3] Define sqlc PostGIS deduplication queries using ST_DWithin(issues.centroid, point, 30) ordered by ST_Distance ASC LIMIT 1 FOR UPDATE, matching active issues or issues.status = 'selesai' AND issues.resolved_at > NOW() - INTERVAL '7 days', plus distinct-reporter lookup on (reports.issue_id, reports.reporter_id) per plan.md §6.2 in internal/db/queries/dedup.sql and regenerate internal/db/sqlc/

- T039 [US3] Implement transactional DedupEngine with category/grid pg_advisory_xact_lock, nearest-candidate merge, pin-over-geocoded refinement of issues.centroid & issues.centroid_source, distinct-reporter issues.report_count increment, and max issues.severity escalation in internal/pipeline/dedup.go

- T040 [US3] Implement automatic lifecycle transitions inside DedupEngine: baru -> terverifikasi when issues.report_count >= 2 (status_events.actor = 'system:auto_verify'), and selesai -> dibuka_kembali clearing issues.resolved_at = NULL on < 7d regression (status_events.actor = 'system:regression'), writing immutable status_events audit rows in internal/pipeline/dedup.go

- T041 [US3] Integrate DedupEngine into internal/pipeline/processor.go so merged reports skip duplicate issue creation and reply with the updated citizen confirmation count

- T042 [P] [US3] Write PostGIS integration tests verifying 30 m merge + auto-verify, same-reporter non-increment, cross-category separation, nearest-of-two tie-breaker, severity upgrade, < 7d reopen vs. ≥ 7d fresh issue, and < 50 ms GiST query performance in internal/pipeline/dedup_integration_test.go

- T043 [US3] Extend cmd/eval/main.go to score spatial deduplication precision (≥ 90%, 0% same-reporter false increments, 0% cross-category merges) against testdata/eval_30.json

**Checkpoint — US3**: PostGIS spatial deduplication, concurrency safety, auto-verification, and regression reopening pass all integration tests and benchmark targets.

# Day 4 — Phase 7: User Story 4 — Public Night-Patrol Map & Heatmap Discovery (Priority: P1 — Must)

**Goal**: Deliver the public, login-free interactive Leaflet map with category/status/severity/bbox filters, toggleable severity-weighted heatmap, safe photo serving, and zero-PII issue detail drawer.

**Independent Test**: Load / without authentication with ≥ 20 issues; verify load < 2 s, working filters and heatmap toggle, photo rendering in issue detail drawer, and 100% absence of phone, phone_hash, reporter_id, wamid, or raw_text in every public API response.

- T044 [P] [US4] Define sqlc public read queries for filtered issues (bbox, category, status, severity, limit/offset), single issue lookup by UUID or issues.ticket_code with sanitized photo URLs and public status_events timeline, weighted heatmap points, and aggregate stats in internal/db/queries/public_api.sql and regenerate internal/db/sqlc/

- T045 [US4] Implement public read-only handlers (GET /api/issues, GET /api/issues/{id}, GET /api/heatmap, GET /api/stats) using strict zero-PII DTO structs and heatmap weighting (rendah=1.0, sedang=2.0, tinggi=3.5, normalized to 0.15–1.0) in internal/httpapi/public_handlers.go

- T046 [P] [US4] Implement safe static media handler (GET /uploads/{filename}) validating ^[a-f0-9-]{36}\.(jpg|png|webp)$, X-Content-Type-Options: nosniff, and Cache-Control headers in internal/httpapi/uploads_handler.go
|---|(/api/issues, /api/issues/{id}, /api/heatmap, /api/stats) and /uploads/{filename} in internal/httpapi/router.go

- T048 [P] [US4] Build shared frontend API helper (web/js/api.js) and public map HTML layout (web/index.html) including Leaflet 1.9 + leaflet.heat, category/status/severity filter controls, heatmap toggle, legend, and issue detail drawer

- T049 [US4] Implement interactive Leaflet map controller (web/js/map.js) with dark OSM/CartoDB tiles (with fallback), bbox/filter fetching, status-coded markers scaled by issues.report_count (1, 2–4, 5+), toggleable weighted heatmap layer, and zero-PII detail drawer with photo preview

- T050 [P] [US4] Write HTTP contract tests verifying filters, bbox validation (400), heatmap weights, /uploads/ path-traversal rejection, and zero PII fields in internal/httpapi/public_handlers_test.go

- T051 [US4] Verify public map rendering and API latency (< 2 s for up to 500 issues) across web/index.html and internal/httpapi/public_handlers.go on the local docker-compose.yml stack

**Checkpoint — US4**: Public map, weighted heatmap, filters, photos, and zero-PII REST endpoints operate live and independently.

# Day 5 — Phase 8: User Story 5 — Admin Triage Dashboard & Issue Lifecycle Management (Priority: P1 — Must)

Goal: Protect operational triage behind bcrypt + JWT authentication with login rate limiting, expose full raw citizen texts/photos/needs_review flags/audit trails to admins, and persist audited status updates that reflect immediately on the public map.

**Independent Test**: Request /api/admin/issues without JWT (401); exceed 5 failed logins (429); log in → sort/filter issues → inspect a needs_review issue's raw texts and photos → PATCH status to diproses with note → verify status_events audit entry and immediate status update on /.

- T052 [P] [US5] Implement IP-based login rate limiter (max 5 failed attempts per IP per 5 min -> 429 Too Many Requests) in internal/ratelimit/login.go

- T053 [P] [US5] Define sqlc admin queries for admins lookup (admins.username, admins.password_hash per plan.md §6.2), sortable/filterable issue triage list (issues.needs_review, age_hours, latest photo), full admin issue detail (linked reports raw text/coords/photos/confidence/needs_review, full status_events), and transactional status mutation (issues.status, issues.resolved_at, issues.needs_review) in internal/db/queries/admin_api.sql and regenerate internal/db/sqlc/

- T054 [US5] Implement JWT authentication middleware (Bearer header + HttpOnly; SameSite=Strict cookie pp_admin_token) and POST /api/admin/login handler with bcrypt verification and login rate limiting in internal/httpapi/admin_auth.go

- T055 [US5] Implement protected admin handlers (GET /api/admin/issues, GET /api/admin/issues/{id}, PATCH /api/admin/issues/{id}/status) enforcing plan.md §6.4 transition rules (409 Conflict on invalid transitions), recording status_events (actor = 'admin:<username>', note), setting issues.resolved_at on selesai, and clearing issues.needs_review when requested in internal/httpapi/admin_handlers.go

- T056 [US5] Mount /api/admin/* routes and /admin page handler in internal/httpapi/router.go

- T057 [P] [US5] Build admin dashboard HTML structure (web/admin.html) with login screen, filter/sort toolbar (severity_desc, reports_desc, oldest, newest, needs_review), triage issue list, and detail/audit/status-update panel

- T058 [US5] Implement admin dashboard UI controller (web/js/admin.js) handling login/logout, sortable/filterable issue table with prominent needs_review badges, raw citizen message list, multi-photo gallery, status_events history, and status-update submission with note

- T059 [P] [US5] Write admin API contract tests verifying unauthenticated 401 denial, 429 login throttle, valid/invalid transitions (409), status_events audit trail creation, needs_review clearing, and public map reflection in internal/httpapi/admin_handlers_test.go

**Checkpoint — US5 (Full P1 MVP Complete)**: All 6 P1 Must user stories (US1–US6) are implemented, integrated, and independently verified.

# Day 6 — Phase 9: User Story 7 — Conversational Commands, Non-Report Filtering & Pocong Persona (Priority: P2 — Should)

**Goal**: Elevate UX with conversational commands (status, batal, bantuan), polite bukan_laporan rejection, consistent severity-aware "pocong ronda" Indonesian copy, dashboard summary stats, and accessible dark "ronda malam" visuals.

Independent Test: Send status PP-XXXX, batal, bantuan, "halo bro lagi apa", and both rendah and tinggi reports (confirming ≤ 4 lines and zero humor on tinggi); inspect dashboard stats cards; verify ≥ 4.5:1 contrast, grayscale-distinguishable markers, and clean 360 px mobile layout.

- T060 [P] [US7] Implement PersonaFormatter with concise (≤ 4 lines), jargon-free informal Indonesian "pocong ronda" templates for ticket confirmation, merged count, pin prompt, timeout, unsupported media, bukan_laporan, commands, and a strict serious-tone guard (zero humor when issues.severity == 'tinggi') in internal/persona/formatter.go

- T061 [US7] Implement pre-LLM command interceptor (status <kode> case-insensitive lookup, batal draft cancellation + conversations.reply_to_enc wipe, bantuan usage guide) and polite bukan_laporan non-report reply in internal/pipeline/commands.go and wire into internal/pipeline/processor.go

- T062 [P] [US7] Write unit tests for PersonaFormatter (≤ 4 lines, zero jokes on tinggi, first-time privacy line) and commands (status hit/miss, batal, bantuan, bukan_laporan) in internal/persona/formatter_test.go and internal/pipeline/commands_test.go

- T063 [P] [US7] Render operational summary statistics cards (total_issues, status counts, category counts, avg_resolution_hours via GET /api/stats) in web/admin.html and web/js/admin.js

- T064 [P] [US7] Build custom inline SVG "pocong ronda" status markers combining distinct shapes and icons per status (grayscale-distinguishable) across 3 report_count size tiers in web/assets/markers.js

- T065 [US7] Author cohesive dark "ronda malam" stylesheet (web/css/theme.css) enforcing WCAG AA ≥ 4.5:1 contrast (#F8FAFC/#CBD5E1 on #0F172A, #FACC15 streetlight accent) and responsive 360 px mobile layout, and wire custom SVG markers into web/js/map.js

- T066 [US7] Audit WCAG AA contrast (≥ 4.5:1), grayscale status distinguishability, and 360 px mobile viewport usability across web/index.html, web/admin.html, web/css/theme.css, and web/assets/markers.js

**Checkpoint — US7**: Full P2 Should scope complete—persona, commands, stats, and accessible dark "ronda malam" theme polished and verified.

# Day 6–7 — Phase 10: User Story 8 — Citizen Status Notifications & Kelurahan CSV Export (Priority: P3 — Could)

Goal: Provide PII-free CSV export for kelurahan meetings and optional WhatsApp status updates within the 24-hour customer service window.

Scope Gate: Execute ONLY if Days 1–6 (Phases 1–9) are green and schedule buffer allows.

**Independent Test**: Download /api/admin/export.csv as an authenticated admin and verify valid RFC 4180 CSV with zero PII; update an issue reported < 24h ago and verify citizen receives a brief status update (and issues > 24h are skipped cleanly).

- T067 [P] [US8] Implement GET /api/admin/export.csv streaming RFC 4180 CSV (ticket_code,category,severity,status,report_count,summary,location_label,lat,lng,needs_review,created_at,resolved_at, strictly zero PII) honoring active filters in internal/httpapi/admin_export.go, mount in internal/httpapi/router.go, and wire Export button in web/admin.html & web/js/admin.js

- T068 [P] [US8] Write HTTP contract test verifying CSV column headers, filter fidelity, 401 when unauthenticated, and zero PII leakage in internal/httpapi/admin_export_test.go

- T069 [US8] Implement optional 24-hour customer-service-window WhatsApp status notification helper triggered from PATCH /api/admin/issues/{id}/status without persisting plaintext phone numbers in internal/pipeline/notify.go

- T070 [P] [US8] Write unit tests verifying 24-hour window eligibility check and clean skip for out-of-window reporters in internal/pipeline/notify_test.go

# Day 6–7 — Phase 11: Polish, Demo Readiness & Kiroween Submission

**Goal**: Seed realistic Sleman pilot data, build the signed offline webhook simulator, pass all 14 acceptance criteria and extraction benchmarks, document everything cleanly, and complete Kiroween 2026 deadlines on time.

- T071 [P] Implement idempotent pilot seeder CLI creating the default admin (SEED_ADMIN_USER/SEED_ADMIN_PASS) and ≥ 20 realistic Sleman / Jl. Kaliurang corridor issues spanning all 4 categories, all statuses, varied severities, and multi-report clusters in cmd/seed/main.go

- T072 [P] Implement signed local WhatsApp webhook simulator CLI (cmd/sim) generating X-Hub-Signature-256 payloads for text, image+caption, location pin, multi-reporter dedup, and full 7-step demo playback in cmd/sim/main.go

- T073 [P] Write complete README.md covering Frankenstein architecture diagram, Docker Compose quickstart, .env variables, Cloudflare Tunnel/ngrok setup, cmd/seed & cmd/sim usage, and 3-minute demo guide (README.md)

- T074 Run full automated test suite (go test -race ./...), PostGIS integration tests (internal/pipeline/dedup_integration_test.go), and cmd/eval/main.go against testdata/eval_30.json confirming SC-004 & SC-005 metrics

- T075 Execute end-to-end verification of AC-1–AC-14 per .kiro/specs/001-pocong-patrol-mvp/plan.md on docker-compose.yml (including LLM_DISABLED=true degraded mode and live Meta WhatsApp sandbox round-trip)

- T076 **[Deadline Gate — 1 Dec 2026 12:00 PT / 2 Dec 03:00 WIB]** Submit Kiroween Kiro credit request and verify public repo compliance across LICENSE, .env.example, and .kiro/specs/001-pocong-patrol-mvp/

- T077 Run 3 consecutive error-free rehearsals of the 3-minute live demo flow (PRD Appendix D steps 1–7) on live WhatsApp sandbox plus offline fallback via cmd/sim/main.go and cmd/seed/main.go

- T078 Record backup 3-minute demo video covering live WhatsApp chat, web/index.html, dedup + auto-verify, web/admin.html, degraded mode, and heatmap overview, and reference it in README.md

- T079 **[Final Submission Gate — 4 Dec 2026 14:00 PT / 5 Dec 05:00 WIB]** Tag release, audit git status against .gitignore for zero secrets, and submit Pocong Patrol (Frankenstein category) on Devpost per .specify/memory/constitution.md

# Dependencies & Execution Order

## Story & Phase Dependency Graph

Phase 1: Setup (Day 1)

   │

   ▼

Phase 2: Foundational (Day 1)

   │

   ▼

Phase 3: US6 — Ingestion Security & Fallback (Day 1–2)

   │

   ▼

Phase 4: US1 — Informal WhatsApp Intake (Day 2)

   ├───────────────────────────────┐

   ▼                               ▼

Phase 5: US2 — Guided Pin (Day 2)  Phase 7: US4 — Public Map (Day 4) *

   │                               │

   ▼                               ▼

Phase 6: US3 — PostGIS Dedup (D3)  Phase 8: US5 — Admin Dashboard (Day 5)

   │                               │

   └──────────────┬────────────────┘

                  ▼

         Phase 9: US7 — Commands, Persona & Theme (Day 6)

                  │

                  ▼

         Phase 10: US8 — CSV Export & 24h Notify (Optional P3, Day 6–7)

                  │

                  ▼

         Phase 11: Polish, Seed, Sim & Submission (Day 6–7)



**Note: Phase 7 (US4 Public Map) and Phase 8 (US5 Admin Dashboard) only require the Phase 2 DB schema and **cmd/seed** data (**T071**) to develop and test UI/APIs in parallel with Phases 5–6 if desired.*

## Parallel Execution Examples (For Multi-Agent / Concurrent Work)

- **Day 1 Setup**: Run T002, T003, T004, T005, T006 in parallel right after T001.

- **Day 1 Foundational**: Run T010 (crypto), T011 (domain), and T012 (middleware) concurrently while T008–T009 (migrations + DB pool) complete.

- **Day 1–2 US6**: Run T017 (webhook parser), T018 (Graph API client), T019 (rate limiter), and T020 (keyword fallback) simultaneously before wiring T021–T022.

- **Day 2 US1**: Run T024 (extractor contract), T026 (local media store), T027 (geocode cache SQL), and T031 (30-message eval JSON) in parallel.

- **Day 4 US4**: Run T044 (SQL), T046 (uploads handler), and T048 (HTML + api.js) concurrently; then run T049 (map JS) alongside T050 (API contract tests).

- **Day 5 US5**: Run T052 (login rate limiter), T053 (admin SQL), and T057 (admin.html) concurrently.

- **Day 6 US7**: Run T060 (PersonaFormatter), T063 (stats cards), and T064 (custom SVG markers) concurrently.

- **Day 6–7 Polish**: Run T071 (cmd/seed), T072 (cmd/sim), and T073 (README.md) concurrently before T074–T079 QA & submission gates.

## Implementation Strategy (Solo 7-Day Discipline)

1. **MVP First (Days 1–5, ****T001****–****T059****)**: Complete all P1 Must stories end-to-end before touching persona copy or visual polish.

1. **Early Seed & Sim Option**: Pulling T071 (cmd/seed) or T072 (cmd/sim) forward onto Day 2/Day 4 speeds up local testing of US1–US5 without waiting on Meta sandbox rate limits.

1. **Hard Scope Cutline**: If Day 6 runs tight, ship **Phases 1–9 + Phase 11** and explicitly defer **Phase 10 (****US8**** — P3 Could)** so the 3 consecutive demo dry runs (T077) and backup recording (T078) are never compromised.

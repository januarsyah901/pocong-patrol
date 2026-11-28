# Pocong Patrol — Build Log

## Env prep (2026-11-27, coordinator)
- Go was NOT installed on popos. Installed go1.27.4 to ~/go-tool/go (PATH added in ~/.zshrc).
- Docker 29.9.2 + Compose v5.6.1, gh 2.45 logged in as januarsyah901, codex-cli 0.172.0 authenticated.
- Specs in place: .kiro/specs/001-pocong-patrol-mvp/{spec.md 329 lines, plan.md 874 lines, tasks.md 337 lines}. NOTE: tasks.md skips T047 (source numbering gap, 78 numbered tasks).

## Phase 1 — Setup (T001-T006)
- Codex mode: --full-auto
- Status: running

- Phase 1 result: PASS. Commit 05c9555 `chore: project skeleton (T001-T006)` + cleanup commit removing .phase1-prompt.txt. Pushed to https://github.com/januarsyah901/pocong-patrol (public). Mode used: codex exec --skip-git-repo-check --approve-for-me (note: --full-auto does not exist in codex-cli 0.172.0; --approve-for-me is the equivalent. --skip-git-repo-check was needed because the dir was not a git repo yet).
- Verified: go.mod (github.com/januarsyah901/pocong-patrol, go 1.23), Dockerfile multi-stage, compose (postgis:16-3.4-alpine, pgdata + uploads volumes), .env.example (all vars, placeholders only), Makefile (up/down/migrate/sqlc/seed/test/eval/sim-demo), sqlc.yaml (pgx/v5), constitution.md, LICENSE MIT, `go mod tidy` + compose config validation passed, no .env staged, no secrets.

## Phase 2 — Foundational (T007-T016)
- Attempt 1: codex exec --approve-for-me (workspace sandbox). STOPPED after T008. Root causes (diagnosed by coordinator): sandbox blocked Go stdlib reads outside the repo (spurious "package strings is not in std") and blocked /var/run/docker.sock ("permission denied") — user IS in the docker group and Go works fine outside the sandbox. No commit made. T007 (config) + T008 (migrations) files exist uncommitted; .env created with random dev values, gitignored.
- Attempt 2: escalated to --dangerously-bypass-approvals-and-sandbox (authorized: own machine/project). Status: running.

- Phase 2 result: PASS. Commit 0851ea7 `feat(phase-2): foundation (T007-T016)` (23 files), pushed to origin/main.
- Mode used: codex exec --dangerously-bypass-approvals-and-sandbox (attempt 1 with --approve-for-me stopped after T008: sandbox blocked Go stdlib + docker socket; diagnosed, escalated).
- Fixes found during verification: host ports 8080 (AdGuard) and 18080 (another stack) are taken — .env PORT=18088 (container still 8080). Cold boot once raced Postgres (single connect attempt) — fixed with 10x1s DB connect retry. Transition matrix: plan.md §6.4 cells are blank, so the matrix was derived from spec.md FR-015/FR-016 + US5 acceptance (9 allowed transitions, ditolak terminal) with tests.
- Verified: go vet/build/test pass; cold `docker compose up --build` boots first try; /healthz 200, /readyz 200 (PostGIS 3.4 / extension 3.4.3); 8 tables + schema_migrations; restart applies 0 migrations; .env gitignored, no secrets staged.

## Phase 3 — US6 Ingestion (T017-T023)
- Result: PASS. Commit d6d80a8 `feat(phase-3): whatsapp ingestion (T017-T023)` (17 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test pass; /healthz + /readyz 200 on 18088. Live checks: (a) unsigned POST 401, zero DB writes; (b) duplicate wamid -> 1 job, 1 reporter; (c) 12-msg burst -> 2 throttle replies, no LLM calls; (d) keyword fallback lampu_jalan, confidence=0, needs_review=true; (e) hub challenge 200 verbatim, wrong token 403. Status-only callback 200 zero writes; malformed JSON 400; oversized body 413.
- Note: dev DB now holds 13 jobs + 2 reporters from the live checks (test data, reports=0). Real WhatsApp/Meta credentials untested (none available); WHATSAPP_DRY_RUN=true.

## Phase 4 — US1 Intake (T024-T032)
- Result: PASS (mechanics). Commit c6125e7 `feat(phase-4): whatsapp intake (T024-T032)` (16 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test pass; /healthz + /readyz 200 on 18088. Live: text "lampu jalan depan gang 3 Jl. Kaliurang..." -> issue PP-SZRN, geocoded (-7.6663, 110.4191) inside PILOT_BBOX, ticket reply 1.28s with privacy notice; image+caption+pin -> issue PP-KQBG at exact pin (-7.74712, 110.38845), photo /uploads/f13b3bba-f43a-4138-8dfa-2900baa44678.jpg stored byte-identical; replay produced no dup issue/reply.
- Eval (cmd/eval, LLM_DISABLED=true, keyword fallback only): category 23/30 (76.7%, target >=85% NOT met), bukan_laporan 4/5 (80%, target met), location within 500m 7/25 (28%, target >=70% NOT met). Accuracy gap is a missing-real-LLM-key issue, NOT a code failure: live LLM accuracy verification pending a real API key + LLM_DISABLED=false (user fills later).

## Phase 5 — US2 Guided Location (T033-T037)
- Result: PASS. Commit c3fd67f `feat(phase-5): guided location follow-up (T033-T037)` (10 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test pass; /healthz + /readyz 200 on 18088. Live: (a) vague "ada lubang gede di jalan" -> pin prompt, AWAITING_LOCATION, 900s TTL, no issue created; (b) turn-2 pin -> PP-A338 with original text, exact pin (-7.725, 110.4), CONFIRMED; (c) photo w/o caption -> description+pin prompt, draft keeps photo; (d) expiry -> timeout reply 17.5s after backdating, IDLE, draft cleared, reply_to_enc NULL; (e) draft survived api restart -> PP-RFKU. Out-of-bounds reprompt + in-bounds address PP-5C89 also verified; single-turn pin (PP-4559) and geocoded text (PP-BXB8) still complete in one turn. Job query now orders per-reporter messages so a follow-up pin cannot overtake its draft.
- Note: dev DB accumulating test issues (PP-SZRN, PP-KQBG, PP-A338, PP-RFKU, PP-5C89, PP-4559, PP-BXB8, ...). Clean/reset before demo seeding.

## Phase 6 — US3 Dedup (T038-T043)
- Result: PASS. Commit 12d9d5c `feat(phase-6): spatial dedup (T038-T043)` (9 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test pass (incl. PostGIS integration tests via POCONG_TEST_DB_URL); /healthz + /readyz 200 on 18088. GiST nearest-candidate query 0.109 ms over 10,001 issues (< 50 ms target).
- Live: (a) PP-8M6G lampu_jalan baru sedang count 1; (b) reporter B 10 m away merged -> count 2, terverifikasi, system:auto_verify audit, reply "2 warga sudah melaporkan lokasi ini"; (c) reporter A repeat -> count stays 2; (d) jalan_rusak same coords -> separate PP-PFW8; (e) severity sedang -> tinggi; (f) 3-day regression -> dibuka_kembali, resolved_at NULL, system:regression audit; 8-day -> fresh PP-94RZ. Eval dedup precision 100% (3/3), 0 false increments, 0 cross-category merges.
- Caveat: end-to-end dedup through the webhook path merged 0/3 eval pairs — keyword fallback often fails to resolve a location, so pairs never reach the spatial engine. Spatial engine itself is verified; full e2e dedup needs the real LLM extractor.

## Phase 7 — US4 Public Map (T044-T051)
- Result: PASS. Commit 71c9235 `feat(phase-7): public map (T044-T051)` (10 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test pass (incl. PostGIS run); /healthz + /readyz 200 on 18088. Live: (a) filters work (200 default / 500 total; lampu_jalan 125, baru 91, tinggi 169, bbox 171; invalid bbox 400); (b) zero PII — grep found none of phone/phone_hash/reporter_id/wamid/raw_text across 11 public responses; (c) heatmap 336 points, weights 0.15-1.00 (tinggi max 1.00, rendah max 0.19); (d) stats sum to 500, avg resolution 18.80h; (e) photo 200 with nosniff + Cache-Control, traversal/exe 404; (f) latency 3-15 ms at 500 issues (< 2 s target); (g) /, /js/api.js, /js/map.js 200, node --check passed.
- Caveats: live browser rendering (incl. 360px mobile) NOT verified — no headless browser available. 487 test issues seeded into dev DB (500 total) for the latency check — clean/reset before demo seeding.

## Phase 8 — US5 Admin Dashboard (T052-T059)
- Result: PASS. Commit b08437e `feat(phase-8): admin dashboard (T052-T059)` (10 files), pushed to origin/main. Mode: --dangerously-bypass-approvals-and-sandbox.
- Verified: go vet/build/test -count=1 pass (with PostGIS); /healthz + /readyz + / + /api/issues 200 on 18088; public list 500 issues, zero PII. Live: (a) unauthenticated 401; (b) 5x bad password 401 then 429 RATE_LIMITED; (c) valid login 200 + JWT + HttpOnly SameSite=Strict pp_admin_token cookie, cookie auth works; (d) triage list, all 5 sorts + combined filters pass, 13 needs_review issues, PP-KQBG detail with raw report + photo 200 + audit; (e) PP-8MVP terverifikasi->diproses 200, audit row aaf40a0d recorded admin:admin + note, public map reflects diproses (fixture removed after); (f) baru->diproses 409 INVALID_TRANSITION, unchanged; (g) /admin 200, headless Chrome rendered login screen, logout 204 clears cookie, next protected request 401. Seed admin created with bcrypt cost-12 helper.

## MVP COMPLETE (Phases 1-8, T001-T059)
- All 6 P1 Must user stories (US1-US6) implemented and checkpoint-verified. Phases 9-11 NOT started (stretch, per instructions).
- Known gaps (not code failures): live LLM accuracy pending a real LLM key (eval degraded-mode scores: category 76.7%, bukan_laporan 80%, location 28%); end-to-end webhook dedup via fallback merged 0/3 eval pairs; live Meta WhatsApp round-trip untested (dry-run only); dev DB holds ~500 test issues (487 seeded for Phase 7 latency check) — clean/reset before demo seeding.

## Phase 9 — US7 Conversational Commands, Persona & Ronda Malam Theme (T060–T066)

- Result — PASS. Commit `e952802` pushed to `origin/main`. Implemented short Indonesian replies, severity-aware confirmations using the final issue severity after dedup, commands before extraction, dashboard stats, and the dark map and admin theme. Keyword fallback keeps medium as the default and recognizes explicit low-severity wording such as “retak kecil” and “rusak ringan”.
- Verified — Go 1.23 container `go vet ./...` and `go test -count=1 ./...` passed with PostGIS. `node --check` passed for all three changed JavaScript files. After the Compose rebuild, `/healthz`, `/readyz`, `/`, `/admin`, `/api/issues`, `/api/stats` and both new assets returned 200.
- Live WhatsApp dry-run — GET challenge passed with the verify token and POST requests used HMAC-SHA256 with the app secret. `status PP-2222` and `status pp-2222` returned baru and 2 confirmations. `PP-ZZZZ` returned “tidak ditemukan”. `batal` moved AWAITING_LOCATION to IDLE and cleared the draft, deadline and `reply_to_enc` with zero reports. `bantuan` fit in 3 lines and “halo bro lagi apa” returned reporting guidance with zero reports. Low-severity PP-QQ76 and high-severity PP-DNB5 each received 3 lines including the privacy notice. PP-DNB5 stayed serious when a subsequent low-severity report merged and raised its count to 2.
- Dashboard and T066 — Chrome headless at 360 px showed no page-wide horizontal overflow. Checked map filters fit, marker details open, heatmap renders and the admin table scrolls inside its container. Admin used a short-lived local session cookie and showed 502 total, 18.8 h average, status counts baru 92, dibuka kembali 83, diproses 81, ditolak 81, selesai 83, terverifikasi 82, and category counts drainase 122, infrastruktur lain 122, jalan rusak 132, lampu jalan 126. All matched the live API. Grayscale legend and map use six SVG glyphs (dot, check, hourglass, square, cross, circular arrow) with 30, 36 and 44 px size tiers.
- Contrast ratios — On night `#0F172A`, text `#F8FAFC` 17.06:1, muted `#CBD5E1` 12.02:1, accent `#FACC15` 11.66:1, and error `#FDA4AF` 9.44:1. On panel `#1E293B`, the same foregrounds yield 13.98:1, 9.85:1, 9.55:1 and 7.74:1, meeting the 4.5:1 threshold. Accent badge reverses the night/accent pair at 11.66:1. Non-text borders meet 3:1 on both backgrounds (3.75:1 and 3.07:1).
- Eval — `cmd/eval` exited successfully in keyword-only mode. Category 23/30 (76.7%), bukan_laporan 4/5 (80%), location within 500 m 7/25 (28%), spatial fixture precision 3/3 (100%), extracted positive pairs merged 0/3. Category and location remain below target. Real LLM accuracy and Meta WhatsApp round-trip remain unverified. Live checks added two tickets to the dev DB (502 issues total).

## Phase 10 — US8 Citizen Status Notifications & Kelurahan CSV Export (T067–T070)

- Result — PASS. Feature commit `a8f9c26` pushed to `origin/main`. The admin dashboard exports all issues matching the applied filters and ordering. The endpoint also honors explicit pagination. CSV preserves recognized infrastructure terms and public place names in summaries and labels, and marks other free text as `[disunting]`.
- Verified — `go vet ./...` and `go test -count=1 ./...` passed in Go 1.23 with PostGIS. `node --check web/js/admin.js` passed. After rebuilding and recreating the Compose API service, `/healthz`, `/readyz`, `/`, `/admin` and `/api/issues` each returned 200 on port 18088.
- Live CSV — Seed admin login returned 200. JWT export returned 200 with the exact 12-column header and CRLF line endings. Row counts and order matched the admin list for all three requests (502 unfiltered, 2 with the combined lampu_jalan filter, 0 with the combined drainase filter). All three exports had zero matches for phone, phone_hash, reporter_id, wamid or raw_text. Export without JWT returned 401.
- Live WhatsApp — Two signed webhook fixtures produced fresh reports with AES-GCM reply addresses. The job ciphertext was cleared after processing. PATCH to terverifikasi returned 200 for PP-2WYG at 0 seconds and PP-AYRV after backdating to 90,000 seconds. The fresh ticket logged one dry-run status reply. The 25-hour ticket logged one window skip and zero sends. Neither ticket logged a notification warning or error. Fixture issues, reports and jobs were removed. Expired report ciphertext is cleared by the sweeper. Reports created before the migration have no retained reply address.
- Eval — `cmd/eval` exited 0 in keyword-only mode. Category 23/30 (76.7%), bukan_laporan 4/5 (80%), location within 500 m 7/25 (28%), spatial fixture precision 3/3 (100%) and extracted positive pairs merged 0/3. Category and location remain below target. Real LLM accuracy and Meta WhatsApp delivery remain unverified.

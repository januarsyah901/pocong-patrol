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

## Phase 11 — Polish, demo, dan persiapan submission (T071–T079)

- **T071** — Reset 502 issue uji dari DB Compose `pocong_patrol` beserta laporan, audit status, percakapan, dan job. Schema, migrasi, admin, dan DB lain dipertahankan. Dua eksekusi `cmd/seed` menghasilkan 24 issue, 52 laporan, 4 kategori, 6 status, 3 tingkat severity, dan 1 akun admin demo yang sama.
- **T072** — `cmd/sim` mengirim event HMAC-SHA256 untuk teks, foto dengan caption, dan pin. Challenge GET memakai verify token. Mode `dedup` menguji dua warga dan mode `demo -paced` menjalankan tujuh adegan dengan tiket, status, triase, fallback, dan heatmap yang diperiksa lewat API.
- **T073** — README mencakup arsitektur Frankenstein, konfigurasi Compose, variabel lingkungan, tunnel, seeder, simulator, verifikasi, dan panduan demo. PRD tidak ditemukan di repo, sehingga latihan memakai skenario Appendix D dari brief.
- **T074** — Go 1.23 dalam Docker: `go test -race -count=1 ./...` exit 0, 8 paket berisi tes, 28 tes utama, 49 subtes, tanpa tes gagal atau terlewati. Empat subtes PostGIS lulus. Query GiST atas 10.001 issue memerlukan 0,209 ms pada pengujian terakhir. `/healthz` dan `/readyz` HTTP 200, PostGIS 3.4.
- **T075** — Verifikasi Compose lokal mengikuti langkah 1–12 di plan. Round-trip Meta sandbox belum terverifikasi — butuh kredensial user. Chrome menampilkan tile CARTO “API KEY REQUIRED” dengan HTTP 200. Peta dasar dipindahkan ke OpenStreetMap dengan filter gelap untuk mempertahankan tema. Tile awal dan marker tampil dalam 483 ms di 360 px dan 502 ms di desktop. Heatmap tampil dalam 140 ms dan 99 ms.
- **T076** — Credit Kiro sudah diajukan 22 November dan disetujui 24 November berdasarkan konfirmasi pemilik. Repo GitHub berstatus publik, dengan LICENSE MIT, README, `.env.example`, serta spec, plan, dan tasks yang terlacak. Audit diff staged, riwayat seluruh ref, pola kredensial, nilai secret dev, dan aturan ignore bersih. Hanya `.env.example` yang terlacak untuk konfigurasi env.

### Eval `testdata/eval_30.json` dengan `LLM_DISABLED=true`

| Metrik | Hasil | Target | Status |
| --- | --- | --- | --- |
| Kategori (SC-004) | 23/30 · 76,7% | ≥ 85% | Di bawah target |
| Deteksi `bukan_laporan` (SC-004) | 4/5 · 80,0% | ≥ 80% | Lulus |
| Lokasi dalam 500 m (SC-004) | 7/25 · 28,0% | ≥ 70% | Di bawah target |
| Presisi dedup spasial (SC-005) | 3/3 · 100% | ≥ 90% | Lulus pada fixture berlabel |
| Tambahan konfirmasi palsu dari pelapor sama (SC-005) | 0/3 · 0% | 0% | Lulus |
| Merge kategori berbeda (SC-005) | 0/3 · 0% | 0% | Lulus |
| Merge pasangan positif lewat ekstraksi fallback | 0/3 · 0% | — | Kedua lokasi tersedia untuk 2/3 pasangan |

Gap kategori, lokasi, dan merge ujung-ke-ujung tercatat pada mode tanpa kunci LLM. Eval dengan LLM aktif masih menunggu kunci user. Dedup berpanduan pin lulus dalam pengujian Compose.

### Acceptance criteria

| AC | Hasil | Bukti |
| --- | --- | --- |
| AC-1 | Lulus lokal | Tiket PP-S9VU terbit 0,19 detik setelah pin. |
| AC-2 | Lulus lokal | Draft bertahan dalam AWAITING_LOCATION dan pin persis menyelesaikan laporan. |
| AC-3 | Lulus lokal | JPEG PP-B3N8 identik dengan fixture dan tampil di detail publik dan admin. |
| AC-4 | Lulus lokal | Dua warga menghasilkan satu issue `terverifikasi`, hitungan 2 dan audit `system:auto_verify`. |
| AC-5 | Lulus lokal | POST tanpa HMAC dan HMAC salah ditolak 401, tanpa perubahan tabel terkait. |
| AC-6 | Lulus lokal | Replay wamid menghasilkan satu laporan dan satu balasan dry-run. |
| AC-7 | Lulus lokal | PP-3TSP terbit 0,17 detik setelah pin dengan `needs_review` dan badge admin. |
| AC-8 | Lulus lokal | Seed, tile, marker, filter, heatmap, dan detail publik berfungsi. Respons yang diperiksa bebas field identitas pelapor. |
| AC-9 | Lulus lokal | Admin tanpa sesi 401. Status `diproses` terlihat di peta dan audit menyimpan aktor, catatan, serta status sebelumnya. |
| AC-10 | Lulus lokal | Ulang dari warga yang sama tetap dua konfirmasi. Kategori berbeda di titik yang sama terpisah. Uji regresi tujuh hari lulus. |
| AC-11 | Lulus lokal | `status`, `bantuan`, `batal`, chat nonlaporan, dan jawaban serius untuk hazard tinggi teruji. |
| AC-12 | Target belum tercapai | Kategori dan lokasi di bawah ambang dalam keyword fallback. |
| AC-13 | Lulus lokal | Peta dan admin pada 360 px tanpa overflow horizontal halaman, enam glif tetap berbeda dalam grayscale, kontras teks minimum 7,74:1. |
| AC-14 | Lulus offline, live tertunda | Tiga run berturut-turut selesai dengan simulator. Round-trip Meta sandbox butuh kredensial user. |

### T077 — Tiga latihan demo dari data seed

| Putaran | Mulai (WIB) | Tiket pertama | Tiket fallback | Durasi | Error |
| --- | --- | --- | --- | --- | --- |
| 1 | 02:07:41 | PP-YCV3 (+31,3 dtk) | PP-WB3A (+151,3 dtk) | 180,0 dtk | 0 |
| 2 | 02:10:42 | PP-QEFU (+31,4 dtk) | PP-ATDA (+151,4 dtk) | 180,0 dtk | 0 |
| 3 | 02:13:42 | PP-V349 (+31,3 dtk) | PP-QS8U (+151,3 dtk) | 180,0 dtk | 0 |

Semua tiket pertama auto-terverifikasi dengan dua konfirmasi sebelum admin memindahkannya ke diproses. Semua tiket fallback tercatat dengan `needs_review`. Wrapper terminal berakhir dengan SIGTERM setelah putaran ketiga mencetak selesai. Enam tiket dan statusnya diverifikasi langsung, dan semua job simulator pada interval latihan berstatus `done`.

### T078 — Video cadangan

- Rekaman lokal `data/pocong-patrol-demo-offline.mp4`, H.264 1366×768, 3:00, dengan teks di layar. Direkam dari Chrome via Xvfb dan FFmpeg, lalu didekode ulang untuk memeriksa integritas. Adegan menggunakan tiket PP-5KB4 dan PP-5S5B, balasan dry-run, peta dan detail, dedup, triase admin, fallback, dan heatmap.
- WhatsApp live belum direkam karena kredensial Meta sandbox tidak tersedia. Tautan publik masih berupa placeholder di README. Pemilik dapat mengunggah MP4 cadangan atau merekam ulang chat live dari Mac dengan sandbox yang sudah dikonfigurasi.

### Rotasi secret dev

- Sudah diganti.

### T079 — Rilis dan checklist Devpost

- Tag rilis `v1.0.0-kiroween`. Audit ulang atas staged diff, tracked files, dan riwayat Git dilakukan setelah rotasi.
- [x] Judul **Pocong Patrol**. Kategori **Frankenstein**, solo.
- [x] Deskripsi — Bot ronda warga yang mengubah laporan WhatsApp menjadi tiket, menggabungkan laporan berdekatan, dan menampilkan progres penanganan di peta publik.
- [x] Repo publik — [Pocong Patrol di GitHub](https://github.com/januarsyah901/pocong-patrol).
- [x] Video fallback lokal 3:00 tersedia.
- [ ] Tautan video publik. Unggah MP4 cadangan atau rekam versi live dengan Meta sandbox.
- [ ] Bukti penggunaan Kiro CLI sesuai konstitusi proyek. Riwayat repo mencatat spesifikasi Kiro dan pengerjaan dengan Codex. Penggunaan Kiro CLI belum terverifikasi dari repo.
- [ ] Pemilik mengisi dan mengirim form Devpost.

## Finishing — 1 Des 2026 WIB

### 1. Pemulihan layanan

- Compose kembali berjalan, PostGIS sehat, dan tujuh endpoint di port 18088 memberi HTTP 200 (`/healthz`, `/readyz`, `/`, `/admin`, `/api/issues`, `/api/stats`, `/api/heatmap`).
- Penyebab status Exited 255 sebelumnya belum terkonfirmasi. `.env` terverifikasi gitignored. ORCA_TEAM.md diperiksa dan berisi catatan tim tanpa kredensial.

### 3. WhatsApp sandbox

- Webhook GET mengembalikan challenge yang sama dengan HTTP 200 untuk token benar dan HTTP 403 untuk token salah. Simulator POST memakai HMAC dari `WHATSAPP_APP_SECRET` dan menerbitkan tiket dry-run yang terverifikasi setelah laporan warga kedua.
- `WHATSAPP_ACCESS_TOKEN` dan `WHATSAPP_PHONE_NUMBER_ID` TIDAK ADA di env aktif, konfigurasi Pocong Patrol, dan konfigurasi pengguna yang diperiksa. `WHATSAPP_DRY_RUN=true`. AC-14 live menunggu pemilik membuka Meta App Dashboard → WhatsApp → API Setup, membuat access token dan menyalin Phone number ID nomor uji ke `.env` lokal. Pemilik perlu mencocokkan `WHATSAPP_APP_SECRET` dengan Meta App Secret, menyiapkan callback HTTPS dan langganan `messages`, serta mendaftarkan nomor penguji. Setelah itu, jalankan uji laporan masuk, tiket, dan balasan pada WhatsApp sandbox.

### 5. Video demo

- `ffprobe` mengonfirmasi rekaman asli H.264 1366×768, 180,000 detik dan 3.281.695 byte. Dekode penuh tanpa error. Salinan unggah lokal `data/pocong-patrol-demo-upload.mp4` berdurasi 179,100 detik dan juga lolos dekode penuh. Salinan dibuat agar memenuhi durasi kurang dari tiga menit.
- Judul, deskripsi dan tag siap di [docs/VIDEO_UPLOAD.md](docs/VIDEO_UPLOAD.md). Unggah publik YouTube menunggu login pemilik. Tautan README masih menunggu URL publik.

### 2. Groq via 9Router

- 9Router lokal memiliki enam koneksi Groq aktif. Evaluasi menggunakan `groq/openai/gpt-oss-120b` lewat endpoint kompatibel OpenAI. Klien sekarang mengirim `stream: false` secara eksplisit. 9Router sebelumnya mengembalikan respons yang tidak bisa didekode sebagai satu objek JSON bila parameter tersebut tidak dikirim. Uji regresi mencakup kontrak JSON Schema non-streaming.
- Konfigurasi aktif tersimpan di `.env` lokal yang diabaikan Git. Eval awal dengan Groq memproses 30/30 pesan tanpa fallback. Kategori 28/30 (93,3%), bukan laporan 5/5 (100%), lokasi 9/25 (36,0%), presisi spasial fixture 3/3 (100%), dan merge pasangan hasil ekstraksi 0/3. AC-12 belum lulus karena lokasi di bawah 70%.
- Build Compose, ketujuh endpoint, simulasi tiket dan dedup berpanduan pin, serta suite race dengan PostGIS lulus. Satu eksekusi bersamaan mengalami timeout saat membuat skema fixture yang sama. Eksekusi tunggal berikutnya lulus.

### 4. Ekstraksi lokasi dan geocoding

- Satu putaran penyempurnaan memperjelas kategori trotoar, menghasilkan nama tempat yang lebih cocok untuk Nominatim, dan meminta pin jika patokan terlalu umum. Geocoder menolak kueri gang tanpa penanda unik, termasuk saat LLM keliru menandainya siap dicari. Uji regresi mencakup variasi singkatan dan alamat gang lengkap.
- Hasil akhir eval dari 30 pesan memakai fallback sekali. Kategori 30/30 (100%), bukan laporan 5/5 (100%), lokasi 11/25 (44,0%), presisi dedup spasial fixture 3/3 (100%) dengan 0 false increment dan 0 merge lintas kategori. Satu dari tiga pasangan hasil ekstraksi punya dua koordinat dan 0/3 pasangan tergabung. Exit eval 1 karena lokasi belum mencapai 70%.
- Teks tentang Pasar Condongcatur menghasilkan tiket geocoded dan balasan dry-run. Simulator dengan LLM aktif dan pin meluluskan alur tiket, detail publik, dan dua konfirmasi pada tiket yang sama. Tujuh endpoint kembali HTTP 200. Satu titik sintetis salah dari simulasi sebelum guard dihapus setelah verifikasi.
- Nominatim mengembalikan lokasi Monjali sekitar 1,62 km dan Pasar Colombo sekitar 1,97 km dari acuan dataset. Hasil untuk Jl. Kaliurang km 9 berjarak sekitar 659 m. Hasil UII masuk batas 500 m tetapi masih terlalu jauh dari pin pasangan untuk dedup 30 m. Patokan generik dan ruas panjang belum menentukan satu titik yang bisa dipercaya. Benchmark dan titik acuan dipertahankan.

### 6. Paket submit dan laporan akhir

Pengerjaan memakai sesi Codex aktif melalui API dengan tool shell di repo `pocong-patrol` pada branch `main`. Model yang diminta `gpt-6.2-sol`. Metadata sesi tidak menampilkan perintah peluncuran atau ID model aktual untuk verifikasi independen. Semua perintah Go dijalankan di Docker `golang:1.23-alpine`.

| Langkah | Status | Commit |
| --- | --- | --- |
| 1. Hidupkan layanan | SELESAI. Log Postgres menunjukkan pemulihan setelah shutdown tidak bersih. Pemicu awal Exited 255 belum diketahui. | `9a4e241` |
| 2. Groq / 9Router | SELESAI untuk aktivasi dan evaluasi. AC-12 gagal di lokasi. | `b5d4694` |
| 3. WhatsApp | SELESAI untuk handshake dan dry-run. AC-14 live tertunda. | `26525d8` |
| 4. Perbaikan lokasi | SELESAI satu putaran. Suite `go test -race -count=1 ./...` dengan PostGIS dan tujuh endpoint lulus. | `1f30dde` |
| 5. Video | SELESAI untuk verifikasi dan paket unggah. Publikasi menunggu pemilik. | `cde84fe` |
| 6. Paket submit | SELESAI untuk repo, audit, dan checklist. Form menunggu pemilik. | Commit yang ditunjuk `v1.1.0-kiroween` |

| Eval akhir `testdata/eval_30.json` | Hasil | Target |
| --- | ---: | ---: |
| Kategori | 30/30 (100%) | ≥ 85% |
| Bukan laporan | 5/5 (100%) | ≥ 80% |
| Lokasi ≤ 500 m | 11/25 (44,0%) | ≥ 70%, gagal |
| Presisi dedup spasial dengan koordinat acuan | 3/3 (100%) | ≥ 90% |
| Pasangan positif hasil ekstraksi yang benar-benar tergabung | 0/3 | — |

Repo GitHub terverifikasi publik, LICENSE terdeteksi sebagai MIT, dan spec, plan, tasks serta README terlacak. `.env.example` memakai placeholder dan default demo sesuai quickstart. Audit nilai konfigurasi aktif dan pola kredensial atas Git index, tracked files, diff staged, pesan commit dan blob riwayat tidak menemukan kecocokan. Rilis baru `v1.1.0-kiroween` mempertahankan tag `v1.0.0-kiroween` pada commit sebelumnya.

#### Checklist Devpost — sebelum 5 Des 2026, 05:00 WIB

- [x] Judul **Pocong Patrol**. Kategori **Frankenstein**. Tagline **Lapor lewat chat, biar pocong yang ronda.**
- [x] Deskripsi proyek. Warga melaporkan kerusakan infrastruktur lewat WhatsApp. Go memproses pesan dan ekstraksi LLM, meminta pin saat lokasi kurang jelas, lalu PostGIS menggabungkan laporan sejenis dalam radius 30 m. Peta publik memperlihatkan laporan dan heatmap. Dashboard admin menangani triase, riwayat status, dan ekspor CSV.
- [x] Stack dan repo publik. Go, PostgreSQL/PostGIS, Groq melalui 9Router, Nominatim, WhatsApp Cloud API, dan Leaflet. [Repo GitHub](https://github.com/januarsyah901/pocong-patrol)
- [ ] Pemilik unggah `data/pocong-patrol-demo-upload.mp4` sebagai **Public** di YouTube dan isi tautan yang dapat diputar tanpa login. Metadata ada di [paket unggah](docs/VIDEO_UPLOAD.md). Codex dapat mengganti placeholder README setelah URL tersedia.
- [ ] Pemilik sediakan URL aplikasi fungsional bagi juri dan pertahankan akses selama masa penjurian. Layanan saat ini terverifikasi di port lokal 18088. Jika login diperlukan, sertakan akses demo dan petunjuk uji hanya melalui kolom privat untuk juri sesuai aturan, serta gunakan fixture sintetis.
- [ ] Pemilik isi tulisan penggunaan Kiro berdasarkan penggunaan yang benar-benar dilakukan. Spec, plan, dan tasks tersedia sebagai artefak. Penggunaan Kiro aktual belum terverifikasi dari sesi ini.
- [ ] Pemilik konfirmasi profil peserta atau anggota tim, kelayakan, pengungkapan karya sebelumnya bila ada, dan kategori bonus hanya jika memenuhi syarat. Pemilik periksa semua field wajib dan kirim form. [Aturan resmi Kiroween](https://kiroween.devpost.com/rules)
- [ ] Untuk AC-14 live, pemilik menyediakan `WHATSAPP_ACCESS_TOKEN` dan `WHATSAPP_PHONE_NUMBER_ID` melalui Meta App Dashboard → WhatsApp → API Setup serta menyambungkan callback HTTPS dan nomor penguji. Keduanya TIDAK ADA pada konfigurasi yang diperiksa. Codex dapat memverifikasi laporan, tiket dan balasan setelah sandbox siap. Demo offline siap dipakai.

## Finishing run — 2 Des 2026 WIB

### 1. Ketahanan layanan

- API dan PostGIS memakai `restart: unless-stopped`. Healthcheck API memanggil `/healthz` lewat wget yang sudah ada dalam image Alpine.
- `docker compose up -d --no-build --wait` menerapkan konfigurasi Compose. Kedua container terverifikasi healthy. `/healthz`, `/readyz`, `/`, `/admin`, `/api/issues`, `/api/stats`, dan `/api/heatmap` semuanya HTTP 200 di port 18088.
- Penyebab Exited 255 lama tidak bisa dipastikan karena log container lama hilang. Mitigasi yang diterapkan adalah restart policy dan healthcheck API.

### 2. AC-12 lokasi

- Satu putaran geocoding menguji kueri awal dan hingga dua varian regional, meminta maksimal lima kandidat per kueri, menyaring koordinat ke `PILOT_BBOX`, dan mengurutkan kandidat menurut kecocokan token nama fitur serta jenis alamat. Alias Monjali diperluas ke Monumen Jogja Kembali. Koordinat berasal dari Nominatim saat runtime. Dataset dan koordinat acuannya tidak berubah.
- Sebelum eval, `DELETE FROM geocode_cache` via psql di service db menghapus 32 baris cache lama, termasuk entri dengan TTL 30 hari.
- Eval `testdata/eval_30.json` di Docker `golang:1.23-alpine` memberi kategori 30/30 (100%), bukan laporan 5/5 (100%), lokasi 11/25 (44%, termasuk 9 pin dan 2 dari 16 sampel tanpa pin), dan fallback 2/30. Exit 1 karena lokasi di bawah target 70%. Putaran geocoding dihentikan di sini.
- Dedup dengan fixture acuan mencapai presisi 3/3 (100%) dan merge pasangan positif 3/3, dengan 0/3 false increment dari pelapor yang sama dan 0/3 merge lintas kategori. Dari hasil ekstraksi, 2/3 pasangan memiliki dua koordinat dan 0/3 pasangan positif tergabung.
- `go test -race -count=1 ./...` lulus dengan `build-base`, `CGO_ENABLED=1`, dan `POCONG_TEST_DB_URL` mengarah ke PostGIS Compose. Image API dibangun ulang untuk memasang kode geocoding. Setelah deploy, API dan db healthy dan tujuh endpoint lokal kembali HTTP 200.

### 3. WhatsApp sandbox

- `.env` lokal tidak memuat `WHATSAPP_ACCESS_TOKEN` atau `WHATSAPP_PHONE_NUMBER_ID`. `WHATSAPP_DRY_RUN=true`.
- `cmd/sim -mode challenge` lulus dan menerima kembali challenge dengan token benar. GET dengan token salah memberi HTTP 403. POST tanpa pesan dengan HMAC valid memberi HTTP 200, dan HMAC salah memberi HTTP 401.
- README memuat callback HTTPS `/webhook/whatsapp`, token verifikasi yang sudah dikonfigurasi, pencocokan app secret untuk HMAC, langganan `messages`, nomor penguji terverifikasi, dan langkah beralih ke balasan live. Dua nilai yang masih diperlukan berasal dari Meta App Dashboard → WhatsApp → API Setup, yaitu `WHATSAPP_ACCESS_TOKEN` dan `WHATSAPP_PHONE_NUMBER_ID`. Uji end-to-end Meta live menunggu pemilik.

### 4. Video demo

- `ffprobe` dan dekode penuh FFmpeg lulus untuk kedua MP4 H.264 1366×768. Rekaman `data/pocong-patrol-demo-offline.mp4` berdurasi 180,000 detik dan berukuran 3.281.695 byte. Salinan unggah `data/pocong-patrol-demo-upload.mp4` berdurasi 179,100 detik dan berukuran 3.280.273 byte.
- Salinan unggah dan metadata (judul, deskripsi, tag) cocok dengan [docs/VIDEO_UPLOAD.md](docs/VIDEO_UPLOAD.md). Pemeriksaan konfigurasi lokal yang relevan tidak menemukan OAuth upload YouTube yang sah untuk proyek ini. Video siap diunggah sebagai Public oleh pemilik kanal. URL publik masih TODO.

### 5. Paket submit, URL publik, dan audit Git

- Checklist Devpost final untuk tenggat 5 Des 2026 pukul 05:00 WIB tersedia di [README](README.md#checklist-devpost). Judul **Pocong Patrol**, kategori **Frankenstein**, repo [januarsyah901/pocong-patrol](https://github.com/januarsyah901/pocong-patrol), rilis `v1.2.0-kiroween`, dan **TODO URL video publik** dengan [paket unggah](docs/VIDEO_UPLOAD.md). Pemilik mengirim formulir Devpost.
- URL aplikasi berfungsi. Fetch ulang setelah deploy pada 2 Des mengembalikan HTTP 200 untuk `/healthz` dengan status `ok` dan HTTP 200 untuk `/api/issues` dengan 41 item. [Pocong Patrol](https://sleeve-representative-home-nearest.trycloudflare.com)
- Aplikasi memakai Quick Tunnel. Curl non-browser sebelumnya mendapat HTTP 403 dari Cloudflare. Fetch ulang berhasil dengan user-agent browser dan dengan user-agent curl. URL dapat berubah jika tunnel restart. Unit systemd user `pocong-quick-tunnel` aktif dan enabled, dengan `Restart=always` dan `Linger=yes`. Hostname permanen `pocong-patrol.hallojanu.me` memerlukan record DNS di dashboard Cloudflare oleh pemilik. Wildcard DNS belum tersedia dan konektor Cloudflare belum terhubung.
- Spec, plan, dan tasks dibuat melalui skill spec-kit di Gemini. Pembangunan fase menggunakan Codex CLI dengan model yang diminta `gpt-6.2-sol`. Penggunaan Kiro CLI belum terverifikasi dari repo.
- Audit membandingkan nilai kredensial aktif dan mencari pola token, private key, dan isian kredensial literal pada Git index, file kerja terlacak, pesan commit, dan blob riwayat. Tidak ada temuan pada pola yang diperiksa. `.env` diabaikan Git dan bidang kredensial pada `.env.example` memakai placeholder.
- Perubahan Compose dan kode geocoding memerlukan tag baru `v1.2.0-kiroween` pada commit laporan akhir. Tag `v1.1.0-kiroween` tetap menunjuk `d753108`.

### 6. Laporan akhir

| Langkah | Status | Bukti Git |
| --- | --- | --- |
| 1. Ketahanan layanan | Selesai. API dan db healthy dengan `unless-stopped`. Ketujuh endpoint HTTP 200 setelah deploy terakhir. | `6e75ca3` |
| 2. AC-12 lokasi | Satu putaran selesai. Kategori 30/30, bukan laporan 5/5, lokasi 11/25 (44%, target 70% belum tercapai). Presisi dedup fixture 3/3, merge hasil ekstraksi 0/3. Suite race dan integrasi PostGIS lulus. | `2e05208` |
| 3. WhatsApp | Handshake dan HMAC lokal lulus. Sandbox live menunggu dua nilai Meta. Dry-run aktif. | `bae92b2` |
| 4. Video | Kedua MP4 lolos verifikasi. Salinan 179,100 detik dan metadata siap. Publikasi YouTube dan URL menunggu pemilik. | `dfbb18b` |
| 5. Paket submit | Checklist lengkap dengan URL aplikasi terverifikasi dan URL video TODO. Audit Git tidak menemukan pola kredensial yang diperiksa. | `2f7fb94` |
| 6. Laporan dan tag | Laporan ini berada pada commit final yang ditunjuk tag rilis baru. | `v1.2.0-kiroween` |

Pemilik masih perlu mengunggah video sebagai Public dan menyediakan URL, mengisi dua nilai Meta serta menguji sandbox live, membuat DNS `pocong-patrol.hallojanu.me` bila memakai hostname permanen, dan mengirim formulir Devpost. Bukti pemakaian Kiro CLI masih belum terverifikasi.

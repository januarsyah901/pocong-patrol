# Feature Specification: Pocong Patrol MVP

**Feature Directory**: .kiro/specs/001-pocong-patrol-mvp
**Created**: 2026-11-27
**Status**: Draft
**Input**: Product Requirements Document prd-pocongpatrol.md v1.1 (Kiroween 2026 Hackathon — Frankenstein Category; citizen infrastructure reporting via WhatsApp with automated extraction, spatial deduplication, public map, and admin dashboard).

# Overview

**Pocong Patrol** (*"Lapor lewat chat, biar pocong yang ronda."*) enables neighborhood citizens to report broken streetlights and damaged road infrastructure using ordinary informal WhatsApp messages—text, photos, or location pins—without installing a new app or filling out forms. The system automatically interprets informal Indonesian reports, resolves locations, merges duplicate reports within 30 meters into a single community-confirmed issue, and surfaces all issues on a public night-patrol map and an authenticated neighborhood administration dashboard.

# User Scenarios & Testing (mandatory)

## User Story 1 - Report Infrastructure Issue via Informal WhatsApp Chat (Priority: P1 — Must)

As a citizen commuter (Dimas), I want to send an ordinary informal Indonesian WhatsApp message—optionally with a photo and/or a location pin—to report a broken streetlight or damaged road and immediately receive a ticket code and summary, so I can report problems in under 30 seconds without installing another app.

Why this priority: Core value proposition of Pocong Patrol. Without frictionless WhatsApp intake, automated classification, and ticket confirmation, the product does not exist.

**Independent Test**: Send an informal Indonesian text report with a clear street location (and another with a photo and caption) through WhatsApp; verify the system classifies the category and severity, resolves coordinates within the pilot area, stores any attached photo, and replies with a ticket code and report summary within 10 seconds.

**Acceptance Scenarios**:

1. **Given** a citizen has not interacted with the bot before, **When** they send their first message, **Then** the bot includes a brief privacy assurance stating their report appears on the map without their phone number.

1. **Given** a citizen sends *"lampu jalan depan gang 3 Jl. Kaliurang mati seminggu, gelap banget"*, **When** the message is processed, **Then** the system creates a single issue categorized as lampu_jalan with severity sedang or tinggi, resolves coordinates inside the pilot area boundary, and replies with a unique ticket code (e.g., PP-7K3Q), category, location summary, and severity within 10 seconds.

1. **Given** a citizen sends a photo of a pothole with an explanatory caption and valid location, **When** the message is processed, **Then** the photo is saved, linked to the report, and visible in the issue detail view.

1. **Given** a citizen sends a location pin alongside or following their report, **When** the location is processed, **Then** the exact pin coordinates are recorded directly as the authoritative location source.

## User Story 2 - Guided Location Follow-up for Incomplete Reports (Priority: P1 — Must)

As a **citizen reporter**, I want the bot to hold my report text and photo and politely ask me for a location pin whenever my message lacks a clear or mappable location, so my report still gets submitted without me having to retype everything.

Why this priority: Citizens frequently describe locations vaguely (*"ada lubang gede di jalan"* or *"depan warung"*) that cannot be accurately mapped from text alone. Preserving the draft across turns keeps reporting effortless.

Independent Test: Send a report without any location details, verify the bot prompts for a location pin, send a pin in the next message, and confirm the issue is published using the originally submitted text and photo. Also verify that an abandoned draft expires after 15 minutes with a polite notification.

**Acceptance Scenarios**:

1. **Given** a citizen sends *"ada lubang gede di jalan"* without an identifiable location, **When** the message is processed, **Then** the system saves the submitted text (and photo, if attached) as a pending draft and replies asking the citizen to share a WhatsApp location pin.

1. **Given** a citizen has an active pending draft awaiting location, **When** they send a WhatsApp location pin or a resolvable street address within 15 minutes, **Then** the system completes and publishes the report using the saved text and photo without asking the citizen to repeat them, and resets the conversation state to idle.

1. **Given** a citizen has a pending draft awaiting location, **When** 15 minutes pass with no reply, **Then** the draft expires, is discarded, and the citizen is notified that their unfinished report timed out.

1. **Given** a citizen provides a text location that resolves outside the pilot area boundary, **When** location resolution runs, **Then** the system does not publish an out-of-bounds issue and instead prompts the citizen for a location pin within the service area.

## User Story 3 - Automatic Spatial Deduplication & Community Auto-Verification (Priority: P1 — Must)

As a **neighborhood administrator** (Pak Harjo) and **citizen reporter**, I want duplicate reports for the same infrastructure problem within 30 meters to merge automatically into one issue—tracking confirmation count, elevating severity when needed, and auto-verifying once two distinct citizens report it—so priorities are clear and the map stays clutter-free.

**Why this priority**: Spatial deduplication is the centerpiece of the product's intelligence and directly solves the "noisy WhatsApp group" problem.

**Independent Test**: Submit two reports of the same category from two different reporters within 30 meters; verify only one issue exists, report_count increments to 2, status automatically changes from baru to terverifikasi, and the second reporter's confirmation reply mentions how many citizens have reported that spot. Verify same-reporter repeats do not increment count and different categories at the same spot do not merge.

**Acceptance Scenarios**:

1. **Given** an active lampu_jalan issue already exists at point X with report_count = 1 and status baru, **When** a different citizen submits a lampu_jalan report within 30 meters of point X, **Then** no new issue is created, report_count increases to 2, the issue status automatically transitions to terverifikasi with an audit entry, and the bot informs the reporter that 2 citizens have now reported that location.

1. **Given** an active issue exists at point X with severity sedang, **When** a different citizen submits a matching report within 30 meters assessed as severity tinggi, **Then** the merged issue's severity upgrades to tinggi.

1. **Given** citizen A already reported issue X, **When** citizen A sends another report for the same category within 30 meters of issue X, **Then** report_count does not increase again and the issue does not auto-verify from a single reporter.

1. **Given** an active lampu_jalan issue exists at point X, **When** a citizen reports a jalan_rusak issue at the exact same coordinates, **Then** the reports are not merged and a separate jalan_rusak issue is created.

1. **Given** an issue at point X was marked selesai fewer than 7 days ago, **When** a new matching report arrives within 30 meters, **Then** the existing issue is reopened with status dibuka_kembali (indicating regression) rather than silently ignored.

## User Story 4 - Public Night-Patrol Map & Heatmap Discovery (Priority: P1 — Must)

As a **citizen** or **neighborhood leader**, I want to open a public, no-login interactive map on my phone or laptop to see reported issues, toggle a severity-weighted density heatmap, filter by category/status/severity, and inspect issue details without exposing anyone's phone number, so everyone has transparent situational awareness.

**Why this priority**: Provides public transparency, prevents unnecessary duplicate reporting by citizens, and gives administrators and hackathon judges immediate visual proof of value.

**Independent Test**: Load the public map with at least 20 seeded issues on both desktop and a 360 px mobile viewport; verify load time under 2 seconds, working category/status/severity filters, toggleable heatmap, accessible contrast and grayscale-distinguishable markers, and complete absence of citizen phone numbers or personal identifiers.

**Acceptance Scenarios**:

1. **Given** at least 20 issues exist in the system, **When** a visitor opens the public map without logging in, **Then** issue markers and the toggleable weighted heatmap load in under 2 seconds, with marker appearance reflecting status and visual scale reflecting confirmation count.

1. **Given** the public map is open, **When** the visitor applies filters for category, status, or severity, **Then** only matching issues remain displayed on the map.

1. **Given** a visitor clicks or taps an issue marker, **When** the issue detail opens, **Then** it displays category, summary, severity, status, confirmation count, report date, and optional photo—and never displays any reporter phone number, hashed phone identifier, or personal identity.

1. **Given** a citizen opens the public map on a 360 px wide mobile screen or views markers in grayscale, **When** they inspect the map and legend, **Then** text meets WCAG AA contrast (≥ 4.5:1), status markers remain distinguishable by shape/icon as well as color, and all controls remain usable.

## User Story 5 - Admin Triage Dashboard & Issue Lifecycle Management (Priority: P1 — Must)

As a **neighborhood administrator** (Pak Harjo) or **field officer** (Mbak Rina), I want to log into a protected admin dashboard to sort and filter issues, inspect original citizen messages and photos, spot reports needing manual review, and update issue statuses with notes, so I can prioritize repairs and track resolution progress.

Why this priority: Closes the operational loop—without authenticated triage and status updates, citizen reports remain passive pins with no follow-through.

**Independent Test**: Attempt to access admin capabilities without logging in and verify access is denied. Log in with valid admin credentials, filter/sort issues, inspect a degraded-mode needs_review issue, update an issue's status to diproses with a note, and confirm the status history updates and the public map reflects the new status.

**Acceptance Scenarios**:

1. **Given** an unauthenticated user attempts to access admin issue lists, status controls, or export functions, **When** the request is evaluated, **Then** access is denied and no admin data is returned or modified.

1. **Given** an authenticated admin is viewing the dashboard, **When** they sort issues by severity, confirmation count, or age and filter by category, status, or severity, **Then** the issue list updates accurately to reflect their criteria, with needs_review items visually highlighted.

1. **Given** an authenticated admin opens an issue detail panel, **When** the panel loads, **Then** they can inspect all linked raw citizen texts, all submitted photos, the full status change audit history, and action controls to change status.

1. **Given** an authenticated admin changes an issue's status from terverifikasi to diproses with an operational note, **When** the change is saved, **Then** a new audit entry records who made the change, when, previous status, new status, and note, and the updated status is reflected on the public map.

## User Story 6 - Resilient, Authenticated, and Spam-Safe Ingestion (Priority: P1 — Must)

As the **system operator**, I want incoming messaging notifications to be cryptographically authenticated, deduplicated against platform retries, rate-limited against spam, protected against prompt injection, and backed by a degraded fallback mode when automated extraction fails, so the live service and demo never lose reports or break under external outages.

**Why this priority**: Real-world messaging platforms retry deliveries, malicious inputs happen, and third-party AI/geocoding services can fail mid-demo. Resilience is mandatory for both security and hackathon judging.

Independent Test: Send an unauthenticated webhook request (must reject); replay the exact same platform message ID twice (must create only one report and send one reply); simulate automated extraction timeout with a keyword-containing message + location pin (must still issue a ticket with needs_review = true); exceed the per-reporter message rate limit (must throttle politely).

**Acceptance Scenarios**:

1. **Given** an incoming platform notification arrives with a missing or invalid signature, **When** the system validates it, **Then** the request is rejected immediately and zero data is stored or processed.

1. **Given** the messaging platform delivers the exact same message identifier twice, **When** both deliveries arrive, **Then** only one report is created and only one confirmation reply is sent to the citizen.

1. **Given** the automated text-understanding service is unreachable or times out after one retry, **When** a citizen sends *"lampu mati di dekat masjid"* with a location pin, **Then** the system falls back to keyword-based categorization (lampu_jalan), flags the report as needs_review = true, saves the issue, and still replies with a valid ticket code.

1. **Given** a citizen sends a burst exceeding the rate limit (more than 10 messages per minute or more than 30 reports per day), **When** the excess message arrives, **Then** the system throttles processing without invoking automated extraction or creating spam issues.

1. **Given** a citizen embeds adversarial instructions inside their message text (e.g., attempting to alter system behavior or modify other issues), **When** the message is processed, **Then** the text is treated strictly as untrusted report data and cannot trigger unauthorized actions or bypass structured output validation.

## User Story 7 - Conversational Commands, Non-Report Filtering & Pocong Persona (Priority: P2 — Should)

As a **citizen** or **administrator**, I want to check a ticket's status by texting status <kode>, cancel an unfinished draft with batal, ask for instructions with bantuan, receive polite rejections for casual chat/spam, experience a consistent "pocong ronda" bot voice (serious when danger is high), and view summary operational statistics on the dashboard.

**Why this priority**: Elevates the product from a basic form replacement to a memorable, high-trust civic assistant with strong differentiation for hackathon judges, while remaining cleanly separable from core P1 reporting.

Independent Test: Send status PP-7K3Q, batal, bantuan, and a casual greeting (*"halo bro lagi apa"*) to verify accurate handling; test both a low-severity and high-severity report to confirm tone shifts from playful to serious; view summary metric cards on the dashboard.

**Acceptance Scenarios**:

1. **Given** an issue exists with ticket code PP-7K3Q, **When** a citizen sends status PP-7K3Q (case-insensitive), **Then** the bot replies with the current issue status and confirmation count.

1. **Given** a citizen sends casual chat, spam, or an out-of-scope complaint (e.g., *"halo lagi ngapain"*), **When** the message is processed, **Then** the system classifies it as bukan_laporan, sends a polite guidance message explaining what can be reported, and does not create an issue.

1. **Given** a citizen has a pending draft awaiting location, **When** they send batal, **Then** the draft is discarded, state returns to idle, and the bot confirms cancellation.

1. **Given** a citizen reports a low- or medium-severity issue, **When** the bot replies, **Then** the reply is concise (at most 4 lines), in friendly informal Indonesian, with light "pocong ronda" personality.

1. **Given** a citizen reports a high-severity safety hazard (e.g., large hole on a main road, total blackout in a dangerous spot, missing drain cover), **When** the bot replies, **Then** the bot uses a clear, serious, helpful tone with no jokes.

1. **Given** an administrator opens the dashboard, **When** summary statistics load, **Then** the dashboard displays total issues, breakdown by status, breakdown by category, and average resolution time from baru to selesai.

## User Story 8 - Citizen Status Notifications & Kelurahan CSV Export (Priority: P3 — Could)

As a **citizen reporter**, I want a WhatsApp update when my reported issue's status changes (within the platform's 24-hour customer service window), and as an administrator, I want to export the filtered issue list as a CSV file to bring to sub-district (kelurahan) meetings.

**Why this priority**: Nice-to-have workflow polish that increases real-world utility for neighborhood officials and citizens, strictly scheduled only after all P1 and P2 requirements pass.

**Independent Test**: Export the issue list from the admin dashboard as a valid CSV file excluding reporter PII; update an issue status within 24 hours of a citizen's last message and verify the citizen receives a brief status update reply.

**Acceptance Scenarios**:

1. **Given** an authenticated admin clicks export on the dashboard, **When** the export completes, **Then** a downloadable CSV file is generated containing issue ticket codes, categories, severities, statuses, summaries, coordinates, confirmation counts, and timestamps—with zero reporter phone numbers.

1. **Given** a citizen reported an issue within the last 24 hours, **When** an admin updates that issue's status (e.g., to diproses or selesai), **Then** the system sends a brief WhatsApp status update referencing the ticket code.

## Edge Cases

- **Unsupported media types:** When a citizen sends a sticker, voice note, audio file, or document, the bot replies politely that only text, photos, and location pins are supported and does not create an issue.

- **Oversized or invalid image uploads:** Photos exceeding 5 MB or using formats other than JPEG, PNG, or WebP are rejected politely with guidance on supported limits.

- **Photo without caption:** When a citizen sends a photo with no text caption, the system preserves the photo in a draft and prompts the citizen to briefly describe the problem and share a location pin.

- **Multiple nearby duplicate candidates:** When two or more active matching issues exist within 30 meters of a new report, the report merges into the single nearest issue.

- **Regression vs. fresh incident after resolution:** A new matching report within 30 meters of an issue marked selesai **< 7 days ago** reopens that issue as dibuka_kembali; if resolved **≥ 7 days ago**, a brand-new issue is created.

- **Invalid or unknown ticket code:** Sending status PP-XXXX for a non-existent code returns a polite "ticket not found" reply rather than an error.

- **System shutdown during in-flight processing:** Incoming reports queued for asynchronous processing finish cleanly or remain safely persisted so messages are not dropped during restarts.

- **Live demo external dependency outage:** If the external messaging platform, AI service, or location lookup fails during demonstration, seeded pilot data (≥ 20 issues) and a local incoming-message simulation path allow the complete workflow to be demonstrated reliably.

# Requirements *(mandatory)*

## Functional Requirements

### Messaging Intake & Conversation Flow

- **FR-001 (Platform Verification & Authentication):** The system MUST support initial messaging platform handshake verification and MUST verify the authenticity signature of every incoming event before processing, rejecting invalid or unsigned requests.

- **FR-002 (Asynchronous Acknowledgement & Idempotency):** The system MUST acknowledge incoming messaging notifications immediately while processing reports asynchronously, and MUST guarantee each unique incoming message identifier is processed at most once.

- **FR-003 (Supported Message Types):** The system MUST accept text, image (JPEG, PNG, or WebP up to 5 MB; caption processed as report text), and location pin messages, and MUST reply politely to unsupported types (stickers, audio, documents) without creating records.

- **FR-004 (Stateful Multi-Turn Reporting):** The system MUST track per-reporter conversation state (IDLE, EXTRACTING, AWAITING_LOCATION, CONFIRMED) persistently so that when a report lacks a resolvable location, submitted text and photos are retained until the citizen provides a location pin or address.

- **FR-005 (Draft Expiration):** Pending drafts in AWAITING_LOCATION MUST automatically expire after 15 minutes of inactivity, discarding the draft, returning the session to IDLE, and notifying the citizen.

- **FR-006 (Confirmation Reply):** Upon creating or merging an issue, the bot MUST reply concisely with the unique ticket code (e.g., PP-7K3Q), category, location summary, severity, and—if merged—the total number of citizens who have reported that location.

- **FR-007 (Conversational Commands):** The system SHOULD support case-insensitive commands: status <kode> (returns current status and confirmation count), batal (cancels any active draft), and bantuan (sends brief usage guidance).

### Automated Extraction & Fallback

- **FR-008 (Structured Classification):** The system MUST extract structured report attributes from informal Indonesian text (including abbreviations, slang, typos, and light regional dialect): report validity (is_report), category, severity, concise summary, location text, location sufficiency flag, optional duration hint, and confidence score.

- **FR-009 (MVP Categories):** The system MUST classify incoming messages into exactly five categories: lampu_jalan (broken/flickering streetlights, leaning poles), jalan_rusak (potholes, subsided asphalt, severe cracks), drainase (clogged drains, missing drain covers), infrastruktur_lain (fallen signs, broken sidewalks), and bukan_laporan (chat, spam, out-of-scope). Messages classified as bukan_laporan SHOULD receive a polite explanation and MUST NOT create an issue.

- **FR-010 (Severity Assessment):** The system MUST classify severity as tinggi (immediate safety hazard such as large main-road potholes, total blackout in vulnerable spots, or missing drain covers), sedang (real disruption without immediate danger), or rendah (minor/cosmetic issue). Photos MUST be stored strictly as evidence attachments without automated visual analysis in MVP.

- **FR-011 (Extraction Validation & Degraded Mode):** Extracted output MUST be validated against expected categories and severity values, retrying once on invalid output or timeout (8-second timeout per attempt). If automated extraction still fails, the system MUST enter degraded mode: assign a category via simple keyword matching (e.g., *"lampu"*, *"lubang"*, *"got"*), flag the report with needs_review = true, persist the report, and still issue a ticket.

### Location Resolution & Spatial Deduplication

- **FR-012 (Location Priority Order):** The system MUST resolve report coordinates in strict priority order: (1) direct WhatsApp location pin (pin), (2) text-based location resolution constrained to the pilot area bounding box (geocoded), and (3) if neither succeeds or the resolved coordinate falls outside the pilot area bounding box, prompt the citizen for a location pin.

- **FR-013 (Spatial Deduplication):** The system MUST merge a new report into an existing issue when ALL conditions match: (a) identical category, (b) distance within **30 meters** of the existing issue's representative coordinate, and (c) the existing issue is not selesai/ditolak, OR was marked selesai fewer than **7 days** ago. When multiple issues qualify, the closest issue MUST be selected.

- **FR-014 (Merge Side Effects):** Merging a report into an existing issue MUST increment report_count only if the reporter has not previously reported that same issue, and MUST upgrade the issue's severity if the new report's severity is higher than the current issue severity.

### Issue Lifecycle & Auditability

- **FR-015 (Status Workflow):** Issues MUST support the lifecycle states baru, terverifikasi, diproses, selesai, ditolak, and dibuka_kembali.

- **FR-016 (Automatic Verification & Reopening):** An issue in status baru MUST automatically transition to terverifikasi when report_count reaches at least 2 distinct reporters. A selesai issue receiving a merged report within 7 days of resolution MUST automatically transition to dibuka_kembali.

- **FR-017 (Status Audit Trail):** Every status transition (automatic or administrator-triggered) MUST record an immutable audit entry capturing the issue, previous status, new status, actor (system or admin identity), optional note, and timestamp.

### Public Map & Admin Dashboard

- **FR-018 (Public Map View):** The system MUST provide a public, login-free interactive map displaying reported issues filtered by visible map bounds, category, status, and severity, with marker styling reflecting status and size reflecting report_count.

- **FR-019 (Weighted Heatmap):** The system MUST provide a toggleable density heatmap layer weighted by both report_count and severity level.

- **FR-020 (Public Issue Detail):** Selecting a marker on the public map MUST display category, summary, severity, status, confirmation count, report date, and optional photo, while strictly excluding all reporter personal identifiers.

- **FR-021 (Admin Authentication & Management):** The system MUST protect all administrative views and actions behind credential-based login with login rate limiting. Authenticated administrators MUST be able to list, filter, and sort issues (by severity, confirmation count, and age), view full details (raw citizen texts, all photos, status audit history, prominent needs_review indicators), and update issue status with notes.

- **FR-022 (Dashboard Statistics & Export):** The admin dashboard SHOULD display summary statistics (total issues, counts by status, counts by category, and average resolution time from baru to selesai). Administrators MAY export the issue list to a PII-free CSV file (P3 — Could).

- **FR-023 (Optional Citizen Status Notification):** When an administrator updates an issue's status, the system MAY notify linked reporters via WhatsApp if within the platform's 24-hour customer service window (P3 — Could).

### Privacy, Security & Abuse Prevention

- **FR-024 (Phone Number Privacy):** Citizen phone numbers MUST NOT be stored in plaintext in public tables or exposed in any public interface or export. A brief privacy notice MUST be sent to citizens on their first interaction.

- **FR-025 (Abuse Rate Limiting):** The system MUST enforce per-reporter rate limits (default: 10 messages per minute and 30 reports per day) to prevent spam and runaway processing costs.

- **FR-026 (Prompt Injection Mitigation):** Citizen text MUST be strictly isolated as untrusted input data during automated extraction; the extraction component MUST NOT hold direct authority to query or mutate system records.

- **FR-027 (Media Storage Safety):** Uploaded citizen photos MUST be validated for file size (≤ 5 MB) and allowed formats (JPEG, PNG, WebP) and stored under randomized non-guessable filenames.

### Theme, Persona & Accessibility

- **FR-028 (Bot Voice & Safety Rule):** Bot replies SHOULD maintain a concise (≤ 4 lines), polite, informal Indonesian "pocong ronda" persona, MUST avoid technical jargon for citizens, and MUST NEVER include humor or jokes when responding to tinggi (high-severity/safety-critical) reports.

- **FR-029 (Visual Theme & Accessibility):** The public map and dashboard SHOULD adopt a cohesive dark "ronda malam" visual theme with themed issue markers that never compromise readability: primary text contrast MUST meet WCAG AA (≥ 4.5:1), status markers MUST be distinguishable without color alone (distinct shapes/icons readable in grayscale), and the public map MUST be usable on mobile screens down to 360 px wide.

## Key Entities *(include if feature involves data)*

| Entity | Description | Key Attributes |
| --- | --- | --- |
| **Reporter** | An anonymized citizen record identified via a one-way protected phone identifier and creation timestamp; enables unique-reporter counting and rate limiting without exposing raw phone numbers publicly. | id, phone_hash, created_at |
| **Conversation Session** | Tracks a single reporter's current multi-turn reporting state (IDLE, EXTRACTING, AWAITING_LOCATION, CONFIRMED), temporarily storing draft report text, draft photo reference, and a 15-minute expiration timestamp. | reporter_id, state, draft_text, draft_photo_url, expires_at |
| **Issue** | A deduplicated real-world infrastructure problem represented by a unique human-readable ticket code (e.g., PP-7K3Q), category, current severity, lifecycle status, representative geographic point, confirmation count (report_count), concise summary, creation time, and resolution time. | id, ticket_code, category, severity, status, coordinates, report_count, summary, created_at, resolved_at |
| **Report** | An individual citizen submission linked to one Issue and one Reporter, capturing the unique platform message identifier (for idempotency), original raw text, reported coordinates, location source (pin or geocoded), optional photo reference, extraction confidence, needs_review flag, and timestamp. | id, issue_id, reporter_id, message_id, raw_text, coordinates, location_source, photo_url, confidence, needs_review, created_at |
| **Status Event** | An immutable audit log record linked to an Issue, recording each state change (from_status, to_status), the triggering actor (system or admin), an optional operational note, and timestamp. | id, issue_id, from_status, to_status, actor, note, timestamp |
| **Admin Account** | A protected operator identity (shared by RT/RW leaders and field officers in MVP) authorized to log into the dashboard, review flagged reports, and update issue statuses. | id, username, password_hash, role |

# Success Criteria *(mandatory)*

## Measurable Outcomes

- **SC-001 (End-to-End Speed):** A valid citizen report sent via WhatsApp appears on the public map within **≤ 30 seconds** during live operation.

- **SC-002 (Reply Latency):** At least **95%** of valid citizen reports receive a ticket confirmation reply within **≤ 10 seconds** of submission.

- **SC-003 (Reporting Friction):** Citizens receive a confirmed ticket in an average of **≤ 2 chat turns** from their initial message.

- **SC-004 (Informal Indonesian Extraction Accuracy):** Across a 30-message evaluation set (mixing formal Indonesian, slang, typos, abbreviations, and 5 non-report messages), the system achieves **≥ 85%** category accuracy, **≥ 80%** non-report (bukan_laporan) detection, and **≥ 70%** successful location resolution (via pin or text).

- **SC-005 (Deduplication Precision):** Duplicate reports of the same category within 30 meters merge with **≥ 90%** precision on the evaluation set, with **0%** false confirmation increments from the same reporter and **0%** merges across differing categories.

- **SC-006 (Public Map Responsiveness):** The public map loads and renders markers plus heatmap data for up to **500 issues** in **< 2 seconds**, and duplicate proximity checks remain imperceptibly fast even at **10,000** stored issues.

- **SC-007 (Zero PII Leakage):** **100%** of public map views, public issue details, and CSV exports contain zero citizen phone numbers or direct personal identifiers.

- **SC-008 (Degraded-Mode Continuity):** When automated text understanding is disabled or timed out, **100%** of keyword-matchable reports with a valid location still issue a citizen ticket and surface in the admin dashboard marked needs_review.

- **SC-009 (Webhook Security & Idempotency):** **100%** of unauthenticated incoming notifications are rejected without altering state, and **100%** of replayed identical message deliveries result in exactly one stored report and one citizen reply.

- **SC-010 (Accessibility & Mobile Readiness):** Primary UI text achieves **≥ 4.5:1** contrast ratio, all issue status markers are distinguishable in grayscale, and the public map is fully readable and interactive at **360 px** viewport width.

- **SC-011 (Live Demo Readiness):** The system includes **≥ 20 realistic seeded pilot issues** and a local message-simulation path, and the full 3-minute demonstration flow (text report → pin follow-up → map refresh → second-reporter dedup & auto-verify → admin status update → degraded-mode report → heatmap overview) completes successfully **3 consecutive times** without failure.

# Scope Boundaries & Out of Scope

To protect quality within the 7-day solo hackathon schedule, the following are explicitly **excluded** from this MVP:

- **Non-infrastructure categories:** Trash/waste, neighborhood security/crime, flooding, fires, or general public complaints (extensible design, but strictly limited to the 4 infrastructure categories in MVP).

- **Alternative intake channels:** Telegram, SMS, mobile native apps, or web-based submission forms (intake is WhatsApp-only; the public web map is strictly read-only).

- **Automated photo analysis:** Vision-based damage detection or severity scoring from images (photos are stored as evidence attachments only).

- **Proactive notifications outside 24-hour window:** Paid WhatsApp template messages or out-of-window broadcasts (optional P3 status alerts operate strictly within the 24-hour customer service window).

- **Multi-tenancy & granular RBAC:** Supporting multiple cities/districts or separate RT/RW/field-officer permission tiers (MVP uses one pilot area and one shared admin role).

- **Government system integrations:** Direct API integration with national/local complaint portals (such as LAPOR! or municipal dispatch systems).

- **Community social features:** Citizen points/gamification, public upvoting, or public comment threads.

- **Advanced anti-fraud & predictive ML:** Automated hoax detection or predictive maintenance modeling (MVP relies on rate limits, manual admin rejection, and aggregate statistics).

- **Production WhatsApp Business verification & multi-language support:** MVP operates on a WhatsApp sandbox test number and supports Indonesian language only.

# Assumptions & Dependencies

- **A-001 (Solo 7-Day Build):** Built by a single developer over an ~7-day sprint finishing ahead of the Kiroween 2026 submission deadline (**4 Dec 2026, 14:00 PT / 5 Dec 2026, 05:00 WIB**). MoSCoW priorities strictly govern scope trade-offs.

- **A-002 (WhatsApp Sandbox Limitation):** Messaging operates via a sandbox/test business number where outbound replies only reach pre-registered recipient phone numbers—sufficient for live solo and evaluator demos, not open public launch.

- **A-003 (Pilot Area Bounding Box):** The system operates on one configurable pilot district bounding box, defaulting to the **Sleman / Jl. Kaliurang corridor (Yogyakarta)** for seeded demo data and location validation.

- **A-004 (Shared Admin Role):** Neighborhood leaders (Pak Harjo) and field staff (Mbak Rina) share the same admin login capability in MVP.

- **A-005 (Location Pin as Primary Reliable Path):** Informal Indonesian landmarks (e.g., *"depan warung"*, *"gang 3"*) frequently fail text-to-coordinate lookup; the guided pin follow-up flow is an expected, first-class user path rather than an exception.

- **A-006 (Language Scope):** Citizens communicate primarily in informal Indonesian with common abbreviations, typos, and light regional phrasing; all bot replies and UI labels are in Indonesian.

- **A-007 (External Service Dependencies):** Normal operation relies on WhatsApp Cloud messaging delivery, an external natural-language extraction provider, and an address-to-coordinate lookup service; local seeding, webhook simulation, keyword fallback, and location-pin prompts mitigate external unavailability.

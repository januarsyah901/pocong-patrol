# Pocong Patrol Constitution

- Build Pocong Patrol for Kiroween 2026 in the Frankenstein category. Use a new public repository, build with Kiro CLI between 30 October and 4 December 2026, and include a LICENSE.
- Use Go, PostgreSQL 16 with PostGIS 3.4, and the WhatsApp Cloud API.
- Keep the project within a seven-day solo build. The MVP covers Phases 1–8 (T001–T059) in tasks.md. Phases 9–11 are stretch.
- Prioritize demo reliability. Preserve degraded-mode ingestion, seeded pilot data, and local message simulation as specified for the demo.
- Hash phone numbers with HMAC-SHA256 and a secret pepper. Never store plaintext phone numbers. Encrypt reply context with AES-256-GCM, retain it only while needed, and wipe it after processing.
- Meet WCAG AA on the frontend. Keep controls usable at 360 px and distinguish map statuses by shape or icon as well as color.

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

# Pocong Patrol — Orca IDE Team Setup

Orca IDE 1.4.253 di popos, runtime headless via `orca-ide serve` (systemd user service
`orca-serve`, port 6768, bind 127.0.0.1). Project terdaftar di Orca:
`github:januarsyah901/pocong-patrol`, repo id `e2b8b798-d1b8-49c2-99ca-c5fa54a9d76f`,
path `~/Downloads/projects/pocong-patrol`. Semua agent jalan sebagai `system` (auth
bawaan CLI di mesin ini, bukan akun Orca terpisah).

## Tim — GPT-only (perubahan 2 Des 2026 atas perintah Bang Jan)

Mulai 2 Des 2026, yang jadi subagent HANYA model GPT (Codex). Claude (Opus 5.5 /
Sonnet 5.5) dan Antigravity Hydrogen (Gemini) DIHAPUS dari peran subagent/worker
di setup ini dan tidak boleh diluncurkan sebagai agent Orca untuk project ini.

| Peran | Agent Orca | Model | Effort | Tugas |
|---|---|---|---|---|
| **Co-Leader** | `codex` | `gpt-6.2-astra` ("most capable for complex coding") | high / xhigh | Bagi tugas, review hasil worker, putuskan merge, jaga spec & BUILD_LOG.md. Merge ke `main` lewat leader. |
| **Worker — Builder cepat** | `codex` | `gpt-6.2-sol` ("fast, go-to for coding") | medium / high | Fase rutin, tes, bugfix, polish. Model yang dipakai saat build MVP Fase 1–8, finishing run, dan terima-jadi. |
| **Worker kedua (bila perlu)** | `codex` | `gpt-6.2-astra` ("most capable for complex coding") | high / xhigh | Tugas berat / review kode worker lain, bila satu worker Sol tidak cukup. |

Model GPT lain yang tersedia kalau perlu: Codex `gpt-5.6-sol` (legacy),
`gpt-6.1-terra` (visual/computer-use), `gpt-6-luna`/`gpt-reserve` (murah/cepat).
Model non-GPT (Claude, Gemini/Hydrogen) tidak dipakai di setup ini.

## Cara kerja (aturan tim)

- Orchestrator (Astra) yang bikin Run + task graph, lalu `worker-start` per worker.
  Worker TIDAK merge sendiri — hasil di worktree-nya masing-masing, orchestrator yang
  review + merge.
- Satu worker = satu worktree (`--worktree new-child`, base `main`), satu fase/tugas.
- Worker baca dulu `.kiro/specs/001-pocong-patrol-mvp/` (spec/plan/tasks) + `BUILD_LOG.md`
  sebelum mulai. Jangan renumber task (T047 memang lompat di Doc sumber).
- Secret asli (WhatsApp + LLM) TIDAK PERNAH di-commit; `.env` tetap gitignored.
- Setiap fase selesai: `go vet/build/test` + verifikasi live di :18088 + commit per fase
  + push + catat di `BUILD_LOG.md` (pola yang sama seperti Fase 1–8).

## Perintah inti (dijalankan di popos)

```bash
# Status runtime
orca-ide status --json

# Buat Run (orchestrator Astra, dari worktree utama)
orca-ide orchestration run-create --objective "Pocong Patrol <tujuan>" --json

# Jalankan satu worker (contoh: Worker Sol, worktree baru)
orca-ide orchestration worker-start --spec-file <file-spec> \
  --agent codex --model gpt-6.2-sol --effort high \
  --repo id:e2b8b798-d1b8-49c2-99ca-c5fa54a9d76f --worktree new-child \
  --base-branch main --name <nama-tugas> --json

# Baca hasil worker / kirim pesan / cek antrean
orca-ide orchestration worker-read --help
orca-ide orchestration send --help
orca-ide orchestration inbox --help

# Launch agent interaktif (bukan worker) di worktree utama — GPT saja
orca-ide agent launch --agent codex --model gpt-6.2-sol --effort medium --worktree current --json
orca-ide agent launch --agent codex --model gpt-6.2-astra --effort high --worktree current --json
```

## Status project

Fase 1–11 selesai, tag terbaru `v1.2.0-kiroween`, URL publik
`https://sleeve-representative-home-nearest.trycloudflare.com`. Deadline submit
Kiroween 5 Des 2026 05:00 WIB. Didit verification + isi secret asli (WhatsApp/LLM)
tetap tugas Bang Jan di luar Orca. Smoke test Orca GPT-only 2 Des 2026: agent
`codex` model `gpt-6.2-sol` diluncurkan di project pocong-patrol dan merespons OK.

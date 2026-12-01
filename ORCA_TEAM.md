# Pocong Patrol — Orca IDE Team Setup

Orca IDE 1.4.253 di popos, runtime headless via `orca-ide serve` (systemd user service
`orca-serve`, port 6768, bind 127.0.0.1). Project terdaftar di Orca:
`github:januarsyah901/pocong-patrol`, repo id `e2b8b798-d1b8-49c2-99ca-c5fa54a9d76f`,
path `~/Downloads/projects/pocong-patrol`. Semua agent jalan sebagai `system` (auth
bawaan CLI di mesin ini, bukan akun Orca terpisah).

## Tim

| Peran | Agent Orca | Model | Effort | Tugas |
|---|---|---|---|---|
| **Co-Leader 1** | `claude` | `claude-opus-5-5` (Opus 5.5, tertinggi di Claude) | high / xhigh | Bagi tugas, review hasil worker, putuskan merge, jaga spec & BUILD_LOG.md. Merge ke `main` lewat leader. |
| **Co-Leader 2** | `codex` | `gpt-6.2-astra` ("most capable for complex coding") | high / xhigh | Bagi tugas, review hasil worker, putuskan merge, jaga spec & BUILD_LOG.md. Merge ke `main` lewat leader. |
| **Worker — Opus hemat** | `claude` | `claude-opus-5-5` (Opus 5.5) | low | Tugas rutin yang tetap butuh kualitas Opus, reasoning ringan. |
| **Worker — Sonnet kuat** | `claude` | `claude-sonnet-5-5` (Sonnet 5.5) | high | Builder utama Claude, effort tinggi buat tugas menengah-berat. |
| **Worker B — Builder cepat** | `codex` | `gpt-6.2-sol` ("fast, go-to for coding") | medium / high | Fase rutin, tes, bugfix, polish. Model yang dipakai saat build MVP Fase 1–8. |
| **Worker C — Paralel / verifikasi** | `antigravity` | `gemini-4-hydrogen-medium` (Hydrogen, default agy) | medium – xhigh | Pendapat kedua, docs, eval LLM, riset, verifikasi independen. Effort minimal medium, maksimal xhigh. |
| Cadangan (belum terpasang) | `opencode` | — | — | opencode BELUM terinstall di popos (`which opencode` kosong). Pasang via npm + auth kalau mau dipakai. |

Model lain yang tersedia kalau perlu: Codex `gpt-5.6-sol` (legacy), `gpt-6.1-terra`
(visual/computer-use), `gpt-6-luna`/`gpt-reserve` (murah/cepat); Claude `claude-haiku-5-5` (murah/cepat).

## Cara kerja (aturan tim)

- Orchestrator (Opus) yang bikin Run + task graph, lalu `worker-start` per worker.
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

# Buat Run (orchestrator, dari worktree utama)
orca-ide orchestration run-create --objective "Pocong Patrol Fase 9-11" --json

# Jalankan satu worker (contoh: Worker B, fase rutin, worktree baru)
orca-ide orchestration worker-start --spec-file <file-spec> \
  --agent codex --model gpt-6.2-sol --effort high \
  --repo id:e2b8b798-d1b8-49c2-99ca-c5fa54a9d76f --worktree new-child \
  --base-branch main --name fase-9-persona --json

# Baca hasil worker / kirim pesan / cek antrean
orca-ide orchestration worker-read --help
orca-ide orchestration send --help
orca-ide orchestration inbox --help

# Launch agent interaktif (bukan worker) di worktree utama
orca-ide agent launch --agent codex --model gpt-6.2-astra --effort high --worktree current --json
```

## Run berikutnya

Fase 9–11 (stretch, belum dimulai): Fase 9 persona/commands/theme, Fase 10 CSV export +
notify, Fase 11 seed/sim/README/demo + submission Kiroween (credit redeem s.d. 4 Des,
submit 5 Des 05:00 WIB). Didit verification + isi secret asli (WhatsApp/LLM) tetap
tugas Bang Jan di luar Orca.

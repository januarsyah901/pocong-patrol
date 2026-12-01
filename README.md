# Pocong Patrol

**Lapor lewat chat, biar pocong yang ronda.**

Pocong Patrol mengubah laporan infrastruktur warga lewat WhatsApp menjadi tiket yang bisa dipantau di peta publik. Pilot mencakup koridor Jl. Kaliurang, Sleman. Proyek solo Kiroween 2026, kategori Frankenstein.

```text
[WhatsApp Cloud API / cmd/sim]
          | webhook bertanda tangan HMAC-SHA256
          v
[Go HTTP API] ---> [Antrean Postgres: replay-safe, dibatasi per warga]
                            |
                            v
                    [Worker percakapan] ---> [LLM / keyword fallback]
                       |       |      \---> [Nominatim / pin warga]
                       |       \----------> [Penyimpanan foto lokal]
                       v
                 [PostGIS: dedup 30 m, auto-verifikasi]
                       |                      |
                       v                      v
             [Peta + heatmap Leaflet]   [Admin: triase, audit, CSV]
                       |
                 [Bot: tiket/status lewat WhatsApp / dry-run]
```

## Quickstart

Butuh Docker dan Docker Compose. Salin `.env.example` ke `.env` untuk instalasi baru dan isi pengaturan lokal berikut. Biarkan token WhatsApp Cloud dan konfigurasi LLM kosong untuk demo lokal. Simpan `.env` di luar Git.

| Variabel | Kegunaan |
| --- | --- |
| `PORT` | Port host. Contoh di bawah memakai `18088`. |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DATABASE_URL` | Kredensial Postgres dan DSN dengan hostname `db` untuk Compose. Samakan password dan nama DB di kedua sisi. |
| `WHATSAPP_APP_SECRET`, `WHATSAPP_VERIFY_TOKEN` | Kunci HMAC POST dan token challenge GET yang terpisah. Gunakan nilai acak untuk demo lokal. |
| `WHATSAPP_DRY_RUN`, `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID` | Set `true` untuk dry-run dan kosongkan dua kredensial Graph API. |
| `LLM_DISABLED`, `LLM_PROVIDER`, `LLM_API_KEY`, `LLM_MODEL`, `LLM_BASE_URL` | Set `LLM_DISABLED=true` untuk keyword fallback. Extractor HTTP membaca `LLM_API_KEY`, `LLM_MODEL`, dan `LLM_BASE_URL`. `LLM_PROVIDER` mencatat provider yang dipilih. |
| `PILOT_BBOX`, `NOMINATIM_USER_AGENT` | Batas pilot minLng,minLat,maxLng,maxLat dan identitas klien geocoder. |
| `PHONE_PEPPER`, `REPLY_ENC_KEY`, `ADMIN_JWT_SECRET` | Kunci yang berbeda untuk hash warga, enkripsi alamat balasan, dan JWT. `REPLY_ENC_KEY` wajib 32 byte dalam hex. |
| `SEED_ADMIN_USER`, `SEED_ADMIN_PASS` | Login admin demo. Seeder menyimpan bcrypt dan memperbarui password akun yang sama saat dijalankan ulang. |

Gunakan `openssl rand -hex 32` untuk membuat masing-masing nilai acak dan simpan hasilnya di `.env`.

```sh
docker compose up -d --build
curl -fsS http://localhost:18088/healthz
curl -fsS http://localhost:18088/readyz
```

Buka peta di `http://localhost:18088/` dan admin di `http://localhost:18088/admin`. Leaflet dan peta dasar memerlukan koneksi internet. Demo lokal memakai pin, sehingga penerbitan tiket dapat berjalan tanpa Meta, LLM, atau geocoder eksternal.

## Data demo dan simulator

Seeder menambah 24 issue sintetis dengan 52 laporan dari koridor Jl. Kaliurang. Menjalankannya lagi mempertahankan jumlah dan status issue yang sudah ada. Gunakan `-admin-only` untuk memperbarui akun saja.

```sh
set -a
. ./.env
set +a

docker run --rm --network pocong-patrol_default \
  -e DATABASE_URL -e SEED_ADMIN_USER -e SEED_ADMIN_PASS \
  -v "$PWD:/src" -w /src golang:1.23-alpine go run ./cmd/seed

sim() {
  docker run --rm --network host \
    -e WHATSAPP_APP_SECRET -e WHATSAPP_VERIFY_TOKEN \
    -e SEED_ADMIN_USER -e SEED_ADMIN_PASS \
    -v "$PWD:/src" -w /src golang:1.23-alpine go run ./cmd/sim "$@"
}
sim -mode challenge
sim -mode demo -paced
```

`--network host` pada contoh simulator ditujukan untuk Docker di Linux. Dengan Go 1.23 di host, gunakan `go run ./cmd/sim` dengan variabel yang sama. Gunakan `-url` bila port berbeda. Simulator demo menambah tiket pada setiap putaran dan membutuhkan area demo yang masih kosong. `-mode dedup` menjalankan alur dua warga sampai auto-verifikasi.

```sh
sim -mode text -from warga-demo -text 'ada lubang gede di jalan'
sim -mode pin -from warga-demo -lat -7.745 -lng 110.407
```

Untuk foto, salin JPEG uji ke `/data/uploads/.dry-run/demo-photo` di kontainer API dengan `docker compose cp` setelah membuat direktorinya melalui `docker compose exec api mkdir -p /data/uploads/.dry-run`. Kirim `sim -mode image -from warga-foto -media demo-photo -text 'lubang gede dekat gang'` lalu kirim pin dari `warga-foto`.

## Meta WhatsApp sandbox melalui HTTPS

1. Jalankan salah satu tunnel di mesin yang menjalankan Compose.
   - Cloudflare Quick Tunnel — `cloudflared tunnel --url http://localhost:18088`. [Panduan Cloudflare](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/)
   - ngrok — setelah memasang agent dan mengonfigurasi authtoken, jalankan `ngrok http 18088`. [Panduan ngrok](https://ngrok.com/docs/start)
2. Di aplikasi Meta sandbox, set callback ke `https://<host-tunnel>/webhook/whatsapp`, masukkan `WHATSAPP_VERIFY_TOKEN`, dan subscribe ke `messages`.
3. Isi kredensial sandbox di `.env` lokal. Samakan `WHATSAPP_APP_SECRET` dengan app secret Meta, isi `WHATSAPP_ACCESS_TOKEN` dari Generate access token dan `WHATSAPP_PHONE_NUMBER_ID` dari Phone number ID untuk nomor uji di Meta App Dashboard → WhatsApp → API Setup, set `WHATSAPP_DRY_RUN=false`, lalu jalankan `docker compose up -d` agar API membaca konfigurasi baru. Gunakan nomor penerima yang terdaftar untuk sandbox.

## Demo tiga menit

| Waktu | Adegan |
| --- | --- |
| 0:00 | Buka peta seed. “Laporan jalan rusak dan lampu mati sering tenggelam di grup chat.” |
| 0:30 | Kirim “lampu jalan depan gang 3 mati, gelap banget”. Setelah bot meminta lokasi, kirim pin dan tunjukkan tiket. |
| 1:10 | Refresh peta dan buka detail marker baru. |
| 1:30 | Laporkan titik yang sama dari warga kedua. Tunjukkan satu tiket dengan dua konfirmasi dan status terverifikasi. |
| 2:00 | Di admin, ubah status ke diproses dengan catatan, lalu cek perubahan di peta. |
| 2:30 | Tunjukkan tiket baru dalam keyword fallback dan label perlu ditinjau. Pada simulator, server sudah berjalan dengan `LLM_DISABLED=true`. |
| 2:50 | Nyalakan heatmap dan tutup dengan tagline. |

## Verifikasi

```sh
docker run --rm --network pocong-patrol_default \
  -e POCONG_TEST_DB_URL="$DATABASE_URL" \
  -v "$PWD:/src" -w /src golang:1.23-alpine \
  sh -c 'apk add --no-cache gcc musl-dev && CGO_ENABLED=1 go test -race -count=1 ./...'

docker run --rm --network pocong-patrol_default \
  --env-file .env \
  -v "$PWD:/src" -w /src golang:1.23-alpine go run ./cmd/eval
```

Spesifikasi, rencana, dan tugas ada di [.kiro/specs](.kiro/specs/001-pocong-patrol-mvp/). Hasil dan keterbatasan pengujian tercatat di [BUILD_LOG.md](BUILD_LOG.md).

## Checklist Devpost

- [x] Judul — **Pocong Patrol**
- [x] Kategori — **Frankenstein** (solo)
- [x] Deskripsi — Bot ronda warga yang mengubah laporan WhatsApp menjadi tiket, menggabungkan laporan berdekatan, dan menampilkan progres penanganan di peta publik.
- [x] Repo publik — [januarsyah901/pocong-patrol](https://github.com/januarsyah901/pocong-patrol)
- [x] Rilis — [v1.1.0-kiroween](https://github.com/januarsyah901/pocong-patrol/tree/v1.1.0-kiroween).
- [x] Rekaman lokal 3:00 — `data/pocong-patrol-demo-offline.mp4` di mesin dev. Rekaman memakai browser dan balasan webhook dry-run dengan teks di layar. Salinan unggah 179,1 detik dan metadata tersedia melalui [paket video](docs/VIDEO_UPLOAD.md).
- [ ] Tautan video publik — menyusul. Unggah MP4 fallback atau rekam chat WhatsApp live dari Mac setelah kredensial Meta sandbox tersedia.
- [ ] Bukti penggunaan Kiro CLI sesuai konstitusi proyek — belum terverifikasi dari repo.
- [ ] Submit Devpost oleh pemilik proyek.

Lisensi [MIT](LICENSE).

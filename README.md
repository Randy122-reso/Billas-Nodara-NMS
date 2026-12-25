# Billas Go v1.0 — Tahap 1: Inti Uang, UI SSR, Poster R.NET WIFI, Handler Admin Billing

> **Tagline:** *Satu billing, semua akses.*
>
> Satu binary Go: billing hotspot tempo kalender, billing PPPoE dengan `paid_until`,
> QRIS statis nominal terkunci dengan kode tetap per pelanggan + rekonsiliasi manual
> BRImerchant (Modul 8), captive portal RTRWNET, dan UI SSR lengkap dengan poster
> QRIS brand **R.NET WIFI**. Satu database SQLite (WAL), uang INTEGER rupiah,
> tanggal bisnis Asia/Jakarta.

Repositori ini diimplementasikan dari dokumen rencana
`Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` (rev 1.5). Tahap yang selesai pada
commit ini adalah **tahap 1 urutan bangun Bab 19**: inti uang + UI Template SSR +
Poster R.NET WIFI + handler admin billing (Bab 4.8, Bab 13 subset billing/portal,
Bab 15 subset view billing/portal). Modul 9 BurstCalc dan Modul 11 Nodara-NMS
menyusul pada tahap berikutnya.

## Isi tahap 1

- **Modul 1** hotspot voucher tempo kalender: order sekali bayar QRIS statis,
  voucher idempotent per order, cron revoke, push MikroTik via `retry_queue`
  (eksekutor perangkat menyusul di tahap integrasi `internal/rosapi`).
- **Modul 3/12.3** algoritma `paid_until` monoton: rebase telat lewat tenggang,
  garansi layanan tidak pernah mundur, reaktivasi isolir + enqueue.
- **Modul 5** captive portal RTRWNET: session token HMAC §16.3, password sekali
  tampil dengan `password_shown_at`, alur non-JS tetap jalan.
- **Modul 8 (Bab 4.8)** QRIS nominal terkunci kode tetap per pelanggan:
  - `qris.WithAmount` TLV ketat (CRC-16/CCITT-FALSE, hapus tip 55/56/57, Tag 01=12,
    Tag 54 di antara 53 dan 58) dengan test regresi Lampiran B,
  - assign kode tetap anti-tabrakan lintas base, karantina 90 hari,
  - claim pelanggan → konfirmasi manual admin → tempo maju 1 kali (idempotent),
  - double-pay → invoice prepaid lunas, unmatched → dicatat dan dicocokkan,
  - poster brand R.NET WIFI layout §15.3 (merchant/NMID dari payload, ter-mask).
- **Bab 13** route billing dan portal (~55 method-route tahap 1) dengan kontrak
  status code: 404 data orang lain, 403 flag/role/CSRF/ingress, 429 + `Retry-After`,
  401 token cron salah, 405 method salah, `action` tidak dikenal 400.
- **Bab 15** UI SSR `html/template` + `embed.FS`: sistem desain CSS sendiri
  (aksen `#0b6e4f`), FuncMap `rupiah/tanggal/tanggalWaktu/csrfField/selected/
  checked/poster`, poster QRIS, badge status teks, responsif 360px+.
- **Cron** 8 task uang + `nodara_cleanup`/`router_backup` (stubs) dengan
  `job_state` pengunci dobel pemicu; endpoint `POST /internal/cron/run`
  (`X-Cron-Token`) dan ticker internal opsional.
- **Security Bab 16**: bcrypt cost 12, AES-256-GCM `v1:` AAD `billas-secret-v1`,
  session SQLite hash SHA-256 + ingress, CSRF derived-hash, rate limit tabel
  `rate_limits`, security header persis §16.2 (HSTS hanya ingress publik),
  payload QRIS dan secret tidak pernah ke UI/log/`/ready`.
- **Backup** WAL-safe `VACUUM INTO` ke `/data/backups/billas-<timestamp>.db`.

## Build & jalankan

```bash
# Build binary statis (tanpa CGO, tanpa UPX — dilarang v1.0)
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas

# Test seluruh paket (unit + integrasi, termasuk kasus normatif Lampiran B/D)
go test ./...

# Jalankan
cp .env.example .env   # isi SESSION_SECRET, ENCRYPTION_KEY, QRIS_STATIC_PAYLOAD
./billas migrate
./billas healthcheck
BILLAS_ADMIN_PASSWORD='<min-12-karakter>' ./billas admin-create --username admin --display-name Admin
./billas serve         # listen :8080
```

Subcommand tahap 1: `serve`, `migrate`, `healthcheck`, `admin-create`,
`qris-inspect`, `qris-assign-fixed-codes [--dry-run]`, `backup`, `cron-run`.

## SOP Rekonsiliasi BRImerchant (Modul 8)

1. Buka `/admin/qris-reconciliation`, antrean claim urut waktu claim tertua.
2. Buka riwayat BRImerchant, cari nominal persis payable dan rentang waktu claim.
3. Cocok → konfirmasi dengan referensi bank. Tidak ditemukan → tolak dengan alasan.
   Nominal ada tapi pelanggan ambigu → biarkan pending, catat unmatched.
4. Pembayaran tanpa claim → catat lewat form unmatched lalu cocokkan ke invoice.
5. Jangan pernah konfirmasi dari screenshot pelanggan saja.

## Backup dan restore

- Backup: `./billas backup` atau cron `backup` → `/data/backups/billas-<ts>.db`
  (VACUUM INTO, WAL-safe). Cron menghapus backup > 30 hari.
- Restore: hentikan app, salin file backup menjadi `/data/billas.db`, hapus
  `-wal`/`-shm` lama, `./billas migrate`, nyalakan, cek `/ready`.
- Restore membawa App ID lisensi dan semua data Modul 11 karena 1 database.

## Struktur

```
cmd/billas/            subcommand
internal/config/       env loader + Validate (Bab 10)
internal/store/        SQLite WAL 2 pool (tulis serial, baca bebas) + DDL 39 tabel
internal/session/      session + CSRF hash (Bab 16)
internal/qris/         TLV, WithAmount, CRC16, poster data (Modul 8)
internal/domain/       logika bisnis: invoice markPaid monoton, reconciliation,
                       order, voucher, captive, webhook, retry, cron, analytics
internal/httpapi/      mux Bab 13, middleware (ingress, security header, session,
                       CSRF, rate limit), handler tipis
internal/web/          template SSR + static (CSS/JS/aset R.NET WIFI)
```

Aturan arsitektur (Bab 9): handler tipis, logika di domain, domain tidak
mengimpor httpapi, store tidak tahu HTTP, gateway tidak tahu template.

## Dependensi (Bab 8.4)

`modernc.org/sqlite`, `golang.org/x/crypto` (bcrypt), `github.com/skip2/go-qrcode`.
Tanpa framework web, tanpa UPX. `internal/rosapi` (RouterOS API binary) dan
`internal/monitoring` (REST/SNMP Modul 11) adalah tahap berikutnya sesuai urutan
bangun Bab 19; job `retry_queue` jenis perangkat ditandai gagal jelas sampai
eksekutor itu tersedia.

## Target ukuran (Bab 0.3)

Binary amd64 hasil build `-trimpath -ldflags="-s -w"` terukur ±14 MB (belum
termasuk Modul 9/11). Ukur ulang image amd64/arm64 per rilis dan catat di sini.

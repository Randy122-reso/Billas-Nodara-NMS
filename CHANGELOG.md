# Changelog — Billas Go (repo Billas-Nodara-NMS)

Semua perubahan penting dicatat di sini. Format mengikuti Keep a Changelog;
versi produk mengikuti rencana v1.0 (Bab 2).

## [0.1.0] — 2026-12-25 — Tahap 1: Inti Uang + UI Template SSR + Poster R.NET WIFI + Handler Admin Billing

Implementasi pertama dari `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` rev 1.5,
mengikuti urutan bangun Bab 19 (inti uang lebih dulu).

### Added

- Struktur repo Bab 9: `cmd/billas`, `internal/{config,store,session,qris,domain,httpapi,web,support}`.
- DDL 39 tabel Bab 11.2 lengkap di `internal/store/schema.sql`, `billas migrate`
  idempotent + seed settings/job_state/burst preset builtin + `app_license` App ID
  acak, `PRAGMA user_version = 1`.
- `internal/qris`: parser TLV ketat, `WithAmount` normatif §12.6 (CRC-16/CCITT-FALSE,
  hapus 63/55/56/57, Tag 01=12, Tag 54 di antara 53 dan 58), `qris-inspect`
  NMID ter-mask, `PosterData` §12.7. Test regresi Lampiran B (CRC tanpa `6304`
  invalid, tip dihapus, kasus error amount 0/negatif/CRC rusak/Tag 53/NMID kosong/
  TLV terpotong/panjang non-numerik).
- Modul 8 (Bab 4.8): assign kode tetap anti-tabrakan lintas base + karantina 90
  hari + regenerate 1 transaksi; `billas qris-assign-fixed-codes [--dry-run]`;
  claim → konfirmasi manual (verified wajib persis payable) → markPaid idempotent;
  double-pay → invoice prepaid lunas tempo maju 1 periode; unmatched record/match;
  release karantina pada cron `logs`. Test kasus normatif Lampiran D1-D8.
- `internal/domain/invoice.go`: `markPaid` monoton §12.3 (rebase telat lewat
  tenggang, garansi tidak mundur, reaktivasi + enqueue), numbering
  `INV-<YYYYMMDD>-<4digit>` retry tabrakan, expire.
- Modul 1: order hotspot sekali bayar, kode acak 101-999 anti-tabrakan, expire 15
  menit, voucher idempotent password sekali tampil, `merchant_ref`
  `BLS-<YYYYMMDD>-<8hex>`, webhook pipeline multi-provider (Tripay HMAC, Midtrans
  SHA512, Xendit token, Duitku HMAC v2) dengan idempotency `webhook_events`,
  amount mismatch tidak auto-lunas (12.5), `retry_queue` claim atomik + backoff
  eksponensial + `dead`.
- Modul 5 captive portal: session token HMAC §16.3, alur non-JS `POST /wifi/order`
  + polling JSON, password sekali tampil (`password_shown_at`).
- Cron 10 task dengan `job_state` (invoices, isolir, vouchers, order_expire,
  invoice_expire, backup, logs, captive_sessions, stub nodara_cleanup dan
  router_backup), `POST /internal/cron/run` dengan `X-Cron-Token`, ticker internal
  opsional, worker retry loop.
- Admin billing Bab 13 (subset): dashboard §12.8, CRUD customers (action
  create/update/stop/set_portal_password), assign kode tetap per pelanggan,
  CRUD packages (harga berubah memperbarui payable kode tetap dalam 1 transaksi,
  tabrakan ditolak — D3), CRUD routers (password tidak tampil kembali), invoices
  (create/cancel/mark_paid), vouchers + revoke, analytics + export CSV §12.8 (BOM
  UTF-8, netralisasi formula injection), rekonsiliasi umum (list + match +
  batch preview/apply), rekonsiliasi QRIS Modul 8 (queue/confirm/reject/unmatched),
  settings, test-gateway status konfigurasi, users (admin/operator/viewer).
- Portal pelanggan: login `customer_code`/`pppoe_username` + password portal,
  check (tagihan/paid_until/garansi/saldo), invoice detail, pay (QRIS statis QR
  tetap), payment-status + poster, account + riwayat alokasi saldo, qris-unique
  QR tetap, claim-paid rate limit 5 per jam.
- UI SSR Bab 15 (subset billing/portal): layout + partials (header, footer,
  admin_menu, flash, qris_poster §15.3), 19 halaman, CSS sistem desain sendiri
  (latar #f6f7f9, aksen #0b6e4f, radius 12px, tombol ≥44px, responsif 360px+),
  FuncMap `rupiah/tanggal/tanggalWaktu/csrfField/selected/checked/poster`,
  JS polling 3 detik + countdown + copy fallback, aset `rnet.svg` dan `logo.svg`
  buatan (tanpa meniru logo bank).
- Security Bab 16: bcrypt cost 12, AES-256-GCM format `v1:` AAD `billas-secret-v1`,
  session SQLite (hash token + ingress, publik 24 jam, ZeroTier 8 jam,
  cookie `billas_session`/`billas_session_zt`), CSRF derived-hash + hash di
  database, rate limit `rate_limits` (login 5/15m, pay create 10/m, claim 5/j,
  captive per IP/MAC) dengan 429 + `Retry-After`, security header persis §16.2
  (HSTS hanya ingress publik/Tailscale), klasifikasi ingress §12.10 + guard
  ZeroTier admin-only, panic recover per handler, batas body webhook 256 KiB → 413,
  payload QRIS/secret tidak pernah ke UI/log/`/ready` (NMID ter-mask).
- Backup WAL-safe `VACUUM INTO` ke `/data/backups/`, cleanup cron.
- Test: `internal/qris` (Lampiran B), `internal/support` (rupiah/tanggal/periode/
  enkripsi), `internal/domain` (tabel §12.3, rebase, idempotency, D1-D4, D6-D8,
  karantina, poster), `internal/httpapi` (health/ready/header, login+CSRF+action
  400, order→webhook→voucher idempotent, mismatch tidak lunas, 404 data orang
  lain, claim rate limit).
- Dokumen: README quickstart + SOP BRImerchant, `.env.example` Bab 10, `.gitignore`,
  `docs/BACKUP-PLAN-GitHub-Universal.md` (terisi data proyek),
  `docs/STATUS-IMPLEMENTASI.md` (Bab 22 tercentang).

### Notes (keputusan implementasi vs dokumen)

- Module Go memakai path repo nyata `github.com/Randy122-reso/Billas-Nodara-NMS`
  (dokumen menyebut `billas-go`); sesuai Bab 22, dokumen rencana diperbarui lebih
  dulu untuk mencatat penyimpangan ini (lihat `docs/STATUS-IMPLEMENTASI.md`).
- Aset poster memakai SVG (`rnet.svg`/`logo.svg`) alih-alih PNG binary agar repo
  tetap text-only dan aman di-push via API; layout poster §15.3 tidak berubah.
- `internal/rosapi` (RouterOS API binary) dan Modul 9/11 menyusul tahap berikutnya;
  job `retry_queue` jenis perangkat dijawab error jelas sampai eksekutor tersedia
  (urutan bangun Bab 19). Route `POST /admin/packages/{id}/burst` dan
  `GET /admin/packages/{id}/burst/check` terdaftar dan menjawab 501.
- Route manajemen batch rekonsiliasi umum diimplementasi sederhana
  (pasangan nominal-payable), penyempurnaan menyusul dengan kasus uji lanjutan.

## [Belum dirilis] — Tahap 2 (rencana)

- `internal/rosapi` client RouterOS API binary + eksekutor `retry_queue`.
- Modul 2/4: akun persisten + QRIS unik provider (create transaksi gateway).
- Modul 9 BurstCalc: kalkulator, preset, snippet 7 jenis, apply/restore.
- Modul 10 ZeroTier guard lengkap + spike §17.8.
- Modul 11 Nodara-NMS: kolektor REST, telemetri, SNMP, peta, notifikasi, backup router, lisensi.
- Docker multi-arch scratch + Alpine, compose, deploy RouterOS §17.6.

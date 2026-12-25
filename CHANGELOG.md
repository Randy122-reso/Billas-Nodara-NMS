# Changelog — Billas Go (repo Billas-Nodara-NMS)

Semua perubahan penting dicatat di sini. Format mengikuti Keep a Changelog;
versi produk mengikuti rencana v1.0 (Bab 2).

## [0.2.0] — 2026-12-25 — Tahap Lanjutan: Fase 4, Modul 6/7/9/10/11, Deploy

### Added

- Entrypoint `cmd/billas/main.go` (Bab 9): 13 subcommand `serve|migrate|
  healthcheck|admin-create|backup|cron-run|qris-inspect|qris-assign-fixed-codes|
  restore-check|nodara-poll-once|olt-poll-once|router-backup-run|license-status`,
  worker retry + cron ticker internal + shutdown bersih <10 detik (Bab 16/20).
- `internal/rosapi` (keputusan §8.3, tulis sendiri): protokol RouterOS API
  binary — encode length-prefixed, reply `!re/!done/!trap/!fatal`, login plain
  RouterOS v7 + fallback challenge MD5, `Print/Set/Add/Remove` dengan query dan
  `.proplist`, TLS pin fingerprint SHA-256, parser uptime/boolean. Test 11
  kasus melawan fake server TCP.
- Eksekutor perangkat `internal/domain/mikrotik.go` (peta Bab 8.3):
  hotspot_create (idempoten), hotspot_disable/remove/kick, pppoe_enable/disable/
  kick, `BurstRead/BurstList/BurstSet` + `CheckBurstTLS` §12.9; worker
  `retry_queue` terhubung (ClaimDue membawa job_type+router_id).
- Modul 9 BurstCalc: `internal/burst` (rumus integer §12.9, contoh emas D13,
  parser kanonik 5000k==5M dan 8==8s (D14), ResultID SHA-256, 7 snippet),
  `internal/domain/burst.go` (preset builtin 4 baris idempoten, apply mutex per
  router + idempotensi client_request_id + konflik 409 D15, restore berpagar
  D16, queue 6 field D17, cek drift badge), 12 route `/admin/burst/*` Bab 13,
  UI SSR + `js/burst.js` tanpa duplikasi rumus.
- Modul 6 Simulator (default OFF + production guard): dispatch masuk pipeline
  webhook yang sama (sign/bypass), run ter-mask + audit, 6 test lulus.
- Modul 7 API Tester (default OFF + guard): whitelist path per provider,
  SSRF-safe dari konstruksi, redirect ditolak, secret di-mask.
- Modul 10 ZeroTier guard ingress (default OFF): klasifikasi CIDR+host, flag
  OFF 403 (D18), member luar allowlist 403, cookie `billas_session_zt` TTL env.
- Modul 11 Monitoring Nodara-NMS inti: `internal/monitoring` (REST read-only
  `.proplist` 8 MiB, SNMP OLT gosnmp 7 profil berlabel jujur, FTP pasif),
  `internal/domain/nodara_*` (mesin status murni D19-21/D31/D32, poller presence
  diff + belum termap + sinkron secret, outbox Telegram/webhook dedup+cooldown+
  retry D29), 7 route HTTP + SSE, cron `nodara_cleanup`, `deploy/mikrotik/*.rsc`.
- Deploy Bab 7: `docker/Dockerfile` (scratch), `docker/Dockerfile.alpine`
  (debug), `docker-compose.yml` 2 service, `LICENSE` MIT.

### Notes

- `.github/workflows/build-push.yml` (CI vet+test, build multi-arch ke GHCR
  saat tag v*) disiapkan di workspace tetapi belum bisa di-push integrasi chat
  (GitHub menuntut scope `workflow` untuk `.github/workflows/*` — 403
  Resource not accessible by integration). Tambahkan manual via web atau PLAN D.
- Spike perangkat nyata (MikroTik API, OLT SNMP, QRIS ter-scan, restore drill):
  MENUNGGU PERANGKAT, tidak dinyatakan lulus.
- Semua flag berbahaya tetap default OFF: Modul 6, Modul 7,
  `FEATURE_BURSTCALC_APPLY`, `FEATURE_ZEROTIER_REMOTE`, reboot ONU, backup
  router, lisensi, notification listener.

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
  NMID ter-mask, `PosterData` §12.7. Test regresi Lampiran B.
- Modul 8 (Bab 4.8): assign kode tetap anti-tabrakan lintas base + karantina 90
  hari + regenerate 1 transaksi; claim → konfirmasi manual → markPaid idempotent;
  double-pay → invoice prepaid; unmatched; release karantina cron `logs`.
  Test kasus normatif Lampiran D1-D8.
- `internal/domain/invoice.go`: `markPaid` monoton §12.3 (rebase, garansi tidak
  mundur, reaktivasi + enqueue), numbering `INV-<YYYYMMDD>-<4digit>`, expire.
- Modul 1: order hotspot, kode acak 101-999 anti-tabrakan, expire 15 menit,
  voucher idempotent password sekali tampil, webhook pipeline multi-provider
  (Tripay/Midtrans/Xendit/Duitku) idempotency `webhook_events`, mismatch tidak
  auto-lunas (12.5), `retry_queue` claim atomik + backoff + `dead`.
- Modul 5 captive portal: session token HMAC §16.3, alur non-JS, password
  sekali tampil (`password_shown_at`).
- Cron 10 task dengan `job_state`, `POST /internal/cron/run` + `X-Cron-Token`,
  ticker opsional, worker retry loop.
- Admin billing Bab 13 (subset): dashboard, CRUD customers/packages/routers/
  invoices/vouchers, analytics + CSV §12.8, rekonsiliasi umum + Modul 8,
  settings, test-gateway, users.
- Portal pelanggan: login, check, invoice, pay, payment-status + poster,
  account, qris-unique, claim-paid rate limit.
- UI SSR Bab 15 (subset): 19 halaman, CSS sistem desain sendiri, FuncMap,
  JS polling + countdown + copy fallback.
- Security Bab 16: bcrypt cost 12, AES-256-GCM `v1:`, session per ingress,
  CSRF derived-hash, rate limit 429 + `Retry-After`, security header §16.2,
  guard ZeroTier admin-only, webhook body 256 KiB → 413, secret tidak ke UI/log.
- Backup WAL-safe `VACUUM INTO`, cleanup cron.
- Dokumen: README quickstart + SOP BRImerchant, `.env.example` Bab 10, `.gitignore`.

### Notes (keputusan implementasi vs dokumen)

- Module Go memakai path repo nyata `github.com/Randy122-reso/Billas-Nodara-NMS`
  (dokumen menyebut `billas-go`); sesuai Bab 22, dicatat di dokumen lebih dulu.

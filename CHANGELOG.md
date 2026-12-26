# Changelog — Billas Go (repo Billas-Nodara-NMS)

Semua perubahan penting dicatat di sini. Format mengikuti Keep a Changelog;
versi produk mengikuti rencana v1.0 (Bab 2).

## [0.4.0] — 2026-12-26 — Audit fresh clone: build diperbaiki, bug keamanan CSRF, 45+ test kontrak Bab 18

Audit ulang fresh clone menemukan build masih gagal dan satu bug keamanan.
Sesuai aturan Bab 22, temuan dicatat di dokumen status lebih dulu, lalu kode
mengikuti. 45+ test baru menutup item checklist Bab 18.1/18.2 yang bisa diuji
in-process; rekonsiliasi tick per item ada di `docs/STATUS-IMPLEMENTASI.md`.

### Fixed

- **Build fresh clone gagal lagi**: method `NodaraService.demoSnapshotData`
  terdeklarasi dobel (`nodara_engine.go` vs `nodara_demo.go`, sisa commit demo
  MONITORING_DEMO). Salinan di ujung engine dihapus; `go build ./...` fresh
  clone kini lulus.
- **Bug keamanan CSRF**: `csrfOK` tidak pernah membandingkan token yang
  dikirim — setiap nilai `_csrf` asing non-kosong lolos karena yang
  dibandingkan hanya hash turunan token session vs hash tersimpan (selalu
  sama). Kini hash SHA-256 token yang DIKIRIM dibandingkan hash tersimpan di
  session, constant-time (kontrak 16.4). Ditemukan oleh regresi baru
  `TestCSRFTokenSalahDitolak`.
- **Ambang Rx tidak konsisten**: walk OLT masih membaca env langsung walau
  engine sudah DB-first. `rxThresholds` (settings menang, fallback env) kini
  dipakai di `applyWalk` — item "ambang settings menggeser env sesudah
  diubah" terpenuhi di kedua jalur (`TestAmbangRxSettingsMenggeserEnv`).
- Komentar "Test koneksi SNMP" dipindah ke atas fungsi `Test`.

### Added — test kontrak Bab 18.1/18.2 (in-process)

- `internal/support`: tabel periode §12.3 kabisat/Februari/anchor akhir bulan;
  AES-256-GCM nonce acak (dua ciphertext beda) + format rusak ditolak;
  `RandomHex`; lokasi Jakarta.
- `internal/store`: `migrate` idempotent 3x di database berisi data uji
  (`user_version=2`, seed settings utuh).
- `internal/burst`: peringatan semua 6 kode §12.9; snippet kosong +
  `missing_fields` untuk PPP statis/DHCP/queue tanpa field wajib.
- `internal/domain`: alokasi saldo §12.4 penuh (bayar kurang jadi saldo, bayar
  pas, prepaid maks 12 periode, sisa tetap saldo, tidak negatif, audit
  kredit/debit tercatat); isolir cron skip garansi + paid_until kosong tidak
  auto-isolir + lewat tenggang terisolir dengan retry_queue terisi; password
  voucher tanpa 0O1lI dari crypto/rand; CSV formula injection; mesin status
  (eligible 0 abu, 1/10 kuning, burst serentak vs bertahap, kepastian ONU
  seri); captive token HMAC salah/expired/status salah/SSID asing; signature
  5 provider (fixture lulus, salah ditolak, nominal desimal ditolak); demo
  MONITORING_DEMO tidak menulis database; proteksi node (beranak/berisi
  pelanggan/siklus induk/assign massal beda router menolak seluruhnya); API
  tester URL absolut + query asing ditolak whitelist; korelasi MAC dobel +
  1 customer 1 ONU; ambang Rx settings menggeser env di walk; batas preset
  BurstCalc; backup direstore ke database baru utuh; cron 2 pemicu tidak
  dobel via `job_state`; denominator snapshot (isolir/garansi/ikut_hitung/
  secret disable/missed 2/belum assign); import CSV pratinjau tanpa menulis
  dan apply hanya baris valid; outbox dedup episode + cooldown D29; SSE hub
  delta + batas total/per-session.
- `internal/httpapi`: CSRF salah 403; rate limit login 429; session
  kedaluwarsa ditolak + dibersihkan; HSTS per-ingress (publik ada, LAN dan
  ZeroTier HTTP tidak); route terlarang ZeroTier; flag apply OFF menjawab 403
  untuk apply/restore sementara kalkulator tetap jalan.
- `internal/monitoring`: label profil SNMP jujur (builtin belum
  terverifikasi, custom selalu belum terverifikasi).
- `internal/domain/nodara_collectors_test.go`: reset state OLT global antar
  test (`resetOLTStateFor`) supaya gating sampel Rx tidak bocor.

### Verified

- Fresh clone: `go build ./...`, `go vet ./...`, `go test ./...` lulus semua
  paket ber-test (8 paket); `gofmt -l` kosong.
- Smoke CLI: `migrate` idempotent 2x, `admin-create`, `restore-check`, dan
  guard `MONITORING_DEMO=true` + `FEATURE_ONU_REBOOT=true` ditolak boot.
- Grep output test: 0 kecocokan fixture secret (gateway, session, community
  SNMP, password backup, signature lisensi).

## [0.3.0] — 2026-12-26 — Pengerasan Modul 11: telemetri, OLT/ONU, endpoint, backup, lisensi, role

Repo sebelumnya tidak bisa dikompilasi (deklarasi `NodaraService` dobel dan 5
service PENGUATAN Modul 11 tidak ter-push). Rilis ini melanjutkan bagian yang
belum sampai build + vet + test lulus penuh (fresh clone).

### Fixed

- Kompilasi repo: duplikat deklarasi `NodaraService` di `nodara_poll.go`
  dihapus (versi lengkap dengan cache snapshot tetap di `nodara_engine.go`).
- **Bug role login**: session selalu menempel `UserType="admin"` walau user
  operator/viewer, sehingga role tidak pernah ditolak di route billing. Kini
  UserType = role user (`handlers_admin.go`), terbukti test 403.
- **Skema v2**: CHECK `user_type` tabel `sessions` lama tidak memuat
  `operator` sehingga login operator gagal diam-diam. Migrate v2 rebuild tabel
  sessions additif (data utuh), `PRAGMA user_version = 2`,
  `userVersionKnown = 2`; migrate idempotent 2x terverifikasi.
- Renderer tidak mendaftarkan halaman Modul 11 → "template tidak dikenal";
  16 halaman Nodara kini ter-parse saat boot.

### Added — Modul 11 PENGUATAN (kontrak §12.11)

- **TelemetryService** (`nodara_telemetry.go`): kolektor API binary read-only
  sebagai `nodara-read`, koneksi persisten per router; rate = delta counter /
  selang nyata (D35: counter mundur → 0 + baseline baru, interface hilang-muncul
  → baseline baru); rate pelanggan hanya interface `pppoe-<username>` persis;
  rate endpoint hanya queue non-dinamis (queue dinamis tidak pernah dicocokkan);
  akumulasi WAN dan flush `bw_daily` maksimal 1x/menit + saat ganti tanggal +
  shutdown bersih (`FlushAllWAN`); WAN kosong berlabel belum dipilih; ping situs
  settings `monitoring.ping_sites` maks 8 target bergiliran count=2; episode
  `telemetry_putus`/`telemetry_pulih` 1x per episode; `telemetry_last_success_at`
  maks 1x/menit; ping manual tervalidasi tanpa shell.
- **OLTService** (`nodara_olt.go`): CRUD OLT (community terenkripsi, tidak
  pernah tampil kembali), walk SNMP penuh dengan diff tulis-hanya-perubahan,
  `missing_polls` ambang 2 → offline + event (D33), episode
  `olt_sync_putus`/`olt_sync_pulih` 1x, mesin Rx `RxStateFromDBM` + event
  transisi (`onu_rx_lemah`/`onu_rx_pulih`, osilasi tidak banjir), sampel
  `onu_rx_samples` berpagar delta 0,5 dB / interval 600 dtk, korelasi MAC
  otomatis MAC unik == caller_id router sama, link manual selalu menang (D34),
  `last_success_at`/`last_onu_count` maks 1x/menit, scan/deepscan/diag
  admin-only + rate limit + audit, Reboot ONU berflag + konfirmasi nama/SN +
  audit + tanpa retry (D38), Link/Unlink ONU, `onu_web_scheme`/port untuk
  tautan web ONU tanpa kredensial.
- **EndpointService** (`nodara_endpoint.go`): CRUD + mentitik + waris wilayah,
  ping bergiliran batch `STATIC_PING_BATCH` dari koneksi telemetri router
  (telemetri basi → berlabel basi, bukan offline), transisi 2 gagal offline /
  1 sukses online, penilaian tanpa ping dari counter queue (bergerak online,
  diam 3 siklus offline, queue tidak ketemu unknown), endpoint tidak masuk
  denominator dan event severity info.
- **RouterBackupService** (`nodara_backup.go`): export `/export` tanpa
  `show-sensitive` sebagai `billas-backup`, unduh FTP pasif + hapus file remote
  (juga saat unduh gagal), batas `ROUTER_BACKUP_MAX_FILE_BYTES`, SHA256,
  simpan 0600/folder 0700, isi file memuat password → dibuang, jadwal
  daily/weekly `backup_time` HH:MM + weekday + retensi (sukses dipangkas,
  gagal tidak dihitung), cron `router_backup` menjalankan yang jatuh tempo
  Asia/Jakarta, baris `running` > 15 menit ditandai gagal, cleanup gagal > 90
  hari lewat `nodara_cleanup`, unduh admin-only + audit, tanpa route restore.
- **LicenseService** (`nodara_license.go`): aktivasi HMAC-SHA256 hex
  constant-time dengan `LICENSE_HMAC_SECRET` (env baru), payload
  `app_id/tier/max_routers/max_olts/expires_at`, semua penolakan (kunci salah,
  App ID beda, kedaluwarsa) pesan umum sama (D40), kuota menolak router/OLT
  aktif baru melebihi kuota, lisensi kedaluwarsa tidak mematikan apa pun,
  `FEATURE_LICENSE=false` berarti tanpa kuota (keadaan rilis).
- **51 route Modul 11 terdaftar** (Bab 13) dengan guard role: baca
  admin/operator/viewer, tulis admin, ping/link/reboot admin+operator; subflag
  OFF 403; CSRF via middleware; flag OFF Modul 11 → 403.
- **Roles** viewer/operator di UI Modul 11 + 16 halaman SSR baru (nodes,
  customers+detail, devices, olts+detail, onus+detail, endpoints, backups,
  license, notifications, import, scan) terdaftar di renderer.
- `/ready` melaporkan status Modul 11 Lampiran A.1: `nodara`, `telemetry`,
  `olt_snmp`, `static_endpoints`, `onu_reboot`, `router_backup`, `license`,
  `monitoring_demo` (tidak pernah membuat /ready gagal).
- Cron task **`nodara_collectors`** (key ditambah, kontrak JSON tidak diganti):
  siklus telemetri + walk OLT + ping endpoint + RefreshEngine + dispatch
  outbox; interval `CRON_INTERVAL_NODARA_COLLECTORS` default 60 dtk. Goroutine
  kolektor di `serve` dengan interval env masing-masing (telemetri 10 dtk).
- CLI Modul 11 nyata menggantikan stub: `nodara-poll-once` (sesi+secret
  ringkasan ter-mask, tanpa menulis presence), `olt-poll-once --olt ID`
  (walk tanpa menulis `onu_devices`, label profil jujur), `router-backup-run
  --router ID` (menghormati flag+mutex, cetak nama file+SHA256),
  `license-status` (tanpa payload/tanda tangan).
- `nodara_cleanup` kini juga membersihkan `onu_rx_samples` per retensi
  `ONU_RX_RETENTION_DAYS` dan baris backup gagal > 90 hari.
- Test baru: telemetri D35 + queue endpoint + WAN + ping sites maks 8; walk OLT
  diff + episode gagal/pulih D33 + korelasi MAC D34 + custom_oid_json ditolak +
  reboot berflag D38; transisi endpoint + queue inference; lisensi D40; retensi
  backup; guard role HTTP (D28/D37) + `/ready` fields; `gofmt` seluruh repo.

### Notes (aturan Bab 22: penyimpangan dicatat lebih dulu)

- Seed `app_license` berisi App ID acak 16 byte hex — aktivasi wajib memakai
  App ID itu (terbaca lewat `billas license-status`), sesuai kontrak "App ID
  beda ditolak".
- Task cron `nodara_collectors` adalah tambahan key pada response cron JSON
  (prinsip Lampiran A: key hanya ditambah, tidak diganti nama); 10 task lama
  tidak berubah.
- Env baru: `LICENSE_HMAC_SECRET`, `CRON_INTERVAL_NODARA_COLLECTORS` (Bab 10
  ikut diperbarui lewat `.env.example`).
- Yang tetap menunggu perangkat (tidak diklaim): spike REST `nodara-read`,
  walk OLT nyata, scan/deepscan GPON, Tailscale Funnel, ZeroTier §17.8.6,
  smoke lapangan QRIS, restore drill, ukur size/RAM. Label profil SNMP tetap
  "belum terverifikasi" sampai fixture walk nyata masuk repo.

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

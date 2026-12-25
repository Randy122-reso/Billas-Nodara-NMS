# Status Implementasi — Billas Go v1.0 (potongan Bab 22 dokumen rencana rev 1.5)

Diperbarui 25-26 Desember 2026 (tahap lanjutan + kelengkapan test). Sesuai aturan Bab 22: penyimpangan
dicatat di dokumen lebih dulu, kode mengikuti dokumen. Bukti test dicatat per fase.
Commit terakhir dirujuk riwayat `main` (terlihat lewat list commit API sesi ini).

## 22. Status Implementasi v1.0

| Fase | Status |
|---|---|
| Dokumen rencana v1.0 rev 1.5 | Selesai, dokumen rev 1.5 di `docs/` |
| Fase 1-2 (inti uang) | [x] SELESAI tahap 1 (2026-12-25): config, store DDL 39 tabel + migrate idempotent + seed, session + CSRF, skeleton HTTP, customer/paket/invoice, Modul 8 lengkap, algoritma §12.3-§12.6, poster R.NET WIFI, test Lampiran B + D1-D8 lulus |
| Fase 3-6 (gateway + handler + UI) | [x] SELESAI tahap 1: webhook pipeline 4 provider + idempotency + mismatch tidak auto-lunas, retry_queue + cron 10 task, hotspot voucher + captive portal RTRWNET, admin billing subset Bab 13, analytics CSV, UI SSR Bab 15 subset (19 halaman + poster §15.3), backup VACUUM INTO, test integrasi HTTP lulus |
| Fase 4 `rosapi` + eksekutor perangkat + cron isolir | [x] SELESAI tahap lanjutan (2026-12-25): `cmd/billas/main.go` 13 subcommand Bab 9, `internal/rosapi` klien RouterOS API binary (encode length-prefixed, login plain+challenge, `.proplist`, TLS pin fingerprint, parser uptime/boolean; 11 test fake server), eksekutor `internal/domain/mikrotik.go` sesuai peta Bab 8.3 (hotspot_create idempoten, disable/remove/kick, pppoe_enable/disable/kick, BurstRead/List/Set, CheckBurstTLS), worker `retry_queue` terhubung (ClaimDue membawa job_type+router_id) |
| Fase 9 Modul 6 Simulator | [x] SELESAI tahap lanjutan: default OFF + production guard `WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION`, dispatch masuk pipeline webhook yang sama (sign/bypass `X-Billas-Simulated: 1`), run ter-mask + audit, 6 test lulus (sign lunas order, bypass, mismatch tidak lunas, provider lain, validasi) |
| Fase 10 Modul 7 API Tester | [x] SELESAI tahap lanjutan: default OFF + guard, whitelist path per provider, SSRF-safe dari konstruksi (base URL config + whitelist, host bukan input), redirect ditolak, secret ter-mask, test guard lulus |
| Fase 11 Modul 9 BurstCalc | [x] SELESAI tahap lanjutan: `internal/burst` rumus integer §12.9 (emas D13 `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k`), parser kanonik 5000k==5M dan 8==8s (D14), ResultID SHA-256, 7 snippet tanpa placeholder; preset builtin 4 baris idempoten; apply mutex per router + idempotensi client_request_id + konflik 409 D15; read-back kanonik + journal unverified; restore berpagar D16 termasuk restore ke kosong; queue 6 field D17; cek drift badge; 12 route `/admin/burst/*`; test fake RouterOS lulus |
| Fase 12 Modul 10 ZeroTier guard | [x] SELESAI tahap lanjutan (kode): klasifikasi `zerotier` CIDR+host pin tidak bergantung flag, flag OFF 403 walau DNAT enabled (D18), member luar allowlist 403, cookie `billas_session_zt` TTL dari env; spike §17.8.6 di perangkat nyata: **MENUNGGU PERANGKAT** |
| Fase 13-19 Modul 11 Monitoring Nodara-NMS | [x] SELESAI tahap lanjutan (inti): klien REST read-only `.proplist` 8 MiB + SNMP OLT gosnmp 7 profil berlabel jujur + FTP pasif; mesin status murni D19-21/D31/D32; poller presence diff tulis-hanya-perubahan + sesi ganda + belum termap (tanpa auto-create) + sinkron secret 600 detik + sync_putus/pulih per episode; outbox Telegram/webhook dedup episode + cooldown 900 dtk D29 + retry 30/120/600/1800/3600; 7 route HTTP + SSE heartbeat 25 dtk; cron nodara_cleanup; helper kode tampil ODP D26 + haversine D27; `deploy/mikrotik/*.rsc` contoh tanpa secret; **PENGUATAN: peta Leaflet, telemetri counter penuh, walk ONU penuh, eksekusi backup, lisensi aktivasi — menyusul fase pengerasan; spike REST `nodara-read` dan OLT SNMP: MENUNGGU PERANGKAT** |
| Fase 7 Integration test | [x] SEBAGIAN terbukti: `go build ./...` + `go vet ./...` + `go test ./...` fresh clone main lulus semua (burst, domain, httpapi, monitoring, qris, rosapi, support); smoke staging **MENUNGGU PERANGKAT** |
| Fase 8 Smoke lapangan, restore drill, deploy pertama | [ ] Belum — **MENUNGGU PERANGKAT** (perangkat + sandbox provider nyata) |
| Image & deploy | [x] SELESAI tahap lanjutan: `docker/Dockerfile` (scratch multi-stage), `docker/Dockerfile.alpine` (debug UID 1000), `docker-compose.yml` 2 service, `LICENSE` MIT, `deploy/mikrotik/nodara-read.rsc` + `monitoring-firewall.rsc` |
| CI workflow | [x] TER-PUSH: `.github/workflows/build-push.yml` sudah ada di `main` (ditambahkan manual pemilik via web, commit `74a1c91`); run build pertama menunggu trigger workflow di GitHub Actions, lalu tag `v1.0.0` untuk build GHCR pertama |

## Catatan penyimpangan (dicatat di dokumen lebih dulu, kode mengikuti)

1. Module Go `github.com/Randy122-reso/Billas-Nodara-NMS` (dokumen menyebut `billas-go`) — dicatat tahap 1.
2. Push multi-file `.github/workflows/` oleh integrasi chat ditolak GitHub (scope
   `workflow`) — workflow CI disiapkan untuk penambahan manual pemilik; checklist
   Lampiran C menyebut CI sebagai bagian fase deploy. (Sudah ditambahkan pemilik via
   web — commit `74a1c91`.)
3. Modul 11 inti: peta Leaflet, telemetri counter penuh, walk ONU penuh, eksekusi
   backup router, dan aktivasi lisensi disiapkan klien-nya (snmp.go, ftp.go,
   profiles.go) dan menyusul kolektor domain penuh pada fase pengerasan lapangan
   (Bab 19 fase 17-19 sengaja paling tidak pasti karena bergantung perilaku
   SNMP OLT nyata). Presence, status node, event, notifikasi, belum termap,
   snapshot, dan SSE sudah jalan.
4. Keputusan sinkronisasi BurstCalc: formatter `FormatRateLimit` mengikuti bentuk
   contoh normatif Lampiran D13 (`8/8` dan `2500k/5000k` di posisi
   threshold/limit-at); kesetaraan kanonik tetap ditangani parser (D14).
5. Guard tambahan Modul 10: member ZeroTier lain di subnet /24 host pin di luar
   allowlist ditolak 403 di app (D18 "403 atau tidak terjangkau").

## Bukti test (fresh clone main, build + vet + test lulus semua)

- 26 Desember 2026 diverifikasi ulang di fresh clone `main` (Go 1.26.0):
  `go build ./...` OK; `go vet ./...` OK; `go test ./...` lulus semua:
  `internal/burst` ok (14 test), `internal/domain` ok, `internal/httpapi` ok,
  `internal/monitoring` ok (2 test), `internal/qris` ok, `internal/rosapi` ok,
  `internal/support` ok (paket lain tanpa test file).
- Kelengkapan 26 Desember 2026 (commit `e32ee21`): 3 file test yang sebelumnya hanya
  ada di workspace kini ikut repo — `internal/burst/calc_test.go`,
  `internal/monitoring/rest_test.go`, `internal/domain/nodara_status_test.go` —
  sehingga klaim test fresh clone `main` benar-benar terproduksi ulang.
- Detail per fase:
  - `internal/rosapi`: header encode 1/2/3/4-byte + round-trip, terminator
    kalimat, login ok/bad (pesan trap utuh), print query+proplist, add ret id,
    set/remove, trap error, uptime, boolean, kata terpotong.
  - `internal/burst`: emas D13, deterministik ResultID, kanonik D14, FormatRate
    (512 tetap 512k), ParseRateToken (termasuk 1.5M=1500, 1.55M=1550 exact,
    1.5553M non-exact), rate-limit kosong + ekor hilang, burst-time 8/8s/1m,
    validasi range + nama field, warnings, snippet emas + queue/statis + missing
    field, diff kanonik, ResultID membedakan input.
  - `internal/domain` (Modul 9): apply sukses + read-back kanonik + metadata
    paket, idempoten klik ganda, CRID konflik, D15 nilai orang lain tidak
    tertimpa, D16 restore kosong, queue dinamis ditolak + 6 field D17,
    ResultID mismatch, preset builtin/kustom, simpan rate paket, drift.
  - `internal/domain` (Modul 6): sign lunas order + voucher + webhook_events
    processed, bypass, mismatch tetap pending, duitku/xendit, validasi,
    API tester guard (whitelist/qris_static/PUT/tanpa key).
  - `internal/domain` (Modul 11): D19 hold→merah, D20 eligible kecil,
    D21 isolir keluar denominator, kuning 25%, certainty D31, Rx D32, sebab
    offline, kode tampil + suffix D26, haversine D27, koordinat.
  - `internal/httpapi`: D18 ZeroTier guard 8 assertion + klasifikasi, plus
    test tahap 1 (health/ready/header, login+CSRF, order→webhook→voucher
    idempotent, mismatch, 404 data orang lain, rate limit).
  - `internal/monitoring`: REST sesi ok + uptime parse + boolean parse,
    polling gagal (JSON rusak/auth salah) vs daftar kosong sah.
  - `internal/qris`: Lampiran B — WithAmount 150015, Tag 01=12, Tag 54,
    urutan tag, CRC, hapus tip, NMID Tag 51 sub 02, error amount 0/negatif,
    CRC rusak, TLV terpotong, panjang non-numerik, Tag 53 bukan 360.
  - `internal/support`: AddPeriodInclusive §12.3 (clamp akhir bulan, akhir
    bulan, +12 bulan), tanggal Indonesia, Rupiah, token acak, AES-256-GCM
    `v1:` roundtrip + format lain ditolak + kunci salah ditolak.
- Test perangkat nyata yang dicatat **MENUNGGU PERANGKAT**: spike RouterOS API
  lab, spike REST `nodara-read` (termasuk tolak tulis), OLT SNMP walk fixture,
  QRIS ter-scan 2 aplikasi, restore drill, spike ZeroTier §17.8.6.

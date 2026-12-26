# Status Implementasi — Billas Go v1.0 (potongan Bab 22 dokumen rencana rev 1.5)

Diperbarui 26 Desember 2026 (pengerasan Modul 11). Sesuai aturan Bab 22:
penyimpangan dicatat di dokumen lebih dulu, kode mengikuti dokumen. Bukti test
dicatat per fase. Repo kini **build + vet + test lulus penuh** dari fresh clone
(`user_version=2`, migrate idempotent 2x terverifikasi).

## 22. Status Implementasi v1.0

| Fase | Status |
|---|---|
| Dokumen rencana v1.0 rev 1.5 | Selesai, dokumen rev 1.5 di `docs/` |
| Fase 1-2 (inti uang) | [x] SELESAI tahap 1 (2026-12-25): config, store DDL 39 tabel + migrate idempotent + seed, session + CSRF, skeleton HTTP, customer/paket/invoice, Modul 8 lengkap, algoritma §12.3-§12.6, poster R.NET WIFI, test Lampiran B + D1-D8 lulus |
| Fase 3-6 (gateway + handler + UI) | [x] SELESAI tahap 1: webhook pipeline 4 provider + idempotency + mismatch tidak auto-lunas, retry_queue + cron 10 task, hotspot voucher + captive portal RTRWNET, admin billing subset Bab 13, analytics CSV, UI SSR Bab 15 subset (19 halaman + poster §15.3), backup VACUUM INTO, test integrasi HTTP lulus |
| Fase 4 `rosapi` + eksekutor perangkat | [x] SELESAI tahap lanjutan: 13 subcommand Bab 9, `internal/rosapi` klien API binary (11 test fake server), eksekutor `mikrotik.go` peta Bab 8.3, worker `retry_queue` terhubung |
| Fase 9-10 Modul 6/7 | [x] SELESAI tahap lanjutan: default OFF + production guard, dispatch pipeline sama, run ter-mask + audit, test guard lulus |
| Fase 11 Modul 9 BurstCalc | [x] SELESAI tahap lanjutan: rumus integer D13, parser kanonik D14, preset builtin idempoten, apply mutex + idempotensi + konflik 409 D15, restore berpagar D16, queue 6 field D17, drift, journal, 12 route `/admin/burst/*`, test fake RouterOS |
| Fase 12 Modul 10 ZeroTier guard | [x] KODE selesai (D18 lulus), default OFF, fitur test; spike §17.8.6 di perangkat nyata: **MENUNGGU PERANGKAT** |
| Fase 13-15 Modul 11 inti | [x] SELESAI tahap lanjutan (2026-12-25): REST read-only + SNMP + FTP klien, mesin status D19-21/D31/D32, poller presence diff tulis-hanya-perubahan + belum termap + sinkron secret, outbox dedup + cooldown + retry, 7 route inti + SSE, cron nodara_cleanup, kode tampil D26 + haversine D27 |
| Fase 14-18 PENGUATAN Modul 11 | [x] SELESAI tahap pengerasan (2026-12-26, v0.3.0): **TelemetryService** counter→rate D35 + WAN `bw_daily` flush 1x/menit + ganti tanggal + shutdown bersih + ping situs maks 8 bergiliran; **OLTService** walk diff penuh + missing_polls 2 → offline + episode sync_putus/pulih + mesin Rx + sampel Rx berpagar delta/interval + korelasi MAC otomatis + link manual menang + scan/deepscan/diag admin-only + reboot ONU berflag D38 + Link/Unlink ONU; **EndpointService** ping batch + transisi 2 gagal/1 sukses + inference tanpa ping dari queue + tidak masuk denominator; **RouterBackupService** export tanpa secret + FTP pasif + SHA256 + retensi + jadwal cron `router_backup` + mutex + cleanup gagal 90 hari; **LicenseService** aktivasi HMAC + kuota router/OLT + kedaluwarsa tidak mematikan D40 + env `LICENSE_HMAC_SECRET`; **51 route Modul 11** terdaftar dengan role admin/operator/viewer + subflag 403; `/ready` status Modul 11 Lampiran A.1; cron task `nodara_collectors` (key ditambah, kontrak tidak diganti); goroutine kolektor di `serve` (telemetri 10 dtk) + flush WAN shutdown; CLI Modul 11 nyata (4 subcommand, ringkasan ter-mask); 16 halaman SSR Nodara terdaftar di renderer |
| Fase 16-19 spike perangkat nyata | [ ] **MENUNGGU PERANGKAT**: walk OLT nyata + fixture profil (label tetap "belum terverifikasi" sampai fixture masuk), GPON scan/deepscan, spike REST `nodara-read` tolak tulis, Tailscale Funnel, ZeroTier §17.8.6, smoke lapangan QRIS + restore drill, ukur size/RAM di perangkat target |
| Fase 7 Integration test | [x] SEBAGIAN terbukti: `go build` + `go vet` + `go test ./...` fresh clone lulus semua; role HTTP D28/D37 + `/ready` fields + guard subflag terbukti test; sisanya smoke staging **MENUNGGU PERANGKAT** |
| Fase 8 Smoke lapangan, restore drill, deploy pertama | [ ] Belum — **MENUNGGU PERANGKAT** |
| Image & deploy | [x] SELESAI tahap lanjutan: Dockerfile scratch multi-arch + Alpine debug, compose 2 service, LICENSE MIT, contoh `.rsc` tanpa secret. Build image pertama via CI menunggu run workflow |
| CI workflow | [x] Ada di `main` (commit `74a1c91`); run build pertama menunggu trigger, lalu tag `v1.0.0` untuk build GHCR pertama |

## Perbaikan struktural 2026-12-26 (v0.3.0)

1. **Repo sebelumnya tidak bisa dikompilasi**: deklarasi `NodaraService` dobel
   (`nodara_poll.go` vs `nodara_engine.go`) dan 5 file service PENGUATAN tidak
   pernah ter-push. Diperbaiki: deklarasi tunggal di engine, 5 service baru
   (`nodara_telemetry.go`, `nodara_olt.go`, `nodara_endpoint.go`,
   `nodara_backup.go`, `nodara_license.go`).
2. **Bug role login**: session selalu `UserType="admin"` walau role operator/
   viewer → guard billing tidak pernah menolak. Kini UserType = role user.
3. **Skema v2**: CHECK `user_type` sessions lama tidak memuat `operator`
   (login operator gagal diam-diam). Migrate v2 rebuild additif + data utuh;
   `userVersionKnown = 2`; migrate 2x idempotent terverifikasi smoke.
4. **Renderer**: 16 halaman Nodara kini ter-parse saat boot (sebelumnya
   "template tidak dikenal" 500).
5. `gofmt` seluruh repo; `go vet` bersih.

## Bukti test (fresh clone main, build + vet + test lulus semua)

- `go build ./...` OK; `go vet ./...` OK; `gofmt -l` kosong.
- `go test ./...` lulus semua paket ber-test: burst, domain, httpapi, monitoring,
  qris, rosapi, support.
- Tambahan pengerasan (semua lulus):
  - `internal/domain` D35 rate telemetri (naik/mundur/hilang-muncul/username
    asing), rate queue endpoint + queue tidak ketemu, WAN belum dipilih, ping
    situs maks 8; walk OLT diff (onu masuk, siklus tanpa perubahan tidak menulis,
    Rx lemah event 1x + osilasi tidak banjir, hilang 2 siklus offline D33),
    episode walk gagal/pulih 1x, korelasi MAC otomatis + manual menang D34,
    custom_oid_json ditolak, reboot berflag D38 (flag OFF / konfirmasi salah
    tanpa menyentuh SNMP / sah teraudit), transisi endpoint + inference queue,
    lisensi D40 (aktivasi App ID seed, App ID beda & kedaluwarsa pesan sama,
    kuota, kedaluwarsa tidak mematikan), retensi backup, matchedGlob jadwal.
  - `internal/httpapi` flag OFF 403, role guards D28/D37 (viewer tulis 403,
    billing 403; operator ping/reboot tidak 403, route admin backup & lisensi
    403, tulis nodes 403), snapshot key Lampiran A.1, `/ready` fields Modul 11.
- Test perangkat nyata yang dicatat **MENUNGGU PERANGKAT**: spike RouterOS API
  lab, spike REST `nodara-read` (termasuk tolak tulis), OLT SNMP walk fixture,
  QRIS ter-scan 2 aplikasi, restore drill, spike ZeroTier §17.8.6, ukur size/RAM.

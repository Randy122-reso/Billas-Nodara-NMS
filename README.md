# Billas Go v1.0 — Billing + BurstCalc + ZeroTier Test + Monitoring Nodara-NMS

1 binary Go, 1 database SQLite (WAL), deploy container di RouterOS:
**billing + QRIS statis Modul 8** + **BurstCalc Modul 9** + **remote privat
ZeroTier (fitur test) Modul 10** + **monitoring terpadu Nodara-NMS Modul 11**.
Mengikuti dokumen rencana `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` rev 1.5
(di `docs/`). Status per fase: `docs/STATUS-IMPLEMENTASI.md`. Changelog: `CHANGELOG.md`.

## Isi proyek

| Komponen | Paket | Catatan |
|---|---|---|
| Entrypoint (13 subcommand) | `cmd/billas` | `serve|migrate|healthcheck|admin-create|backup|cron-run|qris-inspect|qris-assign-fixed-codes|restore-check|nodara-poll-once|olt-poll-once|router-backup-run|license-status` |
| Klien RouterOS API binary | `internal/rosapi` | tulis sendiri §8.3: login plain+challenge, `.proplist`, TLS pin fingerprint |
| Eksekutor perangkat | `internal/domain/mikrotik.go` | hotspot/PPPoE push via `retry_queue` (Bab 8.3) |
| Inti uang | `internal/domain`, `internal/qris` | Modul 8 kode tetap, markPaid monoton, webhook 4 provider, garansi |
| BurstCalc | `internal/burst`, `internal/domain/burst.go` | kalkulator, preset, snippet 7 jenis, apply/restore berpagar, drift, journal |
| Simulator + API tester | `internal/domain/simulator.go`, `apitester.go` | default OFF + production guard |
| ZeroTier guard | `internal/httpapi/ingress.go` | default OFF, klasifikasi CIDR+host, cookie `billas_session_zt` |
| Monitoring Nodara-NMS | `internal/monitoring`, `internal/domain/nodara_*` | presence REST, telemetri counter→rate, walk OLT/ONU SNMP, endpoint statis, backup router, lisensi, mesin status ODP, event, outbox notifikasi, snapshot + SSE, 51 route + role viewer/operator |
| Deploy | `docker/`, `docker-compose.yml`, `deploy/mikrotik/` | image scratch + varian debug Alpine, contoh .rsc tanpa secret |

## Quickstart

```bash
# 1. Build (flags normatif Bab 8)
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas

# 2. Environment (Bab 10) — salin lalu isi secret acak kuat
cp .env.example .env
# SESSION_SECRET, ENCRYPTION_KEY (openssl rand -base64 32), CRON_TOKEN wajib.

# 3. Migrate (idempotent, seed settings/job_state/burst preset/app_license)
./billas migrate

# 4. Admin pertama
./billas admin-create --username admin --password 'PasswordKuat!123'

# 5. Jalankan
./billas serve                     # HTTP :8080 (+ worker retry + cron ticker)
./billas healthcheck               # untuk Docker healthcheck

# 6. Operasional
./billas backup                    # VACUUM INTO WAL-safe ke /data/backups/
./billas cron-run                  # jalankan 11 task cron sekali (10 kontrak + nodara_collectors)
./billas qris-inspect '<payload>'  # tag 01/53/59, NMID ter-mask, CRC
./billas qris-assign-fixed-codes --dry-run
./billas restore-check --db /data/backups/billas-20261225-020000.db
```

Subcommand Modul 11 aktif sesuai kredensial/flag (ringkasan ter-mask, tanpa
secret dicetak): `nodara-poll-once` (sesi+secret semua router, tanpa menulis
presence; butuh `NODARA_REST_PASS`), `olt-poll-once --olt ID` (walk tanpa
menulis `onu_devices`, label profil jujur), `router-backup-run --router ID`
(hanya saat `FEATURE_ROUTER_BACKUP=true` + password backup tersimpan),
`license-status` (App ID, status, tier, kuota, masa berlaku).

## Fitur flag (keadaan rilis)

| Flag | Default | Arti |
|---|---|---|
| `FEATURE_BURSTCALC` | true | kalkulator + preset + snippet + drift |
| `FEATURE_BURSTCALC_APPLY` | **false** | apply/restore ke router (butuh spike target non-produksi) |
| `FEATURE_WEBHOOK_SIMULATOR` | **false** | Modul 6 (+ izin eksplisit di production) |
| `FEATURE_API_TESTER` | **false** | Modul 7 (+ izin eksplisit di production) |
| `FEATURE_ZEROTIER_REMOTE` | **false** | Modul 10 (allowlist CIDR + host pin) |
| `FEATURE_ONU_REBOOT` / `FEATURE_ROUTER_BACKUP` / `FEATURE_LICENSE` | **false** | tulisan perangkat / lisensi |
| `FEATURE_NODARA` | true | Modul 11; kolektor diam bila `NODARA_REST_PASS` kosong (`/ready` `not_configured`) |
| `FEATURE_TELEMETRY` / `FEATURE_OLT_SNMP` / `FEATURE_STATIC_ENDPOINTS` / `FEATURE_MONITORING_PING` | true | kolektor telemetri / walk OLT / klien IP statis / ping situs+manual |
| `LICENSE_HMAC_SECRET` | kosong | secret HMAC aktivasi lisensi; wajib terisi bila `FEATURE_LICENSE=true` |

`/ready` melaporkan status Modul 11 (Lampiran A.1): `nodara`, `telemetry`,
`olt_snmp`, `static_endpoints`, `onu_reboot`, `router_backup`, `license`,
`monitoring_demo` — status konfigurasi dan tidak pernah membuat `/ready` gagal.

Monitoring tidak pernah mengubah uang; tulisan perangkat hanya reboot ONU dan
backup RouterOS — keduanya berflag OFF, berkredensial terpisah, dan teraudit.

## Deploy

```bash
docker compose up -d --build      # 2 service: billas + billas-cloudflared
docker compose exec billas /billas migrate
docker compose logs -f billas
```

- Image produksi **scratch** (multi-arch amd64+arm64), debug **Alpine** sama binary.
- Rollback: kembali ke image tag sebelumnya dengan database dan env yang sama (Bab 23.3).
- CI `.github/workflows/build-push.yml` sudah di `main` (commit `74a1c91`):
  vet+test, push GHCR saat tag `v*`. Run build pertama menunggu trigger.
- Contoh konfigurasi router: `deploy/mikrotik/nodara-read.rsc` (user read-only
  `nodara-read`) dan `deploy/mikrotik/monitoring-firewall.rsc` (SNMP/FTP hanya dari
  container). Ganti password/IP contoh sebelum dipakai.

## SOP BRImerchant (Modul 8 — rekonsiliasi manual)

1. Buka antrean claim, urut waktu claim tertua.
2. Buka riwayat BRImerchant, cari nominal **persis payable** dan rentang waktu claim.
3. Cocok → konfirmasi dengan catatan referensi bank; tidak ditemukan → tolak dengan
   alasan; nominal ambigu → biarkan pending dan catat unmatched.
4. Pembayaran tanpa claim → catat lewat form unmatched, lalu cocokkan ke invoice.
5. **Jangan pernah konfirmasi dari screenshot pelanggan saja** tanpa riwayat merchant.

Insiden uang: lihat §23.4 dokumen rencana (pelanggan bayar tapi terisolir, nominal
masuk tanpa claim, webhook gagal berulang, database rusak → hentikan app, restore
backup, rekonsiliasi sejak backup).

## Monitoring Nodara-NMS (aktivasi)

1. Buat user read-only di router dari `deploy/mikrotik/nodara-read.rsc`.
2. Isi `NODARA_REST_PASS` (user `nodara-read`), restart; `/ready` melapor `nodara`
   dan `telemetry` (telemetri memakai kredensial yang sama via API binary).
3. Mentitik dari atas: OLT → PON → ODC → ODP, assign pelanggan per ODP, cek
   denominator tiap ODP, **baru** nyalakan notifikasi (Telegram/webhook).
4. Daftarkan OLT di `/admin/nodara/olts` (community baca; tulis hanya untuk
   reboot ONU berflag), pilih profil, `test` → `scan` → (bila perlu) `deepscan`
   untuk menyusun `custom_oid_json`; label profil jujur: terverifikasi hanya
   untuk profil dengan fixture walk nyata di repo test, sisanya belum
   terverifikasi (GPON tidak diklaim didukung).
5. Klien IP statis di `/admin/nodara/endpoints` — tidak masuk denominator ODP;
   tanpa ping (`FEATURE_MONITORING_PING=false`) status dari counter queue
   berlabel tanpa ping.
6. Backup RouterOS (`FEATURE_ROUTER_BACKUP=true`): export tanpa secret, unduh
   FTP pasif, SHA256, retensi per router; **restore mengembalikan konfigurasi
   tanpa password — secret diisi ulang manual**; tidak ada route restore di v1.0.
7. Lisensi opsional (`FEATURE_LICENSE=true` + `LICENSE_HMAC_SECRET`): aktivasi
   HMAC di `/admin/nodara/license`; kedaluwarsa tidak mematikan billing atau
   monitoring existing, yang tertahan hanya penambahan router/OLT baru.
8. Banner data basi muncul saat polling gagal — status tidak pernah berubah oleh
   polling gagal (kontrak §12.11). Role teknisi: `viewer` baca Modul 11 saja,
   `operator` tambah ping manual, link/lepas ONU, reboot ONU berflag; billing,
   backup router, dan lisensi tetap 403 untuk keduanya.

Skema database v2 (`user_version=2`): tabel `sessions` dibangun ulang additif
agar CHECK `user_type` mengizinkan role `operator`; migrate idempotent.

## Testing

```bash
go build ./...   # 1 binary
go vet ./...     # bersih
go test ./...    # unit + integrasi (8 paket ber-test); bukti per fase di docs/STATUS-IMPLEMENTASI.md
```

Rilis 0.4.0 (2026-12-26) menambah 45+ test kontrak Bab 18.1/18.2 in-process —
alokasi saldo §12.4, isolir cron, signature 5 provider, CSRF/rate-limit/
session/HSTS, walk OLT + ambang Rx dari settings, denominator snapshot,
import CSV, outbox dedup/cooldown, SSE hub, backup restore, cron job_state,
demo tanpa tulis DB — dan memperbaiki temuan audit fresh clone: build gagal
(duplikat `demoSnapshotData`), bug keamanan CSRF (`csrfOK` kini membandingkan
token yang dikirim), dan ambang Rx walk OLT kini mengikuti settings.
Rekonsiliasi tick per item: `docs/STATUS-IMPLEMENTASI.md`.

Spike perangkat nyata (RouterOS API lab, REST `nodara-read`, OLT SNMP walk, QRIS
ter-scan 2 aplikasi, restore drill, ZeroTier §17.8.6) dicatat **menunggu perangkat**.

## Lisensi

MIT — lihat `LICENSE`.

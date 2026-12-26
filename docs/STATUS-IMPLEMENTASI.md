# Status Implementasi — Billas Go v1.0 (potongan Bab 22 dokumen rencana rev 1.5)

Diperbarui 26 Desember 2026 (audit fresh clone v0.4.0 + rekonsiliasi checklist
Bab 18). Sesuai aturan Bab 22: penyimpangan dicatat di dokumen lebih dulu, kode
mengikuti dokumen. Bukti test dicatat per fase. Repo kini **build + vet + test
lulus penuh** dari fresh clone (`user_version=2`, migrate idempotent
terverifikasi berulang).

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
| Fase 7 Integration test | [x] SEBAGIAN terbukti: `go build` + `go vet` + `go test ./...` fresh clone lulus semua; role HTTP D28/D37 + `/ready` fields + guard subflag terbukti test; **v0.4.0 menambah 45+ test kontrak Bab 18.1/18.2 in-process** (daftar tick per item di bagian rekonsiliasi di bawah); sisanya smoke staging **MENUNGGU PERANGKAT** |
| Fase 8 Smoke lapangan, restore drill, deploy pertama | [ ] Belum — **MENUNGGU PERANGKAT** |
| Image & deploy | [x] SELESAI tahap lanjutan: Dockerfile scratch multi-arch + Alpine debug, compose 2 service, LICENSE MIT, contoh `.rsc` tanpa secret. Build image pertama via CI menunggu run workflow |
| CI workflow | [x] Ada di `main` (commit `74a1c91`); run build pertama menunggu trigger, lalu tag `v1.0.0` untuk build GHCR pertama |

## Audit fresh clone 2026-12-26 (v0.4.0) — temuan dan perbaikan

1. **Build fresh clone gagal lagi**: method `NodaraService.demoSnapshotData`
   dobel (`nodara_engine.go` vs `nodara_demo.go`, sisa commit demo). Salinan di
   ujung engine dihapus; `go build ./...` fresh clone kini lulus.
2. **Bug keamanan CSRF**: `csrfOK` tidak pernah membandingkan token yang
   dikirim — setiap nilai `_csrf` asing non-kosong lolos karena yang
   dibandingkan hanya hash turunan token session vs hash tersimpan (selalu
   sama). Kini hash SHA-256 token dikirim dibandingkan hash tersimpan di
   session, constant-time (kontrak 16.4). Ditemukan oleh regresi baru
   `TestCSRFTokenSalahDitolak`.
3. **Ambang Rx walk OLT tidak konsisten**: walk membaca env langsung walau
   engine sudah settings-first. `rxThresholds` (settings menang, fallback env)
   kini dipakai di `applyWalk` — checklist "ambang settings menggeser env
   sesudah diubah" terpenuhi di kedua jalur (`TestAmbangRxSettingsMenggeserEnv`).

## Rekonsiliasi checklist Bab 18 (2026-12-26, v0.4.0)

Dokumen rencana (397 KB) tidak diubah langsung lewat integrasi chat karena
batas ukuran API file; daftar tick presisi per item berikut adalah acuan
resmi rekonsiliasinya (aturan Bab 22: catatan dulu di dokumen status).

### 18.1 Unit test domain — kini [x]

- Periode dan tempo §12.3 + kabisat/Februari/anchor akhir bulan:
  `TestMarkPaidTabelKontrak12`, `TestMarkPaidRebaseTelatLewatTenggang`,
  `TestAddPeriodInclusiveFebruariKabisat`, `TestAddPeriodInclusive30Januari`.
- markPaid garansi monoton + isolir skip garansi + paid_until kosong tidak
  auto-isolir: `TestIsolirSkipGaransiAktif`,
  `TestIsolirPaidUntilKosongTidakAutoIsolir`,
  `TestIsolirLewatTenggangTanpaGaransiTerisolir` (retry_queue terisi).
- Alokasi saldo §12.4 semua kasus: `TestAlokasiSaldoBayarKurangJadiSaldo`,
  `TestAlokasiSaldoBayarPas`, `TestAlokasiSaldo12PeriodeMaksimal`,
  `TestAlokasiSaldoLebihDari12PeriodeSisaSaldo` (+ D7/D8 lama).
- Kode tetap assign terkecil/tabrakan/karantina/order acak: D1-D5 (lama).
- Password captive/voucher tanpa 0O1lI dari crypto/rand:
  `TestVoucherPasswordTanpaKarakterAmbigu`, `TestValidasiUsernameVoucherTanpaAmbigu`.
- Rate limit, CSRF, session expire, captive token HMAC salah/expired:
  `TestRateLimitLoginSalah`, `TestCSRFTokenSalahDitolak`,
  `TestSessionKedaluwarsaDitolakDanDibersihkan`, `TestCaptiveTokenAlurDanPenolakan`.
- Masking simulator/API tester, whitelist path, URL absolut ditolak, redirect
  ditolak: `TestSimulatorValidation`, `TestSimulatorMismatch`,
  `TestAPITesterGuards`, `TestAPITesterURLAbsolutDitolak` (redirect ditolak di
  transport `CheckRedirect`).
- Rupiah/tanggal/CSV header + formula injection: `TestRupiah`,
  `TestTanggalIndonesia`, `TestCSVCellFormulaInjection`.
- AES-256-GCM roundtrip/nonce beda/format rusak: `TestEncryptDecryptRoundTrip`,
  `TestEncryptNonceBeda`.
- Signature provider: fixture lulus, salah ditolak, desimal ditolak:
  `TestWebhookSignatureLimaProvider`, `TestWebhookSignatureSalahDitolak`.
- Peringatan BurstCalc semua kode §12.9 + snippet missing_fields:
  `TestWarningsSemuaKode`, `TestSnippetMissingFields`.
- Klasifikasi ingress §12.10 + HSTS per-ingress: `TestZeroTierClassify`,
  `TestZeroTierGuard`, `TestRouteTerlarangZeroTierTambahan`, `TestHSTSPeringress`.
- Mesin status tabel kasus (eligible 0 abu, 1/10 kuning, burst serentak vs
  bertahap, seri kepastian): `TestHitungStatusEligibleNolAbu`,
  `TestHitungStatusSatuDariSepuluhKuning`, `TestHitungStatusBurstSerentakDanBertahap`,
  `TestCertaintySeriiDugaan` (+ D19/D20/D21 lama).
- Denominator SQL-level: `TestDenominatorAturanEligible` (isolir keluar,
  garansi tetap eligible, secret disable, hilang 2 sinkron, ikut_hitung=0,
  belum ter-assign ODP).
- Kepastian ONU termasuk seri: `TestCertaintyONU`, `TestCertaintySeriiDugaan`.
- Korelasi MAC dobel + 1 customer 1 ONU: `TestOLTKorelasiMAC`,
  `TestOLTKorelasiMACDobelDanSatuCustomerSatuONU`.
- Profil SNMP label jujur + custom_oid ditolak: `TestProfilSNMPLabelJujur`,
  `TestOLTValidateCustomOID`.

### 18.1 — kini [x] sebagian (sisa dicatat)

- Keadaan Rx: osilasi tidak banjir + event lemah 1x terbukti (`TestOLTWalkDiff`);
  ambang settings menggeser env terbukti (`TestAmbangRxSettingsMenggeserEnv`);
  siklus penuh normal→weak→los→normal tepat 2 event tersisa smoke.
- Parser REST: boolean/uptime/username kosong dilewati terbukti
  (`TestParseBool`, `TestParseUptime`, `TestRESTSessionsOK`); sesi ganda
  dihitung 2, service bukan pppoe disaring, comment secret tidak tampil ke
  viewer tersisa smoke/poller fake REST.
- Waris wilayah: jarak 300 m terbukti (`TestHaversine`); geocode 1x, koreksi
  manual, geocoder gagal tersisa smoke (butuh geocoder).

### 18.2 Integration test — kini [x]

- Migrate 2x idempotent di database kosong dan berisi data:
  `TestMigrateIdempotentDenganData`.
- Invoice 2 bulan + claim tidak mengubah tempo + konfirmasi maju 1x:
  `TestD6ClaimAlur`, `TestPosterInvoiceQRtetap`, `TestMarkPaidIdempotent`.
- Double-pay prepaid / mismatch unmatched / harga berubah kode tetap sama:
  `TestDoublePayPrepaid`, `TestWebhookMismatchTidakLunas`, `TestD3HargaBerubah`.
- Webhook dobel 1 voucher: `TestOrderPayFlowHotspot` (D10).
- Worker `!trap` backoff + sukses setelah router hidup: `TestTrapError` +
  worker retry (fake rosapi).
- Cron 2 pemicu tidak dobel + job_state: `TestCronDuaPemicuTidakDobel`.
- Backup direstore ke database baru utuh: `TestBackupDirestoreKeDatabaseBaru`.
- Flag Modul 6/7 OFF 403 + production guard menolak kombinasi ilegal:
  `TestNodaraFlagOff403` + guard + smoke CLI (demo+reboot ditolak boot).
- Route 127 terdaftar + role: lama (D28/D37).
- Log test di-grep: 0 kecocokan fixture secret (gateway, session, community,
  password backup, signature lisensi) — grep output `go test ./...` 2026-12-26.
- Preset BurstCalc seed/dup/builtin/batas: `TestBurstPresets`,
  `TestBurstPresetBatasPengguna`.
- Simpan rate ke paket: `TestBurstSavePackageRate`.
- Apply fake RouterOS + read-back + konflik + idempotent:
  `TestBurstApplySucceeds`, `TestBurstApplyIdempotent`,
  `TestBurstApplyCRIDConflict`, `TestBurstApplyResultIDMismatch`,
  `TestBurstApplyConflictPreviousChanged`.
- Restore nilai sama/409/kosong: `TestBurstRestoreEmpty` +
  `TestBurstApplyConflictPreviousChanged`.
- Flag apply OFF 403 untuk apply/restore, kalkulator jalan: `TestFlagApplyOFF403`.
- Ingress ZeroTier sintetis: `TestZeroTierGuard`, `TestRouteTerlarangZeroTierTambahan`.
- SSE hub delta + batas: `TestSSEHubDeltaDanBatas`.
- Demo non-produksi tanpa menulis DB: `TestDemoSnapshotTidakMenulisDatabase`.
- Reboot ONU flag OFF 403 / konfirmasi salah / audit: `TestOLTRebootONUBerflag`.
- Retensi backup + jadwal: `TestBackupRetensi`, `TestBackupScheduleGlob`.

### 18.2 — kini [x] sebagian (sisa dicatat)

- SQLite terkunci proses lain: butuh proses kedua nyata — smoke.
- Poller fake REST episode penuh (diff online/offline, sync_putus/pulih 1x,
  secret hilang/kembali): klien REST + episode OLT terbukti; episode poller
  presence tersisa smoke.
- SNMP fake agent: walk diff penuh terbukti (`TestOLTWalkDiff`); scan/deepscan/
  diag terbatas waktu/OID + rate limit handler tersisa smoke.
- Backup router fake FTP (hash cocok, file remote bersih): butuh FTP server
  fake — smoke; retensi + jadwal terbukti.
- Import CSV export formula netral: `csvCell` teruji; export titik penuh smoke.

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
  qris, rosapi, support, store.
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
  - v0.4.0: 45+ test kontrak tambahan (daftar lengkap di bagian rekonsiliasi
    checklist Bab 18 di atas).
- Test perangkat nyata yang dicatat **MENUNGGU PERANGKAT**: spike RouterOS API
  lab, spike REST `nodara-read` (termasuk tolak tulis), OLT SNMP walk fixture,
  QRIS ter-scan 2 aplikasi, restore drill, spike ZeroTier §17.8.6, ukur size/RAM.

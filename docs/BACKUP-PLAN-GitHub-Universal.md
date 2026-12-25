# Backup Plan — Push Proyek Koding ke GitHub (Universal)

> **Status dokumen: SUDAH TERISI untuk proyek Billas Go v1.0 — repo `Billas-Nodara-NMS`.**
> Diperbarui 25-26 Desember 2026 (setelah tahap lanjutan). Seluruh 8 commit sequence
> selesai; workflow CI sudah di `main` (`74a1c91`); file test lengkap (`e32ee21`).
> Bagian 0, misi lanjutan, status implementasi, plan terpilih, dan checklist
> diisi dengan data proyek nyata. PLAN A-D dipertahankan sebagai fallback pemulihan.
>
> Dokumen sumber kebenaran proyek: `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md`
> (rev 1.5, 4.436 baris — 24 bab + Lampiran A-E), tersimpan di `docs/` repo.
> Status per fase: `docs/STATUS-IMPLEMENTASI.md` (potongan Bab 22, tercentang).

## 0. Data proyek — sudah diisi

| Data | Nilai |
| --- | --- |
| Owner GitHub | `Randy122-reso` |
| Nama repo | `Billas-Nodara-NMS` |
| URL repo | https://github.com/Randy122-reso/Billas-Nodara-NMS |
| Branch target | `main` (satu-satunya branch, tidak dilindungi) |
| Kondisi repo saat ini | **Tahap 1 + tahap lanjutan selesai + file test lengkap** — commit terakhir `e32ee21` "test: lengkapi file test yang belum ter-push". Fresh clone 26 Des (Go 1.26.0): `go build` OK, `go vet` OK, `go test ./...` lulus semua (burst, domain, httpapi, monitoring, qris, rosapi, support) |
| Module Go | `github.com/Randy122-reso/Billas-Nodara-NMS` |
| Bahasa/stack | Go 1.26 (dipin go.mod), SQLite WAL 1 file `/data/billas.db` (modernc pure Go), `net/http` stdlib, `html/template` + embed, 1 binary `billas`, 2 container produksi (app + cloudflared), gosnmp untuk OLT |
| Isi repo sekarang | Root: `.env.example`, `.gitattributes`, `.gitignore`, `CHANGELOG.md`, `LICENSE`, `README.md`, `go.mod`, `go.sum`, `docker-compose.yml`, `cmd/billas/`, `internal/` (12 paket: config, store, session, qris, domain, httpapi, web, support, rosapi, burst, monitoring + nodara di domain), `docker/` (Dockerfile + .alpine), `deploy/mikrotik/` (2 .rsc), `.github/workflows/build-push.yml`, `docs/` (3 dokumen) |
| Status tes proyek | `go test ./...` lulus semua — kini termasuk `internal/burst` dan `internal/monitoring`. Spike perangkat nyata (RouterOS API lab, REST `nodara-read`, OLT SNMP walk, QRIS ter-scan 2 aplikasi, restore drill, ZeroTier §17.8.6): **MENUNGGU PERANGKAT** |

## MISI LANJUTAN — instruksi master dari pemilik proyek (25 Desember 2026)

Perintah pemilik: *"lanjutkan kerjakan perencanaan proyek
`Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md`, analisa dalam-dalam dokumen tersebut,
semampunya buat full script pada tahap lanjutannya; apa bila rancangan hampir telah
selesai atau terpenuhi, centang bagian yang sudah selesai pada dokumen perencanaan;
jika ada yang belum selesai, lanjutkan bagian yang belum dan test hingga benar-benar
selesai; kalau memang selesai, berhenti men-test dan memeriksa kode, dan update file
README.md, CHANGELOG.md, serta file relevan untuk repo ini."*

### Hasil eksekusi (SELESAI — 8 commit sequence, 2026-12-25)

1. [x] `feat: entrypoint cmd/billas + rosapi klien RouterOS API binary + eksekutor perangkat retry_queue` — 13 subcommand Bab 9; rosapi encode/login/print/TLS-fingerprint + 11 test; eksekutor hotspot/PPPoE/Burst + CheckBurstTLS; worker terhubung.
2. [x] `feat: Modul 9 BurstCalc` — internal/burst (emas D13, kanonik D14, ResultID, 7 snippet), preset idempoten, apply mutex+CRID+409 D15, restore D16, queue 6 field D17, drift, 12 route + UI.
3. [x] `feat: Modul 6 Webhook Simulator + Modul 7 Gateway API Tester (default OFF)` — pipeline sama sign/bypass, SSRF-safe whitelist, 6 test.
4. [x] `feat: Modul 10 ZeroTier guard ingress (default OFF)` — D18 flag OFF 403, member luar allowlist 403, cookie `_zt`.
5-6. [x] `feat: Modul 11 Nodara-NMS` — REST read-only 8 MiB, SNMP gosnmp 7 profil jujur, FTP pasif, mesin status D19-21/D31/D32, poller diff+belum termap+sinkron secret, outbox dedup+cooldown D29+retry, 7 route + SSE, cron nodara_cleanup, 2 .rsc.
7. [x] `build:` Dockerfile scratch + Alpine, compose 2 service, LICENSE MIT, 2 .rsc. Workflow CI sudah di `main` (`.github/workflows/build-push.yml`, commit `74a1c91` — ditambahkan pemilik via web).
8. [x] `docs:` README v1.0, CHANGELOG 0.2.0, STATUS-IMPLEMENTASI tercentang per fase (Bab 22 record).

### Pekerjaan tersisa (menunggu perangkat / fase pengerasan Bab 19)

- Spike perangkat nyata: RouterOS API lab, REST `nodara-read` (tolak tulis), OLT SNMP
  walk fixture (label profil jadi "terverifikasi"), QRIS ter-scan 2 aplikasi, restore
  drill, ZeroTier spike §17.8.6.
- Fase pengerasan Modul 11: peta Leaflet vendor, telemetri counter penuh, walk ONU
  penuh + korelasi MAC, eksekusi backup router, aktivasi lisensi.
- Tag `v1.0.0` untuk build GHCR pertama (workflow CI sudah terpasang di `main`).

### Aturan kerja yang tidak boleh dilanggar (dari dokumen rencana)

- Kode yang menyimpang diam-diam dari dokumen adalah bug, walaupun kodenya jalan.
- Push ke `main` per lapisan, tanpa force push; riwayat tidak boleh hilang.
- Tidak pernah commit rahasia (`.env`, token, password, kunci API, dump database).
- Fitur berbahaya tetap default OFF: Modul 6, Modul 7, `FEATURE_BURSTCALC_APPLY`,
  `FEATURE_ZEROTIER_REMOTE`, reboot ONU, backup router, lisensi, notification listener.
- Monitoring tidak pernah mengubah uang; tulisan perangkat hanya reboot ONU dan
  backup RouterOS, keduanya berflag OFF dan teraudit.
- Jika pemilik tidak menjawab pertanyaan, ambil keputusan wajar berdasarkan dokumen
  rencana rev 1.5 dan catat keputusan itu di jawaban.

## Status rencana vs implementasi (25 Desember 2026 — setelah tahap lanjutan)

| Bagian rencana (fase Bab 19) | Status | Bukti / keterangan |
|---|---|---|
| Dokumen rencana rev 1.5 | [x] Selesai | 4.436 baris; di `docs/` repo |
| Fase 1-2 Inti uang | [x] Selesai tahap 1 | test Lampiran B + D1-D8 lulus |
| Fase 3 Gateway + webhook | [x] Selesai tahap 1 | 4 provider, idempotency, mismatch tidak auto-lunas |
| Fase 4 `rosapi` + worker perangkat | [x] Selesai tahap lanjutan | rosapi + eksekutor + worker; 11 test rosapi |
| Fase 5 Hotspot + captive | [x] Selesai tahap 1 | password sekali tampil |
| Fase 6 Admin + analytics + backup | [x] Selesai tahap 1 | 19 halaman SSR + CSV |
| Fase 9 Modul 6 Simulator | [x] Selesai tahap lanjutan | default OFF, 6 test |
| Fase 10 Modul 7 API Tester | [x] Selesai tahap lanjutan | default OFF, SSRF-safe |
| Fase 11 Modul 9 BurstCalc | [x] Selesai tahap lanjutan | D13-D17 lulus, 12 route |
| Fase 12 Modul 10 ZeroTier | [x] Selesai tahap lanjutan (kode) | D18 lulus; spike: menunggu perangkat |
| Fase 13-19 Modul 11 Monitoring | [x] Selesai tahap lanjutan (inti) | presence/status/event/outbox/HTTP/SSE/cron; peta+telemetri penuh+walk ONU+backup+lisensi: fase pengerasan; spike: menunggu perangkat |
| Fase 7 Integration test | [x] Sebagian terbukti | fresh clone lulus semua (kini termasuk burst + monitoring); smoke staging menunggu perangkat |
| Fase 8 Smoke lapangan + restore drill | [ ] Menunggu perangkat | butuh perangkat + sandbox provider nyata |
| Image & deploy | [x] Selesai tahap lanjutan | Dockerfile/Alpine/compose/LICENSE/2 .rsc |
| CI workflow | [x] Ada di main | commit `74a1c91` (tambah manual via web); run build pertama menunggu trigger |

## 1. File backup (status nyata)

| File | Isi | Status |
| --- | --- | --- |
| `Billas-Go-full-source.zip` | Seluruh file proyek: `cmd/`, `internal/` (12 paket), `docker/`, `deploy/`, `.github/`, `docs/`, `LICENSE`, 12 file test | Dibuat ulang 26 Desember 2026 dari `main` `e32ee21` + dokumen rencana terconteng |
| `docs/STATUS-IMPLEMENTASI.md` | Bab 22 tercentang + bukti test | Ada di repo |
| `BACKUP-PLAN-GitHub-Universal.md` | Dokumen ini | Ada di repo |
| `build-push.yml` | Workflow CI | SUDAH di repo `.github/workflows/build-push.yml` (commit `74a1c91`); salinan masih ada di download sesi chat |
| `PROMPT-LANJUTAN-Universal.txt` | Prompt sesi baru | Belum diedit — menunggu permintaan pemilik |

## PLAN yang dipilih — push langsung via integrasi GitHub

Selesai untuk seluruh 8 commit (+ kelengkapan test `e32ee21`). Push berikutnya (fase
pengerasan/spike) tetap per lapisan, tanpa force push, di atas commit terakhir `main`.

## PLAN A — Push otomatis via token PAT (fallback, template universal)

Dipakai hanya jika integrasi GitHub sesi tidak tersedia:

1. GitHub → Settings → Developer settings → Personal access tokens → Fine-grained
   → Generate new token; nama `Billas-Nodara-NMS-push`, Expiration 7 hari.
2. Repository access: Only select repositories → hanya `Billas-Nodara-NMS`.
3. Permissions: Contents = Read and write (+ Workflows bila perlu push CI).
4. Tempel token di chat; assistant menjalankan `bash /home/z/my-project/scripts/push_billas.sh <token>`.
5. Push aman: fetch + rebase di atas commit terakhir `main`; dilarang force push.
6. Setelah sukses, langsung **revoke token**.

## PLAN B — Upload manual via web GitHub (tanpa token)

1. Unduh ZIP source dari folder download chat ini, ekstrak di PC.
2. Buka repo di browser → Add file → Upload files, seret isi folder (struktur
   otomatis dipertahankan). File yang sudah ada tidak bisa diunggah duplikatnya.
3. Commit langsung ke `main`. Batas praktis ±100 file per seret.

## PLAN C — Jika sesi terputus

1. Buka chat baru.
2. Sebut: "lanjutkan misi di `docs/BACKUP-PLAN-GitHub-Universal.md` repo
   Randy122-reso/Billas-Nodara-NMS".
3. Assistant membaca ulang repo + `docs/STATUS-IMPLEMENTASI.md` (Bab 22 tercentang)
   dan melanjutkan dari pekerjaan tersisa (fase pengerasan/spike perangkat).

## PLAN D — Push dari PC sendiri

```bash
git clone https://github.com/Randy122-reso/Billas-Nodara-NMS.git
cd Billas-Nodara-NMS
# salin file baru/perubahan (mis. .github/workflows/build-push.yml) ke sini, lalu:
git add .
git commit -m "ci: workflow build-push GHCR multi-arch (Bab 9)"
git push origin main
```

Autentikasi: token PAT (bukan password akun), atau `gh auth login`.

## Checklist keamanan & kebersihan repo (diperbarui 26 Desember 2026)

- [x] Tidak ada file rahasia ter-upload — hanya `.env.example` (Bab 10, tanpa nilai nyata); `.env` tidak pernah masuk repo
- [x] `.gitignore` ada di root
- [x] `README.md` lengkap: quickstart, flag, deploy, SOP BRImerchant, aktivasi Nodara
- [x] `CHANGELOG.md` 0.1.0 + 0.2.0
- [x] `LICENSE` MIT
- [x] Tidak ada token PAT dipakai/disimpan — push lewat integrasi GitHub sesi
- [x] Contoh `.rsc` tanpa secret produksi (`deploy/mikrotik/`)
- [x] CI workflow ada di `main` (`.github/workflows/build-push.yml`, commit `74a1c91`, tambah manual via web)
- [ ] Tag `v1.0.0` setelah CI terpasang → build GHCR pertama

## Checklist cepat eksekusi (diperbarui 26 Desember 2026)

| Langkah | Status |
| --- | --- |
| Tes proyek lulus | [x] fresh clone `go build/vet/test ./...` lulus semua (kini termasuk burst + monitoring) |
| `PROMPT-LANJUTAN-Universal.txt` sudah dibuat | [ ] menunggu permintaan pemilik di chat terakhir |
| Repo target ada dan kondisinya diketahui | [x] `main` @ `e32ee21` — tahap 1 + tahap lanjutan + kelengkapan test |
| Plan dipilih (A / B / C / D) | [x] push via integrasi GitHub sesi |
| Push/upload sukses | [x] tahap 1 + tahap lanjutan + docs + file test ter-push |
| Token dihapus (khusus plan A) | [x] tidak ada token PAT dipakai/disimpan |
| Repo terverifikasi | [x] via API + fresh clone build/vet/test lulus, 26 Desember 2026 |

## Catatan penting

- Token PAT (bila diperlukan untuk PLAN A) hanya dipakai sesi itu; jangan disimpan.
- Jangan commit rahasia (`.env`, token, password, kunci API, dump database).
- Semua file output tetap disimpan di `/home/z/my-project/download/` agar tidak hilang.
- Urutan kerja Bab 19: yang tersisa kini hanya fase pengerasan Modul 11 dan spike
  perangkat nyata; jangan kompres test algoritma uang, fixture signature provider,
  smoke lapangan, dan restore drill.

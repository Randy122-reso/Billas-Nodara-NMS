# Backup Plan — Push Proyek Koding ke GitHub (Universal)

> **Status dokumen: SUDAH TERISI untuk proyek Billas Go v1.0 — repo `Billas-Nodara-NMS`.**
> Diperbarui 25 Desember 2026. Bagian 0, misi lanjutan, status implementasi, daftar file
> backup, plan terpilih, dan checklist sudah diisi dengan data proyek nyata (bukan lagi
> template kosong). Bagian PLAN A-D dipertahankan sebagai referensi universal dan fallback
> pemulihan jika sesi terputus.
>
> Dokumen sumber kebenaran proyek: `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md`
> (rev 1.5 Revisi Sinkronisasi Kontrak Monitoring Terpadu Nodara-NMS, 25 Desember 2026,
> 4.436 baris — 24 bab + Lampiran A-E). Versi resmi tersimpan di repo:
> `docs/Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md`.

## 0. Data proyek — sudah diisi

| Data | Nilai |
| --- | --- |
| Owner GitHub | `Randy122-reso` |
| Nama repo | `Billas-Nodara-NMS` |
| URL repo | https://github.com/Randy122-reso/Billas-Nodara-NMS |
| Branch target | `main` (satu-satunya branch, tidak dilindungi) |
| Kondisi repo saat ini | **Sudah berisi kode** — implementasi tahap 1 (fase 1-6 timeline Bab 19) selesai 25 Desember 2026; 19 commit (18 commit kerja + initial); commit terakhir `019f00ae` "feat: add Billas billing and QRIS foundation" |
| Module Go | `github.com/Randy122-reso/Billas-Nodara-NMS` (catatan penyimpangan tercatat di `docs/STATUS-IMPLEMENTASI.md`: dokumen menyebut `billas-go`, repo kerja yang tersedia adalah `Billas-Nodara-NMS`) |
| Bahasa/stack | Go (versi dipin `go.mod`), SQLite 1 file WAL di `/data/billas.db` (driver pure Go), `net/http` stdlib tanpa framework, `html/template` + `embed.FS`, 1 binary `billas`, 2 container produksi (app + cloudflared) |
| Isi repo sekarang | Root: `.env.example`, `.gitattributes`, `.gitignore`, `CHANGELOG.md`, `README.md`, `go.mod`, `go.sum`, `docs/` (3 dokumen), `internal/` (8 paket: `config`, `store`, `session`, `qris`, `domain`, `httpapi`, `web`, `support`) |
| Jumlah file & commit siap push | Repo sudah sinkron dengan hasil tahap 1. Commit berikutnya = hasil tahap lanjutan (misinya di bawah), di-push per lapisan ke `main` |
| Status tes proyek | `go test ./...` lulus untuk tahap 1: Lampiran B (QRIS TLV), Lampiran D1-D8 (domain uang), integrasi HTTP (login/CSRF, order-webhook-voucher idempotent, signature salah 401, mismatch tidak melunasi, 404 data pelanggan lain, rate limit 429). Test perangkat nyata (spike MikroTik, OLT SNMP, QRIS ter-scan lapangan) belum, sesuai jadwal fase berikutnya |

Cara cepat memeriksa kondisi repo: buka `github.com/Randy122-reso/Billas-Nodara-NMS` di
browser, atau lewat integrasi GitHub sesi ini (list commit + list isi folder). Repo jauh
melampaui tahap "framing" — push berikutnya wajib menambah commit di atas `main`, bukan
menimpa (dilarang force push).

## MISI LANJUTAN — instruksi master dari pemilik proyek (25 Desember 2026)

Perintah pemilik: *"lanjutkan kerjakan perencanaan proyek
`Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md`, analisa dalam-dalam dokumen tersebut,
semampunya buat full script pada tahap lanjutannya; apa bila rancangan hampir telah
selesai atau terpenuhi, centang bagian yang sudah selesai pada dokumen perencanaan;
jika ada yang belum selesai, lanjutkan bagian yang belum dan test hingga benar-benar
selesai; kalau memang selesai, berhenti men-test dan memeriksa kode, dan update file
README.md, CHANGELOG.md, serta file relevan untuk repo ini."*

Diturunkan menjadi tugas terurut:

1. **Analisa dalam-dalam dokumen rencana rev 1.5** sebelum menulis kode: Bab 19 (timeline
   fase 0-19), Bab 11 (DDL 39 tabel), Bab 12 (kontrak service, khususnya §12.9 BurstCalc
   dan §12.11 Monitoring), Bab 13 (127 method-route), Bab 16 (keamanan), Lampiran A-E.
2. **Buat full script per fase tahap lanjutan** (bukan potongan), urutan ketergantungan
   Bab 19: fase 4 (`internal/rosapi` + eksekutor perangkat `retry_queue`) → fase 11
   (Modul 9 BurstCalc) → fase 9-10 (Modul 6 simulator, Modul 7 API tester) → fase 12
   (Modul 10 ZeroTier guard, default OFF) → fase 13-19 (Modul 11 Monitoring Nodara-NMS:
   presence REST, status ODP, peta, notifikasi, telemetri, SNMP OLT/ONU, backup router,
   lisensi) → image, deploy, dan CI.
3. **Centang bagian yang sudah selesai** pada dokumen perencanaan: perbarui Bab 22 dokumen
   dan `docs/STATUS-IMPLEMENTASI.md` setiap satu fase selesai (aturan Bab 22: penyimpangan
   dicatat di dokumen lebih dulu, kode mengikuti dokumen).
4. **Lanjutkan bagian yang belum selesai dan test hingga benar-benar selesai**: `go test ./...`
   plus test baru per fitur mengikuti Bab 18 (unit, integrasi, smoke), bukti lulus dicatat.
   Test yang butuh perangkat nyata (spike router/OLT, QRIS ter-scan 2 aplikasi, restore
   drill) dicatat statusnya sebagai "menunggu perangkat", bukan dinyatakan lulus.
5. **Kalau memang selesai, berhenti men-test dan memeriksa kode**, lalu update `README.md`,
   `CHANGELOG.md`, dan file relevan lain (`docs/STATUS-IMPLEMENTASI.md`, `.env.example`
   bila env berubah, dokumen deploy). Kriteria selesai mengikuti Bab 20 (Definition of
   Done) dan Lampiran C (Checklist Rilis Pertama).
6. **`PROMPT-LANJUTAN-Universal.txt` dibiarkan dulu** — hanya diedit saat pemilik
   memintanya di chat terakhir, sesuai instruksi eksplisit.

### Aturan kerja yang tidak boleh dilanggar (dari dokumen rencana)

- Kode yang menyimpang diam-diam dari dokumen adalah bug, walaupun kodenya jalan.
  Ubah dokumen dulu dengan alasan, baru kode mengikuti.
- Push ke `main` per lapisan, tanpa force push; riwayat 19 commit yang ada tidak boleh hilang.
- Tidak pernah commit rahasia (`.env`, token, password, kunci API, dump database).
- Fitur berbahaya tetap default OFF: Modul 6, Modul 7, apply BurstCalc
  (`FEATURE_BURSTCALC_APPLY`), ZeroTier (`FEATURE_ZEROTIER_REMOTE`), reboot ONU,
  backup router, lisensi, notification listener.
- Monitoring tidak pernah mengubah uang; tulisan ke perangkat hanya reboot ONU dan
  backup RouterOS, keduanya berflag OFF dan teraudit.
- Jika pemilik tidak menjawab pertanyaan, ambil keputusan wajar berdasarkan dokumen
  rencana rev 1.5 dan catat keputusan itu di jawaban.

## Status rencana vs implementasi (analisa 25 Desember 2026)

Sumber: `docs/STATUS-IMPLEMENTASI.md`, Bab 19 + Bab 22 dokumen rencana, dan pemeriksaan
langsung isi repo (root, `internal/`, `docs/`, riwayat commit).

| Bagian rencana (fase Bab 19) | Status | Bukti / keterangan |
|---|---|---|
| Dokumen rencana rev 1.5 | [x] Selesai | 4.436 baris; tersimpan di `docs/` repo |
| Fase 1 Skeleton: config, store DDL 39 tabel, migrate idempotent + seed, session + CSRF, HTTP | [x] Selesai tahap 1 | `internal/config`, `internal/store`, `internal/session`, `internal/httpapi` |
| Fase 2 Inti uang: customer, paket, invoice, Modul 8 lengkap, poster, algoritma §12.3-§12.6 | [x] Selesai tahap 1 | `internal/domain`, `internal/qris`; test Lampiran B + D1-D8 lulus |
| Fase 3 Gateway dinamis, webhook pipeline, akun persisten, QRIS unik + garansi | [x] Selesai tahap 1 | Tripay/Midtrans/Xendit/Duitku, idempotency, mismatch tidak auto-lunas |
| Fase 5 Hotspot voucher tempo kalender + captive portal RTRWNET | [x] Selesai tahap 1 | password sekali tampil dijaga `password_shown_at` |
| Fase 6 Admin, analytics CSV, settings, audit, backup | [x] Selesai tahap 1 | UI SSR subset 19 halaman + poster §15.3, backup `VACUUM INTO` |
| Fase 4 `rosapi` + worker perangkat + cron isolir | [ ] Belum | Job jenis perangkat dijawab error jelas sampai `internal/rosapi` tersedia |
| Fase 7 Integration test penuh + smoke staging | [ ] Sebagian | Integrasi HTTP subset lulus; penuh menunggu fase 4 |
| Fase 8 Smoke lapangan, restore drill, deploy pertama | [ ] Belum | Butuh perangkat dan sandbox provider nyata |
| Fase 9 Modul 6 Webhook Simulator | [ ] Belum | Route terdaftar, 403 saat flag OFF |
| Fase 10 Modul 7 Gateway API Tester | [ ] Belum | Route terdaftar, 403 saat flag OFF |
| Fase 11 Modul 9 BurstCalc terpadu | [ ] Belum | Route `POST /admin/packages/{id}/burst` dan check menjawab 501 |
| Fase 12 Modul 10 Remote ZeroTier (fitur test) | [ ] Belum | Default OFF, menunggu spike §17.8.6 di perangkat nyata |
| Fase 13-19 Modul 11 Monitoring Nodara-NMS | [ ] Belum | Kontrak tersinkron rev 1.5; belum implementasi; default ON tapi kolektor menunggu `nodara-read` dan OLT terdaftar |
| Image & deploy (Dockerfile, compose, GHCR, CI) | [ ] Belum | `docker/`, `deploy/`, `.github/workflows/` belum ada di repo |

**Gap terverifikasi di repo (per 25 Desember 2026):** entrypoint `cmd/billas/main.go`
(Bab 9 — binary `billas` dengan subcommand `serve|migrate|healthcheck|admin-create|...`)
belum terdeteksi di root repo, demikian pula `internal/rosapi/`, `internal/burst/`,
`internal/monitoring/`, `internal/gateway/`, `LICENSE`. Tugas pertama tahap lanjutan:
verifikasi dan lengkapi entrypoint sebelum fase 4, supaya binary dan subcommand CLI
(`cron-run`, `backup`, `qris-inspect`, dst.) bisa dibangun dan diuji utuh.

## 1. File backup (status nyata)

Semua file output tetap disimpan di `/home/z/my-project/download/` agar tidak hilang
walau sesi chat berakhir.

| File | Isi | Status |
| --- | --- | --- |
| `Billas-Go-full-source.zip` | Seluruh file proyek tahap 1, struktur folder utuh | Dibuat sesi sebelumnya (dirujuk `docs/STATUS-IMPLEMENTASI.md`); jika tidak ada di sesi berikutnya, buat ulang dari repo sebelum mulai tahap lanjutan |
| `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` | Dokumen rencana rev 1.5, sumber kebenaran | Ada — upload chat + `docs/` di repo |
| `docs/STATUS-IMPLEMENTASI.md` | Status implementasi Bab 22 + catatan penyimpangan + bukti test | Ada di repo |
| `BACKUP-PLAN-GitHub-Universal.md` | Dokumen ini | Ada — versi terisi penuh (file ini), juga di `docs/` repo |
| `PROMPT-LANJUTAN-Universal.txt` | Prompt siap tempel untuk sesi baru | Template ada di upload; **BELUM diedit** — menunggu permintaan pemilik di chat terakhir |
| `commit-1..N.json` | Payload commit untuk otomasi push | Tidak dipakai — push dilakukan langsung lewat integrasi GitHub |

## PLAN yang dipilih — push langsung via integrasi GitHub (setara PLAN A tanpa PAT manual)

1. Verifikasi kondisi repo sebelum menulis: branch `main`, commit terakhir, isi folder.
2. Commit per lapisan mengikuti struktur di bawah; pesan commit `feat:` / `fix:` /
   `docs:` konsisten dengan riwayat yang sudah ada.
3. Commit baru selalu ditambahkan di atas commit terakhir `main` (setara fetch + rebase);
   **dilarang force push**, riwayat tidak boleh hilang.
4. Setelah push: verifikasi via API (jumlah file, struktur folder, isi dokumen terbaru),
   lalu minta pemilik mengecek repo di browser.

Struktur commit untuk tahap lanjutan (urutan = urutan fase):

1. `feat: entrypoint cmd/billas + rosapi klien RouterOS API binary + eksekutor perangkat retry_queue`
2. `feat: Modul 9 BurstCalc — calc, preset, snippet, apply, restore, cek drift, journal`
3. `feat: Modul 6 Webhook Simulator + Modul 7 Gateway API Tester (default OFF)`
4. `feat: Modul 10 ZeroTier guard ingress (default OFF, fitur test)`
5. `feat: Modul 11 Nodara-NMS — presence REST, status ODP, peta, topologi, event`
6. `feat: Modul 11 — notifikasi outbox, telemetri API binary, SNMP OLT/ONU, backup router, lisensi`
7. `build: Dockerfile multi-arch, compose, deploy RouterOS remote-image + fallback tar, CI`
8. `docs: README, CHANGELOG, STATUS-IMPLEMENTASI tercentang per fase`

## PLAN A — Push otomatis via token PAT (fallback, template universal)

Dipakai hanya jika integrasi GitHub sesi tidak tersedia:

1. GitHub → foto profil → **Settings** → **Developer settings** → **Personal access
   tokens** → **Fine-grained tokens** → **Generate new token**
2. Nama token: `Billas-Nodara-NMS-push`, **Expiration: 7 hari**
3. **Repository access**: **Only select repositories** → hanya `Randy122-reso/Billas-Nodara-NMS`
4. **Permissions**: **Contents = Read and write**
5. Tempel token di chat; assistant menjalankan script push, misal
   `bash /home/z/my-project/scripts/push_billas.sh <token>`
6. Push aman: fetch + rebase di atas commit terakhir `main` — riwayat 19 commit tidak
   hilang; commit baru ditambahkan di atasnya. Dilarang force push.
7. Setelah push sukses, langsung **revoke token**.

## PLAN B — Upload manual via web GitHub (tanpa token)

1. Unduh `Billas-Go-full-source.zip` dari folder download chat ini
2. Ekstrak di PC (hasil: `internal/`, `cmd/`, `docker/`, `deploy/`, `docs/`, `.github/`)
3. Buka `github.com/Randy122-reso/Billas-Nodara-NMS`
4. **Add file → Upload files**, seret semua isi folder hasil ekstrak — struktur folder
   otomatis dipertahankan
5. Commit message: `feat: Billas Go v1.0 tahap lanjutan — kode, deploy, dan dokumen`
6. Commit langsung ke `main`
7. Catatan: file yang sudah ada di repo (`README.md`, `.gitattributes`, dst.) tidak bisa
   diunggah duplikatnya — hapus centang file itu, atau biarkan versi lama

Batas praktis upload web: sekitar 100 file per sekali seret; lebih banyak → unggah per
folder, atau pindah ke PLAN A / PLAN D.

## PLAN C — Jika sesi terputus

Semua data tetap aman di `/home/z/my-project/download/` dan di repo GitHub (sumber
kebenaran terbaru selalu repo).

1. Buka chat baru
2. Tempel isi `PROMPT-LANJUTAN-Universal.txt` (setelah diisi) atau cukup sebut:
   "lanjutkan misi di `docs/BACKUP-PLAN-GitHub-Universal.md` repo
   Randy122-reso/Billas-Nodara-NMS"
3. Assistant membaca ulang repo + dokumen rencana dan melanjutkan dari fase terakhir
   yang tercatat di Bab 22 / `docs/STATUS-IMPLEMENTASI.md`

## PLAN D — Push dari PC sendiri

```bash
# Repo sudah ada di GitHub, file tahap lanjutan masih terpisah di PC
git clone https://github.com/Randy122-reso/Billas-Nodara-NMS.git
cd Billas-Nodara-NMS
# salin file baru/perubahan ke dalam folder ini, lalu:
git add .
git commit -m "feat: Billas Go v1.0 tahap lanjutan — <fase>"
git push origin main
```

```bash
# Folder di PC sudah repo git
git remote add origin https://github.com/Randy122-reso/Billas-Nodara-NMS.git
git branch -M main
git push -u origin main
```

Autentikasi: token PAT (bukan password akun), atau `gh auth login`.

## Checklist keamanan & kebersihan repo (kondisi terverifikasi 25 Desember 2026)

- [x] Tidak ada file rahasia ter-upload — repo hanya memuat `.env.example` (Bab 10,
      tanpa nilai nyata); `.env` tidak pernah masuk repo; cek ulang sebelum tiap push
- [x] `.gitignore` ada di root (138 bytes)
- [x] `README.md` menjelaskan quickstart build/run + SOP BRImerchant — wajib diperbarui
      lagi saat tahap lanjutan selesai (misi poin 5)
- [x] `CHANGELOG.md` ada (0.1.0) — wajib diperbarui per tahap
- [ ] `LICENSE` belum ada — opsional; disarankan ditambahkan saat fase deploy
- [x] Tidak ada token PAT yang dipakai/disimpan — push lewat integrasi GitHub sesi
- [ ] CI workflow (`.github/workflows/build-push.yml` Bab 9) belum ada — bagian fase deploy

## Checklist cepat eksekusi (diperbarui 25 Desember 2026)

| Langkah | Status |
| --- | --- |
| File backup lengkap di folder download | [x] ZIP tahap 1 dibuat sesi sebelumnya; dokumen rencana + STATUS-IMPLEMENTASI ada di repo |
| Data proyek (owner/repo/branch) sudah diisi di bagian 0 | [x] 25 Desember 2026 |
| Tes proyek lulus semaksimal mungkin di lingkungan yang ada | [x] `go test ./...` tahap 1 ok; test perangkat nyata mengikuti fase masing-masing |
| `PROMPT-LANJUTAN-Universal.txt` sudah dibuat | [ ] menunggu permintaan pemilik di chat terakhir (template sudah ada, belum diedit) |
| Repo target ada dan kondisinya diketahui | [x] `Randy122-reso/Billas-Nodara-NMS`, `main`, 19 commit, tahap 1 selesai |
| Plan dipilih (A / B / C / D) | [x] push langsung via integrasi GitHub sesi ini (setara PLAN A tanpa PAT manual) |
| Push/upload sukses | [x] tahap 1 ter-push (commit terakhir `019f00ae`); tahap lanjutan menyusul sesuai misi |
| Token dihapus (khusus plan A) | [x] tidak ada token PAT dipakai/disimpan |
| Repo terverifikasi di browser | [x] struktur + jumlah file diverifikasi via API, 25 Desember 2026 |

## Catatan penting

- Token PAT (bila suatu saat diperlukan untuk fallback PLAN A) hanya dipakai untuk
  eksekusi push di sesi itu; jangan disimpan ke file, dokumen, atau riwayat apa pun.
- Jangan commit file rahasia (`.env`, token, password, kunci API). Cek dulu sebelum
  push; pastikan `.gitignore` ada.
- Semua file output tetap disimpan di folder `/home/z/my-project/download/` agar tidak
  hilang jika sesi terputus lagi.
- Jika pemilik tidak menjawab pertanyaan, ambil keputusan wajar sendiri berdasarkan
  dokumen rencana rev 1.5 dan catat keputusan itu di jawaban.
- Urutan kerja adalah urutan ketergantungan Bab 19, bukan saran: inti uang (sudah
  selesai) → rosapi → BurstCalc → Modul 6-7 → ZeroTier → Modul 11 → deploy. Yang tidak
  boleh dikompres: test algoritma uang, fixture signature provider, smoke lapangan dan
  restore drill.

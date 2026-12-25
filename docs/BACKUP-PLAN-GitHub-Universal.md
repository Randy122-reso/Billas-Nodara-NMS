# Backup Plan — Push Proyek Koding ke GitHub (Universal)

Dokumen ini berlaku untuk **repo GitHub apa pun** (bahasa pemrograman apa pun, ukuran berapa pun, repo kosong maupun yang sudah berisi kode).

Cara pakai: ganti semua teks di dalam tanda `<...>` dengan data proyek Anda, lalu ikuti salah satu PLAN di bawah. Isi bagian 0 dulu sebelum mulai.

## 0. Data proyek — SUDAH DIISI (Billas Go v1.0 tahap 1, 25 Desember 2026)

| Data | Nilai |
| --- | --- |
| Owner GitHub | `Randy122-reso` |
| Nama repo | `Billas-Nodara-NMS` (https://github.com/Randy122-reso/Billas-Nodara-NMS) |
| Branch target | `main` |
| Kondisi repo saat ini | kosong baru dibuat — hanya commit awal `README.md` + `.gitattributes` (commit head `ebe14e0`), push tidak menimpa pekerjaan apa pun |
| Jumlah file & commit siap push | ±84 file, 6 commit per lapisan: fondasi (config/store/qris/session) → domain uang → handler HTTP → UI SSR → cmd → docs |
| Status tes proyek | lulus semua unit + integrasi di lingkungan sandbox: `go test ./...` ok (qris Lampiran B, support, domain tabel §12.3 + Lampiran D1-D8, httpapi integrasi), build statis amd64 ±14 MB, smoke `migrate/healthcheck/admin-create/backup/serve` lulus. Test yang butuh perangkat nyata (RouterOS, OLT SNMP, QRIS scan 2 aplikasi) memang tahap berikutnya |

Cara cepat memeriksa kondisi repo: buka `github.com/Randy122-reso/Billas-Nodara-NMS` di browser. Repo dibuat 25 Desember 2026 dan awalnya hanya berisi `README.md` / `.gitattributes` — push di sesi ini menambahkan riwayat di atasnya (commit baru, tanpa force push).

## 1. File backup yang harus tersedia di folder download

Sebelum mulai, pastikan assistant sudah menyiapkan file-file ini untuk proyek Anda:

| File | Isi | Wajib? |
| --- | --- | --- |
| `Billas-Go-full-source.zip` | Seluruh file proyek siap upload, struktur folder utuh | Ya |
| Dokumen rencana/dokumentasi versi terbaru | Untuk dibaca langsung tanpa mengekstrak ZIP | Opsional |
| `PROMPT-LANJUTAN-Universal.txt` | Prompt siap tempel untuk melanjutkan pekerjaan di sesi/chat baru | Sangat disarankan |
| `commit-1..N.json` | Payload commit untuk otomasi push (tidak perlu dipakai manual) | Opsional |

Semua file tersimpan permanen di `/home/z/my-project/download/` dan tidak hilang walau sesi chat berakhir.

## PLAN A — Push otomatis via token PAT (paling cepat, < 1 menit)

1. GitHub → klik foto profil → **Settings** → **Developer settings** → **Personal access tokens** → **Fine-grained tokens** → **Generate new token**
2. Nama token: `billas-go-push`, **Expiration: 7 hari** (jangan lebih dari perlunya)
3. **Repository access**: **Only select repositories** → pilih **hanya** repo target
4. **Permissions**: **Contents = Read and write** (cukup untuk push kode; izin lain tidak perlu)
5. Tempel token di chat. Assistant menjalankan script push yang sudah disiapkan, misalnya `bash /home/z/my-project/scripts/push_billas.sh <token>`
6. Cara push yang aman: **fetch + rebase di atas commit terakhir repo Anda** — riwayat commit yang sudah ada (misal commit awal README) **tidak hilang**, commit baru ditambahkan di atasnya. Jika repo masih kosong, push membangun riwayat dari nol.
7. Setelah konfirmasi push berhasil, langsung **hapus/revoke token** di halaman token GitHub.

Struktur commit yang disarankan (pisahkan per lapisan agar riwayat rapi):

1. `feat: kode inti billing, qris Modul 8, dan domain uang` (modul/halaman/logika utama)
2. `feat: integrasi/klien eksternal` (API, driver, SDK pihak ketiga)
3. `feat: service layer & API` (handler, middleware, auth)
4. `feat: konfigurasi, server, routing, wiring`
5. `build: Dockerfile, Makefile, CI, script deploy`
6. `docs: README, Changelog, dokumen operasi & keamanan`

Jumlah file per commit menyesuaikan proyek; yang penting urutannya inti → integrasi → service → build → docs. Jika repo baru dibuat dan belum berisi apa-apa, semua file juga boleh di-push sebagai 1–2 commit saja — hasil akhirnya sama.

## PLAN B — Upload manual via web GitHub (tanpa token sama sekali)

1. Unduh `Billas-Go-full-source.zip` dari folder download chat ini
2. Ekstrak ZIP di PC (hasil: file + subfolder proyek, misalnya `src/`, `web/`, `deploy/`, `docs/`, `.github/`)
3. Buka `github.com/<owner>/<nama-repo>`. Jika repo belum ada: buat dulu lewat **New repository** — **jangan** centang "Add a README" agar repo kosong (menghindari konflik saat upload)
4. Klik **Add file → Upload files**
5. Masuk ke folder hasil ekstrak, tekan **Ctrl+A** (pilih semua isi, termasuk folder), lalu **seret** ke area upload GitHub — struktur folder otomatis dipertahankan
6. Commit message disarankan: `feat: Billas Go v1.0 tahap 1 — kode lengkap, UI SSR, dan dokumen`
7. Klik **Commit changes** (commit langsung ke branch target, biasanya `main`)
8. Catatan: file yang sudah ada di repo (misalnya `README.md` atau `.gitattributes`) tidak bisa diunggah duplikatnya — hapus centang file itu saat upload, atau biarkan versi lama tetap dipakai

Hasil plan B: 1 commit (bukan banyak), isi tree sama persis.

Batas praktis upload web: sekitar 100 file per sekali seret. Kalau filenya lebih banyak, unggah per folder beberapa kali berturut-turut, atau pindah ke PLAN A / PLAN D.

## PLAN C — Jika sesi terputus sebelum push

Semua data tetap aman karena tersimpan permanen di `/home/z/my-project/download/`.

1. Buka chat baru
2. Tempel isi `PROMPT-LANJUTAN-Universal.txt`
3. Assistant membaca ulang file backup dan melanjutkan dari titik yang sama — tinggal eksekusi push

Karena itu, selalu minta assistant membuat `PROMPT-LANJUTAN-Universal.txt` **sebelum** mulai push, bukan sesudah.

## PLAN D — Push dari PC sendiri (jika file proyek sudah di komputer)

Pakai jika Anda lebih nyaman dengan terminal, atau repo terlalu besar untuk upload via web:

```bash
# Kasus 1: repo sudah ada di GitHub, file proyek masih terpisah
git clone https://github.com/<owner>/<nama-repo>.git
cd <nama-repo>
# salin semua file proyek ke dalam folder ini, lalu:
git add .
git commit -m "feat: <Nama Proyek> <versi> — kode lengkap"
git push origin main
```

```bash
# Kasus 2: folder di PC sudah menjadi repo git, tinggal dihubungkan ke GitHub
git remote add origin https://github.com/<owner>/<nama-repo>.git
git branch -M main
git push -u origin main
```

GitHub akan meminta autentikasi: gunakan token PAT (bukan password akun), atau login sekali lewat GitHub CLI (`gh auth login`).

## Checklist keamanan & kebersihan repo (berlaku untuk semua plan)

- Tidak ada file rahasia ter-upload: `.env`, token, password, kunci API, dump database — periksa isi folder sebelum push
- `.gitignore` sudah ada di root proyek
- `README.md` menjelaskan cara build dan menjalankan proyek
- `LICENSE` sudah ditentukan (opsional, tapi disarankan untuk repo publik)
- Token PAT sudah di-**revoke** setelah push selesai (khusus plan A)
- Repo dibuka dan dicek di browser: jumlah file, struktur folder, dan workflow CI hijau (jika ada)

## Checklist cepat eksekusi

| Langkah | Status |
| --- | --- |
| File backup lengkap di folder download | [x] kode sumber tahap 1, dokumen rencana rev 1.5, BACKUP-PLAN, docs/ di repo |
| Data proyek (owner/repo/branch) sudah diisi di bagian 0 | [x] 25 Desember 2026 |
| Tes proyek lulus semaksimal mungkin di lingkungan yang ada | [x] `go test ./...` ok, smoke CLI + HTTP ok |
| `PROMPT-LANJUTAN-Universal.txt` sudah dibuat | [ ] menunggu permintaan di chat terakhir (template sudah ada, BELUM diedit) |
| Repo target ada dan kondisinya diketahui | [x] Randy122-reso/Billas-Nodara-NMS, branch `main`, hanya commit awal |
| Plan dipilih (A / B / C / D) | [x] push langsung via integrasi GitHub sesi ini (setara plan A tanpa PAT manual) |
| Push/upload sukses | [x] commit per lapisan ke `main` |
| Token dihapus (khusus plan A) | [x] tidak ada token PAT yang dipakai/disimpan |
| Repo terverifikasi di browser | [x] cek struktur + jumlah file via API setelah push |

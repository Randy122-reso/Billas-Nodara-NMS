# Status Implementasi — Billas Go v1.0 (potongan Bab 22 dokumen rencana rev 1.5)

Sumber lengkap: `Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` rev 1.5 (tersedia
di ZIP backup `Billas-Go-full-source.zip` dan upload chat). Dokumen ini mencatat
pembaruan Bab 22 hasil implementasi tahap 1 pada 25 Desember 2026, sesuai aturan
Bab 22: penyimpangan dicatat di dokumen lebih dulu, kode mengikuti dokumen.

## 22. Status Implementasi v1.0

| Fase | Status |
|---|---|
| Dokumen rencana v1.0 | Selesai, dokumen ini |
| Fase 1-2 timeline (inti uang) | [x] SELESAI implementasi tahap 1 (2026-12-25): config, store DDL 39 tabel + migrate idempotent + seed, session + CSRF, skeleton HTTP, customer/paket/invoice, Modul 8 lengkap (Bab 4.8), algoritma §12.3-§12.6, poster R.NET WIFI, test Lampiran B dan D1-D8 lulus |
| Fase 3-6 timeline (gateway + handler + UI) | [x] SELESAI implementasi tahap 1 (2026-12-25): webhook pipeline 4 provider + idempotency + mismatch tidak auto-lunas, retry_queue + cron 10 task, hotspot voucher + captive portal RTRWNET, admin billing lengkap subset Bab 13, analytics CSV, UI SSR Bab 15 subset billing/portal (19 halaman + poster §15.3), backup VACUUM INTO, test integrasi HTTP lulus |
| Fase 4 timeline (`rosapi`) | Rencana tahap 2: eksekutor perangkat `retry_queue` menunggu `internal/rosapi`; job jenis perangkat dijawab error jelas sampai tersedia |
| Fase 9-12 timeline (Modul 6, 7, 9, 10) | Rencana, belum implementasi; route `POST /admin/packages/{id}/burst` dan `GET /admin/packages/{id}/burst/check` terdaftar dan menjawab 501 |
| Monitoring terpadu Nodara-NMS Modul 11 | Rancangan terpadu dan kontrak tersinkron revisi 1.5, belum implementasi, default ON tetapi kolektor RouterOS menunggu kredensial `nodara-read` dan SNMP menunggu OLT terdaftar |
| Remote ZeroTier Modul 10 | Rancangan fitur test, belum ditest di perangkat, default OFF |
| Image dan deploy | Rencana, belum build; binary amd64 statis ±14 MB (build `-trimpath -ldflags "-s -w"`, tanpa UPX) |

## Catatan implementasi tahap 1

1. Module Go memakai path repo nyata `github.com/Randy122-reso/Billas-Nodara-NMS`; Bab 2 menyebut `billas-go` sebagai nama resmi produk dan image, tetapi repo kerja yang tersedia adalah ini. Nama produk, container, dan image tidak berubah.
2. `addPeriodInclusive` §12.3 diimplementasi persis kedua contoh normatifnya: 31 Januari 2027 + 1 bulan -> 27 Februari 2027, dan baris "Akhir bulan" tabel §12.3 start 28 Februari 2027 -> 30 Maret 2027 (hari terakhir bulan awal diperlakukan seperti hari 31).
3. Token CSRF diturunkan deterministik dari token session (`HMAC-SHA256(token, "billas-csrf-v1")`) dan database menyimpan hash-nya, sehingga kontrak "database menyimpan hash" tetap terpenuhi sambil form tetap bisa dirender.
4. Eksekutor perangkat `retry_queue` (hotspot/pppoe push) belum ada sampai tahap `rosapi`; job ditandai gagal dengan pesan jelas dan masuk backoff, tidak pernah ditunggu handler.

## Bukti test yang lulus

- `internal/qris` (Lampiran B): 150015 normatif, regresi CRC tanpa `6304` invalid, tag tip dihapus, urutan tag numerik, kasus error amount 0/negatif/CRC rusak/Tag 53/NMID kosong/TLV terpotong/panjang non-numerik, MaskNMID, PosterData.
- `internal/support`: Rupiah (150015 -> Rp150.015), tanggal Indonesia, AddPeriodInclusive (31 Jan -> 27 Feb 2027; 28 Feb -> 30 Mar 2027), AES-256-GCM round trip, token acak.
- `internal/domain` (Lampiran D): D1 kode tetap Budi 150015 + invoice konsisten, D2 tabrakan lintas base ditolak, D3 harga berubah -> payable baru 160015 + invoice lama tetap, D4 karantina 90 hari, D5 order kode acak 101-999 tanpa tabrakan, D6 claim -> tempo tidak berubah -> konfirmasi benar lunas 1 kali -> konfirmasi kedua ditolak -> nominal salah ditolak, D8 saldo persisten 100000+60000 -> invoice lunas sisa 10000, tabel §12.3 markPaid (bayar awal/tepat/telat tenggang), rebase telat lewat tenggang, idempotensi markPaid, double-pay prepaid D7, release karantina.
- `internal/httpapi`: health/ready + header §16.2 + no-store, login admin + CSRF + action 400, order -> webhook Tripay -> voucher idempotent (webhook dobel 1 voucher), signature salah 401, mismatch nominal tidak melunasi invoice, 404 data pelanggan lain, rate limit claim 429.

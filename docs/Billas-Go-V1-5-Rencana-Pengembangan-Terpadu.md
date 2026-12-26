# 🧾 Billas Go v1.0 — Rencana Pengembangan Aplikasi Terpadu (Go, 1 Binary, 1 App: Billing + BurstCalc + Remote Privat ZeroTier Test + Monitoring Terpadu Nodara-NMS)

> **Tagline:** *Satu billing, semua akses.*
>
> **Sub-tagline (README):** *Hotspot voucher tempo kalender, billing PPPoE dengan akun pembayaran persisten dan validitas `paid_until`, QRIS unik provider dengan garansi layanan, WiFi publik SSID RTRWNET dengan captive portal QRIS menjadi password unik per transaksi, QRIS nominal terkunci kode tetap per pelanggan dengan rekonsiliasi manual BRImerchant, Webhook Simulator admin-only, Gateway API Tester admin-only, BurstCalc terpadu untuk hitung burst, preset, snippet, dan apply profil atau queue, remote privat ZeroTier sebagai fitur test admin, serta monitoring terpadu Nodara-NMS: polling sesi PPPoE aktif, deteksi ODP down dari persentase offline dengan label kepastian dari ONU, telemetri MikroTik dan rate DL/UL per pelanggan, monitoring OLT dan ONU lewat SNMP termasuk daya optik Rx, klien IP statis, topologi, peta GPS pelanggan dan ODP, wilayah dan suffix titik, event, notifikasi Telegram serta webhook, dan backup konfigurasi RouterOS terjadwal. Satu app, satu database SQLite, dua container produksi: app Go dan cloudflared. Tidak ada app BurstCalc terpisah, tidak ada app Nodara terpisah, tidak ada app NMS terpisah, tidak ada container ZeroTier, dan tidak ada YAML app.*
>
> **Naming resmi:**
> - Repo: `billas-go`
> - Image app: `ghcr.io/<org>/billas-go:<tag>`
> - Container: `billas`, `billas-cloudflared`
> - Binary: `billas` (subcommand: `serve`, `migrate`, `healthcheck`, `admin-create`, `qris-inspect`, `qris-assign-fixed-codes`, `backup`, `cron-run`, `nodara-poll-once`, `olt-poll-once`, `router-backup-run`, `license-status`, `restore-check`)
> - Database: `/data/billas.db`
> - Volume: `billas-data`
> - Versi produk: **v1.0**. Versi dokumen: **1.5 Revisi Sinkronisasi Kontrak Monitoring Terpadu Nodara-NMS** (25 Desember 2026). Perubahan dari 1.4: peleburan NMS yang di 1.4 baru tuntas di Bab 4.11 kini disinkronkan ke seluruh kontrak implementasi, yaitu env Bab 10, DDL 39 tabel Bab 11, kontrak service §12.11, 127 method-route Bab 13, alur dan cron Bab 14, UI Bab 15, keamanan Bab 16, deploy dan firewall SNMP serta FTP §17.6, testing Bab 18, timeline Bab 19, roadmap §21.4, dan Lampiran A, C, D, E. Tidak ada keputusan produk 1.4 yang diubah: presence PPPoE tetap otoritatif dari polling REST Nodara, NMS tetap kolektor telemetri API binary, kolektor SNMP OLT dan ONU, klien IP statis, backup konfigurasi RouterOS, dan lisensi opsional. Peta peleburannya Lampiran E. Perubahan 1.3 tetap berlaku: deploy MikroTik `remote-image` satu tag multi-arch dengan `arch=arm64|x86_64`, tar manual fallback, spike GHCR, dan build tanpa manifest attestation.
> - Status: **RENCANA — belum implementasi.** Jalur remote ZeroTier berstatus **fitur test, belum terverifikasi di perangkat**.
> - Keputusan deploy MikroTik: **container manual dengan satu tag image multi-arch** (`linux/amd64` + `linux/arm64`) di GHCR, dideploy lewat `/container/add remote-image` dengan `arch=arm64` atau `arch=x86_64` sesuai perangkat; **file tar per arsitektur hanya fallback** untuk router tanpa akses registry dan untuk audit offline. YAML app RouterOS **diurungkan** untuk v1.0, tidak ada file contohnya, dan hanya boleh ditinjau ulang jika kelak dirancang versi yang lebih komplit sebagai keputusan terpisah.

Dokumen ini adalah satu-satunya rencana yang dibutuhkan untuk membangun Billas Go dari folder kosong sampai rilis pertama. BurstCalc yang sebelumnya dirancang sebagai app standalone sudah dilebur penuh ke dokumen ini sebagai Modul 9: kalkulator, preset, journal, snippet, dan apply memakai binary, database, session admin, dan klien RouterOS API Billas yang sama. ZeroTier dilebur sebagai Modul 10: jalur remote privat admin menuju app Billas yang sama lewat interface `zt1` RouterOS, bukan app kedua dan bukan tunnel publik. Nodara dan NMS, yang sebelumnya dirancang sebagai 2 app monitoring standalone dengan database, user, dan container sendiri-sendiri, dilebur sebagai 1 Modul 11: polling PPPoE, mesin status ODP, topologi, peta GPS, telemetri MikroTik, SNMP OLT dan ONU, klien statis, dan backup RouterOS memakai binary, database, session, tabel `customers`, dan tabel `routers` Billas yang sama. Keduanya tidak dipasang berdampingan sebagai 2 poller yang membaca sesi yang sama: Nodara menjadi pemilik presence dan status node, NMS menjadi pemilik telemetri, ONU, dan perangkat. Integrasi billing yang di dokumen standalone masih berupa rencana di sini selesai secara internal: status isolir, `paid_until`, dan garansi Billas langsung menentukan denominator monitoring, tanpa CSV, REST billing, atau webhook billing antar-app. Semua perilaku bisnis, skema database, kontrak route dan JSON, format keamanan, aturan uang, dan checklist pengujian ditulis di sini. Jika ada hal yang belum diputuskan, dokumen ini menyatakannya sebagai keputusan yang wajib diambil sebelum fase terkait, bukan menyembunyikannya di balik rujukan ke dokumen lain.

**Sebelas modul dalam 1 app:** 8 modul bisnis, 1 modul teknis BurstCalc, 1 modul remote test ZeroTier, 1 modul monitoring terpadu Nodara-NMS.

| Modul | Nama | Inti perilaku |
|---|---|---|
| 1 | Hotspot voucher tempo kalender | Order sekali bayar, voucher punya `expires_at` kalender, cron merevoke voucher lewat tempo |
| 2 | Akun pembayaran persisten PPPoE | Akun terikat ke pelanggan, pembayaran dialokasikan ke invoice tertua atau saldo prepaid |
| 3 | Validitas langganan eksplisit | `paid_until` adalah tanggal layanan berbayar, bukan turunan status invoice |
| 4 | QRIS unik provider + garansi | Pembayaran memperpanjang `paid_until` dan `service_guaranteed_until`, garansi tidak pernah mundur |
| 5 | WiFi publik RTRWNET | Captive portal, bayar QRIS, password unik sekali tampil, push hotspot user ke MikroTik |
| 6 | Webhook Simulator | Admin-only, flag default OFF, dispatch masuk pipeline webhook yang sama |
| 7 | Gateway API Tester | Admin-only, flag default OFF, SSRF-safe dengan whitelist path |
| 8 | QRIS nominal terkunci kode tetap | Kode tetap per pelanggan, contoh base 150000 + kode 15 = payable 150015, claim pelanggan, konfirmasi manual admin dari riwayat BRImerchant |
| 9 | BurstCalc terpadu | Hitung burst integer kbps, preset dan journal di SQLite, snippet PPP, Hotspot, Simple Queue, RADIUS, IP statis, apply update profil atau queue existing dengan diff, read-back kanonik, dan restore. Terikat paket Billas, bukan `localStorage` |
| 10 | Remote privat ZeroTier (test) | Admin membuka Billas yang sama dari HP lewat `zt1`, contoh `http://10.2.187.15:8081`, DNAT hanya dari IP ZeroTier HP yang dipin. Default OFF, belum terverifikasi, bukan untuk webhook, captive, atau publik |
| 11 | Monitoring terpadu Nodara-NMS | 1 mesin monitoring: polling sesi PPPoE aktif lewat REST read-only sebagai sumber presence otoritatif, status ODP hijau kuning merah dari persentase offline eligible dengan label kepastian ONU, telemetri MikroTik lewat API binary read-only (resource, rate DL/UL per pelanggan, trafik WAN dan riwayat harian, ping), SNMP OLT dan ONU (status, Rx, riwayat Rx, korelasi MAC dan SN), klien IP statis, topologi dan peta GPS, mentitik klik GPS paste, waris wilayah 300 meter, suffix titik 30 meter, kode tampil ODP, event dan hitung DC harian, notifikasi Telegram dan webhook dari outbox, backup konfigurasi RouterOS terjadwal, lisensi perangkat opsional, role operator dan viewer. Denominator memakai status isolir dan garansi Billas. Monitoring tidak pernah mengubah uang; tulisan ke perangkat hanya 2 aksi eksplisit berflag OFF: reboot ONU dan backup RouterOS |

**Cara membaca dokumen ini:** Bab 0 adalah keputusan fondasi dan target ukuran. Bab 1-8 adalah produk dan arsitektur. Bab 9-16 adalah kontrak implementasi: repo, env, database, service, route, alur, UI, keamanan. Bab 17 adalah deploy RouterOS multi-arch (remote-image satu tag sebagai jalur utama, tar manual sebagai fallback), Tailscale Funnel testing, dan remote ZeroTier test, termasuk user monitoring read-only, firewall Modul 11, dan rule spesifik SNMP OLT serta FTP backup. Bab 18-24 adalah pengujian, timeline, dan rilis. Lampiran A-D adalah kontrak JSON/CSV/audit, tabel uji QRIS, checklist rilis pertama, dan contoh data uji normatif. Jika hanya punya waktu 10 menit, baca Bab 0, Bab 1, dan Bab 4. Jika akan implementasi, baca berurutan tanpa lompat.

**Aturan bahasa dokumen ini:** kata **wajib** berarti syarat rilis, kata **sebaiknya** berarti rekomendasi kuat, kata **boleh** berarti opsional. Angka size dan RAM adalah **target dan estimasi** sampai diganti hasil ukur nyata di perangkat target.

---

## 0. Keputusan Fondasi — Kenapa Go, Target Ukuran, dan Batasnya

### 0.1 Profil beban Billas

Beban Billas kecil dan didominasi I/O:

1. Request portal pelanggan dan admin, jumlahnya kecil.
2. Polling status pembayaran dari browser.
3. Webhook payment gateway.
4. Cron berkala: invoice, isolir, voucher, expire, backup.
5. Push ke MikroTik RouterOS API untuk hotspot user dan PPP secret.
6. Query SQLite 1 file.
7. Hitung burst dan baca daftar target RouterOS saat admin membuka Modul 9. Apply profil atau queue adalah operasi admin sesekali, bukan trafik pelanggan.
8. Request admin lewat ZeroTier saat fitur test dinyalakan. Jumlahnya sama kecilnya dengan request admin biasa, hanya jalurnya privat.
9. Polling Modul 11: 1 request REST baca sesi PPPoE aktif per router tiap 10 detik adaptif, 1 request baca secret tiap 600 detik, diff di memori, tulis database hanya saat ada perubahan. Bebannya kecil, tetapi terus-menerus dan berbagi CPU dengan router yang juga melayani PPPoE, jadi interval dan timeout-nya dikunci §12.11.
10. Telemetri dan SNMP Modul 11: kolektor API binary read-only per router tiap 10 detik membaca counter interface PPPoE, queue, resource, dan WAN dalam 1 koneksi persisten, rate dihitung di memori dan tidak ditulis per siklus; kolektor SNMP per OLT tiap 30 detik me-walk tabel ONU, riwayat Rx ditulis hemat §12.11. Backup RouterOS adalah operasi sesekali terjadwal, bukan trafik terus-menerus.

Tidak ada komputasi berat, tidak ada rendering video, tidak ada model machine learning, tidak ada traffic publik berskala besar. Profil ini cocok untuk 1 binary Go yang menjalankan HTTP server, worker antrean, cron ticker, dan poller Modul 11 sebagai goroutine dalam 1 proses.

### 0.2 Keputusan runtime

| Keputusan | Pilihan | Alasan |
|---|---|---|
| Bahasa | Go, versi dipin di `go.mod` dan Dockerfile | 1 binary statis, cross-compile `linux/amd64` dan `linux/arm64`, goroutine untuk worker |
| HTTP | `net/http` stdlib, tanpa framework web | Route hanya puluhan, middleware bisa ditulis eksplisit dan diaudit |
| Template | `html/template` + `embed.FS` | Template, CSS, JS, dan logo masuk binary, tidak ada file view terpisah di container |
| Database | SQLite 1 file, WAL, driver pure Go | Deploy cukup mount 1 volume `/data`, backup cukup 1 file |
| Proses | Binary sebagai PID 1 | Tidak ada web server terpisah, tidak ada init system, tidak ada process manager |
| Container app | Image `scratch` produksi, varian Alpine untuk debug | Image app hanya berisi binary dan CA certificate |
| Tunnel | `cloudflared` container terpisah | Ingress publik outbound-only, token tunnel tidak masuk proses billing |
| Cron | RouterOS Scheduler memanggil endpoint internal, ticker internal opsional | 2 pemicu, 1 pintu logika, dilindungi `job_state` |
| BurstCalc | Modul 9 di binary yang sama, preset dan journal di SQLite yang sama | Tidak ada container, port, database, token, atau `localStorage` kedua. Apply memakai session admin dan `internal/rosapi` Billas |
| Remote privat | ZeroTier di host RouterOS, interface `zt1`, DNAT terbatas ke container Billas | ZeroTier adalah jalur network, bukan proses di dalam app. Default OFF dan berstatus test sampai spike §17.8 lulus |
| Monitoring terpadu Nodara-NMS | Modul 11 di binary yang sama, 1 mesin monitoring dengan 3 kolektor: presence REST, telemetri API binary, SNMP OLT. User monitoring read-only terpisah | API binary Billas tetap jalur tulis billing dan BurstCalc. Presence hanya dari REST, telemetri hanya membaca counter dan resource, SNMP hanya membaca ONU. User monitoring tidak punya policy write, jadi kompromi jalur monitoring tidak memberi kuasa mengubah router atau uang. Reboot ONU dan backup RouterOS adalah aksi terpisah berflag OFF dengan kredensial sendiri |
| Deploy MikroTik | `/container/add remote-image` satu tag multi-arch GHCR dengan `arch=arm64` atau `arch=x86_64`; tar manual per arsitektur hanya fallback | Satu tag untuk semua jenis perangkat. YAML app diurungkan v1.0. IP, firewall, env, dan root-dir tetap deterministik dan bisa diaudit |

### 0.3 Target size dan RAM

Target ini wajib dibuktikan dengan ukur nyata, bukan diklaim dari estimasi:

| Ukuran | Target rilis pertama | Cara ukur |
|---|---|---|
| Image app uncompressed | ≤ 44 MB | `docker images`, di arsitektur target |
| RAM idle container app | ≤ 80 MiB setelah 10 menit idle, semua kolektor Modul 11 menyala | `docker stats --no-stream`, dan resource container di RouterOS |
| RAM idle total app + cloudflared | ≤ 144 MiB, atau ≤ 25% RAM perangkat target | Jumlah kedua container |
| Startup sampai `/health` 200 | ≤ 10 detik | Timer saat restart container di perangkat target |
| Shutdown bersih | < 10 detik | Log SIGTERM sampai proses keluar |
| Disk total 2 container + 1 image cadangan | Masih menyisakan ruang untuk database dan backup | Sisa storage perangkat target |

Catatan jujur soal BurstCalc: Target tar maksimum 10 MiB dan RAM idle 16 MiB dari rencana BurstCalc standalone **dibatalkan** karena konteksnya berubah: binary Billas membawa SQLite, gateway, template, dan poster, jadi gate yang berlaku adalah target image dan RAM Bab 0.3 ini. BurstCalc tidak menambah container dan tidak menambah proses, tambahan bebannya hanya template, JavaScript kecil, 2 tabel, dan operasi RouterOS sesekali.

Catatan jujur soal cloudflared: image-nya sendiri sekitar 95-106 MB uncompressed dan RAM idle sekitar 18-45 MiB. Mengecilkan app tidak mengecilkan cloudflared. Karena itu target total ditulis terpisah dari target app, supaya tidak ada klaim hemat yang menyembunyikan komponen tunnel.

Estimasi binary Go dengan driver SQLite pure Go, template embed, dan tzdata embed adalah belasan MB. Modul 11 menambah Leaflet yang di-vendor ke embed static sekitar 0,5 MB, library SNMP `gosnmp` §8.4, dan state polling di memori yang dibatasi §12.11, bukan container dan bukan proses kedua. Catatan jujur soal NMS: target image maksimum 25 MB dan RAM idle 40 MB dari rencana NMS standalone **dibatalkan** dengan alasan yang sama seperti BurstCalc, gate yang berlaku adalah target Bab 0.3 ini dengan semua kolektor Modul 11 menyala. Angka pastinya tergantung versi Go dan dependensi final. UPX dilarang di v1.0: size memang turun, tetapi RAM saat decompress, waktu startup, dan perilaku di container RouterOS menjadi variabel baru.

### 0.4 Risiko terbesar bukan bahasa

Risiko terbesar Billas adalah regresi logika uang:

1. Isolir pelanggan yang sudah bayar.
2. `paid_until` mundur atau maju 2 kali untuk 1 pembayaran.
3. Webhook dobel menjadi voucher dobel.
4. Claim QRIS terkonfirmasi 2 kali.
5. QR nominal terkunci tidak ter-scan atau nominalnya tidak terkunci.
6. Password voucher bocor ke log.
7. Apply BurstCalc mengubah profil yang salah, atau read-back gagal palsu karena nilai RouterOS ternormalisasi.
8. Remote ZeroTier membuka halaman admin ke member network yang salah, atau cookie session tidak jalan di HTTP privat sehingga admin terkunci dari jalur itu.
9. Monitoring menyatakan ODP down padahal yang putus hanya polling REST, atau denominator ikut menghitung pelanggan isolir sehingga ODP merah palsu dan notifikasi massal terkirim. Kebalikannya juga berbahaya: polling gagal diam-diam membuat gangguan asli tidak terlihat.
10. Data ONU yang salah korelasi memberi label kepastian palsu, community SNMP bocor, atau file backup RouterOS yang berisi konfigurasi sensitif terunduh orang yang tidak berhak. Karena itu korelasi manual menang atas otomatis, community terenkripsi, dan backup router admin-only §12.11 dan Bab 16.

Karena itu urutan bangun di Bab 19 menaruh spike perangkat dan inti uang lebih dulu, modul admin-only, remote test, dan monitoring sesudah inti uang, dan Bab 18 mewajibkan test untuk setiap aturan uang sebelum rilis.

### 0.5 Yang tidak dikerjakan di v1.0

1. Aplikasi Android, PWA, atau frontend SPA. UI server-side template.
2. Database selain SQLite. Tidak ada PostgreSQL atau MySQL di v1.0.
3. Menggabung cloudflared ke container app. Dibahas sebagai opsi masa depan di §17.9.
4. Notification listener QRIS otomatis. Endpoint disiapkan, flag default OFF, syarat nyala di §21.2.
5. Provider pembayaran di luar 5 provider Bab 21.
6. YAML app RouterOS. Diurungkan, bukan alternatif, bukan contoh uji. Peninjauan ulang hanya untuk versi yang lebih komplit di masa depan, dengan dokumen keputusan sendiri.
7. App, container, port, atau database BurstCalc terpisah. Semua kemampuan BurstCalc yang masuk v1.0 ada di Modul 9.
8. ZeroTier sebagai ingress publik, pengganti Cloudflare Tunnel, atau jalur webhook dan captive. Modul 10 hanya remote privat admin dan berstatus test.
9. RADIUS server, CoA, pembuatan atau penghapusan profil PPP, profil Hotspot, dan Simple Queue dari BurstCalc. Apply hanya update objek existing.
10. App, container, database, user, atau port Nodara terpisah. Semua kemampuan monitoring v1.0 ada di Modul 11.
11. Email, WhatsApp, dan ntfy sebagai kanal notifikasi. Itu fase sesudah v1.0 §21.4, bukan syarat rilis pertama. Integrasi OLT dan ONU lewat SNMP sudah masuk v1.0 sebagai bagian Modul 11 revisi 1.4.
12. Monitoring menulis uang, dan monitoring menulis router di luar 2 aksi eksplisit. Kolektor Modul 11 read-only terhadap RouterOS dan OLT dan tidak mengubah `paid_until`, invoice, saldo, atau status isolir. Tulisan ke perangkat hanya reboot ONU dan pembuatan file backup RouterOS, keduanya berflag OFF, teraudit, dan berkredensial terpisah. Tulisan monitoring lainnya adalah state kehadiran, telemetri agregat, event, titik, mapping, dan outbox notifikasi.
13. App, container, database, user login, file JSON state, tema dashboard, atau port NMS terpisah. Semua kemampuan NMS yang masuk v1.0 ada di Modul 11 dan dipetakan Lampiran E, termasuk yang sengaja tidak dipakai beserta alasannya.

---

## 1. Analisis Sintesis — Billas Go v1.0

Sintesisnya 9 kalimat:

1. **Satu binary, semua peran.** HTTP server, worker `retry_queue`, dan cron ticker hidup dalam 1 proses Go dengan batas goroutine yang jelas.
2. **Satu database, satu sumber kebenaran.** SQLite WAL di `/data/billas.db`, uang INTEGER rupiah, tanggal bisnis Asia/Jakarta.
3. **Uang tidak bergerak tanpa bukti.** Webhook terverifikasi signature, claim QRIS menunggu konfirmasi admin, nominal tidak cocok masuk unmatched, tidak ada auto-lunas dari nominal yang salah.
4. **MikroTik tidak pernah ditunggu handler.** Semua push hotspot dan PPPoE masuk `retry_queue`, worker yang mengeksekusi dengan backoff.
5. **Fitur berbahaya default OFF.** Webhook Simulator, Gateway API Tester, dan notification listener mati secara default dan menolak boot di production tanpa izin eksplisit.
6. **BurstCalc bukan app kedua.** Preset terikat paket, journal dan audit di SQLite, apply memakai kredensial router terenkripsi yang sama, dan hasil hitung yang disimpan ke paket bisa dicek drift-nya terhadap router.
7. **ZeroTier hanya pintu privat admin.** Jalur publik tetap Cloudflare Tunnel bernama, webhook tetap publik, captive tetap lokal, dan ZeroTier default OFF sampai terbukti di RB5009 nyata.
8. **Nodara bukan app kedua.** Polling, status ODP, topologi, dan peta hidup di binary dan database yang sama, denominatornya membaca status isolir dan garansi billing, dan kegagalan polling ditampilkan sebagai data basi, bukan sebagai semua pelanggan offline.
9. **NMS bukan mesin monitoring kedua.** Telemetri MikroTik, SNMP OLT dan ONU, klien statis, dan backup RouterOS masuk ke Modul 11 yang sama: 1 presence, 1 event log, 1 outbox, 1 peta, 1 daftar pelanggan. Fitur NMS yang dobel dengan billing atau BurstCalc, seperti buat secret dan ganti profile dari halaman monitoring, tidak dibuatkan jalur kedua.

**Keputusan produk yang dikunci dokumen ini:**

| # | Keputusan | Dampak |
|---|---|---|
| 1 | `paid_until` inklusif: pelanggan berhak layanan sampai akhir tanggal itu | Cron isolir membandingkan tanggal, bukan jam |
| 2 | Garansi layanan monoton: `service_guaranteed_until` tidak pernah mundur | Cron isolir wajib skip garansi aktif |
| 3 | Kode tetap QRIS unik dalam arti payable tidak tabrakan | Assign yang tabrakan ditolak, bukan diam-diam digeser |
| 4 | Claim "sudah bayar" tidak mengubah tempo | Hanya konfirmasi admin yang melunasi |
| 5 | Password captive ditampilkan sekali, dijaga flag database | Refresh tidak menampilkan lagi |
| 6 | Session disimpan di SQLite, cookie hanya membawa token acak | Logout dan expire bisa dicabut dari server |
| 7 | Semua secret hanya di backend | Payload QRIS, secret gateway, password router tidak ke UI, log, atau `/ready` |
| 8 | Preset dan journal BurstCalc di SQLite, bukan browser | HP, laptop, origin publik, dan origin ZeroTier melihat data yang sama. Tidak ada UUID dari browser dan tidak ada state terbelah per origin |
| 9 | Apply BurstCalc default OFF, kalkulator default ON | Admin bisa hitung, simpan preset, dan salin snippet tanpa memberi app kuasa mengubah router |
| 10 | Read-back dibandingkan secara kanonik, bukan string persis | `5000k` dan `5M`, `8` dan `8s`, nilai kosong dan default tidak menjadi gagal palsu |
| 11 | Remote ZeroTier admin-only dan default OFF | Route portal, WiFi, webhook, dan cron ditolak dari ingress ZeroTier walaupun DNAT salah konfigurasi |
| 12 | YAML app tidak ada di v1.0 | Deploy MikroTik tetap manual per perangkat: remote-image satu tag multi-arch dengan `arch=` sebagai jalur utama, tar fallback, keduanya mekanisme `/container` yang sama dan keduanya diuji. Yang dihilangkan adalah jalur YAML app yang harus dirawat terpisah |
| 13 | Denominator monitoring jujur | Pelanggan isolir, berhenti, disable, secret hilang, dan `ikut_hitung=0` keluar denominator. Polling gagal tidak mengubah status siapa pun |
| 14 | Secret baru tidak membuat customer uang | Username PPPoE di router yang belum ada di `customers` masuk daftar belum terpetakan. Admin yang membuat atau menghubungkan customer billing, monitoring tidak pernah membuat baris uang otomatis |
| 15 | Presence 1 sumber | Online dan offline PPPoE hanya ditentukan polling REST Nodara. Telemetri API dan SNMP tidak pernah mengubah presence PPPoE, keduanya hanya memperkaya rate, sebab, dan kepastian |
| 16 | Warna node tidak berubah karena ONU | Rumus denominator dan ambang ODP tetap persis revisi 1.3. Data ONU menambah label kepastian dugaan, terkonfirmasi, atau bertentangan, bukan mengubah warna diam-diam |
| 17 | Aksi tulis perangkat berflag OFF | Reboot ONU dan backup RouterOS mati secara default, kredensialnya terpisah dari kolektor read-only, dan setiap eksekusi teraudit |
| 18 | Lisensi tidak pernah mematikan layanan | Lisensi opsional default OFF. Jika ON dan kedaluwarsa atau melebihi batas, yang ditolak hanya menambah perangkat baru. Billing, monitoring perangkat existing, dan data tidak pernah dikunci lisensi |
| 19 | Operator di tengah | Role `operator` untuk teknisi: membaca semua monitoring plus aksi jaringan terbatas ping, reboot ONU, dan link ONU manual. Tanpa billing, BurstCalc, settings, backup router, dan lisensi. `viewer` tetap murni membaca |

---

## 2. Identitas & Naming (resmi)

| Hal | Nilai resmi |
|---|---|
| Produk | Billas Go |
| Versi | v1.0 |
| Repo | `billas-go` |
| Module Go | `github.com/<org>/billas-go` |
| Image app | `ghcr.io/<org>/billas-go:v1.0.0` |
| Image debug | `ghcr.io/<org>/billas-go:v1.0.0-alpine` |
| Container app | `billas` |
| Container tunnel | `billas-cloudflared` |
| Network | `billas-net` |
| Port app | 8080, listen langsung dari binary |
| Database | `/data/billas.db` |
| Backup | `/data/backups/billas-<timestamp>.db` |
| Volume | `billas-data` mount ke `/data` |
| Hostname publik contoh | `billing.example.id`, diganti hostname nyata di env |
| SSID WiFi publik | `RTRWNET` |
| Brand poster QRIS | `R.NET WIFI` |
| Modul teknis | BurstCalc, menu admin `BurstCalc`, route `/admin/burst` |
| Remote test | ZeroTier host RouterOS `zt1`, contoh endpoint `http://10.2.187.15:8081`, DNAT ke `172.18.0.2:8080` |
| Modul monitoring | Monitoring terpadu Nodara-NMS, menu admin `Nodara · Monitoring`, route tetap `/admin/nodara`, role `operator` dan `viewer` khusus modul ini |
| User monitoring RouterOS | `nodara-read`, group `nodara-read` policy `read,api,rest-api,test`, hanya dari `172.18.0.2/32`. Policy `test` hanya untuk ping dari router, dibuktikan spike §17.6.3 |
| User backup RouterOS | `billas-backup`, group policy `api,read,write,ftp`, hanya dari `172.18.0.2/32`, hanya jika `FEATURE_ROUTER_BACKUP=true` |
| Backup konfigurasi router | `/data/mtbackup/<router_id>/billas-<router>-<timestamp>.rsc`, terpisah dari backup database `/data/backups/` |
| Container BurstCalc | Tidak ada |
| Container ZeroTier | Tidak ada, ZeroTier jalan di host RouterOS |
| Container Nodara | Tidak ada |
| Container NMS | Tidak ada |
| YAML app | Tidak ada di v1.0 |

Aturan naming:

- Tag image memakai semver `v<major>.<minor>.<patch>`. Varian debug selalu berakhiran `-alpine`.
- Nama env, tabel, kolom, route, settings key, dan nama aksi audit di dokumen ini adalah kontrak. Mengganti nama berarti mengubah dokumen ini lebih dulu.
- Contoh hostname, merchant, dan nominal di dokumen ini adalah contoh normatif untuk test, bukan data produksi.

---

## 3. Ruang Lingkup

### 3.1 Di dalam lingkup

- Modul 1-11 Bab 4 secara lengkap, termasuk poster QRIS, rekonsiliasi manual, captive portal, flag modul 6-7, BurstCalc terpadu, remote privat ZeroTier test, dan monitoring terpadu Nodara-NMS.
- Webhook 5 provider: Tripay, Midtrans, Xendit, Duitku, QRIS statis.
- Push MikroTik RouterOS API TCP 8728 dan TLS 8729: hotspot user, PPP secret enable/disable, kick sesi aktif.
- Cron 8 task uang ditambah task `nodara_cleanup` dan `router_backup` Modul 11 §14.6, kolektor Modul 11 sebagai goroutine, retry queue dengan backoff, analytics CSV, backup dan restore drill.
- Build multi-arch **satu tag** `linux/amd64` dan `linux/arm64` via `docker buildx` dengan provenance dan SBOM dimatikan, image scratch dan varian Alpine debug, keduanya multi-arch.
- Deploy container di Docker biasa dan di MikroTik RouterOS container: jalur utama `remote-image` dengan `arch=arm64|x86_64`, jalur fallback tar per arsitektur untuk router offline dan audit.
- BurstCalc: kalkulator, preset database, snippet 7 jenis, apply dan restore profil PPP, profil Hotspot, dan Simple Queue existing, cek drift rate paket terhadap router.
- Remote ZeroTier test: DNAT dan firewall `zt1` ke Billas, guard ingress di app, cookie session khusus HTTP privat, protokol spike verifikasi §17.8.
- Monitoring terpadu Nodara-NMS: polling REST sesi aktif dan secret, mesin status ODP dan agregasi induk dengan label kepastian ONU, telemetri API binary read-only (resource router, rate DL/UL PPPoE dan statis, trafik WAN, riwayat bandwidth harian 80 hari, ping situs dan ping manual), SNMP OLT dan ONU multi-profil termasuk profil custom hasil scan dan deepscan, status dan Rx ONU, riwayat Rx 7 hari, korelasi pelanggan ke ONU lewat MAC dan SN, sebab offline per pelanggan, klien IP statis dengan ping dan queue, topologi, peta Leaflet jalan dan satelit, mentitik klik GPS paste, waris wilayah dan geocode cache, suffix dan kode tampil, event dan hitung DC harian, outbox Telegram dan webhook, bunyi peringatan browser opsional, import dan export CSV titik, backup konfigurasi RouterOS manual dan terjadwal, lisensi perangkat opsional, mode demo non-produksi, role operator dan viewer.

### 3.2 Di luar lingkup

- Fitur bisnis di luar modul 1-11.
- Ganti database, ganti tunnel, aplikasi mobile, SPA.
- Notification listener QRIS menyala di produksi. Endpoint dan kontraknya ada, flag OFF.
- Otomasi membaca mutasi bank. Rekonsiliasi Modul 8 adalah manual dari riwayat BRImerchant, dan itu desainnya, bukan kekurangan sementara.
- YAML app RouterOS dalam bentuk apa pun di v1.0, termasuk file contoh. Keputusan ini hanya dibuka lagi untuk perancangan versi yang lebih komplit, bukan sebagai tambalan v1.0.
- BurstCalc standalone, preset `localStorage`, token admin BurstCalc terpisah, dan port 8081 sebagai port app. Port 8081 hanya port DNAT ZeroTier di host RouterOS menuju 8080 container.
- ZeroTier untuk pelanggan, webhook, captive portal, dan publik. Modul 10 tidak mengubah `APP_URL`.
- Nodara standalone, NMS standalone, database monitoring kedua, file state JSON monitoring, sinkronisasi billing antar-app dalam bentuk apa pun, dan auto-create customer dari secret router.
- Jalur tulis monitoring yang dobel dengan modul lain: buat atau hapus PPPoE secret dari halaman monitoring, ganti profile pelanggan dari halaman monitoring, dan login monitoring terpisah. Buat pelanggan lewat billing, ganti paket lewat billing, apply rate lewat BurstCalc §4.11.
- Tema dashboard berganti-ganti dan susunan widget per pengguna dari NMS standalone. UI memakai sistem desain Bab 15 yang sama untuk semua halaman, brand dari settings yang sudah ada.
- Klaim dukungan GPON sebelum ada fixture walk nyata. Profil SNMP yang dinyatakan terverifikasi hanya yang punya fixture test §12.11, sisanya berlabel belum terverifikasi sampai scan dan deepscan di perangkat nyata membuktikannya.

### 3.3 Asumsi yang wajib diverifikasi sebelum fase terkait

| Asumsi | Cara verifikasi | Jika salah |
|---|---|---|
| Perangkat target sanggup 2 container | Cek arsitektur, sisa RAM dan disk RouterOS target | Turunkan `GOMEMLIMIT`, sesuaikan target Bab 0, atau pilih perangkat lain |
| Traffic memang kecil | Perkirakan pelanggan, order per hari, polling per menit | Tinjau ulang pool SQLite, rate limit, dan interval polling |
| RouterOS target mendukung API 8728/8729 | Uji login dan 1 operasi baca di router lab versi sama | Perbaiki `internal/rosapi` sebelum modul MikroTik dianggap selesai |
| Payload QRIS statis merchant valid | `billas qris-inspect`, scan QR hasil nominal terkunci | Modul 8 tidak boleh nyala sebelum payload benar |
| Akun gateway sandbox tersedia per provider yang dinyalakan | Buat transaksi sandbox dan terima webhook sandbox | Provider itu tetap OFF, provider lain tetap jalan |
| Jam perangkat tersinkron NTP | Cek jam RouterOS dan container | Perbaiki NTP sebelum menguji signature dan tempo |
| RouterOS target bisa pull `remote-image` dari GHCR | Spike §17.6.5 jalur A di router target nyata (fase 0): RouterOS 7.18.2 atau lebih baru — syarat RouterOS 7.23 §17.6 sudah memenuhinya, DNS dan internet router ke `ghcr.io`, login PAT `read:packages` bila repo private, `arch=arm64` dan `arch=x86_64` terpilih benar, RAM bebas cukup saat pull, dan apakah `remote-image` menerima digest `@sha256:` untuk pin mutlak | Deploy di target itu memakai fallback tar manual; fitur lain tidak terpengaruh |
| Tag GHCR bersih dari manifest attestation | `docker buildx imagetools inspect` tiap rilis: tepat 2 manifest platform `linux/amd64` dan `linux/arm64`, tidak lebih | Build diperbaiki dengan `--provenance=false --sbom=false`; tag yang gagal inspect tidak didistribusikan |
| Interface `zt1` running, IP router dan HP bisa dipin | Spike §17.8.6 di RB5009 nyata: ping, DNAT, source IP terlihat app, login admin, reboot | Modul 10 tetap OFF. Billas dan Modul 9 tetap jalan lewat tunnel dan LAN admin |
| RouterOS menormalisasi nilai rate dan burst-time dengan pola yang bisa diparse | Spike apply ke profil dan queue non-produksi, catat nilai sebelum dan sesudah apa adanya | Perbaiki parser kanonik §12.9 sebelum apply dinyalakan. Kalkulator dan snippet tetap boleh jalan |
| Package ZeroTier tersedia di arsitektur target | Cek `/system/package/print` dan `/zerotier/interface/print` di perangkat target, terutama CHR x86 | Modul 10 hanya dinyatakan untuk target yang terbukti. Target lain memakai tunnel publik dan Tailscale testing |
| Service REST RouterOS bisa dibatasi ke IP container | Spike §17.6.3: aktifkan `www` atau `www-ssl` dengan `address=172.18.0.2/32`, login `nodara-read`, baca `/rest/ppp/active` dengan `.proplist` | Modul 11 tetap OFF di target itu. Billing dan BurstCalc tidak terpengaruh karena jalurnya API binary terpisah |
| Browser admin bisa mengambil tiles peta dari internet | Buka peta dari HP dan PC admin nyata, layer jalan dan satelit tampil | Topologi, daftar, dan event tetap jalan. Peta menampilkan penanda tanpa latar dan pesan tiles tidak terjangkau, bukan halaman kosong |
| GPS browser hanya tersedia di HTTPS | Uji mentitik GPS lewat hostname publik HTTPS, lalu lewat ZeroTier HTTP | Di HTTP tombol GPS diganti penjelasan dan paste koordinat. Mentitik klik dan paste tetap jalan di semua ingress |
| OLT target menjawab SNMP dan profil OID-nya cocok | Spike §12.11: test koneksi, scan, deepscan di OLT nyata, simpan fixture walk teranonimkan untuk test | OLT itu berstatus belum terverifikasi, status node tetap dugaan PPPoE, fitur lain tidak terpengaruh |
| User monitoring bisa ping dari router dengan policy `test` | Spike §17.6.3: login API binary `nodara-read`, jalankan ping 1 kali ke gateway | `FEATURE_MONITORING_PING=false`, klien statis dinilai dari queue saja dan diberi label tanpa ping, presence PPPoE tidak terpengaruh |
| Export dan FTP backup RouterOS bisa dari container | Spike §14.13: export file uji, unduh FTP pasif dari IP container, hapus file remote | `FEATURE_ROUTER_BACKUP` tetap OFF, backup database Billas tidak terpengaruh |
| Tambahan size `gosnmp` masih dalam target image | Ukur image amd64 dan arm64 sesudah dependensi masuk §8.4 | Tulis klien SNMP v1/v2c minimal sendiri di `internal/monitoring` dengan fixture yang sama, keputusan dicatat di Bab 8 |

---

## 4. Modul Inti v1.0 (Perilaku Lengkap)

Bab ini menulis perilaku yang wajib dibangun. Detail algoritma uang yang normatif ada di §12.3-§12.6 dan Lampiran D. Jika Bab 4 dan §12 berbeda, §12 yang berlaku dan Bab 4 wajib diperbaiki.

### 4.1 Modul 1 — Hotspot: Voucher Tempo Kalender

- Paket hotspot punya durasi kalender, misalnya 1 hari, 7 hari, 30 hari. Voucher hasil pembayaran punya `expires_at` timestamp Asia/Jakarta.
- `expires_at` dihitung dari waktu voucher dibuat ditambah durasi paket. Contoh: bayar 22 Desember 2026 pukul 15.00, paket 1 hari, `expires_at` 23 Desember 2026 pukul 15.00.
- Cron `vouchers` merevoke voucher yang `expires_at`-nya lewat dan mengantrekan `hotspot_disable` ke MikroTik.
- Order hotspot sekali bayar lewat QRIS statis memakai kode acak 101-999, expire 15 menit di Billas. Pembayaran QR yang masuk setelah order expire masuk unmatched, bukan auto-lunas.
- Halaman voucher menampilkan username, password, dan countdown kalender. Poster QRIS boleh tampil di halaman order sekali dengan countdown yang sama.
- Username voucher format `V` + 8 karakter, password 8 karakter, keduanya dari alfabet tanpa karakter ambigu `0O1lI`, digenerate dari `crypto/rand`.
- Voucher idempotent per order: webhook dobel menghasilkan 1 voucher dengan password yang sama.

### 4.2 Modul 2 — PPPoE: Akun Pembayaran Persisten per Pelanggan

- Pelanggan PPPoE bisa punya akun pembayaran persisten, misalnya virtual account tetap, yang terikat ke pelanggan, bukan ke 1 invoice.
- Pembayaran masuk dialokasikan dengan algoritma §12.4: masuk saldo pelanggan, bayar invoice unpaid tertua selama saldo cukup, sisa menjadi saldo prepaid, dan saldo yang cukup untuk 1 periode tanpa invoice unpaid menjadi invoice prepaid lunas.
- `getOrCreate` wajib idempotent: dipanggil 2 kali menghasilkan 1 baris akun. Dijaga constraint unik database dan transaksi, bukan cek-then-insert tanpa kunci.
- Provider yang tidak mendukung akun persisten mengembalikan error `ErrNotSupported` dengan pesan jelas, bukan diam-diam fallback ke provider lain.
- Saldo prepaid tampil di portal pelanggan dan halaman admin pelanggan. Saldo tidak pernah negatif.

### 4.3 Modul 3 — PPPoE: Validitas Langganan Eksplisit (`paid_until`)

- `paid_until` adalah tanggal inklusif layanan berbayar sampai kapan. Bukan turunan dari status invoice terakhir.
- Invoice punya `period_start` dan `period_end` inklusif. Invoice lunas memajukan `paid_until` menjadi maksimal nilai lama dan `period_end` invoice.
- Bayar awal mempertahankan anchor tanggal asal. Bayar telat dalam tenggang mempertahankan anchor. Bayar telat lewat tenggang dan sudah isolir menggeser anchor ke tanggal bayar. Algoritma lengkap dan contoh tanggal ada di §12.3.
- Cron isolir membaca `paid_until`, tenggang `CRON_GRACE_ISOLIR_DAYS` default 3 hari, garansi Modul 4, dan status pelanggan.
- Semua perhitungan periode ada di 1 fungsi murni yang ditest dengan tabel kasus: akhir bulan, Februari, tahun kabisat, anchor 29, 30, dan 31.

### 4.4 Modul 4 — PPPoE: QRIS Unik Provider + Garansi Layanan

- Pelanggan bisa punya QRIS unik provider (Midtrans, Xendit, Duitku) dengan `qris_unique_ref` yang tersimpan di `customer_payment_accounts`.
- Pembayaran via QRIS unik yang nominalnya cocok memperpanjang `paid_until` dan `service_guaranteed_until`. Nilai garansi monoton: tidak pernah mundur, dijaga di query update dengan `MAX(...)`, bukan hanya di kode aplikasi.
- `service_guaranteed_until` hasil pembayaran adalah maksimal nilai lama dan `paid_until` baru ditambah `PPPOE_SERVICE_GUARANTEE_DAYS`.
- Cron isolir wajib skip pelanggan dengan `service_guaranteed_until >= today`, walaupun invoice terlihat unpaid.
- UI pelanggan menampilkan "layanan dijamin sampai" tanggal garansi. UI admin menampilkan kolom QRIS unik dan garansi.
- Nominal webhook tidak cocok dengan nominal yang diharapkan masuk mismatch, tidak memperpanjang garansi.

### 4.5 Modul 5 — WiFi Publik SSID RTRWNET: Captive Portal QRIS menjadi Password Unik

Alur lengkapnya ditulis di §14.4. Perilaku intinya:

- Klien terhubung SSID `RTRWNET`, MikroTik hotspot redirect ke `https://billing.example.id/wifi` dengan parameter `router_id`, `ssid`, `client_ip`, `client_mac`.
- `GET /wifi` memvalidasi SSID terhadap `WIFI_ALLOWED_SSIDS`, membuat baris `captive_portal_sessions`, dan menerbitkan `session_token` HMAC dengan TTL `WIFI_SESSION_TOKEN_TTL` default 1800 detik. Format token dikunci di §16.
- `POST /api/wifi/pay/create` membuat order `source='captive_portal'`, rate limit per IP dan per MAC, batas pending order per MAC `WIFI_MAX_PENDING_ORDERS_PER_MAC` default 2.
- Paket yang tampil hanya paket hotspot dengan `available_on_captive=1`.
- Webhook lunas membuat voucher captive dengan username `W` + 8 karakter dan password unik 8 karakter tanpa `0O1lI`, `expires_at` kalender, lalu worker push hotspot user ke MikroTik.
- Password ditampilkan sekali di `GET /wifi/voucher/{orderId}` dengan peringatan simpan. Sekali tampil dijaga kolom `password_shown_at` di database, bukan hanya session browser.
- Cron `captive_sessions` meng-expire session pending lewat TTL. Cron `vouchers` merevoke voucher captive lewat tempo.

### 4.6 Modul 6 — Webhook Simulator (Admin-only, Flag-gated, Default OFF)

- Admin bisa membangun webhook sintetis untuk target order, invoice, atau akun persisten, per provider, mode `sign` atau `bypass`.
- Mode `sign` menghasilkan signature asli sehingga lulus verifikasi webhook provider itu. Mode `bypass` memakai header `X-Billas-Simulated: 1` dan hanya jalan saat flag ON.
- Dispatch wajib masuk pipeline webhook yang sama, bukan jalur pintas. Handler simulator memanggil service webhook yang sama dengan handler webhook publik, dengan penanda `simulated`.
- Riwayat run tersimpan di `simulator_runs` dengan signature di-mask. Audit `simulator.dispatch` tercatat.
- Production guard: flag ON di production tanpa `WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=true` membuat boot gagal.
- Modul ini dikerjakan paling akhir di timeline. Route-nya tetap terdaftar sejak awal dan menjawab 403 saat flag OFF, supaya kontrak route tidak berubah di tengah jalan.

### 4.7 Modul 7 — Gateway API Tester (Admin-only, Flag-gated, Default OFF, SSRF-safe)

- Admin bisa mengirim request `GET`, `POST`, `DELETE` ke endpoint provider yang masuk whitelist path per provider.
- Base URL dari config provider, bukan input. URL absolut ditolak. Body dibatasi `API_TESTER_MAX_BODY_BYTES`, timeout dibatasi `API_TESTER_TIMEOUT_SECONDS`, redirect tidak diikuti.
- Header dan body yang mengandung secret di-mask sebelum disimpan ke `api_tester_runs` dan sebelum ditampilkan.
- Provider `qris_static` tidak punya API tester dan wajib ditolak dengan pesan jelas.
- Production guard sama polanya dengan Modul 6.
- SSRF-safe dibangun dari konstruksi, bukan filter string belakangan: URL dibangun dari base config ditambah path whitelist, host tidak pernah dari input pengguna. HTTP client khusus API tester dengan `CheckRedirect` menolak redirect.
- Modul ini dikerjakan paling akhir. Route tetap ada, 403 saat OFF.

### 4.8 Modul 8 — QRIS Nominal Terkunci Kode Tetap per Pelanggan + Rekonsiliasi Manual

Ini modul inti uang Billas. Perilakunya:

- Payload QRIS statis asli merchant disimpan hanya di env `QRIS_STATIC_PAYLOAD`, tidak pernah tampil di UI, log, atau `/ready`.
- Konversi ke nominal terkunci: parse TLV, hapus Tag 63, 55, 56, 57, set Tag 01 = `12`, set Tag 54 = nominal payable, urutkan tag numerik, build, lalu tambahkan `6304` + CRC16 dari `body + '6304'`. Dua kesalahan yang wajib jadi test regresi: CRC tanpa `6304` menghasilkan QR invalid, dan Tag 54 yang ditempel setelah Tag 62 ditolak parser ketat.
- NMID dibaca dari Tag 51 sub 02. Merchant dari Tag 59. Tag 53 wajib `360`. Payload CRC rusak atau NMID kosong diperlakukan seperti payload kosong.
- **Kode tetap per pelanggan PPPoE.** Contoh normatif: Budi base 150000, kode tetap 15, payable 150015, Tag 54 TLV `5406150015`, Tag 01 `12`. Invoice bulan berikutnya payable dan `qr_string` sama persis selama base tidak berubah.
- Kode tetap unik dalam arti payable tidak boleh tabrakan lintas base dan lintas pelanggan aktif. Assign yang tabrakan ditolak dan ditampilkan ke admin.
- Harga paket berubah: QR baru dengan kode tetap yang sama, payable lama tetap bisa dicari untuk rekonsiliasi lewat riwayat invoice.
- Pelanggan berhenti: kode masuk karantina `QRIS_FIXED_CODE_QUARANTINE_DAYS` default 90 hari, tidak boleh di-assign ke pelanggan lain sebelum karantina lewat.
- **Order sekali**, hotspot dan captive, tetap memakai kode acak 101-999 dan tidak boleh tabrakan dengan payable aktif pelanggan.
- Poster brand R.NET WIFI: logo dari aset, merchant dan NMID dari payload per transaksi, nominal terkunci ditampilkan, tanpa logo bank, tanpa meniru poster bank, tanpa hardcode NMID. Flag poster OFF berarti QR polos tampil sebagai fallback.
- Pelanggan klik sudah bayar: `POST /portal/invoice/{id}/claim-paid` membuat claim menunggu verifikasi. `paid_until` tidak berubah sebelum admin konfirmasi.
- Admin cek riwayat BRImerchant, cari nominal persis, lalu konfirmasi atau tolak di antrean rekonsiliasi. Konfirmasi nominal salah wajib ditolak. Konfirmasi kedua pada claim yang sama tidak boleh memajukan tempo 2 kali.
- Double-pay terkonfirmasi tanpa invoice unpaid menjadi invoice prepaid lunas dan tempo maju 1 periode.
- Claim nominal tidak cocok masuk unmatched, tidak bisa konfirmasi langsung.
- Notification listener fase 2 tetap OFF. Endpoint ada, 403 saat OFF, HMAC salah 401 saat ON, notifikasi dobel hanya 1 yang matched, nominal ambigu masuk unmatched.
- Verifikasi lapangan wajib sebelum rilis: QR 150015 hasil Billas ter-scan minimal 2 aplikasi pembayaran, merchant benar, nominal terkunci, dan pembayaran nominal kecil nyata muncul di riwayat BRImerchant dengan nominal gross persis payable.


### 4.9 Modul 9 — BurstCalc Terpadu: Hitung Burst, Preset Paket, Snippet, Apply Profil dan Queue

Modul 9 adalah peleburan penuh BurstCalc ke Billas. Bukan tautan ke app lain, bukan iframe, bukan container kedua. Perilaku normatifnya:

- **Kalkulator admin-only, default ON.** Input upload dan download terpisah. UI menerima nilai plus satuan `kbps` atau `Mbps`; Mbps boleh desimal maksimum 3 angka di belakang koma dan dikonversi persis ke integer kbps, contoh 1,5 Mbps = 1500 kbps dan 512 kbps tetap 512. API hanya menerima integer kbps. Rasio burst per arah 100-400 persen default 200. Threshold 10-95 persen default 75, limit-at 1-100 persen default 50, burst-time 1-60 detik default 8, priority 1-8 default 8. Threshold, limit-at, burst-time, dan priority dipakai bersama 2 arah di v1.0; ini keputusan sadar, bukan kebetulan. Per arah hanya max dan rasio burst yang terpisah.
- **1 sumber hitung.** Rumus integer §12.9 menghasilkan 1 `CalcResult`. Snippet, simpan ke paket, dan apply semuanya dari hasil itu. Apply selalu hitung ulang di server dari input, tidak pernah menerima string `rate-limit` bebas dari browser.
- **Contoh emas.** Upload 5M, download 10M, rasio 200 persen, threshold 75 persen, limit-at 50 persen, burst-time 8, priority 8 menghasilkan `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k`. Urutan selalu upload lalu download, mengikuti `rx` lalu `tx` RouterOS.
- **Preset di SQLite.** Preset bawaan 5M/10M, 10M/20M, 15M/30M, 25M/50M dalam format upload/download. Preset pengguna maksimum 100, nama unik case-insensitive, tersimpan di `burst_presets`. Tidak ada `localStorage`, tidak ada export dan import preset di v1.0, tidak ada UUID browser. ID preset adalah ID database.
- **Terikat paket Billas.** Dari halaman paket, admin membuka BurstCalc dengan paket terpilih. Simpan ke paket menulis kolom numerik rate dan snapshot `packages.rate_limit` dalam 1 transaksi, audit `package.rate_updated`. Simpan ke paket **tidak** mengubah router. Status paket menampilkan 3 keadaan yang tidak boleh dicampur: tersimpan di Billas, belum diterapkan ke router, terverifikasi di router beserta waktu dan router terakhir.
- **Snippet 7 jenis, terpisah.** `rate-limit`, profil PPP, profil Hotspot, Simple Queue, RADIUS `Mikrotik-Rate-Limit`, PPP secret IP statis, dan DHCP lease statis. Snippet IP statis PPP dan DHCP adalah 2 output berbeda, bukan 1 field gabungan. Snippet yang butuh username, IP, MAC, atau target queue hanya dibuat jika field itu valid; jika belum, output kosong dan UI menyebut field yang kurang. Tidak ada perintah setengah jadi berisi placeholder yang bisa terlanjur ditempel ke router.
- **Nama snippet terpisah dari nama target.** `snippet_name` pola aman `A-Za-z0-9._-` maksimum 64, default slug kode paket. Target apply dipilih dari daftar RouterOS dan namanya boleh mengandung spasi, contoh profil existing `Paket 10M`. Nama target tidak pernah diketik bebas saat apply.
- **Apply default OFF.** `FEATURE_BURSTCALC_APPLY=false` adalah keadaan rilis. Kalkulator, preset, snippet, daftar target baca, dan cek drift tetap jalan. Apply dan restore menjawab 403 saat flag OFF. Menyalakan apply hanya lewat env dan restart, tidak lewat toggle settings.
- **Apply hanya update existing.** Target sah: profil PPP mengubah `rate-limit`, profil Hotspot mengubah `rate-limit`, Simple Queue mengubah 6 field `max-limit`, `burst-limit`, `burst-threshold`, `burst-time`, `limit-at`, `priority`. Tidak ada create, tidak ada delete, queue dinamis ditolak, profil `default` butuh centang konfirmasi ekstra.
- **Model field, bukan 1 string.** Nilai lama, nilai baru, diff, optimistic concurrency, read-back, dan restore memakai objek field kanonik §12.9. Simple Queue tidak dipaksa masuk 1 string. Profil dengan `rate-limit` kosong adalah nilai lama sah dan restore mengembalikannya ke kosong.
- **Konfirmasi berbasis diff dan password.** Modal apply menampilkan router, jenis target, nama target, `.id`, dan diff per field nilai lama menuju nilai baru. Admin wajib mengetik nama target persis dan memasukkan ulang password admin. Ini step-up auth karena apply mengubah layanan semua user pada profil itu.
- **Idempotensi di database.** Form apply membawa `client_request_id` yang dibuat server saat form dirender, bukan `crypto.randomUUID()` browser. `burst_journal.client_request_id` unik. Klik ganda dengan payload sama mengembalikan hasil run yang sama. Request ID sama dengan payload berbeda ditolak 409.
- **Read-back kanonik.** Sesudah set, app membaca ulang target dan membandingkan bentuk kanoniknya, bukan string mentah. `5000k` sama dengan `5M`, `8` sama dengan `8s`, kosong sama dengan default yang setara. Mismatch berarti status gagal terverifikasi, bukan sukses semu, dan journal menyimpan nilai mentah sebelum dan sesudah untuk diagnosis.
- **Restore tidak menimpa perubahan baru.** Restore hanya jalan jika nilai router saat ini masih sama kanonik dengan nilai hasil apply journal itu. Jika sudah diubah orang lain, restore ditolak 409 dan diff ditampilkan. Restore membuat journal baru yang menunjuk journal asal.
- **Journal di SQLite.** Apply dan restore selalu tercatat. Hitung biasa hanya tercatat jika admin menekan simpan ke journal atau simpan ke paket, supaya journal tidak banjir oleh ketikan. Journal hitung dibersihkan cron `logs` setelah 180 hari. Journal apply dan restore tidak dihapus cron v1.0.
- **Cek drift paket.** Tombol cek router pada paket membaca target bernama `packages.profile_name` di router terpilih dan membandingkan kanonik dengan `packages.rate_limit`. Hasilnya hanya badge: sinkron, beda, target tidak ditemukan, router tidak terjangkau. Cek drift tidak pernah memperbaiki diam-diam.
- **Kredensial router yang sama.** Apply memakai baris `routers` dan password terenkripsi Billas. Tidak ada user API BurstCalc terpisah dan tidak ada password API kedua. Jika router memakai TLS dengan `tls_insecure=1` tanpa fingerprint pin, apply ditolak. Aturan TLS lengkap §12.9 dan Bab 16.
- **Salin snippet tidak bergantung secure context.** Snippet tampil di textarea readonly. Tombol salin memakai Clipboard API jika tersedia, fallback select dan salin manual jika origin HTTP privat tidak menyediakan Clipboard API. Unduh `.rsc` dibuat server. Alur tidak boleh mati hanya karena browser menolak clipboard.

### 4.10 Modul 10 — Remote Privat ZeroTier: Fitur Test Admin, Default OFF, Belum Terverifikasi

Modul 10 bukan tunnel publik dan bukan pengganti cloudflared. Ini jalur privat supaya admin membuka Billas yang sama dari HP lewat network ZeroTier, terutama untuk memeriksa dashboard, pelanggan, rekonsiliasi, dan BurstCalc saat jauh dari LAN. Statusnya jujur: **dirancang, belum ditest di perangkat, default OFF**.

- **Topologi resmi test.** ZeroTier jalan di host RouterOS, interface `zt1`, IP router dipin contoh `10.2.187.15`, IP HP dipin contoh `10.2.187.20`. Admin membuka `http://10.2.187.15:8081`. RouterOS DNAT hanya dari `10.2.187.20/32` masuk `zt1` menuju container Billas `172.18.0.2:8080`. Angka IP adalah contoh normatif, diganti IP pin nyata saat spike. Detail rule §17.8.
- **Tidak ada proses ZeroTier di app.** Binary Billas tidak join network ZeroTier, tidak menyimpan network ID atau identity ZeroTier, dan tidak membuka tunnel. Yang dibangun di app hanya guard ingress, cookie session HTTP privat, audit ingress, dan status di dashboard. Sisanya konfigurasi RouterOS.
- **Default OFF di 2 lapis.** `FEATURE_ZEROTIER_REMOTE=false` di env dan rule DNAT tidak dipasang atau dinonaktifkan. Menyalakan hanya 1 lapis tidak cukup untuk akses: DNAT tanpa flag ditolak app, flag tanpa DNAT tidak terjangkau network.
- **Admin-only secara konstruksi.** Dari ingress ZeroTier hanya boleh `/health`, `/admin/login`, `/admin/*`, dan static asset yang dibutuhkan halaman admin. Portal pelanggan, `/wifi`, `/api/pay/*`, `/api/webhook/*`, dan `/internal/cron/run` ditolak 403 dari ingress ini. Webhook gateway tidak pernah lewat ZeroTier.
- **`APP_URL` tidak berubah.** `APP_URL` tetap hostname publik untuk webhook dan tautan pembayaran. Halaman admin wajib memakai URL relatif supaya navigasi, form, dan redirect login tetap di origin ZeroTier dan tidak melompat ke hostname publik.
- **Cookie session khusus.** Login lewat HTTP privat memakai cookie `billas_session_zt` tanpa atribut Secure, HttpOnly, SameSite=Lax, dan baris `sessions.ingress='zerotier'`. Login publik HTTPS tetap `billas_session` dengan Secure. Session ZeroTier tidak diterima sebagai session publik dan sebaliknya. Umur session ZeroTier maksimum 8 jam.
- **Source IP adalah identitas network, bukan pengganti login.** App hanya menerima source dalam `ZEROTIER_REMOTE_ALLOWED_SOURCES`. Di luar daftar ditolak 403 sebelum login. Login admin, CSRF, rate limit, dan step-up password apply tetap berlaku penuh. Member ZeroTier lain yang tidak ada di daftar tidak bisa membuka halaman login sekalipun.
- **Tanpa masquerade.** Rule DNAT tidak boleh ditambah srcnat masquerade, karena app harus melihat IP ZeroTier HP asli untuk allowlist, rate limit, dan audit. Jika spike membuktikan source IP tidak terlihat asli, Modul 10 tidak dinyatakan lulus.
- **Bukan jalur pelanggan dan bukan jalur captive.** Pelanggan tetap hostname publik atau walled-garden lokal. ZeroTier tidak diiklankan ke pelanggan dan tidak masuk poster, portal, atau tautan pembayaran.
- **Batas arsitektur dinyatakan.** Jalur ini dirancang untuk RouterOS arm64 dengan package `zerotier` dan `zt1` running, contoh RB5009. CHR x86 dan target lain tidak diasumsikan punya package itu. Jika package tidak ada, Modul 10 tetap OFF di target itu dan tidak diganti container ZeroTier pihak ketiga di v1.0.
- **Kriteria naik status.** Modul 10 hanya boleh disebut terverifikasi setelah spike §17.8.6 lulus semua: source IP asli, login dan cookie, route terlarang 403, member lain ditolak, reboot router pulih, dan mematikan flag atau rule benar-benar memutus akses. Sampai itu, UI settings dan dashboard wajib menampilkan label `ZeroTier remote: test, belum terverifikasi` saat flag ON.

---


### 4.11 Modul 11 — Monitoring Terpadu Nodara-NMS: Status ODP, Telemetri, dan ONU dalam 1 Mesin

Modul 11 adalah peleburan penuh Nodara dan NMS ke Billas menjadi 1 mesin monitoring. Bukan app kedua, bukan container kedua, bukan database kedua, bukan sinkronisasi billing antar-app, dan bukan 2 poller yang membaca sesi yang sama dengan 2 kesimpulan. Pembagian kuasanya tegas: **Nodara pemilik presence PPPoE, denominator, status node, topologi, dan peta. NMS pemilik telemetri MikroTik, perangkat OLT dan ONU, klien statis, dan backup RouterOS. Keduanya berbagi pelanggan, router, event, outbox, snapshot, dan SSE yang sama.** Pelanggan, router, session, audit, dan backup database yang dipakai adalah milik Billas. Perilaku normatifnya:

**Sumber data dan batas kuasa**

- **Kolektor baca saja, user terpisah.** Kolektor presence membaca RouterOS lewat REST API dan kolektor telemetri membaca lewat API binary, keduanya dengan user khusus `nodara-read`, group policy `read,api,rest-api,test` tanpa `write`, `policy`, `reboot`, `ftp`, `ssh`, `telnet`, `winbox`, dan `sensitive`, dibatasi `address=172.18.0.2/32`. Policy `test` hanya untuk ping dari router. Kolektor SNMP membaca OLT dengan community baca terenkripsi di database. Jalur tulis billing dan BurstCalc tetap API binary 8728/8729 dengan user `billing-api`. Kompromi kredensial monitoring tidak memberi kuasa mengubah router, dan kompromi jalur billing tidak otomatis memberi kredensial monitoring. Dua pengecualian tulis, reboot ONU dan backup RouterOS, berflag OFF dan berkredensial sendiri di bawah.
- **2 request, hemat CPU.** Sesi aktif: `GET /rest/ppp/active?.proplist=name,service,address,caller-id,uptime` tiap `NODARA_POLL_ACTIVE_SEC` default 10 detik adaptif sampai 30 detik. Secret: `GET /rest/ppp/secret?.proplist=name,service,profile,disabled,comment,last-logged-out` tiap `NODARA_POLL_SECRET_SEC` default 600 detik. Hanya `service=pppoe` yang diteruskan ke inti. Kontrak lengkap §12.11.
- **Diff di memori, tulis hanya perubahan.** Polling tanpa perubahan tidak menulis database sama sekali. Ini syarat hidup di disk eksternal router: poller 10 detik yang menulis tiap siklus akan menggerus disk dan mengunci SQLite dari jalur uang.
- **Polling gagal bukan semua offline.** Timeout, JSON rusak, respons kosong saat sebelumnya berisi sesi, atau HTTP error diperlakukan sebagai polling gagal: status pelanggan tidak berubah, banner data basi tampil, interval adaptif naik, event `sync_putus` dibuat 1 kali per episode dan `sync_pulih` 1 kali saat pulih. Diff pertama setelah pulih ditandai hasil pemulihan, bukan burst gangguan baru. Router reboot tidak boleh berubah menjadi notifikasi massal palsu.
- **Secret baru tidak membuat customer uang.** Username PPPoE di router yang belum ada di `customers` masuk daftar belum terpetakan beserta status online-nya. Admin yang membuat customer billing atau menghubungkannya. Monitoring tidak pernah membuat baris `customers`, invoice, atau kode tetap otomatis.
- **Secret hilang tidak menghapus pelanggan.** `secret_seen_at` berhenti diperbarui, pelanggan ditandai hilang dari secret, dan keluar dari denominator setelah 2 sinkron secret berturut-turut tidak terlihat. Data uang dan titiknya tetap ada.
- **Sesi ganda dicatat, bukan ditebak.** Username dengan 2 sesi aktif: `session_count=2`, status online, tanda sesi ganda tampil. Satu sesi putus saat sesi lain masih ada bukan offline.

**Denominator dan mesin status**

- **Eligible** untuk denominator ODP jika semua benar: `customers.status='active'`, tidak sedang isolir efektif, `secret_enabled=1`, secret masih terlihat pada sinkron terakhir, `ikut_hitung=1`, sudah ter-assign ke ODP, dan customer tidak berhenti. Pelanggan isolir karena belum bayar tidak boleh membuat ODP terlihat down. Garansi layanan yang masih aktif berarti belum isolir efektif, jadi pelanggan tetap eligible.
- **Status ODP** dengan ambang env §12.11: `abu` jika eligible 0 atau data router basi lebih dari 3 kali interval efektif. `hijau` jika eligible minimal 1 dan offline 0. `kuning` jika offline minimal 1 tetapi persen offline di bawah 50, atau offline di bawah 3 dan persen di bawah 75. `kuning_tua` jika persen offline minimal 50 tetapi belum memenuhi merah, termasuk ODP kecil 2 dari 2 offline. `merah` jika eligible minimal 3, persen offline minimal 75, dan kondisi bertahan `NODARA_STATUS_HOLD_SEC` default 20 detik.
- **Burst adalah label keyakinan, bukan syarat mutlak.** Minimal 50 persen eligible berubah offline dalam jendela 120 detik berlabel **diduga down serentak**. Persen memenuhi merah tetapi putusnya bertahap berlabel **diduga down bertahap**. Keduanya merah setelah hold. Flap pulih sebelum hold selesai membatalkan kandidat merah dan tidak mengirim notifikasi down.
- **Agregasi induk memakai denominator gabungan** semua pelanggan eligible di bawah ODC, PON, dan OLT dengan ambang persen yang sama. Node gangguan tertinggi adalah node merah yang induknya tidak merah, dan node itulah yang ditonjolkan di dashboard dan notifikasi, bukan 12 ODP anaknya satu per satu.
- **Mode perawatan tidak mengubah warna.** Ia hanya menahan notifikasi node dan turunannya serta memberi badge perawatan. Event tetap dicatat.
- **Label kepastian, bukan ganti warna.** Tanpa data ONU yang terhubung, status berlabel dugaan dari PPPoE dan UI serta notifikasi memakai kata diduga. Jika mayoritas pelanggan offline eligible pada node punya ONU terhubung yang juga offline atau LOS, label naik menjadi terkonfirmasi ONU. Jika mayoritas ONU-nya justru online, label menjadi bertentangan dan UI menyuruh memeriksa PPPoE, bukan fiber. Rumus warna dan denominator tidak berubah oleh data ONU di v1.0, supaya perilaku revisi 1.3 yang sudah ditest tidak bergeser diam-diam.

**Topologi, peta, dan mentitik**

- **Hierarki node** hanya `olt -> pon -> odc -> odp`. ODP boleh langsung di bawah PON jika tidak ada ODC. Siklus parent ditolak. Node dan pelanggan harus satu `router_id`. Node beranak atau berisi pelanggan tidak bisa dihapus, hanya soft delete setelah kosong.
- **Topologi dan peta dari data yang sama.** Pohon topologi dan peta GPS membaca snapshot yang sama, diperbarui delta SSE yang sama. Tidak ada 2 sumber status yang bisa berbeda.
- **Peta Leaflet di-vendor**, bukan CDN: file JS dan CSS Leaflet masuk embed static binary, lisensinya dicatat di repo. Tiles jalan OpenStreetMap dan satelit Esri dimuat browser admin dari internet. Tiles mati tidak boleh membuat topologi, daftar pelanggan, dan event ikut mati: penanda tetap tampil di atas latar kosong dengan pesan tiles tidak terjangkau.
- **Mentitik 3 cara:** klik peta, GPS browser, dan paste koordinat atau link peta. GPS browser hanya tersedia di HTTPS, jadi lewat hostname publik tombol GPS jalan, lewat ZeroTier HTTP tombol diganti penjelasan dan paste. Akurasi GPS di atas 50 meter diberi peringatan dan admin wajib mengonfirmasi.
- **Waris wilayah radius 300 meter.** Titik baru mencari titik berwilayah terdekat dalam `NODARA_WILAYAH_INHERIT_RADIUS_M` dengan haversine dari cache memori. Ketemu, wilayah diwarisi sebagai saran. Tidak ketemu, cache geocode dicek lalu geocoder Nominatim dipanggil maksimal 1 kali per mentitik dan maksimal 1 per detik global. Koreksi manual menyalakan `wilayah_manual=1` dan tidak boleh ditimpa sinkronisasi atau geocoding. Geocoder gagal tidak menggagalkan penyimpanan titik.
- **Suffix titik berdempetan radius 30 meter.** Titik sejenis, wilayah sama, dalam `NODARA_SUFFIX_RADIUS_M` mendapat suffix urutan kosong, A, B, C sampai Z lalu AA. Suffix lama tidak bergeser dan tidak dipakai ulang untuk titik lain pada grup yang sama selama titik lama masih ada.
- **Kode tampil ODP** dibentuk `ODP-<slug-wilayah>-<urut 2 digit><suffix>`, contoh `ODP-HUJUNG-BARAT-03A`. `urut_wilayah` disimpan dan tidak dihitung ulang dari jumlah baris, supaya menghapus ODP tidak menggeser kode ODP lain yang sudah ditempel di lapangan.

**Event, notifikasi, dan role operator serta viewer**

- **Event log retensi 90 hari:** online, offline, node down, node pulih, sync putus, sync pulih, ONU online dan offline, Rx lemah, statis online dan offline, OLT sync putus dan pulih, telemetri putus dan pulih, backup router sukses dan gagal, dengan jumlah terdampak dan total pelanggan. Pembersihan harian bertahap per 1.000 baris oleh task cron `nodara_cleanup`. Hitung DC hari ini di dashboard diturunkan dari event offline hari berjalan per jenis, bukan tabel penghitung kedua.
- **Notifikasi dari outbox, bukan kirim langsung.** Mesin status membuat event dan pesan kanonik, `dedup_key` memakai identitas episode, kanal Telegram dan webhook generik dipilih menurut severity, cooldown per kanal dan node default 900 detik, retry 30, 120, 600, 1800, 3600 detik maksimal 5 percobaan. Event pulih dikirim jika event down episode yang sama pernah terkirim, walaupun masih cooldown. Secret kanal hanya dari env, database hanya menyimpan `secret_ref` seperti `env:TELEGRAM_BOT_TOKEN`.
- **Role `operator` dan `viewer` khusus Modul 11.** Viewer murni membaca dashboard, peta, topologi, daftar pelanggan, perangkat, ONU, statis, dan event. Operator membaca yang sama ditambah aksi jaringan terbatas: ping dari router, reboot ONU jika flag ON, dan link atau lepas ONU manual. Keduanya tidak bisa membuka billing, BurstCalc, settings, rekonsiliasi, backup router, lisensi, dan tidak bisa mengubah titik, mapping ODP, node, atau perangkat. Ini untuk teknisi lapangan yang perlu melihat ODP mana yang down dan memeriksa ONU tanpa memegang kuasa uang.
- **Import dan export CSV titik** dengan laporan per baris: baris gagal dilaporkan nomor dan alasannya, baris benar tetap bisa diterapkan setelah pratinjau. Export menetralkan formula spreadsheet.
- **Default ON, belum terkonfigurasi tidak menjatuhkan billing.** `FEATURE_NODARA=true` adalah keadaan rilis, tetapi jika `NODARA_REST_PASS` kosong kolektor presence dan telemetri tidak jalan, `/ready` melaporkan `nodara` sebagai `not_configured`, dan dashboard menampilkan banner cara mengaktifkan. Belum ada OLT berarti kolektor SNMP diam dan berstatus `not_configured`, bukan error. Billing, BurstCalc, dan captive tidak terpengaruh. Menyalakan kolektor RouterOS butuh user monitoring di router §17.6.3 dan env terisi, bukan toggle UI saja.

**Telemetri MikroTik dari NMS**

- **1 koneksi API binary read-only per router.** Kolektor telemetri login sebagai `nodara-read` ke host dan port API baris `routers`, membaca tiap `TELEMETRY_POLL_SEC` default 10 detik: counter interface `pppoe-in`, counter dan target Simple Queue, resource CPU RAM uptime versi board, dan counter interface WAN pilihan admin. Ia tidak membaca `ppp/active` dan tidak menentukan online PPPoE, karena itu kuasa kolektor presence. Kegagalan telemetri membuat rate dan resource basi berlabel, bukan pelanggan offline.
- **Rate DL/UL per pelanggan di memori.** Selisih counter interface dibagi selang waktu menjadi bps upload dan download, ditampilkan di daftar pelanggan, detail, dan snapshot. Counter mundur karena interface dibuat ulang menghasilkan rate 0 pada siklus itu, bukan angka negatif atau lonjakan palsu. Rate tidak ditulis ke database per siklus. Pelanggan offline rate-nya 0 dan interface-nya tidak ada, itu keadaan normal.
- **Trafik WAN dan riwayat harian.** Interface WAN dipilih per router di form router, kosong berarti kartu WAN menampilkan belum dipilih. Rate WAN sekarang dari selisih counter, akumulasi byte harian disimpan `bw_daily` dan ditampilkan grafik 80 hari. Counter WAN mundur ditangani sebagai reset, bukan pengurangan.
- **Resource router.** CPU, RAM bebas dan total, uptime, versi RouterOS, dan board tampil di kartu perangkat. Ambang warna CPU dan RAM hanya tampilan, tidak membuat event dan tidak mengirim notifikasi di v1.0.
- **Ping situs dan ping manual.** Daftar server ping maksimal 8 dari settings, diping bergiliran dari router, hasilnya latensi dan status di kartu perangkat. Ping manual ke IP atau hostname pelanggan dijalankan admin atau operator dari router yang dipilih, dibatasi rate limit dan teraudit. Ping gagal tidak mengubah presence siapa pun.
- **Terakhir logout.** Sinkron secret membaca `last-logged-out` dan menampilkannya di detail pelanggan sebagai pelengkap `last_offline_at` hasil diff presence. Jika keduanya beda, yang ditampilkan sebagai waktu offline adalah hasil diff, `last-logged-out` berlabel data router.

**OLT dan ONU dari NMS**

- **Perangkat OLT adalah baris database, node OLT adalah topologi.** Tabel `olts` menyimpan host, port SNMP, profil, dan community terenkripsi. Node `type='olt'` di topologi boleh menunjuk baris OLT itu lewat `olt_device_id`. Menghapus perangkat OLT tidak menghapus topologi, dan sebaliknya. OLT terikat 1 router untuk korelasi pelanggan.
- **Profil SNMP multi-vendor, jujur soal verifikasi.** Profil bawaan: HSGQ EPON, HIOSO EPON, dan profil generik BDCOM, VSOL, C-Data, Fiberhome sebagai titik awal OID. Profil hanya boleh berlabel terverifikasi jika ada fixture walk nyata di test. OLT GPON, termasuk keluarga HSGQ G02, tidak diklaim didukung sampai scan dan deepscan di perangkat nyata menghasilkan pemetaan OID yang disimpan sebagai profil custom per OLT dan dibuktikan fixture. UI menampilkan label terverifikasi atau belum terverifikasi per profil.
- **Scan, deepscan, diag adalah alat admin.** Scan mencoba profil bawaan dan melaporkan mana yang menjawab masuk akal. Deepscan me-walk subtree terbatas untuk menemukan tabel ONU. Diag menampilkan ringkasan sysInfo dan hitungan ONU per profil. Ketiganya admin-only, dibatasi waktu dan jumlah OID, hasilnya tidak mengubah konfigurasi OLT dan tidak menyimpan community ke log.
- **ONU terdaftar dari hasil walk.** SN, MAC, nama, status, Rx, Tx bila ada, jarak bila ada, dan IP bila ada disimpan `onu_devices` per OLT dan index. ONU yang hilang dari walk ditandai offline sesudah 2 siklus hilang, barisnya tidak dihapus supaya riwayat dan link pelanggan tidak putus. Walk gagal adalah OLT sync putus, bukan semua ONU offline.
- **Rx dan sebab offline.** Ambang Rx lemah default -25 dBm dan LOS default -27 dBm dari env dan settings. Sebab offline per pelanggan diturunkan fungsi murni: ONU LOS atau Rx di bawah ambang LOS berarti diduga fiber atau daya optik, Rx lemah berarti peringatan daya, ONU online tetapi PPPoE offline berarti diduga modem, PPPoE, atau akun, tanpa data ONU berarti belum diketahui. Sebab adalah label bantu, bukan vonis.
- **Riwayat Rx hemat.** Sampel Rx disimpan hanya jika berubah minimal 0,5 dB dari sampel terakhir atau sudah 10 menit sejak sampel terakhir, retensi 7 hari. Grafik Rx per ONU membaca tabel itu. Menulis Rx tiap siklus untuk semua ONU dilarang, alasannya sama dengan diff presence: disk router dan kunci SQLite.
- **Korelasi pelanggan ke ONU.** Link manual admin atau operator selalu menang. Otomatis hanya dari MAC `caller-id` sesi PPPoE yang sama persis dengan MAC ONU pada router dan OLT yang sama, dan hanya jika MAC itu unik di kedua sisi. SN dipakai untuk menampilkan dan mencari, bukan menebak pelanggan. Korelasi otomatis yang bertabrakan dengan link manual dibuang dan dicatat di log, bukan menimpa.
- **Reboot ONU berflag OFF.** `FEATURE_ONU_REBOOT=false` adalah keadaan rilis. Menyalakannya butuh community tulis terpisah per OLT yang terenkripsi, konfirmasi nama ONU, rate limit, dan audit. Admin dan operator boleh, viewer tidak. Reboot yang gagal SNMP dilaporkan gagal, tidak di-retry otomatis.
- **Buka web ONU dan WhatsApp.** Detail pelanggan menampilkan tautan web ONU dari IP sesi dan port serta skema per OLT untuk admin, operator, dan viewer, tanpa kredensial di URL. Tautan WhatsApp dari nomor HP pelanggan hanya untuk admin, karena nomor HP tidak masuk snapshot operator dan viewer.

**Klien IP statis dari NMS**

- **Endpoint statis bukan customer uang kedua.** Tabel `monitored_endpoints` menyimpan nama, IP, queue, label, catatan, titik, dan ODP opsional. Ia boleh menunjuk customer billing existing jika orangnya sama, boleh berdiri sendiri untuk perangkat non-PPPoE. Ia tidak membuat invoice, tidak masuk denominator ODP, dan tidak mengubah status node. Statusnya tampil di daftar statis dan sebagai penanda peta terpisah.
- **Online statis dari ping router.** Ping bergiliran per batch dari router pemilik endpoint, 2 kali gagal berturut-turut baru offline dan membuat event, 1 kali berhasil langsung online. Rate DL/UL dari counter queue yang namanya cocok, queue tidak ketemu berarti rate kosong berlabel, bukan error. Queue dinamis PPPoE tidak pernah dianggap queue statis.
- **Label dan catatan monitoring pelanggan.** `monitor_label` dan `monitor_note` di customer adalah padanan label dan note NMS, terpisah dari nama dan catatan billing. Paket pelanggan tetap `package_id` billing, tidak ada kolom paket monitoring kedua. Koordinat tetap kolom titik customer yang sudah ada.

**Backup konfigurasi RouterOS dari NMS**

- **Beda nama, beda isi, beda folder.** Backup database Billas di `/data/backups/` dan backup konfigurasi RouterOS di `/data/mtbackup/` tidak pernah dicampur di UI, CLI, atau retensi. Halaman backup router berlabel jelas konfigurasi RouterOS.
- **Default OFF, kredensial sendiri.** `FEATURE_ROUTER_BACKUP=false` adalah keadaan rilis. Menyalakannya butuh user `billas-backup` policy `api,read,write,ftp` per router yang password-nya terenkripsi di baris router. Kolektor monitoring tidak pernah memakai kredensial ini, dan backup tidak pernah memakai `billing-api`.
- **Export tanpa secret.** Perintah export tidak memakai `show-sensitive`, jadi file tidak memuat password. Konsekuensinya dinyatakan di UI: restore file ini mengembalikan konfigurasi tanpa secret, secret diisi ulang manual. File tetap dianggap sensitif karena memuat topologi dan alamat jaringan: folder 0700, file 0600, unduh admin-only dan teraudit, operator dan viewer tidak bisa melihat daftarnya.
- **Manual dan terjadwal.** Admin menjalankan sekarang per router, atau jadwal harian dan mingguan per router dengan jam dan retensi jumlah file. Cron memeriksa jadwal tiap menit. Gagal export, gagal FTP, atau file kosong tercatat status gagal dengan error ter-mask dan event, file parsial dihapus, file remote di router selalu dibersihkan sesudah unduh atau gagal.

**Lisensi dan mode demo dari NMS**

- **Lisensi opsional, default OFF.** `FEATURE_LICENSE=false` adalah keadaan rilis dan instalasi sendiri tidak dibatasi apa pun. Jika ON untuk distribusi, kunci lisensi mengikat App ID instalasi, tier, dan masa berlaku, diverifikasi HMAC. Batas tier hanya menolak menambah atau mengaktifkan router dan OLT melebihi kuota. Lisensi kedaluwarsa atau tidak valid tidak mematikan billing, tidak menghentikan monitoring perangkat existing, dan tidak mengunci data. Secret HMAC disuntikkan saat build distribusi, bukan env yang bisa diganti pengguna, dan lisensi dinyatakan pagar distribusi ringan, bukan keamanan.
- **Mode demo hanya non-produksi.** `MONITORING_DEMO=true` mengganti data kolektor dengan data sintetis di memori untuk demo dan tangkapan layar, berlabel DEMO besar di UI, tanpa menulis presence, event, atau riwayat ke database. Di production nilai `true` membuat boot gagal.

**Yang sengaja tidak diduplikasi**

| Kemampuan NMS | Keputusan unifikasi |
|---|---|
| Buat dan hapus PPPoE secret dari monitoring | Tidak ada route-nya. Buat pelanggan lewat billing yang mengantrekan pembuatan secret, hapus lewat status berhenti billing |
| Ganti profile pelanggan dari monitoring | Tidak ada route-nya. Ganti paket lewat billing, apply rate profil lewat BurstCalc dengan diff dan password ulang |
| Daftar profile PPP | Dibaca dari sinkron secret sebagai informasi pilihan di form pelanggan, bukan sumber kebenaran kedua |
| Login, user, dan session sendiri | Memakai user, session terikat ingress, dan CSRF Billas. Seed admin bawaan dan password lemah NMS tidak dipakai |
| File JSON config, clients, offline, bw, rxhist, sessions | Semua menjadi tabel SQLite Billas §11.2. Tidak ada state file kedua yang bisa beda isi dengan database |
| Tema dan widget dashboard | Tidak dipakai. Sistem desain Bab 15 dan brand settings yang sudah ada |
| Notifikasi hanya saat dashboard terbuka | Diganti outbox Telegram dan webhook yang sudah ada, ditambah bunyi browser opsional saat dashboard terbuka |

## 5. Prinsip Desain v1.0

1. **Aturan uang ditulis sebagai fungsi murni yang bisa ditest.** Periode, alokasi saldo, kode tetap, dan QRIS TLV tidak bergantung HTTP dan tidak bergantung database untuk diuji.
2. **Kontrak dokumen ini adalah syarat rilis.** Skema database, env, route dan status code, JSON polling, nama aksi audit, dan format keamanan Bab 16 tidak diganti diam-diam saat coding.
3. **Skema database additive setelah v1.0.** Perubahan skema berikutnya hanya menambah tabel dan kolom nullable. Tidak ada `DROP` kolom dan tidak ada ubah makna kolom lama tanpa versi mayor baru.
4. **Fail-safe by default.** Modul 6, Modul 7, dan notification listener default OFF. Production guard fail-fast. Payload QRIS kosong membuat `/ready` tidak sehat untuk `qris_static` dan pembuatan QR gagal dengan pesan jelas, tetapi boot tetap lulus dan gateway lain tetap jalan.
5. **Secret tidak pernah keluar backend.** Payload QRIS, secret gateway, password router, password voucher, signature webhook, dan token cron tidak ke UI, tidak ke log, tidak ke `/ready`. Masking dilakukan di titik simpan, bukan hanya di titik tampil.
6. **Stdlib dulu.** Dependensi eksternal baru wajib punya alasan tertulis di Bab 8: masalah apa, kenapa stdlib tidak cukup, tambahan size berapa.
7. **1 proses, banyak goroutine, batas jelas.** HTTP, worker, dan cron ticker punya `context` sendiri, bisa dimatikan bersih saat SIGTERM, dan tidak saling memblokir. Worker yang macet tidak boleh membuat portal ikut macet.
8. **SQLite ditulis serial, dibaca bebas.** 1 jalur tulis yang terkendali, WAL untuk baca. Lihat §11.4.
9. **Waktu selalu Asia/Jakarta.** `TZ` dihormati, tzdata di-embed, tanggal bisnis tidak pernah dihitung dari UTC diam-diam.
10. **Setiap keputusan yang mengurangi scope ditulis.** Tidak ada modul hilang diam-diam. Jika scope dipotong, dokumen ini diperbarui lebih dulu.
11. **1 app berarti 1 state.** Preset, journal, session, audit, kredensial router, dan paket BurstCalc hidup di SQLite Billas. Fitur baru tidak boleh membawa database, token, atau penyimpanan browser sendiri.
12. **Simpan, terapkan, dan terverifikasi adalah 3 keadaan berbeda.** UI tidak boleh menampilkan tersimpan di Billas seolah sudah berlaku di router.
13. **Ingress dikenali dan dibatasi per jalur.** Publik lewat tunnel, captive lewat lokal, admin privat lewat ZeroTier test, cron lewat internal. Route yang sah di 1 jalur belum tentu sah di jalur lain.
14. **Fitur belum terverifikasi diberi label belum terverifikasi.** Remote ZeroTier tidak naik status hanya karena rule berhasil ditulis. Bukti spike yang menaikkan statusnya.
15. **Monitoring tidak menulis uang, dan hampir tidak menulis perangkat.** Kolektor Modul 11 read-only terhadap RouterOS dan OLT dan tidak mengubah `paid_until`, saldo, invoice, atau status isolir. Denominatornya membaca keadaan billing, bukan sebaliknya. Satu-satunya tulisan perangkat adalah reboot ONU dan backup RouterOS, berflag OFF dan teraudit.
16. **Data basi ditampilkan sebagai data basi.** Polling gagal, tiles mati, dan geocoder gagal adalah keadaan yang ditampilkan apa adanya dengan umur data, bukan disembunyikan di balik status lama yang terlihat segar.
17. **Kredensial dipisah menurut kuasa.** User API binary billing yang bisa menulis router, user monitoring yang hanya bisa membaca dan ping, user backup RouterOS, dan community SNMP baca dan tulis adalah kredensial berbeda dengan policy berbeda. Menggabungkannya demi praktis adalah regresi keamanan.
18. **Viewer melihat, operator memeriksa, admin mengubah.** Role `viewer` hanya membaca Modul 11, `operator` membaca plus ping, reboot ONU, dan link ONU manual, admin mengubah semuanya. Setiap route memeriksa role di server, menyembunyikan tombol di UI bukan pagar.
19. **1 fakta, 1 pemilik.** Presence dimiliki kolektor REST, rate dimiliki kolektor telemetri, status ONU dimiliki kolektor SNMP, uang dimiliki billing. Kolektor lain boleh menampilkan dan mengorelasikan, tidak boleh menimpa kesimpulan pemiliknya.
20. **Label kepastian jujur.** Dugaan, terkonfirmasi, dan bertentangan adalah 3 keadaan berbeda yang ditampilkan apa adanya. Data ONU yang tidak ada tidak boleh terlihat seperti data ONU yang sehat.
21. **Lisensi tidak menyandera data.** Batas komersial hanya menolak penambahan perangkat. Ia tidak pernah mematikan billing, monitoring existing, export, atau backup.

---

## 6. Arsitektur Terpadu v1.0

```text
                         ┌─────────────────────────────────────┐
                         │  Cloudflare Edge (HTTPS)            │
                         └───────────────┬─────────────────────┘
                                         │ (outbound-only tunnel)
                                         ▼
┌──────────────────────────────┐  ┌─────────────────────────────────┐
│  billas-cloudflared          │─▶│  billas (Go, 1 binary)          │
│  cloudflare/cloudflared      │  │  ├─ HTTP server :8080           │
│  TUNNEL_TOKEN                │  │  │   net/http + html/template   │
└──────────────────────────────┘  │  ├─ worker goroutine            │
                                  │  │   retry_queue, backoff       │
                                  │  └─ cron ticker (opsional)      │
                                  └───────────────┬─────────────────┘
                                                  │
               ┌──────────────────────────────────┼──────────────────────┐
               ▼                                  ▼                      ▼
     ┌──────────────────┐               ┌───────────────────────┐  ┌──────────────────┐
     │  SQLite          │               │  Payment Gateway      │  │  MikroTik API    │
     │  /data/billas.db │               │  Tripay/Midtrans/     │  │  hotspot + PPPoE │
     │  WAL, backup     │               │  Xendit/Duitku/QRIS   │  │  TCP 8728 / 8729 │
     └──────────────────┘               └───────────────────────┘  └──────────────────┘

   MikroTik RouterOS Scheduler ──▶ POST /internal/cron/run

   HP admin ── ZeroTier ──▶ zt1 RouterOS 10.2.187.15:8081
                              │ DNAT hanya src 10.2.187.20/32, fitur test
                              └──────────────▶ billas 172.18.0.2:8080 /admin/*
```

Mesin monitoring Modul 11 adalah goroutine-goroutine di proses yang sama dengan batas per kolektor: kolektor presence ticker adaptif membaca REST RouterOS dan diff sesi di memori, kolektor telemetri memegang 1 koneksi API binary read-only per router untuk counter dan resource, kolektor SNMP me-walk OLT per jadwalnya. Ketiganya menulis hanya perubahan dalam transaksi pendek, mesin status menghitung node terdampak, delta dikirim ke browser lewat SSE, dan notifikasi masuk outbox untuk dispatcher. Kolektor tidak pernah ditunggu handler HTTP dan handler tidak pernah menunggu kolektor, kecuali aksi eksplisit ping, scan OLT, reboot ONU, dan backup router yang memang diminta pengguna dan dibatasi timeout. Snapshot peta, topologi, dan perangkat dilayani dari cache memori yang diperbarui setelah transaksi perubahan, bukan query besar berulang untuk tiap browser.

**Alur request publik**

1. Browser menuju `https://billing.example.id`, masuk Cloudflare Edge, Tunnel, `billas-cloudflared`, lalu app di port 8080, nama service `billas` di Compose atau IP veth `172.18.0.2` di MikroTik.
2. Middleware Go berurutan: request ID, klasifikasi ingress, guard ingress dan flag, guard role operator dan viewer, log, security header per ingress, session per ingress, CSRF, rate limit. Klasifikasi ingress §12.10 menentukan route apa yang boleh dan cookie apa yang dipakai.
3. Handler tipis memanggil service domain, service domain membaca dan menulis lewat store SQLite.
4. Gateway outbound memakai `net/http` client dengan timeout eksplisit per provider.
5. Webhook gateway masuk `POST /api/webhook/{provider}`, raw body dibaca lebih dulu, signature diverifikasi, baru body di-parse.
6. Push MikroTik selalu async: enqueue ke `retry_queue` dalam transaksi bisnis yang sama, worker goroutine yang mengeksekusi. Handler tidak menunggu MikroTik.

**Alur captive portal RTRWNET**

1. Klien terhubung SSID `RTRWNET`, MikroTik hotspot mengarahkan browser ke `https://billing.example.id/wifi?router_id=1&ssid=RTRWNET&client_ip=...&client_mac=...`.
2. `GET /wifi` memvalidasi SSID, mencatat `captive_portal_sessions`, menerbitkan `session_token` HMAC, menampilkan paket `available_on_captive=1`.
3. Klien memilih paket, `POST /api/wifi/pay/create` memverifikasi token, rate limit IP dan MAC, membuat order captive dan transaksi pembayaran.
4. Halaman pembayaran menampilkan QR atau instruksi gateway, browser polling `GET /api/wifi/status/{orderId}`.
5. Webhook lunas masuk pipeline §14.5, voucher captive dibuat idempotent, push hotspot user masuk `retry_queue`.
6. Polling melihat status paid, browser diarahkan ke `GET /wifi/voucher/{orderId}`.
7. Password ditampilkan sekali dengan peringatan simpan, `password_shown_at` diisi dalam transaksi yang sama.
8. Klien login hotspot MikroTik dengan username dan password itu. Cron merevoke voucher setelah `expires_at` lewat.

**Alur cron**

2 pemicu, 1 pintu logika:

1. RouterOS Scheduler memanggil `POST /internal/cron/run` dengan header `X-Cron-Token`. Ini pemicu utama.
2. Ticker internal Go opsional, default OFF lewat `CRON_TICKER_ENABLED=false`. Jika dinyalakan, ticker memanggil fungsi cron yang sama.
3. Keduanya memeriksa `job_state` per task: `invoices`, `isolir`, `vouchers`, `order_expire`, `invoice_expire`, `backup`, `logs`, `captive_sessions`. Task yang belum waktunya tidak jalan. Inilah yang mencegah dobel jalan jika 2 pemicu aktif.
4. Ringkasan JSON dikembalikan untuk pemicu HTTP, dicatat ke log untuk ticker. Format JSON di Lampiran A.

**Alur retry**

Worker goroutine loop dengan interval `RETRY_INTERVAL`, claim atomik baris `retry_queue`, push MikroTik, backoff eksponensial dari `RETRY_BACKOFF_BASE`, berhenti di `RETRY_MAX_ATTEMPTS`. Claim atomik artinya update status bersyarat dalam transaksi, bukan select lalu update terpisah yang bisa diambil 2 goroutine. Jenis job: `hotspot_create`, `hotspot_disable`, `hotspot_remove`, `pppoe_enable`, `pppoe_disable`, `pppoe_kick`, `hotspot_kick`.

**Alur Modul 8**

**Alur Modul 9 BurstCalc**

1. Admin membuka `/admin/burst`, opsional dengan `package_id` dari halaman paket. Preset dan nilai paket dibaca dari SQLite.
2. Admin mengubah input, browser mengirim `POST /admin/burst/calc`, server memvalidasi dan menghitung `CalcResult`, browser hanya menampilkan. Tidak ada rumus kedua di JavaScript.
3. Admin memilih 1 dari 3 tindakan yang berbeda: simpan preset, simpan rate ke paket, atau salin dan unduh snippet. Ketiganya tidak mengubah router.
4. Jika apply dinyalakan, admin memilih router dan jenis target, app membaca daftar target dari RouterOS, admin memilih target existing, app membaca ulang target itu dan menampilkan diff field.
5. Admin mengetik nama target dan password, server memeriksa idempotensi, mutex per router, nilai lama kanonik, lalu set field yang diizinkan.
6. App read-back, membandingkan kanonik, menulis journal dan audit, dan jika terikat paket memperbarui metadata terverifikasi paket. Gagal di titik mana pun sesudah set dicatat sebagai gagal atau belum terverifikasi, tidak di-retry otomatis.
7. Restore dari journal mengikuti pagar yang sama dan hanya jika nilai router masih sama dengan hasil apply.

**Alur Modul 10 ZeroTier remote test**

1. HP join network ZeroTier yang sama, IP HP dipin, interface `zt1` RouterOS running dengan IP dipin.
2. Browser HP membuka `http://10.2.187.15:8081/admin/login`. DNAT RouterOS hanya menerima source IP HP dari `zt1` dan meneruskan ke `172.18.0.2:8080` tanpa masquerade.
3. App mengklasifikasi request sebagai ingress `zerotier` dari source IP dan host tujuan, memeriksa flag dan allowlist, lalu membatasi route ke admin dan static.
4. Login membuat session `ingress='zerotier'` dengan cookie `billas_session_zt`. Semua URL admin relatif, jadi tetap di origin ZeroTier.
5. Webhook, portal, captive, dan cron tidak memakai jalur ini. Mematikan flag atau menonaktifkan rule DNAT memutus jalur ini tanpa memengaruhi tunnel publik.

**Alur Modul 11 Monitoring Terpadu Nodara-NMS**

1. Kolektor presence memanggil baca sesi aktif REST dengan timeout 6 detik dan `.proplist`, menyaring `service=pppoe`, mengelompokkan per username untuk sesi ganda.
2. Diff terhadap state memori menghasilkan online baru, offline baru, perubahan IP atau caller-id, dan sesi ganda. Username yang belum ada di `customers` masuk daftar belum terpetakan, bukan dibuatkan customer.
3. Hanya diff yang ditulis dalam 1 transaksi ke `pppoe_presence` dan `nodara_events`. Polling tanpa perubahan tidak menulis database.
4. Mesin status menghitung ODP terdampak dari denominator eligible, lalu agregasi ODC, PON, OLT. Kandidat merah menunggu hold 20 detik, delta SSE dikirim segera sebagai kuning tua atau kandidat, notifikasi critical hanya setelah merah terkunci.
5. Polling gagal tidak mengubah status siapa pun: banner data basi, interval adaptif naik, `sync_putus` 1 kali per episode. Pulih membuat `sync_pulih` 1 kali dan diff pertama ditandai pemulihan.
6. Sinkron secret tiap 600 detik memperbarui `secret_enabled`, `secret_seen_at`, dan `last-logged-out`, menandai secret hilang, dan memperbarui daftar belum terpetakan.
7. Kolektor telemetri membaca counter interface, queue, resource, dan WAN lewat API binary read-only, menghitung rate di memori, mengakumulasi `bw_daily`, dan meming endpoint statis serta server situs bergiliran. Ia tidak mengubah presence PPPoE.
8. Kolektor SNMP me-walk ONU per OLT, memperbarui status dan Rx yang berubah, menyimpan sampel Rx hemat, mengorelasikan MAC unik ke pelanggan, lalu mesin status memperbarui label kepastian node dan sebab offline pelanggan.
9. Admin mentitik dan assign pelanggan ke ODP dari peta atau daftar belum terpetakan, mengelola OLT, endpoint statis, jadwal backup router, dan lisensi. Operator memeriksa dengan ping, reboot ONU, dan link ONU manual. Viewer hanya membaca hasil akhirnya.

1. Admin mengisi `QRIS_STATIC_PAYLOAD` di env, restart, cek `/ready` status `qris_static` sehat dan NMID ter-mask benar.
2. Admin assign kode tetap per pelanggan, atau menjalankan `billas qris-assign-fixed-codes --dry-run` lebih dulu untuk melihat rencana dan tabrakan tanpa menulis database.
3. Invoice terbit: payable = base + kode tetap, `qr_string` dari `qris.WithAmount`, poster tampil di portal pelanggan.
4. Pelanggan scan QR, nominal terkunci, membayar. Uang masuk BRImerchant dengan nominal gross persis payable.
5. Pelanggan klik sudah bayar, claim menunggu verifikasi, tempo belum berubah.
6. Admin membuka antrean rekonsiliasi, mencari nominal dan waktu di riwayat BRImerchant, lalu konfirmasi atau tolak.
7. Konfirmasi yang cocok melunasi invoice, memajukan tempo 1 kali, mencatat audit, dan mengantrekan reaktivasi jika pelanggan sedang isolir.
8. Pembayaran tanpa claim dicatat admin sebagai unmatched lalu dicocokkan manual. Nominal ambigu tetap unmatched sampai jelas.

**Shutdown bersih**

SIGTERM dari container runtime: HTTP server berhenti menerima request baru, request berjalan diberi waktu selesai, worker menyelesaikan item yang sedang diklaim atau mengembalikannya ke antrean, kolektor Modul 11 berhenti di batas siklusnya, koneksi telemetri dan SSE ditutup, koneksi SQLite ditutup, proses keluar. Target di bawah 10 detik.

---

## 7. Kontrak Infra v1.0

| Kebutuhan | Kontrak |
|---|---|
| Runtime container | OCI-compatible, Docker dan MikroTik RouterOS container |
| Container app | `billas`, binary langsung PID 1, listen 8080, non-root UID 1000 |
| Container tunnel | `cloudflare/cloudflared`, token dari `CLOUDFLARE_TUNNEL_TOKEN` |
| Network | `billas-net` bridge, app tidak publish port ke internet |
| Public ingress | Tunnel menuju app port 8080, `http://billas:8080` di Compose, `http://172.18.0.2:8080` di MikroTik §17.6 |
| Mount database | `billas-data` ke `/data`, writable oleh UID 1000 |
| Log | stdout container, format text atau JSON dari `LOG_FORMAT` |
| Outbound HTTPS | Gateway dan Cloudflare, CA certificate wajib ada di image |
| Outbound RouterOS API | 8728 atau 8729 dari container `billas` ke router, termasuk baca target dan apply BurstCalc |
| Outbound RouterOS REST Modul 11 | 443 `www-ssl` atau 80 `www` dari container `billas` ke gateway bridge saja, user `nodara-read` read-only, service dibatasi `address=172.18.0.2/32` §17.6.3 |
| Outbound telemetri Modul 11 | API binary 8728 atau 8729 yang sama dengan billing, user `nodara-read` read-only, 1 koneksi persisten per router. Tidak ada port baru |
| Outbound SNMP Modul 11 | UDP 161 dari container `billas` ke IP OLT yang terdaftar saja, rule firewall spesifik per OLT §17.6.4. Container tetap tidak bisa ke LAN secara umum |
| Outbound FTP backup router | TCP 21 dan data pasif dari container `billas` ke router yang di-backup saja, hanya jika `FEATURE_ROUTER_BACKUP=true` §17.6.4 |
| Mount backup router | `/data/mtbackup/` di volume yang sama, folder 0700 file 0600. Bukan volume baru |
| DNS | Container wajib bisa resolve hostname gateway dari dalam RouterOS |
| NTP | Host dan container tersinkron, kritis untuk signature dan tempo |
| Backup | `/data/backups/`, dibuat subcommand `billas backup` dan cron `backup` |
| Arsitektur | `linux/amd64` dan `linux/arm64`, keduanya dalam 1 tag multi-arch CI |
| Cron trigger | RouterOS Scheduler tiap 1 menit, ticker internal opsional default OFF |
| Internal endpoint | `/internal/*` hanya lewat tunnel dan token, tidak pernah publik tanpa token |
| Hotspot SSID RTRWNET | Redirect ke HTTPS billing dengan parameter router, SSID, IP, MAC |
| Healthcheck | Subcommand `billas healthcheck`, karena image scratch tidak punya shell dan wget |
| BurstCalc | Di dalam container `billas`, route `/admin/burst`, tabel `burst_presets` dan `burst_journal` | Tidak ada container, volume, atau port tambahan |
| Remote ZeroTier test | Host RouterOS `zt1`, DNAT `8081` ke `172.18.0.2:8080`, source allowlist /32 | Default OFF, admin-only, belum terverifikasi sampai spike §17.8.6 |
| Monitoring terpadu Nodara-NMS | Di dalam container `billas`, route `/admin/nodara`, tabel node, presence, ONU, statis, dan agregat di SQLite yang sama | Tidak ada container, volume, port, atau database tambahan |
| Tiles peta | Browser admin ke OpenStreetMap dan Esri lewat internet | Container tidak mem-proxy tiles. Tiles mati tidak mematikan topologi dan daftar |
| Outbound Modul 11 | Geocoding Nominatim, Telegram, webhook notifikasi, hanya jika kanal dan geocode aktif | Provider mati tidak melakukan panggilan jaringan apa pun |
| Deploy MikroTik | `remote-image` satu tag dengan `arch=arm64` atau `arch=x86_64`; tar manual fallback | YAML app tidak dipakai v1.0 |
| Batas RAM | `GOMEMLIMIT=96MiB` di bawah batas container 128 MiB high dan 192 MiB max §17.6.5, 3 kolektor Modul 11 menyala |

Kontrak Modul 8: `QRIS_STATIC_PAYLOAD` wajib di production jika `qris_static` dipakai. Payload kosong membuat `/ready` tidak sehat untuk `qris_static` dan pembuatan QR gagal, gateway lain tetap jalan. Aset poster `rnet.png` di-embed ke binary, fallback teks R.NET WIFI jika aset tidak ada tidak boleh menghasilkan 500.

**Catatan image scratch, 4 hal yang sering dilupakan:**

1. **CA certificate.** Tanpa ini HTTPS ke Tripay, Midtrans, Xendit, dan Duitku gagal verifikasi. Copy `ca-certificates.crt` ke image. Wajib ditest dari dalam container, bukan dari mesin build.
2. **tzdata.** Import `_ "time/tzdata"` supaya Asia/Jakarta dikenal tanpa file zona waktu di image. Tambahan size sekitar 0,5 MB.
3. **Tidak ada shell.** Debug dari dalam container produksi tidak bisa. Karena itu disediakan varian image Alpine dengan tag akhiran `-alpine`, isinya binary yang sama. Produksi pakai scratch, debug pakai Alpine.
4. **DNS dan `/etc/resolv.conf`.** Resolver pure Go membaca file itu dari runtime container. Wajib diuji resolve hostname gateway dari dalam container di RouterOS, bukan hanya di Docker desktop.
5. **Leaflet di-vendor, bukan CDN.** File Leaflet masuk embed static dan dilayani dari origin sendiri, karena CSP `script-src 'self'` melarang CDN dan halaman admin harus tetap jalan saat internet browser terbatas. Yang dari internet hanya gambar tiles, dan itu diatur CSP `img-src` §16.2.

---

## 8. Stack & Dependensi v1.0

### 8.1 Stack final

| Komponen | Pilihan | Catatan |
|---|---|---|
| Runtime | Binary Go statis, `CGO_ENABLED=0` | Versi Go dipin di `go.mod` dan Dockerfile, tidak floating |
| Web server | `net/http` server | Timeout baca, tulis, idle wajib diset eksplisit |
| Init | Binary sebagai PID 1 | Tangani SIGTERM, tidak ada child process |
| Base image | `scratch` produksi, Alpine varian debug | Lihat Bab 7 |
| Routing | `net/http` ServeMux pattern modern | Tanpa framework eksternal |
| Dependency injection | Wiring manual di `main` | Constructor eksplisit, mudah diaudit |
| Database | `database/sql` + `modernc.org/sqlite` | Keputusan di §8.2 |
| Logger | `log/slog` ke stdout | Rotasi urusan runtime container |
| HTTP client | `net/http` client | Timeout per provider, redirect policy eksplisit |
| QR | `github.com/skip2/go-qrcode` | PNG data URI untuk template |
| RouterOS client | `internal/rosapi` tulis sendiri | Keputusan di §8.3 |
| Session | Store SQLite tabel `sessions` | Cookie hanya membawa token acak, format di Bab 16 |
| Password | `golang.org/x/crypto/bcrypt` | Cost 12, format di Bab 16 |
| Enkripsi router | `crypto/aes` + `crypto/cipher` AES-256-GCM | Format simpan dikunci di Bab 16 |
| Templating | `html/template` + `embed.FS` | Aturan Bab 15 |
| Static asset | `embed.FS` + handler static | CSS, JS, logo masuk binary |
| BurstCalc calc dan render | `internal/burst` stdlib saja | Integer kbps, parser kanonik, renderer snippet. Tidak ada dependensi baru |
| Remote ZeroTier | Konfigurasi RouterOS plus guard ingress di `httpapi` | Tidak ada library ZeroTier di binary |
| Peta Modul 11 | Leaflet di-vendor ke embed static, tiles OSM dan Esri dari browser | Bukan dependensi Go, bukan CDN, lisensi Leaflet dicatat di repo |
| Klien REST RouterOS Modul 11 | `internal/monitoring` stdlib `net/http` | Basic auth, `.proplist`, batas respons 8 MiB, timeout eksplisit |
| Klien telemetri Modul 11 | `internal/rosapi` yang sama, mode koneksi persisten read-only | User `nodara-read`, perintah print dan ping saja, reconnect backoff |
| Klien SNMP Modul 11 | `github.com/gosnmp/gosnmp` | Keputusan dan alasan §8.4. SNMP v1 dan v2c, walk terbatas |
| Klien FTP backup router | `internal/monitoring` stdlib `net` | FTP pasif minimal: login, unduh 1 file, hapus file remote. Tanpa library |
| Geocode dan notifikasi Modul 11 | `net/http` client stdlib | Nominatim, Telegram, webhook generik. Tidak ada SDK |
| Test | `go test`, table-driven, `httptest` | Fixture dari contoh normatif dokumen ini |
| Static analysis | `go vet` wajib CI, `staticcheck` opsional |  |
| CI/CD | GitHub Actions buildx menuju GHCR | Multi-arch amd64 dan arm64 dalam 1 tag, provenance dan SBOM dimatikan |

### 8.2 Keputusan driver SQLite

| Driver | CGO | Binary | Cross-compile | Keputusan |
|---|---|---|---|---|
| `modernc.org/sqlite` | Tidak | Lebih besar dari driver CGO, selisih beberapa MB | Bersih amd64 dan arm64 | **Dipakai** |
| `mattn/go-sqlite3` | Ya | Terkecil dan tercepat | Ribet, static musl, risiko glibc di scratch | Cadangan jika target hanya x86 dan build musl terbukti |
| `ncruces/go-sqlite3` | Tidak, WASM | Paling besar | Bersih | Tidak dipakai |

Konsekuensi modernc yang diterima sadar: waktu compile lebih lama, performa di bawah driver CGO, DSN pragma memakai format `_pragma=...`. Untuk traffic billing, performa bukan masalah. Yang wajib ditest: WAL, `busy_timeout`, `foreign_keys`, backup, dan perilaku saat database dikunci proses lain.

DSN normatif:

```text
file:/data/billas.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_pragma=journal_size_limit(67108864)
```

Nilai pragma ini adalah keputusan v1.0, bukan contoh. Mengubahnya wajib lewat perubahan dokumen dan test konkurensi Bab 18.

### 8.3 Keputusan klien RouterOS API

Library pure Go untuk RouterOS API memang ada, misalnya `go-routeros/routeros` v3, tetapi kebutuhan Billas sempit dan kritis, jadi keputusannya **tulis `internal/rosapi` sendiri**:

- Protokol API binary RouterOS: kata length-prefixed, kalimat diakhiri kata kosong, reply `!re`, `!done`, `!trap`, `!fatal`.
- Login RouterOS v7: plain login dalam 1 kalimat, dan dukungan challenge lama jika router target membutuhkannya. Wajib diuji ke router lab dengan versi RouterOS yang sama dengan produksi.
- TLS 8729 opsional sesuai `MIKROTIK_TLS`, verifikasi sertifikat tidak boleh dimatikan diam-diam. Jika sertifikat self-signed dipakai, keputusan insecure wajib eksplisit di config router dan dicatat di log saat boot.
- Operasi yang didukung hanya yang dipakai Billas: hotspot user add, set, remove, print dengan query; PPP secret set enable/disable, print; PPP active dan hotspot active remove untuk kick; PPP profile print dan set `rate-limit`; hotspot user profile print dan set `rate-limit`; simple queue print dan set 6 field burst; telemetri interface print, queue print, resource print, dan ping dengan user read-only; export file dan file remove hanya untuk backup router dengan user backup. Di luar itu tidak diimplementasikan. BurstCalc dan monitoring tidak menambah operasi create atau delete secret dan profile.
- 1 koneksi per operasi atau pool kecil dengan tag, jangan 1 koneksi dibagi goroutine tanpa tag. Timeout dial, baca, tulis eksplisit. Error `!trap` diterjemahkan jadi error Go dengan pesan router utuh untuk log.
- REST API RouterOS v7 dipakai **hanya** untuk baca Modul 11, karena `.proplist` membuat respons sesi aktif kecil dan user-nya bisa read-only murni. REST tidak dipakai untuk menulis apa pun: hotspot, PPP secret, kick, dan apply BurstCalc tetap API binary. Perilaku error REST yang beda ditangani kontrak §12.11, termasuk respons kosong dan JSON rusak sebagai polling gagal.

Operasi MikroTik yang wajib dipetakan di `domain/mikrotik.go`:

| Job | Perintah RouterOS API | Kunci idempotency |
|---|---|---|
| `hotspot_create` | `/ip/hotspot/user/add` name, password, profile, limit-uptime bila ada, comment berisi order id | Username voucher unik, add yang sudah ada dianggap sukses jika password dan profile sama |
| `hotspot_disable` | `/ip/hotspot/user/set` disabled=yes berdasarkan `.id` hasil print name | Username |
| `hotspot_remove` | `/ip/hotspot/user/remove` berdasarkan `.id` | Username, tidak ditemukan dianggap sukses |
| `hotspot_kick` | `/ip/hotspot/active/remove` berdasarkan `.id` hasil print user | Username |
| `pppoe_enable` | `/ppp/secret/set` disabled=no berdasarkan `.id` hasil print name | PPPoE username pelanggan |
| `pppoe_disable` | `/ppp/secret/set` disabled=yes | PPPoE username pelanggan |
| `pppoe_kick` | `/ppp/active/remove` berdasarkan `.id` hasil print name | PPPoE username pelanggan |
| `burst_list_targets` | `/ppp/profile/print`, `/ip/hotspot/user/profile/print`, atau `/queue/simple/print` | Router dan jenis target, cache baca 10 detik, apply selalu baca ulang |
| `burst_apply` | `/ppp/profile/set`, `/ip/hotspot/user/profile/set`, atau `/queue/simple/set` berdasarkan `.id` | `client_request_id` unik di `burst_journal`, nilai lama kanonik harus cocok |
| `burst_restore` | Set yang sama dengan field nilai lama journal | Journal asal, nilai router saat ini harus sama dengan hasil apply |
| `nodara_poll_active` | REST `GET /rest/ppp/active?.proplist=name,service,address,caller-id,uptime` | Router dan username, diff memori, bukan `retry_queue` |
| `nodara_poll_secret` | REST `GET /rest/ppp/secret?.proplist=name,service,profile,disabled,comment` | Router dan username, sinkron 600 detik |
| `telemetry_poll` | API binary `/interface/print`, `/queue/simple/print`, `/system/resource/print` dengan `.proplist` §12.11, user `nodara-read` | Router, counter di memori, bukan `retry_queue` |
| `monitoring_ping` | API binary `/ping` count terbatas, user `nodara-read` policy `test` | Router dan target, rate limit, teraudit untuk ping manual |
| `router_backup_export` | API binary `/export` file, FTP unduh, `/file/remove`, user `billas-backup` | Router dan nama file bertimestamp, mutex per router, bukan `retry_queue` |

### 8.4 Dependensi eksternal final v1.0

Hanya 4 kelompok: `modernc.org/sqlite`, `golang.org/x/crypto`, `github.com/skip2/go-qrcode`, dan `github.com/gosnmp/gosnmp`. Alasan `gosnmp`: SNMP adalah protokol biner ASN.1 BER dengan walk GETNEXT dan GETBULK, penulisan ulang dari nol rawan salah parse di OLT yang perilakunya beda-beda, dan stdlib Go tidak punya klien SNMP. Tambahan size wajib diukur di image amd64 dan arm64 dan dicatat di README; jika target §0.3 jebol karenanya, keputusan cadangannya klien SNMP v1/v2c minimal sendiri dengan fixture walk yang sama, dicatat sebagai perubahan Bab 8 ini. BurstCalc dan guard ZeroTier tidak menambah dependensi Go. Leaflet adalah aset static yang di-vendor dengan lisensi BSD-2-Clause dicatat di `internal/web/static/leaflet/LICENSE`, bukan dependensi Go dan tidak masuk `go.mod`. Dependensi transitif modernc banyak, itu diterima dan dicatat di `go.sum`. Menambah dependensi baru setelah v1.0 wajib alasan tertulis: masalah apa, kenapa stdlib tidak cukup, tambahan size berapa.

Build flags normatif:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas
```

UPX dilarang di v1.0.

---

## 9. Struktur Repo Final Billas Go v1.0

```text
billas-go/
├── cmd/
│   └── billas/
│       └── main.go                 # Subcommand: serve|migrate|healthcheck|admin-create|nodara-poll-once|olt-poll-once|
│                                   # router-backup-run|license-status|restore-check|qris-inspect|
│                                   # qris-assign-fixed-codes|backup|cron-run
├── internal/
│   ├── monitoring/
│   │   ├── rest.go                 # Klien REST RouterOS read-only, .proplist, batas respons
│   │   ├── rest_test.go            # Test melawan fake REST server
│   │   ├── telemetry.go            # Kolektor API binary read-only: counter, queue, resource, WAN, ping
│   │   ├── snmp.go                 # Kolektor SNMP OLT: walk terbatas, scan, deepscan, diag
│   │   ├── profiles.go             # Profil OID bawaan dan custom, label terverifikasi dari fixture
│   │   ├── ftp.go                  # Klien FTP pasif minimal backup RouterOS, stdlib net
│   │   ├── demo.go                 # Data sintetis MONITORING_DEMO, hanya non-produksi
│   │   └── license.go              # Verifikasi HMAC lisensi opsional, App ID
│   ├── config/
│   │   ├── env.go                  # Loader env + Validate()
│   │   └── settings.go             # Env-first, database fallback, flag features.*
│   ├── store/
│   │   ├── db.go                   # Buka SQLite, pragma, pool baca/tulis
│   │   ├── migrate.go              # Skema awal idempotent, cek PRAGMA table_info
│   │   ├── schema.sql              # DDL Bab 11, embed
│   │   └── repo_*.go               # Query per tabel, tanpa ORM
│   ├── domain/
│   │   ├── payment.go              # PaymentService: fallback chain, pilih gateway
│   │   ├── order.go                # OrderService + captive order
│   │   ├── invoice.go              # markPaid, periode, garansi monoton, reaktivasi
│   │   ├── voucher.go              # persist + persistCaptive, password unik
│   │   ├── customer.go             # isolirDue, cek garansi, saldo
│   │   ├── payment_account.go      # getOrCreate, getOrCreateQris idempotent
│   │   ├── package.go              # CRUD paket, available_on_captive
│   │   ├── router.go               # CRUD router, enkripsi password
│   │   ├── mikrotik.go             # Job hotspot dan PPPoE, kick
│   │   ├── captive.go              # Session HMAC, validate, expire
│   │   ├── webhook.go              # Pipeline verify, idempotency, dispatch, simulated
│   │   ├── simulator.go            # Modul 6
│   │   ├── apitester.go            # Modul 7, SSRF-safe
│   │   ├── reconciliation.go       # Rekonsiliasi umum + manual QRIS
│   │   ├── analytics.go            # Agregasi dashboard + CSV
│   │   ├── burst.go                # Modul 9: preset, simpan paket, apply, restore, drift
│   │   ├── nodara_poll.go          # Modul 11: poller adaptif, diff memori, tulis perubahan saja
│   │   ├── nodara_status.go        # Modul 11: mesin status ODP-OLT, kandidat, hold, burst, agregasi, kepastian ONU
│   │   ├── nodara_points.go        # Modul 11: mentitik, waris wilayah, geocode, suffix, kode tampil
│   │   ├── nodara_notify.go        # Modul 11: outbox, severity, cooldown, dedup, retry
│   │   ├── nodara_import.go        # Modul 11: CSV titik, laporan baris gagal, netralkan formula
│   │   ├── monitoring_telemetry.go # Modul 11: rate DL/UL, bw_daily, ping situs dan manual, endpoint statis
│   │   ├── monitoring_onu.go       # Modul 11: ONU, Rx, sebab offline, korelasi MAC, reboot berflag
│   │   ├── monitoring_backup.go    # Modul 11: backup konfigurasi RouterOS manual dan terjadwal
│   │   ├── monitoring_license.go   # Modul 11: aktivasi dan kuota lisensi opsional
│   │   ├── backup.go               # Copy database + wal_checkpoint
│   │   ├── audit.go                # audit_trail, daftar aksi Lampiran A
│   │   ├── cron.go                 # Task invoices, isolir, vouchers, expire, backup, logs
│   │   └── retry.go                # Claim atomik, backoff
│   ├── gateway/
│   │   ├── provider.go             # Interface Provider Bab 12
│   │   ├── factory.go              # Map nama ke provider
│   │   ├── tripay.go
│   │   ├── midtrans.go
│   │   ├── xendit.go
│   │   ├── duitku.go
│   │   └── qris_static.go          # QRIS statis + kode tetap + poster data
│   ├── burst/
│   │   ├── calc.go                 # CalcInput, CalcResult, validasi, rumus integer
│   │   ├── format.go               # Format dan parse rate, burst-time, rate-limit kanonik
│   │   ├── render.go               # Snippet PPP, Hotspot, queue, RADIUS, IP statis
│   │   └── calc_test.go            # Contoh emas 5M/10M dan parser kanonik
│   ├── qris/
│   │   ├── qris.go                 # Parse TLV, WithAmount, CRC16, DecodeNMID
│   │   ├── qris_test.go            # Test 150015, regresi CRC dan urutan tag
│   │   └── poster.go               # PosterData, mask payload
│   ├── rosapi/
│   │   ├── client.go               # Dial, login, kalimat API, TLS opsional
│   │   ├── encode.go               # Length-prefixed word encoding
│   │   └── client_test.go          # Test melawan fake server
│   ├── httpapi/
│   │   ├── server.go               # Wiring route, middleware chain
│   │   ├── middleware.go           # Auth, CSRF, rate limit, security header, flag guard
│   │   ├── handlers_public.go      # Portal hotspot, voucher, health, ready
│   │   ├── handlers_payment.go     # Pay create/status, webhook
│   │   ├── handlers_wifi.go        # Captive portal RTRWNET
│   │   ├── handlers_admin.go       # Dashboard, CRUD, analytics, settings
│   │   ├── handlers_customer.go    # Portal pelanggan, claim-paid, QR tetap
│   │   ├── handlers_qris_admin.go  # Antrean rekonsiliasi, assign kode tetap
│   │   ├── handlers_debug.go       # Simulator + API tester
│   │   ├── handlers_burst.go       # Modul 9 halaman, calc, preset, target, apply, journal
│   │   ├── handlers_nodara.go      # Modul 11 dashboard, peta, topologi, node, perangkat, OLT, ONU, statis, backup router, lisensi, event, CSV
│   │   ├── nodara_sse.go           # Modul 11 delta SSE, heartbeat, buang klien lambat
│   │   ├── ingress.go              # Klasifikasi publik, lokal, ZeroTier, guard route per ingress
│   │   └── handlers_internal.go    # Cron endpoint, notification listener
│   ├── web/
│   │   ├── templates/              # Daftar file Bab 15
│   │   ├── static/                 # css/style.css, js/app.js, js/wifi.js, js/nodara.js, leaflet/leaflet.js, leaflet/leaflet.css,
│   │   │                           # js/api-tester.js, js/burst.js, assets/rnet.png, img/logo.png
│   │   └── render.go               # FuncMap: rupiah, tanggal, tanggalWaktu, csrfField, poster
│   ├── session/
│   │   └── session.go              # Store tabel sessions, cookie, token hash
│   └── support/
│       ├── crypto.go               # AES-256-GCM format Bab 16, HMAC helper
│       ├── password.go             # bcrypt cost 12
│       ├── timeutil.go             # Asia/Jakarta, format tanggal Indonesia
│       └── httputil.go             # IP klien, raw body, header, MAC
├── docker/
│   ├── Dockerfile                  # Multi-stage: build Go, runtime scratch
│   └── Dockerfile.alpine           # Varian debug, binary sama
├── deploy/
│   ├── mikrotik/                   # Contoh .rsc §17.6, tanpa secret
│   │   └── zerotier-remote.rsc     # Contoh rule Modul 10 §17.8, tanpa IP produksi dan tanpa secret
│   │   ├── nodara-read.rsc         # Contoh user monitoring read-only Modul 11 §17.6.3, tanpa password produksi
│   │   └── monitoring-firewall.rsc # Contoh accept SNMP per OLT dan FTP backup §17.6.4, tanpa IP produksi
│   └── tailscale/                  # serve.json + serve-mikrotik.json §17.7
├── docker-compose.yml              # 2 service: billas, billas-cloudflared
├── .env.example                    # Bab 10
├── go.mod / go.sum                 # Versi Go dan dependensi dipin
├── .github/workflows/build-push.yml
└── README.md                       # Quickstart, deploy, backup, SOP BRImerchant
```

Aturan struktur: `internal/domain` tidak mengimpor `internal/httpapi`. Handler tipis, logika di domain. Store tidak tahu HTTP. Gateway tidak tahu template. Pelanggaran arah impor adalah bug arsitektur.

---

## 10. Environment Variables v1.0

Prinsip: 1 file `.env` untuk app, token tunnel dibaca compose dari file yang sama. Env tidak dikenal diabaikan. Env dikenal tapi nilai invalid adalah error boot dengan pesan menyebut nama env, bukan panic tanpa konteks.

```text
# ── Core ─────────────────────────────────────────
APP_ENV=production
APP_DEBUG=false
APP_URL=https://billing.example.id
TZ=Asia/Jakarta
LOG_LEVEL=info
LOG_FORMAT=text
DB_PATH=/data/billas.db
APP_LISTEN_PORT=8080
HTTP_READ_TIMEOUT=15s
HTTP_WRITE_TIMEOUT=30s
HTTP_IDLE_TIMEOUT=60s
AUTO_MIGRATE=0
WORKER_ENABLED=true

# ── Mode produk ──────────────────────────────────
HOTSPOT_ENABLED=true
PPPOE_ENABLED=true

# ── Modul 2 ──────────────────────────────────────
FEATURE_PERSISTENT_ACCOUNT=false

# ── Modul 4 ──────────────────────────────────────
FEATURE_PPPOE_QRIS_UNIQUE=true
PPPOE_QRIS_UNIQUE_AUTO_CREATE=true
PPPOE_QRIS_UNIQUE_PROVIDERS=midtrans,xendit,duitku
PPPOE_SERVICE_GUARANTEE_DAYS=0

# ── Modul 5 ──────────────────────────────────────
FEATURE_WIFI_CAPTIVE_PORTAL=true
WIFI_SSID=RTRWNET
WIFI_ALLOWED_SSIDS=RTRWNET
WIFI_BRAND_NAME=RTRWNET
WIFI_LOGO_URL=
WIFI_TERMS_URL=
WIFI_SESSION_TOKEN_TTL=1800
WIFI_PASSWORD_LENGTH=8
WIFI_MAX_PENDING_ORDERS_PER_MAC=2
WIFI_RATE_LIMIT_CREATE_PER_IP=5
WIFI_RATE_LIMIT_CREATE_PER_MAC=3

# ── Modul 6, default OFF ─────────────────────────
FEATURE_WEBHOOK_SIMULATOR=false
WEBHOOK_SIMULATOR_MODE=sign
WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=false

# ── Modul 7, default OFF ─────────────────────────
FEATURE_API_TESTER=false
API_TESTER_MODE=sandbox
API_TESTER_ALLOW_PRODUCTION_REQUESTS=false
API_TESTER_TIMEOUT_SECONDS=10
API_TESTER_MAX_BODY_BYTES=65536
API_TESTER_RATE_LIMIT_PER_MIN=20
API_TESTER_ALLOWED_METHODS=GET,POST,DELETE

# ── Cron ─────────────────────────────────────────
CRON_ENABLED=true
CRON_TOKEN=
CRON_HMAC_ENABLED=false
CRON_TICKER_ENABLED=false
CRON_INTERVAL_INVOICES=86400
CRON_INTERVAL_ISOLIR=86400
CRON_INTERVAL_VOUCHERS=300
CRON_INTERVAL_ORDER_EXPIRE=900
CRON_INTERVAL_INVOICE_EXPIRE=900
CRON_INTERVAL_BACKUP=86400
CRON_INTERVAL_LOGS=86400
CRON_INTERVAL_ROUTER_BACKUP=60
CRON_INTERVAL_CAPTIVE_SESSIONS=900
CRON_GRACE_ISOLIR_DAYS=3

# ── Retry ────────────────────────────────────────
RETRY_INTERVAL=60
RETRY_MAX_ATTEMPTS=10
RETRY_BACKOFF_BASE=60

# ── MikroTik default ─────────────────────────────
MIKROTIK_HOST=172.18.0.1
MIKROTIK_PORT=8728
MIKROTIK_USER=billing-api
MIKROTIK_PASS=
MIKROTIK_TLS=false

# ── Routing gateway ──────────────────────────────
PAYMENT_DEFAULT_GATEWAY=tripay
PAYMENT_FALLBACK_CHAIN=tripay,midtrans,xendit,duitku,qris_static
PAYMENT_PERSISTENT_PROVIDERS=midtrans,xendit,duitku

# ── Tripay / Midtrans / Xendit / Duitku ──────────
TRIPAY_MODE=sandbox
TRIPAY_API_KEY=
TRIPAY_PRIVATE_KEY=
TRIPAY_MERCHANT_CODE=
MIDTRANS_MODE=sandbox
MIDTRANS_SERVER_KEY=
MIDTRANS_CLIENT_KEY=
MIDTRANS_SIGNATURE_SECRET_KEY=
XENDIT_MODE=sandbox
XENDIT_SECRET_KEY=
XENDIT_WEBHOOK_TOKEN=
DUITKU_MODE=sandbox
DUITKU_MERCHANT_CODE=
DUITKU_API_KEY=

# ── QRIS statis + Modul 8 ────────────────────────
QRIS_STATIC_ENABLED=true
QRIS_STATIC_PAYLOAD=
QRIS_STATIC_UNIQUE_CODE=true
FEATURE_QRIS_DYNAMIC_POSTER=true
QRIS_DYNAMIC_POSTER_BRAND=R.NET WIFI
QRIS_DYNAMIC_POSTER_SHOW_NMID=true
QRIS_DYNAMIC_POSTER_SHOW_BASE=true
QRIS_DYNAMIC_POSTER_SHOW_UNIQUE=true
QRIS_DYNAMIC_POSTER_LOGO=/assets/rnet.png
QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true
QRIS_FIXED_CODE_ENABLED=true
QRIS_FIXED_CODE_MIN=1
QRIS_FIXED_CODE_MAX=999
QRIS_FIXED_CODE_QUARANTINE_DAYS=90
QRIS_CLAIM_ENABLED=true
FEATURE_QRIS_NOTIFICATION_LISTENER=false
QRIS_NOTIFICATION_HMAC_SECRET=

# ── Security ─────────────────────────────────────
# ── Modul 9 BurstCalc ────────────────────────────
FEATURE_BURSTCALC=true
FEATURE_BURSTCALC_APPLY=false
BURSTCALC_APPLY_REQUIRE_PASSWORD=true
BURSTCALC_MAX_USER_PRESETS=100
BURSTCALC_TARGET_CACHE_SECONDS=10

# ── Modul 10 Remote ZeroTier, fitur test ─────────
# Default OFF dan belum terverifikasi. Contoh IP wajib diganti IP pin nyata.
FEATURE_ZEROTIER_REMOTE=false
ZEROTIER_REMOTE_HOST=10.2.187.15
ZEROTIER_REMOTE_PORT=8081
ZEROTIER_REMOTE_ALLOWED_SOURCES=10.2.187.20/32
ZEROTIER_REMOTE_SESSION_MAX_AGE=28800

ENCRYPTION_KEY=
SESSION_SECRET=

# ── Modul 11 Monitoring Nodara ───────────────────
FEATURE_NODARA=true
NODARA_POLL_ACTIVE_SEC=10
NODARA_POLL_ACTIVE_MAX_SEC=30
NODARA_POLL_SECRET_SEC=600
NODARA_REST_SCHEME=https
NODARA_REST_PORT=443
NODARA_REST_USER=nodara-read
NODARA_REST_PASS=
NODARA_REST_TLS_INSECURE=false
NODARA_REST_TLS_FINGERPRINT_SHA256=
NODARA_REST_TIMEOUT_SEC=6
NODARA_STATUS_DOWN_PERCENT=75
NODARA_STATUS_WARN_PERCENT=50
NODARA_STATUS_DOWN_MIN_CUSTOMERS=3
NODARA_STATUS_BURST_WINDOW_SEC=120
NODARA_STATUS_HOLD_SEC=20
NODARA_STATUS_STALE_AFTER_POLLS=3
NODARA_EVENT_RETENTION_DAYS=90
NODARA_MAP_TILE_STREET_URL=https://tile.openstreetmap.org/{z}/{x}/{y}.png
NODARA_MAP_TILE_SATELLITE_URL=https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}
NODARA_MAP_DEFAULT_LAT=-5.450000
NODARA_MAP_DEFAULT_LNG=105.260000
NODARA_MAP_DEFAULT_ZOOM=13
NODARA_GEOCODE_ENABLED=true
NODARA_GEOCODE_TIMEOUT_SEC=5
NODARA_GEOCODE_USER_AGENT=Billas-Nodara/1.0
NODARA_WILAYAH_INHERIT_RADIUS_M=300
NODARA_SUFFIX_RADIUS_M=30
NODARA_NOTIFY_ENABLED=true
NODARA_NOTIFY_COOLDOWN_SEC=900
NODARA_NOTIFY_RETRY_MAX=5
TELEGRAM_BOT_TOKEN=
TELEGRAM_CHAT_ID=
NODARA_WEBHOOK_URL=
NODARA_WEBHOOK_SECRET=
NODARA_SSE_MAX_CLIENTS=20
FEATURE_TELEMETRY=true
TELEMETRY_POLL_SEC=10
TELEMETRY_TIMEOUT_SEC=6
TELEMETRY_STALE_AFTER_POLLS=3
FEATURE_MONITORING_PING=true
FEATURE_OLT_SNMP=true
OLT_POLL_SEC=30
OLT_SNMP_TIMEOUT_SEC=5
OLT_SNMP_RETRIES=1
OLT_WALK_MAX_OIDS=20000
OLT_SCAN_TIMEOUT_SEC=30
OLT_DEEPSCAN_TIMEOUT_SEC=120
ONU_RX_WARN_DBM=-25
ONU_RX_LOS_DBM=-27
ONU_RX_SAMPLE_MIN_DELTA_DB=0.5
ONU_RX_SAMPLE_MIN_INTERVAL_SEC=600
ONU_RX_RETENTION_DAYS=7
ONU_MISSING_POLLS_OFFLINE=2
FEATURE_ONU_REBOOT=false
FEATURE_STATIC_ENDPOINTS=true
STATIC_PING_INTERVAL_SEC=60
STATIC_PING_BATCH=20
STATIC_PING_COUNT=2
STATIC_PING_TIMEOUT_SEC=3
FEATURE_ROUTER_BACKUP=false
ROUTER_BACKUP_DIR=/data/mtbackup
ROUTER_BACKUP_FTP_TIMEOUT_SEC=30
ROUTER_BACKUP_MAX_FILE_BYTES=16777216
FEATURE_LICENSE=false
MONITORING_DEMO=false

# ── Ingress ──────────────────────────────────────
CLOUDFLARE_TUNNEL_TOKEN=
# Testing saja §17.7, tidak dibaca app, hanya container Tailscale. ZeroTier §17.8 tidak memakai env token apa pun di app
TS_AUTHKEY=

# ── Runtime Go ───────────────────────────────────
GOMEMLIMIT=96MiB
GOGC=50
```

Aturan `config.Validate()`:

- `APP_ENV` hanya `production`, `staging`, atau `development`. `APP_DEBUG=true` di production membuat boot gagal.
- `ENCRYPTION_KEY` wajib base64 yang ter-decode tepat 32 byte. `SESSION_SECRET` dan `CRON_TOKEN` wajib minimal 32 karakter di production.
- Modul 5 ON mewajibkan `WIFI_SSID` tidak kosong, `WIFI_ALLOWED_SSIDS` memuat `WIFI_SSID`, dan minimal 1 gateway QRIS terkonfigurasi.
- Modul 4 ON mewajibkan minimal 1 provider di `PPPOE_QRIS_UNIQUE_PROVIDERS` terkonfigurasi.
- `FEATURE_PERSISTENT_ACCOUNT=true` mewajibkan minimal 1 provider di `PAYMENT_PERSISTENT_PROVIDERS` terkonfigurasi.
- Modul 6 ON di production tanpa izin eksplisit: boot gagal. Mode harus `sign` atau `bypass`. Mode `sign` mewajibkan minimal 1 secret gateway.
- Modul 7 ON di production tanpa izin eksplisit: boot gagal. Mode harus `sandbox` atau `production`. Method whitelist subset dari GET, POST, DELETE. Timeout 1-60 detik. Body cap 1-1048576 byte.
- Payload QRIS kosong atau invalid: boot tetap lulus, `/ready` tidak sehat untuk `qris_static`, pembuatan QR gagal dengan pesan jelas. Ini fail-safe, bukan fail-boot. Jika `QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true` dan `QRIS_STATIC_ENABLED=true` di production, payload kosong membuat `/ready` gagal dan admin dashboard menampilkan peringatan merah.
- Notification listener ON mewajibkan `QRIS_NOTIFICATION_HMAC_SECRET` minimal 32 karakter, jika tidak boot gagal.
- `FEATURE_BURSTCALC=false` membuat route Modul 9 menjawab 403 dan menu hilang, data preset dan journal tetap ada. `FEATURE_BURSTCALC_APPLY=true` saat `FEATURE_BURSTCALC=false` adalah error boot, karena apply tanpa kalkulator adalah konfigurasi yang tidak masuk akal.
- `BURSTCALC_MAX_USER_PRESETS` 1-500, `BURSTCALC_TARGET_CACHE_SECONDS` 0-60. Nilai 0 berarti daftar target selalu dibaca ulang.
- `FEATURE_ZEROTIER_REMOTE=true` mewajibkan `ZEROTIER_REMOTE_HOST` berupa IP literal, `ZEROTIER_REMOTE_PORT` 1-65535 dan tidak sama dengan port WebFig yang dipakai router target, serta `ZEROTIER_REMOTE_ALLOWED_SOURCES` berisi minimal 1 CIDR. CIDR `0.0.0.0/0` dan `::/0` ditolak boot. Ini pagar supaya allowlist tidak bisa dibuka selebar internet dengan 1 salah ketik.
- `ZEROTIER_REMOTE_SESSION_MAX_AGE` 900-28800 detik. Lebih dari 8 jam ditolak boot.
- `FEATURE_NODARA=true` dengan `NODARA_REST_PASS` kosong bukan error boot: kolektor RouterOS tidak jalan, `/ready` melaporkan `nodara` sebagai `not_configured`, dashboard menampilkan banner aktivasi. Ini fail-safe yang sama polanya dengan payload QRIS kosong, karena monitoring belum dikonfigurasi tidak boleh menjatuhkan billing.
- Nilai Modul 11 yang invalid adalah error boot: `NODARA_REST_SCHEME` hanya `http` atau `https`, port 1-65535, interval polling di atas 0, `NODARA_POLL_ACTIVE_MAX_SEC` tidak boleh lebih kecil dari `NODARA_POLL_ACTIVE_SEC`, persen status 1-100 dan `NODARA_STATUS_WARN_PERCENT` di bawah `NODARA_STATUS_DOWN_PERCENT`, `NODARA_REST_TIMEOUT_SEC` di bawah interval polling aktif, URL tiles dan webhook wajib `https` jika terisi kecuali webhook ke alamat privat LAN yang dinyatakan eksplisit di settings.
- `NODARA_REST_TLS_INSECURE=true` hanya sah untuk host gateway lokal yang tetap dan wajib dicatat di log boot sebagai risiko, pola yang sama dengan `tls_insecure` router billing. Jika `NODARA_REST_TLS_FINGERPRINT_SHA256` terisi, fingerprint itu yang diverifikasi dan `NODARA_REST_TLS_INSECURE` diabaikan. Sertifikat self-signed RouterOS bukan alasan mematikan verifikasi diam-diam.
- `TELEMETRY_POLL_SEC` 5 sampai 300, `TELEMETRY_TIMEOUT_SEC` 1 sampai 30 dan wajib lebih kecil dari `TELEMETRY_POLL_SEC` kali 3, `TELEMETRY_STALE_AFTER_POLLS` 1 sampai 10. `FEATURE_TELEMETRY`, `FEATURE_OLT_SNMP`, `FEATURE_STATIC_ENDPOINTS`, dan `FEATURE_MONITORING_PING` adalah subflag Modul 11: `FEATURE_NODARA=false` mematikan semua kolektornya tanpa error boot, subflag tidak bisa menyalakan kolektor jika flag induk OFF.
- `OLT_POLL_SEC` 15 sampai 3600, `OLT_SNMP_TIMEOUT_SEC` 1 sampai 30, `OLT_SNMP_RETRIES` 0 sampai 3, `OLT_WALK_MAX_OIDS` 1000 sampai 200000, `OLT_SCAN_TIMEOUT_SEC` 5 sampai 120, `OLT_DEEPSCAN_TIMEOUT_SEC` 10 sampai 600. `ONU_RX_WARN_DBM` dan `ONU_RX_LOS_DBM` bilangan bulat -40 sampai 0 dan wajib `ONU_RX_LOS_DBM` lebih kecil dari `ONU_RX_WARN_DBM`. `ONU_RX_SAMPLE_MIN_DELTA_DB` 0,1 sampai 5, `ONU_RX_SAMPLE_MIN_INTERVAL_SEC` 60 sampai 86400, `ONU_RX_RETENTION_DAYS` 1 sampai 90, `ONU_MISSING_POLLS_OFFLINE` 1 sampai 10.
- `FEATURE_ONU_REBOOT=true` wajib `FEATURE_OLT_SNMP=true`, jika tidak boot gagal. Community tulis tetap per OLT di database terenkripsi, tidak ada env community.
- `STATIC_PING_INTERVAL_SEC` 15 sampai 3600, `STATIC_PING_BATCH` 1 sampai 100, `STATIC_PING_COUNT` 1 sampai 5, `STATIC_PING_TIMEOUT_SEC` 1 sampai 10. `FEATURE_MONITORING_PING=false` berarti endpoint statis dinilai dari counter queue saja dan berlabel tanpa ping, ping manual dan ping situs menjawab 403.
- `FEATURE_ROUTER_BACKUP` dan `FEATURE_LICENSE` env-only, tidak ada toggle settings. `ROUTER_BACKUP_DIR` wajib path absolut di dalam volume data dan tidak boleh sama dengan folder backup database. `ROUTER_BACKUP_FTP_TIMEOUT_SEC` 5 sampai 300, `ROUTER_BACKUP_MAX_FILE_BYTES` 65536 sampai 268435456.
- `MONITORING_DEMO=true` di `APP_ENV=production` ditolak boot. Di non-produksi ia juga menolak `FEATURE_ONU_REBOOT=true` dan `FEATURE_ROUTER_BACKUP=true` bersamaan, demo tidak pernah menulis perangkat.
- `FEATURE_LICENSE=true` tanpa secret HMAC hasil injeksi build distribusi bukan error boot: `/ready` melaporkan `license` sebagai `not_configured`, aktivasi ditolak, dan tidak ada kuota yang ditegakkan. Build instalasi sendiri tidak membawa secret itu.
- `TELEGRAM_BOT_TOKEN` dan `TELEGRAM_CHAT_ID` harus terisi berpasangan. Satu terisi satu kosong adalah error boot, karena kanal setengah terkonfigurasi akan gagal diam-diam saat gangguan betulan.
- Flag ZeroTier ON tidak membuat `/ready` gagal jika `zt1` mati, karena app tidak bisa melihat interface host RouterOS. Statusnya dilaporkan sebagai `test_unverified` atau `on`, bukan sehat. Kesehatan jalur ini hanya dibuktikan spike dan pemakaian nyata.
- `QRIS_FIXED_CODE_ENABLED=false` tidak boleh membuat invoice PPPoE diam-diam kembali ke kode acak. Invoice PPPoE tanpa kode tetap wajib menampilkan peringatan admin dan payable sama dengan base hanya jika admin menyetujui di settings.
- Provider di fallback chain yang tidak dikenal adalah error boot. Provider dikenal tapi secret kosong dilewati saat pemilihan gateway dan dicatat di `/ready` sebagai tidak terkonfigurasi.
- `MIDTRANS_SIGNATURE_SECRET_KEY` kosong berarti verifikasi notifikasi Midtrans memakai `MIDTRANS_SERVER_KEY`. Jika keduanya terisi dan berbeda, yang dipakai adalah signature secret key.

Perilaku env yang tidak boleh ditebak:

- `HOTSPOT_ENABLED` dan `PPPOE_ENABLED`: minimal 1 wajib `true`. Nilai `false` menyembunyikan menu dan route publik modul itu dengan 403, data admin lama tetap bisa dilihat. Modul 5 butuh `HOTSPOT_ENABLED=true`, Modul 2, 3, 4, dan 8 butuh `PPPOE_ENABLED=true`.
- `PPPOE_QRIS_UNIQUE_AUTO_CREATE=true`: QRIS unik dibuat otomatis saat customer PPPoE baru dibuat dan saat customer lama pertama kali membuka portal, idempotent. Nilai `false` berarti hanya admin yang membuat dari tombol customer.
- `PAYMENT_DEFAULT_GATEWAY` adalah gateway pertama yang dicoba. `PAYMENT_FALLBACK_CHAIN` adalah urutan lengkap sesudahnya. Default gateway wajib ada di fallback chain. Pilihan gateway eksplisit dari pelanggan tidak fallback diam-diam ke gateway lain jika gagal.
- `QRIS_STATIC_UNIQUE_CODE=false`: order sekali memakai payable sama dengan base. Hanya boleh jika admin sadar risiko tabrakan nominal, dan cek tabrakan payable aktif tetap jalan.
- `WIFI_LOGO_URL` dan `WIFI_TERMS_URL` opsional. Kosong berarti logo teks brand dan tautan syarat tidak tampil. URL wajib https jika terisi.
- `WIFI_PASSWORD_LENGTH` 8-16, default 8. Password voucher hotspot biasa tetap 8 karakter.
- `CRON_ENABLED=false`: endpoint cron menjawab 403 dan ticker tidak jalan. Task cron tidak jalan sama sekali, dashboard menampilkan peringatan.
- `MIKROTIK_HOST`, `MIKROTIK_PORT`, `MIKROTIK_USER`, `MIKROTIK_PASS`, `MIKROTIK_TLS` adalah bootstrap router default: jika tabel `routers` kosong dan `MIKROTIK_PASS` terisi, boot pertama membuat 1 router default dengan password terenkripsi. Jika tabel sudah berisi, env ini diabaikan dan router dikelola dari admin.
- `LOG_LEVEL` hanya `debug`, `info`, `warn`, `error`. Mode provider `*_MODE` hanya `sandbox` atau `production`.
- `FEATURE_BURSTCALC_APPLY` hanya env, tidak ada settings key dan tidak bisa dinyalakan dari UI. Mengubahnya wajib restart container dan dicatat di log boot beserta statusnya.
- `FEATURE_ZEROTIER_REMOTE` dan allowlist-nya hanya env, tidak ada settings key. Halaman settings hanya menampilkan status baca-saja. Alasannya rule DNAT di RouterOS juga harus diubah, jadi toggle UI saja akan memberi kesan palsu bahwa jalur sudah aman atau sudah mati.
- `BURSTCALC_APPLY_REQUIRE_PASSWORD=false` hanya boleh di development dan staging. Di production nilai `false` membuat boot gagal.
- `FEATURE_NODARA` bisa ditoggle dari settings `features.nodara` untuk menghentikan dan menyalakan semua kolektor Modul 11 tanpa restart, misalnya saat router sedang dirawat. Subflag telemetri, SNMP, endpoint statis, dan ping bisa ditoggle dari settings `features.telemetry`, `features.olt_snmp`, `features.static_endpoints`, dan `features.monitoring_ping`. Kredensial REST, host, dan secret notifikasi tetap hanya env. Toggle settings tidak bisa membuat kolektor jalan jika `NODARA_REST_PASS` kosong, dan tidak ada toggle settings untuk reboot ONU, backup router, lisensi, dan demo, keempatnya env-only.
- Ambang status, radius wilayah, dan interval polling Modul 11 dari settings berlaku pada siklus berikutnya tanpa restart. Perubahan scheme, port, user, password REST, dan TLS berlaku setelah restart container.
- `NODARA_GEOCODE_ENABLED=false` mematikan panggilan keluar geocoder sepenuhnya. Mentitik tetap jalan dengan waris wilayah tetangga dan koreksi manual.
- Telemetri, SNMP, dan endpoint statis default ON sebagai bagian Modul 11, tetapi diam dan berstatus `not_configured` jika prasyaratnya belum ada: telemetri menunggu `NODARA_REST_PASS` terisi karena user kolektornya sama `nodara-read`, SNMP menunggu minimal 1 baris `olts` aktif, endpoint statis menunggu minimal 1 baris `monitored_endpoints` aktif. Diam bukan error dan tidak membuat `/ready` gagal.
- Ambang Rx dari env adalah nilai awal. Settings `monitoring.rx_warn_dbm` dan `monitoring.rx_los_dbm` boleh menggesernya dari UI admin dengan validasi yang sama, env tetap menang jika settings belum pernah diubah admin. Daftar server ping situs ada di settings `monitoring.ping_sites`, bukan env.

Settings database menang untuk feature flag yang ditoggle dari Admin Pengaturan. Urutannya: nilai settings `features.*` jika ada, jika tidak ada nilai env. Mengubah env dan settings ke nilai berlawanan tanpa menyamakan keduanya adalah kesalahan operasional yang wajib terlihat di halaman settings sebagai peringatan beda nilai.

Daftar settings key resmi ada di §11.6.

---

## 11. Skema Database v1.0 (Lengkap)

Bab ini adalah DDL normatif. Implementasi `internal/store/schema.sql` wajib menghasilkan tabel, kolom, constraint, dan index yang sama maknanya. Menambah kolom nullable boleh lewat perubahan dokumen. Mengganti nama atau makna kolom tidak boleh.

### 11.1 Konvensi tipe data

- **Uang:** INTEGER rupiah, tidak pernah float. Nominal 150015 adalah integer di semua lapisan.
- **Tanggal bisnis:** TEXT `YYYY-MM-DD`, contoh `paid_until`, `period_start`, `period_end`, `due_date`.
- **Timestamp:** TEXT `YYYY-MM-DD HH:MM:SS` waktu Asia/Jakarta, contoh `created_at`, `paid_at`, `expires_at`. Format ini dipilih supaya perbandingan string dan urutan kronologis sama.
- **Boolean:** INTEGER 0 atau 1 dengan CHECK.
- **NULL lawan string kosong:** NULL berarti belum ada nilai. String kosong hanya untuk field teks opsional yang memang dikosongkan pengguna, misalnya `notes`. Kolom hash, token, dan referensi provider yang belum ada wajib NULL, bukan string kosong.
- **JSON:** TEXT, key ditulis sesuai kontrak Lampiran A. Tidak ada kode yang boleh bergantung urutan key JSON.
- **ID publik order:** `orders.public_token` 32 karakter hex dari 16 byte `crypto/rand`. Route publik memakai token ini, bukan ID numerik, supaya order orang lain tidak bisa ditebak berurutan.
- **Password voucher:** disimpan terenkripsi AES-256-GCM format Bab 16 di `vouchers.password_encrypted`, bukan plaintext.

### 11.2 DDL 39 tabel

```sql
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_by INTEGER REFERENCES users(id),
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  display_name TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin','operator','viewer')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS routers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  host TEXT NOT NULL,
  api_port INTEGER NOT NULL DEFAULT 8728 CHECK (api_port BETWEEN 1 AND 65535),
  api_username TEXT NOT NULL,
  api_password_encrypted TEXT NOT NULL,
  use_tls INTEGER NOT NULL DEFAULT 0 CHECK (use_tls IN (0,1)),
  tls_insecure INTEGER NOT NULL DEFAULT 0 CHECK (tls_insecure IN (0,1)),
  tls_cert_fingerprint_sha256 TEXT NOT NULL DEFAULT '',
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  nodara_enabled INTEGER NOT NULL DEFAULT 1 CHECK (nodara_enabled IN (0,1)),
  nodara_last_success_at TEXT,
  nodara_last_error TEXT NOT NULL DEFAULT '',
  wan_interface TEXT NOT NULL DEFAULT '',
  telemetry_last_success_at TEXT,
  telemetry_last_error TEXT NOT NULL DEFAULT '',
  backup_password_encrypted TEXT,
  backup_schedule TEXT NOT NULL DEFAULT 'off'
    CHECK (backup_schedule IN ('off','daily','weekly')),
  backup_time TEXT NOT NULL DEFAULT '02:30'
    CHECK (backup_time GLOB '[0-2][0-9]:[0-5][0-9]'),
  backup_weekday INTEGER NOT NULL DEFAULT 1 CHECK (backup_weekday BETWEEN 0 AND 6),
  backup_retain_count INTEGER NOT NULL DEFAULT 14
    CHECK (backup_retain_count BETWEEN 1 AND 365),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_one_default
  ON routers(is_default) WHERE is_default = 1;

CREATE TABLE IF NOT EXISTS network_nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  parent_id INTEGER REFERENCES network_nodes(id),
  olt_device_id INTEGER REFERENCES olts(id),
  type TEXT NOT NULL CHECK (type IN ('olt','pon','odc','odp')),
  nama TEXT NOT NULL,
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  suffix TEXT NOT NULL DEFAULT '',
  urut_wilayah INTEGER,
  kode_tampil TEXT NOT NULL DEFAULT '',
  kapasitas_port INTEGER CHECK (kapasitas_port IS NULL OR kapasitas_port > 0),
  catatan TEXT NOT NULL DEFAULT '',
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_network_nodes_kode_tampil
  ON network_nodes(router_id, kode_tampil)
  WHERE kode_tampil <> '' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_network_nodes_parent ON network_nodes(parent_id);
CREATE INDEX IF NOT EXISTS idx_network_nodes_router_type
  ON network_nodes(router_id, type);
CREATE INDEX IF NOT EXISTS idx_network_nodes_olt_device
  ON network_nodes(olt_device_id);

CREATE TABLE IF NOT EXISTS packages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL CHECK (service_type IN ('hotspot','pppoe')),
  price_idr INTEGER NOT NULL CHECK (price_idr > 0),
  duration_days INTEGER CHECK (duration_days IS NULL OR duration_days > 0),
  billing_period_months INTEGER CHECK (billing_period_months IS NULL OR billing_period_months > 0),
  profile_name TEXT NOT NULL DEFAULT '',
  rate_limit TEXT NOT NULL DEFAULT '',
  upload_max_kbps INTEGER CHECK (upload_max_kbps IS NULL OR upload_max_kbps BETWEEN 64 AND 10000000),
  download_max_kbps INTEGER CHECK (download_max_kbps IS NULL OR download_max_kbps BETWEEN 64 AND 10000000),
  upload_burst_ratio_pct INTEGER CHECK (upload_burst_ratio_pct IS NULL OR upload_burst_ratio_pct BETWEEN 100 AND 400),
  download_burst_ratio_pct INTEGER CHECK (download_burst_ratio_pct IS NULL OR download_burst_ratio_pct BETWEEN 100 AND 400),
  burst_threshold_pct INTEGER CHECK (burst_threshold_pct IS NULL OR burst_threshold_pct BETWEEN 10 AND 95),
  burst_limit_at_pct INTEGER CHECK (burst_limit_at_pct IS NULL OR burst_limit_at_pct BETWEEN 1 AND 100),
  burst_time_sec INTEGER CHECK (burst_time_sec IS NULL OR burst_time_sec BETWEEN 1 AND 60),
  burst_priority INTEGER CHECK (burst_priority IS NULL OR burst_priority BETWEEN 1 AND 8),
  rate_applied_router_id INTEGER REFERENCES routers(id),
  rate_applied_target_kind TEXT CHECK (rate_applied_target_kind IS NULL OR rate_applied_target_kind IN ('ppp','hotspot','queue')),
  rate_applied_target_name TEXT NOT NULL DEFAULT '',
  rate_applied_hash TEXT NOT NULL DEFAULT '',
  rate_applied_at TEXT,
  available_on_captive INTEGER NOT NULL DEFAULT 0 CHECK (available_on_captive IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (
    (service_type = 'hotspot' AND duration_days IS NOT NULL) OR
    (service_type = 'pppoe' AND billing_period_months IS NOT NULL)
  )
);

CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_code TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pppoe_username TEXT UNIQUE,
  pppoe_password_encrypted TEXT,
  portal_password_hash TEXT,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','isolated','stopped')),
  billing_anchor_day INTEGER CHECK (billing_anchor_day BETWEEN 1 AND 31),
  paid_until TEXT,
  service_guaranteed_until TEXT,
  balance_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
  odp_id INTEGER REFERENCES network_nodes(id),
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  suffix TEXT NOT NULL DEFAULT '',
  ikut_hitung INTEGER NOT NULL DEFAULT 1 CHECK (ikut_hitung IN (0,1)),
  secret_enabled INTEGER NOT NULL DEFAULT 1 CHECK (secret_enabled IN (0,1)),
  secret_seen_at TEXT,
  secret_missed_syncs INTEGER NOT NULL DEFAULT 0 CHECK (secret_missed_syncs >= 0),
  last_logged_out_at TEXT,
  monitor_label TEXT NOT NULL DEFAULT '',
  monitor_note TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  stopped_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_customers_status_paid_until
  ON customers(status, paid_until);
CREATE INDEX IF NOT EXISTS idx_customers_guarantee
  ON customers(service_guaranteed_until);
CREATE INDEX IF NOT EXISTS idx_customers_odp ON customers(odp_id);
CREATE INDEX IF NOT EXISTS idx_customers_router_pppoe
  ON customers(router_id, pppoe_username);

CREATE TABLE IF NOT EXISTS invoices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  qr_string TEXT,
  period_start TEXT NOT NULL,
  period_end TEXT NOT NULL,
  due_date TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'unpaid'
    CHECK (status IN ('unpaid','paid','expired','cancelled')),
  source TEXT NOT NULL DEFAULT 'manual'
    CHECK (source IN ('manual','cron','prepaid','double_pay','persistent')),
  paid_at TEXT,
  paid_amount INTEGER CHECK (paid_amount IS NULL OR paid_amount >= 0),
  payment_method TEXT,
  payment_ref TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = base_amount + unique_code),
  CHECK (period_end >= period_start)
);
CREATE INDEX IF NOT EXISTS idx_invoices_customer_status_due
  ON invoices(customer_id, status, due_date, id);
CREATE INDEX IF NOT EXISTS idx_invoices_payable_status
  ON invoices(payable_amount, status);

CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  public_token TEXT NOT NULL UNIQUE,
  source TEXT NOT NULL CHECK (source IN ('hotspot','captive_portal')),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  customer_id INTEGER REFERENCES customers(id),
  router_id INTEGER REFERENCES routers(id),
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  amount INTEGER NOT NULL CHECK (amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','cancelled','failed')),
  expires_at TEXT NOT NULL,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = amount + unique_code)
);
CREATE INDEX IF NOT EXISTS idx_orders_status_expires
  ON orders(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_orders_mac_status
  ON orders(client_mac, status);

CREATE TABLE IF NOT EXISTS vouchers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL UNIQUE REFERENCES orders(id),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  username TEXT NOT NULL UNIQUE,
  password_encrypted TEXT NOT NULL,
  source TEXT NOT NULL CHECK (source IN ('hotspot','captive')),
  profile_name TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','revoked','expired')),
  password_shown_at TEXT,
  revoked_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_vouchers_status_expires
  ON vouchers(status, expires_at);

CREATE TABLE IF NOT EXISTS customer_payment_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  provider TEXT NOT NULL,
  account_type TEXT NOT NULL CHECK (account_type IN ('persistent_va','qris_unique')),
  account_ref TEXT,
  account_number TEXT,
  qr_string TEXT,
  qris_unique_ref TEXT,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
  raw_json_masked TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (customer_id, provider, account_type)
);
CREATE INDEX IF NOT EXISTS idx_cpa_qris_ref
  ON customer_payment_accounts(qris_unique_ref);

CREATE TABLE IF NOT EXISTS payment_transactions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  provider_ref TEXT,
  merchant_ref TEXT NOT NULL UNIQUE,
  order_id INTEGER REFERENCES orders(id),
  invoice_id INTEGER REFERENCES invoices(id),
  customer_id INTEGER REFERENCES customers(id),
  payment_account_id INTEGER REFERENCES customer_payment_accounts(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','failed','expired','mismatch','unmatched')),
  payment_method TEXT NOT NULL DEFAULT '',
  qr_string TEXT,
  payment_url TEXT,
  va_number TEXT,
  raw_response_masked TEXT,
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pt_provider_ref
  ON payment_transactions(provider, provider_ref) WHERE provider_ref IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_pt_status_created
  ON payment_transactions(status, created_at);

CREATE TABLE IF NOT EXISTS webhook_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  event_key TEXT NOT NULL,
  provider_ref TEXT,
  merchant_ref TEXT,
  amount INTEGER,
  status TEXT NOT NULL DEFAULT 'received'
    CHECK (status IN ('received','processed','duplicate','invalid','mismatch','unmatched','ignored')),
  signature_valid INTEGER NOT NULL DEFAULT 0 CHECK (signature_valid IN (0,1)),
  simulated INTEGER NOT NULL DEFAULT 0 CHECK (simulated IN (0,1)),
  raw_body_hash TEXT NOT NULL,
  payload_masked TEXT,
  error_message TEXT NOT NULL DEFAULT '',
  processed_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE (provider, event_key)
);
CREATE INDEX IF NOT EXISTS idx_webhook_status_created
  ON webhook_events(status, created_at);

CREATE TABLE IF NOT EXISTS captive_portal_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_token_hash TEXT NOT NULL UNIQUE,
  router_id INTEGER REFERENCES routers(id),
  ssid TEXT NOT NULL,
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','ordered','paid','expired')),
  order_id INTEGER REFERENCES orders(id),
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_captive_status_expires
  ON captive_portal_sessions(status, expires_at);

CREATE TABLE IF NOT EXISTS customer_qris_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  fixed_code INTEGER NOT NULL CHECK (fixed_code > 0),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','quarantine','released')),
  assigned_at TEXT NOT NULL,
  released_at TEXT,
  quarantine_until TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = base_amount + fixed_code)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_code_one_active_customer
  ON customer_qris_codes(customer_id) WHERE status = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_code_active_payable
  ON customer_qris_codes(payable_amount) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_qris_code_quarantine
  ON customer_qris_codes(status, quarantine_until, payable_amount);

CREATE TABLE IF NOT EXISTS manual_qris_payments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  claim_type TEXT NOT NULL CHECK (claim_type IN ('claim','unmatched','double_pay')),
  claimed_amount INTEGER NOT NULL CHECK (claimed_amount > 0),
  verified_amount INTEGER CHECK (verified_amount IS NULL OR verified_amount > 0),
  payable_amount_snapshot INTEGER,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','confirmed','rejected','unmatched','matched')),
  claimed_at TEXT NOT NULL,
  verified_at TEXT,
  verified_by INTEGER REFERENCES users(id),
  bank_ref_note TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_manual_qris_status_claimed
  ON manual_qris_payments(status, claimed_at);
CREATE INDEX IF NOT EXISTS idx_manual_qris_amount_status
  ON manual_qris_payments(claimed_amount, status);

CREATE TABLE IF NOT EXISTS simulator_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  target_type TEXT NOT NULL CHECK (target_type IN ('order','invoice','payment_account')),
  target_id INTEGER NOT NULL,
  event TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('sign','bypass')),
  status TEXT NOT NULL,
  request_masked TEXT,
  response_masked TEXT,
  signature_masked TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_tester_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  status_code INTEGER,
  duration_ms INTEGER,
  request_masked TEXT,
  response_masked TEXT,
  error_message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_type TEXT NOT NULL,
  router_id INTEGER REFERENCES routers(id),
  payload_json TEXT NOT NULL,
  dedupe_key TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','running','succeeded','failed','dead')),
  attempts INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 10,
  next_attempt_at TEXT NOT NULL,
  locked_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_retry_dedupe_open
  ON retry_queue(dedupe_key) WHERE status IN ('pending','running');
CREATE INDEX IF NOT EXISTS idx_retry_due
  ON retry_queue(status, next_attempt_at, id);

CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_hash TEXT NOT NULL UNIQUE,
  user_type TEXT NOT NULL CHECK (user_type IN ('admin','viewer','customer')),
  user_id INTEGER NOT NULL,
  csrf_token_hash TEXT NOT NULL,
  ingress TEXT NOT NULL DEFAULT 'public' CHECK (ingress IN ('public','zerotier','lan','tailscale')),
  ip_address TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS rate_limits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  bucket_key TEXT NOT NULL,
  window_start TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0,
  expires_at TEXT NOT NULL,
  UNIQUE (bucket_key, window_start)
);
CREATE INDEX IF NOT EXISTS idx_rate_limits_expires ON rate_limits(expires_at);

CREATE TABLE IF NOT EXISTS job_state (
  task_name TEXT PRIMARY KEY,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'never',
  last_summary_json TEXT,
  next_run_at TEXT,
  locked_until TEXT
);


CREATE TABLE IF NOT EXISTS burst_presets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL DEFAULT 'any'
    CHECK (service_type IN ('any','pppoe','hotspot','queue')),
  upload_max_kbps INTEGER NOT NULL CHECK (upload_max_kbps BETWEEN 64 AND 10000000),
  download_max_kbps INTEGER NOT NULL CHECK (download_max_kbps BETWEEN 64 AND 10000000),
  upload_burst_ratio_pct INTEGER NOT NULL DEFAULT 200
    CHECK (upload_burst_ratio_pct BETWEEN 100 AND 400),
  download_burst_ratio_pct INTEGER NOT NULL DEFAULT 200
    CHECK (download_burst_ratio_pct BETWEEN 100 AND 400),
  threshold_pct INTEGER NOT NULL DEFAULT 75 CHECK (threshold_pct BETWEEN 10 AND 95),
  limit_at_pct INTEGER NOT NULL DEFAULT 50 CHECK (limit_at_pct BETWEEN 1 AND 100),
  burst_time_sec INTEGER NOT NULL DEFAULT 8 CHECK (burst_time_sec BETWEEN 1 AND 60),
  priority INTEGER NOT NULL DEFAULT 8 CHECK (priority BETWEEN 1 AND 8),
  is_builtin INTEGER NOT NULL DEFAULT 0 CHECK (is_builtin IN (0,1)),
  created_by INTEGER REFERENCES users(id),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_burst_presets_name_ci
  ON burst_presets(lower(name));

CREATE TABLE IF NOT EXISTS burst_journal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL CHECK (kind IN ('calc','apply','restore')),
  status TEXT NOT NULL DEFAULT 'succeeded'
    CHECK (status IN ('running','succeeded','failed','conflict','unverified')),
  client_request_id TEXT UNIQUE,
  payload_hash TEXT NOT NULL DEFAULT '',
  result_id TEXT NOT NULL DEFAULT '',
  input_json TEXT NOT NULL,
  result_json TEXT NOT NULL,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  target_kind TEXT CHECK (target_kind IS NULL OR target_kind IN ('ppp','hotspot','queue')),
  target_routeros_id TEXT NOT NULL DEFAULT '',
  target_name TEXT NOT NULL DEFAULT '',
  previous_fields_json TEXT,
  applied_fields_json TEXT,
  previous_raw_json TEXT,
  readback_raw_json TEXT,
  restore_of_id INTEGER REFERENCES burst_journal(id),
  error_message TEXT NOT NULL DEFAULT '',
  actor_user_id INTEGER REFERENCES users(id),
  ip_address TEXT NOT NULL DEFAULT '',
  ingress TEXT NOT NULL DEFAULT 'public'
    CHECK (ingress IN ('public','zerotier','lan','tailscale')),
  created_at TEXT NOT NULL,
  finished_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_burst_journal_created
  ON burst_journal(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_burst_journal_package
  ON burst_journal(package_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_burst_journal_target
  ON burst_journal(router_id, target_kind, target_name, created_at DESC);

CREATE TABLE IF NOT EXISTS pppoe_presence (
  customer_id INTEGER PRIMARY KEY REFERENCES customers(id),
  router_id INTEGER NOT NULL REFERENCES routers(id),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  session_count INTEGER NOT NULL DEFAULT 0 CHECK (session_count >= 0),
  ip_address TEXT NOT NULL DEFAULT '',
  caller_id TEXT NOT NULL DEFAULT '',
  uptime_sec INTEGER NOT NULL DEFAULT 0 CHECK (uptime_sec >= 0),
  last_online_at TEXT,
  last_offline_at TEXT,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_presence_router_online
  ON pppoe_presence(router_id, online);

CREATE TABLE IF NOT EXISTS unmapped_secrets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  pppoe_username TEXT NOT NULL,
  profile TEXT NOT NULL DEFAULT '',
  secret_enabled INTEGER NOT NULL DEFAULT 1 CHECK (secret_enabled IN (0,1)),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  ip_address TEXT NOT NULL DEFAULT '',
  caller_id TEXT NOT NULL DEFAULT '',
  first_seen_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  UNIQUE (router_id, pppoe_username)
);
CREATE INDEX IF NOT EXISTS idx_unmapped_router_online
  ON unmapped_secrets(router_id, online);

CREATE TABLE IF NOT EXISTS node_status_state (
  node_id INTEGER PRIMARY KEY REFERENCES network_nodes(id),
  status TEXT NOT NULL DEFAULT 'abu'
    CHECK (status IN ('hijau','kuning','kuning_tua','merah','abu')),
  eligible INTEGER NOT NULL DEFAULT 0 CHECK (eligible >= 0),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online >= 0),
  offline INTEGER NOT NULL DEFAULT 0 CHECK (offline >= 0),
  persen_offline INTEGER NOT NULL DEFAULT 0
    CHECK (persen_offline BETWEEN 0 AND 100),
  burst INTEGER NOT NULL DEFAULT 0 CHECK (burst IN (0,1)),
  certainty TEXT NOT NULL DEFAULT 'dugaan'
    CHECK (certainty IN ('dugaan','terkonfirmasi_onu','bertentangan')),
  onu_offline_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_offline_eligible >= 0),
  onu_online_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_online_eligible >= 0),
  onu_unknown_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_unknown_eligible >= 0),
  candidate_since TEXT,
  down_since TEXT,
  episode_key TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS nodara_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  node_id INTEGER REFERENCES network_nodes(id),
  customer_id INTEGER REFERENCES customers(id),
  olt_id INTEGER REFERENCES olts(id),
  onu_id INTEGER REFERENCES onu_devices(id),
  endpoint_id INTEGER REFERENCES monitored_endpoints(id),
  jenis TEXT NOT NULL CHECK (jenis IN
    ('customer_online','customer_offline','node_down','node_pulih',
     'sync_putus','sync_pulih','secret_hilang','secret_kembali',
     'onu_online','onu_offline','onu_rx_lemah','onu_rx_pulih',
     'olt_sync_putus','olt_sync_pulih',
     'telemetry_putus','telemetry_pulih',
     'endpoint_online','endpoint_offline',
     'router_backup_sukses','router_backup_gagal')),
  severity TEXT NOT NULL DEFAULT 'info'
    CHECK (severity IN ('info','warning','critical')),
  pesan TEXT NOT NULL,
  terdampak INTEGER NOT NULL DEFAULT 0 CHECK (terdampak >= 0),
  total INTEGER NOT NULL DEFAULT 0 CHECK (total >= 0),
  episode_key TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_nodara_events_created
  ON nodara_events(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_node
  ON nodara_events(node_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_customer
  ON nodara_events(customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_olt
  ON nodara_events(olt_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_onu
  ON nodara_events(onu_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_endpoint
  ON nodara_events(endpoint_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_jenis_created
  ON nodara_events(jenis, created_at DESC);

CREATE TABLE IF NOT EXISTS notification_channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL CHECK (provider IN ('telegram','webhook')),
  nama TEXT NOT NULL,
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_ref TEXT NOT NULL DEFAULT '',
  min_severity TEXT NOT NULL DEFAULT 'warning'
    CHECK (min_severity IN ('info','warning','critical')),
  cooldown_sec INTEGER NOT NULL DEFAULT 900 CHECK (cooldown_sec >= 0),
  enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (provider, nama)
);

CREATE TABLE IF NOT EXISTS notification_outbox (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel_id INTEGER NOT NULL REFERENCES notification_channels(id),
  event_id INTEGER REFERENCES nodara_events(id),
  dedup_key TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'antre'
    CHECK (status IN ('antre','terkirim','gagal','kedaluwarsa')),
  attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_retry_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  sent_at TEXT,
  UNIQUE (channel_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS idx_outbox_status_retry
  ON notification_outbox(status, next_retry_at);

CREATE TABLE IF NOT EXISTS geocode_cache (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  lat_bulat REAL NOT NULL,
  lng_bulat REAL NOT NULL,
  provider TEXT NOT NULL,
  hasil_json TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE (provider, lat_bulat, lng_bulat)
);

CREATE TABLE IF NOT EXISTS maintenance_windows (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER REFERENCES network_nodes(id),
  mulai_at TEXT NOT NULL,
  selesai_at TEXT NOT NULL,
  alasan TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES users(id),
  created_at TEXT NOT NULL,
  CHECK (selesai_at > mulai_at)
);
CREATE INDEX IF NOT EXISTS idx_maintenance_node_time
  ON maintenance_windows(node_id, mulai_at, selesai_at);

CREATE TABLE IF NOT EXISTS olts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  name TEXT NOT NULL,
  host TEXT NOT NULL,
  snmp_port INTEGER NOT NULL DEFAULT 161 CHECK (snmp_port BETWEEN 1 AND 65535),
  snmp_version TEXT NOT NULL DEFAULT 'v2c' CHECK (snmp_version IN ('v1','v2c')),
  profile_key TEXT NOT NULL DEFAULT 'generic',
  custom_oid_json TEXT NOT NULL DEFAULT '{}',
  community_read_encrypted TEXT NOT NULL,
  community_write_encrypted TEXT,
  poll_interval_sec INTEGER CHECK (poll_interval_sec IS NULL OR poll_interval_sec BETWEEN 15 AND 3600),
  onu_web_scheme TEXT NOT NULL DEFAULT 'http' CHECK (onu_web_scheme IN ('http','https')),
  onu_web_port INTEGER NOT NULL DEFAULT 80 CHECK (onu_web_port BETWEEN 1 AND 65535),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_success_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  last_onu_count INTEGER NOT NULL DEFAULT 0 CHECK (last_onu_count >= 0),
  notes TEXT NOT NULL DEFAULT '',
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_olts_router_name
  ON olts(router_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_olts_router_active
  ON olts(router_id, is_active);

CREATE TABLE IF NOT EXISTS onu_devices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  olt_id INTEGER NOT NULL REFERENCES olts(id),
  onu_index TEXT NOT NULL,
  sn TEXT NOT NULL DEFAULT '',
  mac TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unknown'
    CHECK (status IN ('online','offline','unknown')),
  rx_dbm_x10 INTEGER CHECK (rx_dbm_x10 IS NULL OR rx_dbm_x10 BETWEEN -500 AND 100),
  tx_dbm_x10 INTEGER CHECK (tx_dbm_x10 IS NULL OR tx_dbm_x10 BETWEEN -500 AND 100),
  rx_state TEXT NOT NULL DEFAULT 'unknown'
    CHECK (rx_state IN ('normal','weak','los','unknown')),
  distance_m INTEGER CHECK (distance_m IS NULL OR distance_m >= 0),
  ip_address TEXT NOT NULL DEFAULT '',
  customer_id INTEGER REFERENCES customers(id),
  link_source TEXT NOT NULL DEFAULT '' CHECK (link_source IN ('','manual','auto')),
  linked_by INTEGER REFERENCES users(id),
  linked_at TEXT,
  missing_polls INTEGER NOT NULL DEFAULT 0 CHECK (missing_polls >= 0),
  first_seen_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  last_online_at TEXT,
  last_offline_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (olt_id, onu_index),
  CHECK ((customer_id IS NULL) = (link_source = ''))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_onu_customer
  ON onu_devices(customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_onu_olt_status ON onu_devices(olt_id, status);
CREATE INDEX IF NOT EXISTS idx_onu_mac ON onu_devices(mac) WHERE mac <> '';
CREATE INDEX IF NOT EXISTS idx_onu_sn ON onu_devices(sn) WHERE sn <> '';

CREATE TABLE IF NOT EXISTS onu_rx_samples (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  onu_id INTEGER NOT NULL REFERENCES onu_devices(id),
  rx_dbm_x10 INTEGER NOT NULL CHECK (rx_dbm_x10 BETWEEN -500 AND 100),
  sampled_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_onu_rx_samples_onu_time
  ON onu_rx_samples(onu_id, sampled_at DESC);

CREATE TABLE IF NOT EXISTS monitored_endpoints (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  customer_id INTEGER REFERENCES customers(id),
  odp_id INTEGER REFERENCES network_nodes(id),
  name TEXT NOT NULL,
  ip_address TEXT NOT NULL,
  queue_name TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  fail_count INTEGER NOT NULL DEFAULT 0 CHECK (fail_count >= 0),
  latency_ms INTEGER CHECK (latency_ms IS NULL OR latency_ms >= 0),
  last_ping_at TEXT,
  last_online_at TEXT,
  last_offline_at TEXT,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_endpoints_router_ip
  ON monitored_endpoints(router_id, ip_address) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_endpoints_router_online
  ON monitored_endpoints(router_id, online);

CREATE TABLE IF NOT EXISTS bw_daily (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  interface_name TEXT NOT NULL,
  tanggal TEXT NOT NULL,
  rx_bytes INTEGER NOT NULL DEFAULT 0 CHECK (rx_bytes >= 0),
  tx_bytes INTEGER NOT NULL DEFAULT 0 CHECK (tx_bytes >= 0),
  updated_at TEXT NOT NULL,
  UNIQUE (router_id, interface_name, tanggal)
);
CREATE INDEX IF NOT EXISTS idx_bw_daily_router_tanggal
  ON bw_daily(router_id, tanggal DESC);

CREATE TABLE IF NOT EXISTS router_backups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  filename TEXT NOT NULL UNIQUE,
  size_bytes INTEGER NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  sha256 TEXT NOT NULL DEFAULT '',
  trigger_kind TEXT NOT NULL CHECK (trigger_kind IN ('manual','scheduled','cli')),
  status TEXT NOT NULL DEFAULT 'running'
    CHECK (status IN ('running','success','failed','deleted','missing')),
  error_masked TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES users(id),
  started_at TEXT NOT NULL,
  finished_at TEXT,
  deleted_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_router_backups_router_started
  ON router_backups(router_id, started_at DESC);

CREATE TABLE IF NOT EXISTS app_license (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  app_id TEXT NOT NULL UNIQUE,
  tier TEXT NOT NULL DEFAULT '',
  max_routers INTEGER CHECK (max_routers IS NULL OR max_routers > 0),
  max_olts INTEGER CHECK (max_olts IS NULL OR max_olts > 0),
  payload_json TEXT NOT NULL DEFAULT '',
  signature TEXT NOT NULL DEFAULT '',
  expires_at TEXT,
  activated_by INTEGER REFERENCES users(id),
  activated_at TEXT,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_trail (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor_type TEXT NOT NULL CHECK (actor_type IN ('admin','operator','viewer','customer','system','provider')),
  actor_id INTEGER,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL DEFAULT '',
  entity_id INTEGER,
  metadata_masked TEXT,
  ip_address TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_action_created
  ON audit_trail(action, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_entity
  ON audit_trail(entity_type, entity_id, created_at);
```

39 tabel: `settings`, `users`, `routers`, `network_nodes`, `packages`, `customers`, `invoices`, `orders`, `vouchers`, `customer_payment_accounts`, `payment_transactions`, `webhook_events`, `captive_portal_sessions`, `customer_qris_codes`, `manual_qris_payments`, `simulator_runs`, `api_tester_runs`, `retry_queue`, `sessions`, `rate_limits`, `job_state`, `burst_presets`, `burst_journal`, `audit_trail`. Tabel Modul 11 adalah `network_nodes`, `pppoe_presence`, `unmapped_secrets`, `node_status_state`, `nodara_events`, `notification_channels`, `notification_outbox`, `geocode_cache`, `maintenance_windows`, `olts`, `onu_devices`, `onu_rx_samples`, `monitored_endpoints`, `bw_daily`, `router_backups`, dan `app_license`. Presence dipisah dari `customers` supaya polling tidak menyentuh baris uang dan `updated_at` pelanggan. Rate DL/UL, resource router, dan hasil ping situs tidak punya tabel: semuanya state memori §12.11, yang disimpan hanya agregat `bw_daily` dan sampel Rx hemat.

Catatan constraint penting:

- `customer_qris_codes.payable_amount` adalah snapshot base saat assign. Jika harga paket berubah, baris aktif wajib diperbarui base dan payable-nya dalam transaksi yang sama dengan perubahan harga, dan tabrakan payable baru wajib ditolak sebelum harga disimpan. Invoice lama mempertahankan payable lamanya.
- Karantina kode: saat pelanggan berhenti, baris aktif berubah `quarantine`, `quarantine_until` = tanggal berhenti + `QRIS_FIXED_CODE_QUARANTINE_DAYS`. Assign baru yang payable-nya sama dengan baris karantina yang belum lewat wajib ditolak. Cron `logs` mengubah karantina lewat menjadi `released`.
- `retry_queue.dedupe_key` contoh: `hotspot_create:order:123`, `pppoe_disable:customer:45`. Job yang sama tidak boleh antre 2 kali selama status pending atau running.
- Kolom numerik burst di `packages` boleh kosong semua untuk paket lama atau paket yang rate-nya ditulis manual. Jika 1 kolom numerik terisi, service wajib memastikan semua kolom numerik terisi dan `rate_limit` sama dengan hasil hitungnya. Setengah terisi ditolak di service, bukan dibiarkan jadi data ambigu.
- `packages.rate_applied_hash` adalah hash field kanonik hasil apply terakhir yang terverifikasi. Mengubah rate paket sesudah apply wajib mengosongkan `rate_applied_at` dan hash, supaya status terverifikasi tidak menempel pada nilai baru yang belum diterapkan.
- `burst_presets.is_builtin=1` tidak bisa dihapus dan tidak bisa diubah dari UI. Admin menyalinnya menjadi preset pengguna jika ingin mengubah.
- `burst_journal` baris `apply` dan `restore` dibuat dengan status `running` sebelum set ke RouterOS, lalu diperbarui ke status akhir. Baris `running` yang lebih tua dari 5 menit ditampilkan sebagai belum terverifikasi dan wajib dicek read-back manual dari UI, tidak di-retry otomatis dan tidak dianggap sukses.
- `sessions.ingress` mengikat session ke jalur loginnya. Token session publik yang dikirim ke origin ZeroTier, dan sebaliknya, ditolak walaupun tokennya benar.
- `customers.odp_id` hanya boleh menunjuk node `type='odp'` pada `router_id` yang sama dengan customer. Ini ditegakkan service dalam transaksi assign, karena CHECK SQLite tidak bisa membaca tabel lain. Pelanggan tanpa `router_id` tidak bisa di-assign ke ODP sebelum router-nya diisi.
- Hierarki `network_nodes` hanya `olt -> pon -> odc -> odp`, ODP boleh langsung di bawah PON, siklus parent ditolak, node dan induknya harus satu `router_id`. Node beranak atau berisi pelanggan tidak bisa dihapus, hanya `deleted_at` setelah kosong.
- `notification_channels.config_json` tidak boleh berisi secret. Isinya hanya konfigurasi non-secret seperti chat ID ter-mask dan host webhook. Secret dirujuk `secret_ref` berbentuk `env:NAMA_ENV` dan dibaca dari env saat kirim.
- Koordinat `geocode_cache` dibulatkan 4 angka desimal, sekitar 11 meter, sebelum disimpan. Titik persis pelanggan tidak dikirim ke geocoder lebih presisi dari kebutuhan wilayah.
- `users.role='viewer'` hanya sah untuk Modul 11. Viewer tidak punya baris customer dan tidak bisa login portal pelanggan.
- `users.role='operator'` dan `users.role='viewer'` hanya sah untuk Modul 11. Keduanya tidak punya baris customer dan tidak bisa login portal pelanggan. Operator menulis hanya 4 aksi jaringan Bab 13, viewer tidak menulis apa pun.
- `network_nodes.olt_device_id` hanya boleh terisi pada node `type='olt'` dan OLT-nya wajib satu `router_id` dengan node. Ditegakkan service, karena CHECK tidak bisa membaca tabel lain. Menghapus perangkat OLT adalah soft delete `olts.deleted_at` dan mengosongkan `olt_device_id` node yang menunjuknya dalam transaksi yang sama, topologi dan riwayat ONU tidak ikut hilang.
- `olts.community_read_encrypted` dan `community_write_encrypted` memakai format AES-256-GCM Bab 16 yang sama dengan password router. Form OLT tidak pernah menampilkan community kembali: field kosong saat update berarti tetap, menghapus community tulis butuh centang eksplisit. `custom_oid_json` hanya boleh berisi pemetaan OID hasil scan atau deepscan, divalidasi service sebagai objek nama ke OID numerik, bukan perintah.
- `onu_devices.rx_dbm_x10` dan `tx_dbm_x10` adalah dBm kali 10 sebagai integer, contoh -253 berarti -25,3 dBm. Float tidak disimpan supaya perbandingan ambang dan delta sampel persis. `mac` disimpan ternormalisasi huruf besar dengan titik dua, kosong jika profil tidak menyediakannya.
- 1 customer maksimal 1 ONU terhubung, ditegakkan indeks unik parsial `idx_onu_customer`. Korelasi otomatis yang menabrak batas ini dibuang dan dicatat log, bukan menimpa link existing.
- `monitored_endpoints.odp_id` jika terisi wajib node `type='odp'` satu router dengan endpoint, dan `customer_id` jika terisi wajib customer satu router. Endpoint tidak masuk denominator walaupun punya ODP.
- `bw_daily.tanggal` adalah tanggal Asia/Jakarta format `YYYY-MM-DD`. Baris hari berjalan diperbarui flush berkala §12.11, bukan tiap siklus telemetri.
- `router_backups.filename` hanya nama file, bukan path. Path dibentuk service dari `ROUTER_BACKUP_DIR` dan nama itu, dan nama dari database tidak pernah dipercaya sebagai path tanpa validasi basename.
- `app_license` tepat 1 baris `id=1`, dibuat `billas migrate` dengan `app_id` acak 16 byte hex dari `crypto/rand` jika belum ada. Restore database membawa App ID yang sama, jadi lisensi mengikuti database, sesuai sifatnya sebagai pagar distribusi ringan.

### 11.3 Skema awal dan `billas migrate`

- `billas migrate` menjalankan DDL §11.2 dalam 1 transaksi, mengisi seed §11.6, lalu menyetel `PRAGMA user_version = 1`.
- Runner idempotent: menjalankan `billas migrate` 2 kali menghasilkan skema yang sama dan tidak mengubah data bisnis. Dibuktikan test Bab 18.
- `AUTO_MIGRATE=1` menjalankan migrate saat boot 1 kali. Default `0`, migrate dijalankan eksplisit sebelum `serve` pertama.
- Jika `user_version` lebih besar dari yang dikenal binary, boot gagal dengan pesan versi. Binary lama tidak boleh menulis database skema lebih baru.
- Perubahan skema setelah v1.0 memakai file migrasi bernomor di `internal/store/migrations/`, additive, dan menaikkan `user_version` 1 angka per migrasi.

### 11.4 Konkurensi: tulis serial, baca bebas

- 1 pool tulis dengan `SetMaxOpenConns(1)`, atau mutex tulis global di store. Semua `INSERT`, `UPDATE`, `DELETE` lewat jalur ini.
- Pool baca terpisah boleh lebih dari 1 koneksi, memanfaatkan WAL.
- Transaksi bisnis yang mengubah lebih dari 1 tabel, misalnya konfirmasi claim QRIS yang mengubah `manual_qris_payments`, `invoices`, `customers`, `retry_queue`, dan `audit_trail`, wajib 1 transaksi. Gagal di tengah berarti rollback penuh.
- Claim atomik `retry_queue` dan `job_state` memakai update bersyarat dalam transaksi.
- `busy_timeout` 5000 ms sesuai DSN §8.2.
- Error `database is locked` yang lolos ke pengguna adalah bug. Di log wajib tercatat dengan konteks operasi dan request ID.
- Transaksi diff Modul 11 memakai jalur tulis serial yang sama dan hanya berisi perubahan siklus itu. Poller tidak memegang transaksi selama request REST berjalan, dan tidak menulis apa pun pada siklus tanpa perubahan.
- Snapshot peta dan topologi dibaca dari cache memori yang diganti atomik sesudah transaksi diff commit. Pembaca tidak pernah melihat status setengah terhitung.

### 11.5 Backup dan restore

- `billas backup` menyalin database dengan cara aman WAL: checkpoint, lalu copy, atau `VACUUM INTO` file tujuan. Copy file mentah saat WAL aktif tanpa checkpoint dilarang.
- Nama file: `billas-<YYYYMMDD-HHMMSS>.db` di `/data/backups/`. Cron `backup` menghapus backup lebih tua dari 30 hari, menyisakan minimal 7 file terakhir.
- Restore: hentikan container app, salin file backup menjadi `/data/billas.db`, hapus file `-wal` dan `-shm` lama, jalankan `billas migrate`, nyalakan app, cek `/ready`. Drill restore masuk checklist Bab 18, bukan teori.
- Backup tidak berisi env dan secret. Restore tanpa `.env` yang benar tidak akan membuat gateway dan QRIS jalan, dan itu memang disengaja.
- Backup yang sama memuat titik, mapping ODP, node, event, OLT, ONU, endpoint statis, dan lisensi Modul 11, karena 1 database. Community SNMP di dalamnya tetap terenkripsi dan hanya bisa dibuka dengan `ENCRYPTION_KEY` yang sama. Restore mengembalikan monitoring dan billing ke titik waktu yang sama. Presence hasil restore dianggap basi sampai polling pertama sesudah restore selesai, dan diff pertamanya ditandai pemulihan.
- File backup konfigurasi RouterOS di `/data/mtbackup/` tidak ikut backup database dan tidak ikut restore database. Sesudah restore, baris `router_backups` yang file-nya tidak ada ditandai `missing` saat daftar dibuka, bukan ditampilkan sebagai bisa diunduh. Backup folder `mtbackup` adalah tanggung jawab operator di luar app.

### 11.6 Seed settings dan job_state

Seed `settings` saat migrate pertama, hanya jika key belum ada:

| Key | Nilai awal |
|---|---|
| `features.persistent_account` | `false` |
| `features.pppoe_qris_unique` | `true` |
| `features.wifi_captive_portal` | `true` |
| `features.webhook_simulator` | `false` |
| `features.api_tester` | `false` |
| `features.qris_dynamic_poster` | `true` |
| `features.qris_notification_listener` | `false` |
| `features.burstcalc` | `true` |
| `features.nodara` | `true` |
| `nodara.status_down_percent` | `75` |
| `nodara.status_warn_percent` | `50` |
| `nodara.status_down_min_customers` | `3` |
| `nodara.status_hold_sec` | `20` |
| `nodara.notify_enabled` | `true` |
| `nodara.notify_cooldown_sec` | `900` |
| `nodara.geocode_enabled` | `true` |
| `features.telemetry` | `true` |
| `features.olt_snmp` | `true` |
| `features.static_endpoints` | `true` |
| `features.monitoring_ping` | `true` |
| `monitoring.rx_warn_dbm` | `-25` |
| `monitoring.rx_los_dbm` | `-27` |
| `monitoring.ping_sites` | `[]` |
| `monitoring.sound_enabled` | `false` |
| `qris.fixed_code_enabled` | `true` |
| `qris.claim_enabled` | `true` |
| `site.brand_name` | `R.NET WIFI` |
| `site.wifi_brand_name` | `RTRWNET` |

Pemetaan settings ke env: `features.persistent_account` ke `FEATURE_PERSISTENT_ACCOUNT`, `features.pppoe_qris_unique` ke `FEATURE_PPPOE_QRIS_UNIQUE`, `features.wifi_captive_portal` ke `FEATURE_WIFI_CAPTIVE_PORTAL`, `features.webhook_simulator` ke `FEATURE_WEBHOOK_SIMULATOR`, `features.api_tester` ke `FEATURE_API_TESTER`, `features.qris_dynamic_poster` ke `FEATURE_QRIS_DYNAMIC_POSTER`, `features.qris_notification_listener` ke `FEATURE_QRIS_NOTIFICATION_LISTENER`, `qris.fixed_code_enabled` ke `QRIS_FIXED_CODE_ENABLED`, `qris.claim_enabled` ke `QRIS_CLAIM_ENABLED`, `features.burstcalc` ke `FEATURE_BURSTCALC`, `features.nodara` ke `FEATURE_NODARA`, `features.telemetry` ke `FEATURE_TELEMETRY`, `features.olt_snmp` ke `FEATURE_OLT_SNMP`, `features.static_endpoints` ke `FEATURE_STATIC_ENDPOINTS`, `features.monitoring_ping` ke `FEATURE_MONITORING_PING`. `monitoring.rx_warn_dbm` dan `monitoring.rx_los_dbm` menggeser ambang env `ONU_RX_WARN_DBM` dan `ONU_RX_LOS_DBM` sesudah admin mengubahnya. `monitoring.ping_sites` adalah JSON array maksimal 8 objek `{"nama":"...","target":"IP atau hostname"}`, divalidasi service. `monitoring.sound_enabled` hanya preferensi bunyi browser dashboard. Tidak ada settings key untuk apply BurstCalc, remote ZeroTier, reboot ONU, backup router, lisensi, dan demo, semuanya env-only Bab 10.

Seed `job_state` 10 baris:
Seed `burst_presets` 4 baris builtin saat migrate pertama, hanya jika nama belum ada: `5M/10M`, `10M/20M`, `15M/30M`, `25M/50M`, semuanya upload/download, rasio burst 200 persen, threshold 75, limit-at 50, burst-time 8, priority 8, `service_type='any'`, `is_builtin=1`.
 `invoices`, `isolir`, `vouchers`, `order_expire`, `invoice_expire`, `backup`, `logs`, `captive_sessions`, `nodara_cleanup`, `router_backup`, semua `last_status='never'`, `next_run_at` kosong yang berarti boleh jalan pada pemicu pertama.

Admin pertama tidak di-seed dari env. Dibuat dengan subcommand:

```bash
BILLAS_ADMIN_PASSWORD='ganti-dengan-password-kuat' billas admin-create --username admin --display-name Admin
```

Subcommand menolak jalan jika username sudah ada, password kurang dari 12 karakter, atau env password kosong. Password tidak pernah diterima sebagai argumen command line karena terlihat di daftar proses.
Akun operator dan viewer dibuat dengan subcommand yang sama memakai `--role operator` atau `--role viewer`. Role selain `admin`, `operator`, dan `viewer` ditolak. Operator dan viewer pertama tidak dibuat otomatis dan tidak di-seed dari env, dan tidak ada akun bawaan apa pun dari rencana NMS standalone.

---

## 12. Kontrak Service Layer v1.0

### 12.1 Payment Gateway Abstraction

```go
type Provider interface {
    Name() string
    CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error)
    VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error)
    NormalizeWebhook(rawBody []byte) (WebhookEvent, error)
    CreatePersistentAccount(ctx context.Context, req PersistentRequest) (PersistentAccount, error)
    CreateQrisUnique(ctx context.Context, req QrisUniqueRequest) (QrisUniqueAccount, error)
    BuildSimulatedWebhook(target SimTarget, event string, amountOverride *int64) (SimulatedWebhook, error)
    APITesterBaseURL() (string, error)
    APITesterAllowedPaths() []string
    APITesterHeaders() (map[string]string, error)
    APITesterSecrets() []string
}
```

Aturan: provider yang tidak mendukung operasi mengembalikan `ErrNotSupported`. Raw body webhook diteruskan apa adanya, tidak di-parse lalu di-serialize ulang sebelum verifikasi signature. Semua nominal di interface ini INTEGER rupiah. Nominal provider yang datang sebagai string desimal, misalnya `150015.00`, wajib di-parse ketat: bagian desimal harus nol, jika tidak event masuk mismatch.

`WebhookEvent` hasil normalisasi wajib memuat: `provider`, `event_key`, `provider_ref`, `merchant_ref`, `amount_idr`, `status` (`paid`, `pending`, `failed`, `expired`), `payment_method`, dan `paid_at` jika ada. `event_key` adalah kunci idempotency: gabungan provider, referensi transaksi, status, dan amount yang dinormalisasi. Event yang sama datang 2 kali menghasilkan `event_key` yang sama.

### 12.2 Kemampuan dan verifikasi signature per provider

| Provider | Transaksi sekali | Akun persisten | QRIS unik pelanggan | Verifikasi webhook |
|---|---|---|---|---|
| Tripay | Ya | Tidak | Tidak | Header `X-Callback-Signature` sama dengan HMAC-SHA256 hex dari raw body memakai `TRIPAY_PRIVATE_KEY` |
| Midtrans | Ya | Ya | Ya | Field `signature_key` sama dengan SHA512 hex dari `order_id + status_code + gross_amount + secret`, secret adalah `MIDTRANS_SIGNATURE_SECRET_KEY` jika terisi, jika kosong `MIDTRANS_SERVER_KEY` |
| Xendit | Ya | Ya | Ya | Header `x-callback-token` sama persis dengan `XENDIT_WEBHOOK_TOKEN`, dibandingkan constant-time |
| Duitku | Ya | Ya | Ya | Form field `signature` sama dengan HMAC-SHA256 hex memakai `DUITKU_API_KEY` sebagai key. Billas memakai `signatureVersion=2`, string yang ditandatangani `merchantCode + amount + merchantOrderId + reference + paymentCode + resultCode + publisherOrderId` |
| QRIS statis | Ya, nominal terkunci | Tidak, kode tetap Modul 8 | Tidak | Tidak ada webhook. Bukti pembayaran adalah claim dan konfirmasi manual, atau notification listener fase 2 |

Aturan provider:

- Base URL sandbox dan production per provider adalah konstanta di file provider, dipilih dari env `*_MODE`. Tidak ada base URL dari input pengguna.
- Timeout HTTP client provider 15 detik, tidak mengikuti redirect untuk POST transaksi.
- Setiap provider yang dinyalakan wajib punya fixture sandbox: 1 contoh body webhook lunas dan signature-nya tersimpan sebagai test fixture dengan secret contoh, bukan secret produksi. Provider tanpa fixture tidak boleh dinyalakan di production. Ini pagar terhadap perubahan skema signature provider.
- Referensi dokumentasi resmi yang wajib dicek ulang saat implementasi provider: dokumentasi Tripay, Midtrans HTTP Notification dan Access Keys, Xendit Handling Webhooks, Duitku API Reference. Jika dokumentasi resmi berubah dari tabel di atas, tabel ini diperbarui lebih dulu, baru kode.
- Fallback chain hanya untuk pembuatan transaksi baru. Webhook selalu diproses oleh provider yang namanya ada di route, tidak pernah fallback.

### 12.3 Algoritma periode, `paid_until`, dan garansi (normatif)

Definisi:

- `period_start` dan `period_end` inklusif. Paket 1 bulan yang mulai 22 Desember 2026 berakhir 21 Januari 2027.
- Fungsi `addPeriodInclusive(start, months)` = tambah bulan dengan clamp tanggal ke akhir bulan tujuan, lalu kurangi 1 hari. Contoh: mulai 31 Januari 2027, 1 bulan, hasil `period_end` 27 Februari 2027. Periode berikutnya mulai 28 Februari 2027.
- `billing_anchor_day` adalah hari `period_start` pertama pelanggan. Anchor hanya berubah pada rebase bayar telat lewat tenggang.
- Invoice berikutnya dibuat cron `invoices` 7 hari sebelum `paid_until` berakhir, atau manual oleh admin, dengan `period_start = paid_until + 1 hari`. Jika pelanggan belum pernah bayar, `period_start = today`.
- `due_date` invoice = `period_start`. Tenggang isolir dihitung dari `paid_until`, bukan dari `due_date`.

`markPaid(invoice, paidAt, amount, method, ref)` dalam 1 transaksi:

1. Jika invoice sudah `paid`, berhenti, tidak ada efek kedua. Ini idempotency tingkat invoice.
2. Tentukan rebase: jika `customer.paid_until` tidak kosong, `today > paid_until + CRON_GRACE_ISOLIR_DAYS`, dan invoice ini adalah invoice unpaid tertua, maka invoice di-rebase: `period_start = today`, `period_end = addPeriodInclusive(today, months)`, `due_date = today`, `billing_anchor_day = day(today)`. Audit `invoice.rebased`.
3. Invoice menjadi `paid`, `paid_at`, `paid_amount`, `payment_method`, `payment_ref` diisi.
4. `paid_until` baru = maksimal `paid_until` lama dan `period_end` invoice.
5. `service_guaranteed_until` baru = maksimal nilai lama dan `paid_until` baru + `PPPOE_SERVICE_GUARANTEE_DAYS` hari.
6. Jika pelanggan `isolated`, status menjadi `active`, enqueue `pppoe_enable` dan `pppoe_kick` supaya sesi lama putus dan login ulang dengan profil aktif.
7. Audit `invoice.paid` dan, jika garansi naik, `customer.guarantee_extended`.

Contoh yang wajib jadi test:

| Kasus | `paid_until` lama | Invoice periode | Bayar tanggal | Hasil `paid_until` |
|---|---|---|---|---|
| Bayar awal | 21 Jan 2027 | 22 Jan - 21 Feb 2027 | 15 Jan 2027 | 21 Feb 2027, anchor tetap |
| Bayar tepat waktu | 21 Jan 2027 | 22 Jan - 21 Feb 2027 | 22 Jan 2027 | 21 Feb 2027 |
| Telat dalam tenggang 3 hari | 21 Jan 2027 | 22 Jan - 21 Feb 2027 | 24 Jan 2027 | 21 Feb 2027, anchor tetap |
| Telat lewat tenggang | 21 Jan 2027 | 22 Jan - 21 Feb 2027 | 10 Feb 2027 | Rebase, periode 10 Feb - 9 Mar 2027, `paid_until` 9 Mar 2027 |
| Double-pay prepaid | 21 Feb 2027 | Invoice baru 22 Feb - 21 Mar 2027 | 1 Feb 2027 | 21 Mar 2027 |
| Akhir bulan | 27 Feb 2027 | 28 Feb - 30 Mar 2027 | 28 Feb 2027 | 30 Mar 2027 |

Cron `isolir`:

1. Ambil pelanggan `active` dengan `paid_until` tidak kosong dan `today > paid_until + CRON_GRACE_ISOLIR_DAYS`.
2. Skip jika `service_guaranteed_until >= today`.
3. Skip jika ada invoice `paid` dengan `period_end > paid_until`, karena itu berarti data tidak konsisten dan harus terlihat di log, bukan pelanggan yang dihukum.
4. Pelanggan dengan `paid_until` kosong dan status `active` lebih dari tenggang sejak `created_at` masuk daftar peringatan dashboard, tidak auto-isolir di v1.0.
5. Isolir berarti status `isolated`, enqueue `pppoe_disable` dan `pppoe_kick`, audit `customer.isolated`.

### 12.4 Algoritma alokasi akun persisten dan saldo (normatif)

Pembayaran persisten atau QRIS unik sebesar `amount` untuk pelanggan, dalam 1 transaksi:

1. `balance_idr += amount`. Audit `customer.balance_credited` dengan amount dan referensi.
2. Selama ada invoice `unpaid` tertua berdasarkan `due_date` lalu `id`, dan `balance_idr >= invoice.base_amount`: `balance_idr -= invoice.base_amount`, panggil `markPaid` invoice itu dengan `paid_amount = base_amount`. Perhatikan: ambang alokasi adalah `base_amount`, bukan `payable_amount`, karena kode unik hanya alat identifikasi QRIS statis, bukan harga.
3. Jika tidak ada invoice unpaid dan `balance_idr >= harga paket pelanggan`, buat invoice prepaid periode berikutnya, lalu ulangi langkah 2. Maksimal 12 periode prepaid dibuat dalam 1 pembayaran, sisa tetap saldo.
4. Sisa saldo yang kurang dari invoice tertua tetap menjadi `balance_idr` dan tampil di portal. Invoice tidak lunas sebagian.
5. Setiap perubahan saldo dicatat audit. Saldo tidak pernah negatif, dijaga CHECK database dan transaksi.

Pengecualian QRIS unik provider: jika transaksi QRIS unik dibuat untuk invoice tertentu dengan nominal yang diharapkan, webhook nominal tidak sama masuk mismatch dan tidak masuk alokasi saldo. Alokasi saldo hanya untuk pembayaran persisten tanpa invoice target dan pembayaran yang nominalnya memang bebas.

### 12.5 Kontrak domain yang tidak boleh bergeser

1. **`markPaid` monoton.** `paid_until` dan `service_guaranteed_until` tidak pernah mundur.
2. **`isolirDue` menghormati garansi.** Garansi aktif berarti skip.
3. **`getOrCreate` akun persisten dan QRIS unik idempotent.** 2 panggilan, 1 baris.
4. **Voucher captive idempotent per order.** Webhook dobel menghasilkan 1 voucher, password sama.
5. **Webhook idempotency.** Event sama 2 kali, efek bisnis 1 kali. Kunci di `webhook_events(provider, event_key)`.
6. **Amount mismatch tidak auto-lunas.** Masuk mismatch atau unmatched, audit tercatat.
7. **Claim QRIS tidak mengubah tempo.** Hanya konfirmasi admin yang melunasi, 1 kali.
8. **Assign kode tetap anti-tabrakan.** Payable tabrakan lintas base ditolak, karantina 90 hari dihormati.
9. **Password voucher tidak masuk log.** Redaksi di titik log, ditest dengan grep log hasil integration test.
10. **Saldo tidak negatif dan tidak hilang.** Setiap kredit dan debit saldo punya audit.
11. **Polling gagal tidak mengubah status.** Timeout, JSON rusak, dan respons kosong tidak membuat pelanggan offline dan tidak membuat ODP merah.
12. **Denominator jujur.** Isolir, berhenti, secret disable, secret hilang, dan `ikut_hitung=0` keluar denominator. Garansi aktif tetap eligible.
13. **Monitoring tidak membuat customer dan tidak menulis uang.** Secret baru masuk belum terpetakan, kolektor hanya membaca. Tulisan perangkat hanya reboot ONU dan backup RouterOS berflag OFF berkredensial terpisah.
14. **Viewer read-only dan operator terbatas ditegakkan server.** Route tulis admin Modul 11 dan semua route billing menolak role viewer dan operator dengan 403, operator hanya menulis ping, link ONU, dan reboot ONU berflag.

### 12.6 `qris.WithAmount` dan kode tetap (normatif)

```go
// WithAmount mengembalikan payload QRIS nominal terkunci.
// Aturan: parse TLV, hapus tag 63, 55, 56, 57, set 01="12",
// set 54=amount, urut tag numerik, build, tambah "6304"+CRC16(body+"6304").
// Error jika amount <= 0, CRC payload asal rusak, tag 53 bukan "360",
// atau NMID tag 51 sub 02 kosong.
func WithAmount(payload string, amount int64) (string, error)
```

Test wajib: payload contoh merchant dengan amount 150015 menghasilkan Tag 01 `12`, Tag 54 `5406150015`, Tag 54 di antara Tag 53 dan 58, CRC valid. Test regresi: CRC yang dihitung tanpa `6304` wajib invalid, payload bertip Tag 55, 56, 57 hasil akhirnya tidak punya tag itu. Tabel uji lengkap Lampiran B.

Assign kode tetap:

1. Kandidat kode dari `QRIS_FIXED_CODE_MIN` sampai `QRIS_FIXED_CODE_MAX`, default 1-999.
2. Kode dipilih terkecil yang payable-nya, yaitu base paket pelanggan + kode, tidak sama dengan payable aktif pelanggan lain, tidak sama dengan payable karantina yang belum lewat, dan tidak sama dengan payable order pending aktif.
3. Admin boleh meminta kode tertentu. Permintaan yang tabrakan ditolak dengan pesan menyebut payable yang tabrakan, bukan digeser diam-diam.
4. Regenerate kode: baris lama masuk karantina, baris baru aktif, dalam 1 transaksi. Invoice unpaid yang sudah terbit mempertahankan payable dan `qr_string` lamanya sampai invoice itu lunas, expire, atau dibatalkan admin.
5. `billas qris-assign-fixed-codes --dry-run` menampilkan rencana, kode, base, payable, dan tabrakan tanpa menulis database. Tanpa `--dry-run` menulis dalam 1 transaksi per pelanggan dan melaporkan yang gagal.

Order sekali kode acak: kode 101-999 dari `crypto/rand`, payable hasil tidak boleh tabrakan dengan payable aktif kode tetap dan order pending lain. Maksimal 20 percobaan, jika gagal order ditolak dengan pesan coba lagi. Order expire 15 menit untuk QRIS statis.

### 12.7 Poster QRIS

`qris.PosterData` hanya menyiapkan data tampil: brand, logo, merchant, NMID ter-mask sesuai flag, base, kode unik, payable, `qr_data_uri`. Poster tidak mengubah QR, tidak membaca payload penuh ke template, tidak hardcode NMID atau merchant. Template poster 1 partial dipakai invoice PPPoE, QR tetap pelanggan, order hotspot, dan captive. Layout poster dikunci di §15.3.

### 12.8 Analytics dan CSV

Dashboard admin menampilkan: pendapatan hari ini, 7 hari, 30 hari dari invoice paid dan order paid; jumlah pelanggan aktif, isolir, berhenti; invoice unpaid dan lewat tempo; voucher aktif; order captive hari ini; antrean claim pending; retry queue gagal. Semua angka dari query agregasi, bukan hitung di template.

Export CSV `GET /admin/analytics/export.csv` dengan parameter `from` dan `to` tanggal. Kolom persis, urutan persis:

```text
tanggal,jenis,referensi,pelanggan,paket,base_amount,unique_code,payable_amount,paid_amount,metode,provider,status
```

`jenis` hanya `invoice` atau `order`. File diawali BOM UTF-8 supaya Excel membaca benar. Nilai yang diawali `=`, `+`, `-`, `@` di-prefix apostrof untuk mencegah formula injection.


### 12.9 BurstCalc: Kontrak Hitung, Kanonik, Snippet, dan Apply

Tipe normatif di `internal/burst`:

```go
type DirectionInput struct {
    MaxKbps       int `json:"max_kbps"`
    BurstRatioPct int `json:"burst_ratio_pct"`
}

type CalcInput struct {
    SnippetName string         `json:"snippet_name"`
    ServiceType string         `json:"service_type"` // pppoe, hotspot, queue, any
    Upload      DirectionInput `json:"upload"`
    Download    DirectionInput `json:"download"`
    ThresholdPct int           `json:"threshold_pct"`
    LimitAtPct   int           `json:"limit_at_pct"`
    BurstTimeSec int           `json:"burst_time_sec"`
    Priority     int           `json:"priority"`
    Username     string        `json:"username"`      // opsional, snippet IP statis PPP
    TargetIPv4   string        `json:"target_ipv4"`   // opsional, IP statis dan queue
    QueueTarget  string        `json:"queue_target"`  // opsional, IP atau CIDR
    MACAddress   string        `json:"mac_address"`   // opsional, DHCP lease statis
    DHCPServer   string        `json:"dhcp_server"`   // opsional, default all
}

type DirectionResult struct {
    MaxKbps       int `json:"max_kbps"`
    BurstKbps     int `json:"burst_kbps"`
    ThresholdKbps int `json:"threshold_kbps"`
    LimitAtKbps   int `json:"limit_at_kbps"`
}

type SnippetSet struct {
    RateLimit        string   `json:"rate_limit"`
    PPPProfile       string   `json:"ppp_profile"`
    HotspotProfile   string   `json:"hotspot_profile"`
    SimpleQueue      string   `json:"simple_queue"`
    Radius           string   `json:"radius"`
    PPPStaticIP      string   `json:"ppp_static_ip"`
    DHCPStaticLease  string   `json:"dhcp_static_lease"`
    MissingFields    []string `json:"missing_fields"`
}

type CalcResult struct {
    Input     CalcInput       `json:"input"`
    Upload    DirectionResult `json:"upload"`
    Download  DirectionResult `json:"download"`
    RateLimit string          `json:"rate_limit"`
    Snippets  SnippetSet      `json:"snippets"`
    Warnings  []Warning       `json:"warnings"`
    ResultID  string          `json:"result_id"`
}
```

Rumus per arah, integer, pembulatan setengah ke atas:

```text
burst_kbps     = (max_kbps * burst_ratio_pct + 50) / 100
threshold_kbps = (max_kbps * threshold_pct + 50) / 100
limit_at_kbps  = (max_kbps * limit_at_pct + 50) / 100
```

Format rate kanonik: 0 menjadi `0`, kelipatan 1000000 kbps menjadi `xG`, kelipatan 1000 menjadi `xM`, selain itu `xk`. Contoh 3750 menjadi `3750k`, 5000 menjadi `5M`, 512 menjadi `512k`. String `rate_limit` selalu 6 bagian: `rx-rate/tx-rate rx-burst/tx-burst rx-threshold/tx-threshold burst-time/burst-time priority rx-limit-at/tx-limit-at`.

`ResultID` adalah SHA-256 hex dari JSON kanonik `CalcInput` dengan key terurut dan tanpa field opsional kosong. Snippet, simpan paket, dan apply yang membawa `ResultID` berbeda dari hitung ulang server ditolak.

Peringatan terstruktur, kode tertutup: `burst_not_effective` jika rasio 100 persen, `threshold_close_to_burst` jika threshold minimal 90 persen dari burst, `limit_at_above_threshold` jika limit-at di atas threshold, `limit_at_full` jika limit-at 100 persen, `burst_time_long` jika di atas 30 detik, `priority_high` jika priority 1 atau 2, `snippet_incomplete` jika snippet terpilih kekurangan field. Peringatan tidak memblokir hitung. Validasi range memblokir dengan 422 dan nama field.

**Parser dan bentuk kanonik RouterOS.** Ini bagian yang membuat apply tidak gagal palsu:

- Token rate menerima `512k`, `5M`, `1G`, `5000k`, `0`, dan desimal seperti `1.5M` dari konfigurasi manual. Hasil parse adalah kbps integer jika persis. Jika tidak persis ke kbps, nilai mentah dipertahankan dan perbandingan memakai normalisasi spasi dan huruf satuan, dicatat sebagai `non_canonical` di journal.
- `rate-limit` profil diparse menjadi objek 11 nilai: rx dan tx untuk rate, burst, threshold, limit-at, burst-time rx dan tx dalam detik, dan priority. String kosong berarti semua kosong. Token yang hilang di ekor berarti kosong, bukan error.
- Burst-time menerima `8`, `8s`, `1m`, dan pasangan `8s/8s`. Bentuk kanoniknya detik integer per arah.
- Simple Queue diparse menjadi objek 6 field. `max-limit`, `burst-limit`, `burst-threshold`, dan `limit-at` masing-masing pasangan rx/tx kbps. `burst-time` pasangan detik. `priority` integer.
- Diff adalah daftar `{field, before, after}` dari objek kanonik yang diformat untuk manusia. Field yang sama kanonik tidak masuk diff walaupun string mentahnya beda.
- Nilai yang dikirim ke RouterOS selalu hasil format kanonik dari `CalcResult`. App tidak meneruskan string mentah dari browser dan tidak meneruskan nilai lama mentah saat restore, restore mengirim format kanonik nilai lama.

Snippet normatif, contoh hasil emas dan `snippet_name=paket-5m-10m`:

```routeros
# rate-limit
5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k

# PPP profile
/ppp/profile/add name="paket-5m-10m" rate-limit="5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"

# Hotspot profile
/ip/hotspot/user/profile/add name="paket-5m-10m" rate-limit="5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"

# Simple Queue, hanya jika queue_target valid
/queue/simple/add name="paket-5m-10m" target=192.168.88.50/32 max-limit=5M/10M burst-limit=10M/20M burst-threshold=3750k/7500k burst-time=8s/8s limit-at=2500k/5000k priority=8

# RADIUS reply item
Mikrotik-Rate-Limit := "5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"

# PPP secret IP statis, hanya jika username dan target_ipv4 valid
/ppp/secret/set [find name="budi"] remote-address=192.168.88.50

# DHCP lease statis, hanya jika mac_address dan target_ipv4 valid
/ip/dhcp-server/lease/add mac-address=AA:BB:CC:DD:EE:FF address=192.168.88.50 server=all comment="paket-5m-10m"
```

Snippet adalah teks untuk ditinjau manusia. Menempel snippet `add` yang namanya sudah ada akan error di RouterOS dan itu perilaku yang benar, app tidak mengubah snippet menjadi upsert diam-diam.

**Kontrak apply di `domain/burst.go`:**

1. Periksa flag kalkulator dan flag apply, session admin, CSRF, rate limit, password ulang, dan ketikan nama target.
2. Hitung ulang `CalcInput`, cocokkan `ResultID`.
3. Ambil mutex per `router_id`. Apply kedua ke router yang sama menunggu atau ditolak 409 jika lebih dari 5 detik, tidak jalan paralel.
4. Cek `client_request_id` di `burst_journal`. Payload hash sama berarti kembalikan hasil lama. Payload beda berarti 409.
5. Baca target segar dari RouterOS, cocokkan `.id`, nama, jenis, dan tolak queue dinamis. Parse nilai saat ini ke kanonik, cocokkan dengan `expected_previous_fields` dari modal. Beda berarti 409 konflik dan diff terbaru dikembalikan.
6. Buat journal `running`, set field yang diizinkan, read-back, parse kanonik, bandingkan dengan field tujuan.
7. Sukses berarti journal `succeeded`, audit `burst.apply_succeeded`, dan metadata paket diperbarui jika terikat paket. Read-back beda berarti journal `unverified`, audit `burst.apply_failed`, dan UI menampilkan nilai mentah read-back. Timeout sesudah set tidak di-retry, statusnya `unverified` dan admin memeriksa target dari UI.
8. Restore membaca journal asal, memastikan nilai router saat ini sama kanonik dengan `applied_fields_json`, lalu set `previous_fields_json` dengan pagar yang sama.

TLS router untuk apply: jika `use_tls=1` dan `tls_cert_fingerprint_sha256` terisi, app memverifikasi fingerprint SHA-256 sertifikat DER dan masa berlaku sertifikat. Jika fingerprint kosong dan `tls_insecure=0`, verifikasi CA normal. Jika fingerprint kosong dan `tls_insecure=1`, apply dan restore ditolak, daftar target boleh dibaca dengan peringatan. Plain API 8728 hanya boleh untuk router host gateway container atau LAN privat, UI menampilkan badge `API plain`, dan user RouterOS wajib dibatasi `address=` ke IP container.

### 12.10 Remote ZeroTier: Kontrak Klasifikasi Ingress

Setiap request diklasifikasi sebelum session dibaca:

| Ingress | Bukti klasifikasi | Route yang boleh | Cookie |
|---|---|---|---|
| `public` | Datang dari container cloudflared atau host tunnel publik yang dipercaya | Portal, pembayaran, webhook, portal pelanggan, admin | `billas_session`, Secure |
| `lan` | Source subnet admin lokal yang dikonfigurasi, host IP container atau LAN | Admin dan health, portal lokal jika memang dibuka | `billas_session`, Secure hanya jika skema HTTPS |
| `zerotier` | Source dalam `ZEROTIER_REMOTE_ALLOWED_SOURCES` dan host tujuan sama dengan `ZEROTIER_REMOTE_HOST:ZEROTIER_REMOTE_PORT` sesudah DNAT, atau source dalam allowlist dan header host IP ZeroTier | `/health`, `/admin/login`, `/admin/*`, static admin | `billas_session_zt`, tanpa Secure, maksimum 8 jam |
| `tailscale` | Datang dari container atau host Tailscale testing §17.7 | Sama seperti publik di lingkungan staging | `billas_session`, Secure |
| `internal` | Source gateway container atau localhost, route cron dan health | `/internal/cron/run`, `/health`, `/ready` | Tidak ada |

Aturan yang tidak boleh dilanggar:

- Klasifikasi tidak percaya `X-Forwarded-For` atau `CF-Connecting-IP` dari source yang tidak dipercaya. Di jalur ZeroTier tidak ada proxy, source IP TCP adalah IP HP dan itulah yang dicatat.
- Jika flag ZeroTier OFF dan request terklasifikasi `zerotier`, jawab 403 dan catat log tanpa membuat session.
- Jika flag ON tetapi source di luar allowlist, jawab 403. DNAT yang salah konfigurasi tidak boleh membuka login ke seluruh network ZeroTier.
- Route di luar daftar admin pada ingress `zerotier` menjawab 403, termasuk webhook dan cron. Ini pagar kedua sesudah firewall RouterOS.
- Redirect sesudah login, logout, dan aksi admin memakai path relatif. Template admin dilarang memakai `APP_URL` untuk tautan internal.
- HSTS hanya dikirim pada ingress publik dan Tailscale HTTPS. Response HTTP ZeroTier tidak mengirim HSTS.
- Audit login dan aksi admin mencatat `ingress`. Dashboard menampilkan peringatan test saat flag ZeroTier ON.
- `/ready` melaporkan `burstcalc`, `burstcalc_apply`, dan `zerotier_remote` sebagai status konfigurasi, bukan bukti `zt1` hidup. Nilai ZeroTier hanya `off` atau `test_unverified` di v1.0 sampai spike lulus dan dokumen diperbarui.

---


### 12.11 Monitoring Terpadu Nodara-NMS: Kontrak Presence, Telemetri, SNMP, Statis, Backup Router, dan Lisensi

**Klien REST read-only**

```go
type ActiveSession struct {
    Name     string // username PPPoE
    Service  string
    Address  string
    CallerID string
    Uptime   string // format RouterOS, diparse ke detik
}
type PPPSecret struct {
    Name          string
    Service       string
    Profile       string
    Disabled      bool   // RouterOS mengirim "true"/"false" sebagai string
    Comment       string
    LastLoggedOut string // format RouterOS, boleh kosong, diparse ke customers.last_logged_out_at
}
type RouterREST interface {
    ListActiveSessions(ctx context.Context, router Router) ([]ActiveSession, error)
    ListSecrets(ctx context.Context, router Router) ([]PPPSecret, error)
}
```

- Request hanya `GET` ke `/rest/ppp/active` dan `/rest/ppp/secret` dengan `.proplist` persis §4.11, basic auth `NODARA_REST_USER` dan `NODARA_REST_PASS`, timeout `NODARA_REST_TIMEOUT_SEC` default 6 detik, batas respons 8 MiB, redirect tidak diikuti.
- Host REST adalah host router yang sama dari baris `routers`, scheme dan port dari env Modul 11. Kredensial REST tidak disimpan di database dan tidak pernah tampil di UI, log, export, atau `/ready`.
- Semua field RouterOS datang sebagai string, termasuk boolean dan uptime. Parser wajib menerima `disabled` bernilai `true`, `false`, `yes`, dan `no`, dan uptime format RouterOS seperti `1w2d3h4m5s`. Nilai yang tidak bisa diparse membuat baris itu dilewati dan dicatat, bukan membuat seluruh polling gagal, kecuali username kosong.
- Respons bukan 200, JSON rusak, respons melebihi batas, dan daftar sesi kosong saat siklus sebelumnya berisi sesi adalah **polling gagal**. Daftar kosong yang konsisten 2 siklus berturut-turut dengan secret yang juga terbaca adalah keadaan sah semua offline, misalnya sesudah router reboot dan belum ada yang dial lagi.
- `comment` secret tidak pernah ditampilkan ke operator dan viewer dan tidak masuk event, karena operator sering menulis data pelanggan di comment RouterOS.
- `last-logged-out` yang tidak bisa diparse diabaikan untuk baris itu, tidak menggagalkan sinkron secret. Nilai yang terparse hanya memperbarui `customers.last_logged_out_at` jika berubah, dan tidak pernah menimpa `pppoe_presence.last_offline_at` hasil diff.

**Poller adaptif dan diff**

- Interval dasar `NODARA_POLL_ACTIVE_SEC` default 10 detik. Polling gagal menaikkan interval berurutan 10, 15, 20, lalu maksimum `NODARA_POLL_ACTIVE_MAX_SEC` default 30 detik. Sukses mengembalikan ke dasar. Tiap router punya jadwal dan state sendiri, 1 router mati tidak menunda router lain.
- State memori per router dibatasi: username sesi, IP, caller-id, dan waktu offline terakhir untuk jendela burst. Tidak ada riwayat sesi mentah yang disimpan.
- Diff menghasilkan online baru, offline baru, perubahan IP atau caller-id, dan sesi ganda. Hanya diff yang ditulis dalam 1 transaksi. Siklus tanpa perubahan tidak menulis database, termasuk tidak memperbarui `nodara_last_success_at` tiap siklus: kolom itu diperbarui maksimal 1 kali per menit per router.
- Username online yang cocok `customers.pppoe_username` pada router yang sama memperbarui `pppoe_presence`. Username yang tidak cocok memperbarui `unmapped_secrets`. Username yang cocok customer tetapi router-nya beda tidak digabung diam-diam: ia masuk belum terpetakan router itu dan dashboard memberi peringatan customer terdaftar di router lain.
- Sinkron secret tiap `NODARA_POLL_SECRET_SEC` default 600 detik memperbarui `secret_enabled`, `secret_seen_at`, dan `secret_missed_syncs`. Secret tidak terlihat menaikkan hitungan hilang, terlihat lagi mengembalikannya ke 0 dan membuat event `secret_kembali` jika sebelumnya sudah keluar denominator.
- Data basi: umur data melebihi `NODARA_STATUS_STALE_AFTER_POLLS` default 3 kali interval efektif membuat node router itu `abu` dan banner tampil. Status pelanggan terakhir tetap ditampilkan dengan label basi, bukan dihapus.

**Mesin status**

Fungsi status adalah fungsi murni yang ditest tabel kasus:

```go
type NodeInput struct {
    Eligible, Online, Offline int
    OfflineDalamBurst         int  // berubah offline dalam jendela burst
    DataBasi                  bool
    KandidatSejak             *time.Time
    Sekarang                  time.Time
}
type NodeStatus struct {
    Status        string // hijau, kuning, kuning_tua, merah, abu
    PersenOffline int
    Burst         bool
    Kandidat      bool   // memenuhi merah, menunggu hold
}
func HitungStatus(in NodeInput, cfg StatusConfig) NodeStatus
```

- Eligible dihitung §4.11. Persen offline adalah `offline * 100 / eligible` integer, eligible 0 berarti persen 0 dan status `abu`.
- `merah` hanya jika eligible minimal `NODARA_STATUS_DOWN_MIN_CUSTOMERS` default 3, persen minimal `NODARA_STATUS_DOWN_PERCENT` default 75, dan kandidat bertahan `NODARA_STATUS_HOLD_SEC` default 20 detik. Sebelum hold selesai status tampil `kuning_tua` dengan tanda kandidat.
- `kuning_tua` jika persen minimal `NODARA_STATUS_WARN_PERCENT` default 50 tetapi belum merah, termasuk eligible di bawah minimum. `kuning` jika offline minimal 1 tetapi persen di bawah 50. `hijau` jika eligible minimal 1 dan offline 0.
- Burst jika minimal 50 persen eligible berubah offline dalam `NODARA_STATUS_BURST_WINDOW_SEC` default 120 detik. Burst mengubah label dugaan menjadi serentak atau bertahap, tidak mengubah ambang warna.
- Agregasi ODC, PON, dan OLT menjumlah eligible, online, dan offline semua ODP di bawahnya lalu memakai fungsi yang sama. Node gangguan tertinggi adalah node merah yang induknya tidak merah.
- Episode down dimulai saat merah terkunci dan `episode_key` dibentuk dari node dan waktu kandidat, contoh `node-down:4:1766000000`. Pulih adalah status turun dari merah. Flap yang pulih sebelum hold selesai tidak membuat episode dan tidak mengirim notifikasi.
- Mode perawatan aktif menahan notifikasi node itu dan turunannya. Warna, event, dan dashboard tidak berubah, badge perawatan tampil.

**Mentitik, wilayah, suffix, kode tampil**

- Koordinat divalidasi latitude -90 sampai 90 dan longitude -180 sampai 180. Paste menerima `lat,lng`, `lat lng`, dan URL peta yang memuat koordinat. Akurasi GPS di atas 50 meter butuh konfirmasi eksplisit.
- Waris wilayah: titik node dan pelanggan berwilayah dalam radius `NODARA_WILAYAH_INHERIT_RADIUS_M` default 300 meter dicari haversine dari cache memori, yang terdekat menang. Tidak ketemu dan geocode aktif: cache `geocode_cache` dicek, lalu Nominatim dipanggil maksimal 1 kali untuk mentitik itu dan maksimal 1 per detik global dengan `NODARA_GEOCODE_USER_AGENT` yang jujur. Hasil geocode adalah saran, admin bisa mengoreksi, koreksi menyalakan `wilayah_manual=1`.
- Suffix: titik sejenis dan wilayah sama dalam `NODARA_SUFFIX_RADIUS_M` default 30 meter. Urutan kosong, A sampai Z, lalu AA. Dihitung dalam transaksi yang sama dengan penyimpanan titik. Suffix lama tidak bergeser.
- Kode tampil ODP: `ODP-<slug-wilayah>-<urut_wilayah 2 digit><suffix>`. Slug huruf besar, spasi menjadi tanda hubung, karakter selain huruf angka dan tanda hubung dibuang. `urut_wilayah` adalah nomor berikutnya yang belum pernah dipakai untuk wilayah itu pada router itu, disimpan di baris dan tidak dihitung ulang dari jumlah baris.
- Assign massal banyak pelanggan ke 1 ODP adalah 1 transaksi. Pelanggan beda router dalam daftar yang sama menolak seluruh assign dengan daftar yang bermasalah, bukan assign sebagian diam-diam.

**Notifikasi outbox**

- Kanal v1.0 hanya Telegram dan webhook generik. Kanal dibuat dari env saat boot jika secret-nya terisi: Telegram dari `TELEGRAM_BOT_TOKEN` dan `TELEGRAM_CHAT_ID`, webhook dari `NODARA_WEBHOOK_URL` dan `NODARA_WEBHOOK_SECRET`. Database menyimpan baris kanal dengan `secret_ref`, bukan secret-nya.
- Pesan kanonik memuat jenis event, nama node dan kode tampil, wilayah, terdampak dari total, persen, label dugaan serentak atau bertahap, dan waktu Asia/Jakarta. Tidak memuat password, comment secret, nomor HP, atau alamat rumah pelanggan.
- `dedup_key` memakai `episode_key` dan jenis, contoh `node-down:4:1766000000:down`. Constraint unik per kanal mencegah kirim ganda.
- Cooldown `NODARA_NOTIFY_COOLDOWN_SEC` default 900 detik per kanal dan node untuk event down berikutnya. Event pulih episode yang sama tetap dikirim jika down-nya pernah terkirim.
- Dispatcher mengirim dari outbox dengan retry 30, 120, 600, 1800, 3600 detik, maksimal `NODARA_NOTIFY_RETRY_MAX` default 5 percobaan, lalu status `gagal` terlihat admin. Webhook ditandatangani HMAC-SHA256 header `X-Billas-Signature` jika secret terisi. Timeout kirim 10 detik, redirect tidak diikuti.
- Tombol uji notifikasi mengirim pesan uji 1 kanal dan mencatat audit. Uji yang gagal menampilkan error provider yang sudah di-mask, bukan token.

**Snapshot dan SSE**

- Snapshot berisi `generated_at`, `poll_interval_sec`, `data_age_sec`, `stale`, `demo`, node beserta kepastian ONU, pelanggan ringkas beserta rate dan sebab offline, ringkasan perangkat per router, ringkasan OLT dan ONU, dan endpoint statis ringkas. Kontrak key persisnya Lampiran A. Field uang selain label isolir atau garansi tidak ikut snapshot, nomor HP tidak ikut snapshot untuk role apa pun.
- Delta SSE berisi `type`, `at`, dan perubahan per entitas. Jenis delta tertutup: `presence`, `node_status`, `event`, `telemetry`, `olt`, `onu`, `endpoint`. Delta backup router dan lisensi tidak dikirim lewat SSE, halaman adminnya refresh manual. Klien yang tertinggal atau antrean delta penuh menerima event `resync` lalu mengambil snapshot lagi. Heartbeat 25 detik. Maksimal `NODARA_SSE_MAX_CLIENTS` default 20 koneksi total dan 5 per session. Klien lambat dibuang, kolektor tidak pernah menunggu browser. Delta `telemetry` digabung maksimal 1 kali per siklus telemetri per router, bukan 1 delta per pelanggan.
- Snapshot dan SSE hanya untuk admin, operator, dan viewer yang login, dengan field yang sama untuk ketiganya kecuali yang dinyatakan admin-only di Lampiran A. Tidak ada endpoint monitoring publik dan tidak ada token monitoring terpisah.

**Telemetri MikroTik: koneksi, counter, rate**

```go
type TelemetryClient interface {
    // 1 koneksi API binary persisten per router sebagai nodara-read.
    // Hanya perintah baca: /interface/print, /queue/simple/print,
    // /system/resource/print, /ping. Tidak ada perintah set, add, remove.
    Snapshot(ctx context.Context, router Router) (TelemetrySnapshot, error)
    Ping(ctx context.Context, router Router, target string, count int) (PingResult, error)
}
type TelemetrySnapshot struct {
    Interfaces []InterfaceCounter // nama, rx-byte, tx-byte, running, disabled
    Queues     []QueueCounter     // nama, target, bytes, dynamic
    Resource   RouterResource     // cpu-load, free-memory, total-memory, uptime, version, board-name
}
```

- Kolektor telemetri login API binary sebagai `nodara-read` ke host dan port baris `routers`, memakai password yang sama dengan REST dari env `NODARA_REST_PASS`. Tidak ada kredensial telemetri kedua. Koneksi persisten per router dengan reconnect backoff 5, 15, 30, lalu 60 detik. Timeout operasi `TELEMETRY_TIMEOUT_SEC` default 6 detik.
- Yang dibaca tiap `TELEMETRY_POLL_SEC` default 10 detik hanya counter interface yang namanya diawali `pppoe-` atau sama dengan `routers.wan_interface`, counter Simple Queue non-dinamis, dan resource. Kolektor tidak membaca `ppp/active`, tidak membaca secret, dan tidak menentukan online PPPoE. Jika jumlah interface PPPoE sangat besar, pembacaan tetap 1 perintah print dengan `.proplist` terbatas, bukan 1 perintah per pelanggan.
- Rate adalah selisih counter dibagi selang detik nyata antar siklus, integer bps. Counter mundur, interface hilang lalu muncul lagi, atau selang tidak wajar menghasilkan rate 0 siklus itu dan counter baru menjadi baseline. Rate pelanggan dicocokkan dari nama interface `pppoe-<username>` yang persis sama dengan `pppoe_username`. Interface yang tidak cocok customer mana pun diabaikan, bukan dibuatkan pelanggan.
- Rate endpoint statis dari queue yang namanya persis `monitored_endpoints.queue_name` dan tidak dinamis. Queue dinamis PPPoE tidak pernah dicocokkan ke endpoint. Queue tidak ketemu berarti rate kosong berlabel `queue tidak ditemukan`, bukan error kolektor.
- Trafik WAN dari interface `routers.wan_interface`. Kosong berarti kartu WAN berlabel belum dipilih dan tidak ada baris `bw_daily` baru. Delta byte WAN diakumulasi di memori dan di-flush ke `bw_daily` maksimal 1 kali per 60 detik per router, saat tanggal Asia/Jakarta berganti, dan saat shutdown bersih. Crash kehilangan akumulasi maksimal 60 detik dan itu diterima, karena `bw_daily` adalah grafik, bukan uang. Counter WAN mundur adalah reset: delta siklus itu 0, baseline diganti, akumulasi hari itu tidak dikurangi.
- Resource CPU dan RAM hanya tampilan berwarna. Tidak ada event, tidak ada notifikasi, dan tidak ada ambang yang mengubah status node di v1.0.
- Kegagalan telemetri 1 siklus menandai rate dan resource router itu basi sesudah `TELEMETRY_STALE_AFTER_POLLS` default 3 siklus, membuat event `telemetry_putus` 1 kali per episode dan `telemetry_pulih` 1 kali saat pulih. Presence, denominator, dan warna node tidak berubah. `routers.telemetry_last_success_at` diperbarui maksimal 1 kali per menit, pola sama dengan presence.
- Ping situs: maksimal 8 target settings `monitoring.ping_sites`, diping bergiliran 1 target per siklus telemetri per router, `count=2`. Hasil latensi dan status hanya di memori dan kartu perangkat. Ping manual admin atau operator: target IP atau hostname yang divalidasi, `count` 1 sampai 5, dijalankan dari router terpilih lewat koneksi telemetri, teraudit, rate limit Bab 16. Ping tidak pernah dijalankan lewat shell, target tidak pernah menjadi argumen perintah sistem operasi, dan hasil ping tidak mengubah presence siapa pun.
- `FEATURE_MONITORING_PING=false` atau policy `test` tidak terbukti di spike: ping situs dan ping manual 403, endpoint statis dinilai dari queue saja berlabel tanpa ping. Presence dan telemetri counter tetap jalan.

**SNMP OLT dan ONU: profil, walk, Rx, korelasi**

```go
type OLTClient interface {
    Test(ctx context.Context, olt OLT) (SysInfo, error)        // GET sysDescr, sysName, sysUpTime
    WalkONU(ctx context.Context, olt OLT) ([]ONUReading, error) // walk tabel profil, terbatas
    Scan(ctx context.Context, olt OLT) ([]ProfileProbe, error)  // coba profil bawaan
    DeepScan(ctx context.Context, olt OLT) ([]OIDSubtree, error)
    Diag(ctx context.Context, olt OLT) (OLTDiag, error)
    RebootONU(ctx context.Context, olt OLT, onu ONU) error      // hanya jika flag ON
}
type ONUReading struct {
    Index string
    SN, MAC, Name, IP string
    Online bool
    RxDbmX10, TxDbmX10 *int
    DistanceM *int
}
```

- Hanya SNMP v1 dan v2c UDP. SNMPv3 tidak ada di v1.0 dan tidak diklaim. Community dibaca dari `olts` terenkripsi saat dipakai, tidak disimpan di memori lebih lama dari 1 operasi, dan tidak masuk log, event, snapshot, export, atau pesan error.
- Profil bawaan: `hsgq-epon`, `hioso-epon`, `bdcom`, `vsol`, `cdata`, `fiberhome`, dan `generic`. Profil adalah pemetaan nama field ke OID di kode `internal/monitoring/profiles.go`. Label `terverifikasi` hanya untuk profil yang punya fixture walk nyata di repo test. Profil lain dan semua `custom_oid_json` berlabel `belum terverifikasi` di UI sampai fixture-nya masuk repo lewat perubahan kode. Scan yang berhasil di perangkat pengguna tidak mengubah label itu sendiri.
- OLT GPON termasuk keluarga HSGQ G02 tidak diklaim didukung. Jalurnya: admin menjalankan scan, lalu deepscan, menyimpan pemetaan OID temuan sebagai `custom_oid_json` per OLT, lalu walk memakai pemetaan itu berlabel belum terverifikasi. Klaim dukungan baru sah sesudah fixture walk teranonimkan dari perangkat itu menjadi test.
- Walk dibatasi `OLT_WALK_MAX_OIDS` default 20000 OID dan timeout total per OLT. Walk yang melewati batas atau timeout adalah OLT sync gagal, bukan walk sebagian yang diterapkan. Hasil walk sebagian tidak pernah menulis `onu_devices`.
- Polling per OLT tiap `OLT_POLL_SEC` default 30 detik atau `olts.poll_interval_sec` jika terisi, dengan jitter acak sampai 5 detik antar OLT supaya tidak serentak. Walk yang masih jalan saat jadwal berikutnya tiba membuat jadwal itu dilewati, bukan ditumpuk.
- Diff walk menulis hanya perubahan: ONU baru, status berubah, Rx atau Tx berubah, nama, SN, MAC, IP, atau jarak berubah, dan `missing_polls` berubah. Siklus tanpa perubahan tidak menulis database. `olts.last_success_at` diperbarui maksimal 1 kali per menit per OLT.
- ONU hilang dari walk: `missing_polls` naik, status tetap seperti sebelumnya sampai mencapai `ONU_MISSING_POLLS_OFFLINE` default 2, lalu status `offline` dan event `onu_offline`. Muncul lagi: `missing_polls` kembali 0, status dari bacaan, event `onu_online` jika sebelumnya offline. Baris tidak pernah dihapus oleh kolektor.
- Walk gagal, timeout, atau community ditolak: status ONU tidak berubah, OLT berlabel basi, event `olt_sync_putus` 1 kali per episode dan `olt_sync_pulih` 1 kali saat pulih. Pola sama dengan polling REST gagal.
- Keadaan Rx per ONU adalah mesin kecil: `normal` jika Rx di atas ambang lemah, `weak` jika di bawah atau sama ambang lemah tetapi di atas ambang LOS, `los` jika di bawah atau sama ambang LOS atau ONU offline dengan Rx terakhir di bawah ambang LOS, `unknown` jika tidak ada bacaan Rx. Event `onu_rx_lemah` hanya saat masuk `weak` atau `los` dari `normal`, event `onu_rx_pulih` hanya saat kembali `normal`. Rx yang berosilasi di sekitar ambang tidak membuat banjir event karena transisi yang dicatat, bukan tiap bacaan.
- Sampel `onu_rx_samples` disimpan hanya jika Rx berubah minimal `ONU_RX_SAMPLE_MIN_DELTA_DB` default 0,5 dB dari sampel terakhir atau sudah `ONU_RX_SAMPLE_MIN_INTERVAL_SEC` default 600 detik sejak sampel terakhir. Retensi `ONU_RX_RETENTION_DAYS` default 7 hari dibersihkan `nodara_cleanup`.
- Korelasi otomatis hanya jika MAC ONU sama persis dengan `caller_id` sesi PPPoE customer pada router yang sama dengan router OLT, MAC itu unik di semua ONU OLT itu, dan unik di semua presence router itu. Hasilnya `link_source='auto'`. Link manual admin atau operator selalu menang: korelasi otomatis tidak menimpa, tidak melepas, dan tidak memindahkan link manual. Melepas link manual tidak langsung mengorelasikan ulang pada siklus yang sama, korelasi otomatis berikutnya boleh mengisi lagi jika syaratnya terpenuhi.
- Sebab offline pelanggan adalah fungsi murni dari presence dan ONU terhubung: ONU `los` berarti `diduga fiber atau daya optik`, ONU `weak` berarti `peringatan daya optik`, ONU online tetapi PPPoE offline berarti `diduga modem, PPPoE, atau akun`, ONU offline tanpa data Rx berarti `ONU offline, sebab belum diketahui`, tanpa ONU terhubung berarti `belum diketahui`. Sebab tampil di daftar dan detail, tidak mengubah denominator dan warna.
- Kepastian node dihitung dari pelanggan offline eligible di bawah node itu: jika tidak ada yang punya ONU terhubung, `dugaan`. Jika mayoritas yang punya ONU terhubung berstatus offline atau `los`, `terkonfirmasi_onu`. Jika mayoritas ONU terhubungnya justru online, `bertentangan`. Seri berarti `dugaan`. Hitungan `onu_offline_eligible`, `onu_online_eligible`, dan `onu_unknown_eligible` disimpan di `node_status_state` dan tampil di snapshot supaya label bisa diaudit, bukan dipercaya buta.
- Scan mencoba profil bawaan 1 per 1 dengan GET terbatas dan melaporkan profil mana yang menjawab masuk akal, dibatasi `OLT_SCAN_TIMEOUT_SEC`. Deepscan me-walk subtree terbatas dari OID dasar profil generik dibatasi `OLT_DEEPSCAN_TIMEOUT_SEC` dan `OLT_WALK_MAX_OIDS`, hasilnya daftar subtree dan contoh nilai untuk admin menyusun `custom_oid_json`. Diag menampilkan sysInfo ter-mask dan hitungan ONU per profil. Ketiganya admin-only, hanya ke host OLT yang sudah tersimpan, rate limit Bab 16, teraudit, dan tidak mengubah konfigurasi OLT. Hasil scan tidak disimpan kecuali admin menyimpan pemetaan OID-nya.
- Reboot ONU hanya jika `FEATURE_ONU_REBOOT=true` dan OLT punya community tulis. Admin atau operator mengetik ulang nama atau SN ONU sebagai konfirmasi, rate limit Bab 16, audit `nodara.onu_reboot`. Kegagalan SNMP dilaporkan gagal apa adanya dan tidak di-retry otomatis. Sukses SNMP berarti perintah diterima OLT, bukan bukti ONU sudah hidup lagi, status berikutnya tetap dari walk.
- Tautan web ONU dibentuk dari IP sesi PPPoE pelanggan, atau IP ONU jika IP sesi kosong, dengan skema dan port `olts.onu_web_scheme` dan `onu_web_port`. Tanpa kredensial di URL. Tampil untuk admin, operator, dan viewer. Tautan WhatsApp dari nomor HP hanya di detail pelanggan admin, karena nomor HP tidak masuk snapshot dan tidak tampil ke operator dan viewer.

**Klien IP statis**

- Endpoint statis diping bergiliran per batch `STATIC_PING_BATCH` default 20 tiap `STATIC_PING_INTERVAL_SEC` default 60 detik dari router pemiliknya, `STATIC_PING_COUNT` default 2, timeout `STATIC_PING_TIMEOUT_SEC` default 3 detik. Ping memakai koneksi telemetri router itu, jadi endpoint router yang telemetrinya putus berlabel basi, bukan offline.
- Transisi status: 2 siklus ping gagal berturut-turut baru `online=0` dan event `endpoint_offline`, 1 siklus berhasil langsung `online=1`, `fail_count` kembali 0, dan event `endpoint_online` jika sebelumnya offline. Siklus tanpa transisi hanya memperbarui `last_ping_at` dan latensi, dan penulisan itu digabung per batch dalam 1 transaksi.
- Jika ping mati karena `FEATURE_MONITORING_PING=false`, status diturunkan dari counter queue: counter bergerak berarti online, counter diam 3 siklus telemetri berturut-turut berarti offline berlabel tanpa ping. Queue tidak ditemukan berarti status `unknown` berlabel, bukan offline.
- Endpoint tidak masuk denominator, tidak mengubah warna node, dan tidak membuat notifikasi node. Event endpoint masuk event log, notifikasi hanya jika severity-nya mencapai ambang kanal, dan v1.0 menetapkannya `info` sehingga tidak terkirim ke kanal default.
- Titik endpoint memakai mentitik, waris wilayah, dan paste yang sama dengan pelanggan. Suffix endpoint tidak dihitung, penanda peta endpoint dibedakan bentuk dan label dari pelanggan dan ODP.

**Backup konfigurasi RouterOS**

```go
type RouterBackupService interface {
    Run(ctx context.Context, routerID int64, trigger string, actor *User) (RouterBackup, error)
    List(ctx context.Context, routerID int64) ([]RouterBackup, error)
    Open(ctx context.Context, backupID int64) (io.ReadCloser, RouterBackup, error)
    Delete(ctx context.Context, backupID int64, actor User) error
}
```

- Hanya jalan jika `FEATURE_ROUTER_BACKUP=true`, router punya `backup_password_encrypted`, dan tidak ada backup `running` untuk router yang sama. Mutex per router di memori ditambah cek baris `running` di database. Baris `running` lebih tua dari 15 menit ditandai `failed` dengan alasan timeout proses, tidak dianggap masih jalan.
- Urutan tetap: login API binary sebagai `billas-backup`, perintah export tanpa `show-sensitive` ke file bernama `billas-<router_id>-<YYYYMMDD-HHMMSS>.rsc` di router, unduh FTP pasif dengan batas `ROUTER_BACKUP_MAX_FILE_BYTES`, hitung SHA256, simpan ke `ROUTER_BACKUP_DIR` dengan file 0600 dan folder 0700, hapus file remote, lalu baris menjadi `success`. File remote dibersihkan juga saat unduh gagal, sebisa mungkin, dan kegagalan membersihkan dicatat di `error_masked`.
- File kosong, file melebihi batas, export gagal, FTP gagal, dan hash tidak terhitung adalah `failed`, file parsial lokal dihapus, event `router_backup_gagal` severity `warning`, audit tercatat. Sukses membuat event `router_backup_sukses` severity `info`.
- Jadwal per router di kolom `routers.backup_schedule`, `backup_time`, `backup_weekday`, dan `backup_retain_count`. Task cron `router_backup` memeriksa tiap menit dan menjalankan yang jatuh tempo menurut Asia/Jakarta. Retensi menghapus file dan menandai baris `deleted` untuk backup sukses tertua melebihi jumlah simpan per router. Backup gagal tidak dihitung retensi dan barisnya dibersihkan `nodara_cleanup` sesudah 90 hari.
- Unduh hanya admin, teraudit `nodara.router_backup_downloaded`, nama file unduhan sama dengan nama tersimpan. Operator dan viewer tidak melihat daftar, tidak melihat jumlah, dan route-nya 403. Isi file tidak pernah ditampilkan di browser sebagai teks, hanya unduhan.
- UI dan README wajib menyatakan: file ini export tanpa secret, restore mengembalikan konfigurasi tanpa password, secret diisi ulang manual. App tidak menyediakan restore konfigurasi RouterOS di v1.0, tidak ada route-nya.

**Lisensi opsional dan mode demo**

- Lisensi hanya ditegakkan jika `FEATURE_LICENSE=true` dan secret HMAC build distribusi ada. Payload lisensi JSON berisi `app_id`, `tier`, `max_routers`, `max_olts`, dan `expires_at`, ditandatangani HMAC-SHA256 hex dengan secret build. Aktivasi memverifikasi tanda tangan constant-time, `app_id` sama dengan `app_license.app_id`, dan `expires_at` di masa depan, lalu menyimpan payload dan tanda tangan. Kunci yang salah, App ID beda, dan kedaluwarsa ditolak dengan pesan umum yang sama, audit `nodara.license_activated` hanya untuk yang sukses dan percobaan gagal kena rate limit.
- Kuota hanya menolak menambah router aktif baru dan OLT aktif baru melebihi `max_routers` dan `max_olts`. Menonaktifkan lalu mengaktifkan kembali perangkat existing yang membuat jumlah aktif melebihi kuota juga ditolak. Lisensi kedaluwarsa sesudah aktivasi tidak mematikan apa pun: banner admin tampil, perangkat existing tetap dimonitor, billing tetap jalan, yang ditolak hanya penambahan baru sampai lisensi diperpanjang.
- `FEATURE_LICENSE=false` berarti halaman lisensi 403, `license-status` menjawab nonaktif, dan tidak ada kuota. Instalasi sendiri adalah keadaan rilis.
- `MONITORING_DEMO=true` hanya non-produksi: kolektor presence, telemetri, dan SNMP diganti data sintetis deterministik di memori, snapshot berlabel `demo:true`, UI menampilkan banner DEMO, dan tidak ada penulisan presence, event, ONU, endpoint, `bw_daily`, outbox, atau audit monitoring ke database. Mentitik, assign, dan ubah node tetap menulis database seperti biasa karena itu data operator, tetapi status tampil dari data sintetis. Demo tidak bisa reboot ONU dan tidak bisa backup router.

**CLI Modul 11**

- `billas nodara-poll-once` membaca sesi dan secret semua router aktif 1 kali dan mencetak ringkasan ter-mask, tanpa menulis presence.
- `billas olt-poll-once [--olt ID]` me-walk OLT aktif 1 kali dan mencetak nama OLT, profil, label verifikasi, jumlah ONU, dan error ter-mask, tanpa menulis `onu_devices`.
- `billas router-backup-run --router ID` menjalankan 1 backup manual lewat service yang sama dengan UI, menghormati flag dan mutex, mencetak nama file dan SHA256.
- `billas license-status` mencetak App ID, status lisensi, tier, kuota, dan masa berlaku. Tidak mencetak payload utuh dan tidak mencetak tanda tangan.

## 13. Routes & API v1.0

Total **127 method-route**. 61 route billing dan portal, 12 route Modul 9, 51 route Modul 11, 3 route manajemen user. Modul 10 tidak menambah route, ia membatasi route admin yang sudah ada per ingress §12.10. Role `viewer` hanya boleh route baca Modul 11, role `operator` route baca Modul 11 ditambah ping, link ONU, dan reboot ONU berflag. Setiap route didaftarkan 1 kali. `{orderId}` adalah `orders.public_token` 32 karakter hex. `{id}` pada route admin dan portal adalah ID numerik.

| Route | Perilaku | Akses |
|---|---|---|
| `GET /` | Portal paket hotspot aktif | Publik |
| `GET /voucher/{orderId}` | Voucher + countdown kalender + poster order sekali | Publik pemilik token |
| `GET /health` | Liveness | Publik internal |
| `GET /ready` | Database + config + gateway + status `qris_static` NMID ter-mask | Internal |
| `POST /api/pay/create` | Buat order hotspot + transaksi | Publik, rate limit |
| `GET /api/pay/status/{orderId}` | Polling status order | Publik pemilik token |
| `POST /api/webhook/{provider}` | Webhook multi-provider, raw body | Provider, signature |
| `POST /internal/cron/run` | Cron, header `X-Cron-Token` atau HMAC | Internal |
| `GET /wifi` | Captive portal RTRWNET | Publik WiFi |
| `POST /api/wifi/pay/create` | Order captive portal | Session token, rate limit IP dan MAC |
| `GET /api/wifi/status/{orderId}` | Polling status captive | Publik pemilik token |
| `GET /wifi/voucher/{orderId}` | Password WiFi ditampilkan sekali | Pemilik token |
| `GET/POST /admin/login` | Login admin | Publik, rate limit |
| `POST /admin/logout` | Logout admin | Admin + CSRF |
| `GET /admin/dashboard` | Ringkasan §12.8 | Admin |
| `GET/POST /admin/customers` | CRUD customer, kolom kode tetap, saldo, garansi | Admin |
| `POST /admin/customers/{id}/qris-unique` | Buat QRIS unik Modul 4 | Admin + CSRF |
| `POST /admin/customers/{id}/qris-unique/deactivate` | Nonaktifkan QRIS unik | Admin + CSRF |
| `POST /admin/customers/{id}/payment-account` | Buat akun persisten | Admin + CSRF |
| `POST /admin/customers/{id}/qris-fixed-code` | Assign atau regenerate kode tetap | Admin + CSRF |
| `GET/POST /admin/packages` | CRUD paket, `available_on_captive` | Admin |
| `GET/POST /admin/routers` | CRUD router | Admin |
| `GET/POST /admin/invoices` | Invoice, buat manual, batalkan | Admin |
| `GET/POST /admin/vouchers` | Daftar voucher filter `source`, buat manual | Admin |
| `POST /admin/vouchers/{id}/revoke` | Revoke manual | Admin + CSRF |
| `GET /admin/wifi/sessions` | Captive portal sessions | Admin |
| `GET /admin/analytics` | Analitik termasuk captive | Admin |
| `GET /admin/analytics/export.csv` | Export CSV §12.8 | Admin |
| `GET /admin/reconciliation` | Papan rekonsiliasi umum | Admin |
| `POST /admin/reconciliation/confirm` | Konfirmasi manual umum | Admin + CSRF |
| `POST /admin/reconciliation/batch` | Pratinjau dan terapkan batch | Admin + CSRF |
| `GET /admin/qris-reconciliation` | Antrean claim dan unmatched Modul 8 | Admin |
| `POST /admin/qris-reconciliation/{id}/confirm` | Konfirmasi dari BRImerchant | Admin + CSRF |
| `POST /admin/qris-reconciliation/{id}/reject` | Tolak claim | Admin + CSRF |
| `POST /admin/qris-reconciliation/unmatched` | Catat pembayaran tanpa claim | Admin + CSRF |
| `GET/POST /admin/settings` | Settings, toggle fitur, status payload | Admin |
| `POST /admin/test-gateway` | Test koneksi gateway | Admin + CSRF |
| `GET /admin/simulator` | Modul 6 form + 20 run | Admin, flag |
| `POST /admin/simulator/webhook` | Modul 6 dispatch | Admin + CSRF + flag + rate limit |
| `GET /admin/simulator/runs` | Modul 6 riwayat masked | Admin, flag |
| `GET /admin/api-tester` | Modul 7 form + 20 run | Admin, flag |
| `POST /admin/api-tester/send` | Modul 7 kirim request | Admin + CSRF + flag + rate limit |
| `GET /admin/api-tester/runs` | Modul 7 riwayat masked | Admin, flag |
| `GET/POST /portal/login` | Login pelanggan | Publik, rate limit |
| `POST /portal/logout` | Logout pelanggan | Pelanggan + CSRF |
| `GET /portal/check` | Cek tagihan + saldo + garansi | Pelanggan |
| `GET /portal/invoice/{id}` | Detail invoice milik sendiri | Pelanggan |
| `POST /portal/pay/{id}` | Pilih metode bayar | Pelanggan + CSRF |
| `GET /portal/payment-status/{id}` | Status + poster QR tetap | Pelanggan |
| `GET /portal/account` | Akun persisten dan saldo | Pelanggan |
| `GET /portal/qris-unique` | QRIS unik dan QR tetap + poster + tempo | Pelanggan |
| `POST /portal/invoice/{id}/claim-paid` | Saya sudah bayar, claim menunggu | Pelanggan + CSRF + rate limit 5 per jam |
| `POST /api/internal/qris-notification` | Notification listener fase 2 | Flag OFF default, HMAC |
| `GET /admin/burst` | Modul 9 halaman kalkulator, preset, snippet, target, journal ringkas | Admin, flag BurstCalc |
| `POST /admin/burst/calc` | Hitung `CalcResult` JSON, tanpa menulis database | Admin + CSRF + flag |
| `GET /admin/burst/presets` | Daftar preset builtin dan pengguna JSON | Admin + flag |
| `POST /admin/burst/presets` | Simpan atau ubah preset pengguna | Admin + CSRF + flag |
| `POST /admin/burst/presets/{id}/delete` | Hapus preset pengguna, builtin ditolak | Admin + CSRF + flag |
| `GET /admin/burst/targets` | Daftar target RouterOS per `router_id` dan `kind` | Admin + flag |
| `POST /admin/burst/apply` | Apply update target existing, diff dan password ulang | Admin + CSRF + flag apply + rate limit |
| `POST /admin/burst/restore/{id}` | Restore dari journal apply | Admin + CSRF + flag apply + rate limit |
| `GET /admin/burst/journal` | Journal calc, apply, restore dengan filter | Admin + flag |
| `POST /admin/burst/snippet/download` | Unduh snippet terpilih sebagai `.rsc` atau `.txt` | Admin + CSRF + flag |
| `POST /admin/packages/{id}/burst` | Simpan hasil hitung ke kolom rate paket | Admin + CSRF + flag |
| `GET /admin/packages/{id}/burst/check` | Cek drift rate paket terhadap router | Admin + flag |
| `GET /admin/nodara` | Modul 11 dashboard, peta, topologi, ringkasan node | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/snapshot` | Snapshot JSON §12.11 | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/events/stream` | Delta SSE §12.11 | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/customers` | Daftar pelanggan monitoring, filter ODP, wilayah, online, belum terpetakan | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/events` | Event log dengan filter jenis dan node | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/nodes` | Daftar node OLT, PON, ODC, ODP dan statusnya | Admin, Operator, atau Viewer, flag Nodara |
| `POST /admin/nodara/nodes` | Buat atau ubah node, mentitik, wilayah, suffix, kode tampil | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/nodes/{id}/delete` | Soft delete node kosong | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/customers/{id}/point` | Mentitik pelanggan, waris wilayah, koreksi manual | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/customers/{id}/assign` | Assign atau lepas pelanggan ke ODP, ikut_hitung | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/assign-bulk` | Assign massal ke 1 ODP, 1 transaksi | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/unmapped/{id}/link` | Hubungkan secret belum terpetakan ke customer billing existing | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/maintenance` | Buat jendela perawatan node | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/maintenance/{id}/delete` | Hapus jendela perawatan | Admin + CSRF + flag Nodara |
| `GET /admin/nodara/notifications` | Kanal, outbox, riwayat kirim ter-mask | Admin, flag Nodara |
| `POST /admin/nodara/notifications/test` | Uji kirim 1 kanal | Admin + CSRF + flag Nodara + rate limit |
| `GET /admin/nodara/export.csv` | Export titik node dan pelanggan | Admin, flag Nodara |
| `POST /admin/nodara/import` | Pratinjau import CSV titik, laporan baris gagal | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/import/apply` | Terapkan baris import yang benar | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/geocode` | Saran wilayah dari koordinat, cache dan batas 1 per detik | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/poll-now` | Minta siklus polling segera, tidak menunggu hasilnya | Admin + CSRF + flag Nodara + rate limit |
| `GET /admin/nodara/devices` | Kartu perangkat per router: resource, WAN, ping situs, status kolektor | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/customers/{id}` | Detail monitoring pelanggan: presence, rate, ONU, sebab offline, label dan catatan | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/olts` | Daftar perangkat OLT, profil, label verifikasi, status sinkron | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/olts/{id}` | Detail OLT dan ONU di bawahnya | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/onus` | Daftar ONU lintas OLT, filter status, Rx, pelanggan | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/onus/{id}` | Detail ONU, grafik Rx 7 hari, pelanggan terhubung | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/endpoints` | Daftar klien IP statis, status, rate, titik | Admin, Operator, atau Viewer, flag Nodara |
| `GET /admin/nodara/bw-daily` | Riwayat trafik WAN harian 80 hari JSON per router | Admin, Operator, atau Viewer, flag Nodara |
| `POST /admin/nodara/ping` | Ping manual dari router terpilih ke IP atau hostname | Admin atau Operator + CSRF + flag Nodara + flag ping + rate limit |
| `POST /admin/nodara/onus/{id}/link` | Hubungkan ONU ke customer manual | Admin atau Operator + CSRF + flag Nodara |
| `POST /admin/nodara/onus/{id}/unlink` | Lepas link ONU manual atau otomatis | Admin atau Operator + CSRF + flag Nodara |
| `POST /admin/nodara/onus/{id}/reboot` | Reboot ONU dengan konfirmasi nama atau SN | Admin atau Operator + CSRF + flag Nodara + flag reboot + rate limit |
| `POST /admin/nodara/customers/{id}/monitor` | Ubah label dan catatan monitoring pelanggan | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/olts` | Buat atau ubah perangkat OLT, community tidak ditampilkan kembali | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/olts/{id}/delete` | Soft delete perangkat OLT, topologi tetap | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/olts/{id}/test` | Test koneksi SNMP sysInfo | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/olts/{id}/scan` | Scan profil bawaan | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/olts/{id}/deepscan` | Deepscan subtree terbatas untuk profil custom | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/olts/{id}/diag` | Diag sysInfo dan hitungan ONU per profil | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/olts/{id}/poll-now` | Minta walk OLT segera, tidak menunggu hasilnya | Admin + CSRF + flag Nodara + rate limit |
| `POST /admin/nodara/endpoints` | Buat atau ubah klien IP statis | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/endpoints/{id}/delete` | Soft delete klien IP statis | Admin + CSRF + flag Nodara |
| `POST /admin/nodara/endpoints/{id}/point` | Mentitik klien IP statis | Admin + CSRF + flag Nodara |
| `GET /admin/nodara/router-backups` | Daftar backup konfigurasi RouterOS dan jadwal per router | Admin, flag Nodara + flag backup router |
| `POST /admin/nodara/router-backups/run` | Jalankan backup router sekarang | Admin + CSRF + flag Nodara + flag backup router + rate limit |
| `POST /admin/nodara/router-backups/schedule` | Ubah jadwal dan retensi backup per router | Admin + CSRF + flag Nodara + flag backup router |
| `GET /admin/nodara/router-backups/{id}/download` | Unduh file export RouterOS | Admin, flag Nodara + flag backup router + rate limit |
| `POST /admin/nodara/router-backups/{id}/delete` | Hapus file backup router | Admin + CSRF + flag Nodara + flag backup router |
| `GET /admin/nodara/license` | App ID, status lisensi, tier, kuota, masa berlaku | Admin, flag lisensi |
| `POST /admin/nodara/license/activate` | Aktivasi lisensi | Admin + CSRF + flag lisensi + rate limit |
| `GET /admin/users` | Daftar user admin, operator, dan viewer | Admin |
| `POST /admin/users` | Buat user, set role admin, operator, atau viewer, nonaktifkan | Admin + CSRF |
| `POST /admin/users/{id}/password` | Reset password user | Admin + CSRF |

Aturan route:

- Method salah menjawab 405, path tidak dikenal 404, flag OFF untuk Modul 6, Modul 7, listener, BurstCalc, dan Nodara menjawab 403, subflag Modul 11 OFF menjawab 403 untuk route aksinya, role viewer ke route tulis atau route billing menjawab 403, role operator ke route tulis admin dan route billing menjawab 403, apply BurstCalc OFF menjawab 403 walaupun kalkulator ON, route terlarang dari ingress ZeroTier menjawab 403, token cron salah 401, HMAC listener salah 401, CSRF gagal 403, rate limit 429 dengan header `Retry-After`. Status code ini kontrak. Total kontraknya 127 method-route, termasuk 12 route Modul 9 dan 51 route Modul 11.
- Data milik pelanggan lain menjawab **404**, bukan 403, supaya keberadaan data tidak bocor. Berlaku untuk invoice, payment-status, dan claim-paid pelanggan lain.
- JSON response formatnya dikunci Lampiran A. Mengganti key JSON berarti mengubah JS dan memperbesar risiko, jadi key hanya ditambah, tidak diganti nama.
- Static asset dilayani di path: `/css/style.css`, `/js/app.js`, `/js/wifi.js`, `/js/api-tester.js`, `/js/burst.js`, `/js/nodara.js`, `/leaflet/leaflet.js`, `/leaflet/leaflet.css`, `/assets/rnet.png`, `/img/logo.png`. Cache header static `public, max-age=86400`, halaman HTML `no-store`.
- Akses langsung ke template, config, database, dan source lewat HTTP wajib 404. Embed hanya mengekspos folder static, dan wajib dibuktikan test.
- Login pelanggan memakai `customer_code` atau `pppoe_username` + password portal.
- Semua route Modul 9 admin-only. Tidak ada route BurstCalc publik, tidak ada token Bearer BurstCalc, dan tidak ada akses kalkulator untuk pelanggan.
- Route baca Modul 11 boleh admin, operator, dan viewer. Operator menulis hanya ping manual, link dan lepas ONU, dan reboot ONU berflag. Route tulis Modul 11 lainnya, export, notifikasi, backup router, lisensi, dan manajemen user hanya admin. Operator dan viewer yang membuka route billing, BurstCalc, settings, atau rekonsiliasi menjawab 403 dan menu itu tidak tampil.
- Route Modul 11 tetap route admin yang sama di ingress publik, LAN, dan ZeroTier. Operator dan viewer lewat ZeroTier tetap pada kuasa role-nya, dan guard ingress ZeroTier yang admin-only §4.10 berarti operator dan viewer tidak memakai jalur ZeroTier di v1.0 kecuali allowlist dan keputusan dokumen diubah. SSE di ingress ZeroTier wajib dibuktikan di spike, jika DNAT memutus koneksi panjang UI jatuh ke polling snapshot 15 detik tanpa mengubah kontrak route.
- Route admin yang sama dipakai ingress publik, LAN, dan ZeroTier. Perbedaannya guard ingress, cookie, dan umur session §12.10, bukan route duplikat seperti `/zt/admin`. Pelanggan tanpa `portal_password_hash` tidak bisa login, admin yang menyetel password portal pertama kali.
- Form admin CRUD memakai 1 endpoint per resource dengan field `action`. Nilai sah: customers `create`, `update`, `stop`, `set_portal_password`; users `create`, `update_role`, `deactivate`; nodara nodes `create`, `update`; nodara olts `create`, `update`; nodara endpoints `create`, `update`; packages `create`, `update`, `deactivate`; routers `create`, `update`, `deactivate`, `test`; invoices `create`, `cancel`, `mark_paid`; vouchers `create_manual`. Action tidak dikenal menjawab 400.
- Tidak ada hard delete untuk customer, package, router, invoice, voucher, perangkat OLT, dan endpoint statis. OLT dan endpoint memakai `deleted_at`. Customer berhenti memakai status `stopped`, package dan router memakai `is_active=0`, invoice memakai `cancelled`. Data uang dan audit tidak hilang.
- `invoice_number` format `INV-<YYYYMMDD>-<4 digit urut per hari>`, contoh `INV-20261222-0001`, digenerate dalam transaksi dengan retry jika tabrakan unik.
- `merchant_ref` transaksi gateway format `BLS-<YYYYMMDD>-<8 hex acak>` dan unik. Hubungan ke order, invoice, atau akun persisten disimpan di kolom `payment_transactions`, bukan ditebak dari `merchant_ref`.
- `customer_code` dan package `code` diinput admin, huruf besar, angka, dan tanda hubung, unik, tidak diubah setelah dipakai transaksi.
- Form POST yang gagal validasi menampilkan kembali nilai isian lama dan pesan error per field. Form yang gagal tidak boleh mengosongkan isian admin.

---

## 14. Alur Inti v1.0

### 14.1 Voucher hotspot, tempo kalender

1. Pelanggan memilih paket di `GET /`, `POST /api/pay/create` membuat order dan transaksi gateway terpilih dari fallback chain.
2. QR atau instruksi pembayaran tampil, JS polling `GET /api/pay/status/{orderId}` tiap 3 detik, berhenti saat status bukan pending.
3. Webhook lunas masuk pipeline §14.5, voucher dibuat idempotent, worker push hotspot user.
4. `GET /voucher/{orderId}` menampilkan username, password, countdown kalender.
5. Cron `vouchers` merevoke voucher lewat tempo, worker disable hotspot user.

### 14.2 PPPoE billing, akun persisten, `paid_until`

1. Admin membuat customer dan paket, invoice terbit manual atau cron `invoices`.
2. Pelanggan login portal, cek tagihan, memilih metode bayar.
3. Bayar gateway dinamis: webhook lunas, `markPaid`, `paid_until` maju, reaktivasi jika sedang isolir, worker `pppoe_enable` + `pppoe_kick`.
4. Bayar akun persisten: alokasi §12.4.
5. Cron `isolir`: lewat `paid_until` + tenggang dan tanpa garansi aktif berarti isolir, worker disable secret + kick.

### 14.3 Modul 4, QRIS unik + garansi

Pembuatan QRIS unik idempotent dalam transaksi, webhook QRIS unik memperpanjang garansi secara monoton, cron isolir membaca garansi sebelum memutuskan. Nominal tidak cocok masuk mismatch dan tidak memperpanjang apa pun.

### 14.4 Modul 5, WiFi RTRWNET

Session token HMAC diverifikasi constant-time, rate limit per IP dan MAC memakai tabel `rate_limits`, password dari `crypto/rand`, tampil sekali dijaga `password_shown_at`. Urutan 8 langkah ada di Bab 6.

### 14.5 Webhook multi-provider

1. Baca raw body dengan batas 256 KiB. Body lebih besar ditolak 413 sebelum parse.
2. Verifikasi signature per provider §12.2 dari raw body dan header. Gagal berarti catat `webhook_events` status `invalid`, jawab 401, tidak ada efek bisnis.
3. Normalisasi event: referensi, nominal, status.
4. Cek idempotency `(provider, event_key)`. Event yang sudah diproses dijawab 200 sukses tanpa efek kedua, baris baru status `duplicate` tidak dibuat karena constraint unik, cukup log.
5. Cocokkan target: order, invoice, akun persisten, QRIS unik. Nominal tidak cocok masuk mismatch atau unmatched.
6. Terapkan efek dalam 1 transaksi: lunas, voucher, garansi, reaktivasi, audit. Enqueue push MikroTik di transaksi yang sama ke `retry_queue`.
7. Jawab provider 200 setelah transaksi commit. Push MikroTik tidak ditunggu handler.
8. Status pending, failed, expired dari provider memperbarui `payment_transactions` tanpa efek bisnis. Transaksi yang sudah paid tidak boleh mundur menjadi failed oleh event telat.

Mode simulated Modul 6 masuk langkah 2 dengan aturan khusus §4.6, langkah 3-8 identik.

### 14.6 Cron

| Task | Interval env | Kerja |
|---|---|---|
| `invoices` | `CRON_INTERVAL_INVOICES` 86400 | Buat invoice periode berikutnya 7 hari sebelum `paid_until` berakhir, untuk pelanggan aktif |
| `isolir` | `CRON_INTERVAL_ISOLIR` 86400 | Isolir §12.3 |
| `vouchers` | `CRON_INTERVAL_VOUCHERS` 300 | Revoke voucher lewat `expires_at`, enqueue disable |
| `order_expire` | `CRON_INTERVAL_ORDER_EXPIRE` 900 | Order pending lewat `expires_at` menjadi expired |
| `invoice_expire` | `CRON_INTERVAL_INVOICE_EXPIRE` 900 | Invoice unpaid yang periodenya lewat lebih dari 60 hari menjadi expired, kecuali invoice unpaid tertua pelanggan aktif |
| `backup` | `CRON_INTERVAL_BACKUP` 86400 | Backup §11.5 dan retensi |
| `logs` | `CRON_INTERVAL_LOGS` 86400 | Hapus session expire, rate limit expire, webhook event invalid lebih tua 90 hari, karantina kode lewat menjadi released, journal BurstCalc kind `calc` lebih tua 180 hari, outbox terkirim lebih tua 90 hari. Journal apply dan restore tidak dihapus |
| `nodara_cleanup` | `CRON_INTERVAL_LOGS` 86400 | Hapus `nodara_events` lebih tua `NODARA_EVENT_RETENTION_DAYS` default 90 hari bertahap per 1.000 baris, hapus `onu_rx_samples` lebih tua `ONU_RX_RETENTION_DAYS`, hapus `bw_daily` lebih tua 400 hari, hapus geocode cache lebih tua 180 hari, hapus baris `router_backups` gagal lebih tua 90 hari, tandai outbox antre yang episodenya sudah pulih lebih dari 1 jam sebagai kedaluwarsa |
| `router_backup` | `CRON_INTERVAL_ROUTER_BACKUP` 60 | Periksa jadwal backup konfigurasi RouterOS per router §12.11, jalankan yang jatuh tempo, terapkan retensi jumlah file. Flag OFF berarti task selesai tanpa kerja dan dilaporkan `skipped` |
| `captive_sessions` | `CRON_INTERVAL_CAPTIVE_SESSIONS` 900 | Session captive pending lewat TTL menjadi expired |

Contoh RouterOS Scheduler:

```routeros
/system scheduler add name=billas-cron interval=1m on-event="/tool fetch url=\"https://billing.example.id/internal/cron/run\" http-method=post http-header-field=\"X-Cron-Token: GANTI_TOKEN\" output=none"
```

Token asli tidak ditulis di dokumen dan tidak di-commit. Endpoint cron memeriksa token constant-time, atau HMAC jika `CRON_HMAC_ENABLED=true`: header `X-Cron-Signature` adalah HMAC-SHA256 hex dari raw body memakai `CRON_TOKEN` sebagai key.

Setiap task mengklaim `job_state` dengan `locked_until` 5 menit. Task yang terkunci atau belum waktunya dilewati dan dilaporkan `skipped` di ringkasan JSON.

### 14.7 Modul 6, simulator

Admin memilih target, provider, event, mode. Service membangun body dan signature, dispatch ke pipeline §14.5 dengan flag simulated, simpan run masked, audit. UI menampilkan 20 run terakhir.

### 14.8 Modul 7, API tester

Admin memilih provider, method, path whitelist, body. Service membangun URL dari base config, menambah header auth provider, kirim dengan timeout dan tanpa redirect, mask request dan response, simpan run, audit.

### 14.9 Modul 8, alur lengkap

Urutan 8 langkah ada di Bab 6. CLI inspeksi:

```bash
billas qris-inspect
# Output: tag 01, tag 53, merchant tag 59, NMID tag 51 sub 02 ter-mask, CRC valid
# Payload penuh tidak pernah dicetak.

billas qris-assign-fixed-codes --dry-run
# Output: pelanggan, kode tetap, base, payable, tabrakan. Tanpa menulis database.
```

SOP rekonsiliasi admin, ditulis juga di README:

1. Buka antrean claim, urut waktu claim tertua.
2. Buka riwayat BRImerchant, cari nominal persis payable dan rentang waktu claim.
3. Cocok, konfirmasi dengan catatan referensi bank. Tidak ditemukan, tolak dengan alasan. Nominal ditemukan tapi pelanggan ambigu, biarkan pending dan catat unmatched.
4. Pembayaran ditemukan tanpa claim, catat lewat form unmatched lalu cocokkan ke invoice.
5. Jangan pernah konfirmasi dari screenshot pelanggan saja tanpa riwayat merchant.

---

### 14.10 Rekonsiliasi umum, batch, dan test gateway

Papan `GET /admin/reconciliation` menampilkan `payment_transactions` dan `webhook_events` berstatus mismatch atau unmatched, urut terbaru, dengan nominal, provider, referensi, dan kandidat invoice atau order bernominal sama. Konfirmasi manual umum hanya boleh jika nominal persis sama dengan payable kandidat dan kandidat belum lunas. Konfirmasi menjalankan `markPaid` atau pembuatan voucher yang sama dengan webhook, mencatat audit, dan mengubah status transaksi menjadi paid. Nominal beda tidak bisa dipaksa dari papan ini.

Batch rekonsiliasi menerima tempelan teks maksimal 200 baris, format per baris `nominal,tanggal,referensi` dengan tanggal `YYYY-MM-DD`. Langkah pertama pratinjau: setiap baris ditandai cocok tepat 1, ambigu, atau tidak cocok, tanpa mengubah data. Langkah kedua terapkan: hanya baris cocok tepat 1 yang dikonfirmasi, baris lain menjadi unmatched. Menerapkan batch yang sama 2 kali tidak melunasi 2 kali karena invoice yang sudah paid dilewati.

`POST /admin/test-gateway` menguji provider terpilih dengan request baca yang aman per provider, misalnya daftar metode pembayaran atau cek status transaksi contoh, memakai kredensial env dan timeout 10 detik. Untuk `qris_static`, test berarti parse payload, cek CRC, Tag 53, dan NMID. Hasil hanya sukses atau gagal beserta pesan umum, secret tidak ditampilkan.

Settings `POST /admin/settings` hanya menerima key daftar §11.6. Key tidak dikenal ditolak. Toggle Modul 6 dan Modul 7 dari settings tetap tunduk production guard Bab 10, menyalakan dari UI di production tanpa izin env ditolak dan dicatat audit.


### 14.11 Modul 9, alur lengkap

Urutan 7 langkah ada di Bab 6. Kontrak error-nya: input invalid 422 dengan field, flag OFF 403, password ulang salah 401 dan dicatat audit gagal login step-up, target berubah 409 dengan diff terbaru, RouterOS tidak terjangkau sebelum set 502, timeout sesudah set 504 dengan journal `unverified`, read-back beda 502 dengan journal `unverified`. Tidak ada error apply yang ditampilkan sebagai sukses.

Daftar target membaca `.id`, nama, nilai field saat ini, dan untuk queue status `dynamic` dan `disabled`. Queue dinamis ditampilkan terpisah sebagai tidak bisa di-apply, bukan disembunyikan diam-diam. Cache daftar target 10 detik per router dan jenis, tetapi modal apply dan eksekusi apply selalu membaca ulang target terpilih.

### 14.12 Modul 10, alur remote test dan pemutusan

Menyalakan: pasang rule §17.8 dalam keadaan disabled, isi env allowlist, restart Billas, aktifkan rule, jalankan spike §17.8.6, catat hasil di README operasional. Mematikan: nonaktifkan rule DNAT lebih dulu, lalu set `FEATURE_ZEROTIER_REMOTE=false` dan restart. Urutan ini memastikan jalur network tertutup sebelum app berhenti menolaknya. Session ZeroTier yang masih hidup di database tidak bisa dipakai lagi karena request berikutnya tidak sampai atau ditolak guard, dan cron `logs` membersihkannya sesudah expire.

Jika admin terkunci dari ZeroTier, jalur pemulihan adalah LAN admin atau tunnel publik. Modul 10 tidak pernah menjadi satu-satunya jalan masuk admin.
---

### 14.13 Modul 11, alur lengkap dan CLI

Urutan 9 langkah ada di Bab 6. Kontrak error-nya: flag dan subflag OFF 403, viewer ke route tulis 403, operator ke route tulis admin 403, koordinat invalid 422 dengan field, assign beda router 409 dengan daftar pelanggan bermasalah, node beranak atau berisi pelanggan saat delete 409, import CSV terlalu besar 413 dengan batas 1 MiB dan 5.000 baris, geocode provider gagal 502 dengan pesan wilayah bisa diisi manual, poll-now saat kolektor belum terkonfigurasi 409 dengan alasan banner aktivasi, test dan scan OLT gagal 502 dengan error ter-mask, reboot ONU saat flag OFF atau community tulis kosong 403, backup router saat flag OFF 403 dan saat backup router yang sama masih jalan 409, aktivasi lisensi invalid 422 dengan pesan umum, kuota lisensi penuh saat menambah router atau OLT 409.

CLI pemeriksaan tanpa mengubah apa pun:

```bash
billas nodara-poll-once
# Output: router, jumlah sesi aktif PPPoE, jumlah secret, jumlah belum terpetakan,
# status REST ok atau error ter-mask. Password tidak pernah dicetak.

billas olt-poll-once
# Output: OLT, profil dan label verifikasi, jumlah ONU terbaca, status SNMP ok
# atau error ter-mask. Community tidak pernah dicetak, tidak menulis onu_devices.

billas router-backup-run --router 1
# Output: nama file, ukuran, SHA256, atau error ter-mask. Menghormati flag dan mutex.

billas license-status
# Output: App ID, status lisensi, tier, kuota router dan OLT, masa berlaku.
# Payload dan tanda tangan tidak pernah dicetak.

billas restore-check --db /data/backups/billas-20261224-020000.db
# Output: user_version, jumlah tabel, jumlah customer, invoice, node, dan titik.
# Membuka database salinan read-only, tidak menyentuh database berjalan.
```

Mentitik pertama sesudah rilis mengikuti urutan: buat node OLT, PON, ODC, ODP dari atas, mentitik ODP, assign pelanggan per ODP, cek denominator tiap ODP masuk akal, baru nyalakan notifikasi. Menyalakan notifikasi sebelum mapping rapi adalah cara menerima banjir peringatan yang tidak bisa dipercaya, lalu mengabaikan peringatan betulan. Perangkat OLT didaftarkan sesudah itu: test koneksi, scan profil, walk pertama, periksa korelasi MAC yang terbentuk, baru label kepastian dipercaya. Backup router dan lisensi dinyalakan paling akhir, keduanya default OFF dan tidak dibutuhkan monitoring dasar.

## 15. UI / Views v1.0

### 15.1 Sistem desain

UI dibangun dari nol dengan CSS sendiri, tanpa framework CSS dan tanpa JavaScript framework.

- Font: system font stack, tidak memuat font eksternal.
- Warna: latar `#f6f7f9`, permukaan `#ffffff`, teks `#17202a`, aksen utama `#0b6e4f`, peringatan `#b54708`, bahaya `#b42318`, garis `#d9dee6`.
- Radius kartu 12px, jarak dasar 8px, lebar konten maksimum 1100px, admin tabel boleh scroll horizontal di layar kecil.
- Komponen: header brand, kartu paket, tabel data, form field dengan label dan error, tombol primary dan danger, badge status, flash message, poster QRIS, countdown.
- Semua halaman responsif 360px sampai desktop. Tombol aksi utama minimal tinggi 44px untuk sentuh.
- Status selalu ditampilkan teks, tidak hanya warna. Contoh badge: `Lunas`, `Belum bayar`, `Menunggu verifikasi`, `Isolir`, `Garansi aktif`.
- Nominal selalu format Rupiah Indonesia: 150015 menjadi `Rp150.015`. Tanggal format `22 Desember 2026`, tanggal waktu `22 Desember 2026 15.04`.
- `html/template` auto-escape konteks HTML, atribut, URL, dan JS. `template.HTML` hanya boleh untuk potongan yang sudah dibersihkan dan dicatat alasannya di kode.
- FuncMap wajib: `rupiah`, `tanggal`, `tanggalWaktu`, `csrfField`, `selected`, `checked`, `poster`. Format Rupiah dan tanggal ditest dengan tabel contoh termasuk 150015.
- Menu admin menyembunyikan Simulator dan API Tester saat flag OFF. Menyembunyikan menu bukan pengganti guard route 403.
- Menu admin menampilkan BurstCalc saat flag kalkulator ON. Tombol apply dan restore hanya tampil saat flag apply ON, tetapi guard route tetap yang menentukan.
- Menu admin menampilkan Nodara saat flag Modul 11 ON, untuk admin, operator, dan viewer, dengan submenu Dashboard, Pelanggan, Perangkat, OLT dan ONU, Statis, Node, Event. Submenu Notifikasi, Backup Router, dan Lisensi hanya admin dan hanya saat flag-nya ON. Operator dan viewer hanya melihat menu Nodara dan logout. Tombol mentitik, assign, import, dan notifikasi tidak tampil untuk operator dan viewer, tombol ping, link ONU, dan reboot ONU hanya tampil untuk admin dan operator, guard route tetap yang menentukan.
- Kartu perangkat menampilkan resource, WAN, ping situs, dan status 3 kolektor per router dengan label basi dan belum terkonfigurasi yang berbeda. Daftar pelanggan monitoring menampilkan rate DL/UL, sebab offline, dan label kepastian. Detail ONU menampilkan grafik Rx 7 hari dari `onu_rx_samples`. Profil OLT selalu tampil dengan label terverifikasi atau belum terverifikasi. Banner DEMO tampil besar di semua halaman Modul 11 saat demo aktif.
- Status node selalu teks plus warna: `Hijau`, `Kuning`, `Kuning tua`, `Merah`, `Abu data basi`, ditambah angka eligible, online, offline, dan persen. Warna peta tidak pernah menjadi satu-satunya pembawa arti.
- Banner data basi menampilkan umur data dan error terakhir ter-mask. Peta dengan tiles mati menampilkan penanda di latar kosong dan pesan tiles tidak terjangkau, topologi dan daftar tetap bisa dipakai.
- JS Modul 11 hanya menggambar peta, pohon topologi, dan delta SSE dari snapshot server. Rumus status, denominator, suffix, dan kode tampil tidak diduplikasi di JS.
- Dashboard dan settings menampilkan label `ZeroTier remote: test, belum terverifikasi` saat flag ZeroTier ON. Label hilang hanya lewat perubahan dokumen sesudah spike lulus.
- Halaman admin wajib bisa dipakai dari HP lewat ZeroTier: tabel BurstCalc dan diff apply tidak boleh memaksa scroll horizontal untuk tombol konfirmasi.
- Halaman password captive menampilkan sekali dengan peringatan simpan, refresh tidak menampilkan lagi dan menampilkan pesan password sudah ditampilkan beserta kontak admin.
- JS hanya untuk polling status, countdown, konfirmasi aksi berbahaya, API tester, interaksi BurstCalc, dan peta serta SSE Modul 11. Rumus burst tidak diduplikasi di JS, JS mengirim input ke server dan menampilkan `CalcResult`. Salin snippet punya fallback manual untuk HTTP privat. Semua alur uang tetap jalan tanpa JS lewat refresh manual, kecuali polling.

### 15.2 Daftar view

| File template | Isi wajib |
|---|---|
| `public/portal.html` | Daftar paket hotspot aktif, harga, durasi, tombol beli |
| `public/voucher.html` | Username, password, countdown, poster order |
| `wifi/portal.html` | Brand RTRWNET, paket captive, syarat jika ada |
| `wifi/payment.html` | QR atau instruksi, nominal, countdown expire, status polling |
| `wifi/voucher.html` | Password sekali tampil, peringatan simpan |
| `customer/login.html` | Form login pelanggan |
| `customer/check.html` | Tagihan, `paid_until`, garansi, saldo |
| `customer/invoice.html` | Detail invoice, periode, payable, metode bayar |
| `customer/payment_status.html` | Status pembayaran, poster QR tetap, tombol sudah bayar |
| `customer/account.html` | Akun persisten, saldo, riwayat alokasi |
| `customer/qris_unique.html` | QRIS unik, QR tetap, poster, tempo |
| `admin/login.html` | Form login admin |
| `admin/dashboard.html` | Angka §12.8, peringatan payload QRIS, retry gagal, apply BurstCalc gagal, label ZeroTier test |
| `admin/customers.html` | Tabel dan form customer, kode tetap, saldo, garansi |
| `admin/packages.html` | Tabel dan form paket, panel rate BurstCalc, status tersimpan dan terverifikasi, tombol cek drift |
| `admin/routers.html` | Tabel dan form router, interface WAN, password API dan password backup tidak pernah ditampilkan kembali |
| `admin/invoices.html` | Tabel dan form invoice, filter status |
| `admin/vouchers.html` | Tabel voucher, filter source, revoke |
| `admin/wifi_sessions.html` | Session captive, MAC, IP, status |
| `admin/analytics.html` | Ringkasan dan form export CSV |
| `admin/reconciliation.html` | Papan rekonsiliasi umum dan batch |
| `admin/qris_reconciliation.html` | Antrean claim, unmatched, form catat unmatched |
| `admin/settings.html` | Toggle fitur termasuk subflag Modul 11, ambang Rx, daftar ping situs, status payload ter-mask, peringatan beda env, status baca-saja apply BurstCalc, ZeroTier, reboot ONU, backup router, dan lisensi |
| `admin/simulator.html` | Form Modul 6 dan 20 run |
| `admin/api_tester.html` | Form Modul 7 dan 20 run |
| `admin/burst.html` | Kalkulator, preset, snippet 7 tab, target, diff apply, journal ringkas |
| `admin/burst_journal.html` | Journal lengkap, detail field lama dan baru, tombol restore yang sah |
| `admin/nodara.html` | Dashboard Modul 11, peta Leaflet jalan dan satelit, topologi, banner data basi, node gangguan tertinggi |
| `admin/nodara_customers.html` | Daftar pelanggan monitoring, belum terpetakan, assign, mentitik |
| `admin/nodara_nodes.html` | Node OLT, PON, ODC, ODP, kode tampil, kapasitas port, perawatan |
| `admin/nodara_events.html` | Event log, filter jenis, node, dan waktu |
| `admin/nodara_notifications.html` | Kanal Telegram dan webhook, outbox, uji kirim, error ter-mask |
| `admin/nodara_devices.html` | Kartu perangkat per router, resource, WAN, grafik 80 hari, ping situs dan manual, status kolektor |
| `admin/nodara_customer.html` | Detail monitoring pelanggan, presence, rate, ONU, sebab offline, label dan catatan, tautan web ONU, WhatsApp admin saja |
| `admin/nodara_olts.html` | Daftar dan form perangkat OLT, profil dan label verifikasi, test, scan, deepscan, diag, community tidak ditampilkan kembali |
| `admin/nodara_onus.html` | Daftar ONU, filter status dan Rx, korelasi pelanggan |
| `admin/nodara_onu.html` | Detail ONU, grafik Rx 7 hari, link dan lepas pelanggan, reboot berflag |
| `admin/nodara_endpoints.html` | Klien IP statis, status ping atau queue, rate, mentitik |
| `admin/nodara_router_backups.html` | Backup konfigurasi RouterOS, jadwal, retensi, unduh, peringatan tanpa secret. Admin saja |
| `admin/nodara_license.html` | App ID, status dan aktivasi lisensi, kuota. Admin saja |
| `admin/users.html` | User admin, operator, dan viewer, role, aktif, reset password |
| `partials/nodara_status.html` | Badge status node teks plus angka, dipakai peta, topologi, dan daftar |
| `partials/burst_diff.html` | Diff per field nilai lama menuju nilai baru, dipakai modal apply dan restore |
| `partials/header.html` | Brand, navigasi sesuai peran |
| `partials/footer.html` | Nama brand dan tahun |
| `partials/admin_menu.html` | Menu admin, sembunyi saat flag OFF |
| `partials/qris_poster.html` | Poster §15.3 |
| `partials/flash.html` | Flash message sukses dan error |
| `partials/pagination.html` | Pagination tabel admin, 25 baris per halaman |

### 15.3 Layout poster QRIS

Poster adalah kartu vertikal lebar maksimum 420px:

1. Baris brand: logo `rnet.png` tinggi 40px, teks brand `R.NET WIFI`. Jika logo tidak ada, teks saja.
2. Teks `QRIS` besar, nama merchant dari payload, NMID ter-mask jika flag tampil.
3. QR code PNG dari `qr_data_uri`, ukuran tampil 280x280px, quiet zone putih cukup.
4. Nominal terkunci besar: `Rp150.015`.
5. Rincian kecil jika flag tampil: `Tagihan Rp150.000` dan `Kode unik 15`.
6. Instruksi 1 baris: `Scan dan bayar sesuai nominal, jangan diubah.`
7. Tanpa logo bank, tanpa meniru poster bank, tanpa hardcode NMID dan merchant.

Flag poster OFF berarti halaman menampilkan QR polos dan nominal teks, alur pembayaran tidak berubah.

---

## 16. Security & Reliability v1.0

| Area | Kontrak |
|---|---|
| Password admin dan pelanggan | bcrypt cost 12, hash format Go `$2a$`. Password admin minimal 12 karakter, password portal minimal 8 karakter. Login gagal menjawab pesan umum yang sama untuk username salah dan password salah. |
| Enkripsi password router, voucher, community SNMP, dan password backup router | AES-256-GCM, kunci `ENCRYPTION_KEY` base64 32 byte. Format simpan: `v1:` + base64 standar dari nonce 12 byte acak diikuti ciphertext dan tag. AAD tetap `billas-secret-v1`. Dekripsi format lain ditolak. |
| Session | Publik dan Tailscale HTTPS memakai cookie `billas_session` Secure. ZeroTier HTTP privat memakai `billas_session_zt` tanpa Secure. Keduanya HttpOnly, SameSite=Lax, Path=/, token 32 byte `crypto/rand` base64url, database hanya menyimpan SHA-256 hex token dan `ingress`. Session publik expire 24 jam, session ZeroTier maksimum 8 jam, rotate token dan CSRF setelah login. |
| CSRF | Token 32 byte per session, database menyimpan hash-nya, form field `_csrf`, fetch header `X-CSRF-Token`. Semua POST form wajib, perbandingan constant-time. Webhook, cron, dan listener dikecualikan karena signature dan token sendiri. |
| Rate limit | Tabel §16.1, jendela tetap, bucket di `rate_limits`. |
| Webhook | Raw body dulu, batas 256 KiB, signature constant-time, idempotency, amount mismatch tidak auto-lunas. |
| SSRF API tester | URL dari config + whitelist path, tanpa redirect, timeout, mask secret. |
| Apply BurstCalc | Admin session, CSRF, flag env, password ulang, ketik nama target, mutex per router, optimistic concurrency kanonik, read-back, journal, audit. Tidak ada create dan delete |
| Remote ZeroTier | Flag env default OFF, allowlist source /32, DNAT hanya dari `zt1`, admin-only per ingress, session terikat ingress, label test sampai spike lulus |
| Monitoring terpadu Nodara-NMS | REST dan API binary read-only user `nodara-read` tanpa policy write, dibatasi IP container, kredensial hanya env, polling dan walk gagal tidak mengubah status, operator dan viewer ditegakkan server |
| SNMP OLT dan ONU | Community baca dan tulis terenkripsi AES-256-GCM di database, tidak pernah tampil kembali, scan dan deepscan hanya ke OLT tersimpan dan terbatas OID serta waktu, reboot ONU berflag OFF dengan community tulis terpisah dan konfirmasi nama atau SN |
| Backup konfigurasi RouterOS | Berflag OFF, user `billas-backup` terpisah, export tanpa `show-sensitive`, folder 0700 file 0600, unduh admin-only teraudit, tidak ada route restore |
| Lisensi dan demo | Lisensi HMAC secret build distribusi, hanya menolak penambahan perangkat, tidak pernah mengunci data. Demo hanya non-produksi dan ditolak boot di production |
| Role operator dan viewer | Viewer hanya route baca Modul 11. Operator route baca Modul 11 ditambah ping, link dan lepas ONU, reboot ONU berflag. Billing, BurstCalc, settings, rekonsiliasi, export, backup router, dan lisensi menjawab 403 untuk keduanya. Session terikat ingress sama seperti admin |
| Ping dari router | Target divalidasi IP atau hostname, count dibatasi, dijalankan lewat API binary bukan shell, teraudit, rate limit. Target tidak pernah menjadi argumen sistem operasi |
| Titik dan wilayah | Koordinat pelanggan hanya tampil ke admin, operator, dan viewer yang login. Export hanya admin. Geocoder menerima koordinat dibulatkan 4 desimal, tanpa nama dan username. Nomor HP pelanggan tidak masuk snapshot dan hanya tampil di detail admin |
| Security header | Nilai persis §16.2. |
| IP klien | Di belakang cloudflared, `CF-Connecting-IP` hanya dipercaya jika request datang dari network container tunnel. Di belakang Tailscale Funnel §17.7, `X-Forwarded-For` hanya dipercaya jika request datang dari container atau host Tailscale. Di jalur ZeroTier tidak ada header forwarded yang dipercaya, IP klien adalah source IP TCP HP. Header forwarded dari internet langsung tidak dipercaya untuk rate limit dan log. |
| Secret di log | Payload QRIS, secret gateway, password router, password voucher, signature, token cron, password REST Nodara, community SNMP baca dan tulis, password backup router, payload dan tanda tangan lisensi, token Telegram, dan secret webhook notifikasi: tidak pernah dicetak. Masking di titik simpan untuk `simulator_runs` dan `api_tester_runs`. |
| Error ke pengguna | Pesan umum, detail hanya di log dengan request ID. Stack trace tidak ke browser. `APP_DEBUG=true` di production ditolak boot. |
| Timeout outbound | Gateway 15 detik, RouterOS dial 5 detik dan operasi 10 detik, REST Nodara dari env default 6 detik, telemetri dari env default 6 detik, SNMP per permintaan dari env default 5 detik dengan batas walk dan scan §12.11, FTP backup router dari env default 30 detik, geocode 5 detik, notifikasi 10 detik, API tester dari env. Tidak ada request yang bisa menggantung worker selamanya. |
| Retry | Backoff `RETRY_BACKOFF_BASE * 2^attempts` dengan jitter, batas `RETRY_MAX_ATTEMPTS`, status `dead` terlihat admin. |
| Backup | §11.5, drill restore wajib. |
| Batas RAM | `GOMEMLIMIT` di bawah batas container. Soft limit runtime, bukan pengganti batas container. |
| Update dependensi | `go.mod` dipin, update terjadwal, changelog driver SQLite dibaca sebelum naik versi. |

Reliability: panic di 1 handler tidak boleh menjatuhkan proses. Middleware recover mencatat panic dengan request ID dan menjawab 500. Panic di worker atau cron ditangkap per item, item gagal dicatat, loop lanjut. Proses yang mati sendiri di produksi adalah insiden.

### 16.1 Rate limit normatif

| Aksi | Batas | Bucket |
|---|---|---|
| Login admin | 5 per 15 menit | IP + username |
| Login pelanggan | 5 per 15 menit | IP + username |
| `POST /api/pay/create` | 10 per menit | IP |
| `POST /api/wifi/pay/create` | `WIFI_RATE_LIMIT_CREATE_PER_IP` per menit dan `WIFI_RATE_LIMIT_CREATE_PER_MAC` per menit | IP, MAC |
| Claim-paid | 5 per jam | Pelanggan |
| Simulator dispatch | 20 per menit | Admin |
| API tester send | `API_TESTER_RATE_LIMIT_PER_MIN` per menit | Admin |
| BurstCalc calc | 60 per menit | Admin + IP |
| BurstCalc apply dan restore | 10 per menit | Admin + IP |
| Password ulang apply salah | 5 per 15 menit | Admin + IP, sesudah itu apply dikunci sampai jendela lewat |
| Login dari ingress ZeroTier | Sama dengan login admin, bucket terpisah per ingress | IP ZeroTier + username |
| Geocode Modul 11 | 20 per menit dan maksimal 1 panggilan provider per detik global | Admin + IP |
| Poll-now dan uji notifikasi Modul 11 | 5 per menit | Admin + IP |
| Ping manual Modul 11 | 10 per menit | Admin atau operator + IP |
| Reboot ONU | 5 per jam | Admin atau operator + IP, dan 3 per jam per ONU |
| Test dan poll-now OLT | 5 per menit | Admin + IP |
| Scan OLT | 5 per jam | Admin + IP |
| Deepscan OLT | 2 per jam | Admin + IP |
| Diag OLT | 10 per jam | Admin + IP |
| Backup router manual dan unduh | Jalan 5 per jam, unduh 20 per jam | Admin + IP |
| Aktivasi lisensi | 5 per jam | Admin + IP |
| Import CSV Modul 11 | 5 per jam, maksimal 1 MiB dan 5.000 baris | Admin + IP |
| SSE Modul 11 | Maksimal 20 koneksi total, 5 per session | Session |
| Webhook provider | Tanpa rate limit aplikasi, batas body dan signature yang menjaga | Provider |

Rate limit yang terlampaui menjawab 429 dan `Retry-After` detik sampai jendela berikutnya. Login sukses menghapus bucket login username itu.

### 16.2 Security header normatif

```text
Content-Security-Policy: default-src 'self'; img-src 'self' data: https://tile.openstreetmap.org https://server.arcgisonline.com; style-src 'self'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: same-origin
Permissions-Policy: camera=(), microphone=(), geolocation=()
Strict-Transport-Security: max-age=31536000; includeSubDomains
```

HSTS hanya dikirim pada ingress publik dan Tailscale HTTPS. Response ZeroTier HTTP tidak mengirim HSTS. QR data URI membutuhkan `img-src data:`, itu alasan satu-satunya `data:` diizinkan. Dua host tiles Modul 11 adalah satu-satunya host eksternal yang diizinkan CSP, dan hanya untuk gambar: tidak ada script, style, atau connect ke host tiles. Mengganti provider tiles berarti mengubah env URL dan baris CSP ini lewat perubahan dokumen yang sama. Melonggarkan CSP wajib lewat perubahan dokumen.

### 16.3 Format token captive

`session_token` = `base64url(payload) + "." + base64url(signature)` tanpa padding. Payload JSON: `{"router_id":1,"ssid":"RTRWNET","mac":"AA:BB:CC:DD:EE:FF","ip":"10.0.0.2","exp":1766000000,"nonce":"<16 hex>"}`. Signature HMAC-SHA256 memakai `SESSION_SECRET`. Verifikasi: pisah token, hitung ulang signature, bandingkan constant-time, cek `exp`, cek baris `captive_portal_sessions` dengan hash token masih pending atau ordered, cek SSID di `WIFI_ALLOWED_SSIDS`.

### 16.4 Rotasi secret

- `ENCRYPTION_KEY`: rotasi berarti dekripsi semua password router dan voucher aktif dengan kunci lama, enkripsi ulang kunci baru, dalam 1 transaksi, lalu ganti env. Subcommand rotasi tidak ada di v1.0, prosedur manual ini wajib diuji di staging sebelum dilakukan di produksi.
- `SESSION_SECRET`: menggantinya membatalkan session token captive yang belum dipakai. Session login tidak terpengaruh karena tokennya acak dan tersimpan hash.
- `CRON_TOKEN`: ganti env dan RouterOS Scheduler dalam jendela yang sama.
- `NODARA_REST_PASS`: ganti password user `nodara-read` di RouterOS dan env dalam jendela yang sama, lalu `billas nodara-poll-once`. Selama beda, polling gagal dan status tampil basi, bukan semua offline.
- `TELEGRAM_BOT_TOKEN` dan `NODARA_WEBHOOK_SECRET`: ganti di provider dan env, uji kirim 1 kali dari halaman notifikasi, catat audit.
- Community SNMP: ganti di OLT, lalu isi ulang field community di form OLT. Selama beda, walk gagal dan ONU tampil basi, bukan offline. Community tulis diganti dengan cara yang sama dan reboot ONU diuji 1 kali di ONU non-kritis.
- Password `billas-backup`: ganti di RouterOS dan form router dalam jendela yang sama, lalu jalankan 1 backup manual dan verifikasi file terunduh. Backup terjadwal yang gagal karena password beda tercatat event, bukan diam.
- `ENCRYPTION_KEY` rotasi juga wajib mengenkripsi ulang community SNMP dan password backup router, bukan hanya password router dan voucher.
- Secret gateway: ganti di dashboard provider dan env, uji sandbox atau transaksi kecil, catat audit manual di README operasional.

---

## 17. Docker, Compose, MikroTik RouterOS Remote-Image Multi-Arch dan Fallback Tar, Tailscale Funnel Testing, Remote ZeroTier Test, Scratch, Cloudflared v1.0

### 17.1 Dockerfile app

```dockerfile
FROM --platform=$BUILDPLATFORM golang:<versi-dipin>-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/billas ./cmd/billas

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/billas /billas
USER 1000:1000
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
    CMD ["/billas", "healthcheck"]
ENTRYPOINT ["/billas"]
CMD ["serve"]
```

Varian debug `Dockerfile.alpine`: Stage build memakai `--platform=$BUILDPLATFORM` supaya compiler Go jalan native di mesin CI dan cross-compile lewat `TARGETOS` dan `TARGETARCH`, bukan emulasi QEMU untuk seluruh toolchain. Binary hasil tetap per arsitektur target. tahap build sama, runtime Alpine, binary sama, untuk shell dan alat debug. Tag wajib berakhiran `-alpine`.

Build multi-arch satu tag, wajib mematikan provenance dan SBOM:

```bash
# Image produksi scratch
docker buildx build -f docker/Dockerfile --platform linux/amd64,linux/arm64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0 --push .

# Varian debug Alpine multi-arch, command kedua, tag terpisah
docker buildx build -f docker/Dockerfile.alpine --platform linux/amd64,linux/arm64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0-alpine --push .
```

`--provenance=false --sbom=false` bukan pilihan gaya: buildx modern menyisipkan manifest attestation ke image index, dan parser container RouterOS dikenal gagal membaca image yang memuatnya. Setiap tag wajib diverifikasi `docker buildx imagetools inspect` sebelum distribusi: berisi tepat 2 manifest platform `linux/amd64` dan `linux/arm64`, tidak lebih.

Mapping istilah arsitektur wajib diingat tiap menulis perintah deploy: buildx dan GHCR menyebut `amd64`, RouterOS menyebut `x86_64`, untuk arsitektur yang sama. `linux/arm64` di buildx sama dengan `arch=arm64` di RouterOS.

### 17.2 Compose

```yaml
services:
  billas:
    image: ghcr.io/<org>/billas-go:v1.0.0
    container_name: billas
    restart: unless-stopped
    env_file: .env
    expose: ["8080"]
    volumes:
      - billas-data:/data
    networks: [billas-net]
    healthcheck:
      test: ["CMD", "/billas", "healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3

  billas-cloudflared:
    image: cloudflare/cloudflared:latest
    container_name: billas-cloudflared
    restart: unless-stopped
    command: tunnel --no-autoupdate run
    environment:
      - TUNNEL_TOKEN=${CLOUDFLARE_TUNNEL_TOKEN}
    depends_on: [billas]
    networks: [billas-net]

volumes: { billas-data: {} }
networks: { billas-net: { driver: bridge } }
```

Log ke stdout, tidak ada volume log. Nama service `billas` hanya berlaku di jaringan Compose. Deploy di MikroTik mengikuti §17.6, tunnel mengarah ke IP veth container, bukan nama service. BurstCalc tidak menambah service Compose. Remote ZeroTier §17.8 tidak menambah service Compose dan tidak jalan di topologi Compose v1.0, karena `zt1` adalah interface host RouterOS.

### 17.3 Urutan deploy pertama

1. Siapkan `.env` dari `.env.example`, isi secret, `APP_URL`, gateway sandbox lebih dulu.
2. Tarik image app dan cloudflared, buat volume `billas-data`, pastikan UID 1000 bisa menulis.
3. Jalankan `billas migrate`, lalu `billas admin-create`.
4. Nyalakan app, cek `/health` dan `/ready`.
5. Nyalakan cloudflared, cek hostname publik membuka portal.
6. Buat router, paket, customer uji. Uji webhook sandbox 1 provider.
7. Isi payload QRIS, `billas qris-inspect`, assign kode tetap, scan QR uji.
8. Pasang RouterOS Scheduler cron, cek ringkasan cron jalan.
9. Ganti gateway ke production 1 provider, transaksi nominal kecil nyata, baru provider berikutnya.
10. Pastikan `FEATURE_BURSTCALC_APPLY=false` dan `FEATURE_ZEROTIER_REMOTE=false` pada rilis pertama. Keduanya dinyalakan terpisah sesudah billing stabil, apply sesudah spike target non-produksi, ZeroTier sesudah spike §17.8.6.

### 17.4 Rebuild dan update

Fitur dan template masuk binary, jadi setiap perubahan adalah rebuild image. Langkahnya: commit, CI build multi-arch, tag semver baru, backup database, deploy image baru, jalankan `billas migrate` jika ada migrasi skema, restart, cek `/ready`. Rollback versi ada di §23.3.

### 17.5 Lingkungan uji

`docker-compose.test.yml` menjalankan app dengan database uji terpisah, port lokal beda, `WORKER_ENABLED=false` untuk test HTTP murni atau worker nyala untuk test antrean, gateway sandbox, dan MikroTik lab. Remote testing memakai Tailscale Funnel §17.7 supaya `APP_URL` dan URL webhook sandbox tidak berubah tiap restart. Lingkungan uji tidak pernah menyentuh database produksi, tidak pernah push ke router produksi, tidak pernah menerima webhook produksi. Ini pagar, bukan saran.

### 17.6 Deploy di MikroTik RouterOS sendiri (arm64 dan amd64)

Billas v1.0 resmi bisa di-deploy langsung di MikroTik yang sama dengan router yang dikelolanya. Satu-satunya jalur deploy di MikroTik adalah container manual lewat menu `/container`, bukan Docker Compose dan bukan YAML app. Sejak dokumen 1.3, jalur utamanya adalah `remote-image` dari satu tag multi-arch GHCR dengan `arch=arm64` atau `arch=x86_64` sesuai perangkat; file tar per arsitektur diturunkan menjadi fallback untuk router tanpa akses registry dan untuk audit artefak offline. Kedua jalur memakai mekanisme `/container` yang sama. **YAML app tetap diurungkan untuk v1.0**: tidak ada file `mikrotik-app.yaml`, tidak ada contoh uji, tidak ada jalur alternatif yang harus dirawat. Alasannya tetap deterministik: IP container tetap, firewall jelas, secret tidak masuk file distribusi, dan deploy tetap bisa jalan saat registry tidak terjangkau lewat jalur tar. YAML app hanya boleh ditinjau ulang jika kelak dirancang versi yang lebih komplit, sebagai keputusan dan dokumen terpisah, bukan tambalan v1.0.

#### 17.6.1 Matriks target resmi

| Target | `architecture-name` RouterOS | `arch=` remote-image | Image di tag multi-arch | Tar fallback | Status |
|---|---|---|---|---|---|
| RB5009, CCR2004, CCR2116, CCR2216, hAP ax3 | `arm64` | `arch=arm64` | `linux/arm64` | `billas-v1.0.0-linux-arm64.tar` | Resmi |
| CHR dan RouterOS x86_64 | `x86_64` | `arch=x86_64` | `linux/amd64` | `billas-v1.0.0-linux-amd64.tar` | Resmi |
| ARM 32-bit, termasuk CPU EN7562CT | `arm` | Tidak ada | `linux/arm/v7` atau `linux/arm/v5` | Tidak dibuat | Tidak didukung v1.0 |
| MIPS, PPC, TILE | Lainnya | Tidak ada | Tidak ada | Tidak ada | Tidak bisa container |

Kode Go tetap 1 codebase dan image produksi tetap 1 tag multi-arch; perangkat memilih varian lewat `arch=`. Yang spesifik arsitektur hanya manifest di dalam tag, file tar fallback, dan smoke test. Tar arm64 tidak jalan di CHR, tar amd64 tidak jalan di RB5009, `arch=x86_64` di RB5009 salah, `arch=arm64` di CHR salah, dan mengganti nama file tidak mengubah arsitekturnya.

Syarat perangkat normatif:

- RouterOS 7.23 atau lebih baru, rekomendasi 7.24 atau lebih baru, paket `container` terpasang, device-mode `container=yes`. Syarat 7.23 otomatis memenuhi 7.18.2, versi yang memperkenalkan registry langsung di `remote-image` dan memperbaiki pemilihan `arch` multi-arch.
- RAM minimal 1 GB untuk arm64, CHR rekomendasi 2 GB. Target total 2 container tetap Bab 0, batas per container di §17.6.5.
- Storage eksternal ext4 atau btrfs, ruang bebas minimal 2 GB, rekomendasi 8 GB atau lebih. Disk rekomendasi 100 MB/s sequential dan 10K random IOPS. `root-dir`, `tmpdir`, mount `/data`, dan file tar semuanya di disk eksternal, bukan NAND internal.
- DNS container wajib ada, dari `/ip/dns` atau parameter `dns=` container. Tanpa DNS container bisa gagal start.
- Jam router wajib sinkron NTP. Webhook, session, invoice, dan isolir semuanya sensitif waktu.
- Hanya image Billas hasil CI sendiri dan image resmi `cloudflare/cloudflared` yang boleh jalan di produksi, ditambah image resmi `tailscale/tailscale` khusus node testing §17.7 yang dimatikan saat tidak dipakai. Tidak ada image BurstCalc dan tidak ada image ZeroTier. Container yang kompromi di RouterOS berarti router ikut kompromi, jadi image pihak ketiga lain dilarang di router produksi yang sama.

Cek target sebelum deploy:

```routeros
/system/resource/print
/system/package/print where name=container
/system/device-mode/print
/disk/print
/ip/dns/print
/system/ntp/client/print
```

Jika device-mode masih `container=no`, aktifkan dengan akses fisik:

```routeros
/system/device-mode/update container=yes
```

Dalam 5 menit konfirmasi dengan tombol reset atau mode, atau cold power-cycle. Di CHR, stop lalu start VM. Reboot lunak biasa membatalkan perubahan. Setelah konfirmasi router reboot sendiri.

#### 17.6.2 Build, push multi-arch, dan artifact fallback

CI wajib menghasilkan 1 tag multi-arch Billas, memverifikasi manifest-nya, lalu membuat 2 tar fallback Billas dan memverifikasi 2 tar cloudflared pada setiap rilis:

```bash
# 1. Push tag multi-arch produksi, jalur utama remote-image
docker buildx build -f docker/Dockerfile --platform linux/amd64,linux/arm64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0 --push .

# Varian debug Alpine multi-arch, command kedua
docker buildx build -f docker/Dockerfile.alpine --platform linux/amd64,linux/arm64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0-alpine --push .

# 2. Verifikasi manifest: tepat 2 manifest platform, tanpa attestation
docker buildx imagetools inspect ghcr.io/<org>/billas-go:v1.0.0

# 3. Tar fallback per arsitektur, untuk router offline dan audit
docker buildx build -f docker/Dockerfile --platform linux/arm64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0 \
  --output type=docker,dest=billas-v1.0.0-linux-arm64.tar .

docker buildx build -f docker/Dockerfile --platform linux/amd64 \
  --provenance=false --sbom=false \
  -t ghcr.io/<org>/billas-go:v1.0.0 \
  --output type=docker,dest=billas-v1.0.0-linux-amd64.tar .

docker pull --platform linux/arm64 cloudflare/cloudflared:<versi-dipin>
docker save cloudflare/cloudflared:<versi-dipin> -o cloudflared-<versi>-linux-arm64.tar

docker pull --platform linux/amd64 cloudflare/cloudflared:<versi-dipin>
docker save cloudflare/cloudflared:<versi-dipin> -o cloudflared-<versi>-linux-amd64.tar

sha256sum billas-v1.0.0-linux-*.tar cloudflared-*-linux-*.tar > SHA256SUMS
```

Aturan artifact:

- Nama file tar wajib memuat versi dan arsitektur. Tag `latest` dilarang untuk produksi. Tag semver dianggap immutable: tag yang sudah dipush tidak pernah digeser ke image lain, supaya `remote-image` per tag tetap deterministik. Pin mutlak dengan digest `@sha256:` hanya boleh dipakai bila asumsi §3.3 membuktikan `remote-image` RouterOS menerimanya.
- Checksum SHA256 diverifikasi sebelum upload tar ke router. File yang checksum-nya beda tidak di-deploy.
- Jalur utama deploy RouterOS adalah `remote-image` dari tag multi-arch, dengan syarat manifest berisi tepat `linux/arm64` dan `linux/amd64` (diverifikasi `imagetools inspect`) dan pull terbukti memilih arsitektur benar di kedua target pada spike. Target yang gagal pull atau salah pilih arsitektur memakai tar fallback untuk dirinya sendiri; kegagalan di 1 target tidak menurunkan target lain ke jalur tar.
- Router wajib punya DNS, internet ke `ghcr.io`, dan RAM bebas cukup saat pull. Router produksi yang sengaja tidak diberi akses internet ke registry memakai tar fallback, dan itu keputusan jaringan yang sah, bukan kegagalan deploy.
- Repo image private memakai login PAT `read:packages` di `/container/config`; sintaks parameter loginnya diverifikasi di spike per versi RouterOS.
- Konversi archive dengan Skopeo hanya boleh memilih platform yang memang ada di image sumber. Skopeo tidak mengubah binary amd64 menjadi arm64.

#### 17.6.3 Topologi jaringan normatif

Contoh normatif memakai subnet container `172.18.0.0/24`. Subnet ini wajib diganti jika tabrakan dengan LAN, PPPoE pool, VPN, atau ZeroTier yang sudah ada.

| Peran | Interface | IP |
|---|---|---|
| Gateway RouterOS | `bridge-containers` | `172.18.0.1/24` |
| Container Billas | `veth-billas` | `172.18.0.2/24` |
| Container cloudflared | `veth-cloudflared` | `172.18.0.3/24` |

Alur trafik yang diizinkan:

| Dari | Ke | Tujuan |
|---|---|---|
| cloudflared `172.18.0.3` | Billas `172.18.0.2:8080` | Tunnel publik, target di dashboard Cloudflare `http://172.18.0.2:8080` |
| Billas `172.18.0.2` | Internet lewat NAT | Gateway pembayaran, DNS, HTTPS |
| Billas `172.18.0.2` | RouterOS `172.18.0.1:8728` atau `8729` | MikroTik API router yang sama |
| Billas `172.18.0.2` | RouterOS `172.18.0.1:443` atau `80` | REST read-only Modul 11, user `nodara-read`, service dibatasi IP container |
| Billas `172.18.0.2` | OLT terdaftar `:<161/udp>` | SNMP Modul 11, hanya IP OLT yang didaftarkan admin, rule spesifik per OLT §17.6.4 |
| Billas `172.18.0.2` | RouterOS `172.18.0.1:21` dan data pasif | FTP backup konfigurasi RouterOS, hanya jika `FEATURE_ROUTER_BACKUP=true` |
| RouterOS Scheduler | Billas `172.18.0.2:8080/internal/cron/run` | Cron internal, tidak lewat tunnel publik |
| Admin LAN tertentu | Billas `172.18.0.2:8080` | Opsional, hanya subnet admin, tanpa dst-nat publik |

Yang dilarang: WAN langsung ke container, container ke LAN selain API dan REST RouterOS ke gateway bridge, SNMP ke IP OLT yang terdaftar, dan FTP backup ke router yang di-backup, dan dst-nat publik ke port 8080. Akses publik hanya lewat tunnel. Captive portal SSID RTRWNET memakai alamat lokal billing yang diizinkan di walled-garden hotspot, karena klien captive belum tentu bisa mencapai hostname publik sebelum login. `APP_URL` tetap hostname publik untuk webhook dan tautan pembayaran.

User API khusus wajib dibuat, tidak memakai user admin router:

Sebelum mengubah service dan user apa pun, audit keadaan yang sudah ada. Perintah `set` di bawah tidak boleh menimpa pembatasan klien API lain yang sudah jalan:

```routeros
/ip/service/print detail
/user/print detail
/user/group/print detail
/certificate/print detail
/ip/firewall/nat/print
/ip/firewall/filter/print
/ipv6/firewall/filter/print
```

Jika `/ip/service` api sudah punya `address=` berisi klien lain, tambahkan `172.18.0.2/32` ke daftar itu, jangan menggantinya dengan 1 alamat. Jika api-ssl yang dipakai, yang dibatasi adalah api-ssl dan fingerprint sertifikatnya dicatat ke `routers.tls_cert_fingerprint_sha256`. Jika tidak ada klien API lain, contoh di bawah berlaku apa adanya.

```routeros
/user/group/add name=billas-api policy=api,read,write
/user/add name=billing-api group=billas-api address=172.18.0.2/32 password="<password-kuat>"
/ip/service/set api address=172.18.0.2/32
```

Jika API dipakai juga dari alamat lain, alamat itu ditambahkan eksplisit. API plain 8728 hanya boleh dari subnet container terisolasi ini. Jika sertifikat api-ssl valid tersedia, pakai 8729 dan `MIKROTIK_TLS=true`.

User REST Modul 11 terpisah dan read-only. Aktifkan hanya service yang dipakai, `www-ssl` jika sertifikat tersedia, `www` hanya di subnet container terisolasi ini dan hanya dari IP container:

```routeros
/user/group/add name=nodara-read policy=read,api,rest-api,test
/user/add name=nodara-read group=nodara-read address=172.18.0.2/32 password="<password-kuat-berbeda>"
/ip/service/set www-ssl address=172.18.0.2/32
# atau, hanya jika www-ssl tidak tersedia di subnet container terisolasi:
/ip/service/set www address=172.18.0.2/32
```

Audit dulu seperti API binary: jika `www` atau `www-ssl` sudah punya `address=` berisi klien lain, tambahkan `172.18.0.2/32`, jangan menimpa. Jika WebFig dipakai admin dari LAN, membatasi `www` ke IP container akan memutus WebFig LAN, jadi pakai `www-ssl` untuk Nodara dan biarkan `www` untuk WebFig, atau sebaliknya, yang penting service REST Nodara terbatas IP container. Policy group tidak boleh berisi `write`, `policy`, `reboot`, `ftp`, `ssh`, `telnet`, `winbox`, dan `sensitive`. Policy `test` hanya untuk ping dari router oleh kolektor telemetri dan endpoint statis, dan wajib dibuktikan di spike: login API binary `nodara-read` menjalankan ping 1 kali ke gateway berhasil, sedangkan perintah set apa pun ditolak. Jika `test` terbukti memberi kuasa lebih dari ping di versi RouterOS target, policy itu dicabut dan `FEATURE_MONITORING_PING=false`. Bukti read-only wajib diuji: login `nodara-read` membaca `/rest/ppp/active` berhasil, dan percobaan `POST` atau `PATCH` ke REST ditolak RouterOS. Password user ini berbeda dari `billing-api` dan hanya masuk env `NODARA_REST_PASS`, dipakai bersama REST presence dan API binary telemetri supaya tidak ada kredensial monitoring kedua.

User backup RouterOS hanya dibuat jika `FEATURE_ROUTER_BACKUP=true`:

```routeros
/user/group/add name=billas-backup policy=api,read,write,ftp
/user/add name=billas-backup group=billas-backup address=172.18.0.2/32 password="<password-kuat-ketiga>"
/ip/service/set ftp address=172.18.0.2/32
```

Service `ftp` yang sudah dipakai klien lain diaudit dulu seperti service lain, alamat container ditambahkan bukan menimpa. Password user ini diisi admin di form router dan tersimpan terenkripsi di `routers.backup_password_encrypted`, tidak masuk env dan tidak dipakai kolektor mana pun.

#### 17.6.4 Persiapan jaringan RouterOS

Contoh berikut memakai nama disk `disk1`. Ganti dengan slot nyata dari `/disk/print`, misalnya `usb1` atau `nvme1`. Format disk hanya untuk disk baru atau disk yang memang boleh dihapus, format ext4 lewat menu `/disk`, lalu verifikasi disk ter-mount sebelum lanjut.

```routeros
# registry-url adalah default untuk remote-image tanpa host, dipakai cloudflare/cloudflared dari Docker Hub.
# Image Billas memakai host eksplisit di remote-image: ghcr.io/<org>/billas-go:v1.0.0,
# fitur RouterOS 7.18.2+ yang otomatis terpenuhi oleh syarat RouterOS 7.23 §17.6.
# Repo image GHCR private: login PAT read:packages di /container/config, sintaks diverifikasi spike.
/container/config/set registry-url=https://registry-1.docker.io \
  tmpdir=disk1/billas/tmp layer-dir=disk1/billas/layers

/interface/bridge/add name=bridge-containers comment="Billas containers"
/interface/veth/add name=veth-billas address=172.18.0.2/24 gateway=172.18.0.1
/interface/veth/add name=veth-cloudflared address=172.18.0.3/24 gateway=172.18.0.1
/interface/bridge/port/add bridge=bridge-containers interface=veth-billas
/interface/bridge/port/add bridge=bridge-containers interface=veth-cloudflared
/ip/address/add address=172.18.0.1/24 interface=bridge-containers

/ip/firewall/nat/add chain=srcnat action=masquerade \
  src-address=172.18.0.0/24 out-interface-list=WAN comment="Billas container NAT"

/ip/firewall/filter/add chain=input action=accept connection-state=established,related \
  src-address=172.18.0.0/24 comment="Billas container established related"
/ip/firewall/filter/add chain=input action=accept protocol=tcp \
  src-address=172.18.0.2 dst-address=172.18.0.1 dst-port=8728 \
  comment="Billas to RouterOS API"
/ip/firewall/filter/add chain=input action=accept protocol=tcp \
  src-address=172.18.0.2 dst-address=172.18.0.1 dst-port=443 \
  comment="Billas to RouterOS REST Modul 11"
/ip/firewall/filter/add chain=forward action=accept protocol=udp \
  src-address=172.18.0.2 dst-address=<IP-OLT> dst-port=161 \
  comment="Billas to OLT SNMP, 1 rule per OLT terdaftar"
# Hanya jika FEATURE_ROUTER_BACKUP=true, data pasif FTP kembali lewat established,related di atas:
/ip/firewall/filter/add chain=input action=accept protocol=tcp \
  src-address=172.18.0.2 dst-address=172.18.0.1 dst-port=21 \
  comment="Billas to RouterOS FTP backup"
/ip/firewall/filter/add chain=input action=drop \
  src-address=172.18.0.0/24 comment="Drop container to router services"
/ip/firewall/filter/add chain=forward action=drop \
  src-address=172.18.0.0/24 dst-address=192.168.0.0/16 \
  comment="Drop container to LAN"
/ip/firewall/filter/add chain=forward action=drop \
  src-address=172.18.0.0/24 dst-address=10.0.0.0/8 \
  comment="Drop container to private LAN"
/ip/firewall/filter/add chain=forward action=drop \
  src-address=172.18.0.0/24 dst-address=172.16.0.0/12 \
  comment="Drop container to private LAN"
```

Urutan firewall wajib diperiksa terhadap rule yang sudah ada. Rule `fasttrack-connection` yang sudah ada wajib diperiksa: trafik container dan trafik DNAT ZeroTier §17.8 tidak boleh ter-fasttrack melewati filter yang dirancang, dan jika fasttrack menangkapnya, rule pengecualian untuk subnet container dan port 8081 dipasang sebelum fasttrack. IPv6 tidak dipakai container v1.0, tetapi rule IPv6 yang sudah ada tidak boleh membuka jalan ke container atau WebFig yang tidak direncanakan, jadi hasil audit IPv6 dicatat walaupun tidak diubah. Rule accept API, REST, SNMP per OLT, dan FTP backup harus sebelum drop container ke router dan drop container ke LAN. Rule SNMP dibuat 1 per IP OLT yang benar-benar didaftarkan admin dan dihapus saat OLT itu dihapus, bukan accept UDP 161 ke seluruh LAN. Drop container ke LAN tidak boleh memutus trafik PPPoE, hotspot, dan manajemen yang sudah jalan. `out-interface-list=WAN` diganti interface WAN nyata jika interface list WAN tidak ada. Rule forward container ke internet mengikuti kebijakan forward yang sudah ada, tidak membuka forward baru untuk LAN.

#### 17.6.5 Env, mount, dan membuat container

Env dimasukkan per key lewat `/container/envs`, bukan 1 string koma, supaya nilai berisi koma atau tanda kutip tidak rusak. Daftar key lengkap Bab 10. Nilai khusus MikroTik yang wajib benar:

```routeros
/container/envs/add list=BILLAS_ENV key=APP_ENV value="production"
/container/envs/add list=BILLAS_ENV key=APP_URL value="https://billing.example.id"
/container/envs/add list=BILLAS_ENV key=TZ value="Asia/Jakarta"
/container/envs/add list=BILLAS_ENV key=DB_PATH value="/data/billas.db"
/container/envs/add list=BILLAS_ENV key=APP_LISTEN_PORT value="8080"
/container/envs/add list=BILLAS_ENV key=AUTO_MIGRATE value="1"
/container/envs/add list=BILLAS_ENV key=MIKROTIK_HOST value="172.18.0.1"
/container/envs/add list=BILLAS_ENV key=MIKROTIK_PORT value="8728"
/container/envs/add list=BILLAS_ENV key=MIKROTIK_USER value="billing-api"
/container/envs/add list=BILLAS_ENV key=MIKROTIK_TLS value="false"
/container/envs/add list=BILLAS_ENV key=GOMEMLIMIT value="96MiB"
/container/envs/add list=BILLAS_ENV key=GOGC value="50"
/container/envs/add list=BILLAS_ENV key=FEATURE_NODARA value="true"
/container/envs/add list=BILLAS_ENV key=NODARA_REST_SCHEME value="https"
/container/envs/add list=BILLAS_ENV key=NODARA_REST_PORT value="443"
/container/envs/add list=BILLAS_ENV key=NODARA_REST_USER value="nodara-read"
/container/envs/add list=BILLAS_ENV key=FEATURE_TELEMETRY value="true"
/container/envs/add list=BILLAS_ENV key=FEATURE_OLT_SNMP value="true"
/container/envs/add list=BILLAS_ENV key=FEATURE_STATIC_ENDPOINTS value="true"
/container/envs/add list=BILLAS_ENV key=FEATURE_MONITORING_PING value="true"
/container/envs/add list=BILLAS_ENV key=FEATURE_ONU_REBOOT value="false"
/container/envs/add list=BILLAS_ENV key=FEATURE_ROUTER_BACKUP value="false"
/container/envs/add list=BILLAS_ENV key=FEATURE_LICENSE value="false"
/container/envs/add list=BILLAS_ENV key=MONITORING_DEMO value="false"
```

Secret Bab 10, termasuk `ENCRYPTION_KEY`, `SESSION_SECRET`, `CRON_TOKEN`, kredensial gateway, payload QRIS, `MIKROTIK_PASS`, `NODARA_REST_PASS`, `TELEGRAM_BOT_TOKEN`, dan `NODARA_WEBHOOK_SECRET`, dimasukkan dengan pola yang sama dari terminal admin. Secret tidak ditulis di dokumen, repo, atau script `.rsc` yang dibagikan. Export konfigurasi router yang berisi env list diperlakukan sebagai file secret.

Mount data dan env cloudflared:

```routeros
/container/mounts/add list=BILLAS_DATA src=disk1/billas/data dst=/data
/container/envs/add list=BILLAS_TUNNEL_ENV key=TUNNEL_TOKEN value="<token-tunnel>"
```

Buat container lewat jalur A atau jalur B. Keduanya menghasilkan container yang identik; bedanya hanya sumber image.

**Jalur A — remote-image multi-arch (utama).** Tarik langsung dari registry tanpa upload manual. Contoh arm64 (RB5009 dan kerabatnya); untuk CHR cukup ganti `arch=arm64` menjadi `arch=x86_64`, tag dan parameter lain sama persis. Nilai `arch=` mengikuti `architecture-name` perangkat, bukan istilah buildx:

```routeros
/container/add name=billas \
  remote-image=ghcr.io/<org>/billas-go:v1.0.0 arch=arm64 \
  interface=veth-billas root-dir=disk1/billas/root-billas-v1.0.0 \
  envlist=BILLAS_ENV mountlists=BILLAS_DATA \
  dns=1.1.1.1,8.8.8.8 hostname=billas user=1000:1000 \
  logging=yes start-on-boot=yes \
  restart-policy=on-failure restart-interval=10s restart-max-count=5 \
  memory-high=134217728 memory-max=201326592 \
  healthcheck-cmd="/billas healthcheck" \
  healthcheck-interval=00:00:30 healthcheck-timeout=00:00:05 \
  healthcheck-retries=3 healthcheck-start-period=00:00:30

/container/add name=billas-cloudflared \
  remote-image=cloudflare/cloudflared:<versi-dipin> arch=arm64 \
  interface=veth-cloudflared root-dir=disk1/billas/root-cloudflared \
  envlist=BILLAS_TUNNEL_ENV \
  dns=1.1.1.1,8.8.8.8 hostname=billas-cloudflared \
  cmd="tunnel --no-autoupdate run" \
  logging=yes start-on-boot=yes \
  restart-policy=on-failure restart-interval=10s restart-max-count=5 \
  memory-high=50331648 memory-max=100663296
```

Catatan jalur A: `remote-image` pull memakan RAM bebas besar saat proses tarik, sesuai manual MikroTik; di router dengan RAM ketat atau tanpa internet ke registry, pakai jalur B. Repo image private memakai login PAT `read:packages` di `/container/config`. Versi RouterOS sebelum 7.18.2 hanya mengenali 1 registry di `registry-url`, sehingga image GHCR dan image Docker Hub cloudflared harus ditarik bergantian dengan mengganti `registry-url`; syarat RouterOS 7.23 §17.6 menutup kasus ini.

**Jalur B — file tar fallback (offline dan audit).** Upload tar arsitektur yang benar ke `disk1/billas/images/`, lalu buat container. Contoh arm64, untuk CHR ganti nama tar menjadi `linux-amd64`:

```routeros
/container/add name=billas \
  file=disk1/billas/images/billas-v1.0.0-linux-arm64.tar \
  interface=veth-billas root-dir=disk1/billas/root-billas-v1.0.0 \
  envlist=BILLAS_ENV mountlists=BILLAS_DATA \
  dns=1.1.1.1,8.8.8.8 hostname=billas user=1000:1000 \
  logging=yes start-on-boot=yes \
  restart-policy=on-failure restart-interval=10s restart-max-count=5 \
  memory-high=134217728 memory-max=201326592 \
  healthcheck-cmd="/billas healthcheck" \
  healthcheck-interval=00:00:30 healthcheck-timeout=00:00:05 \
  healthcheck-retries=3 healthcheck-start-period=00:00:30

/container/add name=billas-cloudflared \
  file=disk1/billas/images/cloudflared-<versi>-linux-arm64.tar \
  interface=veth-cloudflared root-dir=disk1/billas/root-cloudflared \
  envlist=BILLAS_TUNNEL_ENV \
  dns=1.1.1.1,8.8.8.8 hostname=billas-cloudflared \
  cmd="tunnel --no-autoupdate run" \
  logging=yes start-on-boot=yes \
  restart-policy=on-failure restart-interval=10s restart-max-count=5 \
  memory-high=50331648 memory-max=100663296
```

Batas RAM contoh: Billas `memory-high` 128 MiB dan `memory-max` 192 MiB, cloudflared 48 MiB dan 96 MiB. `GOMEMLIMIT=96MiB` berada di bawah batas Billas. Di CHR dengan RAM besar batas boleh dinaikkan, di arm64 1 GB batas ini tidak dinaikkan tanpa bukti `memory-current` dan beban routing aman.

Urutan start pertama:

1. Tunggu ekstraksi selesai, `/container/print` menunjukkan status stopped, bukan extracting atau error.
2. `/container/start billas`. `AUTO_MIGRATE=1` hanya untuk boot pertama ini.
3. Cek `/log/print` dan health container. Dari RouterOS fetch `http://172.18.0.2:8080/health` dan `/ready`.
4. Buat admin pertama lewat shell container tanpa shell Linux, karena image scratch tidak punya `/bin/sh`:

```routeros
/container/envs/add list=BILLAS_ENV key=BILLAS_ADMIN_PASSWORD value="<password-admin-kuat>"
/container/shell billas cmd="/billas admin-create --username admin --display-name Admin" no-sh
/container/envs/remove [find list=BILLAS_ENV key=BILLAS_ADMIN_PASSWORD]
```

5. Ubah `AUTO_MIGRATE` menjadi `0`, restart Billas 1 kali, cek `/ready` lagi. Migrasi berikutnya eksplisit lewat shell container yang sama dengan `cmd="/billas migrate"`.
6. Di dashboard Cloudflare, public hostname tunnel diarahkan ke `http://172.18.0.2:8080`, bukan nama service Compose.
7. `/container/start billas-cloudflared`, cek hostname publik, login admin, webhook sandbox, test koneksi MikroTik API, lalu `billas nodara-poll-once` dan cek banner Nodara hilang atau alasan belum terkonfigurasi benar. Jika OLT didaftarkan, lanjut `billas olt-poll-once` dan cek label profilnya. Backup router dan lisensi tetap OFF sampai dinyalakan sadar lewat env.
8. Pasang Scheduler cron internal dan healthcheck §17.6.7, lalu reboot router 1 kali di jendela aman untuk membuktikan `start-on-boot` dan urutan pulih.

Jika `/data` permission denied, penyebabnya ownership mount terhadap UID 1000. Perbaikannya mengubah ownership direktori data menjadi 1000:1000 dengan container utilitas sekali jalan, bukan menjalankan Billas permanen sebagai root. Smoke test arm64 dan amd64 wajib membuktikan mount writable dengan `user=1000:1000` sebelum rilis dinyatakan resmi untuk MikroTik.

#### 17.6.6 Update, rollback, dan backup di MikroTik

Update versi di MikroTik tidak memakai `latest` dan tidak memakai auto-update:

1. Backup dulu dari container berjalan: `/container/shell billas cmd="/billas backup" no-sh`.
2. Salin file backup keluar router. Backup yang hanya ada di disk yang sama bukan backup bencana.
3. Jalur A remote-image: pastikan tag versi baru sudah ada di GHCR dan lolos `imagetools inspect` §17.6.2. Jalur B tar: upload tar versi baru arsitektur yang sama, verifikasi checksum.
4. Stop dan remove container `billas` lama. Mount `BILLAS_DATA`, env list, veth, dan firewall tidak dihapus.
5. Add container baru dengan `root-dir` versi baru, misalnya `disk1/billas/root-billas-v1.0.1`, env dan mount yang sama. Jalur A memakai `remote-image=ghcr.io/<org>/billas-go:v1.0.1 arch=<sesuai target>`, jalur B memakai `file=` tar versi baru.
6. Jika changelog menyebut migrasi skema, jalankan migrate eksplisit, start, cek `/ready`, login admin, 1 transaksi uji.
7. Image tag lama di registry, tar versi lama, dan `root-dir` lama disimpan minimal 7 hari untuk rollback §23.3.

Rollback adalah remove container versi bermasalah, lalu add lagi image versi lama, lewat `remote-image` tag lama atau `file=` tar lama, dengan `root-dir` lama dan mount data yang sama. Jika migrasi skema tidak kompatibel mundur, restore backup sebelum update mengikuti §11.5 dan §23.3.

Export konfigurasi RouterOS berkala tetap wajib, tetapi file export berisi env secret dan token tunnel, jadi disimpan terenkripsi di luar router. Disk USB atau NVMe yang menampung database adalah titik gagal tunggal, monitor sisa ruang dan kesehatan disk, dan siapkan disk pengganti.

#### 17.6.7 Scheduler cron, healthcheck, dan troubleshooting

Cron di MikroTik yang sama memanggil IP internal container, bukan hostname publik:

```routeros
/system/scheduler/add name=billas-cron interval=1m \
  on-event="/tool fetch url=\"http://172.18.0.2:8080/internal/cron/run\" http-method=post http-header-field=\"X-Cron-Token: GANTI_TOKEN\" output=none"
```

Healthcheck native RouterOS 7.23 atau lebih baru memakai `healthcheck-cmd="/billas healthcheck"`. `stop-on-unhealthy` tetap `no` di v1.0, karena kombinasi stop dan restart policy harus dibuktikan tidak membuat loop. Scheduler penjaga boleh restart container yang health-nya gagal, dengan log, dan hanya diaktifkan setelah deploy stabil:

```routeros
/system/script/add name=billas-health-guard source=":do { /tool fetch url=\"http://172.18.0.2:8080/health\" output=none } on-error={ :log warning \"Billas health gagal, restart container\"; /container/restart billas }"
/system/scheduler/add name=billas-health-guard interval=1m on-event="/system/script/run billas-health-guard"
```

Jika restart berulang, matikan scheduler penjaga dan perbaiki penyebabnya. Restart loop bukan pemulihan.

| Gejala | Penyebab pertama yang dicek | Pemeriksaan |
|---|---|---|
| Container langsung stopped, log exec format | Arsitektur image salah: `arch=` atau tar tidak cocok target | `architecture-name` target vs `arch=` (arm64 atau x86_64) vs nama tar arm64 atau amd64 |
| Container tidak start, error DNS | `/ip/dns` kosong dan `dns=` tidak diset | `/ip/dns/print`, parameter container |
| remote-image gagal pull | Registry tidak terjangkau, repo private belum login, atau manifest attestation lolos build | `/container/config` registry-url dan login, `imagetools inspect` tag, fallback tar §17.6.5 jalur B |
| Permission denied `/data` | Ownership mount bukan UID 1000 | §17.6.5, jangan ubah jadi root permanen |
| Tunnel 502 | Target tunnel salah atau Billas belum healthy | Target `172.18.0.2:8080`, fetch `/health` dari router |
| Webhook tidak masuk | Hostname, `APP_URL`, atau tunnel mati | Log cloudflared, `/ready`, test webhook sandbox |
| App tidak bisa MikroTik API | Firewall input, `/ip/service` address, policy user | Accept 8728 dari `172.18.0.2`, user `billing-api` |
| Nodara data basi terus | Service REST belum aktif, `address=` belum memuat IP container, password beda, atau sertifikat www-ssl tidak terverifikasi | `billas nodara-poll-once`, `/ip/service/print`, policy `nodara-read`, fingerprint sertifikat |
| Telemetri basi, presence normal | Koneksi API binary `nodara-read` ditolak, service api `address=` belum memuat IP container, atau policy `test` bermasalah | Kartu perangkat, `/ip/service/print`, policy group `nodara-read`, log kolektor ter-mask |
| OLT sync putus, ONU tidak berubah | Rule SNMP per OLT belum ada, community beda, atau profil OID tidak cocok | `billas olt-poll-once`, rule forward UDP 161 ke IP OLT itu, test dan scan dari halaman OLT |
| Backup router gagal | Flag OFF, password `billas-backup` beda, service ftp terbatas alamat lain, atau data pasif ter-drop | Halaman backup router error ter-mask, `/ip/service/print`, rule input 21 dan established related |
| Peta penanda tampil tanpa latar | Tiles tidak terjangkau dari browser admin atau host tiles beda dari CSP | Buka tiles langsung dari browser itu, cek CSP §16.2, topologi tetap dipakai |
| ODP merah padahal pelanggan online | Denominator ikut pelanggan isolir, secret disable, atau mapping ODP salah | Cek eligible, online, offline di badge node dan daftar pelanggan node itu |
| RAM router naik | Batas container terlalu longgar atau beban routing | `/container/print`, `memory-current`, `GOMEMLIMIT` |
| Disk penuh | `tmpdir`, root-dir lama, backup menumpuk | Sisa disk, retensi backup §11.5, root-dir versi lama |
| Waktu invoice atau webhook meleset | NTP router tidak sinkron | `/system/ntp/client/print`, jam router |

### 17.7 Opsi testing remote: Tailscale Funnel (alamat tetap)

Cloudflared punya 2 mode yang sering tertukar. Tunnel bernama dengan token dan domain sendiri alamatnya tetap, itu jalur produksi §17.2 dan §17.6. Quick Tunnel tanpa akun memberi alamat acak `*.trycloudflare.com` yang ganti setiap cloudflared restart, jadi `APP_URL` dan URL webhook di dashboard gateway harus didaftarkan ulang setiap kali. Quick Tunnel dilarang untuk testing webhook dan hanya boleh untuk intip tampilan sesaat.

Untuk testing remote yang alamatnya tidak berubah, jalur resmi v1.0 adalah Tailscale Funnel. Alamatnya `https://billas-test.<tailnet>.ts.net`, tetap setelah app restart, container restart, dan router reboot, dengan syarat state node persisten §17.7.2. `APP_URL` dan URL webhook sandbox cukup didaftarkan 1 kali.

| Jalur ingress | Alamat | Tetap setelah restart | Butuh domain sendiri | Status v1.0 |
|---|---|---|---|---|
| Cloudflare Tunnel bernama | `billing.<domain>` | Ya | Ya | Produksi utama |
| Cloudflare Quick Tunnel | `<acak>.trycloudflare.com` | Tidak, ganti tiap restart | Tidak | Dilarang untuk webhook |
| Tailscale Funnel | `billas-test.<tailnet>.ts.net` | Ya, syarat §17.7.2 | Tidak | Testing resmi, webhook sandbox |
| Tailscale Serve | `billas-test.<tailnet>.ts.net` | Ya | Tidak | Privat tailnet saja, webhook gateway tidak bisa masuk |

Serve dan Funnel memakai alamat yang sama, bedanya jangkauan. Serve hanya bisa dibuka device di tailnet sendiri. Funnel membuka alamat yang sama ke internet publik, itu yang membuat webhook gateway sandbox bisa masuk. Tertukar di titik ini adalah penyebab testing gagal yang paling umum.

#### 17.7.1 Syarat tailnet, sekali saja

- Tailscale versi 1.38.3 atau lebih baru.
- MagicDNS aktif dan HTTPS certificates aktif di admin console, menu DNS.
- Atribut `funnel` diberikan ke node testing di policy file. Node testing memakai tag khusus, bukan akun pribadi, supaya tidak ikut akses lain:

```json
{
  "tagOwners": {
    "tag:billas-test": ["autogroup:admin"]
  },
  "nodeAttrs": [
    { "target": ["tag:billas-test"], "attr": ["funnel"] }
  ]
}
```

- Auth key dibuat di admin console menu Keys, diberi tag `tag:billas-test`, **Ephemeral OFF**, cukup 1 kali pakai. Node bertag key expiry-nya mati secara default, jadi alamat tidak putus karena kunci kedaluwarsa.
- Node testing tidak mengiklankan subnet route, tidak jadi exit node, dan ACL tidak memberinya akses ke LAN. Tugasnya hanya meneruskan Funnel ke app.

#### 17.7.2 Syarat alamat tidak berubah

Alamat Funnel tetap bukan karena perintahnya, tapi karena identitas node-nya tetap. Yang wajib dijaga:

- `TS_HOSTNAME=billas-test` selalu sama.
- `TS_STATE_DIR=/var/lib/tailscale` selalu di-mount ke volume atau direktori disk yang persisten. State hilang berarti node baru, hostname bisa kena suffix `-1`, alamat berubah.
- Nama tailnet di admin console tidak diganti setelah URL didaftarkan ke gateway.
- Node tidak dihapus dari admin console. Jika terpaksa daftar ulang dan hostname bentrok, hapus node lama dulu, baru start node baru.
- `TS_AUTH_ONCE=true`, supaya restart tidak memaksa login ulang dengan auth key yang sudah terpakai.

#### 17.7.3 Jalur A: Funnel dari laptop atau PC dev, paling mudah

App jalan lokal, port hanya dibuka ke localhost, Tailscale di host yang meneruskan:

```yaml
# docker-compose.test.yml, service billas
ports: ["127.0.0.1:8080:8080"]
```

```bash
tailscale funnel --bg http://127.0.0.1:8080
tailscale funnel status
```

Alamatnya mengikuti nama mesin host, `https://<nama-mesin>.<tailnet>.ts.net`. Nama mesin diganti jadi `billas-test` di admin console supaya alamatnya rapi dan tidak ikut nama laptop. Matikan setelah selesai testing:

```bash
tailscale funnel --https=443 off
```

#### 17.7.4 Jalur B: container Tailscale sidecar, Compose dan MikroTik

Untuk app yang jalan di Compose atau MikroTik, Tailscale jalan sebagai container sidecar terpisah, pola sama dengan cloudflared. Konfigurasi Funnel ditulis deklaratif di `serve.json`, bukan perintah manual di dalam container, supaya restart selalu kembali ke keadaan yang sama:

```json
{
  "TCP": { "443": { "HTTPS": true } },
  "Web": {
    "${TS_CERT_DOMAIN}:443": {
      "Handlers": { "/": { "Proxy": "http://billas:8080" } }
    }
  },
  "AllowFunnel": { "${TS_CERT_DOMAIN}:443": true }
}
```

`AllowFunnel: true` adalah saklar publiknya. Tanpa itu hasilnya Serve privat. File ini disimpan di `deploy/tailscale/serve.json` untuk Compose, proxy ke nama service `billas`. Varian MikroTik di `deploy/tailscale/serve-mikrotik.json`, proxy ke IP veth `http://172.18.0.2:8080`.

Compose, hanya nyala saat profile funnel dipakai:

```yaml
  billas-tailscale:
    image: tailscale/tailscale:<versi-dipin>
    container_name: billas-tailscale
    profiles: ["funnel"]
    restart: unless-stopped
    hostname: billas-test
    environment:
      - TS_AUTHKEY=${TS_AUTHKEY}
      - TS_HOSTNAME=billas-test
      - TS_STATE_DIR=/var/lib/tailscale
      - TS_USERSPACE=true
      - TS_SERVE_CONFIG=/config/serve.json
      - TS_AUTH_ONCE=true
    volumes:
      - tailscale-state:/var/lib/tailscale
      - ./deploy/tailscale/serve.json:/config/serve.json:ro
    networks: [billas-net]
```

`TS_USERSPACE=true` berarti tidak butuh `/dev/net/tun` dan tidak butuh capability `NET_ADMIN`. Itu yang membuat pola ini bisa jalan juga di RouterOS.

MikroTik mengikuti pola §17.6, container ketiga khusus testing:

```routeros
/interface/veth/add name=veth-tailscale address=172.18.0.4/24 gateway=172.18.0.1
/interface/bridge/port/add bridge=bridge-containers interface=veth-tailscale

/container/envs/add list=BILLAS_TS_ENV key=TS_AUTHKEY value="<auth-key-tag-billas-test>"
/container/envs/add list=BILLAS_TS_ENV key=TS_HOSTNAME value="billas-test"
/container/envs/add list=BILLAS_TS_ENV key=TS_STATE_DIR value="/var/lib/tailscale"
/container/envs/add list=BILLAS_TS_ENV key=TS_USERSPACE value="true"
/container/envs/add list=BILLAS_TS_ENV key=TS_SERVE_CONFIG value="/config/serve.json"
/container/envs/add list=BILLAS_TS_ENV key=TS_AUTH_ONCE value="true"

/container/mounts/add list=BILLAS_TS_STATE src=disk1/billas/tailscale-state dst=/var/lib/tailscale
/container/mounts/add list=BILLAS_TS_CONFIG src=disk1/billas/tailscale-config dst=/config

/container/add name=billas-tailscale \
  file=disk1/billas/images/tailscale-<versi>-linux-arm64.tar \
  interface=veth-tailscale root-dir=disk1/billas/root-tailscale \
  envlist=BILLAS_TS_ENV mountlists=BILLAS_TS_STATE,BILLAS_TS_CONFIG \
  dns=1.1.1.1,8.8.8.8 hostname=billas-test \
  logging=yes start-on-boot=yes \
  restart-policy=on-failure restart-interval=10s restart-max-count=5 \
  memory-high=67108864 memory-max=134217728
```

Isi `disk1/billas/tailscale-config/serve.json` adalah varian MikroTik di atas. Tar Tailscale per arsitektur dibuat dan diverifikasi checksum dengan pola yang sama seperti cloudflared §17.6.2, nama `tailscale-<versi>-linux-arm64.tar` atau `linux-amd64`. Firewall §17.6.4 tidak berubah: subnet container sudah kena NAT keluar dan drop ke LAN, dan Funnel tidak membuka port masuk apa pun di router.

RAM container Tailscale di luar target 2 container produksi Bab 0. Selama testing di arm64 1 GB, hitung ulang totalnya dan matikan container ini saat tidak testing. Di produksi, ingress tetap Cloudflare Tunnel bernama.

#### 17.7.5 Aturan pakai dan batas Funnel

- `APP_URL=https://billas-test.<tailnet>.ts.net` selama testing. URL webhook yang didaftarkan ke gateway sandbox adalah alamat ini ditambah path webhook provider. Sekali daftar, tidak berubah selama §17.7.2 dijaga.
- Funnel itu publik. Siapa pun yang tahu alamatnya bisa membuka portal dan halaman login admin. Selama Funnel nyala wajib `APP_ENV=staging`, gateway sandbox, password admin kuat, dan database uji. Data produksi tidak pernah di belakang Funnel.
- Port publik Funnel hanya 443, 8443, dan 10000. Billas memakai 443, target lokal 8080 bebas. Satu port tidak bisa Serve dan Funnel bersamaan, perintah terakhir yang menang.
- Tidak ada domain sendiri di Funnel, alamat selalu `*.ts.net`, dan nama itu tercatat di log Certificate Transparency publik. Jangan pakai hostname yang membocorkan nama pelanggan atau lokasi.
- Trafik Funnel lewat relay Tailscale dan bandwidth-nya dibatasi fair-use. Cukup untuk webhook, login, dan uji pembayaran sandbox, tidak untuk trafik pelanggan produksi.
- Selesai testing, matikan Funnel: `tailscale funnel --https=443 off` di host, atau stop container `billas-tailscale`. Alamat tetap milik node itu dan bisa dinyalakan lagi kapan pun tanpa daftar ulang.
- IP klien di belakang Funnel mengikuti aturan Bab 16: header forwarded hanya dipercaya dari container atau host Tailscale, bukan dari internet langsung.

| Gejala | Penyebab pertama yang dicek |
|---|---|
| Funnel not available | Atribut `funnel` belum diberikan ke tag node di policy file |
| Alamat berubah atau kena suffix `-1` | State tidak persisten atau node lama belum dihapus, §17.7.2 |
| Alamat bisa dibuka dari tailnet, webhook tidak masuk | Masih Serve, `AllowFunnel` belum `true` |
| 502 dari alamat Funnel | Proxy target salah, Compose `billas:8080`, MikroTik `172.18.0.2:8080`, app belum healthy |
| Error sertifikat | HTTPS certificates belum aktif di admin console menu DNS |


### 17.8 Remote privat ZeroTier: fitur test admin (belum terverifikasi)

Bagian ini adalah rancangan yang siap ditest, bukan bukti bahwa jalurnya sudah jalan. Sampai spike §17.8.6 lulus di perangkat nyata, statusnya tetap **test, belum terverifikasi**, flag default OFF, dan rule dipasang dalam keadaan disabled.

#### 17.8.1 Topologi dan batas

```text
HP admin 10.2.187.20
  │  network ZeroTier privat, member terotorisasi, IP dipin
  ▼
RouterOS zt1 10.2.187.15:8081
  │  DNAT hanya src 10.2.187.20/32 masuk zt1
  ▼
bridge-containers ──▶ billas 172.18.0.2:8080  /admin/*
```

| Hal | Keputusan |
|---|---|
| Yang jalan di host RouterOS | Package `zerotier`, interface `zt1` |
| Yang jalan di container | Hanya Billas dan cloudflared produksi. Tidak ada container ZeroTier |
| Port yang dibuka | TCP 8081 hanya pada IP ZeroTier router, hanya dari IP ZeroTier HP |
| Tujuan DNAT | `172.18.0.2:8080`, app Billas yang sama |
| `APP_URL` | Tetap hostname publik, tidak diganti IP ZeroTier |
| Webhook dan captive | Tidak lewat jalur ini, ditolak guard ingress |
| Status | Test, default OFF, belum terverifikasi |

IP `10.2.187.15` dan `10.2.187.20` adalah contoh normatif. Ganti dengan IP pin nyata dari network ZeroTier sendiri. Subnet ZeroTier tidak boleh tabrakan dengan LAN, pool PPPoE, subnet container `172.18.0.0/24`, dan VPN lain.

#### 17.8.2 Syarat perangkat dan network

- RouterOS target punya package `zerotier` dan interface `zt1` berstatus running. Jalur ini dirancang dan hanya dinyatakan untuk target yang terbukti, contoh RB5009 arm64. CHR x86 tidak diasumsikan punya package ZeroTier. Cek dulu, jangan mengarang.
- Network ZeroTier privat, member baru wajib otorisasi manual. Member HP dan router diotorisasi, IP keduanya dipin supaya tidak berubah.
- HP yang hilang atau diganti wajib di-deauthorize dari network dan IP pin-nya diganti di env allowlist serta rule RouterOS dalam jendela yang sama.
- Jam router sinkron NTP, karena session dan audit sensitif waktu.
- Billas sudah sehat lewat LAN admin atau tunnel publik sebelum ZeroTier ditest. ZeroTier tidak dipakai untuk men-debug deploy pertama.

Audit dulu, catat hasilnya, jangan langsung menambah rule:

```routeros
/system/package/print
/zerotier/interface/print detail
/interface/print where name=zt1
/ip/address/print where interface=zt1
/ip/route/print
/ip/firewall/nat/print
/ip/firewall/filter/print
/ip/service/print detail
```

Yang wajib terbukti dari audit: `zt1` running, IP ZeroTier router sesuai pin, route ke subnet ZeroTier lewat `zt1`, tidak ada DNAT lama yang menangkap port 8081, tidak ada rule fasttrack yang akan menangkap trafik ini, dan service `www` atau WebFig pada IP ZeroTier keadaannya diketahui. Modul 10 tidak membuka WebFig. Jika WebFig memang dipakai lewat ZeroTier, itu keputusan terpisah dengan pembatasan source yang sama, bukan efek samping fitur ini.

#### 17.8.3 Env app

```routeros
/container/envs/add list=BILLAS_ENV key=FEATURE_ZEROTIER_REMOTE value="true"
# Ganti 2 IP berikut dengan IP pin nyata.
/container/envs/add list=BILLAS_ENV key=ZEROTIER_REMOTE_HOST value="10.2.187.15"
# ZEROTIER_REMOTE_PORT default 8081, ZEROTIER_REMOTE_ALLOWED_SOURCES wajib diisi.
/container/envs/add list=BILLAS_ENV key=ZEROTIER_REMOTE_ALLOWED_SOURCES value="10.2.187.20/32"
```

Restart container `billas` sesudah env berubah, cek `/ready` melaporkan `zerotier_remote: test_unverified`, dan dashboard menampilkan label test. Itu baru membuktikan konfigurasi app, belum membuktikan jalur network.

#### 17.8.4 Rule RouterOS, dipasang disabled

```routeros
/ip/firewall/nat/add chain=dstnat in-interface=zt1 \
  src-address=10.2.187.20/32 dst-address=10.2.187.15 \
  protocol=tcp dst-port=8081 action=dst-nat \
  to-addresses=172.18.0.2 to-ports=8080 \
  comment="Billas ZeroTier remote TEST" disabled=yes

/ip/firewall/filter/add chain=forward in-interface=zt1 \
  out-interface=bridge-containers src-address=10.2.187.20/32 \
  dst-address=172.18.0.2 protocol=tcp dst-port=8080 \
  connection-state=new action=accept \
  comment="Billas ZeroTier remote TEST" disabled=yes
```

Aturan penempatan dan larangan:

- DNAT dipasang sebelum rule dstnat lain yang bisa menangkap port 8081. Forward accept dipasang sebelum drop umum dan sebelum fasttrack yang menangkap trafik ini. Trafik balik mengandalkan accept `established,related` yang sudah ada. Jika belum ada, tambahkan sesuai kebijakan firewall yang berlaku, jangan menduplikasi rule yang sudah ada.
- **Tidak ada masquerade** untuk jalur ini. App wajib melihat source IP HP asli `10.2.187.20`. Jika log app melihat IP gateway container atau IP router, spike gagal.
- Tidak ada rule input baru. Trafik DNAT ke container adalah forward, bukan input ke router.
- Tidak ada dst-nat dari WAN, LAN umum, atau interface selain `zt1` ke port ini. Source selain /32 HP tidak di-DNAT dan tidak di-accept.
- Rule contoh ini juga disimpan sebagai `deploy/mikrotik/zerotier-remote.rsc` dengan IP contoh, tanpa secret. IP produksi hanya hidup di router dan env, bukan di repo.

#### 17.8.5 Menyalakan dan mematikan

Menyalakan untuk test: env §17.8.3 aktif dan Billas sudah restart, lalu enable 2 rule di atas, lalu jalankan spike §17.8.6 dari HP dengan WiFi LAN dimatikan supaya terbukti jalurnya ZeroTier, bukan LAN.

Mematikan: disable 2 rule lebih dulu, buktikan alamat tidak terjangkau, lalu set `FEATURE_ZEROTIER_REMOTE=false` dan restart Billas. Urutan terbalik dilarang karena app berhenti menolak sementara network masih meneruskan.

#### 17.8.6 Protokol spike verifikasi, semua wajib lulus

1. Dari HP, ZeroTier aktif, WiFi LAN mati, buka `http://10.2.187.15:8081/admin/login`. Halaman login tampil.
2. Login admin berhasil dan tetap login sesudah refresh dan pindah menu. Ini membuktikan cookie `billas_session_zt` jalan di HTTP privat.
3. Log dan audit login mencatat ingress `zerotier` dan source IP HP asli, bukan IP gateway.
4. Buka `/admin/burst`, hitung contoh emas, salin snippet dengan tombol salin atau fallback manual. Hasil sama dengan §12.9.
5. Buka `/`, `/wifi`, dan coba `POST /api/webhook/tripay` dari origin ZeroTier. Semuanya 403.
6. Dari member ZeroTier kedua yang IP-nya tidak ada di allowlist, buka alamat yang sama. Tidak terjangkau atau 403, halaman login tidak tampil.
7. Matikan ZeroTier di HP, alamat tidak terjangkau. Nyalakan lagi, alamat sama dan bisa login lagi.
8. Reboot router di jendela aman. `zt1` running lagi, container Billas sehat, alamat ZeroTier sama, login lagi berhasil tanpa mengubah rule.
9. Disable rule DNAT, alamat tidak terjangkau walaupun flag app masih ON. Enable lagi hanya jika memang mau lanjut test.
10. Set flag OFF dan restart Billas, enable rule sesaat, alamat menjawab 403. Matikan rule lagi sesudahnya. Ini membuktikan pagar app bekerja sendiri.
11. Tunnel publik, webhook sandbox, dan captive lokal tetap jalan selama dan sesudah test. ZeroTier tidak mengubah `APP_URL`.

Hasil spike dicatat tanggal, versi RouterOS, arsitektur, dan 11 hasil di atas di README operasional. Status dokumen hanya naik dari test menjadi terverifikasi lewat perubahan dokumen yang menyebut bukti itu. Selama belum, label test di UI tidak boleh dihapus.

Apply BurstCalc lewat ZeroTier adalah test terpisah sesudah spike ini dan sesudah spike apply ke target non-produksi. Lulus remote tidak otomatis berarti apply boleh dinyalakan.

#### 17.8.7 Troubleshooting

| Gejala | Penyebab pertama yang dicek |
|---|---|
| Alamat tidak terjangkau | `zt1` tidak running, IP tidak dipin, member belum diotorisasi, rule masih disabled |
| Login tampil tetapi selalu kembali ke login | Cookie session salah ingress, URL admin absolut ke `APP_URL`, jam router tidak sinkron |
| 403 dari app | Flag OFF, source di luar allowlist, host tujuan tidak sama dengan env, route terlarang untuk ingress ZeroTier |
| App melihat IP gateway | Ada masquerade yang tidak boleh ada, hapus dan ulangi spike |
| Bisa dibuka member lain | DNAT atau forward terlalu lebar, source bukan /32, atau WebFig dan app tertukar port |
| Jalan di WiFi rumah, mati di luar | Test tercampur LAN. Ulangi dengan WiFi LAN mati dan data seluler |
| CHR x86 tidak ada menu ZeroTier | Package tidak tersedia di target itu. Modul 10 tetap OFF, jangan pasang container ZeroTier pihak ketiga sebagai pengganti diam-diam |

Catatan keamanan jujur: trafik di dalam overlay ZeroTier terenkripsi antar member, tetapi browser memakai HTTP ke IP privat, jadi cookie session tidak punya atribut Secure dan tidak ada sertifikat yang diperiksa browser. Karena itu allowlist /32, login admin, session 8 jam, CSRF, dan password ulang apply adalah pagar wajibnya, bukan pelengkap. HTTPS untuk origin privat adalah pekerjaan masa depan jika ada nama dan sertifikat yang masuk akal untuk alamat itu.

### 17.9 Opsi masa depan: cloudflared 1 container

Binary cloudflared bisa dijalankan sebagai child process di container yang sama untuk menghemat base image, tapi coupling restart, update, dan token jadi 1, dan Billas harus mengawasi child process. Keuntungan disknya terbatas karena binary cloudflared sendiri sekitar 39 MB. **Tidak dikerjakan di v1.0.** Dicatat supaya tidak ada yang mengerjakannya diam-diam.

---

## 18. Testing Checklist v1.0

Prinsip: setiap aturan uang Bab 12 punya test. Test yang hanya membuktikan halaman tampil 200 tidak cukup untuk rilis.

### 18.1 Unit test domain

- [x] `qris.WithAmount` 150015, Tag 01, Tag 54, urutan tag, CRC, hapus tip, NMID Tag 51 sub 02, error amount 0, CRC rusak, Tag 53 bukan 360.
- [ ] Periode dan tempo: akhir bulan, Februari, kabisat, bayar awal anchor tetap, bayar telat dalam tenggang, bayar telat lewat tenggang rebase, contoh tabel §12.3 semua.
- [ ] `markPaid` garansi monoton, `isolirDue` skip garansi, `paid_until` kosong tidak auto-isolir.
- [ ] Alokasi saldo §12.4: bayar kurang jadi saldo, bayar pas, bayar lebih jadi prepaid, 12 periode maksimal, saldo tidak negatif.
- [ ] Kode tetap: assign terkecil, tabrakan lintas base ditolak, karantina 90 hari, order acak 101-999 tidak tabrakan payable aktif.
- [ ] Password captive dan voucher 8 karakter tanpa `0O1lI`, dari sumber acak kriptografis.
- [ ] Rate limit, CSRF, session expire, captive token HMAC salah dan expired ditolak.
- [ ] Masking secret simulator dan API tester, whitelist path, URL absolut ditolak, redirect ditolak.
- [ ] Format Rupiah 150015 menjadi `Rp150.015`, tanggal Indonesia, CSV header dan formula injection.
- [ ] AES-256-GCM format `v1:` roundtrip, nonce beda menghasilkan ciphertext beda, format rusak ditolak.
- [ ] Signature provider: fixture sandbox 5 provider lulus, signature salah ditolak, nominal desimal bukan nol masuk mismatch.
- [x] BurstCalc contoh emas 5M/10M menghasilkan string persis §12.9. Konversi Mbps desimal 1,5 menjadi 1500 kbps, 512 kbps tetap 512, range invalid ditolak per field.
- [x] Parser kanonik: `5000k` sama `5M`, `1.5M` sama 1500, `8` sama `8s`, `1m` sama 60, `rate-limit` kosong, token ekor hilang, nama target berspasi tidak masuk snippet.
- [ ] Peringatan BurstCalc semua kode §12.9, snippet IP statis tanpa field wajib kosong dengan `missing_fields`, bukan placeholder.
- [ ] Klasifikasi ingress §12.10: source allowlist dan host ZeroTier, flag OFF, route terlarang, cookie per ingress, HSTS tidak ada di HTTP ZeroTier.
- [ ] Mesin status Modul 11 tabel kasus: eligible 0 abu, offline 0 hijau, 1 dari 10 kuning, 2 dari 2 kuning tua bukan merah, 3 dari 4 persen 75 kandidat lalu merah sesudah hold 20 detik, flap sebelum hold batal, burst 50 persen dalam 120 detik berlabel serentak, putus bertahap berlabel bertahap, data basi abu.
- [ ] Denominator: isolir keluar, garansi aktif tetap eligible, secret disable keluar, secret hilang 2 sinkron keluar, `ikut_hitung=0` keluar, belum ter-assign ODP tidak masuk denominator mana pun.
- [ ] Parser REST: boolean string, uptime RouterOS, username kosong dilewati, sesi ganda dihitung 2, service bukan pppoe disaring, comment secret tidak tampil ke viewer.
- [x] Suffix dan kode tampil: titik dalam 30 meter suffix kosong lalu A lalu B, titik jauh tanpa suffix, urut wilayah tidak bergeser sesudah node dihapus, slug wilayah benar. (fungsi murni teruji; perilaku transaksional teruji saat smoke)
- [ ] Waris wilayah: tetangga 300 meter menang, di luar radius geocode dipanggil 1 kali, koreksi manual tidak ditimpa, geocoder gagal titik tetap tersimpan.
- [ ] Kepastian ONU: tanpa ONU terhubung dugaan, mayoritas ONU offline terkonfirmasi, mayoritas ONU online bertentangan, seri dugaan, dan warna node tidak berubah oleh ketiganya.
- [x] Sebab offline: ONU LOS, Rx lemah, ONU online PPPoE offline, ONU offline tanpa Rx, tanpa ONU, masing-masing label persis §12.11.
- [ ] Keadaan Rx dan ambang: transisi normal ke weak ke los ke normal membuat tepat 2 event, osilasi di ambang tidak banjir, ambang settings menggeser env sesudah diubah.
- [x] Rate telemetri: selisih counter dibagi selang nyata, counter mundur rate 0, interface hilang muncul lagi baseline baru, queue dinamis tidak dicocokkan ke endpoint statis, WAN belum dipilih tidak membuat `bw_daily`. (test `nodara_collectors_test.go` 2026-12-26)
- [ ] Korelasi MAC: unik kedua sisi terhubung otomatis, MAC dobel tidak terhubung, link manual tidak ditimpa dan tidak dilepas otomatis, 1 customer tidak bisa punya 2 ONU.
- [ ] Endpoint statis: 2 gagal berturut-turut offline, 1 berhasil online, ping mati dinilai dari queue berlabel tanpa ping, endpoint ber-ODP tidak mengubah denominator.
- [x] Lisensi: tanda tangan benar dan App ID sama diterima, App ID beda dan kedaluwarsa ditolak pesan umum sama, kuota menolak tambah router dan OLT, kedaluwarsa sesudah aktivasi tidak mematikan monitoring existing. (aktivasi+kuota+kedaluwarsa teruji D40; perangkat existing tetap di-walk terbukti saat smoke)
- [ ] Profil SNMP: label terverifikasi hanya profil berfixture, custom selalu belum terverifikasi, `custom_oid_json` bukan objek OID numerik ditolak.

### 18.2 Integration test

- [ ] `billas migrate` jalan 2 kali idempotent di database kosong dan di database berisi data uji.
- [ ] Invoice 2 bulan berturut-turut payable dan QR sama, claim tidak mengubah tempo, konfirmasi admin memajukan tempo 1 kali, konfirmasi kedua tidak memajukan lagi.
- [ ] Double-pay jadi prepaid, nominal tidak cocok masuk unmatched, harga berubah kode tetap sama dan payable diperbarui tanpa tabrakan.
- [ ] Webhook dobel 1 voucher, webhook amount mismatch tidak lunas, webhook QRIS unik garansi naik dan cron tidak mengisolir.
- [ ] Captive: session, order, webhook, password tampil sekali, expire session, revoke voucher.
- [ ] Worker: push hotspot dan PPPoE ke fake RouterOS, `!trap` masuk retry backoff, sukses setelah router hidup lagi.
- [ ] Cron: 2 pemicu bersamaan tidak menjalankan task dobel, `job_state` benar.
- [ ] SQLite terkunci proses lain: request tidak 500 membabi buta, log mencatat, pulih setelah kunci lepas.
- [ ] Backup direstore ke database baru, data customer, invoice, dan kode tetap utuh.
- [ ] Flag Modul 6, Modul 7, listener OFF menjawab 403, production guard boot gagal saat flag ON tanpa izin.
- [x] Route billing dan portal status code kontrak Bab 13 terbukti test, data pelanggan lain 404. (test tahap 1 + v0.3.0)
- [ ] Log hasil integration test di-grep: tidak ada payload QRIS, secret gateway, password router, password voucher.
- [ ] Preset BurstCalc: seed 4 builtin, nama duplikat beda huruf besar kecil ditolak, builtin tidak bisa dihapus, batas preset pengguna ditegakkan.
- [ ] Simpan rate ke paket: kolom numerik dan `rate_limit` konsisten, metadata terverifikasi lama terhapus, router tidak berubah.
- [ ] Apply ke fake RouterOS: profil PPP, profil Hotspot, queue 6 field, diff kanonik, target berubah 409, klik ganda 1 journal, payload beda dengan request ID sama 409, queue dinamis ditolak, profil default butuh centang ekstra.
- [ ] Read-back ternormalisasi `5000k` dan `8s` dianggap sukses. Read-back beda dan timeout sesudah set menjadi `unverified`, bukan sukses dan bukan retry otomatis.
- [ ] Restore: nilai masih sama berhasil, nilai sudah diubah orang lain 409, restore `rate-limit` kosong berhasil.
- [ ] Flag apply OFF menjawab 403 untuk apply dan restore, kalkulator tetap jalan. Password ulang salah kena rate limit.
- [ ] Ingress ZeroTier dengan request sintetis: admin boleh, portal dan webhook 403, session publik ditolak di origin ZeroTier dan sebaliknya.
- [x] 127 method-route terdaftar, termasuk 12 route Modul 9 dan 51 route Modul 11. Viewer ke route tulis dan route billing 403, viewer ke route baca Nodara 200, operator ke ping dan link ONU boleh, operator ke route tulis admin, backup router, lisensi, dan billing 403. (test role HTTP 2026-12-26; link ONU operator terbukti penuh saat smoke)
- [ ] Poller melawan fake REST: diff online offline, siklus tanpa perubahan tidak menulis database, polling gagal tidak mengubah status, respons kosong sesudah berisi sesi adalah gagal, kosong konsisten 2 siklus adalah semua offline, `sync_putus` dan `sync_pulih` masing-masing 1 kali per episode.
- [ ] Secret baru masuk belum terpetakan dan tidak membuat customer. Link secret ke customer existing memindahkan presence. Secret hilang lalu kembali membuat event yang benar.
- [ ] Assign massal beda router menolak seluruhnya. Node beranak dan berisi pelanggan tidak bisa dihapus. Siklus parent ditolak.
- [ ] Notifikasi outbox: dedup episode sama 1 kirim per kanal, cooldown menahan down berikutnya, pulih tetap terkirim, retry 30 sampai 3600 detik lalu gagal terlihat, mode perawatan menahan notifikasi tetapi warna dan event tetap jalan, secret tidak ada di database dan log.
- [ ] Import CSV: baris benar dan baris gagal dilaporkan per nomor, pratinjau tidak mengubah data, apply hanya baris benar, export menetralkan formula.
- [ ] SSE: delta sampai ke browser, klien lambat menerima resync, heartbeat jalan, batas 20 koneksi dan 5 per session ditegakkan, poller tidak tertahan browser lambat.
- [ ] Telemetri melawan fake RouterOS API: counter interface dan queue menjadi rate benar, siklus tanpa perubahan tidak menulis database, `bw_daily` flush maksimal 1 kali per menit dan saat ganti tanggal, telemetri putus membuat event 1 kali per episode dan tidak mengubah presence.
- [ ] SNMP melawan fake agent dan fixture walk: walk profil berfixture mengisi ONU, walk melewati batas OID ditolak utuh tanpa menulis sebagian, walk gagal tidak meng-offline-kan ONU, hilang 2 siklus baru offline, sampel Rx hemat sesuai delta dan interval, community tidak ada di log dan snapshot.
- [ ] Scan, deepscan, dan diag melawan fake agent: terbatas waktu dan OID, hanya ke OLT tersimpan, hasil tidak mengubah konfigurasi, rate limit ditegakkan.
- [ ] Reboot ONU: flag OFF 403, community tulis kosong 403, konfirmasi nama salah ditolak, sukses dan gagal SNMP teraudit, tidak ada retry otomatis.
- [ ] Backup router melawan fake RouterOS dan FTP: export tanpa `show-sensitive`, file terunduh hash cocok, file remote dibersihkan saat sukses dan gagal, file kosong dan melebihi batas gagal tanpa file parsial, jadwal dan retensi benar, operator dan viewer 403 di daftar dan unduh.
- [ ] Demo: `MONITORING_DEMO=true` di production boot gagal, di non-produksi snapshot berlabel demo dan tidak ada baris presence, event, ONU, atau outbox baru di database.
- [ ] Log hasil integration test di-grep ulang untuk community SNMP, password backup router, dan tanda tangan lisensi: tidak ada.

### 18.3 Smoke staging dan lapangan

- [ ] SSID RTRWNET redirect captive, bayar sandbox, password muncul, login hotspot berhasil, password mati setelah tempo.
- [ ] QR tetap ter-scan minimal 2 aplikasi pembayaran, merchant benar, nominal terkunci 150015 pada data uji.
- [ ] Bayar nominal kecil nyata, riwayat BRImerchant nominal gross persis, konfirmasi di Billas, tempo maju.
- [ ] Isolir dan reaktivasi PPPoE di router lab, sesi lama ter-kick.
- [ ] Restart container, `/health` dan `/ready` sehat, worker melanjutkan antrean.
- [ ] Restore drill dari backup ke lingkungan uji, login admin, cek invoice dan customer utuh.
- [ ] HTTPS ke gateway dari dalam container scratch berhasil, DNS resolve dari dalam RouterOS berhasil.
- [ ] Deploy MikroTik arm64: remote-image `arch=arm64` dari tag multi-arch, mount `/data` writable UID 1000, tunnel ke IP veth, API ke gateway bridge, reboot router pulih sendiri.
- [ ] Deploy MikroTik amd64 CHR: remote-image `arch=x86_64` dari tag yang sama, langkah yang sama, hasil sama. Manifest tag terbukti tepat 2 platform tanpa attestation lewat `imagetools inspect`.
- [ ] Fallback tar diuji sekali di salah satu target: tar tertukar arsitektur terbukti ditolak atau gagal start dan terdeteksi dari log, checksum diverifikasi sebelum start.
- [ ] Firewall container: WAN tidak bisa ke 8080, container tidak bisa ke LAN, container hanya bisa API RouterOS 8728 atau 8729, REST 443 atau 80, SNMP UDP 161 ke IP OLT terdaftar saja, dan FTP 21 hanya jika backup router ON.
- [ ] Tailscale Funnel §17.7: alamat `billas-test.<tailnet>.ts.net` sama setelah restart app, restart container Tailscale, dan reboot router. Webhook sandbox masuk lewat alamat itu tanpa daftar ulang.
- [ ] Funnel dimatikan setelah testing, alamat tidak lagi bisa dibuka dari internet, node dan state tetap ada untuk testing berikutnya.
- [ ] BurstCalc apply spike di router lab: profil PPP, profil Hotspot, dan Simple Queue non-produksi, catat nilai mentah sebelum dan sesudah, read-back kanonik, restore ke nilai lama termasuk `rate-limit` kosong.
- [ ] Cek drift paket: sinkron, beda sesudah profil diubah manual di WinBox, target tidak ditemukan.
- [ ] ZeroTier spike §17.8.6 11 langkah di RB5009 nyata, atau status tetap test belum terverifikasi dan flag tetap OFF di produksi. Tidak ada jalan tengah berupa klaim lulus tanpa catatan.
- [ ] Tidak ada file YAML app di repo dan tidak ada container BurstCalc atau ZeroTier di daftar container router.
- [ ] User `nodara-read` di router lab: baca `/rest/ppp/active` berhasil dari IP container, tulis REST ditolak, login dari IP lain ditolak, service REST terbatas `172.18.0.2/32`, WebFig admin yang sudah ada tidak putus.
- [ ] Cabut kabel atau disable ODP uji berisi minimal 3 pelanggan eligible: kuning tua, lalu merah sesudah hold, notifikasi critical 1 kali, pasang lagi event pulih dan notifikasi pulih 1 kali.
- [ ] Matikan service REST 2 menit: banner data basi, tidak ada ODP merah palsu, tidak ada notifikasi massal, nyalakan lagi `sync_pulih` 1 kali.
- [ ] Mentitik dari HP lewat hostname publik HTTPS dengan GPS, mentitik paste lewat ZeroTier HTTP, peta jalan dan satelit tampil, tiles dimatikan penanda dan topologi tetap jalan.
- [ ] Akun viewer teknisi: dashboard Nodara dan peta bisa dibuka, halaman billing dan tombol ubah tidak bisa, percobaan POST langsung 403.
- [ ] Akun operator teknisi: dashboard, perangkat, OLT dan ONU bisa dibuka, ping manual dan link ONU jalan, halaman billing, backup router, dan lisensi 403, percobaan POST admin langsung 403.
- [ ] OLT nyata: test koneksi, scan profil, walk pertama, jumlah ONU cocok dengan tampilan OLT, Rx 1 ONU dicocokkan manual, label profil sesuai ada tidaknya fixture. OLT GPON HSGQ G02 dicoba scan dan deepscan dan hasilnya dicatat apa adanya, tanpa klaim dukungan sebelum fixture.
- [ ] Cabut fiber 1 ONU uji: Rx jatuh, sebab offline berubah, label kepastian node bergerak sesuai mayoritas, pasang lagi pulih.
- [ ] Backup router lab: flag dinyalakan sadar, backup manual sukses, file terunduh tidak memuat password, file remote di router bersih, flag dimatikan lagi route 403.
- [ ] Tidak ada container Nodara, container NMS, database monitoring kedua, file state JSON monitoring, dan sinkronisasi billing antar-app di repo maupun router.

### 18.4 Ukur size dan RAM

- [ ] `docker images` untuk image scratch dan Alpine, amd64 dan arm64.
- [ ] `docker stats` idle 10 menit dengan 3 kolektor Modul 11 menyala dan saat smoke test, bandingkan target §0.3. Siklus presence, telemetri, dan walk tanpa perubahan terbukti tidak menulis database dari ukuran WAL dan log query tulis.
- [ ] Startup sampai `/health` 200 diukur di perangkat target, bukan hanya laptop.
- [ ] Hasil ukur ditulis menggantikan estimasi di README.

---

## 19. Timeline v1.0

Timeline untuk 1 orang yang sudah nyaman Go. Sambil belajar Go, hitung 2 kali lipat, dan itu normal.

| Fase | Aktivitas | Estimasi |
|---|---|---|
| 0 | Spike perangkat: pull remote-image multi-arch `arch=arm64` dan `arch=x86_64` di router nyata, fallback tar arm64 dan amd64, mount UID 1000, DNAT ZeroTier source IP dan cookie, parser nilai RouterOS profil dan queue non-produksi | 1-2 hari |
| 1 | Skeleton: config, store, skema Bab 11, migrate, health, ready, auth, session, CSRF, template dasar | 3-4 hari |
| 2 | Inti uang: customer, paket, invoice, Modul 8, poster, claim, rekonsiliasi, algoritma §12.3-§12.6 | 5-7 hari |
| 3 | Gateway dinamis, webhook pipeline, akun persisten, QRIS unik, garansi | 4-6 hari |
| 4 | `rosapi`, worker, cron, isolir, reaktivasi, retry | 3-5 hari |
| 5 | Hotspot voucher, captive portal RTRWNET | 3-4 hari |
| 6 | Admin lengkap, analytics CSV, settings, audit, backup | 3-4 hari |
| 7 | Integration test penuh, smoke staging, perbaiki beda perilaku dari dokumen | 3-5 hari |
| 8 | Smoke lapangan QRIS dan BRImerchant, restore drill, deploy pertama | 2-3 hari |
| 9 | Modul 6 simulator | 2-3 hari |
| 10 | Modul 7 API tester | 2-3 hari |
| 11 | Modul 9 BurstCalc: calc, preset, snippet, simpan paket, drift, apply dan restore, journal | 3-5 hari |
| 12 | Modul 10 remote ZeroTier test: guard ingress, cookie, rule, spike lapangan §17.8.6 | 1-2 hari |
| 13 | Modul 11 Nodara inti: klien REST read-only, poller adaptif, diff, presence, belum terpetakan, mesin status dan agregasi | 4-6 hari |
| 14 | Modul 11 peta dan titik: Leaflet vendor, topologi, SSE, mentitik, waris wilayah, geocode cache, suffix, kode tampil, CSV | 4-6 hari |
| 15 | Modul 11 notifikasi dan role: outbox Telegram dan webhook, cooldown, perawatan, role operator dan viewer, uji lapangan ODP | 2-4 hari |
| 16 | Modul 11 telemetri dan statis: kolektor API binary read-only, rate DL/UL, WAN dan `bw_daily`, ping situs dan manual, endpoint IP statis | 3-5 hari |
| 17 | Modul 11 OLT dan ONU: `gosnmp`, profil dan fixture, walk, scan, deepscan, diag, Rx dan riwayat, korelasi MAC, sebab offline, kepastian node, reboot berflag | 5-8 hari |
| 18 | Modul 11 backup router, lisensi, demo: export dan FTP pasif, jadwal dan retensi, HMAC lisensi dan kuota, data sintetis demo | 2-4 hari |
| 19 | Modul 11 pengerasan lapangan: spike OLT nyata termasuk GPON, firewall SNMP dan FTP, ukur size dan RAM 3 kolektor, perbaiki label profil dari bukti | 2-3 hari |

MVP inti uang dan operasional, fase 0-8: sekitar **4-6 minggu fokus**. Lengkap termasuk Modul 6, 7, 9, dan 10: tambah sekitar 1-2 minggu. Modul 11 fase 13-19: tambah sekitar 4-6 minggu, dengan fase 17 paling tidak pasti karena bergantung perilaku SNMP OLT nyata. Monitoring sengaja sesudah inti uang karena denominatornya membaca status isolir dan garansi yang harus benar lebih dulu. Fase 12 hanya selesai sebagai fitur test sampai spike lapangan lulus, kalender tidak mengubah status verifikasinya.

Yang tidak boleh dikompres: test algoritma uang fase 2, fixture signature provider fase 3, smoke lapangan dan restore drill fase 8. Mengompres 3 hal ini adalah cara mengubah rencana rapi jadi insiden uang.

Urutan fase adalah urutan ketergantungan, bukan saran. Modul 6 dan 7 sengaja sesudah inti uang karena keduanya alat admin yang berbahaya. BurstCalc kalkulator boleh dipakai lebih awal sesudah paket dan router ada, tetapi apply-nya tetap sesudah spike target non-produksi. Remote ZeroTier paling akhir karena ia membuka jalur admin baru dan tidak dibutuhkan pelanggan untuk membayar. Spike fase 0 sengaja paling awal supaya asumsi perangkat yang salah ketahuan sebelum kode bergantung padanya.

---

## 20. Definition of Done v1.0

### Produk

- [ ] Modul 1-9 dan 11 berperilaku sesuai Bab 4, termasuk poster, kode tetap, rekonsiliasi manual, garansi, captive password sekali, BurstCalc preset database dan snippet, status ODP dari denominator eligible dengan label kepastian ONU, telemetri dan rate, OLT dan ONU SNMP, klien statis, peta dan topologi dari snapshot yang sama.
- [ ] Modul 10 berstatus test berlabel jelas, default OFF, atau spike §17.8.6 lulus tercatat. Tidak ada klaim terverifikasi tanpa catatan spike.
- [ ] 127 method-route terdaftar, status code kontrak Bab 13 terbukti test, viewer read-only dan operator terbatas terbukti 403 di route yang bukan kuasanya.
- [ ] 5 provider webhook lulus sandbox, QRIS statis lulus scan lapangan.
- [ ] Flag Modul 6, Modul 7, listener default OFF, production guard bekerja, UI Modul 6 dan 7 selesai atau penundaannya tercatat dan route 403 saat OFF.
- [ ] Apply BurstCalc default OFF, kalkulator jalan tanpa apply, apply dan restore lulus fake RouterOS dan spike lab, journal dan audit tercatat.
- [ ] Tidak ada YAML app, container BurstCalc, container ZeroTier, container Nodara, container NMS, database monitoring kedua, file state JSON monitoring, preset `localStorage`, akun bawaan, dan token admin kedua di repo maupun router.

### Data dan uang

- [ ] DDL 39 tabel Bab 11 terpasang persis, `billas migrate` idempotent termasuk seed `app_license` 1 baris, `user_version` benar.
- [ ] Contoh normatif Lampiran D semua lulus sebagai test otomatis.
- [ ] Saldo, garansi, dan `paid_until` monoton terbukti test.
- [ ] Tidak ada secret di log, UI, dan `/ready`, terbukti grep dan review.

### Operasional

- [ ] Image scratch dan Alpine multi-arch amd64 dan arm64 terbuild CI, 1 tag semver per varian, manifest tanpa attestation terverifikasi `imagetools inspect`.
- [ ] Size dan RAM terukur di perangkat target, memenuhi target §0.3 atau penyimpangannya tertulis.
- [ ] `GOMEMLIMIT` diset, healthcheck subcommand jalan, shutdown bersih di bawah 10 detik.
- [ ] Backup dan restore drill lulus.
- [ ] README berisi deploy pertama, update, rollback versi, SOP BRImerchant, dan cara debug varian Alpine.
- [ ] User monitoring `nodara-read` read-only terbukti ditolak menulis di REST dan API binary, policy `test` terbukti hanya ping atau dicabut, service terbatas IP container, `billas nodara-poll-once` dan `billas olt-poll-once` sehat, banner data basi dan notifikasi uji terbukti.
- [ ] Reboot ONU, backup router, dan lisensi default OFF terbukti 403 saat OFF. Profil OLT yang belum berfixture berlabel belum terverifikasi, termasuk GPON.
- [ ] Mapping ODP awal selesai untuk wilayah yang dinyalakan notifikasinya, denominator tiap ODP diperiksa masuk akal sebelum notifikasi critical dihidupkan.

---

## 21. Roadmap Gateway, BurstCalc, ZeroTier, dan Monitoring Terpadu v1.0

### 21.1 Provider v1.0 dan menambah provider baru

Tripay, Midtrans, Xendit, Duitku, dan QRIS statis adalah 5 provider v1.0. Fallback chain dari env, akun persisten hanya provider yang mendukung, QRIS statis untuk kode tetap dan order sekali. Menambah provider baru setelah v1.0 memakai interface §12.1 dan wajib membawa test signature, idempotency, amount mismatch, simulator, dan API tester whitelist. Provider baru tidak ditambahkan bersamaan dengan perubahan skema database, 1 perubahan besar dalam 1 waktu.

Catatan BRImerchant: Modul 8 tidak bergantung API BRI. Rekonsiliasi manual dari riwayat adalah desain, bukan kekurangan sementara.

### 21.2 Notification listener fase 2

Endpoint `POST /api/internal/qris-notification` hanya boleh dinyalakan jika semua syarat ini terbukti:

1. Sumber notifikasi terbukti memuat nominal persis payable, bukan nominal bersih setelah potongan.
2. Pengirim bisa membuktikan diri dengan HMAC-SHA256 memakai `QRIS_NOTIFICATION_HMAC_SECRET`, header `X-Billas-Signature`.
3. Body memuat `notification_id` unik, `amount`, `paid_at`, dan `source`. Notifikasi dobel dengan `notification_id` sama hanya 1 yang diproses.
4. Nominal yang cocok tepat 1 invoice unpaid atau 1 order pending boleh matched otomatis. Nominal ambigu, tidak cocok, atau cocok ke invoice yang sudah paid masuk unmatched.
5. Uji 30 hari mode catat saja: listener mencatat usulan matched tanpa melunasi, admin membandingkan dengan konfirmasi manual, selisih nol baru boleh auto-lunas.

Sampai syarat itu lulus, flag tetap OFF dan route menjawab 403.


### 21.3 BurstCalc, ZeroTier, dan YAML app sesudah v1.0

BurstCalc sesudah v1.0 boleh menambah threshold dan limit-at per arah, export dan import preset, dan apply massal terencana, masing-masing lewat perubahan dokumen dan test parser kanonik. Create dan delete profil atau queue tetap di luar sampai ada desain rollback yang lebih kuat daripada restore nilai.

ZeroTier naik dari test menjadi resmi hanya sesudah spike §17.8.6 lulus dan dokumen diperbarui. HTTPS origin privat, nama DNS internal, dan akses portal pelanggan lewat ZeroTier adalah keputusan terpisah, bukan kelanjutan otomatis.

YAML app tetap di luar. Jika kelak dirancang versi yang lebih komplit, YAML app boleh ditinjau ulang sebagai jalur distribusi tambahan dengan bukti smoke test sendiri. Selama v1.0, menyebut YAML app sebagai alternatif adalah inkonsistensi dokumen.
---

### 21.4 Monitoring terpadu sesudah v1.0

SNMP OLT dan ONU, telemetri, klien statis, backup router, dan lisensi sudah masuk v1.0 revisi 1.4 dan kontraknya disinkronkan revisi 1.5, jadi bukan lagi roadmap. Urutan sesudah v1.0, masing-masing lewat perubahan dokumen dan test: profil GPON terverifikasi sesudah fixture walk nyata masuk repo, SNMPv3, kanal email, WhatsApp, dan ntfy memakai outbox yang sama, riwayat uptime per pelanggan dan per ODP, ambang CPU dan RAM menjadi event, serta peta panas gangguan. Yang tidak berubah tanpa keputusan baru: presence tetap hanya dari polling REST, warna node tidak berubah oleh data ONU, secret baru tetap tidak membuat customer uang otomatis, tulisan perangkat tetap hanya reboot ONU dan backup router berflag, dan operator serta viewer tetap tidak memegang kuasa billing.

## 22. Status Implementasi v1.0

| Fase | Status |
|---|---|
| Dokumen rencana v1.0 | Selesai, dokumen ini |
| Fase 1-2 timeline (inti uang) | [x] SELESAI implementasi tahap 1 (2026-12-25): config, store DDL 39 tabel + migrate idempotent + seed, session + CSRF, skeleton HTTP, customer/paket/invoice, Modul 8 lengkap (Bab 4.8), algoritma §12.3-§12.6, poster R.NET WIFI, test Lampiran B dan D1-D8 lulus |
| Fase 3-6 timeline (gateway + handler + UI) | [x] SELESAI implementasi tahap 1 (2026-12-25): webhook pipeline 4 provider + idempotency + mismatch tidak auto-lunas, retry_queue + cron 10 task, hotspot voucher + captive portal RTRWNET, admin billing lengkap subset Bab 13, analytics CSV, UI SSR Bab 15 subset billing/portal (19 halaman + poster §15.3), backup VACUUM INTO, test integrasi HTTP lulus |
| Fase 4 timeline (`rosapi`) | [x] SELESAI tahap lanjutan (2026-12-25): `cmd/billas/main.go` 13 subcommand Bab 9; `internal/rosapi` klien RouterOS API binary (encode length-prefixed, login plain+challenge, `.proplist`, TLS pin fingerprint, parser uptime/boolean; test fake server); eksekutor perangkat `internal/domain/mikrotik.go` peta Bab 8.3 (hotspot_create idempoten, disable/remove/kick, pppoe_enable/disable/kick, BurstRead/List/Set, CheckBurstTLS); worker `retry_queue` terhubung (ClaimDue membawa job_type+router_id) |
| Fase 9-12 timeline (Modul 6, 7, 9, 10) | [x] SELESAI tahap lanjutan: Modul 6 Simulator (default OFF + production guard, dispatch pipeline webhook sama, run ter-mask + audit, 6 test); Modul 7 API Tester (default OFF + guard, whitelist path, SSRF-safe, redirect ditolak, secret ter-mask); Modul 9 BurstCalc (`internal/burst` rumus integer §12.9 + parser kanonik D14, preset builtin idempoten, apply mutex + idempotensi client_request_id + konflik 409 D15, restore berpagar D16, queue 6 field D17, cek drift, journal, 12 route `/admin/burst/*`, test fake RouterOS); Modul 10 ZeroTier guard (klasifikasi CIDR + host pin, flag OFF 403 D18, cookie `billas_session_zt` — spike §17.8.6: MENUNGGU PERANGKAT) |
| Monitoring terpadu Nodara-NMS Modul 11 | [x] SELESAI tahap lanjutan (inti, 2026-12-25): klien REST read-only `.proplist` 8 MiB + SNMP OLT gosnmp 7 profil berlabel jujur + FTP pasif; mesin status murni D19-21/D31/D32; poller presence diff tulis-hanya-perubahan + belum termap + sinkron secret 600 detik + sync_putus/pulih per episode; outbox Telegram/webhook dedup + cooldown D29 + retry bertingkat; 7 route HTTP + SSE heartbeat; cron nodara_cleanup; `deploy/mikrotik/*.rsc` contoh tanpa secret |
| PENGUATAN Modul 11 (telemetri, OLT/ONU, endpoint, backup, lisensi, role) | [x] SELESAI tahap pengerasan (2026-12-26, v0.3.0): TelemetryService rate counter D35 + WAN bw_daily flush 1x/menit + ganti tanggal + shutdown bersih + ping situs maks 8 bergiliran; OLTService walk diff penuh + missing_polls 2 → offline D33 + episode sync_putus/pulih + mesin Rx + sampel Rx berpagar + korelasi MAC otomatis D34 + scan/deepscan/diag admin-only + reboot ONU berflag D38 + link/unlink ONU; EndpointService ping batch + transisi 2 gagal/1 sukses + inference queue tanpa ping + tidak masuk denominator; RouterBackupService export tanpa secret + FTP pasif + SHA256 + retensi + jadwal cron + mutex + cleanup gagal 90 hari; LicenseService aktivasi HMAC `LICENSE_HMAC_SECRET` + kuota + kedaluwarsa tidak mematikan D40; 51 route Modul 11 terdaftar dengan guard role admin/operator/viewer + subflag 403; `/ready` status Modul 11 Lampiran A.1; cron task `nodara_collectors` (key ditambah, kontrak JSON tidak diganti); goroutine kolektor `serve` telemetri 10 dtk + flush WAN shutdown; CLI Modul 11 nyata 4 subcommand; 16 halaman SSR Nodara; perbaikan struktural: kompilasi repo (NodaraService dobel + 5 service hilang), bug role login (session selalu admin), skema v2 sessions CHECK operator, renderer halaman Nodara. Spike perangkat nyata (walk OLT fixture, REST nodara-read, GPON, Funnel, ZeroTier §17.8.6, QRIS lapangan, restore drill, ukur size/RAM): **MENUNGGU PERANGKAT** — label profil SNMP tetap belum terverifikasi sampai fixture masuk |
| Remote ZeroTier Modul 10 | [x] KODE selesai tahap lanjutan (guard D18 lulus), default OFF, tetap fitur test; spike §17.8.6 di perangkat nyata: MENUNGGU PERANGKAT — tidak ada klaim terverifikasi tanpa catatan spike |
| Image dan deploy | [x] SELESAI tahap lanjutan: `docker/Dockerfile` (scratch multi-stage, healthcheck subcommand), `docker/Dockerfile.alpine` (debug UID 1000), `docker-compose.yml` 2 service (billas + billas-cloudflared), `LICENSE` MIT, `deploy/mikrotik/nodara-read.rsc` + `monitoring-firewall.rsc` (tanpa IP produksi). Build image pertama via CI: menunggu run workflow |
| CI workflow `.github/workflows/build-push.yml` | [x] Ada di main — ditambahkan manual via web (commit `74a1c91`); run build pertama menunggu trigger workflow, lalu tag `v1.0.0` untuk build GHCR pertama |
| Skema database | [x] v2 (2026-12-26): rebuild tabel sessions additif agar CHECK `user_type` mengizinkan role `operator` (sebelumnya login operator gagal diam-diam); `user_version=2`, migrate idempotent 2x terverifikasi smoke |

Catatan implementasi tahap 1 (Bab 22 aturan: penyimpangan dicatat lebih dulu, kode mengikuti dokumen):

1. Module Go memakai path repo nyata `github.com/Randy122-reso/Billas-Nodara-NMS`; Bab 2 menyebut `billas-go` sebagai nama resmi produk dan image, tetapi repo kerja yang tersedia adalah ini. Nama produk, container, dan image tidak berubah.
2. `addPeriodInclusive` §12.3 diimplementasi persis kedua contoh normatifnya: 31 Januari 2027 + 1 bulan -> 27 Februari 2027, dan baris "Akhir bulan" tabel §12.3 start 28 Februari 2027 -> 30 Maret 2027 (hari terakhir bulan awal diperlakukan seperti hari 31).
3. Token CSRF diturunkan deterministik dari token session (`HMAC-SHA256(token, "billas-csrf-v1")`) dan database menyimpan hash-nya, sehingga kontrak "database menyimpan hash" tetap terpenuhi sambil form tetap bisa dirender.
4. Eksekutor perangkat `retry_queue` (hotspot/pppoe push) belum ada sampai tahap `rosapi`; job ditandai gagal dengan pesan jelas dan masuk backoff, tidak pernah ditunggu handler. (Catatan tahap 1 — sudah terjawab tahap lanjutan: `internal/rosapi` dan worker `retry_queue` terhubung.)

Berkas utama yang direncanakan: `cmd/billas/main.go`, `internal/config/env.go`, `internal/store/schema.sql`, `internal/store/migrate.go`, `internal/qris/qris.go`, `internal/domain/invoice.go`, `internal/domain/reconciliation.go`, `internal/domain/webhook.go`, `internal/rosapi/client.go`, `internal/monitoring/rest.go`, `internal/monitoring/telemetry.go`, `internal/monitoring/snmp.go`, `internal/domain/nodara_status.go`, `internal/domain/monitoring_onu.go`, `internal/httpapi/server.go`, `internal/httpapi/handlers_nodara.go`, `internal/web/templates/partials/qris_poster.html`, `docker/Dockerfile`, `docker-compose.yml`, `docker-compose.test.yml`, `deploy/mikrotik/` termasuk `zerotier-remote.rsc`, `deploy/tailscale/`. Tidak ada `mikrotik-app.yaml`.

Jika saat implementasi ditemukan perilaku yang bertentangan dengan dokumen ini, dokumen ini diperbarui lebih dulu dengan alasan, baru kode mengikuti. Kode yang menyimpang diam-diam dari dokumen adalah bug, walaupun kodenya jalan.

---

## 23. Rilis, Update, dan Rollback Versi

### 23.1 Rilis pertama

Checklist lengkap Lampiran C. Inti urutannya: env dan secret, migrate, admin-create, health dan ready, tunnel, data uji, webhook sandbox, QRIS scan, cron scheduler, gateway production 1 per 1, pantau log dan antrean claim 7 hari pertama.

### 23.2 Update versi

1. Baca changelog versi baru, terutama perubahan skema dan env.
2. `billas backup`, pastikan file backup ada dan ukurannya masuk akal.
3. Tarik image tag baru, deploy, jalankan `billas migrate` jika changelog menyebut migrasi.
4. Cek `/ready`, login admin, 1 transaksi uji, antrean retry bergerak.
5. Pantau log 1 jam. Image tag lama jangan dihapus sebelum 7 hari.

### 23.3 Rollback versi

Rollback adalah kembali ke image tag sebelumnya dengan database dan env yang sama:

1. Hentikan container app.
2. Jika versi baru sudah menjalankan migrasi skema additive, binary lama tetap boleh jalan karena kolom baru nullable dan tabel baru diabaikan. Jika changelog menyatakan migrasi tidak kompatibel mundur, restore backup sebelum update.
3. Deploy image tag sebelumnya, nyalakan, cek `/ready`, login admin, cek invoice dan customer utuh.
4. Catat alasan rollback dan versi yang bermasalah di README operasional. Jangan deploy ulang versi itu tanpa perbaikan dan test regresi.

Rollback drill wajib dilakukan di lingkungan uji sebelum rilis pertama, bukan pertama kali dicoba saat insiden.

### 23.4 Insiden uang

- Pelanggan sudah bayar tapi terisolir: cek `paid_until`, garansi, claim pending, webhook event, dan retry queue sebelum mengubah data manual. Perbaikan manual lewat UI admin dan audit, bukan edit database langsung.
- Nominal masuk tapi tidak ada claim: catat unmatched, cocokkan dari riwayat BRImerchant.
- Webhook provider gagal berulang: cek signature fixture, jam NTP, dan status provider. Jangan matikan verifikasi signature sebagai jalan pintas.
- Database rusak: hentikan app, restore backup terakhir, rekonsiliasi pembayaran sejak backup dari riwayat gateway dan BRImerchant.
- Apply BurstCalc salah profil: jangan apply ulang membabi buta. Buka journal, periksa diff dan nilai lama, restore dari journal jika nilai saat ini masih hasil apply, jika sudah berubah manual selesaikan dari WinBox dengan nilai lama journal sebagai acuan, lalu catat audit manual.
- Remote ZeroTier tidak bisa masuk: periksa `zt1`, IP pin, rule disabled atau enabled, flag env, dan allowlist. Jalur pemulihan adalah LAN admin atau tunnel publik. Jangan membuka DNAT ke semua source sebagai jalan pintas.
- Nodara menyatakan ODP merah: periksa banner data basi lebih dulu, lalu eligible, online, offline, dan daftar pelanggan node itu. Jika polling yang putus, perbaiki service REST dan kredensial `nodara-read`, jangan mengubah mapping untuk membuat warna hijau.
- Label kepastian bertentangan: mayoritas ONU pelanggan offline justru online, periksa PPPoE dan akun dulu, bukan fiber. Label terkonfirmasi ONU: periksa jalur fiber dan daya optik node itu.
- OLT sync putus: periksa rule SNMP per OLT, community, dan profil. Status ONU terakhir adalah data basi, jangan menganggap semua ONU offline dan jangan melepas korelasi massal.
- Backup router gagal berulang: periksa flag, password `billas-backup`, service ftp, dan rule data pasif. Jangan menyalakan `show-sensitive` sebagai jalan pintas.
- Lisensi kedaluwarsa: monitoring dan billing tetap jalan, yang tertahan hanya menambah router dan OLT baru. Perpanjang lisensi, jangan menghapus perangkat existing untuk mengakali kuota.
- Notifikasi gangguan tidak terkirim: periksa outbox, status kanal, cooldown, mode perawatan, dan error provider ter-mask. Jangan mengirim manual berulang dari tombol uji sebagai pengganti perbaikan kanal.
- Titik atau mapping salah massal sesudah import: hentikan notifikasi dari settings, perbaiki mapping, cek denominator, baru nyalakan lagi. Event yang sudah tercatat tidak dihapus untuk menutupi kesalahan.

---

## 24. Keputusan Tertutup v1.0

Hal berikut sudah diputuskan dan tidak dibuka lagi tanpa perubahan dokumen:

1. Go 1 binary, `net/http` stdlib, `html/template` embed, tanpa framework web dan tanpa SPA.
2. SQLite WAL 1 file, driver pure Go, tulis serial.
3. Image scratch produksi, Alpine hanya debug, UPX dilarang.
4. Cloudflared container terpisah di v1.0.
5. `paid_until` inklusif, garansi monoton, alokasi saldo §12.4.
6. Kode tetap payable anti-tabrakan, karantina 90 hari, claim tidak mengubah tempo.
7. Session database, cookie token acak, CSRF per session, format keamanan Bab 16.
8. Modul 6, Modul 7, notification listener default OFF dengan production guard.
9. Route 127 method-route dan JSON Lampiran A adalah kontrak.
10. Provider v1.0 hanya 5, menambah provider mengikuti §21.1.
11. Target MikroTik resmi hanya arm64 dan amd64 x86_64 §17.6. ARM 32-bit tidak didukung v1.0.
12. Ingress produksi Cloudflare Tunnel bernama, testing remote Tailscale Funnel §17.7. Cloudflare Quick Tunnel dilarang untuk webhook karena alamatnya ganti tiap restart.
13. BurstCalc adalah Modul 9 di app yang sama. Preset dan journal di SQLite, bukan `localStorage`. Tidak ada container, port app, database, atau token BurstCalc terpisah.
14. Kalkulator BurstCalc default ON, apply dan restore default OFF dan hanya dinyalakan lewat env sesudah spike target non-produksi.
15. Apply hanya update profil PPP, profil Hotspot, dan Simple Queue existing, dengan model field kanonik, diff, password ulang, idempotensi database, read-back kanonik, dan restore yang menolak menimpa perubahan baru.
16. Remote ZeroTier adalah Modul 10 fitur test admin-only, default OFF, belum terverifikasi sampai spike §17.8.6 lulus. Ia tidak mengubah `APP_URL` dan tidak melayani webhook, captive, atau pelanggan.
17. Session terikat ingress. Cookie publik HTTPS dan cookie ZeroTier HTTP privat berbeda nama dan tidak bisa saling dipakai.
18. YAML app RouterOS diurungkan untuk v1.0. Deploy MikroTik adalah container manual per perangkat §17.6: `remote-image` satu tag multi-arch dengan `arch=arm64` atau `arch=x86_64` sebagai jalur utama, tar manual hanya fallback offline dan audit. Peninjauan ulang YAML hanya untuk versi yang lebih komplit dengan dokumen keputusan sendiri.
19. Monitoring terpadu Nodara-NMS adalah Modul 11 di app yang sama. Presence, telemetri, SNMP, status ODP, topologi, peta, event, dan outbox memakai binary, database, session, dan audit Billas. Tidak ada container, database, user login, file state JSON, atau sinkronisasi billing monitoring terpisah.
20. Kolektor Modul 11 read-only: presence lewat REST dan telemetri lewat API binary, keduanya user `nodara-read` tanpa policy write, SNMP dengan community baca terenkripsi. Jalur tulis billing tetap API binary user `billing-api`. Monitoring tidak menulis uang, dan tulisan perangkat hanya reboot ONU dan backup RouterOS berflag OFF berkredensial terpisah.
21. Denominator status ODP hanya pelanggan eligible §4.11. Polling gagal adalah data basi, bukan semua offline. Ambang merah 75 persen, kuning tua 50 persen, minimal 3 eligible, hold 20 detik adalah keputusan v1.0 yang diubah hanya lewat env dan dokumen.
22. Role `viewer` read-only dan `operator` terbatas khusus Modul 11. Teknisi melihat peta, perangkat, dan ONU tanpa kuasa billing, BurstCalc, settings, backup router, dan lisensi. Operator menulis hanya ping, link ONU, dan reboot ONU berflag.
24. Warna node tidak berubah oleh data ONU. ONU menambah label kepastian dugaan, terkonfirmasi, atau bertentangan, dan sebab offline per pelanggan.
25. Profil SNMP hanya terverifikasi jika berfixture walk nyata. GPON tidak diklaim didukung sebelum fixture-nya ada.
26. Lisensi opsional default OFF dan tidak pernah mematikan billing, monitoring existing, atau data. Mode demo hanya non-produksi.
23. Leaflet di-vendor ke embed static, bukan CDN. Tiles OSM dan Esri adalah satu-satunya host eksternal CSP dan hanya untuk gambar.

---

## Lampiran A. Kontrak JSON, CSV, dan Audit

### A.1 JSON polling dan API

Error umum semua endpoint JSON:

```json
{"error":"pesan_umum","message":"Pesan yang aman ditampilkan"}
```

`POST /api/pay/create` request: `{"package_id":1,"gateway":"tripay"}`. `gateway` opsional, kosong berarti fallback chain. Response 201:

```json
{"order_id":"<public_token>","status":"pending","amount":15000,"payable_amount":15015,"qr_string":"...","payment_url":null,"expires_at":"2026-12-22 15:15:00"}
```

`GET /api/pay/status/{orderId}` response:

```json
{"order_id":"<public_token>","status":"pending","amount":15000,"payable_amount":15015,"expires_at":"2026-12-22 15:15:00","paid_at":null,"voucher_url":null}
```

Status order hanya `pending`, `paid`, `expired`, `cancelled`, `failed`. Saat `paid`, `voucher_url` berisi `/voucher/<public_token>`.

`POST /api/wifi/pay/create` request: `{"package_id":1,"session_token":"..."}`. Response sama bentuknya dengan pay create, ditambah `ssid`. `GET /api/wifi/status/{orderId}` sama dengan pay status, `voucher_url` berisi `/wifi/voucher/<public_token>` saat paid. Password tidak pernah ada di JSON polling.

`GET /health` response: `{"status":"ok"}`. `GET /ready` response:

```json
{"status":"ready","database":"ok","qris_static":"ok","qris_nmid_masked":"ID1020****1234","gateways":{"tripay":"configured","midtrans":"not_configured","xendit":"not_configured","duitku":"not_configured","qris_static":"ok"},"worker":"running","cron_ticker":"off","burstcalc":"on","burstcalc_apply":"off","nodara":"on","telemetry":"on","olt_snmp":"not_configured","static_endpoints":"on","onu_reboot":"off","router_backup":"off","license":"off","monitoring_demo":"off","zerotier_remote":"off"}
```

`/ready` menjawab 200 hanya jika database sehat dan, bila `QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true` di production, `qris_static` sehat. Selain itu 503 dengan body yang sama bentuknya. Payload penuh tidak pernah ada di response. `burstcalc` bernilai `on` atau `off`, `burstcalc_apply` bernilai `on` atau `off`, `zerotier_remote` bernilai `off` atau `test_unverified`. Status Modul 11: `nodara`, `telemetry`, `olt_snmp`, dan `static_endpoints` bernilai `on`, `off`, `not_configured`, atau `stale`; `onu_reboot`, `router_backup`, dan `monitoring_demo` bernilai `on` atau `off`; `license` bernilai `off`, `active`, `expired`, atau `not_configured`. Semuanya status konfigurasi dan tidak membuat `/ready` gagal.

`POST /internal/cron/run` response:

```json
{"status":"ok","tasks":{"invoices":{"status":"ran","created":3},"isolir":{"status":"skipped","reason":"not_due"},"vouchers":{"status":"ran","revoked":1},"order_expire":{"status":"ran","expired":0},"invoice_expire":{"status":"skipped","reason":"not_due"},"backup":{"status":"skipped","reason":"not_due"},"logs":{"status":"skipped","reason":"not_due"},"captive_sessions":{"status":"ran","expired":2},"nodara_cleanup":{"status":"skipped","reason":"not_due"},"router_backup":{"status":"skipped","reason":"flag_off"}}}
```

Webhook sukses menjawab 200 `{"status":"ok"}`. Signature gagal 401 `{"status":"invalid_signature"}`. Body terlalu besar 413.

`POST /admin/burst/calc` request memakai `CalcInput` §12.9. Response 200 adalah `CalcResult` §12.9, contoh intinya:

```json
{"rate_limit":"5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k","upload":{"max_kbps":5000,"burst_kbps":10000,"threshold_kbps":3750,"limit_at_kbps":2500},"download":{"max_kbps":10000,"burst_kbps":20000,"threshold_kbps":7500,"limit_at_kbps":5000},"warnings":[],"result_id":"<sha256>"}
```

`POST /admin/burst/apply` request: `{"router_id":1,"target_kind":"ppp","target_routeros_id":"*1","target_name":"Paket 10M","package_id":3,"client_request_id":"<dibuat-server>","expected_previous_fields":{},"input":{},"result_id":"<sha256>","confirm_target_name":"Paket 10M","admin_password":"<tidak dicatat>"}`. Response sukses 200 berisi `journal_id`, `status`, `diff`, dan `readback_fields`. Konflik 409 berisi `diff` terbaru. Password admin tidak pernah masuk journal, audit, atau log.

`GET /admin/burst/targets?router_id=1&kind=queue` response: `{"targets":[{"routeros_id":"*2","name":"budi","dynamic":false,"disabled":false,"fields":{},"raw":{}}]}`. `fields` adalah bentuk kanonik, `raw` adalah nilai mentah RouterOS untuk diagnosis admin.

`GET /admin/nodara/snapshot` response intinya:

```json
{"generated_at":"2026-12-24 08:00:00","poll_interval_sec":10,"data_age_sec":4,"stale":false,"demo":false,"nodes":[{"id":4,"type":"odp","parent_id":3,"nama":"ODP Hujung Barat 3","kode_tampil":"ODP-HUJUNG-BARAT-03","wilayah":"Hujung Barat","lat":-5.45,"lng":105.26,"status":"kuning_tua","eligible":4,"online":1,"offline":3,"persen_offline":75,"burst":true,"kandidat":true,"perawatan":false,"certainty":"terkonfirmasi_onu","onu_offline_eligible":3,"onu_online_eligible":0,"onu_unknown_eligible":0}],"customers":[{"id":9,"nama":"Budi","pppoe_username":"budi","odp_id":4,"wilayah":"Hujung Barat","lat":-5.45,"lng":105.26,"online":false,"session_count":0,"eligible":true,"label":"","monitor_label":"","rate_down_bps":0,"rate_up_bps":0,"onu_id":21,"onu_status":"offline","rx_dbm":-28.4,"sebab_offline":"diduga fiber atau daya optik"}],"devices":[{"router_id":1,"nama":"Router Utama","cpu_pct":23,"ram_free_bytes":1073741824,"ram_total_bytes":2147483648,"uptime_sec":864000,"version":"7.23","board":"RB5009","wan_interface":"ether1","wan_down_bps":52428800,"wan_up_bps":10485760,"telemetry_stale":false,"ping_sites":[{"nama":"Gateway","target":"1.1.1.1","latency_ms":12,"online":true}]}],"olts":[{"id":2,"router_id":1,"nama":"OLT Pusat","profile_key":"hsgq-epon","profile_verified":true,"onu_total":64,"onu_online":60,"stale":false}],"endpoints":[{"id":7,"router_id":1,"nama":"Kantor Desa","ip_address":"192.168.10.50","odp_id":4,"lat":-5.451,"lng":105.261,"online":true,"latency_ms":3,"rate_down_bps":2097152,"rate_up_bps":524288,"label":"statis"}]}
```

Status node hanya `hijau`, `kuning`, `kuning_tua`, `merah`, `abu`. Kepastian hanya `dugaan`, `terkonfirmasi_onu`, `bertentangan`. `rx_dbm` adalah angka 1 desimal dari `rx_dbm_x10` dibagi 10, atau `null` jika tidak ada bacaan. Delta SSE formatnya `event: delta` dengan data `{"type":"node_status","at":"2026-12-24 08:00:10","node_id":4,"status":"merah","eligible":4,"online":1,"offline":3,"certainty":"terkonfirmasi_onu"}` dan `event: resync` tanpa data rinci. Jenis delta tertutup §12.11. Password, comment secret, community SNMP, nomor HP, dan field uang selain label isolir atau garansi tidak pernah ada di snapshot dan delta, untuk role apa pun. `/ready` melaporkan status Modul 11 seperti di atas. `stale` tidak membuat `/ready` 503 selama database sehat, karena monitoring basi bukan alasan menyatakan billing mati.

`GET /admin/nodara/bw-daily?router_id=1` response: `{"router_id":1,"interface_name":"ether1","days":[{"tanggal":"2026-12-24","rx_bytes":123456789,"tx_bytes":98765432}]}` maksimal 80 hari terakhir urut tanggal naik. Interface WAN belum dipilih menjawab `interface_name` kosong dan `days` kosong, bukan error.

### A.2 CSV

Kolom dan aturan ada di §12.8. Contoh baris:

```text
2026-12-22,invoice,INV-20261222-0001,Budi,PPPoE 20 Mbps,150000,15,150015,150015,qris_static,qris_static,paid
```

### A.3 Nama aksi audit tertutup

Hanya nama berikut yang boleh ditulis ke `audit_trail.action`. Menambah nama baru wajib lewat perubahan dokumen:

```text
admin.login, admin.logout, customer.login,
customer.created, customer.updated, customer.stopped, customer.isolated,
customer.reactivated, customer.balance_credited, customer.balance_debited,
customer.guarantee_extended,
package.created, package.updated, router.created, router.updated,
invoice.created, invoice.paid, invoice.rebased, invoice.expired, invoice.cancelled,
order.created, order.paid, order.expired,
voucher.created, voucher.revoked, voucher.password_shown,
payment_account.created, qris_unique.created, qris_unique.deactivated,
qris_fixed_code.assigned, qris_fixed_code.regenerated, qris_fixed_code.quarantined,
qris_claim.created, qris_claim.confirmed, qris_claim.rejected,
qris_unmatched.recorded, qris_unmatched.matched,
webhook.processed, webhook.invalid, webhook.mismatch, webhook.unmatched,
simulator.dispatch, api_tester.send,
burst.preset_created, burst.preset_updated, burst.preset_deleted,
burst.package_rate_saved, burst.apply_succeeded, burst.apply_failed,
burst.apply_conflict, burst.restored, burst.drift_checked,
settings.updated, cron.task_ran, backup.created, retry.dead,
nodara.node_created, nodara.node_updated, nodara.node_deleted,
nodara.point_saved, nodara.assigned, nodara.unassigned,
nodara.secret_linked, nodara.maintenance_created,
nodara.notification_test, nodara.import_applied,
nodara.ping_manual, nodara.onu_linked, nodara.onu_unlinked,
nodara.onu_reboot, nodara.olt_created, nodara.olt_updated,
nodara.olt_deleted, nodara.olt_tested, nodara.olt_scanned,
nodara.olt_deepscanned, nodara.olt_diag,
nodara.endpoint_created, nodara.endpoint_updated, nodara.endpoint_deleted,
nodara.customer_monitor_updated,
nodara.router_backup_created, nodara.router_backup_failed,
nodara.router_backup_downloaded, nodara.router_backup_deleted,
nodara.router_backup_schedule_updated,
nodara.license_activated,
user.created, user.role_updated, user.deactivated, user.password_reset
```

Metadata audit wajib masked: tidak ada payload QRIS, secret, password, signature utuh, atau token.

---

## Lampiran B. Tabel Uji QRIS TLV

Payload uji dibuat di test dari potongan berikut, bukan payload merchant asli:

| Tag | Isi uji | Harapan |
|---|---|---|
| 00 | `01` | Tetap |
| 01 | `11` statis | Berubah `12` |
| 26-45 | Template merchant acquirer | Tetap apa adanya |
| 51 | Sub 00 `ID.CO.QRIS.WWW`, sub 02 NMID uji | NMID terbaca dari sub 02 |
| 52 | Kategori merchant | Tetap |
| 53 | `360` | Wajib, selain itu error |
| 54 | Tidak ada atau nominal lama | Diisi amount, contoh `5406150015` |
| 55, 56, 57 | Tip | Dihapus |
| 58 | `ID` | Tetap |
| 59 | Nama merchant uji | Terbaca untuk poster |
| 60 | Kota uji | Tetap |
| 61 | Kode pos uji | Tetap |
| 62 | Data tambahan | Tetap, Tag 54 wajib sebelum tag ini |
| 63 | CRC lama | Dihitung ulang dari `body + 6304` |

Kasus error wajib: amount 0, amount negatif, CRC payload asal rusak, Tag 53 bukan `360`, NMID kosong, TLV terpotong, panjang tag tidak numerik. Semua error, tidak ada QR setengah jadi.

CLI `billas qris-inspect` mencetak tag 01, tag 53, merchant tag 59, NMID ter-mask, dan status CRC. Payload penuh tidak dicetak.

---

## Lampiran C. Checklist Rilis Pertama

- [ ] `.env` production lengkap, secret acak kuat, tidak ter-commit.
- [ ] `billas migrate` sukses, `user_version` benar, seed settings dan job_state ada.
- [ ] Admin pertama dibuat, login berhasil, password disimpan di password manager.
- [ ] `/health` dan `/ready` sehat dari dalam container dan lewat tunnel.
- [ ] Router lab dan router produksi terdaftar, test koneksi MikroTik berhasil.
- [ ] Paket hotspot, captive, dan PPPoE dibuat, harga dan profile benar.
- [ ] Webhook sandbox minimal 1 provider lulus, fixture tersimpan.
- [ ] Payload QRIS terpasang, `qris-inspect` benar, QR 150015 data uji ter-scan 2 aplikasi.
- [ ] Kode tetap customer uji ter-assign, poster benar, claim dan konfirmasi uji berhasil.
- [ ] Captive RTRWNET redirect benar, password sekali tampil, login hotspot berhasil.
- [ ] RouterOS Scheduler cron jalan, ringkasan JSON tercatat.
- [ ] Backup pertama dibuat dan restore drill lulus di lingkungan uji.
- [ ] Size dan RAM terukur di perangkat target, dicatat di README.
- [ ] Jika deploy di MikroTik: `arch=` cocok `architecture-name` target (atau tar cocok arsitektur bila pakai fallback), disk eksternal sehat, device-mode container aktif, reboot router pulih, firewall container §17.6.3 dan §17.6.4 terverifikasi.
- [ ] Gateway production dinyalakan 1 per 1 dengan transaksi nominal kecil.
- [ ] SOP BRImerchant dan insiden uang §23.4 dibaca admin yang bertugas.
- [ ] `FEATURE_BURSTCALC_APPLY=false`, `FEATURE_ZEROTIER_REMOTE=false`, `FEATURE_ONU_REBOOT=false`, `FEATURE_ROUTER_BACKUP=false`, `FEATURE_LICENSE=false`, dan `MONITORING_DEMO=false` pada rilis pertama, terverifikasi di `/ready`.
- [ ] Preset builtin BurstCalc 4 baris ada, contoh emas 5M/10M benar, simpan rate paket uji benar.
- [ ] Tidak ada file YAML app, container BurstCalc, container ZeroTier, container Nodara, dan container NMS.
- [ ] User `nodara-read` read-only terbukti ditolak menulis di REST dan API binary, policy `test` terbukti hanya ping atau dicabut, service REST dan API terbatas IP container, `NODARA_REST_PASS` terisi, `billas nodara-poll-once` sehat.
- [ ] Interface WAN router dipilih, kartu perangkat menampilkan resource dan trafik WAN, ping situs terisi maksimal 8 target.
- [ ] Jika OLT didaftarkan: rule SNMP hanya ke IP OLT itu, test koneksi dan scan profil jalan, `billas olt-poll-once` sehat, label profil terverifikasi atau belum terverifikasi sesuai fixture, korelasi MAC pertama diperiksa manual.
- [ ] Klien IP statis pertama dibuat jika dipakai, status ping atau queue-nya benar, dan terbukti tidak mengubah denominator ODP.
- [ ] Node OLT sampai ODP wilayah pertama dibuat, pelanggan ter-assign, denominator diperiksa, peta jalan dan satelit tampil.
- [ ] Notifikasi Telegram atau webhook uji terkirim 1 kali, outbox bersih, mode perawatan dipahami admin yang bertugas.
- [ ] Akun operator dan viewer teknisi dibuat jika dibutuhkan dan terbukti tidak bisa membuka billing, backup router, dan lisensi. Operator terbukti bisa ping dan link ONU.
- [ ] Tidak ada database monitoring kedua, file state JSON monitoring, dan akun bawaan apa pun.

---

## Lampiran D. Contoh Data Uji Normatif

Contoh berikut wajib menjadi test otomatis, angkanya tidak diganti:

1. **Budi kode tetap.** Paket PPPoE base 150000, kode tetap 15, payable 150015, Tag 54 `5406150015`. Invoice Desember 2026 dan Januari 2027 payable dan `qr_string` sama selama base tetap.
2. **Tabrakan lintas base.** Budi base 150000 kode 15 payable 150015. Dedi base 150010 meminta kode 5, payable 150015 sama dengan Budi, wajib ditolak walaupun kodenya beda.
3. **Harga berubah.** Paket Budi naik 160000, kode tetap 15, payable baru 160015. Invoice lama unpaid tetap 150015 sampai selesai. Jika payable 160015 tabrakan dengan pelanggan aktif lain, perubahan harga ditolak sebelum disimpan.
4. **Karantina.** Budi berhenti 1 Januari 2027, payable 150015 masuk karantina sampai 1 April 2027. Assign payable sama sebelum tanggal itu ditolak, sesudahnya boleh.
5. **Order sekali.** Paket hotspot 15000, kode acak 215 menghasilkan payable 15215. Jika 15215 sama dengan payable aktif pelanggan, kode diganti percobaan berikutnya.
6. **Claim.** Budi claim 150015, tempo tidak berubah. Admin konfirmasi verified amount 150015, invoice lunas, tempo maju 1 periode. Konfirmasi kedua tidak memajukan lagi. Admin konfirmasi verified amount 150000 ditolak.
7. **Double-pay.** Budi sudah lunas periode berjalan, membayar lagi 150015 dan terkonfirmasi, invoice prepaid periode berikutnya lunas, tempo maju 1 periode.
8. **Saldo persisten.** Invoice tertua base 150000. Bayar persisten 100000 menjadi saldo 100000, invoice tetap unpaid. Bayar lagi 60000, saldo menjadi 160000, invoice lunas 150000, sisa saldo 10000.
9. **Garansi.** `paid_until` 21 Januari 2027, garansi sampai 25 Januari 2027, tenggang isolir 3 hari. Tanggal 25 Januari 2027 cron isolir skip. Tanggal 26 Januari 2027 tanpa pembayaran baru, isolir jalan.
10. **Webhook dobel.** Event lunas yang sama dikirim 2 kali, voucher 1, invoice lunas 1 kali, `paid_until` maju 1 periode.
11. **Nominal mismatch.** Webhook invoice target nominal 149000 untuk invoice base 150000 masuk mismatch, invoice tetap unpaid, garansi tidak naik.
12. **Captive sekali tampil.** Password captive tampil di kunjungan pertama, refresh menampilkan pesan sudah ditampilkan, password tidak ada di JSON polling dan log.
13. **BurstCalc contoh emas.** Upload 5000 kbps, download 10000 kbps, rasio 200, threshold 75, limit-at 50, burst-time 8, priority 8 menghasilkan `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k`.
14. **Kanonik sama.** Nilai router `5000k/10000k 10000k/20000k 3750k/7500k 8s/8s 8 2500k/5000k` sama kanonik dengan contoh 13. Cek drift menjawab sinkron dan diff kosong.
15. **Apply konflik.** Modal membaca `rate-limit` kosong, orang lain mengisi profil sebelum apply, apply ditolak 409 dan nilai orang lain tidak tertimpa.
16. **Restore kosong.** Profil awal `rate-limit` kosong, apply contoh 13 sukses, restore mengembalikan kosong dan read-back kosong terverifikasi.
17. **Queue 6 field.** Apply queue mengubah `max-limit`, `burst-limit`, `burst-threshold`, `burst-time`, `limit-at`, `priority` sebagai 6 field terpisah. Queue dinamis ditolak.
18. **ZeroTier guard.** Request source allowlist ke `/admin/burst` boleh sesudah login. Request yang sama ke `/api/webhook/tripay` 403. Source member lain ke `/admin/login` 403 atau tidak terjangkau. Flag OFF membuat request ZeroTier 403 walaupun rule DNAT enabled.
19. **ODP merah sesudah hold.** ODP eligible 4, online 1, offline 3, persen 75. Status kuning tua kandidat, sesudah 20 detik bertahan menjadi merah, event `node_down` 1, notifikasi critical 1 per kanal. Pulih sebelum 20 detik membatalkan kandidat tanpa notifikasi.
20. **ODP kecil tidak merah.** ODP eligible 2, offline 2, persen 100. Status kuning tua, bukan merah, karena eligible di bawah 3.
21. **Denominator isolir.** ODP berisi 5 pelanggan, 2 isolir belum bayar, 3 eligible dan ketiganya online. Status hijau eligible 3. Pelanggan isolir tidak membuat ODP kuning.
22. **Garansi tetap eligible.** Pelanggan `paid_until` lewat tetapi garansi aktif dan offline dihitung eligible. Sesudah garansi lewat dan isolir jalan, ia keluar denominator.
23. **Polling gagal bukan down.** REST timeout 3 siklus: status pelanggan tidak berubah, banner data basi, node abu, `sync_putus` 1. REST pulih: `sync_pulih` 1, diff pertama ditandai pemulihan, tidak ada notifikasi massal.
24. **Secret baru belum terpetakan.** Username `dedi-baru` online di router, tidak ada di `customers`. Masuk belum terpetakan, tidak ada customer baru, denominator tidak berubah. Admin link ke customer Dedi, presence berpindah.
25. **Sesi ganda.** Budi 2 sesi aktif: online, `session_count=2`, tanda sesi ganda. Satu sesi putus: tetap online, tidak ada event offline.
26. **Suffix dan kode tampil.** ODP pertama wilayah Hujung Barat urut 3 tanpa tetangga dekat: `ODP-HUJUNG-BARAT-03`. ODP kedua dalam 30 meter wilayah sama: suffix A, kode `ODP-HUJUNG-BARAT-04A` jika urut berikutnya 4. Menghapus ODP pertama tidak mengubah kode ODP kedua.
27. **Waris wilayah.** Titik pelanggan baru 120 meter dari titik berwilayah Hujung Barat: wilayah terwarisi tanpa panggilan geocoder. Titik 2 kilometer dari titik mana pun: geocode dipanggil 1 kali. Admin koreksi manual, sinkron berikutnya tidak menimpa.
28. **Viewer ditolak menulis.** Viewer membuka `/admin/nodara` 200, `POST /admin/nodara/customers/9/assign` 403, `GET /admin/customers` 403, `GET /admin/burst` 403.
29. **Notifikasi dedup dan pulih.** Episode down yang sama menghasilkan 1 outbox per kanal. Down episode baru dalam cooldown 900 detik ditahan. Pulih episode pertama tetap terkirim walaupun cooldown belum lewat.
30. **Perawatan menahan notifikasi.** Node dalam mode perawatan menjadi merah: warna merah dan event tercatat, notifikasi tidak dikirim, badge perawatan tampil.
31. **Kepastian ONU tidak mengubah warna.** ODP contoh 19 eligible 4 offline 3, ketiganya punya ONU offline: status tetap merah sesudah hold dan kepastian `terkonfirmasi_onu`. Jika ketiganya ONU online: status tetap merah dan kepastian `bertentangan`. Tanpa ONU terhubung: kepastian `dugaan`.
32. **Rx lemah dan LOS.** Ambang lemah -25 dBm, LOS -27 dBm. Rx -24,0 normal, -25,0 weak dan event `onu_rx_lemah` 1, -26,5 tetap weak tanpa event baru, -27,0 los, kembali -24,5 normal dan event `onu_rx_pulih` 1.
33. **Walk gagal bukan ONU offline.** SNMP timeout 3 siklus: status ONU tidak berubah, OLT basi, `olt_sync_putus` 1. Walk pulih: `olt_sync_pulih` 1. ONU hilang dari walk 1 siklus tetap status lama, hilang siklus kedua menjadi offline dan event `onu_offline` 1.
34. **Korelasi MAC unik.** MAC ONU `AA:BB:CC:DD:EE:FF` sama dengan `caller_id` Budi dan unik di OLT dan router: terhubung `link_source='auto'`. MAC yang sama muncul di 2 ONU: tidak ada yang terhubung otomatis. Link manual Dedi tidak ditimpa korelasi otomatis Budi.
35. **Rate dan counter mundur.** Counter interface Budi naik 12.500.000 byte dalam 10 detik: rate 10.000.000 bps. Siklus berikutnya counter mundur karena interface dibuat ulang: rate 0 siklus itu, baseline diganti, tidak ada rate negatif.
36. **Endpoint statis tidak masuk denominator.** Endpoint kantor desa ber-ODP contoh 21 offline 2 siklus ping: event `endpoint_offline` 1, status ODP tetap hijau eligible 3.
37. **Operator terbatas.** Operator membuka `/admin/nodara/devices` 200, `POST /admin/nodara/ping` boleh, `POST /admin/nodara/olts` 403, `GET /admin/nodara/router-backups` 403, `GET /admin/customers` 403.
38. **Reboot ONU berflag.** `FEATURE_ONU_REBOOT=false`: `POST /admin/nodara/onus/21/reboot` 403. Flag ON tetapi community tulis kosong: 403. Flag ON dan community ada, konfirmasi nama salah: ditolak tanpa perintah SNMP.
39. **Backup router tanpa secret.** Backup manual sukses menghasilkan file `billas-1-20261224-023000.rsc`, SHA256 tercatat, isi file tidak memuat password user router, file remote di router sudah dihapus. Operator membuka daftar backup 403.
40. **Lisensi tidak mengunci.** Lisensi `max_olts=1` dan 1 OLT aktif: menambah OLT aktif kedua ditolak 409. Lisensi lalu kedaluwarsa: OLT existing tetap di-walk, billing tetap jalan, banner admin tampil, menambah OLT baru tetap ditolak sampai diperpanjang.

---

## Lampiran E. Peta Peleburan Nodara dan NMS ke Modul 11

Lampiran ini mencatat asal keputusan Modul 11 supaya tidak ada kemampuan Nodara dan NMS standalone yang hilang diam-diam dan tidak ada yang masuk tanpa keputusan. Revisi 1.4 melebur kemampuannya, revisi 1.5 menyinkronkan kontraknya ke Bab 10, 11, 12.11, 13, 14, 15, 16, 17.6, 18, dan lampiran ini.

| Kemampuan Nodara standalone | Di Billas v1.0 | Catatan |
|---|---|---|
| Polling sesi PPPoE aktif REST 10 detik adaptif | Modul 11 §12.11 | Sama, ditambah diff tulis hanya perubahan |
| Sinkron secret 600 detik | Modul 11 §12.11 | Sama |
| Status ODP hijau kuning merah, agregasi ODC PON OLT | Modul 11 §4.11 dan §12.11 | Ambang sama: merah 75 persen, kuning tua 50 persen, minimal 3, hold 20 detik, burst 120 detik |
| Denominator exclude isolir dan disable | Modul 11 §4.11 | Diperkuat: membaca status isolir dan garansi billing langsung, tanpa sinkronisasi antar-app |
| Topologi dan peta GPS Leaflet | Modul 11 Bab 15 | Leaflet di-vendor, bukan CDN, karena CSP dan offline browser |
| Mentitik klik, GPS, paste | Modul 11 §12.11 | GPS hanya HTTPS, paste untuk ZeroTier HTTP |
| Waris wilayah 300 meter, geocode cache | Modul 11 §12.11 | Sama, koordinat geocoder dibulatkan 4 desimal |
| Suffix 30 meter, kode tampil ODP | Modul 11 §12.11 | Sama, urut wilayah tidak dihitung ulang |
| Event log 90 hari | Modul 11 §14.6 | Sama, pembersihan bertahap |
| Notifikasi Telegram dan webhook, outbox, cooldown | Modul 11 §12.11 | Sama, secret hanya env |
| Import dan export CSV titik | Modul 11 Bab 13 | Sama, laporan baris gagal dan formula dinetralkan |
| Role viewer | Modul 11 Bab 13 dan 16 | Diperjelas: hanya baca Modul 11, bukan billing |
| Role operator | Modul 11 Bab 13 dan 16 | Dari NMS: baca monitoring plus ping, link ONU, reboot ONU berflag |
| Telemetri MikroTik, rate DL/UL, resource, WAN | Modul 11 §12.11 | Dari NMS: API binary read-only user `nodara-read`, bukan koneksi dan kredensial kedua |
| Riwayat trafik harian | Modul 11 §12.11 | Dari NMS: tabel `bw_daily`, flush maksimal 1 kali per menit |
| Ping situs dan ping manual | Modul 11 §12.11 | Dari NMS: dari router lewat API binary policy `test`, bukan shell |
| Klien IP statis | Modul 11 §12.11 | Dari NMS: ping atau counter queue, tidak masuk denominator |
| OLT SNMP, ONU, daya optik Rx | Modul 11 §12.11 | Dari NMS: profil berlabel verifikasi fixture, GPON belum diklaim |
| Korelasi ONU ke pelanggan | Modul 11 §12.11 | Dari NMS: MAC unik otomatis, manual selalu menang |
| Sebab offline dan kepastian node | Modul 11 §12.11 | Baru dari peleburan: warna tetap dari PPPoE, ONU memberi label |
| Backup konfigurasi RouterOS | Modul 11 §12.11 | Dari NMS: berflag OFF, export tanpa secret, tanpa route restore |
| Lisensi dan mode demo | Modul 11 §12.11 | Dari NMS: lisensi opsional tidak mengunci, demo hanya non-produksi |
| File state JSON dan akun bawaan NMS | **Tidak dipakai** | State di SQLite dan memori kolektor, tidak ada akun bawaan |
| Database monitoring terpisah dan sinkronisasi billing | **Tidak dipakai** | 1 database Billas, denominator membaca tabel billing langsung |
| Auto-create customer dari secret | **Tidak dipakai** | Secret baru masuk belum terpetakan, admin yang menghubungkan |
| Email, WhatsApp, ntfy | §21.4 sesudah v1.0 | Memakai outbox yang sama kelak |

---

*Akhir dokumen Billas Go v1.0 Revisi 1.5 Sinkronisasi Kontrak Monitoring Terpadu Nodara-NMS. 1 app: billing, BurstCalc, remote privat ZeroTier test, dan monitoring terpadu Nodara-NMS. Deploy MikroTik container manual: remote-image satu tag multi-arch, tar fallback, tanpa YAML app.*

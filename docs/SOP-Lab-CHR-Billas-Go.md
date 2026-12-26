# SOP Lab CHR — Billas-Go di VMware Workstation (Windows)

**Status**: dokumen operasional lab — tutorial lengkap **dari nol** sampai *rantai uji emas*.
**Dibuat**: 2026-12-26. **Basis versi**: RouterOS CHR 7.24.8 (stable/longTerm), VMware Workstation Pro 17.x, repo Billas-Go v0.4.0 (`main`, skema `user_version=2`).
**Audiens**: operator RTRWNET yang membangun lab sendiri di PC Windows, tanpa menyentuh perangkat produksi (OLT + MikroTik produksi tetap *read-only by policy*).
**Yang dibuka dokumen ini**: semua butir status implementasi berlabel **MENUNGGU PERANGKAT** (Fase 8 dan 16–19: spike RouterOS API lab, spike REST `nodara-read` termasuk tolak-tulis, walk OLT + fixture profil, ZeroTier §17.8.6, restore drill, ukur size/RAM). Pemetaan butir → latihan ada di **Lampiran B**.

> **Label kejujuran** (mengikuti aturan Bab 22):
> - **[REPO]** = fakta dibaca langsung dari kode/dokumen repo ini.
> - **[MANUAL]** = fakta dari manual resmi RouterOS (manual.mikrotik.com) / dokumentasi VMware.
> - **[SPIN]** = asumsi yang wajib diverifikasi saat lab; catat hasilnya ke `docs/STATUS-IMPLEMENTASI.md`.

---

## Daftar isi

1. [Prasyarat](#1-prasyarat)
2. [Aturan besi lab](#2-aturan-besi-lab)
3. [Topologi dan rencana IP](#3-topologi-dan-rencana-ip)
4. [Instal VMware Workstation Pro di Windows](#4-instal-vmware-workstation-pro-di-windows)
5. [Membuat jaringan virtual VMnet2 dan VMnet3](#5-membuat-jaringan-virtual-vmnet2-dan-vmnet3)
6. [VM CHR-1 — router utama + host container](#6-vm-chr-1--router-utama--host-container)
7. [VM CHR-2 — router kedua (klien PPPoE)](#7-vm-chr-2--router-kedua-klien-pppoe)
8. [VM Lubuntu — workstation admin](#8-vm-lubuntu--workstation-admin)
9. [Mengaktifkan container di CHR-1](#9-mengaktifkan-container-di-chr-1)
10. [Menyediakan image Billas-Go](#10-menyediakan-image-billas-go)
11. [Deploy Billas-Go sebagai container](#11-deploy-billas-go-sebagai-container)
12. [Konfigurasi router untuk integrasi Billas](#12-konfigurasi-router-untuk-integrasi-billas)
13. [Rantai uji emas](#13-rantai-uji-emas)
14. [Snapshot dan siklus ulang lab](#14-snapshot-dan-siklus-ulang-lab)
15. [Troubleshooting](#15-troubleshooting)
16. [Teardown](#16-teardown)
- [Lampiran A — Cheat sheet perintah](#lampiran-a--cheat-sheet-perintah)
- [Lampiran B — Pemetaan butir "MENUNGGU PERANGKAT" ke latihan lab](#lampiran-b--pemetaan-butir-menunggu-perangkat-ke-latihan-lab)
- [Lampiran C — Referensi](#lampiran-c--referensi)

---

## 1. Prasyarat

### 1.1 Perangkat keras

| Kebutuhan | Minimum | Disarankan |
|---|---|---|
| PC Windows 10/11 64-bit | ya | ya |
| RAM | 8 GB (lab akan sempit) | 16 GB |
| Disk kosong | 25 GB | 60 GB (ada ruang snapshot) |
| CPU | VT-x/AMD-V aktif di BIOS | VT-x/AMD-V + 4 core |

Estimasi RAM 3 VM: CHR-1 2 GB + CHR-2 1 GB + Lubuntu 3 GB ≈ **6 GB**, ditambah Windows + browser. Di 8 GB lab tetap bisa jalan dengan menurunkan Lubuntu ke 1,5 GB.

### 1.2 Unduhan (siapkan semua sebelum mulai)

| Bahan | Sumber | Keterangan |
|---|---|---|
| VMware Workstation Pro 17.x | `https://support.broadcom.com` (My Downloads → VMware Workstation Pro; perlu akun gratis) | Sejak Mei 2024 gratis untuk penggunaan pribadi, dan sejak Nov 2024 gratis juga untuk penggunaan komersial/edukasi — tanpa kunci lisensi. **[MANUAL]** |
| Image CHR `.vmdk.zip` (x86_64) | `https://mikrotik.com/download/chr` | Pilih channel **stable** atau **longTerm**, unduh `chr-<versi>.vmdk.zip` (contoh saat dokumen ini dibuat: `chr-7.24.8.vmdk.zip`, ±43 MB). Ini adalah *disk image*, bukan installer. **[MANUAL]** |
| Paket `container` RouterOS `.npk` | `https://mikrotik.com/download` → pilih arsitektur **x86** → **Extra Packages** → `container-<versi>-x86_64.npk` | Versi `.npk` **wajib sama persis** dengan versi RouterOS CHR yang diunduh. **[MANUAL]** |
| ISO Lubuntu 24.04 LTS (64-bit) | `https://lubuntu.me/downloads` | Workstation admin (browser, curl, snmpsim). Ubuntu Server juga bisa jika tidak butuh GUI. |
| Winbox untuk Windows | `https://mikrotik.com/download` | Manajemen CHR dari host. |
| (Opsional) Git for Windows + Go 1.26+ | `https://git-scm.com`, `https://go.dev/dl` | Untuk *restore drill* dan build binary di Windows (CLI `restore-check`). |

### 1.3 Koneksi internet

Lab butuh internet untuk: pull image container, `apt install` di Lubuntu, dan latihan ZeroTier. Pull image dari registry adalah arah *download* — pada lisensi CHR **free** arah download **tidak dibatasi**; yang dibatasi 1 Mbit/s hanya arah *kirim* per antarmuka. **[MANUAL]**

---

## 2. Aturan besi lab

1. **Kredensial produksi tidak pernah masuk lab.** Tidak ada IP publik produksi, password router produksi, atau payload QRIS produksi di VM lab. Semua password di dokumen ini adalah password lab baru.
2. **`APP_ENV=development` di lab.** Simulator Modul 6 dan API Tester Modul 7 punya *production guard* — di production mereka butuh izin eksplisit (`WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION` / `API_TESTER_ALLOW_IN_PRODUCTION`); di development tidak. **[REPO]**
3. **Lab tidak di-port-forward ke internet.** UI Billas lab hanya di VMnet host-only / ZeroTier.
4. **Snapshot sebelum eksperimen destruktif** (ubah skema, uji isolir, uji restore).
5. **Semua hasil [SPIN] dicatat** ke `docs/STATUS-IMPLEMENTASI.md` (aturan Bab 22: catatan dulu di dokumen, kode mengikuti dokumen).
6. **`MONITORING_DEMO` hanya untuk melihat UI.** Demo tidak menulis DB dan tidak boleh dipakai sebagai bukti test perangkat. **[REPO]**
7. **Data pelanggan di lab adalah data palsu** (nama/uji01, dst.) — jangan pernah impor CSV pelanggan nyata ke lab.

---

## 3. Topologi dan rencana IP

### 3.1 Diagram

```
                        INTERNET
                           │
                    VMnet8 (NAT bawaan VMware)
                           │
                    ether1 ┌──────────────────────────┐
                           │  VM CHR-1  "chr1-lab"   │  RouterOS utama + host container
                           │  + veth1 → billas        │
                           │  + disk2 8 GB ext4       │
              ether2 ┌─────┴──────────┐ ether3
                     │                │
           VMnet2 (host-only)   VMnet3 (host-only)
            10.66.60.0/24         10.66.61.0/24
                     │                │
        ┌────────────┴───┐    ┌───────┴──────────────┐
        │ Windows host   │    │ VM CHR-2 "chr2-lab"  │
        │ VMnet2 .1      │    │ ether1 10.66.61.2/24 │
        │ VMnet3 .1      │    │ PPPoE client uji    │
        └────────────┬───┘    └──────────────────────┘
                     │
        ┌────────────┴────────────┐
        │ VM Lubuntu "lub-lab"    │
        │ 10.66.60.20/24          │
        │ gw 10.66.60.254 (CHR-1) │
        │ snmpsim · browser · ZT  │
        └─────────────────────────┘
```

### 3.2 Rencana IP

| Perangkat | Antarmuka | IP | Catatan |
|---|---|---|---|
| Windows host | adaptir VMnet2 | `10.66.60.1` | Diberi otomatis oleh VMware (host selalu `.1` pada host-only). Cek `ipconfig`. |
| Windows host | adaptir VMnet3 | `10.66.61.1` | idem |
| CHR-1 | ether1 | DHCP client (VMnet8 NAT) | Jalur keluar internet |
| CHR-1 | ether2 | `10.66.60.254/24` | LAN lab + gateway Lubuntu |
| CHR-1 | ether3 | `10.66.61.254/24` | Link ke CHR-2 (PPPoE jalan di atas L2 ini) |
| CHR-1 | veth1 (sisi router) | `172.18.0.1` | Sesuai default repo `MIKROTIK_HOST=172.18.0.1`. **[REPO]** |
| Container billas | (sisi kontainer) | `172.18.0.2` | Sesuai `deploy/mikrotik/nodara-read.rsc`. **[REPO]** |
| CHR-2 | ether1 | `10.66.61.2/24` | Manajemen Winbox dari host |
| CHR-2 | pppoe-out1 | dari pool `10.77.0.10-99` | Sesi PPPoE lab |
| Lubuntu | NIC 1 | `10.66.60.20/24` | Gateway `10.66.60.254` → internet lewat CHR-1 (latih masquerade asli) |
| Jaringan ZeroTier | zt-lab | bebas, contoh `10.147.0.0/24` | Diatur di my.zerotier.com saat latihan §13.5 |

### 3.3 Catatan lisensi CHR (free)

CHR baru berjalan di lisensi **free tanpa batas waktu**: tiap antarmuka **maksimal mengirim 1 Mbit/s**, arah terima tidak dibatasi. **[MANUAL]** Konsekuensi di lab:

- Pull image = download → tidak kena batas 1 Mbit/s.
- UI Billas diakses dari host = trafik *kirim* dari CHR-1 → kena 1 Mbit/s → cukup untuk UI/JSON/SSE, jangan dipakai mengukur throughput.
- Latihan PPPoE hanya uji fungsional (login, isolir, secret) — bukan benchmark. Kalau mau throughput penuh: trial 60 hari atau lisensi P1/P10/P-Unlimited dari akun mikrotik.com.

---

## 4. Instal VMware Workstation Pro di Windows

1. **Cek virtualisasi aktif**: buka Task Manager → tab *Performance* → CPU → baris **Virtualization: Enabled**. Kalau *Disabled*, aktifkan Intel VT-x/AMD-V di BIOS/UEFI.
2. **Unduh** Workstation Pro 17.x dari portal Broadcom (daftar akun gratis → *My Downloads* → *VMware Workstation Pro*). Alternatif resmi: halaman product VMware (`vmware.com/products/desktop-hypervisor/workstation-and-fusion`) yang mengarah ke portal yang sama.
3. **Instal** dengan opsi default (`Typical`). Biarkan *Add to PATH* tercentang.
4. Jalankan VMware Workstation sekali untuk menyelesaikan wizard awal (user experience settings).

**Catatan Hyper-V/WSL2** **[MANUAL]**: jika Windows Anda memakai Hyper-V, WSL2, atau Docker Desktop, VMware 17 tetap bisa jalan (mode *Windows Hypervisor Platform*) tetapi performa VM lebih rendah. Untuk lab ini tidak masalah; jangan sampai mematikan Hyper-V hanya demi lab. Fitur Windows *Virtualization Based Security / Memory Integrity* boleh dibiarkan aktif — kalau VM terasa sangat lambat, coba matikan sementara.

---

## 5. Membuat jaringan virtual VMnet2 dan VMnet3

Semua jaringan internal lab pakai **host-only** agar terisolasi dari LAN rumah/kantor.

1. Jalankan **Virtual Network Editor** (Menu Start → *Virtual Network Editor*), klik **Change Settings** dan setujui UAC (butuh admin).
2. Klik **Add Network** → pilih `VMnet2` → jenis **Host-only**:
   - *Subnet IP*: `10.66.60.0`, *Subnet mask*: `255.255.255.0`
   - **Hapus centang** "Use local DHCP service to distribute IP addresses to VMs" (IP di lab diatur manual / oleh CHR-1)
   - Pastikan "Connect a host virtual adapter to this network" tercentang → Windows mendapat adaptir `VMware Network Adapter VMnet2` beralamat `10.66.60.1`.
3. Klik **Add Network** → pilih `VMnet3` → **Host-only**:
   - *Subnet IP*: `10.66.61.0`, *Subnet mask*: `255.255.255.0`
   - DHCP **off**, host adapter **on** (Windows dapat `10.66.61.1`).
4. **Apply** → **OK**.
5. Verifikasi di Windows: `ipconfig` — harus muncul dua adaptir `VMware Network Adapter VMnet2` (`10.66.60.1`) dan `VMnet3` (`10.66.61.1`).

> Jika `VMnet2`/`VMnet3` sudah terpakai oleh aplikasi lain, angka VMnet bebas dipilih — yang penting subnet `10.66.60.0/24` dan `10.66.61.0/24` sesuai rencana IP, dan Anda konsisten di semua langkah berikutnya.

---

## 6. VM CHR-1 — router utama + host container

### 6.1 Unduh dan ekstrak image CHR

1. Buka `https://mikrotik.com/download/chr`, pilih channel **stable** (atau **longTerm**), unduh `chr-<versi>.vmdk.zip`.
2. Ekstrak ZIP (butuh 7-Zip/ekstraktor ZIP bawaan Windows) → dapat `chr-7.24.8.vmdk`.
3. Buat folder kerja, misal `D:\VM\lab-billas\chr1\`, dan letakkan `.vmdk` di sana. Sekalian siapkan folder `D:\VM\lab-billas\files\` untuk `.npk` container (langkah 9).

### 6.2 Membuat VM

1. VMware Workstation → **File → New Virtual Machine** → pilih **Custom (advanced)** → Next.
2. Hardware Compatibility: **Workstation 17.x** → Next.
3. Guest OS: **I will install the operating system later** → Next.
4. Guest Operating System: **Linux**, Version: **Other Linux 5.x kernel 64-bit** → Next. (Jenis guest hanya memengaruhi default hardware; RouterOS tidak butuh VMware Tools.)
5. Name: `CHR-1`; Location: `D:\VM\lab-billas\chr1` → Next.
6. Processors: **2**; Memory: **2048 MB**. (Rumus resmi RAM CHR ≈ `512 + 8×CPU×(NIC-1)` MiB; 2 GB memberi ruang untuk tarik/dekompresi image container. **[MANUAL]**)
7. Network Type: pilih **Use network address translation (NAT)** dulu (akan diatur ulang di langkah 10) → Next.
8. I/O Controller Type: pilih **SATA** (teruji luas untuk CHR; LSI Logic SAS juga dilaporkan jalan, tetapi SATA paling aman) → Next.
9. Virtual Disk Type: **SATA** → Next.
10. Select a Disk: **Use an existing virtual disk** → Next → arahkan ke `chr-7.24.8.vmdk` → pilih **Keep existing format** bila ditanya.
11. **Customize Hardware** sebelum Finish:
    - Hapus device yang tidak terpakai: Printer, Sound Card (opsional, hanya untuk kerapian).
    - **Network Adapter** (yang pertama): klik **Customize**/Advanced → pilih **Custom: Specific virtual network** → **VMnet8 (NAT)**. Ini calon `ether1`.
    - **Add → Network Adapter** → Custom: **VMnet2** → (calon `ether2`).
    - **Add → Network Adapter** → Custom: **VMnet3** → (calon `ether3`).
    - **Add → Hard Disk** → SATA, **8 GB**, nama default (ini disk data container, nanti diformat ext4) → Finish.
12. Tutup dialog → **Close** → **Finish**.

Struktur akhir CHR-1: 2 vCPU / 2 GB RAM / 3 NIC (VMnet8, VMnet2, VMnet3) / 2 disk (vmdk CHR + disk 8 GB SATA).

> Catatan pemetaan NIC: RouterOS memberi nama `ether1..ether3` sesuai urutan PCI. Urutan adapter di VMware umumnya mengikuti urutan penambahan, tetapi **wajib diverifikasi** setelah boot dengan melihat MAC address di `/interface print` dibanding label adapter di VM Settings (klik adapter → Advanced → lihat MAC; sesuaikan konfigurasi IP bila urutannya berbeda).

### 6.3 Boot pertama, password, lisensi

1. **Power on** VM CHR-1. Konsol VMware akan menampilkan prompt `MikroTik login`.
2. Login: user `admin`, password **kosong** (tekan Enter).
3. Sistem langsung meminta password baru — isi password admin lab yang kuat (mis. `LabAdmin!CHR1`).
4. Cek lisensi: `/system license print` → level `free` (1 Mbit/s kirim/antarmuka). **[MANUAL]** Tidak perlu registrasi untuk free.
5. Cek versi dan arsitektur: `/system resource print` → pastikan `version: 7.24.8` dan `architecture-name: x86_64` — versi inilah yang menentukan `.npk` container yang diunduh (harus sama persis).

### 6.4 Konfigurasi dasar CHR-1

Lakukan via konsol VMware (atau dari Winbox host setelah ether2 aktif — Winbox connect ke `10.66.60.254`).

```
/system identity set name=chr1-lab

# ether1 = WAN (NAT VMware)
/ip dhcp-client add interface=ether1 disabled=no

# DNS
/ip dns set servers=8.8.8.8,1.1.1.1 allow-remote-requests=yes

# LAN lab (ether2) dan link CHR-2 (ether3)
/ip address add address=10.66.60.254/24 interface=ether2 comment="LAN lab"
/ip address add address=10.66.61.254/24 interface=ether3 comment="link chr2"

# Internet keluar untuk LAN lab + kontainer (masquerade lewat WAN)
/ip firewall nat add chain=srcnat action=masquerade out-interface=ether1 comment="lab ke internet"

# DHCP server untuk Lubuntu (realistis seperti pelanggan rtrwnet)
/ip pool add name=lab-lan ranges=10.66.60.50-10.66.60.99
/ip dhcp-server add name=lab-lan interface=ether2 address-pool=lab-lan disabled=no
/ip dhcp-server network add address=10.66.60.0/24 gateway=10.66.60.254 dns-server=10.66.60.254 comment="LAN lab"

# NTP supaya log/tanggal konsisten
/system ntp client set enabled=yes servers=time.cloudflare.com
```

Verifikasi: `ping 8.8.8.8` dari CHR-1 harus replay. (Jika gagal: cek `/ip dhcp-client print` — ether1 dapat IP dari VMnet8?)

> CHR segar **tidak punya aturan firewall filter** (semua diterima) — itu normal dan cukup untuk lab. Jangan matikan service `winbox`; Winbox dari host dipakai di semua langkah berikutnya.

### 6.5 Snapshot 1

VMware: klik kanan tab CHR-1 → **Snapshot → Take Snapshot** → nama: `01-chr1-dasar`. Snapshot adalah tombol "ulang lab" Anda (§14).

---

## 7. VM CHR-2 — router kedua (klien PPPoE)

1. Buat VM dengan langkah yang sama seperti §6.2, dengan perbedaan:
   - Name: `CHR-2`, folder `D:\VM\lab-billas\chr2`.
   - RAM **1024 MB**, 1 vCPU.
   - **Satu** Network Adapter: Custom **VMnet3** (calon `ether1`).
   - Hanya disk CHR (tanpa disk tambahan).
2. Boot → login `admin` (kosong) → set password (`LabAdmin!CHR2`).
3. Konfigurasi:

```
/system identity set name=chr2-lab
/ip address add address=10.66.61.2/24 interface=ether1 comment="manajemen lab"
/ip dns set servers=10.66.61.254 allow-remote-requests=yes
```

CHR-2 sengaja **tanpa internet** — perannya hanya klien PPPoE + perangkat yang dimonitor. Konek Winbox dari host ke `10.66.61.2`.

4. Snapshot: `01-chr2-dasar`.

---

## 8. VM Lubuntu — workstation admin

### 8.1 Instal

1. **File → New Virtual Machine** → **Typical** → *Installer disc image file (iso)* → pilih ISO Lubuntu 24.04 → Next.
2. Full name `lab`, username `lab`, password lab (mis. `LabAdmin!Lub`).
3. Name VM: `LUB-LAB`; disk 40 GB (tidak preallocate).
4. Sebelum power on: **Customize Hardware** → Memory **3072 MB**, Processors **2** → **Network Adapter** → Custom: **VMnet2**.
5. Power on → ikuti installer Lubuntu (pilih *Normal installation*; timezone Asia/Jakarta).
6. Setelah masuk desktop, pastikan dapat IP dari DHCP CHR-1: IP seharusnya `10.66.60.x`, gateway `10.66.60.254`. Buka browser → `https://lubuntu.me` harus terbuka (internet via CHR-1 — ini juga membuktikan masquerade bekerja). Jika ingin IP tetap, set manual `10.66.60.20/24` di NetworkManager.

### 8.2 Perkakas lab

Buka terminal (Ctrl+Alt+T):

```bash
sudo apt update
sudo apt install -y curl openssh-server open-vm-tools open-vm-tools-desktop python3-pip
# snmpsim untuk latihan OLT (§13.3)
sudo pip3 install --break-system-packages snmpsim
# verifikasi
snmpsimd --version
```

> Nama paket snmpsim di pip: `snmpsim` (klasik). Jika gagal, alternatif: `pip3 install snmpsim-lextudioio` (fork dengan pemeliharaan aktif) — parameternya sama.

Lubuntu akan dipakai untuk: browser ke UI Billas, `curl` ke endpoint simulator/health, menjalankan **snmpsim** sebagai OLT palsu, dan anggota ZeroTier.

Snapshot: `01-lub-dasar`.

---

## 9. Mengaktifkan container di CHR-1

Tiga langkah, **urutannya wajib**: paket → device-mode → disk.

### 9.1 Pasang paket `container` [MANUAL]

1. Unduh `container-7.24.8-x86_64.npk` (versi **sama persis** dengan RouterOS CHR-1) dari `https://mikrotik.com/download` → arsitektur **x86** → **Extra Packages**. Letakkan di folder host `D:\VM\lab-billas\files\`.
2. Buka **Winbox** (host) → konek `10.66.60.254` (user `admin`).
3. **Files** → tombol **Upload** → pilih `.npk` → tunggu sampai selesai.
4. Reboot: `/system reboot`. Saat boot, paket terpasang otomatis.
5. Verifikasi:

```
/system package print
```

   Baris `container` harus tampil `enabled` tanpa flag disabled.

### 9.2 Aktifkan device-mode container — PENTING: power cycle, bukan reboot [MANUAL]

```
/system device-mode/update container=yes
```

Aturan dari manual RouterOS: konfirmasi perubahan device-mode harus dilakukan **dalam 5 menit** dengan menekan tombol reset/mode, atau mematikan lalu menyalakan daya. **Pada CHR: hentikan lalu jalankan ulang VM-nya** (dari VMware: `Shut Down Guest`/`Power Off`, lalu `Power On`). **Reboot biasa (soft) justru MEMBATALKAN perubahan.**

Verifikasi setelah VM menyala kembali:

```
/system device-mode print
```

`container: yes` → benar. Jika masih `no`, ulangi: jalankan perintah update lagi lalu segera power cycle VM.

### 9.3 Format disk data ext4

1. Di VMware CHR-1 (harus dalam keadaan mati atau boleh jalan — SATA hot-plug umumnya dideteksi) disk SATA 8 GB sudah terpasang sejak §6.2.
2. Di CHR-1 lihat nama disk:

```
/disk print
```

   Disk 8 GB muncul dengan slot semacam `sata2` (nama bisa beda; yang penting ukurannya 8 GiB, tanpa sistem file).
3. Format sebagai ext4:

```
/disk format sata2 file-system=ext4 label=container-data
```

   (Jika nama argumen ditolak di versi Anda, jalankan `/disk format` tanpa parameter untuk melihat bantuan, atau pakai Winbox: **System → Disks** → pilih disk → **Format Disk** → filesystem `ext4`, label `container-data`.)
4. Setelah selesai, `/disk print` menampilkan disk berstatus *mounted* dengan mount-point `disk1`. Folder ini muncul di Winbox **Files** sebagai `disk1/`.

### 9.4 Snapshot 2

`02-chr1-container-siap` pada CHR-1.

---

## 10. Menyediakan image Billas-Go

Image produksi repo: `ghcr.io/Randy122-reso/billas-go:<tag>` (multi-arch amd64+arm64, base **scratch**) plus varian `<tag>-debug` (Alpine, binary sama). **[REPO]** Build CI dijalankan **hanya saat tag `v*`** di-push ke `main` — sampai ada tag, image belum ada di GHCR. Pilih salah satu opsi:

### 10.1 Opsi A (disarankan) — build via CI lalu pull dari GHCR

1. Buat tag rilis dari `main`, contoh: `v0.4.1`, push tag tersebut (atau buat Release di web GitHub). CI `.github/workflows/build-push.yml` otomatis: vet + test → build & push `ghcr.io/Randy122-reso/billas-go:v0.4.1` dan `...:v0.4.1-debug`. **[REPO]**
2. Set **paketnya public** (anonim bisa pull): GitHub → profil → tab **Packages** → `billas-go` → *Package settings* → *Change visibility* → **Public**. (Jika ingin tetap privat: siapkan PAT scope `read:packages`, lalu isi `username`/`password` di `/container/config` — properti ini ada di RouterOS. **[MANUAL]**)
3. Catat nama image untuk langkah 11: `randy122-reso/billas-go:v0.4.1` (path GHCR efektif *lowercase*).

### 10.2 Opsi B — registry lokal di VM Lubuntu (tanpa GHCR)

1. Di Lubuntu pasang Docker: `sudo apt install -y docker.io` lalu `sudo usermod -aG docker $USER` (logout/login).
2. Jalankan registry lokal:

```bash
sudo docker run -d --name registry --restart unless-stopped -p 5000:5000 registry:2
```

3. Di PC host dengan Docker Desktop (WSL2): `git clone` repo, build, push:

```powershell
git clone https://github.com/Randy122-reso/Billas-Nodara-NMS.git
cd Billas-Nodara-NMS
docker build -f docker/Dockerfile -t 10.66.60.20:5000/billas-go:lab .
# izinkan registry tanpa TLS di Docker Desktop: Settings → Docker Engine → tambahkan
#   "insecure-registries": ["10.66.60.20:5000"]  → Apply & Restart
docker push 10.66.60.20:5000/billas-go:lab
```

4. Di CHR-1, registry yang dipakai container diatur global: `/container/config set registry-url=http://10.66.60.20:5000` dan tambahkan `check-certificate=no` pada `/container add` (registry HTTP tanpa TLS).

### 10.3 Opsi C (eksperimental) — arsip file tanpa registry

RouterOS bisa membuat container dari arsip image (`/container add file=...`, format sejenis `podman save`):

```powershell
docker build -f docker/Dockerfile -t billas-go:lab .
docker save billas-go:lab -o billas-go-lab.tar
```

Upload `billas-go-lab.tar` ke CHR-1 via Winbox Files, lalu `/container add file=billas-go-lab.tar ...` (properti lain sama dengan §11.4). **[SPIN]** Kompatibilitas format arsip `docker save` di RouterOS belum teruji — kalau gagal ekstrak, kembali ke Opsi A/B.

> Ketiga opsi menghasilkan image dengan `ENTRYPOINT /billas` + `CMD serve`, port 8080, `VOLUME /data` — kontrak sama dengan `docker-compose.yml` produksi. **[REPO]**

---

## 11. Deploy Billas-Go sebagai container

Semua perintah di CHR-1. Kontrak repo yang dipegang di bagian ini: binary `/billas`, subcommand `serve|migrate|healthcheck|admin-create|backup|cron-run|qris-inspect|qris-assign-fixed-codes|restore-check|nodara-poll-once|olt-poll-once|router-backup-run|license-status`; `serve` selalu menjalankan migrate idempotent saat boot; health endpoint `/health`; status Modul 11 di `/ready`. **[REPO]**

### 11.1 Antarmuka veth

```
/interface/veth add name=veth1 address=172.18.0.2/24 gateway=172.18.0.1 comment="billas: address=IP kontainer, gateway=IP router"
```

Semantik resmi veth **[MANUAL]**: `address` = IP yang **didapat kontainer**, `gateway` = alamat **RouterOS di sisi veth** (jadi kontainer mendapat `172.18.0.2/24` dan rute default via `172.18.0.1`). Ini persis cocok dengan default repo (`MIKROTIK_HOST=172.18.0.1`) dan IP kontainer `172.18.0.2` di `deploy/mikrotik/*.rsc`. **[REPO]**

Kontainer keluar internet (paling sering dilupakan):

```
/ip firewall nat add chain=srcnat action=masquerade src-address=172.18.0.0/24 out-interface=ether1 comment="kontainer ke internet"
```

### 11.2 Daftar environment `billas-lab`

Prinsip: **`APP_ENV=development`** supaya *production guard* Modul 6/7 tidak meminta izin tambahan. Enam env pertama **wajib** agar lolos `Validate()` **[REPO]**: `SESSION_SECRET` (tidak boleh kosong), `ENCRYPTION_KEY` (base64 tepat 32 byte — `openssl rand -base64 32`), `CRON_TOKEN` (wajib karena cron aktif + ticker internal OFF), plus 1 kredensial gateway mana pun untuk memenuhi validasi `FEATURE_PPPOE_QRIS_UNIQUE` (di lab: kunci sandbox Midtrans dummy).

Generate tiga nilai acak di **Lubuntu**: `openssl rand -base64 32` (untuk ENCRYPTION_KEY), `openssl rand -hex 24` (SESSION_SECRET, CRON_TOKEN). Catat hasilnya, lalu di CHR-1:

```
/container envs add list=billas-lab key=APP_ENV value=development
/container envs add list=billas-lab key=APP_URL value=http://10.66.60.254:8080
/container envs add list=billas-lab key=TZ value=Asia/Jakarta
/container envs add list=billas-lab key=LOG_LEVEL value=info
/container envs add list=billas-lab key=DB_PATH value=/data/billas.db
/container envs add list=billas-lab key=APP_LISTEN_PORT value=8080

# WAJIB — tiga nilai acak dari openssl di atas:
/container envs add list=billas-lab key=SESSION_SECRET value=<acak-hex-48karakter>
/container envs add list=billas-lab key=ENCRYPTION_KEY value=<base64-32byte-dari-openssl>
/container envs add list=billas-lab key=CRON_TOKEN value=<acak-32karakter>

# Gateway pembayaran lab (dummy, sandbox):
/container envs add list=billas-lab key=PAYMENT_DEFAULT_GATEWAY value=qris_static
/container envs add list=billas-lab key=MIDTRANS_MODE value=sandbox
/container envs add list=billas-lab key=MIDTRANS_SERVER_KEY value=SB-Mid-server-LAB-DUMMY-12345

# Modul 6 simulator + Modul 7 API tester (lihat §2 aturan besi):
/container envs add list=billas-lab key=FEATURE_WEBHOOK_SIMULATOR value=true
/container envs add list=billas-lab key=WEBHOOK_SIMULATOR_MODE value=bypass
/container envs add list=billas-lab key=FEATURE_API_TESTER value=true
/container envs add list=billas-lab key=API_TESTER_MODE value=sandbox

# Eksekutor perangkat (tulis, hotspot/PPPoE push) — user dibuat di §12.1:
/container envs add list=billas-lab key=MIKROTIK_HOST value=172.18.0.1
/container envs add list=billas-lab key=MIKROTIK_PORT value=8728
/container envs add list=billas-lab key=MIKROTIK_USER value=billing-api
/container envs add list=billas-lab key=MIKROTIK_PASS value=<password-billing-api>

# Modul 11 REST read-only (user dibuat di §12.1):
/container envs add list=billas-lab key=NODARA_REST_SCHEME value=https
/container envs add list=billas-lab key=NODARA_REST_PORT value=443
/container envs add list=billas-lab key=NODARA_REST_USER value=nodara-read
/container envs add list=billas-lab key=NODARA_REST_PASS value=<password-nodara-read>
/container envs add list=billas-lab key=NODARA_REST_TLS_INSECURE value=true

# Bootstrap admin pertama (dipakai sekali di §11.5, boleh dihapus setelah itu):
/container envs add list=billas-lab key=ADMIN_USERNAME value=admin
/container envs add list=billas-lab key=ADMIN_PASSWORD value=LabAdmin!Billas2026

# Lab: matikan geocode server-side (image scratch tanpa bundle CA → panggilan
# HTTPS keluar dari kontainer bisa gagal verifikasi TLS). Peta tile dimuat
# browser host, jadi tidak terpengaruh. [SPIN]
/container envs add list=billas-lab key=NODARA_GEOCODE_ENABLED value=false
```

> Catatan: `WEBHOOK_SIMULATOR_MODE=sign` menuntut minimal 1 secret gateway terisi (dummy Midtrans di atas sudah memenuhi) sehingga webhook sintetis ditandatangani seperti aslinya; `bypass` melewati tanda tangan. Keduanya hanya di lab. **[REPO]**

### 11.3 Mount data `/data`

```
/container mounts add name=billas-data src=/disk1/billas-data dst=/data comment="SQLite WAL Billas"
```

Folder sumber di disk ext4. Semua yang ditulis aplikasi ke `/data` (database, `/data/backups/`, `/data/mtbackup/`) tampak di RouterOS sebagai file di `disk1/billas-data/` — bisa disalin via Winbox.

### 11.4 Buat dan jalankan container utama

```
/container/config set registry-url=https://ghcr.io tmpdir=disk1/tmp
```

(Opsi B: `registry-url=http://10.66.60.20:5000`. Kalau properti `tmpdir` ditolak di versi kecil RouterOS Anda, cek `/container/config print` dan pakai nama properti yang tampil — penamaan pernah berubah antar rilis. **[MANUAL]**)

```
/container add name=billas \
  remote-image=randy122-reso/billas-go:v0.4.1 \
  interface=veth1 \
  root-dir=disk1/images/billas \
  mountlists=billas-data \
  envlists=billas-lab \
  start-on-boot=yes restart-policy=always logging=yes \
  healthcheck-cmd=/billas healthcheck healthcheck-interval=30s healthcheck-retries=3
/container start billas
```

> `remote-image` = path **tanpa** host registry (host diambil dari `registry-url`). Untuk Opsi C ganti `remote-image=...` dengan `file=billas-go-lab.tar check-certificate=no`.
> Healthcheck `CMD /billas healthcheck` di compose diterjemahkan ke `healthcheck-cmd` di atas — RouterOS akan menandai container `H` (healthy) setelah `/health` OK. **[REPO]**

Proses pertama kali: status `E` (downloading/extracting) → `R` (running). Pantau dengan:

```
/container print
/container print detail
/log print where topics~"container"
```

Log yang benar: `serve: :8080 env=development worker=true ...` lalu migrasi berjalan (serve selalu migrate idempotent sebelum listen — `user_version=2`). **[REPO]** Kalau container mati berulang, baris log boot akan **menyebut nama env** yang tidak lolos validasi — perbaiki `envs` yang disebut, lalu `/container restart billas`.

### 11.5 Admin pertama (sekali jalan)

RouterOS tidak punya `exec`, jadi subcommand `admin-create` dijalankan lewat **container sekali-pakai** dengan `cmd` override (flag `--username/--password`-nya terbaca dari env `ADMIN_USERNAME/ADMIN_PASSWORD`): **[REPO]**

```
/container add name=billas-admin \
  remote-image=randy122-reso/billas-go:v0.4.1 \
  interface=veth1 root-dir=disk1/images/billas-admin \
  envlists=billas-lab cmd=admin-create start-on-boot=no logging=yes
/container start billas-admin
```

Tunggu ±30 detik (image sudah ter-cache per root-dir berbeda; kalau menarik ulang itu normal), lalu:

```
/container print
/log print where topics~"container"
```

Cari baris `admin 1 dibuat: admin`. Lalu bersihkan:

```
/container stop billas-admin
/container remove billas-admin
```

Higienitas: setelah admin dibuat, nilai `ADMIN_PASSWORD` boleh dihapus dari envlist (`/container/envs print` → hapus baris terkait) lalu `/container restart billas` — password admin tetap tersimpan di database.

### 11.6 Akses UI dari host/Lubuntu

UI Billas (port 8080) hidup di `172.18.0.2`. Dari jaringan lab, dua cara:

**Cara 1 — dst-nat di CHR-1 (dipakai dokumen ini):**

```
/ip firewall nat add chain=dstnat dst-address=10.66.60.254 protocol=tcp dst-port=8080 \
    action=dst-nat to-addresses=172.18.0.2 to-ports=8080 comment="UI Billas lab"
```

Buka dari browser host/Lubuntu: **`http://10.66.60.254:8080`** → login `admin` / password admin Billas Anda.

**Cara 2 — rute langsung (untuk `curl`/API tester):** di Windows (cmd admin):

```
route add 172.18.0.0 mask 255.255.255.0 10.66.60.254
```

lalu UI juga bisa `http://172.18.0.2:8080`. (Hapus dengan `route delete 172.18.0.0`.)

### 11.7 Verifikasi health dan readiness

```
# dari Lubuntu / host (Cara 1):
curl http://10.66.60.254:8080/health
curl http://10.66.60.254:8080/ready
```

- `/health` → 200 OK (ini yang dicek `healthcheck-cmd`). **[REPO]**
- `/ready` → status Modul 11: `nodara`, `telemetry`, `olt_snmp`, `static_endpoints`, `onu_reboot`, `router_backup`, `license`, `monitoring_demo`. Sebelum §12 dilakukan, `nodara` akan `not_configured`/kredensial kosong — itu normal (kolektor diam bila `NODARA_REST_PASS` kosong; `/ready` tidak pernah gagal karenanya). **[REPO]**

### 11.8 Snapshot 3

CHR-1: `03-billas-jalan`.

---

## 12. Konfigurasi router untuk integrasi Billas

### 12.1 Dua user router: `billing-api` (tulis) dan `nodara-read` (baca)

Billas memakai **dua jalur kredensial berbeda** ke router yang sama **[REPO]**:

- **API binary** (`MIKROTIK_*`, port 8728, user **`billing-api`** — default repo) → eksekutor hotspot/PPPoE lewat `retry_queue`. Butuh **tulis**.
- **REST** (`NODARA_REST_*`, user **`nodara-read`** dari `deploy/mikrotik/nodara-read.rsc`) → presence/sesi Modul 11. **Read-only**. Telemetri Modul 11 memakai kredensial yang sama via API binary (hanya baca counter).

Di CHR-1, sesuaikan contoh `.rsc` repo (password diganti; `address` membatasi sumber login):

```
# Grup + user read-only Modul 11 (dari deploy/mikrotik/nodara-read.rsc):
/user group add name=nodara-readonly policy=read,api,rest-api,!local,!write,!policy,!test
/user add name=nodara-read group=nodara-readonly password=GANTI-PASSWORD-KUAT address=172.18.0.2/32 comment="Billas Modul 11 read-only"

# User eksekutor billing (tulis) — di lab pakai grup full agar sederhana:
/user add name=billing-api group=full password=GANTI-PASSWORD-BILLING comment="Eksekutor hotspot/PPPoE Billas (lab)"

# Batasi service hanya dari IP kontainer Billas:
/ip service set [find name=api] address=172.18.0.2/32
/ip service set [find name=api-ssl] address=172.18.0.2/32
/ip service set [find name=www-ssl] address=172.18.0.2/32
```

> Di produksi nanti `billing-api` jangan diberi grup `full` — buat grup dengan policy minimal `write,api` sesuai kebutuhan eksekutor. Untuk lab, kesederhanaan menang.
> File contoh repo **menonaktifkan** `www-ssl`; di lab kita justru **mengaktifkan** REST (langkah berikut) karena Modul 11 butuh REST untuk presence.

### 12.2 REST API (www-ssl) dengan sertifikat self-signed

```
/certificate add name=lab-tls common-name=chr1-lab
/certificate sign lab-tls
/ip service set [find name=www-ssl] certificate=lab-tls disabled=no port=443
```

Env lab sudah memakai `NODARA_REST_TLS_INSECURE=true` karena sertifikatnya self-signed. (Alternatif lebih rapi: pin fingerprint SHA-256 sertifikat ke `NODARA_REST_TLS_FINGERPRINT_SHA256` — silakan dicoba sebagai latihan.) **[REPO]**

Restart container agar kolektor mulai jalan: `/container restart billas`. Setelah ±30 detik, `/ready` harus melaporkan `nodara` dan `telemetry` aktif, dan `MIKROTIK_PASS` yang diperbarui (§11.2) dipakai worker.

### 12.3 Spike "tolak-tulis" `nodara-read` (butir Fase 16–19) [REPO]

Buktikan user read-only benar-benar ditolak menulis — sementara izinkan www-ssl dari LAN lab dulu agar bisa di-`curl` dari Lubuntu:

```
/ip service set [find name=www-ssl] address=172.18.0.2/32,10.66.60.0/24
```

Dari Lubuntu:

```bash
# Baca → harus 200:
curl -sk -u nodara-read:<password> https://10.66.61.254/rest/system/resource | head
# Tulis → harus GAGAL (401/403 "permission denied"):
curl -sk -u nodara-read:<password> -X PUT \
  -d '{"name":"uji-tolak"}' \
  https://10.66.61.254/rest/ppp/secret/add
```

Catat hasilnya (diharapkan ditolak sesuai komentar verifikasi di `nodara-read.rsc`), lalu kembalikan pembatasan:

```
/ip service set [find name=www-ssl] address=172.18.0.2/32
```

### 12.4 PPPoE server di CHR-1

```
/ip pool add name=pppoe-pool ranges=10.77.0.10-10.77.0.99
/ppp profile add name=billas-pppoe local-address=10.77.0.1 remote-address=pppoe-pool
/interface pppoe-server server add service-name=RTRWNET-LAB interface=ether3 disabled=no
# Secret manual untuk uji awal (§13.1 butuh yang dibuat Billas, ini untuk smoke test):
/ppp secret add name=uji-pppoe password=LabSecret123 service=pppoe profile=billas-pppoe comment="manual uji awal"
```

### 12.5 PPPoE client di CHR-2

```
/interface pppoe-client add name=pppoe-out1 interface=ether1 user=uji-pppoe password=LabSecret123 \
    add-default-route=no use-peer-dns=no disabled=no
```

Verifikasi (CHR-1): `/ppp active print` harus menampilkan sesi `uji-pppoe`. Ini membuktikan jalur L2 VMnet3 + PPPoE server sehat sebelum melibatkan Billas.

> `interface=ether1` di CHR-2 = antarmuka yang tersambung VMnet3 (satu-satunya NIC CHR-2). PPPoE hidup di L2 yang sama dengan IP manajemen — tidak masalah.

### 12.6 Snapshot 4

CHR-1 `04-integrasi-siap` dan CHR-2 `02-pppoe-manual-ok`.

---

## 13. Rantai uji emas

Kerjakan berurutan; setiap skenario menandai butir "MENUNGGU PERANGKAT" mana yang selesai (lihat Lampiran B). Semua akses UI dari browser host/Lubuntu ke `http://10.66.60.254:8080` (login admin Billas).

### 13.1 Alur bayar → push perangkat → isolir (inti billing + RouterOS API lab)

1. **Persiapan data lab**: di UI admin buat paket PPPoE lab, pelanggan `uji-pelanggan` (username PPPoE `uji01`), dan invoice/belanja sesuai menu admin billing (subset Bab 13 — jelajahi menu `/admin`; detail form mengikuti versi UI). Gunakan data palsu semua.
2. **Bayar via simulator Modul 6 [REPO]**: buka menu admin simulator (aktif karena `FEATURE_WEBHOOK_SIMULATOR=true`, mode bypass). Pilih provider (tripay/midtrans/xendit/duitku) dan event `paid` lalu dispatch — simulator menembak **pipeline webhook publik yang sama** dengan webhook asli, jawaban ditandai header `X-Billas-Simulated: 1`, dan run dicatat ter-mask di `simulator_runs`.
   - `pending`/`failed`/`expired` juga tersedia untuk menguji transisi order.
3. **Verifikasi push perangkat**: buka Winbox CHR-1 → `/ppp secret print` — setelah worker `retry_queue` jalan (interval `RETRY_INTERVAL` default 60 dtk), secret PPPoE pelanggan harus muncul, dibuat oleh user `billing-api` via API binary.
4. **Koneksi pelanggan**: ganti kredensial PPPoE client CHR-2 ke user pelanggan (atau tambah PPPoE client kedua) → sesi naik, `/ppp active print` di CHR-1.
5. **Isolir**: set pelanggan jatuh tempo (atau pakai `./billas cron-run` sebagai container sekali-pakai `cmd=cron-run` seperti pola §11.5) → verifikasi `retry_queue` mengubah/disable secret sesuai kontrak isolir (skip pelanggan dalam masa garansi `PPPOE_SERVICE_GUARANTEE_DAYS`).
6. **[SPIN] catat**: latihan ini menutup "spike RouterOS API lab". Simpan bukti (export `.rsc` + screenshot log worker) dan catat ke STATUS-IMPLEMENTASI.

### 13.2 Monitoring: telemetri, presence, SSE [REPO]

1. Di UI admin Modul 11, daftarkan router CHR-1 (host `172.18.0.1`, user REST `nodara-read`).
2. Buka dashboard monitoring: grafik rate telemetri (counter→rate, interval 10 dtk), peta, event. Notifikasi (Telegram/webhook) dibiarkan kosong di lab.
3. Buka halaman ber-SSE — update harus mengalir tanpa refresh (batas `NODARA_SSE_MAX_CLIENTS=20`).
4. CLI ringkasan (tanpa menulis presence) via container sekali-pakai `cmd=nodara-poll-once` (pola §11.5): harus mencetak `router ...: sesi aktif N ... REST ok` dengan nilai ter-mask.
5. Matikan VM CHR-2 → pelanggan PPPoE terkait harus jatuh status sesuai mesin status (ambang `NODARA_STATUS_*`) setelah polling gagal bertahan; nyalakan lagi → pulih. **[SPIN]** catat pola statusnya.

### 13.3 OLT SNMP palsu via snmpsim [SPIN]

1. Di Lubuntu, buat folder `~/olt-fixtures` dan file walk dalam format `.snmpwalk` (`OID|tipe|nilai`, satu entri per baris). Nama file = community SNMP, contoh `public.snmpwalk`. Mulai dari OID dasar agar walk hidup, contoh:

```
1.3.6.1.2.1.1.1.0|octet_string|LAB-SIMULASI-OLT
1.3.6.1.2.1.1.3.0|timeticks|123456789
```

2. Jalankan agent:

```bash
cd ~/olt-fixtures
snmpsimd --agent-udpv4-endpoint=10.66.60.20:161 --data-dir=. --process-user=lab --process-group=lab
```

   (Jika port 161 butuh root: `sudo -E snmpsimd ...`, atau pakai port 10161 dan sesuaikan konfigurasi OLT di UI — RouterOS SNMP bisa non-standar port lewat konfigurasi perangkat target; jika UI hanya menerima port standar, jalankan dengan sudo.)
3. Di UI Billas: `/admin/nodara/olts` → tambah OLT (host `10.66.60.20`, community `public`), pilih **profil** bawaan (daftar profil + OID-nya ada di `internal/monitoring/snmp.go`), tombol `test` → `scan` → (kalau perlu) `deepscan` untuk menyusun `custom_oid_json`. **[REPO]**
4. Verifikasi CLI `cmd=olt-poll-once` (pola sekali-pakai): `OLT ...: profil ..., ONU terbaca N, online M, SNMP ok` — atau error ter-mask bila fixture belum cocok.
5. **Kegiatan berharga**: susun fixture `.snmpwalk` yang cocok dengan OID satu profil bawaan (baca `internal/monitoring/snmp.go`), uji `olt-poll-once` hijau, lalu **sumbangkan fixture itu ke repo test** — inilah satu-satunya cara label profil naik dari "belum terverifikasi" ke "terverifikasi" (kontrak label jujur Modul 11). **[REPO]**

### 13.4 Endpoint statis ping [REPO]

UI `/admin/nodara/endpoints` → tambah endpoint `10.66.61.2` (CHR-2) dan `10.66.60.20` (Lubuntu). Matikan/nyalakan VM → transisi status endpoint harus "2 gagal → offline, 1 sukses → online", dan endpoint tidak masuk denominator ODP. Ini latihan paling cepat menguji kolektor tanpa SNMP.

### 13.5 ZeroTier §17.8.6 [SPIN]

1. Buat akun `my.zerotier.com` → buat network → atur managed IPv4 range (contoh `10.147.0.0/24`) → salin 16-hex **Network ID**.
2. CHR-1 (RouterOS punya ZeroTier bawaan, menu `/zerotier`): 

```
/zerotier add name=zt-lab network=<NETWORK-ID>
/zerotier print
```

   Otorisasi member baru di my.zerotier.com (centang *Allowed*). Tunggu interface `zt-lab` dapat IP (mis. `10.147.0.10`).
3. Lubuntu: `curl -s https://install.zerotier.com | sudo bash` lalu `sudo zerotier-cli join <NETWORK-ID>`. Host Windows bisa ikut dengan klien ZeroTier biasa (opsional).
4. Tambah dst-nat agar UI Billas terjangkau via ZeroTier:

```
/ip firewall nat add chain=dstnat dst-address=10.147.0.10 protocol=tcp dst-port=8080 \
    action=dst-nat to-addresses=172.18.0.2 to-ports=8080 comment="UI via ZeroTier"
```

5. Aktifkan Modul 10 di envlist billas-lab lalu `/container restart billas`:

```
/container envs add list=billas-lab key=FEATURE_ZEROTIER_REMOTE value=true
/container envs add list=billas-lab key=ZEROTIER_REMOTE_HOST value=10.147.0.10
/container envs add list=billas-lab key=ZEROTIER_REMOTE_ALLOWED_SOURCES value=10.147.0.0/24
```

   Validasi wajib (sudah dipenuhi di atas): host harus **IP literal**, allowlist minimal 1 CIDR dan tidak boleh `0.0.0.0/0`/`::/0`, umur session 900–28800 dtk. **[REPO]**
6. Uji dari Lubuntu: akses UI via IP ZeroTier CHR; pastikan sumber di luar allowlist ditolak; cookie session ZeroTier (`billas_session_zt`) muncul; route terlarang ZeroTier tetap diblokir. Default port ingress ZeroTier ada di env `ZEROTIER_REMOTE_PORT` (8081) — verifikasi apakah aplikasi juga melayani port terpisah ini (bagian dari spike). **[SPIN] catat temuan di bawah §17.8.6.**

### 13.6 Backup dan restore drill (butir Fase 8) [REPO]

1. **Buat backup**: container sekali-pakai `cmd=backup` (pola §11.5) → file muncul di `/data/backups/` → terlihat di Winbox Files pada `disk1/billas-data/backups/billas-<tanggal>.db`.
2. **Salin keluar**: drag-drop file `.db` dari Winbox Files ke folder host (contoh `D:\VM\lab-billas\backups\`).
3. **Uji restore-check di Windows** (butuh Git + Go 1.26+):

```powershell
git clone https://github.com/Randy122-reso/Billas-Nodara-NMS.git
cd Billas-Nodara-NMS
go build -o billas.exe ./cmd/billas
.\billas.exe restore-check --db "D:\VM\lab-billas\backups\billas-20261226-020000.db"
```

   Output harus `user_version=2 tables=39 customers=... invoices=... nodes=... titik=...` — database utuh dan bisa dibaca read-only.
4. **Drill restore penuh [SPIN]**: matikan container billas, ganti isi `disk1/billas-data/billas.db` dengan file backup (via Files), nyalakan lagi → login dan data harus kembali ke titik backup. Dokumentasikan langkah + durasi.
5. Catat juga SOP BRImerchant di README (klaim QRIS statis) — di lab bisa dilatih dengan invoice dummy.

### 13.7 Ukur size/RAM perangkat target (butir Fase 16–19)

```
/container print detail            # status container (R/H)
/container/config print            # memory-current: RAM dipakai container
/system resource print             # total RAM/free, versi, uptime CHR
/file print                        # lihat ukuran disk1/billas-data
```

Catat: ukuran image di `disk1/images/billas`, RAM idle vs saat kolektor jalan (bandingkan `memory-current` dengan `FEATURE_NODARA=false` sementara) — angka ini adalah data yang diminta butir "ukur size/RAM di perangkat target". **[REPO]**

### 13.8 Opsional: BurstCalc, poster QRIS, hotspot

- **BurstCalc** (`/admin/burst/*`): kalkulator jalan tanpa router; `FEATURE_BURSTCALC_APPLY=true` boleh dinyalakan di lab (butuh password, default ON) untuk latihan apply/restore 409/idempoten terhadap CHR-1. Di production tetap OFF sampai spike target non-produksi. **[REPO]**
- **Poster QRIS**: tanpa `QRIS_STATIC_PAYLOAD` (boleh kosong di development) poster tetap ter-render; payload produksi asli **tidak boleh** dipakai di lab (aturan §2). Uji `qris-inspect` via container sekali-pakai `cmd=qris-inspect` + payload dummy pendek. **[REPO]**
- **Hotspot voucher**: aktifkan `/ip hotspot` di CHR-1 (wizard `/ip hotspot setup` di ether2) lalu coba alur voucher dari UI — latihan ini paralel dengan §13.1.

---

## 14. Snapshot dan siklus ulang lab

Titik snapshot yang disarankan (semua sudah dibuat bertahap):

| VM | Snapshot | Isi |
|---|---|---|
| CHR-1 | `01-chr1-dasar` | RouterOS segar + IP + NAT + DHCP |
| CHR-1 | `02-chr1-container-siap` | Paket container + device-mode + disk ext4 |
| CHR-1 | `03-billas-jalan` | Billas jalan + admin dibuat |
| CHR-1 | `04-integrasi-siap` | billing-api + nodara-read + REST + PPPoE server |
| CHR-2 | `01-chr2-dasar` / `02-pppoe-manual-ok` | sesuai nama |
| Lubuntu | `01-lub-dasar` / `02-snmpsim-ok` | sesuai nama |

Mengulang latihan destruktif (restore drill, isolir massal): *Revert to Snapshot* `04-integrasi-siap` di semua VM → lab kembali bersih dalam ±2 menit. Untuk mengulang dari benar-benar nol: hapus semua VM dan ulang dari §6 (jangan hapus VMnet — §5 cukup sekali).

**Kebersihan state**: `/data` ada di disk ext4 terpisah; revert snapshot CHR-1 **membawa serta isi disk2** (snapshot menyimpan seluruh VM). Kalau ingin database bersih tanpa revert: stop container, hapus `disk1/billas-data/billas.db*` via Files, start container → migrate mengisi ulang schema + seed, lalu buat ulang admin (§11.5).

---

## 15. Troubleshooting

| Gejala | Sebab umum | Solusi |
|---|---|---|
| VM CHR boot → "no bootable device" | Disk controller tidak cocok | VM Settings → disk CHR → pindah ke controller **SATA**; pastikan memakai file `.vmdk` hasil ekstrak ZIP (bukan ZIP-nya) |
| `ether2` tidak dapat IP / salah urutan | Urutan PCI beda dengan asumsi | `/interface print` — cocokkan MAC dengan Winbox/VM Settings; sesuaikan skrip §6.4 pada nama antarmuka yang benar |
| CHR-1 tidak dapat internet | DHCP client gagal / VMnet8 bukan NAT | `/ip dhcp-client print` → status harus `bound`; cek Virtual Network Editor VMnet8 |
| Menu `/container` tidak ada | Paket npk belum terpasang / versi npk beda dengan RouterOS | `/system package print` harus menampilkan `container`; unduh `.npk` versi **sama persis** |
| `container=yes` tidak mau nempel setelah reboot | device-mode dikonfirmasi dengan reboot biasa (dibatalkan) | Ulangi `/system/device-mode/update container=yes` lalu **power cycle VM dari VMware** dalam 5 menit **[MANUAL]** |
| `/disk print` kosong | Disk SATA belum terdeteksi | Matikan VM → pastikan disk 8 GB ada di Settings → nyalakan; cek `/disk print` lagi |
| Pull image gagal / status `F` | DNS, registry-url, paket privat, atau RAM kurang | `/ip dns print`; cek `registry-url` (GHCR tanpa `/v2`, tanpa trailing path); publikasikan paket atau isi username/password; naikkan RAM VM |
| Kontainer mati berulang | Validasi env gagal di boot | `/log print where topics~"container"` — pesan error **menyebut nama env**; perbaiki `/container/envs` |
| UI lambat sekali | Lisensi CHR free (1 Mbit/s kirim) | Normal untuk lab; jangan uji throughput |
| `curl` dari host ke `172.18.0.2` gagal | Belum ada rute | Pakai dst-nat (§11.6 Cara 1) atau `route add` (Cara 2) |
| Lubuntu tidak dapat internet | DHCP CHR-1 / masquerade | IP harus dari pool `10.66.60.x`, gateway `10.66.60.254`; cek aturan masquerade §6.4 |
| REST gagal dari container (nodara) | www-ssl mati / sertifikat / kredensial | §12.1–12.2; `NODARA_REST_TLS_INSECURE=true` untuk self-signed; `/ready` menunjukkan status nodara |
| `permission denied` saat Billas push secret | User `billing-api` salah/belum ada | §12.1; cek log worker di `/log` + `retry_queue` di UI |
| PPPoE client CHR-2 tidak naik | service-name/interface beda | `service-name=RTRWNET-LAB` harus sama; PPPoE client harus di interface VMnet3 (ether1 CHR-2); `/ppp active print` di CHR-1 |
| snmpsim tidak menjawab | Community salah / port | Nama file fixture = community; `snmpwalk -v2c -c public 10.66.60.20` dari Lubuntu untuk uji |

---

## 16. Teardown

1. Matikan semua VM, hapus VM dari library dan **hapus file** dari `D:\VM\lab-billas\`.
2. Virtual Network Editor → hapus VMnet2/VMnet3 (atau set DHCP off dan biarkan).
3. Hapus `route add` Windows (jika dipakai): `route delete 172.18.0.0`.
4. (Opsional) Cabut anggota ZeroTier network & hapus network di my.zerotier.com.
5. Semua kredensial di dokumen ini hanya kredensial lab — tidak ada yang perlu dipakai ulang.

---

## Lampiran A — Cheat sheet perintah

**RouterOS CHR-1 (semua di dokumen ini):**

```
# container
/system package print
/system device-mode/print
/disk print
/disk format sata2 file-system=ext4 label=container-data
/container/config print
/container/print
/container/print detail
/container/start billas
/container/restart billas
/container/stop billas
/container/remove billas-admin
/log print where topics~"container"

# jaringan & integrasi
/interface/veth print
/ppp active print
/ppp secret print
/ip service print
/certificate print
```

**Billas (di dalam container, via container sekali-pakai `cmd=...` atau saat build di PC):** **[REPO]**

```
serve                    # server HTTP + worker + cron ticker (CMD default image)
migrate                  # skema idempotent, cetak user_version
healthcheck              # GET /health lokal (dipakai healthcheck-cmd)
admin-create             # admin pertama (--username/--password atau env ADMIN_*)
backup                   # VACUUM INTO ke /data/backups/
cron-run                 # semua task cron sekali
qris-inspect '<payload>' # tag 01/53/59 + NMID ter-mask + CRC
qris-assign-fixed-codes --dry-run
restore-check --db <path>
nodara-poll-once         # ringkasan sesi+secret semua router (ter-mask)
olt-poll-once --olt <ID>  # walk OLT sekali tanpa menulis onu_devices
router-backup-run --router <ID>
license-status
```

**Curl lab (dari Lubuntu/host):**

```bash
curl http://10.66.60.254:8080/health
curl http://10.66.60.254:8080/ready
```

## Lampiran B — Pemetaan butir "MENUNGGU PERANGKAT" ke latihan lab

Sumber daftar butir: `docs/STATUS-IMPLEMENTASI.md` (Fase 8, 16–19, dan bagian "Test perangkat nyata yang dicatat MENUNGGU PERANGKAT"). **[REPO]**

| Butir status | Ditutup oleh |
|---|---|
| Spike RouterOS API lab | §13.1 (push secret/isolir via `billing-api`) |
| Spike REST `nodara-read` termasuk tolak-tulis | §12.3 |
| Walk OLT nyata + fixture profil | §13.3 (snmpsim + donasi fixture ke repo test) |
| GPON scan/deepscan | §13.3 langkah 3 (terbatas lab — tetap berlabel lab) |
| ZeroTier §17.8.6 | §13.5 |
| Smoke lapangan QRIS 2 aplikasi | Tidak sepenuhnya — lab hanya bisa render poster + `qris-inspect` payload dummy (§13.8); scan 2 aplikasi bank tetap butuh QRIS nyata |
| Restore drill | §13.6 |
| Ukur size/RAM perangkat target | §13.7 |
| SQLite terkunci proses kedua | §13.6 (restore-check membuka salinan sementara container jalan — catat hasilnya) |

Setiap [SPIN] yang selesai: tulis hasil + bukti ke `docs/STATUS-IMPLEMENTASI.md` (aturan Bab 22).

## Lampiran C — Referensi

- Manual RouterOS: Container (`manual.mikrotik.com/docs/containers`), CLI `/container` (`.../docs/cli-reference/container`), VETH (`.../docs/containers/veth`), Disk (`.../docs/cli-reference/disk`), CHR Installation (`.../docs/getting-started/installation-and-upgrade/install/chr-installation`), CHR Licensing.
- Unduhan: `mikrotik.com/download/chr` (image VMDK), `mikrotik.com/download` (Extra Packages `container-*_x86_64.npk`), `lubuntu.me/downloads`, `support.broadcom.com` (VMware Workstation Pro).
- Repo ini: `README.md` (quickstart + aktivasi Modul 11 + SOP BRImerchant), `.env.example`, `internal/config/env.go` (validasi + nama env), `cmd/billas/main.go` (13 subcommand), `docker/Dockerfile` (ENTRYPOINT/CMD/VOLUME), `.github/workflows/build-push.yml` (image GHCR per tag `v*`), `deploy/mikrotik/nodara-read.rsc`, `deploy/mikrotik/monitoring-firewall.rsc`, `docs/STATUS-IMPLEMENTASI.md`, `docker-compose.yml` (healthcheck + port).
- Rencana induk: `docs/Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` (§17.8.6 ZeroTier, Bab 8.3 eksekutor, Bab 10 env, Bab 22 aturan dokumentasi).

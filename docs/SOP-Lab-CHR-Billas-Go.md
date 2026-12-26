# SOP Lab CHR — Billas-Go di VMware Workstation (Windows): Setup dari Nol + Pengujian Penuh

**Status**: dokumen operasional lab — tutorial lengkap **dari nol** sampai **matriks uji emas A–S**.
**Dibuat**: 2026-12-26. **Versi dokumen**: 1.1 — penggabungan dua SOP: *tutorial VMware dari nol* dan *SOP Pengujian Penuh Billas Go v1.0* (semua skenario uji A–R dari SOP lama kini hidup kembali di Bagian 15).
**Basis versi**: RouterOS CHR 7.x (contoh perintah memakai `7.24.8` — samakan angka versi dengan unduhan Anda; `.npk` container **wajib versi identik** dengan RouterOS), VMware Workstation Pro 17.x, repo `Randy122-reso/Billas-Nodara-NMS` branch `main` (binary Billas Go v1.0, skema `user_version=2`).
**Audiens**: operator RTRWNET yang membangun lab sendiri di PC Windows, tanpa menyentuh perangkat produksi (OLT + MikroTik produksi tetap *read-only by policy*).
**Yang dibuka dokumen ini**: (1) semua butir status implementasi berlabel **MENUNGGU PERANGKAT** (Fase 8 dan 16–19: spike RouterOS API lab, spike REST `nodara-read` termasuk tolak-tulis, walk OLT + fixture profil, ZeroTier §17.8.6, restore drill, ukur size/RAM — pemetaan butir → latihan ada di **Lampiran B**); (2) **matriks uji per fitur A–S** (Bagian 15) untuk billing, PPPoE, hotspot, QRIS, API tester, BurstCalc, dan Modul 11 Nodara-NMS.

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
5. [Membuat jaringan virtual VMnet2, VMnet3, VMnet4](#5-membuat-jaringan-virtual-vmnet2-vmnet3-dan-vmnet4)
6. [VM CHR-1 — router utama + host container](#6-vm-chr-1--router-utama--host-container)
7. [VM CHR-2 — router kedua (klien PPPoE)](#7-vm-chr-2--router-kedua-klien-pppoe)
8. [VM Lubuntu — workstation admin + klien hotspot](#8-vm-lubuntu--workstation-admin--klien-hotspot)
9. [Mengaktifkan container di CHR-1](#9-mengaktifkan-container-di-chr-1)
10. [Menyediakan image Billas-Go](#10-menyediakan-image-billas-go)
11. [Deploy Billas-Go sebagai container](#11-deploy-billas-go-sebagai-container)
12. [Konfigurasi router untuk integrasi Billas](#12-konfigurasi-router-untuk-integrasi-billas)
13. [Hotspot lab + captive portal Billas](#13-hotspot-lab--captive-portal-billas)
14. [OLT palsu dengan snmpsim di Lubuntu](#14-olt-palsu-dengan-snmpsim-di-lubuntu)
15. [Rantai uji emas — matriks skenario A–S](#15-rantai-uji-emas--matriks-skenario-as)
16. [Snapshot dan siklus ulang lab](#16-snapshot-dan-siklus-ulang-lab)
17. [Troubleshooting](#17-troubleshooting)
18. [Teardown dan larangan](#18-teardown-dan-larangan)
19. [Ringkasan urutan kerja (cheat sheet)](#19-ringkasan-urutan-kerja-cheat-sheet)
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
| ISO Lubuntu 24.04 LTS (64-bit) | `https://lubuntu.me/downloads` | Workstation admin (browser, curl, snmpsim, klien hotspot). Ubuntu Server juga bisa jika tidak butuh GUI. |
| Winbox untuk Windows | `https://mikrotik.com/download` | Manajemen CHR dari host. |
| (Opsional) Git for Windows + Go 1.26+ | `https://git-scm.com`, `https://go.dev/dl` | Untuk *restore drill* dan build binary di Windows (CLI `restore-check`). |

> Memakai hypervisor lain (VirtualBox/QEMU/Proxmox/Hyper-V)? Semua langkah RouterOS tetap berlaku; hanya ganti Bagian 4–5 (jaringan virtual) dengan padanan hypervisor Anda: dua *internal network* terisolasi + satu uplink NAT, satu NIC tambahan untuk hotspot, plus disk kedua untuk CHR-1.

### 1.3 Koneksi internet

Lab butuh internet untuk: pull image container, `apt install` di Lubuntu, dan latihan ZeroTier. Pull image dari registry adalah arah *download* — pada lisensi CHR **free** arah download **tidak dibatasi**; yang dibatasi 1 Mbit/s hanya arah *kirim* per antarmuka. **[MANUAL]**

---

## 2. Aturan besi lab

1. **Kredensial produksi tidak pernah masuk lab.** Tidak ada IP publik produksi, password router produksi, atau payload QRIS produksi di VM lab. Semua password di dokumen ini adalah password lab baru.
2. **`APP_ENV=development` di lab.** Simulator Modul 6 dan API Tester Modul 7 punya *production guard* — di production mereka butuh izin eksplisit (`WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION` / `API_TESTER_ALLOW_IN_PRODUCTION`); di development/staging tidak. **[REPO]**
3. **Lab tidak di-port-forward ke internet.** UI Billas lab hanya di VMnet host-only / ZeroTier.
4. **Snapshot sebelum eksperimen destruktif** (ubah skema, uji isolir, uji restore).
5. **Semua hasil [SPIN] dicatat** ke `docs/STATUS-IMPLEMENTASI.md` (aturan Bab 22: catat dulu di dokumen, kode mengikuti dokumen).
6. **`MONITORING_DEMO` hanya untuk melihat UI.** Demo tidak menulis DB dan tidak boleh dipakai sebagai bukti test perangkat. **[REPO]** Perhatikan: `MONITORING_DEMO=true` **ditolak boot** bila digabung dengan `FEATURE_ROUTER_BACKUP=true` atau `FEATURE_ONU_REBOOT=true` — matikan dua flag itu dulu saat latihan demo (skenario P). **[REPO]**
7. **Data pelanggan di lab adalah data palsu** (nama/uji01, demo-1, dst.) — jangan pernah impor CSV pelanggan nyata ke lab.
8. **Uang simulasi.** Webhook dari Modul 6 adalah **webhook sintetis ber-signature lokal**, bukan uang nyata. Untuk QRIS statis, gunakan payload uji/dummy — tidak ada dana berpindah. **[REPO]**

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
              ether2 ┌─────┼──┬──────┐ ether3   ether4
                     │        │      │          │
           VMnet2 (host-only)  │  VMnet3 (host-only)  VMnet4 (host-only)
            10.66.60.0/24      │   10.66.61.0/24       10.66.62.0/24
                     │        │      │          │
        ┌────────────┴───┐    │  ┌───┴──────────────────────┐
        │ Windows host   │    │  │ VM CHR-2 "chr2-lab"     │
        │ VMnet2 .1      │    │  │ ether1 10.66.61.2/24    │
        │ VMnet3 .1      │    │  │ PPPoE client uji        │
        │ VMnet4 .1      │    │  └──────────────────────────┘
        └────────────┬───┘    │
                     │        │
        ┌────────────┴──────────────────┐
        │ VM Lubuntu "lub-lab"         │
        │  NIC1 10.66.60.20/24         │
        │  gw 10.66.60.254 (CHR-1)     │
        │  snmpsim · browser · ZT      │
        │  NIC2 = klien hotspot (VMnet4)│
        └───────────────────────────────┘
```

### 3.2 Rencana IP

| Perangkat | Antarmuka | IP | Catatan |
|---|---|---|---|
| Windows host | adaptir VMnet2 | `10.66.60.1` | Diberi otomatis oleh VMware (host selalu `.1` pada host-only). Cek `ipconfig`. |
| Windows host | adaptir VMnet3 | `10.66.61.1` | idem |
| Windows host | adaptir VMnet4 | `10.66.62.1` | idem (bisa dipakai sebagai klien hotspot uji) |
| CHR-1 | ether1 | DHCP client (VMnet8 NAT) | Jalur keluar internet |
| CHR-1 | ether2 | `10.66.60.254/24` | LAN lab + gateway Lubuntu |
| CHR-1 | ether3 | `10.66.61.254/24` | Link ke CHR-2 (PPPoE jalan di atas L2 ini) |
| CHR-1 | ether4 | `10.66.62.254/24` | Hotspot lab (captive portal, Bagian 13) |
| CHR-1 | veth1 (sisi router) | `172.18.0.1` | Sesuai default repo `MIKROTIK_HOST=172.18.0.1`. **[REPO]** |
| Container billas | (sisi kontainer) | `172.18.0.2` | Sesuai `deploy/mikrotik/nodara-read.rsc`. **[REPO]** |
| CHR-2 | ether1 | `10.66.61.2/24` | Manajemen Winbox dari host |
| CHR-2 | pppoe-out1 | dari pool `10.77.0.10-99` | Sesi PPPoE lab |
| Lubuntu | NIC1 | `10.66.60.20/24` | Gateway `10.66.60.254` → internet lewat CHR-1 (latih masquerade asli); di sini juga jalan snmpsim (OLT palsu, UDP 1161) |
| Lubuntu | NIC2 (VMnet4) | DHCP dari hotspot `10.66.62.10-99` | Klien hotspot (skenario F) |
| Jaringan ZeroTier | zt-lab | bebas, contoh `10.147.0.0/24` | Diatur di my.zerotier.com saat latihan skenario O |

### 3.3 Catatan lisensi CHR (free)

CHR baru berjalan di lisensi **free tanpa batas waktu**: tiap antarmuka **maksimal mengirim 1 Mbit/s**, arah terima tidak dibatasi. **[MANUAL]** Konsekuensi di lab:

- Pull image = download → tidak kena batas 1 Mbit/s.
- UI Billas diakses dari host = trafik *kirim* dari CHR-1 → kena 1 Mbit/s → cukup untuk UI/JSON/SSE, jangan dipakai mengukur throughput.
- Latihan PPPoE dan hotspot hanya uji fungsional (login, isolir, secret, voucher) — bukan benchmark. Kalau mau throughput penuh: trial 60 hari atau lisensi P1/P10/P-Unlimited dari akun mikrotik.com.

---

## 4. Instal VMware Workstation Pro di Windows

1. **Cek virtualisasi aktif**: buka Task Manager → tab *Performance* → CPU → baris **Virtualization: Enabled**. Kalau *Disabled*, aktifkan Intel VT-x/AMD-V di BIOS/UEFI.
2. **Unduh** Workstation Pro 17.x dari portal Broadcom (daftar akun gratis → *My Downloads* → *VMware Workstation Pro*). Alternatif resmi: halaman product VMware (`vmware.com/products/desktop-hypervisor/workstation-and-fusion`) yang mengarah ke portal yang sama.
3. **Instal** dengan opsi default (`Typical`). Biarkan *Add to PATH* tercentang.
4. Jalankan VMware Workstation sekali untuk menyelesaikan wizard awal (user experience settings).

**Catatan Hyper-V/WSL2** **[MANUAL]**: jika Windows Anda memakai Hyper-V, WSL2, atau Docker Desktop, VMware 17 tetap bisa jalan (mode *Windows Hypervisor Platform*) tetapi performa VM lebih rendah. Untuk lab ini tidak masalah; jangan sampai mematikan Hyper-V hanya demi lab. Fitur Windows *Virtualization Based Security / Memory Integrity* boleh dibiarkan aktif — kalau VM terasa sangat lambat, coba matikan sementara.

---

## 5. Membuat jaringan virtual VMnet2, VMnet3, dan VMnet4

Semua jaringan internal lab pakai **host-only** agar terisolasi dari LAN rumah/kantor.

1. Jalankan **Virtual Network Editor** (Menu Start → *Virtual Network Editor*), klik **Change Settings** dan setujui UAC (butuh admin).
2. Klik **Add Network** → pilih `VMnet2` → jenis **Host-only**:
   - *Subnet IP*: `10.66.60.0`, *Subnet mask*: `255.255.255.0`
   - **Hapus centang** "Use local DHCP service to distribute IP addresses to VMs" (IP di lab diatur manual / oleh CHR-1)
   - Pastikan "Connect a host virtual adapter to this network" tercentang → Windows mendapat adaptir `VMware Network Adapter VMnet2` beralamat `10.66.60.1`.
3. Klik **Add Network** → pilih `VMnet3` → **Host-only**:
   - *Subnet IP*: `10.66.61.0`, *Subnet mask*: `255.255.255.0`
   - DHCP **off**, host adapter **on** (Windows dapat `10.66.61.1`).
4. Klik **Add Network** → pilih `VMnet4` → **Host-only**:
   - *Subnet IP*: `10.66.62.0`, *Subnet mask*: `255.255.255.0`
   - DHCP **off** (DHCP untuk hotspot nanti dijalankan CHR-1, Bagian 13), host adapter **on** (Windows dapat `10.66.62.1` — bisa dipakai sebagai klien hotspot uji).
5. **Apply** → **OK**.
6. Verifikasi di Windows: `ipconfig` — harus muncul tiga adaptir `VMware Network Adapter VMnet2` (`10.66.60.1`), `VMnet3` (`10.66.61.1`), `VMnet4` (`10.66.62.1`).

> Jika `VMnet2`/`VMnet3`/`VMnet4` sudah terpakai oleh aplikasi lain, angka VMnet bebas dipilih — yang penting subnet `10.66.60.0/24`, `10.66.61.0/24`, dan `10.66.62.0/24` sesuai rencana IP, dan Anda konsisten di semua langkah berikutnya.

---

## 6. VM CHR-1 — router utama + host container

### 6.1 Unduh dan ekstrak image CHR

1. Buka `https://mikrotik.com/download/chr`, pilih channel **stable** (atau **longTerm**), unduh `chr-<versi>.vmdk.zip`.
2. Ekstrak ZIP (butuh 7-Zip/ekstraktor ZIP bawaan Windows) → dapat `chr-7.24.8.vmdk` (nama menyesuaikan versi Anda).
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
    - **Network Adapter** (yang pertama): klik **Advanced** → pilih **Custom: Specific virtual network** → **VMnet8 (NAT)**. Ini calon `ether1`.
    - **Add → Network Adapter** → Custom: **VMnet2** → (calon `ether2`).
    - **Add → Network Adapter** → Custom: **VMnet3** → (calon `ether3`).
    - **Add → Network Adapter** → Custom: **VMnet4** → (calon `ether4`, untuk hotspot lab Bagian 13).
    - **Add → Hard Disk** → SATA, **8 GB**, nama default (ini disk data container, nanti diformat ext4) → Finish.
12. Tutup dialog → **Close** → **Finish**.

Struktur akhir CHR-1: 2 vCPU / 2 GB RAM / 4 NIC (VMnet8, VMnet2, VMnet3, VMnet4) / 2 disk (vmdk CHR + disk 8 GB SATA).

> Catatan pemetaan NIC: RouterOS memberi nama `ether1..ether4` sesuai urutan PCI. Urutan adapter di VMware umumnya mengikuti urutan penambahan, tetapi **wajib diverifikasi** setelah boot dengan melihat MAC address di `/interface print` dibanding label adapter di VM Settings (klik adapter → Advanced → lihat MAC; sesuaikan konfigurasi IP bila urutannya berbeda).

### 6.3 Boot pertama, password, lisensi

1. **Power on** VM CHR-1. Konsol VMware akan menampilkan prompt `MikroTik login`.
2. Login: user `admin`, password **kosong** (tekan Enter).
3. Sistem langsung meminta password baru — isi password admin lab yang kuat (mis. `LabAdmin!CHR1`).
4. Cek lisensi: `/system license print` → level `free` (1 Mbit/s kirim/antarmuka). **[MANUAL]** Tidak perlu registrasi untuk free.
5. Cek versi dan arsitektur: `/system resource print` → pastikan `version: 7.24.8` (sesuai unduhan Anda) dan `architecture-name: x86_64` — versi inilah yang menentukan `.npk` container yang diunduh (harus sama persis).

### 6.4 Konfigurasi dasar CHR-1

Lakukan via konsol VMware (atau dari Winbox host setelah ether2 aktif — Winbox connect ke `10.66.60.254`).

```
/system identity set name=chr1-lab

# ether1 = WAN (NAT VMware)
/ip dhcp-client add interface=ether1 disabled=no

# DNS
/ip dns set servers=8.8.8.8,1.1.1.1 allow-remote-requests=yes

# LAN lab (ether2), link CHR-2 (ether3), hotspot lab (ether4)
/ip address add address=10.66.60.254/24 interface=ether2 comment="LAN lab"
/ip address add address=10.66.61.254/24 interface=ether3 comment="link chr2"
/ip address add address=10.66.62.254/24 interface=ether4 comment="hotspot lab"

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

> `allow-remote-requests=yes` di DNS penting: container dan klien hotspot menarik DNS lewat CHR (`172.18.0.1` / `10.66.62.254`). **[REPO]**
> CHR segar **tidak punya aturan firewall filter** (semua diterima) — itu normal dan cukup untuk lab. Jangan matikan service `winbox`; Winbox dari host dipakai di semua langkah berikutnya.

### 6.5 Snapshot 1

VMware: klik kanan tab CHR-1 → **Snapshot → Take Snapshot** → nama: `01-chr1-dasar`. Snapshot adalah tombol "ulang lab" Anda (Bagian 16).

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

## 8. VM Lubuntu — workstation admin + klien hotspot

### 8.1 Instal

1. **File → New Virtual Machine** → **Typical** → *Installer disc image file (iso)* → pilih ISO Lubuntu 24.04 → Next.
2. Full name `lab`, username `lab`, password lab (mis. `LabAdmin!Lub`).
3. Name VM: `LUB-LAB`; disk 40 GB (tidak preallocate).
4. Sebelum power on: **Customize Hardware** → Memory **3072 MB**, Processors **2**:
   - **Network Adapter** (pertama): Custom: **VMnet2** (NIC admin, `10.66.60.20`).
   - **Add → Network Adapter** (kedua): Custom: **VMnet4** — calon klien hotspot (skenario F; boleh ditambahkan nanti).
5. Power on → ikuti installer Lubuntu (pilih *Normal installation*; timezone Asia/Jakarta).
6. Setelah masuk desktop, pastikan NIC1 dapat IP dari DHCP CHR-1: IP seharusnya `10.66.60.x`, gateway `10.66.60.254`. Buka browser → `https://lubuntu.me` harus terbuka (internet via CHR-1 — ini juga membuktikan masquerade bekerja). Jika ingin IP tetap, set manual `10.66.60.20/24` di NetworkManager (NIC1). NIC2 (VMnet4) biarkan DHCP — nanti dilayani oleh hotspot CHR-1.

### 8.2 Perkakas lab

Buka terminal (Ctrl+Alt+T):

```bash
sudo apt update
sudo apt install -y curl openssh-server open-vm-tools open-vm-tools-desktop python3-pip snmp
# snmp = snmpwalk untuk verifikasi OLT palsu; snmpsim untuk latihan OLT (Bagian 14)
sudo pip3 install --break-system-packages snmpsim
# verifikasi
snmpsimd --version 2>/dev/null || snmpsim-command-responder --version
```

> Nama paket snmpsim di pip: `snmpsim` (klasik). Jika gagal, alternatif: `pip3 install snmpsim-lextudioio` (fork dengan pemeliharaan aktif) — parameternya sama. Binary yang dipakai di Bagian 14: `snmpsim-command-responder` (disediakan kedua paket tersebut).

Lubuntu akan dipakai untuk: browser ke UI Billas, `curl` ke endpoint simulator/health, menjalankan **snmpsim** sebagai OLT palsu, anggota ZeroTier, dan klien hotspot (NIC2). Snapshot: `01-lub-dasar`.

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
> Image `scratch` **tidak punya shell** — `/container shell` tidak akan jalan pada image produksi. Simpan varian `-debug` (Alpine, binary sama) untuk keadaan darurat (lihat Troubleshooting: "Perlu masuk shell"). **[REPO]**

### 10.4 Opsi D (fallback) — binary langsung di Lubuntu, tanpa container di CHR

Bila disk CHR terbatas atau ingin memisahkan Billas dari router, jalankan binary di VM Lubuntu (butuh Go 1.26+ dari `go.dev/dl`; `apt` Lubuntu biasanya terlalu tua):

```bash
git clone https://github.com/Randy122-reso/Billas-Nodara-NMS.git && cd Billas-Nodara-NMS
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas
cp .env.example .env   # isi nilainya mengikuti §11.2 (nama env sama)
./billas migrate && ./billas admin-create --username admin --password 'PasswordKuat!123'
./billas serve         # HTTP :8080
```

Sesuaikan `DB_PATH` ke path lokal (mis. `./data/billas.db`) dan `ROUTER_BACKUP_DIR` tetap di bawah folder data itu. Skenario uji A–S tetap sama; hanya alamat router (`MIKROTIK_HOST`/`NODARA_REST_*`) yang berubah dari `172.18.0.1` ke `10.66.60.254` (IP CHR-1 di jaringan lab), dan env dibaca dari file `.env` alih-alih envlist container. Jalur container di CHR tetap direkomendasikan karena sekaligus melatih prosedur deploy ke MikroTik fisik.

---

## 11. Deploy Billas-Go sebagai container

Semua perintah di CHR-1. Kontrak repo yang dipegang di bagian ini: binary `/billas`, subcommand `serve|migrate|healthcheck|admin-create|backup|cron-run|qris-inspect|qris-assign-fixed-codes|restore-check|nodara-poll-once|olt-poll-once|router-backup-run|license-status`; `serve` **selalu menjalankan migrate idempotent saat boot** (jadi `AUTO_MIGRATE` tidak perlu di-set); health endpoint `/health`; status Modul 11 di `/ready`. **[REPO]**

### 11.1 Antarmuka veth

```
/interface veth add name=veth1 address=172.18.0.2/24 gateway=172.18.0.1 comment="billas: address=IP kontainer, gateway=IP router"
```

Semantik resmi veth **[MANUAL]**: `address` = IP yang **didapat kontainer**, `gateway` = alamat **RouterOS di sisi veth** (jadi kontainer mendapat `172.18.0.2/24` dan rute default via `172.18.0.1`). Ini persis cocok dengan default repo (`MIKROTIK_HOST=172.18.0.1`) dan IP kontainer `172.18.0.2` di `deploy/mikrotik/*.rsc`. **[REPO]**

Kontainer keluar internet (paling sering dilupakan):

```
/ip firewall nat add chain=srcnat action=masquerade src-address=172.18.0.0/24 out-interface=ether1 comment="kontainer ke internet"
```

### 11.2 Daftar environment `billas-lab`

Prinsip: **`APP_ENV=development`** supaya *production guard* Modul 6/7 tidak meminta izin tambahan. Wajib agar lolos `Validate()` **[REPO]**: `SESSION_SECRET` (tidak boleh kosong), `ENCRYPTION_KEY` (base64 tepat 32 byte — `openssl rand -base64 32`), `CRON_TOKEN` (wajib karena `CRON_ENABLED` default true + ticker internal OFF), plus 1 kredensial gateway mana pun untuk memenuhi validasi `FEATURE_PPPOE_QRIS_UNIQUE` (default ON, provider default midtrans/xendit/duitku — di lab: kunci sandbox Midtrans dummy).

Generate nilai acak di **Lubuntu**: `openssl rand -base64 32` (untuk ENCRYPTION_KEY), `openssl rand -hex 24` (SESSION_SECRET, CRON_TOKEN). Catat hasilnya, lalu di CHR-1:

```
/container envs add list=billas-lab name=APP_ENV value=development
/container envs add list=billas-lab name=APP_URL value=http://10.66.60.254:8080
/container envs add list=billas-lab name=TZ value=Asia/Jakarta
/container envs add list=billas-lab name=LOG_LEVEL value=info
/container envs add list=billas-lab name=DB_PATH value=/data/billas.db
/container envs add list=billas-lab name=APP_LISTEN_PORT value=8080

# WAJIB — tiga nilai acak dari openssl di atas:
/container envs add list=billas-lab name=SESSION_SECRET value=<acak-hex-48karakter>
/container envs add list=billas-lab name=ENCRYPTION_KEY value=<base64-32byte-dari-openssl>
/container envs add list=billas-lab name=CRON_TOKEN value=<acak-32karakter>

# Gateway pembayaran lab (dummy, sandbox):
/container envs add list=billas-lab name=PAYMENT_DEFAULT_GATEWAY value=qris_static
/container envs add list=billas-lab name=MIDTRANS_MODE value=sandbox
/container envs add list=billas-lab name=MIDTRANS_SERVER_KEY value=SB-Mid-server-LAB-DUMMY-12345
# kunci tripay dummy — hanya dipakai simulator sign (skenario E):
/container envs add list=billas-lab name=TRIPAY_MODE value=sandbox
/container envs add list=billas-lab name=TRIPAY_PRIVATE_KEY value=dummy-tripay-lab-12345

# Modul 6 simulator + Modul 7 API tester (lihat §2 aturan besi):
/container envs add list=billas-lab name=FEATURE_WEBHOOK_SIMULATOR value=true
/container envs add list=billas-lab name=WEBHOOK_SIMULATOR_MODE value=sign
/container envs add list=billas-lab name=FEATURE_API_TESTER value=true
/container envs add list=billas-lab name=API_TESTER_MODE value=sandbox

# Eksekutor perangkat (tulis, hotspot/PPPoE push) — user dibuat di §12.1:
/container envs add list=billas-lab name=MIKROTIK_HOST value=172.18.0.1
/container envs add list=billas-lab name=MIKROTIK_PORT value=8728
/container envs add list=billas-lab name=MIKROTIK_USER value=billing-api
/container envs add list=billas-lab name=MIKROTIK_PASS value=<password-billing-api>

# Modul 11 REST read-only (user dibuat di §12.1):
/container envs add list=billas-lab name=NODARA_REST_SCHEME value=https
/container envs add list=billas-lab name=NODARA_REST_PORT value=443
/container envs add list=billas-lab name=NODARA_REST_USER value=nodara-read
/container envs add list=billas-lab name=NODARA_REST_PASS value=<password-nodara-read>
/container envs add list=billas-lab name=NODARA_REST_TLS_INSECURE value=true

# Hotspot + captive portal Billas (Bagian 13, skenario F):
/container envs add list=billas-lab name=HOTSPOT_ENABLED value=true
/container envs add list=billas-lab name=PPPOE_ENABLED value=true
/container envs add list=billas-lab name=FEATURE_WIFI_CAPTIVE_PORTAL value=true
/container envs add list=billas-lab name=WIFI_SSID value=RTRWNET-LAB
/container envs add list=billas-lab name=WIFI_ALLOWED_SSIDS value=RTRWNET-LAB
/container envs add list=billas-lab name=WIFI_BRAND_NAME value=RTRWNET-LAB

# BurstCalc (kalkulator selalu ON; apply hanya lab — skenario I):
/container envs add list=billas-lab name=FEATURE_BURSTCALC value=true
/container envs add list=billas-lab name=FEATURE_BURSTCALC_APPLY value=true

# Modul 11 — kolektor dinyalakan, interval dipercepat supaya episode/sampel terlihat cepat:
/container envs add list=billas-lab name=FEATURE_NODARA value=true
/container envs add list=billas-lab name=FEATURE_TELEMETRY value=true
/container envs add list=billas-lab name=TELEMETRY_POLL_SEC value=10
/container envs add list=billas-lab name=FEATURE_MONITORING_PING value=true
/container envs add list=billas-lab name=FEATURE_OLT_SNMP value=true
/container envs add list=billas-lab name=OLT_POLL_SEC value=15
/container envs add list=billas-lab name=ONU_RX_SAMPLE_MIN_INTERVAL_SEC value=60
/container envs add list=billas-lab name=ONU_MISSING_POLLS_OFFLINE value=2
/container envs add list=billas-lab name=FEATURE_ROUTER_BACKUP value=true
/container envs add list=billas-lab name=FEATURE_ONU_REBOOT value=false
/container envs add list=billas-lab name=FEATURE_LICENSE value=false
/container envs add list=billas-lab name=MONITORING_DEMO value=false

# Bootstrap admin pertama (dipakai sekali di §11.5, boleh dihapus setelah itu):
/container envs add list=billas-lab name=ADMIN_USERNAME value=admin
/container envs add list=billas-lab name=ADMIN_PASSWORD value=LabAdmin!Billas2026

# Lab: matikan geocode server-side (image scratch tanpa bundle CA → panggilan
# HTTPS keluar dari kontainer bisa gagal verifikasi TLS). Peta tile dimuat
# browser host, jadi tidak terpengaruh. [SPIN]
/container envs add list=billas-lab name=NODARA_GEOCODE_ENABLED value=false
```

> Catatan **[REPO]**: `WEBHOOK_SIMULATOR_MODE=sign` menuntut minimal 1 secret gateway terisi (Midtrans + Tripay dummy di atas sudah memenuhi) sehingga webhook sintetis ditandatangani seperti aslinya; `bypass` melewati tanda tangan. Keduanya hanya di lab. Nilai lab yang menyimpang dari default dan alasannya: `OLT_POLL_SEC=15` (batas bawah valid, supaya poll OLT cepat), `ONU_RX_SAMPLE_MIN_INTERVAL_SEC=60` (default 600; supaya sampel redaman terlihat dalam latihan), `TELEMETRY_POLL_SEC=10` (default). `PAYMENT_DEFAULT_GATEWAY=qris_static` karena lab tidak punya merchant nyata.

### 11.3 Mount data `/data`

```
/container mounts add name=billas-data src=/disk1/billas-data dst=/data comment="SQLite WAL Billas"
```

Folder sumber di disk ext4. Semua yang ditulis aplikasi ke `/data` (database, `/data/backups/`, `/data/mtbackup/`) tampak di RouterOS sebagai file di `disk1/billas-data/` — bisa disalin via Winbox.

### 11.4 Buat dan jalankan container utama

```
/container config set registry-url=https://ghcr.io tmpdir=disk1/tmp
```

(Opsi B: `registry-url=http://10.66.60.20:5000`. Kalau properti `tmpdir` ditolak di versi kecil RouterOS Anda, cek `/container config print` dan pakai nama properti yang tampil — penamaan pernah berubah antar rilis. **[MANUAL]**)

```
/container add name=billas \
  remote-image=randy122-reso/billas-go:v0.4.1 \
  interface=veth1 \
  root-dir=disk1/images/billas \
  mounts=billas-data \
  envlist=billas-lab \
  start-on-boot=yes restart-policy=always logging=yes \
  cmd=serve
```

> `remote-image` = path **tanpa** host registry (host diambil dari `registry-url`). Untuk Opsi C ganti `remote-image=...` dengan `file=billas-go-lab.tar check-certificate=no`.
> Nama properti `/container add` di beberapa rilis berbeda (`envlist`/`mounts` vs variasi lama) — bila ada properti ditolak, buka bantuan `/container add` dan sesuaikan, jangan nebak. **[MANUAL]**
> Opsi healthcheck container (`healthcheck-cmd=/billas healthcheck healthcheck-interval=30s healthcheck-retries=3`) menerjemahkan healthcheck compose; tersedia di RouterOS yang mendukung properti `healthcheck-*` — kalau versi Anda belum punya, cukup lewati (status `R` tetap valid). **[MANUAL]**

```
/container start billas
```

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
  mounts=billas-data envlist=billas-lab cmd=admin-create start-on-boot=no logging=yes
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

Higienitas: setelah admin dibuat, nilai `ADMIN_PASSWORD` boleh dihapus dari envlist (`/container envs print` → hapus baris terkait) lalu `/container restart billas` — password admin tetap tersimpan di database.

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

### 12.4 PPPoE server di CHR-1 + secret pelanggan (PENTING: dibuat manual)

Fakta kunci dari kode **[REPO]** (`internal/domain/mikrotik.go`): eksekutor Billas **hanya** menjalankan job `pppoe_enable` / `pppoe_disable` / `pppoe_kick` — ia **tidak pernah membuat atau menghapus secret PPPoE**. Bila secret dengan nama yang sama tidak ada, job enable/disable dianggap sukses idempotent **tanpa mengubah apa pun**. Konsekuensinya:

- Secret pelanggan **dibuat manual di CHR-1** (di bawah), dan
- namanya **wajib sama persis** dengan `pppoe_username` pelanggan di Billas (pencarian di tabel secret memakai nama), dan
- user **hotspot** voucher justru dibuat otomatis oleh Billas (job `hotspot_create` menambah `/ip/hotspot/user`) — lihat skenario F.

```
/ip pool add name=pppoe-pool ranges=10.77.0.10-10.77.0.99
/ppp profile add name=billas-pppoe local-address=10.77.0.1 remote-address=pppoe-pool
/interface pppoe-server server add service-name=RTRWNET-LAB interface=ether3 disabled=no

# Secret manual untuk smoke test awal (§12.5):
/ppp secret add name=uji-pppoe password=LabSecret123 service=pppoe profile=billas-pppoe comment="manual uji awal"

# Secret pelanggan untuk skenario D/E/F/J/L (pppoe_username pelanggan = nama secret):
/ppp secret add name=demo-1 password=PasswordKuat1 service=pppoe profile=billas-pppoe comment="lab pelanggan demo-1"
/ppp secret add name=demo-2 password=PasswordKuat2 service=pppoe profile=billas-pppoe comment="lab pelanggan demo-2"
/ppp secret add name=demo-3 password=PasswordKuat3 service=pppoe profile=billas-pppoe comment="lab pelanggan demo-3"
```

### 12.5 PPPoE client di CHR-2

```
/interface pppoe-client add name=pppoe-out1 interface=ether1 user=uji-pppoe password=LabSecret123 \
    add-default-route=no use-peer-dns=no disabled=no
```

Verifikasi (CHR-1): `/ppp active print` harus menampilkan sesi `uji-pppoe`. Ini membuktikan jalur L2 VMnet3 + PPPoE server sehat sebelum melibatkan Billas. (Skenario D nanti mengganti kredensial klien ke `demo-1`.)

> `interface=ether1` di CHR-2 = antarmuka yang tersambung VMnet3 (satu-satunya NIC CHR-2). PPPoE hidup di L2 yang sama dengan IP manajemen — tidak masalah.

### 12.6 Firewall FTP untuk backup router (skenario K)

Billas mengunduh backup konfigurasi RouterOS via FTP dari sisi container (`FEATURE_ROUTER_BACKUP=true` sudah ON di §11.2) **[REPO]** — izinkan FTP hanya dari container:

```
/ip firewall filter add chain=input action=accept protocol=tcp dst-port=21 \
    src-address=172.18.0.2/32 comment="Billas FTP backup (LAB)" place-before=0
/ip firewall filter add chain=forward action=accept connection-state=established,related \
    comment="FTP data pasif" place-before=0
/ip service set ftp address=172.18.0.2/32 disabled=no
```

Aktifkan FTP backup **hanya di lab**; di produksi tinjau ulang pembatasan sumbernya.

### 12.7 Snapshot 4

CHR-1 `04-integrasi-siap` dan CHR-2 `02-pppoe-manual-ok`.

---

## 13. Hotspot lab + captive portal Billas

Bagian ini menyiapkan hotspot sungguhan di ether4 (VMnet4) dan mengarahkannya ke portal captive Billas (Modul 5). Klien hotspot = NIC2 Lubuntu atau adaptir VMnet4 Windows host.

### 13.1 Hotspot server di CHR-1 (ether4, segmen 10.66.62.0/24)

```
/ip pool add name=hs-pool ranges=10.66.62.10-10.66.62.99
/ip hotspot profile add name=hsprof hotspot-address=10.66.62.254 html-directory=hotspot
/ip hotspot add name=hs-lab interface=ether4 address-pool=hs-pool profile=hsprof disabled=no
/ip hotspot user profile add name=voucher-lab rate-limit=1M/1M
/ip firewall nat add chain=srcnat src-address=10.66.62.0/24 out-interface=ether1 action=masquerade comment="hotspot ke internet"
```

> `html-directory=hotspot` adalah direktori bawaan RouterOS (di CHR folder ini berada di root file system, bukan `flash/`). Cek dengan `/file print` — folder `hotspot` berisi `login.html` dll. **[MANUAL]**

Walled garden agar klien yang belum login bisa mencapai portal Billas:

```
/ip hotspot walled-garden ip add action=allow dst-address=172.18.0.2 comment="Portal Billas"
```

### 13.2 Alur portal yang diuji (semua rute nyata dari kode) [REPO]

`GET /wifi` (token HMAC diterbitkan, paket `available_on_captive` tampil) → `POST /wifi/order/{packageId}` (alur tanpa JS, kontrak 15.1) → redirect `GET /wifi/payment/{orderId}` (poster QR + polling) → setelah paid → `GET /wifi/voucher/{orderId}` (**password tampil sekali**, kontrak 14.4). Setelah voucher, job `hotspot_create` menambahkan user hotspot di CHR-1 dengan password voucher + `limit-uptime` durasi paket.

### 13.3 Jalur uji cepat (tanpa mengganti login.html — disarankan)

1. Nyalakan NIC2 Lubuntu (atau gunakan adaptir VMnet4 di host) → dapat IP dari pool hotspot `10.66.62.x` (cek di Lubuntu: `ip a`).
2. Buka browser klien ke alamat apa pun `http://...` → halaman login bawaan MikroTik muncul (intersepsi hotspot).
3. Sementara itu buka portal Billas langsung (walled garden membuatnya bisa diakses pra-login):

```
http://172.18.0.2:8080/wifi?ssid=RTRWNET-LAB&client_mac=<MAC-NIC2-KLIEN>&ip=<IP-KLIEN>&router_id=1
```

   `router_id` harus sama dengan ID router CHR-1 yang terdaftar di Billas (skenario C). Lanjutkan alur §13.2 → voucher.
4. Login di halaman login bawaan MikroTik memakai **username + password voucher** → klien boleh akses internet (rate-limit `voucher-lab` 1M/1M).

### 13.4 Opsional: redirect otomatis ke portal (integrasi penuh)

Ganti isi `hotspot/login.html` di CHR-1 (via Winbox Files → folder `hotspot`) agar klien langsung dibawa ke portal:

```html
<meta http-equiv="refresh" content="0; url=http://172.18.0.2:8080/wifi?ssid=RTRWNET-LAB&client_mac=$(mac)&ip=$(ip)&router_id=1">
```

**[SPIN]** Verifikasi pengalaman penuh captive (redirect → portal → bayar → voucher → login), catat hasilnya ke STATUS-IMPLEMENTASI. Simpan salinan `login.html` bawaan sebelum menimpanya; restore untuk kembali ke halaman login normal.

Snapshot: `05-hotspot-siap` pada CHR-1.

---

## 14. OLT palsu dengan snmpsim di Lubuntu

### 14.1 Kenapa snmpsim

Profil OLT di kode (`internal/monitoring/snmp.go`) adalah **peta OID**; klien SNMP-nya (gosnmp, v1/v2c UDP) membaca tabel ONU lewat walk, lalu mesin redaman/topologi (walk diff, mesin Rx, episode, korelasi MAC) bekerja di atasnya. Kita replika tabel OLT di Lubuntu dengan snmpsim sehingga seluruh mesin dieksercisi tanpa OLT nyata. **[REPO]**

Peta OID profil bawaan `hsgq-epon` (dibaca langsung dari `snmp.go`) — per indeks ONU `.N`: **[REPO]**

| Field | Base OID | Contoh nilai |
|---|---|---|
| sn | `1.3.6.1.4.1.34541.3.1.1.1.2` | `HSGQ-DEMO-0001` |
| mac | `1.3.6.1.4.1.34541.3.1.1.1.3` | `AA:BB:CC:DD:EE:01` |
| name | `1.3.6.1.4.1.34541.3.1.1.1.4` | `onu-demo-1` |
| ip | `1.3.6.1.4.1.34541.3.1.1.1.5` | `10.77.0.11` |
| status | `1.3.6.1.4.1.34541.3.1.1.1.6` | `1` (dianggap online: `1/true/yes/working/online/up/active`) |
| rx (custom) | `1.3.6.1.4.1.34541.3.1.1.1.7` | `-24.5` (dBm; warn bawaan -25, LOS -27) |
| tx (custom) | `1.3.6.1.4.1.34541.3.1.1.1.8` | `-2.1` |

`rx`/`tx` tidak ada di profil bawaan → diaktifkan lewat `custom_oid_json` saat mendaftarkan OLT (langkah 14.4), tepat seperti alur scan/deepscan nyata. OID uji sysInfo yang dibaca tombol `test`: `1.3.6.1.2.1.1.1.0` (sysDescr), `1.3.6.1.2.1.1.5.0` (sysName), `1.3.6.1.2.1.1.3.0` (sysUpTime). **[REPO]**

### 14.2 Fixture (format `.snmprec`, 3 ONU)

```bash
mkdir -p ~/olt-fixtures && cd ~/olt-fixtures
nano public.snmprec   # nama file = community SNMP
```

Isi `public.snmprec` (3 ONU online; Rx bervariasi; tipe `4`=octet string, `2`=integer, `67`=timeticks):

```
### sysInfo
1.3.6.1.2.1.1.1.0|4|HSGQ EPON OLT LAB (snmpsim)
1.3.6.1.2.1.1.5.0|4|olt-lab-01
1.3.6.1.2.1.1.3.0|67|12345600
### tabel ONU hsgq-epon (indeks .N)
1.3.6.1.4.1.34541.3.1.1.1.2.1|4|HSGQ-DEMO-0001
1.3.6.1.4.1.34541.3.1.1.1.3.1|4|AA:BB:CC:DD:EE:01
1.3.6.1.4.1.34541.3.1.1.1.4.1|4|onu-demo-1
1.3.6.1.4.1.34541.3.1.1.1.5.1|4|10.77.0.11
1.3.6.1.4.1.34541.3.1.1.1.6.1|2|1
1.3.6.1.4.1.34541.3.1.1.1.7.1|4|-24.5
1.3.6.1.4.1.34541.3.1.1.1.8.1|4|-2.1
1.3.6.1.4.1.34541.3.1.1.1.2.2|4|HSGQ-DEMO-0002
1.3.6.1.4.1.34541.3.1.1.1.3.2|4|AA:BB:CC:DD:EE:02
1.3.6.1.4.1.34541.3.1.1.1.4.2|4|onu-demo-2
1.3.6.1.4.1.34541.3.1.1.1.5.2|4|10.77.0.12
1.3.6.1.4.1.34541.3.1.1.1.6.2|2|1
1.3.6.1.4.1.34541.3.1.1.1.7.2|4|-25.8
1.3.6.1.4.1.34541.3.1.1.1.8.2|4|-2.0
1.3.6.1.4.1.34541.3.1.1.1.2.3|4|HSGQ-DEMO-0003
1.3.6.1.4.1.34541.3.1.1.1.3.3|4|AA:BB:CC:DD:EE:03
1.3.6.1.4.1.34541.3.1.1.1.4.3|4|onu-demo-3
1.3.6.1.4.1.34541.3.1.1.1.5.3|4|10.77.0.13
1.3.6.1.4.1.34541.3.1.1.1.6.3|2|1
1.3.6.1.4.1.34541.3.1.1.1.7.3|4|-19.2
1.3.6.1.4.1.34541.3.1.1.1.8.3|4|-2.3
```

### 14.3 Jalankan responder

```bash
cd ~/olt-fixtures
snmpsim-command-responder --agent-udpv4-endpoint=0.0.0.0:1161 --data-dir=.
```

Port 1161 dipakai supaya tidak perlu root (port 161). Uji dari Lubuntu sendiri:

```bash
snmpwalk -v2c -c public 127.0.0.1:1161 1.3.6.1.4.1.34541.3.1.1.1.2
```

harus menjawab `HSGQ-DEMO-0001..0003`.

### 14.4 Registrasi OLT di Billas

1. UI admin → `/admin/nodara/olts` → tambah OLT: host `10.66.60.20` (NIC1 Lubuntu), port `1161`, SNMP `v2c`, community `public`, profil **HSGQ EPON (hsgq-epon)**. **[REPO]**
2. Tombol `test` → sysInfo harus terbaca (sysDescr/sysName/sysUpTime dari fixture).
3. Jalankan `scan` → profil `hsgq-epon` terdeteksi menjawab. Simpan `custom_oid_json` untuk rx/tx:

```json
{"rx": "1.3.6.1.4.1.34541.3.1.1.1.7", "tx": "1.3.6.1.4.1.34541.3.1.1.1.8"}
```

4. Verifikasi CLI (container sekali-pakai, pola §11.5): `cmd=olt-poll-once` → harus mencetak `OLT olt-lab-01: profil HSGQ EPON (belum terverifikasi) + custom, ONU terbaca 3, online 3, SNMP ok`. **[REPO]**
5. Label profil tetap **belum terverifikasi** — itu memang perilaku jujur repo (keputusan tertutup #25) sampai fixture walk dari OLT nyata masuk ke repo test. Lab menuntaskan mesinnya, bukan klaim vendor-nya. **[REPO]**

Snapshot: `02-snmpsim-ok` pada Lubuntu (bersama folder `~/olt-fixtures` — snapshot menyimpan seluruh VM).

---

## 15. Rantai uji emas — matriks skenario A–S

Bagian ini adalah inti SOP pengujian penuh. Format tiap skenario: **Langkah → Hasil diharapkan → Bukti yang dicatat**; setiap skenario menyebut file/variabel/kontrak yang menjadi dasarnya (prinsip: semua langkah mengikuti kode yang benar-benar ada di repo). Kumpulkan bukti ke folder `bukti-lab/` (screenshot + output konsol + export `.rsc`) untuk direkonsiliasi ke `docs/STATUS-IMPLEMENTASI.md` (Lampiran B).

Urutan yang disarankan: **A, B, C** (fondasi) → **D, E, F, G, H** (billing + pembayaran + hotspot) → **I, J, K** (BurstCalc + Modul 11) → **L, M, N** (OLT + pemetaan + role) → **O, P, Q, R, S** (remote + demo + restore + ukur + endpoint ping). Semua akses UI dari browser host/Lubuntu ke `http://10.66.60.254:8080` (login admin Billas). Ambil snapshot sebelum skenario destruktif (D, P, Q). Pola **container sekali-pakai** untuk subcommand CLI mengikuti §11.5 (ganti `cmd=...` saja; untuk Opsi B/C ganti `remote-image` sesuai).

### A. Migrate idempotent + admin pertama

- **Langkah**: jalankan container sekali-pakai `cmd=migrate` **dua kali** (root-dir sama). Baris log harus mencetak `migrate ok: user_version=2 tables=N`. Ingat juga: `serve` selalu menjalankan migrate idempotent saat boot — itu kontrak yang sama yang diuji. **[REPO]**
- **Hasil diharapkan**: tidak ada error, tidak ada duplikasi seed; run kedua berhenti dengan aman.
- **Bukti**: log container kedua kali.

### B. Health & readiness

- **Langkah**: `curl http://10.66.60.254:8080/health` dan `/ready` (§11.7); juga `cmd=healthcheck` (yang dipakai healthcheck container).
- **Hasil diharapkan**: `/health` → 200 OK; `/ready` menampilkan semua field Modul 11 sesuai env (`nodara`, `telemetry`, `olt_snmp`, `static_endpoints`, `onu_reboot`, `router_backup`, `license`, `monitoring_demo`).
- **Bukti**: output kedua endpoint.

### C. Registrasi router CHR + test koneksi

- **Langkah**: UI admin → daftarkan router: host `172.18.0.1`, port API `8728`, user `billing-api`, password (§12.1), `use_tls=0` → tombol `test`.
- **Hasil diharapkan**: ringkasan `ok: N sesi aktif, N secret` (persis format `TestRouter` di `internal/domain/mikrotik.go`) — N sesi = 1 bila CHR-2 sedang dial `uji-pppoe`. **[REPO]**
- **Bukti**: screenshot tombol test.
- **Catatan**: bila `use_tls=1` dengan `tls_insecure=1` tanpa fingerprint, **apply/restore BurstCalc ditolak** (`CheckBurstTLS`, kontrak 12.9) — diuji sekali sebagai test negatif di skenario I. **[REPO]**

### D. Pelanggan → invoice → markPaid manual → isolir nyata

- **Langkah**: di UI buat paket PPPoE lab + pelanggan `demo-1` (isi `pppoe_username` = **`demo-1`** — harus sama persis dengan nama secret §12.4, router = CHR-1 terdaftar) + invoice. Ganti kredensial PPPoE client CHR-2 ke `demo-1`/`PasswordKuat1` → pastikan sesi naik. Bayar invoice manual dari form admin → percepat cron isolir dengan container sekali-pakai `cmd=cron-run` (atau set `CRON_INTERVAL_ISOLIR` kecil di envlist lalu restart).
- **Hasil diharapkan di CHR-1**: `/ppp secret print` → secret `demo-1` menjadi `disabled=yes`; sesi aktif CHR-2 putus (job `pppoe_disable` + `pppoe_kick` — Billas **hanya** enable/disable/kick, tidak pernah membuat secret; §12.4). Unisolir dari UI → `disabled=no`, CHR-2 dial ulang online. Pelanggan dalam masa garansi (`PPPOE_SERVICE_GUARANTEE_DAYS`) di-skip isolir. **[REPO]**
- **Bukti**: screenshot secret sebelum/sesudah + `/ppp active print` + ping dari CHR-2.
- **[SPIN] catat**: latihan ini menutup "spike RouterOS API lab".

### E. Isolir via webhook simulator (Modul 6) — rantai penuh uang

- **Langkah**: dari UI admin Modul 6, dispatch webhook provider `tripay` (atau `midtrans`) event `paid` mode `sign` ke invoice demo-1 yang jatuh tempo (target `invoice`, ID invoice).
- **Hasil diharapkan**: run tercatat di `simulator_runs` (signature ter-mask), invoice paid (markPaid monoton), `retry_queue` terisi job `pppoe_disable` → worker mengeksekusi ke CHR-1 → sesi `demo-1` putus. Webhook sintetis menandai header `X-Billas-Simulated: 1`. Uji juga event `pending`/`failed`/`expired` (tidak melunasi) dan mode `bypass`. **[REPO]**
- **Bukti**: halaman run simulator + `/ppp active print` sebelum/sesudah.

### F. Hotspot voucher + captive portal (Modul 5)

- **Langkah**: dari klien hotspot (NIC2 Lubuntu / adaptir VMnet4 host) ikuti alur §13.3: buka portal `/wifi` → pilih paket captive (`available_on_captive`) → order → bayar via Modul 6 (event `paid`, target `order`) → buka `/wifi/voucher/{orderId}` → catat username+password → login di halaman login hotspot dengan kredensial voucher.
- **Hasil diharapkan**: voucher password dibuat crypto/rand tanpa karakter `0O1lI`; **user hotspot dibuat otomatis di CHR-1** oleh job `hotspot_create` (`/ip/hotspot/user/print`, `limit-uptime` = durasi paket) — kontras dengan secret PPPoE yang manual (§12.4); klien login nyata dengan rate-limit `voucher-lab`; buka `/wifi/voucher/{orderId}` kedua kali → password **tidak tampil lagi** (AlreadyShown). Kick/isolir hotspot dari UI → `/ip/hotspot/active/print` kosong. **[REPO]**
- **Bukti**: screenshot portal, payment, voucher, hotspot user CHR, halaman login.

### G. QRIS statis + kode tetap + rekonsiliasi manual (Modul 8)

- **Langkah**: generate poster QRIS statis dari UI (payload dummy) → scan poster dari layar dengan **dua aplikasi** bank/e-wallet di HP → set env `QRIS_STATIC_PAYLOAD=<payload-dummy>` lalu jalankan container sekali-pakai `cmd=qris-inspect` (tanpa argumen, payload diambil dari env). Uji `cmd="qris-assign-fixed-codes --dry-run"` lalu tanpa dry-run. Buat claim QRIS, cocokkan via SOP BRImerchant di README (rekonsiliasi manual), buat satu kasus unmatched.
- **Hasil diharapkan**: tag 01/53/59 terbaca, NMID ter-mask, CRC valid; kode tetap ter-assign terkecil tanpa tabrakan; claim dikonfirmasi hanya dari riwayat merchant (di lab: form matched/unmatched). **[REPO]**
- **Bukti**: foto scan 2 aplikasi + output CLI.
- **Catatan**: tidak ada dana berpindah (payload uji) — item spike "QRIS ter-scan 2 aplikasi" terbukti **sebagian** (scan & parsing nyata; dana nyata tetap menunggu merchant).

### H. API tester (Modul 7)

- **Langkah**: kirim GET ke `/merchant/transaction/list` (Tripay sandbox) tanpa kunci dan dengan kunci sandbox; coba path di luar whitelist dan URL absolut.
- **Hasil diharapkan**: tanpa kunci → pesan jelas "belum dikonfigurasi"; dengan kunci → status HTTP tercatat di `api_tester_runs` dengan respons ter-mask (respons 401 dari sandbox pun tetap tercatat); path di luar whitelist ditolak; URL absolut/redirect ditolak (SSRF-safe dari konstruksi). **[REPO]**
- **Bukti**: halaman run API tester.

### I. BurstCalc (Modul 9) — kalkulator, apply, drift, restore

- **Langkah**:
  1. Lihat address sesi `demo-1` di `/ppp active print`, lalu buat simple queue: `/queue simple add name=q-burst target=<address-sesi-demo-1>/32 max-limit=2M/2M`.
  2. Kalkulator di UI: masukkan target spike → lihat rumus integer D13 + warnings semua kode (12.9) — tidak menyentuh router.
  3. `burst_list_targets` (jenis queue) → target terbaca.
  4. `burst_apply` ke `q-burst` → read-back (BurstRead) → bandingkan `/queue simple print detail` di CHR-1.
  5. Drift: ubah manual di CHR (`/queue simple set q-burst max-limit=5M/5M`) → jalankan cek drift.
  6. Konflik: ubah target dari sisi lain lalu apply tanpa refresh → 409.
  7. `burst_restore` → nilai semula; journal ter-audit.
- **Hasil diharapkan**: apply idempotent (apply kedua tanpa perubahan = sukses tanpa tulis), read-back cocok, drift terdeteksi, konflik 409, restore berpagar. Test negatif TLS (skenario C): router `use_tls=1`+`tls_insecure=1` tanpa fingerprint → apply/restore **ditolak** (`CheckBurstTLS`). **[REPO]**
- **Bukti**: output UI + `/queue simple print detail` tiap langkah.

### J. Nodara presence + telemetri (Modul 11)

- **Langkah**: pastikan `NODARA_REST_PASS` terisi (§12.2 + restart container) → tunggu poller aktif (`NODARA_POLL_ACTIVE_SEC=10`) → buka halaman Nodara → putus/dial ulang PPPoE demo-1 (`/ppp secret disable demo-1` lalu enable, atau restart CHR-2) → amati. Verifikasi CLI `cmd=nodara-poll-once`: `router chr1-lab: sesi aktif N, secret N, belum terpetakan N, REST ok`. **[REPO]**
- **Hasil diharapkan**: status pelanggan online/offline berganti tepat (diff tulis-hanya-perubahan), episode putus event 1x + pulih 1x, rate telemetri counter→rate tidak negatif/melompat, WAN `bw_daily` flush per menit, router CHR tampil (CPU/RAM/uptime dari REST), SSE update real-time (maks `NODARA_SSE_MAX_CLIENTS=20` klien). Matikan VM CHR-2 → pelanggan jatuh status sesuai mesin status (`NODARA_STATUS_*`) setelah polling gagal bertahan; nyalakan lagi → pulih. **[REPO]**
- **Bukti**: screenshot berurutan + `/ready`.

### K. Nodara backup router + restore konfigurasi (Modul 11)

- **Langkah**: fitur sudah ON (§11.2 + firewall FTP §12.6). Di UI `/admin/nodara/backup` jalankan backup router CHR-1 → unduh file → verifikasi juga CLI `cmd="router-backup-run --router <ID>"` (mencetak nama file + SHA256). Buka file export-nya.
- **Hasil diharapkan**: export **tanpa secret** (tidak ada password di file), unduh via FTP pasif ter-batasi sumber container, SHA256 tercatat, retensi berjalan; catatan kontrak: import/restore mengembalikan konfigurasi **tanpa password** — secret diisi ulang manual; tidak ada route restore di v1.0. **[REPO]**
- **Bukti**: daftar file di `/data/mtbackup/` (terlihat di Winbox Files pada `disk1/billas-data/mtbackup/`) + isi file export + output CLI.

### L. OLT snmpsim: walk, redaman, korelasi ONU (Modul 11)

- **Langkah**: tunggu poll OLT (`OLT_POLL_SEC=15`) → halaman OLT → edit fixture `public.snmprec`: Rx demo-1 dari `-24.5` ke `-26.2` (di bawah WARN -25) → restart snmpsim → tunggu 2 siklus → hapus baris status demo-2 (offline) → tunggu `ONU_MISSING_POLLS_OFFLINE=2` poll.
- **Hasil diharapkan**: ONU masuk dan terbaca 3; Rx lemah → event 1x (tidak membanjir); osilasi kecil tidak menghasilkan sampel beruntun (gate delta 0.5 dB / interval 60 s di lab); demo-2 → offline setelah 2 poll hilang; korelasi MAC otomatis ke pelanggan `demo-1` (via username PPPoE); link manual menang atas otomatis; denominator ODP sesuai aturan eligible; reboot ONU **ditolak** karena `FEATURE_ONU_REBOOT=false` (audit tercatat); scan/deepscan admin-only (viewer/operator 403). **[REPO]**
- **Bukti**: screenshot mesin status + event + sampel Rx.

### M. Pemetaan & topologi (mentitik)

- **Langkah**: dari atas OLT → PON → ODC → ODP di `/admin/nodara/*` (titik koordinat manual, haversine D27) → assign demo-1..3 per ODP → cek denominator tiap ODP → nyalakan notifikasi (Telegram dummy token → biarkan gagal kirim, atau webhook ke endpoint uji) → matikan lagi.
- **Hasil diharapkan**: peta memuat tile OSM/satellite (`NODARA_MAP_*`), jarak terhitung, kode tampil (D26), notifikasi via outbox dengan dedup + cooldown (`NODARA_NOTIFY_COOLDOWN_SEC`), tidak ada notifikasi dobel. Geocode server-side OFF di lab (§11.2) — peta tetap jalan (tile dimuat browser). **[REPO]**
- **Bukti**: screenshot peta + outbox.

### N. Role viewer/operator (D28/D37)

- **Langkah**: buat user viewer dan operator dari UI → coba akses route billing/backup/lisensi dengan viewer; coba ping manual + link ONU + reboot (flag OFF) dengan operator.
- **Hasil diharapkan**: viewer = 403 untuk semua tulis dan billing; operator bisa ping/link sesuai subflag, tapi 403 untuk billing, backup router, lisensi, tulis nodes.
- **Bukti**: matriks 403 (screenshot).

### O. ZeroTier remote (Modul 10, opsional)

- **Langkah**:
  1. Buat akun `my.zerotier.com` → buat network → atur managed IPv4 (contoh `10.147.0.0/24`) → salin Network ID.
  2. CHR-1 (RouterOS punya ZeroTier bawaan):

```
/zerotier add name=zt-lab network=<NETWORK-ID>
/zerotier print
```

     Otorisasi member baru di my.zerotier.com (centang *Allowed*). Tunggu interface `zt-lab` dapat IP (mis. `10.147.0.10`).
  3. Lubuntu: `curl -s https://install.zerotier.com | sudo bash` lalu `sudo zerotier-cli join <NETWORK-ID>` (otorisasi juga).
  4. dst-nat agar UI terjangkau via ZeroTier:

```
/ip firewall nat add chain=dstnat dst-address=10.147.0.10 protocol=tcp dst-port=8080 \
    action=dst-nat to-addresses=172.18.0.2 to-ports=8080 comment="UI via ZeroTier"
```

  5. Aktifkan Modul 10 lalu `/container restart billas`:

```
/container envs add list=billas-lab name=FEATURE_ZEROTIER_REMOTE value=true
/container envs add list=billas-lab name=ZEROTIER_REMOTE_HOST value=10.147.0.10
/container envs add list=billas-lab name=ZEROTIER_REMOTE_ALLOWED_SOURCES value=10.147.0.0/24
```

  6. Uji dari Lubuntu: akses UI via IP ZeroTier CHR; coba akses dari sumber di luar allowlist (mis. ubah allowlist kecil) → ditolak.
- **Hasil diharapkan**: ingress guard klasifikasi CIDR + host pin (host **IP literal**, allowlist minimal 1 CIDR, tidak boleh `0.0.0.0/0`/`::/0`, umur session 900–28800 dtk — validasi `Validate()`); cookie session ZeroTier `billas_session_zt`; route terlarang tetap diblokir. Default port ingress ZeroTier ada di env `ZEROTIER_REMOTE_PORT` (8081) — verifikasi apakah aplikasi juga melayani port terpisah ini. **[REPO]**
- **[SPIN] catat temuan di bawah §17.8.6 rencana induk.**

### P. Banner data basi + demo mode

- **Langkah 1**: matikan proses poller (stop container ±2 menit, ATAU matikan snmpsim + www-ssl) → buka halaman Nodara.
- **Hasil 1**: banner "data basi" muncul; status pelanggan **TIDAK berubah** karena polling gagal (kontrak 12.11). **[REPO]**
- **Langkah 2**: aktifkan demo — ubah envlist: `MONITORING_DEMO=true` **dan `FEATURE_ROUTER_BACKUP=false`** (kombinasi demo + router_backup/onu_reboot **ditolak boot** oleh `Validate()`; balikkan lagi setelah selesai), restart container → UI tampil snapshot sintetis per menit (menit 0 → 1/3 offline) → pastikan **tidak ada tulisan DB baru** (presence/event tetap bersih) → kembalikan `MONITORING_DEMO=false` + `FEATURE_ROUTER_BACKUP=true`. **[REPO]**
- **Bukti**: screenshot banner + halaman demo + log boot.

### Q. Backup database + restore drill (butir Fase 8)

- **Langkah**: container sekali-pakai `cmd=backup` → file `VACUUM INTO` muncul di `/data/backups/` → salin keluar via Winbox (`disk1/billas-data/backups/`) → jalankan `restore-check` (di Windows: build `billas.exe` lalu `.\billas.exe restore-check --db <path>`; output `user_version=2 tables=39 customers=... invoices=... nodes=... titik=...`) → simulasi bencana: tambahkan byte acak ke salinan file → `restore-check` harus menolak → drill restore penuh: stop container, ganti isi `disk1/billas-data/billas.db` (hapus juga `billas.db-wal`/`-shm` bila ada) dengan file backup bersih, start container → login dan data kembali ke titik backup. **[REPO]**
- **Hasil diharapkan**: backup WAL-safe, restore-check membedakan DB baik/rusak, aplikasi hidup setelah restore. Dokumentasikan langkah + durasi.
- **Bukti**: daftar backup + output restore-check + screenshot pasca-restore.
- **[SPIN] catat**: hasil ini juga menjawab butir "SQLite terkunci proses kedua" (restore-check membuka salinan read-only saat container jalan).

### R. Ukur size/RAM perangkat target (butir Fase 16–19)

- **Langkah**:

```
/container print detail            # status container (R), root-dir usage
/container config print            # memory-current: RAM dipakai container
/system resource print             # total RAM/free, versi, uptime CHR
/file print                        # ukuran disk1/billas-data
```

  Bandingkan RAM idle vs saat semua kolektor jalan (set `FEATURE_NODARA=false` sementara + restart, ukur, balikkan).
- **Hasil diharapkan**: angka nyata (ukuran image di `disk1/images/billas`, RAM idle vs beban kolektor) untuk tabel "ukur size/RAM di perangkat target". Catat versi RouterOS juga.
- **Bukti**: output konsol.

### S. Endpoint statis ping — kolektor tercepat, tanpa SNMP (bonus)

- **Langkah**: UI `/admin/nodara/endpoints` → tambah endpoint `10.66.61.2` (CHR-2) dan `10.66.60.20` (Lubuntu) → matikan VM CHR-2 (atau lepas NIC-nya) → tunggu interval ping (`STATIC_PING_INTERVAL_SEC` default 60 dtk) → nyalakan lagi.
- **Hasil diharapkan**: transisi status endpoint "2 gagal → offline, 1 sukses → online"; endpoint tidak masuk denominator ODP. Ini latihan tercepat menguji kolektor Modul 11 tanpa SNMP sama sekali — boleh dikerjakan lebih awal, langsung setelah skenario B. **[REPO]**
- **Bukti**: screenshot transisi status endpoint.

---

## 16. Snapshot dan siklus ulang lab

Titik snapshot yang disarankan (semua sudah dibuat bertahap):

| VM | Snapshot | Isi |
|---|---|---|
| CHR-1 | `01-chr1-dasar` | RouterOS segar + IP + NAT + DHCP |
| CHR-1 | `02-chr1-container-siap` | Paket container + device-mode + disk ext4 |
| CHR-1 | `03-billas-jalan` | Billas jalan + admin dibuat |
| CHR-1 | `04-integrasi-siap` | billing-api + nodara-read + REST + PPPoE server + FTP backup |
| CHR-1 | `05-hotspot-siap` | Hotspot ether4 + walled garden + portal |
| CHR-2 | `01-chr2-dasar` / `02-pppoe-manual-ok` | sesuai nama |
| Lubuntu | `01-lub-dasar` / `02-snmpsim-ok` | sesuai nama (termasuk folder `~/olt-fixtures`) |

Mengulang latihan destruktif (restore drill, isolir massal, demo mode): *Revert to Snapshot* `04-integrasi-siap`/`05-hotspot-siap` di semua VM → lab kembali bersih dalam ±2 menit. Untuk mengulang dari benar-benar nol: hapus semua VM dan ulang dari §6 (jangan hapus VMnet — §5 cukup sekali).

**Kebersihan state**: `/data` ada di disk ext4 terpisah; revert snapshot CHR-1 **membawa serta isi disk2** (snapshot menyimpan seluruh VM). Kalau ingin database bersih tanpa revert: stop container, hapus `disk1/billas-data/billas.db*` via Files, start container → migrate mengisi ulang schema + seed, lalu buat ulang admin (§11.5).

---

## 17. Troubleshooting

| Gejala | Sebab umum | Solusi |
|---|---|---|
| VM CHR boot → "no bootable device" | Disk controller tidak cocok | VM Settings → disk CHR → pindah ke controller **SATA**; pastikan memakai file `.vmdk` hasil ekstrak ZIP (bukan ZIP-nya) |
| `ether2` tidak dapat IP / salah urutan | Urutan PCI beda dengan asumsi | `/interface print` — cocokkan MAC dengan Winbox/VM Settings; sesuaikan skrip §6.4 pada nama antarmuka yang benar |
| CHR-1 tidak dapat internet | DHCP client gagal / VMnet8 bukan NAT | `/ip dhcp-client print` → status harus `bound`; cek Virtual Network Editor VMnet8 |
| Menu `/container` tidak ada | Paket npk belum terpasang / versi npk beda dengan RouterOS | `/system package print` harus menampilkan `container`; unduh `.npk` versi **sama persis** |
| `container=yes` tidak mau nempel setelah reboot | device-mode dikonfirmasi dengan reboot biasa (dibatalkan) | Ulangi `/system/device-mode/update container=yes` lalu **power cycle VM dari VMware** dalam 5 menit **[MANUAL]** |
| `/disk print` kosong | Disk SATA belum terdeteksi | Matikan VM → pastikan disk 8 GB ada di Settings → nyalakan; cek `/disk print` lagi |
| Container stuck `extracting` | Disk penuh / tar rusak | Cek `/disk print` dan sisa ruang; build ulang tar (Opsi C); cek ukuran `/file print` |
| Pull image gagal / status `F` | DNS, registry-url, paket privat, atau RAM kurang | `/ip dns print`; cek `registry-url` (GHCR tanpa `/v2`, tanpa trailing path); publikasikan paket atau isi username/password; naikkan RAM VM |
| Kontainer mati berulang | Validasi env gagal di boot | `/log print where topics~"container"` — pesan error **menyebut nama env**; perbaiki `/container/envs` |
| `MONITORING_DEMO=true` → container mati boot | Kombinasi dilarang `Validate()`: demo + `FEATURE_ROUTER_BACKUP`/`FEATURE_ONU_REBOOT` | Matikan `FEATURE_ROUTER_BACKUP` (dan pastikan `FEATURE_ONU_REBOOT=false`) saat demo **[REPO]** |
| `migrate` error DB | Mount `/data` tidak nyambung | Cek `/container mounts print`; `dst` harus persis `/data` |
| Perlu masuk shell container | Image scratch tanpa shell | Jalankan image `-debug` (Alpine) dengan `root-dir` baru + mount sama (§10) |
| Login admin gagal | Admin belum dibuat | Ulangi pola §11.5 (`cmd=admin-create`) |
| Klien PPPoE tidak dial | secret/service mismatch | Samakan `service-name=RTRWNET-LAB`; PPPoE client harus di interface VMnet3 (ether1 CHR-2); `/log print where topics~"ppp,debug"` |
| Isolir tidak menendang | Nama secret ≠ `pppoe_username` pelanggan di Billas | Secret CHR harus bernama **sama persis** (Billas tidak membuat secret, §12.4); cek `retry_queue` di UI **[REPO]** |
| `permission denied` saat Billas toggle secret / job hotspot | User `billing-api` salah/belum ada | §12.1; cek log worker di `/log` + `retry_queue` di UI |
| Webhook simulator gagal verifikasi (mode sign) | Kunci provider kosong | Isi `TRIPAY_PRIVATE_KEY`/`MIDTRANS_SERVER_KEY` dummy (§11.2) **[REPO]** |
| Hotspot: klien tidak dapat IP / portal tidak terbuka | DHCP hotspot / walled garden / NIC salah | Klien harus di VMnet4; `/ip hotspot print` aktif; walled garden allow `172.18.0.2`; cek pool `hs-pool` |
| REST gagal dari container (nodara) | www-ssl mati / sertifikat / kredensial | §12.1–12.2; `NODARA_REST_TLS_INSECURE=true` untuk self-signed; `/ready` menunjukkan status nodara |
| snmpsim tidak menjawab | Community salah / port / fixture | Nama file fixture = community; uji `snmpwalk -v2c -c public 10.66.60.20:1161` dari Lubuntu |
| Walk 0 ONU | OID tidak menjawab | Pastikan fixture memakai base OID §14.1 dengan indeks `.N` dan tipe nilai benar (`4` string, `2` integer) |
| Rx tidak tersimpan | Di luar rentang -50..10 dBm atau gate delta/interval | Sesuaikan nilai fixture; `ONU_RX_SAMPLE_MIN_DELTA_DB`/`ONU_RX_SAMPLE_MIN_INTERVAL_SEC` **[REPO]** |
| Notifikasi tidak keluar | Cooldown 900 s / outbox retry / token dummy | Tunggu cooldown; cek outbox di UI; dummy token Telegram memang gagal kirim |
| SSE tidak update | Klien > 20 (`NODARA_SSE_MAX_CLIENTS`) | Tutup tab lama |
| `curl` dari host ke `172.18.0.2` gagal | Belum ada rute | Pakai dst-nat (§11.6 Cara 1) atau `route add` (Cara 2) |
| Lubuntu tidak dapat internet | DHCP CHR-1 / masquerade | IP harus dari pool `10.66.60.x`, gateway `10.66.60.254`; cek aturan masquerade §6.4 |
| UI lambat sekali | Lisensi CHR free (1 Mbit/s kirim) | Normal untuk lab; jangan uji throughput |

---

## 18. Teardown dan larangan

Larangan yang berlaku selama lab (rekap aturan besi §2):

1. **Jangan** menyalin `.env`/envlist lab ke produksi (berisi flag simulator/API tester/demo ON).
2. **Jangan** mendaftarkan router/OLT produksi di Billas lab, atau memasukkan kredensial produksi ke tabel router/OLT lab.
3. **Jangan** memakai QRIS payload milik merchant nyata untuk uji rekonsiliasi lab.
4. Rekam semua temuan bug/penyimpangan ke issue repo dengan label `lab-chr` — temuan lab adalah input rekonsiliasi checklist berikutnya (Fase 8).

Teardown saat lab dibongkar:

1. Arsip dulu: `/export hide-sensitive` di CHR-1 dan CHR-2 sebagai arsip konfigurasi lab, plus salinan folder `bukti-lab/`.
2. Matikan semua VM, hapus VM dari library dan **hapus file** dari `D:\VM\lab-billas\`.
3. Virtual Network Editor → hapus VMnet2/VMnet3/VMnet4 (atau set DHCP off dan biarkan).
4. Hapus `route add` Windows (jika dipakai): `route delete 172.18.0.0`.
5. (Opsional) Cabut anggota ZeroTier network & hapus network di my.zerotier.com.
6. Semua kredensial di dokumen ini hanya kredensial lab — tidak ada yang perlu dipakai ulang.

---

## 19. Ringkasan urutan kerja (cheat sheet)

1. Instal VMware + buat VMnet2/3/4 — §4–5
2. VM CHR-1 + konfigurasi dasar — §6
3. VM CHR-2 — §7
4. VM Lubuntu + perkakas (snmp, snmpsim) — §8
5. Paket container + device-mode + disk ext4 — §9
6. Sediakan image (GHCR / registry lokal / tar) — §10
7. veth + envlist + mounts + container + admin pertama + akses UI — §11
8. User router (billing-api, nodara-read) + REST + tolak-tulis + PPPoE server + secret + FTP — §12
9. Hotspot + walled garden + portal — §13
10. snmpsim + registrasi OLT + custom OID — §14
11. Skenario A–S sesuai urutan — §15
12. Rekonsiliasi bukti ke `docs/STATUS-IMPLEMENTASI.md` — Lampiran B

---

## Lampiran A — Cheat sheet perintah

**RouterOS CHR-1 (semua di dokumen ini):**

```
# container
/system package print
/system device-mode print
/disk print
/disk format sata2 file-system=ext4 label=container-data
/container config print
/container print
/container print detail
/container start billas
/container restart billas
/container stop billas
/container remove billas-admin
/container mounts print
/container envs print
/log print where topics~"container"

# jaringan & integrasi
/interface veth print
/ip firewall nat print
/ip service print
/certificate print
/ppp secret print
/ppp active print
/ip hotspot print
/ip hotspot user print
/ip hotspot active print
/queue simple print detail
/zerotier print
/tool fetch url="http://172.18.0.2:8080/health" mode=http
```

**Billas (di dalam container, via container sekali-pakai `cmd=...` atau saat build di PC):** **[REPO]**

```
serve                    # server HTTP + worker + cron ticker (CMD default image)
migrate                  # skema idempotent, cetak user_version + jumlah tabel
healthcheck              # GET /health lokal (dipakai healthcheck-cmd)
admin-create             # admin pertama (--username/--password atau env ADMIN_*)
backup                   # VACUUM INTO ke /data/backups/
cron-run                 # semua task cron sekali (isolir, invoice, backup, dst.)
qris-inspect             # tag 01/53/59 + NMID ter-mask + CRC (payload dari argumen/env)
qris-assign-fixed-codes --dry-run
restore-check --db <path>
nodara-poll-once         # ringkasan sesi+secret semua router (ter-mask)
olt-poll-once --olt <ID> # walk OLT sekali tanpa menulis onu_devices
router-backup-run --router <ID>
license-status
```

**Curl lab (dari Lubuntu/host):**

```bash
curl http://10.66.60.254:8080/health
curl http://10.66.60.254:8080/ready
snmpwalk -v2c -c public 10.66.60.20:1161 1.3.6.1.4.1.34541.3.1.1.1.2
```

## Lampiran B — Pemetaan butir "MENUNGGU PERANGKAT" ke latihan lab

Sumber daftar butir: `docs/STATUS-IMPLEMENTASI.md` (Fase 8, 16–19, dan bagian "Test perangkat nyata yang dicatat MENUNGGU PERANGKAT"). **[REPO]** Kolom "sisa" adalah yang **tidak** bisa dituntaskan di lab dan tetap milik jendela perangkat nyata.

| Butir status | Ditutup oleh | Status di lab | Sisa untuk perangkat nyata |
|---|---|---|---|
| Spike RouterOS API lab (rosapi) | C, D, E, F, I | Penuh (RouterOS asli di CHR) | — |
| Spike REST `nodara-read` termasuk tolak-tulis | §12.3 + J | Penuh | — |
| Walk OLT nyata + fixture profil | §14 + L | Mesin penuh; fixture tetap dari snmpsim | Walk OLT asli → fixture vendor nyata (label profil naik ke "terverifikasi") |
| GPON scan/deepscan | §14 (coba profil `fiberhome` pada fixture) | Mekanik saja | Perilaku GPON vendor nyata |
| QRIS ter-scan 2 aplikasi | G | Scan + parsing nyata (payload dummy) | Pembayaran dana nyata via merchant |
| Restore drill (DB + router) | K, Q | Penuh di lab | Restore ke router produksi |
| Spike ZeroTier §17.8.6 | O | Sebagian (VM + native RouterOS) | Topologi ZeroTier nyata |
| Tailscale Funnel | (opsional, pola O) | Sebagian | Perangkat nyata |
| Ukur size/RAM perangkat target | R | Penuh untuk CHR | Angka di hardware fisik |
| SQLite terkunci proses kedua | Q | Penuh di lab (restore-check baca salinan saat container jalan) | — |
| Smoke staging + deploy pertama (Fase 8) | Seluruh SOP | Penuh di CHR | Deploy ke MikroTik fisik |

Setiap baris yang selesai di lab: tick item terkait di bagian rekonsiliasi `docs/STATUS-IMPLEMENTASI.md` dengan menyebut "bukti lab CHR <tanggal>, bukti: <nama file>" (aturan Bab 22: catat dulu di dokumen, kode mengikuti dokumen). Semua [SPIN] yang selesai dicatat sama.

## Lampiran C — Referensi

- Manual RouterOS: Container (`manual.mikrotik.com/docs/containers`), CLI `/container` (`.../docs/cli-reference/container`), VETH (`.../docs/containers/veth`), Disk (`.../docs/cli-reference/disk`), CHR Installation, CHR Licensing, Hotspot (login variables + walled garden).
- Unduhan: `mikrotik.com/download/chr` (image VMDK), `mikrotik.com/download` (Extra Packages `container-*_x86_64.npk`), `lubuntu.me/downloads`, `support.broadcom.com` (VMware Workstation Pro).
- Repo ini: `README.md` (quickstart + aktivasi Modul 11 + SOP BRImerchant), `.env.example`, `internal/config/env.go` (validasi + nama env), `cmd/billas/main.go` (13 subcommand), `internal/domain/mikrotik.go` (peta job eksekutor: enable/disable/kick PPPoE + create/disable/remove/kick hotspot), `internal/monitoring/snmp.go` (profil OLT + OID), `docker/Dockerfile` (ENTRYPOINT/CMD/VOLUME), `docker/Dockerfile.alpine` (varian debug), `.github/workflows/build-push.yml` (image GHCR per tag `v*`), `deploy/mikrotik/nodara-read.rsc`, `deploy/mikrotik/monitoring-firewall.rsc`, `docs/STATUS-IMPLEMENTASI.md`, `docker-compose.yml` (healthcheck + port).
- Rencana induk: `docs/Billas-Go-V1-5-Rencana-Pengembangan-Terpadu.md` (§17.8.6 ZeroTier, Bab 8.3 eksekutor, Bab 10 env, Bab 22 aturan dokumentasi; kontrak 12.9 BurstCalc TLS, 12.11 monitoring, 14.4 voucher sekali tampil, 15.1 alur tanpa JS, 15.3 poster fallback, D13/D26/D27/D28/D37).

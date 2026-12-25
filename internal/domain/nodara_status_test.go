package domain

import (
        "testing"
        "time"
)

func statusCfg() StatusConfig {
        return StatusConfig{DownPercent: 75, WarnPercent: 50, DownMinCustomers: 3, HoldSec: 20, BurstWindowSec: 120}
}

func at(s string) time.Time {
        loc, _ := time.LoadLocation("Asia/Jakarta")
        _ = s
        return time.Date(2026, 12, 24, 8, 0, 0, 0, loc)
}

// D19: ODP eligible 4, online 1, offline 3 = 75%. Kandidat kuning_tua, sesudah
// hold 20 detik merah. Pulih sebelum hold membatalkan kandidat.
func TestHitungStatusD19(t *testing.T) {
        cfg := statusCfg()
        kandidat := at("2026-12-24 08:00:00")
        in := NodeInput{Eligible: 4, Online: 1, Offline: 3, KandidatSejak: &kandidat, Sekarang: kandidat.Add(5 * time.Second)}
        st := HitungStatus(in, cfg)
        if st.Status != "kuning_tua" || !st.Kandidat || st.PersenOffline != 75 {
                t.Fatalf("kandidat salah: %+v", st)
        }
        in.Sekarang = kandidat.Add(25 * time.Second)
        st = HitungStatus(in, cfg)
        if st.Status != "merah" {
                t.Fatalf("sesudah hold harus merah: %+v", st)
        }
        // Pulih sebelum hold selesai: bukan episode merah.
        in2 := NodeInput{Eligible: 4, Online: 2, Offline: 2, KandidatSejak: nil, Sekarang: kandidat.Add(5 * time.Second)}
        st2 := HitungStatus(in2, cfg)
        if st2.Status == "merah" || st2.Kandidat {
                t.Fatalf("pulih sebelum hold tidak boleh kandidat: %+v", st2)
        }
}

// D20: eligible 2, offline 2 = 100% tapi di bawah minimum → kuning_tua bukan merah.
func TestHitungStatusD20(t *testing.T) {
        st := HitungStatus(NodeInput{Eligible: 2, Online: 0, Offline: 2}, statusCfg())
        if st.Status != "kuning_tua" || st.Status == "merah" {
                t.Fatalf("eligible di bawah minimum: %+v", st)
        }
}

// D21: 5 pelanggan, 2 isolir, 3 eligible online → hijau; isolir bukan denominator.
func TestHitungStatusD21(t *testing.T) {
        st := HitungStatus(NodeInput{Eligible: 3, Online: 3, Offline: 0}, statusCfg())
        if st.Status != "hijau" {
                t.Fatalf("hijau: %+v", st)
        }
}

// kuning: offline >= 1 tetapi persen di bawah warn 50 (kontrak §12.11).
func TestHitungStatusKuning(t *testing.T) {
        st := HitungStatus(NodeInput{Eligible: 4, Online: 3, Offline: 1}, statusCfg())
        if st.Status != "kuning" || st.PersenOffline != 25 {
                t.Fatalf("kuning 25%%: %+v", st)
        }
        // eligible 1 offline 1 = 100% -> kuning_tua (di bawah minimum merah).
        st2 := HitungStatus(NodeInput{Eligible: 1, Online: 0, Offline: 1}, statusCfg())
        if st2.Status != "kuning_tua" {
                t.Fatalf("kuning_tua 100%% eligible kecil: %+v", st2)
        }
        // data basi -> abu.
        st3 := HitungStatus(NodeInput{Eligible: 4, Online: 1, Offline: 3, DataBasi: true}, statusCfg())
        if st3.Status != "abu" {
                t.Fatalf("data basi abu: %+v", st3)
        }
}

// D31: kepastian ONU tidak mengubah warna.
func TestCertaintyONU(t *testing.T) {
        if got := CertaintyONU(3, 3, 0); got != "terkonfirmasi_onu" {
                t.Fatalf("terkonfirmasi_onu: %s", got)
        }
        if got := CertaintyONU(3, 0, 3); got != "bertentangan" {
                t.Fatalf("bertentangan: %s", got)
        }
        if got := CertaintyONU(3, 0, 0); got != "dugaan" {
                t.Fatalf("dugaan: %s", got)
        }
}

// D32: ambang Rx lemah -25, LOS -27 (x10 internal).
func TestRxStateFromDBM(t *testing.T) {
        cases := map[int]string{-240: "normal", -250: "weak", -265: "weak", -270: "los", -275: "los"}
        for in, want := range cases {
                if got := RxStateFromDBM(in, -25, -27); got != want {
                        t.Errorf("rx %d: got %s want %s", in, got, want)
                }
        }
}

// Sebab offline fungsi murni (§12.11).
func TestSebabOffline(t *testing.T) {
        if got := SebabOffline("online", "los", true); got != "diduga fiber atau daya optik" {
                t.Errorf("los: %s", got)
        }
        if got := SebabOffline("online", "weak", true); got != "peringatan daya optik" {
                t.Errorf("weak: %s", got)
        }
        if got := SebabOffline("online", "normal", true); got != "diduga modem, PPPoE, atau akun" {
                t.Errorf("onu online pppoe offline: %s", got)
        }
        if got := SebabOffline("offline", "", true); got != "ONU offline, sebab belum diketahui" {
                t.Errorf("onu offline: %s", got)
        }
        if got := SebabOffline("", "", false); got != "belum diketahui" {
                t.Errorf("tanpa onu: %s", got)
        }
}

// D26: suffix dan kode tampil.
func TestKodeTampilSuffix(t *testing.T) {
        if got := KodeTampilODP("Hujung Barat", 3, ""); got != "ODP-HUJUNG-BARAT-03" {
                t.Fatalf("kode tampil: %s", got)
        }
        if got := KodeTampilODP("Hujung Barat", 4, SuffixFor(1)); got != "ODP-HUJUNG-BARAT-04A" {
                t.Fatalf("suffix A: %s", got)
        }
        if got := SlugWilayah("Hujung  Barat!"); got != "HUJUNG-BARAT" {
                t.Fatalf("slug: %s", got)
        }
        if SuffixFor(0) != "" || SuffixFor(26) != "Z" || SuffixFor(27) != "AA" {
                t.Fatalf("urutan suffix salah: %q %q %q", SuffixFor(0), SuffixFor(26), SuffixFor(27))
        }
}

// D27: waris wilayah 300 meter — haversine.
func TestHaversine(t *testing.T) {
        d := HaversineMeters(-5.45, 105.26, -5.45, 105.26)
        if d != 0 {
                t.Fatalf("jarak titik sama: %f", d)
        }
        // ~0.0027 derajat lng di khatulistiwa ≈ 300 m.
        d2 := HaversineMeters(-5.45, 105.26, -5.45, 105.2627)
        if d2 < 200 || d2 > 400 {
                t.Fatalf("jarak 300m: %f", d2)
        }
}

// Koordinat paste URL peta.
func TestParseKoordinat(t *testing.T) {
        lat, lng, err := ParseKoordinat("-5.45, 105.26")
        if err != nil || lat != -5.45 || lng != 105.26 {
                t.Fatalf("lat,lng: %v %v %v", lat, lng, err)
        }
        if _, _, err := ParseKoordinat("https://maps.example/?q=-5.45,105.26"); err != nil {
                t.Fatalf("url peta harus terbaca: %v", err)
        }
        if _, _, err := ParseKoordinat("bukan koordinat"); err == nil {
                t.Fatal("input asing harus error")
        }
}

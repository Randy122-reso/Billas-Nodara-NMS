package support

import (
	"strings"
	"testing"
	"time"
)

func TestRupiah(t *testing.T) {
	cases := map[int64]string{
		150015:  "Rp150.015",
		0:       "Rp0",
		15000:   "Rp15.000",
		1000000: "Rp1.000.000",
		999:     "Rp999",
	}
	for in, want := range cases {
		if got := Rupiah(in); got != want {
			t.Errorf("Rupiah(%d) = %q, harapkan %q", in, got, want)
		}
	}
}

func TestTanggalIndonesia(t *testing.T) {
	tm := time.Date(2026, 12, 22, 15, 4, 0, 0, Jakarta)
	if got := Tanggal(tm); got != "22 Desember 2026" {
		t.Errorf("Tanggal = %q", got)
	}
	if got := TanggalWaktu(tm); got != "22 Desember 2026 15.04" {
		t.Errorf("TanggalWaktu = %q", got)
	}
}

func TestAddPeriodInclusive(t *testing.T) {
	cases := []struct {
		start  string
		months int
		want   string
	}{
		{"2027-01-31", 1, "2027-02-27"}, // clamp akhir bulan, minus 1 hari
		{"2027-02-28", 1, "2027-03-30"}, // akhir bulan (kontrak 12.3)
		{"2027-01-22", 1, "2027-02-21"},
		{"2027-01-22", 12, "2028-01-21"},
	}
	for _, c := range cases {
		st, _ := ParseTanggal(c.start)
		end := AddPeriodInclusive(st, c.months)
		if got := end.Format(LayoutTanggal); got != c.want {
			t.Errorf("AddPeriodInclusive(%s,%d) = %s, harapkan %s", c.start, c.months, got, c.want)
		}
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	sealed, err := Encrypt(key, "rahasia-voucher")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(sealed, "v1:") {
		t.Fatalf("format harus v1:")
	}
	open, err := Decrypt(key, sealed)
	if err != nil || open != "rahasia-voucher" {
		t.Fatalf("Decrypt = %q err=%v", open, err)
	}
	// Format lain ditolak.
	if _, err := Decrypt(key, "v2:abc"); err == nil {
		t.Errorf("format lain harus ditolak")
	}
	// Kunci salah ditolak.
	key2 := []byte(strings.Repeat("x", 32))
	if _, err := Decrypt(key2, sealed); err == nil {
		t.Errorf("kunci salah harus ditolak")
	}
}

func TestRandomToken(t *testing.T) {
	tok, err := RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 43 { // base64url 32 byte tanpa padding
		t.Errorf("panjang token = %d", len(tok))
	}
	if tok == MustToken(32) {
		t.Errorf("dua token sama")
	}
}

func MustToken(n int) string {
	tk, _ := RandomToken(n)
	return tk
}

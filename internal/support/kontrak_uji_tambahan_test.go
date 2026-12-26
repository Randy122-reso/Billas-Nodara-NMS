package support

import (
	"strings"
	"testing"
	"time"
)

// TestAddPeriodInclusiveFebruariKabisat melengkapi tabel normatif 12.3:
// Februari (28 dan 29 hari kabisat) dan anchor hari terakhir bulan.
func TestAddPeriodInclusiveFebruariKabisat(t *testing.T) {
	cases := []struct {
		start  string
		months int
		want   string
		alasan string
	}{
		{"2027-01-30", 1, "2027-02-27", "30 Jan + 1 bulan: clamp 28 Feb minus 1 hari"},
		{"2028-02-29", 1, "2028-03-30", "kabisat 29 Feb dianggap hari terakhir -> 31 Mar minus 1"},
		{"2028-02-29", 12, "2029-02-27", "kabisat + 12 bulan clamp 28 Feb 2029 minus 1"},
		{"2028-03-31", 1, "2028-04-29", "31 Mar (hari terakhir) + 1 bulan: clamp 30 Apr minus 1"},
		{"2027-02-28", 1, "2027-03-30", "28 Feb bukan kabisat dianggap hari terakhir"},
		{"2028-01-31", 3, "2028-04-29", "31 Jan (hari terakhir) + 3 bulan"},
	}
	for _, c := range cases {
		st, err := ParseTanggal(c.start)
		if err != nil {
			t.Fatalf("parse %s: %v", c.start, err)
		}
		end := AddPeriodInclusive(st, c.months)
		if got := end.Format(LayoutTanggal); got != c.want {
			t.Errorf("AddPeriodInclusive(%s,%d) = %s, harapkan %s (%s)", c.start, c.months, got, c.want, c.alasan)
		}
	}
}

// Catatan: 30 Jan + 1 bulan juga menghasilkan 27 Februari (clamp 28 Feb minus
// 1 hari); dipisah agar pesan gagal jelas.
func TestAddPeriodInclusive30Januari(t *testing.T) {
	st, _ := ParseTanggal("2027-01-30")
	if got := AddPeriodInclusive(st, 1).Format(LayoutTanggal); got != "2027-02-27" {
		t.Errorf("30 Jan + 1 bulan = %s, harapkan 2027-02-27", got)
	}
}

// TestEncryptNonceBeda: AES-256-GCM nonce acak — dua Encrypt untuk plaintext
// sama menghasilkan ciphertext berbeda (kontrak 16.4 / item checklist AES).
func TestEncryptNonceBeda(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	a, err := Encrypt(key, "teks-rahasia-sama")
	if err != nil {
		t.Fatalf("Encrypt 1: %v", err)
	}
	b, err := Encrypt(key, "teks-rahasia-sama")
	if err != nil {
		t.Fatalf("Encrypt 2: %v", err)
	}
	if a == b {
		t.Errorf("dua ciphertext harus berbeda karena nonce acak")
	}
	// Keduanya tetap bisa dibuka kembali.
	if p, err := Decrypt(key, b); err != nil || p != "teks-rahasia-sama" {
		t.Fatalf("Decrypt ciphertext kedua: %q %v", p, err)
	}
	// Format rusak: prefix benar tapi body bukan base64 valid.
	if _, err := Decrypt(key, "v1:!!bukan-base64!!"); err == nil {
		t.Errorf("format rusak harus ditolak")
	}
	// Panjang ciphertext pendek (tanpa nonce) ditolak.
	if _, err := Decrypt(key, "v1:QUJD"); err == nil {
		t.Errorf("ciphertext pendek harus ditolak")
	}
}

// TestRandomHex: sumber acak kriptografis untuk nonce captive.
func TestRandomHex(t *testing.T) {
	h1, err := RandomHex(8)
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := RandomHex(8)
	if len(h1) != 16 {
		t.Errorf("panjang hex 8 byte = %d", len(h1))
	}
	if h1 == h2 {
		t.Errorf("dua hex acak sama")
	}
}

// Jaga: waktu Jakarta selalu dipakai untuk tanggal bisnis.
func TestJakartaLocation(t *testing.T) {
	if Jakarta.String() != "Asia/Jakarta" {
		t.Errorf("lokasi = %s", Jakarta.String())
	}
	// ParseTanggal menghasilkan tanggal di lokasi Jakarta.
	d, _ := ParseTanggal("2026-12-26")
	if d.Location().String() != "Asia/Jakarta" {
		t.Errorf("lokasi hasil parse = %s", d.Location().String())
	}
	if _, err := ParseTanggal("26-12-2026"); err == nil {
		t.Errorf("format asing harus ditolak")
	}
	var _ time.Time = d
}

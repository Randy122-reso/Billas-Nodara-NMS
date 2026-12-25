package qris

import (
        "fmt"
        "strings"
        "testing"
)

// Payload uji dibuat di test dari potongan Lampiran B, bukan payload merchant asli.
// Tag 51 berisi sub 00 (merchant PAN uji) dan sub 02 (NMID uji 15 digit).
var (
        sub51Uji   = "0007" + "3601234" + "02" + "15" + "ID1020304050601"
        tag51Uji   = "51" + fmt.Sprintf("%02d", len(sub51Uji)) + sub51Uji
        merchant59 = "WARUNG UJI CITA"
        nmidUji    = "ID1020304050601"
)

// buildPayloadUji menyusun payload statis uji yang CRC-nya valid.
// withTip menambah tag 55, 56, 57; amount mengisi Tag 54 (kosong = tanpa Tag 54).
func buildPayloadUji(withTip bool, amount string) string {
        var b strings.Builder
        add := func(tag, val string) {
                b.WriteString(tag)
                b.WriteString(fmt.Sprintf("%02d", len(val)))
                b.WriteString(val)
        }
        add("00", "01")
        add("01", "11")
        add("26", "0014ID.CO.QRIS.WWW01181234567890123456") // template acquirer
        b.WriteString(tag51Uji)
        add("52", "5311")
        add("53", "360")
        if amount != "" {
                add("54", amount)
        }
        if withTip {
                add("55", "01")
                add("56", "02")
                add("57", "03")
        }
        add("58", "ID")
        add("59", merchant59)
        add("60", "JAKARTA PUSAT")
        add("61", "10110")
        add("62", "0503Uji123")
        body := b.String()
        return body + "6304" + CRC16(body+"6304")
}

// payloadStatisUji adalah payload statis tanpa Tag 54, tanpa tip.
func payloadStatisUji() string { return buildPayloadUji(false, "") }

// TestWithAmount150015 adalah test wajib §12.6: amount 150015 menghasilkan
// Tag 01 "12", Tag 54 "5406150015", Tag 54 di antara 53 dan 58, CRC valid.
func TestWithAmount150015(t *testing.T) {
        out, err := WithAmount(payloadStatisUji(), 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        list, err := ParseTLV(out)
        if err != nil {
                t.Fatalf("hasil tidak bisa diparse: %v", err)
        }
        if got := DecodeTag(list, "01"); got != "12" {
                t.Errorf("Tag 01 = %q, harapkan 12", got)
        }
        if got := DecodeTag(list, "54"); got != "150015" {
                t.Errorf("Tag 54 = %q, harapkan 150015 (contoh normatif Budi)", got)
        }
        if err := VerifyCRC(out); err != nil {
                t.Errorf("CRC hasil invalid: %v", err)
        }
        pos53, pos54, pos58, pos62 := -1, -1, -1, -1
        for i, tl := range list {
                switch tl.Tag {
                case "53":
                        pos53 = i
                case "54":
                        pos54 = i
                case "58":
                        pos58 = i
                case "62":
                        pos62 = i
                }
        }
        if !(0 <= pos53 && pos53 < pos54 && pos54 < pos58) {
                t.Errorf("posisi tag 53=%d 54=%d 58=%d, harapkan 53 < 54 < 58", pos53, pos54, pos58)
        }
        if !(pos54 < pos62) {
                t.Errorf("Tag 54 (%d) wajib sebelum Tag 62 (%d)", pos54, pos62)
        }
        if got := DecodeNMID(list); got != nmidUji {
                t.Errorf("NMID = %q, harapkan %s", got, nmidUji)
        }
        if got := DecodeMerchant(list); got != merchant59 {
                t.Errorf("merchant = %q", got)
        }
}

// Regresi wajib (4.8): CRC yang dihitung tanpa "6304" wajib invalid.
func TestRegresiCRCTanpa6304(t *testing.T) {
        body := payloadStatisUji()[:len(payloadStatisUji())-8]
        salah := body + "6304" + CRC16(body) // CRC dari body saja, tanpa "6304"
        if err := VerifyCRC(salah); err == nil {
                t.Fatalf("CRC tanpa 6304 ternyata valid, regresi gagal")
        }
        if _, err := WithAmount(salah, 150015); err == nil {
                t.Fatalf("WithAmount dengan CRC salah harus error")
        }
}

// Regresi wajib (4.8, Lampiran B): tag tip 55, 56, 57 dihapus dari hasil.
func TestTipTagsDihapus(t *testing.T) {
        out, err := WithAmount(buildPayloadUji(true, ""), 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        list, _ := ParseTLV(out)
        for _, tl := range list {
                if tl.Tag == "55" || tl.Tag == "56" || tl.Tag == "57" {
                        t.Errorf("tag tip %s masih ada di hasil", tl.Tag)
                }
        }
}

// Kasus error wajib Lampiran B: amount 0, negatif, CRC asal rusak,
// Tag 53 bukan 360, NMID kosong, TLV terpotong, panjang tidak numerik.
func TestWithAmountError(t *testing.T) {
        payload := payloadStatisUji()
        cases := []struct {
                nama    string
                payload string
                amount  int64
        }{
                {"amount 0", payload, 0},
                {"amount negatif", payload, -1},
                {"CRC rusak", payload[:len(payload)-1] + "0", 150015},
                {"TLV terpotong", payload[:len(payload)-20], 150015},
                {"panjang tidak numerik", "0002XX" + payload, 150015},
        }
        for _, c := range cases {
                if _, err := WithAmount(c.payload, c.amount); err == nil {
                        t.Errorf("kasus %q harus error", c.nama)
                }
        }

        // Tag 53 = 840 (bukan 360) wajib error. Tag 53 dalam payload: "53"+"03"+"360".
        alt := strings.Replace(payload, "5303360", "5303840", 1)
        if alt == payload {
                t.Fatalf("payload uji tidak memuat pola Tag 53 yang diharapkan")
        }
        if _, err := WithAmount(alt, 150015); err == nil {
                t.Errorf("Tag 53 bukan 360 harus error")
        }

        // NMID kosong: Tag 51 tanpa sub 02.
        tanpaNMID := strings.Replace(payload, tag51Uji, "510700073601234", 1)
        if _, err := WithAmount(tanpaNMID, 150015); err == nil {
                t.Errorf("NMID kosong harus error")
        }
}

func TestTagUrutanNumerik(t *testing.T) {
        out, err := WithAmount(payloadStatisUji(), 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        list, _ := ParseTLV(out)
        prev := -1
        for _, tl := range list {
                n := tagNum(tl.Tag)
                if n < prev {
                        t.Errorf("tag tidak terurut: %s setelah %d", tl.Tag, prev)
                }
                prev = n
        }
}

func TestMaskNMID(t *testing.T) {
        if got := MaskNMID(nmidUji); got != "ID1020****0601" {
                t.Errorf("MaskNMID = %q, harapkan ID1020****0601 (pola /ready)", got)
        }
        if got := MaskNMID(""); got != "(kosong)" {
                t.Errorf("MaskNMID kosong = %q", got)
        }
}

func TestPosterData(t *testing.T) {
        payload := payloadStatisUji()
        p, err := NewPosterData(payload, "R.NET WIFI", "/assets/rnet.svg", true, true, true, true, 150000, 15, 150015)
        if err != nil {
                t.Fatalf("NewPosterData error: %v", err)
        }
        if p.Merchant != merchant59 || p.NMIDMasked != "ID1020****0601" {
                t.Errorf("merchant=%q nmid=%q", p.Merchant, p.NMIDMasked)
        }
        if p.Payable != 150015 || p.Base != 150000 || p.UniqueCode != 15 {
                t.Errorf("base=%d kode=%d payable=%d", p.Base, p.UniqueCode, p.Payable)
        }
        if len(p.QRDataURI) < 100 || !strings.HasPrefix(p.QRDataURI, "data:image/png;base64,") {
                t.Errorf("QRDataURI tidak valid")
        }
        if _, err := NewPosterData(payload, "", "", false, false, false, false, 150000, 15, 150015); err != ErrPosterDisabled {
                t.Errorf("poster OFF harus ErrPosterDisabled, dapat %v", err)
        }
}

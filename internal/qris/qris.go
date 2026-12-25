// Package qris mengimplementasikan Modul 8: payload QRIS statis nominal
// terkunci (Bab 4.8, §12.6, Lampiran B). Semua aturan di sini normatif.
package qris

import (
        "fmt"
        "strconv"
        "strings"
)

// TLV adalah satu pasangan tag-value payload EMVCo QRIS.
type TLV struct {
        Tag    string
        Value  string
        Sub    []TLV // untuk tag dengan struktur ber-sub (misal Tag 51)
        HasSub bool
}

// ErrInvalid menandai payload QRIS tidak valid (CRC rusak, TLV terpotong, dll).
type ErrInvalid struct{ Alasan string }

func (e *ErrInvalid) Error() string { return "payload QRIS invalid: " + e.Alasan }

// CRC16 menghitung CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF).
// QRIS memakai varian ini: CRC dihitung dari body + "6304" (kontrak 4.8).
func CRC16(data string) string {
        crc := uint16(0xFFFF)
        for _, b := range []byte(data) {
                crc ^= uint16(b) << 8
                for i := 0; i < 8; i++ {
                        if crc&0x8000 != 0 {
                                crc = (crc << 1) ^ 0x1021
                        } else {
                                crc = crc << 1
                        }
                }
        }
        return fmt.Sprintf("%04X", crc)
}

// ParseTLV membaca payload menjadi daftar TLV dengan parser ketat:
// TLV terpotong dan panjang tidak numerik adalah error (Lampiran B).
func ParseTLV(payload string) ([]TLV, error) {
        var out []TLV
        s := payload
        for len(s) > 0 {
                if len(s) < 4 {
                        return nil, &ErrInvalid{Alasan: "TLV terpotong"}
                }
                tag := s[:2]
                lenStr := s[2:4]
                l, err := strconv.Atoi(lenStr)
                if err != nil {
                        return nil, &ErrInvalid{Alasan: "panjang tag tidak numerik: " + lenStr}
                }
                if 4+l > len(s) {
                        return nil, &ErrInvalid{Alasan: "TLV terpotong pada tag " + tag}
                }
                value := s[4 : 4+l]
                t := TLV{Tag: tag, Value: value}
                // Tag 26-51 dan 62 bisa ber-sub-TLV; Tag 51 berisi NMID sub 02.
                if tag >= "26" && tag <= "51" && len(value) > 4 && looksNested(value) {
                        if subs, err := ParseTLV(value); err == nil {
                                t.Sub = subs
                                t.HasSub = true
                        }
                } else if tag == "62" && len(value) > 4 && looksNested(value) {
                        if subs, err := ParseTLV(value); err == nil {
                                t.Sub = subs
                                t.HasSub = true
                        }
                }
                out = append(out, t)
                s = s[4+l:]
        }
        return out, nil
}

// looksNested menebak apakah value berupa deret sub-TLV valid.
func looksNested(v string) bool {
        _, err := ParseTLV(v)
        return err == nil
}

// Build menyusun TLV menjadi payload tanpa CRC: tag + panjang 2 digit + value,
// diurutkan numerik (kontrak 4.8: "urutkan tag numerik").
func Build(list []TLV) string {
        sorted := make([]TLV, len(list))
        copy(sorted, list)
        // Insertion sort per tag numerik; tag QRIS selalu 2 digit numerik.
        for i := 1; i < len(sorted); i++ {
                for j := i; j > 0 && tagNum(sorted[j].Tag) < tagNum(sorted[j-1].Tag); j-- {
                        sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
                }
        }
        var b strings.Builder
        for _, t := range sorted {
                b.WriteString(t.Tag)
                b.WriteString(fmt.Sprintf("%02d", len(t.Value)))
                b.WriteString(t.Value)
        }
        return b.String()
}

func tagNum(tag string) int {
        n, _ := strconv.Atoi(tag)
        return n
}

// DecodeNMID membaca NMID dari Tag 51 sub 02 (kontrak 4.8).
func DecodeNMID(list []TLV) string {
        for _, t := range list {
                if t.Tag == "51" {
                        for _, sub := range t.Sub {
                                if sub.Tag == "02" {
                                        return sub.Value
                                }
                        }
                }
        }
        return ""
}

// DecodeMerchant membaca nama merchant dari Tag 59.
func DecodeMerchant(list []TLV) string {
        for _, t := range list {
                if t.Tag == "59" {
                        return t.Value
                }
        }
        return ""
}

// DecodeTag membaca value tag level atas pertama yang cocok.
func DecodeTag(list []TLV, tag string) string {
        for _, t := range list {
                if t.Tag == tag {
                        return t.Value
                }
        }
        return ""
}

// VerifyCRC memeriksa CRC Tag 63 terhadap body + "6304".
func VerifyCRC(payload string) error {
        if len(payload) < 8 {
                return &ErrInvalid{Alasan: "payload terlalu pendek"}
        }
        tail := payload[len(payload)-8:]
        if tail[:4] != "6304" {
                return &ErrInvalid{Alasan: "Tag 63 CRC tidak ditemukan di akhir payload"}
        }
        body := payload[:len(payload)-8]
        if tail[4:] != CRC16(body+"6304") {
                return &ErrInvalid{Alasan: "CRC tidak cocok"}
        }
        return nil
}

// WithAmount mengembalikan payload QRIS nominal terkunci (kontrak §12.6):
// parse TLV, hapus tag 63, 55, 56, 57, set 01="12", set 54=amount,
// urut tag numerik, build, tambah "6304"+CRC16(body+"6304").
// Error jika amount <= 0, CRC payload asal rusak, tag 53 bukan "360",
// atau NMID tag 51 sub 02 kosong.
func WithAmount(payload string, amount int64) (string, error) {
        if amount <= 0 {
                return "", &ErrInvalid{Alasan: "amount harus > 0"}
        }
        list, err := ParseTLV(payload)
        if err != nil {
                return "", err
        }
        if err := VerifyCRC(payload); err != nil {
                return "", err
        }
        if DecodeTag(list, "53") != "360" {
                return "", &ErrInvalid{Alasan: `Tag 53 (mata uang) wajib "360"`}
        }
        if DecodeNMID(list) == "" {
                return "", &ErrInvalid{Alasan: "NMID (Tag 51 sub 02) kosong"}
        }

        amountStr := strconv.FormatInt(amount, 10)

        // Hapus tag 63 (CRC lama), 55, 56, 57 (tip).
        var kept []TLV
        for _, t := range list {
                switch t.Tag {
                case "63", "55", "56", "57":
                        continue
                }
                kept = append(kept, t)
        }

        // Set Tag 01 = "12" (dynamic use); Tag 01 wajib ada pada payload QRIS.
        found01, found54 := false, false
        for i := range kept {
                switch kept[i].Tag {
                case "01":
                        kept[i].Value = "12"
                        found01 = true
                case "54":
                        kept[i].Value = amountStr
                        found54 = true
                }
        }
        if !found01 {
                return "", &ErrInvalid{Alasan: "Tag 01 tidak ditemukan"}
        }
        if !found54 {
                kept = append(kept, TLV{Tag: "54", Value: amountStr})
        }

        // Build mengurutkan tag numerik: Tag 54 otomatis berada di antara
        // Tag 53 dan Tag 58, dan sebelum Tag 62 (regresi wajib Lampiran B).
        body := Build(kept)
        return body + "6304" + CRC16(body+"6304"), nil
}

// Inspect menghasilkan ringkasan aman untuk CLI `billas qris-inspect`:
// payload penuh tidak pernah dicetak (kontrak 14.9).
func Inspect(payload string) (string, error) {
        list, err := ParseTLV(payload)
        if err != nil {
                return "", err
        }
        crcStatus := "valid"
        if err := VerifyCRC(payload); err != nil {
                crcStatus = "INVALID (" + err.Error() + ")"
        }
        nmid := MaskNMID(DecodeNMID(list))
        var b strings.Builder
        b.WriteString("tag 01 (point of method) : " + DecodeTag(list, "01") + "\n")
        b.WriteString("tag 53 (currency)        : " + DecodeTag(list, "53") + "\n")
        b.WriteString("tag 59 (merchant)        : " + DecodeMerchant(list) + "\n")
        b.WriteString("NMID (tag 51 sub 02)     : " + nmid + "\n")
        b.WriteString("CRC                      : " + crcStatus + "\n")
        return b.String(), nil
}

// MaskNMID menyamarkan NMID untuk tampilan: ID1020****1234.
// Awalan 6 karakter dan akhiran 4 karakter, tengah diganti **** tetap.
func MaskNMID(nmid string) string {
        if nmid == "" {
                return "(kosong)"
        }
        if len(nmid) <= 10 {
                // Terlalu pendek untuk pola penuh: tampilkan 2 awalan saja.
                if len(nmid) <= 2 {
                        return strings.Repeat("*", len(nmid))
                }
                return nmid[:2] + strings.Repeat("*", len(nmid)-2)
        }
        return nmid[:6] + "****" + nmid[len(nmid)-4:]
}

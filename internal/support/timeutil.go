// Package support menyediakan utilitas lintas lapisan: waktu Asia/Jakarta,
// format Rupiah dan tanggal Indonesia, enkripsi AES-256-GCM, dan helper bcrypt.
package support

import (
        "fmt"
        "strings"
        "time"
)

// Location Asia/Jakarta adalah zona waktu bisnis Billas v1.0 (kontrak Bab 0).
var Jakarta = func() *time.Location {
        loc, err := time.LoadLocation("Asia/Jakarta")
        if err != nil {
                // Fallback tetap Asia/Jakarta dengan offset +07:00 agar binary
                // tetap benar walau tzdata sistem tidak ada (container scratch).
                return time.FixedZone("WIB", 7*3600)
        }
        return loc
}()

const (
        // LayoutWaktu format timestamp database: "2006-01-02 15:04:05" (Lampiran A).
        LayoutWaktu = "2006-01-02 15:04:05"
        // LayoutTanggal format tanggal bisnis: "2006-01-02".
        LayoutTanggal = "2006-01-02"
)

// Now mengembalikan waktu sekarang di Asia/Jakarta.
func Now() time.Time { return time.Now().In(Jakarta) }

// NowStr timestamp sekarang dalam format database.
func NowStr() string { return Now().Format(LayoutWaktu) }

// FormatWaktu memformat waktu ke format database.
func FormatWaktu(t time.Time) string { return t.In(Jakarta).Format(LayoutWaktu) }

// ParseWaktu membaca timestamp database.
func ParseWaktu(s string) (time.Time, error) {
        return time.ParseInLocation(LayoutWaktu, s, Jakarta)
}

// ParseTanggal membaca tanggal bisnis "2006-01-02".
func ParseTanggal(s string) (time.Time, error) {
        return time.ParseInLocation(LayoutTanggal, s, Jakarta)
}

// HariIni tanggal bisnis hari ini.
func HariIni() time.Time {
        n := Now()
        return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, Jakarta)
}

// HariIniStr tanggal bisnis hari ini "2006-01-02".
func HariIniStr() string { return HariIni().Format(LayoutTanggal) }

// Rupiah memformat integer rupiah gaya Indonesia: 150015 -> "Rp150.015".
// Negatif tidak pernah terjadi untuk nominal uang (CHECK database), tetapi
// fungsi tetap benar untuk nilai 0 dan pembantu test.
func Rupiah(n int64) string {
        s := strconvFormatInt(abs64(n))
        if n < 0 {
                return "-Rp" + s
        }
        return "Rp" + s
}

func abs64(n int64) int64 {
        if n < 0 {
                return -n
        }
        return n
}

// strconvFormatInt menyisipkan titik tiap 3 digit tanpa dependensi locale.
func strconvFormatInt(n int64) string {
        digits := fmt.Sprintf("%d", n)
        var b strings.Builder
        pre := len(digits) % 3
        if pre > 0 {
                b.WriteString(digits[:pre])
                if len(digits) > pre {
                        b.WriteString(".")
                }
        }
        for i := pre; i < len(digits); i += 3 {
                b.WriteString(digits[i : i+3])
                if i+3 < len(digits) {
                        b.WriteString(".")
                }
        }
        return b.String()
}

var bulanIndo = [12]string{
        "Januari", "Februari", "Maret", "April", "Mei", "Juni",
        "Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// Tanggal memformat tanggal bisnis Indonesia: "22 Desember 2026" (kontrak 15.1).
func Tanggal(t time.Time) string {
        t = t.In(Jakarta)
        return fmt.Sprintf("%d %s %d", t.Day(), bulanIndo[int(t.Month())-1], t.Year())
}

// TanggalWaktu memformat "22 Desember 2026 15.04" (kontrak 15.1).
func TanggalWaktu(t time.Time) string {
        t = t.In(Jakarta)
        return fmt.Sprintf("%d %s %d %02d.%02d", t.Day(), bulanIndo[int(t.Month())-1], t.Year(), t.Hour(), t.Minute())
}

// TanggalIndoStr menerima tanggal/timestamp database dan memformat Indonesia.
// Nilai kosong mengembalikan "-".
func TanggalIndoStr(s string) string {
        if s == "" {
                return "-"
        }
        if t, err := ParseTanggal(s); err == nil {
                return Tanggal(t)
        }
        if t, err := ParseWaktu(s); err == nil {
                return Tanggal(t)
        }
        return s
}

// TanggalWaktuIndoStr sama, format tanggal + jam.
func TanggalWaktuIndoStr(s string) string {
        if s == "" {
                return "-"
        }
        if t, err := ParseWaktu(s); err == nil {
                return TanggalWaktu(t)
        }
        if t, err := ParseTanggal(s); err == nil {
                return Tanggal(t)
        }
        return s
}

// AddPeriodInclusive (§12.3, normatif): tambah bulan dengan clamp tanggal ke
// akhir bulan tujuan, lalu kurangi 1 hari. period_end inklusif.
// Contoh normatif 1: mulai 31 Januari 2027 + 1 bulan -> period_end 27 Februari 2027.
// Contoh normatif 2 (baris "Akhir bulan" tabel §12.3): start 28 Februari 2027
// adalah hari terakhir bulan itu, jadi periode berakhir 30 Maret 2027
// (hari terakhir periode diperlakukan seperti hari 31: 31 Maret dikurangi 1).
func AddPeriodInclusive(start time.Time, months int) time.Time {
        lastStartDay := time.Date(start.Year(), start.Month()+1, 0, 0, 0, 0, 0, start.Location()).Day()
        day := start.Day()
        if day == lastStartDay {
                day = 31 // hari terakhir bulan diperlakukan seperti hari 31
        }
        targetYear := start.Year() + (int(start.Month())-1+months)/12
        targetMonth := time.Month((int(start.Month())-1+months)%12 + 1)
        lastTargetDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, start.Location()).Day()
        if day > lastTargetDay {
                day = lastTargetDay
        }
        clamped := time.Date(targetYear, targetMonth, day, 0, 0, 0, 0, start.Location())
        return clamped.AddDate(0, 0, -1)
}

// AddDays menambah n hari kalender pada tanggal bisnis.
func AddDays(t time.Time, n int) time.Time {
        return t.AddDate(0, 0, n)
}

// TimeDay adalah tanggal bisnis tanpa komponen jam.
type TimeDay time.Time

// Time mengembalikan time.Time asli.
func (d TimeDay) Time() time.Time { return time.Time(d) }

// Format tanggal bisnis "2006-01-02".
func (d TimeDay) Format() string { return time.Time(d).Format(LayoutTanggal) }

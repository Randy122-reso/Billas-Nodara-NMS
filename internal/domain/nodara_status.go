package domain

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Mesin status Modul 11 — fungsi murni yang ditest tabel kasus (§12.11).
// Ambang dari env (keputusan tertutup #21): merah 75%, kuning tua 50%,
// minimal 3 eligible, hold 20 detik, burst window 120 detik.

// StatusConfig ambang yang boleh diubah lewat env/settings.
type StatusConfig struct {
	DownPercent      int
	WarnPercent      int
	DownMinCustomers int
	HoldSec          int
	BurstWindowSec   int
}

// NodeInput input fungsi status.
type NodeInput struct {
	Eligible, Online, Offline int
	OfflineDalamBurst         int // berubah offline dalam jendela burst
	DataBasi                  bool
	KandidatSejak             *time.Time
	Sekarang                  time.Time
}

// NodeStatus hasil fungsi status.
type NodeStatus struct {
	Status        string // hijau, kuning, kuning_tua, merah, abu
	PersenOffline int
	Burst         bool
	Kandidat      bool // memenuhi merah, menunggu hold
}

// HitungStatus fungsi murni status node (kontrak §12.11).
func HitungStatus(in NodeInput, cfg StatusConfig) NodeStatus {
	if in.DataBasi {
		return NodeStatus{Status: "abu", PersenOffline: persenOffline(in)}
	}
	pct := persenOffline(in)
	burst := false
	if in.Eligible > 0 && in.OfflineDalamBurst*100 >= in.Eligible*50 {
		burst = true
	}
	eligibleMerah := in.Eligible >= cfg.DownMinCustomers
	percentMerah := pct >= cfg.DownPercent
	percentWarn := pct >= cfg.WarnPercent

	if eligibleMerah && percentMerah {
		// Kandidat menunggu hold; sebelum hold selesai kuning_tua + kandidat.
		if in.KandidatSejak != nil && in.Sekarang.Sub(*in.KandidatSejak) >= time.Duration(cfg.HoldSec)*time.Second {
			return NodeStatus{Status: "merah", PersenOffline: pct, Burst: burst, Kandidat: true}
		}
		return NodeStatus{Status: "kuning_tua", PersenOffline: pct, Burst: burst, Kandidat: true}
	}
	if percentWarn {
		return NodeStatus{Status: "kuning_tua", PersenOffline: pct, Burst: burst}
	}
	if in.Offline >= 1 {
		return NodeStatus{Status: "kuning", PersenOffline: pct, Burst: burst}
	}
	if in.Eligible >= 1 {
		return NodeStatus{Status: "hijau", PersenOffline: pct, Burst: burst}
	}
	return NodeStatus{Status: "abu", PersenOffline: pct, Burst: burst}
}

// persenOffline offline*100/eligible integer; eligible 0 berarti 0 (abu).
func persenOffline(in NodeInput) int {
	if in.Eligible <= 0 {
		return 0
	}
	return in.Offline * 100 / in.Eligible
}

// EpisodeKey kunci episode down: node-down:<node>:<unix kandidat>.
func EpisodeKey(nodeID int64, kandidat time.Time) string {
	return fmt.Sprintf("node-down:%d:%d", nodeID, kandidat.Unix())
}

// CertaintyONU label kepastian node dari ONU pelanggan offline eligible
// (kontrak §12.11; D31: kepastian tidak mengubah warna).
func CertaintyONU(offlineEligible int, onuOffline, onuOnline int) string {
	if onuOffline+onuOnline == 0 {
		return "dugaan"
	}
	// Seri berarti dugaan (kontrak §12.11); kepastian tidak mengubah warna.
	if onuOffline > onuOnline {
		return "terkonfirmasi_onu"
	}
	if onuOnline > onuOffline {
		return "bertentangan"
	}
	return "dugaan"
}

// SebabOffline sebab offline pelanggan, fungsi murni dari presence dan ONU.
func SebabOffline(onuStatus, rxState string, punyaONU bool) string {
	if !punyaONU {
		return "belum diketahui"
	}
	switch {
	case rxState == "los" || onuStatus == "los":
		return "diduga fiber atau daya optik"
	case rxState == "weak":
		return "peringatan daya optik"
	case onuStatus == "online":
		return "diduga modem, PPPoE, atau akun"
	case onuStatus == "offline":
		return "ONU offline, sebab belum diketahui"
	}
	return "belum diketahui"
}

// RxStateFromDBM mesin kecil Rx: normal/weak/los (kontrak §12.11, D32).
func RxStateFromDBM(rxDbmX10 int, warnDbm, losDbm int) string {
	if rxDbmX10 <= losDbm*10 {
		return "los"
	}
	if rxDbmX10 <= warnDbm*10 {
		return "weak"
	}
	return "normal"
}

// HaversineMeters jarak meter dua koordinat (waris wilayah & suffix).
func HaversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := rad(lat2 - lat1)
	dLng := rad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

// SlugWilayah slug huruf besar, spasi jadi tanda hubung, selain huruf angka
// tanda hubung dibuang (kontrak kode tampil ODP §12.11).
func SlugWilayah(wilayah string) string {
	var b strings.Builder
	lastDash := false
	for _, c := range strings.ToUpper(wilayah) {
		switch {
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteRune(c)
			lastDash = false
		case c == ' ' || c == '-':
			if !lastDash && b.Len() > 0 {
				b.WriteRune('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// KodeTampilODP ODP-<slug>-<urut 2 digit><suffix> (kontrak §12.11).
func KodeTampilODP(wilayah string, urutWilayah int, suffix string) string {
	return fmt.Sprintf("ODP-%s-%02d%s", SlugWilayah(wilayah), urutWilayah, strings.ToUpper(suffix))
}

// SuffixFor urutan kosong, A..Z, lalu AA (kontrak suffix 30 meter).
func SuffixFor(n int) string {
	if n <= 0 {
		return ""
	}
	out := ""
	for n > 0 {
		n--
		out = string(rune('A'+n%26)) + out
		n /= 26
	}
	return out
}

// ParseKoordinat menerima lat,lng / lat lng / URL peta yang memuat koordinat.
// Koordinat divalidasi latitude -90..90 dan longitude -180..180.
func ParseKoordinat(s string) (float64, float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, 0, fmt.Errorf("koordinat wajib diisi pada field koordinat")
	}
	// 1. Bentuk langsung: "lat,lng" atau "lat lng" (hanya 2 angka).
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	})
	if len(parts) == 2 {
		lat, e1 := parseFloatLocal(strings.TrimSpace(parts[0]))
		lng, e2 := parseFloatLocal(strings.TrimSpace(parts[1]))
		if e1 == nil && e2 == nil {
			return validasiKoordinat(lat, lng)
		}
	}
	// 2. URL peta: cari pasangan angka valid; utamakan penanda @lat,lng,
	// q=lat,lng, query=, ll=, !3d!4d.
	for _, marker := range []string{"@", "q=", "query=", "ll=", "sll=", "destination=", "center="} {
		if idx := strings.Index(raw, marker); idx >= 0 {
			tail := raw[idx+len(marker):]
			if lat, lng, ok := pairDariTeks(tail); ok {
				return validasiKoordinat(lat, lng)
			}
		}
	}
	if idx := strings.Index(raw, "!3d"); idx >= 0 {
		rest := raw[idx+3:]
		if j := strings.Index(rest, "!4d"); j > 0 {
			if lat, e1 := parseFloatLocal(strings.TrimPrefix(strings.Split(rest[:j], "!")[0], "-")); e1 == nil {
				neg := strings.HasPrefix(rest[:j], "-")
				if neg {
					lat = -lat
				}
				tail := rest[j+3:]
				if lng, l2, ok := pairDariTeks(tail + ",x"); ok {
					_ = l2
					return validasiKoordinat(lat, lng)
				}
			}
		}
	}
	// 3. Fallback: dua angka pertama dalam teks (mis. URL dengan parameter).
	var nums []float64
	cur := ""
	flush := func() {
		if cur == "" {
			return
		}
		if v, err := parseFloatLocal(cur); err == nil {
			nums = append(nums, v)
		}
		cur = ""
	}
	for _, c := range raw {
		if (c >= '0' && c <= '9') || c == '-' || c == '.' {
			cur += string(c)
			continue
		}
		flush()
	}
	flush()
	if len(nums) < 2 {
		return 0, 0, fmt.Errorf("koordinat tidak terbaca pada field koordinat")
	}
	return validasiKoordinat(nums[0], nums[1])
}

// pairDariTeks mengambil dua angka pertama dipisah koma/spasi dari teks.
func pairDariTeks(s string) (float64, float64, bool) {
	var nums []float64
	cur := ""
	flush := func() {
		if cur == "" {
			return
		}
		if v, err := parseFloatLocal(cur); err == nil {
			nums = append(nums, v)
		}
		cur = ""
	}
	for _, c := range s {
		if (c >= '0' && c <= '9') || c == '-' || c == '.' {
			cur += string(c)
			continue
		}
		if len(nums) >= 2 {
			break
		}
		if c == ',' || c == ' ' || c == '&' || c == '?' || c == ')' {
			flush()
		} else {
			flush()
		}
	}
	flush()
	if len(nums) >= 2 {
		return nums[0], nums[1], true
	}
	return 0, 0, false
}

func validasiKoordinat(lat, lng float64) (float64, float64, error) {
	if math.IsNaN(lat) || lat < -90 || lat > 90 {
		return 0, 0, fmt.Errorf("latitude harus di antara -90 dan 90")
	}
	if math.IsNaN(lng) || lng < -180 || lng > 180 {
		return 0, 0, fmt.Errorf("longitude harus di antara -180 dan 180")
	}
	return lat, lng, nil
}

func parseFloatLocal(s string) (float64, error) {
	var v float64
	var frac float64
	var div float64 = 1
	neg := false
	dot := false
	for _, c := range s {
		switch {
		case c == '-':
			neg = true
		case c == '.':
			dot = true
		case c >= '0' && c <= '9':
			if dot {
				div /= 10
				frac += float64(c-'0') * div
			} else {
				v = v*10 + float64(c-'0')
			}
		default:
			return 0, fmt.Errorf("angka invalid")
		}
	}
	v += frac
	if neg {
		v = -v
	}
	return v, nil
}

// Sekarang waktu Jakarta untuk episode.
func Sekarang() time.Time { return support.Now() }

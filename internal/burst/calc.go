// Package burst adalah Modul 9 BurstCalc (kontrak §12.9): hitung integer,
// parser kanonik RouterOS, dan renderer snippet. Stdlib saja (keputusan Bab 8).
package burst

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// DirectionInput input per arah (upload / download).
type DirectionInput struct {
	MaxKbps       int `json:"max_kbps"`
	BurstRatioPct int `json:"burst_ratio_pct"`
}

// CalcInput input kalkulator. API hanya menerima integer kbps (Bab 4.9).
type CalcInput struct {
	SnippetName  string         `json:"snippet_name"`
	ServiceType  string         `json:"service_type"` // pppoe, hotspot, queue, any
	Upload       DirectionInput `json:"upload"`
	Download     DirectionInput `json:"download"`
	ThresholdPct int            `json:"threshold_pct"`
	LimitAtPct   int            `json:"limit_at_pct"`
	BurstTimeSec int            `json:"burst_time_sec"`
	Priority     int            `json:"priority"`
	Username     string         `json:"username"`     // opsional, snippet IP statis PPP
	TargetIPv4   string         `json:"target_ipv4"`  // opsional, IP statis dan queue
	QueueTarget  string         `json:"queue_target"` // opsional, IP atau CIDR
	MACAddress   string         `json:"mac_address"`  // opsional, DHCP lease statis
	DHCPServer   string         `json:"dhcp_server"`  // opsional, default all
}

// DirectionResult hasil per arah, integer kbps.
type DirectionResult struct {
	MaxKbps       int `json:"max_kbps"`
	BurstKbps     int `json:"burst_kbps"`
	ThresholdKbps int `json:"threshold_kbps"`
	LimitAtKbps   int `json:"limit_at_kbps"`
}

// SnippetSet 7 jenis snippet normatif §4.9.
type SnippetSet struct {
	RateLimit       string   `json:"rate_limit"`
	PPPProfile      string   `json:"ppp_profile"`
	HotspotProfile  string   `json:"hotspot_profile"`
	SimpleQueue     string   `json:"simple_queue"`
	Radius          string   `json:"radius"`
	PPPStaticIP     string   `json:"ppp_static_ip"`
	DHCPStaticLease string   `json:"dhcp_static_lease"`
	MissingFields   []string `json:"missing_fields"`
}

// Warning peringatan terstruktur, kode tertutup §12.9.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CalcResult hasil 1 hitung; sumber tunggal snippet, simpan paket, dan apply.
type CalcResult struct {
	Input     CalcInput       `json:"input"`
	Upload    DirectionResult `json:"upload"`
	Download  DirectionResult `json:"download"`
	RateLimit string          `json:"rate_limit"`
	Snippets  SnippetSet      `json:"snippets"`
	// QueueFields nilai kanonik 6 field Simple Queue dari hitung ini
	// (key tambahan Lampiran A; dipakai diff modal apply dan apply queue).
	QueueFields map[string]string `json:"queue_fields"`
	Warnings    []Warning         `json:"warnings"`
	ResultID    string            `json:"result_id"`
}

// Batas validasi normatif (Bab 4.9 + CHECK DDL burst_presets).
const (
	MinKbps, MaxKbps         = 64, 10000000
	MinBurstPct, MaxBurstPct = 100, 400
	MinThrPct, MaxThrPct     = 10, 95
	MinLAAtPct, MaxLAAtPct   = 1, 100
	MinBurstTime, MaxBurstT  = 1, 60
	MinPriority, MaxPriority = 1, 8
)

// Calc memvalidasi input dan menghitung CalcResult dengan rumus integer
// pembulatan setengah ke atas (§12.9):
//
//	burst_kbps     = (max_kbps * burst_ratio_pct + 50) / 100
//	threshold_kbps = (max_kbps * threshold_pct + 50) / 100
//	limit_at_kbps  = (max_kbps * limit_at_pct + 50) / 100
func Calc(in CalcInput) (CalcResult, error) {
	if err := validate(in); err != nil {
		return CalcResult{}, err
	}
	up := calcDirection(in.Upload.MaxKbps, in.Upload.BurstRatioPct, in.ThresholdPct, in.LimitAtPct)
	down := calcDirection(in.Download.MaxKbps, in.Download.BurstRatioPct, in.ThresholdPct, in.LimitAtPct)
	rl := FormatRateLimit(up, down, in.BurstTimeSec, in.Priority)
	res := CalcResult{
		Input:     in,
		Upload:    up,
		Download:  down,
		RateLimit: rl,
		Warnings:  warnings(in, up, down),
	}
	res.Snippets = RenderSnippets(in, res)
	res.QueueFields = QueueSetFields(res)
	res.ResultID = ResultID(in)
	return res, nil
}

func calcDirection(maxKbps, burstPct, thrPct, laPct int) DirectionResult {
	return DirectionResult{
		MaxKbps:       maxKbps,
		BurstKbps:     divRound(maxKbps*burstPct, 100),
		ThresholdKbps: divRound(maxKbps*thrPct, 100),
		LimitAtKbps:   divRound(maxKbps*laPct, 100),
	}
}

// divRound pembagian integer pembulatan setengah ke atas untuk bilangan positif.
func divRound(a, b int) int {
	return (a + b/2) / b
}

func validate(in CalcInput) error {
	if in.ServiceType != "pppoe" && in.ServiceType != "hotspot" && in.ServiceType != "queue" && in.ServiceType != "any" {
		return fmt.Errorf("service_type harus pppoe, hotspot, queue, atau any")
	}
	if len(in.SnippetName) > 64 || !validSnippetName(in.SnippetName) {
		return fmt.Errorf("snippet_name harus pola A-Za-z0-9._- maksimum 64")
	}
	if err := checkRange("upload.max_kbps", in.Upload.MaxKbps, MinKbps, MaxKbps); err != nil {
		return err
	}
	if err := checkRange("download.max_kbps", in.Download.MaxKbps, MinKbps, MaxKbps); err != nil {
		return err
	}
	if err := checkRange("upload.burst_ratio_pct", in.Upload.BurstRatioPct, MinBurstPct, MaxBurstPct); err != nil {
		return err
	}
	if err := checkRange("download.burst_ratio_pct", in.Download.BurstRatioPct, MinBurstPct, MaxBurstPct); err != nil {
		return err
	}
	if err := checkRange("threshold_pct", in.ThresholdPct, MinThrPct, MaxThrPct); err != nil {
		return err
	}
	if err := checkRange("limit_at_pct", in.LimitAtPct, MinLAAtPct, MaxLAAtPct); err != nil {
		return err
	}
	if err := checkRange("burst_time_sec", in.BurstTimeSec, MinBurstTime, MaxBurstT); err != nil {
		return err
	}
	if err := checkRange("priority", in.Priority, MinPriority, MaxPriority); err != nil {
		return err
	}
	return nil
}

func checkRange(field string, v, min, max int) error {
	if v < min || v > max {
		return fmt.Errorf("%s harus %d-%d, dapat %d", field, min, max, v)
	}
	return nil
}

// validSnippetName membatasi nama snippet ke pola aman A-Za-z0-9._-
// (nama target apply terpisah dan boleh mengandung spasi).
func validSnippetName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '.' || c == '_' || c == '-':
		default:
			return false
		}
	}
	return true
}

func warnings(in CalcInput, up, down DirectionResult) []Warning {
	var w []Warning
	add := func(code, msg string) { w = append(w, Warning{Code: code, Message: msg}) }
	if in.Upload.BurstRatioPct == 100 && in.Download.BurstRatioPct == 100 {
		add("burst_not_effective", "rasio burst 100 persen tidak memberi burst")
	}
	thrClose := func(d DirectionResult) bool {
		if d.BurstKbps == 0 {
			return false
		}
		return d.ThresholdKbps*100 >= d.BurstKbps*90
	}
	if thrClose(up) || thrClose(down) {
		add("threshold_close_to_burst", "threshold minimal 90 persen dari burst")
	}
	if up.LimitAtKbps > up.ThresholdKbps || down.LimitAtKbps > down.ThresholdKbps {
		add("limit_at_above_threshold", "limit-at di atas threshold")
	}
	if in.LimitAtPct == 100 {
		add("limit_at_full", "limit-at 100 persen berarti tidak ada jaminan di bawah max")
	}
	if in.BurstTimeSec > 30 {
		add("burst_time_long", "burst-time di atas 30 detik")
	}
	if in.Priority <= 2 {
		add("priority_high", "priority 1 atau 2 mendahului trafik penting router")
	}
	return w
}

// ResultID adalah SHA-256 hex dari JSON kanonik CalcInput dengan key terurut
// dan tanpa field opsional kosong (§12.9). Snippet, simpan paket, dan apply
// yang membawa ResultID berbeda dari hitung ulang server ditolak.
func ResultID(in CalcInput) string {
	m := map[string]any{
		"service_type":   in.ServiceType,
		"upload":          map[string]any{"max_kbps": in.Upload.MaxKbps, "burst_ratio_pct": in.Upload.BurstRatioPct},
		"download":        map[string]any{"max_kbps": in.Download.MaxKbps, "burst_ratio_pct": in.Download.BurstRatioPct},
		"threshold_pct":   in.ThresholdPct,
		"limit_at_pct":    in.LimitAtPct,
		"burst_time_sec":  in.BurstTimeSec,
		"priority":        in.Priority,
	}
	if in.SnippetName != "" {
		m["snippet_name"] = in.SnippetName
	}
	if in.Username != "" {
		m["username"] = in.Username
	}
	if in.TargetIPv4 != "" {
		m["target_ipv4"] = in.TargetIPv4
	}
	if in.QueueTarget != "" {
		m["queue_target"] = in.QueueTarget
	}
	if in.MACAddress != "" {
		m["mac_address"] = in.MACAddress
	}
	if in.DHCPServer != "" {
		m["dhcp_server"] = in.DHCPServer
	}
	// encoding/json Go mengurutkan key map secara deterministik.
	b, _ := json.Marshal(m)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

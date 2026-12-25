package burst

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// RenderSnippets membangun 7 snippet normatif dari CalcResult (§4.9).
// Snippet yang butuh username, IP, MAC, atau target hanya dibuat jika field
// itu valid; jika belum, output kosong dan MissingFields menyebut field yang
// kurang. Tidak ada perintah setengah jadi berisi placeholder.
func RenderSnippets(in CalcInput, res CalcResult) SnippetSet {
	rl := res.RateLimit
	s := SnippetSet{RateLimit: rl}
	missing := map[string]bool{}
	name := in.SnippetName

	s.PPPProfile = fmt.Sprintf("/ppp/profile/add name=%q rate-limit=%q", name, rl)
	s.HotspotProfile = fmt.Sprintf("/ip/hotspot/user/profile/add name=%q rate-limit=%q", name, rl)
	s.Radius = fmt.Sprintf("Mikrotik-Rate-Limit := %q", rl)

	// Simple Queue hanya jika queue_target valid (IP atau CIDR).
	if in.ServiceType == "queue" || in.QueueTarget != "" {
		if validQueueTarget(in.QueueTarget) {
			s.SimpleQueue = fmt.Sprintf("/queue/simple/add name=%q target=%s max-limit=%s burst-limit=%s burst-threshold=%s burst-time=%ds/%ds limit-at=%s priority=%d",
					name, in.QueueTarget,
					FormatQueueValue(res.Upload.MaxKbps, res.Download.MaxKbps),
					FormatQueueValue(res.Upload.BurstKbps, res.Download.BurstKbps),
					FormatQueueValue(res.Upload.ThresholdKbps, res.Download.ThresholdKbps),
					in.BurstTimeSec, in.BurstTimeSec,
					FormatQueueValue(res.Upload.LimitAtKbps, res.Download.LimitAtKbps),
					in.Priority)
		} else {
			missing["queue_target"] = true
		}
	}

	// PPP secret IP statis hanya jika username dan target_ipv4 valid.
	if in.Username != "" || in.TargetIPv4 != "" {
		if !validIPv4(in.TargetIPv4) {
			missing["target_ipv4"] = true
		}
		if in.Username == "" {
			missing["username"] = true
		}
		if validIPv4(in.TargetIPv4) && in.Username != "" {
			s.PPPStaticIP = fmt.Sprintf("/ppp/secret/set [find name=%q] remote-address=%s", in.Username, in.TargetIPv4)
		}
	}

	// DHCP lease statis hanya jika mac_address dan target_ipv4 valid.
	if in.MACAddress != "" || in.DHCPServer != "" {
		if !validMAC(in.MACAddress) {
			missing["mac_address"] = true
		}
		if !validIPv4(in.TargetIPv4) {
			missing["target_ipv4"] = true
		}
		if validMAC(in.MACAddress) && validIPv4(in.TargetIPv4) {
			server := in.DHCPServer
			if server == "" {
				server = "all"
			}
			s.DHCPStaticLease = fmt.Sprintf("/ip/dhcp-server/lease/add mac-address=%s address=%s server=%s comment=%q",
				in.MACAddress, in.TargetIPv4, server, name)
		}
	}

	if len(missing) > 0 {
		s.MissingFields = make([]string, 0, len(missing))
		for k := range missing {
			s.MissingFields = append(s.MissingFields, k)
		}
	}
	return s
}

func validIPv4(s string) bool {
	if s == "" {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(s))
	return ip != nil && ip.To4() != nil && strings.Count(s, ".") == 3
}

func validQueueTarget(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	// IP atau CIDR (kontrak: IP atau CIDR).
	if _, _, err := net.ParseCIDR(s); err == nil {
		return true
	}
	return validIPv4(s)
}

func validMAC(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 17 || strings.Count(s, ":") != 5 {
		return false
	}
	for i := 0; i < 17; i++ {
		c := s[i]
		if i%3 == 2 {
			if c != ':' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

// DiffEntry 1 baris diff per field (§12.9).
type DiffEntry struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// kbpsStr helper tampilan kanonik: -1 berarti kosong.
func kbpsStr(v int) string {
	if v < 0 {
		return "(kosong)"
	}
	return FormatRate(v)
}

func secStr(v int) string {
	if v < 0 {
		return "(kosong)"
	}
	return fmt.Sprintf("%ds", v)
}

func priStr(v int) string {
	if v < 0 {
		return "(kosong)"
	}
	return fmt.Sprintf("%d", v)
}

// DiffRateFields membandingkan 2 objek kanonik rate-limit profil.
// Field yang sama kanonik tidak masuk diff walaupun string mentahnya beda.
func DiffRateFields(before, after RateFields) []DiffEntry {
	cmp := func(field string, b, a int, fmtFn func(int) string) *DiffEntry {
		if b == a {
			return nil
		}
		return &DiffEntry{Field: field, Before: fmtFn(b), After: fmtFn(a)}
	}
	var out []DiffEntry
	add := func(d *DiffEntry) {
		if d != nil {
			out = append(out, *d)
		}
	}
	add(cmp("rx-rate", before.RxRate, after.RxRate, kbpsStr))
	add(cmp("tx-rate", before.TxRate, after.TxRate, kbpsStr))
	add(cmp("rx-burst", before.RxBurst, after.RxBurst, kbpsStr))
	add(cmp("tx-burst", before.TxBurst, after.TxBurst, kbpsStr))
	add(cmp("rx-threshold", before.RxThreshold, after.RxThreshold, kbpsStr))
	add(cmp("tx-threshold", before.TxThreshold, after.TxThreshold, kbpsStr))
	add(cmp("burst-time-rx", before.BurstTimeRx, after.BurstTimeRx, secStr))
	add(cmp("burst-time-tx", before.BurstTimeTx, after.BurstTimeTx, secStr))
	add(cmp("priority", before.Priority, after.Priority, priStr))
	add(cmp("rx-limit-at", before.RxLimitAt, after.RxLimitAt, kbpsStr))
	add(cmp("tx-limit-at", before.TxLimitAt, after.TxLimitAt, kbpsStr))
	return out
}

// DiffQueueFields membandingkan 2 objek kanonik Simple Queue (6 field).
func DiffQueueFields(before, after QueueFields) []DiffEntry {
	cmp2 := func(field string, brx, btx, arx, atx int) *DiffEntry {
		if brx == arx && btx == atx {
			return nil
		}
		return &DiffEntry{Field: field,
			Before: kbpsStr(brx) + "/" + kbpsStr(btx),
			After:  kbpsStr(arx) + "/" + kbpsStr(atx)}
	}
	var out []DiffEntry
	add := func(d *DiffEntry) {
		if d != nil {
			out = append(out, *d)
		}
	}
	add(cmp2("max-limit", before.MaxLimitRx, before.MaxLimitTx, after.MaxLimitRx, after.MaxLimitTx))
	add(cmp2("burst-limit", before.BurstLimitRx, before.BurstLimitTx, after.BurstLimitRx, after.BurstLimitTx))
	add(cmp2("burst-threshold", before.BurstThrRx, before.BurstThrTx, after.BurstThrRx, after.BurstThrTx))
	add(func() *DiffEntry {
		if before.BurstTimeRx == after.BurstTimeRx && before.BurstTimeTx == after.BurstTimeTx {
			return nil
		}
		return &DiffEntry{Field: "burst-time",
			Before: secStr(before.BurstTimeRx) + "/" + secStr(before.BurstTimeTx),
			After:  secStr(after.BurstTimeRx) + "/" + secStr(after.BurstTimeTx)}
	}())
	add(cmp2("limit-at", before.LimitAtRx, before.LimitAtTx, after.LimitAtRx, after.LimitAtTx))
	add(func() *DiffEntry {
		if before.Priority == after.Priority {
			return nil
		}
		return &DiffEntry{Field: "priority", Before: priStr(before.Priority), After: priStr(after.Priority)}
	}())
	return out
}

// --- Helper kanonik untuk lapisan domain (apply/restore) ---

// RateFieldsFromResult menguraikan rate-limit hasil hitung ke objek kanonik.
func RateFieldsFromResult(res CalcResult) (RateFields, error) {
	f, exact, err := ParseRateLimitString(res.RateLimit)
	if err != nil {
		return f, err
	}
	if !exact {
		return f, fmt.Errorf("rate-limit hasil hitung tidak kanonik")
	}
	return f, nil
}

// FormatProfileFields mengembalikan string rate-limit kanonik dari objek
// kanonik (dipakai restore mengirim nilai lama dalam format kanonik).
// Field -1 (kosong) menghasilkan token kosong.
func FormatProfileFields(f RateFields) string {
	pairC := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return formatPairCompact(rx, tx)
	}
	pairK := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return formatPairK(rx, tx)
	}
	bt := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return strconv.Itoa(rx) + "/" + strconv.Itoa(tx)
	}
	pri := func(v int) string {
		if v < 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	parts := []string{
		pairC(f.RxRate, f.TxRate),
		pairC(f.RxBurst, f.TxBurst),
		pairK(f.RxThreshold, f.TxThreshold),
		bt(f.BurstTimeRx, f.BurstTimeTx),
		pri(f.Priority),
		pairK(f.RxLimitAt, f.TxLimitAt),
	}
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// QueueFieldsFromResult mengembalikan objek kanonik 6 field Simple Queue
// dari hasil hitung.
func QueueFieldsFromResult(res CalcResult) QueueFields {
	return QueueFields{
		MaxLimitRx: res.Upload.MaxKbps, MaxLimitTx: res.Download.MaxKbps,
		BurstLimitRx: res.Upload.BurstKbps, BurstLimitTx: res.Download.BurstKbps,
		BurstThrRx: res.Upload.ThresholdKbps, BurstThrTx: res.Download.ThresholdKbps,
		BurstTimeRx: res.Input.BurstTimeSec, BurstTimeTx: res.Input.BurstTimeSec,
		LimitAtRx: res.Upload.LimitAtKbps, LimitAtTx: res.Download.LimitAtKbps,
		Priority: res.Input.Priority,
	}
}

// ProfileSetFields field yang diizinkan untuk set profil PPP/Hotspot:
// hanya rate-limit dengan nilai kanonik hasil hitung (§4.9 model field).
func ProfileSetFields(res CalcResult) map[string]string {
	return map[string]string{"rate-limit": res.RateLimit}
}

// QueueSetFields 6 field kanonik untuk set Simple Queue.
func QueueSetFields(res CalcResult) map[string]string {
	return map[string]string{
		"max-limit":       formatPairCompact(res.Upload.MaxKbps, res.Download.MaxKbps),
		"burst-limit":     formatPairCompact(res.Upload.BurstKbps, res.Download.BurstKbps),
		"burst-threshold": formatPairK(res.Upload.ThresholdKbps, res.Download.ThresholdKbps),
		"burst-time":      FormatQueueBurstTime(res.Input.BurstTimeSec),
		"limit-at":        formatPairK(res.Upload.LimitAtKbps, res.Download.LimitAtKbps),
		"priority":        strconv.Itoa(res.Input.Priority),
	}
}

// FormatQueueRestoreFields mengembalikan 6 field kanonik dari objek kanonik
// untuk restore queue (nilai lama journal).
func FormatQueueRestoreFields(q QueueFields) map[string]string {
	val := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return formatPairCompact(rx, tx)
	}
	valK := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return formatPairK(rx, tx)
	}
	bt := func(rx, tx int) string {
		if rx < 0 || tx < 0 {
			return ""
		}
		return strconv.Itoa(rx) + "s/" + strconv.Itoa(tx) + "s"
	}
	pri := func(v int) string {
		if v < 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	return map[string]string{
		"max-limit":       val(q.MaxLimitRx, q.MaxLimitTx),
		"burst-limit":     val(q.BurstLimitRx, q.BurstLimitTx),
		"burst-threshold": valK(q.BurstThrRx, q.BurstThrTx),
		"burst-time":      bt(q.BurstTimeRx, q.BurstTimeTx),
		"limit-at":        valK(q.LimitAtRx, q.LimitAtTx),
		"priority":        pri(q.Priority),
	}
}

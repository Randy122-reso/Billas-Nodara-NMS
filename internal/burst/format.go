package burst

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// FormatRate memformat integer kbps ke bentuk kanonik RouterOS (§12.9):
// 0 menjadi "0", kelipatan 1000000 menjadi xG, kelipatan 1000 menjadi xM,
// selain itu xk. Contoh: 3750 -> "3750k", 5000 -> "5M", 512 -> "512k".
func FormatRate(kbps int) string {
	if kbps == 0 {
		return "0"
	}
	if kbps%1000000 == 0 {
		return strconv.Itoa(kbps/1000000) + "G"
	}
	if kbps%1000 == 0 {
		return strconv.Itoa(kbps/1000) + "M"
	}
	return strconv.Itoa(kbps) + "k"
}

// formatPairK selalu memakai bentuk k untuk pasangan threshold dan limit-at —
// ini bentuk yang dipakai contoh normatif Lampiran D13: 3750k/7500k, 2500k/5000k
// (5000 tetap "5000k", bukan "5M", di posisi threshold/limit-at).
func formatPairK(rx, tx int) string {
	return strconv.Itoa(rx) + "k/" + strconv.Itoa(tx) + "k"
}

// formatPairCompact memakai FormatRate — bentuk contoh D13 untuk rate dan burst:
// 5M/10M, 10M/20M.
func formatPairCompact(rx, tx int) string {
	return FormatRate(rx) + "/" + FormatRate(tx)
}

// FormatRateLimit menyusun string rate-limit profil kanonik 6 bagian, persis
// contoh emas D13: `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k`.
// Catatan sinkronisasi dokumen: §12.9 memformulasikan aturan umum, contoh
// normatif D13/D14 memakai bentuk ini; kesetaraan kanonik ditangani parser
// (5000k sama dengan 5M, 8 sama dengan 8s).
func FormatRateLimit(up, down DirectionResult, burstTimeSec, priority int) string {
	return strings.Join([]string{
		formatPairCompact(up.MaxKbps, down.MaxKbps),
		formatPairCompact(up.BurstKbps, down.BurstKbps),
		formatPairK(up.ThresholdKbps, down.ThresholdKbps),
		strconv.Itoa(burstTimeSec) + "/" + strconv.Itoa(burstTimeSec),
		strconv.Itoa(priority),
		formatPairK(up.LimitAtKbps, down.LimitAtKbps),
	}, " ")
}

// FormatQueueValue menyusun nilai queue kanonik: "5M/10M".
func FormatQueueValue(rx, tx int) string { return formatPairCompact(rx, tx) }

// FormatQueueBurstTime queue memakai bentuk "8s/8s" (contoh snippet D13).
func FormatQueueBurstTime(sec int) string {
	return strconv.Itoa(sec) + "s/" + strconv.Itoa(sec) + "s"
}

// rateTokenRe menerima bentuk RouterOS yang sah.
var rateTokenRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)(k|M|G)?$`)

// ParseRateToken mem-parse token rate RouterOS ke kbps integer.
// Hasil exact=false berarti nilai tidak persis ke kbps (pembanding memakai
// normalisasi dan journal menandai non_canonical, §12.9). Parser desimal
// eksak: "1.55M" persis 1550 kbps, "1.5553M" tidak persis.
func ParseRateToken(tok string) (kbps int, exact bool, err error) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return 0, false, fmt.Errorf("token rate kosong")
	}
	m := rateTokenRe.FindStringSubmatch(tok)
	if m == nil {
		return 0, false, fmt.Errorf("token rate tidak dikenal: %q", tok)
	}
	numStr, unit := m[1], m[2]
	var mul int64
	switch unit {
	case "", "k":
		mul = 1
	case "M":
		mul = 1000
	case "G":
		mul = 1000000
	default:
		return 0, false, fmt.Errorf("satuan tidak dikenal: %q", tok)
	}
	// Aritmetika desimal eksak: digits = angka tanpa titik, scale = 10^frac.
	intPart := numStr
	fracPart := ""
	if i := strings.Index(numStr, "."); i >= 0 {
		intPart, fracPart = numStr[:i], numStr[i+1:]
	}
	digits, ok := new(big.Int).SetString(intPart+fracPart, 10)
	if !ok {
		return 0, false, fmt.Errorf("angka rate invalid: %q", tok)
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(fracPart))), nil)
	total := new(big.Int).Mul(digits, big.NewInt(mul))
	q, rem := new(big.Int).QuoRem(total, scale, new(big.Int))
	if rem.Sign() != 0 {
		return 0, false, nil // tidak persis ke kbps
	}
	if !q.IsInt64() {
		return 0, false, fmt.Errorf("nilai rate di luar jangkauan: %q", tok)
	}
	return int(q.Int64()), true, nil
}

// RateFields bentuk kanonik 11 nilai rate-limit profil (§12.9).
// Nilai -1 berarti field kosong; string kosong berarti semua kosong.
type RateFields struct {
	RxRate      int `json:"rx_rate"` // kbps, -1 kosong
	TxRate      int `json:"tx_rate"`
	RxBurst     int `json:"rx_burst"`
	TxBurst     int `json:"tx_burst"`
	RxThreshold int `json:"rx_threshold"`
	TxThreshold int `json:"tx_threshold"`
	BurstTimeRx int `json:"burst_time_rx"` // detik, -1 kosong
	BurstTimeTx int `json:"burst_time_tx"`
	Priority    int `json:"priority"` // -1 kosong
	RxLimitAt   int `json:"rx_limit_at"`
	TxLimitAt   int `json:"tx_limit_at"`
}

// ParseRateLimitString menguraikan string rate-limit profil menjadi 11 nilai.
// String kosong berarti semua kosong. Token yang hilang di ekor berarti
// kosong, bukan error. Jika token tidak persis ke kbps, exact=false.
func ParseRateLimitString(s string) (RateFields, bool, error) {
	var f RateFields
	if strings.TrimSpace(s) == "" {
		markEmpty(&f)
		return f, true, nil
	}
	toks := strings.Fields(s)
	// RouterOS urutan: rx-rate/tx-rate rx-burst/tx-burst rx-threshold/tx-threshold
	// burst-time/burst-time priority rx-limit-at/tx-limit-at
	get := func(i int) string {
		if i < len(toks) {
			return toks[i]
		}
		return ""
	}
	exact := true
	if err := parsePair(get(0), &f.RxRate, &f.TxRate, &exact); err != nil {
		return f, false, err
	}
	if get(0) == "" {
		markEmpty(&f)
		return f, exact, nil
	}
	if err := parsePair(get(1), &f.RxBurst, &f.TxBurst, &exact); err != nil {
		return f, false, err
	}
	if err := parsePair(get(2), &f.RxThreshold, &f.TxThreshold, &exact); err != nil {
		return f, false, err
	}
	if bt := get(3); bt != "" {
		rx, tx, perr := parseBurstTime(bt)
		if perr != nil {
			return f, false, perr
		}
		f.BurstTimeRx, f.BurstTimeTx = rx, tx
	} else {
		f.BurstTimeRx, f.BurstTimeTx = -1, -1
	}
	if p := get(4); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			return f, false, fmt.Errorf("priority tidak numerik: %q", p)
		}
		f.Priority = n
	} else {
		f.Priority = -1
	}
	if la := get(5); la != "" {
		if err := parsePair(la, &f.RxLimitAt, &f.TxLimitAt, &exact); err != nil {
			return f, false, err
		}
	} else {
		f.RxLimitAt, f.TxLimitAt = -1, -1
	}
	return f, exact, nil
}

func markEmpty(f *RateFields) {
	f.RxRate, f.TxRate = -1, -1
	f.RxBurst, f.TxBurst = -1, -1
	f.RxThreshold, f.TxThreshold = -1, -1
	f.BurstTimeRx, f.BurstTimeTx = -1, -1
	f.Priority = -1
	f.RxLimitAt, f.TxLimitAt = -1, -1
}

// parsePair menguraikan "rx/tx" atau satu nilai untuk kedua arah.
func parsePair(tok string, rx, tx *int, exact *bool) error {
	if tok == "" {
		*rx, *tx = -1, -1
		return nil
	}
	parts := strings.SplitN(tok, "/", 2)
	r, e1, err := ParseRateToken(parts[0])
	if err != nil {
		return err
	}
	if !e1 {
		*exact = false
	}
	*rx = r
	if len(parts) == 2 {
		t, e2, err := ParseRateToken(parts[1])
		if err != nil {
			return err
		}
		if !e2 {
			*exact = false
		}
		*tx = t
	} else {
		*tx = r
	}
	return nil
}

// parseBurstTime menerima "8", "8s", "1m", dan pasangan "8s/8s".
func parseBurstTime(tok string) (int, int, error) {
	one := func(s string) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return -1, nil
		}
		if strings.HasSuffix(s, "s") {
			s = strings.TrimSuffix(s, "s")
		} else if strings.HasSuffix(s, "m") {
			s = strings.TrimSuffix(s, "m")
			n, err := strconv.Atoi(s)
			if err != nil {
				return 0, fmt.Errorf("burst-time invalid: %q", tok)
			}
			return n * 60, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("burst-time invalid: %q", tok)
		}
		return n, nil
	}
	parts := strings.SplitN(tok, "/", 2)
	rx, err := one(parts[0])
	if err != nil {
		return 0, 0, err
	}
	if len(parts) == 2 {
		tx, err := one(parts[1])
		if err != nil {
			return 0, 0, err
		}
		return rx, tx, nil
	}
	return rx, rx, nil
}

// QueueFields bentuk kanonik 6 field Simple Queue (§12.9).
type QueueFields struct {
	MaxLimitRx   int `json:"max_limit_rx"` // kbps, -1 kosong
	MaxLimitTx   int `json:"max_limit_tx"`
	BurstLimitRx int `json:"burst_limit_rx"`
	BurstLimitTx int `json:"burst_limit_tx"`
	BurstThrRx   int `json:"burst_thr_rx"`
	BurstThrTx   int `json:"burst_thr_tx"`
	BurstTimeRx  int `json:"burst_time_rx"` // detik
	BurstTimeTx  int `json:"burst_time_tx"`
	LimitAtRx    int `json:"limit_at_rx"`
	LimitAtTx    int `json:"limit_at_tx"`
	Priority     int `json:"priority"`
}

// ParseQueueFields menguraikan 6 field Simple Queue.
func ParseQueueFields(maxLimit, burstLimit, burstThr, burstTime, limitAt, priority string) (QueueFields, bool, error) {
	var q QueueFields
	exact := true
	if err := parsePair(maxLimit, &q.MaxLimitRx, &q.MaxLimitTx, &exact); err != nil {
		return q, false, err
	}
	if err := parsePair(burstLimit, &q.BurstLimitRx, &q.BurstLimitTx, &exact); err != nil {
		return q, false, err
	}
	if err := parsePair(burstThr, &q.BurstThrRx, &q.BurstThrTx, &exact); err != nil {
		return q, false, err
	}
	if bt := strings.TrimSpace(burstTime); bt != "" {
		rx, tx, err := parseBurstTime(bt)
		if err != nil {
			return q, false, err
		}
		q.BurstTimeRx, q.BurstTimeTx = rx, tx
	} else {
		q.BurstTimeRx, q.BurstTimeTx = -1, -1
	}
	if err := parsePair(limitAt, &q.LimitAtRx, &q.LimitAtTx, &exact); err != nil {
		return q, false, err
	}
	if p := strings.TrimSpace(priority); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			return q, false, fmt.Errorf("priority queue tidak numerik: %q", p)
		}
		q.Priority = n
	} else {
		q.Priority = -1
	}
	return q, exact, nil
}

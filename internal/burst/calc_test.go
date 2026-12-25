package burst

import (
	"reflect"
	"strings"
	"testing"
)

// Contoh emas Lampiran D13: upload 5000 kbps, download 10000 kbps, rasio 200,
// threshold 75, limit-at 50, burst-time 8, priority 8.
func goldenInput() CalcInput {
	return CalcInput{
		SnippetName:  "paket-5m-10m",
		ServiceType:  "any",
		Upload:       DirectionInput{MaxKbps: 5000, BurstRatioPct: 200},
		Download:     DirectionInput{MaxKbps: 10000, BurstRatioPct: 200},
		ThresholdPct: 75,
		LimitAtPct:   50,
		BurstTimeSec: 8,
		Priority:     8,
	}
}

func TestCalcGolden(t *testing.T) {
	res, err := Calc(goldenInput())
	if err != nil {
		t.Fatalf("calc: %v", err)
	}
	want := "5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"
	if res.RateLimit != want {
		t.Errorf("rate-limit salah:\n got %q\nwant %q", res.RateLimit, want)
	}
	if res.Upload.BurstKbps != 10000 || res.Download.BurstKbps != 20000 {
		t.Errorf("burst salah: %v %v", res.Upload.BurstKbps, res.Download.BurstKbps)
	}
	if res.Upload.ThresholdKbps != 3750 || res.Download.ThresholdKbps != 7500 {
		t.Errorf("threshold salah: %v %v", res.Upload.ThresholdKbps, res.Download.ThresholdKbps)
	}
	if res.Upload.LimitAtKbps != 2500 || res.Download.LimitAtKbps != 5000 {
		t.Errorf("limit-at salah: %v %v", res.Upload.LimitAtKbps, res.Download.LimitAtKbps)
	}
	if res.ResultID == "" || len(res.ResultID) != 64 {
		t.Errorf("ResultID tidak sha256 hex: %q", res.ResultID)
	}
}

func TestCalcGoldenDeterministik(t *testing.T) {
	a, _ := Calc(goldenInput())
	b, _ := Calc(goldenInput())
	if a.ResultID != b.ResultID {
		t.Errorf("ResultID tidak deterministik: %q vs %q", a.ResultID, b.ResultID)
	}
}

// Lampiran D14: nilai router `5000k/10000k ...` sama kanonik dengan contoh 13.
func TestKanonik5Mvs5000k(t *testing.T) {
	f5000k, exact1, err := ParseRateLimitString("5000k/10000k 10000k/20000k 3750k/7500k 8/8 8 2500k/5000k")
	if err != nil || !exact1 {
		t.Fatalf("parse 5000k: exact=%v err=%v", exact1, err)
	}
	f5M, exact2, err := ParseRateLimitString("5M/10M 10M/20M 3750k/7500k 8s/8s 8 2500k/5000k")
	if err != nil || !exact2 {
		t.Fatalf("parse 5M: exact=%v err=%v", exact2, err)
	}
	if !reflect.DeepEqual(f5000k, f5M) {
		t.Errorf("kanonik beda: %+v vs %+v", f5000k, f5M)
	}
}

func TestFormatRate(t *testing.T) {
	cases := map[int]string{
		0:       "0",
		3750:    "3750k",
		5000:    "5M",
		512:     "512k",
		10000:   "10M",
		1000000: "1G",
		2000000: "2G",
	}
	for in, want := range cases {
		if got := FormatRate(in); got != want {
			t.Errorf("FormatRate(%d)=%q want %q", in, got, want)
		}
	}
}

func TestParseRateToken(t *testing.T) {
	cases := []struct {
		tok   string
		kbps  int
		exact bool
	}{
		{"512k", 512, true},
		{"5M", 5000, true},
		{"1G", 1000000, true},
		{"5000k", 5000, true},
		{"0", 0, true},
		{"1.5M", 1500, true},
		{"1.55M", 1550, true},
		{"1.5553M", 0, false}, // 1555.3 kbps: tidak persis ke kbps
	}
	for _, c := range cases {
		k, exact, err := ParseRateToken(c.tok)
		if c.exact && (err != nil || k != c.kbps || !exact) {
			t.Errorf("%q: got %d exact=%v err=%v, want %d exact", c.tok, k, exact, err, c.kbps)
		}
		if !c.exact && exact {
			t.Errorf("%q: harus tidak exact", c.tok)
		}
	}
	if _, _, err := ParseRateToken("abc"); err == nil {
		t.Error("token asing harus error")
	}
}

func TestParseRateLimitEmptyAndTail(t *testing.T) {
	// Kosong = semua kosong.
	f, exact, err := ParseRateLimitString("")
	if err != nil || !exact || f.RxRate != -1 || f.Priority != -1 {
		t.Fatalf("kosong: %+v exact=%v err=%v", f, exact, err)
	}
	// Token hilang di ekor = kosong, bukan error.
	f2, exact2, err := ParseRateLimitString("5M/10M")
	if err != nil || !exact2 || f2.RxRate != 5000 || f2.TxRate != 10000 || f2.RxBurst != -1 || f2.Priority != -1 {
		t.Fatalf("ekor hilang: %+v exact=%v err=%v", f2, exact2, err)
	}
}

func TestParseBurstTimeForms(t *testing.T) {
	rx, tx, err := parseBurstTime("8")
	if err != nil || rx != 8 || tx != 8 {
		t.Fatalf("8: %d %d %v", rx, tx, err)
	}
	rx, tx, err = parseBurstTime("8s/8s")
	if err != nil || rx != 8 || tx != 8 {
		t.Fatalf("8s/8s: %d %d %v", rx, tx, err)
	}
	rx, tx, err = parseBurstTime("1m")
	if err != nil || rx != 60 || tx != 60 {
		t.Fatalf("1m: %d %d %v", rx, tx, err)
	}
}

func TestValidationRanges(t *testing.T) {
	in := goldenInput()
	in.Upload.MaxKbps = 10 // di bawah 64
	_, err := Calc(in)
	if err == nil || !strings.Contains(err.Error(), "upload.max_kbps") {
		t.Fatalf("harus 422 nama field upload.max_kbps, dapat %v", err)
	}
	in = goldenInput()
	in.ThresholdPct = 96
	_, err = Calc(in)
	if err == nil || !strings.Contains(err.Error(), "threshold_pct") {
		t.Fatalf("harus error threshold_pct, dapat %v", err)
	}
	in = goldenInput()
	in.SnippetName = "paket 10M" // spasi tidak sah
	_, err = Calc(in)
	if err == nil || !strings.Contains(err.Error(), "snippet_name") {
		t.Fatalf("harus error snippet_name, dapat %v", err)
	}
}

func TestWarnings(t *testing.T) {
	in := goldenInput()
	in.Upload.BurstRatioPct, in.Download.BurstRatioPct = 100, 100
	res, err := Calc(in)
	if err != nil {
		t.Fatalf("calc: %v", err)
	}
	found := false
	for _, w := range res.Warnings {
		if w.Code == "burst_not_effective" {
			found = true
		}
	}
	if !found {
		t.Errorf("warning burst_not_effective tidak ada: %+v", res.Warnings)
	}
}

func TestRenderSnippetsGolden(t *testing.T) {
	res, _ := Calc(goldenInput())
	s := res.Snippets
	if !strings.Contains(s.PPPProfile, `name="paket-5m-10m"`) ||
		!strings.Contains(s.PPPProfile, `rate-limit="5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"`) {
		t.Errorf("PPP profile salah: %q", s.PPPProfile)
	}
	if !strings.Contains(s.HotspotProfile, "/ip/hotspot/user/profile/add") {
		t.Errorf("hotspot profile salah: %q", s.HotspotProfile)
	}
	if s.SimpleQueue != "" || s.PPPStaticIP != "" || s.DHCPStaticLease != "" {
		t.Errorf("snippet opsional harus kosong tanpa field: %+v", s)
	}
	if len(s.MissingFields) != 0 {
		t.Errorf("missing fields tidak kosong: %v", s.MissingFields)
	}
}

func TestRenderQueueAndStatic(t *testing.T) {
	in := goldenInput()
	in.QueueTarget = "192.168.88.50/32"
	in.Username = "budi"
	in.TargetIPv4 = "192.168.88.50"
	res, err := Calc(in)
	if err != nil {
		t.Fatalf("calc: %v", err)
	}
	if !strings.Contains(res.Snippets.SimpleQueue, `target=192.168.88.50/32 max-limit=5M/10M`) {
		t.Errorf("queue salah: %q", res.Snippets.SimpleQueue)
	}
	if !strings.Contains(res.Snippets.PPPStaticIP, `[find name="budi"] remote-address=192.168.88.50`) {
		t.Errorf("ppp static salah: %q", res.Snippets.PPPStaticIP)
	}
	// MAC invalid: DHCP snippet kosong + missing field
	in.MACAddress = "BUKAN-MAC"
	res2, _ := Calc(in)
	if res2.Snippets.DHCPStaticLease != "" {
		t.Errorf("DHCP snippet harus kosong: %q", res2.Snippets.DHCPStaticLease)
	}
	found := false
	for _, f := range res2.Snippets.MissingFields {
		if f == "mac_address" {
			found = true
		}
	}
	if !found {
		t.Errorf("missing mac_address tidak dilaporkan: %v", res2.Snippets.MissingFields)
	}
}

func TestDiffRateFields(t *testing.T) {
	before, _, _ := ParseRateLimitString("5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k")
	after, _, _ := ParseRateLimitString("10M/20M 10M/20M 3750k/7500k 8/8 8 2500k/5000k")
	d := DiffRateFields(before, after)
	if len(d) != 2 || d[0].Field != "rx-rate" || d[1].Field != "tx-rate" {
		t.Errorf("diff salah: %+v", d)
	}
	if d[0].Before != "5M" || d[0].After != "10M" {
		t.Errorf("diff nilai salah: %+v", d[0])
	}
	// String mentah beda tapi kanonik sama = tidak ada diff.
	raw1, _, _ := ParseRateLimitString("5000k/10000k 10000k/20000k 3750k/7500k 8/8 8 2500k/5000k")
	raw2, _, _ := ParseRateLimitString("5M/10M 10M/20M 3750k/7500k 8s/8s 8 2500k/5000k")
	if d := DiffRateFields(raw1, raw2); len(d) != 0 {
		t.Errorf("kanonik sama harus diff kosong: %+v", d)
	}
}

func TestDiffQueueFields(t *testing.T) {
	q1, _, _ := ParseQueueFields("5M/10M", "10M/20M", "3750k/7500k", "8s/8s", "2500k/5000k", "8")
	q2, _, _ := ParseQueueFields("10M/20M", "10M/20M", "3750k/7500k", "8s/8s", "2500k/5000k", "8")
	d := DiffQueueFields(q1, q2)
	if len(d) != 1 || d[0].Field != "max-limit" {
		t.Errorf("diff queue salah: %+v", d)
	}
}

func TestResultIDMembedakanInput(t *testing.T) {
	a := goldenInput()
	b := goldenInput()
	b.Upload.MaxKbps = 5001
	ra, _ := Calc(a)
	rb, _ := Calc(b)
	if ra.ResultID == rb.ResultID {
		t.Error("ResultID harus beda untuk input beda")
	}
	// Field opsional kosong tidak mengubah hash.
	c := goldenInput()
	c.Username, c.TargetIPv4 = "", ""
	rc, _ := Calc(c)
	if ra.ResultID != rc.ResultID {
		t.Error("field opsional kosong harus diabaikan di ResultID")
	}
}

package burst

import "testing"

// Checklist 18.1: peringatan semua kode 12.9 dalam satu input yang memicunya.
func TestWarningsSemuaKode(t *testing.T) {
	in := CalcInput{SnippetName: "uji-semua-warning", ServiceType: "any",
		Upload:       DirectionInput{MaxKbps: 5000, BurstRatioPct: 100},
		Download:     DirectionInput{MaxKbps: 10000, BurstRatioPct: 100},
		ThresholdPct: 95, LimitAtPct: 100, BurstTimeSec: 31, Priority: 1}
	res, err := Calc(in)
	if err != nil {
		t.Fatalf("calc: %v", err)
	}
	dapat := map[string]bool{}
	for _, w := range res.Warnings {
		dapat[w.Code] = true
	}
	for _, kode := range []string{
		"burst_not_effective",
		"threshold_close_to_burst",
		"limit_at_above_threshold",
		"limit_at_full",
		"burst_time_long",
		"priority_high",
	} {
		if !dapat[kode] {
			t.Errorf("warning %q tidak muncul: %+v", kode, res.Warnings)
		}
	}
}

// Checklist 18.1: snippet IP statis/DHCP/queue tanpa field wajib kosong dan
// MissingFields menyebut fieldnya (bukan placeholder).
func TestSnippetMissingFields(t *testing.T) {
	res := CalcResult{RateLimit: "5M/10M"}

	// PPP static: username ada, target IPv4 salah.
	in := CalcInput{SnippetName: "uji", ServiceType: "any", Username: "budi", TargetIPv4: "bukan-ip"}
	s := RenderSnippets(in, res)
	if s.PPPStaticIP != "" {
		t.Errorf("PPPStaticIP harus kosong saat field tidak lengkap: %q", s.PPPStaticIP)
	}
	if len(s.MissingFields) != 1 || s.MissingFields[0] != "target_ipv4" {
		t.Errorf("MissingFields = %v, harapkan [target_ipv4]", s.MissingFields)
	}

	// DHCP: MAC salah dan target kosong.
	in2 := CalcInput{SnippetName: "uji", ServiceType: "any", MACAddress: "zz:zz", DHCPServer: "dhcp1", TargetIPv4: ""}
	s2 := RenderSnippets(in2, res)
	if s2.DHCPStaticLease != "" {
		t.Errorf("DHCPStaticLease harus kosong: %q", s2.DHCPStaticLease)
	}
	punya := map[string]bool{}
	for _, f := range s2.MissingFields {
		punya[f] = true
	}
	if !punya["mac_address"] || !punya["target_ipv4"] {
		t.Errorf("MissingFields DHCP = %v, harapkan mac_address + target_ipv4", s2.MissingFields)
	}

	// Queue: target tidak valid.
	in3 := CalcInput{SnippetName: "uji", ServiceType: "queue", QueueTarget: "bukan-cidr"}
	s3 := RenderSnippets(in3, res)
	if s3.SimpleQueue != "" {
		t.Errorf("SimpleQueue harus kosong saat target invalid: %q", s3.SimpleQueue)
	}
	if len(s3.MissingFields) != 1 || s3.MissingFields[0] != "queue_target" {
		t.Errorf("MissingFields queue = %v", s3.MissingFields)
	}

	// Queue valid: snippet terisi penuh dan MissingFields kosong.
	in4 := CalcInput{SnippetName: "uji", ServiceType: "queue", QueueTarget: "192.168.88.50/32"}
	s4 := RenderSnippets(in4, res)
	if s4.SimpleQueue == "" || len(s4.MissingFields) != 0 {
		t.Errorf("queue valid harus terisi tanpa missing: %q %v", s4.SimpleQueue, s4.MissingFields)
	}
}

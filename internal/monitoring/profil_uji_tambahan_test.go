package monitoring

import "testing"

// Checklist 18.1 Profil SNMP: label terverifikasi hanya profil berfixture;
// custom selalu belum terverifikasi (label UI tetap jujur, keputusan #25).
func TestProfilSNMPLabelJujur(t *testing.T) {
	for key, p := range BuiltinProfiles() {
		if p.Verified {
			t.Errorf("profil builtin %q tidak boleh berlabel terverifikasi sebelum fixture masuk", key)
		}
		if got := ProfileVerifiedLabel(p); got != "belum terverifikasi" {
			t.Errorf("profil %q label = %q", key, got)
		}
	}
	// Profil dengan fixture (flag Verified) berlabel terverifikasi.
	berFixture := ProfileOID{Key: "uji", Label: "Uji", Verified: true}
	if got := ProfileVerifiedLabel(berFixture); got != "terverifikasi" {
		t.Errorf("profil berfixture label = %q", got)
	}

	// Custom profile: merge apa pun hasilnya, Verified tetap false.
	base := BuiltinProfiles()["hsgq-epon"]
	merged := MergeProfile(base, `{"onu_status_oid":"1.3.6.1.4.1.999.1"}`)
	if merged.Verified {
		t.Errorf("custom profile tidak boleh berlabel terverifikasi")
	}
	if ProfileVerifiedLabel(merged) != "belum terverifikasi" {
		t.Errorf("custom profile label harus jujur belum terverifikasi")
	}
}

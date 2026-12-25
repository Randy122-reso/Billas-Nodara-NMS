package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

// ONUReading hasil walk 1 ONU (kontrak §12.11).
type ONUReading struct {
	Index     string
	SN        string
	MAC       string
	Name      string
	IP        string
	Online    bool
	RxDbmX10  *int
	TxDbmX10  *int
	DistanceM *int
}

// SysInfo hasil GET sysDescr/sysName/sysUpTime.
type SysInfo struct {
	SysDescr  string
	SysName   string
	SysUpTime string
}

// ProfileOID pemetaan field ke OID (profil bawaan §12.11).
type ProfileOID struct {
	Key       string            `json:"key"`
	Label     string            `json:"label"`
	OIDs      map[string]string `json:"oids"` // field -> base OID tabel ONU
	StatusOID string            `json:"status_oid"`
	MaxONUs   int               `json:"max_onus"`
	Verified  bool              `json:"verified"`
	Notes     string            `json:"notes"`
}

// BuiltinProfiles 7 profil bawaan. Label `terverifikasi` hanya untuk profil
// yang punya fixture walk nyata di repo test — saat ini BELUM ADA, jadi semua
// berlabel belum terverifikasi sampai fixture masuk (keputusan tertutup #25;
// GPON tidak diklaim didukung).
func BuiltinProfiles() map[string]ProfileOID {
	return map[string]ProfileOID{
		"hsgq-epon": {
			Key: "hsgq-epon", Label: "HSGQ EPON", MaxONUs: 128,
			// OID dasar EPON HSGQ umum untuk scan; walk nyata di perangkat
			// menentukan kecocokan, bukan klaim ini.
			OIDs: map[string]string{
				"sn": "1.3.6.1.4.1.34541.3.1.1.1.2", "mac": "1.3.6.1.4.1.34541.3.1.1.1.3",
				"name": "1.3.6.1.4.1.34541.3.1.1.1.4", "ip": "1.3.6.1.4.1.34541.3.1.1.1.5",
			},
			StatusOID: "1.3.6.1.4.1.34541.3.1.1.1.6",
			Notes:     "profil EPON keluarga HSGQ; fixture walk belum masuk repo",
		},
		"hioso-epon": {Key: "hioso-epon", Label: "HIOSO EPON", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.5875.800.3.1.1.2", "mac": "1.3.6.1.4.1.5875.800.3.1.1.3", "name": "1.3.6.1.4.1.5875.800.3.1.1.4", "ip": "1.3.6.1.4.1.5875.800.3.1.1.5"},
			StatusOID: "1.3.6.1.4.1.5875.800.3.1.1.6", Notes: "fixture belum masuk repo"},
		"bdcom": {Key: "bdcom", Label: "BDCOM", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.332.11.3.1.1.2", "mac": "1.3.6.1.4.1.332.11.3.1.1.3", "name": "1.3.6.1.4.1.332.11.3.1.1.4", "ip": "1.3.6.1.4.1.332.11.3.1.1.5"},
			StatusOID: "1.3.6.1.4.1.332.11.3.1.1.6", Notes: "fixture belum masuk repo"},
		"vsol": {Key: "vsol", Label: "VSOL", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.52642.3.1.1.1.2", "mac": "1.3.6.1.4.1.52642.3.1.1.1.3", "name": "1.3.6.1.4.1.52642.3.1.1.1.4", "ip": "1.3.6.1.4.1.52642.3.1.1.1.5"},
			StatusOID: "1.3.6.1.4.1.52642.3.1.1.1.6", Notes: "fixture belum masuk repo"},
		"cdata": {Key: "cdata", Label: "C-Data", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.58027.3.1.1.1.2", "mac": "1.3.6.1.4.1.58027.3.1.1.1.3", "name": "1.3.6.1.4.1.58027.3.1.1.1.4", "ip": "1.3.6.1.4.1.58027.3.1.1.1.5"},
			StatusOID: "1.3.6.1.4.1.58027.3.1.1.1.6", Notes: "fixture belum masuk repo"},
		"fiberhome": {Key: "fiberhome", Label: "Fiberhome GPON", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.5875.425.2.1.1.2", "mac": "1.3.6.1.4.1.5875.425.2.1.1.3", "name": "1.3.6.1.4.1.5875.425.2.1.1.4", "ip": "1.3.6.1.4.1.5875.425.2.1.1.5"},
			StatusOID: "1.3.6.1.4.1.5875.425.2.1.1.6", Notes: "GPON: tidak diklaim didukung sampai fixture walk nyata"},
		"generic": {Key: "generic", Label: "Generic", MaxONUs: 128,
			OIDs: map[string]string{}, StatusOID: "", Notes: "profil kosong untuk custom_oid_json per OLT"},
	}
}

// ProfileVerifiedLabel label verifikasi yang selalu jujur di UI.
func ProfileVerifiedLabel(p ProfileOID) string {
	if p.Verified {
		return "terverifikasi"
	}
	return "belum terverifikasi"
}

// ProfileDisplayLabel label profil + status verifikasi untuk UI.
func ProfileDisplayLabel(p ProfileOID) string {
	base := p.Label
	if base == "" {
		base = p.Key
	}
	return base + " (" + ProfileVerifiedLabel(p) + ")"
}

// MergeProfile menggabungkan profil bawaan dengan custom_oid_json per OLT.
// custom_oid_json berisi map field->OID; kunci "reboot_oid" tidak ikut walk.
func MergeProfile(base ProfileOID, customJSON string) ProfileOID {
	out := base
	out.OIDs = map[string]string{}
	for k, v := range base.OIDs {
		out.OIDs[k] = v
	}
	if strings.TrimSpace(customJSON) == "" {
		return out
	}
	var custom map[string]string
	if err := json.Unmarshal([]byte(customJSON), &custom); err != nil {
		return out
	}
	for k, v := range custom {
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "" || v == "" || k == "reboot_oid" {
			continue
		}
		if k == "status" || k == "online" {
			out.StatusOID = v
			continue
		}
		out.OIDs[k] = v
	}
	if len(out.OIDs) > 0 {
		out.Verified = false // custom selalu belum terverifikasi
		out.Label = base.Label + " + custom"
	}
	return out
}

// CustomRebootOID membaca reboot_oid dari custom_oid_json.
func CustomRebootOID(customJSON string) string {
	if strings.TrimSpace(customJSON) == "" {
		return ""
	}
	var custom map[string]string
	if err := json.Unmarshal([]byte(customJSON), &custom); err != nil {
		return ""
	}
	for k, v := range custom {
		if strings.EqualFold(strings.TrimSpace(k), "reboot_oid") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ProfileProbe hasil scan 1 profil bawaan.
type ProfileProbe struct {
	ProfileKey    string `json:"profile_key"`
	Label         string `json:"label"`
	VerifiedLabel string `json:"verified_label"`
	Responds      bool   `json:"responds"`
	OIDCount      int    `json:"oid_count"`
	Sample        string `json:"sample"`
	MaskedError   string `json:"masked_error,omitempty"`
}

// OIDSubtree hasil deepscan: subtree + contoh nilai.
type OIDSubtree struct {
	OID         string `json:"oid"`
	Count       int    `json:"count"`
	SampleOID   string `json:"sample_oid"`
	SampleValue string `json:"sample_value"`
}

// OLTClient antarmuka klien SNMP (kontrak §12.11).
type OLTClient interface {
	Test(ctx context.Context, host string, port int, version, community string) (SysInfo, error)
	WalkONU(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) ([]ONUReading, error)
}

// SNMPClient implementasi gosnmp: SNMP v1/v2c UDP saja (keputusan Bab 8.4).
type SNMPClient struct {
	Timeout time.Duration
	Retries int
}

func (c SNMPClient) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 5 * time.Second
}

func (c SNMPClient) retries() int {
	if c.Retries >= 0 && c.Timeout > 0 {
		return c.Retries
	}
	if c.Retries > 0 {
		return c.Retries
	}
	return 1
}

func (c SNMPClient) dial(host string, port int, version, community string) (*gosnmp.GoSNMP, error) {
	if host == "" || port < 1 || port > 65535 {
		return nil, fmt.Errorf("alamat OLT tidak valid")
	}
	if strings.TrimSpace(community) == "" {
		return nil, fmt.Errorf("community SNMP kosong")
	}
	g := &gosnmp.GoSNMP{
		Target: host, Port: uint16(port), Community: community,
		Timeout: c.timeout(), Retries: c.retries(), MaxOids: 60,
	}
	switch version {
	case "v1":
		g.Version = gosnmp.Version1
	default:
		g.Version = gosnmp.Version2c
	}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("snmp connect %s: %w", host, err)
	}
	return g, nil
}

// Test GET sysDescr, sysName, sysUpTime.
func (c SNMPClient) Test(ctx context.Context, host string, port int, version, community string) (SysInfo, error) {
	if err := ctx.Err(); err != nil {
		return SysInfo{}, err
	}
	g, err := c.dial(host, port, version, community)
	if err != nil {
		return SysInfo{}, err
	}
	defer g.Conn.Close()
	oids := []string{"1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.1.3.0"}
	pkt, err := g.Get(oids)
	if err != nil {
		return SysInfo{}, fmt.Errorf("snmp get sysInfo: %w", err)
	}
	if pkt == nil || len(pkt.Variables) == 0 {
		return SysInfo{}, fmt.Errorf("snmp tidak menjawab")
	}
	var si SysInfo
	for i, v := range pkt.Variables {
		if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.EndOfMibView {
			continue
		}
		switch i {
		case 0:
			si.SysDescr = pduValueString(v)
		case 1:
			si.SysName = pduValueString(v)
		case 2:
			si.SysUpTime = pduValueString(v)
		}
	}
	return si, nil
}

// errWalkLimit walk melewati batas OID — OLT sync gagal, bukan walk sebagian.
var errWalkLimit = fmt.Errorf("walk melewati batas OID")

// walkField membaca 1 kolom tabel (base OID) terbatas maxOIDs.
func walkField(ctx context.Context, g *gosnmp.GoSNMP, base string, maxOIDs int, read *int, fn func(index string, pdu gosnmp.SnmpPDU) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base = strings.TrimSuffix(strings.TrimSpace(base), ".")
	if base == "" {
		return nil
	}
	return g.Walk(base, func(pdu gosnmp.SnmpPDU) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		*read++
		if *read > maxOIDs {
			return errWalkLimit
		}
		if pdu.Type == gosnmp.NoSuchObject || pdu.Type == gosnmp.NoSuchInstance || pdu.Type == gosnmp.EndOfMibView {
			return nil
		}
		return fn(indexAfterBase(pdu.Name, base), pdu)
	})
}

// indexAfterBase mengambil indeks baris sesudah base OID (bukan hanya segmen
// terakhir) supaya tabel multi-level tetap unik.
func indexAfterBase(name, base string) string {
	name = strings.TrimPrefix(name, ".")
	base = strings.TrimPrefix(base, ".")
	if strings.HasPrefix(name, base+".") {
		return name[len(base)+1:]
	}
	return lastOIDSegment(name)
}

// WalkONU me-walk tabel profil, terbatas maxOIDs; hasil sebagian tidak pernah
// diterapkan (§12.11).
func (c SNMPClient) WalkONU(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) ([]ONUReading, error) {
	if len(profile.OIDs) == 0 && profile.StatusOID == "" {
		return nil, fmt.Errorf("profil %s tidak punya pemetaan OID; jalankan scan/deepscan dan simpan custom_oid_json", profile.Key)
	}
	if maxOIDs <= 0 {
		maxOIDs = 20000
	}
	g, err := c.dial(host, port, version, community)
	if err != nil {
		return nil, err
	}
	defer g.Conn.Close()
	type raw struct {
		vals map[string]string
	}
	rows := map[string]*raw{}
	read := 0
	getRow := func(idx string) *raw {
		r := rows[idx]
		if r == nil {
			r = &raw{vals: map[string]string{}}
			rows[idx] = r
		}
		return r
	}
	for field, base := range profile.OIDs {
		f := field
		err := walkField(ctx, g, base, maxOIDs, &read, func(idx string, pdu gosnmp.SnmpPDU) error {
			getRow(idx).vals[f] = pduValueString(pdu)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if profile.StatusOID != "" {
		err := walkField(ctx, g, profile.StatusOID, maxOIDs, &read, func(idx string, pdu gosnmp.SnmpPDU) error {
			getRow(idx).vals["status"] = pduValueString(pdu)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	idxKeys := make([]string, 0, len(rows))
	for idx := range rows {
		idxKeys = append(idxKeys, idx)
	}
	sort.Strings(idxKeys)
	var out []ONUReading
	for _, idx := range idxKeys {
		r := rows[idx]
		rd := ONUReading{
			Index: idx,
			SN:    strings.TrimSpace(r.vals["sn"]),
			MAC:   normalizeONUMAC(r.vals["mac"]),
			Name:  strings.TrimSpace(r.vals["name"]),
			IP:    strings.TrimSpace(r.vals["ip"]),
		}
		rd.Online = parseOnlineStatus(firstNonEmpty(r.vals["status"], r.vals["online"]))
		rd.RxDbmX10 = parseDbmX10(r.vals["rx"])
		rd.TxDbmX10 = parseDbmX10(r.vals["tx"])
		rd.DistanceM = parseOptInt(r.vals["distance"])
		out = append(out, rd)
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func normalizeONUMAC(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	clean := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(s)
	if len(clean) == 12 && isHex(clean) {
		mac := ParseHexMAC(strings.ToUpper(clean))
		return mac
	}
	if strings.Count(s, ":") == 5 {
		return strings.ToUpper(s)
	}
	return s
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func parseOnlineStatus(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "working", "online", "up", "active":
		return true
	}
	return false
}

func parseDbmX10(v string) *int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "dBm"), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	var x int
	if math.Abs(f) <= 60 {
		x = int(math.Round(f * 10))
	} else {
		x = int(math.Round(f))
	}
	if x < -500 || x > 100 {
		return nil
	}
	return &x
}

func parseOptInt(v string) *int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(v, "m"), 64)
	if err != nil || math.IsNaN(f) || f < 0 {
		return nil
	}
	x := int(math.Round(f))
	return &x
}

// Scan mencoba profil bawaan satu per satu dengan walk terbatas; hasil tidak
// mengubah label terverifikasi dan tidak menyimpan apa pun.
func (c SNMPClient) Scan(ctx context.Context, host string, port int, version, community string, maxOIDs int) ([]ProfileProbe, error) {
	profiles := BuiltinProfiles()
	keys := make([]string, 0, len(profiles))
	for k := range profiles {
		if k != "generic" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []ProfileProbe
	probe := func() error {
		for _, k := range keys {
			if err := ctx.Err(); err != nil {
				return err
			}
			p := profiles[k]
			pr := ProfileProbe{ProfileKey: p.Key, Label: p.Label, VerifiedLabel: ProfileVerifiedLabel(p), OIDCount: len(p.OIDs)}
			g, err := c.dial(host, port, version, community)
			if err != nil {
				pr.MaskedError = "snmp tidak terjangkau"
				out = append(out, pr)
				return err
			}
			limited := 25
			if maxOIDs > 0 && maxOIDs < limited {
				limited = maxOIDs
			}
			read := 0
			found := false
			for field, base := range p.OIDs {
				_ = field
				err := walkField(ctx, g, base, limited, &read, func(idx string, pdu gosnmp.SnmpPDU) error {
					if !found {
						found = true
						pr.Sample = pduValueString(pdu)
					}
					return nil
				})
				if found || err != nil {
					break
				}
			}
			if !found && p.StatusOID != "" {
				_ = walkField(ctx, g, p.StatusOID, limited, &read, func(idx string, pdu gosnmp.SnmpPDU) error {
					if !found {
						found = true
						pr.Sample = pduValueString(pdu)
					}
					return nil
				})
			}
			g.Conn.Close()
			pr.Responds = found
			if !found {
				pr.MaskedError = "tidak menjawab"
			}
			out = append(out, pr)
		}
		return nil
	}
	// Hormati ctx: goroutine dibatasi timeout bila Walk menggantung.
	done := make(chan error, 1)
	go func() { done <- probe() }()
	select {
	case err := <-done:
		return out, err
	case <-ctx.Done():
		return out, ctx.Err()
	}
}

// DeepScan me-walk subtree terbatas dari baseOID (default enterprise) dan
// mengelompokkan hasil menjadi daftar subtree + contoh nilai.
func (c SNMPClient) DeepScan(ctx context.Context, host string, port int, version, community, baseOID string, maxOIDs int) ([]OIDSubtree, error) {
	if maxOIDs <= 0 {
		maxOIDs = 20000
	}
	baseOID = strings.TrimSuffix(strings.TrimSpace(baseOID), ".")
	if baseOID == "" {
		baseOID = "1.3.6.1.4.1"
	}
	g, err := c.dial(host, port, version, community)
	if err != nil {
		return nil, err
	}
	defer g.Conn.Close()
	subs := map[string]*OIDSubtree{}
	read := 0
	type item struct {
		name string
		val  string
	}
	var items []item
	err = g.Walk(baseOID, func(pdu gosnmp.SnmpPDU) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		read++
		if read > maxOIDs {
			return errWalkLimit
		}
		if pdu.Type == gosnmp.NoSuchObject || pdu.Type == gosnmp.NoSuchInstance || pdu.Type == gosnmp.EndOfMibView {
			return nil
		}
		items = append(items, item{name: strings.TrimPrefix(pdu.Name, "."), val: pduValueString(pdu)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		sub := subtreeKey(it.name)
		s := subs[sub]
		if s == nil {
			s = &OIDSubtree{OID: sub}
			subs[sub] = s
		}
		s.Count++
		if s.SampleOID == "" {
			s.SampleOID = it.name
			s.SampleValue = it.val
			if len(s.SampleValue) > 120 {
				s.SampleValue = s.SampleValue[:120]
			}
		}
	}
	out := make([]OIDSubtree, 0, len(subs))
	for _, s := range subs {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OID < out[j].OID })
	return out, nil
}

// subtreeKey membuang 2 segmen indeks terakhir untuk mengelompokkan tabel.
func subtreeKey(oid string) string {
	parts := strings.Split(oid, ".")
	if len(parts) > 3 {
		parts = parts[:len(parts)-2]
	}
	return strings.Join(parts, ".")
}

// RebootONU mengirim SNMP SET integer 1 ke rebootOID. Hanya dipanggil bila
// FEATURE_ONU_REBOOT=true dan community tulis tersedia; tidak ada retry.
func (c SNMPClient) RebootONU(ctx context.Context, host string, port int, version, communityWrite, rebootOID string) error {
	if strings.TrimSpace(rebootOID) == "" {
		return fmt.Errorf("OID reboot belum dipetakan di custom_oid_json")
	}
	if strings.TrimSpace(communityWrite) == "" {
		return fmt.Errorf("community tulis kosong")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g, err := c.dial(host, port, version, communityWrite)
	if err != nil {
		return err
	}
	defer g.Conn.Close()
	pdus := []gosnmp.SnmpPDU{{Name: strings.TrimPrefix(rebootOID, "."), Type: gosnmp.Integer, Value: 1}}
	pkt, err := g.Set(pdus)
	if err != nil {
		return fmt.Errorf("snmp set reboot: %w", err)
	}
	if pkt == nil || len(pkt.Variables) == 0 || pkt.Error != gosnmp.NoError {
		return fmt.Errorf("snmp set reboot ditolak OLT")
	}
	return nil
}

// pduValueString mengubah nilai PDU SNMP menjadi string polos.
func pduValueString(v gosnmp.SnmpPDU) string {
	switch v.Type {
	case gosnmp.OctetString:
		if b, ok := v.Value.([]byte); ok {
			if len(b) == 6 {
				return ParseHexMAC(fmt.Sprintf("%x", b))
			}
			return strings.TrimRight(string(b), "\x00")
		}
	case gosnmp.Integer:
		if n, ok := v.Value.(int); ok {
			return strconv.Itoa(n)
		}
	case gosnmp.Counter32, gosnmp.Gauge32, gosnmp.TimeTicks, gosnmp.Counter64:
		return fmt.Sprint(v.Value)
	case gosnmp.ObjectIdentifier:
		return fmt.Sprint(v.Value)
	}
	if v.Value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v.Value))
}

// lastOIDSegment mengambil segmen OID terakhir.
func lastOIDSegment(oid string) string {
	oid = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(oid), "."), ".")
	if i := strings.LastIndex(oid, "."); i >= 0 {
		return oid[i+1:]
	}
	return oid
}

// ParseHexMAC konversi hex ke bentuk AA:BB:CC:DD:EE:FF bila 6 byte.
func ParseHexMAC(b string) string {
	if len(b) != 12 {
		return b
	}
	up := strings.ToUpper(b)
	var out string
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			out += ":"
		}
		out += up[i : i+2]
	}
	return out
}

// Diag ringkas: sysInfo dan hitungan ONU per profil (§12.11).
type OLTDiag struct {
	SysInfo       SysInfo
	ONUCount      int
	ProfilKey     string
	VerifiedLabel string
	PerProfile    map[string]int
}

// Diag jalankan test + hitung walk terbatas untuk admin-only diag (§12.11).
func (c SNMPClient) Diag(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) (OLTDiag, error) {
	si, err := c.Test(ctx, host, port, version, community)
	if err != nil {
		return OLTDiag{}, err
	}
	onus, werr := c.WalkONU(ctx, host, port, version, community, profile, maxOIDs)
	diag := OLTDiag{
		SysInfo: si, ONUCount: len(onus), ProfilKey: profile.Key,
		VerifiedLabel: ProfileVerifiedLabel(profile),
		PerProfile:    map[string]int{profile.Key: len(onus)},
	}
	if werr != nil {
		return diag, nil // sysInfo tetap berguna; hitungan 0 bila walk gagal
	}
	return diag, nil
}

var _ = time.Second

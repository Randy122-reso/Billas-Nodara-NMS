package monitoring

import (
	"context"
	"fmt"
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
			Key: "hsgq-epon", Label: "HSGQ EPON (belum terverifikasi)", MaxONUs: 128,
			// OID dasar EPON HSGQ umum untuk scan; walk nyata di perangkat
			// menentukan kecocokan, bukan klaim ini.
			OIDs: map[string]string{
				"sn": "1.3.6.1.4.1.34541.3.1.1.1.2", "mac": "1.3.6.1.4.1.34541.3.1.1.1.3",
				"name": "1.3.6.1.4.1.34541.3.1.1.1.4", "ip": "1.3.6.1.4.1.34541.3.1.1.1.5",
			},
			StatusOID: "1.3.6.1.4.1.34541.3.1.1.1.6",
			Notes:     "profil EPON keluarga HSGQ; fixture walk belum masuk repo",
		},
		"hioso-epon": {Key: "hioso-epon", Label: "HIOSO EPON (belum terverifikasi)", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.5875.800.3.1.1.2", "mac": "1.3.6.1.4.1.5875.800.3.1.1.3", "name": "1.3.6.1.4.1.5875.800.3.1.1.4", "ip": "1.3.6.1.4.1.5875.800.3.1.1.5"},
			StatusOID: "1.3.6.1.4.1.5875.800.3.1.1.6", Notes: "fixture belum masuk repo"},
		"bdcom": {Key: "bdcom", Label: "BDCOM (belum terverifikasi)", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.332.11.3.1.1.2", "mac": "1.3.6.1.4.1.332.11.3.1.1.3", "name": "1.3.6.1.4.1.332.11.3.1.1.4", "ip": "1.3.6.1.4.1.332.11.3.1.1.5"},
			StatusOID: "1.3.6.1.4.1.332.11.3.1.1.6", Notes: "fixture belum masuk repo"},
		"vsol": {Key: "vsol", Label: "VSOL (belum terverifikasi)", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.52642.3.1.1.1.2", "mac": "1.3.6.1.4.1.52642.3.1.1.1.3", "name": "1.3.6.1.4.1.52642.3.1.1.1.4", "ip": "1.3.6.1.4.1.52642.3.1.1.1.5"},
			StatusOID: "1.3.6.1.4.1.52642.3.1.1.1.6", Notes: "fixture belum masuk repo"},
		"cdata": {Key: "cdata", Label: "C-Data (belum terverifikasi)", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.58027.3.1.1.1.2", "mac": "1.3.6.1.4.1.58027.3.1.1.1.3", "name": "1.3.6.1.4.1.58027.3.1.1.1.4", "ip": "1.3.6.1.4.1.58027.3.1.1.1.5"},
			StatusOID: "1.3.6.1.4.1.58027.3.1.1.1.6", Notes: "fixture belum masuk repo"},
		"fiberhome": {Key: "fiberhome", Label: "Fiberhome GPON (belum terverifikasi)", MaxONUs: 128,
			OIDs:      map[string]string{"sn": "1.3.6.1.4.1.5875.425.2.1.1.2", "mac": "1.3.6.1.4.1.5875.425.2.1.1.3", "name": "1.3.6.1.4.1.5875.425.2.1.1.4", "ip": "1.3.6.1.4.1.5875.425.2.1.1.5"},
			StatusOID: "1.3.6.1.4.1.5875.425.2.1.1.6", Notes: "GPON: tidak diklaim didukung sampai fixture walk nyata"},
		"generic": {Key: "generic", Label: "Generic (belum terverifikasi)", MaxONUs: 128,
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

// OLTClient antarmuka klien SNMP (kontrak §12.11).
type OLTClient interface {
	Test(ctx context.Context, host string, port int, version, community string) (SysInfo, error)
	WalkONU(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) ([]ONUReading, error)
}

// SNMPClient implementasi gosnmp: SNMP v1/v2c UDP saja (keputusan Bab 8.4).
type SNMPClient struct{}

func dialSNMP(host string, port int, version, community string, timeout time.Duration) (*gosnmp.GoSNMP, error) {
	g := &gosnmp.GoSNMP{
		Target: host, Port: uint16(port), Community: community,
		Timeout: timeout, Retries: 1, MaxOids: 60,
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
func (SNMPClient) Test(ctx context.Context, host string, port int, version, community string) (SysInfo, error) {
	g, err := dialSNMP(host, port, version, community, 5*time.Second)
	if err != nil {
		return SysInfo{}, err
	}
	defer g.Conn.Close()
	oids := []string{"1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.1.3.0"}
	pkt, err := g.Get(oids)
	if err != nil {
		return SysInfo{}, err
	}
	var si SysInfo
	for i, v := range pkt.Variables {
		switch i {
		case 0:
			si.SysDescr = fmt.Sprint(v.Value)
		case 1:
			si.SysName = fmt.Sprint(v.Value)
		case 2:
			si.SysUpTime = fmt.Sprint(v.Value)
		}
	}
	return si, nil
}

// errWalkLimit walk melewati batas OID — OLT sync gagal, bukan walk sebagian.
var errWalkLimit = fmt.Errorf("walk melewati batas OID")

// WalkONU me-walk tabel profil, terbatas maxOIDs; hasil sebagian tidak pernah
// diterapkan (§12.11).
func (SNMPClient) WalkONU(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) ([]ONUReading, error) {
	g, err := dialSNMP(host, port, version, community, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer g.Conn.Close()
	if len(profile.OIDs) == 0 {
		return nil, fmt.Errorf("profil %s tidak punya pemetaan OID; jalankan scan/deepscan dan simpan custom_oid_json", profile.Key)
	}
	type raw struct {
		index string
		vals  map[string]string
	}
	rows := map[string]*raw{}
	read := 0
	for field, base := range profile.OIDs {
		err := g.Walk(base, func(pdu gosnmp.SnmpPDU) error {
			read++
			if read > maxOIDs {
				return errWalkLimit
			}
			idx := lastOIDSegment(pdu.Name)
			r := rows[idx]
			if r == nil {
				r = &raw{index: idx, vals: map[string]string{}}
				rows[idx] = r
			}
			r.vals[field] = pduValueString(pdu)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var out []ONUReading
	for idx, r := range rows {
		out = append(out, ONUReading{
			Index: idx,
			SN:    r.vals["sn"], MAC: r.vals["mac"], Name: r.vals["name"], IP: r.vals["ip"],
			Online: r.vals["status"] == "1" || r.vals["online"] == "1" || r.vals["online"] == "working",
		})
	}
	return out, nil
}

func lastOIDSegment(oid string) string {
	for i := len(oid) - 1; i >= 0; i-- {
		if oid[i] == '.' {
			return oid[i+1:]
		}
	}
	return oid
}

func pduValueString(pdu gosnmp.SnmpPDU) string {
	switch v := pdu.Value.(type) {
	case string:
		return v
	case []byte:
		return fmt.Sprintf("%x", v) // MAC/SN byte string hex
	default:
		return fmt.Sprint(v)
	}
}

// ParseHexMAC konversi hex ke bentuk AA:BB:CC:DD:EE:FF bila 6 byte.
func ParseHexMAC(b string) string {
	if len(b) != 12 {
		return b
	}
	var out string
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			out += ":"
		}
		out += b[i : i+2]
	}
	return out
}

// Diag ringkas: sysInfo ter-mask dan hitungan ONU per profil (§12.11).
type OLTDiag struct {
	SysInfo    SysInfo
	ONUCount   int
	ProfilKey  string
	VerifiedLabel string
}

// Diag jalankan test + hitung walk terbatas untuk admin-only diag (§12.11).
func (c SNMPClient) Diag(ctx context.Context, host string, port int, version, community string, profile ProfileOID, maxOIDs int) (OLTDiag, error) {
	si, err := c.Test(ctx, host, port, version, community)
	if err != nil {
		return OLTDiag{}, err
	}
	onus, err := c.WalkONU(ctx, host, port, version, community, profile, maxOIDs)
	if err != nil {
		return OLTDiag{SysInfo: si}, err
	}
	return OLTDiag{SysInfo: si, ONUCount: len(onus), ProfilKey: profile.Key, VerifiedLabel: ProfileVerifiedLabel(profile)}, nil
}

var _ = time.Second

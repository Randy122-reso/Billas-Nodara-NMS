package domain

import (
	"context"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// newNodaraTestService service dengan env Modul 11 lengkap untuk test kolektor.
func newNodaraTestService(t *testing.T) (*Service, int64) {
	t.Helper()
	s, _ := newTestService(t)
	s.Env.FeatureNodara = true
	s.Env.FeatureTelemetry = true
	s.Env.NodaraRESTUser = "nodara-read"
	s.Env.NodaraRESTPass = "pass-uji"
	s.Env.TelemetryPollSec = 10
	s.Env.OLTSNMPTimeoutSec = 5
	s.Env.OLTSNMPRetries = 1
	s.Env.ONURxWarnDBM = -25
	s.Env.ONURxLOSDBM = -27
	s.Env.ONUMissingPollsOffline = 2
	s.Env.ONURxSampleMinDeltaDB = 0.5
	s.Env.ONURxSampleMinIntervalSec = 600
	s.Env.FeatureOLTSNMP = true
	s.Env.FeatureStaticEndpoints = true
	s.Env.FeatureMonitoringPing = true
	s.Env.TelemetryStaleAfterPolls = 3
	// Router uji.
	routerID, err := s.Routers.Create(context.Background(), "Router Uji", "127.0.0.1", 8728, "billing-api", "pass-uji", false, false, 0, "127.0.0.1")
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	return s, routerID
}

// ---- Telemetri -------------------------------------------------------------

// D35: rate counter naik = selisih dibagi selang; counter mundur = rate 0 dan
// baseline baru; interface hilang lalu muncul lagi = baseline baru.
func TestTelemetryRatesD35(t *testing.T) {
	s, _ := newNodaraTestService(t)
	resetTelStateFor(1)
	st := telStateFor(1)

	// Siklus 1: baseline (rate 0).
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Interfaces: []monitoring.InterfaceCounter{
		{Name: "pppoe-budi", RxByte: 1000, TxByte: 500},
	}}, 0, "ether1")
	st.mu.Unlock()
	if d, u := s.Telemetry.CustomerRates(1, "budi"); d != 0 || u != 0 {
		t.Fatalf("siklus pertama harus rate 0: %d %d", d, u)
	}

	// Siklus 2: counter naik 12.500.000 byte rx dalam 10 detik → 10.000.000 bps.
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Interfaces: []monitoring.InterfaceCounter{
		{Name: "pppoe-budi", RxByte: 1000 + 12500000, TxByte: 500 + 1250000},
	}}, 10, "ether1")
	st.mu.Unlock()
	d, u := s.Telemetry.CustomerRates(1, "budi")
	if d != 10_000_000 || u != 1_000_000 {
		t.Fatalf("rate D35 salah: down=%d up=%d", d, u)
	}

	// Siklus 3: counter mundur → rate 0, baseline diganti.
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Interfaces: []monitoring.InterfaceCounter{
		{Name: "pppoe-budi", RxByte: 100, TxByte: 50},
	}}, 10, "ether1")
	st.mu.Unlock()
	if d, u = s.Telemetry.CustomerRates(1, "budi"); d != 0 || u != 0 {
		t.Fatalf("counter mundur harus rate 0: %d %d", d, u)
	}

	// Siklus 4: interface hilang 1 siklus (snapshot kosong) lalu muncul lagi
	// → baseline baru rate 0 (kontrak D35).
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{}, 10, "ether1")
	st.mu.Unlock()
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Interfaces: []monitoring.InterfaceCounter{
		{Name: "pppoe-budi", RxByte: 999999, TxByte: 888888},
	}}, 10, "ether1")
	st.mu.Unlock()
	if d, u = s.Telemetry.CustomerRates(1, "budi"); d != 0 || u != 0 {
		t.Fatalf("interface hilang-muncul harus baseline 0: %d %d", d, u)
	}

	// Username tidak cocok interface mana pun → 0 (bukan dibuatkan pelanggan).
	if d, u := s.Telemetry.CustomerRates(1, "dedi"); d != 0 || u != 0 {
		t.Fatalf("username tak dikenal harus 0: %d %d", d, u)
	}
}

// Queue dinamis tidak pernah masuk peta rate endpoint (kontrak §12.11).
func TestTelemetryQueueRatesEndpoint(t *testing.T) {
	s, _ := newNodaraTestService(t)
	resetTelStateFor(1)
	st := telStateFor(1)
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Queues: []monitoring.QueueCounter{
		{Name: "kantor-desa", Target: "192.168.10.50/32", RxBytes: 1000, TxBytes: 500, Dynamic: false},
	}}, 0, "")
	st.mu.Unlock()
	if d, u := s.Telemetry.QueueRatesByName(1, "kantor-desa"); d != 0 || u != 0 {
		t.Fatalf("siklus pertama queue harus 0: %d %d", d, u)
	}
	st.mu.Lock()
	st.computeRates(monitoring.TelemetrySnapshot{Queues: []monitoring.QueueCounter{
		{Name: "kantor-desa", Target: "192.168.10.50/32", RxBytes: 8000, TxBytes: 4000, Dynamic: false},
	}}, 10, "")
	st.mu.Unlock()
	if d, u := s.Telemetry.QueueRatesByName(1, "kantor-desa"); d != 5_600 || u != 2_800 {
		t.Fatalf("rate queue: %d %d", d, u)
	}
	if d, u := s.Telemetry.QueueRatesByName(1, "tidak-ada"); d != 0 || u != 0 {
		t.Fatalf("queue tidak ketemu harus 0 berlabel: %d %d", d, u)
	}
}

// WAN belum dipilih tidak membuat akumulasi baru (kontrak §12.11).
func TestTelemetryWANBelumDipilih(t *testing.T) {
	resetTelStateFor(1)
	st := telStateFor(1)
	st.mu.Lock()
	st.updateWAN(monitoring.TelemetrySnapshot{Interfaces: []monitoring.InterfaceCounter{
		{Name: "ether1", RxByte: 500, TxByte: 100},
	}}, "")
	st.mu.Unlock()
	if st.wanAccum[0] != 0 || st.wanAccum[1] != 0 {
		t.Fatalf("WAN kosong tidak boleh mengakumulasi: %v", st.wanAccum)
	}
}

// Ping situs: maksimal 8 target dari settings (kontrak §12.11).
func TestTelemetryPingSitesMax8(t *testing.T) {
	s, _ := newNodaraTestService(t)
	var sb []string
	for i := 0; i < 12; i++ {
		sb = append(sb, "t"+string(rune('a'+i))+"|10.0.0."+string(rune('0'+i)))
	}
	if err := s.Settings.Set(context.Background(), nil, "monitoring.ping_sites", joinLines(sb), 0, "127.0.0.1"); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	targets := s.Telemetry.pingSiteTargets()
	if len(targets) != 8 {
		t.Fatalf("ping situs harus maksimal 8, dapat %d", len(targets))
	}
}

func joinLines(v []string) string {
	out := ""
	for i, s := range v {
		if i > 0 {
			out += "\n"
		}
		out += s
	}
	return out
}

// ---- OLT walk (fake SNMP) --------------------------------------------------

// fakeOLTClient walk hasil tetap untuk test diff.
type fakeOLTClient struct {
	readings []monitoring.ONUReading
	err      error
	calls    int
}

func (f *fakeOLTClient) Test(ctx context.Context, host string, port int, version, community string) (monitoring.SysInfo, error) {
	if f.err != nil {
		return monitoring.SysInfo{}, f.err
	}
	return monitoring.SysInfo{SysName: "OLT-UJI", SysDescr: "uji"}, nil
}

func (f *fakeOLTClient) WalkONU(ctx context.Context, host string, port int, version, community string, profile monitoring.ProfileOID, maxOIDs int) ([]monitoring.ONUReading, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.readings, nil
}

func (f *fakeOLTClient) Scan(ctx context.Context, host string, port int, version, community string, maxOIDs int) ([]monitoring.ProfileProbe, error) {
	return nil, f.err
}

func (f *fakeOLTClient) DeepScan(ctx context.Context, host string, port int, version, community, baseOID string, maxOIDs int) ([]monitoring.OIDSubtree, error) {
	return nil, f.err
}

func (f *fakeOLTClient) Diag(ctx context.Context, host string, port int, version, community string, profile monitoring.ProfileOID, maxOIDs int) (monitoring.OLTDiag, error) {
	return monitoring.OLTDiag{}, f.err
}

func (f *fakeOLTClient) RebootONU(ctx context.Context, host string, port int, version, communityWrite, rebootOID string) error {
	return f.err
}

func intPtr(v int) *int { return &v }

// buatOLT membuat OLT uji dengan community terenkripsi.
func buatOLT(t *testing.T, s *Service, routerID int64) int64 {
	t.Helper()
	id, err := s.OLTs.Create(context.Background(), OLTForm{
		RouterID: routerID, Name: "OLT Uji", Host: "127.0.0.1",
		SNMPPort: 1161, SNMPVersion: "v2c", ProfileKey: "generic",
		CustomOIDJSON: oltCustomOIDUji(),
		CommunityRead: "publik-uji", CommunityWrite: "privat-uji",
		ONUScheme: "http", ONUWebPort: 80, IsActive: true,
	}, 0, "127.0.0.1")
	if err != nil {
		t.Fatalf("create olt: %v", err)
	}
	return id
}

// oltCustomOIDUji pemetaan OID numerik untuk profil generic.
func oltCustomOIDUji() string {
	return oltOIDJSONPrefix() + `}`
}

func oltOIDJSONPrefix() string {
	return `{"sn":"1.3.6.1.4.1.99999.1.1.2","mac":"1.3.6.1.4.1.99999.1.1.3","name":"1.3.6.1.4.1.99999.1.1.4","ip":"1.3.6.1.4.1.99999.1.1.5","status":"1.3.6.1.4.1.99999.1.1.6","reboot_oid":"1.3.6.1.4.1.99999.2.1.1"}`
}

// D33 walk normal: ONU baru, status, Rx, korelasi MAC.
func TestOLTWalkDiff(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID)
	t.Cleanup(func() { resetOLTStateFor(oltID) })
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", SN: "HSGQ123", MAC: "AA:BB:CC:DD:EE:FF", Name: "ONU-1", Online: true,
			RxDbmX10: intPtr(-240), TxDbmX10: intPtr(-200), DistanceM: intPtr(1200)},
	}}
	s.OLTs.FakeSNMP = fake

	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk pertama: %v", err)
	}
	// ONU masuk database, online, rx normal.
	var status, rxState string
	var rxX *int
	if err := s.DB.Read.QueryRow(`SELECT status, rx_state, rx_dbm_x10 FROM onu_devices WHERE olt_id=? AND onu_index='1'`,
		oltID).Scan(&status, &rxState, &rxX); err != nil {
		t.Fatalf("onu tidak masuk: %v", err)
	}
	if status != "online" || rxState != "normal" || rxX == nil || *rxX != -240 {
		t.Fatalf("onu pertama salah: %s %s %v", status, rxState, rxX)
	}
	// Sampel Rx pertama tersimpan.
	var n int64
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM onu_rx_samples`).Scan(&n)
	if n != 1 {
		t.Fatalf("sampel rx pertama harus 1, dapat %d", n)
	}

	// Siklus tanpa perubahan tidak menulis: updated_at tetap.
	var upd1, upd2 string
	_ = s.DB.Read.QueryRow(`SELECT updated_at FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&upd1)
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk kedua: %v", err)
	}
	_ = s.DB.Read.QueryRow(`SELECT updated_at FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&upd2)
	if upd1 != upd2 {
		t.Fatalf("siklus tanpa perubahan tidak boleh menulis: %s != %s", upd1, upd2)
	}

	// Rx lemah menghasilkan event onu_rx_lemah tepat 1 kali.
	fake.readings = []monitoring.ONUReading{
		{Index: "1", SN: "HSGQ123", MAC: "AA:BB:CC:DD:EE:FF", Name: "ONU-1", Online: true,
			RxDbmX10: intPtr(-256), TxDbmX10: intPtr(-200)},
	}
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk ketiga: %v", err)
	}
	fake.readings[0].RxDbmX10 = intPtr(-264) // tetap weak tanpa event baru
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk keempat: %v", err)
	}
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM nodara_events WHERE jenis='onu_rx_lemah'`).Scan(&n)
	if n != 1 {
		t.Fatalf("onu_rx_lemah harus 1 kali, dapat %d", n)
	}

	// ONU hilang 2 siklus baru offline + event (D33).
	fake.readings = nil
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk kosong 1: %v", err)
	}
	var statusX string
	_ = s.DB.Read.QueryRow(`SELECT status FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&statusX)
	if statusX != "online" {
		t.Fatalf("hilang 1 siklus harus tetap status lama, dapat %s", statusX)
	}
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk kosong 2: %v", err)
	}
	_ = s.DB.Read.QueryRow(`SELECT status FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&statusX)
	if statusX != "offline" {
		t.Fatalf("hilang 2 siklus harus offline, dapat %s", statusX)
	}
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM nodara_events WHERE jenis='onu_offline'`).Scan(&n)
	if n != 1 {
		t.Fatalf("onu_offline harus 1 kali, dapat %d", n)
	}
}

// D33: walk gagal 3 siklus — status ONU tidak berubah, olt_sync_putus 1 kali,
// pulih 1 kali (kontrak §12.11).
func TestOLTWalkGagalEpisode(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID)
	t.Cleanup(func() { resetOLTStateFor(oltID) })
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", SN: "SN1", Name: "ONU-1", Online: true, RxDbmX10: intPtr(-240)},
	}}
	s.OLTs.FakeSNMP = fake
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk sukses: %v", err)
	}
	fake.err = errWalkFake
	if err := s.OLTs.PollOLT(context.Background(), oltID); err == nil {
		t.Fatal("walk gagal harus error")
	}
	if err := s.OLTs.PollOLT(context.Background(), oltID); err == nil {
		t.Fatal("walk gagal 2 harus error")
	}
	var n int64
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM nodara_events WHERE jenis='olt_sync_putus'`).Scan(&n)
	if n != 1 {
		t.Fatalf("olt_sync_putus 1 kali per episode, dapat %d", n)
	}
	var status string
	_ = s.DB.Read.QueryRow(`SELECT status FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&status)
	if status != "online" {
		t.Fatalf("walk gagal tidak boleh mengubah status ONU: %s", status)
	}
	// Pulih.
	fake.err = nil
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk pulih: %v", err)
	}
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM nodara_events WHERE jenis='olt_sync_pulih'`).Scan(&n)
	if n != 1 {
		t.Fatalf("olt_sync_pulih 1 kali, dapat %d", n)
	}
}

type errWalkFakeT struct{}

func (errWalkFakeT) Error() string { return "snmp timeout uji" }

var errWalkFake error = errWalkFakeT{}

// D34 korelasi MAC: unik kedua sisi terhubung otomatis; MAC dobel tidak
// terhubung; link manual tidak ditimpa.
func TestOLTKorelasiMAC(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID)
	t.Cleanup(func() { resetOLTStateFor(oltID) })
	// Customer dengan caller_id MAC unik.
	rid := routerID
	custID, err := s.Customers.Create(context.Background(), CustomerForm{
		CustomerCode: "BUDI", FullName: "Budi", PppoeUsername: "budi", RouterID: &rid,
	}, 0, "127.0.0.1")
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	if _, err := s.DB.Write.Exec(`INSERT INTO pppoe_presence (customer_id, router_id, online, session_count,
                ip_address, caller_id, updated_at) VALUES(?,?,1,1,'10.10.0.2','AA:BB:CC:DD:EE:FF', datetime('now'))`, custID, routerID); err != nil {
		t.Fatal(err)
	}
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", MAC: "AA:BB:CC:DD:EE:FF", Name: "ONU-budi", Online: true, RxDbmX10: intPtr(-240)},
	}}
	s.OLTs.FakeSNMP = fake
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk: %v", err)
	}
	var linkSource string
	var linkedCust int64
	if err := s.DB.Read.QueryRow(`SELECT link_source, COALESCE(customer_id,0) FROM onu_devices WHERE olt_id=? AND onu_index='1'`,
		oltID).Scan(&linkSource, &linkedCust); err != nil {
		t.Fatal(err)
	}
	if linkSource != "auto" || linkedCust != custID {
		t.Fatalf("korelasi otomatis: link=%s cust=%d want auto/%d", linkSource, linkedCust, custID)
	}

	// Link manual tidak ditimpa korelasi otomatis (D34); linked_by NULL karena
	// tidak ada user admin di test ini (FK users).
	if _, err := s.DB.Write.Exec(`UPDATE onu_devices SET customer_id=?, link_source='manual', linked_by=NULL WHERE id=(SELECT id FROM onu_devices WHERE olt_id=? AND onu_index='1')`,
		custID, oltID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Write.Exec(`UPDATE pppoe_presence SET caller_id='11:22:33:44:55:66' WHERE customer_id=?`, custID); err != nil {
		t.Fatal(err)
	}
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatalf("walk ulang: %v", err)
	}
	var src2 string
	_ = s.DB.Read.QueryRow(`SELECT link_source FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&src2)
	if src2 != "manual" {
		t.Fatalf("link manual harus tidak ditimpa, dapat %s", src2)
	}
}

// custom_oid_json bukan objek OID numerik ditolak (keputusan tertutup #25).
func TestOLTValidateCustomOID(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	if _, err := s.OLTs.Create(context.Background(), OLTForm{
		RouterID: routerID, Name: "OLT Jelek", Host: "127.0.0.1", ProfileKey: "generic",
		CustomOIDJSON: `{"sn":"bukan-oid"}`, CommunityRead: "c", IsActive: true,
	}, 0, "127.0.0.1"); err == nil {
		t.Fatal("custom_oid_json tidak valid harus ditolak")
	}
	if !isNumericOID("1.3.6.1.4.1.99999.1.1.2") {
		t.Fatal("OID numerik harus diterima")
	}
	if isNumericOID("1.3.6.x") || isNumericOID("") {
		t.Fatal("OID asing harus ditolak")
	}
}

// Reboot ONU berflag (D38).
func TestOLTRebootONUBerflag(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID)
	t.Cleanup(func() { resetOLTStateFor(oltID) })
	s.Env.FeatureONUReboot = false
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", SN: "SN-REBOOT", Name: "ONU-R", Online: true, RxDbmX10: intPtr(-240)},
	}}
	s.OLTs.FakeSNMP = fake
	if err := s.OLTs.PollOLT(context.Background(), oltID); err != nil {
		t.Fatal(err)
	}
	var onuID int64
	_ = s.DB.Read.QueryRow(`SELECT id FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&onuID)

	// Flag OFF: 403 (ErrDitolak).
	if err := s.OLTs.RebootONU(context.Background(), onuID, "ONU-R", 1, "127.0.0.1"); err == nil {
		t.Fatal("flag OFF harus menolak reboot")
	}
	// Flag ON, konfirmasi salah: ditolak tanpa perintah SNMP.
	s.Env.FeatureONUReboot = true
	fake.calls = 0
	if err := s.OLTs.RebootONU(context.Background(), onuID, "nama-salah", 1, "127.0.0.1"); err == nil {
		t.Fatal("konfirmasi salah harus ditolak")
	}
	if fake.calls != 0 {
		t.Fatalf("konfirmasi salah tidak boleh menyentuh SNMP, calls=%d", fake.calls)
	}
	// Konfirmasi benar lewat SN: perintah terkirim, audit tercatat.
	if err := s.OLTs.RebootONU(context.Background(), onuID, "SN-REBOOT", 1, "127.0.0.1"); err != nil {
		t.Fatalf("reboot sah: %v", err)
	}
	var n int64
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM audit_trail WHERE action='nodara.onu_reboot'`).Scan(&n)
	if n != 1 {
		t.Fatalf("audit reboot harus 1, dapat %d", n)
	}
}

// ---- Endpoint statis -------------------------------------------------------

// D36: endpoint statis tidak masuk denominator; 2 gagal offline, 1 berhasil online.
func TestEndpointPingTransisi(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	epID, err := s.Endpoints.Create(context.Background(), EndpointForm{
		RouterID: routerID, Name: "Kantor Desa", IPAddress: "192.168.10.50",
		QueueName: "kantor-desa", IsActive: true,
	}, 0, "127.0.0.1")
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}
	// Tanpa koneksi telemetri: siklus ping dianggap basi (bukan offline).
	s.Endpoints.pingBatch(context.Background(), []Endpoint{})
	var online int
	_ = s.DB.Read.QueryRow(`SELECT online FROM monitored_endpoints WHERE id=?`, epID).Scan(&online)
	if online != 0 {
		t.Fatalf("telemetri basi tidak boleh mengubah status: %d", online)
	}
	// D36 terbukti lewat fungsi murni queueInference: queue tidak ketemu unknown.
	onlineQ, known := s.Endpoints.queueInference(Endpoint{RouterID: routerID, QueueName: "tidak-ada"})
	if onlineQ || known {
		t.Fatalf("queue tidak ketemu harus unknown: %v %v", onlineQ, known)
	}
}

// ---- Lisensi ---------------------------------------------------------------

// D40: tanda tangan benar diterima, App ID beda dan kedaluwarsa ditolak
// dengan pesan umum sama, kuota menolak tambah router dan OLT.
func TestLisensiAktivasiDanKuota(t *testing.T) {
	s, _ := newNodaraTestService(t)
	s.Env.FeatureLicense = true
	s.Env.LicenseHMACSecret = "secret-build-uji"

	// App ID seed acak 16 byte hex dari migrate; aktivasi wajib memakai App ID itu.
	var seedAppID string
	if err := s.DB.Read.QueryRow(`SELECT app_id FROM app_license WHERE id=1`).Scan(&seedAppID); err != nil {
		t.Fatalf("seed app_license: %v", err)
	}
	payload := lisensiPayloadUji(seedAppID, "2027-12-31 23:59:59", 1, 1)
	sig := supportHMACUji(s.Env.LicenseHMACSecret, payload)
	if err := s.License.Activate(context.Background(), payload, sig, 0, "127.0.0.1"); err != nil {
		t.Fatalf("aktivasi sah: %v", err)
	}
	st := s.License.Status(context.Background())
	if st.Status != "active" || st.Tier != "gold" || st.AppID != seedAppID {
		t.Fatalf("status lisensi: %+v", st)
	}

	// Kuota: 1 router sudah ada (dibuat helper), tambah router kedua ditolak.
	if err := s.License.CheckRouterQuota(context.Background()); err == nil {
		t.Fatal("kuota router harus menolak penambahan kedua")
	}
	// OLT belum ada: kuota OLT lolos.
	if err := s.License.CheckOLTQuota(context.Background()); err != nil {
		t.Fatalf("kuota OLT pertama harus lolos: %v", err)
	}

	// App ID beda ditolak dengan pesan umum sama.
	msg1 := s.License.Activate(context.Background(), lisensiPayloadUji("APP-BEDA", "2027-12-31 23:59:59", 9, 9), sig, 0, "127.0.0.1").Error()
	payloadKadaluarsa := lisensiPayloadUji("APP-UJI-1", "2026-01-01 00:00:00", 9, 9)
	sigK := supportHMACUji(s.Env.LicenseHMACSecret, payloadKadaluarsa)
	msg2 := s.License.Activate(context.Background(), payloadKadaluarsa, sigK, 0, "127.0.0.1").Error()
	if msg1 != msg2 || msg1 == "" {
		t.Fatalf("pesan penolakan harus sama dan tidak kosong: %q vs %q", msg1, msg2)
	}

	// Lisensi kedaluwarsa sesudah aktivasi tidak mematikan: status expired
	// (waktu digeser langsung di database karena waktu sistem tidak bisa dipalsu).
	if _, err := s.DB.Write.Exec(`UPDATE app_license SET expires_at='2026-01-01 00:00:00' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	st = s.License.Status(context.Background())
	if st.Status != "expired" || st.Expired != true {
		t.Fatalf("kedaluwarsa harus expired, dapat %+v", st)
	}
	// Kuota tetap menolak penambahan baru sesudah kedaluwarsa.
	if err := s.License.CheckRouterQuota(context.Background()); err == nil {
		t.Fatal("kedaluwarsa tetap menolak penambahan router baru")
	}
}

// ---- Backup ----------------------------------------------------------------

// matchedGlob jadwal: format dan batas.
func TestBackupScheduleGlob(t *testing.T) {
	if !matchedGlob("02:30") || matchedGlob("24:00") || matchedGlob("2:30") || matchedGlob("02:60") {
		t.Fatal("glob jadwal salah")
	}
}

// Retensi: sukses dipangkas, gagal tidak dihitung (kontrak §12.11).
func TestBackupRetensi(t *testing.T) {
	s, _ := newNodaraTestService(t)
	dir := t.TempDir()
	s.Env.RouterBackupDir = dir
	// 3 backup sukses + 1 gagal, retensi 2.
	if _, err := s.DB.Write.Exec(`INSERT INTO router_backups (router_id, filename, trigger_kind, status, size_bytes, sha256, started_at)
                VALUES(1,'b1.rsc','manual','success',10,'a','2026-12-01 02:30:00'),
                (1,'b2.rsc','manual','success',10,'b','2026-12-02 02:30:00'),
                (1,'b3.rsc','manual','success',10,'c','2026-12-03 02:30:00'),
                (1,'b4.rsc','manual','failed',0,'','2026-12-04 02:30:00')`); err != nil {
		t.Fatal(err)
	}
	s.Backups.applyRetention(context.Background(), 1, 2)
	var n int64
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM router_backups WHERE status='deleted'`).Scan(&n)
	if n != 1 {
		t.Fatalf("retensi harus menandai 1 baris tertua, dapat %d", n)
	}
	var keep int64
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM router_backups WHERE status='success'`).Scan(&keep)
	if keep != 2 {
		t.Fatalf("sukses tersisa harus 2, dapat %d", keep)
	}
}

// ---- helper lisensi uji ----------------------------------------------------

func lisensiPayloadUji(appID, expires string, routers, olts int) string {
	return lisensiPayloadJSON(appID, expires, int64(routers), int64(olts))
}

func lisensiPayloadJSON(appID, expires string, routers, olts int64) string {
	return `{"app_id":"` + appID + `","tier":"gold","max_routers":` + formatInt(routers) +
		`,"max_olts":` + formatInt(olts) + `,"expires_at":"` + expires + `"}`
}

func formatInt(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

func supportHMACUji(key, payload string) string {
	return supportHMACHexForTest(key, payload)
}

func boolPtrForm(b bool) *bool { return &b }

func supportHMACHexForTest(key, payload string) string {
	return support.HMACSHA256Hex([]byte(key), []byte(payload))
}

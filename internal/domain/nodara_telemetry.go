package domain

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// TelemetryService Modul 11: kolektor API binary read-only sebagai nodara-read
// (kontrak §12.11). Rate = selisih counter dibagi selang detik nyata; counter
// mundur, interface hilang, atau selang tidak wajar menghasilkan rate 0 dan
// baseline baru. Tidak membaca ppp/active, tidak menentukan online PPPoE,
// tidak menulis uang.
type TelemetryService struct{ Core }

// DeviceSummary ringkasan perangkat 1 router untuk kartu dan snapshot.
// Field mengikuti snapDevice (Lampiran A.1 devices[]).
type DeviceSummary struct {
	RouterID      int64
	CPUPct        int
	RAMFreeBytes  int64
	RAMTotalBytes int64
	UptimeSec     int64
	Version       string
	Board         string
	WANDownBps    int64
	WANUpBps      int64
	Stale         bool
	PingSites     []snapPingSite
}

// telState state memori per router (kontrak: hanya counter dan rate, bukan
// riwayat mentah).
type telState struct {
	mu         sync.Mutex
	conn       *monitoring.BinaryConn
	ifPrev     map[string]monitoring.InterfaceCounter
	qPrev      map[string]monitoring.QueueCounter
	ifRates    map[string][2]int64 // nama interface -> (down, up) bps
	qRates     map[string][2]int64 // nama queue -> (down, up) bps
	wanPrev    [2]int64            // rx, tx WAN siklus sebelumnya
	wanPrevOK  bool
	wanDown    int64
	wanUp      int64
	wanIfName  string
	wanAccum   [2]int64 // rx, tx byte sejak flush terakhir
	wanAccumAt time.Time
	lastSnapAt time.Time
	wanTanggal string // tanggal Asia/Jakarta milik akumulasi berjalan
	resource   monitoring.RouterResource
	pingIdx    int
	pingSites  []snapPingSite
	failCount  int
	broken     bool // episode telemetry_putus aktif
	lastOKAt   time.Time
}

var (
	telMu     sync.Mutex
	telStates = map[int64]*telState{}
)

func telStateFor(routerID int64) *telState {
	telMu.Lock()
	defer telMu.Unlock()
	st := telStates[routerID]
	if st == nil {
		st = &telState{ifPrev: map[string]monitoring.InterfaceCounter{}, qPrev: map[string]monitoring.QueueCounter{}}
		telStates[routerID] = st
	}
	return st
}

// resetTelStateFor membuang state memori router (dipakai test).
func resetTelStateFor(routerID int64) {
	telMu.Lock()
	delete(telStates, routerID)
	telMu.Unlock()
}

// PollAll menjalankan 1 siklus telemetri semua router aktif.
func (s *TelemetryService) PollAll(ctx context.Context) (okCount, failCount int) {
	routers, err := s.S.Routers.List(ctx)
	if err != nil {
		return 0, 0
	}
	for _, r := range routers {
		if !r.IsActive {
			continue
		}
		if s.Env.MonitoringDemo {
			okCount++
			continue
		}
		if err := s.PollRouter(ctx, r.ID); err != nil {
			failCount++
			continue
		}
		okCount++
	}
	return okCount, failCount
}

// dial menyusun koneksi API binary persisten per router dengan kredensial
// nodara-read dari env (password sama dengan REST; kontrak §12.11).
func (s *TelemetryService) dial(ctx context.Context, r Router) (*monitoring.BinaryConn, error) {
	if s.Env.NodaraRESTPass == "" {
		return nil, &ErrDitolak{Alasan: "NODARA_REST_PASS kosong — kolektor telemetri tidak jalan"}
	}
	timeout := time.Duration(s.Env.TelemetryTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	return monitoring.DialBinary(ctx, r.Host, int(r.APIPort),
		s.Env.NodaraRESTUser, s.Env.NodaraRESTPass,
		r.UseTLS, r.TLSInsecure, r.TLSFingerprint, timeout)
}

// PollRouter 1 siklus telemetri 1 router: snapshot counter, hitung rate,
// akumulasi WAN, ping situs bergiliran. Gagal menaikkan episode basi.
func (s *TelemetryService) PollRouter(ctx context.Context, routerID int64) error {
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return err
	}
	st := telStateFor(routerID)

	st.mu.Lock()
	conn := st.conn
	st.mu.Unlock()
	if conn == nil || !conn.Alive(ctx) {
		_ = conn.Close()
		conn, err = s.dial(ctx, *r)
		if err != nil {
			s.markBroken(routerID, st)
			return err
		}
		st.mu.Lock()
		st.conn = conn
		st.wanIfName = r.WANIf
		st.mu.Unlock()
	}

	snap, err := conn.Snapshot(ctx, r.WANIf)
	if err != nil {
		// Koneksi mati: tutup agar siklus berikutnya dial ulang (backoff
		// reconnect 5/15/30/60 detik ditangani interval kolektor).
		_ = conn.Close()
		st.mu.Lock()
		st.conn = nil
		st.mu.Unlock()
		s.markBroken(routerID, st)
		return err
	}

	now := time.Now()
	st.mu.Lock()
	dt := 0.0
	if !st.lastSnapAt.IsZero() {
		dt = now.Sub(st.lastSnapAt).Seconds()
		if dt <= 0 || dt > 600 {
			// Selang tidak wajar: rate 0, baseline baru (kontrak §12.11).
			dt = 0
		}
	}
	st.computeRates(snap, dt, r.WANIf)
	st.resource = snap.Resource
	st.updateWAN(snap, r.WANIf)
	wasBroken := st.broken
	st.failCount = 0
	st.broken = false
	st.lastSnapAt = now
	st.mu.Unlock()
	if wasBroken {
		s.markRecovered(routerID)
	}

	// Ping situs bergiliran: 1 target per siklus per router (kontrak §12.11).
	s.pingSitesRoundRobin(ctx, st, conn)
	s.flushWANIfNeeded(routerID, now)
	s.touchTelemetrySuccess(routerID, st)
	return nil
}

// computeRates menghitung rate interface dan queue dari delta counter.
// Wajib dipanggil dengan st.mu terkunci.
func (st *telState) computeRates(snap monitoring.TelemetrySnapshot, dtSec float64, wanIf string) {
	newIf := make(map[string]monitoring.InterfaceCounter, len(snap.Interfaces))
	for _, ic := range snap.Interfaces {
		newIf[ic.Name] = ic
	}
	rates := make(map[string][2]int64, len(newIf))
	if dtSec >= 1 {
		for name, cur := range newIf {
			prev, ok := st.ifPrev[name]
			// Interface baru muncul lagi atau counter mundur: rate 0 siklus itu,
			// counter baru menjadi baseline (kontrak §12.11, D35).
			if !ok || cur.RxByte < prev.RxByte || cur.TxByte < prev.TxByte {
				continue
			}
			down := (cur.RxByte - prev.RxByte) * 8 / int64(dtSec)
			up := (cur.TxByte - prev.TxByte) * 8 / int64(dtSec)
			if down < 0 {
				down = 0
			}
			if up < 0 {
				up = 0
			}
			rates[name] = [2]int64{down, up}
		}
	}
	st.ifPrev = newIf
	st.ifRates = rates

	newQ := make(map[string]monitoring.QueueCounter, len(snap.Queues))
	for _, qc := range snap.Queues {
		newQ[qc.Name] = qc
	}
	qrates := make(map[string][2]int64, len(newQ))
	if dtSec >= 1 {
		for name, cur := range newQ {
			prev, ok := st.qPrev[name]
			if !ok || cur.RxBytes < prev.RxBytes || cur.TxBytes < prev.TxBytes {
				continue
			}
			down := (cur.RxBytes - prev.RxBytes) * 8 / int64(dtSec)
			up := (cur.TxBytes - prev.TxBytes) * 8 / int64(dtSec)
			if down < 0 {
				down = 0
			}
			if up < 0 {
				up = 0
			}
			qrates[name] = [2]int64{down, up}
		}
	}
	st.qPrev = newQ
	st.qRates = qrates

	// Rate WAN untuk kartu perangkat.
	if wanIf != "" {
		if r, ok := rates[wanIf]; ok {
			st.wanDown, st.wanUp = r[0], r[1]
		} else {
			st.wanDown, st.wanUp = 0, 0
		}
	}
}

// updateWAN mengakumulasi delta byte interface WAN untuk bw_daily.
// WAN kosong atau interface tidak ada berarti tidak ada akumulasi baru
// (kartu berlabel belum dipilih). Counter mundur adalah reset: delta 0,
// baseline diganti, akumulasi hari itu tidak dikurangi (kontrak §12.11).
// Wajib dipanggil dengan st.mu terkunci.
func (st *telState) updateWAN(snap monitoring.TelemetrySnapshot, wanIf string) {
	if wanIf == "" {
		st.wanPrevOK = false
		return
	}
	var cur *monitoring.InterfaceCounter
	for i := range snap.Interfaces {
		if snap.Interfaces[i].Name == wanIf {
			cur = &snap.Interfaces[i]
			break
		}
	}
	if cur == nil {
		st.wanPrevOK = false
		return
	}
	if st.wanPrevOK && cur.RxByte >= st.wanPrev[0] && cur.TxByte >= st.wanPrev[1] {
		st.wanAccum[0] += cur.RxByte - st.wanPrev[0]
		st.wanAccum[1] += cur.TxByte - st.wanPrev[1]
	}
	st.wanPrev[0], st.wanPrev[1] = cur.RxByte, cur.TxByte
	st.wanPrevOK = true
	if st.wanAccumAt.IsZero() {
		st.wanAccumAt = time.Now()
	}
}

// flushWANIfNeeded menulis bw_daily maksimal 1 kali per 60 detik per router
// dan saat tanggal Asia/Jakarta berganti (kontrak §12.11); crash kehilangan
// akumulasi maksimal 60 detik dan itu diterima, bw_daily adalah grafik.
func (s *TelemetryService) flushWANIfNeeded(routerID int64, now time.Time) {
	st := telStateFor(routerID)
	st.mu.Lock()
	if st.wanAccumAt.IsZero() {
		st.mu.Unlock()
		return
	}
	today := support.HariIniStr()
	due := now.Sub(st.wanAccumAt) >= time.Minute || (st.wanTanggal != "" && st.wanTanggal != today)
	if !due {
		st.mu.Unlock()
		return
	}
	rx, tx := st.wanAccum[0], st.wanAccum[1]
	tanggal := st.wanTanggal
	if tanggal == "" {
		tanggal = today
	}
	st.wanAccum[0], st.wanAccum[1] = 0, 0
	st.wanAccumAt = now
	st.wanTanggal = today
	ifName := st.wanIfName
	st.mu.Unlock()
	if ifName == "" || (rx == 0 && tx == 0) {
		return
	}
	_, _ = s.DB.Write.Exec(`INSERT INTO bw_daily (router_id, interface_name, tanggal, rx_bytes, tx_bytes, updated_at)
                VALUES(?,?,?,?,?,?)
                ON CONFLICT(router_id, interface_name, tanggal) DO UPDATE SET
                rx_bytes=rx_bytes+excluded.rx_bytes, tx_bytes=tx_bytes+excluded.tx_bytes, updated_at=excluded.updated_at`,
		routerID, ifName, tanggal, rx, tx, support.NowStr())
}

// FlushAllWAN menulis semua akumulasi WAN (dipanggil saat shutdown bersih).
func (s *TelemetryService) FlushAllWAN() {
	telMu.Lock()
	ids := make([]int64, 0, len(telStates))
	for id := range telStates {
		ids = append(ids, id)
	}
	telMu.Unlock()
	for _, id := range ids {
		s.flushWANIfNeeded(id, time.Now())
	}
}

// pingSitesRoundRobin meming 1 target settings monitoring.ping_sites per
// siklus per router, count=2. Hasil hanya di memori kartu perangkat
// (kontrak §12.11: tidak ada event dan tidak mengubah presence).
func (s *TelemetryService) pingSitesRoundRobin(ctx context.Context, st *telState, conn *monitoring.BinaryConn) {
	if !s.Env.FeatureMonitoringPing {
		return
	}
	targets := s.pingSiteTargets()
	if len(targets) == 0 {
		return
	}
	st.mu.Lock()
	idx := st.pingIdx % len(targets)
	st.pingIdx++
	st.mu.Unlock()
	t := targets[idx]
	res, err := conn.Ping(ctx, t.target, 2)
	online := err == nil && res.Received > 0
	var lat int64
	if online {
		lat = int64(res.AvgMs + 0.5)
	}
	st.mu.Lock()
	updated := false
	for i := range st.pingSites {
		if st.pingSites[i].Target == t.target {
			st.pingSites[i].LatencyMs = lat
			st.pingSites[i].Online = online
			updated = true
			break
		}
	}
	if !updated {
		st.pingSites = append(st.pingSites, snapPingSite{Nama: t.name, Target: t.target, LatencyMs: lat, Online: online})
	}
	st.mu.Unlock()
}

type pingTarget struct{ name, target string }

// pingSiteTargets membaca settings monitoring.ping_sites format "nama|target"
// per baris atau koma, maksimal 8 target (kontrak §12.11).
func (s *TelemetryService) pingSiteTargets() []pingTarget {
	if s.S == nil || s.S.Settings == nil {
		return nil
	}
	raw, err := s.S.Settings.Get(context.Background(), "monitoring.ping_sites")
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []pingTarget
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == ',' })
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		name, target := f, f
		if i := strings.IndexByte(f, '|'); i > 0 {
			name, target = strings.TrimSpace(f[:i]), strings.TrimSpace(f[i+1:])
		}
		if target == "" {
			continue
		}
		out = append(out, pingTarget{name: name, target: target})
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// markBroken menandai episode basi: event telemetry_putus 1 kali per episode
// dan routers.telemetry_last_error diisi ringkas (kontrak §12.11).
func (s *TelemetryService) markBroken(routerID int64, st *telState) {
	st.mu.Lock()
	st.failCount++
	first := st.failCount == 1 && !st.broken
	if first {
		st.broken = true
	}
	st.mu.Unlock()
	if first {
		_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, jenis, severity, pesan, created_at)
                        VALUES(?, 'telemetry_putus', 'warning', ?, ?)`,
			routerID, "Telemetri API gagal — rate dan resource basi berlabel, presence tidak berubah", support.NowStr())
		_, _ = s.DB.Write.Exec(`UPDATE routers SET telemetry_last_error='gagal' WHERE id=?`, routerID)
	}
}

// markRecovered menutup episode basi dengan event telemetry_pulih 1 kali.
func (s *TelemetryService) markRecovered(routerID int64) {
	_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, jenis, severity, pesan, created_at)
                VALUES(?, 'telemetry_pulih', 'info', ?, ?)`,
		routerID, "Telemetri pulih — baseline counter baru dibentuk", support.NowStr())
	_, _ = s.DB.Write.Exec(`UPDATE routers SET telemetry_last_error='' WHERE id=?`, routerID)
	if s.S == nil || s.S.Hub == nil {
		return
	}
	s.S.Hub.Broadcast("telemetry", map[string]any{"router_id": routerID, "at": support.NowStr()})
}

// touchTelemetrySuccess memperbarui routers.telemetry_last_success_at
// maksimal 1 kali per menit per router (pola sama dengan presence).
func (s *TelemetryService) touchTelemetrySuccess(routerID int64, st *telState) {
	st.mu.Lock()
	ok := time.Since(st.lastOKAt) >= time.Minute
	if ok {
		st.lastOKAt = time.Now()
	}
	st.mu.Unlock()
	if ok {
		_, _ = s.DB.Write.Exec(`UPDATE routers SET telemetry_last_success_at=? WHERE id=?`,
			support.NowStr(), routerID)
	}
}

// DeviceSummary ringkasan kartu perangkat router; data basi berlabel Stale
// sesudah TELEMETRY_STALE_AFTER_POLLS siklus gagal (default 3).
func (s *TelemetryService) DeviceSummary(routerID int64) DeviceSummary {
	st := telStateFor(routerID)
	st.mu.Lock()
	defer st.mu.Unlock()
	d := DeviceSummary{
		RouterID:  routerID,
		Stale:     st.failCount >= s.Env.TelemetryStaleAfterPolls,
		PingSites: st.pingSites,
	}
	if d.PingSites == nil {
		d.PingSites = []snapPingSite{}
	}
	r := st.resource
	d.CPUPct = r.CPULoad
	d.RAMFreeBytes = r.FreeMemory
	d.RAMTotalBytes = r.TotalMemory
	d.Version = r.Version
	d.Board = r.BoardName
	if up, err := monitoring.ParseRouterOSUptime(r.Uptime); err == nil {
		d.UptimeSec = up
	}
	d.WANDownBps, d.WANUpBps = st.wanDown, st.wanUp
	return d
}

// CustomerRates rate bps DL/UL pelanggan dari interface pppoe-<username>
// yang persis sama (kontrak §12.11). Interface tidak cocok customer mana pun
// diabaikan kolektor; pemanggilan untuk username tak dikenal menghasilkan 0.
func (s *TelemetryService) CustomerRates(routerID int64, username string) (int64, int64) {
	if username == "" {
		return 0, 0
	}
	st := telStateFor(routerID)
	st.mu.Lock()
	defer st.mu.Unlock()
	r, ok := st.ifRates["pppoe-"+username]
	if !ok {
		return 0, 0
	}
	return r[0], r[1]
}

// QueueRatesByName rate queue non-dinamis untuk endpoint statis (kontrak:
// queue dinamis PPPoE tidak pernah dicocokkan ke endpoint; kolektor
// melewatinya). Queue tidak ketemu berarti rate 0 berlabel, bukan error.
func (s *TelemetryService) QueueRatesByName(routerID int64, queueName string) (int64, int64) {
	if queueName == "" {
		return 0, 0
	}
	st := telStateFor(routerID)
	st.mu.Lock()
	defer st.mu.Unlock()
	r, ok := st.qRates[queueName]
	if !ok {
		return 0, 0
	}
	return r[0], r[1]
}

// ManualPing ping manual admin/operator dari router terpilih lewat koneksi
// telemetri (kontrak §12.11). Target divalidasi; tidak pernah lewat shell;
// hasil tidak mengubah presence siapa pun.
func (s *TelemetryService) ManualPing(ctx context.Context, routerID int64, target string, count int) (monitoring.PingResult, error) {
	var out monitoring.PingResult
	if count < 1 {
		count = 1
	}
	if count > 5 {
		count = 5
	}
	if !validPingTarget(target) {
		return out, &ErrDitolak{Alasan: "target ping tidak valid"}
	}
	if !s.Env.FeatureMonitoringPing {
		return out, &ErrDitolak{Alasan: "FEATURE_MONITORING_PING=false — ping dinonaktifkan"}
	}
	st := telStateFor(routerID)
	st.mu.Lock()
	conn := st.conn
	st.mu.Unlock()
	if conn == nil {
		return out, &ErrDitolak{Alasan: "koneksi telemetri router belum siap"}
	}
	return conn.Ping(ctx, target, count)
}

// validPingTarget menerima hostname dan IPv4 sederhana tanpa karakter kontrol
// atau spasi (kontrak: target tidak pernah menjadi argumen perintah OS).
func validPingTarget(t string) bool {
	if t == "" || len(t) > 253 {
		return false
	}
	for _, r := range t {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// CloseRouter menutup koneksi persisten router (shutdown bersih).
func (s *TelemetryService) CloseRouter(routerID int64) {
	st := telStateFor(routerID)
	st.mu.Lock()
	conn := st.conn
	st.conn = nil
	st.mu.Unlock()
	_ = conn.Close()
}

package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// OLTService Modul 11: CRUD OLT, walk SNMP penuh dengan diff tulis hanya
// perubahan, mesin Rx, korelasi MAC, scan/deepscan/diag admin-only, dan
// reboot ONU berflag (kontrak §12.11). Community tidak pernah tampil kembali.
type OLTService struct {
	Core
	// FakeSNMP menyuntikkan klien SNMP uji; nil berarti klien nyata gosnmp.
	FakeSNMP oltSNMP
}

// OLT model baris olts (tanpa community plaintext).
type OLT struct {
	ID            int64
	RouterID      int64
	Name          string
	Host          string
	SNMPPort      int
	SNMPVersion   string
	ProfileKey    string
	CustomOIDJSON string
	PollInterval  int
	ONUScheme     string
	ONUWebPort    int
	IsActive      bool
	LastSuccessAt string
	LastError     string
	LastONUCount  int
	Notes         string
}

// OLTForm input create/update dari handler.
type OLTForm struct {
	RouterID            int64
	Name                string
	Host                string
	SNMPPort            int
	SNMPVersion         string
	ProfileKey          string
	CustomOIDJSON       string
	CommunityRead       string // kosong saat update berarti tetap
	CommunityWrite      string // kosong saat update berarti tetap
	PollIntervalSec     int    // 0 = default env
	ONUScheme           string
	ONUWebPort          int
	IsActive            bool
	Notes               string
	CommunityWriteClear bool // hapus community tulis
}

// oltSNMP antarmuka lengkap klien SNMP untuk service (superset OLTClient).
type oltSNMP interface {
	Test(ctx context.Context, host string, port int, version, community string) (monitoring.SysInfo, error)
	WalkONU(ctx context.Context, host string, port int, version, community string, profile monitoring.ProfileOID, maxOIDs int) ([]monitoring.ONUReading, error)
	Scan(ctx context.Context, host string, port int, version, community string, maxOIDs int) ([]monitoring.ProfileProbe, error)
	DeepScan(ctx context.Context, host string, port int, version, community, baseOID string, maxOIDs int) ([]monitoring.OIDSubtree, error)
	Diag(ctx context.Context, host string, port int, version, community string, profile monitoring.ProfileOID, maxOIDs int) (monitoring.OLTDiag, error)
	RebootONU(ctx context.Context, host string, port int, version, communityWrite, rebootOID string) error
}

// state sinkron per OLT (episode putus/pulih, sampel Rx terakhir).
type oltSyncState struct {
	mu2         sync.Mutex
	failCount   int
	broken      bool
	lastOKAt    time.Time
	rxLastX10   map[int64]int // onu_id -> rx_dbm_x10 sampel terakhir
	rxLastAt    map[int64]time.Time
	walkRunning bool
}

var (
	oltMu     sync.Mutex
	oltStates = map[int64]*oltSyncState{}
)

func oltStateFor(oltID int64) *oltSyncState {
	oltMu.Lock()
	defer oltMu.Unlock()
	st := oltStates[oltID]
	if st == nil {
		st = &oltSyncState{rxLastX10: map[int64]int{}, rxLastAt: map[int64]time.Time{}}
		oltStates[oltID] = st
	}
	return st
}

// List OLT aktif dan belum dihapus.
func (s *OLTService) List(ctx context.Context) ([]OLT, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, router_id, name, host, snmp_port, snmp_version,
                profile_key, custom_oid_json, poll_interval_sec, onu_web_scheme, onu_web_port, is_active,
                COALESCE(last_success_at,''), last_error, last_onu_count, notes
                FROM olts WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OLT
	for rows.Next() {
		var o OLT
		var active int
		var interval sql.NullInt64
		if err := rows.Scan(&o.ID, &o.RouterID, &o.Name, &o.Host, &o.SNMPPort, &o.SNMPVersion,
			&o.ProfileKey, &o.CustomOIDJSON, &interval, &o.ONUScheme, &o.ONUWebPort, &active,
			&o.LastSuccessAt, &o.LastError, &o.LastONUCount, &o.Notes); err != nil {
			continue
		}
		o.PollInterval = int(interval.Int64)
		o.IsActive = active == 1
		out = append(out, o)
	}
	return out, nil
}

// Get 1 OLT.
func (s *OLTService) Get(ctx context.Context, id int64) (*OLT, error) {
	var o OLT
	var active int
	var interval sql.NullInt64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, router_id, name, host, snmp_port, snmp_version,
                profile_key, custom_oid_json, poll_interval_sec, onu_web_scheme, onu_web_port, is_active,
                COALESCE(last_success_at,''), last_error, last_onu_count, notes
                FROM olts WHERE id=? AND deleted_at IS NULL`, id).
		Scan(&o.ID, &o.RouterID, &o.Name, &o.Host, &o.SNMPPort, &o.SNMPVersion,
			&o.ProfileKey, &o.CustomOIDJSON, &interval, &o.ONUScheme, &o.ONUWebPort, &active,
			&o.LastSuccessAt, &o.LastError, &o.LastONUCount, &o.Notes)
	o.PollInterval = int(interval.Int64)
	if err == sql.ErrNoRows {
		return nil, &ErrDitolak{Alasan: "OLT tidak ditemukan"}
	}
	if err != nil {
		return nil, err
	}
	o.IsActive = active == 1
	return &o, nil
}

// validasi form OLT.
func (s *OLTService) validate(f *OLTForm) error {
	if strings.TrimSpace(f.Name) == "" {
		return &ErrDitolak{Alasan: "nama OLT wajib diisi"}
	}
	if strings.TrimSpace(f.Host) == "" {
		return &ErrDitolak{Alasan: "host OLT wajib diisi"}
	}
	if f.SNMPPort < 1 || f.SNMPPort > 65535 {
		f.SNMPPort = 161
	}
	if f.SNMPVersion != "v1" && f.SNMPVersion != "v2c" {
		f.SNMPVersion = "v2c"
	}
	if _, ok := monitoring.BuiltinProfiles()[f.ProfileKey]; !ok {
		return &ErrDitolak{Alasan: "profil OLT tidak dikenal"}
	}
	if f.CustomOIDJSON != "" && !validOIDJSON(f.CustomOIDJSON) {
		return &ErrDitolak{Alasan: "custom_oid_json bukan pemetaan field->OID yang valid"}
	}
	if f.ONUScheme != "http" && f.ONUScheme != "https" {
		f.ONUScheme = "http"
	}
	if f.ONUWebPort < 1 || f.ONUWebPort > 65535 {
		f.ONUWebPort = 80
	}
	if f.PollIntervalSec != 0 && (f.PollIntervalSec < 15 || f.PollIntervalSec > 3600) {
		return &ErrDitolak{Alasan: "interval poll OLT wajib 15 sampai 3600 detik"}
	}
	return nil
}

// validOIDJSON custom_oid_json wajib objek string->OID numerik terbatas.
func validOIDJSON(raw string) bool {
	var m map[string]string
	if err := jsonUnmarshalStrict(raw, &m); err != nil {
		return false
	}
	for k, v := range m {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "reboot_oid" {
			continue
		}
		if !isNumericOID(v) {
			return false
		}
	}
	return true
}

// Create OLT baru. Kuota lisensi diperiksa bila FEATURE_LICENSE aktif.
func (s *OLTService) Create(ctx context.Context, f OLTForm, actorID int64, ip string) (int64, error) {
	if err := s.validate(&f); err != nil {
		return 0, err
	}
	if strings.TrimSpace(f.CommunityRead) == "" {
		return 0, &ErrDitolak{Alasan: "community baca wajib diisi"}
	}
	if err := s.S.License.CheckOLTQuota(ctx); err != nil {
		return 0, err
	}
	encRead, err := support.Encrypt(s.EncryptKey, f.CommunityRead)
	if err != nil {
		return 0, err
	}
	var encWrite any
	if strings.TrimSpace(f.CommunityWrite) != "" {
		w, err := support.Encrypt(s.EncryptKey, f.CommunityWrite)
		if err != nil {
			return 0, err
		}
		encWrite = w
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := support.NowStr()
	res, err := tx.ExecContext(ctx, `INSERT INTO olts
                (router_id, name, host, snmp_port, snmp_version, profile_key, custom_oid_json,
                 community_read_encrypted, community_write_encrypted, poll_interval_sec, onu_web_scheme,
                 onu_web_port, is_active, notes, created_at, updated_at)
                VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.RouterID, f.Name, f.Host, f.SNMPPort, f.SNMPVersion, f.ProfileKey, f.CustomOIDJSON,
		encRead, encWrite, nullIntIfZero(f.PollIntervalSec), f.ONUScheme, f.ONUWebPort,
		boolInt(f.IsActive), f.Notes, now, now)
	if err != nil {
		return 0, &ErrKonflik{Alasan: "nama OLT sudah dipakai di router itu"}
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraOLTCreated, "olt", id,
		fmt.Sprintf(`{"name":%q,"profile":%q}`, f.Name, f.ProfileKey), ip); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Update OLT; community kosong berarti tetap dan tidak pernah tampil kembali.
func (s *OLTService) Update(ctx context.Context, id int64, f OLTForm, actorID int64, ip string) error {
	if err := s.validate(&f); err != nil {
		return err
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := support.NowStr()
	if strings.TrimSpace(f.CommunityRead) != "" {
		enc, err := support.Encrypt(s.EncryptKey, f.CommunityRead)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE olts SET community_read_encrypted=? WHERE id=?`, enc, id); err != nil {
			return err
		}
	}
	if f.CommunityWriteClear {
		if _, err := tx.ExecContext(ctx, `UPDATE olts SET community_write_encrypted=NULL WHERE id=?`, id); err != nil {
			return err
		}
	} else if strings.TrimSpace(f.CommunityWrite) != "" {
		enc, err := support.Encrypt(s.EncryptKey, f.CommunityWrite)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE olts SET community_write_encrypted=? WHERE id=?`, enc, id); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE olts SET router_id=?, name=?, host=?, snmp_port=?, snmp_version=?,
                profile_key=?, custom_oid_json=?, poll_interval_sec=?, onu_web_scheme=?, onu_web_port=?,
                is_active=?, notes=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		f.RouterID, f.Name, f.Host, f.SNMPPort, f.SNMPVersion, f.ProfileKey, f.CustomOIDJSON,
		nullIntIfZero(f.PollIntervalSec), f.ONUScheme, f.ONUWebPort, boolInt(f.IsActive), f.Notes, now, id)
	if err != nil {
		return &ErrKonflik{Alasan: "nama OLT sudah dipakai di router itu"}
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraOLTUpdated, "olt", id,
		fmt.Sprintf(`{"name":%q,"profile":%q,"active":%v}`, f.Name, f.ProfileKey, f.IsActive), ip); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete soft delete; topologi dan data uang tetap.
func (s *OLTService) Delete(ctx context.Context, id, actorID int64, ip string) error {
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := support.NowStr()
	if _, err := tx.ExecContext(ctx, `UPDATE olts SET deleted_at=?, is_active=0, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		now, now, id); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraOLTDeleted, "olt", id, `{"soft_delete":true}`, ip); err != nil {
		return err
	}
	return tx.Commit()
}

// community membuka community dari baris OLT saat dipakai; tidak disimpan
// lebih lama dari 1 operasi dan tidak pernah masuk log/event/snapshot.
func (s *OLTService) community(ctx context.Context, o *OLT) (read string, write string, err error) {
	var encR string
	var encW sql.NullString
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT community_read_encrypted, community_write_encrypted
                FROM olts WHERE id=?`, o.ID).Scan(&encR, &encW); err != nil {
		return "", "", err
	}
	read, err = support.Decrypt(s.EncryptKey, encR)
	if err != nil {
		return "", "", &ErrDitolak{Alasan: "community baca tidak bisa dibuka"}
	}
	if encW.Valid && encW.String != "" {
		write, err = support.Decrypt(s.EncryptKey, encW.String)
		if err != nil {
			write = ""
		}
	}
	return read, write, nil
}

// snmp menyusun klien SNMP dari env atau fake test.
func (s *OLTService) snmp() oltSNMP {
	if s.FakeSNMP != nil {
		return s.FakeSNMP
	}
	return monitoring.SNMPClient{
		Timeout: time.Duration(s.Env.OLTSNMPTimeoutSec) * time.Second,
		Retries: s.Env.OLTSNMPRetries,
	}
}

// rxThresholds ambang Rx lemah/LOS: settings menang lalu env (kontrak
// 12.11; dipakai engine dan walk OLT supaya ubah settings konsisten).
func (s *OLTService) rxThresholds(ctx context.Context) (warnDbm, losDbm int) {
	warnDbm, losDbm = s.Env.ONURxWarnDBM, s.Env.ONURxLOSDBM
	if s.S == nil || s.S.Settings == nil {
		return
	}
	if v, err := s.S.Settings.Get(ctx, "monitoring.rx_warn_dbm"); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil {
			warnDbm = n
		}
	}
	if v, err := s.S.Settings.Get(ctx, "monitoring.rx_los_dbm"); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil {
			losDbm = n
		}
	}
	return
}

// Test koneksi SNMP sysInfo (admin-only, teraudit di handler).
func (s *OLTService) Test(ctx context.Context, id int64) (monitoring.SysInfo, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return monitoring.SysInfo{}, err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		return monitoring.SysInfo{}, err
	}
	return s.snmp().Test(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm)
}

// Scan profil bawaan (admin-only).
func (s *OLTService) Scan(ctx context.Context, id int64) ([]monitoring.ProfileProbe, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		return nil, err
	}
	return monitoring.SNMPClient{Timeout: time.Duration(s.Env.OLTScanTimeoutSec) * time.Second}.
		Scan(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm, s.Env.OLTWalkMaxOIDs)
}

// DeepScan subtree terbatas dari OID dasar (admin-only).
func (s *OLTService) DeepScan(ctx context.Context, id int64, baseOID string) ([]monitoring.OIDSubtree, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		return nil, err
	}
	return monitoring.SNMPClient{Timeout: time.Duration(s.Env.OLTDeepScanTimeoutSec) * time.Second}.
		DeepScan(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm, baseOID, s.Env.OLTWalkMaxOIDs)
}

// Diag sysInfo ter-mask dan hitungan ONU per profil (admin-only).
func (s *OLTService) Diag(ctx context.Context, id int64) (monitoring.OLTDiag, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return monitoring.OLTDiag{}, err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		return monitoring.OLTDiag{}, err
	}
	prof := monitoring.MergeProfile(monitoring.BuiltinProfiles()[o.ProfileKey], o.CustomOIDJSON)
	return monitoring.SNMPClient{Timeout: time.Duration(s.Env.OLTScanTimeoutSec) * time.Second}.
		Diag(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm, prof, s.Env.OLTWalkMaxOIDs)
}

// PollNow walk segera 1 OLT (tulis database, beda dari CLI olt-poll-once
// yang hanya membaca).
func (s *OLTService) PollNow(ctx context.Context, id int64) error {
	return s.PollOLT(ctx, id)
}

// PollAll walk semua OLT aktif dengan jitter acak sampai 5 detik antar OLT.
func (s *OLTService) PollAll(ctx context.Context) (okCount, failCount int) {
	olts, err := s.List(ctx)
	if err != nil {
		return 0, 0
	}
	for _, o := range olts {
		if !o.IsActive {
			continue
		}
		if s.Env.MonitoringDemo {
			okCount++
			continue
		}
		if err := s.PollOLT(ctx, o.ID); err != nil {
			failCount++
			continue
		}
		okCount++
	}
	return okCount, failCount
}

// PollOLT 1 siklus walk 1 OLT: baca tabel profil, diff tulis hanya perubahan,
// mesin Rx, korelasi MAC otomatis, episode putus/pulih (kontrak §12.11).
func (s *OLTService) PollOLT(ctx context.Context, oltID int64) error {
	o, err := s.Get(ctx, oltID)
	if err != nil {
		return err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		s.markSyncBroken(ctx, o)
		return err
	}
	st := oltStateFor(oltID)
	st.mu2.Lock()
	if st.walkRunning {
		// Jadwal yang tiba saat walk masih jalan dilewati, bukan ditumpuk.
		st.mu2.Unlock()
		return nil
	}
	st.walkRunning = true
	st.mu2.Unlock()
	defer func() {
		st.mu2.Lock()
		st.walkRunning = false
		st.mu2.Unlock()
	}()

	prof := monitoring.MergeProfile(monitoring.BuiltinProfiles()[o.ProfileKey], o.CustomOIDJSON)
	readings, err := s.snmp().WalkONU(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm, prof, s.Env.OLTWalkMaxOIDs)
	if err != nil {
		// Walk gagal/timeout/limit: ONU tidak berubah, OLT basi berlabel.
		s.markSyncBroken(ctx, o)
		return fmt.Errorf("walk OLT %s: %s", o.Name, maskWalkErr(err))
	}
	st.mu2.Lock()
	first := st.failCount > 0 || st.broken
	st.failCount = 0
	st.broken = false
	st.mu2.Unlock()
	if first {
		_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, olt_id, jenis, severity, pesan, created_at)
                        VALUES(?, ?, 'olt_sync_pulih', 'info', ?, ?)`, o.RouterID, o.ID,
			"Walk SNMP pulih — baseline ONU dibaca ulang", support.NowStr())
	}
	if err := s.applyWalk(ctx, o, readings, st); err != nil {
		return err
	}
	s.touchOLTSuccess(o)
	return nil
}

func maskWalkErr(err error) string {
	msg := err.Error()
	// Community tidak pernah masuk pesan error (kontrak §12.11).
	for _, leak := range []string{"community", "Community"} {
		if i := strings.Index(msg, leak); i >= 0 {
			return msg[:i] + "ter-mask"
		}
	}
	return msg
}

// applyWalk menulis hasil walk lengkap ke onu_devices hanya perubahan.
// Walk sebagian tidak pernah diterapkan: WalkONU yang error tidak sampai sini.
func (s *OLTService) applyWalk(ctx context.Context, o *OLT, readings []monitoring.ONUReading, st *oltSyncState) error {
	type onuRow struct {
		idx        string
		id         int64
		sn, mac    string
		name, ip   string
		status     string
		rxX10      sql.NullInt64
		txX10      sql.NullInt64
		rxState    string
		distance   sql.NullInt64
		missing    int
		customerID sql.NullInt64
		linkSource string
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT onu_index, id, sn, mac, name, ip_address, status,
                rx_dbm_x10, tx_dbm_x10, rx_state, distance_m, missing_polls, customer_id, link_source
                FROM onu_devices WHERE olt_id=?`, o.ID)
	if err != nil {
		return err
	}
	prevRows := map[string]*onuRow{}
	for rows.Next() {
		var r onuRow
		if err := rows.Scan(&r.idx, &r.id, &r.sn, &r.mac, &r.name, &r.ip, &r.status, &r.rxX10, &r.txX10,
			&r.rxState, &r.distance, &r.missing, &r.customerID, &r.linkSource); err == nil {
			prevRows[r.idx] = &r
		}
	}
	rows.Close()

	now := support.NowStr()
	// Ambang Rx mengikuti settings (menang) lalu env, sama dengan engine
	// (kontrak §12.11: ubah ambang di settings menggeser penilaian Rx).
	warnDbm, losDbm := s.rxThresholds(ctx)
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	seen := map[string]bool{}
	var forCorr []monitoring.ONUReading
	for _, rd := range readings {
		idx := strings.TrimSpace(rd.Index)
		if idx == "" {
			continue
		}
		seen[idx] = true
		onuStatus := "offline"
		if rd.Online {
			onuStatus = "online"
		}
		rxState := "unknown"
		if rd.RxDbmX10 != nil {
			rxState = RxStateFromDBM(*rd.RxDbmX10, warnDbm, losDbm)
		}
		if p := prevRows[idx]; p == nil {
			// ONU baru.
			res, err := tx.ExecContext(ctx, `INSERT INTO onu_devices
                                (olt_id, onu_index, sn, mac, name, status, rx_dbm_x10, tx_dbm_x10, rx_state, distance_m,
                                 ip_address, first_seen_at, last_seen_at, last_online_at, last_offline_at, created_at, updated_at)
                                VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				o.ID, idx, rd.SN, normalizeMACDomain(rd.MAC), rd.Name, onuStatus,
				nullInt(rd.RxDbmX10), nullInt(rd.TxDbmX10), rxState, nullInt(rd.DistanceM),
				rd.IP, now, now, onlineAt(onuStatus, now), offlineAt(onuStatus, now), now, now)
			if err != nil {
				return err
			}
			onuID, _ := res.LastInsertId()
			s.sampleRx(st, onuID, rd.RxDbmX10, tx)
			if rd.Online {
				s.insertONUEvent(ctx, o, onuID, 0, "onu_online", "info", "ONU baru terbaca online", tx)
			}
			forCorr = append(forCorr, rd)
		} else {
			p := prevRows[idx]
			changed := false
			// Status.
			newStatus := p.status
			if p.missing > 0 {
				// Muncul lagi: missing kembali 0, status dari bacaan.
				newStatus = onuStatus
				changed = true
			} else if p.status != onuStatus {
				newStatus = onuStatus
				changed = true
			}
			rxChanged := !sameNullable(p.rxX10, rd.RxDbmX10) || !sameNullable(p.txX10, rd.TxDbmX10)
			metaChanged := p.sn != rd.SN || p.mac != normalizeMACDomain(rd.MAC) || p.name != rd.Name ||
				p.ip != rd.IP || !sameNullable(p.distance, rd.DistanceM)
			stateChanged := p.rxState != rxState
			if changed || rxChanged || metaChanged || stateChanged || p.missing != 0 {
				if _, err := tx.ExecContext(ctx, `UPDATE onu_devices SET sn=?, mac=?, name=?, ip_address=?,
                                        status=?, rx_dbm_x10=?, tx_dbm_x10=?, rx_state=?, distance_m=?, missing_polls=0,
                                        last_seen_at=?, last_online_at=?, last_offline_at=?, updated_at=? WHERE id=?`,
					rd.SN, normalizeMACDomain(rd.MAC), rd.Name, rd.IP, newStatus,
					nullInt(rd.RxDbmX10), nullInt(rd.TxDbmX10), rxState, nullInt(rd.DistanceM),
					now, onlineAt(newStatus, now), offlineAt(newStatus, now), now, p.id); err != nil {
					return err
				}
			}
			// Event transisi status dan Rx (transisi dicatat, bukan tiap bacaan).
			if newStatus == "online" && p.status == "offline" {
				s.insertONUEvent(ctx, o, p.id, 0, "onu_online", "info", "ONU online kembali dari walk", tx)
			}
			if newStatus == "offline" && p.status == "online" {
				s.insertONUEvent(ctx, o, p.id, 0, "onu_offline", "warning", "ONU offline dari walk", tx)
			}
			if stateChanged {
				if rxState != "normal" && p.rxState == "normal" {
					s.insertONUEvent(ctx, o, p.id, 0, "onu_rx_lemah", "warning",
						"Daya optik Rx melemah: "+rxStateLabel(rxState), tx)
				}
				if rxState == "normal" && p.rxState != "normal" && p.rxState != "unknown" {
					s.insertONUEvent(ctx, o, p.id, 0, "onu_rx_pulih", "info", "Daya optik Rx pulih", tx)
				}
			}
			s.sampleRx(st, p.id, rd.RxDbmX10, tx)
			if p.linkSource != "manual" {
				forCorr = append(forCorr, rd)
			}
		}
	}
	// Hilang dari walk: missing_polls naik; mencapai ambang jadi offline.
	for idx, p := range prevRows {
		if seen[idx] {
			continue
		}
		missing := p.missing + 1
		if _, err := tx.ExecContext(ctx, `UPDATE onu_devices SET missing_polls=?, updated_at=? WHERE id=?`,
			missing, now, p.id); err != nil {
			return err
		}
		if missing >= s.Env.ONUMissingPollsOffline && p.status != "offline" {
			if _, err := tx.ExecContext(ctx, `UPDATE onu_devices SET status='offline', last_offline_at=?, updated_at=? WHERE id=?`,
				now, now, p.id); err != nil {
				return err
			}
			s.insertONUEvent(ctx, o, p.id, 0, "onu_offline", "warning", "ONU hilang dari walk berulang — offline", tx)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.autoCorrelate(ctx, o, forCorr)
	s.invalidateSnapshot()
	return nil
}

// autoCorrelate korelasi MAC otomatis: MAC ONU sama persis caller_id sesi
// PPPoE customer di router yang sama, unik di semua ONU OLT itu dan unik di
// presence router itu (kontrak §12.11, D34). Link manual tidak disentuh.
func (s *OLTService) autoCorrelate(ctx context.Context, o *OLT, readings []monitoring.ONUReading) {
	// caller_id per customer di router OLT.
	prows, err := s.DB.Read.QueryContext(ctx, `SELECT p.customer_id, lower(p.caller_id) FROM pppoe_presence p
                JOIN customers c ON c.id=p.customer_id WHERE c.router_id=?`, o.RouterID)
	if err != nil {
		return
	}
	custByMAC := map[string]int64{}
	macDup := map[string]bool{}
	for prows.Next() {
		var custID int64
		var mac string
		if prows.Scan(&custID, &mac) == nil && mac != "" {
			// caller_id dinormalkan sama seperti MAC ONU (kontrak: sama persis).
			norm := normalizeMACDomain(mac)
			if norm == "" {
				continue
			}
			if _, dup := custByMAC[norm]; dup {
				macDup[norm] = true
			}
			custByMAC[norm] = custID
		}
	}
	prows.Close()

	// MAC unik di semua ONU OLT ini + customer sudah terlink ONU lain ditolak.
	macSeen := map[string]bool{}
	for _, rd := range readings {
		mac := normalizeMACDomain(rd.MAC)
		if mac == "" {
			continue
		}
		if macSeen[mac] {
			macDup[mac] = true
		}
		macSeen[mac] = true
	}
	for _, rd := range readings {
		mac := normalizeMACDomain(rd.MAC)
		if mac == "" || macDup[mac] {
			continue
		}
		custID, ok := custByMAC[mac]
		if !ok {
			continue
		}
		// 1 customer tidak bisa punya 2 ONU (indeks unik); sudah terlink: lewati.
		var linked int64
		if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM onu_devices WHERE customer_id=?`, custID).Scan(&linked); err != nil || linked > 0 {
			continue
		}
		var onuID int64
		var curLink string
		if err := s.DB.Read.QueryRowContext(ctx, `SELECT id, link_source FROM onu_devices
                        WHERE olt_id=? AND mac=? AND (customer_id IS NULL OR link_source='auto')`, o.ID, mac).
			Scan(&onuID, &curLink); err != nil {
			continue
		}
		if _, err := s.DB.Write.ExecContext(ctx, `UPDATE onu_devices SET customer_id=?, link_source='auto',
                        linked_at=?, updated_at=? WHERE id=?`, custID, support.NowStr(), support.NowStr(), onuID); err == nil {
			s.insertONUEvent(ctx, o, onuID, custID, "onu_auto_linked", "info",
				"ONU terhubung otomatis dari kecocokan MAC unik", nil)
			s.invalidateSnapshot()
		}
	}
}

// sampleRx menyimpan sampel Rx hanya jika berubah minimal ambang delta atau
// sudah melewati interval minimum (kontrak §12.11, D32).
func (s *OLTService) sampleRx(st *oltSyncState, onuID int64, rxX10 *int, tx *sql.Tx) {
	if rxX10 == nil {
		return
	}
	st.mu2.Lock()
	lastX, hasX := st.rxLastX10[onuID]
	lastAt := st.rxLastAt[onuID]
	st.mu2.Unlock()
	delta := 0.0
	if hasX {
		delta = absFloat(float64(*rxX10-lastX) / 10.0)
	}
	intervalOK := lastAt.IsZero() || time.Since(lastAt) >= time.Duration(s.Env.ONURxSampleMinIntervalSec)*time.Second
	if hasX && delta < s.Env.ONURxSampleMinDeltaDB && !intervalOK {
		return
	}
	now := support.NowStr()
	_, err := tx.Exec(`INSERT INTO onu_rx_samples (onu_id, rx_dbm_x10, sampled_at) VALUES(?,?,?)`,
		onuID, *rxX10, now)
	if err == nil {
		st.mu2.Lock()
		st.rxLastX10[onuID] = *rxX10
		st.rxLastAt[onuID] = time.Now()
		st.mu2.Unlock()
	}
}

// RebootONU reboot berflag: FEATURE_ONU_REBOOT=true, community tulis ada,
// konfirmasi nama atau SN diketik ulang, audit, tanpa retry otomatis.
func (s *OLTService) RebootONU(ctx context.Context, onuID int64, confirm string, actorID int64, ip string) error {
	if !s.Env.FeatureONUReboot {
		return &ErrDitolak{Alasan: "FEATURE_ONU_REBOOT=false"}
	}
	var oltID int64
	var name, sn string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT olt_id, name, sn FROM onu_devices WHERE id=?`,
		onuID).Scan(&oltID, &name, &sn); err != nil {
		return &ErrDitolak{Alasan: "ONU tidak ditemukan"}
	}
	confirmN := strings.ToLower(strings.TrimSpace(confirm))
	if confirmN != strings.ToLower(name) && (sn == "" || confirmN != strings.ToLower(sn)) {
		return &ErrDitolak{Alasan: "konfirmasi nama atau serial number tidak cocok"}
	}
	o, err := s.Get(ctx, oltID)
	if err != nil {
		return err
	}
	_, commW, err := s.community(ctx, o)
	if err != nil || strings.TrimSpace(commW) == "" {
		return &ErrDitolak{Alasan: "community tulis kosong — reboot tidak diizinkan"}
	}
	rebootOID := monitoring.CustomRebootOID(o.CustomOIDJSON)
	if err := s.snmp().RebootONU(ctx, o.Host, o.SNMPPort, o.SNMPVersion, commW, rebootOID); err != nil {
		s.insertONUEvent(ctx, o, onuID, 0, "onu_reboot_gagal", "warning", "Perintah reboot ONU ditolak OLT (ter-mask)", nil)
		return &ErrKonflik{Alasan: "SNMP SET gagal — dilaporkan apa adanya, tanpa retry otomatis"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraONUReboot, "onu", onuID,
		fmt.Sprintf(`{"olt_id":%d,"name":%q}`, o.ID, name), ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.insertONUEvent(ctx, o, onuID, 0, "onu_reboot", "info", "Perintah reboot diterima OLT — status berikutnya dari walk", nil)
	return nil
}

// LinkONU manual admin/operator; selalu menang atas korelasi otomatis.
func (s *OLTService) LinkONU(ctx context.Context, onuID, customerID, actorID int64, ip string) error {
	var oltID, routerID int64
	var curCust sql.NullInt64
	var curLink string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT o.olt_id, l.router_id, o.customer_id, o.link_source
                FROM onu_devices o JOIN olts l ON l.id=o.olt_id WHERE o.id=?`,
		onuID).Scan(&oltID, &routerID, &curCust, &curLink); err != nil {
		return &ErrDitolak{Alasan: "ONU tidak ditemukan"}
	}
	var custRouter int64
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT router_id FROM customers WHERE id=?`,
		customerID).Scan(&custRouter); err != nil {
		return &ErrDitolak{Alasan: "customer tidak ditemukan"}
	}
	if custRouter != routerID {
		return &ErrDitolak{Alasan: "customer beda router dengan OLT — tidak digabung"}
	}
	// 1 customer tidak bisa punya 2 ONU.
	var linked int64
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM onu_devices
                WHERE customer_id=? AND id<>?`, customerID, onuID).Scan(&linked); err != nil {
		return err
	}
	if linked > 0 {
		return &ErrKonflik{Alasan: "customer sudah terhubung ONU lain"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE onu_devices SET customer_id=?, link_source='manual',
                linked_by=?, linked_at=?, updated_at=? WHERE id=?`,
		customerID, actorID, support.NowStr(), support.NowStr(), onuID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraONULinked, "onu", onuID,
		fmt.Sprintf(`{"customer_id":%d}`, customerID), ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidateSnapshot()
	return nil
}

// UnlinkONU melepas link manual atau otomatis; korelasi otomatis berikutnya
// boleh mengisi lagi jika syaratnya terpenuhi (kontrak §12.11).
func (s *OLTService) UnlinkONU(ctx context.Context, onuID, actorID int64, ip string) error {
	var oltID int64
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT olt_id FROM onu_devices WHERE id=?`, onuID).Scan(&oltID); err != nil {
		return &ErrDitolak{Alasan: "ONU tidak ditemukan"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE onu_devices SET customer_id=NULL, link_source='',
                linked_by=NULL, linked_at=NULL, updated_at=? WHERE id=?`, support.NowStr(), onuID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraONUUnlinked, "onu", onuID, `{}`, ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidateSnapshot()
	return nil
}

// markSyncBroken event olt_sync_putus 1 kali per episode; status ONU dan
// konfigurasi tidak berubah.
func (s *OLTService) markSyncBroken(ctx context.Context, o *OLT) {
	st := oltStateFor(o.ID)
	st.mu2.Lock()
	st.failCount++
	first := st.failCount == 1 && !st.broken
	if first {
		st.broken = true
	}
	st.mu2.Unlock()
	if _, err := s.DB.Write.Exec(`UPDATE olts SET last_error='walk gagal' WHERE id=?`, o.ID); err != nil {
		return
	}
	if first {
		_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, olt_id, jenis, severity, pesan, created_at)
                        VALUES(?, ?, 'olt_sync_putus', 'warning', ?, ?)`, o.RouterID, o.ID,
			"Walk SNMP gagal — status ONU terakhir tetap, berlabel basi", support.NowStr())
	}
}

// touchOLTSuccess memperbarui last_success_at dan last_onu_count maksimal
// 1 kali per menit per OLT (pola presence).
func (s *OLTService) touchOLTSuccess(o *OLT) {
	st := oltStateFor(o.ID)
	st.mu2.Lock()
	ok := time.Since(st.lastOKAt) >= time.Minute
	if ok {
		st.lastOKAt = time.Now()
	}
	st.mu2.Unlock()
	if !ok {
		return
	}
	var n int
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM onu_devices WHERE olt_id=?`, o.ID).Scan(&n)
	_, _ = s.DB.Write.Exec(`UPDATE olts SET last_success_at=?, last_error='', last_onu_count=? WHERE id=?`,
		support.NowStr(), n, o.ID)
}

// insertONUEvent menulis event ONU dalam transaksi walk bila tx diberikan
// (atomik dan bebas deadlock tulis serial); tx nil menulis langsung.
func (s *OLTService) insertONUEvent(ctx context.Context, o *OLT, onuID, customerID int64, jenis, severity, pesan string, tx *sql.Tx) {
	if s.Env.MonitoringDemo {
		return
	}
	exec := s.DB.Write.ExecContext
	if tx != nil {
		exec = tx.ExecContext
	}
	_, _ = exec(ctx, `INSERT INTO nodara_events
                (router_id, olt_id, onu_id, customer_id, jenis, severity, pesan, created_at)
                VALUES(?,?,?,?,?,?,?,?)`,
		o.RouterID, o.ID, nullID(onuID), nullID(customerID), jenis, severity, pesan, support.NowStr())
	if tx == nil && s.S != nil && s.S.Hub != nil {
		s.S.Hub.Broadcast("onu", map[string]any{"onu_id": onuID, "olt_id": o.ID, "jenis": jenis, "at": support.NowStr()})
	}
}

func (s *OLTService) invalidateSnapshot() {
	if s.S != nil && s.S.Nodara != nil {
		s.S.Nodara.InvalidateSnapshot()
	}
}

// ---- helper nilai nullable dan konversi kecil -----------------------------

// nullInt mengubah *int menjadi any untuk SQL (nil atau nilai).
func nullInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

// nullIntIfZero mengubah 0 menjadi NULL (kolom poll_interval nullable).
func nullIntIfZero(v int) any {
	if v == 0 {
		return nil
	}
	return v
}

func onlineAt(status, now string) any {
	if status == "online" {
		return now
	}
	return nil
}

func offlineAt(status, now string) any {
	if status == "offline" {
		return now
	}
	return nil
}

func sameNullable(a sql.NullInt64, b *int) bool {
	if !a.Valid {
		return b == nil
	}
	return b != nil && a.Int64 == int64(*b)
}

func rxStateLabel(state string) string {
	switch state {
	case "weak":
		return "weak (peringatan)"
	case "los":
		return "los (putus)"
	case "normal":
		return "normal"
	}
	return "tidak diketahui"
}

// normalizeMACDomain menyeragamkan MAC ke hex lowercase tanpa pemisah.
func normalizeMACDomain(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func jsonUnmarshalStrict(raw string, out any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

// isNumericOID memeriksa OID numerik dotted sederhana untuk custom_oid_json
// (kontrak §12.11: bukan objek OID numerik ditolak).
func isNumericOID(v string) bool {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "."))
	if v == "" {
		return false
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 64 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 10 {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// PeekWalk baca walk 1 OLT tanpa menulis onu_devices (CLI olt-poll-once).
func (s *OLTService) PeekWalk(ctx context.Context, oltID int64) ([]monitoring.ONUReading, error) {
	o, err := s.Get(ctx, oltID)
	if err != nil {
		return nil, err
	}
	comm, _, err := s.community(ctx, o)
	if err != nil {
		return nil, err
	}
	prof := monitoring.MergeProfile(monitoring.BuiltinProfiles()[o.ProfileKey], o.CustomOIDJSON)
	return s.snmp().WalkONU(ctx, o.Host, o.SNMPPort, o.SNMPVersion, comm, prof, s.Env.OLTWalkMaxOIDs)
}

package domain

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Aksi audit Modul 11.
const (
	ActNodaraSecretLinked = "nodara.secret_linked"
)

// NodaraService dideklarasikan di nodara_engine.go (Core + cache snapshot).
// File ini hanya menampung metode polling presence dan sinkron secret.

// memPresence state memori per router+username untuk diff (batas kontrak).
type memPresence struct {
	online     bool
	ip         string
	callerID   string
	lastOnline time.Time
}

var (
	nodaraMemMu  sync.Mutex
	nodaraMem    = map[int64]map[string]*memPresence{} // router_id -> username
	nodaraFailMu sync.Mutex
	nodaraFail   = map[int64]int{}       // router_id -> kegagalan beruntun
	nodaraLastOK = map[int64]time.Time{} // last success per router (throttle 1/menit)
	// nodaraOfflineAt menyimpan waktu offline per customer untuk mesin burst
	// dan kepastian offline pada engine; dihapus saat customer online lagi.
	nodaraOfflineAt = map[int64]time.Time{}
)

func memKey(username string) string { return strings.ToLower(username) }

// restClient menyusun klien REST dari baris router + env Modul 11.
func (s *NodaraService) restClient(ctx context.Context, r Router) (*monitoring.RESTClient, error) {
	if s.Env.NodaraRESTPass == "" {
		return nil, &ErrDitolak{Alasan: "NODARA_REST_PASS kosong — kolektor tidak jalan (banner aktivasi)"}
	}
	timeout := time.Duration(s.Env.NodaraRESTTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	return &monitoring.RESTClient{
		Scheme: s.Env.NodaraRESTScheme, Host: r.Host, Port: s.Env.NodaraRESTPort,
		User: s.Env.NodaraRESTUser, Password: s.Env.NodaraRESTPass,
		Timeout: timeout, Insecure: s.Env.NodaraRESTTLSInsecure,
	}, nil
}

// PollRouter 1 siklus presence untuk 1 router: baca sesi + secret REST,
// diff memori, tulis hanya perubahan dalam 1 transaksi (kontrak §12.11).
func (s *NodaraService) PollRouter(ctx context.Context, routerID int64) error {
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return err
	}
	cl, err := s.restClient(ctx, *r)
	if err != nil {
		return err
	}
	sessions, err := cl.ListActiveSessions(ctx)
	if err != nil {
		s.bumpFailure(routerID)
		return fmt.Errorf("presence polling gagal: %w", err)
	}
	secrets, serr := cl.ListSecrets(ctx)
	if serr != nil {
		s.bumpFailure(routerID)
		return fmt.Errorf("secret sync gagal: %w", serr)
	}
	nodaraFailMu.Lock()
	nodaraFail[routerID] = 0
	nodaraFailMu.Unlock()

	s.diffSessions(ctx, routerID, sessions)
	if err := s.syncSecrets(ctx, routerID, secrets); err != nil {
		return fmt.Errorf("tulis secret: %w", err)
	}
	// nodara_last_success_at maksimal 1 kali per menit per router.
	nodaraFailMu.Lock()
	last := nodaraLastOK[routerID]
	okToWrite := time.Since(last) >= time.Minute
	if okToWrite {
		nodaraLastOK[routerID] = time.Now()
	}
	nodaraFailMu.Unlock()
	if okToWrite {
		_, _ = s.DB.Write.ExecContext(ctx, `UPDATE routers SET nodara_last_success_at=?, nodara_last_error='' WHERE id=?`,
			support.NowStr(), routerID)
	}
	return nil
}

func (s *NodaraService) bumpFailure(routerID int64) {
	nodaraFailMu.Lock()
	nodaraFail[routerID]++
	n := nodaraFail[routerID]
	nodaraFailMu.Unlock()
	// sync_putus 1 kali per episode; pulih ditandai saat sukses kembali.
	if n == 1 {
		_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, jenis, severity, pesan, created_at)
                        VALUES(?, 'sync_putus', 'warning', ?, ?)`, routerID,
			"REST polling gagal — data basi berlabel, status tidak berubah", support.NowStr())
	}
}

// diffSessions diff memori: online baru, offline baru, perubahan IP/caller-id,
// sesi ganda; hanya diff yang ditulis. Username tak cocok customers masuk
// unmapped_secrets — tidak pernah auto-create customer (kontrak 12.5 #13).
func (s *NodaraService) diffSessions(ctx context.Context, routerID int64, sessions []monitoring.ActiveSession) {
	nodaraMemMu.Lock()
	m := nodaraMem[routerID]
	if m == nil {
		m = map[string]*memPresence{}
		nodaraMem[routerID] = m
	}
	seen := map[string]int{}
	type row struct {
		custID    int64
		name      string
		ip, cid   string
		uptimeSec int64
	}
	var mapped []row
	var unmapped []monitoring.ActiveSession
	for _, sess := range sessions {
		key := memKey(sess.Name)
		seen[key]++
		var custID int64
		err := s.DB.Read.QueryRowContext(ctx, `SELECT id FROM customers
                        WHERE lower(pppoe_username)=? AND router_id=?`, key, routerID).Scan(&custID)
		if err == nil {
			var up int64
			if uptime, perr := monitoring.ParseRouterOSUptime(sess.Uptime); perr == nil {
				up = uptime
			}
			mapped = append(mapped, row{custID: custID, name: sess.Name, ip: sess.Address, cid: sess.CallerID, uptimeSec: up})
		} else {
			unmapped = append(unmapped, sess)
		}
	}
	prev := m
	nodaraMemMu.Unlock()

	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()

	// Termap: tulis hanya perubahan (D24: secret baru tidak dibuat customer).
	for _, mr := range mapped {
		p := prev[memKey(mr.name)]
		wasOnline := p != nil && p.online
		if !wasOnline {
			nodaraOfflineAt[mr.custID] = time.Time{} // reset penanda offline
			if _, err := tx.ExecContext(ctx, `INSERT INTO pppoe_presence
                                (customer_id,router_id,online,session_count,ip_address,caller_id,uptime_sec,last_online_at,updated_at)
                                VALUES(?,?,?,?,?,?,?,?,?)
                                ON CONFLICT(customer_id) DO UPDATE SET online=excluded.online, session_count=excluded.session_count,
                                ip_address=excluded.ip_address, caller_id=excluded.caller_id, uptime_sec=excluded.uptime_sec,
                                last_online_at=CASE WHEN pppoe_presence.online=0 THEN excluded.last_online_at ELSE pppoe_presence.last_online_at END,
                                updated_at=excluded.updated_at`,
				mr.custID, routerID, 1, seen[memKey(mr.name)], mr.ip, mr.cid, mr.uptimeSec, now, now); err != nil {
				return
			}
			_, _ = tx.ExecContext(ctx, `INSERT INTO nodara_events (router_id, customer_id, jenis, severity, pesan, created_at)
                                VALUES(?,?,?,?,?,?)`, routerID, mr.custID, "customer_online", "info",
				fmt.Sprintf("PPPoE online: %s (%s)", mr.name, mr.ip), now)
		} else if p.ip != mr.ip || p.callerID != mr.cid {
			if _, err := tx.ExecContext(ctx, `UPDATE pppoe_presence SET session_count=?, ip_address=?, caller_id=?, updated_at=?
                                WHERE customer_id=?`, seen[memKey(mr.name)], mr.ip, mr.cid, now, mr.custID); err != nil {
				return
			}
		}
		nodaraMemMu.Lock()
		nodaraMem[routerID][memKey(mr.name)] = &memPresence{online: true, ip: mr.ip, callerID: mr.cid, lastOnline: time.Now()}
		nodaraMemMu.Unlock()
	}

	// Offline: sebelumnya online, sekarang tidak terlihat (D25: sesi ganda
	// tetap online sampai semua sesi putus).
	for key, p := range prev {
		if !p.online || seen[key] > 0 {
			continue
		}
		var custID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM customers
                        WHERE lower(pppoe_username)=? AND router_id=?`, key, routerID).Scan(&custID); err == nil {
			if _, err := tx.ExecContext(ctx, `UPDATE pppoe_presence SET online=0, session_count=0,
                                last_offline_at=?, updated_at=? WHERE customer_id=?`, now, now, custID); err != nil {
				return
			}
			nodaraOfflineAt[custID] = time.Now()
			_, _ = tx.ExecContext(ctx, `INSERT INTO nodara_events (router_id, customer_id, jenis, severity, pesan, created_at)
                                VALUES(?,?,?,?,?,?)`, routerID, custID, "customer_offline", "info",
				"PPPoE offline (tidak ada sesi aktif)", now)
		}
		nodaraMemMu.Lock()
		if nodaraMem[routerID] != nil {
			if p2 := nodaraMem[routerID][key]; p2 != nil {
				p2.online = false
			}
		}
		nodaraMemMu.Unlock()
	}

	// Belum termap: upsert unmapped_secrets.
	for _, u := range unmapped {
		if _, err := tx.ExecContext(ctx, `INSERT INTO unmapped_secrets
                        (router_id,pppoe_username,online,ip_address,caller_id,first_seen_at,last_seen_at)
                        VALUES(?,?,?,?,?,?,?)
                        ON CONFLICT(router_id,pppoe_username) DO UPDATE SET online=excluded.online,
                        ip_address=excluded.ip_address, caller_id=excluded.caller_id, last_seen_at=excluded.last_seen_at`,
			routerID, u.Name, 1, u.Address, u.CallerID, now, now); err != nil {
			return
		}
	}
	if err := tx.Commit(); err != nil {
		return
	}
}

// syncSecrets sinkron secret: secret_enabled, secret_seen_at,
// secret_missed_syncs. Secret hilang naikkan hitungan; kembali reset + event
// secret_kembali (kontrak §12.11).
func (s *NodaraService) syncSecrets(ctx context.Context, routerID int64, secrets []monitoring.PPPSecret) error {
	now := support.NowStr()
	seen := map[string]bool{}
	for _, sc := range secrets {
		key := memKey(sc.Name)
		seen[key] = true
		dis, _ := monitoring.ParseRouterOSBool(sc.Disabled)
		var custID int64
		err := s.DB.Read.QueryRowContext(ctx, `SELECT id FROM customers
                        WHERE lower(pppoe_username)=? AND router_id=?`, key, routerID).Scan(&custID)
		if err == nil {
			if _, err := s.DB.Write.ExecContext(ctx, `UPDATE customers SET secret_enabled=?, secret_seen_at=?
                                WHERE id=?`, boolInt(!dis), now, custID); err != nil {
				return err
			}
		} else {
			if _, err := s.DB.Write.ExecContext(ctx, `UPDATE unmapped_secrets SET secret_enabled=?
                                WHERE router_id=? AND pppoe_username=?`, boolInt(!dis), routerID, sc.Name); err != nil {
				return err
			}
		}
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, pppoe_username, secret_missed_syncs FROM customers
                WHERE router_id=? AND pppoe_username IS NOT NULL AND pppoe_username != ''`, routerID)
	if err != nil {
		return err
	}
	type missRow struct {
		id   int64
		name string
		n    int64
	}
	var missing []missRow
	for rows.Next() {
		var mr missRow
		if err := rows.Scan(&mr.id, &mr.name, &mr.n); err != nil {
			rows.Close()
			return err
		}
		if !seen[memKey(mr.name)] {
			missing = append(missing, mr)
		}
	}
	rows.Close()
	for _, mr := range missing {
		if _, err := s.DB.Write.ExecContext(ctx, `UPDATE customers SET secret_missed_syncs=secret_missed_syncs+1
                        WHERE id=?`, mr.id); err != nil {
			return err
		}
		if mr.n == 0 {
			_, _ = s.DB.Write.ExecContext(ctx, `INSERT INTO nodara_events (router_id, customer_id, jenis, severity, pesan, created_at)
                                VALUES(?,?,?,?,?,?)`, routerID, mr.id, "secret_hilang", "warning",
				"Secret tidak terlihat di sinkron secret", now)
		}
	}
	return nil
}

// LinkUnmapped hubungkan secret belum termap ke customer existing (Bab 13).
// Customer beda router tidak digabung diam-diam (kontrak §12.11).
func (s *NodaraService) LinkUnmapped(ctx context.Context, unmappedID, customerID int64, actorID int64, ip string) error {
	var routerID int64
	var username string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT router_id, pppoe_username FROM unmapped_secrets WHERE id=?`,
		unmappedID).Scan(&routerID, &username); err != nil {
		return &ErrDitolak{Alasan: "secret belum termap tidak ditemukan"}
	}
	var custRouter int64
	var curUser sql.NullString
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT router_id, pppoe_username FROM customers WHERE id=?`,
		customerID).Scan(&custRouter, &curUser); err != nil {
		return &ErrDitolak{Alasan: "customer tidak ditemukan"}
	}
	if curUser.Valid && curUser.String != "" && curUser.String != username {
		return &ErrDitolak{Alasan: "customer sudah terikat username lain"}
	}
	if custRouter != routerID {
		return &ErrDitolak{Alasan: "customer terdaftar di router lain — tidak digabung diam-diam"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET pppoe_username=?, updated_at=? WHERE id=?`,
		username, support.NowStr(), customerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM unmapped_secrets WHERE id=?`, unmappedID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraSecretLinked, "customer", customerID,
		fmt.Sprintf(`{"pppoe_username":%q,"router_id":%d}`, username, routerID), ip); err != nil {
		return err
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// PeekSessions baca sesi aktif 1 router tanpa menulis presence (CLI).
func (s *NodaraService) PeekSessions(ctx context.Context, routerID int64) ([]monitoring.ActiveSession, error) {
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	cl, err := s.restClient(ctx, *r)
	if err != nil {
		return nil, err
	}
	return cl.ListActiveSessions(ctx)
}

// PeekSecrets baca secret 1 router tanpa menulis customers (CLI).
func (s *NodaraService) PeekSecrets(ctx context.Context, routerID int64) ([]monitoring.PPPSecret, error) {
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	cl, err := s.restClient(ctx, *r)
	if err != nil {
		return nil, err
	}
	return cl.ListSecrets(ctx)
}

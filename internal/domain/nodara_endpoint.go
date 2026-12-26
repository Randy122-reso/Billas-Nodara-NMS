package domain

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// EndpointService Modul 11: klien IP statis — CRUD, mentitik, ping bergiliran
// dari router pemiliknya, dan penilaian status tanpa ping dari counter queue
// (kontrak §12.11). Endpoint tidak masuk denominator dan tidak mengubah warna
// node; event endpoint severity info sehingga tidak terkirim kanal default.
type EndpointService struct{ Core }

// Endpoint model baris monitored_endpoints.
type Endpoint struct {
	ID            int64
	RouterID      int64
	CustomerID    int64
	ODPID         int64
	Name          string
	IPAddress     string
	QueueName     string
	Label         string
	Note          string
	Wilayah       string
	WilayahManual bool
	Lat           *float64
	Lng           *float64
	Online        bool
	FailCount     int
	LatencyMs     *int64
	IsActive      bool
}

// EndpointForm input create/update.
type EndpointForm struct {
	RouterID   int64
	CustomerID int64
	ODPID      int64
	Name       string
	IPAddress  string
	QueueName  string
	Label      string
	Note       string
	Wilayah    string
	IsActive   bool
}

// List endpoint aktif.
func (s *EndpointService) List(ctx context.Context) ([]Endpoint, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, router_id, customer_id, odp_id, name, ip_address,
                queue_name, label, note, wilayah, wilayah_manual, lat, lng, online, fail_count, latency_ms, is_active
                FROM monitored_endpoints WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Endpoint
	for rows.Next() {
		var e Endpoint
		var cust, odp sql.NullInt64
		var lat, lng sql.NullFloat64
		var latMs sql.NullInt64
		var online, active int
		if err := rows.Scan(&e.ID, &e.RouterID, &cust, &odp, &e.Name, &e.IPAddress, &e.QueueName,
			&e.Label, &e.Note, &e.Wilayah, &e.WilayahManual, &lat, &lng, &online, &e.FailCount,
			&latMs, &active); err != nil {
			continue
		}
		e.CustomerID = cust.Int64
		e.ODPID = odp.Int64
		if lat.Valid {
			v := lat.Float64
			e.Lat = &v
		}
		if lng.Valid {
			v := lng.Float64
			e.Lng = &v
		}
		e.Online = online == 1
		if latMs.Valid {
			v := latMs.Int64
			e.LatencyMs = &v
		}
		e.IsActive = active == 1
		out = append(out, e)
	}
	return out, nil
}

// Get 1 endpoint.
func (s *EndpointService) Get(ctx context.Context, id int64) (*Endpoint, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, &ErrDitolak{Alasan: "endpoint tidak ditemukan"}
}

// validate form endpoint.
func (s *EndpointService) validate(f *EndpointForm) error {
	if strings.TrimSpace(f.Name) == "" {
		return &ErrDitolak{Alasan: "nama endpoint wajib diisi"}
	}
	if strings.TrimSpace(f.IPAddress) == "" {
		return &ErrDitolak{Alasan: "alamat IP endpoint wajib diisi"}
	}
	return nil
}

// Create endpoint; kuota tidak berlaku — endpoint bukan router/OLT berlisensi.
func (s *EndpointService) Create(ctx context.Context, f EndpointForm, actorID int64, ip string) (int64, error) {
	if err := s.validate(&f); err != nil {
		return 0, err
	}
	now := support.NowStr()
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO monitored_endpoints
                (router_id, customer_id, odp_id, name, ip_address, queue_name, label, note, wilayah,
                 is_active, created_at, updated_at)
                VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.RouterID, nullID(f.CustomerID), nullID(f.ODPID), f.Name, f.IPAddress, f.QueueName,
		f.Label, f.Note, f.Wilayah, boolInt(f.IsActive), now, now)
	if err != nil {
		return 0, &ErrKonflik{Alasan: "IP endpoint sudah dipakai di router itu"}
	}
	id, _ := res.LastInsertId()
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraEndpointCreated, "endpoint", id,
		fmt.Sprintf(`{"name":%q,"ip":%q}`, f.Name, f.IPAddress), ip)
	s.invalidateSnapshot()
	return id, nil
}

// Update endpoint.
func (s *EndpointService) Update(ctx context.Context, id int64, f EndpointForm, actorID int64, ip string) error {
	if err := s.validate(&f); err != nil {
		return err
	}
	_, err := s.DB.Write.ExecContext(ctx, `UPDATE monitored_endpoints SET router_id=?, customer_id=?,
                odp_id=?, name=?, ip_address=?, queue_name=?, label=?, note=?, wilayah=?, is_active=?, updated_at=?
                WHERE id=? AND deleted_at IS NULL`,
		f.RouterID, nullID(f.CustomerID), nullID(f.ODPID), f.Name, f.IPAddress, f.QueueName,
		f.Label, f.Note, f.Wilayah, boolInt(f.IsActive), support.NowStr(), id)
	if err != nil {
		return &ErrKonflik{Alasan: "IP endpoint sudah dipakai di router itu"}
	}
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraEndpointUpdated, "endpoint", id,
		fmt.Sprintf(`{"name":%q,"ip":%q,"active":%v}`, f.Name, f.IPAddress, f.IsActive), ip)
	s.invalidateSnapshot()
	return nil
}

// Delete soft delete endpoint.
func (s *EndpointService) Delete(ctx context.Context, id, actorID int64, ip string) error {
	now := support.NowStr()
	if _, err := s.DB.Write.ExecContext(ctx, `UPDATE monitored_endpoints SET deleted_at=?, is_active=0,
                updated_at=? WHERE id=? AND deleted_at IS NULL`, now, now, id); err != nil {
		return err
	}
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraEndpointDeleted, "endpoint", id, `{"soft_delete":true}`, ip)
	s.invalidateSnapshot()
	return nil
}

// Point mentitik endpoint: waris wilayah dan paste yang sama dengan pelanggan
// (kontrak §12.11); suffix endpoint tidak dihitung.
func (s *EndpointService) Point(ctx context.Context, id int64, lat, lng float64, wilayah string, manual bool, actorID int64, ip string) error {
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return &ErrDitolak{Alasan: "koordinat di luar jangkauan"}
	}
	inherit := ""
	if wilayah == "" {
		nodeSvc := &NodaraNodeService{s.Core}
		sug, _, _ := nodeSvc.SuggestWilayah(ctx, lat, lng)
		inherit = sug
	}
	use := wilayah
	if use == "" {
		use = inherit
	}
	manualInt := 0
	if manual || wilayah != "" {
		manualInt = 1
	}
	if _, err := s.DB.Write.ExecContext(ctx, `UPDATE monitored_endpoints SET lat=?, lng=?,
                wilayah=?, wilayah_manual=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		lat, lng, use, manualInt, support.NowStr(), id); err != nil {
		return err
	}
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraPointSaved, "endpoint", id,
		fmt.Sprintf(`{"lat":%.4f,"lng":%.4f}`, lat, lng), ip)
	s.invalidateSnapshot()
	return nil
}

// PingAll 1 siklus ping endpoint: batch STATIC_PING_BATCH tiap interval dari
// router pemiliknya (kontrak §12.11). Transisi: 2 gagal berturut-turut offline,
// 1 berhasil langsung online; tulisan digabung per batch 1 transaksi.
func (s *EndpointService) PingAll(ctx context.Context) (checked int) {
	if !s.Env.FeatureStaticEndpoints {
		return 0
	}
	endpoints, err := s.List(ctx)
	if err != nil {
		return 0
	}
	var batch []Endpoint
	for _, e := range endpoints {
		if !e.IsActive {
			continue
		}
		batch = append(batch, e)
		if len(batch) >= s.Env.StaticPingBatch {
			s.pingBatch(ctx, batch)
			checked += len(batch)
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		s.pingBatch(ctx, batch)
		checked += len(batch)
	}
	return checked
}

// pingBatch mengeksekusi 1 batch ping dan menulis transisi dalam 1 transaksi.
func (s *EndpointService) pingBatch(ctx context.Context, batch []Endpoint) {
	type result struct {
		ep      Endpoint
		online  bool
		latency int64
		known   bool // ping dijalankan (bukan mode tanpa ping)
		stale   bool // telemetri router basi
	}
	var results []result
	for _, e := range batch {
		if s.Env.FeatureMonitoringPing {
			st := telStateFor(e.RouterID)
			st.mu.Lock()
			conn := st.conn
			st.mu.Unlock()
			if conn == nil {
				// Telemetri router putus: endpoint berlabel basi, bukan offline.
				results = append(results, result{ep: e, stale: true})
				continue
			}
			cctx, cancel := context.WithTimeout(ctx, time.Duration(s.Env.StaticPingTimeoutSec)*time.Second)
			res, err := conn.Ping(cctx, e.IPAddress, s.Env.StaticPingCount)
			cancel()
			online := err == nil && res.Received > 0
			r := result{ep: e, online: online, known: true}
			if online {
				r.latency = int64(res.AvgMs + 0.5)
			}
			results = append(results, r)
		} else {
			// Ping mati: status dari counter queue (kontrak §12.11).
			online, known := s.queueInference(e)
			results = append(results, result{ep: e, online: online, known: known})
		}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	for _, r := range results {
		e := r.ep
		if r.stale {
			// Hanya catat waktu ping, status tidak berubah.
			_, _ = tx.ExecContext(ctx, `UPDATE monitored_endpoints SET last_ping_at=?, updated_at=? WHERE id=?`,
				now, now, e.ID)
			continue
		}
		if r.online {
			fail := 0
			wasOffline := !e.Online
			var lat any
			if r.latency > 0 {
				lat = r.latency
			} else {
				lat = nil
			}
			if _, err := tx.ExecContext(ctx, `UPDATE monitored_endpoints SET online=1, fail_count=?,
                                latency_ms=?, last_ping_at=?, last_online_at=CASE WHEN online=0 THEN ? ELSE last_online_at END,
                                updated_at=? WHERE id=?`, fail, lat, now, now, now, e.ID); err != nil {
				continue
			}
			if wasOffline {
				s.insertEndpointEvent(ctx, e, "endpoint_online", "info", "Endpoint IP statis online kembali")
			}
		} else {
			fail := e.FailCount + 1
			label := ""
			if !r.known {
				label = " tanpa ping (queue)"
			}
			if fail >= 2 && e.Online {
				if _, err := tx.ExecContext(ctx, `UPDATE monitored_endpoints SET online=0, fail_count=?,
                                        last_ping_at=?, last_offline_at=?, updated_at=? WHERE id=?`,
					fail, now, now, now, e.ID); err != nil {
					continue
				}
				s.insertEndpointEvent(ctx, e, "endpoint_offline", "info",
					"Endpoint IP statis offline"+label)
			} else if fail >= 2 && !e.Online {
				// Tetap offline: update counter dan waktu saja.
				if _, err := tx.ExecContext(ctx, `UPDATE monitored_endpoints SET fail_count=?,
                                        last_ping_at=?, updated_at=? WHERE id=?`, fail, now, now, e.ID); err != nil {
					continue
				}
			} else {
				if _, err := tx.ExecContext(ctx, `UPDATE monitored_endpoints SET fail_count=?,
                                        last_ping_at=?, updated_at=? WHERE id=?`, fail, now, now, e.ID); err != nil {
					continue
				}
			}
		}
	}
	_ = tx.Commit()
	s.invalidateSnapshot()
}

// queueInference menilai endpoint tanpa ping: queue namanya persis
// monitored_endpoints.queue_name; counter bergerak berarti online, diam
// 3 siklus telemetri berturut-turut berarti offline berlabel tanpa ping,
// queue tidak ditemukan berarti unknown (tidak diubah).
func (s *EndpointService) queueInference(e Endpoint) (online bool, known bool) {
	if e.QueueName == "" {
		return false, false
	}
	st := telStateFor(e.RouterID)
	st.mu.Lock()
	qc, ok := st.qPrev[e.QueueName]
	rate, hasRate := st.qRates[e.QueueName]
	st.mu.Unlock()
	if !ok {
		return false, false // queue tidak ditemukan: unknown, bukan offline
	}
	_ = qc
	if hasRate && (rate[0] > 0 || rate[1] > 0) {
		return true, true
	}
	// Counter diam: offline bila telemetri segar, unknown bila basi.
	st2 := telStateFor(e.RouterID)
	st2.mu.Lock()
	fresh := st2.failCount == 0 && !st2.lastOKAt.IsZero() &&
		time.Since(st2.lastOKAt) < 3*time.Duration(s.Env.TelemetryPollSec)*time.Second
	st2.mu.Unlock()
	if !fresh {
		return false, false
	}
	return false, true
}

func (s *EndpointService) insertEndpointEvent(ctx context.Context, e Endpoint, jenis, severity, pesan string) {
	if s.Env.MonitoringDemo {
		return
	}
	_, _ = s.DB.Write.ExecContext(ctx, `INSERT INTO nodara_events
                (router_id, endpoint_id, customer_id, jenis, severity, pesan, created_at)
                VALUES(?,?,?,?,?,?,?)`,
		e.RouterID, nullID(e.ID), nullID(e.CustomerID), jenis, severity, pesan, support.NowStr())
	if s.S != nil && s.S.Hub != nil {
		s.S.Hub.Broadcast("endpoint", map[string]any{"endpoint_id": e.ID, "jenis": jenis, "at": support.NowStr()})
	}
}

// EndpointRates rate bps endpoint dari queue non-dinamis yang namanya persis
// queue_name (kontrak §12.11). Queue dinamis tidak pernah dicocokkan.
func (s *EndpointService) EndpointRates(routerID, endpointID int64) (int64, int64) {
	var queueName string
	if err := s.DB.Read.QueryRow(`SELECT queue_name FROM monitored_endpoints WHERE id=?`,
		endpointID).Scan(&queueName); err != nil || queueName == "" {
		return 0, 0
	}
	if s.S == nil || s.S.Telemetry == nil {
		return 0, 0
	}
	return s.S.Telemetry.QueueRatesByName(routerID, queueName)
}

func (s *EndpointService) invalidateSnapshot() {
	if s.S != nil && s.S.Nodara != nil {
		s.S.Nodara.InvalidateSnapshot()
	}
}

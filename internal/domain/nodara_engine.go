package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Bagian mesin Modul 11: agregasi status node, episode down/pulih, notifikasi,
// delta SSE, dan snapshot JSON (kontrak §12.11, Lampiran A.1).

// NodaraService Modul 11: presence polling adaptif, diff tulis hanya perubahan,
// sinkron secret 600 detik, belum termap, event (kontrak §12.11).
// Kolektor hanya membaca; tidak menulis uang.
type NodaraService struct {
	Core
	snapMu    sync.Mutex
	snapCache []byte
	snapAt    time.Time
}

// InvalidateSnapshot membuang cache snapshot.
func (s *NodaraService) InvalidateSnapshot() {
	s.snapMu.Lock()
	s.snapCache = nil
	s.snapMu.Unlock()
}

// settingInt membaca settings integer DB-first lalu fallback env/default.
func (s *NodaraService) settingInt(ctx context.Context, key string, def int) int {
	if s.S == nil || s.S.Settings == nil {
		return def
	}
	if v, err := s.S.Settings.Get(ctx, key); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

// StatusConfig membaca ambang status dari settings (menang) atau env.
func (s *NodaraService) StatusConfig(ctx context.Context) StatusConfig {
	return StatusConfig{
		DownPercent:      s.settingInt(ctx, "nodara.status_down_percent", s.Env.NodaraDownPercent),
		WarnPercent:      s.settingInt(ctx, "nodara.status_warn_percent", s.Env.NodaraWarnPercent),
		DownMinCustomers: s.settingInt(ctx, "nodara.status_down_min_customers", s.Env.NodaraDownMinCustomers),
		HoldSec:          s.settingInt(ctx, "nodara.status_hold_sec", s.Env.NodaraHoldSec),
		BurstWindowSec:   s.Env.NodaraBurstWindowSec,
	}
}

// RxThreshold membaca ambang Rx lemah/LOS dari settings lalu env.
func (s *NodaraService) RxThreshold(ctx context.Context) (warnDbm, losDbm int) {
	warnDbm = s.settingInt(ctx, "monitoring.rx_warn_dbm", s.Env.ONURxWarnDBM)
	losDbm = s.settingInt(ctx, "monitoring.rx_los_dbm", s.Env.ONURxLOSDBM)
	return
}

// effectiveInterval interval polling efektif per router (10,15,20,maks 30).
func nodaraEffectiveInterval(base, maxSec, fails int) int {
	if maxSec < base {
		maxSec = base
	}
	if fails <= 0 {
		return base
	}
	if fails >= 3 {
		return maxSec
	}
	steps := []int{base, 15, 20}
	v := steps[fails]
	if v < base {
		v = base
	}
	if v > maxSec {
		v = maxSec
	}
	return v
}

// effectivePollInterval membaca kegagalan beruntun router.
func (s *NodaraService) effectivePollInterval(routerID int64) int {
	nodaraFailMu.Lock()
	fails := nodaraFail[routerID]
	nodaraFailMu.Unlock()
	return nodaraEffectiveInterval(s.Env.NodaraPollActiveSec, s.Env.NodaraPollActiveMaxSec, fails)
}

// DataBasi menilai apakah data router basi (melebihi staleAfterPolls x
// interval efektif). Juga mengembalikan umur data detik.
func (s *NodaraService) DataBasi(ctx context.Context, routerID int64) (bool, int) {
	var last sql.NullString
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT nodara_last_success_at FROM routers WHERE id=?`, routerID).Scan(&last); err != nil {
		return true, 0
	}
	if !last.Valid || strings.TrimSpace(last.String) == "" {
		return true, 0
	}
	t, err := support.ParseWaktu(last.String)
	if err != nil {
		return true, 0
	}
	age := int(time.Since(t).Seconds())
	if age < 0 {
		age = 0
	}
	eff := s.effectivePollInterval(routerID)
	limit := s.Env.NodaraStaleAfterPolls * eff
	return age > limit, age
}

// routerStaleMap memetakan router_id -> basi untuk router aktif.
func (s *NodaraService) routerStaleMap(ctx context.Context) map[int64]bool {
	out := map[int64]bool{}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id FROM routers WHERE is_active=1`)
	if err != nil {
		return out
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		stale, _ := s.DataBasi(ctx, id)
		out[id] = stale
	}
	return out
}

// insertEvent menulis 1 event nodara_events dan mengembalikan id-nya.
func (s *NodaraService) insertEvent(ctx context.Context, routerID, nodeID, customerID, oltID, onuID, endpointID int64,
	jenis, severity, pesan string, terdampak, total int, episodeKey string) int64 {
	if s.Env.MonitoringDemo {
		return 0
	}
	now := support.NowStr()
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO nodara_events
		(router_id,node_id,customer_id,olt_id,onu_id,endpoint_id,jenis,severity,pesan,terdampak,total,episode_key,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		nullID(routerID), nullID(nodeID), nullID(customerID), nullID(oltID), nullID(onuID), nullID(endpointID),
		jenis, severity, pesan, terdampak, total, episodeKey, now)
	if err != nil {
		return 0
	}
	id, _ := res.LastInsertId()
	delta := map[string]any{
		"id": id, "jenis": jenis, "severity": severity, "pesan": pesan,
		"router_id": routerID, "node_id": nodeID, "customer_id": customerID,
		"terdampak": terdampak, "total": total, "created_at": now,
	}
	if s.S != nil && s.S.Hub != nil {
		s.S.Hub.Broadcast("event", delta)
	}
	return id
}

// RefreshEngine menghitung ulang status semua node dari presence, ONU, dan
// data basi; membuat event/episode/outbox hanya saat transisi; lalu
// membuang cache snapshot. Tidak menulis bila tidak ada perubahan.
func (s *NodaraService) RefreshEngine(ctx context.Context) {
	if s.Env.MonitoringDemo {
		s.InvalidateSnapshot()
		return
	}
	cfg := s.StatusConfig(ctx)
	staleMap := s.routerStaleMap(ctx)
	warnDbm, losDbm := s.RxThreshold(ctx)

	type nodeRow struct {
		ID, RouterID, ParentID int64
		Type, Nama, Kode       string
		Wilayah                string
		Lat, Lng               *float64
		old                    nodeStateRow
		hasOld                 bool
		perawatan              bool
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT n.id, n.router_id, COALESCE(n.parent_id,0), n.type, n.nama,
		COALESCE(n.kode_tampil,''), COALESCE(n.wilayah,''), n.lat, n.lng
		FROM network_nodes n WHERE n.deleted_at IS NULL ORDER BY n.id`)
	if err != nil {
		return
	}
	nodes := map[int64]*nodeRow{}
	var order []int64
	for rows.Next() {
		n := &nodeRow{}
		var lat, lng sql.NullFloat64
		if err := rows.Scan(&n.ID, &n.RouterID, &n.ParentID, &n.Type, &n.Nama, &n.Kode, &n.Wilayah, &lat, &lng); err != nil {
			continue
		}
		if lat.Valid {
			v := lat.Float64
			n.Lat = &v
		}
		if lng.Valid {
			v := lng.Float64
			n.Lng = &v
		}
		nodes[n.ID] = n
		order = append(order, n.ID)
	}
	rows.Close()
	if len(order) == 0 {
		s.InvalidateSnapshot()
		return
	}

	// State lama.
	oldStates := map[int64]nodeStateRow{}
	srows, err := s.DB.Read.QueryContext(ctx, `SELECT node_id, status, eligible, online, offline, persen_offline,
		burst, certainty, onu_offline_eligible, onu_online_eligible, onu_unknown_eligible,
		candidate_since, down_since, episode_key FROM node_status_state`)
	if err == nil {
		for srows.Next() {
			var st nodeStateRow
			var burst int
			if err := srows.Scan(&st.nodeID, &st.status, &st.eligible, &st.online, &st.offline, &st.persen,
				&burst, &st.certainty, &st.onuOff, &st.onuOn, &st.onuUnknown, &st.candidateSince,
				&st.downSince, &st.episodeKey); err != nil {
				continue
			}
			st.burst = burst == 1
			oldStates[st.nodeID] = st
		}
		srows.Close()
	}
	for _, n := range nodes {
		if st, ok := oldStates[n.ID]; ok {
			n.old = st
			n.hasOld = true
		}
	}

	// Perawatan aktif: node + keturunannya.
	now := support.Now()
	nowStr := support.FormatWaktu(now)
	maintNodes := map[int64]bool{}
	mrows, err := s.DB.Read.QueryContext(ctx, `SELECT node_id FROM maintenance_windows
		WHERE node_id IS NOT NULL AND mulai_at <= ? AND selesai_at > ?`, nowStr, nowStr)
	if err == nil {
		for mrows.Next() {
			var id int64
			if mrows.Scan(&id) == nil {
				maintNodes[id] = true
			}
		}
		mrows.Close()
	}
	// Kumpulkan keturunan.
	children := map[int64][]int64{}
	for _, id := range order {
		p := nodes[id].ParentID
		if p > 0 {
			children[p] = append(children[p], id)
		}
	}
	var markMaint func(id int64)
	markMaint = func(id int64) {
		n := nodes[id]
		if n == nil || n.perawatan {
			return
		}
		if maintNodes[id] {
			n.perawatan = true
		}
		for _, c := range children[id] {
			markMaint(c)
			if nodes[c] != nil && nodes[c].perawatan {
				n.perawatan = true
			}
		}
	}
	for _, id := range order {
		markMaint(id)
	}

	// Presence.
	presence := map[int64]bool{}
	sessions := map[int64]int{}
	prows, err := s.DB.Read.QueryContext(ctx, `SELECT customer_id, online, session_count FROM pppoe_presence`)
	if err == nil {
		for prows.Next() {
			var cid int64
			var on, sc int
			if prows.Scan(&cid, &on, &sc) == nil {
				presence[cid] = on == 1
				sessions[cid] = sc
			}
		}
		prows.Close()
	}

	// ONU terhubung per customer.
	type onuLink struct {
		id       int64
		status   string
		rxState  string
		rxDbmX10 *int
		oltID    int64
	}
	onuByCust := map[int64]onuLink{}
	orows, err := s.DB.Read.QueryContext(ctx, `SELECT o.customer_id, o.id, o.status, o.rx_state, o.rx_dbm_x10, o.olt_id
		FROM onu_devices o JOIN olts l ON l.id=o.olt_id
		WHERE o.customer_id IS NOT NULL AND l.deleted_at IS NULL`)
	if err == nil {
		for orows.Next() {
			var cid, oid, oltID int64
			var status, rxState string
			var rx sql.NullInt64
			if orows.Scan(&cid, &oid, &status, &rxState, &rx, &oltID) == nil {
				ol := onuLink{id: oid, status: status, rxState: rxState, oltID: oltID}
				if rx.Valid {
					v := int(rx.Int64)
					ol.rxDbmX10 = &v
				}
				onuByCust[cid] = ol
			}
		}
		orows.Close()
	}

	// Pelanggan.
	today := support.HariIni()
	type custRow struct {
		id, odpID, routerID int64
		status, name        string
		ikut, secretEnable  int
		missed              int
		guarantee           sql.NullString
		online              bool
		offlineSince        time.Time
		hasOffline          bool
		onu                 *onuLink
	}
	crows, err := s.DB.Read.QueryContext(ctx, `SELECT id, full_name, status, COALESCE(odp_id,0), COALESCE(router_id,0),
		ikut_hitung, secret_enabled, secret_missed_syncs, service_guaranteed_until FROM customers
		WHERE status IN ('active','isolated')`)
	if err != nil {
		s.InvalidateSnapshot()
		return
	}
	var custs []*custRow
	for crows.Next() {
		c := &custRow{}
		if err := crows.Scan(&c.id, &c.name, &c.status, &c.odpID, &c.routerID, &c.ikut, &c.secretEnable, &c.missed, &c.guarantee); err != nil {
			continue
		}
		c.online = presence[c.id]
		custs = append(custs, c)
	}
	crows.Close()
	nodaraMemMu.Lock()
	for _, c := range custs {
		if !c.online {
			if t, ok := nodaraOfflineAt[c.id]; ok {
				c.offlineSince = t
				c.hasOffline = true
			}
		}
	}
	nodaraMemMu.Unlock()

	type agg struct {
		eligible, online, offline, burstOff int
		onuOff, onuOn, onuUnknown           int
	}
	aggs := map[int64]*agg{}
	for _, id := range order {
		aggs[id] = &agg{}
	}
	// Naikkan kontribusi pelanggan ke ODP dan semua induk.
	addToAncestors := func(nodeID int64, fn func(*agg)) {
		seen := map[int64]bool{}
		for nodeID > 0 && !seen[nodeID] {
			seen[nodeID] = true
			n := nodes[nodeID]
			if n == nil {
				break
			}
			if a := aggs[nodeID]; a != nil {
				fn(a)
			}
			nodeID = n.ParentID
		}
	}
	for _, c := range custs {
		if c.odpID == 0 || nodes[c.odpID] == nil {
			continue
		}
		node := nodes[c.odpID]
		if node.RouterID != c.routerID {
			continue
		}
		elig := c.ikut == 1 && c.secretEnable == 1 && c.missed < 2
		guaranteeActive := false
		if c.guarantee.Valid && c.guarantee.String != "" {
			if g, err := support.ParseTanggal(c.guarantee.String); err == nil && !today.After(support.TimeDay(g).Time()) {
				guaranteeActive = true
			}
		}
		if c.status == "isolated" && !guaranteeActive {
			elig = false
		}
		if c.status != "active" && !(c.status == "isolated" && guaranteeActive) {
			elig = false
		}
		if !elig {
			continue
		}
		online := c.online
		offline := !online
		burstOff := offline && c.hasOffline && now.Sub(c.offlineSince) <= time.Duration(cfg.BurstWindowSec)*time.Second
		if ol, ok := onuByCust[c.id]; ok {
			c.onu = &ol
		}
		addToAncestors(c.odpID, func(a *agg) {
			a.eligible++
			if online {
				a.online++
			} else {
				a.offline++
				if burstOff {
					a.burstOff++
				}
				if c.onu != nil {
					switch {
					case c.onu.status == "online":
						a.onuOn++
					case c.onu.status == "offline" || c.onu.rxState == "los":
						a.onuOff++
					default:
						a.onuUnknown++
					}
				} else {
					a.onuUnknown++
				}
			}
		})
	}

	// Episode transitions.
	for _, id := range order {
		n := nodes[id]
		a := aggs[id]
		old := n.old
		stale := staleMap[n.RouterID]
		// Data router nonaktif / belum pernah sukses dianggap basi.
		pct := 0
		if a.eligible > 0 {
			pct = a.offline * 100 / a.eligible
		}
		persen := pct
		burst := a.eligible > 0 && a.burstOff*100 >= a.eligible*50
		var candSince *time.Time
		if old.candidateSince.Valid && old.candidateSince.String != "" {
			if t, err := support.ParseWaktu(old.candidateSince.String); err == nil {
				candSince = &t
			}
		}
		certainty := CertaintyONU(a.eligible, a.onuOff, a.onuOn)

		// Kandidat merah berdasarkan ambang (belum memandang basi).
		candCond := a.eligible >= cfg.DownMinCustomers && persen >= cfg.DownPercent
		if stale {
			// Data basi: status tampil abu, episode & kandidat ditahan.
			status := "abu"
			s.writeNodeStateIfChanged(ctx, n.hasOld, old, nodeStateRow{
				nodeID: id, status: status, eligible: a.eligible, online: a.online, offline: a.offline,
				persen: persen, burst: burst, certainty: certainty,
				onuOff: a.onuOff, onuOn: a.onuOn, onuUnknown: a.onuUnknown,
				candidateSince: old.candidateSince, downSince: old.downSince, episodeKey: old.episodeKey,
			})
			if old.status != status {
				s.BroadcastNodeStatus(id, status, a.eligible, a.online, a.offline, certainty)
			}
			continue
		}

		var ns NodeStatus
		if candCond {
			if candSince == nil {
				nowt := now
				candSince = &nowt
				old.candidateSince = sql.NullString{String: nowStr, Valid: true}
			}
			ns = HitungStatus(NodeInput{
				Eligible: a.eligible, Online: a.online, Offline: a.offline,
				OfflineDalamBurst: a.burstOff, KandidatSejak: candSince, Sekarang: now,
			}, cfg)
		} else {
			candSince = nil
			ns = HitungStatus(NodeInput{
				Eligible: a.eligible, Online: a.online, Offline: a.offline,
				OfflineDalamBurst: a.burstOff, Sekarang: now,
			}, cfg)
		}

		newState := nodeStateRow{
			nodeID: id, status: ns.Status, eligible: a.eligible, online: a.online, offline: a.offline,
			persen: ns.PersenOffline, burst: ns.Burst, certainty: certainty,
			onuOff: a.onuOff, onuOn: a.onuOn, onuUnknown: a.onuUnknown,
			episodeKey: old.episodeKey, downSince: old.downSince,
		}
		if candSince != nil && candCond {
			newState.candidateSince = sql.NullString{String: support.FormatWaktu(*candSince), Valid: true}
		}

		label := "diduga down bertahap"
		if ns.Burst {
			label = "diduga down serentak"
		}
		if ns.Status == "merah" {
			if old.episodeKey == "" {
				// Episode baru mulai.
				cs := now
				if candSince != nil {
					cs = *candSince
				}
				ep := EpisodeKey(id, cs)
				newState.episodeKey = ep
				newState.downSince = sql.NullString{String: nowStr, Valid: true}
				pesan := fmt.Sprintf("Node %s (%s) down: %d dari %d pelanggan offline (%d%%), %s",
					n.Nama, n.Kode, a.offline, a.eligible, ns.PersenOffline, label)
				evID := s.insertEvent(ctx, n.RouterID, id, 0, 0, 0, 0, "node_down", "critical", pesan, a.offline, a.eligible, ep)
				if evID > 0 && !n.perawatan {
					_ = s.S.Notify.EnqueueNodeDown(ctx, evID, id, n.Nama, n.Kode, n.Wilayah, ep, a.offline, a.eligible, false)
				}
				if s.S.Hub != nil {
					s.S.Hub.Broadcast("node_status", map[string]any{
						"node_id": id, "status": ns.Status, "eligible": a.eligible, "online": a.online,
						"offline": a.offline, "certainty": certainty,
					})
				}
				s.writeNodeStateIfChanged(ctx, n.hasOld, old, newState)
				continue
			}
			// Sudah dalam episode (termasuk kembali dari basi): pertahankan.
			newState.episodeKey = old.episodeKey
			newState.downSince = old.downSince
		} else {
			// Bukan merah: pulihkan episode lama bila ada.
			if old.episodeKey != "" {
				oldEp := old.episodeKey
				newState.episodeKey = ""
				newState.downSince = sql.NullString{}
				newState.candidateSince = sql.NullString{}
				pesan := fmt.Sprintf("Node %s (%s) pulih: %d dari %d pelanggan offline (%d%%)",
					n.Nama, n.Kode, a.offline, a.eligible, ns.PersenOffline)
				evID := s.insertEvent(ctx, n.RouterID, id, 0, 0, 0, 0, "node_pulih", "info", pesan, a.offline, a.eligible, oldEp)
				if evID > 0 && !n.perawatan {
					_ = s.S.Notify.EnqueueNodeDown(ctx, evID, id, n.Nama, n.Kode, n.Wilayah, oldEp, a.offline, a.eligible, true)
				}
			}
		}

		changed := !n.hasOld || old.status != newState.status || old.eligible != newState.eligible ||
			old.online != newState.online || old.offline != newState.offline || old.persen != newState.persen ||
			old.burst != newState.burst || old.certainty != newState.certainty ||
			old.onuOff != newState.onuOff || old.onuOn != newState.onuOn || old.onuUnknown != newState.onuUnknown
		s.writeNodeStateIfChanged(ctx, n.hasOld, old, newState)
		if changed {
			s.BroadcastNodeStatus(id, newState.status, a.eligible, a.online, a.offline, certainty)
		}
		_ = warnDbm
		_ = losDbm
	}
	s.InvalidateSnapshot()
}

type nodeStateRow struct {
	nodeID                            int64
	status                            string
	eligible, online, offline, persen int
	burst                             bool
	certainty                         string
	onuOff, onuOn, onuUnknown         int
	candidateSince, downSince         sql.NullString
	episodeKey                        string
}

func (s *NodaraService) writeNodeStateIfChanged(ctx context.Context, hasOld bool, old, nw nodeStateRow) {
	if hasOld && old.status == nw.status && old.eligible == nw.eligible && old.online == nw.online &&
		old.offline == nw.offline && old.persen == nw.persen && old.burst == nw.burst &&
		old.certainty == nw.certainty && old.onuOff == nw.onuOff && old.onuOn == nw.onuOn &&
		old.onuUnknown == nw.onuUnknown && old.candidateSince == nw.candidateSince &&
		old.downSince == nw.downSince && old.episodeKey == nw.episodeKey {
		return
	}
	now := support.NowStr()
	_, _ = s.DB.Write.ExecContext(ctx, `INSERT INTO node_status_state
		(node_id,status,eligible,online,offline,persen_offline,burst,certainty,
		 onu_offline_eligible,onu_online_eligible,onu_unknown_eligible,
		 candidate_since,down_since,episode_key,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(node_id) DO UPDATE SET status=excluded.status, eligible=excluded.eligible,
		 online=excluded.online, offline=excluded.offline, persen_offline=excluded.persen_offline,
		 burst=excluded.burst, certainty=excluded.certainty,
		 onu_offline_eligible=excluded.onu_offline_eligible, onu_online_eligible=excluded.onu_online_eligible,
		 onu_unknown_eligible=excluded.onu_unknown_eligible, candidate_since=excluded.candidate_since,
		 down_since=excluded.down_since, episode_key=excluded.episode_key, updated_at=excluded.updated_at`,
		nw.nodeID, nw.status, nw.eligible, nw.online, nw.offline, nw.persen, boolInt(nw.burst), nw.certainty,
		nw.onuOff, nw.onuOn, nw.onuUnknown, nw.candidateSince, nw.downSince, nw.episodeKey, now)
}

// -----------------------------------------------------------------------------
// Snapshot JSON (Lampiran A.1)
// -----------------------------------------------------------------------------

type snapNode struct {
	ID             int64    `json:"id"`
	Type           string   `json:"type"`
	ParentID       *int64   `json:"parent_id"`
	Nama           string   `json:"nama"`
	KodeTampil     string   `json:"kode_tampil"`
	Wilayah        string   `json:"wilayah"`
	Lat            *float64 `json:"lat"`
	Lng            *float64 `json:"lng"`
	Status         string   `json:"status"`
	Eligible       int      `json:"eligible"`
	Online         int      `json:"online"`
	Offline        int      `json:"offline"`
	PersenOffline  int      `json:"persen_offline"`
	Burst          bool     `json:"burst"`
	Kandidat       bool     `json:"kandidat"`
	Perawatan      bool     `json:"perawatan"`
	Certainty      string   `json:"certainty"`
	OnuOfflineElig int      `json:"onu_offline_eligible"`
	OnuOnlineElig  int      `json:"onu_online_eligible"`
	OnuUnknownElig int      `json:"onu_unknown_eligible"`
}

type snapCustomer struct {
	ID            int64    `json:"id"`
	Nama          string   `json:"nama"`
	PPPoEUsername string   `json:"pppoe_username"`
	ODPID         *int64   `json:"odp_id"`
	Wilayah       string   `json:"wilayah"`
	Lat           *float64 `json:"lat"`
	Lng           *float64 `json:"lng"`
	Online        bool     `json:"online"`
	SessionCount  int      `json:"session_count"`
	Eligible      bool     `json:"eligible"`
	Label         string   `json:"label"`
	MonitorLabel  string   `json:"monitor_label"`
	RateDownBps   int64    `json:"rate_down_bps"`
	RateUpBps     int64    `json:"rate_up_bps"`
	ONUID         *int64   `json:"onu_id"`
	ONUStatus     string   `json:"onu_status"`
	RxDbm         *float64 `json:"rx_dbm"`
	SebabOffline  string   `json:"sebab_offline"`
}

type snapPingSite struct {
	Nama      string `json:"nama"`
	Target    string `json:"target"`
	LatencyMs int64  `json:"latency_ms"`
	Online    bool   `json:"online"`
}

type snapDevice struct {
	RouterID       int64          `json:"router_id"`
	Nama           string         `json:"nama"`
	CPUPct         int            `json:"cpu_pct"`
	RAMFreeBytes   int64          `json:"ram_free_bytes"`
	RAMTotalBytes  int64          `json:"ram_total_bytes"`
	UptimeSec      int64          `json:"uptime_sec"`
	Version        string         `json:"version"`
	Board          string         `json:"board"`
	WANInterface   string         `json:"wan_interface"`
	WANDownBps     int64          `json:"wan_down_bps"`
	WANUpBps       int64          `json:"wan_up_bps"`
	TelemetryStale bool           `json:"telemetry_stale"`
	PingSites      []snapPingSite `json:"ping_sites"`
}

type snapOLT struct {
	ID              int64  `json:"id"`
	RouterID        int64  `json:"router_id"`
	Nama            string `json:"nama"`
	ProfileKey      string `json:"profile_key"`
	ProfileVerified bool   `json:"profile_verified"`
	ONUTotal        int    `json:"onu_total"`
	ONUOnline       int    `json:"onu_online"`
	Stale           bool   `json:"stale"`
}

type snapEndpoint struct {
	ID          int64    `json:"id"`
	RouterID    int64    `json:"router_id"`
	Nama        string   `json:"nama"`
	IPAddress   string   `json:"ip_address"`
	ODPID       *int64   `json:"odp_id"`
	Lat         *float64 `json:"lat"`
	Lng         *float64 `json:"lng"`
	Online      bool     `json:"online"`
	LatencyMs   *int64   `json:"latency_ms"`
	RateDownBps int64    `json:"rate_down_bps"`
	RateUpBps   int64    `json:"rate_up_bps"`
	Label       string   `json:"label"`
}

type NodaraSnapshot struct {
	GeneratedAt  string         `json:"generated_at"`
	PollInterval int            `json:"poll_interval_sec"`
	DataAgeSec   int            `json:"data_age_sec"`
	Stale        bool           `json:"stale"`
	Demo         bool           `json:"demo"`
	Nodes        []snapNode     `json:"nodes"`
	Customers    []snapCustomer `json:"customers"`
	Devices      []snapDevice   `json:"devices"`
	OLTs         []snapOLT      `json:"olts"`
	Endpoints    []snapEndpoint `json:"endpoints"`
}

// SnapshotData membangun snapshot dari database + state memori telemetri.
func (s *NodaraService) SnapshotData(ctx context.Context) *NodaraSnapshot {
	now := support.Now()
	snap := &NodaraSnapshot{
		GeneratedAt:  support.FormatWaktu(now),
		PollInterval: s.Env.NodaraPollActiveSec,
		Demo:         s.Env.MonitoringDemo,
		Nodes:        []snapNode{},
		Customers:    []snapCustomer{},
		Devices:      []snapDevice{},
		OLTs:         []snapOLT{},
		Endpoints:    []snapEndpoint{},
	}
	if s.Env.MonitoringDemo {
		return s.demoSnapshotData(now)
	}
	staleMap := s.routerStaleMap(ctx)
	for _, st := range staleMap {
		if st {
			snap.Stale = true
		}
	}
	// data_age_sec: umur data terlama router aktif.
	rowsAge, err := s.DB.Read.QueryContext(ctx, `SELECT nodara_last_success_at FROM routers WHERE is_active=1`)
	if err == nil {
		for rowsAge.Next() {
			var ls sql.NullString
			if rowsAge.Scan(&ls) != nil || !ls.Valid || ls.String == "" {
				continue
			}
			if t, err := support.ParseWaktu(ls.String); err == nil {
				age := int(now.Sub(t).Seconds())
				if age > snap.DataAgeSec {
					snap.DataAgeSec = age
				}
			}
		}
		rowsAge.Close()
	}

	// Nodes.
	nrows, err := s.DB.Read.QueryContext(ctx, `SELECT n.id, n.type, n.parent_id, n.nama, COALESCE(n.kode_tampil,''),
		COALESCE(n.wilayah,''), n.lat, n.lng, COALESCE(st.status,'abu'), COALESCE(st.eligible,0),
		COALESCE(st.online,0), COALESCE(st.offline,0), COALESCE(st.persen_offline,0), COALESCE(st.burst,0),
		COALESCE(st.certainty,'dugaan'), COALESCE(st.onu_offline_eligible,0),
		COALESCE(st.onu_online_eligible,0), COALESCE(st.onu_unknown_eligible,0),
		COALESCE(st.candidate_since,''), COALESCE(n.router_id,0)
		FROM network_nodes n LEFT JOIN node_status_state st ON st.node_id=n.id
		WHERE n.deleted_at IS NULL ORDER BY n.type, n.id`)
	if err == nil {
		nowStr := support.FormatWaktu(now)
		perawatan := s.maintenanceNodeSet(ctx, nowStr)
		for nrows.Next() {
			var n snapNode
			var parent sql.NullInt64
			var lat, lng sql.NullFloat64
			var burst int
			var candSince string
			var routerID int64
			if err := nrows.Scan(&n.ID, &n.Type, &parent, &n.Nama, &n.KodeTampil, &n.Wilayah, &lat, &lng,
				&n.Status, &n.Eligible, &n.Online, &n.Offline, &n.PersenOffline, &burst, &n.Certainty,
				&n.OnuOfflineElig, &n.OnuOnlineElig, &n.OnuUnknownElig, &candSince, &routerID); err != nil {
				continue
			}
			if parent.Valid {
				p := parent.Int64
				n.ParentID = &p
			}
			if lat.Valid {
				v := lat.Float64
				n.Lat = &v
			}
			if lng.Valid {
				v := lng.Float64
				n.Lng = &v
			}
			n.Burst = burst == 1
			n.Kandidat = candSince != "" && n.Status != "merah"
			if staleMap[routerID] {
				n.Status = "abu"
			}
			n.Perawatan = perawatan[n.ID]
			snap.Nodes = append(snap.Nodes, n)
		}
		nrows.Close()
	}

	// Customers.
	var tel *TelemetryService
	if s.S != nil {
		tel = s.S.Telemetry
	}
	productivityActive := func(gs sql.NullString) bool {
		if !gs.Valid || gs.String == "" {
			return false
		}
		g, err := support.ParseTanggal(gs.String)
		return err == nil && !support.HariIni().After(support.TimeDay(g).Time())
	}
	crows, err := s.DB.Read.QueryContext(ctx, `SELECT c.id, c.full_name, COALESCE(c.pppoe_username,''), c.odp_id, c.router_id,
		COALESCE(c.wilayah,''), c.lat, c.lng, c.status, c.service_guaranteed_until,
		COALESCE(p.online,0), COALESCE(p.session_count,0), c.ikut_hitung, c.secret_enabled,
		c.secret_missed_syncs, COALESCE(c.monitor_label,''), c.pppoe_username,
		o.id, COALESCE(o.status,''), COALESCE(o.rx_state,''), o.rx_dbm_x10, o.olt_id, l.router_id
		FROM customers c
		LEFT JOIN pppoe_presence p ON p.customer_id=c.id
		LEFT JOIN onu_devices o ON o.customer_id=c.id
		LEFT JOIN olts l ON l.id=o.olt_id AND l.deleted_at IS NULL
		WHERE c.status IN ('active','isolated') ORDER BY c.id`)
	if err == nil {
		for crows.Next() {
			var c snapCustomer
			var odp, routerID, onuID, oltID, oltRouter sql.NullInt64
			var lat, lng, rx sql.NullFloat64
			var rxX10 sql.NullInt64
			var status string
			var guarantee sql.NullString
			var online, sessions, ikut, secretEnable, missed int
			var monitorLabel string
			var pppoeUser sql.NullString
			var onuStatus, rxState string
			if err := crows.Scan(&c.ID, &c.Nama, &c.PPPoEUsername, &odp, &routerID, &c.Wilayah, &lat, &lng,
				&status, &guarantee, &online, &sessions, &ikut, &secretEnable, &missed, &monitorLabel,
				&pppoeUser, &onuID, &onuStatus, &rxState, &rxX10, &oltID, &oltRouter); err != nil {
				continue
			}
			_ = pppoeUser
			if odp.Valid {
				v := odp.Int64
				c.ODPID = &v
			}
			if lat.Valid {
				v := lat.Float64
				c.Lat = &v
			}
			if lng.Valid {
				v := lng.Float64
				c.Lng = &v
			}
			c.Online = online == 1
			c.SessionCount = sessions
			elig := (status == "active" || (status == "isolated" && productivityActive(guarantee))) &&
				ikut == 1 && secretEnable == 1 && missed < 2 && odp.Valid && routerID.Valid &&
				(!oltRouter.Valid || oltRouter.Int64 == routerID.Int64)
			c.Eligible = elig
			if status == "isolated" && !productivityActive(guarantee) {
				c.Label = "isolir"
			} else if productivityActive(guarantee) {
				c.Label = "garansi"
			}
			c.MonitorLabel = monitorLabel
			if tel != nil && routerID.Valid {
				d, u := tel.CustomerRates(routerID.Int64, c.PPPoEUsername)
				c.RateDownBps, c.RateUpBps = d, u
			}
			if onuID.Valid {
				v := onuID.Int64
				c.ONUID = &v
				c.ONUStatus = onuStatus
				if rxX10.Valid {
					f := float64(rxX10.Int64) / 10.0
					rx = sql.NullFloat64{Float64: f, Valid: true}
				} else {
					_ = rx
				}
				if rx.Valid {
					f := rx.Float64
					c.RxDbm = &f
				}
				c.SebabOffline = SebabOffline(onuStatus, rxState, true)
			} else {
				c.SebabOffline = SebabOffline("", "", false)
			}
			if c.Online {
				c.SebabOffline = ""
			}
			snap.Customers = append(snap.Customers, c)
		}
		crows.Close()
	}

	// Devices (per router active).
	rrows, err := s.DB.Read.QueryContext(ctx, `SELECT id, name, COALESCE(wan_interface,'') FROM routers WHERE is_active=1 ORDER BY id`)
	if err == nil {
		var routers []Router
		for rrows.Next() {
			var r Router
			if err := rrows.Scan(&r.ID, &r.Name, &r.WANIf); err == nil {
				routers = append(routers, r)
			}
		}
		rrows.Close()
		for _, r := range routers {
			d := snapDevice{RouterID: r.ID, Nama: r.Name, WANInterface: r.WANIf, PingSites: []snapPingSite{}}
			if tel != nil {
				ts := tel.DeviceSummary(r.ID)
				d.CPUPct = ts.CPUPct
				d.RAMFreeBytes = ts.RAMFreeBytes
				d.RAMTotalBytes = ts.RAMTotalBytes
				d.UptimeSec = ts.UptimeSec
				d.Version = ts.Version
				d.Board = ts.Board
				d.WANDownBps = ts.WANDownBps
				d.WANUpBps = ts.WANUpBps
				d.TelemetryStale = ts.Stale
				d.PingSites = ts.PingSites
				if d.PingSites == nil {
					d.PingSites = []snapPingSite{}
				}
			}
			snap.Devices = append(snap.Devices, d)
		}
	}

	// OLTs.
	orows, err := s.DB.Read.QueryContext(ctx, `SELECT l.id, l.router_id, l.name, l.profile_key, l.last_success_at,
		COALESCE(l.last_error,''), COALESCE(l.is_active,1),
		(SELECT COUNT(*) FROM onu_devices o WHERE o.olt_id=l.id),
		(SELECT COUNT(*) FROM onu_devices o WHERE o.olt_id=l.id AND o.status='online')
		FROM olts l WHERE l.deleted_at IS NULL ORDER BY l.id`)
	if err == nil {
		for orows.Next() {
			var o snapOLT
			var lastSuccess sql.NullString
			var lastErr string
			var isActive int
			if err := orows.Scan(&o.ID, &o.RouterID, &o.Nama, &o.ProfileKey, &lastSuccess, &lastErr, &isActive, &o.ONUTotal, &o.ONUOnline); err != nil {
				continue
			}
			prof := monitoring.BuiltinProfiles()[o.ProfileKey]
			o.ProfileVerified = prof.Verified
			o.Stale = true
			if lastSuccess.Valid && lastSuccess.String != "" {
				if t, err := support.ParseWaktu(lastSuccess.String); err == nil {
					// basi bila > 3x interval poll OLT
					interval := s.Env.OLTPollSec
					if interval <= 0 {
						interval = 30
					}
					o.Stale = now.Sub(t) > time.Duration(3*interval)*time.Second
				}
			}
			if lastErr != "" && lastSuccess.Valid {
				// error terakhir menandai sinkron terganggu
				var failIdx int
				_ = failIdx
			}
			snap.OLTs = append(snap.OLTs, o)
		}
		orows.Close()
	}

	// Endpoints.
	var epSvc *EndpointService
	if s.S != nil {
		epSvc = s.S.Endpoints
	}
	erows, err := s.DB.Read.QueryContext(ctx, `SELECT id, router_id, name, ip_address, odp_id, lat, lng,
		online, latency_ms, COALESCE(label,'') FROM monitored_endpoints WHERE deleted_at IS NULL ORDER BY id`)
	if err == nil {
		for erows.Next() {
			var e snapEndpoint
			var odp, lat, lng, latMs sql.NullFloat64
			var online int
			if err := erows.Scan(&e.ID, &e.RouterID, &e.Nama, &e.IPAddress, &odp, &lat, &lng, &online, &latMs, &e.Label); err != nil {
				continue
			}
			if odp.Valid {
				v := int64(odp.Float64)
				e.ODPID = &v
			}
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
				v := int64(latMs.Float64)
				e.LatencyMs = &v
			}
			if epSvc != nil {
				e.RateDownBps, e.RateUpBps = epSvc.EndpointRates(e.RouterID, e.ID)
			}
			snap.Endpoints = append(snap.Endpoints, e)
		}
		erows.Close()
	}
	return snap
}

// maintenanceNodeSet mengembalikan node yang sedang dalam perawatan aktif
// beserta keturunannya.
func (s *NodaraService) maintenanceNodeSet(ctx context.Context, nowStr string) map[int64]bool {
	out := map[int64]bool{}
	mrows, err := s.DB.Read.QueryContext(ctx, `SELECT node_id FROM maintenance_windows
		WHERE node_id IS NOT NULL AND mulai_at <= ? AND selesai_at > ?`, nowStr, nowStr)
	if err != nil {
		return out
	}
	var roots []int64
	for mrows.Next() {
		var id int64
		if mrows.Scan(&id) == nil {
			out[id] = true
			roots = append(roots, id)
		}
	}
	mrows.Close()
	if len(roots) == 0 {
		return out
	}
	// BFS turunan.
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, COALESCE(parent_id,0) FROM network_nodes WHERE deleted_at IS NULL`)
	if err != nil {
		return out
	}
	defer rows.Close()
	children := map[int64][]int64{}
	for rows.Next() {
		var id, p int64
		if rows.Scan(&id, &p) == nil && p > 0 {
			children[p] = append(children[p], id)
		}
	}
	var walk func(int64)
	walk = func(id int64) {
		for _, c := range children[id] {
			if !out[c] {
				out[c] = true
				walk(c)
			}
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// SnapshotJSON mengembalikan snapshot JSON dari cache singkat (1 detik).
func (s *NodaraService) SnapshotJSON(ctx context.Context) []byte {
	if s.Env.MonitoringDemo {
		b, _ := json.Marshal(s.SnapshotData(ctx))
		return b
	}
	s.snapMu.Lock()
	if s.snapCache != nil && time.Since(s.snapAt) < time.Second {
		b := s.snapCache
		s.snapMu.Unlock()
		return b
	}
	s.snapMu.Unlock()
	b, _ := json.Marshal(s.SnapshotData(ctx))
	s.snapMu.Lock()
	s.snapCache = b
	s.snapAt = time.Now()
	s.snapMu.Unlock()
	return b
}

// BroadcastNodeStatus mengirim delta node_status ke hub SSE.
func (s *NodaraService) BroadcastNodeStatus(nodeID int64, status string, eligible, online, offline int, certainty string) {
	if s.S == nil || s.S.Hub == nil {
		return
	}
	s.S.Hub.Broadcast("node_status", map[string]any{
		"node_id": nodeID, "status": status, "eligible": eligible, "online": online,
		"offline": offline, "certainty": certainty,
	})
}

// BroadcastPresence mengirim delta presence agregat (tanpa data sensitif).
func (s *NodaraService) BroadcastPresence(routerID int64, online, offline int) {
	if s.S == nil || s.S.Hub == nil {
		return
	}
	s.S.Hub.Broadcast("presence", map[string]any{"router_id": routerID, "online": online, "offline": offline})
}

// sortedKeys untuk determinisme.
func sortedNodeIDs(m map[int64]bool) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// demoSnapshotData snapshot sintetis deterministik untuk MONITORING_DEMO=true
// (hanya non-produksi; production guard menolak boot). Tidak ada penulisan
// database: presence, event, ONU, endpoint, bw_daily, outbox, dan audit
// monitoring tetap bersih. Mentitik/assign node tetap dari database biasa.
func (s *NodaraService) demoSnapshotData(now time.Time) *NodaraSnapshot {
	// Status bergantian deterministik per menit supaya UI bisa dipandu tanpa
	// perangkat, tetapi tidak pernah menulis apa pun.
	bucket := now.Minute() % 3
	online := bucket != 0 // menit 0: 1 dari 3 offline; menit lain semua online
	snap := &NodaraSnapshot{
		GeneratedAt:  support.FormatWaktu(now),
		PollInterval: s.Env.NodaraPollActiveSec,
		DataAgeSec:   2,
		Stale:        false,
		Demo:         true,
		Nodes:        []snapNode{},
		Customers:    []snapCustomer{},
		Devices:      []snapDevice{},
		OLTs:         []snapOLT{},
		Endpoints:    []snapEndpoint{},
	}
	odp := snapNode{
		ID: 1, Type: "odp", Nama: "ODP Demo Utama", KodeTampil: "ODP-DEMO-01",
		Wilayah: "Demo", Status: "hijau", Eligible: 3, Online: 3, Offline: 0,
		Certainty: "dugaan",
	}
	if !online {
		odp.Status = "kuning"
		odp.Online = 2
		odp.Offline = 1
		odp.PersenOffline = 33
	}
	snap.Nodes = append(snap.Nodes, odp)
	names := []string{"demo-1", "demo-2", "demo-3"}
	for i, u := range names {
		c := snapCustomer{
			ID: int64(i + 1), Nama: "Pelanggan Demo " + u, PPPoEUsername: u,
			Online: true, SessionCount: 1, Eligible: true,
		}
		if !online && i == 0 {
			c.Online = false
			c.SebabOffline = SebabOffline("", "", false)
		}
		if s.S != nil && s.S.Telemetry != nil {
			c.RateDownBps, c.RateUpBps = 0, 0
		}
		snap.Customers = append(snap.Customers, c)
	}
	snap.Devices = append(snap.Devices, snapDevice{
		RouterID: 1, Nama: "Router Demo", CPUPct: 10,
		RAMFreeBytes: 512 << 20, RAMTotalBytes: 1 << 30,
		UptimeSec: 86400, Version: "7.23", Board: "RB5009",
		WANInterface: "ether1", PingSites: []snapPingSite{},
	})
	snap.OLTs = append(snap.OLTs, snapOLT{
		ID: 1, RouterID: 1, Nama: "OLT Demo", ProfileKey: "hsgq-epon",
		ProfileVerified: false, ONUTotal: 3, ONUOnline: 3, Stale: false,
	})
	snap.Endpoints = append(snap.Endpoints, snapEndpoint{
		ID: 1, RouterID: 1, Nama: "Kantor Demo", IPAddress: "192.168.10.50",
		Online: true, Label: "statis", LatencyMs: &[]int64{3}[0],
	})
	return snap
}

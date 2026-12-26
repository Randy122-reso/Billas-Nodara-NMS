package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// guardNodara flag Modul 11 OFF menjawab 403 (kontrak Bab 13).
func (h *Handler) guardNodara(w http.ResponseWriter, r *http.Request) bool {
	if !h.Env.FeatureNodara {
		if wantsJSON(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden", "Modul Nodara-NMS OFF (FEATURE_NODARA=false)")
		} else {
			h.renderError(w, r, http.StatusForbidden, "Modul Nodara-NMS OFF")
		}
		return false
	}
	return true
}

// handleNodara GET /admin/nodara: dashboard Modul 11 — banner aktivasi,
// ringkasan node, belum termap, event terbaru (Bab 15.2).
func (h *Handler) handleNodara(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	nodes := h.nodaraNodes(r)
	events, _ := h.queryEvents(r, 20)
	unmapped := h.queryUnmapped(r)
	d := h.basePage(r, "Nodara-NMS")
	d.PageScript = "nodara.js"
	d.Data = map[string]any{
		"Nodes":      nodes,
		"Events":     events,
		"Unmapped":   unmapped,
		"RESTReady":  h.Env.NodaraRESTPass != "",
		"Demo":       h.Env.MonitoringDemo,
		"PollSec":    h.Env.NodaraPollActiveSec,
		"StaleAfter": h.Env.NodaraStaleAfterPolls,
	}
	h.render(w, r, http.StatusOK, "admin/nodara.html", d)
}

// handleNodaraSnapshot GET /admin/nodara/snapshot (Lampiran A.1 inti).
// Tidak ada password, comment secret, nomor HP, atau field uang di snapshot.
func (h *Handler) handleNodaraSnapshot(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	type nodeJSON struct {
		ID            int64    `json:"id"`
		Type          string   `json:"type"`
		ParentID      *int64   `json:"parent_id"`
		Nama          string   `json:"nama"`
		KodeTampil    string   `json:"kode_tampil"`
		Wilayah       string   `json:"wilayah"`
		Lat           *float64 `json:"lat"`
		Lng           *float64 `json:"lng"`
		Status        string   `json:"status"`
		Eligible      int      `json:"eligible"`
		Online        int      `json:"online"`
		Offline       int      `json:"offline"`
		PersenOffline int      `json:"persen_offline"`
		Burst         bool     `json:"burst"`
		Kandidat      bool     `json:"kandidat"`
		Perawatan     bool     `json:"perawatan"`
		Certainty     string   `json:"certainty"`
	}
	nodes := h.nodaraNodes(r)
	var out []nodeJSON
	for _, n := range nodes {
		nj := nodeJSON{
			ID: n.id, Type: n.nodeType, Nama: n.nama, KodeTampil: n.kodeTampil,
			Wilayah: n.wilayah, Status: n.status, Eligible: n.eligible,
			Online: n.online, Offline: n.offline, PersenOffline: n.persen,
			Burst: n.burst, Kandidat: n.kandidat, Certainty: n.certainty,
		}
		if n.parentID > 0 {
			p := n.parentID
			nj.ParentID = &p
		}
		if n.lat != nil {
			lat := *n.lat
			nj.Lat = &lat
		}
		if n.lng != nil {
			lng := *n.lng
			nj.Lng = &lng
		}
		out = append(out, nj)
	}
	resp := map[string]any{
		"generated_at":      support.NowStr(),
		"poll_interval_sec": h.Env.NodaraPollActiveSec,
		"stale":             false,
		"demo":              h.Env.MonitoringDemo,
		"nodes":             out,
		"customers":         h.nodaraCustomerRows(r, ""),
		"devices":           []any{},
		"olts":              []any{},
		"endpoints":         []any{},
	}
	b, _ := json.Marshal(resp)
	writeJSON(w, http.StatusOK, string(b))
}

// handleNodaraEvents GET /admin/nodara/events: log dengan filter jenis.
func (h *Handler) handleNodaraEvents(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	if wantsJSON(r) {
		events, _ := h.queryEvents(r, 100)
		b, _ := json.Marshal(map[string]any{"events": events})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	events, _ := h.queryEvents(r, 100)
	d := h.basePage(r, "Event Nodara")
	d.Data = map[string]any{"Events": events}
	h.render(w, r, http.StatusOK, "admin/nodara_events.html", d)
}

// handleNodaraCustomers GET /admin/nodara/customers.
func (h *Handler) handleNodaraCustomers(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	rows := h.nodaraCustomerRows(r, r.URL.Query().Get("q"))
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"customers": rows})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	unmapped := h.queryUnmapped(r)
	d := h.basePage(r, "Pelanggan Monitoring")
	d.Data = map[string]any{"Customers": rows, "Unmapped": unmapped, "Query": r.URL.Query().Get("q")}
	h.render(w, r, http.StatusOK, "admin/nodara_customers.html", d)
}

// handleNodaraLinkUnmapped POST /admin/nodara/unmapped/{id}/link (admin).
func (h *Handler) handleNodaraLinkUnmapped(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	id, err1 := strconv.ParseInt(r.PathValue("id"), 10, 64)
	custID, err2 := strconv.ParseInt(r.FormValue("customer_id"), 10, 64)
	if err1 != nil || err2 != nil {
		h.flashRedirect(w, r, "/admin/nodara/customers", &errTolak{"ID tidak valid"})
		return
	}
	err := h.Dom.Nodara.LinkUnmapped(r.Context(), id, custID, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/customers", err)
}

// handleNodaraPollNow POST /admin/nodara/poll-now: siklus segera semua router.
func (h *Handler) handleNodaraPollNow(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	if !h.rateLimit("nodara_poll:"+ClientIPOf(r), 4, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	if h.Env.NodaraRESTPass == "" {
		writeJSONError(w, http.StatusConflict, "not_configured",
			"NODARA_REST_PASS kosong — isi kredensial nodara-read dulu (banner aktivasi)")
		return
	}
	routers, _ := h.Dom.Routers.List(r.Context())
	okCount, failCount := 0, 0
	for _, rt := range routers {
		if !rt.IsActive {
			continue
		}
		if err := h.Dom.Nodara.PollRouter(r.Context(), rt.ID); err != nil {
			failCount++
			continue
		}
		okCount++
	}
	if _, err := h.Dom.Notify.DispatchOutbox(r.Context(), 20); err != nil {
		h.logError(r, "dispatch outbox: "+err.Error())
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, fmt.Sprintf(`{"status":"ok","ok":%d,"fail":%d}`, okCount, failCount))
		return
	}
	h.setFlash(w, "ok", fmt.Sprintf("Polling selesai: %d router ok, %d gagal", okCount, failCount))
	http.Redirect(w, r, "/admin/nodara", http.StatusSeeOther)
}

// handleNodaraStream GET /admin/nodara/events/stream: delta SSE ringkas
// (heartbeat 25 detik, resync saat klien baru; §12.11).
func (h *Handler) handleNodaraStream(w http.ResponseWriter, r *http.Request) {
	if !h.guardNodara(w, r) {
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "internal", "SSE tidak didukung")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, "event: resync\ndata: {}\n\n")
	fl.Flush()
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	poll := time.NewTicker(time.Duration(h.Env.NodaraPollActiveSec) * time.Second)
	defer poll.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, "event: heartbeat\ndata: {}\n\n")
			fl.Flush()
		case <-poll.C:
			fmt.Fprint(w, "event: delta\ndata: {\"type\":\"presence\",\"at\":\""+support.NowStr()+"\"}\n\n")
			fl.Flush()
		}
	}
}

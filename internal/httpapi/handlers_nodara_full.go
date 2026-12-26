package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Handler Modul 11 lengkap: 44 route pengerasan (Bab 13). Route baca untuk
// admin/operator/viewer, route tulis admin, ping/link/reboot admin+operator.
// Flag subfitur OFF menjawab 403; role salah 403; CSRF di middleware.

// wantsSubflag helper guard subflag dengan pesan kontrak.
func (h *Handler) guardSubflag(w http.ResponseWriter, r *http.Request, on bool, name string) bool {
	if on {
		return true
	}
	if wantsJSON(r) {
		writeJSONError(w, http.StatusForbidden, "forbidden", name+" OFF")
	} else {
		h.nodaraForbidden(w, r, name+" OFF")
	}
	return false
}

func sessionRole(r *http.Request) string {
	if sd := SessionOf(r); sd != nil {
		return sd.UserType
	}
	return ""
}

// ---- Node, assign, mentitik, perawatan, geocode, CSV -----------------------

// handleNodaraNodes GET daftar node (baca).
func (h *Handler) handleNodaraNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.Dom.NodaraNodes.ListNodes(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Node tidak bisa dibaca")
		return
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"nodes": nodes})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Node Topologi")
	d.Data = map[string]any{"Nodes": nodes}
	h.render(w, r, http.StatusOK, "admin/nodara_nodes.html", d)
}

// handleNodaraNodesPost POST buat/ubah node (action create|update).
func (h *Handler) handleNodaraNodesPost(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	f := domain.NodeForm{
		RouterID:      formInt64(r, "router_id"),
		ParentID:      formInt64(r, "parent_id"),
		Type:          r.FormValue("type"),
		Nama:          r.FormValue("nama"),
		Wilayah:       r.FormValue("wilayah"),
		WilayahManual: r.FormValue("wilayah_manual") == "1",
		Koordinat:     r.FormValue("koordinat"),
		Lat:           formFloat64Ptr(r, "lat"),
		Lng:           formFloat64Ptr(r, "lng"),
		KapasitasPort: formIntPtr(r, "kapasitas_port"),
		Catatan:       r.FormValue("catatan"),
	}
	var err error
	switch action {
	case "create":
		_, err = h.Dom.NodaraNodes.CreateNode(r.Context(), f, sessionUserID(SessionOf(r)), ClientIPOf(r))
	case "update":
		id := pathID(r)
		if id <= 0 {
			h.flashRedirect(w, r, "/admin/nodara/nodes", &errTolak{"ID node tidak valid"})
			return
		}
		f.ID = id
		err = h.Dom.NodaraNodes.UpdateNode(r.Context(), f, sessionUserID(SessionOf(r)), ClientIPOf(r))
	default:
		writeJSONError(w, http.StatusBadRequest, "bad_request", "action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/nodara/nodes", err)
}

// handleNodaraNodeDelete POST soft delete node kosong.
func (h *Handler) handleNodaraNodeDelete(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/nodes", &errTolak{"ID node tidak valid"})
		return
	}
	err := h.Dom.NodaraNodes.DeleteNode(r.Context(), id, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/nodes", err)
}

// handleNodaraCustomerPoint POST mentitik pelanggan.
func (h *Handler) handleNodaraCustomerPoint(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/customers", &errTolak{"ID pelanggan tidak valid"})
		return
	}
	res, err := h.Dom.NodaraNodes.PointCustomer(r.Context(), id, r.FormValue("koordinat"),
		formFloat64Ptr(r, "lat"), formFloat64Ptr(r, "lng"), r.FormValue("wilayah"),
		r.FormValue("wilayah_manual") == "1", formFloat64(r, "accuracy"), r.FormValue("confirm_gps") == "1",
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/customers", err)
		return
	}
	msg := "Titik tersimpan"
	if res != nil && res.Wilayah != "" {
		msg = "Titik tersimpan, wilayah " + res.Wilayah
	}
	h.setFlash(w, "ok", msg)
	http.Redirect(w, r, "/admin/nodara/customers", http.StatusSeeOther)
}

// handleNodaraCustomerAssign POST assign/lepas ODP (ikut_hitung opsional).
func (h *Handler) handleNodaraCustomerAssign(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/customers", &errTolak{"ID pelanggan tidak valid"})
		return
	}
	odpID := formInt64(r, "odp_id") // 0 = lepas
	var ikut *bool
	if v := r.FormValue("ikut_hitung"); v != "" {
		b := v == "1" || v == "true"
		ikut = &b
	}
	err := h.Dom.NodaraNodes.AssignCustomer(r.Context(), id, odpID, ikut, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/customers", err)
}

// handleNodaraAssignBulk POST assign massal 1 transaksi.
func (h *Handler) handleNodaraAssignBulk(w http.ResponseWriter, r *http.Request) {
	odpID := formInt64(r, "odp_id")
	var ids []int64
	for _, part := range strings.Split(r.FormValue("customer_ids"), ",") {
		if v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && v > 0 {
			ids = append(ids, v)
		}
	}
	var ikut *bool
	if v := r.FormValue("ikut_hitung"); v != "" {
		b := v == "1" || v == "true"
		ikut = &b
	}
	err := h.Dom.NodaraNodes.AssignBulk(r.Context(), odpID, ids, ikut, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/customers", err)
}

// handleNodaraMaintenance POST buat jendela perawatan node.
func (h *Handler) handleNodaraMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := h.Dom.NodaraNodes.CreateMaintenance(r.Context(), formInt64(r, "node_id"),
		r.FormValue("mulai"), r.FormValue("selesai"), r.FormValue("alasan"),
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	_ = id
	h.flashRedirect(w, r, "/admin/nodara", err)
}

// handleNodaraMaintenanceDelete POST hapus jendela perawatan.
func (h *Handler) handleNodaraMaintenanceDelete(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara", &errTolak{"ID perawatan tidak valid"})
		return
	}
	err := h.Dom.NodaraNodes.DeleteMaintenance(r.Context(), id)
	h.flashRedirect(w, r, "/admin/nodara", err)
}

// handleNodaraNotifications GET kanal dan outbox ter-mask (admin).
func (h *Handler) handleNodaraNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Read.QueryContext(r.Context(), `SELECT id, provider, target_masked, is_active,
                COALESCE(last_status,''), COALESCE(last_error_masked,''), created_at FROM notification_channels ORDER BY id`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Kanal tidak bisa dibaca")
		return
	}
	defer rows.Close()
	type ch struct {
		ID        int64  `json:"id"`
		Provider  string `json:"provider"`
		Target    string `json:"target_masked"`
		IsActive  bool   `json:"is_active"`
		LastStat  string `json:"last_status"`
		LastError string `json:"last_error_masked"`
		CreatedAt string `json:"created_at"`
	}
	var chans []ch
	for rows.Next() {
		var c ch
		var active int
		if rows.Scan(&c.ID, &c.Provider, &c.Target, &active, &c.LastStat, &c.LastError, &c.CreatedAt) == nil {
			c.IsActive = active == 1
			chans = append(chans, c)
		}
	}
	outbox, _ := h.DB.Read.QueryContext(r.Context(), `SELECT id, channel_id, dedup_key, payload_masked,
                status, attempts, next_attempt_at, sent_at, created_at FROM notification_outbox
                ORDER BY created_at DESC LIMIT 50`)
	defer outbox.Close()
	type ob struct {
		ID        int64  `json:"id"`
		ChannelID int64  `json:"channel_id"`
		DedupKey  string `json:"dedup_key"`
		Payload   string `json:"payload_masked"`
		Status    string `json:"status"`
		Attempts  int    `json:"attempts"`
		NextAt    string `json:"next_attempt_at"`
		SentAt    string `json:"sent_at"`
		CreatedAt string `json:"created_at"`
	}
	var outboxRows []ob
	for outbox.Next() {
		var o ob
		var sent, next string
		if outbox.Scan(&o.ID, &o.ChannelID, &o.DedupKey, &o.Payload, &o.Status, &o.Attempts, &next, &sent, &o.CreatedAt) == nil {
			o.SentAt, o.NextAt = sent, next
			outboxRows = append(outboxRows, o)
		}
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"channels": chans, "outbox": outboxRows})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Notifikasi Nodara")
	d.Data = map[string]any{"Channels": chans, "Outbox": outboxRows}
	h.render(w, r, http.StatusOK, "admin/nodara_notifications.html", d)
}

// handleNodaraNotifyTest POST uji kirim 1 kanal, rate limit, audit.
func (h *Handler) handleNodaraNotifyTest(w http.ResponseWriter, r *http.Request) {
	if !h.rateLimit("nodara_notify_test:"+ClientIPOf(r), 4, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	channelID := formInt64(r, "channel_id")
	var provider string
	if err := h.DB.Read.QueryRowContext(r.Context(), `SELECT provider FROM notification_channels WHERE id=?`,
		channelID).Scan(&provider); err != nil {
		h.flashRedirect(w, r, "/admin/nodara/notifications", &errTolak{"kanal tidak ditemukan"})
		return
	}
	err := h.Dom.Notify.SendTest(r.Context(), provider)
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.notification_test", "channel", channelID, `{"test":true}`, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/notifications", err)
}

// handleNodaraExportCSV GET export titik node dan pelanggan.
func (h *Handler) handleNodaraExportCSV(w http.ResponseWriter, r *http.Request) {
	data, err := h.Dom.NodaraNodes.ExportPointsCSV(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Export tidak bisa dibuat")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="nodara-titik.csv"`)
	_, _ = w.Write(data)
}

// handleNodaraImport POST pratinjau import CSV (tidak mengubah data).
func (h *Handler) handleNodaraImport(w http.ResponseWriter, r *http.Request) {
	data, err := support.ReadRawBody(r, 2<<20)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "CSV terlalu besar")
		return
	}
	res, err := h.Dom.NodaraNodes.PreviewImport(r.Context(), data)
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/nodes", err)
		return
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(res)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Import CSV")
	d.Data = map[string]any{"Import": res}
	h.render(w, r, http.StatusOK, "admin/nodara_import.html", d)
}

// handleNodaraImportApply POST terapkan baris yang benar.
func (h *Handler) handleNodaraImportApply(w http.ResponseWriter, r *http.Request) {
	data, err := support.ReadRawBody(r, 2<<20)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "CSV terlalu besar")
		return
	}
	res, err := h.Dom.NodaraNodes.ApplyImport(r.Context(), data, sessionUserID(SessionOf(r)), ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/nodes", err)
		return
	}
	h.setFlash(w, "ok", fmt.Sprintf("Import diterapkan: %d baris benar, %d gagal", res.Diterapkan, res.Gagal))
	http.Redirect(w, r, "/admin/nodara/nodes", http.StatusSeeOther)
}

// handleNodaraGeocode POST saran wilayah dari koordinat (cache + 1 per detik).
func (h *Handler) handleNodaraGeocode(w http.ResponseWriter, r *http.Request) {
	if !h.rateLimit("nodara_geocode:"+ClientIPOf(r), 1, time.Second) {
		h.rateLimited(w, time.Second)
		return
	}
	lat, lng := formFloat64(r, "lat"), formFloat64(r, "lng")
	wilayah, sumber, err := h.Dom.NodaraNodes.SuggestWilayah(r.Context(), lat, lng)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "geocode", "Sumber wilayah tidak tersedia")
		return
	}
	b, _ := json.Marshal(map[string]any{"wilayah": wilayah, "sumber": sumber})
	writeJSON(w, http.StatusOK, string(b))
}

// ---- Perangkat, telemetri, ping, bw-daily ----------------------------------

// handleNodaraDevices GET kartu perangkat per router (baca).
func (h *Handler) handleNodaraDevices(w http.ResponseWriter, r *http.Request) {
	routers, _ := h.Dom.Routers.List(r.Context())
	var devices []domain.DeviceSummary
	for _, rt := range routers {
		if !rt.IsActive {
			continue
		}
		devices = append(devices, h.Dom.Telemetry.DeviceSummary(rt.ID))
	}
	if devices == nil {
		devices = []domain.DeviceSummary{}
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"devices": devices})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Perangkat")
	d.Data = map[string]any{"Devices": devices, "PingOn": h.Env.FeatureMonitoringPing}
	h.render(w, r, http.StatusOK, "admin/nodara_devices.html", d)
}

// handleNodaraCustomerDetail GET detail monitoring pelanggan.
func (h *Handler) handleNodaraCustomerDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID tidak valid")
		return
	}
	row := h.nodaraCustomerDetail(r, id)
	if wantsJSON(r) {
		b, _ := json.Marshal(row)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Detail Pelanggan Monitoring")
	d.Data = map[string]any{"C": row}
	h.render(w, r, http.StatusOK, "admin/nodara_customer_detail.html", d)
}

// handleNodaraBwDaily GET riwayat trafik WAN harian 80 hari JSON per router.
func (h *Handler) handleNodaraBwDaily(w http.ResponseWriter, r *http.Request) {
	routerID := formInt64(r, "router_id")
	rows, err := h.DB.Read.QueryContext(r.Context(), `SELECT interface_name, tanggal, rx_bytes, tx_bytes
                FROM bw_daily WHERE router_id=? ORDER BY tanggal DESC LIMIT 80`, routerID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Data tidak bisa dibaca")
		return
	}
	defer rows.Close()
	type day struct {
		Tanggal string `json:"tanggal"`
		RxBytes int64  `json:"rx_bytes"`
		TxBytes int64  `json:"tx_bytes"`
	}
	var iface string
	var days []day
	for rows.Next() {
		var d day
		if rows.Scan(&iface, &d.Tanggal, &d.RxBytes, &d.TxBytes) == nil {
			days = append(days, d)
		}
	}
	if days == nil {
		days = []day{}
	}
	b, _ := json.Marshal(map[string]any{"router_id": routerID, "interface_name": iface, "days": days})
	writeJSON(w, http.StatusOK, string(b))
}

// handleNodaraPing POST ping manual dari router terpilih (admin/operator).
func (h *Handler) handleNodaraPing(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureMonitoringPing, "FEATURE_MONITORING_PING") {
		return
	}
	if !h.rateLimit("nodara_ping:"+ClientIPOf(r), 6, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	routerID := formInt64(r, "router_id")
	target := strings.TrimSpace(r.FormValue("target"))
	count := int(formInt64(r, "count"))
	if count < 1 || count > 5 {
		count = 2
	}
	res, err := h.Dom.Telemetry.ManualPing(r.Context(), routerID, target, count)
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.ping_manual", "router", routerID,
		fmt.Sprintf(`{"target":%q,"count":%d}`, target, count), ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/devices", err)
		return
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(res)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	h.setFlash(w, "ok", fmt.Sprintf("Ping %s: %d/%d balasan, rata-rata %.1f ms",
		target, res.Received, res.Sent, res.AvgMs))
	http.Redirect(w, r, "/admin/nodara/devices", http.StatusSeeOther)
}

// ---- OLT dan ONU ------------------------------------------------------------

// handleNodaraOLTs GET daftar OLT (baca) atau POST create/update (admin).
func (h *Handler) handleNodaraOLTs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		f := domain.OLTForm{
			RouterID: formInt64(r, "router_id"), Name: r.FormValue("name"), Host: r.FormValue("host"),
			SNMPPort: int(formInt64(r, "snmp_port")), SNMPVersion: r.FormValue("snmp_version"),
			ProfileKey: r.FormValue("profile_key"), CustomOIDJSON: r.FormValue("custom_oid_json"),
			CommunityRead: r.FormValue("community_read"), CommunityWrite: r.FormValue("community_write"),
			PollIntervalSec: int(formInt64(r, "poll_interval_sec")), ONUScheme: r.FormValue("onu_web_scheme"),
			ONUWebPort: int(formInt64(r, "onu_web_port")), Notes: r.FormValue("notes"),
			IsActive:            r.FormValue("is_active") != "0",
			CommunityWriteClear: r.FormValue("community_write_clear") == "1",
		}
		var err error
		if id := formInt64(r, "id"); id > 0 {
			err = h.Dom.OLTs.Update(r.Context(), id, f, sessionUserID(SessionOf(r)), ClientIPOf(r))
		} else {
			_, err = h.Dom.OLTs.Create(r.Context(), f, sessionUserID(SessionOf(r)), ClientIPOf(r))
		}
		h.flashRedirect(w, r, "/admin/nodara/olts", err)
		return
	}
	olts, err := h.Dom.OLTs.List(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "OLT tidak bisa dibaca")
		return
	}
	type oltView struct {
		domain.OLT
		ProfileLabel string `json:"profile_label"`
	}
	profiles := monitoring.BuiltinProfiles()
	var views []oltView
	for _, o := range olts {
		prof := monitoring.MergeProfile(profiles[o.ProfileKey], o.CustomOIDJSON)
		views = append(views, oltView{OLT: o, ProfileLabel: monitoring.ProfileDisplayLabel(prof)})
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"olts": views})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Perangkat OLT")
	d.Data = map[string]any{
		"OLTs": views, "Profiles": profiles,
		"SNMPOn": h.Env.FeatureOLTSNMP, "RebootOn": h.Env.FeatureONUReboot,
	}
	h.render(w, r, http.StatusOK, "admin/nodara_olts.html", d)
}

// handleNodaraOLTDetail GET detail OLT dan ONU di bawahnya (baca).
func (h *Handler) handleNodaraOLTDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID tidak valid")
		return
	}
	o, err := h.Dom.OLTs.Get(r.Context(), id)
	if err != nil {
		h.nodaraForbidden(w, r, "OLT tidak ditemukan")
		return
	}
	onus := h.nodaraONURows(r, id, 0)
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"olt": o, "onus": onus})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	prof := monitoring.MergeProfile(monitoring.BuiltinProfiles()[o.ProfileKey], o.CustomOIDJSON)
	d := h.basePage(r, "Detail OLT "+o.Name)
	d.Data = map[string]any{"OLT": o, "ONUS": onus, "ProfileLabel": monitoring.ProfileDisplayLabel(prof)}
	h.render(w, r, http.StatusOK, "admin/nodara_olt_detail.html", d)
}

// handleNodaraOLTDelete POST soft delete OLT (admin).
func (h *Handler) handleNodaraOLTDelete(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	err := h.Dom.OLTs.Delete(r.Context(), id, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/olts", err)
}

// handleNodaraOLTTest POST test koneksi sysInfo (admin).
func (h *Handler) handleNodaraOLTTest(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureOLTSNMP, "FEATURE_OLT_SNMP") {
		return
	}
	if !h.rateLimit("olt_test:"+ClientIPOf(r), 6, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	sys, err := h.Dom.OLTs.Test(r.Context(), id)
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.olt_tested", "olt", id, `{"test":true}`, ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"Test gagal: error ter-mask"})
		return
	}
	h.setFlash(w, "ok", fmt.Sprintf("Test sukses: sysName=%q uptime=%s", sys.SysName, sys.SysUpTime))
	http.Redirect(w, r, "/admin/nodara/olts", http.StatusSeeOther)
}

// handleNodaraOLTScan POST scan profil bawaan (admin, hasil tidak disimpan).
func (h *Handler) handleNodaraOLTScan(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureOLTSNMP, "FEATURE_OLT_SNMP") {
		return
	}
	if !h.rateLimit("olt_scan:"+ClientIPOf(r), 4, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	probes, err := h.Dom.OLTs.Scan(r.Context(), id)
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.olt_scanned", "olt", id, `{"scan":true}`, ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/olts/"+strconv.FormatInt(id, 10), &errTolak{"Scan gagal: error ter-mask"})
		return
	}
	d := h.basePage(r, "Hasil Scan OLT")
	d.Data = map[string]any{"Probes": probes, "OLTID": id}
	h.render(w, r, http.StatusOK, "admin/nodara_scan.html", d)
}

// handleNodaraOLTDeepScan POST deepscan subtree (admin).
func (h *Handler) handleNodaraOLTDeepScan(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureOLTSNMP, "FEATURE_OLT_SNMP") {
		return
	}
	if !h.rateLimit("olt_deepscan:"+ClientIPOf(r), 2, 5*time.Minute) {
		h.rateLimited(w, 5*time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	subs, err := h.Dom.OLTs.DeepScan(r.Context(), id, r.FormValue("base_oid"))
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.olt_deepscanned", "olt", id, `{"deepscan":true}`, ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/olts/"+strconv.FormatInt(id, 10), &errTolak{"Deepscan gagal: error ter-mask"})
		return
	}
	d := h.basePage(r, "Hasil Deepscan OLT")
	d.Data = map[string]any{"Subtrees": subs, "OLTID": id}
	h.render(w, r, http.StatusOK, "admin/nodara_scan.html", d)
}

// handleNodaraOLTDiag POST diag sysInfo ter-mask dan hitungan ONU per profil.
func (h *Handler) handleNodaraOLTDiag(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureOLTSNMP, "FEATURE_OLT_SNMP") {
		return
	}
	if !h.rateLimit("olt_diag:"+ClientIPOf(r), 4, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	diag, err := h.Dom.OLTs.Diag(r.Context(), id)
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.olt_diag", "olt", id, `{"diag":true}`, ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/olts/"+strconv.FormatInt(id, 10), &errTolak{"Diag gagal: error ter-mask"})
		return
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(diag)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Diag OLT")
	d.Data = map[string]any{"Diag": diag, "OLTID": id}
	h.render(w, r, http.StatusOK, "admin/nodara_scan.html", d)
}

// handleNodaraOLTPollNow POST walk OLT segera (admin).
func (h *Handler) handleNodaraOLTPollNow(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureOLTSNMP, "FEATURE_OLT_SNMP") {
		return
	}
	if !h.rateLimit("olt_poll:"+ClientIPOf(r), 4, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/olts", &errTolak{"ID OLT tidak valid"})
		return
	}
	err := h.Dom.OLTs.PollNow(r.Context(), id)
	h.flashRedirect(w, r, "/admin/nodara/olts/"+strconv.FormatInt(id, 10), err)
}

// handleNodaraONUS GET daftar ONU lintas OLT dengan filter (baca).
func (h *Handler) handleNodaraONUS(w http.ResponseWriter, r *http.Request) {
	rows := h.nodaraONURows(r, formInt64(r, "olt_id"), 0)
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"onus": rows})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "ONU")
	d.Data = map[string]any{"ONUS": rows, "FilterOLT": formInt64(r, "olt_id"),
		"RebootOn": h.Env.FeatureONUReboot}
	h.render(w, r, http.StatusOK, "admin/nodara_onus.html", d)
}

// handleNodaraONUDetail GET detail ONU + grafik Rx 7 hari.
func (h *Handler) handleNodaraONUDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID tidak valid")
		return
	}
	row := h.nodaraONURows(r, 0, id)
	if wantsJSON(r) {
		b, _ := json.Marshal(row)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Detail ONU")
	d.Data = map[string]any{"ONUS": row, "RebootOn": h.Env.FeatureONUReboot}
	h.render(w, r, http.StatusOK, "admin/nodara_onu_detail.html", d)
}

// handleNodaraONULink POST hubungkan ONU ke customer manual (admin/operator).
func (h *Handler) handleNodaraONULink(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/onus", &errTolak{"ID ONU tidak valid"})
		return
	}
	err := h.Dom.OLTs.LinkONU(r.Context(), id, formInt64(r, "customer_id"),
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/onus/"+strconv.FormatInt(id, 10), err)
}

// handleNodaraONUUnlink POST lepas link ONU (admin/operator).
func (h *Handler) handleNodaraONUUnlink(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/onus", &errTolak{"ID ONU tidak valid"})
		return
	}
	err := h.Dom.OLTs.UnlinkONU(r.Context(), id, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/onus/"+strconv.FormatInt(id, 10), err)
}

// handleNodaraONUReboot POST reboot ONU berflag + konfirmasi nama/SN.
func (h *Handler) handleNodaraONUReboot(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureONUReboot, "FEATURE_ONU_REBOOT") {
		return
	}
	if !h.rateLimit("onu_reboot:"+ClientIPOf(r), 3, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/onus", &errTolak{"ID ONU tidak valid"})
		return
	}
	err := h.Dom.OLTs.RebootONU(r.Context(), id, r.FormValue("confirm"),
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/onus/"+strconv.FormatInt(id, 10), err)
}

// handleNodaraCustomerMonitor POST ubah label dan catatan monitoring (admin).
func (h *Handler) handleNodaraCustomerMonitor(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/customers", &errTolak{"ID pelanggan tidak valid"})
		return
	}
	err := h.Dom.NodaraNodes.UpdateMonitor(r.Context(), id, r.FormValue("label"),
		r.FormValue("note"), sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/customers", err)
}

// ---- Endpoint statis --------------------------------------------------------

// handleNodaraEndpoints GET daftar endpoint (baca) atau POST create/update.
func (h *Handler) handleNodaraEndpoints(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		f := domain.EndpointForm{
			RouterID: formInt64(r, "router_id"), CustomerID: formInt64(r, "customer_id"),
			ODPID: formInt64(r, "odp_id"), Name: r.FormValue("name"),
			IPAddress: r.FormValue("ip_address"), QueueName: r.FormValue("queue_name"),
			Label: r.FormValue("label"), Note: r.FormValue("note"),
			Wilayah: r.FormValue("wilayah"), IsActive: r.FormValue("is_active") != "0",
		}
		var err error
		if id := formInt64(r, "id"); id > 0 {
			err = h.Dom.Endpoints.Update(r.Context(), id, f, sessionUserID(SessionOf(r)), ClientIPOf(r))
		} else {
			_, err = h.Dom.Endpoints.Create(r.Context(), f, sessionUserID(SessionOf(r)), ClientIPOf(r))
		}
		h.flashRedirect(w, r, "/admin/nodara/endpoints", err)
		return
	}
	eps, err := h.Dom.Endpoints.List(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Endpoint tidak bisa dibaca")
		return
	}
	if eps == nil {
		eps = []domain.Endpoint{}
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"endpoints": eps})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Klien IP Statis")
	d.Data = map[string]any{"Endpoints": eps, "PingOn": h.Env.FeatureMonitoringPing,
		"StaticOn": h.Env.FeatureStaticEndpoints}
	h.render(w, r, http.StatusOK, "admin/nodara_endpoints.html", d)
}

// handleNodaraEndpointDelete POST soft delete endpoint.
func (h *Handler) handleNodaraEndpointDelete(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/endpoints", &errTolak{"ID endpoint tidak valid"})
		return
	}
	err := h.Dom.Endpoints.Delete(r.Context(), id, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/endpoints", err)
}

// handleNodaraEndpointPoint POST mentitik endpoint.
func (h *Handler) handleNodaraEndpointPoint(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/endpoints", &errTolak{"ID endpoint tidak valid"})
		return
	}
	err := h.Dom.Endpoints.Point(r.Context(), id, formFloat64(r, "lat"), formFloat64(r, "lng"),
		r.FormValue("wilayah"), r.FormValue("wilayah_manual") == "1",
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/endpoints", err)
}

// ---- Backup router ----------------------------------------------------------

func (h *Handler) guardBackupFlag(w http.ResponseWriter, r *http.Request) bool {
	return h.guardSubflag(w, r, h.Env.FeatureRouterBackup, "FEATURE_ROUTER_BACKUP")
}

// handleNodaraBackups GET daftar backup + jadwal per router (admin).
func (h *Handler) handleNodaraBackups(w http.ResponseWriter, r *http.Request) {
	routerID := formInt64(r, "router_id")
	backups, err := h.Dom.Backups.List(r.Context(), routerID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Backup tidak bisa dibaca")
		return
	}
	if backups == nil {
		backups = []domain.RouterBackup{}
	}
	routers, _ := h.Dom.Routers.List(r.Context())
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"backups": backups})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Backup RouterOS")
	d.Data = map[string]any{"Backups": backups, "Routers": routers, "RouterID": routerID,
		"Dir": h.Env.RouterBackupDir}
	h.render(w, r, http.StatusOK, "admin/nodara_backups.html", d)
}

// handleNodaraBackupRun POST backup sekarang (admin, rate limit).
func (h *Handler) handleNodaraBackupRun(w http.ResponseWriter, r *http.Request) {
	if !h.guardBackupFlag(w, r) {
		return
	}
	if !h.rateLimit("router_backup:"+ClientIPOf(r), 3, 5*time.Minute) {
		h.rateLimited(w, 5*time.Minute)
		return
	}
	routerID := formInt64(r, "router_id")
	if routerID == 0 {
		h.flashRedirect(w, r, "/admin/nodara/router-backups", &errTolak{"router_id wajib"})
		return
	}
	b, err := h.Dom.Backups.Run(r.Context(), routerID, "manual", sessionUserID(SessionOf(r)), ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/nodara/router-backups", err)
		return
	}
	h.setFlash(w, "ok", fmt.Sprintf("Backup sukses: %s (SHA256 tercatat)", b.Filename))
	http.Redirect(w, r, "/admin/nodara/router-backups", http.StatusSeeOther)
}

// handleNodaraBackupSchedule POST ubah jadwal dan retensi per router.
func (h *Handler) handleNodaraBackupSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.guardBackupFlag(w, r) {
		return
	}
	err := h.Dom.Backups.UpdateSchedule(r.Context(), formInt64(r, "router_id"),
		r.FormValue("backup_schedule"), r.FormValue("backup_time"),
		int(formInt64(r, "backup_weekday")), int(formInt64(r, "backup_retain_count")),
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/router-backups", err)
}

// handleNodaraBackupDownload GET unduh file export (admin, rate limit).
func (h *Handler) handleNodaraBackupDownload(w http.ResponseWriter, r *http.Request) {
	if !h.guardBackupFlag(w, r) {
		return
	}
	if !h.rateLimit("backup_dl:"+ClientIPOf(r), 10, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	id := pathID(r)
	if id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID tidak valid")
		return
	}
	list, err := h.Dom.Backups.List(r.Context(), 0)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Backup tidak bisa dibaca")
		return
	}
	var target *domain.RouterBackup
	for i := range list {
		if list[i].ID == id && list[i].Status == "success" {
			target = &list[i]
			break
		}
	}
	if target == nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "Backup tidak ditemukan")
		return
	}
	f, err := os.Open(h.Dom.Backups.LocalPath(*target))
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "File backup tidak ada di disk")
		return
	}
	defer f.Close()
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", sessionUserID(SessionOf(r)),
		"nodara.router_backup_downloaded", "router_backup", id, `{}`, ClientIPOf(r))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, target.Filename))
	_, _ = io.Copy(w, f)
}

// handleNodaraBackupDelete POST hapus file backup (admin).
func (h *Handler) handleNodaraBackupDelete(w http.ResponseWriter, r *http.Request) {
	if !h.guardBackupFlag(w, r) {
		return
	}
	id := pathID(r)
	if id <= 0 {
		h.flashRedirect(w, r, "/admin/nodara/router-backups", &errTolak{"ID tidak valid"})
		return
	}
	err := h.Dom.Backups.Delete(r.Context(), id, sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/router-backups", err)
}

// ---- Lisensi ----------------------------------------------------------------

// handleNodaraLicense GET status lisensi (admin, flag lisensi).
func (h *Handler) handleNodaraLicense(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureLicense, "FEATURE_LICENSE") {
		return
	}
	st := h.Dom.License.Status(r.Context())
	if wantsJSON(r) {
		b, _ := json.Marshal(st)
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Lisensi")
	d.Data = map[string]any{"License": st}
	h.render(w, r, http.StatusOK, "admin/nodara_license.html", d)
}

// handleNodaraLicenseActivate POST aktivasi lisensi (admin, rate limit).
func (h *Handler) handleNodaraLicenseActivate(w http.ResponseWriter, r *http.Request) {
	if !h.guardSubflag(w, r, h.Env.FeatureLicense, "FEATURE_LICENSE") {
		return
	}
	if !h.rateLimit("license_act:"+ClientIPOf(r), 3, 5*time.Minute) {
		h.rateLimited(w, 5*time.Minute)
		return
	}
	err := h.Dom.License.Activate(r.Context(), r.FormValue("payload"), r.FormValue("signature"),
		sessionUserID(SessionOf(r)), ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/nodara/license", err)
}

// ---- helper form ------------------------------------------------------------

func formInt64Ptr(r *http.Request, key string) *int64 {
	if strings.TrimSpace(r.FormValue(key)) == "" {
		return nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(r.FormValue(key)), 10, 64)
	if err != nil || v == 0 {
		return nil
	}
	return &v
}

func formIntPtr(r *http.Request, key string) *int {
	if strings.TrimSpace(r.FormValue(key)) == "" {
		return nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(r.FormValue(key)))
	if err != nil {
		return nil
	}
	return &v
}

func formFloat64(r *http.Request, key string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue(key)), 64)
	return v
}

func formFloat64Ptr(r *http.Request, key string) *float64 {
	if strings.TrimSpace(r.FormValue(key)) == "" {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue(key)), 64)
	if err != nil {
		return nil
	}
	return &v
}

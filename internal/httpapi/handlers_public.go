package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// handleHealth liveness: {"status":"ok"} (Lampiran A.1).
func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, `{"status":"ok"}`)
}

// handleReady database + config + gateway + status qris_static NMID ter-mask
// + status konfigurasi Modul 9 dan Modul 10 (Lampiran A.1).
// Payload penuh tidak pernah ada di response (kontrak 15.1).
func (h *Handler) handleReady(w http.ResponseWriter, r *http.Request) {
	type ready struct {
		Status         string            `json:"status"`
		Database       string            `json:"database"`
		QrisStatic     string            `json:"qris_static"`
		QrisNMIDMasked string            `json:"qris_nmid_masked"`
		Gateways       map[string]string `json:"gateways"`
		Worker         string            `json:"worker"`
		CronTicker     string            `json:"cron_ticker"`
		BurstCalc      string            `json:"burstcalc"`
		BurstCalcApply string            `json:"burstcalc_apply"`
		ZeroTierRemote string            `json:"zerotier_remote"`
		Nodara         string            `json:"nodara"`
		Telemetry      string            `json:"telemetry"`
		OLTSNMP        string            `json:"olt_snmp"`
		StaticEndpoint string            `json:"static_endpoints"`
		ONUReboot      string            `json:"onu_reboot"`
		RouterBackup   string            `json:"router_backup"`
		License        string            `json:"license"`
		MonitoringDemo string            `json:"monitoring_demo"`
	}
	resp := ready{
		Gateways:   map[string]string{},
		Worker:     "off",
		CronTicker: "off",
	}
	if h.WorkerOn {
		resp.Worker = "running"
	}
	if h.Env.CronTicker {
		resp.CronTicker = "on"
	}
	if err := h.DB.Read.Ping(); err != nil {
		resp.Database = "error"
	} else {
		resp.Database = "ok"
	}
	// Payload QRIS: NMID ter-mask, payload penuh tidak pernah tampil.
	resp.QrisStatic = "not_configured"
	resp.QrisNMIDMasked = ""
	if h.Env.QrisStaticEnabled && h.Env.QrisStaticPayload != "" {
		if list, err := qris.ParseTLV(h.Env.QrisStaticPayload); err == nil {
			if err := qris.VerifyCRC(h.Env.QrisStaticPayload); err == nil && qris.DecodeNMID(list) != "" {
				resp.QrisStatic = "ok"
				resp.QrisNMIDMasked = qris.MaskNMID(qris.DecodeNMID(list))
			} else {
				resp.QrisStatic = "invalid"
			}
		} else {
			resp.QrisStatic = "invalid"
		}
	}
	// Status konfigurasi Modul 9 dan Modul 10 (Lampiran A.1). Nilai ini tidak
	// pernah membuat /ready gagal; ZeroTier hanya off atau test_unverified.
	resp.BurstCalc = mapOnOff(h.Env.FeatureBurstCalc)
	resp.BurstCalcApply = mapOnOff(h.Env.FeatureBurstCalcApply)
	resp.ZeroTierRemote = "off"
	if h.Env.FeatureZeroTier {
		resp.ZeroTierRemote = "test_unverified"
	}

	// Status Modul 11 (Lampiran A.1): on/off/not_configured/stale dan flag
	// on/off; semuanya status konfigurasi dan tidak membuat /ready gagal.
	resp.Nodara = mapOnOff(h.Env.FeatureNodara)
	resp.Telemetry = mapOnOffNotCfg(h.Env.FeatureTelemetry, h.Env.NodaraRESTPass != "")
	resp.OLTSNMP = mapOnOffNotCfg(h.Env.FeatureOLTSNMP, h.hasActiveOLT())
	resp.StaticEndpoint = mapOnOffNotCfg(h.Env.FeatureStaticEndpoints, h.hasActiveEndpoint())
	resp.ONUReboot = mapOnOff(h.Env.FeatureONUReboot)
	resp.RouterBackup = mapOnOff(h.Env.FeatureRouterBackup)
	resp.License = "off"
	if h.Env.FeatureLicense {
		resp.License = "not_configured"
		if st := h.Dom.License.Status(r.Context()); st.Status == "active" || st.Status == "expired" {
			resp.License = st.Status
		}
	}
	resp.MonitoringDemo = mapOnOff(h.Env.MonitoringDemo)

	resp.Gateways["tripay"] = cfgOrNot(h.Env.TripayPrivateKey != "")
	resp.Gateways["midtrans"] = cfgOrNot(h.Env.MidtransServerKey != "")
	resp.Gateways["xendit"] = cfgOrNot(h.Env.XenditWebhookToken != "")
	resp.Gateways["duitku"] = cfgOrNot(h.Env.DuitkuAPIKey != "")
	resp.Gateways["qris_static"] = resp.QrisStatic

	ok := resp.Database == "ok" &&
		!(h.Env.IsProduction() && h.Env.PosterRequirePayloadProd && resp.QrisStatic != "ok")
	resp.Status = "ready"
	if !ok {
		resp.Status = "unready"
		writeJSON(w, http.StatusServiceUnavailable, marshalReady(resp))
		return
	}
	writeJSON(w, http.StatusOK, marshalReady(resp))
}

func mapOnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func cfgOrNot(configured bool) string {
	if configured {
		return "configured"
	}
	return "not_configured"
}

func marshalReady(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// handlePortal GET /: daftar paket hotspot aktif (Bab 15.2 public/portal.html).
func (h *Handler) handlePortal(w http.ResponseWriter, r *http.Request) {
	pkgs, err := h.Dom.Packages.ListHotspot(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Paket Hotspot")
	d.Data = map[string]any{"Packages": pkgs, "QrisReady": h.qrisReady()}
	h.render(w, r, http.StatusOK, "public/portal.html", d)
}

func (h *Handler) qrisReady() bool {
	return h.Env.QrisStaticEnabled && h.Env.QrisStaticPayload != ""
}

// handleVoucherPage GET /voucher/{orderId}: voucher + countdown kalender +
// poster order sekali (kontrak 4.1, 15.2 public/voucher.html).
func (h *Handler) handleVoucherPage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("orderId")
	order, err := h.Dom.Orders.GetByToken(r.Context(), token)
	if err != nil {
		h.renderError(w, r, http.StatusNotFound, "Voucher tidak ditemukan")
		return
	}
	data := map[string]any{"Order": order}
	if order.Status == "paid" {
		if v, err := h.Dom.Vouchers.GetForVoucherPage(r.Context(), order.ID); err == nil {
			data["Voucher"] = v
		}
	}
	d := h.basePage(r, "Voucher Hotspot")
	d.Data = data
	h.render(w, r, http.StatusOK, "public/voucher.html", d)
}

// handlePayCreate POST /api/pay/create (Lampiran A.1): buat order + transaksi.
// Publik, rate limit 10 per menit per IP (§16.1).
func (h *Handler) handlePayCreate(w http.ResponseWriter, r *http.Request) {
	ip := ClientIPOf(r)
	if !h.rateLimit("pay_create:"+ip, 10, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	var req struct {
		PackageID int64  `json:"package_id"`
		Gateway   string `json:"gateway"`
	}
	raw, err := support.ReadRawBody(r, 16*1024)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Body tidak bisa dibaca")
		return
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "JSON tidak valid")
		return
	}
	pkg, err := h.Dom.Packages.GetByID(r.Context(), req.PackageID)
	if err != nil || !pkg.IsActive || pkg.ServiceType != "hotspot" {
		writeJSONError(w, http.StatusNotFound, "not_found", "Paket tidak ditemukan")
		return
	}
	// Gateway: kosong berarti fallback chain; tahap 1 chain berakhir di
	// qris_static (kontrak §12.2: fallback chain hanya untuk create).
	gw := req.Gateway
	if gw == "" {
		gw = h.defaultGateway()
	}
	if gw != "qris_static" {
		writeJSONError(w, http.StatusUnprocessableEntity, "gateway_unavailable",
			"Gateway pembayaran itu belum tersedia, gunakan QRIS statis")
		return
	}
	if !h.qrisReady() {
		writeJSONError(w, http.StatusServiceUnavailable, "qris_not_ready",
			"QRIS statis belum dikonfigurasi, hubungi admin")
		return
	}
	order, poster, err := h.Dom.Orders.CreateHotspot(r.Context(), pkg, ip, "", 0, 0)
	if err != nil {
		var tolak *domain.ErrDitolak
		if errors.As(err, &tolak) {
			writeJSONError(w, http.StatusUnprocessableEntity, "rejected", tolak.Alasan)
			return
		}
		h.logError(r, err.Error())
		writeJSONError(w, http.StatusInternalServerError, "internal", "Order gagal dibuat")
		return
	}
	resp := map[string]any{
		"order_id":       order.PublicToken,
		"status":         order.Status,
		"amount":         order.Amount,
		"payable_amount": order.PayableAmount,
		"expires_at":     order.ExpiresAt,
		"payment_url":    nil,
	}
	var qrPayload string
	_ = h.DB.Read.QueryRow(`SELECT qr_string FROM payment_transactions WHERE order_id=?`, order.ID).Scan(&qrPayload)
	if qrPayload != "" {
		resp["qr_string"] = qrPayload
	}
	if poster != nil {
		resp["poster"] = poster
	}
	b, _ := json.Marshal(resp)
	writeJSON(w, http.StatusCreated, string(b))
}

// defaultGateway mengambil gateway pertama fallback chain yang aktif.
func (h *Handler) defaultGateway() string {
	for _, g := range h.Env.PaymentFallbackChain {
		if g == "qris_static" && h.qrisReady() {
			return "qris_static"
		}
	}
	return h.Env.PaymentDefaultGateway
}

// handlePayStatus GET /api/pay/status/{orderId} (Lampiran A.1).
// Password tidak pernah ada di JSON polling (kontrak 15.2).
func (h *Handler) handlePayStatus(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("orderId")
	order, err := h.Dom.Orders.GetByToken(r.Context(), token)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "Order tidak ditemukan")
		return
	}
	resp := map[string]any{
		"order_id":       order.PublicToken,
		"status":         order.Status,
		"amount":         order.Amount,
		"payable_amount": order.PayableAmount,
		"expires_at":     order.ExpiresAt,
		"paid_at":        nullStrJSON(order.PaidAt),
		"voucher_url":    nil,
	}
	if order.Status == "paid" {
		resp["voucher_url"] = "/voucher/" + order.PublicToken
	}
	b, _ := json.Marshal(resp)
	writeJSON(w, http.StatusOK, string(b))
}

func nullStrJSON(ns sql.NullString) any {
	if ns.Valid {
		return ns.String
	}
	return nil
}

// mapOnOffNotCfg on/off dengan kondisi konfigurasi terisi (not_configured).
func mapOnOffNotCfg(on, configured bool) string {
	if !on {
		return "off"
	}
	if !configured {
		return "not_configured"
	}
	return "on"
}

// hasActiveOLT true bila ada OLT aktif terdaftar.
func (h *Handler) hasActiveOLT() bool {
	var n int64
	_ = h.DB.Read.QueryRow(`SELECT COUNT(*) FROM olts WHERE deleted_at IS NULL AND is_active=1`).Scan(&n)
	return n > 0
}

// hasActiveEndpoint true bila ada endpoint statis aktif terdaftar.
func (h *Handler) hasActiveEndpoint() bool {
	var n int64
	_ = h.DB.Read.QueryRow(`SELECT COUNT(*) FROM monitored_endpoints WHERE deleted_at IS NULL AND is_active=1`).Scan(&n)
	return n > 0
}

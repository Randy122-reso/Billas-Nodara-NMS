package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
)

// handleWifiPortal GET /wifi: captive portal RTRWNET (Modul 5, alur Bab 6).
// Memvalidasi SSID, mencatat captive_portal_sessions, menerbitkan
// session_token HMAC, menampilkan paket available_on_captive=1.
func (h *Handler) handleWifiPortal(w http.ResponseWriter, r *http.Request) {
	if !h.Env.WifiCaptiveEnabled {
		h.renderError(w, r, http.StatusForbidden, "Captive portal sedang dimatikan")
		return
	}
	ssid := r.FormValue("ssid")
	if ssid == "" {
		// Redirect hotspot default SSID pertama.
		ssid = h.Env.WifiAllowedSSIDs[0]
	}
	routerID := int64(0)
	if v := formInt64(r, "router_id"); v > 0 {
		routerID = v
	}
	ip := ClientIPOf(r)
	mac := r.FormValue("client_mac")
	token, err := h.Dom.Captive.IssueSession(r.Context(), ssid, routerID, ip, mac)
	if err != nil {
		var tolak *domain.ErrDitolak
		if errors.As(err, &tolak) {
			h.renderError(w, r, http.StatusForbidden, tolak.Alasan)
			return
		}
		h.logError(r, err.Error())
		h.renderError(w, r, http.StatusInternalServerError, "Session captive gagal dibuat")
		return
	}
	pkgs, err := h.Dom.Packages.ListCaptive(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "WiFi "+ssid)
	d.Data = map[string]any{
		"Packages":     pkgs,
		"SSID":         ssid,
		"SessionToken": token,
		"TermsURL":     r.FormValue("terms"),
	}
	h.render(w, r, http.StatusOK, "wifi/portal.html", d)
}

// handleWifiPayCreate POST /api/wifi/pay/create: verifikasi token, rate limit
// IP dan MAC, membuat order captive + transaksi (Lampiran A.1).
func (h *Handler) handleWifiPayCreate(w http.ResponseWriter, r *http.Request) {
	ip := ClientIPOf(r)
	if !h.rateLimit("wifi_create_ip:"+ip, h.Env.WifiRatelimitIP, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	var req struct {
		PackageID    int64  `json:"package_id"`
		SessionToken string `json:"session_token"`
	}
	err := readBodyJSON(r, 16*1024, &req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "JSON tidak valid")
		return
	}
	payload, err := h.Dom.Captive.ValidateToken(r.Context(), req.SessionToken)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "invalid_token", "Session token captive tidak valid")
		return
	}
	mac := payload.MAC
	if mac != "" {
		if !h.rateLimit("wifi_create_mac:"+mac, h.Env.WifiRatelimitMAC, time.Minute) {
			h.rateLimited(w, time.Minute)
			return
		}
	}
	pkg, err := h.Dom.Packages.GetByID(r.Context(), req.PackageID)
	if err != nil || !pkg.IsActive || !pkg.AvailableOnCaptive {
		writeJSONError(w, http.StatusNotFound, "not_found", "Paket captive tidak ditemukan")
		return
	}
	order, poster, err := h.Dom.Orders.CreateCaptive(r.Context(), pkg, ip, mac, 0, payload.RouterID)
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
	if err := h.Dom.Captive.MarkOrdered(r.Context(), req.SessionToken, order.ID); err != nil {
		h.logError(r, err.Error())
	}
	var qrPayload string
	_ = h.DB.Read.QueryRow(`SELECT qr_string FROM payment_transactions WHERE order_id=?`, order.ID).Scan(&qrPayload)
	resp := map[string]any{
		"order_id":       order.PublicToken,
		"status":         order.Status,
		"amount":         order.Amount,
		"payable_amount": order.PayableAmount,
		"expires_at":     order.ExpiresAt,
		"payment_url":    nil,
		"ssid":           payload.SSID,
	}
	if qrPayload != "" {
		resp["qr_string"] = qrPayload
	}
	if poster != nil {
		resp["poster"] = poster
	}
	writeJSONAny(w, http.StatusCreated, resp)
}

// handleWifiPayStatus GET /api/wifi/status/{orderId}: sama dengan pay status,
// voucher_url /wifi/voucher/ saat paid. Password tidak pernah ada di JSON.
func (h *Handler) handleWifiPayStatus(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("orderId")
	order, err := h.Dom.Orders.GetByToken(r.Context(), token)
	if err != nil || order.Source != "captive_portal" {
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
		resp["voucher_url"] = "/wifi/voucher/" + order.PublicToken
	}
	writeJSONAny(w, http.StatusOK, resp)
}

// handleWifiVoucherPage GET /wifi/voucher/{orderId}: password ditampilkan
// sekali dengan peringatan simpan (kontrak 1.5, 14.4 langkah 7).
// password_shown_at diisi dalam transaksi yang sama (kontrak 14.4).
func (h *Handler) handleWifiVoucherPage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("orderId")
	order, err := h.Dom.Orders.GetByToken(r.Context(), token)
	if err != nil || order.Source != "captive_portal" {
		h.renderError(w, r, http.StatusNotFound, "Voucher tidak ditemukan")
		return
	}
	data := map[string]any{"Order": order, "AlreadyShown": false}
	if order.Status == "paid" {
		v, err := h.Dom.Vouchers.GetForVoucherPage(r.Context(), order.ID)
		if err == nil {
			if v.ShownAt.Valid {
				data["AlreadyShown"] = true
			} else {
				data["Voucher"] = v
				_ = h.Dom.Vouchers.ShowOnce(r.Context(), v.ID)
			}
			if err := h.Dom.Captive.MarkPaid(r.Context(), order.ID); err != nil {
				h.logError(r, err.Error())
			}
		}
	}
	d := h.basePage(r, "Password WiFi")
	d.Data = data
	h.render(w, r, http.StatusOK, "wifi/voucher.html", d)
}

// posterFallback bila flag poster OFF: QR polos (kontrak 15.3).
func (h *Handler) posterFallback(qrPayload string) *qris.PosterData {
	if qrPayload == "" {
		return nil
	}
	uri, err := qris.QRDataURI(qrPayload)
	if err != nil {
		return nil
	}
	return &qris.PosterData{Show: false, QRDataURI: uri}
}

// handleWifiOrderPost POST /wifi/order/{packageId}: alur captive tanpa JS
// (kontrak 15.1: alur uang tetap jalan tanpa JS). Membuat order captive
// server-side lalu redirect ke halaman payment dengan polling manual.
func (h *Handler) handleWifiOrderPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	ip := ClientIPOf(r)
	if !h.rateLimit("wifi_create_ip:"+ip, h.Env.WifiRatelimitIP, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	token := r.FormValue("session_token")
	payload, err := h.Dom.Captive.ValidateToken(r.Context(), token)
	if err != nil {
		h.renderError(w, r, http.StatusUnauthorized, "Session captive tidak valid, muat ulang halaman portal WiFi")
		return
	}
	mac := payload.MAC
	if mac != "" && !h.rateLimit("wifi_create_mac:"+mac, h.Env.WifiRatelimitMAC, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	pkg, err := h.Dom.Packages.GetByID(r.Context(), pathID(r))
	if err != nil || !pkg.IsActive || !pkg.AvailableOnCaptive {
		h.renderError(w, r, http.StatusNotFound, "Paket captive tidak ditemukan")
		return
	}
	order, _, err := h.Dom.Orders.CreateCaptive(r.Context(), pkg, ip, mac, 0, payload.RouterID)
	if err != nil {
		var tolak *domain.ErrDitolak
		if errors.As(err, &tolak) {
			h.renderError(w, r, http.StatusUnprocessableEntity, tolak.Alasan)
			return
		}
		h.logError(r, err.Error())
		h.renderError(w, r, http.StatusInternalServerError, "Order gagal dibuat")
		return
	}
	_ = h.Dom.Captive.MarkOrdered(r.Context(), token, order.ID)
	http.Redirect(w, r, "/wifi/payment/"+order.PublicToken, http.StatusSeeOther)
}

// handleWifiPaymentPage GET /wifi/payment/{orderId}: halaman payment captive
// dengan QR dan polling status.
func (h *Handler) handleWifiPaymentPage(w http.ResponseWriter, r *http.Request) {
	order, err := h.Dom.Orders.GetByToken(r.Context(), r.PathValue("orderId"))
	if err != nil || order.Source != "captive_portal" {
		h.renderError(w, r, http.StatusNotFound, "Order tidak ditemukan")
		return
	}
	var poster *qris.PosterData
	var qrPayload string
	_ = h.DB.Read.QueryRow(`SELECT qr_string FROM payment_transactions WHERE order_id=?`, order.ID).Scan(&qrPayload)
	if qrPayload != "" {
		poster, _ = qris.NewPosterData(qrPayload, h.Env.PosterBrand, h.Env.PosterLogo,
			h.Env.PosterShowNMID, h.Env.PosterShowBase, h.Env.PosterShowUnique, h.Env.QrisDynamicPoster,
			order.Amount, order.UniqueCode, order.PayableAmount)
		if poster == nil {
			poster = h.posterFallback(qrPayload)
		}
	}
	d := h.basePage(r, "Pembayaran WiFi")
	d.Data = map[string]any{"Order": order, "Poster": poster, "SSID": ""}
	h.render(w, r, http.StatusOK, "wifi/payment.html", d)
}

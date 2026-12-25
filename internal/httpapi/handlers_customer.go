package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
)

// handlePortalLoginForm GET /portal/login.
func (h *Handler) handlePortalLoginForm(w http.ResponseWriter, r *http.Request) {
	if sd := SessionOf(r); sd != nil && sd.UserType == "customer" {
		http.Redirect(w, r, "/portal/check", http.StatusSeeOther)
		return
	}
	d := h.basePage(r, "Login Pelanggan")
	h.render(w, r, http.StatusOK, "customer/login.html", d)
}

// handlePortalLogin POST /portal/login: customer_code atau pppoe_username +
// password portal, rate limit 5 per 15 menit per IP+username (§16.1).
func (h *Handler) handlePortalLogin(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	identifier := r.FormValue("identifier")
	password := r.FormValue("password")
	bucket := "portal_login:" + ClientIPOf(r) + ":" + identifier
	if !h.rateLimit(bucket, 5, 15*time.Minute) {
		h.rateLimited(w, 15*time.Minute)
		return
	}
	c, err := h.Dom.Customers.Authenticate(r.Context(), identifier, password)
	if err != nil {
		h.setFlash(w, "err", "Kode pelanggan atau password salah")
		http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
		return
	}
	ing := IngressOf(r)
	token, _, _, err := h.Sessions.Create(r.Context(), "customer", c.ID, string(ing), ClientIPOf(r), r.UserAgent(), h.sessionTTL(ing))
	if err != nil {
		h.logError(r, err.Error())
		h.setFlash(w, "err", "Login gagal, coba lagi")
		http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, h.sessionCookie(r, token, ing))
	http.Redirect(w, r, "/portal/check", http.StatusSeeOther)
}

// handlePortalLogout POST /portal/logout (CSRF).
func (h *Handler) handlePortalLogout(w http.ResponseWriter, r *http.Request) {
	if sd := SessionOf(r); sd != nil {
		if ck, err := r.Cookie(sessionCookieNameFor(r)); err == nil {
			_ = h.Sessions.Delete(r.Context(), ck.Value)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookieNameFor(r), Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
}

func sessionCookieNameFor(r *http.Request) string {
	return sessionCookieName(IngressOf(r))
}

// handlePortalCheck GET /portal/check: tagihan + paid_until + garansi + saldo.
func (h *Handler) handlePortalCheck(w http.ResponseWriter, r *http.Request) {
	c := h.portalCustomer(r)
	if c == nil {
		http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
		return
	}
	invoices, _ := h.Dom.Invoices.ListUnpaidOldest(r.Context(), c.ID, 5)
	// Peringatan pelanggan active dengan paid_until kosong = peringatan dashboard
	// (bukan auto isolir, kontrak §12.3 langkah 4).
	d := h.basePage(r, "Tagihan Saya")
	d.Data = map[string]any{
		"Customer": c,
		"Invoices": invoices,
		"Warn":     c.Status == "active" && !c.PaidUntil.Valid,
	}
	h.render(w, r, http.StatusOK, "customer/check.html", d)
}

func (h *Handler) portalCustomer(r *http.Request) *domain.Customer {
	sd := SessionOf(r)
	if sd == nil || sd.UserType != "customer" {
		return nil
	}
	c, err := h.Dom.Customers.GetByID(r.Context(), sd.UserID)
	if err != nil {
		return nil
	}
	return c
}

// handlePortalInvoice GET /portal/invoice/{id}: detail invoice milik sendiri.
// Data milik pelanggan lain menjawab 404 (kontrak Bab 13).
func (h *Handler) handlePortalInvoice(w http.ResponseWriter, r *http.Request) {
	c := h.portalCustomer(r)
	inv, err := h.Dom.Invoices.GetByID(r.Context(), pathID(r))
	if err != nil || inv.CustomerID != c.ID {
		h.renderError(w, r, http.StatusNotFound, "Invoice tidak ditemukan")
		return
	}
	var poster *qris.PosterData
	if inv.QRString.Valid && inv.QRString.String != "" {
		// Poster QR tetap: payload terkunci invoice yang dipakai, bukan env mentah.
		poster, err = qris.NewPosterData(inv.QRString.String, h.Env.PosterBrand, h.Env.PosterLogo,
			h.Env.PosterShowNMID, h.Env.PosterShowBase, h.Env.PosterShowUnique, h.Env.QrisDynamicPoster,
			inv.BaseAmount, inv.UniqueCode, inv.PayableAmount)
		if err != nil {
			// Fallback QR polos: alur pembayaran tidak berubah (kontrak 15.3).
			poster = h.posterFallback(inv.QRString.String)
		}
	}
	d := h.basePage(r, "Invoice "+inv.InvoiceNumber)
	d.Data = map[string]any{"Invoice": inv, "Poster": poster}
	h.render(w, r, http.StatusOK, "customer/invoice.html", d)
}

// handlePortalPay POST /portal/pay/{id}: pilih metode bayar (kontrak Bab 13).
// Tahap 1: qris_static memakai QR tetap invoice; provider lain tahap 2.
func (h *Handler) handlePortalPay(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	c := h.portalCustomer(r)
	inv, err := h.Dom.Invoices.GetByID(r.Context(), pathID(r))
	if err != nil || inv.CustomerID != c.ID {
		h.renderError(w, r, http.StatusNotFound, "Invoice tidak ditemukan")
		return
	}
	if inv.Status != "unpaid" {
		h.setFlash(w, "err", "Invoice tidak sedang menunggu pembayaran")
		http.Redirect(w, r, "/portal/check", http.StatusSeeOther)
		return
	}
	method := r.FormValue("method")
	if method != "qris_static" {
		h.setFlash(w, "err", "Metode pembayaran itu belum tersedia, gunakan QRIS statis")
		http.Redirect(w, r, "/portal/invoice/"+itoa(int(inv.ID)), http.StatusSeeOther)
		return
	}
	if !h.qrisReady() {
		h.setFlash(w, "err", "QRIS statis belum dikonfigurasi, hubungi admin")
		http.Redirect(w, r, "/portal/invoice/"+itoa(int(inv.ID)), http.StatusSeeOther)
		return
	}
	// QR tetap invoice sudah dibuat saat invoice terbit (payable terkunci).
	http.Redirect(w, r, "/portal/payment-status/"+itoa(int(inv.ID)), http.StatusSeeOther)
}

// handlePortalPaymentStatus GET /portal/payment-status/{id}: status + poster
// QR tetap + tombol sudah bayar (kontrak 15.2 customer/payment_status.html).
func (h *Handler) handlePortalPaymentStatus(w http.ResponseWriter, r *http.Request) {
	c := h.portalCustomer(r)
	inv, err := h.Dom.Invoices.GetByID(r.Context(), pathID(r))
	if err != nil || inv.CustomerID != c.ID {
		h.renderError(w, r, http.StatusNotFound, "Invoice tidak ditemukan")
		return
	}
	var poster *qris.PosterData
	qrPayload := ""
	if inv.QRString.Valid {
		qrPayload = inv.QRString.String
	}
	if qrPayload != "" {
		poster, err = qris.NewPosterData(qrPayload, h.Env.PosterBrand, h.Env.PosterLogo,
			h.Env.PosterShowNMID, h.Env.PosterShowBase, h.Env.PosterShowUnique, h.Env.QrisDynamicPoster,
			inv.BaseAmount, inv.UniqueCode, inv.PayableAmount)
		if err != nil {
			poster = h.posterFallback(qrPayload)
		}
	}
	d := h.basePage(r, "Status Pembayaran")
	d.Data = map[string]any{"Invoice": inv, "Poster": poster}
	h.render(w, r, http.StatusOK, "customer/payment_status.html", d)
}

// handlePortalAccount GET /portal/account: akun persisten dan saldo + riwayat
// alokasi dari audit (kontrak 15.2 customer/account.html).
func (h *Handler) handlePortalAccount(w http.ResponseWriter, r *http.Request) {
	c := h.portalCustomer(r)
	rows, err := h.DB.Read.Query(`SELECT action, metadata_masked, created_at FROM audit_trail
		WHERE entity_type='customer' AND entity_id=? AND action IN
		('customer.balance_credited','customer.balance_debited','invoice.paid')
		ORDER BY created_at DESC LIMIT 20`, c.ID)
	if err != nil {
		h.logError(r, err.Error())
	}
	type Row struct {
		Action   string
		Metadata string
		At       string
	}
	var history []Row
	for rows.Next() {
		var rw Row
		if err := rows.Scan(&rw.Action, &rw.Metadata, &rw.At); err == nil {
			history = append(history, rw)
		}
	}
	rows.Close()
	d := h.basePage(r, "Akun & Saldo")
	d.Data = map[string]any{"Customer": c, "History": history}
	h.render(w, r, http.StatusOK, "customer/account.html", d)
}

// handlePortalQrisUnique GET /portal/qris-unique: QRIS unik dan QR tetap +
// poster + tempo (kontrak 15.2 customer/qris_unique.html).
func (h *Handler) handlePortalQrisUnique(w http.ResponseWriter, r *http.Request) {
	c := h.portalCustomer(r)
	data := map[string]any{"Customer": c}
	if code, err := h.Dom.Reconcile.GetActiveFixedCode(r.Context(), c.ID); err == nil {
		data["FixedCode"] = code
		if h.qrisReady() {
			if payload, err := qris.WithAmount(h.Env.QrisStaticPayload, code.PayableAmount); err == nil {
				poster, perr := qris.NewPosterData(payload, h.Env.PosterBrand, h.Env.PosterLogo,
					h.Env.PosterShowNMID, h.Env.PosterShowBase, h.Env.PosterShowUnique, h.Env.QrisDynamicPoster,
					code.BaseAmount, code.FixedCode, code.PayableAmount)
				if perr != nil {
					poster = h.posterFallback(payload)
				}
				data["Poster"] = poster
				data["QRString"] = payload
			}
		}
	}
	d := h.basePage(r, "QRIS Tetap")
	d.Data = data
	h.render(w, r, http.StatusOK, "customer/qris_unique.html", d)
}

// handlePortalClaimPaid POST /portal/invoice/{id}/claim-paid: "saya sudah
// bayar", claim menunggu verifikasi (kontrak 4.8). Rate limit 5 per jam per
// pelanggan (§16.1). paid_until tidak berubah sebelum admin konfirmasi.
func (h *Handler) handlePortalClaimPaid(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	c := h.portalCustomer(r)
	if !h.rateLimit("claim:customer:"+itoa(int(c.ID)), 5, time.Hour) {
		h.rateLimited(w, time.Hour)
		return
	}
	inv, err := h.Dom.Invoices.GetByID(r.Context(), pathID(r))
	if err != nil || inv.CustomerID != c.ID {
		// Milik pelanggan lain: 404 supaya keberadaan tidak bocor (Bab 13).
		h.renderError(w, r, http.StatusNotFound, "Invoice tidak ditemukan")
		return
	}
	_, err = h.Dom.Reconcile.Claim(r.Context(), c.ID, inv.ID, ClientIPOf(r))
	h.flashRedirect(w, r, "/portal/invoice/"+itoa(int(inv.ID)), err)
}

// claimJSONResponse tidak dipakai handler HTML; tetap disediakan untuk test.
func claimJSONResponse(w http.ResponseWriter, claimID int64) {
	writeJSON(w, http.StatusCreated, `{"claim_id":`+jsonInt(claimID)+`,"status":"pending"}`)
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

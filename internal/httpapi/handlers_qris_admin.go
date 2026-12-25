package httpapi

import (
	"net/http"

)

// handleAdminReconciliation GET /admin/reconciliation: papan rekonsiliasi umum
// (webhook mismatch/unmatched + pembayaran unmatched manual).
func (h *Handler) handleAdminReconciliation(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Read.Query(`SELECT id, provider, merchant_ref, COALESCE(amount,0), status, created_at
		FROM webhook_events WHERE status IN ('mismatch','unmatched') ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		h.logError(r, err.Error())
	}
	type WebhookRow struct {
		ID          int64
		Provider    string
		MerchantRef string
		Amount      int64
		Status      string
		CreatedAt   string
	}
	var hooks []WebhookRow
	for rows.Next() {
		var rw WebhookRow
		var ref string
		if err := rows.Scan(&rw.ID, &rw.Provider, &ref, &rw.Amount, &rw.Status, &rw.CreatedAt); err == nil {
			rw.MerchantRef = ref
			hooks = append(hooks, rw)
		}
	}
	rows.Close()

	unmatched, err := h.Dom.Reconcile.ListUnmatched(r.Context(), 50)
	if err != nil {
		h.logError(r, err.Error())
	}
	invoices, _ := h.Dom.Invoices.List(r.Context(), "unpaid", 50, 0)

	d := h.basePage(r, "Rekonsiliasi")
	d.Data = map[string]any{
		"Webhooks":  hooks,
		"Unmatched": unmatched,
		"Invoices":  invoices,
	}
	h.render(w, r, http.StatusOK, "admin/reconciliation.html", d)
}

// handleAdminReconciliationConfirm POST /admin/reconciliation/confirm:
// konfirmasi manual umum — cocokkan pembayaran unmatched ke invoice
// (nominal wajib persis payable, kontrak §12.5 dan 14.9 SOP langkah 4).
func (h *Handler) handleAdminReconciliationConfirm(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	id := formInt64(r, "unmatched_id")
	invoiceID := formInt64(r, "invoice_id")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	if id <= 0 || invoiceID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Pembayaran dan invoice wajib dipilih")
		return
	}
	_, err := h.Dom.Reconcile.MatchUnmatched(r.Context(), id, invoiceID, adminID, ip)
	h.flashRedirect(w, r, "/admin/reconciliation", err)
}

// handleAdminReconciliationBatch POST /admin/reconciliation/batch: pratinjau
// (mode=preview) dan terapkan (mode=apply) batch unmatched ke invoice.
func (h *Handler) handleAdminReconciliationBatch(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	// Batch sederhana tahap 1: cocokkan semua unmatched ber-nominal sama
	// dengan invoice unpaid ber-payable sama (1 transaksi per pasangan).
	list, err := h.Dom.Reconcile.ListUnmatched(r.Context(), 100)
	if err != nil {
		h.flashRedirect(w, r, "/admin/reconciliation", err)
		return
	}
	mode := r.FormValue("mode")
	okCount, failCount := 0, 0
	var lastErr error
	for _, m := range list {
		invoices, ierr := h.Dom.Invoices.ListUnpaidOldestWithPayable(r.Context(), m.ClaimedAmount, 1)
		if ierr != nil || len(invoices) == 0 {
			failCount++
			continue
		}
		if mode == "apply" {
			if _, err := h.Dom.Reconcile.MatchUnmatched(r.Context(), m.ID, invoices[0].ID, adminID, ip); err != nil {
				failCount++
				lastErr = err
				continue
			}
		}
		okCount++
	}
	if mode == "apply" {
		msg := "Batch selesai: " + itoa(okCount) + " cocok, " + itoa(failCount) + " gagal"
		if lastErr != nil && okCount == 0 {
			h.setFlash(w, "err", lastErr.Error())
		} else {
			h.setFlash(w, "ok", msg)
		}
	} else {
		h.setFlash(w, "ok", "Pratinjau: "+itoa(okCount)+" pasangan dapat dicocokkan, "+itoa(failCount)+" tidak")
	}
	http.Redirect(w, r, "/admin/reconciliation", http.StatusSeeOther)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// handleAdminQrisReconciliation GET /admin/qris-reconciliation: antrean claim
// dan unmatched Modul 8 (kontrak 4.8, SOP 14.9: urut waktu claim tertua).
func (h *Handler) handleAdminQrisReconciliation(w http.ResponseWriter, r *http.Request) {
	claims, err := h.Dom.Reconcile.ListClaims(r.Context(), "pending", 50)
	if err != nil {
		h.logError(r, err.Error())
	}
	confirmed, _ := h.Dom.Reconcile.ListClaims(r.Context(), "confirmed", 20)
	rejected, _ := h.Dom.Reconcile.ListClaims(r.Context(), "rejected", 20)
	unmatched, _ := h.Dom.Reconcile.ListUnmatched(r.Context(), 50)
	d := h.basePage(r, "Rekonsiliasi QRIS")
	d.Data = map[string]any{
		"Claims":    claims,
		"Confirmed": confirmed,
		"Rejected":  rejected,
		"Unmatched": unmatched,
	}
	h.render(w, r, http.StatusOK, "admin/qris_reconciliation.html", d)
}

// handleAdminQrisConfirm POST /admin/qris-reconciliation/{id}/confirm:
// konfirmasi dari riwayat BRImerchant (4.8). Nominal salah wajib ditolak.
func (h *Handler) handleAdminQrisConfirm(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	id := pathID(r)
	verified := formInt64(r, "verified_amount")
	bankRef := r.FormValue("bank_ref_note")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	_, err := h.Dom.Reconcile.ConfirmClaim(r.Context(), id, verified, bankRef, adminID, ip)
	h.flashRedirect(w, r, "/admin/qris-reconciliation", err)
}

// handleAdminQrisReject POST /admin/qris-reconciliation/{id}/reject.
func (h *Handler) handleAdminQrisReject(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	_, err := h.Dom.Reconcile.RejectClaim(r.Context(), pathID(r), r.FormValue("reason"),
		SessionOf(r).UserID, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/qris-reconciliation", err)
}

// handleAdminQrisUnmatched POST /admin/qris-reconciliation/unmatched:
// catat pembayaran tanpa claim (SOP 14.9 langkah 4).
func (h *Handler) handleAdminQrisUnmatched(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	var customerID *int64
	if v := formInt64(r, "customer_id"); v > 0 {
		customerID = &v
	}
	_, err := h.Dom.Reconcile.RecordUnmatched(r.Context(), formInt64(r, "amount"),
		r.FormValue("note"), r.FormValue("bank_ref_note"), customerID,
		SessionOf(r).UserID, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/qris-reconciliation", err)
}

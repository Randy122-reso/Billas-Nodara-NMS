package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
)

// fmtKey tampilan aman nilai any untuk flash.
func fmtKey(v any) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(v)
}

// guardSimulator flag Modul 6 OFF menjawab 403 (kontrak Bab 13).
func (h *Handler) guardSimulator(w http.ResponseWriter) bool {
	if !h.Env.FeatureWebhookSimulator {
		writeJSONError(w, http.StatusForbidden, "forbidden", "Modul Webhook Simulator OFF (FEATURE_WEBHOOK_SIMULATOR=false)")
		return false
	}
	return true
}

// guardAPITester flag Modul 7 OFF menjawab 403.
func (h *Handler) guardAPITester(w http.ResponseWriter) bool {
	if !h.Env.FeatureAPITester {
		writeJSONError(w, http.StatusForbidden, "forbidden", "Modul API Tester OFF (FEATURE_API_TESTER=false)")
		return false
	}
	return true
}

// handleSimulatorPage GET /admin/simulator: form Modul 6 + 20 run (Bab 13).
func (h *Handler) handleSimulatorPage(w http.ResponseWriter, r *http.Request) {
	if !h.guardSimulator(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul Webhook Simulator OFF")
		return
	}
	runs, _ := h.Dom.Simulator.ListRuns(r.Context(), 20)
	d := h.basePage(r, "Webhook Simulator")
	d.Data = map[string]any{"Runs": runs}
	h.render(w, r, http.StatusOK, "admin/simulator.html", d)
}

// handleSimulatorDispatch POST /admin/simulator/webhook: dispatch webhook
// sintetis lewat pipeline yang sama (§4.6), rate limit Bab 16.
func (h *Handler) handleSimulatorDispatch(w http.ResponseWriter, r *http.Request) {
	if !h.guardSimulator(w) {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Form tidak bisa dibaca")
		return
	}
	if !h.rateLimit("simulator:"+ClientIPOf(r), 20, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	targetID, err := strconv.ParseInt(r.FormValue("target_id"), 10, 64)
	if err != nil || targetID <= 0 {
		h.flashRedirect(w, r, "/admin/simulator", &domain.ErrDitolak{Alasan: "target_id tidak valid"})
		return
	}
	var amountOverride *int64
	if v := r.FormValue("amount_override"); v != "" {
		if n, perr := strconv.ParseInt(v, 10, 64); perr == nil && n > 0 {
			amountOverride = &n
		}
	}
	sd := SessionOf(r)
	target := domain.SimTarget{Type: r.FormValue("target_type"), ID: targetID}
	out, derr := h.Dom.Simulator.Dispatch(r.Context(), r.FormValue("provider"), target,
		r.FormValue("event"), r.FormValue("mode"), amountOverride, sessionUserID(sd), ClientIPOf(r))
	if derr != nil {
		h.flashRedirect(w, r, "/admin/simulator", derr)
		return
	}
	h.setFlash(w, "ok", "Dispatch terkirim: "+fmtKey(out["response"]))
	http.Redirect(w, r, "/admin/simulator", http.StatusSeeOther)
}

// handleSimulatorRuns GET /admin/simulator/runs: riwayat masked.
func (h *Handler) handleSimulatorRuns(w http.ResponseWriter, r *http.Request) {
	if !h.guardSimulator(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul Webhook Simulator OFF")
		return
	}
	runs, _ := h.Dom.Simulator.ListRuns(r.Context(), 20)
	d := h.basePage(r, "Riwayat Simulator")
	d.Data = map[string]any{"Runs": runs}
	h.render(w, r, http.StatusOK, "admin/simulator.html", d)
}

// handleAPITesterPage GET /admin/api-tester: form Modul 7 + 20 run.
func (h *Handler) handleAPITesterPage(w http.ResponseWriter, r *http.Request) {
	if !h.guardAPITester(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul API Tester OFF")
		return
	}
	runs, _ := h.Dom.APITester.ListRuns(r.Context(), 20)
	d := h.basePage(r, "Gateway API Tester")
	d.Data = map[string]any{"Runs": runs}
	h.render(w, r, http.StatusOK, "admin/api_tester.html", d)
}

// handleAPITesterSend POST /admin/api-tester/send: kirim request whitelist
// provider (§4.7), rate limit, audit.
func (h *Handler) handleAPITesterSend(w http.ResponseWriter, r *http.Request) {
	if !h.guardAPITester(w) {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Form tidak bisa dibaca")
		return
	}
	if !h.rateLimit("api_tester:"+ClientIPOf(r), 20, time.Minute) {
		h.rateLimited(w, time.Minute)
		return
	}
	sd := SessionOf(r)
	out, err := h.Dom.APITester.Send(r.Context(), r.FormValue("provider"), r.FormValue("method"),
		r.FormValue("path"), r.FormValue("body"), sessionUserID(sd), ClientIPOf(r))
	if err != nil {
		h.flashRedirect(w, r, "/admin/api-tester", err)
		return
	}
	h.setFlash(w, "ok", fmtKey(out["status_code"])+" dalam "+fmtKey(out["duration_ms"])+" ms")
	http.Redirect(w, r, "/admin/api-tester", http.StatusSeeOther)
}

// handleAPITesterRuns GET /admin/api-tester/runs: riwayat masked.
func (h *Handler) handleAPITesterRuns(w http.ResponseWriter, r *http.Request) {
	if !h.guardAPITester(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul API Tester OFF")
		return
	}
	runs, _ := h.Dom.APITester.ListRuns(r.Context(), 20)
	d := h.basePage(r, "Riwayat API Tester")
	d.Data = map[string]any{"Runs": runs}
	h.render(w, r, http.StatusOK, "admin/api_tester.html", d)
}

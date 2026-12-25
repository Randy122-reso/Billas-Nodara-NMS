package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// handleWebhook POST /api/webhook/{provider} (14.5, §12.1-12.2):
// raw body dulu -> batas 256 KiB -> signature constant-time -> parse ->
// idempotency -> dispatch. Signature gagal 401, body besar 413.
func (h *Handler) handleWebhook(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	raw, err := support.ReadRawBody(r, domain.MaxBodyWebhook)
	if err != nil {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "too_large", "Body terlalu besar")
		return
	}
	ev, err := h.Dom.Webhook.Verify(provider, r.Header, raw)
	if err != nil {
		var tolak *domain.ErrDitolak
		if errors.As(err, &tolak) {
			if tolak.Alasan == "invalid_signature" {
				// Signature gagal 401 {"status":"invalid_signature"} (Lampiran A.1).
				writeJSON(w, http.StatusUnauthorized, `{"status":"invalid_signature"}`)
				return
			}
			writeJSONError(w, http.StatusBadRequest, "rejected", tolak.Alasan)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "not_found", "Provider tidak dikenal")
			return
		}
		h.logError(r, err.Error())
		writeJSONError(w, http.StatusInternalServerError, "internal", "Webhook gagal diproses")
		return
	}
	duplicate, err := h.Dom.Webhook.Process(r.Context(), ev, raw)
	if err != nil {
		h.logError(r, err.Error())
		writeJSONError(w, http.StatusInternalServerError, "internal", "Webhook gagal diproses")
		return
	}
	_ = duplicate
	writeJSON(w, http.StatusOK, `{"status":"ok"}`)
}

// handleCronRun POST /internal/cron/run: header X-Cron-Token atau HMAC
// (alur cron Bab 6). Token salah 401 (kontrak Bab 13).
func (h *Handler) handleCronRun(w http.ResponseWriter, r *http.Request) {
	if h.Env.CronEnabled {
		given := r.Header.Get("X-Cron-Token")
		if h.Env.CronToken != "" && !support.ConstantTimeEqualHex(h.Env.CronToken, given) {
			writeJSON(w, http.StatusUnauthorized, `{"status":"invalid_token"}`)
			return
		}
		if h.Env.CronToken == "" {
			writeJSON(w, http.StatusUnauthorized, `{"status":"invalid_token"}`)
			return
		}
	}
	tasks, err := h.Dom.Cron.Run(r.Context(), ClientIPOf(r))
	if err != nil {
		h.logError(r, err.Error())
		writeJSONError(w, http.StatusInternalServerError, "internal", "Cron gagal")
		return
	}
	type taskJSON struct {
		Status  string         `json:"status"`
		Reason  string         `json:"reason,omitempty"`
		Summary map[string]any `json:"summary,omitempty"`
	}
	out := map[string]taskJSON{}
	for name, t := range tasks {
		out[name] = taskJSON{Status: t.Status, Reason: t.Reason, Summary: t.Summary}
	}
	b, _ := jsonMarshal(map[string]any{"status": "ok", "tasks": out})
	writeJSON(w, http.StatusOK, string(b))
}

// WorkerSiklus menjalankan 1 siklus worker retry (dipanggil ticker internal).
func (h *Handler) WorkerSiklus(r *http.Request) {
	if !h.WorkerOn {
		return
	}
	if _, err := h.Dom.Retry.WorkerLoop(r.Context(), 10); err != nil {
		h.logError(r, "worker: "+err.Error())
	}
}

// jsonMarshal helper JSON kecil untuk file ini.
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

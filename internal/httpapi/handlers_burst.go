package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/burst"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// guardBurst memastikan admin + flag kalkulator ON (route Modul 9 menolak
// 403 saat flag OFF — kontrak Bab 13). Menu tetap terpisah.
func (h *Handler) guardBurst(w http.ResponseWriter) bool {
	if !h.Env.FeatureBurstCalc {
		writeJSONError(w, http.StatusForbidden, "forbidden", "Modul BurstCalc OFF")
		return false
	}
	return true
}

// guardBurstApply flag apply OFF menjawab 403 walaupun kalkulator ON.
func (h *Handler) guardBurstApply(w http.ResponseWriter) bool {
	if !h.guardBurst(w) {
		return false
	}
	if !h.Env.FeatureBurstCalcApply {
		writeJSONError(w, http.StatusForbidden, "forbidden",
			"apply BurstCalc OFF (FEATURE_BURSTCALC_APPLY=false)")
		return false
	}
	return true
}

// stepUpPassword verifikasi ulang password admin (§4.9 step-up auth).
// Salah menjawab 401 dan dicatat audit gagal step-up (§14.11).
func (h *Handler) stepUpPassword(w http.ResponseWriter, r *http.Request, userID int64, password string) bool {
	if !h.Env.BurstCalcRequirePassword {
		return true // hanya non-produksi (Validate menolak false di production)
	}
	if password == "" {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Password admin wajib diketik ulang")
		return false
	}
	u, err := h.Dom.Users.GetByID(r.Context(), userID)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Password admin tidak cocok")
		return false
	}
	if !h.Dom.Burst.CheckPassword(u.Username, password) {
		_ = h.Dom.Audit.Write(r.Context(), nil, "admin", userID, domain.ActAdminLogin,
			"user", userID, `{"stepup":"burst_apply","hasil":"gagal"}`, ClientIPOf(r))
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Password admin tidak cocok")
		return false
	}
	return true
}

// burstErrToHTTP memetakan error terkontrak §14.11 ke status code.
func (h *Handler) burstErrToHTTP(w http.ResponseWriter, err error) {
	var tolak *domain.ErrDitolak
	if errors.As(err, &tolak) {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", tolak.Alasan)
		return
	}
	var konflik *domain.BurstConflict
	if errors.As(err, &konflik) {
		b, _ := json.Marshal(map[string]any{"error": "conflict", "message": konflik.Alasan, "diff": konflik.Diff})
		writeJSON(w, http.StatusConflict, string(b))
		return
	}
	var unreach *domain.BurstUnreachable
	if errors.As(err, &unreach) {
		writeJSONError(w, http.StatusBadGateway, "router_unreachable", unreach.Alasan)
		return
	}
	var unver *domain.BurstUnverified
	if errors.As(err, &unver) {
		status := http.StatusBadGateway
		if unver.Timeout {
			status = http.StatusGatewayTimeout
		}
		writeJSONError(w, status, "unverified", unver.Alasan)
		return
	}
	writeJSONError(w, http.StatusInternalServerError, "internal", "Operasi BurstCalc gagal")
}

// handleBurstPage GET /admin/burst (Bab 13): kalkulator, preset, snippet,
// target, journal ringkas. Journal biasa tidak dibuat tiap ketikan (§4.9).
func (h *Handler) handleBurstPage(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul BurstCalc OFF")
		return
	}
	presets, err := h.Dom.Burst.ListPresets(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	var journal []map[string]any
	if j, err := h.Dom.Burst.ListJournal(r.Context(), "", 20); err == nil {
		journal = j
	}
	// Konteks paket opsional: /admin/burst?package_id=3
	var pkg *domain.Package
	if pid, perr := strconv.ParseInt(r.URL.Query().Get("package_id"), 10, 64); perr == nil && pid > 0 {
		if p, err := h.Dom.Packages.GetByID(r.Context(), pid); err == nil {
			pkg = p
		}
	}
	d := h.basePage(r, "BurstCalc")
	d.PageScript = "burst.js"
	d.Data = map[string]any{
		"Presets":        presets,
		"Journal":        journal,
		"Package":        pkg,
		"ApplyOn":        h.Env.FeatureBurstCalcApply,
		"RequirePass":    h.Env.BurstCalcRequirePassword,
		"BuiltinExample": "5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k",
	}
	h.render(w, r, http.StatusOK, "admin/burst.html", d)
}

// handleBurstCalc POST /admin/burst/calc (Lampiran A): hitung CalcResult JSON,
// tanpa menulis database. Salinan hitung biasa tidak masuk journal.
func (h *Handler) handleBurstCalc(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	raw, err := readBodyLimited(w, r, 64*1024)
	if err != nil {
		return
	}
	var in burst.CalcInput
	if err := json.Unmarshal(raw, &in); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "Input JSON tidak valid")
		return
	}
	res, err := burst.Calc(in)
	if err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
		return
	}
	b, _ := json.Marshal(res)
	writeJSON(w, http.StatusOK, string(b))
}

// handleBurstPresets GET/POST /admin/burst/presets.
func (h *Handler) handleBurstPresets(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	if r.Method == http.MethodGet {
		presets, err := h.Dom.Burst.ListPresets(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal", "Gagal membaca preset")
			return
		}
		b, _ := json.Marshal(map[string]any{"presets": presets})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	// POST simpan preset pengguna.
	raw, err := readBodyLimited(w, r, 64*1024)
	if err != nil {
		return
	}
	var in burst.CalcInput
	if err := json.Unmarshal(raw, &in); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "Input JSON tidak valid")
		return
	}
	sd := SessionOf(r)
	id, err := h.Dom.Burst.SaveUserPreset(r.Context(), in, sessionUserID(sd), ClientIPOf(r))
	if err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	b, _ := json.Marshal(map[string]any{"id": id})
	writeJSON(w, http.StatusCreated, string(b))
}

// handleBurstPresetDelete POST /admin/burst/presets/{id}/delete.
func (h *Handler) handleBurstPresetDelete(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID preset tidak valid")
		return
	}
	sd := SessionOf(r)
	if err := h.Dom.Burst.DeleteUserPreset(r.Context(), id, sessionUserID(sd), ClientIPOf(r)); err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	writeJSON(w, http.StatusOK, `{"status":"ok"}`)
}

// handleBurstTargets GET /admin/burst/targets (Lampiran A):
// {"targets":[{"routeros_id","name","dynamic","disabled","fields","raw"}]}
func (h *Handler) handleBurstTargets(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	routerID, err := strconv.ParseInt(r.URL.Query().Get("router_id"), 10, 64)
	if err != nil || routerID <= 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "router_id wajib")
		return
	}
	kind := r.URL.Query().Get("kind")
	rows, err := h.Dom.Burst.ListTargets(r.Context(), routerID, kind)
	if err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	type tgt struct {
		RouterOSID string            `json:"routeros_id"`
		Name       string            `json:"name"`
		Dynamic    bool              `json:"dynamic"`
		Disabled   bool              `json:"disabled"`
		Fields     map[string]any    `json:"fields"`
		Raw        map[string]string `json:"raw"`
	}
	var out []tgt
	for _, row := range rows {
		t := tgt{RouterOSID: row[".id"], Name: row["name"], Raw: row}
		if kind == "queue" {
			t.Dynamic = row["dynamic"] == "true"
		}
		t.Disabled = row["disabled"] == "true"
		t.Fields = map[string]any{}
		if kind == "queue" {
			t.Fields["max-limit"] = row["max-limit"]
			t.Fields["burst-limit"] = row["burst-limit"]
			t.Fields["burst-threshold"] = row["burst-threshold"]
			t.Fields["burst-time"] = row["burst-time"]
			t.Fields["limit-at"] = row["limit-at"]
			t.Fields["priority"] = row["priority"]
		} else {
			t.Fields["rate-limit"] = row["rate-limit"]
		}
		out = append(out, t)
	}
	b, _ := json.Marshal(map[string]any{"targets": out})
	writeJSON(w, http.StatusOK, string(b))
}

// handleBurstApply POST /admin/burst/apply (Lampiran A). Rate limit Bab 16.
func (h *Handler) handleBurstApply(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurstApply(w) {
		return
	}
	if !h.rateLimit("burst_apply:"+ClientIPOf(r), 10, time.Hour) {
		h.rateLimited(w, time.Hour)
		return
	}
	raw, err := readBodyLimited(w, r, 64*1024)
	if err != nil {
		return
	}
	var req domain.BurstApplyRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "Input JSON tidak valid")
		return
	}
	sd := SessionOf(r)
	uid := sessionUserID(sd)
	if !h.stepUpPassword(w, r, uid, req.AdminPassword) {
		return
	}
	if req.ClientRequestID == "" {
		req.ClientRequestID = supportRandomKey() // dibuat server saat form dirender
	}
	ingress := string(IngressOf(r))
	resp, err := h.Dom.Burst.Apply(r.Context(), req, uid, ClientIPOf(r), ingress)
	if err != nil {
		// Journal tetap tercatat di domain; respons error terkontrak.
		h.burstErrToHTTP(w, err)
		return
	}
	b, _ := json.Marshal(resp)
	writeJSON(w, http.StatusOK, string(b))
}

// handleBurstRestore POST /admin/burst/restore/{id}.
func (h *Handler) handleBurstRestore(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurstApply(w) {
		return
	}
	if !h.rateLimit("burst_restore:"+ClientIPOf(r), 10, time.Hour) {
		h.rateLimited(w, time.Hour)
		return
	}
	jid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID journal tidak valid")
		return
	}
	raw, err := readBodyLimited(w, r, 32*1024)
	if err != nil {
		return
	}
	var req struct {
		ClientRequestID string `json:"client_request_id"`
		ConfirmName     string `json:"confirm_target_name"`
		AdminPassword   string `json:"admin_password"`
	}
	_ = json.Unmarshal(raw, &req)
	sd := SessionOf(r)
	if !h.stepUpPassword(w, r, sessionUserID(sd), req.AdminPassword) {
		return
	}
	if req.ClientRequestID == "" {
		req.ClientRequestID = supportRandomKey()
	}
	ingress := string(IngressOf(r))
	resp, err := h.Dom.Burst.Restore(r.Context(), jid, req.ClientRequestID, req.ConfirmName,
		sessionUserID(sd), ClientIPOf(r), ingress)
	if err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	b, _ := json.Marshal(resp)
	writeJSON(w, http.StatusOK, string(b))
}

// handleBurstJournal GET /admin/burst/journal: halaman lengkap + JSON filter.
func (h *Handler) handleBurstJournal(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		h.renderError(w, r, http.StatusForbidden, "Modul BurstCalc OFF")
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "calc" && kind != "apply" && kind != "restore" {
		kind = ""
	}
	rows, err := h.Dom.Burst.ListJournal(r.Context(), kind, 100)
	if err != nil {
		h.logError(r, err.Error())
	}
	if wantsJSON(r) {
		b, _ := json.Marshal(map[string]any{"journal": rows})
		writeJSON(w, http.StatusOK, string(b))
		return
	}
	d := h.basePage(r, "Journal BurstCalc")
	d.PageScript = "burst.js"
	d.Data = map[string]any{"Journal": rows, "Kind": kind, "ApplyOn": h.Env.FeatureBurstCalcApply}
	h.render(w, r, http.StatusOK, "admin/burst_journal.html", d)
}

// handleBurstSnippetDownload POST /admin/burst/snippet/download: unduh snippet
// terpilih sebagai .rsc atau .txt (server-side, alur tidak tergantung clipboard).
func (h *Handler) handleBurstSnippetDownload(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Form tidak bisa dibaca")
		return
	}
	in := burst.CalcInput{
		SnippetName:  r.FormValue("snippet_name"),
		ServiceType:  r.FormValue("service_type"),
		Upload:       burst.DirectionInput{MaxKbps: atoiOr(r.FormValue("upload_max_kbps"), 0), BurstRatioPct: atoiOr(r.FormValue("upload_burst_ratio_pct"), 0)},
		Download:     burst.DirectionInput{MaxKbps: atoiOr(r.FormValue("download_max_kbps"), 0), BurstRatioPct: atoiOr(r.FormValue("download_burst_ratio_pct"), 0)},
		ThresholdPct: atoiOr(r.FormValue("threshold_pct"), 0),
		LimitAtPct:   atoiOr(r.FormValue("limit_at_pct"), 0),
		BurstTimeSec: atoiOr(r.FormValue("burst_time_sec"), 0),
		Priority:     atoiOr(r.FormValue("priority"), 0),
		Username:     r.FormValue("username"),
		TargetIPv4:   r.FormValue("target_ipv4"),
		QueueTarget:  r.FormValue("queue_target"),
		MACAddress:   r.FormValue("mac_address"),
		DHCPServer:   r.FormValue("dhcp_server"),
	}
	res, err := burst.Calc(in)
	if err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
		return
	}
	kind := r.FormValue("snippet_kind")
	var content, filename string
	switch kind {
	case "rate_limit":
		content = res.Snippets.RateLimit
		filename = res.Input.SnippetName + "-rate-limit.txt"
	case "ppp_profile":
		content = res.Snippets.PPPProfile
		filename = res.Input.SnippetName + "-ppp.rsc"
	case "hotspot_profile":
		content = res.Snippets.HotspotProfile
		filename = res.Input.SnippetName + "-hotspot.rsc"
	case "simple_queue":
		content = res.Snippets.SimpleQueue
		filename = res.Input.SnippetName + "-queue.rsc"
	case "radius":
		content = res.Snippets.Radius
		filename = res.Input.SnippetName + "-radius.txt"
	case "ppp_static_ip":
		content = res.Snippets.PPPStaticIP
		filename = res.Input.SnippetName + "-ppp-static.rsc"
	case "dhcp_static_lease":
		content = res.Snippets.DHCPStaticLease
		filename = res.Input.SnippetName + "-dhcp.rsc"
	default:
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "Jenis snippet tidak dikenal")
		return
	}
	if content == "" {
		writeJSONError(w, http.StatusUnprocessableEntity, "incomplete",
			"Snippet kekurangan field: "+strings.Join(res.Snippets.MissingFields, ", "))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(content))
}

// handlePackageBurstSave POST /admin/packages/{id}/burst: simpan hasil hitung
// ke kolom rate paket (tidak mengubah router, §4.9).
func (h *Handler) handlePackageBurstSave(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID paket tidak valid")
		return
	}
	raw, err := readBodyLimited(w, r, 64*1024)
	if err != nil {
		return
	}
	var body struct {
		Input    burst.CalcInput `json:"input"`
		ResultID string          `json:"result_id"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "Input JSON tidak valid")
		return
	}
	sd := SessionOf(r)
	res, err := h.Dom.Burst.SavePackageRate(r.Context(), pid, body.Input, body.ResultID,
		sessionUserID(sd), ClientIPOf(r))
	if err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	b, _ := json.Marshal(map[string]any{"rate_limit": res.RateLimit, "result_id": res.ResultID})
	writeJSON(w, http.StatusOK, string(b))
}

// handlePackageBurstCheck GET /admin/packages/{id}/burst/check: cek drift,
// hasil hanya badge (§4.9), tidak pernah memperbaiki diam-diam.
func (h *Handler) handlePackageBurstCheck(w http.ResponseWriter, r *http.Request) {
	if !h.guardBurst(w) {
		return
	}
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "ID paket tidak valid")
		return
	}
	routerID, err := strconv.ParseInt(r.URL.Query().Get("router_id"), 10, 64)
	if err != nil || routerID <= 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, "invalid", "router_id wajib")
		return
	}
	res, err := h.Dom.Burst.CheckDrift(r.Context(), pid, routerID)
	if err != nil {
		h.burstErrToHTTP(w, err)
		return
	}
	b, _ := json.Marshal(res)
	writeJSON(w, http.StatusOK, string(b))
}

// --- helper kecil handler ---

func readBodyLimited(w http.ResponseWriter, r *http.Request, max int64) ([]byte, error) {
	raw, err := support.ReadRawBody(r, max)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Body tidak bisa dibaca")
		return nil, err
	}
	return raw, nil
}

func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") ||
		r.URL.Query().Get("format") == "json"
}

func sessionUserID(sd *session.Data) int64 {
	if sd == nil {
		return 0
	}
	return sd.UserID
}

func supportRandomKey() string {
	k, err := support.RandomHex(16)
	if err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return k
}

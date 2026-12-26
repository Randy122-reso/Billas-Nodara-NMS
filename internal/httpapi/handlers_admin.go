package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// handleAdminLoginForm GET /admin/login.
func (h *Handler) handleAdminLoginForm(w http.ResponseWriter, r *http.Request) {
	if sd := SessionOf(r); sd != nil && sd.UserType == "admin" {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
		return
	}
	d := h.basePage(r, "Login Admin")
	h.render(w, r, http.StatusOK, "admin/login.html", d)
}

// handleAdminLogin POST /admin/login: rate limit 5 per 15 menit per
// IP + username (§16.1), pesan gagal umum, audit admin.login.
func (h *Handler) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	bucket := "admin_login:" + ClientIPOf(r) + ":" + username
	if !h.rateLimit(bucket, 5, 15*time.Minute) {
		h.rateLimited(w, 15*time.Minute)
		return
	}
	u, err := h.Dom.Users.Authenticate(r.Context(), username, password)
	if err != nil {
		// Pesan umum yang sama untuk username salah dan password salah (Bab 16).
		h.setFlash(w, "err", "Username atau password salah")
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}
	ing := IngressOf(r)
	ip := ClientIPOf(r)
	// UserType session = role user (admin/operator/viewer). Sebelumnya hardcode
	// "admin" membuat operator/viewer lolos guard billing (bug role Bab 13).
	token, _, _, err := h.Sessions.Create(r.Context(), u.Role, u.ID, string(ing), ip, r.UserAgent(), h.sessionTTL(ing))
	if err != nil {
		h.logError(r, err.Error())
		h.setFlash(w, "err", "Login gagal, coba lagi")
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}
	// Rotate token dan CSRF setelah login (kontrak Bab 16) terpenuhi:
	// session baru dibuat di sini dengan token acak baru.
	http.SetCookie(w, h.sessionCookie(r, token, ing))
	_ = h.Dom.Audit.Write(r.Context(), nil, "admin", u.ID, domain.ActAdminLogin, "user", u.ID, "", ip)
	// Login sukses menghapus bucket login username itu (§16.1).
	_, _ = h.DB.Write.Exec(`DELETE FROM rate_limits WHERE bucket_key=?`, bucket)
	http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
}

// sessionCookie membangun cookie sesuai ingress (Bab 16):
// billas_session Secure di HTTPS publik/Tailscale; billas_session_zt
// tanpa Secure di HTTP privat ZeroTier. Keduanya HttpOnly SameSite=Lax Path=/.
func (h *Handler) sessionCookie(r *http.Request, token string, ing Ingress) *http.Cookie {
	ck := &http.Cookie{
		Name:     session.CookieName(string(ing)),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if ing != IngressZeroTier && isSecureRequest(r) {
		ck.Secure = true
	}
	return ck
}

// handleAdminLogout POST /admin/logout (CSRF): hapus session + audit.
func (h *Handler) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	sd := SessionOf(r)
	if sd != nil {
		if ck, err := r.Cookie(session.CookieName(string(IngressOf(r)))); err == nil {
			_ = h.Sessions.Delete(r.Context(), ck.Value)
		}
		_ = h.Dom.Audit.Write(r.Context(), nil, sd.UserType, sd.UserID, domain.ActAdminLogout, "user", sd.UserID, "", ClientIPOf(r))
	}
	http.SetCookie(w, &http.Cookie{Name: session.CookieName(string(IngressOf(r))), Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// handleAdminDashboard GET /admin/dashboard: angka §12.8, peringatan payload
// QRIS, retry gagal, label ZeroTier test (kontrak 15.2).
func (h *Handler) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	dash, err := h.Dom.Analytics.GetDashboard(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	ready := h.qrisReady()
	data := map[string]any{
		"Dash":      dash,
		"QrisReady": ready,
		"QrisWarn":  !ready,
	}
	d := h.basePage(r, "Dashboard")
	d.Data = data
	h.render(w, r, http.StatusOK, "admin/dashboard.html", d)
}

// handleAdminCustomers GET/POST /admin/customers: CRUD customer dengan 1
// endpoint + field action (kontrak Bab 13). Action: create, update, stop,
// set_portal_password. Tidak ada hard delete.
func (h *Handler) handleAdminCustomers(w http.ResponseWriter, r *http.Request) {
	q := r.FormValue("q")
	status := r.FormValue("status")
	page := int(formInt64(r, "page"))
	if page < 1 {
		page = 1
	}
	const perPage = 25
	var list []domain.Customer
	var err error
	if q != "" {
		list, err = h.Dom.Customers.Search(r.Context(), q, perPage, (page-1)*perPage)
	} else {
		list, err = h.Dom.Customers.List(r.Context(), status, perPage, (page-1)*perPage)
	}
	if err != nil {
		h.logError(r, err.Error())
	}
	pkgs, _ := h.Dom.Packages.ListAll(r.Context())
	d := h.basePage(r, "Pelanggan")
	d.Data = map[string]any{
		"Customers": list, "Packages": pkgs, "Q": q, "Status": status,
		"Page": page, "PerPage": perPage,
	}
	h.render(w, r, http.StatusOK, "admin/customers.html", d)
}

func (h *Handler) handleAdminCustomersPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	action := r.FormValue("action")
	ip := ClientIPOf(r)
	adminID := SessionOf(r).UserID

	var pkgID, routerID, anchor *int64
	if v := formInt64(r, "package_id"); v > 0 {
		pkgID = &v
	}
	if v := formInt64(r, "router_id"); v > 0 {
		routerID = &v
	}
	if v := formInt64(r, "billing_anchor_day"); v > 0 {
		anchor = &v
	}
	form := domain.CustomerForm{
		CustomerCode:  r.FormValue("customer_code"),
		FullName:      r.FormValue("full_name"),
		Phone:         r.FormValue("phone"),
		Email:         r.FormValue("email"),
		Address:       r.FormValue("address"),
		PppoeUsername: r.FormValue("pppoe_username"),
		PackageID:     pkgID,
		RouterID:      routerID,
		AnchorDay:     anchor,
		Notes:         r.FormValue("notes"),
	}
	var err error
	switch action {
	case "create":
		_, err = h.Dom.Customers.Create(r.Context(), form, adminID, ip)
	case "update":
		id := formInt64(r, "id")
		err = h.Dom.Customers.Update(r.Context(), id, form, adminID, ip)
	case "stop":
		err = h.Dom.Customers.Stop(r.Context(), formInt64(r, "id"), adminID, ip)
	case "set_portal_password":
		err = h.Dom.Customers.SetPortalPassword(r.Context(), formInt64(r, "id"), r.FormValue("portal_password"), adminID, ip)
	default:
		// Action tidak dikenal menjawab 400 (kontrak Bab 13).
		writeJSONError(w, http.StatusBadRequest, "bad_action", "Action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/customers", err)
}

// handleAdminAssignFixedCode POST /admin/customers/{id}/qris-fixed-code:
// assign atau regenerate kode tetap Modul 8 (kontrak 12.6).
func (h *Handler) handleAdminAssignFixedCode(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	id := pathID(r)
	requested := formInt64(r, "fixed_code")
	regenerate := r.FormValue("regenerate") == "1"
	plan, err := h.Dom.Reconcile.AssignFixedCode(r.Context(), id, requested, regenerate, SessionOf(r).UserID, ClientIPOf(r), false)
	if err != nil {
		h.setFlash(w, "err", err.Error())
		http.Redirect(w, r, "/admin/customers", http.StatusSeeOther)
		return
	}
	h.setFlash(w, "ok", "Kode tetap "+strconv.FormatInt(plan.FixedCode, 10)+" aktif, payable "+
		support.Rupiah(plan.Payable))
	http.Redirect(w, r, "/admin/customers", http.StatusSeeOther)
}

// handleAdminQrisUnique POST /admin/customers/{id}/qris-unique (Modul 4):
// QRIS unik provider butuh integrasi gateway tahap 2.
func (h *Handler) handleAdminQrisUnique(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusNotImplemented, "not_yet",
		"QRIS unik provider dikerjakan bersama integrasi gateway tahap berikutnya")
}

// handleAdminQrisUniqueDeactivate menonaktifkan QRIS unik.
func (h *Handler) handleAdminQrisUniqueDeactivate(w http.ResponseWriter, r *http.Request) {
	err := h.Dom.PaymentAccts.DeactivateQrisUnique(r.Context(), pathID(r), SessionOf(r).UserID, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/customers", err)
}

// handleAdminPaymentAccount POST /admin/customers/{id}/payment-account:
// akun persisten (Modul 2) butuh integrasi provider tahap 2.
func (h *Handler) handleAdminPaymentAccount(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusNotImplemented, "not_yet",
		"Akun pembayaran persisten dikerjakan bersama integrasi gateway tahap berikutnya")
}

// handleAdminPackages GET/POST /admin/packages.
func (h *Handler) handleAdminPackages(w http.ResponseWriter, r *http.Request) {
	list, err := h.Dom.Packages.ListAll(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Paket")
	d.Data = map[string]any{"Packages": list}
	h.render(w, r, http.StatusOK, "admin/packages.html", d)
}

func (h *Handler) handleAdminPackagesPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	action := r.FormValue("action")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)

	var duration, months *int64
	if v := formInt64(r, "duration_days"); v > 0 {
		duration = &v
	}
	if v := formInt64(r, "billing_period_months"); v > 0 {
		months = &v
	}
	form := domain.PackageForm{
		Code:               r.FormValue("code"),
		Name:               r.FormValue("name"),
		ServiceType:        r.FormValue("service_type"),
		PriceIDR:           formInt64(r, "price_idr"),
		DurationDays:       duration,
		BillingPeriodMonth: months,
		ProfileName:        r.FormValue("profile_name"),
		RateLimit:          r.FormValue("rate_limit"),
		AvailableOnCaptive: r.FormValue("available_on_captive") == "1",
		SortOrder:          formInt64(r, "sort_order"),
		Description:        r.FormValue("description"),
	}
	var err error
	switch action {
	case "create":
		_, err = h.Dom.Packages.Create(r.Context(), form, adminID, ip)
	case "update":
		err = h.Dom.Packages.Update(r.Context(), formInt64(r, "id"), form, adminID, ip)
	case "deactivate":
		err = h.Dom.Packages.Deactivate(r.Context(), formInt64(r, "id"), adminID, ip)
	default:
		writeJSONError(w, http.StatusBadRequest, "bad_action", "Action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/packages", err)
}

// handleAdminRouters GET/POST /admin/routers: password API dan password
// backup tidak pernah ditampilkan kembali (kontrak 15.2).
func (h *Handler) handleAdminRouters(w http.ResponseWriter, r *http.Request) {
	list, err := h.Dom.Routers.List(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Router")
	d.Data = map[string]any{"Routers": list}
	h.render(w, r, http.StatusOK, "admin/routers.html", d)
}

func (h *Handler) handleAdminRoutersPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	action := r.FormValue("action")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	var err error
	switch action {
	case "create":
		_, err = h.Dom.Routers.Create(r.Context(), r.FormValue("name"), r.FormValue("host"),
			formInt64(r, "api_port"), r.FormValue("api_username"), r.FormValue("api_password"),
			r.FormValue("use_tls") == "1", r.FormValue("is_default") == "1", adminID, ip)
	case "update":
		err = h.Dom.Routers.Update(r.Context(), formInt64(r, "id"), r.FormValue("name"), r.FormValue("host"),
			formInt64(r, "api_port"), r.FormValue("api_username"), r.FormValue("api_password"),
			r.FormValue("use_tls") == "1", r.FormValue("is_active") == "1", adminID, ip)
	default:
		writeJSONError(w, http.StatusBadRequest, "bad_action", "Action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/routers", err)
}

// handleAdminInvoices GET/POST /admin/invoices: daftar, buat manual,
// batalkan, mark_paid (kontrak Bab 13).
func (h *Handler) handleAdminInvoices(w http.ResponseWriter, r *http.Request) {
	status := r.FormValue("status")
	list, err := h.Dom.Invoices.List(r.Context(), status, 50, 0)
	if err != nil {
		h.logError(r, err.Error())
	}
	customers, _ := h.Dom.Customers.List(r.Context(), "", 200, 0)
	d := h.basePage(r, "Invoice")
	d.Data = map[string]any{"Invoices": list, "Status": status, "Customers": customers}
	h.render(w, r, http.StatusOK, "admin/invoices.html", d)
}

func (h *Handler) handleAdminInvoicesPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	action := r.FormValue("action")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	var err error
	switch action {
	case "create":
		custID := formInt64(r, "customer_id")
		c, cerr := h.Dom.Customers.GetByID(r.Context(), custID)
		if cerr != nil {
			err = cerr
			break
		}
		if !c.PackageID.Valid {
			err = &domain.ErrDitolak{Alasan: "pelanggan belum punya paket"}
			break
		}
		pkg, perr := h.Dom.Packages.GetByID(r.Context(), c.PackageID.Int64)
		if perr != nil {
			err = perr
			break
		}
		start, end := h.Dom.Invoices.NextPeriod(r.Context(), c)
		_, err = h.Dom.Invoices.Create(r.Context(), custID, pkg.PriceIDR, start, end, start, "manual", "admin", adminID, ip)
	case "cancel":
		err = h.Dom.Invoices.Cancel(r.Context(), formInt64(r, "id"), adminID, ip)
	case "mark_paid":
		err = h.Dom.Invoices.MarkPaid(r.Context(), nil, formInt64(r, "id"), formInt64(r, "paid_amount"),
			"manual", r.FormValue("payment_ref"), "admin", adminID, ip)
	default:
		writeJSONError(w, http.StatusBadRequest, "bad_action", "Action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/invoices", err)
}

// handleAdminVouchers GET /admin/vouchers filter source + POST revoke.
func (h *Handler) handleAdminVouchers(w http.ResponseWriter, r *http.Request) {
	source := r.FormValue("source")
	list, err := h.Dom.Vouchers.List(r.Context(), source, 50, 0)
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Voucher")
	d.Data = map[string]any{"Vouchers": list, "Source": source}
	h.render(w, r, http.StatusOK, "admin/vouchers.html", d)
}

func (h *Handler) handleAdminVoucherRevoke(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	err := h.Dom.Vouchers.Revoke(r.Context(), pathID(r), SessionOf(r).UserID, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/vouchers", err)
}

// handleAdminAnalytics GET /admin/analytics (§12.8).
func (h *Handler) handleAdminAnalytics(w http.ResponseWriter, r *http.Request) {
	dash, err := h.Dom.Analytics.GetDashboard(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Analitik")
	d.Data = map[string]any{
		"Dash": dash,
		"From": support.TimeDay(support.HariIni().AddDate(0, 0, -29)).Format(),
		"To":   support.HariIniStr(),
	}
	h.render(w, r, http.StatusOK, "admin/analytics.html", d)
}

// handleAdminAnalyticsCSV GET /admin/analytics/export.csv?from&to (§12.8).
func (h *Handler) handleAdminAnalyticsCSV(w http.ResponseWriter, r *http.Request) {
	from := r.FormValue("from")
	to := r.FormValue("to")
	if from == "" || to == "" {
		from = support.TimeDay(support.HariIni().AddDate(0, 0, -29)).Format()
		to = support.HariIniStr()
	}
	csv, err := h.Dom.Analytics.ExportCSV(r.Context(), from, to)
	if err != nil {
		h.logError(r, err.Error())
		writeJSONError(w, http.StatusInternalServerError, "internal", "Export gagal")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=analitik-"+from+"_"+to+".csv")
	_, _ = w.Write(csv)
}

// handleAdminSettings GET/POST /admin/settings: toggle fitur, status payload
// ter-mask (kontrak 15.2 admin/settings.html).
func (h *Handler) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	all, err := h.Dom.Settings.All(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	// Payload QRIS hanya status ter-mask dari env, tidak pernah nilainya.
	nmidMasked := "-"
	payloadStatus := "tidak diisi"
	if h.qrisReady() {
		payloadStatus = "terisi dan CRC valid"
		if list, err := qris.ParseTLV(h.Env.QrisStaticPayload); err == nil {
			nmidMasked = qris.MaskNMID(qris.DecodeNMID(list))
		}
	}
	d := h.basePage(r, "Pengaturan")
	d.Data = map[string]any{
		"Settings":       all,
		"QrisStatus":     payloadStatus,
		"QrisNMIDMasked": nmidMasked,
	}
	h.render(w, r, http.StatusOK, "admin/settings.html", d)
}

func (h *Handler) handleAdminSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	allowed := []string{
		"features.persistent_account", "features.pppoe_qris_unique", "features.wifi_captive_portal",
		"features.qris_dynamic_poster", "features.qris_notification_listener",
		"qris.fixed_code_enabled", "qris.claim_enabled",
		"site.brand_name", "site.wifi_brand_name",
	}
	for _, key := range allowed {
		if r.FormValue("key") == key {
			v := r.FormValue("value")
			if isBoolKey(key) {
				v = boolStr(r.FormValue("value") == "true" || r.FormValue("value") == "1")
			}
			err := h.Dom.Settings.Set(r.Context(), nil, key, v, adminID, ip)
			h.flashRedirect(w, r, "/admin/settings", err)
			return
		}
	}
	writeJSONError(w, http.StatusBadRequest, "bad_key", "Key settings tidak dikenal")
}

func isBoolKey(key string) bool {
	return strings.HasPrefix(key, "features.") || strings.HasPrefix(key, "qris.")
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// handleAdminTestGateway POST /admin/test-gateway: status konfigurasi tiap
// provider (tahap 1 tanpa panggilan API; create transaksi tahap 2).
func (h *Handler) handleAdminTestGateway(w http.ResponseWriter, r *http.Request) {
	writeJSONAny(w, http.StatusOK, map[string]string{
		"tripay":      cfgOrNot(h.Env.TripayPrivateKey != ""),
		"midtrans":    cfgOrNot(h.Env.MidtransServerKey != ""),
		"xendit":      cfgOrNot(h.Env.XenditWebhookToken != ""),
		"duitku":      cfgOrNot(h.Env.DuitkuAPIKey != ""),
		"qris_static": cfgOrNot(h.qrisReady()),
	})
}

// handleAdminUsers GET/POST /admin/users (3 route manajemen user Bab 13).
func (h *Handler) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	list, err := h.Dom.Users.List(r.Context())
	if err != nil {
		h.logError(r, err.Error())
	}
	d := h.basePage(r, "Pengguna")
	d.Data = map[string]any{"Users": list}
	h.render(w, r, http.StatusOK, "admin/users.html", d)
}

func (h *Handler) handleAdminUsersPost(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	action := r.FormValue("action")
	adminID := SessionOf(r).UserID
	ip := ClientIPOf(r)
	var err error
	switch action {
	case "create":
		_, err = h.Dom.Users.Create(r.Context(), r.FormValue("username"), r.FormValue("display_name"),
			r.FormValue("role"), r.FormValue("password"), adminID, ip)
	case "update_role":
		err = h.Dom.Users.SetRole(r.Context(), formInt64(r, "id"), r.FormValue("role"), adminID, ip)
	case "deactivate":
		err = h.Dom.Users.Deactivate(r.Context(), formInt64(r, "id"), adminID, ip)
	default:
		writeJSONError(w, http.StatusBadRequest, "bad_action", "Action tidak dikenal")
		return
	}
	h.flashRedirect(w, r, "/admin/users", err)
}

func (h *Handler) handleAdminUserPassword(w http.ResponseWriter, r *http.Request) {
	if err := h.parseForm(w, r); err != nil {
		return
	}
	err := h.Dom.Users.ResetPassword(r.Context(), pathID(r), r.FormValue("password"), SessionOf(r).UserID, ClientIPOf(r))
	h.flashRedirect(w, r, "/admin/users", err)
}

// pathID membaca {id} dari path.
func pathID(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

package httpapi

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

// Handler menyimpan semua dependensi lapisan HTTP.
type Handler struct {
	DB       *store.DB
	Env      *config.Env
	Dom      *domain.Service
	Sessions *session.Store
	Render   *web.Renderer
	WorkerOn bool
	logger   *log.Logger
}

// NewHandler menyusun Handler.
func NewHandler(db *store.DB, env *config.Env, dom *domain.Service, sess *session.Store, render *web.Renderer, workerOn bool) *Handler {
	return &Handler{
		DB: db, Env: env, Dom: dom, Sessions: sess, Render: render,
		WorkerOn: workerOn,
		logger:   log.New(os.Stdout, "[billas] ", log.LstdFlags|log.LUTC),
	}
}

// logError mencatat error dengan request ID; detail hanya ke log (Bab 16).
func (h *Handler) logError(r *http.Request, msg string) {
	h.logger.Printf("request_id=%s ip=%s path=%s: %s", RequestID(r), ClientIPOf(r), r.URL.Path, msg)
}

// sessionTTL mengembalikan TTL session sesuai ingress (kontrak Bab 16:
// publik 24 jam, ZeroTier maksimum 8 jam).
func (h *Handler) sessionTTL(ing Ingress) time.Duration {
	if ing == IngressZeroTier {
		return 8 * time.Hour
	}
	return 24 * time.Hour
}

// Routes menyusun mux lengkap 127 method-route (Bab 13): route billing dan
// portal, 12 route Modul 9, 6 route Modul 6/7, 3 route manajemen user, dan
// 51 route Modul 11 dengan role admin/operator/viewer.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	// Static asset dari embed: hanya folder static yang terekspos
	// (akses langsung ke template/config/database wajib 404 — Bab 13).
	static := web.FileServerFS(web.StaticFS) // sub "static" dari embed
	mux.Handle("GET /css/", static)
	mux.Handle("GET /js/", static)
	mux.Handle("GET /assets/", static)
	mux.Handle("GET /img/", static)

	// Publik.
	mux.HandleFunc("GET /health", h.handleHealth)
	mux.HandleFunc("GET /ready", h.handleReady)
	mux.HandleFunc("GET /{$}", h.handlePortal)
	mux.HandleFunc("GET /voucher/{orderId}", h.handleVoucherPage)
	mux.HandleFunc("POST /api/pay/create", h.handlePayCreate)
	mux.HandleFunc("GET /api/pay/status/{orderId}", h.handlePayStatus)
	mux.HandleFunc("POST /api/webhook/{provider}", h.handleWebhook)

	// Captive portal RTRWNET (Modul 5). Order captive juga bisa non-JS:
	// POST /wifi/order/{id} membuat order lalu redirect ke halaman payment.
	mux.HandleFunc("GET /wifi", h.handleWifiPortal)
	mux.HandleFunc("POST /wifi/order/{packageId}", h.handleWifiOrderPost)
	mux.HandleFunc("GET /wifi/payment/{orderId}", h.handleWifiPaymentPage)
	mux.HandleFunc("POST /api/wifi/pay/create", h.handleWifiPayCreate)
	mux.HandleFunc("GET /api/wifi/status/{orderId}", h.handleWifiPayStatus)
	mux.HandleFunc("GET /wifi/voucher/{orderId}", h.handleWifiVoucherPage)

	// Cron internal.
	mux.HandleFunc("POST /internal/cron/run", h.handleCronRun)

	// Admin.
	mux.HandleFunc("GET /admin/login", h.handleAdminLoginForm)
	mux.HandleFunc("POST /admin/login", h.handleAdminLogin)
	mux.HandleFunc("POST /admin/logout", h.handleAdminLogout)
	mux.Handle("GET /admin/dashboard", h.requireAdmin(http.HandlerFunc(h.handleAdminDashboard)))

	mux.Handle("GET /admin/customers", h.requireAdmin(http.HandlerFunc(h.handleAdminCustomers)))
	mux.Handle("POST /admin/customers", h.requireAdmin(http.HandlerFunc(h.handleAdminCustomersPost)))
	mux.Handle("POST /admin/customers/{id}/qris-fixed-code", h.requireAdmin(http.HandlerFunc(h.handleAdminAssignFixedCode)))
	mux.Handle("POST /admin/customers/{id}/qris-unique", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisUnique)))
	mux.Handle("POST /admin/customers/{id}/qris-unique/deactivate", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisUniqueDeactivate)))
	mux.Handle("POST /admin/customers/{id}/payment-account", h.requireAdmin(http.HandlerFunc(h.handleAdminPaymentAccount)))

	mux.Handle("GET /admin/packages", h.requireAdmin(http.HandlerFunc(h.handleAdminPackages)))
	mux.Handle("POST /admin/packages", h.requireAdmin(http.HandlerFunc(h.handleAdminPackagesPost)))
	// Modul 9 BurstCalc (12 route Bab 13, admin-only).
	mux.Handle("GET /admin/burst", h.requireAdmin(http.HandlerFunc(h.handleBurstPage)))
	mux.Handle("POST /admin/burst/calc", h.requireAdmin(http.HandlerFunc(h.handleBurstCalc)))
	mux.Handle("GET /admin/burst/presets", h.requireAdmin(http.HandlerFunc(h.handleBurstPresets)))
	mux.Handle("POST /admin/burst/presets", h.requireAdmin(http.HandlerFunc(h.handleBurstPresets)))
	mux.Handle("POST /admin/burst/presets/{id}/delete", h.requireAdmin(http.HandlerFunc(h.handleBurstPresetDelete)))
	mux.Handle("GET /admin/burst/targets", h.requireAdmin(http.HandlerFunc(h.handleBurstTargets)))
	mux.Handle("POST /admin/burst/apply", h.requireAdmin(http.HandlerFunc(h.handleBurstApply)))
	mux.Handle("POST /admin/burst/restore/{id}", h.requireAdmin(http.HandlerFunc(h.handleBurstRestore)))
	mux.Handle("GET /admin/burst/journal", h.requireAdmin(http.HandlerFunc(h.handleBurstJournal)))
	mux.Handle("POST /admin/burst/snippet/download", h.requireAdmin(http.HandlerFunc(h.handleBurstSnippetDownload)))
	mux.Handle("POST /admin/packages/{id}/burst", h.requireAdmin(http.HandlerFunc(h.handlePackageBurstSave)))
	mux.Handle("GET /admin/packages/{id}/burst/check", h.requireAdmin(http.HandlerFunc(h.handlePackageBurstCheck)))

	// Modul 6 Simulator + Modul 7 API Tester (6 route Bab 13, admin-only,
	// flag OFF menjawab 403 — kontrak Bab 4.6/4.7).
	mux.Handle("GET /admin/simulator", h.requireAdmin(http.HandlerFunc(h.handleSimulatorPage)))
	mux.Handle("POST /admin/simulator/webhook", h.requireAdmin(http.HandlerFunc(h.handleSimulatorDispatch)))
	mux.Handle("GET /admin/simulator/runs", h.requireAdmin(http.HandlerFunc(h.handleSimulatorRuns)))
	mux.Handle("GET /admin/api-tester", h.requireAdmin(http.HandlerFunc(h.handleAPITesterPage)))
	mux.Handle("POST /admin/api-tester/send", h.requireAdmin(http.HandlerFunc(h.handleAPITesterSend)))
	mux.Handle("GET /admin/api-tester/runs", h.requireAdmin(http.HandlerFunc(h.handleAPITesterRuns)))

	mux.Handle("GET /admin/routers", h.requireAdmin(http.HandlerFunc(h.handleAdminRouters)))
	mux.Handle("POST /admin/routers", h.requireAdmin(http.HandlerFunc(h.handleAdminRoutersPost)))

	mux.Handle("GET /admin/invoices", h.requireAdmin(http.HandlerFunc(h.handleAdminInvoices)))
	mux.Handle("POST /admin/invoices", h.requireAdmin(http.HandlerFunc(h.handleAdminInvoicesPost)))

	mux.Handle("GET /admin/vouchers", h.requireAdmin(http.HandlerFunc(h.handleAdminVouchers)))
	mux.Handle("POST /admin/vouchers/{id}/revoke", h.requireAdmin(http.HandlerFunc(h.handleAdminVoucherRevoke)))

	mux.Handle("GET /admin/analytics", h.requireAdmin(http.HandlerFunc(h.handleAdminAnalytics)))
	mux.Handle("GET /admin/analytics/export.csv", h.requireAdmin(http.HandlerFunc(h.handleAdminAnalyticsCSV)))

	mux.Handle("GET /admin/reconciliation", h.requireAdmin(http.HandlerFunc(h.handleAdminReconciliation)))
	mux.Handle("POST /admin/reconciliation/confirm", h.requireAdmin(http.HandlerFunc(h.handleAdminReconciliationConfirm)))
	mux.Handle("POST /admin/reconciliation/batch", h.requireAdmin(http.HandlerFunc(h.handleAdminReconciliationBatch)))

	mux.Handle("GET /admin/qris-reconciliation", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisReconciliation)))
	mux.Handle("POST /admin/qris-reconciliation/{id}/confirm", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisConfirm)))
	mux.Handle("POST /admin/qris-reconciliation/{id}/reject", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisReject)))
	mux.Handle("POST /admin/qris-reconciliation/unmatched", h.requireAdmin(http.HandlerFunc(h.handleAdminQrisUnmatched)))

	mux.Handle("GET /admin/settings", h.requireAdmin(http.HandlerFunc(h.handleAdminSettings)))
	mux.Handle("POST /admin/settings", h.requireAdmin(http.HandlerFunc(h.handleAdminSettingsPost)))
	mux.Handle("POST /admin/test-gateway", h.requireAdmin(http.HandlerFunc(h.handleAdminTestGateway)))

	mux.Handle("GET /admin/users", h.requireAdmin(http.HandlerFunc(h.handleAdminUsers)))
	mux.Handle("POST /admin/users", h.requireAdmin(http.HandlerFunc(h.handleAdminUsersPost)))
	mux.Handle("POST /admin/users/{id}/password", h.requireAdmin(http.HandlerFunc(h.handleAdminUserPassword)))

	// Modul 11 Nodara-NMS (51 route Bab 13). Baca: admin/operator/viewer;
	// tulis admin; ping/link/reboot admin+operator; flag subfitur OFF 403.
	mux.Handle("GET /admin/nodara", h.guardNodaraRead(http.HandlerFunc(h.handleNodara)))
	mux.Handle("GET /admin/nodara/snapshot", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraSnapshot)))
	mux.Handle("GET /admin/nodara/events/stream", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraStream)))
	mux.Handle("GET /admin/nodara/events", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraEvents)))
	mux.Handle("GET /admin/nodara/customers", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraCustomers)))
	mux.Handle("GET /admin/nodara/customers/{id}", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraCustomerDetail)))
	mux.Handle("GET /admin/nodara/nodes", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraNodes)))
	mux.Handle("POST /admin/nodara/nodes", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraNodesPost)))
	mux.Handle("POST /admin/nodara/nodes/{id}/delete", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraNodeDelete)))
	mux.Handle("POST /admin/nodara/customers/{id}/point", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraCustomerPoint)))
	mux.Handle("POST /admin/nodara/customers/{id}/assign", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraCustomerAssign)))
	mux.Handle("POST /admin/nodara/assign-bulk", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraAssignBulk)))
	mux.Handle("POST /admin/nodara/customers/{id}/monitor", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraCustomerMonitor)))
	mux.Handle("POST /admin/nodara/unmapped/{id}/link", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraLinkUnmapped)))
	mux.Handle("POST /admin/nodara/maintenance", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraMaintenance)))
	mux.Handle("POST /admin/nodara/maintenance/{id}/delete", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraMaintenanceDelete)))
	mux.Handle("GET /admin/nodara/notifications", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraNotifications)))
	mux.Handle("POST /admin/nodara/notifications/test", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraNotifyTest)))
	mux.Handle("GET /admin/nodara/export.csv", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraExportCSV)))
	mux.Handle("POST /admin/nodara/import", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraImport)))
	mux.Handle("POST /admin/nodara/import/apply", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraImportApply)))
	mux.Handle("POST /admin/nodara/geocode", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraGeocode)))
	mux.Handle("POST /admin/nodara/poll-now", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraPollNow)))
	mux.Handle("GET /admin/nodara/devices", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraDevices)))
	mux.Handle("GET /admin/nodara/bw-daily", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraBwDaily)))
	mux.Handle("POST /admin/nodara/ping", h.guardNodaraOperator(http.HandlerFunc(h.handleNodaraPing)))
	mux.Handle("GET /admin/nodara/olts", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraOLTs)))
	mux.Handle("POST /admin/nodara/olts", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTs)))
	mux.Handle("GET /admin/nodara/olts/{id}", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraOLTDetail)))
	mux.Handle("POST /admin/nodara/olts/{id}/delete", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTDelete)))
	mux.Handle("POST /admin/nodara/olts/{id}/test", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTTest)))
	mux.Handle("POST /admin/nodara/olts/{id}/scan", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTScan)))
	mux.Handle("POST /admin/nodara/olts/{id}/deepscan", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTDeepScan)))
	mux.Handle("POST /admin/nodara/olts/{id}/diag", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTDiag)))
	mux.Handle("POST /admin/nodara/olts/{id}/poll-now", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraOLTPollNow)))
	mux.Handle("GET /admin/nodara/onus", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraONUS)))
	mux.Handle("GET /admin/nodara/onus/{id}", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraONUDetail)))
	mux.Handle("POST /admin/nodara/onus/{id}/link", h.guardNodaraOperator(http.HandlerFunc(h.handleNodaraONULink)))
	mux.Handle("POST /admin/nodara/onus/{id}/unlink", h.guardNodaraOperator(http.HandlerFunc(h.handleNodaraONUUnlink)))
	mux.Handle("POST /admin/nodara/onus/{id}/reboot", h.guardNodaraOperator(http.HandlerFunc(h.handleNodaraONUReboot)))
	mux.Handle("GET /admin/nodara/endpoints", h.guardNodaraRead(http.HandlerFunc(h.handleNodaraEndpoints)))
	mux.Handle("POST /admin/nodara/endpoints", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraEndpoints)))
	mux.Handle("POST /admin/nodara/endpoints/{id}/delete", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraEndpointDelete)))
	mux.Handle("POST /admin/nodara/endpoints/{id}/point", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraEndpointPoint)))
	mux.Handle("GET /admin/nodara/router-backups", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraBackups)))
	mux.Handle("POST /admin/nodara/router-backups/run", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraBackupRun)))
	mux.Handle("POST /admin/nodara/router-backups/schedule", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraBackupSchedule)))
	mux.Handle("GET /admin/nodara/router-backups/{id}/download", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraBackupDownload)))
	mux.Handle("POST /admin/nodara/router-backups/{id}/delete", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraBackupDelete)))
	mux.Handle("GET /admin/nodara/license", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraLicense)))
	mux.Handle("POST /admin/nodara/license/activate", h.guardNodaraAdmin(http.HandlerFunc(h.handleNodaraLicenseActivate)))

	// Portal pelanggan.
	mux.HandleFunc("GET /portal/login", h.handlePortalLoginForm)
	mux.HandleFunc("POST /portal/login", h.handlePortalLogin)
	mux.HandleFunc("POST /portal/logout", h.handlePortalLogout)
	mux.Handle("GET /portal/check", h.requirePortal(http.HandlerFunc(h.handlePortalCheck)))
	mux.Handle("GET /portal/invoice/{id}", h.requirePortal(http.HandlerFunc(h.handlePortalInvoice)))
	mux.Handle("POST /portal/pay/{id}", h.requirePortal(http.HandlerFunc(h.handlePortalPay)))
	mux.Handle("GET /portal/payment-status/{id}", h.requirePortal(http.HandlerFunc(h.handlePortalPaymentStatus)))
	mux.Handle("GET /portal/account", h.requirePortal(http.HandlerFunc(h.handlePortalAccount)))
	mux.Handle("GET /portal/qris-unique", h.requirePortal(http.HandlerFunc(h.handlePortalQrisUnique)))
	mux.Handle("POST /portal/invoice/{id}/claim-paid", h.requirePortal(http.HandlerFunc(h.handlePortalClaimPaid)))

	// Middleware chain (alur request publik Bab 6):
	// request ID -> ingress -> recover -> security header -> session -> csrf -> mux.
	return h.withRequestID(h.withIngress(h.withRecover(h.withSecurityHeaders(h.withSession(h.withCSRF(mux))))))
}

// requirePortal guard portal pelanggan.
func (h *Handler) requirePortal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sd := SessionOf(r)
		if sd == nil || sd.UserType != "customer" {
			http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isSecureRequest true bila request datang lewat HTTPS (untuk cookie Secure).
func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	if strings.EqualFold(r.Header.Get("CF-Visitor"), `{"scheme":"https"}`) {
		return true
	}
	return false
}

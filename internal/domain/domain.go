package domain

import (
	"context"
	"database/sql"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Core adalah kumpulan dependensi domain yang dipakai semua service.
type Core struct {
	DB         *store.DB
	Env        *config.Env
	EncryptKey []byte
	// S menunjuk Service induk agar service bisa memanggil service lain
	// (misal cron memanggil invoices). Diisi NewService sesudah semua service
	// dibuat; konstruktor service lain dilarang dipanggil sebelum itu.
	S *Service
}

// Service menyatukan semua service domain.
type Service struct {
	Core
	Audit        *AuditService
	Settings     *SettingsService
	Packages     *PackageService
	Customers    *CustomerService
	Invoices     *InvoiceService
	Orders       *OrderService
	Vouchers     *VoucherService
	PaymentAccts *PaymentAccountService
	Reconcile    *ReconciliationService
	Webhook      *WebhookService
	Captive      *CaptiveService
	Retry        *RetryService
	Cron         *CronService
	Analytics    *AnalyticsService
	Users        *UserService
	Routers      *RouterService
	Mikrotik     *MikrotikService
	Burst        *BurstService
	Simulator    *SimulatorService
	APITester    *APITesterService
	Nodara       *NodaraService
	Notify       *NotifyService
	NodaraNodes  *NodaraNodeService
	Telemetry    *TelemetryService
	OLTs         *OLTService
	Endpoints    *EndpointService
	Backups      *RouterBackupService
	License      *LicenseService
	Hub          *SSEHub
}

// NewService menyusun semua service domain di atas 1 Core.
func NewService(db *store.DB, env *config.Env) *Service {
	c := Core{DB: db, Env: env, EncryptKey: env.EncryptionKey}
	s := &Service{Core: c}
	s.S = s
	// Core dengan S terisi: semua service dapat memanggil service lain.
	c2 := Core{DB: db, Env: env, EncryptKey: env.EncryptionKey, S: s}
	s.Audit = &AuditService{c2}
	s.Settings = &SettingsService{c2}
	s.Packages = &PackageService{c2}
	s.Customers = &CustomerService{c2}
	s.Invoices = &InvoiceService{c2}
	s.Orders = &OrderService{c2}
	s.Vouchers = &VoucherService{c2}
	s.PaymentAccts = &PaymentAccountService{c2}
	s.Reconcile = &ReconciliationService{c2}
	s.Webhook = &WebhookService{c2}
	s.Captive = &CaptiveService{c2}
	s.Retry = &RetryService{c2}
	s.Cron = &CronService{c2}
	s.Analytics = &AnalyticsService{c2}
	s.Users = &UserService{c2}
	s.Routers = &RouterService{c2}
	s.Mikrotik = &MikrotikService{c2}
	s.Burst = &BurstService{c2}
	s.Simulator = &SimulatorService{c2}
	s.APITester = &APITesterService{c2}
	s.Nodara = &NodaraService{Core: c2}
	s.Notify = &NotifyService{c2}
	s.NodaraNodes = &NodaraNodeService{c2}
	s.Telemetry = &TelemetryService{Core: c2}
	s.OLTs = &OLTService{Core: c2}
	s.Endpoints = &EndpointService{Core: c2}
	s.Backups = &RouterBackupService{Core: c2}
	s.License = &LicenseService{Core: c2}
	s.Hub = newSSEHub(env.NodaraSSEMaxClients)
	return s
}

// -----------------------------------------------------------------------------
// Audit (Lampiran A.3: hanya nama aksi tertutup yang boleh ditulis)
// -----------------------------------------------------------------------------

// Nama aksi audit v1.0 (tahap 1 + Modul 9 + Modul 6/7 + Modul 11 inti).
const (
	ActAdminLogin           = "admin.login"
	ActAdminLogout          = "admin.logout"
	ActCustomerLogin        = "customer.login"
	ActCustomerCreated      = "customer.created"
	ActCustomerUpdated      = "customer.updated"
	ActCustomerStopped      = "customer.stopped"
	ActCustomerIsolated     = "customer.isolated"
	ActCustomerReactivated  = "customer.reactivated"
	ActBalanceCredited      = "customer.balance_credited"
	ActBalanceDebited       = "customer.balance_debited"
	ActGuaranteeExtended    = "customer.guarantee_extended"
	ActPackageCreated       = "package.created"
	ActPackageUpdated       = "package.updated"
	ActRouterCreated        = "router.created"
	ActRouterUpdated        = "router.updated"
	ActInvoiceCreated       = "invoice.created"
	ActInvoicePaid          = "invoice.paid"
	ActInvoiceRebased       = "invoice.rebased"
	ActInvoiceExpired       = "invoice.expired"
	ActInvoiceCancelled     = "invoice.cancelled"
	ActOrderCreated         = "order.created"
	ActOrderPaid            = "order.paid"
	ActOrderExpired         = "order.expired"
	ActVoucherCreated       = "voucher.created"
	ActVoucherRevoked       = "voucher.revoked"
	ActVoucherPasswordShown = "voucher.password_shown"
	ActPaymentAcctCreated   = "payment_account.created"
	ActQrisUniqueCreated    = "qris_unique.created"
	ActQrisUniqueDeact      = "qris_unique.deactivated"
	ActFixedCodeAssigned    = "qris_fixed_code.assigned"
	ActFixedCodeRegen       = "qris_fixed_code.regenerated"
	ActFixedCodeQuarantined = "qris_fixed_code.quarantined"
	ActClaimCreated         = "qris_claim.created"
	ActClaimConfirmed       = "qris_claim.confirmed"
	ActClaimRejected        = "qris_claim.rejected"
	ActUnmatchedRecorded    = "qris_unmatched.recorded"
	ActUnmatchedMatched     = "qris_unmatched.matched"
	ActWebhookProcessed     = "webhook.processed"
	ActWebhookInvalid       = "webhook.invalid"
	ActWebhookMismatch      = "webhook.mismatch"
	ActWebhookUnmatched     = "webhook.unmatched"
	ActSettingsUpdated      = "settings.updated"
	ActCronTaskRan          = "cron.task_ran"
	ActBackupCreated        = "backup.created"
	ActRetryDead            = "retry.dead"
	ActUserCreated          = "user.created"
	ActUserRoleUpdated      = "user.role_updated"
	ActUserDeactivated      = "user.deactivated"
	ActUserPasswordReset    = "user.password_reset"

	// Modul 11 (Lampiran A.3).
	ActNodaraNodeCreated       = "nodara.node_created"
	ActNodaraNodeUpdated       = "nodara.node_updated"
	ActNodaraNodeDeleted       = "nodara.node_deleted"
	ActNodaraPointSaved        = "nodara.point_saved"
	ActNodaraAssigned          = "nodara.assigned"
	ActNodaraUnassigned        = "nodara.unassigned"
	ActNodaraMaintenanceCreate = "nodara.maintenance_created"
	ActNodaraNotificationTest  = "nodara.notification_test"
	ActNodaraImportApplied     = "nodara.import_applied"
	ActNodaraPingManual        = "nodara.ping_manual"
	ActNodaraONULinked         = "nodara.onu_linked"
	ActNodaraONUUnlinked       = "nodara.onu_unlinked"
	ActNodaraONUReboot         = "nodara.onu_reboot"
	ActNodaraOLTCreated        = "nodara.olt_created"
	ActNodaraOLTUpdated        = "nodara.olt_updated"
	ActNodaraOLTDeleted        = "nodara.olt_deleted"
	ActNodaraOLTTested         = "nodara.olt_tested"
	ActNodaraOLTScanned        = "nodara.olt_scanned"
	ActNodaraOLTDeepScanned    = "nodara.olt_deepscanned"
	ActNodaraOLTDiag           = "nodara.olt_diag"
	ActNodaraEndpointCreated   = "nodara.endpoint_created"
	ActNodaraEndpointUpdated   = "nodara.endpoint_updated"
	ActNodaraEndpointDeleted   = "nodara.endpoint_deleted"
	ActNodaraCustomerMonitor   = "nodara.customer_monitor_updated"
	ActNodaraBackupCreated     = "nodara.router_backup_created"
	ActNodaraBackupFailed      = "nodara.router_backup_failed"
	ActNodaraBackupDownloaded  = "nodara.router_backup_downloaded"
	ActNodaraBackupDeleted     = "nodara.router_backup_deleted"
	ActNodaraBackupSchedule    = "nodara.router_backup_schedule_updated"
	ActNodaraLicenseActivated  = "nodara.license_activated"
)

// AuditService menulis audit_trail dengan metadata masked.
type AuditService struct{ Core }

// Write mencatat 1 baris audit. Metadata wajib sudah masked di pemanggil:
// tidak ada payload QRIS, secret, password, signature utuh, atau token.
// tx boleh nil (menulis langsung) agar audit ikut transaksi bisnis
// yang sama saat ada (kontrak 11.4).
func (a *AuditService) Write(ctx context.Context, tx *sql.Tx, actorType string, actorID int64, action, entityType string, entityID int64, metadataMasked, ip string) error {
	const q = `INSERT INTO audit_trail
                (actor_type,actor_id,action,entity_type,entity_id,metadata_masked,ip_address,created_at)
                VALUES(?,?,?,?,?,?,?,?)`
	if tx != nil {
		_, err := tx.ExecContext(ctx, q,
			actorType, nullID(actorID), action, entityType, nullID(entityID), metadataMasked, ip, support.NowStr())
		return err
	}
	_, err := a.DB.Write.ExecContext(ctx, q,
		actorType, nullID(actorID), action, entityType, nullID(entityID), metadataMasked, ip, support.NowStr())
	return err
}

// nullID mengubah 0 menjadi NULL agar REFERENCES tidak dipicu.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

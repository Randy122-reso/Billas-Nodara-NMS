// Package config memuat loader environment + Validate() (Bab 10).
// Prinsip: env tidak dikenal diabaikan; env dikenal dengan nilai invalid
// adalah error boot yang menyebut nama env.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Env menyimpan seluruh konfigurasi v1.0 (tahap 1 + Modul 6-11).
type Env struct {
	AppEnv     string // development | production
	AppDebug   bool
	AppURL     string
	ListenAddr string
	DBPath     string
	LogLevel   string
	AutoMigrate   bool
	WorkerEnabled bool

	SessionSecret []byte
	EncryptionKey []byte
	CronToken     string
	CronEnabled   bool
	CronTicker    bool

	HotspotEnabled bool
	PpooeEnabled   bool

	PersistentAccount    bool
	PppoeQrisUnique      bool
	ServiceGuaranteeDays int

	WifiCaptiveEnabled bool
	WifiAllowedSSIDs   []string
	WifiBrandName      string
	WifiTokenTTL       time.Duration
	WifiPasswordLen    int
	WifiMaxPendingMAC  int
	WifiRatelimitIP    int
	WifiRatelimitMAC   int

	CronGraceIsolirDays int
	CronAheadInvoiceSec int
	CronInvSec          map[string]int // interval detik per task

	RetryIntervalSec  int
	RetryMaxAttempts  int
	RetryBackoffBaseS int

	PaymentDefaultGateway string
	PaymentFallbackChain  []string

	TripayMode         string
	TripayAPIKey       string
	TripayPrivateKey   string
	TripayMerchantCode string

	MidtransMode            string
	MidtransServerKey       string
	MidtransSignatureSecret string

	XenditMode         string
	XenditSecretKey    string
	XenditWebhookToken string

	DuitkuMode         string
	DuitkuMerchantCode string
	DuitkuAPIKey       string

	QrisStaticEnabled        bool
	QrisStaticPayload        string
	QrisStaticUniqueCode     bool
	QrisDynamicPoster        bool
	PosterBrand              string
	PosterShowNMID           bool
	PosterShowBase           bool
	PosterShowUnique         bool
	PosterLogo               string
	PosterRequirePayloadProd bool
	QrisFixedCodeEnabled     bool
	QrisFixedCodeMin         int
	QrisFixedCodeMax         int
	QrisQuarantineDays       int
	QrisClaimEnabled         bool
	QrisListenerEnabled      bool
	QrisNotificationHMAC     string

	// Modul 9 BurstCalc (Bab 10).
	BurstCalcRequirePassword bool
	BurstCalcMaxPresets      int
	BurstCalcTargetCacheSec  int
	// Modul 6/7 production guard (Bab 10).
	SimulatorAllowProd    bool
	APITesterAllowProd    bool
	APITesterMaxBodyBytes int
	APITesterTimeoutSec   int
	// Modul 11 Nodara-NMS (Bab 10).
	NodaraRESTScheme         string
	NodaraRESTPort           int
	NodaraRESTUser           string
	NodaraRESTPass           string
	NodaraRESTTimeoutSec     int
	NodaraRESTTLSInsecure    bool
	NodaraPollActiveSec      int
	NodaraPollActiveMaxSec   int
	NodaraPollSecretSec      int
	NodaraDownPercent        int
	NodaraWarnPercent        int
	NodaraDownMinCustomers   int
	NodaraHoldSec            int
	NodaraBurstWindowSec     int
	NodaraStaleAfterPolls    int
	NodaraEventRetentionDays int
	NodaraNotifyCooldownSec  int
	NodaraNotifyRetryMax     int
	NodaraSSEMaxClients      int
	NodaraGeoEnabled         bool
	NodaraInheritRadiusM     int
	NodaraSuffixRadiusM      int
	FeatureTelemetry         bool
	TelemetryPollSec         int
	TelemetryTimeoutSec      int
	TelemetryStaleAfterPolls int
	FeatureOLTSNMP           bool
	OLTPollSec               int
	ONURxWarnDBM             int
	ONURxLOSDBM              int
	ONURxRetentionDays       int
	ONUMissingPollsOffline   int
	FeatureONUReboot         bool
	FeatureStaticEndpoints   bool
	StaticPingIntervalSec    int
	FeatureRouterBackup      bool
	RouterBackupDir          string
	RouterBackupMaxFileBytes int64
	FeatureLicense           bool
	MonitoringDemo           bool
	TelegramBotToken         string
	TelegramChatID           string
	NodaraWebhookURL         string
	NodaraWebhookSecret      string
	// Modul 10 Remote ZeroTier (Bab 10).
	FeatureZeroTier        bool
	ZeroTierRemoteHost     string
	ZeroTierRemotePort     int
	ZeroTierSessionMaxAge  int
	ZeroTierAllowedSources []string
	// Flag modul lain (Bab 10).
	FeatureWebhookSimulator bool
	FeatureAPITester        bool
	FeatureBurstCalc        bool
	FeatureBurstCalcApply   bool
	FeatureNodara           bool
}

func getStr(m map[string]string, key, def string) string {
	if v, ok := m[key]; ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func getBool(m map[string]string, key string, def bool) bool {
	v, ok := m[key]
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	panic(fmt.Sprintf("env %s nilai invalid: %q (harus true/false)", key, v))
}

func getInt(m map[string]string, key string, def int) int {
	v, ok := m[key]
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		panic(fmt.Sprintf("env %s nilai invalid: %q (harus angka)", key, v))
	}
	return n
}

func getList(m map[string]string, key string, def []string) []string {
	v, ok := m[key]
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Load membaca environment ke struct. Panic dengan nama env saat invalid.
func Load() *Env {
	m := map[string]string{}
	for _, kv := range os.Environ() {
		i := strings.Index(kv, "=")
		if i > 0 {
			m[kv[:i]] = kv[i+1:]
		}
	}
	return loadFrom(m)
}

func loadFrom(m map[string]string) *Env {
	e := &Env{}
	e.AppEnv = getStr(m, "APP_ENV", "production")
	e.AppDebug = getBool(m, "APP_DEBUG", false)
	e.AppURL = getStr(m, "APP_URL", "http://localhost:8080")
	port := getInt(m, "APP_LISTEN_PORT", 8080)
	e.ListenAddr = ":" + strconv.Itoa(port)
	e.DBPath = getStr(m, "DB_PATH", "/data/billas.db")
	e.LogLevel = getStr(m, "LOG_LEVEL", "info")
	e.AutoMigrate = getBool(m, "AUTO_MIGRATE", false)
	e.WorkerEnabled = getBool(m, "WORKER_ENABLED", true)

	e.SessionSecret = []byte(getStr(m, "SESSION_SECRET", ""))
	e.EncryptionKey, _ = support.KeyFromBase64(getStr(m, "ENCRYPTION_KEY", ""))
	e.CronToken = getStr(m, "CRON_TOKEN", "")
	e.CronEnabled = getBool(m, "CRON_ENABLED", true)
	e.CronTicker = getBool(m, "CRON_TICKER_ENABLED", false)

	e.HotspotEnabled = getBool(m, "HOTSPOT_ENABLED", true)
	e.PpooeEnabled = getBool(m, "PPPOE_ENABLED", true)

	e.PersistentAccount = getBool(m, "FEATURE_PERSISTENT_ACCOUNT", false)
	e.PppoeQrisUnique = getBool(m, "FEATURE_PPPOE_QRIS_UNIQUE", true)
	e.ServiceGuaranteeDays = getInt(m, "PPPOE_SERVICE_GUARANTEE_DAYS", 0)

	e.WifiCaptiveEnabled = getBool(m, "FEATURE_WIFI_CAPTIVE_PORTAL", true)
	e.WifiAllowedSSIDs = getList(m, "WIFI_ALLOWED_SSIDS", []string{"RTRWNET"})
	e.WifiBrandName = getStr(m, "WIFI_BRAND_NAME", "RTRWNET")
	e.WifiTokenTTL = time.Duration(getInt(m, "WIFI_SESSION_TOKEN_TTL", 1800)) * time.Second
	e.WifiPasswordLen = getInt(m, "WIFI_PASSWORD_LENGTH", 8)
	e.WifiMaxPendingMAC = getInt(m, "WIFI_MAX_PENDING_ORDERS_PER_MAC", 2)
	e.WifiRatelimitIP = getInt(m, "WIFI_RATE_LIMIT_CREATE_PER_IP", 5)
	e.WifiRatelimitMAC = getInt(m, "WIFI_RATE_LIMIT_CREATE_PER_MAC", 3)

	e.CronGraceIsolirDays = getInt(m, "CRON_GRACE_ISOLIR_DAYS", 3)
	e.CronAheadInvoiceSec = getInt(m, "CRON_INTERVAL_INVOICES", 86400)
	e.CronInvSec = map[string]int{
		"invoices":         getInt(m, "CRON_INTERVAL_INVOICES", 86400),
		"isolir":           getInt(m, "CRON_INTERVAL_ISOLIR", 86400),
		"vouchers":         getInt(m, "CRON_INTERVAL_VOUCHERS", 300),
		"order_expire":     getInt(m, "CRON_INTERVAL_ORDER_EXPIRE", 900),
		"invoice_expire":   getInt(m, "CRON_INTERVAL_INVOICE_EXPIRE", 900),
		"backup":           getInt(m, "CRON_INTERVAL_BACKUP", 86400),
		"logs":             getInt(m, "CRON_INTERVAL_LOGS", 86400),
		"captive_sessions": getInt(m, "CRON_INTERVAL_CAPTIVE_SESSIONS", 900),
	}

	e.RetryIntervalSec = getInt(m, "RETRY_INTERVAL", 60)
	e.RetryMaxAttempts = getInt(m, "RETRY_MAX_ATTEMPTS", 10)
	e.RetryBackoffBaseS = getInt(m, "RETRY_BACKOFF_BASE", 60)

	e.PaymentDefaultGateway = getStr(m, "PAYMENT_DEFAULT_GATEWAY", "tripay")
	e.PaymentFallbackChain = getList(m, "PAYMENT_FALLBACK_CHAIN",
		[]string{"tripay", "midtrans", "xendit", "duitku", "qris_static"})

	e.TripayMode = getStr(m, "TRIPAY_MODE", "sandbox")
	e.TripayAPIKey = getStr(m, "TRIPAY_API_KEY", "")
	e.TripayPrivateKey = getStr(m, "TRIPAY_PRIVATE_KEY", "")
	e.TripayMerchantCode = getStr(m, "TRIPAY_MERCHANT_CODE", "")

	e.MidtransMode = getStr(m, "MIDTRANS_MODE", "sandbox")
	e.MidtransServerKey = getStr(m, "MIDTRANS_SERVER_KEY", "")
	e.MidtransSignatureSecret = getStr(m, "MIDTRANS_SIGNATURE_SECRET_KEY", "")

	e.XenditMode = getStr(m, "XENDIT_MODE", "sandbox")
	e.XenditSecretKey = getStr(m, "XENDIT_SECRET_KEY", "")
	e.XenditWebhookToken = getStr(m, "XENDIT_WEBHOOK_TOKEN", "")

	e.DuitkuMode = getStr(m, "DUITKU_MODE", "sandbox")
	e.DuitkuMerchantCode = getStr(m, "DUITKU_MERCHANT_CODE", "")
	e.DuitkuAPIKey = getStr(m, "DUITKU_API_KEY", "")

	e.QrisStaticEnabled = getBool(m, "QRIS_STATIC_ENABLED", true)
	e.QrisStaticPayload = getStr(m, "QRIS_STATIC_PAYLOAD", "")
	e.QrisStaticUniqueCode = getBool(m, "QRIS_STATIC_UNIQUE_CODE", true)
	e.QrisDynamicPoster = getBool(m, "FEATURE_QRIS_DYNAMIC_POSTER", true)
	e.PosterBrand = getStr(m, "QRIS_DYNAMIC_POSTER_BRAND", "R.NET WIFI")
	e.PosterShowNMID = getBool(m, "QRIS_DYNAMIC_POSTER_SHOW_NMID", true)
	e.PosterShowBase = getBool(m, "QRIS_DYNAMIC_POSTER_SHOW_BASE", true)
	e.PosterShowUnique = getBool(m, "QRIS_DYNAMIC_POSTER_SHOW_UNIQUE", true)
	e.PosterLogo = getStr(m, "QRIS_DYNAMIC_POSTER_LOGO", "/assets/rnet.svg")
	e.PosterRequirePayloadProd = getBool(m, "QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION", true)
	e.QrisFixedCodeEnabled = getBool(m, "QRIS_FIXED_CODE_ENABLED", true)
	e.QrisFixedCodeMin = getInt(m, "QRIS_FIXED_CODE_MIN", 1)
	e.QrisFixedCodeMax = getInt(m, "QRIS_FIXED_CODE_MAX", 999)
	e.QrisQuarantineDays = getInt(m, "QRIS_FIXED_CODE_QUARANTINE_DAYS", 90)
	e.QrisClaimEnabled = getBool(m, "QRIS_CLAIM_ENABLED", true)
	e.QrisListenerEnabled = getBool(m, "FEATURE_QRIS_NOTIFICATION_LISTENER", false)
	e.QrisNotificationHMAC = getStr(m, "QRIS_NOTIFICATION_HMAC_SECRET", "")

	e.BurstCalcRequirePassword = getBool(m, "BURSTCALC_APPLY_REQUIRE_PASSWORD", true)
	e.BurstCalcMaxPresets = getInt(m, "BURSTCALC_MAX_USER_PRESETS", 100)
	e.BurstCalcTargetCacheSec = getInt(m, "BURSTCALC_TARGET_CACHE_SECONDS", 10)
	e.SimulatorAllowProd = getBool(m, "WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION", false)
	e.APITesterAllowProd = getBool(m, "API_TESTER_ALLOW_IN_PRODUCTION", false)
	e.APITesterMaxBodyBytes = getInt(m, "API_TESTER_MAX_BODY_BYTES", 65536)
	e.APITesterTimeoutSec = getInt(m, "API_TESTER_TIMEOUT_SECONDS", 10)

	e.FeatureWebhookSimulator = getBool(m, "FEATURE_WEBHOOK_SIMULATOR", false)
	e.FeatureAPITester = getBool(m, "FEATURE_API_TESTER", false)
	e.FeatureBurstCalc = getBool(m, "FEATURE_BURSTCALC", true)
	e.FeatureBurstCalcApply = getBool(m, "FEATURE_BURSTCALC_APPLY", false)
	e.FeatureNodara = getBool(m, "FEATURE_NODARA", true)
	e.NodaraRESTScheme = getStr(m, "NODARA_REST_SCHEME", "https")
	e.NodaraRESTPort = getInt(m, "NODARA_REST_PORT", 443)
	e.NodaraRESTUser = getStr(m, "NODARA_REST_USER", "nodara-read")
	e.NodaraRESTPass = getStr(m, "NODARA_REST_PASS", "")
	e.NodaraRESTTimeoutSec = getInt(m, "NODARA_REST_TIMEOUT_SEC", 6)
	e.NodaraRESTTLSInsecure = getBool(m, "NODARA_REST_TLS_INSECURE", false)
	e.NodaraPollActiveSec = getInt(m, "NODARA_POLL_ACTIVE_SEC", 10)
	e.NodaraPollActiveMaxSec = getInt(m, "NODARA_POLL_ACTIVE_MAX_SEC", 30)
	e.NodaraPollSecretSec = getInt(m, "NODARA_POLL_SECRET_SEC", 600)
	e.NodaraDownPercent = getInt(m, "NODARA_STATUS_DOWN_PERCENT", 75)
	e.NodaraWarnPercent = getInt(m, "NODARA_STATUS_WARN_PERCENT", 50)
	e.NodaraDownMinCustomers = getInt(m, "NODARA_STATUS_DOWN_MIN_CUSTOMERS", 3)
	e.NodaraHoldSec = getInt(m, "NODARA_STATUS_HOLD_SEC", 20)
	e.NodaraBurstWindowSec = getInt(m, "NODARA_STATUS_BURST_WINDOW_SEC", 120)
	e.NodaraStaleAfterPolls = getInt(m, "NODARA_STATUS_STALE_AFTER_POLLS", 3)
	e.NodaraEventRetentionDays = getInt(m, "NODARA_EVENT_RETENTION_DAYS", 90)
	e.NodaraNotifyCooldownSec = getInt(m, "NODARA_NOTIFY_COOLDOWN_SEC", 900)
	e.NodaraNotifyRetryMax = getInt(m, "NODARA_NOTIFY_RETRY_MAX", 5)
	e.NodaraSSEMaxClients = getInt(m, "NODARA_SSE_MAX_CLIENTS", 20)
	e.NodaraGeoEnabled = getBool(m, "NODARA_GEOCODE_ENABLED", true)
	e.NodaraInheritRadiusM = getInt(m, "NODARA_WILAYAH_INHERIT_RADIUS_M", 300)
	e.NodaraSuffixRadiusM = getInt(m, "NODARA_SUFFIX_RADIUS_M", 30)
	e.FeatureTelemetry = getBool(m, "FEATURE_TELEMETRY", true)
	e.TelemetryPollSec = getInt(m, "TELEMETRY_POLL_SEC", 10)
	e.TelemetryTimeoutSec = getInt(m, "TELEMETRY_TIMEOUT_SEC", 6)
	e.TelemetryStaleAfterPolls = getInt(m, "TELEMETRY_STALE_AFTER_POLLS", 3)
	e.FeatureOLTSNMP = getBool(m, "FEATURE_OLT_SNMP", true)
	e.OLTPollSec = getInt(m, "OLT_POLL_SEC", 30)
	e.ONURxWarnDBM = getInt(m, "ONU_RX_WARN_DBM", -25)
	e.ONURxLOSDBM = getInt(m, "ONU_RX_LOS_DBM", -27)
	e.ONURxRetentionDays = getInt(m, "ONU_RX_RETENTION_DAYS", 7)
	e.ONUMissingPollsOffline = getInt(m, "ONU_MISSING_POLLS_OFFLINE", 2)
	e.FeatureONUReboot = getBool(m, "FEATURE_ONU_REBOOT", false)
	e.FeatureStaticEndpoints = getBool(m, "FEATURE_STATIC_ENDPOINTS", true)
	e.StaticPingIntervalSec = getInt(m, "STATIC_PING_INTERVAL_SEC", 60)
	e.FeatureRouterBackup = getBool(m, "FEATURE_ROUTER_BACKUP", false)
	e.RouterBackupDir = getStr(m, "ROUTER_BACKUP_DIR", "/data/mtbackup")
	e.RouterBackupMaxFileBytes = int64(getInt(m, "ROUTER_BACKUP_MAX_FILE_BYTES", 16777216))
	e.FeatureLicense = getBool(m, "FEATURE_LICENSE", false)
	e.MonitoringDemo = getBool(m, "MONITORING_DEMO", false)
	e.TelegramBotToken = getStr(m, "TELEGRAM_BOT_TOKEN", "")
	e.TelegramChatID = getStr(m, "TELEGRAM_CHAT_ID", "")
	e.NodaraWebhookURL = getStr(m, "NODARA_WEBHOOK_URL", "")
	e.NodaraWebhookSecret = getStr(m, "NODARA_WEBHOOK_SECRET", "")
	e.FeatureZeroTier = getBool(m, "FEATURE_ZEROTIER_REMOTE", false)
	e.ZeroTierRemoteHost = getStr(m, "ZEROTIER_REMOTE_HOST", "")
	e.ZeroTierRemotePort = getInt(m, "ZEROTIER_REMOTE_PORT", 8081)
	e.ZeroTierSessionMaxAge = getInt(m, "ZEROTIER_REMOTE_SESSION_MAX_AGE", 28800)
	e.ZeroTierAllowedSources = getList(m, "ZEROTIER_REMOTE_ALLOWED_SOURCES", nil)

	return e
}

// IsProduction true saat APP_ENV=production.
func (e *Env) IsProduction() bool { return e.AppEnv == "production" }

// Validate memeriksa kombinasi env yang wajib (kontrak Bab 10 dan 16).
func (e *Env) Validate() error {
	if e.AppEnv != "production" && e.AppEnv != "development" {
		return fmt.Errorf("APP_ENV harus production atau development, dapat %q", e.AppEnv)
	}
	if e.IsProduction() && e.AppDebug {
		return fmt.Errorf("APP_DEBUG=true ditolak boot di production")
	}
	if len(e.SessionSecret) < 32 {
		return fmt.Errorf("SESSION_SECRET wajib diisi minimal 32 byte acak")
	}
	if len(e.EncryptionKey) != 32 {
		return fmt.Errorf("ENCRYPTION_KEY wajib base64 32 byte (openssl rand -base64 32)")
	}
	if e.CronEnabled && e.CronToken == "" && !e.CronTicker {
		return fmt.Errorf("CRON_TOKEN wajib diisi saat CRON_ENABLED=true dan ticker internal OFF")
	}
	if e.QrisStaticEnabled && e.QrisStaticPayload == "" && e.IsProduction() && e.PosterRequirePayloadProd {
		return fmt.Errorf("QRIS_STATIC_PAYLOAD wajib diisi di production (QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true)")
	}
	if e.QrisFixedCodeMin < 1 || e.QrisFixedCodeMax < e.QrisFixedCodeMin || e.QrisFixedCodeMax > 9999 {
		return fmt.Errorf("QRIS_FIXED_CODE_MIN/MAX invalid: %d..%d", e.QrisFixedCodeMin, e.QrisFixedCodeMax)
	}
	if e.QrisQuarantineDays < 0 {
		return fmt.Errorf("QRIS_FIXED_CODE_QUARANTINE_DAYS tidak boleh negatif")
	}
	if len(e.WifiAllowedSSIDs) == 0 {
		return fmt.Errorf("WIFI_ALLOWED_SSIDS wajib berisi minimal 1 SSID")
	}
	if e.WifiPasswordLen < 8 {
		return fmt.Errorf("WIFI_PASSWORD_LENGTH minimal 8")
	}
	if e.FeatureBurstCalcApply && !e.FeatureBurstCalc {
		return fmt.Errorf("FEATURE_BURSTCALC_APPLY=true saat FEATURE_BURSTCALC=false adalah konfigurasi tidak masuk akal")
	}
	if !e.BurstCalcRequirePassword && e.IsProduction() {
		return fmt.Errorf("BURSTCALC_APPLY_REQUIRE_PASSWORD=false hanya boleh di development/staging")
	}
	if e.BurstCalcMaxPresets < 1 || e.BurstCalcMaxPresets > 500 {
		return fmt.Errorf("BURSTCALC_MAX_USER_PRESETS harus 1-500, dapat %d", e.BurstCalcMaxPresets)
	}
	if e.BurstCalcTargetCacheSec < 0 || e.BurstCalcTargetCacheSec > 60 {
		return fmt.Errorf("BURSTCALC_TARGET_CACHE_SECONDS harus 0-60, dapat %d", e.BurstCalcTargetCacheSec)
	}
	// Production guard Modul 6/7 (Bab 10): flag ON di production butuh izin env.
	if e.FeatureWebhookSimulator && e.IsProduction() && !e.SimulatorAllowProd {
		return fmt.Errorf("FEATURE_WEBHOOK_SIMULATOR=true di production wajib WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=true")
	}
	if e.FeatureAPITester && e.IsProduction() && !e.APITesterAllowProd {
		return fmt.Errorf("FEATURE_API_TESTER=true di production wajib API_TESTER_ALLOW_IN_PRODUCTION=true")
	}
	if e.APITesterMaxBodyBytes < 1 || e.APITesterMaxBodyBytes > 1048576 {
		return fmt.Errorf("API_TESTER_MAX_BODY_BYTES harus 1-1048576, dapat %d", e.APITesterMaxBodyBytes)
	}
	if e.APITesterTimeoutSec < 1 || e.APITesterTimeoutSec > 60 {
		return fmt.Errorf("API_TESTER_TIMEOUT_SECONDS harus 1-60, dapat %d", e.APITesterTimeoutSec)
	}
	// Modul 10 (Bab 10): flag ON wajib host IP literal, port sah, allowlist
	// CIDR bukan 0.0.0.0/0 atau ::/0, umur session terbatas.
	if e.FeatureZeroTier {
		if net.ParseIP(e.ZeroTierRemoteHost) == nil {
			return fmt.Errorf("ZEROTIER_REMOTE_HOST wajib IP literal saat FEATURE_ZEROTIER_REMOTE=true, dapat %q", e.ZeroTierRemoteHost)
		}
		if e.ZeroTierRemotePort < 1 || e.ZeroTierRemotePort > 65535 {
			return fmt.Errorf("ZEROTIER_REMOTE_PORT harus 1-65535, dapat %d", e.ZeroTierRemotePort)
		}
		if len(e.ZeroTierAllowedSources) == 0 {
			return fmt.Errorf("ZEROTIER_REMOTE_ALLOWED_SOURCES wajib minimal 1 CIDR saat FEATURE_ZEROTIER_REMOTE=true")
		}
		for _, src := range e.ZeroTierAllowedSources {
			_, network, err := net.ParseCIDR(src)
			if err != nil {
				return fmt.Errorf("ZEROTIER_REMOTE_ALLOWED_SOURCES entry invalid: %q (harus CIDR)", src)
			}
			if (network.IP.To4() != nil && network.String() == "0.0.0.0/0") || network.String() == "::/0" {
				return fmt.Errorf("ZEROTIER_REMOTE_ALLOWED_SOURCES tidak boleh membuka seluruh internet: %s", network)
			}
		}
	}
	if e.ZeroTierSessionMaxAge < 900 || e.ZeroTierSessionMaxAge > 28800 {
		return fmt.Errorf("ZEROTIER_REMOTE_SESSION_MAX_AGE harus 900-28800 detik, dapat %d", e.ZeroTierSessionMaxAge)
	}
	// Modul 11 (Bab 10): fail-safe — REST pass kosong bukan error boot; nilai
	// invalid adalah error boot. Telegram wajib berpasangan.
	if e.FeatureNodara {
		if e.NodaraRESTScheme != "http" && e.NodaraRESTScheme != "https" {
			return fmt.Errorf("NODARA_REST_SCHEME hanya http atau https, dapat %q", e.NodaraRESTScheme)
		}
		if e.NodaraRESTPort < 1 || e.NodaraRESTPort > 65535 {
			return fmt.Errorf("NODARA_REST_PORT harus 1-65535, dapat %d", e.NodaraRESTPort)
		}
		if e.NodaraPollActiveSec <= 0 || e.NodaraPollActiveMaxSec < e.NodaraPollActiveSec {
			return fmt.Errorf("interval polling Modul 11 invalid: aktif %d, maks %d", e.NodaraPollActiveSec, e.NodaraPollActiveMaxSec)
		}
		if e.NodaraDownPercent < 1 || e.NodaraDownPercent > 100 || e.NodaraWarnPercent < 1 ||
			e.NodaraWarnPercent > 100 || e.NodaraWarnPercent >= e.NodaraDownPercent {
			return fmt.Errorf("persen status Modul 11 invalid: warn %d, down %d", e.NodaraWarnPercent, e.NodaraDownPercent)
		}
		if (e.TelegramBotToken != "") != (e.TelegramChatID != "") {
			return fmt.Errorf("TELEGRAM_BOT_TOKEN dan TELEGRAM_CHAT_ID wajib terisi berpasangan")
		}
		if e.MonitoringDemo && e.IsProduction() {
			return fmt.Errorf("MONITORING_DEMO=true ditolak boot di production")
		}
		if e.FeatureONUReboot && !e.FeatureOLTSNMP {
			return fmt.Errorf("FEATURE_ONU_REBOOT=true wajib FEATURE_OLT_SNMP=true")
		}
	}
	return nil
}

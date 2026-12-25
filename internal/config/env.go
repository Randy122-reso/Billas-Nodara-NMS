// Package config memuat loader environment + Validate() (Bab 10).
// Prinsip: env tidak dikenal diabaikan; env dikenal dengan nilai invalid
// adalah error boot yang menyebut nama env.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Env menyimpan seluruh konfigurasi v1.0 tahap 1 + Modul 9 (BurstCalc).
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

	// Flag modul tahap berikutnya; hanya dibaca untuk /ready dan menu.
	BurstCalcRequirePassword bool
	BurstCalcMaxPresets      int
	BurstCalcTargetCacheSec  int
	FeatureWebhookSimulator  bool
	FeatureAPITester         bool
	FeatureBurstCalc         bool
	FeatureBurstCalcApply    bool
	FeatureNodara            bool
	FeatureZeroTier          bool
	ZeroTierAllowedSources   []string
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

	e.FeatureWebhookSimulator = getBool(m, "FEATURE_WEBHOOK_SIMULATOR", false)
	e.FeatureAPITester = getBool(m, "FEATURE_API_TESTER", false)
	e.FeatureBurstCalc = getBool(m, "FEATURE_BURSTCALC", true)
	e.FeatureBurstCalcApply = getBool(m, "FEATURE_BURSTCALC_APPLY", false)
	e.FeatureNodara = getBool(m, "FEATURE_NODARA", true)
	e.FeatureZeroTier = getBool(m, "FEATURE_ZEROTIER_REMOTE", false)
	e.ZeroTierAllowedSources = getList(m, "ZEROTIER_REMOTE_ALLOWED_SOURCES", nil)

	return e
}

// IsProduction true saat APP_ENV=production.
func (e *Env) IsProduction() bool { return e.AppEnv == "production" }

// Validate memeriksa kombinasi env yang wajib (kontrak Bab 10 dan 16).
// APP_DEBUG=true di production ditolak boot.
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
	return nil
}

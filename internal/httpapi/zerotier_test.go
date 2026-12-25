package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

// zerotierEnv env lengkap untuk test guard Modul 10 (Lampiran D18).
func zerotierEnv(flagOn bool) *config.Env {
	return &config.Env{
		EncryptionKey:           make([]byte, 32),
		PosterBrand:             "R.NET WIFI",
		WifiBrandName:           "RTRWNET",
		FeatureZeroTier:         flagOn,
		ZeroTierRemoteHost:      "10.2.187.15",
		ZeroTierRemotePort:      8081,
		ZeroTierSessionMaxAge:   28800,
		ZeroTierAllowedSources:  []string{"10.2.187.20/32"},
		FeatureBurstCalc:        true,
		FeatureBurstCalcApply:   false,
		FeatureWebhookSimulator: false,
		FeatureAPITester:        false,
		FeatureNodara:           false,
	}
}

// newZTHandler menyusun Handler dengan DB nyata di tmpdir.
func newZTHandler(t *testing.T, env *config.Env) *Handler {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir + "/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	dom := domain.NewService(db, env)
	render, err := web.NewRenderer(env.PosterBrand, env.WifiBrandName)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}
	return NewHandler(db, env, dom, &session.Store{DB: db.Write}, render, false)
}

// ztRequest request dari source IP ZeroTier dengan host router ter-pin.
func ztRequest(method, path string, sourceIP string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = sourceIP + ":51234"
	r.Host = "10.2.187.15:8081"
	return r
}

// D18: flag OFF membuat request ZeroTier 403 walaupun rule DNAT enabled;
// flag ON hanya mengizinkan admin, health, dan static; member lain 403;
// webhook dari ZeroTier 403.
func TestZeroTierGuard(t *testing.T) {
	// 1. Flag OFF: request dari source allowlist tetap 403.
	h := newZTHandler(t, zerotierEnv(false))
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("GET", "/admin/login", "10.2.187.20"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("flag OFF /admin/login: got %d want 403", w.Code)
	}

	// 2. Flag OFF: webhook dari source allowlist juga 403.
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("POST", "/api/webhook/tripay", "10.2.187.20"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("flag OFF webhook: got %d want 403", w.Code)
	}

	// 3. Flag ON: login boleh dari source allowlist.
	h = newZTHandler(t, zerotierEnv(true))
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("GET", "/admin/login", "10.2.187.20"))
	if w.Code != http.StatusOK {
		t.Fatalf("flag ON /admin/login: got %d want 200, body: %.200s", w.Code, w.Body.String())
	}

	// 4. Flag ON: /health boleh.
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("GET", "/health", "10.2.187.20"))
	if w.Code != http.StatusOK {
		t.Fatalf("flag ON /health: got %d want 200", w.Code)
	}

	// 5. Flag ON: member lain (di luar allowlist) ditolak 403.
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("GET", "/admin/login", "10.2.187.99"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("member lain /admin/login: got %d want 403", w.Code)
	}

	// 6. Flag ON: webhook dari source allowlist tetap 403 (bukan jalur provider).
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("POST", "/api/webhook/tripay", "10.2.187.20"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("flag ON webhook: got %d want 403", w.Code)
	}

	// 7. Flag ON: portal pelanggan ditolak dari ZeroTier.
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, ztRequest("GET", "/portal/login", "10.2.187.20"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("flag ON portal: got %d want 403", w.Code)
	}

	// 8. Source allowlist dengan host yang salah (bukan host ter-pin) tidak
	// diklasifikasi zerotier; dari privat LAN dianggap lan dan login tetap
	// tampil (jalur LAN admin tetap ada).
	w = httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/admin/login", nil)
	r.RemoteAddr = "10.2.187.20:51234"
	r.Host = "192.168.88.5:8080"
	h.Routes().ServeHTTP(w, r)
	if w.Code == http.StatusForbidden {
		t.Fatalf("host beda tidak boleh dianggap jalur ZeroTier: got 403")
	}
}

// Classification tests: CIDR allowlist + host match + lan fallback.
func TestZeroTierClassify(t *testing.T) {
	env := zerotierEnv(true)
	r := ztRequest("GET", "/admin/login", "10.2.187.20")
	if got := ClassifyIngress(r, env); got != IngressZeroTier {
		t.Fatalf("harus zerotier, dapat %s", got)
	}
	// Host beda: bukan zerotier (lan karena privat).
	r2 := httptest.NewRequest("GET", "/admin/login", nil)
	r2.RemoteAddr = "10.2.187.20:51234"
	r2.Host = "billing.example.com"
	if got := ClassifyIngress(r2, env); got == IngressZeroTier {
		t.Fatal("host publik tidak boleh diklasifikasi zerotier")
	}
	// Member lain: lan.
	r3 := ztRequest("GET", "/admin/login", "10.2.187.99")
	if got := ClassifyIngress(r3, env); got != IngressLAN {
		t.Fatalf("member lain harus lan, dapat %s", got)
	}
	// allowlist /32 persis tetap didukung.
	env2 := zerotierEnv(true)
	env2.ZeroTierAllowedSources = []string{"10.2.187.20"}
	if got := ClassifyIngress(ztRequest("GET", "/admin/login", "10.2.187.20"), env2); got != IngressZeroTier {
		t.Fatalf("/32 persis harus zerotier, dapat %s", got)
	}
}

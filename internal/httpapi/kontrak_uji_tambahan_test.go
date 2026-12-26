package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

// TestCSRFTokenSalahDitolak: POST dengan _csrf salah harus 403 walaupun
// session valid (checklist 18.1: CSRF).
func TestCSRFTokenSalahDitolak(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	if _, err := ts.svc.Users.Create(ctx, "admin", "Admin", "admin", "password-admin-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}
	j := newJar()
	res, _, _ := j.request("POST", ts.ts.URL+"/admin/login",
		strings.NewReader("username=admin&password=password-admin-kuat"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	// _csrf asing dengan session sah -> 403.
	res, _, _ = j.request("POST", ts.ts.URL+"/admin/customers",
		strings.NewReader("action=create&customer_code=PLG-9&full_name=X&_csrf=token-asing"),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 403 {
		t.Fatalf("CSRF salah = %d, harapkan 403", res.StatusCode)
	}
}

// TestRateLimitLoginSalah: percobaan login gagal beruntun kena rate limit 429
// (checklist 18.1: rate limit).
func TestRateLimitLoginSalah(t *testing.T) {
	ts := newTestServer(t)
	j := newJar()
	var last int
	for i := 0; i < 8; i++ {
		res, _, _ := j.request("POST", ts.ts.URL+"/admin/login",
			strings.NewReader("username=admin&password=salah-banget"),
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		last = res.StatusCode
		if last == http.StatusTooManyRequests {
			return // rate limit ditegakkan sebelum habis 8 percobaan
		}
	}
	t.Fatalf("8 percobaan gagal tanpa 429 (terakhir %d)", last)
}

// TestSessionKedaluwarsaDitolakDanDibersihkan: session dengan TTL lewat
// ditolak dan dibersihkan CleanupExpired (checklist 18.1: session expire).
func TestSessionKedaluwarsaDitolakDanDibersihkan(t *testing.T) {
	ts := newTestServer(t)
	store := &session.Store{DB: ts.svc.DB.Write}
	ctx := context.Background()
	token, _, _, err := store.Create(ctx, "admin", 1, "lan", "10.0.0.1", "uji", -1*time.Minute)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// CleanupExpired menghapus baris kedaluwarsa dari database.
	n, err := store.CleanupExpired(ctx)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if n < 1 {
		t.Fatalf("cleanup harus menghapus minimal 1 baris, dapat %d", n)
	}
	// Get menolak token kedaluwarsa (dan membersihkan sisa barisnya).
	if _, err := store.Get(ctx, token); err == nil {
		t.Fatalf("session kedaluwarsa harus ditolak")
	}
}

// newHSTSHandler handler mandiri untuk test header per ingress.
func newHSTSHandler(t *testing.T) *Handler {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	env := testEnv(dbPath)
	svc := domain.NewService(db, env)
	render, err := web.NewRenderer(env.PosterBrand, env.WifiBrandName)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}
	return NewHandler(db, env, svc, &session.Store{DB: db.Write}, render, false)
}

// TestHSTSPeringress: HSTS dikirim untuk ingress publik dan tidak dikirim di
// LAN maupun ZeroTier HTTP (kontrak 16.2, checklist 18.1 klasifikasi ingress).
func TestHSTSPeringress(t *testing.T) {
	h := newHSTSHandler(t)

	// Ingress publik: source IP publik.
	req := httptest.NewRequest("GET", "/health", nil)
	req.RemoteAddr = "203.0.113.9:44444"
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("/health publik: %d", w.Code)
	}
	if got := w.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatalf("ingress publik harus mengirim HSTS")
	}

	// Ingress ZeroTier: tidak ada HSTS di HTTP privat.
	w2 := httptest.NewRecorder()
	h.Routes().ServeHTTP(w2, ztRequest("GET", "/health", "10.2.187.20"))
	if w2.Code != http.StatusOK {
		t.Fatalf("/health ZeroTier: %d", w2.Code)
	}
	if got := w2.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("ingress ZeroTier tidak boleh mengirim HSTS, dapat %q", got)
	}

	// Ingress LAN: tidak ada HSTS.
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/health", nil)
	req3.RemoteAddr = "192.168.88.10:50000"
	h.Routes().ServeHTTP(w3, req3)
	if got := w3.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("ingress LAN tidak boleh mengirim HSTS, dapat %q", got)
	}
}

// TestRouteTerlarangZeroTier: route webhook dan portal ditolak dari jalur
// ZeroTier walaupun flag ON dan source allowlist (sudah sebagian di
// TestZeroTierGuard; di sini ditegaskan cron dan captive).
func TestRouteTerlarangZeroTierTambahan(t *testing.T) {
	h := newZTHandler(t, zerotierEnv(true))
	for _, path := range []string{"/captive/login", "/api/cron/run", "/portal/pay"} {
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, ztRequest("GET", path, "10.2.187.20"))
		if w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
			t.Fatalf("%s dari ZeroTier = %d, harapkan 403 (atau 404 bila route tidak ada)", path, w.Code)
		}
	}
}

// TestFlagApplyOFF403: FEATURE_BURSTCALC_APPLY=false menjawab 403 untuk apply
// dan restore; kalkulator tetap jalan (checklist 18.2 flag apply).
func TestFlagApplyOFF403(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	if _, err := ts.svc.Users.Create(ctx, "admin", "Admin", "admin", "password-admin-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}
	j := newJar()
	res, _, _ := j.request("POST", ts.ts.URL+"/admin/login",
		strings.NewReader("username=admin&password=password-admin-kuat"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	ts.env.FeatureBurstCalc = true
	ts.env.FeatureBurstCalcApply = false

	// Kalkulator (POST calc) tetap diterima (butuh CSRF dari halaman).
	resPage, body, _ := j.request("GET", ts.ts.URL+"/admin/burst", nil, nil)
	if resPage.StatusCode != 200 {
		t.Fatalf("halaman burst = %d", resPage.StatusCode)
	}
	csrf := extractCSRF(t, body)
	form := "snippet_name=uji-flag&service_type=any&upload_max_kbps=5000&upload_burst_ratio_pct=200" +
		"&download_max_kbps=10000&download_burst_ratio_pct=200&threshold_pct=75&limit_at_pct=50" +
		"&burst_time_sec=8&priority=8&_csrf=" + csrf
	resCalc, _, _ := j.request("POST", ts.ts.URL+"/admin/burst/calc",
		strings.NewReader(form), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resCalc.StatusCode == http.StatusForbidden {
		t.Fatalf("kalkulator tidak boleh kena guard apply OFF (dapat 403)")
	}

	// Apply dengan flag OFF: 403 JSON dari guardBurstApply.
	formApply := "snippet_name=uji&target_kind=ppp_profile&target_router_os_id=1&router_id=1&_csrf=" + csrf
	resApply, _, _ := j.request("POST", ts.ts.URL+"/admin/burst/apply",
		strings.NewReader(formApply), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resApply.StatusCode != http.StatusForbidden {
		t.Fatalf("apply flag OFF = %d, harapkan 403", resApply.StatusCode)
	}
	// Restore dengan flag OFF juga 403.
	resRestore, _, _ := j.request("POST", ts.ts.URL+"/admin/burst/restore/1",
		strings.NewReader("_csrf="+csrf), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resRestore.StatusCode != http.StatusForbidden {
		t.Fatalf("restore flag OFF = %d, harapkan 403", resRestore.StatusCode)
	}
}

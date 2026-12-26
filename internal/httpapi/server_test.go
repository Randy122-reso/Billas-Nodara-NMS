package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

// testEnv mengembalikan env uji development.
func testEnv(dbPath string) *config.Env {
	key, _ := support.KeyFromBase64("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	return &config.Env{
		AppEnv: "development", AppURL: "http://test.local", DBPath: dbPath,
		SessionSecret: []byte("session-secret-uji-32-byte-panjang!"),
		EncryptionKey: key,
		CronEnabled:   true, CronToken: "cron-token-uji",
		QrisStaticEnabled:    true,
		QrisStaticPayload:    domainTestPayload(),
		QrisStaticUniqueCode: true,
		QrisDynamicPoster:    true, PosterBrand: "R.NET WIFI",
		PosterShowNMID: true, PosterShowBase: true, PosterShowUnique: true,
		PosterLogo:            "/assets/rnet.svg",
		QrisFixedCodeMin:      1,
		QrisFixedCodeMax:      999,
		QrisQuarantineDays:    90,
		QrisClaimEnabled:      true,
		CronGraceIsolirDays:   3,
		ServiceGuaranteeDays:  3,
		WifiPasswordLen:       8,
		WifiAllowedSSIDs:      []string{"RTRWNET"},
		WifiBrandName:         "RTRWNET",
		PaymentFallbackChain:  []string{"qris_static"},
		PaymentDefaultGateway: "qris_static",
		RetryIntervalSec:      60,
		RetryMaxAttempts:      10,
		RetryBackoffBaseS:     60,
		CronInvSec: map[string]int{"invoices": 86400, "isolir": 86400, "vouchers": 300,
			"order_expire": 900, "invoice_expire": 900, "backup": 86400, "logs": 86400, "captive_sessions": 900},
	}
}

// domainTestPayload payload QRIS uji CRC valid (pola Lampiran B).
func domainTestPayload() string {
	add := func(body *string, tag, val string) {
		*body += tag + twoDigitTest(len(val)) + val
	}
	body := ""
	add(&body, "00", "01")
	add(&body, "01", "11")
	add(&body, "26", "0014ID.CO.QRIS.WWW01181234567890123456")
	add(&body, "51", "000736012340215"+"ID1020304050601")
	add(&body, "52", "5311")
	add(&body, "53", "360")
	add(&body, "58", "ID")
	add(&body, "59", "WARUNG UJI CITA")
	add(&body, "60", "JAKARTA PUSAT")
	add(&body, "61", "10110")
	add(&body, "62", "0503Uji123")
	return body + "6304" + crcTest(body+"6304")
}

func twoDigitTest(n int) string {
	return fmt.Sprintf("%02d", n)
}

func crcTest(data string) string {
	crc := uint16(0xFFFF)
	for _, b := range []byte(data) {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc = crc << 1
			}
		}
	}
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[crc>>12&0xF], digits[crc>>8&0xF], digits[crc>>4&0xF], digits[crc&0xF]})
}

// newTestServer membangun server HTTP uji lengkap.
type testServer struct {
	t      *testing.T
	ts     *httptest.Server
	svc    *domain.Service
	env    *config.Env
	client *http.Client
}

func newTestServer(t *testing.T) *testServer {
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
	sess := &session.Store{DB: db.Write}
	render, err := web.NewRenderer(env.PosterBrand, env.WifiBrandName)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}
	h := NewHandler(db, env, svc, sess, render, false)
	ts := httptest.NewServer(h.Routes())
	t.Cleanup(ts.Close)
	return &testServer{t: t, ts: ts, svc: svc, env: env, client: ts.Client()}
}

// req helper dengan cookie jar sederhana per test.
type jar struct {
	cookies map[string]string
	client  *http.Client
}

func newJar() *jar {
	return &jar{
		cookies: map[string]string{},
		client: &http.Client{
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse // tidak mengikuti redirect
			},
		},
	}
}

func (j *jar) request(method, url string, body io.Reader, headers map[string]string) (*http.Response, string, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, "", err
	}
	for k, v := range j.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := j.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	for _, ck := range res.Cookies() {
		if ck.Value != "" {
			j.cookies[ck.Name] = ck.Value
		} else {
			delete(j.cookies, ck.Name)
		}
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return res, string(b), nil
}

// TestHealthReadySecurityHeaders kontrak: health ok, ready ready, header 16.2.
func TestHealthReadySecurityHeaders(t *testing.T) {
	ts := newTestServer(t)
	j := newJar()

	res, body, err := j.request("GET", ts.ts.URL+"/health", nil, nil)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("health: %v %d", err, res.StatusCode)
	}
	if !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("health body: %s", body)
	}

	res, body, _ = j.request("GET", ts.ts.URL+"/ready", nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("ready status = %d body %s", res.StatusCode, body)
	}
	var ready map[string]any
	_ = json.Unmarshal([]byte(body), &ready)
	if ready["qris_nmid_masked"] == "" {
		t.Fatalf("ready NMID masked kosong: %s", body)
	}
	if strings.Contains(body, "ID1020304050601") {
		t.Fatalf("payload penuh/NMID asli bocor di /ready")
	}
	// Security header persis §16.2.
	csp := res.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' data:") {
		t.Fatalf("CSP img-src data: hilang")
	}
	if res.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q", res.Header.Get("X-Frame-Options"))
	}
	// Ingress LAN (httptest dari loopback): HSTS tidak dikirim (kontrak 16.2
	// hanya publik dan Tailscale HTTPS).
	if res.Header.Get("Strict-Transport-Security") != "" {
		t.Fatalf("HSTS tidak boleh dikirim di ingress LAN")
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("halaman HTML wajib no-store")
	}
}

// TestAdminLoginCSRFAlur: login admin, CSRF, dashboard.
func TestAdminLoginCSRFAlur(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	if _, err := ts.svc.Users.Create(ctx, "admin", "Admin", "admin", "password-admin-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}
	j := newJar()

	// Login gagal: pesan umum.
	res, _, _ := j.request("POST", ts.ts.URL+"/admin/login",
		strings.NewReader("username=admin&password=salah"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("login gagal harus redirect, dapat %d", res.StatusCode)
	}

	// Login sukses.
	res, _, _ = j.request("POST", ts.ts.URL+"/admin/login",
		strings.NewReader("username=admin&password=password-admin-kuat"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("login sukses harus 303, dapat %d", res.StatusCode)
	}
	if j.cookies["billas_session"] == "" {
		t.Fatalf("cookie session tidak diset")
	}

	// Dashboard 200.
	res, body, _ := j.request("GET", ts.ts.URL+"/admin/dashboard", nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("dashboard = %d %s", res.StatusCode, body)
	}

	// POST tanpa CSRF -> 403.
	res, _, _ = j.request("POST", ts.ts.URL+"/admin/customers",
		strings.NewReader("action=create&customer_code=PLG-1&full_name=Budi"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 403 {
		t.Fatalf("POST tanpa CSRF = %d, harapkan 403", res.StatusCode)
	}

	// Ambil CSRF dari halaman, buat customer.
	res, body, _ = j.request("GET", ts.ts.URL+"/admin/customers", nil, nil)
	csrf := extractCSRF(t, body)
	form := fmt.Sprintf("action=create&customer_code=PLG-1&full_name=Budi&_csrf=%s", csrf)
	res, _, _ = j.request("POST", ts.ts.URL+"/admin/customers",
		strings.NewReader(form), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("create customer = %d", res.StatusCode)
	}

	// Action tidak dikenal 400.
	form = "action=hack&customer_code=X&full_name=Y&_csrf=" + csrf
	res, _, _ = j.request("POST", ts.ts.URL+"/admin/customers",
		strings.NewReader(form), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 400 {
		t.Fatalf("action tidak dikenal = %d, harapkan 400", res.StatusCode)
	}
}

func extractCSRF(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, `name="_csrf" value="`)
	if i < 0 {
		t.Fatalf("csrf tidak ada di halaman")
	}
	rest := body[i+len(`name="_csrf" value="`):]
	j := strings.Index(rest, `"`)
	return rest[:j]
}

// TestOrderPayFlowHotspot: pay create -> status polling -> webhook paid ->
// voucher. Webhook dobel tidak membuat voucher kedua (D10).
func TestOrderPayFlowHotspot(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	months := int64(1)
	dur := int64(1)
	pkgID, err := ts.svc.Packages.Create(ctx, domain.PackageForm{
		Code: "HS-1H", Name: "Hotspot 1 Hari", ServiceType: "hotspot",
		PriceIDR: 15000, DurationDays: &dur,
	}, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = months

	j := newJar()
	body := fmt.Sprintf(`{"package_id":%d,"gateway":"qris_static"}`, pkgID)
	res, respBody, err := j.request("POST", ts.ts.URL+"/api/pay/create",
		strings.NewReader(body), map[string]string{"Content-Type": "application/json"})
	if err != nil || res.StatusCode != 201 {
		t.Fatalf("pay create: %d %s %v", res.StatusCode, respBody, err)
	}
	var created map[string]any
	_ = json.Unmarshal([]byte(respBody), &created)
	orderToken := created["order_id"].(string)
	if created["payable_amount"].(float64) <= 15000 {
		t.Fatalf("payable harus > harga (kode unik 101-999): %v", created["payable_amount"])
	}
	qr := created["qr_string"].(string)
	if !strings.Contains(qr, "540") {
		t.Fatalf("qr_string tidak memuat nominal terkunci: %s", qr)
	}

	// Rate limit: 10/menit per IP; buat sampai 429.
	for i := 0; i < 12; i++ {
		res, _, _ = j.request("POST", ts.ts.URL+"/api/pay/create",
			strings.NewReader(body), map[string]string{"Content-Type": "application/json"})
		if res.StatusCode == 429 {
			break
		}
	}
	if res.StatusCode != 429 {
		t.Fatalf("rate limit tidak aktif (harapkan 429), terakhir %d", res.StatusCode)
	}

	// Cari merchant_ref untuk webhook.
	var merchantRef string
	if err := ts.svc.DB.Read.QueryRow(`SELECT merchant_ref FROM payment_transactions
		WHERE order_id=(SELECT id FROM orders WHERE public_token=?)`, orderToken).Scan(&merchantRef); err != nil {
		t.Fatal(err)
	}

	// Webhook Tripay valid (HMAC dengan private key env) untuk order pertama.
	tripayKey := "private-key-uji"
	ts.env.TripayPrivateKey = tripayKey
	raw := fmt.Sprintf(`{"reference":"TRX-1","merchant_ref":%q,"status":"PAID","total_amount":%v}`,
		merchantRef, created["payable_amount"])
	sig := support.HMACSHA256Hex([]byte(tripayKey), []byte(raw))
	res, respBody, _ = j.request("POST", ts.ts.URL+"/api/webhook/tripay",
		strings.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Callback-Signature": sig})
	if res.StatusCode != 200 || !strings.Contains(respBody, `"ok"`) {
		t.Fatalf("webhook: %d %s", res.StatusCode, respBody)
	}

	// Status order paid + voucher_url.
	res, respBody, _ = j.request("GET", ts.ts.URL+"/api/pay/status/"+orderToken, nil, nil)
	if !strings.Contains(respBody, `"status":"paid"`) {
		t.Fatalf("status belum paid: %s", respBody)
	}
	if !strings.Contains(respBody, "/voucher/"+orderToken) {
		t.Fatalf("voucher_url tidak ada: %s", respBody)
	}

	// Halaman voucher menampilkan password.
	res, respBody, _ = j.request("GET", ts.ts.URL+"/voucher/"+orderToken, nil, nil)
	if res.StatusCode != 200 || !strings.Contains(respBody, "Voucher") {
		t.Fatalf("halaman voucher: %d", res.StatusCode)
	}

	// Webhook dobel (event sama): tetap 200, voucher tetap 1.
	res, respBody, _ = j.request("POST", ts.ts.URL+"/api/webhook/tripay",
		strings.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Callback-Signature": sig})
	if res.StatusCode != 200 {
		t.Fatalf("webhook dobel: %d %s", res.StatusCode, respBody)
	}
	var voucherCount int
	if err := ts.svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM vouchers
		WHERE order_id=(SELECT id FROM orders WHERE public_token=?)`, orderToken).Scan(&voucherCount); err != nil {
		t.Fatal(err)
	}
	if voucherCount != 1 {
		t.Fatalf("webhook dobel membuat voucher %d kali", voucherCount)
	}

	// Webhook signature salah: 401 invalid_signature.
	res, respBody, _ = j.request("POST", ts.ts.URL+"/api/webhook/tripay",
		strings.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Callback-Signature": "deadbeef"})
	if res.StatusCode != 401 || !strings.Contains(respBody, "invalid_signature") {
		t.Fatalf("signature salah = %d %s", res.StatusCode, respBody)
	}
}

// TestWebhookMismatchTidakLunas: nominal tidak cocok tidak auto-lunas (12.5 #6).
func TestWebhookMismatchTidakLunas(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	pkg := seedTestPackage(t, ts.svc, 150000)
	c := seedTestCustomer(t, ts.svc, pkg)
	if _, err := ts.svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatal(err)
	}
	start, end := ts.svc.Invoices.NextPeriod(ctx, c)
	inv, err := ts.svc.Invoices.Create(ctx, c.ID, pkg.PriceIDR, start, end, start, "manual", "system", 0, "")
	if err != nil {
		t.Fatal(err)
	}

	// Buat transaksi invoice untuk merchant ref (gateway qris_static invoice).
	merchantRef, _ := support.RandomHex(4)
	merchantRef = "BLS-" + support.HariIniStr() + "-" + merchantRef
	if _, err := ts.svc.DB.Write.Exec(`INSERT INTO payment_transactions
		(provider,merchant_ref,invoice_id,amount,status,created_at,updated_at)
		VALUES('tripay',?,?,?, 'pending',?,?)`,
		merchantRef, inv.ID, inv.PayableAmount, support.NowStr(), support.NowStr()); err != nil {
		t.Fatal(err)
	}

	// Webhook nominal salah (149000 untuk invoice 150015) -> mismatch.
	ts.env.TripayPrivateKey = "k-uji"
	raw := fmt.Sprintf(`{"reference":"TRX-9","merchant_ref":%q,"status":"PAID","total_amount":149000}`, merchantRef)
	sig := support.HMACSHA256Hex([]byte("k-uji"), []byte(raw))
	j := newJar()
	res, _, _ := j.request("POST", ts.ts.URL+"/api/webhook/tripay",
		strings.NewReader(raw), map[string]string{"X-Callback-Signature": sig})
	if res.StatusCode != 200 {
		t.Fatalf("webhook mismatch status: %d", res.StatusCode)
	}
	var status string
	if err := ts.svc.DB.Read.QueryRow(`SELECT status FROM invoices WHERE id=?`, inv.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "unpaid" {
		t.Fatalf("invoice otomatis lunas oleh nominal mismatch!")
	}
	after, _ := ts.svc.Customers.GetByID(ctx, c.ID)
	if after.PaidUntil.Valid && after.PaidUntil.String != "" {
		t.Fatalf("paid_until berubah oleh webhook mismatch")
	}
}

func seedTestPackage(t *testing.T, svc *domain.Service, price int64) *domain.Package {
	t.Helper()
	months := int64(1)
	id, err := svc.Packages.Create(context.Background(), domain.PackageForm{
		Code:               fmt.Sprintf("PKG-%d-%d", price, time.Now().UnixNano()),
		Name:               "PPPoE Uji",
		ServiceType:        "pppoe",
		PriceIDR:           price,
		BillingPeriodMonth: &months,
	}, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := svc.Packages.GetByID(context.Background(), id)
	return p
}

func seedTestCustomer(t *testing.T, svc *domain.Service, pkg *domain.Package) *domain.Customer {
	t.Helper()
	anchor := int64(15)
	id, err := svc.Customers.Create(context.Background(), domain.CustomerForm{
		CustomerCode:  fmt.Sprintf("PLG-%d", time.Now().UnixNano()%100000),
		FullName:      "Budi",
		PppoeUsername: fmt.Sprintf("budi-%d", time.Now().UnixNano()%100000),
		PackageID:     &pkg.ID,
		AnchorDay:     &anchor,
	}, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := svc.Customers.GetByID(context.Background(), id)
	return c
}

// TestPortalClaim404DataOrangLain: invoice pelanggan lain menjawab 404 (Bab 13),
// claim milik sendiri jalan dan rate limit 5 per jam (16.1).
func TestPortalClaim404DataOrangLain(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	pkg := seedTestPackage(t, ts.svc, 150000)
	a := seedTestCustomer(t, ts.svc, pkg)
	b := seedTestCustomer(t, ts.svc, pkg)
	if err := ts.svc.Customers.SetPortalPassword(ctx, a.ID, "portal-a-8x", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := ts.svc.Customers.SetPortalPassword(ctx, b.ID, "portal-b-8y", 0, ""); err != nil {
		t.Fatal(err)
	}
	// Invoice milik B.
	startB, endB := ts.svc.Invoices.NextPeriod(ctx, b)
	invB, err := ts.svc.Invoices.Create(ctx, b.ID, pkg.PriceIDR, startB, endB, startB, "manual", "system", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	// Invoice milik A.
	startA, endA := ts.svc.Invoices.NextPeriod(ctx, a)
	invA, err := ts.svc.Invoices.Create(ctx, a.ID, pkg.PriceIDR, startA, endA, startA, "manual", "system", 0, "")
	if err != nil {
		t.Fatal(err)
	}

	j := newJar()
	res, _, err := j.request("POST", ts.ts.URL+"/portal/login",
		strings.NewReader(fmt.Sprintf("identifier=%s&password=portal-a-8x", a.CustomerCode)),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil || res.StatusCode != 303 {
		t.Fatalf("login portal: %d %v", res.StatusCode, err)
	}

	// Data pelanggan lain: 404, bukan 403 (kontrak Bab 13).
	res, _, _ = j.request("GET", ts.ts.URL+"/portal/invoice/"+itoaTest(invB.ID), nil, nil)
	if res.StatusCode != 404 {
		t.Fatalf("invoice orang lain = %d, harapkan 404", res.StatusCode)
	}

	// Claim milik sendiri: 303 redirect sukses.
	res, _, _ = j.request("POST", ts.ts.URL+"/portal/invoice/"+itoaTest(invA.ID)+"/claim-paid",
		strings.NewReader("_csrf="+extractCSRF(t, bodyOf(t, j, ts.ts.URL+"/portal/check"))),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if res.StatusCode != 303 {
		t.Fatalf("claim sendiri = %d", res.StatusCode)
	}

	// Rate limit claim 5 per jam: percobaan berikutnya sampai 429.
	for i := 0; i < 6; i++ {
		res, _, _ = j.request("POST", ts.ts.URL+"/portal/invoice/"+itoaTest(invA.ID)+"/claim-paid",
			strings.NewReader("_csrf="+extractCSRF(t, bodyOf(t, j, ts.ts.URL+"/portal/check"))),
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if res.StatusCode == 429 {
			break
		}
	}
	if res.StatusCode != 429 {
		t.Fatalf("claim rate limit tidak aktif, terakhir %d", res.StatusCode)
	}
}

func bodyOf(t *testing.T, j *jar, url string) string {
	t.Helper()
	_, body, err := j.request("GET", url, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func itoaTest(n int64) string {
	return fmt.Sprintf("%d", n)
}

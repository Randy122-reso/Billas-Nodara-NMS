package domain

import (
	"context"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/burst"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// ---------------------------------------------------------------------------
// Alokasi saldo §12.4 (checklist 18.1: bayar kurang jadi saldo, bayar pas,
// bayar lebih jadi prepaid, 12 periode maksimal, saldo tidak negatif).
// ---------------------------------------------------------------------------

// alokCounter kode pelanggan unik per test run (kode harus huruf besar/angka/hubung).
var alokCounter int

func alokasiCustomer(t *testing.T, svc *Service) *Customer {
	t.Helper()
	alokCounter++
	pkg := seedPaketPPPoE(t, svc, 150000)
	return seedCustomer(t, svc, "ALOK"+fmt.Sprint(alokCounter), pkg)
}

func alokasiJalankan(t *testing.T, svc *Service, custID, amount int64) {
	t.Helper()
	ctx := context.Background()
	tx, err := svc.DB.Write.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if err := svc.PaymentAccts.allocatePersistent(ctx, tx, custID, amount, "tripay", "ref-uji"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("allocatePersistent: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func saldoCustomer(t *testing.T, svc *Service, custID int64) int64 {
	t.Helper()
	var saldo int64
	if err := svc.DB.Read.QueryRow(`SELECT balance_idr FROM customers WHERE id=?`, custID).Scan(&saldo); err != nil {
		t.Fatal(err)
	}
	return saldo
}

// Bayar kurang dari base_amount: invoice tidak lunas sebagian, sisa jadi saldo.
func TestAlokasiSaldoBayarKurangJadiSaldo(t *testing.T) {
	svc, _ := newTestService(t)
	c := alokasiCustomer(t, svc)
	inv := mustInvoice(t, svc, c)
	alokasiJalankan(t, svc, c.ID, 50000)
	if got := saldoCustomer(t, svc, c.ID); got != 50000 {
		t.Errorf("saldo = %d, harapkan 50000", got)
	}
	var status string
	if err := svc.DB.Read.QueryRow(`SELECT status FROM invoices WHERE id=?`, inv.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "unpaid" {
		t.Errorf("invoice = %s, harapkan unpaid (tidak lunas sebagian)", status)
	}
}

// Bayar pas base_amount: invoice lunas, saldo 0.
func TestAlokasiSaldoBayarPas(t *testing.T) {
	svc, _ := newTestService(t)
	c := alokasiCustomer(t, svc)
	inv := mustInvoice(t, svc, c)
	alokasiJalankan(t, svc, c.ID, inv.BaseAmount)
	if got := saldoCustomer(t, svc, c.ID); got != 0 {
		t.Errorf("saldo = %d, harapkan 0", got)
	}
	var status string
	_ = svc.DB.Read.QueryRow(`SELECT status FROM invoices WHERE id=?`, inv.ID).Scan(&status)
	if status != "paid" {
		t.Errorf("invoice = %s, harapkan paid", status)
	}
	// Audit kredit dan debit tercatat (12.4 poin 5).
	var n int
	_ = svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM audit_trail WHERE entity_id=? AND action IN ('customer.balance_credited','customer.balance_debited')`, c.ID).Scan(&n)
	if n < 2 {
		t.Errorf("audit saldo = %d baris, harapkan minimal 2", n)
	}
}

// Bayar lebih: prepaid dibuat maksimal 12 periode dalam 1 pembayaran, sisanya
// tetap saldo, dan saldo tidak pernah negatif.
func TestAlokasiSaldo12PeriodeMaksimal(t *testing.T) {
	svc, _ := newTestService(t)
	c := alokasiCustomer(t, svc)     // tanpa invoice unpaid
	amount := int64(12)*150000 + 999 // 12 periode penuh + sisa
	alokasiJalankan(t, svc, c.ID, amount)
	var prepaid int
	if err := svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM invoices WHERE customer_id=? AND source='prepaid'`, c.ID).Scan(&prepaid); err != nil {
		t.Fatal(err)
	}
	if prepaid != 12 {
		t.Errorf("prepaid dibuat = %d, harapkan maksimal 12", prepaid)
	}
	saldo := saldoCustomer(t, svc, c.ID)
	if saldo != 999 {
		t.Errorf("saldo sisa = %d, harapkan 999", saldo)
	}
	if saldo < 0 {
		t.Errorf("saldo negatif terdeteksi: %d", saldo)
	}
}

// Kelebihan melebihi 12 periode: loop berhenti di 12, sisa besar tetap saldo
// dan tidak pernah negatif.
func TestAlokasiSaldoLebihDari12PeriodeSisaSaldo(t *testing.T) {
	svc, _ := newTestService(t)
	c := alokasiCustomer(t, svc)
	alokasiJalankan(t, svc, c.ID, 20*150000) // 20 periode
	var prepaid int
	_ = svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM invoices WHERE customer_id=? AND source='prepaid'`, c.ID).Scan(&prepaid)
	if prepaid > 12 {
		t.Errorf("prepaid = %d, melebihi batas 12", prepaid)
	}
	saldo := saldoCustomer(t, svc, c.ID)
	harap := int64(20-prepaid) * 150000
	if saldo != harap {
		t.Errorf("saldo sisa = %d, harapkan %d", saldo, harap)
	}
	if saldo < 0 {
		t.Errorf("saldo negatif: %d", saldo)
	}
}

// ---------------------------------------------------------------------------
// Isolir cron: skip garansi aktif; paid_until kosong tidak auto-isolir
// (checklist 18.1 markPaid/isolirDue).
// ---------------------------------------------------------------------------

func setKolomCustomer(t *testing.T, svc *Service, id int64, kolom, nilai string) {
	t.Helper()
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET `+kolom+`=? WHERE id=?`, nilai, id); err != nil {
		t.Fatal(err)
	}
}

func statusCustomer(t *testing.T, svc *Service, id int64) string {
	t.Helper()
	var st string
	if err := svc.DB.Read.QueryRow(`SELECT status FROM customers WHERE id=?`, id).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestIsolirSkipGaransiAktif(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "GARANSI", pkg)
	// paid_until lama jauh di bawah tenggang 3 hari (hari ini sistem nyata).
	setKolomCustomer(t, svc, c.ID, "paid_until", "2026-06-01")
	setKolomCustomer(t, svc, c.ID, "service_guaranteed_until", "2027-06-01")
	if _, err := svc.Cron.runIsolir(ctx); err != nil {
		t.Fatalf("runIsolir: %v", err)
	}
	if st := statusCustomer(t, svc, c.ID); st == "isolated" {
		t.Errorf("pelanggan ber-garansi aktif tidak boleh terisolir")
	}
}

func TestIsolirPaidUntilKosongTidakAutoIsolir(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "NOUNTIL", pkg)
	setKolomCustomer(t, svc, c.ID, "paid_until", "")
	setKolomCustomer(t, svc, c.ID, "service_guaranteed_until", "")
	if _, err := svc.Cron.runIsolir(ctx); err != nil {
		t.Fatalf("runIsolir: %v", err)
	}
	if st := statusCustomer(t, svc, c.ID); st != "active" {
		t.Errorf("paid_until kosong harus tetap active, dapat %s", st)
	}
}

func TestIsolirLewatTenggangTanpaGaransiTerisolir(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "ISOLIR", pkg)
	setKolomCustomer(t, svc, c.ID, "paid_until", "2026-06-01")
	setKolomCustomer(t, svc, c.ID, "service_guaranteed_until", "")
	if _, err := svc.Cron.runIsolir(ctx); err != nil {
		t.Fatalf("runIsolir: %v", err)
	}
	if st := statusCustomer(t, svc, c.ID); st != "isolated" {
		t.Errorf("lewat tenggang tanpa garansi harus isolated, dapat %s", st)
	}
	// Perintah pppoe_disable dan pppoe_kick masuk retry_queue.
	var jobs int
	_ = svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM retry_queue WHERE job_type IN ('pppoe_disable','pppoe_kick')`).Scan(&jobs)
	if jobs < 2 {
		t.Errorf("retry_queue = %d job, harapkan minimal 2", jobs)
	}
}

// ---------------------------------------------------------------------------
// Password captive/voucher: 8 karakter dari sumber acak kriptografis tanpa
// karakter ambigu 0O1lI (checklist 18.1).
// ---------------------------------------------------------------------------

// Alphabet voucher memang mengabaikan 0,O,1,l,I (kontrak 4.1: tanpa 0O1lI).
func TestVoucherPasswordTanpaKarakterAmbigu(t *testing.T) {
	for i := 0; i < 50; i++ {
		pw, err := voucherCode(8)
		if err != nil {
			t.Fatalf("voucherCode: %v", err)
		}
		if len(pw) != 8 {
			t.Fatalf("panjang password = %d, harapkan 8", len(pw))
		}
		for _, r := range pw {
			if strings.ContainsRune("0O1lI", r) {
				t.Fatalf("karakter ambigu %q di password %q", r, pw)
			}
			if !strings.ContainsRune(voucherAlphabet, r) {
				t.Fatalf("karakter %q di luar alphabet", r)
			}
		}
	}
	pw1, _ := voucherCode(8)
	pw2, _ := voucherCode(8)
	if pw1 == pw2 {
		t.Fatalf("dua password sama — bukan dari crypto/rand")
	}
}

func TestValidasiUsernameVoucherTanpaAmbigu(t *testing.T) {
	if support.ValidasiUsernameVoucher("budil0O") {
		t.Errorf("username memuat 0 O l I harus ditolak")
	}
	if support.ValidasiUsernameVoucher("budi23456789") {
		t.Errorf("huruf kecil i (ToUpper i = I) juga ambigu, harus ditolak")
	}
	if !support.ValidasiUsernameVoucher("bude789") {
		t.Errorf("username valid tanpa karakter ambigu harus diterima")
	}
	if support.ValidasiUsernameVoucher("abc") {
		t.Errorf("terlalu pendek harus ditolak")
	}
	if support.ValidasiUsernameVoucher("bude-spasi") {
		t.Errorf("tanda hubung bukan alfabet/angka harus ditolak")
	}
}

// ---------------------------------------------------------------------------
// CSV formula injection (checklist 18.1: CSV header dan formula injection).
// ---------------------------------------------------------------------------

func TestCSVCellFormulaInjection(t *testing.T) {
	cases := map[string]string{
		"=CMD(1)":        "'=CMD(1)",
		"+628123":        "'+628123",
		"-5":             "'-5",
		"@MACRO":         "'@MACRO",
		"budi,utama":     `"budi,utama"`,
		"kata \"kutip\"": `"kata ""kutip"""`,
		"baris\nbaru":    "\"baris\nbaru\"",
		"normal":         "normal",
		"":               "",
	}
	for in, want := range cases {
		if got := csvCell(in); got != want {
			t.Errorf("csvCell(%q) = %q, harapkan %q", in, got, want)
		}
	}
	// Export analytics punya header kolom (checklist: CSV header).
	svc, _ := newTestService(t)
	b, err := svc.Analytics.ExportCSV(context.Background(), "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if !strings.HasPrefix(string(b), "tanggal,") && !strings.Contains(strings.ToLower(string(b)), "tanggal") {
		t.Errorf("header CSV tidak ditemukan: %.80s", string(b))
	}
}

// ---------------------------------------------------------------------------
// Mesin status Modul 11 — kasus tabel yang belum teruji (checklist 18.1).
// ---------------------------------------------------------------------------

func TestHitungStatusEligibleNolAbu(t *testing.T) {
	st := HitungStatus(NodeInput{Eligible: 0, Online: 0, Offline: 0}, statusCfg())
	if st.Status != "abu" || st.PersenOffline != 0 {
		t.Fatalf("eligible 0 harus abu 0%%: %+v", st)
	}
}

func TestHitungStatusSatuDariSepuluhKuning(t *testing.T) {
	st := HitungStatus(NodeInput{Eligible: 10, Online: 9, Offline: 1}, statusCfg())
	if st.Status != "kuning" || st.PersenOffline != 10 {
		t.Fatalf("1 dari 10 harus kuning 10%%: %+v", st)
	}
}

func TestHitungStatusBurstSerentakDanBertahap(t *testing.T) {
	// 50 persen offline dalam jendela 120 detik -> label serentak.
	st := HitungStatus(NodeInput{Eligible: 4, Online: 2, Offline: 2, OfflineDalamBurst: 2}, statusCfg())
	if !st.Burst {
		t.Fatalf("2 dari 4 dalam burst harus berlabel serentak: %+v", st)
	}
	// Putus bertahap: di luar jendela atau di bawah 50 persen -> bukan serentak.
	st2 := HitungStatus(NodeInput{Eligible: 4, Online: 2, Offline: 2, OfflineDalamBurst: 1}, statusCfg())
	if st2.Burst {
		t.Fatalf("1 dari 4 dalam jendela bukan serentak: %+v", st2)
	}
	// Burst 50 persen tepat ambang: 1 dari 2 = 50 persen -> serentak.
	st3 := HitungStatus(NodeInput{Eligible: 2, Online: 1, Offline: 1, OfflineDalamBurst: 1}, statusCfg())
	if !st3.Burst {
		t.Fatalf("1 dari 2 (50 persen) harus serentak: %+v", st3)
	}
}

func TestCertaintySeriiDugaan(t *testing.T) {
	// ONU offline == online (seri) -> dugaan; warna tidak berubah (D31).
	if got := CertaintyONU(2, 2, 2); got != "dugaan" {
		t.Fatalf("seri harus dugaan: %s", got)
	}
}

// ---------------------------------------------------------------------------
// Captive token HMAC: salah secret dan expired ditolak (checklist 18.1).
// ---------------------------------------------------------------------------

func TestCaptiveTokenAlurDanPenolakan(t *testing.T) {
	svc, routerID := newNodaraTestService(t)
	ctx := context.Background()
	svc.Env.WifiTokenTTL = 10 * time.Minute

	token, err := svc.Captive.IssueSession(ctx, "RTRWNET", routerID, "10.50.0.9", "AA:BB:CC:DD:EE:01")
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}
	if _, err := svc.Captive.ValidateToken(ctx, token); err != nil {
		t.Fatalf("token valid harus diterima: %v", err)
	}

	// Secret salah -> HMAC tidak cocok.
	lama := svc.Env.SessionSecret
	svc.Env.SessionSecret = []byte("secret-lain-32-byte-panjang-xyz!")
	if _, err := svc.Captive.ValidateToken(ctx, token); err == nil {
		t.Errorf("HMAC salah harus ditolak")
	}
	svc.Env.SessionSecret = lama

	// Expired -> ditolak.
	svc.Env.WifiTokenTTL = -1 * time.Minute
	expired, err := svc.Captive.IssueSession(ctx, "RTRWNET", routerID, "10.50.0.9", "AA:BB:CC:DD:EE:02")
	if err != nil {
		t.Fatalf("IssueSession expired: %v", err)
	}
	if _, err := svc.Captive.ValidateToken(ctx, expired); err == nil {
		t.Errorf("token expired harus ditolak")
	}

	// Status session sudah bukan pending/ordered -> ditolak.
	svc.Env.WifiTokenTTL = 10 * time.Minute
	token3, err := svc.Captive.IssueSession(ctx, "RTRWNET", routerID, "10.50.0.9", "AA:BB:CC:DD:EE:03")
	if err != nil {
		t.Fatalf("IssueSession 3: %v", err)
	}
	if _, err := svc.DB.Write.Exec(`UPDATE captive_portal_sessions SET status='paid' WHERE session_token_hash=?`, support.SHA256Hex(token3)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Captive.ValidateToken(ctx, token3); err == nil {
		t.Errorf("session status paid harus ditolak")
	}

	// SSID tidak diizinkan -> ditolak sejak penerbitan.
	if _, err := svc.Captive.IssueSession(ctx, "WiFiCafe", routerID, "10.50.0.9", "AA:BB:CC:DD:EE:04"); err == nil {
		t.Errorf("SSID di luar allowlist harus ditolak")
	}
}

// ---------------------------------------------------------------------------
// Signature provider (checklist 18.1: fixture 5 provider lulus, signature
// salah ditolak, nominal desimal ditolak).
// ---------------------------------------------------------------------------

func webhookEnvUji(t *testing.T) *Service {
	t.Helper()
	svc, _ := newTestService(t)
	svc.Env.TripayPrivateKey = "tripay-private-key-uji"
	svc.Env.MidtransServerKey = "midtrans-server-key-uji"
	svc.Env.XenditWebhookToken = "xendit-token-uji-1234567890"
	svc.Env.DuitkuAPIKey = "duitku-api-key-uji-1234567890"
	return svc
}

func TestWebhookSignatureLimaProvider(t *testing.T) {
	svc := webhookEnvUji(t)

	// 1. Tripay: HMAC-SHA256 hex dari raw body.
	raw := []byte(`{"reference":"TRX-UJI-1","merchant_ref":"BLS-1","status":"PAID","total_amount":150000,"payment_method":"QRIS","paid_at":"2026-12-26 10:00:00"}`)
	h := http.Header{}
	h.Set("X-Callback-Signature", support.HMACSHA256Hex([]byte(svc.Env.TripayPrivateKey), raw))
	ev, err := svc.Webhook.Verify("tripay", h, raw)
	if err != nil || ev.Status != "paid" || ev.AmountIDR != 150000 {
		t.Fatalf("tripay: %+v %v", ev, err)
	}

	// 2. Midtrans: SHA512(order_id+status_code+gross_amount+secret).
	rawMid := []byte(`{"signature_key":"","order_id":"BLS-2","status_code":"200","gross_amount":"15215.00","transaction_status":"settlement","payment_type":"qris","transaction_time":"2026-12-26 10:00:00","transaction_id":"MID-1"}`)
	sum := sha512.Sum512([]byte("BLS-2" + "200" + "15215.00" + svc.Env.MidtransServerKey))
	h2 := http.Header{}
	h2.Set("X-Signature", "abaikan")
	bodyMid := strings.Replace(string(rawMid), `"signature_key":""`, `"signature_key":"`+hex.EncodeToString(sum[:])+`"`, 1)
	ev2, err := svc.Webhook.Verify("midtrans", h2, []byte(bodyMid))
	if err != nil || ev2.Status != "paid" || ev2.AmountIDR != 15215 {
		t.Fatalf("midtrans: %+v %v", ev2, err)
	}

	// 3. Xendit: callback token sama persis.
	rawXen := []byte(`{"id":"XND-1","status":"PAID","amount":150000,"reference_id":"BLS-3","payment_method":"QRIS","paid_at":"2026-12-26 10:00:00"}`)
	h3 := http.Header{}
	h3.Set("x-callback-token", svc.Env.XenditWebhookToken)
	ev3, err := svc.Webhook.Verify("xendit", h3, rawXen)
	if err != nil || ev3.Status != "paid" || ev3.AmountIDR != 150000 {
		t.Fatalf("xendit: %+v %v", ev3, err)
	}

	// 4. Duitku: form-encoded, HMAC atas rangkaian field.
	plain := "MC01" + "150000" + "BLS-4" + "REF-4" + "QRIS" + "00" + "PB-1"
	rawDui := "merchantCode=MC01&amount=150000&merchantOrderId=BLS-4&reference=REF-4&paymentCode=QRIS&resultCode=00&publisherOrderId=PB-1&signature=" + support.HMACSHA256Hex([]byte(svc.Env.DuitkuAPIKey), []byte(plain))
	ev4, err := svc.Webhook.Verify("duitku", http.Header{}, []byte(rawDui))
	if err != nil || ev4.Status != "paid" || ev4.AmountIDR != 150000 {
		t.Fatalf("duitku: %+v %v", ev4, err)
	}

	// 5. qris_static: tidak menerima webhook sama sekali.
	if _, err := svc.Webhook.Verify("qris_static", http.Header{}, []byte("{}")); err == nil {
		t.Fatalf("qris_static harus ditolak")
	}
	if _, err := svc.Webhook.Verify("provider-asing", http.Header{}, []byte("{}")); err == nil {
		t.Fatalf("provider asing harus ditolak")
	}
}

func TestWebhookSignatureSalahDitolak(t *testing.T) {
	svc := webhookEnvUji(t)
	raw := []byte(`{"reference":"TRX-UJI-9","merchant_ref":"BLS-9","status":"PAID","total_amount":150000,"payment_method":"QRIS","paid_at":""}`)

	// Tripay signature salah.
	h := http.Header{}
	h.Set("X-Callback-Signature", "deadbeef")
	if _, err := svc.Webhook.Verify("tripay", h, raw); err == nil {
		t.Errorf("tripay signature salah harus ditolak")
	}
	// Midtrans signature salah.
	rawMid := []byte(`{"signature_key":"kesalahan","order_id":"B","status_code":"200","gross_amount":"15215.00","transaction_status":"settlement","transaction_id":"M","transaction_time":"","payment_type":"qris"}`)
	if _, err := svc.Webhook.Verify("midtrans", http.Header{}, rawMid); err == nil {
		t.Errorf("midtrans signature salah harus ditolak")
	}
	// Xendit token salah.
	hx := http.Header{}
	hx.Set("x-callback-token", "token-salah")
	if _, err := svc.Webhook.Verify("xendit", hx, []byte(`{"id":"X","status":"PAID","amount":150000,"reference_id":"B"}`)); err == nil {
		t.Errorf("xendit token salah harus ditolak")
	}
	// Duitku signature salah.
	rawDui := []byte("merchantCode=MC01&amount=150000&merchantOrderId=B&reference=R&paymentCode=QRIS&resultCode=00&publisherOrderId=P&signature=deadbeef")
	if _, err := svc.Webhook.Verify("duitku", http.Header{}, rawDui); err == nil {
		t.Errorf("duitku signature salah harus ditolak")
	}
	// Nominal desimal bukan nol ditolak (masuk mismatch/reject, bukan lunas).
	rawDes := []byte(`{"reference":"TRX-DES","merchant_ref":"BLS-DES","status":"PAID","total_amount":150000.5,"payment_method":"QRIS","paid_at":""}`)
	hd := http.Header{}
	hd.Set("X-Callback-Signature", support.HMACSHA256Hex([]byte(svc.Env.TripayPrivateKey), rawDes))
	if _, err := svc.Webhook.Verify("tripay", hd, rawDes); err == nil {
		t.Errorf("nominal desimal 150000.5 harus ditolak")
	}
	// Desimal nol diizinkan ("15215.00" sudah terbukti di test tripay/midtrans).
}

// ---------------------------------------------------------------------------
// Demo MONITORING_DEMO: snapshot berlabel demo dan tidak menulis database
// (checklist 18.2 Demo, bagian non-produksi).
// ---------------------------------------------------------------------------

func TestDemoSnapshotTidakMenulisDatabase(t *testing.T) {
	svc, _ := newNodaraTestService(t)
	ctx := context.Background()
	svc.Env.MonitoringDemo = true

	count := func(tabel string) int {
		t.Helper()
		var n int
		if err := svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM ` + tabel).Scan(&n); err != nil {
			t.Fatalf("hitung %s: %v", tabel, err)
		}
		return n
	}
	tabel := []string{"pppoe_presence", "nodara_events", "onu_devices", "monitored_endpoints", "notification_outbox", "bw_daily", "customers", "network_nodes"}
	sebelum := map[string]int{}
	for _, tb := range tabel {
		sebelum[tb] = count(tb)
	}

	snap := svc.Nodara.SnapshotData(ctx)
	if !snap.Demo {
		t.Fatalf("snapshot harus berlabel demo")
	}
	if len(snap.Nodes) == 0 || len(snap.Customers) == 0 {
		t.Fatalf("snapshot demo harus berisi data sintetis: %+v", snap)
	}
	for _, tb := range tabel {
		if after := count(tb); after != sebelum[tb] {
			t.Errorf("tabel %s berubah %d -> %d saat demo", tb, sebelum[tb], after)
		}
	}
}

// ---------------------------------------------------------------------------
// Proteksi node: beranak dan berisi pelanggan tidak bisa dihapus; siklus
// parent ditolak; assign massal beda router menolak seluruhnya (checklist 18.2).
// ---------------------------------------------------------------------------

func buatHierarkiUji(t *testing.T, svc *Service, routerID int64) (oltID, ponID, odcID, odpID int64) {
	t.Helper()
	ctx := context.Background()
	buat := func(tipe, nama string, parent int64) int64 {
		id, err := svc.NodaraNodes.CreateNode(ctx, NodeForm{
			RouterID: routerID, ParentID: parent, Type: tipe, Nama: nama,
		}, 0, "")
		if err != nil {
			t.Fatalf("buat %s: %v", tipe, err)
		}
		return id
	}
	oltID = buat("olt", "OLT Uji A", 0)
	ponID = buat("pon", "PON Uji A", oltID)
	odcID = buat("odc", "ODC Uji A", ponID)
	odpID = buat("odp", "ODP Uji A", odcID)
	return
}

func TestNodeDeleteDilindungiAnakDanPelanggan(t *testing.T) {
	svc, routerID := newNodaraTestService(t)
	ctx := context.Background()
	oltID, _, odcID, odpID := buatHierarkiUji(t, svc, routerID)

	// Node beranak tidak bisa dihapus.
	for _, id := range []int64{oltID, odcID} {
		if err := svc.NodaraNodes.DeleteNode(ctx, id, 0, ""); err == nil {
			t.Errorf("hapus node %d dengan anak harus ditolak", id)
		}
	}

	// Node berisi pelanggan tidak bisa dihapus.
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "NODEPLG", pkg)
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerID, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.NodaraNodes.AssignCustomer(ctx, c.ID, odpID, nil, 0, ""); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := svc.NodaraNodes.DeleteNode(ctx, odpID, 0, ""); err == nil {
		t.Fatalf("hapus ODP berisi pelanggan harus ditolak")
	}
	// Lepas assign lalu hapus berurutan dari daun.
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET odp_id=NULL WHERE id=?`, c.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{odpID, odcID} {
		if err := svc.NodaraNodes.DeleteNode(ctx, id, 0, ""); err != nil {
			t.Fatalf("hapus daun %d harus sukses: %v", id, err)
		}
	}
}

func TestSiklusIndukDitolak(t *testing.T) {
	svc, routerID := newNodaraTestService(t)
	ctx := context.Background()
	_, _, odcID, odpID := buatHierarkiUji(t, svc, routerID)

	// ODC kini menjadikan ODP (keturunannya sendiri) sebagai induk: siklus.
	err := svc.NodaraNodes.UpdateNode(ctx, NodeForm{
		ID: odcID, RouterID: routerID, ParentID: odpID, Type: "odc", Nama: "ODC Uji A",
	}, 0, "")
	if err == nil {
		t.Fatalf("siklus induk harus ditolak")
	}
	// Node tidak boleh jadi induk dirinya sendiri.
	err = svc.NodaraNodes.UpdateNode(ctx, NodeForm{
		ID: odcID, RouterID: routerID, ParentID: odcID, Type: "odc", Nama: "ODC Uji A",
	}, 0, "")
	if err == nil {
		t.Fatalf("induk diri sendiri harus ditolak")
	}
}

func TestAssignMassalBedaRouterDitolakSeluruhnya(t *testing.T) {
	svc, routerID := newNodaraTestService(t)
	ctx := context.Background()
	_, _, _, odpID := buatHierarkiUji(t, svc, routerID)

	routerLain, err := svc.Routers.Create(ctx, "Router Lain", "127.0.0.2", 8728, "billing-api", "pass-uji", false, false, 0, "127.0.0.2")
	if err != nil {
		t.Fatalf("router lain: %v", err)
	}
	pkg := seedPaketPPPoE(t, svc, 150000)
	c1 := seedCustomer(t, svc, "BULK1", pkg)
	c2 := seedCustomer(t, svc, "BULK2", pkg)
	// c2 milik router lain; c1 router_id NULL (belum dikaitkan router).
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerLain, c2.ID); err != nil {
		t.Fatal(err)
	}
	err = svc.NodaraNodes.AssignBulk(ctx, odpID, []int64{c1.ID, c2.ID}, nil, 0, "")
	if err == nil {
		t.Fatalf("assign massal dengan pelanggan beda router harus ditolak seluruhnya")
	}
	var terassign int
	_ = svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM customers WHERE odp_id=?`, odpID).Scan(&terassign)
	if terassign != 0 {
		t.Errorf("tidak boleh ada baris terassign parsial, dapat %d", terassign)
	}
	// Ulang dengan kedua pelanggan satu router: sukses.
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerID, c1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerID, c2.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.NodaraNodes.AssignBulk(ctx, odpID, []int64{c1.ID, c2.ID}, nil, 0, ""); err != nil {
		t.Fatalf("assign massal satu router harus sukses: %v", err)
	}
}

// URL absolut dan path bercabang asing ditolak whitelist API tester
// (checklist 18.1 Modul 7: SSRF-safe dari konstruksi, host tak pernah dari
// input). Redirect ditolak di transport oleh CheckRedirect (§4.7).
func TestAPITesterURLAbsolutDitolak(t *testing.T) {
	s, _ := setupSim(t)
	ctx := context.Background()
	if _, err := s.APITester.Send(ctx, "tripay", "GET", "http://evil.example/merchant/transaction/list", "", 1, ""); err == nil {
		t.Fatal("URL absolut harus ditolak whitelist")
	}
	if _, err := s.APITester.Send(ctx, "tripay", "GET", "/merchant/transaction/list?next=http://evil.example", "", 1, ""); err == nil {
		t.Fatal("path dengan query asing harus ditolak whitelist")
	}
}

// resetOLTStateFor menghapus state sync OLT global antar test supaya gating
// sampel Rx (delta/interval) tidak bocor dari test lain dengan OLT ID sama.
func resetOLTStateFor(oltID int64) {
	oltMu.Lock()
	delete(oltStates, oltID)
	oltMu.Unlock()
}

// ---------------------------------------------------------------------------
// Ambang Rx dari settings menggeser env (checklist 18.1 Rx dan ambang),
// korelasi MAC dobel, dan batas preset BurstCalc.
// ---------------------------------------------------------------------------

// Ubah settings ambang Rx mengubah penilaian state Rx di walk OLT berikutnya.
func TestAmbangRxSettingsMenggeserEnv(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID) // state global OLT dibersihkan antar test
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", SN: "HSGQ123", MAC: "AA:BB:CC:DD:EE:FF", Name: "ONU-1", Online: true,
			RxDbmX10: intPtr(-240), TxDbmX10: intPtr(-200)},
	}}
	s.OLTs.FakeSNMP = fake
	ctx := context.Background()

	// Default env warn -25: -24.0 dBm masih normal.
	if err := s.OLTs.PollOLT(ctx, oltID); err != nil {
		t.Fatalf("walk pertama: %v", err)
	}
	var rxState string
	_ = s.DB.Read.QueryRow(`SELECT rx_state FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&rxState)
	if rxState != "normal" {
		t.Fatalf("default env: rx_state = %s, harapkan normal", rxState)
	}

	// Settings menang: warn -20 membuat -24.0 dBm jadi weak.
	if err := s.Settings.Set(ctx, nil, "monitoring.rx_warn_dbm", "-20", 0, ""); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	if err := s.OLTs.PollOLT(ctx, oltID); err != nil {
		t.Fatalf("walk kedua: %v", err)
	}
	_ = s.DB.Read.QueryRow(`SELECT rx_state FROM onu_devices WHERE olt_id=? AND onu_index='1'`, oltID).Scan(&rxState)
	if rxState != "weak" {
		t.Fatalf("settings -20: rx_state = %s, harapkan weak", rxState)
	}
}

// MAC dobel (di sisi presence maupun ONU) tidak pernah terhubung otomatis;
// customer yang sudah punya ONU tidak mendapat ONU kedua.
func TestOLTKorelasiMACDobelDanSatuCustomerSatuONU(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	oltID := buatOLT(t, s, routerID)
	resetOLTStateFor(oltID)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, s, 150000)
	c := seedCustomer(t, s, "MACDBL", pkg)
	// Customer harus satu router dengan OLT (syarat korelasi).
	if _, err := s.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerID, c.ID); err != nil {
		t.Fatal(err)
	}
	// Presence customer dengan MAC yang akan muncul dobel di dua ONU.
	if _, err := s.DB.Write.Exec(`INSERT INTO pppoe_presence
                (customer_id, router_id, online, session_count, ip_address, caller_id, updated_at)
                VALUES(?,?,?,?,?,?,?)`, c.ID, routerID, 1, 1, "10.10.0.2", "AA:BB:CC:00:00:01", support.NowStr()); err != nil {
		t.Fatalf("presence: %v", err)
	}
	// Dua ONU memakai MAC yang sama -> MAC dobel -> tidak ada link.
	fake := &fakeOLTClient{readings: []monitoring.ONUReading{
		{Index: "1", SN: "SN1", MAC: "AA:BB:CC:00:00:01", Name: "ONU-1", Online: true, RxDbmX10: intPtr(-240)},
		{Index: "2", SN: "SN2", MAC: "AA:BB:CC:00:00:01", Name: "ONU-2", Online: true, RxDbmX10: intPtr(-240)},
	}}
	s.OLTs.FakeSNMP = fake
	if err := s.OLTs.PollOLT(ctx, oltID); err != nil {
		t.Fatalf("walk dobel: %v", err)
	}
	var linked int
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM onu_devices WHERE olt_id=? AND customer_id IS NOT NULL`, oltID).Scan(&linked)
	if linked != 0 {
		t.Fatalf("MAC dobel tidak boleh terhubung otomatis, dapat %d link", linked)
	}

	// MAC unik sekarang: ONU-1 terhubung; ONU-2 dengan MAC lain tetap kosong
	// karena customer sudah punya 1 ONU (1 customer 1 ONU).
	fake.readings = []monitoring.ONUReading{
		{Index: "1", SN: "SN1", MAC: "AA:BB:CC:00:00:01", Name: "ONU-1", Online: true, RxDbmX10: intPtr(-240)},
		{Index: "2", SN: "SN2", MAC: "AA:BB:CC:00:00:09", Name: "ONU-2", Online: true, RxDbmX10: intPtr(-240)},
	}
	if err := s.OLTs.PollOLT(ctx, oltID); err != nil {
		t.Fatalf("walk unik: %v", err)
	}
	var n1, n2 int
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM onu_devices WHERE olt_id=? AND onu_index='1' AND customer_id=?`, oltID, c.ID).Scan(&n1)
	_ = s.DB.Read.QueryRow(`SELECT COUNT(*) FROM onu_devices WHERE olt_id=? AND onu_index='2' AND customer_id=?`, oltID, c.ID).Scan(&n2)
	if n1 != 1 || n2 != 0 {
		t.Fatalf("korelasi akhir salah: onu1=%d onu2=%d (harap 1 dan 0)", n1, n2)
	}
}

// Batas jumlah preset pengguna ditegakkan (checklist 18.2 preset).
func TestBurstPresetBatasPengguna(t *testing.T) {
	_, s, _, _ := setupBurst(t)
	s.Env.BurstCalcMaxPresets = 1
	ctx := context.Background()
	in := burst.CalcInput{SnippetName: "PRESET-BATAS-1", ServiceType: "any",
		Upload:       burst.DirectionInput{MaxKbps: 5000, BurstRatioPct: 200},
		Download:     burst.DirectionInput{MaxKbps: 10000, BurstRatioPct: 200},
		ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8}
	if _, err := s.Burst.SaveUserPreset(ctx, in, 0, ""); err != nil {
		t.Fatalf("preset pertama harus masuk: %v", err)
	}
	in.SnippetName = "PRESET-BATAS-2"
	if _, err := s.Burst.SaveUserPreset(ctx, in, 0, ""); err == nil {
		t.Fatal("preset kedua harus ditolak karena batas 1")
	}
}

// Pastikan komponen sql tetap dipakai (jaga impor rapi).
var _ = sql.NullString{}

// ---------------------------------------------------------------------------
// Backup direstore ke database baru: data customer, invoice, dan kode tetap
// utuh (checklist 18.2 Backup, bagian in-process).
// ---------------------------------------------------------------------------

func TestBackupDirestoreKeDatabaseBaru(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	// BackupDatabase menulis ke folder backups di samping DBPath.
	svc.Env.DBPath = filepath.Join(t.TempDir(), "sumber.db")

	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BACKUP", pkg)
	inv := mustInvoice(t, svc, c)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatalf("assign kode tetap: %v", err)
	}

	target, err := svc.Cron.BackupDatabase()
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("file backup tidak ada: %v", err)
	}

	// Buka salinan backup sebagai database baru (read-only terhadap sumber).
	bdb, err := store.Open(target)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	t.Cleanup(func() { _ = bdb.Close() })

	var nCust int
	if err := bdb.Read.QueryRow(`SELECT COUNT(*) FROM customers WHERE customer_code='BACKUP'`).Scan(&nCust); err != nil || nCust != 1 {
		t.Fatalf("customer di backup = %d (%v)", nCust, err)
	}
	var nInv int
	if err := bdb.Read.QueryRow(`SELECT COUNT(*) FROM invoices WHERE id=? AND customer_id=?`, inv.ID, c.ID).Scan(&nInv); err != nil || nInv != 1 {
		t.Fatalf("invoice di backup = %d (%v)", nInv, err)
	}
	var nCode int
	if err := bdb.Read.QueryRow(`SELECT COUNT(*) FROM customer_qris_codes WHERE customer_id=? AND status='active'`, c.ID).Scan(&nCode); err != nil || nCode != 1 {
		t.Fatalf("kode tetap di backup = %d (%v)", nCode, err)
	}
}

// ---------------------------------------------------------------------------
// Cron: 2 pemicu hampir bersamaan tidak menjalankan task dobel, job_state
// benar (checklist 18.2 Cron, bagian in-process).
// ---------------------------------------------------------------------------

func TestCronDuaPemicuTidakDobel(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	svc.Env.DBPath = filepath.Join(t.TempDir(), "cron.db")
	// Melengkapi interval tiga task Modul 11 seperti default loadFrom
	// (konfigurasi produksi memuat semua 11 key).
	svc.Env.CronInvSec["nodara_cleanup"] = 86400
	svc.Env.CronInvSec["router_backup"] = 60
	svc.Env.CronInvSec["nodara_collectors"] = 60

	run1, err := svc.Cron.Run(ctx, "uji")
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	run2, err := svc.Cron.Run(ctx, "uji")
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	// Setiap task yang benar-benar jalan di pemicu pertama harus skipped di
	// pemicu kedua karena interval belum lewat (job_state pengunci).
	for nama, t2 := range run2 {
		if t1, ada := run1[nama]; ada && t1.Status != "skipped" && t2.Status != "skipped" {
			t.Errorf("task %s jalan 2 kali: run1=%s run2=%s", nama, t1.Status, t2.Status)
		}
	}
	// job_state tercatat untuk semua task interval.
	var nJob int
	if err := svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM job_state`).Scan(&nJob); err != nil {
		t.Fatal(err)
	}
	if nJob < len(run1) {
		t.Errorf("job_state = %d baris, pemicu pertama menjalankan %d task", nJob, len(run1))
	}
}

// ---------------------------------------------------------------------------
// Denominator: aturan eligible di snapshot (checklist 18.1 denominator,
// bagian SQL-level in-process).
// ---------------------------------------------------------------------------

func TestDenominatorAturanEligible(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	ctx := context.Background()
	_, _, _, odpID := buatHierarkiUji(t, s, routerID)
	pkg := seedPaketPPPoE(t, s, 150000)

	buat := func(kode string) *Customer {
		c := seedCustomer(t, s, kode, pkg)
		if _, err := s.DB.Write.Exec(`UPDATE customers SET router_id=?, odp_id=? WHERE id=?`,
			routerID, odpID, c.ID); err != nil {
			t.Fatal(err)
		}
		return c
	}
	buat("DENOM1")       // normal: eligible
	c2 := buat("DENOM2") // isolir tanpa garansi: keluar
	if _, err := s.DB.Write.Exec(`UPDATE customers SET status='isolated', paid_until='2026-01-01' WHERE id=?`, c2.ID); err != nil {
		t.Fatal(err)
	}
	c3 := buat("DENOM3") // isolir + garansi aktif: tetap eligible
	if _, err := s.DB.Write.Exec(`UPDATE customers SET status='isolated', paid_until='2026-01-01', service_guaranteed_until='2027-06-01' WHERE id=?`, c3.ID); err != nil {
		t.Fatal(err)
	}
	c4 := buat("DENOM4") // ikut_hitung=0: keluar
	if _, err := s.DB.Write.Exec(`UPDATE customers SET ikut_hitung=0 WHERE id=?`, c4.ID); err != nil {
		t.Fatal(err)
	}
	c5 := buat("DENOM5") // secret disable: keluar
	if _, err := s.DB.Write.Exec(`UPDATE customers SET secret_enabled=0 WHERE id=?`, c5.ID); err != nil {
		t.Fatal(err)
	}
	c6 := buat("DENOM6") // secret hilang 2 sinkron: keluar
	if _, err := s.DB.Write.Exec(`UPDATE customers SET secret_missed_syncs=2 WHERE id=?`, c6.ID); err != nil {
		t.Fatal(err)
	}
	c7 := seedCustomer(t, s, "DENOM7", pkg) // belum ter-assign ODP: keluar
	if _, err := s.DB.Write.Exec(`UPDATE customers SET router_id=? WHERE id=?`, routerID, c7.ID); err != nil {
		t.Fatal(err)
	}

	snap := s.Nodara.SnapshotData(ctx)
	elig := map[string]bool{}
	label := map[string]string{}
	for _, sc := range snap.Customers {
		elig[sc.PPPoEUsername] = sc.Eligible
		label[sc.PPPoEUsername] = sc.Label
	}
	if !elig["budi-DENOM1"] {
		t.Errorf("c1 normal harus eligible")
	}
	if elig["budi-DENOM2"] || label["budi-DENOM2"] != "isolir" {
		t.Errorf("c2 isolir harus keluar dengan label isolir: %v %q", elig["budi-DENOM2"], label["budi-DENOM2"])
	}
	if !elig["budi-DENOM3"] || label["budi-DENOM3"] != "garansi" {
		t.Errorf("c3 isolir ber-garansi tetap eligible label garansi: %v %q", elig["budi-DENOM3"], label["budi-DENOM3"])
	}
	if elig["budi-DENOM4"] {
		t.Errorf("c4 ikut_hitung=0 harus keluar")
	}
	if elig["budi-DENOM5"] {
		t.Errorf("c5 secret disable harus keluar")
	}
	if elig["budi-DENOM6"] {
		t.Errorf("c6 secret hilang 2 sinkron harus keluar")
	}
	if elig["budi-DENOM7"] {
		t.Errorf("c7 belum ter-assign ODP tidak boleh eligible")
	}
}

// ---------------------------------------------------------------------------
// Import CSV: pratinjau tidak mengubah data, apply hanya baris benar, baris
// gagal dilaporkan per nomor (checklist 18.2 import CSV).
// ---------------------------------------------------------------------------

func TestImportCSVPratinjauDanApply(t *testing.T) {
	s, routerID := newNodaraTestService(t)
	ctx := context.Background()
	_, _, _, odpID := buatHierarkiUji(t, s, routerID)
	pkg := seedPaketPPPoE(t, s, 150000)
	c := seedCustomer(t, s, "IMPORT1", pkg)

	csvData := "tipe,id,nama,lat,lng,wilayah\n" +
		"node," + itoa64(odpID) + ",ODP Pindah,-5.450000,105.260000,Wilayah Baru\n" +
		"node," + itoa64(odpID) + ",ODP Rusak,999.0,105.26,\n" +
		"customer," + itoa64(c.ID) + ",Budi Pindah,-5.451000,105.261000,\n"

	// Pratinjau: 2 valid, 1 gagal, tanpa mengubah data.
	prev, err := s.NodaraNodes.PreviewImport(ctx, []byte(csvData))
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if prev.Total != 3 || prev.Valid != 2 || prev.Gagal != 1 {
		t.Fatalf("preview = total %d valid %d gagal %d", prev.Total, prev.Valid, prev.Gagal)
	}
	var alasanGagal string
	for _, r := range prev.Rows {
		if !r.OK {
			alasanGagal = r.Alasan
			if r.Baris != 3 {
				t.Errorf("baris gagal = %d, harapkan 3", r.Baris)
			}
		}
	}
	if alasanGagal == "" {
		t.Fatal("alasan gagal harus ada")
	}
	var lat sql.NullFloat64
	if err := s.DB.Read.QueryRow(`SELECT lat FROM network_nodes WHERE id=?`, odpID).Scan(&lat); err != nil {
		t.Fatal(err)
	}
	if lat.Valid {
		t.Fatalf("pratinjau tidak boleh mengubah data, lat = %v", lat.Float64)
	}

	// Apply: hanya baris valid diterapkan.
	applied, err := s.NodaraNodes.ApplyImport(ctx, []byte(csvData), 0, "")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if applied.Diterapkan != 2 || applied.Gagal != 1 {
		t.Fatalf("apply = diterapkan %d gagal %d", applied.Diterapkan, applied.Gagal)
	}
	if err := s.DB.Read.QueryRow(`SELECT lat, lng FROM network_nodes WHERE id=?`, odpID).Scan(&lat, new(sql.NullFloat64)); err != nil {
		t.Fatal(err)
	}
	if !lat.Valid || lat.Float64 < -5.451 || lat.Float64 > -5.449 {
		t.Errorf("lat node tidak diperbarui: %v", lat)
	}
	var clat sql.NullFloat64
	if err := s.DB.Read.QueryRow(`SELECT lat FROM customers WHERE id=?`, c.ID).Scan(&clat); err != nil {
		t.Fatal(err)
	}
	if !clat.Valid {
		t.Errorf("lat pelanggan tidak tersimpan")
	}
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

// ---------------------------------------------------------------------------
// Outbox notifikasi: dedup episode dan cooldown per kanal (D29/D30,
// checklist 18.2 notifikasi outbox, bagian enqueue).
// ---------------------------------------------------------------------------

func TestOutboxDedupEpisodeDanCooldown(t *testing.T) {
	s, _ := newNodaraTestService(t)
	ctx := context.Background()
	_, _, _, odpID := buatHierarkiUji(t, s, 1)
	// Kanal telegram dari env idempotent.
	s.Env.TelegramBotToken = "token-uji"
	s.Env.TelegramChatID = "123"
	if err := s.Notify.EnsureChannels(ctx); err != nil {
		t.Fatalf("ensure channels: %v", err)
	}

	// Event node_down pada node tertentu (join cooldownOK memakai node_id).
	masukkanEvent := func(jenis, episode string) int64 {
		t.Helper()
		now := support.NowStr()
		res, err := s.DB.Write.Exec(`INSERT INTO nodara_events
                        (router_id,node_id,jenis,severity,pesan,episode_key,created_at) VALUES(1,?,?,'critical',?,?,?)`,
			odpID, jenis, episode, episode, now)
		if err != nil {
			t.Fatalf("event: %v", err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	ev1 := masukkanEvent("node_down", "episode-1")
	ev2 := masukkanEvent("node_pulih", "episode-1")
	ev3 := masukkanEvent("node_down", "episode-2")

	jml := func() int {
		t.Helper()
		var n int
		if err := s.DB.Read.QueryRow(`SELECT COUNT(*) FROM notification_outbox`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	ep1 := "node-down:" + itoa64(odpID) + ":1000"
	// Down pertama masuk.
	if err := s.Notify.EnqueueNodeDown(ctx, ev1, odpID, "ODP Uji A", "ODP", "Wilayah", ep1, 2, 4, false); err != nil {
		t.Fatalf("enqueue down 1: %v", err)
	}
	if n := jml(); n != 1 {
		t.Fatalf("outbox = %d, harapkan 1", n)
	}
	// Pulih ditahan karena down episode yang sama belum pernah terkirim.
	if err := s.Notify.EnqueueNodeDown(ctx, ev2, odpID, "ODP Uji A", "ODP", "Wilayah", ep1, 0, 4, true); err != nil {
		t.Fatalf("enqueue pulih: %v", err)
	}
	if n := jml(); n != 1 {
		t.Fatalf("pulih sebelum terkirim harus ditahan, outbox = %d", n)
	}
	// Tandai down terkirim lalu pulih masuk dengan dedup up.
	if _, err := s.DB.Write.Exec(`UPDATE notification_outbox SET status='terkirim' WHERE dedup_key=?`, ep1+":down"); err != nil {
		t.Fatal(err)
	}
	if err := s.Notify.EnqueueNodeDown(ctx, ev2, odpID, "ODP Uji A", "ODP", "Wilayah", ep1, 0, 4, true); err != nil {
		t.Fatalf("enqueue pulih 2: %v", err)
	}
	if n := jml(); n != 2 {
		t.Fatalf("outbox setelah pulih = %d, harapkan 2", n)
	}
	// Episode down baru dalam cooldown ditahan (D29).
	ep2 := "node-down:" + itoa64(odpID) + ":2000"
	if err := s.Notify.EnqueueNodeDown(ctx, ev3, odpID, "ODP Uji A", "ODP", "Wilayah", ep2, 2, 4, false); err != nil {
		t.Fatalf("enqueue down 2: %v", err)
	}
	if n := jml(); n != 2 {
		t.Fatalf("episode dalam cooldown harus ditahan, outbox = %d", n)
	}
}

// ---------------------------------------------------------------------------
// SSE hub: delta sampai klien, batas total dan per session ditegakkan
// (checklist 18.2 SSE, bagian hub).
// ---------------------------------------------------------------------------

func TestSSEHubDeltaDanBatas(t *testing.T) {
	hub := newSSEHub(2)
	c1, ok1 := hub.Subscribe("sesi-1")
	c2, ok2 := hub.Subscribe("sesi-2")
	if !ok1 || !ok2 {
		t.Fatalf("dua klien pertama harus diterima")
	}
	if _, ok := hub.Subscribe("sesi-3"); ok {
		t.Fatal("klien ketiga melebihi batas harus ditolak")
	}
	for i := 2; i < 5; i++ {
		if _, ok := hub.Subscribe("sesi-1"); ok {
			t.Fatalf("sesi-1 melebihi batas 5 per session harus ditolak pada klien ke-%d", i+1)
			break
		}
	}
	hub.Broadcast("node_status", map[string]any{"node_id": 7, "status": "merah"})
	baca := func(c *SSEClient) SSEEvent {
		t.Helper()
		select {
		case ev := <-c.Events():
			return ev
		case <-time.After(2 * time.Second):
			t.Fatal("delta tidak sampai ke klien dalam 2 detik")
			return SSEEvent{}
		}
	}
	ev1 := baca(c1)
	ev2 := baca(c2)
	if ev1.Event != "delta" || ev2.Event != "delta" {
		t.Fatalf("event delta salah: %q %q", ev1.Event, ev2.Event)
	}
	if !strings.Contains(string(ev1.Data), `"node_id":7`) {
		t.Errorf("payload delta salah: %s", string(ev1.Data))
	}
	if hub.ClientCount() != 2 {
		t.Errorf("ClientCount = %d, harapkan 2", hub.ClientCount())
	}
	hub.Unsubscribe(c1)
	if hub.ClientCount() != 1 {
		t.Errorf("setelah unsubscribe ClientCount = %d", hub.ClientCount())
	}
}

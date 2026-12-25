package domain

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// D1: Budi kode tetap. Base 150000, kode tetap 15, payable 150015,
// Tag 54 "5406150015". Invoice berikutnya payable dan qr_string sama persis.
func TestD1KodeTetapBudi(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)

	plan, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false)
	if err != nil {
		t.Fatalf("assign kode 15: %v", err)
	}
	if plan.Payable != 150015 || plan.FixedCode != 15 {
		t.Fatalf("payable=%d kode=%d, harapkan 150015/15", plan.Payable, plan.FixedCode)
	}

	inv1 := mustInvoice(t, svc, c)
	if inv1.PayableAmount != 150015 {
		t.Fatalf("payable invoice 1 = %d", inv1.PayableAmount)
	}
	if !strings.Contains(inv1.QRString.String, "5406150015") {
		t.Fatalf("Tag 54 tidak memuat 150015: %q", inv1.QRString.String)
	}
	// Tag 01 harus 12 (dynamic use).
	if !strings.Contains(inv1.QRString.String, "010212") {
		t.Fatalf("Tag 01 bukan 12 di %q", inv1.QRString.String)
	}
	// Invoice kedua (bulan berikutnya): payable dan qr_string sama persis.
	inv2 := mustInvoice(t, svc, c)
	if inv2.PayableAmount != inv1.PayableAmount || inv2.QRString.String != inv1.QRString.String {
		t.Fatalf("invoice berikutnya beda: %d/%s vs %d/%s",
			inv1.PayableAmount, inv1.QRString.String, inv2.PayableAmount, inv2.QRString.String)
	}
}

// D2: Tabrakan lintas base. Budi base 150000 kode 15 (payable 150015);
// Dedi base 150010 meminta kode 5 (payable 150015) wajib ditolak.
func TestD2TabrakanLintasBase(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg150 := seedPaketPPPoE(t, svc, 150000)
	budi := seedCustomer(t, svc, "BUDI", pkg150)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, budi.ID, 15, false, 0, "", false); err != nil {
		t.Fatalf("assign budi: %v", err)
	}

	pkg150010 := seedPaketPPPoE(t, svc, 150010)
	dedi := seedCustomer(t, svc, "DEDI", pkg150010)
	_, err := svc.Reconcile.AssignFixedCode(ctx, dedi.ID, 5, false, 0, "", false)
	if err == nil {
		t.Fatalf("assign payable 150015 harus ditolak")
	}
	if !strings.Contains(err.Error(), "tabrakan") || !strings.Contains(err.Error(), "150015") {
		t.Fatalf("pesan tabrakan harus menyebut payable: %v", err)
	}
	// Auto-assign Dedi tetap jalan karena memilih kode bebas pertama.
	plan, err := svc.Reconcile.AssignFixedCode(ctx, dedi.ID, 0, false, 0, "", false)
	if err != nil {
		t.Fatalf("auto assign dedi: %v", err)
	}
	if plan.Payable == 150015 {
		t.Fatalf("auto assign menghasilkan payable tabrakan")
	}
}

// D3: Harga berubah. Paket naik 160000, kode tetap 15, payable baru 160015.
// Invoice lama unpaid tetap 150015.
func TestD3HargaBerubah(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatalf("assign: %v", err)
	}
	invLama := mustInvoice(t, svc, c) // payable 150015

	// Update harga paket ke 160000.
	months := int64(1)
	err := svc.Packages.Update(ctx, pkg.ID, PackageForm{
		Code:               pkg.Code,
		Name:               pkg.Name,
		ServiceType:        "pppoe",
		PriceIDR:           160000,
		BillingPeriodMonth: &months,
	}, 0, "")
	if err != nil {
		t.Fatalf("update harga: %v", err)
	}
	// Baris kode tetap aktif harus ikut base baru.
	code, err := svc.Reconcile.GetActiveFixedCode(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if code.PayableAmount != 160015 {
		t.Fatalf("payable kode tetap = %d, harapkan 160015", code.PayableAmount)
	}
	// Invoice lama unpaid mempertahankan payable lama.
	invCheck, err := svc.Invoices.GetByID(ctx, invLama.ID)
	if err != nil {
		t.Fatal(err)
	}
	if invCheck.Status != "unpaid" || invCheck.PayableAmount != 150015 {
		t.Fatalf("invoice lama berubah: status=%s payable=%d", invCheck.Status, invCheck.PayableAmount)
	}
	// Invoice baru memakai payable baru (base harga baru + kode tetap).
	pkgAfter, _ := svc.Packages.GetByID(ctx, pkg.ID)
	start, end := svc.Invoices.NextPeriod(ctx, c)
	invBaru, err := svc.Invoices.Create(ctx, c.ID, pkgAfter.PriceIDR, start, end, start, "manual", "system", 0, "")
	if err != nil {
		t.Fatalf("invoice baru: %v", err)
	}
	if invBaru.PayableAmount != 160015 {
		t.Fatalf("invoice baru payable = %d, harapkan 160015", invBaru.PayableAmount)
	}
}

// D4: Karantina. Berhenti 1 Jan 2027 -> payable masuk karantina 90 hari;
// assign payable sama sebelum karantina lewat ditolak.
func TestD4Karantina(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	budi := seedCustomer(t, svc, "BUDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, budi.ID, 15, false, 0, "", false); err != nil {
		t.Fatalf("assign budi: %v", err)
	}
	if err := svc.Customers.Stop(ctx, budi.ID, 0, ""); err != nil {
		t.Fatalf("stop: %v", err)
	}
	// Cek baris karantina.
	var quarantineUntil string
	if err := svc.DB.Read.QueryRow(`SELECT quarantine_until FROM customer_qris_codes
		WHERE customer_id=? AND status='quarantine'`, budi.ID).Scan(&quarantineUntil); err != nil {
		t.Fatalf("karantina tidak dibuat: %v", err)
	}
	want := support.TimeDay(support.HariIni().AddDate(0, 0, 90)).Format()
	if quarantineUntil != want {
		t.Fatalf("karantina sampai %s, harapkan %s", quarantineUntil, want)
	}
	// Assign payable sama ke pelanggan baru ditolak.
	dedi := seedCustomer(t, svc, "DEDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, dedi.ID, 15, false, 0, "", false); err == nil {
		t.Fatalf("assign payable karantina harus ditolak")
	}
}

// D5: Order sekali. Paket hotspot 15000, kode acak 101-999; payable tidak
// tabrakan dengan payable aktif pelanggan (Budi 150015) dan order pending lain.
func TestD5OrderSekaliKodeAcak(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	// Pelanggan dengan payable aktif 150015.
	pkgPPPoE := seedPaketPPPoE(t, svc, 150000)
	budi := seedCustomer(t, svc, "BUDI", pkgPPPoE)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, budi.ID, 15, false, 0, "", false); err != nil {
		t.Fatal(err)
	}
	dur := int64(1)
	hot, err := svc.Packages.Create(ctx, PackageForm{
		Code: "HS-1H", Name: "Hotspot 1 Hari", ServiceType: "hotspot",
		PriceIDR: 15000, DurationDays: &dur,
	}, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	pkgHot, _ := svc.Packages.GetByID(ctx, hot)
	for i := 0; i < 5; i++ {
		order, _, err := svc.Orders.CreateHotspot(ctx, pkgHot, "10.0.0.9", "AA:BB:CC:00:00:0"+string(rune('1'+i)), 0, 0)
		if err != nil {
			t.Fatalf("order %d: %v", i, err)
		}
		if order.PayableAmount == 150015 {
			t.Fatalf("order payable 150015 tabrakan dengan kode tetap pelanggan")
		}
		if order.UniqueCode < 101 || order.UniqueCode > 999 {
			t.Fatalf("kode acak di luar 101-999: %d", order.UniqueCode)
		}
	}
}

// D6: Claim. Claim tidak mengubah tempo; konfirmasi verified = payable
// melunasi; konfirmasi kedua tidak memajukan lagi; verified 150000 ditolak.
func TestD6ClaimAlur(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatal(err)
	}
	inv := mustInvoice(t, svc, c) // payable 150015
	before, _ := svc.Customers.GetByID(ctx, c.ID)

	claim, err := svc.Reconcile.Claim(ctx, c.ID, inv.ID, "")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	// Claim tidak mengubah tempo.
	mid, _ := svc.Customers.GetByID(ctx, c.ID)
	if mid.PaidUntil.String != before.PaidUntil.String {
		t.Fatalf("claim mengubah tempo: %s -> %s", before.PaidUntil.String, mid.PaidUntil.String)
	}

	// Konfirmasi nominal salah wajib ditolak.
	if _, err := svc.Reconcile.ConfirmClaim(ctx, claim.ID, 150000, "ref", 0, ""); err == nil {
		t.Fatalf("konfirmasi 150000 untuk payable 150015 harus ditolak")
	}

	// Konfirmasi benar.
	if _, err := svc.Reconcile.ConfirmClaim(ctx, claim.ID, 150015, "ref-bank", 0, ""); err != nil {
		t.Fatalf("konfirmasi: %v", err)
	}
	after, _ := svc.Customers.GetByID(ctx, c.ID)
	if after.PaidUntil.String == before.PaidUntil.String {
		t.Fatalf("tempo tidak maju setelah konfirmasi")
	}
	invPaid, _ := svc.Invoices.GetByID(ctx, inv.ID)
	if invPaid.Status != "paid" {
		t.Fatalf("invoice status = %s", invPaid.Status)
	}

	// Konfirmasi kedua tidak memajukan lagi.
	last := after.PaidUntil.String
	if _, err := svc.Reconcile.ConfirmClaim(ctx, claim.ID, 150015, "ref-bank", 0, ""); err == nil {
		t.Fatalf("konfirmasi kedua harus ditolak (claim sudah diproses)")
	}
	after2, _ := svc.Customers.GetByID(ctx, c.ID)
	if after2.PaidUntil.String != last {
		t.Fatalf("tempo maju 2 kali: %s -> %s", last, after2.PaidUntil.String)
	}
}

// D8: Saldo persisten. Invoice tertua base 150000. Bayar 100000 -> saldo
// 100000, invoice tetap unpaid. Bayar lagi 60000 -> saldo 160000, invoice
// lunas 150000, sisa saldo 10000.
func TestD8SaldoPersisten(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)
	// Tanpa kode tetap agar base == payable? Invoice dengan kode tetap tidak ada
	// di test ini, jadi payable = base = 150000 (unique_code 0).
	inv := mustInvoiceNoFixedCode(t, svc, c)

	// Pembayaran persisten 100000 via alokasi (webhook persistent).
	tx, err := svc.DB.Write.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PaymentAccts.allocatePersistent(ctx, tx, c.ID, 100000, "midtrans", "ref-1"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("alokasi 1: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	mid, _ := svc.Customers.GetByID(ctx, c.ID)
	if mid.BalanceIDR != 100000 {
		t.Fatalf("saldo = %d, harapkan 100000", mid.BalanceIDR)
	}
	invMid, _ := svc.Invoices.GetByID(ctx, inv.ID)
	if invMid.Status != "unpaid" {
		t.Fatalf("invoice harus tetap unpaid, dapat %s", invMid.Status)
	}

	tx2, err := svc.DB.Write.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PaymentAccts.allocatePersistent(ctx, tx2, c.ID, 60000, "midtrans", "ref-2"); err != nil {
		_ = tx2.Rollback()
		t.Fatalf("alokasi 2: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatal(err)
	}
	after, _ := svc.Customers.GetByID(ctx, c.ID)
	if after.BalanceIDR != 10000 {
		t.Fatalf("saldo akhir = %d, harapkan 10000", after.BalanceIDR)
	}
	invAfter, _ := svc.Invoices.GetByID(ctx, inv.ID)
	if invAfter.Status != "paid" || invAfter.PaidAmount.Int64 != 150000 {
		t.Fatalf("invoice: status=%s paid_amount=%v", invAfter.Status, invAfter.PaidAmount)
	}
}

func mustInvoiceNoFixedCode(t *testing.T, svc *Service, c *Customer) *Invoice {
	t.Helper()
	start, end := svc.Invoices.NextPeriod(context.Background(), c)
	// Tanpa payload QRIS agar unique_code 0 (payable = base).
	old := svc.Env.QrisStaticPayload
	svc.Env.QrisStaticPayload = ""
	defer func() { svc.Env.QrisStaticPayload = old }()
	inv, err := svc.Invoices.Create(context.Background(), c.ID, 150000, start, end, start, "manual", "system", 0, "")
	if err != nil {
		t.Fatalf("invoice: %v", err)
	}
	return inv
}

// Regresi konfirmasi ekstra (4.8): webhook dobel tidak membuat voucher dobel
// dan event idempotency (D10 diuji di server test).
func TestQuarantineRelease(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatal(err)
	}
	if err := svc.Customers.Stop(ctx, c.ID, 0, ""); err != nil {
		t.Fatal(err)
	}
	// Karantina belum lewat: tidak rilis.
	if n, err := svc.Reconcile.ReleaseQuarantineExpired(ctx); err != nil || n != 0 {
		t.Fatalf("karantina belum lewat rilis: n=%d err=%v", n, err)
	}
	// Paksa quarantine_until lewat.
	if _, err := svc.DB.Write.Exec(`UPDATE customer_qris_codes SET quarantine_until='2020-01-01' WHERE customer_id=?`, c.ID); err != nil {
		t.Fatal(err)
	}
	n, err := svc.Reconcile.ReleaseQuarantineExpired(ctx)
	if err != nil || n != 1 {
		t.Fatalf("rilis karantina = %d err=%v", n, err)
	}
}

// Poster invoice QR tetap mengikuti layout §15.3 (merchant dan NMID dari
// payload, nominal terkunci, tanpa hardcode).
func TestPosterInvoiceQRtetap(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "BUDI", pkg)
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatal(err)
	}
	inv := mustInvoice(t, svc, c)
	poster, err := svc.Reconcile.PosterForInvoice(inv, inv.BaseAmount)
	if err != nil {
		t.Fatalf("poster: %v", err)
	}
	if poster.Merchant != "WARUNG UJI CITA" {
		t.Fatalf("merchant poster = %q", poster.Merchant)
	}
	if poster.NMIDMasked == "" || !strings.Contains(poster.NMIDMasked, "****") {
		t.Fatalf("NMID tidak ter-mask: %q", poster.NMIDMasked)
	}
	if poster.Payable != 150015 {
		t.Fatalf("payable poster = %d", poster.Payable)
	}
	list, err := qris.ParseTLV(inv.QRString.String)
	if err != nil {
		t.Fatal(err)
	}
	_ = list
	_ = errors.Is
}

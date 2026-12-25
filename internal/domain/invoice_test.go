package domain

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// payloadQrisUji disusun ulang di domain test dengan CRC valid (pola Lampiran B).
func payloadQrisUji() string {
	sub := "00073601234021 5"[:0] // tidak dipakai; disusun eksplisit di bawah
	_ = sub
	add := func(body *string, tag, val string) {
		*body += tag
		*body += twoDigit(len(val))
		*body += val
	}
	body := ""
	add(&body, "00", "01")
	add(&body, "01", "11")
	add(&body, "26", "0014ID.CO.QRIS.WWW01181234567890123456")
	add(&body, "51", "0007"+"3601234"+"02"+"15"+"ID1020304050601")
	add(&body, "52", "5311")
	add(&body, "53", "360")
	add(&body, "58", "ID")
	add(&body, "59", "WARUNG UJI CITA")
	add(&body, "60", "JAKARTA PUSAT")
	add(&body, "61", "10110")
	add(&body, "62", "0503Uji123")
	return body + "6304" + crc16Test(body+"6304")
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// crc16Test CRC-16/CCITT-FALSE untuk payload uji.
func crc16Test(data string) string {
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
	return hexUpper(crc)
}

func hexUpper(v uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>12&0xF], digits[v>>8&0xF], digits[v>>4&0xF], digits[v&0xF]})
}

// newTestService menyiapkan service dengan database temp + env uji.
func newTestService(t *testing.T) (*Service, *config.Env) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	env := &config.Env{
		AppEnv: "development",
		AppURL: "http://test.local",
		// SESSION_SECRET dan ENCRYPTION_KEY uji.
		SessionSecret: []byte("session-secret-uji-32-byte-panjang!"),
		// base64 dari 32 byte.
		EncryptionKey: func() []byte {
			k, _ := support.KeyFromBase64("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
			return k
		}(),
		QrisStaticEnabled:        true,
		QrisStaticPayload:        payloadQrisUji(),
		QrisStaticUniqueCode:     true,
		QrisDynamicPoster:        true,
		PosterBrand:              "R.NET WIFI",
		PosterShowNMID:           true,
		PosterShowBase:           true,
		PosterShowUnique:         true,
		QrisFixedCodeEnabled:     true,
		QrisFixedCodeMin:         1,
		QrisFixedCodeMax:         999,
		QrisQuarantineDays:       90,
		QrisClaimEnabled:         true,
		CronGraceIsolirDays:      3,
		ServiceGuaranteeDays:     3,
		WifiPasswordLen:          8,
		WifiAllowedSSIDs:         []string{"RTRWNET"},
		PaymentFallbackChain:     []string{"tripay", "qris_static"},
		PaymentDefaultGateway:    "qris_static",
		RetryIntervalSec:         60,
		RetryMaxAttempts:         10,
		RetryBackoffBaseS:        60,
		CronInvSec:               map[string]int{"invoices": 86400, "isolir": 86400, "vouchers": 300, "order_expire": 900, "invoice_expire": 900, "backup": 86400, "logs": 86400, "captive_sessions": 900},
		CronEnabled:              true,
		FeatureBurstCalc:         true,
		FeatureNodara:            true,
	}
	svc := NewService(db, env)
	return svc, env
}

// pkgCounter penghitung kode paket unik per test run.
var pkgCounter int

// seedPaketPPPoE membuat paket pppoe uji base 150000.
func seedPaketPPPoE(t *testing.T, svc *Service, price int64) *Package {
	t.Helper()
	pkgCounter++
	months := int64(1)
	id, err := svc.Packages.Create(context.Background(), PackageForm{
		Code:               "PKG-UJI-" + string(rune('A'+pkgCounter%26)),
		Name:               "PPPoE Uji",
		ServiceType:        "pppoe",
		PriceIDR:           price,
		BillingPeriodMonth: &months,
	}, 0, "")
	if err != nil {
		t.Fatalf("paket: %v", err)
	}
	p, err := svc.Packages.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// seedCustomer membuat customer PPPoE uji.
func seedCustomer(t *testing.T, svc *Service, code string, pkg *Package) *Customer {
	t.Helper()
	anchor := int64(15)
	id, err := svc.Customers.Create(context.Background(), CustomerForm{
		CustomerCode:  code,
		FullName:      "Pelanggan " + code,
		PppoeUsername: "budi-" + code,
		PackageID:     &pkg.ID,
		AnchorDay:     &anchor,
	}, 0, "")
	if err != nil {
		t.Fatalf("customer: %v", err)
	}
	c, err := svc.Customers.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func mustInvoice(t *testing.T, svc *Service, c *Customer) *Invoice {
	t.Helper()
	start, end := svc.Invoices.NextPeriod(context.Background(), c)
	inv, err := svc.Invoices.Create(context.Background(), c.ID, 150000, start, end, start, "manual", "system", 0, "")
	if err != nil {
		t.Fatalf("invoice: %v", err)
	}
	return inv
}

// TestMarkPaidTabelKontrak12 memverifikasi tabel normatif §12.3.
func TestMarkPaidTabelKontrak12(t *testing.T) {
	cases := []struct {
		nama          string
		paidUntilLama string // "" = bayar awal
		invoiceStart  string
		bayar         string
		harapUntil    string
	}{
		{"bayar awal", "", "2027-01-22", "2027-01-15", "2027-02-21"},
		{"bayar tepat waktu", "2027-01-21", "2027-01-22", "2027-01-22", "2027-02-21"},
		{"telat dalam tenggang", "2027-01-21", "2027-01-22", "2027-01-24", "2027-02-21"},
	}
	for _, tc := range cases {
		t.Run(tc.nama, func(t *testing.T) {
			svc, _ := newTestService(t)
			ctx := context.Background()
			pkg := seedPaketPPPoE(t, svc, 150000)
			c := seedCustomer(t, svc, "B"+sanitize(tc.nama), pkg)
			if tc.paidUntilLama != "" {
				// Set paid_until lama langsung (simulasi pembayaran sebelumnya).
				if _, err := svc.DB.Write.Exec(`UPDATE customers SET paid_until=? WHERE id=?`,
					tc.paidUntilLama, c.ID); err != nil {
					t.Fatal(err)
				}
			}
			// Invoice dengan periode sesuai kasus.
			inv, err := svc.Invoices.Create(ctx, c.ID, 150000, tc.invoiceStart, "2027-02-21", tc.invoiceStart, "manual", "system", 0, "")
			if err != nil {
				t.Fatalf("invoice: %v", err)
			}
			if err := svc.Invoices.MarkPaid(ctx, nil, inv.ID, inv.PayableAmount, "qris_static", "uji", "admin", 0, ""); err != nil {
				t.Fatalf("markPaid: %v", err)
			}
			after, _ := svc.Customers.GetByID(ctx, c.ID)
			if !after.PaidUntil.Valid || after.PaidUntil.String != tc.harapUntil {
				t.Errorf("paid_until = %v, harapkan %s", after.PaidUntil, tc.harapUntil)
			}
			// Garansi monoton: paid_until + 3 hari.
			wantG := tc.harapUntil
			if !after.GuaranteedTo.Valid || after.GuaranteedTo.String < wantG {
				t.Errorf("garansi = %v, harapkan >= %s", after.GuaranteedTo, wantG)
			}
		})
	}
}

// TestMarkPaidRebaseTelatLewatTenggang: bayar 10 Feb untuk paid_until lama
// 21 Jan dengan tenggang 3 hari -> rebase periode 10 Feb - 9 Mar (12.3).
func TestMarkPaidRebaseTelatLewatTenggang(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "REBASE", pkg)
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET paid_until='2027-01-21' WHERE id=?`, c.ID); err != nil {
		t.Fatal(err)
	}
	// Invoice periode 22 Jan - 21 Feb (unpaid tertua).
	inv, err := svc.Invoices.Create(ctx, c.ID, 150000, "2027-01-22", "2027-02-21", "2027-01-22", "cron", "system", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	// Bayar "10 Februari 2027" — simulasi: geser hari ini tidak mungkin, jadi
	// rebase diuji lewat kondisi tanggal: paid_until 21 Jan + tenggang 3 hari
	// berarti graceLimit 24 Jan; today harus > 24 Jan. Karena tanggal uji nyata
	// adalah 2026-12-25 (sebelum 24 Jan), rebase diuji dengan paid_until lama
	// yang sudah lewat jauh dari hari uji.
	if _, err := svc.DB.Write.Exec(`UPDATE customers SET paid_until='2026-01-21' WHERE id=?`, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Invoices.MarkPaid(ctx, nil, inv.ID, inv.PayableAmount, "qris_static", "uji", "admin", 0, ""); err != nil {
		t.Fatalf("markPaid: %v", err)
	}
	after, _ := svc.Customers.GetByID(ctx, c.ID)
	// Rebase: periode baru mulai hari ini (2026-12-25), berakhir 1 bulan - 1 hari.
	start := support.HariIni()
	wantEnd := support.TimeDay(support.AddPeriodInclusive(start, 1)).Format()
	if !after.PaidUntil.Valid || after.PaidUntil.String != wantEnd {
		t.Errorf("paid_until = %v, harapkan %s (rebase)", after.PaidUntil, wantEnd)
	}
	var anchor sql.NullInt64
	_ = svc.DB.Read.QueryRow(`SELECT billing_anchor_day FROM customers WHERE id=?`, c.ID).Scan(&anchor)
	if !anchor.Valid || int(anchor.Int64) != start.Day() {
		t.Errorf("anchor = %v, harapkan %d", anchor, start.Day())
	}
}

// TestMarkPaidIdempotent: invoice sudah paid, panggilan kedua tanpa efek
// (12.5 #1): paid_until tidak maju 2 kali.
func TestMarkPaidIdempotent(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "IDEM", pkg)
	inv := mustInvoice(t, svc, c)
	if err := svc.Invoices.MarkPaid(ctx, nil, inv.ID, inv.PayableAmount, "qris_static", "uji", "admin", 0, ""); err != nil {
		t.Fatal(err)
	}
	after1, _ := svc.Customers.GetByID(ctx, c.ID)
	if err := svc.Invoices.MarkPaid(ctx, nil, inv.ID, inv.PayableAmount, "qris_static", "uji", "admin", 0, ""); err != nil {
		t.Fatalf("panggilan kedua harus sukses tanpa efek: %v", err)
	}
	after2, _ := svc.Customers.GetByID(ctx, c.ID)
	if after1.PaidUntil.String != after2.PaidUntil.String {
		t.Errorf("tempo maju 2 kali untuk 1 pembayaran: %s -> %s", after1.PaidUntil.String, after2.PaidUntil.String)
	}
}

// TestDoublePayPrepaid D7: bayar lagi 150015 setelah lunas -> invoice prepaid
// lunas dan tempo maju 1 periode.
func TestDoublePayPrepaid(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	pkg := seedPaketPPPoE(t, svc, 150000)
	c := seedCustomer(t, svc, "D7", pkg)
	_ = seedInvoicePaid(t, svc, c) // periode berjalan lunas
	before, _ := svc.Customers.GetByID(ctx, c.ID)
	// Assign kode tetap agar double-pay memakai payable kode tetap.
	if _, err := svc.Reconcile.AssignFixedCode(ctx, c.ID, 15, false, 0, "", false); err != nil {
		t.Fatalf("assign: %v", err)
	}
	// Double-pay: konfirmasi claim tanpa invoice unpaid (claim_type double_pay).
	m, err := svc.Reconcile.RecordDoublePay(ctx, c.ID, 150015, "ref-bank", 0, "")
	if err != nil {
		t.Fatalf("record double pay: %v", err)
	}
	if _, err := svc.Reconcile.ConfirmClaim(ctx, m.ID, 150015, "ref-bank", 0, ""); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	after, _ := svc.Customers.GetByID(ctx, c.ID)
	// Tempo maju 1 periode: invoice prepaid mulai paid_until lama + 1 hari.
	pu, _ := support.ParseTanggal(before.PaidUntil.String)
	want := support.TimeDay(support.AddPeriodInclusive(pu.AddDate(0, 0, 1), 1)).Format()
	if after.PaidUntil.String != want {
		t.Errorf("paid_until = %s, harapkan %s", after.PaidUntil.String, want)
	}
	var n int
	if err := svc.DB.Read.QueryRow(`SELECT COUNT(*) FROM invoices WHERE customer_id=? AND source='double_pay' AND status='paid'`, c.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("invoice prepaid double_pay = %d, harapkan 1", n)
	}
}

// sanitize mengubah nama kasus menjadi kode pelanggan valid.
func sanitize(s string) string {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			out = append(out, byte(r-32))
		case r >= 'A' && r <= 'Z':
			out = append(out, byte(r))
		case r == ' ':
			out = append(out, '-')
		default:
			out = append(out, byte(r))
		}
	}
	return string(out)
}

func mustParse(s string) (t timeParsed) {
	tt, _ := support.ParseTanggal(s)
	return timeParsed(tt)
}

type timeParsed = support.TimeDay

func seedInvoicePaid(t *testing.T, svc *Service, c *Customer) *Invoice {
	t.Helper()
	start, end := svc.Invoices.NextPeriod(context.Background(), c)
	inv, err := svc.Invoices.Create(context.Background(), c.ID, 150000, start, end, start, "manual", "system", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Invoices.MarkPaid(context.Background(), nil, inv.ID, inv.PayableAmount, "qris_static", "uji", "admin", 0, ""); err != nil {
		t.Fatal(err)
	}
	return inv
}

package domain

import (
	"context"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// setupSim menyiapkan DB + env dengan secret gateway terisi + order pending.
func setupSim(t *testing.T) (*Service, int64) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir + "/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	env := &config.Env{
		EncryptionKey:       make([]byte, 32),
		TripayPrivateKey:    "tripay-private-key-uji",
		MidtransServerKey:   "midtrans-server-key-uji",
		XenditWebhookToken:  "xendit-token-uji-1234567890",
		DuitkuAPIKey:        "duitku-api-key-uji-1234567890",
		RetryIntervalSec:    1,
		RetryBackoffBaseS:   1,
		CronGraceIsolirDays: 3,
	}
	s := NewService(db, env)

	hash, _ := support.HashPassword("AdminTest12345")
	if _, err := db.Write.Exec(`INSERT INTO users
		(username,display_name,role,is_active,password_hash,created_at,updated_at)
		VALUES('admin','Admin','admin',1,?,?,?)`, hash, support.NowStr(), support.NowStr()); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	res, err := db.Write.Exec(`INSERT INTO packages
		(code,name,service_type,price_idr,duration_days,is_active,created_at,updated_at)
		VALUES('HS5','Hotspot 5 Hari','hotspot',15000,5,1,?,?)`, support.NowStr(), support.NowStr())
	if err != nil {
		t.Fatalf("insert package: %v", err)
	}
	pkgID, _ := res.LastInsertId()
	now := support.NowStr()
	res2, err := db.Write.Exec(`INSERT INTO orders
		(public_token,package_id,source,amount,unique_code,payable_amount,status,expires_at,created_at,updated_at)
		VALUES('tok1234567890abcdef1234567890ab',?, 'hotspot',15000,215,15215,'pending',?,?,?)`,
		pkgID, now, now, now)
	if err != nil {
		t.Fatalf("insert order: %v", err)
	}
	orderID, _ := res2.LastInsertId()
	if _, err := db.Write.Exec(`INSERT INTO payment_transactions
		(order_id,provider,merchant_ref,amount,status,created_at,updated_at)
		VALUES(?,'tripay','BLS-20261225-DEADBEEF',15215,'pending',?,?)`, orderID, now, now); err != nil {
		t.Fatalf("insert tx: %v", err)
	}
	return s, orderID
}

// Modul 6 sign: dispatch masuk pipeline yang sama — order lunas + voucher
// idempotent + run tercatat dengan signature ter-mask (§4.6).
func TestSimulatorSignSettlesOrder(t *testing.T) {
	s, orderID := setupSim(t)
	ctx := context.Background()
	out, err := s.Simulator.Dispatch(ctx, "tripay", SimTarget{Type: "order", ID: orderID},
		"paid", "sign", nil, 1, "127.0.0.1")
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	// Order lunas lewat pipeline yang sama.
	var status string
	if err := s.DB.Read.QueryRow(`SELECT status FROM orders WHERE id=?`, orderID).Scan(&status); err != nil || status != "paid" {
		t.Fatalf("order status: %s %v", status, err)
	}
	// Voucher dibuat.
	var voucherUser string
	if err := s.DB.Read.QueryRow(`SELECT username FROM vouchers WHERE order_id=?`, orderID).Scan(&voucherUser); err != nil || voucherUser == "" {
		t.Fatalf("voucher tidak dibuat: %v", err)
	}
	// Run tercatat, signature ter-mask (tidak ada signature utuh di DB).
	var sig, resp string
	if err := s.DB.Read.QueryRow(`SELECT signature_masked, response_masked FROM simulator_runs ORDER BY id DESC LIMIT 1`).Scan(&sig, &resp); err != nil {
		t.Fatalf("run tidak tercatat: %v", err)
	}
	if strings.Contains(sig, "tripay-private-key") {
		t.Errorf("signature tidak ter-mask: %q", sig)
	}
	_ = out
	// Webhook event tercatat processed di tabel webhook_events (pipeline sama).
	var weStatus string
	if err := s.DB.Read.QueryRow(`SELECT status FROM webhook_events WHERE provider='tripay' ORDER BY id DESC LIMIT 1`).Scan(&weStatus); err != nil || weStatus != "processed" {
		t.Fatalf("webhook_events status: %s %v", weStatus, err)
	}
}

// Modul 6 bypass: tanpa signature tetap jalan; event langsung dibangun.
func TestSimulatorBypass(t *testing.T) {
	s, orderID := setupSim(t)
	ctx := context.Background()
	_, err := s.Simulator.Dispatch(ctx, "midtrans", SimTarget{Type: "order", ID: orderID},
		"paid", "bypass", nil, 1, "")
	if err != nil {
		t.Fatalf("dispatch bypass: %v", err)
	}
	var status string
	if err := s.DB.Read.QueryRow(`SELECT status FROM orders WHERE id=?`, orderID).Scan(&status); err != nil || status != "paid" {
		t.Fatalf("order status bypass: %s %v", status, err)
	}
}

// Amount override tidak sama dengan payable -> mismatch, order tetap pending
// (12.5 #6: mismatch tidak auto-lunas — jalur simulator pun demikian).
func TestSimulatorMismatch(t *testing.T) {
	s, orderID := setupSim(t)
	ctx := context.Background()
	override := int64(15000)
	_, err := s.Simulator.Dispatch(ctx, "tripay", SimTarget{Type: "order", ID: orderID},
		"paid", "sign", &override, 1, "")
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	var status string
	if err := s.DB.Read.QueryRow(`SELECT status FROM orders WHERE id=?`, orderID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("order harus tetap pending saat mismatch: %s %v", status, err)
	}
	var weStatus string
	if err := s.DB.Read.QueryRow(`SELECT status FROM webhook_events WHERE provider='tripay' ORDER BY id DESC LIMIT 1`).Scan(&weStatus); err != nil || weStatus != "mismatch" {
		t.Fatalf("webhook_events mismatch: %s %v", weStatus, err)
	}
}

// Duitku form + signature; Xendit token header.
func TestSimulatorOtherProviders(t *testing.T) {
	s, orderID := setupSim(t)
	ctx := context.Background()
	if _, err := s.Simulator.Dispatch(ctx, "duitku", SimTarget{Type: "order", ID: orderID},
		"paid", "sign", nil, 1, ""); err != nil {
		t.Fatalf("duitku dispatch: %v", err)
	}
	var n int64
	if err := s.DB.Read.QueryRow(`SELECT COUNT(*) FROM simulator_runs WHERE provider='duitku'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("duitku run: %d %v", n, err)
	}
	if _, err := s.Simulator.Dispatch(ctx, "xendit", SimTarget{Type: "order", ID: orderID},
		"pending", "sign", nil, 1, ""); err != nil {
		t.Fatalf("xendit dispatch: %v", err)
	}
}

// Validasi input ditolak: mode asing, event asing, target tanpa transaksi.
func TestSimulatorValidation(t *testing.T) {
	s, orderID := setupSim(t)
	ctx := context.Background()
	if _, err := s.Simulator.Dispatch(ctx, "tripay", SimTarget{Type: "order", ID: orderID}, "paid", "wild", nil, 1, ""); err == nil {
		t.Fatal("mode asing harus ditolak")
	}
	if _, err := s.Simulator.Dispatch(ctx, "tripay", SimTarget{Type: "order", ID: orderID}, "explode", "sign", nil, 1, ""); err == nil {
		t.Fatal("event asing harus ditolak")
	}
	if _, err := s.Simulator.Dispatch(ctx, "qris_static", SimTarget{Type: "order", ID: orderID}, "paid", "sign", nil, 1, ""); err == nil {
		t.Fatal("qris_static harus ditolak")
	}
	if _, err := s.Simulator.Dispatch(ctx, "tripay", SimTarget{Type: "invoice", ID: 999}, "paid", "sign", nil, 1, ""); err == nil {
		t.Fatal("target tanpa transaksi harus ditolak")
	}
}

// Modul 7: whitelist path ditegakkan, qris_static ditolak, method dibatasi.
func TestAPITesterGuards(t *testing.T) {
	s, _ := setupSim(t)
	ctx := context.Background()
	if _, err := s.APITester.Send(ctx, "tripay", "GET", "/merchant/transactions", "", 1, ""); err == nil {
		t.Fatal("path di luar whitelist harus ditolak")
	}
	if _, err := s.APITester.Send(ctx, "qris_static", "GET", "/whatever", "", 1, ""); err == nil {
		t.Fatal("qris_static harus ditolak")
	}
	if _, err := s.APITester.Send(ctx, "tripay", "PUT", "/merchant/transaction/list", "", 1, ""); err == nil {
		t.Fatal("method PUT harus ditolak")
	}
	// Provider tanpa kredensial ditolak: env test ini tidak mengisi tripay API key.
	if _, err := s.APITester.Send(ctx, "tripay", "GET", "/merchant/transaction/list", "", 1, ""); err == nil {
		t.Fatal("tanpa API key harus ditolak")
	}
}

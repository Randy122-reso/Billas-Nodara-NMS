package domain

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// OrderService membuat order hotspot dan captive (Modul 1, 5, 14.1, 14.4).
type OrderService struct{ Core }

// Order adalah baris orders.
type Order struct {
	ID            int64
	PublicToken   string
	Source        string
	PackageID     int64
	PackageName   string
	CustomerID    sql.NullInt64
	RouterID      sql.NullInt64
	ClientIP      string
	ClientMAC     string
	Amount        int64
	UniqueCode    int64
	PayableAmount int64
	Status        string
	ExpiresAt     string
	PaidAt        sql.NullString
}

// GetByToken membaca order berdasarkan public_token 32 hex.
func (s *OrderService) GetByToken(ctx context.Context, token string) (*Order, error) {
	var o Order
	err := s.DB.Read.QueryRowContext(ctx, `SELECT o.id, o.public_token, o.source, o.package_id,
		p.name, o.customer_id, o.router_id, o.client_ip, o.client_mac, o.amount, o.unique_code,
		o.payable_amount, o.status, o.expires_at, o.paid_at
		FROM orders o JOIN packages p ON p.id=o.package_id WHERE o.public_token=?`, token).
		Scan(&o.ID, &o.PublicToken, &o.Source, &o.PackageID, &o.PackageName, &o.CustomerID,
			&o.RouterID, &o.ClientIP, &o.ClientMAC, &o.Amount, &o.UniqueCode,
			&o.PayableAmount, &o.Status, &o.ExpiresAt, &o.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// randomUniqueCode menghasilkan kode acak 101-999 dari crypto/rand.
func randomUniqueCode() (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(899)) // 0..898
	if err != nil {
		return 0, err
	}
	return 101 + n.Int64(), nil
}

// CreateHotspot membuat order sekali bayar dengan QRIS statis nominal
// terkunci: kode acak 101-999 yang payable-nya tidak tabrakan dengan
// payable aktif kode tetap dan order pending lain (kontrak 4.8, 12.6).
// Order expire 15 menit; maksimal 20 percobaan kode.
func (s *OrderService) CreateHotspot(ctx context.Context, pkg *Package, ip, mac string, customerID, routerID int64) (*Order, *qris.PosterData, error) {
	return s.create(ctx, "hotspot", pkg, ip, mac, customerID, routerID)
}

// CreateCaptive sama, source captive_portal.
func (s *OrderService) CreateCaptive(ctx context.Context, pkg *Package, ip, mac string, customerID, routerID int64) (*Order, *qris.PosterData, error) {
	return s.create(ctx, "captive_portal", pkg, ip, mac, customerID, routerID)
}

func (s *OrderService) create(ctx context.Context, source string, pkg *Package, ip, mac string, customerID, routerID int64) (*Order, *qris.PosterData, error) {
	if s.Env.QrisStaticEnabled == false || s.Env.QrisStaticPayload == "" {
		return nil, nil, &ErrDitolak{Alasan: "QRIS statis belum dikonfigurasi; order tidak bisa dibuat"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var uniqueCode int64
	found := false
	for attempt := 0; attempt < 20; attempt++ {
		code, err := randomUniqueCode()
		if err != nil {
			return nil, nil, err
		}
		payable := pkg.PriceIDR + code
		if s.S.Reconcile.payableCollision(ctx, tx, payable, customerID) == "" {
			uniqueCode = code
			found = true
			break
		}
	}
	if !found {
		// Gagal 20 percobaan: order ditolak dengan pesan coba lagi (12.6).
		return nil, nil, &ErrDitolak{Alasan: "kode unik tidak tersedia saat ini, coba lagi"}
	}
	payable := pkg.PriceIDR + uniqueCode

	payload, err := qris.WithAmount(s.Env.QrisStaticPayload, payable)
	if err != nil {
		return nil, nil, &ErrDitolak{Alasan: "payload QRIS tidak valid: " + err.Error()}
	}

	token, err := support.RandomHex(16) // public_token 32 karakter hex (kontrak Bab 13)
	if err != nil {
		return nil, nil, err
	}
	expires := support.FormatWaktu(support.Now().Add(15 * time.Minute))
	var custAny, routerAny any
	if customerID > 0 {
		custAny = customerID
	}
	if routerID > 0 {
		routerAny = routerID
	}
	now := support.NowStr()
	res, err := tx.ExecContext(ctx, `INSERT INTO orders
		(public_token,source,package_id,customer_id,router_id,client_ip,client_mac,
		 amount,unique_code,payable_amount,status,expires_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,'pending',?,?,?)`,
		token, source, pkg.ID, custAny, routerAny, ip, mac,
		pkg.PriceIDR, uniqueCode, payable, expires, now, now)
	if err != nil {
		return nil, nil, err
	}
	orderID, _ := res.LastInsertId()

	// Transaksi pembayaran QRIS statis dengan merchant_ref normatif.
	merchantRef, err := newMerchantRef()
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO payment_transactions
		(provider,merchant_ref,order_id,amount,status,qr_string,expires_at,created_at,updated_at)
		VALUES('qris_static',?,?,?,'pending',?,?,?,?)`,
		merchantRef, orderID, payable, payload, expires, now, now); err != nil {
		return nil, nil, err
	}
	if err := s.S.Audit.Write(ctx, tx, "system", 0, ActOrderCreated, "order", orderID,
		fmt.Sprintf(`{"source":%q,"payable":%d,"kode":%d}`, source, payable, uniqueCode), ip); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	order, err := s.GetByToken(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	var poster *qris.PosterData
	if s.Env.QrisDynamicPoster {
		poster, err = qris.NewPosterData(s.Env.QrisStaticPayload, s.Env.PosterBrand, s.Env.PosterLogo,
			s.Env.PosterShowNMID, s.Env.PosterShowBase, s.Env.PosterShowUnique, true,
			pkg.PriceIDR, uniqueCode, payable)
		if err != nil && !errors.Is(err, qris.ErrPosterDisabled) {
			return order, nil, nil // poster gagal tidak menggagalkan order
		}
	}
	return order, poster, nil
}

// newMerchantRef BLS-<YYYYMMDD>-<8 hex> (kontrak Bab 13).
func newMerchantRef() (string, error) {
	h, err := support.RandomHex(4)
	if err != nil {
		return "", err
	}
	return "BLS-" + support.HariIni().Format("20060102") + "-" + h, nil
}

// ExpirePending cron order_expire.
func (s *OrderService) ExpirePending(ctx context.Context) (int64, error) {
	now := support.NowStr()
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE orders SET status='expired', updated_at=?
		WHERE status='pending' AND expires_at <= ?`, now, now)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		res2, err := s.DB.Write.ExecContext(ctx, `UPDATE payment_transactions SET status='expired', updated_at=?
			WHERE status='pending' AND order_id IN (SELECT id FROM orders WHERE status='expired')`, now)
		if err == nil {
			_, _ = res2.RowsAffected()
		}
	}
	return n, nil
}

// MarkPaidByMerchantRef menandai order lunas dari webhook terverifikasi.
// Idempotent: order sudah paid langsung sukses tanpa efek kedua (12.5).
func (s *OrderService) MarkPaidByMerchantRef(ctx context.Context, merchantRef string, paidAt string, method string) (*Order, error) {
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var orderID int64
	var status string
	err = tx.QueryRowContext(ctx, `SELECT o.id, o.status FROM orders o
		JOIN payment_transactions t ON t.order_id=o.id WHERE t.merchant_ref=?`, merchantRef).
		Scan(&orderID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "pending" {
		if status == "paid" {
			if ownsErr := tx.Commit(); ownsErr != nil {
				return nil, ownsErr
			}
			return s.getOrderByID(ctx, orderID)
		}
		return nil, &ErrDitolak{Alasan: "order berstatus " + status}
	}
	now := support.NowStr()
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET status='paid', paid_at=?, updated_at=? WHERE id=?`,
		paidAt, now, orderID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payment_transactions SET status='paid', paid_at=?, payment_method=?, updated_at=? WHERE merchant_ref=?`,
		paidAt, method, now, merchantRef); err != nil {
		return nil, err
	}
	if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActOrderPaid, "order", orderID,
		fmt.Sprintf(`{"merchant_ref":%q}`, merchantRef), ""); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getOrderByID(ctx, orderID)
}

func (s *OrderService) getOrderByID(ctx context.Context, id int64) (*Order, error) {
	var token string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT public_token FROM orders WHERE id=?`, id).Scan(&token); err != nil {
		return nil, err
	}
	return s.GetByToken(ctx, token)
}

package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// ReconciliationService adalah inti Modul 8 (Bab 4.8, §12.6, Lampiran D):
// kode tetap per pelanggan, claim, konfirmasi manual, unmatched, double-pay.
type ReconciliationService struct{ Core }

// FixedCode adalah baris customer_qris_codes.
type FixedCode struct {
	ID            int64
	CustomerID    int64
	FixedCode     int64
	BaseAmount    int64
	PayableAmount int64
	Status        string
	QuarantineTo  sql.NullString
}

// GetActiveFixedCode membaca kode tetap aktif pelanggan (1 aktif per pelanggan,
// dijaga unique partial index).
func (s *ReconciliationService) GetActiveFixedCode(ctx context.Context, customerID int64) (*FixedCode, error) {
	var f FixedCode
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, customer_id, fixed_code, base_amount,
                payable_amount, status, quarantine_until
                FROM customer_qris_codes WHERE customer_id=? AND status='active'`, customerID).
		Scan(&f.ID, &f.CustomerID, &f.FixedCode, &f.BaseAmount, &f.PayableAmount, &f.Status, &f.QuarantineTo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// AssignPlan adalah hasil rencana assign (untuk dry-run CLI dan preview admin).
type AssignPlan struct {
	CustomerID  int64
	FixedCodeID int64
	FixedCode   int64
	BaseAmount  int64
	Payable     int64
	Tabrakan    bool
	TabrakanDgn string // deskripsi payable yang tabrakan
}

// payableCollision mengembalikan deskripsi tabrakan payable, atau "" bila aman.
// Payable tidak boleh sama dengan payable aktif pelanggan lain, payable
// karantina yang belum lewat, dan payable order pending aktif (§12.6).
func (s *ReconciliationService) payableCollision(ctx context.Context, tx *sql.Tx, payable int64, excludeCustomerID int64) string {
	// Satu queryer saja: transaksi bila ada, Read pool bila tidak.
	// QueryRow wajib selalu di-Scan agar koneksi kembali ke pool
	// (Row yang ditinggal tanpa Scan memegang koneksi selamanya).
	type rowQuerier interface {
		QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	}
	var qx rowQuerier = s.DB.Read
	if tx != nil {
		qx = tx
	}
	q := func(sqlQuery string, args ...any) string {
		var who string
		if err := qx.QueryRowContext(ctx, sqlQuery, args...).Scan(&who); err == nil {
			return who
		}
		return ""
	}

	// Payable aktif pelanggan lain.
	if who := q(`SELECT 'pelanggan aktif ' || c.customer_code FROM customer_qris_codes q
                JOIN customers c ON c.id=q.customer_id
                WHERE q.payable_amount=? AND q.status='active' AND q.customer_id<>? LIMIT 1`,
		payable, excludeCustomerID); who != "" {
		return who
	}
	// Payable karantina yang belum lewat.
	if who := q(`SELECT 'karantina ' || c.customer_code || ' sampai ' || q.quarantine_until
                FROM customer_qris_codes q JOIN customers c ON c.id=q.customer_id
                WHERE q.payable_amount=? AND q.status='quarantine'
                  AND q.quarantine_until IS NOT NULL AND q.quarantine_until > ?
                LIMIT 1`, payable, support.NowStr()); who != "" {
		return who
	}
	// Payable order pending aktif.
	if who := q(`SELECT 'order pending ' || o.public_token FROM orders o
                WHERE o.payable_amount=? AND o.status='pending' AND o.expires_at > ? LIMIT 1`,
		payable, support.NowStr()); who != "" {
		return who
	}
	return ""
}

// findFreeCode mencari kode terkecil dari MIN..MAX yang payable-nya bebas.
func (s *ReconciliationService) findFreeCode(ctx context.Context, tx *sql.Tx, base int64, customerID int64) (int64, error) {
	for code := int64(s.Env.QrisFixedCodeMin); code <= int64(s.Env.QrisFixedCodeMax); code++ {
		payable := base + code
		if s.payableCollision(ctx, tx, payable, customerID) == "" {
			return code, nil
		}
	}
	return 0, &ErrDitolak{Alasan: fmt.Sprintf(
		"tidak ada kode bebas antara %d-%d untuk base %d", s.Env.QrisFixedCodeMin, s.Env.QrisFixedCodeMax, base)}
}

// AssignFixedCode menetapkan kode tetap untuk 1 pelanggan.
// requestedCode 0 = pilih terkecil yang bebas; kode tertentu yang tabrakan
// ditolak dengan pesan menyebut payable yang tabrakan, bukan digeser (§12.6).
func (s *ReconciliationService) AssignFixedCode(ctx context.Context, customerID int64, requestedCode int64, regenerate bool, actorID int64, ip string, dryRun bool) (*AssignPlan, error) {
	c, err := s.S.Customers.GetByID(ctx, customerID)
	if err != nil {
		return nil, err
	}
	if !c.PackageID.Valid {
		return nil, &ErrDitolak{Alasan: "pelanggan belum punya paket"}
	}
	pkg, err := s.S.Packages.GetByID(ctx, c.PackageID.Int64)
	if err != nil {
		return nil, err
	}
	base := pkg.PriceIDR

	// Pelanggan berhenti tidak boleh di-assign kode baru.
	if c.Status == "stopped" {
		return nil, &ErrDitolak{Alasan: "pelanggan berstatus berhenti; kode tidak bisa di-assign"}
	}

	// Pelanggan harus punya username PPPoE (kode tetap khusus pelanggan PPPoE).
	if !c.PppoeUsername.Valid || c.PppoeUsername.String == "" {
		return nil, &ErrDitolak{Alasan: "kode tetap hanya untuk pelanggan PPPoE"}
	}

	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	old, err := s.GetActiveFixedCode(ctx, customerID)
	hasOld := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if hasOld && !regenerate {
		// Sudah punya kode aktif dan tidak minta regenerate: kembalikan yang ada.
		return &AssignPlan{
			CustomerID: customerID, FixedCodeID: old.ID, FixedCode: old.FixedCode,
			BaseAmount: old.BaseAmount, Payable: old.PayableAmount,
		}, nil
	}

	var code int64
	if requestedCode > 0 {
		if requestedCode < int64(s.Env.QrisFixedCodeMin) || requestedCode > int64(s.Env.QrisFixedCodeMax) {
			return nil, &ErrDitolak{Alasan: fmt.Sprintf("kode harus di antara %d-%d",
				s.Env.QrisFixedCodeMin, s.Env.QrisFixedCodeMax)}
		}
		code = requestedCode
		if who := s.payableCollision(ctx, tx, base+code, customerID); who != "" && !(hasOld && old.PayableAmount == base+code) {
			return nil, &ErrDitolak{Alasan: fmt.Sprintf("payable %d tabrakan dengan %s; assign ditolak, bukan digeser",
				base+code, who)}
		}
	} else {
		code, err = s.findFreeCode(ctx, tx, base, customerID)
		if err != nil {
			return nil, err
		}
	}
	payable := base + code

	// Kode yang sama dengan nilai yang sudah aktif: tidak ada perubahan.
	if hasOld && old.FixedCode == code && old.PayableAmount == payable {
		return &AssignPlan{CustomerID: customerID, FixedCodeID: old.ID, FixedCode: code,
			BaseAmount: base, Payable: payable}, nil
	}

	plan := &AssignPlan{CustomerID: customerID, FixedCode: code, BaseAmount: base, Payable: payable}
	if dryRun {
		return plan, nil
	}

	now := support.NowStr()
	if hasOld {
		// Regenerate (§12.6 langkah 4): baris lama karantina, baris baru aktif,
		// 1 transaksi. Invoice unpaid mempertahankan payable lama (tidak disentuh).
		quarantineUntil := support.TimeDay(support.HariIni().AddDate(0, 0, s.Env.QrisQuarantineDays)).Format()
		if _, err := tx.ExecContext(ctx, `UPDATE customer_qris_codes
                        SET status='quarantine', quarantine_until=?, updated_at=? WHERE id=?`,
			quarantineUntil, now, old.ID); err != nil {
			return nil, err
		}
		if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActFixedCodeQuarantined, "customer", customerID,
			fmt.Sprintf(`{"kode":%d,"payable":%d,"sampai":%q}`, old.FixedCode, old.PayableAmount, quarantineUntil), ip); err != nil {
			return nil, err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO customer_qris_codes
                (customer_id,fixed_code,base_amount,payable_amount,status,assigned_at,created_at,updated_at)
                VALUES(?,?,?,?,'active',?,?,?)`, customerID, code, base, payable, now, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, &ErrDitolak{Alasan: fmt.Sprintf("payable %d sudah dipakai pelanggan aktif lain", payable)}
		}
		return nil, err
	}
	newID, _ := res.LastInsertId()
	action := ActFixedCodeAssigned
	if hasOld {
		action = ActFixedCodeRegen
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, action, "customer", customerID,
		fmt.Sprintf(`{"kode_tetap":%d,"payable":%d,"id":%d}`, code, payable, newID), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	plan.FixedCodeID = newID
	return plan, nil
}

// updateQrisPayableForPackage dipanggil saat harga paket berubah (D3):
// semua baris kode tetap aktif milik pelanggan paket itu wajib diperbarui
// base dan payable-nya dalam transaksi yang sama dengan perubahan harga,
// dan tabrakan payable baru wajib ditolak sebelum harga disimpan.
func (s *ReconciliationService) updateQrisPayableForPackage(ctx context.Context, tx *sql.Tx, packageID int64, newPrice int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT q.id, q.customer_id, q.fixed_code, q.payable_amount
                FROM customer_qris_codes q
                JOIN customers c ON c.id=q.customer_id
                WHERE c.package_id=? AND q.status='active'`, packageID)
	if err != nil {
		return err
	}
	type rowQ struct {
		id, cust, code, oldPayable int64
	}
	var list []rowQ
	for rows.Next() {
		var r rowQ
		if err := rows.Scan(&r.id, &r.cust, &r.code, &r.oldPayable); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := support.NowStr()
	for _, r := range list {
		newPayable := newPrice + r.code
		if newPayable == r.oldPayable {
			continue
		}
		if who := s.payableCollision(ctx, tx, newPayable, r.cust); who != "" {
			return &ErrDitolak{Alasan: fmt.Sprintf(
				"perubahan harga ditolak: payable baru %d (kode %d) tabrakan dengan %s",
				newPayable, r.code, who)}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE customer_qris_codes
                        SET base_amount=?, payable_amount=?, updated_at=? WHERE id=?`,
			newPrice, newPayable, now, r.id); err != nil {
			return err
		}
		// Invoice lama unpaid mempertahankan payable lamanya (tidak disentuh).
	}
	return nil
}

// Claim membuat claim "sudah bayar" pelanggan (4.8): status pending,
// paid_until TIDAK berubah sampai admin konfirmasi.
func (s *ReconciliationService) Claim(ctx context.Context, customerID, invoiceID int64, ip string) (*ManualQRISPayment, error) {
	if !s.Env.QrisClaimEnabled {
		return nil, &ErrDitolak{Alasan: "fitur claim sedang dimatikan"}
	}
	inv, err := s.S.Invoices.GetByID(ctx, invoiceID)
	if err != nil {
		// Data milik pelanggan lain menjawab 404 di handler (kontrak Bab 13).
		return nil, err
	}
	if inv.CustomerID != customerID {
		return nil, ErrNotFound
	}
	if inv.Status != "unpaid" {
		return nil, &ErrDitolak{Alasan: "invoice tidak sedang menunggu pembayaran"}
	}
	// 1 claim aktif per invoice.
	var exists int
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT 1 FROM manual_qris_payments
                WHERE invoice_id=? AND claim_type='claim' AND status='pending'`, invoiceID).Scan(&exists); err == nil {
		return nil, &ErrDitolak{Alasan: "claim untuk invoice ini sudah menunggu verifikasi"}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO manual_qris_payments
                (customer_id,invoice_id,claim_type,claimed_amount,payable_amount_snapshot,status,claimed_at,created_at,updated_at)
                VALUES(?,?, 'claim', ?, ?, 'pending', ?, ?, ?)`,
		customerID, invoiceID, inv.PayableAmount, inv.PayableAmount, now, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "customer", customerID, ActClaimCreated, "invoice", invoiceID,
		fmt.Sprintf(`{"claim_id":%d,"payable":%d}`, id, inv.PayableAmount), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, id)
}

// ManualQRISPayment adalah baris manual_qris_payments.
type ManualQRISPayment struct {
	ID            int64
	CustomerID    sql.NullInt64
	InvoiceID     sql.NullInt64
	InvoiceNumber string
	CustomerName  string
	ClaimType     string
	ClaimedAmount int64
	VerifiedAm    sql.NullInt64
	PayableSnap   sql.NullInt64
	Status        string
	ClaimedAt     string
	Note          string
	BankRef       string
}

// ListClaims antrean claim pending urut waktu claim tertua (SOP 14.9).
func (s *ReconciliationService) ListClaims(ctx context.Context, status string, limit int) ([]ManualQRISPayment, error) {
	if status == "" {
		status = "pending"
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT m.id, m.customer_id, m.invoice_id,
                COALESCE(i.invoice_number,''), COALESCE(c.full_name,''),
                m.claim_type, m.claimed_amount, m.verified_amount, m.payable_amount_snapshot,
                m.status, m.claimed_at, m.note, m.bank_ref_note
                FROM manual_qris_payments m
                LEFT JOIN invoices i ON i.id=m.invoice_id
                LEFT JOIN customers c ON c.id=m.customer_id
                WHERE m.status=? ORDER BY m.claimed_at, m.id LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanManualQRIS(rows)
}

// ListUnmatched pembayaran tanpa claim yang dicatat admin.
func (s *ReconciliationService) ListUnmatched(ctx context.Context, limit int) ([]ManualQRISPayment, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT m.id, m.customer_id, m.invoice_id,
                COALESCE(i.invoice_number,''), COALESCE(c.full_name,''),
                m.claim_type, m.claimed_amount, m.verified_amount, m.payable_amount_snapshot,
                m.status, m.claimed_at, m.note, m.bank_ref_note
                FROM manual_qris_payments m
                LEFT JOIN invoices i ON i.id=m.invoice_id
                LEFT JOIN customers c ON c.id=m.customer_id
                WHERE m.status='unmatched' ORDER BY m.claimed_at DESC, m.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanManualQRIS(rows)
}

func scanManualQRIS(rows *sql.Rows) ([]ManualQRISPayment, error) {
	var out []ManualQRISPayment
	for rows.Next() {
		var m ManualQRISPayment
		if err := rows.Scan(&m.ID, &m.CustomerID, &m.InvoiceID, &m.InvoiceNumber, &m.CustomerName,
			&m.ClaimType, &m.ClaimedAmount, &m.VerifiedAm, &m.PayableSnap, &m.Status,
			&m.ClaimedAt, &m.Note, &m.BankRef); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *ReconciliationService) getManualPayment(ctx context.Context, id int64) (*ManualQRISPayment, error) {
	var m ManualQRISPayment
	err := s.DB.Read.QueryRowContext(ctx, `SELECT m.id, m.customer_id, m.invoice_id,
                COALESCE(i.invoice_number,''), COALESCE(c.full_name,''),
                m.claim_type, m.claimed_amount, m.verified_amount, m.payable_amount_snapshot,
                m.status, m.claimed_at, m.note, m.bank_ref_note
                FROM manual_qris_payments m
                LEFT JOIN invoices i ON i.id=m.invoice_id
                LEFT JOIN customers c ON c.id=m.customer_id
                WHERE m.id=?`, id).
		Scan(&m.ID, &m.CustomerID, &m.InvoiceID, &m.InvoiceNumber, &m.CustomerName,
			&m.ClaimType, &m.ClaimedAmount, &m.VerifiedAm, &m.PayableSnap, &m.Status,
			&m.ClaimedAt, &m.Note, &m.BankRef)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ConfirmClaim konfirmasi admin dari riwayat BRImerchant (4.8, D6, D7):
//   - verified_amount wajib persis payable (nominal salah wajib ditolak).
//   - Claim dengan invoice -> markPaid (tempo maju 1 kali).
//   - Double-pay tanpa invoice unpaid -> invoice prepaid lunas, tempo maju 1 periode.
//   - Konfirmasi kedua pada claim yang sama tidak memajukan tempo 2 kali
//     (claim hanya bisa dikonfirmasi dari status pending).
func (s *ReconciliationService) ConfirmClaim(ctx context.Context, claimID int64, verifiedAmount int64, bankRef string, adminID int64, ip string) (*ManualQRISPayment, error) {
	if verifiedAmount <= 0 {
		return nil, &ErrDitolak{Alasan: "verified amount wajib diisi"}
	}
	m, err := s.getManualPayment(ctx, claimID)
	if err != nil {
		return nil, err
	}
	if m.Status != "pending" {
		return nil, &ErrDitolak{Alasan: "claim sudah diproses sebelumnya"}
	}

	// Nominal wajib persis payable snapshot.
	expected := m.ClaimedAmount
	if m.PayableSnap.Valid {
		expected = m.PayableSnap.Int64
	}
	if verifiedAmount != expected {
		// Konfirmasi nominal salah wajib ditolak (4.8, D6).
		return nil, &ErrDitolak{Alasan: fmt.Sprintf("verified amount %d tidak cocok dengan payable %d; nominal salah wajib ditolak",
			verifiedAmount, expected)}
	}

	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if m.InvoiceID.Valid {
		// Claim invoice: melunasi invoice (markPaid monoton).
		if err := s.S.Invoices.MarkPaid(ctx, tx, m.InvoiceID.Int64, verifiedAmount, "qris_static", "manual:"+bankRef, "admin", adminID, ip); err != nil {
			return nil, err
		}
	} else if m.CustomerID.Valid {
		// Double-pay (D7): tidak ada invoice unpaid -> buat invoice prepaid
		// periode berikutnya lunas, tempo maju 1 periode.
		if err := s.createPrepaidInvoiceForDoublePay(ctx, tx, m.CustomerID.Int64, verifiedAmount, bankRef, adminID, ip); err != nil {
			return nil, err
		}
	} else {
		return nil, &ErrDitolak{Alasan: "claim tidak terhubung pelanggan"}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE manual_qris_payments
                SET status='confirmed', verified_amount=?, verified_at=?, verified_by=?, bank_ref_note=?, updated_at=?
                WHERE id=? AND status='pending'`,
		verifiedAmount, now, nullID(adminID), bankRef, now, claimID); err != nil {
		return nil, err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", adminID, ActClaimConfirmed, "manual_qris_payment", claimID,
		fmt.Sprintf(`{"verified":%d,"ref":%q}`, verifiedAmount, bankRef), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, claimID)
}

// createPrepaidInvoiceForDoublePay membuat 1 invoice prepaid lunas dan
// memajukan tempo 1 periode (D7). Dipanggil di dalam transaksi konfirmasi.
func (s *ReconciliationService) createPrepaidInvoiceForDoublePay(ctx context.Context, tx *sql.Tx, customerID int64, amount int64, bankRef string, adminID int64, ip string) error {
	var cust Customer
	err := tx.QueryRowContext(ctx, `SELECT id, package_id, paid_until, service_guaranteed_until, status
                FROM customers WHERE id=?`, customerID).
		Scan(&cust.ID, &cust.PackageID, &cust.PaidUntil, &cust.GuaranteedTo, &cust.Status)
	if err != nil {
		return err
	}
	if !cust.PackageID.Valid {
		return &ErrDitolak{Alasan: "pelanggan belum punya paket"}
	}
	pkg, err := s.S.Packages.GetByID(ctx, cust.PackageID.Int64)
	if err != nil {
		return err
	}
	months := 1
	if pkg.BillingPeriodMonth.Valid {
		months = int(pkg.BillingPeriodMonth.Int64)
	}
	var start support.TimeDay
	if cust.PaidUntil.Valid && cust.PaidUntil.String != "" {
		t, _ := support.ParseTanggal(cust.PaidUntil.String)
		start = support.TimeDay(t.AddDate(0, 0, 1))
	} else {
		start = support.TimeDay(support.HariIni())
	}
	end := support.AddPeriodInclusive(start.Time(), months)

	// Kode tetap aktif bila ada; bila tidak, payable = base (tanpa kode).
	uniqueCode := int64(0)
	if code, err := s.GetActiveFixedCodeTx(ctx, tx, customerID); err == nil {
		uniqueCode = code.FixedCode
	}
	payable := pkg.PriceIDR + uniqueCode

	number, err := s.S.Invoices.generateInvoiceNumber(ctx, tx)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO invoices
                (invoice_number,customer_id,package_id,base_amount,unique_code,payable_amount,
                 period_start,period_end,due_date,status,source,paid_at,paid_amount,payment_method,payment_ref,
                 created_at,updated_at)
                VALUES(?,?,?,?,?,?,?,?,?, 'paid','double_pay',?,?,?,?,?,?)`,
		number, customerID, cust.PackageID.Int64, pkg.PriceIDR, uniqueCode, payable,
		start.Format(), support.TimeDay(end).Format(), start.Format(),
		support.NowStr(), support.NowStr(), amount, "qris_static", "manual:"+bankRef,
		support.NowStr(), support.NowStr())
	if err != nil {
		return err
	}
	invID, _ := res.LastInsertId()

	// Tempo maju 1 periode (monoton).
	newPaidUntil := support.TimeDay(end).Format()
	if cust.PaidUntil.Valid && cust.PaidUntil.String > newPaidUntil {
		newPaidUntil = cust.PaidUntil.String
	}
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET paid_until=?, updated_at=? WHERE id=?`,
		newPaidUntil, support.NowStr(), customerID); err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, tx, "admin", adminID, ActInvoicePaid, "invoice", invID,
		fmt.Sprintf(`{"number":%q,"prepaid":true,"paid_amount":%d}`, number, amount), ip)
}

func (s *ReconciliationService) GetActiveFixedCodeTx(ctx context.Context, tx *sql.Tx, customerID int64) (*FixedCode, error) {
	var f FixedCode
	err := tx.QueryRowContext(ctx, `SELECT id, customer_id, fixed_code, base_amount,
                payable_amount, status, quarantine_until
                FROM customer_qris_codes WHERE customer_id=? AND status='active'`, customerID).
		Scan(&f.ID, &f.CustomerID, &f.FixedCode, &f.BaseAmount, &f.PayableAmount, &f.Status, &f.QuarantineTo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &f, err
}

// RejectClaim menolak claim dengan alasan (SOP: tidak ditemukan di riwayat).
func (s *ReconciliationService) RejectClaim(ctx context.Context, claimID int64, reason string, adminID int64, ip string) (*ManualQRISPayment, error) {
	now := support.NowStr()
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE manual_qris_payments
                SET status='rejected', verified_at=?, verified_by=?, note=?, updated_at=?
                WHERE id=? AND status='pending'`,
		now, adminID, reason, now, claimID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, &ErrDitolak{Alasan: "claim sudah diproses sebelumnya"}
	}
	if err := s.S.Audit.Write(ctx, nil, "admin", adminID, ActClaimRejected, "manual_qris_payment", claimID,
		reason, ip); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, claimID)
}

// RecordUnmatched mencatat pembayaran tanpa claim (SOP langkah 4, 14.9).
func (s *ReconciliationService) RecordUnmatched(ctx context.Context, amount int64, note, bankRef string, customerID *int64, adminID int64, ip string) (*ManualQRISPayment, error) {
	if amount <= 0 {
		return nil, &ErrDitolak{Alasan: "nominal wajib lebih dari 0"}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var custAny any
	if customerID != nil {
		custAny = *customerID
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO manual_qris_payments
                (customer_id,claim_type,claimed_amount,status,claimed_at,bank_ref_note,note,created_at,updated_at)
                VALUES(?, 'unmatched', ?, 'unmatched', ?, ?, ?, ?, ?)`,
		custAny, amount, now, bankRef, note, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", adminID, ActUnmatchedRecorded, "manual_qris_payment", id,
		fmt.Sprintf(`{"amount":%d}`, amount), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, id)
}

// MatchUnmatched mencocokkan pembayaran unmatched ke 1 invoice (SOP langkah 4).
// Nominal wajib persis payable invoice; melunasi via markPaid.
func (s *ReconciliationService) MatchUnmatched(ctx context.Context, unmatchedID, invoiceID int64, adminID int64, ip string) (*ManualQRISPayment, error) {
	m, err := s.getManualPayment(ctx, unmatchedID)
	if err != nil {
		return nil, err
	}
	if m.Status != "unmatched" {
		return nil, &ErrDitolak{Alasan: "pembayaran ini bukan unmatched"}
	}
	inv, err := s.S.Invoices.GetByID(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	if inv.Status != "unpaid" {
		return nil, &ErrDitolak{Alasan: "invoice tidak sedang menunggu pembayaran"}
	}
	if m.ClaimedAmount != inv.PayableAmount {
		return nil, &ErrDitolak{Alasan: fmt.Sprintf("nominal %d tidak cocok dengan payable invoice %d",
			m.ClaimedAmount, inv.PayableAmount)}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.S.Invoices.MarkPaid(ctx, tx, invoiceID, m.ClaimedAmount, "qris_static", "unmatched:"+m.BankRef, "admin", adminID, ip); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE manual_qris_payments
                SET status='matched', invoice_id=?, verified_at=?, verified_by=?, updated_at=? WHERE id=?`,
		invoiceID, now, adminID, now, unmatchedID); err != nil {
		return nil, err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", adminID, ActUnmatchedMatched, "manual_qris_payment", unmatchedID,
		fmt.Sprintf(`{"invoice":%q}`, inv.InvoiceNumber), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, unmatchedID)
}

// ReleaseQuarantineExpired cron logs: karantina lewat menjadi released.
func (s *ReconciliationService) ReleaseQuarantineExpired(ctx context.Context) (int64, error) {
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE customer_qris_codes
                SET status='released', released_at=?, updated_at=?
                WHERE status='quarantine' AND quarantine_until IS NOT NULL AND quarantine_until <= ?`,
		support.NowStr(), support.NowStr(), support.NowStr())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PosterForInvoice menyiapkan PosterData poster R.NET WIFI untuk invoice
// QR tetap (kontrak §12.7, layout §15.3).
func (s *ReconciliationService) PosterForInvoice(inv *Invoice, base int64) (*qris.PosterData, error) {
	if inv.QRString.Valid == false || inv.QRString.String == "" {
		return nil, ErrNotFound
	}
	return qris.NewPosterData(
		s.Env.QrisStaticPayload, s.Env.PosterBrand, s.Env.PosterLogo,
		s.Env.PosterShowNMID, s.Env.PosterShowBase, s.Env.PosterShowUnique,
		s.Env.QrisDynamicPoster, base, inv.UniqueCode, inv.PayableAmount)
}

// RecordDoublePay mencatat pembayaran ganda tanpa invoice unpaid (D7):
// claim_type double_pay terhubung pelanggan, menunggu konfirmasi admin.
func (s *ReconciliationService) RecordDoublePay(ctx context.Context, customerID, amount int64, bankRef string, adminID int64, ip string) (*ManualQRISPayment, error) {
	if amount <= 0 {
		return nil, &ErrDitolak{Alasan: "nominal wajib lebih dari 0"}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO manual_qris_payments
		(customer_id,claim_type,claimed_amount,status,claimed_at,bank_ref_note,created_at,updated_at)
		VALUES(?, 'double_pay', ?, 'pending', ?, ?, ?, ?)`,
		customerID, amount, now, bankRef, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", adminID, ActClaimCreated, "manual_qris_payment", id,
		`{"tipe":"double_pay"}`, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getManualPayment(ctx, id)
}

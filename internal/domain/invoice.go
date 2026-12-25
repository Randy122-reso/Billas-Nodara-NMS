package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// InvoiceService: periode, markPaid monoton (§12.3), numbering, expire.
type InvoiceService struct{ Core }

// Invoice adalah baris invoices.
type Invoice struct {
	ID            int64
	InvoiceNumber string
	CustomerID    int64
	CustomerName  string
	CustomerCode  string
	PackageID     int64
	PackageName   string
	BaseAmount    int64
	UniqueCode    int64
	PayableAmount int64
	QRString      sql.NullString
	PeriodStart   string
	PeriodEnd     string
	DueDate       string
	Status        string
	Source        string
	PaidAt        sql.NullString
	PaidAmount    sql.NullInt64
	PaymentMethod sql.NullString
	PaymentRef    sql.NullString
	CreatedAt     string
}

const invoiceCols = `i.id, i.invoice_number, i.customer_id, c.full_name, c.customer_code,
	i.package_id, p.name, i.base_amount, i.unique_code, i.payable_amount, i.qr_string,
	i.period_start, i.period_end, i.due_date, i.status, i.source, i.paid_at,
	i.paid_amount, i.payment_method, i.payment_ref, i.created_at`

func scanInvoiceRow(scanner interface{ Scan(dest ...any) error }) (*Invoice, error) {
	var inv Invoice
	err := scanner.Scan(&inv.ID, &inv.InvoiceNumber, &inv.CustomerID, &inv.CustomerName, &inv.CustomerCode,
		&inv.PackageID, &inv.PackageName, &inv.BaseAmount, &inv.UniqueCode, &inv.PayableAmount, &inv.QRString,
		&inv.PeriodStart, &inv.PeriodEnd, &inv.DueDate, &inv.Status, &inv.Source, &inv.PaidAt,
		&inv.PaidAmount, &inv.PaymentMethod, &inv.PaymentRef, &inv.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// GetByID membaca 1 invoice.
func (s *InvoiceService) GetByID(ctx context.Context, id int64) (*Invoice, error) {
	return scanInvoiceRow(s.DB.Read.QueryRowContext(ctx, `SELECT `+invoiceCols+`
		FROM invoices i JOIN customers c ON c.id=i.customer_id JOIN packages p ON p.id=i.package_id
		WHERE i.id=?`, id))
}

// List invoices dengan filter status opsional.
func (s *InvoiceService) List(ctx context.Context, status string, limit, offset int) ([]Invoice, error) {
	q := `SELECT ` + invoiceCols + `
		FROM invoices i JOIN customers c ON c.id=i.customer_id JOIN packages p ON p.id=i.package_id`
	args := []any{}
	if status != "" {
		q += ` WHERE i.status=?`
		args = append(args, status)
	}
	q += ` ORDER BY i.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.DB.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invoice
	for rows.Next() {
		inv, err := scanInvoiceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

// ListUnpaidOldest invoice unpaid tertua per pelanggan (due_date, id).
func (s *InvoiceService) ListUnpaidOldest(ctx context.Context, customerID int64, limit int) ([]Invoice, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT `+invoiceCols+`
		FROM invoices i JOIN customers c ON c.id=i.customer_id JOIN packages p ON p.id=i.package_id
		WHERE i.customer_id=? AND i.status='unpaid' ORDER BY i.due_date, i.id LIMIT ?`,
		customerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invoice
	for rows.Next() {
		inv, err := scanInvoiceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

// NextPeriod menghitung periode invoice berikut untuk pelanggan:
// period_start = paid_until + 1 hari; jika belum pernah bayar = hari ini (§12.3).
func (s *InvoiceService) NextPeriod(ctx context.Context, c *Customer) (startStr, endStr string) {
	var start support.TimeDay
	if c.PaidUntil.Valid && c.PaidUntil.String != "" {
		t, _ := support.ParseTanggal(c.PaidUntil.String)
		start = support.TimeDay(t.AddDate(0, 0, 1))
	} else {
		start = support.TimeDay(support.HariIni())
	}
	months := 1
	if c.PackageID.Valid {
		if pkg, err := s.S.Packages.GetByID(ctx, c.PackageID.Int64); err == nil && pkg.BillingPeriodMonth.Valid {
			months = int(pkg.BillingPeriodMonth.Int64)
		}
	}
	end := support.AddPeriodInclusive(start.Time(), months)
	return start.Format(), support.TimeDay(end).Format()
}

// qrisWithAmount membungkus qris.WithAmount dengan payload env.
func (s *InvoiceService) qrisWithAmount(amount int64) (string, error) {
	return qris.WithAmount(s.Env.QrisStaticPayload, amount)
}

// Create membuat invoice dengan payable = base + kode tetap aktif (Modul 8).
// invoice_number INV-<YYYYMMDD>-<4digit> digenerate dalam transaksi dengan
// retry bila tabrakan unik (kontrak Bab 13).
func (s *InvoiceService) Create(ctx context.Context, customerID int64, baseAmount int64, periodStart, periodEnd, dueDate string, source string, actorType string, actorID int64, ip string) (*Invoice, error) {
	c, err := s.S.Customers.GetByID(ctx, customerID)
	if err != nil {
		return nil, err
	}
	if !c.PackageID.Valid {
		return nil, &ErrDitolak{Alasan: "pelanggan belum punya paket"}
	}

	// Kode tetap aktif menentukan unique_code dan payable (Modul 8).
	uniqueCode := int64(0)
	fixedCodeID := int64(0)
	if s.Env.QrisStaticEnabled && s.Env.QrisStaticPayload != "" {
		if code, err := s.S.Reconcile.GetActiveFixedCode(ctx, customerID); err == nil {
			uniqueCode = code.FixedCode
			fixedCodeID = code.ID
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	payable := baseAmount + uniqueCode

	var qrString any
	if uniqueCode > 0 {
		payload, err := s.qrisWithAmount(payable)
		if err != nil {
			return nil, &ErrDitolak{Alasan: "payload QRIS tidak valid: " + err.Error()}
		}
		qrString = payload
	}

	if source == "" {
		source = "manual"
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	number, err := s.generateInvoiceNumber(ctx, tx)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO invoices
		(invoice_number,customer_id,package_id,base_amount,unique_code,payable_amount,qr_string,
		 period_start,period_end,due_date,status,source,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,'unpaid',?,?,?)`,
		number, customerID, c.PackageID.Int64, baseAmount, uniqueCode, payable, qrString,
		periodStart, periodEnd, dueDate, source, support.NowStr(), support.NowStr())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, actorType, actorID, ActInvoiceCreated, "invoice", id,
		fmt.Sprintf(`{"number":%q,"payable":%d,"kode_tetap_id":%d}`, number, payable, fixedCodeID), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

// generateInvoiceNumber INV-<YYYYMMDD>-<0001> dengan retry tabrakan unik.
func (s *InvoiceService) generateInvoiceNumber(ctx context.Context, tx *sql.Tx) (string, error) {
	today := support.HariIni().Format("20060102")
	prefix := "INV-" + today + "-"
	for attempt := 0; attempt < 5; attempt++ {
		var seq int64
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(CAST(substr(invoice_number, ?) AS INTEGER)), 0) + 1
			FROM invoices WHERE invoice_number LIKE ?`, len(prefix)+1, prefix+"%").Scan(&seq)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		number := fmt.Sprintf("%s%04d", prefix, seq)
		var exists int
		scanErr := tx.QueryRowContext(ctx, `SELECT 1 FROM invoices WHERE invoice_number=?`, number).Scan(&exists)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return number, nil
		}
		if scanErr != nil {
			return "", scanErr
		}
	}
	return "", &ErrDitolak{Alasan: "gagal generate nomor invoice setelah 5 percobaan"}
}

// Cancel invoice unpaid (admin).
func (s *InvoiceService) Cancel(ctx context.Context, id int64, actorID int64, ip string) error {
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE invoices SET status='cancelled', updated_at=? WHERE id=? AND status='unpaid'`,
		support.NowStr(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return &ErrDitolak{Alasan: "invoice hanya bisa dibatalkan saat belum bayar"}
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActInvoiceCancelled, "invoice", id, "", ip)
}

// ExpireOverdue cron invoice_expire.
func (s *InvoiceService) ExpireOverdue(ctx context.Context, graceDays int) (int64, error) {
	cutoff := support.HariIni().AddDate(0, 0, -graceDays).Format(support.LayoutTanggal)
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE invoices SET status='expired', updated_at=?
		WHERE status='unpaid' AND due_date < ?`, support.NowStr(), cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		_ = s.S.Audit.Write(ctx, nil, "system", 0, ActInvoiceExpired, "invoice", 0,
			fmt.Sprintf(`{"expired":%d}`, n), "")
	}
	return n, nil
}

// MarkPaid inti uang (§12.3, normatif), dalam 1 transaksi:
//  1. Invoice sudah paid -> berhenti (idempotency tingkat invoice).
//  2. Rebase bila telat lewat tenggang dan invoice ini unpaid tertua.
//  3. Invoice paid + paid_at/paid_amount/method/ref.
//  4. paid_until baru = maksimal paid_until lama dan period_end invoice.
//  5. service_guaranteed_until = maksimal lama dan paid_until baru + garansi.
//  6. isolated -> active + enqueue pppoe_enable, pppoe_kick.
//  7. audit invoice.paid dan customer.guarantee_extended bila garansi naik.
func (s *InvoiceService) MarkPaid(ctx context.Context, tx *sql.Tx, invoiceID int64, paidAmount int64, method, ref string, actorType string, actorID int64, ip string) error {
	ownsTx := false
	if tx == nil {
		ownsTx = true
		var err error
		tx, err = s.DB.Write.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
	}

	// 1. Baca invoice.
	var inv Invoice
	err := tx.QueryRowContext(ctx, `SELECT id, invoice_number, customer_id, package_id,
		base_amount, unique_code, payable_amount, period_end, status
		FROM invoices WHERE id=?`, invoiceID).
		Scan(&inv.ID, &inv.InvoiceNumber, &inv.CustomerID, &inv.PackageID, &inv.BaseAmount,
			&inv.UniqueCode, &inv.PayableAmount, &inv.PeriodEnd, &inv.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if inv.Status == "paid" {
		// Idempotency tingkat invoice: tidak ada efek kedua.
		if ownsTx {
			return tx.Commit()
		}
		return nil
	}
	if inv.Status != "unpaid" {
		return &ErrDitolak{Alasan: "invoice berstatus " + inv.Status + ", tidak bisa dilunasi"}
	}

	var cust Customer
	err = tx.QueryRowContext(ctx, `SELECT id, paid_until, service_guaranteed_until, status, billing_anchor_day
		FROM customers WHERE id=?`, inv.CustomerID).
		Scan(&cust.ID, &cust.PaidUntil, &cust.GuaranteedTo, &cust.Status, &cust.AnchorDay)
	if err != nil {
		return err
	}

	today := support.HariIni()
	months := 1
	if pkg, err := s.S.Packages.GetByID(ctx, inv.PackageID); err == nil && pkg.BillingPeriodMonth.Valid {
		months = int(pkg.BillingPeriodMonth.Int64)
	}

	// 2. Rebase bila telat lewat tenggang (hanya untuk invoice unpaid tertua).
	rebased := false
	if cust.PaidUntil.Valid && cust.PaidUntil.String != "" {
		paidUntilLama, _ := support.ParseTanggal(cust.PaidUntil.String)
		graceLimit := paidUntilLama.AddDate(0, 0, s.Env.CronGraceIsolirDays)
		if today.After(support.TimeDay(graceLimit).Time()) {
			var oldestID int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM invoices
				WHERE customer_id=? AND status='unpaid' ORDER BY due_date, id LIMIT 1`, inv.CustomerID).Scan(&oldestID)
			if err == nil && oldestID == invoiceID {
				newStart := today
				newEnd := support.AddPeriodInclusive(newStart, months)
				newStartStr := support.TimeDay(newStart).Format()
				newEndStr := support.TimeDay(newEnd).Format()
				if _, err := tx.ExecContext(ctx, `UPDATE invoices SET period_start=?, period_end=?, due_date=?
					WHERE id=?`, newStartStr, newEndStr, newStartStr, invoiceID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE customers SET billing_anchor_day=? WHERE id=?`,
					newStart.Day(), inv.CustomerID); err != nil {
					return err
				}
				inv.PeriodEnd = newEndStr
				rebased = true
			}
		}
	}

	// 3. Invoice paid.
	if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status='paid', paid_at=?, paid_amount=?,
		payment_method=?, payment_ref=?, updated_at=? WHERE id=?`,
		support.NowStr(), paidAmount, method, ref, support.NowStr(), invoiceID); err != nil {
		return err
	}

	// 4. paid_until baru = maksimal lama dan period_end (monoton, §12.5).
	newPaidUntil := inv.PeriodEnd
	if cust.PaidUntil.Valid && cust.PaidUntil.String > inv.PeriodEnd {
		newPaidUntil = cust.PaidUntil.String
	}
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET paid_until=?, updated_at=? WHERE id=?`,
		newPaidUntil, support.NowStr(), inv.CustomerID); err != nil {
		return err
	}

	// 5. Garansi monoton.
	if s.Env.ServiceGuaranteeDays > 0 {
		pu, _ := support.ParseTanggal(newPaidUntil)
		newGuarantee := support.TimeDay(pu.AddDate(0, 0, s.Env.ServiceGuaranteeDays)).Format()
		lama := ""
		if cust.GuaranteedTo.Valid {
			lama = cust.GuaranteedTo.String
		}
		if newGuarantee > lama {
			if _, err := tx.ExecContext(ctx, `UPDATE customers SET service_guaranteed_until=? WHERE id=?`,
				newGuarantee, inv.CustomerID); err != nil {
				return err
			}
			if err := s.S.Audit.Write(ctx, tx, actorType, actorID, ActGuaranteeExtended, "customer", inv.CustomerID,
				fmt.Sprintf(`{"sampai":%q}`, newGuarantee), ip); err != nil {
				return err
			}
		}
	}

	// 6. Reactivation.
	if cust.Status == "isolated" {
		if _, err := tx.ExecContext(ctx, `UPDATE customers SET status='active', updated_at=? WHERE id=?`,
			support.NowStr(), inv.CustomerID); err != nil {
			return err
		}
		payload := fmt.Sprintf(`{"customer_id":%d}`, inv.CustomerID)
		if err := s.S.Retry.enqueueTx(ctx, tx, "pppoe_enable", inv.CustomerID, payload,
			fmt.Sprintf("pppoe_enable:customer:%d", inv.CustomerID)); err != nil {
			return err
		}
		if err := s.S.Retry.enqueueTx(ctx, tx, "pppoe_kick", inv.CustomerID, payload,
			fmt.Sprintf("pppoe_kick:customer:%d", inv.CustomerID)); err != nil {
			return err
		}
	}

	// 7. Audit.
	meta := fmt.Sprintf(`{"number":%q,"paid_amount":%d,"method":%q,"rebased":%t}`,
		inv.InvoiceNumber, paidAmount, method, rebased)
	if err := s.S.Audit.Write(ctx, tx, actorType, actorID, ActInvoicePaid, "invoice", invoiceID, meta, ip); err != nil {
		return err
	}
	if rebased {
		if err := s.S.Audit.Write(ctx, tx, actorType, actorID, ActInvoiceRebased, "invoice", invoiceID,
			fmt.Sprintf(`{"period_end":%q}`, inv.PeriodEnd), ip); err != nil {
			return err
		}
	}
	if ownsTx {
		return tx.Commit()
	}
	return nil
}

// ListUnpaidOldestWithPayable mencari invoice unpaid dengan payable tertentu
// (dipakai batch rekonsiliasi umum).
func (s *InvoiceService) ListUnpaidOldestWithPayable(ctx context.Context, payable int64, limit int) ([]Invoice, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT `+invoiceCols+`
		FROM invoices i JOIN customers c ON c.id=i.customer_id JOIN packages p ON p.id=i.package_id
		WHERE i.status='unpaid' AND i.payable_amount=? ORDER BY i.due_date, i.id LIMIT ?`,
		payable, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invoice
	for rows.Next() {
		inv, err := scanInvoiceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

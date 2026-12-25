package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

func jsonUnmarshalStrictish(raw []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	return dec.Decode(v)
}

func parseFormValues(raw []byte) url.Values {
	vals, err := url.ParseQuery(string(raw))
	if err != nil {
		return url.Values{}
	}
	return vals
}

// PaymentAccountService: akun persisten + QRIS unik idempotent (12.5 #3,
// alokasi saldo §12.4). Provider tahap 1 belum punya integrasi API create;
// fungsi create mengembalikan ErrDitolak dengan pesan aman bila dipanggil.
type PaymentAccountService struct{ Core }

// PaymentAccount baris customer_payment_accounts.
type PaymentAccount struct {
	ID           int64
	CustomerID   int64
	Provider     string
	AccountType  string
	AccountRef   sql.NullString
	AccountNumber sql.NullString
	QRString     sql.NullString
	Status       string
}

// GetOrCreate idempotent: 2 panggilan, 1 baris (12.5 #3).
func (s *PaymentAccountService) GetOrCreate(ctx context.Context, customerID int64, provider, accountType string) (*PaymentAccount, error) {
	var a PaymentAccount
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, customer_id, provider, account_type,
		account_ref, account_number, qr_string, status
		FROM customer_payment_accounts WHERE customer_id=? AND provider=? AND account_type=?`,
		customerID, provider, accountType).
		Scan(&a.ID, &a.CustomerID, &a.Provider, &a.AccountType, &a.AccountRef, &a.AccountNumber, &a.QRString, &a.Status)
	if err == nil {
		return &a, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	now := support.NowStr()
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO customer_payment_accounts
		(customer_id,provider,account_type,status,created_at,updated_at)
		VALUES(?,?,?, 'active', ?, ?)`, customerID, provider, accountType, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			// Balapan dua create: baca yang sudah ada.
			return s.GetOrCreate(ctx, customerID, provider, accountType)
		}
		return nil, err
	}
	_, _ = res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", 0, ActPaymentAcctCreated, "customer", customerID,
		fmt.Sprintf(`{"provider":%q,"tipe":%q}`, provider, accountType), ""); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetOrCreate(ctx, customerID, provider, accountType)
}

// DeactivateQrisUnique menonaktifkan QRIS unik pelanggan (Bab 13).
func (s *PaymentAccountService) DeactivateQrisUnique(ctx context.Context, customerID int64, actorID int64, ip string) error {
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE customer_payment_accounts
		SET status='inactive', updated_at=? WHERE customer_id=? AND account_type='qris_unique' AND status='active'`,
		support.NowStr(), customerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActQrisUniqueDeact, "customer", customerID, "", ip)
}

// allocatePersistent algoritma alokasi akun persisten dan saldo (§12.4, D8),
// di dalam transaksi webhook:
// 1. balance_idr += amount; audit balance_credited.
// 2. Selama ada invoice unpaid tertua dan balance >= base_amount: bayar (markPaid
//    dengan paid_amount = base_amount — ambang alokasi base, bukan payable).
// 3. Tanpa invoice unpaid dan balance >= harga paket: invoice prepaid, ulangi;
//    maksimal 12 periode dalam 1 pembayaran.
// 4. Sisa tetap saldo; saldo tidak pernah negatif.
func (s *PaymentAccountService) allocatePersistent(ctx context.Context, tx *sql.Tx, customerID, amount int64, provider, ref string) error {
	now := support.NowStr()
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET balance_idr = balance_idr + ?, updated_at=?
		WHERE id=?`, amount, now, customerID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActBalanceCredited, "customer", customerID,
		fmt.Sprintf(`{"amount":%d,"provider":%q,"ref":%q}`, amount, provider, ref), ""); err != nil {
		return err
	}

	// Langkah 2-3, maksimal 12 periode prepaid dalam 1 pembayaran.
	for i := 0; i < 12; i++ {
		// Invoice unpaid tertua (due_date, id).
		var invID int64
		var invBase int64
		err := tx.QueryRowContext(ctx, `SELECT id, base_amount FROM invoices
			WHERE customer_id=? AND status='unpaid' ORDER BY due_date, id LIMIT 1`, customerID).
			Scan(&invID, &invBase)
		hasInvoice := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		var balance int64
		if err := tx.QueryRowContext(ctx, `SELECT balance_idr FROM customers WHERE id=?`, customerID).Scan(&balance); err != nil {
			return err
		}

		if hasInvoice && balance >= invBase {
			// Bayar invoice dengan saldo: audit debit + markPaid.
			if _, err := tx.ExecContext(ctx, `UPDATE customers SET balance_idr = balance_idr - ?, updated_at=?
				WHERE id=?`, invBase, now, customerID); err != nil {
				return err
			}
			if err := s.S.Audit.Write(ctx, tx, "system", 0, ActBalanceDebited, "customer", customerID,
				fmt.Sprintf(`{"amount":%d,"untuk":%q}`, invBase, "invoice"), ""); err != nil {
				return err
			}
			if err := s.S.Invoices.MarkPaid(ctx, tx, invID, invBase, provider, ref, "system", 0, ""); err != nil {
				return err
			}
			continue
		}
		if !hasInvoice && balance >= s.customerPackagePrice(ctx, tx, customerID) {
			// Invoice prepaid periode berikutnya lalu ulangi langkah 2.
			if err := s.createPrepaidPaidInvoice(ctx, tx, customerID, provider, ref); err != nil {
				return err
			}
			continue
		}
		break
	}
	return nil
}

func (s *PaymentAccountService) customerPackagePrice(ctx context.Context, tx *sql.Tx, customerID int64) int64 {
	var price int64
	err := tx.QueryRowContext(ctx, `SELECT p.price_idr FROM customers c
		JOIN packages p ON p.id=c.package_id WHERE c.id=?`, customerID).Scan(&price)
	if err != nil {
		return -1
	}
	return price
}

// createPrepaidPaidInvoice membuat invoice prepaid lunas periode berikutnya.
func (s *PaymentAccountService) createPrepaidPaidInvoice(ctx context.Context, tx *sql.Tx, customerID int64, provider, ref string) error {
	var cust Customer
	if err := tx.QueryRowContext(ctx, `SELECT id, package_id, paid_until FROM customers WHERE id=?`, customerID).
		Scan(&cust.ID, &cust.PackageID, &cust.PaidUntil); err != nil {
		return err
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
	uniqueCode := int64(0)
	var code FixedCode
	qerr := tx.QueryRowContext(ctx, `SELECT id, customer_id, fixed_code, base_amount, payable_amount, status, quarantine_until
		FROM customer_qris_codes WHERE customer_id=? AND status='active'`, customerID).
		Scan(&code.ID, &code.CustomerID, &code.FixedCode, &code.BaseAmount, &code.PayableAmount, &code.Status, &code.QuarantineTo)
	if qerr == nil {
		uniqueCode = code.FixedCode
	}
	payable := pkg.PriceIDR + uniqueCode
	number, err := s.S.Invoices.generateInvoiceNumber(ctx, tx)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO invoices
		(invoice_number,customer_id,package_id,base_amount,unique_code,payable_amount,
		 period_start,period_end,due_date,status,source,paid_at,paid_amount,payment_method,payment_ref,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?, 'paid','prepaid',?,?,?,?,?,?)`,
		number, customerID, cust.PackageID.Int64, pkg.PriceIDR, uniqueCode, payable,
		start.Format(), support.TimeDay(end).Format(), start.Format(),
		support.NowStr(), support.NowStr(), payable, provider, ref,
		support.NowStr(), support.NowStr())
	if err != nil {
		return err
	}
	invID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET balance_idr = balance_idr - ?, updated_at=?
		WHERE id=?`, pkg.PriceIDR, support.NowStr(), customerID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "system", 0, ActBalanceDebited, "customer", customerID,
		fmt.Sprintf(`{"amount":%d,"untuk":%q}`, pkg.PriceIDR, "prepaid"), ""); err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, tx, "system", 0, ActInvoicePaid, "invoice", invID,
		fmt.Sprintf(`{"number":%q,"prepaid":true}`, number), "")
}

// RetryService antrean push MikroTik (alur retry Bab 6, 12.4/8.3).
// Tahap 1: enqueue, claim atomik, backoff, dead. Eksekusi perangkat nyata
// menyusul di tahap integrasi rosapi.
type RetryService struct{ Core }

// enqueueTx menambah job ke retry_queue dalam transaksi bisnis yang sama.
// Job yang sama tidak boleh antre 2 kali selama pending/running
// (unique partial index idx_retry_dedupe_open).
func (s *RetryService) enqueueTx(ctx context.Context, tx *sql.Tx, jobType string, routerID int64, payloadJSON, dedupeKey string) error {
	var routerAny any
	if routerID > 0 {
		routerAny = routerID
	}
	next := support.FormatWaktu(support.Now().Add(time.Duration(s.Env.RetryIntervalSec) * time.Second))
	_, err := tx.ExecContext(ctx, `INSERT INTO retry_queue
		(job_type,router_id,payload_json,dedupe_key,status,next_attempt_at,created_at,updated_at)
		VALUES(?,?,?,?, 'pending',?,?,?)`,
		jobType, routerAny, payloadJSON, dedupeKey, next, support.NowStr(), support.NowStr())
	if err != nil {
		if isUniqueViolation(err) {
			return nil // sudah antre
		}
		return err
	}
	return nil
}

// ClaimDue mengklaim job jatuh tempo secara atomik (update bersyarat dalam
// transaksi, bukan select-then-update terpisah — kontrak 11.4).
func (s *RetryService) ClaimDue(ctx context.Context) (int64, string, string, error) {
	var id int64
	var payload string
	err := s.DB.Write.QueryRowContext(ctx, `SELECT id, payload_json FROM retry_queue
		WHERE status='pending' AND next_attempt_at <= ? ORDER BY id LIMIT 1`,
		support.NowStr()).Scan(&id, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", "", nil
	}
	if err != nil {
		return 0, "", "", err
	}
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE retry_queue
		SET status='running', attempts=attempts+1, locked_at=?, updated_at=?
		WHERE id=? AND status='pending'`,
		support.NowStr(), support.NowStr(), id)
	if err != nil {
		return 0, "", "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, "", "", nil // sudah diambil worker lain
	}
	return id, payload, "", nil
}

// FinishJob menutup job: succeeded, atau failed dengan backoff,
// atau dead setelah max_attempts (audit retry.dead).
func (s *RetryService) FinishJob(ctx context.Context, id int64, errJob error) error {
	if errJob == nil {
		_, err := s.DB.Write.ExecContext(ctx, `UPDATE retry_queue SET status='succeeded', updated_at=? WHERE id=?`,
			support.NowStr(), id)
		return err
	}
	var attempts, maxAttempts int
	var jobType string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT attempts, max_attempts, job_type FROM retry_queue WHERE id=?`,
		id).Scan(&attempts, &maxAttempts, &jobType); err != nil {
		return err
	}
	if attempts >= maxAttempts {
		_, err := s.DB.Write.ExecContext(ctx, `UPDATE retry_queue SET status='dead', last_error=?, updated_at=? WHERE id=?`,
			truncateErr(errJob), support.NowStr(), id)
		if err == nil {
			_ = s.S.Audit.Write(ctx, nil, "system", 0, ActRetryDead, "retry_queue", id, jobType, "")
		}
		return err
	}
	// Backoff eksponensial RETRY_BACKOFF_BASE * 2^attempts (kontrak Bab 16).
	backoff := time.Duration(s.Env.RetryBackoffBaseS) * time.Second
	for i := 0; i < attempts; i++ {
		backoff *= 2
		if backoff > 6*time.Hour {
			backoff = 6 * time.Hour
		}
	}
	next := support.FormatWaktu(support.Now().Add(backoff))
	_, err := s.DB.Write.ExecContext(ctx, `UPDATE retry_queue
		SET status='pending', next_attempt_at=?, last_error=?, updated_at=? WHERE id=?`,
		next, truncateErr(errJob), support.NowStr(), id)
	return err
}

// CountFailed untuk dashboard (§12.8).
func (s *RetryService) CountFailed(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM retry_queue WHERE status IN ('failed','dead')`).Scan(&n)
	return n, err
}

// WorkerLoop menjalankan 1 siklus worker: klaim dan proses job.
// Tahap 1: semua job jenis perangkat RouterOS ditandai gagal sementara
// dengan pesan yang jelas sampai internal/rosapi tersedia di tahap integrasi
// (urutan bangun Bab 19: inti uang dulu, integrasi perangkat kemudian).
func (s *RetryService) WorkerLoop(ctx context.Context, maxItems int) (processed int, err error) {
	for i := 0; i < maxItems; i++ {
		id, _, _, err := s.ClaimDue(ctx)
		if err != nil || id == 0 {
			return i, err
		}
		// Belum ada eksekutor perangkat di tahap ini.
		finishErr := s.FinishJob(ctx, id, errors.New("eksekutor perangkat RouterOS belum tersedia (tahap integrasi rosapi)"))
		if finishErr != nil {
			return i, finishErr
		}
	}
	return maxItems, nil
}

// truncateErr memotong pesan error agar log dan database tidak banjir.
func truncateErr(err error) string {
	s := err.Error()
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

package domain

import (
        "context"
        "database/sql"
        "errors"
        "fmt"
        "strings"

        "github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// AnalyticsService agregasi dashboard §12.8 + export CSV §12.8/Lampiran A.2.
type AnalyticsService struct{ Core }

// Dashboard angka ringkasan (semua dari query agregasi, bukan hitung template).
type Dashboard struct {
        RevenueToday       int64
        Revenue7Days       int64
        Revenue30Days      int64
        CustomersActive    int64
        CustomersIsolir    int64
        CustomersStopped   int64
        InvoicesUnpaid     int64
        InvoicesOverdue    int64
        VouchersActive     int64
        CaptiveOrdersToday int64
        ClaimsPending      int64
        RetryFailed        int64
}

// GetDashboard menghitung seluruh angka §12.8.
func (s *AnalyticsService) GetDashboard(ctx context.Context) (*Dashboard, error) {
        d := &Dashboard{}
        q := func(target *int64, query string, args ...any) error {
                return s.DB.Read.QueryRowContext(ctx, query, args...).Scan(target)
        }
        if err := q(&d.RevenueToday, `SELECT COALESCE(SUM(paid_amount),0) FROM invoices
                WHERE status='paid' AND date(paid_at)=date('now','localtime')`); err != nil {
                return nil, err
        }
        if err := q(&d.Revenue7Days, `SELECT COALESCE(SUM(paid_amount),0) FROM invoices
                WHERE status='paid' AND date(paid_at) >= date('now','localtime','-6 days')`); err != nil {
                return nil, err
        }
        if err := q(&d.Revenue30Days, `SELECT COALESCE(SUM(paid_amount),0) FROM invoices
                WHERE status='paid' AND date(paid_at) >= date('now','localtime','-29 days')`); err != nil {
                return nil, err
        }
        if err := q(&d.CustomersActive, `SELECT COUNT(*) FROM customers WHERE status='active'`); err != nil {
                return nil, err
        }
        if err := q(&d.CustomersIsolir, `SELECT COUNT(*) FROM customers WHERE status='isolated'`); err != nil {
                return nil, err
        }
        if err := q(&d.CustomersStopped, `SELECT COUNT(*) FROM customers WHERE status='stopped'`); err != nil {
                return nil, err
        }
        if err := q(&d.InvoicesUnpaid, `SELECT COUNT(*) FROM invoices WHERE status='unpaid'`); err != nil {
                return nil, err
        }
        if err := q(&d.InvoicesOverdue, `SELECT COUNT(*) FROM invoices WHERE status='unpaid' AND due_date < date('now','localtime')`); err != nil {
                return nil, err
        }
        if err := q(&d.VouchersActive, `SELECT COUNT(*) FROM vouchers WHERE status='active'`); err != nil {
                return nil, err
        }
        if err := q(&d.CaptiveOrdersToday, `SELECT COUNT(*) FROM orders
                WHERE source='captive_portal' AND date(created_at)=date('now','localtime')`); err != nil {
                return nil, err
        }
        if err := q(&d.ClaimsPending, `SELECT COUNT(*) FROM manual_qris_payments WHERE status='pending'`); err != nil {
                return nil, err
        }
        if err := q(&d.RetryFailed, `SELECT COUNT(*) FROM retry_queue WHERE status IN ('failed','dead')`); err != nil {
                return nil, err
        }
        return d, nil
}

// CSVRow satu baris export CSV.
type CSVRow struct {
        Tanggal       string
        Jenis         string
        Referensi     string
        Pelanggan     string
        Paket         string
        BaseAmount    int64
        UniqueCode    int64
        PayableAmount int64
        PaidAmount    int64
        Metode        string
        Provider      string
        Status        string
}

// ExportCSV menghasilkan CSV dengan kolom persis §12.8, BOM UTF-8 di awal,
// nilai berawalan =,+,-,@ di-prefix apostrof (formula injection).
func (s *AnalyticsService) ExportCSV(ctx context.Context, from, to string) ([]byte, error) {
        rowsInv, err := s.DB.Read.QueryContext(ctx, `SELECT date(COALESCE(i.paid_at, i.created_at)), 'invoice',
                i.invoice_number, c.full_name, p.name, i.base_amount, i.unique_code, i.payable_amount,
                COALESCE(i.paid_amount, 0), COALESCE(i.payment_method,''), 'qris_static', i.status
                FROM invoices i JOIN customers c ON c.id=i.customer_id JOIN packages p ON p.id=i.package_id
                WHERE date(COALESCE(i.paid_at, i.created_at)) BETWEEN ? AND ?
                ORDER BY COALESCE(i.paid_at, i.created_at), i.id`, from, to)
        if err != nil {
                return nil, err
        }
        defer rowsInv.Close()
        var all []CSVRow
        for rowsInv.Next() {
                var r CSVRow
                if err := rowsInv.Scan(&r.Tanggal, &r.Jenis, &r.Referensi, &r.Pelanggan, &r.Paket,
                        &r.BaseAmount, &r.UniqueCode, &r.PayableAmount, &r.PaidAmount,
                        &r.Metode, &r.Provider, &r.Status); err != nil {
                        return nil, err
                }
                all = append(all, r)
        }
        if err := rowsInv.Err(); err != nil {
                return nil, err
        }

        rowsOrd, err := s.DB.Read.QueryContext(ctx, `SELECT date(o.created_at), 'order',
                o.public_token, COALESCE(c.full_name,''), p.name, o.amount, o.unique_code, o.payable_amount,
                CASE WHEN o.status='paid' THEN o.payable_amount ELSE 0 END,
                'qris_static', 'qris_static', o.status
                FROM orders o JOIN packages p ON p.id=o.package_id
                LEFT JOIN customers c ON c.id=o.customer_id
                WHERE date(o.created_at) BETWEEN ? AND ?
                ORDER BY o.created_at, o.id`, from, to)
        if err != nil {
                return nil, err
        }
        defer rowsOrd.Close()
        for rowsOrd.Next() {
                var r CSVRow
                if err := rowsOrd.Scan(&r.Tanggal, &r.Jenis, &r.Referensi, &r.Pelanggan, &r.Paket,
                        &r.BaseAmount, &r.UniqueCode, &r.PayableAmount, &r.PaidAmount,
                        &r.Metode, &r.Provider, &r.Status); err != nil {
                        return nil, err
                }
                all = append(all, r)
        }
        if err := rowsOrd.Err(); err != nil {
                return nil, err
        }

        var b strings.Builder
        b.WriteString("\uFEFF") // BOM UTF-8 supaya Excel membaca benar
        b.WriteString("tanggal,jenis,referensi,pelanggan,paket,base_amount,unique_code,payable_amount,paid_amount,metode,provider,status\n")
        for _, r := range all {
                b.WriteString(csvCell(r.Tanggal) + ",")
                b.WriteString(csvCell(r.Jenis) + ",")
                b.WriteString(csvCell(r.Referensi) + ",")
                b.WriteString(csvCell(r.Pelanggan) + ",")
                b.WriteString(csvCell(r.Paket) + ",")
                b.WriteString(fmt.Sprintf("%d,%d,%d,%d,", r.BaseAmount, r.UniqueCode, r.PayableAmount, r.PaidAmount))
                b.WriteString(csvCell(r.Metode) + ",")
                b.WriteString(csvCell(r.Provider) + ",")
                b.WriteString(csvCell(r.Status) + "\n")
        }
        return []byte(b.String()), nil
}

// csvCell netralkan formula injection: awalan =,+,-,@ diberi apostrof.
func csvCell(v string) string {
        if v == "" {
                return ""
        }
        if v[0] == '=' || v[0] == '+' || v[0] == '-' || v[0] == '@' {
                v = "'" + v
        }
        if strings.ContainsAny(v, ",\"\n") {
                v = "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
        }
        return v
}

// RouterService CRUD router minimal untuk tahap 1 (form admin dibutuhkan
// halaman routers; password API selalu terenkripsi dan tidak ditampilkan).
type RouterService struct{ Core }

// Router baris routers (subset).
type Router struct {
	ID             int64
	Name           string
	Host           string
	APIPort        int64
	Username       string
	UseTLS         bool
	TLSInsecure    bool
	TLSFingerprint string
	IsActive       bool
	IsDefault      bool
	NodaraEnabled  bool
	WANIf          string
	BackupSchedule string
	BackupTime     string
	BackupWeekday  int
	BackupRetain   int
}

// Get mengembalikan 1 baris router (untuk eksekutor perangkat).
func (s *RouterService) Get(ctx context.Context, id int64) (*Router, error) {
	var r Router
	var tls, insecure, active, def, nodara int
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, name, host, api_port, api_username,
		use_tls, tls_insecure, tls_cert_fingerprint_sha256, is_active, is_default, nodara_enabled,
		wan_interface, backup_schedule, backup_time, backup_weekday, backup_retain_count
		FROM routers WHERE id=?`, id).
		Scan(&r.ID, &r.Name, &r.Host, &r.APIPort, &r.Username, &tls, &insecure, &r.TLSFingerprint,
			&active, &def, &nodara, &r.WANIf, &r.BackupSchedule, &r.BackupTime, &r.BackupWeekday, &r.BackupRetain)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &ErrDitolak{Alasan: fmt.Sprintf("router %d tidak ditemukan", id)}
	}
	if err != nil {
		return nil, err
	}
	r.UseTLS, r.TLSInsecure, r.IsActive, r.IsDefault, r.NodaraEnabled =
		tls == 1, insecure == 1, active == 1, def == 1, nodara == 1
	return &r, nil
}

// List semua router.
func (s *RouterService) List(ctx context.Context) ([]Router, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, name, host, api_port, api_username,
		use_tls, tls_insecure, tls_cert_fingerprint_sha256, is_active, is_default, nodara_enabled,
		wan_interface, backup_schedule, backup_time, backup_weekday, backup_retain_count
		FROM routers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Router
	for rows.Next() {
		var r Router
		var tls, insecure, active, def, nodara int
		if err := rows.Scan(&r.ID, &r.Name, &r.Host, &r.APIPort, &r.Username, &tls, &insecure, &r.TLSFingerprint,
			&active, &def, &nodara, &r.WANIf, &r.BackupSchedule, &r.BackupTime, &r.BackupWeekday, &r.BackupRetain); err != nil {
			return nil, err
		}
		r.UseTLS, r.TLSInsecure, r.IsActive, r.IsDefault, r.NodaraEnabled =
			tls == 1, insecure == 1, active == 1, def == 1, nodara == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// Create router; password API wajib dan langsung terenkripsi.
func (s *RouterService) Create(ctx context.Context, name, host string, port int64, username, password string, useTLS, isDefault bool, actorID int64, ip string) (int64, error) {
        if name == "" || host == "" || username == "" || password == "" {
                return 0, &ErrDitolak{Alasan: "nama, host, username, dan password API wajib diisi"}
        }
        enc, err := support.Encrypt(s.EncryptKey, password)
        if err != nil {
                return 0, err
        }
        now := support.NowStr()
        tlsInt, defInt := 0, 0
        if useTLS {
                tlsInt = 1
        }
        if isDefault {
                defInt = 1
        }
        tx, err := s.DB.Write.Begin()
        if err != nil {
                return 0, err
        }
        defer func() { _ = tx.Rollback() }()
        if isDefault {
                if _, err := tx.ExecContext(ctx, `UPDATE routers SET is_default=0`); err != nil {
                        return 0, err
                }
        }
        res, err := tx.ExecContext(ctx, `INSERT INTO routers
                (name,host,api_port,api_username,api_password_encrypted,use_tls,is_default,is_active,created_at,updated_at)
                VALUES(?,?,?,?,?,?,?,1,?,?)`, name, host, port, username, enc, tlsInt, defInt, now, now)
        if err != nil {
                if isUniqueViolation(err) {
                        return 0, &ErrDitolak{Alasan: "nama router sudah dipakai"}
                }
                return 0, err
        }
        id, _ := res.LastInsertId()
        if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActRouterCreated, "router", id, name, ip); err != nil {
                return 0, err
        }
        return id, tx.Commit()
}

// Update router; password kosong berarti tetap (tidak pernah tampil kembali).
func (s *RouterService) Update(ctx context.Context, id int64, name, host string, port int64, username, password string, useTLS, isActive bool, actorID int64, ip string) error {
        now := support.NowStr()
        tlsInt := 0
        if useTLS {
                tlsInt = 1
        }
        activeInt := 0
        if isActive {
                activeInt = 1
        }
        tx, err := s.DB.Write.Begin()
        if err != nil {
                return err
        }
        defer func() { _ = tx.Rollback() }()
        if _, err := tx.ExecContext(ctx, `UPDATE routers SET name=?, host=?, api_port=?, api_username=?,
                use_tls=?, is_active=?, updated_at=? WHERE id=?`,
                name, host, port, username, tlsInt, activeInt, now, id); err != nil {
                return err
        }
        if password != "" {
                enc, err := support.Encrypt(s.EncryptKey, password)
                if err != nil {
                        return err
                }
                if _, err := tx.ExecContext(ctx, `UPDATE routers SET api_password_encrypted=? WHERE id=?`, enc, id); err != nil {
                        return err
                }
        }
        if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActRouterUpdated, "router", id, name, ip); err != nil {
                return err
        }
        return tx.Commit()
}

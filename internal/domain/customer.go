package domain

import (
        "context"
        "database/sql"
        "errors"
        "fmt"

        "github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// CustomerService CRUD customer + isolir + stop + password portal.
type CustomerService struct{ Core }

// Customer adalah baris customers (subset field tahap 1).
type Customer struct {
        ID             int64
        CustomerCode   string
        FullName       string
        Phone          string
        Email          string
        Address        string
        PppoeUsername  sql.NullString
        PortalPassword bool // punya portal_password_hash
        PackageID      sql.NullInt64
        PackageName    string
        RouterID       sql.NullInt64
        Status         string
        AnchorDay      sql.NullInt64
        PaidUntil      sql.NullString
        GuaranteedTo   sql.NullString
        BalanceIDR     int64
        Notes          string
        CreatedAt      string
}

// List customer untuk tabel admin (dengan filter status opsional).
func (s *CustomerService) List(ctx context.Context, status string, limit, offset int) ([]Customer, error) {
        q := `SELECT c.id, c.customer_code, c.full_name, c.phone, c.email, c.address,
                c.pppoe_username, (c.portal_password_hash IS NOT NULL), c.package_id,
                COALESCE(p.name,''), c.router_id, c.status, c.billing_anchor_day,
                c.paid_until, c.service_guaranteed_until, c.balance_idr, c.notes, c.created_at
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id`
        args := []any{}
        if status != "" {
                q += ` WHERE c.status = ?`
                args = append(args, status)
        }
        q += ` ORDER BY c.id LIMIT ? OFFSET ?`
        args = append(args, limit, offset)
        return s.scanList(ctx, q, args...)
}

// Search by kode, nama, atau username.
func (s *CustomerService) Search(ctx context.Context, q string, limit, offset int) ([]Customer, error) {
        like := "%" + q + "%"
        return s.scanList(ctx, `SELECT c.id, c.customer_code, c.full_name, c.phone, c.email, c.address,
                c.pppoe_username, (c.portal_password_hash IS NOT NULL), c.package_id,
                COALESCE(p.name,''), c.router_id, c.status, c.billing_anchor_day,
                c.paid_until, c.service_guaranteed_until, c.balance_idr, c.notes, c.created_at
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id
                WHERE c.customer_code LIKE ? OR c.full_name LIKE ? OR c.pppoe_username LIKE ?
                ORDER BY c.id LIMIT ? OFFSET ?`, like, like, like, limit, offset)
}

func (s *CustomerService) scanList(ctx context.Context, q string, args ...any) ([]Customer, error) {
        rows, err := s.DB.Read.QueryContext(ctx, q, args...)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        var out []Customer
        for rows.Next() {
                var c Customer
                if err := rows.Scan(&c.ID, &c.CustomerCode, &c.FullName, &c.Phone, &c.Email, &c.Address,
                        &c.PppoeUsername, &c.PortalPassword, &c.PackageID, &c.PackageName, &c.RouterID,
                        &c.Status, &c.AnchorDay, &c.PaidUntil, &c.GuaranteedTo, &c.BalanceIDR, &c.Notes, &c.CreatedAt); err != nil {
                        return nil, err
                }
                out = append(out, c)
        }
        return out, rows.Err()
}

// GetByID 1 customer.
func (s *CustomerService) GetByID(ctx context.Context, id int64) (*Customer, error) {
        list, err := s.scanList(ctx, `SELECT c.id, c.customer_code, c.full_name, c.phone, c.email, c.address,
                c.pppoe_username, (c.portal_password_hash IS NOT NULL), c.package_id,
                COALESCE(p.name,''), c.router_id, c.status, c.billing_anchor_day,
                c.paid_until, c.service_guaranteed_until, c.balance_idr, c.notes, c.created_at
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id WHERE c.id = ?`, id)
        if err != nil {
                return nil, err
        }
        if len(list) == 0 {
                return nil, ErrNotFound
        }
        return &list[0], nil
}

// CustomerForm data form create/update.
type CustomerForm struct {
        CustomerCode   string
        FullName       string
        Phone          string
        Email          string
        Address        string
        PppoeUsername  string
        PackageID      *int64
        RouterID       *int64
        AnchorDay      *int64
        Notes          string
}

// Create customer baru.
func (s *CustomerService) Create(ctx context.Context, f CustomerForm, actorID int64, ip string) (int64, error) {
        code := support.NormalisasiKodeHurufBesar(f.CustomerCode)
        if !support.ValidasiKode(code) {
                return 0, &ErrDitolak{Alasan: "kode pelanggan harus huruf besar, angka, atau tanda hubung"}
        }
        if f.FullName == "" {
                return 0, &ErrDitolak{Alasan: "nama pelanggan wajib diisi"}
        }
        now := support.NowStr()
        tx, err := s.DB.Write.Begin()
        if err != nil {
                return 0, err
        }
        defer func() { _ = tx.Rollback() }()
        var username any
        if f.PppoeUsername != "" {
                username = f.PppoeUsername
        }
        res, err := tx.ExecContext(ctx, `INSERT INTO customers
                (customer_code,full_name,phone,email,address,pppoe_username,package_id,router_id,
                 billing_anchor_day,notes,created_at,updated_at)
                VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
                code, f.FullName, f.Phone, f.Email, f.Address, username,
                nullNullable(f.PackageID), nullNullable(f.RouterID), nullNullable(f.AnchorDay),
                f.Notes, now, now)
        if err != nil {
                if isUniqueViolation(err) {
                        return 0, &ErrDitolak{Alasan: "kode pelanggan atau username PPPoE sudah dipakai"}
                }
                return 0, err
        }
        id, _ := res.LastInsertId()
        if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActCustomerCreated, "customer", id, code, ip); err != nil {
                return 0, err
        }
        return id, tx.Commit()
}

// Update customer existing; kode tidak diubah setelah dipakai transaksi
// (kontrak Bab 13) — perubahan kode ditolak bila sudah ada invoice/order.
func (s *CustomerService) Update(ctx context.Context, id int64, f CustomerForm, actorID int64, ip string) error {
        old, err := s.GetByID(ctx, id)
        if err != nil {
                return err
        }
        code := support.NormalisasiKodeHurufBesar(f.CustomerCode)
        if !support.ValidasiKode(code) {
                return &ErrDitolak{Alasan: "kode pelanggan harus huruf besar, angka, atau tanda hubung"}
        }
        if code != old.CustomerCode {
                var n int
                _ = s.DB.Read.QueryRowContext(ctx,
                        `SELECT (SELECT COUNT(*) FROM invoices WHERE customer_id=?) +
                            (SELECT COUNT(*) FROM orders WHERE customer_id=?)`, id, id).Scan(&n)
                if n > 0 {
                        return &ErrDitolak{Alasan: "kode pelanggan tidak boleh diubah setelah dipakai transaksi"}
                }
        }
        now := support.NowStr()
        tx, err := s.DB.Write.Begin()
        if err != nil {
                return err
        }
        defer func() { _ = tx.Rollback() }()
        var username any
        if f.PppoeUsername != "" {
                username = f.PppoeUsername
        }
        _, err = tx.ExecContext(ctx, `UPDATE customers SET customer_code=?, full_name=?, phone=?, email=?,
                address=?, pppoe_username=?, package_id=?, router_id=?, billing_anchor_day=?, notes=?, updated_at=?
                WHERE id=?`,
                code, f.FullName, f.Phone, f.Email, f.Address, username,
                nullNullable(f.PackageID), nullNullable(f.RouterID), nullNullable(f.AnchorDay),
                f.Notes, now, id)
        if err != nil {
                if isUniqueViolation(err) {
                        return &ErrDitolak{Alasan: "kode pelanggan atau username PPPoE sudah dipakai"}
                }
                return err
        }
        if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActCustomerUpdated, "customer", id, code, ip); err != nil {
                return err
        }
        return tx.Commit()
}

// Stop menghentikan pelanggan: status stopped dan kode tetap masuk karantina
// QRIS_FIXED_CODE_QUARANTINE_DAYS (kontrak 4.8 + constraint Bab 11).
// Wajib 1 transaksi dengan karantina kode.
func (s *CustomerService) Stop(ctx context.Context, id int64, actorID int64, ip string) error {
        c, err := s.GetByID(ctx, id)
        if err != nil {
                return err
        }
        if c.Status == "stopped" {
                return &ErrDitolak{Alasan: "pelanggan sudah berstatus berhenti"}
        }
        now := support.Now()
        nowStr := support.FormatWaktu(now)
        quarantineUntil := support.TimeDay(now.AddDate(0, 0, s.Env.QrisQuarantineDays)).Format()

        tx, err := s.DB.Write.Begin()
        if err != nil {
                return err
        }
        defer func() { _ = tx.Rollback() }()

        if _, err := tx.ExecContext(ctx, `UPDATE customers SET status='stopped', stopped_at=?, updated_at=? WHERE id=?`,
                nowStr, nowStr, id); err != nil {
                return err
        }
        // Karantina semua kode tetap aktif pelanggan itu dalam transaksi yang sama.
        res, err := tx.ExecContext(ctx, `UPDATE customer_qris_codes
                SET status='quarantine', quarantine_until=?, updated_at=?, released_at=NULL
                WHERE customer_id=? AND status='active'`, quarantineUntil, nowStr, id)
        if err != nil {
                return err
        }
        meta := fmt.Sprintf(`{"quarantine_until":%q,"kode_karantina":%d}`, quarantineUntil, rowCount(res))
        if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActCustomerStopped, "customer", id, meta, ip); err != nil {
                return err
        }
        if n := rowCount(res); n > 0 {
                if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActFixedCodeQuarantined, "customer", id, meta, ip); err != nil {
                        return err
                }
        }
        return tx.Commit()
}

func rowCount(res sql.Result) int64 {
        n, _ := res.RowsAffected()
        return n
}

// SetPortalPassword menyetel/mengganti password portal pelanggan (minimal 8).
func (s *CustomerService) SetPortalPassword(ctx context.Context, id int64, password string, actorID int64, ip string) error {
        if err := support.ValidatePortalPassword(password); err != nil {
                return &ErrDitolak{Alasan: err.Error()}
        }
        hash, err := support.HashPassword(password)
        if err != nil {
                return err
        }
        res, err := s.DB.Write.ExecContext(ctx, `UPDATE customers SET portal_password_hash=?, updated_at=? WHERE id=?`,
                hash, support.NowStr(), id)
        if err != nil {
                return err
        }
        if n, _ := res.RowsAffected(); n == 0 {
                return ErrNotFound
        }
        return s.S.Audit.Write(ctx, nil, "admin", actorID, ActCustomerUpdated, "customer", id, "portal_password_set", ip)
}

// HasPortalPassword memeriksa pelanggan bisa login portal.
func (s *CustomerService) HasPortalPassword(ctx context.Context, id int64) (bool, error) {
        var n int
        err := s.DB.Read.QueryRowContext(ctx,
                `SELECT COUNT(*) FROM customers WHERE id=? AND portal_password_hash IS NOT NULL`, id).Scan(&n)
        return n > 0, err
}

// Authenticate portal pelanggan: customer_code atau pppoe_username + password.
// Pesan gagal umum sama (kontrak Bab 16).
func (s *CustomerService) Authenticate(ctx context.Context, identifier, password string) (*Customer, error) {
        var id int64
        var hash string
        var status string
        err := s.DB.Read.QueryRowContext(ctx, `
                SELECT id, portal_password_hash, status FROM customers
                WHERE (customer_code = ? OR pppoe_username = ?) AND portal_password_hash IS NOT NULL`,
                identifier, identifier).Scan(&id, &hash, &status)
        if err != nil {
                if errors.Is(err, sql.ErrNoRows) {
                        return nil, &ErrDitolak{Alasan: "kode pelanggan atau password salah"}
                }
                return nil, err
        }
        if !support.CheckPassword(hash, password) {
                return nil, &ErrDitolak{Alasan: "kode pelanggan atau password salah"}
        }
        if status == "stopped" {
                return nil, &ErrDitolak{Alasan: "kode pelanggan atau password salah"}
        }
        c, err := s.GetByID(ctx, id)
        if err != nil {
                return nil, err
        }
        _ = s.S.Audit.Write(ctx, nil, "customer", id, ActCustomerLogin, "customer", id, "", "")
        return c, nil
}



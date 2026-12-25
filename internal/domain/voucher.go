package domain

import (
        "context"
        "crypto/rand"
        "database/sql"
        "errors"
        "fmt"
        "math/big"

        "github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// VoucherService membuat dan mengelola voucher hotspot/captive (Modul 1, 5).
type VoucherService struct{ Core }

// Voucher adalah baris vouchers.
type Voucher struct {
        ID         int64
        OrderID    int64
        Username   string
        Password   string // hanya diisi saat dibuat atau saat tampil sekali
        Source     string
        Profile    string
        ExpiresAt  string
        Status     string
        ShownAt    sql.NullString
}

// voucherAlphabet alfabet tanpa karakter ambigu 0O1lI (kontrak 4.1).
const voucherAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// voucherCode menghasilkan n karakter acak dari crypto/rand.
func voucherCode(n int) (string, error) {
        out := make([]byte, n)
        max := big.NewInt(int64(len(voucherAlphabet)))
        for i := range out {
                k, err := rand.Int(rand.Reader, max)
                if err != nil {
                        return "", err
                }
                out[i] = voucherAlphabet[k.Int64()]
        }
        return string(out), nil
}

// CreateForOrder membuat voucher idempotent per order (12.5): webhook dobel
// menghasilkan 1 voucher dengan password yang sama. Username V + 8 karakter,
// password 8 karakter. Password dienkripsi AES-256-GCM di database dan
// dikembalikan sekali ke pemanggil (tidak pernah masuk log).
func (s *VoucherService) CreateForOrder(ctx context.Context, order *Order, pkg *Package) (*Voucher, string, error) {
        // Idempotency: cek voucher existing.
        var v Voucher
        var passEnc string
        err := s.DB.Read.QueryRowContext(ctx, `SELECT id, order_id, username, password_encrypted,
                source, profile_name, expires_at, status, password_shown_at
                FROM vouchers WHERE order_id=?`, order.ID).
                Scan(&v.ID, &v.OrderID, &v.Username, &passEnc, &v.Source, &v.Profile, &v.ExpiresAt, &v.Status, &v.ShownAt)
        if err == nil {
                plain, derr := support.Decrypt(s.EncryptKey, passEnc)
                if derr != nil {
                        return nil, "", derr
                }
                v.Password = plain
                return &v, plain, nil
        }
        if !errors.Is(err, sql.ErrNoRows) {
                return nil, "", err
        }

        username := "V" + mustVoucherCode(8)
        password, err := voucherCode(s.Env.WifiPasswordLen)
        if err != nil {
                return nil, "", err
        }
        if password == "" || len(password) < 8 {
                password = mustVoucherCode(8)
        }
        enc, err := support.Encrypt(s.EncryptKey, password)
        if err != nil {
                return nil, "", err
        }

        profile := pkg.ProfileName
        source := "hotspot"
        if order.Source == "captive_portal" {
                source = "captive"
        }
        // Voucher expires_at = waktu dibuat + durasi paket (kalender, 4.1).
        expires := support.FormatWaktu(support.Now().AddDate(0, 0, int(pkg.DurationDays.Int64)))

        tx, err := s.DB.Write.Begin()
        if err != nil {
                return nil, "", err
        }
        defer func() { _ = tx.Rollback() }()
        var routerAny any
        if order.RouterID.Valid {
                routerAny = order.RouterID.Int64
        }
        res, err := tx.ExecContext(ctx, `INSERT INTO vouchers
                (order_id,package_id,router_id,username,password_encrypted,source,profile_name,expires_at,status,created_at,updated_at)
                VALUES(?,?,?,?,?,?,?,?,'active',?,?)`,
                order.ID, order.PackageID, routerAny, username, enc, source, profile, expires,
                support.NowStr(), support.NowStr())
        if err != nil {
                if isUniqueViolation(err) {
                        // Webhook dobel balapan: baca yang sudah ada.
                        return s.CreateForOrder(ctx, order, pkg)
                }
                return nil, "", err
        }
        id, _ := res.LastInsertId()
        if err := s.S.Audit.Write(ctx, tx, "system", 0, ActVoucherCreated, "voucher", id,
                fmt.Sprintf(`{"order_id":%d,"source":%q}`, order.ID, source), ""); err != nil {
                return nil, "", err
        }
        if err := tx.Commit(); err != nil {
                return nil, "", err
        }
        v = Voucher{
                ID: id, OrderID: order.ID, Username: username, Password: password,
                Source: source, Profile: profile, ExpiresAt: expires, Status: "active",
        }
        return &v, password, nil
}

func mustVoucherCode(n int) string {
        s, _ := voucherCode(n)
        return s
}

// ShowOnce menyatakan password sudah ditampilkan (kontrak 1.5 dan 14.4):
// password_shown_at diisi dalam transaksi yang sama dengan render halaman.
// Refresh tidak menampilkan lagi.
func (s *VoucherService) ShowOnce(ctx context.Context, voucherID int64) error {
        res, err := s.DB.Write.ExecContext(ctx, `UPDATE vouchers SET password_shown_at=?, updated_at=?
                WHERE id=? AND password_shown_at IS NULL`,
                support.NowStr(), support.NowStr(), voucherID)
        if err != nil {
                return err
        }
        if n, _ := res.RowsAffected(); n == 1 {
                return s.S.Audit.Write(ctx, nil, "system", 0, ActVoucherPasswordShown, "voucher", voucherID, "", "")
        }
        return nil
}

// GetForVoucherPage membaca voucher untuk halaman /voucher/{orderId}.
func (s *VoucherService) GetForVoucherPage(ctx context.Context, orderID int64) (*Voucher, error) {
        var v Voucher
        var passEnc string
        err := s.DB.Read.QueryRowContext(ctx, `SELECT id, order_id, username, password_encrypted,
                source, profile_name, expires_at, status, password_shown_at
                FROM vouchers WHERE order_id=?`, orderID).
                Scan(&v.ID, &v.OrderID, &v.Username, &passEnc, &v.Source, &v.Profile, &v.ExpiresAt, &v.Status, &v.ShownAt)
        if errors.Is(err, sql.ErrNoRows) {
                return nil, ErrNotFound
        }
        if err != nil {
                return nil, err
        }
        plain, derr := support.Decrypt(s.EncryptKey, passEnc)
        if derr != nil {
                return nil, derr
        }
        v.Password = plain
        return &v, nil
}

// Revoke manual (admin).
func (s *VoucherService) Revoke(ctx context.Context, id int64, actorID int64, ip string) error {
        res, err := s.DB.Write.ExecContext(ctx, `UPDATE vouchers SET status='revoked', revoked_at=?, updated_at=?
                WHERE id=? AND status='active'`, support.NowStr(), support.NowStr(), id)
        if err != nil {
                return err
        }
        if n, _ := res.RowsAffected(); n == 0 {
                return &ErrDitolak{Alasan: "voucher tidak sedang aktif"}
        }
        return s.S.Audit.Write(ctx, nil, "admin", actorID, ActVoucherRevoked, "voucher", id, "", ip)
}

// RevokeExpired cron vouchers.
func (s *VoucherService) RevokeExpired(ctx context.Context) (int64, error) {
        now := support.NowStr()
        res, err := s.DB.Write.ExecContext(ctx, `UPDATE vouchers SET status='expired', updated_at=?
                WHERE status='active' AND expires_at <= ?`, now, now)
        if err != nil {
                return 0, err
        }
        n, _ := res.RowsAffected()
        return n, nil
}

// List untuk admin dengan filter source.
func (s *VoucherService) List(ctx context.Context, source string, limit, offset int) ([]Voucher, error) {
        q := `SELECT id, order_id, username, '' , source, profile_name, expires_at, status, password_shown_at
                FROM vouchers`
        args := []any{}
        if source != "" {
                q += ` WHERE source=?`
                args = append(args, source)
        }
        q += ` ORDER BY id DESC LIMIT ? OFFSET ?`
        args = append(args, limit, offset)
        rows, err := s.DB.Read.QueryContext(ctx, q, args...)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        var out []Voucher
        for rows.Next() {
                var v Voucher
                if err := rows.Scan(&v.ID, &v.OrderID, &v.Username, &v.Password, &v.Source,
                        &v.Profile, &v.ExpiresAt, &v.Status, &v.ShownAt); err != nil {
                        return nil, err
                }
                out = append(out, v)
        }
        return out, rows.Err()
}

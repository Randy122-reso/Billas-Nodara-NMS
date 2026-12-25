package domain

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// UserService mengelola user admin/operator/viewer (Bab 13, 3 route).
// Operator dan viewer hanya sah untuk Modul 11 (kontrak 11.6).
type UserService struct{ Core }

// User adalah baris users.
type User struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	IsActive    bool
	LastLoginAt string
}

// List semua user.
func (s *UserService) List(ctx context.Context) ([]User, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `
		SELECT id, username, display_name, role, is_active, COALESCE(last_login_at,'')
		FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var active int
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &active, &u.LastLoginAt); err != nil {
			return nil, err
		}
		u.IsActive = active == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// Create membuat user dengan role valid; password minimal 12 karakter.
func (s *UserService) Create(ctx context.Context, username, displayName, role, password string, actorID int64, ip string) (int64, error) {
	if role != "admin" && role != "operator" && role != "viewer" {
		return 0, &ErrDitolak{Alasan: "role harus admin, operator, atau viewer"}
	}
	if err := support.ValidateAdminPassword(password); err != nil {
		return 0, &ErrDitolak{Alasan: err.Error()}
	}
	if username == "" || len(username) > 64 {
		return 0, &ErrDitolak{Alasan: "username tidak valid"}
	}
	hash, err := support.HashPassword(password)
	if err != nil {
		return 0, err
	}
	now := support.NowStr()
	ctxTx := context.Background()
	tx, err := s.DB.Write.BeginTx(ctxTx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctxTx, `INSERT INTO users
		(username,password_hash,display_name,role,is_active,created_at,updated_at)
		VALUES(?,?,?,?,1,?,?)`,
		username, hash, displayName, role, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, &ErrDitolak{Alasan: "username sudah dipakai"}
		}
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActUserCreated, "user", id, role, ip); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// SetRole mengubah role user.
func (s *UserService) SetRole(ctx context.Context, id int64, role string, actorID int64, ip string) error {
	if role != "admin" && role != "operator" && role != "viewer" {
		return &ErrDitolak{Alasan: "role harus admin, operator, atau viewer"}
	}
	return s.updateUser(ctx, id, func() (sql.Result, error) {
		return s.DB.Write.ExecContext(ctx, `UPDATE users SET role=?, updated_at=? WHERE id=?`,
			role, support.NowStr(), id)
	}, ActUserRoleUpdated, role, actorID, ip)
}

// Deactivate menonaktifkan user (tidak ada hard delete).
func (s *UserService) Deactivate(ctx context.Context, id int64, actorID int64, ip string) error {
	return s.updateUser(ctx, id, func() (sql.Result, error) {
		return s.DB.Write.ExecContext(ctx, `UPDATE users SET is_active=0, updated_at=? WHERE id=?`,
			support.NowStr(), id)
	}, ActUserDeactivated, "", actorID, ip)
}

// ResetPassword menyetel password baru minimal 12 karakter.
func (s *UserService) ResetPassword(ctx context.Context, id int64, password string, actorID int64, ip string) error {
	if err := support.ValidateAdminPassword(password); err != nil {
		return &ErrDitolak{Alasan: err.Error()}
	}
	hash, err := support.HashPassword(password)
	if err != nil {
		return err
	}
	return s.updateUser(ctx, id, func() (sql.Result, error) {
		return s.DB.Write.ExecContext(ctx, `UPDATE users SET password_hash=?, updated_at=? WHERE id=?`,
			hash, support.NowStr(), id)
	}, ActUserPasswordReset, "", actorID, ip)
}

func (s *UserService) updateUser(ctx context.Context, id int64, fn func() (sql.Result, error), action, meta string, actorID int64, ip string) error {
	res, err := fn()
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, action, "user", id, meta, ip)
}

// Authenticate memverifikasi login admin/operator/viewer.
// Pesan gagal selalu sama (kontrak Bab 16).
func (s *UserService) Authenticate(ctx context.Context, username, password string) (*User, error) {
	var u User
	var hash string
	var active int
	err := s.DB.Read.QueryRowContext(ctx, `
		SELECT id, username, display_name, role, is_active, password_hash
		FROM users WHERE username=?`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &active, &hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &ErrDitolak{Alasan: "username atau password salah"}
		}
		return nil, err
	}
	if active != 1 || !support.CheckPassword(hash, password) {
		return nil, &ErrDitolak{Alasan: "username atau password salah"}
	}
	_, _ = s.DB.Write.ExecContext(ctx, `UPDATE users SET last_login_at=? WHERE id=?`,
		support.NowStr(), u.ID)
	return &u, nil
}

// GetByID membaca 1 user.
func (s *UserService) GetByID(ctx context.Context, id int64) (*User, error) {
	var u User
	var active int
	err := s.DB.Read.QueryRowContext(ctx, `
		SELECT id, username, display_name, role, is_active FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.IsActive = active == 1
	return &u, nil
}

// isUniqueViolation mendeteksi pelanggaran UNIQUE dari driver modernc.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsAny(msg, []string{"UNIQUE constraint failed", "unique constraint", "constraint failed: UNIQUE"})
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if sub != "" && indexOf(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// PackageService CRUD paket (kontrak Bab 13: create, update, deactivate).
type PackageService struct{ Core }

// Package adalah baris packages (subset field tahap 1).
type Package struct {
	ID                 int64
	Code               string
	Name               string
	ServiceType        string
	PriceIDR           int64
	DurationDays       sql.NullInt64
	BillingPeriodMonth sql.NullInt64
	ProfileName        string
	RateLimit          string
	AvailableOnCaptive bool
	IsActive           bool
	SortOrder          int64
	Description        string
}

// List paket aktif untuk portal publik (hotspot) urut sort_order.
func (s *PackageService) ListHotspot(ctx context.Context) ([]Package, error) {
	return s.query(ctx, `SELECT id,code,name,service_type,price_idr,duration_days,billing_period_months,
		profile_name,rate_limit,available_on_captive,is_active,sort_order,description
		FROM packages WHERE is_active=1 AND service_type='hotspot' ORDER BY sort_order, id`)
}

// ListCaptive paket available_on_captive=1.
func (s *PackageService) ListCaptive(ctx context.Context) ([]Package, error) {
	return s.query(ctx, `SELECT id,code,name,service_type,price_idr,duration_days,billing_period_months,
		profile_name,rate_limit,available_on_captive,is_active,sort_order,description
		FROM packages WHERE is_active=1 AND available_on_captive=1 ORDER BY sort_order, id`)
}

// ListPPPoE paket pppoe aktif.
func (s *PackageService) ListPPPoE(ctx context.Context) ([]Package, error) {
	return s.query(ctx, `SELECT id,code,name,service_type,price_idr,duration_days,billing_period_months,
		profile_name,rate_limit,available_on_captive,is_active,sort_order,description
		FROM packages WHERE is_active=1 AND service_type='pppoe' ORDER BY sort_order, id`)
}

// ListAll untuk halaman admin.
func (s *PackageService) ListAll(ctx context.Context) ([]Package, error) {
	return s.query(ctx, `SELECT id,code,name,service_type,price_idr,duration_days,billing_period_months,
		profile_name,rate_limit,available_on_captive,is_active,sort_order,description
		FROM packages ORDER BY service_type, sort_order, id`)
}

func (s *PackageService) query(ctx context.Context, q string, args ...any) ([]Package, error) {
	rows, err := s.DB.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Package
	for rows.Next() {
		var p Package
		var captive, active int
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.ServiceType, &p.PriceIDR,
			&p.DurationDays, &p.BillingPeriodMonth, &p.ProfileName, &p.RateLimit,
			&captive, &active, &p.SortOrder, &p.Description); err != nil {
			return nil, err
		}
		p.AvailableOnCaptive = captive == 1
		p.IsActive = active == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetByID 1 paket.
func (s *PackageService) GetByID(ctx context.Context, id int64) (*Package, error) {
	var p Package
	var captive, active int
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id,code,name,service_type,price_idr,duration_days,
		billing_period_months,profile_name,rate_limit,available_on_captive,is_active,sort_order,description
		FROM packages WHERE id=?`, id).
		Scan(&p.ID, &p.Code, &p.Name, &p.ServiceType, &p.PriceIDR, &p.DurationDays,
			&p.BillingPeriodMonth, &p.ProfileName, &p.RateLimit, &captive, &active, &p.SortOrder, &p.Description)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.AvailableOnCaptive = captive == 1
	p.IsActive = active == 1
	return &p, nil
}

// PackageForm data form create/update paket.
type PackageForm struct {
	Code               string
	Name               string
	ServiceType        string
	PriceIDR           int64
	DurationDays       *int64
	BillingPeriodMonth *int64
	ProfileName        string
	RateLimit          string
	AvailableOnCaptive bool
	SortOrder          int64
	Description        string
}

// Create paket baru: kode huruf besar-angka-hubung, hotspot wajib duration,
// pppoe wajib billing_period_months (CHECK database + validasi service).
func (s *PackageService) Create(ctx context.Context, f PackageForm, actorID int64, ip string) (int64, error) {
	if err := validatePackageForm(f); err != nil {
		return 0, err
	}
	now := support.NowStr()
	captive := 0
	if f.AvailableOnCaptive {
		captive = 1
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO packages
		(code,name,service_type,price_idr,duration_days,billing_period_months,profile_name,rate_limit,
		 available_on_captive,is_active,sort_order,description,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?)`,
		f.Code, f.Name, f.ServiceType, f.PriceIDR, nullNullable(f.DurationDays), nullNullable(f.BillingPeriodMonth),
		f.ProfileName, f.RateLimit, captive, f.SortOrder, f.Description, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, &ErrDitolak{Alasan: "kode paket sudah dipakai"}
		}
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActPackageCreated, "package", id, f.Code, ip); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Update paket existing; perubahan harga memicu cek tabrakan payable kode tetap
// aktif (kontrak catatan constraint Bab 11 + contoh normatif D3).
func (s *PackageService) Update(ctx context.Context, id int64, f PackageForm, actorID int64, ip string) error {
	if err := validatePackageForm(f); err != nil {
		return err
	}
	old, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	now := support.NowStr()
	captive := 0
	if f.AvailableOnCaptive {
		captive = 1
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if old.PriceIDR != f.PriceIDR && f.ServiceType == "pppoe" {
		// Harga berubah: baris kode tetap aktif per pelanggan paket ini wajib
		// diperbarui base + payable dalam transaksi yang sama, dan payable baru
		// wajib dicek tabrakannya sebelum harga disimpan (Bab 11 constraint).
		if err := s.S.Reconcile.updateQrisPayableForPackage(ctx, tx, id, f.PriceIDR); err != nil {
			return err
		}
	}

	res, err := tx.ExecContext(ctx, `UPDATE packages SET code=?, name=?, service_type=?, price_idr=?,
		duration_days=?, billing_period_months=?, profile_name=?, rate_limit=?,
		available_on_captive=?, sort_order=?, description=?, updated_at=? WHERE id=?`,
		f.Code, f.Name, f.ServiceType, f.PriceIDR, nullNullable(f.DurationDays), nullNullable(f.BillingPeriodMonth),
		f.ProfileName, f.RateLimit, captive, f.SortOrder, f.Description, now, id)
	if err != nil {
		if isUniqueViolation(err) {
			return &ErrDitolak{Alasan: "kode paket sudah dipakai"}
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	// Mengubah rate paket sesudah apply wajib mengosongkan metadata terverifikasi
	// (Bab 11 constraint) — tahap 1 rate ditulis manual, aturan tetap ditegakkan.
	if old.RateLimit != f.RateLimit {
		if _, err := tx.ExecContext(ctx, `UPDATE packages SET rate_applied_router_id=NULL,
			rate_applied_target_kind=NULL, rate_applied_target_name='', rate_applied_hash='', rate_applied_at=NULL
			WHERE id=?`, id); err != nil {
			return err
		}
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActPackageUpdated, "package", id, f.Code, ip); err != nil {
		return err
	}
	return tx.Commit()
}

// Deactivate paket (is_active=0, tidak ada hard delete).
func (s *PackageService) Deactivate(ctx context.Context, id int64, actorID int64, ip string) error {
	res, err := s.DB.Write.ExecContext(ctx, `UPDATE packages SET is_active=0, updated_at=? WHERE id=?`,
		support.NowStr(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActPackageUpdated, "package", id, "deactivated", ip)
}

func validatePackageForm(f PackageForm) error {
	if !support.ValidasiKode(support.NormalisasiKodeHurufBesar(f.Code)) {
		return &ErrDitolak{Alasan: "kode paket harus huruf besar, angka, atau tanda hubung"}
	}
	if f.Name == "" {
		return &ErrDitolak{Alasan: "nama paket wajib diisi"}
	}
	if f.ServiceType != "hotspot" && f.ServiceType != "pppoe" {
		return &ErrDitolak{Alasan: "service_type harus hotspot atau pppoe"}
	}
	if f.PriceIDR <= 0 {
		return &ErrDitolak{Alasan: "harga harus lebih dari 0"}
	}
	if f.ServiceType == "hotspot" && (f.DurationDays == nil || *f.DurationDays <= 0) {
		return &ErrDitolak{Alasan: "paket hotspot wajib punya durasi hari"}
	}
	if f.ServiceType == "pppoe" && (f.BillingPeriodMonth == nil || *f.BillingPeriodMonth <= 0) {
		return &ErrDitolak{Alasan: "paket pppoe wajib punya periode bulan"}
	}
	return nil
}

func nullNullable(n *int64) any {
	if n == nil {
		return nil
	}
	return *n
}

// Package session menyimpan session admin/pelanggan di SQLite (kontrak 1.6:
// cookie hanya membawa token acak, server menyimpan hash).
package session

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// ErrNotFound session tidak ada atau kedaluwarsa.
var ErrNotFound = errors.New("session tidak ditemukan")

// Store menyimpan handle database.
type Store struct {
	DB *sql.DB
}

// Data adalah isi session yang dibaca middleware.
type Data struct {
	ID          int64
	TokenHash   string
	UserType    string // admin | viewer | customer
	UserID      int64
	CSRFHash    string
	Ingress     string
	IPAddress   string
	UserAgent   string
	ExpiresAt   time.Time
	LastSeenAt  time.Time
	DisplayName string
	Username    string
	Role        string
}

// CookieName sesuai ingress (kontrak Bab 16): publik/Tailscale HTTPS
// memakai billas_session Secure; ZeroTier HTTP privat memakai
// billas_session_zt tanpa Secure.
func CookieName(ingress string) string {
	if ingress == "zerotier" {
		return "billas_session_zt"
	}
	return "billas_session"
}

// Create membuat baris session baru dan mengembalikan token mentah
// (32 byte crypto/rand base64url). Database hanya menyimpan SHA-256 hex.
func (s *Store) Create(ctx context.Context, userType string, userID int64, ingress, ip, ua string, ttl time.Duration) (token string, csrf string, d *Data, err error) {
	token, err = support.RandomToken(32)
	if err != nil {
		return "", "", nil, err
	}
	// CSRF diturunkan dari token session (database menyimpan hash-nya);
	// token mentah dirender dari cookie saat form dibuat.
	csrf = support.CSRFTokenDerive(token)
	now := time.Now()
	exp := now.Add(ttl)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sessions
		(token_hash,user_type,user_id,csrf_token_hash,ingress,ip_address,user_agent,expires_at,last_seen_at,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		support.SHA256Hex(token), userType, userID, support.SHA256Hex(csrf), ingress, ip, ua,
		support.FormatWaktu(exp), support.FormatWaktu(now), support.FormatWaktu(now))
	if err != nil {
		return "", "", nil, err
	}
	return token, csrf, &Data{
		UserType: userType, UserID: userID, CSRFHash: support.SHA256Hex(csrf),
		Ingress: ingress, IPAddress: ip, UserAgent: ua,
		ExpiresAt: exp, LastSeenAt: now,
	}, nil
}

// Get membaca session aktif berdasarkan token mentah.
func (s *Store) Get(ctx context.Context, token string) (*Data, error) {
	h := support.SHA256Hex(token)
	row := s.DB.QueryRowContext(ctx, `
		SELECT s.id, s.user_type, s.user_id, s.csrf_token_hash, s.ingress,
		       s.ip_address, s.user_agent, s.expires_at, s.last_seen_at,
		       COALESCE(u.display_name,''), COALESCE(u.username,''), COALESCE(u.role,'')
		FROM sessions s LEFT JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, h)
	var d Data
	var expStr, seenStr string
	if err := row.Scan(&d.ID, &d.UserType, &d.UserID, &d.CSRFHash, &d.Ingress,
		&d.IPAddress, &d.UserAgent, &expStr, &seenStr, &d.DisplayName, &d.Username, &d.Role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	exp, err := support.ParseWaktu(expStr)
	if err != nil {
		return nil, ErrNotFound
	}
	if time.Now().After(exp) {
		_ = s.Delete(ctx, token)
		return nil, ErrNotFound
	}
	d.ExpiresAt = exp
	seen, _ := support.ParseWaktu(seenStr)
	d.LastSeenAt = seen
	d.TokenHash = h
	// Session ZeroTier maksimum 8 jam: expire dihitung dari create + ttl
	// yang ditetapkan saat login (middleware memilih ttl per ingress).
	return &d, nil
}

// Touch memperbarui last_seen_at.
func (s *Store) Touch(ctx context.Context, tokenHash string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE sessions SET last_seen_at=? WHERE token_hash=?`,
		support.NowStr(), tokenHash)
}

// Delete menghapus session (logout dan expire server-side).
func (s *Store) Delete(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, support.SHA256Hex(token))
	return err
}

// CheckCSRF membandingkan token CSRF form dengan hash session, constant-time.
func (d *Data) CheckCSRF(submitted string) bool {
	if submitted == "" {
		return false
	}
	return support.ConstantTimeEqualHex(d.CSRFHash, support.SHA256Hex(submitted))
}

// CleanupExpired menghapus session kedaluwarsa (cron logs).
func (s *Store) CleanupExpired(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, support.NowStr())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

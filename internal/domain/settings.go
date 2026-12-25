package domain

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// ErrNotFound generik domain.
var ErrNotFound = errors.New("data tidak ditemukan")

// ErrDitolak untuk penolakan aturan bisnis dengan pesan aman.
type ErrDitolak struct{ Alasan string }

func (e *ErrDitolak) Error() string { return e.Alasan }

// SettingsService membaca dan menulis settings (env-first, database fallback
// untuk flag features.* sesuai pemetaan Bab 11.6).
type SettingsService struct{ Core }

// Get membaca 1 key settings.
func (s *SettingsService) Get(ctx context.Context, key string) (string, error) {
	var v string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

// GetBoolFlag membaca flag dari settings; fallback nilai default saat absen.
// Env tetap menang untuk flag yang sama karena env-first (Bab 11.6 pemetaan).
func (s *SettingsService) GetBoolFlag(ctx context.Context, key string, envValue, def bool) bool {
	if envValue != def {
		// env berbeda dari default berarti admin mengatur env: env menang.
		return envValue
	}
	v, err := s.Get(ctx, key)
	if err != nil {
		return def
	}
	return v == "true" || v == "1"
}

// Set menulis key settings dan mencatat audit settings.updated.
func (s *SettingsService) Set(ctx context.Context, tx *sql.Tx, key, value string, actorID int64, ip string) error {
	exec := s.execFn(tx)
	_, err := exec(`INSERT INTO settings(key,value,updated_by,updated_at) VALUES(?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
		key, value, nullID(actorID), support.NowStr())
	if err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, tx, "admin", actorID, ActSettingsUpdated, "settings", 0, key, ip)
}

type execFn func(query string, args ...any) (sql.Result, error)

func (s *SettingsService) execFn(tx *sql.Tx) execFn {
	if tx != nil {
		return func(q string, a ...any) (sql.Result, error) { return tx.ExecContext(context.Background(), q, a...) }
	}
	return func(q string, a ...any) (sql.Result, error) { return s.DB.Write.ExecContext(context.Background(), q, a...) }
}

// All membaca seluruh settings untuk halaman admin.
func (s *SettingsService) All(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

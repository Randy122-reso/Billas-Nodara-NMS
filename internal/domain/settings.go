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

// GetBoolFlag membaca flag feature: nilai settings database menang bila
// key ada (admin men-toggle dari halaman Pengaturan); bila key belum ada,
// fallback ke nilai env (Bab 10 baris 1174). Perbedaan env vs settings
// ditampilkan sebagai peringatan di halaman settings.
func (s *SettingsService) GetBoolFlag(ctx context.Context, key string, envValue, def bool) bool {
	v, err := s.Get(ctx, key)
	if err != nil {
		if envValue {
			return true
		}
		return def
	}
	return v == "true" || v == "1" || v == "on"
}

// BoolKey membaca settings boolean dengan default bila absen.
func (s *SettingsService) BoolKey(ctx context.Context, key string, def bool) bool {
	v, err := s.Get(ctx, key)
	if err != nil {
		return def
	}
	return v == "true" || v == "1" || v == "on"
}

// IntKey membaca settings integer dengan default bila absen/invalid.
func (s *SettingsService) IntKey(ctx context.Context, key string, def int) int {
	v, err := s.Get(ctx, key)
	if err != nil {
		return def
	}
	n := 0
	neg := false
	for i, c := range v {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n
}

// EffectiveFeature membaca flag fitur Modul 11: settings menang, env fallback.
// FEATURE_NODARA=false dari env mematikan semua subflag (Bab 10).
func (s *SettingsService) EffectiveNodara(ctx context.Context) bool {
	if s == nil || s.S == nil {
		return false
	}
	if s.S.Env != nil && !s.S.Env.FeatureNodara {
		return false
	}
	return s.GetBoolFlag(ctx, "features.nodara", s.S.Env.FeatureNodara, true)
}

// EffectiveSubflag membaca subflag Modul 11; induk OFF selalu mematikan.
func (s *SettingsService) EffectiveSubflag(ctx context.Context, key string, envValue bool) bool {
	if !s.EffectiveNodara(ctx) {
		return false
	}
	return s.GetBoolFlag(ctx, key, envValue, true)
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
	return func(q string, a ...any) (sql.Result, error) {
		return s.DB.Write.ExecContext(context.Background(), q, a...)
	}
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

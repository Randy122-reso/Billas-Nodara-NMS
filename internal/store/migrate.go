package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

//go:embed schema.sql
var schemaFS embed.FS

// userVersionKnown adalah skema yang dikenal binary ini (Bab 11.3).
const userVersionKnown = 2

var seedSettings = map[string]string{
	"features.persistent_account":         "false",
	"features.pppoe_qris_unique":          "true",
	"features.wifi_captive_portal":        "true",
	"features.webhook_simulator":          "false",
	"features.api_tester":                 "false",
	"features.qris_dynamic_poster":        "true",
	"features.qris_notification_listener": "false",
	"features.burstcalc":                  "true",
	"features.nodara":                     "true",
	"nodara.status_down_percent":          "75",
	"nodara.status_warn_percent":          "50",
	"nodara.status_down_min_customers":    "3",
	"nodara.status_hold_sec":              "20",
	"nodara.notify_enabled":               "true",
	"nodara.notify_cooldown_sec":          "900",
	"nodara.geocode_enabled":              "true",
	"features.telemetry":                  "true",
	"features.olt_snmp":                   "true",
	"features.static_endpoints":           "true",
	"features.monitoring_ping":            "true",
	"monitoring.rx_warn_dbm":              "-25",
	"monitoring.rx_los_dbm":               "-27",
	"monitoring.ping_sites":               "[]",
	"monitoring.sound_enabled":            "false",
	"qris.fixed_code_enabled":             "true",
	"qris.claim_enabled":                  "true",
	"site.brand_name":                     "R.NET WIFI",
	"site.wifi_brand_name":                "RTRWNET",
}

var seedJobState = []string{
	"invoices", "isolir", "vouchers", "order_expire", "invoice_expire",
	"backup", "logs", "captive_sessions", "nodara_cleanup", "router_backup",
	"nodara_collectors",
}

var seedBurstPresets = []struct {
	name string
	up   int
	down int
}{
	{"5M/10M", 5000, 10000},
	{"10M/20M", 10000, 20000},
	{"15M/30M", 15000, 30000},
	{"25M/50M", 25000, 50000},
}

// Migrate menjalankan DDL + seed dalam 1 transaksi, idempotent,
// lalu menyetel PRAGMA user_version = 2 (Bab 11.3; v2 rebuild sessions
// agar role operator diizinkan CHECK user_type).
func Migrate(db *DB) error {
	// Cek user_version sebelum apa pun: binary lama tidak boleh menulis
	// database skema lebih baru.
	var uv int
	if err := db.Write.QueryRow("PRAGMA user_version").Scan(&uv); err != nil {
		return fmt.Errorf("baca user_version: %w", err)
	}
	if uv > userVersionKnown {
		return fmt.Errorf("database skema v%d lebih baru dari binary yang dikenal (v%d); update binary lebih dulu", uv, userVersionKnown)
	}

	ddl, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return err
	}

	ctx := context.Background()
	tx, err := db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(ddl)); err != nil {
		return fmt.Errorf("DDL: %w", err)
	}

	now := support.NowStr()

	// Seed settings: hanya jika key belum ada (idempotent).
	for k, v := range seedSettings {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)
			 ON CONFLICT(key) DO NOTHING`, k, v, now); err != nil {
			return fmt.Errorf("seed settings %s: %w", k, err)
		}
	}

	// Seed job_state 10 baris.
	for _, t := range seedJobState {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_state(task_name,last_status) VALUES(?,'never')
			 ON CONFLICT(task_name) DO NOTHING`, t); err != nil {
			return fmt.Errorf("seed job_state %s: %w", t, err)
		}
	}

	// Seed burst_presets builtin 4 baris (hanya jika nama belum ada).
	for _, p := range seedBurstPresets {
		var one int
		_ = tx.QueryRowContext(ctx,
			`SELECT 1 FROM burst_presets WHERE lower(name)=lower(?)`, p.name).Scan(&one)
		if one == 1 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO burst_presets
			(name,service_type,upload_max_kbps,download_max_kbps,is_builtin,created_at,updated_at)
			VALUES(?,'any',?,?,1,?,?)`,
			p.name, p.up, p.down, now, now); err != nil {
			return fmt.Errorf("seed burst preset %s: %w", p.name, err)
		}
	}

	// app_license tepat 1 baris id=1 dengan app_id acak 16 byte hex
	// dari crypto/rand jika belum ada (Bab 11).
	var licID sql.NullInt64
	_ = tx.QueryRowContext(ctx, `SELECT id FROM app_license WHERE id=1`).Scan(&licID)
	if !licID.Valid {
		appID, err := support.RandomHex(16)
		if err != nil {
			return fmt.Errorf("app_id: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO app_license(id,app_id,updated_at) VALUES(1,?,?)`, appID, now); err != nil {
			return fmt.Errorf("seed app_license: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `PRAGMA user_version = 1`); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}

	// v2 (2026-12-26): CHECK user_type tabel sessions lama tidak memuat role
	// operator sehingga login operator gagal diam-diam. Tabel dibangun ulang
	// additif dengan data utuh; session aktif valid tetap dijaga.
	var uv2 int
	_ = tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&uv2)
	if uv2 < 2 {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE sessions RENAME TO sessions_v1`); err != nil {
			return fmt.Errorf("rename sessions: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_hash TEXT NOT NULL UNIQUE,
  user_type TEXT NOT NULL CHECK (user_type IN ('admin','operator','viewer','customer')),
  user_id INTEGER NOT NULL,
  csrf_token_hash TEXT NOT NULL,
  ingress TEXT NOT NULL DEFAULT 'public' CHECK (ingress IN ('public','zerotier','lan','tailscale')),
  ip_address TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  created_at TEXT NOT NULL
)`); err != nil {
			return fmt.Errorf("rebuild sessions: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions
			(id, token_hash, user_type, user_id, csrf_token_hash, ingress, ip_address, user_agent,
			 expires_at, last_seen_at, created_at)
			SELECT id, token_hash,
				CASE user_type WHEN 'admin' THEN 'admin' WHEN 'viewer' THEN 'viewer' WHEN 'customer' THEN 'customer' END,
				user_id, csrf_token_hash, ingress, ip_address, user_agent, expires_at, last_seen_at, created_at
			FROM sessions_v1`); err != nil {
			return fmt.Errorf("migrate sessions: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DROP TABLE sessions_v1`); err != nil {
			return fmt.Errorf("drop sessions_v1: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `PRAGMA user_version = 2`); err != nil {
			return fmt.Errorf("set user_version 2: %w", err)
		}
	}

	return tx.Commit()
}

// UserVersion membaca PRAGMA user_version.
func UserVersion(db *DB) (int, error) {
	var uv int
	err := db.Read.QueryRow("PRAGMA user_version").Scan(&uv)
	return uv, err
}

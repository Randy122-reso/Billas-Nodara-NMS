package store

import (
	"path/filepath"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// TestMigrateIdempotentDenganData: migrate jalan 2 kali di database kosong
// lalu di database berisi data uji — idempotent dan data utuh (checklist 18.2).
func TestMigrateIdempotentDenganData(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "uji.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate pertama: %v", err)
	}
	var uv1 int
	if err := db.Read.QueryRow(`PRAGMA user_version`).Scan(&uv1); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if uv1 != userVersionKnown {
		t.Fatalf("user_version = %d, harapkan %d", uv1, userVersionKnown)
	}

	// Data uji ditulis setelah migrate pertama.
	now := support.NowStr()
	res, err := db.Write.Exec(`INSERT INTO customers
                (customer_code, full_name, status, created_at, updated_at)
                VALUES('UJI-IDEM','Pelanggan Idempoten','active',?,?)`, now, now)
	if err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	id, _ := res.LastInsertId()

	// Migrate kedua: tidak boleh error dan tidak boleh mengubah data.
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate kedua: %v", err)
	}
	var nama string
	if err := db.Read.QueryRow(`SELECT full_name FROM customers WHERE id=?`, id).Scan(&nama); err != nil {
		t.Fatalf("data uji hilang setelah migrate kedua: %v", err)
	}
	if nama != "Pelanggan Idempoten" {
		t.Fatalf("nama berubah: %q", nama)
	}

	// Migrate ketiga (paranoid): tetap idempotent.
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate ketiga: %v", err)
	}
	var uv2 int
	_ = db.Read.QueryRow(`PRAGMA user_version`).Scan(&uv2)
	if uv2 != uv1 {
		t.Fatalf("user_version berubah %d -> %d", uv1, uv2)
	}

	// Seed settings tetap ada.
	var nSettings int
	if err := db.Read.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&nSettings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	if nSettings == 0 {
		t.Fatalf("seed settings kosong setelah migrate berulang")
	}
}

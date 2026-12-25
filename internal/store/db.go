// Package store membuka dan mengelola SQLite (Bab 8.2, 11.4).
// 1 pool tulis serial (SetMaxOpenConns(1)) + pool baca bebas WAL.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// DB menyimpan 2 pool: Write serial, Read bebas.
type DB struct {
	Write *sql.DB
	Read  *sql.DB
}

const dsnPragmas = "_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_pragma=journal_size_limit(67108864)"

// Open membuka database di path dengan 2 pool.
func Open(path string) (*DB, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("buat folder data: %w", err)
	}
	dsn := "file:" + path + "?" + dsnPragmas

	w, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Kontrak 11.4: semua tulis serial.
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)

	r, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(4)
	r.SetMaxIdleConns(4)

	if err := w.Ping(); err != nil {
		_ = w.Close()
		_ = r.Close()
		return nil, fmt.Errorf("database tidak bisa dibuka: %w", err)
	}
	return &DB{Write: w, Read: r}, nil
}

// Close menutup kedua pool.
func (d *DB) Close() error {
	errW := d.Write.Close()
	errR := d.Read.Close()
	if errW != nil {
		return errW
	}
	return errR
}

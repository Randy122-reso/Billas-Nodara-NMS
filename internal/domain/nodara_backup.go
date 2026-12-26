package domain

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// RouterBackupService Modul 11: export konfigurasi RouterOS tanpa secret,
// unduh FTP pasif, SHA256, retensi, dan jadwal per router (kontrak §12.11).
// Default OFF: FEATURE_ROUTER_BACKUP=false. Tidak ada route restore di v1.0.
type RouterBackupService struct{ Core }

// RouterBackup model baris router_backups.
type RouterBackup struct {
	ID          int64
	RouterID    int64
	Filename    string
	SizeBytes   int64
	SHA256      string
	TriggerKind string
	Status      string
	ErrorMasked string
	StartedAt   string
	FinishedAt  sql.NullString
}

var backupMu sync.Mutex // mutex per proses + cek baris running di database

// BackupUser user API khusus backup (kontrak: billas-backup).
const BackupUser = "billas-backup"

// Run menjalankan 1 backup: login API sebagai billas-backup, export tanpa
// show-sensitive ke file router, unduh FTP pasif dengan batas ukuran, SHA256,
// simpan 0600/0700, hapus file remote, baris success (kontrak §12.11).
func (s *RouterBackupService) Run(ctx context.Context, routerID int64, trigger string, actorID int64, ip string) (*RouterBackup, error) {
	if !s.Env.FeatureRouterBackup {
		return nil, &ErrDitolak{Alasan: "FEATURE_ROUTER_BACKUP=false"}
	}
	backupMu.Lock()
	defer backupMu.Unlock()

	// Baris running lebih tua dari 15 menit ditandai gagal (timeout proses).
	_, _ = s.DB.Write.Exec(`UPDATE router_backups SET status='failed', error_masked='timeout proses backup',
                finished_at=? WHERE status='running' AND started_at < ?`,
		support.NowStr(), support.FormatWaktu(time.Now().Add(-15*time.Minute)))
	var running int64
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM router_backups WHERE router_id=? AND status='running'`, routerID).Scan(&running); err != nil {
		return nil, err
	}
	if running > 0 {
		return nil, &ErrKonflik{Alasan: "backup router lain masih berjalan untuk router ini"}
	}

	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	var passEnc sql.NullString
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT backup_password_encrypted FROM routers WHERE id=?`,
		routerID).Scan(&passEnc); err != nil {
		return nil, err
	}
	if !passEnc.Valid || passEnc.String == "" {
		return nil, &ErrDitolak{Alasan: "password user backup router belum diset (backup_password_encrypted)"}
	}
	backupPass, err := support.Decrypt(s.EncryptKey, passEnc.String)
	if err != nil {
		return nil, &ErrDitolak{Alasan: "password backup tidak bisa dibuka"}
	}

	now := support.NowStr()
	filename := fmt.Sprintf("billas-%d-%s.rsc", routerID, support.Now().Format("20060102-150405"))
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO router_backups
                (router_id, filename, trigger_kind, status, started_at, created_by)
                VALUES(?,?,?,?,?,?)`, routerID, filename, trigger, "running", now, nullID(actorID))
	if err != nil {
		return nil, err
	}
	rowID, _ := res.LastInsertId()

	fail := func(masked string) (*RouterBackup, error) {
		_, _ = s.DB.Write.Exec(`UPDATE router_backups SET status='failed', error_masked=?, finished_at=? WHERE id=?`,
			masked, support.NowStr(), rowID)
		_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, jenis, severity, pesan, created_at)
                        VALUES(?, 'router_backup_gagal', 'warning', ?, ?)`, routerID, masked, support.NowStr())
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraBackupFailed, "router_backup", rowID,
			fmt.Sprintf(`{"router_id":%d,"alasan":%q}`, routerID, masked), ip)
		rb := &RouterBackup{ID: rowID, RouterID: routerID, Filename: filename, Status: "failed", ErrorMasked: masked}
		return rb, &ErrKonflik{Alasan: masked}
	}

	// 1. Export tanpa show-sensitive ke file di router (API binary read/write
	// terbatas khusus backup; koneksi terpisah, bukan koneksi telemetri).
	exportPath := filename
	conn, err := monitoring.DialBinary(ctx, r.Host, int(r.APIPort), BackupUser, backupPass,
		r.UseTLS, r.TLSInsecure, r.TLSFingerprint, 15*time.Second)
	if err != nil {
		return fail("login API backup gagal (ter-mask)")
	}
	if _, err := conn.Client.Execute(ctx, []string{"/export", "=file=" + exportPath}); err != nil {
		_ = conn.Close()
		return fail("export gagal (ter-mask)")
	}
	_ = conn.Close()

	// 2. Unduh FTP pasif (user backup yang sama, password sama).
	ftp := &monitoring.FTPClient{Host: r.Host, User: BackupUser, Password: backupPass,
		Timeout: time.Duration(s.Env.RouterBackupFTPTimeoutSec) * time.Second}
	data, derr := ftp.Download(exportPath)
	// 3. File remote dibersihkan juga saat unduh gagal, sebisa mungkin.
	cleanErr := ftp.Delete(exportPath)
	cleanNote := ""
	if cleanErr != nil {
		cleanNote = "; file remote gagal dibersihkan"
	}
	if derr != nil {
		return fail("unduh FTP gagal (ter-mask)" + cleanNote)
	}
	if len(data) == 0 {
		return fail("file export kosong" + cleanNote)
	}
	if int64(len(data)) > s.Env.RouterBackupMaxFileBytes {
		return fail("file melebihi batas ukuran" + cleanNote)
	}
	// Isi file tidak boleh memuat password user router (kontrak Lampiran C).
	if strings.Contains(string(data), backupPass) {
		return fail("file memuat secret — dibuang" + cleanNote)
	}

	// 4. Simpan ke ROUTER_BACKUP_DIR file 0600 dan folder 0700.
	dir := s.Env.RouterBackupDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail("folder backup tidak bisa dibuat")
	}
	localPath := filepath.Join(dir, filename)
	if err := os.WriteFile(localPath, data, 0o600); err != nil {
		return fail("file lokal tidak bisa ditulis")
	}
	sha := support.SHA256Hex(string(data))

	if _, err := s.DB.Write.Exec(`UPDATE router_backups SET status='success', size_bytes=?, sha256=?,
                finished_at=?, error_masked=? WHERE id=?`,
		len(data), sha, support.NowStr(), strings.TrimPrefix(cleanNote, "; "), rowID); err != nil {
		return fail("status backup tidak bisa ditulis")
	}
	_, _ = s.DB.Write.Exec(`INSERT INTO nodara_events (router_id, jenis, severity, pesan, created_at)
                VALUES(?, 'router_backup_sukses', 'info', ?, ?)`,
		routerID, fmt.Sprintf("Backup konfigurasi sukses: %s (%d byte)", filename, len(data)), support.NowStr())
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraBackupCreated, "router_backup", rowID,
		fmt.Sprintf(`{"router_id":%d,"file":%q,"size":%d}`, routerID, filename, len(data)), ip)
	s.applyRetention(ctx, routerID, r.BackupRetain)
	return &RouterBackup{ID: rowID, RouterID: routerID, Filename: filename,
		SizeBytes: int64(len(data)), SHA256: sha, TriggerKind: trigger, Status: "success"}, nil
}

// applyRetention menandai backup sukses tertua melebihi jumlah simpan per
// router sebagai deleted dan menghapus filenya; backup gagal tidak dihitung.
func (s *RouterBackupService) applyRetention(ctx context.Context, routerID int64, keep int) {
	if keep < 1 {
		keep = 14
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, filename FROM router_backups
                WHERE router_id=? AND status='success' ORDER BY started_at DESC`, routerID)
	if err != nil {
		return
	}
	type row struct {
		id   int64
		name string
	}
	var all []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.name) == nil {
			all = append(all, r)
		}
	}
	rows.Close()
	if len(all) <= keep {
		return
	}
	for _, r := range all[keep:] {
		_ = os.Remove(filepath.Join(s.Env.RouterBackupDir, r.name))
		_, _ = s.DB.Write.Exec(`UPDATE router_backups SET status='deleted', deleted_at=? WHERE id=?`,
			support.NowStr(), r.id)
	}
}

// List backup 1 router (data ringkas, tanpa isi file).
func (s *RouterBackupService) List(ctx context.Context, routerID int64) ([]RouterBackup, error) {
	q := `SELECT id, router_id, filename, size_bytes, sha256, trigger_kind, status, error_masked,
                started_at, finished_at FROM router_backups WHERE deleted_at IS NULL`
	args := []any{}
	if routerID > 0 {
		q += ` AND router_id=?`
		args = append(args, routerID)
	}
	q += ` ORDER BY started_at DESC LIMIT 200`
	rows, err := s.DB.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RouterBackup
	for rows.Next() {
		var b RouterBackup
		if err := rows.Scan(&b.ID, &b.RouterID, &b.Filename, &b.SizeBytes, &b.SHA256, &b.TriggerKind,
			&b.Status, &b.ErrorMasked, &b.StartedAt, &b.FinishedAt); err != nil {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

// LocalPath path file backup tersimpan; hanya dibuka untuk unduh admin.
func (s *RouterBackupService) LocalPath(b RouterBackup) string {
	return filepath.Join(s.Env.RouterBackupDir, b.Filename)
}

// Delete hapus file backup dan tandai baris deleted.
func (s *RouterBackupService) Delete(ctx context.Context, backupID, actorID int64, ip string) error {
	var filename string
	var status string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT filename, status FROM router_backups WHERE id=?`,
		backupID).Scan(&filename, &status); err != nil {
		return &ErrDitolak{Alasan: "backup tidak ditemukan"}
	}
	if status == "running" {
		return &ErrKonflik{Alasan: "backup masih berjalan"}
	}
	if filename != "" {
		_ = os.Remove(filepath.Join(s.Env.RouterBackupDir, filename))
	}
	_, err := s.DB.Write.Exec(`UPDATE router_backups SET status='deleted', deleted_at=? WHERE id=?`,
		support.NowStr(), backupID)
	if err != nil {
		return err
	}
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraBackupDeleted, "router_backup", backupID, `{}`, ip)
	return nil
}

// CleanupExpired menghapus baris backup gagal lebih tua dari 90 hari
// (dipanggil cron nodara_cleanup; kontrak §12.11).
func (s *RouterBackupService) CleanupExpired(ctx context.Context) (int64, error) {
	cut := support.FormatWaktu(support.Now().AddDate(0, 0, -90))
	res, err := s.DB.Write.ExecContext(ctx, `DELETE FROM router_backups WHERE status IN ('failed','missing')
                AND started_at < ?`, cut)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// RunDue menjalankan backup yang jatuh tempo jadwal menurut Asia/Jakarta.
// Dipanggil task cron router_backup tiap menit (kontrak §12.11).
func (s *RouterBackupService) RunDue(ctx context.Context) (ran int, err error) {
	if !s.Env.FeatureRouterBackup {
		return 0, nil
	}
	routers, err := s.S.Routers.List(ctx)
	if err != nil {
		return 0, err
	}
	now := support.Now()
	for _, r := range routers {
		if !r.IsActive || r.BackupSchedule == "off" {
			continue
		}
		if r.BackupTime != now.Format("15:04") {
			continue
		}
		if r.BackupSchedule == "weekly" && now.Weekday() != time.Weekday(r.BackupWeekday) {
			continue
		}
		if _, berr := s.Run(ctx, r.ID, "scheduled", 0, "cron"); berr != nil {
			continue
		}
		ran++
	}
	return ran, nil
}

// UpdateSchedule mengubah jadwal backup per router (admin, teraudit).
func (s *RouterBackupService) UpdateSchedule(ctx context.Context, routerID int64, schedule, backupTime string, weekday, retain int, actorID int64, ip string) error {
	switch schedule {
	case "off", "daily", "weekly":
	default:
		return &ErrDitolak{Alasan: "jadwal wajib off, daily, atau weekly"}
	}
	if !matchedGlob(backupTime) {
		return &ErrDitolak{Alasan: "jam wajib format HH:MM"}
	}
	if weekday < 0 || weekday > 6 {
		return &ErrDitolak{Alasan: "hari wajib 0 (Minggu) sampai 6 (Sabtu)"}
	}
	if retain < 1 || retain > 365 {
		return &ErrDitolak{Alasan: "retensi wajib 1 sampai 365"}
	}
	if _, err := s.DB.Write.ExecContext(ctx, `UPDATE routers SET backup_schedule=?, backup_time=?,
                backup_weekday=?, backup_retain_count=?, updated_at=? WHERE id=?`,
		schedule, backupTime, weekday, retain, support.NowStr(), routerID); err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraBackupSchedule, "router", routerID,
		fmt.Sprintf(`{"schedule":%q,"time":%q,"weekday":%d,"retain":%d}`, schedule, backupTime, weekday, retain), ip)
}

func matchedGlob(t string) bool {
	if len(t) != 5 || t[2] != ':' {
		return false
	}
	for i, c := range t {
		if i == 2 {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return t[:2] <= "23" && t[3:] <= "59"
}

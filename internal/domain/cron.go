package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// CronService menjalankan 10 task cron dengan job_state sebagai pengunci
// dobel pemicu (alur cron Bab 6: 2 pemicu, 1 pintu logika).
type CronService struct{ Core }

// CronTask adalah 1 task yang dijalankan.
type CronTask struct {
	Name    string
	Status  string // ran | skipped
	Summary map[string]any
	Reason  string
}

// Run memicu semua task yang jatuh tempo (endpoint internal + ticker).
func (s *CronService) Run(ctx context.Context, tokenIP string) (map[string]CronTask, error) {
	tasks := map[string]CronTask{}
	order := []string{"invoices", "isolir", "vouchers", "order_expire", "invoice_expire",
		"backup", "logs", "captive_sessions", "nodara_cleanup", "router_backup", "nodara_collectors"}
	for _, name := range order {
		tasks[name] = s.runTask(ctx, name, tokenIP)
	}
	return tasks, nil
}

func (s *CronService) runTask(ctx context.Context, name, ip string) CronTask {
	// job_state: task yang belum waktunya tidak jalan (mencegah dobel 2 pemicu).
	interval := s.Env.CronInvSec[name]
	var lastFinished sql.NullString
	var status string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT last_finished_at, last_status FROM job_state WHERE task_name=?`, name).
		Scan(&lastFinished, &status)
	if err != nil && err != sql.ErrNoRows {
		return CronTask{Name: name, Status: "skipped", Reason: "job_state error"}
	}
	if lastFinished.Valid && lastFinished.String != "" {
		if last, err := support.ParseWaktu(lastFinished.String); err == nil {
			elapsed := support.Now().Sub(last).Seconds()
			if float64(interval) > elapsed {
				return CronTask{Name: name, Status: "skipped", Reason: "not_due"}
			}
		}
	}
	_, _ = s.DB.Write.ExecContext(ctx, `UPDATE job_state SET last_started_at=?, last_status='running' WHERE task_name=?`,
		support.NowStr(), name)

	task := s.execute(ctx, name)

	sum, _ := json.Marshal(task.Summary)
	finalStatus := "ran"
	if task.Status == "skipped" {
		finalStatus = "skipped"
	}
	_, _ = s.DB.Write.ExecContext(ctx, `UPDATE job_state SET last_finished_at=?, last_status=?,
                last_summary_json=? WHERE task_name=?`, support.NowStr(), finalStatus, string(sum), name)

	meta := fmt.Sprintf(`{"status":%q}`, finalStatus)
	_ = s.S.Audit.Write(ctx, nil, "system", 0, ActCronTaskRan, "job_state", 0, name, ip)
	_ = meta
	return task
}

func (s *CronService) execute(ctx context.Context, name string) CronTask {
	switch name {
	case "invoices":
		created, err := s.generateNextInvoices(ctx)
		return cronResult("invoices", err, map[string]any{"created": created})
	case "isolir":
		count, err := s.runIsolir(ctx)
		return cronResult("isolir", err, map[string]any{"isolated": count})
	case "vouchers":
		n, err := s.S.Vouchers.RevokeExpired(ctx)
		return cronResult("vouchers", err, map[string]any{"revoked": n})
	case "order_expire":
		n, err := s.S.Orders.ExpirePending(ctx)
		return cronResult("order_expire", err, map[string]any{"expired": n})
	case "invoice_expire":
		n, err := s.S.Invoices.ExpireOverdue(ctx, s.Env.CronGraceIsolirDays)
		return cronResult("invoice_expire", err, map[string]any{"expired": n})
	case "backup":
		path, err := s.BackupDatabase()
		if err != nil {
			return cronResult("backup", err, nil)
		}
		return CronTask{Name: "backup", Status: "ran", Summary: map[string]any{"file": filepath.Base(path)}}
	case "logs":
		// Pembersihan: session kedaluwarsa, karantina kode lewat.
		sessN, _ := s.SessionCleanup(ctx)
		relN, err := s.S.Reconcile.ReleaseQuarantineExpired(ctx)
		return cronResult("logs", err, map[string]any{"sessions": sessN, "released": relN})
	case "captive_sessions":
		n, err := s.S.Captive.ExpireStale(ctx)
		return cronResult("captive_sessions", err, map[string]any{"expired": n})
	case "nodara_cleanup":
		if !s.Env.FeatureNodara {
			return CronTask{Name: name, Status: "skipped", Reason: "modul_belum_aktif"}
		}
		cut := support.FormatWaktu(support.Now().AddDate(0, 0, -s.Env.NodaraEventRetentionDays))
		res, err := s.DB.Write.Exec(`DELETE FROM nodara_events WHERE created_at < ?`, cut)
		if err != nil {
			return cronResult(name, err, nil)
		}
		n, _ := res.RowsAffected()
		// Retensi sampel Rx (ONU_RX_RETENTION_DAYS default 7) dan baris
		// backup gagal lebih tua dari 90 hari (kontrak §12.11).
		rxCut := support.FormatWaktu(support.Now().AddDate(0, 0, -s.Env.ONURxRetentionDays))
		rxRes, _ := s.DB.Write.Exec(`DELETE FROM onu_rx_samples WHERE sampled_at < ?`, rxCut)
		rxN, _ := rxRes.RowsAffected()
		bkN, _ := s.S.Backups.CleanupExpired(ctx)
		return CronTask{Name: name, Status: "ran", Summary: map[string]any{"deleted_events": n, "deleted_rx_samples": rxN, "deleted_failed_backups": bkN}}
	case "router_backup":
		// Backup konfigurasi RouterOS berflag OFF di rilis (kontrak §12.11):
		// cron menjalankan yang jatuh tempo jadwal per router menurut Asia/Jakarta.
		if !s.Env.FeatureRouterBackup {
			return CronTask{Name: name, Status: "skipped", Reason: "flag_off"}
		}
		ran, err := s.S.Backups.RunDue(ctx)
		return cronResult(name, err, map[string]any{"ran": ran})
	case "nodara_collectors":
		// Task tambahan (key ditambah, kontrak JSON tidak diganti): siklus
		// kolektor Modul 11 — telemetri, walk OLT, ping endpoint, refresh
		// engine status, dan dispatch outbox notifikasi.
		if !s.Env.FeatureNodara {
			return CronTask{Name: name, Status: "skipped", Reason: "flag_off"}
		}
		sum := map[string]any{}
		telOK, telFail := s.S.Telemetry.PollAll(ctx)
		sum["telemetry_ok"], sum["telemetry_fail"] = telOK, telFail
		oltOK, oltFail := s.S.OLTs.PollAll(ctx)
		sum["olt_ok"], sum["olt_fail"] = oltOK, oltFail
		sum["endpoint_ping"] = s.S.Endpoints.PingAll(ctx)
		s.S.Nodara.RefreshEngine(ctx)
		n, _ := s.S.Notify.DispatchOutbox(ctx, 20)
		sum["outbox_sent"] = n
		return CronTask{Name: name, Status: "ran", Summary: sum}
	}
	return CronTask{Name: name, Status: "skipped", Reason: "task tidak dikenal"}
}

func cronResult(name string, err error, summary map[string]any) CronTask {
	if err != nil {
		return CronTask{Name: name, Status: "skipped", Reason: "error", Summary: map[string]any{"error": truncateErr(err)}}
	}
	return CronTask{Name: name, Status: "ran", Summary: summary}
}

// generateNextInvoices cron invoices: buat invoice 7 hari sebelum paid_until
// berakhir (kontrak §12.3), period_start = paid_until + 1 hari.
func (s *CronService) generateNextInvoices(ctx context.Context) (int, error) {
	// Pelanggan active yang paid_until-nya dalam 7 hari dan belum punya invoice unpaid.
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT c.id, c.paid_until
                FROM customers c
                WHERE c.status='active' AND c.paid_until IS NOT NULL
                  AND date(c.paid_until) <= date('now', '+7 days')
                  AND NOT EXISTS (SELECT 1 FROM invoices i WHERE i.customer_id=c.id AND i.status='unpaid')`)
	if err != nil {
		return 0, err
	}
	type pair struct {
		id        int64
		paidUntil string
	}
	var list []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.paidUntil); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	created := 0
	for _, p := range list {
		c, err := s.S.Customers.GetByID(ctx, p.id)
		if err != nil {
			continue
		}
		if !c.PackageID.Valid {
			continue
		}
		pkg, err := s.S.Packages.GetByID(ctx, c.PackageID.Int64)
		if err != nil || pkg.PriceIDR <= 0 {
			continue
		}
		start, end := s.S.Invoices.NextPeriod(ctx, c)
		if _, err := s.S.Invoices.Create(ctx, p.id, pkg.PriceIDR, start, end, start, "cron", "system", 0, ""); err != nil {
			continue
		}
		created++
	}
	return created, nil
}

// runIsolir cron isolir (§12.3, normatif):
//  1. Pelanggan active, paid_until tidak kosong, today > paid_until + tenggang.
//  2. Skip garansi aktif (service_guaranteed_until >= today).
//  3. Skip jika ada invoice paid dengan period_end > paid_until (data inkonsisten,
//     terlihat di log, bukan pelanggan dihukum).
//  4. paid_until kosong + active > tenggang sejak created_at = peringatan dashboard,
//     tidak auto-isolir di v1.0.
//  5. Isolir = status isolated + enqueue pppoe_disable, pppoe_kick + audit.
func (s *CronService) runIsolir(ctx context.Context) (int, error) {
	today := support.HariIni()
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, paid_until, service_guaranteed_until FROM customers
                WHERE status='active' AND paid_until IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	type cand struct {
		id        int64
		paidUntil string
		guarantee sql.NullString
	}
	var list []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.paidUntil, &c.guarantee); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	isolated := 0
	for _, c := range list {
		pu, err := support.ParseTanggal(c.paidUntil)
		if err != nil {
			continue
		}
		// Tenggang dihitung dari paid_until, bukan due_date (12.3).
		graceLimit := support.TimeDay(pu.AddDate(0, 0, s.Env.CronGraceIsolirDays))
		if !today.After(graceLimit.Time()) {
			continue
		}
		// 2. Skip garansi aktif (kontrak 1.2 isolir wajib skip garansi).
		if c.guarantee.Valid && c.guarantee.String != "" {
			g, err := support.ParseTanggal(c.guarantee.String)
			if err == nil && !today.After(support.TimeDay(g).Time()) {
				continue
			}
		}
		// 3. Skip data tidak konsisten.
		var n int
		if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM invoices
                        WHERE customer_id=? AND status='paid' AND period_end > ?`, c.id, c.paidUntil).Scan(&n); err == nil && n > 0 {
			continue
		}
		tx, err := s.DB.Write.Begin()
		if err != nil {
			return isolated, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE customers SET status='isolated', updated_at=? WHERE id=?`,
			support.NowStr(), c.id); err != nil {
			_ = tx.Rollback()
			continue
		}
		payload := fmt.Sprintf(`{"customer_id":%d}`, c.id)
		_ = s.S.Retry.enqueueTx(ctx, tx, "pppoe_disable", 0, payload, fmt.Sprintf("pppoe_disable:customer:%d", c.id))
		_ = s.S.Retry.enqueueTx(ctx, tx, "pppoe_kick", 0, payload, fmt.Sprintf("pppoe_kick:customer:%d", c.id))
		if err := s.S.Audit.Write(ctx, tx, "system", 0, ActCustomerIsolated, "customer", c.id,
			fmt.Sprintf(`{"paid_until":%q}`, c.paidUntil), ""); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		isolated++
	}
	return isolated, nil
}

// BackupDatabase menyalin database dengan aman WAL via VACUUM INTO (11.5):
// copy file mentah saat WAL aktif dilarang.
func (s *CronService) BackupDatabase() (string, error) {
	dir := filepath.Join(filepath.Dir(s.Env.DBPath), "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("billas-%s.db", support.Now().Format("20060102-150405"))
	target := filepath.Join(dir, name)
	_, err := s.DB.Write.Exec(fmt.Sprintf("VACUUM INTO '%s'", target))
	if err != nil {
		return "", err
	}
	_ = s.S.Audit.Write(context.Background(), nil, "system", 0, ActBackupCreated, "backup", 0, name, "")
	return target, nil
}

// SessionCleanup membersihkan session kedaluwarsa.
func (s *CronService) SessionCleanup(ctx context.Context) (int64, error) {
	res, err := s.DB.Write.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, support.NowStr())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// JobStates membaca semua job_state untuk /ready dan dashboard.
func (s *CronService) JobStates(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT task_name, last_status FROM job_state`)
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

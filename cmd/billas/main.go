// Command billas adalah satu-satunya binary Billas Go v1.0 (Bab 9).
// Subcommand: serve|migrate|healthcheck|admin-create|nodara-poll-once|
// olt-poll-once|router-backup-run|license-status|restore-check|qris-inspect|
// qris-assign-fixed-codes|backup|cron-run.
//
// Wiring manual di main (keputusan §8.1): konstruktor eksplisit, mudah diaudit.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/domain"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/httpapi"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/monitoring"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

var logger = log.New(os.Stdout, "[billas] ", log.LstdFlags|log.LUTC)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = runServe()
	case "migrate":
		err = runMigrate()
	case "healthcheck":
		err = runHealthcheck()
	case "admin-create":
		err = runAdminCreate(args)
	case "backup":
		err = runBackup()
	case "cron-run":
		err = runCronRun()
	case "qris-inspect":
		err = runQrisInspect(args)
	case "qris-assign-fixed-codes":
		err = runQrisAssign(args)
	case "restore-check":
		err = runRestoreCheck(args)
	case "nodara-poll-once":
		err = runNodaraPollOnce()
	case "olt-poll-once":
		err = runOLTPollOnce(args)
	case "router-backup-run":
		err = runRouterBackupRun(args)
	case "license-status":
		err = runLicenseStatus()
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "subcommand tidak dikenal: %s\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		logger.Fatalf("%s: %v", cmd, err)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `billas — billing + BurstCalc + ZeroTier test + monitoring Nodara-NMS (1 binary)

Subcommand:
  serve                      jalankan HTTP server + worker + cron ticker
  migrate                    terapkan skema idempotent lalu cetak user_version
  healthcheck                cek /health lokal (untuk container healthcheck)
  admin-create               buat user admin pertama
  backup                     backup database (VACUUM INTO) ke folder backup
  cron-run                   jalankan seluruh task cron sekali
  qris-inspect               inspeksi payload QRIS statis (tanpa mencetak payload penuh)
  qris-assign-fixed-codes    assign kode tetap pelanggan [--dry-run]
  restore-check              periksa salinan backup read-only [--db path]
  nodara-poll-once           baca sesi + secret semua router 1 kali (ringkasan ter-mask)
  olt-poll-once              walk OLT 1 kali [--olt ID]
  router-backup-run          backup konfigurasi RouterOS 1 router [--router ID]
  license-status             status lisensi (tanpa payload/tanda tangan)
`)
}

// openCore menyusun config + DB + service; dipakai semua subcommand yang butuh data.
func openCore(migrate bool) (*config.Env, *store.DB, *domain.Service, error) {
	env := config.Load()
	if err := env.Validate(); err != nil {
		return nil, nil, nil, err
	}
	db, err := store.Open(env.DBPath)
	if err != nil {
		return nil, nil, nil, err
	}
	if migrate || env.AutoMigrate {
		if err := store.Migrate(db); err != nil {
			return nil, nil, nil, err
		}
	}
	return env, db, domain.NewService(db, env), nil
}

// runServe menjalankan HTTP server dengan timeout eksplisit dan shutdown
// bersih di bawah 10 detik (Bab 16, Bab 20). Binary juga PID 1 di container:
// SIGTERM ditangani, tidak ada child process.
func runServe() error {
	env, db, dom, err := openCore(true)
	if err != nil {
		return err
	}
	defer db.Close()
	sess := &session.Store{DB: db.Write}
	render, err := web.NewRenderer(env.PosterBrand, env.WifiBrandName)
	if err != nil {
		return err
	}
	h := httpapi.NewHandler(db, env, dom, sess, render, env.WorkerEnabled)

	// Worker retry queue.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if env.WorkerEnabled {
		go func() {
			for {
				n, err := dom.Retry.WorkerLoop(ctx, 10)
				if err != nil {
					logger.Printf("worker: %v", err)
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Duration(env.RetryIntervalSec) * time.Second):
					}
				}
				if n == 0 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Duration(env.RetryIntervalSec) * time.Second):
					}
				}
			}
		}()
	}

	// Kolektor Modul 11: telemetri, walk OLT, dan ping endpoint statis dengan
	// interval env masing-masing (kontrak 12.11). Ticker cron tetap untuk
	// task bisnis; kolektor jalan tersendiri agar 10 detik telemetri tercapai.
	if env.FeatureNodara && env.WorkerEnabled {
		collectors := func() {
			if env.FeatureTelemetry && env.NodaraRESTPass != "" {
				_, _ = dom.Telemetry.PollAll(ctx)
			}
			if env.FeatureOLTSNMP {
				_, _ = dom.OLTs.PollAll(ctx)
			}
			if env.FeatureStaticEndpoints {
				_ = dom.Endpoints.PingAll(ctx)
			}
			dom.Nodara.RefreshEngine(ctx)
			if _, err := dom.Notify.DispatchOutbox(ctx, 20); err != nil {
				logger.Printf("notify outbox: %v", err)
			}
		}
		go func() {
			tel := time.Duration(env.TelemetryPollSec) * time.Second
			if tel <= 0 {
				tel = 10 * time.Second
			}
			t := time.NewTicker(tel)
			defer t.Stop()
			for {
				collectors()
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}

	// Cron ticker internal (opsional; produksi memakai RouterOS Scheduler).
	if env.CronEnabled && env.CronTicker {
		go func() {
			for {
				if _, err := dom.Cron.Run(ctx, "internal-ticker"); err != nil {
					logger.Printf("cron: %v", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(60 * time.Second):
				}
			}
		}()
	}

	srv := &http.Server{
		Addr:              env.ListenAddr,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	logger.Printf("serve: %s env=%s worker=%v cron_ticker=%v burstcalc=%v burstcalc_apply=%v nodara=%v zerotier=%v",
		env.ListenAddr, env.AppEnv, env.WorkerEnabled, env.CronTicker && env.CronEnabled,
		env.FeatureBurstCalc, env.FeatureBurstCalcApply, env.FeatureNodara, env.FeatureZeroTier)

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	select {
	case err := <-errCh:
		return err
	case <-stop:
		logger.Printf("shutdown bersih dimulai")
	}
	// Flush akumulasi bw_daily saat shutdown bersih (kontrak 12.11).
	dom.Telemetry.FlushAllWAN()
	cancel()
	shCtx, shCancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer shCancel()
	if err := srv.Shutdown(shCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Printf("shutdown selesai")
	return nil
}

// runMigrate menerapkan skema dan mencetak status versi.
func runMigrate() error {
	env := config.Load()
	if err := env.Validate(); err != nil {
		return err
	}
	db, err := store.Open(env.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(db); err != nil {
		return err
	}
	var uv int
	var nTables int
	if err := db.Read.QueryRow("PRAGMA user_version").Scan(&uv); err != nil {
		return err
	}
	if err := db.Read.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&nTables); err != nil {
		return err
	}
	fmt.Printf("migrate ok: user_version=%d tables=%d\n", uv, nTables)
	return nil
}

// runHealthcheck dipanggil container healthcheck: GET /health lokal.
func runHealthcheck() error {
	env := config.Load()
	port := strings.TrimPrefix(env.ListenAddr, ":")
	url := "http://127.0.0.1:" + port + "/health"
	cl := &http.Client{Timeout: 5 * time.Second}
	resp, err := cl.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck %s: status %d", url, resp.StatusCode)
	}
	fmt.Println("ok")
	return nil
}

// runAdminCreate membuat user admin pertama: --username --password
// (atau env ADMIN_USERNAME/ADMIN_PASSWORD). Password divalidasi Bab 16.
func runAdminCreate(args []string) error {
	fs := flag.NewFlagSet("admin-create", flag.ExitOnError)
	username := fs.String("username", os.Getenv("ADMIN_USERNAME"), "nama user admin")
	password := fs.String("password", os.Getenv("ADMIN_PASSWORD"), "password (tidak dicatat log)")
	fs.Parse(args)
	if *username == "" || *password == "" {
		return errors.New("admin-create wajib --username dan --password")
	}
	_, _, dom, err := openCore(true)
	if err != nil {
		return err
	}
	id, err := dom.Users.Create(context.Background(), *username, *username, "admin", *password, 0, "")
	if err != nil {
		return err
	}
	fmt.Printf("admin %d dibuat: %s\n", id, *username)
	return nil
}

// runBackup membuat file backup database.
func runBackup() error {
	_, _, dom, err := openCore(true)
	if err != nil {
		return err
	}
	path, err := dom.Cron.BackupDatabase()
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

// runCronRun menjalankan seluruh task cron sekali (dipakai RouterOS Scheduler).
func runCronRun() error {
	_, _, dom, err := openCore(true)
	if err != nil {
		return err
	}
	tasks, err := dom.Cron.Run(context.Background(), "cli")
	if err != nil {
		return err
	}
	for _, t := range tasks {
		fmt.Printf("%s: %s %s\n", t.Name, t.Status, t.Reason)
	}
	return nil
}

// runQrisInspect mencetak tag 01, 53, merchant 59, NMID ter-mask, dan status
// CRC (Bab 14.9). Payload penuh tidak pernah dicetak.
func runQrisInspect(args []string) error {
	payload := ""
	if len(args) > 0 {
		payload = args[0]
	} else {
		env := config.Load()
		payload = env.QrisStaticPayload
	}
	if payload == "" {
		return errors.New("payload kosong: berikan sebagai argumen atau QRIS_STATIC_PAYLOAD")
	}
	out, err := qris.Inspect(payload)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

// runQrisAssign assign kode tetap semua pelanggan; --dry-run tanpa menulis.
func runQrisAssign(args []string) error {
	fs := flag.NewFlagSet("qris-assign-fixed-codes", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "tampilkan rencana tanpa menulis database")
	fs.Parse(args)
	_, db, dom, err := openCore(true)
	if err != nil {
		return err
	}
	rows, err := db.Read.Query(`SELECT id, full_name FROM customers
		WHERE status IN ('active','isolated') ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type cust struct {
		id   int64
		nama string
	}
	var list []cust
	for rows.Next() {
		var c cust
		if err := rows.Scan(&c.id, &c.nama); err != nil {
			return err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	fails := 0
	for _, c := range list {
		plan, err := dom.Reconcile.AssignFixedCode(context.Background(), c.id, 0, false, 0, "cli", *dry)
		if err != nil {
			fmt.Printf("customer %d (%s): GAGAL: %v\n", c.id, c.nama, err)
			fails++
			continue
		}
		if plan.Tabrakan {
			fmt.Printf("customer %d (%s): kode %d payable %d TABRAKAN dgn %s\n",
				c.id, c.nama, plan.FixedCode, plan.Payable, plan.TabrakanDgn)
			continue
		}
		fmt.Printf("customer %d (%s): kode %d base %d payable %d\n",
			c.id, c.nama, plan.FixedCode, plan.BaseAmount, plan.Payable)
	}
	if !*dry && fails > 0 {
		return fmt.Errorf("%d pelanggan gagal di-assign", fails)
	}
	if *dry {
		fmt.Println("(dry-run, tidak ada perubahan database)")
	}
	return nil
}

// runRestoreCheck membuka salinan backup read-only dan mencetak statistik.
// Database berjalan tidak disentuh (Bab 14.13).
func runRestoreCheck(args []string) error {
	fs := flag.NewFlagSet("restore-check", flag.ExitOnError)
	dbPath := fs.String("db", "", "path salinan database backup")
	fs.Parse(args)
	if *dbPath == "" {
		return errors.New("restore-check wajib --db path")
	}
	d, err := sql.Open("sqlite", *dbPath+"?mode=ro")
	if err != nil {
		return err
	}
	defer d.Close()
	var uv int
	if err := d.QueryRow("PRAGMA user_version").Scan(&uv); err != nil {
		return err
	}
	count := func(table string) (string, string) {
		var n int64
		if err := d.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
			return "0", "tabel tidak ada"
		}
		return strconv.FormatInt(n, 10), ""
	}
	cust, _ := count("customers")
	inv, _ := count("invoices")
	node, _ := count("network_nodes")
	point := "0"
	var n int64
	if err := d.QueryRow(`SELECT COUNT(*) FROM customers WHERE lat IS NOT NULL AND lng IS NOT NULL`).Scan(&n); err == nil {
		point = strconv.FormatInt(n, 10)
	}
	var nTables int64
	_ = d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&nTables)
	fmt.Printf("user_version=%d tables=%d customers=%s invoices=%s nodes=%s titik=%s\n",
		uv, nTables, cust, inv, node, point)
	return nil
}

// Subcommand Modul 11 (kontrak CLI 12.11): ringkasan ter-mask, payload dan
// secret tidak pernah dicetak.

// runNodaraPollOnce membaca sesi dan secret semua router aktif 1 kali dan
// mencetak ringkasan ter-mask tanpa menulis presence.
func runNodaraPollOnce() error {
	env, _, dom, err := openCore(false)
	if err != nil {
		return err
	}
	_ = env
	routers, err := dom.Routers.List(context.Background())
	if err != nil {
		return err
	}
	okCount, failCount := 0, 0
	for _, r := range routers {
		if !r.IsActive {
			continue
		}
		sessions, errS := dom.Nodara.PeekSessions(context.Background(), r.ID)
		secrets, errK := dom.Nodara.PeekSecrets(context.Background(), r.ID)
		if errS != nil || errK != nil {
			fmt.Printf("router %s: error ter-mask (REST tidak terbaca)\n", r.Name)
			failCount++
			continue
		}
		unmapped := 0
		var one int64
		for _, s := range sessions {
			if err := dom.DB.Read.QueryRow(`SELECT 1 FROM customers WHERE lower(pppoe_username)=? AND router_id=?`,
				strings.ToLower(s.Name), r.ID).Scan(&one); err != nil {
				unmapped++
			}
		}
		fmt.Printf("router %s: sesi aktif %d, secret %d, belum terpetakan %d, REST ok\n",
			r.Name, len(sessions), len(secrets), unmapped)
		okCount++
	}
	fmt.Printf("nodara-poll-once selesai: %d ok, %d gagal\n", okCount, failCount)
	return nil
}

// runOLTPollOnce walk OLT aktif 1 kali tanpa menulis onu_devices: nama OLT,
// profil dan label verifikasi, jumlah ONU, status SNMP ok atau error ter-mask.
func runOLTPollOnce(args []string) error {
	_, _, dom, err := openCore(false)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("olt-poll-once", flag.ExitOnError)
	oltID := fs.Int64("olt", 0, "ID OLT (0 = semua OLT aktif)")
	fs.Parse(args)
	olts, err := dom.OLTs.List(context.Background())
	if err != nil {
		return err
	}
	okCount, failCount := 0, 0
	for _, o := range olts {
		if !o.IsActive || (*oltID != 0 && o.ID != *oltID) {
			continue
		}
		readings, werr := dom.OLTs.PeekWalk(context.Background(), o.ID)
		prof := monitoring.MergeProfile(monitoring.BuiltinProfiles()[o.ProfileKey], o.CustomOIDJSON)
		label := monitoring.ProfileDisplayLabel(prof)
		if werr != nil {
			fmt.Printf("OLT %s: profil %s, error ter-mask\n", o.Name, label)
			failCount++
			continue
		}
		online := 0
		for _, rd := range readings {
			if rd.Online {
				online++
			}
		}
		fmt.Printf("OLT %s: profil %s, ONU terbaca %d, online %d, SNMP ok\n",
			o.Name, label, len(readings), online)
		okCount++
	}
	fmt.Printf("olt-poll-once selesai: %d ok, %d gagal (tidak menulis onu_devices)\n", okCount, failCount)
	return nil
}

// runRouterBackupRun menjalankan 1 backup manual lewat service yang sama
// dengan UI, menghormati flag dan mutex, mencetak nama file dan SHA256.
func runRouterBackupRun(args []string) error {
	_, _, dom, err := openCore(false)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("router-backup-run", flag.ExitOnError)
	routerID := fs.Int64("router", 0, "ID router (wajib)")
	fs.Parse(args)
	if *routerID == 0 {
		return errors.New("router-backup-run wajib --router ID")
	}
	b, err := dom.Backups.Run(context.Background(), *routerID, "cli", 0, "cli")
	if err != nil {
		return err
	}
	fmt.Printf("backup sukses: %s (%d byte) sha256=%s\n", b.Filename, b.SizeBytes, b.SHA256)
	return nil
}

// runLicenseStatus mencetak App ID, status lisensi, tier, kuota, dan masa
// berlaku. Payload utuh dan tanda tangan tidak pernah dicetak.
func runLicenseStatus() error {
	_, _, dom, err := openCore(false)
	if err != nil {
		return err
	}
	st := dom.License.Status(context.Background())
	fmt.Printf("app_id=%s status=%s tier=%s max_routers=%s max_olts=%s expires_at=%s\n",
		st.AppID, st.Status, st.Tier, kuotaStr(st.MaxRouters), kuotaStr(st.MaxOLTs), st.ExpiresAt)
	return nil
}

func kuotaStr(p *int64) string {
	if p == nil {
		return "tanpa_batas"
	}
	return strconv.FormatInt(*p, 10)
}

package domain

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/burst"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/rosapi"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/store"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// fakeRouter server API RouterOS mini untuk test apply/restore Modul 9
// (pola sama dengan fake server rosapi: length-prefixed, !re/!done/!trap).
type fakeRouter struct {
	ln       net.Listener
	profiles map[string]map[string]string // name -> fields (rate-limit)
	queues   map[string]map[string]string // name -> 6 fields
}

func newFakeRouter(t *testing.T) *fakeRouter {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	f := &fakeRouter{
		ln:       ln,
		profiles: map[string]map[string]string{},
		queues:   map[string]map[string]string{},
	}
	go f.serve()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeRouter) port() int {
	s := f.ln.Addr().String()
	i := strings.LastIndex(s, ":")
	p := 0
	for _, c := range s[i+1:] {
		p = p*10 + int(c-'0')
	}
	return p
}

func readSent(c net.Conn) ([]string, error) {
	var out []string
	for {
		w, err := rosapi.ReadWord(c)
		if err != nil {
			return nil, err
		}
		if w == "" {
			return out, nil
		}
		out = append(out, w)
	}
}

func (f *fakeRouter) serve() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			for {
				sent, err := readSent(c)
				if err != nil {
					return
				}
				if len(sent) == 0 {
					continue
				}
				cmd := sent[0]
				if cmd == "/login" {
					ok := false
					for _, w := range sent {
						if w == "=name=admin" {
							ok = true
						}
					}
					if ok {
						writeSent(c, "!done")
					} else {
						writeSent(c, "!trap", "=message=bad credentials")
					}
					continue
				}
				q := map[string]string{}
				for _, w := range sent {
					if strings.HasPrefix(w, "?") {
						kv := strings.TrimPrefix(w, "?")
						if i := strings.Index(kv, "="); i > 0 {
							q[kv[:i]] = kv[i+1:]
						} else {
							q[kv] = ""
						}
					}
				}
				switch {
				case strings.HasPrefix(cmd, "/ppp/profile/print"):
					if id, ok := q[".id"]; ok && id != "" {
						for name, flds := range f.profiles {
							if flds[".id"] == id {
								writeSent(c, "!re", "=.id="+id, "=name="+name, "=rate-limit="+flds["rate-limit"])
							}
						}
					} else if name, ok := q["name"]; ok && name != "" {
						if flds, ok := f.profiles[name]; ok {
							writeSent(c, "!re", "=.id="+flds[".id"], "=name="+name, "=rate-limit="+flds["rate-limit"])
						}
					} else {
						for name, flds := range f.profiles {
							writeSent(c, "!re", "=.id="+flds[".id"], "=name="+name, "=rate-limit="+flds["rate-limit"])
						}
					}
					writeSent(c, "!done")
				case strings.HasPrefix(cmd, "/ppp/profile/set"):
					setf := parseSetWords(sent)
					id := setf[".id"]
					for name := range f.profiles {
						if f.profiles[name][".id"] == id {
							if v, ok := setf["rate-limit"]; ok {
								f.profiles[name] = map[string]string{".id": id, "rate-limit": v}
							}
						}
					}
					writeSent(c, "!done")
				case strings.HasPrefix(cmd, "/queue/simple/print"):
					if id, ok := q[".id"]; ok && id != "" {
						for name, flds := range f.queues {
							if flds[".id"] == id {
								writeSent(c, "!re", "=.id="+id, "=name="+name,
									"=max-limit="+flds["max-limit"], "=burst-limit="+flds["burst-limit"],
									"=burst-threshold="+flds["burst-threshold"], "=burst-time="+flds["burst-time"],
									"=limit-at="+flds["limit-at"], "=priority="+flds["priority"],
									"=dynamic="+flds["dynamic"])
							}
						}
					} else {
						for name, flds := range f.queues {
							writeSent(c, "!re", "=.id="+flds[".id"], "=name="+name,
								"=max-limit="+flds["max-limit"], "=burst-limit="+flds["burst-limit"],
								"=burst-threshold="+flds["burst-threshold"], "=burst-time="+flds["burst-time"],
								"=limit-at="+flds["limit-at"], "=priority="+flds["priority"],
								"=dynamic="+flds["dynamic"])
						}
					}
					writeSent(c, "!done")
				case strings.HasPrefix(cmd, "/queue/simple/set"):
					setf := parseSetWords(sent)
					id := setf[".id"]
					for _, flds := range f.queues {
						if flds[".id"] == id {
							for _, k := range []string{"max-limit", "burst-limit", "burst-threshold", "burst-time", "limit-at", "priority"} {
								if v, ok := setf[k]; ok {
									flds[k] = v
								}
							}
						}
					}
					writeSent(c, "!done")
				default:
					writeSent(c, "!done")
				}
			}
		}(c)
	}
}

func writeSent(c net.Conn, words ...string) {
	_, _ = c.Write(rosapi.EncodeSentence(words))
}

// parseSetWords menguraikan kata perintah set RouterOS `=key=value`.
func parseSetWords(sent []string) map[string]string {
	out := map[string]string{}
	for _, w := range sent {
		if strings.HasPrefix(w, "=") {
			kv := strings.TrimPrefix(w, "=")
			if i := strings.Index(kv, "="); i > 0 {
				out[kv[:i]] = kv[i+1:]
			}
		}
	}
	return out
}

func (f *fakeRouter) addProfile(t *testing.T, name, rateLimit string) string {
	t.Helper()
	f.profiles[name] = map[string]string{".id": fmt.Sprintf("*%X", len(f.profiles)+1), "rate-limit": rateLimit}
	return f.profiles[name][".id"]
}

func (f *fakeRouter) addQueue(t *testing.T, name string, dynamic bool) string {
	t.Helper()
	id := fmt.Sprintf("*%X", len(f.queues)+1)
	f.queues[name] = map[string]string{
		".id": id, "max-limit": "", "burst-limit": "", "burst-threshold": "",
		"burst-time": "", "limit-at": "", "priority": "",
		"dynamic": map[bool]string{true: "true", false: "false"}[dynamic],
	}
	return id
}

// setupBurst menyiapkan DB, service, router baris, dan paket.
func setupBurst(t *testing.T) (*fakeRouter, *Service, int64, int64) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir + "/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	env := &config.Env{
		EncryptionKey:            make([]byte, 32),
		FeatureBurstCalc:         true,
		FeatureBurstCalcApply:    true,
		BurstCalcRequirePassword: false,
		BurstCalcMaxPresets:      100,
		BurstCalcTargetCacheSec:  10,
		RetryIntervalSec:         1,
		RetryBackoffBaseS:        1,
		CronGraceIsolirDays:      3,
	}
	s := NewService(db, env)
	f := newFakeRouter(t)
	enc, err := support.Encrypt(env.EncryptionKey, "secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	// User admin untuk FK actor_user_id journal (actorID=1).
	hash, _ := support.HashPassword("AdminTest12345")
	if _, err := db.Write.Exec(`INSERT INTO users
		(username,display_name,role,is_active,password_hash,created_at,updated_at)
		VALUES('admin','Admin','admin',1,?,?,?)`, hash, support.NowStr(), support.NowStr()); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	res, err := db.Write.Exec(`INSERT INTO routers
		(name,host,api_port,api_username,api_password_encrypted,use_tls,tls_insecure,tls_cert_fingerprint_sha256,is_active,created_at,updated_at)
		VALUES('Lab','127.0.0.1',?, 'admin',?,0,0,'',1,?,?)`, f.port(), enc, support.NowStr(), support.NowStr())
	if err != nil {
		t.Fatalf("insert router: %v", err)
	}
	routerID, _ := res.LastInsertId()
	res2, err := db.Write.Exec(`INSERT INTO packages
		(code,name,service_type,price_idr,billing_period_months,profile_name,is_active,created_at,updated_at)
		VALUES('P10','Paket 10M','pppoe',150000,1,'Paket 10M',1,?,?)`,
		support.NowStr(), support.NowStr())
	if err != nil {
		t.Fatalf("insert package: %v", err)
	}
	pkgID, _ := res2.LastInsertId()
	return f, s, routerID, pkgID
}

func goldenReq(routerID, pkgID int64, f *fakeRouter, profileID string) BurstApplyRequest {
	in := burst.CalcInput{
		SnippetName:  "paket-5m-10m",
		ServiceType:  "pppoe",
		Upload:       burst.DirectionInput{MaxKbps: 5000, BurstRatioPct: 200},
		Download:     burst.DirectionInput{MaxKbps: 10000, BurstRatioPct: 200},
		ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8,
	}
	res, _ := burst.Calc(in)
	return BurstApplyRequest{
		RouterID:         routerID,
		TargetKind:       "ppp",
		TargetRouterOSID: profileID,
		TargetName:       "Paket 10M",
		PackageID:        pkgID,
		ClientRequestID:  "req-" + profileID,
		ExpectedPrevious: map[string]string{"rate-limit": ""},
		Input:            in,
		ResultID:         res.ResultID,
		ConfirmName:      "Paket 10M",
	}
}

// D13+kontrak apply: apply sukses, read-back kanonik, metadata paket.
func TestBurstApplySucceeds(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	resp, err := s.Burst.Apply(context.Background(), req, 1, "127.0.0.1", "lan")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if resp.Status != "succeeded" {
		t.Fatalf("status: %s (%v)", resp.Status, resp)
	}
	// Nilai router sekarang kanonik contoh emas.
	cur := f.profiles["Paket 10M"]["rate-limit"]
	got, _, err := burst.ParseRateLimitString(cur)
	if err != nil {
		t.Fatalf("parse hasil: %v", err)
	}
	want, _, _ := burst.ParseRateLimitString("5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k")
	if burst.DiffRateFields(want, got) != nil {
		t.Errorf("hasil router tidak kanonik sama: %q", cur)
	}
	// Metadata paket terverifikasi.
	var hash string
	if err := s.DB.Read.QueryRow(`SELECT rate_applied_hash FROM packages WHERE id=?`, pkgID).Scan(&hash); err != nil || hash != req.ResultID {
		t.Errorf("metadata paket tidak terisi: %q %v", hash, err)
	}
	// Journal succeeded.
	var status string
	if err := s.DB.Read.QueryRow(`SELECT status FROM burst_journal WHERE id=?`, resp.JournalID).Scan(&status); err != nil || status != "succeeded" {
		t.Errorf("journal status: %s %v", status, err)
	}
}

// Idempotensi klik ganda: client_request_id sama + payload sama = journal sama.
func TestBurstApplyIdempotent(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	r1, err1 := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	r2, err2 := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	if err1 != nil || err2 != nil {
		t.Fatalf("apply: %v %v", err1, err2)
	}
	if r1.JournalID != r2.JournalID {
		t.Errorf("klik ganda harus journal sama: %d vs %d", r1.JournalID, r2.JournalID)
	}
}

// client_request_id sama payload beda ditolak 409.
func TestBurstApplyCRIDConflict(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	if _, err := s.Burst.Apply(context.Background(), req, 1, "", "lan"); err != nil {
		t.Fatalf("apply 1: %v", err)
	}
	req.Input.Upload.MaxKbps = 5001
	res2, _ := burst.Calc(req.Input)
	req.ResultID = res2.ResultID
	_, err := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	var konflik *BurstConflict
	if err == nil || !asBurstConflict(err, &konflik) {
		t.Fatalf("harus konflik 409, dapat %v", err)
	}
}

// D15: modal baca rate-limit kosong, orang lain mengisi sebelum apply -> 409,
// nilai orang lain tidak tertimpa.
func TestBurstApplyConflictPreviousChanged(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	// "Orang lain" mengisi profil sebelum apply.
	f.profiles["Paket 10M"]["rate-limit"] = "2M/4M 4M/8M 1500k/3000k 4/4 8 1000k/2000k"
	_, err := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	var konflik *BurstConflict
	if err == nil || !asBurstConflict(err, &konflik) {
		t.Fatalf("harus konflik 409, dapat %v", err)
	}
	if got := f.profiles["Paket 10M"]["rate-limit"]; !strings.HasPrefix(got, "2M/4M") {
		t.Errorf("nilai orang lain tertimpa: %q", got)
	}
	// Dengan expected yang cocok nilai baru itu, apply jalan.
	req.ExpectedPrevious = map[string]string{"rate-limit": "2M/4M 4M/8M 1500k/3000k 4/4 8 1000k/2000k"}
	req.ClientRequestID = "req-2"
	if _, err := s.Burst.Apply(context.Background(), req, 1, "", "lan"); err != nil {
		t.Fatalf("apply dengan expected baru: %v", err)
	}
}

// D16: restore mengembalikan profil kosong dan read-back kosong terverifikasi.
func TestBurstRestoreEmpty(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	resp, err := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	rest, err := s.Burst.Restore(context.Background(), resp.JournalID, "rest-1", "Paket 10M", 1, "", "lan")
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if rest.Status != "succeeded" {
		t.Fatalf("restore status: %s", rest.Status)
	}
	if got := f.profiles["Paket 10M"]["rate-limit"]; got != "" {
		t.Errorf("restore harus mengembalikan kosong, dapat %q", got)
	}
	// Restore kedua ke journal yang sama ditolak: nilai router sudah beda.
	if _, err := s.Burst.Restore(context.Background(), resp.JournalID, "rest-2", "Paket 10M", 1, "", "lan"); err == nil {
		t.Errorf("restore ulang harus ditolak karena nilai saat ini bukan hasil apply")
	}
}

// Queue dinamis ditolak; queue existing 6 field di-set kanonik (D17).
func TestBurstQueueApply(t *testing.T) {
	f, s, routerID, _ := setupBurst(t)
	dynID := f.addQueue(t, "sesi-dinamis", true)
	req := goldenReq(routerID, 0, f, dynID)
	req.TargetKind = "queue"
	req.TargetName = "sesi-dinamis"
	req.ConfirmName = "sesi-dinamis"
	req.ExpectedPrevious = nil
	_, err := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	if err == nil {
		t.Fatalf("queue dinamis harus ditolak")
	}
	// Queue existing.
	qid := f.addQueue(t, "budi-queue", false)
	req2 := goldenReq(routerID, 0, f, qid)
	req2.TargetKind = "queue"
	req2.TargetName = "budi-queue"
	req2.ConfirmName = "budi-queue"
	req2.TargetRouterOSID = qid
	req2.ExpectedPrevious = nil
	resp, err := s.Burst.Apply(context.Background(), req2, 1, "", "lan")
	if err != nil {
		t.Fatalf("apply queue: %v", err)
	}
	if resp.Status != "succeeded" {
		t.Fatalf("queue status: %s", resp.Status)
	}
	q := f.queues["budi-queue"]
	if q["max-limit"] != "5M/10M" || q["burst-limit"] != "10M/20M" ||
		q["burst-threshold"] != "3750k/7500k" || q["burst-time"] != "8s/8s" ||
		q["limit-at"] != "2500k/5000k" || q["priority"] != "8" {
		t.Errorf("6 field queue salah: %+v", q)
	}
}

// ResultID beda dari hitung ulang server ditolak.
func TestBurstApplyResultIDMismatch(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	profileID := f.addProfile(t, "Paket 10M", "")
	req := goldenReq(routerID, pkgID, f, profileID)
	req.ResultID = "deadbeef"
	_, err := s.Burst.Apply(context.Background(), req, 1, "", "lan")
	if err == nil {
		t.Fatal("result_id mismatch harus ditolak")
	}
}

// Preset: 4 builtin ada (Lampiran C), nama unik case-insensitive.
func TestBurstPresets(t *testing.T) {
	_, s, _, _ := setupBurst(t)
	ctx := context.Background()
	presets, err := s.Burst.ListPresets(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(presets) < 4 {
		t.Fatalf("builtin kurang: %d", len(presets))
	}
	in := burst.CalcInput{SnippetName: "PAKET-5M-10M", ServiceType: "any",
		Upload:       burst.DirectionInput{MaxKbps: 5000, BurstRatioPct: 200},
		Download:     burst.DirectionInput{MaxKbps: 10000, BurstRatioPct: 200},
		ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8}
	if _, err := s.Burst.SaveUserPreset(ctx, in, 0, ""); err == nil {
		t.Errorf("nama sama case-insensitive harus ditolak")
	}
	in.SnippetName = "paket-kustom"
	id, err := s.Burst.SaveUserPreset(ctx, in, 0, "")
	if err != nil {
		t.Fatalf("save preset: %v", err)
	}
	// Builtin tidak bisa dihapus.
	var builtinID int64
	_ = s.DB.Read.QueryRow(`SELECT id FROM burst_presets WHERE is_builtin=1 LIMIT 1`).Scan(&builtinID)
	if err := s.Burst.DeleteUserPreset(ctx, builtinID, 0, ""); err == nil {
		t.Errorf("hapus builtin harus ditolak")
	}
	if err := s.Burst.DeleteUserPreset(ctx, id, 0, ""); err != nil {
		t.Errorf("hapus preset pengguna gagal: %v", err)
	}
}

// SavePackageRate menulis kolom paket, tidak mengubah router (§4.9).
func TestBurstSavePackageRate(t *testing.T) {
	_, s, routerID, pkgID := setupBurst(t)
	in := burst.CalcInput{SnippetName: "paket-5m-10m", ServiceType: "pppoe",
		Upload:       burst.DirectionInput{MaxKbps: 5000, BurstRatioPct: 200},
		Download:     burst.DirectionInput{MaxKbps: 10000, BurstRatioPct: 200},
		ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8}
	res, _ := burst.Calc(in)
	if _, err := s.Burst.SavePackageRate(context.Background(), pkgID, in, res.ResultID, 1, ""); err != nil {
		t.Fatalf("save: %v", err)
	}
	var rl string
	if err := s.DB.Read.QueryRow(`SELECT rate_limit FROM packages WHERE id=?`, pkgID).Scan(&rl); err != nil || rl != res.RateLimit {
		t.Errorf("rate paket tidak tersimpan: %q %v", rl, err)
	}
	// result_id salah ditolak.
	in2 := in
	in2.Upload.MaxKbps = 5001
	if _, err := s.Burst.SavePackageRate(context.Background(), pkgID, in2, res.ResultID, 1, ""); err == nil {
		t.Errorf("result_id beda harus ditolak")
	}
	_ = routerID
}

// Cek drift: sinkron, beda, target tidak ditemukan (badge, tidak memperbaiki).
func TestBurstDrift(t *testing.T) {
	f, s, routerID, pkgID := setupBurst(t)
	ctx := context.Background()
	f.addProfile(t, "Paket 10M", "5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k")
	if _, err := s.DB.Write.Exec(`UPDATE packages SET rate_limit='5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k' WHERE id=?`, pkgID); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	d, err := s.Burst.CheckDrift(ctx, pkgID, routerID)
	if err != nil || d.Status != "sinkron" {
		t.Fatalf("drift sinkron: %+v %v", d, err)
	}
	if _, err := s.DB.Write.Exec(`UPDATE packages SET rate_limit='10M/20M 20M/40M 7500k/15000k 8/8 8 5000k/10000k' WHERE id=?`, pkgID); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	d, err = s.Burst.CheckDrift(ctx, pkgID, routerID)
	if err != nil || d.Status != "beda" || len(d.Diff) == 0 {
		t.Fatalf("drift beda: %+v %v", d, err)
	}
	// Target tidak ditemukan.
	if _, err := s.DB.Write.Exec(`UPDATE packages SET profile_name='Tidak Ada' WHERE id=?`, pkgID); err != nil {
		t.Fatalf("set profile: %v", err)
	}
	d, err = s.Burst.CheckDrift(ctx, pkgID, routerID)
	if err != nil || d.Status != "target_tidak_ditemukan" {
		t.Fatalf("drift target hilang: %+v %v", d, err)
	}
}

func asBurstConflict(err error, target **BurstConflict) bool {
	if e, ok := err.(*BurstConflict); ok {
		*target = e
		return true
	}
	return false
}

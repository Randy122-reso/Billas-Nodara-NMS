package domain

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/burst"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Aksi audit Modul 9 (Lampiran A.3, daftar tertutup).
const (
	ActBurstPresetCreated = "burst.preset_created"
	ActBurstPresetUpdated = "burst.preset_updated"
	ActBurstPresetDeleted = "burst.preset_deleted"
	ActBurstPackageSaved  = "burst.package_rate_saved"
	ActBurstApplySucc     = "burst.apply_succeeded"
	ActBurstApplyFailed   = "burst.apply_failed"
	ActBurstApplyConflict = "burst.apply_conflict"
	ActBurstRestored      = "burst.restored"
	ActBurstDriftChecked  = "burst.drift_checked"
)

// Error terkontrak §14.11: kode status ditentukan tipe error.
type BurstConflict struct {
	Alasan string
	Diff   []burst.DiffEntry
}

func (e *BurstConflict) Error() string { return e.Alasan }

type BurstUnreachable struct{ Alasan string }

func (e *BurstUnreachable) Error() string { return e.Alasan }

type BurstUnverified struct {
	Alasan  string
	Timeout bool // true = 504, false = 502
}

func (e *BurstUnverified) Error() string { return e.Alasan }

// BurstService Modul 9: preset, simpan paket, apply, restore, drift, journal.
type BurstService struct{ Core }

// CheckPassword verifikasi ulang password user (step-up BurstCalc §4.9).
// Hanya membandingkan bcrypt tanpa membuat session.
func (s *BurstService) CheckPassword(username, password string) bool {
	var hash string
	err := s.DB.Read.QueryRow(`SELECT password_hash FROM users WHERE username=? AND is_active=1`,
		username).Scan(&hash)
	if err != nil {
		return false
	}
	return support.CheckPassword(hash, password)
}

// --- state proses: cache target dan mutex per router (satu proses app) ---

type burstTargetCacheEntry struct {
	at   time.Time
	rows []map[string]string
}

var (
	burstTargetCacheMu sync.Mutex
	burstTargetCache   = map[string]burstTargetCacheEntry{}

	burstRouterMu    sync.Mutex
	burstRouterLocks = map[int64]chan struct{}{}
)

// lockRouter mengambil mutex per router_id; menunggu maksimal 5 detik
// (§12.9 langkah 3: apply kedua menunggu atau ditolak 409).
func lockRouter(routerID int64, wait time.Duration) (func(), bool) {
	burstRouterMu.Lock()
	ch, ok := burstRouterLocks[routerID]
	if !ok {
		ch = make(chan struct{}, 1)
		burstRouterLocks[routerID] = ch
	}
	burstRouterMu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, true
	case <-time.After(wait):
		return nil, false
	}
}

func burstPayloadHash(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// --- Preset ---

// builtinPresets 4 baris bawaan (Lampiran C: preset builtin 4 baris).
func builtinPresets() []burst.CalcInput {
	mk := func(name string, up, down int) burst.CalcInput {
		return burst.CalcInput{
			SnippetName:  "paket-" + strings.ToLower(strings.ReplaceAll(name, "M/", "m-")),
			ServiceType:  "any",
			Upload:       burst.DirectionInput{MaxKbps: up, BurstRatioPct: 200},
			Download:     burst.DirectionInput{MaxKbps: down, BurstRatioPct: 200},
			ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8,
		}
	}
	return []burst.CalcInput{
		mk("5M/10M", 5000, 10000),
		mk("10M/20M", 10000, 20000),
		mk("15M/30M", 15000, 30000),
		mk("25M/50M", 25000, 50000),
	}
}

// EnsureBuiltins menanam preset bawaan idempotent (nama case-insensitive).
func (s *BurstService) EnsureBuiltins(ctx context.Context) error {
	for _, in := range builtinPresets() {
		var id int64
		err := s.DB.Read.QueryRowContext(ctx,
			`SELECT id FROM burst_presets WHERE lower(name)=lower(?) AND is_builtin=1`, in.SnippetName).Scan(&id)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		now := support.NowStr()
		_, err = s.DB.Write.ExecContext(ctx, `INSERT INTO burst_presets
			(name,service_type,upload_max_kbps,download_max_kbps,upload_burst_ratio_pct,
			 download_burst_ratio_pct,threshold_pct,limit_at_pct,burst_time_sec,priority,
			 is_builtin,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,1,?,?)`,
			in.SnippetName, in.ServiceType, in.Upload.MaxKbps, in.Download.MaxKbps,
			in.Upload.BurstRatioPct, in.Download.BurstRatioPct,
			in.ThresholdPct, in.LimitAtPct, in.BurstTimeSec, in.Priority, now, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func presetRowScan(row interface{ Scan(...any) error }) (Preset, error) {
	var p Preset
	var svc string
	var up, down, upB, downB, thr, la, bt, pri int64
	var builtin int
	err := row.Scan(&p.ID, &p.Name, &svc, &up, &down, &upB, &downB, &thr, &la, &bt, &pri, &builtin)
	if err != nil {
		return p, err
	}
	p.ServiceType = svc
	p.IsBuiltin = builtin == 1
	p.Input = burst.CalcInput{
		SnippetName: p.Name, ServiceType: svc,
		Upload:       burst.DirectionInput{MaxKbps: int(up), BurstRatioPct: int(upB)},
		Download:     burst.DirectionInput{MaxKbps: int(down), BurstRatioPct: int(downB)},
		ThresholdPct: int(thr), LimitAtPct: int(la), BurstTimeSec: int(bt), Priority: int(pri),
	}
	return p, nil
}

// ListPresets builtin lalu pengguna (aturan tampil §4.9).
func (s *BurstService) ListPresets(ctx context.Context) ([]Preset, error) {
	if err := s.EnsureBuiltins(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id,name,service_type,upload_max_kbps,
		download_max_kbps,upload_burst_ratio_pct,download_burst_ratio_pct,threshold_pct,
		limit_at_pct,burst_time_sec,priority,is_builtin FROM burst_presets
		ORDER BY is_builtin DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Preset
	for rows.Next() {
		p, err := presetRowScan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveUserPreset menyimpan preset pengguna: nama unik case-insensitive,
// maksimum BURSTCALC_MAX_USER_PRESETS baris pengguna (§4.9).
func (s *BurstService) SaveUserPreset(ctx context.Context, in burst.CalcInput, actorID int64, ip string) (int64, error) {
	if _, err := burst.Calc(in); err != nil {
		return 0, &ErrDitolak{Alasan: err.Error()}
	}
	var n int64
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM burst_presets WHERE is_builtin=0`).Scan(&n); err != nil {
		return 0, err
	}
	if int(n) >= s.Env.BurstCalcMaxPresets {
		return 0, &ErrDitolak{Alasan: fmt.Sprintf("preset pengguna penuh (maks %d)", s.Env.BurstCalcMaxPresets)}
	}
	var exist int64
	err := s.DB.Read.QueryRowContext(ctx,
		`SELECT id FROM burst_presets WHERE lower(name)=lower(?)`, in.SnippetName).Scan(&exist)
	if err == nil {
		return 0, &ErrDitolak{Alasan: "nama preset sudah dipakai"}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	now := support.NowStr()
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO burst_presets
		(name,service_type,upload_max_kbps,download_max_kbps,upload_burst_ratio_pct,
		 download_burst_ratio_pct,threshold_pct,limit_at_pct,burst_time_sec,priority,
		 is_builtin,created_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,0,?,?,?)`,
		in.SnippetName, in.ServiceType, in.Upload.MaxKbps, in.Download.MaxKbps,
		in.Upload.BurstRatioPct, in.Download.BurstRatioPct,
		in.ThresholdPct, in.LimitAtPct, in.BurstTimeSec, in.Priority,
		nullID(actorID), now, now)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstPresetCreated, "burst_preset", id, in.SnippetName, ip)
	return id, nil
}

// DeleteUserPreset hapus preset pengguna; builtin ditolak (Bab 13).
func (s *BurstService) DeleteUserPreset(ctx context.Context, id int64, actorID int64, ip string) error {
	var builtin int
	var name string
	err := s.DB.Read.QueryRowContext(ctx,
		`SELECT is_builtin, name FROM burst_presets WHERE id=?`, id).Scan(&builtin, &name)
	if err != nil {
		return &ErrDitolak{Alasan: "preset tidak ditemukan"}
	}
	if builtin == 1 {
		return &ErrDitolak{Alasan: "preset bawaan tidak boleh dihapus"}
	}
	if _, err := s.DB.Write.ExecContext(ctx, `DELETE FROM burst_presets WHERE id=?`, id); err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstPresetDeleted, "burst_preset", id, name, ip)
}

// --- Simpan rate ke paket ---

// SavePackageRate menulis kolom numerik rate + snapshot packages.rate_limit
// dalam 1 transaksi, audit burst.package_rate_saved (Lampiran A.3).
// Simpan ke paket tidak mengubah router (§4.9).
func (s *BurstService) SavePackageRate(ctx context.Context, packageID int64, in burst.CalcInput, resultID string, actorID int64, ip string) (*burst.CalcResult, error) {
	res, err := burst.Calc(in)
	if err != nil {
		return nil, &ErrDitolak{Alasan: err.Error()}
	}
	if res.ResultID != resultID {
		return nil, &ErrDitolak{Alasan: "result_id tidak cocok dengan hitung ulang server"}
	}
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res2, err := tx.ExecContext(ctx,
		`UPDATE packages SET rate_limit=?, updated_at=? WHERE id=?`,
		res.RateLimit, support.NowStr(), packageID)
	if err != nil {
		return nil, err
	}
	if n, _ := res2.RowsAffected(); n == 0 {
		return nil, &ErrDitolak{Alasan: "paket tidak ditemukan"}
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActBurstPackageSaved, "package", packageID,
		fmt.Sprintf(`{"rate_limit":%q,"result_id":%q}`, res.RateLimit, res.ResultID), ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &res, nil
}

// DriftResult hasil cek drift paket (§4.9: hanya badge, tidak memperbaiki).
type DriftResult struct {
	Status string            `json:"status"` // sinkron|beda|target_tidak_ditemukan|router_tidak_terjangkau
	Diff   []burst.DiffEntry `json:"diff,omitempty"`
}

// CheckDrift membaca target bernama packages.profile_name di router terpilih
// dan membandingkan kanonik dengan packages.rate_limit.
func (s *BurstService) CheckDrift(ctx context.Context, packageID, routerID int64) (*DriftResult, error) {
	var profileName, rateLimit, svc string
	err := s.DB.Read.QueryRowContext(ctx,
		`SELECT profile_name, rate_limit, service_type FROM packages WHERE id=?`, packageID).
		Scan(&profileName, &rateLimit, &svc)
	if err != nil {
		return nil, &ErrDitolak{Alasan: "paket tidak ditemukan"}
	}
	if profileName == "" {
		return nil, &ErrDitolak{Alasan: "paket belum punya profile_name"}
	}
	kind := "ppp"
	switch svc {
	case "hotspot":
		kind = "hotspot"
	case "queue":
		kind = "queue"
	}
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	rows, err := s.S.Mikrotik.BurstList(ctx, *r, kind)
	if err != nil {
		return &DriftResult{Status: "router_tidak_terjangkau"}, nil
	}
	var target map[string]string
	for _, row := range rows {
		if row["name"] == profileName {
			target = row
			break
		}
	}
	if target == nil {
		return &DriftResult{Status: "target_tidak_ditemukan"}, nil
	}
	want, _, perr := burst.ParseRateLimitString(rateLimit)
	if perr != nil {
		return nil, &ErrDitolak{Alasan: "rate_limit paket tidak bisa diparse: " + perr.Error()}
	}
	var diff []burst.DiffEntry
	if kind == "queue" {
		q, _, qerr := burst.ParseQueueFields(target["max-limit"], target["burst-limit"],
			target["burst-threshold"], target["burst-time"], target["limit-at"], target["priority"])
		if qerr != nil {
			return &DriftResult{Status: "beda"}, nil
		}
		// Bandingkan 6 field paket (rate-limit disimpan 6 bagian normatif).
		wq, _, werr := burst.ParseQueueFields(rateLimitSix(rateLimit, "max-limit"), rateLimitSix(rateLimit, "burst-limit"),
			rateLimitSix(rateLimit, "burst-threshold"), rateLimitSix(rateLimit, "burst-time"),
			rateLimitSix(rateLimit, "limit-at"), rateLimitSix(rateLimit, "priority"))
		if werr != nil {
			return nil, &ErrDitolak{Alasan: "rate_limit paket bukan bentuk queue 6 field"}
		}
		diff = burst.DiffQueueFields(wq, q)
	} else {
		cur, _, cerr := burst.ParseRateLimitString(target["rate-limit"])
		if cerr != nil {
			return &DriftResult{Status: "beda"}, nil
		}
		diff = burst.DiffRateFields(want, cur)
	}
	status := "sinkron"
	if len(diff) > 0 {
		status = "beda"
	}
	_ = s.S.Audit.Write(ctx, nil, "admin", 0, ActBurstDriftChecked, "package", packageID,
		fmt.Sprintf(`{"status":%q}`, status), "")
	return &DriftResult{Status: status, Diff: diff}, nil
}

// rateLimitSix mengambil bagian ke-i dari string 6-bagian queue paket.
func rateLimitSix(s, field string) string {
	parts := strings.Fields(s)
	idx := map[string]int{"max-limit": 0, "burst-limit": 1, "burst-threshold": 2,
		"burst-time": 3, "priority": 4, "limit-at": 5}
	i := idx[field]
	if i < len(parts) {
		return parts[i]
	}
	return ""
}

// --- Target ---

// ListTargets daftar target RouterOS per router dan jenis, cache 10 detik
// (BURSTCALC_TARGET_CACHE_SECONDS). Modal apply selalu baca ulang.
func (s *BurstService) ListTargets(ctx context.Context, routerID int64, kind string) ([]map[string]string, error) {
	if kind != "ppp" && kind != "hotspot" && kind != "queue" {
		return nil, &ErrDitolak{Alasan: "jenis target harus ppp, hotspot, atau queue"}
	}
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%d:%s", routerID, kind)
	ttl := time.Duration(s.Env.BurstCalcTargetCacheSec) * time.Second
	burstTargetCacheMu.Lock()
	ent, ok := burstTargetCache[key]
	if ok && ttl > 0 && time.Since(ent.at) < ttl {
		burstTargetCacheMu.Unlock()
		return ent.rows, nil
	}
	burstTargetCacheMu.Unlock()

	rows, err := s.S.Mikrotik.BurstList(ctx, *r, kind)
	if err != nil {
		return nil, &BurstUnreachable{Alasan: "router tidak terjangkau: " + err.Error()}
	}
	burstTargetCacheMu.Lock()
	burstTargetCache[key] = burstTargetCacheEntry{at: time.Now(), rows: rows}
	burstTargetCacheMu.Unlock()
	return rows, nil
}

// --- Apply ---

// BurstApplyRequest kontrak Lampiran A: POST /admin/burst/apply.
type BurstApplyRequest struct {
	RouterID         int64             `json:"router_id"`
	TargetKind       string            `json:"target_kind"` // ppp|hotspot|queue
	TargetRouterOSID string            `json:"target_routeros_id"`
	TargetName       string            `json:"target_name"`
	PackageID        int64             `json:"package_id"`
	ClientRequestID  string            `json:"client_request_id"`
	ExpectedPrevious map[string]string `json:"expected_previous_fields"`
	Input            burst.CalcInput   `json:"input"`
	ResultID         string            `json:"result_id"`
	ConfirmName      string            `json:"confirm_target_name"`
	AdminPassword    string            `json:"admin_password"`
}

// BurstApplyResponse Lampiran A: journal_id, status, diff, readback_fields.
type BurstApplyResponse struct {
	JournalID      int64             `json:"journal_id"`
	Status         string            `json:"status"`
	Diff           []burst.DiffEntry `json:"diff"`
	ReadbackFields map[string]string `json:"readback_fields"`
}

// journal mengambil 1 baris journal penuh.
type burstJournalRow struct {
	ID               int64
	Kind, Status     string
	ClientRequestID  string
	PayloadHash      string
	ResultID         string
	InputJSON        string
	ResultJSON       string
	PackageID        sql.NullInt64
	RouterID         sql.NullInt64
	TargetKind       sql.NullString
	TargetRouterOSID string
	TargetName       string
	PreviousFields   sql.NullString
	AppliedFields    sql.NullString
	PreviousRaw      sql.NullString
	ReadbackRaw      sql.NullString
	RestoreOf        sql.NullInt64
	ErrorMsg         string
}

const burstJournalCols = `id,kind,status,client_request_id,payload_hash,result_id,input_json,
	result_json,package_id,router_id,target_kind,target_routeros_id,target_name,
	previous_fields_json,applied_fields_json,previous_raw_json,readback_raw_json,
	restore_of_id,error_message`

func scanJournal(row interface{ Scan(...any) error }) (*burstJournalRow, error) {
	var j burstJournalRow
	err := row.Scan(&j.ID, &j.Kind, &j.Status, &j.ClientRequestID, &j.PayloadHash, &j.ResultID,
		&j.InputJSON, &j.ResultJSON, &j.PackageID, &j.RouterID, &j.TargetKind, &j.TargetRouterOSID,
		&j.TargetName, &j.PreviousFields, &j.AppliedFields, &j.PreviousRaw, &j.ReadbackRaw,
		&j.RestoreOf, &j.ErrorMsg)
	return &j, err
}

// Apply kontrak §12.9 langkah 1-8 dan alur 7 langkah Bab 6. Semua langkah
// di dalam domain agar CLI dan UI memakai pagar yang sama.
func (s *BurstService) Apply(ctx context.Context, req BurstApplyRequest, actorID int64, ip, ingress string) (*BurstApplyResponse, error) {
	// 1. Flag.
	if !s.Env.FeatureBurstCalc {
		return nil, &ErrDitolak{Alasan: "Modul BurstCalc OFF"}
	}
	if !s.Env.FeatureBurstCalcApply {
		return nil, &ErrDitolak{Alasan: "apply BurstCalc OFF (FEATURE_BURSTCALC_APPLY=false)"}
	}
	// 2. Hitung ulang dan cocokkan ResultID.
	res, err := burst.Calc(req.Input)
	if err != nil {
		return nil, &ErrDitolak{Alasan: err.Error()}
	}
	if res.ResultID != req.ResultID {
		return nil, &ErrDitolak{Alasan: "result_id tidak cocok dengan hitung ulang server"}
	}
	if req.TargetKind != "ppp" && req.TargetKind != "hotspot" && req.TargetKind != "queue" {
		return nil, &ErrDitolak{Alasan: "target_kind harus ppp, hotspot, atau queue"}
	}
	// Ketikan nama target wajib persis (step-up, §4.9).
	if req.TargetName == "" || req.TargetName != req.ConfirmName {
		return nil, &ErrDitolak{Alasan: "konfirmasi nama target tidak persis sama"}
	}
	payloadHash := burstPayloadHash(map[string]any{
		"router_id": req.RouterID, "target_kind": req.TargetKind,
		"target_routeros_id": req.TargetRouterOSID, "target_name": req.TargetName,
		"package_id": req.PackageID, "input": req.Input, "result_id": req.ResultID,
	})

	// 3. Mutex per router (tunggu maks 5 detik lalu 409).
	unlock, ok := lockRouter(req.RouterID, 5*time.Second)
	if !ok {
		return nil, &BurstConflict{Alasan: "apply lain sedang jalan ke router yang sama"}
	}
	defer unlock()

	// 4. Idempotensi client_request_id.
	if req.ClientRequestID == "" {
		return nil, &ErrDitolak{Alasan: "client_request_id wajib (dibuat server saat form dirender)"}
	}
	if old, err := scanJournal(s.DB.Read.QueryRowContext(ctx,
		`SELECT `+burstJournalCols+` FROM burst_journal WHERE client_request_id=?`, req.ClientRequestID)); err == nil {
		if old.PayloadHash == payloadHash {
			// Klik ganda payload sama: kembalikan hasil run yang sama.
			resp := &BurstApplyResponse{JournalID: old.ID, Status: old.Status}
			var diff []burst.DiffEntry
			if old.AppliedFields.Valid && old.PreviousFields.Valid {
				diff = diffBetween(old.TargetKind.String, old.PreviousFields.String, old.AppliedFields.String)
			}
			resp.Diff = diff
			return resp, nil
		}
		return nil, &BurstConflict{Alasan: "client_request_id sudah dipakai dengan payload berbeda"}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// 5. Baca target segar, cocokkan .id + nama, tolak queue dinamis.
	r, err := s.S.Routers.Get(ctx, req.RouterID)
	if err != nil {
		return nil, err
	}
	if err := s.S.Mikrotik.CheckBurstTLS(ctx, req.RouterID); err != nil {
		return nil, &ErrDitolak{Alasan: err.Error()}
	}
	rows, err := s.S.Mikrotik.BurstList(ctx, *r, req.TargetKind)
	if err != nil {
		return nil, &BurstUnreachable{Alasan: "router tidak terjangkau sebelum set: " + err.Error()}
	}
	var target map[string]string
	for _, row := range rows {
		if row[".id"] == req.TargetRouterOSID && row["name"] == req.TargetName {
			target = row
			break
		}
	}
	if target == nil {
		return nil, &ErrDitolak{Alasan: "target tidak ditemukan di router (baca ulang saat apply)"}
	}
	if req.TargetKind == "queue" {
		dyn, _ := burstBool(target["dynamic"])
		if dyn {
			return nil, &ErrDitolak{Alasan: "queue dinamis tidak bisa di-apply"}
		}
	}

	// Nilai saat ini kanonik + diff tujuan.
	prevCanonical := canonicalFromRaw(req.TargetKind, target)
	if len(req.ExpectedPrevious) > 0 {
		if !expectedMatches(req.TargetKind, req.ExpectedPrevious, prevCanonical) {
			diff := diffBetween(req.TargetKind, canonicalJSON(prevCanonical), canonicalJSON(fieldsFromResult(req.TargetKind, res)))
			_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplyConflict, "burst_journal", 0,
				fmt.Sprintf(`{"router_id":%d,"target":%q}`, req.RouterID, req.TargetName), ip)
			return nil, &BurstConflict{Alasan: "nilai router sudah berubah sejak modal dibaca", Diff: diff}
		}
	}
	newFields := fieldsFromResult(req.TargetKind, res)
	diff := diffBetween(req.TargetKind, canonicalJSON(prevCanonical), canonicalJSON(newFields))

	// 6. Journal running.
	now := support.NowStr()
	jres, err := s.DB.Write.ExecContext(ctx, `INSERT INTO burst_journal
		(kind,status,client_request_id,payload_hash,result_id,input_json,result_json,
		 package_id,router_id,target_kind,target_routeros_id,target_name,
		 previous_fields_json,applied_fields_json,previous_raw_json,
		 actor_user_id,ip_address,ingress,created_at)
		VALUES('apply','running',?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		req.ClientRequestID, payloadHash, res.ResultID, mustJSON(req.Input), mustJSON(res),
		nullID(req.PackageID), nullID(req.RouterID), req.TargetKind, req.TargetRouterOSID, req.TargetName,
		mustJSON(prevCanonical), mustJSON(newFields), mustJSON(target),
		nullID(actorID), ip, ingress, now)
	if err != nil {
		return nil, err
	}
	jid, _ := jres.LastInsertId()
	setStatus := func(status, errMsg string) {
		_, _ = s.DB.Write.ExecContext(ctx,
			`UPDATE burst_journal SET status=?, error_message=?, finished_at=? WHERE id=?`,
			status, errMsg, support.NowStr(), jid)
	}
	saveReadback := func(raw map[string]string) {
		_, _ = s.DB.Write.ExecContext(ctx,
			`UPDATE burst_journal SET readback_raw_json=? WHERE id=?`, mustJSON(raw), jid)
	}

	// 7. Set field yang diizinkan.
	var setFields map[string]string
	if req.TargetKind == "queue" {
		setFields = burst.QueueSetFields(res)
	} else {
		setFields = burst.ProfileSetFields(res)
	}
	if err := s.S.Mikrotik.BurstSet(ctx, *r, req.TargetKind, req.TargetRouterOSID, setFields); err != nil {
		setStatus("failed", err.Error())
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplyFailed, "burst_journal", jid,
			fmt.Sprintf(`{"tahap":"set","router_id":%d}`, req.RouterID), ip)
		return nil, &BurstUnreachable{Alasan: "set gagal: " + err.Error()}
	}

	// 8. Read-back kanonik.
	readback, err := s.S.Mikrotik.BurstRead(ctx, *r, req.TargetKind, req.TargetRouterOSID)
	if err != nil {
		setStatus("unverified", err.Error())
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplyFailed, "burst_journal", jid,
			fmt.Sprintf(`{"tahap":"readback","router_id":%d}`, req.RouterID), ip)
		return nil, &BurstUnverified{Alasan: "timeout sesudah set, nilai belum terverifikasi", Timeout: true}
	}
	curCanonical := canonicalFromRaw(req.TargetKind, readback)
	wantCanonical := fieldsFromResult(req.TargetKind, res)
	resp := &BurstApplyResponse{JournalID: jid, Diff: diff, ReadbackFields: readback}
	if canonicalEqual(req.TargetKind, wantCanonical, curCanonical) {
		setStatus("succeeded", "")
		saveReadback(readback)
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplySucc, "burst_journal", jid,
			fmt.Sprintf(`{"router_id":%d,"target":%q}`, req.RouterID, req.TargetName), ip)
		if req.PackageID > 0 {
			_, _ = s.DB.Write.ExecContext(ctx, `UPDATE packages SET
				rate_applied_router_id=?, rate_applied_target_kind=?, rate_applied_target_name=?,
				rate_applied_hash=?, rate_applied_at=?, updated_at=? WHERE id=?`,
				req.RouterID, req.TargetKind, req.TargetName, res.ResultID, support.NowStr(), support.NowStr(), req.PackageID)
		}
		resp.Status = "succeeded"
		return resp, nil
	}
	setStatus("unverified", "read-back tidak cocok kanonik")
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplyFailed, "burst_journal", jid,
		fmt.Sprintf(`{"tahap":"readback_mismatch","router_id":%d}`, req.RouterID), ip)
	resp.Status = "unverified"
	return resp, &BurstUnverified{Alasan: "read-back tidak cocok kanonik, periksa nilai mentah di journal"}
}

// Restore kontrak §12.9 langkah 8 dan D15/D16: hanya jika nilai router saat
// ini masih sama kanonik dengan applied_fields journal; membuat journal baru
// yang menunjuk journal asal.
func (s *BurstService) Restore(ctx context.Context, journalID int64, clientRequestID, confirmName string, actorID int64, ip, ingress string) (*BurstApplyResponse, error) {
	if !s.Env.FeatureBurstCalc {
		return nil, &ErrDitolak{Alasan: "Modul BurstCalc OFF"}
	}
	if !s.Env.FeatureBurstCalcApply {
		return nil, &ErrDitolak{Alasan: "apply BurstCalc OFF (FEATURE_BURSTCALC_APPLY=false)"}
	}
	origin, err := scanJournal(s.DB.Read.QueryRowContext(ctx,
		`SELECT `+burstJournalCols+` FROM burst_journal WHERE id=?`, journalID))
	if err != nil {
		return nil, &ErrDitolak{Alasan: "journal tidak ditemukan"}
	}
	if origin.Kind != "apply" && origin.Kind != "restore" {
		return nil, &ErrDitolak{Alasan: "journal bukan hasil apply"}
	}
	if origin.Status != "succeeded" {
		return nil, &ErrDitolak{Alasan: "journal apply belum terverifikasi sukses"}
	}
	if confirmName == "" || confirmName != origin.TargetName {
		return nil, &ErrDitolak{Alasan: "konfirmasi nama target tidak persis sama"}
	}
	routerID := origin.RouterID.Int64
	unlock, ok := lockRouter(routerID, 5*time.Second)
	if !ok {
		return nil, &BurstConflict{Alasan: "operasi lain sedang jalan ke router yang sama"}
	}
	defer unlock()
	if clientRequestID == "" {
		return nil, &ErrDitolak{Alasan: "client_request_id wajib"}
	}
	payloadHash := burstPayloadHash(map[string]any{"restore_of": journalID, "target": origin.TargetName})
	if old, err := scanJournal(s.DB.Read.QueryRowContext(ctx,
		`SELECT `+burstJournalCols+` FROM burst_journal WHERE client_request_id=?`, clientRequestID)); err == nil {
		if old.PayloadHash == payloadHash {
			return &BurstApplyResponse{JournalID: old.ID, Status: old.Status}, nil
		}
		return nil, &BurstConflict{Alasan: "client_request_id sudah dipakai dengan payload berbeda"}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return nil, err
	}
	if err := s.S.Mikrotik.CheckBurstTLS(ctx, routerID); err != nil {
		return nil, &ErrDitolak{Alasan: err.Error()}
	}
	readback, err := s.S.Mikrotik.BurstRead(ctx, *r, origin.TargetKind.String, origin.TargetRouterOSID)
	if err != nil {
		return nil, &BurstUnreachable{Alasan: "router tidak terjangkau sebelum restore: " + err.Error()}
	}
	cur := canonicalFromRaw(origin.TargetKind.String, readback)
	var applied, previous map[string]any
	_ = json.Unmarshal([]byte(origin.AppliedFields.String), &applied)
	_ = json.Unmarshal([]byte(origin.PreviousFields.String), &previous)
	if !canonicalEqualAny(origin.TargetKind.String, applied, cur) {
		diff := diffBetweenAny(origin.TargetKind.String, applied, cur)
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstApplyConflict, "burst_journal", journalID, "", ip)
		return nil, &BurstConflict{Alasan: "nilai router sudah berubah sejak apply, restore ditolak", Diff: diff}
	}
	now := support.NowStr()
	jres, err := s.DB.Write.ExecContext(ctx, `INSERT INTO burst_journal
		(kind,status,client_request_id,payload_hash,result_id,input_json,result_json,
		 package_id,router_id,target_kind,target_routeros_id,target_name,
		 previous_fields_json,applied_fields_json,previous_raw_json,restore_of_id,
		 actor_user_id,ip_address,ingress,created_at)
		VALUES('restore','running',?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		clientRequestID, payloadHash, origin.ResultID, origin.InputJSON, origin.ResultJSON,
		origin.PackageID, nullID(routerID), origin.TargetKind.String, origin.TargetRouterOSID, origin.TargetName,
		origin.AppliedFields.String, origin.PreviousFields.String, origin.ReadbackRaw.String, nullID(journalID),
		nullID(actorID), ip, ingress, now)
	if err != nil {
		return nil, err
	}
	jid, _ := jres.LastInsertId()
	setStatus := func(status, errMsg string) {
		_, _ = s.DB.Write.ExecContext(ctx,
			`UPDATE burst_journal SET status=?, error_message=?, finished_at=? WHERE id=?`,
			status, errMsg, support.NowStr(), jid)
	}
	// Restore mengirim format kanonik nilai lama, bukan string mentah (§12.9).
	var setFields map[string]string
	if origin.TargetKind.String == "queue" {
		var q burst.QueueFields
		b, _ := json.Marshal(previous)
		_ = json.Unmarshal(b, &q)
		setFields = burst.FormatQueueRestoreFields(q)
	} else {
		var f burst.RateFields
		b, _ := json.Marshal(previous)
		_ = json.Unmarshal(b, &f)
		setFields = map[string]string{"rate-limit": burst.FormatProfileFields(f)}
	}
	if err := s.S.Mikrotik.BurstSet(ctx, *r, origin.TargetKind.String, origin.TargetRouterOSID, setFields); err != nil {
		setStatus("failed", err.Error())
		return nil, &BurstUnreachable{Alasan: "restore set gagal: " + err.Error()}
	}
	readback2, err := s.S.Mikrotik.BurstRead(ctx, *r, origin.TargetKind.String, origin.TargetRouterOSID)
	if err != nil {
		setStatus("unverified", err.Error())
		return nil, &BurstUnverified{Alasan: "timeout sesudah restore set, nilai belum terverifikasi", Timeout: true}
	}
	cur2 := canonicalFromRaw(origin.TargetKind.String, readback2)
	resp := &BurstApplyResponse{JournalID: jid, ReadbackFields: readback2}
	if canonicalEqualAny(origin.TargetKind.String, previous, cur2) {
		setStatus("succeeded", "")
		_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActBurstRestored, "burst_journal", jid,
			fmt.Sprintf(`{"restore_of":%d}`, journalID), ip)
		resp.Status = "succeeded"
		return resp, nil
	}
	setStatus("unverified", "read-back restore tidak cocok kanonik")
	resp.Status = "unverified"
	return resp, &BurstUnverified{Alasan: "read-back restore tidak cocok kanonik"}
}

// --- helper kanonik ---

// canonicalFromRaw mengubah baris mentah RouterOS ke objek kanonik map.
func canonicalFromRaw(kind string, row map[string]string) map[string]any {
	if kind == "queue" {
		q, _, err := burst.ParseQueueFields(row["max-limit"], row["burst-limit"],
			row["burst-threshold"], row["burst-time"], row["limit-at"], row["priority"])
		if err != nil {
			return map[string]any{"_error": err.Error()}
		}
		return queueToAny(q)
	}
	f, _, err := burst.ParseRateLimitString(row["rate-limit"])
	if err != nil {
		return map[string]any{"_error": err.Error()}
	}
	return rateToAny(f)
}

func rateToAny(f burst.RateFields) map[string]any {
	return map[string]any{
		"rx_rate": f.RxRate, "tx_rate": f.TxRate,
		"rx_burst": f.RxBurst, "tx_burst": f.TxBurst,
		"rx_threshold": f.RxThreshold, "tx_threshold": f.TxThreshold,
		"burst_time_rx": f.BurstTimeRx, "burst_time_tx": f.BurstTimeTx,
		"priority":      f.Priority,
		"rx_limit_at":   f.RxLimitAt, "tx_limit_at": f.TxLimitAt,
	}
}

func queueToAny(q burst.QueueFields) map[string]any {
	return map[string]any{
		"max_limit_rx": q.MaxLimitRx, "max_limit_tx": q.MaxLimitTx,
		"burst_limit_rx": q.BurstLimitRx, "burst_limit_tx": q.BurstLimitTx,
		"burst_thr_rx": q.BurstThrRx, "burst_thr_tx": q.BurstThrTx,
		"burst_time_rx": q.BurstTimeRx, "burst_time_tx": q.BurstTimeTx,
		"limit_at_rx": q.LimitAtRx, "limit_at_tx": q.LimitAtTx,
		"priority":    q.Priority,
	}
}

// fieldsFromResult nilai tujuan kanonik dari CalcResult.
func fieldsFromResult(kind string, res burst.CalcResult) map[string]any {
	if kind == "queue" {
		return queueToAny(burst.QueueFieldsFromResult(res))
	}
	f, _ := burst.RateFieldsFromResult(res)
	return rateToAny(f)
}

func canonicalJSON(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}

func canonicalEqual(kind string, want, cur map[string]any) bool {
	return canonicalJSON(want) == canonicalJSON(cur)
}

func canonicalEqualAny(kind string, a, b map[string]any) bool {
	return canonicalJSON(a) == canonicalJSON(b)
}

// expectedMatches membandingkan expected_previous_fields modal (string)
// dengan nilai kanonik router saat ini. Nilai modal di-kanonikkan juga,
// jadi "5000k" cocok dengan "5M" (D14).
func expectedMatches(kind string, expected map[string]string, cur map[string]any) bool {
	if kind == "queue" {
		var q burst.QueueFields
		b, _ := json.Marshal(cur)
		_ = json.Unmarshal(b, &q)
		curFields := burst.FormatQueueRestoreFields(q)
		keys := map[string]string{
			"max-limit": "max_limit", "burst-limit": "burst_limit",
			"burst-threshold": "burst_threshold", "burst-time": "burst_time",
			"limit-at": "limit_at", "priority": "priority",
		}
		for k, canon := range keys {
			exp, ok := expected[k]
			if !ok {
				continue
			}
			if exp != curFields[canon] {
				return false
			}
		}
		return true
	}
	exp, ok := expected["rate-limit"]
	if !ok {
		exp, ok = expected["rate_limit"]
	}
	if !ok {
		return true
	}
	var f burst.RateFields
	b, _ := json.Marshal(cur)
	_ = json.Unmarshal(b, &f)
	// Nilai modal di-kanonikkan juga, jadi "5000k" cocok dengan "5M" (D14).
	want, _, perr := burst.ParseRateLimitString(exp)
	if perr != nil {
		return false
	}
	return canonicalJSON(rateToAny(want)) == canonicalJSON(rateToAny(f))
}

// diffBetween menyusun diff manusia antara 2 objek kanonik JSON string.
func diffBetween(kind, beforeJSON, afterJSON string) []burst.DiffEntry {
	var b, a map[string]any
	_ = json.Unmarshal([]byte(beforeJSON), &b)
	_ = json.Unmarshal([]byte(afterJSON), &a)
	return diffBetweenAny(kind, b, a)
}

func diffBetweenAny(kind string, b, a map[string]any) []burst.DiffEntry {
	if kind == "queue" {
		var qb, qa burst.QueueFields
		bb, _ := json.Marshal(b)
		aa, _ := json.Marshal(a)
		_ = json.Unmarshal(bb, &qb)
		_ = json.Unmarshal(aa, &qa)
		return burst.DiffQueueFields(qb, qa)
	}
	var fb, fa burst.RateFields
	bb, _ := json.Marshal(b)
	aa, _ := json.Marshal(a)
	_ = json.Unmarshal(bb, &fb)
	_ = json.Unmarshal(aa, &fa)
	return burst.DiffRateFields(fb, fa)
}

// burstBool membaca "true"/"yes"/"1" dari nilai RouterOS string.
func burstBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "1":
		return true, nil
	case "false", "no", "0", "":
		return false, nil
	}
	return false, fmt.Errorf("boolean tidak dikenal: %q", s)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// ListJournal journal dengan filter sederhana (Bab 13).
func (s *BurstService) ListJournal(ctx context.Context, kind string, limit int) ([]map[string]any, error) {
	q := `SELECT id, kind, status, client_request_id, result_id, package_id, router_id,
		target_kind, target_routeros_id, target_name, error_message, restore_of_id,
		previous_fields_json, applied_fields_json, created_at, finished_at
		FROM burst_journal`
	var args []any
	if kind != "" {
		q += ` WHERE kind=?`
		args = append(args, kind)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var pkg, rid, restoreOf sql.NullInt64
		var id int64
		var kindS, status, cri, resID, tk, tid, tn, em, prev, app, created, finished sql.NullString
		if err := rows.Scan(&id, &kindS, &status, &cri, &resID, &pkg, &rid, &tk, &tid, &tn,
			&em, &restoreOf, &prev, &app, &created, &finished); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "kind": kindS.String, "status": status.String,
			"client_request_id": cri.String, "result_id": resID.String,
			"package_id": pkg.Int64, "router_id": rid.Int64,
			"target_kind": tk.String, "target_routeros_id": tid.String, "target_name": tn.String,
			"error_message":        em.String, "restore_of_id": restoreOf.Int64,
			"previous_fields_json": jsonOrNull(prev), "applied_fields_json": jsonOrNull(app),
			"created_at": created.String, "finished_at": finished.String,
		})
	}
	return out, rows.Err()
}

func jsonOrNull(ns sql.NullString) any {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(ns.String), &v); err != nil {
		return ns.String
	}
	return v
}

// GetJournal mengembalikan 1 baris journal penuh untuk detail/restore modal.
func (s *BurstService) GetJournal(ctx context.Context, id int64) (map[string]any, error) {
	j, err := scanJournal(s.DB.Read.QueryRowContext(ctx,
		`SELECT `+burstJournalCols+` FROM burst_journal WHERE id=?`, id))
	if err != nil {
		return nil, &ErrDitolak{Alasan: "journal tidak ditemukan"}
	}
	return map[string]any{
		"id": j.ID, "kind": j.Kind, "status": j.Status,
		"client_request_id": j.ClientRequestID, "result_id": j.ResultID,
		"package_id": j.PackageID.Int64, "router_id": j.RouterID.Int64,
		"target_kind": j.TargetKind.String, "target_routeros_id": j.TargetRouterOSID,
		"target_name": j.TargetName,
		"previous_fields_json": jsonOrNull(j.PreviousFields),
		"applied_fields_json":  jsonOrNull(j.AppliedFields),
		"previous_raw_json":    jsonOrNull(j.PreviousRaw),
		"readback_raw_json":    jsonOrNull(j.ReadbackRaw),
		"restore_of_id":        j.RestoreOf.Int64,
		"error_message":        j.ErrorMsg,
	}, nil
}

// Preset baris burst_presets.
type Preset struct {
	ID          int64
	Name        string
	ServiceType string
	Input       burst.CalcInput
	IsBuiltin   bool
}

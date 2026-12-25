package domain

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// APITesterService Modul 7: kirim request GET/POST/DELETE ke endpoint provider
// yang masuk whitelist path. SSRF-safe dari konstruksi: URL dibangun dari base
// config + path whitelist; host tidak pernah dari input (§4.7).
type APITesterService struct{ Core }

// providerBase base URL per provider per mode (konstanta file provider §12.2).
func (s *APITesterService) providerBase(provider string) (string, []string, error) {
	sandbox := s.providerMode(provider)
	switch provider {
	case "tripay":
		base := "https://tripay.co.id/api"
		if sandbox {
			base = "https://tripay.co.id/api-sandbox"
		}
		return base, []string{"/merchant/transaction/list", "/transaction/detail"}, nil
	case "midtrans":
		base := "https://api.midtrans.com"
		if sandbox {
			base = "https://api.sandbox.midtrans.com"
		}
		return base, []string{"/v2/status"}, nil
	case "xendit":
		return "https://api.xendit.co", []string{"/v2/invoices"}, nil
	case "duitku":
		base := "https://passport.duitku.com/webapi/api"
		if sandbox {
			base = "https://sandbox.duitku.com/webapi/api"
		}
		return base, []string{"/merchant/inquirystatus"}, nil
	case "qris_static":
		return "", nil, &ErrDitolak{Alasan: "qris_static tidak punya API tester"}
	}
	return "", nil, ErrNotFound
}

func (s *APITesterService) providerMode(provider string) bool {
	switch provider {
	case "tripay":
		return s.Env.TripayMode != "production"
	case "midtrans":
		return s.Env.MidtransMode != "production"
	case "xendit":
		return s.Env.XenditMode != "production"
	case "duitku":
		return s.Env.DuitkuMode != "production"
	}
	return true
}

// authHeaders header auth provider (nilai akan di-mask sebelum disimpan).
func (s *APITesterService) authHeaders(provider string) (map[string]string, []string, error) {
	secrets := []string{}
	switch provider {
	case "tripay":
		if s.Env.TripayAPIKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Tripay belum dikonfigurasi (API key kosong)"}
		}
		return map[string]string{
			"X-Api-Key":   s.Env.TripayAPIKey,
			"Accept":      "application/json",
			"Content-Type": "application/json",
		}, append(secrets, s.Env.TripayAPIKey), nil
	case "midtrans":
		if s.Env.MidtransServerKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Midtrans belum dikonfigurasi (server key kosong)"}
		}
		return map[string]string{
			"Accept":       "application/json",
			"Content-Type": "application/json",
		}, append(secrets, s.Env.MidtransServerKey), nil
	case "xendit":
		if s.Env.XenditSecretKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Xendit belum dikonfigurasi (secret key kosong)"}
		}
		return map[string]string{
			"Accept":       "application/json",
			"Content-Type": "application/json",
		}, append(secrets, s.Env.XenditSecretKey), nil
	case "duitku":
		if s.Env.DuitkuAPIKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Duitku belum dikonfigurasi (API key kosong)"}
		}
		return map[string]string{
			"Content-Type": "application/json",
		}, append(secrets, s.Env.DuitkuAPIKey), nil
	}
	return nil, nil, ErrNotFound
}

// Send memvalidasi, membangun URL dari base config + whitelist path, mengirim
// tanpa redirect, mask, simpan run, dan audit (alur §14.8).
func (s *APITesterService) Send(ctx context.Context, provider, method, path, body string, actorID int64, ip string) (map[string]any, error) {
	if method != "GET" && method != "POST" && method != "DELETE" {
		return nil, &ErrDitolak{Alasan: "method harus GET, POST, atau DELETE"}
	}
	base, whitelist, err := s.providerBase(provider)
	if err != nil {
		return nil, err
	}
	allowed := false
	for _, p := range whitelist {
		if p == path {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, &ErrDitolak{Alasan: "path tidak ada di whitelist provider: " + fmt.Sprint(whitelist)}
	}
	if len(body) > s.Env.APITesterMaxBodyBytes {
		return nil, &ErrDitolak{Alasan: fmt.Sprintf("body melebihi batas %d byte", s.Env.APITesterMaxBodyBytes)}
	}
	headers, secrets, err := s.authHeaders(provider)
	if err != nil {
		return nil, err
	}
	// Basic auth untuk provider yang memakainya (konvensi API masing-masing).
	if provider == "midtrans" {
		headers["Authorization"] = "Basic " + basicAuth(s.Env.MidtransServerKey + ":")
		secrets = append(secrets, headers["Authorization"])
	} else if provider == "xendit" {
		headers["Authorization"] = "Basic " + basicAuth(s.Env.XenditSecretKey + ":")
		secrets = append(secrets, headers["Authorization"])
	}

	target := base + path // host dari config, bukan input (SSRF-safe dari konstruksi)
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewBufferString(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Timeout: time.Duration(s.Env.APITesterTimeoutSec) * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return errors.New("redirect ditolak (API tester tanpa redirect)")
		},
	}
	start := time.Now()
	resp, err := client.Do(req)
	durationMs := time.Since(start).Milliseconds()
	var status int
	var respMasked string
	var errMsg string
	if err != nil {
		errMsg = err.Error()
	} else {
		status = resp.StatusCode
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		respMasked = maskSecretsIn(string(raw), secrets)
	}
	reqMasked := fmt.Sprintf(`{"provider":%q,"method":%q,"path":%q,"base":%q,"headers_masked":true}`,
		provider, method, path, base)
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO api_tester_runs
		(admin_user_id,provider,method,path,status_code,duration_ms,request_masked,response_masked,error_message,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		actorID, provider, method, path, nullIDInt(status), durationMs, reqMasked, respMasked, errMsg, support.NowStr())
	if err != nil {
		return nil, err
	}
	runID, _ := res.LastInsertId()
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActAPITesterSend, "api_tester_run", runID,
		fmt.Sprintf(`{"provider":%q,"method":%q,"path":%q,"status":%d}`, provider, method, path, status), ip)
	return map[string]any{
		"run_id": runID, "status_code": status, "duration_ms": durationMs,
		"response_masked": respMasked, "error": errMsg,
	}, nil
}

// ListRuns 20 run terakhir masked.
func (s *APITesterService) ListRuns(ctx context.Context, limit int) ([]map[string]any, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, admin_user_id, provider, method, path,
		status_code, duration_ms, request_masked, response_masked, error_message, created_at
		FROM api_tester_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, adminID int64
		var provider, method, path, req, resp, errMsg, created string
		var status, duration sql.NullInt64
		if err := rows.Scan(&id, &adminID, &provider, &method, &path, &status, &duration,
			&req, &resp, &errMsg, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "admin_user_id": adminID, "provider": provider,
			"method": method, "path": path, "status_code": status.Int64,
			"duration_ms": duration.Int64, "request_masked": req,
			"response_masked": resp, "error_message": errMsg, "created_at": created,
		})
	}
	return out, rows.Err()
}

// maskSecretsIn mengganti nilai secret yang muncul di teks dengan mask.
func maskSecretsIn(text string, secrets []string) string {
	out := text
	for _, sec := range secrets {
		if sec == "" {
			continue
		}
		out = strings.ReplaceAll(out, sec, maskSecret(sec))
	}
	return out
}

func basicAuth(userpass string) string {
	return base64.StdEncoding.EncodeToString([]byte(userpass))
}

func nullIDInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

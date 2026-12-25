package domain

import (
        "context"
            "encoding/base64"
        "encoding/json"
        "errors"
        "fmt"
        "time"

        "github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// CaptiveService mengelola session token captive portal RTRWNET (Modul 5,
// §16.3 format token normatif).
type CaptiveService struct{ Core }

// CaptivePayload adalah payload JSON token captive.
type CaptivePayload struct {
        RouterID int64  `json:"router_id"`
        SSID     string `json:"ssid"`
        MAC      string `json:"mac"`
        IP       string `json:"ip"`
        Exp      int64  `json:"exp"`
        Nonce    string `json:"nonce"`
}

// ErrTokenInvalid untuk token captive tidak valid/kedaluwarsa.
var ErrTokenInvalid = errors.New("session token captive tidak valid")

// IssueSession mencatat captive_portal_sessions dan menerbitkan token HMAC:
// base64url(payload)+"."+base64url(signature), HMAC-SHA256 SESSION_SECRET.
func (s *CaptiveService) IssueSession(ctx context.Context, ssid string, routerID int64, ip, mac string) (token string, err error) {
        // SSID wajib di WIFI_ALLOWED_SSIDS (kontrak 16.3).
        allowed := false
        for _, ss := range s.Env.WifiAllowedSSIDs {
                if ss == ssid {
                        allowed = true
                }
        }
        if !allowed {
                return "", &ErrDitolak{Alasan: "SSID tidak diizinkan"}
        }
        nonce, err := support.RandomHex(8) // 16 hex
        if err != nil {
                return "", err
        }
        payload := CaptivePayload{
                RouterID: routerID, SSID: ssid, MAC: mac, IP: ip,
                Exp: time.Now().Add(s.Env.WifiTokenTTL).Unix(),
                Nonce: nonce,
        }
        raw, err := json.Marshal(payload)
        if err != nil {
                return "", err
        }
        b64 := base64urlNoPad(raw)
        sig := support.HMACSHA256Bytes(s.Env.SessionSecret, raw)
        token = b64 + "." + base64urlNoPad(sig)

        now := support.NowStr()
        expires := support.FormatWaktu(time.Unix(payload.Exp, 0).In(support.Jakarta))
        _, err = s.DB.Write.ExecContext(ctx, `INSERT INTO captive_portal_sessions
                (session_token_hash,router_id,ssid,client_ip,client_mac,status,expires_at,created_at,updated_at)
                VALUES(?,?,?,?,?,'pending',?,?,?)`,
                support.SHA256Hex(token), nullID(routerID), ssid, ip, mac, expires, now, now)
        if err != nil {
                return "", err
        }
        return token, nil
}

// ValidateToken memverifikasi token: signature constant-time, exp, dan baris
// captive_portal_sessions masih pending atau ordered (kontrak 16.3).
func (s *CaptiveService) ValidateToken(ctx context.Context, token string) (*CaptivePayload, error) {
        i := lastDot(token)
        if i <= 0 || i == len(token)-1 {
                return nil, ErrTokenInvalid
        }
        raw, err := decodeBase64url(token[:i])
        if err != nil {
                return nil, ErrTokenInvalid
        }
        sig, err := decodeBase64url(token[i+1:])
        if err != nil {
                return nil, ErrTokenInvalid
        }
        want := support.HMACSHA256Bytes(s.Env.SessionSecret, raw)
        if !support.ConstantTimeEqualHex(fmt.Sprintf("%x", want), fmt.Sprintf("%x", sig)) {
                return nil, ErrTokenInvalid
        }
        var p CaptivePayload
        if err := json.Unmarshal(raw, &p); err != nil {
                return nil, ErrTokenInvalid
        }
        if time.Now().Unix() > p.Exp {
                return nil, ErrTokenInvalid
        }
        allowed := false
        for _, ss := range s.Env.WifiAllowedSSIDs {
                if ss == p.SSID {
                        allowed = true
                }
        }
        if !allowed {
                return nil, ErrTokenInvalid
        }
        var status string
        err = s.DB.Read.QueryRowContext(ctx, `SELECT status FROM captive_portal_sessions
                WHERE session_token_hash=?`, support.SHA256Hex(token)).Scan(&status)
        if err != nil {
                return nil, ErrTokenInvalid
        }
        if status != "pending" && status != "ordered" {
                return nil, ErrTokenInvalid
        }
        return &p, nil
}

// MarkOrdered menandai session ordered setelah order dibuat.
func (s *CaptiveService) MarkOrdered(ctx context.Context, token string, orderID int64) error {
        _, err := s.DB.Write.ExecContext(ctx, `UPDATE captive_portal_sessions
                SET status='ordered', order_id=?, updated_at=? WHERE session_token_hash=?`,
                orderID, support.NowStr(), support.SHA256Hex(token))
        return err
}

// MarkPaid session paid.
func (s *CaptiveService) MarkPaid(ctx context.Context, orderID int64) error {
        _, err := s.DB.Write.ExecContext(ctx, `UPDATE captive_portal_sessions
                SET status='paid', updated_at=? WHERE order_id=?`, support.NowStr(), orderID)
        return err
}

// ExpireStale cron captive_sessions.
func (s *CaptiveService) ExpireStale(ctx context.Context) (int64, error) {
        now := support.NowStr()
        res, err := s.DB.Write.ExecContext(ctx, `UPDATE captive_portal_sessions
                SET status='expired', updated_at=? WHERE status IN ('pending','ordered') AND expires_at <= ?`,
                now, now)
        if err != nil {
                return 0, err
        }
        return res.RowsAffected()
}

// base64url tanpa padding (kontrak 16.3).
func base64urlNoPad(b []byte) string {
        return base64.RawURLEncoding.EncodeToString(b)
}

func decodeBase64url(s string) ([]byte, error) {
        return base64.RawURLEncoding.DecodeString(s)
}

// lastDot posisi titik terakhir.
func lastDot(s string) int {
        for i := len(s) - 1; i >= 0; i-- {
                if s[i] == '.' {
                        return i
                }
        }
        return -1
}

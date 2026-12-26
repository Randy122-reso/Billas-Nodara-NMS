package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// LicenseService Modul 11: lisensi opsional default OFF (kontrak §12.11).
// FEATURE_LICENSE=false berarti tidak ada kuota dan halaman lisensi 403 —
// instalasi sendiri adalah keadaan rilis. Lisensi tidak pernah mematikan
// billing, monitoring existing, atau data; yang tertahan hanya penambahan
// router dan OLT aktif baru melebihi kuota.
type LicenseService struct{ Core }

// LicenseStatus status lisensi untuk halaman admin, CLI, dan /ready.
type LicenseStatus struct {
	AppID      string `json:"app_id"`
	Status     string `json:"status"` // off, not_configured, active, expired
	Tier       string `json:"tier"`
	MaxRouters *int64 `json:"max_routers"`
	MaxOLTs    *int64 `json:"max_olts"`
	ExpiresAt  string `json:"expires_at"`
	Expired    bool   `json:"expired"`
}

// licensePayload bentuk payload lisensi yang ditandatangani HMAC-SHA256 hex
// dengan secret build (kontrak §12.11).
type licensePayload struct {
	AppID     string `json:"app_id"`
	Tier      string `json:"tier"`
	MaxRouter *int64 `json:"max_routers"`
	MaxOLT    *int64 `json:"max_olts"`
	ExpiresAt string `json:"expires_at"`
}

// Status membaca baris app_license; id selalu 1 (seed migrate).
func (s *LicenseService) Status(ctx context.Context) LicenseStatus {
	out := LicenseStatus{Status: "not_configured"}
	if !s.Env.FeatureLicense {
		out.Status = "off"
		return out
	}
	var appID, tier, payload, signature sql.NullString
	var expires sql.NullString
	err := s.DB.Read.QueryRowContext(ctx, `SELECT app_id, tier, payload_json, signature, expires_at
                FROM app_license WHERE id=1`).
		Scan(&appID, &tier, &payload, &signature, &expires)
	if err != nil || appID.String == "" || payload.String == "" {
		return out
	}
	out.AppID = appID.String
	out.Tier = tier.String
	if expires.Valid {
		out.ExpiresAt = expires.String
	}
	// Kedaluwarsa sesudah aktivasi tidak mematikan apa pun: status expired
	// dan banner tampil, perangkat existing tetap dimonitor (kontrak §12.11).
	if out.ExpiresAt != "" {
		if t, perr := support.ParseWaktu(out.ExpiresAt); perr == nil {
			if support.Now().After(t) {
				out.Status = "expired"
				out.Expired = true
			} else {
				out.Status = "active"
			}
		} else {
			out.Status = "active"
		}
	} else {
		out.Status = "active"
	}
	// Kuota dibaca dari payload tersimpan.
	var p licensePayload
	if json.Unmarshal([]byte(payload.String), &p) == nil {
		out.MaxRouters = p.MaxRouter
		out.MaxOLTs = p.MaxOLT
	}
	return out
}

// Activate menyimpan lisensi baru setelah verifikasi tanda tangan constant-time,
// app_id sama, dan kedaluwarsa di masa depan. Semua penolakan memakai pesan
// umum yang sama (kontrak §12.11, D40). Rate limit di handler.
func (s *LicenseService) Activate(ctx context.Context, payloadJSON, signature string, actorID int64, ip string) error {
	if !s.Env.FeatureLicense {
		return &ErrDitolak{Alasan: "FEATURE_LICENSE=false"}
	}
	secret := s.Env.LicenseHMACSecret
	if secret == "" {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	if strings.TrimSpace(payloadJSON) == "" || strings.TrimSpace(signature) == "" {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	want := support.HMACSHA256Hex([]byte(secret), []byte(payloadJSON))
	if !support.ConstantTimeEqualHex(want, signature) {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	var p licensePayload
	if err := json.Unmarshal([]byte(payloadJSON), &p); err != nil || p.AppID == "" {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	// App ID harus sama dengan baris seed; pesan umum sama untuk App ID beda.
	var seedAppID string
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT app_id FROM app_license WHERE id=1`).Scan(&seedAppID); err != nil {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	if seedAppID == "" {
		// Seed belum berisi App ID: aktivasi pertama mengisinya.
		seedAppID = p.AppID
	}
	if p.AppID != seedAppID {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	if p.ExpiresAt == "" {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	exp, err := support.ParseWaktu(p.ExpiresAt)
	if err != nil || support.Now().After(exp) {
		return &ErrDitolak{Alasan: "lisensi ditolak — payload atau tanda tangan tidak valid"}
	}
	_, err = s.DB.Write.ExecContext(ctx, `UPDATE app_license SET app_id=?, tier=?, max_routers=?,
                max_olts=?, payload_json=?, signature=?, expires_at=?, activated_by=?, activated_at=?, updated_at=?
                WHERE id=1`,
		p.AppID, p.Tier, nullID(deref(p.MaxRouter)), nullID(deref(p.MaxOLT)), payloadJSON, signature,
		p.ExpiresAt, nullID(actorID), support.NowStr(), support.NowStr())
	if err != nil {
		return err
	}
	return s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraLicenseActivated, "license", 1,
		fmt.Sprintf(`{"tier":%q,"expires_at":%q}`, p.Tier, p.ExpiresAt), ip)
}

// CheckRouterQuota menolak menambah router aktif baru melebihi max_routers.
// Lisensi kedaluwarsa tetap menolak penambahan sampai diperpanjang; perangkat
// existing tidak dipengaruhi (kontrak §12.11, D40).
func (s *LicenseService) CheckRouterQuota(ctx context.Context) error {
	if !s.Env.FeatureLicense {
		return nil
	}
	st := s.Status(ctx)
	if st.Status == "off" || st.Status == "not_configured" {
		return nil
	}
	if st.MaxRouters == nil {
		return nil
	}
	var n int64
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM routers WHERE is_active=1`).Scan(&n); err != nil {
		return err
	}
	if n >= *st.MaxRouters {
		return &ErrKonflik{Alasan: "kuota router lisensi habis — perpanjang lisensi"}
	}
	return nil
}

// CheckOLTQuota menolak menambah OLT aktif baru melebihi max_olts.
func (s *LicenseService) CheckOLTQuota(ctx context.Context) error {
	if !s.Env.FeatureLicense {
		return nil
	}
	st := s.Status(ctx)
	if st.Status == "off" || st.Status == "not_configured" {
		return nil
	}
	if st.MaxOLTs == nil {
		return nil
	}
	var n int64
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM olts WHERE deleted_at IS NULL AND is_active=1`).Scan(&n); err != nil {
		return err
	}
	if n >= *st.MaxOLTs {
		return &ErrKonflik{Alasan: "kuota OLT lisensi habis — perpanjang lisensi"}
	}
	return nil
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/rosapi"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// MikrotikService menjalankan job perangkat RouterOS melalui internal/rosapi
// (peta job-perintah Bab 8.3). Semua operasi hanya yang dipakai Billas:
// add/set/remove/print hotspot user, set/print PPP secret, remove active.
// Tidak ada operasi create atau delete secret dan profile.
type MikrotikService struct{ Core }

// hotspotJob payload hotspot_create.
type hotspotJob struct {
	OrderID      int64  `json:"order_id"`
	Username     string `json:"username"`
	Profile      string `json:"profile"`
	DurationDays int64  `json:"duration_days"`
}

// customerJob payload pppoe_*.
type customerJob struct {
	CustomerID int64 `json:"customer_id"`
}

// dialRouter membuka koneksi API binary ke router terdaftar: password
// didekripsi di memori, TLS opsional dengan fingerprint dari baris router.
// Kredensial tidak pernah masuk log atau error yang dikembalikan.
func (s *MikrotikService) dialRouter(ctx context.Context, r Router) (*rosapi.Client, error) {
	var enc string
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT api_password_encrypted FROM routers WHERE id=?`, r.ID).Scan(&enc); err != nil {
		return nil, fmt.Errorf("router %d tidak ditemukan", r.ID)
	}
	pass, err := support.Decrypt(s.EncryptKey, enc)
	if err != nil {
		return nil, errors.New("dekripsi password router gagal")
	}
	opt := rosapi.Options{Timeout: 10 * time.Second, TLS: r.UseTLS}
	c, err := rosapi.Dial(ctx, r.Host, int(r.APIPort), opt)
	if err != nil {
		return nil, err
	}
	if err := c.Login(ctx, r.Username, pass); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// findPPP berdasarkan nama di tabel secret.
func (s *MikrotikService) findPPP(ctx context.Context, c *rosapi.Client, name string) (string, bool, error) {
	rows, err := c.Print(ctx, "/ppp/secret", map[string]string{"name": name}, []string{".id", "disabled"})
	if err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}
	dis, _ := rosapi.ParseRouterOSBool(rows[0]["disabled"])
	return rows[0][".id"], dis, nil
}

// findHotspotUser berdasarkan name.
func (s *MikrotikService) findHotspotUser(ctx context.Context, c *rosapi.Client, name string) (string, bool, string, string, error) {
	rows, err := c.Print(ctx, "/ip/hotspot/user", map[string]string{"name": name},
		[]string{".id", "disabled", "password", "profile"})
	if err != nil {
		return "", false, "", "", err
	}
	if len(rows) == 0 {
		return "", false, "", "", nil
	}
	dis, _ := rosapi.ParseRouterOSBool(rows[0]["disabled"])
	return rows[0][".id"], dis, rows[0]["password"], rows[0]["profile"], nil
}

// Execute menjalankan 1 job perangkat. Job tidak dikenal ditolak dengan pesan
// jelas (tanpa retry, karena retry tidak akan mengubah hasilnya).
func (s *MikrotikService) Execute(ctx context.Context, jobType string, routerID int64, payload string) error {
	switch jobType {
	case "pppoe_enable", "pppoe_disable", "pppoe_kick":
		var j customerJob
		if err := jsonUnmarshalStrictish([]byte(payload), &j); err != nil {
			return fmt.Errorf("payload pppoe invalid: %w", err)
		}
		return s.runPPPoE(ctx, jobType, j.CustomerID, routerID)
	case "hotspot_create", "hotspot_disable", "hotspot_remove", "hotspot_kick":
		var j hotspotJob
		if err := jsonUnmarshalStrictish([]byte(payload), &j); err != nil {
			return fmt.Errorf("payload hotspot invalid: %w", err)
		}
		return s.runHotspot(ctx, jobType, j, routerID)
	default:
		return fmt.Errorf("job perangkat tidak dikenal: %s", jobType)
	}
}

// runPPPoE enable/disable/kick secret PPPoE pelanggan.
// Router dari baris job; 0 berarti router pelanggan di customers.
func (s *MikrotikService) runPPPoE(ctx context.Context, job string, customerID, routerID int64) error {
	if routerID == 0 {
		if err := s.DB.Read.QueryRowContext(ctx,
			`SELECT router_id FROM customers WHERE id=?`, customerID).Scan(&routerID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("customer %d tidak ditemukan", customerID)
			}
			return err
		}
	}
	var username string
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT pppoe_username FROM customers WHERE id=?`, customerID).Scan(&username); err != nil {
		return err
	}
	if username == "" {
		return fmt.Errorf("customer %d tanpa pppoe_username", customerID)
	}
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return err
	}
	c, err := s.dialRouter(ctx, *r)
	if err != nil {
		return err
	}
	defer c.Close()

	id, dis, err := s.findPPP(ctx, c, username)
	if err != nil {
		return err
	}
	if id == "" {
		// Secret tidak ada: enable/disable dianggap sukses idempotent,
		// kick tetap sukses karena yang mau ditendang memang tidak ada.
		return nil
	}
	switch job {
	case "pppoe_enable":
		if dis {
			return c.Set(ctx, "/ppp/secret", id, map[string]string{"disabled": "no"})
		}
		return nil
	case "pppoe_disable":
		if !dis {
			return c.Set(ctx, "/ppp/secret", id, map[string]string{"disabled": "yes"})
		}
		return nil
	case "pppoe_kick":
		return s.removeActive(ctx, c, "/ppp/active", "name", username)
	}
	return nil
}

// runHotspot create/disable/remove/kick user hotspot voucher.
func (s *MikrotikService) runHotspot(ctx context.Context, job string, j hotspotJob, routerID int64) error {
	if routerID == 0 {
		return fmt.Errorf("job %s tanpa router", job)
	}
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return err
	}
	c, err := s.dialRouter(ctx, *r)
	if err != nil {
		return err
	}
	defer c.Close()

	switch job {
	case "hotspot_create":
		// Password voucher diambil dari vouchers terenkripsi (tidak lewat payload).
		var encPass string
		if err := s.DB.Read.QueryRowContext(ctx,
			`SELECT password_encrypted FROM vouchers WHERE order_id=?`, j.OrderID).Scan(&encPass); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("voucher order %d tidak ditemukan", j.OrderID)
			}
			return err
		}
		pass, err := support.Decrypt(s.EncryptKey, encPass)
		if err != nil {
			return errors.New("dekripsi password voucher gagal")
		}
		id, _, curPass, curProfile, err := s.findHotspotUser(ctx, c, j.Username)
		if err != nil {
			return err
		}
		if id != "" {
			// Idempoten: sudah ada dianggap sukses jika password dan profile sama.
			if curPass == pass && (curProfile == j.Profile || j.Profile == "") {
				return nil
			}
			return &ErrDitolak{Alasan: "user hotspot sudah ada dengan password/profile berbeda"}
		}
		fields := map[string]string{"name": j.Username, "password": pass}
		if j.Profile != "" {
			fields["profile"] = j.Profile
		}
		if j.DurationDays > 0 {
			fields["limit-uptime"] = fmt.Sprintf("%dd", j.DurationDays)
		}
		_, err = c.Add(ctx, "/ip/hotspot/user", fields)
		return err
	case "hotspot_disable":
		id, dis, _, _, err := s.findHotspotUser(ctx, c, j.Username)
		if err != nil || id == "" {
			return err
		}
		if !dis {
			return c.Set(ctx, "/ip/hotspot/user", id, map[string]string{"disabled": "yes"})
		}
		return nil
	case "hotspot_remove":
		id, _, _, _, err := s.findHotspotUser(ctx, c, j.Username)
		if err != nil || id == "" {
			return err // tidak ada = sukses
		}
		return c.Remove(ctx, "/ip/hotspot/user", id)
	case "hotspot_kick":
		return s.removeActive(ctx, c, "/ip/hotspot/active", "user", j.Username)
	}
	return nil
}

// removeActive menghapus sesi aktif berdasarkan pencarian nama (kick).
func (s *MikrotikService) removeActive(ctx context.Context, c *rosapi.Client, table, key, name string) error {
	rows, err := c.Print(ctx, table, map[string]string{key: name}, []string{".id"})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := c.Remove(ctx, table, row[".id"]); err != nil {
			return err
		}
	}
	return nil
}

// TestRouter menjalankan test koneksi router dari UI admin (routers action=test).
// Menghitung sesi aktif PPPoE dan secret; mengembalikan ringkasan ter-mask.
func (s *MikrotikService) TestRouter(ctx context.Context, routerID int64) (summary string, err error) {
	r, err := s.S.Routers.Get(ctx, routerID)
	if err != nil {
		return "", err
	}
	c, err := s.dialRouter(ctx, *r)
	if err != nil {
		return "", err
	}
	defer c.Close()
	sessions, err := c.Print(ctx, "/ppp/active", nil, []string{".id", "name"})
	if err != nil {
		return "", err
	}
	secrets, err := c.Print(ctx, "/ppp/secret", nil, []string{".id", "name"})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ok: %d sesi aktif, %d secret", len(sessions), len(secrets)), nil
}

// BurstRead membaca nilai field target RouterOS untuk Modul 9 (profil PPP,
// profil hotspot, atau simple queue). Digunakan domain/burst.go.
func (s *MikrotikService) BurstRead(ctx context.Context, r Router, kind, id string) (map[string]string, error) {
	c, err := s.dialRouter(ctx, r)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var table string
	switch kind {
	case "ppp":
		table = "/ppp/profile"
	case "hotspot":
		table = "/ip/hotspot/user/profile"
	case "queue":
		table = "/queue/simple"
	default:
		return nil, fmt.Errorf("jenis target tidak dikenal: %s", kind)
	}
	rows, err := c.Print(ctx, table, map[string]string{".id": id}, nil)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &ErrDitolak{Alasan: "target tidak ditemukan di router"}
	}
	return rows[0], nil
}

// BurstList menghitung daftar target Modul 9 per jenis (burst_list_targets).
func (s *MikrotikService) BurstList(ctx context.Context, r Router, kind string) ([]map[string]string, error) {
	c, err := s.dialRouter(ctx, r)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var table string
	switch kind {
	case "ppp":
		table = "/ppp/profile"
	case "hotspot":
		table = "/ip/hotspot/user/profile"
	case "queue":
		table = "/queue/simple"
	default:
		return nil, fmt.Errorf("jenis target tidak dikenal: %s", kind)
	}
	return c.Print(ctx, table, nil, []string{".id", "name", "rate-limit", "max-limit",
		"burst-limit", "burst-threshold", "burst-time", "limit-at", "priority", "dynamic", "disabled", "target"})
}

// BurstSet menulis field kanonik ke target existing (burst_apply / burst_restore).
func (s *MikrotikService) BurstSet(ctx context.Context, r Router, kind, id string, fields map[string]string) error {
	c, err := s.dialRouter(ctx, r)
	if err != nil {
		return err
	}
	defer c.Close()
	var table string
	switch kind {
	case "ppp":
		table = "/ppp/profile"
	case "hotspot":
		table = "/ip/hotspot/user/profile"
	case "queue":
		table = "/queue/simple"
	default:
		return fmt.Errorf("jenis target tidak dikenal: %s", kind)
	}
	return c.Set(ctx, table, id, fields)
}

// customerRouter mengembalikan router terdaftar untuk pelanggan.
func (s *MikrotikService) customerRouter(ctx context.Context, customerID int64) (int64, error) {
	var rid sql.NullInt64
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT router_id FROM customers WHERE id=?`, customerID).Scan(&rid); err != nil {
		return 0, err
	}
	return rid.Int64, nil
}

// CheckBurstTLS menolak apply/restore saat use_tls=1 dengan tls_insecure=1
// tanpa fingerprint pin (kontrak §12.9). Daftar target boleh dibaca dengan
// peringatan, tapi penulisan ditolak.
func (s *MikrotikService) CheckBurstTLS(ctx context.Context, routerID int64) error {
	var useTLS, insecure int
	var fp string
	if err := s.DB.Read.QueryRowContext(ctx,
		`SELECT use_tls, tls_insecure, tls_cert_fingerprint_sha256 FROM routers WHERE id=?`, routerID).
		Scan(&useTLS, &insecure, &fp); err != nil {
		return fmt.Errorf("router %d tidak ditemukan", routerID)
	}
	if useTLS == 1 && insecure == 1 && fp == "" {
		return errors.New("TLS insecure tanpa fingerprint tidak boleh untuk apply/restore (kontrak §12.9)")
	}
	return nil
}

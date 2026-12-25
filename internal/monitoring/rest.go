// Package monitoring: klien read-only Modul 11 Nodara-NMS (Bab 9).
// REST RouterOS v7 read-only (.proplist, batas 8 MiB, tanpa redirect),
// SNMP OLT via gosnmp, FTP pasif backup RouterOS, profil OID.
package monitoring

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

func buildRESTTLSConfig(host string, insecure bool, fingerprint string) *tls.Config {
	cfg := &tls.Config{}
	switch {
	case fingerprint != "":
		// Fingerprint pin menggantikan CA dan mengabaikan NODARA_REST_TLS_INSECURE
		// (Bab 10 baris 1140).
		cfg.InsecureSkipVerify = true
		cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("REST: server tidak mengirim sertifikat")
			}
			leaf, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return fmt.Errorf("REST: parse sertifikat: %w", err)
			}
			sum := sha256.Sum256(rawCerts[0])
			if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(fingerprint)) {
				return fmt.Errorf("REST: fingerprint sertifikat tidak cocok")
			}
			if time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
				return fmt.Errorf("REST: sertifikat di luar masa berlaku")
			}
			return nil
		}
	case insecure:
		cfg.InsecureSkipVerify = true
	default:
		cfg.ServerName = host
	}
	return cfg
}

// MaxRESTResponse batas respons REST 8 MiB (§12.11).
const MaxRESTResponse = 8 << 20

// ActiveSession sesi PPPoE aktif (kontrak §12.11, .proplist persis).
type ActiveSession struct {
	Name     string
	Service  string
	Address  string
	CallerID string
	Uptime   string // format RouterOS, diparse ke detik oleh pemanggil
}

// PPPSecret baris secret PPP (.proplist name,service,profile,disabled,comment).
type PPPSecret struct {
	Name          string
	Service       string
	Profile       string
	Disabled      string // RouterOS mengirim "true"/"false" sebagai string
	Comment       string
	LastLoggedOut string
}

// RESTClient klien REST RouterOS read-only: hanya GET, basic auth, tanpa
// redirect, batas respons 8 MiB, timeout eksplisit. Kredensial tidak pernah
// masuk log atau error.
type RESTClient struct {
	Scheme      string // http|https
	Host        string
	Port        int
	User        string
	Password    string
	Timeout     time.Duration
	Insecure    bool
	Fingerprint string // SHA-256 hex DER sertifikat; jika terisi Insecure diabaikan
}

func (c *RESTClient) url(path, proplist string) string {
	u := c.Scheme + "://" + net.JoinHostPort(c.Host, fmt.Sprint(c.Port)) + path
	if proplist != "" {
		u += "?.proplist=" + proplist
	}
	return u
}

// get melakukan GET dengan pagar read-only: error dari status bukan 200,
// body > 8 MiB, dan JSON rusak dikembalikan sebagai error (polling gagal).
func (c *RESTClient) get(ctx context.Context, path, proplist string) (json.RawMessage, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	tr := &http.Transport{
		TLSClientConfig: buildRESTTLSConfig(c.Host, c.Insecure, c.Fingerprint),
	}
	cl := &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return fmt.Errorf("redirect ditolak (klien REST read-only)")
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(path, proplist), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.User, c.Password)
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("REST %s: status %d", path, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxRESTResponse+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxRESTResponse {
		return nil, fmt.Errorf("REST %s: respons melebihi 8 MiB", path)
	}
	var v json.RawMessage
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("REST %s: JSON rusak", path)
	}
	return v, nil
}

// ListActiveSessions GET /rest/ppp/active dengan .proplist persis §12.11.
func (c *RESTClient) ListActiveSessions(ctx context.Context) ([]ActiveSession, error) {
	raw, err := c.get(ctx, "/rest/ppp/active", "name,service,address,caller-id,uptime")
	if err != nil {
		return nil, err
	}
	var rows []map[string]string
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("REST ppp/active: JSON tidak berupa daftar")
	}
	var out []ActiveSession
	for _, r := range rows {
		name := strings.TrimSpace(r["name"])
		if name == "" {
			continue // username kosong: baris dilewati dan dicatat
		}
		out = append(out, ActiveSession{
			Name:     name,
			Service:  r["service"],
			Address:  r["address"],
			CallerID: r["caller-id"],
			Uptime:   r["uptime"],
		})
	}
	return out, nil
}

// ListSecrets GET /rest/ppp/secret (.proplist name,service,profile,disabled,comment).
func (c *RESTClient) ListSecrets(ctx context.Context) ([]PPPSecret, error) {
	raw, err := c.get(ctx, "/rest/ppp/secret", "name,service,profile,disabled,comment,last-logged-out")
	if err != nil {
		return nil, err
	}
	var rows []map[string]string
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("REST ppp/secret: JSON tidak berupa daftar")
	}
	var out []PPPSecret
	for _, r := range rows {
		name := strings.TrimSpace(r["name"])
		if name == "" {
			continue
		}
		out = append(out, PPPSecret{
			Name:          name,
			Service:       r["service"],
			Profile:       r["profile"],
			Disabled:      r["disabled"],
			Comment:       r["comment"],
			LastLoggedOut: r["last-logged-out"],
		})
	}
	return out, nil
}

// ParseRouterOSBool menerima true/false/yes/no (kontrak §12.11).
func ParseRouterOSBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes":
		return true, nil
	case "false", "no":
		return false, nil
	}
	return false, fmt.Errorf("boolean tidak dikenal: %q", s)
}

// ParseRouterOSUptime menguraikan format RouterOS `1w2d3h4m5s` ke detik
// (kontrak §12.11: semua field RouterOS datang sebagai string).
func ParseRouterOSUptime(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("uptime kosong")
	}
	var total int64
	num := ""
	flush := func(unit rune) error {
		var n int64
		if num == "" {
			return fmt.Errorf("uptime invalid %q", s)
		}
		for _, c := range num {
			if c < '0' || c > '9' {
				return fmt.Errorf("uptime invalid %q", s)
			}
			n = n*10 + int64(c-'0')
		}
		switch unit {
		case 'w':
			total += n * 7 * 24 * 3600
		case 'd':
			total += n * 24 * 3600
		case 'h':
			total += n * 3600
		case 'm':
			total += n * 60
		case 's':
			total += n
		}
		num = ""
		return nil
	}
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			num += string(ch)
			continue
		}
		switch ch {
		case 'w', 'd', 'h', 'm', 's':
			if err := flush(ch); err != nil {
				return 0, err
			}
		default:
			return 0, fmt.Errorf("uptime invalid %q", s)
		}
	}
	if num != "" {
		return 0, fmt.Errorf("uptime invalid %q", s)
	}
	return total, nil
}

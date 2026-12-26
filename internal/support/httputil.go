package support

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
)

// ErrBodyTerlaluBesar menandai body melebihi batas (webhook 413, kontrak Bab 16).
var ErrBodyTerlaluBesar = errors.New("body terlalu besar")

// ClientIP menentukan IP klien sesuai kontrak Bab 16:
//   - Di belakang cloudflared: CF-Connecting-IP hanya dipercaya jika request
//     datang dari network container tunnel (trustedProxy true).
//   - Di belakang Tailscale Funnel: X-Forwarded-For hanya dipercaya jika
//     request datang dari container/host Tailscale (trustedProxy true).
//   - Jalur ZeroTier dan akses langsung: source IP TCP, header tidak dipercaya.
func ClientIP(r *http.Request, trustedProxy bool) string {
	if trustedProxy {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			if net.ParseIP(cf) != nil {
				return cf
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			cand := strings.TrimSpace(strings.Split(xff, ",")[0])
			if net.ParseIP(cand) != nil {
				return cand
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ReadRawBody membaca body dibatasi maxBytes. Melebihi batas -> ErrBodyTerlaluBesar.
// Kontrak webhook: raw body dibaca utuh lebih dulu sebelum diparse.
func ReadRawBody(r *http.Request, maxBytes int64) ([]byte, error) {
	if r.Body == nil {
		return []byte{}, nil
	}
	if maxBytes > 0 {
		r.Body = http.MaxBytesReader(nil, r.Body, maxBytes)
	}
	buf, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, ErrBodyTerlaluBesar
		}
		return nil, err
	}
	return buf, nil
}

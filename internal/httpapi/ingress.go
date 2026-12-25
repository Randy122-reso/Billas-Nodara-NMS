// Package httpapi: wiring route, middleware chain, dan handler (Bab 13).
// Handler tipis: logika bisnis ada di internal/domain.
package httpapi

import (
	"net"
	"net/http"
	"strings"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/config"
)

// Ingress adalah klasifikasi jalur masuk request (§12.10).
type Ingress string

const (
	IngressPublic    Ingress = "public"
	IngressZeroTier  Ingress = "zerotier"
	IngressLAN       Ingress = "lan"
	IngressTailscale Ingress = "tailscale"
)

// ClassifyIngress mengklasifikasi request:
// - zerotier: flag ON dan source IP ada di allowlist /32 (fitur test).
// - lan: source IP dari network privat tanpa proxy publik.
// - public: selain itu (cloudflared / Tailscale HTTPS / langsung).
func ClassifyIngress(r *http.Request, env *config.Env) Ingress {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if env.FeatureZeroTier && ip != nil {
		for _, allowed := range env.ZeroTierAllowedSources {
			// Allowlist /32 persis (kontrak 4.10: DNAT hanya dari IP yang dipin).
			if allowedIP := net.ParseIP(allowed); allowedIP != nil && ip.Equal(allowedIP) {
				return IngressZeroTier
			}
		}
	}
	if ip != nil && (ip.IsLoopback() || isPrivate(ip)) {
		return IngressLAN
	}
	return IngressPublic
}

func isPrivate(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return true
	}
	for _, cidr := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		_, network, err := net.ParseCIDR(cidr)
		if err == nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

// allowZeroTier route prefix (kontrak 1.7, 4.10): hanya admin dan static
// di ingress ZeroTier; webhook, portal, captive, cron ditolak 403.
func allowZeroTierPath(path string) bool {
	if strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/css") ||
		strings.HasPrefix(path, "/js") || strings.HasPrefix(path, "/assets") ||
		strings.HasPrefix(path, "/img") || strings.HasPrefix(path, "/leaflet") {
		return true
	}
	switch path {
	case "/health", "/ready":
		return true
	}
	return false
}

// Package httpapi: wiring route, middleware chain, dan handler (Bab 13).
// Handler tipis: logika bisnis ada di internal/domain.
package httpapi

import (
	"fmt"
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

// ClassifyIngress mengklasifikasi request (§12.10):
//   - zerotier: source IP ada di allowlist CIDR Modul 10 dan (bila host
//     terkonfigurasi) host tujuan sama dengan ZEROTIER_REMOTE_HOST sesudah DNAT.
//     Klasifikasi TIDAK bergantung flag: guard yang menolak flag OFF (D18) —
//     flag OFF + rule DNAT enabled tetap 403.
//   - lan: source IP dari network privat tanpa proxy publik.
//   - public: selain itu (cloudflared / Tailscale HTTPS / langsung).
func ClassifyIngress(r *http.Request, env *config.Env) Ingress {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil && sourceInZeroTierAllowlist(ip, env) {
		if env.ZeroTierRemoteHost == "" || zeroTierHostMatches(r, env) {
			return IngressZeroTier
		}
	}
	if ip != nil && (ip.IsLoopback() || isPrivate(ip)) {
		return IngressLAN
	}
	return IngressPublic
}

// sourceInZeroTierAllowlist mencocokkan source IP ke daftar CIDR allowlist.
func sourceInZeroTierAllowlist(ip net.IP, env *config.Env) bool {
	for _, allowed := range env.ZeroTierAllowedSources {
		allowed = strings.TrimSpace(allowed)
		if allowedIP := net.ParseIP(allowed); allowedIP != nil && ip.Equal(allowedIP) {
			return true
		}
		if _, network, err := net.ParseCIDR(allowed); err == nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

// zeroTierHostMatches true bila Host request mengarah ke host ZeroTier yang
// dipin (sesudah DNAT browser tetap mengirim host router itu).
func zeroTierHostMatches(r *http.Request, env *config.Env) bool {
	reqHost := r.Host
	if reqHost == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(reqHost); err == nil {
		reqHost = h
	}
	return reqHost == env.ZeroTierRemoteHost
}

// inZeroTierHostSubnet true bila IP berada dalam subnet /24 (IPv4) atau /64
// (IPv6) dari host pin ZeroTier — jalur jaringan Modul 10, bukan LAN fisik.
// Keputusan sinkronisasi: member ZeroTier lain di subnet ini di luar allowlist
// ditolak 403 di app (D18: "403 atau tidak terjangkau"), karena DNAT produksi
// hanya dipasang per source IP yang diizinkan.
func inZeroTierHostSubnet(ip net.IP, env *config.Env) bool {
	hostIP := net.ParseIP(env.ZeroTierRemoteHost)
	if hostIP == nil || ip == nil {
		return false
	}
	bits := 24
	if hostIP.To4() == nil {
		bits = 64
	}
	_, network, err := net.ParseCIDR(fmt.Sprintf("%s/%d", hostIP.String(), bits))
	if err != nil {
		return false
	}
	return network.Contains(ip)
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

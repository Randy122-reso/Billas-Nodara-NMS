package httpapi

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// ctxKey tipe kunci context middleware.
type ctxKey int

const (
	ctxRequestID ctxKey = iota
	ctxSession
	ctxIngress
	ctxClientIP
	ctxSessionToken
)

// RequestID membaca request ID dari context.
func RequestID(r *http.Request) string {
	if v, ok := r.Context().Value(ctxRequestID).(string); ok {
		return v
	}
	return ""
}

// SessionOf membaca session dari context (nil jika anonim).
func SessionOf(r *http.Request) *session.Data {
	if v, ok := r.Context().Value(ctxSession).(*session.Data); ok {
		return v
	}
	return nil
}

// IngressOf membaca ingress dari context.
func IngressOf(r *http.Request) Ingress {
	if v, ok := r.Context().Value(ctxIngress).(Ingress); ok {
		return v
	}
	return IngressPublic
}

// ClientIPOf membaca IP klien dari context.
func ClientIPOf(r *http.Request) string {
	if v, ok := r.Context().Value(ctxClientIP).(string); ok {
		return v
	}
	return ""
}

// SessionTokenOf membaca token mentah session (untuk turunan CSRF).
func SessionTokenOf(r *http.Request) string {
	if v, ok := r.Context().Value(ctxSessionToken).(string); ok {
		return v
	}
	return ""
}

// withRequestID menambah X-Request-ID ke context dan response.
func (h *Handler) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := support.RandomHex(8)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxRequestID, id)))
	})
}

// withRecover panic di 1 handler tidak menjatuhkan proses (Bab 16):
// catat panic dengan request ID dan jawab 500.
func (h *Handler) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				h.logError(r, fmt.Sprintf("panic: %v", rec))
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withSecurityHeaders header persis §16.2. HSTS hanya ingress publik
// dan Tailscale HTTPS; ZeroTier HTTP privat tidak mengirim HSTS.
func (h *Handler) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := w.Header()
		hdr.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: https://tile.openstreetmap.org https://server.arcgisonline.com; "+
				"style-src 'self'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; "+
				"frame-ancestors 'none'; form-action 'self'")
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("X-Frame-Options", "DENY")
		hdr.Set("Referrer-Policy", "same-origin")
		hdr.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		ing := IngressOf(r)
		if ing == IngressPublic || ing == IngressTailscale {
			hdr.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// withIngress mengklasifikasi ingress dan menegakkan guard jalur ZeroTier.
func (h *Handler) withIngress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ing := ClassifyIngress(r, h.Env)
		ip := support.ClientIP(r, ing != IngressZeroTier)
		ctx := r.Context()
		ctx = context.WithValue(ctx, ctxIngress, ing)
		ctx = context.WithValue(ctx, ctxClientIP, ip)
		if ing == IngressZeroTier {
			// Dua pagar Modul 10 (§12.10, D18): flag OFF menjawab 403 tanpa
			// membuat session walau rule DNAT masih enabled; flag ON hanya
			// mengizinkan admin, health, dan static.
			if !h.Env.FeatureZeroTier {
				writeJSONError(w, http.StatusForbidden, "forbidden", "Jalur ZeroTier OFF (FEATURE_ZEROTIER_REMOTE=false)")
				return
			}
			if !allowZeroTierPath(r.URL.Path) {
				// Webhook, portal, captive, cron ditolak dari ingress ini.
				writeJSONError(w, http.StatusForbidden, "forbidden", "Route ini tidak diizinkan dari jalur ZeroTier")
				return
			}
		}
		// Member ZeroTier lain di subnet host pin tapi di luar allowlist:
		// ditolak 403 di app layer (D18; produksi juga ditolak DNAT).
		rawHost, _, serr := net.SplitHostPort(r.RemoteAddr)
		if serr != nil {
			rawHost = r.RemoteAddr
		}
		if rawIP := net.ParseIP(rawHost); rawIP != nil && h.Env.FeatureZeroTier &&
			h.Env.ZeroTierRemoteHost != "" && ing != IngressZeroTier &&
			inZeroTierHostSubnet(rawIP, h.Env) && !sourceInZeroTierAllowlist(rawIP, h.Env) {
			writeJSONError(w, http.StatusForbidden, "forbidden", "Source ZeroTier tidak ada di allowlist")
			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// withSession memuat session dari cookie per ingress dan menyimpan di context.
// Halaman HTML no-store (kontrak Bab 13).
func (h *Handler) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ing := IngressOf(r)
		ck, err := r.Cookie(session.CookieName(string(ing)))
		if err == nil && ck.Value != "" {
			if sd, err := h.Sessions.Get(r.Context(), ck.Value); err == nil {
				// Session terikat ingress (kontrak 11.6): token publik ke
				// origin ZeroTier dan sebaliknya ditolak.
				if sd.Ingress == string(ing) {
					h.Sessions.Touch(r.Context(), sd.TokenHash)
					ctx := r.Context()
					ctx = context.WithValue(ctx, ctxSession, sd)
					ctx = context.WithValue(ctx, ctxSessionToken, ck.Value)
					r = r.WithContext(ctx)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin guard route admin: session admin wajib. Billing, settings,
// dan rekonsiliasi hanya admin; operator/viewer ditolak 403 (kontrak Bab 13).
func (h *Handler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sd := SessionOf(r)
		if sd == nil || (sd.UserType != "admin" && sd.UserType != "operator" && sd.UserType != "viewer") {
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		if sd.UserType != "admin" {
			writeJSONError(w, http.StatusForbidden, "forbidden", "Hanya admin yang boleh membuka halaman billing")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// csrfOK memverifikasi token CSRF yang dikirim form: token harus sama dengan
// token turunan session (HMAC-SHA256 dari token session, kontrak 16.4).
// Hash SHA-256 token yang DIKIRIM dibandingkan dengan hash tersimpan di
// session, constant-time. Sebelum 2026-12-26 fungsi ini salah: nilai
// `submitted` tidak pernah dibandingkan sehingga nilai _csrf asing apa pun
// yang tidak kosong lolos.
func csrfOK(sd *session.Data, sessionToken, submitted string) bool {
	if submitted == "" || sd == nil || sessionToken == "" {
		return false
	}
	given := support.SHA256Hex(submitted)
	return subtle.ConstantTimeCompare([]byte(sd.CSRFHash), []byte(given)) == 1
}

// withCSRF memverifikasi token CSRF untuk POST form admin dan portal.
// Webhook, cron, dan API publik dikecualikan (signature/token sendiri).
func (h *Handler) withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			sd := SessionOf(r)
			path := r.URL.Path
			needsCSRF := (strings.HasPrefix(path, "/admin/") || strings.HasPrefix(path, "/portal/")) &&
				path != "/admin/login" && path != "/portal/login"
			if needsCSRF {
				if sd == nil {
					if isFormPost(path) {
						http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
						return
					}
					writeJSONError(w, http.StatusForbidden, "forbidden", "Sesi tidak ditemukan")
					return
				}
				token := r.FormValue("_csrf")
				if token == "" {
					token = r.Header.Get("X-CSRF-Token")
				}
				if !csrfOK(sd, SessionTokenOf(r), token) {
					writeJSONError(w, http.StatusForbidden, "csrf", "Token CSRF tidak valid")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isFormPost(path string) bool {
	return true // semua POST admin/portal berupa form
}

// rateLimit memakai tabel rate_limits dengan jendela tetap (§16.1).
// Melebihi batas menjawab 429 + Retry-After detik sampai jendela berikutnya.
func (h *Handler) rateLimit(bucketKey string, limit int, window time.Duration) bool {
	now := support.Now()
	windowStart := now.Truncate(window)
	ws := support.FormatWaktu(windowStart)
	exp := support.FormatWaktu(windowStart.Add(window))
	if _, err := h.DB.Write.Exec(`INSERT INTO rate_limits(bucket_key,window_start,count,expires_at)
                VALUES(?,?,1,?)
                ON CONFLICT(bucket_key,window_start) DO UPDATE SET count = count + 1`,
		bucketKey, ws, exp); err != nil {
		// Gagal database jangan memblokir semua request; izinkan dan catat.
		return true
	}
	var count int
	_ = h.DB.Read.QueryRow(`SELECT count FROM rate_limits WHERE bucket_key=? AND window_start=?`,
		bucketKey, ws).Scan(&count)
	return count <= limit
}

// rateLimited menjawab 429 + Retry-After.
func (h *Handler) rateLimited(w http.ResponseWriter, window time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
	writeJSONError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan, coba lagi nanti")
}

// writeJSONError format error umum Lampiran A.1.
func writeJSONError(w http.ResponseWriter, status int, errCode, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":%q,"message":%q}`, errCode, message)
}

// writeJSON menulis JSON sukses.
func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// setFlash menyetel flash message singkat via cookie (dibaca dan dihapus
// oleh render halaman berikutnya).
func (h *Handler) setFlash(w http.ResponseWriter, kind, msg string) {
	http.SetCookie(w, &http.Cookie{
		Name: "billas_flash_" + kind, Value: url.QueryEscape(msg),
		Path: "/", MaxAge: 30, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// readFlash membaca dan menghapus flash cookie dari request.
func readFlash(r *http.Request) (string, string) {
	out := map[string]string{}
	for _, kind := range []string{"ok", "err"} {
		if ck, err := r.Cookie("billas_flash_" + kind); err == nil {
			if v, err := url.QueryUnescape(ck.Value); err == nil {
				out[kind] = v
			}
		}
	}
	return out["ok"], out["err"]
}

// guardNodaraRead flag Nodara ON + session admin/operator/viewer (kontrak
// Bab 13: route baca Modul 11 untuk 3 role; pelanggan ditolak).
func (h *Handler) guardNodaraRead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.Env.FeatureNodara {
			h.nodaraForbidden(w, r, "Modul Nodara-NMS OFF (FEATURE_NODARA=false)")
			return
		}
		sd := SessionOf(r)
		if sd == nil || (sd.UserType != "admin" && sd.UserType != "operator" && sd.UserType != "viewer") {
			if wantsJSON(r) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Login admin, operator, atau viewer wajib")
			} else {
				http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guardNodaraAdmin hanya admin (route tulis, export/import, notifikasi,
// backup router, dan lisensi).
func (h *Handler) guardNodaraAdmin(next http.Handler) http.Handler {
	return h.guardNodaraRead(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sd := SessionOf(r); sd == nil || sd.UserType != "admin" {
			h.nodaraForbidden(w, r, "Hanya admin yang berkuasa di route ini (operator/viewer terbatas)")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// guardNodaraOperator admin atau operator: ping manual, link/lepas ONU, dan
// reboot ONU berflag (kontrak Bab 13 dan keputusan tertutup #22).
func (h *Handler) guardNodaraOperator(next http.Handler) http.Handler {
	return h.guardNodaraRead(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sd := SessionOf(r); sd == nil || (sd.UserType != "admin" && sd.UserType != "operator") {
			h.nodaraForbidden(w, r, "Viewer tidak punya kuasa tulis Modul 11")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// nodaraForbidden jawaban 403 seragam JSON atau HTML.
func (h *Handler) nodaraForbidden(w http.ResponseWriter, r *http.Request, msg string) {
	if wantsJSON(r) {
		writeJSONError(w, http.StatusForbidden, "forbidden", msg)
		return
	}
	d := h.basePage(r, "Terlarang")
	d.Data = map[string]any{"Status": http.StatusForbidden, "Message": msg}
	h.render(w, r, http.StatusForbidden, "public/error.html", d)
}

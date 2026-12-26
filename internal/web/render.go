// Package web: embed template + static, FuncMap §15.1, dan renderer SSR.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/qris"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

//go:embed templates
var templateFS embed.FS

//go:embed static
var StaticFS embed.FS

// FileServerFS melayani subfolder static dari embed.
func FileServerFS(f embed.FS) http.Handler {
	sub, err := fs.Sub(f, "static")
	if err != nil {
		panic(err)
	}
	// Cache header static public, max-age=86400 (kontrak Bab 13).
	return cacheOneDay(http.FileServer(http.FS(sub)))
}

func cacheOneDay(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		next.ServeHTTP(w, r)
	})
}

// PageData adalah data standar setiap halaman.
type PageData struct {
	Title     string
	Brand     string
	WifiBrand string
	IsAdmin   bool
	Session   *session.Data
	CSRFToken string
	FlashOK   string
	FlashErr  string
	Year      int
	// ZeroTierLabel tampil saat flag ZeroTier ON (kontrak 15.1).
	ZeroTierLabel string
	// EnvBurstCalc menyembunyikan menu BurstCalc saat flag OFF (kontrak 15.1).
	EnvBurstCalc bool
	// EnvNodara menu Modul 11 (dipakai fase monitoring).
	EnvNodara bool
	// EnvSimulator / EnvAPITester menu Modul 6/7 (sembunyi saat flag OFF).
	EnvSimulator bool
	EnvAPITester bool
	// PageScript nama file JS halaman (kontrak path static Bab 13).
	PageScript string
	Data       any
}

// Renderer mem-parse dan menjalankan template.
type Renderer struct {
	env       map[string]*template.Template
	brand     string
	wifiBrand string
}

// NewRenderer mem-parse seluruh halaman sekali saat boot.
func NewRenderer(brand, wifiBrand string) (*Renderer, error) {
	r := &Renderer{env: map[string]*template.Template{}, brand: brand, wifiBrand: wifiBrand}
	pages := []string{
		"public/portal.html", "public/voucher.html",
		"customer/login.html", "customer/check.html", "customer/invoice.html",
		"customer/payment_status.html", "customer/account.html", "customer/qris_unique.html",
		"admin/login.html", "admin/dashboard.html", "admin/customers.html",
		"admin/packages.html", "admin/routers.html", "admin/invoices.html",
		"admin/vouchers.html", "admin/analytics.html", "admin/reconciliation.html",
		"admin/qris_reconciliation.html", "admin/settings.html", "admin/users.html",
		"admin/burst.html", "admin/burst_journal.html",
		"admin/simulator.html", "admin/api_tester.html",
		// Modul 11 Nodara-NMS (Bab 15.2).
		"admin/nodara.html", "admin/nodara_nodes.html", "admin/nodara_customers.html",
		"admin/nodara_customer_detail.html", "admin/nodara_events.html",
		"admin/nodara_devices.html", "admin/nodara_olts.html", "admin/nodara_olt_detail.html",
		"admin/nodara_onus.html", "admin/nodara_onu_detail.html", "admin/nodara_endpoints.html",
		"admin/nodara_backups.html", "admin/nodara_license.html",
		"admin/nodara_notifications.html", "admin/nodara_import.html", "admin/nodara_scan.html",
		"wifi/portal.html", "wifi/payment.html", "wifi/voucher.html",
		"public/error.html",
	}
	funcs := r.funcMap()
	for _, p := range pages {
		t, err := template.New("layout.html").Funcs(funcs).
			ParseFS(templateFS,
				"templates/layout.html",
				"templates/partials/*.html",
				"templates/"+p)
		if err != nil {
			return nil, err
		}
		r.env[p] = t
	}
	return r, nil
}

// funcMap FuncMap wajib §15.1: rupiah, tanggal, tanggalWaktu, csrfField,
// selected, checked, poster. Format Rupiah dan tanggal ditest dengan tabel.
func (r *Renderer) funcMap() template.FuncMap {
	return template.FuncMap{
		"rupiah": func(n int64) string { return support.Rupiah(n) },
		"tanggal": func(s string) string {
			return support.TanggalIndoStr(s)
		},
		"tanggalWaktu": func(s string) string {
			return support.TanggalWaktuIndoStr(s)
		},
		"csrfField": func(token string) template.HTML {
			if token == "" {
				return ""
			}
			// template.HTML hanya untuk input hidden yang nilainya dikontrol
			// server (kontrak 15.1); alasannya dicatat di sini.
			return template.HTML(`<input type="hidden" name="_csrf" value="` + token + `">`)
		},
		"selected": func(v, want string) template.HTML {
			if v == want {
				return template.HTML(` selected`)
			}
			return ""
		},
		"checked": func(b bool) template.HTML {
			if b {
				return template.HTML(` checked`)
			}
			return ""
		},
		"poster": func(p *qris.PosterData) bool {
			return p != nil && p.Show
		},
		"add":       func(a, b int) int { return a + b },
		"hasPrefix": func(s, prefix string) bool { return strings.HasPrefix(s, prefix) },
	}
}

// Render menjalankan 1 halaman ke w.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data *PageData) error {
	t, ok := r.env[page]
	if !ok {
		http.Error(w, "template tidak dikenal: "+page, http.StatusInternalServerError)
		return nil
	}
	if data.Brand == "" {
		data.Brand = r.brand
	}
	if data.WifiBrand == "" {
		data.WifiBrand = r.wifiBrand
	}
	if data.Year == 0 {
		data.Year = support.Now().Year()
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	return t.ExecuteTemplate(w, "layout.html", data)
}

// PosterHTML mengembalikan true bila poster harus dirender (bukan QR polos).
func PosterHTML(p *qris.PosterData) bool {
	return p != nil && p.Show && strings.HasPrefix(p.QRDataURI, "data:image/png;base64,")
}

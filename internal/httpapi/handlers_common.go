package httpapi

import (
	"net/http"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/session"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/web"
)

// basePage menyusun PageData standar dari request: brand, session, CSRF,
// flash, dan label ZeroTier saat flag ON (kontrak 15.1).
func (h *Handler) basePage(r *http.Request, title string) *web.PageData {
	sd := SessionOf(r)
	ok, errF := readFlash(r)
	csrf := ""
	if sd != nil && SessionTokenOf(r) != "" {
		csrf = support.CSRFTokenDerive(SessionTokenOf(r))
	}
	label := ""
	if h.Env.FeatureZeroTier {
		label = "ZeroTier remote: test, belum terverifikasi"
	}
	return &web.PageData{
		EnvBurstCalc:  h.Env.FeatureBurstCalc,
		EnvNodara:     h.Env.FeatureNodara,
		EnvSimulator:  h.Env.FeatureWebhookSimulator,
		EnvAPITester:  h.Env.FeatureAPITester,
		Title:         title,
		Brand:         h.Env.PosterBrand,
		WifiBrand:     h.Env.WifiBrandName,
		IsAdmin:       sd != nil && (sd.UserType == "admin" || sd.UserType == "operator" || sd.UserType == "viewer"),
		Session:       sd,
		CSRFToken:     csrf,
		FlashOK:       ok,
		FlashErr:      errF,
		ZeroTierLabel: label,
	}
}

// render merender halaman dengan status.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, page string, data *web.PageData) {
	if err := h.Render.Render(w, status, page, data); err != nil {
		h.logError(r, "render: "+err.Error())
	}
}

// renderError halaman error publik dengan pesan aman.
func (h *Handler) renderError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	d := h.basePage(r, "Tidak ditemukan")
	d.Data = map[string]any{"Status": status, "Message": msg}
	h.render(w, r, status, "public/error.html", d)
}

// parseForm memanggil ParseForm sekali dengan pesan aman saat gagal.
func (h *Handler) parseForm(w http.ResponseWriter, r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "Form tidak bisa dibaca")
		return err
	}
	return nil
}

// flashRedirect menyetel flash dan redirect; pesan error aman ditampilkan
// dan nilai isian admin tidak diosongkan otomatis (kontrak Bab 13).
func (h *Handler) flashRedirect(w http.ResponseWriter, r *http.Request, back string, err error) {
	if err != nil {
		h.setFlash(w, "err", err.Error())
	} else {
		h.setFlash(w, "ok", "Berhasil")
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// sessionCookieName nama cookie session untuk ingress tersebut.
func sessionCookieName(ing Ingress) string {
	return session.CookieName(string(ing))
}

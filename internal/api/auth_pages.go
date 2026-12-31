// Halaman login dan logout.
package api

import (
	"fmt"
	"net/http"

	"github.com/clustermaster/clustermaster/internal/i18n"
)

// pageLogin menampilkan formulir login sederhana (tanpa layout aplikasi agar
// bisa diakses sebelum sesi ada).
func (s *Server) pageLogin(w http.ResponseWriter, r *http.Request) {
	// Sudah login: langsung ke dashboard.
	if sess := currentSession(r); sess != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	lang := s.lang()
	data := map[string]any{
		"Title":    i18n.T(lang, "auth.login_title"),
		"Sub":      i18n.T(lang, "auth.login_sub"),
		"Username": i18n.T(lang, "auth.username"),
		"Password": i18n.T(lang, "auth.password"),
		"SignIn":   i18n.T(lang, "auth.sign_in"),
		"Theme":    s.theme(),
		"Lang":     lang,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	out, err := s.ui.RenderStandalone(lang, "login-shell", data)
	if err != nil {
		// Fallback minimal bila template gagal dimuat.
		_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><title>%s</title><link rel="stylesheet" href="/static/app.css"></head><body class="mesh grid min-h-screen place-items-center p-6"><form id="login-form" class="card w-full max-w-sm space-y-3 p-6"><h1 class="text-base font-semibold text-white">%s</h1><input class="input" name="username" placeholder="%s" required><input class="input" name="password" type="password" placeholder="%s" required><button class="btn btn-primary w-full" type="submit">%s</button></form></body></html>`,
			lang, data["Title"], data["Title"], data["Username"], data["Password"], data["SignIn"])
		return
	}
	_, _ = w.Write(out)
}

// pageSetup menampilkan wizard pembuatan admin pertama.
func (s *Server) pageSetup(w http.ResponseWriter, r *http.Request) {
	if s.eng.AuthRequired() {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	lang := s.lang()
	data := map[string]any{"Title": i18n.T(lang, "auth.setup_title"), "Sub": i18n.T(lang, "auth.setup_sub"), "Username": i18n.T(lang, "auth.username"), "Password": i18n.T(lang, "auth.password"), "Confirm": i18n.T(lang, "auth.confirm_password"), "Create": i18n.T(lang, "auth.create_admin"), "Theme": s.theme(), "Lang": lang}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	out, err := s.ui.RenderStandalone(lang, "setup-shell", data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(out)
}

// pageLogout menghapus sesi lalu mengarahkan ke halaman login.
func (s *Server) pageLogout(w http.ResponseWriter, r *http.Request) {
	s.eng.Logout(sessionToken(r))
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

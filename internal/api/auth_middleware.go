// Middleware autentikasi & otorisasi untuk seluruh handler.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/clustermaster/clustermaster/internal/auth"
)

// sessionCookie adalah nama cookie sesi.
const sessionCookie = "cm_session"

// ctxUserKey adalah kunci context untuk sesi yang login.
type ctxUserKey struct{}

// currentSession mengambil sesi dari context (nil bila anonim).
func currentSession(r *http.Request) *auth.Session {
	if v, ok := r.Context().Value(ctxUserKey{}).(*auth.Session); ok {
		return v
	}
	return nil
}

// isAdmin melaporkan apakah permintaan berasal dari admin.
func isAdmin(r *http.Request) bool {
	s := currentSession(r)
	return s != nil && s.Role == auth.RoleAdmin
}

// sessionToken membaca token dari cookie atau header Authorization Bearer.
func sessionToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		return c.Value
	}
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// authMiddleware melindungi handler bila autentikasi aktif.
//
// Aturan:
//   - Tanpa pengguna terdaftar: semua boleh (instalasi baru tetap terbuka).
//   - Bila ada pengguna: semua rute wajib login kecuali halaman/endpoint login,
//     aset statis, dan health/metrics.
//   - Peran viewer hanya boleh membaca: metode selain GET/HEAD ditolak 403.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.eng.AuthRequired() {
			if r.URL.Path == "/setup" || r.URL.Path == "/api/auth/setup" || isAuthExempt(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusPreconditionRequired, errors.New("admin pertama wajib dibuat di /setup"))
				return
			}
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		// Pengecualian: aset statis, login/logout, health, metrics.
		if isAuthExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		token := sessionToken(r)
		sess, ok := s.eng.SessionUser(token)
		if !ok {
			// API membalas 401 JSON; halaman diarahkan ke /login.
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusUnauthorized, errUnauthorized())
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		// Viewer tidak boleh mengubah apa pun.
		if sess.Role != auth.RoleAdmin && r.Method != http.MethodGet && r.Method != http.MethodHead {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusForbidden, errForbidden())
				return
			}
			http.Error(w, msgForbidden(), http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey{}, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// isAuthExempt melaporkan rute yang tidak memerlukan sesi.
func isAuthExempt(path string) bool {
	if strings.HasPrefix(path, "/static/") {
		return true
	}
	switch path {
	case "/login", "/setup", "/logout", "/healthz", "/readyz", "/metrics":
		return true
	// Endpoint autentikasi harus dapat diakses sebelum sesi ada.
	case "/api/auth/login", "/api/auth/setup", "/api/auth/logout", "/api/auth/me", "/api/auth/config":
		return true
	}
	return false
}

// apiWhoAmI mengembalikan sesi saat ini (atau null bila anonim).
// GET /api/auth/me
func (s *Server) apiWhoAmI(w http.ResponseWriter, r *http.Request) {
	sess := currentSession(r)
	// Route ini dikecualikan dari middleware, jadi validasi token di sini.
	if sess == nil {
		if token := sessionToken(r); token != "" {
			if s2, ok := s.eng.SessionUser(token); ok {
				sess = s2
			}
		}
	}
	if sess == nil {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      sess.Username,
		"role":          sess.Role,
	})
}

// apiLogin memproses login dan memasang cookie sesi.
// POST /api/auth/login  {"username":"...","password":"..."}
func (s *Server) apiSetup(w http.ResponseWriter, r *http.Request) {
	if s.eng.AuthRequired() {
		writeError(w, http.StatusConflict, errors.New("admin sudah dibuat"))
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Confirm  string `json:"confirm_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidBody())
		return
	}
	if in.Password != in.Confirm {
		writeError(w, http.StatusBadRequest, errors.New("konfirmasi password tidak cocok"))
		return
	}
	if _, err := s.eng.CreateUser(in.Username, in.Password, auth.RoleAdmin); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"created": true, "redirect": "/login"})
}

func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidBody())
		return
	}
	sess, err := s.eng.Login(in.Username, in.Password)
	if err != nil {
		ae := auditEntryFor(r, "login", "", "", in.Username, false, err.Error())
		ae.Actor = in.Username + " (gagal)"
		s.eng.RecordAudit(ae)
		writeError(w, http.StatusUnauthorized, errLoginFailed())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: sess.Token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(auth.SessionTTL.Seconds()),
	})
	// Saat login berhasil, context belum memuat sesi: set aktor eksplisit.
	ae := auditEntryFor(r, "login", "", "", sess.Username, true, "")
	ae.Actor = sess.Username
	s.eng.RecordAudit(ae)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true, "username": sess.Username, "role": sess.Role,
	})
}

// apiLogout menghapus sesi dan cookie.
// POST /api/auth/logout
func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	s.eng.Logout(token)
	if sess := currentSession(r); sess != nil {
		ae := auditEntryFor(r, "logout", "", "", sess.Username, true, "")
		ae.Actor = sess.Username
		s.eng.RecordAudit(ae)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

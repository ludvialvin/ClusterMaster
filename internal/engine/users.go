// Manajemen pengguna & sesi login pada Engine.
package engine

import (
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/auth"
)

// AuthRequired melaporkan apakah autentikasi aktif. Autentikasi aktif begitu
// ada minimal satu akun pengguna; instalasi baru tanpa akun tetap terbuka agar
// tidak terkunci sebelum admin pertama dibuat.
func (e *Engine) AuthRequired() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.st.Users) > 0
}

// ListUsers mengembalikan daftar pengguna tanpa hash password.
func (e *Engine) ListUsers() []auth.User {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]auth.User, 0, len(e.st.Users))
	for _, u := range e.st.Users {
		if u == nil {
			continue
		}
		out = append(out, auth.User{Username: u.Username, Role: u.Role, Permissions: append([]string(nil), u.Permissions...), ClusterIDs: append([]string(nil), u.ClusterIDs...), TenantID: u.TenantID, CreatedAt: u.CreatedAt})
	}
	return out
}

// CreateUser menambahkan akun baru.
func (e *Engine) CreateUser(username, password, role string) (*auth.User, error) {
	username = strings.TrimSpace(username)
	if err := auth.ValidateUsername(username); err != nil {
		return nil, e.errfT("err.user_invalid", err.Error())
	}
	if !auth.ValidRole(role) {
		role = auth.RoleViewer
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, e.errfT("err.password_invalid", err.Error())
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	for _, u := range e.st.Users {
		if strings.EqualFold(u.Username, username) {
			return nil, e.errfT("err.user_taken", username)
		}
	}
	u := &auth.User{Username: username, PasswordHash: hash, Role: role, CreatedAt: time.Now()}
	e.st.Users = append(e.st.Users, u)
	e.saveLocked()
	return &auth.User{Username: u.Username, Role: u.Role, Permissions: append([]string(nil), u.Permissions...), ClusterIDs: append([]string(nil), u.ClusterIDs...), TenantID: u.TenantID, CreatedAt: u.CreatedAt}, nil
}

// UpdateUser mengubah peran dan/atau password pengguna.
func (e *Engine) UpdateUserAccess(username string, permissions, clusterIDs []string) (*auth.User, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	u := e.findUserLocked(username)
	if u == nil {
		return nil, e.errfT("err.user_not_found", username)
	}
	u.Permissions = append([]string(nil), permissions...)
	u.ClusterIDs = append([]string(nil), clusterIDs...)
	e.saveLocked()
	return &auth.User{Username: u.Username, Role: u.Role, Permissions: append([]string(nil), u.Permissions...), ClusterIDs: append([]string(nil), u.ClusterIDs...), TenantID: u.TenantID, CreatedAt: u.CreatedAt}, nil
}

func (e *Engine) UpdateUser(username, password, role string) (*auth.User, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	u := e.findUserLocked(username)
	if u == nil {
		return nil, e.errfT("err.user_not_found", username)
	}
	if strings.TrimSpace(password) != "" {
		hash, err := auth.HashPassword(password)
		if err != nil {
			return nil, e.errfT("err.password_invalid", err.Error())
		}
		u.PasswordHash = hash
		// Password berubah: cabut semua sesi pengguna ini.
		e.dropSessionsLocked(username)
	}
	if strings.TrimSpace(role) != "" {
		if !auth.ValidRole(role) {
			return nil, e.errfT("err.role_invalid", role)
		}
		u.Role = role
	}
	e.saveLocked()
	return &auth.User{Username: u.Username, Role: u.Role, Permissions: append([]string(nil), u.Permissions...), ClusterIDs: append([]string(nil), u.ClusterIDs...), TenantID: u.TenantID, CreatedAt: u.CreatedAt}, nil
}

// DeleteUser menghapus pengguna beserta sesinya.
func (e *Engine) DeleteUser(username string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, u := range e.st.Users {
		if strings.EqualFold(u.Username, username) {
			if len(e.st.Users) == 1 && u.Role == auth.RoleAdmin {
				return e.errT("err.last_admin")
			}
			e.st.Users = append(e.st.Users[:i], e.st.Users[i+1:]...)
			e.dropSessionsLocked(username)
			e.saveLocked()
			return nil
		}
	}
	return e.errfT("err.user_not_found", username)
}

// findUserLocked mencari pengguna (harus dengan lock dipegang).
func (e *Engine) findUserLocked(username string) *auth.User {
	for _, u := range e.st.Users {
		if strings.EqualFold(u.Username, username) {
			return u
		}
	}
	return nil
}

// dropSessionsLocked menghapus semua sesi milik satu pengguna.
func (e *Engine) dropSessionsLocked(username string) {
	kept := e.st.Sessions[:0]
	for _, s := range e.st.Sessions {
		if !strings.EqualFold(s.Username, username) {
			kept = append(kept, s)
		}
	}
	e.st.Sessions = kept
}

// Login memverifikasi kredensial dan mengembalikan sesi baru.
func (e *Engine) Login(username, password string) (*auth.Session, error) {
	username = strings.TrimSpace(username)
	e.mu.Lock()
	defer e.mu.Unlock()

	u := e.findUserLocked(username)
	// Tetap jalankan bcrypt walau pengguna tidak ada agar waktu respons serupa
	// dan tidak membocorkan keberadaan akun.
	if u == nil {
		auth.CheckPassword("$2a$10$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456", password)
		return nil, e.errT("err.login_invalid")
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		return nil, e.errT("err.login_invalid")
	}
	token, err := auth.NewToken()
	if err != nil {
		return nil, err
	}
	s := &auth.Session{
		Token: token, Username: u.Username, Role: u.Role, TenantID: u.TenantID,
		Permissions: append([]string(nil), u.Permissions...), ClusterIDs: append([]string(nil), u.ClusterIDs...),
		ExpiresAt: time.Now().Add(auth.SessionTTL),
	}
	e.st.Sessions = append(e.st.Sessions, s)
	e.pruneSessionsLocked()
	e.saveLocked()
	return s, nil
}

// SessionUser memvalidasi token sesi dan mengembalikan pengguna pemiliknya.
func (e *Engine) SessionUser(token string) (*auth.Session, bool) {
	if strings.TrimSpace(token) == "" {
		return nil, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	for _, s := range e.st.Sessions {
		if s.Token != token {
			continue
		}
		if now.After(s.ExpiresAt) {
			return nil, false
		}
		// Perbarui peran dari user (bisa berubah) dan geser masa berlaku.
		if u := e.findUserLocked(s.Username); u != nil {
			s.Role = u.Role
		}
		s.ExpiresAt = now.Add(auth.SessionTTL)
		var permissions, clusterIDs []string
		tenantID := ""
		if u := e.findUserLocked(s.Username); u != nil {
			permissions, clusterIDs, tenantID = u.Permissions, u.ClusterIDs, u.TenantID
		}
		return &auth.Session{Token: s.Token, Username: s.Username, Role: s.Role, Permissions: append([]string(nil), permissions...), ClusterIDs: append([]string(nil), clusterIDs...), TenantID: tenantID, ExpiresAt: s.ExpiresAt}, true
	}
	return nil, false
}

// Logout menghapus sesi berdasarkan token.
func (e *Engine) Logout(token string) {
	if strings.TrimSpace(token) == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := e.st.Sessions[:0]
	for _, s := range e.st.Sessions {
		if s.Token != token {
			kept = append(kept, s)
		}
	}
	e.st.Sessions = kept
	e.saveLocked()
}

// pruneSessionsLocked membuang sesi kedaluwarsa.
func (e *Engine) pruneSessionsLocked() {
	now := time.Now()
	kept := e.st.Sessions[:0]
	for _, s := range e.st.Sessions {
		if now.Before(s.ExpiresAt) {
			kept = append(kept, s)
		}
	}
	e.st.Sessions = kept
}

// EnsureAdmin membuat akun admin awal bila belum ada pengguna sama sekali.
// Dipakai saat start dari flag/env agar operator bisa masuk pertama kali.
func (e *Engine) EnsureAdmin(username, password string) error {
	if strings.TrimSpace(username) == "" || strings.TrimSpace(password) == "" {
		return nil
	}
	e.mu.Lock()
	if len(e.st.Users) > 0 {
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()
	_, err := e.CreateUser(username, password, auth.RoleAdmin)
	return err
}

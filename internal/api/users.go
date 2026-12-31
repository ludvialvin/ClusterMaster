// Endpoint manajemen pengguna (khusus admin).
package api

import (
	"net/http"

	"github.com/clustermaster/clustermaster/internal/auth"
)

// requireAdmin menolak permintaan non-admin dengan 403.
// Mengembalikan true bila permintaan boleh lanjut.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if !s.eng.AuthRequired() {
		return true
	}
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, errForbidden())
		return false
	}
	return true
}

// apiListUsers mengembalikan daftar pengguna (tanpa hash password).
// GET /api/users
func (s *Server) apiListUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": s.eng.ListUsers()})
}

// apiCreateUser membuat akun pengguna baru.
// POST /api/users  {"username":"...","password":"...","role":"admin|viewer"}
func (s *Server) apiCreateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Username    string   `json:"username"`
		Password    string   `json:"password"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
		ClusterIDs  []string `json:"cluster_ids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	u, err := s.eng.CreateUser(in.Username, in.Password, in.Role)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	if in.Permissions != nil || in.ClusterIDs != nil {
		if u, err = s.eng.UpdateUserAccess(u.Username, in.Permissions, in.ClusterIDs); err != nil {
			writeError(w, errorStatus(err), err)
			return
		}
	}
	s.eng.RecordAudit(auditEntryFor(r, "user_create", "", "", u.Username+" ("+u.Role+")", true, ""))
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

// apiUpdateUser mengubah password dan/atau peran pengguna.
// PUT /api/users/{username}
func (s *Server) apiUpdateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Password    string   `json:"password"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
		ClusterIDs  []string `json:"cluster_ids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	u, err := s.eng.UpdateUser(r.PathValue("username"), in.Password, in.Role)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	s.eng.RecordAudit(auditEntryFor(r, "user_update", "", "", u.Username+" ("+u.Role+")", true, ""))
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// apiUpdateUserAccess mengubah permission dan scope cluster pengguna.
func (s *Server) apiUpdateUserAccess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Permissions []string `json:"permissions"`
		ClusterIDs  []string `json:"cluster_ids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	u, err := s.eng.UpdateUserAccess(r.PathValue("username"), in.Permissions, in.ClusterIDs)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// apiDeleteUser menghapus pengguna.
// DELETE /api/users/{username}
func (s *Server) apiDeleteUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	username := r.PathValue("username")
	if err := s.eng.DeleteUser(username); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	s.eng.RecordAudit(auditEntryFor(r, "user_delete", "", "", username, true, ""))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// apiAuthConfig mengembalikan status autentikasi untuk UI (tanpa data sensitif).
// GET /api/auth/config
func (s *Server) apiAuthConfig(w http.ResponseWriter, r *http.Request) {
	sess := currentSession(r)
	// Route ini dikecualikan dari middleware: validasi token langsung.
	if sess == nil {
		if token := sessionToken(r); token != "" {
			if s2, ok := s.eng.SessionUser(token); ok {
				sess = s2
			}
		}
	}
	out := map[string]any{
		"required": s.eng.AuthRequired(),
	}
	if sess != nil {
		out["username"] = sess.Username
		out["role"] = sess.Role
		out["authenticated"] = true
	} else {
		out["authenticated"] = false
	}
	writeJSON(w, http.StatusOK, out)
}

var _ = auth.RoleAdmin

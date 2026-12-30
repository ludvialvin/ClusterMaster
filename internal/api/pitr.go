// Endpoint point-in-time recovery.
package api

import (
	"errors"
	"net/http"

	"github.com/clustermaster/clustermaster/internal/engine"
)

// apiPITRPosition mengembalikan posisi binlog cluster saat ini.
// GET /api/clusters/{id}/pitr
func (s *Server) apiPITRPosition(w http.ResponseWriter, r *http.Request) {
	info := s.eng.PITRPosition(r.PathValue("id"), r.URL.Query().Get("node"))
	if info == nil {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pitr": info})
}

// apiPITRGuidance mengembalikan langkah restore PITR untuk sebuah backup.
// GET /api/backups/{id}/pitr?until=YYYY-MM-DD%20HH:MM:SS
func (s *Server) apiPITRGuidance(w http.ResponseWriter, r *http.Request) {
	b := s.eng.GetBackup(r.PathValue("id"))
	if b == nil {
		writeError(w, http.StatusNotFound, errors.New("backup tidak ditemukan"))
		return
	}
	until := r.URL.Query().Get("until")
	steps := engine.PITRGuidance(b, until)
	writeJSON(w, http.StatusOK, map[string]any{
		"backup_id": b.ID,
		"has_pitr":  b.HasPITR(),
		"until":     until,
		"steps":     steps,
	})
}

// Endpoint status failover.
package api

import (
	"errors"
	"net/http"
)

// apiFailoverStatus mengembalikan status failover semua cluster yang relevan.
// GET /api/failover
func (s *Server) apiFailoverStatus(w http.ResponseWriter, r *http.Request) {
	list := s.eng.ListFailoverStatus()
	writeJSON(w, http.StatusOK, map[string]any{"failover": list})
}

// apiClusterFailoverStatus mengembalikan status failover satu cluster.
// GET /api/clusters/{id}/failover
func (s *Server) apiClusterFailoverStatus(w http.ResponseWriter, r *http.Request) {
	st := s.eng.FailoverStatus(r.PathValue("id"))
	if st == nil {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"failover": st})
}

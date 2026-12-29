// Endpoint riwayat query console.
package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// apiQueryHistory mengembalikan riwayat query console.
// GET /api/query-history?cluster={id}&limit={n}
func (s *Server) apiQueryHistory(w http.ResponseWriter, r *http.Request) {
	clusterID := strings.TrimSpace(r.URL.Query().Get("cluster"))
	limit := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	items := s.eng.QueryHistory(limit)
	if clusterID != "" {
		filtered := make([]model.QueryHistoryItem, 0, len(items))
		for _, it := range items {
			if it.ClusterID == clusterID {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	if items == nil {
		items = []model.QueryHistoryItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": items})
}

// apiClearQueryHistory mengosongkan riwayat query console.
// DELETE /api/query-history
func (s *Server) apiClearQueryHistory(w http.ResponseWriter, r *http.Request) {
	s.eng.ClearQueryHistory()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// queryHistoryForCluster mengambil riwayat untuk satu cluster, maksimal 10.
func (s *Server) queryHistoryForCluster(clusterID string) []model.QueryHistoryItem {
	all := s.eng.QueryHistory(50)
	out := make([]model.QueryHistoryItem, 0, 10)
	for _, it := range all {
		if it.ClusterID != clusterID {
			continue
		}
		out = append(out, it)
		if len(out) >= 10 {
			break
		}
	}
	return out
}

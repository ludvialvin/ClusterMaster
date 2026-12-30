// Endpoint audit log.
package api

import (
	"net/http"
	"strconv"
	"strings"
)

// apiAuditList mengembalikan catatan audit (terbaru dulu).
// GET /api/audit?action=query&cluster={id}&failed=1&limit={n}
func (s *Server) apiAuditList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	action := strings.TrimSpace(q.Get("action"))
	clusterID := strings.TrimSpace(q.Get("cluster"))
	onlyFailed := q.Get("failed") == "1" || q.Get("failed") == "true"
	limit := 100
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	entries := s.eng.Audit(action, clusterID, onlyFailed, limit)
	if entries == nil {
		entries = nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"audit": entries})
}

// apiAuditClear mengosongkan audit log.
// DELETE /api/audit
func (s *Server) apiAuditClear(w http.ResponseWriter, r *http.Request) {
	s.eng.ClearAudit()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

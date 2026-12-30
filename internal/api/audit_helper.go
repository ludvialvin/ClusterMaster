// Helper pencatatan audit dari lapisan HTTP.
package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// auditAction mencatat satu aksi pengguna ke audit log. Actor diambil dari
// alamat klien (tanpa autentikasi) sehingga tetap ada jejak asal permintaan.
func (s *Server) auditAction(r *http.Request, action, clusterID, nodeID, summary string, ok bool, err error) {
	entry := model.AuditEntry{
		Action:    action,
		ClusterID: clusterID,
		Summary:   truncateSummary(summary),
		Success:   ok,
		Actor:     clientIP(r),
		IP:        clientIP(r),
	}
	if err != nil {
		entry.Error = err.Error()
	}
	// Lengkapi nama cluster dan node agar catatan mudah dibaca.
	if c := s.eng.GetCluster(clusterID); c != nil {
		entry.Cluster = c.Name
		if nodeID != "" {
			for _, nd := range c.Nodes {
				if nd.ID == nodeID {
					entry.Node = nd.Name
					break
				}
			}
		}
	}
	s.eng.RecordAudit(entry)
}

// auditSimple mencatat aksi tanpa konteks cluster.
func (s *Server) auditSimple(r *http.Request, action, summary string, ok bool, err error) {
	entry := model.AuditEntry{
		Action:  action,
		Summary: truncateSummary(summary),
		Success: ok,
		Actor:   clientIP(r),
		IP:      clientIP(r),
	}
	if err != nil {
		entry.Error = err.Error()
	}
	s.eng.RecordAudit(entry)
}

// truncateSummary memotong ringkasan agar catatan tetap ringkas.
func truncateSummary(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	const max = 200
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// clientIP mengambil alamat klien dari request, menghormati X-Forwarded-For
// bila ada (umum di belakang reverse proxy).
func clientIP(r *http.Request) string {
	if r == nil {
		return "local"
	}
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		first := strings.TrimSpace(strings.Split(fwd, ",")[0])
		if first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if r.RemoteAddr != "" {
			return r.RemoteAddr
		}
		return "local"
	}
	return host
}

// auditActionLabel memberi label aksi untuk tampilan (memakai katalog i18n).
func auditActionLabel(lang, action string) string {
	key := "audit.action." + action
	if v := i18n.T(lang, key); v != key {
		return v
	}
	return action
}

// configChangesSummary merangkum daftar perubahan konfigurasi menjadi teks
// pendek seperti "max_connections=200, wait_timeout=60".
func configChangesSummary(changes []engine.ConfigChange) string {
	if len(changes) == 0 {
		return ""
	}
	parts := make([]string, 0, len(changes))
	for _, ch := range changes {
		parts = append(parts, ch.Name+"="+ch.Value)
	}
	return strings.Join(parts, ", ")
}

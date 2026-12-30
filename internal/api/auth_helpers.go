// Helper pesan error & audit untuk lapisan autentikasi.
package api

import (
	"errors"
	"net/http"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// tr mengembalikan pesan i18n pada bahasa aktif server.
func (s *Server) tr2(key string, args ...any) string {
	return i18n.T(s.lang(), key, args...)
}

func errUnauthorized() error { return errors.New(i18n.T(i18n.Current(), "err.unauthorized")) }
func errForbidden() error    { return errors.New(i18n.T(i18n.Current(), "err.forbidden")) }
func errLoginFailed() error  { return errors.New(i18n.T(i18n.Current(), "err.login_invalid")) }
func errInvalidBody() error  { return errors.New(i18n.T(i18n.Current(), "err.invalid_body")) }
func msgForbidden() string   { return i18n.T(i18n.Current(), "err.forbidden") }

// auditEntryFor membangun entri audit dari request.
func auditEntryFor(r *http.Request, action, clusterID, clusterName, summary string, ok bool, errMsg string) model.AuditEntry {
	e := model.AuditEntry{
		Action:    action,
		ClusterID: clusterID,
		Cluster:   clusterName,
		Summary:   truncateSummary(summary),
		Success:   ok,
		Error:     errMsg,
		Actor:     clientIP(r),
		IP:        clientIP(r),
	}
	if sess := currentSession(r); sess != nil {
		e.Actor = sess.Username
	}
	return e
}

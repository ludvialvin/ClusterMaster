// Health endpoint untuk load balancer dan orkestrator.
package api

import (
	"net/http"
	"strconv"
	"time"
)

// startedAt dipakai /healthz untuk melaporkan uptime proses.
var startedAt = time.Now()

// healthResponse adalah bentuk JSON yang dikembalikan /healthz dan /readyz.
type healthResponse struct {
	Status string `json:"status"`
	Check  string `json:"check"`
	Uptime string `json:"uptime,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// apiHealthz mengembalikan status hidup proses. Selalu 200 selama server bisa
// menjawab; dipakai sebagai probe liveness.
func (s *Server) apiHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status: "ok",
		Check:  "live",
		Uptime: time.Since(startedAt).Round(time.Second).String(),
	})
}

// apiReadyz melaporkan kesiapan menerima trafik. Bila engine belum siap atau
// state tidak dapat dibaca, balas 503 supaya beban tidak dikirim ke instance
// yang belum siap.
func (s *Server) apiReadyz(w http.ResponseWriter, r *http.Request) {
	if s.eng == nil {
		writeJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status: "error",
			Check:  "ready",
			Detail: "engine not initialized",
		})
		return
	}
	st := s.eng.Snapshot()
	if st == nil {
		writeJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status: "error",
			Check:  "ready",
			Detail: "state unavailable",
		})
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{
		Status: "ok",
		Check:  "ready",
		Detail: "clusters=" + strconv.Itoa(len(st.Clusters)),
	})
}

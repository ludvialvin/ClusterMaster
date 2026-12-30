package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/model"
)

// ---------------------------------------------------------------- nodes

func (s *Server) apiListNodes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := s.eng.GetCluster(id)
	if c == nil {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": s.eng.NodeSummaries(id)})
}

func (s *Server) apiNodeDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	nodeID := r.PathValue("nodeID")
	info, err := s.eng.RefreshNodeInfo(id, nodeID)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": info})
}

// ---------------------------------------------------------------- config

func (s *Server) apiGetNodeConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.eng.GetNodeConfig(r.PathValue("id"), r.PathValue("nodeID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "overrides": cfg.Overrides})
}

func (s *Server) apiUpdateNodeConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Changes []engine.ConfigChange `json:"changes"`
		// bentuk alternatif: map langsung
		Values map[string]string `json:"values"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	changes := in.Changes
	for name, val := range in.Values {
		changes = append(changes, engine.ConfigChange{Name: name, Value: val})
	}
	if len(changes) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("tidak ada perubahan yang dikirim"))
		return
	}
	cfg, err := s.eng.UpdateNodeConfig(r.PathValue("id"), r.PathValue("nodeID"), changes)
	s.auditAction(r, "config_update", r.PathValue("id"), r.PathValue("nodeID"),
		configChangesSummary(changes), err == nil, err)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

func (s *Server) apiResetNodeConfig(w http.ResponseWriter, r *http.Request) {
	err := s.eng.ResetNodeConfig(r.PathValue("id"), r.PathValue("nodeID"))
	s.auditAction(r, "config_reset", r.PathValue("id"), r.PathValue("nodeID"),
		"reset configuration overrides", err == nil, err)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- query & switchover

func (s *Server) apiRunQuery(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NodeID    string `json:"node_id"`
		Statement string `json:"statement"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.eng.ExecuteQuery(r.PathValue("id"), in.NodeID, in.Statement)
	s.auditAction(r, "query", r.PathValue("id"), in.NodeID, in.Statement, err == nil, err)
	if err != nil {
		// Batch yang gagal di tengah tetap mengembalikan hasil parsial agar
		// pengguna melihat pernyataan mana yang sudah berhasil.
		if res != nil {
			writeJSON(w, errorStatus(err), map[string]any{
				"error":  err.Error(),
				"result": res,
			})
			return
		}
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) apiSwitchover(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NodeID string `json:"node_id"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.eng.Switchover(r.PathValue("id"), in.NodeID)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

// ---------------------------------------------------------------- backup targets

func (s *Server) apiListTargets(w http.ResponseWriter, r *http.Request) {
	list := s.eng.ListTargets()
	// Jangan pernah mengirim rahasia ke browser, termasuk pada daftar.
	for _, t := range list {
		t.SecretKey = model.Mask(t.SecretKey)
		t.Password = model.Mask(t.Password)
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": list})
}

func (s *Server) apiGetTarget(w http.ResponseWriter, r *http.Request) {
	t := s.eng.GetTarget(r.PathValue("id"))
	if t == nil {
		writeError(w, http.StatusNotFound, errors.New("target tidak ditemukan"))
		return
	}
	// jangan bocorkan secret
	t.SecretKey = model.Mask(t.SecretKey)
	t.Password = model.Mask(t.Password)
	writeJSON(w, http.StatusOK, map[string]any{"target": t})
}

func (s *Server) apiCreateTarget(w http.ResponseWriter, r *http.Request) {
	var in engine.BackupTargetInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Type == "" {
		in.Type = model.BackupTargetLocal
	}
	t, err := s.eng.CreateTarget(in)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	t.SecretKey = model.Mask(t.SecretKey)
	t.Password = model.Mask(t.Password)
	writeJSON(w, http.StatusCreated, map[string]any{"target": t})
}

func (s *Server) apiUpdateTarget(w http.ResponseWriter, r *http.Request) {
	var in engine.BackupTargetInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.eng.UpdateTarget(r.PathValue("id"), in)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	t.SecretKey = model.Mask(t.SecretKey)
	t.Password = model.Mask(t.Password)
	writeJSON(w, http.StatusOK, map[string]any{"target": t})
}

func (s *Server) apiDeleteTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.DeleteTarget(r.PathValue("id")); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- backups & schedules

func (s *Server) apiListBackups(w http.ResponseWriter, r *http.Request) {
	clusterID := r.URL.Query().Get("cluster")
	writeJSON(w, http.StatusOK, map[string]any{"backups": s.eng.ListBackups(clusterID, 100)})
}

func (s *Server) apiRunBackup(w http.ResponseWriter, r *http.Request) {
	var req engine.BackupRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.TargetID) == "" {
		writeError(w, http.StatusBadRequest, errors.New("target_id wajib diisi"))
		return
	}
	job, err := s.eng.RunBackup(r.PathValue("id"), req)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) apiRestoreBackup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClusterID string `json:"cluster_id"`
	}
	_ = readJSON(r, &in)
	job, err := s.eng.RestoreBackup(r.PathValue("id"), in.ClusterID)
	s.auditAction(r, "restore", in.ClusterID, "",
		"restore backup "+r.PathValue("id"), err == nil, err)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) apiListSchedules(w http.ResponseWriter, r *http.Request) {
	list := s.eng.ListSchedules(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"schedules": list})
}

func (s *Server) apiCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var in engine.ScheduleInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sc, err := s.eng.CreateSchedule(r.PathValue("id"), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"schedule": sc})
}

func (s *Server) apiUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	var in engine.ScheduleInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sc, err := s.eng.UpdateSchedule(r.PathValue("id"), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedule": sc})
}

func (s *Server) apiDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.DeleteSchedule(r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// apiRunSchedule menjalankan jadwal backup sekarang (di luar jadwal cron).
func (s *Server) apiRunSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sc := s.eng.GetSchedule(id)
	if sc == nil {
		writeError(w, http.StatusNotFound, errors.New("jadwal tidak ditemukan"))
		return
	}
	if sc.TargetID == "" {
		writeError(w, http.StatusBadRequest, errors.New("jadwal belum punya target"))
		return
	}
	job, err := s.eng.RunBackup(sc.ClusterID, engine.BackupRequest{
		TargetID:  sc.TargetID,
		Databases: sc.Databases,
	})
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

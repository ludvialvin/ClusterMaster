package api

import (
	"net/http"
	"strings"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/ui"
)

// scheduleSummaries mengubah jadwal menjadi ringkasan siap tampil.
func (s *Server) scheduleSummaries(clusterID string) []engine.ScheduleSummary {
	targets := map[string]*model.BackupTarget{}
	for _, t := range s.eng.ListTargets() {
		targets[t.ID] = t
	}
	clusters := map[string]*model.Cluster{}
	for _, c := range s.eng.ListClusters() {
		clusters[c.ID] = c
	}
	list := s.eng.ListSchedules(clusterID)
	out := make([]engine.ScheduleSummary, 0, len(list))
	for _, sc := range list {
		sum := engine.ScheduleSummary{BackupSchedule: sc, HumanCron: engine.HumanCron(sc.Cron)}
		if t, ok := targets[sc.TargetID]; ok {
			sum.TargetName, sum.TargetType = t.Name, t.Type
		}
		if c, ok := clusters[sc.ClusterID]; ok {
			sum.ClusterName = c.Name
		}
		out = append(out, sum)
	}
	return out
}

// pageNodeDetail menampilkan detail satu node: status, konfigurasi, node picker.
func (s *Server) pageNodeDetail(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	nodeID := r.PathValue("nodeID")
	c := s.eng.GetCluster(clusterID)
	if c == nil {
		s.notFoundPage(w, "Cluster tidak ditemukan")
		return
	}
	detail, err := s.eng.LoadClusterDetail(clusterID, false)
	if err != nil {
		s.notFoundPage(w, "Gagal memuat cluster")
		return
	}
	var selected *engine.NodeView
	for i := range detail.NodeViews {
		if detail.NodeViews[i].ID == nodeID {
			selected = &detail.NodeViews[i]
		}
	}
	if selected == nil {
		s.notFoundPage(w, "Node tidak ditemukan")
		return
	}
	if _, err := s.eng.RefreshNodeInfo(clusterID, nodeID); err == nil {
		detail, _ = s.eng.LoadClusterDetail(clusterID, true)
		for i := range detail.NodeViews {
			if detail.NodeViews[i].ID == nodeID {
				selected = &detail.NodeViews[i]
			}
		}
	}
	cfg, cfgErr := s.eng.GetNodeConfig(clusterID, nodeID)
	data := map[string]any{
		"Cluster": c,
		"Node":    selected,
		"Config":  cfg,
		"ConfigError": func() string {
			if cfgErr != nil {
				return cfgErr.Error()
			}
			return ""
		}(),
		"Nodes":      detail.NodeViews,
		"CanPromote": selected.CanBePrimary,
	}
	s.render(w, r, http.StatusOK, "node", ui.Layout(s.lang(), "cluster", selected.Name, c.Name, s.engineMode(), s.theme(), data))
}

// pageClusterBackup menampilkan halaman backup untuk satu cluster.
func (s *Server) pageClusterBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := s.eng.GetCluster(id)
	if c == nil {
		s.notFoundPage(w, "Cluster tidak ditemukan")
		return
	}
	data := map[string]any{
		"Cluster":    c,
		"Primary":    c.PrimaryNode(),
		"Targets":    s.eng.ListTargets(),
		"Backups":    s.eng.ListBackups(id, 50),
		"Schedules":  s.scheduleSummaries(id),
		"PresetType": strings.TrimSpace(r.URL.Query().Get("type")),
	}
	s.render(w, r, http.StatusOK, "backup", ui.Layout(s.lang(), "cluster", s.tr("page.backup.title"), c.Name, s.engineMode(), s.theme(), data))
}

// pageBackups menampilkan semua target & riwayat backup lintas cluster.
func (s *Server) pageBackups(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	backups := filterBackups(s.eng.ListBackups("", 200), q)
	pageBackups, backupsPage := paginate(backups, pageParam(r.URL.Query()), PerPageBackups)
	backupsPage.Query = q
	data := map[string]any{
		"Targets":   s.eng.ListTargets(),
		"Backups":   pageBackups,
		"Schedules": s.scheduleSummaries(""),
		"Clusters":  s.eng.ListClusters(),
		"Page":      backupsPage,
		"Query":     q,
	}
	s.render(w, r, http.StatusOK, "backups", ui.Layout(s.lang(), "backups", s.tr("page.backups.title"), s.tr("page.backups.sub"), s.engineMode(), s.theme(), data))
}

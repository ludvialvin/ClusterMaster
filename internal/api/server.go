// Package api menyediakan HTTP server untuk ClusterMaster.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/notify"
	"github.com/clustermaster/clustermaster/internal/ui"
)

// Server menggabungkan handler halaman dan API.
type Server struct {
	eng *engine.Engine
	ui  *ui.Renderer
	mux *http.ServeMux
}

// New membuat Server dan mendaftarkan rute.
func New(eng *engine.Engine) (*Server, error) {
	r, err := ui.NewRenderer()
	if err != nil {
		return nil, err
	}
	s := &Server{eng: eng, ui: r, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

// Handler mengembalikan http.Handler utama.
func (s *Server) Handler() http.Handler { return s.authMiddleware(s.mux) }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /static/app.css", s.serveAsset("app.css", "text/css; charset=utf-8"))
	s.mux.HandleFunc("GET /static/app.js", s.serveAsset("app.js", "application/javascript; charset=utf-8"))
	s.mux.HandleFunc("GET /static/features.js", s.serveAsset("features.js", "application/javascript; charset=utf-8"))
	s.mux.HandleFunc("GET /static/theme.js", s.serveAsset("theme.js", "application/javascript; charset=utf-8"))
	s.mux.HandleFunc("GET /static/logo.svg", s.serveAsset("logo.svg", "image/svg+xml"))
	s.mux.HandleFunc("GET /static/favicon.svg", s.serveAsset("favicon.svg", "image/svg+xml"))

	// pages
	s.mux.HandleFunc("GET /{$}", s.pageDashboard)
	s.mux.HandleFunc("GET /clusters", s.pageClusters)
	s.mux.HandleFunc("GET /clusters/{id}", s.pageClusterDetail)
	s.mux.HandleFunc("GET /clusters/{id}/nodes/{nodeID}", s.pageNodeDetail)
	s.mux.HandleFunc("GET /clusters/{id}/backup", s.pageClusterBackup)
	s.mux.HandleFunc("GET /deploy", s.pageDeploy)
	s.mux.HandleFunc("GET /jobs", s.pageJobs)
	s.mux.HandleFunc("GET /jobs/{id}", s.pageJobDetail)
	s.mux.HandleFunc("GET /settings", s.pageSettings)
	s.mux.HandleFunc("GET /login", s.pageLogin)
	s.mux.HandleFunc("GET /logout", s.pageLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.apiWhoAmI)
	s.mux.HandleFunc("POST /api/auth/login", s.apiLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.apiLogout)
	s.mux.HandleFunc("GET /api/auth/config", s.apiAuthConfig)
	s.mux.HandleFunc("GET /api/users", s.apiListUsers)
	s.mux.HandleFunc("POST /api/users", s.apiCreateUser)
	s.mux.HandleFunc("PUT /api/users/{username}", s.apiUpdateUser)
	s.mux.HandleFunc("DELETE /api/users/{username}", s.apiDeleteUser)
	s.mux.HandleFunc("GET /backups", s.pageBackups)

	// api
	s.mux.HandleFunc("GET /healthz", s.apiHealthz)
	s.mux.HandleFunc("GET /readyz", s.apiReadyz)
	s.mux.HandleFunc("GET /metrics", s.apiMetrics)
	s.mux.HandleFunc("GET /api/events", s.apiEvents)
	s.mux.HandleFunc("GET /api/clusters", s.apiListClusters)
	s.mux.HandleFunc("POST /api/clusters", s.apiCreateCluster)
	s.mux.HandleFunc("GET /api/clusters/{id}", s.apiGetCluster)
	s.mux.HandleFunc("POST /api/clusters/{id}/actions", s.apiClusterAction)
	s.mux.HandleFunc("GET /api/clusters/{id}/nodes", s.apiListNodes)
	s.mux.HandleFunc("GET /api/clusters/{id}/nodes/{nodeID}", s.apiNodeDetail)
	s.mux.HandleFunc("GET /api/clusters/{id}/nodes/{nodeID}/config", s.apiGetNodeConfig)
	s.mux.HandleFunc("PUT /api/clusters/{id}/nodes/{nodeID}/config", s.apiUpdateNodeConfig)
	s.mux.HandleFunc("DELETE /api/clusters/{id}/nodes/{nodeID}/config", s.apiResetNodeConfig)
	s.mux.HandleFunc("POST /api/clusters/{id}/query", s.apiRunQuery)
	s.mux.HandleFunc("GET /api/query-history", s.apiQueryHistory)
	s.mux.HandleFunc("GET /api/audit", s.apiAuditList)
	s.mux.HandleFunc("GET /api/failover", s.apiFailoverStatus)
	s.mux.HandleFunc("GET /api/clusters/{id}/failover", s.apiClusterFailoverStatus)
	s.mux.HandleFunc("GET /api/clusters/{id}/pitr", s.apiPITRPosition)
	s.mux.HandleFunc("GET /api/backups/{id}/pitr", s.apiPITRGuidance)
	s.mux.HandleFunc("DELETE /api/audit", s.apiAuditClear)
	s.mux.HandleFunc("DELETE /api/query-history", s.apiClearQueryHistory)
	s.mux.HandleFunc("GET /api/templates", s.apiListTemplates)
	s.mux.HandleFunc("POST /api/templates", s.apiCreateTemplate)
	s.mux.HandleFunc("GET /api/templates/{id}", s.apiGetTemplate)
	s.mux.HandleFunc("PUT /api/templates/{id}", s.apiUpdateTemplate)
	s.mux.HandleFunc("DELETE /api/templates/{id}", s.apiDeleteTemplate)
	s.mux.HandleFunc("POST /api/clusters/{id}/switchover", s.apiSwitchover)
	s.mux.HandleFunc("GET /api/backup-targets", s.apiListTargets)
	s.mux.HandleFunc("POST /api/backup-targets", s.apiCreateTarget)
	s.mux.HandleFunc("GET /api/backup-targets/{id}", s.apiGetTarget)
	s.mux.HandleFunc("PUT /api/backup-targets/{id}", s.apiUpdateTarget)
	s.mux.HandleFunc("DELETE /api/backup-targets/{id}", s.apiDeleteTarget)
	s.mux.HandleFunc("GET /api/backups", s.apiListBackups)
	s.mux.HandleFunc("POST /api/clusters/{id}/backups", s.apiRunBackup)
	s.mux.HandleFunc("POST /api/backups/{id}/restore", s.apiRestoreBackup)
	s.mux.HandleFunc("GET /api/clusters/{id}/schedules", s.apiListSchedules)
	s.mux.HandleFunc("POST /api/clusters/{id}/schedules", s.apiCreateSchedule)
	s.mux.HandleFunc("PUT /api/schedules/{id}", s.apiUpdateSchedule)
	s.mux.HandleFunc("POST /api/schedules/{id}/run", s.apiRunSchedule)
	s.mux.HandleFunc("DELETE /api/schedules/{id}", s.apiDeleteSchedule)
	s.mux.HandleFunc("GET /api/jobs", s.apiListJobs)
	s.mux.HandleFunc("GET /api/jobs/{id}", s.apiGetJob)
	s.mux.HandleFunc("GET /api/settings", s.apiGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.apiUpdateSettings)
}

func (s *Server) serveAsset(name, ctype string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := ui.Asset(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

// ------------------------------------------------------------ helpers

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

// errorStatus memetakan error engine ke status HTTP memakai klasifikasi
// terstruktur (bukan teks pesan, yang berubah mengikuti bahasa antarmuka).
func errorStatus(err error) int {
	switch i18n.Type(err) {
	case i18n.KindNotFound:
		return http.StatusNotFound
	case i18n.KindConflict:
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func readJSON(r *http.Request, dst any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return errors.New("body kosong")
	}
	return json.Unmarshal(body, dst)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, page string, data map[string]any) {
	data = withSession(r, data)
	html, err := s.ui.Render(s.lang(), page, data)
	if err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "page render error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(html)
}

func (s *Server) engineMode() string { return s.eng.Settings().Mode }

// theme mengembalikan preferensi tema tersimpan (system/dark/light).
func (s *Server) theme() string { return s.eng.Settings().Theme }

// lang mengembalikan bahasa antarmuka aktif (en/id).
func (s *Server) lang() string { return i18n.Normalize(s.eng.Settings().Language) }

// tr menerjemahkan kunci i18n pada bahasa antarmuka aktif.
func (s *Server) tr(key string, args ...any) string { return i18n.T(s.lang(), key, args...) }

func (s *Server) pageOf(data map[string]any) map[string]any { return data }

// ------------------------------------------------------------ pages

func (s *Server) pageDashboard(w http.ResponseWriter, r *http.Request) {
	clusters := s.eng.ListClusters()
	stats := dashboardStats(clusters)
	events := s.eng.ListEvents(12)

	data := map[string]any{
		"HasNoClusters": len(clusters) == 0,
		"Clusters":      decorateClusters(clusters),
		"Stats":         stats,
		"Events":        events,
	}
	s.render(w, r, http.StatusOK, "dashboard", ui.Layout(s.lang(), "dashboard", s.tr("page.dashboard.title"), s.tr("page.dashboard.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageClusters(w http.ResponseWriter, r *http.Request) {
	all := s.eng.ListClusters()
	filter := clusterFilter{
		Query:  r.URL.Query().Get("q"),
		Status: r.URL.Query().Get("status"),
		Type:   r.URL.Query().Get("type"),
	}
	filter.markActive()
	filtered := filter.apply(all)
	clusters := decorateClusters(filtered)
	data := map[string]any{
		"Clusters": clusters,
		"Stats":    dashboardStats(all),
		"Filter":   filter,
		"Query":    filter.Query,
		"Total":    len(all),
		"Shown":    len(clusters),
	}
	s.render(w, r, http.StatusOK, "clusters", ui.Layout(s.lang(), "clusters", s.tr("page.clusters.title"), s.tr("page.clusters.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageClusterDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := s.eng.GetCluster(id)
	if c == nil {
		s.notFoundPage(w, "Cluster tidak ditemukan")
		return
	}
	detail, err := s.eng.LoadClusterDetail(id, true)
	if err != nil {
		s.notFoundPage(w, "Gagal memuat detail cluster")
		return
	}
	view := ui.BuildClusterViewWithNodesLang(s.lang(), c, detail.NodeViews, s.eng.ListJobsByCluster(id, 6), s.eng.ListEventsByCluster(id, 10))
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if tab == "" {
		tab = "overview"
	}
	connInfo := buildConnInfo(c)
	data := map[string]any{
		"Cluster":      view,
		"PrimaryNode":  view.PrimaryNode,
		"NodeCards":    view.NodeCards,
		"Nodes":        detail.NodeViews,
		"TopologySVG":  view.TopologySVG,
		"Jobs":         view.Jobs,
		"Events":       view.Events,
		"CanPromote":   view.CanPromote,
		"QuorumLabel":  view.QuorumLabel,
		"LastCPU":      view.LastCPU,
		"LastQPS":      view.LastQPS,
		"LastConn":     view.LastConn,
		"Tab":          tab,
		"Targets":      s.eng.ListTargets(),
		"Backups":      s.eng.ListBackups(id, 20),
		"Schedules":    s.scheduleSummaries(id),
		"InfoErrors":   detail.InfoErrors,
		"Conn":         connInfo,
		"ConnCommands": connCommands(connInfo),
		"QueryHistory": s.queryHistoryForCluster(id),
		"Failover":     s.eng.FailoverStatus(id),
	}
	s.render(w, r, http.StatusOK, "cluster", ui.Layout(s.lang(), "cluster", c.Name, "", s.engineMode(), s.theme(), data))
}

func (s *Server) pageDeploy(w http.ResponseWriter, r *http.Request) {
	st := s.eng.Settings()
	// Bila template dipilih (?template=id), nilainya mengisi preset formulir.
	tpl := s.eng.GetTemplate(r.URL.Query().Get("template"))
	presetType := r.URL.Query().Get("type")
	if presetType == "" && tpl != nil {
		presetType = tpl.Type
	}
	if presetType != model.TypeGroupReplication {
		presetType = model.TypeReplication
	}
	presetTopology := r.URL.Query().Get("topology")
	if presetTopology == "" && tpl != nil {
		presetTopology = tpl.Topology
	}
	if presetTopology == "" {
		if presetType == model.TypeGroupReplication {
			presetTopology = model.TopologySinglePrimary
		} else {
			presetTopology = model.TopologyAsync
		}
	}
	data := map[string]any{
		"Versions":         engine.SupportedVersions,
		"PostgresVersions": engine.PostgresVersions,
		"PresetType":       presetType,
		"PresetMode":       st.Mode,
		"PresetTopology":   presetTopology,
		"PresetVersion":    st.DefaultVersion,
		"Settings":         st,
		"Templates":        s.eng.ListTemplates(),
		"SelectedTemplate": tpl,
	}
	s.render(w, r, http.StatusOK, "deploy", ui.Layout(s.lang(), "deploy", s.tr("page.deploy.title"), s.tr("page.deploy.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageJobs(w http.ResponseWriter, r *http.Request) {
	jobs := s.eng.ListJobs(100)
	filter := r.URL.Query().Get("cluster")
	if filter != "" {
		jobs = s.eng.ListJobsByCluster(filter, 100)
	}
	q := r.URL.Query().Get("q")
	jobs = filterJobs(jobs, q)
	pageJobs, jobsPage := paginate(jobs, pageParam(r.URL.Query()), PerPageJobs)
	jobsPage.Query = q

	var selected *model.Job
	if id := r.URL.Query().Get("job"); id != "" {
		selected = s.eng.GetJob(id)
	}
	if selected == nil && len(pageJobs) > 0 {
		selected = pageJobs[0]
	}
	selectedID := ""
	if selected != nil {
		selectedID = selected.ID
	}
	data := map[string]any{
		"Jobs": pageJobs, "SelectedJob": selected, "SelectedJobID": selectedID,
		"Page": jobsPage, "Query": q,
	}
	s.render(w, r, http.StatusOK, "jobs", ui.Layout(s.lang(), "jobs", s.tr("page.jobs.title"), s.tr("page.jobs.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageJobDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	job := s.eng.GetJob(id)
	if job == nil {
		s.notFoundPage(w, "Job tidak ditemukan")
		return
	}
	jobs := s.eng.ListJobs(100)
	// Halaman detail job memakai template "jobs" yang sama, sehingga data
	// pagination tetap harus tersedia agar partial "pagination" dapat dirender.
	pageJobs, page := paginate(jobs, 1, PerPageJobs)
	data := map[string]any{
		"Jobs":          pageJobs,
		"SelectedJob":   job,
		"SelectedJobID": job.ID,
		"Page":          page,
		"Query":         "",
	}
	s.render(w, r, http.StatusOK, "jobs", ui.Layout(s.lang(), "jobs", "Job "+job.Title, job.ClusterName, s.engineMode(), s.theme(), data))
}

func (s *Server) pageSettings(w http.ResponseWriter, r *http.Request) {
	st := s.eng.Settings()
	// Password SSH tidak pernah dikirim ke browser. Halaman hanya butuh tahu
	// apakah sudah tersimpan, lalu nilai baru dikirim bila pengguna mengubahnya.
	hasSSHPassword := strings.TrimSpace(st.SSH.Password) != ""
	st.SSH.Password = ""
	// Passphrase backup juga rahasia: halaman hanya menampilkan status.
	hasBackupPassphrase := strings.TrimSpace(st.Backup.Passphrase) != ""
	st.Backup.Passphrase = ""
	lang := s.lang()
	themes := []struct{ Key, Label, Hint string }{
		{model.ThemeSystem, model.ThemeLabel(lang, model.ThemeSystem), model.ThemeHint(lang, model.ThemeSystem)},
		{model.ThemeDark, model.ThemeLabel(lang, model.ThemeDark), model.ThemeHint(lang, model.ThemeDark)},
		{model.ThemeLight, model.ThemeLabel(lang, model.ThemeLight), model.ThemeHint(lang, model.ThemeLight)},
	}
	langs := make([]struct{ Key, Label string }, 0, 2)
	for _, code := range i18n.Languages() {
		langs = append(langs, struct{ Key, Label string }{code, i18n.Label(code)})
	}
	data := map[string]any{
		"Settings":            st,
		"Versions":            engine.SupportedVersions,
		"Themes":              themes,
		"Languages":           langs,
		"HasSSHPassword":      hasSSHPassword,
		"HasBackupPassphrase": hasBackupPassphrase,
	}
	s.render(w, r, http.StatusOK, "settings", ui.Layout(s.lang(), "settings", s.tr("page.settings.title"), s.tr("page.settings.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) notFoundPage(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>404 · ClusterMaster</title><link rel="stylesheet" href="/static/app.css"></head><body class="mesh grid min-h-screen place-items-center p-6"><div class="card max-w-md p-8 text-center"><p class="text-5xl font-bold text-cyan-300">404</p><p class="mt-3 text-sm text-slate-300">%s</p><a href="/" class="btn btn-primary mt-6">Kembali ke dashboard</a></div></body></html>`, message)
}

// ------------------------------------------------------------ view-model

type clusterView struct {
	*model.Cluster
	SparkID  string
	LastQPS  int
	LastConn int
}

func decorateClusters(list []*model.Cluster) []clusterView {
	out := make([]clusterView, 0, len(list))
	for i, c := range list {
		last := c.LastMetric()
		out = append(out, clusterView{
			Cluster:  c,
			SparkID:  fmt.Sprintf("cl-%s-%d", c.ID, i),
			LastQPS:  last.QPS,
			LastConn: last.Conn,
		})
	}
	return out
}

type dashStats struct {
	Clusters  int
	Healthy   int
	Attention int
	Nodes     int
	Online    int
	Offline   int
	QPS       int
	Conn      int
	MaxLag    float64
}

func dashboardStats(clusters []*model.Cluster) dashStats {
	var st dashStats
	st.Clusters = len(clusters)
	for _, c := range clusters {
		st.Nodes += c.TotalCount()
		st.Online += c.OnlineCount()
		st.Offline += c.TotalCount() - c.OnlineCount()
		last := c.LastMetric()
		st.QPS += last.QPS
		st.Conn += last.Conn
		if lag := c.MaxLag(); lag > st.MaxLag {
			st.MaxLag = lag
		}
		if c.Status == model.StatusHealthy {
			st.Healthy++
		} else {
			st.Attention++
		}
	}
	return st
}

// ------------------------------------------------------------ API

func (s *Server) apiEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming tidak didukung"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := s.eng.Hub().Subscribe()
	defer s.eng.Hub().Unsubscribe(ch)

	// hello
	_, _ = io.WriteString(w, "event: hello\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var ev struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(msg, &ev); err == nil && ev.Type != "" {
				_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, ev.Data)
			} else {
				_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			}
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) apiListClusters(w http.ResponseWriter, r *http.Request) {
	list := s.eng.ListClusters()
	for _, c := range list {
		maskClusterSecrets(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"clusters": list})
}

func (s *Server) apiGetCluster(w http.ResponseWriter, r *http.Request) {
	c := s.eng.GetCluster(r.PathValue("id"))
	if c == nil {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	maskClusterSecrets(c)
	writeJSON(w, http.StatusOK, map[string]any{"cluster": c})
}

// maskClusterSecrets menyamarkan kredensial cluster sebelum dikirim ke klien.
func maskClusterSecrets(c *model.Cluster) {
	if c == nil {
		return
	}
	c.Config.ReplPassword = model.Mask(c.Config.ReplPassword)
	c.Config.RootPassword = model.Mask(c.Config.RootPassword)
	c.SSH.Password = model.Mask(c.SSH.Password)
}

func (s *Server) apiCreateCluster(w http.ResponseWriter, r *http.Request) {
	var req engine.DeployRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	st := s.eng.Settings()
	// terapkan default dari settings bila tidak diisi
	if req.Mode == "" {
		req.Mode = st.Mode
	}
	if req.Version == "" {
		req.Version = st.DefaultVersion
	}
	if req.Mode == model.ModeSSH && req.SSH.Empty() {
		req.SSH = st.SSH
	}
	if req.Mode == model.ModeSSH && req.SSH.Port == 0 {
		req.SSH.Port = 22
	}
	c, job, err := s.eng.Deploy(req)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	maskClusterSecrets(c)
	s.auditAction(r, "deploy", c.ID, "", c.Name+" ("+c.Type+", "+c.Topology+")", true, nil)
	writeJSON(w, http.StatusAccepted, map[string]any{"cluster": c, "job": job})
}

func (s *Server) apiClusterAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req engine.ActionRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.eng.Action(id, req)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) apiListJobs(w http.ResponseWriter, r *http.Request) {
	limit := 100
	var jobs []*model.Job
	if cid := r.URL.Query().Get("cluster"); cid != "" {
		jobs = s.eng.ListJobsByCluster(cid, limit)
	} else {
		jobs = s.eng.ListJobs(limit)
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) apiGetJob(w http.ResponseWriter, r *http.Request) {
	j := s.eng.GetJob(r.PathValue("id"))
	if j == nil {
		writeError(w, http.StatusNotFound, errors.New("job tidak ditemukan"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": j})
}

func (s *Server) apiGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.settingsView()})
}

func (s *Server) apiUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode           string                  `json:"mode"`
		DefaultVersion string                  `json:"default_version"`
		Theme          string                  `json:"theme"`
		Language       string                  `json:"language"`
		SSH            model.SSHConfig         `json:"ssh"`
		Webhook        *notify.Config          `json:"webhook"`
		Backup         *model.BackupSettings   `json:"backup"`
		Query          *model.QuerySettings    `json:"query"`
		Monitor        *model.MonitorSettings  `json:"monitor"`
		Failover       *model.FailoverSettings `json:"failover"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Mode != "" && in.Mode != model.ModeSandbox && in.Mode != model.ModeSSH {
		writeError(w, http.StatusBadRequest, errors.New("mode tidak valid"))
		return
	}
	if in.DefaultVersion != "" {
		ok := false
		for _, v := range engine.SupportedVersions {
			if v == in.DefaultVersion {
				ok = true
			}
		}
		if !ok {
			writeError(w, http.StatusBadRequest, errors.New("versi tidak didukung"))
			return
		}
	}
	if in.Theme != "" {
		switch model.NormalizeTheme(in.Theme) {
		case model.ThemeSystem, model.ThemeDark, model.ThemeLight:
		default:
			writeError(w, http.StatusBadRequest, errors.New("tema tidak valid"))
			return
		}
	}
	if in.Language != "" && !i18n.IsSupported(strings.ToLower(strings.TrimSpace(in.Language))) {
		writeError(w, http.StatusBadRequest, errors.New(i18n.T(s.lang(), "err.language_unsupported")))
		return
	}
	// URL webhook harus http(s) bila diisi.
	if in.Webhook != nil && in.Webhook.URL != "" && !in.Webhook.HasURL() {
		writeError(w, http.StatusBadRequest, errors.New(i18n.T(s.lang(), "err.webhook_url_invalid")))
		return
	}
	_ = s.eng.UpdateSettings(func(st *model.Settings) {
		if in.Mode != "" {
			st.Mode = in.Mode
		}
		if in.DefaultVersion != "" {
			st.DefaultVersion = in.DefaultVersion
		}
		if in.Theme != "" {
			st.Theme = model.NormalizeTheme(in.Theme)
		}
		if in.Language != "" {
			st.Language = i18n.Normalize(in.Language)
		}
		if in.SSH.User != "" || in.SSH.Password != "" || in.SSH.KeyPath != "" {
			// Password kosong berarti "pertahankan yang tersimpan"; hanya
			// password yang dikirim yang menggantinya.
			next := in.SSH
			if next.Password == "" {
				next.Password = st.SSH.Password
			}
			st.SSH = next
		}
		if in.Webhook != nil {
			st.Webhook = *in.Webhook
		}
		if in.Backup != nil {
			// Passphrase kosong berarti "pertahankan yang tersimpan", agar form
			// yang tidak menampilkan nilai rahasia tidak menghapusnya.
			next := *in.Backup
			if strings.TrimSpace(next.Passphrase) == "" {
				next.Passphrase = st.Backup.Passphrase
			}
			st.Backup = next
		}
		if in.Query != nil {
			next := *in.Query
			if next.TimeoutSeconds < 0 {
				next.TimeoutSeconds = 0
			}
			st.Query = next
		}
		if in.Monitor != nil {
			next := *in.Monitor
			if next.IntervalSeconds < 0 {
				next.IntervalSeconds = 0
			}
			st.Monitor = next
		}
		if in.Failover != nil {
			st.Failover = *in.Failover
		}
	})
	s.auditSimple(r, "settings", "update application settings", true, nil)
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.settingsView()})
}

// settingsView mengembalikan settings untuk API tanpa membocorkan password.
func (s *Server) settingsView() model.Settings {
	st := s.eng.Settings()
	st.SSH.Password = model.Mask(st.SSH.Password)
	// Passphrase backup juga rahasia: jangan pernah dikirim ke klien.
	st.Backup.Passphrase = model.Mask(st.Backup.Passphrase)
	return st
}

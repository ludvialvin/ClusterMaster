// Package api menyediakan HTTP server untuk ClusterMaster.
package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"sort"
	"strconv"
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
	s.mux.HandleFunc("GET /alerts", s.pageAlerts)
	s.mux.HandleFunc("GET /report/health", s.pageHealthReport)
	s.mux.HandleFunc("GET /report/health.pdf", s.apiHealthReportPDF)
	s.mux.HandleFunc("GET /api/report-schedules", s.apiReportSchedules)
	s.mux.HandleFunc("POST /api/report-schedules", s.apiCreateReportSchedule)
	s.mux.HandleFunc("GET /inventory", s.pageInventory)
	s.mux.HandleFunc("GET /dashboards", s.pageDashboards)
	s.mux.HandleFunc("GET /settings", s.pageSettings)
	s.mux.HandleFunc("GET /users", s.pageUsers)
	s.mux.HandleFunc("GET /login", s.pageLogin)
	s.mux.HandleFunc("GET /setup", s.pageSetup)
	s.mux.HandleFunc("GET /logout", s.pageLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.apiWhoAmI)
	s.mux.HandleFunc("POST /api/auth/login", s.apiLogin)
	s.mux.HandleFunc("POST /api/auth/setup", s.apiSetup)
	s.mux.HandleFunc("POST /api/auth/logout", s.apiLogout)
	s.mux.HandleFunc("GET /api/auth/config", s.apiAuthConfig)
	s.mux.HandleFunc("GET /api/tenants", s.apiListTenants)
	s.mux.HandleFunc("POST /api/tenants", s.apiCreateTenant)
	s.mux.HandleFunc("GET /api/users", s.apiListUsers)
	s.mux.HandleFunc("POST /api/users", s.apiCreateUser)
	s.mux.HandleFunc("PUT /api/users/{username}", s.apiUpdateUser)
	s.mux.HandleFunc("PUT /api/users/{username}/access", s.apiUpdateUserAccess)
	s.mux.HandleFunc("DELETE /api/users/{username}", s.apiDeleteUser)
	s.mux.HandleFunc("GET /backups", s.pageBackups)

	// api
	s.mux.HandleFunc("GET /healthz", s.apiHealthz)
	s.mux.HandleFunc("GET /readyz", s.apiReadyz)
	s.mux.HandleFunc("GET /metrics", s.apiMetrics)
	s.mux.HandleFunc("GET /api/export", s.apiExport)
	s.mux.HandleFunc("GET /api/events", s.apiEvents)
	s.mux.HandleFunc("GET /api/alerts", s.apiAlerts)
	s.mux.HandleFunc("GET /api/deliveries", s.apiDeliveries)
	s.mux.HandleFunc("POST /api/alerts/{id}/ack", s.apiAcknowledgeAlert)
	s.mux.HandleFunc("GET /api/inventory", s.apiInventory)
	s.mux.HandleFunc("POST /api/inventory/discover", s.apiDiscoverInventory)
	s.mux.HandleFunc("GET /api/containers", s.apiContainers)
	s.mux.HandleFunc("POST /api/containers", s.apiCreateContainerPlan)
	s.mux.HandleFunc("POST /api/containers/{id}/{action}", s.apiContainerAction)
	s.mux.HandleFunc("GET /api/cloud/plans", s.apiCloudPlans)
	s.mux.HandleFunc("POST /api/cloud/plans", s.apiCreateCloudPlan)
	s.mux.HandleFunc("GET /api/dashboards", s.apiDashboards)
	s.mux.HandleFunc("POST /api/dashboards", s.apiCreateDashboard)
	s.mux.HandleFunc("PUT /api/dashboards/{id}", s.apiUpdateDashboard)
	s.mux.HandleFunc("GET /api/clusters", s.apiListClusters)
	s.mux.HandleFunc("POST /api/clusters", s.apiCreateCluster)
	s.mux.HandleFunc("GET /api/clusters/{id}", s.apiGetCluster)
	s.mux.HandleFunc("GET /api/clusters/{id}/metrics", s.apiClusterMetrics)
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

func (s *Server) canAccessCluster(r *http.Request, id string) bool {
	sess := currentSession(r)
	if sess == nil || sess.Role == "admin" || len(sess.ClusterIDs) == 0 {
		return true
	}
	cluster := s.eng.GetCluster(id)
	if sess.TenantID != "" && cluster != nil && cluster.TenantID != "" && cluster.TenantID != sess.TenantID {
		return false
	}
	for _, allowed := range sess.ClusterIDs {
		if allowed == id {
			return true
		}
	}
	return false
}

func (s *Server) visibleClusters(r *http.Request, clusters []*model.Cluster) []*model.Cluster {
	sess := currentSession(r)
	if sess == nil || sess.Role == "admin" && sess.TenantID == "" || len(sess.ClusterIDs) == 0 && sess.TenantID == "" {
		return clusters
	}
	allowed := map[string]bool{}
	for _, id := range sess.ClusterIDs {
		allowed[id] = true
	}
	out := make([]*model.Cluster, 0, len(clusters))
	for _, c := range clusters {
		if sess.TenantID != "" && c.TenantID != "" && c.TenantID != sess.TenantID {
			continue
		}
		if allowed[c.ID] || len(sess.ClusterIDs) == 0 {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) pageDashboard(w http.ResponseWriter, r *http.Request) {
	clusters := s.visibleClusters(r, s.eng.ListClusters())
	stats := dashboardStats(clusters)
	events := s.eng.ListEvents(12)
	alerts := s.eng.ListAlerts("", "", 8)

	data := map[string]any{
		"HasNoClusters": len(clusters) == 0,
		"Clusters":      decorateClusters(clusters),
		"Stats":         stats,
		"Events":        events,
		"Alerts":        alerts,
	}
	s.render(w, r, http.StatusOK, "dashboard", ui.Layout(s.lang(), "dashboard", s.tr("page.dashboard.title"), s.tr("page.dashboard.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageClusters(w http.ResponseWriter, r *http.Request) {
	all := s.visibleClusters(r, s.eng.ListClusters())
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
	if !s.canAccessCluster(r, id) {
		c = nil
	}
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

func (s *Server) apiHealthReportPDF(w http.ResponseWriter, r *http.Request) {
	clusters := s.visibleClusters(r, s.eng.ListClusters())
	var text strings.Builder
	text.WriteString("Cluster Health Report\\n\\n")
	for _, c := range clusters {
		m := c.LastMetric()
		fmt.Fprintf(&text, "%s | %s | nodes %d/%d | qps %d | lag %.1fs\\n", c.Name, c.Status, c.OnlineCount(), c.TotalCount(), m.QPS, m.Lag)
	}
	pdf := simplePDF(text.String())
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="cluster-health-report.pdf"`)
	_, _ = w.Write(pdf)
}

func simplePDF(body string) []byte {
	lines := strings.Split(body, "\\n")
	content := "BT /F1 10 Tf 40 800 Td "
	for i, line := range lines {
		if i > 0 {
			content += "0 -14 Td "
		}
		content += "(" + strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(line) + ") Tj "
	}
	content += "ET"
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", fmt.Sprintf("<< /Length %d >>\\nstream\\n%s\\nendstream", len(content), content)}
	var out strings.Builder
	out.WriteString("%PDF-1.4\\n")
	offsets := []int{0}
	for i, obj := range objs {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\\n%s\\nendobj\\n", i+1, obj)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\\n0 %d\\n0000000000 65535 f \\n", len(objs)+1)
	for _, off := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \\n", off)
	}
	fmt.Fprintf(&out, "trailer << /Size %d /Root 1 0 R >>\\nstartxref\\n%d\\n%%%%EOF\\n", len(objs)+1, xref)
	return []byte(out.String())
}

func (s *Server) apiReportSchedules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"schedules": s.eng.Snapshot().ReportSchedules})
}
func (s *Server) apiCreateReportSchedule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Cron string `json:"cron"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Cron) == "" {
		writeError(w, http.StatusBadRequest, errors.New("name dan cron wajib diisi"))
		return
	}
	item := &model.ReportSchedule{ID: fmt.Sprintf("report-%d", time.Now().UnixNano()), Name: in.Name, Cron: in.Cron, Enabled: true, CreatedAt: time.Now()}
	s.eng.SaveReportSchedule(item)
	writeJSON(w, http.StatusCreated, map[string]any{"schedule": item})
}

func (s *Server) pageDashboards(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "dashboards", ui.Layout(s.lang(), "dashboards", s.tr("page.dashboards.title"), s.tr("page.dashboards.sub"), s.engineMode(), s.theme(), map[string]any{"Dashboards": s.eng.Snapshot().Dashboards}))
}

func (s *Server) pageHealthReport(w http.ResponseWriter, r *http.Request) {
	clusters := s.visibleClusters(r, s.eng.ListClusters())
	data := map[string]any{"Clusters": clusters, "Alerts": s.eng.ListAlerts("", "", 200), "GeneratedAt": time.Now()}
	s.render(w, r, http.StatusOK, "health-report", ui.Layout(s.lang(), "health-report", s.tr("report.health.title"), s.tr("report.health.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageInventory(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "inventory", ui.Layout(s.lang(), "inventory", s.tr("page.inventory.title"), s.tr("page.inventory.sub"), s.engineMode(), s.theme(), map[string]any{"Inventory": s.eng.ListInventory()}))
}

func (s *Server) pageAlerts(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Alerts": s.eng.ListAlerts(r.URL.Query().Get("status"), r.URL.Query().Get("cluster"), 200)}
	s.render(w, r, http.StatusOK, "alerts", ui.Layout(s.lang(), "alerts", s.tr("page.alerts.title"), s.tr("page.alerts.sub"), s.engineMode(), s.theme(), data))
}

func (s *Server) pageUsers(w http.ResponseWriter, r *http.Request) {
	current := currentSession(r)
	canManageUsers := !s.eng.AuthRequired() || (current != nil && current.Role == "admin")
	data := map[string]any{"CanManageUsers": canManageUsers}
	s.render(w, r, http.StatusOK, "users", ui.Layout(s.lang(), "users", s.tr("page.users.title"), s.tr("page.users.sub"), s.engineMode(), s.theme(), data))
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

func (s *Server) apiDashboards(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"dashboards": s.eng.Snapshot().Dashboards})
}
func (s *Server) apiUpdateDashboard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		Shared bool   `json:"shared"`
		Layout any    `json:"layout"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	for _, view := range s.eng.Snapshot().Dashboards {
		if view.ID == r.PathValue("id") {
			view.Name, view.Shared, view.Layout, view.UpdatedAt = in.Name, in.Shared, in.Layout, time.Now()
			if err := s.eng.UpdateDashboard(view); err != nil {
				writeError(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"dashboard": view})
			return
		}
	}
	writeError(w, http.StatusNotFound, errors.New("dashboard tidak ditemukan"))
}

func (s *Server) apiCreateDashboard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		Shared bool   `json:"shared"`
		Layout any    `json:"layout"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("nama dashboard wajib diisi"))
		return
	}
	owner := "anonymous"
	if sess := currentSession(r); sess != nil {
		owner = sess.Username
	}
	view := &model.DashboardView{ID: fmt.Sprintf("dash-%d", time.Now().UnixNano()), Name: strings.TrimSpace(in.Name), Owner: owner, Shared: in.Shared, Layout: in.Layout, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	s.eng.SaveDashboard(view)
	writeJSON(w, http.StatusCreated, map[string]any{"dashboard": view})
}

func (s *Server) apiListTenants(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tenants": s.eng.ListTenants()})
}
func (s *Server) apiCreateTenant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Quota int    `json:"quota_clusters"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("nama tenant wajib diisi"))
		return
	}
	if in.Quota < 0 {
		in.Quota = 0
	}
	tenant := &model.Tenant{ID: fmt.Sprintf("tenant-%d", time.Now().UnixNano()), Name: strings.TrimSpace(in.Name), QuotaClusters: in.Quota, CreatedAt: time.Now()}
	s.eng.SaveTenant(tenant)
	writeJSON(w, http.StatusCreated, map[string]any{"tenant": tenant})
}

func (s *Server) apiContainers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"containers": s.eng.Snapshot().Containers})
}
func (s *Server) apiCreateContainerPlan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		Image  string `json:"image"`
		Host   string `json:"host"`
		Port   int    `json:"port"`
		Engine string `json:"engine"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Name == "" || in.Image == "" {
		writeError(w, http.StatusBadRequest, errors.New("name dan image wajib diisi"))
		return
	}
	item := &model.Container{ID: fmt.Sprintf("ctr-%d", time.Now().UnixNano()), Name: in.Name, Image: in.Image, Host: in.Host, Port: in.Port, Engine: in.Engine, Status: "planned", CreatedAt: time.Now()}
	s.eng.SaveContainer(item)
	writeJSON(w, http.StatusCreated, map[string]any{"container": item, "dry_run": true, "command": "docker run --name " + in.Name + " -p " + strconv.Itoa(in.Port) + " " + in.Image})
}
func (s *Server) apiContainerAction(w http.ResponseWriter, r *http.Request) {
	id, action := r.PathValue("id"), r.PathValue("action")
	st := s.eng.Snapshot()
	var item *model.Container
	for _, candidate := range st.Containers {
		if candidate != nil && candidate.ID == id {
			item = candidate
			break
		}
	}
	if item == nil {
		writeError(w, http.StatusNotFound, errors.New("container tidak ditemukan"))
		return
	}
	var cmd *exec.Cmd
	switch action {
	case "start":
		cmd = exec.CommandContext(r.Context(), "docker", "start", item.Name)
	case "stop":
		cmd = exec.CommandContext(r.Context(), "docker", "stop", item.Name)
	case "remove":
		cmd = exec.CommandContext(r.Context(), "docker", "rm", "-f", item.Name)
	case "status":
		cmd = exec.CommandContext(r.Context(), "docker", "inspect", "--format", "{{.State.Status}}", item.Name)
	default:
		writeError(w, http.StatusBadRequest, errors.New("action container tidak dikenal"))
		return
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("docker: %s", strings.TrimSpace(string(out))))
		return
	}
	if action == "start" {
		item.Status = "running"
	} else if action == "stop" || action == "remove" {
		item.Status = action
	}
	writeJSON(w, http.StatusOK, map[string]any{"container": item, "output": strings.TrimSpace(string(out))})
}

func (s *Server) apiCloudPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"plans": s.eng.Snapshot().CloudPlans})
}
func (s *Server) apiCreateCloudPlan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider     string `json:"provider"`
		Region       string `json:"region"`
		InstanceType string `json:"instance_type"`
		Count        int    `json:"count"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Provider == "" || in.Region == "" || in.InstanceType == "" || in.Count < 1 {
		writeError(w, http.StatusBadRequest, errors.New("provider, region, instance_type, count wajib diisi"))
		return
	}
	plan := &model.CloudPlan{ID: fmt.Sprintf("cloud-%d", time.Now().UnixNano()), Provider: in.Provider, Region: in.Region, InstanceType: in.InstanceType, Count: in.Count, DryRun: true, Status: "planned", CreatedAt: time.Now()}
	s.eng.SaveCloudPlan(plan)
	writeJSON(w, http.StatusCreated, map[string]any{"plan": plan, "message": "dry-run plan dibuat; credential provider dan executor belum dikonfigurasi"})
}

func (s *Server) apiInventory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"inventory": s.eng.ListInventory()})
}

func (s *Server) apiDiscoverInventory(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Host string          `json:"host"`
		SSH  model.SSHConfig `json:"ssh"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(input.Host) == "" {
		writeError(w, http.StatusBadRequest, errors.New("host wajib diisi"))
		return
	}
	item, err := engine.NewSSHProvisioner().DiscoverHost(r.Context(), strings.TrimSpace(input.Host), input.SSH)
	if item != nil {
		s.eng.SaveInventory(item)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"inventory": item})
}

func (s *Server) apiDeliveries(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": s.eng.Snapshot().Deliveries})
}

func (s *Server) apiAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 100
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 1000 {
		limit = n
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": s.eng.ListAlerts(q.Get("status"), q.Get("cluster"), limit)})
}

func (s *Server) apiAcknowledgeAlert(w http.ResponseWriter, r *http.Request) {
	actor := "api"
	if sess := currentSession(r); sess != nil {
		actor = sess.Username
	}
	alert, err := s.eng.AcknowledgeAlert(r.PathValue("id"), actor)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.auditSimple(r, "alert_acknowledge", alert.ClusterID, true, nil)
	writeJSON(w, http.StatusOK, map[string]any{"alert": alert})
}

func (s *Server) apiExport(w http.ResponseWriter, r *http.Request) {
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	if kind == "" {
		kind = "clusters"
	}
	st := s.eng.Snapshot()
	var value any
	switch kind {
	case "clusters":
		value = st.Clusters
	case "backups":
		value = st.Backups
	case "jobs":
		value = st.Jobs
	case "audit":
		value = s.eng.Audit("", "", false, 1000)
	case "events":
		value = st.Events
	case "metrics":
		value = map[string]any{}
		for _, c := range st.Clusters {
			if c != nil {
				value.(map[string]any)[c.ID] = c.History
			}
		}
	default:
		writeError(w, http.StatusBadRequest, errors.New("tipe export tidak didukung"))
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="clustermaster-`+kind+`.csv"`)
		if err := writeExportCSV(w, kind, value); err != nil {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="clustermaster-`+kind+`.json"`)
	writeJSON(w, http.StatusOK, map[string]any{"type": kind, "generated_at": time.Now(), "data": value})
}

func writeExportCSV(w http.ResponseWriter, kind string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var rows []map[string]any
	if err := json.Unmarshal(encoded, &rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		_, err := io.WriteString(w, "data\n")
		return err
	}
	keys := make([]string, 0, len(rows[0]))
	for key := range rows[0] {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	writer := csv.NewWriter(w)
	if err := writer.Write(keys); err != nil {
		return err
	}
	for _, row := range rows {
		values := make([]string, len(keys))
		for i, key := range keys {
			values[i] = fmt.Sprint(row[key])
		}
		if err := writer.Write(values); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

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
	list := s.visibleClusters(r, s.eng.ListClusters())
	for _, c := range list {
		maskClusterSecrets(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"clusters": list})
}

func (s *Server) apiGetCluster(w http.ResponseWriter, r *http.Request) {
	if !s.canAccessCluster(r, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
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

func (s *Server) apiClusterMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.canAccessCluster(r, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	c := s.eng.GetCluster(r.PathValue("id"))
	if c == nil {
		writeError(w, http.StatusNotFound, errors.New("cluster tidak ditemukan"))
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	from := int64(0)
	if raw := r.URL.Query().Get("from"); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			from = n
		}
	}
	to := int64(0)
	if raw := r.URL.Query().Get("to"); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			to = n
		}
	}
	bucket := 0
	if raw := r.URL.Query().Get("bucket"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			bucket = n
		}
	}
	points := make([]model.MetricPoint, 0, len(c.History))
	for _, point := range c.History {
		if from > 0 && point.T < from || to > 0 && point.T > to {
			continue
		}
		points = append(points, point)
	}
	if bucket > 1 && len(points) > bucket {
		points = downsampleMetricPoints(points, bucket)
	}
	if limit > 0 && len(points) > limit {
		points = points[len(points)-limit:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"cluster_id": c.ID, "from": from, "to": to, "bucket": bucket, "points": points})
}

func downsampleMetricPoints(points []model.MetricPoint, max int) []model.MetricPoint {
	if max <= 0 || len(points) <= max {
		return points
	}
	step := float64(len(points)) / float64(max)
	out := make([]model.MetricPoint, 0, max)
	for i := 0; i < max; i++ {
		start := int(float64(i) * step)
		end := int(float64(i+1) * step)
		if end <= start {
			end = start + 1
		}
		if end > len(points) {
			end = len(points)
		}
		var p model.MetricPoint
		for _, item := range points[start:end] {
			p.T = item.T
			p.QPS += item.QPS
			p.Conn += item.Conn
			p.CPU += item.CPU
			p.Lag += item.Lag
		}
		count := end - start
		p.QPS /= count
		p.Conn /= count
		p.CPU /= float64(count)
		p.Lag /= float64(count)
		out = append(out, p)
	}
	return out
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
		Metrics        *model.MetricsSettings  `json:"metrics"`
		Alerts         *model.AlertSettings    `json:"alerts"`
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
		if in.Metrics != nil {
			next := *in.Metrics
			if next.RetentionPoints < 0 || next.RetentionPoints > 10000 {
				next.RetentionPoints = 90
			}
			st.Metrics = next
		}
		if in.Alerts != nil {
			next := *in.Alerts
			if next.LagSeconds < 0 {
				next.LagSeconds = 0
			}
			if next.Connections < 0 {
				next.Connections = 0
			}
			if next.CPUPercent < 0 {
				next.CPUPercent = 0
			}
			if next.DiskFreeMB < 0 {
				next.DiskFreeMB = 0
			}
			if next.BackupAgeHours < 0 {
				next.BackupAgeHours = 0
			}
			if next.CooldownMinutes < 1 {
				next.CooldownMinutes = 15
			}
			st.Alerts = next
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

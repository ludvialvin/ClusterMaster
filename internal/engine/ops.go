package engine

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

var (
	reName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]$`)
	reHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)
)

const (
	minNodes = 1
	maxNodes = 9
)

// Versions yang didukung (label; dipakai provisioner & UI).
var SupportedVersions = []string{"8.4", "8.0", "9.x"}

// PostgresVersions adalah versi PostgreSQL yang didukung.
var PostgresVersions = []string{"16", "15", "14"}

// NodeInput adalah input satu node dari form deploy.
type NodeInput struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// DeployRequest adalah permintaan pembuatan cluster baru.
type DeployRequest struct {
	Name     string `json:"name"`
	TenantID string `json:"tenant_id,omitempty"`
	// Engine: "mysql" (default) atau "postgres".
	Engine       string          `json:"engine,omitempty"`
	Type         string          `json:"type"`
	Topology     string          `json:"topology"`
	Version      string          `json:"version"`
	Mode         string          `json:"mode"`
	RootPassword string          `json:"root_password"`
	ReplUser     string          `json:"repl_user"`
	ReplPassword string          `json:"repl_password"`
	Nodes        []NodeInput     `json:"nodes"`
	SSH          model.SSHConfig `json:"ssh"`
	// BasePort adalah port MySQL node pertama (default 3306). Node berikutnya
	// memakai port berurutan selama NodeInput.Port tidak diisi.
	BasePort int `json:"base_port,omitempty"`
	// GRPort adalah port group replication node pertama (default 33061).
	GRPort int `json:"gr_port,omitempty"`
	// ExtraParams adalah variabel MySQL tambahan yang diterapkan ke semua node
	// setelah deployment (mis. {"innodb_flush_log_at_trx_commit":"1"}).
	ExtraParams map[string]string `json:"extra_params,omitempty"`
}

// ActionRequest adalah permintaan aksi pada node / cluster.
type ActionRequest struct {
	ClusterID string     `json:"-"`
	Action    string     `json:"action"`
	NodeID    string     `json:"node_id"`
	Node      *NodeInput `json:"node,omitempty"`
	// Version adalah target versi MySQL untuk aksi upgrade.
	Version string `json:"version,omitempty"`
}

// Validate memeriksa kelengkapan DeployRequest dan mengisi nilai default.
func (r *DeployRequest) normalizeAndValidate() error {
	r.Name = strings.TrimSpace(strings.ToLower(r.Name))
	if r.Name == "" {
		return errors.New(msg("err.name_required"))
	}
	if !reName.MatchString(r.Name) {
		return errors.New(msg("err.name_invalid"))
	}
	if r.Type == "" {
		r.Type = model.TypeReplication
	}
	if !model.IsPostgresType(r.Type) && r.Type != model.TypeReplication && r.Type != model.TypeGroupReplication {
		return errors.New(msg("err.type_invalid"))
	}
	if model.IsPostgresType(r.Type) {
		r.Engine = model.EnginePostgres
	} else {
		r.Engine = model.NormalizeEngine(r.Engine)
	}
	if r.Topology == "" {
		switch {
		case model.IsPostgresType(r.Type):
			r.Topology = model.TopologyAsync
		case r.Type == model.TypeReplication:
			r.Topology = model.TopologyAsync
		default:
			r.Topology = model.TopologySinglePrimary
		}
	}
	switch r.Type {
	case model.TypeReplication:
		if r.Topology != model.TopologyAsync && r.Topology != model.TopologySemiSync {
			return errors.New(msg("err.topology_replication_invalid"))
		}
	case model.TypeGroupReplication:
		if r.Topology != model.TopologySinglePrimary && r.Topology != model.TopologyMultiPrimary {
			return errors.New(msg("err.topology_group_invalid"))
		}
	}
	// Versi didukung bergantung pada engine: MySQL 8.x/9.x, PostgreSQL 14-16.
	versions := SupportedVersions
	if r.Engine == model.EnginePostgres {
		versions = PostgresVersions
	}
	if r.Version == "" {
		if r.Engine == model.EnginePostgres {
			r.Version = PostgresVersions[0]
		} else {
			r.Version = "8.4"
		}
	}
	validVersion := false
	for _, v := range versions {
		if v == r.Version {
			validVersion = true
			break
		}
	}
	if !validVersion {
		return errors.New(msg("err.version_unsupported", strings.Join(versions, ", ")))
	}
	if r.Mode == "" {
		r.Mode = model.ModeSandbox
	}
	if r.Mode != model.ModeSandbox && r.Mode != model.ModeSSH {
		return errors.New(msg("err.mode_invalid"))
	}
	if r.Mode == model.ModeSSH && r.SSH.Empty() {
		return errors.New(msg("err.ssh_user_required"))
	}
	if r.SSH.Port == 0 {
		r.SSH.Port = 22
	}
	if len(r.Nodes) < minNodes {
		return errors.New(msg("err.nodes_min"))
	}
	if len(r.Nodes) > maxNodes {
		return errors.New(msg("err.nodes_max", maxNodes))
	}
	seenNames := map[string]bool{}
	seenHosts := map[string]bool{}
	// Port dasar: node tanpa port eksplisit memakai BasePort + indeks.
	basePort := r.BasePort
	if basePort == 0 {
		basePort = 3306
	}
	r.BasePort = basePort
	if basePort < 1 || basePort > 65000 {
		return errors.New(msg("err.base_port_invalid"))
	}
	if r.GRPort == 0 {
		r.GRPort = 33061
	}
	if r.GRPort < 1 || r.GRPort > 65000 {
		return errors.New(msg("err.gr_port_invalid"))
	}
	// Validasi variabel tambahan sejak awal (nama dikenal & nilai valid).
	for name := range r.ExtraParams {
		if _, ok := ConfigDefinition(name); !ok {
			return errors.New(msg("err.config_var_unknown", name))
		}
	}
	for i := range r.Nodes {
		nd := &r.Nodes[i]
		nd.Name = strings.TrimSpace(strings.ToLower(nd.Name))
		nd.Host = strings.TrimSpace(nd.Host)
		if nd.Name == "" {
			nd.Name = fmt.Sprintf("node-%d", i+1)
		}
		if !reName.MatchString(nd.Name) {
			return errors.New(msg("err.node_name_invalid", i+1))
		}
		if seenNames[nd.Name] {
			return errors.New(msg("err.node_name_dup", nd.Name))
		}
		seenNames[nd.Name] = true
		if nd.Host == "" {
			if r.Mode == model.ModeSandbox {
				nd.Host = fmt.Sprintf("10.10.0.%d", 11+i)
			} else {
				return errors.New(msg("err.node_host_required", nd.Name))
			}
		}
		if !reHost.MatchString(nd.Host) {
			return errors.New(msg("err.node_host_invalid", nd.Name))
		}
		if seenHosts[nd.Host] {
			return errors.New(msg("err.node_host_dup", nd.Host))
		}
		seenHosts[nd.Host] = true
		if nd.Port == 0 {
			nd.Port = basePort + i
		}
		if nd.Port < 1 || nd.Port > 65535 {
			return errors.New(msg("err.node_port_invalid", nd.Name))
		}
	}
	if r.ReplUser == "" {
		r.ReplUser = "repl"
	}
	if r.ReplPassword == "" {
		r.ReplPassword = randomPassword(16)
	}
	if r.Type == model.TypeGroupReplication && len(r.Nodes) < 3 && r.Mode == model.ModeSSH {
		// GR membutuhkan quorum; tetap diperbolehkan di sandbox untuk demo
		return errors.New(msg("err.gr_needs_three_nodes"))
	}
	return nil
}

// Deploy membuat cluster baru dan memulai deployment di latar belakang.
func (e *Engine) Deploy(req DeployRequest) (*model.Cluster, *model.Job, error) {
	if err := req.normalizeAndValidate(); err != nil {
		return nil, nil, err
	}
	now := time.Now()
	e.mu.Lock()
	if e.findClusterByNameLocked(req.Name) != nil {
		e.mu.Unlock()
		return nil, nil, e.errfT("err.cluster_name_taken", req.Name)
	}
	c := &model.Cluster{
		ID:           newID("cl"),
		Name:         req.Name,
		TenantID:     req.TenantID,
		Type:         req.Type,
		Topology:     req.Topology,
		Version:      req.Version,
		Engine:       model.NormalizeEngine(req.Engine),
		Mode:         req.Mode,
		Status:       model.StatusDeploying,
		StatusReason: "sedang melakukan deployment",
		CreatedAt:    now,
		UpdatedAt:    now,
		Nodes:        []*model.Node{},
		SSH:          req.SSH,
		Config: model.ClusterConfig{
			BasePort:     req.BasePort,
			GRPort:       req.GRPort,
			ReplUser:     req.ReplUser,
			ReplPassword: req.ReplPassword,
			RootPassword: req.RootPassword,
			GroupName:    randomUUID(),
			ExtraParams:  req.ExtraParams,
		},
	}
	for i, in := range req.Nodes {
		role := model.RoleReplica
		if i == 0 {
			role = model.RolePrimary
		}
		if req.Type == model.TypeGroupReplication && req.Topology == model.TopologyMultiPrimary {
			role = model.RoleMember
		}
		// PostgreSQL: node non-primary disebut standby.
		if model.IsPostgresType(req.Type) && i > 0 {
			role = model.RoleStandby
		}
		c.Nodes = append(c.Nodes, &model.Node{
			ID:           newID("nd"),
			ClusterID:    c.ID,
			Name:         in.Name,
			Host:         in.Host,
			Role:         role,
			Status:       model.NodeDeploying,
			ServerID:     100 + i + 1,
			Port:         in.Port,
			MySQLVersion: req.Version,
			ReplIO:       "Connecting",
			ReplSQL:      "Connecting",
			MemberState:  "OFFLINE",
			LastSeen:     now,
		})
	}
	e.st.Clusters = append(e.st.Clusters, c)
	lang := e.Lang()
	title := renderLang(lang, "job.title.deploy", c.Name, model.TypeLabel(lang, c.Type), model.TopologyLabel(lang, c.Topology))
	job := e.createJobLocked(c, "deploy", "deploy", title, "")
	e.eventLocked(c, nil, model.SeverityInfo, renderLang(lang, "event.deploy.started", len(c.Nodes), model.ModeLabel(lang, c.Mode)))
	e.saveLocked()
	clusterCopy := cloneJSON(c)
	jobCopy := cloneJSON(job)
	e.mu.Unlock()

	e.broadcast("cluster", map[string]any{"id": c.ID, "name": c.Name, "status": c.Status, "updated_at": c.UpdatedAt.UnixMilli()})
	e.broadcast("job", summarizeJob(jobCopy))

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runDeploy(job.ID, c.ID)
	}()
	return clusterCopy, jobCopy, nil
}

// runDeploy menjalankan deployment seluruh node.
func (e *Engine) runDeploy(jobID, clusterID string) {
	c := e.GetCluster(clusterID)
	if c == nil {
		e.failJob(jobID, "err.cluster_not_found")
		return
	}
	lang := e.Lang()
	prov := e.provisionerForCluster(c)
	nodes := c.Nodes
	total := len(nodes)*3 + 3
	done := 0
	step := func() {
		done++
		e.setProgress(jobID, done*100/total)
	}
	markNode := func(nodeID, status string) {
		e.mu.Lock()
		cl := e.findClusterLocked(clusterID)
		if cl != nil {
			if nd, _ := e.findNodeLocked(cl, nodeID); nd != nil {
				nd.Status = status
				if status == model.NodeOnline {
					nd.LastSeen = time.Now()
				}
			}
			cl.UpdatedAt = time.Now()
		}
		e.saveLocked()
		e.mu.Unlock()
		if cl != nil {
			e.broadcastClusterLocked(cl)
		}
	}
	abort := func(node *model.Node, err error) {
		e.mu.Lock()
		cl := e.findClusterLocked(clusterID)
		if cl != nil {
			cl.Status = model.StatusFailed
			cl.StatusReason = err.Error()
			cl.UpdatedAt = time.Now()
			if node != nil {
				if nd, _ := e.findNodeLocked(cl, node.ID); nd != nil {
					nd.Status = model.NodeOffline
				}
			}
			e.eventLocked(cl, nil, model.SeverityError, renderLang(lang, "event.deploy.failed", err.Error()))
			e.saveLocked()
		}
		e.mu.Unlock()
		if cl != nil {
			e.broadcastClusterLocked(cl)
		}
		e.failJob(jobID, "err.deploy_failed", err)
	}

	e.jobLog(jobID, "info", "log.deploy.begin", len(nodes), model.TypeLabel(lang, c.Type), model.TopologyLabel(lang, c.Topology), model.ModeLabel(lang, c.Mode))

	// 1. Deploy setiap node sebagai MySQL standalone dengan GTID aktif
	for _, nd := range nodes {
		spec := specForNode(c, nd, indexOfNode(nodes, nd.ID))
		e.jobLog(jobID, "info", "log.deploy.node_start", nd.Name, nd.Host, nd.Port)
		if err := prov.DeployNode(e.ctx, spec, e.logger(jobID)); err != nil {
			abort(nd, e.wrapErr("err.node_wrap", nd.Name, err))
			return
		}
		markNode(nd.ID, model.NodeOnline)
		e.jobLog(jobID, "ok", "log.deploy.node_ok", nd.Name)
		e.event(clusterID, nd.ID, model.SeverityInfo, renderLang(lang, "event.node.deployed", nd.Name, nd.Host))
		step()
	}

	// PostgreSQL streaming replication memakai alur primary/standby yang sama
	// dengan replication MySQL.
	if c.Type == model.TypeReplication || model.EngineOf(c) == model.EnginePostgres {
		if err := e.finishReplicationDeploy(jobID, clusterID, prov, &done, total); err != nil {
			abort(nil, err)
			return
		}
	} else {
		if err := e.finishGroupDeploy(jobID, clusterID, prov, &done, total); err != nil {
			abort(nil, err)
			return
		}
	}

	// Variabel MySQL tambahan (konfigurasi lanjutan per cluster) diterapkan ke
	// semua node setelah cluster terbentuk.
	if len(c.Config.ExtraParams) > 0 {
		if err := e.applyExtraParams(jobID, clusterID, prov, c); err != nil {
			abort(nil, err)
			return
		}
	}

	// finalisasi
	e.mu.Lock()
	cl := e.findClusterLocked(clusterID)
	if cl == nil {
		e.mu.Unlock()
		e.failJob(jobID, "err.cluster_vanished_deploy")
		return
	}
	cl.UpdatedAt = time.Now()
	if cl.Mode == model.ModeSandbox {
		e.sandboxTickLocked(cl)
	}
	e.computeStatusLocked(cl)
	e.eventLocked(cl, nil, model.SeveritySuccess, renderLang(lang, "event.cluster.active", cl.Name, model.TopologyLabel(lang, cl.Topology)))
	e.saveLocked()
	summary := summarizeCluster(cl)
	e.mu.Unlock()
	e.broadcast("cluster", summary)
	e.finishJob(jobID, model.JobSuccess, "")
	e.jobLog(jobID, "ok", "log.deploy.done", c.Name, cl.Status)
}

// applyExtraParams menerapkan variabel MySQL tambahan dari ClusterConfig ke
// semua node cluster, setelah node online. Dipakai saat deploy.
func (e *Engine) applyExtraParams(jobID, clusterID string, prov Provisioner, c *model.Cluster) error {
	if len(c.Config.ExtraParams) == 0 {
		return nil
	}
	log := e.logger(jobID)
	for i, nd := range c.Nodes {
		if nd == nil {
			continue
		}
		spec := specForNode(c, nd, i)
		e.jobLog(jobID, "info", "log.deploy.extra_params", nd.Name, len(c.Config.ExtraParams))
		if err := prov.ApplyConfig(e.ctx, spec, c.Config.ExtraParams, log); err != nil {
			return e.wrapErr("err.node_wrap", nd.Name, err)
		}
	}
	return nil
}

// finishReplicationDeploy menyiapkan primary & replica pada cluster replication.
func (e *Engine) finishReplicationDeploy(jobID, clusterID string, prov Provisioner, done *int, total int) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return errors.New(e.tr("err.cluster_vanished"))
	}
	nodes := c.Nodes
	primary := nodes[0]
	primarySpec := specForNode(c, primary, 0)

	e.jobLog(jobID, "info", "log.repl.prepare_primary", primary.Name)
	if err := prov.PreparePrimary(e.ctx, primarySpec, e.logger(jobID)); err != nil {
		return e.wrapErr("err.prepare_primary", err)
	}
	*done++
	e.setProgress(jobID, *done*100/total)

	for i := 1; i < len(nodes); i++ {
		rep := nodes[i]
		repSpec := specForNode(c, rep, i)
		e.jobLog(jobID, "info", "log.repl.setup_replica", rep.Name, primary.Name)
		if err := prov.SetupReplication(e.ctx, repSpec, primarySpec, e.logger(jobID)); err != nil {
			return e.wrapErr("err.node_wrap", rep.Name, err)
		}
		e.mu.Lock()
		if cl := e.findClusterLocked(clusterID); cl != nil {
			if nd, _ := e.findNodeLocked(cl, rep.ID); nd != nil {
				if model.IsPostgresType(cl.Type) {
					nd.Role = model.RoleStandby
				} else {
					nd.Role = model.RoleReplica
				}
			}
			cl.PrimaryNodeID = primary.ID
		}
		e.mu.Unlock()
		*done++
		e.setProgress(jobID, *done*100/total)
		e.event(clusterID, rep.ID, model.SeveritySuccess, e.tr("event.repl.started", rep.Name))
	}

	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		cl.PrimaryNodeID = primary.ID
		if nd, _ := e.findNodeLocked(cl, primary.ID); nd != nil {
			nd.Role = model.RolePrimary
			nd.Lag = 0
		}
	}
	e.mu.Unlock()
	e.event(clusterID, primary.ID, model.SeveritySuccess, e.tr("event.repl.primary_set", primary.Name))
	return nil
}

// finishGroupDeploy mengonfigurasi Group Replication dan membentuk group.
func (e *Engine) finishGroupDeploy(jobID, clusterID string, prov Provisioner, done *int, total int) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_vanished")
	}
	nodes := c.Nodes
	specs := NodeSpecs(c)

	e.jobLog(jobID, "info", "log.gr.configure", len(nodes), c.Config.GroupName)
	for i := range specs {
		if err := prov.ConfigureGroup(e.ctx, specs[i], specs, e.logger(jobID)); err != nil {
			return e.wrapErr("err.group_configure_node", nodes[i].Name, err)
		}
		// set replikasi channel recovery agar sandbox/SSH siap
		*done++
		e.setProgress(jobID, *done*100/total)
	}

	founder := nodes[0]
	e.jobLog(jobID, "info", "log.gr.bootstrap", founder.Name)
	if err := prov.BootstrapGroup(e.ctx, specs[0], e.logger(jobID)); err != nil {
		return e.wrapErr("err.group_bootstrap", err)
	}
	*done++
	e.setProgress(jobID, *done*100/total)
	e.event(clusterID, founder.ID, model.SeveritySuccess, e.tr("event.gr.formed", founder.Name))

	for i := 1; i < len(nodes); i++ {
		nd := nodes[i]
		e.jobLog(jobID, "info", "log.gr.join", nd.Name)
		if err := prov.JoinGroup(e.ctx, specs[i], e.logger(jobID)); err != nil {
			return e.wrapErr("err.group_join_node", nd.Name, err)
		}
		*done++
		e.setProgress(jobID, *done*100/total)
		e.event(clusterID, nd.ID, model.SeverityInfo, e.tr("event.gr.joined", nd.Name))
	}

	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		if cl.IsSinglePrimary() {
			cl.PrimaryNodeID = founder.ID
			for i, nd := range cl.Nodes {
				if i == 0 {
					nd.Role = model.RolePrimary
				} else {
					nd.Role = model.RoleReplica
				}
				nd.MemberState = "ONLINE"
			}
		} else {
			cl.PrimaryNodeID = ""
			for _, nd := range cl.Nodes {
				nd.Role = model.RoleMember
				nd.MemberState = "ONLINE"
			}
		}
	}
	e.mu.Unlock()
	return nil
}

// logger mengembalikan LogFn yang menulis ke log job.
func (e *Engine) logger(jobID string) LogFn {
	return func(level, format string, args ...any) { e.jobLog(jobID, level, format, args...) }
}

// ---------------------------------------------------------------- actions

var validActions = map[string]bool{
	"start": true, "stop": true, "restart": true, "promote": true, "rescan": true,
	"add_node": true, "remove_node": true, "upgrade": true, "destroy": true,
}

// Action menjalankan aksi pada cluster dan mengembalikan job yang dibuat.
func (e *Engine) Action(clusterID string, req ActionRequest) (*model.Job, error) {
	req.Action = strings.TrimSpace(req.Action)
	if !validActions[req.Action] {
		return nil, e.errfT("err.action_unknown", req.Action)
	}

	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	if c.Status == model.StatusDeploying {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_deploying")
	}
	if e.hasRunningJobLocked(clusterID) {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_busy")
	}

	var nd *model.Node
	var title, target string
	switch req.Action {
	case "start", "stop", "restart", "promote":
		nd, _ = e.findNodeLocked(c, req.NodeID)
		if nd == nil {
			e.mu.Unlock()
			return nil, e.errT("err.node_not_found")
		}
		title = fmt.Sprintf("%s %s", e.actionVerb(req.Action), nd.Name)
		target = nd.ID
		if req.Action == "promote" {
			if !c.IsReplication() && !c.IsSinglePrimary() && !c.IsPostgres() {
				e.mu.Unlock()
				return nil, e.errT("err.promote_not_supported")
			}
			if c.PrimaryNode() != nil && c.PrimaryNode().ID == nd.ID {
				e.mu.Unlock()
				return nil, e.errT("err.already_primary")
			}
		}
	case "rescan":
		title = e.tr("job.title.rescan")
	case "upgrade":
		if req.Version == "" {
			e.mu.Unlock()
			return nil, e.errT("err.upgrade_version_required")
		}
		ok := false
		for _, v := range SupportedVersions {
			if v == req.Version {
				ok = true
			}
		}
		if !ok {
			e.mu.Unlock()
			return nil, errors.New(msg("err.version_unsupported", strings.Join(SupportedVersions, ", ")))
		}
		title = e.tr("job.title.upgrade", c.Name)
	case "remove_node":
		nd, _ = e.findNodeLocked(c, req.NodeID)
		if nd == nil {
			e.mu.Unlock()
			return nil, e.errT("err.node_not_found")
		}
		if len(c.Nodes) <= 1 {
			e.mu.Unlock()
			return nil, e.errT("err.node_last")
		}
		// Primary tidak boleh dihapus tanpa switchover lebih dulu.
		if p := c.PrimaryNode(); p != nil && p.ID == nd.ID {
			e.mu.Unlock()
			return nil, e.errT("err.node_is_primary")
		}
		// Group replication butuh kuorum: jangan turunkan di bawah 3 anggota
		// agar group tetap dapat memilih primary.
		if c.IsGroupReplication() && len(c.Nodes)-1 < 3 {
			e.mu.Unlock()
			return nil, e.errT("err.gr_needs_three_nodes")
		}
		title = e.tr("job.title.remove_node", nd.Name)
		target = nd.ID
	case "add_node":
		if len(c.Nodes) >= maxNodes {
			e.mu.Unlock()
			return nil, errors.New(msg("err.nodes_max", maxNodes))
		}
		if req.Node == nil {
			e.mu.Unlock()
			return nil, e.errT("err.node_data_required")
		}
		ndIn := *req.Node
		ndIn.Name = strings.TrimSpace(strings.ToLower(ndIn.Name))
		ndIn.Host = strings.TrimSpace(ndIn.Host)
		if ndIn.Name == "" {
			ndIn.Name = fmt.Sprintf("node-%d", len(c.Nodes)+1)
		}
		if !reName.MatchString(ndIn.Name) {
			e.mu.Unlock()
			return nil, e.errT("err.node_name_invalid_short")
		}
		for _, x := range c.Nodes {
			if x.Name == ndIn.Name {
				e.mu.Unlock()
				return nil, e.errfT("err.node_name_taken", ndIn.Name)
			}
			if ndIn.Host != "" && x.Host == ndIn.Host && x.Port == ndIn.Port {
				e.mu.Unlock()
				return nil, e.errfT("err.host_taken", ndIn.Host, ndIn.Port, x.Name)
			}
		}
		if ndIn.Host == "" && c.Mode == model.ModeSSH {
			e.mu.Unlock()
			return nil, e.errT("err.host_required_ssh")
		}
		if ndIn.Host == "" {
			ndIn.Host = fmt.Sprintf("10.10.0.%d", 11+len(c.Nodes))
		}
		if ndIn.Port == 0 {
			ndIn.Port = 3306
		}
		nd = &model.Node{
			ID: newID("nd"), ClusterID: c.ID, Name: ndIn.Name, Host: ndIn.Host, Port: ndIn.Port,
			Role: model.RoleReplica, Status: model.NodeDeploying, ServerID: 100 + len(c.Nodes) + 1,
			MySQLVersion: c.Version, ReplIO: "Connecting", ReplSQL: "Connecting", MemberState: "OFFLINE", LastSeen: time.Now(),
		}
		if c.IsGroupReplication() && c.Topology == model.TopologyMultiPrimary {
			nd.Role = model.RoleMember
		}
		title = e.tr("job.title.add_node", nd.Name)
		target = nd.ID
		c.Nodes = append(c.Nodes, nd)
	case "destroy":
		title = e.tr("job.title.destroy", c.Name)
	}

	job := e.createJobLocked(c, "action", req.Action, title, target)
	e.eventLocked(c, nd, model.SeverityInfo, e.tr("event.job.started", title))
	e.saveLocked()
	jobCopy := cloneJSON(job)
	e.mu.Unlock()
	e.broadcast("job", summarizeJob(jobCopy))

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runAction(job.ID, clusterID, req)
	}()
	return jobCopy, nil
}

// hasRunningJobLocked memeriksa apakah cluster punya job yang masih berjalan.
func (e *Engine) hasRunningJobLocked(clusterID string) bool {
	for _, j := range e.st.Jobs {
		if j.ClusterID == clusterID && j.Status == model.JobRunning {
			return true
		}
	}
	return false
}

// runAction menjalankan aksi yang sudah dibuat job-nya.
func (e *Engine) runAction(jobID, clusterID string, req ActionRequest) {
	if req.Action == "destroy" {
		e.runDestroy(jobID, clusterID)
		return
	}
	c := e.GetCluster(clusterID)
	if c == nil {
		e.failJob(jobID, "cluster tidak ditemukan")
		return
	}
	prov := e.provisionerForCluster(c)

	switch req.Action {
	case "add_node":
		if err := e.runAddNode(jobID, clusterID, prov); err != nil {
			e.abortAction(jobID, clusterID, err)
		}
	case "remove_node":
		if err := e.runRemoveNode(jobID, clusterID, prov, req); err != nil {
			e.abortAction(jobID, clusterID, err)
		}
	case "upgrade":
		if err := e.runUpgrade(jobID, clusterID, UpgradeRequest{Version: req.Version}); err != nil {
			e.abortAction(jobID, clusterID, err)
		}
	default:
		if err := e.runNodeAction(jobID, clusterID, prov, req); err != nil {
			e.abortAction(jobID, clusterID, err)
		}
	}
	if e.GetJob(jobID).Status != model.JobFailed {
		e.finishAction(jobID, clusterID, req)
	}
}

// abortAction mencatat kegagalan aksi dan mengembalikan status cluster.
func (e *Engine) abortAction(jobID, clusterID string, err error) {
	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		if cl.Mode == model.ModeSandbox {
			e.sandboxTickLocked(cl)
		}
		e.computeStatusLocked(cl)
		e.eventLocked(cl, nil, model.SeverityError, e.tr("event.action.failed", err.Error()))
		e.saveLocked()
	}
	e.mu.Unlock()
	e.failJob(jobID, "%v", err)
}

// finishAction memperbarui status cluster lalu menandai job sukses.
func (e *Engine) finishAction(jobID, clusterID string, req ActionRequest) {
	e.mu.Lock()
	cl := e.findClusterLocked(clusterID)
	if cl != nil {
		lang := e.Lang()
		if cl.Mode == model.ModeSandbox {
			e.sandboxTickLocked(cl)
		}
		cl.UpdatedAt = time.Now()
		e.computeStatusLocked(cl)
		e.eventLocked(cl, nil, model.SeveritySuccess, renderLang(lang, "event.job.done", model.ActionLabel(lang, req.Action), model.StatusLabel(lang, cl.Status)))
		e.saveLocked()
		summary := summarizeCluster(cl)
		e.mu.Unlock()
		e.broadcast("cluster", summary)
	} else {
		e.mu.Unlock()
	}
	e.finishJob(jobID, model.JobSuccess, "")
	e.jobLog(jobID, "ok", "log.job.done", model.ActionLabel(e.Lang(), req.Action))
}

// runNodeAction menjalankan start/stop/restart/promote/rescan.
func (e *Engine) runNodeAction(jobID, clusterID string, prov Provisioner, req ActionRequest) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	log := e.logger(jobID)

	if req.Action == "rescan" {
		for i, nd := range c.Nodes {
			spec := specForNode(c, nd, i)
			stats, err := prov.Rescan(e.ctx, spec, log)
			if err != nil {
				e.jobLog(jobID, "warn", "log.rescan.failed", nd.Name, err)
				continue
			}
			e.mu.Lock()
			if cl := e.findClusterLocked(clusterID); cl != nil {
				if x, _ := e.findNodeLocked(cl, nd.ID); x != nil {
					applyStatsToNode(x, stats)
				}
			}
			e.mu.Unlock()
			if stats.Online {
				e.jobLog(jobID, "ok", "log.rescan.online", nd.Name, orDash(stats.MemberState))
			} else {
				e.jobLog(jobID, "warn", "log.rescan.no_response", nd.Name)
			}
		}
		return nil
	}

	if req.Action == "promote" {
		return e.runPromote(jobID, clusterID, prov, req.NodeID)
	}

	// start / stop / restart untuk satu node
	e.mu.Lock()
	nd, idx := e.findNodeLocked(c, req.NodeID)
	if nd == nil {
		e.mu.Unlock()
		return e.errT("err.node_not_found")
	}
	status := nd.Status
	name := nd.Name
	spec := specForNode(c, nd, idx)
	e.mu.Unlock()

	switch req.Action {
	case "stop":
		if status != model.NodeOnline {
			return e.errfT("err.node_not_online", name)
		}
	case "start":
		if status == model.NodeOnline {
			return e.errfT("err.node_already_online", name)
		}
	case "restart":
		if status != model.NodeOnline {
			return e.errfT("err.node_not_online", name)
		}
	}

	var err error
	switch req.Action {
	case "stop":
		err = prov.StopNode(e.ctx, spec, log)
	case "start":
		err = prov.StartNode(e.ctx, spec, log)
	case "restart":
		err = prov.RestartNode(e.ctx, spec, log)
	}
	if err != nil {
		return err
	}

	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		if x, _ := e.findNodeLocked(cl, nd.ID); x != nil {
			switch req.Action {
			case "stop":
				x.Status = model.NodeOffline
				x.ReplIO, x.ReplSQL = "Connecting", "Connecting"
				x.Lag = 0
				x.Metrics = model.Metrics{}
				x.MemberState = "OFFLINE"
				if cl.IsReplication() && cl.PrimaryNodeID == x.ID {
					// Primary dihentikan: node ini tidak lagi primary. Role baru
					// ditentukan saat promote berikutnya. Aksi tetap dianggap sukses
					// (node memang berhasil di-stop), cluster menjadi degraded.
					x.Role = model.RoleReplica
					cl.PrimaryNodeID = ""
					x.Status = model.NodeOffline
					e.eventLocked(cl, x, model.SeverityWarning, e.tr("event.primary.lost", x.Name))
				}
			case "start", "restart":
				x.Status = model.NodeOnline
				x.LastSeen = time.Now()
				if cl.IsGroupReplication() {
					x.MemberState = "ONLINE"
				}
			}
			cl.UpdatedAt = time.Now()
		}
	}
	e.mu.Unlock()
	return nil
}

// runPromote mempromosikan node menjadi primary (switchover).
func (e *Engine) runPromote(jobID, clusterID string, prov Provisioner, nodeID string) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	log := e.logger(jobID)
	var target *model.Node
	var targetIdx int
	for i, nd := range c.Nodes {
		if nd.ID == nodeID {
			target = nd
			targetIdx = i
		}
	}
	if target == nil {
		return e.errT("err.target_node_not_found")
	}
	if target.Status != model.NodeOnline {
		return e.errfT("err.node_not_online", target.Name)
	}
	oldPrimary := c.PrimaryNode()
	if oldPrimary != nil && oldPrimary.ID == target.ID {
		return e.errT("err.already_primary")
	}

	targetSpec := specForNode(c, target, targetIdx)
	e.jobLog(jobID, "info", "log.promote.start", target.Name)
	if err := prov.Promote(e.ctx, targetSpec, log); err != nil {
		return err
	}

	e.mu.Lock()
	cl := e.findClusterLocked(clusterID)
	if cl == nil {
		e.mu.Unlock()
		return e.errT("err.cluster_not_found")
	}
	cl.PrimaryNodeID = target.ID
	if cl.IsGroupReplication() {
		for _, nd := range cl.Nodes {
			if nd.ID == target.ID {
				nd.Role = model.RolePrimary
			} else if nd.Role == model.RolePrimary {
				nd.Role = model.RoleReplica
			}
		}
	} else {
		// replication: perbarui role node (primary lama jadi replica)
		for _, nd := range cl.Nodes {
			if nd.ID == target.ID {
				nd.Role = model.RolePrimary
			} else if nd.Role == model.RolePrimary {
				nd.Role = model.RoleReplica
			}
		}
	}
	e.saveLocked()
	e.mu.Unlock()

	if oldPrimary != nil && !c.IsGroupReplication() {
		oldIdx := -1
		for i, nd := range c.Nodes {
			if nd.ID == oldPrimary.ID {
				oldIdx = i
			}
		}
		if oldIdx >= 0 {
			e.jobLog(jobID, "info", "log.promote.demote_old", oldPrimary.Name, target.Name)
			if err := prov.ReconfigureAsReplica(e.ctx, specForNode(c, oldPrimary, oldIdx), targetSpec, log); err != nil {
				return e.wrapErr("err.reconfig_old_primary", err)
			}
			e.mu.Lock()
			if cl := e.findClusterLocked(clusterID); cl != nil {
				if x, _ := e.findNodeLocked(cl, oldPrimary.ID); x != nil {
					x.Role = model.RoleReplica
				}
				e.saveLocked()
			}
			e.mu.Unlock()
		}
	}
	return nil
}

// runAddNode men-deploy node baru lalu menggabungkannya ke cluster.
func (e *Engine) runAddNode(jobID, clusterID string, prov Provisioner) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	log := e.logger(jobID)
	idx := len(c.Nodes) - 1
	nd := c.Nodes[idx]
	spec := specForNode(c, nd, idx)

	e.jobLog(jobID, "info", "log.addnode.deploy", nd.Name, nd.Host, nd.Port)
	if err := prov.DeployNode(e.ctx, spec, log); err != nil {
		return err
	}

	e.mu.Lock()
	cl := e.findClusterLocked(clusterID)
	if cl != nil {
		if x, _ := e.findNodeLocked(cl, nd.ID); x != nil {
			x.Status = model.NodeOnline
			x.LastSeen = time.Now()
		}
		e.saveLocked()
	}
	e.mu.Unlock()

	if c.IsReplication() {
		primary := c.PrimaryNode()
		if primary == nil {
			return e.errT("err.no_primary_for_repl")
		}
		primaryIdx := indexOfNode(c.Nodes, primary.ID)
		e.jobLog(jobID, "info", "log.addnode.connect", nd.Name, primary.Name)
		if err := prov.SetupReplication(e.ctx, spec, specForNode(c, primary, primaryIdx), log); err != nil {
			return err
		}
	} else {
		all := append(NodeSpecs(c), spec)
		if err := prov.ConfigureGroup(e.ctx, spec, all, log); err != nil {
			return err
		}
		if err := prov.JoinGroup(e.ctx, spec, log); err != nil {
			return err
		}
	}
	return nil
}

// runRemoveNode menghentikan satu node lalu menghapusnya dari cluster.
// Node dihapus dari state setelah service-nya berhenti.
func (e *Engine) runRemoveNode(jobID, clusterID string, prov Provisioner, req ActionRequest) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	nd, idx := e.findNodeByID(c, req.NodeID)
	if nd == nil {
		return e.errT("err.node_not_found")
	}
	log := e.logger(jobID)

	if nd.Status == model.NodeOnline {
		e.jobLog(jobID, "info", "log.removenode.stopping", nd.Name)
		if err := prov.StopNode(e.ctx, specForNode(c, nd, idx), log); err != nil {
			// Node yang mati tetap boleh dilepas dari cluster; catat peringatan.
			e.jobLog(jobID, "warn", "log.removenode.stop_failed", nd.Name, err)
		}
	}

	e.mu.Lock()
	cl := e.findClusterLocked(clusterID)
	if cl == nil {
		e.mu.Unlock()
		return e.errT("err.cluster_not_found")
	}
	removed := false
	for i, x := range cl.Nodes {
		if x.ID == req.NodeID {
			cl.Nodes = append(cl.Nodes[:i], cl.Nodes[i+1:]...)
			removed = true
			break
		}
	}
	if removed {
		if cl.PrimaryNodeID == req.NodeID {
			cl.PrimaryNodeID = ""
		}
		if e.sandbox != nil {
			e.sandbox.st.DelNode(req.NodeID)
		}
		cl.UpdatedAt = time.Now()
		e.computeStatusLocked(cl)
		e.eventLocked(cl, nil, model.SeverityInfo, e.tr("event.node.removed", nd.Name))
		e.saveLocked()
	}
	e.mu.Unlock()

	if !removed {
		return e.errT("err.node_not_found")
	}
	e.broadcast("cluster", summarizeCluster(cl))
	e.jobLog(jobID, "ok", "log.removenode.done", nd.Name)
	return nil
}

// findNodeByID mencari node pada salinan cluster.
func (e *Engine) findNodeByID(c *model.Cluster, nodeID string) (*model.Node, int) {
	for i, nd := range c.Nodes {
		if nd.ID == nodeID {
			return nd, i
		}
	}
	return nil, -1
}

// runDestroy menghentikan node lalu menghapus cluster dari state.
func (e *Engine) runDestroy(jobID, clusterID string) {
	c := e.GetCluster(clusterID)
	if c == nil {
		e.failJob(jobID, "cluster tidak ditemukan")
		return
	}
	prov := e.provisionerForCluster(c)
	log := e.logger(jobID)
	for i, nd := range c.Nodes {
		if nd.Status != model.NodeOnline {
			continue
		}
		e.jobLog(jobID, "info", "log.destroy.stopping_node", nd.Name)
		if err := prov.StopNode(e.ctx, specForNode(c, nd, i), log); err != nil {
			e.jobLog(jobID, "warn", "log.destroy.stop_failed", nd.Name, err)
		}
	}
	e.mu.Lock()
	for i, cl := range e.st.Clusters {
		if cl.ID == clusterID {
			e.st.Clusters = append(e.st.Clusters[:i], e.st.Clusters[i+1:]...)
			break
		}
	}
	if e.sandbox != nil {
		for _, nd := range c.Nodes {
			e.sandbox.st.DelNode(nd.ID)
		}
	}
	ev := &model.Event{ID: newID("ev"), Time: time.Now(), ClusterID: clusterID, ClusterName: c.Name, Severity: model.SeverityInfo, Message: "Cluster " + c.Name + " dihapus"}
	e.st.Events = append(e.st.Events, ev)
	e.saveLocked()
	e.mu.Unlock()
	e.broadcast("event", ev)
	e.broadcast("cluster", map[string]any{"id": clusterID, "deleted": true})
	e.finishJob(jobID, model.JobSuccess, "")
	e.jobLog(jobID, "ok", "log.destroy.done", c.Name)
}

// ---------------------------------------------------------------- status

// computeStatusLocked menghitung status cluster berdasarkan kondisi node.
func (e *Engine) computeStatusLocked(c *model.Cluster) {
	online := c.OnlineCount()
	total := c.TotalCount()
	onlineNodes := map[string]*model.Node{}
	for _, nd := range c.Nodes {
		if nd.Status == model.NodeOnline {
			onlineNodes[nd.ID] = nd
		}
	}
	// reset member state default
	for _, nd := range c.Nodes {
		if nd.Status != model.NodeOnline && nd.MemberState == "ONLINE" {
			nd.MemberState = "OFFLINE"
		}
	}

	if online == 0 {
		c.Status = model.StatusOffline
		c.StatusReason = "semua node offline"
		return
	}

	if c.IsReplication() {
		p := c.PrimaryNode()
		if p == nil || p.Status != model.NodeOnline {
			c.Status = model.StatusDegraded
			c.StatusReason = "tidak ada primary yang aktif"
			return
		}
		if online < total {
			c.Status = model.StatusDegraded
			c.StatusReason = e.tr("status.reason.nodes_offline", total-online, total)
			return
		}
		if lag := c.MaxLag(); lag > 30 {
			c.Status = model.StatusDegraded
			c.StatusReason = e.tr("status.reason.repl_lag", lag)
			return
		}
		c.Status = model.StatusHealthy
		c.StatusReason = ""
		return
	}

	// group replication
	majority := online > total/2
	if !majority {
		c.Status = model.StatusOffline
		c.StatusReason = "kehilangan quorum (mayoritas node offline)"
		return
	}
	if c.IsSinglePrimary() {
		p := c.PrimaryNode()
		if p == nil || p.Status != model.NodeOnline {
			c.Status = model.StatusDegraded
			c.StatusReason = "primary tidak aktif"
			return
		}
	}
	if online < total {
		c.Status = model.StatusDegraded
		c.StatusReason = e.tr("status.reason.nodes_offline", total-online, total)
		return
	}
	c.Status = model.StatusHealthy
	c.StatusReason = ""
}

func applyStatsToNode(nd *model.Node, st NodeStats) {
	if st.Online {
		nd.Status = model.NodeOnline
		nd.LastSeen = time.Now()
	} else if nd.Status != model.NodeDeploying {
		nd.Status = model.NodeOffline
	}
	nd.ReplIO = st.ReplIO
	nd.ReplSQL = st.ReplSQL
	nd.Lag = round1(st.Lag)
	if st.MemberState != "" {
		nd.MemberState = st.MemberState
	}
	if st.GTID != "" {
		nd.GTID = st.GTID
	}
}

func indexOfNode(nodes []*model.Node, id string) int {
	for i, nd := range nodes {
		if nd.ID == id {
			return i
		}
	}
	return 0
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func summarizeCluster(c *model.Cluster) map[string]any {
	return map[string]any{
		"id": c.ID, "name": c.Name, "status": c.Status, "status_reason": c.StatusReason,
		"online": c.OnlineCount(), "total": c.TotalCount(),
		"primary_node_id": c.PrimaryNodeID, "updated_at": c.UpdatedAt.UnixMilli(),
	}
}

// actionVerb mengembalikan kata kerja singkat untuk judul aksi pada node.
func (e *Engine) actionVerb(action string) string {
	lang := e.Lang()
	switch action {
	case "start":
		return i18n.T(lang, "verb.start")
	case "stop":
		return i18n.T(lang, "verb.stop")
	case "restart":
		return i18n.T(lang, "verb.restart")
	case "promote":
		return i18n.T(lang, "verb.promote")
	}
	return model.ActionLabel(lang, action)
}

package engine

import (
	"context"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// ---------------------------------------------------------------------------
// Node service view
// ---------------------------------------------------------------------------

// NodeView adalah data node untuk halaman detail cluster (list MySQL yang berjalan).
type NodeView struct {
	*model.Node
	IsPrimary    bool
	IsMember     bool
	Info         *model.ServerInfo
	InfoError    string
	Overrides    int
	CanBePrimary bool
	CanQuery     bool
}

// ClusterDetail adalah kumpulan data halaman detail cluster.
type ClusterDetail struct {
	Cluster     *model.Cluster
	PrimaryNode *model.Node
	NodeViews   []NodeView
	InfoErrors  int
}

// LoadClusterDetail mengambil cluster beserta info runtime tiap node.
// Info diambil paralel; node offline tidak menghasilkan error yang mengganggu.
func (e *Engine) LoadClusterDetail(clusterID string, refresh bool) (*ClusterDetail, error) {
	c := e.GetCluster(clusterID)
	if c == nil {
		return nil, e.errT("err.cluster_not_found")
	}
	prov := e.provisionerForCluster(c)
	views := make([]NodeView, len(c.Nodes))
	type indexedInfo struct {
		i    int
		info *model.ServerInfo
		err  error
	}
	ch := make(chan indexedInfo, len(c.Nodes))
	for i, nd := range c.Nodes {
		views[i] = NodeView{
			Node:      nd,
			IsPrimary: c.IsPrimary(nd),
			IsMember:  nd.Role == model.RoleMember,
			CanQuery:  nd.Status == model.NodeOnline,
			CanBePrimary: nd.Status == model.NodeOnline && !c.IsPrimary(nd) &&
				(c.IsReplication() || c.IsSinglePrimary()),
		}
		if nd.Status != model.NodeOnline {
			continue
		}
		go func(i int, spec NodeSpec) {
			if !refresh {
				ch <- indexedInfo{i, nil, nil}
				return
			}
			info, err := prov.Inspect(e.ctx, spec)
			ch <- indexedInfo{i, info, err}
		}(i, specForNode(c, nd, i))
	}
	details := &ClusterDetail{Cluster: c, PrimaryNode: c.PrimaryNode(), NodeViews: views}
	received := 0
	checkedNodes := 0
	for _, nd := range c.Nodes {
		if nd.Status == model.NodeOnline {
			checkedNodes++
		}
	}
	for received < checkedNodes {
		select {
		case <-e.ctx.Done():
			return details, e.ctx.Err()
		case r := <-ch:
			received++
			views[r.i].Info = r.info
			if r.err != nil {
				views[r.i].InfoError = r.err.Error()
				details.InfoErrors++
			}
		}
	}
	details.NodeViews = views
	return details, nil
}

// RefreshNodeInfo mengambil ulang info runtime satu node dan menyimpannya.
func (e *Engine) RefreshNodeInfo(clusterID, nodeID string) (*model.ServerInfo, error) {
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	nd, idx := e.findNodeLocked(c, nodeID)
	if nd == nil {
		e.mu.Unlock()
		return nil, e.errT("err.node_not_found")
	}
	if nd.Status != model.NodeOnline {
		e.mu.Unlock()
		return nil, e.errfT("err.node_offline_named", nd.Name)
	}
	spec := specForNode(c, nd, idx)
	e.mu.Unlock()

	info, err := e.provisionerForCluster(c).Inspect(e.ctx, spec)
	if err != nil {
		return nil, err
	}
	info.Role = nd.Role
	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		if x, _ := e.findNodeLocked(cl, nodeID); x != nil {
			x.Info = info
		}
		e.saveLocked()
	}
	e.mu.Unlock()
	return info, nil
}

// ---------------------------------------------------------------------------
// Konfigurasi
// ---------------------------------------------------------------------------

// NodeConfig adalah konfigurasi satu node beserta override tersimpan.
type NodeConfig struct {
	Node      NodeSummary
	Items     []model.ConfigItem
	Overrides map[string]string
	ReadOnly  bool
}

// NodeSummary adalah ringkasan node untuk header halaman.
type NodeSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	MySQL     string `json:"mysql_version"`
	CanEdit   bool   `json:"can_edit"`
	Mode      string `json:"mode"`
	ClusterID string `json:"cluster_id"`
}

// GetNodeConfig membaca konfigurasi node (live) dan menyisipkan override tersimpan.
func (e *Engine) GetNodeConfig(clusterID, nodeID string) (*NodeConfig, error) {
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	nd, idx := e.findNodeLocked(c, nodeID)
	if nd == nil {
		e.mu.Unlock()
		return nil, e.errT("err.node_not_found")
	}
	if nd.Status != model.NodeOnline {
		e.mu.Unlock()
		return nil, e.errfT("err.node_offline_named", nd.Name)
	}
	spec := specForNode(c, nd, idx)
	overrides := map[string]string{}
	for k, v := range nd.Overrides {
		overrides[k] = v
	}
	summary := NodeSummary{
		ID: nd.ID, Name: nd.Name, Host: nd.Host, Port: nd.Port, Role: nd.Role,
		Status: nd.Status, MySQL: c.Version, CanEdit: true, Mode: c.Mode, ClusterID: c.ID,
	}
	e.mu.Unlock()

	items, err := e.provisionerForCluster(c).ShowConfig(e.ctx, spec)
	if err != nil {
		return nil, err
	}
	// terapkan override agar tampilan mencerminkan nilai yang diinginkan pengguna
	for i := range items {
		if v, ok := overrides[items[i].Name]; ok {
			items[i].Value = v
			items[i].Overridden = v != items[i].Default
		}
	}
	return &NodeConfig{Node: summary, Items: items, Overrides: overrides}, nil
}

// ConfigChange adalah satu perubahan konfigurasi.
type ConfigChange struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// UpdateNodeConfig menerapkan perubahan konfigurasi dan menyimpan override.
func (e *Engine) UpdateNodeConfig(clusterID, nodeID string, changes []ConfigChange) (*NodeConfig, error) {
	if len(changes) == 0 {
		return nil, e.errT("err.no_changes")
	}
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	nd, idx := e.findNodeLocked(c, nodeID)
	if nd == nil {
		e.mu.Unlock()
		return nil, e.errT("err.node_not_found")
	}
	if nd.Status != model.NodeOnline {
		e.mu.Unlock()
		return nil, e.errfT("err.node_offline_named", nd.Name)
	}
	// validasi seluruh perubahan lebih dulu agar atomik dan gagal cepat (400)
	validated := make(map[string]string, len(changes))
	for _, ch := range changes {
		d, ok := ConfigDefinition(ch.Name)
		if !ok {
			e.mu.Unlock()
			return nil, e.errfT("err.config_var_unknown", ch.Name)
		}
		val, err := validateConfigValue(d, ch.Value)
		if err != nil {
			e.mu.Unlock()
			return nil, err
		}
		validated[ch.Name] = val
	}

	if e.hasRunningJobLocked(clusterID) {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_busy")
	}
	spec := specForNode(c, nd, idx)

	title := e.tr("job.title.config_update", nd.Name)
	job := e.createJobLocked(c, "action", "config", title, nd.ID)
	jobCopy := cloneJSON(job)
	e.mu.Unlock()
	e.broadcast("job", summarizeJob(jobCopy))

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		log := e.logger(job.ID)
		e.jobLog(job.ID, "info", "log.config.applying", len(validated), spec.NodeName)
		if err := e.provisionerForCluster(c).ApplyConfig(e.ctx, spec, validated, log); err != nil {
			e.failJob(job.ID, "%v", err)
			e.mu.Lock()
			if cl := e.findClusterLocked(clusterID); cl != nil {
				e.eventLocked(cl, nd, model.SeverityError, e.tr("event.config.failed", err.Error()))
				e.saveLocked()
			}
			e.mu.Unlock()
			return
		}
		e.mu.Lock()
		if cl := e.findClusterLocked(clusterID); cl != nil {
			if x, _ := e.findNodeLocked(cl, nodeID); x != nil {
				for name, val := range validated {
					x.SetOverride(name, val)
				}
			}
			e.eventLocked(cl, nd, model.SeveritySuccess, e.tr("event.config.updated", nd.Name, len(validated)))
			cl.UpdatedAt = time.Now()
			e.saveLocked()
		}
		e.mu.Unlock()
		e.finishJob(job.ID, model.JobSuccess, "")
		e.jobLog(job.ID, "ok", "log.config.applied")
	}()

	// kembalikan tampilan terbaru (nilai override langsung tercermin)
	cfg, err := e.GetNodeConfig(clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	cfg.ReadOnly = false
	return cfg, nil
}

// ResetNodeConfig menghapus semua override satu node (kembali ke konfigurasi server).
func (e *Engine) ResetNodeConfig(clusterID, nodeID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	nd, _ := e.findNodeLocked(c, nodeID)
	if nd == nil {
		return e.errT("err.node_not_found")
	}
	nd.Overrides = nil
	e.eventLocked(c, nd, model.SeverityInfo, e.tr("event.config.override_cleared", nd.Name))
	e.saveLocked()
	return nil
}

// ---------------------------------------------------------------------------
// Query console
// ---------------------------------------------------------------------------

// ExecuteQuery menjalankan SQL pada node target.
// Bila nodeID kosong, query dijalankan pada primary cluster.
func (e *Engine) ExecuteQuery(clusterID, nodeID, statement string) (*model.QueryResult, error) {
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return nil, e.errT("err.sql_empty")
	}
	if len(statement) > 256*1024 {
		return nil, e.errT("err.sql_too_long")
	}
	// Pembatasan query console: mode hanya-baca dan batas waktu eksekusi.
	qcfg := e.Settings().Query
	if qcfg.ReadOnly && !allStatementsReadOnly(statement) {
		return nil, e.errT("err.query_readonly")
	}
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	var nd *model.Node
	var idx int
	if nodeID == "" {
		nd = c.PrimaryNode()
		if nd == nil {
			e.mu.Unlock()
			return nil, e.errT("err.no_primary_choose_node")
		}
		idx = indexOfNode(c.Nodes, nd.ID)
	} else {
		nd, idx = e.findNodeLocked(c, nodeID)
		if nd == nil {
			e.mu.Unlock()
			return nil, e.errT("err.node_not_found")
		}
	}
	if nd.Status != model.NodeOnline {
		e.mu.Unlock()
		return nil, e.errfT("err.node_offline_named", nd.Name)
	}
	spec := specForNode(c, nd, idx)
	mode := c.Mode
	clusterName := c.Name
	nodeName := nd.Name
	nodeIDResolved := nd.ID
	e.mu.Unlock()

	// Batch: beberapa pernyataan dipisah titik koma dijalankan berurutan.
	// Bila ada yang gagal, hasil tetap dikembalikan untuk yang sudah jalan
	// lewat error yang menyertakan pesannya.
	if isBatch(statement) {
		return e.runBatchQuery(clusterID, clusterName, nodeIDResolved, nodeName, mode, spec, statement)
	}

	// Batas waktu eksekusi query bila diatur.
	ctx := e.ctx
	var cancel context.CancelFunc
	if qcfg.TimeoutSeconds > 0 {
		ctx, cancel = context.WithTimeout(e.ctx, time.Duration(qcfg.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	res, err := e.provisionerForCluster(c).RunQuery(ctx, spec, statement)
	if err != nil {
		e.queryLog.Add(model.QueryHistoryItem{
			ClusterID: clusterID, ClusterName: clusterName,
			NodeID: nodeIDResolved, NodeName: nodeName,
			Statement: statement, Success: false, Error: err.Error(),
			At: time.Now(),
		})
		return nil, err
	}
	if res.NodeName == "" {
		res.NodeName = nd.Name
	}
	if res.NodeID == "" {
		res.NodeID = nd.ID
	}
	e.queryLog.Add(model.QueryHistoryItem{
		ClusterID: clusterID, ClusterName: clusterName,
		NodeID: res.NodeID, NodeName: res.NodeName,
		Statement: statement, Kind: res.Kind, Success: true,
		RowCount: res.RowCount, Affected: res.Affected,
		DurationMS: res.DurationMS, At: time.Now(),
	})
	return res, nil
}

// QueryHistory mengembalikan riwayat query console (terbaru dulu).
func (e *Engine) QueryHistory(limit int) []model.QueryHistoryItem {
	return e.queryLog.List(limit)
}

// runBatchQuery menjalankan beberapa pernyataan SQL secara berurutan pada satu
// node lalu menggabungkan hasilnya. Bila salah satu gagal, pernyataan
// berikutnya tidak dijalankan dan hasil yang sudah ada dikembalikan bersama
// error.
func (e *Engine) runBatchQuery(clusterID, clusterName, nodeID, nodeName, mode string, spec NodeSpec, statement string) (*model.QueryResult, error) {
	stmts := splitStatements(statement)
	if len(stmts) == 0 {
		return nil, e.errT("err.sql_empty")
	}
	prov := e.provisionerForCluster(e.GetCluster(clusterID))
	results := make([]*model.QueryResult, 0, len(stmts))
	qcfg := e.Settings().Query
	ctx := e.ctx
	var cancel context.CancelFunc
	if qcfg.TimeoutSeconds > 0 {
		ctx, cancel = context.WithTimeout(e.ctx, time.Duration(qcfg.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	for i, s := range stmts {
		res, err := prov.RunQuery(ctx, spec, s)
		if err != nil {
			// Catat kegagalan lalu kembalikan hasil parsial + error.
			e.queryLog.Add(model.QueryHistoryItem{
				ClusterID: clusterID, ClusterName: clusterName,
				NodeID: nodeID, NodeName: nodeName,
				Statement: s, Success: false, Error: err.Error(), At: time.Now(),
			})
			if len(results) > 0 {
				out := batchResult(results)
				return out, e.errfT("err.sql_batch_failed", i+1, len(stmts), err.Error())
			}
			return nil, err
		}
		results = append(results, res)
		e.queryLog.Add(model.QueryHistoryItem{
			ClusterID: clusterID, ClusterName: clusterName,
			NodeID: res.NodeID, NodeName: res.NodeName,
			Statement: s, Kind: res.Kind, Success: true,
			RowCount: res.RowCount, Affected: res.Affected,
			DurationMS: res.DurationMS, At: time.Now(),
		})
	}
	return batchResult(results), nil
}

// ClearQueryHistory mengosongkan riwayat query console.
func (e *Engine) ClearQueryHistory() { e.queryLog.Clear() }

// ---------------------------------------------------------------------------
// Switchover primary
// ---------------------------------------------------------------------------

// Switchover mempromosikan node target menjadi primary.
// Untuk replication, primary lama diubah menjadi replica. Untuk GR single-primary,
// memakai group_replication_set_as_primary.
func (e *Engine) Switchover(clusterID, targetNodeID string) (*model.Job, error) {
	if strings.TrimSpace(targetNodeID) == "" {
		return nil, e.errT("err.node_required")
	}
	return e.Action(clusterID, ActionRequest{Action: "promote", NodeID: targetNodeID})
}

// ---------------------------------------------------------------------------
// Util untuk view
// ---------------------------------------------------------------------------

// NodeSummaries mengembalikan ringkasan semua node (untuk picker UI).
func (e *Engine) NodeSummaries(clusterID string) []NodeSummary {
	c := e.GetCluster(clusterID)
	if c == nil {
		return nil
	}
	out := make([]NodeSummary, 0, len(c.Nodes))
	for _, nd := range c.Nodes {
		out = append(out, NodeSummary{
			ID: nd.ID, Name: nd.Name, Host: nd.Host, Port: nd.Port, Role: nd.Role,
			Status: nd.Status, MySQL: c.Version, CanEdit: nd.Status == model.NodeOnline,
			Mode: c.Mode, ClusterID: c.ID,
		})
	}
	return out
}

var _ = context.Background

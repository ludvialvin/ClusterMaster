package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// SandboxProvisioner mensimulasikan operasi MySQL tanpa server nyata.
// Dipakai untuk demo, pengembangan, dan pengujian.
type SandboxProvisioner struct {
	st *SandboxState
}

// NewSandboxProvisioner membuat provisioner sandbox dengan state internalnya.
func NewSandboxProvisioner() *SandboxProvisioner {
	return &SandboxProvisioner{st: NewSandboxState()}
}

func (p *SandboxProvisioner) Mode() string { return model.ModeSandbox }

// step mensimulasikan satu langkah operasi (dengan delay kecil agar progress terlihat).
func (p *SandboxProvisioner) step(ctx context.Context, log LogFn, level, format string, args ...any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(120 * time.Millisecond):
	}
	log(level, format, args...)
	return nil
}

func (p *SandboxProvisioner) DeployNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	p.st.ResetNode(spec.NodeID)
	if err := p.step(ctx, log, "info", "Menyiapkan direktori data MySQL %s di %s", spec.Version, spec.Host); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "Menulis konfigurasi /etc/mysql/clustermaster.cnf (server_id=%d, gtid_mode=ON)", spec.ServerID); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "Inisialisasi datadir dan start service mysqld di port %d", spec.Port); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "MySQL %s siap di %s (server_id=%d)", spec.Version, spec.PrimaryAddr(), spec.ServerID)
}

func (p *SandboxProvisioner) PreparePrimary(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "Membuat user replikasi '%s'@'%%' di primary %s", spec.Config.ReplUser, spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Primary %s siap menerima replikasi", spec.NodeName)
}

func (p *SandboxProvisioner) SetupReplication(ctx context.Context, replica NodeSpec, primary NodeSpec, log LogFn) error {
	semi := ""
	if replica.Topology == model.TopologySemiSync {
		semi = " (semi-sync)"
	}
	if err := p.step(ctx, log, "info", "CHANGE REPLICATION SOURCE TO SOURCE_HOST='%s', SOURCE_PORT=%d%s", primary.Host, primary.Port, semi); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "START REPLICA pada %s (auto_position=1)", replica.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Replica %s terhubung ke primary %s (GTID auto-position aktif)", replica.NodeName, primary.NodeName)
}

func (p *SandboxProvisioner) ConfigureGroup(ctx context.Context, spec NodeSpec, peers []NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "SET GLOBAL group_replication_group_name='%s' pada %s", spec.Config.GroupName, spec.NodeName); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "SET GLOBAL group_replication_local_address='%s' (single_primary=%v)", spec.GRAddress(), spec.Topology == model.TopologySinglePrimary); err != nil {
		return err
	}
	var seeds []string
	for _, ps := range peers {
		if ps.NodeID == spec.NodeID {
			continue
		}
		seeds = append(seeds, ps.GRAddress())
	}
	return p.step(ctx, log, "ok", "Plugin group_replication dikonfigurasi (group_seeds=%s)", strings.Join(seeds, ","))
}

func (p *SandboxProvisioner) BootstrapGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "SET GLOBAL group_replication_bootstrap_group=ON; START GROUP_REPLICATION"); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s menjadi founder group replication (ONLINE)", spec.NodeName)
}

func (p *SandboxProvisioner) JoinGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "START GROUP_REPLICATION pada %s", spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s bergabung ke group (ONLINE)", spec.NodeName)
}

func (p *SandboxProvisioner) StartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "systemctl start mysqld (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOnline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s berjalan kembali", spec.NodeName)
}

func (p *SandboxProvisioner) StopNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "warn", "systemctl stop mysqld (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOffline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s dihentikan", spec.NodeName)
}

func (p *SandboxProvisioner) RestartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "systemctl restart mysqld (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOnline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s di-restart", spec.NodeName)
}

func (p *SandboxProvisioner) Promote(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "Menjalankan switchover / promote pada %s", spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s dipromosikan menjadi primary", spec.NodeName)
}

func (p *SandboxProvisioner) ReconfigureAsReplica(ctx context.Context, spec NodeSpec, primary NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "Mengubah %s menjadi replica dari %s", spec.NodeName, primary.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s sekarang replica dari %s", spec.NodeName, primary.NodeName)
}

// sandboxStats adalah status in-memory sandbox per node.
type sandboxStats struct {
	online      bool
	replIO      string
	replSQL     string
	lag         float64
	memberState string
	gtid        string
	cpu         float64
	mem         float64
	conn        int
	qps         int
	uptime      int64
	lastTick    time.Time

	// simulasi server nyata untuk fitur inspeksi/konfigurasi/query
	bootedAt time.Time
	config   map[string]string
	repo     *sandboxRepo
}

// SandboxState menyimpan statistik simulasi per node.
type SandboxState struct {
	nodes map[string]*sandboxStats
	rng   *rand.Rand
}

// NewSandboxState membuat state simulasi baru.
func NewSandboxState() *SandboxState {
	return &SandboxState{nodes: map[string]*sandboxStats{}, rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

func (s *SandboxState) get(nodeID string) *sandboxStats {
	st, ok := s.nodes[nodeID]
	if !ok {
		st = &sandboxStats{
			online: true, replIO: "Running", replSQL: "Running", memberState: "ONLINE",
			gtid: "0-100000-1", cpu: 4, mem: 22, conn: 3, qps: 20,
			bootedAt: time.Now(), config: map[string]string{}, repo: newSandboxRepo(nodeID),
		}
		s.nodes[nodeID] = st
	}
	if st.config == nil {
		st.config = map[string]string{}
	}
	if st.repo == nil {
		st.repo = newSandboxRepo(nodeID)
	}
	if st.bootedAt.IsZero() {
		st.bootedAt = time.Now()
	}
	return st
}

// ResetNode menghapus statistik node (dipakai saat deploy ulang).
func (s *SandboxState) ResetNode(nodeID string) { delete(s.nodes, nodeID) }

// DelNode menghapus node dari state sandbox.
func (s *SandboxState) DelNode(nodeID string) { delete(s.nodes, nodeID) }

// Tick memperbarui statistik simulasi untuk node dan mengembalikan hasilnya.
func (s *SandboxState) Tick(nodeID, role, status string) NodeStats {
	st := s.get(nodeID)
	st.lastTick = time.Now()
	online := status == model.NodeOnline
	st.online = online
	if !online {
		st.qps, st.conn, st.cpu = 0, 0, 0
		st.replIO, st.replSQL = "Connecting", "Connecting"
		return NodeStats{Online: false, ReplIO: "Connecting", ReplSQL: "Connecting"}
	}
	jitter := func(base, spread float64) float64 {
		v := base + (s.rng.Float64()-0.5)*spread
		if v < 0 {
			v = 0
		}
		return v
	}
	st.uptime += 5
	if role == model.RolePrimary {
		st.qps = int(jitter(120, 60))
		st.conn = int(jitter(12, 8))
		st.cpu = jitter(18, 12)
		st.mem = jitter(48, 8)
		st.lag = 0
	} else {
		st.qps = int(jitter(90, 40))
		st.conn = int(jitter(8, 6))
		st.cpu = jitter(12, 8)
		st.mem = jitter(42, 8)
		st.lag = jitter(1.2, 1.6)
	}
	if s.rng.Intn(3) == 0 {
		st.gtid = bumpGTID(st.gtid)
	}
	return NodeStats{
		Online: true, ReplIO: "Running", ReplSQL: "Running", Lag: st.lag,
		MemberState: st.memberState, GTID: st.gtid,
	}
}

// Metrics mengembalikan metrik CPU/mem/conn/QPS/uptime node.
func (s *SandboxState) Metrics(nodeID string) model.Metrics {
	st := s.get(nodeID)
	return model.Metrics{CPU: round1(st.cpu), Mem: round1(st.mem), Conn: st.conn, QPS: st.qps, UptimeSec: st.uptime}
}

// SetOffline memaksa node offline (mis. saat stop).
func (s *SandboxState) SetOffline(nodeID string) { s.get(nodeID).online = false }

// SetOnline memaksa node online (mis. saat start).
func (s *SandboxState) SetOnline(nodeID string) { s.get(nodeID).online = true }

func bumpGTID(gtid string) string {
	idx := strings.LastIndex(gtid, ":")
	if idx < 0 {
		return gtid + ":2"
	}
	var n int
	fmt.Sscanf(gtid[idx+1:], "%d", &n)
	return gtid[:idx+1] + fmt.Sprint(n+1)
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

// Rescan mengembalikan status simulasi node.
func (p *SandboxProvisioner) Rescan(ctx context.Context, spec NodeSpec, log LogFn) (NodeStats, error) {
	if err := p.step(ctx, log, "info", "Memeriksa status MySQL pada %s (%s)", spec.NodeName, spec.PrimaryAddr()); err != nil {
		return NodeStats{}, err
	}
	st := p.st.get(spec.NodeID)
	return NodeStats{
		Online: st.online, ReplIO: st.replIO, ReplSQL: st.replSQL, Lag: st.lag,
		MemberState: st.memberState, GTID: st.gtid,
	}, nil
}

// ---------------------------------------------------------------- inspeksi

// Inspect mengembalikan info runtime simulasi node.
func (p *SandboxProvisioner) Inspect(ctx context.Context, spec NodeSpec) (*model.ServerInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	dbs, tables := st.repo.Counts()
	cfg := func(name string) string {
		if v, ok := st.config[name]; ok {
			return v
		}
		if d, ok := ConfigDefinition(name); ok {
			return d.Default
		}
		return ""
	}
	uptime := int64(time.Since(st.bootedAt).Seconds())
	if uptime < 1 {
		uptime = 1
	}
	info := &model.ServerInfo{
		NodeID:           spec.NodeID,
		Version:          spec.Version + ".0",
		VersionComment:   "MySQL Community Server - GPL (sandbox)",
		Uptime:           uptime,
		ReadOnly:         cfg("read_only") == "ON",
		SuperReadOnly:    cfg("super_read_only") == "ON",
		ThreadsRunning:   st.qps / 40,
		ThreadsConnected: st.conn,
		MaxConnections:   atoiSafe(cfg("max_connections")),
		BinlogFormat:     cfg("binlog_format"),
		GtidMode:         cfg("gtid_mode"),
		ServerUUID:       "0000-0000-" + shortID(spec.NodeID),
		Databases:        dbs,
		Tables:           tables,
		DataSizeMB:       st.repo.DBSizeMB(),
		Source:           model.ModeSandbox,
		FetchedAt:        time.Now(),
	}
	info.Role = roleOfSpec(spec)
	info.ReplIO = st.replIO
	info.ReplSQL = st.replSQL
	info.Lag = round1(st.lag)
	info.MemberState = st.memberState
	return info, nil
}

func roleOfSpec(spec NodeSpec) string {
	switch spec.Type {
	case model.TypeGroupReplication:
		if spec.Topology == model.TopologyMultiPrimary {
			return "member"
		}
	}
	if spec.Index == 0 {
		return "primary"
	}
	return "replica"
}

func atoiSafe(s string) int {
	var n int
	fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[len(id)-8:]
}

// ShowConfig mengembalikan konfigurasi simulasi node.
func (p *SandboxProvisioner) ShowConfig(ctx context.Context, spec NodeSpec) ([]model.ConfigItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	return buildConfigItems(i18n.Current(), st.config), nil
}

// ApplyConfig menerapkan perubahan konfigurasi pada node sandbox.
func (p *SandboxProvisioner) ApplyConfig(ctx context.Context, spec NodeSpec, changes map[string]string, log LogFn) error {
	st := p.st.get(spec.NodeID)
	if !st.online {
		return errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	for name, raw := range changes {
		d, ok := ConfigDefinition(name)
		if !ok {
			return errors.New(msg("err.config_var_unknown", name))
		}
		val, err := validateConfigValue(d, raw)
		if err != nil {
			return err
		}
		st.config[name] = val
		mode := "SET GLOBAL"
		if !d.Dynamic {
			mode = "SET PERSIST"
		}
		_ = p.step(ctx, log, "info", "%s %s = %s pada %s", mode, name, val, spec.NodeName)
	}
	return nil
}

// RunQuery mengeksekusi SQL pada database simulasi.
func (p *SandboxProvisioner) RunQuery(ctx context.Context, spec NodeSpec, statement string) (*model.QueryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	started := time.Now()
	res, err := st.repo.run(statement)
	if err != nil {
		return nil, err
	}
	res.NodeID = spec.NodeID
	res.NodeName = spec.NodeName
	res.DurationMS = round1(float64(time.Since(started).Microseconds()) / 1000.0)
	res.ExecutedAt = time.Now()
	return res, nil
}

// DumpDatabase membuat dump SQL simulasi ke file sementara di control plane.
func (p *SandboxProvisioner) DumpDatabase(ctx context.Context, spec NodeSpec, databases []string, log LogFn) (string, int64, string, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, "", err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return "", 0, "", errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	if err := p.step(ctx, log, "info", "mysqldump --single-transaction --set-gtid-purged=ON %s", dumpTargets(databases)); err != nil {
		return "", 0, "", err
	}
	dir := os.TempDir()
	path := filepath.Join(dir, fmt.Sprintf("sandbox-%s-%d.sql", spec.NodeName, time.Now().UnixNano()))
	f, err := os.Create(path)
	if err != nil {
		return "", 0, "", err
	}
	hash := sha256.New()
	mw := io.MultiWriter(f, hash)

	names := databases
	if len(names) == 0 {
		names = st.repo.DatabaseNames()
	}
	fmt.Fprintf(mw, "-- ClusterMaster sandbox dump\n-- node %s (%s:%d)\n-- database: %s\n-- dibuat: %s\n\n",
		spec.NodeName, spec.Host, spec.Port, strings.Join(names, ", "), time.Now().Format(time.RFC3339))
	for _, db := range names {
		d, ok := st.repo.databases[db]
		if !ok {
			continue
		}
		fmt.Fprintf(mw, "CREATE DATABASE IF NOT EXISTS `%s`;\nUSE `%s`;\n\n", db, db)
		tnames := make([]string, 0, len(d.Tables))
		for name := range d.Tables {
			tnames = append(tnames, name)
		}
		sort.Strings(tnames)
		for _, name := range tnames {
			tbl := d.Tables[name]
			fmt.Fprintf(mw, "-- tabel %s (%d baris)\n", name, len(tbl.Rows))
			fmt.Fprintf(mw, "CREATE TABLE `%s` (%s);\n", name, strings.Join(tbl.Columns, ", "))
			for _, row := range tbl.Rows {
				vals := make([]string, len(row))
				for i, v := range row {
					vals[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
				}
				fmt.Fprintf(mw, "INSERT INTO `%s` VALUES (%s);\n", name, strings.Join(vals, ", "))
			}
			fmt.Fprintln(mw)
		}
	}
	// padding agar ukuran file terasa realistis
	fmt.Fprintf(mw, "-- checksum sandbox: %x\n", hash.Sum(nil)[:8])
	if err := f.Close(); err != nil {
		return "", 0, "", err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", 0, "", err
	}
	_ = p.step(ctx, log, "ok", "Dump selesai: %s", model.HumanSize(fi.Size()))
	return path, fi.Size(), fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func dumpTargets(databases []string) string {
	if len(databases) == 0 {
		return "--all-databases"
	}
	return strings.Join(databases, " ")
}

// RestoreDatabase memulihkan dump ke database simulasi (dihitung sebagai operasi sukses).
func (p *SandboxProvisioner) RestoreDatabase(ctx context.Context, spec NodeSpec, dumpPath string, log LogFn) error {
	st := p.st.get(spec.NodeID)
	if !st.online {
		return errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	fi, err := os.Stat(dumpPath)
	if err != nil {
		return wrapErr("err.read_dump", err)
	}
	if err := p.step(ctx, log, "info", "mysql < %s (%s) pada %s", filepath.Base(dumpPath), model.HumanSize(fi.Size()), spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Restore selesai pada %s", spec.NodeName)
}

// sandboxTick memperbarui metrik simulasi semua node cluster lalu menulis ke state.
func (e *Engine) sandboxTick(c *model.Cluster) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sandboxTickLocked(c)
}

// sandboxTickLocked sama dengan sandboxTick tetapi pemanggil sudah memegang lock.
func (e *Engine) sandboxTickLocked(c *model.Cluster) {
	for _, nd := range c.Nodes {
		st := e.sandbox.st.Tick(nd.ID, nd.Role, nd.Status)
		nd.ReplIO = st.ReplIO
		nd.ReplSQL = st.ReplSQL
		nd.Lag = round1(st.Lag)
		nd.MemberState = st.MemberState
		nd.GTID = st.GTID
		nd.Metrics = e.sandbox.st.Metrics(nd.ID)
		if st.Online {
			nd.LastSeen = time.Now()
		}
	}
	e.pushMetricLocked(c)
}

// pushMetricLocked menambahkan satu titik metrik agregat cluster.
func (e *Engine) pushMetricLocked(c *model.Cluster) {
	var qps, conn int
	var cpu float64
	online := 0
	var maxLag float64
	for _, nd := range c.Nodes {
		if nd.Status != model.NodeOnline {
			continue
		}
		online++
		qps += nd.Metrics.QPS
		conn += nd.Metrics.Conn
		cpu += nd.Metrics.CPU
		if nd.Lag > maxLag {
			maxLag = nd.Lag
		}
	}
	if online > 0 {
		cpu = round1(cpu / float64(online))
	}
	pt := model.MetricPoint{T: time.Now().Unix(), QPS: qps, Conn: conn, CPU: cpu, Lag: maxLag}
	c.History = append(c.History, pt)
	retention := e.st.Settings.Metrics.RetentionPoints
	if retention <= 0 || retention > maxHistoryLimit {
		retention = maxHistory
	}
	if len(c.History) > retention {
		c.History = c.History[len(c.History)-retention:]
	}
	e.checkMetricAlertsLocked(c, pt)
}

// monitorLoop menjalankan tick metrik tiap 5 detik untuk semua cluster.
func (e *Engine) monitorLoop() {
	defer e.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			e.tickAll()
		}
	}
}

// tickAll memperbarui metrik seluruh cluster.
func (e *Engine) tickAll() {
	e.mu.Lock()
	clusters := make([]*model.Cluster, 0, len(e.st.Clusters))
	for _, c := range e.st.Clusters {
		if c.Status == model.StatusDeploying || c.Status == model.StatusOffline {
			continue
		}
		if c.Mode == model.ModeSandbox {
			e.sandboxTickLocked(c)
		}
		clusters = append(clusters, c)
	}
	e.saveLocked()
	snap := make([]map[string]any, 0, len(clusters))
	for _, c := range clusters {
		snap = append(snap, map[string]any{
			"id": c.ID, "status": c.Status, "qps": lastQPS(c), "conn": lastConn(c),
			"lag": round1(c.MaxLag()), "history": c.History,
			"online": c.OnlineCount(), "total": c.TotalCount(),
		})
	}
	e.mu.Unlock()
	if len(snap) > 0 {
		e.broadcast("metrics", snap)
	}
}

func lastQPS(c *model.Cluster) int {
	if len(c.History) == 0 {
		return 0
	}
	return c.History[len(c.History)-1].QPS
}

func lastConn(c *model.Cluster) int {
	if len(c.History) == 0 {
		return 0
	}
	return c.History[len(c.History)-1].Conn
}

// BinlogPosition mengembalikan posisi binlog simulasi untuk PITR.
func (p *SandboxProvisioner) BinlogPosition(ctx context.Context, spec NodeSpec) (BinlogPos, error) {
	if err := ctx.Err(); err != nil {
		return BinlogPos{}, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return BinlogPos{}, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	// Posisi naik seiring waktu agar terlihat bergerak seperti server nyata.
	pos := time.Now().UnixNano() / 1e6
	return BinlogPos{
		GTIDExecuted: st.gtid,
		File:         "binlog.000001",
		Position:     pos,
	}, nil
}

// UpgradeMySQL mensimulasikan upgrade versi MySQL pada node sandbox.
func (p *SandboxProvisioner) UpgradeMySQL(ctx context.Context, spec NodeSpec, version string, log LogFn) error {
	if err := p.step(ctx, log, "info", "apt-get install mysql-server=%s (%s)", version, spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "MySQL di %s di-upgrade ke %s", spec.NodeName, version)
}

package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// pgDeploy melakukan deploy cluster PostgreSQL sandbox dan menunggu selesai.
func pgDeploy(t *testing.T, e *Engine, name string, nodes ...string) *model.Cluster {
	t.Helper()
	req := DeployRequest{
		Name: name, Type: model.TypePostgresStreaming, Topology: model.TopologyAsync,
		Version: "16", Mode: model.ModeSandbox,
	}
	for _, n := range nodes {
		req.Nodes = append(req.Nodes, NodeInput{Name: n})
	}
	c, job, err := e.Deploy(req)
	if err != nil {
		t.Fatalf("deploy PG: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("deploy PG gagal: %s", j.Error)
	}
	return e.GetCluster(c.ID)
}

// TestPostgresDeploy memastikan cluster PostgreSQL dapat di-deploy di sandbox
// dan engine-nya tercatat sebagai postgres.
func TestPostgresDeploy(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-demo", "pg-1", "pg-2")
	if c == nil {
		t.Fatal("cluster hilang")
	}
	if model.EngineOf(c) != model.EnginePostgres {
		t.Errorf("engine=%q, ingin postgres", model.EngineOf(c))
	}
	if !c.IsPostgres() {
		t.Error("IsPostgres seharusnya true")
	}
	if c.Version != "16" {
		t.Errorf("versi=%q", c.Version)
	}
	if c.OnlineCount() != 2 {
		t.Errorf("node online %d, ingin 2", c.OnlineCount())
	}
}

// TestPostgresVersionsValidated memastikan versi MySQL ditolak untuk PG dan
// sebaliknya.
func TestPostgresVersionsValidated(t *testing.T) {
	e := newTestEngine(t)
	req := DeployRequest{
		Name: "pg-badver", Type: model.TypePostgresStreaming, Topology: model.TopologyAsync,
		Version: "8.4", Nodes: []NodeInput{{Name: "pg-1"}},
	}
	if _, _, err := e.Deploy(req); err == nil {
		t.Error("versi MySQL pada cluster PostgreSQL seharusnya ditolak")
	}
	// Versi PG pada cluster MySQL juga ditolak.
	req = DeployRequest{
		Name: "mysql-badver", Type: model.TypeReplication, Topology: model.TopologyAsync,
		Version: "16", Nodes: []NodeInput{{Name: "db-1"}},
	}
	if _, _, err := e.Deploy(req); err == nil {
		t.Error("versi PostgreSQL pada cluster MySQL seharusnya ditolak")
	}
}

// TestPostgresQueryConsole memastikan query console memakai runner PostgreSQL.
func TestPostgresQueryConsole(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-query", "pg-1", "pg-2")

	res, err := e.ExecuteQuery(c.ID, "", "SELECT 1")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if res.RowCount != 1 || len(res.Columns) == 0 {
		t.Errorf("hasil query PG: %+v", res)
	}
	// DDL dikenali.
	res, err = e.ExecuteQuery(c.ID, "", "CREATE TABLE app.t (id int)")
	if err != nil {
		t.Fatalf("DDL: %v", err)
	}
	if res.Kind != "ddl" {
		t.Errorf("kind=%q, ingin ddl", res.Kind)
	}
}

// TestPostgresConfigCatalog memastikan katalog konfigurasi PG dapat dibaca dan
// divalidasi.
func TestPostgresConfigCatalog(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-config", "pg-1")

	items, err := e.provisionerForCluster(c).ShowConfig(e.ctx, specForNode(c, c.Nodes[0], 0))
	if err != nil {
		t.Fatalf("ShowConfig: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("katalog PG kosong")
	}
	found := map[string]bool{}
	for _, it := range items {
		found[it.Name] = true
	}
	for _, want := range []string{"max_connections", "shared_buffers", "wal_level"} {
		if !found[want] {
			t.Errorf("variabel %s tidak ada di katalog", want)
		}
	}

	// Validasi tipe: nilai bukan angka ditolak.
	d, ok := PostgresConfigDefinition("max_connections")
	if !ok {
		t.Fatal("definisi max_connections tidak ada")
	}
	if _, err := validatePostgresConfigValue(d, "banyak"); err == nil {
		t.Error("nilai non-angka seharusnya ditolak")
	}
	if v, err := validatePostgresConfigValue(d, "200"); err != nil || v != "200" {
		t.Errorf("nilai valid: %q %v", v, err)
	}
	// Batas rentang.
	if _, err := validatePostgresConfigValue(d, "1"); err == nil {
		t.Error("nilai di bawah minimum seharusnya ditolak")
	}
}

// TestPostgresSwitchover memastikan promote bekerja pada cluster PG.
func TestPostgresSwitchover(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-promote", "pg-1", "pg-2")

	primary := c.PrimaryNode()
	if primary == nil {
		t.Fatal("primary tidak ada")
	}
	// Pilih standby.
	var standby *model.Node
	for _, nd := range c.Nodes {
		if nd.ID != primary.ID {
			standby = nd
		}
	}
	if standby == nil {
		t.Fatal("standby tidak ada")
	}
	job, err := e.Action(c.ID, ActionRequest{Action: "promote", NodeID: standby.ID})
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("promote gagal: %s", j.Error)
	}
	after := e.GetCluster(c.ID)
	if after.PrimaryNode() == nil || after.PrimaryNode().ID != standby.ID {
		t.Error("primary tidak berpindah ke standby")
	}
}

// TestPostgresBackupSandbox memastikan dump sandbox PG menghasilkan file.
func TestPostgresBackupSandbox(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-backup", "pg-1", "pg-2")

	target, err := e.CreateTarget(BackupTargetInput{
		Name: "pg-tgt", Type: model.BackupTargetLocal, Path: t.TempDir(), Enabled: true,
	})
	if err != nil {
		t.Fatalf("target: %v", err)
	}
	job, err := e.RunBackup(c.ID, BackupRequest{TargetID: target.ID})
	if err != nil {
		t.Fatalf("RunBackup: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("backup PG gagal: %s", j.Error)
	}
	list := e.ListBackups(c.ID, 10)
	if len(list) == 0 {
		t.Fatal("tidak ada backup tercatat")
	}
	if list[0].SizeBytes == 0 {
		t.Error("ukuran backup 0")
	}
}

// TestEngineOfLegacyState memastikan state lama tanpa field engine terbaca
// sebagai MySQL.
func TestEngineOfLegacyState(t *testing.T) {
	c := &model.Cluster{Type: model.TypeReplication}
	if got := model.EngineOf(c); got != model.EngineMySQL {
		t.Errorf("cluster lama engine=%q, ingin mysql", got)
	}
	// Cluster bertipe postgres_* tanpa field engine tetap dikenali.
	c2 := &model.Cluster{Type: model.TypePostgresStreaming}
	if got := model.EngineOf(c2); got != model.EnginePostgres {
		t.Errorf("cluster pg tanpa engine=%q, ingin postgres", got)
	}
}

// TestPostgresStandbyRole memastikan node non-primary pada cluster PostgreSQL
// memakai role standby.
func TestPostgresStandbyRole(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-role", "pg-1", "pg-2", "pg-3")

	primary := c.PrimaryNode()
	if primary == nil {
		t.Fatal("primary tidak ada")
	}
	standbys := 0
	for _, nd := range c.Nodes {
		if nd.ID == primary.ID {
			if nd.Role != model.RolePrimary {
				t.Errorf("primary role=%q", nd.Role)
			}
			continue
		}
		if nd.Role != model.RoleStandby {
			t.Errorf("node %s role=%q, ingin standby", nd.Name, nd.Role)
		}
		standbys++
	}
	if standbys != 2 {
		t.Errorf("standby=%d, ingin 2", standbys)
	}
}

// TestPostgresMonitoringPoll memastikan polling monitoring bekerja untuk
// cluster PostgreSQL (mode sandbox tidak butuh SSH, tetapi rescan harus benar).
func TestPostgresMonitoringPoll(t *testing.T) {
	e := newTestEngine(t)
	c := pgDeploy(t, e, "pg-mon", "pg-1", "pg-2")

	// Rescan tiap node lewat provisioner cluster.
	prov := e.provisionerForCluster(c)
	for i, nd := range c.Nodes {
		stats, err := prov.Rescan(e.ctx, specForNode(c, nd, i), nil)
		if err != nil {
			t.Fatalf("rescan %s: %v", nd.Name, err)
		}
		if !stats.Online {
			t.Errorf("node %s seharusnya online", nd.Name)
		}
	}
}

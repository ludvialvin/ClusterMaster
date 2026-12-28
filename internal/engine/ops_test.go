package engine

import (
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/store"
)

func waitJob(t *testing.T, e *Engine, id string) *model.Job {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if j := e.GetJob(id); j != nil && j.Status != model.JobRunning {
			return j
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("job %s tidak selesai dalam batas waktu", id)
	return nil
}

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	if testing.Short() {
		t.Skip("skip tes engine di mode -short")
	}
	st := &model.State{Settings: model.Settings{Mode: model.ModeSandbox, DefaultVersion: "8.4"}}
	e := New(st, store.Open(""))
	t.Cleanup(e.Close)
	return e
}

func mustDeploy(t *testing.T, e *Engine, req DeployRequest) (*model.Cluster, *model.Job) {
	t.Helper()
	_, job, err := e.Deploy(req)
	if err != nil {
		t.Fatalf("deploy gagal: %v", err)
	}
	j := waitJob(t, e, job.ID)
	if j.Status != model.JobSuccess {
		t.Fatalf("job deploy gagal: %v", j.Error)
	}
	clusters := e.ListClusters()
	if len(clusters) == 0 {
		t.Fatal("cluster tidak terbentuk")
	}
	return clusters[len(clusters)-1], j
}

func TestDeployReplication(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "demo-repl", Type: model.TypeReplication, Topology: model.TopologyAsync,
		Nodes: []NodeInput{{Name: "db-1"}, {Name: "db-2"}, {Name: "db-3"}},
	})
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s reason=%s", c.Status, c.StatusReason)
	}
	if c.OnlineCount() != 3 {
		t.Fatalf("online=%d", c.OnlineCount())
	}
	if p := c.PrimaryNode(); p == nil || p.Name != "db-1" {
		t.Fatalf("primary salah: %v", p)
	}
	for i := 1; i < len(c.Nodes); i++ {
		if c.Nodes[i].Role != model.RoleReplica {
			t.Fatalf("node %s role=%s", c.Nodes[i].Name, c.Nodes[i].Role)
		}
	}
}

func TestDeployGroupReplicationSinglePrimary(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "demo-gr", Type: model.TypeGroupReplication, Topology: model.TopologySinglePrimary,
		Nodes: []NodeInput{{Name: "gr-1"}, {Name: "gr-2"}, {Name: "gr-3"}},
	})
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s reason=%s", c.Status, c.StatusReason)
	}
	if !c.IsGroupReplication() || !c.IsSinglePrimary() {
		t.Fatal("tipe/topologi tidak tersimpan benar")
	}
	for _, nd := range c.Nodes {
		if nd.MemberState != "ONLINE" {
			t.Fatalf("node %s member_state=%s", nd.Name, nd.MemberState)
		}
	}
	if p := c.PrimaryNode(); p == nil || p.Name != "gr-1" {
		t.Fatalf("primary salah: %v", p)
	}
}

func TestDeployGroupReplicationMultiPrimary(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "demo-gr-multi", Type: model.TypeGroupReplication, Topology: model.TopologyMultiPrimary,
		Nodes: []NodeInput{{Name: "m-1"}, {Name: "m-2"}, {Name: "m-3"}},
	})
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s reason=%s", c.Status, c.StatusReason)
	}
	if c.PrimaryNode() != nil {
		t.Fatal("multi-primary tidak boleh punya primary tunggal")
	}
	for _, nd := range c.Nodes {
		if nd.Role != model.RoleMember {
			t.Fatalf("node %s role=%s", nd.Name, nd.Role)
		}
	}
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name string
		req  DeployRequest
	}{
		{"nama kosong", DeployRequest{Type: model.TypeReplication}},
		{"nama invalid", DeployRequest{Name: "Bad Name!", Type: model.TypeReplication}},
		{"tipe invalid", DeployRequest{Name: "ok-name", Type: "galera"}},
		{"topologi tak cocok", DeployRequest{Name: "ok-name", Type: model.TypeReplication, Topology: model.TopologySinglePrimary}},
		{"versi invalid", DeployRequest{Name: "ok-name", Type: model.TypeReplication, Version: "5.7"}},
		{"node duplikat", DeployRequest{Name: "ok-name", Type: model.TypeReplication, Nodes: []NodeInput{{Name: "db-1"}, {Name: "db-1"}}}},
		{"host duplikat", DeployRequest{Name: "ok-name", Type: model.TypeReplication, Mode: model.ModeSSH, SSH: model.SSHConfig{User: "root"}, Nodes: []NodeInput{{Name: "db-1", Host: "10.0.0.1"}, {Name: "db-2", Host: "10.0.0.1"}}}},
		{"ssh tanpa user", DeployRequest{Name: "ok-name", Type: model.TypeReplication, Mode: model.ModeSSH, Nodes: []NodeInput{{Name: "db-1", Host: "10.0.0.1"}}}},
		{"gr ssh < 3 node", DeployRequest{Name: "ok-name", Type: model.TypeGroupReplication, Mode: model.ModeSSH, SSH: model.SSHConfig{User: "root"}, Nodes: []NodeInput{{Name: "db-1", Host: "10.0.0.1"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r DeployRequest
			r = tc.req
			if err := r.normalizeAndValidate(); err == nil {
				t.Fatalf("seharusnya gagal validasi untuk %s", tc.name)
			}
		})
	}
}

func TestReplicationFailover(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "failover-repl", Type: model.TypeReplication, Topology: model.TopologySemiSync,
		Nodes: []NodeInput{{Name: "db-1"}, {Name: "db-2"}, {Name: "db-3"}},
	})
	primary := c.PrimaryNode()
	replica := c.Nodes[1]

	// stop primary -> degraded, tanpa primary
	job, err := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: primary.ID})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("stop gagal: %s", j.Error)
	}
	c = e.GetCluster(c.ID)
	if c.Status != model.StatusDegraded {
		t.Fatalf("status=%s", c.Status)
	}
	if c.PrimaryNode() != nil {
		t.Fatal("primary seharusnya kosong setelah primary dihentikan")
	}

	// promote replica -> primary baru, tetap degraded karena 1 node offline
	job, err = e.Action(c.ID, ActionRequest{Action: "promote", NodeID: replica.ID})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("promote gagal: %s", j.Error)
	}
	c = e.GetCluster(c.ID)
	if c.Status != model.StatusDegraded {
		t.Fatalf("status=%s", c.Status)
	}
	if p := c.PrimaryNode(); p == nil || p.ID != replica.ID {
		t.Fatalf("primary tidak berpindah: %v", p)
	}
	if c.Nodes[0].Role != model.RoleReplica {
		t.Fatalf("primary lama role=%s", c.Nodes[0].Role)
	}

	// start node lama -> healthy lagi
	job, err = e.Action(c.ID, ActionRequest{Action: "start", NodeID: primary.ID})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("start gagal: %s", j.Error)
	}
	c = e.GetCluster(c.ID)
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s reason=%s", c.Status, c.StatusReason)
	}
}

func TestGroupReplicationPromote(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "promote-gr", Type: model.TypeGroupReplication, Topology: model.TopologySinglePrimary,
		Nodes: []NodeInput{{Name: "g-1"}, {Name: "g-2"}, {Name: "g-3"}},
	})
	target := c.Nodes[1]
	job, err := e.Action(c.ID, ActionRequest{Action: "promote", NodeID: target.ID})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("promote gagal: %s", j.Error)
	}
	c = e.GetCluster(c.ID)
	if p := c.PrimaryNode(); p == nil || p.ID != target.ID {
		t.Fatalf("primary salah: %v", p)
	}
	if c.Nodes[0].Role != model.RoleReplica {
		t.Fatalf("primary lama role=%s", c.Nodes[0].Role)
	}
}

func TestGroupReplicationQuorum(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "quorum-gr", Type: model.TypeGroupReplication, Topology: model.TopologySinglePrimary,
		Nodes: []NodeInput{{Name: "q-1"}, {Name: "q-2"}, {Name: "q-3"}},
	})
	// hentikan 2 dari 3 node -> kehilangan quorum
	for _, nd := range c.Nodes[1:3] {
		job, err := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: nd.ID})
		if err != nil {
			t.Fatal(err)
		}
		if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
			t.Fatalf("stop gagal: %s", j.Error)
		}
	}
	c = e.GetCluster(c.ID)
	if c.Status != model.StatusOffline {
		t.Fatalf("status=%s, seharusnya offline (kehilangan quorum)", c.Status)
	}
}

func TestAddNodeAndDestroy(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "scale-repl", Type: model.TypeReplication, Topology: model.TopologyAsync,
		Nodes: []NodeInput{{Name: "s-1"}, {Name: "s-2"}},
	})
	job, err := e.Action(c.ID, ActionRequest{Action: "add_node", Node: &NodeInput{Name: "s-3"}})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("add_node gagal: %s", j.Error)
	}
	c = e.GetCluster(c.ID)
	if len(c.Nodes) != 3 || c.OnlineCount() != 3 {
		t.Fatalf("nodes=%d online=%d", len(c.Nodes), c.OnlineCount())
	}
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s reason=%s", c.Status, c.StatusReason)
	}

	job, err = e.Action(c.ID, ActionRequest{Action: "destroy"})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("destroy gagal: %s", j.Error)
	}
	if e.GetCluster(c.ID) != nil {
		t.Fatal("cluster seharusnya terhapus")
	}
}

func TestConcurrentActionRejected(t *testing.T) {
	e := newTestEngine(t)
	c, _ := mustDeploy(t, e, DeployRequest{
		Name: "busy-repl", Type: model.TypeReplication, Topology: model.TopologyAsync,
		Nodes: []NodeInput{{Name: "b-1"}, {Name: "b-2"}},
	})
	// mulai restart (berjalan ~1 detik di sandbox)
	job, err := e.Action(c.ID, ActionRequest{Action: "restart", NodeID: c.Nodes[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Action(c.ID, ActionRequest{Action: "restart", NodeID: c.Nodes[1].ID}); err == nil {
		t.Fatal("aksi kedua seharusnya ditolak saat masih ada operasi berjalan")
	}
	waitJob(t, e, job.ID)
}

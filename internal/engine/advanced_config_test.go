package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestDeployCustomPorts memastikan BasePort/GRPort dipakai untuk node dan
// disimpan di ClusterConfig.
func TestDeployCustomPorts(t *testing.T) {
	e := newTestEngine(t)
	req := DeployRequest{
		Name: "ports-demo", Type: model.TypeReplication, Topology: model.TopologyAsync,
		BasePort: 4400, GRPort: 44061,
		Nodes: []NodeInput{{Name: "db-1"}, {Name: "db-2"}},
	}
	c, job, err := e.Deploy(req)
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("deploy gagal: %s", j.Error)
	}
	got := e.GetCluster(c.ID)
	if got.Config.BasePort != 4400 || got.Config.GRPort != 44061 {
		t.Errorf("config port: base=%d gr=%d", got.Config.BasePort, got.Config.GRPort)
	}
	if got.Nodes[0].Port != 4400 {
		t.Errorf("node[0] port=%d, ingin 4400", got.Nodes[0].Port)
	}
	if got.Nodes[1].Port != 4401 {
		t.Errorf("node[1] port=%d, ingin 4401", got.Nodes[1].Port)
	}
}

// TestDeployInvalidPorts memastikan port di luar rentang ditolak.
func TestDeployInvalidPorts(t *testing.T) {
	e := newTestEngine(t)

	req := DeployRequest{
		Name: "bad-port", Type: model.TypeReplication, Topology: model.TopologyAsync,
		BasePort: 70000,
		Nodes:    []NodeInput{{Name: "db-1"}},
	}
	if _, _, err := e.Deploy(req); err == nil {
		t.Error("base port 70000 seharusnya ditolak")
	}

	req = DeployRequest{
		Name: "bad-grport", Type: model.TypeReplication, Topology: model.TopologyAsync,
		GRPort: -1,
		Nodes:  []NodeInput{{Name: "db-1"}},
	}
	if _, _, err := e.Deploy(req); err == nil {
		t.Error("gr port negatif seharusnya ditolak")
	}
}

// TestDeployExtraParams memastikan variabel MySQL tambahan diterapkan ke
// semua node setelah deployment.
func TestDeployExtraParams(t *testing.T) {
	e := newTestEngine(t)
	req := DeployRequest{
		Name: "extra-demo", Type: model.TypeReplication, Topology: model.TopologyAsync,
		ExtraParams: map[string]string{
			"innodb_buffer_pool_size": "134217728",
			"max_connections":         "200",
		},
		Nodes: []NodeInput{{Name: "db-1"}, {Name: "db-2"}},
	}
	c, job, err := e.Deploy(req)
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("deploy gagal: %s", j.Error)
	}
	got := e.GetCluster(c.ID)
	if len(got.Config.ExtraParams) != 2 {
		t.Fatalf("extra params tersimpan %d", len(got.Config.ExtraParams))
	}
	// Nilai harus tampak pada konfigurasi tiap node (lewat ShowConfig).
	for _, nd := range got.Nodes {
		spec := specForNode(got, nd, indexOfNode(got.Nodes, nd.ID))
		items, err := e.provisionerFor(got.Mode).ShowConfig(e.ctx, spec)
		if err != nil {
			t.Fatalf("ShowConfig %s: %v", nd.Name, err)
		}
		found := map[string]string{}
		for _, it := range items {
			found[it.Name] = it.Value
		}
		if found["max_connections"] != "200" {
			t.Errorf("%s: max_connections=%q, ingin 200", nd.Name, found["max_connections"])
		}
		if found["innodb_buffer_pool_size"] != "134217728" {
			t.Errorf("%s: innodb_buffer_pool_size=%q", nd.Name, found["innodb_buffer_pool_size"])
		}
	}
}

// TestDeployUnknownExtraParam memastikan nama variabel tak dikenal ditolak.
func TestDeployUnknownExtraParam(t *testing.T) {
	e := newTestEngine(t)
	req := DeployRequest{
		Name: "bad-extra", Type: model.TypeReplication, Topology: model.TopologyAsync,
		ExtraParams: map[string]string{"tidak_ada_var": "1"},
		Nodes:       []NodeInput{{Name: "db-1"}},
	}
	if _, _, err := e.Deploy(req); err == nil {
		t.Error("variabel tak dikenal seharusnya ditolak")
	}
}

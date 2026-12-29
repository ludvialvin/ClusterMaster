package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// findNodeByName mengambil node berdasarkan nama.
func findNodeByName(t *testing.T, e *Engine, clusterID, name string) *model.Node {
	t.Helper()
	c := e.GetCluster(clusterID)
	if c == nil {
		t.Fatalf("cluster %s tidak ada", clusterID)
	}
	for _, nd := range c.Nodes {
		if nd.Name == name {
			return nd
		}
	}
	t.Fatalf("node %s tidak ada di cluster %s", name, clusterID)
	return nil
}

// TestRemoveNode memastikan node non-primary dapat dihapus dari cluster dan
// jumlah node berkurang.
func TestRemoveNode(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")

	replica := findNodeByName(t, e, c.ID, "db-3")
	job, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: replica.ID})
	if err != nil {
		t.Fatalf("remove_node: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("job gagal: %s", j.Error)
	}

	after := e.GetCluster(c.ID)
	if after == nil {
		t.Fatal("cluster hilang setelah hapus node")
	}
	if len(after.Nodes) != 2 {
		t.Fatalf("jumlah node %d, ingin 2", len(after.Nodes))
	}
	for _, nd := range after.Nodes {
		if nd.ID == replica.ID {
			t.Fatal("node yang dihapus masih ada di cluster")
		}
	}
}

// TestRemoveNodeRejectsPrimary memastikan primary tidak bisa dihapus.
func TestRemoveNodeRejectsPrimary(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-primary", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	primary := findNodeByName(t, e, c.ID, "db-1")
	_, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: primary.ID})
	if err == nil {
		t.Fatal("menghapus primary seharusnya ditolak")
	}
	if len(e.GetCluster(c.ID).Nodes) != 2 {
		t.Error("jumlah node berubah padahal aksi ditolak")
	}
}

// TestRemoveNodeRejectsLastNode memastikan node terakhir tidak bisa dihapus.
func TestRemoveNodeRejectsLastNode(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-last", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	// Hapus replica dulu, sisakan satu node.
	replica := findNodeByName(t, e, c.ID, "db-2")
	job, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: replica.ID})
	if err != nil {
		t.Fatalf("remove_node replica: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("job gagal: %s", j.Error)
	}
	if len(e.GetCluster(c.ID).Nodes) != 1 {
		t.Fatalf("ingin 1 node tersisa, dapat %d", len(e.GetCluster(c.ID).Nodes))
	}

	// Node terakhir tidak boleh dihapus (walau itu primary sekalipun).
	last := e.GetCluster(c.ID).Nodes[0]
	if _, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: last.ID}); err == nil {
		t.Fatal("menghapus node terakhir seharusnya ditolak")
	}
}

// TestRemoveNodeGroupReplicationQuorum memastikan group replication tidak
// diizinkan turun ke bawah tiga anggota.
func TestRemoveNodeGroupReplicationQuorum(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-gr", model.TypeGroupReplication, model.TopologySinglePrimary, "db-1", "db-2", "db-3")

	// Dengan 3 node, menghapus satu berarti tersisa 2 -> tidak boleh.
	member := findNodeByName(t, e, c.ID, "db-3")
	_, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: member.ID})
	if err == nil {
		t.Fatal("GR dengan 3 node seharusnya menolak penghapusan (kuorum)")
	}
	if len(e.GetCluster(c.ID).Nodes) != 3 {
		t.Error("jumlah node berubah padahal aksi ditolak")
	}
}

// TestRemoveNodeAllowsAboveQuorum memastikan dengan 4 node penghapusan boleh.
func TestRemoveNodeAllowsAboveQuorum(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-gr4", model.TypeGroupReplication, model.TopologySinglePrimary, "db-1", "db-2", "db-3", "db-4")

	member := findNodeByName(t, e, c.ID, "db-4")
	job, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: member.ID})
	if err != nil {
		t.Fatalf("GR dengan 4 node seharusnya boleh: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("job gagal: %s", j.Error)
	}
	if len(e.GetCluster(c.ID).Nodes) != 3 {
		t.Fatalf("ingin 3 node, dapat %d", len(e.GetCluster(c.ID).Nodes))
	}
}

// TestRemoveNodeUnknownNode memastikan node tak dikenal ditolak.
func TestRemoveNodeUnknownNode(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "rm-unknown", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	if _, err := e.Action(c.ID, ActionRequest{Action: "remove_node", NodeID: "nd-tidak-ada"}); err == nil {
		t.Fatal("node tak dikenal seharusnya ditolak")
	}
}

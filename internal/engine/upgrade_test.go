package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestUpgradeOrderPutsPrimaryLast memastikan replika di-upgrade lebih dulu
// supaya cluster tetap punya primary selama proses.
func TestUpgradeOrderPutsPrimaryLast(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "up-order", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")

	order := upgradeOrder(c)
	if len(order) != 3 {
		t.Fatalf("urutan %d node", len(order))
	}
	primary := c.PrimaryNode()
	if primary == nil {
		t.Fatal("primary tidak ditemukan")
	}
	if order[len(order)-1].ID != primary.ID {
		t.Errorf("primary seharusnya terakhir, dapat %s", order[len(order)-1].Name)
	}
}

// TestUpgradeRejectsSandbox memastikan upgrade ditolak pada mode sandbox.
func TestUpgradeRejectsSandbox(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "up-sbx", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	job, err := e.Action(c.ID, ActionRequest{Action: "upgrade", Version: "8.4"})
	if err != nil {
		t.Fatalf("Action: %v", err)
	}
	j := waitJob(t, e, job.ID)
	if j.Status != model.JobFailed {
		t.Fatalf("upgrade di sandbox seharusnya gagal, status=%s", j.Status)
	}
}

// TestUpgradeRequiresVersion memastikan versi target wajib diisi.
func TestUpgradeRequiresVersion(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "up-nover", model.TypeReplication, model.TopologyAsync, "db-1")

	if _, err := e.Action(c.ID, ActionRequest{Action: "upgrade"}); err == nil {
		t.Fatal("upgrade tanpa versi seharusnya ditolak")
	}
}

// TestUpgradeRejectsUnknownVersion memastikan versi di luar daftar ditolak.
func TestUpgradeRejectsUnknownVersion(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "up-badver", model.TypeReplication, model.TopologyAsync, "db-1")

	if _, err := e.Action(c.ID, ActionRequest{Action: "upgrade", Version: "1.0"}); err == nil {
		t.Fatal("versi tidak didukung seharusnya ditolak")
	}
}

// TestUpgradeActionRegistered memastikan aksi upgrade dikenali sebagai aksi valid.
func TestUpgradeActionRegistered(t *testing.T) {
	if !validActions["upgrade"] {
		t.Error("aksi upgrade belum terdaftar di validActions")
	}
}

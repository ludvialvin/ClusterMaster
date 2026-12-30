package engine

import (
	"strings"
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestPITRPositionFromPrimary memastikan posisi binlog dapat dibaca dari
// primary cluster.
func TestPITRPositionFromPrimary(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "pitr-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	info := e.PITRPosition(c.ID, "")
	if info == nil {
		t.Fatal("info PITR nil")
	}
	if info.Error != "" {
		t.Fatalf("error: %s", info.Error)
	}
	if info.NodeName == "" {
		t.Error("node name kosong")
	}
	if info.BinlogFile == "" && info.GTIDExecuted == "" {
		t.Error("posisi binlog maupun GTID kosong")
	}
}

// TestPITRPositionUnknownCluster memastikan cluster tak dikenal mengembalikan nil.
func TestPITRPositionUnknownCluster(t *testing.T) {
	e := newTestEngine(t)
	if got := e.PITRPosition("cl-tidak-ada", ""); got != nil {
		t.Error("cluster tak dikenal seharusnya nil")
	}
}

// TestPITRPositionOfflineNode memastikan node offline melaporkan error,
// bukan panic.
func TestPITRPositionOfflineNode(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "pitr-off", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	primary := c.PrimaryNode()
	job, _ := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: primary.ID})
	waitJob(t, e, job.ID)

	info := e.PITRPosition(c.ID, primary.ID)
	if info == nil {
		t.Fatal("info nil")
	}
	if info.Error == "" {
		t.Error("node offline seharusnya melaporkan error")
	}
}

// TestPITRGuidanceGTID memastikan panduan memakai GTID bila tersedia.
func TestPITRGuidanceGTID(t *testing.T) {
	b := &model.Backup{
		FileName: "dump.sql.gz", GTIDExecuted: "uuid:1-100",
		BinlogFile: "binlog.000003", BinlogPos: 1234,
	}
	steps := PITRGuidance(b, "2026-12-30 10:15:00")
	if len(steps) == 0 {
		t.Fatal("panduan kosong")
	}
	joined := strings.Join(steps, "\n")
	if !strings.Contains(joined, "gtid_purged") {
		t.Error("panduan GTID tidak memuat gtid_purged")
	}
	if !strings.Contains(joined, "2026-12-30 10:15:00") {
		t.Error("panduan tidak memuat waktu berhenti")
	}
}

// TestPITRGuidanceBinlog memastikan panduan memakai koordinat binlog bila GTID
// kosong.
func TestPITRGuidanceBinlog(t *testing.T) {
	b := &model.Backup{FileName: "dump.sql.gz", BinlogFile: "binlog.000007", BinlogPos: 999}
	steps := PITRGuidance(b, "")
	joined := strings.Join(steps, "\n")
	if !strings.Contains(joined, "binlog.000007") {
		t.Errorf("panduan tidak memuat file binlog: %s", joined)
	}
	if !strings.Contains(joined, "999") {
		t.Errorf("panduan tidak memuat posisi: %s", joined)
	}
}

// TestPITRGuidanceNil memastikan nil aman.
func TestPITRGuidanceNil(t *testing.T) {
	if steps := PITRGuidance(nil, ""); steps != nil {
		t.Error("nil seharusnya menghasilkan panduan kosong")
	}
}

// TestBackupHasPITR memastikan deteksi posisi PITR pada backup.
func TestBackupHasPITR(t *testing.T) {
	if (&model.Backup{}).HasPITR() {
		t.Error("backup tanpa posisi seharusnya HasPITR=false")
	}
	if !(&model.Backup{GTIDExecuted: "uuid:1-5"}).HasPITR() {
		t.Error("backup dengan GTID seharusnya HasPITR=true")
	}
	if !(&model.Backup{BinlogFile: "binlog.000001"}).HasPITR() {
		t.Error("backup dengan file binlog seharusnya HasPITR=true")
	}
}

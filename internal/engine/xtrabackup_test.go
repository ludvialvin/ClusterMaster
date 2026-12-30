package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestPhysicalBackupRequiresSSH memastikan permintaan physical backup pada mode
// sandbox ditolak dengan pesan yang jelas, bukan panic.
func TestPhysicalBackupRequiresSSH(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "xb-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	target, err := e.CreateTarget(BackupTargetInput{
		Name: "xb-tgt", Type: model.BackupTargetLocal, Path: t.TempDir(), Enabled: true,
	})
	if err != nil {
		t.Fatalf("target: %v", err)
	}

	job, err := e.RunBackup(c.ID, BackupRequest{TargetID: target.ID, Physical: true})
	if err != nil {
		t.Fatalf("RunBackup: %v", err)
	}
	j := waitJob(t, e, job.ID)
	if j.Status != model.JobFailed {
		t.Fatalf("physical backup di sandbox seharusnya gagal, status=%s", j.Status)
	}
	if j.Error == "" {
		t.Error("job gagal seharusnya punya pesan error")
	}
}

// TestPhysicalBackupMetadata memastikan model Backup menandai physical.
func TestPhysicalBackupMetadata(t *testing.T) {
	b := &model.Backup{Physical: true, FileName: "db-1.tar.gz"}
	if !b.Physical {
		t.Error("flag physical tidak tersimpan")
	}
	if b.HasPITR() {
		t.Error("backup tanpa posisi binlog seharusnya HasPITR=false")
	}
}

// TestBackupRequestPhysicalField memastikan request membawa opsi physical.
func TestBackupRequestPhysicalField(t *testing.T) {
	req := BackupRequest{TargetID: "t", Physical: true}
	if !req.Physical {
		t.Error("field Physical tidak terbaca")
	}
}

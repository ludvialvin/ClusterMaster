package engine

import (
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// seedBackups menyisipkan sejumlah backup untuk satu jadwal dengan waktu
// mulai tertentu, lalu mengembalikan jadwalnya.
func seedBackups(t *testing.T, e *Engine, sched *model.BackupSchedule, ages []time.Duration) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	for _, age := range ages {
		e.st.Backups = append(e.st.Backups, &model.Backup{
			ID:         newID("bk"),
			ClusterID:  sched.ClusterID,
			ScheduleID: sched.ID,
			TargetID:   sched.TargetID,
			Status:     model.BackupSuccess,
			StartedAt:  now.Add(-age),
			FinishedAt: &now,
			FileName:   "dump.sql.gz",
		})
	}
}

// countBackups menghitung backup milik satu jadwal.
func countBackups(e *Engine, scheduleID string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, b := range e.st.Backups {
		if b.ScheduleID == scheduleID {
			n++
		}
	}
	return n
}

// setupSchedule membuat cluster, target, dan jadwal untuk pengujian retensi.
func setupSchedule(t *testing.T, e *Engine, name string, keepLast, retentionDays int) *model.BackupSchedule {
	t.Helper()
	c := deployFor(t, e, name+"-cl", model.TypeReplication, model.TopologyAsync, "db-1")
	target, err := e.CreateTarget(BackupTargetInput{
		Name: name + "-tgt", Type: model.BackupTargetLocal, Path: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("target: %v", err)
	}
	sc, err := e.CreateSchedule(c.ID, ScheduleInput{
		Name: name + "-sch", TargetID: target.ID, Cron: "0 2 * * *", Enabled: true,
		KeepLast: keepLast, RetentionDays: retentionDays,
	})
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	return sc
}

// TestRetentionDaysPrunesOldBackups memastikan backup yang lebih tua dari batas
// hari dihapus, sementara yang lebih baru dipertahankan.
func TestRetentionDaysPrunesOldBackups(t *testing.T) {
	e := newTestEngine(t)
	sc := setupSchedule(t, e, "ret-age", 0, 7)

	seedBackups(t, e, sc, []time.Duration{
		30 * 24 * time.Hour, // harus dihapus
		10 * 24 * time.Hour, // harus dihapus
		2 * 24 * time.Hour,  // dipertahankan
		time.Hour,           // dipertahankan
	})
	if got := countBackups(e, sc.ID); got != 4 {
		t.Fatalf("awal: %d backup, ingin 4", got)
	}

	e.mu.Lock()
	e.cleanupForScheduleLocked(sc)
	e.mu.Unlock()

	if got := countBackups(e, sc.ID); got != 2 {
		t.Fatalf("setelah retensi 7 hari: %d backup, ingin 2", got)
	}
}

// TestRetentionDaysDisabled memastikan nilai 0 tidak menghapus apa pun.
func TestRetentionDaysDisabled(t *testing.T) {
	e := newTestEngine(t)
	sc := setupSchedule(t, e, "ret-off", 0, 0)

	seedBackups(t, e, sc, []time.Duration{100 * 24 * time.Hour, time.Hour})

	e.mu.Lock()
	e.cleanupForScheduleLocked(sc)
	e.mu.Unlock()

	if got := countBackups(e, sc.ID); got != 2 {
		t.Fatalf("retensi nonaktif seharusnya menyimpan semua, dapat %d", got)
	}
}

// TestRetentionCombinesKeepLastAndDays memastikan kedua aturan berlaku
// bersamaan: yang memenuhi syarat penghapusan mana pun akan dihapus.
func TestRetentionCombinesKeepLastAndDays(t *testing.T) {
	e := newTestEngine(t)
	sc := setupSchedule(t, e, "ret-both", 2, 30)

	seedBackups(t, e, sc, []time.Duration{
		40 * 24 * time.Hour, // hapus (umur > 30 hari)
		15 * 24 * time.Hour, // simpan (terbaru ke-1)
		10 * 24 * time.Hour, // simpan (terbaru ke-2)
		5 * 24 * time.Hour,  // hapus? tidak: ini terbaru ke-3 -> keep_last 2 menghapusnya
	})

	e.mu.Lock()
	e.cleanupForScheduleLocked(sc)
	e.mu.Unlock()

	// KeepLast=2 menyisakan 2 terbaru (10h & 5h), lalu aturan umur tidak
	// menghapus keduanya karena < 30 hari. Hasil akhir harus 2.
	if got := countBackups(e, sc.ID); got != 2 {
		t.Fatalf("kombinasi retensi: %d backup, ingin 2", got)
	}
}

// TestRetentionValidation memastikan retention_days negatif ditolak.
func TestRetentionValidation(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "ret-val", model.TypeReplication, model.TopologyAsync, "db-1")
	target, _ := e.CreateTarget(BackupTargetInput{
		Name: "ret-val-tgt", Type: model.BackupTargetLocal, Path: t.TempDir(),
	})
	if _, err := e.CreateSchedule(c.ID, ScheduleInput{
		TargetID: target.ID, Cron: "0 2 * * *", RetentionDays: -5,
	}); err == nil {
		t.Fatal("retention_days negatif seharusnya ditolak")
	}
}

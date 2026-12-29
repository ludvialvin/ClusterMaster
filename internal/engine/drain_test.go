package engine

import (
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestDrainReturnsImmediatelyWhenIdle memastikan Drain tidak menunggu lama
// bila tidak ada job berjalan.
func TestDrainReturnsImmediatelyWhenIdle(t *testing.T) {
	e := newTestEngine(t)
	start := time.Now()
	if n := e.Drain(5 * time.Second); n != 0 {
		t.Fatalf("ingin 0 job tertinggal, dapat %d", n)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Drain menunggu %v padahal idle", elapsed)
	}
}

// TestDrainWaitsForRunningJob memastikan Drain menunggu sampai job selesai
// dan tidak menandainya terputus.
func TestDrainWaitsForRunningJob(t *testing.T) {
	e := newTestEngine(t)

	// Buat job running buatan untuk diuji.
	e.mu.Lock()
	job := &model.Job{
		ID: "jb-drain", ClusterID: "cl-x", Status: model.JobRunning,
		StartedAt: time.Now(),
	}
	e.st.Jobs = append(e.st.Jobs, job)
	e.mu.Unlock()

	// Selesaikan job setelah 250ms dari goroutine lain.
	go func() {
		time.Sleep(250 * time.Millisecond)
		e.mu.Lock()
		if j := e.findJobLocked("jb-drain"); j != nil {
			j.Status = model.JobSuccess
		}
		e.mu.Unlock()
	}()

	if n := e.Drain(5 * time.Second); n != 0 {
		t.Fatalf("inya 0 job tertinggal, dapat %d", n)
	}
	if got := e.GetJob("jb-drain"); got == nil || got.Status != model.JobSuccess {
		t.Fatalf("job seharusnya selesai, status=%v", got)
	}
}

// TestDrainInterruptsAfterTimeout memastikan job yang melewati batas waktu
// ditandai gagal/terputus agar state tidak menyimpan job "running".
func TestDrainInterruptsAfterTimeout(t *testing.T) {
	e := newTestEngine(t)

	e.mu.Lock()
	e.st.Jobs = append(e.st.Jobs, &model.Job{
		ID: "jb-stuck", ClusterID: "cl-y", Status: model.JobRunning, StartedAt: time.Now(),
	})
	e.mu.Unlock()

	if n := e.Drain(200 * time.Millisecond); n != 1 {
		t.Fatalf("ingin 1 job ditandai terputus, dapat %d", n)
	}
	got := e.GetJob("jb-stuck")
	if got == nil || got.Status != model.JobFailed {
		t.Fatalf("status job=%v, ingin failed", got)
	}
	if got.Error == "" {
		t.Error("job terputus seharusnya memiliki pesan error")
	}
	if got.FinishedAt == nil {
		t.Error("FinishedAt seharusnya diisi")
	}
}

// TestInterruptRunningJobsOnlyTouchesRunning memastikan job yang sudah selesai
// tidak diubah.
func TestInterruptRunningJobsOnlyTouchesRunning(t *testing.T) {
	e := newTestEngine(t)

	e.mu.Lock()
	e.st.Jobs = append(e.st.Jobs,
		&model.Job{ID: "jb-done", Status: model.JobSuccess, StartedAt: time.Now()},
		&model.Job{ID: "jb-run", Status: model.JobRunning, StartedAt: time.Now()},
	)
	e.mu.Unlock()

	n := e.interruptRunningJobs("server dimatikan")
	if n != 1 {
		t.Fatalf("ingin 1 job diubah, dapat %d", n)
	}
	if got := e.GetJob("jb-done"); got.Status != model.JobSuccess {
		t.Errorf("job sukses ikut diubah: %v", got.Status)
	}
	if got := e.GetJob("jb-run"); got.Status != model.JobFailed {
		t.Errorf("job running tidak diubah: %v", got.Status)
	}
}

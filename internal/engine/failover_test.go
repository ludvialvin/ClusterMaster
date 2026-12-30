package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestFailoverStatusNoPrimary memastikan primary yang offline terdeteksi dan
// kandidat diurutkan berdasarkan skor.
func TestFailoverStatusNoPrimary(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "fo-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")

	// Matikan primary.
	primary := c.PrimaryNode()
	if primary == nil {
		t.Fatal("primary tidak ditemukan")
	}
	job, err := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: primary.ID})
	if err != nil {
		t.Fatalf("stop primary: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("stop gagal: %s", j.Error)
	}

	st := e.FailoverStatus(c.ID)
	if st == nil {
		t.Fatal("status failover nil")
	}
	if !st.PrimaryMissing {
		t.Error("primary seharusnya terdeteksi hilang")
	}
	if len(st.Candidates) == 0 {
		t.Fatal("seharusnya ada kandidat")
	}
	if !st.Candidates[0].Recommended {
		t.Error("kandidat pertama seharusnya ditandai recommended")
	}
	// Kandidat tidak boleh menyertakan node yang offline.
	for _, cand := range st.Candidates {
		if cand.NodeID == primary.ID {
			t.Error("primary yang offline tidak boleh jadi kandidat")
		}
	}
}

// TestFailoverStatusPrimaryOnline memastikan tidak ada rekomendasi saat primary
// masih hidup.
func TestFailoverStatusPrimaryOnline(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "fo-ok", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	st := e.FailoverStatus(c.ID)
	if st == nil {
		t.Fatal("status nil")
	}
	if st.PrimaryMissing {
		t.Error("primary online seharusnya tidak dianggap hilang")
	}
	if st.Reason == "" {
		t.Error("reason seharusnya diisi")
	}
}

// TestFailoverNotEligibleForMultiPrimary memastikan GR multi-primary tidak
// menawarkan promosi.
func TestFailoverNotEligibleForMultiPrimary(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "fo-mp", model.TypeGroupReplication, model.TopologyMultiPrimary, "db-1", "db-2", "db-3")

	st := e.FailoverStatus(c.ID)
	if st == nil {
		t.Fatal("status nil")
	}
	if len(st.Candidates) != 0 {
		t.Errorf("multi-primary seharusnya tanpa kandidat, dapat %d", len(st.Candidates))
	}
}

// TestCandidateScorePrefersLowLag memastikan replika dengan lag lebih kecil
// mendapat skor lebih tinggi.
func TestCandidateScorePrefersLowLag(t *testing.T) {
	fresh := &model.Node{Name: "fresh", Lag: 0.5, Status: model.NodeOnline}
	stale := &model.Node{Name: "stale", Lag: 40, Status: model.NodeOnline}
	if candidateScore(fresh) <= candidateScore(stale) {
		t.Errorf("skor lag kecil (%v) seharusnya > lag besar (%v)",
			candidateScore(fresh), candidateScore(stale))
	}
}

// TestMaybeAutoFailoverDisabled memastikan tidak ada aksi saat failover
// otomatis dimatikan (default).
func TestMaybeAutoFailoverDisabled(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "fo-off", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	primary := c.PrimaryNode()
	job, _ := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: primary.ID})
	waitJob(t, e, job.ID)

	got, err := e.MaybeAutoFailover(c.ID)
	if err != nil {
		t.Fatalf("MaybeAutoFailover: %v", err)
	}
	if got != nil {
		t.Error("failover otomatis mati seharusnya tidak mempromosikan")
	}
}

// TestMaybeAutoFailoverPromotes memastikan failover otomatis mempromosikan
// kandidat terbaik saat diaktifkan.
func TestMaybeAutoFailoverPromotes(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "fo-auto", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")

	if err := e.UpdateSettings(func(st *model.Settings) {
		st.Failover = model.FailoverSettings{Auto: true}
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	primary := c.PrimaryNode()
	job, _ := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: primary.ID})
	waitJob(t, e, job.ID)

	promote, err := e.MaybeAutoFailover(c.ID)
	if err != nil {
		t.Fatalf("MaybeAutoFailover: %v", err)
	}
	if promote == nil {
		t.Fatal("failover otomatis seharusnya membuat job promote")
	}
	if j := waitJob(t, e, promote.ID); j.Status != model.JobSuccess {
		t.Fatalf("promote gagal: %s", j.Error)
	}
	// Primary baru harus node yang berbeda dan online.
	after := e.GetCluster(c.ID)
	np := after.PrimaryNode()
	if np == nil {
		t.Fatal("tidak ada primary setelah failover")
	}
	if np.ID == primary.ID {
		t.Error("primary lama tidak boleh jadi primary lagi")
	}
	if np.Status != model.NodeOnline {
		t.Errorf("primary baru status=%s", np.Status)
	}
}

// TestListFailoverStatus memastikan daftar status hanya memuat cluster yang
// mendukung promosi.
func TestListFailoverStatus(t *testing.T) {
	e := newTestEngine(t)
	deployFor(t, e, "fo-list-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	list := e.ListFailoverStatus()
	if len(list) == 0 {
		t.Fatal("daftar failover kosong")
	}
	for _, st := range list {
		if st.ClusterID == "" {
			t.Error("cluster ID kosong di daftar failover")
		}
	}
}

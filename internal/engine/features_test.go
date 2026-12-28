package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/store"
)

func newFeatureEngine(t *testing.T) *Engine {
	t.Helper()
	if testing.Short() {
		t.Skip("skip tes fitur engine di mode -short")
	}
	st := &model.State{Settings: model.Settings{Mode: model.ModeSandbox, DefaultVersion: "8.4"}}
	e := New(st, store.Open(""))
	t.Cleanup(e.Close)
	return e
}

func deployFor(t *testing.T, e *Engine, name string, typ, topo string, nodes ...string) *model.Cluster {
	t.Helper()
	req := DeployRequest{Name: name, Type: typ, Topology: topo}
	for _, n := range nodes {
		req.Nodes = append(req.Nodes, NodeInput{Name: n})
	}
	c, job, err := e.Deploy(req)
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("deploy gagal: %s", j.Error)
	}
	got := e.GetCluster(c.ID)
	if got == nil {
		t.Fatal("cluster hilang")
	}
	return got
}

// ---------------------------------------------------------------------------

func TestLoadClusterDetail(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "detail-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")
	detail, err := e.LoadClusterDetail(c.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.NodeViews) != 3 {
		t.Fatalf("node views=%d", len(detail.NodeViews))
	}
	if detail.PrimaryNode == nil {
		t.Fatal("primary nil")
	}
	online := 0
	for _, nv := range detail.NodeViews {
		if nv.Status != model.NodeOnline {
			continue
		}
		online++
		if nv.Info == nil {
			t.Fatalf("node %s tanpa info runtime", nv.Name)
		}
		if nv.Info.Version == "" || nv.Info.Databases == 0 {
			t.Fatalf("info tidak lengkap: %+v", nv.Info)
		}
	}
	if online != 3 {
		t.Fatalf("online=%d", online)
	}
	// hanya satu yang primary
	primaries := 0
	for _, nv := range detail.NodeViews {
		if nv.IsPrimary {
			primaries++
		}
	}
	if primaries != 1 {
		t.Fatalf("primary count=%d", primaries)
	}
	if detail.InfoErrors != 0 {
		t.Fatalf("info errors=%d", detail.InfoErrors)
	}
}

func TestNodeConfigReadUpdate(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "cfg-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")
	node := c.Nodes[0]

	cfg, err := e.GetNodeConfig(c.ID, node.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Items) < 10 {
		t.Fatalf("item konfigurasi terlalu sedikit: %d", len(cfg.Items))
	}
	byName := map[string]model.ConfigItem{}
	for _, it := range cfg.Items {
		byName[it.Name] = it
	}
	if byName["max_connections"].Value != "151" {
		t.Fatalf("default max_connections=%s", byName["max_connections"].Value)
	}

	// ubah dua variabel
	if _, err := e.UpdateNodeConfig(c.ID, node.ID, []ConfigChange{
		{Name: "max_connections", Value: "500"},
		{Name: "slow_query_log", Value: "ON"},
	}); err != nil {
		t.Fatal(err)
	}
	// tunggu job konfigurasi selesai
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		jobs := e.ListJobsByCluster(c.ID, 5)
		running := false
		for _, j := range jobs {
			if j.Status == model.JobRunning {
				running = true
			}
		}
		if !running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	cfg, err = e.GetNodeConfig(c.ID, node.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range cfg.Items {
		switch it.Name {
		case "max_connections":
			if it.Value != "500" || !it.Overridden {
				t.Fatalf("max_connections=%s overridden=%v", it.Value, it.Overridden)
			}
		case "slow_query_log":
			if it.Value != "ON" {
				t.Fatalf("slow_query_log=%s", it.Value)
			}
		}
	}
	// override tersimpan di node
	got := e.GetCluster(c.ID)
	if got.Nodes[0].Overrides["max_connections"] != "500" {
		t.Fatalf("override tidak tersimpan: %v", got.Nodes[0].Overrides)
	}

	// reset override
	if err := e.ResetNodeConfig(c.ID, node.ID); err != nil {
		t.Fatal(err)
	}
	got = e.GetCluster(c.ID)
	if len(got.Nodes[0].Overrides) != 0 {
		t.Fatalf("override masih ada: %v", got.Nodes[0].Overrides)
	}
}

func TestConfigValidation(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "cfg-val", model.TypeReplication, model.TopologyAsync, "db-1")
	node := c.Nodes[0]
	cases := []struct{ name, value string }{
		{"max_connections", "abc"},
		{"max_connections", "0"},
		{"slow_query_log", "MUNGKIN"},
		{"binlog_format", "STATEMENT"}, // tidak editable
		{"tidak_ada_variabel", "1"},
	}
	for _, tc := range cases {
		if _, err := e.UpdateNodeConfig(c.ID, node.ID, []ConfigChange{{Name: tc.name, Value: tc.value}}); err == nil {
			t.Fatalf("seharusnya gagal: %s=%s", tc.name, tc.value)
		}
	}
	// nilai valid
	if _, err := e.UpdateNodeConfig(c.ID, node.ID, []ConfigChange{{Name: "innodb_io_capacity", Value: "2000"}}); err != nil {
		t.Fatalf("nilai valid ditolak: %v", err)
	}
}

func TestExecuteQuery(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "query-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	// SHOW DATABASES pada primary (nodeID kosong)
	res, err := e.ExecuteQuery(c.ID, "", "SHOW DATABASES;")
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "select" || res.RowCount == 0 {
		t.Fatalf("hasil SHOW DATABASES aneh: %+v", res)
	}
	if res.NodeID == "" || res.NodeName == "" {
		t.Fatal("node tidak tercatat pada hasil")
	}

	// SELECT dengan LIMIT
	res, err = e.ExecuteQuery(c.ID, c.Nodes[1].ID, "SELECT * FROM app.orders LIMIT 2;")
	if err != nil {
		t.Fatal(err)
	}
	if res.RowCount != 2 {
		t.Fatalf("LIMIT tidak dihormati: %d baris", res.RowCount)
	}
	if len(res.Columns) != 5 {
		t.Fatalf("kolom=%v", res.Columns)
	}

	// query tidak valid
	if _, err := e.ExecuteQuery(c.ID, "", "SELECT * FROM tidak_ada;"); err == nil {
		t.Fatal("tabel tidak ada seharusnya error")
	}
	// kosong
	if _, err := e.ExecuteQuery(c.ID, "", "   "); err == nil {
		t.Fatal("query kosong seharusnya error")
	}
	// node offline
	if j, err := e.Action(c.ID, ActionRequest{Action: "stop", NodeID: c.Nodes[1].ID}); err == nil {
		waitJob(t, e, j.ID)
		if _, err := e.ExecuteQuery(c.ID, c.Nodes[1].ID, "SELECT 1"); err == nil {
			t.Fatal("query ke node offline seharusnya error")
		}
	}
}

func TestSwitchover(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "sw-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2", "db-3")
	target := c.Nodes[2]
	if _, err := e.Switchover(c.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	// tunggu job promote selesai
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got := e.GetCluster(c.ID)
		if got.PrimaryNodeID == target.ID {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	got := e.GetCluster(c.ID)
	if got.PrimaryNodeID != target.ID {
		t.Fatalf("primary tidak berpindah: %s", got.PrimaryNodeID)
	}
	if got.Nodes[0].Role != model.RoleReplica {
		t.Fatalf("primary lama role=%s", got.Nodes[0].Role)
	}
	// switchover ke node yang sama harus ditolak
	if _, err := e.Switchover(c.ID, target.ID); err == nil {
		t.Fatal("switchover ke primary aktif seharusnya ditolak")
	}
	// target kosong
	if _, err := e.Switchover(c.ID, ""); err == nil {
		t.Fatal("switchover tanpa node seharusnya ditolak")
	}
}

// ---------------------------------------------------------------------------
// Backup
// ---------------------------------------------------------------------------

func TestBackupTargetCRUD(t *testing.T) {
	e := newFeatureEngine(t)

	dir := t.TempDir()
	tgt, err := e.CreateTarget(BackupTargetInput{
		Name: "local-1", Type: model.BackupTargetLocal, Enabled: true, Path: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tgt.ID == "" || tgt.Path != dir {
		t.Fatalf("target aneh: %+v", tgt)
	}
	// duplikat nama
	if _, err := e.CreateTarget(BackupTargetInput{Name: "local-1", Type: model.BackupTargetLocal, Path: dir}); err == nil {
		t.Fatal("nama duplikat seharusnya ditolak")
	}
	// validasi s3
	if _, err := e.CreateTarget(BackupTargetInput{Name: "s3-1", Type: model.BackupTargetS3}); err == nil {
		t.Fatal("s3 tanpa bucket seharusnya ditolak")
	}
	if _, err := e.CreateTarget(BackupTargetInput{Name: "s3-2", Type: model.BackupTargetS3, Bucket: "b"}); err == nil {
		t.Fatal("s3 tanpa kredensial seharusnya ditolak")
	}
	// validasi sftp
	if _, err := e.CreateTarget(BackupTargetInput{Name: "sftp-1", Type: model.BackupTargetSFTP, Host: "h", User: "u"}); err == nil {
		t.Fatal("sftp tanpa auth seharusnya ditolak")
	}
	if _, err := e.CreateTarget(BackupTargetInput{Name: "sftp-2", Type: model.BackupTargetSFTP, Host: "h", User: "u", Password: "p"}); err != nil {
		t.Fatalf("sftp valid ditolak: %v", err)
	}
	// update
	upd, err := e.UpdateTarget(tgt.ID, BackupTargetInput{Name: "local-1-renamed", Type: model.BackupTargetLocal, Enabled: false, Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "local-1-renamed" || upd.Enabled {
		t.Fatalf("update gagal: %+v", upd)
	}
	// delete
	if err := e.DeleteTarget(tgt.ID); err != nil {
		t.Fatal(err)
	}
	if e.GetTarget(tgt.ID) != nil {
		t.Fatal("target masih ada setelah dihapus")
	}
}

func TestRunBackupLocal(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "bk-repl", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")
	dir := t.TempDir()
	tgt, err := e.CreateTarget(BackupTargetInput{Name: "local", Type: model.BackupTargetLocal, Enabled: true, Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	job, err := e.RunBackup(c.ID, BackupRequest{TargetID: tgt.ID})
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, job.ID); j.Status != model.JobSuccess {
		t.Fatalf("backup gagal: %s", j.Error)
	}
	list := e.ListBackups(c.ID, 10)
	if len(list) != 1 {
		t.Fatalf("backup count=%d", len(list))
	}
	b := list[0]
	if b.Status != model.BackupSuccess {
		t.Fatalf("status=%s err=%s", b.Status, b.Error)
	}
	if b.SizeBytes <= 0 {
		t.Fatalf("size=%d", b.SizeBytes)
	}
	if b.Checksum == "" {
		t.Fatal("checksum kosong")
	}
	if !strings.HasSuffix(b.FileName, ".gz") {
		t.Fatalf("nama file=%s", b.FileName)
	}
	// file benar-benar ada & gzip valid
	fi, err := os.Stat(b.Location)
	if err != nil {
		t.Fatalf("file backup tidak ada: %v", err)
	}
	if fi.Size() != b.SizeBytes {
		t.Fatalf("ukuran tercatat %d != %d", b.SizeBytes, fi.Size())
	}
	data, err := os.ReadFile(b.Location)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 3 || data[0] != 0x1f || data[1] != 0x8b {
		t.Fatal("file bukan gzip")
	}
	// node mencatat backup
	got := e.GetCluster(c.ID)
	found := false
	for _, nd := range got.Nodes {
		if nd.BackupCount > 0 && nd.LastBackupAt != nil {
			found = true
		}
	}
	if !found {
		t.Fatal("node tidak mencatat backup")
	}
}

func TestBackupRequiresOnlineTarget(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "bk-off", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "off", Type: model.BackupTargetLocal, Enabled: false, Path: dir})
	if _, err := e.RunBackup(c.ID, BackupRequest{TargetID: tgt.ID}); err == nil {
		t.Fatal("backup ke target nonaktif seharusnya ditolak")
	}
	if _, err := e.RunBackup(c.ID, BackupRequest{TargetID: "tidak-ada"}); err == nil {
		t.Fatal("target tidak ada seharusnya ditolak")
	}
}

func TestRestoreBackup(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "rs-repl", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "rs", Type: model.BackupTargetLocal, Enabled: true, Path: dir})
	job, err := e.RunBackup(c.ID, BackupRequest{TargetID: tgt.ID})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, e, job.ID)
	list := e.ListBackups(c.ID, 1)
	if len(list) == 0 {
		t.Fatal("tidak ada backup")
	}
	rjob, err := e.RestoreBackup(list[0].ID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j := waitJob(t, e, rjob.ID); j.Status != model.JobSuccess {
		t.Fatalf("restore gagal: %s", j.Error)
	}
}

// ---------------------------------------------------------------------------
// Schedule
// ---------------------------------------------------------------------------

func TestScheduleCRUDAndCron(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "sch-crud", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "sch", Type: model.BackupTargetLocal, Enabled: true, Path: dir})

	sc, err := e.CreateSchedule(c.ID, ScheduleInput{
		Name: "harian", TargetID: tgt.ID, Cron: "0 2 * * *", Enabled: true, KeepLast: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sc.NextRunAt == nil {
		t.Fatal("next_run_at kosong")
	}
	if sc.NextRunAt.Hour() != 2 || sc.NextRunAt.Minute() != 0 {
		t.Fatalf("next run salah: %v", sc.NextRunAt)
	}

	// cron invalid
	invalid := []string{"", "99 99 * * *", "* * *", "* * * * * *", "abc * * * *"}
	for _, cr := range invalid {
		if cr == "" {
			continue // kosong diisi default
		}
		if _, err := e.CreateSchedule(c.ID, ScheduleInput{TargetID: tgt.ID, Cron: cr}); err == nil {
			t.Fatalf("cron %q seharusnya ditolak", cr)
		}
	}

	// update
	upd, err := e.UpdateSchedule(sc.ID, ScheduleInput{Enabled: false, KeepLast: 10, Cron: "30 3 * * *"})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Enabled || upd.KeepLast != 10 || upd.Cron != "30 3 * * *" {
		t.Fatalf("update gagal: %+v", upd)
	}
	// delete
	if err := e.DeleteSchedule(sc.ID); err != nil {
		t.Fatal(err)
	}
	if e.GetSchedule(sc.ID) != nil {
		t.Fatal("jadwal masih ada")
	}
}

func TestNextCronTime(t *testing.T) {
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		cron string
		want time.Time
	}{
		{"* * * * *", base.Add(time.Minute)},
		{"30 10 * * *", time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC)},
		{"0 11 * * *", time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)},
		{"0 0 * * *", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"0 0 1 * *", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := nextCronTime(tc.cron, base)
		if err != nil {
			t.Fatalf("%s: %v", tc.cron, err)
		}
		if !got.Equal(tc.want) {
			t.Fatalf("%s: got %v want %v", tc.cron, got, tc.want)
		}
	}
}

func TestSchedulerRunsDueSchedule(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "sch-run", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "auto", Type: model.BackupTargetLocal, Enabled: true, Path: dir})
	sc, err := e.CreateSchedule(c.ID, ScheduleInput{Name: "tiap-menit", TargetID: tgt.ID, Cron: "* * * * *", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// paksa jatuh tempo
	e.mu.Lock()
	if s := e.findScheduleLocked(sc.ID); s != nil {
		past := time.Now().Add(-time.Minute)
		s.NextRunAt = &past
	}
	e.mu.Unlock()

	e.runDueSchedules()

	// tunggu backup muncul & selesai
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		list := e.ListBackups(c.ID, 5)
		if len(list) > 0 && list[0].Status == model.BackupSuccess {
			if list[0].Trigger != model.TriggerSchedule {
				t.Fatalf("trigger=%s", list[0].Trigger)
			}
			got := e.GetSchedule(sc.ID)
			if got.LastStatus != model.BackupSuccess {
				t.Fatalf("last_status=%s", got.LastStatus)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("backup terjadwal tidak berjalan")
}

func TestScheduleKeepLastPrunes(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "sch-keep", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "keep", Type: model.BackupTargetLocal, Enabled: true, Path: dir})
	sc, _ := e.CreateSchedule(c.ID, ScheduleInput{Name: "keep", TargetID: tgt.ID, Cron: "0 3 * * *", Enabled: true, KeepLast: 2})

	// buat 4 backup milik jadwal
	for i := 0; i < 4; i++ {
		e.mu.Lock()
		s := e.findScheduleLocked(sc.ID)
		past := time.Now().Add(-time.Minute)
		s.NextRunAt = &past
		e.mu.Unlock()
		e.runDueSchedules()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			list := e.ListBackups(c.ID, 10)
			busy := false
			for _, b := range list {
				if b.Status == model.BackupRunning {
					busy = true
				}
			}
			if !busy && len(list) > 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	owned := 0
	for _, b := range e.ListBackups(c.ID, 50) {
		if b.ScheduleID == sc.ID {
			owned++
		}
	}
	if owned > 2 {
		t.Fatalf("keep_last tidak memangkas: %d backup tersisa", owned)
	}
}

func TestBackupTargetDeleteBlockedBySchedule(t *testing.T) {
	e := newFeatureEngine(t)
	c := deployFor(t, e, "sch-block", model.TypeReplication, model.TopologyAsync, "db-1")
	dir := t.TempDir()
	tgt, _ := e.CreateTarget(BackupTargetInput{Name: "block", Type: model.BackupTargetLocal, Enabled: true, Path: dir})
	if _, err := e.CreateSchedule(c.ID, ScheduleInput{Name: "s", TargetID: tgt.ID, Cron: "0 1 * * *"}); err != nil {
		t.Fatal(err)
	}
	if err := e.DeleteTarget(tgt.ID); err == nil {
		t.Fatal("target yang dipakai jadwal seharusnya tidak bisa dihapus")
	}
}

func TestHumanSizeAndCron(t *testing.T) {
	if got := model.HumanSize(1536); got != "1.5 KB" {
		t.Fatalf("HumanSize=%s", got)
	}
	// Bahasa bawaan adalah Inggris.
	if got := HumanCron("0 2 * * *"); !strings.Contains(got, "At 02:00") {
		t.Fatalf("HumanCron default (EN) =%s", got)
	}
	if got := HumanCron("0 2 * * 1"); !strings.Contains(got, "Monday") {
		t.Fatalf("HumanCron weekday (EN) =%s", got)
	}
	// Versi bahasa Indonesia.
	if got := HumanCronLang("id", "0 2 * * *"); !strings.Contains(got, "Jam 02:00") {
		t.Fatalf("HumanCronLang(id)=%s", got)
	}
	if got := HumanCronLang("id", "0 2 * * 1"); !strings.Contains(got, "Senin") {
		t.Fatalf("HumanCronLang(id) weekday=%s", got)
	}
}

func TestGzipFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "dump.sql")
	if err := os.WriteFile(src, []byte(strings.Repeat("INSERT INTO x VALUES (1);\n", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	out, size, err := gzipFile(src)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(out)
	if size <= 0 {
		t.Fatalf("size=%d", size)
	}
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() != size {
		t.Fatalf("size mismatch")
	}
	f, _ := os.Open(out)
	defer f.Close()
	head := make([]byte, 2)
	if _, err := f.Read(head); err != nil {
		t.Fatal(err)
	}
	if head[0] != 0x1f || head[1] != 0x8b {
		t.Fatal("bukan gzip")
	}
}

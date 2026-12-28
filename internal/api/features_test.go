package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

func deployClusterAPI(t *testing.T, ts string, name string) (clusterID string, nodeIDs []string) {
	t.Helper()
	code, out := doJSON(t, "POST", ts+"/api/clusters", map[string]any{
		"name": name, "type": "replication", "topology": "async",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}, {"name": "db-3"}},
	})
	if code != http.StatusAccepted {
		t.Fatalf("deploy code=%d out=%v", code, out)
	}
	c := out["cluster"].(map[string]any)
	clusterID = c["id"].(string)
	for _, n := range c["nodes"].([]any) {
		nodeIDs = append(nodeIDs, n.(map[string]any)["id"].(string))
	}
	// tunggu healthy
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		_, got := doJSON(t, "GET", ts+"/api/clusters/"+clusterID, nil)
		cc := got["cluster"].(map[string]any)
		if cc["status"] != model.StatusDeploying {
			return clusterID, nodeIDs
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatal("cluster tidak selesai deploy")
	return
}

func TestAPINodesAndConfig(t *testing.T) {
	ts, _ := newTestServer(t)
	cid, nodes := deployClusterAPI(t, ts.URL, "api-cfg")

	code, out := doJSON(t, "GET", ts.URL+"/api/clusters/"+cid+"/nodes", nil)
	if code != http.StatusOK {
		t.Fatalf("list nodes code=%d", code)
	}
	list := out["nodes"].([]any)
	if len(list) != 3 {
		t.Fatalf("nodes=%d", len(list))
	}
	first := list[0].(map[string]any)
	if first["id"] == nil || first["name"] == nil {
		t.Fatalf("field node tidak lengkap: %v", first)
	}
	if first["role"] != "primary" {
		t.Fatalf("role=%v", first["role"])
	}

	// detail node
	code, out = doJSON(t, "GET", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0], nil)
	if code != http.StatusOK {
		t.Fatalf("node detail code=%d out=%v", code, out)
	}

	// config get
	code, out = doJSON(t, "GET", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0]+"/config", nil)
	if code != http.StatusOK {
		t.Fatalf("config get code=%d", code)
	}
	cfg := out["config"].(map[string]any)
	if len(cfg["Items"].([]any)) < 10 {
		t.Fatal("item config terlalu sedikit")
	}

	// config update (bentuk changes)
	code, out = doJSON(t, "PUT", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0]+"/config", map[string]any{
		"changes": []map[string]any{{"name": "max_connections", "value": "777"}},
	})
	if code != http.StatusOK {
		t.Fatalf("config update code=%d out=%v", code, out)
	}
	code, out = doJSON(t, "GET", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0]+"/config", nil)
	if code != http.StatusOK {
		t.Fatalf("config reget code=%d", code)
	}
	items := out["config"].(map[string]any)["Items"].([]any)
	found := false
	for _, it := range items {
		m := it.(map[string]any)
		if m["name"] == "max_connections" && m["value"] == "777" {
			found = true
		}
	}
	if !found {
		t.Fatal("perubahan config tidak tersimpan")
	}

	// config invalid
	code, _ = doJSON(t, "PUT", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0]+"/config", map[string]any{
		"changes": []map[string]any{{"name": "max_connections", "value": "-5"}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("config invalid seharusnya 400, dapat %d", code)
	}

	// reset
	code, _ = doJSON(t, "DELETE", ts.URL+"/api/clusters/"+cid+"/nodes/"+nodes[0]+"/config", nil)
	if code != http.StatusOK {
		t.Fatalf("config reset code=%d", code)
	}
}

func TestAPIQueryAndSwitchover(t *testing.T) {
	ts, _ := newTestServer(t)
	cid, nodes := deployClusterAPI(t, ts.URL, "api-query")

	// query pada primary (node_id kosong)
	code, out := doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/query", map[string]any{
		"statement": "SHOW DATABASES;",
	})
	if code != http.StatusOK {
		t.Fatalf("query code=%d out=%v", code, out)
	}
	res := out["result"].(map[string]any)
	if res["kind"] != "select" || res["row_count"].(float64) == 0 {
		t.Fatalf("hasil query aneh: %v", res)
	}

	// query SELECT dengan limit
	code, out = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/query", map[string]any{
		"node_id": nodes[1], "statement": "SELECT * FROM app.orders LIMIT 2",
	})
	if code != http.StatusOK {
		t.Fatalf("query 2 code=%d out=%v", code, out)
	}
	if out["result"].(map[string]any)["row_count"].(float64) != 2 {
		t.Fatalf("LIMIT tidak dihormati")
	}

	// query kosong
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/query", map[string]any{"statement": "  "})
	if code != http.StatusBadRequest {
		t.Fatalf("query kosong seharusnya 400, dapat %d", code)
	}

	// switchover
	code, out = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/switchover", map[string]any{"node_id": nodes[2]})
	if code != http.StatusAccepted {
		t.Fatalf("switchover code=%d out=%v", code, out)
	}
	jobID := out["job"].(map[string]any)["id"].(string)
	waitJobDone(t, ts, jobID)
	_, got := doJSON(t, "GET", ts.URL+"/api/clusters/"+cid, nil)
	if got["cluster"].(map[string]any)["primary_node_id"] != nodes[2] {
		t.Fatalf("primary tidak berpindah")
	}

	// switchover tanpa node
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/switchover", map[string]any{})
	if code != http.StatusBadRequest {
		t.Fatalf("switchover tanpa node seharusnya 400, dapat %d", code)
	}
}

func TestAPIBackupFlow(t *testing.T) {
	ts, _ := newTestServer(t)
	cid, _ := deployClusterAPI(t, ts.URL, "api-backup")

	dir := t.TempDir()
	code, out := doJSON(t, "POST", ts.URL+"/api/backup-targets", map[string]any{
		"name": "local-api", "type": "local", "enabled": true, "path": dir,
	})
	if code != http.StatusCreated {
		t.Fatalf("target create code=%d out=%v", code, out)
	}
	tid := out["target"].(map[string]any)["id"].(string)

	// duplikat
	code, _ = doJSON(t, "POST", ts.URL+"/api/backup-targets", map[string]any{
		"name": "local-api", "type": "local", "path": dir,
	})
	if code != http.StatusConflict {
		t.Fatalf("duplikat seharusnya 409, dapat %d", code)
	}

	// list
	code, out = doJSON(t, "GET", ts.URL+"/api/backup-targets", nil)
	if code != http.StatusOK || len(out["targets"].([]any)) != 1 {
		t.Fatalf("list target code=%d", code)
	}

	// run backup
	code, out = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/backups", map[string]any{"target_id": tid})
	if code != http.StatusAccepted {
		t.Fatalf("run backup code=%d out=%v", code, out)
	}
	waitJobDone(t, ts, out["job"].(map[string]any)["id"].(string))

	code, out = doJSON(t, "GET", ts.URL+"/api/backups?cluster="+cid, nil)
	if code != http.StatusOK {
		t.Fatalf("list backups code=%d", code)
	}
	backups := out["backups"].([]any)
	if len(backups) != 1 {
		t.Fatalf("backups=%d", len(backups))
	}
	b := backups[0].(map[string]any)
	if b["status"] != "success" {
		t.Fatalf("status=%v", b["status"])
	}
	if b["size_bytes"].(float64) <= 0 {
		t.Fatal("size kosong")
	}
	bid := b["id"].(string)

	// restore
	code, out = doJSON(t, "POST", ts.URL+"/api/backups/"+bid+"/restore", map[string]any{"cluster_id": cid})
	if code != http.StatusAccepted {
		t.Fatalf("restore code=%d out=%v", code, out)
	}
	waitJobDone(t, ts, out["job"].(map[string]any)["id"].(string))

	// restore backup tidak ada
	code, _ = doJSON(t, "POST", ts.URL+"/api/backups/bk-tidakada/restore", map[string]any{})
	if code != http.StatusNotFound {
		t.Fatalf("restore tidak ada seharusnya 404, dapat %d", code)
	}
}

func TestAPISchedules(t *testing.T) {
	ts, _ := newTestServer(t)
	cid, _ := deployClusterAPI(t, ts.URL, "api-sched")
	dir := t.TempDir()
	_, out := doJSON(t, "POST", ts.URL+"/api/backup-targets", map[string]any{
		"name": "sched-target", "type": "local", "enabled": true, "path": dir,
	})
	tid := out["target"].(map[string]any)["id"].(string)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/schedules", map[string]any{
		"name": "harian", "target_id": tid, "cron": "0 2 * * *", "enabled": true, "keep_last": 5,
	})
	if code != http.StatusCreated {
		t.Fatalf("create schedule code=%d out=%v", code, out)
	}
	sid := out["schedule"].(map[string]any)["id"].(string)

	// cron invalid
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/schedules", map[string]any{
		"target_id": tid, "cron": "99 99 * * *",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("cron invalid seharusnya 400, dapat %d", code)
	}

	// list
	code, out = doJSON(t, "GET", ts.URL+"/api/clusters/"+cid+"/schedules", nil)
	if code != http.StatusOK || len(out["schedules"].([]any)) != 1 {
		t.Fatalf("list schedules code=%d", code)
	}

	// update
	code, out = doJSON(t, "PUT", ts.URL+"/api/schedules/"+sid, map[string]any{"enabled": false, "keep_last": 2})
	if code != http.StatusOK {
		t.Fatalf("update schedule code=%d out=%v", code, out)
	}
	if out["schedule"].(map[string]any)["enabled"] != false {
		t.Fatal("update tidak berlaku")
	}

	// run now
	code, out = doJSON(t, "POST", ts.URL+"/api/schedules/"+sid+"/run", map[string]any{})
	if code != http.StatusAccepted {
		t.Fatalf("run schedule code=%d out=%v", code, out)
	}
	waitJobDone(t, ts, out["job"].(map[string]any)["id"].(string))

	// hapus target saat dipakai jadwal -> 409
	code, _ = doJSON(t, "DELETE", ts.URL+"/api/backup-targets/"+tid, nil)
	if code != http.StatusConflict {
		t.Fatalf("hapus target terpakai seharusnya 409, dapat %d", code)
	}

	// hapus jadwal lalu target
	code, _ = doJSON(t, "DELETE", ts.URL+"/api/schedules/"+sid, nil)
	if code != http.StatusOK {
		t.Fatalf("delete schedule code=%d", code)
	}
	code, _ = doJSON(t, "DELETE", ts.URL+"/api/backup-targets/"+tid, nil)
	if code != http.StatusOK {
		t.Fatalf("delete target code=%d", code)
	}
}

func TestAPIPagesFeature(t *testing.T) {
	ts, _ := newTestServer(t)
	cid, nodes := deployClusterAPI(t, ts.URL, "api-pages")
	for _, p := range []string{
		"/clusters/" + cid + "?tab=overview",
		"/clusters/" + cid + "?tab=nodes",
		"/clusters/" + cid + "?tab=query",
		"/clusters/" + cid + "?tab=backup",
		"/clusters/" + cid + "/nodes/" + nodes[0],
		"/clusters/" + cid + "/backup",
		"/backups",
		"/static/features.js",
	} {
		resp, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body := make([]byte, 4096)
		n, _ := resp.Body.Read(body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s -> %d", p, resp.StatusCode)
		}
		if n < 100 {
			t.Fatalf("GET %s body pendek", p)
		}
	}
	// node tidak ada -> 404
	resp, _ := http.Get(ts.URL + "/clusters/" + cid + "/nodes/nd-tidakada")
	if resp.StatusCode != 404 {
		t.Fatalf("node tidak ada seharusnya 404, dapat %d", resp.StatusCode)
	}
	resp.Body.Close()
	_ = strings.TrimSpace
}

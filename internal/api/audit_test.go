package api

import (
	"testing"
)

// TestAuditRecordsQuery memastikan query console tercatat di audit log dan
// dapat diambil lewat API.
func TestAuditRecordsQuery(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "audit-demo", "type": "replication", "topology": "async",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	cs := eng.ListClusters()
	waitFor(t, func() bool {
		c := eng.GetCluster(cs[0].ID)
		return c != nil && c.OnlineCount() == 2
	})
	cid := cs[0].ID

	doJSON(t, "POST", ts.URL+"/api/clusters/"+cid+"/query", map[string]any{
		"statement": "SELECT 1",
	})

	_, got := doJSON(t, "GET", ts.URL+"/api/audit?action=query", nil)
	list, _ := got["audit"].([]any)
	if len(list) == 0 {
		t.Fatal("audit kosong setelah query")
	}
	first := list[0].(map[string]any)
	if first["action"] != "query" {
		t.Errorf("action=%v", first["action"])
	}
	if first["actor"] == "" || first["actor"] == nil {
		t.Errorf("actor kosong: %v", first["actor"])
	}
	if ok, _ := first["success"].(bool); !ok {
		t.Error("query sukses seharusnya tercatat success=true")
	}
}

// TestAuditRecordsFailedAction memastikan aksi gagal tercatat dengan error.
func TestAuditRecordsFailedAction(t *testing.T) {
	ts, _ := newTestServer(t)

	// Query ke cluster yang tidak ada -> gagal -> tercatat.
	doJSON(t, "POST", ts.URL+"/api/clusters/cl-tidak-ada/query", map[string]any{
		"statement": "SELECT 1",
	})

	_, got := doJSON(t, "GET", ts.URL+"/api/audit?failed=1", nil)
	list, _ := got["audit"].([]any)
	if len(list) == 0 {
		t.Fatal("aksi gagal tidak tercatat di audit")
	}
	first := list[0].(map[string]any)
	if ok, _ := first["success"].(bool); ok {
		t.Error("aksi gagal seharusnya success=false")
	}
	if errMsg, _ := first["error"].(string); errMsg == "" {
		t.Error("entri gagal seharusnya memuat error")
	}
}

// TestAuditClearAPI memastikan DELETE /api/audit mengosongkan audit.
func TestAuditClearAPI(t *testing.T) {
	ts, _ := newTestServer(t)
	doJSON(t, "POST", ts.URL+"/api/clusters/cl-x/query", map[string]any{"statement": "SELECT 1"})

	code, _ := doJSON(t, "DELETE", ts.URL+"/api/audit", nil)
	if code != 200 {
		t.Fatalf("clear: %d", code)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/audit", nil)
	if list, _ := got["audit"].([]any); len(list) != 0 {
		t.Fatalf("audit masih %d entri", len(list))
	}
}

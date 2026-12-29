package api

import (
	"strings"
	"testing"
)

// TestQueryHistoryRecorded memastikan query yang dijalankan tercatat di riwayat
// dan dapat diambil lewat API.
func TestQueryHistoryRecorded(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "hist-demo", "type": "group_replication", "topology": "single-primary",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}, {"name": "db-3"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	cs := eng.ListClusters()
	if len(cs) == 0 {
		t.Fatal("cluster tidak terbentuk")
	}
	id := cs[0].ID
	waitFor(t, func() bool {
		c := eng.GetCluster(id)
		return c != nil && len(c.Nodes) == 3 && c.Nodes[0].Status == "online"
	})

	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/query", map[string]any{
		"statement": "SELECT 1",
	})
	if code != 200 {
		t.Fatalf("query: %d", code)
	}

	_, got := doJSON(t, "GET", ts.URL+"/api/query-history?cluster="+id, nil)
	list, _ := got["history"].([]any)
	if len(list) == 0 {
		t.Fatal("riwayat kosong setelah query")
	}
	first := list[0].(map[string]any)
	if !strings.Contains(first["statement"].(string), "SELECT 1") {
		t.Errorf("statement riwayat=%v", first["statement"])
	}
	if ok, _ := first["success"].(bool); !ok {
		t.Error("query sukses seharusnya tercatat success=true")
	}
}

// TestQueryHistoryClearAPI memastikan DELETE /api/query-history mengosongkan riwayat.
func TestQueryHistoryClearAPI(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "hist-clear", "type": "group_replication", "topology": "single-primary",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}, {"name": "db-3"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	cs := eng.ListClusters()
	id := cs[0].ID
	waitFor(t, func() bool {
		c := eng.GetCluster(id)
		return c != nil && len(c.Nodes) == 3 && c.Nodes[0].Status == "online"
	})
	doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/query", map[string]any{"statement": "SELECT 1"})

	code, _ = doJSON(t, "DELETE", ts.URL+"/api/query-history", nil)
	if code != 200 {
		t.Fatalf("clear: %d", code)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/query-history", nil)
	if list, _ := got["history"].([]any); len(list) != 0 {
		t.Fatalf("riwayat masih %d entri", len(list))
	}
}

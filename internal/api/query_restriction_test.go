package api

import (
	"strings"
	"testing"
)

// TestQueryReadOnlyRejectsWritesLewatAPI memastikan mode read-only di settings
// menolak pernyataan write lewat API, sementara SELECT tetap diizinkan.
func TestQueryReadOnlyRejectsWritesLevatAPI(t *testing.T) {
	ts, eng := newTestServer(t)

	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"query": map[string]any{"read_only": true, "timeout_seconds": 5},
	})
	if code != 200 {
		t.Fatalf("update settings: %d", code)
	}

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "ro-api", "type": "replication", "topology": "async",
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
	id := cs[0].ID

	// SELECT tetap boleh.
	if code, out := doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/query", map[string]any{
		"statement": "SELECT 1",
	}); code != 200 {
		t.Fatalf("SELECT seharusnya 200, dapat %d %v", code, out)
	}
	// Write ditolak dengan pesan yang jelas.
	code, out = doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/query", map[string]any{
		"statement": "DROP TABLE app.orders",
	})
	if code != 400 {
		t.Fatalf("DROP seharusnya 400, dapat %d", code)
	}
	if msg, _ := out["error"].(string); !strings.Contains(strings.ToLower(msg), "read-only") &&
		!strings.Contains(strings.ToLower(msg), "hanya-baca") {
		t.Errorf("pesan error tidak menyebut read-only: %q", msg)
	}
}

// TestQuerySettingsRoundTrip memastikan nilai query disimpan dan dibaca kembali.
func TestQuerySettingsRoundTrip(t *testing.T) {
	ts, _ := newTestServer(t)

	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"query": map[string]any{"read_only": true, "timeout_seconds": 15},
	})
	if code != 200 {
		t.Fatalf("update: %d", code)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	q, _ := got["settings"].(map[string]any)["query"].(map[string]any)
	if q == nil {
		t.Fatal("settings tidak memuat query")
	}
	if q["read_only"] != true {
		t.Errorf("read_only=%v", q["read_only"])
	}
	if n, _ := q["timeout_seconds"].(float64); n != 15 {
		t.Errorf("timeout_seconds=%v", q["timeout_seconds"])
	}
}

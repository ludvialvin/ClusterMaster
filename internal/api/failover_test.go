package api

import (
	"testing"
)

// TestFailoverStatusEndpoint memastikan endpoint status failover bekerja untuk
// cluster yang mendukung promosi.
func TestFailoverStatusEndpoint(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "fo-api", "type": "replication", "topology": "async",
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

	code, got := doJSON(t, "GET", ts.URL+"/api/clusters/"+id+"/failover", nil)
	if code != 200 {
		t.Fatalf("status failover: %d", code)
	}
	fo, _ := got["failover"].(map[string]any)
	if fo == nil {
		t.Fatal("respons tanpa failover")
	}
	if fo["primary_missing"] == true {
		t.Error("primary seharusnya tidak hilang")
	}

	// Daftar semua cluster.
	code, got = doJSON(t, "GET", ts.URL+"/api/failover", nil)
	if code != 200 {
		t.Fatalf("daftar failover: %d", code)
	}
	list, _ := got["failover"].([]any)
	if len(list) == 0 {
		t.Error("daftar failover kosong")
	}
}

// TestFailoverUnknownCluster memastikan cluster tak dikenal membalas 404.
func TestFailoverUnknownCluster(t *testing.T) {
	ts, _ := newTestServer(t)
	code, _ := doJSON(t, "GET", ts.URL+"/api/clusters/cl-tidak-ada/failover", nil)
	if code != 404 {
		t.Errorf("cluster tak dikenal: %d, ingin 404", code)
	}
}

// TestMonitorAndFailoverSettingsRoundTrip memastikan pengaturan monitor dan
// failover tersimpan dan terbaca kembali.
func TestMonitorAndFailoverSettingsRoundTrip(t *testing.T) {
	ts, _ := newTestServer(t)

	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"monitor":  map[string]any{"enabled": true, "interval_seconds": 45},
		"failover": map[string]any{"auto": true},
	})
	if code != 200 {
		t.Fatalf("update settings: %d", code)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	s := got["settings"].(map[string]any)
	mon, _ := s["monitor"].(map[string]any)
	if mon == nil || mon["enabled"] != true {
		t.Errorf("monitor tidak tersimpan: %v", s["monitor"])
	}
	if n, _ := mon["interval_seconds"].(float64); n != 45 {
		t.Errorf("interval=%v", mon["interval_seconds"])
	}
	fo, _ := s["failover"].(map[string]any)
	if fo == nil || fo["auto"] != true {
		t.Errorf("failover tidak tersimpan: %v", s["failover"])
	}
}

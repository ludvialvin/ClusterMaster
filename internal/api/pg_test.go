package api

import (
	"testing"
)

// TestPostgresDeployViaAPI memastikan cluster PostgreSQL dapat di-deploy lewat
// API dengan engine yang benar.
func TestPostgresDeployViaAPI(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "pg-api", "type": "postgres_streaming", "engine": "postgres",
		"topology": "async", "version": "16",
		"nodes": []map[string]any{{"name": "pg-1"}, {"name": "pg-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy PG: %d %v", code, out)
	}
	cs := eng.ListClusters()
	if len(cs) == 0 {
		t.Fatal("cluster tidak terbentuk")
	}
	waitFor(t, func() bool {
		c := eng.GetCluster(cs[0].ID)
		return c != nil && c.OnlineCount() == 2
	})

	_, got := doJSON(t, "GET", ts.URL+"/api/clusters/"+cs[0].ID, nil)
	c, _ := got["cluster"].(map[string]any)
	if c == nil {
		c = got
	}
	if c["engine"] != "postgres" {
		t.Errorf("engine=%v, ingin postgres", c["engine"])
	}
	if c["type"] != "postgres_streaming" {
		t.Errorf("type=%v", c["type"])
	}
}

// TestPostgresQueryViaAPI memastikan query console bekerja untuk cluster PG.
func TestPostgresQueryViaAPI(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "pg-q", "type": "postgres_streaming", "engine": "postgres",
		"topology": "async", "version": "16",
		"nodes": []map[string]any{{"name": "pg-1"}, {"name": "pg-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	cs := eng.ListClusters()
	waitFor(t, func() bool {
		c := eng.GetCluster(cs[0].ID)
		return c != nil && c.OnlineCount() == 2
	})

	code, got := doJSON(t, "POST", ts.URL+"/api/clusters/"+cs[0].ID+"/query", map[string]any{
		"statement": "SELECT 1",
	})
	if code != 200 {
		t.Fatalf("query PG: %d %v", code, got)
	}
	res, _ := got["result"].(map[string]any)
	if res == nil || res["row_count"] == float64(0) {
		t.Errorf("hasil query kosong: %v", got)
	}
}

// TestPostgresTypeValidationViaAPI memastikan versi yang salah untuk engine
// ditolak.
func TestPostgresTypeValidationViaAPI(t *testing.T) {
	ts, _ := newTestServer(t)
	code, _ := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "pg-badver", "type": "postgres_streaming", "engine": "postgres",
		"topology": "async", "version": "8.4",
		"nodes": []map[string]any{{"name": "pg-1"}},
	})
	if code != 400 {
		t.Errorf("versi MySQL pada PG seharusnya 400, dapat %d", code)
	}
}

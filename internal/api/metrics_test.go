package api

import (
	"net/http"
	"strings"
	"testing"
)

// TestMetricsEndpointFormat memastikan /metrics mengembalikan format exposition
// Prometheus yang valid beserta metrik utama.
func TestMetricsEndpointFormat(t *testing.T) {
	ts, _ := newTestServer(t)

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("content-type %q", ct)
	}

	body := getBody(t, ts.URL+"/metrics")
	for _, want := range []string{
		"# TYPE cm_cluster_status gauge",
		"# TYPE cm_nodes_online gauge",
		"# TYPE cm_node_lag_seconds gauge",
		"cm_jobs_running ",
		"cm_uptime_seconds ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrik %q tidak ada", want)
		}
	}
}

// TestMetricsReportsDeployedCluster memastikan cluster yang di-deploy muncul
// sebagai baris metrik dengan label yang benar.
func TestMetricsReportsDeployedCluster(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "metrics-cl", "type": "replication", "topology": "async",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	cs := eng.ListClusters()
	if len(cs) == 0 {
		t.Fatal("cluster tidak terbentuk")
	}
	waitFor(t, func() bool {
		c := eng.GetCluster(cs[0].ID)
		return c != nil && len(c.Nodes) == 2 && c.OnlineCount() == 2
	})

	body := getBody(t, ts.URL+"/metrics")
	if !strings.Contains(body, `cm_cluster_status{cluster="metrics-cl"`) {
		t.Error("metrik cluster_status untuk cluster tidak ada")
	}
	if !strings.Contains(body, `cm_nodes_online{cluster="metrics-cl"} 2`) {
		t.Error("metrik nodes_online tidak menunjukkan 2")
	}
	if !strings.Contains(body, `cm_nodes_total{cluster="metrics-cl"} 2`) {
		t.Error("metrik nodes_total tidak menunjukkan 2")
	}
	if !strings.Contains(body, `cm_node_lag_seconds{cluster="metrics-cl",node="db-1"`) {
		t.Error("metrik lag per node tidak ada")
	}
}

// TestMetricsNeverEmitsSecrets memastikan password tidak bocor ke output metrik.
func TestMetricsNeverEmitsSecrets(t *testing.T) {
	ts, eng := newTestServer(t)

	const rahasia = "sangat-rahasia-12345"
	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"ssh": map[string]any{"user": "deploy", "port": 22, "password": rahasia},
	})
	if code != 200 {
		t.Fatalf("update settings: %d", code)
	}
	doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "metrics-secret", "type": "replication", "topology": "async",
		"root_password": rahasia,
		"nodes":         []map[string]any{{"name": "db-1"}},
	})
	waitFor(t, func() bool { return len(eng.ListClusters()) > 0 })

	if strings.Contains(getBody(t, ts.URL+"/metrics"), rahasia) {
		t.Fatal("password muncul di output /metrics")
	}
}

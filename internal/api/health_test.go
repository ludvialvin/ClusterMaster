package api

import (
	"testing"
	"time"
)

// TestHealthEndpoints memastikan /healthz dan /readyz membalas 200 dengan JSON
// yang bisa dipakai probe liveness/readiness.
func TestHealthEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)

	for _, path := range []string{"/healthz", "/readyz"} {
		code, body := doJSON(t, "GET", ts.URL+path, nil)
		if code != 200 {
			t.Fatalf("%s: status %d, ingin 200", path, code)
		}
		if body["status"] != "ok" {
			t.Errorf("%s: status=%v, ingin ok", path, body["status"])
		}
		if body["check"] == "" || body["check"] == nil {
			t.Errorf("%s: field check kosong", path)
		}
	}
}

// TestHealthzReportsUptime memastikan liveness menyertakan uptime.
func TestHealthzReportsUptime(t *testing.T) {
	ts, _ := newTestServer(t)
	code, body := doJSON(t, "GET", ts.URL+"/healthz", nil)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if u, ok := body["uptime"].(string); !ok || u == "" {
		t.Fatalf("uptime tidak dilaporkan: %v", body["uptime"])
	}
}

// TestReadyzReportsClusterCount memastikan readiness melaporkan jumlah cluster
// dari state yang terbaca.
func TestReadyzReportsClusterCount(t *testing.T) {
	ts, eng := newTestServer(t)

	code, body := doJSON(t, "GET", ts.URL+"/readyz", nil)
	if code != 200 || body["detail"] != "clusters=0" {
		t.Fatalf("readyz awal: %d %v", code, body)
	}

	// Deploy satu cluster lalu pastikan jumlahnya terdeteksi.
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "health-demo", "type": "group_replication", "topology": "single-primary",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy: status %d", code)
	}
	waitFor(t, func() bool { return len(eng.ListClusters()) == 1 })

	code, body = doJSON(t, "GET", ts.URL+"/readyz", nil)
	if code != 200 || body["detail"] != "clusters=1" {
		t.Fatalf("readyz setelah deploy: %d %v", code, body)
	}
}

// waitFor menunggu kondisi terpenuhi sampai batas waktu.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("kondisi tidak terpenuhi dalam batas waktu")
}

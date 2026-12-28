package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *engine.Engine) {
	t.Helper()
	if testing.Short() {
		t.Skip("skip tes API di mode -short")
	}
	st := &model.State{Settings: model.Settings{Mode: model.ModeSandbox, DefaultVersion: "8.4"}}
	eng := engine.New(st, store.Open(""))
	eng.Start()
	t.Cleanup(eng.Close)
	srv, err := New(eng)
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, eng
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = strings.NewReader(string(raw))
	}
	req, _ := http.NewRequest(method, url, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func waitCluster(t *testing.T, eng *engine.Engine, id string) *model.Cluster {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		c := eng.GetCluster(id)
		if c != nil && c.Status != model.StatusDeploying {
			return c
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("cluster tidak selesai deploy")
	return nil
}

func TestPagesRender(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, p := range []string{"/", "/clusters", "/deploy", "/jobs", "/settings"} {
		resp, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s -> %d", p, resp.StatusCode)
		}
		if len(body) < 100 {
			t.Fatalf("GET %s body terlalu pendek (%d)", p, len(body))
		}
		if !strings.Contains(string(body), "ClusterMaster") {
			t.Fatalf("GET %s tidak memuat layout", p)
		}
	}
	for _, p := range []string{"/static/app.css", "/static/app.js"} {
		resp, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || len(body) < 1000 {
			t.Fatalf("GET %s -> %d (%d bytes)", p, resp.StatusCode, len(body))
		}
	}
}

func TestCreateClusterAndDetailPage(t *testing.T) {
	ts, eng := newTestServer(t)
	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "api-repl", "type": "replication", "topology": "async",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	if code != http.StatusAccepted {
		t.Fatalf("create status=%d out=%v", code, out)
	}
	cluster := out["cluster"].(map[string]any)
	id := cluster["id"].(string)
	c := waitCluster(t, eng, id)
	if c.Status != model.StatusHealthy {
		t.Fatalf("status=%s", c.Status)
	}

	resp, err := http.Get(ts.URL + "/clusters/" + id)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("detail -> %d", resp.StatusCode)
	}
	html := string(body)
	if !strings.Contains(html, "api-repl") || !strings.Contains(html, "db-1") {
		t.Fatal("detail page tidak menampilkan data cluster")
	}
	if !strings.Contains(html, "<svg") {
		t.Fatal("topologi SVG tidak ter-render")
	}
}

func TestCreateClusterValidationAndConflict(t *testing.T) {
	ts, _ := newTestServer(t)
	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "x", "type": "replication", "nodes": []map[string]any{{"name": "db-1"}},
	})
	if code != http.StatusBadRequest || out["error"] == nil {
		t.Fatalf("invalid name: code=%d out=%v", code, out)
	}
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "dup-name", "type": "replication", "nodes": []map[string]any{{"name": "db-1"}},
	})
	if code != http.StatusAccepted {
		t.Fatalf("first create code=%d", code)
	}
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "dup-name", "type": "replication", "nodes": []map[string]any{{"name": "db-2"}},
	})
	if code != http.StatusConflict {
		t.Fatalf("duplicate name seharusnya 409, dapat %d", code)
	}
}

func TestActionEndpointAndJobs(t *testing.T) {
	ts, eng := newTestServer(t)
	_, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "act-repl", "type": "replication",
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	id := out["cluster"].(map[string]any)["id"].(string)
	c := waitCluster(t, eng, id)

	code, res := doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/actions", map[string]any{
		"action": "rescan",
	})
	if code != http.StatusAccepted || res["job"] == nil {
		t.Fatalf("rescan: code=%d out=%v", code, res)
	}
	// tunggu job rescan selesai sebelum aksi berikutnya
	waitJobDone(t, ts, res["job"].(map[string]any)["id"].(string))
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/actions", map[string]any{
		"action": "stop", "node_id": c.Nodes[0].ID,
	})
	if code != http.StatusAccepted {
		t.Fatalf("stop: code=%d", code)
	}

	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/"+id+"/actions", map[string]any{
		"action": "tidak-ada",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("aksi invalid seharusnya 400, dapat %d", code)
	}
	code, _ = doJSON(t, "POST", ts.URL+"/api/clusters/tidak-ada/actions", map[string]any{"action": "rescan"})
	if code != http.StatusNotFound {
		t.Fatalf("cluster tidak ada seharusnya 404, dapat %d", code)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	ts, _ := newTestServer(t)
	code, out := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"mode": "ssh", "default_version": "8.0",
		"ssh": map[string]any{"user": "deploy", "port": 22},
	})
	if code != http.StatusOK {
		t.Fatalf("update settings: code=%d out=%v", code, out)
	}
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	s := got["settings"].(map[string]any)
	if s["mode"] != "ssh" || s["default_version"] != "8.0" {
		t.Fatalf("settings tidak tersimpan: %v", s)
	}
	code, _ = doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"mode": "ngawur"})
	if code != http.StatusBadRequest {
		t.Fatalf("mode invalid seharusnya 400, dapat %d", code)
	}
}

func TestSSEEndpointStreamsEvents(t *testing.T) {
	ts, eng := newTestServer(t)
	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", ts.URL+"/api/events", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type=%s", ct)
	}
	lines := make(chan string, 16)
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				lines <- string(buf[:n])
			}
			if err != nil {
				close(lines)
				return
			}
		}
	}()
	// hello
	select {
	case first := <-lines:
		if !strings.Contains(first, "hello") {
			t.Fatalf("tidak ada event hello: %q", first)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout menunggu event hello")
	}
	// broadcast event harus diterima
	go eng.Hub().Broadcast(engine.SSEEvent{Type: "event", Data: map[string]any{"message": "ping-test"}})
	deadline := time.After(3 * time.Second)
	for {
		select {
		case chunk, ok := <-lines:
			if !ok {
				t.Fatal("stream tertutup sebelum event diterima")
			}
			if strings.Contains(chunk, "ping-test") {
				if !strings.Contains(chunk, "event: event") {
					t.Fatalf("event SSE harus menyertakan nama event, dapat: %q", chunk)
				}
				return
			}
		case <-deadline:
			t.Fatal("event broadcast tidak diterima")
		}
	}
}

func waitJobDone(t *testing.T, ts *httptest.Server, jobID string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		_, out := doJSON(t, "GET", ts.URL+"/api/jobs/"+jobID, nil)
		if j, ok := out["job"].(map[string]any); ok && j["status"] != "running" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("job %s tidak selesai", jobID)
}

func TestSettingsTheme(t *testing.T) {
	ts, _ := newTestServer(t)

	// default mengikuti sistem
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	s := got["settings"].(map[string]any)
	if s["theme"] != model.ThemeSystem {
		t.Fatalf("tema default=%v, seharusnya system", s["theme"])
	}

	// atribut data-theme pada HTML: system -> dark (default aman), pref tetap system
	resp, err := http.Get(ts.URL + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	html := string(body)
	if !strings.Contains(html, `data-theme="dark"`) {
		t.Fatal("data-theme system seharusnya resolve ke dark")
	}
	if !strings.Contains(html, `data-theme-pref="system"`) {
		t.Fatal("data-theme-pref seharusnya system")
	}

	// ubah ke light
	code, out := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"theme": "light"})
	if code != http.StatusOK {
		t.Fatalf("set theme light: code=%d out=%v", code, out)
	}
	_, got = doJSON(t, "GET", ts.URL+"/api/settings", nil)
	if got["settings"].(map[string]any)["theme"] != model.ThemeLight {
		t.Fatalf("tema tidak tersimpan: %v", got["settings"])
	}

	resp, _ = http.Get(ts.URL + "/settings")
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	html = string(body)
	if !strings.Contains(html, `data-theme="light"`) || !strings.Contains(html, `data-theme-pref="light"`) {
		t.Fatal("light theme tidak diterapkan pada HTML")
	}

	// dark eksplisit
	code, _ = doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"theme": "dark"})
	if code != http.StatusOK {
		t.Fatalf("set theme dark code=%d", code)
	}

	// kembali ke system
	code, _ = doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"theme": "system"})
	if code != http.StatusOK {
		t.Fatalf("set theme system code=%d", code)
	}

	// nilai tak dikenal dinormalkan ke system
	code, out = doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"theme": "neon"})
	if code != http.StatusOK {
		t.Fatalf("theme tak dikenal seharusnya dinormalkan, code=%d out=%v", code, out)
	}
	if out["settings"].(map[string]any)["theme"] != model.ThemeSystem {
		t.Fatalf("tema tak dikenal tidak dinormalkan: %v", out["settings"])
	}

	// update settings lain tidak menghapus tema
	doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{"mode": "ssh"})
	_, got = doJSON(t, "GET", ts.URL+"/api/settings", nil)
	s = got["settings"].(map[string]any)
	if s["theme"] != model.ThemeSystem || s["mode"] != "ssh" {
		t.Fatalf("tema/mode salah: %v", s)
	}
}

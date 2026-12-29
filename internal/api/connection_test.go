package api

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestBuildConnInfo memilih primary sebagai tujuan default dan menyusun
// endpoint untuk semua node.
func TestBuildConnInfo(t *testing.T) {
	c := &model.Cluster{
		ID:   "cl-1",
		Name: "conn-demo",
		Type: model.TypeReplication,
		Config: model.ClusterConfig{
			ReplUser: "repl",
			BasePort: 3306,
		},
		Nodes: []*model.Node{
			{Name: "db-2", Host: "10.0.0.2", Port: 3308, Role: model.RoleReplica, Status: model.NodeOnline},
			{Name: "db-1", Host: "10.0.0.1", Port: 3306, Role: model.RolePrimary, Status: model.NodeOnline},
		},
	}
	info := buildConnInfo(c)
	if info.Primary.Host != "10.0.0.1" || info.Primary.Port != 3306 {
		t.Fatalf("primary salah: %+v", info.Primary)
	}
	if len(info.Endpoints) != 2 {
		t.Fatalf("endpoint: %d", len(info.Endpoints))
	}
	// primary harus di urutan pertama
	if !info.Endpoints[0].Primary {
		t.Error("primary seharusnya di urutan pertama")
	}
}

// TestConnInfoDefaultsHostPort memastikan host & port kosong diberi nilai wajar.
func TestConnInfoDefaultsHostPort(t *testing.T) {
	c := &model.Cluster{
		ID: "cl-2", Name: "defaults",
		Nodes: []*model.Node{{Name: "db-1", Role: model.RolePrimary, Status: model.NodeOnline}},
	}
	info := buildConnInfo(c)
	if len(info.Endpoints) != 1 {
		t.Fatalf("endpoint: %d", len(info.Endpoints))
	}
	if info.Endpoints[0].Host != "db-1" {
		t.Errorf("host default=%q", info.Endpoints[0].Host)
	}
	if info.Endpoints[0].Port != 3306 {
		t.Errorf("port default=%d", info.Endpoints[0].Port)
	}
}

// TestConnCommands memastikan perintah dibuat dan tidak berisi password.
func TestConnCommands(t *testing.T) {
	c := &model.Cluster{
		ID: "cl-3", Name: "cmds",
		Config: model.ClusterConfig{ReplUser: "repluser", RootPassword: "jangan-tampil"},
		Nodes:  []*model.Node{{Name: "db-1", Host: "10.1.1.1", Port: 3310, Role: model.RolePrimary}},
	}
	cmds := connCommands(buildConnInfo(c))
	if len(cmds) == 0 {
		t.Fatal("tidak ada perintah")
	}
	for _, c := range cmds {
		if c.Command == "" {
			t.Error("perintah kosong")
		}
		if strings.Contains(c.Command, "jangan-tampil") {
			t.Errorf("perintah memuat password: %s", c.Command)
		}
	}
	// host dan port harus muncul di perintah mysql CLI
	found := false
	for _, c := range cmds {
		if strings.Contains(c.Command, "10.1.1.1") && strings.Contains(c.Command, "3310") {
			found = true
		}
	}
	if !found {
		t.Error("perintah tidak memuat host/port primary")
	}
}

// TestConnCommandsNoNodes memastikan cluster tanpa node tidak menghasilkan perintah.
func TestConnCommandsNoNodes(t *testing.T) {
	c := &model.Cluster{ID: "cl-4", Name: "empty"}
	if cmds := connCommands(buildConnInfo(c)); len(cmds) != 0 {
		t.Fatalf("ingin 0 perintah, dapat %d", len(cmds))
	}
}

// TestConnectionTabRenders memastikan tab koneksi dirender dengan endpoint dan
// perintah siap pakai, tanpa membocorkan password.
func TestConnectionTabRenders(t *testing.T) {
	ts, eng := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "conn-render", "type": "group_replication", "topology": "single-primary",
		"root_password": "root-secret-xyz",
		"nodes":         []map[string]any{{"name": "db-1"}, {"name": "db-2"}, {"name": "db-3"}},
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
		return c != nil && len(c.Nodes) > 0 && c.Nodes[0].Port > 0
	})

	body := getBody(t, ts.URL+"/clusters/"+id+"?tab=connection")
	for _, want := range []string{"Connection info", "Quick commands", "mysql -h", "data-copy"} {
		if !strings.Contains(body, want) {
			t.Errorf("halaman koneksi tidak memuat %q", want)
		}
	}
	if strings.Contains(body, "root-secret-xyz") {
		t.Error("halaman koneksi membocorkan password root")
	}
	// tab koneksi harus ditandai aktif
	if !strings.Contains(body, "tab-active") {
		t.Error("tidak ada tab aktif")
	}
}

// getBody mengambil isi halaman dan memastikan status 200.
func getBody(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

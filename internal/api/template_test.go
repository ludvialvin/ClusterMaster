package api

import (
	"testing"
)

// TestTemplateCRUD memastikan siklus buat/daftar/ubah/hapus lewat API berjalan.
func TestTemplateCRUD(t *testing.T) {
	ts, _ := newTestServer(t)

	code, out := doJSON(t, "POST", ts.URL+"/api/templates", map[string]any{
		"name": "prod-tpl", "type": "group_replication",
		"topology": "single-primary", "node_names": []string{"db-1", "db-2", "db-3"},
	})
	if code != 201 {
		t.Fatalf("buat template: %d %v", code, out)
	}
	tpl := out["template"].(map[string]any)
	id := tpl["id"].(string)
	if tpl["name"] != "prod-tpl" {
		t.Errorf("nama template %v", tpl["name"])
	}

	_, list := doJSON(t, "GET", ts.URL+"/api/templates", nil)
	arr, _ := list["templates"].([]any)
	if len(arr) != 1 {
		t.Fatalf("daftar template: %d", len(arr))
	}

	code, out = doJSON(t, "PUT", ts.URL+"/api/templates/"+id, map[string]any{
		"type": "replication", "topology": "async",
	})
	if code != 200 {
		t.Fatalf("ubah template: %d %v", code, out)
	}
	if out["template"].(map[string]any)["type"] != "replication" {
		t.Error("tipe template tidak berubah")
	}

	code, _ = doJSON(t, "DELETE", ts.URL+"/api/templates/"+id, nil)
	if code != 200 {
		t.Fatalf("hapus template: %d", code)
	}
	_, list = doJSON(t, "GET", ts.URL+"/api/templates", nil)
	if a, _ := list["templates"].([]any); len(a) != 0 {
		t.Fatalf("template masih ada: %d", len(a))
	}
}

// TestTemplateValidation memastikan input tidak valid ditolak dengan 400/404.
func TestTemplateValidation(t *testing.T) {
	ts, _ := newTestServer(t)

	code, _ := doJSON(t, "POST", ts.URL+"/api/templates", map[string]any{"name": ""})
	if code != 400 {
		t.Errorf("nama kosong: %d, ingin 400", code)
	}
	code, _ = doJSON(t, "GET", ts.URL+"/api/templates/tpl-tidak-ada", nil)
	if code != 404 {
		t.Errorf("template tak dikenal: %d, ingin 404", code)
	}
}

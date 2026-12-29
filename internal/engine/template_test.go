package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestCreateAndListTemplate memastikan template tersimpan dan dapat diambil.
func TestCreateAndListTemplate(t *testing.T) {
	e := newTestEngine(t)

	tpl, err := e.CreateTemplate(TemplateInput{
		Name: "prod-3node", Type: model.TypeGroupReplication,
		Topology: model.TopologySinglePrimary, Version: "8.4",
		NodeNames: []string{"db-1", "db-2", "db-3"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	if tpl.ID == "" || tpl.NodeCount != 3 {
		t.Fatalf("template %+v", tpl)
	}
	list := e.ListTemplates()
	if len(list) != 1 || list[0].Name != "prod-3node" {
		t.Fatalf("daftar template: %+v", list)
	}
}

// TestCreateTemplateRejectsDuplicateName memastikan nama ganda ditolak.
func TestCreateTemplateRejectsDuplicateName(t *testing.T) {
	e := newTestEngine(t)
	if _, err := e.CreateTemplate(TemplateInput{Name: "dup"}); err != nil {
		t.Fatalf("pertama: %v", err)
	}
	if _, err := e.CreateTemplate(TemplateInput{Name: "DUP"}); err == nil {
		t.Fatal("nama ganda (case-insensitive) seharusnya ditolak")
	}
}

// TestCreateTemplateDefaults memastikan nilai bawaan terisi.
func TestCreateTemplateDefaults(t *testing.T) {
	e := newTestEngine(t)
	tpl, err := e.CreateTemplate(TemplateInput{Name: "minimal"})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	if tpl.Type != model.TypeReplication || tpl.Mode != model.ModeSandbox {
		t.Errorf("default type/mode: %q %q", tpl.Type, tpl.Mode)
	}
	if tpl.NodeCount != 1 {
		t.Errorf("node_count=%d, ingin 1", tpl.NodeCount)
	}
	if tpl.Version == "" {
		t.Error("version seharusnya diisi dari settings")
	}
}

// TestCreateTemplateValidation memastikan input tidak valid ditolak.
func TestCreateTemplateValidation(t *testing.T) {
	e := newTestEngine(t)
	if _, err := e.CreateTemplate(TemplateInput{Name: ""}); err == nil {
		t.Error("nama kosong seharusnya ditolak")
	}
	if _, err := e.CreateTemplate(TemplateInput{Name: "x", Type: "ngawur"}); err == nil {
		t.Error("tipe tidak valid seharusnya ditolak")
	}
	long := make([]byte, 100)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := e.CreateTemplate(TemplateInput{Name: string(long)}); err == nil {
		t.Error("nama terlalu panjang seharusnya ditolak")
	}
}

// TestUpdateTemplate memastikan perubahan field tersimpan.
func TestUpdateTemplate(t *testing.T) {
	e := newTestEngine(t)
	tpl, _ := e.CreateTemplate(TemplateInput{Name: "upd", Type: model.TypeReplication})

	upd, err := e.UpdateTemplate(tpl.ID, TemplateInput{
		Type: model.TypeGroupReplication, Topology: model.TopologyMultiPrimary,
		NodeNames: []string{"a", "b"},
	})
	if err != nil {
		t.Fatalf("UpdateTemplate: %v", err)
	}
	if upd.Type != model.TypeGroupReplication || upd.NodeCount != 2 {
		t.Fatalf("hasil update: %+v", upd)
	}
	if upd.Name != "upd" {
		t.Errorf("nama berubah tanpa diminta: %q", upd.Name)
	}
}

// TestDeleteTemplate memastikan template yang dihapus hilang dari daftar.
func TestDeleteTemplate(t *testing.T) {
	e := newTestEngine(t)
	tpl, _ := e.CreateTemplate(TemplateInput{Name: "del"})

	if err := e.DeleteTemplate(tpl.ID); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if len(e.ListTemplates()) != 0 {
		t.Error("template masih ada setelah dihapus")
	}
	if err := e.DeleteTemplate(tpl.ID); err == nil {
		t.Error("menghapus template yang tidak ada seharusnya error")
	}
}

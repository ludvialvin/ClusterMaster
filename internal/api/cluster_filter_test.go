package api

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

func sampleClusters() []*model.Cluster {
	return []*model.Cluster{
		{ID: "cl-1", Name: "prod-orders", Type: model.TypeReplication, Topology: model.TopologyAsync, Version: "8.4", Status: model.StatusHealthy},
		{ID: "cl-2", Name: "staging-gr", Type: model.TypeGroupReplication, Topology: model.TopologySinglePrimary, Version: "8.0", Status: model.StatusDegraded},
		{ID: "cl-3", Name: "prod-analytics", Type: model.TypeReplication, Topology: model.TopologySemiSync, Version: "8.4", Status: model.StatusHealthy},
	}
}

func TestClusterFilterNoCriteria(t *testing.T) {
	list := sampleClusters()
	got := clusterFilter{}.apply(list)
	if len(got) != len(list) {
		t.Fatalf("tanpa filter semua harus lolos: %d", len(got))
	}
}

func TestClusterFilterByQuery(t *testing.T) {
	list := sampleClusters()
	got := clusterFilter{Query: "PROD"}.apply(list)
	if len(got) != 2 {
		t.Fatalf("filter 'PROD' (case-insensitive): %d", len(got))
	}
	for _, c := range got {
		if c.Name != "prod-orders" && c.Name != "prod-analytics" {
			t.Errorf("cluster tak cocok lolos: %s", c.Name)
		}
	}
}

func TestClusterFilterByStatus(t *testing.T) {
	got := clusterFilter{Status: model.StatusDegraded}.apply(sampleClusters())
	if len(got) != 1 || got[0].Name != "staging-gr" {
		t.Fatalf("filter status: %+v", got)
	}
}

func TestClusterFilterByType(t *testing.T) {
	got := clusterFilter{Type: model.TypeGroupReplication}.apply(sampleClusters())
	if len(got) != 1 || got[0].Name != "staging-gr" {
		t.Fatalf("filter tipe: %+v", got)
	}
}

func TestClusterFilterCombined(t *testing.T) {
	got := clusterFilter{Query: "prod", Status: model.StatusHealthy, Type: model.TypeReplication}.
		apply(sampleClusters())
	if len(got) != 2 {
		t.Fatalf("filter gabungan: %d", len(got))
	}
	got = clusterFilter{Query: "prod", Type: model.TypeGroupReplication}.apply(sampleClusters())
	if len(got) != 0 {
		t.Fatalf("filter gabungan tanpa hasil: %d", len(got))
	}
}

func TestClusterFilterMatchesVersion(t *testing.T) {
	got := clusterFilter{Query: "8.0"}.apply(sampleClusters())
	if len(got) != 1 || got[0].Name != "staging-gr" {
		t.Fatalf("filter versi: %+v", got)
	}
}

func TestClusterFilterMarkActive(t *testing.T) {
	var f clusterFilter
	f.markActive()
	if f.Active {
		t.Error("tanpa kriteria seharusnya tidak aktif")
	}
	f = clusterFilter{Query: "x"}
	f.markActive()
	if !f.Active {
		t.Error("dengan query seharusnya aktif")
	}
	f = clusterFilter{Status: "healthy"}
	f.markActive()
	if !f.Active {
		t.Error("dengan status seharusnya aktif")
	}
}

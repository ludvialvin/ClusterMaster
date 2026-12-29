// Filter dan pencarian daftar cluster untuk dashboard multi-cluster.
package api

import (
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// clusterFilter menyimpan kriteria penyaringan daftar cluster.
type clusterFilter struct {
	Query  string // kata kunci nama/tipe/topologi
	Status string // healthy | degraded | failed | deploying (kosong = semua)
	Type   string // replication | group_replication (kosong = semua)
	// Active bernilai true bila ada filter yang diterapkan. Field diekspor
	// agar dapat dipakai langsung oleh template.
	Active bool
}

// markActive mengisi field Active berdasarkan kriteria yang terisi.
func (f *clusterFilter) markActive() {
	f.Active = strings.TrimSpace(f.Query) != "" ||
		strings.TrimSpace(f.Status) != "" ||
		strings.TrimSpace(f.Type) != ""
}

// apply menyaring cluster sesuai kriteria filter.
func (f clusterFilter) apply(list []*model.Cluster) []*model.Cluster {
	q := strings.ToLower(strings.TrimSpace(f.Query))
	status := strings.TrimSpace(f.Status)
	typ := strings.TrimSpace(f.Type)

	if q == "" && status == "" && typ == "" {
		return list
	}
	out := make([]*model.Cluster, 0, len(list))
	for _, c := range list {
		if c == nil {
			continue
		}
		if status != "" && c.Status != status {
			continue
		}
		if typ != "" && c.Type != typ {
			continue
		}
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{
				c.Name, c.ID, c.Type, c.Topology, c.Version, c.Status,
			}, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

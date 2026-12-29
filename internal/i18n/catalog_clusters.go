// Katalog pesan untuk halaman daftar cluster.
package i18n

func init() {
	register(EN, map[string]string{
		"common.detail":               "Detail",
		"clusters.count":              "%d clusters",
		"clusters.search":             "Search clusters",
		"clusters.search_ph":          "name, type, version…",
		"clusters.status":             "Status",
		"clusters.filtered_of":        "filtered from %d total",
		"clusters.filter_empty_title": "No clusters match this filter",
		"clusters.filter_empty_body":  "Try a different keyword or clear the filters.",
		"clusters.healthy":            "%d healthy",
		"clusters.empty.title":        "No clusters yet",
		"clusters.empty.body":         "Create your first MySQL cluster — choose replication or group replication.",
	})
	register(ID, map[string]string{
		"common.detail":               "Detail",
		"clusters.count":              "%d cluster",
		"clusters.search":             "Cari cluster",
		"clusters.search_ph":          "nama, tipe, versi…",
		"clusters.status":             "Status",
		"clusters.filtered_of":        "terfilter dari %d total",
		"clusters.filter_empty_title": "Tidak ada cluster yang cocok",
		"clusters.filter_empty_body":  "Coba kata kunci lain atau hapus filter.",
		"clusters.healthy":            "%d sehat",
		"clusters.empty.title":        "Belum ada cluster",
		"clusters.empty.body":         "Buat cluster MySQL pertama Anda — pilih replication atau group replication.",
	})
}

func init() {
	register(EN, map[string]string{
		"quorum.min_nodes":   "minimum %d of %d nodes",
		"quorum.one_primary": "1 primary",
	})
	register(ID, map[string]string{
		"quorum.min_nodes":   "minimal %d dari %d node",
		"quorum.one_primary": "1 primary",
	})
}

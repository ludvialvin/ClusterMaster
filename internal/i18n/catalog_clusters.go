// Katalog pesan untuk halaman daftar cluster.
package i18n

func init() {
	register(EN, map[string]string{
		"common.detail":        "Detail",
		"clusters.count":       "%d clusters",
		"clusters.healthy":     "%d healthy",
		"clusters.empty.title": "No clusters yet",
		"clusters.empty.body":  "Create your first MySQL cluster — choose replication or group replication.",
	})
	register(ID, map[string]string{
		"common.detail":        "Detail",
		"clusters.count":       "%d cluster",
		"clusters.healthy":     "%d healthy",
		"clusters.empty.title": "Belum ada cluster",
		"clusters.empty.body":  "Buat cluster MySQL pertama Anda — pilih replication atau group replication.",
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

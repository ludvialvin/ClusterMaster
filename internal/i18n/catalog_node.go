// Katalog pesan untuk node (kartu & halaman detail node).
package i18n

func init() {
	register(EN, map[string]string{
		"role.primary":        "PRIMARY",
		"role.member":         "MEMBER",
		"role.secondary":      "SECONDARY",
		"node.override_count": "%d override",
		"node.io_thread":      "IO thread",
		"node.sql_thread":     "SQL thread",
		"node.lag":            "Lag",
		"node.source":         "Source",
		"node.member_state":   "Member state",
		"node.read_only":      "Read only",
		"node.database":       "Database",
		"node.db_tables":      "%d db · %d tables",
		"node.data_size":      "Data size",
		"node.detail_config":  "Detail & configuration",
		"node.make_primary":   "Make primary",
	})
	register(ID, map[string]string{
		"role.primary":        "PRIMARY",
		"role.member":         "MEMBER",
		"role.secondary":      "SECONDARY",
		"node.override_count": "%d override",
		"node.io_thread":      "Thread IO",
		"node.sql_thread":     "Thread SQL",
		"node.lag":            "Lag",
		"node.source":         "Sumber",
		"node.member_state":   "Status member",
		"node.read_only":      "Hanya baca",
		"node.database":       "Database",
		"node.db_tables":      "%d db · %d tabel",
		"node.data_size":      "Ukuran data",
		"node.detail_config":  "Detail & konfigurasi",
		"node.make_primary":   "Jadikan primary",
	})
}

func init() {
	register(EN, map[string]string{
		"jobs.title":           "Jobs",
		"jobs.count":           "%d operations recorded",
		"jobs.empty":           "No jobs yet. Deployments and node actions will appear here.",
		"jobs.started":         "started",
		"jobs.finished":        "finished",
		"jobs.progress":        "progress",
		"jobs.no_logs":         "No logs yet.",
		"jobs.select_job":      "Select a job to view its log",
		"jobs.select_job_hint": "Real-time streaming logs appear here.",
	})
	register(ID, map[string]string{
		"jobs.title":           "Job & Log",
		"jobs.count":           "%d operasi tercatat",
		"jobs.empty":           "Belum ada job. Deployment dan aksi node akan tercatat di sini.",
		"jobs.started":         "mulai",
		"jobs.finished":        "selesai",
		"jobs.progress":        "progres",
		"jobs.no_logs":         "Belum ada log.",
		"jobs.select_job":      "Pilih job untuk melihat log",
		"jobs.select_job_hint": "Log streaming real-time tampil di sini.",
	})
}

func init() {
	register(EN, map[string]string{
		"query.title":                "Query console",
		"query.history":              "Recent queries",
		"query.history_clear":        "Clear",
		"query.history_empty":        "No queries yet.",
		"query.rw":                   "read / write",
		"query.run_on":               "Run on",
		"query.preset.select_orders": "SELECT orders",
		"query.run":                  "Run",
		"query.hint_pre":             "Press",
		"query.hint_post":            "to run. Sandbox mode supports SELECT/SHOW/INSERT/UPDATE/DELETE.",
		"query.failed":               "Query failed",
		"query.rows":                 "%d rows",
		"query.affected":             "%d rows affected",
		"query.truncated":            "result truncated",
	})
	register(ID, map[string]string{
		"query.title":                "Konsol query",
		"query.history":              "Query terakhir",
		"query.history_clear":        "Hapus",
		"query.history_empty":        "Belum ada query.",
		"query.rw":                   "baca / tulis",
		"query.run_on":               "Jalankan pada",
		"query.preset.select_orders": "SELECT orders",
		"query.run":                  "Jalankan",
		"query.hint_pre":             "Tekan",
		"query.hint_post":            "untuk menjalankan. Mode sandbox mendukung SELECT/SHOW/INSERT/UPDATE/DELETE.",
		"query.failed":               "Query gagal",
		"query.rows":                 "%d baris",
		"query.affected":             "%d baris terpengaruh",
		"query.truncated":            "hasil dipotong",
	})
}

func init() {
	register(EN, map[string]string{
		"node.version":           "MySQL version",
		"node.uptime":            "Uptime",
		"node.conn_active":       "%d connections · %d active",
		"node.data":              "Data",
		"node.write_mode":        "Write mode",
		"node.config.title":      "MySQL configuration",
		"node.config.hint":       "Change safe variables; non-dynamic changes are stored for restart.",
		"node.config.reset":      "Reset override",
		"node.config.save":       "Save changes",
		"node.config.all":        "All",
		"node.config.overridden": "changed",
		"node.config.restart":    "restart",
		"node.config.managed":    "managed",
		"node.config.default":    "default",
		"node.repl.title":        "Replication & group",
		"node.role":              "Role",
		"node.no_runtime_info":   "Runtime info unavailable.",
		"node.others":            "Other nodes",
		"node.query_desc":        "Run SQL on %s or another node in the cluster.",
		"node.backup_desc":       "Dump this node's data to local, NAS, S3, or SFTP.",
	})
	register(ID, map[string]string{
		"node.version":           "Versi MySQL",
		"node.uptime":            "Uptime",
		"node.conn_active":       "%d koneksi · %d aktif",
		"node.data":              "Data",
		"node.write_mode":        "Mode tulis",
		"node.config.title":      "Konfigurasi MySQL",
		"node.config.hint":       "Ubah variabel yang aman; perubahan non-dinamis disimpan untuk restart.",
		"node.config.reset":      "Reset",
		"node.config.save":       "Simpan perubahan",
		"node.config.all":        "Semua",
		"node.config.overridden": "diubah",
		"node.config.restart":    "restart",
		"node.config.managed":    "dikelola",
		"node.config.default":    "bawaan",
		"node.repl.title":        "Replikasi & group",
		"node.role":              "Peran",
		"node.no_runtime_info":   "Info runtime tidak tersedia.",
		"node.others":            "Node lain",
		"node.query_desc":        "Jalankan SQL pada %s atau node lain di cluster.",
		"node.backup_desc":       "Dump data node ini ke local, NAS, S3, atau SFTP.",
	})
}

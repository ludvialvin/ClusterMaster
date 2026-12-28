// Katalog pesan untuk judul & subjudul halaman.
package i18n

func init() {
	register(EN, map[string]string{
		"page.dashboard.title": "Dashboard",
		"page.dashboard.sub":   "Overview of all MySQL clusters",
		"page.clusters.title":  "Clusters",
		"page.clusters.sub":    "All managed clusters",
		"page.deploy.title":    "Deploy Cluster",
		"page.deploy.sub":      "Create a new MySQL cluster",
		"page.jobs.title":      "Jobs & Log",
		"page.jobs.sub":        "Operation history and live log streaming",
		"page.settings.title":  "Settings",
		"page.settings.sub":    "Engine defaults and appearance",
		"page.backup.title":    "Backup",
		"page.backups.title":   "Backups",
		"page.backups.sub":     "Storage targets, schedules, and history",
	})
	register(ID, map[string]string{
		"page.dashboard.title": "Dashboard",
		"page.dashboard.sub":   "Ringkasan seluruh cluster MySQL",
		"page.clusters.title":  "Clusters",
		"page.clusters.sub":    "Semua cluster yang dikelola",
		"page.deploy.title":    "Deploy Cluster",
		"page.deploy.sub":      "Buat cluster MySQL baru",
		"page.jobs.title":      "Jobs & Log",
		"page.jobs.sub":        "Riwayat operasi dan streaming log",
		"page.settings.title":  "Settings",
		"page.settings.sub":    "Pengaturan default engine",
		"page.backup.title":    "Backup",
		"page.backups.title":   "Backups",
		"page.backups.sub":     "Target penyimpanan, jadwal, dan riwayat",
	})
}

func init() {
	register(EN, map[string]string{
		"app.tagline":                 "MySQL cluster control",
		"footer.tagline":              "MySQL cluster control plane",
		"footer.connecting":           "connecting…",
		"nav.navigation":              "Navigation",
		"nav.system":                  "System",
		"nav.dashboard":               "Dashboard",
		"nav.clusters":                "Clusters",
		"nav.deploy":                  "Deploy Cluster",
		"nav.jobs":                    "Jobs & Log",
		"nav.settings":                "Settings",
		"nav.menu":                    "Menu",
		"label.engine_mode":           "Engine mode",
		"status.control_plane_active": "Control plane active",
	})
	register(ID, map[string]string{
		"app.tagline":                 "Kontrol cluster MySQL",
		"footer.tagline":              "control plane cluster MySQL",
		"footer.connecting":           "menghubungkan…",
		"nav.navigation":              "Navigasi",
		"nav.system":                  "Sistem",
		"nav.dashboard":               "Dashboard",
		"nav.clusters":                "Clusters",
		"nav.deploy":                  "Deploy Cluster",
		"nav.jobs":                    "Jobs & Log",
		"nav.settings":                "Settings",
		"nav.menu":                    "Menu",
		"label.engine_mode":           "Mode engine",
		"status.control_plane_active": "Control plane aktif",
	})
}

func init() {
	register(EN, map[string]string{
		"settings.appearance.title": "Appearance",
		"settings.appearance.hint":  "Choose the interface theme. Default follows your device setting.",
		"settings.theme.note":       "Your choice is saved automatically.",
		"settings.general.title":    "General settings",
		"settings.general.hint":     "Default values used when creating a new cluster.",
		"settings.mode.label":       "Default engine mode",
		"settings.version.label":    "Default MySQL version",
		"settings.ssh.title":        "Default SSH credentials",
		"settings.ssh.hint":         "Used for SSH-mode clusters when the SSH fields in the deploy form are empty.",
		"settings.ssh.user":         "User",
		"settings.ssh.port":         "Port",
		"settings.ssh.password":     "Password",
		"settings.ssh.key_path":     "Private key path",
		"settings.save":             "Save settings",
		"settings.saved":            "Settings saved",
		"settings.about.title":      "About engine modes",
		"settings.about.sandbox":    "simulates MySQL without a real server, ideal for trying deploy, failover, and monitoring flows.",
		"settings.about.ssh":        "runs MySQL commands over SSH to the target host (requires a user with sudo NOPASSWD and systemd).",
		"lang.en.hint":              "Interface in English (default)",
		"lang.id.hint":              "Antarmuka dalam Bahasa Indonesia",
	})
	register(ID, map[string]string{
		"settings.appearance.title": "Tampilan",
		"settings.appearance.hint":  "Pilih tema antarmuka. Default mengikuti pengaturan perangkat Anda.",
		"settings.theme.note":       "Pilihan Anda disimpan otomatis.",
		"settings.general.title":    "Pengaturan umum",
		"settings.general.hint":     "Nilai default yang dipakai saat membuat cluster baru.",
		"settings.mode.label":       "Mode engine default",
		"settings.version.label":    "Versi MySQL default",
		"settings.ssh.title":        "Kredensial SSH default",
		"settings.ssh.hint":         "Dipakai untuk cluster mode SSH bila kolom SSH di form deploy dikosongkan.",
		"settings.ssh.user":         "User",
		"settings.ssh.port":         "Port",
		"settings.ssh.password":     "Password",
		"settings.ssh.key_path":     "Path private key",
		"settings.save":             "Simpan pengaturan",
		"settings.saved":            "Pengaturan disimpan",
		"settings.about.title":      "Tentang mode engine",
		"settings.about.sandbox":    "menyimulasikan MySQL tanpa server nyata, cocok untuk mencoba alur deploy, failover, dan monitoring.",
		"settings.about.ssh":        "menjalankan perintah MySQL melalui SSH ke host target (perlu user dengan sudo NOPASSWD dan systemd).",
		"lang.en.hint":              "Interface in English (default)",
		"lang.id.hint":              "Antarmuka dalam Bahasa Indonesia",
	})
}

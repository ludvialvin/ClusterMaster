// Katalog pesan untuk format waktu relatif.
package i18n

func init() {
	register(EN, map[string]string{
		"time.just_now":    "just now",
		"time.seconds_ago": "%d seconds ago",
		"time.minutes_ago": "%d minutes ago",
		"time.hours_ago":   "%d hours ago",
		"time.days_ago":    "%d days ago",
	})
	register(ID, map[string]string{
		"time.just_now":    "baru saja",
		"time.seconds_ago": "%d detik lalu",
		"time.minutes_ago": "%d menit lalu",
		"time.hours_ago":   "%d jam lalu",
		"time.days_ago":    "%d hari lalu",
	})
}

func init() {
	register(EN, map[string]string{
		"err.language_unsupported": "unsupported language (choose English or Bahasa Indonesia)",
	})
	register(ID, map[string]string{
		"err.language_unsupported": "bahasa tidak didukung (pilih English atau Bahasa Indonesia)",
	})
}

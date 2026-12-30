// Penyisipan info sesi ke data halaman agar layout menampilkan pengguna aktif.
package api

import "net/http"

// withSession menambahkan data pengguna aktif ke peta data halaman.
func withSession(r *http.Request, data map[string]any) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	if sess := currentSession(r); sess != nil {
		data["CurrentUser"] = sess
		data["CurrentUsername"] = sess.Username
	}
	return data
}

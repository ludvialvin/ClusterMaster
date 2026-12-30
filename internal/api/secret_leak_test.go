package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestSettingsDoesNotLeakSSHPassword memastikan password SSH tidak pernah
// dikirim ke browser — baik di halaman HTML maupun di respons API.
func TestSettingsDoesNotLeakSSHPassword(t *testing.T) {
	ts, _ := newTestServer(t)

	const rahasia = "super-rahasia-ssh-123"
	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"ssh": map[string]any{"user": "deploy", "port": 22, "password": rahasia},
	})
	if code != http.StatusOK {
		t.Fatalf("update settings: %d", code)
	}

	// API tidak boleh memuat password asli.
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	ssh := got["settings"].(map[string]any)["ssh"].(map[string]any)
	if pw, _ := ssh["password"].(string); strings.Contains(pw, rahasia) {
		t.Errorf("API membocorkan password SSH: %q", pw)
	}

	// Halaman HTML juga tidak boleh memuatnya.
	resp, err := http.Get(ts.URL + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), rahasia) {
		t.Error("halaman settings membocorkan password SSH di HTML")
	}
	if !strings.Contains(string(body), "settings.ssh") && !strings.Contains(string(body), "stored") {
		// Halaman harus memberi petunjuk bahwa password sudah tersimpan.
		t.Log("catatan: tidak menemukan penanda password tersimpan di HTML")
	}
}

// TestSettingsPasswordEmptyKeepsStored memastikan menyimpan settings dengan
// password kosong tidak menghapus password yang sudah tersimpan.
func TestSettingsPasswordEmptyKeepsStored(t *testing.T) {
	ts, eng := newTestServer(t)

	const rahasia = "tetap-tersimpan"
	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"ssh": map[string]any{"user": "deploy", "port": 22, "password": rahasia},
	})
	if code != http.StatusOK {
		t.Fatalf("update pertama: %d", code)
	}
	// Simpan ulang tanpa password (form mengirim string kosong).
	code, _ = doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"ssh": map[string]any{"user": "deploy", "port": 22, "password": ""},
	})
	if code != http.StatusOK {
		t.Fatalf("update kedua: %d", code)
	}

	if got := eng.Settings().SSH.Password; got != rahasia {
		t.Fatalf("password tersimpan berubah/hilang: %q", got)
	}
}

// TestBackupTargetListMasksSecrets memastikan daftar target backup tidak
// membocorkan secret key S3 maupun password SFTP.
func TestBackupTargetListMasksSecrets(t *testing.T) {
	ts, _ := newTestServer(t)

	const secretKey = "s3-secret-abcdef123456"
	const sftpPass = "sftp-password-98765"

	code, out := doJSON(t, "POST", ts.URL+"/api/backup-targets", map[string]any{
		"name": "s3-mask", "type": "s3", "bucket": "b",
		"access_key": "AKIA", "secret_key": secretKey,
	})
	if code != http.StatusCreated {
		t.Fatalf("buat target s3: %d %v", code, out)
	}
	code, out = doJSON(t, "POST", ts.URL+"/api/backup-targets", map[string]any{
		"name": "sftp-mask", "type": "sftp", "host": "h.example", "user": "u",
		"password": sftpPass,
	})
	if code != http.StatusCreated {
		t.Fatalf("buat target sftp: %d %v", code, out)
	}

	_, list := doJSON(t, "GET", ts.URL+"/api/backup-targets", nil)
	raw := jsonString(t, list)
	if strings.Contains(raw, secretKey) {
		t.Error("daftar target membocorkan secret key S3")
	}
	if strings.Contains(raw, sftpPass) {
		t.Error("daftar target membocorkan password SFTP")
	}
}

// jsonString mengubah nilai menjadi JSON untuk pencarian substring sederhana.
func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

// TestClusterAPIHidesPasswords memastikan password root/repl dan SSH cluster
// tidak dikembalikan oleh API cluster.
func TestClusterAPIHidesPasswords(t *testing.T) {
	ts, eng := newTestServer(t)

	const rootPass = "root-rahasia-999"
	const replPass = "repl-rahasia-888"
	code, out := doJSON(t, "POST", ts.URL+"/api/clusters", map[string]any{
		"name": "leak-demo", "type": "group_replication", "topology": "single-primary",
		"root_password": rootPass, "repl_password": replPass,
		"nodes": []map[string]any{{"name": "db-1"}, {"name": "db-2"}},
	})
	if code != 202 {
		t.Fatalf("deploy: %d %v", code, out)
	}
	raw := jsonString(t, out)
	if strings.Contains(raw, rootPass) || strings.Contains(raw, replPass) {
		t.Error("respons deploy membocorkan password cluster")
	}

	clusters := eng.ListClusters()
	if len(clusters) == 0 {
		t.Fatal("cluster tidak terbentuk")
	}
	id := clusters[0].ID

	_, got := doJSON(t, "GET", ts.URL+"/api/clusters/"+id, nil)
	if s := jsonString(t, got); strings.Contains(s, rootPass) || strings.Contains(s, replPass) {
		t.Error("GET /api/clusters/{id} membocorkan password cluster")
	}
	_, list := doJSON(t, "GET", ts.URL+"/api/clusters", nil)
	if s := jsonString(t, list); strings.Contains(s, rootPass) || strings.Contains(s, replPass) {
		t.Error("GET /api/clusters membocorkan password cluster")
	}
}

// TestBackupPassphraseNeverLeaks memastikan passphrase enkripsi backup tidak
// pernah dikirim ke browser (halaman Settings maupun API).
func TestBackupPassphraseNeverLeaks(t *testing.T) {
	ts, eng := newTestServer(t)

	const phrase = "passphrase-sangat-rahasia-42"
	code, out := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"backup": map[string]any{"encrypt": true, "passphrase": phrase},
	})
	if code != 200 {
		t.Fatalf("update settings: %d %v", code, out)
	}
	// Nilai tersimpan di engine (dipakai untuk enkripsi).
	if got := eng.Settings().Backup.Passphrase; got != phrase {
		t.Fatalf("passphrase tidak tersimpan: %q", got)
	}

	// API tidak boleh memuatnya.
	_, got := doJSON(t, "GET", ts.URL+"/api/settings", nil)
	if s := jsonString(t, got); strings.Contains(s, phrase) {
		t.Error("API membocorkan passphrase backup")
	}

	// Halaman Settings juga tidak.
	resp, err := http.Get(ts.URL + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), phrase) {
		t.Error("halaman settings membocorkan passphrase backup")
	}
}

// TestBackupPassphraseEmptyKeepsStored memastikan menyimpan settings tanpa
// passphrase tidak menghapus nilai yang sudah ada.
func TestBackupPassphraseEmptyKeepsStored(t *testing.T) {
	ts, eng := newTestServer(t)

	const phrase = "tetap-ada"
	doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"backup": map[string]any{"encrypt": true, "passphrase": phrase},
	})
	code, _ := doJSON(t, "PUT", ts.URL+"/api/settings", map[string]any{
		"backup": map[string]any{"encrypt": true, "passphrase": ""},
	})
	if code != 200 {
		t.Fatalf("update kedua: %d", code)
	}
	if got := eng.Settings().Backup.Passphrase; got != phrase {
		t.Fatalf("passphrase hilang: %q", got)
	}
}

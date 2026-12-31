package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// doAuth mengirim request dengan cookie sesi opsional.
func doAuth(t *testing.T, method, url, token string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = strings.NewReader(string(raw))
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// TestSetupRequiredWithoutUsers memastikan instalasi baru wajib membuat admin.
func TestSetupRequiredWithoutUsers(t *testing.T) {
	ts, _ := newTestServer(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(ts.URL + "/clusters")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/setup" {
		t.Fatalf("redirect setup: %d -> %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	code, _ := doAuth(t, "POST", ts.URL+"/api/auth/setup", "", map[string]any{"username": "admin", "password": "admin12345", "confirm_password": "admin12345"})
	if code != http.StatusCreated {
		t.Fatalf("setup admin: %d", code)
	}
	code, _ = doAuth(t, "POST", ts.URL+"/api/auth/setup", "", map[string]any{"username": "other", "password": "other12345", "confirm_password": "other12345"})
	if code != http.StatusConflict {
		t.Fatalf("setup kedua: %d", code)
	}
}

// TestLoginAndSessionFlow memastikan login membuat sesi dan sesi dipakai untuk
// mengakses API yang dilindungi.
func TestLoginAndSessionFlow(t *testing.T) {
	ts, eng := newTestServer(t)
	if err := eng.EnsureAdmin("admin", "admin12345"); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if !eng.AuthRequired() {
		t.Fatal("setelah ada akun, auth seharusnya wajib")
	}

	// Tanpa sesi -> 401.
	code, _ := doAuth(t, "GET", ts.URL+"/api/clusters", "", nil)
	if code != 401 {
		t.Fatalf("tanpa sesi seharusnya 401, dapat %d", code)
	}

	// Password salah -> 401.
	code, _ = doAuth(t, "POST", ts.URL+"/api/auth/login", "", map[string]any{
		"username": "admin", "password": "salah",
	})
	if code != 401 {
		t.Fatalf("password salah seharusnya 401, dapat %d", code)
	}

	// Login benar -> 200 + token.
	code, out := doAuth(t, "POST", ts.URL+"/api/auth/login", "", map[string]any{
		"username": "admin", "password": "admin12345",
	})
	if code != 200 {
		t.Fatalf("login: %d %v", code, out)
	}

	// Ambil token lewat sesi yang dibuat engine langsung.
	sess, err := eng.Login("admin", "admin12345")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	code, _ = doAuth(t, "GET", ts.URL+"/api/clusters", sess.Token, nil)
	if code != 200 {
		t.Fatalf("dengan sesi seharusnya 200, dapat %d", code)
	}

	// Logout -> sesi tidak berlaku.
	code, _ = doAuth(t, "POST", ts.URL+"/api/auth/logout", sess.Token, nil)
	if code != 200 {
		t.Fatalf("logout: %d", code)
	}
	code, _ = doAuth(t, "GET", ts.URL+"/api/clusters", sess.Token, nil)
	if code != 401 {
		t.Fatalf("sesi setelah logout seharusnya 401, dapat %d", code)
	}
}

// TestViewerCannotWrite memastikan peran viewer hanya boleh membaca.
func TestViewerCannotWrite(t *testing.T) {
	ts, eng := newTestServer(t)
	if err := eng.EnsureAdmin("admin", "admin12345"); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.CreateUser("lihat", "lihat12345", "viewer"); err != nil {
		t.Fatal(err)
	}
	sess, err := eng.Login("lihat", "lihat12345")
	if err != nil {
		t.Fatalf("login viewer: %v", err)
	}

	// GET boleh.
	code, _ := doAuth(t, "GET", ts.URL+"/api/clusters", sess.Token, nil)
	if code != 200 {
		t.Fatalf("viewer GET seharusnya 200, dapat %d", code)
	}
	// POST ditolak 403.
	code, _ = doAuth(t, "POST", ts.URL+"/api/clusters", sess.Token, map[string]any{
		"name": "x", "type": "replication", "topology": "async",
		"nodes": []map[string]any{{"name": "db-1"}},
	})
	if code != 403 {
		t.Fatalf("viewer POST seharusnya 403, dapat %d", code)
	}
	// Manajemen pengguna juga ditolak.
	code, _ = doAuth(t, "GET", ts.URL+"/api/users", sess.Token, nil)
	if code != 403 {
		t.Fatalf("viewer /api/users seharusnya 403, dapat %d", code)
	}
}

// TestAdminCanManageUsers memastikan admin dapat membuat dan menghapus pengguna.
func TestAdminCanManageUsers(t *testing.T) {
	ts, eng := newTestServer(t)
	if err := eng.EnsureAdmin("admin", "admin12345"); err != nil {
		t.Fatal(err)
	}
	sess, _ := eng.Login("admin", "admin12345")

	code, out := doAuth(t, "POST", ts.URL+"/api/users", sess.Token, map[string]any{
		"username": "operator", "password": "operator123", "role": "admin",
	})
	if code != 201 {
		t.Fatalf("buat user: %d %v", code, out)
	}
	code, got := doAuth(t, "GET", ts.URL+"/api/users", sess.Token, nil)
	if code != 200 {
		t.Fatalf("daftar user: %d", code)
	}
	users, _ := got["users"].([]any)
	if len(users) != 2 {
		t.Fatalf("jumlah user %d, ingin 2", len(users))
	}

	code, _ = doAuth(t, "DELETE", ts.URL+"/api/users/operator", sess.Token, nil)
	if code != 200 {
		t.Fatalf("hapus user: %d", code)
	}
}

// TestLoginPageRenders memastikan halaman login dapat diakses tanpa sesi.
func TestLoginPageRenders(t *testing.T) {
	ts, eng := newTestServer(t)
	_ = eng.EnsureAdmin("admin", "admin12345")

	resp, err := http.Get(ts.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("halaman login: %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "login-form") {
		t.Error("halaman login tidak memuat formulir")
	}
}

// TestProtectedPageRedirectsToLogin memastikan halaman dilindungi mengarah ke /login.
func TestProtectedPageRedirectsToLogin(t *testing.T) {
	ts, eng := newTestServer(t)
	_ = eng.EnsureAdmin("admin", "admin12345")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(ts.URL + "/clusters")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/login" {
		t.Fatalf("halaman dilindungi: %d -> %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

var _ = httptest.NewServer

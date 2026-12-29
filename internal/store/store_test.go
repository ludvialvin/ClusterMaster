package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/secret"
)

// sampleState membuat state dengan seluruh jenis kredensial terisi.
func sampleState() *model.State {
	return &model.State{
		SchemaVersion: 1,
		Settings: model.Settings{
			SSH: model.SSHConfig{User: "admin", Port: 22, Password: "ssh-settings-pass"},
		},
		Clusters: []*model.Cluster{{
			ID:   "cl-1",
			Name: "demo",
			SSH:  model.SSHConfig{User: "ops", Port: 22, Password: "ssh-cluster-pass"},
			Config: model.ClusterConfig{
				ReplUser:     "repl",
				ReplPassword: "repl-pass",
				RootPassword: "root-pass",
			},
		}},
		Targets: []*model.BackupTarget{{
			ID:        "bt-1",
			Name:      "s3-target",
			Type:      model.BackupTargetS3,
			SecretKey: "s3-secret",
			Password:  "sftp-pass",
		}},
	}
}

// TestSaveEncryptsCredentialsOnDisk memastikan kredensial tidak tersimpan dalam
// bentuk polos di file state.
func TestSaveEncryptsCredentialsOnDisk(t *testing.T) {
	key, _ := secret.FromString("kunci-uji")
	path := filepath.Join(t.TempDir(), "state.json")
	s := OpenWithKey(path, key)

	st := sampleState()
	if err := s.Save(st); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, secretVal := range []string{"ssh-settings-pass", "ssh-cluster-pass", "repl-pass", "root-pass", "s3-secret", "sftp-pass"} {
		if strings.Contains(body, secretVal) {
			t.Errorf("kredensial %q tersimpan polos di file state", secretVal)
		}
	}
	// Field non-rahasia tetap terbaca.
	if !strings.Contains(body, `"repl"`) {
		t.Error("data non-rahasia seharusnya tetap tersimpan apa adanya")
	}
	if !strings.Contains(body, `enc:v1:`) {
		t.Error("tidak ada penanda nilai terenkripsi di file state")
	}
}

// TestSaveDoesNotMutateMemoryState memastikan enkripsi bekerja pada salinan:
// state di memori harus tetap berisi nilai polos agar engine dapat memakainya.
func TestSaveDoesNotMutateMemoryState(t *testing.T) {
	key, _ := secret.FromString("kunci-uji")
	path := filepath.Join(t.TempDir(), "state.json")
	s := OpenWithKey(path, key)

	st := sampleState()
	if err := s.Save(st); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if st.Clusters[0].Config.RootPassword != "root-pass" {
		t.Errorf("state di memori berubah: %q", st.Clusters[0].Config.RootPassword)
	}
	if st.Targets[0].SecretKey != "s3-secret" {
		t.Errorf("target di memori berubah: %q", st.Targets[0].SecretKey)
	}
	if st.Settings.SSH.Password != "ssh-settings-pass" {
		t.Errorf("settings di memori berubah: %q", st.Settings.SSH.Password)
	}
	if secret.IsEncrypted(st.Clusters[0].Config.ReplPassword) {
		t.Error("nilai di memori masih terenkripsi")
	}
}

// TestLoadDecryptsCredentials memastikan putaran simpan→muat mengembalikan
// nilai polos yang sama.
func TestLoadDecryptsCredentials(t *testing.T) {
	key, _ := secret.FromString("kunci-uji")
	path := filepath.Join(t.TempDir(), "state.json")
	s := OpenWithKey(path, key)

	if err := s.Save(sampleState()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"settings ssh", got.Settings.SSH.Password, "ssh-settings-pass"},
		{"cluster ssh", got.Clusters[0].SSH.Password, "ssh-cluster-pass"},
		{"repl", got.Clusters[0].Config.ReplPassword, "repl-pass"},
		{"root", got.Clusters[0].Config.RootPassword, "root-pass"},
		{"s3", got.Targets[0].SecretKey, "s3-secret"},
		{"sftp", got.Targets[0].Password, "sftp-pass"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: dapat %q, ingin %q", c.name, c.got, c.want)
		}
	}
}

// TestLoadLegacyPlaintext memastikan file state lama (belum terenkripsi) tetap
// dapat dibaca dan kredensialnya dipakai apa adanya.
func TestLoadLegacyPlaintext(t *testing.T) {
	key, _ := secret.FromString("kunci-uji")
	path := filepath.Join(t.TempDir(), "state.json")

	legacy := sampleState()
	raw, _ := json.MarshalIndent(legacy, "", "  ")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	s := OpenWithKey(path, key)
	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Clusters[0].Config.RootPassword != "root-pass" {
		t.Errorf("kredensial lama berubah: %q", got.Clusters[0].Config.RootPassword)
	}
	if got.Targets[0].SecretKey != "s3-secret" {
		t.Errorf("secret lama berubah: %q", got.Targets[0].SecretKey)
	}
}

// TestSaveWithWrongKeyFailsOnLoad memastikan file terenkripsi tidak bisa dibaca
// dengan kunci berbeda (dan tidak diam-diam mengembalikan teks sampah).
func TestSaveWithWrongKeyFailsOnLoad(t *testing.T) {
	good, _ := secret.FromString("kunci-benar")
	bad, _ := secret.FromString("kunci-salah")
	path := filepath.Join(t.TempDir(), "state.json")

	if err := OpenWithKey(path, good).Save(sampleState()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := OpenWithKey(path, bad).Load(); err == nil {
		t.Fatal("Load dengan kunci salah seharusnya gagal")
	}
}

// TestNoKeyStoresPlaintext memastikan mode tanpa kunci tetap berfungsi
// (kompatibel) sehingga instance lama tidak berhenti.
func TestNoKeyStoresPlaintext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := Open(path)

	if err := s.Save(sampleState()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "root-pass") {
		t.Fatal("tanpa kunci, kredensial seharusnya tersimpan polos")
	}
	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Clusters[0].Config.RootPassword != "root-pass" {
		t.Errorf("dapat %q", got.Clusters[0].Config.RootPassword)
	}
}

// TestSaveIsAtomicAndModeRestricted memastikan file state berizin 0600.
func TestStateFilePermissions(t *testing.T) {
	key, _ := secret.FromString("kunci-uji")
	path := filepath.Join(t.TempDir(), "state.json")
	if err := OpenWithKey(path, key).Save(sampleState()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("izin file %o, ingin 600", perm)
	}
}

package engine

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// gpgAvailable melaporkan apakah gpg tersedia untuk tes enkripsi.
func gpgAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg tidak tersedia di lingkungan tes")
	}
}

// TestGPGEncryptDecryptRoundTrip memastikan enkripsi lalu dekripsi menghasilkan
// isi yang sama persis.
func TestGPGEncryptDecryptRoundTrip(t *testing.T) {
	gpgAvailable(t)
	dir := t.TempDir()
	src := dir + "/dump.sql"
	content := "CREATE TABLE t (id INT);\nINSERT INTO t VALUES (1);\n"
	if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	enc, size, err := gpgEncrypt(src, "passphrase-uji-123")
	if err != nil {
		t.Fatalf("gpgEncrypt: %v", err)
	}
	defer os.Remove(enc)
	if size == 0 {
		t.Error("ukuran file terenkripsi 0")
	}
	// File terenkripsi tidak boleh memuat teks asli.
	raw, _ := os.ReadFile(enc)
	if strings.Contains(string(raw), "CREATE TABLE") {
		t.Error("file terenkripsi memuat teks polos")
	}

	dec, err := gpgDecrypt(enc, "passphrase-uji-123")
	if err != nil {
		t.Fatalf("gpgDecrypt: %v", err)
	}
	defer os.Remove(dec)
	got, _ := os.ReadFile(dec)
	if string(got) != content {
		t.Fatalf("isi hasil dekripsi berbeda: %q", string(got))
	}
}

// TestGPGDecryptWrongPassphrase memastikan passphrase salah gagal.
func TestGPGDecryptWrongPassphrase(t *testing.T) {
	gpgAvailable(t)
	dir := t.TempDir()
	src := dir + "/dump.sql"
	os.WriteFile(src, []byte("data"), 0o600)

	enc, _, err := gpgEncrypt(src, "benar")
	if err != nil {
		t.Fatalf("gpgEncrypt: %v", err)
	}
	defer os.Remove(enc)

	if _, err := gpgDecrypt(enc, "salah"); err == nil {
		t.Fatal("dekripsi dengan passphrase salah seharusnya gagal")
	}
}

// TestGPGEncryptMissingPassphrase memastikan passphrase kosong ditolak.
func TestGPGEncryptMissingPassphrase(t *testing.T) {
	gpgAvailable(t)
	dir := t.TempDir()
	src := dir + "/dump.sql"
	os.WriteFile(src, []byte("data"), 0o600)

	if _, _, err := gpgEncrypt(src, ""); err == nil {
		t.Fatal("passphrase kosong seharusnya ditolak")
	}
}

// TestDecryptBackupIfNeeded memastikan file non-.gpg dikembalikan apa adanya.
func TestDecryptBackupIfNeeded(t *testing.T) {
	e := newTestEngine(t)
	path := "/tmp/not-encrypted.sql"
	if got, err := e.decryptBackupIfNeeded(path); err != nil || got != path {
		t.Fatalf("file non-gpg: %q %v", got, err)
	}
}

package hostkey

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// genKey membuat pasangan kunci ed25519 untuk pengujian.
func genKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer.PublicKey()
}

// writeKnownHosts menulis satu entri known_hosts untuk host tertentu.
func writeKnownHosts(t *testing.T, host string, pub ssh.PublicKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	line := host + " " + string(ssh.MarshalAuthorizedKey(pub))
	// MarshalAuthorizedKey sudah diakhiri newline
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestKnownHostsAcceptsMatchingKey(t *testing.T) {
	pub := genKey(t)
	path := writeKnownHosts(t, "[db.example]:2222", pub)

	cb, err := parseSpec("known_hosts=" + path)
	if err != nil {
		t.Fatalf("parseSpec: %v", err)
	}
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 2222}
	if err := cb("db.example:2222", addr, pub); err != nil {
		t.Fatalf("kunci cocok seharusnya diterima: %v", err)
	}
}

func TestKnownHostsRejectsMismatch(t *testing.T) {
	trusted := genKey(t)
	other := genKey(t)
	path := writeKnownHosts(t, "[db.example]:2222", trusted)

	cb, _ := parseSpec("known_hosts=" + path)
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 2222}
	if err := cb("db.example:2222", addr, other); err == nil {
		t.Fatal("kunci berbeda seharusnya ditolak")
	}
}

func TestFingerprintAcceptsMatch(t *testing.T) {
	pub := genKey(t)
	fp := Fingerprint(pub)

	cb, err := parseSpec("fingerprint=" + fp)
	if err != nil {
		t.Fatalf("parseSpec: %v", err)
	}
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 22}
	if err := cb("db.example:22", addr, pub); err != nil {
		t.Fatalf("fingerprint cocok seharusnya diterima: %v", err)
	}
}

func TestFingerprintRejectsMismatch(t *testing.T) {
	pub := genKey(t)
	other := genKey(t)

	cb, _ := parseSpec("fingerprint=" + Fingerprint(pub))
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 22}
	if err := cb("db.example:22", addr, other); err == nil {
		t.Fatal("fingerprint berbeda seharusnya ditolak")
	}
}

func TestInsecureSpec(t *testing.T) {
	cb, err := parseSpec("insecure")
	if err != nil {
		t.Fatalf("parseSpec: %v", err)
	}
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 22}
	if err := cb("any.example:22", addr, genKey(t)); err != nil {
		t.Fatalf("mode insecure seharusnya menerima semua: %v", err)
	}
}

func TestUnsupportedSpecFails(t *testing.T) {
	if _, err := parseSpec("ngawur"); err == nil {
		t.Fatal("nilai tak dikenal seharusnya error")
	}
	if _, err := parseSpec("known_hosts="); err == nil {
		t.Fatal("path kosong seharusnya error")
	}
	if _, err := parseSpec("fingerprint="); err == nil {
		t.Fatal("fingerprint kosong seharusnya error")
	}
}

func TestFingerprintFormat(t *testing.T) {
	fp := Fingerprint(genKey(t))
	if !strings.HasPrefix(fp, "SHA256:") {
		t.Errorf("format fingerprint=%q", fp)
	}
	// harus sama seperti ssh-keygen: base64 tanpa padding
	if strings.Contains(fp, "=") {
		t.Errorf("fingerprint seharusnya tanpa padding: %q", fp)
	}
}

func TestKnownHostsMissingFile(t *testing.T) {
	if _, err := parseSpec("known_hosts=/tidak/ada/file"); err == nil {
		t.Fatal("file known_hosts yang tidak ada seharusnya error")
	}
}

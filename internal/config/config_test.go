package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadYAML(t *testing.T) {
	path := writeFile(t, "cm.yaml", `
addr: ":9090"
state: "/var/lib/cm/state.json"
tls_cert: "/etc/cm/cert.pem"
tls_key: "/etc/cm/key.pem"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":9090" || cfg.State != "/var/lib/cm/state.json" {
		t.Errorf("addr=%q state=%q", cfg.Addr, cfg.State)
	}
	if cfg.TLSCert != "/etc/cm/cert.pem" || cfg.TLSKey != "/etc/cm/key.pem" {
		t.Errorf("tls=%q %q", cfg.TLSCert, cfg.TLSKey)
	}
}

func TestLoadJSON(t *testing.T) {
	path := writeFile(t, "cm.json", `{"addr":":7070","state":"data/s.json"}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":7070" || cfg.State != "data/s.json" {
		t.Errorf("addr=%q state=%q", cfg.Addr, cfg.State)
	}
}

func TestLoadEmptyPath(t *testing.T) {
	if _, err := Load(""); err != nil {
		t.Fatalf("path kosong seharusnya tidak error: %v", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("/tidak/ada/config.yaml"); err == nil {
		t.Fatal("berkas yang tidak ada seharusnya error")
	}
}

func TestLoadEmptyFile(t *testing.T) {
	path := writeFile(t, "empty.yaml", "   \n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("berkas kosong seharusnya tidak error: %v", err)
	}
	if cfg.Addr != "" || cfg.State != "" {
		t.Errorf("berkas kosong menghasilkan %+v", cfg)
	}
}

func TestLoadInvalidYAML(t *testing.T) {
	path := writeFile(t, "bad.yaml", "addr: [unclosed\n")
	if _, err := Load(path); err == nil {
		t.Fatal("YAML tidak valid seharusnya error")
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	path := writeFile(t, "bad.json", `{"addr":`)
	if _, err := Load(path); err == nil {
		t.Fatal("JSON tidak valid seharusnya error")
	}
}

func TestLoadUnknownKeysIgnored(t *testing.T) {
	path := writeFile(t, "extra.yaml", "addr: \":1234\"\nunknown_key: whatever\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("kunci tak dikenal seharusnya diabaikan: %v", err)
	}
	if cfg.Addr != ":1234" {
		t.Errorf("addr=%q", cfg.Addr)
	}
}

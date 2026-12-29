// Pembacaan konfigurasi dari berkas (YAML atau JSON) selain flag & environment.
//
// Urutan prioritas: flag > environment > file > nilai bawaan.
// Hanya kunci yang dikenal yang dipakai; kunci lain diabaikan agar berkas
// tetap kompatibel maju.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// File adalah isi berkas konfigurasi ClusterMaster.
type File struct {
	Addr       string `yaml:"addr" json:"addr"`
	State      string `yaml:"state" json:"state"`
	TLSCert    string `yaml:"tls_cert" json:"tls_cert"`
	TLSKey     string `yaml:"tls_key" json:"tls_key"`
	SecretKey  string `yaml:"secret_key" json:"secret_key"`
	SSHHostKey string `yaml:"ssh_host_key" json:"ssh_host_key"`
}

// Load membaca berkas konfigurasi. Format ditentukan dari ekstensi:
// .json dibaca sebagai JSON, selain itu dibaca sebagai YAML.
// Berkas kosong menghasilkan File kosong tanpa error.
func Load(path string) (File, error) {
	var out File
	path = strings.TrimSpace(path)
	if path == "" {
		return out, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, fmt.Errorf("membaca konfigurasi %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return out, nil
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(raw, &out); err != nil {
			return out, fmt.Errorf("konfigurasi JSON %s tidak valid: %w", path, err)
		}
		return out, nil
	}
	if err := yaml.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("konfigurasi YAML %s tidak valid: %w", path, err)
	}
	return out, nil
}

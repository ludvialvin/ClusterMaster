// Package hostkey menyediakan verifikasi host key SSH.
//
// Tiga mode didukung, dipilih lewat environment CLUSTERMASTER_SSH_HOST_KEY:
//
//	known_hosts=/path/ke/known_hosts   verifikasi terhadap file known_hosts
//	fingerprint=SHA256:xxxxx           verifikasi terhadap satu fingerprint
//	insecure                            tanpa verifikasi (HANYA untuk lab)
//
// Bila environment tidak diisi, pakai file known_hosts bawaan di
// ~/.ssh/known_hosts. Bila file itu juga tidak ada, mode insecure dipakai
// sebagai cadangan dan peringatan dicatat sekali.
package hostkey

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// EnvHostKey adalah nama environment variable untuk memilih mode verifikasi.
const EnvHostKey = "CLUSTERMASTER_SSH_HOST_KEY"

// Callback mengembalikan fungsi HostKeyCallback sesuai konfigurasi environment.
// Nilai callback ini aman dipakai berulang kali.
func Callback() ssh.HostKeyCallback {
	cb, _ := CallbackErr()
	return cb
}

// CallbackErr seperti Callback, tetapi mengembalikan error bila konfigurasi
// verifikasi tidak valid sehingga pemanggil dapat melaporkannya.
func CallbackErr() (ssh.HostKeyCallback, error) {
	spec := strings.TrimSpace(os.Getenv(EnvHostKey))
	if spec == "" {
		// Coba known_hosts bawaan pengguna.
		if home, err := os.UserHomeDir(); err == nil {
			p := filepath.Join(home, ".ssh", "known_hosts")
			if _, err := os.Stat(p); err == nil {
				spec = "known_hosts=" + p
			}
		}
	}
	if spec == "" {
		warnInsecure()
		return ssh.InsecureIgnoreHostKey(), nil
	}
	return parseSpec(spec)
}

// parseSpec membangun callback dari string konfigurasi.
func parseSpec(spec string) (ssh.HostKeyCallback, error) {
	lower := strings.ToLower(spec)
	switch {
	case lower == "insecure":
		warnInsecure()
		return ssh.InsecureIgnoreHostKey(), nil

	case strings.HasPrefix(lower, "known_hosts="):
		path := strings.TrimSpace(spec[len("known_hosts="):])
		if path == "" {
			return nil, errors.New("known_hosts path is empty")
		}
		cb, err := knownhosts.New(path)
		if err != nil {
			return nil, fmt.Errorf("known_hosts %s: %w", path, err)
		}
		return cb, nil

	case strings.HasPrefix(lower, "fingerprint="):
		want := strings.TrimSpace(spec[len("fingerprint="):])
		if want == "" {
			return nil, errors.New("fingerprint is empty")
		}
		return fingerprintCallback(want), nil

	default:
		return nil, fmt.Errorf("unsupported %s value %q (use known_hosts=…, fingerprint=…, or insecure)", EnvHostKey, spec)
	}
}

// fingerprintCallback memverifikasi host key terhadap satu fingerprint.
// Format yang diterima: "SHA256:<base64>" atau base64 polos.
func fingerprintCallback(want string) ssh.HostKeyCallback {
	norm := strings.TrimPrefix(want, "SHA256:")
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		got := sha256.Sum256(key.Marshal())
		gotFP := base64.RawStdEncoding.EncodeToString(got[:])
		if gotFP != norm {
			return fmt.Errorf("host key fingerprint mismatch for %s: got SHA256:%s, want SHA256:%s",
				hostname, gotFP, norm)
		}
		return nil
	}
}

// Fingerprint menghitung fingerprint SHA256 sebuah public key dengan format
// yang sama seperti ssh-keygen -lf.
func Fingerprint(key ssh.PublicKey) string {
	sum := sha256.Sum256(key.Marshal())
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

var warnOnce sync.Once

func warnInsecure() {
	warnOnce.Do(func() {
		log.Printf("peringatan: verifikasi host key SSH dimatikan (host key tidak diperiksa). "+
			"Set %s=known_hosts=<path> atau fingerprint=SHA256:<hash> untuk produksi", EnvHostKey)
	})
}

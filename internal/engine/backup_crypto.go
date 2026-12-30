// Enkripsi backup memakai GPG simetris (AES256).
//
// Passphrase diambil dari settings.Backup.Passphrase (atau environment
// CLUSTERMASTER_BACKUP_PASSPHRASE bila settings kosong). Enkripsi dilakukan
// setelah kompresi; file hasil berakhiran .gpg.

package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// backupPassphrase mengembalikan passphrase enkripsi backup.
func (e *Engine) backupPassphrase() string {
	if p := strings.TrimSpace(e.Settings().Backup.Passphrase); p != "" {
		return p
	}
	return strings.TrimSpace(os.Getenv("CLUSTERMASTER_BACKUP_PASSPHRASE"))
}

// gpgEncrypt mengenkripsi file dengan GPG simetris AES256 memakai passphrase
// dari file sementara (fd) agar passphrase tidak muncul di daftar proses.
// Mengembalikan path file .gpg sementara dan ukurannya.
func gpgEncrypt(srcPath, passphrase string) (string, int64, error) {
	if passphrase == "" {
		return "", 0, errors.New(msg("err.backup_passphrase_missing"))
	}
	if _, err := exec.LookPath("gpg"); err != nil {
		return "", 0, errors.New(msg("err.gpg_not_found"))
	}
	out, err := os.CreateTemp("", "cm-backup-*.sql.gpg")
	if err != nil {
		return "", 0, err
	}
	outName := out.Name()
	out.Close()

	// Passphrase lewat file sementara, lalu dihapus.
	pf, err := os.CreateTemp("", "cm-pass-*")
	if err != nil {
		os.Remove(outName)
		return "", 0, err
	}
	pfName := pf.Name()
	defer os.Remove(pfName)
	if _, err := pf.WriteString(passphrase); err != nil {
		pf.Close()
		os.Remove(outName)
		return "", 0, err
	}
	pf.Close()

	args := []string{
		"--batch", "--yes", "--quiet",
		"--pinentry-mode", "loopback",
		"--passphrase-file", pfName,
		"--symmetric", "--cipher-algo", "AES256",
		"--output", outName,
		srcPath,
	}
	cmd := exec.Command("gpg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(outName)
		return "", 0, fmt.Errorf("gpg encrypt: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	fi, err := os.Stat(outName)
	if err != nil {
		os.Remove(outName)
		return "", 0, err
	}
	return outName, fi.Size(), nil
}

// gpgDecrypt mendekripsi file .gpg ke file sementara dan mengembalikan path-nya.
func gpgDecrypt(srcPath, passphrase string) (string, error) {
	if passphrase == "" {
		return "", errors.New(msg("err.backup_passphrase_missing"))
	}
	if _, err := exec.LookPath("gpg"); err != nil {
		return "", errors.New(msg("err.gpg_not_found"))
	}
	out, err := os.CreateTemp("", "cm-restore-*.sql")
	if err != nil {
		return "", err
	}
	outName := out.Name()
	out.Close()

	pf, err := os.CreateTemp("", "cm-pass-*")
	if err != nil {
		os.Remove(outName)
		return "", err
	}
	pfName := pf.Name()
	defer os.Remove(pfName)
	if _, err := pf.WriteString(passphrase); err != nil {
		pf.Close()
		os.Remove(outName)
		return "", err
	}
	pf.Close()

	args := []string{
		"--batch", "--yes", "--quiet",
		"--pinentry-mode", "loopback",
		"--passphrase-file", pfName,
		"--output", outName,
		"--decrypt", srcPath,
	}
	cmd := exec.Command("gpg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(outName)
		return "", fmt.Errorf("gpg decrypt: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return outName, nil
}

// decryptBackupIfNeeded mendekripsi file backup bila berekstensi .gpg.
func (e *Engine) decryptBackupIfNeeded(path string) (string, error) {
	if !strings.HasSuffix(path, ".gpg") {
		return path, nil
	}
	return gpgDecrypt(path, e.backupPassphrase())
}

// BackupEncryptionEnabled melaporkan apakah enkripsi backup diaktifkan di
// settings dan passphrase tersedia.
func (e *Engine) BackupEncryptionEnabled() bool {
	st := e.Settings().Backup
	return st.Encrypt && e.backupPassphrase() != ""
}

var _ = model.Backup{}

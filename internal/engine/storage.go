package engine

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// Storage adalah abstraksi tujuan penyimpanan backup.
type Storage interface {
	// Put menyalin file lokal ke tujuan dan mengembalikan lokasi yang bisa dibaca manusia.
	Put(ctx interface{ Done() <-chan struct{} }, localPath, remoteName string, log LogFn) (string, error)
}

// uploadBackup menyalin dump ke target sesuai tipenya.
// Untuk local & NFS cukup menyalin file; S3 & SFTP memakai implementasi masing-masing.
func uploadBackup(t *model.BackupTarget, localPath, fileName string, log LogFn) (string, error) {
	switch t.Type {
	case model.BackupTargetLocal, model.BackupTargetNFS:
		dir := strings.TrimSpace(t.Path)
		if dir == "" {
			return "", errors.New(msg("err.target_path_empty"))
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return "", wrapErr("err.target_mkdir", err)
		}
		dst := filepath.Join(dir, fileName)
		if err := copyFile(localPath, dst); err != nil {
			return "", wrapErr("err.backup_copy", dir, err)
		}
		log("ok", msg("log.backup.saved_at"), dst)
		return dst, nil
	case model.BackupTargetS3:
		return s3Upload(t, localPath, fileName, log)
	case model.BackupTargetSFTP:
		return sftpUpload(t, localPath, fileName, log)
	}
	return "", errors.New(msg("err.target_type_unsupported", t.Type))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// restoreFromTarget menyiapkan file lokal dari target untuk proses restore.
// Untuk target S3 dan SFTP, file diunduh ke berkas sementara yang harus
// dihapus pemanggil setelah restore selesai.
func restoreFromTarget(t *model.BackupTarget, location string, log LogFn) (string, error) {
	switch t.Type {
	case model.BackupTargetLocal, model.BackupTargetNFS:
		if _, err := os.Stat(location); err != nil {
			return "", wrapErr("err.backup_file_missing", location, err)
		}
		return location, nil
	case model.BackupTargetS3:
		return s3Download(t, location, log)
	case model.BackupTargetSFTP:
		return sftpDownload(t, location, log)
	default:
		return "", errors.New(msg("err.restore_target_unsupported", model.TargetLabel(i18n.Default, t.Type)))
	}
}

// gzipFile mengompresi file sumber menjadi file .gz sementara dan mengembalikan path & ukuran.
func gzipFile(src string) (string, int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", 0, err
	}
	defer in.Close()
	out, err := os.CreateTemp("", "cm-backup-*.sql.gz")
	if err != nil {
		return "", 0, err
	}
	defer out.Close()
	zw := gzip.NewWriter(out)
	if _, err := io.Copy(zw, in); err != nil {
		return "", 0, err
	}
	if err := zw.Close(); err != nil {
		return "", 0, err
	}
	if err := out.Sync(); err != nil {
		return "", 0, err
	}
	fi, err := out.Stat()
	if err != nil {
		return "", 0, err
	}
	return out.Name(), fi.Size(), nil
}

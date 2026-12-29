package engine

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestParseS3Location memastikan lokasi s3:// dan endpoint kustom dipecah
// menjadi bucket dan key yang benar.
func TestParseS3Location(t *testing.T) {
	target := &model.BackupTarget{Type: model.BackupTargetS3, Bucket: "mybucket", Endpoint: "http://localhost:9000"}

	got := parseS3Location(target, "s3://mybucket/backups/db.sql.gz")
	if got.bucket != "mybucket" || got.key != "backups/db.sql.gz" {
		t.Fatalf("s3://: %+v", got)
	}

	got = parseS3Location(target, "http://localhost:9000/mybucket/path/to/file.gz")
	if got.bucket != "mybucket" || got.key != "path/to/file.gz" {
		t.Fatalf("endpoint: %+v", got)
	}
}

// TestS3DownloadSuccess memastikan objek diunduh ke file sementara dan
// isinya sama persis.
func TestS3DownloadSuccess(t *testing.T) {
	const payload = "SELECT 1;\n-- restored payload\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("metode %s, ingin GET", r.Method)
		}
		if r.Header.Get("Authorization") == "" {
			t.Error("header Authorization kosong")
		}
		if r.URL.Path != "/mybucket/backups/db.sql.gz" {
			t.Errorf("path %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()

	target := &model.BackupTarget{
		Type: model.BackupTargetS3, Bucket: "mybucket",
		AccessKey: "AKIA", SecretKey: "SECRET", Endpoint: srv.URL,
	}
	path, err := s3Download(target, "s3://mybucket/backups/db.sql.gz", func(string, string, ...any) {})
	if err != nil {
		t.Fatalf("s3Download: %v", err)
	}
	defer os.Remove(path)

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("isi tidak sama: %q", string(got))
	}
}

// TestS3DownloadFailsOnErrorStatus memastikan status error dari S3 menghasilkan error.
func TestS3DownloadFailsOnErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "NoSuchKey")
	}))
	defer srv.Close()

	target := &model.BackupTarget{
		Type: model.BackupTargetS3, Bucket: "mybucket",
		AccessKey: "AKIA", SecretKey: "SECRET", Endpoint: srv.URL,
	}
	if _, err := s3Download(target, "s3://mybucket/missing.sql.gz", nil); err == nil {
		t.Fatal("status 404 seharusnya menghasilkan error")
	}
}

// TestS3DownloadMissingConfig memastikan bucket/kunci kosong ditolak.
func TestS3DownloadMissingConfig(t *testing.T) {
	target := &model.BackupTarget{Type: model.BackupTargetS3, AccessKey: "A", SecretKey: "B"}
	if _, err := s3Download(target, "s3:///x", nil); err == nil {
		t.Fatal("bucket kosong seharusnya ditolak")
	}
}

// TestSFTPFilename memastikan path remote diambil dari format user@host:/path.
func TestSFTPFilename(t *testing.T) {
	cases := map[string]string{
		"ubuntu@10.0.0.5:/backup/db.sql.gz": "/backup/db.sql.gz",
		"user@host:/a/b/c":                  "/a/b/c",
		"/plain/path":                       "",
	}
	for in, want := range cases {
		if got := sftpFilename(in); got != want {
			t.Errorf("sftpFilename(%q)=%q, ingin %q", in, got, want)
		}
	}
}

// TestRestoreFromTargetLocal memastikan target local/NFS tetap mengembalikan
// path apa adanya (tidak didaftar sebagai unduhan sementara).
func TestRestoreFromTargetLocal(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(dir, "dump-*.sql")
	if err != nil {
		t.Fatal(err)
	}
	name := f.Name()
	f.WriteString("dump")
	f.Close()

	target := &model.BackupTarget{Type: model.BackupTargetLocal}
	got, err := restoreFromTarget(target, name, nil)
	if err != nil {
		t.Fatalf("restoreFromTarget: %v", err)
	}
	if got != name {
		t.Errorf("path %q, ingin %q", got, name)
	}
}

// TestRestoreFromTargetUnsupportedType memastikan tipe lain ditolak.
func TestRestoreFromTargetUnsupportedType(t *testing.T) {
	target := &model.BackupTarget{Type: "ngawur"}
	if _, err := restoreFromTarget(target, "/x", nil); err == nil {
		t.Fatal("tipe target tidak dikenal seharusnya error")
	}
}

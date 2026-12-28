package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// write membuat berkas beserta direktori induknya.
func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSnapshotFiltersFiles memastikan hanya berkas yang relevan yang dipantau:
// direktori yang diabaikan, berkas di dalamnya, serta berkas dengan ekstensi lain
// tidak boleh muncul di snapshot.
func TestSnapshotFiltersFiles(t *testing.T) {
	root := t.TempDir()
	w := &watcher{}

	write(t, filepath.Join(root, "main.go"), "package main")
	write(t, filepath.Join(root, "internal", "ui", "templates", "layout.html"), "<html>")
	write(t, filepath.Join(root, "internal", "ui", "assets", "app.css"), "body{}")
	write(t, filepath.Join(root, "internal", "ui", "assets", "app.js"), "// js")
	write(t, filepath.Join(root, "internal", "ui", "assets", "logo.svg"), "<svg/>")

	// Harus diabaikan.
	write(t, filepath.Join(root, "node_modules", "x", "index.js"), "// js")
	write(t, filepath.Join(root, ".git", "hooks", "pre-commit.go"), "package x")
	write(t, filepath.Join(root, "data", "state.json"), "{}")
	write(t, filepath.Join(root, "README.md"), "# doc")
	write(t, filepath.Join(root, "cluster-master"), "binary")

	got := w.snapshot(root)

	want := []string{
		filepath.Join(root, "main.go"),
		filepath.Join(root, "internal", "ui", "assets", "app.css"),
		filepath.Join(root, "internal", "ui", "assets", "app.js"),
		filepath.Join(root, "internal", "ui", "assets", "logo.svg"),
		filepath.Join(root, "internal", "ui", "templates", "layout.html"),
	}
	if len(got) != len(want) {
		t.Fatalf("snapshot memuat %d berkas, ingin %d: %v", len(got), len(want), got)
	}
	for _, p := range want {
		if _, ok := got[p]; !ok {
			t.Errorf("berkas %q tidak masuk snapshot", p)
		}
	}
}

// TestSnapshotDetectsChanges memastikan perubahan isi dan penambahan berkas
// terdeteksi, karena itulah pemicu build ulang.
func TestSnapshotDetectsChanges(t *testing.T) {
	root := t.TempDir()
	w := &watcher{}
	file := filepath.Join(root, "main.go")
	write(t, file, "package main")

	before := w.snapshot(root)
	if differs(before, w.snapshot(root)) {
		t.Fatal("snapshot tanpa perubahan seharusnya sama")
	}

	// Ubah isi berkas. mtime bisa saja sama pada filesystem beresolusi kasar,
	// jadi ukuran juga diubah agar perbedaannya pasti terdeteksi.
	write(t, file, "package main // diubah agar ukurannya berbeda")
	after := w.snapshot(root)
	if !differs(before, after) {
		t.Fatal("perubahan isi berkas tidak terdeteksi")
	}
	if differs(after, w.snapshot(root)) {
		t.Fatal("snapshot kedua seharusnya stabil")
	}

	// Berkas baru.
	write(t, filepath.Join(root, "extra.go"), "package main")
	if !differs(after, w.snapshot(root)) {
		t.Fatal("berkas baru tidak terdeteksi")
	}
}

// TestSnapshotDetectsDeletion memastikan penghapusan berkas juga memicu build.
func TestSnapshotDetectsDeletion(t *testing.T) {
	root := t.TempDir()
	w := &watcher{}
	file := filepath.Join(root, "gone.go")
	write(t, file, "package main")

	before := w.snapshot(root)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if !differs(before, w.snapshot(root)) {
		t.Fatal("penghapusan berkas tidak terdeteksi")
	}
}

// TestDiffers pada dasarnya membandingkan peta snapshot.
func TestDiffers(t *testing.T) {
	a := map[string]string{"x.go": "1:10", "y.go": "2:20"}
	b := map[string]string{"x.go": "1:10", "y.go": "2:20"}
	if differs(a, b) {
		t.Error("peta identik seharusnya tidak berbeda")
	}
	if !differs(a, map[string]string{"x.go": "1:10"}) {
		t.Error("jumlah kunci berbeda seharusnya terdeteksi")
	}
	if !differs(a, map[string]string{"x.go": "1:99", "y.go": "2:20"}) {
		t.Error("nilai berbeda seharusnya terdeteksi")
	}
	if differs(map[string]string{}, map[string]string{}) {
		t.Error("dua peta kosong seharusnya sama")
	}
}

// TestExtensionWhitelist memastikan ekstensi yang memicu rebuild sesuai dengan
// berkas yang benar-benar di-embed ke biner.
func TestExtensionWhitelist(t *testing.T) {
	for _, ext := range []string{".go", ".html", ".css", ".js", ".svg"} {
		if !extWatched[ext] {
			t.Errorf("ekstensi %q seharusnya dipantau", ext)
		}
	}
	for _, ext := range []string{".md", ".json", ".png", ".sum", ""} {
		if extWatched[ext] {
			t.Errorf("ekstensi %q seharusnya tidak dipantau", ext)
		}
	}
}

// TestIgnoredDirs memastikan direktori berat tetap dilewati agar polling murah.
func TestIgnoredDirs(t *testing.T) {
	for _, d := range []string{"node_modules", ".git", "data"} {
		if !dirIgnored[d] {
			t.Errorf("direktori %q seharusnya diabaikan", d)
		}
	}
}

// TestSnapshotNeedsTouch memastikan snapshot memakai mtime sehingga perubahan
// yang hanya menyentuh waktu juga terdeteksi (mis. checkout ulang berkas).
func TestSnapshotNeedsTouch(t *testing.T) {
	root := t.TempDir()
	w := &watcher{}
	file := filepath.Join(root, "touch.go")
	write(t, file, "package main")

	before := w.snapshot(root)

	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(file, future, future); err != nil {
		t.Skipf("tidak dapat mengubah mtime: %v", err)
	}
	if !differs(before, w.snapshot(root)) {
		t.Fatal("perubahan mtime tidak terdeteksi")
	}
}

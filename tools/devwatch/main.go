// Command devwatch menjalankan server ClusterMaster dalam mode watch: setiap
// perubahan pada kode Go, template HTML, CSS, atau JS memicu build ulang dan
// restart otomatis, sehingga siklus pengembangan tidak perlu build manual.
//
// Pemakaian:
//
//	go run ./tools/devwatch                      # :8080, state data/state.json
//	go run ./tools/devwatch -addr :9090          # port lain
//	go run ./tools/devwatch -addr :8080 -state data/state.json
//
// Alat ini hanya memakai pustaka standar (tanpa fsnotify) dan melakukan polling
// ringan, sehingga tidak menambah dependensi proyek.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// extWatched adalah ekstensi berkas yang memicu build ulang. Semua berkas ini
// ikut di-embed ke dalam biner (lihat go:embed pada internal/ui/render.go),
// sehingga perubahan apa pun memerlukan kompilasi ulang.
var extWatched = map[string]bool{
	".go":   true,
	".html": true,
	".css":  true,
	".js":   true,
	".svg":  true,
}

// dirIgnored adalah direktori yang tidak perlu dipantau.
var dirIgnored = map[string]bool{
	".git":         true,
	"node_modules": true,
	"data":         true,
	"tmp":          true,
	".cache":       true,
}

// fileIgnored adalah berkas hasil build yang tidak boleh memicu restart.
var fileIgnored = map[string]bool{
	"cluster-master": true,
	"devwatch":       true,
}

func main() {
	addr := flag.String("addr", ":8080", "alamat listen HTTP server")
	state := flag.String("state", "data/state.json", "lokasi file state JSON")
	bin := flag.String("bin", filepath.Join(os.TempDir(), "cluster-master-dev"), "lokasi biner hasil build")
	debounce := flag.Duration("debounce", 350*time.Millisecond, "jeda untuk menggabungkan perubahan beruntun")
	interval := flag.Duration("interval", 400*time.Millisecond, "interval pemindaian berkas")
	flag.Parse()

	w := &watcher{addr: *addr, state: *state, bin: *bin, debounce: *debounce}
	if err := w.run(*interval); err != nil {
		fmt.Fprintf(os.Stderr, "devwatch: %v\n", err)
		os.Exit(1)
	}
}

// watcher menyimpan status pemantauan dan proses server yang sedang berjalan.
type watcher struct {
	addr     string
	state    string
	bin      string
	debounce time.Duration

	mu   sync.Mutex
	proc *exec.Cmd
	stop bool
}

// run menjalankan siklus utama: build awal, jalankan server, lalu pantau berkas.
func (w *watcher) run(interval time.Duration) error {
	// Tangani Ctrl+C agar proses anak tidak tertinggal.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		w.mu.Lock()
		w.stop = true
		w.mu.Unlock()
		w.kill()
		os.Exit(0)
	}()

	root, err := os.Getwd()
	if err != nil {
		return err
	}
	fmt.Printf("devwatch: memantau %s\n", root)
	fmt.Printf("devwatch: server akan berjalan di http://localhost%s\n\n", w.addr)

	if err := w.build(root); err != nil {
		fmt.Fprintf(os.Stderr, "devwatch: build awal gagal: %v\n", err)
	}
	w.start()

	prev := w.snapshot(root)
	for {
		time.Sleep(interval)
		cur := w.snapshot(root)
		if !differs(prev, cur) {
			prev = cur
			continue
		}
		prev = cur

		// Tunggu sejenak agar perubahan beruntun (mis. simpan banyak berkas)
		// digabung menjadi satu build.
		time.Sleep(w.debounce)
		prev = w.snapshot(root)

		if err := w.build(root); err != nil {
			// Build gagal: biarkan server lama tetap berjalan agar sesi dev tidak
			// terputus, lalu tunggu perubahan berikutnya.
			fmt.Fprintf(os.Stderr, "devwatch: build gagal, server lama dibiarkan berjalan\n\n")
			continue
		}
		w.start()
	}
}

// snapshot mengumpulkan mtime dan ukuran setiap berkas yang dipantau.
func (w *watcher) snapshot(root string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path == root {
				return nil
			}
			if dirIgnored[name] || strings.HasPrefix(name, ".") && name != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if fileIgnored[name] || !extWatched[strings.ToLower(filepath.Ext(name))] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out[path] = fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
		return nil
	})
	return out
}

// differs membandingkan dua snapshot berkas.
func differs(a, b map[string]string) bool {
	if len(a) != len(b) {
		return true
	}
	for k, v := range a {
		if b[k] != v {
			return true
		}
	}
	return false
}

// build mengompilasi biner ke berkas sementara lalu memindahkannya, sehingga
// tidak bentrok dengan biner yang sedang berjalan.
func (w *watcher) build(root string) error {
	tmp := w.bin + ".new"
	cmd := exec.Command("go", "build", "-o", tmp, ".")
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	start := time.Now()
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := os.Rename(tmp, w.bin); err != nil {
		return err
	}
	fmt.Printf("devwatch: build selesai dalam %s\n", time.Since(start).Round(time.Millisecond))
	return nil
}

// start menghentikan server lama (bila ada) lalu menjalankan biner terbaru.
func (w *watcher) start() {
	w.kill()

	w.mu.Lock()
	if w.stop {
		w.mu.Unlock()
		return
	}
	cmd := exec.Command(w.bin, "-addr", w.addr, "-state", w.state)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	setProcAttr(cmd)
	if err := cmd.Start(); err != nil {
		w.mu.Unlock()
		fmt.Fprintf(os.Stderr, "devwatch: gagal menjalankan server: %v\n", err)
		return
	}
	w.proc = cmd
	w.mu.Unlock()

	fmt.Printf("devwatch: server berjalan (pid %d)\n\n", cmd.Process.Pid)

	// Reap proses saat berhenti agar tidak menjadi zombie.
	go func(c *exec.Cmd) {
		_ = c.Wait()
	}(cmd)
}

// kill menghentikan proses server yang sedang berjalan.
func (w *watcher) kill() {
	w.mu.Lock()
	cmd := w.proc
	w.proc = nil
	w.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}

	// Kirim SIGTERM ke seluruh process group agar anak-anaknya ikut berhenti.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 40; i++ {
			if syscall.Kill(cmd.Process.Pid, 0) != nil {
				close(done)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		close(done)
	}()
	<-done

	// Paksa berhenti bila masih hidup setelah ~2 detik.
	if syscall.Kill(cmd.Process.Pid, 0) == nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

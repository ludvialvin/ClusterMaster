package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/clustermaster/clustermaster/internal/api"
	"github.com/clustermaster/clustermaster/internal/config"
	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/hostkey"
	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/secret"
	"github.com/clustermaster/clustermaster/internal/store"
)

func main() {
	var (
		addr      = flag.String("addr", ":8080", "alamat listen HTTP (mis. :8080)")
		statePath = flag.String("state", "data/state.json", "lokasi file state JSON")
		tlsCert   = flag.String("tls-cert", "", "path sertifikat TLS (PEM). Bila diisi bersama -tls-key, server memakai HTTPS")
		tlsKey    = flag.String("tls-key", "", "path private key TLS (PEM)")
		cfgPath   = flag.String("config", "", "path berkas konfigurasi (YAML atau JSON)")
		adminUser = flag.String("admin-user", "", "nama akun admin yang dibuat saat start bila belum ada pengguna")
		adminPass = flag.String("admin-password", "", "password akun admin awal (gunakan env CM_ADMIN_PASSWORD)")
	)
	flag.Parse()

	// Prioritas: flag eksplisit > environment > berkas konfigurasi > bawaan.
	flagSet := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { flagSet[f.Name] = true })

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}
	if !flagSet["addr"] {
		if env := os.Getenv("CM_ADDR"); env != "" {
			*addr = env
		} else if cfg.Addr != "" {
			*addr = cfg.Addr
		}
	}
	if !flagSet["state"] {
		if env := os.Getenv("CM_STATE"); env != "" {
			*statePath = env
		} else if cfg.State != "" {
			*statePath = cfg.State
		}
	}
	if cfg.TLSCert != "" && !flagSet["tls-cert"] {
		*tlsCert = cfg.TLSCert
	}
	if cfg.TLSKey != "" && !flagSet["tls-key"] {
		*tlsKey = cfg.TLSKey
	}
	// Kunci rahasia dari berkas dijadikan lingkungan bila belum ada.
	if cfg.SecretKey != "" && os.Getenv(secret.EnvKey) == "" {
		_ = os.Setenv(secret.EnvKey, cfg.SecretKey)
	}
	if cfg.SSHHostKey != "" && os.Getenv(hostkey.EnvHostKey) == "" {
		_ = os.Setenv(hostkey.EnvHostKey, cfg.SSHHostKey)
	}

	// Kunci enkripsi kredensial (opsional). Tanpa kunci, aplikasi tetap jalan
	// dengan peringatan bahwa kredensial tersimpan tanpa enkripsi.
	key, err := secret.Load()
	if err != nil {
		log.Fatalf("gagal memuat kunci enkripsi: %v", err)
	}
	storer := store.OpenWithKey(*statePath, key)
	if !key.Available() {
		log.Printf("catatan: set %s untuk mengenkripsi kredensial di %s", secret.EnvKey, *statePath)
	}
	st, err := storer.Load()
	if err != nil {
		log.Fatalf("gagal memuat state %s: %v", *statePath, err)
	}
	if st.Settings.Mode == "" {
		st.Settings.Mode = model.ModeSandbox
	}
	if st.Settings.DefaultVersion == "" {
		st.Settings.DefaultVersion = "8.4"
	}

	eng := engine.New(st, storer)
	eng.Start()
	// Buat akun admin awal bila diminta (lewat flag atau env).
	adminU, adminP := *adminUser, *adminPass
	if env := os.Getenv("CM_ADMIN_USER"); env != "" && adminU == "" {
		adminU = env
	}
	if env := os.Getenv("CM_ADMIN_PASSWORD"); env != "" && adminP == "" {
		adminP = env
	}
	if err := eng.EnsureAdmin(adminU, adminP); err != nil {
		log.Printf("peringatan: gagal membuat admin awal: %v", err)
	}
	defer eng.Close()

	srv, err := api.New(eng)
	if err != nil {
		log.Fatalf("gagal menyiapkan server: %v", err)
	}

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           requestLogger(srv.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// HTTPS bila sertifikat dan kunci diberikan.
	useTLS := *tlsCert != "" || *tlsKey != ""
	if useTLS && (*tlsCert == "" || *tlsKey == "") {
		log.Fatalf("TLS: -tls-cert dan -tls-key harus diisi bersamaan")
	}
	scheme := "http"
	if useTLS {
		scheme = "https"
	}

	go func() {
		log.Printf("ClusterMaster berjalan di %s://localhost%s (state: %s)", scheme, displayAddr(*addr), *statePath)
		var err error
		if useTLS {
			err = httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
		} else {
			err = httpSrv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server berhenti: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("menutup server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)

	// Tunggu job yang sedang berjalan selesai (graceful drain) sebelum
	// membatalkan context engine. Bila melewati batas, sisanya ditandai putus.
	if n := eng.Drain(30 * time.Second); n > 0 {
		log.Printf("peringatan: %d job masih berjalan saat shutdown dan ditandai terputus", n)
	}
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	return addr
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// SSE stream jangan di-log terlalu berisik; cukup error & mutasi
		if r.URL.Path == "/api/events" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if r.Method != http.MethodGet || sw.status >= 400 {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Flush meneruskan flush untuk SSE.
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

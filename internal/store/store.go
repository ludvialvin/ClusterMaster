// Package store menangani persistensi state ke file JSON secara atomik.
//
// Kredensial (password SSH, root/repl MySQL, access/secret key S3, password
// SFTP) dienkripsi AES-GCM sebelum ditulis bila kunci tersedia; saat dibaca,
// nilai tersebut didekripsi kembali ke bentuk polos di memori. Nilai lama yang
// belum terenkripsi tetap terbaca dan akan dienkripsi pada penyimpanan
// berikutnya.
package store

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/secret"
)

// Store adalah penyimpanan state berbasis file JSON.
type Store struct {
	path string
	key  secret.Key
}

// Open membuat Store untuk path tertentu tanpa enkripsi (kompatibel ke belakang).
func Open(path string) *Store { return &Store{path: path} }

// OpenWithKey membuat Store yang mengenkripsi kredensial memakai key.
func OpenWithKey(path string, key secret.Key) *Store {
	return &Store{path: path, key: key}
}

// Path mengembalikan lokasi file state.
func (s *Store) Path() string { return s.path }

// HasKey melaporkan apakah store ini mengenkripsi kredensial.
func (s *Store) HasKey() bool { return s.key.Available() }

// Load membaca state dari disk. Bila file belum ada, state kosong dikembalikan.
// Kredensial yang tersimpan terenkripsi didekripsi kembali ke bentuk polos.
func (s *Store) Load() (*model.State, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &model.State{SchemaVersion: 1}, nil
		}
		return nil, err
	}
	var st model.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	if st.SchemaVersion == 0 {
		st.SchemaVersion = 1
	}
	if err := s.decryptState(&st); err != nil {
		return nil, err
	}
	return &st, nil
}

// Save menulis state secara atomik (tulis file sementara lalu rename).
// Kredensial dienkripsi pada salinan, sehingga state di memori tetap polos.
func (s *Store) Save(st *model.State) error {
	if s.path == "" {
		return nil // mode in-memory (tes)
	}
	// Salinan dalam: enkripsi tidak boleh menyentuh state di memori, karena
	// engine masih memakai nilai polos untuk koneksi SSH/MySQL.
	out, err := cloneState(st)
	if err != nil {
		return err
	}
	if err := s.encryptState(out); err != nil {
		return err
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// File state berisi kredensial: batasi izinnya.
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

// cloneState menyalin state lewat JSON sehingga slice dan pointer di dalamnya
// tidak ikut dibagi dengan state asli.
func cloneState(st *model.State) (*model.State, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	var out model.State
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// encryptState mengenkripsi seluruh field kredensial pada st (in-place).
// Bila kunci tidak tersedia, state ditulis apa adanya dan peringatan dicatat
// sekali agar pengguna tahu kredensial belum terlindungi.
func (s *Store) encryptState(st *model.State) error {
	if !s.key.Available() {
		warnOnceNoKey()
		return nil
	}
	enc := func(dst *string) error {
		if *dst == "" {
			return nil
		}
		v, err := s.key.Encrypt(*dst)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}

	if err := enc(&st.Settings.SSH.Password); err != nil {
		return err
	}
	for _, c := range st.Clusters {
		if c == nil {
			continue
		}
		if err := enc(&c.Config.ReplPassword); err != nil {
			return err
		}
		if err := enc(&c.Config.RootPassword); err != nil {
			return err
		}
		if err := enc(&c.SSH.Password); err != nil {
			return err
		}
	}
	for _, t := range st.Targets {
		if t == nil {
			continue
		}
		if err := enc(&t.SecretKey); err != nil {
			return err
		}
		if err := enc(&t.Password); err != nil {
			return err
		}
	}
	return nil
}

// decryptState membuka kredensial terenkripsi pada st (in-place). Nilai polos
// lama dibiarkan apa adanya sehingga upgrade dapat berjalan mulus.
func (s *Store) decryptState(st *model.State) error {
	dec := func(dst *string) error {
		if *dst == "" || !secret.IsEncrypted(*dst) {
			return nil
		}
		v, err := s.key.Decrypt(*dst)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}

	if err := dec(&st.Settings.SSH.Password); err != nil {
		return err
	}
	for _, c := range st.Clusters {
		if c == nil {
			continue
		}
		if err := dec(&c.Config.ReplPassword); err != nil {
			return err
		}
		if err := dec(&c.Config.RootPassword); err != nil {
			return err
		}
		if err := dec(&c.SSH.Password); err != nil {
			return err
		}
	}
	for _, t := range st.Targets {
		if t == nil {
			continue
		}
		if err := dec(&t.SecretKey); err != nil {
			return err
		}
		if err := dec(&t.Password); err != nil {
			return err
		}
	}
	return nil
}

// warnOnce memastikan peringatan hanya muncul sekali walau Save dipanggil
// berkali-kali.
var warnOnce sync.Once

func warnOnceNoKey() {
	warnOnce.Do(func() {
		log.Printf("peringatan: %s tidak diisi — kredensial disimpan tanpa enkripsi", secret.EnvKey)
	})
}

// Package store menangani persistensi state ke file JSON secara atomik.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/clustermaster/clustermaster/internal/model"
)

// Store adalah penyimpanan state berbasis file JSON.
type Store struct {
	path string
}

// Open membuat Store untuk path tertentu.
func Open(path string) *Store { return &Store{path: path} }

// Path mengembalikan lokasi file state.
func (s *Store) Path() string { return s.path }

// Load membaca state dari disk. Bila file belum ada, state kosong dikembalikan.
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
	return &st, nil
}

// Save menulis state secara atomik (tulis file sementara lalu rename).
func (s *Store) Save(st *model.State) error {
	if s.path == "" {
		return nil // mode in-memory (tes)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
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
	return os.Rename(tmpName, s.path)
}

package engine

import "github.com/clustermaster/clustermaster/internal/model"

// BackupRequest adalah permintaan menjalankan backup manual.
type BackupRequest struct {
	TargetID    string   `json:"target_id"`
	Databases   []string `json:"databases"`
	Compression string   `json:"compression"`
	// Physical memakai xtrabackup (dataset besar) alih-alih mysqldump logis.
	Physical bool `json:"physical,omitempty"`
}

// BackupResult mengembalikan ringkasan hasil backup untuk UI.
type BackupResult struct {
	Backup *model.Backup
}

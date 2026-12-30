package model

import (
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
)

// Tipe target backup.
const (
	BackupTargetLocal = "local"
	BackupTargetNFS   = "nfs"
	BackupTargetS3    = "s3"
	BackupTargetSFTP  = "sftp"
)

// Status backup.
const (
	BackupRunning = "running"
	BackupSuccess = "success"
	BackupFailed  = "failed"
)

// Trigger backup.
const (
	TriggerManual   = "manual"
	TriggerSchedule = "schedule"
)

// BackupTarget adalah tujuan penyimpanan backup.
type BackupTarget struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Enabled bool   `json:"enabled"`

	// local & nfs
	Path string `json:"path,omitempty"`

	// s3 (kompatibel S3: AWS, MinIO, Wasabi, dsb.)
	Bucket    string `json:"bucket,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	Region    string `json:"region,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`

	// sftp
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	KeyPath  string `json:"key_path,omitempty"`
	Dir      string `json:"dir,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TargetLabel mengembalikan label manusiawi untuk tipe target.
func TargetLabel(lang, t string) string {
	switch t {
	case BackupTargetLocal:
		return i18n.T(lang, "target.local")
	case BackupTargetNFS:
		return i18n.T(lang, "target.nfs")
	case BackupTargetS3:
		return i18n.T(lang, "target.s3")
	case BackupTargetSFTP:
		return i18n.T(lang, "target.sftp")
	}
	return t
}

// Describe mengembalikan ringkasan lokasi target.
func (t *BackupTarget) Describe() string {
	switch t.Type {
	case BackupTargetS3:
		if t.Endpoint != "" {
			return t.Endpoint + "/" + t.Bucket
		}
		return "s3://" + t.Bucket
	case BackupTargetSFTP:
		return t.User + "@" + t.Host + ":" + t.Dir
	}
	return t.Path
}

// BackupSchedule adalah jadwal backup berulang untuk sebuah cluster.
type BackupSchedule struct {
	ID          string   `json:"id"`
	ClusterID   string   `json:"cluster_id"`
	TargetID    string   `json:"target_id"`
	Name        string   `json:"name"`
	Cron        string   `json:"cron"`
	Enabled     bool     `json:"enabled"`
	Databases   []string `json:"databases,omitempty"` // kosong = semua database user
	Compression string   `json:"compression"`         // gzip | none
	KeepLast    int      `json:"keep_last"`
	// RetentionDays menghapus backup yang lebih tua dari N hari. 0 = nonaktif.
	RetentionDays int `json:"retention_days,omitempty"`
	// Timezone adalah nama zona IANA (mis. "Asia/Jakarta") tempat ekspresi cron
	// dievaluasi. Kosong berarti mengikuti zona waktu server.
	Timezone  string    `json:"timezone,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	LastRunAt    *time.Time `json:"last_run_at,omitempty"`
	LastStatus   string     `json:"last_status,omitempty"`
	LastBackupID string     `json:"last_backup_id,omitempty"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty"`
}

// Backup adalah satu hasil eksekusi backup.
type Backup struct {
	ID          string     `json:"id"`
	ClusterID   string     `json:"cluster_id"`
	ClusterName string     `json:"cluster_name"`
	NodeID      string     `json:"node_id"`
	NodeName    string     `json:"node_name"`
	TargetID    string     `json:"target_id"`
	TargetName  string     `json:"target_name"`
	TargetType  string     `json:"target_type"`
	ScheduleID  string     `json:"schedule_id,omitempty"`
	Trigger     string     `json:"trigger"`
	Status      string     `json:"status"`
	Databases   []string   `json:"databases,omitempty"`
	Compression string     `json:"compression,omitempty"`
	FileName    string     `json:"file_name"`
	Location    string     `json:"location"`
	SizeBytes   int64      `json:"size_bytes"`
	DurationMS  int64      `json:"duration_ms"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	Error       string     `json:"error,omitempty"`
	Checksum    string     `json:"checksum,omitempty"`

	// PITR: posisi binlog saat backup dibuat, untuk point-in-time recovery.
	GTIDExecuted string `json:"gtid_executed,omitempty"`
	BinlogFile   string `json:"binlog_file,omitempty"`
	BinlogPos    int64  `json:"binlog_pos,omitempty"`

	// Physical menandai backup dibuat dengan xtrabackup (bukan mysqldump).
	Physical bool `json:"physical,omitempty"`
}

// HasPITR melaporkan apakah posisi binlog tercatat pada backup ini.
func (b *Backup) HasPITR() bool {
	return b != nil && (b.BinlogFile != "" || b.GTIDExecuted != "")
}

// BackupRequest adalah permintaan menjalankan backup manual.
type BackupRequest struct {
	TargetID    string   `json:"target_id"`
	Databases   []string `json:"databases"`
	Compression string   `json:"compression"`
}

// HumanSize memformat ukuran byte agar mudah dibaca.
func HumanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return itoa(b) + " B"
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	return ftoa(float64(b)/float64(div)) + " " + units[exp]
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func ftoa(v float64) string {
	// satu desimal, tanpa pembulatan berlebihan
	whole := int64(v)
	frac := int64((v - float64(whole)) * 10)
	if frac >= 10 {
		frac = 9
	}
	s := itoa(whole) + "."
	return s + string(rune('0'+frac))
}

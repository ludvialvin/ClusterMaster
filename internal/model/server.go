package model

import (
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
)

// Delivery menyimpan status pengiriman notifikasi eksternal.
type Delivery struct {
	ID        string    `json:"id"`
	Channel   string    `json:"channel"`
	Severity  string    `json:"severity"`
	Message   string    `json:"message"`
	Status    string    `json:"status"`
	Attempts  int       `json:"attempts"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ReportSchedule menyimpan jadwal laporan kesehatan berkala.
type ReportSchedule struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Cron      string     `json:"cron"`
	Enabled   bool       `json:"enabled"`
	LastRunAt *time.Time `json:"last_run_at,omitempty"`
	LastFile  string     `json:"last_file,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// DashboardView menyimpan widget dan layout dashboard custom.
type DashboardView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"`
	Shared    bool      `json:"shared"`
	Layout    any       `json:"layout,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Container adalah instance database yang dikelola melalui Docker.
type Container struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Host      string    `json:"host"`
	Image     string    `json:"image"`
	Port      int       `json:"port"`
	Status    string    `json:"status"`
	Engine    string    `json:"engine"`
	CreatedAt time.Time `json:"created_at"`
}

// CloudPlan adalah rencana provisioning cloud yang dapat di-review sebelum eksekusi.
type CloudPlan struct {
	ID           string    `json:"id"`
	Provider     string    `json:"provider"`
	Region       string    `json:"region"`
	InstanceType string    `json:"instance_type"`
	Count        int       `json:"count"`
	DryRun       bool      `json:"dry_run"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

// InventoryHost adalah hasil discovery host via SSH.
type InventoryHost struct {
	ID           string    `json:"id"`
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Username     string    `json:"username"`
	OS           string    `json:"os,omitempty"`
	Kernel       string    `json:"kernel,omitempty"`
	CPUCores     int       `json:"cpu_cores,omitempty"`
	MemoryMB     int64     `json:"memory_mb,omitempty"`
	DiskFreeMB   int64     `json:"disk_free_mb,omitempty"`
	MySQL        bool      `json:"mysql"`
	PostgreSQL   bool      `json:"postgresql"`
	Docker       bool      `json:"docker"`
	Status       string    `json:"status"`
	Error        string    `json:"error,omitempty"`
	Tags         []string  `json:"tags,omitempty"`
	DiscoveredAt time.Time `json:"discovered_at"`
}

// ServerInfo adalah hasil inspeksi runtime sebuah node MySQL.
type ServerInfo struct {
	NodeID           string    `json:"node_id"`
	Version          string    `json:"version"`
	VersionComment   string    `json:"version_comment,omitempty"`
	Uptime           int64     `json:"uptime"`
	ReadOnly         bool      `json:"read_only"`
	SuperReadOnly    bool      `json:"super_read_only"`
	ThreadsRunning   int       `json:"threads_running"`
	ThreadsConnected int       `json:"threads_connected"`
	MaxConnections   int       `json:"max_connections"`
	BinlogFormat     string    `json:"binlog_format,omitempty"`
	GtidMode         string    `json:"gtid_mode,omitempty"`
	ServerUUID       string    `json:"server_uuid,omitempty"`
	Databases        int       `json:"databases"`
	Tables           int       `json:"tables"`
	DataSizeMB       float64   `json:"data_size_mb"`
	DiskFreeMB       int64     `json:"disk_free_mb,omitempty"`
	Role             string    `json:"role"`
	ReplicationFrom  string    `json:"replication_from,omitempty"`
	ReplIO           string    `json:"repl_io,omitempty"`
	ReplSQL          string    `json:"repl_sql,omitempty"`
	Lag              float64   `json:"lag"`
	MemberState      string    `json:"member_state,omitempty"`
	GroupName        string    `json:"group_name,omitempty"`
	LastError        string    `json:"last_error,omitempty"`
	Source           string    `json:"source"` // sandbox | ssh
	FetchedAt        time.Time `json:"fetched_at"`
}

// ConfigType adalah tipe nilai sebuah variabel MySQL.
const (
	ConfigTypeInt    = "int"
	ConfigTypeBool   = "bool"
	ConfigTypeEnum   = "enum"
	ConfigTypeString = "string"
)

// Kategori variabel konfigurasi.
const (
	ConfigCatReplication = "replication"
	ConfigCatBinlog      = "binlog"
	ConfigCatInnoDB      = "innodb"
	ConfigCatConnection  = "connection"
	ConfigCatSecurity    = "security"
	ConfigCatPerformance = "performance"
)

// ConfigItem adalah satu baris konfigurasi MySQL yang ditampilkan di UI.
type ConfigItem struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Category    string   `json:"category"`
	Type        string   `json:"type"`
	Value       string   `json:"value"`      // nilai efektif saat ini
	Default     string   `json:"default"`    // nilai default MySQL
	Overridden  bool     `json:"overridden"` // diubah dari default oleh pengguna
	Options     []string `json:"options,omitempty"`
	Min         *int     `json:"min,omitempty"`
	Max         *int     `json:"max,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	Dynamic     bool     `json:"dynamic"`  // bisa SET GLOBAL tanpa restart
	Editable    bool     `json:"editable"` // boleh diubah dari UI
	Description string   `json:"description"`
	RestartNote string   `json:"restart_note,omitempty"`
}

// CategoryLabel mengembalikan label kategori konfigurasi.
func CategoryLabel(lang, c string) string {
	switch c {
	case ConfigCatReplication:
		return i18n.T(lang, "cat.replication")
	case ConfigCatBinlog:
		return i18n.T(lang, "cat.binlog")
	case ConfigCatInnoDB:
		return i18n.T(lang, "cat.innodb")
	case ConfigCatConnection:
		return i18n.T(lang, "cat.connection")
	case ConfigCatSecurity:
		return i18n.T(lang, "cat.security")
	case ConfigCatPerformance:
		return i18n.T(lang, "cat.performance")
	}
	return c
}

// QueryResult adalah hasil eksekusi satu pernyataan SQL.
type QueryResult struct {
	Columns    []string   `json:"columns,omitempty"`
	Rows       [][]string `json:"rows,omitempty"`
	RowCount   int        `json:"row_count"`
	Affected   int64      `json:"affected"`
	InsertID   int64      `json:"insert_id,omitempty"`
	Warnings   int        `json:"warnings"`
	Statement  string     `json:"statement"`
	Kind       string     `json:"kind"` // select | mutate | ddl
	DurationMS float64    `json:"duration_ms"`
	NodeID     string     `json:"node_id"`
	NodeName   string     `json:"node_name"`
	Truncated  bool       `json:"truncated"`

	// Results berisi hasil tiap pernyataan bila query berupa batch (beberapa
	// pernyataan dipisah titik koma). Kosong untuk query tunggal.
	Results    []*QueryResult `json:"results,omitempty"`
	BatchSize  int            `json:"batch_size,omitempty"`
	ExecutedAt time.Time      `json:"executed_at"`
}

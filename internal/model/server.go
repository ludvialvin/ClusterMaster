package model

import (
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
)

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

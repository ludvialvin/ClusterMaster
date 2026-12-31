// Package model berisi tipe data inti ClusterMaster.
package model

import (
	"fmt"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/auth"
	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/notify"
)

// Cluster type & topology.
const (
	TypeReplication      = "replication"
	TypeGroupReplication = "group_replication"

	// Tipe cluster PostgreSQL.
	TypePostgresStreaming = "postgres_streaming"
	TypePostgresPatroni   = "postgres_patroni"
	TypePostgresCitus     = "postgres_citus"

	// Engine database yang didukung.
	EngineMySQL    = "mysql"
	EnginePostgres = "postgres"

	TopologyAsync         = "async"
	TopologySemiSync      = "semi_sync"
	TopologySinglePrimary = "single-primary"
	TopologyMultiPrimary  = "multi-primary"

	StatusDeploying = "deploying"
	StatusHealthy   = "healthy"
	StatusDegraded  = "degraded"
	StatusOffline   = "offline"
	StatusFailed    = "failed"

	NodeOnline     = "online"
	NodeOffline    = "offline"
	NodeDeploying  = "deploying"
	NodeRecovering = "recovering"

	RolePrimary = "primary"
	RoleReplica = "replica"
	RoleMember  = "member"
	RoleStandby = "standby"

	JobRunning = "running"
	JobSuccess = "success"
	JobFailed  = "failed"

	ModeSandbox = "sandbox"
	ModeSSH     = "ssh"

	SeverityInfo    = "info"
	SeveritySuccess = "success"
	SeverityWarning = "warning"
	SeverityError   = "error"
)

// SSHConfig menyimpan kredensial SSH untuk node-node pada cluster.
// Password/key disimpan apa adanya di state.json — gunakan hanya di jaringan tepercaya.
type SSHConfig struct {
	User     string `json:"user"`
	Port     int    `json:"port"`
	Password string `json:"password,omitempty"`
	KeyPath  string `json:"key_path,omitempty"`
}

// Empty melaporkan apakah konfigurasi SSH belum diisi.
func (s SSHConfig) Empty() bool { return strings.TrimSpace(s.User) == "" }

// HasAuth melaporkan apakah ada password atau key yang tersedia.
func (s SSHConfig) HasAuth() bool {
	return strings.TrimSpace(s.Password) != "" || strings.TrimSpace(s.KeyPath) != ""
}

// ClusterConfig menyimpan parameter deployment yang dipakai provisioner.
type ClusterConfig struct {
	BasePort     int    `json:"base_port"`
	GRPort       int    `json:"gr_port,omitempty"`
	ReplUser     string `json:"repl_user"`
	ReplPassword string `json:"repl_password"`
	RootPassword string `json:"root_password,omitempty"`
	GroupName    string `json:"group_name,omitempty"`
	// ExtraParams adalah variabel MySQL tambahan untuk semua node cluster.
	ExtraParams map[string]string `json:"extra_params,omitempty"`
}

// Metrics adalah metrik terakhir sebuah node.
type Metrics struct {
	CPU       float64 `json:"cpu"`
	Mem       float64 `json:"mem"`
	Conn      int     `json:"conn"`
	QPS       int     `json:"qps"`
	UptimeSec int64   `json:"uptime_sec"`
}

// Node adalah satu instance MySQL dalam cluster.
type Node struct {
	ID           string    `json:"id"`
	ClusterID    string    `json:"cluster_id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	Role         string    `json:"role"`   // primary | replica | member
	Status       string    `json:"status"` // online | offline | deploying | recovering
	ServerID     int       `json:"server_id"`
	Port         int       `json:"port"`
	MySQLVersion string    `json:"mysql_version"`
	ReplIO       string    `json:"repl_io,omitempty"`
	ReplSQL      string    `json:"repl_sql,omitempty"`
	Lag          float64   `json:"lag"`
	GTID         string    `json:"gtid,omitempty"`
	MemberState  string    `json:"member_state,omitempty"`
	Metrics      Metrics   `json:"metrics"`
	LastSeen     time.Time `json:"last_seen"`

	// Overrides menyimpan variabel konfigurasi yang diubah lewat UI
	// (nama variabel MySQL -> nilai), dipakai provisioner saat apply.
	Overrides map[string]string `json:"overrides,omitempty"`
	// Info adalah hasil inspeksi terakhir (runtime).
	Info *ServerInfo `json:"info,omitempty"`
	// BackupCount & LastBackupAt untuk ringkasan di kartu node.
	// MissedPolls menghitung kegagalan polling berturut-turut (mode SSH).
	MissedPolls  int        `json:"missed_polls,omitempty"`
	BackupCount  int        `json:"backup_count,omitempty"`
	LastBackupAt *time.Time `json:"last_backup_at,omitempty"`
}

// OverrideValue mengembalikan nilai override atau string kosong.
func (n *Node) OverrideValue(name string) string {
	if n.Overrides == nil {
		return ""
	}
	return n.Overrides[name]
}

// SetOverride menyetel (atau menghapus bila value == "") override konfigurasi.
func (n *Node) SetOverride(name, value string) {
	if value == "" {
		delete(n.Overrides, name)
		if len(n.Overrides) == 0 {
			n.Overrides = nil
		}
		return
	}
	if n.Overrides == nil {
		n.Overrides = map[string]string{}
	}
	n.Overrides[name] = value
}

// MetricPoint adalah satu titik historis agregat cluster.
type MetricPoint struct {
	T    int64   `json:"t"`
	QPS  int     `json:"qps"`
	Conn int     `json:"conn"`
	CPU  float64 `json:"cpu"`
	Lag  float64 `json:"lag"`
}

// Cluster adalah kumpulan node MySQL yang dikelola bersama.
type Cluster struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TenantID string `json:"tenant_id,omitempty"`
	Type     string `json:"type"`
	Topology string `json:"topology"`
	// Engine adalah mesin database cluster: "mysql" (default) atau "postgres".
	Engine        string        `json:"engine,omitempty"`
	Version       string        `json:"version"`
	Mode          string        `json:"mode"`
	Status        string        `json:"status"`
	StatusReason  string        `json:"status_reason,omitempty"`
	PrimaryNodeID string        `json:"primary_node_id,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
	Nodes         []*Node       `json:"nodes"`
	Config        ClusterConfig `json:"config"`
	SSH           SSHConfig     `json:"ssh,omitempty"`
	History       []MetricPoint `json:"history,omitempty"`

	// Field turunan untuk tampilan (tidak disimpan).
	SparkID  string `json:"-"`
	LastQPS  int    `json:"-"`
	LastConn int    `json:"-"`
}

// JobLog adalah satu baris log pada job.
type LogEntry struct {
	Seq     int       `json:"seq"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Job adalah operasi asinkron (deploy/aksi) dengan log yang bisa di-stream.
type Job struct {
	ID          string     `json:"id"`
	ClusterID   string     `json:"cluster_id"`
	ClusterName string     `json:"cluster_name"`
	Type        string     `json:"type"`   // deploy | action
	Action      string     `json:"action"` // deploy | start | stop | restart | promote | rescan | add_node | destroy?
	Title       string     `json:"title"`
	Target      string     `json:"target,omitempty"`
	Status      string     `json:"status"` // running | success | failed
	Progress    int        `json:"progress"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	Logs        []LogEntry `json:"logs"`
}

// Event adalah catatan aktivitas untuk timeline.
type Event struct {
	ID          string    `json:"id"`
	Time        time.Time `json:"time"`
	ClusterID   string    `json:"cluster_id,omitempty"`
	ClusterName string    `json:"cluster_name,omitempty"`
	NodeID      string    `json:"node_id,omitempty"`
	NodeName    string    `json:"node_name,omitempty"`
	Severity    string    `json:"severity"`
	Message     string    `json:"message"`
}

const (
	AlertOpen         = "open"
	AlertAcknowledged = "acknowledged"
	AlertResolved     = "resolved"
)

// Alert adalah lifecycle record untuk threshold atau health incident.
type Alert struct {
	ID             string     `json:"id"`
	Key            string     `json:"key"`
	ClusterID      string     `json:"cluster_id,omitempty"`
	ClusterName    string     `json:"cluster_name,omitempty"`
	Severity       string     `json:"severity"`
	Kind           string     `json:"kind"`
	Message        string     `json:"message"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
	AcknowledgedBy string     `json:"acknowledged_by,omitempty"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
}

// Pilihan tema tampilan.
const (
	ThemeSystem = "system"
	ThemeDark   = "dark"
	ThemeLight  = "light"
)

// Settings adalah pengaturan global aplikasi.
type Settings struct {
	Mode           string    `json:"mode"`
	DefaultVersion string    `json:"default_version"`
	AutoInstall    bool      `json:"auto_install"`
	Theme          string    `json:"theme"`
	Language       string    `json:"language"`
	SSH            SSHConfig `json:"ssh"`
	// Webhook untuk notifikasi keluar (opsional).
	Webhook notify.Config `json:"webhook,omitempty"`
	// Backup konfigurasi enkripsi backup.
	Backup BackupSettings `json:"backup,omitempty"`
	// Query mengatur pembatasan query console.
	Query QuerySettings `json:"query,omitempty"`
	// Monitor mengatur polling status node pada mode SSH.
	Monitor MonitorSettings `json:"monitor,omitempty"`
	// Metrics mengatur retensi history metrik.
	Metrics MetricsSettings `json:"metrics,omitempty"`
	// Alerts mengatur threshold alert operasional.
	Alerts AlertSettings `json:"alerts,omitempty"`
	// Failover mengatur promosi primary otomatis.
	Failover FailoverSettings `json:"failover,omitempty"`
}

// FailoverSettings mengatur promosi primary otomatis.
type FailoverSettings struct {
	// Auto mempromosikan kandidat terbaik otomatis saat primary hilang.
	Auto bool `json:"auto,omitempty"`
}

// MonitorSettings mengatur polling status node pada mode SSH.
type MonitorSettings struct {
	// Enabled menyalakan polling berkala (default mati agar tidak membebani
	// server tanpa persetujuan operator).
	Enabled bool `json:"enabled,omitempty"`
	// IntervalSeconds adalah jeda antar polling (default 30 detik, minimum 10).
	IntervalSeconds int `json:"interval_seconds,omitempty"`
}

// MetricsSettings mengatur jumlah titik history metrik yang disimpan.
type MetricsSettings struct {
	// RetentionPoints adalah jumlah titik terakhir; default 90, maksimum 10000.
	RetentionPoints int `json:"retention_points,omitempty"`
}

// AlertSettings mengatur threshold dan cooldown alert.
type AlertSettings struct {
	Enabled         bool    `json:"enabled,omitempty"`
	LagSeconds      float64 `json:"lag_seconds,omitempty"`
	Connections     int     `json:"connections,omitempty"`
	CPUPercent      float64 `json:"cpu_percent,omitempty"`
	DiskFreeMB      int64   `json:"disk_free_mb,omitempty"`
	BackupAgeHours  int     `json:"backup_age_hours,omitempty"`
	CooldownMinutes int     `json:"cooldown_minutes,omitempty"`
}

// QuerySettings mengatur pembatasan query console.
type QuerySettings struct {
	// ReadOnly menolak pernyataan yang mengubah data/skema.
	ReadOnly bool `json:"read_only,omitempty"`
	// TimeoutSeconds adalah batas waktu eksekusi satu query (0 = tanpa batas).
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
}

// BackupSettings menyimpan opsi enkripsi backup.
type BackupSettings struct {
	Encrypt    bool   `json:"encrypt,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

// ThemeLabel mengembalikan label manusiawi untuk pilihan tema.
func ThemeLabel(lang, t string) string {
	switch t {
	case ThemeSystem:
		return i18n.T(lang, "theme.system")
	case ThemeDark:
		return i18n.T(lang, "theme.dark")
	case ThemeLight:
		return i18n.T(lang, "theme.light")
	}
	return t
}

// ThemeHint mengembalikan keterangan singkat untuk pilihan tema.
func ThemeHint(lang, t string) string {
	switch NormalizeTheme(t) {
	case ThemeDark:
		return i18n.T(lang, "theme.hint.dark")
	case ThemeLight:
		return i18n.T(lang, "theme.hint.light")
	}
	return i18n.T(lang, "theme.hint.system")
}

// LanguageLabel mengembalikan nama bahasa yang mudah dibaca.
func LanguageLabel(lang string) string { return i18n.Label(lang) }

// NormalizeTheme memvalidasi dan menormalkan pilihan tema (default: system).
func NormalizeTheme(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case ThemeDark:
		return ThemeDark
	case ThemeLight:
		return ThemeLight
	}
	return ThemeSystem
}

// EffectiveTheme mengembalikan nilai awal atribut data-theme ("dark" | "light").
// Server tidak dapat mengetahui preferensi OS, jadi untuk "system" dipakai "dark"
// sebagai default aman; inline script di <head> akan menimpanya menjadi "light"
// bila perangkat memakai mode terang, sebelum halaman di-paint.
func EffectiveTheme(t string) string {
	switch NormalizeTheme(t) {
	case ThemeLight:
		return ThemeLight
	}
	return ThemeDark
}

// Tenant adalah workspace isolasi resource.
type Tenant struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	QuotaClusters int       `json:"quota_clusters,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// State adalah seluruh state yang dipersist ke disk.
type State struct {
	SchemaVersion   int                `json:"schema_version"`
	Seq             uint64             `json:"seq"`
	Settings        Settings           `json:"settings"`
	Clusters        []*Cluster         `json:"clusters"`
	Jobs            []*Job             `json:"jobs"`
	Events          []*Event           `json:"events"`
	Alerts          []*Alert           `json:"alerts,omitempty"`
	Inventory       []*InventoryHost   `json:"inventory,omitempty"`
	Containers      []*Container       `json:"containers,omitempty"`
	CloudPlans      []*CloudPlan       `json:"cloud_plans,omitempty"`
	Deliveries      []*Delivery        `json:"deliveries,omitempty"`
	Dashboards      []*DashboardView   `json:"dashboards,omitempty"`
	ReportSchedules []*ReportSchedule  `json:"report_schedules,omitempty"`
	Targets         []*BackupTarget    `json:"backup_targets"`
	Schedules       []*BackupSchedule  `json:"backup_schedules"`
	Backups         []*Backup          `json:"backups"`
	Templates       []*ClusterTemplate `json:"cluster_templates,omitempty"`
	// Users dan Sessions untuk autentikasi (kosong = belum ada akun).
	Users    []*auth.User    `json:"users,omitempty"`
	Sessions []*auth.Session `json:"sessions,omitempty"`
	Tenants  []*Tenant       `json:"tenants,omitempty"`
}

// ---------------------------------------------------------------- helpers

// TypeLabel mengembalikan label manusiawi untuk tipe cluster.
func TypeLabel(lang, t string) string {
	switch t {
	case TypeReplication:
		return i18n.T(lang, "type.replication")
	case TypeGroupReplication:
		return i18n.T(lang, "type.group_replication")
	case TypePostgresStreaming:
		return i18n.T(lang, "type.postgres_streaming")
	case TypePostgresPatroni:
		return i18n.T(lang, "type.postgres_patroni")
	case TypePostgresCitus:
		return i18n.T(lang, "type.postgres_citus")
	}
	return t
}

// TopologyLabel mengembalikan label manusiawi untuk topologi.
func TopologyLabel(lang, t string) string {
	switch t {
	case TypePostgresStreaming:
		return i18n.T(lang, "type.postgres_streaming")
	case TypePostgresPatroni:
		return i18n.T(lang, "type.postgres_patroni")
	case TypePostgresCitus:
		return i18n.T(lang, "type.postgres_citus")
	case TopologyAsync:
		return i18n.T(lang, "topology.async")
	case TopologySemiSync:
		return i18n.T(lang, "topology.semi_sync")
	case TopologySinglePrimary:
		return i18n.T(lang, "topology.single_primary")
	case TopologyMultiPrimary:
		return i18n.T(lang, "topology.multi_primary")
	}
	return t
}

// StatusLabel mengembalikan label manusiawi untuk status cluster/node/job.
func StatusLabel(lang, s string) string {
	switch s {
	case StatusHealthy:
		return i18n.T(lang, "status.healthy")
	case StatusDegraded:
		return i18n.T(lang, "status.degraded")
	case StatusDeploying:
		return i18n.T(lang, "status.deploying")
	case StatusOffline:
		return i18n.T(lang, "status.offline")
	case StatusFailed:
		return i18n.T(lang, "status.failed")
	case NodeOnline:
		return i18n.T(lang, "status.online")
	}
	switch s {
	case NodeOffline:
		return i18n.T(lang, "status.offline")
	case NodeRecovering:
		return i18n.T(lang, "status.recovering")
	case JobRunning:
		return i18n.T(lang, "status.running")
	case JobSuccess:
		return i18n.T(lang, "status.success")
	}
	return s
}

// ModeLabel mengembalikan label untuk mode engine.
func ModeLabel(lang, m string) string {
	switch m {
	case ModeSandbox:
		return i18n.T(lang, "mode.sandbox")
	case ModeSSH:
		return i18n.T(lang, "mode.ssh")
	}
	return m
}

// SeverityLabel mengembalikan label untuk severity event.
func SeverityLabel(lang, s string) string {
	switch s {
	case SeverityInfo:
		return i18n.T(lang, "severity.info")
	case SeveritySuccess:
		return i18n.T(lang, "severity.success")
	case SeverityWarning:
		return i18n.T(lang, "severity.warning")
	case SeverityError:
		return i18n.T(lang, "severity.error")
	}
	return s
}

// ActionLabel mengembalikan label aksi job.
func ActionLabel(lang, a string) string {
	switch a {
	case "deploy":
		return i18n.T(lang, "action.deploy")
	case "start":
		return i18n.T(lang, "action.start")
	case "stop":
		return i18n.T(lang, "action.stop")
	case "restart":
		return i18n.T(lang, "action.restart")
	case "promote":
		return i18n.T(lang, "action.promote")
	case "rescan":
		return i18n.T(lang, "action.rescan")
	case "add_node":
		return i18n.T(lang, "action.add_node")
	case "remove_node":
		return i18n.T(lang, "action.remove_node")
	}
	return a
}

// IsGroupReplication melaporkan apakah cluster bertipe group replication.
func (c *Cluster) IsGroupReplication() bool { return c.Type == TypeGroupReplication }

// IsReplication melaporkan apakah cluster bertipe replication.
func (c *Cluster) IsReplication() bool { return c.Type == TypeReplication }

// IsSinglePrimary melaporkan apakah GR single-primary.
func (c *Cluster) IsSinglePrimary() bool {
	return c.IsGroupReplication() && c.Topology == TopologySinglePrimary
}

// OnlineCount menghitung node online.
func (c *Cluster) OnlineCount() int {
	n := 0
	for _, nd := range c.Nodes {
		if nd.Status == NodeOnline {
			n++
		}
	}
	return n
}

// TotalCount menghitung jumlah node.
func (c *Cluster) TotalCount() int { return len(c.Nodes) }

// PrimaryNode mengembalikan node primary berdasarkan PrimaryNodeID, atau node
// dengan role primary pertama.
func (c *Cluster) PrimaryNode() *Node {
	if c.PrimaryNodeID != "" {
		for _, nd := range c.Nodes {
			if nd.ID == c.PrimaryNodeID {
				return nd
			}
		}
	}
	for _, nd := range c.Nodes {
		if nd.Role == RolePrimary {
			return nd
		}
	}
	return nil
}

// MaxLag mengembalikan lag replikasi terbesar di antara node online.
func (c *Cluster) MaxLag() float64 {
	maxLag := 0.0
	for _, nd := range c.Nodes {
		if nd.Status == NodeOnline && nd.Lag > maxLag {
			maxLag = nd.Lag
		}
	}
	return maxLag
}

// LastMetric mengembalikan titik metrik terakhir (zero value bila belum ada).
func (c *Cluster) LastMetric() MetricPoint {
	if len(c.History) == 0 {
		return MetricPoint{}
	}
	return c.History[len(c.History)-1]
}

// QPSSeries mengembalikan deret QPS untuk sparkline.
func (c *Cluster) QPSSeries() []float64 {
	return c.series(func(p MetricPoint) float64 { return float64(p.QPS) })
}

// ConnSeries mengembalikan deret koneksi.
func (c *Cluster) ConnSeries() []float64 {
	return c.series(func(p MetricPoint) float64 { return float64(p.Conn) })
}

// LagSeries mengembalikan deret lag.
func (c *Cluster) LagSeries() []float64 {
	return c.series(func(p MetricPoint) float64 { return p.Lag })
}

// CPUSeries mengembalikan deret CPU.
func (c *Cluster) CPUSeries() []float64 {
	return c.series(func(p MetricPoint) float64 { return p.CPU })
}

func (c *Cluster) series(pick func(MetricPoint) float64) []float64 {
	out := make([]float64, 0, len(c.History))
	for _, p := range c.History {
		out = append(out, pick(p))
	}
	return out
}

// NodesByRole mengembalikan semua node dengan role tertentu.
func (c *Cluster) NodesByRole(role string) []*Node {
	var out []*Node
	for _, nd := range c.Nodes {
		if nd.Role == role {
			out = append(out, nd)
		}
	}
	return out
}

// IsPrimary melaporkan apakah node adalah primary cluster (berdasarkan ID).
func (c *Cluster) IsPrimary(nd *Node) bool {
	p := c.PrimaryNode()
	return p != nil && nd != nil && p.ID == nd.ID
}

// StatusClass mengembalikan kelas Tailwind badge berdasarkan status.
func StatusClass(s string) string {
	switch s {
	case StatusHealthy, NodeOnline, JobSuccess:
		return "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
	case StatusDegraded, NodeRecovering, SeverityWarning:
		return "border-amber-500/30 bg-amber-500/10 text-amber-300"
	case StatusDeploying, JobRunning:
		return "border-sky-500/30 bg-sky-500/10 text-sky-300"
	case StatusFailed, SeverityError:
		return "border-rose-500/30 bg-rose-500/10 text-rose-300"
	}
	return "border-slate-600/50 bg-slate-700/30 text-slate-300"
}

// SeverityClass mengembalikan kelas Tailwind untuk severity event.
func SeverityClass(s string) string {
	switch s {
	case SeveritySuccess:
		return "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
	case SeverityWarning:
		return "border-amber-500/30 bg-amber-500/10 text-amber-300"
	case SeverityError:
		return "border-rose-500/30 bg-rose-500/10 text-rose-300"
	}
	return "border-sky-500/30 bg-sky-500/10 text-sky-300"
}

// LogLevelClass mengembalikan kelas warna untuk baris log.
func LogLevelClass(level string) string {
	switch level {
	case "ok", "success":
		return "text-emerald-400"
	case "warn", SeverityWarning:
		return "text-amber-400"
	case "error":
		return "text-rose-400"
	case "info":
		return "text-sky-400"
	}
	return "text-slate-400"
}

// LogLevelLabel memetakan level internal ke label tampilan.
func LogLevelLabel(level string) string {
	switch level {
	case "ok", "success":
		return "OK"
	case "warn", SeverityWarning:
		return "WARN"
	case "error":
		return "ERR"
	case "info":
		return "INFO"
	}
	return strings.ToUpper(level)
}

// Mask menyamarkan rahasia kecuali beberapa karakter terakhir.
func Mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 6 {
		return strings.Repeat("•", len(s))
	}
	return strings.Repeat("•", 8) + s[len(s)-3:]
}

// ShortID memotong ID untuk tampilan.
func ShortID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:12]
}

// String implementasi untuk %v.
func (c *Cluster) String() string {
	return fmt.Sprintf("%s (%s)", c.Name, TypeLabel(i18n.Default, c.Type))
}

// EngineOf mengembalikan mesin database cluster; state lama tanpa field engine
// dianggap MySQL agar tetap terbaca.
func EngineOf(c *Cluster) string {
	if c == nil {
		return EngineMySQL
	}
	switch c.Engine {
	case EnginePostgres:
		return EnginePostgres
	}
	// Kompatibilitas: cluster bertipe postgres_* tanpa field engine.
	if IsPostgresType(c.Type) {
		return EnginePostgres
	}
	return EngineMySQL
}

// IsPostgresType melaporkan apakah tipe cluster adalah tipe PostgreSQL.
func IsPostgresType(t string) bool {
	switch t {
	case TypePostgresStreaming, TypePostgresPatroni, TypePostgresCitus:
		return true
	}
	return false
}

// IsPostgres melaporkan apakah cluster memakai PostgreSQL.
func (c *Cluster) IsPostgres() bool { return EngineOf(c) == EnginePostgres }

// IsPostgresStreaming melaporkan apakah cluster streaming replication PostgreSQL.
func (c *Cluster) IsPostgresStreaming() bool { return c.Type == TypePostgresStreaming }

// NormalizeEngine menormalkan nama engine (default MySQL).
func NormalizeEngine(e string) string {
	if e == EnginePostgres {
		return EnginePostgres
	}
	return EngineMySQL
}

// EngineLabel mengembalikan label manusiawi untuk engine database.
func EngineLabel(lang, e string) string {
	switch NormalizeEngine(e) {
	case EnginePostgres:
		return "PostgreSQL"
	}
	return "MySQL"
}

// PostgresTypes mengembalikan daftar tipe cluster PostgreSQL yang didukung.
func PostgresTypes() []string {
	return []string{TypePostgresStreaming, TypePostgresPatroni, TypePostgresCitus}
}

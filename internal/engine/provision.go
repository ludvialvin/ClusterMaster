package engine

import (
	"context"
	"fmt"

	"github.com/clustermaster/clustermaster/internal/model"
)

// LogFn adalah fungsi logging yang dipakai provisioner.
type LogFn func(level, format string, args ...any)

// NodeSpec adalah deskripsi lengkap satu node untuk provisioner.
type NodeSpec struct {
	ClusterID   string
	ClusterName string
	NodeID      string
	NodeName    string
	Host        string
	Port        int
	ServerID    int
	Index       int
	GRPort      int
	Version     string
	Type        string
	Topology    string
	Mode        string
	Config      model.ClusterConfig
	SSH         model.SSHConfig
}

// NodeStats adalah hasil pemeriksaan kesehatan node.
type NodeStats struct {
	Online      bool
	ReplIO      string
	ReplSQL     string
	Lag         float64
	MemberState string
	GTID        string
}

// PrimaryAddr mengembalikan alamat "host:port" node ini.
func (s NodeSpec) PrimaryAddr() string { return fmt.Sprintf("%s:%d", s.Host, s.Port) }

// GRAddress mengembalikan alamat group_replication_local_address.
func (s NodeSpec) GRAddress() string { return fmt.Sprintf("%s:%d", s.Host, s.GRPort) }

// NodeSpecsToSpecs mengubah daftar node cluster menjadi []NodeSpec.
func NodeSpecs(c *model.Cluster) []NodeSpec {
	out := make([]NodeSpec, 0, len(c.Nodes))
	for i, nd := range c.Nodes {
		out = append(out, specForNode(c, nd, i))
	}
	return out
}

// specForNode membangun NodeSpec dari cluster + node.
func specForNode(c *model.Cluster, nd *model.Node, index int) NodeSpec {
	grPort := c.Config.GRPort
	if grPort == 0 {
		grPort = 33061
	}
	return NodeSpec{
		ClusterID:   c.ID,
		ClusterName: c.Name,
		NodeID:      nd.ID,
		NodeName:    nd.Name,
		Host:        nd.Host,
		Port:        nd.Port,
		ServerID:    nd.ServerID,
		Index:       index,
		GRPort:      grPort + index,
		Version:     c.Version,
		Type:        c.Type,
		Topology:    c.Topology,
		Mode:        c.Mode,
		Config:      c.Config,
		SSH:         c.SSH,
	}
}

// Provisioner adalah antarmuka operasi terhadap server MySQL.
type Provisioner interface {
	Mode() string

	// DeployNode meng-install & mengonfigurasi MySQL standalone (GTID aktif)
	// lalu menjalankan service-nya.
	DeployNode(ctx context.Context, spec NodeSpec, log LogFn) error

	// ConfigureGroup mengatur plugin & parameter Group Replication pada node.
	ConfigureGroup(ctx context.Context, spec NodeSpec, peers []NodeSpec, log LogFn) error

	// BootstrapGroup menjalankan group_replication_bootstrap_group pada node pertama.
	BootstrapGroup(ctx context.Context, spec NodeSpec, log LogFn) error

	// JoinGroup menjalankan START GROUP_REPLICATION pada node anggota.
	JoinGroup(ctx context.Context, spec NodeSpec, log LogFn) error

	// PreparePrimary membuat user replikasi pada primary.
	PreparePrimary(ctx context.Context, spec NodeSpec, log LogFn) error

	// SetupReplication mengarahkan replica ke primary dan memulai replikasi.
	SetupReplication(ctx context.Context, replica NodeSpec, primary NodeSpec, log LogFn) error

	// StartNode / StopNode / RestartNode mengendalikan service MySQL.
	StartNode(ctx context.Context, spec NodeSpec, log LogFn) error
	StopNode(ctx context.Context, spec NodeSpec, log LogFn) error
	RestartNode(ctx context.Context, spec NodeSpec, log LogFn) error

	// Promote mempromosikan node menjadi primary (switchover).
	Promote(ctx context.Context, spec NodeSpec, log LogFn) error

	// ReconfigureAsReplica mengubah primary lama menjadi replica dari primary baru.
	ReconfigureAsReplica(ctx context.Context, spec NodeSpec, primary NodeSpec, log LogFn) error

	// Rescan memeriksa status kesehatan node.
	Rescan(ctx context.Context, spec NodeSpec, log LogFn) (NodeStats, error)

	// Inspect mengembalikan info runtime node (versi, uptime, ukuran data, dsb.).
	Inspect(ctx context.Context, spec NodeSpec) (*model.ServerInfo, error)

	// ShowConfig mengembalikan variabel konfigurasi MySQL beserta nilainya.
	ShowConfig(ctx context.Context, spec NodeSpec) ([]model.ConfigItem, error)

	// ApplyConfig menerapkan variabel konfigurasi yang diubah.
	ApplyConfig(ctx context.Context, spec NodeSpec, changes map[string]string, log LogFn) error

	// RunQuery menjalankan pernyataan SQL pada node.
	RunQuery(ctx context.Context, spec NodeSpec, statement string) (*model.QueryResult, error)

	// DumpDatabase membuat dump SQL (mysqldump) dan mengembalikan path file lokal
	// di control plane, ukuran, dan checksum. Pemanggil bertanggung jawab menghapus file.
	DumpDatabase(ctx context.Context, spec NodeSpec, databases []string, log LogFn) (path string, size int64, checksum string, err error)

	// RestoreDatabase memulihkan dump SQL ke node.
	RestoreDatabase(ctx context.Context, spec NodeSpec, dumpPath string, log LogFn) error

	// UpgradeMySQL memasang versi MySQL baru pada host dan me-restart service.
	UpgradeMySQL(ctx context.Context, spec NodeSpec, version string, log LogFn) error

	// BinlogPosition mengembalikan posisi binlog (GTID terakhir dan file/pos)
	// untuk point-in-time recovery.
	BinlogPosition(ctx context.Context, spec NodeSpec) (BinlogPos, error)
}

// BinlogPos adalah posisi binlog yang dipakai untuk PITR.
type BinlogPos struct {
	GTIDExecuted string
	File         string
	Position     int64
}

// provisionerFor mengembalikan provisioner sesuai mode cluster (MySQL).
func (e *Engine) provisionerFor(mode string) Provisioner {
	if p, ok := e.provs[mode]; ok {
		return p
	}
	return e.provs[model.ModeSandbox]
}

// provisionerForCluster memilih provisioner berdasarkan mode DAN engine
// database cluster: PostgreSQL memakai implementasi PostgreSQL masing-masing.
func (e *Engine) provisionerForCluster(c *model.Cluster) Provisioner {
	if c == nil {
		return e.provisionerFor(model.ModeSandbox)
	}
	if model.EngineOf(c) == model.EnginePostgres {
		if c.Mode == model.ModeSSH {
			return e.postgresSSH
		}
		return e.postgresSandbox
	}
	return e.provisionerFor(c.Mode)
}

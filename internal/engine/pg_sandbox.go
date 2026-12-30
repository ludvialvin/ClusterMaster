// Provisioner PostgreSQL sandbox: simulasi clustering PostgreSQL tanpa server
// nyata, mengikuti pola SandboxProvisioner untuk MySQL.
package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// PostgresSandboxProvisioner mensimulasikan operasi PostgreSQL di mode sandbox.
type PostgresSandboxProvisioner struct {
	st *SandboxState
}

// NewPostgresSandboxProvisioner membuat provisioner sandbox PostgreSQL.
func NewPostgresSandboxProvisioner() *PostgresSandboxProvisioner {
	return &PostgresSandboxProvisioner{st: NewSandboxState()}
}

func (p *PostgresSandboxProvisioner) Mode() string { return model.ModeSandbox }

// step mensimulasikan satu langkah operasi dengan delay kecil.
func (p *PostgresSandboxProvisioner) step(ctx context.Context, log LogFn, level, format string, args ...any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(80 * time.Millisecond):
	}
	if log != nil {
		log(level, format, args...)
	}
	return nil
}

// PostgresStep menandai satu langkah PostgreSQL yang disimulasikan.
func (p *PostgresSandboxProvisioner) DeployNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	p.st.ResetNode(spec.NodeID)
	if err := p.step(ctx, log, "info", "Inisialisasi cluster PostgreSQL %s di %s (initdb)", spec.Version, spec.NodeName); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "Menulis postgresql.conf (port=%d, wal_level=replica)", spec.Port); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "Menulis pg_hba.conf (scram-sha-256 untuk replikasi)"); err != nil {
		return err
	}
	p.st.SetOnline(spec.NodeID)
	return p.step(ctx, log, "ok", "PostgreSQL %s siap di %s", spec.Version, spec.PrimaryAddr())
}

func (p *PostgresSandboxProvisioner) PreparePrimary(ctx context.Context, spec NodeSpec, log LogFn) error {
	role := spec.Config.ReplUser
	if role == "" {
		role = "repl"
	}
	if err := p.step(ctx, log, "info", "CREATE ROLE %s REPLICATION LOGIN", role); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Primary PostgreSQL %s siap menerima replikasi", spec.NodeName)
}

// SetupReplication mengarahkan standby via pg_basebackup + primary_conninfo.
func (p *PostgresSandboxProvisioner) SetupReplication(ctx context.Context, replica NodeSpec, primary NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "pg_basebackup -h %s -p %d -U repl -D /var/lib/postgresql/data -R",
		primary.Host, primary.Port); err != nil {
		return err
	}
	if err := p.step(ctx, log, "info", "primary_conninfo diseet pada %s", replica.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Standby %s terhubung ke primary %s (streaming replication)", replica.NodeName, primary.NodeName)
}

func (p *PostgresSandboxProvisioner) StartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "systemctl start postgresql (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOnline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s berjalan kembali", spec.NodeName)
}

func (p *PostgresSandboxProvisioner) StopNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "warn", "systemctl stop postgresql (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOffline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s dihentikan", spec.NodeName)
}

func (p *PostgresSandboxProvisioner) RestartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "systemctl restart postgresql (%s)", spec.NodeName); err != nil {
		return err
	}
	p.st.SetOnline(spec.NodeID)
	return p.step(ctx, log, "ok", "Node %s di-restart", spec.NodeName)
}

// Promote menjalankan pg_ctl promote / pg_promote pada standby.
func (p *PostgresSandboxProvisioner) Promote(ctx context.Context, spec NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "pg_ctl promote -D /var/lib/postgresql/data (%s)", spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s dipromosikan menjadi primary", spec.NodeName)
}

func (p *PostgresSandboxProvisioner) ReconfigureAsReplica(ctx context.Context, spec NodeSpec, primary NodeSpec, log LogFn) error {
	if err := p.step(ctx, log, "info", "pg_rewind --target-server=%s (%s)", primary.NodeName, spec.NodeName); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Node %s kembali menjadi standby dari %s", spec.NodeName, primary.NodeName)
}

func (p *PostgresSandboxProvisioner) Rescan(ctx context.Context, spec NodeSpec, log LogFn) (NodeStats, error) {
	if err := ctx.Err(); err != nil {
		return NodeStats{}, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return NodeStats{Online: false}, nil
	}
	return NodeStats{
		Online:      true,
		ReplIO:      "streaming",
		ReplSQL:     "applying",
		Lag:         st.lag,
		MemberState: "ONLINE",
		GTID:        st.gtid,
	}, nil
}

func (p *PostgresSandboxProvisioner) Inspect(ctx context.Context, spec NodeSpec) (*model.ServerInfo, error) {
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	return &model.ServerInfo{
		NodeID:         spec.NodeID,
		Version:        "PostgreSQL " + spec.Version,
		VersionComment: "PostgreSQL sandbox",
		Uptime:         3600,
		Source:         model.ModeSandbox,
	}, nil
}

func (p *PostgresSandboxProvisioner) ShowConfig(ctx context.Context, spec NodeSpec) ([]model.ConfigItem, error) {
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	return buildPostgresConfigItems(st.config), nil
}

func (p *PostgresSandboxProvisioner) ApplyConfig(ctx context.Context, spec NodeSpec, changes map[string]string, log LogFn) error {
	st := p.st.get(spec.NodeID)
	if !st.online {
		return errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	for name, raw := range changes {
		d, ok := PostgresConfigDefinition(name)
		if !ok {
			return errors.New(msg("err.config_var_unknown", name))
		}
		val, err := validatePostgresConfigValue(d, raw)
		if err != nil {
			return err
		}
		st.config[name] = val
		if err := p.step(ctx, log, "info", "ALTER SYSTEM SET %s = %s", name, val); err != nil {
			return err
		}
	}
	return nil
}

func (p *PostgresSandboxProvisioner) RunQuery(ctx context.Context, spec NodeSpec, statement string) (*model.QueryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st := p.st.get(spec.NodeID)
	if !st.online {
		return nil, errors.New(msg("err.node_offline_named", spec.NodeName))
	}
	return postgresSandboxRun(statement, spec)
}

func (p *PostgresSandboxProvisioner) DumpDatabase(ctx context.Context, spec NodeSpec, databases []string, log LogFn) (string, int64, string, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, "", err
	}
	if err := p.step(ctx, log, "info", "pg_dumpall --clean --if-exists > dump.sql"); err != nil {
		return "", 0, "", err
	}
	return sandboxDumpFile()
}

func (p *PostgresSandboxProvisioner) RestoreDatabase(ctx context.Context, spec NodeSpec, dumpPath string, log LogFn) error {
	if err := p.step(ctx, log, "info", "psql -f %s", dumpPath); err != nil {
		return err
	}
	return p.step(ctx, log, "ok", "Dump dipulihkan ke %s", spec.NodeName)
}

// UpgradeMySQL dipakai interface bersama; untuk PostgreSQL memakai versi PG.
func (p *PostgresSandboxProvisioner) UpgradeMySQL(ctx context.Context, spec NodeSpec, version string, log LogFn) error {
	return p.step(ctx, log, "ok", "PostgreSQL %s di %s di-upgrade ke %s", spec.NodeName, spec.Version, version)
}

func (p *PostgresSandboxProvisioner) BinlogPosition(ctx context.Context, spec NodeSpec) (BinlogPos, error) {
	st := p.st.get(spec.NodeID)
	return BinlogPos{GTIDExecuted: "0/" + fmt.Sprintf("%X", len(st.gtid)), File: "000000010000000000000001", Position: 0}, nil
}

// --- yang tidak relevan untuk PostgreSQL tetapi tetap memenuhi interface ---

func (p *PostgresSandboxProvisioner) ConfigureGroup(ctx context.Context, spec NodeSpec, peers []NodeSpec, log LogFn) error {
	return p.step(ctx, log, "info", "Patroni mendaftarkan node %s ke cluster", spec.NodeName)
}

func (p *PostgresSandboxProvisioner) BootstrapGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.step(ctx, log, "ok", "Node %s menjadi leader Patroni", spec.NodeName)
}

func (p *PostgresSandboxProvisioner) JoinGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.step(ctx, log, "ok", "Node %s bergabung ke cluster Patroni", spec.NodeName)
}

var _ Provisioner = (*PostgresSandboxProvisioner)(nil)
var _ = strings.TrimSpace

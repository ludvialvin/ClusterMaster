// Provisioner PostgreSQL mode SSH: install, konfigurasi, streaming replication,
// dan promote pada host nyata via SSH.
package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/model"
)

// PostgresSSHProvisioner mengelola PostgreSQL nyata via SSH.
type PostgresSSHProvisioner struct {
	*SSHProvisioner
}

// NewPostgresSSHProvisioner membuat provisioner PostgreSQL SSH.
func NewPostgresSSHProvisioner() *PostgresSSHProvisioner {
	return &PostgresSSHProvisioner{SSHProvisioner: NewSSHProvisioner()}
}

func (p *PostgresSSHProvisioner) Mode() string { return model.ModeSSH }

// DeployNode memasang PostgreSQL (bila perlu), menulis konfigurasi, lalu start.
func (p *PostgresSSHProvisioner) DeployNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		log("info", "Terhubung ke %s via SSH (PostgreSQL)", spec.Host)

		// Pastikan postgresql terpasang.
		out, err := p.exec(client, "command -v psql >/dev/null 2>&1 && echo present || echo absent")
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) == "absent" {
			script := `set -e
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq postgresql postgresql-contrib >/dev/null
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y -q postgresql-server postgresql-contrib >/dev/null
  postgresql-setup --initdb >/dev/null 2>&1 || true
elif command -v yum >/dev/null 2>&1; then
  yum install -y -q postgresql-server postgresql-contrib >/dev/null
  postgresql-setup --initdb >/dev/null 2>&1 || true
else
  echo "tidak ada package manager yang dikenali" >&2
  exit 1
fi`
			if out, err := p.sudo(client, script); err != nil {
				return fmt.Errorf("%s: %w: %s", msg("err.install_pg_failed"), err, out)
			}
			log("ok", "PostgreSQL terpasang di %s", spec.Host)
		}

		// Tulis konfigurasi dasar: port, wal_level, streaming replication.
		conf := fmt.Sprintf(`port = %d
listen_addresses = '*'
wal_level = replica
max_wal_senders = 10
wal_keep_size = 512MB
hot_standby = on
cluster_name = '%s'
`, spec.Port, spec.ClusterName)
		confPath := "/etc/postgresql/" + spec.Version + "/main/conf.d/clustermaster.conf"
		script := fmt.Sprintf("set -e\nmkdir -p %s\ncat > %s <<'CONF'\n%s\nCONF\nsystemctl enable --now postgresql\nsystemctl restart postgresql\n",
			dirOf(confPath), confPath, conf)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.write_pg_config"), err, out)
		}
		log("ok", "PostgreSQL %s siap di %s:%d", spec.Version, spec.Host, spec.Port)
		return nil
	})
}

// PreparePrimary membuat role replikasi pada primary PostgreSQL.
func (p *PostgresSSHProvisioner) PreparePrimary(ctx context.Context, spec NodeSpec, log LogFn) error {
	role := spec.Config.ReplUser
	if role == "" {
		role = "repl"
	}
	pw := spec.Config.ReplPassword
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		script := fmt.Sprintf(`set -e
sudo -u postgres psql -v ON_ERROR_STOP=1 -c "DO \$\$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='%s') THEN CREATE ROLE %s REPLICATION LOGIN PASSWORD '%s'; END IF; END \$\$;"
echo "host replication %s 0.0.0.0/0 scram-sha-256" >> /etc/postgresql/%s/main/pg_hba.conf
systemctl reload postgresql
`, role, role, strings.ReplaceAll(pw, "'", "''"), role, spec.Version)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.pg_repl_user"), err, out)
		}
		log("ok", "Role replikasi %s siap di primary %s", role, spec.NodeName)
		return nil
	})
}

// SetupReplication menyiapkan standby dengan pg_basebackup dan primary_conninfo.
func (p *PostgresSSHProvisioner) SetupReplication(ctx context.Context, replica NodeSpec, primary NodeSpec, log LogFn) error {
	role := replica.Config.ReplUser
	if role == "" {
		role = "repl"
	}
	return p.withClient(ctx, replica, func(client *ssh.Client) error {
		script := fmt.Sprintf(`set -e
systemctl stop postgresql || true
PGDATA=/var/lib/postgresql/%s/main
rm -rf "$PGDATA"
sudo -u postgres pg_basebackup -h %s -p %d -U %s -D "$PGDATA" -Fp -Xs -P -R
systemctl start postgresql
`, replica.Version, primary.Host, primary.Port, role)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.pg_replication"), err, out)
		}
		log("ok", "Standby %s ciplok dari primary %s", replica.NodeName, primary.NodeName)
		return nil
	})
}

// Promote menjalankan pg_ctl promote pada standby.
func (p *PostgresSSHProvisioner) Promote(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		script := fmt.Sprintf("set -e\nsudo -u postgres pg_ctl promote -D /var/lib/postgresql/%s/main || true\n", spec.Version)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.pg_promote"), err, out)
		}
		log("ok", "Node %s dipromosikan menjadi primary", spec.NodeName)
		return nil
	})
}

// ReconfigureAsReplica menjalankan pg_rewind lalu membentuk ulang standby.
func (p *PostgresSSHProvisioner) ReconfigureAsReplica(ctx context.Context, spec NodeSpec, primary NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		script := fmt.Sprintf(`set -e
sudo -u postgres pg_rewind --target-pgdata=/var/lib/postgresql/%s/main \
  --source-server="host=%s port=%d user=postgres" || true
sudo -u postgres pg_ctl -D /var/lib/postgresql/%s/main restart || true
`, spec.Version, primary.Host, primary.Port, spec.Version)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.pg_rewind"), err, out)
		}
		log("ok", "Node %s kembali menjadi standby", spec.NodeName)
		return nil
	})
}

// Rescan memeriksa status streaming replication PostgreSQL via pgsql.
func (p *PostgresSSHProvisioner) Rescan(ctx context.Context, spec NodeSpec, log LogFn) (NodeStats, error) {
	var stats NodeStats
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		inRec, err := p.pgQuery(client, spec, "SELECT pg_is_in_recovery()")
		if err != nil {
			return err
		}
		stats.Online = true
		if strings.TrimSpace(inRec) == "t" {
			stats.ReplIO = "streaming"
			stats.ReplSQL = "applying"
		}
		if lagOut, err := p.pgQuery(client, spec, "SELECT COALESCE(EXTRACT(EPOCH FROM (now() - pg_last_xact_replay_timestamp())), 0)"); err == nil {
			if lag := parseFloat(strings.TrimSpace(lagOut)); lag > 0 {
				stats.Lag = lag
			}
		}
		stats.GTID = "pg:" + strings.TrimSpace(inRec)
		return nil
	})
	if err != nil {
		stats.Online = false
	}
	return stats, err
}

// pgQuery menjalankan query PostgreSQL sebagai user postgres lewat psql.
func (p *PostgresSSHProvisioner) pgQuery(client *ssh.Client, spec NodeSpec, query string) (string, error) {
	q := strings.ReplaceAll(query, "'", `'\''`)
	return p.exec(client, fmt.Sprintf(
		"sudo -u postgres psql -t -A -v ON_ERROR_STOP=1 -c '%s'", q))
}

// Inspect mengembalikan info runtime PostgreSQL.
func (p *PostgresSSHProvisioner) Inspect(ctx context.Context, spec NodeSpec) (*model.ServerInfo, error) {
	var info *model.ServerInfo
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		ver, err := p.pgQuery(client, spec, "SHOW server_version")
		if err != nil {
			return err
		}
		info = &model.ServerInfo{
			NodeID: spec.NodeID, Version: "PostgreSQL " + strings.TrimSpace(ver),
			Source: model.ModeSSH, FetchedAt: nowFunc(),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return info, nil
}

// ShowConfig mengembalikan variabel PostgreSQL dari katalog.
func (p *PostgresSSHProvisioner) ShowConfig(ctx context.Context, spec NodeSpec) ([]model.ConfigItem, error) {
	values := map[string]string{}
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		for _, d := range postgresConfigCatalog {
			v, err := p.pgQuery(client, spec, "SHOW "+d.Name)
			if err != nil {
				continue
			}
			values[d.Name] = strings.TrimSpace(v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return buildPostgresConfigItems(values), nil
}

// ApplyConfig menerapkan perubahan dengan ALTER SYSTEM.
func (p *PostgresSSHProvisioner) ApplyConfig(ctx context.Context, spec NodeSpec, changes map[string]string, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		for name, raw := range changes {
			d, ok := PostgresConfigDefinition(name)
			if !ok {
				return errors.New(msg("err.config_var_unknown", name))
			}
			val, err := validatePostgresConfigValue(d, raw)
			if err != nil {
				return err
			}
			if _, err := p.pgQuery(client, spec, fmt.Sprintf("ALTER SYSTEM SET %s = '%s'", name, val)); err != nil {
				return err
			}
			log("info", "ALTER SYSTEM SET %s = %s", name, val)
		}
		_, err := p.pgQuery(client, spec, "SELECT pg_reload_conf()")
		return err
	})
}

// RunQuery menjalankan SQL pada node PostgreSQL.
func (p *PostgresSSHProvisioner) RunQuery(ctx context.Context, spec NodeSpec, statement string) (*model.QueryResult, error) {
	var out string
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		q := strings.ReplaceAll(statement, "'", `'\''`)
		var e error
		out, e = p.exec(client, fmt.Sprintf("sudo -u postgres psql -t -A -c '%s'", q))
		return e
	})
	if err != nil {
		return nil, err
	}
	res := &model.QueryResult{Statement: statement, NodeID: spec.NodeID, NodeName: spec.NodeName}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > 0 && lines[0] != "" {
		res.Columns = []string{"result"}
		for _, l := range lines {
			res.Rows = append(res.Rows, []string{l})
		}
		res.RowCount = len(res.Rows)
		res.Kind = "select"
	}
	return res, nil
}

// DumpDatabase membuat dump lewat pg_dumpall.
func (p *PostgresSSHProvisioner) DumpDatabase(ctx context.Context, spec NodeSpec, databases []string, log LogFn) (string, int64, string, error) {
	var out string
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		script := "sudo -u postgres pg_dumpall --clean --if-exists | gzip -c > /tmp/cm-pgdump.sql.gz"
		var e error
		out, e = p.exec(client, script)
		return e
	})
	if err != nil {
		return "", 0, "", err
	}
	_ = out
	return "", 0, "", errors.New(msg("err.pg_dump_download"))
}

// RestoreDatabase memulihkan dump PostgreSQL.
func (p *PostgresSSHProvisioner) RestoreDatabase(ctx context.Context, spec NodeSpec, dumpPath string, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		_, err := p.exec(client, "sudo -u postgres psql -v ON_ERROR_STOP=1 -f "+dumpPath)
		return err
	})
}

// UpgradeMySQL dipakai interface bersama: upgrade versi PostgreSQL paket.
func (p *PostgresSSHProvisioner) UpgradeMySQL(ctx context.Context, spec NodeSpec, version string, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		script := `set -e
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq postgresql >/dev/null
fi
systemctl restart postgresql
`
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.upgrade_install"), err, out)
		}
		log("ok", "PostgreSQL di %s diperbarui", spec.NodeName)
		return nil
	})
}

// BinlogPosition memakai posisi WAL/LSN untuk PITR PostgreSQL.
func (p *PostgresSSHProvisioner) BinlogPosition(ctx context.Context, spec NodeSpec) (BinlogPos, error) {
	var pos BinlogPos
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		lsn, err := p.pgQuery(client, spec, "SELECT pg_current_wal_lsn()")
		if err != nil {
			return err
		}
		pos.GTIDExecuted = strings.TrimSpace(lsn)
		pos.File = "wal"
		return nil
	})
	if err != nil {
		return BinlogPos{}, err
	}
	return pos, nil
}

// Group/patroni operations disederhanakan: belum didukung penuh.
func (p *PostgresSSHProvisioner) ConfigureGroup(ctx context.Context, spec NodeSpec, peers []NodeSpec, log LogFn) error {
	return errors.New(msg("err.pg_patroni_unsupported"))
}
func (p *PostgresSSHProvisioner) BootstrapGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return errors.New(msg("err.pg_patroni_unsupported"))
}
func (p *PostgresSSHProvisioner) JoinGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return errors.New(msg("err.pg_patroni_unsupported"))
}

var _ Provisioner = (*PostgresSSHProvisioner)(nil)

// dirOf mengembalikan direktori dari sebuah path.
func dirOf(p string) string {
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return "."
}

// nowFunc agar mudah diuji.
var nowFunc = func() (t time.Time) { return time.Now() }

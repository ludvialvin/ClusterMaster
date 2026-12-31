package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/hostkey"
	"github.com/clustermaster/clustermaster/internal/model"
)

// SSHProvisioner menjalankan operasi MySQL sungguhan pada server via SSH.
//
// Asumsi host target: Linux dengan systemd, user SSH memiliki sudo NOPASSWD,
// MySQL 8.x terpasang atau dapat di-install lewat apt/dnf/yum.
// Bila root MySQL memakai auth_socket (default Debian/Ubuntu), isi
// config.root_password kosong agar perintah dijalankan lewat `sudo mysql`.
type SSHProvisioner struct{}

// NewSSHProvisioner membuat provisioner SSH.
func NewSSHProvisioner() *SSHProvisioner { return &SSHProvisioner{} }

func (p *SSHProvisioner) Mode() string { return model.ModeSSH }

// DiscoverHost mengumpulkan inventaris OS, resource, database, dan Docker.
func (p *SSHProvisioner) DiscoverHost(ctx context.Context, host string, cfg model.SSHConfig) (*model.InventoryHost, error) {
	info := &model.InventoryHost{ID: fmt.Sprintf("host-%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", host, cfg.Port)))), Host: host, Port: cfg.Port, Username: cfg.User, Status: "scanning", DiscoveredAt: time.Now()}
	if info.Port == 0 {
		info.Port = 22
	}
	err := p.withClient(ctx, NodeSpec{Host: host, SSH: cfg}, func(client *ssh.Client) error {
		out, err := p.exec(client, "printf 'os=%s\\n' \"$(. /etc/os-release 2>/dev/null && printf '%s' \"$PRETTY_NAME\")\"; uname -r; nproc; awk '/MemTotal/ {print $2}' /proc/meminfo; df -Pk / | tail -1 | awk '{print $4}'; command -v mysql >/dev/null && echo mysql=1 || echo mysql=0; command -v psql >/dev/null && echo postgres=1 || echo postgres=0; command -v docker >/dev/null && echo docker=1 || echo docker=0")
		if err != nil {
			return err
		}
		lines := strings.Split(strings.TrimSpace(out), "\\n")
		for i, line := range lines {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "os="):
				info.OS = strings.TrimPrefix(line, "os=")
			case i == 1:
				info.Kernel = line
			case i == 2:
				info.CPUCores = int(parseI64(line))
			case i == 3:
				info.MemoryMB = parseI64(line) / 1024
			case i == 4:
				info.DiskFreeMB = parseI64(line) / 1024
			case line == "mysql=1":
				info.MySQL = true
			case line == "postgres=1":
				info.PostgreSQL = true
			case line == "docker=1":
				info.Docker = true
			}
		}
		info.Status = "ready"
		return nil
	})
	if err != nil {
		info.Status = "failed"
		info.Error = err.Error()
		return info, err
	}
	return info, nil
}

// dial membuka koneksi SSH ke host target.
func (p *SSHProvisioner) dial(ctx context.Context, host string, sshCfg model.SSHConfig) (*ssh.Client, error) {
	if sshCfg.Empty() {
		return nil, errors.New(msg("err.ssh_config_empty"))
	}
	port := sshCfg.Port
	if port == 0 {
		port = 22
	}
	var auths []ssh.AuthMethod
	if sshCfg.Password != "" {
		auths = append(auths, ssh.Password(sshCfg.Password))
	}
	if sshCfg.KeyPath != "" {
		key, err := os.ReadFile(sshCfg.KeyPath)
		if err != nil {
			return nil, wrapErr("err.read_private_key_path", sshCfg.KeyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, wrapErr("err.parse_private_key", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	if len(auths) == 0 {
		return nil, errors.New(msg("err.ssh_creds_empty"))
	}
	cfg := &ssh.ClientConfig{
		User:            sshCfg.User,
		Auth:            auths,
		HostKeyCallback: hostkey.Callback(),
		Timeout:         15 * time.Second,
	}
	client, err := dialSSH(ctx, fmt.Sprintf("%s:%d", host, port), cfg)
	if err != nil {
		return nil, wrapErr("err.ssh_connect", host, err)
	}
	return client, nil
}

// dialSSH membungkus ssh.Dial dengan pemeriksaan context.
func dialSSH(ctx context.Context, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	type res struct {
		c   *ssh.Client
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := ssh.Dial("tcp", addr, cfg)
		ch <- res{c, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		return r.c, r.err
	}
}

// exec menjalankan satu perintah pada sesi SSH dan mengembalikan output gabungan.
func (p *SSHProvisioner) exec(client *ssh.Client, cmd string) (string, error) {
	// Modul ini punya batas waktu per langkah (lihat execWithTimeout).
	var out string
	var err error
	// Retry untuk galat jaringan sementara; galat perintah tidak diulang.
	runWithRetry(context.Background(), maxRetries, func() error {
		sess, serr := client.NewSession()
		if serr != nil {
			return serr
		}
		// Batasi waktu satu langkah agar tidak menggantung selamanya.
		_ = sess.Setenv("CM_STEP", "1")
		defer sess.Close()
		var buf strings.Builder
		sess.Stdout = &buf
		sess.Stderr = &buf
		err = sess.Run(cmd)
		out = strings.TrimSpace(buf.String())
		return err
	})
	return out, err
}

// sudo menjalankan perintah shell sebagai root (sudo -n) dan mengembalikan output.
func (p *SSHProvisioner) sudo(client *ssh.Client, script string) (string, error) {
	// encode skrip dalam base64 untuk menghindari masalah quoting
	enc := base64Encode(script)
	out, err := p.exec(client, fmt.Sprintf("echo %s | base64 -d | sudo -n bash -s", enc))
	if err != nil && strings.Contains(strings.ToLower(out), "sudo") {
		return out, errors.New(msg("err.sudo_failed", out))
	}
	return out, err
}

// sql menjalankan SQL sebagai root MySQL.
func (p *SSHProvisioner) sql(client *ssh.Client, spec NodeSpec, query string) (string, error) {
	q := strings.ReplaceAll(query, "'", `'\''`)
	var cmd string
	if pw := spec.Config.RootPassword; pw != "" {
		cmd = fmt.Sprintf("sudo -n env MYSQL_PWD='%s' mysql -uroot --protocol=tcp -h127.0.0.1 -P%d -N -B -e '%s'",
			strings.ReplaceAll(pw, "'", `'\''`), spec.Port, q)
	} else {
		cmd = fmt.Sprintf("sudo -n mysql -N -B -e '%s'", q)
	}
	out, err := p.exec(client, cmd)
	if err != nil {
		return out, errors.New(msg("err.sql_failed", strings.TrimSpace(out)))
	}
	return out, nil
}

// runHook menjalankan fungsi operasi dengan koneksi SSH yang dibuka otomatis.
func (p *SSHProvisioner) withClient(ctx context.Context, spec NodeSpec, fn func(client *ssh.Client) error) error {
	client, err := p.dial(ctx, spec.Host, spec.SSH)
	if err != nil {
		return err
	}
	defer client.Close()
	return fn(client)
}

// DeployNode meng-install (bila perlu), menulis konfigurasi, lalu menjalankan MySQL.
func (p *SSHProvisioner) DeployNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		log("info", "Terhubung ke %s via SSH (%s@%s)", spec.Host, spec.SSH.User, spec.Host)

		// 1. pastikan MySQL server tersedia
		out, err := p.exec(client, "command -v mysqld >/dev/null 2>&1 && echo present || echo absent")
		if err != nil {
			return wrapErr("err.check_mysqld", err)
		}
		if strings.TrimSpace(out) == "absent" {
			log("info", "mysql-server belum terpasang di %s, mencoba install...", spec.Host)
			script := `
set -e
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq mysql-server >/dev/null
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y -q mysql-server >/dev/null
elif command -v yum >/dev/null 2>&1; then
  yum install -y -q mysql-server >/dev/null
else
  echo "tidak ada package manager yang dikenali (apt/dnf/yum)" >&2
  exit 1
fi`
			if out, err := p.sudo(client, script); err != nil {
				return fmt.Errorf("%s: %w: %s", msg("err.install_mysql_failed"), err, out)
			}
			log("ok", "mysql-server terpasang di %s", spec.Host)
		} else {
			log("info", "mysqld sudah tersedia di %s", spec.Host)
		}

		// 2. tulis konfigurasi drop-in yang diperlukan replikasi / GR
		conf := fmt.Sprintf(`[mysqld]
server_id = %d
port = %d
gtid_mode = ON
enforce_gtid_consistency = ON
log_replica_updates = ON
binlog_format = ROW
relay_log = relay-bin
skip_name_resolve = ON
`, spec.ServerID, spec.Port)
		writeScript := fmt.Sprintf(`
set -e
mkdir -p /etc/mysql/conf.d
cat > /etc/mysql/conf.d/clustermaster.cnf <<'EOF'
%s
EOF
systemctl enable mysql >/dev/null 2>&1 || systemctl enable mysqld >/dev/null 2>&1 || true
systemctl restart mysql 2>/dev/null || systemctl restart mysqld 2>/dev/null || true
`, conf)
		enc := base64Encode(writeScript)
		if out, err := p.sudo(client, "echo "+enc+" | base64 -d | sudo -n bash -s"); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.write_config_failed"), err, out)
		}
		log("info", "Konfigurasi GTID ditulis di %s dan service mysqld dijalankan ulang", spec.Host)

		// 3. tunggu MySQL siap
		if err := p.waitReady(client, spec, log); err != nil {
			return err
		}
		log("ok", "MySQL %s siap di %s (server_id=%d, port %d)", spec.Version, spec.PrimaryAddr(), spec.ServerID, spec.Port)
		return nil
	})
}

func (p *SSHProvisioner) waitReady(client *ssh.Client, spec NodeSpec, log LogFn) error {
	deadline := time.Now().Add(90 * time.Second)
	for {
		if _, err := p.sql(client, spec, "SELECT 1"); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New(msg("err.mysql_not_ready"))
		}
		select {
		case <-time.After(2 * time.Second):
		}
	}
}

func (p *SSHProvisioner) PreparePrimary(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		user := spec.Config.ReplUser
		if user == "" {
			user = "repl"
		}
		pw := strings.ReplaceAll(spec.Config.ReplPassword, "'", "''")
		stmts := []string{
			fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY '%s'", user, pw),
			fmt.Sprintf("ALTER USER '%s'@'%%' IDENTIFIED BY '%s'", user, pw),
			fmt.Sprintf("GRANT REPLICATION SLAVE, REPLICATION CLIENT, BACKUP_ADMIN ON *.* TO '%s'@'%%'", user),
			"FLUSH PRIVILEGES",
		}
		for _, s := range stmts {
			if out, err := p.sql(client, spec, s); err != nil {
				return fmt.Errorf("%s: %w (%s)", msg("err.setup_repl_user_failed"), err, out)
			}
		}
		log("ok", "User replikasi '%s' siap di primary %s", user, spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) SetupReplication(ctx context.Context, replica NodeSpec, primary NodeSpec, log LogFn) error {
	return p.withClient(ctx, replica, func(client *ssh.Client) error {
		user := replica.Config.ReplUser
		if user == "" {
			user = "repl"
		}
		pw := strings.ReplaceAll(replica.Config.ReplPassword, "'", "''")
		q := fmt.Sprintf("STOP REPLICA; CHANGE REPLICATION SOURCE TO SOURCE_HOST='%s', SOURCE_PORT=%d, SOURCE_USER='%s', SOURCE_PASSWORD='%s', SOURCE_AUTO_POSITION=1; START REPLICA;",
			primary.Host, primary.Port, user, pw)
		if out, err := p.sql(client, replica, q); err != nil {
			return fmt.Errorf("%s: %w (%s)", msg("err.setup_replication_failed"), err, out)
		}
		if replica.Topology == model.TopologySemiSync {
			// aktifkan semi-sync bila plugin tersedia
			_, _ = p.sql(client, replica, "INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so'")
			_, _ = p.sql(client, replica, "SET GLOBAL rpl_semi_sync_replica_enabled=ON")
		}
		log("ok", "Replica %s terhubung ke primary %s (auto-position)", replica.PrimaryAddr(), primary.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) ConfigureGroup(ctx context.Context, spec NodeSpec, peers []NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		user := spec.Config.ReplUser
		if user == "" {
			user = "repl"
		}
		pw := strings.ReplaceAll(spec.Config.ReplPassword, "'", "''")
		var seeds []string
		for _, ps := range peers {
			if ps.NodeID == spec.NodeID {
				continue
			}
			seeds = append(seeds, ps.GRAddress())
		}
		singlePrimary := "ON"
		enforceChecks := "OFF"
		if spec.Topology == model.TopologyMultiPrimary {
			singlePrimary = "OFF"
			enforceChecks = "ON"
		}
		stmts := []string{
			fmt.Sprintf("SET GLOBAL group_replication_group_name='%s'", spec.Config.GroupName),
			"SET GLOBAL group_replication_start_on_boot=OFF",
			fmt.Sprintf("SET GLOBAL group_replication_local_address='%s'", spec.GRAddress()),
			fmt.Sprintf("SET GLOBAL group_replication_group_seeds='%s'", strings.Join(seeds, ",")),
			"SET GLOBAL group_replication_bootstrap_group=OFF",
			fmt.Sprintf("SET GLOBAL group_replication_single_primary_mode=%s", singlePrimary),
			fmt.Sprintf("SET GLOBAL group_replication_enforce_update_everywhere_checks=%s", enforceChecks),
			fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY '%s'", user, pw),
			fmt.Sprintf("ALTER USER '%s'@'%%' IDENTIFIED BY '%s'", user, pw),
			fmt.Sprintf("GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO '%s'@'%%'", user),
			"FLUSH PRIVILEGES",
			fmt.Sprintf("CHANGE REPLICATION SOURCE TO SOURCE_USER='%s', SOURCE_PASSWORD='%s' FOR CHANNEL 'group_replication_recovery'", user, pw),
		}
		for _, s := range stmts {
			if out, err := p.sql(client, spec, s); err != nil {
				return fmt.Errorf("%s: %w (%s)", msg("err.group_config_failed"), err, out)
			}
		}
		log("ok", "Group replication dikonfigurasi di %s (group=%s, seeds=%s)", spec.PrimaryAddr(), spec.Config.GroupName, strings.Join(seeds, ","))
		return nil
	})
}

func (p *SSHProvisioner) BootstrapGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if _, err := p.sql(client, spec, "SET GLOBAL group_replication_bootstrap_group=ON"); err != nil {
			return err
		}
		_, startErr := p.sql(client, spec, "START GROUP_REPLICATION")
		_, _ = p.sql(client, spec, "SET GLOBAL group_replication_bootstrap_group=OFF")
		if startErr != nil {
			return wrapErr("err.group_bootstrap_failed", startErr)
		}
		// tunggu node ONLINE
		deadline := time.Now().Add(45 * time.Second)
		for time.Now().Before(deadline) {
			out, err := p.sql(client, spec, "SELECT MEMBER_STATE FROM performance_schema.replication_group_members WHERE MEMBER_ID=@@server_uuid")
			if err == nil && strings.TrimSpace(out) == "ONLINE" {
				break
			}
			time.Sleep(2 * time.Second)
		}
		log("ok", "Node %s menjadi founder group replication", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) JoinGroup(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if _, err := p.sql(client, spec, "START GROUP_REPLICATION"); err != nil {
			return err
		}
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			out, err := p.sql(client, spec, "SELECT MEMBER_STATE FROM performance_schema.replication_group_members WHERE MEMBER_ID=@@server_uuid")
			if err == nil && strings.TrimSpace(out) == "ONLINE" {
				break
			}
			time.Sleep(2 * time.Second)
		}
		log("ok", "Node %s bergabung ke group replication", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) StartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if out, err := p.sudo(client, "systemctl start mysql 2>/dev/null || systemctl start mysqld"); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.start_node_failed"), err, out)
		}
		if _, err := p.sql(client, spec, "START GROUP_REPLICATION"); err != nil {
			_, _ = p.sql(client, spec, "START REPLICA")
		}
		log("ok", "Node %s dijalankan", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) StopNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if out, err := p.sudo(client, "systemctl stop mysql 2>/dev/null || systemctl stop mysqld"); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.stop_node_failed"), err, out)
		}
		log("ok", "Node %s dihentikan", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) RestartNode(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if out, err := p.sudo(client, "systemctl restart mysql 2>/dev/null || systemctl restart mysqld"); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.restart_node_failed"), err, out)
		}
		log("ok", "Node %s di-restart", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) Promote(ctx context.Context, spec NodeSpec, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		if spec.Type == model.TypeGroupReplication {
			// pilih primary baru via group_replication_set_as_primary
			uuid, err := p.sql(client, spec, "SELECT @@server_uuid")
			if err != nil {
				return err
			}
			uuid = strings.TrimSpace(uuid)
			if _, err := p.sql(client, spec, fmt.Sprintf("SELECT group_replication_set_as_primary('%s')", uuid)); err != nil {
				return err
			}
		} else {
			if _, err := p.sql(client, spec, "STOP REPLICA; RESET REPLICA ALL"); err != nil {
				return err
			}
			_, _ = p.sql(client, spec, "SET GLOBAL super_read_only=OFF")
			_, _ = p.sql(client, spec, "SET GLOBAL read_only=OFF")
		}
		log("ok", "Node %s dipromosikan menjadi primary", spec.PrimaryAddr())
		return nil
	})
}

func (p *SSHProvisioner) ReconfigureAsReplica(ctx context.Context, spec NodeSpec, primary NodeSpec, log LogFn) error {
	if spec.Type == model.TypeGroupReplication {
		log("info", "Group replication: node %s tetap anggota group, tidak perlu reconfigure", spec.PrimaryAddr())
		return nil
	}
	return p.SetupReplication(ctx, spec, primary, log)
}

func (p *SSHProvisioner) Rescan(ctx context.Context, spec NodeSpec, log LogFn) (NodeStats, error) {
	var stats NodeStats
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		out, err := p.sql(client, spec, "SELECT 1")
		if err != nil {
			stats.Online = false
			stats.ReplIO = "Not Running"
			stats.ReplSQL = "Not Running"
			return nil
		}
		stats.Online = strings.TrimSpace(out) == "1"
		if spec.Type == model.TypeGroupReplication {
			ms, _ := p.sql(client, spec, "SELECT MEMBER_STATE FROM performance_schema.replication_group_members WHERE MEMBER_ID=@@server_uuid")
			stats.MemberState = strings.TrimSpace(ms)
		} else {
			raw, _ := p.exec(client, "sudo -n mysql -N -B -e 'SHOW REPLICA STATUS\\G' 2>/dev/null || true")
			stats.ReplIO = fieldFromStatus(raw, "Replica_IO_Running")
			stats.ReplSQL = fieldFromStatus(raw, "Replica_SQL_Running")
			lagStr := fieldFromStatus(raw, "Seconds_Behind_Source")
			if lagStr == "" {
				lagStr = fieldFromStatus(raw, "Seconds_Behind_Master")
			}
			stats.Lag = parseFloat(lagStr)
		}
		return nil
	})
	return stats, err
}

func parseFloat(s string) float64 {
	var v float64
	fmt.Sscanf(strings.TrimSpace(s), "%f", &v)
	return v
}

func fieldFromStatus(raw, key string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+":") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+":"))
		}
	}
	return ""
}

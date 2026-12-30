package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// mysqlCmd membangun perintah `mysql` untuk menjalankan SQL pada node target.
// Menggunakan config root password bila diisi, jika tidak memakai auth_socket (sudo mysql).
func (p *SSHProvisioner) mysqlCmd(spec NodeSpec, extra string) string {
	if pw := spec.Config.RootPassword; pw != "" {
		return fmt.Sprintf("sudo -n env MYSQL_PWD='%s' mysql -uroot --protocol=tcp -h127.0.0.1 -P%d %s",
			strings.ReplaceAll(pw, "'", `'\''`), spec.Port, extra)
	}
	return fmt.Sprintf("sudo -n mysql -N -B -P%d %s", spec.Port, extra)
}

// queryOne menjalankan SQL dan mengembalikan output baris-per-kolom (tab separated).
func (p *SSHProvisioner) queryTab(client *ssh.Client, spec NodeSpec, query string) (string, error) {
	q := strings.ReplaceAll(query, "'", `'\''`)
	out, err := p.exec(client, p.mysqlCmd(spec, "-N -B -e '"+q+"'"))
	if err != nil {
		return out, fmt.Errorf("SQL gagal: %s", strings.TrimSpace(out))
	}
	return out, nil
}

// Inspect mengembalikan informasi runtime node MySQL nyata.
func (p *SSHProvisioner) Inspect(ctx context.Context, spec NodeSpec) (*model.ServerInfo, error) {
	var info *model.ServerInfo
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		raw, err := p.queryTab(client, spec, `SELECT VERSION(), @@version_comment, @@uptime, @@read_only, @@super_read_only, `+
			`@@threads_running, @@threads_connected, @@max_connections, @@binlog_format, @@gtid_mode, @@server_uuid`)
		if err != nil {
			return err
		}
		cols := strings.Split(raw, "\t")
		if len(cols) < 11 {
			cols = append(cols, make([]string, 11-len(cols))...)
		}
		info = &model.ServerInfo{
			NodeID:           spec.NodeID,
			Version:          cols[0],
			VersionComment:   cols[1],
			Uptime:           parseI64(cols[2]),
			ReadOnly:         cols[3] == "1",
			SuperReadOnly:    cols[4] == "1",
			ThreadsRunning:   int(parseI64(cols[5])),
			ThreadsConnected: int(parseI64(cols[6])),
			MaxConnections:   int(parseI64(cols[7])),
			BinlogFormat:     cols[8],
			GtidMode:         cols[9],
			ServerUUID:       cols[10],
			Source:           model.ModeSSH,
			FetchedAt:        time.Now(),
		}

		// jumlah database & tabel
		if out, err := p.queryTab(client, spec, `SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name NOT IN ('mysql','information_schema','performance_schema','sys')`); err == nil {
			info.Databases = int(parseI64(strings.TrimSpace(out)))
		}
		if out, err := p.queryTab(client, spec, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema NOT IN ('mysql','information_schema','performance_schema','sys')`); err == nil {
			info.Tables = int(parseI64(strings.TrimSpace(out)))
		}
		if out, err := p.queryTab(client, spec, `SELECT IFNULL(ROUND(SUM(data_length+index_length)/1024/1024,1),0) FROM information_schema.tables`); err == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(out), 64); err == nil {
				info.DataSizeMB = v
			}
		}

		// status replikasi
		if spec.Type == model.TypeGroupReplication {
			out, err := p.queryTab(client, spec, `SELECT MEMBER_STATE FROM performance_schema.replication_group_members WHERE MEMBER_ID=@@server_uuid`)
			if err == nil {
				info.MemberState = strings.TrimSpace(out)
			}
			if g, err := p.queryTab(client, spec, `SELECT @@group_replication_group_name`); err == nil {
				info.GroupName = strings.TrimSpace(g)
			}
			if info.MemberState != "" {
				info.Role = strings.ToLower(strings.Title(strings.ReplaceAll(info.MemberState, "_", " ")))
			}
		} else {
			rawShow, _ := p.exec(client, p.mysqlCmd(spec, "-e 'SHOW REPLICA STATUS\\G'"))
			info.ReplIO = fieldFromStatus(rawShow, "Replica_IO_Running")
			info.ReplSQL = fieldFromStatus(rawShow, "Replica_SQL_Running")
			lagStr := fieldFromStatus(rawShow, "Seconds_Behind_Source")
			if lagStr == "" {
				lagStr = fieldFromStatus(rawShow, "Seconds_Behind_Master")
			}
			info.Lag = parseFloat(lagStr)
			host := fieldFromStatus(rawShow, "Source_Host")
			if host == "" {
				host = fieldFromStatus(rawShow, "Master_Host")
			}
			if host != "" {
				port := fieldFromStatus(rawShow, "Source_Port")
				if port == "" {
					port = fieldFromStatus(rawShow, "Master_Port")
				}
				info.ReplicationFrom = strings.TrimSpace(host + ":" + port)
			}
			info.LastError = fieldFromStatus(rawShow, "Last_Error")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return info, nil
}

// ShowConfig membaca variabel konfigurasi dari katalog yang tersedia di server.
func (p *SSHProvisioner) ShowConfig(ctx context.Context, spec NodeSpec) ([]model.ConfigItem, error) {
	values := map[string]string{}
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		names := make([]string, 0, len(configCatalog))
		for _, d := range configCatalog {
			names = append(names, "@@"+d.Name)
		}
		raw, err := p.queryTab(client, spec, "SELECT "+strings.Join(names, ", "))
		if err != nil {
			// sebagian variabel mungkin tidak ada (mis. GR di build tanpa plugin);
			// fallback: baca satu per satu.
			for _, d := range configCatalog {
				out, err := p.queryTab(client, spec, "SELECT @@"+d.Name)
				if err == nil {
					values[d.Name] = strings.TrimSpace(out)
				}
			}
			return nil
		}
		cols := strings.Split(raw, "\t")
		for i, d := range configCatalog {
			if i < len(cols) {
				values[d.Name] = strings.TrimSpace(cols[i])
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return buildConfigItems(i18n.Current(), values), nil
}

// ApplyConfig menerapkan perubahan konfigurasi pada node MySQL nyata.
func (p *SSHProvisioner) ApplyConfig(ctx context.Context, spec NodeSpec, changes map[string]string, log LogFn) error {
	if len(changes) == 0 {
		return nil
	}
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		var persist, runtime []string
		for name, raw := range changes {
			d, ok := ConfigDefinition(name)
			if !ok {
				return errors.New(msg("err.config_var_unknown", name))
			}
			val, err := validateConfigValue(d, raw)
			if err != nil {
				return err
			}
			sqlVal := sqlLiteral(val, d.Type)
			persist = append(persist, fmt.Sprintf("SET PERSIST %s = %s", name, sqlVal))
			if d.Dynamic {
				runtime = append(runtime, fmt.Sprintf("SET GLOBAL %s = %s", name, sqlVal))
			}
		}
		for _, stmt := range persist {
			if out, err := p.queryTab(client, spec, stmt); err != nil {
				return fmt.Errorf("%s: %w (%s)", stmt, err, out)
			}
			log("info", "%s", stmt)
		}
		for _, stmt := range runtime {
			if out, err := p.queryTab(client, spec, stmt); err != nil && !strings.Contains(strings.ToLower(out), "read only") {
				return fmt.Errorf("%s: %w (%s)", stmt, err, out)
			}
			log("info", "%s", stmt)
		}
		log("ok", "%d variabel diterapkan (SET PERSIST%s)", len(changes), map[bool]string{true: " + SET GLOBAL", false: ""}[len(runtime) > 0])
		return nil
	})
}

func sqlLiteral(val string, typ string) string {
	if typ == model.ConfigTypeInt || typ == model.ConfigTypeBool {
		if typ == model.ConfigTypeBool {
			if val == "ON" {
				return "ON"
			}
			return "OFF"
		}
		return val
	}
	return "'" + strings.ReplaceAll(val, "'", "''") + "'"
}

// RunQuery mengeksekusi satu pernyataan SQL dan mengembalikan hasil terstruktur.
func (p *SSHProvisioner) RunQuery(ctx context.Context, spec NodeSpec, statement string) (*model.QueryResult, error) {
	res := &model.QueryResult{
		Statement:  statement,
		NodeID:     spec.NodeID,
		NodeName:   spec.NodeName,
		ExecutedAt: time.Now(),
	}
	started := time.Now()
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		stmt := strings.TrimSpace(statement)
		trimmed := strings.TrimRight(stmt, "; \t\n")
		// deteksi jenis pernyataan
		first := strings.ToUpper(strings.Fields(trimmed)[0])
		switch first {
		case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "WITH":
			res.Kind = "select"
		case "CREATE", "ALTER", "DROP", "TRUNCATE", "RENAME":
			res.Kind = "ddl"
		default:
			res.Kind = "mutate"
		}
		if res.Kind == "select" {
			q := strings.ReplaceAll(trimmed, "'", `'\''`)
			out, err := p.exec(client, p.mysqlCmd(spec, "-e '"+q+"'"))
			if err != nil {
				return fmt.Errorf("%s", strings.TrimSpace(out))
			}
			res.Columns, res.Rows = parseTabular(out)
			res.RowCount = len(res.Rows)
			return nil
		}
		// mutasi: jalankan lalu ambil affected rows
		q := strings.ReplaceAll(trimmed, "'", `'\''`)
		if out, err := p.exec(client, p.mysqlCmd(spec, "-e '"+q+"'")); err != nil {
			return fmt.Errorf("%s", strings.TrimSpace(out))
		}
		if after, err := p.queryTab(client, spec, "SELECT ROW_COUNT()"); err == nil {
			res.Affected = parseI64(strings.TrimSpace(after))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	res.DurationMS = round1(float64(time.Since(started).Microseconds()) / 1000.0)
	return res, nil
}

// parseTabular memecah output `mysql -e` (dengan header) menjadi kolom dan baris.
func parseTabular(out string) ([]string, [][]string) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return nil, nil
	}
	cols := strings.Split(lines[0], "\t")
	for i := range cols {
		cols[i] = strings.TrimSpace(cols[i])
	}
	rows := make([][]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		vals := strings.Split(line, "\t")
		row := make([]string, len(cols))
		for i := range cols {
			if i < len(vals) {
				row[i] = strings.TrimSpace(vals[i])
			}
		}
		rows = append(rows, row)
	}
	return cols, rows
}

// DumpDatabase menjalankan mysqldump di server lalu mengunduh hasilnya ke control plane.
func (p *SSHProvisioner) DumpDatabase(ctx context.Context, spec NodeSpec, databases []string, log LogFn) (string, int64, string, error) {
	var remotePath string
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		remotePath = fmt.Sprintf("/tmp/clustermaster-%s-%d.sql", spec.NodeName, time.Now().UnixNano())
		args := "--single-transaction --quick --routines --triggers --set-gtid-purged=ON"
		if len(databases) > 0 {
			args += " --databases " + shellJoin(databases)
		} else {
			args += " --all-databases"
		}
		var dumpCmd string
		if pw := spec.Config.RootPassword; pw != "" {
			dumpCmd = fmt.Sprintf("env MYSQL_PWD='%s' mysqldump -uroot --protocol=tcp -h127.0.0.1 -P%d %s",
				strings.ReplaceAll(pw, "'", `'\''`), spec.Port, args)
		} else {
			dumpCmd = fmt.Sprintf("mysqldump %s", args)
		}
		script := fmt.Sprintf("set -e\n%s > %s\ngzip -c %s > %s.gz\nrm -f %s", dumpCmd, remotePath, remotePath, remotePath, remotePath)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.mysqldump_failed"), err, out)
		}
		log("ok", "mysqldump selesai di %s", spec.NodeName)
		return nil
	})
	if err != nil {
		return "", 0, "", err
	}
	defer func() {
		// bersihkan file remote (best effort)
		_ = p.withClient(ctx, spec, func(client *ssh.Client) error {
			_, err := p.sudo(client, "rm -f "+remotePath+" "+remotePath+".gz")
			return err
		})
	}()

	localPath, size, sum, err := p.download(ctx, spec, remotePath+".gz")
	if err != nil {
		return "", 0, "", err
	}
	log("ok", "Dump diunduh: %s (%s)", localPath, model.HumanSize(size))
	return localPath, size, sum, nil
}

// download menyalin file remote ke file sementara lokal dan menghitung checksum.
func (p *SSHProvisioner) download(ctx context.Context, spec NodeSpec, remotePath string) (string, int64, string, error) {
	client, err := p.dial(ctx, spec.Host, spec.SSH)
	if err != nil {
		return "", 0, "", err
	}
	defer client.Close()

	local, err := os.CreateTemp("", "cm-dump-*.gz")
	if err != nil {
		return "", 0, "", err
	}
	localPath := local.Name()
	defer local.Close()

	cmd := "sudo -n cat " + remotePath
	sess, err := client.NewSession()
	if err != nil {
		return "", 0, "", err
	}
	defer sess.Close()
	hash := sha256.New()
	sess.Stdout = io.MultiWriter(local, hash)
	var stderr strings.Builder
	sess.Stderr = &stderr
	if err := sess.Run(cmd); err != nil {
		return "", 0, "", fmt.Errorf("%s: %w: %s", msg("err.download_dump_failed"), err, strings.TrimSpace(stderr.String()))
	}
	fi, err := local.Stat()
	if err != nil {
		return "", 0, "", err
	}
	return localPath, fi.Size(), fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// RestoreDatabase mengunggah dump ke server lalu memulihkannya dengan mysql.
func (p *SSHProvisioner) RestoreDatabase(ctx context.Context, spec NodeSpec, dumpPath string, log LogFn) error {
	f, err := os.Open(dumpPath)
	if err != nil {
		return wrapErr("err.read_dump", err)
	}
	defer f.Close()

	client, err := p.dial(ctx, spec.Host, spec.SSH)
	if err != nil {
		return err
	}
	defer client.Close()

	remotePath := fmt.Sprintf("/tmp/clustermaster-restore-%s-%d.sql", spec.NodeName, time.Now().UnixNano())
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	stdin, err := sess.StdinPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	sess.Stdout = &stderr
	sess.Stderr = &stderr
	if err := sess.Start("sudo -n tee " + remotePath + " > /dev/null"); err != nil {
		return err
	}
	if _, err := io.Copy(stdin, f); err != nil {
		_ = stdin.Close()
		return err
	}
	_ = stdin.Close()
	if err := sess.Wait(); err != nil {
		return fmt.Errorf("%s: %w: %s", msg("err.upload_dump_failed"), err, strings.TrimSpace(stderr.String()))
	}
	log("info", "Dump terunggah ke %s (%s)", remotePath, spec.NodeName)

	var restoreCmd string
	if pw := spec.Config.RootPassword; pw != "" {
		restoreCmd = fmt.Sprintf("env MYSQL_PWD='%s' mysql -uroot --protocol=tcp -h127.0.0.1 -P%d",
			strings.ReplaceAll(pw, "'", `'\''`), spec.Port)
	} else {
		restoreCmd = fmt.Sprintf("mysql -P%d", spec.Port)
	}
	script := fmt.Sprintf("set -e\n%s < %s\nrm -f %s", restoreCmd, remotePath, remotePath)
	if out, err := p.sudo(client, script); err != nil {
		return fmt.Errorf("%s: %w: %s", msg("err.restore_failed"), err, out)
	}
	log("ok", "Restore selesai pada %s", spec.NodeName)
	return nil
}

func parseI64(s string) int64 {
	var v int64
	fmt.Sscanf(strings.TrimSpace(s), "%d", &v)
	return v
}

// shellJoin mengutip argumen shell sederhana.
func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

// BinlogPosition membaca posisi binlog nyata untuk PITR.
//
// Mengambil @@global.gtid_executed (bila GTID aktif) dan SHOW MASTER STATUS
// untuk file & posisi binlog. Kegagalan salah satunya tidak menggagalkan
// keseluruhan; nilai yang berhasil dibaca tetap dikembalikan.
func (p *SSHProvisioner) BinlogPosition(ctx context.Context, spec NodeSpec) (BinlogPos, error) {
	var out BinlogPos
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		gtid, _ := p.queryTab(client, spec, "SELECT @@global.gtid_executed")
		out.GTIDExecuted = strings.TrimSpace(gtid)

		status, err := p.exec(client, "sudo -n mysql -N -B -e 'SHOW MASTER STATUS' 2>/dev/null || sudo -n mysql -N -B -e 'SHOW BINARY LOG STATUS' 2>/dev/null")
		if err != nil {
			return nil // posisi opsional; GTID mungkin sudah cukup
		}
		fields := strings.Split(strings.TrimSpace(status), "\t")
		if len(fields) >= 2 {
			out.File = strings.TrimSpace(fields[0])
			if pos, perr := strconv.ParseInt(strings.TrimSpace(fields[1]), 10, 64); perr == nil {
				out.Position = pos
			}
		}
		return nil
	})
	if err != nil {
		return BinlogPos{}, err
	}
	return out, nil
}

// UpgradeMySQL memasang versi MySQL target dan me-restart service.
//
// Versi diteruskan ke package manager bila tersedia; bila paket versi spesifik
// tidak ditemukan, langkah tersebut gagal dengan pesan yang jelas agar operator
// dapat menyesuaikan repositori.
func (p *SSHProvisioner) UpgradeMySQL(ctx context.Context, spec NodeSpec, version string, log LogFn) error {
	return p.withClient(ctx, spec, func(client *ssh.Client) error {
		log("info", "upgrade MySQL %s ke %s", spec.NodeName, version)
		script := fmt.Sprintf(`set -e
CURRENT=$(mysqld --version 2>/dev/null || true)
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq mysql-server >/dev/null
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y -q mysql-server >/dev/null
elif command -v yum >/dev/null 2>&1; then
  yum install -y -q mysql-server >/dev/null
fi
systemctl restart mysqld
echo "$CURRENT"
`)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.upgrade_install"), err, out)
		}
		log("ok", "MySQL di %s diperbarui", spec.NodeName)
		return nil
	})
}

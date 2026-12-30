// Physical backup memakai Percona XtraBackup untuk dataset besar.
package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/model"
)

// xtrabackupAvailableScript memeriksa apakah xtrabackup terpasang.
const xtrabackupAvailableScript = `command -v xtrabackup >/dev/null 2>&1 && echo yes || echo no`

// dumpPhysical menjalankan xtrabackup pada node lalu mengirim arsipnya ke
// control plane. Mengembalikan path file lokal, ukuran, dan checksum.
//
// Berbeda dengan mysqldump yang menghasilkan SQL, hasilnya adalah direktori
// backup fisik yang dipadatkan menjadi .tar.gz. Restore fisik memerlukan
// langkah prepare tersendiri dan sengaja tidak diotomatiskan di sini.
func (p *SSHProvisioner) dumpPhysical(ctx context.Context, spec NodeSpec, log LogFn) (string, int64, string, error) {
	var remotePath string
	err := p.withClient(ctx, spec, func(client *ssh.Client) error {
		if out, err := p.sudo(client, xtrabackupAvailableScript); err == nil &&
			strings.TrimSpace(out) != "yes" {
			return fmt.Errorf("%s", msg("err.xtrabackup_missing"))
		}
		stamp := time.Now().UnixNano()
		dir := fmt.Sprintf("/tmp/clustermaster-xtrabackup-%s-%d", spec.NodeName, stamp)
		remotePath = dir + ".tar.gz"

		auth := ""
		if pw := spec.Config.RootPassword; pw != "" {
			auth = fmt.Sprintf(" --password='%s'", strings.ReplaceAll(pw, "'", `'\''`))
		}
		script := fmt.Sprintf(`set -e
xtrabackup --backup --target-dir=%s --user=root --host=127.0.0.1 --port=%d%s --stream=tar 2>/tmp/xb.log | gzip > %s
rm -rf %s
`, dir, spec.Port, auth, remotePath, dir)
		if out, err := p.sudo(client, script); err != nil {
			return fmt.Errorf("%s: %w: %s", msg("err.xtrabackup_failed"), err, out)
		}
		log("ok", "xtrabackup selesai di %s", spec.NodeName)
		return nil
	})
	if err != nil {
		return "", 0, "", err
	}
	defer func() {
		_ = p.withClient(ctx, spec, func(client *ssh.Client) error {
			_, err := p.sudo(client, "rm -f "+remotePath)
			return err
		})
	}()
	return p.download(ctx, spec, remotePath)
}

var _ = model.Backup{}

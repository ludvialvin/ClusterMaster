package engine

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/hostkey"
	"github.com/clustermaster/clustermaster/internal/model"
)

// sftpUpload mengirim dump ke server SFTP.
func sftpUpload(t *model.BackupTarget, localPath, fileName string, log LogFn) (string, error) {
	if t.Host == "" || t.User == "" {
		return "", errors.New(msg("err.sftp_host_user_required"))
	}
	port := t.Port
	if port == 0 {
		port = 22
	}
	var auths []ssh.AuthMethod
	if t.Password != "" {
		auths = append(auths, ssh.Password(t.Password))
	}
	if t.KeyPath != "" {
		key, err := os.ReadFile(t.KeyPath)
		if err != nil {
			return "", wrapErr("err.read_private_key", err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return "", wrapErr("err.parse_private_key", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	if len(auths) == 0 {
		return "", errors.New(msg("err.sftp_auth_required"))
	}
	cfg := &ssh.ClientConfig{
		User:            t.User,
		Auth:            auths,
		HostKeyCallback: hostkey.Callback(),
		Timeout:         20 * time.Second,
	}
	client, err := ssh.Dial("tcp", fmt.Sprintf("%s:%d", t.Host, port), cfg)
	if err != nil {
		return "", wrapErr("err.sftp_connect", err)
	}
	defer client.Close()

	sc, err := sftp.NewClient(client)
	if err != nil {
		return "", wrapErr("err.sftp_session", err)
	}
	defer sc.Close()

	dir := strings.TrimSpace(t.Dir)
	if dir == "" {
		dir = "/backup"
	}
	if err := sc.MkdirAll(dir); err != nil {
		// sebagian SFTP tidak mengizinkan mkdir di root; abaikan bila direktori sudah ada
		if _, statErr := sc.Stat(dir); statErr != nil {
			return "", wrapErr("err.sftp_mkdir", dir, err)
		}
	}
	remote := path.Join(dir, fileName)
	dst, err := sc.Create(remote)
	if err != nil {
		return "", wrapErr("err.sftp_create", err)
	}
	src, err := os.Open(localPath)
	if err != nil {
		dst.Close()
		return "", err
	}
	defer src.Close()
	n, err := dst.ReadFrom(src)
	if err != nil {
		dst.Close()
		return "", wrapErr("err.sftp_upload", err)
	}
	if err := dst.Close(); err != nil {
		return "", err
	}
	loc := fmt.Sprintf("%s@%s:%s", t.User, t.Host, remote)
	log("ok", "Backup tersimpan di %s (%s)", loc, model.HumanSize(n))
	return loc, nil
}

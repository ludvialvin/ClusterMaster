// Unduh backup dari target S3 dan SFTP untuk proses restore.
package engine

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/clustermaster/clustermaster/internal/hostkey"
	"github.com/clustermaster/clustermaster/internal/model"
)

// s3Location adalah hasil parsing lokasi aman S3.
type s3Location struct {
	endpoint string
	bucket   string
	key      string
}

// parseS3Location memecah lokasi hasil upload S3 menjadi endpoint, bucket, dan key.
// Mendukung dua bentuk:
//
//	s3://bucket/key
//	https://endpoint/bucket/key
func parseS3Location(t *model.BackupTarget, location string) s3Location {
	loc := strings.TrimSpace(location)
	if strings.HasPrefix(loc, "s3://") {
		rest := strings.TrimPrefix(loc, "s3://")
		parts := strings.SplitN(rest, "/", 2)
		bucket := parts[0]
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}
		return s3Location{endpoint: strings.TrimRight(t.Endpoint, "/"), bucket: bucket, key: key}
	}
	// Bentuk endpoint kustom: <endpoint>/<bucket>/<key>
	ep := strings.TrimRight(t.Endpoint, "/")
	if ep != "" && strings.HasPrefix(loc, ep) {
		rest := strings.TrimPrefix(strings.TrimPrefix(loc, ep), "/")
		parts := strings.SplitN(rest, "/", 2)
		bucket := parts[0]
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}
		return s3Location{endpoint: ep, bucket: bucket, key: key}
	}
	return s3Location{endpoint: ep, bucket: t.Bucket, key: loc}
}

// s3Download mengunduh objek S3 ke file lokal sementara dan mengembalikan
// path-nya. Pemanggil bertanggung jawab menghapus file tersebut.
func s3Download(t *model.BackupTarget, location string, log LogFn) (string, error) {
	if strings.TrimSpace(t.Bucket) == "" {
		return "", errors.New(msg("err.s3_bucket_empty"))
	}
	if t.AccessKey == "" || t.SecretKey == "" {
		return "", errors.New(msg("err.s3_keys_empty"))
	}
	parsed := parseS3Location(t, location)
	bucket := parsed.bucket
	if bucket == "" {
		bucket = t.Bucket
	}
	key := parsed.key
	if bucket == "" || key == "" {
		return "", errors.New(msg("err.s3_restore_location"))
	}
	region := t.Region
	if region == "" {
		region = "us-east-1"
	}
	endpoint := parsed.endpoint
	pathStyle := true
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://s3.%s.amazonaws.com", region)
		pathStyle = false
	}

	var host, canonicalURI string
	if pathStyle {
		host = strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")
		canonicalURI = "/" + bucket + "/" + uriEncodePath(key)
	} else {
		host = bucket + "." + strings.TrimPrefix(endpoint, "https://")
		canonicalURI = "/" + uriEncodePath(key)
	}

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := "UNSIGNED-PAYLOAD"

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		"GET", canonicalURI, "", canonicalHeaders, signedHeaders, payloadHash,
	}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	kDate := hmacSHA256([]byte("AWS4"+t.SecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := fmt.Sprintf("%x", hmacSHA256(kSigning, stringToSign))
	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		t.AccessKey, scope, signedHeaders, signature)

	req, err := http.NewRequest(http.MethodGet, endpoint+canonicalURI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Host", host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("Authorization", auth)

	client := &http.Client{Timeout: 30 * time.Minute}
	if log != nil {
		log("info", msg("log.s3_downloading"), bucket, key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", wrapErr("err.s3_download", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", errors.New(msg("err.s3_download_status", resp.StatusCode, strings.TrimSpace(string(body))))
	}

	tmp, err := os.CreateTemp("", "cm-restore-*.sql.gz")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(name)
		return "", wrapErr("err.s3_download", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if log != nil {
		log("ok", msg("log.s3_downloaded"), name)
	}
	return name, nil
}

// sftpFilename mengekstrak path remote dari lokasi hasil upload SFTP
// berbentuk "user@host:/absolute/path".
func sftpFilename(location string) string {
	loc := strings.TrimSpace(location)
	if idx := strings.Index(loc, ":"); idx >= 0 {
		rest := loc[idx+1:]
		if rest != "" {
			return rest
		}
	}
	return ""
}

// sftpDownload mengunduh file dari server SFTP ke file lokal sementara.
func sftpDownload(t *model.BackupTarget, location string, log LogFn) (string, error) {
	if t.Host == "" || t.User == "" {
		return "", errors.New(msg("err.sftp_host_user_required"))
	}
	remote := sftpFilename(location)
	if remote == "" {
		remote = path.Join(strings.TrimSpace(t.Dir), path.Base(location))
	}
	if remote == "" {
		return "", errors.New(msg("err.sftp_restore_location"))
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

	if log != nil {
		log("info", msg("log.sftp_downloading"), remote)
	}
	src, err := sc.Open(remote)
	if err != nil {
		return "", wrapErr("err.sftp_open", err)
	}
	defer src.Close()

	tmp, err := os.CreateTemp("", "cm-restore-*.sql.gz")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		os.Remove(name)
		return "", wrapErr("err.sftp_download", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if log != nil {
		log("ok", msg("log.sftp_downloaded"), name)
	}
	return name, nil
}

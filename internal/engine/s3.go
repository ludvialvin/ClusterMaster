package engine

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// s3Upload mengunggah file ke object storage kompatibel S3 memakai AWS Signature V4.
// Mendukung AWS, MinIO, Wasabi, dan layanan lain dengan endpoint kustom.
func s3Upload(t *model.BackupTarget, localPath, fileName string, log LogFn) (string, error) {
	if strings.TrimSpace(t.Bucket) == "" {
		return "", errors.New(msg("err.s3_bucket_empty"))
	}
	if t.AccessKey == "" || t.SecretKey == "" {
		return "", errors.New(msg("err.s3_keys_empty"))
	}
	region := t.Region
	if region == "" {
		region = "us-east-1"
	}
	endpoint := strings.TrimRight(t.Endpoint, "/")
	pathStyle := true
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://s3.%s.amazonaws.com", region)
		pathStyle = false
	}

	key := strings.Trim(strings.TrimSpace(t.Prefix), "/")
	if key != "" {
		key += "/"
	}
	key += fileName

	var host, canonicalURI string
	if pathStyle {
		// endpoint kustom: host dari endpoint, path berisi bucket
		host = strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")
		canonicalURI = "/" + t.Bucket + "/" + uriEncodePath(key)
	} else {
		host = t.Bucket + "." + strings.TrimPrefix(endpoint, "https://")
		canonicalURI = "/" + uriEncodePath(key)
	}

	f, err := os.Open(localPath)
	if err != nil {
		return "", wrapErr("err.open_dump", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := "UNSIGNED-PAYLOAD"

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		"PUT",
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+t.SecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		t.AccessKey, scope, signedHeaders, signature)

	req, err := http.NewRequest(http.MethodPut, endpoint+canonicalURI, f)
	if err != nil {
		return "", err
	}
	req.ContentLength = fi.Size()
	req.Header.Set("Host", host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/octet-stream")

	client := &http.Client{Timeout: 15 * time.Minute}
	log("info", "Mengunggah %s ke s3://%s/%s", model.HumanSize(fi.Size()), t.Bucket, key)
	resp, err := client.Do(req)
	if err != nil {
		return "", wrapErr("err.s3_upload", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", errors.New(msg("err.s3_upload_status", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	loc := ""
	if t.Endpoint != "" {
		loc = t.Endpoint + "/" + t.Bucket + "/" + key
	} else {
		loc = fmt.Sprintf("s3://%s/%s", t.Bucket, key)
	}
	log("ok", "Backup tersimpan di %s", loc)
	return loc, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// uriEncodePath mengenkode path S3 sesuai aturan SigV4 (slash tidak dienkode).
func uriEncodePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = uriEncode(part)
	}
	return strings.Join(parts, "/")
}

func uriEncode(s string) string {
	var buf bytes.Buffer
	for _, b := range []byte(s) {
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
			b == '-' || b == '_' || b == '.' || b == '~' {
			buf.WriteByte(b)
		} else {
			fmt.Fprintf(&buf, "%%%02X", b)
		}
	}
	return buf.String()
}

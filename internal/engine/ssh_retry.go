// Timeout per langkah dan retry untuk operasi SSH.
package engine

import (
	"context"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// stepTimeout adalah batas waktu bawaan satu perintah SSH.
const stepTimeout = 60 * time.Second

// maxRetries adalah jumlah percobaan ulang bawaan untuk operasi idempoten.
const maxRetries = 3

// retryableError melaporkan apakah error jaringan sementara layak dicoba ulang.
// Galat aplikasi (mis. SQL salah, sudo ditolak) tidak diulang.
func retryableError(err error) bool {
	if err == nil {
		return false
	}
	if err == context.DeadlineExceeded || err == context.Canceled {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, kw := range []string{
		"connection refused", "connection reset", "i/o timeout", "broken pipe",
		"no route to host", "temporary failure", "eof",
	} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// runWithRetry menjalankan fn dengan retry untuk error yang sifatnya sementara.
// Backoff sederhana: 1s, 2s, 4s.
func runWithRetry(ctx context.Context, attempts int, fn func() error) error {
	if attempts < 1 {
		attempts = 1
	}
	var err error
	delay := time.Second
	for i := 0; i < attempts; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = fn()
		if err == nil {
			return nil
		}
		if !retryableError(err) || i == attempts-1 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return err
}

// runWithTimeout menjalankan perintah SSH dengan batas waktu. Mengembalikan
// error timeout yang dapat dikenali pemanggil.
func (p *SSHProvisioner) execWithTimeout(ctx context.Context, client *ssh.Client, cmd string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = stepTimeout
	}
	type res struct {
		out string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		out, err := p.exec(client, cmd)
		ch <- res{out, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(timeout):
		return "", errStepTimeout(cmd)
	case r := <-ch:
		return r.out, r.err
	}
}

// errStepTimeout membuat error timeout untuk satu langkah SSH.
func errStepTimeout(cmd string) error {
	c := cmd
	if len(c) > 60 {
		c = c[:60] + "…"
	}
	return errors.New(msg("err.step_timeout", stepTimeout.Seconds(), strings.TrimSpace(c)))
}

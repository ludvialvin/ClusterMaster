package engine

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryableErrorClassification(t *testing.T) {
	retryable := []string{
		"dial tcp: connection refused",
		"read: connection reset by peer",
		"i/o timeout",
		"write: broken pipe",
		"unexpected EOF",
	}
	for _, msg := range retryable {
		if !retryableError(errors.New(msg)) {
			t.Errorf("%q seharusnya retryable", msg)
		}
	}
	notRetryable := []string{
		"sudo: a password is required",
		"ERROR 1045 (28000): Access denied",
		"mysqldump: command not found",
		"invalid syntax",
	}
	for _, msg := range notRetryable {
		if retryableError(errors.New(msg)) {
			t.Errorf("%q tidak boleh retryable", msg)
		}
	}
	if retryableError(nil) {
		t.Error("nil tidak boleh retryable")
	}
	if retryableError(context.DeadlineExceeded) {
		t.Error("deadline tidak diulang")
	}
}

func TestRunWithRetrySucceedsAfterFailures(t *testing.T) {
	attempts := 0
	err := runWithRetry(context.Background(), 3, func() error {
		attempts++
		if attempts < 3 {
			return errors.New("connection refused")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seharusnya sukses setelah retry: %v", err)
	}
	if attempts != 3 {
		t.Errorf("percobaan %d, ingin 3", attempts)
	}
}

func TestRunWithRetryStopsOnNonRetryable(t *testing.T) {
	attempts := 0
	err := runWithRetry(context.Background(), 5, func() error {
		attempts++
		return errors.New("sudo: a password is required")
	})
	if err == nil {
		t.Fatal("seharusnya error")
	}
	if attempts != 1 {
		t.Errorf("galat non-retryable tidak boleh diulang, percobaan=%d", attempts)
	}
}

func TestRunWithRetryExhausts(t *testing.T) {
	attempts := 0
	err := runWithRetry(context.Background(), 2, func() error {
		attempts++
		return errors.New("i/o timeout")
	})
	if err == nil {
		t.Fatal("seharusnya error setelah semua percobaan")
	}
	if attempts != 2 {
		t.Errorf("percobaan %d, ingin 2", attempts)
	}
}

func TestRunWithRetryRespectsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := runWithRetry(ctx, 5, func() error {
		return errors.New("connection refused")
	})
	if err == nil {
		t.Fatal("seharusnya error karena context berakhir")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("terlalu lama (%v); context tidak dihormati", elapsed)
	}
}

func TestErrStepTimeoutMessage(t *testing.T) {
	err := errStepTimeout("mysqldump --all-databases")
	if err == nil {
		t.Fatal("seharusnya error")
	}
	if !containsStr(err.Error(), "60") {
		t.Errorf("pesan timeout tidak menyebut batas waktu: %q", err.Error())
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

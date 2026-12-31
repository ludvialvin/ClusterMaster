// Paket auth menyediakan autentikasi pengguna sederhana: akun dengan peran
// admin/viewer dan sesi berbasis cookie.
//
// Akun disimpan di state.json bersama data lain. Password tidak pernah disimpan
// dalam bentuk polos: disimpan sebagai hash bcrypt.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Peran pengguna.
const (
	RoleAdmin  = "admin"
	RoleViewer = "viewer"
)

// Sesi berlaku selama ini sejak login terakhir (sesi diperpanjang saat aktif).
const SessionTTL = 24 * time.Hour

// User adalah satu akun pengguna.
type User struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	Role         string    `json:"role"`
	Permissions  []string  `json:"permissions,omitempty"`
	ClusterIDs   []string  `json:"cluster_ids,omitempty"`
	TenantID     string    `json:"tenant_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session adalah sesi login yang aktif.
type Session struct {
	Token       string    `json:"token"`
	Username    string    `json:"username"`
	Role        string    `json:"role"`
	Permissions []string  `json:"permissions,omitempty"`
	ClusterIDs  []string  `json:"cluster_ids,omitempty"`
	TenantID    string    `json:"tenant_id,omitempty"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// NormalizeRole menormalkan peran; nilai tak dikenal menjadi viewer (paling
// sempit haknya).
func NormalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleAdmin:
		return RoleAdmin
	case RoleViewer:
		return RoleViewer
	}
	return RoleViewer
}

// ValidRole melaporkan apakah peran dikenali.
func ValidRole(role string) bool {
	switch strings.TrimSpace(role) {
	case RoleAdmin, RoleViewer:
		return true
	}
	return false
}

// HashPassword membuat hash bcrypt untuk password.
func HashPassword(plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", errors.New("password kosong")
	}
	if len(plain) < 6 {
		return "", errors.New("password minimal 6 karakter")
	}
	// bcrypt membatasi panjang input 72 byte.
	if len(plain) > 72 {
		return "", errors.New("password maksimal 72 byte")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword memverifikasi password terhadap hash.
func CheckPassword(hash, plain string) bool {
	if hash == "" || plain == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// NewToken membuat token sesi acak (hex 32 byte).
func NewToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ValidateUsername memeriksa nama pengguna yang diperbolehkan.
func ValidateUsername(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("nama pengguna wajib diisi")
	}
	if len(name) < 3 || len(name) > 32 {
		return errors.New("nama pengguna harus 3-32 karakter")
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !ok {
			return errors.New("nama pengguna hanya boleh huruf, angka, titik, garis bawah, tanda hubung")
		}
	}
	return nil
}

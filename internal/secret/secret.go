// Package secret menyediakan enkripsi kredensial yang disimpan di state.json.
//
// Kunci diambil dari environment variable CLUSTERMASTER_SECRET_KEY (base64 32
// byte) atau, bila diisi frasa biasa, diturunkan menjadi 32 byte memakai HKDF
// ringan berbasis SHA-256. Bila kunci tidak tersedia, kredensial disimpan apa
// adanya (mode kompatibel) dan pengguna diberi peringatan lewat log — ini
// menjaga agar instance lama tidak berhenti bekerja.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// EnvKey adalah nama environment variable tempat kunci enkripsi diisi.
const EnvKey = "CLUSTERMASTER_SECRET_KEY"

// prefix menandai nilai kredensial yang sudah terenkripsi, sehingga nilai
// polos lama tetap dapat dikenali dan dienkripsi saat disimpan berikutnya.
const prefix = "enc:v1:"

// ErrNoKey menandakan kunci tidak tersedia saat enkripsi diminta.
var ErrNoKey = errors.New("kunci enkripsi tidak tersedia")

// Key adalah kunci ASCII 32 byte yang dipakai AES-256-GCM.
type Key struct {
	raw [32]byte
	ok  bool
}

// Load membaca kunci dari environment. Mengembalikan Key tanpa kunci (ok=false)
// bila CLUSTERMASTER_SECRET_KEY kosong.
func Load() (Key, error) {
	return FromString(os.Getenv(EnvKey))
}

// FromString membentuk Key dari dua bentuk:
//
//   - base64 standar yang mengurai menjadi 32 byte (dipakai langsung), atau
//   - frasa bebas, diturunkan menjadi 32 byte lewat SHA-256.
func FromString(s string) (Key, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Key{}, nil
	}
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil && len(raw) == 32 {
		var k Key
		copy(k.raw[:], raw)
		k.ok = true
		return k, nil
	}
	k := Key{raw: sha256.Sum256([]byte(s)), ok: true}
	return k, nil
}

// Available melaporkan apakah kunci sudah dimuat.
func (k Key) Available() bool { return k.ok }

// Encrypt mengenkripsi nilai polos. Nilai kosong dikembalikan kosong agar
// field omitempty tetap bekerja. Bila nilai sudah berawalan penanda enkripsi
// (sudah terenkripsi), nilai dikembalikan apa adanya agar penyimpanan berulang
// tidak mengenkripsi dua kali.
func (k Key) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if strings.HasPrefix(plain, prefix) {
		return plain, nil
	}
	if !k.ok {
		return "", ErrNoKey
	}
	block, err := aes.NewCipher(k.raw[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), nil)
	return prefix + base64.RawStdEncoding.EncodeToString(nonce) + ":" +
		base64.RawStdEncoding.EncodeToString(ct), nil
}

// Decrypt membuka nilai terenkripsi. Nilai yang tidak berawalan penanda
// dianggap polos (data lama) dan dikembalikan apa adanya — lihat IsEncrypted.
func (k Key) Decrypt(stored string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, prefix) {
		return stored, nil
	}
	if !k.ok {
		return "", ErrNoKey
	}
	rest := strings.TrimPrefix(stored, prefix)
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("format kredensial tidak dikenali")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	ct, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k.raw[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(nonce) != gcm.NonceSize() {
		return "", fmt.Errorf("nonce tidak valid")
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// IsEncrypted melaporkan apakah nilai tersimpan sudah terenkripsi.
func IsEncrypted(stored string) bool {
	return strings.HasPrefix(stored, prefix)
}

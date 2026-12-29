package secret

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	k, err := FromString("frasa-rahasia-pengembangan")
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	if !k.Available() {
		t.Fatal("kunci seharusnya tersedia")
	}

	for _, plain := range []string{"s3cr3t", "P@ssw0rd!#$%^&*()", "a", strings.Repeat("x", 500)} {
		enc, err := k.Encrypt(plain)
		if err != nil {
			t.Fatalf("Encrypt: %v", err)
		}
		if enc == plain {
			t.Errorf("nilai %q tidak berubah setelah enkripsi", plain)
		}
		if !IsEncrypted(enc) {
			t.Errorf("nilai %q tidak ditandai terenkripsi", enc)
		}
		got, err := k.Decrypt(enc)
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if got != plain {
			t.Errorf("round trip: dapat %q, ingin %q", got, plain)
		}
	}
}

func TestEncryptEmptyIsEmpty(t *testing.T) {
	k, _ := FromString("k")
	enc, err := k.Encrypt("")
	if err != nil || enc != "" {
		t.Fatalf("nilai kosong: %q %v", enc, err)
	}
	// Nilai kosong tidak boleh gagal saat didekripsi.
	if got, err := k.Decrypt(""); err != nil || got != "" {
		t.Fatalf("dekripsi kosong: %q %v", got, err)
	}
}

func TestEncryptIsNotIdempotentByAccident(t *testing.T) {
	// Enkripsi ulang nilai yang sudah terenkripsi harus mengembalikannya apa
	// adanya, agar penyimpanan berulang tidak mengenkripsi dua lapis.
	k, _ := FromString("kunci")
	enc, _ := k.Encrypt("rahasia")
	again, err := k.Encrypt(enc)
	if err != nil {
		t.Fatalf("Encrypt ulang: %v", err)
	}
	if again != enc {
		t.Fatal("nilai terenkripsi seharusnya tidak dienkripsi dua kali")
	}
}

func TestNonceIsRandomPerCall(t *testing.T) {
	k, _ := FromString("kunci")
	a, _ := k.Encrypt("sama")
	b, _ := k.Encrypt("sama")
	if a == b {
		t.Fatal("nonce harus acak sehingga ciphertext berbeda tiap enkripsi")
	}
}

func TestDecryptPlaintextReturnsAsIs(t *testing.T) {
	// Data lama yang belum terenkripsi harus tetap bisa dibaca.
	k, _ := FromString("kunci")
	got, err := k.Decrypt("password-lama")
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != "password-lama" {
		t.Fatalf("dapat %q", got)
	}
}

func TestWrongKeyFailsToDecrypt(t *testing.T) {
	k1, _ := FromString("kunci-satu")
	k2, _ := FromString("kunci-dua")
	enc, _ := k1.Encrypt("rahasia")
	if _, err := k2.Decrypt(enc); err == nil {
		t.Fatal("dekripsi dengan kunci salah seharusnya gagal")
	}
}

func TestMissingKeyBehaviour(t *testing.T) {
	var k Key
	if k.Available() {
		t.Fatal("kunci nol seharusnya bebas")
	}
	if _, err := k.Encrypt("x"); err != ErrNoKey {
		t.Fatalf("ingin ErrNoKey, dapat %v", err)
	}
	// Nilai polos tetap bisa "didekripsi" tanpa kunci (mode kompatibel).
	if got, err := k.Decrypt("polos"); err != nil || got != "polos" {
		t.Fatalf("dapat %q %v", got, err)
	}
}

func TestFromStringBase64Key(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	k, err := FromString(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatalf("FromString: %v", err)
	}
	if !k.Available() {
		t.Fatal("kunci base64 32 byte seharusnya dipakai langsung")
	}
	if k.raw != [32]byte(raw) {
		t.Fatal("kunci base64 tidak dipakai apa adanya")
	}
}

func TestFromStringEmpty(t *testing.T) {
	k, err := FromString("   ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if k.Available() {
		t.Fatal("string kosong seharusnya menghasilkan kunci tak tersedia")
	}
}

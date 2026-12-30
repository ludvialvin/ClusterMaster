package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "rahasia123" || hash == "" {
		t.Fatal("hash tidak boleh sama dengan password polos")
	}
	if !CheckPassword(hash, "rahasia123") {
		t.Error("password benar seharusnya cocok")
	}
	if CheckPassword(hash, "salah") {
		t.Error("password salah seharusnya tidak cocok")
	}
	if CheckPassword("", "x") || CheckPassword(hash, "") {
		t.Error("nilai kosong seharusnya tidak cocok")
	}
}

func TestHashPasswordRejectsWeak(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Error("password kosong seharusnya ditolak")
	}
	if _, err := HashPassword("123"); err == nil {
		t.Error("password terlalu pendek seharusnya ditolak")
	}
	if _, err := HashPassword(string(make([]byte, 80))); err == nil {
		t.Error("password terlalu panjang seharusnya ditolak")
	}
}

func TestValidateUsername(t *testing.T) {
	for _, ok := range []string{"admin", "deploy.user", "ops_1", "a-b-c"} {
		if err := ValidateUsername(ok); err != nil {
			t.Errorf("username %q seharusnya valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ab", "nama spasi", "user!", "x"} {
		if err := ValidateUsername(bad); err == nil {
			t.Errorf("username %q seharusnya ditolak", bad)
		}
	}
}

func TestRoleHelpers(t *testing.T) {
	if !ValidRole(RoleAdmin) || !ValidRole(RoleViewer) {
		t.Error("admin/viewer seharusnya valid")
	}
	if ValidRole("root") {
		t.Error("root seharusnya tidak valid")
	}
	if NormalizeRole("ADMIN") != RoleAdmin {
		t.Error("peran harus dinormalkan ke huruf kecil")
	}
	// Nilai tak dikenal jatuh ke viewer (hak paling sempit).
	if NormalizeRole("nyasar") != RoleViewer {
		t.Error("peran tak dikenal seharusnya menjadi viewer")
	}
}

func TestNewTokenUnique(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if a == "" || a == b {
		t.Error("token harus acak dan unik")
	}
	if len(a) != 64 {
		t.Errorf("panjang token %d, ingin 64", len(a))
	}
}

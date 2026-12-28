package i18n

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"":      EN,
		"en":    EN,
		"EN":    EN,
		"en-US": EN,
		"id":    ID,
		"ID":    ID,
		"id-ID": ID,
		"fr":    EN, // tidak didukung -> bahasa bawaan
		"  id ": ID,
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestDefaultLanguageIsEnglish(t *testing.T) {
	if Default != EN {
		t.Fatalf("bahasa bawaan harus Inggris, dapat %q", Default)
	}
	if got := T("", "theme.dark"); got != "Dark" {
		t.Fatalf("T default=%q, want Dark", got)
	}
}

func TestTranslationsExistInBothLanguages(t *testing.T) {
	for _, lang := range Languages() {
		if missing := Missing(lang); len(missing) > 0 {
			t.Fatalf("kunci hilang untuk %s (%d): %s", lang, len(missing), strings.Join(missing, ", "))
		}
	}
}

func TestTFormatsArgs(t *testing.T) {
	if got := T(EN, "status.reason.nodes_offline", 2, 3); got != "2 of 3 nodes offline" {
		t.Fatalf("got %q", got)
	}
	if got := T(ID, "status.reason.nodes_offline", 2, 3); got != "2 dari 3 node offline" {
		t.Fatalf("got %q", got)
	}
	if got := T(EN, "no.such.key", "x"); got != "no.such.key" {
		t.Fatalf("kunci hilang harus dikembalikan apa adanya, dapat %q", got)
	}
}

func TestFormatVerbs(t *testing.T) {
	cases := []struct {
		pattern string
		args    []any
		want    string
	}{
		{"%s and %d", []any{"x", 7}, "x and 7"},
		{"%q", []any{"a\"b"}, `"a\"b"`},
		{"%.1f ms", []any{1.25}, "1.2 ms"},
		{"100%%", nil, "100%%"},
		{"%s", []any{"%d"}, "%d"},
		{"%d%%", []any{50}, "50%"},
		{"%s %s", []any{"only"}, "only %s"},
	}
	for _, c := range cases {
		if got := Format(c.pattern, c.args...); got != c.want {
			t.Errorf("Format(%q, %v)=%q, want %q", c.pattern, c.args, got, c.want)
		}
	}
}

func TestErrorWrapsCause(t *testing.T) {
	cause := errors.New("boom")
	err := Error(EN, "err.node_wrap", "db-1", cause)
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("pesan harus memuat cause: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "db-1") {
		t.Fatalf("pesan harus memuat node: %q", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is harus menemukan error asal")
	}
}

func TestErrorKind(t *testing.T) {
	notFound := Error(EN, "err.cluster_not_found")
	if !IsNotFound(notFound) {
		t.Fatal("cluster_not_found harus KindNotFound")
	}
	conflict := Error(ID, "err.cluster_name_taken", "demo")
	if !IsConflict(conflict) {
		t.Fatal("cluster_name_taken harus KindConflict")
	}
	other := Error(EN, "err.mode_invalid")
	if Type(other) != KindOther {
		t.Fatal("mode_invalid harus KindOther")
	}
	// Pembungkusan tetap mempertahankan kind.
	wrapped := fmt.Errorf("outer: %w", notFound)
	if !IsNotFound(wrapped) {
		t.Fatal("kind harus bertahan setelah dibungkus")
	}
}

func TestExportPrefix(t *testing.T) {
	all := Export(EN, "")
	if len(all) == 0 {
		t.Fatal("Export harus mengembalikan katalog")
	}
	js := Export(ID, "js.")
	if len(js) == 0 {
		t.Fatal("Export(js.) harus mengembalikan kunci JS")
	}
	for k := range js {
		if !strings.HasPrefix(k, "js.") {
			t.Fatalf("kunci di luar prefiks: %s", k)
		}
	}
	if _, ok := all["theme.dark"]; !ok {
		t.Fatal("Export tanpa prefiks harus memuat theme.dark")
	}
}

func TestCurrentLanguage(t *testing.T) {
	prev := Current()
	defer SetCurrent(prev)
	SetCurrent(ID)
	if got := Current(); got != ID {
		t.Fatalf("Current=%q, want %q", got, ID)
	}
	SetCurrent("xx")
	if got := Current(); got != EN {
		t.Fatalf("nilai tak dikenal harus jadi default, dapat %q", got)
	}
}

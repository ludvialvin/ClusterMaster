// Package i18n menyediakan terjemahan dua bahasa (Inggris & Indonesia) untuk
// seluruh antarmuka ClusterMaster.
//
// Setiap berkas katalog mendaftarkan pesannya lewat register() di dalam init(),
// sehingga penambahan terjemahan baru cukup menambah berkas, tanpa menyentuh
// berkas ini.
package i18n

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

// Bahasa yang didukung.
const (
	EN = "en"
	ID = "id"
)

// Default adalah bahasa bawaan aplikasi.
const Default = EN

// supported berisi semua bahasa yang tersedia, urut sesuai tampilan pemilih.
var supported = []string{EN, ID}

// Languages mengembalikan daftar bahasa yang didukung.
func Languages() []string { return append([]string(nil), supported...) }

// IsSupported melaporkan apakah kode bahasa termasuk yang didukung.
func IsSupported(lang string) bool {
	for _, l := range supported {
		if l == lang {
			return true
		}
	}
	return false
}

// Normalize memetakan kode bahasa apa pun ke bahasa yang didukung.
// Nilai tak dikenal (termasuk string kosong) menjadi bahasa bawaan (Inggris).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case l == ID, strings.HasPrefix(l, "id"):
		return ID
	case l == EN, strings.HasPrefix(l, "en"):
		return EN
	}
	return Default
}

// messages[lang][key] = teks terformat.
var messages = map[string]map[string]string{
	EN: {},
	ID: {},
}

// register mendaftarkan sekumpulan pesan untuk satu bahasa.
func register(lang string, m map[string]string) {
	dst, ok := messages[lang]
	if !ok {
		dst = map[string]string{}
		messages[lang] = dst
	}
	for k, v := range m {
		dst[k] = v
	}
}

// Label mengembalikan nama bahasa dalam bahasanya sendiri.
func Label(lang string) string {
	switch Normalize(lang) {
	case ID:
		return "Bahasa Indonesia"
	}
	return "English"
}

// NativeName mengembalikan nama singkat bahasa.
func NativeName(lang string) string {
	switch Normalize(lang) {
	case ID:
		return "Indonesia"
	}
	return "English"
}

// Has melaporkan apakah kunci tersedia untuk bahasa tertentu (atau fallback-nya).
func Has(lang, key string) bool {
	_, ok := Lookup(lang, key)
	return ok
}

// Lookup mencari teks untuk key, dengan fallback ke bahasa bawaan.
func Lookup(lang, key string) (string, bool) {
	l := Normalize(lang)
	if s, ok := messages[l][key]; ok {
		return s, true
	}
	if l != Default {
		if s, ok := messages[Default][key]; ok {
			return s, true
		}
	}
	return "", false
}

// T menerjemahkan key ke bahasa lang. Jika key tidak ditemukan, key itu sendiri
// dikembalikan agar kesalahan tidak tampil sebagai halaman kosong.
// Placeholder mengikuti fmt.Sprintf (mis. %s, %d).
func T(lang, key string, args ...any) string {
	s, ok := Lookup(lang, key)
	if !ok {
		return key
	}
	if len(args) == 0 {
		return s
	}
	return Format(s, args...)
}

// MustT seperti T, tetapi mengembalikan teks kosong bila key tidak ada.
func MustT(lang, key string, args ...any) string { return T(lang, key, args...) }

// Error membuat error yang pesannya diterjemahkan ke bahasa lang. Bila salah
// satu argumen berupa error, error tersebut tetap dapat diakses lewat
// errors.Is/errors.As (Unwrap), sehingga konteks tetap terjaga.
//
// Selain pesan, error membawa "kind" yang diturunkan dari kunci sehingga lapisan
// API dapat memetakan status HTTP tanpa mencocokkan teks pesan (yang berubah
// mengikuti bahasa).
func Error(lang, key string, args ...any) error {
	msg := T(lang, key, args...)
	kind := kindOfKey(key)
	for i := len(args) - 1; i >= 0; i-- {
		if cause, ok := args[i].(error); ok {
			return &wrappedError{msg: msg, err: cause, kind: kind}
		}
	}
	return &wrappedError{msg: msg, kind: kind}
}

// wrappedError menyimpan pesan terjemahan sekaligus error asal.
type wrappedError struct {
	msg  string
	err  error
	kind Kind
}

func (w *wrappedError) Error() string { return w.msg }
func (w *wrappedError) Unwrap() error { return w.err }

// current menyimpan bahasa aktif global. Dipakai oleh fungsi yang tidak
// memiliki akses ke pengaturan (mis. validasi input murni, parser cron).
var current atomic.Value

// SetCurrent menetapkan bahasa aktif global.
func SetCurrent(lang string) { current.Store(Normalize(lang)) }

// Current mengembalikan bahasa aktif global (default: bahasa bawaan).
func Current() string {
	if v, ok := current.Load().(string); ok && v != "" {
		return v
	}
	return Default
}

// Kind adalah klasifikasi error untuk pemetaan status HTTP.
type Kind int

const (
	// KindOther adalah error umum (default: 400).
	KindOther Kind = iota
	// KindNotFound menandakan sumber daya tidak ditemukan (404).
	KindNotFound
	// KindConflict menandakan konflik keadaan, mis. nama sudah dipakai (409).
	KindConflict
)

// Type kembalian Kind dari error, hasilnya KindOther bila tidak diketahui.
func Type(err error) Kind {
	var w *wrappedError
	if errors.As(err, &w) {
		return w.kind
	}
	return KindOther
}

// IsNotFound melaporkan apakah error adalah "tidak ditemukan".
func IsNotFound(err error) bool { return Type(err) == KindNotFound }

// IsConflict melaporkan apakah error adalah konflik keadaan.
func IsConflict(err error) bool { return Type(err) == KindConflict }

// kindOfKey memetakan kunci error ke Kind. Daftar ini sengaja eksplisit agar
// tidak bergantung pada teks pesan yang diterjemahkan.
func kindOfKey(key string) Kind {
	switch key {
	case "err.cluster_not_found", "err.node_not_found", "err.target_not_found",
		"err.backup_not_found", "err.backup_target_not_found", "err.backup_target_gone",
		"err.schedule_not_found", "err.target_node_not_found", "err.no_target_node",
		"err.cluster_vanished", "err.cluster_vanished_deploy":
		return KindNotFound
	case "err.cluster_name_taken", "err.target_name_taken", "err.target_in_use_by_schedule",
		"err.cluster_busy", "err.cluster_deploying", "err.node_name_taken",
		"err.host_taken", "err.node_already_online", "err.already_primary":
		return KindConflict
	}
	return KindOther
}

// Format mengisi placeholder pada pola terjemahan. Pemakaiannya terbatas pada
// verb yang dipakai katalog: %s, %d, %q, %v, %w, %.Nf dan %%.
//
// Implementasi sendiri (bukan fmt.Sprintf) agar pola yang berasal dari katalog
// tetap aman dan tidak memicu pemeriksaan format string dinamis.
func Format(pattern string, args ...any) string {
	if len(args) == 0 || !strings.ContainsRune(pattern, '%') {
		return pattern
	}
	var b strings.Builder
	b.Grow(len(pattern) + 16)
	ai := 0
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '%' {
			b.WriteByte(pattern[i])
			continue
		}
		if i+1 < len(pattern) && pattern[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		// Ukuran/flag sederhana: lewati sampai verb.
		j := i + 1
		for j < len(pattern) && strings.ContainsRune("+- #0123456789.", rune(pattern[j])) {
			j++
		}
		if j >= len(pattern) {
			b.WriteString(pattern[i:])
			break
		}
		verb := pattern[j]
		if ai >= len(args) {
			b.WriteString(pattern[i : j+1])
			i = j
			continue
		}
		arg := args[ai]
		ai++
		switch verb {
		case 's', 'v', 'w':
			b.WriteString(stringify(arg))
		case 'd':
			b.WriteString(formatInt(arg))
		case 'q':
			b.WriteString(strconv.Quote(stringify(arg)))
		case 'f':
			b.WriteString(formatFloat(arg, precision(pattern[i+1:j])))
		default:
			b.WriteString(stringify(arg))
		}
		i = j
	}
	return b.String()
}

// precision membaca jumlah desimal dari spec seperti ".0" atau ".2".
func precision(spec string) int {
	dot := strings.IndexByte(spec, '.')
	if dot < 0 {
		return 6
	}
	n, err := strconv.Atoi(spec[dot+1:])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func stringify(v any) string {
	switch x := v.(type) {
	case nil:
		return "<nil>"
	case string:
		return x
	case []byte:
		return string(x)
	case error:
		return x.Error()
	case fmt.Stringer:
		return x.String()
	default:
		return fmt.Sprint(v)
	}
}

func formatInt(v any) string {
	switch x := v.(type) {
	case int:
		return strconv.Itoa(x)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', 0, 64)
	default:
		return stringify(v)
	}
}

func formatFloat(v any, prec int) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', prec, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', prec, 32)
	case int:
		return strconv.Itoa(x)
	default:
		return stringify(v)
	}
}

// Export mengembalikan semua pesan untuk bahasa lang yang kuncinya berawalan
// prefix. Bila prefix kosong, seluruh katalog dikembalikan. Nilai yang tidak
// ada di bahasa tersebut diisi dari bahasa bawaan (fallback).
func Export(lang, prefix string) map[string]string {
	out := map[string]string{}
	for k, v := range messages[Default] {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	for k, v := range messages[Normalize(lang)] {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	return out
}

// Missing mengembalikan kunci yang terdaftar di satu bahasa tetapi tidak di
// bahasa lain. Dipakai oleh tes agar katalog tetap sinkron.
func Missing(lang string) []string {
	base := map[string]bool{}
	for k := range messages[EN] {
		base[k] = true
	}
	for k := range messages[ID] {
		base[k] = true
	}
	cur := messages[Normalize(lang)]
	var absent []string
	for k := range base {
		if _, ok := cur[k]; !ok {
			absent = append(absent, k)
		}
	}
	sort.Strings(absent)
	return absent
}

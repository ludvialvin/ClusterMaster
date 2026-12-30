// Klasifikasi SQL sederhana untuk pembatasan query console: menentukan apakah
// sebuah pernyataan hanya-baca atau mengubah data/skema.
package engine

import "strings"

// sqlClass adalah kelas keamanan sebuah pernyataan SQL.
type sqlClass int

const (
	// sqlClassRead adalah pernyataan baca (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH).
	sqlClassRead sqlClass = iota
	// sqlClassWrite adalah pernyataan yang mengubah data/skema (INSERT, UPDATE,
	// DELETE, DDL, SET, dll.).
	sqlClassWrite
)

// readOnlyPrefixes adalah kata kunci pertama yang dianggap hanya-baca.
var readOnlyPrefixes = map[string]bool{
	"select":   true,
	"show":     true,
	"desc":     true,
	"describe": true,
	"explain":  true,
	"with":     true,
	"use":      true,
}

// classifySQL menentukan kelas keamanan pernyataan. Pemeriksaan dilakukan pada
// kata kunci pertama setelah membuang komentar dan spasi di depan. Pernyataan
// tak dikenal diperlakukan sebagai write (aman secara default).
func classifySQL(statement string) sqlClass {
	s := strings.TrimSpace(statement)
	// Buang komentar blok di awal (/* ... */) dan komentar baris (-- ...).
	for {
		trimmed := strings.TrimSpace(s)
		if strings.HasPrefix(trimmed, "/*") {
			if end := strings.Index(trimmed, "*/"); end >= 0 {
				s = trimmed[end+2:]
				continue
			}
			return sqlClassWrite
		}
		if strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "#") {
			if nl := strings.IndexAny(trimmed, "\n"); nl >= 0 {
				s = trimmed[nl+1:]
				continue
			}
			return sqlClassWrite
		}
		s = trimmed
		break
	}
	if s == "" {
		return sqlClassWrite
	}
	// Ambil kata pertama (huruf saja).
	end := 0
	for end < len(s) && ((s[end] >= 'a' && s[end] <= 'z') || (s[end] >= 'A' && s[end] <= 'Z')) {
		end++
	}
	word := strings.ToLower(s[:end])
	if readOnlyPrefixes[word] {
		// WITH ... yang mengandung INSERT/UPDATE/DELETE tetap dianggap write.
		if word == "with" {
			lower := strings.ToLower(s)
			for _, kw := range []string{"insert", "update", "delete", "replace", "drop", "alter", "truncate"} {
				if strings.Contains(lower, kw) {
					return sqlClassWrite
				}
			}
		}
		return sqlClassRead
	}
	return sqlClassWrite
}

// isReadOnlySQL melaporkan apakah pernyataan hanya-baca.
func isReadOnlySQL(statement string) bool { return classifySQL(statement) == sqlClassRead }

// allStatementsReadOnly melaporkan apakah semua pernyataan dalam teks SQL
// (bisa berupa batch) hanya-baca.
func allStatementsReadOnly(statement string) bool {
	for _, stmt := range splitStatements(statement) {
		if !isReadOnlySQL(stmt) {
			return false
		}
	}
	return true
}

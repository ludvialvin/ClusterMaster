// Dukungan batch query: memecah beberapa pernyataan SQL dan menjalankannya
// berurutan, mengembalikan hasil tiap pernyataan.
package engine

import (
	"errors"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// splitStatements memecah teks SQL menjadi pernyataan-pernyataan terpisah pada
// titik koma. Pemisahan menghormati string literal (single/double quote),
// komentar baris (-- , #), dan komentar blok (/* */) sehingga titik koma di
// dalamnya tidak ikut memecah.
func splitStatements(sql string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	inLineComment := false
	inBlockComment := false
	n := len(sql)

	for i := 0; i < n; i++ {
		c := sql[i]

		if inLineComment {
			cur.WriteByte(c)
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			cur.WriteByte(c)
			if c == '*' && i+1 < n && sql[i+1] == '/' {
				cur.WriteByte(sql[i+1])
				i++
				inBlockComment = false
			}
			continue
		}
		if quote != 0 {
			cur.WriteByte(c)
			if c == '\\' && i+1 < n {
				cur.WriteByte(sql[i+1])
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}

		// Bukan di dalam string/komentar.
		switch c {
		case '\'', '"', '`':
			quote = c
			cur.WriteByte(c)
		case '-':
			if i+1 < n && sql[i+1] == '-' {
				inLineComment = true
				cur.WriteByte(c)
				continue
			}
			cur.WriteByte(c)
		case '#':
			inLineComment = true
			cur.WriteByte(c)
		case '/':
			if i+1 < n && sql[i+1] == '*' {
				inBlockComment = true
				cur.WriteByte(c)
				continue
			}
			cur.WriteByte(c)
		case ';':
			if stmt := strings.TrimSpace(cur.String()); stmt != "" {
				out = append(out, stmt)
			}
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if stmt := strings.TrimSpace(cur.String()); stmt != "" {
		out = append(out, stmt)
	}
	return out
}

// isBatch memeriksa apakah teks SQL berisi lebih dari satu pernyataan.
func isBatch(sql string) bool {
	return len(splitStatements(sql)) > 1
}

// batchResult mengembed hasil batch ke QueryResult tunggal agar klien lama
// tetap bisa membacanya: kolom & baris diambil dari pernyataan terakhir yang
// mengembalikan result set, sedangkan semua hasil tersedia di Results.
func batchResult(results []*model.QueryResult) *model.QueryResult {
	if len(results) == 0 {
		return &model.QueryResult{Kind: "batch"}
	}
	out := &model.QueryResult{Kind: "batch", Statement: results[0].Statement}
	for _, r := range results {
		if r.NodeID != "" {
			out.NodeID, out.NodeName = r.NodeID, r.NodeName
		}
		out.DurationMS += r.DurationMS
	}
	// Ambil result set terakhir yang punya kolom.
	for i := len(results) - 1; i >= 0; i-- {
		if len(results[i].Columns) > 0 {
			out.Columns = results[i].Columns
			out.Rows = results[i].Rows
			out.RowCount = results[i].RowCount
			break
		}
	}
	for _, r := range results {
		out.Affected += r.Affected
	}
	out.Results = results
	out.BatchSize = len(results)
	return out
}

// errBatchEmpty menandai batch yang tidak berisi pernyataan apa pun.
var errBatchEmpty = errors.New("empty batch")

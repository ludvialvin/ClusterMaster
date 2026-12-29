package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestSplitStatements memecah beberapa pernyataan dan menghormati string.
func TestSplitStatements(t *testing.T) {
	cases := []struct {
		sql  string
		want int
	}{
		{"SELECT 1", 1},
		{"SELECT 1; SELECT 2", 2},
		{"SELECT 1; SELECT 2;", 2},
		{"SELECT ';' AS x", 1},
		{"SELECT 1; SELECT ';'; SELECT 3", 3},
		{"SELECT 1 -- ; komentar\n; SELECT 2", 2},
		{"SELECT /* ; */ 1; SELECT 2", 2},
		{"", 0},
		{";;;", 0},
		{"   ", 0},
	}
	for _, c := range cases {
		got := splitStatements(c.sql)
		if len(got) != c.want {
			t.Errorf("splitStatements(%q) = %d pernyataan (%v), ingin %d", c.sql, len(got), got, c.want)
		}
	}
}

// TestIsBatch memastikan deteksi batch.
func TestIsBatch(t *testing.T) {
	if isBatch("SELECT 1") {
		t.Error("satu pernyataan seharusnya bukan batch")
	}
	if !isBatch("SELECT 1; SELECT 2") {
		t.Error("dua pernyataan seharusnya batch")
	}
}

// TestBatchQueryRunsAllStatements memastikan seluruh pernyataan dijalankan
// berurutan dan hasilnya tersedia.
func TestBatchQueryRunsAllStatements(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "batch-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	res, err := e.ExecuteQuery(c.ID, "", "SELECT 1; SELECT 2")
	if err != nil {
		t.Fatalf("ExecuteQuery batch: %v", err)
	}
	if res.BatchSize != 2 {
		t.Errorf("batch_size=%d, ingin 2", res.BatchSize)
	}
	if len(res.Results) != 2 {
		t.Fatalf("results=%d, ingin 2", len(res.Results))
	}
	for i, r := range res.Results {
		if r.Kind == "" {
			t.Errorf("hasil %d tanpa kind", i)
		}
	}
	if res.Kind != "batch" {
		t.Errorf("kind=%q, ingin batch", res.Kind)
	}
	// Kolom diambil dari result set terakhir.
	if len(res.Columns) == 0 {
		t.Error("kolom hasil akhir kosong")
	}
}

// TestBatchQueryStopsOnError memastikan pernyataan berikutnya tidak dijalankan
// setelah ada yang gagal, dan hasil parsial tetap dikembalikan.
func TestBatchQueryStopsOnError(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "batch-err", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	// Pernyataan kedua tidak valid (tabel tidak ada).
	res, err := e.ExecuteQuery(c.ID, "", "SELECT 1; SELECT * FROM tabel_tidak_ada; SELECT 3")
	if err == nil {
		t.Fatal("batch dengan pernyataan gagal seharusnya error")
	}
	if res == nil {
		t.Fatal("hasil parsial seharusnya dikembalikan")
	}
	if res.BatchSize != 1 {
		t.Errorf("batch_size=%d, ingin 1 (hanya pernyataan sukses)", res.BatchSize)
	}
	if len(res.Results) != 1 {
		t.Errorf("results=%d, ingin 1", len(res.Results))
	}
}

// TestBatchQueryEmpty memastikan batch tanpa pernyataan ditolak.
func TestBatchQueryEmpty(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "batch-empty", model.TypeReplication, model.TopologyAsync, "db-1")

	if _, err := e.ExecuteQuery(c.ID, "", "; ;"); err == nil {
		t.Fatal("batch kosong seharusnya error")
	}
}

// TestSingleQueryUnchanged memastikan query tunggal tetap berperilaku seperti
// sebelumnya (tidak menjadi batch).
func TestSingleQueryUnchanged(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "batch-single", model.TypeReplication, model.TopologyAsync, "db-1")

	res, err := e.ExecuteQuery(c.ID, "", "SELECT 1")
	if err != nil {
		t.Fatalf("ExecuteQuery: %v", err)
	}
	if res.BatchSize != 0 {
		t.Errorf("query tunggal tidak boleh punya batch_size, dapat %d", res.BatchSize)
	}
	if res.Kind != "select" {
		t.Errorf("kind=%q, ingin select", res.Kind)
	}
}

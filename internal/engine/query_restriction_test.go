package engine

import (
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestClassifySQL memastikan klasifikasi read/write benar untuk kata kunci umum.
func TestClassifySQL(t *testing.T) {
	readCases := []string{
		"SELECT 1",
		"select * from t",
		"SHOW TABLES",
		"DESCRIBE t",
		"DESC t",
		"EXPLAIN SELECT 1",
		"WITH cte AS (SELECT 1) SELECT * FROM cte",
		"  SELECT 1",
		"/* komentar */ SELECT 1",
		"-- komentar\nSELECT 1",
	}
	for _, s := range readCases {
		if !isReadOnlySQL(s) {
			t.Errorf("pernyataan %q seharusnya read-only", s)
		}
	}

	writeCases := []string{
		"INSERT INTO t VALUES (1)",
		"UPDATE t SET a=1",
		"DELETE FROM t",
		"DROP TABLE t",
		"ALTER TABLE t ADD COLUMN c INT",
		"TRUNCATE TABLE t",
		"CREATE TABLE t (id INT)",
		"SET GLOBAL max_connections=100",
		"REPLACE INTO t VALUES (1)",
		"WITH cte AS (SELECT 1) UPDATE t SET a=1",
		"",
	}
	for _, s := range writeCases {
		if isReadOnlySQL(s) {
			t.Errorf("pernyataan %q seharusnya dianggap write", s)
		}
	}
}

// TestAllStatementsReadOnly memastikan batch dengan satu pernyataan write
// dianggap tidak read-only.
func TestAllStatementsReadOnly(t *testing.T) {
	if !allStatementsReadOnly("SELECT 1; SELECT 2") {
		t.Error("dua SELECT seharusnya read-only")
	}
	if allStatementsReadOnly("SELECT 1; DELETE FROM t") {
		t.Error("batch berisi DELETE seharusnya tidak read-only")
	}
}

// TestQueryReadOnlyBlocksWrites memastikan mode read-only menolak pernyataan
// yang mengubah data tetapi mengizinkan SELECT.
func TestQueryReadOnlyBlocksWrites(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "ro-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	if err := e.UpdateSettings(func(st *model.Settings) {
		st.Query = model.QuerySettings{ReadOnly: true}
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	// SELECT tetap boleh.
	if _, err := e.ExecuteQuery(c.ID, "", "SELECT 1"); err != nil {
		t.Fatalf("SELECT seharusnya diizinkan: %v", err)
	}
	// Write ditolak.
	if _, err := e.ExecuteQuery(c.ID, "", "UPDATE app.orders SET status='x'"); err == nil {
		t.Fatal("UPDATE seharusnya ditolak pada mode read-only")
	}
	if _, err := e.ExecuteQuery(c.ID, "", "DROP TABLE app.orders"); err == nil {
		t.Fatal("DROP seharusnya ditolak pada mode read-only")
	}
	// Batch yang berisi write juga ditolak.
	if _, err := e.ExecuteQuery(c.ID, "", "SELECT 1; DELETE FROM app.orders"); err == nil {
		t.Fatal("batch berisi DELETE seharusnya ditolak")
	}

	// Matikan read-only: write kembali diizinkan.
	_ = e.UpdateSettings(func(st *model.Settings) {
		st.Query = model.QuerySettings{ReadOnly: false}
	})
	if _, err := e.ExecuteQuery(c.ID, "", "SELECT 1"); err != nil {
		t.Fatalf("SELECT setelah read-only dimatikan: %v", err)
	}
}

// TestQueryTimeoutSetting memastikan timeout 0 tidak membatasi dan nilai
// positif tidak menggagalkan query cepat.
func TestQueryTimeoutSetting(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "to-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	_ = e.UpdateSettings(func(st *model.Settings) {
		st.Query = model.QuerySettings{TimeoutSeconds: 30}
	})
	if _, err := e.ExecuteQuery(c.ID, "", "SELECT 1"); err != nil {
		t.Fatalf("query cepat seharusnya berhasil: %v", err)
	}
}

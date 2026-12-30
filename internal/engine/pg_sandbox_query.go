// Helper sandbox PostgreSQL: dump simulasi dan runner query sederhana.
package engine

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// sandboxDumpFile membuat file dump simulasi untuk PostgreSQL dan
// mengembalikan path, ukuran, dan checksum.
func sandboxDumpFile() (string, int64, string, error) {
	f, err := os.CreateTemp("", "cm-pgdump-*.sql")
	if err != nil {
		return "", 0, "", err
	}
	content := "-- PostgreSQL sandbox dump\n-- generated " + time.Now().Format(time.RFC3339) + "\n" +
		"CREATE TABLE IF NOT EXISTS app.users (id bigserial primary key, name text);\n" +
		"INSERT INTO app.users (name) VALUES ('demo');\n"
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", 0, "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", 0, "", err
	}
	fi, err := os.Stat(name)
	if err != nil {
		os.Remove(name)
		return "", 0, "", err
	}
	return name, fi.Size(), fileSHA256(name), nil
}

// postgresSandboxRun menjalankan pernyataan pada "database" PostgreSQL sandbox.
//
// Sandbox mendukung subset yang aman untuk demo: SELECT/SHOW/RETURNING
// menghasilkan baris, DML/DDL menghasilkan perubahan. Hasilnya bukan mesin SQL
// sungguhan — tujuannya menguji alur UI/engine tanpa server nyata.
func postgresSandboxRun(statement string, spec NodeSpec) (*model.QueryResult, error) {
	stmt := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(statement), ";"))
	if stmt == "" {
		return nil, errEmptyStatement()
	}
	res := &model.QueryResult{Statement: stmt, NodeID: spec.NodeID, NodeName: spec.NodeName}
	started := time.Now()
	defer func() { res.DurationMS = round1(float64(time.Since(started).Microseconds()) / 1000.0) }()

	verb := strings.ToLower(strings.Fields(stmt)[0])
	switch verb {
	case "select", "show", "values", "table":
		res.Kind = "select"
		res.Columns = []string{"result"}
		if verb == "select" {
			// SELECT 1 / SELECT 'x' mengembalikan ekspresi apa adanya.
			expr := strings.TrimSpace(stmt[len("select"):])
			expr = strings.TrimSpace(strings.SplitN(expr, " from ", 2)[0])
			res.Rows = [][]string{{expr}}
		} else {
			res.Rows = [][]string{{"ok"}}
		}
		res.RowCount = len(res.Rows)
		return res, nil
	case "insert", "update", "delete", "merge":
		res.Kind = "mutate"
		res.Affected = 1
		return res, nil
	case "create", "alter", "drop", "truncate", "comment", "grant", "revoke":
		res.Kind = "ddl"
		return res, nil
	case "begin", "commit", "rollback", "set", "reset", "vacuum", "analyze":
		res.Kind = "mutate"
		return res, nil
	}
	return nil, errUnsupportedPostgres(verb)
}

// errEmptyStatement membuat error pernyataan kosong.
func errEmptyStatement() error { return fmt.Errorf("%s", msg("err.sql_empty")) }

// errUnsupportedPostgres membuat error pernyataan tak didukung sandbox PG.
func errUnsupportedPostgres(verb string) error {
	return fmt.Errorf("%s", msg("err.pg_unsupported", verb))
}

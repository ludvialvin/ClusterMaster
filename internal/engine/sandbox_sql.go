package engine

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// sandboxRepo adalah "database" in-memory untuk simulasi query console.
// Tujuannya agar pengguna bisa mencoba SELECT/INSERT/UPDATE dengan hasil yang masuk akal.
type sandboxRepo struct {
	databases map[string]*sandboxDB
}

type sandboxDB struct {
	Tables map[string]*sandboxTable
}

type sandboxTable struct {
	Columns []string
	Rows    [][]string
}

// newSandboxRepo membuat dataset contoh yang deterministik per node (nama node
// memengaruhi isi agar tiap node terasa berbeda, tanpa menyimpan apa pun).
func newSandboxRepo(nodeID string) *sandboxRepo {
	h := fnv.New32a()
	_, _ = h.Write([]byte(nodeID))
	seed := h.Sum32()

	orders := &sandboxTable{
		Columns: []string{"id", "customer", "status", "total", "created_at"},
	}
	statuses := []string{"pending", "paid", "shipped", "cancelled"}
	for i := 1; i <= 6; i++ {
		orders.Rows = append(orders.Rows, []string{
			fmt.Sprint(i),
			fmt.Sprintf("cust-%03d", (int(seed)+i*37)%900+100),
			statuses[(int(seed)+i)%len(statuses)],
			fmt.Sprintf("%.2f", float64((int(seed)+i*113)%50000)/100.0),
			fmt.Sprintf("2026-12-%02d %02d:%02d:00", (i%27)+1, (int(seed)+i)%24, (int(seed)+i*7)%60),
		})
	}
	customers := &sandboxTable{
		Columns: []string{"id", "name", "email", "country"},
	}
	countries := []string{"ID", "SG", "MY", "JP"}
	for i := 1; i <= 4; i++ {
		customers.Rows = append(customers.Rows, []string{
			fmt.Sprint(i),
			fmt.Sprintf("Customer %d", (int(seed)+i*11)%100+1),
			fmt.Sprintf("user%d@example.com", (int(seed)+i*11)%100+1),
			countries[(int(seed)+i)%len(countries)],
		})
	}

	return &sandboxRepo{
		databases: map[string]*sandboxDB{
			"app": {
				Tables: map[string]*sandboxTable{
					"orders":    orders,
					"customers": customers,
				},
			},
			"analytics": {
				Tables: map[string]*sandboxTable{
					"events": {
						Columns: []string{"id", "event", "count"},
						Rows: [][]string{
							{"1", "login", "1240"},
							{"2", "checkout", "318"},
							{"3", "signup", "96"},
						},
					},
				},
			},
		},
	}
}

// TableCount menghitung total tabel dan database.
func (r *sandboxRepo) Counts() (dbs, tables int) {
	dbs = len(r.databases)
	for _, db := range r.databases {
		tables += len(db.Tables)
	}
	return dbs, tables
}

// DBSizeMB adalah ukuran data simulasi.
func (r *sandboxRepo) DBSizeMB() float64 {
	dbs, tables := r.Counts()
	size := float64(tables)*12.4 + float64(dbs)*8
	return round1(size)
}

// DatabaseNames mengembalikan nama database terurut.
func (r *sandboxRepo) DatabaseNames() []string {
	names := make([]string, 0, len(r.databases))
	for name := range r.databases {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ---------------------------------------------------------------- SQL mini engine

// run mengeksekusi pernyataan SQL terbatas (SELECT, INSERT, UPDATE, DELETE, SHOW).
// Ini bukan parser SQL lengkap — hanya cukup untuk demo query console.
func (r *sandboxRepo) run(statement string) (*model.QueryResult, error) {
	stmt := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(statement), ";"))
	if stmt == "" {
		return nil, errors.New(msg("err.sql_empty"))
	}
	lower := strings.ToLower(stmt)
	fields := strings.Fields(stmt)
	verb := strings.ToLower(fields[0])

	res := &model.QueryResult{Statement: stmt}

	switch verb {
	case "select":
		return r.selectRows(stmt, res)
	case "show":
		return r.show(stmt, lower, res)
	case "insert":
		return r.insert(stmt, lower, fields, res)
	case "update":
		return r.update(stmt, lower, res)
	case "delete":
		return r.deleteRows(stmt, lower, res)
	case "use", "set", "begin", "commit", "rollback", "start":
		res.Kind = "mutate"
		res.Affected = 0
		return res, nil
	case "create", "alter", "drop", "truncate", "rename":
		res.Kind = "ddl"
		return res, nil
	}
	return nil, errors.New(msg("err.sql_unsupported_sandbox"))
}

// parseTarget mengambil "db.table" atau "table" dari klausa setelah kata kunci.
func splitTarget(rest string) (string, string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", false
	}
	// buang alias
	parts := strings.Fields(rest)
	if len(parts) == 0 {
		return "", "", false
	}
	target := strings.Trim(parts[0], "`\"")
	seg := strings.Split(target, ".")
	if len(seg) == 2 {
		return strings.Trim(seg[0], "`\""), strings.Trim(seg[1], "`\""), true
	}
	return "", strings.Trim(seg[0], "`\""), true
}

func (r *sandboxRepo) resolve(dbName, table string) (*sandboxDB, *sandboxTable, error) {
	if dbName == "" {
		// cari di semua database
		var found *sandboxTable
		var foundDB string
		for name, db := range r.databases {
			if t, ok := db.Tables[table]; ok {
				if found != nil {
					return nil, nil, errors.New(msg("err.sql_table_ambiguous", table, table))
				}
				found, foundDB = t, name
			}
		}
		if found == nil {
			return nil, nil, errors.New(msg("err.sql_table_not_found", table))
		}
		return r.databases[foundDB], found, nil
	}
	db, ok := r.databases[dbName]
	if !ok {
		return nil, nil, errors.New(msg("err.sql_db_not_found", dbName))
	}
	t, ok := db.Tables[table]
	if !ok {
		return nil, nil, errors.New(msg("err.sql_table_not_found_in_db", table, dbName))
	}
	return db, t, nil
}

func (r *sandboxRepo) selectRows(stmt string, res *model.QueryResult) (*model.QueryResult, error) {
	lower := strings.ToLower(stmt)
	fromIdx := strings.Index(lower, " from ")
	if fromIdx < 0 {
		// SELECT tanpa FROM: kembalikan satu baris ekspresi
		res.Columns = []string{"result"}
		res.Rows = [][]string{{strings.TrimSpace(stmt[len("select"):])}}
		res.RowCount = 1
		res.Kind = "select"
		return res, nil
	}
	cols := strings.TrimSpace(stmt[len("select"):fromIdx])
	rest := stmt[fromIdx+len(" from "):]

	// batasi hasil
	limit := 100
	if idx := strings.LastIndex(strings.ToLower(rest), " limit "); idx >= 0 {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(rest[idx+len(" limit "):]), "%d", &n); err == nil && n > 0 {
			limit = n
		}
		rest = rest[:idx]
	}

	dbName, tableName, ok := splitTarget(rest)
	if !ok {
		return nil, errors.New(msg("err.sql_from_invalid"))
	}
	_, tbl, err := r.resolve(dbName, tableName)
	if err != nil {
		return nil, err
	}

	var idx []int
	cols = strings.TrimSpace(cols)
	if cols == "*" || cols == "" {
		for i := range tbl.Columns {
			idx = append(idx, i)
		}
	} else {
		for _, c := range strings.Split(cols, ",") {
			c = strings.TrimSpace(strings.Trim(c, "`\""))
			if c == "count(*)" || c == "count(1)" {
				idx = append(idx, -1)
				continue
			}
			found := -1
			for i, name := range tbl.Columns {
				if strings.EqualFold(name, c) {
					found = i
					break
				}
			}
			if found < 0 {
				return nil, errors.New(msg("err.sql_column_not_found", c, tableName))
			}
			idx = append(idx, found)
		}
	}

	res.Kind = "select"
	res.Columns = make([]string, 0, len(idx))
	for _, i := range idx {
		if i < 0 {
			res.Columns = append(res.Columns, "count(*)")
		} else {
			res.Columns = append(res.Columns, tbl.Columns[i])
		}
	}

	// filter sederhana WHERE kolom = 'nilai'
	whereCol, whereVal, hasWhere := parseSimpleWhere(rest, tbl)
	rows := make([][]string, 0, len(tbl.Rows))
	more := false
	for _, row := range tbl.Rows {
		if hasWhere && !rowMatch(row, tbl.Columns, whereCol, whereVal) {
			continue
		}
		if len(rows) >= limit {
			more = true
			break
		}
		out := make([]string, 0, len(idx))
		for _, i := range idx {
			if i < 0 {
				out = append(out, fmt.Sprint(len(tbl.Rows)))
			} else {
				out = append(out, row[i])
			}
		}
		rows = append(rows, out)
	}
	res.Rows = rows
	res.RowCount = len(rows)
	res.Truncated = more
	return res, nil
}

func parseSimpleWhere(rest string, tbl *sandboxTable) (string, string, bool) {
	lower := strings.ToLower(rest)
	idx := strings.Index(lower, " where ")
	if idx < 0 {
		return "", "", false
	}
	cond := strings.TrimSpace(rest[idx+len(" where "):])
	if strings.Contains(strings.ToLower(cond), " and ") || strings.Contains(strings.ToLower(cond), " or ") {
		return "", "", false
	}
	eq := strings.Index(cond, "=")
	if eq < 0 {
		return "", "", false
	}
	col := strings.Trim(strings.TrimSpace(cond[:eq]), "`\"")
	val := strings.TrimSpace(cond[eq+1:])
	val = strings.Trim(val, "'\"")
	for _, c := range tbl.Columns {
		if strings.EqualFold(c, col) {
			return c, val, true
		}
	}
	return "", "", false
}

func rowMatch(row []string, cols []string, col, val string) bool {
	for i, c := range cols {
		if strings.EqualFold(c, col) {
			return row[i] == val
		}
	}
	return false
}

func (r *sandboxRepo) show(stmt, lower string, res *model.QueryResult) (*model.QueryResult, error) {
	res.Kind = "select"
	switch {
	case strings.HasPrefix(lower, "show databases"):
		res.Columns = []string{"Database"}
		for _, name := range r.DatabaseNames() {
			res.Rows = append(res.Rows, []string{name})
		}
	case strings.HasPrefix(lower, "show tables"):
		db := ""
		if fields := strings.Fields(stmt); len(fields) >= 2 {
			db = strings.Trim(fields[1], "`\"")
			if strings.EqualFold(db, "from") || strings.EqualFold(db, "in") {
				db = ""
			}
		}
		if db == "" && len(r.databases) > 0 {
			db = r.DatabaseNames()[0]
		}
		d, ok := r.databases[db]
		if !ok {
			return nil, errors.New(msg("err.sql_db_not_found", db))
		}
		res.Columns = []string{"Tables_in_" + db}
		names := make([]string, 0, len(d.Tables))
		for name := range d.Tables {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			res.Rows = append(res.Rows, []string{name})
		}
	case strings.HasPrefix(lower, "show variables"):
		values := map[string]string{}
		for _, d := range configCatalog {
			values[d.Name] = d.Default
		}
		res.Columns = []string{"Variable_name", "Value"}
		names := make([]string, 0, len(values))
		for name := range values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			res.Rows = append(res.Rows, []string{name, values[name]})
		}
	case strings.HasPrefix(lower, "show status"):
		res.Columns = []string{"Variable_name", "Value"}
		res.Rows = [][]string{
			{"Threads_connected", "12"},
			{"Threads_running", "2"},
			{"Uptime", "86400"},
			{"Questions", "183920"},
		}
	default:
		res.Columns = []string{"Info"}
		res.Rows = [][]string{{"SHOW didukung: DATABASES, TABLES, VARIABLES, STATUS"}}
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

func (r *sandboxRepo) insert(stmt, lower string, fields []string, res *model.QueryResult) (*model.QueryResult, error) {
	idx := strings.Index(lower, " into ")
	if idx < 0 {
		return nil, errors.New(msg("err.sql_insert_syntax"))
	}
	rest := stmt[idx+len(" into "):]
	open := strings.Index(rest, "(")
	valuesIdx := strings.Index(strings.ToLower(rest), "values")
	if open < 0 || valuesIdx < 0 {
		return nil, errors.New(msg("err.sql_insert_unsupported"))
	}
	dbName, tableName, ok := splitTarget(rest[:open])
	if !ok {
		return nil, errors.New(msg("err.sql_insert_target"))
	}
	_, tbl, err := r.resolve(dbName, tableName)
	if err != nil {
		return nil, err
	}
	vals := strings.TrimSpace(rest[valuesIdx+len("values"):])
	vals = strings.TrimPrefix(vals, "(")
	vals = strings.TrimSuffix(vals, ")")
	parts := splitCSV(vals)
	if len(parts) != len(tbl.Columns) {
		return nil, errors.New(msg("err.sql_value_count", len(parts), tableName, len(tbl.Columns)))
	}
	row := make([]string, len(parts))
	for i, p := range parts {
		row[i] = strings.Trim(strings.TrimSpace(p), "'\"")
	}
	tbl.Rows = append(tbl.Rows, row)
	res.Kind = "mutate"
	res.Affected = 1
	res.InsertID = int64(len(tbl.Rows))
	return res, nil
}

func (r *sandboxRepo) update(stmt, lower string, res *model.QueryResult) (*model.QueryResult, error) {
	idx := strings.Index(lower, " set ")
	if idx < 0 {
		return nil, errors.New(msg("err.sql_update_syntax"))
	}
	dbName, tableName, ok := splitTarget(stmt[len("update"):idx])
	if !ok {
		return nil, errors.New(msg("err.sql_update_target"))
	}
	_, tbl, err := r.resolve(dbName, tableName)
	if err != nil {
		return nil, err
	}
	assign := stmt[idx+len(" set "):]
	whereCol, whereVal, hasWhere := parseSimpleWhere(assign, tbl)
	assign = strings.TrimSpace(strings.Split(assign, " where ")[0])
	eq := strings.Index(assign, "=")
	if eq < 0 {
		return nil, errors.New(msg("err.sql_set_syntax"))
	}
	col := strings.Trim(strings.TrimSpace(assign[:eq]), "`\"")
	val := strings.Trim(strings.TrimSpace(assign[eq+1:]), "'\"")

	affected := int64(0)
	for _, row := range tbl.Rows {
		if hasWhere && !rowMatch(row, tbl.Columns, whereCol, whereVal) {
			continue
		}
		for i, c := range tbl.Columns {
			if strings.EqualFold(c, col) {
				row[i] = val
				affected++
			}
		}
	}
	res.Kind = "mutate"
	res.Affected = affected
	return res, nil
}

func (r *sandboxRepo) deleteRows(stmt, lower string, res *model.QueryResult) (*model.QueryResult, error) {
	idx := strings.Index(lower, " from ")
	if idx < 0 {
		return nil, errors.New(msg("err.sql_delete_syntax"))
	}
	rest := stmt[idx+len(" from "):]
	dbName, tableName, ok := splitTarget(rest)
	if !ok {
		return nil, errors.New(msg("err.sql_delete_target"))
	}
	_, tbl, err := r.resolve(dbName, tableName)
	if err != nil {
		return nil, err
	}
	whereCol, whereVal, hasWhere := parseSimpleWhere(rest, tbl)
	kept := make([][]string, 0, len(tbl.Rows))
	removed := int64(0)
	for _, row := range tbl.Rows {
		if hasWhere && rowMatch(row, tbl.Columns, whereCol, whereVal) {
			removed++
			continue
		}
		kept = append(kept, row)
	}
	tbl.Rows = kept
	res.Kind = "mutate"
	res.Affected = removed
	return res, nil
}

// splitCSV membagi daftar dipisah koma dengan menghormati tanda kutip tunggal.
func splitCSV(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '\'':
			inQuote = !inQuote
			cur.WriteRune(r)
		case r == ',' && !inQuote:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	out = append(out, cur.String())
	return out
}

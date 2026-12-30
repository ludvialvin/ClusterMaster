// Katalog variabel konfigurasi PostgreSQL yang aman diubah dari UI.
package engine

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// pgConfigDef mendeskripsikan satu variabel postgresql.conf.
type pgConfigDef struct {
	Name        string
	Label       string
	Category    string
	Type        string // int | bool | enum | string
	Default     string
	Options     []string
	Min         *int
	Max         *int
	Unit        string
	Dynamic     bool // dapat diubah tanpa restart (reload/ALTER SYSTEM)
	Editable    bool
	Description string
}

// pgIptr membantu mengisi Min/Max.
func pgIptr(v int) *int { return &v }

// postgresConfigCatalog adalah daftar variabel PostgreSQL yang dikelola.
var postgresConfigCatalog = []pgConfigDef{
	{
		Name: "max_connections", Label: "Max Connections", Category: model.ConfigCatConnection,
		Type: model.ConfigTypeInt, Default: "100", Min: pgIptr(10), Max: pgIptr(10000),
		Dynamic: true, Editable: true, Description: "pg.max_connections",
	},
	{
		Name: "shared_buffers", Label: "Shared Buffers", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "16384", Min: pgIptr(128), Max: pgIptr(67108864),
		Unit: "8kB", Dynamic: false, Editable: true, Description: "pg.shared_buffers",
	},
	{
		Name: "work_mem", Label: "Work Mem", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "4096", Min: pgIptr(64), Max: pgIptr(1048576),
		Unit: "kB", Dynamic: true, Editable: true, Description: "pg.work_mem",
	},
	{
		Name: "maintenance_work_mem", Label: "Maintenance Work Mem", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "65536", Min: pgIptr(1024), Max: pgIptr(2097152),
		Unit: "kB", Dynamic: true, Editable: true, Description: "pg.maintenance_work_mem",
	},
	{
		Name: "wal_level", Label: "WAL Level", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeEnum, Default: "replica",
		Options: []string{"minimal", "replica", "logical"},
		Dynamic: false, Editable: true, Description: "pg.wal_level",
	},
	{
		Name: "synchronous_commit", Label: "Synchronous Commit", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeEnum, Default: "on",
		Options: []string{"on", "remote_apply", "remote_write", "local", "off"},
		Dynamic: true, Editable: true, Description: "pg.synchronous_commit",
	},
	{
		Name: "max_wal_senders", Label: "Max WAL Senders", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "10", Min: pgIptr(0), Max: pgIptr(64),
		Dynamic: false, Editable: true, Description: "pg.max_wal_senders",
	},
	{
		Name: "wal_keep_size", Label: "WAL Keep Size", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "512", Min: pgIptr(0), Max: pgIptr(1048576),
		Unit: "MB", Dynamic: true, Editable: true, Description: "pg.wal_keep_size",
	},
	{
		Name: "checkpoint_timeout", Label: "Checkpoint Timeout", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "300", Min: pgIptr(30), Max: pgIptr(86400),
		Unit: "s", Dynamic: true, Editable: true, Description: "pg.checkpoint_timeout",
	},
	{
		Name: "log_min_duration_statement", Label: "Log Slow Statements", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "-1", Min: pgIptr(-1), Max: pgIptr(3600000),
		Unit: "ms", Dynamic: true, Editable: true, Description: "pg.log_min_duration_statement",
	},
	{
		Name: "autovacuum", Label: "Autovacuum", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeBool, Default: "ON",
		Dynamic: true, Editable: true, Description: "pg.autovacuum",
	},
	{
		Name: "ssl", Label: "SSL", Category: model.ConfigCatSecurity,
		Type: model.ConfigTypeBool, Default: "OFF",
		Dynamic: false, Editable: true, Description: "pg.ssl",
	},
}

// PostgresConfigDefinition mencari definisi variabel PostgreSQL.
func PostgresConfigDefinition(name string) (pgConfigDef, bool) {
	for _, d := range postgresConfigCatalog {
		if d.Name == name {
			return d, true
		}
	}
	return pgConfigDef{}, false
}

// PostgresConfigCatalog mengembalikan salinan katalog PostgreSQL.
func PostgresConfigCatalog() []pgConfigDef {
	out := make([]pgConfigDef, len(postgresConfigCatalog))
	copy(out, postgresConfigCatalog)
	return out
}

// buildPostgresConfigItems menggabungkan katalog dengan nilai efektif.
func buildPostgresConfigItems(values map[string]string) []model.ConfigItem {
	items := make([]model.ConfigItem, 0, len(postgresConfigCatalog))
	for _, d := range postgresConfigCatalog {
		val := d.Default
		if v, ok := values[d.Name]; ok && strings.TrimSpace(v) != "" {
			val = strings.TrimSpace(v)
		}
		items = append(items, model.ConfigItem{
			Name: d.Name, Label: d.Label, Category: d.Category, Type: d.Type,
			Value: val, Default: d.Default, Overridden: val != d.Default,
			Options: d.Options, Min: d.Min, Max: d.Max, Unit: d.Unit,
			Dynamic: d.Dynamic, Editable: d.Editable,
			Description: i18n.T(i18n.Current(), d.Description),
			RestartNote: postgresRestartNote(d),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Category != items[j].Category {
			return categoryOrder(items[i].Category) < categoryOrder(items[j].Category)
		}
		return items[i].Name < items[j].Name
	})
	return items
}

// postgresRestartNote mengembalikan catatan restart bila variabel non-dinamis.
func postgresRestartNote(d pgConfigDef) string {
	if d.Dynamic {
		return ""
	}
	return i18n.T(i18n.Current(), "pg.restart_note")
}

// validatePostgresConfigValue memvalidasi nilai sesuai tipe definisi.
func validatePostgresConfigValue(d pgConfigDef, raw string) (string, error) {
	if !d.Editable {
		return "", errors.New(msg("err.config_not_editable", d.Name))
	}
	v := strings.TrimSpace(raw)
	switch d.Type {
	case model.ConfigTypeInt:
		n, err := strconv.Atoi(v)
		if err != nil {
			return "", errors.New(msg("err.config_must_be_number", d.Name))
		}
		if d.Min != nil && n < *d.Min {
			return "", errors.New(msg("err.config_min", d.Name, *d.Min))
		}
		if d.Max != nil && n > *d.Max {
			return "", errors.New(msg("err.config_max", d.Name, *d.Max))
		}
		return strconv.Itoa(n), nil
	case model.ConfigTypeBool:
		switch strings.ToLower(v) {
		case "on", "true", "1", "yes":
			return "ON", nil
		case "off", "false", "0", "no":
			return "OFF", nil
		}
		return "", errors.New(msg("err.config_bool", d.Name))
	case model.ConfigTypeEnum:
		for _, opt := range d.Options {
			if strings.EqualFold(v, opt) {
				return opt, nil
			}
		}
		return "", errors.New(msg("err.config_enum", d.Name, strings.Join(d.Options, ", ")))
	}
	return v, nil
}

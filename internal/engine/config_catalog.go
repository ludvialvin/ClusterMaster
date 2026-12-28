package engine

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// configDef mendeskripsikan satu variabel MySQL yang dapat dikelola dari UI.
type configDef struct {
	Name        string
	Label       string
	Category    string
	Type        string
	Default     string
	Options     []string
	Min         *int
	Max         *int
	Unit        string
	Dynamic     bool // SET GLOBAL berlaku; jika false perlu restart
	Editable    bool
	Description string
}

func iptr(v int) *int { return &v }

// configCatalog adalah daftar variabel yang dikelola ClusterMaster.
// Variabel di luar daftar ini tidak diubah dari UI agar aman.
var configCatalog = []configDef{
	// ---------------------------------------------------------------- replication
	{
		Name: "gtid_mode", Label: "GTID Mode", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeEnum, Default: "OFF",
		Options: []string{"OFF", "OFF_PERMISSIVE", "ON_PERMISSIVE", "ON"},
		Dynamic: true, Editable: false,
		Description: "cfg.gtid_mode",
	},
	{
		Name: "enforce_gtid_consistency", Label: "Enforce GTID Consistency", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeEnum, Default: "OFF",
		Options: []string{"OFF", "ON", "WARN"},
		Dynamic: true, Editable: false,
		Description: "cfg.enforce_gtid_consistency",
	},
	{
		Name: "source_verify_checksum", Label: "Verify Checksum dari Source", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeBool, Default: "ON",
		Dynamic: true, Editable: true,
		Description: "cfg.source_verify_checksum",
	},
	{
		Name: "replica_parallel_workers", Label: "Parallel Applier", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "4",
		Min: iptr(1), Max: iptr(1024), Unit: "thread",
		Dynamic: true, Editable: true,
		Description: "cfg.replica_parallel_workers",
	},
	{
		Name: "source_retry_count", Label: "Retry Koneksi Source", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "10",
		Min: iptr(0), Max: iptr(1000),
		Dynamic: true, Editable: true,
		Description: "cfg.source_retry_count",
	},
	{
		Name: "group_replication_member_expel_timeout", Label: "GR Member Expel Timeout", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "5",
		Min: iptr(0), Max: iptr(3600), Unit: "detik",
		Dynamic: true, Editable: true,
		Description: "cfg.gr_member_expel_timeout",
	},
	{
		Name: "group_replication_autorejoin_tries", Label: "GR Autorejoin Tries", Category: model.ConfigCatReplication,
		Type: model.ConfigTypeInt, Default: "3",
		Min: iptr(0), Max: iptr(2016),
		Dynamic: true, Editable: true,
		Description: "cfg.gr_autorejoin_tries",
	},

	// ---------------------------------------------------------------- binlog
	{
		Name: "binlog_format", Label: "Binlog Format", Category: model.ConfigCatBinlog,
		Type: model.ConfigTypeEnum, Default: "ROW",
		Options: []string{"ROW", "STATEMENT", "MIXED"},
		Dynamic: true, Editable: false,
		Description: "cfg.binlog_format",
	},
	{
		Name: "binlog_expire_logs_seconds", Label: "Retensi Binlog", Category: model.ConfigCatBinlog,
		Type: model.ConfigTypeInt, Default: "2592000",
		Min: iptr(0), Max: iptr(4294967295), Unit: "detik",
		Dynamic: true, Editable: true,
		Description: "cfg.binlog_expire_logs_seconds",
	},
	{
		Name: "max_binlog_size", Label: "Ukuran Maks Binlog", Category: model.ConfigCatBinlog,
		Type: model.ConfigTypeInt, Default: "1073741824",
		Min: iptr(4096), Max: iptr(1073741824), Unit: "byte",
		Dynamic: true, Editable: true,
		Description: "cfg.max_binlog_size",
	},
	{
		Name: "sync_binlog", Label: "Sync Binlog", Category: model.ConfigCatBinlog,
		Type: model.ConfigTypeInt, Default: "1",
		Min: iptr(0), Max: iptr(4294967295),
		Dynamic: true, Editable: true,
		Description: "cfg.sync_binlog",
	},

	// ---------------------------------------------------------------- innodb
	{
		Name: "innodb_buffer_pool_size", Label: "Buffer Pool Size", Category: model.ConfigCatInnoDB,
		Type: model.ConfigTypeInt, Default: "134217728",
		Min: iptr(5242880), Max: iptr(1099511627776), Unit: "byte",
		Dynamic: false, Editable: true,
		Description: "cfg.innodb_buffer_pool_size",
	},
	{
		Name: "innodb_flush_log_at_trx_commit", Label: "Flush Log At Commit", Category: model.ConfigCatInnoDB,
		Type: model.ConfigTypeEnum, Default: "1",
		Options: []string{"0", "1", "2"},
		Dynamic: true, Editable: true,
		Description: "cfg.innodb_flush_log_at_trx_commit",
	},
	{
		Name: "innodb_io_capacity", Label: "IO Capacity", Category: model.ConfigCatInnoDB,
		Type: model.ConfigTypeInt, Default: "200",
		Min: iptr(100), Max: iptr(100000),
		Dynamic: true, Editable: true,
		Description: "cfg.innodb_io_capacity",
	},
	{
		Name: "innodb_lock_wait_timeout", Label: "Lock Wait Timeout", Category: model.ConfigCatInnoDB,
		Type: model.ConfigTypeInt, Default: "50",
		Min: iptr(1), Max: iptr(1073741824), Unit: "detik",
		Dynamic: true, Editable: true,
		Description: "cfg.innodb_lock_wait_timeout",
	},

	// ---------------------------------------------------------------- connection
	{
		Name: "max_connections", Label: "Max Connections", Category: model.ConfigCatConnection,
		Type: model.ConfigTypeInt, Default: "151",
		Min: iptr(1), Max: iptr(100000),
		Dynamic: true, Editable: true,
		Description: "cfg.max_connections",
	},
	{
		Name: "wait_timeout", Label: "Wait Timeout", Category: model.ConfigCatConnection,
		Type: model.ConfigTypeInt, Default: "28800",
		Min: iptr(1), Max: iptr(31536000), Unit: "detik",
		Dynamic: true, Editable: true,
		Description: "cfg.wait_timeout",
	},
	{
		Name: "max_allowed_packet", Label: "Max Allowed Packet", Category: model.ConfigCatConnection,
		Type: model.ConfigTypeInt, Default: "67108864",
		Min: iptr(1024), Max: iptr(1073741824), Unit: "byte",
		Dynamic: true, Editable: true,
		Description: "cfg.max_allowed_packet",
	},

	// ---------------------------------------------------------------- security
	{
		Name: "read_only", Label: "Read Only", Category: model.ConfigCatSecurity,
		Type: model.ConfigTypeBool, Default: "OFF",
		Dynamic: true, Editable: true,
		Description: "cfg.read_only",
	},
	{
		Name: "super_read_only", Label: "Super Read Only", Category: model.ConfigCatSecurity,
		Type: model.ConfigTypeBool, Default: "OFF",
		Dynamic: true, Editable: true,
		Description: "cfg.super_read_only",
	},
	{
		Name: "require_secure_transport", Label: "Require Secure Transport", Category: model.ConfigCatSecurity,
		Type: model.ConfigTypeBool, Default: "OFF",
		Dynamic: true, Editable: true,
		Description: "cfg.require_secure_transport",
	},

	// ---------------------------------------------------------------- performance
	{
		Name: "slow_query_log", Label: "Slow Query Log", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeBool, Default: "OFF",
		Dynamic: true, Editable: true,
		Description: "cfg.slow_query_log",
	},
	{
		Name: "long_query_time", Label: "Long Query Time", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "10",
		Min: iptr(0), Max: iptr(31536000), Unit: "detik",
		Dynamic: true, Editable: true,
		Description: "cfg.long_query_time",
	},
	{
		Name: "table_open_cache", Label: "Table Open Cache", Category: model.ConfigCatPerformance,
		Type: model.ConfigTypeInt, Default: "4000",
		Min: iptr(1), Max: iptr(524288),
		Dynamic: true, Editable: true,
		Description: "cfg.table_open_cache",
	},
}

var configByName = func() map[string]configDef {
	m := make(map[string]configDef, len(configCatalog))
	for _, d := range configCatalog {
		m[d.Name] = d
	}
	return m
}()

// ConfigDefinition mengembalikan definisi untuk nama variabel tertentu.
func ConfigDefinition(name string) (configDef, bool) {
	d, ok := configByName[name]
	return d, ok
}

// ConfigCatalog mengembalikan salinan daftar definisi.
func ConfigCatalog() []configDef {
	out := make([]configDef, len(configCatalog))
	copy(out, configCatalog)
	return out
}

// buildConfigItems menggabungkan katalog dengan nilai efektif dan override.
// Deskripsi & catatan restart diterjemahkan ke bahasa lang.
func buildConfigItems(lang string, values map[string]string) []model.ConfigItem {
	items := make([]model.ConfigItem, 0, len(configCatalog))
	for _, d := range configCatalog {
		val := d.Default
		if v, ok := values[d.Name]; ok && strings.TrimSpace(v) != "" {
			val = normalizeConfigValue(d, v)
		}
		items = append(items, model.ConfigItem{
			Name: d.Name, Label: d.Label, Category: d.Category, Type: d.Type,
			Value: val, Default: d.Default, Overridden: val != d.Default,
			Options: d.Options, Min: d.Min, Max: d.Max, Unit: d.Unit,
			Dynamic: d.Dynamic, Editable: d.Editable,
			Description: i18n.T(lang, d.Description),
			RestartNote: restartNoteLang(lang, d),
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

func categoryOrder(c string) int {
	switch c {
	case model.ConfigCatReplication:
		return 0
	case model.ConfigCatBinlog:
		return 1
	case model.ConfigCatInnoDB:
		return 2
	case model.ConfigCatConnection:
		return 3
	case model.ConfigCatSecurity:
		return 4
	case model.ConfigCatPerformance:
		return 5
	}
	return 9
}

// restartNoteLang mengembalikan catatan restart pada bahasa tertentu.
func restartNoteLang(lang string, d configDef) string {
	if d.Dynamic {
		return ""
	}
	return i18n.T(lang, "cfg.restart_note")
}

// normalizeConfigValue menyeragamkan representasi nilai (bool -> ON/OFF, trim, uppercase enum).
func normalizeConfigValue(d configDef, raw string) string {
	v := strings.TrimSpace(raw)
	switch d.Type {
	case model.ConfigTypeBool:
		switch strings.ToLower(v) {
		case "on", "true", "1", "yes":
			return "ON"
		case "off", "false", "0", "no":
			return "OFF"
		}
		return strings.ToUpper(v)
	case model.ConfigTypeEnum:
		return strings.ToUpper(v)
	}
	return v
}

// validateConfigValue memeriksa nilai terhadap definisi variabel.
func validateConfigValue(d configDef, raw string) (string, error) {
	if !d.Editable {
		return "", errors.New(msg("err.config_not_editable", d.Name))
	}
	if !d.Dynamic {
		// non-dynamic tetap diizinkan (disimpan sebagai override, diterapkan saat restart)
	}
	v := normalizeConfigValue(d, raw)
	switch d.Type {
	case model.ConfigTypeInt:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return "", errors.New(msg("err.config_must_be_number", d.Name))
		}
		if d.Min != nil && int(n) < *d.Min {
			return "", errors.New(msg("err.config_min", d.Name, *d.Min))
		}
		if d.Max != nil && int(n) > *d.Max {
			return "", errors.New(msg("err.config_max", d.Name, *d.Max))
		}
	case model.ConfigTypeBool:
		if v != "ON" && v != "OFF" {
			return "", errors.New(msg("err.config_bool", d.Name))
		}
	case model.ConfigTypeEnum:
		ok := false
		for _, o := range d.Options {
			if strings.EqualFold(o, v) {
				v = o
				ok = true
				break
			}
		}
		if !ok {
			return "", errors.New(msg("err.config_enum", d.Name, strings.Join(d.Options, ", ")))
		}
	}
	return v, nil
}

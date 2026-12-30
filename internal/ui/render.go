// Package ui berisi template HTML dan aset frontend ClusterMaster.
package ui

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

//go:embed templates/*.html assets/*
var files embed.FS

// Asset mengembalikan isi file aset statis (mis. app.css, app.js).
func Asset(name string) ([]byte, error) { return files.ReadFile("assets/" + name) }

// Renderer merender halaman HTML. Template diparsing sekali per bahasa sehingga
// fungsi t() di template terikat ke bahasa yang benar tanpa perlu argumen.
type Renderer struct {
	tpl map[string]*template.Template
}

// NewRenderer memparsing semua template untuk setiap bahasa yang didukung.
func NewRenderer() (*Renderer, error) {
	r := &Renderer{tpl: map[string]*template.Template{}}
	for _, lang := range i18n.Languages() {
		tpl, err := parseTemplates(lang)
		if err != nil {
			return nil, err
		}
		r.tpl[lang] = tpl
	}
	return r, nil
}

// parseTemplates memparsing seluruh template dengan fungsi helper yang terikat
// pada bahasa lang.
func parseTemplates(lang string) (*template.Template, error) {
	funcs := template.FuncMap{
		// t menerjemahkan kunci i18n pada bahasa template ini.
		"t": func(key string, args ...any) string { return i18n.T(lang, key, args...) },
		// tplural memilih jamak tunggal (satu) atau jamak berdasarkan n.
		"tPlural": func(n int, one, other string, args ...any) string {
			if n == 1 {
				return i18n.T(lang, one, args...)
			}
			return i18n.T(lang, other, args...)
		},
		"typeLabel":     func(v string) string { return model.TypeLabel(lang, v) },
		"topologyLabel": func(v string) string { return model.TopologyLabel(lang, v) },
		"statusLabel":   func(v string) string { return model.StatusLabel(lang, v) },
		"statusClass":   model.StatusClass,
		"modeLabel":     func(v string) string { return model.ModeLabel(lang, v) },
		"actionLabel":   func(v string) string { return model.ActionLabel(lang, v) },
		"logLevelClass": model.LogLevelClass,
		"logLevelLabel": model.LogLevelLabel,
		"timeAgo":       func(t time.Time) string { return TimeAgoLang(lang, t) },
		"shortID":       model.ShortID,
		"orDash": func(s string) string {
			if s == "" {
				return "—"
			}
			return s
		},
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				key, _ := kv[i].(string)
				m[key] = kv[i+1]
			}
			return m
		},
		"spark":         Spark,
		"humanSize":     model.HumanSize,
		"targetLabel":   func(v string) string { return model.TargetLabel(lang, v) },
		"categoryLabel": func(v string) string { return model.CategoryLabel(lang, v) },
		"uptime": func(sec int64) string {
			if sec <= 0 {
				return "—"
			}
			d := sec / 86400
			h := (sec % 86400) / 3600
			m := (sec % 3600) / 60
			switch {
			case d > 0:
				return fmt.Sprintf("%dh %dj", d, h)
			case h > 0:
				return fmt.Sprintf("%dj %dm", h, m)
			default:
				return fmt.Sprintf("%dm", m)
			}
		},
		"configCategories": func() []struct{ Key, Label string } {
			keys := []string{
				model.ConfigCatReplication, model.ConfigCatBinlog, model.ConfigCatInnoDB,
				model.ConfigCatConnection, model.ConfigCatSecurity, model.ConfigCatPerformance,
			}
			out := make([]struct{ Key, Label string }, 0, len(keys))
			for _, k := range keys {
				out = append(out, struct{ Key, Label string }{k, model.CategoryLabel(lang, k)})
			}
			return out
		},
	}
	tpl := template.New("base").Funcs(funcs)
	if _, err := tpl.ParseFS(files, "templates/*.html"); err != nil {
		return nil, err
	}
	return tpl, nil
}

// Render merender halaman "page" (nama template, mis. "dashboard") dengan layout
// memakai bahasa lang.
// RenderStandalone merender satu template tanpa layout (mis. halaman login).
func (r *Renderer) RenderStandalone(lang, name string, data map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	tpl, ok := r.tpl[i18n.Normalize(lang)]
	if !ok {
		tpl = r.tpl[i18n.Default]
	}
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (r *Renderer) Render(lang, page string, data map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	// layout memanggil sub-template dengan nama page.
	if _, ok := data["_page"]; !ok {
		data["_page"] = page
	}
	tpl, ok := r.tpl[i18n.Normalize(lang)]
	if !ok {
		tpl = r.tpl[i18n.Default]
	}
	if err := tpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Layout menambahkan data umum (navigasi, judul, mode engine, tema, bahasa) ke
// data halaman.
func Layout(lang, active, title, subtitle, engineMode, theme string, page map[string]any) map[string]any {
	lang = i18n.Normalize(lang)
	out := map[string]any{
		"Active":          active,
		"Title":           title,
		"Subtitle":        subtitle,
		"EngineModeLabel": model.ModeLabel(lang, engineMode),
		"Theme":           model.EffectiveTheme(theme),
		"ThemePref":       model.NormalizeTheme(theme),
		"ThemeLabel":      model.ThemeLabel(lang, model.EffectiveTheme(theme)),
		"Lang":            lang,
		"LangLabel":       i18n.Label(lang),
		"JSStrings":       template.JS(toJSON(jsStrings(lang))),
	}
	for k, v := range page {
		out[k] = v
	}
	return out
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TimeAgo memformat waktu relatif pada bahasa default.
func TimeAgo(t time.Time) string { return TimeAgoLang(i18n.Default, t) }

// TimeAgoLang memformat waktu relatif pada bahasa tertentu.
func TimeAgoLang(lang string, t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < 10*time.Second:
		return i18n.T(lang, "time.just_now")
	case d < time.Minute:
		return i18n.T(lang, "time.seconds_ago", int(d.Seconds()))
	case d < time.Hour:
		return i18n.T(lang, "time.minutes_ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return i18n.T(lang, "time.hours_ago", int(d.Hours()))
	default:
		return i18n.T(lang, "time.days_ago", int(d.Hours()/24))
	}
}

// SparkData adalah data untuk template sparkline.
type SparkData struct {
	ID       string
	Color    string
	LinePath string
	FillPath string
}

// jsStrings mengembalikan kamus untuk JavaScript. Semua kunci diekspor dengan
// prefiks aslinya (mis. "theme.dark"), ditambah alias tanpa prefiks untuk kunci
// "js.*" agar pemakaian di JS tetap singkat: tr("save").
func jsStrings(lang string) map[string]string {
	all := i18n.Export(lang, "")
	out := make(map[string]string, len(all)*2)
	for k, v := range all {
		out[k] = v
		if strings.HasPrefix(k, "js.") {
			out[strings.TrimPrefix(k, "js.")] = v
		}
	}
	return out
}

// Spark membangun path SVG sparkline dari deret nilai.
func Spark(id string, series []float64, color string) SparkData {
	d := SparkData{ID: id, Color: color}
	const w, h = 100.0, 28.0
	n := len(series)
	if n == 0 {
		d.LinePath = "M0 14 L100 14"
		d.FillPath = "M0 28 L100 28 Z"
		return d
	}
	minV, maxV := series[0], series[0]
	for _, v := range series {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if maxV-minV < 1e-9 {
		maxV = minV + 1
	}
	pts := make([][2]float64, n)
	for i, v := range series {
		x := 0.0
		if n > 1 {
			x = float64(i) / float64(n-1) * w
		}
		y := h - (v-minV)/(maxV-minV)*(h-4) - 2
		pts[i] = [2]float64{x, y}
	}
	var line strings.Builder
	for i, p := range pts {
		if i == 0 {
			fmt.Fprintf(&line, "M%.1f %.1f", p[0], p[1])
		} else {
			fmt.Fprintf(&line, " L%.1f %.1f", p[0], p[1])
		}
	}
	d.LinePath = line.String()
	var fill strings.Builder
	fmt.Fprintf(&fill, "M%.1f %.1f", pts[0][0], h)
	for _, p := range pts {
		fmt.Fprintf(&fill, " L%.1f %.1f", p[0], p[1])
	}
	fmt.Fprintf(&fill, " L%.1f %.1f Z", pts[n-1][0], h)
	d.FillPath = fill.String()
	return d
}

// Round1 membulatkan ke satu desimal.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

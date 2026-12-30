package ui

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

// NodeCard adalah data tambahan untuk kartu node pada halaman detail.
type NodeCard struct {
	*model.Node
	IsPrimary    bool
	IsMember     bool
	Type         string
	Info         *model.ServerInfo
	InfoError    string
	CanQuery     bool
	CanBePrimary bool
	CanRemove    bool
	Overrides    int
}

// HasInfo melaporkan apakah info runtime tersedia.
func (n NodeCard) HasInfo() bool { return n.Info != nil }

// TopologyView menyiapkan data tambahan halaman detail cluster.
type ClusterView struct {
	*model.Cluster
	PrimaryNode *model.Node
	NodeCards   []NodeCard
	TopologySVG template.HTML
	Jobs        []*model.Job
	Events      []*model.Event
	CanPromote  bool
	QuorumLabel string
	LastQPS     int
	LastConn    int
	LastCPU     float64
}

// BuildClusterView mempersiapkan data halaman detail cluster.
// BuildClusterViewWithNodes seperti BuildClusterView, tetapi memakai NodeView hasil
// inspeksi live (info runtime) untuk kartu node.
func BuildClusterViewWithNodes(c *model.Cluster, nodes []engine.NodeView, jobs []*model.Job, events []*model.Event) *ClusterView {
	return BuildClusterViewWithNodesLang(i18n.Default, c, nodes, jobs, events)
}

// BuildClusterViewWithNodesLang seperti BuildClusterViewWithNodes, dengan
// label yang diterjemahkan ke bahasa lang.
func BuildClusterViewWithNodesLang(lang string, c *model.Cluster, nodes []engine.NodeView, jobs []*model.Job, events []*model.Event) *ClusterView {
	v := BuildClusterViewLang(lang, c, jobs, events)
	if len(nodes) == 0 {
		return v
	}
	cards := make([]NodeCard, 0, len(nodes))
	for _, nv := range nodes {
		cards = append(cards, NodeCard{
			Node:         nv.Node,
			IsPrimary:    nv.IsPrimary,
			IsMember:     nv.IsMember,
			Type:         c.Type,
			Info:         nv.Info,
			InfoError:    nv.InfoError,
			CanQuery:     nv.CanQuery,
			CanBePrimary: nv.CanBePrimary,
			CanRemove:    canRemoveNode(c, nv.Node),
			Overrides:    len(nv.Node.Overrides),
		})
	}
	v.NodeCards = cards
	return v
}

func BuildClusterView(c *model.Cluster, jobs []*model.Job, events []*model.Event) *ClusterView {
	return BuildClusterViewLang(i18n.Default, c, jobs, events)
}

// BuildClusterViewLang seperti BuildClusterView, dengan label berbahasa lang.
func BuildClusterViewLang(lang string, c *model.Cluster, jobs []*model.Job, events []*model.Event) *ClusterView {
	v := &ClusterView{
		Cluster:     c,
		PrimaryNode: c.PrimaryNode(),
		Jobs:        jobs,
		Events:      events,
	}
	for _, nd := range c.Nodes {
		v.NodeCards = append(v.NodeCards, NodeCard{
			Node:      nd,
			IsPrimary: c.IsPrimary(nd),
			IsMember:  nd.Role == model.RoleMember,
			Type:      c.Type,
			CanQuery:  nd.Status == model.NodeOnline,
			CanBePrimary: nd.Status == model.NodeOnline && !c.IsPrimary(nd) &&
				(c.IsReplication() || c.IsSinglePrimary()),
			CanRemove: canRemoveNode(c, nd),
			Overrides: len(nd.Overrides),
		})
	}
	last := c.LastMetric()
	v.LastQPS = last.QPS
	v.LastConn = last.Conn
	v.LastCPU = last.CPU
	c.LastQPS = last.QPS
	c.LastConn = last.Conn
	v.TopologySVG = template.HTML(RenderTopologyLang(lang, c))
	v.CanPromote = c.IsReplication() || c.IsSinglePrimary() || c.IsPostgres()
	if c.IsGroupReplication() {
		total := c.TotalCount()
		major := total/2 + 1
		v.QuorumLabel = i18n.T(lang, "quorum.min_nodes", major, total)
	} else {
		v.QuorumLabel = i18n.T(lang, "quorum.one_primary")
	}
	return v
}

func esc(s string) string { return template.HTMLEscapeString(s) }

// Warna topologi memakai CSS variable agar otomatis mengikuti tema
// (lihat --cm-topo-* di web/src/app.css).
func roleColor(nd *model.Node, c *model.Cluster) (fill, stroke, text string) {
	switch {
	case c.IsPrimary(nd):
		return "var(--cm-topo-primary-fill)", "var(--cm-topo-primary-stroke)", "var(--cm-topo-primary-text)"
	case nd.Role == model.RoleMember:
		return "var(--cm-topo-member-fill)", "var(--cm-topo-member-stroke)", "var(--cm-topo-member-text)"
	default:
		return "var(--cm-topo-replica-fill)", "var(--cm-topo-replica-stroke)", "var(--cm-topo-replica-text)"
	}
}

func statusDot(nd *model.Node) string {
	switch nd.Status {
	case model.NodeOnline:
		return "var(--cm-topo-online)"
	case model.NodeDeploying:
		return "var(--cm-topo-deploying)"
	case model.NodeRecovering:
		return "var(--cm-topo-recovering)"
	}
	return "var(--cm-topo-offline)"
}

// RenderTopology membuat SVG topologi cluster pada bahasa default.
func RenderTopology(c *model.Cluster) string { return RenderTopologyLang(i18n.Default, c) }

// RenderTopologyLang membuat SVG topologi cluster dengan teks berbahasa lang.
func RenderTopologyLang(lang string, c *model.Cluster) string {
	switch {
	case len(c.Nodes) == 0:
		return `<div class="py-12 text-center text-xs text-slate-500">` + i18n.T(lang, "cluster.no_nodes") + `</div>`
	case c.IsGroupReplication():
		return renderGroupTopology(c)
	default:
		return renderReplTopology(c)
	}
}

// renderReplTopology: primary di tengah atas, replica per baris di bawah.
func renderReplTopology(c *model.Cluster) string {
	primary := c.PrimaryNode()
	var replicas []*model.Node
	for _, nd := range c.Nodes {
		if primary == nil || nd.ID != primary.ID {
			replicas = append(replicas, nd)
		}
	}
	perRow := 3
	if len(replicas) < perRow {
		perRow = len(replicas)
		if perRow == 0 {
			perRow = 1
		}
	}
	nw, nh := 190, 78
	gap := 34
	rows := (len(replicas) + perRow - 1) / perRow
	if rows == 0 {
		rows = 1
	}
	width := max(perRow*(nw+gap)+gap, 420)
	if len(replicas) == 0 {
		width = 420
	}
	height := 96 + rows*(nh+gap) + gap
	centerX := float64(width) / 2

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" class="w-full min-w-[420px]" xmlns="http://www.w3.org/2000/svg">`, width, height)
	b.WriteString(`<defs>
<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="var(--cm-topo-line)"/></marker>
</defs>`)

	var primaryPos *[2]float64
	if primary != nil {
		px := centerX - float64(nw)/2
		py := 8.0
		primaryPos = &[2]float64{centerX, py + float64(nh)}
		drawNodeCard(&b, int(px), int(py), nw, nh, primary, c, true)
	}

	for i, nd := range replicas {
		row := i / perRow
		col := i % perRow
		rowCount := perRow
		if row == rows-1 && len(replicas)%perRow != 0 {
			rowCount = len(replicas) % perRow
		}
		rowWidth := rowCount*(nw+gap) - gap
		startX := (width - rowWidth) / 2
		x := startX + col*(nw+gap)
		y := 96 + row*(nh+gap)
		if primaryPos != nil {
			sx := *primaryPos
			tx := float64(x) + float64(nw)/2
			ty := float64(y)
			midY := (sx[1] + ty) / 2
			fmt.Fprintf(&b, `<path d="M%.0f %.0f C%.0f %.0f %.0f %.0f %.0f %.0f" fill="none" stroke="var(--cm-topo-line)" stroke-width="1.6" stroke-dasharray="5 4" marker-end="url(#arrow)"/>`,
				sx[0], sx[1], sx[0], midY, tx, midY, tx, ty-2)
		}
		drawNodeCard(&b, int(x), int(y), nw, nh, nd, c, false)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// renderGroupTopology: founder di pusat atas, anggota lain melingkar di bawah.
func renderGroupTopology(c *model.Cluster) string {
	founder := c.PrimaryNode()
	if founder == nil {
		founder = c.Nodes[0]
	}
	var members []*model.Node
	for _, nd := range c.Nodes {
		if nd.ID != founder.ID {
			members = append(members, nd)
		}
	}
	nw, nh := 190, 78
	gap := 34
	colCount := len(c.Nodes)
	if colCount > 4 {
		colCount = 4
	}
	if colCount < 1 {
		colCount = 1
	}
	width := colCount*(nw+gap) + gap
	if width < 420 {
		width = 420
	}
	rows := (len(members) + 3) / 4
	if rows == 0 {
		rows = 1
	}
	height := 96 + rows*(nh+gap) + gap
	centerX := float64(width) / 2

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" class="w-full min-w-[420px]" xmlns="http://www.w3.org/2000/svg">`, width, height)
	b.WriteString(`<defs><linearGradient id="gr-mesh" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="var(--cm-topo-mesh-weak)"/><stop offset="100%" stop-color="transparent"/></linearGradient></defs>`)

	fx := centerX - float64(nw)/2
	fy := 8.0
	founderAnchor := [2]float64{centerX, fy + float64(nh)}

	// posisi anggota
	type pos struct{ x, y float64 }
	positions := make([]pos, 0, len(members))
	perRow := 4
	for i := range members {
		row := i / perRow
		col := i % perRow
		rowCount := perRow
		if row == rows-1 && len(members)%perRow != 0 {
			rowCount = len(members) % perRow
		}
		rowWidth := rowCount*(nw+gap) - gap
		startX := (width - rowWidth) / 2
		positions = append(positions, pos{float64(startX + col*(nw+gap)), float64(100 + row*(nh+gap))})
	}

	// garis mesh antar anggota
	for i := 0; i < len(positions); i++ {
		for j := i + 1; j < len(positions); j++ {
			a, bb := positions[i], positions[j]
			fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="var(--cm-topo-mesh-weak)" stroke-width="1.2"/>`,
				a.x+float64(nw)/2, a.y+float64(nh)/2, bb.x+float64(nw)/2, bb.y+float64(nh)/2)
		}
	}
	// garis founder ke anggota
	for _, p := range positions {
		fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="var(--cm-topo-mesh-strong)" stroke-width="1.4" stroke-dasharray="4 4"/>`,
			founderAnchor[0], founderAnchor[1], p.x+float64(nw)/2, p.y)
	}

	drawNodeCard(&b, int(fx), int(fy), nw, nh, founder, c, c.IsSinglePrimary())
	for i, nd := range members {
		drawNodeCard(&b, int(positions[i].x), int(positions[i].y), nw, nh, nd, c, false)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func drawNodeCard(b *strings.Builder, x, y, w, h int, nd *model.Node, c *model.Cluster, highlight bool) {
	fill, stroke, roleTxt := roleColor(nd, c)
	role := strings.ToUpper(nd.Role)
	strokeW := 1.5
	if highlight {
		strokeW = 2
	}
	// Kartu node dapat diklik: membungkusnya dengan <a> menuju halaman detail.
	href := fmt.Sprintf("/clusters/%s/nodes/%s", esc(c.ID), esc(nd.ID))
	fmt.Fprintf(b, `<a href="%s" class="topo-node" data-topo-node="%s">
<title>%s — %s</title>
<g>
<rect x="%d" y="%d" width="%d" height="%d" rx="14" fill="%s" stroke="%s" stroke-width="%.1f"/>
<circle cx="%d" cy="%d" r="4" fill="%s"/>
<text x="%d" y="%d" fill="var(--cm-topo-title)" font-size="13" font-weight="600" font-family="ui-sans-serif,system-ui">%s</text>
<text x="%d" y="%d" fill="%s" font-size="9.5" font-weight="700" letter-spacing="1" font-family="ui-monospace,monospace">%s</text>
<text x="%d" y="%d" fill="var(--cm-topo-muted)" font-size="10.5" font-family="ui-monospace,monospace">%s</text>
<text x="%d" y="%d" fill="var(--cm-topo-faint)" font-size="10" font-family="ui-monospace,monospace">%s</text>
</g>
</a>`,
		href, esc(nd.ID), esc(nd.Name), esc(nd.Host),
		x, y, w, h, fill, stroke, strokeW,
		x+16, y+20, statusDot(nd),
		x+28, y+24, esc(nd.Name),
		x+16, y+42, roleTxt, esc(role),
		x+16, y+59, esc(nd.Host),
		x+16, y+73, fmt.Sprintf("port %d · sid %d", nd.Port, nd.ServerID),
	)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// canRemoveNode melaporkan apakah node boleh dihapus dari cluster.
// Node primary tidak boleh (harus switchover dulu), node terakhir tidak boleh,
// dan group replication tidak boleh turun di bawah tiga anggota agar kuorum
// tetap terjaga.
func canRemoveNode(c *model.Cluster, nd *model.Node) bool {
	if c == nil || nd == nil {
		return false
	}
	if len(c.Nodes) <= 1 {
		return false
	}
	if c.IsPrimary(nd) {
		return false
	}
	if c.IsGroupReplication() && len(c.Nodes)-1 < 3 {
		return false
	}
	return true
}

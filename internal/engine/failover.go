// Deteksi kegagalan primary dan rekomendasi kandidat failover.
//
// Dua tingkat didukung:
//   - Semi-otomatis (default): sistem mendeteksi primary hilang dan memberi
//     rekomendasi kandidat; operator menekan tombol untuk mempromosikan.
//   - Otomatis: bila diaktifkan di settings, kandidat terbaik langsung
//     dipromosikan lewat aksi promote yang sudah ada.
package engine

import (
	"sort"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// FailoverCandidate adalah satu kandidat promosi.
type FailoverCandidate struct {
	NodeID   string  `json:"node_id"`
	NodeName string  `json:"node_name"`
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Lag      float64 `json:"lag"`
	Role     string  `json:"role"`
	// Score lebih tinggi = lebih baik (lag kecil, online, bukan primary).
	Score float64 `json:"score"`
	// Recommended menandai kandidat terbaik.
	Recommended bool `json:"recommended"`
}

// FailoverStatus merangkum kondisi failover sebuah cluster.
type FailoverStatus struct {
	ClusterID   string `json:"cluster_id"`
	ClusterName string `json:"cluster_name"`
	Type        string `json:"type"`
	// PrimaryMissing bernilai true bila cluster seharusnya punya primary tetapi
	// tidak ada node primary yang online.
	PrimaryMissing bool                `json:"primary_missing"`
	PrimaryName    string              `json:"primary_name,omitempty"`
	PrimaryOnline  bool                `json:"primary_online"`
	Candidates     []FailoverCandidate `json:"candidates,omitempty"`
	// AutoFailover menandai apakah promosi otomatis diaktifkan.
	AutoFailover bool `json:"auto_failover"`
	// Reason menjelaskan mengapa failover tersedia/tidak tersedia.
	Reason string `json:"reason,omitempty"`
}

// failoverEligible melaporkan apakah cluster mendukung promosi.
func failoverEligible(c *model.Cluster) bool {
	if c == nil {
		return false
	}
	// Replication dan GR single-primary mendukung promosi.
	return c.IsReplication() || c.IsSinglePrimary()
}

// FailoverStatus menghitung status failover satu cluster.
func (e *Engine) FailoverStatus(clusterID string) *FailoverStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		return nil
	}
	st := &FailoverStatus{
		ClusterID: c.ID, ClusterName: c.Name, Type: c.Type,
		AutoFailover: e.st.Settings.Failover.Auto,
	}
	if !failoverEligible(c) {
		st.Reason = "topology does not support promotion"
		return st
	}

	primary := c.PrimaryNode()
	if primary != nil {
		st.PrimaryName = primary.Name
		st.PrimaryOnline = primary.Status == model.NodeOnline
	}
	// Primary dianggap hilang bila tidak ada di state atau sedang offline.
	st.PrimaryMissing = primary == nil || primary.Status != model.NodeOnline

	// Kandidat: node online selain primary, diurutkan berdasarkan skor.
	for _, nd := range c.Nodes {
		if nd == nil || nd.Status != model.NodeOnline {
			continue
		}
		if primary != nil && nd.ID == primary.ID {
			continue
		}
		// Group replication: jangan promosikan anggota yang tidak ONLINE.
		if c.IsGroupReplication() && nd.MemberState != "" && nd.MemberState != "ONLINE" {
			continue
		}
		st.Candidates = append(st.Candidates, FailoverCandidate{
			NodeID: nd.ID, NodeName: nd.Name, Host: nd.Host, Port: nd.Port,
			Lag: nd.Lag, Role: nd.Role, Score: candidateScore(nd),
		})
	}
	sort.SliceStable(st.Candidates, func(i, j int) bool {
		return st.Candidates[i].Score > st.Candidates[j].Score
	})
	if len(st.Candidates) > 0 {
		st.Candidates[0].Recommended = true
	}
	if !st.PrimaryMissing {
		st.Reason = "primary is online"
	} else if len(st.Candidates) == 0 {
		st.Reason = "no online candidate available"
	}
	return st
}

// candidateScore memberi nilai kandidat: lag kecil lebih baik, dan node yang
// sebelumnya secondary diutamakan dibanding member.
func candidateScore(nd *model.Node) float64 {
	score := 100.0
	// Penalti lag (maksimum 50 poin) agar replika paling segar menang.
	if nd.Lag > 0 {
		score -= min80(nd.Lag)
	}
	if nd.Role == model.RoleMember {
		score -= 5
	}
	// Node yang baru saja terlihat lebih dipercaya.
	if !nd.LastSeen.IsZero() {
		age := time.Since(nd.LastSeen).Seconds()
		if age > 60 {
			score -= 10
		}
	}
	return round1(score)
}

func min80(f float64) float64 {
	if f > 50 {
		return 50
	}
	return f
}

// ListFailoverStatus mengembalikan status failover semua cluster yang relevan.
func (e *Engine) ListFailoverStatus() []FailoverStatus {
	e.mu.Lock()
	ids := make([]string, 0, len(e.st.Clusters))
	for _, c := range e.st.Clusters {
		if failoverEligible(c) {
			ids = append(ids, c.ID)
		}
	}
	e.mu.Unlock()

	out := make([]FailoverStatus, 0, len(ids))
	for _, id := range ids {
		if st := e.FailoverStatus(id); st != nil {
			out = append(out, *st)
		}
	}
	return out
}

// MaybeAutoFailover mempromosikan kandidat terbaik bila failover otomatis
// diaktifkan dan primary benar-benar hilang. Mengembalikan job promote bila
// tindakan diambil. Dipanggil oleh loop monitoring.
//
// Aman dipanggil sambil tidak memegang lock.
func (e *Engine) MaybeAutoFailover(clusterID string) (*model.Job, error) {
	e.mu.Lock()
	enabled := e.st.Settings.Failover.Auto
	e.mu.Unlock()
	if !enabled {
		return nil, nil
	}
	st := e.FailoverStatus(clusterID)
	if st == nil || !st.PrimaryMissing || len(st.Candidates) == 0 {
		return nil, nil
	}
	cand := st.Candidates[0]
	// Jangan spam: lewati bila sudah ada job berjalan pada cluster ini.
	e.mu.Lock()
	busy := e.hasRunningJobLocked(clusterID)
	e.mu.Unlock()
	if busy {
		return nil, nil
	}
	return e.Action(clusterID, ActionRequest{Action: "promote", NodeID: cand.NodeID})
}

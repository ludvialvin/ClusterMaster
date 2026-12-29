// Riwayat query console: disimpan in-memory, dibatasi jumlahnya agar tidak
// memakan memori tanpa batas.
package model

import "time"

// QueryHistoryItem adalah satu entri riwayat query console.
type QueryHistoryItem struct {
	ClusterID   string    `json:"cluster_id"`
	ClusterName string    `json:"cluster_name,omitempty"`
	NodeID      string    `json:"node_id,omitempty"`
	NodeName    string    `json:"node_name,omitempty"`
	Statement   string    `json:"statement"`
	Kind        string    `json:"kind,omitempty"`
	Success     bool      `json:"success"`
	RowCount    int       `json:"row_count,omitempty"`
	Affected    int64     `json:"affected,omitempty"`
	DurationMS  float64   `json:"duration_ms,omitempty"`
	Error       string    `json:"error,omitempty"`
	At          time.Time `json:"at"`
}

// MaxQueryHistory adalah jumlah maksimum entri riwayat yang disimpan.
const MaxQueryHistory = 50

// QueryHistory menyimpan riwayat query console secara in-memory.
type QueryHistory struct {
	items []QueryHistoryItem
}

// NewQueryHistory membuat riwayat kosong.
func NewQueryHistory() *QueryHistory { return &QueryHistory{} }

// Add menambahkan entri baru; entri tertua dibuang bila melebihi batas.
// Lagi pula entri terbaru selalu di indeks 0.
func (h *QueryHistory) Add(item QueryHistoryItem) {
	h.items = append([]QueryHistoryItem{item}, h.items...)
	if len(h.items) > MaxQueryHistory {
		h.items = h.items[:MaxQueryHistory]
	}
}

// List mengembalikan salinan riwayat (terbaru dulu), maksimal limit entri.
func (h *QueryHistory) List(limit int) []QueryHistoryItem {
	if limit <= 0 || limit > len(h.items) {
		limit = len(h.items)
	}
	out := make([]QueryHistoryItem, limit)
	copy(out, h.items[:limit])
	return out
}

// Clear mengosongkan riwayat.
func (h *QueryHistory) Clear() { h.items = nil }

// Len mengembalikan jumlah entri tersimpan.
func (h *QueryHistory) Len() int { return len(h.items) }

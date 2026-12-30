// Audit log: mencatat aksi pengguna yang berdampak (query, perubahan
// konfigurasi, restore backup, perubahan pengaturan) untuk penelusuran.
package model

import "time"

// AuditEntry adalah satu baris catatan audit.
type AuditEntry struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	// Actor adalah identitas pelaku. Tanpa autentikasi, nilainya alamat klien
	// (IP) atau "local" bila tidak diketahui.
	Actor     string `json:"actor"`
	Action    string `json:"action"` // query | config_update | restore | settings | deploy | ...
	ClusterID string `json:"cluster_id,omitempty"`
	Cluster   string `json:"cluster_name,omitempty"`
	Node      string `json:"node_name,omitempty"`
	// Summary adalah ringkasan singkat aksi (mis. pernyataan SQL pertama).
	Summary string `json:"summary,omitempty"`
	// Success menandai apakah aksi berhasil.
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	// IP adalah alamat klien bila tersedia.
	IP string `json:"ip,omitempty"`
}

// MaxAuditEntries adalah jumlah maksimum catatan audit yang disimpan.
const MaxAuditEntries = 1000

// AuditLog menyimpan catatan audit secara in-memory dengan batas ukuran.
type AuditLog struct {
	entries []AuditEntry
}

// NewAuditLog membuat audit log kosong.
func NewAuditLog() *AuditLog { return &AuditLog{} }

// Add menambahkan entri; entri tertua dibuang bila melebihi MaxAuditEntries.
// Mengembalikan pointer ke entri yang baru ditambahkan (untuk di-ID oleh pemanggil).
func (a *AuditLog) Add(e AuditEntry) {
	a.entries = append(a.entries, e)
	if len(a.entries) > MaxAuditEntries {
		a.entries = a.entries[len(a.entries)-MaxAuditEntries:]
	}
}

// List mengembalikan salinan entri (terbaru dulu) dengan filter opsional.
// limit <= 0 berarti semua.
func (a *AuditLog) List(limit int) []AuditEntry {
	n := len(a.entries)
	if n == 0 {
		return []AuditEntry{}
	}
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]AuditEntry, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, a.entries[i])
	}
	return out
}

// Filter mengembalikan entri terbaru yang cocok dengan aksi/cluster/tanda sukses.
func (a *AuditLog) Filter(action, clusterID string, onlyFailed bool, limit int) []AuditEntry {
	n := len(a.entries)
	if n == 0 {
		return []AuditEntry{}
	}
	if limit <= 0 {
		limit = 100
	}
	out := make([]AuditEntry, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		e := a.entries[i]
		if action != "" && e.Action != action {
			continue
		}
		if clusterID != "" && e.ClusterID != clusterID {
			continue
		}
		if onlyFailed && e.Success {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Clear mengosongkan audit log.
func (a *AuditLog) Clear() { a.entries = nil }

// Len mengembalikan jumlah entri.
func (a *AuditLog) Len() int { return len(a.entries) }

// Template cluster: menyimpan konfigurasi deploy agar dapat dipakai ulang.
package model

import "time"

// ClusterTemplate menyimpan konfigurasi deploy yang bisa dipakai ulang.
// Template tidak menyimpan kredensial (password) secara sengaja.
type ClusterTemplate struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Topology  string    `json:"topology"`
	Version   string    `json:"version"`
	Mode      string    `json:"mode"`
	NodeCount int       `json:"node_count"`
	NodeNames []string  `json:"node_names,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

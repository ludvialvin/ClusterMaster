// Point-in-time recovery: membaca posisi binlog saat ini dan menyusun panduan
// restore ke titik waktu tertentu.
package engine

import (
	"strconv"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// PITRInfo merangkum posisi binlog sebuah cluster untuk PITR.
type PITRInfo struct {
	ClusterID   string `json:"cluster_id"`
	ClusterName string `json:"cluster_name"`
	NodeID      string `json:"node_id,omitempty"`
	NodeName    string `json:"node_name,omitempty"`
	// GTIDExecuted adalah GTID terakhir yang dieksekusi (bila GTID aktif).
	GTIDExecuted string `json:"gtid_executed,omitempty"`
	// BinlogFile dan BinlogPos adalah koordinat binlog saat ini.
	BinlogFile string `json:"binlog_file,omitempty"`
	BinlogPos  int64  `json:"binlog_pos,omitempty"`
	// Error diisi bila posisi tidak dapat dibaca.
	Error string `json:"error,omitempty"`
}

// PITRPosition membaca posisi binlog node primary (atau node tertentu).
func (e *Engine) PITRPosition(clusterID, nodeID string) *PITRInfo {
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil
	}
	info := &PITRInfo{ClusterID: c.ID, ClusterName: c.Name}
	var nd *model.Node
	var idx int
	if nodeID != "" {
		nd, idx = e.findNodeLocked(c, nodeID)
	} else {
		nd = c.PrimaryNode()
		if nd != nil {
			idx = indexOfNode(c.Nodes, nd.ID)
		}
	}
	if nd == nil {
		e.mu.Unlock()
		info.Error = e.tr("err.no_target_node")
		return info
	}
	if nd.Status != model.NodeOnline {
		e.mu.Unlock()
		info.NodeID, info.NodeName = nd.ID, nd.Name
		info.Error = e.tr("err.node_offline_named", nd.Name)
		return info
	}
	spec := specForNode(c, nd, idx)
	info.NodeID, info.NodeName = nd.ID, nd.Name
	e.mu.Unlock()

	pos, err := e.provisionerForCluster(c).BinlogPosition(e.ctx, spec)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.GTIDExecuted = pos.GTIDExecuted
	info.BinlogFile = pos.File
	info.BinlogPos = pos.Position
	return info
}

// PITRGuidance menyusun langkah restore PITR untuk sebuah backup: perintah
// restore dump lalu replay binlog sampai titik waktu tertentu.
//
// Waktu `until` ditulis apa adanya (mis. "2026-12-30 10:15:00") karena validasi
// format diserahkan ke MySQL saat replay.
func PITRGuidance(b *model.Backup, until string) []string {
	if b == nil {
		return nil
	}
	var steps []string
	dump := b.FileName
	if dump == "" {
		dump = "backup.sql.gz"
	}
	steps = append(steps, "mysql -u root -p < "+strings.TrimSuffix(dump, ".gpg"))
	if b.GTIDExecuted != "" {
		steps = append(steps, "mysql -u root -p -e \"SET GLOBAL gtid_purged='"+b.GTIDExecuted+"'\"")
		if until != "" {
			steps = append(steps, "mysqlbinlog --skip-gtids --stop-datetime=\""+until+"\" <binlog files> | mysql -u root -p")
		} else {
			steps = append(steps, "mysqlbinlog --skip-gtids <binlog files> | mysql -u root -p")
		}
		return steps
	}
	start := b.BinlogFile
	if start == "" {
		start = "binlog.000001"
	}
	if until != "" {
		steps = append(steps,
			"mysqlbinlog --start-position="+strconv.FormatInt(b.BinlogPos, 10)+" --stop-datetime=\""+until+"\" "+start+" | mysql -u root -p")
	} else {
		steps = append(steps,
			"mysqlbinlog --start-position="+strconv.FormatInt(b.BinlogPos, 10)+" "+start+" | mysql -u root -p")
	}
	return steps
}

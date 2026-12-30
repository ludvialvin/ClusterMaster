// Rolling upgrade versi MySQL node demi node dengan health check.
package engine

import (
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// UpgradeRequest adalah permintaan rolling upgrade.
type UpgradeRequest struct {
	// Version adalah target versi MySQL (harus ada di SupportedVersions).
	Version string `json:"version"`
	// NodeIDs membatasi node yang di-upgrade (kosong = semua node).
	NodeIDs []string `json:"node_ids,omitempty"`
}

// upgradeOrder mengembalikan urutan node untuk rolling upgrade: replika/member
// lebih dulu, primary terakhir, agar cluster tetap punya primary selama proses.
func upgradeOrder(c *model.Cluster) []*model.Node {
	var secondaries, primaries []*model.Node
	primary := c.PrimaryNode()
	for _, nd := range c.Nodes {
		if nd == nil {
			continue
		}
		if primary != nil && nd.ID == primary.ID {
			primaries = append(primaries, nd)
			continue
		}
		secondaries = append(secondaries, nd)
	}
	return append(secondaries, primaries...)
}

// runUpgrade menjalankan rolling upgrade: tiap node di-upgrade satu per satu
// dan harus sehat kembali sebelum lanjut ke node berikutnya.
func (e *Engine) runUpgrade(jobID, clusterID string, req UpgradeRequest) error {
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	if c.Mode != model.ModeSSH {
		return e.errT("err.upgrade_ssh_only")
	}
	prov := e.provisionerForCluster(c)
	log := e.logger(jobID)

	// Tentukan node yang akan di-upgrade sesuai permintaan.
	allowed := map[string]bool{}
	for _, id := range req.NodeIDs {
		allowed[id] = true
	}
	var targets []*model.Node
	for _, nd := range upgradeOrder(c) {
		if len(allowed) > 0 && !allowed[nd.ID] {
			continue
		}
		targets = append(targets, nd)
	}
	if len(targets) == 0 {
		return e.errT("err.upgrade_no_nodes")
	}

	e.jobLog(jobID, "info", "log.upgrade.begin", req.Version, len(targets))
	upgraded := 0
	for _, nd := range targets {
		idx := indexOfNode(c.Nodes, nd.ID)
		spec := specForNode(c, nd, idx)
		spec.Version = req.Version
		e.jobLog(jobID, "info", "log.upgrade.node", nd.Name, req.Version)

		// 1. Upgrade paket MySQL di host.
		if err := prov.UpgradeMySQL(e.ctx, spec, req.Version, log); err != nil {
			return e.wrapErr("err.upgrade_failed", nd.Name, err)
		}
		// 2. Health check: node harus kembali online sebelum lanjut.
		if err := e.waitNodeHealthy(jobID, clusterID, nd.ID, 90*time.Second); err != nil {
			return e.wrapErr("err.upgrade_health", nd.Name, err)
		}
		// 3. Catat versi baru pada state.
		e.mu.Lock()
		if cl := e.findClusterLocked(clusterID); cl != nil {
			if x, _ := e.findNodeLocked(cl, nd.ID); x != nil {
				x.MySQLVersion = req.Version
			}
			e.saveLocked()
		}
		e.mu.Unlock()

		upgraded++
		e.jobLog(jobID, "ok", "log.upgrade.node_ok", nd.Name, req.Version)
	}

	// Setelah semua node berhasil, perbarui versi cluster.
	e.mu.Lock()
	if cl := e.findClusterLocked(clusterID); cl != nil {
		cl.Version = req.Version
		cl.UpdatedAt = time.Now()
		e.saveLocked()
	}
	e.mu.Unlock()
	e.jobLog(jobID, "ok", "log.upgrade.done", upgraded, req.Version)
	return nil
}

// waitNodeHealthy menunggu node kembali online setelah upgrade.
func (e *Engine) waitNodeHealthy(jobID, clusterID, nodeID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	c := e.GetCluster(clusterID)
	if c == nil {
		return e.errT("err.cluster_not_found")
	}
	prov := e.provisionerForCluster(c)
	for time.Now().Before(deadline) {
		if e.ctx.Err() != nil {
			return e.ctx.Err()
		}
		idx := indexOfNode(c.Nodes, nodeID)
		if idx >= 0 {
			spec := specForNode(c, c.Nodes[idx], idx)
			if stats, err := prov.Rescan(e.ctx, spec, nil); err == nil && stats.Online {
				e.mu.Lock()
				if cl := e.findClusterLocked(clusterID); cl != nil {
					if x, _ := e.findNodeLocked(cl, nodeID); x != nil {
						applyStatsToNode(x, stats)
						x.MissedPolls = 0
					}
					e.saveLocked()
				}
				e.mu.Unlock()
				return nil
			}
		}
		time.Sleep(3 * time.Second)
	}
	return e.errT("err.upgrade_health_timeout")
}

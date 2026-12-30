// Monitoring berkala untuk cluster mode SSH: mem-poll status node via SSH agar
// metrik dan status tetap segar tanpa harus membuka halaman.
package engine

import (
	"sync"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// defaultMonitorInterval adalah jeda polling bawaan (detik).
const defaultMonitorInterval = 30

// minMonitorInterval adalah jeda polling minimum agar tidak membanjiri host.
const minMonitorInterval = 10

// monitorIntervalLocked mengembalikan jeda polling aktif.
func (e *Engine) monitorIntervalLocked() time.Duration {
	secs := e.st.Settings.Monitor.IntervalSeconds
	if secs < minMonitorInterval {
		secs = defaultMonitorInterval
	}
	return time.Duration(secs) * time.Second
}

// monitorEnabledLocked melaporkan apakah polling berkala diaktifkan.
func (e *Engine) monitorEnabledLocked() bool {
	return e.st.Settings.Monitor.Enabled
}

// monitorLoopSSH menjalankan polling berkala untuk cluster mode SSH.
//
// Setiap interval ia memeriksa cluster SSH yang aktif, lalu menjalankan Rescan
// per node (satu koneksi SSH per node) dan memperbarui status, lag, dan metrik.
// Polling dilakukan di luar lock state agar tidak memblokir request lain.
func (e *Engine) monitorLoopSSH() {
	defer e.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	// lastRun menyimpan waktu polling terakhir (dilindungi mutex sendiri agar
	// tidak perlu memegang e.mu saat menunggu).
	var mu sync.Mutex
	last := time.Time{}

	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			e.mu.Lock()
			enabled := e.monitorEnabledLocked()
			interval := e.monitorIntervalLocked()
			e.mu.Unlock()
			if !enabled {
				continue
			}
			mu.Lock()
			due := time.Since(last) >= interval
			if due {
				last = time.Now()
			}
			mu.Unlock()
			if !due {
				continue
			}
			e.pollSSHClusters()
		}
	}
}

// sshClusterSnapshot adalah salinan ringan cluster SSH untuk polling.
type sshClusterSnapshot struct {
	id      string
	name    string
	mode    string
	engine  string
	specs   []NodeSpec
	nodeIDs []string
}

// pollSSHClusters mengambil snapshot cluster SSH lalu me-rescan tiap node.
func (e *Engine) pollSSHClusters() {
	e.mu.Lock()
	snaps := make([]sshClusterSnapshot, 0, len(e.st.Clusters))
	for _, c := range e.st.Clusters {
		if c.Mode != model.ModeSSH {
			continue
		}
		if c.Status == model.StatusDeploying {
			continue
		}
		// Lewati cluster yang sedang sibuk agar tidak berebut koneksi/state.
		if e.hasRunningJobLocked(c.ID) {
			continue
		}
		s := sshClusterSnapshot{id: c.ID, name: c.Name, mode: c.Mode, engine: model.EngineOf(c)}
		for i, nd := range c.Nodes {
			s.specs = append(s.specs, specForNode(c, nd, i))
			s.nodeIDs = append(s.nodeIDs, nd.ID)
		}
		snaps = append(snaps, s)
	}
	e.mu.Unlock()

	for _, s := range snaps {
		if e.ctx.Err() != nil {
			return
		}
		// Pilih provisioner sesuai engine cluster (PostgreSQL punya polling sendiri).
		prov := e.provisionerFor(s.mode)
		if s.engine == model.EnginePostgres {
			prov = e.postgresSSH
		}
		for i, spec := range s.specs {
			if e.ctx.Err() != nil {
				return
			}
			stats, err := prov.Rescan(e.ctx, spec, nil)
			e.mu.Lock()
			if cl := e.findClusterLocked(s.id); cl != nil {
				if nd, _ := e.findNodeLocked(cl, s.nodeIDs[i]); nd != nil {
					if err == nil {
						applyStatsToNode(nd, stats)
					} else if nd.Status == model.NodeOnline {
						// Gagal menghubungi node: tandai offline setelah 3 kali
						// berturut-turut agar tidak bereaksi pada gangguan sesaat.
						nd.MissedPolls++
						if nd.MissedPolls >= 3 {
							nd.Status = model.NodeOffline
						}
					}
				}
			}
			e.mu.Unlock()
			if err == nil {
				e.mu.Lock()
				if cl := e.findClusterLocked(s.id); cl != nil {
					if nd, _ := e.findNodeLocked(cl, s.nodeIDs[i]); nd != nil {
						nd.MissedPolls = 0
					}
				}
				e.mu.Unlock()
			}
		}
		e.mu.Lock()
		if cl := e.findClusterLocked(s.id); cl != nil {
			e.pushMetricLocked(cl)
			e.computeStatusLocked(cl)
			e.saveLocked()
		}
		e.mu.Unlock()

		// Setelah status diperbarui, cek apakah perlu failover otomatis.
		if _, err := e.MaybeAutoFailover(s.id); err != nil {
			e.event(s.id, "", model.SeverityWarning, e.tr("event.failover.failed", err.Error()))
		}
	}
}

// PollSSHNow menjalankan polling SSH sekali secara sinkron (dipakai tombol
// "Periksa sekarang" dan pengujian).
func (e *Engine) PollSSHNow() { e.pollSSHClusters() }

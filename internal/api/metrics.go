// Endpoint /metrics dalam format teks Prometheus.
package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// apiMetrics mengekspor metrik cluster, node, dan backup dalam format
// exposition Prometheus (text/plain; version=0.0.4).
//
// Metrik yang diekspor:
//   - cm_cluster_status{cluster,type,topology}   1 bila status sehat
//   - cm_nodes_online / cm_nodes_total{cluster}
//   - cm_node_lag_seconds{cluster,node}
//   - cm_cluster_qps / cm_cluster_connections / cm_cluster_cpu
//   - cm_backup_last_timestamp_seconds{cluster,target,status}
//   - cm_backups_total{status}
//   - cm_jobs_running
func (s *Server) apiMetrics(w http.ResponseWriter, r *http.Request) {
	st := s.eng.Snapshot()
	if st == nil {
		http.Error(w, "state unavailable", http.StatusServiceUnavailable)
		return
	}

	var b strings.Builder
	writeHelp := func(name, typ, help string) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
	}
	esc := func(v string) string {
		return strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), `"`, `\"`)
	}

	// ---- cluster & node
	writeHelp("cm_cluster_status", "gauge",
		"1 when the cluster status is healthy, 0 otherwise")
	writeHelp("cm_nodes_online", "gauge", "Number of online nodes per cluster")
	writeHelp("cm_nodes_total", "gauge", "Total number of nodes per cluster")
	writeHelp("cm_cluster_qps", "gauge", "Last observed queries per second")
	writeHelp("cm_cluster_connections", "gauge", "Last observed client connections")
	writeHelp("cm_cluster_cpu", "gauge", "Last observed average CPU percent")
	writeHelp("cm_node_lag_seconds", "gauge", "Replication lag in seconds per node")

	for _, c := range st.Clusters {
		if c == nil {
			continue
		}
		healthy := 0
		if c.Status == "healthy" {
			healthy = 1
		}
		fmt.Fprintf(&b, "cm_cluster_status{cluster=%q,type=%q,topology=%q} %d\n",
			esc(c.Name), esc(c.Type), esc(c.Topology), healthy)
		fmt.Fprintf(&b, "cm_nodes_online{cluster=%q} %d\n", esc(c.Name), c.OnlineCount())
		fmt.Fprintf(&b, "cm_nodes_total{cluster=%q} %d\n", esc(c.Name), len(c.Nodes))
		last := c.LastMetric()
		fmt.Fprintf(&b, "cm_cluster_qps{cluster=%q} %d\n", esc(c.Name), last.QPS)
		fmt.Fprintf(&b, "cm_cluster_connections{cluster=%q} %d\n", esc(c.Name), last.Conn)
		fmt.Fprintf(&b, "cm_cluster_cpu{cluster=%q} %.2f\n", esc(c.Name), last.CPU)
		for _, nd := range c.Nodes {
			if nd == nil {
				continue
			}
			fmt.Fprintf(&b, "cm_node_lag_seconds{cluster=%q,node=%q} %.2f\n",
				esc(c.Name), esc(nd.Name), nd.Lag)
		}
	}

	// ---- backup
	writeHelp("cm_backup_last_timestamp_seconds", "gauge",
		"Timestamp of the most recent backup per cluster and target")
	writeHelp("cm_backups_total", "gauge", "Number of recorded backups by status")

	latest := map[string]*modelBackupRef{}
	statusCount := map[string]int{}
	for _, bk := range st.Backups {
		if bk == nil {
			continue
		}
		statusCount[bk.Status]++
		key := bk.ClusterID + "|" + bk.TargetID
		if cur, ok := latest[key]; !ok || bk.StartedAt.After(cur.At) {
			latest[key] = &modelBackupRef{
				Cluster: bk.ClusterName, Target: bk.TargetName,
				Status: bk.Status, At: bk.StartedAt,
			}
		}
	}
	for _, ref := range latest {
		fmt.Fprintf(&b, "cm_backup_last_timestamp_seconds{cluster=%q,target=%q,status=%q} %d\n",
			esc(ref.Cluster), esc(ref.Target), esc(ref.Status), ref.At.Unix())
	}
	for status, n := range statusCount {
		fmt.Fprintf(&b, "cm_backups_total{status=%q} %d\n", esc(status), n)
	}

	// ---- jobs
	writeHelp("cm_jobs_running", "gauge", "Number of currently running jobs")
	running := 0
	for _, j := range st.Jobs {
		if j != nil && j.Status == "running" {
			running++
		}
	}
	fmt.Fprintf(&b, "cm_jobs_running %d\n", running)

	// ---- uptime
	writeHelp("cm_uptime_seconds", "gauge", "Seconds since the process started")
	fmt.Fprintf(&b, "cm_uptime_seconds %d\n", int64(time.Since(startedAt).Seconds()))

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// modelBackupRef menyimpan referensi ringkas backup terakhir untuk metrik.
type modelBackupRef struct {
	Cluster string
	Target  string
	Status  string
	At      time.Time
}

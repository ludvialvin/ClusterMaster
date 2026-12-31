// Package engine berisi inti ClusterMaster: state, job runner, provisioner, dan hub SSE.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/notify"
	"github.com/clustermaster/clustermaster/internal/store"
)

const (
	maxEvents       = 300
	maxJobLogs      = 2000
	maxHistory      = 90
	maxHistoryLimit = 10000
	jobTimeout      = 20 * time.Minute
)

// SSEEvent adalah sebuah event yang dikirim ke klien melalui Server-Sent Events.
type SSEEvent struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Hub adalah pub/sub sederhana untuk SSE.
type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

// NewHub membuat Hub baru.
func NewHub() *Hub { return &Hub{subs: map[chan []byte]struct{}{}} }

// Subscribe mendaftarkan subscriber baru.
func (h *Hub) Subscribe() chan []byte {
	ch := make(chan []byte, 256)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe menghapus subscriber dan menutup channel-nya.
func (h *Hub) Unsubscribe(ch chan []byte) {
	h.mu.Lock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
	h.mu.Unlock()
}

// Broadcast mengirim payload JSON ke semua subscriber (non-blocking).
func (h *Hub) Broadcast(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- raw:
		default:
		}
	}
	h.mu.Unlock()
}

// Engine memegang state aplikasi dan menjalankan operasi cluster.
type Engine struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	st      *model.State
	store   *store.Store
	hub     *Hub
	sandbox *SandboxProvisioner
	provs   map[string]Provisioner

	// queryLog menyimpan riwayat query console (in-memory, dibatasi).
	queryLog *model.QueryHistory

	// auditLog mencatat aksi berdampak untuk penelusuran.
	auditLog *model.AuditLog

	// provisioner PostgreSQL (sandbox & SSH).
	postgresSandbox *PostgresSandboxProvisioner
	postgresSSH     Provisioner

	// notifier mengirim event ke webhook sesuai settings.webhook.
	notifier *notify.Client

	// alertLast menyimpan waktu alert terakhir per cluster dan jenis threshold.
	alertLast map[string]time.Time

	// lang menyimpan bahasa antarmuka aktif secara atomik agar dapat dibaca
	// tanpa mengambil e.mu (banyak pemanggil sudah memegang lock tersebut).
	lang atomic.Value
}

// New membuat Engine dari state yang sudah dimuat.
func New(st *model.State, storer *store.Store) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	normalizeState(st)
	sbx := NewSandboxProvisioner()
	e := &Engine{
		ctx:             ctx,
		cancel:          cancel,
		st:              st,
		store:           storer,
		hub:             NewHub(),
		sandbox:         sbx,
		postgresSandbox: NewPostgresSandboxProvisioner(),
		postgresSSH:     NewPostgresSSHProvisioner(),
		provs: map[string]Provisioner{
			model.ModeSandbox: sbx,
			model.ModeSSH:     NewSSHProvisioner(),
		},
		queryLog:  model.NewQueryHistory(),
		auditLog:  model.NewAuditLog(),
		notifier:  notify.NewClient(),
		alertLast: map[string]time.Time{},
	}
	e.reconcile()
	e.lang.Store(i18n.Normalize(st.Settings.Language))
	i18n.SetCurrent(st.Settings.Language)
	return e
}

func normalizeState(st *model.State) {
	if st.SchemaVersion == 0 {
		st.SchemaVersion = 1
	}
	if st.Settings.Mode == "" {
		st.Settings.Mode = model.ModeSandbox
	}
	if st.Settings.DefaultVersion == "" {
		st.Settings.DefaultVersion = "8.4"
	}
	st.Settings.Theme = model.NormalizeTheme(st.Settings.Theme)
	st.Settings.Language = i18n.Normalize(st.Settings.Language)
	if st.Settings.Metrics.RetentionPoints <= 0 || st.Settings.Metrics.RetentionPoints > maxHistoryLimit {
		st.Settings.Metrics.RetentionPoints = maxHistory
	}
	if st.Settings.Alerts.CooldownMinutes <= 0 {
		st.Settings.Alerts.CooldownMinutes = 15
	}
	if st.Clusters == nil {
		st.Clusters = []*model.Cluster{}
	}
	if st.Jobs == nil {
		st.Jobs = []*model.Job{}
	}
	if st.Events == nil {
		st.Events = []*model.Event{}
	}
	if st.Alerts == nil {
		st.Alerts = []*model.Alert{}
	}
	if st.Inventory == nil {
		st.Inventory = []*model.InventoryHost{}
	}
	if st.Containers == nil {
		st.Containers = []*model.Container{}
	}
	if st.CloudPlans == nil {
		st.CloudPlans = []*model.CloudPlan{}
	}
	if st.Deliveries == nil {
		st.Deliveries = []*model.Delivery{}
	}
	if st.Dashboards == nil {
		st.Dashboards = []*model.DashboardView{}
	}
	if st.ReportSchedules == nil {
		st.ReportSchedules = []*model.ReportSchedule{}
	}
	if st.Tenants == nil {
		st.Tenants = []*model.Tenant{}
	}
	if st.Targets == nil {
		st.Targets = []*model.BackupTarget{}
	}
	if st.Schedules == nil {
		st.Schedules = []*model.BackupSchedule{}
	}
	if st.Backups == nil {
		st.Backups = []*model.Backup{}
	}
}

// reconcile menandai job/cluster yang masih "running/deploying" saat server mati
// sebagai gagal/terputus.
func (e *Engine) reconcile() {
	now := time.Now()
	changed := false
	for _, j := range e.st.Jobs {
		if j.Status == model.JobRunning {
			j.Status = model.JobFailed
			j.Error = "terputus karena server dimulai ulang"
			j.FinishedAt = &now
			j.Logs = append(j.Logs, model.LogEntry{Seq: len(j.Logs), Time: now, Level: "error", Message: j.Error})
			changed = true
		}
	}
	for _, c := range e.st.Clusters {
		if c.Status == model.StatusDeploying {
			c.Status = model.StatusFailed
			c.StatusReason = "deployment terputus karena server dimulai ulang"
			c.UpdatedAt = now
			changed = true
		}
		for _, nd := range c.Nodes {
			if nd.Status == model.NodeDeploying || nd.Status == model.NodeRecovering {
				nd.Status = model.NodeOffline
				changed = true
			}
		}
	}
	if changed {
		e.saveLocked()
	}
}

// Start menjalankan loop monitor metrik.
func (e *Engine) Start() {
	e.wg.Add(1)
	go e.monitorLoop()
	e.wg.Add(1)
	go e.monitorLoopSSH()
	e.startScheduler()
}

// Close menghentikan semua goroutine latar.
func (e *Engine) Close() {
	e.cancel()
	e.wg.Wait()
}

// Drain menunggu job yang sedang berjalan selesai sebelum shutdown.
//
// Berbeda dengan Close yang langsung membatalkan context (sehingga job
// terputus), Drain memberi kesempatan job menyelesaikan langkahnya. Bila
// melewati batas waktu `timeout`, sisa job ditandai terputus agar state tidak
// meninggalkan job berstatus "running".
//
// Mengembalikan jumlah job yang masih berjalan saat timeout (0 bila bersih).
func (e *Engine) Drain(timeout time.Duration) int {
	deadline := time.Now().Add(timeout)
	for {
		if n := e.runningJobCount(); n == 0 {
			break
		}
		if time.Now().After(deadline) {
			// Batalkan sisa job dan tandai terputus.
			left := e.interruptRunningJobs("terputus karena server dimatikan")
			return left
		}
		time.Sleep(100 * time.Millisecond)
	}
	return 0
}

// runningJobCount menghitung job yang masih berjalan.
func (e *Engine) runningJobCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, j := range e.st.Jobs {
		if j.Status == model.JobRunning {
			n++
		}
	}
	return n
}

// interruptRunningJobs menandai job yang masih berjalan sebagai gagal dan
// mengembalikan jumlahnya. Dipakai saat shutdown melewati batas drain.
func (e *Engine) interruptRunningJobs(reason string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	n := 0
	for _, j := range e.st.Jobs {
		if j.Status != model.JobRunning {
			continue
		}
		j.Status = model.JobFailed
		j.Error = reason
		j.FinishedAt = &now
		j.Logs = append(j.Logs, model.LogEntry{Seq: len(j.Logs), Time: now, Level: "error", Message: reason})
		n++
	}
	if n > 0 {
		e.saveLocked()
	}
	return n
}

// Hub mengembalikan hub SSE.
func (e *Engine) Hub() *Hub { return e.hub }

// Context mengembalikan context aplikasi.
func (e *Engine) Context() context.Context { return e.ctx }

// WaitGroup mengembalikan waitgroup job.
func (e *Engine) WaitGroup() *sync.WaitGroup { return &e.wg }

// Save memaksa penyimpanan state (berguna untuk tes).
func (e *Engine) Save() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.store.Save(e.st)
}

func (e *Engine) saveLocked() {
	if e.store == nil {
		return
	}
	if err := e.store.Save(e.st); err != nil {
		log.Printf("cluster-master: gagal menyimpan state: %v", err)
	}
}

// broadcast mengirim SSE event.
func (e *Engine) broadcast(typ string, data any) {
	e.hub.Broadcast(SSEEvent{Type: typ, Data: data})
}

// ---------------------------------------------------------------- ID helpers

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func newID(prefix string) string { return prefix + "-" + randHex(4) }

// randomUUID membuat UUID v4 sederhana untuk group_replication_group_name.
func randomUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// randomPassword membuat password acak yang aman untuk SQL.
func randomPassword(n int) string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

// ---------------------------------------------------------------- cloning

func cloneJSON[T any](v T) T {
	var out T
	b, err := json.Marshal(v)
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// Snapshot mengembalikan salinan state yang aman dibaca di luar lock.
func (e *Engine) Snapshot() *model.State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.st)
}

// Settings mengembalikan salinan settings.
func (e *Engine) Settings() model.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st.Settings
}

// Lang mengembalikan bahasa aktif untuk pesan yang dihasilkan engine (log job,
// event, dan error). Nilainya dibaca dari cache atomik sehingga aman dipanggil
// sambil memegang e.mu.
func (e *Engine) Lang() string {
	if v, ok := e.lang.Load().(string); ok && v != "" {
		return v
	}
	return i18n.Default
}

// setLang menyimpan bahasa aktif ke cache atomik. Harus dipanggil setiap kali
// settings.language berubah.
func (e *Engine) setLang(lang string) {
	norm := i18n.Normalize(lang)
	e.lang.Store(norm)
	i18n.SetCurrent(norm)
}

// tr menerjemahkan key ke bahasa aktif engine.
func (e *Engine) tr(key string, args ...any) string { return i18n.T(e.Lang(), key, args...) }

// trl menerjemahkan key ke bahasa tertentu (untuk data yang dihasilkan
// bersamaan tanpa membaca settings berulang kali).
func trl(lang, key string, args ...any) string { return i18n.T(lang, key, args...) }

// render menerjemahkan key sebagai kunci i18n pada bahasa aktif, lalu
// memformatnya dengan args. Bila key bukan kunci yang terdaftar (mis. pesan
// error dari pustaka luar), teks aslinya dipakai apa adanya.
func (e *Engine) render(key string, args ...any) string {
	lang := e.Lang()
	return renderLang(lang, key, args...)
}

// renderLang seperti render, tetapi memakai bahasa yang diberikan agar
// pemanggil tidak perlu membaca settings berulang kali sambil memegang lock.
func renderLang(lang, key string, args ...any) string {
	translated, ok := i18n.Lookup(lang, key)
	if !ok {
		return key
	}
	if len(args) == 0 {
		return translated
	}
	return i18n.Format(translated, args...)
}

// errT membuat error yang sudah diterjemahkan ke bahasa aktif.
func (e *Engine) errT(key string, args ...any) error { return i18n.Error(e.Lang(), key, args...) }

// errfT adalah alias errT agar pemanggilan tetap terbaca jelas.
func (e *Engine) errfT(key string, args ...any) error { return e.errT(key, args...) }

// wrapErr membungkus error dengan kunci pesan yang diterjemahkan ke bahasa
// aktif. Argumen error tetap dapat diakses lewat errors.Is/As.
func (e *Engine) wrapErr(key string, args ...any) error { return e.errT(key, args...) }

// wrapErr membungkus error memakai kunci yang diterjemahkan ke bahasa default
// (untuk fungsi tanpa akses ke Engine).
func wrapErr(key string, args ...any) error { return i18n.Error(i18n.Current(), key, args...) }

// msg menerjemahkan kunci pesan ke bahasa default. Dipakai pada fungsi yang
// tidak memiliki akses ke Engine (mis. validasi input murni).
func msg(key string, args ...any) string { return i18n.T(i18n.Current(), key, args...) }

// UpdateSettings menyimpan settings baru.
func (e *Engine) UpdateSettings(fn func(s *model.Settings)) error {
	e.mu.Lock()
	fn(&e.st.Settings)
	normalizeState(e.st)
	lang := e.st.Settings.Language
	e.saveLocked()
	e.mu.Unlock()
	e.setLang(lang)
	return nil
}

// ListClusters mengembalikan semua cluster (salinan).
func (e *Engine) ListClusters() []*model.Cluster {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.Cluster, 0, len(e.st.Clusters))
	for _, c := range e.st.Clusters {
		out = append(out, cloneJSON(c))
	}
	return out
}

// GetCluster mengembalikan satu cluster (salinan) atau nil.
func (e *Engine) GetCluster(id string) *model.Cluster {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.findClusterLocked(id)
	if c == nil {
		return nil
	}
	return cloneJSON(c)
}

// ListJobs mengembalikan job terbaru lebih dulu (tanpa log untuk job lama? log tetap disertakan).
func (e *Engine) ListJobs(limit int) []*model.Job {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(e.st.Jobs)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]*model.Job, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		j := cloneJSON(e.st.Jobs[i])
		out = append(out, j)
	}
	return out
}

// ListJobsByCluster mengembalikan job untuk cluster tertentu, terbaru dulu.
func (e *Engine) ListJobsByCluster(clusterID string, limit int) []*model.Job {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []*model.Job
	for i := len(e.st.Jobs) - 1; i >= 0; i-- {
		j := e.st.Jobs[i]
		if j.ClusterID != clusterID {
			continue
		}
		out = append(out, cloneJSON(j))
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// GetJob mengembalikan job (salinan) atau nil.
func (e *Engine) GetJob(id string) *model.Job {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.findJobLocked(id)
	if j == nil {
		return nil
	}
	return cloneJSON(j)
}

// ListEvents mengembalikan event terbaru lebih dulu.
func (e *Engine) ListEvents(limit int) []*model.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(e.st.Events)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]*model.Event, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, cloneJSON(e.st.Events[i]))
	}
	return out
}

// ListEventsByCluster mengembalikan event untuk cluster tertentu.
func (e *Engine) ListEventsByCluster(clusterID string, limit int) []*model.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []*model.Event
	for i := len(e.st.Events) - 1; i >= 0; i-- {
		ev := e.st.Events[i]
		if ev.ClusterID != clusterID {
			continue
		}
		out = append(out, cloneJSON(ev))
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// ---------------------------------------------------------------- lookups (locked)

func (e *Engine) findClusterLocked(id string) *model.Cluster {
	for _, c := range e.st.Clusters {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (e *Engine) findClusterByNameLocked(name string) *model.Cluster {
	for _, c := range e.st.Clusters {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (e *Engine) findNodeLocked(c *model.Cluster, nodeID string) (*model.Node, int) {
	for i, nd := range c.Nodes {
		if nd.ID == nodeID {
			return nd, i
		}
	}
	return nil, -1
}

func (e *Engine) findJobLocked(id string) *model.Job {
	for _, j := range e.st.Jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

// ---------------------------------------------------------------- events

// eventLocked menambahkan event ke state (harus dipanggil sambil memegang lock).
func (e *Engine) eventLocked(cluster *model.Cluster, node *model.Node, severity, message string) *model.Event {
	message = e.render(message)
	ev := &model.Event{
		ID:       newID("ev"),
		Time:     time.Now(),
		Severity: severity,
		Message:  message,
	}
	if cluster != nil {
		ev.ClusterID = cluster.ID
		ev.ClusterName = cluster.Name
	}
	if node != nil {
		ev.NodeID = node.ID
		ev.NodeName = node.Name
	}
	e.st.Events = append(e.st.Events, ev)
	if len(e.st.Events) > maxEvents {
		e.st.Events = e.st.Events[len(e.st.Events)-maxEvents:]
	}
	// Notifikasi webhook dikirim di luar lock (lihat dispatchNotify).
	e.pendingNotifyLocked(ev)
	return ev
}

// pendingNotifyLocked menyiapkan pengiriman webhook tanpa memanggil jaringan
// sambil memegang lock. Event dikirim oleh goroutine terpisah.
func (e *Engine) checkMetricAlertsLocked(c *model.Cluster, pt model.MetricPoint) {
	cfg := e.st.Settings.Alerts
	if !cfg.Enabled || c == nil {
		return
	}
	cooldown := time.Duration(cfg.CooldownMinutes) * time.Minute
	if cooldown <= 0 {
		cooldown = 15 * time.Minute
	}
	checks := []struct {
		kind    string
		active  bool
		message string
	}{
		{"health", c.Status != model.StatusHealthy, fmt.Sprintf("Alert: cluster %s status is %s", c.Name, c.Status)},
		{"lag", cfg.LagSeconds > 0 && pt.Lag >= cfg.LagSeconds, fmt.Sprintf("Alert: cluster %s replication lag %.1fs exceeds %.1fs", c.Name, pt.Lag, cfg.LagSeconds)},
		{"connections", cfg.Connections > 0 && pt.Conn >= cfg.Connections, fmt.Sprintf("Alert: cluster %s has %d connections, threshold %d", c.Name, pt.Conn, cfg.Connections)},
		{"cpu", cfg.CPUPercent > 0 && pt.CPU >= cfg.CPUPercent, fmt.Sprintf("Alert: cluster %s CPU %.1f%% exceeds %.1f%%", c.Name, pt.CPU, cfg.CPUPercent)},
		{"disk", false, fmt.Sprintf("Alert: cluster %s disk usage is high", c.Name)},
	}
	if e.alertLast == nil {
		e.alertLast = map[string]time.Time{}
	}
	if cfg.DiskFreeMB > 0 {
		low := false
		for _, node := range c.Nodes {
			if node != nil && node.Info != nil && node.Info.DiskFreeMB > 0 && node.Info.DiskFreeMB < cfg.DiskFreeMB {
				low = true
			}
		}
		for i := range checks {
			if checks[i].kind == "disk" {
				checks[i].active = low
				break
			}
		}
	}
	if cfg.BackupAgeHours > 0 {
		latest := time.Time{}
		for _, backup := range e.st.Backups {
			if backup != nil && backup.ClusterID == c.ID && backup.Status == model.BackupSuccess && backup.StartedAt.After(latest) {
				latest = backup.StartedAt
			}
		}
		old := latest.IsZero() || time.Since(latest) >= time.Duration(cfg.BackupAgeHours)*time.Hour
		checks = append(checks, struct {
			kind    string
			active  bool
			message string
		}{"backup_age", old, fmt.Sprintf("Alert: cluster %s has no successful backup within %d hours", c.Name, cfg.BackupAgeHours)})
	}
	for _, check := range checks {
		key := c.ID + ":" + check.kind
		if !check.active {
			for _, alert := range e.st.Alerts {
				if alert.Key == key && alert.Status != model.AlertResolved {
					now := time.Now()
					alert.Status, alert.UpdatedAt, alert.ResolvedAt = model.AlertResolved, now, &now
				}
			}
			continue
		}
		if last := e.alertLast[key]; !last.IsZero() && time.Since(last) < cooldown {
			continue
		}
		e.alertLast[key] = time.Now()
		e.upsertAlertLocked(c, check.kind, model.SeverityWarning, check.message)
		e.eventLocked(c, nil, model.SeverityWarning, check.message)
	}
}

func (e *Engine) upsertAlertLocked(c *model.Cluster, kind, severity, message string) *model.Alert {
	key := c.ID + ":" + kind
	now := time.Now()
	for _, alert := range e.st.Alerts {
		if alert.Key != key || alert.Status == model.AlertResolved {
			continue
		}
		alert.Message = message
		alert.UpdatedAt = now
		return alert
	}
	alert := &model.Alert{ID: newID("alert"), Key: key, ClusterID: c.ID, ClusterName: c.Name, Kind: kind, Severity: severity, Message: message, Status: model.AlertOpen, CreatedAt: now, UpdatedAt: now}
	e.st.Alerts = append(e.st.Alerts, alert)
	if len(e.st.Alerts) > maxEvents {
		e.st.Alerts = e.st.Alerts[len(e.st.Alerts)-maxEvents:]
	}
	return alert
}

func (e *Engine) ListInventory() []*model.InventoryHost {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.st.Inventory)
}

func (e *Engine) SaveContainer(item *model.Container) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.Containers = append(e.st.Containers, item)
	e.saveLocked()
}

func (e *Engine) SaveDashboard(item *model.DashboardView) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.Dashboards = append(e.st.Dashboards, item)
	e.saveLocked()
}
func (e *Engine) UpdateDashboard(item *model.DashboardView) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, old := range e.st.Dashboards {
		if old.ID == item.ID {
			e.st.Dashboards[i] = item
			e.saveLocked()
			return nil
		}
	}
	return errors.New("dashboard tidak ditemukan")
}
func (e *Engine) SaveReportSchedule(item *model.ReportSchedule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.ReportSchedules = append(e.st.ReportSchedules, item)
	e.saveLocked()
}

func (e *Engine) SaveCloudPlan(item *model.CloudPlan) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.CloudPlans = append(e.st.CloudPlans, item)
	e.saveLocked()
}

func (e *Engine) ListTenants() []*model.Tenant {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.st.Tenants)
}
func (e *Engine) SaveTenant(item *model.Tenant) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.Tenants = append(e.st.Tenants, item)
	e.saveLocked()
}

func (e *Engine) SaveInventory(item *model.InventoryHost) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, old := range e.st.Inventory {
		if old.ID == item.ID {
			e.st.Inventory[i] = item
			e.saveLocked()
			return
		}
	}
	e.st.Inventory = append(e.st.Inventory, item)
	e.saveLocked()
}

func (e *Engine) ListAlerts(status, clusterID string, limit int) []*model.Alert {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.Alert, 0)
	for i := len(e.st.Alerts) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		a := e.st.Alerts[i]
		if status != "" && a.Status != status || clusterID != "" && a.ClusterID != clusterID {
			continue
		}
		out = append(out, cloneJSON(a))
	}
	return out
}

func (e *Engine) AcknowledgeAlert(id, actor string) (*model.Alert, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, alert := range e.st.Alerts {
		if alert.ID != id {
			continue
		}
		if alert.Status == model.AlertResolved {
			return cloneJSON(alert), nil
		}
		now := time.Now()
		alert.Status = model.AlertAcknowledged
		alert.UpdatedAt = now
		alert.AcknowledgedAt = &now
		alert.AcknowledgedBy = actor
		e.saveLocked()
		return cloneJSON(alert), nil
	}
	return nil, errors.New("alert tidak ditemukan")
}

func (e *Engine) pendingNotifyLocked(ev *model.Event) {
	cfg := e.st.Settings.Webhook
	if e.notifier == nil || !cfg.ShouldSend(ev.Severity) {
		return
	}
	ne := notify.Event{Cluster: ev.ClusterName, Node: ev.NodeName, Severity: ev.Severity, Message: ev.Message, Time: ev.Time}
	delivery := &model.Delivery{ID: newID("delivery"), Channel: cfg.Format, Severity: ev.Severity, Message: ev.Message, Status: "pending", CreatedAt: time.Now()}
	e.st.Deliveries = append(e.st.Deliveries, delivery)
	if len(e.st.Deliveries) > maxEvents {
		e.st.Deliveries = e.st.Deliveries[len(e.st.Deliveries)-maxEvents:]
	}
	e.saveLocked()
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		err := e.notifier.Send(cfg, ne)
		e.mu.Lock()
		for _, item := range e.st.Deliveries {
			if item.ID == delivery.ID {
				item.Attempts = 3
				item.Status = "sent"
				if err != nil {
					item.Status, item.Error = "failed", err.Error()
				}
				break
			}
		}
		e.saveLocked()
		e.mu.Unlock()
		if err != nil {
			log.Printf("notify: gagal mengirim webhook: %v", err)
		}
	}()
}

// event mencatat event dan membroadcast-nya.
func (e *Engine) event(clusterID, nodeID, severity, message string) {
	e.mu.Lock()
	var c *model.Cluster
	var nd *model.Node
	if clusterID != "" {
		c = e.findClusterLocked(clusterID)
	}
	if c != nil && nodeID != "" {
		nd, _ = e.findNodeLocked(c, nodeID)
	}
	ev := e.eventLocked(c, nd, severity, message)
	e.saveLocked()
	cp := cloneJSON(ev)
	e.mu.Unlock()
	e.broadcast("event", cp)
}

// ---------------------------------------------------------------- jobs

// createJobLocked membuat job baru (harus sambil memegang lock).
func (e *Engine) createJobLocked(cluster *model.Cluster, typ, action, title, target string) *model.Job {
	j := &model.Job{
		ID:          newID("job"),
		ClusterID:   cluster.ID,
		ClusterName: cluster.Name,
		Type:        typ,
		Action:      action,
		Title:       title,
		Target:      target,
		Status:      model.JobRunning,
		StartedAt:   time.Now(),
		Logs:        []model.LogEntry{},
	}
	e.st.Jobs = append(e.st.Jobs, j)
	if len(e.st.Jobs) > 400 {
		e.st.Jobs = e.st.Jobs[len(e.st.Jobs)-400:]
	}
	return j
}

// jobSummary adalah ringkasan job yang dikirim lewat SSE.
type jobSummary struct {
	ID          string     `json:"id"`
	ClusterID   string     `json:"cluster_id"`
	ClusterName string     `json:"cluster_name"`
	Title       string     `json:"title"`
	Action      string     `json:"action"`
	Target      string     `json:"target,omitempty"`
	Status      string     `json:"status"`
	Progress    int        `json:"progress"`
	Error       string     `json:"error,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

func summarizeJob(j *model.Job) jobSummary {
	return jobSummary{
		ID: j.ID, ClusterID: j.ClusterID, ClusterName: j.ClusterName, Title: j.Title,
		Action: j.Action, Target: j.Target, Status: j.Status, Progress: j.Progress,
		Error: j.Error, FinishedAt: j.FinishedAt,
	}
}

func (e *Engine) broadcastClusterLocked(c *model.Cluster) {
	data := map[string]any{"id": c.ID, "name": c.Name, "status": c.Status, "updated_at": c.UpdatedAt.UnixMilli()}
	go e.broadcast("cluster", data)
}

func (e *Engine) broadcastJobSummaryLocked(j *model.Job) {
	go e.broadcast("job", summarizeJob(j))
}

// jobLog menambahkan satu baris log ke job dan membroadcast-nya.
func (e *Engine) jobLog(jobID, level, format string, args ...any) {
	msg := e.render(format, args...)
	entry := model.LogEntry{Time: time.Now(), Level: level, Message: msg}
	e.mu.Lock()
	j := e.findJobLocked(jobID)
	if j == nil {
		e.mu.Unlock()
		return
	}
	entry.Seq = len(j.Logs)
	j.Logs = append(j.Logs, entry)
	if len(j.Logs) > maxJobLogs {
		j.Logs = j.Logs[len(j.Logs)-maxJobLogs:]
	}
	summary := summarizeJob(j)
	e.mu.Unlock()
	e.broadcast("log", map[string]any{"job_id": jobID, "entry": entry})
	e.broadcast("job", summary)
}

// setProgress memperbarui progres job.
func (e *Engine) setProgress(jobID string, progress int) {
	if progress > 100 {
		progress = 100
	}
	e.mu.Lock()
	j := e.findJobLocked(jobID)
	if j == nil {
		e.mu.Unlock()
		return
	}
	j.Progress = progress
	summary := summarizeJob(j)
	e.mu.Unlock()
	e.broadcast("job", summary)
}

// finishJob menandai job selesai (sukses/gagal).
func (e *Engine) finishJob(jobID, status, errMsg string) {
	now := time.Now()
	e.mu.Lock()
	j := e.findJobLocked(jobID)
	if j == nil {
		e.mu.Unlock()
		return
	}
	j.Status = status
	j.FinishedAt = &now
	if status == model.JobSuccess {
		j.Progress = 100
		j.Error = ""
	} else {
		j.Error = errMsg
	}
	summary := summarizeJob(j)
	e.saveLocked()
	e.mu.Unlock()
	e.broadcast("job", summary)
}

// failJob mencatat error pada job lalu menggagalkannya.
func (e *Engine) failJob(jobID, format string, args ...any) {
	msg := e.render(format, args...)
	e.jobLog(jobID, "error", "%s", msg)
	e.finishJob(jobID, model.JobFailed, msg)
}

// Audit mengembalikan catatan audit (terbaru dulu), dengan penyaringan opsional.
func (e *Engine) Audit(action, clusterID string, onlyFailed bool, limit int) []model.AuditEntry {
	return e.auditLog.Filter(action, clusterID, onlyFailed, limit)
}

// ClearAudit mengosongkan catatan audit.
func (e *Engine) ClearAudit() { e.auditLog.Clear() }

// recordAudit menambahkan satu entri audit. Aman dipanggil tanpa lock.
// Dengan autentikasi nanti, actor dapat diisi nama pengguna; saat ini memakai
// alamat klien atau "local".
// RecordAudit mencatat satu entri audit dari lapisan API.
func (e *Engine) RecordAudit(entry model.AuditEntry) { e.recordAudit(entry) }

func (e *Engine) recordAudit(entry model.AuditEntry) {
	if entry.ID == "" {
		entry.ID = newID("aud")
	}
	if entry.Time.IsZero() {
		entry.Time = time.Now()
	}
	if entry.Actor == "" {
		entry.Actor = "local"
	}
	e.auditLog.Add(entry)
}

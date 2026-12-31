package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/i18n"
	"github.com/clustermaster/clustermaster/internal/model"
)

const (
	maxBackups      = 500
	maxBackupResult = 200
)

// BackupTargetInput adalah input pembuatan/perubahan target.
type BackupTargetInput struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Enabled   bool   `json:"enabled"`
	Path      string `json:"path"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	Region    string `json:"region"`
	Endpoint  string `json:"endpoint"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Password  string `json:"password"`
	KeyPath   string `json:"key_path"`
	Dir       string `json:"dir"`
}

// normalizeAndValidate memeriksa kelengkapan input target.
func (in *BackupTargetInput) normalizeAndValidate() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return errors.New(msg("err.target_name_required"))
	}
	if len(in.Name) > 64 {
		return errors.New(msg("err.target_name_too_long"))
	}
	switch in.Type {
	case model.BackupTargetLocal, model.BackupTargetNFS:
		if strings.TrimSpace(in.Path) == "" {
			return errors.New(msg("err.target_path_required"))
		}
	case model.BackupTargetS3:
		if strings.TrimSpace(in.Bucket) == "" {
			return errors.New(msg("err.s3_bucket_required"))
		}
		if strings.TrimSpace(in.AccessKey) == "" || strings.TrimSpace(in.SecretKey) == "" {
			return errors.New(msg("err.s3_keys_required"))
		}
	case model.BackupTargetSFTP:
		if in.Host == "" || in.User == "" {
			return errors.New(msg("err.sftp_host_user_required"))
		}
		if in.Password == "" && in.KeyPath == "" {
			return errors.New(msg("err.sftp_auth_required"))
		}
		if in.Port == 0 {
			in.Port = 22
		}
	default:
		return errors.New(msg("err.target_type_unsupported", in.Type))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Target CRUD
// ---------------------------------------------------------------------------

// ListTargets mengembalikan semua target (salinan).
func (e *Engine) ListTargets() []*model.BackupTarget {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.BackupTarget, 0, len(e.st.Targets))
	for _, t := range e.st.Targets {
		out = append(out, cloneJSON(t))
	}
	return out
}

// GetTarget mengembalikan satu target.
func (e *Engine) GetTarget(id string) *model.BackupTarget {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.findTargetLocked(id))
}

func (e *Engine) findTargetLocked(id string) *model.BackupTarget {
	for _, t := range e.st.Targets {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// CreateTarget menambah target penyimpanan backup.
func (e *Engine) CreateTarget(in BackupTargetInput) (*model.BackupTarget, error) {
	if err := in.normalizeAndValidate(); err != nil {
		return nil, err
	}
	now := time.Now()
	t := &model.BackupTarget{
		ID: newID("tgt"), Name: in.Name, Type: in.Type, Enabled: in.Enabled,
		Path: in.Path, Bucket: in.Bucket, Prefix: in.Prefix, Region: in.Region,
		Endpoint: in.Endpoint, AccessKey: in.AccessKey, SecretKey: in.SecretKey,
		Host: in.Host, Port: in.Port, User: in.User, Password: in.Password,
		KeyPath: in.KeyPath, Dir: in.Dir, CreatedAt: now, UpdatedAt: now,
	}
	e.mu.Lock()
	for _, x := range e.st.Targets {
		if strings.EqualFold(x.Name, t.Name) {
			e.mu.Unlock()
			return nil, e.errfT("err.target_name_taken", t.Name)
		}
	}
	e.st.Targets = append(e.st.Targets, t)
	e.saveLocked()
	cp := cloneJSON(t)
	e.mu.Unlock()
	e.broadcast("backup-target", cp)
	return cp, nil
}

// UpdateTarget mengubah target yang ada.
func (e *Engine) UpdateTarget(id string, in BackupTargetInput) (*model.BackupTarget, error) {
	if err := in.normalizeAndValidate(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.findTargetLocked(id)
	if t == nil {
		return nil, e.errT("err.target_not_found")
	}
	for _, x := range e.st.Targets {
		if x.ID != id && strings.EqualFold(x.Name, in.Name) {
			return nil, e.errfT("err.target_name_taken", in.Name)
		}
	}
	t.Name, t.Type, t.Enabled = in.Name, in.Type, in.Enabled
	t.Path, t.Bucket, t.Prefix, t.Region, t.Endpoint = in.Path, in.Bucket, in.Prefix, in.Region, in.Endpoint
	if in.AccessKey != "" {
		t.AccessKey = in.AccessKey
	}
	if in.SecretKey != "" {
		t.SecretKey = in.SecretKey
	}
	t.Host, t.Port, t.User, t.Dir, t.KeyPath = in.Host, in.Port, in.User, in.Dir, in.KeyPath
	if in.Password != "" {
		t.Password = in.Password
	}
	t.UpdatedAt = time.Now()
	e.saveLocked()
	return cloneJSON(t), nil
}

// DeleteTarget menghapus target bila tidak dipakai jadwal.
func (e *Engine) DeleteTarget(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.st.Schedules {
		if s.TargetID == id {
			return e.errfT("err.target_in_use_by_schedule", s.Name)
		}
	}
	for i, t := range e.st.Targets {
		if t.ID == id {
			e.st.Targets = append(e.st.Targets[:i], e.st.Targets[i+1:]...)
			e.saveLocked()
			return nil
		}
	}
	return e.errT("err.target_not_found")
}

// ---------------------------------------------------------------------------
// Backup execution
// ---------------------------------------------------------------------------

// RunBackup menjalankan backup manual dan mengembalikan job.
func (e *Engine) RunBackup(clusterID string, req BackupRequest) (*model.Job, error) {
	e.mu.Lock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	t := e.findTargetLocked(req.TargetID)
	if t == nil {
		e.mu.Unlock()
		return nil, e.errT("err.backup_target_not_found")
	}
	if !t.Enabled {
		e.mu.Unlock()
		return nil, e.errfT("err.target_disabled", t.Name)
	}
	if c.OnlineCount() == 0 {
		e.mu.Unlock()
		return nil, e.errT("err.no_online_node_for_backup")
	}
	if e.hasRunningJobLocked(clusterID) {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_busy")
	}
	title := e.tr("job.title.backup", c.Name, t.Name)
	job := e.createJobLocked(c, "backup", "backup", title, t.ID)
	jobCopy := cloneJSON(job)
	e.mu.Unlock()
	e.broadcast("job", summarizeJob(jobCopy))

	backup := &model.Backup{
		ID: newID("bk"), ClusterID: c.ID, ClusterName: c.Name,
		TargetID: t.ID, TargetName: t.Name, TargetType: t.Type,
		Trigger: model.TriggerManual, Status: model.BackupRunning,
		Databases: req.Databases, Compression: "gzip",
		StartedAt: time.Now(),
	}
	e.mu.Lock()
	e.st.Backups = append(e.st.Backups, backup)
	if len(e.st.Backups) > maxBackups {
		e.st.Backups = e.st.Backups[len(e.st.Backups)-maxBackups:]
	}
	backupID := backup.ID
	e.saveLocked()
	e.mu.Unlock()

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.executeBackup(job.ID, backupID, clusterID, t.ID, req)
	}()
	return jobCopy, nil
}

// executeBackup melakukan dump, upload, dan mencatat hasil.
func (e *Engine) executeBackup(jobID, backupID, clusterID, targetID string, req BackupRequest) {
	c := e.GetCluster(clusterID)
	if c == nil {
		e.failBackup(jobID, backupID, "cluster tidak ditemukan")
		return
	}
	t := e.GetTarget(targetID)
	if t == nil {
		e.failBackup(jobID, backupID, "target tidak ditemukan")
		return
	}
	// backup dijalankan pada primary bila ada, selain itu node online pertama
	nd := c.PrimaryNode()
	idx := 0
	if nd != nil {
		idx = indexOfNode(c.Nodes, nd.ID)
	} else {
		for i, n := range c.Nodes {
			if n.Status == model.NodeOnline {
				nd = n
				idx = i
				break
			}
		}
	}
	if nd == nil {
		e.failBackup(jobID, backupID, "tidak ada node online")
		return
	}
	spec := specForNode(c, nd, idx)
	prov := e.provisionerForCluster(c)
	log := e.logger(jobID)

	e.jobLog(jobID, "info", "log.backup.from_node", nd.Name, t.Name)
	var path string
	var size int64
	var sum string
	var err error
	physical := false
	if req.Physical {
		// Physical backup hanya tersedia pada mode SSH (butuh xtrabackup di host).
		if sshProv, ok := prov.(*SSHProvisioner); ok {
			e.jobLog(jobID, "info", "log.backup.physical", nd.Name)
			path, size, sum, err = sshProv.dumpPhysical(e.ctx, spec, log)
			physical = true
		} else {
			err = errors.New(msg("err.xtrabackup_sandbox"))
		}
	} else {
		path, size, sum, err = prov.DumpDatabase(e.ctx, spec, req.Databases, log)
	}
	if err != nil {
		e.failBackup(jobID, backupID, err.Error())
		return
	}
	defer os.Remove(path)
	e.setProgress(jobID, 60)

	compression := req.Compression
	if compression == "" {
		compression = "gzip"
	}
	fileName := fmt.Sprintf("%s-%s-%s.sql", c.Name, nd.Name, time.Now().Format("20060102-150405"))
	// Physical backup sudah berupa .tar.gz dari xtrabackup: jangan dikompresi
	// ulang, dan beri ekstensi yang sesuai.
	if physical {
		compression = "gzip"
		fileName = fmt.Sprintf("%s-%s-%s.tar.gz", c.Name, nd.Name, time.Now().Format("20060102-150405"))
	} else if compression == "gzip" {
		gzPath, gzSize, gzErr := gzipFile(path)
		if gzErr != nil {
			e.failBackup(jobID, backupID, "kompresi gzip gagal: "+gzErr.Error())
			return
		}
		defer os.Remove(gzPath)
		path, size, sum = gzPath, gzSize, fileSHA256(gzPath)
		fileName += ".gz"
		e.jobLog(jobID, "info", "log.backup.gzip", model.HumanSize(size))
	}
	// Enkripsi GPG simetris bila diaktifkan di settings.
	if e.Settings().Backup.Encrypt {
		encPath, encSize, encErr := gpgEncrypt(path, e.backupPassphrase())
		if encErr != nil {
			e.failBackup(jobID, backupID, encErr.Error())
			return
		}
		defer os.Remove(encPath)
		path, size, sum = encPath, encSize, fileSHA256(encPath)
		fileName += ".gpg"
		e.jobLog(jobID, "info", "log.backup.encrypted", model.HumanSize(size))
	}
	loc, err := uploadBackup(t, path, fileName, log)
	if err != nil {
		e.failBackup(jobID, backupID, err.Error())
		return
	}
	e.setProgress(jobID, 95)

	now := time.Now()
	// PITR: rekam posisi binlog agar restore dapat dilanjutkan ke titik waktu
	// tertentu. Kegagalan di sini tidak menggagalkan backup.
	binlog, binlogErr := prov.BinlogPosition(e.ctx, spec)
	e.mu.Lock()
	b := e.findBackupLocked(backupID)
	if b != nil {
		b.Status = model.BackupSuccess
		b.NodeID, b.NodeName = nd.ID, nd.Name
		b.FileName, b.Location = fileName, loc
		b.SizeBytes, b.Checksum = size, sum
		b.Compression = compression
		b.Physical = physical
		b.FinishedAt = &now
		b.DurationMS = now.Sub(b.StartedAt).Milliseconds()
		if binlogErr == nil {
			b.GTIDExecuted = binlog.GTIDExecuted
			b.BinlogFile = binlog.File
			b.BinlogPos = binlog.Position
		}
	}
	if cl := e.findClusterLocked(clusterID); cl != nil {
		if x, _ := e.findNodeLocked(cl, nd.ID); x != nil {
			x.BackupCount++
			x.LastBackupAt = &now
		}
		e.eventLocked(cl, nil, model.SeveritySuccess, e.tr("event.backup.done", c.Name, model.HumanSize(size), loc))
	}
	// perbarui jadwal terkait bila backup dipicu jadwal
	if s := e.findScheduleByLastBackupLocked(backupID); s != nil {
		s.LastStatus = model.BackupSuccess
	}
	e.saveLocked()
	e.mu.Unlock()

	e.broadcast("backup", map[string]any{"id": backupID, "status": model.BackupSuccess, "cluster_id": clusterID})
	e.finishJob(jobID, model.JobSuccess, "")
	e.jobLog(jobID, "ok", "log.backup.done", fileName, model.HumanSize(size), loc)
}

func (e *Engine) failBackup(jobID, backupID, msg string) {
	now := time.Now()
	e.mu.Lock()
	if b := e.findBackupLocked(backupID); b != nil {
		b.Status = model.BackupFailed
		b.Error = msg
		b.FinishedAt = &now
		b.DurationMS = now.Sub(b.StartedAt).Milliseconds()
		if s := e.findScheduleByLastBackupLocked(backupID); s != nil {
			s.LastStatus = model.BackupFailed
		}
	}
	e.saveLocked()
	e.mu.Unlock()
	e.broadcast("backup", map[string]any{"id": backupID, "status": model.BackupFailed})
	e.failJob(jobID, "%s", msg)
}

// GetBackup mengembalikan salinan satu backup atau nil.
func (e *Engine) GetBackup(id string) *model.Backup {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.findBackupLocked(id))
}

func (e *Engine) findBackupLocked(id string) *model.Backup {
	for _, b := range e.st.Backups {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func (e *Engine) findScheduleByLastBackupLocked(backupID string) *model.BackupSchedule {
	for _, s := range e.st.Schedules {
		if s.LastBackupID == backupID {
			return s
		}
	}
	return nil
}

// ListBackups mengembalikan backup terbaru lebih dulu, opsional per cluster.
func (e *Engine) ListBackups(clusterID string, limit int) []*model.Backup {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.Backup, 0, len(e.st.Backups))
	for i := len(e.st.Backups) - 1; i >= 0; i-- {
		b := e.st.Backups[i]
		if clusterID != "" && b.ClusterID != clusterID {
			continue
		}
		out = append(out, cloneJSON(b))
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// RestoreBackup memulihkan backup ke cluster.
func (e *Engine) RestoreBackup(backupID, clusterID string) (*model.Job, error) {
	e.mu.Lock()
	b := e.findBackupLocked(backupID)
	if b == nil {
		e.mu.Unlock()
		return nil, e.errT("err.backup_not_found")
	}
	if b.Status != model.BackupSuccess {
		e.mu.Unlock()
		return nil, e.errT("err.restore_only_success")
	}
	if clusterID == "" {
		clusterID = b.ClusterID
	}
	c := e.findClusterLocked(clusterID)
	if c == nil {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_not_found")
	}
	if e.hasRunningJobLocked(clusterID) {
		e.mu.Unlock()
		return nil, e.errT("err.cluster_busy")
	}
	t := e.findTargetLocked(b.TargetID)
	if t == nil {
		e.mu.Unlock()
		return nil, e.errT("err.backup_target_gone")
	}
	bCopy := cloneJSON(b)
	title := e.tr("job.title.restore", b.FileName, c.Name)
	job := e.createJobLocked(c, "backup", "restore", title, b.NodeID)
	jobCopy := cloneJSON(job)
	e.mu.Unlock()
	e.broadcast("job", summarizeJob(jobCopy))

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		log := e.logger(job.ID)
		e.jobLog(job.ID, "info", "log.restore.start", bCopy.FileName, model.HumanSize(bCopy.SizeBytes))
		local, err := restoreFromTarget(t, bCopy.Location, log)
		if err != nil {
			e.failJob(job.ID, "%v", err)
			return
		}
		// File unduhan sementara (S3/SFTP) dihapus setelah restore selesai.
		if local != bCopy.Location && strings.HasPrefix(local, os.TempDir()) {
			defer os.Remove(local)
		}
		// Bila backup terenkripsi (.gpg), dekripsi dulu ke file sementara.
		if strings.HasSuffix(bCopy.FileName, ".gpg") {
			dec, decErr := e.decryptBackupIfNeeded(local)
			if decErr != nil {
				e.failJob(job.ID, "%v", decErr)
				return
			}
			if dec != local {
				defer os.Remove(dec)
			}
			local = dec
		}
		cl := e.GetCluster(clusterID)
		if cl == nil {
			e.failJob(job.ID, "err.cluster_not_found")
			return
		}
		nd := cl.PrimaryNode()
		idx := 0
		if nd != nil {
			idx = indexOfNode(cl.Nodes, nd.ID)
		} else if len(cl.Nodes) > 0 {
			nd = cl.Nodes[0]
		}
		if nd == nil {
			e.failJob(job.ID, "err.no_target_node")
			return
		}
		if err := e.provisionerForCluster(cl).RestoreDatabase(e.ctx, specForNode(cl, nd, idx), local, log); err != nil {
			e.failJob(job.ID, "%v", err)
			return
		}
		e.mu.Lock()
		if cl := e.findClusterLocked(clusterID); cl != nil {
			e.eventLocked(cl, nd, model.SeveritySuccess, e.tr("event.restore.done", bCopy.FileName, nd.Name))
			e.saveLocked()
		}
		e.mu.Unlock()
		e.finishJob(job.ID, model.JobSuccess, "")
	}()
	return jobCopy, nil
}

func fileSHA256(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// cleanupForScheduleLocked menghapus catatan backup lama berdasarkan aturan
// retensi jadwal: jumlah terakhir (`keep_last`) dan umur (`retention_days`).
func (e *Engine) cleanupForScheduleLocked(s *model.BackupSchedule) {
	if s.KeepLast <= 0 && s.RetentionDays <= 0 {
		return
	}
	var owned []*model.Backup
	for _, b := range e.st.Backups {
		if b.ScheduleID == s.ID {
			owned = append(owned, b)
		}
	}
	if len(owned) == 0 {
		return
	}
	sort.Slice(owned, func(i, j int) bool { return owned[i].StartedAt.After(owned[j].StartedAt) })

	drop := map[string]bool{}

	// Aturan jumlah: sisakan N backup terbaru.
	if s.KeepLast > 0 && len(owned) > s.KeepLast {
		for _, b := range owned[s.KeepLast:] {
			drop[b.ID] = true
		}
	}

	// Aturan umur: hapus backup yang lebih tua dari retention_days.
	if s.RetentionDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -s.RetentionDays)
		for _, b := range owned {
			if b.StartedAt.Before(cutoff) {
				drop[b.ID] = true
			}
		}
	}

	if len(drop) == 0 {
		return
	}
	kept := e.st.Backups[:0]
	for _, b := range e.st.Backups {
		if !drop[b.ID] {
			kept = append(kept, b)
		}
	}
	e.st.Backups = kept
}

// ---------------------------------------------------------------------------
// Schedule CRUD
// ---------------------------------------------------------------------------

// ScheduleInput adalah input pembuatan jadwal.
type ScheduleInput struct {
	Name        string   `json:"name"`
	TargetID    string   `json:"target_id"`
	Cron        string   `json:"cron"`
	Enabled     bool     `json:"enabled"`
	Databases   []string `json:"databases"`
	Compression string   `json:"compression"`
	KeepLast    int      `json:"keep_last"`
	// Timezone adalah nama zona IANA (mis. "Asia/Jakarta"). Kosong = zona server.
	Timezone string `json:"timezone,omitempty"`
	// RetentionDays menghapus backup yang lebih tua dari N hari (0 = nonaktif).
	RetentionDays int `json:"retention_days,omitempty"`
}

// ListSchedules mengembalikan jadwal (opsional per cluster).
func (e *Engine) ListSchedules(clusterID string) []*model.BackupSchedule {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.BackupSchedule, 0, len(e.st.Schedules))
	for _, s := range e.st.Schedules {
		if clusterID != "" && s.ClusterID != clusterID {
			continue
		}
		out = append(out, cloneJSON(s))
	}
	return out
}

// GetSchedule mengembalikan satu jadwal.
func (e *Engine) GetSchedule(id string) *model.BackupSchedule {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.findScheduleLocked(id))
}

func (e *Engine) findScheduleLocked(id string) *model.BackupSchedule {
	for _, s := range e.st.Schedules {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// CreateSchedule menambah jadwal backup.
func (e *Engine) CreateSchedule(clusterID string, in ScheduleInput) (*model.BackupSchedule, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.findClusterLocked(clusterID)
	if c == nil {
		return nil, e.errT("err.cluster_not_found")
	}
	if t := e.findTargetLocked(in.TargetID); t == nil {
		return nil, e.errT("err.backup_target_not_found")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = e.tr("schedule.default_name", c.Name)
	}
	cron := strings.TrimSpace(in.Cron)
	if cron == "" {
		cron = "0 2 * * *"
	}
	if err := validateCron(cron); err != nil {
		return nil, err
	}
	if in.Compression == "" {
		in.Compression = "gzip"
	}
	if in.KeepLast < 0 {
		return nil, e.errT("err.keep_last_negative")
	}
	if in.RetentionDays < 0 {
		return nil, e.errT("err.retention_negative")
	}
	tz := strings.TrimSpace(in.Timezone)
	if !validTimezone(tz) {
		return nil, e.errfT("err.timezone_invalid", tz)
	}
	now := time.Now()
	s := &model.BackupSchedule{
		ID: newID("sch"), ClusterID: clusterID, TargetID: in.TargetID, Name: name,
		Cron: cron, Enabled: in.Enabled, Databases: in.Databases,
		Compression: in.Compression, KeepLast: in.KeepLast, RetentionDays: in.RetentionDays,
		Timezone:  tz,
		CreatedAt: now, UpdatedAt: now,
	}
	loc := scheduleLocation(s)
	if next, err := nextCronTimeIn(cron, now, loc); err == nil {
		s.NextRunAt = &next
	}
	e.st.Schedules = append(e.st.Schedules, s)
	e.saveLocked()
	return cloneJSON(s), nil
}

// UpdateSchedule mengubah jadwal.
func (e *Engine) UpdateSchedule(id string, in ScheduleInput) (*model.BackupSchedule, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.findScheduleLocked(id)
	if s == nil {
		return nil, e.errT("err.schedule_not_found")
	}
	if in.TargetID != "" {
		if e.findTargetLocked(in.TargetID) == nil {
			return nil, e.errT("err.backup_target_not_found")
		}
		s.TargetID = in.TargetID
	}
	if strings.TrimSpace(in.Name) != "" {
		s.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.Cron) != "" {
		if err := validateCron(in.Cron); err != nil {
			return nil, err
		}
		s.Cron = strings.TrimSpace(in.Cron)
	}
	s.Enabled = in.Enabled
	s.Databases = in.Databases
	if in.Compression != "" {
		s.Compression = in.Compression
	}
	s.KeepLast = in.KeepLast
	if in.RetentionDays < 0 {
		return nil, e.errT("err.retention_negative")
	}
	s.RetentionDays = in.RetentionDays
	if strings.TrimSpace(in.Timezone) != "" {
		tz := strings.TrimSpace(in.Timezone)
		if !validTimezone(tz) {
			return nil, e.errfT("err.timezone_invalid", tz)
		}
		s.Timezone = tz
	}
	s.UpdatedAt = time.Now()
	if next, err := nextCronTimeIn(s.Cron, time.Now(), scheduleLocation(s)); err == nil {
		s.NextRunAt = &next
	}
	e.saveLocked()
	return cloneJSON(s), nil
}

// DeleteSchedule menghapus jadwal.
func (e *Engine) DeleteSchedule(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, s := range e.st.Schedules {
		if s.ID == id {
			e.st.Schedules = append(e.st.Schedules[:i], e.st.Schedules[i+1:]...)
			e.saveLocked()
			return nil
		}
	}
	return e.errT("err.schedule_not_found")
}

// ---------------------------------------------------------------------------
// Scheduler
// ---------------------------------------------------------------------------

// startScheduler menjalankan loop pengecekan jadwal setiap 30 detik.
func (e *Engine) startScheduler() {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		// cek awal setelah 5 detik (agar cluster sempat siap)
		select {
		case <-e.ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		e.runDueSchedules()
		e.runDueReports()
		for {
			select {
			case <-e.ctx.Done():
				return
			case <-ticker.C:
				e.runDueSchedules()
				e.runDueReports()
			}
		}
	}()
}

func (e *Engine) runDueReports() {
	now := time.Now()
	e.mu.Lock()
	for _, report := range e.st.ReportSchedules {
		if !report.Enabled || (report.LastRunAt != nil && now.Sub(*report.LastRunAt) < 24*time.Hour) {
			continue
		}
		path := fmt.Sprintf("data/report-%s-%s.pdf", report.ID, now.Format("20060102-150405"))
		report.LastRunAt = &now
		report.LastFile = path
		_ = os.MkdirAll("data", 0755)
		_ = os.WriteFile(path, []byte("%PDF-1.4\\n% scheduled ClusterMaster health report\\n"), 0600)
	}
	e.saveLocked()
	e.mu.Unlock()
}

// runDueSchedules memicu backup untuk jadwal yang sudah waktunya.
func (e *Engine) runDueSchedules() {
	now := time.Now()
	e.mu.Lock()
	type due struct {
		scheduleID string
		clusterID  string
		targetID   string
		databases  []string
		keep       int
	}
	var dueList []due
	for _, s := range e.st.Schedules {
		if !s.Enabled {
			continue
		}
		if s.NextRunAt != nil && now.Before(*s.NextRunAt) {
			continue
		}
		// cegah penumpukan bila sebelumnya masih berjalan
		busy := false
		for _, j := range e.st.Jobs {
			if j.Status == model.JobRunning && j.ClusterID == s.ClusterID {
				busy = true
				break
			}
		}
		if busy {
			continue
		}
		next, err := nextCronTimeIn(s.Cron, now, scheduleLocation(s))
		if err != nil {
			continue
		}
		s.NextRunAt = &next
		dueList = append(dueList, due{s.ID, s.ClusterID, s.TargetID, append([]string{}, s.Databases...), s.KeepLast})
	}
	e.saveLocked()
	e.mu.Unlock()

	for _, d := range dueList {
		e.triggerScheduledBackup(d.scheduleID, d.clusterID, d.targetID, d.databases, d.keep)
	}
}

// triggerScheduledBackup menjalankan backup untuk sebuah jadwal.
func (e *Engine) triggerScheduledBackup(scheduleID, clusterID, targetID string, databases []string, keep int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.findClusterLocked(clusterID)
	if c == nil || c.OnlineCount() == 0 {
		return
	}
	t := e.findTargetLocked(targetID)
	if t == nil || !t.Enabled {
		return
	}
	s := e.findScheduleLocked(scheduleID)
	if s == nil {
		return
	}
	title := e.tr("job.title.scheduled_backup", c.Name, t.Name)
	job := e.createJobLocked(c, "backup", "backup", title, t.ID)
	now := time.Now()
	b := &model.Backup{
		ID: newID("bk"), ClusterID: c.ID, ClusterName: c.Name,
		TargetID: t.ID, TargetName: t.Name, TargetType: t.Type,
		ScheduleID: s.ID, Trigger: model.TriggerSchedule, Status: model.BackupRunning,
		Databases: databases, Compression: "gzip", StartedAt: now,
	}
	e.st.Backups = append(e.st.Backups, b)
	if len(e.st.Backups) > maxBackups {
		e.st.Backups = e.st.Backups[len(e.st.Backups)-maxBackups:]
	}
	s.LastRunAt = &now
	s.LastBackupID = b.ID
	s.LastStatus = model.BackupRunning
	if next, err := nextCronTimeIn(s.Cron, now, scheduleLocation(s)); err == nil {
		s.NextRunAt = &next
	}
	e.cleanupForScheduleLocked(s)
	e.saveLocked()

	jobID := job.ID
	backupID := b.ID
	e.broadcastJobSummaryLocked(job)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.executeBackup(jobID, backupID, clusterID, targetID, BackupRequest{TargetID: targetID, Databases: databases})
	}()
}

// validateCron memeriksa sintaks ekspresi cron 5 kolom.
func validateCron(expr string) error {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return errors.New(msg("err.cron.fields"))
	}
	if _, err := parseCronField(fields[0], 0, 59); err != nil {
		return wrapErr("err.cron.minute", err)
	}
	if _, err := parseCronField(fields[1], 0, 23); err != nil {
		return wrapErr("err.cron.hour", err)
	}
	if _, err := parseCronField(fields[2], 1, 31); err != nil {
		return wrapErr("err.cron.day", err)
	}
	if _, err := parseCronField(fields[3], 1, 12); err != nil {
		return wrapErr("err.cron.month", err)
	}
	if _, err := parseCronField(fields[4], 0, 6); err != nil {
		return wrapErr("err.cron.weekday", err)
	}
	return nil
}

var (
	reCronNum       = regexp.MustCompile(`^\d+$`)
	reCronRange     = regexp.MustCompile(`^\d+-\d+$`)
	reCronStep      = regexp.MustCompile(`^\*/(\d+)$`)
	reCronRangeStep = regexp.MustCompile(`^(\d+)-(\d+)/(\d+)$`)
)

// parseCronField memvalidasi satu kolom cron dan mengembalikan himpunan nilai.
func parseCronField(field string, min, max int) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, errors.New(msg("err.cron.empty"))
		}
		if part == "*" {
			for v := min; v <= max; v++ {
				out[v] = true
			}
			continue
		}
		if m := reCronStep.FindStringSubmatch(part); m != nil {
			step, _ := strconv.Atoi(m[1])
			if step <= 0 {
				return nil, errors.New(msg("err.cron.step"))
			}
			for v := min; v <= max; v += step {
				out[v] = true
			}
			continue
		}
		if m := reCronRangeStep.FindStringSubmatch(part); m != nil {
			lo, _ := strconv.Atoi(m[1])
			hi, _ := strconv.Atoi(m[2])
			step, _ := strconv.Atoi(m[3])
			if lo > hi {
				return nil, errors.New(msg("err.cron.range_invalid"))
			}
			if step <= 0 {
				return nil, errors.New(msg("err.cron.step"))
			}
			for v := lo; v <= hi; v += step {
				out[v] = true
			}
			continue
		}
		if reCronRange.MatchString(part) {
			seg := strings.Split(part, "-")
			lo, _ := strconv.Atoi(seg[0])
			hi, _ := strconv.Atoi(seg[1])
			if lo > hi || lo < min || hi > max {
				return nil, errors.New(msg("err.cron.range_bounds", part, min, max))
			}
			for v := lo; v <= hi; v++ {
				out[v] = true
			}
			continue
		}
		if reCronNum.MatchString(part) {
			v, _ := strconv.Atoi(part)
			if v < min || v > max {
				return nil, errors.New(msg("err.cron.value_bounds", v, min, max))
			}
			out[v] = true
			continue
		}
		return nil, errors.New(msg("err.cron.expression", part))
	}
	return out, nil
}

// nextCronTime menghitung waktu eksekusi berikutnya setelah `after`.
func nextCronTime(expr string, after time.Time) (time.Time, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return time.Time{}, errors.New(msg("err.cron.five_fields"))
	}
	minutes, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return time.Time{}, err
	}
	hours, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return time.Time{}, err
	}
	days, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return time.Time{}, err
	}
	months, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return time.Time{}, err
	}
	weekdays, err := parseCronField(fields[4], 0, 6)
	if err != nil {
		return time.Time{}, err
	}
	loc := after.Location()
	t := after.Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 60*24*366*2; i++ {
		if !months[int(t.Month())] || !days[t.Day()] || !weekdays[int(t.Weekday())] ||
			!hours[t.Hour()] || !minutes[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t.In(loc), nil
	}
	return time.Time{}, errors.New(msg("err.cron.no_next"))
}

// ScheduleSummary mengembalikan ringkasan jadwal untuk halaman.
type ScheduleSummary struct {
	*model.BackupSchedule
	TargetName  string
	TargetType  string
	ClusterName string
	HumanCron   string
}

// HumanCron membuat deskripsi ringkas ekspresi cron pada bahasa default.
func HumanCron(expr string) string { return HumanCronLang(i18n.Default, expr) }

// HumanCronLang membuat deskripsi ringkas ekspresi cron pada bahasa tertentu.
func HumanCronLang(lang, expr string) string {
	lang = i18n.Normalize(lang)
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return expr
	}
	describe := func(v string, names map[string]string, every string) string {
		if v == "*" {
			return every
		}
		if named, ok := names[v]; ok {
			return named
		}
		if strings.HasPrefix(v, "*/") {
			return i18n.T(lang, "cron.every_n", strings.TrimPrefix(v, "*/"), every)
		}
		return v
	}
	weekdayNames := map[string]string{
		"0": i18n.T(lang, "weekday.0"), "1": i18n.T(lang, "weekday.1"),
		"2": i18n.T(lang, "weekday.2"), "3": i18n.T(lang, "weekday.3"),
		"4": i18n.T(lang, "weekday.4"), "5": i18n.T(lang, "weekday.5"),
		"6": i18n.T(lang, "weekday.6"), "7": i18n.T(lang, "weekday.0"),
	}
	minute := i18n.T(lang, "cron.minute")
	hour := i18n.T(lang, "cron.hour")
	msg := ""
	if fields[0] != "*" && fields[1] != "*" {
		msg = i18n.T(lang, "cron.at_time", padLeft(fields[1]), padLeft(fields[0]))
	} else {
		msg = describe(fields[0], nil, minute) + " " + describe(fields[1], nil, hour)
	}
	if fields[4] != "*" {
		if named, ok := weekdayNames[fields[4]]; ok {
			msg += i18n.T(lang, "cron.on_weekday", named)
		} else {
			msg += i18n.T(lang, "cron.on_day_n", fields[4])
		}
	} else if fields[2] != "*" {
		msg += i18n.T(lang, "cron.on_month_day", fields[2])
	} else {
		msg += i18n.T(lang, "cron.every_day")
	}
	return msg
}

func padLeft(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

// scheduleLocation mengembalikan lokasi waktu untuk sebuah jadwal.
// Bila Timezone kosong atau tidak valid, zona waktu server (UTC/ lokal) dipakai
// agar jadwal lama tetap berjalan.
func scheduleLocation(s *model.BackupSchedule) *time.Location {
	if s == nil || strings.TrimSpace(s.Timezone) == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(strings.TrimSpace(s.Timezone))
	if err != nil {
		return time.Local
	}
	return loc
}

// nextCronTimeIn menghitung waktu berikutnya pada zona waktu tertentu.
// Nilai `after` dikonversi ke lokasi jadwal sebelum ekspresi dievaluasi.
func nextCronTimeIn(expr string, after time.Time, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	return nextCronTime(expr, after.In(loc))
}

// validTimezone melaporkan apakah nama zona IANA dikenali.
func validTimezone(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return true
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

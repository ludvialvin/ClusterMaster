# TODO — ClusterMaster

Rencana pengembangan dan ide lanjutan. Status saat ini: **v0.1.0 + fitur node/backup (Unreleased)**
(lihat [`CHANGELOG.md`](CHANGELOG.md)).

Legenda: `[x]` selesai · `[ ]` belum · `[~]` sebagian / perlu penyempurnaan.

---

## Selesai (fitur terbaru)

- [x] Daftar node MySQL per cluster (primary/secondary/member) + info runtime
- [x] Editor konfigurasi MySQL per node dengan validasi & katalog aman
- [x] Switchover primary (replication & group replication)
- [x] Query console pada node pilihan
- [x] Backup ke local / NAS-NFS / S3 / SFTP dengan kompresi gzip
- [x] Jadwal backup berbasis cron + retensi `keep_last`
- [x] Restore backup (local/NFS)
- [x] Riwayat backup & halaman manajemen target
- [x] **Tema gelap/terang/ikuti sistem** dengan default mengikuti sistem
- [x] **Multi-bahasa English / Bahasa Indonesia** (default English) — katalog i18n di
  `internal/i18n/`, pilihan di **Settings → Language**, tersimpan di `settings.language`
- [x] **Logo & favicon SVG baru** — `/static/logo.svg` (sidebar + hero dashboard) dan
  `/static/favicon.svg` untuk 16-32 px
- [x] **Mode watch pengembangan** — `make dev` / `make watch` / `tools/devwatch` untuk
  build ulang + restart otomatis tanpa dependensi tambahan

---

## P0 — Keamanan & keandalan dasar

- [x] **Autentikasi & otorisasi** — akun dengan hash bcrypt, sesi cookie (24 jam),
      peran admin/viewer (viewer read-only, 403 untuk mutasi), halaman login/logout,
      manajemen pengguna `/api/users`, dan akun admin awal lewat `-admin-user`/`-admin-password`
      (atau `CM_ADMIN_USER`/`CM_ADMIN_PASSWORD`). Tanpa akun, instalasi tetap terbuka.
- [x] **Enkripsi kredensial** di `data/state.json` (AES-256-GCM dengan kunci dari
      `CLUSTERMASTER_SECRET_KEY`) — mencakup password SSH, root MySQL, **access/secret key S3**,
      dan kredensial SFTP. Data lama yang belum terenkripsi tetap terbaca.
- [x] **Verifikasi host key SSH** — `known_hosts` atau fingerprint per host lewat
      `CLUSTERMASTER_SSH_HOST_KEY`; `InsecureIgnoreHostKey` sudah tidak dipakai lagi.
- [x] **Audit log** — mencatat query,ubah konfigurasi, restore, deploy, dan pengaturan ke
      `GET /api/audit` (in-memory, maks. 1000, aktor = IP klien).
- [x] **Pembatasan query console** — `settings.query.read_only` menolak pernyataan yang
      mengubah data/skema, `settings.query.timeout_seconds` membatasi waktu eksekusi, dan
      konfirmasi destruktif sudah ada di UI.
- [x] **Penanganan error provisioner yang lebih informatif** — pesan menyertakan stderr,
      batas waktu per langkah (`stepTimeout` 60 dtk), dan retry dengan backoff untuk galat
      jaringan sementara (bukan untuk galat perintah).

## P1 — Fitur control plane inti

- [x] **Monitoring SSH nyata** — polling berkala via SSH (`settings.monitor.enabled`,
      `interval_seconds` min 10 dtk); node ditandai offline setelah 3 kegagalan berturut-turut.
- [x] **Failover otomatis** — `settings.failover.auto` mempromosikan kandidat terbaik saat
      primary hilang; kandidat diurutkan berdasarkan lag.
- [x] **Failover semi-otomatis** — panel Failover menampilkan rekomendasi kandidat dan tombol
      promote satu klik (`/api/clusters/{id}/failover`, `/api/failover`).
- [x] **Upgrade versi MySQL** — aksi `upgrade` dengan `version`: replika lebih dulu, primary
      terakhir, health check per node sebelum lanjut.
- [x] **`xtrabackup` / physical backup** — opsi `physical` pada permintaan backup (mode SSH),
      hasil `.tar.gz` dari xtrabackup.
- [x] **Restore dari S3/SFTP** — objek diunduh ke file sementara lalu dipulihkan; file
      sementara dihapus setelah restore selesai.
- [x] **Enkripsi backup & retensi berbasis umur** — `retention_days` per jadwal dan enkripsi
      GPG simetris AES256 (passphrase di Settings) untuk backup maupun restore.
- [x] **PITR** — posisi binlog (GTID + file/posisi) direkam saat backup; panduan restore
      tersedia lewat `GET /api/backups/{id}/pitr` dan posisi terkini lewat
      `GET /api/clusters/{id}/pitr`.
- [x] **Konfigurasi lanjutan per cluster** — `base_port`, `gr_port`, dan `extra_params`
      (variabel MySQL tambahan) saat deploy; diterapkan ke semua node.
- [x] **Hapus node individual** — aksi `remove_node` dengan penjagaan (bukan primary,
      bukan node terakhir, group replication tidak turun di bawah kuorum 3 node).

## P2 — Pengalaman pengguna & observabilitas

- [x] **Log viewer lebih kaya** — filter level, pencarian teks, penghitung baris, salin ke
      clipboard, dan unduh log (JSON) di halaman job.
- [~] **Notifikasi eksternal** — webhook selesai (format generic/Slack/Discord, filter
      `only_error`, diisi lewat Settings); email/lainnya belum.
- [~] **Grafik metrik historis lebih panjang** — retensi configurable, endpoint history, downsampling API, dan pemilih rentang waktu cluster sudah tersedia; dashboard chart lanjutan masih perlu disempurnakan.
- [x] ~~Dark/light theme toggle~~ — selesai: tema system/dark/light dengan auto-save.
- [ ] **Tema & bahasa per pengguna** — saat autentikasi tersedia, simpan preferensi tema dan
      bahasa per akun (saat ini keduanya tersimpan global di `settings.theme` dan
      `settings.language`).
- [x] **Halaman koneksi** — tab Connection di detail cluster: endpoint primary, tabel semua
      endpoint, dan perintah siap pakai dengan tombol salin.
- [x] **Indikator kredensial tersimpan** — password/secret tidak lagi dirender di HTML maupun
      API; Settings menampilkan status "tersimpan" dan nilai baru hanya dikirim bila diubah.
- [x] **Riwayat query** di query console secara in-memory (maks. 50, `GET/DELETE /api/query-history`).
- [x] **Pagination / pencarian** pada daftar job dan backup (`?q=` dan `?page=`, 15 baris/halaman).

## P3 — Integrasi & operasional

- [x] **Export metrik Prometheus** — endpoint `/metrics` (format exposition) untuk status
      cluster, node online/total, QPS, koneksi, CPU, lag per node, backup terakhir, dan job.
- [ ] **Integrasi Docker** — mode provisioning ke container MySQL (bisa jadi mode ketiga).
- [x] **Health endpoint** (`/healthz`, `/readyz`) untuk load balancer / orkestrator.
- [x] **HTTPS bawaan** — flag `-tls-cert` dan `-tls-key` (harus diisi bersamaan) menjalankan
      server dengan TLS.
- [x] **Konfigurasi via file** — flag `-config` menerima berkas YAML atau JSON
      (`addr`, `state`, `tls_cert`, `tls_key`, `secret_key`, `ssh_host_key`); prioritas
      flag > environment > file.
- [x] **Graceful drain** job berjalan saat shutdown — `Engine.Drain(30s)` menunggu job selesai
      sebelum membatalkan context; sisanya ditandai terputus bila melewati batas.
- [x] **Scheduler berbasis timezone** — field `timezone` per jadwal (nama IANA, mis.
      `Asia/Jakarta`); cron dievaluasi pada zona tersebut, kosong = zona server.

## P4 — Kualitas kode & pengujian

- [ ] **Tes provisioner SSH** menggunakan SSH server tiruan / `golang.org/x/crypto/ssh` test server.
- [ ] **Tes upload S3 & SFTP** dengan server tiruan (MinIO / in-process SFTP).
- [ ] **Tes UI/e2e** di CI (Playwright) untuk alur deploy, aksi, query, dan backup.
- [x] **Coverage report** di Makefile (`make cover`, `make cover-html`).
- [x] **Pipeline CI** — `.github/workflows/ci.yml`: `gofmt`, `go vet`, tes, coverage, build CSS.
- [x] **Dokumentasi kontrak API** — `docs/openapi.yaml` (OpenAPI 3.0). Contoh koleksi request belum ada.
- [x] **Batch query** — beberapa pernyataan dipisah titik koma dijalankan berurutan; bila
      salah satu gagal, hasil parsial tetap dikembalikan beserta error.

## P5 — Fitur lanjutan (nice to have)

- [x] **Topologi visual lebih interaktif** — kartu node pada SVG adalah tautan ke halaman
      detail node (hover menyorot kartu, bisa diakses lewat keyboard).
- [x] **Mode multi-cluster dashboard** — pencarian (`?q=`) dan filter status/tipe di halaman
      Cluster. Pengelompokan tag belum.
- [x] **Templates cluster** — CRUD template lewat `/api/templates`; halaman Deploy punya
      pemilih template yang mengisi preset formulir (`?template=<id>`).
- [~] **Kirim event ke SIEM/log eksternal** — webhook retry dan event stream internal tersedia;
      syslog/OTel/log shipping serta delivery history masih perlu dibuat.

---

## P6 — Feature parity control plane

Fitur lanjutan untuk mendekati kelengkapan platform control plane produksi. Item yang sudah
tersedia sebagian ditandai `[~]` dan akan diselesaikan bertahap.

- [~] **Monitoring historis** — retensi configurable, endpoint query historis, downsampling API,
      dan pemilih rentang waktu cluster sudah tersedia; history per node dan chart interaktif
      lanjutan masih perlu dibuat.
- [~] **Alerting rules** — threshold lag, koneksi, CPU, health, dan umur backup dengan cooldown,
      persistence, acknowledgement, event timeline, webhook, dan halaman alerts sudah tersedia;
      threshold disk dan deduplikasi stateful lanjutan masih perlu dibuat.
- [~] **Notifikasi eksternal** — webhook generic/Slack/Discord dengan filter severity, retry
      hingga tiga kali, dan delivery history sudah tersedia; email dan routing lanjutan masih perlu dibuat.
- [~] **Manajemen konfigurasi database** — editor per node sudah ada; tambah profile/policy,
      diff, rollout bertahap, rollback, dan validasi lintas node.
- [~] **Upgrade management** — upgrade MySQL sudah ada; tambah preflight, maintenance window,
      canary/rolling policy, rollback, dan upgrade PostgreSQL `pg_upgrade`.
- [~] **Discovery dan inventaris server** — scan host via SSH dengan inventory CPU/RAM/disk/OS,
      capability MySQL/PostgreSQL/Docker, dan halaman inventory sudah tersedia; grouping/tagging
      serta import host ke deployment masih perlu dibuat.
- [~] **Laporan dan export** — export JSON/CSV untuk cluster, backup, job, audit, event, dan
      metrik serta laporan kesehatan print/PDF sudah tersedia; PDF file dan schedule report masih perlu dibuat.
- [~] **Permission granular** — permission dan `cluster_ids` sudah disimpan pada user, endpoint
      access tersedia, serta filter dashboard/API cluster diterapkan; role custom, operator
      permissions, dan audit keputusan akses masih perlu dibuat.
- [~] **Kontrol akses per cluster** — scope cluster per user dan filtering dashboard/API sudah
      tersedia; team binding dan role per resource masih perlu dibuat.
- [~] **Multi-tenant** — tenant/workspace model, quota dasar, tenant_id pada user/session/cluster,
      endpoint tenant, dan filtering resource sudah tersedia; tenant admin, migrasi existing data,
      serta quota enforcement penuh masih perlu dibuat.
- [~] **Cloud provisioning** — CloudPlan model dan dry-run API sudah tersedia sebagai kontrak
      provider; credential vault, discovery region, dan executor instance/network/storage masih perlu dibuat.
- [~] **Integrasi Docker** — container plan persistence, discovery capability, dan lifecycle
      start/stop/remove via Docker CLI sudah tersedia; metrics, backup, dan discovery container
      aktif masih perlu dibuat.
- [ ] **SIEM/log integration** — syslog, webhook event stream, OpenTelemetry/log shipping,
      retry queue, dan status delivery.
- [~] **Dashboard kustom** — model persistence, saved view, shared flag, API, halaman, dan
      widget layout awal sudah tersedia; editor drag/drop dan filter scope masih perlu dibuat.
- [ ] **Tes UI/e2e parity** — alur user, alert, monitoring historis, provisioning, backup,
      restore, failover, dan permission diuji di CI.

## P7 — Dukungan clustering PostgreSQL

Rencana menambahkan PostgreSQL sebagai mesin database kedua di samping MySQL.
ClusterMaster saat ini terikat ke MySQL di banyak tempat (tipe cluster, provisioner,
katalog konfigurasi, backup, query console), sehingga pekerjaan ini mencakup
generalisasi model `Cluster` agar punya field `engine` (`mysql` | `postgres`).

- [x] **Model `Cluster.Engine` dan generalisasi tipe** — field `engine` (`mysql` default,
      `postgres`), tipe `postgres_streaming`/`postgres_patroni`/`postgres_citus`,
      `model.EngineOf` (state lama tanpa engine terbaca MySQL), dan versi PostgreSQL 14-16.
- [x] **Provisioner PostgreSQL (sandbox)** — `PostgresSandboxProvisioner`: deploy,
      start/stop/restart, streaming replication (pg_basebackup), promote, rescan,
      query console, dan backup simulasi.
- [~] **Provisioner PostgreSQL (SSH)** — install, `postgresql.conf`/`pg_hba.conf`,
      `pg_basebackup`, promote (`pg_ctl promote`), `pg_rewind`, rescan, Inspect,
      ShowConfig/ApplyConfig, RunQuery, dan PITR LSN sudah ada. Patroni/citus belum,
      dan unduhan dump belum diimplementasikan (ssh hanya menghasilkan file di host).
- [ ] **Topologi PostgreSQL** — tipe `postgres_streaming` (primary + standby),
      `postgres_patroni` (failover otomatis), dan `postgres_citus` (distributed),
      dengan dukungan yang sesuai di generator SVG topologi.
- [x] **Katalog konfigurasi PostgreSQL** — 12 variabel (`max_connections`,
      `shared_buffers`, `work_mem`, `maintenance_work_mem`, `wal_level`,
      `synchronous_commit`, `max_wal_senders`, `wal_keep_size`, `checkpoint_timeout`,
      `log_min_duration_statement`, `autovacuum`, `ssl`) dengan validasi tipe/rentang.
- [x] **Query console PostgreSQL** — runner sandbox & SSH, deteksi SELECT/DML/DDL,
      dan pembatasan read-only dari `settings.query` berlaku sama.
- [ ] **Monitoring PostgreSQL** — polling status (`pg_is_in_recovery()`,
      `pg_stat_replication`, lag LSN), metrik QPS/koneksi/CPU, dan `Inspect`
      runtime (versi, uptime, ukuran database).
- [x] **Failover PostgreSQL** — promote satu klik (validasi topologi diperluas) dan
      otomatis (`settings.failover.auto`) memakai `pg_ctl promote` + `pg_rewind`.
- [~] **Backup & restore PostgreSQL** — `pg_dumpall` (logis) + kompresi gzip dan
      target lokal/NFS/S3/SFTP sudah berjalan (termasuk enkripsi GPG).
      `pg_basebackup` fisik dan unduhan dump SSH belum diimplementasikan.
- [~] **PITR PostgreSQL** — posisi LSN (`pg_current_wal_lsn()`) sudah direkam pada
      backup lewat `BinlogPosition`; panduan restore (`restore_command`) belum dibuat.
- [~] **Rolling upgrade PostgreSQL** — aksi `upgrade` dan `UpgradeMySQL` pada provisioner
      PG sudah memakai portal paket per node + health check; `pg_upgrade` belum.
- [~] **Templates & i18n PostgreSQL** — kunci EN/ID untuk tipe, katalog PG, dan pesan
      error sudah lengkap; template cluster PostgreSQL belum disediakan.
- [~] **Tes PostgreSQL** — 8 tes engine (deploy, versi, query, katalog, switchover,
      backup, migrasi engine) + 3 tes API (deploy, query, validasi versi) lulus.
      Tes restore dan failover otomatis PG belum.

---

## Catatan pekerjaan segera berikutnya

1. Autentikasi minimal + enkripsi kredensial (P0) sebelum dipakai di luar lab — termasuk
   secret S3/SFTP yang kini tersimpan.
2. Batasi query console (read-only default) dan audit log untuk mencegah perubahan tak sengaja.
3. Monitoring SSH berkala agar mode nyata punya metrik live seperti sandbox (P1).
4. Restore dari S3/SFTP + retensi berbasis umur untuk melengkapi siklus backup (P1).
5. Tes provisioner SSH, upload S3/SFTP, dan CI (P4) agar perubahan berikutnya aman.

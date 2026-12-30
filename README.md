# ClusterMaster — MySQL Cluster Control Plane

Control plane berbasis **Go** untuk men-deploy dan mengelola cluster **MySQL Replication**
(primary–replica, async/semi-sync) maupun **MySQL Group Replication**
(single-primary / multi-primary), dilengkapi dashboard **Tailwind CSS** yang real-time.

Semua template HTML, CSS, dan JavaScript di-embed ke dalam satu binary Go — cukup satu file
untuk menjalankan seluruh aplikasi.

---

## Daftar isi

- [Fitur](#fitur)
- [Prasyarat](#prasyarat)
- [Mulai cepat](#mulai-cepat)
- [Konfigurasi](#konfigurasi)
- [Mode eksekusi](#mode-eksekusi)
- [Cara pakai dashboard](#cara-pakai-dashboard)
- [Referensi API](#referensi-api)
- [Struktur proyek](#struktur-proyek)
- [Pengembangan & pengujian](#pengembangan--pengujian)
- [Troubleshooting](#troubleshooting)
- [Tema](#tema)
- [Bahasa](#bahasa)
- [Keamanan](#keamanan)
- [Backup](#backup)
- [Catatan desain](#catatan-desain)
- [Dokumen lain](#dokumen-lain)

---

## Fitur

- **Deploy cluster lewat wizard** — pilih tipe (`replication` / `group_replication`), topologi,
  versi MySQL, jumlah & alamat node, kredensial replikasi.
- **Dashboard** — ringkasan cluster, node online, QPS, koneksi, lag replikasi, sparkline,
  dan timeline aktivitas.
- **Detail cluster bertab** — ringkasan (topologi SVG + metrik), **Node & MySQL**,
  **Query console**, dan **Backup**.
- **Daftar node MySQL** — setiap node menampilkan role (primary/secondary/member), status,
  thread replikasi, lag, sumber replikasi, ukuran data, jumlah database/tabel, dan metrik.
- **Konfigurasi per node** — lihat & ubah variabel MySQL (replication, binlog, InnoDB,
  connection, security, performance) langsung dari dashboard, dengan validasi tipe/rentang
  dan filter kategori. Variabel non-dinamis ditandai "restart".
- **Ganti primary (switchover)** — promosikan node mana pun menjadi primary dalam satu klik
  (replication: primary lama otomatis jadi replica; group replication: `set_as_primary`).
- **Query console** — jalankan SQL pada node pilihan (default primary) dengan hasil tabel,
  durasi, affected rows, dan pintasan `Ctrl+Enter`.
- **Backup & restore** — dump MySQL (`mysqldump`, gzip) ke **local disk**, **NAS/NFS**,
  **S3** (S3-kompatibel: MinIO/Wasabi, Signature V4), atau **SFTP**.
- **Jadwal backup** — cron 5 kolom, retensi `keep_last`, riwayat eksekusi, dan tombol
  jalankan-sekarang. Scheduler berjalan di latar dan memicu backup otomatis.
- **Operasi node & cluster** — `start`, `stop`, `restart`, `promote`/switchover, health check
  (`rescan`), tambah node, hapus cluster.
- **Tema tampilan** — **Gelap**, **Terang**, atau **Ikuti sistem** (default). Mode "ikuti sistem"
  otomatis berubah saat perangkat beralih gelap/terang, tanpa reload. Pilihan disimpan per profil
  dan diterapkan sebelum halaman di-render (tanpa kedipan).
- **Job runner asinkron** — setiap operasi berjalan sebagai job dengan progres dan log
  yang di-stream real-time lewat **Server-Sent Events (SSE)**.
- **Monitoring** — metrik agregat cluster tiap 5 detik (mode sandbox) dan status replikasi
  per node (IO/SQL thread, lag, member state, GTID).
- **Dua mode engine**:
  - `sandbox` — simulasi penuh tanpa server MySQL, untuk demo dan pengujian
    (termasuk database simulasi `app` & `analytics` untuk query console).
  - `ssh` — provisioning nyata ke host Linux via SSH (MySQL 8.x, systemd, sudo NOPASSWD).
- **State persisten** ke `data/state.json` dengan penulisan atomik (temp file + rename).
- **Responsif** — layout bekerja di desktop maupun mobile.

## Prasyarat

| Komponen | Versi | Keterangan |
|----------|-------|------------|
| Go | 1.26+ | Dikembangkan dengan Go 1.27.5; `go.mod` menargetkan 1.26 |
| Node.js | 20+ | Hanya diperlukan untuk membangun ulang CSS Tailwind |
| MySQL 8.x | 8.0 / 8.4 | Hanya untuk mode `ssh` di host target |

## Mulai cepat

```bash
# 1. dependensi Go
go mod tidy

# 2. build CSS Tailwind (sekali saja, atau setiap mengubah class di template/JS)
cd web && npm install && npm run build:css && cd ..

# 3. jalankan
go run . -addr :8080 -state data/state.json
```

Buka <http://localhost:8080> lalu klik **Deploy Cluster**.

Build binary tunggal (template, CSS, dan JS di-embed):

```bash
go build -o cluster-master .
./cluster-master -addr :8080
```

Atau pakai Makefile:

```bash
make build   # build CSS + binary
make run     # build + jalankan di :8080
make test    # seluruh tes
```

## Konfigurasi

| Flag | Environment | Default | Keterangan |
|------|-------------|---------|------------|
| `-addr` | `CM_ADDR` | `:8080` | Alamat listen HTTP |
| `-state` | `CM_STATE` | `data/state.json` | Lokasi file state JSON |
| `-tls-cert` | — | _(kosong)_ | Path sertifikat TLS (PEM); aktifkan HTTPS bersama `-tls-key` |
| `-tls-key` | — | _(kosong)_ | Path private key TLS (PEM) |
| `-config` | — | _(kosong)_ | Berkas konfigurasi YAML/JSON (`addr`, `state`, `tls_cert`, `tls_key`, `secret_key`, `ssh_host_key`) |
| `-admin-user` | `CM_ADMIN_USER` | _(kosong)_ | Akun admin awal (dibuat bila belum ada pengguna) |
| `-admin-password` | `CM_ADMIN_PASSWORD` | _(kosong)_ | Password akun admin awal |

Environment tambahan:

| Environment | Default | Keterangan |
|-------------|---------|------------|
| `CLUSTERMASTER_SECRET_KEY` | _(kosong)_ | Kunci enkripsi kredensial di `state.json` (AES-256-GCM): base64 32 byte, atau frasa yang diturunkan menjadi 32 byte. Tanpa ini kredensial disimpan polos dan peringatan dicatat saat start. |
| `CLUSTERMASTER_SSH_HOST_KEY` | `~/.ssh/known_hosts` bila ada | Verifikasi host key SSH: `known_hosts=/path/file`, `fingerprint=SHA256:…`, atau `insecure` (hanya untuk lab). Tanpa ini, `known_hosts` bawaan dipakai bila ada; jika tidak, mode `insecure` dengan peringatan. |

Pengaturan default lain (mode engine, versi MySQL default, kredensial SSH default) diatur
dari halaman **Settings** atau endpoint `PUT /api/settings`, dan disimpan di file state.

Notifikasi webhook (opsional) juga diatur dari **Settings**: URL, format payload
(`generic` / `slack` / `discord`), aktif/tidak, dan opsi `only_error`.

Fitur control plane lain di **Settings**: **SSH monitoring** (`monitor.enabled`,
`monitor.interval_seconds` — polling status node via SSH) dan **failover** (`failover.auto` —
promosi primary otomatis). Backup menerima opsi `physical` untuk xtrabackup; posisi binlog
untuk PITR tersedia lewat `/api/clusters/{id}/pitr`.

## Mode eksekusi

### Sandbox

Semua operasi disimulasikan: log menyerupai perintah MySQL sebenarnya (`CHANGE REPLICATION
SOURCE TO`, `START GROUP_REPLICATION`, `SET GLOBAL group_replication_*`, dan seterusnya),
status node berubah sesuai aksi, dan metrik (QPS, koneksi, CPU, lag) dihasilkan secara acak
setiap 5 detik. Cocok untuk mencoba alur deploy, failover, dan monitoring tanpa risiko.

### SSH (server nyata)

- Host target: Linux dengan **systemd**, user SSH dengan **sudo NOPASSWD**.
- MySQL 8.x terpasang — bila belum, provisioner mencoba meng-install via `apt-get`, `dnf`,
  atau `yum`.
- Provisioner menulis `/etc/mysql/conf.d/clustermaster.cnf`:
  `server_id`, `port`, `gtid_mode=ON`, `enforce_gtid_consistency=ON`,
  `log_replica_updates=ON`, `binlog_format=ROW`, `relay_log=relay-bin`, `skip_name_resolve=ON`,
  lalu restart service.
- **Replication**: menyiapkan user replikasi di primary, lalu `CHANGE REPLICATION SOURCE`
  + `START REPLICA` (auto-position) di tiap replica. Semi-sync diaktifkan bila plugin tersedia.
- **Group Replication**: mengonfigurasi `group_replication_*=...` di tiap node, bootstrap di
  founder, lalu `START GROUP_REPLICATION` di anggota lain; menunggu node mencapai `ONLINE`.
- Root MySQL memakai `auth_socket` (default Debian/Ubuntu) secara default. Isi "Root password"
  di form hanya bila root memakai password.

> ⚠️ Kredensial SSH & password replikasi disimpan apa adanya di `data/state.json`.
> Gunakan hanya di jaringan tepercaya dan amankan file state (`chmod 600`).

## Cara pakai dashboard

| Halaman | Isi |
|---------|-----|
| `/` **Dashboard** | Statistik global (cluster, node online, QPS, lag maks), kartu cluster dengan sparkline, timeline aktivitas terbaru |
| `/clusters` **Clusters** | Daftar semua cluster dengan status, node, QPS, koneksi, lag |
| `/clusters/{id}?tab=overview` | Topologi SVG, grafik metrik live, operasi terakhir, event cluster |
| `/clusters/{id}?tab=nodes` | **Daftar node MySQL**: role primary/secondary, thread replikasi, lag, ukuran data, aksi per node, dan panel switchover |
| `/clusters/{id}?tab=query` | **Query console** pada node pilihan, dengan hasil tabel dan pintasan SQL |
| `/clusters/{id}?tab=backup` | Backup manual + daftar jadwal + riwayat backup cluster |
| `/clusters/{id}/nodes/{nodeID}` | Detail node: info runtime, **editor konfigurasi MySQL**, status replikasi, tautan cepat |
| `/backups` | Kelola **target penyimpanan** (local/NAS/S3/SFTP), **jadwal** lintas cluster, dan riwayat |
| `/deploy` **Deploy Cluster** | Wizard 3 langkah: tipe & topologi → node → mode & kredensial |
| `/jobs` **Jobs & Log** | Daftar job dan log streaming real-time |
| `/settings` **Settings** | **Tema tampilan** (ikut sistem / gelap / terang), mode engine default, versi MySQL default, kredensial SSH default |

Alur umum:

1. Buka **Deploy Cluster**, isi nama cluster, pilih **Replication** atau **Group Replication**.
2. Pilih topologi yang sesuai (opsi menyesuaikan tipe cluster).
3. Tambahkan node (1–9; Group Replication butuh minimal 3 node untuk quorum).
4. Pilih mode **Sandbox** (simulasi) atau **SSH** (server nyata), lalu klik **Deploy cluster**.
5. Halaman detail cluster terbuka; log deployment mengalir real-time.
6. Setelah status **Healthy**, jalankan aksi pada tiap node: Restart, Stop, Start,
   Promote ke primary, Health check, tambah node, atau hapus cluster.

## Referensi API

| Method | Path | Keterangan |
|--------|------|------------|
| GET | `/api/events` | Stream SSE: `job`, `log`, `metrics`, `event`, `cluster`, `backup` |
| GET | `/healthz` | Liveness probe (JSON `{status, check, uptime}`) |
| GET | `/readyz` | Readiness probe (JSON; 503 bila engine/state belum siap) |
| GET | `/metrics` | Metrik format Prometheus (cluster, node, QPS, lag, backup, job) |
| GET | `/api/clusters` | Daftar cluster |
| POST | `/api/clusters` | Buat & deploy cluster (202) |
| GET | `/api/clusters/{id}` | Detail cluster |
| POST | `/api/clusters/{id}/actions` | Aksi pada cluster/node (202) |
| GET | `/api/clusters/{id}/nodes` | Daftar node (role, status, role primary/secondary) |
| GET | `/api/clusters/{id}/nodes/{nodeID}` | Info runtime node (versi, uptime, ukuran data) |
| GET | `/api/clusters/{id}/nodes/{nodeID}/config` | Konfigurasi MySQL + override |
| PUT | `/api/clusters/{id}/nodes/{nodeID}/config` | Terapkan perubahan konfigurasi |
| DELETE | `/api/clusters/{id}/nodes/{nodeID}/config` | Reset override konfigurasi |
| POST | `/api/clusters/{id}/query` | Jalankan SQL (`node_id` opsional, default primary) |
| GET | `/api/templates` | Daftar template deploy |
| POST | `/api/templates` | Buat template deploy |
| GET / PUT / DELETE | `/api/templates/{id}` | Ambil / ubah / hapus template |
| GET | `/api/query-history?cluster={id}&limit={n}` | Riwayat query console (in-memory, maks. 50) |
| GET | `/api/audit?action={a}&cluster={id}&failed=1&limit={n}` | Audit log (query, konfigurasi, restore, deploy, pengaturan) |
| POST | `/api/auth/login` | Login (memasang cookie sesi) |
| POST | `/api/auth/logout` | Logout |
| GET | `/api/auth/me` | Info sesi aktif |
| GET / POST | `/api/users` | Daftar / buat pengguna (admin) |
| PUT / DELETE | `/api/users/{username}` | Ubah / hapus pengguna (admin) |
| GET | `/api/failover` | Status failover semua cluster (primary hilang + kandidat) |
| GET | `/api/clusters/{id}/failover` | Status failover satu cluster |
| GET | `/api/clusters/{id}/pitr` | Posisi binlog terkini untuk PITR |
| GET | `/api/backups/{id}/pitr?until={waktu}` | Panduan restore point-in-time |
| DELETE | `/api/audit` | Kosongkan audit log |
| DELETE | `/api/query-history` | Kosongkan riwayat query console |
| POST | `/api/clusters/{id}/switchover` | Promosikan node menjadi primary (202) |
| GET | `/api/backup-targets` | Daftar target penyimpanan |
| POST | `/api/backup-targets` | Buat target (local/nfs/s3/sftp) |
| PUT / DELETE | `/api/backup-targets/{id}` | Ubah / hapus target |
| GET | `/api/backups?cluster={id}` | Riwayat backup |
| POST | `/api/clusters/{id}/backups` | Jalankan backup manual (202) |
| POST | `/api/backups/{id}/restore` | Restore backup ke cluster (202) |
| GET | `/api/clusters/{id}/schedules` | Daftar jadwal backup |
| POST | `/api/clusters/{id}/schedules` | Buat jadwal backup |
| PUT / DELETE | `/api/schedules/{id}` | Ubah / hapus jadwal |
| POST | `/api/schedules/{id}/run` | Jalankan jadwal sekarang (202) |
| GET | `/api/jobs?cluster={id}` | Daftar job (maks. 100 terbaru) |
| GET | `/api/jobs/{id}` | Detail job beserta log |
| GET | `/api/settings` | Pengaturan default (termasuk `theme` dan `language`) |
| PUT | `/api/settings` | Ubah pengaturan default; `theme` = `system` \| `dark` \| `light`, `language` = `en` \| `id` |

Nilai `language` di luar `en` / `id` ditolak dengan **400**. Bawaan: `en`.

Aksi yang tersedia: `start`, `stop`, `restart`, `promote`, `rescan`, `add_node`,
`remove_node`, `upgrade` (dengan `version`), `destroy`.
Backup: `backup` (manual/terjadwal) dan `restore` menjadi job tersendiri dengan log.
Jadwal backup menerima `timezone` (nama IANA, mis. `Asia/Jakarta`); kosong berarti zona server.
Jadwal juga menerima `retention_days` untuk menghapus backup yang lebih tua dari N hari
(0 = nonaktif) dan `keep_last` untuk menyisakan N backup terbaru.

Saat membuat cluster, `base_port`, `gr_port`, dan `extra_params` (variabel MySQL tambahan)
dapat diisi untuk konfigurasi lanjutan. Enkripsi backup GPG diaktifkan di **Settings**
(`settings.backup.encrypt` + passphrase); berkas backup berakhiran `.gpg` dan didekripsi
otomatis saat restore.
Query console mendukung batch: beberapa pernyataan dipisah titik koma dijalankan berurutan dan
hasilnya ditampilkan per pernyataan.

Pembatasan query console diatur di **Settings**: `settings.query.read_only` menolak
pernyataan yang mengubah data/skema, dan `settings.query.timeout_seconds` membatasi waktu
eksekusi. Audit log mencatat query, perubahan konfigurasi, restore, deploy, dan pengaturan
lewat `GET /api/audit`.

Kontrak API lengkap (skema request/response) tersedia di
[`docs/openapi.yaml`](docs/openapi.yaml) — dapat dibuka dengan Swagger UI, Redoc, atau
`npx @redocly/cli preview-docs docs/openapi.yaml`.

Contoh ubah konfigurasi node:

```bash
curl -X PUT localhost:8080/api/clusters/{id}/nodes/{nodeID}/config \
  -H 'Content-Type: application/json' \
  -d '{"changes":[{"name":"max_connections","value":"500"},{"name":"slow_query_log","value":"ON"}]}'
```

Contoh query console:

```bash
curl -X POST localhost:8080/api/clusters/{id}/query \
  -H 'Content-Type: application/json' \
  -d '{"statement":"SELECT * FROM app.orders LIMIT 10;"}'
```

Contoh membuat target S3 dan jadwal harian:

```bash
# target S3 (kompatibel MinIO/Wasabi)
curl -X POST localhost:8080/api/backup-targets -H 'Content-Type: application/json' -d '{
  "name": "s3-prod", "type": "s3", "enabled": true,
  "bucket": "db-backups", "prefix": "mysql", "region": "ap-southeast-1",
  "endpoint": "https://s3.ap-southeast-1.amazonaws.com",
  "access_key": "AKIA...", "secret_key": "..."
}'

# jadwal harian pukul 02:00, simpan 7 terakhir
curl -X POST localhost:8080/api/clusters/{id}/schedules -H 'Content-Type: application/json' -d '{
  "name": "harian-02", "target_id": "{target-id}",
  "cron": "0 2 * * *", "enabled": true, "keep_last": 7
}'
```

Contoh deploy Replication via API:

```bash
curl -X POST localhost:8080/api/clusters -H 'Content-Type: application/json' -d '{
  "name": "prod-repl",
  "type": "replication",
  "topology": "semi_sync",
  "version": "8.4",
  "mode": "sandbox",
  "nodes": [{"name":"db-1"},{"name":"db-2"},{"name":"db-3"}]
}'
```

Contoh deploy Group Replication:

```bash
curl -X POST localhost:8080/api/clusters -H 'Content-Type: application/json' -d '{
  "name": "prod-gr",
  "type": "group_replication",
  "topology": "single-primary",
  "version": "8.4",
  "mode": "sandbox",
  "nodes": [{"name":"gr-1"},{"name":"gr-2"},{"name":"gr-3"}]
}'
```

Contoh aksi (stop node):

```bash
curl -X POST localhost:8080/api/clusters/{cluster-id}/actions \
  -H 'Content-Type: application/json' \
  -d '{"action":"stop","node_id":"{node-id}"}'
```

Kode status: `202` untuk operasi asinkron, `400` untuk validasi gagal, `404` untuk
cluster/job yang tidak ada, `409` untuk nama cluster yang sudah dipakai atau masih ada
operasi berjalan pada cluster tersebut.

Field `repl_password` pada POST cluster dibuat otomatis bila dikosongkan.

## Struktur proyek

```
main.go                      wiring server + graceful shutdown
internal/model/              tipe data (Cluster, Node, Job, Event, Settings)
  server.go                  ServerInfo, ConfigItem, QueryResult
  backup.go                  BackupTarget, BackupSchedule, Backup
internal/store/              persistensi state JSON atomik
internal/engine/
  engine.go                  state, SSE hub, job runner, event, scheduler startup
  provision.go               antarmuka Provisioner & NodeSpec
  sandbox.go                 provisioner simulasi + monitor loop + inspeksi/config/query
  sandbox_sql.go             mini SQL engine untuk query console (sandbox)
  config_catalog.go          katalog variabel MySQL + validasi
  ssh.go                     provisioner SSH (MySQL nyata)
  ssh_extra.go               inspeksi, config, query, dump/restore via SSH
  ops.go                     validasi, deploy, aksi, status, failover
  node_service.go            detail cluster, config node, query console, switchover
  backup.go                  target/jadwal backup, eksekusi, restore, cron
  storage.go                 routing target & kompresi gzip
  s3.go                      upload S3 (AWS Signature V4)
  sftp.go                    upload SFTP
internal/api/                HTTP: halaman, JSON API, SSE
  handlers_feature.go        endpoint node/config/query/switchover/backup/schedule
  pages_feature.go           halaman node, backup, backups
internal/secret/             enkripsi kredensial (AES-GCM) + kunci dari env
internal/hostkey/            verifikasi host key SSH (known_hosts / fingerprint)
internal/config/             konfigurasi berkas YAML/JSON (flag -config)
internal/i18n/               katalog pesan Inggris & Indonesia + formatter
  i18n.go                    Lookup/T/Format/Error, Kind (404/409), bahasa aktif
  catalog_en.go              katalog dasar bahasa Inggris (bawaan)
  catalog_id.go              katalog dasar bahasa Indonesia
  catalog_*.go               katalog per area (page, dashboard, cluster, node,
                             deploy, backup, config, time, client/JS)
internal/ui/
  render.go                  renderer template + helper (sparkline, timeAgo, humanSize)
  topology.go                view-model + generator SVG topologi
  templates/*.html           layout, dashboard, clusters, cluster, node, backup(s),
                             deploy, jobs, settings, node_card, query, backup_parts
  assets/logo.svg            logo utama (sidebar 36px, hero dashboard 72px)
  assets/favicon.svg         favicon sederhana untuk 16-32px
  assets/app.js              SSE client, aksi, wizard
  assets/features.js         config editor, query console, switchover, backup, modal
  assets/theme.js            manajemen tema (system/dark/light) + pilihan bahasa, auto-save
  assets/app.css             hasil build Tailwind (token tema gelap & terang)
web/src/app.css              sumber Tailwind (theme tokens, komponen, tema, animasi)
docs/openapi.yaml            kontrak API (OpenAPI 3.0)
.github/workflows/ci.yml     pipeline CI: gofmt, vet, tes, coverage, build CSS
tools/devwatch/              watcher pengembangan: build ulang + restart otomatis
  main.go                    siklus build/restart, debounce, penanganan Ctrl+C
  procattr_linux.go          process group + Pdeathsig (Linux)
  procattr_other.go          process group (non-Linux)
```

## Pengembangan & pengujian

### Mode watch (auto-reload saat develop)

Template HTML, CSS, dan JS **di-embed ke dalam biner** (`go:embed`), sehingga perubahan berkas
tersebut baru terlihat setelah build ulang. Mode watch menangani itu otomatis: setiap perubahan
pada kode Go, template, CSS, JS, atau SVG memicu build ulang dan restart server.

```bash
# Cara termudah: Tailwind watch + Go/template watch sekaligus
make dev

# Hanya watcher Go/template (CSS di-build sekali di awal)
make watch

# Tanpa Makefile
go run ./tools/devwatch -addr :8080 -state data/state.json
```

Buka **http://localhost:8080**. Setiap kali berkas disimpan, watcher akan mencetak
`build selesai dalam …ms` lalu me-restart server; cukup refresh browser.

Yang dipantau: `*.go`, `*.html`, `*.css`, `*.js`, `*.svg` — dengan `node_modules/`, `.git/`,
dan `data/` diabaikan.

Perilaku saat pengembangan:

| Situasi | Yang terjadi |
|---------|--------------|
| Berkas berubah | Build ulang, server lama dihentikan rapi, server baru dijalankan. |
| **Build gagal** (mis. sintaks rusak) | Server lama **tetap berjalan** agar sesi tidak terputus; pesan error dicetak. |
| `Ctrl+C` | Server anak dihentikan, port dilepas, tidak ada proses tertinggal. |
| Beberapa berkas disimpan beruntun | Perubahan digabung (debounce 350 ms) menjadi satu build. |

Opsi yang tersedia:

```bash
go run ./tools/devwatch -h
#  -addr      alamat listen HTTP            (default ":8080")
#  -state     lokasi file state JSON        (default "data/state.json")
#  -bin       lokasi biner hasil build      (default: $TMPDIR/cluster-master-dev)
#  -debounce  jeda penggabungan perubahan   (default 350ms)
#  -interval  interval pemindaian berkas    (default 400ms)
```

Catatan: watcher hanya memakai pustaka standar Go (polling mtime), jadi **tidak menambah
dependensi** dan tidak perlu memasang `air`/`watchexec`/`entr`.

Siklus kerjanya:

```
simpan berkas → devwatch mendeteksi mtime berubah → go build → SIGTERM server lama
             → jalankan biner baru → refresh browser
```

`make dev` menjalankan dua proses berdampingan: **Tailwind watch** (menulis
`internal/ui/assets/app.css` setiap ada class baru) dan **devwatch** (build + restart). Karena
`app.css` termasuk yang dipantau, perubahan class Tailwind pun memicu rebuild otomatis —
keduanya cukup dengan satu perintah.

### Perintah lain

```bash
# CSS watch saat mengubah template/JS
cd web && npm run watch:css

# tes
go test ./...
go test -short ./...     # lewati tes engine/API yang menjalankan simulasi deploy
```

Cakupan tes saat ini:

- `internal/engine` — deploy replication (async/semi-sync), deploy group replication
  (single-primary/multi-primary), validasi input, failover replication, promote GR,
  quorum GR, tambah node & hapus cluster, penolakan aksi bersamaan, detail cluster,
  konfigurasi per node, query console, switchover, backup/restore, jadwal & scheduler cron.
- `internal/api` — render semua halaman & aset, deploy via API, halaman detail + topologi SVG,
  validasi & konflik nama, endpoint aksi & job, settings (**termasuk tema**), endpoint
  node/config/query/switchover/backup/schedule, streaming SSE (termasuk nama event).

Setelah mengubah CSS (`web/src/app.css`) atau class Tailwind di template/JS, jalankan
`npm run build:css` (atau `make css`) agar `internal/ui/assets/app.css` diperbarui — file
itulah yang di-embed. Mode `make dev` menjalankan Tailwind watch sehingga langkah ini otomatis.

## Troubleshooting

| Gejala | Penyebab umum | Solusi |
|--------|---------------|--------|
| `sedang dalam proses deployment` saat menjalankan aksi | Cluster masih deploying atau masih ada job berjalan | Tunggu job selesai; cek halaman Jobs |
| Status cluster `degraded` | Ada node offline, primary hilang, atau lag > 30s | Jalankan Start pada node, atau Promote node online untuk primary baru |
| Status cluster `offline` | Semua node offline, atau Group Replication kehilangan quorum | Nyalakan kembali node hingga mayoritas online |
| Deploy SSH gagal `sudo gagal` | User SSH tidak punya sudo NOPASSWD | Atur sudoers atau gunakan user yang berhak |
| Deploy SSH gagal `SQL gagal` | Root MySQL memakai password, tapi field kosong | Isi "Root password MySQL" di form deploy |
| `render ... can't evaluate field` | Data template tidak cocok dengan template | Pastikan perubahan view-model dan template sinkron; jalankan `go test ./...` |
| Perubahan class Tailwind tidak muncul | `app.css` belum di-build ulang | `cd web && npm run build:css`, lalu build ulang binary |
| Tema tidak berubah saat OS beralih mode | Preferensi tersimpan `dark`/`light`, bukan `system` | Pilih **Ikuti sistem** di Settings → Tampilan |
| Warna aneh/teks tak terbaca setelah kustomisasi CSS | Token tema tidak dipetakan untuk kedua tema | Tambahkan padanan di blok `[data-theme="light"]` pada `web/src/app.css`, lalu rebuild CSS |

## Tema

Tema diatur di **Settings → Tampilan** dengan tiga pilihan:

| Pilihan | Perilaku |
|---------|----------|
| **Ikuti sistem** (default) | Membaca `prefers-color-scheme` perangkat; berubah otomatis saat OS beralih mode, tanpa reload. |
| **Gelap** | Selalu tampilan gelap. |
| **Terang** | Selalu tampilan terang. |

Cara kerjanya:

- Preferensi disimpan di `settings.theme` (`system` / `dark` / `light`).
- Server menulis `data-theme` (nilai teresolusi) dan `data-theme-pref` (preferensi) pada `<html>`;
  inline script kecil di `<head>` menyesuaikan tema sebelum halaman di-paint sehingga tidak ada
  kedipan warna.
- Semua warna UI didefinisikan sebagai CSS variable (`--color-*`) lalu dipetakan ulang per tema
  di `web/src/app.css` (`[data-theme="light"]`), termasuk warna diagram topologi SVG
  (`--cm-topo-*`).
- Memilih tema langsung berlaku dan **tersimpan otomatis**; tombol "Simpan pengaturan"
  tetap tersedia untuk pengaturan lain.

## Bahasa

Antarmuka tersedia dalam **dua bahasa** dan **bahasa Inggris adalah bawaan**:

| Bahasa | Kode | Label |
|--------|------|-------|
| English (default) | `en` | *English* |
| Bahasa Indonesia | `id` | *Bahasa Indonesia* |

Cara mengganti: buka **Settings → Language**, pilih bahasa, dan halaman akan dimuat ulang
otomatis. Pilihannya disimpan ke `settings.language`, sehingga berlaku untuk semua request
berikutnya (halaman, pesan error API, dan log job).

Cakupan penerjemahan:

- Seluruh teks antarmuka: navigasi, judul halaman, tabel, formulir, tombol, badge status,
  pesan kosong, serta deskripsi variabel konfigurasi MySQL.
- Pesan engine (error, log job, event, judul job) dan teks waktu (`2 jam lalu`) serta
  cron ramah-baca (`Jam 02:00` / `At 02:00`).
- String JavaScript sisi klien: kamus diterjemahkan di server lalu disuntik sebagai
  `window.CM_I18N`, sehingga toast dan dialog konfirmasi ikut berganti bahasa.

Catatan:

- Istilah teknis dipertahankan apa adanya: **primary**, **replica**, **Group Replication**,
  **GTID**, **binlog**, **InnoDB**, **mysqldump**, **S3**, **SFTP**, dan sejenisnya.
- Pemetaan status HTTP (`400` / `404` / `409`) memakai klasifikasi error terstruktur
  (`i18n.Kind`), bukan pencocokan teks pesan, sehingga tetap benar di kedua bahasa.
- Dokumentasi (README, CHANGELOG, TODO) ditulis dalam bahasa Indonesia; yang bersifat
  multi-bahasa hanyalah antarmuka aplikasi.

## Keamanan

- **Autentikasi**: buat akun admin saat start dengan `-admin-user`/`-admin-password` (atau
  env `CM_ADMIN_USER`/`CM_ADMIN_PASSWORD`). Begitu ada akun, seluruh halaman dan API wajib
  login (sesi cookie 24 jam). Peran `admin` boleh semuanya; `viewer` hanya membaca — mutasi
  ditolak **403**. Tanpa akun terdaftar, instalasi tetap terbuka (agar tidak terkunci).
- Password pengguna disimpan sebagai hash **bcrypt**; tidak pernah dikirim ke klien.
- **Kredensial state dienkripsi** AES-256-GCM bila `CLUSTERMASTER_SECRET_KEY` diisi (password
  SSH/MySQL/root, key S3, kredensial SFTP); tanpa kunci, tersimpan polos dan peringatan
  dicatat. File state berizin `0600`.
- API menyamarkan rahasia pada respons (`password`, `secret_key`, passphrase backup) dan
  halaman Settings hanya menampilkan penanda "tersimpan".
- **Verifikasi host key SSH** aktif lewat `CLUSTERMASTER_SSH_HOST_KEY` (`known_hosts=`,
  `fingerprint=`, atau `insecure`); `InsecureIgnoreHostKey` tidak dipakai lagi.
- Login, logout, manajemen pengguna, query, perubahan konfigurasi, restore, deploy, dan
  perubahan pengaturan tercatat di **audit log** (`GET /api/audit`).
- Semua perintah SQL dijalankan lewat SSH dengan `sudo -n`; tidak ada koneksi database langsung
  dari control plane. Query console memakai jalur yang sama.
- Query console dapat menjalankan pernyataan yang mengubah data (INSERT/UPDATE/DELETE/DDL).
  Gunakan hanya di lingkungan tepercaya, dan berhati-hati pada primary produksi.
- Backup memuat seluruh isi database — file hasil dump tidak dienkripsi di sisi ClusterMaster.

## Backup

- **Target**: `local` (path direktori), `nfs` (mount NAS), `s3` (S3-kompatibel: AWS, MinIO,
  Wasabi; dukungan endpoint kustom & Signature V4), `sftp`.
- **Sumber dump**: node primary bila ada, selain itu node online pertama. `mysqldump
  --single-transaction --quick --routines --triggers --set-gtid-purged=ON`.
- **Kompresi**: gzip (default). Nama file: `{cluster}-{node}-{YYYYMMDD-HHMMSS}.sql.gz`.
- **Jadwal**: cron 5 kolom; scheduler memeriksa tiap 30 detik, melewati jadwal bila cluster
  masih sibuk, dan memangkas riwayat sesuai `keep_last`.
- **Restore**: hanya dari target `local`/`nfs` (S3/SFTP belum didukung untuk restore),
  dijalankan pada primary dan tercatat sebagai job dengan log.

## Catatan desain

- Nama cluster: 3–32 karakter; nama node: 2–32 karakter. Huruf kecil, angka, tanda hubung.
- Group Replication membutuhkan minimal 3 node (quorum) pada mode SSH; di sandbox jumlah node
  lebih sedikit tetap diizinkan untuk demo.
- Hanya satu operasi berjalan per cluster pada satu waktu (409 bila sibuk).
- Status cluster diturunkan dari kondisi node:
  - `healthy` — semua node online, primary aktif, lag < 30s.
  - `degraded` — ada node offline / primary hilang / lag tinggi.
  - `offline` — semua node offline atau kehilangan quorum (GR).
  - `failed` — deployment gagal.
- Promote pada Replication memindahkan primary dan mengubah primary lama menjadi replica;
  Promote pada Group Replication single-primary memakai `group_replication_set_as_primary`.
- Menghentikan primary Replication tidak menggagalkan aksi, tetapi cluster menjadi
  `degraded` tanpa primary sampai ada node lain yang di-promote.
- Job/cluster/node yang masih berstatus berjalan saat server dimatikan ditandai gagal/terputus
  ketika server start kembali.
- Konfigurasi variabel MySQL dibatasi pada katalog aman (lihat `config_catalog.go`). Variabel
  replikasi kritis (`gtid_mode`, `binlog_format`) ditampilkan tetapi tidak dapat diubah dari UI.
- Perubahan konfigurasi non-dinamis tetap disimpan sebagai override dan ditandai "restart";
  nilainya diterapkan ke server pada siklus `SET PERSIST`/restart berikutnya.
- Query console di mode sandbox memakai mini SQL engine (SELECT/SHOW/INSERT/UPDATE/DELETE
  dengan `LIMIT` dan `WHERE kolom = nilai` sederhana) — bukan parser SQL lengkap.

## Dokumen lain

- [`CHANGELOG.md`](CHANGELOG.md) — riwayat perubahan per versi.
- [`TODO.md`](TODO.md) — rencana pengembangan dan ide lanjutan.

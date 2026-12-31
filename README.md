# ClusterMaster

Control plane berbasis Go untuk deployment, monitoring, operasi, backup, dan pengelolaan cluster database.

Template HTML, CSS, dan JavaScript di-embed ke dalam binary Go. Aplikasi dapat dijalankan langsung sebagai satu binary atau melalui Docker Compose.

## Fitur utama

- Dashboard operasional dengan health summary, cluster monitor, alert center, activity feed, dan quick actions.
- Deploy MySQL Replication dan Group Replication.
- Dukungan PostgreSQL pada mode dan alur yang sudah tersedia di engine.
- Mode `sandbox` untuk demo tanpa server database nyata.
- Mode `ssh` untuk provisioning dan operasi pada host Linux melalui SSH.
- Monitoring QPS, koneksi, CPU, replication lag, status node, dan metrik historis.
- Alert threshold untuk health, lag, koneksi, CPU, disk, dan umur backup.
- Failover, switchover, start, stop, restart, rescan, upgrade, tambah, dan hapus node.
- Query console dengan read-only mode, timeout, batch query, dan query history.
- Backup, restore, jadwal backup, retensi, PITR, local/NFS/S3/SFTP, dan enkripsi backup.
- User management, role admin/viewer, permission, scope cluster, dan tenant dasar.
- Setup admin wajib saat instalasi baru.
- Server discovery dan inventory melalui SSH.
- Export JSON/CSV, laporan kesehatan HTML, dan PDF health report.
- Alert acknowledgement, audit log, webhook retry, dan delivery history.
- Dashboard custom dengan widget drag-and-drop dan layout tersimpan.
- Dockerfile multi-stage dengan image runtime binary-only.

## Prasyarat

| Komponen | Versi |
|---|---|
| Go | 1.26 atau lebih baru |
| Node.js | 20 atau lebih baru, hanya untuk build CSS |
| Docker | Opsional untuk deployment container |
| MySQL | 8.x, hanya diperlukan mode SSH MySQL |
| Linux + systemd | Diperlukan pada host target mode SSH |

## Menjalankan secara lokal

### Build dan run

```bash
go mod download
make build
./cluster-master -addr :8080 -state data/state.json
```

Buka:

```text
http://localhost:8080
```

### Development dengan auto-reload

```bash
make dev
```

Watcher memantau perubahan Go, template, CSS, JavaScript, dan SVG, lalu melakukan build serta restart otomatis.

Perintah lain:

```bash
make watch       # watcher Go/template
make css         # build CSS Tailwind
make run         # build lalu jalankan aplikasi
make test        # seluruh test Go
make vet         # pemeriksaan go vet
```

## Setup admin wajib

Pada instalasi baru, aplikasi mengarahkan semua akses ke:

```text
/setup
```

Buat akun administrator pertama melalui halaman tersebut. Setelah berhasil, aplikasi mengarahkan ke `/login` dan seluruh halaman/API membutuhkan sesi login.

Alternatifnya, admin awal dapat dibuat saat aplikasi mulai:

```bash
./cluster-master \
  -admin-user admin \
  -admin-password 'ganti-password-kuat'
```

Atau melalui environment variable:

```bash
CM_ADMIN_USER=admin \
CM_ADMIN_PASSWORD='ganti-password-kuat' \
./cluster-master
```

## Menjalankan dengan Docker Compose

Salin environment template:

```bash
cp .env.example .env
```

Edit `.env`, terutama:

```env
CM_ADMIN_USER=admin
CM_ADMIN_PASSWORD=ganti-password-kuat
CLUSTERMASTER_SECRET_KEY=ganti-dengan-secret-kuat
```

Build dan jalankan:

```bash
docker compose build
docker compose up -d
```

Lihat log:

```bash
docker compose logs -f cluster-master
```

Aplikasi tersedia di:

```text
http://localhost:8080
```

Compose menggunakan volume `cluster-master-data` untuk menyimpan `/data/state.json`.

### Image Docker

`Dockerfile` memakai multi-stage build:

1. Stage builder mengompilasi binary Go secara statis.
2. Stage runtime memakai `scratch`.
3. Image final hanya berisi binary `/cluster-master`.

Tag image default:

```text
cluster-master:latest
```

## Environment variable

| Variable | Keterangan |
|---|---|
| `CM_ADDR` | Alamat listen, default `:8080` |
| `CM_STATE` | Lokasi state, default `data/state.json` |
| `CM_ADMIN_USER` | Username admin awal |
| `CM_ADMIN_PASSWORD` | Password admin awal |
| `CLUSTERMASTER_SECRET_KEY` | Kunci enkripsi kredensial state |
| `CLUSTERMASTER_SSH_HOST_KEY` | Konfigurasi verifikasi host key SSH |

Jangan commit file `.env`. Gunakan `.env.example` sebagai template.

## Konfigurasi command line

```text
-addr          alamat listen HTTP
-state         lokasi file state JSON
-tls-cert      path sertifikat TLS
-tls-key       path private key TLS
-config        file konfigurasi YAML atau JSON
-admin-user    admin awal
-admin-password password admin awal
```

Prioritas konfigurasi:

```text
flag > environment variable > file konfigurasi > default
```

## Halaman aplikasi

| URL | Keterangan |
|---|---|
| `/setup` | Setup administrator pertama |
| `/login` | Login |
| `/` | Dashboard operasional |
| `/clusters` | Daftar cluster |
| `/deploy` | Wizard deployment |
| `/alerts` | Alert dan acknowledgement |
| `/inventory` | Discovery dan inventaris server |
| `/dashboards` | Dashboard custom dan widget layout |
| `/backups` | Target, jadwal, dan riwayat backup |
| `/jobs` | Job dan log operasi |
| `/report/health` | Laporan kesehatan HTML |
| `/report/health.pdf` | Download laporan kesehatan PDF |
| `/users` | User management |
| `/settings` | Pengaturan engine dan tampilan |

## Endpoint penting

```text
GET  /healthz
GET  /readyz
GET  /metrics
GET  /api/events
GET  /api/clusters
POST /api/clusters
GET  /api/clusters/{id}/metrics
GET  /api/alerts
POST /api/alerts/{id}/ack
GET  /api/inventory
POST /api/inventory/discover
GET  /api/export?type=clusters&format=json
GET  /api/export?type=clusters&format=csv
GET  /api/report-schedules
POST /api/report-schedules
GET  /api/dashboards
POST /api/dashboards
PUT  /api/dashboards/{id}
```

Kontrak API lengkap tersedia di [`docs/openapi.yaml`](docs/openapi.yaml).

## Mode eksekusi

### Sandbox

Mode sandbox mensimulasikan deployment, node, metrik, query, failover, dan backup tanpa server database nyata. Gunakan mode ini untuk demo dan pengembangan.

### SSH

Mode SSH membutuhkan:

- Host Linux.
- User SSH dengan akses `sudo NOPASSWD`.
- systemd.
- MySQL atau PostgreSQL sesuai engine yang dipilih.
- Verifikasi host key SSH yang dikonfigurasi.

## Keamanan

- Password user disimpan sebagai hash bcrypt.
- Instalasi baru wajib membuat admin sebelum aplikasi bisa digunakan.
- Kredensial SSH, database, S3, dan SFTP dapat dienkripsi dengan `CLUSTERMASTER_SECRET_KEY`.
- Secret tidak dirender ke HTML dan disamarkan pada respons API.
- Viewer tidak dapat melakukan mutasi.
- Akses cluster dapat dibatasi berdasarkan user, tenant, dan `cluster_ids`.
- Query, deployment, restore, konfigurasi, login, dan perubahan settings masuk audit log.
- Gunakan TLS melalui `-tls-cert` dan `-tls-key` untuk deployment produksi.

## Struktur proyek

```text
main.go                         entrypoint aplikasi
internal/api/                   HTTP pages, JSON API, auth, SSE
internal/auth/                  user, role, session, password
internal/engine/                state, jobs, provisioner, monitoring, scheduler
internal/model/                 model cluster, node, backup, alert, tenant, dashboard
internal/store/                 persistence state JSON atomik
internal/ui/templates/          template HTML
internal/ui/assets/             JavaScript, SVG, CSS hasil build
web/src/app.css                 sumber Tailwind CSS
docs/openapi.yaml               kontrak API
Dockerfile                      multi-stage binary-only image
docker-compose.yml              deployment Compose
.env.example                    template environment
```

## Pengujian

```bash
go test ./...
go vet ./...
make build
```

Test engine menjalankan simulasi deployment sehingga dapat memerlukan waktu lebih lama dibanding test package biasa.

## Dokumen lain

- [`CHANGELOG.md`](CHANGELOG.md) — riwayat perubahan.
- [`TODO.md`](TODO.md) — backlog dan rencana pengembangan.
- [`docs/openapi.yaml`](docs/openapi.yaml) — kontrak API.

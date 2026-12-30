# Changelog

Semua perubahan penting pada proyek ini didokumentasikan di file ini.

Format mengikuti [Keep a Changelog](https://keepachangelog.com/id-ID/1.1.0/),
dan proyek ini mengikuti [Semantic Versioning](https://semver.org/lang/id/).

## [Unreleased]

### Added

- **Autentikasi & otorisasi** — akun pengguna dengan password ter-hash bcrypt dan sesi
  cookie (berlaku 24 jam, diperpanjang saat aktif). Peran `admin` dan `viewer`; viewer
  hanya boleh membaca (mutasi ditolak 403). Halaman `/login` dan `/logout`, endpoint
  `/api/auth/login|logout|me|config`, serta manajemen pengguna `/api/users` (khusus admin).
  Akun admin awal dibuat dengan `-admin-user`/`-admin-password` atau env
  `CM_ADMIN_USER`/`CM_ADMIN_PASSWORD`. Tanpa akun terdaftar, instalasi tetap terbuka agar
  tidak terkunci. Login dan logout tercatat di audit log.
- **Error provisioner lebih informatif** — batas waktu per langkah SSH (60 detik) dan retry
  dengan backoff 1s/2s/4s untuk galat jaringan sementara (connection refused, i/o timeout,
  broken pipe, EOF); galat perintah seperti sudo ditolak atau SQL salah tidak diulang.

- **Monitoring SSH berkala** — `settings.monitor.enabled` + `interval_seconds` (min 10 detik)
  menjalankan polling status node lewat SSH di latar belakang; node ditandai offline setelah
  3 kegagalan berturut-turut agar tidak bereaksi pada gangguan sesaat.
- **Failover primary** — panel Failover pada halaman cluster menampilkan status primary dan
  daftar kandidat promosi berperingkat (skor dari lag, peran, kesegaran). Satu klik
  mempromosikan kandidat; `settings.failover.auto` mengaktifkan promosi otomatis saat primary
  hilang. Endpoint: `GET /api/failover`, `GET /api/clusters/{id}/failover`.
- **Rolling upgrade MySQL** — aksi `upgrade` (dengan `version`) meng-upgrade node satu per satu:
  replika lebih dulu lalu primary terakhir, dengan health check per node sebelum lanjut.
- **Physical backup (xtrabackup)** — opsi `physical` pada permintaan backup memakai xtrabackup
  (mode SSH) dan menghasilkan arsip `.tar.gz`.
- **PITR** — posisi binlog (GTID dan file/posisi) direkam saat backup dibuat; panduan restore
  tersedia di `GET /api/backups/{id}/pitr` dan posisi terkini di `GET /api/clusters/{id}/pitr`.

- **Pembatasan query console** — `settings.query.read_only` menolak pernyataan yang mengubah
  data/skema (INSERT/UPDATE/DELETE/DDL/SET) termasuk di dalam batch; pernyataan read-only
  (SELECT/SHOW/DESCRIBE/EXPLAIN/WITH) tetap diizinkan. `settings.query.timeout_seconds`
  membatasi waktu eksekusi tiap query. Keduanya diatur dari **Settings**.
- **Audit log** — mencatat aksi berdampak (query, ubah/reset konfigurasi, restore, deploy,
  pengaturan) ke `GET /api/audit` dengan filter `action`, `cluster`, `failed`, dan `limit`;
  `DELETE /api/audit` mengosongkannya. Disimpan in-memory maks. 1000 entri; aktor memakai
  alamat klien (X-Forwarded-For dihormati) karena autentikasi belum ada.

- **Konfigurasi lanjutan per cluster** — deploy menerima `base_port` (port MySQL node pertama,
  node berikutnya berurutan), `gr_port` (port group replication), dan `extra_params`
  (variabel MySQL tambahan yang divalidasi terhadap katalog lalu diterapkan ke semua node
  setelah cluster terbentuk).
- **Enkripsi backup GPG** — bila `settings.backup.encrypt` aktif, backup dienkripsi dengan GPG
  simetris AES256 memakai passphrase dari Settings (atau env
  `CLUSTERMASTER_BACKUP_PASSPHRASE`), menghasilkan berkas `.gpg`. Restore mendekripsi otomatis.
  Passphrase tidak pernah dikirim ke browser dan passphrase kosong mempertahankan nilai lama.

- **Retensi backup berbasis umur** — field `retention_days` per jadwal backup menghapus
  catatan backup yang lebih tua dari N hari (0 = nonaktif). Aturan `keep_last` tetap berlaku;
  keduanya dievaluasi bersamaan.
- **Notifikasi webhook eksternal** — event dikirim sebagai POST JSON ke URL webhook yang
  diatur di **Settings**. Format payload `generic`, `slack`, atau `discord`; opsi
  `only_error` membatasi ke event error/peringatan. URL non-http(s) ditolak (400).

- **Topologi interaktif** — kartu node pada diagram topologi SVG kini menjadi tautan ke halaman
  detail node; hover menyorot kartu dan tautan dapat difokuskan lewat keyboard.
- **Templates cluster** — simpan konfigurasi deploy sebagai template dan pakai ulang. CRUD lewat
  `/api/templates`; halaman Deploy menampilkan pemilih template (`?template=<id>`) yang mengisi
  preset tipe & topologi. Template tidak menyimpan kredensial.

- **Restore dari S3/SFTP** — restore tidak lagi terbatas pada local/NFS. Objek diunduh ke
  berkas sementara (ditandatangani AWS SigV4 untuk S3) lalu dipulihkan; berkas sementara
  dihapus setelah selesai. Pesan error baru untuk unduhan yang gagal.
- **HTTPS bawaan** — flag `-tls-cert` dan `-tls-key` (harus diisi bersamaan) menjalankan
  server dengan TLS tanpa reverse proxy.
- **Konfigurasi via file** — flag `-config` membaca berkas YAML atau JSON (`addr`, `state`,
  `tls_cert`, `tls_key`, `secret_key`, `ssh_host_key`). Prioritas: flag > environment > file.
- **Export metrik Prometheus** — endpoint `/metrics` menyajikan `cm_cluster_status`,
  `cm_nodes_online`, `cm_nodes_total`, `cm_cluster_qps`, `cm_cluster_connections`,
  `cm_cluster_cpu`, `cm_node_lag_seconds`, `cm_backup_last_timestamp_seconds`,
  `cm_backups_total`, `cm_jobs_running`, dan `cm_uptime_seconds`.
- **Batch query** — beberapa pernyataan SQL dipisah titik koma dijalankan berurutan pada satu
  node. Pemisahan menghormati string literal dan komentar; bila ada pernyataan gagal,
  pernyataan berikutnya tidak dijalankan dan hasil parsial dikembalikan (HTTP 400 dengan
  `result`). UI menampilkan blok hasil per pernyataan.

- **Hapus node individual** — aksi `remove_node` menghentikan node lalu mengeluarkannya dari
  cluster. Ditolak untuk node primary (harus switchover dulu), node terakhir, dan
  group replication bila akan turun di bawah 3 anggota (kuorum). Tombol tersedia di kartu node
  dengan konfirmasi.
- **Scheduler backup berbasis timezone** — field `timezone` per jadwal (nama IANA, mis.
  `Asia/Jakarta`). Ekspresi cron dievaluasi pada zona tersebut sehingga `0 2 * * *` berarti
  02:00 waktu setempat; kosong berarti mengikuti zona server. Zona tak dikenal ditolak (400).
- **Graceful drain saat shutdown** — `Engine.Drain(30s)` menunggu job yang sedang berjalan
  selesai sebelum context dibatalkan; bila melewati batas waktu, sisa job ditandai terputus
  agar state tidak meninggalkan job berstatus `running`.
- **Pencarian & filter multi-cluster** — halaman Cluster kini punya kata kunci (`?q=` pada
  nama/tipe/topologi/versi), filter status (`healthy`/`degraded`/`failed`/`deploying`), dan
  filter tipe (`replication`/`group_replication`).
- **Log viewer job lebih kaya** — filter level, pencarian teks, penghitung baris terlihat,
  salin ke clipboard, dan unduh log.

- **Enkripsi kredensial di state.json** — paket `internal/secret` mengenkripsi password SSH,
  password root/repl MySQL, access/secret key S3, dan password SFTP memakai AES-256-GCM.
  Kunci diambil dari `CLUSTERMASTER_SECRET_KEY` (base64 32 byte atau frasa yang diturunkan
  lewat SHA-256). Enkripsi bekerja pada salinan sehingga nilai di memori tetap polos; data
  lama yang belum terenkripsi tetap terbaca dan ikut terenkripsi saat disimpan berikutnya.
  File state kini selalu berizin `0600`.
- **Verifikasi host key SSH** — paket `internal/hostkey` menggantikan
  `InsecureIgnoreHostKey` pada provisioner SSH dan upload SFTP. Mode dipilih lewat
  `CLUSTERMASTER_SSH_HOST_KEY`: `known_hosts=<path>`, `fingerprint=SHA256:<hash>`, atau
  `insecure`. Tanpa setelan, `~/.ssh/known_hosts` dipakai bila ada.
- **Health endpoint** — `GET /healthz` (liveness, menyertakan uptime) dan `GET /readyz`
  (readiness, melaporkan jumlah cluster; membalas `503` bila engine/state belum siap).
- **Halaman koneksi cluster** — tab **Connection** pada detail cluster menampilkan endpoint
  primary, tabel semua endpoint (node, peran, alamat, status), dan perintah siap pakai
  (`mysql`, DSN, user replikasi, `mysqladmin ping`) dengan tombol salin ke clipboard.
- **Riwayat query console** — 50 query terakhir disimpan in-memory (sukses maupun gagal),
  ditampilkan di tab Query, klik untuk mengisi ulang kotak statement, dan tersedia lewat
  `GET/DELETE /api/query-history`.
- **Pencarian & pagination** pada daftar job dan backup — parameter `?q=` (kata kunci pada
  judul/aksi/status/cluster/nama file) dan `?page=` (15 baris per halaman), lengkap dengan
  form pencarian dan navigasi halaman.
- **Pipeline CI & cakupan tes** — `.github/workflows/ci.yml` menjalankan `gofmt`, `go vet`,
  build, tes, dan cek CSS; target Makefile baru `cover` dan `cover-html`.
- **Kontrak API (OpenAPI 3.0)** — `docs/openapi.yaml` mendokumentasikan seluruh endpoint
  beserta skema request/response.
- **Mode watch untuk pengembangan** — `make dev` (Tailwind watch + Go/template watch) atau
  `make watch`, serta `go run ./tools/devwatch`. Watcher di `tools/devwatch/` memakai pustaka
  standar (polling mtime, tanpa `air`/`entr`) dan otomatis build ulang + restart server saat
  berkas `*.go`, `*.html`, `*.css`, `*.js`, atau `*.svg` berubah. Build yang gagal tidak
  mematikan server lama; `Ctrl+C` menghentikan server anak dan melepas port tanpa proses
  tertinggal. Biner watcher dibangun sekali lalu dipakai ulang (bukan `go run`) agar sinyal
  `Ctrl+C` benar-benar sampai ke watcher, dan dilengkapi tes untuk logika pemindaian berkas.
- **Multi-bahasa (English / Bahasa Indonesia)** — antarmuka tersedia dalam dua bahasa dengan
  **Inggris sebagai bawaan**. Pilihan ada di **Settings → Language** dan disimpan ke
  `settings.language` (`en` / `id`); nilai lain ditolak dengan HTTP 400. Yang diterjemahkan
  mencakup navigasi, judul halaman, tabel, formulir, tombol, badge status, pesan kosong,
  deskripsi variabel konfigurasi MySQL, pesan error/log/event dari engine, teks waktu relatif,
  cron ramah-baca, serta string JavaScript lewat `window.CM_I18N`. Istilah teknis (primary,
  replica, GTID, binlog, InnoDB, S3, SFTP) dipertahankan.
- **Logo & favicon SVG baru** — `internal/ui/assets/logo.svg` (kartu gradien cyan dengan enam
  node satelit mengelilingi hub primary berisi silinder MySQL) dipakai di sidebar (36 px) dan
  hero dashboard (72 px); `internal/ui/assets/favicon.svg` adalah versi sederhana (tiga node)
  agar tetap terbaca pada 16-32 px. Disajikan sebagai aset `/static/logo.svg` dan
  `/static/favicon.svg` dengan tipe `image/svg+xml`.
- **Tema tampilan (dark/light/system)** — pengaturan di **Settings → Tampilan** dengan tiga
  pilihan: **Ikuti sistem** (default, mengikuti `prefers-color-scheme`), **Gelap**, dan
  **Terang**.
  - Tema diterapkan sebelum halaman di-paint (inline script di `<head>`) sehingga tidak ada
    kedipan warna; atribut `data-theme`/`data-theme-pref` ditulis server.
  - Mode "ikuti sistem" bereaksi langsung saat OS beralih gelap/terang tanpa reload.
  - Pemilihan tema berlaku seketika dan tersimpan otomatis lewat `PUT /api/settings`.
  - Seluruh palet UI dipetakan ulang per tema via CSS variable di `web/src/app.css`,
    termasuk diagram topologi SVG (`--cm-topo-*`) agar tetap terbaca di latar terang.
  - Field `theme` (`system`|`dark`|`light`) pada `settings`, divalidasi & dinormalkan server.
- **Halaman detail cluster bertab**: Ringkasan, Node & MySQL, Query console, Backup.
- **Daftar node MySQL** (`?tab=nodes`) — role primary/secondary/member, status, IO/SQL thread,
  lag, sumber replikasi, member state, ukuran data, jumlah database/tabel, metrik per node,
  serta aksi start/stop/restart/promote per kartu.
- **Inspeksi runtime node** — `GET /api/clusters/{id}/nodes` dan
  `GET /api/clusters/{id}/nodes/{nodeID}`; data diambil paralel dan toleran kegagalan.
- **Konfigurasi MySQL per node** — katalog 24 variabel (replication, binlog, InnoDB, connection,
  security, performance) dengan tipe, batas nilai, opsi enum, status dinamis/restart, dan flag
  "dikelola". Editor di `/clusters/{id}/nodes/{nodeID}` dengan filter kategori, indikator
  perubahan, serta simpan/reset. Override disimpan per node.
- **Switchover primary** — `POST /api/clusters/{id}/switchover`; replication mengubah primary
  lama menjadi replica, group replication single-primary memakai `set_as_primary`.
- **Query console** — `POST /api/clusters/{id}/query` dengan pilihan node (default primary),
  hasil tabel, durasi, affected rows, pintasan `Ctrl+Enter`, dan tombol query cepat.
  Mode sandbox memakai mini SQL engine dengan database simulasi `app` & `analytics`.
- **Backup & restore**:
  - Target penyimpanan: **local**, **NAS/NFS**, **S3** (Signature V4, endpoint kustom untuk
    MinIO/Wasabi), dan **SFTP**.
  - Dump `mysqldump` + kompresi **gzip** sungguhan; nama file `{cluster}-{node}-{timestamp}.sql.gz`.
  - `POST /api/clusters/{id}/backups` (manual) dan `POST /api/backups/{id}/restore`.
  - CRUD target: `GET/POST /api/backup-targets`, `GET/PUT/DELETE /api/backup-targets/{id}`;
    secret disamarkan pada respons.
- **Jadwal backup (cron)** — CRUD `GET/POST /api/clusters/{id}/schedules`,
  `PUT/DELETE /api/schedules/{id}`, `POST /api/schedules/{id}/run`. Scheduler latar memeriksa
  tiap 30 detik, mendukung `keep_last` (pemangkasan riwayat) dan deskripsi cron bahasa Indonesia.
- **Halaman baru**: `/backups` (target, jadwal lintas cluster, riwayat) dan
  `/clusters/{id}/backup`.
- **Event SSE baru**: `backup` dan `backup-target`.
- **Tes**: 17 tes engine (detail cluster, konfigurasi, query, switchover, backup, restore,
  cron, scheduler, gzip) dan 5 tes API untuk endpoint baru.

### Changed

- Halaman detail cluster kini memakai tab; data node diambil dari inspeksi live.
- Validasi konfigurasi dijalankan sebelum cek "operasi berjalan", sehingga kesalahan input
  selalu menghasilkan `400` (bukan `409`).
- Semua warna antarmuka dan diagram topologi dipindahkan ke token CSS variable agar tema
  gelap/terang konsisten; `.card`/`.card-hover` memakai variabel shadow per tema.
- `.gitignore` tetap menyimpan `data/state.json` di luar repositori.

### Fixed

- **Kredensial bocor ke browser** — halaman Settings merender password SSH ke dalam HTML
  (`value="…"`), dan beberapa endpoint mengembalikan rahasia dalam bentuk polos:
  `GET /api/settings`, `PUT /api/settings`, `GET /api/backup-targets`, serta
  `GET /api/clusters` / `GET /api/clusters/{id}` / respons deploy (password replikasi, root,
  dan SSH). Kini semua rahasia disamarkan, halaman Settings hanya menampilkan penanda
  "tersimpan", dan password kosong pada form berarti mempertahankan yang sudah ada.
- **Deadlock saat deploy** — `Engine.Lang()` membaca bahasa lewat `Settings()` yang mengambil
  `e.mu`, padahal beberapa pemanggil (mis. `Deploy`, `Action`) sudah memegang lock tersebut.
  Bahasa kini di-cache pada `atomic.Value` dan diperbarui di `New()` serta `UpdateSettings()`,
  sehingga tidak ada lagi lock bersarang.
- **Status HTTP salah setelah pesan diterjemahkan** — lapisan API menentukan `404` / `409`
  dengan mencocokkan substring pesan berbahasa Indonesia, sehingga runtuh menjadi `400` ketika
  pesan berganti bahasa. Kini dipakai klasifikasi error terstruktur (`i18n.Kind`) lewat
  `errorStatus(err)`.
- **Katalog JS tidak pernah terkompilasi** — file `internal/i18n/catalog_js.go` dianggap berkas
  khusus `GOOS=js` oleh Go, sehingga seluruh kunci `js.*` (203 kunci) hilang tanpa error build;
  di-rename menjadi `catalog_client.go`.
- **Sisa teks Indonesia pada mode Inggris** — deskripsi 24 variabel konfigurasi MySQL, label
  navigasi/judul halaman Indonesia yang masih berbahasa Inggris, serta deskripsi opsi bahasa
  pada katalog Inggris sudah diperbaiki. Dijaga oleh tes `TestEnglishCatalogHasNoIndonesian`
  dan `TestIndonesianCatalogIsTranslated`.
- `LIMIT` pada query sandbox kini benar-benar membatasi hasil (sebelumnya diabaikan) dan
  `truncated` hanya bernilai benar bila masih ada baris tersisa.
- Nama file backup `.gz` kini benar-benar terkompresi gzip dan ukuran yang dicatat sesuai file.
- `NodeSummary` pada API node memakai field JSON snake_case (sebelumnya KapitalCase).
- Template kartu node tidak lagi gagal render karena field `IsMember` yang belum ada.

## [0.1.0] — 2026-12-28

Rilis pertama: control plane MySQL cluster dengan dashboard web.

### Added

- **Manajemen cluster MySQL**:
  - Deploy cluster **Replication** dengan topologi `async` atau `semi_sync`.
  - Deploy cluster **Group Replication** dengan topologi `single-primary` atau `multi-primary`.
  - Validasi input: nama cluster/node, tipe, topologi, versi MySQL (8.0 / 8.4 / 9.x),
    duplikasi nama/host, batas 1–9 node, kebutuhan minimal 3 node untuk Group Replication
    pada mode SSH.
  - Dukungan versi MySQL 8.0, 8.4, dan 9.x.
- **Dashboard web (Tailwind CSS v4, tema gelap)**:
  - Halaman Dashboard: statistik global, kartu cluster dengan sparkline, timeline aktivitas.
  - Halaman Clusters: daftar cluster lengkap dengan status, node, QPS, koneksi, lag.
  - Halaman Detail cluster: generator **topologi SVG** interaktif (star untuk replication,
    mesh untuk group replication), kartu node dengan role/status/metrik, grafik metrik live,
    daftar operasi terakhir, dan event cluster.
  - Halaman Deploy: wizard 3 langkah dengan pilihan tipe, topologi dinamis, baris node
    dinamis, serta panel kredensial SSH yang muncul sesuai mode.
  - Halaman Jobs & Log: daftar job dengan progress bar dan viewer log streaming.
  - Halaman Settings: mode engine default, versi MySQL default, kredensial SSH default.
  - Layout responsif (sidebar di desktop, menu dropdown di mobile).
- **Operasi cluster & node**:
  - `start`, `stop`, `restart`, `promote` (switchover), `rescan` (health check),
    `add_node`, dan `destroy`.
  - Job runner asinkron dengan progres dan log, satu operasi berjalan per cluster (409 bila sibuk).
- **Provisioner ganda**:
  - **Sandbox** — simulasi penuh operasi MySQL beserta metrik acak tiap 5 detik.
  - **SSH** — provisioning nyata via SSH: instal MySQL bila belum ada (apt/dnf/yum),
    tulis konfigurasi GTID/row-based replication, bootstrap/join Group Replication,
    setup replikasi, promote, dan rescan status.
- **Monitoring**:
  - Metrik agregat per cluster (QPS, koneksi, CPU, lag) dengan riwayat 90 titik.
  - Status per node: IO/SQL thread, lag, member state, GTID, CPU/mem/koneksi/QPS/uptime.
- **Real-time**: Server-Sent Events (`/api/events`) dengan event bernama `job`, `log`,
  `metrics`, `event`, dan `cluster`, lengkap dengan heartbeat untuk koneksi idle.
- **Persistensi state** ke `data/state.json` secara atomik, termasuk generasi ID acak aman
  dan UUID untuk `group_replication_group_name`.
- **HTTP API JSON**: daftar/buat/detail cluster, aksi cluster, daftar/detail job, settings.
- **CLI**: flag `-addr` dan `-state` (dengan dukungan env `CM_ADDR` / `CM_STATE`),
  graceful shutdown, dan request logging.
- **Tooling**: `Makefile` (build, run, css, css-watch, test, test-short, vet, fmt, tidy, clean),
  `.gitignore`, dan dokumentasi `README.md`.
- **Tes**: tes engine (deploy, validasi, failover, promote, quorum, add node, destroy,
  aksi bersamaan) dan tes API (halaman, aset, deploy, detail, validasi, aksi, settings, SSE).

### Fixed

- Status cluster tidak lagi tertahan di `deploying` setelah deployment selesai.
- `promote` pada Replication kini memperbarui role node (primary lama menjadi replica),
  bukan hanya `primary_node_id`.
- Aksi `stop` pada primary Replication kini dianggap sukses dengan peringatan di event;
  cluster menjadi `degraded` tanpa primary sampai node lain di-promote.
- SSE kini mengirim nama event (`event: <tipe>`) sehingga update live di UI berfungsi.
- Atribut `pattern` HTML pada input nama cluster yang tidak valid di Chromium dihapus;
  validasi tetap dijalankan di engine.
- Nama node minimal 2 karakter (sebelumnya 3), selaras dengan default nama otomatis.
- Judul job aksi tidak lagi menggandakan kata "node".
- `go.mod` diselaraskan ke Go 1.26 (versi minimum yang didukung dependensi `x/crypto`).

### Security

- Password SSH, password replikasi, dan root password disimpan apa adanya di file state;
  hanya disarankan untuk jaringan tepercaya (lihat `TODO.md`).
- Verifikasi host key SSH dinonaktifkan untuk kebutuhan lab/internal.

### Known limitations

- Belum ada autentikasi/otorisasi dan belum ada dukungan HTTPS bawaan.
- Belum ada dukungan backup/restore, upgrade rolling, atau konfigurasi ulang node.
- Monitoring belum menghubungi MySQL secara langsung; hanya sandbox yang mengisi metrik
  secara otomatis, mode SSH memakai `rescan` on-demand.

[Unreleased]: https://github.com/clustermaster/clustermaster/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/clustermaster/clustermaster/releases/tag/v0.1.0

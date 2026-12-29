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

- [ ] **Autentikasi & otorisasi** — belum dikerjakan (perlu desain sesi & peran).
- [x] **Enkripsi kredensial** di `data/state.json` (AES-256-GCM dengan kunci dari
      `CLUSTERMASTER_SECRET_KEY`) — mencakup password SSH, root MySQL, **access/secret key S3**,
      dan kredensial SFTP. Data lama yang belum terenkripsi tetap terbaca.
- [x] **Verifikasi host key SSH** — `known_hosts` atau fingerprint per host lewat
      `CLUSTERMASTER_SSH_HOST_KEY`; `InsecureIgnoreHostKey` sudah tidak dipakai lagi.
- [ ] **Audit log** — belum dikerjakan (bergantung pada autentikasi untuk identitas pengguna).
- [~] **Pembatasan query console** — konfirmasi untuk pernyataan destruktif sudah ada di UI,
      namun opsi read-only dan batas waktu eksekusi belum diimplementasikan di engine.
- [~] **Penanganan error provisioner yang lebih informatif** — sebagian pesan sudah menyertakan
      stderr; timeout per langkah dan retry masih belum.

## P1 — Fitur control plane inti

- [ ] **Monitoring SSH nyata** — belum dikerjakan (perlu siklus polling background via SSH).
- [ ] **Failover otomatis** untuk Group Replication (deteksi kegagalan member & promote).
- [ ] **Failover semi-otomatis** Replication — deteksi primary mati, rekomendasi node kandidat,
      satu klik promote.
- [ ] **Upgrade versi MySQL** — rolling upgrade node demi node dengan health check.
- [ ] **`xtrabackup` / physical backup** — untuk dataset besar (saat ini `mysqldump` logis).
- [x] **Restore dari S3/SFTP** — objek diunduh ke file sementara lalu dipulihkan; file
      sementara dihapus setelah restore selesai.
- [~] **Enkripsi backup & retensi berbasis umur** — retensi berbasis umur selesai
      (`retention_days` per jadwal). Enkripsi GPG/age belum diimplementasikan.
- [ ] **PITR (point-in-time recovery)** — simpan binlog bersama backup.
- [ ] **Konfigurasi lanjutan per cluster** — parameter MySQL tambahan, port dasar, port GR.
- [x] **Hapus node individual** — aksi `remove_node` dengan penjagaan (bukan primary,
      bukan node terakhir, group replication tidak turun di bawah kuorum 3 node).

## P2 — Pengalaman pengguna & observabilitas

- [x] **Log viewer lebih kaya** — filter level, pencarian teks, penghitung baris, salin ke
      clipboard, dan unduh log (JSON) di halaman job.
- [~] **Notifikasi eksternal** — webhook selesai (format generic/Slack/Discord, filter
      `only_error`, diisi lewat Settings); email/lainnya belum.
- [ ] **Grafik metrik historis lebih panjang** — retensi lebih dari 90 titik, agregasi downsampling.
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
- [ ] **Database proxy / read-write splitting** (mis. integrasi ProxySQL) sebagai komponen cluster.
- [x] **Templates cluster** — CRUD template lewat `/api/templates`; halaman Deploy punya
      pemilih template yang mengisi preset formulir (`?template=<id>`).
- [ ] **Kirim event ke SIEM/log eksternal**.

---

## Catatan pekerjaan segera berikutnya

1. Autentikasi minimal + enkripsi kredensial (P0) sebelum dipakai di luar lab — termasuk
   secret S3/SFTP yang kini tersimpan.
2. Batasi query console (read-only default) dan audit log untuk mencegah perubahan tak sengaja.
3. Monitoring SSH berkala agar mode nyata punya metrik live seperti sandbox (P1).
4. Restore dari S3/SFTP + retensi berbasis umur untuk melengkapi siklus backup (P1).
5. Tes provisioner SSH, upload S3/SFTP, dan CI (P4) agar perubahan berikutnya aman.

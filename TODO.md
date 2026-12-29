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
- [ ] **Restore dari S3/SFTP** — unduh objek lalu pulihkan; saat ini restore hanya local/NFS.
- [ ] **Enkripsi backup & retensi berbasis umur** — GPG/age, hapus otomatis setelah N hari.
- [ ] **PITR (point-in-time recovery)** — simpan binlog bersama backup.
- [ ] **Konfigurasi lanjutan per cluster** — parameter MySQL tambahan, port dasar, port GR.
- [ ] **Hapus node individual** (saat ini hanya tambah node dan hapus cluster).

## P2 — Pengalaman pengguna & observabilitas

- [ ] **Log viewer lebih kaya** — filter level, pencarian, copy, unduh log job.
- [ ] **Notifikasi eksternal** — webhook (Slack/Discord), email, atau alert saat cluster
      degraded/offline/failover serta saat backup gagal.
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

- [ ] **Export metrik Prometheus** (`/metrics`) untuk QPS, koneksi, lag, status cluster,
      serta status backup terakhir.
- [ ] **Integrasi Docker** — mode provisioning ke container MySQL (bisa jadi mode ketiga).
- [x] **Health endpoint** (`/healthz`, `/readyz`) untuk load balancer / orkestrator.
- [ ] **HTTPS bawaan** (mis. `-tls-cert`, `-tls-key`) atau contoh reverse proxy Nginx.
- [ ] **Konfigurasi via file** (YAML/TOML) selain flag & env.
- [ ] **Graceful drain** job berjalan saat shutdown (saat ini job ditandai terputus).
- [ ] **Scheduler berbasis timezone** — dukungan zona waktu per jadwal (saat ini memakai zona
      waktu server).

## P4 — Kualitas kode & pengujian

- [ ] **Tes provisioner SSH** menggunakan SSH server tiruan / `golang.org/x/crypto/ssh` test server.
- [ ] **Tes upload S3 & SFTP** dengan server tiruan (MinIO / in-process SFTP).
- [ ] **Tes UI/e2e** di CI (Playwright) untuk alur deploy, aksi, query, dan backup.
- [x] **Coverage report** di Makefile (`make cover`, `make cover-html`).
- [x] **Pipeline CI** — `.github/workflows/ci.yml`: `gofmt`, `go vet`, tes, coverage, build CSS.
- [x] **Dokumentasi kontrak API** — `docs/openapi.yaml` (OpenAPI 3.0). Contoh koleksi request belum ada.
- [ ] **Batch query** — dukungan beberapa pernyataan sekaligus di query console.

## P5 — Fitur lanjutan (nice to have)

- [ ] **Topologi visual lebih interaktif** — klik node untuk detail/aksi langsung dari SVG.
- [ ] **Mode multi-cluster dashboard** — filter, pencarian, pengelompokan tag.
- [ ] **Database proxy / read-write splitting** (mis. integrasi ProxySQL) sebagai komponen cluster.
- [ ] **Templates cluster** — simpan konfigurasi cluster sebagai template deploy cepat.
- [ ] **Kirim event ke SIEM/log eksternal**.

---

## Catatan pekerjaan segera berikutnya

1. Autentikasi minimal + enkripsi kredensial (P0) sebelum dipakai di luar lab — termasuk
   secret S3/SFTP yang kini tersimpan.
2. Batasi query console (read-only default) dan audit log untuk mencegah perubahan tak sengaja.
3. Monitoring SSH berkala agar mode nyata punya metrik live seperti sandbox (P1).
4. Restore dari S3/SFTP + retensi berbasis umur untuk melengkapi siklus backup (P1).
5. Tes provisioner SSH, upload S3/SFTP, dan CI (P4) agar perubahan berikutnya aman.

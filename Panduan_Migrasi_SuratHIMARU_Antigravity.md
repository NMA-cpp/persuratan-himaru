# Panduan Migrasi SuratHIMARU: SQLite ke Supabase PostgreSQL dan Storage

## Tujuan dokumen

Dokumen ini menjadi instruksi kerja untuk Antigravity IDE/AI Agent dalam
mengadaptasi project SuratHIMARU dari SQLite lokal ke Supabase
PostgreSQL dan Supabase Storage, lalu menyiapkannya untuk deployment di
Render.

**Kerjakan bertahap, aman, dan terukur.** Jangan melakukan rewrite
aplikasi dari nol. Pertahankan struktur, tampilan, alur kerja, hak
akses, dan fitur yang sudah ada.

## 1. Kondisi project dan keputusan yang sudah dibuat

-   Project: SuratHIMARU, aplikasi Go menggunakan `net/http`, HTML Go
    templates, dan `database/sql`.
-   Project lokal memakai SQLite melalui `modernc.org/sqlite`.
-   Driver PostgreSQL sudah mulai ditambahkan menggunakan
    `github.com/jackc/pgx/v5/stdlib`.
-   File utama: `main.go`, `db.go`, `auth.go`, `handlers.go`, `docx.go`,
    `main_test.go`.
-   Modul Go saat audit: `module himaru`, `go 1.26.0`.
-   Project harus tetap mendukung dua mode:
    -   Lokal: SQLite jika `DATABASE_URL` tidak diatur.
    -   Deployment: PostgreSQL jika `DATABASE_URL` tersedia.
-   Project Supabase `surat-himaru-demo` sudah dibuat pada paket Free.
-   Schema `public` sudah berisi tujuh tabel: `surat`, `pengguna`,
    `sesi`, `template`, `log`, `riwayat_surat`, `nomor`.
-   Bucket Storage `surat-himaru` sudah dibuat dan toggle **Public
    bucket OFF** (private).
-   Pengguna ingin database demo dimulai kosong. Jangan mengimpor data
    produksi/lokal secara otomatis.
-   Connection string Session Pooler Supabase port `5432` sudah
    ditemukan. Nilai rahasia tidak boleh ditulis ke source code,
    dokumen, log, atau Git.
-   Pengguna masih belajar Go. Berikan instruksi singkat, jelaskan
    perubahan penting, dan jangan meminta pengguna menyalin banyak
    perubahan manual jika agent dapat mengerjakannya dengan aman.

## 2. Aturan keselamatan wajib

1.  **Jangan pernah meminta, menampilkan, mencetak, atau menyimpan
    password database, `DATABASE_URL` lengkap, Supabase Secret/Service
    Role Key, atau token rahasia di chat, source code, log, screenshot,
    maupun Git.**
2.  Ambil rahasia hanya dari environment variable. Jangan membuat file
    `.env` berisi rahasia kecuali memang diabaikan Git dan pengguna
    secara eksplisit memilihnya. Utamakan Environment Variables pada
    Render.
3.  Jangan mengubah atau menghapus database SQLite asli. Jangan
    menghapus `persuratan.db`, folder upload, atau file DOCX/PDF.
4.  Jangan menjalankan operasi destruktif seperti `DROP TABLE`,
    `TRUNCATE`, reset project Supabase, atau menghapus bucket/object.
5.  Tabel PostgreSQL sudah dibuat di Supabase. Periksa struktur aktual
    melalui `information_schema` sebelum membuat/mengubah tabel. Jangan
    mengasumsikan SQL awal yang dijalankan pengguna identik sempurna
    dengan rancangan.
6.  Jangan membuat bucket baru; gunakan bucket `surat-himaru` yang sudah
    ada dan tetap private.
7.  Jangan menaruh Supabase Secret/Service Role Key di browser, HTML,
    JavaScript, atau file statis. Hanya backend Go yang boleh
    menggunakannya.
8.  Setiap perubahan harus kecil dan memiliki alasan. Jangan mengubah UI
    atau fitur yang tidak terkait migrasi.
9.  Jangan mengklaim migrasi berhasil sebelum pengujian koneksi dan
    operasi CRUD nyata berhasil.
10. Jika menemukan ketidaksesuaian skema atau ketidakpastian, hentikan
    tahap terkait, jelaskan temuannya, dan minta persetujuan sebelum
    melakukan perubahan berisiko.

## 3. Hasil audit awal yang perlu diverifikasi ulang

### 3.1 Tabel dan kolom SQLite

Database `persuratan.db` di arsip project memperlihatkan tabel berikut.

**`surat`** - `id` - `arah` - `nomor` - `perihal` - `pihak` - `jenis` -
`kegiatan` - `status` - `isi` - `berkas` - `catatan` - `disposisi` -
`ttd` - `ttd_oleh` - `ttd_waktu` - `dibuat` - `diubah` - `balasan` -
`birokrasi` - `deleted` - `dibuat_oleh_id` - `dibuat_oleh_nama` -
`balasan_status` - `berkas_preview` - `berkas_sebelumnya` -
`template_kode` - `template_versi` - `alamat_tujuan` -
`tanggal_kegiatan` - `tempat_kegiatan` - `nama_penandatangan` -
`jabatan_penandatangan`

**`pengguna`** - `id`, `nama`, `peran`, `username`, `password_hash`,
`aktif`, `dibuat`

**`sesi`** - `id`, `token_hash`, `pengguna_id`, `csrf_token`, `dibuat`,
`kedaluwarsa`, `dicabut`

**`template`** - `kode`, `nama`, `isi`

**`log`** - `id`, `waktu`, `peran`, `aksi`

**`riwayat_surat`** - `id`, `surat_id`, `status_lama`, `status_baru`,
`pengguna_id`, `pengguna_nama`, `pengguna_peran`, `waktu`, `catatan`

**`nomor`** - `id`, `terakhir`

SQLite menggunakan `INTEGER` untuk beberapa flag 0/1: `surat.balasan`,
`surat.birokrasi`, `surat.deleted`, `pengguna.aktif`, `sesi.dicabut`.
Kode Go saat ini memiliki scan/konversi yang mengharapkan angka. Untuk
migrasi awal, pertahankan sebagai `INTEGER` di PostgreSQL kecuali ada
alasan kuat dan seluruh pemetaan Go diubah serta diuji.

### 3.2 Indeks dan relasi

Indeks yang terlihat di SQLite: - Unique partial index `ux_nomor` pada
`surat(nomor)` dengan kondisi `nomor <> ''`. - Unique partial index
`ux_pengguna_username` pada `pengguna(username)` dengan kondisi
`username <> ''`. - `sesi.pengguna_id` memiliki foreign key ke
`pengguna(id)`. - SQLite lama tidak menunjukkan foreign key pada
`riwayat_surat.surat_id`; jangan menambahkan constraint baru tanpa
menilai dampak pada perilaku arsip/penghapusan dan data. -
`template.kode` adalah primary key. - `sesi.token_hash` unique.

Verifikasi indeks, default, primary key, dan foreign key PostgreSQL yang
benar-benar ada. Jangan hanya mengandalkan daftar nama tabel di
dashboard.

## 4. Tahap kerja wajib

Jalankan satu tahap pada satu waktu. Setelah setiap tahap: format kode,
jalankan tes relevan, tampilkan ringkasan perubahan, dan tunggu
persetujuan sebelum melanjutkan ke tahap yang berisiko.

### Tahap A --- Audit sebelum mengedit

1.  Periksa branch Git dan status working tree.
2.  Pastikan project yang sedang dibuka adalah salinan kerja
    `persuratan-himaru-postgres`, bukan folder SQLite asli.
3.  Periksa `go.mod`, `go.sum`, semua file `.go`, `persuratan.db`,
    `.gitignore`, dan konfigurasi file upload.
4.  Cari seluruh pemanggilan `migrate(`. `migrate(db)` dipakai oleh
    `main.go` melalui `openAndMigrate()` dan dipanggil langsung oleh
    beberapa test. Jangan menghapus atau mengubah kontrak fungsi migrasi
    SQLite yang diperlukan test.
5.  Inventaris seluruh query SQL di `db.go`, `auth.go`, `handlers.go`,
    termasuk query multiline, transaksi, `LastInsertId`, `RowsAffected`,
    backup, dan semua placeholder `?`.
6.  Inventaris seluruh operasi file lokal: upload, baca/serve, replace,
    delete, DOCX, PDF, backup.
7.  Laporkan temuan dan rencana file yang akan disentuh. Jangan mengedit
    sebelum audit selesai.

### Tahap B --- Abstraksi koneksi database

Target: - `DATABASE_URL` tersedia → gunakan driver `pgx` (nama driver
`pgx`) dan PostgreSQL. - `DATABASE_URL` kosong → gunakan SQLite seperti
sekarang (`HIMARU_DB` atau `persuratan.db`). - Pertahankan `DB *sql.DB`
jika tidak ada alasan arsitektural kuat untuk mengubah semua
pemanggilan. - Batasi koneksi PostgreSQL secara wajar untuk Supabase
Free/Session Pooler. - Jangan menambahkan query atau kredensial rahasia
ke log. - Pastikan error koneksi menyebut konteks umum tanpa mencetak
URL/password.

Penting: - Import blank `github.com/jackc/pgx/v5/stdlib` sudah
ditambahkan oleh pengguna pada `db.go`. - SQLite tetap diimpor dan harus
tetap berfungsi. - Periksa `go.mod` apakah `pgx/v5` menjadi direct
dependency setelah import digunakan; jalankan `go mod tidy`.

### Tahap C --- Migrasi skema PostgreSQL

1.  Pertahankan fungsi `migrate(db)` untuk SQLite dan test lama.
2.  Buat fungsi terpisah `migratePostgres(db)` untuk PostgreSQL.
3.  Buat dispatcher berdasarkan dialect/driver yang eksplisit; hindari
    mendeteksi database dari string query atau error.
4.  PostgreSQL migration harus aman dijalankan berulang kali
    (idempotent) menggunakan `CREATE TABLE IF NOT EXISTS`,
    `CREATE INDEX IF NOT EXISTS`, dan pemeriksaan
    katalog/`ADD COLUMN IF NOT EXISTS` sesuai kebutuhan.
5.  Skema PostgreSQL harus sesuai dengan seluruh kolom yang dipakai kode
    saat ini, bukan hanya kolom dari versi awal.
6.  Untuk ID auto-increment gunakan identity
    (`GENERATED BY DEFAULT AS IDENTITY`) atau mekanisme PostgreSQL
    setara.
7.  Pertahankan partial unique indexes untuk nomor surat dan username.
8.  Pastikan foreign key `sesi.pengguna_id` sesuai dengan SQLite.
9.  Seed data template harus idempotent. Jangan menimpa template yang
    telah diedit pengguna tanpa kebijakan eksplisit.
10. Seed akun awal harus mengikuti mekanisme setup awal yang sudah ada;
    jangan membuat akun/password default baru.
11. Jangan melakukan migrasi data SQLite ke PostgreSQL. Database demo
    dimulai kosong.
12. Setelah migrasi, verifikasi jumlah dan definisi tujuh tabel serta
    indeks di schema `public`.

Tabel yang harus ditangani: `surat`, `pengguna`, `sesi`, `template`,
`log`, `riwayat_surat`, `nomor`.

Periksa apakah SQL yang sebelumnya dijalankan pengguna telah membuat
seluruh kolom dan constraint. Bila ada mismatch, buat migration tambahan
non-destruktif dan jelaskan sebelum dijalankan.

### Tahap D --- Portabilitas query SQL

Audit semua query di seluruh aplikasi. SQLite memakai placeholder `?`,
sedangkan PostgreSQL memakai `$1`, `$2`, dst. Jangan mengganti sebagian
query saja.

Pilih strategi yang aman dan konsisten: - helper rebind placeholder yang
benar-benar memahami string literal/quoted SQL; atau - helper query
per-dialect; atau - pendekatan lain yang teruji.

Jangan melakukan `strings.ReplaceAll(query, "?", "$1")` secara naif
karena dapat salah pada query yang memiliki tanda tanya literal atau
banyak parameter.

Pastikan: - semua `Exec`, `Query`, `QueryRow`, transaksi, dan query
multiline kompatibel; - jumlah placeholder sesuai argumen; - urutan
parameter tidak berubah; - query `ON CONFLICT` valid untuk PostgreSQL; -
tidak ada sintaks SQLite tersisa di jalur PostgreSQL
(`INSERT OR IGNORE`, `PRAGMA`, `VACUUM INTO`, `AUTOINCREMENT`); -
`RowsAffected()` tetap digunakan dengan benar; - penanganan ID hasil
insert kompatibel. PostgreSQL umumnya perlu `RETURNING id`; jangan
mengandalkan `LastInsertId()` dari pgx.

Fungsi `simpanSurat`/insert surat dan pembuatan pengguna harus ditinjau
khusus untuk pengambilan ID hasil insert.

### Tahap E --- Transaksi dan penomoran surat

-   Audit fungsi persetujuan/penomoran surat yang memperbarui
    `nomor.terakhir` dalam transaksi.
-   Pastikan operasi atomic dan aman terhadap dua permintaan bersamaan.
-   Pertahankan format nomor surat dan perilaku status.
-   Gunakan transaksi PostgreSQL yang sesuai; pertimbangkan
    `UPDATE ... RETURNING terakhir` atau row lock jika tepat.
-   Jangan mengubah aturan bisnis penomoran tanpa persetujuan.

### Tahap F --- Operasi backup

-   `backupDB()` saat ini memakai `VACUUM INTO`, khusus SQLite.
-   Jangan jalankan SQL tersebut di PostgreSQL.
-   Evaluasi route `/backup` yang sekarang membuat backup SQLite.
-   Untuk PostgreSQL, jangan membuat backup palsu atau mengembalikan
    file kosong. Jika backup database PostgreSQL tidak akan didukung di
    demo, tampilkan pesan yang jelas dan aman atau nonaktifkan fitur
    tersebut khusus mode PostgreSQL dengan penjelasan UI.
-   Jangan menghapus fitur backup SQLite.

### Tahap G --- Supabase Storage

Kondisi: - Bucket `surat-himaru` sudah ada. - Bucket private; jangan
mengubahnya menjadi public. - Policy Storage saat ini belum dibuat. -
Bucket harus digunakan untuk berkas lampiran, DOCX, PDF preview, dan
versi dokumen sebelumnya yang memang disimpan oleh aplikasi.

Implementasi: 1. Inventaris `uploadDir()`, proses upload, pembacaan file
`/berkas/`, penggantian lampiran, penghapusan, DOCX/PDF generation, dan
cleanup. 2. Buat interface/storage adapter agar SQLite lokal tetap dapat
memakai filesystem dan deployment PostgreSQL dapat memakai Supabase
Storage. 3. Gunakan Supabase Storage REST API dari backend Go atau
library resmi yang kompatibel. Jangan menambahkan SDK tidak terawat
tanpa evaluasi. 4. Ambil `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`,
dan bucket name dari environment variable. Default bucket boleh
`surat-himaru`, tetapi URL dan key harus rahasia/konfigurabel. 5.
Service Role Key hanya di backend. Tidak pernah dikirim ke browser. 6.
File private hanya dapat diakses setelah backend memeriksa autentikasi
dan otorisasi surat (`bolehAksesSurat`/mekanisme akses yang berlaku). 7.
Jangan membuat public URL permanen. Gunakan backend proxy atau signed
URL berumur pendek setelah otorisasi. 8. Pertahankan safe replacement:
upload objek baru dahulu, update DB setelah berhasil, baru hapus objek
lama. Jika DB update gagal, hapus objek baru sebagai kompensasi. 9.
Pastikan nama object unik dan tidak menggunakan nama file mentah sebagai
path tanpa sanitasi. 10. Jangan menghapus file lama sebelum file baru
dan perubahan DB berhasil. 11. Tangani batas ukuran, content type, error
jaringan, dan retry secara wajar. 12. Jangan mengklaim preview PDF akan
berfungsi di Render sebelum memastikan LibreOffice tersedia. DOCX/PDF
conversion adalah isu terpisah dari Storage.

### Tahap H --- Konfigurasi Render

-   Gunakan `PORT` environment variable dari Render (fallback lokal
    `8080`).
-   Jangan hanya membaca `HIMARU_PORT`.
-   `DATABASE_URL` berasal dari Supabase Session Pooler, port `5432`.
-   `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_BUCKET`
    sebagai Environment Variables.
-   Jangan menaruh nilai rahasia di repository.
-   Pastikan server bind ke `0.0.0.0` melalui `":" + port`.
-   Render Free filesystem bersifat ephemeral; jangan simpan database
    PostgreSQL atau upload permanen di filesystem lokal saat deployment.
-   Template DOCX bawaan yang dipaketkan di repository boleh dibaca dari
    filesystem aplikasi jika tersedia; file unggahan pengguna harus ke
    Storage.
-   Periksa build command dan start command sesuai project Go.
-   Deployment awal gunakan branch kerja, jangan langsung mengubah
    `main`.

## 5. Risiko teknis spesifik yang sudah terlihat

1.  `db.go` memiliki `skema` SQLite dengan `AUTOINCREMENT` dan
    `INSERT OR IGNORE`.
2.  `migrate()` memakai `PRAGMA table_info`, `PRAGMA index_list`,
    `PRAGMA index_info`, dan toggle foreign keys. Jangan jalankan ini
    pada PostgreSQL.
3.  Query aplikasi menggunakan placeholder `?` dalam banyak file.
4.  `db.go` melakukan insert surat lalu membaca ID hasil insert; audit
    `LastInsertId()`.
5.  `auth.go` mengelola sesi dan cleanup kedaluwarsa; semua query harus
    kompatibel.
6.  `handlers.go` melakukan upload file ke folder lokal, replace dan
    delete file.
7.  `docx.go` menghasilkan DOCX dan menyimpan file ke `uploadDir()`,
    lalu konversi PDF menggunakan `soffice`.
8.  `backupDB()` menggunakan `VACUUM INTO`, hanya berlaku untuk SQLite.
9.  `main_test.go` menguji SQLite dan memanggil
    `openAndMigrate()`/`migrate()` langsung. Pertahankan test lokal.
10. `main.go` saat audit membaca `HIMARU_PORT`, bukan `PORT` dari
    Render.

## 6. Rencana pengujian dan kriteria selesai

Jangan mengandalkan hanya `go test ./...`. Uji dua mode.

### SQLite regression

-   `go test ./...` tetap lulus.
-   App lokal bisa start dan memakai `persuratan.db`.
-   Setup/login berjalan.
-   CRUD surat, upload, perubahan status, riwayat, template, akses file,
    dan backup SQLite tidak rusak.

### PostgreSQL integration

Gunakan Supabase demo yang kosong dan environment variable rahasia yang
dipasang lokal hanya pada sesi terminal atau konfigurasi rahasia IDE.
Jangan mencetak nilainya.

Uji: - koneksi PostgreSQL; - migrasi idempotent; - daftar tabel/indeks
sesuai; - setup akun awal dan login; - buat pengguna sesuai mekanisme
aplikasi; - buat surat masuk/keluar; - baca daftar dan detail surat; -
perubahan status dan riwayat; - nomor surat tidak ganda saat permintaan
bersamaan; - upload, preview/download, replace, dan delete berkas pada
bucket private; - otorisasi: pengguna tanpa hak tidak dapat membaca file
surat orang lain; - restart aplikasi tidak menghilangkan data.

### Kriteria akhir

-   SQLite lokal tetap berfungsi.
-   PostgreSQL Supabase berfungsi.
-   Storage private berfungsi melalui backend.
-   Tidak ada secret dalam Git.
-   Render menggunakan `PORT`, PostgreSQL, dan Supabase Storage.
-   Tidak ada klaim keberhasilan untuk fitur yang belum diuji.
-   Semua perubahan diringkas dengan nama file, alasan, tes, hasil, dan
    risiko tersisa.

## 7. Cara kerja agent yang diminta

Antigravity harus bekerja dengan pola berikut:

1.  Baca dokumen ini dan inspeksi project yang sedang terbuka.
2.  Jangan langsung mengedit seluruh project sekaligus.
3.  Buat rencana implementasi singkat berdasarkan kode aktual.
4.  Kerjakan satu tahap per satu tahap, mulai dari audit dan koneksi DB.
5.  Setelah tiap tahap, jalankan `gofmt`, `go test ./...`, dan build
    bila relevan.
6.  Jika tes gagal, perbaiki penyebabnya sebelum lanjut.
7.  Jangan menyembunyikan atau mengabaikan test yang gagal.
8.  Jangan mengubah test agar sekadar lulus tanpa menjaga perilaku
    aplikasi.
9.  Minta persetujuan pengguna sebelum operasi Supabase yang mengubah
    skema, bucket, policy, atau data.
10. Berikan instruksi kepada pengguna dengan bahasa Indonesia yang
    sederhana dan jelaskan tindakan manual yang harus dilakukan. Jangan
    pernah meminta rahasia dikirim melalui chat.
11. Jangan membuat commit atau push tanpa instruksi eksplisit.
12. Jangan menghapus file SQLite atau data lokal.

**Instruksi pertama:** lakukan audit aktual project dan laporkan rencana
file/perubahan. Jangan mengedit kode sebelum pengguna menyetujui rencana
audit.

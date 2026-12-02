# Persuratan HIMARU (Go + SQLite)

Aplikasi pengelolaan persuratan (surat masuk, surat keluar, disposisi, penomoran otomatis, template, arsip, dan verifikasi tanda tangan) untuk Himpunan Mahasiswa Rembang UNNES (HIMARU).

## Cara Menjalankan

1. Pastikan Go (1.26+) terpasang. Pertama kali, unduh dependensi:
   ```bash
   go mod tidy
   ```
2. Jalankan aplikasi (opsional: setel `HIMARU_INIT_PASSWORD` untuk inisialisasi otomatis, atau selesaikan setup lewat browser):
   ```bash
   go run .
   ```
3. Jika `HIMARU_INIT_PASSWORD` tidak disetel saat pertama kali berjalan, buka `http://localhost:8080/setup` untuk menetapkan password awal akun. Setelah selesai, masuk melalui `http://localhost:8080/login`.

## Akun Awal

Saat database pertama kali dibuat atau dimigrasi dari skema lama, akun berikut disiapkan dengan password dari `HIMARU_INIT_PASSWORD` atau halaman `/setup`:

| Peran      | Username     | Hak Akses Utama |
|------------|--------------|-----------------|
| Sekretaris | `sekretaris` | Admin persuratan, surat masuk, draf keluar, kirim, hapus/pulihkan arsip, kelola template, ekspor CSV, backup DB |
| Ketua      | `ketua`      | Verifikasi, setujui & beri nomor otomatis, minta revisi, tanda tangan, disposisi, ekspor CSV |
| Panitia    | `panitia`    | Ajukan draf surat keluar dan pantau status |

## Konfigurasi Environment Variable

| Variabel | Default | Keterangan |
|----------|---------|------------|
| `HIMARU_PORT` | `8080` | Port HTTP server |
| `HIMARU_DB` | `persuratan.db` | Lokasi file database SQLite |
| `HIMARU_UPLOAD_DIR` | `uploads` | Folder penyimpanan lampiran & dokumen hasil |
| `HIMARU_DOCX_TEMPLATE_DIR` | `templates_docx` | Folder template Word (`.docx`) dummy sementara |
| `HIMARU_SOFFICE_BIN` | _(deteksi otomatis)_ | Path biner LibreOffice (`soffice`) untuk preview PDF dari DOCX |
| `HIMARU_INIT_PASSWORD` | _(kosong)_ | Password awal otomatis untuk akun yang belum memiliki hash password |
| `HIMARU_SESSION_HOURS` | `12` | Masa berlaku sesi login (jam) |
| `HIMARU_SECURE_COOKIE` | `false` | Setel `true` saat berjalan di balik HTTPS |

## Keamanan & Backup

- Autentikasi berbasis sesi server-side (`himaru_sesi`, `HttpOnly`, `SameSite=Lax`) dengan password ter-hash `bcrypt`.
- Tidak ada password bawaan di dalam source code; setup awal dilakukan lewat `HIMARU_INIT_PASSWORD` atau halaman `/setup` satu kali.
- Pembatasan percobaan login gagal (maksimal 5 kali dalam 15 menit per IP dan username) serta pembersihan sesi kedaluwarsa/dicabut otomatis.
- Seluruh form `POST` dilindungi token CSRF per sesi.
- Lampiran dibatasi maksimal 5 MB dengan ekstensi `.pdf`, `.jpg`, `.jpeg`, `.png`, `.doc`, `.docx` dan hanya dapat diakses pengguna terautentikasi melalui `/berkas/`.
- **Backup database**: pengguna `Sekretaris` dapat mengunduh backup konsisten (`VACUUM INTO`) melalui tombol `POST /backup` di menu **Template dan serah terima**.
- **Deployment produksi**: jalankan di balik reverse proxy (Nginx/Caddy) dengan HTTPS aktif dan setel `HIMARU_SECURE_COOKIE=true`.

## Template Word (`.docx`) & Preview PDF

- Aplikasi menyiapkan 5 template `.docx` dummy sementara (`UMM`, `UND`, `SPN`, `PMH`, `KET`) di folder `templates_docx/` dengan penanda `[TEMPLATE DUMMY SEMENTARA]` dan placeholder `{{...}}`. Template ini dapat diganti dengan format resmi HIMARU tanpa mengubah kode.
- Untuk menampilkan preview PDF otomatis dari dokumen `.docx`, pasang **LibreOffice** (`soffice` headless) di server atau setel `HIMARU_SOFFICE_BIN`. Jika LibreOffice tidak tersedia, pembuatan dan pengunduhan `.docx` tetap berjalan normal.

## Pengujian

```bash
go test -v ./...
```

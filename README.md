# Persuratan HIMARU (Go + SQLite)

Pertama kali (butuh internet untuk mengunduh driver SQLite, tanpa perlu compiler C):
    go mod tidy
    go run .
Lalu buka http://localhost:8080

- Database: file persuratan.db (SQLite) dengan tabel surat, template, log, pengguna, nomor. Hapus file ini untuk mengulang dari data contoh.
- Lampiran tersimpan di folder uploads.
- Nomor surat dibuat di dalam transaksi dan ada unique index, jadi tidak bisa ganda. Jika proses gagal, nomor tidak terpakai (tidak ada yang terlewat).
- Uji alur: peran Panitia (buat dan ajukan) -> Ketua (setujui, tanda tangani) -> Sekretaris (tandai terkirim).
- Logo ada di static/logo.jpeg (ganti file ini untuk mengganti logo). Warna website mengikuti logo: hijau, emas, dan biru.

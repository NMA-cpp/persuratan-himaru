# Addendum Pengembangan SuratHIMARU

## CRUD, Status Persuratan, dan Template Word

Dokumen ini adalah tambahan untuk
`Rencana_Pengembangan_SuratHIMARU_Revisi.md`. Gunakan bersama master
plan tersebut. Fokusnya hanya pada kebutuhan tambahan yang disepakati.

## 1. Keputusan Desain

-   Format dokumen utama: **Microsoft Word (`.docx`)**.
-   Dokumen harus dapat **di-preview di aplikasi** dan **diunduh**.
-   Karena contoh surat resmi HIMARU belum tersedia, gunakan **template
    dummy sementara**.
-   Template dummy tidak boleh diklaim sebagai format resmi HIMARU.
    Gunakan identitas placeholder yang mudah diganti setelah contoh
    resmi tersedia.
-   Untuk preview, sistem dapat mengonversi salinan DOCX menjadi PDF
    lalu menampilkannya di browser. File DOCX asli tetap disimpan dan
    tersedia untuk diunduh.
-   Pertahankan data dan fitur lama. Kerjakan bertahap dan uji setiap
    perubahan.

## 2. Penyempurnaan CRUD Surat

Setiap surat harus memiliki halaman detail yang dapat dibuka dari daftar
surat.

### Daftar surat

Tampilkan minimal: - Nomor surat (atau label "Belum bernomor"). -
Perihal. - Jenis/arah surat. - Pihak tujuan atau pengirim. - Tanggal. -
Status dan keterangan singkat. - Pembuat/pengaju jika tersedia. - Tombol
**Detail** dan tindakan yang diizinkan.

Sediakan pencarian dan filter yang relevan, tanpa menghilangkan filter
yang sudah ada.

### Detail surat

Tampilkan: - Seluruh informasi surat. - Status saat ini dan arti status
tersebut. - Catatan revisi/disposisi. - Lampiran/dokumen terkait. -
Riwayat perubahan status dan tindakan (pelaku serta waktu). - Tombol
tindakan sesuai peran dan status.

### Create, Update, Delete

-   Validasi data wajib sebelum menyimpan.
-   Edit hanya diperbolehkan sesuai peran, kepemilikan, dan status
    surat.
-   Panitia/Ketua Divisi hanya boleh mengubah draf yang menjadi tanggung
    jawabnya, kecuali aturan organisasi menetapkan lain.
-   Surat yang sudah disetujui, ditandatangani, atau terkirim tidak
    boleh diedit bebas. Perubahan harus melalui mekanisme koreksi yang
    tercatat.
-   Penghapusan menggunakan soft delete, disertai konfirmasi dan opsi
    pemulihan sesuai kewenangan.
-   Penggantian lampiran harus menangani file lama dengan aman; jangan
    menghapus file lama sebelum penyimpanan file baru berhasil.
-   Jangan mengandalkan penyembunyian tombol. Semua izin wajib diperiksa
    di server.

## 3. Akses dan Preview Dokumen

Untuk setiap lampiran, sediakan: - Nama file dan jenis file. - Tombol
**Preview** jika format didukung. - Tombol **Unduh**. - Pesan yang jelas
jika preview tidak tersedia.

Ketentuan: - PDF dan gambar dapat ditampilkan langsung di browser. -
DOC/DOCX tidak selalu didukung browser untuk preview. Buat PDF turunan
untuk preview, tetapi pertahankan DOCX asli sebagai file unduhan. -
Batasi akses file berdasarkan hak akses terhadap surat terkait, bukan
hanya karena pengguna sudah login. - Validasi ukuran, ekstensi, dan MIME
type; gunakan nama file acak saat penyimpanan. - Jangan izinkan file
unggahan dieksekusi sebagai kode. - Pastikan file yang terkait surat di
sampah atau surat yang tidak boleh diakses mengikuti aturan akses yang
sama.

## 4. Definisi Status yang Ditampilkan kepada Pengguna

Status harus disertai keterangan singkat dan tindakan berikutnya.

### Surat keluar

  -----------------------------------------------------------------------
  Status                  Arti bagi pengguna      Tindakan berikutnya
  ----------------------- ----------------------- -----------------------
  Draf                    Surat sedang dibuat dan Lengkapi/edit lalu
                          belum diajukan          ajukan

  Diajukan                Menunggu pemeriksaan    Ketua memeriksa
                          Ketua Umum              

  Revisi                  Dikembalikan untuk      Pengaju memperbaiki
                          diperbaiki              sesuai catatan

  Disetujui               Isi surat disetujui     Lanjut ke
                                                  penandatanganan

  Ditandatangani          Surat sudah             Sekretaris memproses
                          ditandatangani          pengiriman

  Terkirim                Surat sudah dikirim ke  Pantau balasan jika
                          tujuan                  diperlukan
  -----------------------------------------------------------------------

### Surat masuk

  -----------------------------------------------------------------------
  Status                  Arti bagi pengguna      Tindakan berikutnya
  ----------------------- ----------------------- -----------------------
  Baru                    Surat sudah dicatat,    Ketua Umum menelaah dan
                          belum didisposisi       memberi disposisi

  Didisposisi             Arahan sudah diberikan  Pihak penerima
                          kepada pihak terkait    menindaklanjuti

  Selesai                 Tindak lanjut surat     Arsipkan/pantau sebagai
                          sudah diselesaikan      riwayat
  -----------------------------------------------------------------------

Status `Selesai` perlu dipastikan konsisten pada seluruh handler dan
tampilan. Jangan hanya mengubah label UI jika status tersebut belum
didukung logika backend.

### Status balasan pihak luar

Pisahkan dari status utama surat keluar: - Tidak diperlukan. - Menunggu
balasan. - Sudah dibalas.

Tampilkan status balasan hanya jika relevan. Jangan menyamakan
"Terkirim" dengan "Sudah dibalas".

### Riwayat status

Setiap perubahan status penting minimal mencatat: - ID surat. - Status
sebelumnya dan status baru. - Pengguna yang melakukan tindakan. - Waktu
tindakan. - Catatan/alasan, terutama untuk revisi dan disposisi.

Riwayat harus menjadi sumber penjelasan proses, bukan sekadar teks
status saat ini.

## 5. Template Word Dummy

Buat template DOCX awal yang dapat diganti ketika HIMARU menyediakan
contoh resmi.

Template awal yang disiapkan: 1. Surat umum/resmi. 2. Surat undangan. 3.
Surat permohonan sponsor. 4. Surat permohonan izin/kegiatan. 5. Surat
keterangan.

Setiap template minimal memiliki: - Area logo dan kop organisasi dengan
placeholder. - Nomor, lampiran, dan perihal. - Tujuan surat. - Isi
surat. - Penutup. - Area nama dan jabatan penandatangan. - Placeholder
data yang akan diisi dari formulir.

Gunakan placeholder yang konsisten, misalnya: - `{{nomor_surat}}` -
`{{tanggal_surat}}` - `{{perihal}}` - `{{nama_tujuan}}` -
`{{alamat_tujuan}}` - `{{nama_kegiatan}}` - `{{tanggal_kegiatan}}` -
`{{tempat_kegiatan}}` - `{{isi_surat}}` - `{{nama_penandatangan}}` -
`{{jabatan_penandatangan}}`

Jangan mengarang alamat, logo, nomor identitas, tanda tangan, stempel,
atau format resmi HIMARU. Pakai teks placeholder yang jelas sampai
dokumen resmi tersedia.

## 6. Alur Penggunaan Template

1.  Pengguna memilih jenis template.
2.  Sistem menampilkan formulir dengan field yang sesuai.
3.  Pengguna mengisi data surat.
4.  Sistem menghasilkan file DOCX.
5.  Sistem membuat PDF turunan untuk preview.
6.  Pengguna memeriksa preview.
7.  Pengguna dapat mengunduh DOCX dan/atau PDF.
8.  Setelah diperiksa, data dan dokumen disimpan sebagai draf atau
    dilanjutkan ke alur pengajuan sesuai hak akses.

DOCX adalah dokumen sumber yang dapat diedit. PDF adalah salinan untuk
preview, bukan pengganti DOCX.

## 7. Catatan Implementasi Teknis

-   Pilih library Go untuk membuat/mengisi DOCX setelah mengevaluasi
    dukungan placeholder dan pemeliharaannya.
-   Konversi DOCX ke PDF dapat menggunakan LibreOffice headless pada
    server. Dokumentasikan kebutuhan instalasi dan konfigurasi
    deployment.
-   Jika konversi gagal, jangan gagalkan pembuatan DOCX. Tampilkan pesan
    bahwa preview belum tersedia dan tetap sediakan unduhan DOCX.
-   Simpan DOCX asli dan PDF preview dengan relasi ke surat/template.
-   Hindari menjalankan konversi dokumen dengan akses shell yang
    menerima input mentah pengguna.
-   Terapkan batas waktu, batas ukuran, dan direktori sementara yang
    aman untuk proses konversi.
-   Jangan menimpa template sumber saat membuat dokumen baru.
-   Simpan versi template atau identitas template yang digunakan agar
    dokumen lama dapat ditelusuri.

## 8. Kriteria Penerimaan

Pekerjaan dianggap selesai jika:

-   Pengguna yang berwenang dapat membuka daftar dan detail surat.
-   Lampiran dapat di-preview jika format didukung dan dapat diunduh.
-   Hak edit, hapus, pulihkan, dan akses file diperiksa di server.
-   Pengaju hanya dapat mengubah draf yang menjadi tanggung jawabnya
    sesuai aturan.
-   Status memiliki arti, tindakan berikutnya, dan riwayat yang jelas.
-   Status balasan pihak luar terpisah dari status utama surat.
-   Pengguna dapat memilih template dummy dan menghasilkan DOCX.
-   DOCX dapat diunduh dan PDF turunannya dapat di-preview.
-   Jika konversi gagal, DOCX tetap tersedia.
-   Template dummy jelas ditandai sebagai sementara dan mudah diganti.
-   Pengujian mencakup akses lintas pengguna/peran, perubahan status,
    upload, preview, unduh, dan penggantian file.

## 9. Instruksi untuk Agen Pengembang

Baca master plan utama dan addendum ini sebelum mengubah kode. Audit
implementasi yang sudah ada terlebih dahulu. Buat daftar gap berdasarkan
file dan handler aktual. Jangan menganggap fitur tersedia hanya karena
ada tombol atau template HTML.

Kerjakan berurutan: 1. CRUD, detail surat, kepemilikan draf, dan akses
dokumen. 2. Definisi status, catatan, dan riwayat. 3. Template DOCX
dummy. 4. PDF preview dan unduh. 5. Pengujian regresi seluruh alur lama.

Jangan menghapus data atau fitur lama. Jangan mengubah aturan bisnis
yang belum dikonfirmasi. Setelah setiap tahap, jalankan `gofmt`,
`go test ./...`, build, dan uji manual fitur terkait. Laporkan file yang
berubah, hasil tes, serta keterbatasan yang tersisa. Jangan commit atau
push tanpa persetujuan.

------------------------------------------------------------------------

**Catatan:** Dokumen ini merupakan spesifikasi tambahan implementasi.
Template dummy dan aturan teknis di dalamnya bukan pengganti konfirmasi
format surat maupun SOP resmi HIMARU.

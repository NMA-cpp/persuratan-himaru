# Master Plan Pengembangan SuratHIMARU

## Hasil Penyesuaian dengan Proposal Proyek Sistem Informasi Manajemen

**Dokumen acuan:** *Proposal Proyek Sistem Informasi Manajemen ---
Analisis dan Usulan Sistem Informasi Persuratan pada Himpunan Mahasiswa
Rembang UNNES (HIMARU).*

------------------------------------------------------------------------

## 1. Tujuan Dokumen

Dokumen ini menjadi acuan pengembangan SuratHIMARU dengan membedakan dua
konteks:

1.  **Kebutuhan sistem berdasarkan proposal:** masalah, pengguna, proses
    bisnis, dan fitur yang dinyatakan dalam proposal.
2.  **Rencana implementasi teknis:** pekerjaan lanjutan untuk
    mengembangkan aplikasi yang sudah tersedia, termasuk autentikasi,
    keamanan, pengujian, perapian kode, dan deployment.

Pemisahan ini penting karena proposal merupakan kajian dan usulan
sistem. Proposal menyatakan bahwa pengembangan aplikasi secara penuh
tidak termasuk dalam ruang lingkup tahap kajian. Karena itu, fitur
teknis tambahan dalam dokumen ini merupakan rencana implementasi
lanjutan, bukan klaim bahwa semuanya sudah menjadi kebutuhan yang secara
eksplisit disetujui HIMARU.

## 2. Latar Belakang dan Masalah yang Harus Dijawab

Berdasarkan proposal, pengelolaan persuratan HIMARU meliputi surat
masuk, surat keluar, dan pengarsipan. Proses berjalan melibatkan
Sekretaris, Ketua Umum, serta divisi atau panitia terkait.

Masalah yang menjadi dasar pengembangan:

1.  Revisi, persetujuan, dan tanda tangan surat dapat terlambat. Surat
    standar membutuhkan sekitar 1--2 jam, sedangkan surat yang
    memerlukan revisi atau persetujuan birokrasi dapat memakan 1--2
    hari.
2.  Penomoran surat masih manual sehingga nomor dapat terlewat atau
    berisiko ganda.
3.  Arsip digital dari panitia kegiatan kurang teratur dan belum ada
    pencatatan surat yang terpusat.
4.  Saat pergantian kepengurusan, tidak ada serah terima arsip dan
    template secara memadai. Akibatnya, pengurus baru dapat kehilangan
    histori dan harus membuat template dari awal.
5.  Ketua belum dapat memantau secara cepat jumlah surat, surat yang
    belum didisposisi atau ditandatangani, serta status balasan pihak
    luar.
6.  Terdapat kekhawatiran terhadap manipulasi tanda tangan digital atau
    stempel serta penghapusan arsip secara tidak sengaja.

**Rumusan masalah utama:** bagaimana merancang sistem informasi
persuratan berbasis web yang dapat mengotomatisasi penomoran,
mempercepat persetujuan atau disposisi, dan merapikan pengarsipan di
HIMARU?

## 3. Tujuan Sistem

Sistem yang dikembangkan diarahkan untuk:

-   Membantu pengelolaan surat masuk dan surat keluar secara terpusat.
-   Mengurangi keterlambatan proses pemeriksaan, persetujuan, dan
    disposisi.
-   Mengotomatisasi penomoran surat dan mengurangi risiko nomor terlewat
    atau ganda.
-   Mempermudah pengunggahan, pencarian, dan pengarsipan dokumen.
-   Menjaga kesinambungan arsip dan template antarperiode kepengurusan.
-   Membantu Ketua memantau rekapitulasi surat, status disposisi, status
    tanda tangan, dan status balasan pihak luar.
-   Mengurangi risiko perubahan atau penghapusan dokumen tanpa
    kewenangan.

## 4. Pengguna dan Hak Akses

Gunakan istilah dan pembagian pengguna sesuai proposal.

  -----------------------------------------------------------------------
  Pengguna                Hak akses yang          Arahan implementasi
                          diusulkan dalam         
                          proposal                
  ----------------------- ----------------------- -----------------------
  Sekretaris              Admin; membuat,         Mengelola pencatatan
                          mengedit, dan mengelola surat, draf, dokumen,
                          arsip                   arsip, template, dan
                                                  administrasi
                                                  persuratan.

  Ketua Umum              Verifikasi, persetujuan Memeriksa surat yang
                          atau disposisi, dan     diajukan, menyetujui
                          tanda tangan            atau meminta revisi,
                                                  memberikan disposisi,
                                                  dan menangani proses
                                                  tanda tangan sesuai
                                                  prosedur organisasi.

  Ketua Divisi atau       Mengajukan draf surat   Mengajukan
  Panitia                 dan melihat status      kebutuhan/draf surat
                                                  dan memantau status
                                                  pengajuan serta tindak
                                                  lanjutnya.
  -----------------------------------------------------------------------

**Catatan kewenangan:** bagian profil organisasi pada proposal menyebut
Ketua Umum dan ketua kegiatan terlibat dalam penelaahan, persetujuan,
dan penandatanganan. Sementara itu, bagian usulan hak akses secara
khusus menyebut Ketua Umum sebagai pihak yang melakukan verifikasi,
persetujuan/disposisi, dan tanda tangan. Kewenangan akhir ketua kegiatan
perlu dikonfirmasi kepada HIMARU sebelum diterapkan dalam aplikasi.

Hak akses harus diperiksa di sisi server. Menyembunyikan tombol pada
antarmuka saja tidak cukup untuk membatasi akses.

## 5. Ruang Lingkup Fungsional Sistem

### 5.1 Pengelolaan surat masuk

Fungsi yang dituju:

-   Mencatat surat masuk yang diterima melalui kanal organisasi.
-   Menyimpan informasi surat dan berkas digitalnya.
-   Meneruskan surat kepada Ketua Umum untuk penelaahan dan disposisi.
-   Mencatat pihak/divisi/panitia yang menerima tindak lanjut.
-   Memantau status tindak lanjut sampai selesai.
-   Mengarsipkan surat masuk agar dapat ditemukan kembali.

Alur berjalan yang menjadi acuan proposal: surat diterima Sekretaris
melalui WhatsApp atau dokumen fisik, dicatat di arsip digital,
diteruskan kepada Ketua Umum untuk penelaahan dan disposisi, lalu
ditindaklanjuti oleh divisi atau panitia terkait.

### 5.2 Pengelolaan surat keluar

Fungsi yang dituju:

-   Membuat dan menyimpan draf surat.
-   Mengajukan draf untuk pemeriksaan.
-   Memfasilitasi persetujuan atau permintaan revisi.
-   Memberikan nomor surat resmi secara otomatis.
-   Mencatat proses tanda tangan dan stempel sesuai prosedur organisasi.
-   Mencatat pengiriman surat secara fisik atau digital.
-   Memantau status balasan dari pihak luar.
-   Mengarsipkan dokumen akhir dan riwayat prosesnya.

Alur berjalan yang menjadi acuan proposal: Sekretaris membuat draf,
Ketua Umum memeriksa dan menyetujui, surat diberi nomor resmi,
ditandatangani dan distempel, lalu dikirim secara fisik maupun digital.

### 5.3 Penomoran surat otomatis

Penomoran otomatis merupakan kebutuhan eksplisit dalam proposal.

Format yang disebutkan dalam proposal terdiri dari:

-   Nomor urut.
-   Kode jenis surat.
-   HIMARU.
-   Bulan.
-   Tahun.

Implementasi harus mengikuti format resmi yang digunakan HIMARU. Aturan
urutan, kode jenis, format bulan, dan waktu pemberian nomor harus
dikonfirmasi menggunakan contoh surat atau SOP organisasi.

Persyaratan teknis:

-   Nomor tidak boleh terduplikasi.
-   Nomor tidak boleh terlewat karena kegagalan proses penyimpanan.
-   Proses pembuatan nomor harus aman ketika ada permintaan bersamaan.
-   Perubahan atau pembatalan surat bernomor harus memiliki aturan dan
    jejak yang jelas.

### 5.4 Template surat dan keberlanjutan antarperiode

-   Menyimpan template surat yang disetujui organisasi.
-   Memungkinkan Sekretaris menggunakan template untuk membuat draf.
-   Menjaga template agar dapat digunakan oleh kepengurusan berikutnya.
-   Menyimpan arsip historis agar pergantian pengurus tidak
    menghilangkan dokumentasi.
-   Membatasi perubahan template sesuai kewenangan.

Kebutuhan ini menjawab masalah tidak adanya serah terima arsip dan
template ketika pergantian kepengurusan.

### 5.5 Arsip dan pencarian

-   Menyimpan arsip surat masuk dan surat keluar secara terpusat.
-   Mengunggah dan mengunduh dokumen sesuai kewenangan.
-   Mengelompokkan arsip berdasarkan tahun dan jenis/kegiatan bila
    sesuai kebutuhan organisasi.
-   Menyediakan pencarian berdasarkan informasi surat.
-   Menjaga arsip dari penghapusan yang tidak disengaja.
-   Menyediakan mekanisme pemulihan atau penghapusan dengan pembatasan
    hak akses.

Proposal menyebut penyimpanan berjalan saat ini dilakukan secara fisik
dalam map/binder dan secara digital di Google Drive, dengan folder
menurut tahun dan jenis kegiatan. Pencarian surat lama membutuhkan
sekitar 1--5 menit. Sistem usulan ditujukan untuk membuat pencarian
lebih tertib dan terpusat.

### 5.6 Dashboard dan laporan rekapitulasi

Dashboard ditujukan untuk membantu Ketua memantau kondisi persuratan,
setidaknya:

-   Jumlah surat masuk dan surat keluar.
-   Surat yang belum didisposisi.
-   Surat yang belum ditandatangani.
-   Status balasan pihak luar.
-   Rekapitulasi berdasarkan periode atau jenis surat jika dibutuhkan.

Informasi harus berasal dari data surat yang tersimpan. Istilah
"real-time" dalam proposal berarti informasi dapat dipantau dengan cepat
berdasarkan pembaruan data aplikasi; implementasinya perlu memastikan
angka dashboard konsisten dengan data utama.

### 5.7 Riwayat dan perlindungan dokumen

Sebagai respons terhadap kekhawatiran manipulasi tanda tangan/stempel
dan penghapusan arsip:

-   Catat pengguna dan waktu perubahan data penting.
-   Batasi siapa yang dapat mengubah dokumen dan status surat.
-   Simpan riwayat tindakan penting.
-   Berikan konfirmasi pada tindakan penghapusan.
-   Sediakan mekanisme pemulihan arsip jika penghapusan sementara
    diterapkan.
-   Lindungi akses ke berkas dan dokumen.

Proposal tidak menetapkan penggunaan tanda tangan elektronik
tersertifikasi atau sistem kriptografi tertentu. Karena itu, jangan
menganggap fitur tanda tangan elektronik tersertifikasi sebagai
kebutuhan wajib tanpa keputusan dan persetujuan organisasi.

## 6. Kebutuhan Nonfungsional

### 6.1 Responsif

Antarmuka harus nyaman digunakan melalui HP untuk koordinasi dan laptop
untuk penyusunan dokumen, sebagaimana kebiasaan pengguna yang dijelaskan
dalam proposal.

### 6.2 Keamanan dan integritas data

Rencana teknis lanjutan:

-   Autentikasi akun.
-   Otorisasi berbasis peran.
-   Password disimpan dalam bentuk hash.
-   Sesi login yang aman dan memiliki masa berlaku.
-   Validasi data dan berkas unggahan.
-   Perlindungan formulir dari CSRF.
-   Pembatasan akses dokumen.
-   Backup database dan berkas.
-   Pencatatan aktivitas penting.

Kebutuhan login individual merupakan keputusan desain teknis untuk
mengamankan sistem multi-pengguna. Proposal menetapkan kategori pengguna
dan hak akses, tetapi tidak menjelaskan spesifikasi mekanisme login,
kebijakan password, atau sesi.

### 6.3 Kemudahan pemeliharaan

Kode perlu disusun dan diuji agar dapat dipelihara oleh pengembang
berikutnya. Perapian struktur kode merupakan kebutuhan teknis proyek,
bukan fitur bisnis yang disebut secara eksplisit dalam proposal.

## 7. Fitur Tambahan dari Implementasi Awal

Pemeriksaan kode aplikasi yang sudah tersedia menemukan beberapa fitur
seperti:

-   Dashboard/ringkasan.
-   Arsip dan sampah surat.
-   Template surat.
-   Verifikasi surat.
-   Log aktivitas.
-   Ekspor CSV.
-   Penomoran surat.
-   Status dan tindakan berdasarkan peran.

Fitur-fitur tersebut tidak semuanya dijelaskan secara rinci dalam
proposal. Perlakukan sebagai **fitur implementasi awal yang perlu
dievaluasi**, bukan otomatis sebagai kebutuhan final organisasi.

Keputusan untuk mempertahankan, mengubah, atau menghapus fitur harus
didasarkan pada: 1. Kesesuaian dengan proses bisnis HIMARU. 2. Manfaat
bagi Sekretaris, Ketua Umum, dan Ketua Divisi/Panitia. 3. Keamanan dan
kemudahan penggunaan. 4. Konfirmasi kepada pihak organisasi jika
menyangkut perubahan prosedur.

## 8. Arsitektur dan Teknologi Implementasi

Teknologi yang diketahui dari repository:

-   Bahasa pemrograman: Go.
-   Database: SQLite.
-   Antarmuka: HTML template Go, CSS, dan JavaScript.
-   Pengelolaan kode: Git dan GitHub.

Teknologi tersebut merupakan kondisi implementasi repository saat ini.
Proposal tidak mewajibkan Go atau SQLite; pemilihan teknologi merupakan
keputusan teknis pengembangan aplikasi.

Struktur kode boleh dirapikan secara bertahap. Jangan melakukan
refactoring besar sebelum fitur yang ada dipahami dan diuji.

## 9. Rencana Tahapan Pengembangan Teknis

Tahapan ini merupakan rencana lanjutan untuk menyempurnakan aplikasi
yang sudah tersedia.

### Tahap 1 --- Pemeriksaan repository dan baseline

-   Memahami struktur proyek.
-   Memastikan aplikasi dapat dijalankan.
-   Memeriksa dependensi.
-   Menjalankan pengujian awal.
-   Bekerja pada branch pengembangan.
-   Membuat cadangan sebelum perubahan besar.

**Kriteria selesai:** aplikasi awal dapat dijalankan dan baseline
pengujian tercatat.

### Tahap 2 --- Pemeriksaan dan penyesuaian database

-   Memahami tabel yang sudah ada.
-   Menjaga data surat lama.
-   Menyesuaikan struktur data pengguna.
-   Menambahkan struktur sesi jika autentikasi server-side dipilih.
-   Menyiapkan migrasi database yang aman dan dapat dijalankan berulang
    kali.

**Kriteria selesai:** skema yang dibutuhkan tersedia tanpa merusak data
lama.

### Tahap 3 --- Login dan autentikasi

-   Menentukan mekanisme pembuatan akun awal.
-   Membuat halaman login dan logout.
-   Menggunakan bcrypt atau mekanisme hash password yang sesuai.
-   Membuat token sesi acak.
-   Menyimpan sesi secara aman.
-   Mengatur cookie sesi.
-   Menangani sesi kedaluwarsa dan pencabutan sesi.

**Kriteria selesai:** pengguna yang belum login tidak dapat membuka
halaman internal dan pengguna dapat mengakhiri sesi.

### Tahap 4 --- Otorisasi berbasis peran

-   Membuat middleware autentikasi.
-   Memeriksa hak akses setiap endpoint.
-   Menghubungkan identitas pengguna dengan request.
-   Menghapus ketergantungan pada cookie `peran`.
-   Menghapus atau menonaktifkan endpoint pergantian peran `/peran`.
-   Menguji akses Sekretaris, Ketua Umum, dan Ketua Divisi/Panitia.

**Kriteria selesai:** pengguna hanya dapat melakukan tindakan sesuai
kewenangannya.

### Tahap 5 --- Validasi alur persuratan

-   Menguji pencatatan surat masuk.
-   Menguji draf surat keluar.
-   Menguji pengajuan dan revisi.
-   Menguji persetujuan.
-   Menguji disposisi.
-   Menguji proses tanda tangan dan pengiriman.
-   Menguji status balasan pihak luar.
-   Menguji penomoran surat.
-   Menguji arsip dan pencarian.

**Kriteria selesai:** alur aplikasi sesuai proses bisnis yang telah
dikonfirmasi oleh HIMARU.

### Tahap 6 --- Penguatan arsip dan keamanan

-   Validasi input.
-   Perlindungan CSRF.
-   Validasi ukuran dan jenis berkas.
-   Penyimpanan nama berkas yang aman.
-   Pembatasan akses dokumen.
-   Riwayat aktivitas.
-   Perlindungan dari penghapusan tidak sengaja.
-   Backup dan pemulihan data.
-   Penanganan error yang aman.
-   Pengaturan rahasia melalui environment variable.

**Kriteria selesai:** data dan dokumen terlindungi sesuai kebutuhan
penggunaan.

### Tahap 7 --- Penyempurnaan dashboard dan laporan

-   Menampilkan jumlah surat masuk dan keluar.
-   Menampilkan surat yang belum didisposisi.
-   Menampilkan surat yang belum ditandatangani.
-   Menampilkan status balasan pihak luar.
-   Memastikan data ringkasan sesuai database.
-   Menambahkan filter periode bila diperlukan.

**Kriteria selesai:** Ketua dapat memantau informasi yang menjadi
masalah utama dalam proposal.

### Tahap 8 --- Penyempurnaan UI/UX

-   Merapikan navigasi.
-   Menyempurnakan dashboard.
-   Menyempurnakan tabel dan formulir.
-   Memperjelas status surat.
-   Menyediakan pesan validasi dan konfirmasi.
-   Memastikan tampilan responsif di HP dan laptop.
-   Menyesuaikan identitas visual HIMARU.

**Kriteria selesai:** aplikasi mudah digunakan oleh kelompok pengguna
yang dituju.

### Tahap 9 --- Pengujian menyeluruh

-   Login dan logout.
-   Hak akses per peran.
-   Alur surat masuk dan keluar.
-   Penomoran dan potensi nomor ganda.
-   Disposisi dan persetujuan.
-   Status balasan.
-   Pencarian dan arsip.
-   Unggah dan unduh dokumen.
-   Backup dan pemulihan.
-   Pengujian tampilan pada HP dan laptop.

**Kriteria selesai:** skenario utama berjalan sesuai kebutuhan dan hasil
pengujian terdokumentasi.

### Tahap 10 --- Dokumentasi dan deployment

-   Memperbarui README.
-   Menulis petunjuk instalasi dan konfigurasi.
-   Menjelaskan pembuatan akun awal.
-   Menyiapkan backup.
-   Menyiapkan konfigurasi server.
-   Menggunakan HTTPS pada deployment.
-   Memastikan rahasia tidak masuk repository.
-   Melakukan uji coba sebelum digunakan.

**Kriteria selesai:** aplikasi dapat dipasang, dikonfigurasi,
dipelihara, dan diuji untuk penggunaan organisasi.

## 10. Prinsip Keamanan Minimum

1.  Password tidak disimpan sebagai teks biasa.
2.  Password dan secret tidak ditulis langsung di source code atau
    repository.
3.  Peran tidak ditentukan dari parameter URL atau cookie yang dapat
    diubah pengguna.
4.  Endpoint yang mengubah data harus memeriksa autentikasi dan
    otorisasi.
5.  Sesi memiliki masa berlaku dan dapat dicabut.
6.  Cookie sesi menggunakan `HttpOnly` dan `SameSite`; `Secure`
    digunakan pada HTTPS.
7.  Formulir perubahan data dilindungi dari CSRF.
8.  Berkas unggahan divalidasi dan tidak dieksekusi sebagai kode.
9.  Query SQL menggunakan parameter.
10. Database dan berkas penting memiliki backup.
11. Akun nonaktif tidak boleh terus memakai sesi lama.
12. Tindakan penting dicatat dalam riwayat aktivitas.

## 11. Strategi Git

Branch pengembangan yang digunakan:

``` text
perbaikan-fondasi
```

Alur kerja:

1.  Periksa branch aktif dengan `git branch`.
2.  Kerjakan perubahan dalam lingkup kecil.
3.  Jalankan `gofmt` pada file Go yang berubah.
4.  Jalankan `go test ./...`.
5.  Jalankan aplikasi dan uji fitur terkait.
6.  Periksa `git diff`.
7.  Commit perubahan yang sudah diperiksa.
8.  Push ke branch pengembangan.
9.  Gabungkan ke `main` setelah perubahan stabil dan ditinjau.

Contoh:

``` bash
git status
git branch
gofmt -w main.go
go test ./...
git diff
git add .
git commit -m "feat: improve authentication"
git push -u origin perbaikan-fondasi
```

Sebelum `git add .`, pastikan database lokal, file rahasia, file build,
dan file sementara tidak ikut masuk repository.

## 12. Kriteria Keberhasilan

Pengembangan dianggap memenuhi sasaran apabila:

-   Surat masuk dan surat keluar tercatat secara terpusat.
-   Proses pemeriksaan, persetujuan, dan disposisi dapat dipantau.
-   Penomoran surat mengikuti format resmi HIMARU dan tidak ganda.
-   Template dapat digunakan kembali lintas periode kepengurusan.
-   Arsip dapat dicari dan tidak mudah terhapus tanpa sengaja.
-   Ketua dapat memantau jumlah surat, status disposisi, tanda tangan,
    dan balasan.
-   Ketua Divisi/Panitia dapat mengajukan draf dan melihat status.
-   Sekretaris dapat mengelola data dan arsip sesuai kewenangannya.
-   Aplikasi dapat digunakan melalui HP dan laptop.
-   Autentikasi dan otorisasi melindungi data dan tindakan pengguna.
-   Pengujian, dokumentasi, dan backup tersedia.

## 13. Aturan Pendampingan Pengembangan

Setiap perubahan dikerjakan dengan pola:

1.  Jelaskan tujuan perubahan.
2.  Sebutkan file dan lokasi kode yang harus diubah.
3.  Berikan kode lengkap untuk bagian yang perlu ditambahkan atau
    diganti.
4.  Jelaskan konsep dengan bahasa yang mudah dipahami.
5.  Berikan perintah pengujian dan hasil yang diharapkan.
6.  Periksa hasil sebelum melanjutkan.
7.  Pertahankan fitur lama yang masih diperlukan.
8.  Hindari perubahan besar sekaligus.
9.  Jika kode lokal berbeda dari versi yang pernah diperiksa, gunakan
    kode lokal terbaru sebagai acuan.

## 14. Status Pengerjaan

  Pekerjaan                          Status
  ---------------------------------- -----------------------------------
  Repository berhasil di-clone       Selesai
  Branch pengembangan dibuat         Selesai
  `go mod tidy` awal                 Berhasil
  `go test ./...` awal               Berhasil
  Aplikasi dijalankan secara lokal   Checklist awal dinyatakan selesai
  Pemeriksaan awal database          Selesai
  Penambahan tabel akun dan sesi     Selesai (migrasi idempoten `pengguna` & `sesi`)
  Implementasi login                 Selesai (`/login`, bcrypt, cookie `HttpOnly`)
  Implementasi logout                Selesai (`POST /logout`, pencabutan sesi)
  Middleware autentikasi             Selesai (`withAuth` & pengecekan akun aktif)
  Otorisasi berbasis peran           Selesai (`withRole`, hapus `/peran` & cookie `peran`)
  Validasi seluruh alur surat        Selesai (teruji otomatis di `main_test.go`)
  Penguatan keamanan                 Selesai (CSRF, validasi upload, `/berkas/`, backup DB, env vars)
  Penyempurnaan UI/UX                Selesai (header user, filter periode, konfirmasi hapus, login page)
  Pengujian menyeluruh               Selesai (`go test -v ./...` 6 skenario lulus)
  Deployment                         Siap konfigurasi server/HTTPS (dokumentasi di `README.md`)

Status ini perlu diperbarui berdasarkan hasil pekerjaan terbaru.

------------------------------------------------------------------------

## 15. Catatan Konfirmasi kepada HIMARU

Sebelum menetapkan implementasi final, konfirmasikan hal-hal berikut:

1.  Apakah Ketua kegiatan memiliki kewenangan menyetujui atau
    menandatangani surat, atau seluruh keputusan tersebut berada pada
    Ketua Umum?
2.  Bagaimana format nomor surat resmi, termasuk kode jenis surat dan
    aturan nomor urut?
3.  Apakah status balasan pihak luar perlu dicatat sebagai pilihan
    sederhana (misalnya menunggu/sudah dibalas) atau membutuhkan catatan
    tindak lanjut?
4.  Siapa yang boleh mengubah template surat?
5.  Bagaimana prosedur pengarsipan, pemulihan, dan penghapusan arsip?
6.  Bagaimana dokumen bertanda tangan dan stempel resmi disimpan serta
    dibatasi aksesnya?
7.  Apakah akun pengguna dikelola Sekretaris atau ada admin khusus?

Jawaban atas pertanyaan tersebut menjadi dasar untuk menyelesaikan
aturan bisnis sebelum aplikasi digunakan secara resmi.

------------------------------------------------------------------------

**Kesimpulan:** master plan ini menggabungkan kebutuhan yang dinyatakan
dalam proposal dengan rencana teknis untuk menyempurnakan aplikasi yang
sudah tersedia. Kebutuhan organisasi tetap menjadi acuan utama,
sedangkan keputusan implementasi teknis harus diuji dan dikonfirmasi
sebelum diterapkan.

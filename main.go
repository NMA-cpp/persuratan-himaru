package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Surat struct {
	ID                                           int
	Arah, Nomor, Perihal, Pihak, Jenis, Kegiatan string
	Status, Isi, Berkas, Catatan, Disposisi      string
	TTD, TTDOleh                                 string
	TTDWaktu, Dibuat, Diubah                     time.Time
	Balasan, Birokrasi, Deleted                  bool
}
type Tpl struct{ Kode, Nama, Isi string }
type Log struct {
	T    time.Time
	U, A string
}
type Row struct {
	*Surat
	Role string
}
type Opsi struct{ Kode, Label string }
type Stat struct{ Total, BelumDisposisi, BelumTTD, Telat, MenungguBalasan, Sampah, Templat, Terakhir, Terbit, Terlewat, Ganda int }
type Hasil struct {
	Ada, Valid bool
	S          *Surat
}
type Page struct {
	Title, Active, Role, Q, Kegiatan, Err, Kode string
	Roles, Kegs                                 []string
	Rows                                        []Row
	Form                                        Surat
	Tpls                                        []Tpl
	Logs                                        []Log
	St                                          Stat
	Hasil                                       *Hasil
}

var (
	DB     *sql.DB
	roles  = []string{"Sekretaris", "Ketua", "Panitia"}
	kegs   = []string{"HIMFEST", "Sosialisasi Kampus di Rembang", "Kegiatan rutin"}
	romawi = []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
)

var skema = []string{
	`CREATE TABLE IF NOT EXISTS surat(id INTEGER PRIMARY KEY AUTOINCREMENT, arah TEXT NOT NULL DEFAULT '', nomor TEXT NOT NULL DEFAULT '', perihal TEXT NOT NULL DEFAULT '', pihak TEXT NOT NULL DEFAULT '', jenis TEXT NOT NULL DEFAULT '', kegiatan TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '', isi TEXT NOT NULL DEFAULT '', berkas TEXT NOT NULL DEFAULT '', catatan TEXT NOT NULL DEFAULT '', disposisi TEXT NOT NULL DEFAULT '', ttd TEXT NOT NULL DEFAULT '', ttd_oleh TEXT NOT NULL DEFAULT '', ttd_waktu TEXT NOT NULL DEFAULT '', dibuat TEXT NOT NULL DEFAULT '', diubah TEXT NOT NULL DEFAULT '', balasan INTEGER NOT NULL DEFAULT 0, birokrasi INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_nomor ON surat(nomor) WHERE nomor <> ''`,
	`CREATE TABLE IF NOT EXISTS template(kode TEXT PRIMARY KEY, nama TEXT NOT NULL, isi TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS log(id INTEGER PRIMARY KEY AUTOINCREMENT, waktu TEXT NOT NULL, peran TEXT NOT NULL, aksi TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS pengguna(id INTEGER PRIMARY KEY AUTOINCREMENT, nama TEXT NOT NULL, peran TEXT NOT NULL UNIQUE)`,
	`CREATE TABLE IF NOT EXISTS nomor(id INTEGER PRIMARY KEY, terakhir INTEGER NOT NULL)`,
	`INSERT OR IGNORE INTO nomor(id, terakhir) VALUES(1, 0)`,
}

const kol = "id,arah,nomor,perihal,pihak,jenis,kegiatan,status,isi,berkas,catatan,disposisi,ttd,ttd_oleh,ttd_waktu,dibuat,diubah,balasan,birokrasi,deleted"
const kolBaru = "arah,nomor,perihal,pihak,jenis,kegiatan,status,isi,berkas,catatan,disposisi,ttd,ttd_oleh,ttd_waktu,dibuat,diubah,balasan,birokrasi,deleted"

func tf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
func pindai(sc interface{ Scan(...any) error }) (*Surat, error) {
	s := &Surat{}
	var tw, dbt, du string
	var ba, bi, de int
	err := sc.Scan(&s.ID, &s.Arah, &s.Nomor, &s.Perihal, &s.Pihak, &s.Jenis, &s.Kegiatan, &s.Status, &s.Isi, &s.Berkas,
		&s.Catatan, &s.Disposisi, &s.TTD, &s.TTDOleh, &tw, &dbt, &du, &ba, &bi, &de)
	s.TTDWaktu, _ = time.Parse(time.RFC3339, tw)
	s.Dibuat, _ = time.Parse(time.RFC3339, dbt)
	s.Diubah, _ = time.Parse(time.RFC3339, du)
	s.Balasan, s.Birokrasi, s.Deleted = ba == 1, bi == 1, de == 1
	return s, err
}
func ambil(where string, args ...any) []*Surat {
	rs, err := DB.Query("SELECT "+kol+" FROM surat WHERE "+where+" ORDER BY id DESC", args...)
	if err != nil {
		log.Println(err)
		return nil
	}
	defer rs.Close()
	var out []*Surat
	for rs.Next() {
		if s, err := pindai(rs); err == nil {
			out = append(out, s)
		}
	}
	return out
}
func satu(id int) *Surat {
	if l := ambil("id=?", id); len(l) > 0 {
		return l[0]
	}
	return nil
}
func masukkan(s *Surat) (int, error) {
	res, err := DB.Exec("INSERT INTO surat("+kolBaru+") VALUES("+strings.Repeat("?,", 18)+"?)",
		s.Arah, s.Nomor, s.Perihal, s.Pihak, s.Jenis, s.Kegiatan, s.Status, s.Isi, s.Berkas, s.Catatan, s.Disposisi,
		s.TTD, s.TTDOleh, tf(s.TTDWaktu), tf(s.Dibuat), tf(s.Diubah), b2i(s.Balasan), b2i(s.Birokrasi), b2i(s.Deleted))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}
func catat(u, a string) {
	DB.Exec("INSERT INTO log(waktu,peran,aksi) VALUES(?,?,?)", time.Now().Format(time.RFC3339), u, a)
}
func daftarLog() []Log {
	var out []Log
	rs, err := DB.Query("SELECT waktu,peran,aksi FROM log ORDER BY id DESC LIMIT 100")
	if err != nil {
		return nil
	}
	defer rs.Close()
	for rs.Next() {
		var w string
		var l Log
		if rs.Scan(&w, &l.U, &l.A) == nil {
			l.T, _ = time.Parse(time.RFC3339, w)
			out = append(out, l)
		}
	}
	return out
}
func daftarTpl() []Tpl {
	var out []Tpl
	rs, err := DB.Query("SELECT kode,nama,isi FROM template ORDER BY kode")
	if err != nil {
		return nil
	}
	defer rs.Close()
	for rs.Next() {
		var t Tpl
		if rs.Scan(&t.Kode, &t.Nama, &t.Isi) == nil {
			out = append(out, t)
		}
	}
	return out
}

func (s *Surat) Tgl() string    { return s.Dibuat.Format("02-01-2006") }
func (s *Surat) TTDTgl() string { return s.TTDWaktu.Format("02-01-2006 15:04") }
func (s *Surat) Menunggu() bool {
	return s.Arah == "keluar" && !s.Deleted && (s.Status == "Diajukan" || s.Status == "Disetujui" || s.Status == "Revisi")
}
func (s *Surat) Batas() time.Duration {
	if s.Birokrasi {
		return 48 * time.Hour
	}
	return 2 * time.Hour
}
func (s *Surat) BatasTeks() string {
	if s.Birokrasi {
		return "48 jam"
	}
	return "2 jam"
}
func (s *Surat) Telat() bool { return s.Menunggu() && time.Since(s.Diubah) > s.Batas() }
func (s *Surat) Tunggu() string {
	d := time.Since(s.Diubah)
	if d < time.Hour {
		return fmt.Sprintf("%d menit", int(d.Minutes()))
	}
	return fmt.Sprintf("%d jam", int(d.Hours()))
}
func (s *Surat) hitung() string {
	h := sha256.Sum256([]byte(s.Nomor + "|" + s.Perihal + "|" + s.Isi + "|" + s.TTDOleh + "|" + s.TTDWaktu.Format(time.RFC3339)))
	return "TTD-" + strings.ToUpper(hex.EncodeToString(h[:5]))
}

func (r Row) BisaUbah() bool {
	return r.Arah == "keluar" && (r.Status == "Draf" || r.Status == "Revisi") && r.Role != "Ketua" && !r.Deleted
}
func (r Row) Opsi() []Opsi {
	var o []Opsi
	s, p := r.Surat, r.Role
	add := func(k, l string) { o = append(o, Opsi{k, l}) }
	if s.Deleted {
		if p == "Sekretaris" {
			add("pulihkan", "Pulihkan")
		}
		return o
	}
	if s.Arah == "keluar" {
		switch s.Status {
		case "Draf", "Revisi":
			if p != "Ketua" {
				add("ajukan", "Ajukan ke Ketua")
			}
		case "Diajukan":
			if p == "Ketua" {
				add("setujui", "Setujui & beri nomor")
				add("revisi", "Minta revisi")
			}
		case "Disetujui":
			if p == "Ketua" {
				add("ttd", "Tanda tangani")
			}
		case "Ditandatangani":
			if p == "Sekretaris" {
				add("kirim", "Tandai terkirim")
			}
		case "Terkirim":
			if p != "Panitia" {
				add("balasan", "Ubah status balasan")
			}
		}
	} else {
		switch s.Status {
		case "Baru":
			if p == "Ketua" {
				add("disposisi", "Disposisi")
			}
		case "Didisposisi":
			if p != "Panitia" {
				add("selesai", "Tandai selesai")
			}
		}
	}
	if p == "Sekretaris" {
		add("hapus", "Pindah ke sampah")
	}
	return o
}
func izin(role string, s *Surat, k string) bool {
	for _, o := range (Row{s, role}).Opsi() {
		if o.Kode == k {
			return true
		}
	}
	return false
}

func seed() {
	var n int
	DB.QueryRow("SELECT COUNT(*) FROM pengguna").Scan(&n)
	if n == 0 {
		for _, p := range [][2]string{{"Sekretaris HIMARU", "Sekretaris"}, {"Ketua Umum HIMARU", "Ketua"}, {"Panitia HIMFEST", "Panitia"}} {
			DB.Exec("INSERT INTO pengguna(nama,peran) VALUES(?,?)", p[0], p[1])
		}
	}
	DB.QueryRow("SELECT COUNT(*) FROM template").Scan(&n)
	if n == 0 {
		for _, t := range []Tpl{
			{"SPN", "Permohonan sponsor", "Yth. (tujuan)\n\nDengan hormat,\nHIMARU akan menyelenggarakan (kegiatan). Sehubungan dengan itu kami memohon kesediaan Bapak/Ibu menjadi sponsor. Proposal terlampir.\n\nDemikian surat ini kami sampaikan. Terima kasih."},
			{"UND", "Undangan", "Yth. (tujuan)\n\nDengan hormat,\nKami mengundang Bapak/Ibu pada (kegiatan) yang diselenggarakan HIMARU. Waktu dan tempat: (isi).\n\nDemikian undangan ini kami sampaikan. Terima kasih."},
			{"PMH", "Permohonan izin/kegiatan", "Yth. (tujuan)\n\nDengan hormat,\nKami memohon izin dan dukungan untuk pelaksanaan (kegiatan). Rincian terlampir.\n\nDemikian permohonan ini kami sampaikan. Terima kasih."},
			{"KET", "Surat keterangan", "Yang bertanda tangan di bawah ini menerangkan bahwa (nama) adalah anggota aktif HIMARU dan terlibat dalam (kegiatan).\n\nDemikian surat keterangan ini dibuat untuk dipergunakan sebagaimana mestinya."},
		} {
			DB.Exec("INSERT OR IGNORE INTO template(kode,nama,isi) VALUES(?,?,?)", t.Kode, t.Nama, t.Isi)
		}
	}
	DB.QueryRow("SELECT COUNT(*) FROM surat").Scan(&n)
	if n > 0 {
		return
	}
	now := time.Now()
	h := func(j int) time.Time { return now.Add(-time.Duration(j) * time.Hour) }
	isi := "Yth. (tujuan)\n\nDengan hormat,\nHIMARU akan menyelenggarakan (kegiatan). Kami memohon kesediaan Bapak/Ibu untuk mendukung kegiatan tersebut.\n\nDemikian surat ini kami sampaikan. Terima kasih."
	for _, s := range []*Surat{
		{Arah: "keluar", Nomor: "001/SPN/HIMARU/X/2026", Perihal: "Permohonan sponsor HIMFEST", Pihak: "PT Rembang Jaya", Jenis: "SPN", Kegiatan: "HIMFEST", Status: "Terkirim", Isi: isi, TTDOleh: "Ketua", TTDWaktu: h(700), Dibuat: h(720), Diubah: h(700)},
		{Arah: "keluar", Nomor: "002/UND/HIMARU/XI/2026", Perihal: "Undangan media partner HIMFEST", Pihak: "Radio Kampus UNNES", Jenis: "UND", Kegiatan: "HIMFEST", Status: "Terkirim", Balasan: true, Isi: isi, TTDOleh: "Ketua", TTDWaktu: h(280), Dibuat: h(290), Diubah: h(280)},
		{Arah: "keluar", Perihal: "Izin sosialisasi kampus di Rembang", Pihak: "Dinas Pendidikan Kab. Rembang", Jenis: "PMH", Kegiatan: "Sosialisasi Kampus di Rembang", Status: "Diajukan", Isi: isi, Dibuat: h(6), Diubah: h(5)},
		{Arah: "keluar", Perihal: "Permohonan izin lokasi HIMFEST", Pihak: "Kecamatan Rembang", Jenis: "PMH", Kegiatan: "HIMFEST", Status: "Diajukan", Birokrasi: true, Isi: isi, Dibuat: h(22), Diubah: h(20)},
		{Arah: "masuk", Perihal: "Undangan rapat koordinasi ormawa", Pihak: "Biro Kemahasiswaan UNNES", Kegiatan: "Kegiatan rutin", Status: "Baru", Dibuat: h(30), Diubah: h(30)},
		{Arah: "masuk", Perihal: "Tanggapan proposal HIMFEST", Pihak: "Sponsor Kopi Pesisir", Kegiatan: "HIMFEST", Status: "Didisposisi", Disposisi: "KESMA", Dibuat: h(200), Diubah: h(190)},
	} {
		if s.TTDOleh != "" {
			s.TTD = s.hitung()
		}
		masukkan(s)
	}
	DB.Exec("UPDATE nomor SET terakhir=2 WHERE id=1")
}

func peran(r *http.Request) string {
	if c, err := r.Cookie("peran"); err == nil {
		for _, x := range roles {
			if x == c.Value {
				return x
			}
		}
	}
	return "Sekretaris"
}
func back(w http.ResponseWriter, r *http.Request, def string) {
	if u, err := url.Parse(r.Referer()); err == nil && strings.HasPrefix(u.Path, "/") {
		http.Redirect(w, r, u.Path, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, def, http.StatusSeeOther)
}
func stat() Stat {
	var st Stat
	nums := map[int]int{}
	for _, s := range ambil("1=1") {
		if s.Nomor != "" {
			var n int
			fmt.Sscanf(s.Nomor, "%d", &n)
			nums[n]++
			st.Terbit++
		}
		if s.Deleted {
			st.Sampah++
			continue
		}
		st.Total++
		if s.Arah == "masuk" && s.Status == "Baru" {
			st.BelumDisposisi++
		}
		if s.Arah == "keluar" && (s.Status == "Diajukan" || s.Status == "Disetujui") {
			st.BelumTTD++
		}
		if s.Telat() {
			st.Telat++
		}
		if s.Arah == "keluar" && s.Status == "Terkirim" && !s.Balasan {
			st.MenungguBalasan++
		}
	}
	for _, c := range nums {
		if c > 1 {
			st.Ganda++
		}
	}
	DB.QueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&st.Terakhir)
	DB.QueryRow("SELECT COUNT(*) FROM template").Scan(&st.Templat)
	st.Terlewat = st.Terakhir - len(nums)
	return st
}
func baris(role string, l []*Surat) []Row {
	var out []Row
	for _, s := range l {
		out = append(out, Row{s, role})
	}
	return out
}
func render(w http.ResponseWriter, r *http.Request, page string, p Page) {
	p.Role, p.Roles, p.Kegs, p.St = peran(r), roles, kegs, stat()
	p.Tpls, p.Logs = daftarTpl(), daftarLog()
	t, err := template.ParseFiles("templates/layout.html", "templates/header.html", "templates/sidebar.html",
		"templates/footer.html", "templates/aksi.html", "templates/"+page+".html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := t.ExecuteTemplate(w, "layout", p); err != nil {
		log.Println(err)
	}
}
func daftar(page, title, active, arah string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, keg := r.URL.Query().Get("q"), r.URL.Query().Get("kegiatan")
		l := ambil("deleted=0 AND (?='' OR arah=?) AND (?='' OR kegiatan=?) AND (nomor||' '||perihal||' '||pihak) LIKE ?",
			arah, arah, keg, keg, "%"+q+"%")
		render(w, r, page, Page{Title: title, Active: active, Q: q, Kegiatan: keg, Rows: baris(peran(r), l)})
	}
}

func formH(w http.ResponseWriter, r *http.Request) {
	f := Surat{Arah: "keluar", Jenis: "UND", Kegiatan: kegs[0]}
	if r.URL.Query().Get("arah") == "masuk" {
		f.Arah = "masuk"
	}
	if id, _ := strconv.Atoi(r.URL.Query().Get("id")); id > 0 {
		if s := satu(id); s != nil {
			f = *s
		}
	}
	if k := r.URL.Query().Get("tpl"); k != "" {
		for _, t := range daftarTpl() {
			if t.Kode == k {
				f.Jenis, f.Isi = k, t.Isi
			}
		}
	}
	render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Form: f})
}
func simpanH(w http.ResponseWriter, r *http.Request) {
	role := peran(r)
	r.ParseMultipartForm(8 << 20)
	f := Surat{Arah: r.FormValue("arah"), Perihal: strings.TrimSpace(r.FormValue("perihal")), Pihak: strings.TrimSpace(r.FormValue("pihak")),
		Jenis: r.FormValue("jenis"), Kegiatan: r.FormValue("kegiatan"), Isi: r.FormValue("isi"), Birokrasi: r.FormValue("birokrasi") == "on"}
	f.ID, _ = strconv.Atoi(r.FormValue("id"))
	if f.Arah != "masuk" {
		f.Arah = "keluar"
	}
	if !((f.Arah == "masuk" && role == "Sekretaris") || (f.Arah == "keluar" && role != "Ketua")) {
		http.Error(w, "Peran Anda tidak boleh melakukan ini", http.StatusForbidden)
		return
	}
	if f.Perihal == "" || f.Pihak == "" {
		render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Perihal dan pihak surat wajib diisi.", Form: f})
		return
	}
	now := time.Now()
	id, boleh := f.ID, false
	if old := satu(f.ID); old == nil {
		f.Status = "Draf"
		if f.Arah == "masuk" {
			f.Status = "Baru"
		}
		f.Dibuat, f.Diubah = now, now
		var err error
		if id, err = masukkan(&f); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		boleh = true
		catat(role, "Membuat surat "+f.Arah+": "+f.Perihal)
	} else if (Row{old, role}).BisaUbah() {
		DB.Exec("UPDATE surat SET perihal=?,pihak=?,jenis=?,kegiatan=?,isi=?,birokrasi=?,diubah=? WHERE id=?",
			f.Perihal, f.Pihak, f.Jenis, f.Kegiatan, f.Isi, b2i(f.Birokrasi), now.Format(time.RFC3339), id)
		boleh = true
		catat(role, "Mengubah draf: "+f.Perihal)
	}
	if file, hdr, err := r.FormFile("berkas"); err == nil && boleh {
		defer file.Close()
		os.MkdirAll("uploads", 0o755)
		nama := fmt.Sprintf("%d_%s", id, filepath.Base(hdr.Filename))
		if out, err := os.Create(filepath.Join("uploads", nama)); err == nil {
			io.Copy(out, file)
			out.Close()
			DB.Exec("UPDATE surat SET berkas=? WHERE id=?", nama, id)
			catat(role, "Mengunggah berkas: "+nama)
		}
	}
	if f.Arah == "masuk" {
		http.Redirect(w, r, "/masuk", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/surat", http.StatusSeeOther)
}
func setujui(id int, jenis string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now()
	var seq int
	if _, err = tx.Exec("UPDATE nomor SET terakhir=terakhir+1 WHERE id=1"); err != nil {
		return err
	}
	if err = tx.QueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&seq); err != nil {
		return err
	}
	no := fmt.Sprintf("%03d/%s/HIMARU/%s/%d", seq, jenis, romawi[now.Month()-1], now.Year())
	res, err := tx.Exec("UPDATE surat SET nomor=?,status='Disetujui',diubah=? WHERE id=? AND status='Diajukan'", no, now.Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("surat sudah diproses")
	}
	return tx.Commit()
}
func aksiH(w http.ResponseWriter, r *http.Request) {
	role := peran(r)
	id, _ := strconv.Atoi(r.FormValue("id"))
	k := r.FormValue("aksi")
	s := satu(id)
	if r.Method != http.MethodPost || s == nil || !izin(role, s, k) {
		http.Error(w, "Aksi tidak diizinkan untuk peran Anda", http.StatusForbidden)
		return
	}
	now := time.Now()
	n := now.Format(time.RFC3339)
	var err error
	switch k {
	case "ajukan":
		_, err = DB.Exec("UPDATE surat SET status='Diajukan',diubah=? WHERE id=?", n, id)
	case "revisi":
		_, err = DB.Exec("UPDATE surat SET status='Revisi',catatan=?,diubah=? WHERE id=?", r.FormValue("catatan"), n, id)
	case "setujui":
		err = setujui(id, s.Jenis)
	case "ttd":
		s.TTDOleh, s.TTDWaktu = role, now
		_, err = DB.Exec("UPDATE surat SET status='Ditandatangani',ttd_oleh=?,ttd_waktu=?,ttd=?,diubah=? WHERE id=? AND status='Disetujui'",
			role, n, s.hitung(), n, id)
	case "kirim":
		_, err = DB.Exec("UPDATE surat SET status='Terkirim',diubah=? WHERE id=?", n, id)
	case "balasan":
		_, err = DB.Exec("UPDATE surat SET balasan=1-balasan WHERE id=?", id)
	case "disposisi":
		_, err = DB.Exec("UPDATE surat SET status='Didisposisi',disposisi=?,diubah=? WHERE id=?", r.FormValue("divisi"), n, id)
	case "selesai":
		_, err = DB.Exec("UPDATE surat SET status='Selesai',diubah=? WHERE id=?", n, id)
	case "hapus":
		_, err = DB.Exec("UPDATE surat SET deleted=1 WHERE id=?", id)
	case "pulihkan":
		_, err = DB.Exec("UPDATE surat SET deleted=0 WHERE id=?", id)
	}
	if err != nil {
		http.Error(w, "Gagal: "+err.Error(), http.StatusConflict)
		return
	}
	catat(role, k+": "+s.Perihal)
	back(w, r, "/ringkasan")
}
func tplH(w http.ResponseWriter, r *http.Request) {
	role := peran(r)
	k := strings.ToUpper(strings.TrimSpace(r.FormValue("kode")))
	if r.Method == http.MethodPost && role != "Panitia" && k != "" && r.FormValue("nama") != "" {
		DB.Exec("INSERT INTO template(kode,nama,isi) VALUES(?,?,?) ON CONFLICT(kode) DO UPDATE SET nama=excluded.nama,isi=excluded.isi",
			k, r.FormValue("nama"), r.FormValue("isi"))
		catat(role, "Menyimpan template "+k)
	}
	http.Redirect(w, r, "/template", http.StatusSeeOther)
}
func verif(w http.ResponseWriter, r *http.Request) {
	k := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("kode")))
	p := Page{Title: "Verifikasi tanda tangan", Active: "verif", Kode: k}
	if k != "" {
		h := &Hasil{}
		if l := ambil("ttd=?", k); len(l) > 0 {
			h.Ada, h.S, h.Valid = true, l[0], l[0].hitung() == l[0].TTD
		}
		p.Hasil = h
	}
	render(w, r, "verifikasi", p)
}
func ekspor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=rekap-surat.csv")
	c := csv.NewWriter(w)
	c.Write([]string{"Nomor", "Arah", "Perihal", "Pihak", "Kegiatan", "Status", "TTD", "Tanggal", "Berkas"})
	for _, s := range ambil("deleted=0") {
		c.Write([]string{s.Nomor, s.Arah, s.Perihal, s.Pihak, s.Kegiatan, s.Status, s.TTD, s.Tgl(), s.Berkas})
	}
	c.Flush()
}

func main() {
	var err error
	DB, err = sql.Open("sqlite", "file:persuratan.db?_pragma=busy_timeout(5000)")
	if err != nil {
		log.Fatal(err)
	}
	DB.SetMaxOpenConns(1)
	for _, q := range skema {
		if _, err := DB.Exec(q); err != nil {
			log.Fatal(err)
		}
	}
	seed()
	if rs, err := DB.Query("SELECT peran FROM pengguna ORDER BY id"); err == nil {
		var l []string
		for rs.Next() {
			var p string
			if rs.Scan(&p) == nil {
				l = append(l, p)
			}
		}
		rs.Close()
		if len(l) > 0 {
			roles = l
		}
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/ringkasan", http.StatusSeeOther)
	})
	http.HandleFunc("/ringkasan", func(w http.ResponseWriter, r *http.Request) {
		var l []*Surat
		for _, s := range ambil("deleted=0") {
			if s.Telat() || (s.Arah == "masuk" && s.Status == "Baru") ||
				(s.Arah == "keluar" && (s.Status == "Diajukan" || s.Status == "Disetujui")) {
				l = append(l, s)
			}
		}
		render(w, r, "ringkasan", Page{Title: "Ringkasan", Active: "ringkasan", Rows: baris(peran(r), l)})
	})
	http.HandleFunc("/surat", daftar("produk", "Surat keluar", "surat", "keluar"))
	http.HandleFunc("/masuk", daftar("surat_masuk", "Surat masuk", "masuk", "masuk"))
	http.HandleFunc("/arsip", daftar("arsip", "Buku agenda dan arsip", "arsip", ""))
	http.HandleFunc("/sampah", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "produk_sampah", Page{Title: "Sampah (arsip terhapus)", Active: "sampah", Rows: baris(peran(r), ambil("deleted=1"))})
	})
	http.HandleFunc("/surat/form", formH)
	http.HandleFunc("/surat/simpan", simpanH)
	http.HandleFunc("/surat/aksi", aksiH)
	http.HandleFunc("/template", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "template", Page{Title: "Template dan serah terima", Active: "template"})
	})
	http.HandleFunc("/template/simpan", tplH)
	http.HandleFunc("/verifikasi", verif)
	http.HandleFunc("/log", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "log", Page{Title: "Riwayat aktivitas", Active: "log"})
	})
	http.HandleFunc("/ekspor.csv", ekspor)
	http.HandleFunc("/peran", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("r")
		for _, x := range roles {
			if x == v {
				http.SetCookie(w, &http.Cookie{Name: "peran", Value: v, Path: "/"})
			}
		}
		back(w, r, "/ringkasan")
	})
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	http.Handle("/berkas/", http.StripPrefix("/berkas/", http.FileServer(http.Dir("uploads"))))
	log.Println("Berjalan di http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

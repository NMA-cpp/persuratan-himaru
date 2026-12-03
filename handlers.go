package main

import (
	"bytes"
	"encoding/csv"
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
)

const (
	maxUploadSize   = 5 << 20 // 5 MB
	maxUploadMemory = 6 << 20 // 6 MB
)

var allowedExt = map[string]bool{
	".pdf":  true,
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".doc":  true,
	".docx": true,
}

func uploadDir() string {
	if d := os.Getenv("HIMARU_UPLOAD_DIR"); d != "" {
		return d
	}
	return "uploads"
}

func actorLabel(u *User) string {
	if u == nil {
		return "Sistem"
	}
	return fmt.Sprintf("%s (%s)", u.Nama, u.Peran)
}

func back(w http.ResponseWriter, r *http.Request, def string) {
	if u, err := url.Parse(r.Referer()); err == nil && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") {
		target := u.Path
		if u.RawQuery != "" {
			target += "?" + u.RawQuery
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, def, http.StatusSeeOther)
}

func bolehAksesSurat(u *User, s *Surat) bool {
	if u == nil || s == nil {
		return false
	}
	if s.Deleted && u.Peran != "Sekretaris" {
		return false
	}
	if u.Peran == "Panitia" && s.Arah == "keluar" && (s.Status == "Draf" || s.Status == "Revisi") && s.DibuatOlehID != u.ID {
		return false
	}
	return true
}

func baris(u *User, l []*Surat) []Row {
	var out []Row
	role, uid := "", 0
	if u != nil {
		role, uid = u.Peran, u.ID
	}
	for _, s := range l {
		out = append(out, Row{s, role, uid})
	}
	return out
}

func render(w http.ResponseWriter, r *http.Request, page string, p Page) {
	u := currentUser(r)
	if u != nil {
		p.User = u
		p.Role = u.Peran
	}
	p.CSRFToken = currentCSRF(r)
	p.IsPostgres = isPostgres()
	p.Roles, p.Kegs, p.Tahuns = roles, kegs, daftarTahun()
	p.St = stat(p.Bulan, p.Tahun)
	p.Tpls, p.Logs = daftarTpl(), daftarLog()

	t, err := template.ParseFiles(
		"templates/layout.html",
		"templates/header.html",
		"templates/sidebar.html",
		"templates/footer.html",
		"templates/aksi.html",
		"templates/"+page+".html",
	)
	if err != nil {
		log.Println("parse template:", err)
		http.Error(w, "Terjadi kesalahan saat memuat halaman.", http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(w, "layout", p); err != nil {
		log.Println("execute template:", err)
	}
}

func ringkasanH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	bulan := r.URL.Query().Get("bulan")
	tahun := r.URL.Query().Get("tahun")
	var l []*Surat
	for _, s := range ambil("deleted=0") {
		if !bolehAksesSurat(u, s) || !cocokPeriode(s.Dibuat, bulan, tahun) {
			continue
		}
		if s.Telat() || (s.Arah == "masuk" && s.Status == "Baru") ||
			(s.Arah == "keluar" && (s.Status == "Diajukan" || s.Status == "Disetujui")) {
			l = append(l, s)
		}
	}
	render(w, r, "ringkasan", Page{
		Title:  "Ringkasan",
		Active: "ringkasan",
		Bulan:  bulan,
		Tahun:  tahun,
		Rows:   baris(u, l),
	})
}

func daftar(page, title, active, arah string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		keg := r.URL.Query().Get("kegiatan")
		bulan := r.URL.Query().Get("bulan")
		tahun := r.URL.Query().Get("tahun")
		conds := []string{"deleted=0"}
		var args []any
		if arah != "" {
			conds = append(conds, "arah=?")
			args = append(args, arah)
		}
		if keg != "" {
			conds = append(conds, "kegiatan=?")
			args = append(args, keg)
		}
		if q != "" {
			if isPostgres() {
				conds = append(conds, "(nomor||' '||perihal||' '||pihak) ILIKE ?")
			} else {
				conds = append(conds, "(nomor||' '||perihal||' '||pihak) LIKE ?")
			}
			args = append(args, "%"+q+"%")
		}
		all := ambil(strings.Join(conds, " AND "), args...)
		var l []*Surat
		for _, s := range all {
			if bolehAksesSurat(u, s) && cocokPeriode(s.Dibuat, bulan, tahun) {
				l = append(l, s)
			}
		}
		render(w, r, page, Page{
			Title:    title,
			Active:   active,
			Q:        q,
			Kegiatan: keg,
			Bulan:    bulan,
			Tahun:    tahun,
			Rows:     baris(u, l),
		})
	}
}

func sampahH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	render(w, r, "produk_sampah", Page{
		Title:  "Sampah (arsip terhapus)",
		Active: "sampah",
		Rows:   baris(u, ambil("deleted=1")),
	})
}

func detailH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	s := satu(id)
	if s == nil {
		http.NotFound(w, r)
		return
	}
	if s.Deleted && u.Peran != "Sekretaris" {
		http.Error(w, "Arsip terhapus hanya dapat dilihat oleh Sekretaris.", http.StatusForbidden)
		return
	}
	if !bolehAksesSurat(u, s) {
		http.Error(w, "Anda tidak memiliki izin melihat draf atau revisi milik pengaju lain.", http.StatusForbidden)
		return
	}
	row := &Row{s, u.Peran, u.ID}
	render(w, r, "detail", Page{
		Title:    "Detail surat",
		Active:   "surat",
		Detail:   row,
		Riwayats: daftarRiwayat(id),
	})
}

func formH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	f := Surat{Arah: "keluar", Jenis: "UMM", Kegiatan: kegs[0]}
	if r.URL.Query().Get("arah") == "masuk" {
		f.Arah = "masuk"
	}
	if id, _ := strconv.Atoi(r.URL.Query().Get("id")); id > 0 {
		s := satu(id)
		if s == nil {
			http.NotFound(w, r)
			return
		}
		if !(Row{s, u.Peran, u.ID}).BisaUbah() {
			http.Error(w, "Anda tidak memiliki izin mengubah surat ini.", http.StatusForbidden)
			return
		}
		f = *s
	} else {
		if (f.Arah == "masuk" && u.Peran != "Sekretaris") || (f.Arah == "keluar" && u.Peran == "Ketua") {
			http.Error(w, "Peran Anda tidak diizinkan membuat surat jenis ini.", http.StatusForbidden)
			return
		}
	}
	if k := r.URL.Query().Get("tpl"); k != "" {
		for _, t := range daftarTpl() {
			if t.Kode == k {
				f.Jenis, f.Isi, f.TemplateKode = k, t.Isi, k
			}
		}
	}
	render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Form: f})
}

type preparedUpload struct {
	ext  string
	data []byte
}

func prepareUpload(r *http.Request) (*preparedUpload, error) {
	file, hdr, err := r.FormFile("berkas")
	if err == http.ErrMissingFile || err == http.ErrNotMultipart {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("berkas gagal dibaca")
	}
	defer file.Close()

	if hdr.Size > maxUploadSize {
		return nil, fmt.Errorf("ukuran berkas melebihi batas maksimal 5 MB")
	}
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	if !allowedExt[ext] {
		return nil, fmt.Errorf("jenis berkas tidak diizinkan (gunakan PDF, JPG, PNG, DOC, atau DOCX)")
	}

	limited := io.LimitReader(file, maxUploadSize+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca isi berkas")
	}
	if int64(len(data)) > maxUploadSize {
		return nil, fmt.Errorf("ukuran berkas melebihi batas maksimal 5 MB")
	}
	n := len(data)
	if n > 512 {
		n = 512
	}
	mime := http.DetectContentType(data[:n])
	if strings.HasPrefix(mime, "text/html") || strings.Contains(mime, "javascript") || strings.Contains(mime, "executable") {
		return nil, fmt.Errorf("isi berkas tidak valid atau berisiko")
	}
	return &preparedUpload{ext: ext, data: data}, nil
}

func writePreparedUpload(id int, up *preparedUpload) (string, error) {
	rnd, err := randomToken(4)
	if err != nil {
		return "", fmt.Errorf("gagal membuat nama berkas")
	}
	nama := fmt.Sprintf("%d_%d_%s%s", id, time.Now().Unix(), rnd, up.ext)
	if err := activeStorage().Save(nama, up.data, contentTypeForExt(up.ext, up.data)); err != nil {
		return "", fmt.Errorf("gagal menyimpan berkas: %w", err)
	}
	return nama, nil
}

func validJenis(kode string) bool {
	for _, t := range daftarTpl() {
		if t.Kode == kode {
			return true
		}
	}
	return false
}

func simpanH(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	u := currentUser(r)
	role := u.Peran

	f := Surat{
		Arah:                 r.FormValue("arah"),
		Perihal:              strings.TrimSpace(r.FormValue("perihal")),
		Pihak:                strings.TrimSpace(r.FormValue("pihak")),
		Jenis:                strings.TrimSpace(r.FormValue("jenis")),
		Kegiatan:             strings.TrimSpace(r.FormValue("kegiatan")),
		Isi:                  r.FormValue("isi"),
		Birokrasi:            r.FormValue("birokrasi") == "on",
		AlamatTujuan:         strings.TrimSpace(r.FormValue("alamat_tujuan")),
		TanggalKegiatan:      strings.TrimSpace(r.FormValue("tanggal_kegiatan")),
		TempatKegiatan:       strings.TrimSpace(r.FormValue("tempat_kegiatan")),
		NamaPenandatangan:    strings.TrimSpace(r.FormValue("nama_penandatangan")),
		JabatanPenandatangan: strings.TrimSpace(r.FormValue("jabatan_penandatangan")),
	}
	buatDocx := r.FormValue("buat_docx") == "on" || r.FormValue("buat_docx") == "1"
	f.ID, _ = strconv.Atoi(r.FormValue("id"))
	if f.Arah != "masuk" {
		f.Arah = "keluar"
	}
	if !((f.Arah == "masuk" && role == "Sekretaris") || (f.Arah == "keluar" && role != "Ketua")) {
		http.Error(w, "Peran Anda tidak boleh melakukan ini.", http.StatusForbidden)
		return
	}
	if f.Perihal == "" || f.Pihak == "" {
		w.WriteHeader(http.StatusBadRequest)
		render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Perihal dan pihak surat wajib diisi.", Form: f})
		return
	}
	if f.Arah == "keluar" && !validJenis(f.Jenis) {
		w.WriteHeader(http.StatusBadRequest)
		render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Jenis surat wajib dipilih dan harus valid.", Form: f})
		return
	}

	now := time.Now()
	id := f.ID
	old := satu(f.ID)
	if old != nil {
		f.Berkas = old.Berkas
		if !(Row{old, role, u.ID}).BisaUbah() {
			http.Error(w, "Surat ini tidak dapat diubah oleh peran Anda atau status saat ini.", http.StatusForbidden)
			return
		}
	}

	// Validate uploaded attachment and DOCX template BEFORE inserting/updating database rows.
	up, err := prepareUpload(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Lampiran tidak valid: " + err.Error(), Form: f})
		return
	}
	if up == nil && buatDocx && f.Arah == "keluar" {
		if err := ensureDummyDocxTemplates(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Gagal menyiapkan template DOCX.", Form: f})
			return
		}
		tplPath := filepath.Join(docxTemplateDir(), strings.ToUpper(f.Jenis)+".docx")
		if _, err := os.Stat(tplPath); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: fmt.Sprintf("Template DOCX khusus untuk kode %q belum tersedia. Unggah berkas sendiri atau matikan opsi buat DOCX.", f.Jenis), Form: f})
			return
		}
	}

	if old == nil {
		f.Status = "Draf"
		if f.Arah == "masuk" {
			f.Status = "Baru"
		}
		f.Dibuat, f.Diubah = now, now
		f.DibuatOlehID, f.DibuatOlehNama = u.ID, u.Nama
		f.BalasanStatus = "tidak_perlu"
		if id, err = masukkan(&f); err != nil {
			log.Println("insert surat:", err)
			http.Error(w, "Gagal menyimpan surat.", http.StatusInternalServerError)
			return
		}
		f.ID = id
		catat(actorLabel(u), "Membuat surat "+f.Arah+": "+f.Perihal)
		catatRiwayat(id, "", f.Status, u, "Membuat surat "+f.Arah)
	} else {
		f.Nomor = old.Nomor
		f.Dibuat = old.Dibuat
		if _, err := dbExec(
			`UPDATE surat SET perihal=?,pihak=?,jenis=?,kegiatan=?,isi=?,birokrasi=?,
			 alamat_tujuan=?,tanggal_kegiatan=?,tempat_kegiatan=?,nama_penandatangan=?,jabatan_penandatangan=?,diubah=? WHERE id=?`,
			f.Perihal, f.Pihak, f.Jenis, f.Kegiatan, f.Isi, b2i(f.Birokrasi),
			f.AlamatTujuan, f.TanggalKegiatan, f.TempatKegiatan, f.NamaPenandatangan, f.JabatanPenandatangan,
			now.Format(time.RFC3339), id,
		); err != nil {
			log.Println("update surat:", err)
			http.Error(w, "Gagal memperbarui surat.", http.StatusInternalServerError)
			return
		}
		catat(actorLabel(u), "Mengubah surat: "+f.Perihal)
		catatRiwayat(id, old.Status, old.Status, u, "Memperbarui data surat")
	}

	// Save new file first before removing old file.
	var newBerkas, newPreview, tplKode, tplVersi string
	if up != nil {
		nama, err := writePreparedUpload(id, up)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Surat tersimpan, namun lampiran gagal disimpan: " + err.Error(), Form: f})
			return
		}
		newBerkas = nama
		if up.ext == ".docx" {
			if pdf, perr := convertDocxToPDF(nama); perr == nil {
				newPreview = pdf
			} else {
				log.Printf("PERINGATAN: konversi PDF preview gagal untuk %s: %v", nama, perr)
			}
		}
	} else if buatDocx && f.Arah == "keluar" {
		docxName, versi, err := generateDocxForSurat(&f, f.Jenis)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			render(w, r, "produk_form", Page{Title: "Form surat", Active: "form", Err: "Surat tersimpan, namun gagal membuat DOCX: " + err.Error(), Form: f})
			return
		}
		newBerkas = docxName
		tplKode = f.Jenis
		tplVersi = versi
		if pdf, perr := convertDocxToPDF(docxName); perr == nil {
			newPreview = pdf
		} else {
			log.Printf("PERINGATAN: konversi PDF preview gagal untuk %s: %v", docxName, perr)
		}
	}

	if newBerkas != "" {
		if _, err := dbExec(
			"UPDATE surat SET berkas=?, berkas_preview=?, template_kode=COALESCE(NULLIF(?, ''), template_kode), template_versi=COALESCE(NULLIF(?, ''), template_versi) WHERE id=?",
			newBerkas, newPreview, tplKode, tplVersi, id,
		); err != nil {
			_ = activeStorage().Delete(newBerkas)
			if newPreview != "" {
				_ = activeStorage().Delete(newPreview)
			}
			log.Println("update berkas:", err)
			http.Error(w, "Gagal menyimpan referensi berkas.", http.StatusInternalServerError)
			return
		}
		// Safe replacement: remove old files only after DB update succeeds
		if old != nil {
			if old.Berkas != "" && old.Berkas != newBerkas {
				_ = activeStorage().Delete(filepath.Base(old.Berkas))
			}
			if old.BerkasPreview != "" && old.BerkasPreview != newPreview {
				_ = activeStorage().Delete(filepath.Base(old.BerkasPreview))
			}
		}
		catat(actorLabel(u), "Menyimpan berkas: "+newBerkas)
	}

	http.Redirect(w, r, fmt.Sprintf("/surat/detail?id=%d", id), http.StatusSeeOther)
}

func validDivisi(d string) bool {
	for _, x := range divisi {
		if x == d {
			return true
		}
	}
	return false
}

func validBalasanStatus(v string) bool {
	return v == "tidak_perlu" || v == "menunggu" || v == "sudah"
}

func nextBalasanStatus(cur string) string {
	switch cur {
	case "tidak_perlu":
		return "menunggu"
	case "menunggu":
		return "sudah"
	default:
		return "tidak_perlu"
	}
}

func aksiH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	role := u.Peran
	id, _ := strconv.Atoi(r.FormValue("id"))
	k := r.FormValue("aksi")
	s := satu(id)
	if r.Method != http.MethodPost || s == nil || !izin(role, u.ID, s, k) {
		http.Error(w, "Aksi tidak diizinkan untuk peran Anda.", http.StatusForbidden)
		return
	}

	now := time.Now()
	n := now.Format(time.RFC3339)
	statusLama := s.Status
	statusBaru := s.Status
	catatanRiwayat := ""
	var err error
	switch k {
	case "ajukan":
		statusBaru = "Diajukan"
		_, err = dbExec("UPDATE surat SET status='Diajukan',diubah=? WHERE id=?", n, id)
	case "revisi":
		catatan := strings.TrimSpace(r.FormValue("catatan"))
		if catatan == "" {
			http.Error(w, "Catatan revisi wajib diisi.", http.StatusBadRequest)
			return
		}
		statusBaru = "Revisi"
		catatanRiwayat = catatan
		_, err = dbExec("UPDATE surat SET status='Revisi',catatan=?,diubah=? WHERE id=?", catatan, n, id)
	case "setujui":
		statusBaru = "Disetujui"
		err = setujui(id, s.Jenis)
		if err == nil {
			if updated := satu(id); updated != nil {
				catatanRiwayat = "Nomor resmi: " + updated.Nomor
				if updated.TemplateKode != "" && updated.TTDOleh == "" {
					if newDocx, versi, gerr := generateDocxForSurat(updated, updated.TemplateKode); gerr == nil {
						var newPrev string
						if pdf, perr := convertDocxToPDF(newDocx); perr == nil {
							newPrev = pdf
						} else {
							log.Printf("PERINGATAN: konversi PDF preview gagal saat persetujuan %s: %v", newDocx, perr)
						}
						if _, uerr := dbExec(
							"UPDATE surat SET berkas_sebelumnya=?, berkas=?, berkas_preview=?, template_versi=? WHERE id=?",
							updated.Berkas, newDocx, newPrev, versi, id,
						); uerr != nil {
							log.Println("gagal update berkas pasca-persetujuan:", uerr)
							_ = activeStorage().Delete(newDocx)
							if newPrev != "" {
								_ = activeStorage().Delete(newPrev)
							}
						} else {
							catatanRiwayat += " (DOCX diperbarui dengan nomor resmi; versi sebelumnya dipertahankan)"
						}
					} else {
						log.Printf("PERINGATAN: regenerasi DOCX gagal saat persetujuan surat %d: %v", id, gerr)
					}
				}
			}
		}
	case "ttd":
		statusBaru = "Ditandatangani"
		s.TTDOleh, s.TTDWaktu = u.Nama, now
		_, err = dbExec("UPDATE surat SET status='Ditandatangani',ttd_oleh=?,ttd_waktu=?,ttd=?,diubah=? WHERE id=? AND status='Disetujui'",
			s.TTDOleh, n, s.hitung(), n, id)
	case "kirim":
		statusBaru = "Terkirim"
		_, err = dbExec("UPDATE surat SET status='Terkirim',diubah=? WHERE id=?", n, id)
	case "balasan":
		bs := strings.TrimSpace(r.FormValue("balasan_status"))
		if bs == "" {
			bs = nextBalasanStatus(s.BalasanStatus)
		} else if !validBalasanStatus(bs) {
			http.Error(w, "Status balasan tidak valid.", http.StatusBadRequest)
			return
		}
		catatanRiwayat = "Status balasan: " + bs
		_, err = dbExec("UPDATE surat SET balasan=?,balasan_status=?,diubah=? WHERE id=?", b2i(bs == "sudah"), bs, n, id)
	case "disposisi":
		div := r.FormValue("divisi")
		if !validDivisi(div) {
			http.Error(w, "Divisi disposisi tidak valid.", http.StatusBadRequest)
			return
		}
		statusBaru = "Didisposisi"
		catatanRiwayat = "Disposisi ke " + div
		_, err = dbExec("UPDATE surat SET status='Didisposisi',disposisi=?,diubah=? WHERE id=?", div, n, id)
	case "selesai":
		statusBaru = "Selesai"
		_, err = dbExec("UPDATE surat SET status='Selesai',diubah=? WHERE id=?", n, id)
	case "hapus":
		catatanRiwayat = "Dipindahkan ke sampah"
		_, err = dbExec("UPDATE surat SET deleted=1 WHERE id=?", id)
	case "pulihkan":
		catatanRiwayat = "Dipulihkan dari sampah"
		_, err = dbExec("UPDATE surat SET deleted=0 WHERE id=?", id)
	}
	if err != nil {
		log.Println("aksi error:", err)
		http.Error(w, "Gagal memproses aksi.", http.StatusConflict)
		return
	}
	catat(actorLabel(u), k+": "+s.Perihal)
	catatRiwayat(id, statusLama, statusBaru, u, catatanRiwayat)
	back(w, r, "/ringkasan")
}

func tplH(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	u := currentUser(r)
	k := strings.ToUpper(strings.TrimSpace(r.FormValue("kode")))
	nama := strings.TrimSpace(r.FormValue("nama"))
	isi := r.FormValue("isi")
	if k == "" || len(k) > 5 || nama == "" {
		http.Error(w, "Kode (maks 5 karakter) dan nama template wajib diisi.", http.StatusBadRequest)
		return
	}
	if _, err := dbExec(
		"INSERT INTO template(kode,nama,isi) VALUES(?,?,?) ON CONFLICT(kode) DO UPDATE SET nama=excluded.nama,isi=excluded.isi",
		k, nama, isi,
	); err != nil {
		log.Println("simpan template:", err)
		http.Error(w, "Gagal menyimpan template.", http.StatusInternalServerError)
		return
	}
	catat(actorLabel(u), "Menyimpan template "+k)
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

func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func ekspor(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=rekap-surat.csv")
	c := csv.NewWriter(w)
	c.Write([]string{"Nomor", "Arah", "Perihal", "Pihak", "Kegiatan", "Status", "Status Balasan", "TTD", "Tanggal", "Berkas"})
	for _, s := range ambil("deleted=0") {
		balasan := "-"
		if s.Arah == "keluar" && s.Status == "Terkirim" {
			balasan = s.BalasanLabel()
		}
		c.Write([]string{
			csvSafe(s.Nomor), csvSafe(s.Arah), csvSafe(s.Perihal), csvSafe(s.Pihak),
			csvSafe(s.Kegiatan), csvSafe(s.Status), csvSafe(balasan), csvSafe(s.TTD),
			csvSafe(s.Tgl()), csvSafe(s.Berkas),
		})
	}
	c.Flush()
	catat(actorLabel(u), "Mengunduh rekap arsip CSV")
}

func berkasH(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	rawName := strings.TrimPrefix(r.URL.Path, "/berkas/")
	name := filepath.Base(rawName)
	if name == "" || name == "." || name == ".." || name != rawName {
		http.NotFound(w, r)
		return
	}
	var id int
	err := dbQueryRow(
		"SELECT id FROM surat WHERE berkas=? OR berkas_preview=? OR berkas_sebelumnya=? LIMIT 1",
		name, name, name,
	).Scan(&id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s := satu(id)
	if !bolehAksesSurat(u, s) {
		http.Error(w, "Akses berkas ditolak.", http.StatusForbidden)
		return
	}
	data, ct, err := activeStorage().Read(name)
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		log.Println("baca berkas:", err)
		http.Error(w, "Gagal membaca berkas.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "private, no-store")
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	ext := strings.ToLower(filepath.Ext(name))
	mode := r.URL.Query().Get("mode")
	if mode != "download" && (ext == ".pdf" || ext == ".jpg" || ext == ".jpeg" || ext == ".png") {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, name))
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func backupH(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	if isPostgres() {
		http.Error(w, "Backup file database (.db) tidak tersedia pada mode PostgreSQL. Gunakan ekspor rekap CSV atau fitur backup pada dashboard Supabase.", http.StatusNotImplemented)
		return
	}
	u := currentUser(r)
	tmpDir, err := os.MkdirTemp("", "himaru-backup-*")
	if err != nil {
		log.Println("backup tempdir error:", err)
		http.Error(w, "Gagal menyiapkan direktori backup.", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	fname := fmt.Sprintf("himaru-backup-%s.db", time.Now().Format("20060102-150405"))
	dest := filepath.Join(tmpDir, fname)

	if err := backupDB(dest); err != nil {
		log.Println("backup error:", err)
		http.Error(w, "Gagal membuat backup database.", http.StatusInternalServerError)
		return
	}
	catat(actorLabel(u), "Mengunduh backup database")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, dest)
}

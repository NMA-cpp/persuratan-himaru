package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const dummyTemplateVersion = "v1-dummy"

type docxTplSpec struct {
	Kode  string
	Judul string
	Body  string
}

var dummyDocxSpecs = []docxTplSpec{
	{
		Kode:  "UMM",
		Judul: "SURAT UMUM / RESMI (TEMPLATE DUMMY)",
		Body:  "{{isi_surat}}",
	},
	{
		Kode:  "UND",
		Judul: "SURAT UNDANGAN (TEMPLATE DUMMY)",
		Body:  "Sehubungan dengan akan dilaksanakannya kegiatan {{nama_kegiatan}} pada tanggal {{tanggal_kegiatan}} bertempat di {{tempat_kegiatan}}, kami bermaksud mengundang Bapak/Ibu/Saudara/i untuk menghadiri kegiatan tersebut.\n\n{{isi_surat}}",
	},
	{
		Kode:  "SPN",
		Judul: "SURAT PERMOHONAN SPONSOR (TEMPLATE DUMMY)",
		Body:  "Dalam rangka menyelenggarakan kegiatan {{nama_kegiatan}} pada {{tanggal_kegiatan}} di {{tempat_kegiatan}}, kami memohon kesediaan Bapak/Ibu untuk berpartisipasi sebagai sponsor/mitra pendukung.\n\n{{isi_surat}}",
	},
	{
		Kode:  "PMH",
		Judul: "SURAT PERMOHONAN IZIN / KEGIATAN (TEMPLATE DUMMY)",
		Body:  "Sehubungan dengan rencana pelaksanaan {{nama_kegiatan}} pada {{tanggal_kegiatan}} di {{tempat_kegiatan}}, kami memohon izin serta dukungan Bapak/Ibu agar kegiatan dapat berjalan dengan lancar.\n\n{{isi_surat}}",
	},
	{
		Kode:  "KET",
		Judul: "SURAT KETERANGAN (TEMPLATE DUMMY)",
		Body:  "Yang bertanda tangan di bawah ini ({{nama_penandatangan}} - {{jabatan_penandatangan}}) menerangkan informasi terkait {{nama_kegiatan}} pada {{tanggal_kegiatan}} di {{tempat_kegiatan}}:\n\n{{isi_surat}}",
	},
}

func docxTemplateDir() string {
	if d := os.Getenv("HIMARU_DOCX_TEMPLATE_DIR"); d != "" {
		return d
	}
	return "templates_docx"
}

func xmlEsc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func xmlEscMultiline(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = xmlEsc(l)
	}
	return strings.Join(lines, "</w:t><w:br/><w:t xml:space=\"preserve\">")
}

func buildDummyDocxBytes(spec docxTplSpec) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(name, content string) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(fw, content)
		return err
	}

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/contenttypes">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

	docRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"></Relationships>`

	p := func(text string, bold bool) string {
		rPr := ""
		if bold {
			rPr = "<w:rPr><w:b/></w:rPr>"
		}
		return fmt.Sprintf(`<w:p><w:r>%s<w:t xml:space="preserve">%s</w:t></w:r></w:p>`, rPr, xmlEscMultiline(text))
	}

	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` +
		p("[TEMPLATE DUMMY SEMENTARA - BUKAN FORMAT RESMI HIMARU]", true) +
		p("[LOGO HIMARU]  |  [KOP ORGANISASI PLACEHOLDER - ALAMAT & KONTAK MENUNGGU KONFIRMASI RESMI]", true) +
		p("------------------------------------------------------------------------", false) +
		p(spec.Judul, true) +
		p("", false) +
		p("Nomor   : {{nomor_surat}}", false) +
		p("Tanggal : {{tanggal_surat}}", false) +
		p("Perihal : {{perihal}}", true) +
		p("", false) +
		p("Kepada Yth.", false) +
		p("{{nama_tujuan}}", true) +
		p("{{alamat_tujuan}}", false) +
		p("", false) +
		p("Dengan hormat,", false) +
		p(spec.Body, false) +
		p("", false) +
		p("Demikian surat ini kami sampaikan. Atas perhatian dan kerja sama Bapak/Ibu, kami ucapkan terima kasih.", false) +
		p("", false) +
		p("Hormat kami,", false) +
		p("{{jabatan_penandatangan}}", true) +
		p("", false) +
		p("{{nama_penandatangan}}", true) +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>
  </w:body>
</w:document>`

	for name, body := range map[string]string{
		"[Content_Types].xml":          contentTypes,
		"_rels/.rels":                  rels,
		"word/_rels/document.xml.rels": docRels,
		"word/document.xml":            docXML,
	} {
		if err := addFile(name, body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ensureDummyDocxTemplates() error {
	dir := docxTemplateDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, spec := range dummyDocxSpecs {
		target := filepath.Join(dir, spec.Kode+".docx")
		if _, err := os.Stat(target); err == nil {
			continue // Do not overwrite existing templates
		}
		data, err := buildDummyDocxBytes(spec)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func fallbackVal(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func generateDocxForSurat(s *Surat, kode string) (string, string, error) {
	if err := ensureDummyDocxTemplates(); err != nil {
		return "", "", err
	}
	kode = strings.ToUpper(strings.TrimSpace(kode))
	if kode == "" {
		return "", "", fmt.Errorf("kode template DOCX wajib dipilih")
	}
	srcPath := filepath.Join(docxTemplateDir(), kode+".docx")
	if _, err := os.Stat(srcPath); err != nil {
		return "", "", fmt.Errorf("template DOCX khusus untuk kode %q belum tersedia (unggah lampiran sendiri atau hubungi Sekretaris)", kode)
	}

	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return "", "", fmt.Errorf("gagal membuka template DOCX: %w", err)
	}
	defer zr.Close()

	tglSurat := time.Now().Format("02-01-2006")
	if !s.Dibuat.IsZero() {
		tglSurat = s.Dibuat.Format("02-01-2006")
	}

	repl := map[string]string{
		"{{nomor_surat}}":           fallbackVal(s.Nomor, "[Belum bernomor - akan diisi otomatis saat disetujui]"),
		"{{tanggal_surat}}":         tglSurat,
		"{{perihal}}":               fallbackVal(s.Perihal, "-"),
		"{{nama_tujuan}}":           fallbackVal(s.Pihak, "-"),
		"{{alamat_tujuan}}":         fallbackVal(s.AlamatTujuan, "[Alamat tujuan]"),
		"{{nama_kegiatan}}":         fallbackVal(s.Kegiatan, "-"),
		"{{tanggal_kegiatan}}":      fallbackVal(s.TanggalKegiatan, "[Tanggal kegiatan]"),
		"{{tempat_kegiatan}}":       fallbackVal(s.TempatKegiatan, "[Tempat kegiatan]"),
		"{{isi_surat}}":             fallbackVal(s.Isi, "-"),
		"{{nama_penandatangan}}":    fallbackVal(s.NamaPenandatangan, "[Nama Penandatangan]"),
		"{{jabatan_penandatangan}}": fallbackVal(s.JabatanPenandatangan, "Ketua Umum HIMARU"),
	}

	var outBuf bytes.Buffer
	zw := zip.NewWriter(&outBuf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return "", "", err
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", "", err
		}
		if f.Name == "word/document.xml" || strings.HasPrefix(f.Name, "word/header") || strings.HasPrefix(f.Name, "word/footer") {
			txt := string(raw)
			for k, v := range repl {
				txt = strings.ReplaceAll(txt, k, xmlEscMultiline(v))
			}
			raw = []byte(txt)
		}
		fw, err := zw.Create(f.Name)
		if err != nil {
			return "", "", err
		}
		if _, err := fw.Write(raw); err != nil {
			return "", "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", "", err
	}

	dir := uploadDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	rnd, err := randomToken(4)
	if err != nil {
		return "", "", err
	}
	fname := fmt.Sprintf("%d_%d_%s.docx", s.ID, time.Now().Unix(), rnd)
	if err := os.WriteFile(filepath.Join(dir, fname), outBuf.Bytes(), 0o644); err != nil {
		return "", "", err
	}
	return fname, kode + "@" + dummyTemplateVersion, nil
}

func findSofficeBin() string {
	if b := strings.TrimSpace(os.Getenv("HIMARU_SOFFICE_BIN")); b != "" {
		return b
	}
	if p, err := exec.LookPath("soffice"); err == nil {
		return p
	}
	winPath := `C:\Program Files\LibreOffice\program\soffice.exe`
	if _, err := os.Stat(winPath); err == nil {
		return winPath
	}
	return ""
}

func convertDocxToPDF(docxFilename string) (string, error) {
	bin := findSofficeBin()
	if bin == "" {
		return "", fmt.Errorf("LibreOffice (soffice) tidak tersedia")
	}

	srcPath := filepath.Join(uploadDir(), filepath.Base(docxFilename))
	info, err := os.Stat(srcPath)
	if err != nil || info.Size() > maxUploadSize {
		return "", fmt.Errorf("dokumen sumber tidak valid untuk konversi")
	}

	tmpDir, err := os.MkdirTemp("", "himaru-pdf-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	baseSrc := filepath.Join(tmpDir, "input.docx")
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(baseSrc, raw, 0o600); err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "--headless", "--norestore", "--convert-to", "pdf", "--outdir", tmpDir, baseSrc)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("konversi PDF gagal: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	pdfSrc := filepath.Join(tmpDir, "input.pdf")
	pdfData, err := os.ReadFile(pdfSrc)
	if err != nil || len(pdfData) == 0 {
		return "", fmt.Errorf("file PDF hasil konversi tidak ditemukan")
	}
	if len(pdfData) > maxUploadSize {
		return "", fmt.Errorf("ukuran PDF hasil konversi melebihi batas")
	}

	rnd, err := randomToken(4)
	if err != nil {
		return "", err
	}
	pdfName := fmt.Sprintf("prev_%d_%s.pdf", time.Now().Unix(), rnd)
	if err := os.WriteFile(filepath.Join(uploadDir(), pdfName), pdfData, 0o644); err != nil {
		return "", err
	}
	return pdfName, nil
}

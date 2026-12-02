package main

import (
	"log"
	"net/http"
	"os"
)

func newMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/setup", setupH)
	mux.HandleFunc("/login", loginH)
	mux.HandleFunc("/logout", withAuth(logoutH))

	mux.HandleFunc("/", withAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/ringkasan", http.StatusSeeOther)
	}))

	mux.HandleFunc("/ringkasan", withAuth(ringkasanH))
	mux.HandleFunc("/surat", withAuth(daftar("produk", "Surat keluar", "surat", "keluar")))
	mux.HandleFunc("/masuk", withAuth(daftar("surat_masuk", "Surat masuk", "masuk", "masuk")))
	mux.HandleFunc("/arsip", withAuth(daftar("arsip", "Buku agenda dan arsip", "arsip", "")))
	mux.HandleFunc("/sampah", withRole("Sekretaris")(sampahH))

	mux.HandleFunc("/surat/detail", withAuth(detailH))
	mux.HandleFunc("/surat/form", withAuth(formH))
	mux.HandleFunc("/surat/simpan", withAuth(simpanH))
	mux.HandleFunc("/surat/aksi", withAuth(aksiH))

	mux.HandleFunc("/template", withAuth(func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "template", Page{Title: "Template dan serah terima", Active: "template"})
	}))
	mux.HandleFunc("/template/simpan", withRole("Sekretaris")(tplH))

	mux.HandleFunc("/verifikasi", withAuth(verif))
	mux.HandleFunc("/log", withAuth(func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "log", Page{Title: "Riwayat aktivitas", Active: "log"})
	}))
	mux.HandleFunc("/ekspor.csv", withRole("Sekretaris", "Ketua")(ekspor))
	mux.HandleFunc("/backup", withRole("Sekretaris")(backupH))

	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("/berkas/", withAuth(berkasH))

	return mux
}

func main() {
	dbPath := os.Getenv("HIMARU_DB")
	if dbPath == "" {
		dbPath = "persuratan.db"
	}
	db, err := openAndMigrate(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := ensureDummyDocxTemplates(); err != nil {
		log.Println("PERINGATAN: gagal menyiapkan template DOCX dummy:", err)
	}

	if needsInitialSetup() {
		log.Println("PERHATIAN: Akun awal belum memiliki password. Selesaikan setup pertama kali melalui /setup atau setel HIMARU_INIT_PASSWORD.")
	}

	port := os.Getenv("HIMARU_PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Println("Berjalan di http://localhost" + addr)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}

package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type Surat struct {
	ID                                            int
	Arah, Nomor, Perihal, Pihak, Jenis, Kegiatan  string
	Status, Isi, Berkas, Catatan, Disposisi       string
	TTD, TTDOleh                                  string
	TTDWaktu, Dibuat, Diubah                      time.Time
	Balasan, Birokrasi, Deleted                   bool
	DibuatOlehID                                  int
	DibuatOlehNama                                string
	BalasanStatus                                 string
	BerkasPreview, BerkasSebelumnya               string
	TemplateKode, TemplateVersi                   string
	AlamatTujuan, TanggalKegiatan, TempatKegiatan string
	NamaPenandatangan, JabatanPenandatangan       string
}

type Riwayat struct {
	ID                                   int
	SuratID                              int
	StatusLama, StatusBaru               string
	PenggunaID                           int
	PenggunaNama, PenggunaPeran, Catatan string
	Waktu                                time.Time
}

type StatusKet struct {
	Arti, Berikutnya string
}

type Tpl struct{ Kode, Nama, Isi string }

type Log struct {
	T    time.Time
	U, A string
}

type User struct {
	ID       int
	Nama     string
	Peran    string
	Username string
	Aktif    bool
}

type Row struct {
	*Surat
	Role   string
	UserID int
}

type Opsi struct{ Kode, Label string }

type Stat struct {
	Total, Masuk, Keluar              int
	BelumDisposisi, BelumTTD, Telat   int
	MenungguBalasan, Sampah, Templat  int
	Terakhir, Terbit, Terlewat, Ganda int
}

type Hasil struct {
	Ada, Valid bool
	S          *Surat
}

type Page struct {
	Title, Active, Role, Q, Kegiatan, Err, Kode string
	Bulan, Tahun                                string
	CSRFToken                                   string
	IsPostgres                                  bool
	User                                        *User
	Roles, Kegs, Tahuns                         []string
	Rows                                        []Row
	Form                                        Surat
	Detail                                      *Row
	Riwayats                                    []Riwayat
	Tpls                                        []Tpl
	Logs                                        []Log
	St                                          Stat
	Hasil                                       *Hasil
}

type dbDialect string

const (
	dialectSQLite   dbDialect = "sqlite"
	dialectPostgres dbDialect = "postgres"
)

var (
	DB             *sql.DB
	currentDialect = dialectSQLite
	roles          = []string{"Sekretaris", "Ketua", "Panitia"}
	kegs           = []string{"HIMFEST", "Sosialisasi Kampus di Rembang", "Kegiatan rutin"}
	romawi         = []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
	divisi         = []string{"PSDM", "KESMA", "Medinfo"}
)

func isPostgres() bool {
	return currentDialect == dialectPostgres
}

// rebindQuery mengubah placeholder '?' menjadi '$1, $2, ...' untuk PostgreSQL
// sambil mengabaikan '?' di dalam literal string, identifier bertanda kutip, atau komentar SQL.
func rebindQuery(query string) string {
	if !isPostgres() || !strings.ContainsRune(query, '?') {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	argIdx := 1
	inSingle := false
	inDouble := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(query); i++ {
		c := query[i]
		if inLineComment {
			b.WriteByte(c)
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			b.WriteByte(c)
			if c == '*' && i+1 < len(query) && query[i+1] == '/' {
				b.WriteByte('/')
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(query) && query[i+1] == '\'' {
					b.WriteByte('\'')
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			b.WriteByte(c)
			if c == '"' {
				if i+1 < len(query) && query[i+1] == '"' {
					b.WriteByte('"')
					i++
				} else {
					inDouble = false
				}
			}
			continue
		}
		if c == '-' && i+1 < len(query) && query[i+1] == '-' {
			b.WriteString("--")
			i++
			inLineComment = true
			continue
		}
		if c == '/' && i+1 < len(query) && query[i+1] == '*' {
			b.WriteString("/*")
			i++
			inBlockComment = true
			continue
		}
		if c == '\'' {
			inSingle = true
			b.WriteByte(c)
			continue
		}
		if c == '"' {
			inDouble = true
			b.WriteByte(c)
			continue
		}
		if c == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(argIdx))
			argIdx++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func dbExec(query string, args ...any) (sql.Result, error) {
	return DB.Exec(rebindQuery(query), args...)
}

func dbQuery(query string, args ...any) (*sql.Rows, error) {
	return DB.Query(rebindQuery(query), args...)
}

func dbQueryRow(query string, args ...any) *sql.Row {
	return DB.QueryRow(rebindQuery(query), args...)
}

func txExec(tx *sql.Tx, query string, args ...any) (sql.Result, error) {
	return tx.Exec(rebindQuery(query), args...)
}

func txQueryRow(tx *sql.Tx, query string, args ...any) *sql.Row {
	return tx.QueryRow(rebindQuery(query), args...)
}

var skema = []string{
	`CREATE TABLE IF NOT EXISTS surat(id INTEGER PRIMARY KEY AUTOINCREMENT, arah TEXT NOT NULL DEFAULT '', nomor TEXT NOT NULL DEFAULT '', perihal TEXT NOT NULL DEFAULT '', pihak TEXT NOT NULL DEFAULT '', jenis TEXT NOT NULL DEFAULT '', kegiatan TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '', isi TEXT NOT NULL DEFAULT '', berkas TEXT NOT NULL DEFAULT '', catatan TEXT NOT NULL DEFAULT '', disposisi TEXT NOT NULL DEFAULT '', ttd TEXT NOT NULL DEFAULT '', ttd_oleh TEXT NOT NULL DEFAULT '', ttd_waktu TEXT NOT NULL DEFAULT '', dibuat TEXT NOT NULL DEFAULT '', diubah TEXT NOT NULL DEFAULT '', balasan INTEGER NOT NULL DEFAULT 0, birokrasi INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_nomor ON surat(nomor) WHERE nomor <> ''`,
	`CREATE TABLE IF NOT EXISTS template(kode TEXT PRIMARY KEY, nama TEXT NOT NULL, isi TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS log(id INTEGER PRIMARY KEY AUTOINCREMENT, waktu TEXT NOT NULL, peran TEXT NOT NULL, aksi TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS pengguna(id INTEGER PRIMARY KEY AUTOINCREMENT, nama TEXT NOT NULL, peran TEXT NOT NULL, username TEXT NOT NULL DEFAULT '', password_hash TEXT NOT NULL DEFAULT '', aktif INTEGER NOT NULL DEFAULT 1, dibuat TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS sesi(id INTEGER PRIMARY KEY AUTOINCREMENT, token_hash TEXT NOT NULL UNIQUE, pengguna_id INTEGER NOT NULL, csrf_token TEXT NOT NULL, dibuat TEXT NOT NULL, kedaluwarsa TEXT NOT NULL, dicabut INTEGER NOT NULL DEFAULT 0, FOREIGN KEY(pengguna_id) REFERENCES pengguna(id))`,
	`CREATE TABLE IF NOT EXISTS riwayat_surat(id INTEGER PRIMARY KEY AUTOINCREMENT, surat_id INTEGER NOT NULL, status_lama TEXT NOT NULL DEFAULT '', status_baru TEXT NOT NULL DEFAULT '', pengguna_id INTEGER NOT NULL DEFAULT 0, pengguna_nama TEXT NOT NULL DEFAULT '', pengguna_peran TEXT NOT NULL DEFAULT '', waktu TEXT NOT NULL, catatan TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS nomor(id INTEGER PRIMARY KEY, terakhir INTEGER NOT NULL)`,
	`INSERT OR IGNORE INTO nomor(id, terakhir) VALUES(1, 0)`,
}

const kol = "id,arah,nomor,perihal,pihak,jenis,kegiatan,status,isi,berkas,catatan,disposisi,ttd,ttd_oleh,ttd_waktu,dibuat,diubah,balasan,birokrasi,deleted,dibuat_oleh_id,dibuat_oleh_nama,balasan_status,berkas_preview,berkas_sebelumnya,template_kode,template_versi,alamat_tujuan,tanggal_kegiatan,tempat_kegiatan,nama_penandatangan,jabatan_penandatangan"
const kolBaru = "arah,nomor,perihal,pihak,jenis,kegiatan,status,isi,berkas,catatan,disposisi,ttd,ttd_oleh,ttd_waktu,dibuat,diubah,balasan,birokrasi,deleted,dibuat_oleh_id,dibuat_oleh_nama,balasan_status,berkas_preview,berkas_sebelumnya,template_kode,template_versi,alamat_tujuan,tanggal_kegiatan,tempat_kegiatan,nama_penandatangan,jabatan_penandatangan"

func openConfiguredDB() (*sql.DB, error) {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		return openPostgresAndMigrate(dsn)
	}
	dbPath := os.Getenv("HIMARU_DB")
	if dbPath == "" {
		dbPath = "persuratan.db"
	}
	return openAndMigrate(dbPath)
}

func openPostgresAndMigrate(databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka koneksi database PostgreSQL")
	}
	// Batasi pool koneksi agar sesuai dengan Supabase Free / Session Pooler.
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("gagal terhubung ke database PostgreSQL")
	}

	currentDialect = dialectPostgres
	DB = db
	if err := migrateDB(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := seedUsers(); err != nil {
		db.Close()
		return nil, err
	}
	cleanupExpiredSessions()
	loadRoles(db)
	return db, nil
}

func loadRoles(db *sql.DB) {
	if rs, err := db.Query("SELECT DISTINCT peran FROM pengguna ORDER BY id"); err == nil {
		var l []string
		for rs.Next() {
			var p string
			if rs.Scan(&p) == nil && p != "" {
				l = append(l, p)
			}
		}
		rs.Close()
		if len(l) > 0 {
			roles = l
		}
	}
}

func openAndMigrate(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	currentDialect = dialectSQLite
	DB = db
	if err := migrateDB(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := seed(); err != nil {
		db.Close()
		return nil, err
	}
	cleanupExpiredSessions()
	loadRoles(db)
	return db, nil
}

func migrateDB(db *sql.DB) error {
	if isPostgres() {
		return migratePostgres(db)
	}
	return migrate(db)
}

var skemaPostgres = []string{
	`CREATE TABLE IF NOT EXISTS surat(
		id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		arah TEXT NOT NULL DEFAULT '',
		nomor TEXT NOT NULL DEFAULT '',
		perihal TEXT NOT NULL DEFAULT '',
		pihak TEXT NOT NULL DEFAULT '',
		jenis TEXT NOT NULL DEFAULT '',
		kegiatan TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		isi TEXT NOT NULL DEFAULT '',
		berkas TEXT NOT NULL DEFAULT '',
		catatan TEXT NOT NULL DEFAULT '',
		disposisi TEXT NOT NULL DEFAULT '',
		ttd TEXT NOT NULL DEFAULT '',
		ttd_oleh TEXT NOT NULL DEFAULT '',
		ttd_waktu TEXT NOT NULL DEFAULT '',
		dibuat TEXT NOT NULL DEFAULT '',
		diubah TEXT NOT NULL DEFAULT '',
		balasan INTEGER NOT NULL DEFAULT 0,
		birokrasi INTEGER NOT NULL DEFAULT 0,
		deleted INTEGER NOT NULL DEFAULT 0,
		dibuat_oleh_id INTEGER NOT NULL DEFAULT 0,
		dibuat_oleh_nama TEXT NOT NULL DEFAULT '',
		balasan_status TEXT NOT NULL DEFAULT 'tidak_perlu',
		berkas_preview TEXT NOT NULL DEFAULT '',
		berkas_sebelumnya TEXT NOT NULL DEFAULT '',
		template_kode TEXT NOT NULL DEFAULT '',
		template_versi TEXT NOT NULL DEFAULT '',
		alamat_tujuan TEXT NOT NULL DEFAULT '',
		tanggal_kegiatan TEXT NOT NULL DEFAULT '',
		tempat_kegiatan TEXT NOT NULL DEFAULT '',
		nama_penandatangan TEXT NOT NULL DEFAULT '',
		jabatan_penandatangan TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_nomor ON surat(nomor) WHERE nomor <> ''`,
	`CREATE TABLE IF NOT EXISTS template(
		kode TEXT PRIMARY KEY,
		nama TEXT NOT NULL,
		isi TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS log(
		id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		waktu TEXT NOT NULL,
		peran TEXT NOT NULL,
		aksi TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS pengguna(
		id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		nama TEXT NOT NULL,
		peran TEXT NOT NULL,
		username TEXT NOT NULL DEFAULT '',
		password_hash TEXT NOT NULL DEFAULT '',
		aktif INTEGER NOT NULL DEFAULT 1,
		dibuat TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_pengguna_username ON pengguna(username) WHERE username <> ''`,
	`CREATE TABLE IF NOT EXISTS sesi(
		id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		token_hash TEXT NOT NULL UNIQUE,
		pengguna_id INTEGER NOT NULL REFERENCES pengguna(id),
		csrf_token TEXT NOT NULL,
		dibuat TEXT NOT NULL,
		kedaluwarsa TEXT NOT NULL,
		dicabut INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS riwayat_surat(
		id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
		surat_id INTEGER NOT NULL,
		status_lama TEXT NOT NULL DEFAULT '',
		status_baru TEXT NOT NULL DEFAULT '',
		pengguna_id INTEGER NOT NULL DEFAULT 0,
		pengguna_nama TEXT NOT NULL DEFAULT '',
		pengguna_peran TEXT NOT NULL DEFAULT '',
		waktu TEXT NOT NULL,
		catatan TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS nomor(
		id INTEGER PRIMARY KEY,
		terakhir INTEGER NOT NULL
	)`,
	`INSERT INTO nomor(id, terakhir) VALUES(1, 0) ON CONFLICT (id) DO NOTHING`,
}

var pgColumnPatches = []string{
	`ALTER TABLE pengguna ADD COLUMN IF NOT EXISTS username TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE pengguna ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE pengguna ADD COLUMN IF NOT EXISTS aktif INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE pengguna ADD COLUMN IF NOT EXISTS dibuat TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS dibuat_oleh_id INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS dibuat_oleh_nama TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS balasan_status TEXT NOT NULL DEFAULT 'tidak_perlu'`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS berkas_preview TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS berkas_sebelumnya TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS template_kode TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS template_versi TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS alamat_tujuan TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS tanggal_kegiatan TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS tempat_kegiatan TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS nama_penandatangan TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE surat ADD COLUMN IF NOT EXISTS jabatan_penandatangan TEXT NOT NULL DEFAULT ''`,
}

var defaultTemplates = []Tpl{
	{"UMM", "Surat umum/resmi", "Yth. (tujuan)\n\nDengan hormat,\n(isi)\n\nDemikian surat ini kami sampaikan. Terima kasih."},
	{"UND", "Undangan", "Yth. (tujuan)\n\nDengan hormat,\nKami mengundang Bapak/Ibu pada (kegiatan) yang diselenggarakan HIMARU. Waktu dan tempat: (isi).\n\nDemikian undangan ini kami sampaikan. Terima kasih."},
	{"SPN", "Permohonan sponsor", "Yth. (tujuan)\n\nDengan hormat,\nHIMARU akan menyelenggarakan (kegiatan). Sehubungan dengan itu kami memohon kesediaan Bapak/Ibu menjadi sponsor. Proposal terlampir.\n\nDemikian surat ini kami sampaikan. Terima kasih."},
	{"PMH", "Permohonan izin/kegiatan", "Yth. (tujuan)\n\nDengan hormat,\nKami memohon izin dan dukungan untuk pelaksanaan (kegiatan). Rincian terlampir.\n\nDemikian permohonan ini kami sampaikan. Terima kasih."},
	{"KET", "Surat keterangan", "Yang bertanda tangan di bawah ini menerangkan bahwa (nama) adalah anggota aktif HIMARU dan terlibat dalam (kegiatan).\n\nDemikian surat keterangan ini dibuat untuk dipergunakan sebagaimana mestinya."},
}

// auditPostgresSchema membaca daftar tabel dan kolom aktual pada schema public
// melalui information_schema tanpa mengubah struktur atau data.
func auditPostgresSchema(db *sql.DB) (map[string][]string, error) {
	rs, err := db.Query(`
		SELECT table_name, column_name
		FROM information_schema.columns
		WHERE table_schema = 'public'
		ORDER BY table_name, ordinal_position
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca information_schema: %w", err)
	}
	defer rs.Close()

	out := map[string][]string{}
	for rs.Next() {
		var tbl, col string
		if err := rs.Scan(&tbl, &col); err != nil {
			return nil, err
		}
		out[tbl] = append(out[tbl], col)
	}
	return out, rs.Err()
}

func migratePostgres(db *sql.DB) error {
	for _, q := range skemaPostgres {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("gagal migrasi skema PostgreSQL: %w", err)
		}
	}
	for _, q := range pgColumnPatches {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("gagal menambahkan kolom PostgreSQL: %w", err)
		}
	}
	for _, t := range defaultTemplates {
		if _, err := db.Exec(
			"INSERT INTO template(kode, nama, isi) VALUES($1, $2, $3) ON CONFLICT (kode) DO NOTHING",
			t.Kode, t.Nama, t.Isi,
		); err != nil {
			return fmt.Errorf("gagal seed template PostgreSQL (%s): %w", t.Kode, err)
		}
	}
	return nil
}

func hasUniquePeranConstraint(db *sql.DB) (bool, error) {
	rs, err := db.Query("PRAGMA index_list(pengguna)")
	if err != nil {
		return false, err
	}
	var indexes []string
	for rs.Next() {
		var seq, unique, partial int
		var name, origin string
		if err := rs.Scan(&seq, &name, &unique, &origin, &partial); err == nil && unique == 1 {
			indexes = append(indexes, name)
		}
	}
	rs.Close()

	for _, idx := range indexes {
		escaped := strings.ReplaceAll(idx, "'", "''")
		irs, err := db.Query(fmt.Sprintf("PRAGMA index_info('%s')", escaped))
		if err != nil {
			continue
		}
		for irs.Next() {
			var seqno, cid int
			var colName string
			if err := irs.Scan(&seqno, &cid, &colName); err == nil && colName == "peran" {
				irs.Close()
				return true, nil
			}
		}
		irs.Close()
	}
	return false, nil
}

func migrate(db *sql.DB) error {
	for _, q := range skema {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	cols := map[string]bool{}
	rs, err := db.Query("PRAGMA table_info(pengguna)")
	if err != nil {
		return err
	}
	for rs.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rs.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
			cols[name] = true
		}
	}
	rs.Close()

	alters := []struct {
		col string
		sql string
	}{
		{"username", `ALTER TABLE pengguna ADD COLUMN username TEXT NOT NULL DEFAULT ''`},
		{"password_hash", `ALTER TABLE pengguna ADD COLUMN password_hash TEXT NOT NULL DEFAULT ''`},
		{"aktif", `ALTER TABLE pengguna ADD COLUMN aktif INTEGER NOT NULL DEFAULT 1`},
		{"dibuat", `ALTER TABLE pengguna ADD COLUMN dibuat TEXT NOT NULL DEFAULT ''`},
	}
	for _, a := range alters {
		if !cols[a.col] {
			if _, err := db.Exec(a.sql); err != nil {
				return err
			}
		}
	}

	needRebuild, err := hasUniquePeranConstraint(db)
	if err != nil {
		return err
	}
	if needRebuild {
		if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			db.Exec("PRAGMA foreign_keys=ON")
			return err
		}
		steps := []string{
			`CREATE TABLE pengguna_baru(id INTEGER PRIMARY KEY AUTOINCREMENT, nama TEXT NOT NULL, peran TEXT NOT NULL, username TEXT NOT NULL DEFAULT '', password_hash TEXT NOT NULL DEFAULT '', aktif INTEGER NOT NULL DEFAULT 1, dibuat TEXT NOT NULL DEFAULT '')`,
			`INSERT INTO pengguna_baru(id, nama, peran, username, password_hash, aktif, dibuat) SELECT id, nama, peran, COALESCE(username,''), COALESCE(password_hash,''), COALESCE(aktif,1), COALESCE(dibuat,'') FROM pengguna`,
			`DROP TABLE pengguna`,
			`ALTER TABLE pengguna_baru RENAME TO pengguna`,
		}
		for _, q := range steps {
			if _, err := tx.Exec(q); err != nil {
				tx.Rollback()
				db.Exec("PRAGMA foreign_keys=ON")
				return fmt.Errorf("gagal migrasi tabel pengguna: %w", err)
			}
		}
		if err := tx.Commit(); err != nil {
			db.Exec("PRAGMA foreign_keys=ON")
			return err
		}
		if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
			return err
		}
	}

	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS ux_pengguna_username ON pengguna(username) WHERE username <> ''`); err != nil {
		return err
	}

	// Migrate new columns on surat safely
	sCols := map[string]bool{}
	srs, err := db.Query("PRAGMA table_info(surat)")
	if err != nil {
		return err
	}
	for srs.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := srs.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
			sCols[name] = true
		}
	}
	srs.Close()

	suratAlters := []struct {
		col string
		sql string
	}{
		{"dibuat_oleh_id", `ALTER TABLE surat ADD COLUMN dibuat_oleh_id INTEGER NOT NULL DEFAULT 0`},
		{"dibuat_oleh_nama", `ALTER TABLE surat ADD COLUMN dibuat_oleh_nama TEXT NOT NULL DEFAULT ''`},
		{"balasan_status", `ALTER TABLE surat ADD COLUMN balasan_status TEXT NOT NULL DEFAULT 'tidak_perlu'`},
		{"berkas_preview", `ALTER TABLE surat ADD COLUMN berkas_preview TEXT NOT NULL DEFAULT ''`},
		{"berkas_sebelumnya", `ALTER TABLE surat ADD COLUMN berkas_sebelumnya TEXT NOT NULL DEFAULT ''`},
		{"template_kode", `ALTER TABLE surat ADD COLUMN template_kode TEXT NOT NULL DEFAULT ''`},
		{"template_versi", `ALTER TABLE surat ADD COLUMN template_versi TEXT NOT NULL DEFAULT ''`},
		{"alamat_tujuan", `ALTER TABLE surat ADD COLUMN alamat_tujuan TEXT NOT NULL DEFAULT ''`},
		{"tanggal_kegiatan", `ALTER TABLE surat ADD COLUMN tanggal_kegiatan TEXT NOT NULL DEFAULT ''`},
		{"tempat_kegiatan", `ALTER TABLE surat ADD COLUMN tempat_kegiatan TEXT NOT NULL DEFAULT ''`},
		{"nama_penandatangan", `ALTER TABLE surat ADD COLUMN nama_penandatangan TEXT NOT NULL DEFAULT ''`},
		{"jabatan_penandatangan", `ALTER TABLE surat ADD COLUMN jabatan_penandatangan TEXT NOT NULL DEFAULT ''`},
	}
	for _, a := range suratAlters {
		if !sCols[a.col] {
			if _, err := db.Exec(a.sql); err != nil {
				return err
			}
		}
	}
	// Backfill balasan_status for legacy rows that have balasan=1
	db.Exec(`UPDATE surat SET balasan_status='sudah' WHERE balasan=1 AND (balasan_status='' OR balasan_status='tidak_perlu')`)
	return nil
}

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
		&s.Catatan, &s.Disposisi, &s.TTD, &s.TTDOleh, &tw, &dbt, &du, &ba, &bi, &de,
		&s.DibuatOlehID, &s.DibuatOlehNama, &s.BalasanStatus, &s.BerkasPreview, &s.BerkasSebelumnya,
		&s.TemplateKode, &s.TemplateVersi, &s.AlamatTujuan, &s.TanggalKegiatan, &s.TempatKegiatan,
		&s.NamaPenandatangan, &s.JabatanPenandatangan)
	s.TTDWaktu, _ = time.Parse(time.RFC3339, tw)
	s.Dibuat, _ = time.Parse(time.RFC3339, dbt)
	s.Diubah, _ = time.Parse(time.RFC3339, du)
	s.Balasan, s.Birokrasi, s.Deleted = ba == 1, bi == 1, de == 1
	if s.BalasanStatus == "" {
		if s.Balasan {
			s.BalasanStatus = "sudah"
		} else {
			s.BalasanStatus = "tidak_perlu"
		}
	}
	return s, err
}

func ambil(where string, args ...any) []*Surat {
	rs, err := dbQuery("SELECT "+kol+" FROM surat WHERE "+where+" ORDER BY id DESC", args...)
	if err != nil {
		log.Println("query surat:", err)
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
	if s.BalasanStatus == "" {
		if s.Balasan {
			s.BalasanStatus = "sudah"
		} else {
			s.BalasanStatus = "tidak_perlu"
		}
	}
	args := []any{
		s.Arah, s.Nomor, s.Perihal, s.Pihak, s.Jenis, s.Kegiatan, s.Status, s.Isi, s.Berkas, s.Catatan, s.Disposisi,
		s.TTD, s.TTDOleh, tf(s.TTDWaktu), tf(s.Dibuat), tf(s.Diubah), b2i(s.Balasan), b2i(s.Birokrasi), b2i(s.Deleted),
		s.DibuatOlehID, s.DibuatOlehNama, s.BalasanStatus, s.BerkasPreview, s.BerkasSebelumnya,
		s.TemplateKode, s.TemplateVersi, s.AlamatTujuan, s.TanggalKegiatan, s.TempatKegiatan,
		s.NamaPenandatangan, s.JabatanPenandatangan,
	}
	baseSQL := "INSERT INTO surat(" + kolBaru + ") VALUES(" + strings.Repeat("?,", 30) + "?)"
	if isPostgres() {
		var id int
		err := dbQueryRow(baseSQL+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	res, err := dbExec(baseSQL, args...)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func catatRiwayat(suratID int, statusLama, statusBaru string, u *User, catatan string) {
	var uid int
	var unama, uperan string
	if u != nil {
		uid, unama, uperan = u.ID, u.Nama, u.Peran
	} else {
		unama, uperan = "Sistem", "Sistem"
	}
	if _, err := dbExec(
		"INSERT INTO riwayat_surat(surat_id,status_lama,status_baru,pengguna_id,pengguna_nama,pengguna_peran,waktu,catatan) VALUES(?,?,?,?,?,?,?,?)",
		suratID, statusLama, statusBaru, uid, unama, uperan, time.Now().Format(time.RFC3339), catatan,
	); err != nil {
		log.Println("catat riwayat:", err)
	}
}

func daftarRiwayat(suratID int) []Riwayat {
	var out []Riwayat
	rs, err := dbQuery(
		"SELECT id,surat_id,status_lama,status_baru,pengguna_id,pengguna_nama,pengguna_peran,waktu,catatan FROM riwayat_surat WHERE surat_id=? ORDER BY id DESC",
		suratID,
	)
	if err != nil {
		return nil
	}
	defer rs.Close()
	for rs.Next() {
		var r Riwayat
		var w string
		if rs.Scan(&r.ID, &r.SuratID, &r.StatusLama, &r.StatusBaru, &r.PenggunaID, &r.PenggunaNama, &r.PenggunaPeran, &w, &r.Catatan) == nil {
			r.Waktu, _ = time.Parse(time.RFC3339, w)
			out = append(out, r)
		}
	}
	return out
}

func catat(u, a string) {
	if _, err := dbExec("INSERT INTO log(waktu,peran,aksi) VALUES(?,?,?)", time.Now().Format(time.RFC3339), u, a); err != nil {
		log.Println("catat log:", err)
	}
}

func daftarLog() []Log {
	var out []Log
	rs, err := dbQuery("SELECT waktu,peran,aksi FROM log ORDER BY id DESC LIMIT 100")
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
	rs, err := dbQuery("SELECT kode,nama,isi FROM template ORDER BY kode")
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

func (s *Surat) StatusInfo() StatusKet {
	if s.Arah == "masuk" {
		switch s.Status {
		case "Baru":
			return StatusKet{"Surat sudah dicatat, belum didisposisi", "Ketua Umum menelaah dan memberi disposisi"}
		case "Didisposisi":
			return StatusKet{"Arahan sudah diberikan kepada pihak terkait", "Pihak penerima menindaklanjuti"}
		case "Selesai":
			return StatusKet{"Tindak lanjut surat sudah diselesaikan", "Arsipkan/pantau sebagai riwayat"}
		}
		return StatusKet{s.Status, "-"}
	}
	switch s.Status {
	case "Draf":
		return StatusKet{"Surat sedang dibuat dan belum diajukan", "Lengkapi/edit lalu ajukan"}
	case "Diajukan":
		return StatusKet{"Menunggu pemeriksaan Ketua Umum", "Ketua memeriksa"}
	case "Revisi":
		return StatusKet{"Dikembalikan untuk diperbaiki", "Pengaju memperbaiki sesuai catatan"}
	case "Disetujui":
		return StatusKet{"Isi surat disetujui", "Lanjut ke penandatanganan"}
	case "Ditandatangani":
		return StatusKet{"Surat sudah ditandatangani", "Sekretaris memproses pengiriman"}
	case "Terkirim":
		return StatusKet{"Surat sudah dikirim ke tujuan", "Pantau balasan jika diperlukan"}
	}
	return StatusKet{s.Status, "-"}
}

func (s *Surat) ArtiStatus() string         { return s.StatusInfo().Arti }
func (s *Surat) TindakanBerikutnya() string { return s.StatusInfo().Berikutnya }
func (s *Surat) BalasanLabel() string {
	switch s.BalasanStatus {
	case "menunggu":
		return "Menunggu balasan"
	case "sudah":
		return "Sudah dibalas"
	default:
		return "Tidak diperlukan"
	}
}
func (s *Surat) BerkasExt() string {
	return strings.ToLower(filepath.Ext(s.Berkas))
}
func (s *Surat) HasPreview() bool {
	if s.BerkasPreview != "" {
		return true
	}
	ext := s.BerkasExt()
	return ext == ".pdf" || ext == ".jpg" || ext == ".jpeg" || ext == ".png"
}

func (r Row) pemilikAtauSekretaris() bool {
	if r.Role == "Sekretaris" {
		return true
	}
	return r.Role == "Panitia" && r.UserID > 0 && r.DibuatOlehID == r.UserID
}

func (r Row) BisaUbah() bool {
	if r.Deleted {
		return false
	}
	if r.Arah == "masuk" {
		return r.Status == "Baru" && r.Role == "Sekretaris"
	}
	return (r.Status == "Draf" || r.Status == "Revisi") && r.pemilikAtauSekretaris()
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
			if r.pemilikAtauSekretaris() {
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

func izin(role string, userID int, s *Surat, k string) bool {
	for _, o := range (Row{s, role, userID}).Opsi() {
		if o.Kode == k {
			return true
		}
	}
	return false
}

func needsInitialSetup() bool {
	var n int
	if err := dbQueryRow("SELECT COUNT(*) FROM pengguna WHERE password_hash <> '' AND aktif = 1").Scan(&n); err != nil {
		return true
	}
	return n == 0
}

func completeInitialSetup(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password minimal 8 karakter")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("gagal melakukan hash password awal: %w", err)
	}
	now := time.Now().Format(time.RFC3339)
	res, err := dbExec(
		"UPDATE pengguna SET password_hash=?, dibuat=CASE WHEN dibuat='' THEN ? ELSE dibuat END WHERE password_hash=''",
		string(hash), now,
	)
	if err != nil {
		return fmt.Errorf("gagal menyimpan password awal: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("setup awal sudah selesai sebelumnya")
	}
	return nil
}

func seedUsers() error {
	var n int
	if err := dbQueryRow("SELECT COUNT(*) FROM pengguna").Scan(&n); err != nil {
		return fmt.Errorf("gagal memeriksa tabel pengguna: %w", err)
	}
	if n == 0 {
		now := time.Now().Format(time.RFC3339)
		for _, p := range [][2]string{
			{"Sekretaris HIMARU", "Sekretaris"},
			{"Ketua Umum HIMARU", "Ketua"},
			{"Panitia HIMFEST", "Panitia"},
		} {
			if _, err := dbExec(
				"INSERT INTO pengguna(nama,peran,username,aktif,dibuat) VALUES(?,?,?,?,?)",
				p[0], p[1], strings.ToLower(p[1]), 1, now,
			); err != nil {
				return fmt.Errorf("gagal membuat pengguna awal: %w", err)
			}
		}
	}

	// Ensure all existing pengguna rows have a username.
	rs, err := dbQuery("SELECT id, peran, username, password_hash FROM pengguna")
	if err != nil {
		return fmt.Errorf("gagal membaca data pengguna: %w", err)
	}
	type up struct {
		id       int
		peran    string
		username string
		hash     string
	}
	var list []up
	for rs.Next() {
		var u up
		if err := rs.Scan(&u.id, &u.peran, &u.username, &u.hash); err != nil {
			rs.Close()
			return fmt.Errorf("gagal memindai pengguna: %w", err)
		}
		list = append(list, u)
	}
	rs.Close()

	for _, u := range list {
		if u.username == "" {
			uname := strings.ToLower(u.peran)
			if _, err := dbExec("UPDATE pengguna SET username=? WHERE id=?", uname, u.id); err != nil {
				return fmt.Errorf("gagal mengisi username pengguna %d: %w", u.id, err)
			}
		}
	}

	// Only initialize missing password_hash when HIMARU_INIT_PASSWORD is explicitly provided.
	// Otherwise, the first-time /setup page must be used to set initial passwords securely.
	if initPass := os.Getenv("HIMARU_INIT_PASSWORD"); initPass != "" {
		var needHash bool
		for _, u := range list {
			if u.hash == "" {
				needHash = true
				break
			}
		}
		if needHash {
			h, err := bcrypt.GenerateFromPassword([]byte(initPass), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("gagal melakukan hash password awal: %w", err)
			}
			now := time.Now().Format(time.RFC3339)
			for _, u := range list {
				if u.hash == "" {
					if _, err := dbExec(
						"UPDATE pengguna SET password_hash=?, dibuat=CASE WHEN dibuat='' THEN ? ELSE dibuat END WHERE id=?",
						string(h), now, u.id,
					); err != nil {
						return fmt.Errorf("gagal menyimpan hash password pengguna %d: %w", u.id, err)
					}
				}
			}
		}
	}
	return nil
}

func seed() error {
	if err := seedUsers(); err != nil {
		return err
	}

	for _, t := range defaultTemplates {
		dbExec("INSERT INTO template(kode,nama,isi) VALUES(?,?,?) ON CONFLICT(kode) DO NOTHING", t.Kode, t.Nama, t.Isi)
	}

	var n int
	dbQueryRow("SELECT COUNT(*) FROM surat").Scan(&n)
	if n > 0 {
		return nil
	}
	now := time.Now()
	h := func(j int) time.Time { return now.Add(-time.Duration(j) * time.Hour) }
	isi := "Yth. (tujuan)\n\nDengan hormat,\nHIMARU akan menyelenggarakan (kegiatan). Kami memohon kesediaan Bapak/Ibu untuk mendukung kegiatan tersebut.\n\nDemikian surat ini kami sampaikan. Terima kasih."
	for _, s := range []*Surat{
		{Arah: "keluar", Nomor: "001/SPN/HIMARU/X/2026", Perihal: "Permohonan sponsor HIMFEST", Pihak: "PT Rembang Jaya", Jenis: "SPN", Kegiatan: "HIMFEST", Status: "Terkirim", BalasanStatus: "menunggu", Isi: isi, TTDOleh: "Ketua", TTDWaktu: h(700), Dibuat: h(720), Diubah: h(700)},
		{Arah: "keluar", Nomor: "002/UND/HIMARU/XI/2026", Perihal: "Undangan media partner HIMFEST", Pihak: "Radio Kampus UNNES", Jenis: "UND", Kegiatan: "HIMFEST", Status: "Terkirim", Balasan: true, BalasanStatus: "sudah", Isi: isi, TTDOleh: "Ketua", TTDWaktu: h(280), Dibuat: h(290), Diubah: h(280)},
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
	dbExec("UPDATE nomor SET terakhir=2 WHERE id=1")
	return nil
}

func stat(bulan, tahun string) Stat {
	var st Stat
	nums := map[int]int{}
	for _, s := range ambil("1=1") {
		if s.Nomor != "" {
			var n int
			fmt.Sscanf(s.Nomor, "%d", &n)
			nums[n]++
			st.Terbit++
		}
		if !cocokPeriode(s.Dibuat, bulan, tahun) {
			continue
		}
		if s.Deleted {
			st.Sampah++
			continue
		}
		st.Total++
		if s.Arah == "masuk" {
			st.Masuk++
			if s.Status == "Baru" {
				st.BelumDisposisi++
			}
		} else {
			st.Keluar++
			if s.Status == "Diajukan" || s.Status == "Disetujui" {
				st.BelumTTD++
			}
		}
		if s.Telat() {
			st.Telat++
		}
		if s.Arah == "keluar" && s.Status == "Terkirim" && s.BalasanStatus == "menunggu" {
			st.MenungguBalasan++
		}
	}
	for _, c := range nums {
		if c > 1 {
			st.Ganda++
		}
	}
	dbQueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&st.Terakhir)
	dbQueryRow("SELECT COUNT(*) FROM template").Scan(&st.Templat)
	st.Terlewat = st.Terakhir - len(nums)
	return st
}

func cocokPeriode(t time.Time, bulan, tahun string) bool {
	if t.IsZero() {
		return bulan == "" && tahun == ""
	}
	if tahun != "" && fmt.Sprintf("%d", t.Year()) != tahun {
		return false
	}
	if bulan != "" && fmt.Sprintf("%02d", int(t.Month())) != bulan {
		return false
	}
	return true
}

func daftarTahun() []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ambil("1=1") {
		if !s.Dibuat.IsZero() {
			y := fmt.Sprintf("%d", s.Dibuat.Year())
			if !seen[y] {
				seen[y] = true
				out = append(out, y)
			}
		}
	}
	return out
}

func setujui(id int, jenis string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now()
	var seq int
	if isPostgres() {
		// PostgreSQL mengunci baris id=1 secara eksklusif hingga Commit/Rollback.
		if err = txQueryRow(tx, "UPDATE nomor SET terakhir=terakhir+1 WHERE id=1 RETURNING terakhir").Scan(&seq); err != nil {
			return err
		}
	} else {
		if _, err = txExec(tx, "UPDATE nomor SET terakhir=terakhir+1 WHERE id=1"); err != nil {
			return err
		}
		if err = txQueryRow(tx, "SELECT terakhir FROM nomor WHERE id=1").Scan(&seq); err != nil {
			return err
		}
	}

	no := fmt.Sprintf("%03d/%s/HIMARU/%s/%d", seq, jenis, romawi[now.Month()-1], now.Year())
	res, err := txExec(tx, "UPDATE surat SET nomor=?,status='Disetujui',diubah=? WHERE id=? AND status='Diajukan'", no, now.Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("surat sudah diproses")
	}
	return tx.Commit()
}

func backupDB(destPath string) error {
	if isPostgres() {
		return fmt.Errorf("backup file .db hanya didukung pada mode SQLite lokal")
	}
	clean := filepath.Clean(destPath)
	if strings.ContainsAny(clean, "\x00\r\n") {
		return fmt.Errorf("path backup tidak valid")
	}
	abs, err := filepath.Abs(clean)
	if err != nil {
		return fmt.Errorf("path backup tidak valid: %w", err)
	}
	if _, err := os.Stat(abs); err == nil {
		return fmt.Errorf("file tujuan backup sudah ada")
	}
	escaped := strings.ReplaceAll(abs, "'", "''")
	_, err = DB.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped))
	return err
}

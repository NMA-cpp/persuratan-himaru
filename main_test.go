package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type testClient struct {
	mux     *http.ServeMux
	cookies map[string]*http.Cookie
}

func newTestClient(mux *http.ServeMux) *testClient {
	return &testClient{mux: mux, cookies: map[string]*http.Cookie{}}
}

func (c *testClient) do(req *http.Request) *http.Response {
	if req.RemoteAddr == "" {
		req.RemoteAddr = "192.0.2.10:12345"
	}
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	resp := rec.Result()
	for _, ck := range resp.Cookies() {
		if ck.MaxAge < 0 || ck.Value == "" {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
	}
	return resp
}

func (c *testClient) get(path string) *http.Response {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	return c.do(req)
}

func (c *testClient) postForm(path string, vals url.Values) *http.Response {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(vals.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req)
}

func setupTestApp(t *testing.T) (*http.ServeMux, func()) {
	t.Helper()
	resetLoginLimiter()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	uploadPath := filepath.Join(tmpDir, "uploads")

	t.Setenv("HIMARU_UPLOAD_DIR", uploadPath)
	t.Setenv("HIMARU_DOCX_TEMPLATE_DIR", filepath.Join(tmpDir, "templates_docx"))
	t.Setenv("HIMARU_INIT_PASSWORD", "testpass123")

	db, err := openAndMigrate(dbPath)
	if err != nil {
		t.Fatalf("openAndMigrate failed: %v", err)
	}

	return newMux(), func() {
		db.Close()
	}
}

func loginAs(t *testing.T, c *testClient, username, password string) string {
	t.Helper()
	resp := c.postForm("/login", url.Values{"username": {username}, "password": {password}})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on login for %s, got %d", username, resp.StatusCode)
	}
	return getCSRF(t, c)
}

func getCSRF(t *testing.T, c *testClient) string {
	t.Helper()
	resp := c.get("/ringkasan")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	re := regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)
	m := re.FindSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("csrf_token not found in /ringkasan (status %d)", resp.StatusCode)
	}
	return string(m[1])
}

func TestLegacyMigrationPreservesDataAndDropsUniquePeran(t *testing.T) {
	resetLoginLimiter()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "legacy.db")

	rawDB, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rawDB.Exec(`
		CREATE TABLE surat(id INTEGER PRIMARY KEY AUTOINCREMENT, arah TEXT NOT NULL DEFAULT '', nomor TEXT NOT NULL DEFAULT '', perihal TEXT NOT NULL DEFAULT '', pihak TEXT NOT NULL DEFAULT '', jenis TEXT NOT NULL DEFAULT '', kegiatan TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '', isi TEXT NOT NULL DEFAULT '', berkas TEXT NOT NULL DEFAULT '', catatan TEXT NOT NULL DEFAULT '', disposisi TEXT NOT NULL DEFAULT '', ttd TEXT NOT NULL DEFAULT '', ttd_oleh TEXT NOT NULL DEFAULT '', ttd_waktu TEXT NOT NULL DEFAULT '', dibuat TEXT NOT NULL DEFAULT '', diubah TEXT NOT NULL DEFAULT '', balasan INTEGER NOT NULL DEFAULT 0, birokrasi INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE pengguna(id INTEGER PRIMARY KEY AUTOINCREMENT, nama TEXT NOT NULL, peran TEXT NOT NULL UNIQUE);
		INSERT INTO pengguna(nama, peran) VALUES('Sekretaris Lama', 'Sekretaris'), ('Ketua Lama', 'Ketua'), ('Panitia Lama', 'Panitia');
		INSERT INTO surat(arah, nomor, perihal, pihak, status) VALUES('keluar', '001/UND/HIMARU/I/2026', 'Surat Lama', 'UNNES', 'Terkirim');
	`)
	if err != nil {
		t.Fatal(err)
	}
	rawDB.Close()

	t.Setenv("HIMARU_INIT_PASSWORD", "migrasi123")
	db, err := openAndMigrate(dbPath)
	if err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	defer db.Close()

	// Idempotent second run
	if err := migrate(db); err != nil {
		t.Fatalf("second migrate failed: %v", err)
	}

	hasUnique, err := hasUniquePeranConstraint(db)
	if err != nil {
		t.Fatal(err)
	}
	if hasUnique {
		t.Fatalf("expected UNIQUE constraint on pengguna.peran to be removed")
	}

	var perihal string
	if err := db.QueryRow("SELECT perihal FROM surat WHERE nomor='001/UND/HIMARU/I/2026'").Scan(&perihal); err != nil {
		t.Fatalf("legacy surat lost: %v", err)
	}
	if perihal != "Surat Lama" {
		t.Fatalf("unexpected perihal: %s", perihal)
	}

	var nama, uname, hash string
	if err := db.QueryRow("SELECT nama, username, password_hash FROM pengguna WHERE peran='Sekretaris'").Scan(&nama, &uname, &hash); err != nil {
		t.Fatal(err)
	}
	if nama != "Sekretaris Lama" || uname != "sekretaris" || hash == "" {
		t.Fatalf("expected preserved legacy user, got %q %q %q", nama, uname, hash)
	}
}

func TestMultipleUsersWithSameRole(t *testing.T) {
	resetLoginLimiter()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "multi.db")
	t.Setenv("HIMARU_INIT_PASSWORD", "testpass123")

	db, err := openAndMigrate(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	h, err := bcrypt.GenerateFromPassword([]byte("panitia2pass"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		"INSERT INTO pengguna(nama, peran, username, password_hash, aktif, dibuat) VALUES(?,?,?,?,1,?)",
		"Panitia Acara", "Panitia", "panitia2", string(h), time.Now().Format(time.RFC3339),
	); err != nil {
		t.Fatalf("failed inserting second user with same role Panitia: %v", err)
	}

	// Duplicate username must still be rejected
	if _, err := db.Exec(
		"INSERT INTO pengguna(nama, peran, username, password_hash, aktif, dibuat) VALUES(?,?,?,?,1,?)",
		"Duplikat", "Panitia", "panitia2", string(h), time.Now().Format(time.RFC3339),
	); err == nil {
		t.Fatalf("expected error on duplicate username")
	}
	db.Close()

	// Re-open and check DISTINCT roles count
	db, err = openAndMigrate(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if len(roles) != 3 {
		t.Fatalf("expected 3 distinct roles, got %v", roles)
	}

	mux := newMux()
	c := newTestClient(mux)
	_ = loginAs(t, c, "panitia2", "panitia2pass")
}

func TestNoDefaultPasswordAndInitialSetup(t *testing.T) {
	resetLoginLimiter()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "setup.db")
	t.Setenv("HIMARU_INIT_PASSWORD", "")

	db, err := openAndMigrate(dbPath)
	if err != nil {
		t.Fatalf("openAndMigrate failed: %v", err)
	}
	defer db.Close()

	if !needsInitialSetup() {
		t.Fatalf("expected needsInitialSetup() to be true when HIMARU_INIT_PASSWORD is empty")
	}

	mux := newMux()
	c := newTestClient(mux)

	// /login redirects to /setup when setup is not complete
	resp := c.get("/login")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/setup" {
		t.Fatalf("expected /login to redirect to /setup, got %d (%s)", resp.StatusCode, resp.Header.Get("Location"))
	}

	// POST /login is blocked before setup (and old default password does not exist)
	resp = c.postForm("/login", url.Values{"username": {"sekretaris"}, "password": {"himaru2026"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on /login before setup, got %d", resp.StatusCode)
	}

	// Short password rejected on /setup
	resp = c.postForm("/setup", url.Values{"password": {"123"}, "confirm": {"123"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password on /setup, got %d", resp.StatusCode)
	}

	// Valid setup succeeds
	resp = c.postForm("/setup", url.Values{"password": {"Am4nSekali!"}, "confirm": {"Am4nSekali!"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expected 303 to /login after setup, got %d", resp.StatusCode)
	}

	// /setup is now locked
	resp = c.postForm("/setup", url.Values{"password": {"LainLagi123"}, "confirm": {"LainLagi123"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on /setup after completion, got %d", resp.StatusCode)
	}

	// Old hardcoded password must fail; new password must work
	resp = c.postForm("/login", url.Values{"username": {"sekretaris"}, "password": {"himaru2026"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for old default password, got %d", resp.StatusCode)
	}
	_ = loginAs(t, c, "sekretaris", "Am4nSekali!")
}

func TestLoginRateLimiting(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	c := newTestClient(mux)
	for i := 0; i < maxLoginAttempts; i++ {
		resp := c.postForm("/login", url.Values{"username": {"ketua"}, "password": {"salah"}})
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, resp.StatusCode)
		}
	}

	// Next attempt must be rate-limited (429) even with correct password
	resp := c.postForm("/login", url.Values{"username": {"ketua"}, "password": {"testpass123"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d", resp.StatusCode)
	}
}

func TestAuthSessionAndLogout(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	c := newTestClient(mux)

	resp := c.get("/ringkasan")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expected redirect to /login, got %d (%s)", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp = c.postForm("/surat/simpan", url.Values{"perihal": {"x"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated POST, got %d", resp.StatusCode)
	}

	csrf := loginAs(t, c, "ketua", "testpass123")
	if ck, ok := c.cookies[sessionCookieName]; !ok || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly SameSite=Lax session cookie, got %+v", ck)
	}

	resp = c.get("/peran?r=Sekretaris")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for removed /peran, got %d", resp.StatusCode)
	}

	resp = c.postForm("/logout", url.Values{})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", resp.StatusCode)
	}

	savedCookie := *c.cookies[sessionCookieName]
	resp = c.postForm("/logout", url.Values{"csrf_token": {csrf}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on logout, got %d", resp.StatusCode)
	}

	c2 := newTestClient(mux)
	c2.cookies[sessionCookieName] = &savedCookie
	resp = c2.get("/ringkasan")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expected revoked session to redirect to /login, got %d", resp.StatusCode)
	}
}

func TestInactiveAccountAndExpiredSessionCleanup(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	c := newTestClient(mux)
	_ = loginAs(t, c, "panitia", "testpass123")

	if _, err := DB.Exec("UPDATE pengguna SET aktif=0 WHERE username='panitia'"); err != nil {
		t.Fatal(err)
	}
	resp := c.get("/ringkasan")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expected inactive user session to be rejected, got %d", resp.StatusCode)
	}

	cSek := newTestClient(mux)
	_ = loginAs(t, cSek, "sekretaris", "testpass123")
	DB.Exec("UPDATE sesi SET kedaluwarsa=?", time.Now().Add(-1*time.Hour).Format(time.RFC3339))
	resp = cSek.get("/ringkasan")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expected expired session to be rejected, got %d", resp.StatusCode)
	}

	// Verify expired sessions are deleted by cleanupExpiredSessions
	cleanupExpiredSessions()
	var cnt int
	DB.QueryRow("SELECT COUNT(*) FROM sesi").Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("expected expired sessions to be cleaned up, remaining=%d", cnt)
	}
}

func TestRoleAuthorizationAndFullWorkflow(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	cPan := newTestClient(mux)
	csrfPan := loginAs(t, cPan, "panitia", "testpass123")

	cKet := newTestClient(mux)
	csrfKet := loginAs(t, cKet, "ketua", "testpass123")

	cSek := newTestClient(mux)
	csrfSek := loginAs(t, cSek, "sekretaris", "testpass123")

	for _, path := range []string{"/sampah", "/ekspor.csv", "/surat/form?arah=masuk"} {
		resp := cPan.get(path)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for Panitia on %s, got %d", path, resp.StatusCode)
		}
	}
	// Panitia cannot POST /backup
	resp := cPan.postForm("/backup", url.Values{"csrf_token": {csrfPan}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Panitia POST /backup, got %d", resp.StatusCode)
	}

	// Outgoing mail flow: Panitia creates draft -> ajukan -> Ketua setujui -> ttd -> Sekretaris kirim
	resp = cPan.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfPan},
		"arah":       {"keluar"},
		"perihal":    {"Permohonan Dana HIMFEST"},
		"pihak":      {"BEM UNNES"},
		"jenis":      {"PMH"},
		"kegiatan":   {"HIMFEST"},
		"isi":        {"Isi permohonan dana"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 creating draft, got %d", resp.StatusCode)
	}

	var id int
	if err := DB.QueryRow("SELECT id FROM surat WHERE perihal='Permohonan Dana HIMFEST'").Scan(&id); err != nil {
		t.Fatal(err)
	}

	resp = cPan.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfPan},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"ajukan"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on ajukan, got %d", resp.StatusCode)
	}

	resp = cPan.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfPan},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"setujui"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Panitia tries to approve, got %d", resp.StatusCode)
	}

	resp = cKet.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfKet},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"setujui"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on setujui, got %d", resp.StatusCode)
	}

	s := satu(id)
	if s.Status != "Disetujui" || !strings.HasPrefix(s.Nomor, "003/PMH/HIMARU/") {
		t.Fatalf("unexpected status/nomor after approve: %s / %s", s.Status, s.Nomor)
	}

	resp = cKet.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfKet},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"ttd"},
	})
	resp.Body.Close()
	s = satu(id)
	if s.Status != "Ditandatangani" || !strings.HasPrefix(s.TTD, "TTD-") {
		t.Fatalf("unexpected status/ttd after sign: %s / %s", s.Status, s.TTD)
	}

	resp = cSek.get("/verifikasi?kode=" + s.TTD)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "VALID.") {
		t.Fatalf("expected VALID on /verifikasi for %s", s.TTD)
	}

	resp = cSek.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfSek},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"kirim"},
	})
	resp.Body.Close()
	if satu(id).Status != "Terkirim" {
		t.Fatalf("expected Terkirim, got %s", satu(id).Status)
	}

	// Incoming mail flow: Sekretaris records -> Ketua disposisi -> Sekretaris selesai
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"arah":       {"masuk"},
		"perihal":    {"Undangan Dekanat"},
		"pihak":      {"FMIPA UNNES"},
		"kegiatan":   {"Kegiatan rutin"},
	})
	resp.Body.Close()
	var masukID int
	if err := DB.QueryRow("SELECT id FROM surat WHERE perihal='Undangan Dekanat'").Scan(&masukID); err != nil {
		t.Fatal(err)
	}
	resp = cKet.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfKet},
		"id":         {fmt.Sprintf("%d", masukID)},
		"aksi":       {"disposisi"},
		"divisi":     {"KESMA"},
	})
	resp.Body.Close()
	if satu(masukID).Status != "Didisposisi" || satu(masukID).Disposisi != "KESMA" {
		t.Fatalf("unexpected incoming mail after disposisi: %+v", satu(masukID))
	}
	resp = cSek.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfSek},
		"id":         {fmt.Sprintf("%d", masukID)},
		"aksi":       {"selesai"},
	})
	resp.Body.Close()
	if satu(masukID).Status != "Selesai" {
		t.Fatalf("expected Selesai, got %s", satu(masukID).Status)
	}

	// Sekretaris POST /backup with CSRF succeeds; GET /backup is rejected (405)
	resp = cSek.get("/backup")
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET /backup, got %d", resp.StatusCode)
	}
	resp = cSek.postForm("/backup", url.Values{"csrf_token": {csrfSek}})
	bBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(bBody) < 100 {
		t.Fatalf("expected valid sqlite backup, got %d (%d bytes)", resp.StatusCode, len(bBody))
	}
}

func TestConcurrentNumberingNoDuplicates(t *testing.T) {
	_, cleanup := setupTestApp(t)
	defer cleanup()

	const n = 10
	ids := make([]int, n)
	now := time.Now()
	for i := 0; i < n; i++ {
		id, err := masukkan(&Surat{
			Arah:     "keluar",
			Perihal:  fmt.Sprintf("Surat Concurrent %d", i),
			Pihak:    "Tujuan",
			Jenis:    "UND",
			Kegiatan: "HIMFEST",
			Status:   "Diajukan",
			Dibuat:   now,
			Diubah:   now,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for _, id := range ids {
		wg.Add(1)
		go func(suratID int) {
			defer wg.Done()
			if err := setujui(suratID, "UND"); err != nil {
				errs <- err
			}
		}(id)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent setujui error: %v", err)
	}

	seen := map[string]bool{}
	for _, id := range ids {
		s := satu(id)
		if s.Nomor == "" {
			t.Fatalf("surat %d got empty nomor", id)
		}
		if seen[s.Nomor] {
			t.Fatalf("duplicate nomor generated: %s", s.Nomor)
		}
		seen[s.Nomor] = true
	}
}

func TestUploadValidationAndProtectedDownload(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	cSek := newTestClient(mux)
	csrf := loginAs(t, cSek, "sekretaris", "testpass123")

	postUpload := func(filename string, content []byte) *http.Response {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		w.WriteField("csrf_token", csrf)
		w.WriteField("arah", "masuk")
		w.WriteField("perihal", "Uji Upload "+filename)
		w.WriteField("pihak", "Pengirim")
		w.WriteField("kegiatan", "HIMFEST")
		fw, err := w.CreateFormFile("berkas", filename)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(content)
		w.Close()

		req := httptest.NewRequest(http.MethodPost, "/surat/simpan", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return cSek.do(req)
	}

	resp := postUpload("evil.html", []byte("<script>alert(1)</script>"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for .html upload, got %d", resp.StatusCode)
	}

	resp = postUpload("dokumen.pdf", []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 for valid .pdf upload, got %d", resp.StatusCode)
	}

	var berkas string
	if err := DB.QueryRow("SELECT berkas FROM surat WHERE perihal='Uji Upload dokumen.pdf'").Scan(&berkas); err != nil {
		t.Fatal(err)
	}
	if berkas == "" || !strings.HasSuffix(berkas, ".pdf") {
		t.Fatalf("expected saved pdf filename, got %q", berkas)
	}

	anon := newTestClient(mux)
	resp = anon.get("/berkas/" + berkas)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected redirect to /login for unauthenticated /berkas/, got %d", resp.StatusCode)
	}

	resp = cSek.get("/berkas/" + berkas)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected 200 with nosniff header, got %d (%s)", resp.StatusCode, resp.Header.Get("X-Content-Type-Options"))
	}

	_ = os.RemoveAll(uploadDir())
}

func TestDetailPageOwnershipAndHistory(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	h, err := bcrypt.GenerateFromPassword([]byte("testpass123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(
		"INSERT INTO pengguna(nama, peran, username, password_hash, aktif, dibuat) VALUES(?,?,?,?,1,?)",
		"Panitia Lain", "Panitia", "panitia2", string(h), time.Now().Format(time.RFC3339),
	); err != nil {
		t.Fatal(err)
	}

	cPan1 := newTestClient(mux)
	csrf1 := loginAs(t, cPan1, "panitia", "testpass123")

	cPan2 := newTestClient(mux)
	csrf2 := loginAs(t, cPan2, "panitia2", "testpass123")

	cSek := newTestClient(mux)
	_ = loginAs(t, cSek, "sekretaris", "testpass123")

	// Panitia 1 creates draft
	resp := cPan1.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrf1},
		"arah":       {"keluar"},
		"perihal":    {"Draf Pribadi Panitia 1"},
		"pihak":      {"Sponsor A"},
		"jenis":      {"SPN"},
		"kegiatan":   {"HIMFEST"},
		"isi":        {"Isi draf"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", resp.StatusCode)
	}

	var id int
	if err := DB.QueryRow("SELECT id FROM surat WHERE perihal='Draf Pribadi Panitia 1'").Scan(&id); err != nil {
		t.Fatal(err)
	}

	// Panitia 1 can view detail and sees status meaning + history
	resp = cPan1.get(fmt.Sprintf("/surat/detail?id=%d", id))
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Surat sedang dibuat dan belum diajukan") {
		t.Fatalf("expected 200 with status meaning on detail page, got %d", resp.StatusCode)
	}

	// Panitia 2 cannot view, edit, or submit Panitia 1's draft
	for _, path := range []string{
		fmt.Sprintf("/surat/detail?id=%d", id),
		fmt.Sprintf("/surat/form?id=%d", id),
	} {
		resp = cPan2.get(path)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for panitia2 on %s, got %d", path, resp.StatusCode)
		}
	}
	resp = cPan2.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrf2},
		"id":         {fmt.Sprintf("%d", id)},
		"aksi":       {"ajukan"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when panitia2 tries to submit panitia1 draft, got %d", resp.StatusCode)
	}

	// Sekretaris can view Panitia 1's draft
	resp = cSek.get(fmt.Sprintf("/surat/detail?id=%d", id))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for Sekretaris viewing draft, got %d", resp.StatusCode)
	}
}

func TestReplyStatusThreeStates(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	cSek := newTestClient(mux)
	csrfSek := loginAs(t, cSek, "sekretaris", "testpass123")

	var id int
	if err := DB.QueryRow("SELECT id FROM surat WHERE status='Terkirim' LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}

	for _, st := range []string{"tidak_perlu", "menunggu", "sudah"} {
		resp := cSek.postForm("/surat/aksi", url.Values{
			"csrf_token":     {csrfSek},
			"id":             {fmt.Sprintf("%d", id)},
			"aksi":           {"balasan"},
			"balasan_status": {st},
		})
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("expected 303 setting balasan_status=%s, got %d", st, resp.StatusCode)
		}
		s := satu(id)
		if s.BalasanStatus != st {
			t.Fatalf("expected balasan_status %s, got %s", st, s.BalasanStatus)
		}
	}
}

func TestDummyDocxGenerationAndPreviewFallback(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	if err := ensureDummyDocxTemplates(); err != nil {
		t.Fatal(err)
	}
	for _, spec := range dummyDocxSpecs {
		p := filepath.Join(docxTemplateDir(), spec.Kode+".docx")
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing dummy template %s: %v", spec.Kode, err)
		}
	}

	cSek := newTestClient(mux)
	csrfSek := loginAs(t, cSek, "sekretaris", "testpass123")

	// Force missing soffice to test graceful fallback
	t.Setenv("HIMARU_SOFFICE_BIN", filepath.Join(t.TempDir(), "nonexistent-soffice"))

	resp := cSek.postForm("/surat/simpan", url.Values{
		"csrf_token":            {csrfSek},
		"arah":                  {"keluar"},
		"perihal":               {"Undangan Rapat Akbar"},
		"pihak":                 {"Ketua BEM UNNES"},
		"alamat_tujuan":         {"Gedung PKM UNNES"},
		"jenis":                 {"UND"},
		"kegiatan":              {"HIMFEST"},
		"tanggal_kegiatan":      {"20 Desember 2026"},
		"tempat_kegiatan":       {"Aula UNNES"},
		"nama_penandatangan":    {"Budi Santoso"},
		"jabatan_penandatangan": {"Ketua Umum HIMARU"},
		"isi":                   {"Mohon hadir tepat waktu."},
		"buat_docx":             {"on"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 creating docx surat, got %d", resp.StatusCode)
	}

	var id int
	var berkas string
	if err := DB.QueryRow("SELECT id, berkas FROM surat WHERE perihal='Undangan Rapat Akbar'").Scan(&id, &berkas); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(berkas, ".docx") {
		t.Fatalf("expected generated .docx file, got %q", berkas)
	}

	// Verify DOCX content has replaced placeholders and dummy notice
	zr, err := zip.OpenReader(filepath.Join(uploadDir(), berkas))
	if err != nil {
		t.Fatalf("failed opening generated docx zip: %v", err)
	}
	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			docXML = string(b)
		}
	}
	zr.Close()
	for _, want := range []string{"TEMPLATE DUMMY SEMENTARA", "Undangan Rapat Akbar", "Ketua BEM UNNES", "Mohon hadir tepat waktu."} {
		if !strings.Contains(docXML, want) {
			t.Fatalf("generated docx missing %q", want)
		}
	}

	// Detail page shows fallback message and download still works
	resp = cSek.get(fmt.Sprintf("/surat/detail?id=%d", id))
	detailBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(detailBody), "Preview langsung belum tersedia") {
		t.Fatalf("expected preview unavailable notice on detail page")
	}

	resp = cSek.get("/berkas/" + berkas + "?mode=download")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 downloading docx, got %d", resp.StatusCode)
	}
}

func TestSafeAttachmentReplacement(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	cSek := newTestClient(mux)
	csrf := loginAs(t, cSek, "sekretaris", "testpass123")

	upload := func(id int, filename string, content []byte) *http.Response {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		w.WriteField("csrf_token", csrf)
		w.WriteField("id", fmt.Sprintf("%d", id))
		w.WriteField("arah", "keluar")
		w.WriteField("perihal", "Surat Ganti Lampiran")
		w.WriteField("pihak", "Tujuan")
		w.WriteField("jenis", "UMM")
		w.WriteField("kegiatan", "HIMFEST")
		fw, _ := w.CreateFormFile("berkas", filename)
		fw.Write(content)
		w.Close()
		req := httptest.NewRequest(http.MethodPost, "/surat/simpan", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return cSek.do(req)
	}

	resp := upload(0, "first.pdf", []byte("%PDF-1.4\nfirst\n"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on first upload, got %d", resp.StatusCode)
	}
	var id int
	var firstFile string
	DB.QueryRow("SELECT id, berkas FROM surat WHERE perihal='Surat Ganti Lampiran'").Scan(&id, &firstFile)

	// Invalid replacement must keep firstFile intact
	resp = upload(id, "bad.html", []byte("<script>x</script>"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid replacement, got %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(uploadDir(), firstFile)); err != nil {
		t.Fatalf("firstFile should still exist after failed replacement: %v", err)
	}

	// Valid replacement removes firstFile and keeps secondFile
	resp = upload(id, "second.pdf", []byte("%PDF-1.4\nsecond\n"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on valid replacement, got %d", resp.StatusCode)
	}
	secondFile := satu(id).Berkas
	if secondFile == "" || secondFile == firstFile {
		t.Fatalf("expected new berkas filename, got %q", secondFile)
	}
	if _, err := os.Stat(filepath.Join(uploadDir(), firstFile)); !os.IsNotExist(err) {
		t.Fatalf("expected old file %s to be removed after successful replacement", firstFile)
	}
	if _, err := os.Stat(filepath.Join(uploadDir(), secondFile)); err != nil {
		t.Fatalf("expected new file %s to exist", secondFile)
	}
}

func TestAuditFixesRegressionSuite(t *testing.T) {
	mux, cleanup := setupTestApp(t)
	defer cleanup()

	h, err := bcrypt.GenerateFromPassword([]byte("testpass123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(
		"INSERT INTO pengguna(nama, peran, username, password_hash, aktif, dibuat) VALUES(?,?,?,?,1,?)",
		"Panitia Dua", "Panitia", "panitia2", string(h), time.Now().Format(time.RFC3339),
	); err != nil {
		t.Fatal(err)
	}

	cPan1 := newTestClient(mux)
	csrf1 := loginAs(t, cPan1, "panitia", "testpass123")
	cPan2 := newTestClient(mux)
	_ = loginAs(t, cPan2, "panitia2", "testpass123")
	cKet := newTestClient(mux)
	csrfKet := loginAs(t, cKet, "ketua", "testpass123")
	cSek := newTestClient(mux)
	csrfSek := loginAs(t, cSek, "sekretaris", "testpass123")

	// 1 & 3: Approve regenerates DOCX with official number, preserves previous version, TTD does not overwrite, and back() keeps ?id=
	resp := cPan1.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrf1},
		"arah":       {"keluar"},
		"perihal":    {"Surat Regenerasi DOCX"},
		"pihak":      {"Mitra A"},
		"jenis":      {"UND"},
		"kegiatan":   {"HIMFEST"},
		"isi":        {"Mohon hadir."},
		"buat_docx":  {"on"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", resp.StatusCode)
	}
	var docID int
	DB.QueryRow("SELECT id FROM surat WHERE perihal='Surat Regenerasi DOCX'").Scan(&docID)
	draftDocx := satu(docID).Berkas

	// Panitia 2 must NOT see Panitia 1's Draf in /surat list
	resp = cPan2.get("/surat")
	listBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(listBody), "Surat Regenerasi DOCX") {
		t.Fatalf("panitia2 should not see panitia1 draft in /surat list")
	}

	// Submit with Referer=/surat/detail?id=X and check redirect preserves ?id=X
	req := httptest.NewRequest(http.MethodPost, "/surat/aksi", strings.NewReader(url.Values{
		"csrf_token": {csrf1},
		"id":         {fmt.Sprintf("%d", docID)},
		"aksi":       {"ajukan"},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", fmt.Sprintf("http://example.com/surat/detail?id=%d", docID))
	resp = cPan1.do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != fmt.Sprintf("/surat/detail?id=%d", docID) {
		t.Fatalf("expected redirect to /surat/detail?id=%d, got %d (%s)", docID, resp.StatusCode, resp.Header.Get("Location"))
	}

	// Ketua approves -> regenerates DOCX with official nomor & preserves draftDocx in BerkasSebelumnya
	resp = cKet.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfKet},
		"id":         {fmt.Sprintf("%d", docID)},
		"aksi":       {"setujui"},
	})
	resp.Body.Close()
	approved := satu(docID)
	if approved.Berkas == draftDocx || approved.BerkasSebelumnya != draftDocx {
		t.Fatalf("expected regenerated docx & preserved previous version; got berkas=%q prev=%q draft=%q", approved.Berkas, approved.BerkasSebelumnya, draftDocx)
	}
	// Verify official number is inside regenerated DOCX
	zr, err := zip.OpenReader(filepath.Join(uploadDir(), approved.Berkas))
	if err != nil {
		t.Fatal(err)
	}
	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			docXML = string(b)
		}
	}
	zr.Close()
	if !strings.Contains(docXML, approved.Nomor) {
		t.Fatalf("regenerated docx missing official nomor %q", approved.Nomor)
	}
	// Previous version still downloadable
	resp = cSek.get("/berkas/" + approved.BerkasSebelumnya + "?mode=download")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 downloading previous version, got %d", resp.StatusCode)
	}

	// Ketua TTD must NOT overwrite signed document
	resp = cKet.postForm("/surat/aksi", url.Values{
		"csrf_token": {csrfKet},
		"id":         {fmt.Sprintf("%d", docID)},
		"aksi":       {"ttd"},
	})
	resp.Body.Close()
	if satu(docID).Berkas != approved.Berkas {
		t.Fatalf("TTD must not overwrite approved berkas")
	}

	// 2: Edit draft with custom PDF keeps custom PDF when buat_docx is not checked
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	w.WriteField("csrf_token", csrfSek)
	w.WriteField("arah", "keluar")
	w.WriteField("perihal", "Draf Lampiran Kustom")
	w.WriteField("pihak", "Tujuan Kustom")
	w.WriteField("jenis", "UMM")
	w.WriteField("kegiatan", "HIMFEST")
	fw, _ := w.CreateFormFile("berkas", "custom.pdf")
	fw.Write([]byte("%PDF-1.4\ncustom\n"))
	w.Close()
	req = httptest.NewRequest(http.MethodPost, "/surat/simpan", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp = cSek.do(req)
	resp.Body.Close()

	var customID int
	DB.QueryRow("SELECT id FROM surat WHERE perihal='Draf Lampiran Kustom'").Scan(&customID)
	customPDF := satu(customID).Berkas

	// Edit form must not have buat_docx checked
	resp = cSek.get(fmt.Sprintf("/surat/form?id=%d", customID))
	formBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(formBody), `name="buat_docx" checked`) {
		t.Fatalf("buat_docx should not be checked by default when editing an existing draft")
	}
	// Edit perihal without buat_docx -> customPDF preserved
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"id":         {fmt.Sprintf("%d", customID)},
		"arah":       {"keluar"},
		"perihal":    {"Draf Lampiran Kustom Diedit"},
		"pihak":      {"Tujuan Kustom"},
		"jenis":      {"UMM"},
		"kegiatan":   {"HIMFEST"},
	})
	resp.Body.Close()
	if satu(customID).Berkas != customPDF {
		t.Fatalf("expected custom PDF %q to be preserved on edit, got %q", customPDF, satu(customID).Berkas)
	}

	// 4: Incoming mail invalid upload does not insert orphan row; valid Baru incoming mail can be edited by Sekretaris
	var bufBad bytes.Buffer
	wBad := multipart.NewWriter(&bufBad)
	wBad.WriteField("csrf_token", csrfSek)
	wBad.WriteField("arah", "masuk")
	wBad.WriteField("perihal", "Surat Masuk Gagal Upload")
	wBad.WriteField("pihak", "Pengirim")
	wBad.WriteField("kegiatan", "HIMFEST")
	fwBad, _ := wBad.CreateFormFile("berkas", "bad.html")
	fwBad.Write([]byte("<script>1</script>"))
	wBad.Close()
	req = httptest.NewRequest(http.MethodPost, "/surat/simpan", &bufBad)
	req.Header.Set("Content-Type", wBad.FormDataContentType())
	resp = cSek.do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid incoming upload, got %d", resp.StatusCode)
	}
	var orphanCount int
	DB.QueryRow("SELECT COUNT(*) FROM surat WHERE perihal='Surat Masuk Gagal Upload'").Scan(&orphanCount)
	if orphanCount != 0 {
		t.Fatalf("expected no orphan row on failed incoming upload, got %d", orphanCount)
	}

	// Create incoming Baru without file, then edit to add PDF
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"arah":       {"masuk"},
		"perihal":    {"Surat Masuk Baru"},
		"pihak":      {"Pengirim"},
		"kegiatan":   {"HIMFEST"},
	})
	resp.Body.Close()
	var masukID int
	DB.QueryRow("SELECT id FROM surat WHERE perihal='Surat Masuk Baru'").Scan(&masukID)

	var bufMasuk bytes.Buffer
	wMasuk := multipart.NewWriter(&bufMasuk)
	wMasuk.WriteField("csrf_token", csrfSek)
	wMasuk.WriteField("id", fmt.Sprintf("%d", masukID))
	wMasuk.WriteField("arah", "masuk")
	wMasuk.WriteField("perihal", "Surat Masuk Baru")
	wMasuk.WriteField("pihak", "Pengirim")
	wMasuk.WriteField("kegiatan", "HIMFEST")
	fwMasuk, _ := wMasuk.CreateFormFile("berkas", "scan.pdf")
	fwMasuk.Write([]byte("%PDF-1.4\nscan\n"))
	wMasuk.Close()
	req = httptest.NewRequest(http.MethodPost, "/surat/simpan", &bufMasuk)
	req.Header.Set("Content-Type", wMasuk.FormDataContentType())
	resp = cSek.do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || satu(masukID).Berkas == "" {
		t.Fatalf("expected Sekretaris to be able to attach file to Baru incoming mail, got %d", resp.StatusCode)
	}

	// 5: Empty jenis on outgoing letter must return 400
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"arah":       {"keluar"},
		"perihal":    {"Tanpa Jenis"},
		"pihak":      {"Tujuan"},
		"jenis":      {""},
		"kegiatan":   {"HIMFEST"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty jenis on outgoing mail, got %d", resp.StatusCode)
	}

	// 7: Custom text template without .docx file must fail clearly when buat_docx is checked
	resp = cSek.postForm("/template/simpan", url.Values{
		"csrf_token": {csrfSek},
		"kode":       {"SKP"},
		"nama":       {"Surat Keputusan"},
		"isi":        {"Menetapkan..."},
	})
	resp.Body.Close()
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"arah":       {"keluar"},
		"perihal":    {"SK Panitia"},
		"pihak":      {"Panitia"},
		"jenis":      {"SKP"},
		"kegiatan":   {"HIMFEST"},
		"buat_docx":  {"on"},
	})
	tplErrBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(tplErrBody), "belum tersedia") {
		t.Fatalf("expected 400 with clear missing DOCX template message, got %d", resp.StatusCode)
	}

	// 8: CSV export includes Status Balasan and sanitizes formula injection
	resp = cSek.postForm("/surat/simpan", url.Values{
		"csrf_token": {csrfSek},
		"arah":       {"masuk"},
		"perihal":    {`=HYPERLINK("http://evil","klik")`},
		"pihak":      {"Pengirim"},
		"kegiatan":   {"HIMFEST"},
	})
	resp.Body.Close()
	resp = cSek.get("/ekspor.csv")
	csvBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	csvStr := string(csvBody)
	if !strings.Contains(csvStr, "Status Balasan") || !strings.Contains(csvStr, `'=HYPERLINK`) {
		t.Fatalf("expected Status Balasan header and sanitized formula in CSV export")
	}
}

func loadDotEnvValue(key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	raw, err := os.ReadFile(".env")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimPrefix(line, "\ufeff")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		if key == "DATABASE_URL" && (strings.HasPrefix(line, "postgres://") || strings.HasPrefix(line, "postgresql://")) {
			return line
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

func TestPostgresMigrationIdempotent(t *testing.T) {
	if os.Getenv("HIMARU_RUN_PG_MIGRATION_TEST") != "1" {
		t.Skip("lewati tes integrasi PostgreSQL (setel HIMARU_RUN_PG_MIGRATION_TEST=1 untuk menjalankan)")
	}
	dsn := loadDotEnvValue("DATABASE_URL")
	if dsn == "" {
		t.Fatal("DATABASE_URL tidak ditemukan pada environment atau .env")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("gagal membuka koneksi PostgreSQL")
	}
	defer db.Close()

	if err := migratePostgres(db); err != nil {
		t.Fatalf("migratePostgres ke-1 gagal: %v", err)
	}
	if err := migratePostgres(db); err != nil {
		t.Fatalf("migratePostgres ke-2 gagal (tidak idempotent): %v", err)
	}

	schema, err := auditPostgresSchema(db)
	if err != nil {
		t.Fatalf("auditPostgresSchema gagal: %v", err)
	}
	for _, tbl := range []string{"surat", "pengguna", "sesi", "template", "log", "riwayat_surat", "nomor"} {
		if len(schema[tbl]) == 0 {
			t.Fatalf("tabel %s tidak ditemukan setelah migrasi", tbl)
		}
	}

	var tplCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM template").Scan(&tplCount); err != nil {
		t.Fatalf("gagal memeriksa tabel template: %v", err)
	}
	if tplCount < len(defaultTemplates) {
		t.Fatalf("expected minimal %d template bawaan, got %d", len(defaultTemplates), tplCount)
	}

	var terakhir int
	if err := db.QueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&terakhir); err != nil {
		t.Fatalf("baris awal nomor(id=1) tidak ditemukan: %v", err)
	}
}

func TestRebindQuery(t *testing.T) {
	orig := currentDialect
	defer func() { currentDialect = orig }()

	currentDialect = dialectSQLite
	q := "SELECT * FROM surat WHERE perihal='apa?' AND id=? AND status=?"
	if got := rebindQuery(q); got != q {
		t.Fatalf("SQLite query should not be modified, got %q", got)
	}

	currentDialect = dialectPostgres
	want := "SELECT * FROM surat WHERE perihal='apa?' AND id=$1 AND status=$2"
	if got := rebindQuery(q); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	qEsc := "UPDATE surat SET catatan='it''s ok? -- not comment', pihak=? WHERE id=? /* ? */"
	wantEsc := "UPDATE surat SET catatan='it''s ok? -- not comment', pihak=$1 WHERE id=$2 /* ? */"
	if got := rebindQuery(qEsc); got != wantEsc {
		t.Fatalf("expected %q, got %q", wantEsc, got)
	}
}

func TestSetujuiRollbackDoesNotLeakNomor(t *testing.T) {
	_, cleanup := setupTestApp(t)
	defer cleanup()

	var before int
	if err := dbQueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&before); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	id, err := masukkan(&Surat{
		Arah:     "keluar",
		Perihal:  "Uji rollback nomor",
		Pihak:    "Mitra",
		Jenis:    "UND",
		Kegiatan: "HIMFEST",
		Status:   "Draf", // bukan Diajukan
		Dibuat:   now,
		Diubah:   now,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := setujui(id, "UND"); err == nil {
		t.Fatal("expected error when approving non-Diajukan surat")
	}

	var after int
	if err := dbQueryRow("SELECT terakhir FROM nomor WHERE id=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("nomor.terakhir leaked on rollback: before=%d after=%d", before, after)
	}
}

func TestBackupDisabledInPostgresMode(t *testing.T) {
	orig := currentDialect
	defer func() { currentDialect = orig }()

	currentDialect = dialectPostgres
	if err := backupDB(filepath.Join(t.TempDir(), "should-not-exist.db")); err == nil {
		t.Fatal("expected backupDB to return error in PostgreSQL mode")
	}

	req := httptest.NewRequest(http.MethodPost, "/backup", nil)
	rec := httptest.NewRecorder()
	backupH(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 Not Implemented for backupH in PostgreSQL mode, got %d", rec.Code)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSupabaseStorageAdapter(t *testing.T) {
	stored := map[string][]byte{}
	storedCT := map[string]string{}

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			if r.Header.Get("Authorization") != "Bearer test-service-key" || r.Header.Get("apikey") != "test-service-key" {
				http.Error(rec, "unauthorized", http.StatusUnauthorized)
				return rec.Result(), nil
			}
			switch {
			case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/storage/v1/object/surat-himaru/"):
				name := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/surat-himaru/")
				body, _ := io.ReadAll(r.Body)
				stored[name] = body
				storedCT[name] = r.Header.Get("Content-Type")
				rec.WriteHeader(http.StatusOK)
			case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/storage/v1/object/authenticated/surat-himaru/"):
				name := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/authenticated/surat-himaru/")
				data, ok := stored[name]
				if !ok {
					http.NotFound(rec, r)
					return rec.Result(), nil
				}
				rec.Header().Set("Content-Type", storedCT[name])
				rec.Write(data)
			case r.Method == http.MethodDelete && r.URL.Path == "/storage/v1/object/surat-himaru":
				body, _ := io.ReadAll(r.Body)
				for k := range stored {
					if strings.Contains(string(body), k) {
						delete(stored, k)
						delete(storedCT, k)
					}
				}
				rec.WriteHeader(http.StatusOK)
			default:
				http.NotFound(rec, r)
			}
			return rec.Result(), nil
		}),
	}

	st := &supabaseStorage{
		baseURL:        "https://example.supabase.co",
		serviceRoleKey: "test-service-key",
		bucket:         "surat-himaru",
		client:         client,
	}

	if err := st.Save("../escape.pdf", []byte("bad"), "application/pdf"); err == nil {
		t.Fatal("expected error for path traversal object name")
	}

	payload := []byte("%PDF-1.4 test")
	if err := st.Save("1_123_abcd.pdf", payload, "application/pdf"); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, ct, err := st.Read("1_123_abcd.pdf")
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if !bytes.Equal(got, payload) || ct != "application/pdf" {
		t.Fatalf("unexpected Read result: ct=%q len=%d", ct, len(got))
	}
	if err := st.Delete("1_123_abcd.pdf"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, _, err := st.Read("1_123_abcd.pdf"); !os.IsNotExist(err) {
		t.Fatalf("expected os.ErrNotExist after Delete, got %v", err)
	}
}

func TestServerPort(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("HIMARU_PORT", "")
	if got := serverPort(); got != "8080" {
		t.Fatalf("expected fallback 8080, got %q", got)
	}

	t.Setenv("HIMARU_PORT", "9090")
	if got := serverPort(); got != "9090" {
		t.Fatalf("expected HIMARU_PORT 9090, got %q", got)
	}

	t.Setenv("PORT", "10000")
	if got := serverPort(); got != "10000" {
		t.Fatalf("expected PORT 10000 to take precedence, got %q", got)
	}
}

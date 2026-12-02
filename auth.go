package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "himaru_sesi"
	maxLoginAttempts  = 5
	loginWindow       = 15 * time.Minute
)

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxCSRF
)

type attemptInfo struct {
	count int
	until time.Time
}

var (
	loginMu       sync.Mutex
	loginAttempts = map[string]attemptInfo{}
)

func resetLoginLimiter() {
	loginMu.Lock()
	defer loginMu.Unlock()
	loginAttempts = map[string]attemptInfo{}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func isLoginBlocked(key string, now time.Time) bool {
	loginMu.Lock()
	defer loginMu.Unlock()
	info, ok := loginAttempts[key]
	if !ok {
		return false
	}
	if now.After(info.until) {
		delete(loginAttempts, key)
		return false
	}
	return info.count >= maxLoginAttempts
}

func recordLoginFailure(key string, now time.Time) {
	loginMu.Lock()
	defer loginMu.Unlock()
	info, ok := loginAttempts[key]
	if !ok || now.After(info.until) {
		loginAttempts[key] = attemptInfo{count: 1, until: now.Add(loginWindow)}
		return
	}
	info.count++
	info.until = now.Add(loginWindow)
	loginAttempts[key] = info
}

func clearLoginFailures(key string) {
	loginMu.Lock()
	defer loginMu.Unlock()
	delete(loginAttempts, key)
}

func sessionDuration() time.Duration {
	if v := os.Getenv("HIMARU_SESSION_HOURS"); v != "" {
		if h, err := strconv.Atoi(v); err == nil && h > 0 {
			return time.Duration(h) * time.Hour
		}
	}
	return 12 * time.Hour
}

func secureCookie() bool {
	return strings.EqualFold(os.Getenv("HIMARU_SECURE_COOKIE"), "true")
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func randomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func cleanupExpiredSessions() {
	if DB == nil {
		return
	}
	now := time.Now().Format(time.RFC3339)
	if _, err := DB.Exec("DELETE FROM sesi WHERE dicabut=1 OR kedaluwarsa <= ?", now); err != nil {
		log.Println("cleanup sesi:", err)
	}
}

func createSession(userID int) (rawToken, csrfToken string, exp time.Time, err error) {
	cleanupExpiredSessions()
	rawToken, err = randomToken(32)
	if err != nil {
		return "", "", time.Time{}, err
	}
	csrfToken, err = randomToken(24)
	if err != nil {
		return "", "", time.Time{}, err
	}
	now := time.Now()
	exp = now.Add(sessionDuration())
	_, err = DB.Exec(
		"INSERT INTO sesi(token_hash, pengguna_id, csrf_token, dibuat, kedaluwarsa, dicabut) VALUES(?,?,?,?,?,0)",
		hashToken(rawToken), userID, csrfToken, now.Format(time.RFC3339), exp.Format(time.RFC3339),
	)
	if err != nil {
		return "", "", time.Time{}, err
	}
	return rawToken, csrfToken, exp, nil
}

func getSessionUser(rawToken string) (*User, string, bool) {
	if rawToken == "" {
		return nil, "", false
	}
	var u User
	var aktif, dicabut int
	var csrf, expStr string
	err := DB.QueryRow(`
		SELECT p.id, p.nama, p.peran, p.username, p.aktif, s.csrf_token, s.kedaluwarsa, s.dicabut
		FROM sesi s
		JOIN pengguna p ON p.id = s.pengguna_id
		WHERE s.token_hash = ?
	`, hashToken(rawToken)).Scan(&u.ID, &u.Nama, &u.Peran, &u.Username, &aktif, &csrf, &expStr, &dicabut)
	if err != nil {
		return nil, "", false
	}
	if dicabut != 0 || aktif != 1 {
		return nil, "", false
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().After(exp) {
		return nil, "", false
	}
	u.Aktif = true
	return &u, csrf, true
}

func revokeSession(rawToken string) {
	if rawToken == "" {
		return
	}
	DB.Exec("UPDATE sesi SET dicabut=1 WHERE token_hash=?", hashToken(rawToken))
}

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(ctxUser).(*User)
	return u
}

func currentCSRF(r *http.Request) string {
	c, _ := r.Context().Value(ctxCSRF).(string)
	return c
}

func verifyCSRF(r *http.Request) bool {
	expected := currentCSRF(r)
	if expected == "" {
		return false
	}
	got := r.FormValue("csrf_token")
	if got == "" {
		got = r.Header.Get("X-CSRF-Token")
	}
	if len(got) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil {
			target := "/login"
			if needsInitialSetup() {
				target = "/setup"
			}
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, target, http.StatusSeeOther)
				return
			}
			http.Error(w, "Sesi tidak valid. Silakan login kembali.", http.StatusUnauthorized)
			return
		}
		u, csrf, ok := getSessionUser(c.Value)
		if !ok {
			clearSessionCookie(w)
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			http.Error(w, "Sesi berakhir atau akun nonaktif. Silakan login kembali.", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, u)
		ctx = context.WithValue(ctx, ctxCSRF, csrf)
		r = r.WithContext(ctx)

		if r.Method == http.MethodPost {
			ct := r.Header.Get("Content-Type")
			if strings.HasPrefix(ct, "multipart/form-data") {
				r.Body = http.MaxBytesReader(w, r.Body, maxUploadMemory)
				if err := r.ParseMultipartForm(maxUploadSize); err != nil {
					http.Error(w, "Ukuran unggahan terlalu besar (maksimal 5 MB).", http.StatusRequestEntityTooLarge)
					return
				}
			}
			if !verifyCSRF(r) {
				http.Error(w, "Token keamanan (CSRF) tidak valid. Muat ulang halaman.", http.StatusForbidden)
				return
			}
		}
		next(w, r)
	}
}

func withRole(allowed ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return withAuth(func(w http.ResponseWriter, r *http.Request) {
			u := currentUser(r)
			for _, role := range allowed {
				if u.Peran == role {
					next(w, r)
					return
				}
			}
			http.Error(w, "Akses ditolak untuk peran Anda.", http.StatusForbidden)
		})
	}
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureCookie(),
	})
}

func renderLogin(w http.ResponseWriter, errMsg, username string) {
	t, err := template.ParseFiles("templates/login.html")
	if err != nil {
		log.Println("parse login template:", err)
		http.Error(w, "Terjadi kesalahan sistem.", http.StatusInternalServerError)
		return
	}
	data := struct {
		Err, Username string
	}{errMsg, username}
	if err := t.Execute(w, data); err != nil {
		log.Println("execute login template:", err)
	}
}

func renderSetup(w http.ResponseWriter, errMsg string) {
	t, err := template.ParseFiles("templates/setup.html")
	if err != nil {
		log.Println("parse setup template:", err)
		http.Error(w, "Terjadi kesalahan sistem.", http.StatusInternalServerError)
		return
	}
	data := struct{ Err string }{errMsg}
	if err := t.Execute(w, data); err != nil {
		log.Println("execute setup template:", err)
	}
}

func setupH(w http.ResponseWriter, r *http.Request) {
	if !needsInitialSetup() {
		if r.Method == http.MethodGet {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		http.Error(w, "Setup awal sudah selesai.", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		renderSetup(w, "")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	pw := r.FormValue("password")
	confirm := r.FormValue("confirm")
	if len(pw) < 8 {
		w.WriteHeader(http.StatusBadRequest)
		renderSetup(w, "Password minimal 8 karakter.")
		return
	}
	if pw != confirm {
		w.WriteHeader(http.StatusBadRequest)
		renderSetup(w, "Konfirmasi password tidak cocok.")
		return
	}
	if err := completeInitialSetup(pw); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		renderSetup(w, err.Error())
		return
	}
	catat("Sistem", "Setup password awal akun selesai")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func loginH(w http.ResponseWriter, r *http.Request) {
	if needsInitialSetup() {
		if r.Method == http.MethodGet {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		http.Error(w, "Selesaikan setup awal di /setup terlebih dahulu.", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		if _, _, ok := getSessionUser(c.Value); ok {
			http.Redirect(w, r, "/ringkasan", http.StatusSeeOther)
			return
		}
	}
	if r.Method == http.MethodGet {
		renderLogin(w, "", "")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}

	username := strings.TrimSpace(strings.ToLower(r.FormValue("username")))
	password := r.FormValue("password")
	limitKey := clientIP(r) + "|" + username
	now := time.Now()
	if isLoginBlocked(limitKey, now) {
		catat("Anonim", "Login diblokir sementara (terlalu banyak percobaan): "+username)
		w.WriteHeader(http.StatusTooManyRequests)
		renderLogin(w, "Terlalu banyak percobaan login gagal. Coba lagi dalam 15 menit.", username)
		return
	}

	if username == "" || password == "" {
		renderLogin(w, "Username dan password wajib diisi.", username)
		return
	}

	var id int
	var nama, peran, hash string
	var aktif int
	err := DB.QueryRow(
		"SELECT id, nama, peran, password_hash, aktif FROM pengguna WHERE LOWER(username)=?",
		username,
	).Scan(&id, &nama, &peran, &hash, &aktif)
	if err != nil || aktif != 1 || hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		recordLoginFailure(limitKey, now)
		catat("Anonim", "Gagal login untuk username: "+username)
		w.WriteHeader(http.StatusUnauthorized)
		renderLogin(w, "Username atau password salah, atau akun nonaktif.", username)
		return
	}

	clearLoginFailures(limitKey)
	rawToken, _, exp, err := createSession(id)
	if err != nil {
		log.Println("create session:", err)
		http.Error(w, "Gagal membuat sesi.", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(time.Until(exp).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureCookie(),
	})
	catat(fmt.Sprintf("%s (%s)", nama, peran), "Login berhasil")
	http.Redirect(w, r, "/ringkasan", http.StatusSeeOther)
}

func logoutH(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	u := currentUser(r)
	if c, err := r.Cookie(sessionCookieName); err == nil {
		revokeSession(c.Value)
	}
	clearSessionCookie(w)
	if u != nil {
		catat(fmt.Sprintf("%s (%s)", u.Nama, u.Peran), "Logout")
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

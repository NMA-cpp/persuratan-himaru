package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultSupabaseBucket = "surat-himaru"

type fileStorage interface {
	Save(name string, data []byte, contentType string) error
	Read(name string) ([]byte, string, error)
	Delete(name string) error
}

var testStorageOverride fileStorage

func activeStorage() fileStorage {
	if testStorageOverride != nil {
		return testStorageOverride
	}
	if isPostgres() {
		bucket := strings.TrimSpace(os.Getenv("SUPABASE_BUCKET"))
		if bucket == "" {
			bucket = defaultSupabaseBucket
		}
		return &supabaseStorage{
			baseURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
			serviceRoleKey: strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
			bucket:         bucket,
			client:         &http.Client{Timeout: 30 * time.Second},
		}
	}
	return &localStorage{dir: uploadDir()}
}

func cleanObjectName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.ContainsAny(trimmed, "/\\\x00") {
		return "", fmt.Errorf("nama berkas tidak valid")
	}
	base := filepath.Base(trimmed)
	if base == "" || base == "." || base == ".." || base != trimmed {
		return "", fmt.Errorf("nama berkas tidak valid")
	}
	return base, nil
}

func contentTypeForExt(ext string, data []byte) string {
	switch strings.ToLower(ext) {
	case ".pdf":
		return "application/pdf"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".doc":
		return "application/msword"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	}
	if len(data) > 0 {
		n := len(data)
		if n > 512 {
			n = 512
		}
		return http.DetectContentType(data[:n])
	}
	return "application/octet-stream"
}

type localStorage struct {
	dir string
}

func (l *localStorage) Save(name string, data []byte, _ string) error {
	clean, err := cleanObjectName(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return fmt.Errorf("gagal menyiapkan folder penyimpanan")
	}
	if err := os.WriteFile(filepath.Join(l.dir, clean), data, 0o644); err != nil {
		return fmt.Errorf("gagal menyimpan berkas")
	}
	return nil
}

func (l *localStorage) Read(name string) ([]byte, string, error) {
	clean, err := cleanObjectName(name)
	if err != nil {
		return nil, "", os.ErrNotExist
	}
	data, err := os.ReadFile(filepath.Join(l.dir, clean))
	if err != nil {
		return nil, "", err
	}
	return data, contentTypeForExt(filepath.Ext(clean), data), nil
}

func (l *localStorage) Delete(name string) error {
	clean, err := cleanObjectName(name)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(l.dir, clean))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type supabaseStorage struct {
	baseURL        string
	serviceRoleKey string
	bucket         string
	client         *http.Client
}

func (s *supabaseStorage) configured() error {
	if s.baseURL == "" || s.serviceRoleKey == "" || s.bucket == "" {
		return fmt.Errorf("konfigurasi Supabase Storage (SUPABASE_URL / SUPABASE_SERVICE_ROLE_KEY) belum disetel")
	}
	return nil
}

func (s *supabaseStorage) setAuthHeaders(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+s.serviceRoleKey)
	req.Header.Set("apikey", s.serviceRoleKey)
}

func (s *supabaseStorage) doWithRetry(makeReq func() (*http.Request, error)) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := makeReq()
		if err != nil {
			return nil, err
		}
		resp, err := s.client.Do(req)
		if err == nil && resp.StatusCode < 500 {
			return resp, nil
		}
		if resp != nil {
			resp.Body.Close()
		}
		lastErr = err
		if lastErr == nil {
			lastErr = fmt.Errorf("status server %d", resp.StatusCode)
		}
		if attempt == 0 {
			time.Sleep(250 * time.Millisecond)
		}
	}
	return nil, lastErr
}

func (s *supabaseStorage) Save(name string, data []byte, contentType string) error {
	if err := s.configured(); err != nil {
		return err
	}
	clean, err := cleanObjectName(name)
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = contentTypeForExt(filepath.Ext(clean), data)
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, url.PathEscape(s.bucket), url.PathEscape(clean))
	resp, err := s.doWithRetry(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		s.setAuthHeaders(req)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("x-upsert", "true")
		return req, nil
	})
	if err != nil {
		return fmt.Errorf("gagal mengunggah berkas ke storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("storage menolak unggahan (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func (s *supabaseStorage) Read(name string) ([]byte, string, error) {
	if err := s.configured(); err != nil {
		return nil, "", err
	}
	clean, err := cleanObjectName(name)
	if err != nil {
		return nil, "", os.ErrNotExist
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/authenticated/%s/%s", s.baseURL, url.PathEscape(s.bucket), url.PathEscape(clean))
	resp, err := s.doWithRetry(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		s.setAuthHeaders(req)
		return req, nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("gagal membaca berkas dari storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
		return nil, "", os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("gagal mengunduh berkas dari storage (HTTP %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUploadSize*2+1))
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" || ct == "application/octet-stream" {
		ct = contentTypeForExt(filepath.Ext(clean), data)
	}
	return data, ct, nil
}

func (s *supabaseStorage) Delete(name string) error {
	if err := s.configured(); err != nil {
		return err
	}
	clean, err := cleanObjectName(name)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(struct {
		Prefixes []string `json:"prefixes"`
	}{Prefixes: []string{clean}})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s", s.baseURL, url.PathEscape(s.bucket))
	resp, err := s.doWithRetry(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodDelete, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		s.setAuthHeaders(req)
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		return fmt.Errorf("gagal menghapus berkas di storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("gagal menghapus berkas di storage (HTTP %d)", resp.StatusCode)
	}
	return nil
}

package client

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestShare(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello nps"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "inner.txt"), []byte("inner"), 0o644); err != nil {
		t.Fatalf("write inner: %v", err)
	}
	return root
}

func TestFileBrowserServesDirectoryAndFile(t *testing.T) {
	root := newTestShare(t)
	handler := http.StripPrefix("/files/", newFileBrowser(root, "", "/files/"))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/files/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("listing status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "hello.txt") || !strings.Contains(body, "sub/") {
		t.Fatalf("listing missing entries: %s", body)
	}
	if !strings.Contains(body, `href="/files/sub/"`) {
		t.Fatalf("listing link lost the configured prefix: %s", body)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/files/hello.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "hello nps" {
		t.Fatalf("file response = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/files/hello.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD response = %d len %d", rec.Code, rec.Body.Len())
	}
}

func TestFileBrowserRedirectsDirectoryWithoutSlash(t *testing.T) {
	root := newTestShare(t)
	handler := http.StripPrefix("/files/", newFileBrowser(root, "", "/files/"))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/files/sub", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301", rec.Code)
	}
	if location := rec.Header().Get("Location"); location != "/files/sub/" {
		t.Fatalf("Location = %q, want /files/sub/", location)
	}
}

func TestFileBrowserRejectsTraversalAndWrites(t *testing.T) {
	root := newTestShare(t)
	outside := filepath.Join(filepath.Dir(root), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	handler := http.StripPrefix("/files/", newFileBrowser(root, "", "/files/"))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/files/../secret.txt", nil))
	if rec.Code == http.StatusOK {
		t.Fatalf("traversal escaped the published root: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/files/hello.txt", strings.NewReader("x")))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT status = %d, want 405", rec.Code)
	}
}

func TestFileBrowserBasicAuth(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "alice:s3cret", "")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("401 response is missing WWW-Authenticate")
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.SetBasicAuth("alice", "wrong")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.SetBasicAuth("alice", "s3cret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated status = %d, want 200", rec.Code)
	}
}

func TestFileBrowserSortAndSearch(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?q=hello", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "hello.txt") || strings.Contains(body, "sub/") {
		t.Fatalf("search filter did not narrow the listing: %s", body)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?sort=size&order=desc", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("sorted listing status = %d", rec.Code)
	}
}

func TestFileBrowserRangeRequest(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "")

	request := httptest.NewRequest(http.MethodGet, "/hello.txt", nil)
	request.Header.Set("Range", "bytes=0-4")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", rec.Code)
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("range body = %q", rec.Body.String())
	}
}

func TestNormalizeStripPrefix(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"/":         "",
		"files":     "/files",
		"/files/":   "/files",
		" /files/ ": "/files",
	}
	for input, want := range cases {
		if got := normalizeStripPrefix(input); got != want {
			t.Fatalf("normalizeStripPrefix(%q) = %q, want %q", input, got, want)
		}
	}
}

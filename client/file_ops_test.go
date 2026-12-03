package client

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ehang.io/nps/lib/file"
)

func allFilePermissions() file.FilePermissions {
	return file.FilePermissions{Read: true, Upload: true, Delete: true, Modify: true}
}

func csrfCookieFor(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("listing status = %d", rec.Code)
	}
	for _, cookie := range rec.Result().Cookies() {
		if strings.HasPrefix(cookie.Name, "nps_fcsrf_") {
			return cookie
		}
	}
	t.Fatal("CSRF cookie was not issued")
	return nil
}

func postFileAction(handler http.Handler, target string, cookie *http.Cookie, values url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func postFileUpload(handler http.Handler, target string, cookie *http.Cookie, token, name, content string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("action", "upload")
	_ = writer.WriteField("csrf_token", token)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		panic(err)
	}
	_, _ = part.Write([]byte(content))
	_ = writer.Close()

	request := httptest.NewRequest(http.MethodPost, target, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestFileBrowserWritePermissionsAreEnforced(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "", file.FilePermissions{Read: true})
	cookie := csrfCookieFor(t, handler)

	cases := []struct {
		name   string
		values url.Values
	}{
		{"upload", url.Values{"action": {"upload"}, "csrf_token": {cookie.Value}}},
		{"mkdir", url.Values{"action": {"mkdir"}, "name": {"dir"}, "csrf_token": {cookie.Value}}},
		{"delete", url.Values{"action": {"delete"}, "path": {"/hello.txt"}, "csrf_token": {cookie.Value}}},
		{"rename", url.Values{"action": {"rename"}, "path": {"/hello.txt"}, "new_name": {"x.txt"}, "csrf_token": {cookie.Value}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postFileAction(handler, "/", cookie, tc.values)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s status = %d, want 403", tc.name, rec.Code)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(root, "hello.txt")); err != nil {
		t.Fatalf("read-only share lost hello.txt: %v", err)
	}
}

func TestFileBrowserMutationsRequireCSRF(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "", allFilePermissions())
	cookie := csrfCookieFor(t, handler)

	rec := postFileUpload(handler, "/", cookie, "", "csrf.txt", "data")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("upload without token status = %d, want 403", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "csrf.txt")); err == nil {
		t.Fatal("upload without a CSRF token created a file")
	}
}

func TestFileBrowserUploadRenameDelete(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "", allFilePermissions())
	cookie := csrfCookieFor(t, handler)

	rec := postFileUpload(handler, "/", cookie, cookie.Value, "new.txt", "uploaded")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload status = %d, want 303", rec.Code)
	}
	if content, err := os.ReadFile(filepath.Join(root, "new.txt")); err != nil || string(content) != "uploaded" {
		t.Fatalf("uploaded file = %q, %v", content, err)
	}

	rec = postFileAction(handler, "/", cookie, url.Values{
		"action": {"rename"}, "path": {"/new.txt"}, "new_name": {"renamed.txt"}, "csrf_token": {cookie.Value},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename status = %d, want 303", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}

	rec = postFileAction(handler, "/", cookie, url.Values{
		"action": {"delete"}, "path": {"/renamed.txt"}, "csrf_token": {cookie.Value},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.txt")); !os.IsNotExist(err) {
		t.Fatalf("file still exists after delete: %v", err)
	}

	rec = postFileAction(handler, "/", cookie, url.Values{
		"action": {"mkdir"}, "name": {"created"}, "csrf_token": {cookie.Value},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("mkdir status = %d, want 303", rec.Code)
	}
	if info, err := os.Stat(filepath.Join(root, "created")); err != nil || !info.IsDir() {
		t.Fatalf("created directory missing: %v", err)
	}

	rec = postFileAction(handler, "/", cookie, url.Values{
		"action": {"delete"}, "path": {"/created"}, "csrf_token": {cookie.Value},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete directory status = %d, want 303", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "created")); !os.IsNotExist(err) {
		t.Fatalf("directory still exists after delete: %v", err)
	}
}

func TestFileBrowserRejectsUnsafeMutations(t *testing.T) {
	root := newTestShare(t)
	outside := filepath.Join(filepath.Dir(root), "outside-secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	handler := newFileBrowser(root, "", "", allFilePermissions())
	cookie := csrfCookieFor(t, handler)

	for _, values := range []url.Values{
		{"action": {"delete"}, "path": {"/../outside-secret.txt"}, "csrf_token": {cookie.Value}},
		{"action": {"delete"}, "path": {`/..\..\outside-secret.txt`}, "csrf_token": {cookie.Value}},
		{"action": {"delete"}, "path": {"/"}, "csrf_token": {cookie.Value}},
		{"action": {"rename"}, "path": {"/hello.txt"}, "new_name": {"../escape.txt"}, "csrf_token": {cookie.Value}},
	} {
		rec := postFileAction(handler, "/", cookie, values)
		if rec.Code == http.StatusSeeOther {
			t.Fatalf("unsafe mutation was accepted: %v", values)
		}
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "secret" {
		t.Fatalf("outside file was modified: %q, %v", content, err)
	}
}

func TestFileBrowserRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	root := newTestShare(t)
	outsideDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(root, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	handler := newFileBrowser(root, "", "", allFilePermissions())
	cookie := csrfCookieFor(t, handler)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/link/secret.txt", nil))
	if rec.Code == http.StatusOK {
		t.Fatal("symlink escape was readable")
	}

	rec = postFileAction(handler, "/", cookie, url.Values{
		"action": {"delete"}, "path": {"/link/secret.txt"}, "csrf_token": {cookie.Value},
	})
	if rec.Code == http.StatusSeeOther {
		t.Fatal("delete through a symlinked directory was accepted")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "secret.txt")); err != nil {
		t.Fatalf("outside file was deleted: %v", err)
	}

	rec = postFileUpload(handler, "/link/", cookie, cookie.Value, "placed.txt", "x")
	if rec.Code == http.StatusSeeOther {
		t.Fatal("upload through a symlinked directory was accepted")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "placed.txt")); err == nil {
		t.Fatal("upload escaped through a symlink")
	}
}

func TestFileBrowserUploadOnlyShare(t *testing.T) {
	root := newTestShare(t)
	handler := newFileBrowser(root, "", "", file.FilePermissions{Upload: true})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload-only listing status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "上传到当前目录") {
		t.Fatalf("upload-only page is missing the upload form: %s", body)
	}
	if strings.Contains(body, "hello.txt") {
		t.Fatalf("upload-only page leaked the directory listing: %s", body)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello.txt", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("download with read disabled status = %d, want 403", rec.Code)
	}
}

func TestNormalizeFilePermissionsDefaultsToRead(t *testing.T) {
	perm := file.NormalizeFilePermissions(file.FilePermissions{})
	if !perm.Read || perm.Upload || perm.Delete || perm.Modify {
		t.Fatalf("empty permissions = %+v, want read-only", perm)
	}
}

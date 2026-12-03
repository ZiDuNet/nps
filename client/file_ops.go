package client

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// fileCookiePath scopes the CSRF cookie to the published prefix so multiple
// shares on the same host do not clobber each other.
func (b *fileBrowser) cookiePath() string {
	if b.prefix == "" {
		return "/"
	}
	return b.prefix + "/"
}

func validCSRFToken(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func newCSRFToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// Fail closed: an empty token never validates, so mutations are refused.
		return ""
	}
	return hex.EncodeToString(buf)
}

// ensureCSRF returns the visitor's CSRF token, issuing one when absent. The
// token is also stored in an HttpOnly cookie; a cross-site form cannot read the
// page to learn it and cannot set the cookie for this origin.
func (b *fileBrowser) ensureCSRF(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(b.csrfCookie); err == nil && validCSRFToken(cookie.Value) {
		return cookie.Value
	}
	token := newCSRFToken()
	if token == "" {
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     b.csrfCookie,
		Value:    token,
		Path:     b.cookiePath(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   12 * 60 * 60,
	})
	return token
}

func (b *fileBrowser) validCSRF(r *http.Request) bool {
	cookie, err := r.Cookie(b.csrfCookie)
	if err != nil || !validCSRFToken(cookie.Value) {
		return false
	}
	submitted := r.FormValue("csrf_token")
	if !validCSRFToken(submitted) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(submitted)) == 1
}

// cleanRelPath normalises an untrusted request path into an absolute-like URL
// path rooted at "/". Backslashes are treated as separators so a Windows NPC
// cannot be walked up with "..\.."; NUL bytes are rejected outright.
func cleanRelPath(urlPath string) (string, bool) {
	if strings.ContainsRune(urlPath, 0) {
		return "", false
	}
	normalized := strings.ReplaceAll(urlPath, "\\", "/")
	cleaned := path.Clean("/" + normalized)
	rel := strings.TrimPrefix(cleaned, "/")
	for _, segment := range strings.Split(rel, "/") {
		if segment == ".." {
			return "", false
		}
	}
	return cleaned, true
}

func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func validBaseName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if len(name) > 255 {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	// A colon can be parsed as a drive-relative path on Windows.
	if runtime.GOOS == "windows" && strings.Contains(name, ":") {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// resolveExisting maps a request path to a real path and refuses anything that
// escapes the published root, including through a symbolic link. The returned
// path is fully symlink-resolved.
func (b *fileBrowser) resolveExisting(urlPath string) (clean, resolved string, ok bool) {
	clean, ok = cleanRelPath(urlPath)
	if !ok {
		return "", "", false
	}
	rootAbs, err := filepath.Abs(b.root)
	if err != nil {
		return "", "", false
	}
	rootResolved, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		rootResolved = rootAbs
	}
	rel := strings.TrimPrefix(clean, "/")
	candidate := filepath.Join(rootAbs, filepath.FromSlash(rel))
	if !withinRoot(rootAbs, candidate) {
		return "", "", false
	}
	evaluated, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", false
	}
	if !withinRoot(rootResolved, evaluated) {
		return "", "", false
	}
	return clean, evaluated, true
}

// resolveNew maps a path that may not exist yet (upload, mkdir, rename target)
// by resolving its parent directory. This blocks writing through a symlinked
// parent that points outside the root.
func (b *fileBrowser) resolveNew(urlPath string) (clean, parentResolved, base string, ok bool) {
	clean, ok = cleanRelPath(urlPath)
	if !ok {
		return "", "", "", false
	}
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" {
		return "", "", "", false
	}
	base = path.Base(rel)
	if !validBaseName(base) {
		return "", "", "", false
	}
	rootAbs, err := filepath.Abs(b.root)
	if err != nil {
		return "", "", "", false
	}
	rootResolved, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		rootResolved = rootAbs
	}
	parentLocal := filepath.Join(rootAbs, filepath.FromSlash(path.Dir(rel)))
	if !withinRoot(rootAbs, parentLocal) {
		return "", "", "", false
	}
	parentResolved, err = filepath.EvalSymlinks(parentLocal)
	if err != nil {
		return "", "", "", false
	}
	if !withinRoot(rootResolved, parentResolved) {
		return "", "", "", false
	}
	return clean, parentResolved, base, true
}

func (b *fileBrowser) handleAction(w http.ResponseWriter, r *http.Request) {
	if err := b.parseActionForm(r); err != nil {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	if !b.validCSRF(r) {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	switch strings.TrimSpace(r.FormValue("action")) {
	case "upload":
		b.handleUpload(w, r)
	case "mkdir":
		b.handleMkdir(w, r)
	case "delete":
		b.handleDelete(w, r)
	case "rename":
		b.handleRename(w, r)
	default:
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
	}
}

func (b *fileBrowser) parseActionForm(r *http.Request) error {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

func (b *fileBrowser) redirectNotice(w http.ResponseWriter, r *http.Request, code string) {
	clean, ok := cleanRelPath(r.URL.Path)
	if !ok {
		clean = "/"
	}
	target := b.dirAction(clean)
	if code != "" {
		target += "?notice=" + url.QueryEscape(code)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func sanitizeUploadName(raw string) string {
	name := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	if !validBaseName(name) {
		return ""
	}
	return name
}

func (b *fileBrowser) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !b.perms.Upload {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	if r.MultipartForm == nil {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	_, dirLocal, ok := b.resolveExisting(r.URL.Path)
	if !ok {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	info, err := os.Stat(dirLocal)
	if err != nil || !info.IsDir() {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	saved := 0
	for _, header := range r.MultipartForm.File["file"] {
		name := sanitizeUploadName(header.Filename)
		if name == "" {
			continue
		}
		if err := b.saveUpload(dirLocal, name, header); err != nil {
			continue
		}
		saved++
	}
	if saved == 0 {
		b.redirectNotice(w, r, "error")
		return
	}
	b.redirectNotice(w, r, "uploaded")
}

func (b *fileBrowser) saveUpload(dir, name string, header *multipart.FileHeader) error {
	destination := filepath.Join(dir, name)
	if info, err := os.Lstat(destination); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("拒绝覆盖符号链接")
		}
		if info.IsDir() {
			return errors.New("目标是目录")
		}
	}
	source, err := header.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	temp, err := os.CreateTemp(dir, ".nps-upload-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()
	if _, err := io.Copy(temp, source); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return err
	}
	return os.Rename(tempName, destination)
}

func (b *fileBrowser) handleMkdir(w http.ResponseWriter, r *http.Request) {
	if !b.perms.Upload {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if !validBaseName(name) {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	_, parentResolved, base, ok := b.resolveNew(path.Join(r.URL.Path, name))
	if !ok {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	if parentInfo, err := os.Stat(parentResolved); err != nil || !parentInfo.IsDir() {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	destination := filepath.Join(parentResolved, base)
	if _, err := os.Lstat(destination); err == nil {
		http.Error(w, "409 Conflict", http.StatusConflict)
		return
	}
	if err := os.Mkdir(destination, 0o755); err != nil {
		http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
		return
	}
	b.redirectNotice(w, r, "mkdir")
}

func (b *fileBrowser) handleDelete(w http.ResponseWriter, r *http.Request) {
	if !b.perms.Delete {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	_, parentResolved, base, ok := b.resolveNew(strings.TrimSpace(r.FormValue("path")))
	if !ok {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	target := filepath.Join(parentResolved, base)
	info, err := os.Lstat(target)
	if err != nil {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		err = os.RemoveAll(target)
	} else {
		err = os.Remove(target)
	}
	if err != nil {
		http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
		return
	}
	b.redirectNotice(w, r, "deleted")
}

func (b *fileBrowser) handleRename(w http.ResponseWriter, r *http.Request) {
	if !b.perms.Modify {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	_, parentResolved, base, ok := b.resolveNew(strings.TrimSpace(r.FormValue("path")))
	if !ok {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	source := filepath.Join(parentResolved, base)
	if _, err := os.Lstat(source); err != nil {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	newName := strings.TrimSpace(r.FormValue("new_name"))
	if !validBaseName(newName) {
		http.Error(w, "400 Bad Request", http.StatusBadRequest)
		return
	}
	destination := filepath.Join(parentResolved, newName)
	if _, err := os.Lstat(destination); err == nil {
		http.Error(w, "409 Conflict", http.StatusConflict)
		return
	}
	if err := os.Rename(source, destination); err != nil {
		http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
		return
	}
	b.redirectNotice(w, r, "renamed")
}

package client

import (
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ehang.io/nps/lib/file"
)

// fileBrowserMaxEntries bounds one directory listing so a directory with
// hundreds of thousands of files cannot stall the browser or the NPC. The
// remaining entries are reported in the page instead of being silently lost.
const fileBrowserMaxEntries = 5000

// newFileBrowser serves one published directory. The trailing permissions
// argument is optional so older callers (and tests) keep read-only behaviour.
func newFileBrowser(root, auth, stripPrefix string, perms ...file.FilePermissions) http.Handler {
	perm := file.FilePermissions{Read: true}
	if len(perms) > 0 {
		perm = file.NormalizeFilePermissions(perms[0])
	}
	browser := &fileBrowser{
		root:   root,
		auth:   strings.TrimSpace(auth),
		prefix: normalizeStripPrefix(stripPrefix),
		perms:  perm,
	}
	sum := sha256.Sum256([]byte(root + "\x00" + stripPrefix + "\x00" + auth))
	browser.csrfCookie = "nps_fcsrf_" + hex.EncodeToString(sum[:6])
	return browser
}

type fileBrowser struct {
	root       string
	auth       string
	prefix     string
	perms      file.FilePermissions
	csrfCookie string
}

// normalizeStripPrefix turns the configured prefix into a value that can be
// concatenated in front of an absolute path, for example "/files" -> "/files".
func normalizeStripPrefix(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return ""
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return strings.TrimRight(value, "/")
}

// href builds a browser-facing URL for a path that is relative to the
// published root. The NPC only sees the path after StripPrefix, so the
// configured prefix has to be restored for links and the search form. Each
// segment is escaped so names containing spaces or reserved characters survive.
func (b *fileBrowser) href(p string) string {
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	segments := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return b.prefix + "/" + strings.Join(segments, "/")
}

func (b *fileBrowser) dirAction(clean string) string {
	target := b.href(clean)
	if !strings.HasSuffix(target, "/") {
		target += "/"
	}
	return target
}

func (b *fileBrowser) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if b.auth != "" && !file.CheckBasicAuth(r, b.auth) {
		w.Header().Set("WWW-Authenticate", `Basic realm="NPS File Access", charset="UTF-8"`)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("401 Unauthorized"))
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if !b.perms.Read && !b.perms.Upload {
			http.Error(w, "403 Forbidden", http.StatusForbidden)
			return
		}
		b.serveGet(w, r)
	case http.MethodPost:
		b.handleAction(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "405 Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (b *fileBrowser) serveGet(w http.ResponseWriter, r *http.Request) {
	cleanPath, localPath, ok := b.resolveExisting(r.URL.Path)
	if !ok {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	info, err := os.Stat(localPath)
	if err != nil {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	if r.URL.Path != "" && !strings.HasSuffix(r.URL.Path, "/") && info.IsDir() {
		target := b.dirAction(cleanPath)
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return
	}
	if !info.IsDir() {
		if !b.perms.Read {
			http.Error(w, "403 Forbidden", http.StatusForbidden)
			return
		}
		b.serveFile(w, r, localPath, info)
		return
	}
	if !b.perms.Read {
		b.serveUploadOnly(w, r, cleanPath, localPath)
		return
	}
	b.serveDir(w, r, cleanPath, localPath)
}

func (b *fileBrowser) serveFile(w http.ResponseWriter, r *http.Request, localPath string, info os.FileInfo) {
	f, err := os.Open(localPath)
	if err != nil {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	defer f.Close()
	if strings.EqualFold(r.URL.Query().Get("download"), "1") {
		w.Header().Set("Content-Disposition", "attachment; filename=\""+sanitizeFilename(info.Name())+"\"")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (b *fileBrowser) serveDir(w http.ResponseWriter, r *http.Request, cleanPath, localPath string) {
	dirEntries, err := os.ReadDir(localPath)
	if err != nil {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	entries := make([]fileBrowserEntry, 0, len(dirEntries))
	for _, entry := range dirEntries {
		name := entry.Name()
		if query != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
			continue
		}
		entryPath := path.Join(cleanPath, name)
		item := fileBrowserEntry{Name: name, Path: entryPath}
		if info, statErr := entry.Info(); statErr == nil {
			item.ModTime = info.ModTime()
			item.Size = info.Size()
			item.IsDir = info.IsDir()
		}
		if entry.Type()&os.ModeSymlink != 0 {
			// Never follow a link during listing. If it points outside the root
			// it is shown as blocked and cannot be opened or changed.
			item.Symlink = true
			if _, resolved, ok := b.resolveExisting(entryPath); ok {
				if target, statErr := os.Stat(resolved); statErr == nil {
					item.IsDir = target.IsDir()
					item.Size = target.Size()
					item.ModTime = target.ModTime()
				}
			} else {
				item.Blocked = true
			}
		}
		item.Href = b.href(entryPath)
		if item.IsDir {
			item.Href = b.dirAction(entryPath)
			item.SizeText = "—"
			item.Icon = "📁"
		} else {
			item.SizeText = humanSize(item.Size)
			item.Icon = fileIcon(name)
		}
		entries = append(entries, item)
	}

	sortKey := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))
	if sortKey != "size" && sortKey != "time" && sortKey != "name" {
		sortKey = "name"
	}
	order := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("order")))
	if order != "desc" {
		order = "asc"
	}
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		// Directories always stay grouped above files regardless of the sort.
		if left.IsDir != right.IsDir {
			return left.IsDir
		}
		var less bool
		switch sortKey {
		case "size":
			less = left.Size < right.Size
		case "time":
			less = left.ModTime.Before(right.ModTime)
		default:
			less = strings.ToLower(left.Name) < strings.ToLower(right.Name)
		}
		if order == "desc" {
			return !less
		}
		return less
	})
	truncated := false
	if len(entries) > fileBrowserMaxEntries {
		entries = entries[:fileBrowserMaxEntries]
		truncated = true
	}

	page := fileBrowserPage{
		Action:    b.dirAction(cleanPath),
		Path:      cleanPath,
		Query:     query,
		Sort:      sortKey,
		Order:     order,
		NextOrder: map[string]string{"name": "asc", "size": "asc", "time": "asc"},
		Entries:   entries,
		Truncated: truncated,
		Max:       fileBrowserMaxEntries,
		Parent:    b.parentHref(cleanPath),
		Perms:     b.perms,
		Read:      true,
		Notice:    fileBrowserNotice(r),
	}
	for key := range page.NextOrder {
		if key == sortKey && order == "asc" {
			page.NextOrder[key] = "desc"
		}
	}
	page.Crumbs = b.breadcrumbs(cleanPath)
	b.writePage(w, r, page)
}

func (b *fileBrowser) serveUploadOnly(w http.ResponseWriter, r *http.Request, cleanPath, localPath string) {
	if info, err := os.Stat(localPath); err != nil || !info.IsDir() {
		http.Error(w, "404 Not Found", http.StatusNotFound)
		return
	}
	page := fileBrowserPage{
		Action: b.dirAction(cleanPath),
		Path:   cleanPath,
		Perms:  b.perms,
		Read:   false,
		Notice: fileBrowserNotice(r),
	}
	page.Crumbs = b.breadcrumbs(cleanPath)
	b.writePage(w, r, page)
}

func (b *fileBrowser) writePage(w http.ResponseWriter, r *http.Request, page fileBrowserPage) {
	if r.Method != http.MethodHead {
		page.CSRFToken = b.ensureCSRF(w, r)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.Method == http.MethodHead {
		return
	}
	_ = fileBrowserTemplate.Execute(w, page)
}

func fileBrowserNotice(r *http.Request) string {
	switch r.URL.Query().Get("notice") {
	case "uploaded", "deleted", "renamed", "mkdir", "error":
		return r.URL.Query().Get("notice")
	}
	return ""
}

type fileBrowserEntry struct {
	Name     string
	Path     string
	Href     string
	IsDir    bool
	Symlink  bool
	Blocked  bool
	Size     int64
	SizeText string
	Icon     string
	ModTime  time.Time
}

func (e fileBrowserEntry) ModText() string {
	if e.ModTime.IsZero() {
		return "—"
	}
	return e.ModTime.Local().Format("2006-01-02 15:04")
}

type fileBrowserCrumb struct {
	Name string
	Href string
}

type fileBrowserPage struct {
	Action    string
	Path      string
	Crumbs    []fileBrowserCrumb
	Parent    string
	Query     string
	Sort      string
	Order     string
	NextOrder map[string]string
	Entries   []fileBrowserEntry
	Truncated bool
	Max       int
	CSRFToken string
	Perms     file.FilePermissions
	Notice    string
	Read      bool
}

func (b *fileBrowser) breadcrumbs(cleanPath string) []fileBrowserCrumb {
	crumbs := []fileBrowserCrumb{{Name: "根目录", Href: b.dirAction("/")}}
	if cleanPath == "/" {
		return crumbs
	}
	current := ""
	for _, segment := range strings.Split(strings.TrimPrefix(cleanPath, "/"), "/") {
		if segment == "" {
			continue
		}
		current += "/" + segment
		crumbs = append(crumbs, fileBrowserCrumb{Name: segment, Href: b.dirAction(current)})
	}
	return crumbs
}

func (b *fileBrowser) parentHref(cleanPath string) string {
	if cleanPath == "/" {
		return ""
	}
	parent := path.Dir(cleanPath)
	if parent == "." {
		parent = "/"
	}
	return b.dirAction(parent)
}

func humanSize(size int64) string {
	if size < 1024 {
		return strconv.FormatInt(size, 10) + " B"
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	value := float64(size)
	for _, unit := range units {
		value /= 1024
		if value < 1024 {
			return strconv.FormatFloat(value, 'f', 1, 64) + " " + unit
		}
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + " EB"
}

func fileIcon(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	switch ext {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "svg", "ico":
		return "🖼️"
	case "mp4", "mkv", "avi", "mov", "webm", "flv":
		return "🎬"
	case "mp3", "flac", "wav", "aac", "ogg", "m4a":
		return "🎵"
	case "zip", "gz", "tar", "7z", "rar", "bz2", "xz", "zst":
		return "🗜️"
	case "pdf":
		return "📕"
	case "go", "js", "ts", "py", "java", "c", "h", "cpp", "rs", "sh", "rb", "php", "css", "html", "json", "yaml", "yml", "toml", "ini", "conf", "sql":
		return "📜"
	case "exe", "msi", "deb", "rpm", "apk", "dmg":
		return "⚙️"
	}
	return "📄"
}

// sanitizeFilename keeps a download filename header-safe. Quotes and control
// characters would otherwise break the Content-Disposition value.
func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer("\"", "_", "\r", "_", "\n", "_", "\\", "_")
	return replacer.Replace(name)
}

var fileBrowserTemplate = template.Must(template.New("browse").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Path}} · NPS 文件访问</title>
<style>
:root{color-scheme:light dark;--bg:#f6f7f9;--card:#fff;--text:#1f2328;--muted:#6b7280;--line:#e5e7eb;--accent:#2563eb;--hover:#f0f5ff;--danger:#dc2626}
@media (prefers-color-scheme:dark){:root{--bg:#0f1216;--card:#161b22;--text:#e6edf3;--muted:#8b949e;--line:#232a33;--accent:#4f8cff;--hover:#1b2431;--danger:#f87171}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans CJK SC","Microsoft YaHei",sans-serif}
.wrap{max-width:1080px;margin:0 auto;padding:20px 16px 40px}
header{display:flex;flex-wrap:wrap;gap:10px;align-items:center;justify-content:space-between;margin-bottom:12px}
h1{font-size:15px;font-weight:600;margin:0;color:var(--muted)}
.crumbs{display:flex;flex-wrap:wrap;gap:4px;align-items:center;font-size:15px;font-weight:600;word-break:break-all}
.crumbs a{color:var(--accent);text-decoration:none}
.crumbs span.sep{color:var(--muted);font-weight:400}
form.search{display:flex;gap:6px}
form.search input{width:200px;padding:6px 10px;border:1px solid var(--line);border-radius:8px;background:var(--card);color:var(--text);font-size:13px}
form.search button,.btn{padding:6px 12px;border:1px solid var(--line);border-radius:8px;background:var(--card);color:var(--text);cursor:pointer;font-size:13px;text-decoration:none}
.btn-danger{color:var(--danger);border-color:var(--danger)}
.btn-mini{padding:3px 8px;font-size:12px}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;overflow:hidden}
.uploader{display:flex;flex-wrap:wrap;gap:10px;align-items:center;padding:12px;margin-bottom:12px}
.uploader form{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.uploader input[type=text]{padding:6px 10px;border:1px solid var(--line);border-radius:8px;background:var(--bg);color:var(--text);font-size:13px}
table{width:100%;border-collapse:collapse}
th,td{padding:9px 12px;text-align:left;border-bottom:1px solid var(--line);white-space:nowrap}
th{font-size:12px;color:var(--muted);font-weight:600;background:transparent}
th a{color:inherit;text-decoration:none}
th a.active{color:var(--accent)}
tbody tr:hover{background:var(--hover)}
td.name{width:100%;white-space:normal;word-break:break-all}
td.name a{color:var(--text);text-decoration:none;display:flex;gap:8px;align-items:center}
td.name a:hover{color:var(--accent)}
td.size,td.time{color:var(--muted);font-variant-numeric:tabular-nums;text-align:right}
td.ops{white-space:nowrap;text-align:right}
.icon{width:18px;text-align:center;flex:none}
.tag{font-size:11px;color:var(--muted);border:1px solid var(--line);border-radius:999px;padding:0 6px;margin-left:6px}
.tag-danger{color:var(--danger);border-color:var(--danger)}
.notice{margin:10px 0;padding:8px 12px;border-radius:8px;background:var(--hover);color:var(--muted);font-size:13px}
.notice.ok{color:var(--accent)}
.empty{padding:36px 12px;text-align:center;color:var(--muted)}
footer{margin-top:14px;color:var(--muted);font-size:12px;text-align:center}
@media (max-width:640px){td.size,th.size{display:none}td.time,th.time{display:none}form.search input{width:130px}}
</style>
</head>
<body>
<div class="wrap">
<header>
  <div class="crumbs">
    {{range $i, $c := .Crumbs}}{{if $i}}<span class="sep">/</span>{{end}}<a href="{{$c.Href}}">{{$c.Name}}</a>{{end}}
  </div>
  {{if .Read}}
  <form class="search" method="get" action="{{.Action}}">
    <input type="search" name="q" value="{{.Query}}" placeholder="在当前目录搜索">
    <input type="hidden" name="sort" value="{{.Sort}}">
    <input type="hidden" name="order" value="{{.Order}}">
    <button type="submit">搜索</button>
  </form>
  {{end}}
</header>
{{if eq .Notice "uploaded"}}<div class="notice ok">上传完成。</div>{{end}}
{{if eq .Notice "deleted"}}<div class="notice ok">删除完成。</div>{{end}}
{{if eq .Notice "renamed"}}<div class="notice ok">重命名完成。</div>{{end}}
{{if eq .Notice "mkdir"}}<div class="notice ok">文件夹已创建。</div>{{end}}
{{if eq .Notice "error"}}<div class="notice">操作未完成，请检查名称、权限或同名文件。</div>{{end}}
{{if .Perms.Upload}}
<div class="card uploader">
  <form method="post" action="{{.Action}}" enctype="multipart/form-data">
    <input type="hidden" name="action" value="upload">
    <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
    <input type="file" name="file" multiple>
    <button type="submit" class="btn">上传到当前目录</button>
  </form>
  <form method="post" action="{{.Action}}">
    <input type="hidden" name="action" value="mkdir">
    <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
    <input type="text" name="name" placeholder="新建文件夹名称" maxlength="255" required>
    <button type="submit" class="btn">新建文件夹</button>
  </form>
</div>
{{end}}
{{if .Read}}
<div class="card">
{{if .Entries}}
<table>
  <thead><tr>
    <th><a class="{{if eq .Sort "name"}}active{{end}}" href="?sort=name&order={{index .NextOrder "name"}}{{if .Query}}&q={{.Query}}{{end}}">名称</a></th>
    <th class="size"><a class="{{if eq .Sort "size"}}active{{end}}" href="?sort=size&order={{index .NextOrder "size"}}{{if .Query}}&q={{.Query}}{{end}}">大小</a></th>
    <th class="time"><a class="{{if eq .Sort "time"}}active{{end}}" href="?sort=time&order={{index .NextOrder "time"}}{{if .Query}}&q={{.Query}}{{end}}">修改时间</a></th>
    {{if or .Perms.Delete .Perms.Modify}}<th class="ops">操作</th>{{end}}
  </tr></thead>
  <tbody>
  {{if .Parent}}<tr><td class="name"><a href="{{.Parent}}"><span class="icon">↩</span>返回上级</a></td><td class="size">—</td><td class="time">—</td>{{if or .Perms.Delete .Perms.Modify}}<td class="ops"></td>{{end}}</tr>{{end}}
  {{range .Entries}}
    <tr>
      <td class="name">
        {{if .Blocked}}<span class="icon">{{.Icon}}</span>{{.Name}}<span class="tag tag-danger">不可访问</span>
        {{else}}<a href="{{.Href}}"><span class="icon">{{.Icon}}</span>{{.Name}}{{if .IsDir}}/{{end}}{{if .Symlink}}<span class="tag">链接</span>{{end}}</a>{{end}}
      </td>
      <td class="size">{{.SizeText}}</td>
      <td class="time">{{.ModText}}</td>
      {{if or $.Perms.Delete $.Perms.Modify}}
      <td class="ops">
        {{if $.Perms.Modify}}<button type="button" class="btn btn-mini" data-nps-rename data-path="{{.Path}}" data-name="{{.Name}}">重命名</button>{{end}}
        {{if $.Perms.Delete}}<button type="button" class="btn btn-mini btn-danger" data-nps-delete data-path="{{.Path}}" data-name="{{.Name}}">删除</button>{{end}}
      </td>
      {{end}}
    </tr>
  {{end}}
  </tbody>
</table>
{{else}}
<div class="empty">目录为空{{if .Query}}，或没有匹配“{{.Query}}”的条目{{end}}</div>
{{end}}
</div>
{{if .Truncated}}<div class="notice">条目超过 {{.Max}} 个，仅显示前 {{.Max}} 个；请用搜索缩小范围。</div>{{end}}
{{else}}
<div class="notice">此目录仅开放写入权限，当前不允许浏览或下载文件。</div>
{{end}}
<footer>NPS 文件访问{{if .Perms.Read}} · 查看{{end}}{{if .Perms.Upload}} · 上传{{end}}{{if .Perms.Delete}} · 删除{{end}}{{if .Perms.Modify}} · 重命名{{end}}</footer>
</div>
{{if or .Perms.Delete .Perms.Modify}}
<form id="nps-file-action" method="post" action="{{.Action}}" hidden>
  <input type="hidden" name="action" value="">
  <input type="hidden" name="path" value="">
  <input type="hidden" name="new_name" value="">
  <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
</form>
<script>
(function(){
  var form=document.getElementById('nps-file-action');
  if(!form) return;
  document.addEventListener('click', function(event){
    var button=event.target.closest('[data-nps-delete],[data-nps-rename]');
    if(!button) return;
    var name=button.getAttribute('data-name')||'';
    var target=button.getAttribute('data-path')||'';
    if(button.hasAttribute('data-nps-delete')){
      if(!confirm('确定删除“'+name+'”吗？此操作不可撤销。')) return;
      form.action.value='delete'; form.path.value=target; form.new_name.value=''; form.submit();
      return;
    }
    var next=prompt('输入新名称', name);
    if(next===null) return;
    next=next.trim();
    if(!next||next===name) return;
    form.action.value='rename'; form.path.value=target; form.new_name.value=next; form.submit();
  });
})();
</script>
{{end}}
</body>
</html>`))

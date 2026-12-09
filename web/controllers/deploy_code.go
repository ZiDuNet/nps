package controllers

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"ehang.io/nps/lib/crypt"
	"ehang.io/nps/lib/file"
	npsversion "ehang.io/nps/lib/version"
	"ehang.io/nps/server"
	"ehang.io/nps/web/audit"
	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
)

const (
	deployCodeMaxRemarkRunes = 64
	deployClaimMaxBody       = 4 << 10
)

// -----------------------------------------------------------------------------
// Account-scoped management (Access and security page)
// -----------------------------------------------------------------------------

type deployCodeRow struct {
	Id        int    `json:"id"`
	Remark    string `json:"remark"`
	Code      string `json:"code,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	MaxUses   int    `json:"max_uses"`
	UsedCount int    `json:"used_count"`
	Revoked   bool   `json:"revoked"`
	Active    bool   `json:"active"`
	Status    string `json:"status"`
	StatusKey string `json:"status_key"`
	CreatedAt string `json:"created_at"`
	LastUsed  string `json:"last_used_at,omitempty"`
	Command   string `json:"command,omitempty"`
	ScriptURL string `json:"script_url,omitempty"`
}

func deployCodeEnabled() bool {
	return beego.AppConfig.DefaultBool("deploy_code_enabled", true)
}

// deployCodeEncryptionKey derives a purpose-specific AES-256 key so deploy
// codes cannot be decrypted with a user or administrator API token ciphertext.
func deployCodeEncryptionKey() ([]byte, error) {
	secret := strings.TrimSpace(beego.AppConfig.String("auth_crypt_key"))
	if secret == "" {
		secret = strings.TrimSpace(beego.AppConfig.String("auth_key"))
	}
	if secret == "" {
		return nil, errUserAPITokenEncryptionKeyMissing
	}
	sum := sha256.Sum256([]byte("nps-deploy-code-v1:" + secret))
	return sum[:], nil
}

func encryptDeployCode(code string) (string, error) {
	key, err := deployCodeEncryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, nonce, []byte(code), nil)
	return base64.RawStdEncoding.EncodeToString(append(nonce, sealed...)), nil
}

func decryptDeployCode(ciphertext string) (string, error) {
	if strings.TrimSpace(ciphertext) == "" {
		return "", errors.New("部署码未加密保存")
	}
	key, err := deployCodeEncryptionKey()
	if err != nil {
		return "", err
	}
	payload, err := base64.RawStdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(payload) < gcm.NonceSize() {
		return "", errors.New("部署码密文无效")
	}
	plain, err := gcm.Open(nil, payload[:gcm.NonceSize()], payload[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// deployBaseURL builds the externally reachable panel root. The deploy script
// lives at the server root (outside web_base_url), so the base excludes the
// panel prefix.
//
// The host is validated instead of echoed verbatim: it comes from the Host
// header and is embedded into a shell script, so an unexpected character would
// let a crafted request turn the generated script into arbitrary shell code.
func deployBaseURL(scheme, host string) (string, error) {
	scheme = strings.TrimSpace(strings.ToLower(scheme))
	if scheme != "https" {
		scheme = "http"
	}
	host, err := sanitizeDeployHost(host)
	if err != nil {
		return "", err
	}
	return scheme + "://" + host, nil
}

// sanitizeDeployHost accepts a DNS name, IPv4 or bracketed IPv6 literal with an
// optional port and rejects everything else.
func sanitizeDeployHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == "" || len(host) > 255 {
		return "", errors.New("部署地址无效")
	}
	for _, char := range host {
		switch {
		case char >= 'a' && char <= 'z',
			char >= 'A' && char <= 'Z',
			char >= '0' && char <= '9',
			char == '.', char == '-', char == '_', char == ':',
			char == '[', char == ']':
		default:
			return "", errors.New("部署地址无效")
		}
	}
	return host, nil
}

func deployCommandFor(base, code string) string {
	return fmt.Sprintf("curl -fsSL %s/deploy/%s.sh | sudo bash", base, code)
}

// deployCodeOwner resolves who owns a new code. Ordinary users own their codes;
// administrators own unassigned codes (owner 0), which produce unassigned
// clients just like an administrator-created client in the panel.
func (s *UserController) deployCodeOwner() (int, bool) {
	if userID, ok := s.currentUserPrincipalID(); ok {
		return userID, true
	}
	if s.IsAdmin() {
		return 0, true
	}
	return 0, false
}

func deployCodeOwnerActive(ownerID int) bool {
	if ownerID == 0 {
		return true
	}
	return file.GetDb().IsUserActive(ownerID)
}

func normalizeDeployExpiryInput(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	value = strings.Replace(value, "T", " ", 1)
	switch len(value) {
	case 16:
		value += ":00"
	case 10:
		value += " 23:59:59"
	}
	return file.NormalizeDeployCodeExpiry(value)
}

// DeployCodeList returns the caller's bootstrap codes. The plaintext code is
// returned again on purpose: the panel is the owner's recovery view and the
// ciphertext exists precisely so an operator can re-run a deployment.
func (s *UserController) DeployCodeList() {
	userID, ok := s.deployCodeOwner()
	if !ok {
		s.AjaxErr("当前账号不能管理部署码")
		return
	}
	base, err := deployBaseURL(s.Ctx.Input.Scheme(), s.Ctx.Request.Host)
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	now := time.Now()
	codes := file.GetDb().ListDeployCodes(userID)
	rows := make([]deployCodeRow, 0, len(codes))
	for _, code := range codes {
		code.RLock()
		row := deployCodeRow{
			Id:        code.Id,
			Remark:    code.Remark,
			ExpiresAt: code.ExpiresAt,
			MaxUses:   code.MaxUses,
			UsedCount: code.UsedCount,
			Revoked:   code.Revoked,
			CreatedAt: code.CreatedAt,
			LastUsed:  code.LastUsedAt,
		}
		ciphertext := code.CodeCiphertext
		code.RUnlock()
		if plain, err := decryptDeployCode(ciphertext); err == nil {
			row.Code = plain
			row.ScriptURL = base + "/deploy/" + plain + ".sh"
			row.Command = deployCommandFor(base, plain)
		}
		active, reason := file.DeployCodeStatus(code, now)
		row.Active = active
		row.Status = deployCodeStatusText(active, reason)
		row.StatusKey = deployCodeStatusKey(code, active)
		rows = append(rows, row)
	}
	s.Data["json"] = map[string]interface{}{
		"status":  1,
		"enabled": deployCodeEnabled(),
		"rows":    rows,
		"total":   len(rows),
	}
	s.ServeJSON()
	s.StopRun()
}

func deployCodeStatusText(active bool, reason string) string {
	if active {
		return "有效"
	}
	if reason != "" {
		return reason
	}
	return "不可用"
}

// deployCodeStatusKey gives the panel a language-neutral state so the same
// record reads correctly in Chinese and English.
func deployCodeStatusKey(code *file.DeployCode, active bool) string {
	if active {
		return "active"
	}
	code.RLock()
	revoked, maxUses, used := code.Revoked, code.MaxUses, code.UsedCount
	code.RUnlock()
	if revoked {
		return "revoked"
	}
	if maxUses > 0 && used >= maxUses {
		return "exhausted"
	}
	return "expired"
}

// DeployCodeCreate issues a new bootstrap code for the signed-in account.
func (s *UserController) DeployCodeCreate() {
	if !s.RequirePost() {
		return
	}
	if !deployCodeEnabled() {
		s.AjaxErr("管理员已关闭批量部署功能")
		return
	}
	userID, ok := s.deployCodeOwner()
	if !ok {
		s.AjaxErr("当前账号不能创建部署码")
		return
	}
	if !deployCodeOwnerActive(userID) {
		s.AjaxErr("当前账号不可用，无法创建部署码")
		return
	}
	expiresAt, err := normalizeDeployExpiryInput(s.GetString("expires_at"))
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	maxUses := s.GetIntNoErr("max_uses", 0)
	if maxUses < 0 {
		s.AjaxErr("使用次数不能为负数")
		return
	}
	plain, err := file.GenerateDeployCode()
	if err != nil {
		s.AjaxErr("生成部署码失败")
		return
	}
	ciphertext, err := encryptDeployCode(plain)
	if err != nil {
		s.AjaxErr("加密部署码失败，请检查 auth_crypt_key 或 auth_key 配置")
		return
	}
	code := &file.DeployCode{
		UserId:         userID,
		Remark:         sanitizeDeployRemark(s.GetString("remark")),
		CodeHash:       file.HashDeployCode(plain),
		CodeCiphertext: ciphertext,
		ExpiresAt:      expiresAt,
		MaxUses:        maxUses,
		CreatedAt:      time.Now().Format("2006-01-02 15:04:05"),
	}
	if err := file.GetDb().NewDeployCode(code); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	base, err := deployBaseURL(s.Ctx.Input.Scheme(), s.Ctx.Request.Host)
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation("deploy_code.create", "deploy_code", code.Id, userID, "", nil, map[string]string{
		"max_uses":   strconv.Itoa(maxUses),
		"expires_at": expiresAt,
	})
	s.Data["json"] = map[string]interface{}{
		"status":  1,
		"msg":     "部署码已创建",
		"id":      code.Id,
		"code":    plain,
		"command": deployCommandFor(base, plain),
	}
	s.ServeJSON()
	s.StopRun()
}

// DeployCodeRevoke disables a code immediately. The code stays in the list so
// the owner can see what was revoked and when.
func (s *UserController) DeployCodeRevoke() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id", 0)
	if id <= 0 {
		s.AjaxErr("部署码编号无效")
		return
	}
	requesterID, hasUser := s.deployCodeOwner()
	isAdmin := s.IsAdmin()
	if !hasUser && !isAdmin {
		s.AjaxErr("无权操作该部署码")
		return
	}
	code, err := file.GetDb().GetDeployCode(id)
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	code.RLock()
	owner := code.UserId
	code.RUnlock()
	if err := file.GetDb().RevokeDeployCode(id, requesterID, isAdmin); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation("deploy_code.revoke", "deploy_code", id, owner, "", nil, nil)
	s.AjaxOk("部署码已吊销")
}

func sanitizeDeployRemark(raw string) string {
	value := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > deployCodeMaxRemarkRunes {
		value = string(runes[:deployCodeMaxRemarkRunes])
	}
	return value
}

// -----------------------------------------------------------------------------
// Public bootstrap endpoints: /deploy/<code>.sh and /deploy/<code>/claim
// -----------------------------------------------------------------------------

type deployHandler struct{}

// NewDeployHandler serves the public installation script and its claim API.
// It is mounted at the server root so a machine without panel access can still
// bootstrap itself with a single curl command.
func NewDeployHandler() http.Handler {
	return &deployHandler{}
}

func (h *deployHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest := deployPathSuffix(r.URL.Path)
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(rest, ".sh") && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		h.serveScript(w, r, strings.TrimSuffix(rest, ".sh"))
	case strings.HasSuffix(rest, "/claim") && r.Method == http.MethodPost:
		h.serveClaim(w, r, strings.TrimSuffix(rest, "/claim"))
	default:
		http.NotFound(w, r)
	}
}

func deployPathSuffix(path string) string {
	const marker = "/deploy/"
	index := strings.LastIndex(path, marker)
	if index < 0 {
		return ""
	}
	rest := strings.Trim(path[index+len(marker):], "/")
	if rest == "" || strings.Contains(rest, "..") {
		return ""
	}
	return rest
}

func (h *deployHandler) serveScript(w http.ResponseWriter, r *http.Request, code string) {
	if strings.Contains(code, "/") || !strings.HasPrefix(code, file.DeployCodePrefix) {
		http.NotFound(w, r)
		return
	}
	if !deployCodeEnabled() {
		http.Error(w, "批量部署功能已关闭", http.StatusNotFound)
		return
	}
	deployCode, err := file.GetDb().GetDeployCodeByCode(code)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if active, reason := file.DeployCodeStatus(deployCode, time.Now()); !active {
		http.Error(w, reason, http.StatusGone)
		return
	}
	if !deployCodeOwnerActive(deployCode.UserId) {
		http.Error(w, "所属账号不可用", http.StatusGone)
		return
	}
	base, err := deployBaseURL(requestScheme(r, true), r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	script := renderDeployScript(base, code)
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, script)
}

type deployClaimRequest struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
}

type deployClaimResponse struct {
	Status         int    `json:"status"`
	Server         string `json:"server"`
	VKey           string `json:"vkey"`
	Protocol       string `json:"protocol"`
	ClientID       int    `json:"client_id"`
	Remark         string `json:"remark"`
	TLS            bool   `json:"tls"`
	TLSServerName  string `json:"tls_server_name,omitempty"`
	TLSFingerprint string `json:"tls_fingerprint,omitempty"`
	DownloadBase   string `json:"download_base"`
}

func (h *deployHandler) serveClaim(w http.ResponseWriter, r *http.Request, code string) {
	writeJSON := func(status int, payload interface{}) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(payload)
	}
	fail := func(status int, message string) {
		writeJSON(status, map[string]interface{}{"status": 0, "msg": message})
	}
	if !deployCodeEnabled() {
		fail(http.StatusForbidden, "批量部署功能已关闭")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, deployClaimMaxBody))
	if err != nil {
		fail(http.StatusBadRequest, "读取请求失败")
		return
	}
	claim := deployClaimRequest{}
	if len(body) > 0 {
		if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			if err := json.Unmarshal(body, &claim); err != nil {
				fail(http.StatusBadRequest, "请求格式无效")
				return
			}
		} else {
			values, err := url.ParseQuery(string(body))
			if err != nil {
				fail(http.StatusBadRequest, "请求格式无效")
				return
			}
			claim.Hostname = values.Get("hostname")
			claim.OS = values.Get("os")
			claim.Arch = values.Get("arch")
		}
	}
	deployCode, err := file.GetDb().GetDeployCodeByCode(code)
	if err != nil {
		fail(http.StatusNotFound, "部署码不存在")
		return
	}
	if !deployCodeOwnerActive(deployCode.UserId) {
		fail(http.StatusForbidden, "所属账号不可用")
		return
	}
	ownerID := deployCode.UserId
	if _, err := file.GetDb().ConsumeDeployCode(deployCode.Id, time.Now()); err != nil {
		fail(http.StatusForbidden, err.Error())
		return
	}
	remark := deployCodeRemark(deployCode, claim.Hostname)
	client := file.NewClient("", false, false)
	client.UserId = ownerID
	client.Remark = remark
	client.ConfigConnAllow = true
	client.CreateTime = time.Now().Format("2006-01-02 15:04:05")
	if err := file.GetDb().NewClient(client); err != nil {
		file.GetDb().ReleaseDeployCode(deployCode.Id)
		fail(http.StatusConflict, err.Error())
		return
	}
	endpoint, err := pickDeployEndpoint(r)
	if err != nil {
		file.GetDb().ReleaseDeployCode(deployCode.Id)
		_ = file.GetDb().DelClient(client.Id)
		fail(http.StatusServiceUnavailable, err.Error())
		return
	}
	fingerprint := ""
	if endpoint.TLS && crypt.IsCertSelfSigned() {
		fingerprint = crypt.GetCertFingerprint()
	}
	writeJSON(http.StatusOK, deployClaimResponse{
		Status:         1,
		Server:         endpoint.Address,
		VKey:           client.VerifyKey,
		Protocol:       "tcp",
		ClientID:       client.Id,
		Remark:         remark,
		TLS:            endpoint.TLS,
		TLSServerName:  endpoint.TLSServerName,
		TLSFingerprint: fingerprint,
		DownloadBase:   fmt.Sprintf("https://github.com/%s/releases/latest/download", npsversion.GitHubRepository),
	})
	auditDeployClaim(r, deployCode, client.Id, ownerID, remark, claim, nil)
}

func deployCodeRemark(code *file.DeployCode, hostname string) string {
	code.RLock()
	remark := code.Remark
	code.RUnlock()

	remark = sanitizeDeployRemark(remark)
	host := sanitizeDeployRemark(hostname)

	// Keep both the operator's remark and the machine hostname so a deployment
	// is traceable back to the code that created it and to the box it runs on:
	// "🔴remark_hostname" with a remark, otherwise "🔴hostname". The marker
	// makes auto-deployed clients easy to spot in the list.
	const marker = "🔴"
	limit := deployCodeMaxRemarkRunes - len([]rune(marker))
	if limit < 0 {
		limit = 0
	}
	// Reserve the hostname budget first so a long remark can never truncate the
	// hostname away; the hostname is what identifies the machine.
	host = truncateDeployRunes(host, limit)
	name := host
	if host != "" {
		remark = truncateDeployRunes(remark, limit-len([]rune(host))-1)
		if remark != "" {
			name = remark + "_" + host
		}
	} else {
		name = truncateDeployRunes(remark, limit)
	}
	if name == "" {
		name = "自动部署客户端"
	}
	return sanitizeDeployRemark(marker + name)
}

func truncateDeployRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// pickDeployEndpoint prefers a plain TCP bridge listener because the generated
// script uses -type=tcp. TLS is only selected when it is the sole option.
func pickDeployEndpoint(r *http.Request) (deployEndpoint, error) {
	serverURL := ""
	if global := file.GetDb().GetGlobal(); global != nil {
		serverURL = global.ServerUrl
	}
	endpoints := server.GetBridgeEndpoints(r.Host, serverURL)
	candidates := make([]deployEndpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if !endpoint.AvailableForCommands() {
			continue
		}
		candidates = append(candidates, deployEndpoint{
			Address:       endpoint.Address,
			TLS:           endpoint.TLS,
			TLSServerName: endpoint.TLSServerName,
			Transport:     endpoint.Transport,
			Main:          endpoint.Main,
		})
	}
	for _, candidate := range candidates {
		if candidate.Transport == "tcp" && !candidate.TLS {
			return candidate, nil
		}
	}
	for _, candidate := range candidates {
		if candidate.Transport == "tcp" {
			return candidate, nil
		}
	}
	if len(candidates) > 0 {
		return candidates[0], nil
	}
	return deployEndpoint{}, errors.New("服务端没有可用的 Bridge 入口，请先在 nps.conf 启用 TCP 监听")
}

type deployEndpoint struct {
	Address       string
	TLS           bool
	TLSServerName string
	Transport     string
	Main          bool
}

func auditDeployClaim(r *http.Request, code *file.DeployCode, clientID, ownerID int, remark string, claim deployClaimRequest, claimErr error) {
	event := audit.Event{
		ActorType:    "deploy",
		ActorID:      code.Id,
		ActorName:    "deploy-code",
		Action:       "deploy_code.claim",
		ResourceType: "client",
		ResourceID:   clientID,
		OwnerUserID:  ownerID,
		Result:       audit.ResultSuccess,
		Method:       r.Method,
		Path:         r.URL.Path,
		RemoteAddr:   r.RemoteAddr,
		UserAgent:    trimUserAgent(strings.NewReplacer("\r", " ", "\n", " ").Replace(r.UserAgent())),
		Details: map[string]string{
			"hostname": claim.Hostname,
			"os":       claim.OS,
			"arch":     claim.Arch,
			"remark":   remark,
		},
	}
	event.SourceIP, event.IPSource = requestVisitorIPDetails(r)
	if claimErr != nil {
		event.Result = audit.ResultFailure
		event.Error = claimErr.Error()
	}
	if err := audit.Append(event); err != nil {
		logs.Error("写入部署码审计日志失败: %v", err)
	}
}

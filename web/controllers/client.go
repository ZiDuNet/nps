package controllers

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"ehang.io/nps/lib/acl"
	"ehang.io/nps/lib/bridgeendpoint"
	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/crypt"
	"ehang.io/nps/lib/file"
	"ehang.io/nps/lib/install"
	"ehang.io/nps/lib/quickcommand"
	"ehang.io/nps/lib/rate"
	npsversion "ehang.io/nps/lib/version"
	"ehang.io/nps/server"
	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
)

type ClientController struct {
	BaseController
}

// clientRateLimitBps parses the client bandwidth field. The dashboard and API
// express it in decimal Mbps; storage remains bps as required by the token
// buckets. A blank field keeps the historical unlimited/default behavior.
func clientRateLimitBps(s *ClientController) (int64, error) {
	_ = s.Ctx.Request.ParseForm()
	values := s.Ctx.Request.Form["rate_limit"]
	raw := ""
	if len(values) > 0 {
		raw = values[len(values)-1]
	}
	value, _, err := file.ParseMbpsQuotaInput(raw)
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, nil
	}
	return *value, nil
}

type clientListRow struct {
	Id               int
	UserId           int
	UserName         string
	UserRemark       string
	VerifyKey        string
	Addr             string
	LocalAddr        string
	Remark           string
	Status           bool
	IsConnect        bool
	RateLimit        int64
	RateLimitMbps    string
	Flow             clientListFlow
	Rate             clientListRate
	NoStore          bool
	MaxConn          int
	NowConn          int32
	ConfigConnAllow  bool
	MaxTunnelNum     int
	Version          string
	CanRemoteUpdate  bool
	WebUserName      string
	WebPasswordSet   bool
	BasicUserName    string
	BasicPasswordSet bool
	BlackIpList      []string
	WhiteIpList      []string
	IpListPriority   int
	CreateTime       string
	LastOnlineTime   string
	// LastOfflineTime is the end of the most recent session. It stays empty
	// while that session is still connected, so the list can hide it online.
	LastOfflineTime     string
	ConnectionHistory   []file.ConnectionEvent
	RegisteredOnly      bool
	RegisterKeySet      bool
	RegisterMaxHours    int
	ExpireTime          string
	UserExpireTime      string
	EffectiveExpireTime string
	ConnectionProtocol  string
	ConnectionProtocols []string
	ConnectionCommands  []clientBridgeCommand
	Instances           []clientInstanceRow
}

// clientFormView decorates the persisted client with a display-only Mbps
// value. Templates keep using the embedded model, while the bandwidth form no
// longer exposes the raw bps integer.
type clientFormView struct {
	*file.Client
	RateLimitMbps string
}

func newClientFormView(client *file.Client) *clientFormView {
	if client == nil {
		return nil
	}
	client.RLock()
	rateLimit := client.RateLimit
	client.RUnlock()
	return &clientFormView{Client: client, RateLimitMbps: rate.FormatMbps(rateLimit)}
}

type clientInstanceRow struct {
	InstanceID  string
	Hostname    string
	OS          string
	Arch        string
	Version     string
	Transport   string
	RemoteAddr  string
	LocalIPs    []string
	StartedAt   string
	ConnectedAt string
	Online      bool
}

type clientBridgeCommand struct {
	Key           string
	Label         string
	Protocol      string
	Transport     string
	Address       string
	Path          string
	ALPN          string
	TLS           bool
	Main          bool
	RequiresUDP   bool
	ViaHTTP3      bool
	NormalCommand string
	QuickCommand  string
	QuickFormat   string
}

func supportsRemoteClientUpdate(clientVersion string) bool {
	comparison, err := npsversion.Compare(clientVersion, npsversion.ClientUpdateMinVersion)
	return err == nil && comparison >= 0
}

// validateClientRegisterKey keeps registration links unambiguous.  A
// registration key must not equal any client's verify key or another
// client's registration key; an empty key simply disables client-specific
// registration while the administrator/public key can still be used.
func validateClientRegisterKey(id int, key, verifyKey string) error {
	key = strings.TrimSpace(key)
	verifyKey = strings.TrimSpace(verifyKey)
	if key == "" {
		return nil
	}
	if key == verifyKey {
		return errors.New("IP 登记密钥不能与客户端验证密钥相同")
	}
	duplicate := false
	file.GetDb().JsonDb.Clients.Range(func(_, value interface{}) bool {
		other, ok := value.(*file.Client)
		if !ok || other == nil {
			return true
		}
		other.RLock()
		if other.Id != id && (strings.TrimSpace(other.RegisterKey) == key || strings.TrimSpace(other.VerifyKey) == key) {
			duplicate = true
		}
		other.RUnlock()
		return !duplicate
	})
	if duplicate {
		return errors.New("IP 登记密钥已被其他客户端使用")
	}
	return nil
}

type clientListFlow struct {
	ExportFlow int64
	InletFlow  int64
	FlowLimit  int64
}

type clientListRate struct {
	NowRate      int64
	UploadRate   int64
	DownloadRate int64
}

// clientEditSnapshot lets the controller revert an in-place edit if the
// second, atomic data-layer validation loses a race with another ownership
// change. Existing tunnels and hosts deliberately keep the same Client
// pointer, so replacing it in the map would leave running proxies on stale
// settings.
type clientEditSnapshot struct {
	verifyKey        string
	userID           int
	remark           string
	rateLimit        int64
	flow             *file.Flow
	flowLimit        int64
	maxConn          int
	configConnAllow  bool
	maxTunnelNum     int
	webUserName      string
	webPassword      string
	cnf              *file.Config
	blackIPList      []string
	whiteIPList      []string
	ipListPriority   int
	registerKey      string
	registerMaxHours int
	registeredOnly   bool
	expireTime       string
}

func snapshotClientForEdit(client *file.Client) clientEditSnapshot {
	client.RLock()
	snapshot := clientEditSnapshot{
		verifyKey:        client.VerifyKey,
		userID:           client.UserId,
		remark:           client.Remark,
		rateLimit:        client.RateLimit,
		flow:             client.Flow,
		maxConn:          client.MaxConn,
		configConnAllow:  client.ConfigConnAllow,
		maxTunnelNum:     client.MaxTunnelNum,
		webUserName:      client.WebUserName,
		webPassword:      client.WebPassword,
		blackIPList:      append([]string(nil), client.BlackIpList...),
		whiteIPList:      append([]string(nil), client.WhiteIpList...),
		ipListPriority:   client.IpListPriority,
		registerKey:      client.RegisterKey,
		registerMaxHours: client.RegisterMaxHours,
		registeredOnly:   client.RegisteredOnly,
		expireTime:       client.ExpireTime,
	}
	if client.Cnf != nil {
		config := *client.Cnf
		snapshot.cnf = &config
	}
	client.RUnlock()
	_, _, snapshot.flowLimit = snapshot.flow.Snapshot()
	return snapshot
}

func (snapshot clientEditSnapshot) restore(client *file.Client) {
	client.Lock()
	client.VerifyKey = snapshot.verifyKey
	client.UserId = snapshot.userID
	client.Remark = snapshot.remark
	client.RateLimit = snapshot.rateLimit
	client.Flow = snapshot.flow
	client.MaxConn = snapshot.maxConn
	client.ConfigConnAllow = snapshot.configConnAllow
	client.MaxTunnelNum = snapshot.maxTunnelNum
	client.WebUserName = snapshot.webUserName
	client.WebPassword = snapshot.webPassword
	if snapshot.cnf == nil {
		client.Cnf = nil
	} else {
		config := *snapshot.cnf
		client.Cnf = &config
	}
	client.BlackIpList = append([]string(nil), snapshot.blackIPList...)
	client.WhiteIpList = append([]string(nil), snapshot.whiteIPList...)
	client.IpListPriority = snapshot.ipListPriority
	client.RegisterKey = snapshot.registerKey
	client.RegisterMaxHours = snapshot.registerMaxHours
	client.RegisteredOnly = snapshot.registeredOnly
	client.ExpireTime = snapshot.expireTime
	client.Unlock()
	client.SetSourceLists(snapshot.ipListPriority, snapshot.blackIPList, snapshot.whiteIPList, acl.ScopeUser, "client")
	if snapshot.flow != nil {
		snapshot.flow.SetLimit(snapshot.flowLimit)
	}
}

func keepClientBasicPassword(current, submitted string) string {
	if strings.TrimSpace(submitted) == "" {
		return current
	}
	return submitted
}

// mergeLegacyClientLogin keeps the old per-client dashboard credentials
// available without letting an edit form accidentally clear them. The current
// User model is the primary account boundary; these fields are only a
// deliberate compatibility escape hatch for older deployments.
func mergeLegacyClientLogin(currentUsername, currentPassword, submittedUsername, submittedPassword string, clear bool) (string, string, error) {
	if clear {
		return "", "", nil
	}
	if strings.TrimSpace(submittedUsername) == "" && strings.TrimSpace(submittedPassword) == "" {
		// Do not turn an unrelated edit into a migration failure when an old
		// record already contains an incomplete legacy pair. It remains usable
		// through the current User binding and can be repaired explicitly later.
		return currentUsername, currentPassword, nil
	}
	nextUsername, nextPassword := currentUsername, currentPassword
	if strings.TrimSpace(submittedUsername) != "" {
		nextUsername = submittedUsername
	}
	if strings.TrimSpace(submittedPassword) != "" {
		nextPassword = submittedPassword
	}
	if (strings.TrimSpace(nextUsername) == "") != (strings.TrimSpace(nextPassword) == "") {
		return nextUsername, nextPassword, errors.New("旧版客户端登录用户名和密码必须同时填写")
	}
	return nextUsername, nextPassword, nil
}

func parseClientOwnerID(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	userID, err := strconv.Atoi(value)
	if err != nil || userID < 0 {
		return 0, errors.New("所属用户无效")
	}
	return userID, nil
}

func requestedClientOwnerID(s *ClientController) (int, error) {
	return parseClientOwnerID(s.GetString("user_id"))
}

func clientOwnerFieldSubmitted(s *ClientController) bool {
	if s == nil || s.Ctx == nil || s.Ctx.Request == nil {
		return false
	}
	_ = s.Ctx.Request.ParseForm()
	_, submitted := s.Ctx.Request.Form["user_id"]
	return submitted
}

// userClientSettings contains the controls that an ordinary dashboard user is
// allowed to set on a client they own. Administrative ownership, quota,
// verification, expiry, and legacy-login fields are intentionally absent.
type userClientSettings struct {
	Remark           string
	BasicUser        string
	BasicPass        string
	Compress         bool
	Crypt            bool
	BlackIPList      []string
	WhiteIPList      []string
	IpListPriority   int
	RegisterKey      string
	RegisterMaxHours int
	RegisteredOnly   bool
	ExpireTime       string
}

func userClientSettingsFromRequest(s *ClientController) (userClientSettings, error) {
	expireTime, err := normalizeUserExpireTime(s.GetString("expire_time"))
	if err != nil {
		return userClientSettings{}, errors.New("到期时间格式无效")
	}
	return userClientSettings{
		Remark:           s.getEscapeString("remark"),
		BasicUser:        s.getEscapeString("u"),
		BasicPass:        s.getEscapeString("p"),
		Compress:         common.GetBoolByStr(s.getEscapeString("compress")),
		Crypt:            s.GetBoolNoErr("crypt"),
		BlackIPList:      RemoveRepeatedElement(strings.Split(s.getEscapeString("blackiplist"), "\r\n")),
		WhiteIPList:      RemoveRepeatedElement(strings.Split(s.getEscapeString("whiteiplist"), "\r\n")),
		IpListPriority:   s.GetIntNoErr("iplistpriority"),
		RegisterKey:      strings.TrimSpace(s.getEscapeString("register_key")),
		RegisterMaxHours: max(s.GetIntNoErr("register_max_hours"), 0),
		RegisteredOnly:   s.GetBoolNoErr("registered_only"),
		ExpireTime:       expireTime,
	}, nil
}

// newUserOwnedClient applies only the ordinary user's explicitly supported
// settings. The verification key is generated by DbUtils.NewClient; resource
// limits, ownership, expiry, and legacy Web credentials retain server-side
// defaults and cannot be forged through the request body.
func newUserOwnedClient(userID int, settings userClientSettings, createdAt time.Time) *file.Client {
	client := file.NewClient("", false, false)
	client.UserId = userID
	client.Remark = settings.Remark
	client.ConfigConnAllow = true
	client.Cnf.U = settings.BasicUser
	client.Cnf.P = settings.BasicPass
	client.Cnf.Compress = settings.Compress
	client.Cnf.Crypt = settings.Crypt
	client.BlackIpList = settings.BlackIPList
	client.WhiteIpList = settings.WhiteIPList
	client.IpListPriority = settings.IpListPriority
	client.RegisterKey = settings.RegisterKey
	client.RegisterMaxHours = settings.RegisterMaxHours
	client.RegisteredOnly = settings.RegisteredOnly
	client.ExpireTime = settings.ExpireTime
	client.SetSourceLists(settings.IpListPriority, settings.BlackIPList, settings.WhiteIPList, acl.ScopeUser, "client")
	client.CreateTime = createdAt.Format("2006-01-02 15:04:05")
	return client
}

// currentUserClientOwner resolves the owner used when an ordinary dashboard
// User creates a client. Legacy client-login sessions are intentionally
// excluded; they can manage only their already assigned client through the
// existing ownership checks.
func (s *ClientController) currentUserClientOwner() (int, error) {
	userID, ok := s.currentUserPrincipalID()
	if !ok {
		return 0, errors.New("只有用户账号可以新增客户端")
	}
	if !file.GetDb().IsUserActive(userID) {
		return 0, errors.New("所属用户不可用")
	}
	return userID, nil
}

func newClientListRows(clients []*file.Client) []*clientListRow {
	rows := make([]*clientListRow, 0, len(clients))
	for _, client := range clients {
		if client == nil {
			continue
		}
		client.RLock()
		flow, clientRate, userID, userName := client.Flow, client.Rate, client.UserId, client.UserName
		webUserName, webPasswordSet := client.WebUserName, client.WebPassword != ""
		basicUserName, basicPasswordSet := "", false
		if client.Cnf != nil {
			basicUserName, basicPasswordSet = client.Cnf.U, client.Cnf.P != ""
		}
		row := &clientListRow{
			Id:               client.Id,
			UserId:           userID,
			UserName:         html.UnescapeString(userName),
			VerifyKey:        client.VerifyKey,
			Addr:             client.Addr,
			LocalAddr:        client.LocalAddr,
			Remark:           html.UnescapeString(client.Remark),
			Status:           client.Status,
			IsConnect:        client.IsConnect,
			RateLimit:        client.RateLimit,
			RateLimitMbps:    rate.FormatMbps(client.RateLimit),
			NoStore:          client.NoStore,
			MaxConn:          client.MaxConn,
			NowConn:          atomic.LoadInt32(&client.NowConn),
			ConfigConnAllow:  client.ConfigConnAllow,
			MaxTunnelNum:     client.MaxTunnelNum,
			Version:          client.Version,
			CanRemoteUpdate:  supportsRemoteClientUpdate(client.Version),
			WebUserName:      webUserName,
			WebPasswordSet:   webPasswordSet,
			BasicUserName:    basicUserName,
			BasicPasswordSet: basicPasswordSet,
			BlackIpList:      append([]string(nil), client.BlackIpList...),
			WhiteIpList:      append([]string(nil), client.WhiteIpList...),
			IpListPriority:   client.IpListPriority,
			CreateTime:       client.CreateTime,
			LastOnlineTime:   client.LastOnlineTime,
			RegisteredOnly:   client.RegisteredOnly,
			RegisterKeySet:   strings.TrimSpace(client.RegisterKey) != "",
			RegisterMaxHours: client.RegisterMaxHours,
			ExpireTime:       client.ExpireTime,
		}
		client.RUnlock()
		row.ConnectionHistory = client.ConnectionHistorySnapshot()
		if count := len(row.ConnectionHistory); count > 0 {
			// Only the newest session may describe the current offline state;
			// an older event would misreport when the client is online again.
			row.LastOfflineTime = row.ConnectionHistory[count-1].OfflineTime
		}
		if userID > 0 {
			if user, err := file.GetDb().GetUser(userID); err == nil && user != nil {
				user.RLock()
				row.UserName = html.UnescapeString(user.UserName)
				row.UserRemark = html.UnescapeString(user.Remark)
				row.UserExpireTime = user.ExpireTime
				user.RUnlock()
			}
		}
		row.Flow.InletFlow, row.Flow.ExportFlow, row.Flow.FlowLimit = flow.Snapshot()
		if flow != nil {
			row.Rate.UploadRate, row.Rate.DownloadRate = flow.RateSnapshot()
		}
		if clientRate != nil {
			row.Rate.NowRate = clientRate.CurrentRate()
		}
		if effectiveExpireTime, err := file.GetDb().EffectiveClientExpireTime(client); err == nil {
			row.EffectiveExpireTime = effectiveExpireTime
		}
		if server.Bridge != nil {
			for _, instance := range server.Bridge.ClientInstances(client.Id) {
				row.Instances = append(row.Instances, clientInstanceRow{
					InstanceID:  instance.InstanceID,
					Hostname:    instance.Hostname,
					OS:          instance.OS,
					Arch:        instance.Arch,
					Version:     instance.Version,
					Transport:   bridgeendpoint.ProtocolName(instance.Transport),
					RemoteAddr:  instance.RemoteAddr,
					LocalIPs:    append([]string(nil), instance.LocalIPs...),
					StartedAt:   instance.StartedAt,
					ConnectedAt: instance.ConnectedAt,
					Online:      instance.Online,
				})
			}
			transports := server.Bridge.ActiveClientTransports(client.Id)
			row.IsConnect = len(transports) > 0
			for _, transport := range transports {
				if label := bridgeendpoint.ProtocolName(transport); label != "" {
					row.ConnectionProtocols = append(row.ConnectionProtocols, label)
				}
			}
			if selected := server.Bridge.SelectedClientTransport(client.Id); selected != "" {
				row.ConnectionProtocol = bridgeendpoint.ProtocolName(selected)
			}
			if row.ConnectionProtocol == "" && len(row.ConnectionProtocols) > 0 {
				row.ConnectionProtocol = row.ConnectionProtocols[0]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// DisconnectInstance closes one NPC process without removing the client
// registration or disconnecting other instances that share the same VKey.
func (s *ClientController) DisconnectInstance() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	if !s.RequireAdminOrClientOwner(id) {
		return
	}
	instanceID := strings.TrimSpace(s.GetString("instance_id"))
	if instanceID == "" {
		s.AjaxErr("缺少客户端实例 ID")
		return
	}
	if server.Bridge == nil {
		s.AjaxErr("Bridge 尚未初始化")
		return
	}
	client, err := file.GetDb().GetClient(id)
	if err != nil || client == nil {
		s.AjaxErr("客户端不存在")
		return
	}
	client.RLock()
	ownerID := client.UserId
	client.RUnlock()
	if err := server.DisconnectClientInstance(id, instanceID); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation("client.instance.disconnect", "client", id, ownerID, "", nil, map[string]string{
		"instance_id": instanceID,
	})
	s.AjaxOk("客户端实例已断开")
}

func attachClientBridgeCommands(rows []*clientListRow, requestHost string) []bridgeendpoint.Endpoint {
	serverURL := ""
	if global := file.GetDb().GetGlobal(); global != nil {
		serverURL = global.ServerUrl
	}
	endpoints := server.GetBridgeEndpoints(requestHost, serverURL)
	available := bridgeendpoint.Available(endpoints)
	executable := "./npc"
	if common.IsWindows() {
		executable = "npc.exe"
	}
	for _, row := range rows {
		if row == nil || strings.TrimSpace(row.VerifyKey) == "" {
			continue
		}
		row.ConnectionCommands = make([]clientBridgeCommand, 0, len(available))
		for _, endpoint := range available {
			fingerprint := ""
			if endpoint.TLS && crypt.IsCertSelfSigned() {
				fingerprint = crypt.GetCertFingerprint()
			}
			command, err := quickcommand.Normalize(quickcommand.Command{
				Name:           row.Remark,
				Server:         endpoint.Address,
				VKey:           row.VerifyKey,
				Endpoint:       endpoint.Key,
				Transport:      endpoint.Transport,
				TLS:            endpoint.TLS,
				TLSFingerprint: fingerprint,
				BridgePath:     endpoint.Path,
				QuicALPN:       endpoint.ALPN,
				TLSServerName:  endpoint.TLSServerName,
			})
			if err != nil {
				continue
			}
			quick, err := quickcommand.Encode(command)
			if err != nil {
				continue
			}
			format := "v2"
			if command.Transport == "tcp" && command.BridgePath == "" && command.QuicALPN == "" &&
				command.TLSServerName == "" && command.TLSCAFile == "" && !command.TLSInsecureSkipVerify {
				format = "v1"
			}
			row.ConnectionCommands = append(row.ConnectionCommands, clientBridgeCommand{
				Key:           endpoint.Key,
				Label:         endpoint.Label,
				Protocol:      endpoint.Protocol,
				Transport:     endpoint.Transport,
				Address:       endpoint.Address,
				Path:          endpoint.Path,
				ALPN:          endpoint.ALPN,
				TLS:           endpoint.TLS,
				Main:          endpoint.Main,
				RequiresUDP:   endpoint.UsesUDP,
				ViaHTTP3:      endpoint.ViaHTTP3,
				NormalCommand: command.CommandLine(executable),
				QuickCommand:  quick,
				QuickFormat:   format,
			})
		}
	}
	return endpoints
}

func (s *ClientController) List() {
	if s.Ctx.Request.Method == "GET" {
		s.Data["menu"] = "client"
		s.Data["client_update_min_version"] = npsversion.ClientUpdateMinVersion
		s.Data["allow_remote_update"] = beego.AppConfig.DefaultBool("allow_remote_update", true)
		s.setOwnerFilterData()
		s.SetInfo("client")
		s.display("client/list")
		return
	}
	start, length := s.GetAjaxParams()
	clientId := 0
	search, sort, order := s.getEscapeString("search"), s.getEscapeString("sort"), s.getEscapeString("order")
	var list []*file.Client
	var cnt int
	if s.IsAdmin() {
		owner, err := s.getOwnerListFilter()
		if err != nil {
			s.AjaxErr(err.Error())
			return
		}
		list, cnt = server.GetClientListByOwnerFilter(start, length, search, sort, order, clientId, owner, nil)
	} else {
		list, cnt = server.GetClientListForAllowedIds(start, length, search, sort, order, clientId, s.GetAllowedClientIds())
	}
	cmd := make(map[string]interface{})
	rows := newClientListRows(list)
	endpoints := attachClientBridgeCommands(rows, s.Ctx.Request.Host)
	global := file.GetDb().GetGlobal()
	serverURL := ""
	if global != nil {
		serverURL = global.ServerUrl
	}
	cmd["ip"] = publicBridgeHost(s.Ctx.Request.Host, serverURL, beego.AppConfig.String("bridge_addr"))
	cmd["bridgeType"] = beego.AppConfig.String("bridge_type")
	cmd["bridgePort"] = server.Bridge.TunnelPort
	cmd["bridgeEndpoints"] = endpoints
	s.AjaxTable(rows, cnt, cnt, cmd)
}

// Upgrade tells a connected, update-capable NPC to run its built-in updater.
// Updating is asynchronous; success here means only that the signal was sent.
func (s *ClientController) Upgrade() {
	if !s.RequirePost() || !s.RequireAdmin() {
		return
	}
	if !beego.AppConfig.DefaultBool("allow_remote_update", true) {
		s.AjaxErr("服务端已全局禁止远程升级")
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("客户端编号无效")
		return
	}
	client, err := file.GetDb().GetClient(id)
	if err != nil || client == nil {
		s.AjaxErr("客户端不存在")
		return
	}
	client.RLock()
	ownerID, clientVersion := client.UserId, client.Version
	enabled, noStore := client.Status, client.NoStore
	client.RUnlock()
	if !enabled || noStore {
		err = errors.New("客户端已停用或不支持远程升级")
		s.auditMutation("client.remote_update", "client", id, ownerID, "", err, nil)
		s.AjaxErr(err.Error())
		return
	}
	if !supportsRemoteClientUpdate(clientVersion) {
		err = fmt.Errorf("当前客户端版本 %q 不支持远程升级，请先手动升级到 v%s", clientVersion, npsversion.ClientUpdateMinVersion)
		s.auditMutation("client.remote_update", "client", id, ownerID, "", err, map[string]string{"version": clientVersion})
		s.AjaxErr(err.Error())
		return
	}
	if server.Bridge == nil {
		s.AjaxErr("Bridge 尚未初始化")
		return
	}
	target := strings.TrimSpace(s.GetString("version"))
	if target == "" {
		target, err = install.LatestVersion()
		if err != nil {
			s.AjaxErr(err.Error())
			return
		}
	}
	job, err := server.Bridge.StartClientUpdate(id, target)
	if err != nil {
		s.auditMutation("client.remote_update", "client", id, ownerID, "", err, map[string]string{"version": clientVersion})
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation("client.remote_update", "client", id, ownerID, "", nil, map[string]string{"version": clientVersion})
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{"status": 1, "msg": "升级任务已创建，等待客户端结果", "job": job})
	s.ServeJSON()
	s.StopRun()
}

// UpdateStatus deliberately does not query GitHub, so polling cannot exhaust
// rate limits or stall behind an unavailable external network.
func (s *ClientController) UpdateStatus() {
	if !s.RequireAdmin() {
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("客户端编号无效")
		return
	}
	if _, err := file.GetDb().GetClient(id); err != nil {
		s.AjaxErr("客户端不存在")
		return
	}
	var job interface{}
	if server.Bridge != nil {
		job = server.Bridge.ClientUpdateStatus(id)
	}
	s.Data["json"] = map[string]interface{}{"status": 1, "job": job}
	s.ServeJSON()
	s.StopRun()
}

// UpdateCheck compares a connected client's version with the latest stable
// GitHub release without mutating anything. Administrators use it to decide
// whether to send the remote-update signal from the version cell.
func (s *ClientController) UpdateCheck() {
	if !s.RequireAdmin() {
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("客户端编号无效")
		return
	}
	client, err := file.GetDb().GetClient(id)
	if err != nil || client == nil {
		s.AjaxErr("客户端不存在")
		return
	}
	client.RLock()
	currentVersion := client.Version
	enabled, noStore, isConnect := client.Status, client.NoStore, client.IsConnect
	client.RUnlock()

	result := map[string]interface{}{
		"status":            1,
		"current":           currentVersion,
		"latest":            "",
		"update_available":  false,
		"can_remote_update": supportsRemoteClientUpdate(currentVersion),
		"online":            isConnect,
		"enabled":           enabled && !noStore,
	}
	if !beego.AppConfig.DefaultBool("allow_remote_update", true) {
		result["can_remote_update"] = false
		result["update_reason"] = "管理员已全局禁止远程升级"
	}
	if server.Bridge != nil {
		capability, reason := server.Bridge.ClientUpdater(id)
		result["updater"] = capability
		result["job"] = server.Bridge.ClientUpdateStatus(id)
		if reason != "" {
			result["update_reason"] = reason
		}
		if capability == nil || !capability.Enabled {
			result["can_remote_update"] = false
		}
	}
	if latest, latestErr := install.LatestVersion(); latestErr != nil {
		result["check_error"] = latestErr.Error()
	} else if comparison, compareErr := npsversion.Compare(currentVersion, latest); compareErr != nil {
		result["check_error"] = "客户端版本号无法识别：" + compareErr.Error()
	} else {
		result["latest"] = latest
		result["update_available"] = comparison < 0
	}
	s.Data["json"] = result
	s.ServeJSON()
	s.StopRun()
}

// 添加客户端
func (s *ClientController) Add() {
	if s.Ctx.Request.Method == "GET" {
		s.Data["menu"] = "client"
		s.SetInfo("add client")
		// Only administrators need the owner selector. Ordinary Users are
		// always bound to their own account by the POST handler.
		if s.IsAdmin() {
			s.Data["users"], _ = file.GetDb().GetUserList(0, 10000, "")
		} else {
			if userID, err := s.currentUserClientOwner(); err == nil {
				if user, getErr := file.GetDb().GetUser(userID); getErr == nil && user != nil {
					s.Data["ownerExpireTime"] = user.ExpireTime
				}
			}
		}
		s.display()
	} else {
		if !s.RequirePost() {
			return
		}
		rateLimitBps, rateErr := clientRateLimitBps(s)
		if rateErr != nil {
			s.AjaxErr(rateErr.Error())
			return
		}
		isAdmin := s.IsAdmin()
		var t *file.Client
		if isAdmin {
			userID, err := requestedClientOwnerID(s)
			if err != nil {
				s.AjaxErr(err.Error())
				return
			}
			if err := file.GetDb().ValidateClientOwner(userID); err != nil {
				s.AjaxErr(err.Error())
				return
			}
			webUsername := s.getEscapeString("web_username")
			webPassword := s.getEscapeString("web_password")
			if _, _, err := mergeLegacyClientLogin("", "", webUsername, webPassword, false); err != nil {
				s.AjaxErr(err.Error())
				return
			}
			expireTime, expireErr := normalizeUserExpireTime(s.GetString("expire_time"))
			if expireErr != nil {
				s.AjaxErr("到期时间格式无效")
				return
			}
			id := int(file.GetDb().JsonDb.GetClientId())
			t = &file.Client{
				VerifyKey: s.getEscapeString("vkey"),
				Id:        id,
				UserId:    userID,
				Status:    true,
				Remark:    s.getEscapeString("remark"),
				Cnf: &file.Config{
					U:        s.getEscapeString("u"),
					P:        s.getEscapeString("p"),
					Compress: common.GetBoolByStr(s.getEscapeString("compress")),
					Crypt:    s.GetBoolNoErr("crypt"),
				},
				ConfigConnAllow: s.GetBoolNoErr("config_conn_allow"),
				RateLimit:       rateLimitBps,
				MaxConn:         s.GetIntNoErr("max_conn"),
				WebUserName:     webUsername,
				WebPassword:     webPassword,
				MaxTunnelNum:    s.GetIntNoErr("max_tunnel"),
				Flow: &file.Flow{
					ExportFlow: 0,
					InletFlow:  0,
					FlowLimit:  int64(s.GetIntNoErr("flow_limit")),
				},
				BlackIpList:      RemoveRepeatedElement(strings.Split(s.getEscapeString("blackiplist"), "\r\n")),
				WhiteIpList:      RemoveRepeatedElement(strings.Split(s.getEscapeString("whiteiplist"), "\r\n")),
				IpListPriority:   s.GetIntNoErr("iplistpriority"),
				RegisterKey:      strings.TrimSpace(s.getEscapeString("register_key")),
				RegisterMaxHours: max(s.GetIntNoErr("register_max_hours"), 0),
				RegisteredOnly:   s.GetBoolNoErr("registered_only"),
				ExpireTime:       expireTime,
				CreateTime:       time.Now().Format("2006-01-02 15:04:05"),
			}
			t.SetSourceLists(t.IpListPriority, t.BlackIpList, t.WhiteIpList, acl.ScopeUser, "client")
		} else {
			userID, err := s.currentUserClientOwner()
			if err != nil {
				s.AjaxErr(err.Error())
				return
			}
			settings, settingsErr := userClientSettingsFromRequest(s)
			if settingsErr != nil {
				s.AjaxErr(settingsErr.Error())
				return
			}
			t = newUserOwnedClient(userID, settings, time.Now())
		}
		if err := validateSourceAccessLists(acl.ScopeUser, t.IpListPriority, t.BlackIpList, t.WhiteIpList); err != nil {
			s.AjaxErr("客户端 IP 名单无效: " + err.Error())
			return
		}
		if err := validateClientRegisterKey(t.Id, t.RegisterKey, t.VerifyKey); err != nil {
			s.AjaxErr(err.Error())
			return
		}
		create := file.GetDb().NewClient
		if isAdmin {
			create = file.GetDb().NewClientAsAdmin
		}
		if err := create(t); err != nil {
			s.AjaxErr(err.Error())
			return
		}
		s.auditMutation("client.create", "client", t.Id, t.UserId, "", nil, map[string]string{"remark": t.Remark})
		s.AjaxOkWithId("add success", t.Id)
	}
}
func (s *ClientController) GetClient() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	c, err := file.GetDb().GetClient(id)
	if err != nil || c == nil {
		if err == nil {
			err = errors.New("客户端不存在")
		}
		s.Data["json"] = s.ajaxDetail(nil, err)
		s.ServeJSON()
		s.StopRun()
		return
	}
	// Never serialize the mutable Client model directly here. It contains
	// WebPassword and basic-auth credentials. The list DTO is
	// deliberately limited to fields that are safe for an authenticated
	// management response and is also consistent with /client/list.
	rows := newClientListRows([]*file.Client{c})
	attachClientBridgeCommands(rows, s.Ctx.Request.Host)
	if len(rows) != 1 {
		s.Data["json"] = s.ajaxDetail(nil, errors.New("客户端不存在"))
		s.ServeJSON()
		s.StopRun()
		return
	}
	s.Data["json"] = s.ajaxDetail(rows[0], nil)
	s.ServeJSON()
	s.StopRun()
}

// 修改客户端
func (s *ClientController) Edit() {
	id := s.GetIntNoErr("id")
	if s.Ctx.Request.Method == "GET" {
		s.Data["menu"] = "client"
		if c, err := file.GetDb().GetClient(id); err != nil {
			s.error()
			return
		} else {
			view := newClientFormView(c)
			s.Data["c"] = view
			s.Data["clientRateLimitMbps"] = view.RateLimitMbps
			if s.IsAdmin() {
				s.Data["users"], _ = file.GetDb().GetUserList(0, 10000, "")
			} else if c != nil {
				if user, getErr := file.GetDb().GetUser(c.UserId); getErr == nil && user != nil {
					s.Data["ownerExpireTime"] = user.ExpireTime
				}
			}
			s.Data["BlackIpList"] = strings.Join(c.BlackIpList, "\r\n")
			s.Data["WhiteIpList"] = strings.Join(c.WhiteIpList, "\r\n")
		}
		s.SetInfo("edit client")
		s.display()
	} else {
		if !s.RequirePost() {
			return
		}
		c, err := file.GetDb().GetClient(id)
		if err != nil || c == nil {
			s.AjaxErr("client ID not found")
			return
		}
		rateLimitBps, rateErr := clientRateLimitBps(s)
		if rateErr != nil {
			s.AjaxErr(rateErr.Error())
			return
		}

		isAdmin := s.IsAdmin()
		if !isAdmin && !isAllowedClient(c.Id, s.GetAllowedClientIds()) {
			// Prepare performs the same check for normal browser requests. Keep
			// it here as a defense in depth for direct controller/API invocation.
			s.AjaxErr("permission denied")
			return
		}
		if isAdmin && s.Ctx.Request.FormValue("vkey") != "" && !file.GetDb().VerifyVkey(s.getEscapeString("vkey"), c.Id) {
			s.AjaxErr("Vkey duplicate, please reset")
			return
		}

		before := snapshotClientForEdit(c)
		// /api/v1 PATCH merges only the JSON fields the caller sent into the
		// request form. Treat omitted fields as "keep the stored value" rather
		// than letting the legacy getters return empty strings and erase auth
		// material, remarks, or limits.
		_ = s.Ctx.Request.ParseForm()
		fieldSubmitted := func(key string) bool {
			_, submitted := s.Ctx.Request.Form[key]
			return submitted
		}
		currentBasicPassword := ""
		if before.cnf != nil {
			currentBasicPassword = before.cnf.P
		}
		remark := before.remark
		if fieldSubmitted("remark") {
			remark = s.getEscapeString("remark")
		}
		cnfUser := ""
		if before.cnf != nil {
			cnfUser = before.cnf.U
		}
		if fieldSubmitted("u") {
			cnfUser = s.getEscapeString("u")
		}
		cnfPassword := keepClientBasicPassword(currentBasicPassword, s.getEscapeString("p"))
		compress := false
		cryptEnabled := false
		if before.cnf != nil {
			compress, cryptEnabled = before.cnf.Compress, before.cnf.Crypt
		}
		if fieldSubmitted("compress") {
			compress = common.GetBoolByStr(s.getEscapeString("compress"))
		}
		if fieldSubmitted("crypt") {
			cryptEnabled = s.GetBoolNoErr("crypt")
		}
		blackIPList := append([]string(nil), before.blackIPList...)
		whiteIPList := append([]string(nil), before.whiteIPList...)
		if fieldSubmitted("blackiplist") {
			blackIPList = RemoveRepeatedElement(strings.Split(s.getEscapeString("blackiplist"), "\r\n"))
		}
		if fieldSubmitted("whiteiplist") {
			whiteIPList = RemoveRepeatedElement(strings.Split(s.getEscapeString("whiteiplist"), "\r\n"))
		}
		ipListPriority := s.GetIntNoErr("iplistpriority")
		registerKey := before.registerKey
		if fieldSubmitted("register_key") {
			registerKey = strings.TrimSpace(s.getEscapeString("register_key"))
		}
		registerMaxHours := before.registerMaxHours
		if fieldSubmitted("register_max_hours") {
			registerMaxHours = max(s.GetIntNoErr("register_max_hours"), 0)
		}
		registeredOnly := before.registeredOnly
		if fieldSubmitted("registered_only") {
			registeredOnly = s.GetBoolNoErr("registered_only")
		}
		if !fieldSubmitted("iplistpriority") {
			ipListPriority = before.ipListPriority
		}
		verifyKey := before.verifyKey
		if isAdmin {
			if fieldSubmitted("vkey") {
				verifyKey = s.getEscapeString("vkey")
			}
		}

		selectedUserID := before.userID
		legacyUsername, legacyPassword, expireTime := "", "", before.expireTime
		if isAdmin {
			if fieldSubmitted("expire_time") {
				expireTime, err = normalizeUserExpireTime(s.GetString("expire_time"))
				if err != nil {
					s.AjaxErr("到期时间格式无效")
					return
				}
			}
		} else {
			// 普通用户同样可以给“自己的客户端”设置独立到期时间；
			// 未提交该字段时保留原值，边界由 ValidateClientAssignment 校验。
			if fieldSubmitted("expire_time") {
				expireTime, err = normalizeUserExpireTime(s.GetString("expire_time"))
				if err != nil {
					s.AjaxErr("到期时间格式无效")
					return
				}
			}
		}
		if isAdmin {
			webUsername, webPassword := "", ""
			if before.webUserName != "" && !fieldSubmitted("web_username") {
				webUsername = before.webUserName
			}
			if fieldSubmitted("web_username") {
				webUsername = s.getEscapeString("web_username")
			}
			if fieldSubmitted("web_password") {
				webPassword = s.getEscapeString("web_password")
			}
			legacyUsername, legacyPassword, err = mergeLegacyClientLogin(
				before.webUserName,
				before.webPassword,
				webUsername,
				webPassword,
				s.GetBoolNoErr("clear_legacy_web_login"),
			)
			if err != nil {
				s.AjaxErr(err.Error())
				return
			}
			if clientOwnerFieldSubmitted(s) {
				selectedUserID, err = requestedClientOwnerID(s)
				if err != nil {
					s.AjaxErr(err.Error())
					return
				}
				if err := file.GetDb().ValidateClientOwner(selectedUserID); err != nil {
					s.AjaxErr(err.Error())
					return
				}
			}
		}
		validateAssignment := file.GetDb().ValidateClientAssignment
		if isAdmin {
			validateAssignment = file.GetDb().ValidateClientAssignmentAsAdmin
		}
		if err := validateAssignment(&file.Client{
			Id:         c.Id,
			UserId:     selectedUserID,
			ExpireTime: expireTime,
		}, c.Id); err != nil {
			s.AjaxErr(err.Error())
			return
		}
		if err := validateSourceAccessLists(acl.ScopeUser, ipListPriority, blackIPList, whiteIPList); err != nil {
			s.AjaxErr("客户端 IP 名单无效: " + err.Error())
			return
		}
		if err := validateClientRegisterKey(c.Id, registerKey, verifyKey); err != nil {
			s.AjaxErr(err.Error())
			return
		}

		c.Lock()
		if c.Cnf == nil {
			c.Cnf = &file.Config{}
		}
		if c.Flow == nil {
			c.Flow = &file.Flow{}
		}
		if isAdmin {
			c.VerifyKey = verifyKey
			c.UserId = selectedUserID
			if fieldSubmitted("flow_limit") {
				c.Flow.SetLimit(int64(s.GetIntNoErr("flow_limit")))
			}
			if s.GetBoolNoErr("reset_flow") {
				inlet := int64(s.GetIntNoErr("reset_inlet_flow"))
				export := int64(s.GetIntNoErr("reset_export_flow"))
				c.Flow.ResetCounters(inlet, export)
			}
			_, rateSubmitted := s.Ctx.Request.Form["rate_limit"]
			if rateSubmitted {
				c.RateLimit = rateLimitBps
			}
			if fieldSubmitted("max_conn") {
				c.MaxConn = s.GetIntNoErr("max_conn")
			}
			if fieldSubmitted("max_tunnel") {
				c.MaxTunnelNum = s.GetIntNoErr("max_tunnel")
			}
			c.WebUserName = legacyUsername
			c.WebPassword = legacyPassword
			if fieldSubmitted("config_conn_allow") {
				c.ConfigConnAllow = s.GetBoolNoErr("config_conn_allow")
			}
		}
		c.ExpireTime = expireTime
		c.Remark = remark
		c.Cnf.U = cnfUser
		c.Cnf.P = cnfPassword
		c.Cnf.Compress = compress
		c.Cnf.Crypt = cryptEnabled
		c.BlackIpList = blackIPList
		c.WhiteIpList = whiteIPList
		c.IpListPriority = ipListPriority
		c.RegisterKey = registerKey
		c.RegisterMaxHours = registerMaxHours
		c.RegisteredOnly = registeredOnly
		c.Unlock()
		c.SetSourceLists(ipListPriority, blackIPList, whiteIPList, acl.ScopeUser, "client")
		updateClient := file.GetDb().UpdateClient
		if isAdmin {
			updateClient = file.GetDb().UpdateClientAsAdmin
		}
		if err := updateClient(c); err != nil {
			before.restore(c)
			s.AjaxErr(err.Error())
			return
		}
		c.RLock()
		ownerID, remark := c.UserId, c.Remark
		c.RUnlock()
		s.auditMutation("client.update", "client", id, ownerID, "", nil, map[string]string{"remark": remark})
		if server.Bridge != nil {
			c.RLock()
			configConnAllow := c.ConfigConnAllow
			c.RUnlock()
			if configConnAllow {
				_ = server.Bridge.RequestClientFileTasks(id)
			} else {
				// Delivery was switched off: stop panel-published directories so
				// they do not keep serving after the permission is revoked.
				_ = server.Bridge.StopClientFileTasks(id)
			}
		}
		s.AjaxOk("save success")
	}
}

func RemoveRepeatedElement(arr []string) (newArr []string) {
	newArr = make([]string, 0)
	for i := 0; i < len(arr); i++ {
		// 过滤空IP
		if strings.TrimSpace(arr[i]) == "" {
			continue
		}
		repeat := false
		for j := i + 1; j < len(arr); j++ {
			if arr[i] == arr[j] {
				repeat = true
				break
			}
		}
		if !repeat {
			newArr = append(newArr, arr[i])
		}
	}
	return
}

// 支持的过期时间日期格式
var expireTimeFormats = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006/01/02",
	time.RFC3339,
}

// ParseExpireTime 尝试用多种格式解析过期时间字符串
func ParseExpireTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range expireTimeFormats {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// normalizeExpireTime 将用户输入的过期时间统一为 "2006-01-02 15:04:05" 格式
func normalizeExpireTime(s string) string {
	if t, ok := ParseExpireTime(s); ok {
		return t.Format("2006-01-02 15:04:05")
	}
	return ""
}

// 更改状态
func (s *ClientController) ChangeStatus() {
	if !s.RequirePost() {
		return
	}
	if !s.RequireAdmin() {
		return
	}
	id := s.GetIntNoErr("id")
	if client, err := file.GetDb().GetClient(id); err == nil {
		status := s.GetBoolNoErr("status")
		client.Lock()
		previousStatus := client.Status
		client.Status = status
		ownerID := client.UserId
		client.Unlock()
		if err := file.GetDb().JsonDb.StoreClientsToJsonFileErr(); err != nil {
			client.Lock()
			client.Status = previousStatus
			client.Unlock()
			s.AjaxErr("状态保存失败")
			return
		}
		if !status {
			server.DelClientConnect(client.Id)
		}
		s.auditMutation("client.status_change", "client", id, ownerID, "", nil, map[string]string{"status": strconv.FormatBool(status)})
		s.AjaxOk("modified success")
		return
	}
	s.AjaxErr("modified fail")
}

// 删除客户端
func (s *ClientController) Del() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	if !s.RequireAdminOrClientOwner(id) {
		return
	}
	client, err := file.GetDb().GetClient(id)
	if err != nil || client == nil {
		s.AjaxErr("delete error")
		return
	}
	client.RLock()
	ownerID := client.UserId
	client.RUnlock()
	var committedClients []*file.Client
	var committedTasks []*file.Tunnel
	afterCommit := func(clients []*file.Client, tasks []*file.Tunnel, _ []*file.Host) {
		committedClients = clients
		committedTasks = tasks
	}
	if s.IsAdmin() {
		err = file.GetDb().DelClientCascadeWithHook(id, afterCommit)
	} else {
		userID, ok := s.currentUserPrincipalID()
		if !ok {
			s.rejectRequest(http.StatusForbidden, "permission denied")
			return
		}
		err = file.GetDb().DelClientCascadeForUserWithHook(id, userID, afterCommit)
	}
	if err != nil {
		s.AjaxErr("delete error")
		return
	}
	clientID := id
	if len(committedClients) > 0 && committedClients[0] != nil {
		clientID = committedClients[0].Id
	}
	if cleanupErr := server.FinalizeCommittedClientDeletion(clientID, committedTasks); cleanupErr != nil {
		logs.Warn("client %d was deleted but runtime cleanup failed: %v", clientID, cleanupErr)
	}
	s.auditMutation("client.delete", "client", id, ownerID, "", nil, nil)
	s.AjaxOk("delete success")
}

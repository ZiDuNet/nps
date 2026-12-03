package server

import (
	"ehang.io/nps/lib/version"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ehang.io/nps/bridge"
	"ehang.io/nps/lib/bridgeendpoint"
	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/file"
	"ehang.io/nps/lib/ipreg"
	"ehang.io/nps/lib/rate"
	"ehang.io/nps/server/proxy"
	"ehang.io/nps/server/tool"
	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
	"github.com/djylb/holepunch/protocol"
	"github.com/djylb/holepunch/stun"
)

var (
	Bridge          *bridge.Bridge
	RunList         sync.Map // task IDs plus the private management service key
	flowStoreStop   chan struct{}
	flowStoreMu     sync.Mutex
	taskLifecycleMu sync.Mutex
)

// managementRunListKey is deliberately not an int. Task IDs are public input
// at the Web/API boundary, so management listeners must not share that key
// space even when a malformed request uses zero or a negative value.
type managementRunListKey struct{ _ byte }

var managementServiceKey managementRunListKey

// GetBridgeEndpoints returns Bridge listeners that are enabled in the active
// configuration and currently listening. HTTP/3 shares the management HTTP
// service and can be skipped even when configured, so its runtime state is
// checked before exposing a copyable client command.
func GetBridgeEndpoints(requestHost, serverURL string) []bridgeendpoint.Endpoint {
	endpoints := bridgeendpoint.Enabled(bridgeendpoint.Resolve(
		bridgeendpoint.FromAppConfig(requestHost, serverURL),
	))
	if managementHTTP3Listening() {
		return endpoints
	}
	filtered := make([]bridgeendpoint.Endpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if endpoint.Key != "http3" {
			filtered = append(filtered, endpoint)
		}
	}
	return filtered
}

func managementHTTP3Listening() bool {
	value, ok := RunList.Load(managementServiceKey)
	if !ok || value == nil {
		return false
	}
	checker, ok := value.(interface{ HTTP3Listening() bool })
	return ok && checker.HTTP3Listening()
}

func refreshClientHealthConfig(clientID int) {
	if Bridge == nil || clientID <= 0 {
		return
	}
	_ = Bridge.RequestClientHealthConfig(clientID)
}

// managementService owns both listeners that are started for the default
// server process: the HTTP/HTTPS virtual-host proxy and the Web management
// panel. Its RunList entry uses managementServiceKey, which is outside the
// task ID namespace.
type managementService struct {
	web  proxy.Service
	host proxy.Service
}

func (s *managementService) Start() error {
	if s == nil || s.web == nil {
		return errors.New("management service is not configured")
	}
	hostStarted := false
	if s.host != nil {
		if err := s.host.Start(); err != nil {
			// The management panel is the recovery path for a bad or occupied
			// HTTP(S) proxy port, so keep it available in degraded mode.
			logs.Warn("start HTTP/HTTPS host proxy failed: %v", err)
		} else {
			hostStarted = true
		}
	}
	if err := s.web.Start(); err != nil {
		if hostStarted {
			_ = s.host.Close()
		}
		return err
	}
	return nil
}

func (s *managementService) Close() error {
	if s == nil {
		return nil
	}
	if Bridge != nil {
		Bridge.StopP2P()
		Bridge.CloseVirtualBridgeListeners()
	}
	var closeErr error
	if s.web != nil {
		if err := s.web.Close(); err != nil {
			closeErr = err
		}
	}
	if s.host != nil {
		if err := s.host.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	return closeErr
}

func (s *managementService) HTTP3Listening() bool {
	if s == nil || s.host == nil {
		return false
	}
	checker, ok := s.host.(interface{ HTTP3Listening() bool })
	return ok && checker.HTTP3Listening()
}

func init() {
	RunList = sync.Map{}
	tool.SetTunnelLookup(func(id int) (tool.TunnelDialer, bool) {
		task, err := file.GetDb().GetTask(id)
		if err != nil || task == nil {
			return nil, false
		}
		task.RLock()
		mode, status := task.Mode, task.Status
		target := ""
		if task.Target != nil {
			task.Target.RLock()
			target = strings.TrimSpace(task.Target.TargetStr)
			task.Target.RUnlock()
		}
		task.RUnlock()
		if !status || (mode != "tcp" && mode != "file" && mode != "tcpTrans" && mode != "httpProxy" && mode != "mixProxy") {
			return nil, false
		}
		// Keep nested graphs one level deep. This matches the supported route
		// model and prevents a pair of user-controlled tunnel targets from
		// creating a forwarding cycle.
		if strings.HasPrefix(strings.ToLower(target), "tunnel://") || strings.HasPrefix(strings.ToLower(target), "bridge://") {
			return nil, false
		}
		service, ok := RunList.Load(id)
		if !ok {
			return nil, false
		}
		dialer, ok := service.(tool.TunnelDialer)
		return dialer, ok
	})
}

func forEachStoredTunnel(tasks *sync.Map, visit func(*file.Tunnel)) {
	if tasks == nil || visit == nil {
		return
	}
	tasks.Range(func(key, value interface{}) bool {
		task, ok := value.(*file.Tunnel)
		if ok && task != nil {
			visit(task)
		}
		return true
	})
}

// init task from db
func InitFromCsv() {
	//Add a public password
	if vkey := beego.AppConfig.String("public_vkey"); vkey != "" {
		c := file.NewClient(vkey, true, true)
		if err := file.GetDb().NewClient(c); err != nil {
			logs.Warn("restore public vkey client failed: %v", err)
		}
	}
	//Initialize services in server-side files
	forEachStoredTunnel(&file.GetDb().JsonDb.Tasks, func(task *file.Tunnel) {
		task.RLock()
		status := task.Status
		task.RUnlock()
		if status {
			if err := AddTask(task); err != nil {
				logs.Warn("restore task %d failed: %v", task.Id, err)
			}
		}
	})
}

// get bridge command
func DealBridgeTask() {
	for {
		select {
		case t := <-Bridge.OpenTask:
			if t != nil {
				StartTask(t.Id)
			}
		case t := <-Bridge.CloseTask:
			if t != nil {
				StopServer(t.Id)
			}
		case id := <-Bridge.CloseClient:
			DelTunnelAndHostByClientId(id, true)
			if v, ok := file.GetDb().JsonDb.Clients.Load(id); ok {
				client, valid := v.(*file.Client)
				if valid && client != nil && client.NoStore {
					file.GetDb().DelClient(id)
				}
			}
		case s := <-Bridge.SecretChan:
			if s == nil || s.Conn == nil || s.Conn.Conn == nil {
				continue
			}
			logs.Trace("New secret connection, addr", s.Conn.Conn.RemoteAddr())
			if t := file.GetDb().GetTaskByMd5Password(s.Password); t != nil {
				t.RLock()
				status, mode := t.Status, t.Mode
				t.RUnlock()
				if status && (mode == "secret" || mode == "p2p") {
					allowLocalProxy, allowSecretLink, allowSecretLocal := proxy.SecretConfig()
					secretServer := proxy.NewSecretServer(Bridge, t, allowLocalProxy, allowSecretLink, allowSecretLocal)
					if err := secretServer.HandleSecret(s.Conn.Conn); err != nil {
						logs.Warn("secret connection rejected: %s", err)
					}
				} else {
					_ = s.Conn.Close()
					logs.Trace("This key %s cannot be processed,status is close", s.Password)
				}
			} else {
				logs.Trace("This key %s cannot be processed", s.Password)
				s.Conn.Close()
			}
		}
	}
}

// start a new server
func StartNewServer(bridgePort int, cnf *file.Tunnel, bridgeType string, bridgeDisconnect int) error {
	if cnf == nil {
		return errors.New("management service configuration is nil")
	}
	if Bridge != nil {
		// A reload/restart in the same process must not leave the previous
		// observer sockets and coordinator goroutines alive while a new Bridge
		// is being bound.
		Bridge.StopP2P()
	}
	Bridge = bridge.NewTunnel(bridgePort, bridgeType, common.GetBoolByStr(beego.AppConfig.String("ip_limit")), &RunList, bridgeDisconnect)
	if mode := strings.TrimSpace(beego.AppConfig.String("bridge_select_mode")); mode != "" {
		if err := bridge.SetClientSelectMode(mode); err != nil {
			logs.Warn("Bridge 连接选主策略无效，将使用 Primary：%v", err)
		} else {
			logs.Info("Bridge 连接选主策略：%s", mode)
		}
	}
	if err := Bridge.StartTunnel(); err != nil {
		return err
	}
	startModernP2P()
	if p, err := beego.AppConfig.Int("p2p_port"); err == nil && p > 0 && p+2 <= 65535 {
		go proxy.NewP2PServer(p).Start()
		go proxy.NewP2PServer(p + 1).Start()
		go proxy.NewP2PServer(p + 2).Start()
	} else if err == nil && p != 0 {
		logs.Warn("旧版 P2P 未启动：p2p_port=%d 必须在 1..65533 范围内", p)
	}
	go DealBridgeTask()
	go dealClientFlow()
	go dealClientExpire()
	tool.StartIORateCollector()
	RestartFlowStoreTimer()
	// Restore persisted services before constructing the synthetic management
	// service. NewMode must remain side-effect free so it can also be called by
	// addTask while taskLifecycleMu is held.
	InitFromCsv()
	if svr := NewMode(Bridge, cnf); svr != nil {
		if cnf.Mode == "webServer" {
			// Hosts are stored independently from tunnel tasks. Start the shared
			// HTTP/HTTPS virtual-host proxy alongside the management panel so a
			// fresh server still serves persisted host entries.
			hostTask := &file.Tunnel{Id: -1, Mode: "httpHostServer", Status: true}
			svr = &managementService{web: svr, host: NewMode(Bridge, hostTask)}
		}
		RunList.Store(managementServiceKey, svr)
		// WebServer.Start serves until Close, so register the real service before
		// launching it. The management listener is intentionally not addressable
		// through StopServer, whose IDs are untrusted task IDs.
		go func() {
			if err := svr.Start(); err != nil {
				logs.Error(err)
				RunList.CompareAndDelete(managementServiceKey, svr)
			}
		}()
	} else {
		return errors.New("incorrect startup mode " + cnf.Mode)
	}
	return nil
}

func startModernP2P() {
	port := beego.AppConfig.DefaultInt("p2p_port", 0)
	if port <= 0 || Bridge == nil {
		return
	}
	stunServers := strings.TrimSpace(beego.AppConfig.String("p2p_stun_servers"))
	var stunList []string
	if stunServers == "" {
		stunList = stun.DefaultServers()
	} else if !strings.EqualFold(stunServers, "none") {
		for _, item := range strings.Split(stunServers, ",") {
			if value := strings.TrimSpace(item); value != "" {
				stunList = append(stunList, value)
			}
		}
	}
	lease := beego.AppConfig.DefaultInt("p2p_portmap_lease_seconds", 3600)
	if lease < 0 {
		lease = 0
	}
	if lease > math.MaxInt32 {
		lease = math.MaxInt32
	}
	modernPort := port + 3 // keep the historical three UDP relay ports available to old NPCs
	if modernPort+2 > 65535 {
		logs.Warn("现代 P2P 未启用：p2p_port=%d 后没有可用的三个 UDP 观察端口", port)
		return
	}
	if err := Bridge.StartP2P(bridge.P2PConfig{
		BasePort:    modernPort,
		IP:          strings.TrimSpace(beego.AppConfig.String("p2p_ip")),
		STUNServers: stunList,
		Timeouts: protocol.Timeouts{
			ProbeTimeoutMs:     uint32(max(0, beego.AppConfig.DefaultInt("p2p_probe_timeout_ms", 0))),
			HandshakeTimeoutMs: uint32(max(0, beego.AppConfig.DefaultInt("p2p_handshake_timeout_ms", 0))),
			TransportTimeoutMs: uint32(max(0, beego.AppConfig.DefaultInt("p2p_transport_timeout_ms", 0))),
		},
		PortMapping: protocol.PortMappingPolicy{
			EnableUPnP:   boolPtr(beego.AppConfig.DefaultBool("p2p_enable_upnp_portmap", false)),
			EnablePCP:    boolPtr(beego.AppConfig.DefaultBool("p2p_enable_pcp_portmap", false)),
			EnableNATPMP: boolPtr(beego.AppConfig.DefaultBool("p2p_enable_natpmp_portmap", false)),
			LeaseSeconds: uint32(lease),
		},
	}); err != nil {
		logs.Warn("现代 P2P 未启用：%v", err)
		return
	}
	if value := strings.TrimSpace(beego.AppConfig.String("p2p_ip")); value != "" {
		if _, err := netip.ParseAddr(strings.Trim(value, "[]")); err != nil {
			logs.Info("P2P 使用地址/域名 %q", value)
		}
	}
	logs.Info("现代 P2P 已启用，UDP 观察端口 %d-%d（旧版转发端口仍使用 %d-%d）", modernPort, modernPort+2, port, port+2)
}

func boolPtr(value bool) *bool { return &value }

func dealClientFlow() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			dealClientData()
		}
	}
}

// new a server by mode name
func NewMode(Bridge *bridge.Bridge, c *file.Tunnel) proxy.Service {
	if c == nil {
		return nil
	}
	var service proxy.Service
	c.RLock()
	mode := c.Mode
	c.RUnlock()
	switch mode {
	case "tcp", "file":
		service = proxy.NewTunnelModeServer(proxy.ProcessTunnel, Bridge, c)
	case "mixProxy":
		service = proxy.NewTunnelModeServer(proxy.ProcessMix, Bridge, c)
	case "socks5":
		service = proxy.NewSock5ModeServer(Bridge, c)
	case "httpProxy":
		service = proxy.NewTunnelModeServer(proxy.ProcessHttp, Bridge, c)
	case "tcpTrans":
		service = proxy.NewTunnelModeServer(proxy.HandleTrans, Bridge, c)
	case "udp":
		service = proxy.NewUdpModeServer(Bridge, c)
	case "webServer":
		service = proxy.NewWebServer(Bridge)
	case "httpHostServer":
		httpPort, _ := beego.AppConfig.Int("http_proxy_port")
		httpsPort, _ := beego.AppConfig.Int("https_proxy_port")
		http3Port, _ := beego.AppConfig.Int("http3_proxy_port")
		useCache, _ := beego.AppConfig.Bool("http_cache")
		cacheLen, _ := beego.AppConfig.Int("http_cache_length")
		addOrigin, _ := beego.AppConfig.Bool("http_add_origin_header")
		service = proxy.NewHttp(Bridge, c, httpPort, httpsPort, useCache, cacheLen, addOrigin, http3Port)
	}
	return service
}

// stop server
func StopServer(id int) error {
	if err := validateTaskID(id); err != nil {
		return err
	}
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	return stopServer(id)
}

func validateTaskID(id int) error {
	if id > 0 {
		return nil
	}
	// Negative IDs are reserved for NoStore tunnels created from an NPC
	// configuration. They are valid for the runtime lifecycle but must never
	// be accepted merely because an arbitrary negative number was supplied.
	if id < 0 {
		if task, err := file.GetDb().GetTask(id); err == nil && task != nil {
			task.RLock()
			noStore := task.NoStore
			task.RUnlock()
			if noStore {
				return nil
			}
		}
	}
	return errors.New("invalid task ID")
}

func stopServer(id int) error {
	if v, ok := RunList.Load(id); ok {
		if svr, ok := v.(proxy.Service); ok {
			if err := svr.Close(); err != nil {
				logs.Error("stop server id %d error", id, err)
				return err
			}
		} else {
			logs.Warn("stop server id %d error", id)
		}
		RunList.Delete(id)
		if t, err := file.GetDb().GetTask(id); err == nil {
			t.Lock()
			t.Status = false
			t.RunError = ""
			port, remark, taskID := t.Port, t.Remark, t.Id
			clientID := 0
			if t.Client != nil {
				clientID = t.Client.Id
			}
			t.Unlock()
			logs.Info("close port %d,remark %s,client id %d,task id %d", port, remark, clientID, taskID)
			file.GetDb().UpdateTask(t)
			refreshClientHealthConfig(clientID)
		}
		return nil
	}
	return errors.New("task is not running")
}

// add task
// ensureFileTaskTarget backfills the file channel URI for records written
// before 1.1.58 (or by an NPC that never reported its channel). The target is
// derived from the owning client's VKEY plus the published directory, so it can
// be rebuilt deterministically at any time.
func ensureFileTaskTarget(t *file.Tunnel, client *file.Client) {
	if t == nil || client == nil {
		return
	}
	t.RLock()
	current := ""
	if t.Target != nil {
		current = t.Target.TargetStr
	}
	localPath, stripPre, runtime := t.LocalPath, t.StripPre, t.NoStore
	t.RUnlock()
	// Runtime records are created by the NPC that already knows its channel
	// key; they are never persisted and must not be rewritten here.
	if runtime {
		return
	}
	if _, valid := file.ParseFileAccessTarget(current); valid {
		return
	}
	client.RLock()
	vkey := client.VerifyKey
	client.RUnlock()
	key := file.FileAccessKey(vkey, localPath, stripPre)
	if key == "" {
		return
	}
	target := &file.Target{TargetStr: file.FileAccessTargetPrefix + key}
	t.Lock()
	t.Target = target
	t.Unlock()
	if err := file.GetDb().UpdateTask(t); err != nil {
		logs.Warn("[文件访问] 回填通道键失败：隧道 %d：%v", t.Id, err)
	}
}

func AddTask(t *file.Tunnel) error {
	if t == nil {
		return errors.New("task is nil")
	}
	if err := validateTaskID(t.Id); err != nil {
		return err
	}
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	return addTask(t)
}

func addTask(t *file.Tunnel) error {
	if t == nil {
		return errors.New("task is nil")
	}
	// A create request can persist a task and then be delayed before AddTask.
	// Revalidate the authoritative records while holding the lifecycle lock so
	// a concurrent cascade delete cannot leave a listener for an orphaned task.
	if t.Id > 0 {
		current, exists := file.GetDb().JsonDb.Tasks.Load(t.Id)
		if !exists || current != t {
			return errors.New("隧道记录已被删除或替换")
		}
		t.RLock()
		client := t.Client
		t.RUnlock()
		if client != nil {
			currentClient, exists := file.GetDb().JsonDb.Clients.Load(client.Id)
			if !exists || currentClient != client {
				return errors.New("隧道所属客户端已被删除或替换")
			}
		}
	}
	if _, running := RunList.Load(t.Id); running {
		return errors.New("task is already running")
	}
	t.RLock()
	taskID, port, mode, remark, client := t.Id, t.Port, t.Mode, t.Remark, t.Client
	t.RUnlock()
	if mode == "secret" || mode == "p2p" {
		logs.Info("secret task %s start ", remark)
		RunList.Store(taskID, nil)
		return nil
	}
	if mode == "file" {
		// Records created before 1.1.58 may still carry an empty target. Bind
		// the channel key here so an upgraded instance starts serving instead
		// of reporting every backend as offline until the rule is re-saved.
		ensureFileTaskTarget(t, client)
	}
	if !tool.ServerPortAllowed(port, mode) {
		return errors.New("The port cannot be opened because it may has been occupied or is no longer allowed.")
	}
	listener, ok := NewMode(Bridge, t).(proxy.ListeningService)
	if !ok {
		return errors.New("the mode is not correct")
	}
	if err := listener.StartListening(); err != nil {
		return fmt.Errorf("启动隧道监听失败: %w", err)
	}
	t.Lock()
	t.RunError = ""
	t.Unlock()
	RunList.Store(taskID, listener)
	logs.Info("tunnel task %s start mode：%s port %d", remark, mode, port)
	clientID, _ := clientSnapshot(client)
	refreshClientHealthConfig(clientID)
	return nil
}

// EditTask keeps the enabled state while applying a Web/API configuration edit.
// saved distinguishes a rejected edit from a committed edit whose listener
// could not be reloaded. Do not kick existing TCP sessions when changing owner.
func EditTask(current, replacement *file.Tunnel, previousClient *file.Client, bypassUserQuota bool) (saved bool, err error) {
	if current == nil || replacement == nil || current == replacement || current.Id != replacement.Id {
		return false, errors.New("无效的隧道编辑")
	}
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	db := file.GetDb()
	stored, err := db.GetTask(current.Id)
	if err != nil || stored != current {
		return false, errors.New("隧道已被删除或替换，请刷新后重试")
	}
	current.RLock()
	oldClient, enabled, runError := current.Client, current.Status, current.RunError
	sameListener := current.Mode == replacement.Mode && current.Port == replacement.Port && current.ServerIp == replacement.ServerIp
	current.RUnlock()
	if oldClient != previousClient {
		return false, errors.New("隧道所属客户端已变更，请刷新后重试")
	}
	if !sameListener && !tool.ServerPortAllowed(replacement.Port, replacement.Mode) {
		return false, errors.New("The port cannot be opened because it may has been occupied or is no longer allowed.")
	}
	replacement.Status, replacement.RunError = enabled, runError
	if err := db.UpdateTaskWithOwnerChange(replacement, previousClient, bypassUserQuota); err != nil {
		return false, err
	}
	if value, running := RunList.Load(current.Id); running {
		// These handlers read the live task for each new connection; neither
		// its listener nor any already-forwarding TCP stream needs to restart.
		if enabled && sameListener && taskUsesLiveRoute(replacement.Mode) {
			return true, nil
		}
		if listener, ok := value.(proxy.Service); ok {
			if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				return true, recordTaskStartFailure(current, fmt.Errorf("关闭原隧道监听失败: %w", err))
			}
		}
		RunList.Delete(current.Id)
	}
	if enabled {
		if err := addTask(current); err != nil {
			return true, recordTaskStartFailure(current, err)
		}
	}
	return true, nil
}

func taskUsesLiveRoute(mode string) bool {
	switch mode {
	case "tcp", "file", "tcpTrans", "httpProxy", "mixProxy", "secret", "p2p":
		return true
	default:
		// UDP and the legacy SOCKS listener have listener-scoped sessions.
		return false
	}
}

func recordTaskStartFailure(t *file.Tunnel, err error) error {
	t.Lock()
	t.Status = false
	t.RunError = err.Error()
	t.Unlock()
	logs.Error("task id %d start error: %v", t.Id, err)
	if updateErr := file.GetDb().UpdateTask(t); updateErr != nil {
		logs.Warn("persist failed task start state for task %d: %v", t.Id, updateErr)
		return errors.Join(err, fmt.Errorf("无法保存监听失败状态: %w", updateErr))
	}
	return err
}

// start task
func StartTask(id int) error {
	if err := validateTaskID(id); err != nil {
		return err
	}
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	if t, err := file.GetDb().GetTask(id); err != nil {
		return err
	} else {
		if _, running := RunList.Load(id); running {
			return errors.New("task is already running")
		}
		// Preserve the desired state before binding. If binding fails, mark
		// the task stopped and return the actual listener error to the caller.
		t.Lock()
		previousStatus, previousError := t.Status, t.RunError
		t.Status = true
		t.RunError = ""
		t.Unlock()
		if err := file.GetDb().UpdateTask(t); err != nil {
			t.Lock()
			t.Status, t.RunError = previousStatus, previousError
			t.Unlock()
			return err
		}
		if err := addTask(t); err != nil {
			return recordTaskStartFailure(t, err)
		}
	}
	return nil
}

// delete task
func DelTask(id int) error {
	if err := validateTaskID(id); err != nil {
		return err
	}
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	clientID := 0
	task, err := file.GetDb().GetTask(id)
	if err != nil {
		return err
	}
	if task != nil {
		task.RLock()
		if task.Client != nil {
			clientID = task.Client.Id
		}
		task.RUnlock()
	}
	err = file.GetDb().DelTaskWithHook(id, func(deleted *file.Tunnel) error {
		value, running := RunList.Load(id)
		if !running {
			return nil
		}
		if service, ok := value.(proxy.Service); ok && service != nil {
			if err := service.Close(); err != nil {
				return err
			}
		}
		RunList.Delete(id)
		return nil
	})
	if err == nil {
		refreshClientHealthConfig(clientID)
	}
	return err
}

// get task list by page num
func GetTunnel(start, length int, typeVal string, clientId int, search string, sortField string, order string) ([]*file.Tunnel, int) {
	return GetTunnelByOwnerFilter(start, length, typeVal, clientId, search, sortField, order, nil, nil)
}

func GetTunnelByAllowedClients(start, length int, typeVal string, clientId int, search string, sortField string, order string, allowedClientIds map[int]struct{}) ([]*file.Tunnel, int) {
	return GetTunnelByOwnerFilter(start, length, typeVal, clientId, search, sortField, order, nil, allowedClientIds)
}

// tunnelTypeMatches keeps the Web proxy list unified without changing the
// persisted mode names used by older clients and API consumers. New mixed
// proxy pages include legacy HTTP and SOCKS5 listeners as well as mixProxy.
func tunnelTypeMatches(mode, requested string) bool {
	if requested == "" {
		return true
	}
	if requested == "mixProxy" {
		return mode == "mixProxy" || mode == "httpProxy" || mode == "socks5"
	}
	return mode == requested
}

// GetTunnelByOwnerFilter applies dashboard ownership before sorting, search,
// counting, and pagination. A zero-valued owner filter intentionally matches
// tunnels attached to unassigned clients.
func GetTunnelByOwnerFilter(start, length int, typeVal string, clientId int, search string, sortField string, order string, owner *file.OwnerFilter, allowedClientIds map[int]struct{}) ([]*file.Tunnel, int) {
	all_list := make([]*file.Tunnel, 0) //store all Tunnel
	list := make([]*file.Tunnel, 0)
	var cnt int
	searchInt, searchIntErr := strconv.Atoi(strings.TrimSpace(search))
	keys := file.GetMapKeys(&file.GetDb().JsonDb.Tasks, false, "", "")

	//get all Tunnel and sort
	for _, key := range keys {
		if value, ok := file.GetDb().JsonDb.Tasks.Load(key); ok {
			v, valid := value.(*file.Tunnel)
			if !valid || v == nil {
				continue
			}
			client := tunnelClient(v)
			if client == nil {
				continue
			}
			clientID, _ := clientSnapshot(client)
			if !isClientAllowed(clientID, allowedClientIds) {
				continue
			}
			if !tunnelOwnerMatches(client, owner) {
				continue
			}
			v.RLock()
			mode := v.Mode
			v.RUnlock()
			if !tunnelTypeMatches(mode, typeVal) || (clientId != 0 && clientID != clientId) || (typeVal == "" && clientId != 0 && clientId != clientID) {
				continue
			}
			all_list = append(all_list, v)
		}
	}
	// Keep sorting in one place so the Web table, including the live upload /
	// download rate fields, uses one consistent snapshot per row.
	file.SortTunnels(all_list, sortField, order)

	//search
	for _, key := range all_list {
		if value, ok := file.GetDb().JsonDb.Tasks.Load(key.Id); ok {
			v, valid := value.(*file.Tunnel)
			if !valid || v == nil {
				continue
			}
			client := tunnelClient(v)
			if client == nil {
				continue
			}
			clientID, _ := clientSnapshot(client)
			if !isClientAllowed(clientID, allowedClientIds) {
				continue
			}
			if !tunnelOwnerMatches(client, owner) {
				continue
			}
			v.RLock()
			mode, password, remark := v.Mode, v.Password, v.Remark
			v.RUnlock()
			if !tunnelTypeMatches(mode, typeVal) || (clientId != 0 && clientID != clientId) || (typeVal == "" && clientId != 0 && clientId != clientID) {
				continue
			}
			v.RLock()
			taskID, port := v.Id, v.Port
			v.RUnlock()
			numericMatch := search != "" && searchIntErr == nil && (taskID == searchInt || port == searchInt)
			if search != "" && !(numericMatch || strings.Contains(password, search) || strings.Contains(remark, search) || strings.Contains(tunnelTargetString(v), search)) {
				continue
			}
			cnt++
			connected := bridgeClientConnected(clientID)
			client.Lock()
			client.IsConnect = connected
			client.Unlock()
			if start--; start < 0 {
				if length--; length >= 0 {
					_, running := RunList.Load(taskID)
					v.Lock()
					v.RunStatus = running
					v.Unlock()
					list = append(list, v)
				}
			}
		}
	}
	return list, cnt
}

func tunnelOwnerMatches(client *file.Client, owner *file.OwnerFilter) bool {
	if owner == nil || owner.UserID == nil {
		return true
	}
	if client == nil {
		return false
	}
	userID := file.GetDb().GetClientOwnerID(client)
	return userID == *owner.UserID
}

// get client list
func GetClientList(start, length int, search, sort, order string, clientId int) (list []*file.Client, cnt int) {
	list, cnt = GetClientListByOwnerFilter(start, length, search, sort, order, clientId, nil, nil)
	return
}

// GetClientListByOwnerFilter keeps the server-side client status refresh used
// by the historical list endpoint while adding optional admin ownership
// filtering.
func GetClientListByOwnerFilter(start, length int, search, sort, order string, clientId int, owner *file.OwnerFilter, allowedClientIds map[int]struct{}) (list []*file.Client, cnt int) {
	list, cnt = file.GetDb().GetClientListFiltered(start, length, search, sort, order, clientId, owner, allowedClientIds)
	dealClientData()
	return
}

// GetClientListForAllowedIds applies ownership filtering before pagination.
// This keeps ordinary-user page counts and offsets independent of other users'
// clients while preserving the same sorting and search behavior as the admin
// list.
func GetClientListForAllowedIds(start, length int, search, sort, order string, clientId int, allowedClientIds map[int]struct{}) (list []*file.Client, cnt int) {
	return GetClientListByOwnerAndAllowedIds(start, length, search, sort, order, clientId, nil, allowedClientIds)
}

func GetClientListByOwnerAndAllowedIds(start, length int, search, sort, order string, clientId int, owner *file.OwnerFilter, allowedClientIds map[int]struct{}) (list []*file.Client, cnt int) {
	return GetClientListByOwnerFilter(start, length, search, sort, order, clientId, owner, allowedClientIds)
}

func FilterClientsByUserId(clients []*file.Client, userId int) []*file.Client {
	list := make([]*file.Client, 0, len(clients))
	for _, client := range clients {
		if client == nil {
			continue
		}
		client.RLock()
		belongsToUser := client.UserId == userId
		client.RUnlock()
		if belongsToUser {
			list = append(list, client)
		}
	}
	return list
}

func FilterClientsByAllowedIds(clients []*file.Client, allowedClientIds map[int]struct{}) []*file.Client {
	list := make([]*file.Client, 0, len(clients))
	for _, client := range clients {
		if client == nil {
			continue
		}
		clientID, _ := clientSnapshot(client)
		if isClientAllowed(clientID, allowedClientIds) {
			list = append(list, client)
		}
	}
	return list
}

func FilterTunnelsByAllowedClients(tunnels []*file.Tunnel, allowedClientIds map[int]struct{}) []*file.Tunnel {
	list := make([]*file.Tunnel, 0, len(tunnels))
	for _, tunnel := range tunnels {
		client := tunnelClient(tunnel)
		if client == nil {
			continue
		}
		clientID, _ := clientSnapshot(client)
		if isClientAllowed(clientID, allowedClientIds) {
			list = append(list, tunnel)
		}
	}
	return list
}

func isClientAllowed(clientId int, allowedClientIds map[int]struct{}) bool {
	if allowedClientIds == nil {
		return true
	}
	_, ok := allowedClientIds[clientId]
	return ok
}

func tunnelClient(tunnel *file.Tunnel) *file.Client {
	if tunnel == nil {
		return nil
	}
	tunnel.RLock()
	client := tunnel.Client
	tunnel.RUnlock()
	return client
}

func clientSnapshot(client *file.Client) (id int, verifyKey string) {
	if client == nil {
		return 0, ""
	}
	client.RLock()
	id, verifyKey = client.Id, client.VerifyKey
	client.RUnlock()
	return
}

func tunnelClientID(tunnel *file.Tunnel) int {
	return func() int {
		id, _ := clientSnapshot(tunnelClient(tunnel))
		return id
	}()
}

func tunnelClientVerifyKey(tunnel *file.Tunnel) string {
	_, verifyKey := clientSnapshot(tunnelClient(tunnel))
	return verifyKey
}

func tunnelTargetString(tunnel *file.Tunnel) string {
	if tunnel == nil {
		return ""
	}
	tunnel.RLock()
	target := tunnel.Target
	tunnel.RUnlock()
	if target == nil {
		return ""
	}
	target.RLock()
	targetString := target.TargetStr
	target.RUnlock()
	return targetString
}

func bridgeClientConnected(clientID int) bool {
	if Bridge == nil {
		return false
	}
	return Bridge.IsClientConnected(clientID)
}

// RequestClientUpdate sends a self-update signal through the live control
// channel. It does not wait for the download or restart to finish.
func RequestClientUpdate(clientID int) error {
	if Bridge == nil {
		return errors.New("服务端控制通道未初始化")
	}
	return Bridge.RequestClientUpdate(clientID)
}

func dealClientData() {

	file.GetDb().JsonDb.Clients.Range(func(key, value interface{}) bool {
		v, ok := value.(*file.Client)
		if !ok || v == nil {
			return true
		}
		connected := false
		version := ""
		clientID, _ := clientSnapshot(v)
		if Bridge != nil {
			connected = Bridge.IsClientConnected(clientID)
			if connected {
				version = Bridge.SelectedClientVersion(clientID)
			}
		}
		v.RLock()
		userID := v.UserId
		v.RUnlock()
		userName := ""
		if userID != 0 {
			if user, err := file.GetDb().GetUser(userID); err == nil {
				user.RLock()
				userName = user.UserName
				user.RUnlock()
			}
		}
		v.Lock()
		v.IsConnect = connected
		if connected {
			v.LastOnlineTime = time.Now().Format("2006-01-02 15:04:05")
			v.Version = version
		}
		v.UserName = userName
		if v.Rate == nil {
			v.Rate = rate.NewRate(0)
		}
		v.Unlock()
		return true
	})
	return
}

// delete all host and tasks by client id
func DelTunnelAndHostByClientId(clientId int, justDelNoStore bool) {
	if err := StopTunnelAndHostByClientId(clientId, justDelNoStore); err != nil {
		logs.Error("stop resources for client %d: %v", clientId, err)
	}
	var ids []int
	file.GetDb().JsonDb.Tasks.Range(func(key, value interface{}) bool {
		v, ok := value.(*file.Tunnel)
		if !ok || v == nil {
			return true
		}
		v.RLock()
		noStore, id, client := v.NoStore, v.Id, v.Client
		v.RUnlock()
		if justDelNoStore && !noStore {
			return true
		}
		if client != nil {
			currentClientID, _ := clientSnapshot(client)
			if currentClientID == clientId {
				ids = append(ids, id)
			}
		}
		return true
	})
	for _, id := range ids {
		DelTask(id)
	}
	ids = ids[:0]
	file.GetDb().JsonDb.Hosts.Range(func(key, value interface{}) bool {
		v, ok := value.(*file.Host)
		if !ok || v == nil {
			return true
		}
		v.RLock()
		noStore, id, client := v.NoStore, v.Id, v.Client
		v.RUnlock()
		if justDelNoStore && !noStore {
			return true
		}
		if client != nil {
			currentClientID, _ := clientSnapshot(client)
			if currentClientID == clientId {
				ids = append(ids, id)
			}
		}
		return true
	})
	for _, id := range ids {
		file.GetDb().DelHost(id)
	}
}

// StopTunnelAndHostByClientId closes runtime listeners owned by a client
// without mutating persistent definitions. Explicit cascade deletes instead
// use FinalizeCommittedClientDeletion so a failed transaction leaves listeners
// running.
func StopTunnelAndHostByClientId(clientID int, justDelNoStore bool) error {
	ids := make([]int, 0)
	file.GetDb().JsonDb.Tasks.Range(func(key, value interface{}) bool {
		task, ok := value.(*file.Tunnel)
		if !ok || task == nil {
			return true
		}
		task.RLock()
		noStore, taskID, client := task.NoStore, task.Id, task.Client
		task.RUnlock()
		if justDelNoStore && !noStore {
			return true
		}
		if client == nil {
			return true
		}
		client.RLock()
		ownerID := client.Id
		client.RUnlock()
		if ownerID == clientID {
			ids = append(ids, taskID)
		}
		return true
	})

	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	var closeErrors []error
	for _, id := range ids {
		value, running := RunList.Load(id)
		if !running {
			continue
		}
		if service, ok := value.(proxy.Service); ok && service != nil {
			if err := service.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("关闭隧道 %d: %w", id, err))
				continue
			}
		}
		RunList.Delete(id)
	}
	return errors.Join(closeErrors...)
}

// FinalizeCommittedClientDeletion closes listeners after the client deletion
// transaction has committed. It operates on the captured records because they
// are intentionally absent from the in-memory maps by this point.
func FinalizeCommittedClientDeletion(clientID int, tasks []*file.Tunnel) error {
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	var cleanupErrors []error
	for _, task := range tasks {
		if task == nil {
			continue
		}
		task.RLock()
		taskID := task.Id
		task.RUnlock()
		value, running := RunList.Load(taskID)
		if !running {
			continue
		}
		if service, ok := value.(proxy.Service); ok && service != nil {
			if err := service.Close(); err != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("关闭隧道 %d: %w", taskID, err))
			}
		}
		RunList.Delete(taskID)
	}
	KickClientConnect(clientID)
	return errors.Join(cleanupErrors...)
}

// close the client
func DelClientConnect(clientId int) {
	if Bridge != nil {
		Bridge.DelClient(clientId)
	}
}

// KickClientConnect asks the connected NPC to stop permanently before its
// sessions are closed. It is used only when the registration itself is
// deleted; disable, expiry and user revocation keep the plain disconnect so
// the NPC can reconnect after the state changes again.
func KickClientConnect(clientId int) {
	if Bridge != nil {
		Bridge.KickClient(clientId)
	}
}

// DisconnectClientInstance closes only one NPC process session.
func DisconnectClientInstance(clientID int, instanceID string) error {
	if Bridge == nil {
		return fmt.Errorf("Bridge 尚未初始化")
	}
	return Bridge.DisconnectClientInstance(clientID, instanceID)
}

// PauseUserClients disconnects every client owned by a disabled/expired user.
// Tunnel and host definitions are deliberately retained so renewing or
// re-enabling the account can restore service without rebuilding resources.
func PauseUserClients(userID int) {
	revokeUserClientsWith(userID, &file.GetDb().JsonDb.Clients, DelClientConnect, nil)
}

// RevokeUserClients disconnects every client owned by a deleted user and
// removes its tunnel and host definitions. This keeps the historical explicit
// delete semantics: resources must not become orphaned after the owner row is
// gone. Disable and expiry paths use PauseUserClients instead.
func RevokeUserClients(userID int) {
	revokeUserClientsWith(userID, &file.GetDb().JsonDb.Clients, DelClientConnect, DelTunnelAndHostByClientId)
}

// revokeUserClientsWith disconnects and optionally removes proxy resources
// using injectable callbacks. Keeping this helper pure makes both pause and
// delete behavior observable without opening real listeners in tests.
func revokeUserClientsWith(userID int, clients *sync.Map, disconnect func(int), removeResources func(int, bool)) {
	if userID <= 0 || clients == nil {
		return
	}
	clientIDs := make([]int, 0)
	clients.Range(func(_, value interface{}) bool {
		client, ok := value.(*file.Client)
		if !ok || client == nil {
			return true
		}
		client.RLock()
		belongs, clientID := client.UserId == userID, client.Id
		client.RUnlock()
		if belongs {
			clientIDs = append(clientIDs, clientID)
		}
		return true
	})
	for _, clientID := range clientIDs {
		if disconnect != nil {
			disconnect(clientID)
		}
		if removeResources != nil {
			removeResources(clientID, false)
		}
	}
}

func GetDashboardData() map[string]interface{} {
	return getDashboardData(nil, true)
}

// GetDashboardDataForClients returns a dashboard snapshot scoped to the
// supplied client IDs. A non-nil allowlist is a hard data boundary: clients,
// tunnels, hosts, flow totals, rates, quotas and status rows are all derived
// from that set. Pass nil only for an administrator's global overview.
func GetDashboardDataForClients(allowedClientIds map[int]struct{}) map[string]interface{} {
	return getDashboardData(allowedClientIds, allowedClientIds == nil)
}

// dashboardBridgeEndpoints returns the public Bridge entry points shown on the
// dashboard. Ordinary users only receive endpoints explicitly exposed for
// client commands; administrators also see listening endpoints hidden from
// command generation so they can diagnose display overrides.
func dashboardBridgeEndpoints(commandsOnly bool) []bridgeendpoint.Endpoint {
	serverURL := ""
	if global := file.GetDb().GetGlobal(); global != nil {
		global.RLock()
		serverURL = global.ServerUrl
		global.RUnlock()
	}
	endpoints := GetBridgeEndpoints(beego.AppConfig.String("web_host"), serverURL)
	if commandsOnly {
		return bridgeendpoint.Available(endpoints)
	}
	return endpoints
}

func getDashboardData(allowedClientIds map[int]struct{}, isAdmin bool) map[string]interface{} {
	data := make(map[string]interface{})
	data["dashboardIsAdmin"] = isAdmin
	data["dashboardScope"] = "user"
	if isAdmin {
		data["dashboardScope"] = "global"
	}
	data["systemInfoDisplay"] = isAdmin && beego.AppConfig.DefaultBool("system_info_display", true)
	data["version"] = version.VERSION
	clientCount := 0
	hostCount := 0
	tunnelCount := 0
	clientOnlineCount := 0
	currentProxyConnections := 0
	var in, out, legacy int64
	clients := make(map[int]*file.Client)
	file.GetDb().JsonDb.Clients.Range(func(key, value interface{}) bool {
		client, ok := value.(*file.Client)
		if !ok || client == nil {
			return true
		}
		client.RLock()
		clientID, noDisplay, connected, flow := client.Id, client.NoDisplay, client.IsConnect, client.Flow
		client.RUnlock()
		if noDisplay || !dashboardClientAllowed(clientID, allowedClientIds) {
			return true
		}
		clients[clientID] = client
		clientCount++
		if connected {
			clientOnlineCount++
		}
		currentProxyConnections += int(atomic.LoadInt32(&client.NowConn))
		if flow != nil {
			clientIn, clientOut, _ := flow.Snapshot()
			in += clientIn
			out += clientOut
			legacy += flow.LegacySnapshot()
		}
		return true
	})
	data["hostCount"] = hostCount
	data["clientCount"] = clientCount
	if isAdmin {
		dealClientData()
	} else {
		refreshDashboardClients(clients)
	}
	// dealClientData refreshes bridge-backed online state. Re-read the selected
	// clients after it runs so the returned snapshot is current and scoped.
	clientOnlineCount = 0
	currentProxyConnections = 0
	in, out, legacy = 0, 0, 0
	for _, client := range clients {
		client.RLock()
		connected, flow := client.IsConnect, client.Flow
		client.RUnlock()
		if connected {
			clientOnlineCount++
		}
		currentProxyConnections += int(atomic.LoadInt32(&client.NowConn))
		if flow != nil {
			clientIn, clientOut, _ := flow.Snapshot()
			in += clientIn
			out += clientOut
			legacy += flow.LegacySnapshot()
		}
	}
	data["clientOnlineCount"] = clientOnlineCount
	data["inletFlowCount"] = int(in)
	data["exportFlowCount"] = int(out)
	data["legacyFlowCount"] = int(legacy)
	var tcp, udp, secret, socks5, p2p, http, mixProxy int
	file.GetDb().JsonDb.Tasks.Range(func(key, value interface{}) bool {
		task, ok := value.(*file.Tunnel)
		if !ok || task == nil {
			return true
		}
		task.RLock()
		client := task.Client
		task.RUnlock()
		if client == nil {
			return true
		}
		if !dashboardClientVisible(client, allowedClientIds) {
			return true
		}
		tunnelCount++
		task.RLock()
		mode := task.Mode
		task.RUnlock()
		switch mode {
		case "tcp":
			tcp += 1
		case "socks5":
			socks5 += 1
		case "httpProxy":
			http += 1
		case "mixProxy":
			mixProxy += 1
		case "udp":
			udp += 1
		case "p2p":
			p2p += 1
		case "secret":
			secret += 1
		}
		return true
	})
	file.GetDb().JsonDb.Hosts.Range(func(key, value interface{}) bool {
		host, ok := value.(*file.Host)
		if !ok || host == nil {
			return true
		}
		host.RLock()
		client := host.Client
		host.RUnlock()
		if client == nil {
			return true
		}
		if dashboardClientVisible(client, allowedClientIds) {
			hostCount++
		}
		return true
	})
	data["hostCount"] = hostCount
	data["tunnelCount"] = tunnelCount

	data["tcpC"] = tcp
	data["udpCount"] = udp
	data["socks5Count"] = socks5
	data["httpProxyCount"] = http
	data["mixProxyCount"] = mixProxy
	data["secretCount"] = secret
	data["p2pCount"] = p2p
	data["tcpCount"] = currentProxyConnections
	data["currentProxyConnections"] = currentProxyConnections
	var proxyInRate, proxyOutRate int64
	for _, client := range clients {
		client.RLock()
		flow := client.Flow
		client.RUnlock()
		if flow != nil {
			inRate, outRate := flow.RateSnapshot()
			proxyInRate += inRate
			proxyOutRate += outRate
		}
	}
	data["proxyInRate"] = proxyInRate
	data["proxyOutRate"] = proxyOutRate
	data["proxyRate"] = map[string]int64{"in": proxyInRate, "out": proxyOutRate}
	updatedAt := time.Now().Format(time.RFC3339)
	data["updatedAt"] = updatedAt
	data["lastUpdated"] = updatedAt
	runtimeRows := dashboardRuntimeStatus(clients, allowedClientIds)
	runtimeSummary := dashboardRuntimeSummary(runtimeRows, proxyInRate, proxyOutRate)
	data["runtimeStatus"] = runtimeSummary
	data["runtimeRows"] = runtimeRows
	data["resourceStatus"] = map[string]int{
		"running": dashboardSummaryInt(runtimeSummary, "tunnelRunning"),
		"stopped": dashboardSummaryInt(runtimeSummary, "tunnelStopped"),
		"waiting": dashboardSummaryInt(runtimeSummary, "tunnelWaiting"),
		"failed":  dashboardSummaryInt(runtimeSummary, "tunnelFailed"),
	}
	data["pendingItems"] = dashboardPendingItems(clients, allowedClientIds)
	data["quotas"] = dashboardQuotaRows(clients)
	data["runningTunnels"] = runtimeSummary["tunnelRunning"]
	data["stoppedTunnels"] = runtimeSummary["tunnelStopped"]
	if !isAdmin {
		// Host-machine CPU, memory, socket and NIC samples, as well as listener
		// configuration, are administrator-only. Resource counters above are
		// already derived from the allowlist and remain safe for this scope.
		// Public Bridge endpoints are needed to create or update an NPC and do
		// not expose host or management-listener details.
		data["bridgeEndpoints"] = dashboardBridgeEndpoints(true)
		return data
	}
	data["bridgeType"] = beego.AppConfig.String("bridge_type")
	data["bridgeTCPPort"] = beego.AppConfig.String("bridge_port")
	data["bridgeKCPPort"] = beego.AppConfig.String("bridge_kcp_port")
	data["bridgeTLSPort"] = beego.AppConfig.String("tls_bridge_port")
	data["bridgeWSPort"] = beego.AppConfig.String("bridge_ws_port")
	data["bridgeWSSPort"] = beego.AppConfig.String("bridge_wss_port")
	data["bridgeQUICPort"] = beego.AppConfig.String("bridge_quic_port")
	data["bridgeWSPath"] = beego.AppConfig.String("bridge_path")
	data["bridgeEndpoints"] = dashboardBridgeEndpoints(false)
	data["httpProxyPort"] = beego.AppConfig.String("http_proxy_port")
	data["httpsProxyPort"] = beego.AppConfig.String("https_proxy_port")
	data["ipLimit"] = beego.AppConfig.String("ip_limit")
	data["registeredIps"] = ipreg.Count()
	data["flowStoreInterval"] = beego.AppConfig.String("flow_store_interval")
	p2pIp := strings.TrimSpace(beego.AppConfig.String("p2p_ip"))
	data["p2pIp"] = strings.Trim(p2pIp, "[]")
	data["serverIp"] = common.GetServerIp(p2pIp)
	data["serverIpv4"] = common.GetOutboundIPv4().String()
	data["serverIpv6"] = common.GetOutboundIPv6().String()
	data["p2pPort"] = beego.AppConfig.String("p2p_port")
	data["p2pAddr"] = common.BuildAddress(common.GetServerIp(p2pIp), beego.AppConfig.String("p2p_port"))
	data["logLevel"] = beego.AppConfig.String("log_level")
	data["minVersion"] = version.SecureHandshakeMinVersion
	for key, value := range tool.GetSystemStatus() {
		data[key] = value
	}
	for index, status := range tool.GetServerStatusSamples(10) {
		data["sys"+strconv.Itoa(index+1)] = status
	}
	return data
}

func dashboardSummaryInt(summary map[string]interface{}, key string) int {
	value, ok := summary[key]
	if !ok {
		return 0
	}
	count, ok := value.(int)
	if !ok {
		return 0
	}
	return count
}

func dashboardClientAllowed(clientID int, allowedClientIds map[int]struct{}) bool {
	if allowedClientIds == nil {
		return true
	}
	_, ok := allowedClientIds[clientID]
	return ok
}

func dashboardClientVisible(client *file.Client, allowedClientIds map[int]struct{}) bool {
	if client == nil {
		return false
	}
	client.RLock()
	clientID, noDisplay := client.Id, client.NoDisplay
	client.RUnlock()
	return !noDisplay && dashboardClientAllowed(clientID, allowedClientIds)
}

// refreshDashboardClients updates only the clients present in the current
// scope. Administrators use dealClientData, which also refreshes display-only
// metadata; user snapshots avoid touching clients outside their allowlist.
func refreshDashboardClients(clients map[int]*file.Client) {
	for clientID, client := range clients {
		if client == nil {
			continue
		}
		connected := bridgeClientConnected(clientID)
		client.Lock()
		client.IsConnect = connected
		if connected {
			client.LastOnlineTime = time.Now().Format("2006-01-02 15:04:05")
		}
		client.Unlock()
	}
}

type dashboardRuntimeRow struct {
	Kind      string `json:"kind"`
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	ClientID  int    `json:"clientId"`
	RunError  string `json:"runError,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

func dashboardRuntimeStatus(clients map[int]*file.Client, allowedClientIds map[int]struct{}) []dashboardRuntimeRow {
	rows := make([]dashboardRuntimeRow, 0)
	for clientID, client := range clients {
		client.RLock()
		status, connected, remark, expireTime := client.Status, client.IsConnect, client.Remark, client.ExpireTime
		client.RUnlock()
		state := "离线"
		if !status {
			state = "已停用"
		} else if clientNearExpiry(expireTime, time.Now()) {
			state = "即将到期"
		} else if connected {
			state = "在线"
		}
		rows = append(rows, dashboardRuntimeRow{Kind: "client", ID: clientID, Name: remark, Status: state, ClientID: clientID})
	}
	file.GetDb().JsonDb.Tasks.Range(func(key, value interface{}) bool {
		task, ok := value.(*file.Tunnel)
		if !ok || task == nil {
			return true
		}
		task.RLock()
		id, remark, status, runError, client := task.Id, task.Remark, task.Status, task.RunError, task.Client
		task.RUnlock()
		if client == nil {
			return true
		}
		client.RLock()
		clientID, connected, clientEnabled := client.Id, client.IsConnect, client.Status
		client.RUnlock()
		if !dashboardClientVisible(client, allowedClientIds) {
			return true
		}
		_, running := RunList.Load(id)
		state := "已停止"
		if !clientEnabled {
			state = "已停止"
		} else if status && !running && runError != "" {
			state = "启动失败"
		} else if status && !connected {
			state = "等待客户端连接"
		} else if status && running {
			state = "运行中"
		}
		rows = append(rows, dashboardRuntimeRow{Kind: "tunnel", ID: id, Name: remark, Status: state, ClientID: clientID, RunError: runError})
		return true
	})
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

func dashboardRuntimeSummary(rows []dashboardRuntimeRow, proxyInRate, proxyOutRate int64) map[string]interface{} {
	summary := map[string]interface{}{
		"clientOnline":   0,
		"clientOffline":  0,
		"clientDisabled": 0,
		"clientExpiring": 0,
		"tunnelRunning":  0,
		"tunnelStopped":  0,
		"tunnelWaiting":  0,
		"tunnelFailed":   0,
		"proxyInRate":    proxyInRate,
		"proxyOutRate":   proxyOutRate,
	}
	for _, row := range rows {
		var key string
		switch row.Kind {
		case "client":
			switch row.Status {
			case "在线":
				key = "clientOnline"
			case "已停用":
				key = "clientDisabled"
			case "即将到期":
				key = "clientExpiring"
			default:
				key = "clientOffline"
			}
		case "tunnel":
			switch row.Status {
			case "运行中":
				key = "tunnelRunning"
			case "等待客户端连接":
				key = "tunnelWaiting"
			case "启动失败":
				key = "tunnelFailed"
			default:
				key = "tunnelStopped"
			}
		}
		if key != "" {
			summary[key] = summary[key].(int) + 1
		}
	}
	return summary
}

type dashboardQuotaRow struct {
	ClientID        int    `json:"clientId"`
	ClientName      string `json:"clientName"`
	TunnelUsed      int    `json:"tunnelUsed"`
	TunnelLimit     int    `json:"tunnelLimit"`
	ConnectionUsed  int32  `json:"connectionUsed"`
	ConnectionLimit int    `json:"connectionLimit"`
	FlowUsedBytes   int64  `json:"flowUsedBytes"`
	FlowLimitBytes  int64  `json:"flowLimitBytes"`
}

func dashboardQuotaRows(clients map[int]*file.Client) []dashboardQuotaRow {
	rows := make([]dashboardQuotaRow, 0, len(clients))
	for clientID, client := range clients {
		if client == nil {
			continue
		}
		client.RLock()
		name, maxTunnel, maxConn, nowConn, flow := client.Remark, client.MaxTunnelNum, client.MaxConn, atomic.LoadInt32(&client.NowConn), client.Flow
		client.RUnlock()
		var flowUsed, flowLimit int64
		if flow != nil {
			_, _, limit := flow.Snapshot()
			flowUsed = flow.Total()
			if limit > 0 {
				flowLimit = limit << 20
			}
		}
		rows = append(rows, dashboardQuotaRow{
			ClientID:        clientID,
			ClientName:      name,
			TunnelUsed:      client.GetTunnelNum(),
			TunnelLimit:     maxTunnel,
			ConnectionUsed:  nowConn,
			ConnectionLimit: maxConn,
			FlowUsedBytes:   flowUsed,
			FlowLimitBytes:  flowLimit,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ClientID < rows[j].ClientID })
	return rows
}

func dashboardPendingItems(clients map[int]*file.Client, allowedClientIds map[int]struct{}) []string {
	pending := make([]string, 0)
	now := time.Now()
	for _, client := range clients {
		client.RLock()
		maxConn, nowConn, maxTunnel, status, flow, expireTime := client.MaxConn, atomic.LoadInt32(&client.NowConn), client.MaxTunnelNum, client.Status, client.Flow, client.ExpireTime
		client.RUnlock()
		if !status {
			continue
		}
		if maxConn > 0 && dashboardNearLimit(int(nowConn), maxConn) {
			pending = append(pending, "客户端连接数接近上限")
		}
		if maxTunnel > 0 {
			owned := client.GetTunnelNum()
			if dashboardNearLimit(owned, maxTunnel) {
				pending = append(pending, "隧道数量接近上限")
			}
		}
		if flow != nil {
			_, _, limit := flow.Snapshot()
			if limit > 0 {
				if dashboardNearLimitBytes(flow.Total(), limit<<20) {
					pending = append(pending, "流量配额接近上限")
				}
			}
		}
		if clientNearExpiry(expireTime, now) {
			pending = append(pending, "客户端即将到期")
		}
	}
	if dashboardHasUnhealthyResource(allowedClientIds) {
		pending = append(pending, "后端健康检查异常")
	}
	return uniqueDashboardStrings(pending)
}

func dashboardNearLimit(current, limit int) bool {
	if current < 0 || limit <= 0 {
		return false
	}
	threshold := (limit*80 + 99) / 100
	if threshold < 1 {
		threshold = 1
	}
	return current >= threshold
}

func dashboardNearLimitBytes(current, limit int64) bool {
	if current < 0 || limit <= 0 {
		return false
	}
	threshold := (limit*80 + 99) / 100
	if threshold < 1 {
		threshold = 1
	}
	return current >= threshold
}

func dashboardHasUnhealthyResource(allowedClientIds map[int]struct{}) bool {
	unhealthy := false
	file.GetDb().JsonDb.Tasks.Range(func(_, value interface{}) bool {
		task, ok := value.(*file.Tunnel)
		if !ok || task == nil {
			return true
		}
		task.RLock()
		client := task.Client
		task.RUnlock()
		if !dashboardClientVisible(client, allowedClientIds) {
			return true
		}
		// Health state has its own lock because the client health reporter updates
		// it independently of the tunnel's metadata lock.
		task.Health.HealthRLock()
		unhealthy = dashboardHealthFailed(task.Health.HealthMap, task.Health.HealthRemoveArr, task.Health.HealthMaxFail)
		task.Health.HealthRUnlock()
		return !unhealthy
	})
	if unhealthy {
		return true
	}
	file.GetDb().JsonDb.Hosts.Range(func(_, value interface{}) bool {
		host, ok := value.(*file.Host)
		if !ok || host == nil {
			return true
		}
		host.RLock()
		client := host.Client
		host.RUnlock()
		if !dashboardClientVisible(client, allowedClientIds) {
			return true
		}
		host.Health.HealthRLock()
		unhealthy = dashboardHealthFailed(host.Health.HealthMap, host.Health.HealthRemoveArr, host.Health.HealthMaxFail)
		host.Health.HealthRUnlock()
		return !unhealthy
	})
	return unhealthy
}

func dashboardHealthFailed(failures map[string]int, removed []string, maxFail int) bool {
	if len(removed) > 0 {
		return true
	}
	if maxFail <= 0 {
		return false
	}
	for _, count := range failures {
		if count >= maxFail {
			return true
		}
	}
	return false
}

func uniqueDashboardStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func clientNearExpiry(expire string, now time.Time) bool {
	expire = strings.TrimSpace(expire)
	if expire == "" {
		return false
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		parsed, err := time.ParseInLocation(layout, expire, time.Local)
		if err == nil {
			return parsed.After(now) && parsed.Sub(now) <= 7*24*time.Hour
		}
	}
	return false
}

// flowStoreLoop flushes JSON stores on the configured interval. The loop is
// restartable so a hot-reloaded flow_store_interval takes effect without a
// process restart.
func flowStoreLoop(interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := file.GetDb().JsonDb.Flush(); err != nil {
				logs.Error("periodic persistence failed: %v", err)
			}
		case <-stop:
			return
		}
	}
}

// RestartFlowStoreTimer applies a changed flow_store_interval at runtime.
// A zero or empty interval stops the periodic flush; the shutdown path already
// persists the final counters. Invalid text keeps the current flusher alive.
func RestartFlowStoreTimer() {
	minute := 0
	if raw := strings.TrimSpace(beego.AppConfig.String("flow_store_interval")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			// Keep the existing flusher alive when a hand-edited value is
			// invalid. Stopping it would silently disable persistence for the
			// whole process.
			logs.Warn("flow_store_interval is invalid, keeping the current flush interval: %v", err)
			return
		}
		minute = parsed
	}
	flowStoreMu.Lock()
	defer flowStoreMu.Unlock()
	if flowStoreStop != nil {
		close(flowStoreStop)
		flowStoreStop = nil
	}
	if minute <= 0 {
		return
	}
	stop := make(chan struct{})
	flowStoreStop = stop
	go flowStoreLoop(time.Minute*time.Duration(minute), stop)
}

func dealClientExpire() {
	// 启动时立即检查一次，避免重启后到期客户端最多1分钟内才被暂停
	checkClientExpire()
	checkUserExpire()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			checkClientExpire()
			checkUserExpire()
		}
	}
}

func checkClientExpire() {
	now := time.Now()
	changed := false
	file.GetDb().JsonDb.Clients.Range(func(key, value interface{}) bool {
		v, ok := value.(*file.Client)
		if !ok || v == nil {
			return true
		}
		v.RLock()
		status := v.Status
		v.RUnlock()
		if !status {
			return true
		}
		effectiveExpireTime, err := file.GetDb().EffectiveClientExpireTime(v)
		if err != nil || effectiveExpireTime == "" {
			return true
		}
		expiresAt, valid := file.ParseExpiryTime(effectiveExpireTime)
		if !valid || now.Before(expiresAt) {
			return true
		}

		v.Lock()
		if !v.Status {
			v.Unlock()
			return true
		}
		v.Status = false
		clientID, remark := v.Id, v.Remark
		v.Unlock()
		changed = true
		DelClientConnect(clientID)
		// Keep tunnel and host definitions when a client expires. The client
		// is paused and disconnected; renewing it must not require rebuilding
		// its resources. Explicit deletion still calls
		// DelTunnelAndHostByClientId from ClientController.Del.
		logs.Info("client id %d (remark: %s) reached effective expiry %s, auto paused", clientID, remark, effectiveExpireTime)
		return true
	})
	if changed {
		file.GetDb().JsonDb.StoreClientsToJsonFile()
	}
}

func checkUserExpire() {
	now := time.Now()
	changed := false
	file.GetDb().JsonDb.Users.Range(func(key, value interface{}) bool {
		v, ok := value.(*file.User)
		if !ok || v == nil {
			return true
		}
		v.Lock()
		if v.ExpireTime == "" || !v.Status {
			v.Unlock()
			return true
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", v.ExpireTime, time.Local)
		if err != nil || now.Before(t) {
			v.Unlock()
			return true
		}
		v.Status = false
		userID, userName, expireTime := v.Id, v.UserName, v.ExpireTime
		v.Unlock()
		changed = true
		PauseUserClients(userID)
		logs.Info("user id %d (username: %s) expired at %s, auto paused", userID, userName, expireTime)
		return true
	})
	if changed {
		file.GetDb().JsonDb.StoreUsersToJsonFile()
	}
}

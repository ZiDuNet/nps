package client

import (
	"errors"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/astaxie/beego/logs"

	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/config"
	"ehang.io/nps/lib/file"
	"ehang.io/nps/lib/nps_mux"
	"ehang.io/nps/lib/version"
)

const (
	fileShareSourceConfig = "config"
	fileShareSourceRemote = "remote"
)

// fileShareRuntime is one running file-access listener. Both npc.conf tasks
// and server-pushed FILE_TASKS entries end up here, keyed by server port, so
// the two configuration paths stay idempotent instead of opening duplicate
// channels.
type fileShareRuntime struct {
	spec     file.FileTaskSpec
	source   string
	server   *http.Server
	listener net.Listener
	conn     net.Conn
}

var (
	fileShareMu      sync.Mutex
	fileSharesByPort = make(map[int]*fileShareRuntime)
)

// fileShareDialer carries everything needed to open a WORK_FILE channel. It is
// built from either a full npc.conf (config-file mode) or the running
// TRPClient (command-line mode), so both paths can publish directories.
type fileShareDialer struct {
	transport      string
	server         string
	proxyURL       string
	tlsEnable      bool
	tlsOptions     TLSOptions
	disconnectTime int
}

func dialerFromCommonConfig(cfg *config.CommonConfig) (fileShareDialer, bool) {
	if cfg == nil {
		return fileShareDialer{}, false
	}
	return fileShareDialer{
		transport:      cfg.Tp,
		server:         cfg.Server,
		proxyURL:       cfg.ProxyUrl,
		tlsEnable:      cfg.TlsEnable,
		tlsOptions:     TLSOptionsFromConfig(cfg),
		disconnectTime: cfg.DisconnectTime,
	}, true
}

// startFileShare opens the dedicated file channel for one task and serves the
// directory on it. The caller must not hold fileShareMu.
func startFileShare(dialer fileShareDialer, vkey string, spec file.FileTaskSpec, source string, generation <-chan struct{}) error {
	if dialer.server == "" || generation == nil {
		return errors.New("文件访问配置无效")
	}
	if err := spec.Normalize(); err != nil {
		return err
	}
	if spec.Port <= 0 {
		return errors.New("文件访问端口无效")
	}
	if spec.LocalPath == "" {
		return errors.New("文件访问本地目录不能为空")
	}
	lock.RLock()
	active := localStopCh == generation
	lock.RUnlock()
	if !active {
		return errors.New("客户端已停止")
	}

	remoteConn, err := NewConnWithTLS(dialer.transport, vkey, dialer.server, common.WORK_FILE, dialer.proxyURL, dialer.tlsEnable, dialer.tlsOptions)
	if err != nil {
		return err
	}
	if version.SupportsKeyedFiles(version.VERSION) {
		key := file.FileAccessKey(vkey, spec.LocalPath, spec.StripPre)
		if key == "" {
			_ = remoteConn.Close()
			return errors.New("文件访问通道键生成失败")
		}
		if err := remoteConn.WriteLenContent([]byte(key)); err != nil {
			_ = remoteConn.Close()
			return errors.New("文件访问通道键发送失败: " + err.Error())
		}
	}
	srv := &http.Server{Handler: http.StripPrefix(spec.StripPre, newFileBrowser(spec.LocalPath, spec.Auth, spec.StripPre, spec.Permissions()))}
	listener := nps_mux.NewMux(remoteConn.Conn, common.CONN_TCP, dialer.disconnectTime)
	runtime := &fileShareRuntime{spec: spec, source: source, server: srv, listener: listener, conn: remoteConn.Conn}

	fileShareMu.Lock()
	if previous := fileSharesByPort[spec.Port]; previous != nil {
		fileShareMu.Unlock()
		_ = listener.Close()
		_ = remoteConn.Close()
		return errors.New("文件访问端口已被本机另一个任务占用")
	}
	fileSharesByPort[spec.Port] = runtime
	fileShareMu.Unlock()

	logs.Info("[文件访问] 已启动：端口 %d，目录 %s，前缀 %q，来源 %s，认证 %s，权限 %s",
		spec.Port, spec.LocalPath, spec.StripPre, source, authStateText(spec.Auth), permStateText(spec.Permissions()))
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logs.Error("[文件访问] 端口 %d 服务退出：%v", spec.Port, err)
		}
		// A dropped file channel leaves a dead listener in the registry; remove
		// it so the next push or reconnect can start a fresh one.
		removeFileShareIfCurrent(spec.Port, runtime)
	}()
	return nil
}

func authStateText(auth string) string {
	if file.BasicAuthConfigured(auth) {
		return "已启用"
	}
	return "未启用"
}

func permStateText(perm file.FilePermissions) string {
	var parts []string
	if perm.Read {
		parts = append(parts, "查看")
	}
	if perm.Upload {
		parts = append(parts, "上传")
	}
	if perm.Delete {
		parts = append(parts, "删除")
	}
	if perm.Modify {
		parts = append(parts, "重命名")
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, "/")
}

// stopFileShare closes one listener and forgets it. It is safe to call for a
// port that is not running.
func stopFileShare(port int) {
	fileShareMu.Lock()
	runtime := fileSharesByPort[port]
	delete(fileSharesByPort, port)
	fileShareMu.Unlock()
	closeFileShareRuntime(runtime)
}

func removeFileShareIfCurrent(port int, runtime *fileShareRuntime) {
	fileShareMu.Lock()
	if fileSharesByPort[port] == runtime {
		delete(fileSharesByPort, port)
	}
	fileShareMu.Unlock()
}

func closeFileShareRuntime(runtime *fileShareRuntime) {
	if runtime == nil {
		return
	}
	if runtime.server != nil {
		_ = runtime.server.Close()
	}
	if runtime.listener != nil {
		_ = runtime.listener.Close()
	}
	if runtime.conn != nil {
		_ = runtime.conn.Close()
	}
}

// closeAllFileShares stops every published directory. It is called when the
// client session ends so no listener survives a disconnect.
func closeAllFileShares() {
	fileShareMu.Lock()
	runtimes := make([]*fileShareRuntime, 0, len(fileSharesByPort))
	for port, runtime := range fileSharesByPort {
		runtimes = append(runtimes, runtime)
		delete(fileSharesByPort, port)
	}
	fileShareMu.Unlock()
	for _, runtime := range runtimes {
		closeFileShareRuntime(runtime)
	}
}

func fileSharePorts() []int {
	fileShareMu.Lock()
	defer fileShareMu.Unlock()
	ports := make([]int, 0, len(fileSharesByPort))
	for port := range fileSharesByPort {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	return ports
}

// applyRemoteFileTasks reconciles the server-pushed task list with the running
// listeners. Tasks that came from npc.conf are left untouched unless the server
// explicitly targets the same port with different settings.
func applyRemoteFileTasks(dialer fileShareDialer, vkey string, specs []file.FileTaskSpec) {
	if dialer.server == "" {
		return
	}
	generation := ensureLocalGeneration()
	desired := make(map[int]file.FileTaskSpec, len(specs))
	for _, spec := range specs {
		if err := spec.Normalize(); err != nil {
			logs.Warn("[文件访问] 忽略无效的下发任务：端口 %d：%v", spec.Port, err)
			continue
		}
		if spec.Port <= 0 || spec.LocalPath == "" {
			logs.Warn("[文件访问] 忽略不完整的下发任务：端口 %d", spec.Port)
			continue
		}
		if _, exists := desired[spec.Port]; exists {
			logs.Warn("[文件访问] 下发任务端口重复，仅保留最后一条：%d", spec.Port)
		}
		desired[spec.Port] = spec
	}

	// Stop remote tasks that are no longer desired.
	fileShareMu.Lock()
	var stale []int
	for port, runtime := range fileSharesByPort {
		if runtime.source != fileShareSourceRemote {
			continue
		}
		if _, keep := desired[port]; !keep {
			stale = append(stale, port)
		}
	}
	fileShareMu.Unlock()
	for _, port := range stale {
		stopFileShare(port)
		logs.Info("[文件访问] 已停止下发任务：端口 %d", port)
	}

	ports := make([]int, 0, len(desired))
	for port := range desired {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	for _, port := range ports {
		spec := desired[port]
		fileShareMu.Lock()
		current := fileSharesByPort[port]
		fileShareMu.Unlock()
		if current != nil && current.spec.SameRuntime(&spec) {
			// Already serving the requested configuration. Promote the source so
			// a task that later disappears from npc.conf is still managed here.
			fileShareMu.Lock()
			if runtime := fileSharesByPort[port]; runtime != nil {
				runtime.source = fileShareSourceRemote
			}
			fileShareMu.Unlock()
			continue
		}
		if current != nil {
			if current.source == fileShareSourceConfig {
				logs.Warn("[文件访问] 端口 %d 同时出现在 npc.conf 与面板配置中，以下发配置为准", port)
			}
			stopFileShare(port)
		}
		if err := startFileShare(dialer, vkey, spec, fileShareSourceRemote, generation); err != nil {
			logs.Error("[文件访问] 启动下发任务失败：端口 %d：%v", port, err)
		}
	}
}

var (
	remoteFileTaskMu      sync.Mutex
	remoteFileTaskPending []file.FileTaskSpec
	remoteFileTaskActive  bool
)

// scheduleRemoteFileTasks applies a pushed task list without blocking the
// control loop. Opening a file channel performs a dial and a handshake, so a
// slow or unreachable bridge must never stall heartbeats. Rapid successive
// pushes coalesce into the newest list.
func scheduleRemoteFileTasks(dialer fileShareDialer, vkey string, specs []file.FileTaskSpec) {
	remoteFileTaskMu.Lock()
	remoteFileTaskPending = specs
	if remoteFileTaskActive {
		remoteFileTaskMu.Unlock()
		return
	}
	remoteFileTaskActive = true
	remoteFileTaskMu.Unlock()
	go func() {
		for {
			remoteFileTaskMu.Lock()
			batch := remoteFileTaskPending
			remoteFileTaskPending = nil
			if batch == nil {
				remoteFileTaskActive = false
				remoteFileTaskMu.Unlock()
				return
			}
			remoteFileTaskMu.Unlock()
			applyRemoteFileTasks(dialer, vkey, batch)
		}
	}()
}

// applyRemoteFileTasksFromServer is the control-loop entry point. It keeps the
// scheduling policy in one place and reports the negotiated task count.
func (s *TRPClient) applyRemoteFileTasksFromServer(specs []file.FileTaskSpec) {
	if s == nil {
		return
	}
	dialer := fileShareDialer{
		transport:      s.bridgeConnType,
		server:         s.svrAddr,
		proxyURL:       s.proxyUrl,
		tlsEnable:      s.tlsEnable,
		tlsOptions:     s.tlsOptions,
		disconnectTime: s.disconnectTime,
	}
	scheduleRemoteFileTasks(dialer, s.vKey, specs)
}

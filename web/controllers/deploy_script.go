package controllers

import (
	"strings"

	npsversion "ehang.io/nps/lib/version"
)

// deployScriptTemplate is served verbatim after placeholder substitution. It
// deliberately keeps the claim step last-ish: the binary is downloaded first so
// a network failure does not burn a deployment code or create a stray client.
//
// Placeholders use __NAME__ rather than {{ }} so the shell script can keep its
// own ${} expansions.
const deployScriptTemplate = `#!/usr/bin/env bash
# NPS Pro 一键部署脚本（由服务端生成）
set -uo pipefail

SERVER="__SERVER__"
CODE="__CODE__"
REPO="__REPO__"
CLAIM_URL="$SERVER/deploy/$CODE/claim"

info() { printf '\033[1;34m[信息]\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m[警告]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[错误]\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = "0" ] || fail "请使用 root 或 sudo 运行本脚本"
command -v curl >/dev/null 2>&1 || fail "系统缺少 curl，请先安装 curl"
command -v tar >/dev/null 2>&1 || fail "系统缺少 tar，请先安装 tar"

HOSTNAME_VALUE="${NPS_DEPLOY_NAME:-}"
if [ -z "$HOSTNAME_VALUE" ]; then
  HOSTNAME_VALUE="$(hostname 2>/dev/null || echo npc)"
fi

MACHINE="$(uname -m 2>/dev/null || echo unknown)"
case "$MACHINE" in
  x86_64|amd64)            ARCH="amd64" ;;
  aarch64|arm64)           ARCH="arm64" ;;
  armv7l|armv7)            ARCH="arm_v7" ;;
  armv6l)                  ARCH="arm_v6" ;;
  armv5l|armv5tel|arm)     ARCH="arm_v5" ;;
  i386|i486|i586|i686|x86) ARCH="386" ;;
  mips64)                  ARCH="mips64" ;;
  mips64el|mips64le)       ARCH="mips64le" ;;
  mips)                    ARCH="mips" ;;
  mipsel|mipsle)           ARCH="mipsle" ;;
  *) fail "不支持的 CPU 架构：$MACHINE，请手动下载对应平台的 NPC" ;;
esac

OS_NAME="$(uname -s 2>/dev/null | tr '[:upper:]' '[:lower:]')"
[ "$OS_NAME" = "linux" ] || fail "本脚本仅支持 Linux；$OS_NAME 请手动安装 NPC"
ASSET="linux_${ARCH}_client.tar.gz"
info "主机 $HOSTNAME_VALUE，架构 $MACHINE（$ASSET）"

TMP_DIR="$(mktemp -d 2>/dev/null || echo /tmp/nps-deploy-$$)"
mkdir -p "$TMP_DIR"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

BASE="https://github.com/$REPO/releases/latest/download"
if [ -n "${NPS_NPC_URL:-}" ]; then
  URLS=("$NPS_NPC_URL")
else
  URLS=("$BASE/$ASSET" "https://ghproxy.cn/$BASE/$ASSET" "https://mirror.ghproxy.com/$BASE/$ASSET")
fi

DOWNLOADED=0
for url in "${URLS[@]}"; do
  info "下载 NPC：$url"
  if curl -fsSL --connect-timeout 15 --retry 2 "$url" -o "$TMP_DIR/npc.tar.gz"; then
    DOWNLOADED=1
    break
  fi
  warn "下载失败，尝试下一个地址"
done
[ "$DOWNLOADED" = "1" ] || fail "下载 NPC 失败，请检查网络或使用 NPS_NPC_URL 指定二进制地址"
tar -xzf "$TMP_DIR/npc.tar.gz" -C "$TMP_DIR" || fail "解压 NPC 失败"
[ -f "$TMP_DIR/npc" ] || fail "压缩包中未找到 npc 可执行文件"
chmod +x "$TMP_DIR/npc"

info "向服务端领取客户端配置"
CLAIM_JSON="$(curl -fsSL --connect-timeout 10 --retry 2 \
  --data-urlencode "hostname=$HOSTNAME_VALUE" \
  --data-urlencode "os=$OS_NAME" \
  --data-urlencode "arch=$ARCH" \
  "$CLAIM_URL")" || fail "领取部署配置失败，请确认部署码有效且未过期"

json_string() { printf '%s' "$1" | sed -n 's/.*"'"$2"'"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1; }
json_number() { printf '%s' "$1" | sed -n 's/.*"'"$2"'"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' | head -n1; }
STATUS="$(json_number "$CLAIM_JSON" status)"
if [ "$STATUS" != "1" ]; then
  fail "部署失败：$(json_string "$CLAIM_JSON" msg)"
fi
SERVER_ADDR="$(json_string "$CLAIM_JSON" server)"
VKEY="$(json_string "$CLAIM_JSON" vkey)"
CLIENT_ID="$(json_number "$CLAIM_JSON" client_id)"
TLS_FLAG="false"
case "$CLAIM_JSON" in *'"tls":true'*) TLS_FLAG="true" ;; esac
TLS_SERVER_NAME="$(json_string "$CLAIM_JSON" tls_server_name)"
TLS_FINGERPRINT="$(json_string "$CLAIM_JSON" tls_fingerprint)"
[ -n "$SERVER_ADDR" ] && [ -n "$VKEY" ] || fail "服务端返回的配置不完整"
[ -n "$CLIENT_ID" ] || CLIENT_ID="0"

SERVICE_NAME="npc-$CLIENT_ID"
BIN_PATH="/usr/local/bin/npc"
LOG_PATH="/var/log/$SERVICE_NAME.log"
RUN_ARGS="-server=$SERVER_ADDR -vkey=$VKEY -type=tcp -debug=false"
if [ "$TLS_FLAG" = "true" ]; then
  RUN_ARGS="$RUN_ARGS -tls_enable=true"
  if [ -n "$TLS_SERVER_NAME" ]; then RUN_ARGS="$RUN_ARGS -tls_server_name=$TLS_SERVER_NAME"; fi
  if [ -n "$TLS_FINGERPRINT" ]; then RUN_ARGS="$RUN_ARGS -tls_fingerprint=$TLS_FINGERPRINT"; fi
fi

install_binary() {
  install -m 0755 "$TMP_DIR/npc" "$BIN_PATH" || fail "安装 NPC 到 $BIN_PATH 失败"
}

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  info "检测到 systemd，注册系统服务 $SERVICE_NAME"
  "$TMP_DIR/npc" install $RUN_ARGS -service_name="$SERVICE_NAME" -log=file -log_path="$LOG_PATH" >"$TMP_DIR/install.log" 2>&1 || true
  if [ ! -f "/etc/systemd/system/$SERVICE_NAME.service" ] && [ ! -f "/lib/systemd/system/$SERVICE_NAME.service" ] && [ ! -f "/usr/lib/systemd/system/$SERVICE_NAME.service" ]; then
    cat "$TMP_DIR/install.log" >&2 2>/dev/null || true
    fail "systemd 服务注册失败，请检查权限或手动安装"
  fi
  if [ "$SERVICE_NAME" != "Npc" ] && [ -f /etc/systemd/system/Npc.service ]; then
    warn "检测到旧版脚本遗留的 Npc.service（1.1.60 及更早版本会忽略 -service_name）。"
    warn "若它仍在运行同一 VKey，请执行：systemctl disable --now Npc && rm -f /etc/systemd/system/Npc.service"
  fi
  systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
  systemctl restart "$SERVICE_NAME" || fail "启动 $SERVICE_NAME 失败，请运行 journalctl -u $SERVICE_NAME -n 50 查看原因"
  SERVICE_STATE=""
  for _ in 1 2 3 4 5; do
    SERVICE_STATE="$(systemctl is-active "$SERVICE_NAME" 2>/dev/null || true)"
    [ "$SERVICE_STATE" = "active" ] && break
    sleep 1
  done
  [ "$SERVICE_STATE" = "active" ] || fail "服务 $SERVICE_NAME 当前状态为 ${SERVICE_STATE:-unknown}，请运行 journalctl -u $SERVICE_NAME -n 50 查看原因"
elif [ -f /etc/openwrt_release ] || [ -x /sbin/procd ]; then
  info "检测到 OpenWrt procd，写入 /etc/init.d/$SERVICE_NAME"
  install_binary
  cat > "/etc/init.d/$SERVICE_NAME" <<EOF
#!/bin/sh /etc/rc.common
USE_PROCD=1
START=90
STOP=10
start_service() {
	procd_open_instance
	procd_set_param command $BIN_PATH $RUN_ARGS -log=file -log_path=$LOG_PATH
	procd_set_param respawn
	procd_set_param stdout 1
	procd_set_param stderr 1
	procd_close_instance
}
EOF
  chmod +x "/etc/init.d/$SERVICE_NAME"
  "/etc/init.d/$SERVICE_NAME" enable >/dev/null 2>&1 || true
  "/etc/init.d/$SERVICE_NAME" restart || fail "启动 $SERVICE_NAME 失败"
elif command -v rc-update >/dev/null 2>&1 && command -v rc-service >/dev/null 2>&1; then
  info "检测到 OpenRC，写入 /etc/init.d/$SERVICE_NAME"
  install_binary
  cat > "/etc/init.d/$SERVICE_NAME" <<EOF
#!/sbin/openrc-run
name="$SERVICE_NAME"
command="$BIN_PATH"
command_args="$RUN_ARGS -log=file -log_path=$LOG_PATH"
command_background=true
pidfile="/run/\$RC_SVCNAME.pid"
output_log="$LOG_PATH"
error_log="$LOG_PATH"
depend() { need net; }
EOF
  chmod +x "/etc/init.d/$SERVICE_NAME"
  rc-update add "$SERVICE_NAME" default >/dev/null 2>&1 || true
  rc-service "$SERVICE_NAME" restart || fail "启动 $SERVICE_NAME 失败"
else
  info "未检测到 systemd/OpenRC/procd，尝试 sysv 或后台进程"
  "$TMP_DIR/npc" install $RUN_ARGS -service_name="$SERVICE_NAME" -log=file -log_path="$LOG_PATH" >/dev/null 2>&1 || true
  if [ -f "/etc/init.d/$SERVICE_NAME" ]; then
    chmod +x "/etc/init.d/$SERVICE_NAME"
    "/etc/init.d/$SERVICE_NAME" restart >/dev/null 2>&1 || "/etc/init.d/$SERVICE_NAME" start >/dev/null 2>&1 || true
    if command -v update-rc.d >/dev/null 2>&1; then update-rc.d "$SERVICE_NAME" defaults >/dev/null 2>&1 || true; fi
    if command -v chkconfig >/dev/null 2>&1; then chkconfig "$SERVICE_NAME" on >/dev/null 2>&1 || true; fi
  fi
  if ! pgrep -f "vkey=$VKEY" >/dev/null 2>&1; then
    install_binary
    nohup "$BIN_PATH" $RUN_ARGS -log=file -log_path="$LOG_PATH" >/dev/null 2>&1 &
    echo $! > "/var/run/$SERVICE_NAME.pid" 2>/dev/null || true
    warn "已使用 nohup 启动；重启后需重新执行本脚本或自行配置开机启动"
  fi
fi

info "部署完成"
printf '  客户端 ID：%s\n  服务名称：%s\n  日志路径：%s\n' "$CLIENT_ID" "$SERVICE_NAME" "$LOG_PATH"
printf '  请回到 NPS 面板「客户端」列表确认主机已上线。\n'
`

func renderDeployScript(base, code string) string {
	script := deployScriptTemplate
	script = strings.ReplaceAll(script, "__SERVER__", escapeShellDoubleQuoted(base))
	script = strings.ReplaceAll(script, "__CODE__", escapeShellDoubleQuoted(code))
	script = strings.ReplaceAll(script, "__REPO__", npsversion.GitHubRepository)
	return script
}

// escapeShellDoubleQuoted keeps an interpolated value inert inside the
// script's "..." assignments. Host and code are already validated upstream;
// this is a second line of defence so a future caller cannot inject commands.
func escapeShellDoubleQuoted(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
		"`", "\\`",
	)
	return replacer.Replace(value)
}

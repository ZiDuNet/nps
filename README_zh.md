# NPS <sub>v1.1.60</sub>

[![](https://img.shields.io/github/v/release/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/releases)
[![](https://img.shields.io/github/stars/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/stargazers)
[![](https://img.shields.io/github/forks/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/network/members)
[![](https://img.shields.io/docker/pulls/wushuo98/nps.svg)](https://hub.docker.com/r/wushuo98/nps)

NPS 是一款轻量级、高性能、功能强大的**内网穿透**代理服务器。支持 **TCP/UDP 流量转发、HTTP(S) 反向代理、HTTP / SOCKS 混合代理、P2P 穿透**等，并配备现代化 Web 管理面板。

项目提供独立的多用户管理与资源隔离：管理员可创建用户并将多个客户端分配给同一个用户；普通用户也可在管理员配置的客户端配额内自行创建客户端。用户与客户端到期时间独立保存，客户端到期不得晚于用户到期，客户端留空时跟随用户。

## 界面预览

| 登录页 | IP 登记页 |
| :---: | :---: |
| ![NPS 登录页](docs/assets/screenshots/login.jpg) | ![IP 登记页](docs/assets/screenshots/ip-register.jpg) |
| **仪表盘** | **登录安全** |
| ![管理仪表盘](docs/assets/screenshots/dashboard.jpg) | ![登录安全设置](docs/assets/screenshots/security.jpg) |
| **客户端编辑** | **域名反代编辑** |
| ![客户端编辑页](docs/assets/screenshots/client-edit.jpg) | ![域名反代编辑页](docs/assets/screenshots/host-edit.jpg) |

## 使用场景

| 场景 | 推荐模式 | 说明 |
|------|----------|------|
| 微信公众号/小程序开发 | HTTP(S) | 域名代理，将内网服务暴露到外网 |
| SSH 远程连接 | TCP | 端口转发，映射内网机器 22 端口 |
| 内网 DNS/游戏服务器 | UDP | UDP 端口转发 |
| 内网资源全面访问 | SOCKS5 | 代理访问，如同 VPN |
| 安全临时连接 | Secret | 私密代理，一次性连接 |
| 点对点直连 | P2P | 中继协助建立直连 |

## 特性

- 🚀 **协议全面** — TCP、UDP、HTTP(S)、SOCKS5、P2P、Secret、文件访问
- 🖥️ **跨平台** — Linux / Windows / macOS / ARM / 群晖，支持一键安装为系统服务
- 🎨 **Web 管理** — 面向运维的控制台，支持固定顶栏、明暗主题、响应式布局、中英文切换、键盘可访问交互和实时流量监控；全局参数按用途分 Tab，服务端配置将 SQLite 业务设置与独立 `nps.conf` 启动项分开，并为每个字段标明来源和生效方式
- 👥 **用户体系** — 支持一个用户管理多个客户端，支持客户端自建配额、用户级隧道配额和到期管理
- **账号登录** — 兼容用户名/绑定邮箱登录和可关闭的客户端级 VKey 登录；开放注册时支持邮件找回密码，重置后撤销旧网页会话
- **审计与连接日志** — 页面从文件尾部查询最近 2000 条，保留用户隔离；管理员可按保留天数手动清理当前日志，既有历史查询 API 不变
- 🔒 **安全增强** — 首次启动随机密码、IP 白名单/黑名单、验证码、登录 PoW、管理员 TOTP、3 天免登设备管理和限速限流
- 🗄️ **SQLite 数据底座** — 客户端、用户、隧道、Host、全局参数和运行期业务配置事务化保存到 `conf/nps.db`；一致备份必须停服后复制整个 `conf`，包含 WAL 和 SHM。详见 [SQLite 数据存储与升级](docs/server/sqlite-storage.md)
- 🌐 **域名代理** — 自定义 Header、URL 路由、平台泛域名池、规则诊断、自动 HTTPS 与证书热更新
- 🔐 **TLS 加密** — 客户端与服务端之间 TLS 加密通信
- 📦 **Docker 部署** — 多平台镜像（amd64/arm/arm64），一键启动
- 🔌 **开放 API** — 统一 `/api/v1`，覆盖客户端、隧道、域名反代、用户、全局配置、Geo、IP 登记与审计，支持管理员签名和普通用户独立 Token
- 💻 **GUI 客户端** — 基于 Wails 的桌面客户端，支持 Windows/macOS/Linux 桌面环境
- ⬆️ **客户端维护** — 分阶段下载校验、系统服务真实路径更新、GUI 连接恢复与升级进度/上线确认；旧版首次迁移和容器更新见[更新说明](docs/client-update.md)

## 快速开始

### 服务端

```bash
# 直接运行
./nps

# 安装为系统服务
./nps install
nps start

# Docker 部署
docker run -d --name nps \
  -p 80:80 -p 443:443 \
  -p 8024:8024 -p 8025:8025 \
  -p 127.0.0.1:8081:8081 \
  -e NPS_WEB_IP=0.0.0.0 \
  -v /opt/nps/conf:/conf \
  wushuo98/nps
```

新安装默认只监听本机。使用上面的 Docker 示例时，请在宿主机访问 `http://127.0.0.1:8081`，或通过 HTTPS 反向代理发布该回环端口。首次启动会在终端打印管理员账号 `admin` 和随机生成的密码。发布模板中的 `CHANGE_ME` 和历史弱默认值会自动轮换；显式自定义值或留空值会保留（历史共享密钥 `public_vkey=123` 会被关闭）。

`conf/nps.db` 是业务数据权威存储。v1.1.52 全新安装直接初始化 SQLite 和精简的 `nps.conf`，不迁移、不生成迁移备份。旧 JSON 升级时，停止旧 NPS 并备份整个 `conf`，再正常启动 v1.1.52；程序会先生成并验证 `conf/backups/` 中的归档，再导入数据。已经发布的 v1.1.49、v1.1.50、v1.1.51 在首次导入旧 JSON 时仍须手工执行网关。详见 [SQLite 数据存储与升级](docs/server/sqlite-storage.md)。

<details>
<summary>📋 端口说明</summary>

| 端口 | 用途 |
|------|------|
| 80 | HTTP 反向代理入口 |
| 443 | HTTPS 反向代理入口 |
| 8024 | Bridge TCP（客户端连接） |
| 8025 | Bridge TLS（加密连接） |
| 8081 | Web 管理面板 |

</details>

### 客户端

```bash
# 交互式运行（推荐）
./npc

# 命令行模式
./npc -server=<IP>:8024 -vkey=<密钥>

# TLS 加密模式（推荐使用受信任 CA 签发、与服务器主机名匹配的证书）
./npc -server=<IP>:8025 -vkey=<密钥> -tls_enable=true

# 私有 CA 或临时自签名证书可按需指定 CA 或固定服务端指纹
./npc -server=<IP>:8025 -vkey=<密钥> -tls_enable=true \
  -tls_ca_file=/path/to/ca.pem -tls_server_name=nps.example.com
./npc -server=<IP>:8025 -vkey=<密钥> -tls_enable=true \
  -tls_fingerprint=<SHA-256指纹>

# Docker
docker run -d --name npc \
  wushuo98/npc -server=<IP>:8024 -vkey=<密钥>
```

> 💡 **推荐无配置文件模式**：删除 npc 目录下的 `conf` 文件夹，所有配置在服务端 Web 面板管理。

当前 Bridge 支持 TCP、KCP、WebSocket、WebSocket TLS（WS/WSS）与 QUIC；KCP、WS、WSS、QUIC 可使用独立的可选监听端口。TLS Bridge 使用独立 TLS 端口。QUIC Bridge 是加密的 UDP Bridge 入口，不是浏览器 HTTP/3 域名反向代理。同一 TCP 端口上的 Bridge、HTTP(S) 与 Web 管理复用仅适用于现有的限定分流模式。
TLS 客户端默认校验证书；也可使用 `-tls_ca_file` 和 `-tls_server_name`，不要在生产环境启用 `-tls_insecure_skip_verify=true`。

## 隧道模式

| 模式 | 说明 | 典型用途 |
|------|------|---------|
| **TCP** | TCP 端口转发，支持负载均衡 | SSH、远程桌面、数据库 |
| **UDP** | UDP 端口转发 | DNS、游戏、VoIP |
| **HTTP(S)** | 基于域名的反向代理 | 微信开发、Web 站点 |
| **HTTP / SOCKS 混合代理** | HTTP 正向代理与 SOCKS5 共用一个公网端口 | 浏览器代理、内网资源全面访问 |
| **P2P** | 点对点穿透 | 直连内网设备 |
| **Secret** | 私密代理 | 安全的临时连接 |
| **文件** | 内网文件访问 | 文件浏览与下载 |

## 项目结构

```
nps/
├── cmd/
│   ├── nps/           # 服务端入口
│   ├── npc/           # 客户端入口
│   └── npc/npc-gui/   # Wails GUI 客户端
├── bridge/            # Bridge 层（连接管理、隧道复用）
├── server/            # 服务端核心（代理模式实现）
├── client/            # 客户端核心
├── lib/               # 公共库
│   ├── file/          # 数据模型 + SQLite/JSON 迁移
│   ├── conn/          # 连接协议封装
│   ├── nps_mux/       # 多路复用库
│   ├── rate/          # 限速器
│   └── crypt/         # TLS 证书管理
├── web/               # Web 管理面板（Beego）
├── conf/              # 启动配置 + SQLite 数据
├── docs/              # 文档网站（VuePress）
├── build.sh           # 跨平台构建脚本
├── Makefile           # 构建/测试/CI
└── Dockerfile.*       # Docker 构建
```

## 构建从源码

需要 Go 1.26+

```bash
# 快速构建
go build ./cmd/nps       # 服务端
go build ./cmd/npc       # 客户端

# Makefile（推荐）
make build                 # 构建 nps + npc
make test                  # 带竞态检测和覆盖率测试
make lint                  # golangci-lint

# 交叉编译
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" ./cmd/nps
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" ./cmd/npc

# GUI 客户端（需安装 Wails 3）
cd cmd/npc/npc-gui
wails3 build --tags npcgui
```

## Docker

### Docker Hub

- **服务端**: [wushuo98/nps](https://hub.docker.com/r/wushuo98/nps)
- **客户端**: [wushuo98/npc](https://hub.docker.com/r/wushuo98/npc)

### docker-compose 一键部署

```bash
git clone https://github.com/ZiDuNet/nps.git
cd nps
docker-compose up -d
```

## 宝塔面板

详见 [宝塔面板 Docker 部署指南](docs/bt.md)

## 文档

- 📖 [完整文档](docs/README.md)
- 📦 [安装部署](docs/install.md)
- 🚀 [快速开始](docs/start.md)
- ▶️ [运行命令速查](docs/run.md)
- 👥 [用户体系](docs/user.md)
- 🧭 [使用说明页面配置](docs/usage-guide.md)
- ⚙️ [服务端配置文件参考](docs/server/server_config.md)
- 📱 [客户端使用](docs/client/use.md)
- 🧾 [NPC 配置文件参考](docs/client/config-file.md)
- 🔧 [隧道详解](docs/tunnel.md)
- 🐳 [Docker 部署](docs/docker.md)
- 🖥️ [GUI 客户端](docs/gui.md)
- 🌐 [平台泛域名与证书热更新](docs/extend/platform-domain.md)
- 🔌 [对外 API v1](docs/api.md)
- 🔐 [API 鉴权与兼容](docs/extend/api.md)
- 🧾 [历史 Web API](docs/extend/webapi.md)
- ⬆️ [升级迁移](docs/migrate.md)

## 更新日志

详见 [CHANGELOG.md](CHANGELOG.md)

### 近期更新

- **v1.1.60** (2026-12-07) - 新增管理员公告与顶部消息中心：管理员在「系统 → 公告」用列表 + 模态框发布通知，支持置顶、生效区间、按用户定向、中英双语和 Markdown；用户登录后按队列弹窗，「关闭」只抑制本次登录，「已阅读」写入服务端。导航栏铃铛显示未读角标，面板分「未读 / 历史」，已读公告永久保留可回看，仪表盘不再显示公告卡片。同时修复参数页一组问题：用户注册页保存时报 `localText` 未定义、下拉框与密码字段改动不被识别而误报「配置未发生变化」、服务端配置页把 `allow_user_vkey_login` 等布尔项误渲染成空密码框且未写入项显示空白。服务端配置、证书与 PoW 页在无改动时保存改为返回「未发生变化」的空操作，不写库、不写审计。Bridge 协议、NPC、`/api/v1`、MCP、CLI、Skill 与 SQLite schema 均不变。详见[升级说明](docs/upgrade-1.1.60.md)。
- **v1.1.59** (2026-12-04) - 文件访问版本的界面与文档修复：文件访问列表页的说明横幅改为独立一行，不再挤压表格，`alert-info` 跟随主题配色，暗色模式下文字可读；客户端列表「添加时间」显示完整年月日时分，列宽收窄到内容宽度；版本标签改为轻量文本，检查更新图标仅在悬浮时显示。文档明确文件访问的访问认证与权限保存在服务端 SQLite 的隧道记录中并随 `FILE_TASKS` 下发，`npc.conf` 的 `auth` / `allow_*` 只用于纯客户端侧发布。Bridge、NPC 协议、`/api/v1`、MCP、CLI、Skill 与 SQLite schema 均不变。详见[升级说明](docs/upgrade-1.1.59.md)。
- **v1.1.58** (2026-12-04) - 重做文件访问：可以直接在 Web 面板发布客户端目录，通过新增控制消息 `FILE_TASKS` 下发，NPC 即时启动、重启或停止监听（需开启配置下发且 NPC ≥ 1.1.58，旧客户端继续使用 `npc.conf`）。自带浏览页新增面包屑、排序、搜索、大小与修改时间列和单目录 5000 项上限，并支持可选 Basic 认证与按目录配置查看/上传/删除/重命名权限（默认只读）。写操作要求页面签发的 CSRF 令牌，路径统一规范化并限制在根目录内，拒绝越界、反斜杠、空字节和指向根目录外的符号链接。另新增客户端批量删除、客户端添加时间与离线时间、用户注册时间列，以及自动部署客户端的 `🔴` 前缀命名。Bridge、既有 NPC 消息、`/api/v1` 字段和 SQLite schema 均兼容。详见[升级说明](docs/upgrade-1.1.58.md)。

更早的版本见 [CHANGELOG.md](CHANGELOG.md)，各版本的升级步骤与影响面见[升级说明总览](docs/upgrade/index.md)。

## 贡献

欢迎提交 Issue 和 Pull Request！

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/amazing-feature`)
3. 提交更改 (`git commit -m 'Add amazing feature'`)
4. 推送分支 (`git push origin feature/amazing-feature`)
5. 创建 Pull Request

## 许可证

[GPL-3.0](LICENSE)

## 致谢

项目仓库：[ZiDuNet/nps](https://github.com/ZiDuNet/nps)。

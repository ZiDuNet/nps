# NPS 文档

> 轻量级、高性能、功能完整的内网穿透代理服务器。

当前源码版本：**v1.1.59**。v1.1.59 修复文件访问列表页的横幅布局与暗色模式配色，客户端列表改用完整年月日时分的添加时间和更轻量的版本标签，并在文档中明确文件访问的认证与权限保存在 SQLite；v1.1.58 重做文件访问：可在 Web 面板直接发布客户端目录并由 `FILE_TASKS` 下发到 NPC 1.1.58+，自带支持排序、搜索、断点续传的浏览页，新增可选 Basic 认证与查看/上传/删除/重命名权限；v1.1.57 在「接入与安全」新增「批量部署」，一条 `curl … | sudo bash` 即可在 Linux 主机自动创建客户端、按架构下载 NPC 并安装为系统服务；v1.1.56 在面板顶栏加入「版本与升级」弹窗，管理员可一键下载、校验并原地重启到最新服务端；v1.1.55 修复服务端菜单升级在 1.1.52 至 1.1.54 上总是报版本不符并回滚的问题；v1.1.54 让 CLI、MCP 和 Skill 只创建平台域名反代，新增只读平台域名接口和 `npsctl` 自动更新；从 1.1.49 起，SQLite 正式成为客户端、用户、隧道、Host、全局参数和运行期业务配置的权威存储；v1.1.51 将管理员 API 签名升级为 HMAC-SHA256。v1.1.52 起，旧 JSON 在正常启动时自动备份、迁移和校验，全新安装不走迁移，已有 SQLite 不重复导入。旧 NPC 协议继续兼容。生产升级请先阅读 [SQLite 数据存储与升级](server/sqlite-storage.md) 和[升级说明](migrate.md)。

## 界面预览

| 管理仪表盘 | 登录安全 |
| :---: | :---: |
| ![管理仪表盘](./assets/screenshots/dashboard.jpg) | ![登录安全设置](./assets/screenshots/security.jpg) |

## 文档口径

- 当前正式源码版本以 `lib/version/version.go` 为准；本页写作时为
  `1.1.59`。
- 服务端配置字段以[服务端配置文件参考](server/server_config.md)为准，该页同时标注
  SQLite 业务设置与 `nps.conf` 启动项；
  [部署安全与参数速查](server_config.md)只说明安全边界和常用端口。
- NPC 命令行与系统服务以[客户端配置与启动](client_config.md)为准；字段以
  [NPC 配置文件参考](client/config-file.md)为准。
- 新 API 集成只使用[对外 API v1](api.md)。[API 鉴权](extend/api.md)说明
  凭据兼容，[历史 Web API](extend/webapi.md)只记录旧接口。
- Web 导航统一写为「系统 → 全局参数」，再切换到「全局参数」「用户注册」
  「服务端配置」「证书设置」或「安全」页面。「全局参数」页内再分为
  「基础与容量」「访问控制」「使用说明」「Geo 数据」；「服务端配置」页内
  分为「入口与转发」「Bridge 与客户端」「日志与监控」「账号与接入」
  「运行与安全」和「`nps.conf` 启动项」。
- 当前菜单名称统一采用界面原文：「客户端」「用户管理」「域名反代」
  「审计与连接」「IP 登记」「账户管理」「使用说明」。
- 带宽统一写为 `KB/s`，流量配额统一写为 `MB`，与 Web 面板一致并按
  1024 进制换算：`1 KB/s = 1024 B/s`，`1 MB = 1,048,576 B`。

## 适用场景

- 将内网 Web 服务通过域名暴露到公网。
- 将 SSH、远程桌面、数据库等 TCP 服务映射到公网端口。
- 通过 SOCKS5/HTTP 代理访问内网资源。
- 为多个客户、团队或设备分配独立账号，并集中管理客户端。
- 使用 Docker 快速部署服务端和客户端。

## 核心能力

- 支持 TCP、UDP、HTTP(S) 反向代理、HTTP / SOCKS 混合代理、P2P、Secret、文件访问。混合代理在一个公网端口上按需开启 HTTP 和 SOCKS5，旧版独立 HTTP/SOCKS 记录继续兼容。
- Web 管理面板支持客户端、隧道、域名反代、用户和全局配置等管理能力。管理员在
  「系统 → 全局参数 → 服务端配置」中按用途切换 SQLite 业务设置，并通过
  独立「`nps.conf` 启动项」维护启动参数、兼容/自定义字段和完整源码；字段卡片
  标明来源及“立即生效”或“需重启”。「用户注册」集中配置注册入口、新用户
  默认配额、共享并发连接、上下行带宽和 SMTP。可选配置关闭后不会写入有效
  配置源，敏感值脱敏，保存后支持确认重启。「全局参数」页的「使用说明」Tab
  支持远程 URL、`conf` 下的 HTML 文件或直接粘贴 HTML，修改后无需重新编译
  面板。仪表盘可进入按当前账号授权范围筛选的实时资源拓扑页，提供浅色/深色
  主题、中文/英文切换、响应式布局和键盘可访问交互。资源拓扑默认每 60 秒
  刷新，可在页面上自定义 5–3600 秒的刷新间隔，设置仅保存在当前浏览器；
  管理员和普通用户均可生成独立的只读大屏快捷地址。
- 管理员可创建用户，并把多个客户端分配给同一个用户；普通用户也可在管理员设置的客户端配额内自助创建客户端。
- 支持客户端级和用户级隧道数量限制，Host 域名规则也计入隧道配额；管理员分配与用户自建客户端共用用户客户端配额。
- 用户与客户端分别支持到期时间：客户端到期不得晚于用户到期，客户端留空时跟随用户；用户未设置到期时，客户端可独立设置或永不过期。
- 管理员可维护多个平台泛域名及其证书，用户可安全创建唯一子域名；证书外部续期后，新 TLS 连接自动使用有效的新文件。
- 支持客户端到期、用户到期、IP 白名单/黑名单、验证码、带宽/流量/连接数限制。
- SQLite 是业务数据权威存储，`nps.conf` 保留监听、端口、TLS 和日志等启动参数；升级、备份、WAL 维护和 JSON 回滚见 [SQLite 数据存储与升级](server/sqlite-storage.md)。
- Bridge 支持 TCP、KCP、WebSocket、WSS 和可选 QUIC；KCP、WS、WSS、QUIC 可通过独立端口启用。TLS Bridge 仍使用独立 TLS 端口。现有同端口复用只覆盖受支持的 Bridge、HTTP(S) 和管理面板协议路由。
- 客户端支持压缩/加密传输选项、SOCKS5 出站代理、P2P/Secret 本地访问端和 GUI 快捷启动命令。

## 推荐阅读顺序

1. [安装与部署](install/)
2. [快速开始](start.md)
3. [运行命令速查](run.md)
4. [用户体系](user.md)
5. [使用说明页面配置](usage-guide.md)
6. [隧道模式](tunnel.md)
7. [系统架构](architecture.md)
8. [服务端配置文件参考](server/server_config.md)
9. [SQLite 数据存储与升级](server/sqlite-storage.md)
10. [客户端配置](client_config.md)
11. [Docker 部署](docker.md)
12. [GUI 客户端](gui.md)
13. [升级迁移](migrate.md)
14. [对外 API v1](api.md)
15. [MCP 接入](mcp.md)
16. [发版规范](release.md)
17. [SQLite 通用升级说明](upgrade-sqlite.md)
18. [1.1.59 升级说明](upgrade-1.1.59.md)
19. [1.1.58 升级说明](upgrade-1.1.58.md)
20. [1.1.57 升级说明](upgrade-1.1.57.md)
21. [1.1.56 升级说明](upgrade-1.1.56.md)
22. [1.1.55 升级说明](upgrade-1.1.55.md)
23. [1.1.54 升级说明](upgrade-1.1.54.md)
24. [1.1.53 升级说明](upgrade-1.1.53.md)
25. [1.1.52 升级说明](upgrade-1.1.52.md)
26. [1.1.51 升级说明](upgrade-1.1.51.md)
27. [1.1.50 升级说明](upgrade-1.1.50.md)
28. [1.1.49 升级说明](upgrade-1.1.49.md)
29. [1.1.48 升级说明](upgrade-1.1.48.md)
30. [1.1.47 升级说明](upgrade-1.1.47.md)
31. [1.1.46 升级说明](upgrade-1.1.46.md)
32. [1.1.45 升级说明](upgrade-1.1.45.md)
33. [1.1.44 升级说明](upgrade-1.1.44.md)
34. [1.1.43 升级说明](upgrade-1.1.43.md)
35. [1.1.42 本地升级说明](upgrade-1.1.42.md)
36. [1.1.41 本地升级说明](upgrade-1.1.41.md)
37. [1.1.40 本地升级说明](upgrade-1.1.40.md)
38. [1.1.39 本地升级说明](upgrade-1.1.39.md)
39. [1.1.38 本地升级说明](upgrade-1.1.38.md)
40. [1.1.37 本地升级说明](upgrade-1.1.37.md)
41. [1.1.36 本地升级说明](upgrade-1.1.36.md)
42. [1.1.35 本地升级说明](upgrade-1.1.35.md)
43. [1.1.34 本地升级说明](upgrade-1.1.34.md)
44. [1.1.33 本地升级说明](upgrade-1.1.33.md)
45. [1.1.32 本地升级说明](upgrade-1.1.32.md)
46. [1.1.31 本地升级说明](upgrade-1.1.31.md)
47. [1.1.30 本地升级说明](upgrade-1.1.30.md)
48. [功能与兼容矩阵](feature-matrix.md)

## 文档目录

### 快速上手

- [安装与部署](install/)
- [完整部署参考](install.md)
- [快速开始](start.md)
- [运行命令速查](run.md)
- [使用示例](extend/example.md)
- [隧道模式](tunnel.md)

### 服务端

- [服务端介绍](introduction.md)
- [服务端使用](server/nps_use.md)
- [使用说明页面配置](usage-guide.md)
- [服务端配置文件参考](server/server_config.md)
- [SQLite 数据存储与升级](server/sqlite-storage.md)
- [部署安全与参数速查](server_config.md)
- [服务端增强功能](server/nps_extend.md)
- [Docker 部署](docker.md)
- [宝塔面板部署](bt.md)

### 客户端

- [客户端配置与启动](client_config.md)
- [配置文件参考](client/config-file.md)
- [NPC Docker 部署](client/docker.md)
- [客户端使用](client/use.md)
- [客户端增强功能](client/npc_extend.md)
- [GUI 客户端](gui.md)
- [NPC SDK](client/npc_sdk.md)

### 扩展功能

- [功能概览与能力边界](extend/feature.md)
- [域名代理与路由](extend/domain-proxy.md)
- [平台泛域名、证书热更新与规则诊断](extend/platform-domain.md)
- [访问控制与配额](extend/access-control.md)
- [运行说明与排查](extend/description.md)
- [对外 API v1](api.md)
- [API 鉴权与兼容](extend/api.md)
- [历史 Web API](extend/webapi.md)

### 项目与社区

- [用户体系](user.md)
- [系统架构](architecture.md)
- [升级迁移](migrate.md)
- [SQLite 通用升级说明](upgrade-sqlite.md)
- [1.1.59 升级说明](upgrade-1.1.59.md)
- [1.1.58 升级说明](upgrade-1.1.58.md)
- [1.1.57 升级说明](upgrade-1.1.57.md)
- [1.1.56 升级说明](upgrade-1.1.56.md)
- [1.1.55 升级说明](upgrade-1.1.55.md)
- [1.1.54 升级说明](upgrade-1.1.54.md)
- [1.1.53 升级说明](upgrade-1.1.53.md)
- [1.1.52 升级说明](upgrade-1.1.52.md)
- [1.1.51 升级说明](upgrade-1.1.51.md)
- [发版规范](release.md)
- [1.1.50 升级说明](upgrade-1.1.50.md)
- [1.1.49 升级说明](upgrade-1.1.49.md)
- [1.1.48 升级说明](upgrade-1.1.48.md)
- [1.1.47 升级说明](upgrade-1.1.47.md)
- [1.1.46 升级说明](upgrade-1.1.46.md)
- [1.1.45 升级说明](upgrade-1.1.45.md)
- [1.1.44 升级说明](upgrade-1.1.44.md)
- [1.1.43 升级说明](upgrade-1.1.43.md)
- [1.1.42 本地升级说明](upgrade-1.1.42.md)
- [1.1.41 本地升级说明](upgrade-1.1.41.md)
- [1.1.40 本地升级说明](upgrade-1.1.40.md)
- [1.1.39 本地升级说明](upgrade-1.1.39.md)
- [1.1.38 本地升级说明](upgrade-1.1.38.md)
- [1.1.37 本地升级说明](upgrade-1.1.37.md)
- [1.1.36 本地升级说明](upgrade-1.1.36.md)
- [1.1.35 本地升级说明](upgrade-1.1.35.md)
- [1.1.34 本地升级说明](upgrade-1.1.34.md)
- [1.1.33 本地升级说明](upgrade-1.1.33.md)
- [1.1.32 本地升级说明](upgrade-1.1.32.md)
- [1.1.31 本地升级说明](upgrade-1.1.31.md)
- [1.1.30 本地升级说明](upgrade-1.1.30.md)
- [功能与兼容矩阵](feature-matrix.md)
- [构建发布](build.md)
- [本项目更新日志](changelog.md)
- [FAQ](faq.md)
- [贡献](contribute.md)
- [交流](discuss.md)
- [捐助](donate.md)
- [致谢](thanks.md)

## 项目链接

- [GitHub](https://github.com/ZiDuNet/nps)
- [Docker Hub - nps](https://hub.docker.com/r/wushuo98/nps)
- [Docker Hub - npc](https://hub.docker.com/r/wushuo98/npc)

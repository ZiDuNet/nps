# 更新日志

所有重要变更记录在此。

## [1.1.61] - 2026-12-09

### Fixed

- 一键部署脚本注册的系统服务名不再退化成 `Npc`：`npc install ... -service_name=npc-<id>`
  此前会被 Go 的 flag 解析规则忽略（解析在第一个非 flag 参数 `install` 处停止），
  导致同一台机器部署第二个客户端时会覆盖第一个的 `Npc.service`。客户端现在额外
  扫描原始参数并校验服务名，脚本在安装后校验 unit 文件与 `systemctl is-active`，
  发现旧版遗留的 `Npc.service` 时给出清理提示。
- 自动部署创建的客户端备注始终保留主机名：有部署备注时为 `🔴备注_主机名`，没有
  备注时为 `🔴主机名`。备注超过 64 字符时会先压缩备注长度，不再把主机名截断掉。

## [1.1.60] - 2026-12-07

### Added

- 新增「系统 → 公告」：管理员发布运维通知，用户登录后弹窗展示，并汇总到顶部
  消息中心。支持置顶、生效区间、按用户定向、中英双语和 Markdown 正文；弹窗
  「关闭」只抑制本次登录，「已阅读」才写入服务端已读记录。公告保存在 SQLite
  （kind = `announcement`），最多 200 条，标题 200 字符、正文 20000 字节，
  创建/编辑/发布/删除均写审计。
- 顶部导航新增消息中心：铃铛显示未读角标，面板分「未读」与「历史」；已读公告
  永久保留可回看，未读但已过期的公告自动隐藏，管理员下线/删除后整条消失。
  仪表盘不再展示公告卡片。
- 公告管理页改为单页列表：「新建公告」在列表右上角弹出模态框，行内「编辑」复用
  同一模态框回填，预览为叠加弹窗，保存后原地刷新表格，不再跳转独立表单页。
- Markdown 渲染对链接协议做大小写与空白归一化，`data:` 图片同样被拦截。

### Fixed

- 服务端配置页在没有任何改动时点击保存不再报“配置页版本过旧或未加载修改标记”：
  空增量现在是合法的空操作，返回“配置未发生变化”，不写 `nps.conf`、不写
  SQLite、不触发热更新，也不产生审计记录。旧缓存页面缺少增量标记时仍提示刷新。
- 证书设置页空保存不再返回“已保存，需要重启 NPS”，改为“证书设置未发生变化”，
  与 `restart_required=false` 保持一致；用户注册页、证书设置页无改动时前端
  同样直接提示，不再发起保存请求。
- 登录 PoW 页未改动时点保存不再写设置表或产生审计记录，返回“配置未发生变化”。
- TOTP 绑定/关闭的审计资源名由 `nps.conf` 更正为 `sqlite.settings`，与设置的实际存储位置一致。

### Compatibility

- 仅 Web 面板保存行为与提示文案调整；`/api/v1` 路径、`nps.conf` 格式、SQLite
  schema、Bridge 协议与 NPC 兼容性均不变。`/api/v1/global/config` 的空提交
  由报错改为返回 `status=1` 的空操作。
- 公告复用 `entities` 表的 `announcement` 类型，不升 schema；`/api/v1`、MCP、
  CLI 与 Skill 均未新增公告接口。

## [1.1.59] - 2026-12-04

### Fixed

- 文件访问列表页的说明横幅不再挤压表格：横幅与表格改为纵向排列，表格恢复整宽并继续占满可视高度；`alert-info` 在暗色模式下改用主题色，文字可读。
- 客户端列表「添加时间」改为完整年月日时分（如 `2026-05-26 09:50`），列宽收窄到内容宽度，不再占用大段空白。
- 客户端列表版本标签改为轻量文本样式，检查更新图标仅在悬浮时显示，不再看起来像下拉框。

### Docs

- 明确文件访问的访问认证与四项权限保存在服务端 SQLite 的隧道记录中并随 `FILE_TASKS` 下发；`npc.conf` 的 `auth` / `allow_*` 仅用于纯客户端侧发布。

### Compatibility

- 仅面板模板、样式与文档调整，Bridge 协议、`/api/v1`、MCP、CLI、Skill 与 SQLite schema 均不变。

## [1.1.58] - 2026-12-04

### Added

- 文件访问支持面板远程下发：在 Web 面板新增的文件目录通过新增控制消息 `FILE_TASKS` 下发，NPC 即时启动、重启或停止对应监听，不再需要手写 `npc.conf` `[file]` 段。要求客户端开启「允许客户端配置下发（配置文件 / 面板）」且 NPC ≥ 1.1.58；更早的客户端不会收到新消息。
- 文件访问改为自带浏览页：面包屑、按名称/大小/时间排序、当前目录搜索、大小与修改时间列、单目录 5000 项上限提示，保留断点续传、内联预览与 `?download=1`。
- 文件访问支持按目录配置查看、上传（含新建文件夹）、删除、重命名权限，默认只读且至少保留一项。面板设置保存在服务端 SQLite 的隧道记录中并随任务下发；如改用客户端本地 `npc.conf`，对应键为 `allow_read` / `allow_upload` / `allow_delete` / `allow_rename`。
- 文件访问支持可选 Basic 认证（`auth` / 面板「访问认证」/ API `file_auth`），密码只写入数据库，列表中仅返回 `FileAuthConfigured`。
- 客户端列表新增勾选列与「批量删除」，沿用原有级联清理与逐条审计。

### Changed

- 批量部署创建的客户端名称统一带 `🔴` 前缀并同时保留备注与主机名：有备注为 `🔴备注_主机名`，无备注为 `🔴主机名`。
- 客户端列表新增「添加时间」列，离线时间显示在状态列「离线」下方；用户列表新增「注册时间」列。
- 面板创建或编辑文件隧道时立即写入 `file://<通道键>`，编辑目录、前缀或所属客户端会同步更新通道键。

### Fixed

- 修复文件隧道重启后报 `all inward-bending targets are offline`：持久化的空 `TargetArr` 现在从 `TargetStr` 重建。
- 写操作要求页面签发的 CSRF 令牌，路径做规范化与根目录包含校验，拒绝 `..`、反斜杠、空字节以及指向根目录之外的符号链接。

### Compatibility

- Bridge 握手、既有 NPC 控制消息、`/api/v1` 既有字段与 SQLite schema 均兼容，无需数据迁移。
- 新增可选字段：隧道 `FileAuth` / `FilePerm*`、API 参数 `file_auth` / `clear_file_auth` / `file_perm_*`、列表字段 `FileAuthConfigured` / `FilePushState` / `FilePerm*`。
- 详细步骤见 [1.1.58 升级说明](docs/upgrade-1.1.58.md)。

## [1.1.57] - 2026-12-03

### Added

- 「接入与安全」新增「批量部署」Tab：生成部署码后，目标 Linux 主机执行一条 `curl -fsSL https://<面板>/deploy/<code>.sh | sudo bash` 即可自动创建客户端、下载 NPC 并安装为系统服务。
- 安装脚本按 `uname -m` 自动选择 `linux_amd64`、`linux_arm64`、`linux_arm_v7`、`linux_arm_v6`、`linux_arm_v5`、`linux_386`、`linux_mips*` 等 Release 资产；GitHub 下载失败时自动回退 `ghproxy.cn`、`mirror.ghproxy.com`，也可用 `NPS_NPC_URL` 指定地址。
- 服务安装按 systemd → OpenWrt procd → OpenRC → sysv / nohup 依次降级，服务名 `npc-<客户端ID>`，同一台机器可并存多个不同 VKey 的实例。
- 部署码支持备注、有效期、使用次数上限（0 为不限）和立即吊销；库中只保存 SHA-256 摘要，另存 AES-GCM 密文供账号本人回看。
- 新增公开端点 `GET /deploy/<code>.sh`、`POST /deploy/<code>/claim`，以及账号内接口 `GET /user/deploycodelist`、`POST /user/deploycodecreate`、`POST /user/deploycoderevoke`。
- 审计新增 `deploy_code.create`、`deploy_code.revoke`、`deploy_code.claim`；领取记录包含主机名、来源 IP 与架构，不记录部署码本身。

### Changed

- 「服务端配置 → 用户与资源权限」新增「允许批量部署」开关，默认开启；关闭后脚本地址与领取接口立即失效。
- 普通用户创建的部署码只能创建归属自己的客户端，并受客户端配额与账号到期时间约束；管理员创建的部署码产生未分配客户端。

### Compatibility

- Bridge 握手、NPC 控制消息、代理协议、`/api/v1`、MCP、CLI、Skill 均不变，旧 NPC 可继续连接。
- SQLite 无需结构迁移：部署码写入通用实体表的新类型 `deploy_code`，旧版本不会读取但也不会损坏现有数据。
- 详细步骤见 [1.1.57 升级说明](docs/upgrade-1.1.57.md)。

## [1.1.56] - 2026-11-26

### Added

- 面板新增「版本与升级」弹窗：点击顶栏版本徽标即可查看当前版本、最新版本和发布说明；管理员可以直接点击“立即升级”，由服务端下载官方 Release、校验 SHA-256、替换程序并原地重启。
- 新增 `GET /global/server-update` 与 `POST /global/server-update/apply`（仅管理员可执行升级）。响应包含当前/最新版本、是否支持面板升级、环境（systemd / docker / 前台进程）和任务阶段。
- 升级前做能力检测：Windows、`go run` 等临时构建、程序目录不可写时直接给出原因并禁用按钮，不会开始下载。
- 升级使用独立的回滚备份 `<程序>.pre-web-update`，新版本成功启动后自动清理；与菜单升级的 `.pre-update` 互不影响。
- 升级过程分阶段反馈（下载校验 → 替换文件 → 重启），面板轮询任务状态并在版本变化后自动刷新页面。

### Changed

- 顶栏版本徽标从“直接跳转 Release 页”改为打开升级弹窗，弹窗内仍保留发布说明链接。
- 面板升级通过 `syscall.Exec` 原地替换进程映像，PID 保持不变，systemd 和 Docker 都无需额外的重启策略或服务操作；Docker 只替换容器内程序，重建容器后仍会回到镜像版本。

### Compatibility

- Bridge 握手、NPC 控制消息、代理协议、`/api/v1` 字段和 SQLite schema 均不变，旧 NPC 可继续连接。
- 1.1.52 至 1.1.55 的服务端可直接替换二进制升级；Windows 服务端继续使用菜单或手动升级。
- 详细步骤见 [1.1.56 升级说明](docs/upgrade-1.1.56.md)。

## [1.1.55] - 2026-11-26

### Fixed

- 修复菜单升级（`./nps -server` → 更新 NPS）总是报“新服务版本为 X，期望 Y”并自动回滚的问题。健康检查此前用**正在运行的旧菜单二进制版本**比对刚启动的新服务，任何跨版本升级都会被判定失败：例如 1.1.52 的菜单安装 1.1.54 后收到 `新服务版本为 "1.1.54"，期望 "1.1.52"`，随即回滚到旧版本。
- 现在健康检查以本次要安装的 Release 版本为目标（`StagedNpsUpdate.Version`），只有新服务没有真正运行到目标版本时才回滚。

### Compatibility

- 只影响服务端菜单升级流程；Bridge 握手、NPC 控制消息、代理协议、`/api/v1` 字段和 SQLite schema 均不变。
- 1.1.52 至 1.1.54 的服务端可直接替换二进制升级；已回滚的实例重新执行菜单升级即可完成。
- 详细步骤见 [1.1.55 升级说明](docs/upgrade-1.1.55.md)。

## [1.1.54] - 2026-11-26

### Added

- 新增 `GET /api/v1/platform-domains`，返回管理员维护且当前可用的平台泛域名（ID、泛域名、是否配置证书），不返回证书路径。普通用户 Token 可调用，用于在创建平台域名反代前获知 `platform_domain_id`。
- `npsctl` 新增 `platform-domains` 与 `self-update` 子命令，以及全局参数 `--prefix`、`--platform-domain`。
- `npsctl` 默认每 24 小时在后台检查一次 GitHub 新版本并静默替换自身；检查与替换失败只打印警告，不影响命令结果，`NPSCTL_NO_UPDATE_CHECK=1` 可关闭。
- MCP 新增只读工具 `nps_platform_domains`。

### Changed

- `npsctl host create`、MCP `nps_host_create` 与 Skill 只创建平台域名规则：用 `--prefix` / `prefix` 指定单层前缀，留空则随机生成 8 位并在冲突时重试；`--platform-domain` / `platform_domain_id` 留空时自动选择第一个可用泛域名。传入 `host` 或 `domain_mode=custom` 会被拒绝并提示在 Web 面板创建自定义域名。
- 平台域名反代的证书仍由服务端按泛域名锁定；未配置证书的泛域名只能创建 HTTP 规则，无可用平台域名时直接报错而不降级为自定义域名。
- Web 面板行为不变，仍同时支持自定义域名与平台域名。

### Compatibility

- Bridge 握手、NPC 控制消息、代理协议、既有 `/api/v1` 字段和 SQLite schema 均不变，旧 NPC 无需升级；本次只需替换服务端二进制。
- 新增接口 `GET /api/v1/platform-domains` 为只读追加，`nps_host_create` 的参数收紧只影响 MCP/CLI/Skill 调用方；面板与直接调用 `/api/v1/hosts` 的既有集成不受影响。
- 详细步骤见 [1.1.54 升级说明](docs/upgrade-1.1.54.md)。

## [1.1.53] - 2026-11-25

### Fixed

- 修复域名反代（Host）长响应被 keep-alive 读超时截断的问题：分块传输的视频流、除 SSE 之外的长连接和大文件下载，此前会在请求空闲窗口（10 秒，带 `Connection: close` 时再加 5 秒等待）后被强制断开；现在只有在上游响应完整写回访客后才开始计空闲超时。

### Changed

- 「系统 → 全局参数 → 全局参数」按“基础与容量”“访问控制”“使用说明”“Geo 数据”分为四个 Tab，并支持 `#global-basic`、`#global-access`、`#global-guide`、`#global-geo` 深链；旧使用说明链接 `#usage-guide-settings` 继续可用。
- 「服务端配置」按“入口与转发”“Bridge 与客户端”“日志与监控”“账号与接入”“运行与安全”和“`nps.conf` 启动项”分为六个 Tab。前五项只展示 SQLite 业务配置，最后一项集中展示启动参数、兼容/自定义字段和完整源码。
- 配置卡片新增“SQLite 业务配置”/“nps.conf 启动配置”来源徽标和“立即生效”/“需重启”行为徽标，避免把业务设置误写回启动文件。
- 热更新范围补充 `disconnect_timeout`、`ip_limit`、`acl_max_rules`、DNS、NTP 服务器与周期、时区和 GeoIP/Geosite 路径；仍不能安全在线切换的监听、TLS 和日志适配器继续提示重启。
- 配置页补充响应式卡片布局、键盘可访问的 Tab 切换和深链定位；`public_vkey` 继续作为 1.1.49 至 1.1.52 的 SQLite 兼容键保留，通常仍需重启后完全生效。

### Compatibility

- Bridge 握手、NPC 控制消息、快捷命令、代理协议、既有 `/api/v1` 字段和 SQLite schema 均不变，旧 NPC 无需随本次界面与配置整理升级；本次只需替换服务端二进制，配置与数据目录无需调整。
- 详细步骤见 [1.1.53 升级说明](docs/upgrade-1.1.53.md)。

## [1.1.52] - 2026-11-22

### Fixed

- 1.1.47、1.1.48 的旧 JSON 现在可在正常启动时直接备份、校验并迁移到 SQLite，不再要求先手工运行 `-json-gateway`；`.json-gateway` 不再是强制前置标记。
- 迁移会在隐藏暂存目录构建并校验 SQLite，成功后才发布 `conf/nps.db`；迁移前的完整 `conf` 保存为 `conf/backups/pre-sqlite-*.tar.gz`。失败时保留原数据和备份，不发布半成品数据库。
- 全新安装只创建 SQLite、单进程锁和精简 `nps.conf`，不会生成迁移标记、迁移报告或迁移归档。
- 1.1.49、1.1.50、1.1.51 已有 SQLite 按正常 schema 检查直接升级，不重复导入旧 JSON，也不会误删这些版本留下的历史备份。
- 菜单和 `start`、`stop`、`restart`、`status`、`install`、`uninstall`、`update` 不再初始化数据库；只有真正承载服务的进程获取 `nps.db.lock`，修复运行中服务存在时管理命令先报“数据库已被另一个 NPS 进程占用”的问题。
- 菜单升级从服务注册读取实际可执行文件路径，不再只替换启动菜单的临时副本；下载、校验完成后再替换服务程序并重启。

### Changed

- `conf/nps.conf` 精简为启动配置；原有运行期业务配置首次导入 SQLite，之后由面板维护。完整高级配置说明保留在内嵌 `server-options.ini` 和文档中。
- 从 1.1.49、1.1.50、1.1.51 升级时会补充 HMAC API 业务设置，保持 `api_hmac_enabled`、`api_hmac_time_window`、`api_legacy_md5_enabled` 的管理行为。
- 隧道和域名规则编辑时修改所属客户端会同步更新运行期运行状态，修复表单保存成功但资源仍绑定旧客户端的问题。
- 合并 HTTP 后端连接复用、分阶段超时及反向代理请求头修复；隔离连接池仍默认关闭。

### Compatibility

- Bridge 握手、NPC 控制消息、快捷命令、代理协议和既有 `/api/v1` 字段不变；旧 NPC 无需随服务端升级。
- 1.1.47、1.1.48 JSON，1.1.49 至 1.1.51 SQLite 和全新安装均支持升级到 1.1.52。Docker 必须挂载整个 `/conf`。
- 数据库 schema 版本仍为 1；菜单和生命周期命令不再打开数据库。详细步骤见 [1.1.52 升级说明](docs/upgrade-1.1.52.md)。

## [1.1.51] - 2026-11-22

### Security

- `/api/v1` 管理员请求新增 HMAC-SHA256 请求头认证，签名覆盖方法、转义路径、规范化查询串、请求体摘要、时间戳、nonce 和密钥类型；nonce 可防止同一进程中的签名重放。
- 旧版 MD5 查询签名默认关闭。显式开启迁移兼容时仍限制在已登记的历史管理路由、受保护的 `/api/v1` 路由和对应 HTTP 方法；公开探针与未知路由不会被放行。兼容方式会泄露签名到 URL 日志且不能防重放，迁移完成后应关闭。
- `/api/v1` 请求不再继承浏览器 Session 或 3 天免登 Cookie；API 凭据只对当前请求生效，不会变成浏览器管理员会话。

### Changed

- `npsctl` 支持 `--offset` 分页、易读表格、`--json` / `--fields` 输出、HTTPS 自定义 CA 与请求超时，并与服务端统一严格解析查询参数。
- MCP / Skill / 接入页面明确区分用户 Token、管理员 API 密钥与 `nps.conf` 的 `auth_key`，避免默认复制全局管理员权限；补齐探活、分页及多副本 nonce 边界说明。
- Skill SPDX 元数据标为 `GPL-3.0-or-later`，与仓库提供的 GNU GPL 第 3 版或后续版本许可证条款一致。

### Compatibility

- Bridge、NPC 握手、客户端配置、SQLite schema 与既有资源字段不变，旧 NPC 无需升级。
- v1.1.50 及更早的 `npsctl` 使用旧 MD5 查询签名。升级服务端前如需避免 CLI 中断，可短期设置 `api_legacy_md5_enabled=true`，先升级 CLI 并验证 HMAC，再关闭兼容项。不要长期开放旧签名。
- HMAC nonce 缓存位于单个 NPS 进程内存中，多副本不会共享；只有共享 nonce 存储才能提供跨副本防重放保证，粘滞路由只能降低跨副本分流概率。

## [1.1.50] - 2026-11-21

### Fixed

- 修复 `v1.1.49` 的多架构发布失败：SQLite 驱动被公共存储包匿名注册，导致并不使用数据库的 NPC 也被迫编译平台受限的 `modernc.org/libc`，最终在 Linux MIPS 构建阶段中断整个 Release。
- SQLite 驱动注册拆到服务端专用入口；NPC 重新不依赖 SQLite，继续发布 Linux MIPS client。无法提供 SQLite 存储的 Linux MIPS server 不再进入正式发布矩阵。
- CI 新增正式服务端发布架构和全部历史 NPC 架构的交叉编译检查，并校验 NPC 不得重新引入 SQLite 依赖，避免直到正式标签才暴露打包问题。

### Compatibility

- 已部署的旧版 MIPS NPC 仍可通过 Bridge 协议连接受支持架构上的 NPS 服务端；本次只停止提供无法由 SQLite 版本构建的 MIPS server。
- 不改变 Bridge 握手、NPC 控制消息、快捷命令、现有 `/api/v1` 字段或 SQLite 数据格式；从 `v1.1.49` 升级无需再次执行 JSON 网关。

## [1.1.49] - 2026-11-21

### Added

- SQLite 成为正式业务数据存储：客户端、用户、隧道、Host、全局参数和运行期业务配置统一写入 `conf/nps.db`，使用 WAL、单进程锁和事务化持久化。
- 首次 JSON→SQLite 导入会校验网关标记、实体 ID、归属和路由冲突，在提交前生成完整 `conf.backup.*`，并写入 `conf/migration-report.json`。
- 新增 `settings` 表保存注册策略、SMTP、HTTP 超时、PoW/TOTP、MCP 等运行期业务配置；启动参数继续保留在 `nps.conf`。
- 新增 `-export-json` 回滚导出，可生成旧版 JSON、网关标记及合并 SQLite 当前业务配置的 `nps.conf`。
- 客户端、用户级联删除与平台域名证书路径更新改为事务提交，失败时恢复内存状态且不提前关闭监听器。

### Changed

- 旧 JSON 必须先使用 `1.1.49` 二进制执行 `-json-gateway`；缺失或旧版网关标记时拒绝启动 SQLite，不创建新数据库。
- 持久化资源 ID 改为跨重启只增不复用；SQLite 在同一事务中保存实体与 ID 高水位，删除最大编号后也不会在重启时复用，避免覆盖现有客户端、隧道或 Host。
- 迁移、备份、WAL/SHM、Docker 整目录挂载和 JSON 回滚流程统一记录在 SQLite 存储与升级文档中。

### Fixed

- MCP 改为无状态 Streamable HTTP，客户端不再依赖 `Mcp-Session-Id`；`GET /mcp` 明确返回 405，避免多实例部署和旧客户端误挂长连接。
- MCP 工具补齐只读、破坏性、幂等和开放世界安全标注；401 改为标准 JSON，普通用户 `nps_audit` 仅返回本人范围，管理员仍可查看全局。
- MCP 客户端、隧道、域名反代、用户和审计列表补齐真实总数与 `offset` / `limit` 分页，并统一缺失认证主体时的错误处理。
- `npsctl` 支持在子命令后使用帮助参数，拒绝未知尾随参数和 `--token` / `--key` 同时出现；校验 HTTP(S) 服务端 URL，并将无 `status:1` 的 2xx 响应视为失败。
- Agent 接入页的 MCP 配置补回 `"type": "http"`，Skill、MCP 与 CLI 文档同步当前无状态会话、用户审计范围和凭据边界。
- 修复首次 SQLite 导入失败时先释放实例锁再清理数据库的竞态；清理现在始终在锁持有期间完成，锁获取失败也不会误删另一进程的数据文件。

### Compatibility

- Bridge 握手、NPC 控制消息、快捷命令和既有 `/api/v1` 字段不变，旧 NPC 无需为 SQLite 升级同步更新。
- `nps.conf` 中的监听、端口、TLS、日志等启动参数继续使用；生产环境禁止只复制单个 `nps.db`。

## [1.1.48] - 2026-11-20

### Added

- 登录改为无状态挑战（`/auth/challenge`），替代会话 nonce，修复 Nginx 反代缓存或多实例部署下反复出现 `login_expired` 的问题。
- 新增 MCP 服务端（`/mcp`，`mcp_enabled` 开关），供 AI Agent 通过 Model Context Protocol 接入平台数据。
- 新增 npsctl 命令行工具与一键安装脚本 `scripts/install-npsctl.sh`。
- 新增内置 NPS Skill（`/skill/nps.tar.gz` 下载端点），发布时同步产出 `nps-skill.tar.gz` 供 GitHub Releases 直接下载。
- “账户管理”更名为“接入与安全”，页面 Tab 化并新增 Agent 接入说明（Skill / CLI / MCP 一键复制）。

### Changed

- 发布流水线补齐 npsctl 各平台二进制与 `nps-skill.tar.gz` 的构建、校验和与发布资产。

## [1.1.47] - 2026-11-17

### Fixed

- 修复飞牛纯连接模式（`npc.conf` 仅含 `[common]`、无本地隧道规则）断线后不自动重连：`WORK_MAIN` 断开后子进程阻塞在等待配置变更而非退出，导致管理进程卡在 `cmd.Wait()`、无法按 5 秒重建连接。现在按 `auto_reconnection` 决定：开启时子进程退出交由管理进程重连，关闭时保持等待配置变更。

### Changed

- 飞牛内嵌设置页的日志视图改为最新在前显示，刷新后最新事件位于顶部，无需滚动到底部。

## [1.1.46] - 2026-11-17

### Added

- 新增飞牛 fnOS 原生 NPC 客户端 FPK 包（NPC-Pro）：不监听网络端口、不暴露公网 Web 入口，设置页通过飞牛统一网关挂在 `/app/NPC-Pro`，后端仅监听本地 Unix Socket 并复用飞牛登录态。
- 内嵌设置页支持连接列表、快捷指令/手动配置二选一表单联动、直接编辑 `npc.conf`（校验后原子写入）、查看并清空最近最多 500 条运行日志；保存后运行中的 NPC 自动热重载。
- 支持同一台飞牛连接多个不同 VKey：每条连接独立 `npc.conf` 并由独立子进程运行，停用、修改或删除其中一条不会影响其他连接；首次安装释放完整配置模板，升级 FPK 保留 `etc` 中的配置与注释。
- 新增服务端配置运行时热更新：保存或编辑 `nps.conf` 后，支持的运行时开关（允许端口、注册/登录/VKey 开关、验证码、限速/配额开关、连接历史保留数、流量落盘间隔、审计/连接日志路径等）即时生效，其余监听端口、TLS、日志适配器等仍提示需重启。
- 新增服务端版本检查缓存：面板不再每次页面加载直连 GitHub，改为服务端每 6 小时统一查询一次并共享，避免匿名速率限制和不可达部署反复失败。
- 新增持久化 ID 回收：删除最后一个客户端、隧道或 Host 后重置对应自增计数器，避免重建部署后 ID 持续增长。
- 新增流量计数器重置能力，并在重置时同步清理速率采样与基线，避免下一次计数出现异常突发或配额视图滞后。

### Fixed

- 允许端口列表增加并发读写保护，避免动态加载配置时出现竞态。
- 多实例原生客户端支持运行时覆盖临时目录，避免 `npc_vkey.txt` 跨配置串用。

### Changed

- 飞牛 FPK 与 Docker 客户端不接受服务端远程自更新，需从应用中心升级；普通 CLI、系统服务和 GUI 的既有更新行为不变。

### Compatibility

- 不改变 Bridge 握手、NPC 业务协议、历史快捷命令或用量快照格式，旧 NPC、旧配置和业务 JSON 无需手工迁移。

## [1.1.45] - 2026-11-16

### Added

- 独立用户账号支持使用绑定邮箱登录，邮箱不区分大小写，并保留原有用户名登录；历史用户名与其他邮箱冲突时优先匹配用户名，重复邮箱不会随机匹配账号。
- 开放注册时增加“找回密码”入口，复用 SMTP 发送独立的一次性验证码；提供图片验证码、请求限频、发送冷却、错误次数和有效期限制，统一发送提示并异步投递邮件。成功重置后撤销该用户原有网页会话与 3 天免登凭证，不修改 API Token、客户端 VKey 和资源配额。
- 管理员可在“审计与连接”按保留天数清理当前操作审计或连接日志，提供权限检查和不可恢复确认；流式清理保留未知记录、文件权限和清理过程中的新增记录。

### Fixed

- 修复 `allow_user_vkey_login` 判断分支错误，独立用户账号不再被该开关误拦截；关闭开关后旧客户端登录、旧客户端会话及免登恢复均被禁止，不影响管理员或 NPC Bridge 认证。
- 修复“用户名 + VKey”登录：支持所属用户的用户名/邮箱、历史客户端面板用户名或 `user` 搭配对应 VKey，始终只授予这个客户端的权限。
- 修复审计页首次打开一直显示“正在读取”的问题，页面切换依次加载外部依赖后再初始化，并处理依赖失败和过期导航。
- 修复用户用量趋势缺少范围标识导致无数据的问题，兼容补齐旧历史文件的自身标识，不推测历史资源归属；启动和每次采样自动清理过期点，已删除资源的两种精度历史均过期后回收空记录，离线但仍配置的资源继续保留累计量。历史写盘增加串行保护。
- 修复普通用户修改密码时邮箱、最大连接数及上下行带宽字段丢失的问题。

### Changed

- 审计与连接页面从对应文件尾部读取最近最多 2000 条记录，再执行权限、筛选和分页，避免大文件全量加载；既有 `/api/v1` 历史查询范围不变。
- 使用说明嵌入窗口自适应铺满可用内容区，保留原有沙箱和帮助内容来源。
- CI 与发布前置检查补齐 JSONL 清理、连接日志和用量历史包的竞态回归测试。

### Compatibility

- 不改变 Bridge 握手、NPC 业务协议、历史快捷命令或用量快照格式，旧 NPC 无需同步升级，现有配置和业务 JSON 无需手工迁移。
- 用量保留期继续由 `usage_history_1m_hours`（默认 48 小时）和 `usage_history_5m_days`（默认 90 天）控制，P2P 直连不计入；保留期之外的历史不会重建。
- 日志手动清理只处理所选当前 JSONL 文件，不清理 `nps.log`、外部归档或用量历史；清理不可恢复，请先备份。独立审计/连接日志仍需外部归档与磁盘监控。

## [1.1.44] - 2026-11-10

### Added

- 登录操作审计覆盖请求大小/格式、PoW、图片验证码、请求时效、登录限频、密码和 TOTP 校验失败，以及 3 天免登凭证签发、恢复成功/失败和主动退出；注册与注册邮件的前置验证失败也统一落盘，每次提交只记录一次。
- 操作审计新增请求 ID、HTTP 方法、无查询串路径、浏览器 User-Agent、直连地址、来源 IP 识别依据、认证方式、校验阶段和错误代码；成功登录与退出按已验证身份关联用户，普通用户可查看自己的记录。
- 审计与连接页增加日志启用/读取失败状态、管理员可见的日志文件路径、连接队列溢出计数、可选诊断列及完整 JSON 复制。

### Changed

- 审计页移除固定最大宽度与按内容收缩的卡片，桌面铺满可用内容区，记录区独立滚动并固定表头；手机使用紧凑筛选与响应式卡片，原始 JSON 自动换行。
- 动作统一显示中文/英文名称，例如 `auth.login` 显示为“登录”，悬浮及原始 JSON 保留稳定动作代码；资源、失败原因和摘要同步改为可读内容。动作筛选由共享目录生成，补齐登录、安全、证书及实际使用的 IP 登记/封禁动作。
- 搜索覆盖中文/英文动作、账号、资源、请求 ID、浏览器和安全摘要，连接日志补充数字用户/客户端/资源 ID 搜索。

### Compatibility

- 既有审计 JSONL、连接日志和 API 动作代码不变；新增响应字段为追加字段，历史记录缺失的元数据不会推测或伪造，旧 NPC 无需同步升级。
- 来源 IP 遵循现有可信代理配置，同时保留直连地址供排障；未通过认证的请求和无效免登 Cookie 不会仅凭账号或 Cookie 内容归属给普通用户。
- 不记录密码、Token、Cookie、验证码、PoW 答案、查询串、请求正文或代理业务内容；连接日志仍异步写入，未改变穿透数据链路和带宽统计。

## [1.1.43] - 2026-11-10

### Changed

- 登录、注册和 IP 登记页增加紧凑的手机布局：品牌介绍收为顶部品牌条，表单与页脚纵向排列，长表单使用整页滚动；输入框使用 16px 字号，增大触控区域，兼顾横屏、明暗主题及安全区，保留原有桌面双栏和磨砂参数。
- 新增、编辑隧道及域名规则的客户端选择框统一显示客户端备注、ID、所属用户和在线状态气泡，支持键盘操作、长名称省略和完整悬浮提示，仍只提交原有客户端 ID。
- 客户端列表将双向累计量合并为「累计流量」一列，与实时带宽统一使用上下两行；表头提供方向、单位和入口排序说明，窄桌面保持出口地址可见。
- 公网出口地址由浏览器优先向 ip258 查询中文省市区，失败后降级到 GeoJS；支持 IPv4/IPv6、超时、去重、并发上限和缓存，内网地址不外查。国家/地区小旗帜随程序本地打包，不依赖外部 CDN。
- 客户端编辑页统一使用可修改的「客户端标识（备注）」，明确数字 ID 不可变且名称修改不影响 VKey 与连接；账户管理页优化凭据、安全设置及登录设备的布局。

### Fixed

- 完善 NPC CLI、GUI 和系统服务升级后的替换、重启、连接恢复及失败回滚，补齐 Windows、Linux、macOS 权限与服务实际路径处理；服务端区分升级触发与新版本重新上线确认。GUI 升级恢复数据使用受保护的临时存储。
- 修复客户端选择框被表格或表单区域裁切、原生必填校验无法聚焦隐藏选择框的问题；编辑页加载失败或缺少原客户端时保留绑定，新增页的不可用预选项要求重新选择。
- 修复手机页脚与主卡片互相挤压、验证码占据多行、提示字号过小和 IP 登记页 IPv6 被截断的问题；图片验证码与邮箱验证码保持可见，邮箱、TOTP、PoW 和免登录流程不变。

### Compatibility

- 旧 NPC、Bridge 握手和历史快捷命令继续兼容，不要求所有客户端随服务端同步升级；若要使用本版升级重启修复，需要将相应 NPC 升级到新版本，旧更新器失败时可手动替换或重新安装一次。
- 无需迁移 `nps.conf`、JSON 业务数据或已有 API 请求；客户端名称修改不改变数字 ID、VKey、所属用户或隧道绑定。
- IP 归属地只作浏览器展示，不影响穿透数据流，不由 NPS 代查或持久化。单个接口失败不阻塞列表、规则保存或客户端连接。

## [1.1.42] - 2026-11-06

### Added

- 「账户管理」新增登录设备与 3 天免登凭证列表，可查看设备、浏览器、系统、IP、创建/最近活动/到期时间，并可单独撤销或退出所有设备。服务端使用 `conf/web_sessions.json` 持久化设备登记，支持会话代次失效且加载失败时默认拒绝恢复。
- 管理员可在「账户管理」直接绑定、替换或关闭 TOTP；操作需要登录密码和动态验证码，保存后立即生效，并使旧管理员网页会话失效。
- 「全局参数」新增「安全」Tab，集中维护登录 PoW 开关与难度；登录页补充浏览器能力检测、弱降级提示和低性能设备说明。

### Changed

- 「API 接入」统一更名为「账户管理」，同一页面集中提供用户 API Token、管理员密钥、TOTP、登录设备和免登凭证管理。
- 全局参数五个 Tab 在桌面宽度下保持单行显示；所有页面统一把标题、状态标签和说明放入固定顶栏，页面专属操作按钮只保留在内容区一次。
- 固定顶栏移除了 Bootstrap 的额外垂直内边距并贴齐窗口顶部，内容区保留稳定安全间距，修复仪表盘、全局参数和用户管理页标题与顶栏重叠的问题。

### Fixed

- 修复 TCP 隧道在默认不限连接数（`MaxConn=0`）时没有累加运行时连接数，导致列表和资源拓扑的“当前连接”始终显示为 0；现在所有 TCP 连接都会计数，只有配置上限后才拒绝超额连接。
- 修复登录验证码、密码、PoW、请求大小、注册限频和邮件验证失败提示中英文不一致的问题；注册、登录、IP 登记页面统一使用网络背景和明暗主题样式。
- 修复 3 天免登恢复、设备撤销、TOTP 凭据变更后的会话清理、损坏会话登记文件异常放行等边界问题。
- 修复全局参数页签换行、页面头部操作按钮单独漂移，以及登录页深色模式验证码可读性问题。

### Compatibility

- Bridge 握手、NPC 版本、快捷命令、JSON 业务数据和既有 `/api/v1` 字段保持不变，旧 NPC 无需同步升级。
- 现有 `nps.conf` 无需迁移；首次签发 3 天免登 Cookie 时自动创建 `conf/web_sessions.json`。
- 未启用 PoW、TOTP 或 3 天免登的账号继续使用原有登录流程。

## [1.1.41] - 2026-11-06

### Added

- 同一 VKey 可同时登记多个 NPC 在线实例，记录实例 ID、主机名、操作系统、架构、局域网地址、Bridge 协议和连接时间；客户端详情可分别断开在线实例，并新增 `/api/v1/clients/{id}/instances` 查询与断开接口。
- 新增按分钟和五分钟聚合的历史用量采集、持久化、Web 趋势图和 `GET /api/v1/status/history`。可查询全局、用户、客户端、隧道和域名规则范围，普通用户 Token 只能读取自身授权资源；P2P 直连不计入。
- HTTP(S) 域名转发新增独立的上传、响应、后端连接、TLS、响应头和正文超时策略；SSE、gRPC、WebSocket 与 multipart 流式响应自动豁免正文总时长。
- 新增可选的隔离后端连接池。连接按用户、客户端、Host、目标、访问来源、协议和认证上下文隔离，默认仍关闭复用。

### Changed

- 域名反代会完整维护 `X-Forwarded-For`、`X-Real-IP`、`X-Forwarded-Host`、`X-Forwarded-Proto`、`X-Forwarded-Port` 和 `X-Real-Proto`，并支持覆盖、保留追加和可信代理三种策略。
- Bridge TLS 证书在文件原子替换或页面保存后自动热加载；无效、缺失或不匹配的新文件不会覆盖最近一次有效运行证书。
- 大屏快捷地址复用当前浏览器控制台地址，打开按钮补齐可见文字；NPC 更新和系统服务启动路径会使用实际安装的二进制，避免更新桌面文件但服务仍运行旧副本。

### Fixed

- 修复原始 HTTP/1 转发链路未按“先响应头、后正文”切换 deadline 的问题，并清理 keep-alive 复用连接上的旧超时，避免流式响应被总时长错误截断。
- 修复历史用量速率换算、配额剩余天数、重启加载累计值和保留期裁剪问题；正常停止服务时额外落盘一次。
- 修复 HTTP 二进制体和流式响应测试覆盖不足、客户端实例身份字段缺失及多个协议会话互相覆盖的问题。

### Compatibility

- 旧版 NPC 继续使用原有 Bridge 握手、快捷命令和控制消息；实例身份、局域网地址等新增字段只在 NPC `1.1.41` 及以上上报。
- 旧 `nps.conf` 缺少新增项时使用安全默认值，无需迁移 JSON 数据；历史用量文件会在首次成功采样后创建。
- 已建立连接不会因证书热加载被主动断开；新证书从后续 TLS 握手开始生效。

## [1.1.40] - 2026-11-02

### Changed

- 运行时从 NPC 配置接收的客户端、隧道和域名反代使用独立的临时 ID，不再消耗持久化资源序列；同一客户端的多个运行时 Host/隧道可以安全并行存在。
- 客户端、隧道、域名反代和用户列表支持按实时上行/下行带宽及连接指标排序；排序前建立统一快照，避免实时数据变化导致列表顺序抖动。
- 所有公共列表统一提供 20、50、100、200 条每页选项，并保留浏览器中的分页偏好；Host 列表补齐服务端排序参数传递。

### Fixed

- 修复临时资源使用持久化自增 ID 造成 JSON 数据 ID 空洞，以及运行时负数任务/Host 校验和同客户端多 Host 归属判断不一致的问题。

### Compatibility

- 不改变持久化 JSON 字段、Bridge 协议、快捷命令或 `/api/v1` 既有字段；旧客户端和既有配置继续兼容。
- 本版本的改动主要在服务端资源生命周期、列表排序和分页，NPC 不需要同步升级。

## [1.1.39] - 2026-10-30

### Changed

- 用户管理和客户端列表改为用户名主行、备注次行显示，客户端备注和出口地址采用单行省略并保留完整悬浮提示，客户端备注与所属用户内容统一居中；管理员用户/客户端筛选统一使用「备注（账号）」和「客户端备注（ID）」，隧道与域名规则列表支持用户到客户端的联动筛选，同时保留单独筛选。
- 客户端列表默认显示入口、出口流量，表头拆分显示公网到内网、内网到公网方向；域名反代自定义域名增加独立来源标签，入口按钮改为保留外链图标的“HTTP / HTTPS”；客户端列按“客户端备注 · ID”“所属用户备注 · ID”两行展示，超长内容自动省略并可悬浮查看全文。
- 隧道列表的目标地址按 IP/端口分行展示，只有端口时仅显示端口；访问地址不再整行跳转，提供复制和 TCP HTTP 尝试按钮；TCP 当前连接列默认收起，仍可通过列表列设置和展开详情查看。

## [1.1.38] - 2026-10-29

### Added

- 客户端连接日志补充 Bridge 主连接、子通道、握手与认证失败、隧道和域名代理会话的服务端监听地址、公网来源地址、客户端公网/内网地址及其来源、客户端版本、Bridge 通道、握手阶段、账号/客户端状态和到期信息。
- 登录封禁页面迁移到公共列表组件，支持关键词搜索、封禁类型和状态筛选、分页与统一刷新；IP 登记和域名反代也补齐统一的列表交互。
- 新增 1.1.38 本地升级说明和发布元数据。

### Changed

- 所有列表页工具栏统一为左侧业务操作、右侧从左到右「搜索、筛选、列、刷新」，修复窄桌面宽度下刷新按钮换行；客户端、用户、域名反代、TCP 隧道、审计、登录封禁和 IP 登记使用同一布局规则。
- 管理操作审计和客户端连接日志的展开详情统一为紧凑的终端式原始 JSON 视图，减少嵌套卡片占用并保留完整字段。
- 服务端配置可视化页的分类关系校验改为只校验当前页面负责的字段，避免证书设置或用户注册专用页的配置阻塞通用页保存；字段卡片改为 3/4 列响应式网格，密码查看按钮保持单行。

### Fixed

- 修复通用服务端配置页保存时错误校验并可能移除证书、注册和 SMTP 等专用页字段的问题。
- 修复登录封禁列表返回未分页、不可搜索和筛选参数无效的问题。
- 修复多个列表页工具栏顺序不一致、控件换行以及 IP 登记和登录封禁缺少统一列/刷新交互的问题。

### Compatibility

- 不修改 Bridge 线协议、快捷命令格式、JSON 持久化结构或 `/api/v1` 既有字段；NPS 和 NPC 无需同步升级。
- 现有 `nps.conf` 不需要迁移。专项配置页与通用配置页继续共同维护同一份文件，仅修正保存范围和关系校验。

## [1.1.37] - 2026-10-29

### Added

- 用户模型新增全部所属客户端共享的最大并发连接数、上行带宽和下行带宽；`0` 表示不限，P2P 直连不纳入用户级连接和带宽计量。
- 「全局参数 → 用户注册」新增独立 Tab，集中维护注册开关、新账号默认客户端/隧道/并发连接/上下行带宽/有效期、限频和 SMTP；服务端配置可视化页不再重复显示这些字段。
- 管理员 `POST /api/v1/users/register` 新增 `max_conn`、`upload_limit`、`download_limit` 覆盖参数，别名 `max_connection`、`upload_rate`、`download_rate` 同样可用。
- 客户端详情新增多 Bridge 连接方式页签，按实际监听状态展示 TCP、TCP + TLS、KCP、WS、WSS、QUIC 和 HTTP/3 共用入口的普通命令与快捷启动命令。
- 快捷启动命令新增版本化 v2 JSON 格式，携带 Bridge 入口、协议、WS Path、QUIC ALPN、TLS Server Name 和证书指纹；TCP/TCP + TLS 继续生成永久兼容的 v1 格式。
- NPC CLI、NPC GUI 和系统服务完整支持结构化协议参数；同一 VKey 可在不同进程或不同协议服务中并行连接，系统服务名按 `-tls`、`-kcp`、`-ws`、`-wss`、`-quic`、`-http3` 区分。
- `nps.conf` 新增 `bridge_show_path`、各入口 `bridge_*_show`、`bridge_*_show_ip`、`bridge_*_show_port` 和 `bridge_quic_show_alpn`，用于分别控制命令展示地址、端口、Path 与 ALPN。
- 系统配置新增独立的「证书设置」页面，集中维护 Bridge TLS 证书、平台泛域名与证书、HTTPS 默认证书与 ACME、管理面板 HTTPS、IP 登记 HTTPS 和 Bridge TLS 入口配置；Bridge 证书支持路径、上传、粘贴、校验、状态与到期信息展示。
- 新增管理员 API `GET/POST /api/v1/global/bridge-certificate` 与 `POST /api/v1/global/bridge-certificate/check`，用于查看、校验和保存 Bridge 证书配置。
- 新增 `connection_log_path` 和客户端连接日志：记录 Bridge 上下线、认证失败、隧道与域名代理协议、来源、目标、耗时及双向字节数，普通用户可查看所属客户端记录。
- 新增 `GET/POST /api/v1/audit/connections`，并按登录主体限制 `/api/v1/audit` 与连接日志的可见范围。

### Changed

- 自定义域名的证书录入只保留“上传”和“粘贴”，不再向用户暴露或允许新增服务器路径；历史路径证书继续生效，并在编辑页以只读详情回显。平台泛域名和 Bridge 证书仍由管理员使用路径、上传或粘贴维护。
- 上传或粘贴的证书必须先在页面通过有效性、私钥匹配和域名覆盖校验才能保存；保存后会持续展示来源、文件名、有效期、SAN、主题、颁发者和指纹等具体信息。
- 新注册账号默认不限制客户端、隧道、并发连接、上下行带宽和有效期；旧配置中的显式值继续保留，升级只补齐缺失的三个新字段。
- 用户级带宽由同一用户所有客户端共享，修改后已有连接即时采用新限额；降低并发连接上限只拒绝新连接，不主动切断已有连接。
- 旧版 IP 白名单授权功能已彻底移除：客户端不再保存 `IpWhite`、`IpWhitePass`、`IpWhiteList`，代理链路不再拦截 `/authIp`，客户端表单不再显示旧授权项；统一使用 `RegisteredOnly`、`RegisterKey`、`RegisterMaxHours`、`/ip/register` 和内存登记。
- 客户端列表“连接”列在在线状态后显示实际承载新连接的协议；展开详情将连接命令放在最前，并以协议页签组织，避免同时堆叠全部入口。
- 仪表盘 Bridge 配置改为展示所有实际启用入口，并标记主入口、UDP、Path、ALPN 与 HTTP/3 共用入口；普通用户仪表盘也会展示当前允许其客户端使用的 Bridge 入口，但不会返回监听配置或宿主机信息。
- 客户端列表和管理 API 新增 `ConnectionProtocol`、`ConnectionProtocols`、`ConnectionCommands` 与 `bridgeEndpoints`；原 `bridgeType`、`bridgePort` 字段继续保留。
- v2 快捷命令可区分直连 QUIC 与 HTTP/3 共用入口，避免同一 VKey 安装两个系统服务时名称冲突。
- Bridge 证书页面区分“当前运行证书”和“nps.conf 配置证书”，通过 SHA-256 指纹标记待重启状态；保存不会热加载或主动断开已有 TLS 连接。
- 上传或粘贴的证书仅落盘到 `conf/bridgessl/bridge_server.pem`、`conf/bridgessl/bridge_server.key`，配置仍只使用 `nps.conf`，不新增第二套存储。
- TLS 连接命令仅在当前 Bridge 证书为自签名证书时附带 `tls_fingerprint`；公网 CA 签发证书改用 NPC 的系统信任链和主机名校验，避免证书自动续期后旧固定指纹失效。

### Fixed

- 修复域名反代新增和编辑页在上传或粘贴证书时提交字段名与后端不一致，导致页面提示保存成功但证书未落盘的问题；现统一提交 `cert`/`key`，保存后生成并复用 `conf/certs/host_<ID>.pem/.key`。平台泛域名配置同时明确说明：未被主机引用时可更名或删除，已被引用时锁定名称但仍可更新证书。
- `/api/v1/hosts` 新增和修改接口与 Web 表单执行同一套自定义域名证书规则：只接受上传或粘贴，拒绝新增服务器路径；历史路径仅可原样保留，Host 查询响应不返回服务器证书和私钥路径。
- 修复用户级并发连接计数达到上限后仍继续放行的问题；现在按用户共享额度原子拒绝超额连接。
- 修复 `audit_log_path` 留空仍回退写入 `audit.log` 的问题；空值现在真正关闭独立操作审计文件。
- HTTP/3 配置存在但 HTTPS 入口关闭或 UDP 绑定失败时，不再生成无法连接的客户端命令。
- HTTP/3 共用入口按 `bridge_host` 使用 Bridge 证书，避免浏览器站点证书与 Bridge 证书不一致导致 `CRYPTO_ERROR`。
- HTTP/3 共用入口的认证连接会记录为 HTTP/3，不再误显示为普通 QUIC。
- 同一 VKey 的独立 Bridge 会话在 Primary 模式下可以并行存在；Primary 仅决定新转发选择哪个完整会话，不再覆盖另一协议或另一服务端连接。
- `bridge_*_show=false` 作为显式布尔值持久化，保存和重启后不会恢复为默认 `true`；旧配置升级会自动补齐这些持久开关。
- 普通用户 API Token 的文档和生成提示改为“可再次查看”；由旧版本创建且没有加密密文的 Token 仍需重新生成一次。

### Removed

- 删除 `/auth/ipwhiteauth`、`/api/v1/ipwhiteauth`、`/authIp`、`web/static/page/auth.html` 及旧版持久化 IP 授权逻辑。
- 新增公开的新版登记接口 `POST /api/v1/ip-register`，登记密钥只接受请求体，访问 IP 由服务端识别。

### Compatibility

- 历史 v1 快捷命令永久兼容；`1.1.28` 及以下 NPC 继续使用原有 TCP/KCP 握手和连接方式。
- TCP、TCP + TLS 普通命令可继续由旧 NPC 使用；v2 快捷命令和新增协议页签需要 NPC/GUI `1.1.37` 或更高版本。
- 现有 `bridge_type`、`bridge_port`、`bridge_ip`、`bridge_addr` 和客户端/API 历史字段不删除。新增展示覆盖只影响生成的命令，不改变实际监听。
- 现有部署可继续留空 Bridge 证书字段并使用启动时生成的临时证书；证书配置方式不改变。

## [1.1.36] - 2026-10-29

### Added

- 自助注册改为创建独立用户并写入 `users.json`，支持管理员配置新用户的默认客户端配额、隧道总配额和有效天数；配额 `0` 表示不限，有效天数 `0` 表示永久。
- 注册流程新增图片验证码、独立提交限频、单 IP 成功注册上限，以及可选的 SMTP 邮箱一次性验证码；邮箱不区分大小写且全局唯一。
- 新增管理员 API `POST /api/v1/users/register`，可显式指定 `max_client`、`max_tunnel`、`expire_days` 或绝对 `expire_time`。
- 普通用户现在可以打开「IP 登记」页面，并查看、撤销、清理或清空自己客户端下的登记；其他用户记录和公共登记桶继续仅由管理员管理。
- 新增可配置的「使用说明」页面，支持远程 URL、`conf` 下的本地 HTML 文件或直接在管理面板粘贴 HTML；粘贴内容保存为 `conf/qa.html`，修改后无需重启或重新编译。

### Changed

- 「全局参数」按业务重新分组，服务端配置页增加摘要、字段搜索、分组折叠、源码视图、修订号冲突检测以及配置关系和 SMTP 完整性校验。
- 注册成功后的账号使用现有独立用户体系，旧版将账号写进客户端记录的注册流程不再执行；公开注册仍由 `allow_user_register` 总开关控制。
- GeoIP/Geosite 路径留空时分别加载运行目录下的 `conf/geoip.dat` 和 `conf/geosite.dat`，文件出现或替换后自动重新加载。

### Fixed

- 用户名校验、邮箱校验和写入纳入同一互斥流程，避免并发注册绕过唯一性限制。
- 私钥文件路径在服务端配置页恢复正常回显，密码、Token、API 密钥和私钥内容仍不会被读取或展示。
- 权限拒绝响应现在会立即终止当前控制器动作，避免鉴权失败后继续执行写操作。

### Compatibility

- 现有 `nps.conf` 保留全部显式值；升级时会自动补齐新注册配置键，SMTP 字段可保持为空。`allow_user_register` 默认仍为 `false`。
- `users.json` 仅新增可选 `email` 字段，旧用户无需迁移；Bridge 协议、既有 Web 接口和 `/api/v1` 现有调用保持兼容。
- NPS 与 NPC 无需同步升级。

## [1.1.35] - 2026-10-28

### Fixed

- 修复普通用户访问 `/user/api` 时页面白屏的问题。普通用户现在可以打开 API 接入页并管理个人 Token，包括再次查看和撤销；用户管理、全局参数和管理员 API 密钥接口仍仅限管理员访问。
- 新增普通用户页面访问与动作白名单回归测试，避免后续权限调整再次导致 API 接入页不可用或越权开放管理页面。

### Documentation

- README 中英文首页新增登录页、IP 登记页、客户端编辑页和域名反代编辑页截图。

### Compatibility

- 不改变 JSON 持久化格式、`nps.conf`、Bridge 协议或 `/api/v1`。
- 管理员行为保持不变，NPS 与 NPC 无需同步升级。

## [1.1.34] - 2026-10-26

### Changed

- 域名反代列表移除「认证」列，改为在访问入口前显示锁图标：规则级或客户端级任一配置了 Basic 认证即点亮，悬停可查看说明；列表接口只返回「是否已配置」，不再回传用户名和密码。
- 域名反代与 TCP 隧道列表的展开详情统一为紧凑卡片布局，按「路由与访问 / 后端与 TLS / 访问与限速 / 目标与高级路由」「基本信息 / 连接与流量 / 认证与安全 / 模式与监听」等分组展示；IP 名单以标签形式呈现，长目标与 Header 使用代码块，Basic 密码只显示「已设置 / 未设置」。
- 全局参数「平台泛域名」输入区改为单列排版并限制输入框宽度，证书路径、证书状态与到期信息不再拥挤。

### Fixed

- 修复域名反代新增/编辑页在健康检查目标为空时，保存会被浏览器「无效表单控件」校验拦截的问题；未启用健康检查时相关字段自动禁用并填充默认值。

## [1.1.33] - 2026-10-26

### Added

- 管理面板删除客户端时，NPS 会在断开前向在线的 NPC 下发「注册已删除」指令；新版 NPC 收到后关闭该客户端的控制连接与数据通道并停止重连，不再每 5 秒空转重试。旧版 NPC 忽略该指令，保持原有重连行为。
- NPC 作为系统服务运行时收到删除指令，只停止被删除的那条连接；当该服务进程内的最后一条连接也因删除而结束时，才自动停止本机 NPC 服务，但保留服务注册，之后仍可用 `npc` 命令手动启动或停止。同一进程同时连接多个服务端时，删除其一不影响其他连接；停止为后台尽力而为，不阻塞 Web 端删除。
- 登录页、管理面板主布局和错误页统一显示浏览器标签页图标（favicon）。

### Changed

- 「API 接入」页面的文档链接改为官方文档站 `https://zidunet.github.io/nps/api.html`。

### Fixed

- 修复 NPC 数据通道（MUX）关闭时因查询 socket 缓冲大小把连接切到阻塞模式，导致连接迟迟无法真正断开、文件描述符泄漏的问题；现在删除客户端后数据通道会立即完整释放。
- 修复管理员「API 接入」页生成密钥按钮请求错误路径导致生成失败的问题。
- NPS/NPC Docker 镜像补齐 CA 证书，修复 Geo 数据在线更新与版本检测报 `x509: certificate signed by unknown authority` 的问题。

### Compatibility

- 停用、到期和用户禁用仍使用普通断开方式，NPC 在状态恢复后可以继续自动重连。
- 删除指令只被新版 NPC 识别，旧版 NPC 保持原有重连行为；数据格式与既有接口不变。

## [1.1.32] - 2026-10-26

### Added

- 新增统一对外 API `/api/v1`，覆盖概览、客户端、隧道、域名反代、用户、全局配置、Geo、登录保护、IP 登记、审计、状态与资源拓扑。
- 管理员可使用 `auth_key + timestamp` 签名或等价的网页管理密钥；普通用户可使用按授权范围生效的 `npsu_` Bearer Token。`/api/v1` 不接受浏览器 Session。
- 所有 `/api/v1` 响应统一使用 `status`、`code`、`msg`、`request_id` 信封；失败响应额外提供 `error_code`，并同步返回 `X-Request-ID` 响应头。
- 写接口支持 `application/json`，同时兼容表单和查询参数；列表接口支持 `offset`/`limit` 与 `page`/`page_size`，默认每页 20 条、最大 500 条。
- 新增公开的对时、密钥发现和 IP 登记接口：`/api/v1/time`、`/api/v1/authkey`、`/api/v1/ipwhiteauth`。（其中旧 `/api/v1/ipwhiteauth` 已在后续版本删除，现使用 `/api/v1/ip-register`。）

### Compatibility

- 旧 `/auth/*`、`/client/*`、`/index/*`、`/user/*` 和 `/global/*` 路径、参数及返回格式保持不变，现有 NPC 与 Web 页面无需调整。
- `/api/v1` 是新增接口层，普通用户资源继续按客户端授权范围过滤，管理员资源继续要求管理员凭据。
- 开发期间出现过但从未进入正式 Release 的 `/v1/auth/*` 已移除，统一收口到 `/api/v1`；已发布版本不包含该路径，因此没有发布前兼容负担。

## [1.1.31] - 2026-10-26

### Added

- Secret 与 P2P 隧道的 `target_type` 由“仅配置兼容”升级为真实转发能力：`tcp` 只转发 TCP，`udp` 只转发 UDP，`all` 在同一任务上同时支持 TCP 与 UDP；UDP 使用 4 字节长度前缀的数据报帧协议，在 Bridge/QUIC/mux 上保留数据报边界。旧记录和旧 NPC 无此字段，继续按 TCP 处理。
- NPC 的 P2P 访客命令行新增 `-fallback_secret`（默认开启），直连打洞失败后自动回退到同任务的 Secret 中继；Secret 访客继续按任务密码直接建立中继连接。
- 普通隧道新增隧道级最大连接数（`max_conn`）与总流量配额（`flow_limit`，MB），0 表示不限，Web 表单和 API 均可配置。
- 域名反代的自定义域名与平台泛域名证书统一支持三种录入方式：服务器路径、文件上传、直接粘贴，并提供有效性校验；证书私钥按既有方式安全保存。
- 管理面板新增「系统 → API 接入」页面：普通用户可生成、再次查看和撤销自己的 API Token；管理员可查看并管理两套等价的管理员密钥（`nps.conf` 的 `auth_key` 与网页管理密钥），密钥脱敏显示，需验证登录密码后才能查看原文。
- 全局参数新增 Geo 数据状态与「在线更新」操作，从可信上游拉取 geoip.dat/geosite.dat 并校验 SHA-256；未配置路径时默认使用 `conf/geoip.dat` 与 `conf/geosite.dat`。
- 仪表盘补齐配置信息：Bridge TCP/KCP/TLS/WS/WSS/QUIC 端口与 WS 路径、P2P 入口地址、IPv4/IPv6 出口地址、已登记 IP 数量、最小安全握手版本等；配置、系统和状态指标按卡片分组展示。
- 普通用户可以在客户端新增/编辑页设置自己名下客户端的独立到期时间，边界受所属用户有效期约束。
- 客户端列表的版本号改为可点击的升级入口，点击后弹窗检测 GitHub 最新版本并下发远程升级，不再依赖单独的空白操作按钮。

### Changed

- 管理面板全面移除 ZUI 运行时与资源：统一使用本地内置的 Bootstrap 5.3.3 构建弹窗、下拉菜单、表单和响应式布局。
- 导航图标由 ZUI ZenIcon 字体迁移到内置 Font Awesome 实心图标；旧版 `data-toggle` / `data-dismiss` 调用全部改为 Bootstrap 5 的 `data-bs-*`。
- 客户端和用户的有效期选择器由 ZUI DatetimePicker 改为内置 Flatpickr，支持中文界面和深色主题，同时保留无 JavaScript 增强时的纯文本输入回退。
- 启动时自动清理已部署目录中的 ZUI 静态文件，升级到新版本后不会再残留旧 UI 资源。
- 新增与编辑表单按业务分组，高级设置默认收起并支持字段联动；列表折叠详情改为多列紧凑排版，重要信息用气泡、状态色和短标签突出显示。
- 所有列表统一工具栏位置和操作交互，尽量用模态框替代 `alert`，能局部刷新时不整页刷新；列表展开详情补齐字段，目标地址输入支持粘贴 `http://host:port` 等写法并自动解析校验。
- 公共 vkey 注册流程分配的新验证密钥由 10 字符改为 16 字符，与 NPC 配置文件模式固定的 16 字节读取对齐。
- `quic-go` 升级到 `v0.64.1`，适配 Go 1.26 的 crypto/tls 行为，修复 P2P 直连 QUIC 握手完成后服务端 panic 导致 provider 掉线的问题。

### Fixed

- 修复 NPC 配置文件模式使用公共 vkey 时注册流程卡死、客户端永远无法建立配置连接的问题。
- 修复 P2P 直连建立成功时 provider 因 QUIC session ticket 断言 panic、服务端随后清理任务的连锁故障。

## [1.1.30] - 2026-10-25

### Added

- NPS/NPC 配置文件和命令行支持自定义 DNS；多个 DNS 服务器会轮询并在失败时切换，未配置时保持系统解析器。
- NPC 出站 Bridge 代理支持 HTTP/HTTPS CONNECT、SOCKS4/4a、SOCKS5/SOCKS5H，以及 `ALL_PROXY`/`NO_PROXY` 环境变量；代理认证统一使用标准 `Proxy-Authorization`。
- `local_ip` 与 `local_ip_forward` 现在实际作用于 TCP、UDP、SOCKS5 UDP、KCP、QUIC 和 P2P 相关出站连接；私网目标仍保持默认路由。
- NPC 命令行支持按位置同时连接多个 NPS 服务端，配置文件模式也支持逗号分隔的多份配置；新增管理员登录封禁查看、解封和过期清理页面。
- NPC 直接启动模式支持 `-disable_remote_update=true`；新增 `npc update-force`，可重新安装同版本的最新正式 Release。

### Changed

- 补齐 NPC Docker/配置文件文档，明确自定义 DNS、代理协议和本地出口绑定的边界。
- QUIC/KCP 使用显式本地地址时复用同一套连接生命周期和超时处理，不改变空配置的默认行为。
- SOCKS5 UDP ASSOCIATE 改为共享 UDP 监听与会话注册，支持多来源绑定、队列保护、空闲回收、断线回收和目标访问控制；大于单个 MTU 的合法 SOCKS5 UDP 数据报不再被固定缓冲区截断。
- 隧道列表将配置、监听、客户端三种状态合并为紧凑状态组，表头支持悬浮查看完整字段名，窄屏继续使用卡片布局避免横向滚动。

## [1.1.29] - 2026-10-24

### Added

- HTTP 正向代理与 SOCKS5 在 Web 面板统一为混合代理，可在同一公网端口按需启用两种协议；旧规则继续兼容，编辑时可平滑迁移。
- 管理员新增「全局参数 → 服务端配置」页面，按功能分组维护 `nps.conf`，支持敏感字段脱敏、可选配置开关、原子保存和重启提示。
- Bridge 配置页与文档补齐 WebSocket/WSS、QUIC、IP 登记和日志轮转等配置项；升级时不会重新添加已关闭的可选配置。

- Web 隧道与域名规则支持 HTTP 200/TCP 后端健康检查，并将有效配置同步到兼容的新 NPC。
- TCP 隧道 API 返回 `AccessHost`、`AccessAddr`、`AccessAddress` 和 `AccessURL`，Host API 返回健康检查字段。
- 普通隧道和域名规则支持独立的上行/下行限速与当前速率采样，旧 JSON 数据默认按不限速兼容。

### Changed

- 资源新增、编辑、启停和删除后会刷新客户端健康检查配置；旧版 NPC 不接收新控制帧，继续使用原有配置。
- API 列表和单条查询始终返回 `UploadLimit`、`DownloadLimit`、`UploadRate`、`DownloadRate`，并补齐 NPC 配置文件和升级迁移说明。

### Fixed

- 修复首次启动 Web 管理面板时 Cookie 会话加密密钥长度错误导致服务端 panic 的问题。

## [1.1.28] - 2026-10-22

### Added

- 客户端列表展开详情安全显示 Basic 认证用户名和旧版客户端用户名；密码只显示是否已设置，不返回明文。
- 域名解析新增“跨域与兼容”开关说明，明确自动 CORS、兼容模式、OPTIONS 预检和 WebSocket 的实际行为。

### Changed

- 域名解析表单将 CORS 和兼容模式说明按开关分组展示，新增和编辑页面保持一致。

## [1.1.27] - 2026-10-22

### Fixed

- 修复 NPC 系统服务日志默认权限过严导致普通用户无法查看日志的问题；日志文件和轮转文件统一使用 `0644`，并为旧日志权限错误提供操作提示。
- 修复 GUI-NPC 未注册服务端远程升级处理器的问题；收到升级指令后可下载、校验、替换并自动重启。
- 修复 NPC 手动更新和服务端下发更新并发替换可执行文件的风险，并避免重复请求 GitHub Release 元数据。

### Changed

- Web 客户端列表中的升级按钮移入常驻操作列，避免窄屏或隐藏版本列时无法找到。
- 补齐 NPC 服务日志、批量重启菜单和客户端升级流程文档。

## [1.1.26] - 2026-10-22

### Changed

- 恢复 v1.1.24 的产品功能基线，保留客户端远程升级、连接日志分类和普通用户删除自有客户端等能力。
- 恢复 v1.1.23 发布流水线：master 推送触发 CI、文档和 Docker 测试构建，Docker 同时更新 `latest` 与不可变 SHA 标签；正式版本标签构建跨平台 Release 和版本号镜像。

## [1.1.25] - 2026-10-22

### Changed

- 日常推送不再自动触发流水线；正式版本标签统一触发 CI、文档部署和 Release。
- 正式 Release 的 Docker 多架构构建同时推送版本号标签和 `latest`，不再需要额外的镜像晋升任务。
- Release 页面正文自动提取本文件的当前版本记录，并保留 GitHub 自动生成的变更摘要。

## [1.1.24] - 2026-10-21

### Added

- 普通用户可从客户端列表删除自己名下的客户端。
- 删除操作会同步清理该客户端的隧道、Host 域名规则和在线连接，并在归属变更竞态下再次校验所有权。
- master Docker 构建只发布 `sha-<短提交号>` 测试标签；正式 Release 同时发布版本号标签和 `latest` 稳定标签。

### Security

- 旧版按客户端登录的会话不能获得自助删除权限；管理员仍可删除任意客户端。

## [1.1.23] - 2026-10-21

### Added

- 管理面板管理员可对在线且支持远程升级的 NPC 下发升级指令；客户端在后台下载并校验 GitHub Release 后替换自身并自动重启。
- 升级操作遵循 NPC 服务账户权限，不尝试提权；安装目录不可写或下载校验失败时会记录错误并保持当前进程运行。

### Changed

- 首次启用远程升级要求客户端至少手动升级到 v1.1.23，旧客户端无法识别服务端升级信号。

## [1.1.22] - 2026-10-15

### Release

- 修复 Bridge 连接、代理认证和更新包校验等兼容性问题。

## [1.1.21] - 2026-10-12

### Fixed

- Fixed CAPTCHA routes when the Web panel is mounted under `web_base_url` behind a reverse proxy.
- Resolved relative Web panel TLS certificate paths from the NPS run directory for system-service launches.
- Made SOCKS5 UDP `BND.ADDR` prefer the public listener address used by the client, with validated HTTPS fallback IP discovery.
- Made the server updater restart an installed NPS service after a successful binary replacement.

## [1.1.20] - 2026-09-22

### Changed

- Persisted resource-topology shortcut keys as authenticated encrypted ciphertext so authorized accounts can view and reopen them after refreshing the console.
- Moved administrator API token generation, rotation, and revocation controls into the API Token status column; the Actions column now contains only account state, edit, and delete controls.
- Narrowed user-list client and tunnel count columns for compact three-digit values.

## [1.1.19] - 2026-09-22

### Added

- Added self-service ordinary-user API token generation, rotation, status, and revocation.
- Added administrator token status/revocation controls without exposing token plaintext.
- Added scoped, read-only resource topology shortcut keys for administrators and ordinary users.
- Documented API integration and unattended dashboard access in the Web API guides.

## [1.1.18] - 2026-09-21

### Added

- Added a configurable resource-topology refresh interval for administrator and user dashboards. The default is 60 seconds, with a browser-local setting from 5 to 3600 seconds.

## [1.1.17] - 2026-09-21

### Fixed

- Added retries for Linux GUI release dependency downloads and Wails builds so transient network failures do not skip the formal Release.
- Synchronized GUI installer metadata to `1.1.17`.

## [1.1.16] - 2026-09-21

### Added

- Added administrator operation audit logs for login, user, client, tunnel, Host, and global configuration changes. The local JSONL journal excludes passwords, API tokens, certificate keys, and proxied request bodies.
- Added scoped per-user API tokens with Bearer authentication. Tokens are shown only once and become invalid when the user is disabled or expired.
- Added Host path rewriting, response-header changes, redirects, automatic CORS, and compatibility mode.

### Fixed

- Protected HTTP framing headers while rewriting raw Host responses so response-body chunking cannot be corrupted by optional header rules.

## [1.1.15] - 2026-09-20

### Fixed

- Fixed MUX remote-close handling that discarded queued trailing frames. HTTP/1.0 Host responses without `Content-Length`, chunked responses, and TCP streams now drain buffered data before EOF.
- Added a bounded 30-second cleanup for peer-closed streams that are never read; normal streams are released immediately after their queued data is consumed.

## [1.1.14] - 2026-09-20

### Changed

- Rebuilt the resource topology page from the supplied user-dashboard prototype while retaining live, account-scoped NPS data.
- The dashboard now opens the topology page in a separate tab; the page keeps global authentication and removes user switching.

## [1.1.13] - 2026-09-20

### Added

- Added a standalone, account-scoped resource topology view for clients, tunnels, and domain hosts.
- The dashboard now links to the live view, which refreshes operational data without persisting metric snapshots.

### Changed

- Direct topology access reuses management-console authentication and never returns credentials, certificate paths, or per-resource authentication settings.

## [1.1.12] - 2026-09-19

### Changed

- Corrected directional traffic and quota accounting across proxy modes.
- Clarified tunnel configuration/listener/client states and added active TCP connection counts.
- Live traffic inspection now shows complete request and response headers for authorized management users.

## [1.1.11] - 2026-09-19

### 实时请求调试

- 隧道和域名规则新增临时实时调试面板，显示来源地址、监听地址、实际后端、请求与响应元数据。
- HTTP(S) 域名代理在 NPS 可见明文时支持实时文本请求体和响应体预览，JSON 自动格式化；文件和二进制内容不显示正文。
- 调试采样采用有界内存队列与非阻塞发布策略，面板消费慢或断开不会等待、阻塞或影响真实代理转发。

## [1.1.10] - 2026-09-10

- 修复 Linux NPC 注册 systemd/SysV 系统服务时引用临时解压路径的问题。
- 防止从 `/usr/bin/npc` 重复安装时自覆盖二进制。
- 统一命令行和交互式服务注册的 Linux 服务模板与错误处理。

## [1.1.9] - 2026-09-09

### Host 反向代理稳定性

- 修复客户端请求使用 `Connection: close` 时，Host 反向代理未等待后端响应完成就关闭连接，导致分块或压缩响应被截断。
- 增加分块响应终止块和客户端半关闭连接的回归测试，保留有限响应与 SSE 的原有清理行为。

## [1.1.8] - 2026-09-04

### 用户资源与有效期

- 管理员可为用户设置最大客户端数量；普通用户可在配额内自助创建客户端，名下隧道继续共享用户隧道配额。
- 客户端到期时间不得晚于所属用户到期时间；留空时跟随用户，用户未设置到期时间时客户端可独立设置或永不过期。
- 客户端新增/编辑支持 Basic 认证、压缩、加密和访问控制，编辑保存统一经过配额与有效期校验。

### 控制台与品牌

- 统一客户端、用户和隧道表单的到期控件、配额提示及浏览器自动填充策略，透明 NPS Logo 接入登录页、控制台和文档站。
- 后台顶栏显示当前服务端版本，并在检测到更高的正式 Release 时提示更新。

## [1.1.7] - 2026-09-03

### 稳定性修复

- 修复控制台快速连续切换菜单时的导航竞态，始终以最新请求更新内容，避免地址栏与页面错位。
- 新增和编辑隧道在写入配置或停止运行实例前严格校验代理模式，拒绝未知模式污染持久化数据。
- 修复通用新增隧道页面切换模式后返回链接仍指向旧列表的问题。

## [1.1.6] - 2026-09-02

### 发布整理

- 同步控制台 UI、平台泛域名与证书热更新改进，统一 NPS、NPC 和 GUI 发布元数据，准备 GitHub Release 与 Docker 版本标签发布。
- 控制台运行时移除 Bootstrap、Bootstrap Table、Popper 和 DataTables 静态资源，表格改用 ZUI 主题下的原生 NPS 表格适配器，保留原有服务端分页、排序与筛选接口。

## [1.1.5] - 2026-09-02

### 仪表盘与流式代理

- 仪表盘按管理员/普通用户权限隔离客户端、隧道、Host、流量和配额，新增客户端/隧道运行状态、NPS 代理速率、配额与健康告警、最后更新时间和 15 秒局部刷新。
- 修正当前代理连接、内存百分比和资源状态图表，修复菜单切换及全屏加载闪烁。
- Host SSE、长连接与 WebSocket 双向转发增加持续输出、客户端中断和资源释放回归保护。

### 控制台表单与平台域名

- 新增/编辑页统一为清新蓝色 ZUI 响应式表单，桌面端双列、移动端单列，长字段全宽并消除横向滚动。
- 平台泛域名的证书和私钥可同时留空，留空时明确作为仅 HTTP 域名；编辑隧道和 Host 时客户端名称与 ID 只读，服务端忽略篡改的客户端 ID。

## [1.1.4] - 2026-09-02

### 域名与证书

- 全局参数新增平台泛域名池：管理员可维护多个 `*.example.com` 及各自的证书、私钥路径，配置继续保存到 `conf/global.json`。
- 域名规则支持“自定义域名 / 平台域名”两种来源。平台子域名默认生成可修改的 8 位前缀，服务端强制校验前缀、唯一性、证书绑定和权限，旧 Host 保持兼容。
- 平台泛域名被 Host 使用后禁止删除或改名；更新证书路径会同步关联 Host，普通用户不会看到服务器证书路径。
- TLS 证书文件支持续期脚本原子替换：新连接自动采用有效的新证书；读取失败、文件不完整或证书私钥不匹配时保留最近一次有效证书，不重启服务也不主动断开已有连接。

### 管理面板与诊断

- 域名列表按协议展示 HTTP / HTTPS 访问链接，并新增规则诊断入口，可查看 Host、路径、协议命中的规则和选择的目标或不匹配原因。
- 客户端、隧道、用户、域名和全局参数的新增/编辑表单统一为响应式双列布局，长字段全宽，移动端收为单列。

### 文档与发布

- 新增平台泛域名、DNS 泛解析、证书托管/热更新和规则诊断文档，更新域名路由、全局参数、配置存储及功能索引。
- NPS/NPC/GUI 版本统一升级到 `1.1.4`，同步 macOS、Windows 和 Linux GUI 打包元数据。

## [1.1.3] - 2026-09-02

### Bridge 协议与兼容性

- 增加 Bridge 握手超时、HTTP 正向代理 CONNECT 鉴权、SOCKS5 认证协商、客户端本地地址上报和更新包校验逻辑。
- 保留多用户、客户端到期、流量统计和现代化管理面板，并兼容历史客户端传输配置。

### Web 管理面板

- 统一为面向运维的控制台视觉体系，支持浅色/深色主题、窄屏响应式布局、简体中文/English 和键盘可访问交互。
- 默认语言改为简体中文；登录页和管理页均可切换中英文。
- 修复 Bootstrap 下拉菜单缺少 Popper.js 导致语言菜单无法打开的问题。
- 客户端新增/编辑页恢复 `compress`（压缩）和 `crypt`（加密）传输选项。
- 补齐列表加载、空数据、错误提示、表单校验和操作反馈，并统一转义动态详情内容。

### 运行时可靠性与安全

- 客户端连接数配额改为原子预留，流量计量提供一致快照；HTTP、UDP、WebSocket 代理补强并发关闭和连接生命周期处理。
- 修复日志路径变量遮蔽，收紧配置、日志和安装目录权限，发布模板移除固定弱凭据；首次启动会轮换已知 `CHANGE_ME`/历史弱默认值。
- 随机凭据改用系统 CSPRNG，IP 白名单授权接口限制为同源访问并移除敏感凭据日志。

### 兼容性

- NPC 配置文件兼容历史别名：`server` 等价于 `server_addr`，`tp` 等价于 `conn_type`。

### 发布与更新

- 正式 Release 改为在全部构建完成后统一上传，并附带 SHA-256 校验文件；普通 `master` 构建保留为 14 天 Actions artifacts。
- CLI 和 GUI 更新器统一从 `ZiDuNet/nps` 获取严格的 `vX.Y.Z` Release，拒绝历史 `master` 等非版本标签，按发布资产下载并校验 SHA-256。
- 补齐 Linux ARM 通用包、Windows ARM64 CLI 包和 macOS `.app` 整包更新，Docker 镜像增加不可变提交标签。

## [1.1.2] - 2026-06-23

### 修复

- 修复现代化样式覆盖隧道新增/编辑页字段显隐的问题。
- 隧道表单按 TCP/UDP、HTTP 代理/SOCKS5、私密代理/P2P 和文件访问类型展示相应字段。
- 启动时同步嵌入模板，避免二进制升级后仍使用旧 `web/views` 文件。

### 构建

- 新增 `.dockerignore`，减少 Docker build context，排除 `.git`、`node_modules`、本地构建产物等无关文件。
- 优化 Dockerfile 分层，先缓存 `go.mod` / `go.sum` 依赖，再复制源码构建。
- Docker 多平台镜像改用 Go 交叉编译和 GitHub Actions 缓存，减少 QEMU 模拟构建开销。

## [1.1.1] - 2026-06-15

### 新增

- 新增独立用户体系，普通用户数据保存到 `conf/users.json`。
- 支持一个用户管理多个客户端。
- 支持用户级最大隧道数限制，普通隧道和 Host 域名规则统一计数。
- 支持用户到期自动停用，并断开/清理名下客户端运行资源。
- 新增用户管理文档、升级迁移文档和构建发布文档。

### 兼容

- 启动时自动将旧客户端 `WebUserName` / `WebPassword` 迁移为普通用户。
- 同名同密码合并，同名不同密码生成 `用户名_客户端ID`。
- 保留旧客户端登录方式兼容。

### 修复

- 修复 GUI 前端 `package.json` 带 BOM 导致 GitHub Actions 中 `yarn install --frozen-lockfile` 失败的问题。
- 清理 `wails.json` BOM 隐患。
- GUI 前端构建命令统一改为 Yarn，并在 CI 中固定 Yarn 1.22.22。

### 文档

- 重写快速开始、服务端配置、客户端配置、隧道模式、Docker、GUI、Web API 等核心文档。
- 更新 README 和 Docker Hub 说明。

## [1.1.0] - 2026-06-10

### 新增

- Web UI 现代化改造，支持明暗主题切换。
- 支持客户端到期时间。
- NPC 菜单新增更新客户端选项。
- NPS/NPC 菜单显示当前版本号。

### 修复

- 修复 HTTP/HTTPS/SOCKS5/P2P 代理连接资源释放问题。
- 修复 mux 连接池 goroutine 和内存泄漏问题。
- 修复登录验证码绕过问题。
- 修复客户端列表网速和连接数显示问题。
- 修复限速零值导致永久阻塞问题。

## [1.0.0] - 2026-05

- 设置 NPS `0.26.10` 核心版本基线。
- 修复流量统计。
- 重设计 Web UI。
- 新增 Docker Compose。

## [0.26.10] - 2024

- 基于原版 NPS 原始基线，当前项目仓库：[ZiDuNet/nps](https://github.com/ZiDuNet/nps)。

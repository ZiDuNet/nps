# NPS 1.1.61 升级说明

v1.1.61 修复一键部署脚本的服务名与客户端备注，没有数据库结构、Bridge 协议或
API 破坏性变更。

## 变更内容

- 一键部署注册的系统服务名不再退化成 `Npc`。此前 `npc install ... -service_name=npc-<id>`
  中的 `-service_name` 会被 Go 的 flag 解析规则忽略（解析在第一个非 flag 参数
  `install` 处停止），导致 unit 固定为 `Npc.service`；同一台机器部署第二个客户端
  时会覆盖第一个的服务。
- NPC 现在会额外扫描原始参数读取 `-service_name`，支持 `-service_name=x`、
  `-service_name x`、`--service_name=x` 三种写法，并校验服务名只包含字母、数字与
  `- _ . @`，长度不超过 64。
- 一键脚本安装后校验 unit 文件存在、`systemctl is-active` 为 `active`，失败时打印
  安装日志并提示 `journalctl -u <服务名> -n 50`；检测到旧版遗留的 `Npc.service`
  时给出清理提示。
- 自动部署创建的客户端备注始终保留主机名：有部署备注为 `🔴备注_主机名`，没有备注
  为 `🔴主机名`；备注过长时先压缩备注，不再把主机名截断。

## 升级方式

1. 服务端按常规方式升级（面板「版本与升级」或替换二进制后重启）。
2. 需要一键部署的机器重新执行新的部署脚本；已部署的机器不需要重新安装，但服务名
   仍是旧脚本注册的 `Npc.service`，可手动改为 `npc-<客户端ID>.service` 或保持原样。

## 兼容性

- Bridge 握手、NPC 控制消息、`/api/v1`、MCP、CLI、Skill 与 SQLite schema 均不变。
- NPC 只需在重新部署或手动升级后获得新的服务名解析逻辑；旧 NPC 继续正常连接。
- 无数据迁移；回滚到 1.1.60 不影响已有客户端与服务。

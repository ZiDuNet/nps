# NPS 1.1.57 升级说明

v1.1.57 新增「批量部署」：在面板生成一条命令，目标 Linux 主机以 root 执行后，
会自动创建客户端、按机器架构下载 NPC 并安装为系统服务。

## 新增功能

### 批量部署入口

「接入与安全」新增第 4 个 Tab「批量部署」，位于「访问凭证」「登录设备」「Agent 接入」之后。

1. 点击「新建部署码」，可填写：
   - **客户端备注**：部署成功后新建客户端的备注；留空时使用目标机器的主机名。
   - **有效期**：留空表示长期有效，到期后命令立即失效。
   - **使用次数上限**：`0` 表示不限；每次成功部署计一次。
2. 创建后得到一条命令：

   ```bash
   curl -fsSL https://<面板地址>/deploy/npsd_xxxxxxxx.sh | sudo bash
   ```

3. 列表会显示备注、状态（有效 / 已过期 / 已吊销 / 已用完）、已用次数、创建时间、
   到期时间和最近使用时间；可随时复制命令或吊销。

部署码使用 32 字节随机值，数据库中只保存 SHA-256 摘要；同时保存一份 AES-GCM 密文，
仅用于账号本人在面板中再次查看。吊销立即生效。

### 安装脚本行为

脚本按目标机器实际情况自动选择：

| 步骤 | 行为 |
| --- | --- |
| 权限 | 要求 root（`sudo`）；缺少 `curl`/`tar` 时直接提示 |
| 架构 | 识别 `x86_64`、`aarch64/arm64`、`armv7l`、`armv6l`、`armv5`、`i386`、`mips*` 等并选择对应 Release 资产 |
| 下载 | 优先 GitHub Release `latest`；失败时依次尝试 `ghproxy.cn`、`mirror.ghproxy.com`；可用 `NPS_NPC_URL` 指定自定义地址 |
| 领取配置 | 下载成功后才调用 `/deploy/<code>/claim`，失败不会消耗使用次数或残留客户端 |
| 服务管理 | systemd → OpenWrt procd → OpenRC → sysv / nohup 依次降级 |
| 服务名 | `npc-<客户端ID>`，同一台机器可并存多个不同 VKey 的实例 |
| 日志 | `/var/log/npc-<客户端ID>.log` |

脚本只在领取配置时向服务端提交主机名、系统和架构，用于命名和审计；
不会上传其它信息。

### 全局开关

「服务端配置 → 用户与资源权限」新增「允许批量部署」，默认开启。
关闭后：

- 面板「批量部署」Tab 显示关闭提示，新建按钮不可用；
- 既有部署码的脚本地址和领取接口立即返回不可用。

### 权限与配额

- 普通用户只能管理自己的部署码；通过部署码创建的客户端归属该用户，并受用户客户端配额、
  账号到期时间约束。
- 管理员创建的部署码产生**未分配**客户端（与管理员手动创建客户端一致）。
- 部署动作写入审计：`deploy_code.create`、`deploy_code.revoke`、`deploy_code.claim`。
  审计记录部署码 ID、主机名、来源 IP 与架构，**不记录部署码本身**。

## 升级前

1. 备份整个 `conf` 目录；运行中的 SQLite 需连同 `nps.db-wal` 一起备份。
2. 1.1.57 不修改 Bridge 握手、NPC 控制消息或代理协议，现有 NPC 无需升级。

## 升级方式

### 面板一键升级（推荐）

点击顶栏版本徽标 →「立即升级」。

### 菜单升级

```bash
./nps -server
# 选择 [3] 更新 NPS
```

### 手动替换

```bash
cd /tmp
curl -fL -o nps157.tar.gz \
  https://github.com/ZiDuNet/nps/releases/download/v1.1.57/linux_amd64_server.tar.gz
tar -xzf nps157.tar.gz

TARGET=$(systemctl cat Nps | sed -n 's/^ExecStart=//p' | awk '{print $1}')
sudo systemctl stop Nps
sudo cp -a "$TARGET" "$TARGET.pre-1.1.57"
sudo install -m 0755 ./nps "$TARGET"
sudo systemctl start Nps
```

## 升级后检查

1. `./nps -version`、面板 `GET /api/v1/` 显示 `1.1.57`。
2. 打开「接入与安全 → 批量部署」，新建一个部署码，在测试 Linux 主机执行命令。
3. 确认面板「客户端」出现对应主机，备注/主机名正确，服务名形如 `npc-<ID>`。
4. 吊销部署码后，再次执行同一命令应返回不可用。

## 失败与回滚

- 脚本下载失败：不会领取配置，也不会消耗使用次数；可重试或设置 `NPS_NPC_URL`。
- 服务启动失败：systemd 下用 `journalctl -u npc-<ID>` 排查；其余环境查看
  `/var/log/npc-<ID>.log`。
- 回滚服务端：直接替换回旧二进制即可。部署码保存在 SQLite 通用实体表的新类型
  `deploy_code` 中，旧版本不会读取，但也不会损坏现有数据。

## 兼容性

- 新增公开端点 `GET /deploy/<code>.sh`、`POST /deploy/<code>/claim`，以及账号内接口
  `GET /user/deploycodelist`、`POST /user/deploycodecreate`、`POST /user/deploycoderevoke`。
- `/api/v1`、MCP、CLI 与 Skill 不变。
- SQLite 不需要结构迁移：部署码写入通用实体表，新增实体类型 `deploy_code`。
- 1.1.49 至 1.1.56 的配置与数据可直接升级。

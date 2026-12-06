# NPS <sub>v1.1.60</sub>

[![](https://img.shields.io/github/v/release/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/releases)
[![](https://img.shields.io/github/stars/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/stargazers)
[![](https://img.shields.io/github/forks/ZiDuNet/nps.svg)](https://github.com/ZiDuNet/nps/network/members)
[![](https://img.shields.io/docker/pulls/wushuo98/nps.svg)](https://hub.docker.com/r/wushuo98/nps)

NPS is a lightweight, high-performance **intranet penetration** proxy server supporting **TCP/UDP forwarding, HTTP(S) reverse proxy, HTTP/SOCKS mixed proxy and P2P tunneling**, with a modern web management panel.

Administrators can create users and assign multiple clients to one user; ordinary users can create clients within their administrator-defined quota. Client expiry cannot exceed the owning user expiry, and a blank client expiry follows the user.

## Screenshots

| Login | IP registration |
| :---: | :---: |
| ![NPS login page](docs/assets/screenshots/login.jpg) | ![IP registration page](docs/assets/screenshots/ip-register.jpg) |
| **Dashboard** | **Login security** |
| ![Management dashboard](docs/assets/screenshots/dashboard.jpg) | ![Login security settings](docs/assets/screenshots/security.jpg) |
| **Client editing** | **Domain reverse proxy editing** |
| ![Client editing page](docs/assets/screenshots/client-edit.jpg) | ![Domain reverse proxy editing page](docs/assets/screenshots/host-edit.jpg) |

## Features

- 🚀 **Comprehensive Protocols** — TCP, UDP, HTTP(S), SOCKS5, P2P, Secret, File access
- 🖥️ **Cross-platform** — Linux / Windows / macOS / ARM / Synology, with one-click system service installation
- 🎨 **Web UI** — Operations-focused console with a persistent top bar, light/dark theme, responsive layout, Chinese/English localization, keyboard-friendly controls, and real-time traffic monitoring. Global settings use focused tabs, while server configuration separates SQLite business settings from the dedicated `nps.conf` startup tab and marks each field with its source and apply mode.
- 👥 **User Management** — One user can manage multiple clients, with user-level tunnel quotas and expiration
- **Account sign-in** — Username or linked-email login, optional client-scoped VKey login, and email password recovery while registration is open; recovery revokes previous browser sessions
- **Audit and connection journals** — The console reads the latest 2,000 records from each file with user isolation; administrators can prune older records by retention days without changing the existing history-query APIs
- 🔒 **Security** — Random password on first start, IP whitelist/blacklist, CAPTCHA, login PoW, administrator TOTP, remembered-device management, and rate limiting
- 🗄️ **SQLite storage** — Transactional clients, users, tunnels, hosts, global settings and runtime business configuration in `conf/nps.db`; stop the service before copying the full `conf` directory, including WAL and SHM. See [SQLite storage and upgrade](docs/server/sqlite-storage.md)
- 🌐 **Domain Proxy** — Custom headers, URL routing, platform wildcard domain pools, route diagnostics, auto HTTPS and certificate hot reload
- 🔐 **TLS Encryption** — TLS encrypted communication between client and server
- 📦 **Docker** — Multi-arch images (amd64/arm/arm64), one-command deployment
- 🐮 **飞牛 fnOS NPC** — 原生 FPK 客户端包，自动释放并可编辑完整 `npc.conf`；同机支持多个独立 VKey，不提供额外 Web 管理页
- 🔌 **Open API** — Versioned `/api/v1` for clients, tunnels, hosts, users, global settings and audit, with administrator signatures and scoped user tokens
- 💻 **GUI Client** — Wails-based desktop client for Windows/macOS/Linux desktop environments
- ⬆️ **Client maintenance** — Staged downloads and verification, actual service-path updates, GUI connection recovery, and progress/reconnection confirmation; see [update behavior and migration limits](docs/client-update.md)
- 🚢 **Bulk deploy** — Generate a deploy code and install NPC on a fresh Linux host with one `curl … | sudo bash` command; architecture is detected automatically, downloads fall back to mirrors, and systemd/OpenRC/procd/sysv/nohup are supported

## Quick Start

### Server

```bash
# Run directly
./nps

# Install as system service
./nps install
nps start

# Docker
docker run -d --name nps \
  -p 80:80 -p 443:443 \
  -p 8024:8024 -p 8025:8025 \
  -p 127.0.0.1:8081:8081 \
  -e NPS_WEB_IP=0.0.0.0 \
  -v /opt/nps/conf:/conf \
  wushuo98/nps
```

New installations bind the panel to loopback. For the Docker example above, open `http://127.0.0.1:8081` on the host or put an HTTPS reverse proxy in front of the loopback port. The username is `admin`, and a random password is printed in the terminal on first launch. Known `CHANGE_ME` and historical weak template values are rotated automatically; explicit custom or empty values are preserved (except the historical shared `public_vkey=123`, which is disabled).

`conf/nps.db` is the authoritative business-data store. A fresh install with v1.1.52 initializes SQLite and a slim `nps.conf`; it does not run a migration or write a migration archive. To upgrade a legacy JSON deployment, stop NPS, back up the full `conf` directory, then start v1.1.52 normally. It creates and verifies an archive in `conf/backups/` before importing. The published v1.1.49, v1.1.50 and v1.1.51 releases still require the manual gateway for a first JSON import. See [SQLite storage and upgrade](docs/server/sqlite-storage.md).

<details>
<summary>📋 Port Reference</summary>

| Port | Purpose |
|------|---------|
| 80 | HTTP reverse proxy |
| 443 | HTTPS reverse proxy |
| 8024 | Bridge TCP (client connections) |
| 8025 | Bridge TLS (encrypted connections) |
| 8081 | Web management panel |

</details>

### Client

```bash
# Interactive mode (recommended)
./npc

# Command line
./npc -server=<IP>:8024 -vkey=<key>

# TLS mode (recommended: a trusted CA certificate matching the server hostname)
./npc -server=<IP>:8025 -vkey=<key> -tls_enable=true

# Private CAs and temporary self-signed certificates can provide a CA or pin
./npc -server=<IP>:8025 -vkey=<key> -tls_enable=true \
  -tls_ca_file=/path/to/ca.pem -tls_server_name=nps.example.com
./npc -server=<IP>:8025 -vkey=<key> -tls_enable=true \
  -tls_fingerprint=<SHA-256 fingerprint>

# Docker
docker run -d --name npc \
  wushuo98/npc -server=<IP>:8024 -vkey=<key>
```

> 💡 **Recommended**: Delete the `conf` folder under the npc directory to use config-free mode. All settings are managed via the server's web panel.

The Bridge supports TCP, KCP, WebSocket, WebSocket over TLS (WS/WSS), and QUIC; optional KCP, WS, WSS, and QUIC listeners use separate ports. TLS Bridge uses its own TLS port. QUIC Bridge is an encrypted UDP Bridge entry point, not a browser-facing HTTP/3 domain reverse proxy. Reusing one TCP port for Bridge, HTTP(S), and the management panel is limited to the existing protocol-routing mode.
TLS clients verify certificates by default. Use `-tls_ca_file` and `-tls_server_name` for a CA-backed certificate; do not enable `-tls_insecure_skip_verify=true` in production.

## Tunnel Modes

| Mode | Description | Use Cases |
|------|-------------|-----------|
| **TCP** | TCP port forwarding with load balancing | SSH, Remote Desktop, Databases |
| **UDP** | UDP port forwarding | DNS, Gaming, VoIP |
| **HTTP(S)** | Domain-based reverse proxy | WeChat dev, Web apps |
| **HTTP / SOCKS mixed proxy** | HTTP forward proxy and SOCKS5 on one public port | Browser proxy and full intranet access |
| **P2P** | Peer-to-peer penetration | Direct device connection |
| **Secret** | Private proxy | Secure temporary connections |
| **File** | Intranet file access | File browsing & download |

## Project Structure

```
nps/
├── cmd/
│   ├── nps/           # Server entry point
│   ├── npc/           # Client entry point
│   └── npc/npc-gui/   # Wails GUI client
├── bridge/            # Bridge layer (connection mgmt, tunnel mux)
├── server/            # Server core (proxy mode implementations)
├── client/            # Client core
├── lib/               # Shared libraries
│   ├── file/          # Data models + SQLite/JSON migration
│   ├── conn/          # Connection protocol
│   ├── nps_mux/       # Multiplexing library
│   ├── rate/          # Rate limiter
│   └── crypt/         # TLS certificate management
├── web/               # Web panel (Beego)
├── conf/              # Startup config + SQLite data
├── docs/              # Documentation site (VuePress)
├── build.sh           # Cross-platform build script
├── Makefile           # Build / test / CI
└── Dockerfile.*       # Docker builds
```

## Build from Source

Requires Go 1.26+

```bash
# Quick build
go build ./cmd/nps       # Server
go build ./cmd/npc       # Client

# Makefile (recommended)
make build                 # Build nps + npc
make test                  # Test with race detection & coverage
make lint                  # golangci-lint

# Cross compile
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" ./cmd/nps
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" ./cmd/npc

# GUI client (requires Wails 3)
cd cmd/npc/npc-gui
wails3 build --tags npcgui
```

## Docker

### Docker Hub

- **Server**: [wushuo98/nps](https://hub.docker.com/r/wushuo98/nps)
- **Client**: [wushuo98/npc](https://hub.docker.com/r/wushuo98/npc)

### docker-compose

```bash
git clone https://github.com/ZiDuNet/nps.git
cd nps
docker-compose up -d
```

## Documentation

- 📖 [Full Documentation](docs/README.md)
- 📦 [Installation](docs/install.md)
- 🚀 [Getting Started](docs/start.md)
- ▶️ [Command Reference](docs/run.md)
- 👥 [User Management](docs/user.md)
- 🧭 [In-App Usage Guide Configuration](docs/usage-guide.md)
- ⚙️ [Server Configuration Reference](docs/server/server_config.md)
- 📱 [Client Usage](docs/client/use.md)
- 🧾 [NPC Configuration File Reference](docs/client/config-file.md)
- 🔧 [Tunnel Details](docs/tunnel.md)
- 🐳 [Docker Deployment](docs/docker.md)
- 🖥️ [GUI Client](docs/gui.md)
- 🌐 [Platform Domains & Certificate Reload](docs/extend/platform-domain.md)
- 🔌 [External API v1](docs/api.md)
- 🔐 [API Authentication & Compatibility](docs/extend/api.md)
- 🧾 [Historical Web API](docs/extend/webapi.md)
- ⬆️ [Migration Guide](docs/migrate.md)

## Changelog

See [CHANGELOG.md](CHANGELOG.md) for full history.

### Recent

- **v1.1.60** (2026-12-07) - Added administrator announcements and a message center. Admins publish notices under System → Announcements using a list plus modal editor, with pinning, active windows, per-user targeting, bilingual content and Markdown. Users see a queued dialog after sign-in where Close only mutes the current session and Mark read persists to the server. A bell in the navbar shows the unread count and the panel splits unread from history; read announcements stay reviewable and the dashboard announcement card is gone. Also fixes a batch of settings-page bugs: an undefined `localText` on the registration page, dropdown and password changes not being detected so saving reported no changes, and boolean keys such as `allow_user_vkey_login` being rendered as empty password boxes with unset values shown blank. Saving an unchanged server-config, certificate or PoW page is now a no-op that reports no change without writing storage or audit records. Bridge protocol, NPC, `/api/v1`, MCP, CLI, Skill and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.60.md).
- **v1.1.59** (2026-12-04) - UI and documentation fixes for the file-access release. The file-access list note now stacks above the table instead of squeezing it, and `alert-info` follows the theme colours so it stays readable in dark mode. The client list shows the full `YYYY-MM-DD HH:mm` created time in a compact column, and the version chip is a lightweight label whose refresh icon only appears on hover. Docs now state that file-access credentials and permissions live in the server's SQLite tunnel record and are pushed over `FILE_TASKS`; the `auth` / `allow_*` keys in `npc.conf` apply only to client-side publishing. Bridge, NPC protocol, `/api/v1`, MCP, CLI, Skill and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.59.md).
- **v1.1.58** (2026-12-04) - Reworked file access: directories can now be published straight from the Web panel and are pushed to NPC over the new `FILE_TASKS` control message (requires configuration delivery and NPC 1.1.58+; older clients keep using `npc.conf`). The bundled browser gained breadcrumbs, sorting, search, size/modified columns and a 5000-entry cap, with optional Basic authentication and per-directory view/upload/delete/rename permissions enforced by the NPC (read-only by default). Mutations require a page-issued CSRF token and every path is normalised and confined to the root, rejecting traversal, backslashes, NUL bytes and out-of-root symlinks. Also adds client batch delete, client created/last-offline columns, a user registration column, and `🔴`-prefixed auto-deployed client names. Bridge, existing NPC messages, `/api/v1` fields and SQLite schema are compatible. See the [upgrade notes](docs/upgrade-1.1.58.md).

Older releases are listed in [CHANGELOG.md](CHANGELOG.md). Per-version upgrade steps and their impact live in the [upgrade index](docs/upgrade/index.md).

## Contributing

Issues and Pull Requests are welcome!

1. Fork the repo
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

[GPL-3.0](LICENSE)

## Acknowledgments

Based on the original NPS project. Current project repository: [ZiDuNet/nps](https://github.com/ZiDuNet/nps).

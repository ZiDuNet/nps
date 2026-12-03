# NPS <sub>v1.1.59</sub>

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

- **v1.1.59** (2026-12-04) - UI and documentation fixes for the file-access release. The file-access list note now stacks above the table instead of squeezing it, and `alert-info` follows the theme colours so it stays readable in dark mode. The client list shows the full `YYYY-MM-DD HH:mm` created time in a compact column, and the version chip is a lightweight label whose refresh icon only appears on hover. Docs now state that file-access credentials and permissions live in the server's SQLite tunnel record and are pushed over `FILE_TASKS`; the `auth` / `allow_*` keys in `npc.conf` apply only to client-side publishing. Bridge, NPC protocol, `/api/v1`, MCP, CLI, Skill and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.59.md).
- **v1.1.58** (2026-12-04) - Reworked file access: directories can now be published straight from the Web panel and are pushed to NPC over the new `FILE_TASKS` control message (requires configuration delivery and NPC 1.1.58+; older clients keep using `npc.conf`). The bundled browser gained breadcrumbs, sorting, search, size/modified columns and a 5000-entry cap, with optional Basic authentication and per-directory view/upload/delete/rename permissions enforced by the NPC (read-only by default). Mutations require a page-issued CSRF token and every path is normalised and confined to the root, rejecting traversal, backslashes, NUL bytes and out-of-root symlinks. Also adds client batch delete, client created/last-offline columns, a user registration column, and `🔴`-prefixed auto-deployed client names. Bridge, existing NPC messages, `/api/v1` fields and SQLite schema are compatible. See the [upgrade notes](docs/upgrade-1.1.58.md).
- **v1.1.57** (2026-12-03) - Added Bulk deploy under Access and security: create a deploy code and run one `curl -fsSL https://<panel>/deploy/<code>.sh | sudo bash` command on any Linux host. The script creates the client, detects the machine architecture, downloads the matching NPC asset and installs it as a system service. Downloads fall back to mirrors, and service management degrades from systemd to OpenRC, procd, sysv or nohup; services are named `npc-<clientID>` so several VKeys can coexist. Codes support expiry, usage limits and instant revocation, store only a SHA-256 digest plus an AES-GCM ciphertext for the owner, and are gated by a global switch. Bridge, NPC protocol, `/api/v1`, MCP, CLI, Skill and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.57.md).
- **v1.1.56** (2026-11-26) - Added an in-panel server upgrade: the topbar version chip opens a "Version and update" dialog showing the current and latest release, and administrators can upgrade directly. The server downloads the official asset, verifies its SHA-256, replaces the binary and re-execs in place, so the PID is preserved and neither systemd nor Docker needs extra restart handling. Windows, temporary builds and read-only directories are refused with an explicit reason; Docker is warned that the image itself is unchanged. Bridge, NPC protocol, `/api/v1` fields and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.56.md).
- **v1.1.55** (2026-11-26) - Fixed server menu updates reporting a false failure and rolling back: the post-update health check compared the freshly started service against the version of the old menu binary still running, so 1.1.52 installing 1.1.54 always failed with "new service version 1.1.54, expected 1.1.52" and restored the previous binary. The check now targets the release being installed. Bridge, NPC protocol, `/api/v1` fields and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.55.md).
- **v1.1.54** (2026-11-26) - `npsctl`, MCP and the bundled Skill now create domain reverse-proxy rules only on administrator-managed platform wildcards; custom domains stay a panel-only workflow. Added the read-only `GET /api/v1/platform-domains` endpoint so ordinary user tokens can discover the platform domain ID, plus a `nps_platform_domains` MCP tool and `npsctl platform-domains`. `npsctl` now checks GitHub once a day and silently self-updates after checksum verification, with failures never changing the exit code. Bridge, NPC protocol, existing API fields and SQLite schema are unchanged; the panel still supports both custom and platform domains. See the [upgrade notes](docs/upgrade-1.1.54.md).
- **v1.1.53** (2026-11-25) - Fixed Host reverse-proxy responses being cut off by the keep-alive idle deadline: chunked video streams, non-SSE long connections and large downloads no longer die after the 10s request idle window (15s with `Connection: close`). The idle window now starts only after the upstream response has been fully written back, and the global/server settings tabs keep their documented behaviour. Bridge, NPC protocol, API fields and SQLite schema are unchanged. See the [upgrade notes](docs/upgrade-1.1.53.md).
- **v1.1.52** (2026-11-22) - Legacy 1.1.47/1.1.48 JSON now migrates to SQLite automatically with a verified `conf/backups/` archive, while fresh installs and existing SQLite deployments avoid needless migration. Management/lifecycle commands no longer take the database lock before the service command runs. Menu updates replace the executable registered by the service. See the [upgrade notes](docs/upgrade-1.1.52.md).
- **v1.1.51** (2026-11-22) - Hardened `/api/v1` administrator authentication with HMAC-SHA256 request headers, timestamps, nonces and body signing; legacy MD5 query signing is disabled by default and has a narrow temporary migration allowlist. `npsctl` adds offset pagination, readable tables/selected TSV fields, JSON output, custom CA and timeout options. MCP/Skill access guidance now separates user-scoped credentials from global administrator credentials. See the [upgrade notes](docs/upgrade-1.1.51.md).
- **v1.1.50** (2026-11-21) - Restored release packaging after the `v1.1.49` build failed on Linux MIPS. SQLite registration is now server-only, so MIPS NPC clients remain available while unsupported MIPS servers leave the formal matrix. CI now verifies every published target before tagging. See the [upgrade notes](docs/upgrade-1.1.50.md).
- **v1.1.49** (2026-11-21) - Promoted SQLite to the authoritative business-data store with WAL, a single-process lock, transactional cascade deletes, runtime settings, guarded JSON migration, migration reports, and lossless `-export-json` rollback. Legacy JSON must first be normalized by the v1.1.49 gateway; invalid or unmarked data fails closed without creating a database. See the [SQLite upgrade notes](docs/upgrade-1.1.49.md).
- **v1.1.48** (2026-11-20) - Replaced session-bound login challenges with stateless `/auth/challenge` verification, fixing `login_expired` behind Nginx caching or multi-instance deployments. Added the `/mcp` Model Context Protocol server, the `npsctl` CLI, and a bundled NPS Skill distributed as a GitHub release asset. Renamed Account Management to Access & Security and added Agent integration guidance. Release assets now include per-platform `npsctl` binaries and `nps-skill.tar.gz`. See the [upgrade notes](docs/upgrade-1.1.48.md).
- **v1.1.47** (2026-11-17) - Fixed the fnOS pure-connection mode so it auto-reconnects after a bridge drop: the child process now exits per `auto_reconnection` and the manager recreates it every 5 seconds, and the embedded log view now shows newest entries first.
- **v1.1.46** (2026-11-17) - Added the fnOS (飞牛) native NPC FPK package (NPC-Pro) with an embedded settings page, quick-command/manual forms, direct `npc.conf` editing, multi-VKey sub-process management and rotated logs; FPK and Docker clients disable server-pushed self-update. Server-side config now hot-reloads the supported runtime subset, version checks are cached server-side, and persistent IDs are reclaimed after the last client/tunnel/host is removed. See the [upgrade notes](docs/upgrade-1.1.46.md).
- **v1.1.45** (2026-11-16) - Added linked-email login and password recovery while registration is open; fixed client-scoped VKey sign-in and audit initialization. The console reads the latest 2,000 journal records with admin-only retention cleanup. Restored user usage trends, added automatic expired-history cleanup and expanded the embedded guide. Old NPC remains compatible. See the [upgrade notes](docs/upgrade-1.1.45.md).
- **v1.1.44** (2026-11-10) - Completed login-stage, remembered-session and logout auditing with request IDs, browser/IP metadata and trusted ownership. Redesigned Audit and Connections to use the full content area, readable action names, diagnostic columns and copyable raw events. Old NPC and JSONL/API action codes remain compatible. See the [upgrade notes](docs/upgrade-1.1.44.md).

- **v1.1.43** (2026-11-10) - Improved mobile login, registration and IP registration without changing desktop glass styling; unified client selectors with owner context and online badges, compact traffic/rate readouts, and browser-only IPv4/IPv6 geolocation with bundled country flags. Includes cross-platform NPC update/restart recovery fixes and the refreshed Account Management page. See the [upgrade notes](docs/upgrade-1.1.43.md).

- **v1.1.42** (2026-11-06) - Added three-day remembered-device registration and individual revocation, in-app administrator TOTP management, a global Security tab with browser PoW compatibility guidance, and the unified Account Management page. Fixed fixed-topbar/page-header overlap, global-settings tab wrapping, and TCP live-connection counts on unlimited tunnels.

- **v1.1.41** (2026-11-06) - Added multi-instance NPC identity, persisted usage history with dashboard trends and scoped API access, complete forwarded-header and HTTP timeout controls, optional isolated backend connection reuse, and Bridge certificate hot reload. Fixed dashboard shortcut URLs and NPC service update paths.

- **v1.1.40** (2026-11-02) - Runtime-only NPC resources now use independent temporary IDs, preventing persistent JSON ID gaps; client, tunnel, host, and user tables add stable live-rate/connection sorting, and all list pages share 20/50/100/200 pagination.

- **v1.1.39** (2026-10-30) - Refined list identities, cascading owner/client filters, compact tunnel targets, and clearer domain and access actions. Client lists now keep both traffic directions visible, show remarks and owner context in centered two-line cells, and expose HTTP/HTTPS entry buttons without losing external-link cues.

- **v1.1.38** (2026-10-29) - Unified list-page toolbars and expanded client connection audit details with server-side addresses, Bridge channels, handshake stages, client versions, public/local address provenance, account state and expiry information. Added terminal-style raw JSON detail views, public-table migrations for login bans and IP registration, login-ban filtering and pagination, and fixed scoped server-configuration saves and response-card layout.

- **v1.1.37** (2026-10-29) - Added protocol-aware Bridge command discovery for TCP, TLS, KCP, WS, WSS, QUIC and HTTP/3, with compatible v2 quick commands and multi-protocol NPC/GUI support. Added shared user quotas, connection audit logs, an independent certificate settings page, stricter custom-domain certificate APIs, and a redesigned registration and administration experience.

- **v1.1.36** (2026-10-29) - Rebuilt self-registration around the independent user model with configurable client/tunnel quotas, expiry, CAPTCHA, rate limits and optional SMTP email verification. Added the administrator registration API, account-scoped IP registration management, configurable in-app usage documentation, a searchable/source-aware server configuration editor, and automatic default Geo data loading. Existing configuration, Bridge compatibility and NPC versions remain unchanged.

- **v1.1.35** (2026-10-28) - Fixed the blank API access page shown to ordinary users. Ordinary accounts can now open `/user/api` and manage their own token again, while administrative user-management, global-settings, and administrator-key endpoints remain protected. Added a regression test for the non-admin page/action allowlist and added login, IP registration, client editing, and domain reverse-proxy editing screenshots to the README.

- **v1.1.34** (2026-10-26) - Reworked list details and form layout: the host list drops the authentication column in favor of a lock icon beside the public entry, the expanded host and TCP tunnel details use compact grouped cards, and the platform wildcard input in global settings is single-column with a bounded width. Fixed the host add/edit form being blocked by browser validation when no health-check target was configured.

- **v1.1.33** (2026-10-26) - Deleting a client in the web console now sends a "registration removed" notice to online NPCs; new NPCs close that connection and stop reconnecting while older NPCs keep their previous behavior. Service-mode NPCs only stop the affected connection, and only stop the local NPC service (keeping its registration, without uninstalling) when the last connection in the process is removed. Fixed the MUX shutdown blocking/file-descriptor leak, missing CA certificates in Docker images, and unified the browser favicon.

- **v1.1.32** (2026-10-26) - Added the unified `/api/v1` external API covering clients, tunnels, hosts, users, global configuration, Geo data, IP registration, audit, status and topology; it uses administrator signatures or scoped user Bearer tokens, a uniform response envelope, JSON request bodies and bounded pagination. The never-released `/v1/auth/*` aliases were removed; legacy `/auth/*` and all existing management endpoints remain unchanged.

- **v1.1.31** (2026-10-26) - Enabled real TCP/UDP forwarding for Secret and P2P target types with datagram framing, added Secret fallback for P2P visitors, tunnel-level connection and traffic quotas, certificate upload/paste/validation, the API access page with reusable tokens, online GeoIP/Geosite updates, an expanded dashboard, and a modernized Bootstrap 5 web console; fixed config-file public-vkey registration and the P2P direct QUIC handshake panic.

- **v1.1.30** (2026-10-25) - Completed NPC custom DNS, outbound proxies (HTTP/HTTPS, SOCKS4/4a/5, and environment proxy settings), local source-IP binding, and remote-target forwarding; documented QUIC/KCP source binding while preserving compatibility with older clients and configuration files.

- **v1.1.29** (2026-10-24) - Added modern P2P with legacy-client compatibility, secure Bridge challenge-response, HTTP/3 domain proxy support, optional ACME certificates, GeoIP/Geosite ACL data, NTP clock sync, Secret fallback, server configuration maintenance, and Web-configured backend health checks and per-resource directional limits.

- **v1.1.28** (2026-10-22) - Added safe Basic/legacy client username visibility and clarified domain proxy CORS and compatibility settings in the Web UI.
- **v1.1.27** (2026-10-22) - Fixed NPC service log permissions and completed CLI/GUI/server-triggered update flows; release packages are checksum-verified before replacement.
- **v1.1.26** (2026-10-22) - Restored the v1.1.24 feature baseline and the v1.1.23 release pipeline; master builds publish latest plus immutable SHA Docker tags, while formal releases publish versioned images.
- **v1.1.25** (2026-10-22) - Release tags now run CI, docs deployment, Docker publishing, and GitHub Release together; release notes are taken from the changelog
- **v1.1.24** (2026-10-21) - Added self-service client deletion; Docker `latest` now tracks formal releases while master test images use SHA tags
- **v1.1.23** (2026-10-21) - Added administrator-triggered NPC remote updates from the client list; releases are verified before replacement and automatic restart

- **v1.1.22** (2026-10-15) - Release build for the latest upstream compatibility fixes
- **v1.1.21** (2026-10-12) - Fixed reverse-proxy CAPTCHA paths, service-mode TLS certificate paths, SOCKS5 UDP relay address selection, and automatic service restart after server updates
- **v1.1.20** (2026-09-22) - Persisted encrypted dashboard shortcut keys for authorized re-viewing and moved user API token controls into the status column
- **v1.1.19** (2026-09-22) - Added self-service user API tokens, revocation, and scoped read-only resource topology shortcut keys for administrators and users
- **v1.1.17** (2026-09-21) - Improved release reliability with retried Linux GUI dependency downloads and Wails builds
- **v1.1.16** (2026-09-21) - Added operation audit logs, scoped per-user API tokens, and modern Host proxy options with bounded response-header rewriting
- **v1.1.15** (2026-09-20) - Fixed MUX close handling so Host responses and TCP streams drain queued trailing data before release
- **v1.1.14** (2026-09-20) - Rebuilt the resource topology screen from the user-dashboard prototype and opened it in a new tab from the console
- **v1.1.13** (2026-09-20) - Added an account-scoped, live resource topology view for clients, tunnels, and domain hosts
- **v1.1.12** (2026-09-19) - Corrected directional traffic and quota accounting, clarified tunnel runtime state, and added active TCP connection counts
- **v1.1.10** (2026-09-10) - Fixed Linux NPC system-service installation to use a stable installed binary path
- **v1.1.9** (2026-09-09) - Prevented Host proxy responses from being truncated when clients close the HTTP request side
- **v1.1.8** (2026-09-04) - User client quotas, expiry-bound validation, self-service client settings, and transparent brand assets
- **v1.1.6** (2026-09-02) - Release metadata synchronized for the refreshed console UI, platform domains, certificate hot reload, and GitHub publishing
- **v1.1.5** (2026-09-02) - Scoped runtime dashboard, proxy rates, quota and health status, flicker-free refresh, and streaming regression fixes
- **v1.1.4** (2026-09-02) - Platform wildcard domain pools, resilient certificate reload, route diagnostics, and console form refresh
- **v1.1.3** (2026-09-01) - Release pipeline, updater compatibility, and console layout fixes
- **v1.1.2** (2026-06-23) - Stable tunnel form switching, Docker build cache optimization
- **v1.1.1** (2026-06-15) — User management, multi-client ownership, user tunnel limits
- **v1.1.0** (2026-06-10) — Web UI modernization, bug fixes, security hardening
- **v1.0.0** (2026-05) — Secondary development baseline, traffic stats fix, UI redesign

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

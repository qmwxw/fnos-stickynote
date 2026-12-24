<div align="center">

# StickyNote Personal

**No-login rich-text notes for personal use on fnOS NAS, with all data stored locally.**

A single Go binary serves the web UI and a native, key-free MCP endpoint, with generic attachments, full-text search, version history, trash, encrypted backup and verified restore.

[![License](https://img.shields.io/github/license/qmwxw/fnos-stickynote)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-fnOS%20%7C%20Linux%20%7C%20Docker-1d5ec4)](#deployment)

English · [简体中文](README.md)

[Features](#features) · [Deployment](#deployment) · [MCP](#mcp) · [Backup and restore](#backup-and-restore) · [Security boundary](#security-boundary) · [Build from source](#build-from-source)

</div>

---

## About

StickyNote Personal (`stickynote-personal`) is a fork of the upstream StickyNote project, licensed under AGPL-3.0-or-later. Original LICENSE, NOTICE and author attribution are preserved:

- Upstream: <https://github.com/yangzhenwei777/fnos-stickynote>
- Personal fork: <https://github.com/qmwxw/fnos-stickynote>

Differences from the official StickyNote package:

- Independent FPK identifier `stickynote-personal`, display name「个人笔记」, gateway prefix `/app/stickynote-personal` and default port `13390`. It coexists with the official app without sharing ports, directories or data.
- No login by default: opening the web UI or the fnOS desktop icon enters the personal notebook directly using a stable internal personal account. The original login/multi-user mode remains available with `PERSONAL_MODE=0`.
- Native Streamable HTTP MCP endpoint at `/mcp`, usable without tokens, API keys or authorization headers.
- Complete generic attachment management (documents, archives, text/source, audio/video, images) with matching backup/restore support.
- No standalone desktop client (no Windows/macOS/Wails build); the fnOS desktop icon is a web entry only.

## Features

| Area | Capabilities |
|---|---|
| **Writing** | WYSIWYG rich-text editor, task lists, tables with column widths/merges, images, links, formatting tools, slash commands, autosave |
| **Search & organize** | SQLite FTS5 full-text search, folder tree, tag management and ordering, trash |
| **History** | Snapshot before each save, automatic snapshots, read-only preview and one-click restore |
| **Sharing & export** | Read-only public share links, long-image PNG, Markdown and batch ZIP export; Markdown/HTML/TXT import |
| **Generic attachments** | PDF, Office, ZIP/7Z/RAR, TXT/MD/CSV/JSON, common source/config files, `.key` binary attachments, audio/video and images; unified SVG icons and attachment cards, independent download/more menu, unified preview center (images/PDF/text/Markdown/source/audio/video/DOCX/XLSX/PPTX/ZIP listing); multi-select, drag-and-drop, progress and retry; historical attachments compatible automatically |
| **Security & backup** | Per-note password encryption, folder access lock, scheduled encrypted WebDAV backups (`.snbak`), isolated verification and rollback-safe restore |
| **Personal mode** | No-login personal session, stable account resolution, compatibility with existing single-user databases; optional standard multi-user mode |
| **MCP** | 38 tools across notes/folders/tags/history/shares/trash/batch/quota/attachments, key-free, plus a visual management page |

## Deployment

### Option 1: fnOS FPK (primary delivery)

1. Obtain the personal FPK package (for example `stickynote-personal-v2.7.10-fnos-amd64.fpk`).
2. Open fnOS App Center → Manual install → upload the FPK.
3. Configure the app port (default `13390`) and network access settings (default Trusted Network mode; optionally custom trusted IP/CIDRs, allowed domains/origins, trusted reverse proxies and the fnOS mobile App trusted gateway WebView origin host) in the wizard, then wait for the app to start.
4. Click the「个人笔记」desktop icon:
   - Through the fnOS gateway at `/app/stickynote-personal` (including FN Connect domains such as `https://author.fnos.net` with gateway `Host: localhost`), no login, registration or MCP key is needed.
   - For the fnOS mobile App WebView using a gateway origin host with dynamic ports, enter the exact origin hostname from the real log (without port) in the app config; no per-port entries are required.
   - On the same LAN you can also open `http://<NAS_IP>:13390`.
   - VPN/Tailscale (`100.64.0.0/10`), private IPv6 ranges, and custom domains via an explicitly trusted reverse proxy all use the same personal notes and data.

Notes:

- Runs as the dedicated package user `stickynote-personal`; data lives in `${TRIM_PKGVAR}/data` (database, uploads, logs, temp directory and `.jwt_secret`).
- A legacy `${TRIM_PKGVAR}/upload` directory is reused when present so upgrades keep attachments in place; fresh installs use `${TRIM_PKGVAR}/data/upload`.
- Upgrades preserve the database, attachments and settings; the pre-upgrade script backs up the data directory first.
- The uninstall wizard offers "keep data" (recommended) or "delete all data"; only `stickynote-personal` directories are touched, never the official StickyNote data.
- `app/ui/config` sets `allUsers: true` for all fnOS users to see the gateway web entry. See the security boundary below.

### Option 2: Docker (fallback)

The repository includes `docker-compose.yaml` with an independent service/container `stickynote-personal`, port `13390` and `./data` volume:

```bash
docker compose up -d --build
```

Or build and run directly:

```bash
docker build -t stickynote-personal:2.7.10 .
docker run -d --name stickynote-personal \
  -p 13390:13390 \
  -v "$PWD/data:/app/data" \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  stickynote-personal:2.7.10
```

- Inside the container: `PERSONAL_MODE=1`, `PORT=13390`, `DATA_DIR=/app/data`; healthcheck hits `/api/health`.
- All state is under `/app/data` (SQLite, uploads, `.jwt_secret`).
- No public image is published by this repository; build locally or in a private registry and finish image/version verification before production use.

### Option 3: Standalone binary

```bash
make build
./release/2.7.10/sticky-note
```

Defaults: port `13390`, data directory `./data`, web directory `./www` (embedded at build time). Common environment variables:

| Variable | Default | Description |
|---|---|---|
| `PERSONAL_MODE` | enabled | Set to `0` / `false` / `off` to restore standard login/multi-user mode |
| `PORT` | `13390` | TCP listen port |
| `DATA_DIR` | `./data` | Data directory (SQLite, uploads, logs, temp, JWT secret) |
| `UPLOAD_DIR` | `$DATA_DIR/upload` | Upload directory (FPK reuses legacy dir when present) |
| `WEB_DIR` | `./www` | Frontend static assets |
| `JWT_SECRET` | generated | Generated on first start and persisted to `$DATA_DIR/.jwt_secret` (0600) |
| `UPLOAD_MAX_MB` | `30` | Per-file upload limit in MB |
| `PERSONAL_USER_ID` | auto | Explicit personal account ID |
| `PERSONAL_ALLOW_LOOPBACK` | off | Set to `1` to allow loopback access in personal mode (development/tests only) |
| `PERSONAL_NETWORK_MODE` / `PERSONAL_ACCESS_MODE` | `trusted` | `trusted` (default) or explicit `all` (allow all source IPs) |
| `PERSONAL_TRUSTED_CIDRS` / `LOCAL_AUTH_CIDRS` | empty | Extra trusted source IPs/CIDRs (IPv4/IPv6), appended to built-in trusted ranges |
| `PERSONAL_ALLOWED_ORIGINS` / `PERSONAL_ALLOWED_DOMAINS` | empty | Allowed domains, full origins or `*.subdomain` entries |
| `PERSONAL_TRUSTED_PROXIES` | empty | Explicit trusted reverse proxy IPs/CIDRs; forwarded headers are parsed only from these direct peers |
| `PERSONAL_TRUSTED_GATEWAY_ORIGINS` | empty | Exact hostnames (no scheme/port/wildcard) of trusted fnOS gateway WebView origins; applied only to HTTPS dynamic-port requests over the real Unix Socket gateway with this app's prefix and context header |
| `PERSONAL_NETWORK_CONFIG` | `$DATA_DIR/personal-network.json` | Persistent network config file path |
| `PERSONAL_DATA_DIR` | `$DATA_DIR` | Data directory used to locate the network config (normally unset) |

Per-user storage quota can be adjusted with `max_storage_mb_per_user` (default `1024` MB, `0` = unlimited).

## Network access control and configuration

Personal login-free mode is decoupled from network access control: blocked sources never fall back to the standard login page; the frontend shows an explicit reason and a "Retry" page instead. The default is **Trusted Network mode**; `all` mode is never enabled automatically.

### Access modes

| Mode | Behavior | Use case |
|---|---|---|
| `trusted` (default) | Allows built-in private/link-local/shared ranges, the real fnOS Unix Socket gateway, custom trusted IPs/CIDRs and explicitly trusted proxy sources; configure allowed domains/origins for custom hostnames | LAN, VPN, FN Connect, reverse proxy |
| `all` (explicit allow-all sources) | Skips source-IP filtering so any reachable IPv4/IPv6 client can create a personal session; Origin/CSRF/DNS-rebinding protections and the unforgeable gateway marker still apply | Complex multi-subnet/container networks that genuinely need open sources |

> Security warning for `all` mode: **anyone who can connect to the service may read and modify all notes and attachments.** Confirm outer network isolation/authentication first. It does not disable CSRF/Origin checks.

### Built-in trusted ranges and gateway behavior

- IPv4: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` (VPN/Tailscale/shared addressing).
- IPv6: `fc00::/7` (unique local), `fe80::/10` (link local).
- Loopback is denied by default; enable only via `PERSONAL_ALLOW_LOOPBACK=1` or `all` mode.
- The fnOS Unix Socket gateway (`app.sock`) is wrapped by a dedicated listener marker. It accepts browser-facing `Origin: https://author.fnos.net` with `Host: localhost` and `Sec-Fetch-Site: same-origin`, and honors `X-Forwarded-Proto`/`Host` on that channel. Ordinary TCP requests cannot spoof the marker or the same headers.
- fnOS mobile App WebView dynamic-port origin: configure exact trusted gateway WebView origin hostnames (e.g. `office.app.example.com`, no scheme/port) together with the app-context header and `/app/stickynote-personal` prefix check. The rule applies only to HTTPS requests over the real Unix Socket gateway, supports dynamic ports, never expands to other subdomains or ordinary TCP, and keeps CSRF/Origin protections intact. A gateway host may be shared by multiple apps; only trust gateway hosts you control.

### Configuring from the fnOS app UI (no SSH required)

Open fnOS App Center →「个人笔记」→ app settings/wizard:

- **App port**: default `13390`.
- **Network access mode**: Trusted Network (recommended) or Allow All Sources (caution).
- **Custom trusted IP/CIDR**: extra direct sources, e.g. `2001:db8:abcd::/48`, `198.51.100.0/24`.
- **Allowed domains or origins**: e.g. `notes.example.com,https://notes.example.org,*.home.example.net`; used for both global CORS and same-origin checks.
- **Trusted reverse proxy addresses/CIDRs**: e.g. `127.0.0.1,::1,172.18.0.0/16`. `X-Forwarded-For/Host/Proto` is parsed only when the direct peer matches; forwarded headers from untrusted peers are ignored and malformed chains are rejected.
- **fnOS mobile App / gateway WebView trusted origin host**: if the app log reports `cors-origin-mismatch` / `origin_mismatch` with `gateway=true`, `origin=https://<host>:<dynamic-port>`, `host=localhost` and the fnOS gateway `effective_host`, enter the exact hostname from `origin` (no scheme, port or path), e.g. `office.app.example.com`. Fixed and dynamic ports are supported without per-port entries. The field accepts exact hostnames only (no wildcards/scheme/port), is saved as `trusted_gateway_origins` in `personal-network.json`, and is preserved across upgrades. Do not enter wildcard domains such as `*.fnos.net` or untrusted hosts.
- On save the settings are validated and written atomically; invalid input never overwrites the old file. If the app is running, the config callback stops the old process and starts a new one to load the new settings.

### Config file, priority and persistence

- FPK path: `${TRIM_PKGVAR}/data/personal-network.json` (Docker/binary: `$DATA_DIR/personal-network.json`), mode `0600`:

```json
{
  "mode": "trusted",
  "trusted_cidrs": "100.64.0.0/10,2001:db8:abcd::/48",
  "allowed_origins": "notes.example.com,https://notes.example.org",
  "trusted_proxies": "127.0.0.1,::1",
  "trusted_gateway_origins": "",
  "allow_loopback": false
}
```

- Priority: explicit env (`PERSONAL_*` > `wizard_personal_*`) > persistent config file > built-in defaults. Global `TRUSTED_PROXIES` is appended as an explicit trusted proxy unless set to `none`. Env vars only override their own fields.
- The file is re-read on each request, so manual edits apply immediately; the fnOS wizard also restarts the service after saving. `upgrade_init` backs up `personal-network.json` alongside the database, uploads and `.jwt_secret` (retaining the latest 3 backups), and `upgrade_callback` / port-only `config_callback` never overwrite an existing network config.
- CLI helper:

```bash
sticky-note validate-personal-network /path/to/personal-network.json
sticky-note write-personal-network /path/to/personal-network.json \
  --mode trusted --trusted-cidrs "100.64.0.0/10,2001:db8::/32" \
  --allowed-origins "notes.example.com" --trusted-proxies "127.0.0.1" \
  --trusted-gateway-origins "office.app.example.com" --allow-loopback=false
```

### Multi-entry and multi-domain examples

- LAN IP: `http://192.168.1.10:13390` (allowed by default).
- VPN IP: `http://100.95.143.49:13390` (allowed by default via `100.64.0.0/10`) or custom IPv6 ranges.
- fnOS desktop / FN Connect: `https://author.fnos.net/app/stickynote-personal` (automatic over the real Unix Socket gateway).
- fnOS mobile App: enter the exact hostname from the log `origin` (e.g. `office.app.example.com`) in "trusted gateway WebView origin host"; dynamic ports are handled automatically. The rule never expands to other subdomains and does not affect LAN/VPN/MCP access.
- Custom domain/direct proxy: add the domain to allowed domains/origins and the proxy address to trusted proxies. A proxy on loopback or a Docker bridge must be explicitly added as a trusted proxy.
- Docker: mount the config at `/app/data/personal-network.json` (the `./data` volume persists it), or pass `PERSONAL_NETWORK_MODE`/`PERSONAL_TRUSTED_CIDRS`/`PERSONAL_ALLOWED_ORIGINS`/`PERSONAL_TRUSTED_PROXIES`/`PERSONAL_TRUSTED_GATEWAY_ORIGINS` via `docker-compose.yaml`.

### Frontend initialization and errors

- Opening the app automatically creates the personal session and enters the notes home; stale PWA precaches are cleaned after updates.
- On 401 the frontend attempts to rebuild the personal session. If it fails it navigates to the "personal session unavailable" page with the specific reason (network source not allowed, origin/domain rejected, multiple accounts, personal account unavailable, cannot connect to service, etc.) and a Retry button.
- The standard login/registration flow is used only when `PERSONAL_MODE=0` is explicitly set or the backend unambiguously returns `enabled=false` with no error.

## MCP

When personal mode is enabled, the native MCP endpoint is:

- LAN/VPN direct: `http://<NAS_IP>:13390/mcp` (VPN e.g. `http://100.95.143.49:13390/mcp`, source range must be allowed)
- fnOS gateway / FN Connect: `https://author.fnos.net/app/stickynote-personal/mcp`
- Custom domain/trusted reverse proxy: `https://notes.example.com/mcp` (add to allowed domains and trusted proxies)
- Docker network: `http://<container-or-host>:13390/mcp` (built-in RFC1918 and `100.64.0.0/10` trusted)

### Visual management page

Under system settings, the **MCP 服务** page (`/admin-mcp`, also reachable from the user menu and mobile menu; legacy `/admin/mcp` redirects) provides:

- **Real status**: running/disabled/standard-mode-unavailable, protocol version, server name/version, Streamable HTTP transport, key-free auth mode, and dynamic tool/read-only counts from the live registry.
- **Enable/disable and read-only mode**: enabled by default, persisted to the database and enforced by the backend. Disabled returns HTTP 403 `mcp_disabled`; read-only exposes only the 13 read-only tools and rejects write calls with JSON-RPC `-32003`.
- **Endpoints**: automatically discovered LAN IPs, VPN/CGNAT and IPv6 ULA addresses, current domain, fnOS gateway/FN Connect URL and custom domain; manual endpoints are a fallback only and never fabricate unseen addresses. One-click copy is included.
- **Client snippets**: copy-ready configurations for Codeg, Claude Code, Codex and Cursor.
- **Real connection test**: performs read-only JSON-RPC `initialize` and `tools/list` (in-process for the current endpoint, real HTTP POST for allowlisted targets) and validates JSON-RPC 2.0, protocol, server identity, capabilities and tool schemas instead of accepting HTTP 200 alone.
- **Tool catalog**: all 38 registered tools with Chinese descriptions, parameters, required flags, read-only/writable/destructive badges, search and 10 category filters.
- **Call records**: time, method/tool, result and duration, latest 500 entries, paginated and clearable; never stores note bodies, titles or sensitive attachment parameters.
- **Risk warning and network policy**: explicit notice that key-free MCP grants note/attachment read-write access and must not be publicly exposed, plus the active unified personal network policy summary.

Properties:

- Streamable HTTP (JSON-RPC 2.0 over HTTP POST); no `Authorization`, API key or shared secret.
- Uses the same stable personal account as the web UI; encryption, folder lock, quota, attachment ownership and trash rules all apply.
- Supports `initialize`, `notifications/initialized`, `ping`, `tools/list` and `tools/call`.

Example client configuration (field names vary by client):

```json
{
  "mcpServers": {
    "stickynote-personal": {
      "type": "http",
      "url": "http://192.168.1.10:13390/mcp"
    },
    "stickynote-vpn": {
      "type": "http",
      "url": "http://100.95.143.49:13390/mcp"
    },
    "stickynote-fnos": {
      "type": "http",
      "url": "https://author.fnos.net/app/stickynote-personal/mcp"
    }
  }
}
```

Configure these URLs in Codeg, Claude Code, Codex or any Streamable HTTP MCP client; no API key/token is required. Web and MCP share the same stable personal account and database.

Available tools (38 tools in 10 categories):

- Notes: `note_list`, `note_recent`, `note_get`, `note_create`, `note_update`, `note_append`, `note_move`, `note_pin`, `note_copy`, `note_search`
- Folders: `folder_list`, `folder_create`, `folder_update`, `folder_delete`
- Tags: `tag_list`, `tag_create`, `tag_rename`, `tag_move`, `tag_delete`
- History: `history_list`, `history_get`, `history_restore`
- Shares: `share_list`, `share_create`, `share_revoke`
- Trash: `trash_list`, `note_trash`, `note_restore`, `note_delete_permanent`, `trash_empty`
- Batch: `note_batch_delete`, `note_batch_move`
- Quota: `quota_get`
- Attachments: `attachment_list`, `attachment_download`, `attachment_upload`, `attachment_link`, `attachment_delete`

Read-only mode exposes 13 read-only tools; the backend still validates calls against the full registry and rejects write tools.

Limits and behavior:

- Arguments are validated strictly against each tool's schema (required fields, types, enums, lengths, pagination bounds); unknown fields are rejected.
- Updates, appends, history restore, batch operations and attachment linking require the current `version`; stale versions return a conflict error instead of overwriting.
- `attachment_upload` accepts a base64 `data` string with a **maximum of 8 MiB decoded** (the encoded string is also bounded); `attachment_download` returns base64 content up to 8 MiB.
- `attachment_delete` refuses attachments still referenced by any note, history or trash entry.
- Existing business rules remain in force: encrypted notes, locked folders, trash, storage quota and attachment ownership.

## Attachments

- Supported types include images (JPG/PNG/GIF/WebP, etc.), PDF, Office (DOC/DOCX/XLS/XLSX/PPT/PPTX), archives (ZIP/7Z/RAR, etc.), TXT/MD/CSV/JSON, common source/config files and audio/video. To prevent same-origin active content, `HTML`, `SVG`, `JS` and `CSS` are excluded from the allowlist.
- Upload: images get magic-number/dimension validation, other attachments are checked against the extension allowlist; files are stored under UUID names while the database records original filename, size, MIME, SHA256, owner, status and timestamps. Legacy attachments without metadata fall back to the internal filename.
- Download and preview responses:
  - Generic attachments default to `Content-Disposition: attachment` with RFC 5987 Chinese filename support, `X-Content-Type-Options: nosniff` and private cache headers.
  - Images render inline (`?preview=1` or `?download=1` controls inline preview / forced download).
  - PDF and text previews are served under a sandboxed `Content-Security-Policy` via `?preview=1`; audio/video `?preview=1` responses use canonical MIME, inline disposition and Range/HTTP 206 playback.
  - Ownership and path safety are verified for every download/preview; there is no second file service.
- Unified attachment cards and preview center:
  - Toolbar, upload cards, MCP `attachment_link` and historical attachments share editor linear SVG icons (PDF/Word/Excel/PPT/image/text/source/audio/video/archive/unknown) with no emoji. Cards show type icon, filename (ellipsis when long), type, size, an independent download button and a more-actions menu.
  - Clicking the card body opens the preview center or file details and never downloads directly; only the explicit download button downloads. More actions include preview, copy filename, copy attachment link, file details, remove attachment reference and permanently delete attachment.
  - Removing a reference only deletes the reference node from the current note and never the stored physical file. Permanent deletion asks for confirmation and checks note/trash/history references, refusing when still referenced so other notes are unaffected.
  - Historical `a.sn-attachment-card`, legacy `?download=1` links, v2.7.6–v2.7.8 attachments and MCP-inserted attachments automatically become unified cards during read/sanitization without re-upload or batch rewriting stored note HTML; server storage is not batch-rewritten and XSS sanitization remains enforced.
  - Preview center: images with zoom/fit; PDF paginated reading and zoom (`pdfjs-dist` legacy build, lazy-loaded); TXT/CSV/log scrolling and copy; Markdown safe rendering (marked + independent DOMPurify) with source toggle; JSON/XML/YAML formatting or source highlighting; SQL/Java/Python/JS/TS/Go/Shell syntax highlighting via lowlight; audio/video playback with progress; unknown/legacy files show details with an independent download button and never auto-download; mobile fullscreen/safe areas, dark theme and loading/error states are included.
  - Office/archive preview (pure frontend, lazy-loaded, no external service, bounded guards): DOCX body paragraphs, headings, simple tables and embedded PNG/JPEG/GIF/WebP images; XLSX sheet switching and the first 100 columns × 2000 rows of values (no formula evaluation, charts, styles or macros); PPTX slide switching, text boxes and embedded bitmap images (no animations, transitions, exact layout or charts); ZIP only lists directory, names and sizes safely without extracting/executing; legacy `.doc/.xls/.ppt`, 7Z/RAR and other unsupported formats degrade to file details and download. Parser limits include 25 MiB archive, 2000 entries, 120 MiB total uncompressed, compression-ratio/zip-bomb guards and more.
  - Upload queue keeps multi-select, drag-and-drop, clipboard paste of non-image files, progress, failure retry and cancel; it adapts to mobile safe areas, `dvh` viewports, touch targets and light/dark CSS variables. Switching notes destroys the old editor instance so uploads cannot be inserted into the wrong note.
- fnOS mobile App / iOS: the main layout uses `100dvh` and top/left/right/bottom safe-area padding, contained overscroll and single-line ellipsis for the header; the mobile admin menu includes MCP 服务.
- Gateway subpaths are handled by appBase for both root and `/app/stickynote-personal`.

## Backup and restore

- Configure a WebDAV target and schedule in the app to produce encrypted `.snbak` archives.
- Backups include the SQLite database, all valid generic attachment files and attachment metadata (original filename, MIME, SHA256, owner, etc.), no longer filtered by the old image whitelist. If a referenced attachment file is missing, backup creation fails instead of producing an incomplete archive.
- Restore verifies archive hashes and database integrity, uses an isolated staging directory and a rollback journal; a failed restore never damages current data.
- Restore has no desktop-client migration path; upgrades and uninstall operate only on personal-edition data.

## Security boundary

**Personal mode is login-free: anyone who can reach the app can read and write all notes and attachments.** Use it only on a trusted LAN, behind the controlled fnOS gateway, or over a VPN. **Never expose the port directly to the public internet.**

Confirm these boundaries match your environment:

- Requests arriving over the fnOS gateway (`app.sock`) are treated as controlled access and need no app-level login. `allUsers: true` only makes the web entry visible to all fnOS users; it does not make the app public. Verify your gateway's authentication and forwarding scope yourself.
- Direct TCP access accepts private/link-local/shared ranges by default (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `fc00::/7`, `fe80::/10`) plus explicitly configured custom trusted IPs/CIDRs. Loopback is denied by default; enable only with `PERSONAL_ALLOW_LOOPBACK=1` or `all` mode.
- Forwarded headers (`X-Forwarded-For`/`Host`/`Proto`) are parsed only from direct peers explicitly listed as trusted reverse proxies (or the real Unix Socket gateway); headers from untrusted peers are ignored and malformed chains fail closed. A local loopback proxy is not automatically trusted or allowed.
- Explicit cross-site browser requests (`Sec-Fetch-Site: cross-site`, `Origin: null`, invalid/cross-origin `Origin`) are rejected, and unknown public hostnames are rejected under the DNS-rebinding policy unless explicitly allowed.
- If `all` mode is enabled explicitly, only source-IP filtering is removed; CSRF, Origin and DNS-rebinding protections remain active. Verify your outer network isolation first.
- To use standard login and multi-user isolation, set `PERSONAL_MODE=0` and restart; `/mcp` is disabled in that mode.
- If an existing database has multiple users and no saved personal account setting, personal mode refuses to guess (HTTP 503); set `PERSONAL_USER_ID` explicitly to avoid touching the wrong user's data.

## Build from source

Requirements: Go 1.26.12+, Node.js 22+.

```bash
make build          # build frontend and binary at release/2.7.10/sticky-note
make build-fpk      # build Linux amd64/arm64 payloads and package with official fnpack
```

FPK notes:

- The official fnpack CLI must be in `PATH`, or set `FNPACK=/path/to/fnpack`; `FNPACK_ARCHS="amd64"` limits architectures.
- Signing: uses the developer certificate imported into `fnpack` by default, or set `FNPACK_KEY` and `FNPACK_CERT`. Without a certificate, set `FNPACK_NOSIGN=1` for an unsigned local-verification candidate (cannot be submitted to the fnOS store).
- Pipeline: `scripts/build-all.sh` → `scripts/build-fnpack.sh` → `scripts/pack-fpk.sh` (assembled in a temporary stage, source templates untouched) → `scripts/verify-fpk.sh`.
- Outputs are in `release/v2.7.10/`, e.g. `stickynote-personal-v2.7.10-fnos-amd64.fpk`. Confirm the fnOS device permits manual installation of unsigned packages before installing a `FNPACK_NOSIGN=1` build; sign with a developer certificate before formal release.
- Packaging self-test: `bash scripts/test-pack-fpk.sh`.

## Tests and quality gates

```bash
# Backend
cd server && gofmt -l . && go vet ./... && go test ./... -count=1

# Frontend
cd web && npm ci && npm run build && npm test -- --run && npm run lint

# Personal-mode end-to-end smoke (builds the binary and starts a temporary instance)
python3 scripts/personal_smoke_test.py

# Preflight / secrets scan
python3 scripts/ci_preflight.py --quick
python3 scripts/check_secrets.py
```

> The legacy standard-mode scripts (`smoke_test.py`, `migrate_test_v17.py`, `edge_test.py`, `e2e_test.py`) require `PERSONAL_MODE=0`; the default personal flow is covered by `personal_smoke_test.py`.

## Data and upgrades

- Data layout: `notepad.db` (SQLite + FTS5), `upload/` (attachments), `logs/`, `tmp/`, `.jwt_secret`, `personal-network.json`.
- Stop the app (or use the provided upgrade script) before upgrading; the FPK upgrade script backs up a consistent DB snapshot, attachments, legacy upload, `.jwt_secret` and `personal-network.json` (latest 3 copies) before replacing files; backup failure blocks the upgrade.
- In-place upgrade from v2.7.6 / v2.7.7 / v2.7.8 / v2.7.9: install the v2.7.10 FPK via fnOS App Center manual install (do not uninstall or delete the data directory); the wizard preserves the port, network config and existing database; the old process is replaced and reloaded. Historical attachments, notes, folders, tags, trash, history snapshots, network config and MCP config/logs remain intact with no re-upload or content rewrite. The legacy default title `Sticky note` is idempotently migrated to `个人笔记`; user-customized site titles are preserved.
- Rollback: the pre-upgrade script keeps the latest 3 backups in the data directory (consistent DB snapshot, attachments, `.jwt_secret`, `personal-network.json`). v2.7.10 has no destructive schema changes; to roll back, stop the app, install the older FPK (e.g. v2.7.9) and keep the data directory. For a full pre-upgrade restore, stop the service first and restore the snapshot/attachments from the backup directory (never overwrite SQLite files while running).
- Uninstalling keeps data by default; it only deletes personal-edition directories when explicitly chosen in the wizard.
- Recommended backup: scheduled WebDAV `.snbak` archives, or copy the whole data directory while the service is stopped for SQLite consistency.

## License and credits

- Forked from StickyNote under [AGPL-3.0-or-later](LICENSE); original [NOTICE](NOTICE) and author attribution are preserved.
- Upstream: <https://github.com/yangzhenwei777/fnos-stickynote>
- Personal fork: <https://github.com/qmwxw/fnos-stickynote>

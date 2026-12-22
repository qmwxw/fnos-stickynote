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
| **Generic attachments** | PDF, Office, ZIP/7Z/RAR, TXT/MD/CSV/JSON, common source/config files, audio/video and images; multi-select, drag-and-drop, progress and retry; original filename, UUID filename, size, MIME, SHA256, owner and timestamps |
| **Security & backup** | Per-note password encryption, folder access lock, scheduled encrypted WebDAV backups (`.snbak`), isolated verification and rollback-safe restore |
| **Personal mode** | No-login personal session, stable account resolution, compatibility with existing single-user databases; optional standard multi-user mode |
| **MCP** | Notes, folders, tags, history, trash, batch operations and attachments, with no keys required |

## Deployment

### Option 1: fnOS FPK (primary delivery)

1. Obtain the personal FPK package (for example `stickynote-personal-v2.7.6-fnos-amd64.fpk`).
2. Open fnOS App Center → Manual install → upload the FPK.
3. Confirm the LAN port in the wizard (default `13390`) and wait for the app to start.
4. Click the「个人笔记」desktop icon:
   - Through the fnOS gateway at `/app/stickynote-personal`, no login, registration or MCP key is needed.
   - On the same LAN you can also open `http://<NAS_IP>:13390`.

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
docker build -t stickynote-personal:2.7.6 .
docker run -d --name stickynote-personal \
  -p 13390:13390 \
  -v "$PWD/data:/app/data" \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  stickynote-personal:2.7.6
```

- Inside the container: `PERSONAL_MODE=1`, `PORT=13390`, `DATA_DIR=/app/data`; healthcheck hits `/api/health`.
- All state is under `/app/data` (SQLite, uploads, `.jwt_secret`).
- No public image is published by this repository; build locally or in a private registry and finish image/version verification before production use.

### Option 3: Standalone binary

```bash
make build
./release/2.7.6/sticky-note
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
| `PERSONAL_TRUSTED_CIDRS` | empty | Extra trusted non-loopback CIDRs separated by commas |

Per-user storage quota can be adjusted with `max_storage_mb_per_user` (default `1024` MB, `0` = unlimited).

## MCP

When personal mode is enabled, the native MCP endpoint is:

- Direct: `http://<NAS_IP>:13390/mcp`
- fnOS gateway: `http://<fnOS_HOST>/app/stickynote-personal/mcp`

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
    }
  }
}
```

Available tools:

- Notes: `note_list`, `note_search`, `note_recent`, `note_get`, `note_create`, `note_update`, `note_append`, `note_move`, `note_trash`, `note_restore`, `note_delete_permanent`, `note_batch_delete`, `note_batch_move`
- Folders: `folder_list`, `folder_create`, `folder_update`, `folder_delete`
- Tags: `tag_list`, `tag_create`, `tag_delete`, `tag_rename`, `tag_move`
- History: `history_list`, `history_get`, `history_restore`
- Trash: `trash_list`, `trash_empty`
- Attachments: `attachment_list`, `attachment_upload`, `attachment_link`, `attachment_download`, `attachment_delete`

Limits and behavior:

- Arguments are validated strictly against each tool's schema (required fields, types, enums, lengths, pagination bounds); unknown fields are rejected.
- Updates, appends, history restore, batch operations and attachment linking require the current `version`; stale versions return a conflict error instead of overwriting.
- `attachment_upload` accepts a base64 `data` string with a **maximum of 8 MiB decoded** (the encoded string is also bounded); `attachment_download` returns base64 content up to 8 MiB.
- `attachment_delete` refuses attachments still referenced by any note, history or trash entry.
- Existing business rules remain in force: encrypted notes, locked folders, trash, storage quota and attachment ownership.

## Attachments

- Supported types include images (JPG/PNG/GIF/WebP, etc.), PDF, Office (DOC/DOCX/XLS/XLSX/PPT/PPTX), archives (ZIP/7Z/RAR, etc.), TXT/MD/CSV/JSON, common source/config files and audio/video. To prevent same-origin active content, `HTML`, `SVG`, `JS` and `CSS` are excluded from the allowlist.
- Upload: images get magic-number/dimension validation, other attachments are checked against the extension allowlist; files are stored under UUID names while the database records original filename, size, MIME, SHA256, owner, status and timestamps. Legacy attachments without metadata fall back to the internal filename.
- Download and preview:
  - Generic attachments default to `Content-Disposition: attachment` with RFC 5987 Chinese filename support and `X-Content-Type-Options: nosniff`.
  - Images render inline (append `?download=1` to force download).
  - PDF and text previews are served under a sandboxed `Content-Security-Policy`; Office files, archives and other types always download.
  - Ownership is verified for every download/preview.
- Frontend: unified attachment button, multi-select, drag-and-drop, upload queue with progress and retry, and lightweight attachment cards. Switching notes destroys the old editor instance so uploads cannot be inserted into the wrong note.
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
- Direct TCP access is accepted only from private/link-local ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`, `fe80::/10`) and explicitly configured `PERSONAL_TRUSTED_CIDRS`. Loopback is denied by default; set `PERSONAL_ALLOW_LOOPBACK=1` explicitly for local proxies/tests.
- Forwarded headers such as `X-Forwarded-For` are never trusted; the decision uses the actual connection source. Even a local reverse proxy on loopback is not automatically allowed.
- Explicit cross-site browser requests (`Sec-Fetch-Site: cross-site` or a cross-origin `Origin`) are rejected.
- To use standard login and multi-user isolation, set `PERSONAL_MODE=0` and restart; `/mcp` is disabled in that mode.
- If an existing database has multiple users and no saved personal account setting, personal mode refuses to guess (HTTP 503); set `PERSONAL_USER_ID` explicitly to avoid touching the wrong user's data.

## Build from source

Requirements: Go 1.26.12+, Node.js 22+.

```bash
make build          # build frontend and binary at release/2.7.6/sticky-note
make build-fpk      # build Linux amd64/arm64 payloads and package with official fnpack
```

FPK notes:

- The official fnpack CLI must be in `PATH`, or set `FNPACK=/path/to/fnpack`; `FNPACK_ARCHS="amd64"` limits architectures.
- Signing: uses the developer certificate imported into `fnpack` by default, or set `FNPACK_KEY` and `FNPACK_CERT`. Without a certificate, set `FNPACK_NOSIGN=1` for an unsigned local-verification candidate (cannot be submitted to the fnOS store).
- Pipeline: `scripts/build-all.sh` → `scripts/build-fnpack.sh` → `scripts/pack-fpk.sh` (assembled in a temporary stage, source templates untouched) → `scripts/verify-fpk.sh`.
- Outputs are in `release/v2.7.6/`, e.g. `stickynote-personal-v2.7.6-fnos-amd64.fpk`. Confirm the fnOS device permits manual installation of unsigned packages before installing a `FNPACK_NOSIGN=1` build; sign with a developer certificate before formal release.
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

- Data layout: `notepad.db` (SQLite + FTS5), `upload/` (attachments), `logs/`, `tmp/`, `.jwt_secret`.
- Stop the app (or use the provided upgrade script) before upgrading; the FPK upgrade script backs up data before replacing files and preserves the database, attachments and settings.
- Uninstalling keeps data by default; it only deletes personal-edition directories when explicitly chosen in the wizard.
- Recommended backup: scheduled WebDAV `.snbak` archives, or copy the whole data directory while the service is stopped for SQLite consistency.

## License and credits

- Forked from StickyNote under [AGPL-3.0-or-later](LICENSE); original [NOTICE](NOTICE) and author attribution are preserved.
- Upstream: <https://github.com/yangzhenwei777/fnos-stickynote>
- Personal fork: <https://github.com/qmwxw/fnos-stickynote>

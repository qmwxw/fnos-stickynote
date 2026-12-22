<div align="center">

# 个人笔记 · StickyNote Personal

**面向飞牛 NAS 个人场景的免登录富文本笔记，数据全部保存在自己的 NAS 本地。**

单二进制运行，Web 与 MCP 开箱即用，支持通用附件、全文搜索、版本历史、回收站、加密备份与恢复。

[![License](https://img.shields.io/github/license/qmwxw/fnos-stickynote)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-fnOS%20%7C%20Linux%20%7C%20Docker-1d5ec4)](#部署方式)

简体中文 · [English](README.en.md)

[功能](#功能) · [部署方式](#部署方式) · [MCP](#mcp) · [备份与恢复](#备份与恢复) · [安全边界](#安全边界) · [从源码构建](#从源码构建)

</div>

---

## 项目说明

个人笔记（`stickynote-personal`）基于上游开源项目 StickyNote 二次开发，遵循 AGPL-3.0-or-later，保留原始 LICENSE、NOTICE 与作者署名：

- 上游项目：<https://github.com/yangzhenwei777/fnos-stickynote>
- 个人版仓库：<https://github.com/qmwxw/fnos-stickynote>

与官方 StickyNote 的差异：

- 独立 FPK 标识 `stickynote-personal`、显示名「个人笔记」、网关前缀 `/app/stickynote-personal`、默认端口 `13390`，可与官方应用独立共存，不共享目录、端口或数据。
- 默认免登录：打开 Web 或飞牛桌面图标即进入个人笔记，系统自动维护稳定个人账号；同时保留标准登录/多用户模式（`PERSONAL_MODE=0`）。
- 内置原生 Streamable HTTP MCP 端点 `/mcp`，免 Token、免 API Key、免鉴权头即可使用。
- 完善通用附件管理（文档、压缩包、文本/源码、音视频、图片等）以及对应的备份恢复。
- 不提供独立桌面客户端（无 Windows/macOS/Wails 构建）；飞牛桌面图标仅作为 Web 入口。

## 功能

| 模块 | 能力 |
|---|---|
| **写作** | 富文本所见即所得编辑、任务清单、表格列宽与合并、图片、链接、格式工具、斜杠命令、自动保存 |
| **检索** | SQLite FTS5 全文搜索、文件夹树、标签管理与排序、回收站 |
| **历史** | 保存前快照、自动补快照、历史预览与一键恢复 |
| **分享与导出** | 公开只读分享、长图 PNG、Markdown、批量 ZIP 导出；Markdown / HTML / TXT 导入 |
| **通用附件** | PDF、Office、ZIP/7Z/RAR、TXT/MD/CSV/JSON、常见源码/配置、音视频、图片；多选、拖拽、上传进度、失败重试；原始文件名、UUID 文件名、大小、MIME、SHA256、归属与时间元数据 |
| **安全与备份** | 单篇笔记口令加密、文件夹访问锁、WebDAV 定时加密备份（`.snbak`）、隔离校验与失败回滚恢复 |
| **个人模式** | 免登录个人会话、稳定账号解析、兼容既有单用户数据库；可选恢复标准多用户模式 |
| **MCP** | 笔记/文件夹/标签/历史/回收站/批量操作/附件工具，免密钥直接调用 |

## 部署方式

### 方式一：飞牛 fnOS FPK（主要交付方式）

1. 获取个人版 FPK 安装包（文件名形如 `stickynote-personal-v2.7.6-fnos-amd64.fpk`）。
2. 打开飞牛应用中心 → 手动安装 → 上传 FPK。
3. 按向导确认局域网直连端口（默认 `13390`），等待应用启动。
4. 点击飞牛桌面「个人笔记」图标即可使用：
   - 经飞牛统一网关访问 `/app/stickynote-personal`，无需登录、无需注册、无需配置 MCP 密钥；
   - 同一局域网也可直接访问 `http://<NAS_IP>:13390`。

安装/运行说明：

- 应用以独立包用户 `stickynote-personal` 运行，数据位于应用数据目录 `${TRIM_PKGVAR}/data`（数据库、附件、日志、临时目录与 `.jwt_secret`）。
- 若存在历史遗留的 `${TRIM_PKGVAR}/upload` 目录会自动沿用，避免升级后附件错位；新安装默认使用 `${TRIM_PKGVAR}/data/upload`。
- 升级保留数据库、附件与设置；旧版本升级前脚本会备份数据目录。
- 卸载向导可选择「保留数据（推荐）」或「删除所有数据」；仅处理 `stickynote-personal` 自己的应用数据，不会触碰官方 StickyNote 目录。
- FPK 的 `app/ui/config` 以 `allUsers: true` 将入口暴露给所有飞牛用户，指向应用网关；免登录的安全边界见下文。

### 方式二：Docker（备用）

仓库提供 `docker-compose.yaml`，使用独立服务/容器名 `stickynote-personal`、端口 `13390` 与 `./data` 数据卷：

```bash
docker compose up -d --build
```

或直接构建运行：

```bash
docker build -t stickynote-personal:2.7.6 .
docker run -d --name stickynote-personal \
  -p 13390:13390 \
  -v "$PWD/data:/app/data" \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  stickynote-personal:2.7.6
```

- 容器内默认 `PERSONAL_MODE=1`、`PORT=13390`、`DATA_DIR=/app/data`，健康检查访问 `/api/health`。
- 数据全部保存在 `/app/data`（SQLite、附件、`.jwt_secret`），备份该目录即可。
- 仓库不发布公共镜像；请按需在本地或私有仓库构建，并在镜像/版本验证完成后再用于正式环境。

### 方式三：直接运行二进制

```bash
make build
./release/2.7.6/sticky-note
```

默认监听 `13390`、数据目录 `./data`、静态资源目录 `./www`（构建时已内嵌到二进制）。常用环境变量：

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `PERSONAL_MODE` | 开启 | 设为 `0` / `false` / `off` 可恢复标准登录/多用户模式 |
| `PORT` | `13390` | TCP 监听端口 |
| `DATA_DIR` | `./data` | 数据目录（SQLite、附件、日志、临时目录、JWT 密钥） |
| `UPLOAD_DIR` | `$DATA_DIR/upload` | 附件目录（FPK 中若存在历史目录则沿用） |
| `WEB_DIR` | `./www` | 前端静态资源目录 |
| `JWT_SECRET` | 自动生成 | 未设置时首次启动生成并持久化到 `$DATA_DIR/.jwt_secret`（0600） |
| `UPLOAD_MAX_MB` | `30` | 单文件上传上限（MB） |
| `PERSONAL_USER_ID` | 自动解析 | 显式指定个人账号 ID |
| `PERSONAL_ALLOW_LOOPBACK` | 关闭 | 设为 `1` 时允许本机回环地址直连个人模式（仅开发/本地测试） |
| `PERSONAL_TRUSTED_CIDRS` | 空 | 逗号分隔的额外可信源网段（非回环），用于受控环境 |

单用户存储配额可在应用配置中通过 `max_storage_mb_per_user` 调整（默认 `1024` MB，`0` 为不限）。

## MCP

个人模式开启时，内置原生 MCP 端点位于：

- 直连：`http://<NAS_IP>:13390/mcp`
- 飞牛网关：`http://<飞牛地址>/app/stickynote-personal/mcp`

特性：

- Streamable HTTP（JSON-RPC 2.0 over HTTP POST），不使用 `Authorization`、API Key 或自定义密钥。
- 与 Web 共用同一个稳定个人账号，权限、加密、文件夹锁、配额、附件归属与回收站规则保持一致。
- 支持 `initialize`、`notifications/initialized`、`ping`、`tools/list`、`tools/call`。

客户端配置示例（不同客户端字段名可能略有差异）：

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

已提供工具：

- 笔记：`note_list`、`note_search`、`note_recent`、`note_get`、`note_create`、`note_update`、`note_append`、`note_move`、`note_trash`、`note_restore`、`note_delete_permanent`、`note_batch_delete`、`note_batch_move`
- 文件夹：`folder_list`、`folder_create`、`folder_update`、`folder_delete`
- 标签：`tag_list`、`tag_create`、`tag_delete`、`tag_rename`、`tag_move`
- 历史：`history_list`、`history_get`、`history_restore`
- 回收站：`trash_list`、`trash_empty`
- 附件：`attachment_list`、`attachment_upload`、`attachment_link`、`attachment_download`、`attachment_delete`

约束与说明：

- 参数按工具声明的 schema 严格校验（必填、类型、枚举、长度、分页上限等），未知字段会被拒绝。
- 更新、追加、历史恢复、批量/附件链接操作带乐观锁 `version`；版本过期会返回冲突错误，不会覆盖其他端的修改。
- 附件与笔记内容通过 `attachment_upload` 上传时使用 base64 字段 `data`，**解码后单文件上限 8 MiB**（编码字符串同样受限）；`attachment_download` 返回的 base64 内容同样以 8 MiB 为上限。
- `attachment_delete` 只允许删除未被任何笔记、历史或回收站引用的附件，否则拒绝。
- 输入输出沿用现有业务校验：加密笔记、加锁文件夹、回收站、存储配额与附件归属规则均生效。

## 附件管理

- 支持类型：图片（JPG/PNG/GIF/WebP 等）、PDF、Office（DOC/DOCX/XLS/XLSX/PPT/PPTX）、压缩包（ZIP/7Z/RAR 等）、TXT/MD/CSV/JSON、常见源码/配置文件、音视频文件等；为保证安全，允许列表不包含 `HTML`、`SVG`、`JS`、`CSS` 等同源可执行内容。
- 上传：图片进行魔数/分辨率校验，通用附件校验扩展名白名单；文件以 UUID 命名保存，数据库中记录原始文件名、大小、MIME、SHA256、归属用户、状态与时间；旧附件缺少元数据时回退到内部文件名显示。
- 下载与预览：
  - 通用附件默认以 `Content-Disposition: attachment` 下载，中文文件名使用 RFC 5987 编码，并带 `X-Content-Type-Options: nosniff`；
  - 图片默认内联显示（可加 `?download=1` 强制下载）；
  - PDF 与文本在隔离的 `Content-Security-Policy: sandbox` 下受控预览，其余 Office/压缩包等一律下载；
  - 所有下载/预览均校验附件归属。
- 前端：统一的附件上传入口、多选、拖拽、上传队列进度、失败重试与轻量附件卡片；切换笔记时会销毁旧编辑器实例，防止把上传结果插入到错误的笔记。
- 网关子路径：前端通过 appBase 自动适配根路径与 `/app/stickynote-personal` 前缀。

## 备份与恢复

- 在应用内配置 WebDAV 目标与备份计划后，可生成加密 `.snbak` 归档。
- 备份内容包含 SQLite 数据库、全部有效通用附件文件及附件元数据（原始文件名、MIME、SHA256、归属等），不再受旧图片白名单限制；被笔记或状态引用的附件若文件缺失会拒绝生成备份，避免备份不完整。
- 恢复前校验归档哈希与数据库完整性，使用隔离临时目录与回滚日志；恢复失败不会破坏当前数据。
- 备份恢复不包含桌面客户端迁移逻辑；升级或卸载仅作用于个人版自己的数据目录。

## 安全边界

**个人模式默认免登录意味着：任何能够访问该应用的人都可以读写全部笔记和附件。** 请仅在可信局域网、受控飞牛网关或 VPN 内使用，**禁止将端口直接暴露到公网**。

请确认以下边界符合你的环境：

- 经飞牛网关（`app.sock`）进入的请求视为受控访问，应用层不再要求登录；`allUsers: true` 仅表示所有飞牛用户可见该 Web 入口，不等于公网开放。请自行确认飞牛网关的认证与转发范围。
- 直接 TCP 访问时，只接受私有网段/链路本地地址（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`fc00::/7`、`fe80::/10`）及显式配置的 `PERSONAL_TRUSTED_CIDRS`；默认拒绝回环地址，必须显式设置 `PERSONAL_ALLOW_LOOPBACK=1` 才允许本机代理/测试访问。
- 应用不信任任意 `X-Forwarded-For` 等转发头，判断基于实际连接来源；即使反向代理在本机回环，也不会自动放行。
- 明确的跨站浏览器请求（`Sec-Fetch-Site: cross-site` 或跨域 `Origin`）会被拒绝，降低浏览器跨站滥用风险。
- 如必须使用标准登录与多用户隔离，请设置 `PERSONAL_MODE=0` 并重启；此时 `/mcp` 端点关闭。
- 若现有数据库包含多个用户且未保存个人账号配置，个人模式会拒绝自行猜测账号并返回 503，需通过 `PERSONAL_USER_ID` 显式指定，避免操作到错误用户的数据。

## 从源码构建

前置：Go 1.26.12+、Node.js 22+。

```bash
make build          # 构建前端并编译单二进制到 release/2.7.6/sticky-note
make build-fpk      # 构建 Linux amd64/arm64 载荷并调用官方 fnpack 生成 FPK
```

FPK 构建说明：

- 官方 fnpack CLI 需位于 `PATH`，或用 `FNPACK=/path/to/fnpack` 指定；`FNPACK_ARCHS="amd64"` 可只构建单架构。
- 签名：默认使用 `fnpack` 已导入的开发者证书；也可通过 `FNPACK_KEY`、`FNPACK_CERT` 指定证书文件。未配置证书时设置 `FNPACK_NOSIGN=1` 可生成用于本地安装验证的未签名候选包（不可提交飞牛商店）。
- 组包流程：`scripts/build-all.sh` → `scripts/build-fnpack.sh` → `scripts/pack-fpk.sh`（临时 stage 内组装，不修改源模板）→ `scripts/verify-fpk.sh` 强制校验。
- 产物位于 `release/v2.7.6/`，包含 `stickynote-personal-v2.7.6-fnos-amd64.fpk` 等；使用 `FNPACK_NOSIGN=1` 本地构建时请在安装前确认飞牛系统允许手动安装未签名包，正式发布前应使用开发者证书重新签名。
- 组包自测：`bash scripts/test-pack-fpk.sh`。

## 测试与质量

```bash
# 后端
cd server && gofmt -l . && go vet ./... && go test ./... -count=1

# 前端
cd web && npm ci && npm run build && npm test -- --run && npm run lint

# 个人模式端到端冒烟（自动构建二进制并启动临时实例）
python3 scripts/personal_smoke_test.py

# 预检 / 安全扫描
python3 scripts/ci_preflight.py --quick
python3 scripts/check_secrets.py
```

> 说明：标准模式的既有测试脚本（`smoke_test.py`、`migrate_test_v17.py`、`edge_test.py`、`e2e_test.py`）需要在 `PERSONAL_MODE=0` 下运行；个人模式默认流程由 `personal_smoke_test.py` 覆盖。

## 数据与升级

- 数据目录结构：`notepad.db`（SQLite + FTS5）、`upload/`（附件）、`logs/`、`tmp/`、`.jwt_secret`。
- 升级前请先退出应用或使用提供的升级脚本；FPK 升级脚本会先备份数据再替换文件，保留既有数据库、附件与设置。
- 卸载时默认保留数据；仅当在卸载向导显式选择删除数据时才清理个人版自身目录。
- 备份建议：定期使用 WebDAV `.snbak` 备份，或直接备份整个数据目录（请先停止服务以保证 SQLite 一致性）。

## 协议与致谢

- 本仓库基于 StickyNote 二次开发，遵循 [AGPL-3.0-or-later](LICENSE)，保留原项目 [NOTICE](NOTICE) 与作者署名。
- 上游项目：<https://github.com/yangzhenwei777/fnos-stickynote>
- 个人版仓库：<https://github.com/qmwxw/fnos-stickynote>

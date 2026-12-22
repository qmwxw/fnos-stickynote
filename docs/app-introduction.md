# 个人笔记（StickyNote Personal）— 应用介绍

当前版本：2.7.6（以 `VERSION` 与 `fnpack/manifest` 为准）

## 概述

个人笔记是面向飞牛 NAS（fnOS）个人场景的免登录富文本便签应用。基于上游 StickyNote（AGPL-3.0-or-later）二次开发，使用 Go + Vue 3 构建，单二进制运行，无外部数据库或 Node 运行时依赖，所有笔记与附件保存在 NAS 本地。

个人版采用独立应用标识 `stickynote-personal`、显示名「个人笔记」、网关前缀 `/app/stickynote-personal` 与默认端口 `13390`，可与官方 StickyNote 并存，互不共享端口或数据目录。

## 核心特性

### 免登录个人模式

- 打开 Web 或飞牛桌面「个人笔记」图标即用，无需注册、登录或配置密码。
- 系统自动维护稳定个人账号并兼容既有单用户数据库；多用户数据库未配置账号时拒绝猜测（503），可通过 `PERSONAL_USER_ID` 显式指定。
- 设置 `PERSONAL_MODE=0` 可恢复标准登录/多用户模式；该模式下 `/mcp` 关闭。
- 直接 TCP 免登录访问仅接受私有网段/链路本地来源，回环默认拒绝（`PERSONAL_ALLOW_LOOPBACK=1` 可显式开启），不信任转发头；跨站浏览器请求被拒绝。飞牛网关 `app.sock` 请求视为受控访问。

### 写作、阅读与组织

- **富文本编辑**：基于 Tiptap 的所见即所得编辑，支持标题、加粗/斜体/下划线/删除线、引用、代码块、列表、任务清单、文字/背景色、字体字号、格式刷、对齐、缩进、图片、链接、表格（列宽与合并）、斜杠命令与自动保存。
- **阅读**：阅读/编辑分离、标题栏吸顶、右侧大纲、正文与大纲独立滚动、移动端响应式布局。
- **检索**：SQLite FTS5 中文全文索引、搜索语法（`tag:` / `folder:` / `sort:` / `since:` / `until:` 等）。
- **组织**：文件夹树、标签管理与排序、归属提示、回收站软删除与恢复。
- **版本历史**：保存前快照、自动补快照、历史预览与一键恢复。
- **分享与导入导出**：公开只读分享链接、Markdown / HTML / TXT 导入、Markdown / 长图 PNG / 批量 ZIP 导出。

### 通用附件管理

- 支持 PDF、Office、ZIP/7Z/RAR、TXT/MD/CSV/JSON、常见源码/配置、音视频与图片；允许列表排除 HTML/SVG/JS/CSS 等同源可执行内容。
- 持久化原始文件名、UUID 文件名、大小、MIME、SHA256、归属与上传时间，旧附件自动回退到内部文件名；数据库迁移向后兼容。
- 安全下载：通用附件默认 `attachment`，中文文件名使用 RFC 5987 编码，带 `nosniff`；图片内联显示；PDF/文本在受控 sandbox CSP 下预览，其余类型下载；所有下载校验收件归属。
- 前端统一附件按钮，支持多选、拖拽、上传队列进度、失败重试与轻量卡片；切换笔记时销毁旧编辑器实例，避免误插入。
- 复制、保留测试覆盖附件状态、引用校验与孤儿清理规则。

### MCP

- 原生 Streamable HTTP MCP 端点 `/mcp`，无需 Token、API Key 或鉴权头，与 Web 共用同一稳定个人账号。
- 工具覆盖笔记/文件夹/标签/历史/回收站/批量操作与附件上传、下载、关联、列表、删除。
- 严格校验参数 schema、分页、大小与版本；更新类操作使用乐观锁，冲突不覆盖。
- 复用加密笔记、文件夹锁、配额、附件归属与回收站规则。
- 附件 base64 上传单次上限 8 MiB（解码后），下载返回 base64 上限 8 MiB。

### 安全与备份

- 单篇笔记口令加密、文件夹访问锁、JWT 双 token 与 `token_version` 全局吊销、跨站防护、双端内容消毒与外链图片限制。
- WebDAV 定时加密备份（`.snbak`），备份包含数据库、全部有效通用附件与元数据；恢复前校验归档与数据库完整性，失败自动回滚，不破坏当前数据。
- 卸载默认保留数据，删除数据仅在向导显式选择时作用于个人版自身目录；升级前自动备份数据。

### 多端与交付

- 纯 Web 交付：浏览器、PWA、移动端响应式、飞牛 App / FN Connect 统一网关；不包含 Windows/macOS/Wails 独立桌面客户端。
- 飞牛 FPK 为主要交付方式（x86/amd64 与 arm64），Docker 为备用部署（独立服务/容器 `stickynote-personal`、端口 `13390`、`./data` 卷）。

## 适用场景

- **个人知识管理**：浏览器或飞牛 App 随时记录，支持全文搜索、版本历史与加密。
- **个人资料归档**：通用附件集中管理 PDF、Office、压缩包、音视频等文件。
- **MCP 自动化**：本地 AI 客户端直接通过 `/mcp` 读写笔记，无需管理密钥。
- **NAS 轻量笔记方案**：单二进制、资源占用低、数据自主可控。

## 技术特性

- **纯 Go 后端**：单二进制，`CGO_ENABLED=0`，无外部运行时依赖。
- **嵌入式 SQLite**：modernc.org/sqlite，WAL 模式，FTS5 全文索引，数据库自动迁移。
- **前端嵌入二进制**：Vue 3 构建产物内嵌；通过 appBase 适配根路径与 `/app/stickynote-personal` 网关前缀。
- **原生 MCP**：Go 实现 JSON-RPC 2.0 / Streamable HTTP，无外部桥接进程。
- **质量门禁**：Go 单测（含个人模式/MCP/附件/恢复）、Vitest、ESLint/Stylelint、个人模式端到端冒烟、标准模式既有冒烟/迁移/边界/E2E、FPK 组包与结构校验、依赖与凭据扫描。

## 部署信息

| 项目 | 说明 |
|------|------|
| 默认端口 | 13390 |
| 网关前缀 | `/app/stickynote-personal` |
| 数据目录 | fnOS：`${TRIM_PKGVAR}/data`（历史 `${TRIM_PKGVAR}/upload` 自动沿用）；二进制：`./data`；Docker：`/app/data` |
| 访问方式 | 飞牛桌面「个人笔记」图标，或 `http://<NAS_IP>:13390` |
| 安装包 | `stickynote-personal-v2.7.6-fnos-amd64.fpk` / `-arm64.fpk` |
| Docker | `docker compose up -d --build`（独立服务 `stickynote-personal`，不发布公共镜像） |
| MCP 地址 | `http://<NAS_IP>:13390/mcp` 或 `http://<飞牛地址>/app/stickynote-personal/mcp` |
| 桌面端 | 不提供独立桌面客户端；飞牛桌面图标仅为 Web 入口 |
| 运行用户 | fnOS 包用户 `stickynote-personal`；Docker 容器用户 `stickynote-personal`（UID 1000） |

> **安全提示**：个人模式默认免登录，任何能访问应用的人都可以读写全部笔记。仅在可信局域网、受控飞牛网关或 VPN 内使用，禁止直接将端口暴露到公网。需要登录隔离时设置 `PERSONAL_MODE=0`。

## 首次使用

1. 安装 FPK 或启动 Docker/二进制服务。
2. 点击飞牛桌面「个人笔记」或打开 Web 地址，直接开始记录，无需注册或登录。
3. 如需自动备份，在配置中设置 WebDAV 目标与计划，并妥善保存备份主密钥。
4. 如需 MCP，将客户端指向 `/mcp` 端点，无需配置鉴权头。

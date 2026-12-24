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
| **通用附件** | PDF、Office、ZIP/7Z/RAR、TXT/MD/CSV/JSON、常见源码/配置、`.key` 二进制附件、音视频、图片；统一 SVG 图标与附件文件卡片、独立下载/更多操作、统一预览中心（图片/PDF/文本/Markdown/源码/音视频/DOCX/XLSX/PPTX/ZIP 目录）；多选、拖拽、上传进度、失败重试；历史附件自动兼容 |
| **安全与备份** | 单篇笔记口令加密、文件夹访问锁、WebDAV 定时加密备份（`.snbak`）、隔离校验与失败回滚恢复 |
| **个人模式** | 免登录个人会话、稳定账号解析、兼容既有单用户数据库；可选恢复标准多用户模式 |
| **MCP** | 38 个工具覆盖笔记/文件夹/标签/历史/分享/回收站/批量/配额/附件，免密钥直接调用，并提供可视化管理页 |

## 部署方式

### 方式一：飞牛 fnOS FPK（主要交付方式）

1. 获取个人版 FPK 安装包（文件名形如 `stickynote-personal-v2.7.10-fnos-amd64.fpk`）。
2. 打开飞牛应用中心 → 手动安装 → 上传 FPK。
3. 按向导配置应用端口（默认 `13390`）与网络访问设置（默认「可信网络模式」；可填写自定义可信 IP/CIDR、允许域名/Origin、可信反向代理；飞牛手机 App 用户可填写「可信网关 WebView 来源主机」），等待应用启动。
4. 点击飞牛桌面「个人笔记」图标即可使用：
   - 经飞牛统一网关访问 `/app/stickynote-personal`，兼容 FN Connect 域名（如 `https://author.fnos.net` 经 Unix Socket 网关转发时的 `Host: localhost`），无需登录、无需注册、无需配置 MCP 密钥；
   - 飞牛手机 App 的 WebView 使用带动态端口的网关来源主机时，在应用配置中填写真实日志里的精确来源主机名（不含端口）即可，无需逐个添加动态端口；
   - 同一局域网也可直接访问 `http://<NAS_IP>:13390`；
   - VPN/Tailscale（`100.64.0.0/10`）、其他私有 IPv6 网段、自定义域名经可信反向代理访问，均进入同一套个人笔记与数据。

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
docker build -t stickynote-personal:2.7.10 .
docker run -d --name stickynote-personal \
  -p 13390:13390 \
  -v "$PWD/data:/app/data" \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  stickynote-personal:2.7.10
```

- 容器内默认 `PERSONAL_MODE=1`、`PORT=13390`、`DATA_DIR=/app/data`，健康检查访问 `/api/health`。
- 数据全部保存在 `/app/data`（SQLite、附件、`.jwt_secret`），备份该目录即可。
- 仓库不发布公共镜像；请按需在本地或私有仓库构建，并在镜像/版本验证完成后再用于正式环境。

### 方式三：直接运行二进制

```bash
make build
./release/2.7.10/sticky-note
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
| `PERSONAL_NETWORK_MODE` / `PERSONAL_ACCESS_MODE` | `trusted` | `trusted`（可信网络）或 `all`（显式全部来源放行） |
| `PERSONAL_TRUSTED_CIDRS` / `LOCAL_AUTH_CIDRS` | 空 | 逗号/空格分隔的额外可信源 IP/CIDR（IPv4/IPv6 均可），在默认可信网段之上追加 |
| `PERSONAL_ALLOWED_ORIGINS` / `PERSONAL_ALLOWED_DOMAINS` | 空 | 逗号/空格分隔的允许域名、完整 Origin 或 `*.子域` |
| `PERSONAL_TRUSTED_PROXIES` | 空 | 逗号/空格分隔的显式可信反向代理 IP/CIDR（仅这些直连 peer 的 `X-Forwarded-*` 才会被采信） |
| `PERSONAL_TRUSTED_GATEWAY_ORIGINS` | 空 | 逗号/空格分隔的飞牛网关 WebView 可信来源精确主机名（不含协议/端口/通配符），仅对真实 Unix Socket 网关 + 应用前缀 + 应用上下文 Header 的 HTTPS 动态端口请求生效 |
| `PERSONAL_NETWORK_CONFIG` | `$DATA_DIR/personal-network.json` | 持久化网络配置文件路径 |
| `PERSONAL_DATA_DIR` | `$DATA_DIR` | 网络配置查找的数据目录（通常无需单独设置） |

单用户存储配额可在应用配置中通过 `max_storage_mb_per_user` 调整（默认 `1024` MB，`0` 为不限）。

## 网络访问控制与配置

个人免登录模式与网络访问控制相互独立：来源受限时不会回退到传统登录页，而是返回明确错误代码并在前端显示原因与「重试连接」入口。默认采用**可信网络模式**，不会自动暴露公网。

### 访问模式

| 模式 | 行为 | 适用场景 |
|---|---|---|
| `trusted` 可信网络模式（默认） | 仅允许默认私有/链路本地/共享网段、真实飞牛 Unix Socket 网关、自定义可信 IP/CIDR、显式可信反代来源；需要允许域名时配置允许域名/Origin | 局域网、VPN、飞牛 FN Connect、反向代理 |
| `all` 全部来源放行模式 | 显式开启后不再按来源 IP 过滤，任意可连接服务的 IPv4/IPv6 客户端均可建立个人会话；仍保留跨站请求、Origin、DNS Rebinding 防护，且网关标记不可通过普通 HTTP Header 伪造 | 多网段/复杂容器网络等确需放开来源的场景 |

> 全部来源放行模式的安全提示：**任何能够连接服务的人都可能读取和修改笔记及附件**。开启前请确认外层网络隔离或认证；该模式不等于关闭 CSRF/Origin 校验。

### 默认可信范围

- IPv4：`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`100.64.0.0/10`（VPN/Tailscale 等共享地址网段）。
- IPv6：`fc00::/7`（唯一本地）、`fe80::/10`（链路本地）。
- 本机回环默认拒绝；仅在 `PERSONAL_ALLOW_LOOPBACK=1` 或 `all` 模式放行。
- 飞牛 Unix Socket 网关（`app.sock`）由独立监听处理器标记为受控网关请求，可兼容 `Origin: https://author.fnos.net` + `Host: localhost` + `Sec-Fetch-Site: same-origin`，并采信该通道内的 `X-Forwarded-Proto`/`X-Forwarded-Host`；普通 TCP 请求即使伪造同名 Header 或自造网关 Header 也不会被信任。
- 飞牛手机 App WebView 动态端口来源：可在配置中填写精确的可信网关 WebView 来源主机（如 `office.app.example.com`，不含协议与端口），并附带应用上下文 Header 与 `/app/stickynote-personal` 前缀校验；仅对真实 Unix Socket 网关的 HTTPS 请求生效，支持端口动态变化，不扩展到其他子域名、不适用于普通 TCP，也不关闭跨站/Origin 校验。同一来源主机可能被多个应用共享，请仅填写可信的飞牛网关主机。

### 在飞牛应用配置中修改（无需 SSH）

打开飞牛应用中心 →「个人笔记」→ 应用设置/配置向导：

- **应用端口**：默认 `13390`。
- **网络访问模式**：`可信网络模式（推荐）` 或 `全部来源放行模式（谨慎开启）`。
- **自定义可信 IP/CIDR**：额外允许直连的来源，例如 `100.64.0.0/10`（已默认包含）、`2001:db8:abcd::/48`、`198.51.100.0/24`。
- **允许的域名或 Origin**：自定义域名或多域名，例如 `notes.example.com,https://notes.example.org,*.home.example.net`，同时用于全局 CORS 与同源校验。
- **可信反向代理地址/网段**：例如 `127.0.0.1,::1,172.18.0.0/16`。只有直连来源匹配这些地址时才会解析 `X-Forwarded-For/Host/Proto`；非可信来源的转发头会被忽略，畸形转发链会被拒绝。
- **飞牛手机 App / 网关 WebView 可信来源主机**：若应用日志显示 `cors-origin-mismatch` / `origin_mismatch`，且 `gateway=true`、`origin=https://<来源主机>:<动态端口>`、`host=localhost`、`effective_host` 为飞牛网关主机，则把日志中 `origin` 的主机名（不含协议、端口、路径）填入此项，例如 `office.app.example.com`；支持固定或动态端口，无需逐个端口配置。该字段只接受精确主机名，拒绝通配符/协议/端口；保存到 `personal-network.json` 的 `trusted_gateway_origins`，升级保留。请勿填写 `*.fnos.net` 等通配域或不可信主机。
- 保存时先严格校验并原子写入持久化配置；校验失败不会覆盖旧配置；校验成功后若应用正在运行，配置回调会停止旧进程并启动新进程加载新配置。

### 配置文件、优先级与持久化

- FPK 默认路径：`${TRIM_PKGVAR}/data/personal-network.json`（Docker/二进制为 `$DATA_DIR/personal-network.json`），权限 `0600`，字段示例：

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

- 优先级：显式环境变量（`PERSONAL_*` > `wizard_personal_*`）> 持久化配置文件 > 内置默认值；全局 `TRUSTED_PROXIES` 作为额外显式可信反代追加（值为 `none` 时忽略）。环境变量只覆盖其对应字段，未设置字段继续沿用文件与默认值。
- 配置文件会在每次请求时重新读取，因此手动修改后立即生效；飞牛向导保存则同时负责重启服务。升级前 `upgrade_init` 会自动备份 `personal-network.json`（与数据库、附件、`.jwt_secret` 一起保留最近 3 份），`upgrade_callback` 与升级时仅提交端口字段的 `config_callback` 都不会覆盖已有网络配置。
- 可用二进制命令校验/写入配置：

```bash
sticky-note validate-personal-network /path/to/personal-network.json
sticky-note write-personal-network /path/to/personal-network.json \
  --mode trusted --trusted-cidrs "100.64.0.0/10,2001:db8::/32" \
  --allowed-origins "notes.example.com" --trusted-proxies "127.0.0.1" \
  --trusted-gateway-origins "office.app.example.com" --allow-loopback=false
```

### 多入口与多域名示例

- 局域网 IP：`http://192.168.1.10:13390`（默认允许）。
- VPN IP：`http://100.95.143.49:13390`（默认允许 `100.64.0.0/10`）或自定义 IPv6 网段。
- 飞牛桌面图标 / FN Connect：`https://author.fnos.net/app/stickynote-personal`（真实 Unix Socket 网关自动兼容）。
- 飞牛手机 App：在应用配置中填写日志 `origin` 的精确主机名（如 `office.app.example.com`）到「可信网关 WebView 来源主机」，动态端口自动兼容；该规则不会扩展到其他子域名，也不影响局域网/VPN/MCP。
- 自定义域名直连/反代：在「允许的域名或 Origin」加入域名，并将反向代理地址加入「可信反向代理」；若反向代理在本机或 Docker 网桥，需显式加入对应地址/网段。
- Docker：将配置挂载到 `/app/data/personal-network.json`（`./data` 卷已持久化），或通过 `docker-compose.yaml` 的 `environment` 传入 `PERSONAL_NETWORK_MODE`/`PERSONAL_TRUSTED_CIDRS`/`PERSONAL_ALLOWED_ORIGINS`/`PERSONAL_TRUSTED_PROXIES`/`PERSONAL_TRUSTED_GATEWAY_ORIGINS`。

### 前端初始化与错误提示

- 首次打开自动请求个人会话并直接进入笔记主页；移动端、飞牛桌面图标、PWA 更新后的缓存过期资源会自动清理。
- 会话失效（401）时自动尝试重建个人会话；重建失败时跳转到「个人会话暂时无法建立」页面，按错误代码显示「当前网络来源未被允许」「访问来源或域名校验未通过」「检测到多个账号」「个人账号初始化异常」「无法连接到服务」等明确原因，并提供「重试连接」。
- 仅当显式设置 `PERSONAL_MODE=0` 或后端明确返回 `enabled=false`（且无错误）时，才进入标准登录/注册流程。

## MCP

个人模式开启时，内置原生 MCP 端点位于：

- 局域网/VPN 直连：`http://<NAS_IP>:13390/mcp`（VPN 例如 `http://100.95.143.49:13390/mcp`，来源网段需被允许）
- 飞牛网关 / FN Connect：`https://author.fnos.net/app/stickynote-personal/mcp`
- 自定义域名/可信反向代理：`https://notes.example.com/mcp`（需加入允许域名，并将反代地址加入可信反代）
- Docker 容器网络：`http://<容器或宿主机地址>:13390/mcp`（默认可信网段已含 RFC1918 与 `100.64.0.0/10`）

### 可视化管理页

系统设置下的「MCP 服务」页面（用户菜单 / 移动端菜单 `/admin-mcp`，旧路径 `/admin/mcp` 自动重定向）提供：

- **真实状态**：运行/禁用/标准模式不可用、协议版本、服务名称与版本、Streamable HTTP 传输、免密钥鉴权方式，以及从实时注册表计算的工具总数与只读工具数。
- **启停与只读模式**：默认启用，启停和「只读 / 读写」切换持久化到数据库并由后端强制生效；禁用时 `/mcp` 返回 HTTP 403 `mcp_disabled`，只读模式仅暴露 13 个只读工具并以 JSON-RPC `-32003` 拒绝写调用。
- **连接地址**：自动探测局域网 IP、VPN/CGNAT 与 IPv6 ULA 地址、当前访问域名、飞牛网关/FN Connect 地址和自定义域名；无法自动识别时才可使用手动地址兜底，不会凭空编造地址。支持一键复制。
- **客户端配置示例**：为 Codeg、Claude Code、Codex、Cursor 生成可直接复制的配置片段。
- **真实连接测试**：当前地址在进程内、其他白名单地址通过真实 HTTP POST 执行只读的 `initialize` 与 `tools/list`，校验 JSON-RPC 2.0 结构、协议版本、服务端身份、能力与工具 schema，而不是只判断 HTTP 200。
- **工具清单**：展示全部 38 个已注册工具的中文说明、参数、必填项、只读/可写/破坏性标识，支持搜索与按 10 个分类筛选。
- **调用记录**：记录时间、方法/工具名、结果与耗时，最多保留最近 500 条；不记录笔记正文、标题或敏感附件参数，支持分页与清空。
- **风险提示与网络策略**：明确提示免密钥 MCP 拥有笔记与附件读写权限、切勿暴露公网，并展示当前统一的个人网络访问策略（可信网段、允许域名、可信反代、回环设置）。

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

已用 Codeg、Claude Code、Codex 等支持的 Streamable HTTP 客户端配置上述 URL 即可，无需 API Key/Token；Web 与 MCP 共用同一稳定个人账号与同一数据库。

已提供工具（38 个，10 个分类）：

- 笔记：`note_list`、`note_recent`、`note_get`、`note_create`、`note_update`、`note_append`、`note_move`、`note_pin`、`note_copy`、`note_search`
- 文件夹：`folder_list`、`folder_create`、`folder_update`、`folder_delete`
- 标签：`tag_list`、`tag_create`、`tag_rename`、`tag_move`、`tag_delete`
- 历史：`history_list`、`history_get`、`history_restore`
- 分享：`share_list`、`share_create`、`share_revoke`
- 回收站：`trash_list`、`note_trash`、`note_restore`、`note_delete_permanent`、`trash_empty`
- 批量：`note_batch_delete`、`note_batch_move`
- 配额：`quota_get`
- 附件：`attachment_list`、`attachment_download`、`attachment_upload`、`attachment_link`、`attachment_delete`

只读模式包含 13 个只读工具（列表/读取/搜索/下载类），后端在调用阶段仍会校验完整注册表并拒绝写工具。

约束与说明：

- 参数按工具声明的 schema 严格校验（必填、类型、枚举、长度、分页上限等），未知字段会被拒绝。
- 更新、追加、历史恢复、批量/附件链接操作带乐观锁 `version`；版本过期会返回冲突错误，不会覆盖其他端的修改。
- 附件与笔记内容通过 `attachment_upload` 上传时使用 base64 字段 `data`，**解码后单文件上限 8 MiB**（编码字符串同样受限）；`attachment_download` 返回的 base64 内容同样以 8 MiB 为上限。
- `attachment_delete` 只允许删除未被任何笔记、历史或回收站引用的附件，否则拒绝。
- 输入输出沿用现有业务校验：加密笔记、加锁文件夹、回收站、存储配额与附件归属规则均生效。

## 附件管理

- 支持类型：图片（JPG/PNG/GIF/WebP 等）、PDF、Office（DOC/DOCX/XLS/XLSX/PPT/PPTX）、压缩包（ZIP/7Z/RAR 等）、TXT/MD/CSV/JSON、常见源码/配置文件、音视频文件等；为保证安全，允许列表不包含 `HTML`、`SVG`、`JS`、`CSS` 等同源可执行内容。
- 上传：图片进行魔数/分辨率校验，通用附件校验扩展名白名单；文件以 UUID 命名保存，数据库中记录原始文件名、大小、MIME、SHA256、归属用户、状态与时间；旧附件缺少元数据时回退到内部文件名显示。
- 下载与预览响应：
  - 通用附件默认以 `Content-Disposition: attachment` 下载，中文文件名使用 RFC 5987 编码，并带 `X-Content-Type-Options: nosniff` 与私有缓存头；
  - 图片默认内联显示（可加 `?preview=1` 或 `?download=1` 控制预览/强制下载）；
  - PDF 与文本在隔离的 `Content-Security-Policy: sandbox` 下提供 `?preview=1` 受控响应；音视频 `?preview=1` 按规范 MIME 内联并支持 Range/HTTP 206 播放；
  - 所有下载/预览均校验附件归属与路径安全，不提供第二套文件服务。
- 统一附件卡片与预览中心：
  - 工具栏、上传卡片、MCP `attachment_link` 与历史附件统一使用编辑器线性 SVG 图标（PDF/Word/Excel/PPT/图片/文本/源码/音频/视频/压缩包/未知），不再使用 emoji；卡片显示文件类型图标、文件名（超长省略）、类型、大小、独立下载按钮与更多操作菜单；
  - 点击卡片主体打开预览中心或文件详情，绝不直接触发下载；仅独立下载按钮执行显式下载；更多操作支持打开预览、复制文件名、复制附件链接、文件详情、移除附件引用与永久删除附件；
  - 移除引用只从当前笔记删除引用节点，不删除服务器物理文件；永久删除会确认并检查笔记/回收站/历史版本引用，仍被引用时拒绝，避免影响其他笔记；
  - 历史 `a.sn-attachment-card`、旧 `?download=1` 链接、v2.7.6~v2.7.8 附件与 MCP 插入附件在读取/消毒阶段自动兼容为统一卡片，无需重新上传或批量改写历史内容；库中原始 HTML 不由服务端批量重写，XSS 白名单继续生效；
  - 预览中心：图片缩放/适应窗口；PDF 在线分页阅读与缩放（`pdfjs-dist` legacy 构建，懒加载）；TXT/CSV/日志滚动查看与复制；Markdown 安全渲染（marked + 独立 DOMPurify）与源码切换；JSON/XML/YAML 格式化或源码高亮；SQL/Java/Python/JS/TS/Go/Shell 等源码低亮 highlighter 高亮；音频/视频在线播放与进度；未知/旧格式显示文件详情与独立下载按钮且不自动下载；支持移动端全屏/安全区、暗色主题、加载/失败状态；
  - Office/压缩包（纯前端懒加载、无外部服务、有界防护）：DOCX 支持正文段落、标题、简单表格与内嵌 PNG/JPEG/GIF/WebP 图片；XLSX 支持工作表切换与前 100 列 × 2000 行单元格值（不计算公式、图表、样式与宏）；PPTX 支持幻灯片切换、文本框文字与内嵌位图图片（不还原动画、切换、精确排版与图表）；ZIP 仅安全列出目录、名称与大小，不解压执行；旧版 `.doc/.xls/.ppt`、7Z/RAR 及其他不支持的格式降级为文件详情与下载；解析限制归档 25 MiB、最多 2000 条目、总解压 120 MiB、压缩比/zip bomb 防护等；
  - 上传队列保留多选、拖拽、剪贴板粘贴非图片文件、进度、失败重试与取消，适配移动端安全区、`dvh` 视口、触控目标与明暗主题；切换笔记时销毁旧编辑器实例，防止把上传结果插入到错误的笔记。
- 飞牛手机 App / iOS：主布局使用 `100dvh` 与顶部/左右/底部安全区适配，移动端滚动收敛与标题省略，移动端管理菜单包含「MCP 服务」。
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
- 直接 TCP 访问时，默认只接受私有/链路本地/共享地址（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`100.64.0.0/10`、`fc00::/7`、`fe80::/10`）及显式配置的自定义可信 IP/CIDR；默认拒绝回环地址，必须显式设置 `PERSONAL_ALLOW_LOOPBACK=1`（或使用 `all` 模式）才允许本机代理/测试访问。
- 应用仅在直连 peer 属于显式可信反向代理（或真实 Unix Socket 网关）时解析 `X-Forwarded-For`/`Host`/`Proto`；非可信来源的转发头一律忽略，畸形转发链 fail-closed。即使反向代理在本机回环，也不会自动放行或自动信任。
- 明确的跨站浏览器请求（`Sec-Fetch-Site: cross-site`、`Origin: null`、跨域/非法 `Origin`）会被拒绝；非网关直连访问未知公网域名会按 DNS Rebinding 策略拒绝，需显式加入允许域名。
- 如显式开启 `all` 全部来源放行模式，仅取消来源 IP 过滤；跨站请求、Origin 与 DNS Rebinding 防护仍然生效，请务必确认外层网络隔离。
- 如必须使用标准登录与多用户隔离，请设置 `PERSONAL_MODE=0` 并重启；此时 `/mcp` 端点关闭。
- 若现有数据库包含多个用户且未保存个人账号配置，个人模式会拒绝自行猜测账号并返回 503，需通过 `PERSONAL_USER_ID` 显式指定，避免操作到错误用户的数据。

## 从源码构建

前置：Go 1.26.12+、Node.js 22+。

```bash
make build          # 构建前端并编译单二进制到 release/2.7.10/sticky-note
make build-fpk      # 构建 Linux amd64/arm64 载荷并调用官方 fnpack 生成 FPK
```

FPK 构建说明：

- 官方 fnpack CLI 需位于 `PATH`，或用 `FNPACK=/path/to/fnpack` 指定；`FNPACK_ARCHS="amd64"` 可只构建单架构。
- 签名：默认使用 `fnpack` 已导入的开发者证书；也可通过 `FNPACK_KEY`、`FNPACK_CERT` 指定证书文件。未配置证书时设置 `FNPACK_NOSIGN=1` 可生成用于本地安装验证的未签名候选包（不可提交飞牛商店）。
- 组包流程：`scripts/build-all.sh` → `scripts/build-fnpack.sh` → `scripts/pack-fpk.sh`（临时 stage 内组装，不修改源模板）→ `scripts/verify-fpk.sh` 强制校验。
- 产物位于 `release/v2.7.10/`，包含 `stickynote-personal-v2.7.10-fnos-amd64.fpk` 等；使用 `FNPACK_NOSIGN=1` 本地构建时请在安装前确认飞牛系统允许手动安装未签名包，正式发布前应使用开发者证书重新签名。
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

- 数据目录结构：`notepad.db`（SQLite + FTS5）、`upload/`（附件）、`logs/`、`tmp/`、`.jwt_secret`、`personal-network.json`（网络访问配置）。
- 升级前请先退出应用或使用提供的升级脚本；FPK 升级脚本会先备份数据（数据库一致性快照、附件、历史 upload、`.jwt_secret`、`personal-network.json`，保留最近 3 份）再替换文件，保留既有数据库、附件与设置；备份失败会阻断升级。
- 从 v2.7.6 / v2.7.7 / v2.7.8 / v2.7.9 覆盖升级：直接在飞牛应用中心手动安装 v2.7.10 FPK（勿卸载旧版、勿删除数据目录），升级向导会保留既有端口、网络配置与既有数据库；升级后旧进程被替换并重新加载新配置。历史附件、笔记、文件夹、标签、回收站、历史版本、网络配置与 MCP 配置/日志保持不变，无需重新上传附件或重写历史内容。旧默认站点标题 `Sticky note` 会幂等迁移为 `个人笔记`，用户自定义站点标题保持不变。
- 回滚说明：升级前脚本会在数据目录保留最近 3 份备份（数据库一致性快照、附件、`.jwt_secret`、`personal-network.json`）；v2.7.10 无破坏性数据库变更，如需回滚可停止应用、安装 v2.7.9 等旧版 FPK 并保留数据目录。若需完整恢复升级前状态，先停止服务，再按备份目录中的快照与附件恢复（切勿在应用运行中覆盖 SQLite 文件）。
- 卸载时默认保留数据；仅当在卸载向导显式选择删除数据时才清理个人版自身目录。
- 备份建议：定期使用 WebDAV `.snbak` 备份，或直接备份整个数据目录（请先停止服务以保证 SQLite 一致性）。

## 协议与致谢

- 本仓库基于 StickyNote 二次开发，遵循 [AGPL-3.0-or-later](LICENSE)，保留原项目 [NOTICE](NOTICE) 与作者署名。
- 上游项目：<https://github.com/yangzhenwei777/fnos-stickynote>
- 个人版仓库：<https://github.com/qmwxw/fnos-stickynote>

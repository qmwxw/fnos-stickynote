#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""便签项目 · 测试覆盖率矩阵分析器（单一事实源，CI 与 tools/ 包装器共用）

用法：
    python scripts/coverage_matrix.py [--md 输出.md]
    python scripts/coverage_matrix.py --check [--max-gaps N]
    python scripts/coverage_matrix.py --selftest

做什么（证据驱动，不凭印象）：
  1. 功能面：
     - 解析 server/router/router.go 得到全部后端 API 端点（Method + Path + 权限层）
     - 解析 web/src/router/index.js 得到全部前端页面路由
     - 解析 web/src/api/local/transport.js 得到桌面 LocalTransport 路由覆盖情况
  2. 测试面：收集 scripts 四套件 + server/*_test.go + desktop/*_test.go + web/src/__tests__/*.test.js
  3. 覆盖判定（2026-12-16 升级，消灭假阳性与假阴性）：
     - 后端 API 同时校验「路径匹配」与「HTTP Method 上下文匹配」（GET 命中不得让 DELETE/PUT 误判为已覆盖）
     - 路径参数段支持 Python f-string 表达式 `{...}` 与 Go 字符串拼接 `"+...+"`
     - 排除 Go 路由注册本身（router/auth/admin/apiPublic.METHOD(...) 不计为测试调用）
  4. 输出：覆盖明细、硬缺口清单、桌面 LocalTransport 契约对照。
"""
import argparse
import os
import re
import sys

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")

SRC_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


# ---------------- 1. 解析功能面 ----------------
def parse_backend_apis():
    src = open(os.path.join(SRC_ROOT, "server", "router", "router.go"), encoding="utf-8").read()
    pat = re.compile(r'\b(\w+)\.(GET|POST|PUT|DELETE|PATCH)\("(/[^"]+)"')
    layer_name = {
        "apiPublic": "公开",
        "auth": "登录",
        "authLarge": "登录(大body)",
        "uploadGrp": "登录(上传)",
        "admin": "管理员",
        "r": "顶层",
    }
    apis = []
    seen = set()
    for group, method, path in pat.findall(src):
        if group not in layer_name:
            continue
        full = path if group == "r" else "/api" + path
        key = (full, method)
        if key in seen:
            continue
        seen.add(key)
        apis.append({"path": full, "method": method, "layer": layer_name[group]})
    return apis


def parse_frontend_routes():
    p = os.path.join(SRC_ROOT, "web", "src", "router", "index.js")
    if not os.path.exists(p):
        return []
    src = open(p, encoding="utf-8").read()
    routes = []
    for m in re.finditer(r"path:\s*'([^']+)'", src):
        path = m.group(1)
        if path and not path.startswith(":"):
            routes.append(path)
    return sorted(set(routes))


def parse_desktop_transport_routes():
    """提取 web/src/api/local/transport.js 中显式接线的 (METHOD, pattern) 数量。"""
    p = os.path.join(SRC_ROOT, "web", "src", "api", "local", "transport.js")
    if not os.path.exists(p):
        return []
    src = open(p, encoding="utf-8", errors="replace").read()
    routes = []
    for m in re.finditer(r"\[\s*'([A-Z]+)'\s*,\s*/([^/]+)/", src):
        routes.append((m.group(1), m.group(2)))
    return routes


# ---------------- 2. 收集测试语料 ----------------
def collect_corpus():
    files = []
    for f in ("smoke_test.py", "migrate_test_v17.py", "edge_test.py", "e2e_test.py", "stress_p1b.py"):
        p = os.path.join(SRC_ROOT, "scripts", f)
        if os.path.exists(p):
            files.append(p)
    # server + desktop Go 单测
    for sub in ("server", "desktop"):
        base = os.path.join(SRC_ROOT, sub)
        if not os.path.isdir(base):
            continue
        for root, dirs, fs in os.walk(base):
            dirs[:] = [d for d in dirs if d not in ("node_modules", "static", "build", "frontend")]
            for f in sorted(fs):
                if f.endswith("_test.go"):
                    files.append(os.path.join(root, f))
    # 前端单测
    tdir = os.path.join(SRC_ROOT, "web", "src", "__tests__")
    if os.path.isdir(tdir):
        for f in sorted(os.listdir(tdir)):
            if f.endswith(".test.js") or f.endswith(".spec.js"):
                files.append(os.path.join(tdir, f))
    corpus = {}
    for p in files:
        try:
            corpus[os.path.relpath(p, SRC_ROOT).replace("\\", "/")] = open(
                p, encoding="utf-8", errors="replace"
            ).read()
        except Exception:
            pass
    return corpus


# ---------------- 3. 覆盖判定（Method + Path 联合匹配）----------------
# 参数段支持三类写法：
#   1) Python f-string 表达式 `{hist_first.get('id')}`
#   2) Go/JS 字符串拼接 `"+i64toa(cid.ID)+"` 或 `'+id+'`
#   3) 具体值/占位符 `123`、`abc-def`、`%d`、`%s`
_PARAM_SEG = r'(?:\{[^{}/\n]+\}|"\s*\+[^/\n]+\+\s*"|\'\s*\+[^/\n]+\+\s*\'|"\s*\+[^,\)\n]+|\'\s*\+[^,\)\n]+|[^/"\'\s,?\)\]\n]+)'
_END_DELIM = r'(?=["\'\s,?\)\]`]|$)'


def _path_to_regex(path):
    if ":" not in path:
        return re.compile(re.escape(path) + _END_DELIM)
    parts = path.split("/")
    rx_parts = [_PARAM_SEG if seg.startswith(":") else re.escape(seg) for seg in parts]
    return re.compile("/".join(rx_parts) + _END_DELIM)


_ROUTE_REG_RE = re.compile(
    r'\b(?:r|api|apiPublic|auth|authLarge|uploadGrp|admin)\.(?:GET|POST|PUT|DELETE|PATCH)\s*\('
)


def _method_matches_context(method, text, start, end):
    """检查匹配路径附近（同行及前 1 行）是否对应指定 HTTP Method，且不是路由注册语句。"""
    line_start = text.rfind("\n", 0, start) + 1
    prev_start = text.rfind("\n", 0, max(0, line_start - 1)) + 1 if line_start > 0 else 0
    line_end = text.find("\n", end)
    if line_end == -1:
        line_end = len(text)
    cur_line = text[line_start:line_end]
    if _ROUTE_REG_RE.search(cur_line):
        return False

    # 同行上下文优先（前 140 字符至行尾）；仅当同行未出现任何 HTTP method 时回看前一行
    same_window = text[max(line_start, start - 140):line_end]
    m_low = method.lower()
    method_pat = re.compile(
        rf'(?:'
        rf'["\']{method}["\']'
        rf'|http\.Method{method.capitalize()}\b'
        rf'|\.(?:{m_low})\s*\('
        rf'|method\s*[:=]\s*["\']{method}["\']'
        rf')',
        re.IGNORECASE,
    )
    if method_pat.search(same_window):
        return True

    # 若同行显式出现了「其他」HTTP method，判为不匹配（杜绝 GET 命中掩盖 DELETE）
    other_methods = [m for m in ("GET", "POST", "PUT", "DELETE", "PATCH") if m != method]
    other_pat = re.compile(
        r'(?:'
        + "|".join(
            rf'["\']{om}["\']|http\.Method{om.capitalize()}\b|\.{om.lower()}\s*\(|method\s*[:=]\s*["\']{om}["\']'
            for om in other_methods
        )
        + r')',
        re.IGNORECASE,
    )
    if other_pat.search(same_window):
        return False

    # 多行调用（如 Python req(\n "DELETE",\n f"/api/...") 或 Go httptest.NewRequest(\n "POST", ...）
    prev_window = text[max(prev_start, start - 220):start]
    if method_pat.search(prev_window):
        return True
    if other_pat.search(prev_window):
        return False

    # 仅剩 urllib.request.Request(url) 等无显式 method 写法：HTTP 默认 GET（带 data= 为 POST）
    if method == "GET" and "Request(" in same_window and "data=" not in same_window:
        return True
    if method == "POST" and "Request(" in same_window and "data=" in same_window:
        return True
    return False


def hits_api(path, method, corpus):
    """端点 (method, path) 在测试语料中命中的文件列表。"""
    rx = _path_to_regex(path)
    matched = []
    for name, txt in corpus.items():
        for m in rx.finditer(txt):
            if _method_matches_context(method, txt, m.start(), m.end()):
                matched.append(name)
                break
    return matched


def hits_route(path, corpus):
    rx = _path_to_regex(path)
    return [name for name, txt in corpus.items() if rx.search(txt)]


def selftest():
    """反向自测：Method 严格隔离 + f-string/Go 拼接命中 + 路由注册行不误计。"""
    fake_corpus = {
        "a.py": (
            'req("GET", "/api/logs")\n'
            'req("GET", "/api/notes/123")\n'
            'req("POST", f"/api/notes/{nid}/history/{hist_first.get(\'id\')}/restore")\n'
        ),
        "b_test.go": (
            'auth.DELETE("/logs", ClearAdminLogs)\n'
            'doJSON(t, r, "POST", "/api/backup/targets/"+i64toa(cid.ID)+"/run", nil)\n'
        ),
    }
    assert hits_api("/api/logs", "GET", fake_corpus) == ["a.py"], "GET /api/logs 应命中"
    assert hits_api("/api/logs", "DELETE", fake_corpus) == [], "GET 命中与路由注册均不得让 DELETE 假阳性"
    assert hits_api("/api/notes/:id/history/:history_id/restore", "POST", fake_corpus) == ["a.py"], "f-string 内嵌引号/括号参数匹配失败"
    assert hits_api("/api/notes/:id/history", "GET", fake_corpus) == [], "旧前缀截断假阳性复发"
    assert hits_api("/api/backup/targets/:id/run", "POST", fake_corpus) == ["b_test.go"], "Go 字符串拼接参数匹配失败"
    assert hits_api("/api/backup/targets/:id/run", "DELETE", fake_corpus) == [], "POST 不得满足 DELETE"

    apis = parse_backend_apis()
    paths = {(a["path"], a["method"]) for a in apis}
    assert ("/api/upload", "POST") in paths and ("/api/sync/upload", "POST") in paths, "uploadGrp 解析缺失"
    assert ("/api/logs", "DELETE") in paths and ("/api/notes/:id/pin", "PUT") in paths, "2.7.x 端点解析缺失"
    print("[coverage_matrix --selftest] ALL CHECKS PASSED")
    return 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--selftest", action="store_true")
    ap.add_argument("--md", help="输出 Markdown 报告路径")
    ap.add_argument("--check", action="store_true", help="门禁模式：硬缺口数超过 --max-gaps 时返回非 0")
    ap.add_argument("--max-gaps", type=int, default=0, help="允许的最大硬缺口数（默认 0）")
    args = ap.parse_args()

    if args.selftest:
        sys.exit(selftest())

    apis = parse_backend_apis()
    routes = parse_frontend_routes()
    desktop_routes = parse_desktop_transport_routes()
    corpus = collect_corpus()

    api_hit = [(a, hits_api(a["path"], a["method"], corpus)) for a in apis]
    api_cov = [x for x in api_hit if x[1]]
    route_hit = [(r, hits_route(r, corpus)) for r in routes]
    route_cov = [x for x in route_hit if x[1]]

    out = []
    out.append("# 便签项目 · 测试覆盖率矩阵（Method + Path 联合校验）")
    out.append("")
    out.append("> 生成方式：解析 `server/router/router.go`、`web/src/router/index.js` 与 `web/src/api/local/transport.js`，")
    out.append("> 扫描 `scripts/`、`server/*_test.go`、`desktop/*_test.go`、`web/src/__tests__/*.test.js` 语料，")
    out.append("> 以 **(HTTP Method, Path) 联合命中** 判定覆盖（排除路由注册行，消除 GET 掩盖 PUT/DELETE 假阳性）。")
    out.append("")
    out.append("## 一、总体")
    out.append("")
    out.append("| 维度 | 功能点 | 已覆盖 | 未覆盖 | 覆盖率 |")
    out.append("|---|---:|---:|---:|---:|")
    out.append(
        f"| 后端 API 端点（Method+Path） | {len(apis)} | {len(api_cov)} | {len(apis) - len(api_cov)} | "
        f"{len(api_cov) / max(len(apis), 1) * 100:.1f}% |"
    )
    out.append(
        f"| 前端页面路由 | {len(routes)} | {len(route_cov)} | {len(routes) - len(route_cov)} | "
        f"{len(route_cov) / max(len(routes), 1) * 100:.1f}% |"
    )
    out.append(f"| 桌面 LocalTransport 显式接线路由 | {len(desktop_routes)} | — | — | 见 `localTransport.test.js` |")
    out.append("")

    def table(title, items, key):
        out.append(f"## {title}")
        out.append("")
        out.append("| 功能点 | 方法/类型 | 权限层 | 覆盖来源 | 状态 |")
        out.append("|---|---|---|---|---|")
        for it, src in items:
            name = it[key] if isinstance(it, dict) else it
            method = it.get("method", "页面") if isinstance(it, dict) else "页面"
            layer = it.get("layer", "-") if isinstance(it, dict) else "-"
            if src:
                mark = "✅"
                srcs = "、".join(
                    os.path.basename(s).replace(".py", "").replace(".go", "").replace(".js", "")
                    for s in src[:3]
                )
                if len(src) > 3:
                    srcs += f" 等 {len(src)} 处"
            else:
                mark = "❌"
                srcs = "—"
            out.append(f"| `{name}` | {method} | {layer} | {srcs} | {mark} |")
        out.append("")

    table("二、后端 API 覆盖明细", api_hit, "path")
    table("三、前端页面路由覆盖明细", route_hit, "path")

    out.append("## 四、缺口汇总")
    out.append("")
    gaps = [(it["method"], it["path"]) for it, s in api_hit if not s]
    rgaps = [it for it, s in route_hit if not s]
    if gaps or rgaps:
        for m, g in gaps:
            out.append(f"- ❌ 后端未覆盖：`{m} {g}`")
        for g in rgaps:
            out.append(f"- ❌ 前端未覆盖：`{g}`")
    else:
        out.append("- 无硬缺口（全部后端 API 与前端路由均有对应 Method+Path 测试调用）")
    out.append("")

    text = "\n".join(out)
    print(text)

    if args.md:
        with open(args.md, "w", encoding="utf-8") as f:
            f.write(text)
        print(f"\n[OK] 已写入 {args.md}")

    total_gaps = len(gaps) + len(rgaps)
    if args.check and total_gaps > args.max_gaps:
        print(f"\n[FAIL] 覆盖率矩阵硬缺口 {total_gaps} > 允许上限 {args.max_gaps}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()

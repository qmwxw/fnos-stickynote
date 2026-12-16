#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""巨型文件门禁（hotspot lines）——.vue 800 行 / .go 700 行软上限的机器化执行（开发纪律 §5.1）。

单一事实源位于 src/scripts/hotspot_lines.py（CI 与本地 tools/ 包装器共用）：
  1. 扫描 web/src 下全部 *.vue（软上限 800 行）
  2. 扫描 server/ 与 desktop/ 下全部非测试 *.go（排除 *_test.go；软上限 700 行）
  3. 实测行数超限且未在 docs/技术债清单.md「索引」表登记（类别=巨型文件，状态!=已偿还）→ FAIL
  4. 已登记文件行数与清单登记值漂移 → WARN（提示刷新，不阻断）
  5. 豁免登记文件缺少「文件行数豁免登记」注释 → WARN（仅提醒，不阻断）

用法：
  python scripts/hotspot_lines.py                 # 全量扫描
  python scripts/hotspot_lines.py --selftest      # 合成树反向自测（.vue + .go 必红/必绿/漂移）
退出码：0 全过（WARN 不阻断）；1 存在 FAIL。
"""

import os
import re
import sys
import tempfile

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")

VUE_LIMIT = 800
GO_LIMIT = 700

SRC_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB_SRC = os.path.join(SRC_ROOT, "web", "src")
GO_DIRS = [
    os.path.join(SRC_ROOT, "server"),
    os.path.join(SRC_ROOT, "desktop"),
]
TD_FILE = os.path.join(SRC_ROOT, "docs", "技术债清单.md")

SKIP_DIRS = {
    "node_modules", "dist", "dist-desktop", "build", "release",
    "vendor", "static", "frontend", ".git", "__pycache__",
}

_results = []


def ok(msg):
    _results.append(("OK", msg))


def warn(msg):
    _results.append(("WARN", msg))


def bad(msg):
    _results.append(("BAD", msg))


def load_exempt_files():
    """从 docs/技术债清单.md 索引表提取在案（非已偿还）的 .vue / .go 豁免登记与行数。"""
    if not os.path.isfile(TD_FILE):
        bad(f"找不到技术债清单：{TD_FILE}")
        return {}
    exempt = {}
    in_table = False
    for line in open(TD_FILE, encoding="utf-8"):
        s = line.strip()
        if s.startswith("|") and "---" in s:
            in_table = True
            continue
        if in_table:
            if not s.startswith("|"):
                in_table = False
                continue
            cells = [c.strip() for c in s.strip("|").split("|")]
            if len(cells) >= 4 and "巨型文件" in cells[1]:
                if "已偿还" in cells[3]:
                    continue
                m = re.search(r"`?([A-Za-z0-9_./\\-]+\.(?:vue|go))`?", cells[2])
                if m:
                    key = m.group(1).replace("\\", "/")
                    n = re.search(r"(\d+)\s*行", cells[2])
                    line_cnt = int(n.group(1)) if n else None
                    exempt[key] = line_cnt
                    # 同时登记 basename 兼容历史仅写文件名的登记方式
                    base = os.path.basename(key)
                    exempt.setdefault(base, line_cnt)
    return exempt


def _match_exempt(rel_posix, filename, exempt):
    if rel_posix in exempt:
        return rel_posix, exempt[rel_posix]
    if filename in exempt:
        return filename, exempt[filename]
    return None, None


def _check_file(path, limit, exempt):
    with open(path, encoding="utf-8", errors="replace") as f:
        n = sum(1 for _ in f)
    if n <= limit:
        return
    fn = os.path.basename(path)
    try:
        rel = os.path.relpath(path, SRC_ROOT).replace("\\", "/")
    except ValueError:
        rel = fn
    matched_key, reg = _match_exempt(rel, fn, exempt)
    if matched_key is None:
        bad(f"{rel} 实测 {n} 行 > {limit} 且未在技术债清单登记")
        return
    if reg is not None and reg != n:
        warn(f"{rel} 实测 {n} 行，登记 {reg} 行（漂移，请刷新技术债清单登记值）")
    else:
        ok(f"{rel} {n} 行（已登记豁免，上限 {limit}）")
    with open(path, encoding="utf-8", errors="replace") as f:
        head = f.read(800)
    if "文件行数豁免登记" not in head:
        warn(f"{rel} 缺文件头「文件行数豁免登记」注释")


def scan(exempt):
    vue_count = 0
    if os.path.isdir(WEB_SRC):
        for dp, dns, fns in os.walk(WEB_SRC):
            dns[:] = [d for d in dns if d not in SKIP_DIRS]
            for fn in sorted(fns):
                if not fn.endswith(".vue"):
                    continue
                vue_count += 1
                _check_file(os.path.join(dp, fn), VUE_LIMIT, exempt)

    go_count = 0
    for base in GO_DIRS:
        if not os.path.isdir(base):
            continue
        for dp, dns, fns in os.walk(base):
            dns[:] = [d for d in dns if d not in SKIP_DIRS]
            for fn in sorted(fns):
                if not fn.endswith(".go") or fn.endswith("_test.go"):
                    continue
                go_count += 1
                _check_file(os.path.join(dp, fn), GO_LIMIT, exempt)

    return vue_count, go_count


def selftest():
    """合成树反向自测：未登记 .vue/.go 必红、登记后必绿、已偿还条目不生效、漂移必 WARN。"""
    global SRC_ROOT, WEB_SRC, GO_DIRS, TD_FILE
    orig = (SRC_ROOT, WEB_SRC, GO_DIRS, TD_FILE)
    try:
        with tempfile.TemporaryDirectory() as tmp:
            SRC_ROOT = tmp
            WEB_SRC = os.path.join(tmp, "web", "src")
            go_srv = os.path.join(tmp, "server")
            GO_DIRS = [go_srv]
            TD_FILE = os.path.join(tmp, "docs", "技术债清单.md")
            os.makedirs(WEB_SRC)
            os.makedirs(go_srv)
            os.makedirs(os.path.dirname(TD_FILE))

            big_vue = "\n".join("x" for _ in range(VUE_LIMIT + 1))
            big_go = "\n".join("// x" for _ in range(GO_LIMIT + 1))
            open(os.path.join(WEB_SRC, "Fake.vue"), "w", encoding="utf-8").write(big_vue)
            open(os.path.join(WEB_SRC, "Reg.vue"), "w", encoding="utf-8").write(
                "<!-- 文件行数豁免登记 -->\n" + big_vue)
            open(os.path.join(go_srv, "bad_go.go"), "w", encoding="utf-8").write(big_go)
            open(os.path.join(go_srv, "ok_go.go"), "w", encoding="utf-8").write(
                "// 文件行数豁免登记\n" + big_go)
            open(os.path.join(go_srv, "huge_test.go"), "w", encoding="utf-8").write(big_go)
            open(TD_FILE, "w", encoding="utf-8").write(
                "| ID | 类别 | 主题 | 状态 | 登记版本 | 追踪位置 |\n"
                "|----|------|------|------|---------|---------|\n"
                f"| X0 | 巨型文件 | `Reg.vue` {VUE_LIMIT + 2} 行（软上限 {VUE_LIMIT}） | 挂账 | t | t |\n"
                f"| X1 | 巨型文件 | `server/ok_go.go` {GO_LIMIT + 2} 行（软上限 {GO_LIMIT}） | 挂账 | t | t |\n"
                f"| X2 | 巨型文件 | `Fake.vue` {VUE_LIMIT + 1} 行 | 已偿还 @v2.0.0 | t | t |\n"
            )

            del _results[:]
            vc, gc = scan(load_exempt_files())
            fails = [m for lvl, m in _results if lvl == "BAD"]
            assert any("Fake.vue" in m for m in fails), "未登记/已偿还 .vue 未被拦截"
            assert any("bad_go.go" in m for m in fails), "未登记 .go 未被拦截"
            assert not any("Reg.vue" in m and lvl == "BAD" for lvl, m in _results), "已登记 .vue 被误拦"
            assert not any("ok_go.go" in m and lvl == "BAD" for lvl, m in _results), "已登记 .go 被误拦"
            assert not any("huge_test.go" in m for _, m in _results), "测试文件 *_test.go 不应纳入扫描"

            # 漂移检测：登记 700 行，实测 702 行 → WARN
            open(TD_FILE, "w", encoding="utf-8").write(
                "| ID | 类别 | 主题 | 状态 | 登记版本 | 追踪位置 |\n"
                "|----|------|------|------|---------|---------|\n"
                f"| X0 | 巨型文件 | `Reg.vue` 700 行 | 挂账 | t | t |\n"
                f"| X1 | 巨型文件 | `server/ok_go.go` 600 行 | 挂账 | t | t |\n"
            )
            del _results[:]
            scan(load_exempt_files())
            assert any(lvl == "WARN" and "Reg.vue" in m and "漂移" in m for lvl, m in _results), ".vue 漂移未告警"
            assert any(lvl == "WARN" and "ok_go.go" in m and "漂移" in m for lvl, m in _results), ".go 漂移未告警"
        print(f"[hotspot_lines --selftest] ALL CHECKS PASSED (vue={vc}, go={gc})")
        return 0
    finally:
        SRC_ROOT, WEB_SRC, GO_DIRS, TD_FILE = orig


def main():
    if "--selftest" in sys.argv:
        sys.exit(selftest())
    exempt = load_exempt_files()
    if not exempt and any(lvl == "BAD" for lvl, _ in _results):
        print("\n".join(f"[{lvl}] {m}" for lvl, m in _results))
        sys.exit(1)
    vc, gc = scan(exempt)
    n_bad = sum(1 for lvl, _ in _results if lvl == "BAD")
    n_warn = sum(1 for lvl, _ in _results if lvl == "WARN")
    print(f"\n扫描 .vue {vc} 个（上限 {VUE_LIMIT}） + .go {gc} 个（上限 {GO_LIMIT}，不含 *_test.go）")
    for lvl, m in _results:
        print(f"  [{lvl}] {m}")
    print(f"门禁结论：{'FAIL' if n_bad else 'PASS'}（FAIL={n_bad}, WARN={n_warn}）")
    sys.exit(1 if n_bad else 0)


if __name__ == "__main__":
    main()

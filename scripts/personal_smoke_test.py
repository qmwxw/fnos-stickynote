# -*- coding: utf-8 -*-
"""个人笔记端到端冒烟：免登录个人会话、免密钥 MCP、通用附件、网络边界与标准模式兼容。"""
import base64
import hashlib
import http.client
import json
import os
import shutil
import sqlite3
import socket
import subprocess
import sys
import tempfile
import time
import urllib.parse

BIN = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "release", "2.7.6", "sticky-note"
)
WEB = sys.argv[2] if len(sys.argv) > 2 else os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "web", "dist"
)

PORT = 0
BASE = ""
passed, failed = [], []


def free_port():
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def redact(text):
    text = str(text)
    if len(text) > 400:
        text = text[:400] + "..."
    return text


def check(name, cond, detail=""):
    (passed if cond else failed).append(name)
    print(f"  {'PASS' if cond else 'FAIL'}  {name}" + (f"  | {redact(detail)}" if detail and not cond else ""))


class UnixHTTPConnection(http.client.HTTPConnection):
    def __init__(self, sock_path, host="localhost", timeout=15):
        super().__init__(host, timeout=timeout)
        self._sock_path = sock_path

    def connect(self):
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(self.timeout)
        s.connect(self._sock_path)
        self.sock = s


def request(method, path, body=None, headers=None, raw_body=None, unix=None):
    h = {}
    if body is not None or raw_body is not None:
        h["Content-Type"] = "application/json"
    if headers:
        h.update(headers)
    payload = raw_body
    if body is not None:
        payload = json.dumps(body).encode("utf-8")
    if unix:
        conn = UnixHTTPConnection(unix)
    else:
        conn = http.client.HTTPConnection(BASE, timeout=20)
    conn.request(method, path, payload, h)
    resp = conn.getresponse()
    data = resp.read()
    resp_headers = {}
    set_cookies = {}
    for k, v in resp.getheaders():
        resp_headers[k.lower()] = v
        if k.lower() == "set-cookie":
            first = v.split(";")[0]
            if "=" in first:
                n, val = first.split("=", 1)
                set_cookies[n] = val
    conn.close()
    try:
        j = json.loads(data.decode("utf-8"))
    except Exception:
        j = None
    return resp.status, j, resp_headers, data, set_cookies


def multipart_body(filename, content, content_type="application/octet-stream", field="file"):
    boundary = "----snpersonal" + hashlib.md5(os.urandom(16)).hexdigest()
    parts = []
    parts.append(f"--{boundary}\r\n".encode())
    parts.append(
        f'Content-Disposition: form-data; name="{field}"; filename="{filename}"\r\n'.encode("utf-8")
    )
    parts.append(f"Content-Type: {content_type}\r\n\r\n".encode())
    parts.append(content)
    parts.append(f"\r\n--{boundary}--\r\n".encode())
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


def upload(path, filename, content, token=None, content_type="application/octet-stream", unix=None):
    body, ctype = multipart_body(filename, content, content_type)
    headers = {"Content-Type": ctype}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    return request("POST", path, headers=headers, raw_body=body, unix=unix)


def start_server(data_dir, env_overrides=None, socket_path=""):
    global PORT, BASE
    PORT = free_port()
    BASE = f"127.0.0.1:{PORT}"
    env = dict(os.environ)
    for k in ("JWT_SECRET", "PERSONAL_MODE", "AUTH_MODE", "PERSONAL_USER_ID",
              "PERSONAL_ALLOW_LOOPBACK", "PERSONAL_TRUSTED_CIDRS", "LOCAL_AUTH_CIDRS", "TRIM_APPDEST"):
        env.pop(k, None)
    env["NOTEPAD_DISABLE_RATE_LIMIT"] = "1"
    if env_overrides:
        env.update(env_overrides)
    log_path = os.path.join(data_dir, "smoke-server.log")
    log_file = open(log_path, "ab")
    args = [BIN, f"-port={PORT}", f"-data-dir={data_dir}",
            f"-upload-dir={os.path.join(data_dir, 'upload')}", f"-socket={socket_path}"]
    if os.path.isdir(WEB):
        args.append(f"-web-dir={WEB}")
    proc = subprocess.Popen(args, stdout=log_file, stderr=subprocess.STDOUT, env=env)
    for _ in range(100):
        if proc.poll() is not None:
            log_file.close()
            with open(log_path, "rb") as f:
                raise RuntimeError("server exited early: " + f.read().decode("utf-8", "replace")[-1000:])
        try:
            s, _, _, _, _ = request("GET", "/api/health")
            if s == 200:
                return proc, log_file
        except Exception:
            pass
        time.sleep(0.15)
    proc.terminate()
    log_file.close()
    raise RuntimeError("server did not start")


def stop_server(proc, log_file):
    proc.terminate()
    try:
        proc.wait(timeout=6)
    except Exception:
        proc.kill()
        proc.wait(timeout=3)
    try:
        log_file.close()
    except Exception:
        pass


def mcp_call(method, params=None, req_id=1, headers=None, unix=None):
    payload = {"jsonrpc": "2.0", "method": method}
    if req_id is not None:
        payload["id"] = req_id
    if params is not None:
        payload["params"] = params
    return request("POST", "/mcp", body=payload, headers=headers, unix=unix)


def mcp_tool(name, arguments=None, headers=None, unix=None):
    s, j, _, raw, _ = mcp_call("tools/call", {"name": name, "arguments": arguments or {}}, headers=headers, unix=unix)
    if not isinstance(j, dict):
        return s, None, False, None, raw
    if j.get("error"):
        return s, None, True, j["error"], raw
    result = j.get("result") or {}
    content = result.get("content") or []
    text = content[0].get("text", "") if content else ""
    parsed = None
    try:
        parsed = json.loads(text)
    except Exception:
        pass
    return s, parsed, bool(result.get("isError")), text, raw


def mcp_json(name, arguments=None, **kwargs):
    s, parsed, is_err, text, raw = mcp_tool(name, arguments, **kwargs)
    if s != 200 or is_err or parsed is None:
        raise AssertionError(f"MCP {name} failed status={s} isError={is_err} text={text} raw={raw[:300]}")
    return parsed


def personal_session(unix=None):
    return request("POST", "/api/auth/personal-session", body={}, unix=unix)


def auth_get(path, token, unix=None, headers=None):
    h = {"Authorization": f"Bearer {token}"}
    if headers:
        h.update(headers)
    return request("GET", path, headers=h, unix=unix)


def auth_json(method, path, token, body=None, unix=None, headers=None):
    h = {"Authorization": f"Bearer {token}"}
    if headers:
        h.update(headers)
    return request(method, path, body=body, headers=h, unix=unix)


def png_1x1():
    return bytes.fromhex(
        "89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c489"
        "0000000d49444154789c6360606060000000050001a5f645400000000049454e44ae426082"
    )


def phase_personal_full():
    print("== 1. 默认个人模式：免登录会话、业务 API、附件与 MCP ==")
    data_dir = tempfile.mkdtemp(prefix="sn-personal-smoke-")
    proc, log = start_server(data_dir, {"PERSONAL_ALLOW_LOOPBACK": "1"})
    try:
        s, j, headers, _, _ = request("GET", "/api/health")
        check("健康检查 200", s == 200 and isinstance(j, dict), f"status={s} body={j}")

        s, j, _, _, _ = request("GET", "/api/auth/setup-status")
        check("setup-status 报告个人模式且无需初始化",
              s == 200 and j.get("personal_mode") is True and j.get("needs_setup") is False, str(j))

        s, j, headers, _, sc = personal_session()
        check("免登录 personal-session 返回 enabled 与双 token",
              s == 200 and j.get("enabled") is True and j.get("access_token") and j.get("refresh_token"), str(j)[:200])
        check("personal-session 设置访问 cookie", "access_token" in sc and "refresh_token" in sc, str(sc))
        check("personal-session 不缓存", "no-store" in (headers.get("cache-control") or ""), str(headers.get("cache-control")))
        user = (j or {}).get("user") or {}
        check("个人账号稳定且为管理员", user.get("username") == "personal" and user.get("role") == "admin", str(user))
        token = j["access_token"]
        user_id = user["id"]

        s, j, _, _, _ = request("GET", "/api/notes")
        check("无 token 访问业务 API 仍为 401", s == 401, f"status={s}")
        s, j, _, _, _ = auth_get("/api/notes", token)
        check("个人 token 访问笔记列表 200", s == 200 and isinstance(j, dict), f"status={s} body={str(j)[:160]}")

        s, j, _, _, _ = request("POST", "/api/auth/personal-session", body={}, headers={"Sec-Fetch-Site": "cross-site"})
        check("跨站 personal-session 被拒绝 403", s == 403 and j.get("enabled") is False, f"status={s} body={j}")
        s, j, _, _, _ = request("POST", "/api/auth/personal-session", body={}, headers={"Origin": "http://evil.example"})
        check("跨域 Origin personal-session 被拒绝 403", s == 403, f"status={s} body={j}")
        s, _, _, _, _ = request("POST", "/mcp", body={"jsonrpc": "2.0", "id": 1, "method": "ping"},
                                headers={"Sec-Fetch-Site": "cross-site"})
        check("跨站 MCP 被拒绝 403", s == 403, f"status={s}")

        # 文件夹 / 标签 / 笔记 / 历史 / 回收站 / 批量
        s, folder, _, _, _ = auth_json("POST", "/api/folders", token, {"name": "工作"})
        check("创建文件夹 201", s == 201 and folder.get("id"), f"status={s} body={folder}")
        folder_id = folder["id"]
        s, _, _, _, _ = auth_json("PUT", f"/api/folders/{folder_id}", token, {"name": "工作资料"})
        check("重命名文件夹 200", s == 200, f"status={s}")
        s, j, _, _, _ = auth_json("GET", "/api/folders", token)
        check("文件夹列表包含重命名结果", s == 200 and any(f.get("name") == "工作资料" for f in j.get("folders", [])), str(j))

        s, j, _, _, _ = auth_json("POST", "/api/notes/tags", token, {"name": "项目"})
        check("创建标签 201", s == 201 and j.get("tag") == "项目", f"status={s} body={j}")
        s, j, _, _, _ = auth_json("PUT", "/api/notes/tags", token, {"old_tag": "项目", "new_tag": "工程"})
        check("重命名标签 200", s == 200 and j.get("updated", 0) >= 0, f"status={s} body={j}")
        s, j, _, _, _ = auth_json("PUT", "/api/notes/tags/move", token, {"tag": "工程", "position": "top"})
        check("标签排序接口 200", s == 200, f"status={s} body={j}")

        xss = '<p>正文</p><script>alert(1)</script><img src="x" onerror="alert(2)"><p><a href="/uploads/x.txt?download=1" class="sn-attachment-card">📎 x</a></p>'
        s, note, _, _, _ = auth_json("POST", "/api/notes", token, {
            "title": "集成测试笔记", "content": xss, "tags": "工程", "folder_id": folder_id
        })
        check("创建笔记 201", s == 201 and note.get("id"), f"status={s} body={note}")
        note_id = note["id"]
        content = note.get("content", "")
        check("内容消毒移除脚本与事件属性", "<script" not in content.lower() and "onerror" not in content.lower(), content)
        check("附件卡片链接与 class 保留", "/uploads/x.txt?download=1" in content and 'class="sn-attachment-card"' in content, content)

        s, j, _, _, _ = auth_json("PUT", f"/api/notes/{note_id}", token, {
            "title": "集成测试笔记 v2", "content": "<p>第二版</p>", "tags": "工程", "version": 1
        })
        check("更新笔记 200 且版本递增", s == 200 and j.get("version", 0) > 1, f"status={s} body={j}")
        v2 = j.get("version")
        s, j, _, _, _ = auth_json("PUT", f"/api/notes/{note_id}", token, {
            "title": "冲突覆盖", "content": "<p>不应覆盖</p>", "tags": "", "version": 1
        })
        check("过期 version 更新返回 409", s == 409 and j.get("remote_version") == v2, f"status={s} body={j}")
        s, j, _, _, _ = auth_get(f"/api/notes/{note_id}", token)
        check("冲突后正文保持未被覆盖", s == 200 and "第二版" in j.get("content", ""), str(j)[:200])

        s, j, _, _, _ = auth_get(f"/api/notes/{note_id}/history?page=1&page_size=10", token)
        history = j.get("history") or []
        check("历史列表包含保存前快照", s == 200 and len(history) >= 1, f"status={s} body={str(j)[:200]}")
        hid = history[0]["id"] if history else 0
        s, hdetail, _, _, _ = auth_get(f"/api/notes/{note_id}/history/{hid}", token)
        check("历史详情可读取", s == 200 and hdetail.get("id") == hid, f"status={s}")
        s, j, _, _, _ = auth_json("POST", f"/api/notes/{note_id}/history/{hid}/restore", token, {"version": 1})
        check("历史恢复使用过期 version 返回 409", s == 409, f"status={s} body={j}")
        s, j, _, _, _ = auth_json("POST", f"/api/notes/{note_id}/history/{hid}/restore", token, {"version": v2})
        check("历史恢复成功且版本递增", s == 200 and j.get("version", 0) > v2, f"status={s} body={str(j)[:200]}")
        v3 = j["version"]

        s, j, _, _, _ = auth_get("/api/notes?q=" + urllib.parse.quote("集成测试"), token)
        check("全文搜索命中笔记", s == 200 and any(n.get("id") == note_id for n in j.get("notes", [])), str(j)[:200])
        s, j, _, _, _ = auth_get(f"/api/notes?folder_id={folder_id}", token)
        check("文件夹过滤命中笔记", s == 200 and any(n.get("id") == note_id for n in j.get("notes", [])), str(j)[:200])

        s, j, _, _, _ = auth_json("PUT", f"/api/notes/{note_id}/folder", token, {"folder_id": 0})
        check("移动笔记到默认文件夹 200", s == 200 and j.get("version", 0) > v3, f"status={s} body={j}")
        s, j, _, _, _ = auth_json("PUT", f"/api/notes/{note_id}/folder", token, {"folder_id": folder_id})
        check("移动笔记回自定义文件夹 200", s == 200, f"status={s} body={j}")

        # 通用附件
        txt_bytes = "月度报告正文\nline2".encode("utf-8")
        txt_sha = hashlib.sha256(txt_bytes).hexdigest()
        s, up_txt, _, _, _ = upload("/api/upload", "月度报告.txt", txt_bytes, token=token, content_type="text/plain")
        check("上传中文名 TXT 附件 200", s == 200 and up_txt.get("filename") and up_txt.get("original_name") == "月度报告.txt",
              f"status={s} body={up_txt}")
        check("附件元数据 size/mime/sha256 正确",
              up_txt.get("size") == len(txt_bytes) and up_txt.get("mime", "").startswith("text/plain") and up_txt.get("sha256") == txt_sha,
              str(up_txt))
        txt_name = up_txt["filename"]

        pdf_bytes = b"%PDF-1.4\n%fake pdf for smoke\n"
        s, up_pdf, _, _, _ = upload("/api/upload", "项目报告.pdf", pdf_bytes, token=token, content_type="application/pdf")
        check("上传 PDF 附件 200", s == 200 and up_pdf.get("original_name") == "项目报告.pdf", f"status={s} body={up_pdf}")
        pdf_name = up_pdf["filename"]

        zip_bytes = b"PK\x03\x04fakezip"
        s, up_zip, _, _, _ = upload("/api/upload", "归档.zip", zip_bytes, token=token)
        check("上传 ZIP 附件 200", s == 200 and up_zip.get("original_name") == "归档.zip", f"status={s} body={up_zip}")
        zip_name = up_zip["filename"]

        png_bytes = png_1x1()
        s, up_png, _, _, _ = upload("/api/upload", "图片.png", png_bytes, token=token, content_type="image/png")
        check("上传图片附件 200", s == 200 and up_png.get("mime") == "image/png", f"status={s} body={up_png}")
        png_name = up_png["filename"]

        for bad_name in ("x.html", "x.svg", "x.js", "x.css"):
            s, j, _, _, _ = upload("/api/upload", bad_name, b"active content", token=token)
            check(f"拒绝可执行同源类型上传 {bad_name}", s == 400, f"status={s} body={j}")

        s, list_j, _, _, _ = auth_get("/api/attachments?page=1&page_size=2", token)
        check("附件列表分页返回元数据", s == 200 and len(list_j.get("items", [])) == 2 and list_j.get("total") == 4,
              f"status={s} body={str(list_j)[:240]}")

        # 关联附件到笔记（使用附件卡片）
        link_html = f'<p>附件：</p><p><a href="/uploads/{txt_name}?download=1" class="sn-attachment-card">📎 月度报告</a></p>'
        s, j, _, _, _ = auth_json("GET", f"/api/notes/{note_id}", token)
        cur_ver = j["version"]
        s, j, _, _, _ = auth_json("PUT", f"/api/notes/{note_id}", token, {
            "title": "集成测试笔记 v2", "content": link_html, "tags": "工程", "version": cur_ver
        })
        check("笔记关联附件链接更新成功", s == 200, f"status={s} body={j}")
        cur_ver = j.get("version", cur_ver + 1)

        s, j, _, _, _ = auth_get(f"/api/attachments?note_id={note_id}", token)
        linked = j.get("items", []) if isinstance(j, dict) else []
        check("按笔记过滤附件并包含关联信息",
              s == 200 and any(i.get("filename") == txt_name and any(ref.get("id") == note_id for ref in i.get("notes", [])) for i in linked),
              f"status={s} body={str(j)[:300]}")

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{txt_name}", token)
        cd = hdrs.get("content-disposition", "")
        check("通用附件默认 attachment 下载", s == 200 and cd.startswith("attachment") and raw == txt_bytes,
              f"status={s} cd={cd}")
        check("中文文件名 RFC 5987 编码", "filename*=utf-8''" in cd.lower() and "%E6%9C%88" in cd.upper(), cd)
        check("通用附件下载带 nosniff", hdrs.get("x-content-type-options") == "nosniff", str(hdrs))

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{txt_name}?preview=1", token)
        check("文本附件受控预览",
              s == 200 and hdrs.get("content-type", "").startswith("text/plain") and hdrs.get("content-disposition", "").startswith("inline")
              and "sandbox" in hdrs.get("content-security-policy", "") and raw == txt_bytes,
              f"status={s} headers={hdrs}")

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{pdf_name}?preview=1", token)
        check("PDF 隔离预览",
              s == 200 and hdrs.get("content-type") == "application/pdf" and hdrs.get("content-disposition", "").startswith("inline")
              and "sandbox" in hdrs.get("content-security-policy", "") and raw == pdf_bytes,
              f"status={s} headers={hdrs}")

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{pdf_name}", token)
        check("PDF 默认仍为附件下载",
              s == 200 and hdrs.get("content-disposition", "").startswith("attachment")
              and hdrs.get("content-type") == "application/octet-stream" and raw == pdf_bytes,
              f"status={s} headers={hdrs}")

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{zip_name}?preview=1", token)
        check("压缩包始终下载不可预览",
              s == 200 and hdrs.get("content-disposition", "").startswith("attachment")
              and hdrs.get("x-content-type-options") == "nosniff" and raw == zip_bytes,
              f"status={s} headers={hdrs}")

        s, _, hdrs, raw, _ = auth_get(f"/uploads/{png_name}", token)
        check("图片默认内联显示",
              s == 200 and hdrs.get("content-type") == "image/png" and "content-disposition" not in hdrs and raw == png_bytes,
              f"status={s} headers={hdrs}")
        s, _, hdrs, _, _ = auth_get(f"/uploads/{png_name}?download=1", token)
        check("图片 download=1 强制下载", s == 200 and hdrs.get("content-disposition", "").startswith("attachment"), str(hdrs))

        s, j, _, _, _ = auth_json("DELETE", f"/api/attachments/{txt_name}", token)
        check("被引用附件拒绝删除 409 ATTACHMENT_IN_USE", s == 409 and j.get("code") == "ATTACHMENT_IN_USE", f"status={s} body={j}")
        s, unused, _, _, _ = upload("/api/upload", "未使用.txt", b"unused", token=token)
        unused_name = unused["filename"]
        s, j, _, _, _ = auth_json("DELETE", f"/api/attachments/{unused_name}", token)
        check("未引用附件可删除 200", s == 200, f"status={s} body={j}")
        s, _, _, _, _ = auth_get(f"/uploads/{unused_name}", token)
        check("删除后的附件下载 404", s == 404, f"status={s}")

        # 回收站 / 批量
        s, note2, _, _, _ = auth_json("POST", "/api/notes", token, {"title": "回收测试一", "content": "<p>t1</p>"})
        note3_id = None
        s, note3, _, _, _ = auth_json("POST", "/api/notes", token, {"title": "回收测试二", "content": "<p>t2</p>"})
        note2_id, note3_id = note2["id"], note3["id"]
        s, j, _, _, _ = auth_json("POST", "/api/notes/batch-delete", token, {"ids": [note2_id, note3_id]})
        check("批量删除接口 200", s == 200 and j.get("deleted") == 2, f"status={s} body={j}")
        s, j, _, _, _ = auth_get("/api/trash/notes?page=1&page_size=10", token)
        trash_notes = j.get("notes", []) if isinstance(j, dict) else []
        check("回收站列出已删除笔记", s == 200 and len(trash_notes) >= 2, f"status={s} body={str(j)[:240]}")
        s, j, _, _, _ = auth_json("POST", f"/api/notes/{note2_id}/restore", token)
        check("回收站恢复笔记 200", s == 200, f"status={s} body={j}")
        s, j, _, _, _ = auth_json("DELETE", f"/api/notes/{note2_id}", token)
        check("删除笔记进入回收站 200", s == 200, f"status={s} body={j}")
        s, j, _, _, _ = auth_json("DELETE", f"/api/notes/{note2_id}/permanent", token)
        check("彻底删除回收站笔记 200", s == 200, f"status={s} body={j}")

        # MCP
        s, _, _, _, _ = request("GET", "/mcp")
        check("GET /mcp 返回 405", s == 405, f"status={s}")
        s, _, _, _, _ = request("DELETE", "/mcp")
        check("DELETE /mcp 返回 405", s == 405, f"status={s}")

        for proto in ("2025-03-26", "2025-06-18", "2025-11-25"):
            s, j, hdrs, _, _ = mcp_call("initialize", {"protocolVersion": proto, "capabilities": {}}, 99)
            info = (j or {}).get("result", {}).get("serverInfo", {})
            check(f"MCP initialize 协商 {proto}",
                  s == 200 and (j or {}).get("result", {}).get("protocolVersion") == proto
                  and info.get("name") == "stickynote-personal" and info.get("version") == "2.7.6",
                  f"status={s} body={j}")
            check("MCP 响应 no-store", "no-store" in (hdrs.get("cache-control") or ""), str(hdrs.get("cache-control")))

        s, j, _, _, _ = mcp_call("notifications/initialized", None, None)
        check("MCP notifications/initialized 返回 202", s == 202, f"status={s} body={j}")
        s, j, _, _, _ = mcp_call("ping", None, 7)
        check("MCP ping 返回空结果", s == 200 and j.get("result") == {}, f"status={s} body={j}")

        s, j, _, _, _ = mcp_call("tools/list", None, 8)
        tools = (j or {}).get("result", {}).get("tools", [])
        tool_names = [t.get("name") for t in tools]
        expected_tools = {
            "note_list", "note_search", "note_recent", "note_get", "note_create", "note_update", "note_append",
            "note_move", "note_trash", "note_restore", "note_delete_permanent", "note_batch_delete", "note_batch_move",
            "folder_list", "folder_create", "folder_update", "folder_delete",
            "tag_list", "tag_create", "tag_delete", "tag_rename", "tag_move",
            "history_list", "history_get", "history_restore",
            "trash_list", "trash_empty",
            "attachment_list", "attachment_upload", "attachment_link", "attachment_download", "attachment_delete",
        }
        check("MCP tools/list 返回全部 32 个工具", s == 200 and expected_tools.issubset(set(tool_names)) and len(tool_names) == 32,
              f"status={s} got={len(tool_names)} missing={expected_tools - set(tool_names)}")
        check("MCP 工具 schema 禁止未知字段",
              bool(tools) and all(t.get("inputSchema", {}).get("additionalProperties") is False for t in tools), str(tool_names[:5]))

        s, j, _, _, _ = mcp_call("tools/call", {"name": "note_get", "arguments": {"id": note_id, "extra": 1}}, 9)
        check("MCP 未知参数被拒绝 -32602",
              s == 200 and (j.get("error") or {}).get("code") == -32602, f"status={s} body={j}")
        s, j, _, _, _ = mcp_call("tools/call", {"name": "note_get", "arguments": {}}, 10)
        check("MCP 缺少必填参数被拒绝 -32602",
              s == 200 and (j.get("error") or {}).get("code") == -32602, f"status={s} body={j}")

        created = mcp_json("note_create", {"title": "MCP 笔记", "content": "<p>mcp-one</p>", "tags": "mcp", "folder_id": folder_id})
        mcp_id = created["id"]
        fetched = mcp_json("note_get", {"id": mcp_id})
        check("MCP note_create/note_get 生效", fetched.get("title") == "MCP 笔记" and fetched.get("folder_id") == folder_id, str(fetched)[:240])

        updated = mcp_json("note_update", {"id": mcp_id, "title": "MCP 笔记", "content": "<p>mcp-two</p>", "tags": "mcp", "version": 1})
        check("MCP note_update 版本递增", updated.get("version", 0) > 1, str(updated))
        s, _, is_err, text, _ = mcp_tool("note_update", {"id": mcp_id, "title": "冲突", "content": "<p>bad</p>", "tags": "", "version": 1})
        conflict_text = str(text).lower()
        check("MCP note_update 过期版本冲突不覆盖",
              is_err and ("conflict" in conflict_text or "remote_version" in conflict_text or "版本" in conflict_text),
              f"isError={is_err} text={str(text)[:200]}")
        fetched = mcp_json("note_get", {"id": mcp_id})
        check("MCP 冲突后笔记内容未覆盖", "mcp-two" in fetched.get("content", ""), str(fetched)[:200])

        appended = mcp_json("note_append", {"id": mcp_id, "text": "附加段落", "version": updated["version"]})
        check("MCP note_append 成功并递增版本", appended.get("version", 0) > updated["version"], str(appended))
        s, _, is_err, text, _ = mcp_tool("note_append", {"id": mcp_id, "text": "旧版追加", "version": updated["version"]})
        check("MCP note_append 过期版本被拒绝", is_err and "Version conflict" in str(text), f"isError={is_err} text={str(text)[:160]}")

        f2 = mcp_json("folder_create", {"name": "MCP 文件夹"})
        f2_id = f2["id"]
        mcp_json("folder_update", {"id": f2_id, "name": "MCP 文件夹改名"})
        folders = mcp_json("folder_list").get("folders", [])
        check("MCP 文件夹创建/改名/列表", any(f.get("id") == f2_id and f.get("name") == "MCP 文件夹改名" for f in folders), str(folders)[:240])
        mcp_json("tag_create", {"name": "mcp-tag"})
        mcp_json("tag_rename", {"old_tag": "mcp-tag", "new_tag": "mcp-tag2"})
        mcp_json("tag_move", {"tag": "mcp-tag2", "position": "top"})
        tags = mcp_json("tag_list").get("tags", [])
        check("MCP 标签创建/改名/排序/列表", "mcp-tag2" in tags, str(tags))
        mcp_json("tag_delete", {"tag": "mcp-tag2"})

        recent = mcp_json("note_recent", {"limit": 5})
        check("MCP note_recent 返回最近笔记", any(n.get("id") == mcp_id for n in recent.get("notes", [])), str(recent)[:240])
        search = mcp_json("note_search", {"q": "MCP"})
        check("MCP note_search 命中", any(n.get("id") == mcp_id for n in search.get("notes", [])), str(search)[:240])

        cur = mcp_json("note_get", {"id": mcp_id})["version"]
        mcp_json("note_move", {"id": mcp_id, "folder_id": f2_id})
        moved = mcp_json("note_get", {"id": mcp_id})
        check("MCP note_move 生效", moved.get("folder_id") == f2_id, str(moved)[:200])

        hist = mcp_json("history_list", {"id": mcp_id, "page": 1, "page_size": 10}).get("history", [])
        check("MCP history_list 返回快照", len(hist) >= 1, str(hist)[:200])
        hist_id = hist[0]["id"]
        hd = mcp_json("history_get", {"id": mcp_id, "history_id": hist_id})
        check("MCP history_get 读取详情", hd.get("id") == hist_id, str(hd)[:200])
        cur = mcp_json("note_get", {"id": mcp_id})["version"]
        s, _, is_err, text, _ = mcp_tool("history_restore", {"id": mcp_id, "history_id": hist_id, "version": cur - 1 if cur > 1 else 0})
        check("MCP history_restore 过期版本被拒绝", is_err, f"isError={is_err} text={str(text)[:160]}")
        restored = mcp_json("history_restore", {"id": mcp_id, "history_id": hist_id, "version": cur})
        check("MCP history_restore 成功", restored.get("version", 0) > cur, str(restored)[:200])

        b1 = mcp_json("note_create", {"title": "批量 A", "content": "<p>A</p>"})
        b2 = mcp_json("note_create", {"title": "批量 B", "content": "<p>B</p>"})
        bm = mcp_json("note_batch_move", {"ids": [b1["id"], b2["id"]], "folder_id": f2_id})
        check("MCP note_batch_move 成功", set(bm.get("moved", [])) == {b1["id"], b2["id"]}, str(bm))
        bd = mcp_json("note_batch_delete", {"ids": [b1["id"], b2["id"]]})
        check("MCP note_batch_delete 成功", bd.get("deleted") == 2, str(bd))
        trash = mcp_json("trash_list", {"page": 1, "page_size": 20})
        check("MCP trash_list 包含批量删除笔记",
              any(n.get("id") == b1["id"] for n in trash.get("notes", [])), str(trash)[:240])
        mcp_json("note_restore", {"id": b1["id"]})
        mcp_json("note_trash", {"id": b1["id"]})
        mcp_json("note_delete_permanent", {"id": b1["id"]})
        mcp_json("trash_empty", {})
        trash = mcp_json("trash_list", {"page": 1, "page_size": 20})
        check("MCP trash_empty 清空回收站", len(trash.get("notes", [])) == 0, str(trash)[:200])

        # MCP 附件全链路
        mcp_upload_bytes = "MCP 附件内容".encode("utf-8")
        mcp_sha = hashlib.sha256(mcp_upload_bytes).hexdigest()
        up = mcp_json("attachment_upload", {
            "filename": "MCP说明.txt", "data": base64.b64encode(mcp_upload_bytes).decode()
        })
        mcp_att = up["filename"]
        check("MCP attachment_upload 返回元数据",
              up.get("original_name") == "MCP说明.txt" and up.get("sha256") == mcp_sha and up.get("url") == "/uploads/" + mcp_att,
              str(up))
        alist = mcp_json("attachment_list", {"page": 1, "page_size": 50})
        check("MCP attachment_list 包含新附件与关联笔记",
              any(i.get("filename") == mcp_att and i.get("original_name") == "MCP说明.txt" for i in alist.get("items", [])),
              str(alist)[:300])

        nver = mcp_json("note_get", {"id": mcp_id})["version"]
        s, _, is_err, text, _ = mcp_tool("attachment_link", {
            "id": mcp_id, "version": nver + 100, "filename": mcp_att, "label": "MCP 文档"
        })
        check("MCP attachment_link 过期版本冲突", is_err and "Version conflict" in str(text), f"isError={is_err} text={str(text)[:160]}")
        linked = mcp_json("attachment_link", {"id": mcp_id, "version": nver, "filename": mcp_att, "label": "MCP 文档"})
        check("MCP attachment_link 成功", linked.get("version", 0) > nver, str(linked)[:200])
        ln = mcp_json("note_get", {"id": mcp_id})
        check("MCP 附件卡片链接落库",
              f'/uploads/{mcp_att}?download=1' in ln.get("content", "")
              and 'class="sn-attachment-card"' in ln.get("content", "")
              and "MCP 文档" in ln.get("content", ""),
              ln.get("content", "")[:300])

        dl = mcp_json("attachment_download", {"filename": mcp_att})
        decoded = base64.b64decode(dl.get("data", ""))
        check("MCP attachment_download 校验 SHA256 并可解码",
              dl.get("sha256") == mcp_sha and decoded == mcp_upload_bytes and dl.get("original_name") == "MCP说明.txt",
              str(dl)[:240])
        s, _, is_err, text, _ = mcp_tool("attachment_delete", {"filename": mcp_att})
        check("MCP 引用中附件拒绝删除", is_err and "引用" in str(text), f"isError={is_err} text={str(text)[:200]}")

        up2 = mcp_json("attachment_upload", {
            "filename": "未引用.txt", "data": base64.b64encode(b"unused").decode()
        })
        mcp_json("attachment_delete", {"filename": up2["filename"]})
        s, _, is_err, _, _ = mcp_tool("attachment_download", {"filename": up2["filename"]})
        check("MCP 删除未引用附件后不可下载", is_err, str(is_err))

        s, _, is_err, text, _ = mcp_tool("attachment_upload", {
            "filename": "x.svg", "data": base64.b64encode(b"<svg/>").decode()
        })
        check("MCP 拒绝同源可执行扩展名上传", is_err, f"isError={is_err} text={str(text)[:160]}")

        s, j_raw, _, _, _ = mcp_call("tools/call", {
            "name": "attachment_upload",
            "arguments": {"filename": "big.txt", "data": "A" * (base64.b64encode(b"x" * ((8 << 20) + 1)).decode().__len__())},
        }, 42)
        err = (j_raw or {}).get("error") or {}
        check("MCP 附件超过 8 MiB 被拒绝并明确提示",
              "8 MiB" in str(err.get("message", "")), str(j_raw)[:240])

        # 将 MCP 笔记移回默认文件夹后再删除空文件夹
        mcp_json("note_move", {"id": mcp_id, "folder_id": 0})
        mcp_json("folder_delete", {"id": f2_id})
        all_folders = mcp_json("folder_list").get("folders", [])
        check("MCP folder_delete 仅删除空文件夹成功", all(f.get("id") != f2_id for f in all_folders), str(all_folders)[:240])

        # 重启持久化与账号稳定
        first_uid = user_id
        stop_server(proc, log)
        proc, log = start_server(data_dir, {"PERSONAL_ALLOW_LOOPBACK": "1"})
        s, j, _, _, _ = personal_session()
        check("重启后个人账号 ID 稳定且可免登录恢复",
              s == 200 and j.get("enabled") is True and j.get("user", {}).get("id") == first_uid, str(j)[:200])
        token = j["access_token"]
        s, j, _, _, _ = auth_get("/api/notes", token)
        check("重启后既有笔记仍在", s == 200 and any(n.get("id") == note_id for n in j.get("notes", [])), str(j)[:240])
        return data_dir
    finally:
        stop_server(proc, log)


def phase_loopback_and_gateway():
    print("== 2. 默认拒绝回环 / 受控 unix 网关通道 ==")
    data_dir = tempfile.mkdtemp(prefix="sn-personal-boundary-")
    proc, log = start_server(data_dir)
    try:
        s, j, _, _, _ = request("GET", "/api/health")
        check("回环默认模式健康检查 200", s == 200, f"status={s}")
        s, j, _, _, _ = request("GET", "/api/auth/setup-status")
        check("回环默认模式 setup-status 仍报告个人模式", s == 200 and j.get("personal_mode") is True, str(j))
        s, j, _, _, _ = personal_session()
        check("默认拒绝回环直连 personal-session 403",
              s == 403 and j.get("enabled") is False and j.get("error"), f"status={s} body={j}")
        s, j, _, _, _ = request("POST", "/mcp", body={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
                                headers={"X-Forwarded-For": "192.168.1.20"})
        check("默认拒绝回环直连 /mcp（不信转发头）", s == 403, f"status={s} body={j}")
        s, _, _, _, _ = request("GET", "/api/notes")
        check("回环直连业务 API 未认证 401", s == 401, f"status={s}")
    finally:
        stop_server(proc, log)

    sock_dir = tempfile.mkdtemp(prefix="sn-personal-sock-")
    sock_path = os.path.join(sock_dir, "app.sock")
    proc, log = start_server(data_dir, socket_path=sock_path)
    try:
        for _ in range(50):
            if os.path.exists(sock_path):
                break
            time.sleep(0.1)
        check("网关 unix socket 已创建", os.path.exists(sock_path), sock_path)
        s, j, _, _, _ = personal_session(unix=sock_path)
        check("经网关 unix socket 免登录会话 200", s == 200 and j.get("enabled") is True, f"status={s} body={str(j)[:160]}")
        token = (j or {}).get("access_token")
        s, j, _, _, _ = auth_get("/api/notes", token, unix=sock_path)
        check("经网关 unix socket 访问笔记 200", s == 200, f"status={s} body={str(j)[:160]}")
        s, j, _, _, _ = mcp_call("tools/list", None, 3, unix=sock_path)
        check("经网关 unix socket 访问 MCP 200",
              s == 200 and len(((j or {}).get("result") or {}).get("tools", [])) == 32, f"status={s}")
        s, j, _, _, _ = mcp_call("ping", None, 4, unix=sock_path, headers={"Origin": "http://evil.example"})
        check("网关通道仍拒绝跨域浏览器 Origin", s == 403, f"status={s} body={j}")
    finally:
        stop_server(proc, log)
        shutil.rmtree(sock_dir, ignore_errors=True)
        shutil.rmtree(data_dir, ignore_errors=True)


def phase_standard_and_existing_db_compat():
    print("== 3. 标准模式与既有单用户/多用户数据库兼容 ==")
    data_dir = tempfile.mkdtemp(prefix="sn-standard-smoke-")
    proc, log = start_server(data_dir, {"PERSONAL_MODE": "0"})
    try:
        s, j, _, _, _ = request("GET", "/api/auth/setup-status")
        check("标准模式 setup-status needs_setup=true personal_mode=false",
              s == 200 and j.get("needs_setup") is True and j.get("personal_mode") is False, str(j))
        s, j, _, _, _ = personal_session()
        check("标准模式 personal-session 返回 enabled=false", s == 200 and j.get("enabled") is False, str(j))
        s, j, _, _, _ = request("POST", "/mcp", body={"jsonrpc": "2.0", "id": 1, "method": "initialize"})
        check("标准模式 /mcp 关闭返回 403", s == 403, f"status={s} body={j}")
        s, j, _, _, sc = request("POST", "/api/auth/register", body={
            "username": "legacyadmin", "password": "Passw0rd!2026", "security_question": "q", "security_answer": "a"
        })
        check("标准模式首个管理员注册成功", s in (200, 201) and "access_token" in sc, f"status={s} body={str(j)[:200]}")
        legacy_token = sc.get("access_token") or (j or {}).get("access_token")
        if not legacy_token:
            s, j, _, _, sc = request("POST", "/api/auth/login", body={"username": "legacyadmin", "password": "Passw0rd!2026"})
            legacy_token = sc.get("access_token") or j.get("access_token")
        s, note, _, _, _ = auth_json("POST", "/api/notes", legacy_token, {"title": "历史笔记", "content": "<p>旧数据</p>"})
        check("标准模式可正常创建笔记", s == 201 and note.get("id"), f"status={s} body={note}")
        legacy_user_id = note.get("user_id") if note else None
        if not legacy_user_id:
            s, j, _, _, _ = auth_get("/api/notes", legacy_token)
            first_note = (j.get("notes") or [{}])[0]
            legacy_user_id = first_note.get("user_id")
    finally:
        stop_server(proc, log)

    # 既有单用户库切换为默认个人模式：自动沿用账号且不迁移/不丢数据
    proc, log = start_server(data_dir, {"PERSONAL_ALLOW_LOOPBACK": "1"})
    try:
        s, j, _, _, _ = personal_session()
        check("既有单用户库个人模式自动沿用账号",
              s == 200 and j.get("enabled") is True and j.get("user", {}).get("username") == "legacyadmin", str(j)[:200])
        token = j["access_token"]
        s, j, _, _, _ = auth_get("/api/notes", token)
        check("既有单用户库笔记在个人模式下可见",
              s == 200 and any(n.get("title") == "历史笔记" for n in j.get("notes", [])), str(j)[:240])
    finally:
        stop_server(proc, log)

    # 标准模式创建第二个用户与其笔记，模拟既有或多用户库
    proc, log = start_server(data_dir, {"PERSONAL_MODE": "0"})
    try:
        s, j, _, _, sc = request("POST", "/api/auth/login", body={"username": "legacyadmin", "password": "Passw0rd!2026"})
        admin_token = sc.get("access_token") or (j or {}).get("access_token")
        s, j, _, _, _ = auth_json("PUT", "/api/configs/allow_register", admin_token, {"value": "true"})
        s, j, _, _, _ = request("POST", "/api/auth/register", body={
            "username": "seconduser", "password": "Passw0rd!2026", "security_question": "q", "security_answer": "a"
        })
        check("标准模式允许创建第二个账号", s in (200, 201), f"status={s} body={str(j)[:200]}")
        s, j, _, _, sc2 = request("POST", "/api/auth/login", body={"username": "seconduser", "password": "Passw0rd!2026"})
        second_token = sc2.get("access_token") or (j or {}).get("access_token")
        s, note2, _, _, _ = auth_json("POST", "/api/notes", second_token, {"title": "第二用户笔记", "content": "<p>user2</p>"})
        check("第二用户可创建自己的笔记", s == 201, f"status={s} body={note2}")
        second_user_id = (note2 or {}).get("user_id")
        if not second_user_id:
            s, j, _, _, _ = auth_get("/api/notes", second_token)
            second_user_id = ((j.get("notes") or [{}])[0]).get("user_id")
    finally:
        stop_server(proc, log)

    # 模拟从未启用过个人模式的既有上游多用户库：清除之前单用户沿用写入的配置
    db_path = os.path.join(data_dir, "notepad.db")
    conn = sqlite3.connect(db_path)
    try:
        conn.execute("DELETE FROM configs WHERE key = 'personal_user_id'")
        conn.commit()
    finally:
        conn.close()

    # 多用户库且无个人账号配置：拒绝猜测
    proc, log = start_server(data_dir, {"PERSONAL_ALLOW_LOOPBACK": "1"})
    try:
        s, j, _, _, _ = personal_session()
        check("多用户库无配置时 personal-session 返回 503 拒绝猜测",
              s == 503 and j.get("enabled") is False and "PERSONAL_USER_ID" in (j.get("error") or ""), f"status={s} body={j}")
        check("多用户歧义错误信息提示 PERSONAL_USER_ID", "PERSONAL_USER_ID" in (j.get("error") or ""), str(j))
        s, j, _, _, _ = request("POST", "/mcp", body={"jsonrpc": "2.0", "id": 1, "method": "initialize"})
        check("多用户歧义时 /mcp 返回 503", s == 503, f"status={s} body={j}")
    finally:
        stop_server(proc, log)

    proc, log = start_server(data_dir, {
        "PERSONAL_ALLOW_LOOPBACK": "1", "PERSONAL_USER_ID": str(second_user_id)
    })
    try:
        s, j, _, _, _ = personal_session()
        check("PERSONAL_USER_ID 显式指定后会话成功",
              s == 200 and j.get("enabled") is True and j.get("user", {}).get("id") == second_user_id, str(j)[:200])
        token = j["access_token"]
        s, j, _, _, _ = auth_get("/api/notes", token)
        titles = [n.get("title") for n in j.get("notes", [])]
        check("显式账号仅看到自身数据，不越权触碰其他用户",
              s == 200 and "第二用户笔记" in titles and "历史笔记" not in titles, f"status={s} titles={titles}")
    finally:
        stop_server(proc, log)
        shutil.rmtree(data_dir, ignore_errors=True)

    print("  [compat] 既有单用户账号 ID =", legacy_user_id, "第二用户 ID =", second_user_id)


def main():
    if not os.path.isfile(BIN):
        print(f"binary not found: {BIN}")
        sys.exit(2)
    d1 = phase_personal_full()
    shutil.rmtree(d1, ignore_errors=True)
    phase_loopback_and_gateway()
    phase_standard_and_existing_db_compat()
    print(f"\nPersonal smoke result: PASS={len(passed)} FAIL={len(failed)}")
    if failed:
        for name in failed:
            print("  FAILED:", name)
        sys.exit(1)


if __name__ == "__main__":
    main()

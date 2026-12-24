package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/model"
)

func newUploadMultipartContext(t *testing.T, filename string, payload []byte, userID int64) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.Request = req
	c.Set("userID", userID)
	return c, w
}

func TestUploadKeyAttachmentAsGenericBinary(t *testing.T) {
	u, dir := setupPersonalHandlerDB(t)
	payload := []byte("SYNTHETIC-TEST-KEY-NOT-REAL-000000\n")
	c, w := newUploadMultipartContext(t, "private.wx0000000000000000.key", payload, u.ID)
	Upload(c)
	if w.Code != http.StatusOK {
		t.Fatalf("upload .key status=%d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	filename, _ := resp["filename"].(string)
	if !strings.HasSuffix(filename, ".key") || resp["original_name"] != "private.wx0000000000000000.key" ||
		resp["mime"] != "application/octet-stream" || int(resp["size"].(float64)) != len(payload) {
		t.Fatalf("unexpected .key upload response: %v", resp)
	}
	saved, err := os.ReadFile(filepath.Join(dir, filename))
	if err != nil || !bytes.Equal(saved, payload) {
		t.Fatalf("saved .key content mismatch: err=%v", err)
	}
	wantSum := sha256.Sum256(payload)
	if resp["sha256"] != hex.EncodeToString(wantSum[:]) {
		t.Fatalf("sha256 mismatch: %v", resp["sha256"])
	}

	// 下载/预览请求都按普通二进制附件返回，不解析、不内联执行。
	for _, q := range []string{"", "preview=1", "download=1"} {
		sc, sw := newServeUploadContext(filename, u.ID, "user")
		sc.Request.URL.RawQuery = q
		sc.Request.Host = "notes.local:13390"
		ServeUpload(sc)
		if sw.Code != http.StatusOK || !bytes.Equal(sw.Body.Bytes(), payload) {
			t.Fatalf(".key download q=%q status=%d", q, sw.Code)
		}
		if sw.Header().Get("Content-Type") != "application/octet-stream" ||
			!strings.HasPrefix(strings.ToLower(sw.Header().Get("Content-Disposition")), "attachment") ||
			sw.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf(".key download q=%q headers=%v", q, sw.Header())
		}
	}

	// 既有危险类型仍拒绝，验证未通过放宽白名单绕过校验。
	for _, bad := range []string{"evil.js", "evil.html", "evil.svg"} {
		bc, bw := newUploadMultipartContext(t, bad, []byte("nope"), u.ID)
		Upload(bc)
		if bw.Code != http.StatusBadRequest {
			t.Fatalf("%s should be rejected, got %d", bad, bw.Code)
		}
	}
	// 文件名中的路径段被安全化，不落出 uploadDir。
	pctx, pw := newUploadMultipartContext(t, "../../evil.key", []byte("synthetic"), u.ID)
	Upload(pctx)
	if pw.Code != http.StatusOK {
		t.Fatalf("path-like .key upload got %d", pw.Code)
	}
	var pathResp map[string]any
	_ = json.Unmarshal(pw.Body.Bytes(), &pathResp)
	if strings.Contains(pathResp["filename"].(string), "/") || strings.Contains(pathResp["original_name"].(string), "/") {
		t.Fatalf("path traversal not sanitized: %v", pathResp)
	}
}

func newServeUploadContext(name string, userID int64, role string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+name, nil)
	c.Params = gin.Params{{Key: "name", Value: name}}
	if userID > 0 {
		c.Set("userID", userID)
	}
	if role != "" {
		c.Set("role", role)
	}
	return c, w
}

// TestServeUpload_X12LowercaseDriveAndAccessControl 锁定 Wave 3 W3-B1 / X12 修复与归属隔离：
//   - Windows 小写盘符 uploadDir 下合法附件返回 200（不再因盘符大小写差异误判路径逃逸 404）；
//   - 本人/管理员可读，非本人与孤儿文件 fail-closed 返回 404；
//   - 路径分隔符穿越与符号链接文件一律 404 拒绝。
func TestServeUpload_X12LowercaseDriveAndAccessControl(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	if _, err := model.RegisterUser("u1", "Passw0rd!2026", "q", "a"); err != nil {
		t.Fatalf("register u1: %v", err)
	}
	if _, err := model.RegisterUser("u2", "Passw0rd!2026", "q", "a"); err != nil {
		t.Fatalf("register u2: %v", err)
	}

	dir := t.TempDir()
	oldDir := uploadDir
	defer func() { uploadDir = oldDir }()

	payload := []byte("fake-png-bytes-x12")
	const fname = "x12-sample.png"
	if err := os.WriteFile(filepath.Join(dir, fname), payload, 0600); err != nil {
		t.Fatalf("write upload file: %v", err)
	}
	if err := model.RecordUpload(fname, 1, int64(len(payload))); err != nil {
		t.Fatalf("record upload: %v", err)
	}

	// X12 核心回归点：Windows 下传入小写盘符（如 c:\...）不得被路径逃逸检查误拒。
	testDir := dir
	if runtime.GOOS == "windows" && len(dir) >= 2 && dir[1] == ':' {
		testDir = strings.ToLower(dir[:1]) + dir[1:]
	}
	SetUploadDir(testDir)

	// 1) 本人读取 → 200 + 原文一致
	c, w := newServeUploadContext(fname, 1, "user")
	ServeUpload(c)
	if w.Code != http.StatusOK {
		t.Fatalf("owner read with uploadDir=%q want 200, got %d body=%s", testDir, w.Code, w.Body.String())
	}
	if !bytes.Equal(w.Body.Bytes(), payload) {
		t.Fatalf("body mismatch: got %q want %q", w.Body.Bytes(), payload)
	}

	// 2) 非本人普通用户 → 404
	c, w = newServeUploadContext(fname, 2, "user")
	ServeUpload(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("non-owner want 404, got %d", w.Code)
	}

	// 3) 管理员跨用户排查 → 200
	c, w = newServeUploadContext(fname, 2, "admin")
	ServeUpload(c)
	if w.Code != http.StatusOK {
		t.Fatalf("admin read want 200, got %d", w.Code)
	}

	// 4) 无 uploads 归属记录的孤儿文件 → 普通用户 fail-closed 404
	const orphan = "orphan.png"
	if err := os.WriteFile(filepath.Join(dir, orphan), []byte("orphan"), 0600); err != nil {
		t.Fatalf("write orphan: %v", err)
	}
	c, w = newServeUploadContext(orphan, 1, "user")
	ServeUpload(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("orphan file want 404, got %d", w.Code)
	}

	// 5) 路径穿越参数 → 404
	for _, bad := range []string{"../secret.txt", "sub/a.png", `sub\a.png`, "..", "."} {
		c, w = newServeUploadContext(bad, 1, "admin")
		ServeUpload(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("traversal name %q want 404, got %d", bad, w.Code)
		}
	}

	// 6) 符号链接文件拒绝（若当前 Windows 权限支持建 symlink）
	outside := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(outside, []byte("top-secret"), 0600)
	sym := filepath.Join(dir, "evil-link.png")
	if err := os.Symlink(outside, sym); err == nil {
		_ = model.RecordUpload("evil-link.png", 1, 10)
		c, w = newServeUploadContext("evil-link.png", 1, "admin")
		ServeUpload(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("symlink file want 404, got %d", w.Code)
		}
	}
}

func TestServeUploadMediaPreviewRangeAndCache(t *testing.T) {
	u, dir := setupPersonalHandlerDB(t)
	body := []byte("0123456789abcdef")
	metaFiles := []struct {
		name string
		ext  string
		mime string
		want string
	}{
		{"clip.mp4", ".mp4", "video/mp4", "video/mp4"},
		{"voice.mp3", ".mp3", "audio/mpeg", "audio/mpeg"},
	}
	for _, f := range metaFiles {
		if err := os.WriteFile(filepath.Join(dir, f.name), body, 0600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		if err := model.RecordUploadWithMeta(f.name, u.ID, int64(len(body)), hex.EncodeToString(sum[:]), f.name, f.mime); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range metaFiles {
		c, w := newServeUploadContext(f.name, u.ID, "user")
		c.Request.URL.RawQuery = "preview=1"
		c.Request.Host = "notes.local:13390"
		c.Request.Header.Set("Range", "bytes=2-5")
		ServeUpload(c)
		if w.Code != http.StatusPartialContent {
			t.Fatalf("%s range status = %d, want 206", f.name, w.Code)
		}
		if f.want != w.Header().Get("Content-Type") || w.Body.String() != "2345" {
			t.Fatalf("%s range response ct=%q body=%q", f.name, w.Header().Get("Content-Type"), w.Body.String())
		}
		if cr := w.Header().Get("Content-Range"); cr != "bytes 2-5/16" {
			t.Fatalf("%s Content-Range = %q", f.name, cr)
		}
		if !strings.EqualFold(w.Header().Get("Accept-Ranges"), "bytes") {
			t.Fatalf("%s Accept-Ranges missing", f.name)
		}
		if !strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Disposition")), "inline") {
			t.Fatalf("%s preview should be inline: %q", f.name, w.Header().Get("Content-Disposition"))
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "private") {
			t.Fatalf("%s cache-control should be private: %q", f.name, w.Header().Get("Cache-Control"))
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s missing nosniff", f.name)
		}
	}

	// 显式下载始终附件化，不能被预览参数绕过。
	c, w := newServeUploadContext("clip.mp4", u.ID, "user")
	c.Request.URL.RawQuery = "preview=1&download=1"
	c.Request.Host = "notes.local:13390"
	ServeUpload(c)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Disposition")), "attachment") {
		t.Fatalf("media download override: code=%d headers=%v", w.Code, w.Header())
	}
}

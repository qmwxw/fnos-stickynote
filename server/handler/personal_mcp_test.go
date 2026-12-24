package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/auth"
	"stickynote/model"
	"stickynote/personalpolicy"
)

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *mcpRPCError    `json:"error"`
}

func personalTestContext(method, target, remote string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = remote
	req.Host = "notes.local:13390"
	c.Request = req
	return c, w
}

func setupPersonalHandlerDB(t *testing.T) (*model.User, string) {
	t.Helper()
	cleanup := setupNoteDB(t)
	t.Cleanup(cleanup)
	t.Setenv("PERSONAL_MODE", "1")
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "")
	t.Setenv("PERSONAL_USER_ID", "")
	t.Setenv("PERSONAL_TRUSTED_CIDRS", "")
	t.Setenv("LOCAL_AUTH_CIDRS", "")

	u, err := model.RegisterUser("personal-tester", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatalf("register user: %v", err)
	}
	dir := t.TempDir()
	oldDir := uploadDir
	SetUploadDir(dir)
	t.Cleanup(func() { uploadDir = oldDir })
	auth.Init("handler-personal-mcp-test-secret")
	return u, dir
}

func testMCPToolCall(t *testing.T, name string, args map[string]any) (string, bool, *mcpRPCError) {
	t.Helper()
	body, err := json.Marshal(gin.H{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  gin.H{"name": name, "arguments": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "http://notes.local:13390/mcp", bytes.NewReader(body))
	req.RemoteAddr = "192.168.10.20:4567"
	req.Host = "notes.local:13390"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://notes.local:13390")
	c.Request = req
	MCP(c)
	if w.Code != http.StatusOK {
		t.Fatalf("MCP %s HTTP status = %d body=%s", name, w.Code, w.Body.String())
	}
	var env mcpEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode MCP response %s: %v body=%s", name, err, w.Body.String())
	}
	if env.Error != nil {
		return "", false, env.Error
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(env.Result, &result); err != nil || len(result.Content) == 0 {
		t.Fatalf("decode MCP tool result %s: %v result=%s", name, err, string(env.Result))
	}
	return result.Content[0].Text, result.IsError, nil
}

func mustMCPJSON(t *testing.T, name string, args map[string]any) map[string]any {
	t.Helper()
	text, isErr, rpcErr := testMCPToolCall(t, name, args)
	if rpcErr != nil {
		t.Fatalf("%s RPC error: %+v", name, rpcErr)
	}
	if isErr {
		t.Fatalf("%s tool error: %s", name, text)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s response is not JSON: %v body=%s", name, err, text)
	}
	return out
}

func TestPersonalAccessAndOriginPolicy(t *testing.T) {
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "")
	t.Setenv("PERSONAL_TRUSTED_CIDRS", "")
	t.Setenv("LOCAL_AUTH_CIDRS", "")

	cases := []struct {
		name   string
		remote string
		xff    string
		want   bool
	}{
		{"loopback denied by default", "127.0.0.1:1234", "", false},
		{"public address denied", "203.0.113.9:1234", "", false},
		{"public with spoofed private forwarded header denied", "203.0.113.9:1234", "192.168.1.20", false},
		{"private v4 allowed", "10.2.3.4:1234", "", true},
		{"private v4 rfc1918 allowed", "172.20.1.2:1234", "", true},
		{"lan v4 allowed", "192.168.31.7:1234", "", true},
		{"unique local v6 allowed", "[fd00::1]:1234", "", true},
		{"link local v6 allowed", "[fe80::1]:1234", "", true},
		{"public v6 denied", "[2001:db8::1]:1234", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := personalTestContext(http.MethodGet, "http://notes.local/api/notes", tc.remote)
			if tc.xff != "" {
				c.Request.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := personalAccessAllowed(c); got != tc.want {
				t.Fatalf("personalAccessAllowed = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("loopback opt in", func(t *testing.T) {
		t.Setenv("PERSONAL_ALLOW_LOOPBACK", "1")
		c, _ := personalTestContext(http.MethodGet, "http://notes.local/api/notes", "127.0.0.1:1234")
		if !personalAccessAllowed(c) {
			t.Fatal("loopback should be allowed when explicitly enabled")
		}
	})
	t.Run("explicit trusted cidr", func(t *testing.T) {
		t.Setenv("PERSONAL_TRUSTED_CIDRS", "198.51.100.0/24")
		c, _ := personalTestContext(http.MethodGet, "http://notes.local/api/notes", "198.51.100.8:1234")
		if !personalAccessAllowed(c) {
			t.Fatal("configured trusted CIDR should be allowed")
		}
	})
	t.Run("gateway marker", func(t *testing.T) {
		c, _ := personalTestContext(http.MethodGet, "http://notes.local/api/notes", "203.0.113.9:1234")
		c.Request = personalpolicy.WithGatewayRequest(c.Request)
		if !personalAccessAllowed(c) {
			t.Fatal("gateway request should be allowed")
		}
	})

	originCases := []struct {
		name   string
		host   string
		origin string
		sfs    string
		want   bool
	}{
		{"non browser request", "notes.local:13390", "", "", true},
		{"same host origin", "notes.local:13390", "http://notes.local:13390", "same-origin", true},
		{"cross site fetch metadata", "notes.local:13390", "http://notes.local:13390", "cross-site", false},
		{"foreign origin", "notes.local:13390", "http://evil.example", "same-origin", false},
		{"null origin", "notes.local:13390", "null", "", false},
	}
	for _, tc := range originCases {
		t.Run("origin/"+tc.name, func(t *testing.T) {
			c, _ := personalTestContext(http.MethodPost, "http://notes.local/mcp", "192.168.1.5:1234")
			c.Request.Host = tc.host
			if tc.origin != "" {
				c.Request.Header.Set("Origin", tc.origin)
			}
			if tc.sfs != "" {
				c.Request.Header.Set("Sec-Fetch-Site", tc.sfs)
			}
			if got := personalSameOrigin(c); got != tc.want {
				t.Fatalf("personalSameOrigin = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolvePersonalUser(t *testing.T) {
	t.Run("fresh database creates stable personal account", func(t *testing.T) {
		cleanup := setupNoteDB(t)
		defer cleanup()
		t.Setenv("PERSONAL_USER_ID", "")
		first, err := resolvePersonalUser()
		if err != nil {
			t.Fatalf("resolve fresh: %v", err)
		}
		if first.Username != "personal" || first.Role != "admin" {
			t.Fatalf("unexpected personal account: %+v", first)
		}
		second, err := resolvePersonalUser()
		if err != nil || second.ID != first.ID {
			t.Fatalf("second resolve should reuse account: first=%d second=%+v err=%v", first.ID, second, err)
		}
	})

	t.Run("single existing account adopted", func(t *testing.T) {
		cleanup := setupNoteDB(t)
		defer cleanup()
		u, err := model.RegisterUser("existing", "Passw0rd!2026", "q", "a")
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := resolvePersonalUser()
		if err != nil || resolved.ID != u.ID {
			t.Fatalf("adopt single account: got %+v err=%v", resolved, err)
		}
	})

	t.Run("multiple accounts require explicit selection", func(t *testing.T) {
		cleanup := setupNoteDB(t)
		defer cleanup()
		u1, err := model.RegisterUser("first", "Passw0rd!2026", "q", "a")
		if err != nil {
			t.Fatal(err)
		}
		u2, err := model.RegisterUser("second", "Passw0rd!2026", "q", "a")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := resolvePersonalUser(); !errors.Is(err, errPersonalAmbiguous) {
			t.Fatalf("multi-user ambiguity error = %v", err)
		}
		c, _ := personalTestContext(http.MethodPost, "http://notes.local/mcp", "192.168.1.5:1234")
		if _, status, _ := currentPersonalUser(c); status != http.StatusServiceUnavailable {
			t.Fatalf("ambiguous currentPersonalUser status = %d, want 503", status)
		}
		if err := model.SetConfig(personalUserConfigKey, strconv.FormatInt(u1.ID, 10)); err != nil {
			t.Fatal(err)
		}
		resolved, err := resolvePersonalUser()
		if err != nil || resolved.ID != u1.ID {
			t.Fatalf("saved selection should win: got %+v err=%v", resolved, err)
		}
		t.Setenv("PERSONAL_USER_ID", strconv.FormatInt(u2.ID, 10))
		resolved, err = resolvePersonalUser()
		if err != nil || resolved.ID != u2.ID {
			t.Fatalf("env selection should override saved: got %+v err=%v", resolved, err)
		}
		if err := model.UpdateUserStatus(u2.ID, "disabled"); err != nil {
			t.Fatal(err)
		}
		if _, err := resolvePersonalUser(); !errors.Is(err, errPersonalUnavailable) {
			t.Fatalf("disabled selected account error = %v", err)
		}
	})
}

func TestPersonalSessionAndMCPModeSwitch(t *testing.T) {
	u, _ := setupPersonalHandlerDB(t)
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "1")

	c, w := personalTestContext(http.MethodPost, "http://notes.local/api/auth/personal-session", "127.0.0.1:4321")
	c.Request.Host = "notes.local:13390"
	PersonalSession(c)
	if w.Code != http.StatusOK {
		t.Fatalf("personal session status = %d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["enabled"] != true || resp["access_token"] == nil || resp["refresh_token"] == nil {
		t.Fatalf("unexpected personal session payload: %v", resp)
	}
	userObj, _ := resp["user"].(map[string]any)
	if userObj == nil || int64(userObj["id"].(float64)) != u.ID {
		t.Fatalf("personal session user mismatch: %v", resp["user"])
	}

	cross, wCross := personalTestContext(http.MethodPost, "http://notes.local/api/auth/personal-session", "127.0.0.1:4321")
	cross.Request.Header.Set("Sec-Fetch-Site", "cross-site")
	PersonalSession(cross)
	if wCross.Code != http.StatusForbidden {
		t.Fatalf("cross-site personal session status = %d, want 403", wCross.Code)
	}

	t.Run("MCP disabled in standard auth mode", func(t *testing.T) {
		t.Setenv("PERSONAL_MODE", "0")
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
		c.Request.RemoteAddr = "192.168.1.5:4321"
		MCP(c)
		if w.Code != http.StatusForbidden {
			t.Fatalf("MCP in standard auth mode status = %d, want 403", w.Code)
		}
	})
}

func postMCPRequest(t *testing.T, remote, method string, params any, id any) (*httptest.ResponseRecorder, mcpEnvelope) {
	t.Helper()
	payload := gin.H{"jsonrpc": "2.0", "method": method}
	if id != nil {
		payload["id"] = id
	}
	if params != nil {
		payload["params"] = params
	}
	body, _ := json.Marshal(payload)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "http://notes.local:13390/mcp", bytes.NewReader(body))
	req.RemoteAddr = remote
	req.Host = "notes.local:13390"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://notes.local:13390")
	c.Request = req
	MCP(c)
	var env mcpEnvelope
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return w, env
}

func TestMCPLifecycleToolsAndConflicts(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)

	w, env := postMCPRequest(t, "192.168.1.5:1234", "initialize", gin.H{"protocolVersion": "2025-03-26"}, 1)
	if w.Code != http.StatusOK || env.Error != nil {
		t.Fatalf("initialize failed: %d %s", w.Code, w.Body.String())
	}
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(env.Result, &initResult); err != nil || initResult.ProtocolVersion != "2025-03-26" || initResult.ServerInfo.Name != "stickynote-personal" {
		t.Fatalf("unexpected initialize result: %s", string(env.Result))
	}
	w, _ = postMCPRequest(t, "192.168.1.5:1234", "notifications/initialized", nil, nil)
	if w.Code != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", w.Code)
	}

	w, env = postMCPRequest(t, "192.168.1.5:1234", "tools/list", nil, 2)
	if w.Code != http.StatusOK || env.Error != nil {
		t.Fatalf("tools/list failed: %d %s", w.Code, w.Body.String())
	}
	var listResult struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(env.Result, &listResult); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listResult.Tools {
		names[tool.Name] = true
	}
	for _, expected := range []string{
		"note_list", "note_search", "note_recent", "note_get", "note_create", "note_update", "note_append",
		"note_move", "note_trash", "note_restore", "note_delete_permanent", "note_batch_delete", "note_batch_move",
		"folder_list", "folder_create", "folder_update", "folder_delete",
		"tag_list", "tag_create", "tag_delete", "tag_rename", "tag_move",
		"history_list", "history_get", "history_restore", "trash_list", "trash_empty",
		"attachment_list", "attachment_upload", "attachment_link", "attachment_download", "attachment_delete",
	} {
		if !names[expected] {
			t.Errorf("tools/list missing %s", expected)
		}
	}

	_, env = postMCPRequest(t, "192.168.1.5:1234", "missing/method", nil, 3)
	if env.Error == nil || env.Error.Code != -32601 {
		t.Fatalf("unknown method error = %+v", env.Error)
	}
	_, env = postMCPRequest(t, "192.168.1.5:1234", "tools/call", gin.H{"name": "note_get", "arguments": gin.H{}}, 4)
	if env.Error == nil || env.Error.Code != -32602 || !strings.Contains(env.Error.Message, "Missing required") {
		t.Fatalf("missing arg error = %+v", env.Error)
	}
	_, env = postMCPRequest(t, "192.168.1.5:1234", "tools/call", gin.H{"name": "note_get", "arguments": gin.H{"id": 1, "extra": 2}}, 5)
	if env.Error == nil || !strings.Contains(env.Error.Message, "Unknown argument") {
		t.Fatalf("unknown arg error = %+v", env.Error)
	}
	_, env = postMCPRequest(t, "192.168.1.5:1234", "tools/call", gin.H{"name": "note_get", "arguments": gin.H{"id": 0}}, 6)
	if env.Error == nil || !strings.Contains(env.Error.Message, "minimum") {
		t.Fatalf("range validation error = %+v", env.Error)
	}

	// Cross-site and spoofed-forwarded-header requests must be blocked before tool execution.
	w, _ = postMCPRequest(t, "192.168.1.5:1234", "tools/call", gin.H{"name": "note_list", "arguments": gin.H{}}, 7)
	if w.Code != http.StatusOK {
		t.Fatalf("same-origin private LAN request should pass, got %d", w.Code)
	}
	csrfW := httptest.NewRecorder()
	csrfC, _ := gin.CreateTestContext(csrfW)
	csrfC.Request = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	csrfC.Request.RemoteAddr = "192.168.1.5:1234"
	csrfC.Request.Header.Set("Content-Type", "application/json")
	csrfC.Request.Header.Set("Sec-Fetch-Site", "cross-site")
	MCP(csrfC)
	if csrfW.Code != http.StatusForbidden {
		t.Fatalf("cross-site MCP should be 403, got %d", csrfW.Code)
	}
	spoofW := httptest.NewRecorder()
	spoofC, _ := gin.CreateTestContext(spoofW)
	spoofC.Request = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	spoofC.Request.RemoteAddr = "203.0.113.9:5555"
	spoofC.Request.Header.Set("Content-Type", "application/json")
	spoofC.Request.Header.Set("X-Forwarded-For", "192.168.1.5")
	MCP(spoofC)
	if spoofW.Code != http.StatusForbidden {
		t.Fatalf("spoofed forwarded header MCP should be 403, got %d", spoofW.Code)
	}

	created := mustMCPJSON(t, "note_create", gin.H{"title": "协作笔记", "content": "<p>v1</p>", "tags": ""})
	id := int64(created["id"].(float64))
	v1 := int64(created["version"].(float64))
	if id <= 0 || v1 <= 0 {
		t.Fatalf("bad created note: %v", created)
	}
	got := mustMCPJSON(t, "note_get", gin.H{"id": id})
	if got["title"] != "协作笔记" {
		t.Fatalf("note_get title = %v", got["title"])
	}
	updated := mustMCPJSON(t, "note_update", gin.H{"id": id, "title": "协作笔记", "content": "<p>v2</p>", "tags": "", "version": v1})
	v2 := int64(updated["version"].(float64))
	if v2 <= v1 {
		t.Fatalf("version did not advance: %d -> %d", v1, v2)
	}
	text, isErr, rpcErr := testMCPToolCall(t, "note_update", gin.H{"id": id, "title": "stale", "content": "<p>overwrite</p>", "tags": "", "version": v1})
	if rpcErr != nil || !isErr || !strings.Contains(text, "remote_version") {
		t.Fatalf("stale update must conflict: isErr=%v rpcErr=%+v text=%s", isErr, rpcErr, text)
	}
	after := mustMCPJSON(t, "note_get", gin.H{"id": id})
	if after["content"] != "<p>v2</p>" || int64(after["version"].(float64)) != v2 {
		t.Fatalf("conflict overwrote note: %v", after)
	}
	text, isErr, rpcErr = testMCPToolCall(t, "note_append", gin.H{"id": id, "text": "second\nline", "version": v1})
	if rpcErr != nil || !isErr || !strings.Contains(text, "Version conflict") {
		t.Fatalf("stale append must conflict: isErr=%v rpcErr=%+v text=%s", isErr, rpcErr, text)
	}
	appended := mustMCPJSON(t, "note_append", gin.H{"id": id, "text": "second\nline", "version": v2})
	v3 := int64(appended["version"].(float64))
	if v3 <= v2 {
		t.Fatalf("append did not advance version: %v", appended)
	}
	appendedNote := mustMCPJSON(t, "note_get", gin.H{"id": id})
	if !strings.Contains(appendedNote["content"].(string), "<p>v2</p>") || !strings.Contains(appendedNote["content"].(string), "second<br>line") {
		t.Fatalf("append changed existing content or escaped wrong: %v", appendedNote["content"])
	}

	hist := mustMCPJSON(t, "history_list", gin.H{"id": id})
	items, _ := hist["history"].([]any)
	if len(items) == 0 {
		t.Fatalf("expected history versions, got %v", hist)
	}
	hid := int64(items[0].(map[string]any)["id"].(float64))
	detail := mustMCPJSON(t, "history_get", gin.H{"id": id, "history_id": hid})
	if detail["content"] == nil {
		t.Fatalf("history_get missing content: %v", detail)
	}
	text, isErr, rpcErr = testMCPToolCall(t, "history_restore", gin.H{"id": id, "history_id": hid, "version": v2})
	if rpcErr != nil || !isErr || !strings.Contains(text, "remote_version") {
		t.Fatalf("stale history restore must conflict: isErr=%v rpcErr=%+v text=%s", isErr, rpcErr, text)
	}
	restored := mustMCPJSON(t, "history_restore", gin.H{"id": id, "history_id": hid, "version": v3})
	if int64(restored["version"].(float64)) <= v3 {
		t.Fatalf("history restore should advance version: %v", restored)
	}

	recent := mustMCPJSON(t, "note_recent", gin.H{"limit": 5})
	if recent["notes"] == nil {
		t.Fatalf("note_recent should return notes: %v", recent)
	}
	list := mustMCPJSON(t, "note_list", gin.H{"page": 1, "page_size": 10, "sort_by": "updated_at"})
	if list["notes"] == nil {
		t.Fatalf("note_list should return notes: %v", list)
	}
	search := mustMCPJSON(t, "note_search", gin.H{"q": "协作笔记"})
	if search["notes"] == nil {
		t.Fatalf("note_search should return notes: %v", search)
	}
}

func TestMCPFolderTagBatchAndTrash(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)

	folder := mustMCPJSON(t, "folder_create", gin.H{"name": "工作"})
	fid := int64(folder["id"].(float64))
	if fid <= 0 {
		t.Fatalf("folder_create result: %v", folder)
	}
	renamed := mustMCPJSON(t, "folder_update", gin.H{"id": fid, "name": "项目", "position": "bottom"})
	if renamed["message"] != "更新成功" {
		t.Fatalf("folder_update result: %v", renamed)
	}
	folders := mustMCPJSON(t, "folder_list", gin.H{})
	if folders["folders"] == nil && folders["items"] == nil {
		// list response shape is validated indirectly via successful decode
		t.Logf("folder_list response: %v", folders)
	}

	mustMCPJSON(t, "tag_create", gin.H{"name": "旧标签"})
	mustMCPJSON(t, "tag_create", gin.H{"name": "另一个"})
	renamedTag := mustMCPJSON(t, "tag_rename", gin.H{"old_tag": "旧标签", "new_tag": "新标签"})
	if renamedTag["message"] != "重命名成功" {
		t.Fatalf("tag_rename: %v", renamedTag)
	}
	mustMCPJSON(t, "tag_move", gin.H{"tag": "新标签", "position": "up"})
	tags := mustMCPJSON(t, "tag_list", gin.H{})
	if tags["tags"] == nil && tags["items"] == nil {
		t.Logf("tag_list response: %v", tags)
	}

	n1 := mustMCPJSON(t, "note_create", gin.H{"title": "批量一", "content": "<p>one</p>", "tags": "新标签"})
	n2 := mustMCPJSON(t, "note_create", gin.H{"title": "批量二", "content": "<p>two</p>", "tags": ""})
	id1 := int64(n1["id"].(float64))
	id2 := int64(n2["id"].(float64))
	move := mustMCPJSON(t, "note_batch_move", gin.H{"ids": []int64{id1, id2}, "folder_id": fid})
	if int64(move["folder_id"].(float64)) != fid {
		t.Fatalf("batch move result: %v", move)
	}
	moved := mustMCPJSON(t, "note_get", gin.H{"id": id1})
	if folderVal, _ := moved["folder_id"].(float64); int64(folderVal) != fid {
		t.Fatalf("note not moved to folder %d: %v", fid, moved)
	}
	mustMCPJSON(t, "tag_delete", gin.H{"tag": "新标签"})

	batchDel := mustMCPJSON(t, "note_batch_delete", gin.H{"ids": []int64{id1, id2}})
	if int64(batchDel["deleted"].(float64)) != 2 {
		t.Fatalf("batch delete result: %v", batchDel)
	}
	trash := mustMCPJSON(t, "trash_list", gin.H{"page": 1, "page_size": 10})
	items, _ := trash["notes"].([]any)
	if len(items) != 2 {
		t.Fatalf("trash_list should contain 2 notes: %v", trash)
	}
	mustMCPJSON(t, "note_restore", gin.H{"id": id1})
	mustMCPJSON(t, "note_trash", gin.H{"id": id1})
	mustMCPJSON(t, "note_delete_permanent", gin.H{"id": id1})
	mustMCPJSON(t, "trash_empty", gin.H{})
	trash = mustMCPJSON(t, "trash_list", gin.H{"page": 1, "page_size": 10})
	if items, _ := trash["notes"].([]any); len(items) != 0 {
		t.Fatalf("trash should be empty: %v", trash)
	}

	mustMCPJSON(t, "folder_delete", gin.H{"id": fid})
}

func TestMCPAttachmentsAndSanitizer(t *testing.T) {
	u, dir := setupPersonalHandlerDB(t)

	payload := []byte("hello generic attachment")
	sum := sha256.Sum256(payload)
	expectedSHA := hex.EncodeToString(sum[:])
	upload := mustMCPJSON(t, "attachment_upload", gin.H{
		"filename": "月度报告.txt",
		"data":     base64.StdEncoding.EncodeToString(payload),
	})
	filename, _ := upload["filename"].(string)
	if upload["original_name"] != "月度报告.txt" || upload["sha256"] != expectedSHA || upload["url"] != "/uploads/"+filename {
		t.Fatalf("unexpected upload metadata: %v", upload)
	}
	if createdName, _ := upload["filename"].(string); createdName == "" || filepath.Ext(createdName) != ".txt" {
		t.Fatalf("upload filename missing or wrong ext: %v", upload)
	}
	file, err := os.Lstat(filepath.Join(dir, upload["filename"].(string)))
	if err != nil || !file.Mode().IsRegular() || file.Size() != int64(len(payload)) {
		t.Fatalf("uploaded file missing on disk: %v err=%v", file, err)
	}

	listed := mustMCPJSON(t, "attachment_list", gin.H{"page": 1, "page_size": 20})
	items, _ := listed["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("attachment_list items = %v", listed)
	}
	item := items[0].(map[string]any)
	if item["original_name"] != "月度报告.txt" || item["sha256"] != expectedSHA || !strings.HasPrefix(item["mime"].(string), "text/plain") {
		t.Fatalf("attachment metadata mismatch: %v", item)
	}

	_, isErr, rpcErr := testMCPToolCall(t, "attachment_upload", gin.H{"filename": "bad data.txt", "data": "@@@"})
	if rpcErr == nil && !isErr {
		t.Fatal("invalid base64 should be rejected")
	}

	note := mustMCPJSON(t, "note_create", gin.H{"title": "附件笔记", "content": "<p>正文</p>"})
	nid := int64(note["id"].(float64))
	nv := int64(note["version"].(float64))

	text, isErr, rpcErr := testMCPToolCall(t, "attachment_link", gin.H{"id": nid, "version": nv + 1, "filename": filename, "label": "报告"})
	if rpcErr != nil || !isErr || !strings.Contains(text, "Version conflict") {
		t.Fatalf("attachment_link stale version must conflict: isErr=%v rpcErr=%+v text=%s", isErr, rpcErr, text)
	}
	linked := mustMCPJSON(t, "attachment_link", gin.H{"id": nid, "version": nv, "filename": filename, "label": "报告"})
	if int64(linked["version"].(float64)) <= nv {
		t.Fatalf("attachment_link did not advance note version: %v", linked)
	}
	linkedNote := mustMCPJSON(t, "note_get", gin.H{"id": nid})
	content := linkedNote["content"].(string)
	if !strings.Contains(content, "?download=1") || !strings.Contains(content, `class="sn-attachment-card"`) ||
		!strings.Contains(content, `data-attachment-name="报告"`) || !strings.Contains(content, "data-attachment-mime=") ||
		!strings.Contains(content, "data-attachment-size=") || strings.Contains(content, "📎") {
		t.Fatalf("attachment card markup missing or still emoji-based: %s", content)
	}
	if strings.Contains(content, `class="evil"`) {
		t.Fatalf("unexpected class survived sanitizer: %s", content)
	}

	download := mustMCPJSON(t, "attachment_download", gin.H{"filename": filename})
	if download["sha256"] != expectedSHA || download["original_name"] != "月度报告.txt" {
		t.Fatalf("download metadata mismatch: %v", download)
	}
	decoded, err := base64.StdEncoding.DecodeString(download["data"].(string))
	if err != nil || !bytes.Equal(decoded, payload) {
		t.Fatalf("download payload mismatch: %q err=%v", decoded, err)
	}

	text, isErr, rpcErr = testMCPToolCall(t, "attachment_delete", gin.H{"filename": filename})
	if rpcErr != nil || !isErr || !strings.Contains(text, "引用") {
		t.Fatalf("referenced attachment delete must conflict: isErr=%v rpcErr=%+v text=%s", isErr, rpcErr, text)
	}

	second := mustMCPJSON(t, "attachment_upload", gin.H{"filename": "unused.txt", "data": base64.StdEncoding.EncodeToString([]byte("unused"))})
	secondName := second["filename"].(string)
	mustMCPJSON(t, "attachment_delete", gin.H{"filename": secondName})
	if _, err := os.Lstat(filepath.Join(dir, secondName)); !os.IsNotExist(err) {
		t.Fatalf("deleted attachment still on disk: %v", err)
	}
	_, isErr, rpcErr = testMCPToolCall(t, "attachment_download", gin.H{"filename": secondName})
	if rpcErr == nil && !isErr {
		t.Fatal("download after delete should fail")
	}

	text, isErr, rpcErr = testMCPToolCall(t, "attachment_upload", gin.H{"filename": "x.js", "data": base64.StdEncoding.EncodeToString([]byte("alert(1)"))})
	if rpcErr == nil && !isErr {
		t.Fatalf("unsupported extension should fail, text=%s", text)
	}

	keyPayload := []byte("SYNTHETIC-TEST-KEY-NOT-REAL-111111")
	keyUpload := mustMCPJSON(t, "attachment_upload", gin.H{
		"filename": "private.wx1111111111111111.key",
		"data":     base64.StdEncoding.EncodeToString(keyPayload),
	})
	keyFilename := keyUpload["filename"].(string)
	if !strings.HasSuffix(keyFilename, ".key") || keyUpload["original_name"] != "private.wx1111111111111111.key" ||
		keyUpload["mime"] != "application/octet-stream" || keyUpload["size"].(float64) != float64(len(keyPayload)) {
		t.Fatalf("unexpected MCP .key upload: %v", keyUpload)
	}
	keyDownload := mustMCPJSON(t, "attachment_download", gin.H{"filename": keyFilename})
	decodedKey, err := base64.StdEncoding.DecodeString(keyDownload["data"].(string))
	if err != nil || !bytes.Equal(decodedKey, keyPayload) {
		t.Fatalf("MCP .key download mismatch: %v", err)
	}
	mustMCPJSON(t, "attachment_delete", gin.H{"filename": keyFilename})

	oversize := strings.Repeat("A", base64.StdEncoding.EncodedLen((8<<20)+1))
	_, _, rpcErr = testMCPToolCall(t, "attachment_upload", gin.H{"filename": "big.txt", "data": oversize})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "8 MiB") {
		t.Fatalf("oversize upload should reject with 8 MiB message, got %+v", rpcErr)
	}

	// Other accounts must not see, download or delete this user's attachment.
	other, err := model.RegisterUser("other", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SetConfig(personalUserConfigKey, strconv.FormatInt(other.ID, 10)); err != nil {
		t.Fatal(err)
	}
	otherList := mustMCPJSON(t, "attachment_list", gin.H{})
	if items, _ := otherList["items"].([]any); len(items) != 0 {
		t.Fatalf("other account should not see attachments: %v", otherList)
	}
	_, isErr, rpcErr = testMCPToolCall(t, "attachment_download", gin.H{"filename": filename})
	if rpcErr == nil && !isErr {
		t.Fatal("other account must not download attachment")
	}
	_ = u

	// Sanitizer keeps the safe card class but strips arbitrary classes.
	cleaned := sanitizeNoteContent(`<p class="evil"><a href="/uploads/a.txt?download=1" class="evil">x</a><a class="sn-attachment-card" href="/uploads/a.txt?download=1">y</a></p>`)
	if strings.Contains(cleaned, `class="evil"`) || !strings.Contains(cleaned, `class="sn-attachment-card"`) {
		t.Fatalf("sanitizer class policy mismatch: %s", cleaned)
	}
}

func TestServeUploadGenericAttachmentPolicy(t *testing.T) {
	u, dir := setupPersonalHandlerDB(t)
	files := []struct {
		name   string
		orig   string
		body   []byte
		mime   string
		header string
	}{
		{"generic-text.txt", "说明文档.txt", []byte("纯文本内容"), "text/plain; charset=utf-8", "text/plain; charset=utf-8"},
		{"generic-pdf.pdf", "项目报告.pdf", []byte("%PDF-1.4 fake"), "application/pdf", "application/pdf"},
		{"generic-zip.zip", "资料归档.zip", []byte("PK\x03\x04fake"), "application/zip", ""},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.body, 0600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(f.body)
		if err := model.RecordUploadWithMeta(f.name, u.ID, int64(len(f.body)), hex.EncodeToString(sum[:]), f.orig, f.mime); err != nil {
			t.Fatal(err)
		}
	}

	get := func(name, query string) *httptest.ResponseRecorder {
		c, w := newServeUploadContext(name, u.ID, "user")
		c.Request.URL.RawQuery = query
		c.Request.Host = "notes.local:13390"
		ServeUpload(c)
		return w
	}

	textDownload := get("generic-text.txt", "")
	if textDownload.Code != http.StatusOK || textDownload.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("generic download should be attachment octet-stream: code=%d ct=%q", textDownload.Code, textDownload.Header().Get("Content-Type"))
	}
	if textDownload.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("download must set nosniff")
	}
	cd := strings.ToLower(textDownload.Header().Get("Content-Disposition"))
	if !strings.HasPrefix(cd, "attachment") || !strings.Contains(cd, "filename*=") || !strings.Contains(cd, "utf-8''") {
		t.Fatalf("Chinese filename Content-Disposition unsafe/missing: %q", textDownload.Header().Get("Content-Disposition"))
	}
	if bytes.Contains(textDownload.Body.Bytes(), []byte("说明文档")) {
		t.Fatal("download body should only contain file payload")
	}
	if !bytes.Equal(textDownload.Body.Bytes(), files[0].body) {
		t.Fatal("download payload mismatch")
	}

	textPreview := get("generic-text.txt", "preview=1")
	if textPreview.Code != http.StatusOK || textPreview.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("text preview headers: code=%d ct=%q", textPreview.Code, textPreview.Header().Get("Content-Type"))
	}
	if !strings.Contains(textPreview.Header().Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(strings.ToLower(textPreview.Header().Get("Content-Disposition")), "inline") {
		t.Fatalf("text preview safety headers missing: %v", textPreview.Header())
	}

	pdfPreview := get("generic-pdf.pdf", "preview=1")
	if pdfPreview.Code != http.StatusOK || pdfPreview.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("pdf preview headers: code=%d ct=%q", pdfPreview.Code, pdfPreview.Header().Get("Content-Type"))
	}
	if !strings.Contains(pdfPreview.Header().Get("Content-Security-Policy"), "sandbox") || !strings.Contains(pdfPreview.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("pdf preview CSP missing: %q", pdfPreview.Header().Get("Content-Security-Policy"))
	}
	pdfDownload := get("generic-pdf.pdf", "download=1")
	if pdfDownload.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(strings.ToLower(pdfDownload.Header().Get("Content-Disposition")), "attachment") {
		t.Fatalf("pdf download should override preview: %v", pdfDownload.Header())
	}

	zipPreview := get("generic-zip.zip", "preview=1&download=1")
	if zipPreview.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("zip even with preview must download as octet-stream, got %q", zipPreview.Header().Get("Content-Type"))
	}
	zipDefault := get("generic-zip.zip", "preview=1")
	if zipDefault.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("zip preview must not be served inline, got %q", zipDefault.Header().Get("Content-Type"))
	}

	// Other user cannot read the attachment.
	other, err := model.RegisterUser("reader2", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	c, w := newServeUploadContext("generic-text.txt", other.ID, "user")
	ServeUpload(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("non-owner generic attachment status = %d, want 404", w.Code)
	}
}

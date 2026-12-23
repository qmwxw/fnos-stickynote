package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/model"
)

func adminMCPTestContext(method, target, remote string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	req.RemoteAddr = remote
	req.Host = "notes.local:13390"
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	c.Request = req
	c.Set("userID", int64(1))
	c.Set("username", "admin")
	c.Set("role", "admin")
	return c, w
}

func rawMCPRequest(t *testing.T, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "http://notes.local:13390/mcp", bytes.NewReader(body))
	req.RemoteAddr = "192.168.10.20:4567"
	req.Host = "notes.local:13390"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://notes.local:13390")
	c.Request = req
	MCP(c)
	return w
}

func callMCPRaw(t *testing.T, method string, params any) mcpEnvelope {
	t.Helper()
	body, err := json.Marshal(gin.H{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	w := rawMCPRequest(t, body)
	if w.Code != http.StatusOK {
		t.Fatalf("MCP %s HTTP status=%d body=%s", method, w.Code, w.Body.String())
	}
	var env mcpEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode MCP response: %v body=%s", err, w.Body.String())
	}
	return env
}

func TestMCPRegistryCoverageAndMetadata(t *testing.T) {
	specs := mcpToolSpecs
	if len(specs) != 38 {
		t.Fatalf("registry tool count = %d, want 38", len(specs))
	}
	if got := len(mcpTools()); got != 38 {
		t.Fatalf("mcpTools len = %d, want 38", got)
	}
	if got := mcpReadOnlyToolCount(); got != 13 {
		t.Fatalf("read-only tool count = %d, want 13", got)
	}
	seen := map[string]bool{}
	requiredNames := []string{
		"note_pin", "note_copy", "share_list", "share_create", "share_revoke", "quota_get",
		"note_list", "note_search", "folder_list", "tag_list", "attachment_list",
		"history_list", "trash_list", "note_batch_delete", "note_batch_move",
	}
	requiredSet := map[string]bool{}
	for _, name := range requiredNames {
		requiredSet[name] = true
	}
	found := map[string]bool{}
	categoryCounts := map[string]int{}
	for _, spec := range specs {
		if seen[spec.Name] {
			t.Fatalf("duplicate tool name: %s", spec.Name)
		}
		seen[spec.Name] = true
		if requiredSet[spec.Name] {
			found[spec.Name] = true
		}
		if spec.Title == "" || spec.Description == "" {
			t.Fatalf("tool %s missing Chinese title/description", spec.Name)
		}
		if spec.Category == "" || spec.CategoryLabel == "" {
			t.Fatalf("tool %s missing category metadata", spec.Name)
		}
		categoryCounts[spec.Category]++
		propNames := map[string]bool{}
		for _, prop := range spec.Properties {
			if prop.Name == "" || prop.Description == "" || prop.Schema == nil {
				t.Fatalf("tool %s has incomplete property metadata: %+v", spec.Name, prop)
			}
			if propNames[prop.Name] {
				t.Fatalf("tool %s duplicate property %s", spec.Name, prop.Name)
			}
			propNames[prop.Name] = true
		}
		for _, req := range spec.Required {
			if !propNames[req] {
				t.Fatalf("tool %s required arg %s has no property", spec.Name, req)
			}
		}
		schema := mcpToolSchema(spec)
		input := schema["inputSchema"].(gin.H)
		if input["additionalProperties"] != false {
			t.Fatalf("tool %s must disallow additional properties", spec.Name)
		}
		annotations := schema["annotations"].(gin.H)
		if annotations["readOnlyHint"] != spec.ReadOnly || annotations["destructiveHint"] != spec.Destructive {
			t.Fatalf("tool %s annotations mismatch", spec.Name)
		}
	}
	for name := range requiredSet {
		if !found[name] {
			t.Fatalf("missing required tool %s", name)
		}
	}
	expectedCategories := []string{"notes", "search", "folders", "tags", "attachments", "history", "shares", "trash", "batch", "quota"}
	views := mcpCategoryViews()
	if len(views) != len(expectedCategories) {
		t.Fatalf("category count = %d, want %d", len(views), len(expectedCategories))
	}
	total := 0
	for i, view := range views {
		if view["id"] != expectedCategories[i] {
			t.Fatalf("category[%d] = %v, want %s", i, view["id"], expectedCategories[i])
		}
		total += view["tool_count"].(int)
		if view["tool_count"].(int) != categoryCounts[expectedCategories[i]] {
			t.Fatalf("category %s count mismatch", expectedCategories[i])
		}
	}
	if total != len(specs) {
		t.Fatalf("category total = %d, want %d", total, len(specs))
	}
	adminViews := mcpAdminToolViews()
	if len(adminViews) != 38 {
		t.Fatalf("admin tool views = %d, want 38", len(adminViews))
	}
	first := adminViews[0]
	if first["category_label"] == "" || first["description"] == "" || first["parameters"] == nil {
		t.Fatalf("admin tool view incomplete: %+v", first)
	}
}

func TestMCPConfigDefaultsPersistenceAndValidation(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)
	if !mcpEnabled() || mcpReadOnlyMode() {
		t.Fatalf("defaults should be enabled=true read_only=false")
	}
	if len(mcpManualEndpoints()) != 0 {
		t.Fatalf("default manual endpoints should be empty: %+v", mcpManualEndpoints())
	}

	body := []byte(`{"enabled":false,"read_only":true,"manual_endpoints":["https://notes.example.com/mcp/","https://notes.example.com/mcp","http://192.168.1.9:13390/mcp"]}`)
	c, w := adminMCPTestContext(http.MethodPut, "/api/mcp/config", "192.168.1.20:1234", body)
	UpdateMCPConfig(c)
	if w.Code != http.StatusOK {
		t.Fatalf("update config status=%d body=%s", w.Code, w.Body.String())
	}
	if mcpEnabled() || !mcpReadOnlyMode() {
		t.Fatal("config update not persisted")
	}
	manual := mcpManualEndpoints()
	if len(manual) != 2 || manual[0] != "https://notes.example.com/mcp" || manual[1] != "http://192.168.1.9:13390/mcp" {
		t.Fatalf("manual endpoints not normalized/deduped: %+v", manual)
	}
	var resp struct {
		Status map[string]any `json:"status"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status["enabled"] != false || resp.Status["read_only"] != true {
		t.Fatalf("response status mismatch: %+v", resp.Status)
	}

	for _, bad := range []string{
		`{"manual_endpoints":["ftp://notes.example.com/mcp"]}`,
		`{"manual_endpoints":["https://notes.example.com/not-mcp"]}`,
		`{"manual_endpoints":["https://notes.example.com/mcp?x=1"]}`,
		`{"manual_endpoints":["https://user:pass@notes.example.com/mcp"]}`,
		`{"manual_endpoints":["https://notes.example.com/mcp#frag"]}`,
		`{}`,
		`{"enabled":"yes"}`,
	} {
		c, w = adminMCPTestContext(http.MethodPut, "/api/mcp/config", "192.168.1.20:1234", []byte(bad))
		UpdateMCPConfig(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("bad config %s status=%d body=%s", bad, w.Code, w.Body.String())
		}
	}
	// invalid update must not partially apply enabled=false with bad manual endpoint
	c, w = adminMCPTestContext(http.MethodPut, "/api/mcp/config", "192.168.1.20:1234",
		[]byte(`{"enabled":true,"manual_endpoints":["not-a-url"]}`))
	UpdateMCPConfig(c)
	if w.Code != http.StatusBadRequest || mcpEnabled() {
		t.Fatalf("invalid manual endpoint must not partially apply: code=%d enabled=%v", w.Code, mcpEnabled())
	}
	more := make([]string, 11)
	for i := range more {
		more[i] = "https://host" + string(rune('a'+i)) + ".example.com/mcp"
	}
	raw, _ := json.Marshal(gin.H{"manual_endpoints": more})
	c, w = adminMCPTestContext(http.MethodPut, "/api/mcp/config", "192.168.1.20:1234", raw)
	UpdateMCPConfig(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("more than 10 manual endpoints should be rejected: %d", w.Code)
	}
}

func TestMCPDisabledReadOnlyBackendEnforcementAndNewTools(t *testing.T) {
	user, _ := setupPersonalHandlerDB(t)
	_ = model.SetConfig("share_enabled", "true")
	_ = model.SetConfig("mcp_enabled", "true")
	_ = model.SetConfig("mcp_read_only", "false")

	created := mustMCPJSON(t, "note_create", map[string]any{
		"title": "MCP new tools note", "content": "<p>hello</p>", "tags": "mcp,test",
	})
	noteID := int64(created["id"].(float64))
	if noteID <= 0 {
		t.Fatalf("created note id invalid: %+v", created)
	}

	pinned := mustMCPJSON(t, "note_pin", map[string]any{"id": noteID, "is_pinned": true})
	if pinned["is_pinned"] != true {
		t.Fatalf("note_pin response: %+v", pinned)
	}
	copied := mustMCPJSON(t, "note_copy", map[string]any{"id": noteID})
	if int64(copied["id"].(float64)) == noteID {
		t.Fatalf("note_copy must create a new note: %+v", copied)
	}
	createdShare := mustMCPJSON(t, "share_create", map[string]any{"id": noteID, "expires_in_days": 3})
	shareID := int64(createdShare["id"].(float64))
	if shareID <= 0 || createdShare["token"] == nil || createdShare["path"] == nil {
		t.Fatalf("share_create response: %+v", createdShare)
	}
	listed := mustMCPJSON(t, "share_list", map[string]any{"id": noteID})
	if listed["shares"] == nil {
		t.Fatalf("share_list response missing shares: %+v", listed)
	}
	revoked := mustMCPJSON(t, "share_revoke", map[string]any{"id": noteID, "share_id": shareID})
	if revoked["message"] == nil {
		t.Fatalf("share_revoke response: %+v", revoked)
	}
	quota := mustMCPJSON(t, "quota_get", map[string]any{})
	if quota["notes_count"] == nil {
		t.Fatalf("quota_get response: %+v", quota)
	}

	// Backend read-only mode: list only read-only tools and reject writes even with valid schema.
	if err := saveMCPConfig(nil, boolPtr(true), nil); err != nil {
		t.Fatal(err)
	}
	listEnv := callMCPRaw(t, "tools/list", nil)
	if listEnv.Error != nil {
		t.Fatalf("tools/list error: %+v", listEnv.Error)
	}
	var listResult struct {
		Tools []struct {
			Name string `json:"name"`
			Anns struct {
				ReadOnly bool `json:"readOnlyHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(listEnv.Result, &listResult); err != nil {
		t.Fatal(err)
	}
	if len(listResult.Tools) != 13 {
		t.Fatalf("read-only tools/list count = %d, want 13", len(listResult.Tools))
	}
	for _, tool := range listResult.Tools {
		if !tool.Anns.ReadOnly {
			t.Fatalf("read-only tools/list exposed writable tool %s", tool.Name)
		}
	}
	// Existing read-only call still works.
	if _, isErr, rpcErr := testMCPToolCall(t, "quota_get", map[string]any{}); rpcErr != nil || isErr {
		t.Fatalf("read-only quota_get failed: rpcErr=%+v isErr=%v", rpcErr, isErr)
	}
	// Write call rejected by backend, and note count does not change.
	before, _ := model.CountActiveNotes(user.ID)
	_, _, rpcErr := testMCPToolCall(t, "note_create", map[string]any{"title": "blocked"})
	if rpcErr == nil || rpcErr.Code != mcpReadOnlyErrorCode || !strings.Contains(rpcErr.Message, "read-only") {
		t.Fatalf("read-only write should fail with %d, got %+v", mcpReadOnlyErrorCode, rpcErr)
	}
	after, _ := model.CountActiveNotes(user.ID)
	if after != before {
		t.Fatalf("read-only write changed notes count: before=%d after=%d", before, after)
	}

	// Disabled service returns HTTP 403 and stable code.
	if err := saveMCPConfig(boolPtr(false), nil, nil); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	w := rawMCPRequest(t, body)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "mcp_disabled") {
		t.Fatalf("disabled MCP status=%d body=%s", w.Code, w.Body.String())
	}
	if err := saveMCPConfig(boolPtr(true), boolPtr(false), nil); err != nil {
		t.Fatal(err)
	}
	if env := callMCPRaw(t, "tools/list", nil); env.Error != nil {
		t.Fatalf("re-enabled MCP failed: %+v", env.Error)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestMCPStatusAdminAPIsAndLogsRedaction(t *testing.T) {
	u, _ := setupPersonalHandlerDB(t)
	_ = model.SetConfig("mcp_enabled", "true")
	_ = model.SetConfig("mcp_read_only", "false")
	_ = model.SetConfig("mcp_manual_endpoints", "[]")
	_, _ = model.ClearMCPCallLogs()
	_ = u

	c, w := adminMCPTestContext(http.MethodGet, "/api/mcp/status", "192.168.1.20:1234", nil)
	GetMCPStatus(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status code=%d body=%s", w.Code, w.Body.String())
	}
	var status map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status["enabled"] != true || status["running"] != true || status["status"] != "running" {
		t.Fatalf("status flags mismatch: %+v", status)
	}
	if status["tool_count"].(float64) != 38 || status["read_only_tool_count"].(float64) != 13 {
		t.Fatalf("dynamic tool counts mismatch: %+v", status)
	}
	if status["transport"].(map[string]any)["name"] != "Streamable HTTP" {
		t.Fatalf("transport mismatch: %+v", status["transport"])
	}
	if status["auth"].(map[string]any)["mode"] != "none" {
		t.Fatalf("auth mismatch: %+v", status["auth"])
	}
	if len(status["categories"].([]any)) != 10 || len(status["tools"].([]any)) != 38 {
		t.Fatalf("categories/tools missing: %+v", status)
	}
	policy := status["network_policy"].(map[string]any)
	if policy["mode"] != "trusted" || len(policy["default_trusted_cidrs"].([]any)) < 6 {
		t.Fatalf("network policy summary mismatch: %+v", policy)
	}
	if !strings.Contains(policy["summary"].(string), "可信局域网") {
		t.Fatalf("network policy friendly summary missing: %+v", policy)
	}
	warningsRaw, _ := json.Marshal(status["warnings"])
	if !strings.Contains(string(warningsRaw), "读写权限") {
		t.Fatalf("warnings must mention read/write risk: %s", warningsRaw)
	}

	// Call logs: success, tool_error, invalid params, unknown tool, readonly denied, unknown method, notification.
	secret := "SECRET_NOTE_BODY_9f8e7d"
	mustMCPJSON(t, "note_create", map[string]any{"title": secret, "content": "<p>" + secret + "</p>"})
	_, _, _ = testMCPToolCall(t, "note_get", map[string]any{"id": 999999})
	_, _, _ = testMCPToolCall(t, "note_get", map[string]any{"id": "bad"})
	_, _, _ = testMCPToolCall(t, secret, map[string]any{})
	_ = saveMCPConfig(nil, boolPtr(true), nil)
	_, _, _ = testMCPToolCall(t, "note_create", map[string]any{"title": "blocked"})
	_ = saveMCPConfig(nil, boolPtr(false), nil)
	callMCPRaw(t, secret, nil)
	// notifications/initialized without id returns 202 and logs method only
	notifBody, _ := json.Marshal(gin.H{"jsonrpc": "2.0", "method": "notifications/initialized"})
	_ = rawMCPRequest(t, notifBody)

	logs, total, err := model.ListMCPCallLogs(1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || len(logs) == 0 {
		t.Fatal("expected MCP call logs")
	}
	results := map[string]bool{}
	for _, item := range logs {
		results[item.Result] = true
		if item.Method == secret || item.ToolName == secret || strings.Contains(item.ToolName, secret) {
			t.Fatalf("raw sensitive input leaked into call log: %+v", item)
		}
		if item.ToolName != "" && item.ToolName != "unknown" {
			if _, ok := mcpToolSpecByName(item.ToolName); !ok {
				t.Fatalf("non-canonical tool name in log: %+v", item)
			}
		}
	}
	for _, want := range []string{"success", "tool_error", "invalid_params", "unknown_tool", "readonly_denied", "unknown_method", "notification"} {
		if !results[want] {
			t.Fatalf("missing logged result %q in %+v", want, results)
		}
	}
	rawLogs, _ := json.Marshal(logs)
	if strings.Contains(string(rawLogs), secret) || strings.Contains(string(rawLogs), "arguments") {
		t.Fatalf("call logs leaked content or arguments: %s", rawLogs)
	}

	// Admin logs endpoint returns redacted rows and pagination metadata.
	c, w = adminMCPTestContext(http.MethodGet, "/api/mcp/logs?page=1&page_size=5", "192.168.1.20:1234", nil)
	GetMCPCallLogs(c)
	if w.Code != http.StatusOK {
		t.Fatalf("mcp logs status=%d body=%s", w.Code, w.Body.String())
	}
	var page struct {
		Logs      []model.MCPCallLog `json:"logs"`
		Total     int                `json:"total"`
		PageSize  int                `json:"page_size"`
		Retention int                `json:"retention_limit"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != total || len(page.Logs) != 5 || page.PageSize != 5 || page.Retention != 500 {
		t.Fatalf("logs pagination mismatch: %+v", page)
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("logs HTTP response leaked note content: %s", w.Body.String())
	}

	c, w = adminMCPTestContext(http.MethodDelete, "/api/mcp/logs", "192.168.1.20:1234", nil)
	ClearMCPCallLogs(c)
	if w.Code != http.StatusOK {
		t.Fatalf("clear logs status=%d body=%s", w.Code, w.Body.String())
	}
	_, totalAfter, err := model.ListMCPCallLogs(1, 20)
	if err != nil || totalAfter != 0 {
		t.Fatalf("logs should be cleared: total=%d err=%v", totalAfter, err)
	}

	// Retention cap keeps latest 500 rows.
	for i := 0; i < 510; i++ {
		model.LogMCPCall("ping", "", "success", 1)
	}
	_, retained, err := model.ListMCPCallLogs(1, 20)
	if err != nil || retained != 500 {
		t.Fatalf("log retention = %d, want 500 (err=%v)", retained, err)
	}
}

func TestMCPStatusStandardAndAllSourcesNetworkPolicy(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)
	t.Setenv("PERSONAL_NETWORK_MODE", "all")
	c, w := adminMCPTestContext(http.MethodGet, "/api/mcp/status", "192.168.1.20:1234", nil)
	GetMCPStatus(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status code=%d", w.Code)
	}
	var status map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &status)
	policy := status["network_policy"].(map[string]any)
	if policy["all_sources"] != true || policy["mode"] != "all" {
		t.Fatalf("all-sources policy not reflected: %+v", policy)
	}
	if !strings.Contains(policy["summary"].(string), "仍保留") {
		t.Fatalf("all-sources friendly summary missing: %+v", policy)
	}
	warnings, _ := json.Marshal(status["warnings"])
	if !strings.Contains(string(warnings), "全部来源放行模式") {
		t.Fatalf("all-sources warning missing: %s", warnings)
	}

	t.Setenv("PERSONAL_MODE", "0")
	c, w = adminMCPTestContext(http.MethodGet, "/api/mcp/status", "192.168.1.20:1234", nil)
	GetMCPStatus(c)
	_ = json.Unmarshal(w.Body.Bytes(), &status)
	if status["running"] != false || status["status"] != "standard_mode" || status["personal_mode"] != false {
		t.Fatalf("standard mode status mismatch: %+v", status)
	}
	if !strings.Contains(string(mustJSON(t, status["auth"])), "标准登录模式") {
		t.Fatalf("auth summary should explain standard mode: %+v", status["auth"])
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

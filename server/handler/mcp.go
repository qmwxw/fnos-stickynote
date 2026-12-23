package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"stickynote/app"
	"stickynote/model"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func canonicalMCPMethod(method string) string {
	switch method {
	case "initialize", "ping", "tools/list", "tools/call", "notifications/initialized":
		return method
	default:
		return "unknown"
	}
}

func MCP(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !personalModeEnabled() {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	if !mcpEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "MCP service is disabled", "code": "mcp_disabled"})
		return
	}
	user, status, msg, code := currentPersonalUserWithCode(c)
	if status != http.StatusOK {
		c.JSON(status, gin.H{"error": msg, "code": code})
		return
	}
	uid := user.ID
	c.Set("userID", uid)
	c.Set("username", user.Username)
	c.Set("role", user.Role)
	c.Set("tokenVersion", user.TokenVersion)
	var req mcpRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.JSONRPC != "2.0" {
		c.JSON(400, gin.H{"jsonrpc": "2.0", "id": nil, "error": gin.H{"code": -32600, "message": "Invalid request"}})
		return
	}
	started := time.Now()
	logMethod := canonicalMCPMethod(req.Method)
	logTool := ""
	logResult := "success"
	defer func() {
		model.LogMCPCall(logMethod, logTool, logResult, time.Since(started).Milliseconds())
	}()
	if len(req.ID) == 0 {
		logResult = "notification"
		c.AbortWithStatus(202)
		return
	}
	reply := func(result any) {
		if payload, ok := result.(gin.H); ok {
			if isErr, _ := payload["isError"].(bool); isErr {
				logResult = "tool_error"
			} else {
				logResult = "success"
			}
		}
		c.JSON(200, gin.H{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
	failAs := func(code int, msg, result string) {
		logResult = result
		c.JSON(200, gin.H{"jsonrpc": "2.0", "id": req.ID, "error": gin.H{"code": code, "message": msg}})
	}
	fail := func(code int, msg string) {
		switch code {
		case -32602:
			failAs(code, msg, "invalid_params")
		case -32601:
			failAs(code, msg, "unknown_method")
		case mcpReadOnlyErrorCode:
			failAs(code, msg, "readonly_denied")
		default:
			failAs(code, msg, "rpc_error")
		}
	}
	tools := mcpTools()
	listTools := tools
	if mcpReadOnlyMode() {
		listTools = mcpReadOnlyTools()
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := mcpDefaultProtocol
		if mcpProtocolSupported(p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		reply(gin.H{
			"protocolVersion": version,
			"capabilities":    gin.H{"tools": gin.H{}},
			"serverInfo":      gin.H{"name": mcpServerName, "version": mcpServerVersion()},
		})
	case "ping":
		reply(gin.H{})
	case "tools/list":
		reply(gin.H{"tools": listTools})
	case "tools/call":
		var p struct {
			Name      string                     `json:"name"`
			Arguments map[string]json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &p) != nil {
			fail(-32602, "Invalid arguments")
			return
		}
		logTool = mcpCanonicalToolName(p.Name)
		if p.Arguments == nil {
			p.Arguments = map[string]json.RawMessage{}
		}
		spec, known := mcpToolSpecByName(p.Name)
		if !known {
			failAs(-32602, "Unknown or disabled tool", "unknown_tool")
			return
		}
		if err := validateMCPArguments(tools, p.Name, p.Arguments); err != "" {
			fail(-32602, err)
			return
		}
		if mcpReadOnlyMode() && !spec.ReadOnly {
			fail(mcpReadOnlyErrorCode, "MCP service is in read-only mode; tool "+p.Name+" is disabled")
			return
		}
		var id int64
		_ = json.Unmarshal(p.Arguments["id"], &id)
		if p.Name == "attachment_download" {
			mcpAttachmentDownload(c, reply, fail, uid, p.Arguments)
			return
		}
		if p.Name == "note_batch_move" {
			mcpBatchMove(c, reply, fail, uid, p.Arguments)
			return
		}
		if p.Name == "note_append" || p.Name == "attachment_link" {
			mcpAppend(c, reply, fail, uid, id, p.Name, p.Arguments)
			return
		}
		h, method, pathParams, query, ok := mcpHandlerFor(p.Name, c, uid, p.Arguments)
		if !ok {
			failAs(-32602, "Unknown or disabled tool", "unknown_tool")
			return
		}
		if h == nil {
			fail(-32602, "Invalid arguments")
			return
		}
		bodyArgs := map[string]json.RawMessage{}
		for k, v := range p.Arguments {
			if _, isPath := pathParams[k]; !isPath {
				bodyArgs[k] = v
			}
		}
		if p.Name == "attachment_upload" {
			// Upload needs the original filename and base64 payload before multipart conversion.
			if msg := mcpInvokeUpload(c, reply, fail, uid, user, p.Arguments); msg != "" {
				fail(-32602, msg)
			}
			return
		}
		body, _ := json.Marshal(bodyArgs)
		recorder := httptest.NewRecorder()
		inner, _ := gin.CreateTestContext(recorder)
		inner.Request = c.Request.Clone(c.Request.Context())
		inner.Request.Method = method
		inner.Request.URL = &url.URL{Path: "/mcp", RawQuery: query.Encode()}
		inner.Request.Header = make(http.Header)
		inner.Request.Header.Set("Content-Type", "application/json")
		inner.Request.Body = io.NopCloser(bytes.NewReader(body))
		inner.Request.ContentLength = int64(len(body))
		inner.Params = gin.Params{}
		for k, v := range pathParams {
			inner.Params = append(inner.Params, gin.Param{Key: k, Value: v})
		}
		inner.Set("userID", uid)
		inner.Set("username", user.Username)
		inner.Set("role", user.Role)
		inner.Set("tokenVersion", user.TokenVersion)
		h(inner)
		inner.Writer.WriteHeaderNow()
		reply(gin.H{"content": []gin.H{{"type": "text", "text": recorder.Body.String()}}, "isError": recorder.Code >= 400})
	default:
		logMethod = "unknown"
		fail(-32601, "Method not found")
	}
}

func mcpHandlerFor(name string, c *gin.Context, uid int64, args map[string]json.RawMessage) (gin.HandlerFunc, string, map[string]string, url.Values, bool) {
	path := map[string]string{}
	q := url.Values{}
	for _, k := range []string{"q", "page", "page_size", "tag", "folder_id", "sort_by", "note_id"} {
		if raw, ok := args[k]; ok {
			var v string
			if json.Unmarshal(raw, &v) != nil {
				v = string(raw)
			} else if k == "note_id" || k == "folder_id" {
				var n int64
				if json.Unmarshal(raw, &n) == nil {
					v = strconv.FormatInt(n, 10)
				}
			}
			q.Set(k, v)
		}
	}
	if raw, ok := args["id"]; ok {
		var id int64
		if json.Unmarshal(raw, &id) == nil && id > 0 {
			path["id"] = strconv.FormatInt(id, 10)
		}
	}
	if raw, ok := args["history_id"]; ok {
		var id int64
		if json.Unmarshal(raw, &id) == nil && id > 0 {
			path["history_id"] = strconv.FormatInt(id, 10)
		}
	}
	if raw, ok := args["share_id"]; ok {
		var id int64
		if json.Unmarshal(raw, &id) == nil && id > 0 {
			path["share_id"] = strconv.FormatInt(id, 10)
		}
	}
	if raw, ok := args["filename"]; ok && name == "attachment_delete" {
		var fn string
		if json.Unmarshal(raw, &fn) != nil || !safeAttachmentFilename(fn) {
			return nil, "", path, q, true
		}
		path["filename"] = fn
	}
	if name == "note_recent" {
		limit := "20"
		if raw, ok := args["limit"]; ok {
			var n int64
			if json.Unmarshal(raw, &n) != nil || n < 1 || n > 100 {
				return nil, "", path, q, true
			}
			limit = strconv.FormatInt(n, 10)
		}
		q = url.Values{"page": {"1"}, "page_size": {limit}, "sort_by": {"updated_at"}}
		path = map[string]string{}
		return ListNotes, http.MethodGet, path, q, true
	}
	switch name {
	case "note_list", "note_search":
		if name == "note_search" {
			q.Set("q", "")
			var kw string
			_ = json.Unmarshal(args["q"], &kw)
			q.Set("q", kw)
		}
		return ListNotes, http.MethodGet, path, q, true
	case "note_get":
		return GetNote, http.MethodGet, path, q, true
	case "folder_list":
		return ListFolders, http.MethodGet, path, q, true
	case "tag_list":
		return GetAllTags, http.MethodGet, path, q, true
	case "history_list":
		return ListNoteHistory, http.MethodGet, path, q, true
	case "history_get":
		return GetNoteHistory, http.MethodGet, path, q, true
	case "trash_list":
		return ListTrash, http.MethodGet, path, q, true
	case "attachment_list":
		return ListAttachments, http.MethodGet, path, q, true
	case "attachment_delete":
		return DeleteAttachment, http.MethodDelete, path, q, true
	case "attachment_upload":
		return Upload, http.MethodPost, path, q, true
	case "note_create":
		return CreateNote, http.MethodPost, path, q, true
	case "note_update":
		return UpdateNote, http.MethodPut, path, q, true
	case "note_move":
		return MoveNoteToFolder, http.MethodPut, path, q, true
	case "note_pin":
		return PinNote, http.MethodPut, path, q, true
	case "note_copy":
		return CopyNoteToFolder, http.MethodPost, path, q, true
	case "note_trash":
		return DeleteNote, http.MethodDelete, path, q, true
	case "note_restore":
		return RestoreNote, http.MethodPost, path, q, true
	case "note_delete_permanent":
		return PermanentDeleteNote, http.MethodDelete, path, q, true
	case "note_batch_delete":
		return BatchDeleteNotes, http.MethodPost, path, q, true
	case "trash_empty":
		return EmptyTrash, http.MethodDelete, path, q, true
	case "folder_create":
		return CreateFolder, http.MethodPost, path, q, true
	case "folder_update":
		return UpdateFolder, http.MethodPut, path, q, true
	case "folder_delete":
		return DeleteFolder, http.MethodDelete, path, q, true
	case "tag_create":
		return CreateTag, http.MethodPost, path, q, true
	case "tag_rename":
		return RenameTag, http.MethodPut, path, q, true
	case "tag_move":
		return MoveTag, http.MethodPut, path, q, true
	case "tag_delete":
		return DeleteTag, http.MethodDelete, path, q, true
	case "history_restore":
		return RestoreNoteHistory, http.MethodPost, path, q, true
	case "share_list":
		return ListNoteShares, http.MethodGet, path, q, true
	case "share_create":
		return CreateNoteShare, http.MethodPost, path, q, true
	case "share_revoke":
		return RevokeNoteShare, http.MethodDelete, path, q, true
	case "quota_get":
		return GetQuota, http.MethodGet, path, q, true
	}
	return nil, "", path, q, false
}

func mcpInvokeUpload(c *gin.Context, reply func(any), fail func(int, string), uid int64, user *model.User, args map[string]json.RawMessage) string {
	var name, encoded string
	if json.Unmarshal(args["filename"], &name) != nil || json.Unmarshal(args["data"], &encoded) != nil || !safeUploadName(name) || len(encoded) > 12<<20 {
		fail(-32602, "Invalid filename or file size")
		return ""
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 8<<20 {
		fail(-32602, "Invalid base64 or file exceeds 8 MiB")
		return ""
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", name)
	if err != nil {
		fail(-32602, "Invalid filename")
		return ""
	}
	if _, err = part.Write(data); err != nil {
		fail(-32603, "Unable to prepare upload")
		return ""
	}
	if err = mw.Close(); err != nil {
		fail(-32603, "Unable to prepare upload")
		return ""
	}
	recorder := httptest.NewRecorder()
	inner, _ := gin.CreateTestContext(recorder)
	inner.Request = c.Request.Clone(c.Request.Context())
	inner.Request.Method = http.MethodPost
	inner.Request.URL = &url.URL{Path: "/mcp"}
	inner.Request.Header = make(http.Header)
	inner.Request.Header.Set("Content-Type", mw.FormDataContentType())
	inner.Request.Body = io.NopCloser(&buf)
	inner.Request.ContentLength = int64(buf.Len())
	defer func() {
		if inner.Request.MultipartForm != nil {
			_ = inner.Request.MultipartForm.RemoveAll()
		}
	}()
	inner.Set("userID", uid)
	inner.Set("username", user.Username)
	inner.Set("role", user.Role)
	inner.Set("tokenVersion", user.TokenVersion)
	Upload(inner)
	inner.Writer.WriteHeaderNow()
	reply(gin.H{"content": []gin.H{{"type": "text", "text": recorder.Body.String()}}, "isError": recorder.Code >= 400})
	return ""
}

func safeUploadName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name && !strings.ContainsAny(name, "\\\r\n\x00")
}

func safeAttachmentFilename(name string) bool {
	return safeUploadName(name) && !strings.Contains(name, "/")
}

func mcpBatchMove(c *gin.Context, reply func(any), fail func(int, string), uid int64, args map[string]json.RawMessage) {
	var req struct {
		IDs      []int64 `json:"ids"`
		FolderID *int64  `json:"folder_id"`
	}
	if json.Unmarshal(args["folder_id"], &req.FolderID) != nil || req.FolderID == nil || *req.FolderID < 0 {
		fail(-32602, "Invalid folder_id")
		return
	}
	if err := json.Unmarshal(args["ids"], &req.IDs); err != nil || len(req.IDs) == 0 || len(req.IDs) > 100 {
		fail(-32602, "Invalid ids")
		return
	}
	var folderID *int64
	if *req.FolderID > 0 {
		v := *req.FolderID
		folderID = &v
		if folderRequiresUnlock(c, v) {
			reply(gin.H{"content": []gin.H{{"type": "text", "text": `{"error":"文件夹已加密，请先解锁"}`}}, "isError": true})
			return
		}
	}
	moved := []int64{}
	for _, id := range req.IDs {
		if id <= 0 {
			fail(-32602, "Invalid note id")
			return
		}
		locked, err := model.FolderLockedForNote(id, uid, nil)
		if err != nil || locked {
			reply(gin.H{"content": []gin.H{{"type": "text", "text": `{"error":"Note unavailable or locked"}`}}, "isError": true})
			return
		}
		if _, err := app.NewServerNoteService(0).MoveNoteToFolder(id, uid, folderID); err != nil {
			reply(gin.H{"content": []gin.H{{"type": "text", "text": `{"error":"Move failed"}`}}, "isError": true})
			return
		}
		moved = append(moved, id)
	}
	result, _ := json.Marshal(gin.H{"moved": moved, "folder_id": folderID})
	reply(gin.H{"content": []gin.H{{"type": "text", "text": string(result)}}})
}

func mcpAppend(c *gin.Context, reply func(any), fail func(int, string), uid, id int64, toolName string, args map[string]json.RawMessage) {
	var version int64
	if json.Unmarshal(args["version"], &version) != nil || version <= 0 {
		fail(-32602, "Invalid version")
		return
	}
	var addition string
	if toolName == "attachment_link" {
		var name, label string
		if json.Unmarshal(args["filename"], &name) != nil || json.Unmarshal(args["label"], &label) != nil {
			fail(-32602, "Invalid filename or label")
			return
		}
		if !safeAttachmentFilename(name) {
			fail(-32602, "Invalid filename")
			return
		}
		owner, err := model.GetUploadOwner(name)
		if err != nil || owner != uid {
			fail(-32602, "Attachment unavailable")
			return
		}
		info, err := os.Lstat(filepath.Join(uploadDir, name))
		if err != nil || !info.Mode().IsRegular() {
			fail(-32602, "Attachment unavailable")
			return
		}
		if strings.TrimSpace(label) == "" {
			fail(-32602, "Nonempty label required")
			return
		}
		meta, metaOK, _ := model.GetUploadInfo(name)
		var dataAttrs strings.Builder
		dataAttrs.WriteString(" data-attachment-name=\"" + html.EscapeString(label) + "\"")
		if metaOK && meta != nil && meta.Size >= 0 {
			dataAttrs.WriteString(" data-attachment-size=\"" + strconv.FormatInt(meta.Size, 10) + "\"")
		}
		if mimeType := strings.TrimSpace(strings.Split(uploadMime(meta, name), ";")[0]); mimeType != "" {
			dataAttrs.WriteString(" data-attachment-mime=\"" + html.EscapeString(mimeType) + "\"")
		}
		addition = "<a href=\"/uploads/" + html.EscapeString(url.PathEscape(name)) + "?download=1\" class=\"sn-attachment-card\"" + dataAttrs.String() + ">" + html.EscapeString(label) + "</a>"
	} else {
		if json.Unmarshal(args["text"], &addition) != nil || strings.TrimSpace(addition) == "" {
			fail(-32602, "Nonempty text required")
			return
		}
		addition = strings.ReplaceAll(html.EscapeString(addition), "\n", "<br>")
	}
	note, err := model.GetNote(id, uid)
	if err != nil || note == nil || note.IsEncrypted {
		fail(-32602, "Note unavailable or encrypted")
		return
	}
	locked, err := model.FolderLockedForNote(id, uid, nil)
	if err != nil || locked {
		fail(-32602, "Note unavailable or locked")
		return
	}
	if note.Version != version {
		reply(gin.H{"content": []gin.H{{"type": "text", "text": "Version conflict: reload note before appending"}}, "isError": true})
		return
	}
	body, _ := json.Marshal(gin.H{"title": note.Title, "tags": note.Tags, "version": version, "content": note.Content + "<p>" + addition + "</p>"})
	recorder := httptest.NewRecorder()
	inner, _ := gin.CreateTestContext(recorder)
	inner.Request = c.Request.Clone(c.Request.Context())
	inner.Request.Method = http.MethodPut
	inner.Request.URL = &url.URL{Path: "/mcp"}
	inner.Request.Header = make(http.Header)
	inner.Request.Header.Set("Content-Type", "application/json")
	inner.Request.Body = io.NopCloser(bytes.NewReader(body))
	inner.Request.ContentLength = int64(len(body))
	inner.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(id, 10)}}
	inner.Set("userID", uid)
	inner.Set("username", c.GetString("username"))
	inner.Set("role", c.GetString("role"))
	inner.Set("tokenVersion", c.GetInt64("tokenVersion"))
	UpdateNote(inner)
	inner.Writer.WriteHeaderNow()
	reply(gin.H{"content": []gin.H{{"type": "text", "text": recorder.Body.String()}}, "isError": recorder.Code >= 400})
}

func mcpAttachmentDownload(c *gin.Context, reply func(any), fail func(int, string), uid int64, args map[string]json.RawMessage) {
	var name string
	if json.Unmarshal(args["filename"], &name) != nil || !safeAttachmentFilename(name) {
		fail(-32602, "Invalid filename")
		return
	}
	meta, exists, err := model.GetUploadInfo(name)
	if err != nil || !exists || meta.UserID != uid || meta.Size < 0 || meta.Size > 8<<20 {
		fail(-32602, "Attachment unavailable or exceeds 8 MiB")
		return
	}
	path := filepath.Join(uploadDir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != meta.Size {
		fail(-32603, "Attachment unavailable")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		fail(-32603, "Attachment unavailable")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil || int64(len(data)) != meta.Size {
		fail(-32603, "Attachment read failed")
		return
	}
	sum := sha256.Sum256(data)
	actualSHA := hex.EncodeToString(sum[:])
	if meta.Sha256 != "" && !strings.EqualFold(meta.Sha256, actualSHA) {
		fail(-32603, "Attachment integrity check failed")
		return
	}
	result, _ := json.Marshal(gin.H{
		"filename": name, "original_name": uploadDisplayName(meta, name), "mime": uploadMime(meta, name),
		"size": meta.Size, "sha256": actualSHA, "data": base64.StdEncoding.EncodeToString(data),
	})
	reply(gin.H{"content": []gin.H{{"type": "text", "text": string(result)}}})
}

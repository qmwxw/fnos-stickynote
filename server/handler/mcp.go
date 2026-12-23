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
	"unicode/utf8"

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

func MCP(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !personalModeEnabled() {
		c.AbortWithStatus(http.StatusForbidden)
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
	if len(req.ID) == 0 {
		c.AbortWithStatus(202)
		return
	}
	reply := func(result any) { c.JSON(200, gin.H{"jsonrpc": "2.0", "id": req.ID, "result": result}) }
	fail := func(code int, msg string) {
		c.JSON(200, gin.H{"jsonrpc": "2.0", "id": req.ID, "error": gin.H{"code": code, "message": msg}})
	}
	str := gin.H{"type": "string"}
	maxStr := func(n int) gin.H { return gin.H{"type": "string", "maxLength": n} }
	integer := gin.H{"type": "integer", "minimum": 1}
	nonNegInt := gin.H{"type": "integer", "minimum": 0}
	pageInt := gin.H{"type": "integer", "minimum": 1, "maximum": 100000}
	pageSize := gin.H{"type": "integer", "minimum": 1, "maximum": 100}
	enumStr := func(values ...string) gin.H {
		return gin.H{"type": "string", "enum": values}
	}
	tool := func(name, desc string, props gin.H, required []string) gin.H {
		if required == nil {
			required = []string{}
		}
		return gin.H{"name": name, "description": desc, "inputSchema": gin.H{"type": "object", "properties": props, "required": required, "additionalProperties": false}}
	}
	positionProp := enumStr("up", "down", "top", "bottom")
	tools := []gin.H{
		tool("note_list", "List visible notes with pagination and optional filters", gin.H{
			"page": pageInt, "page_size": pageSize, "q": maxStr(200), "tag": maxStr(64),
			"folder_id": nonNegInt, "sort_by": enumStr("updated_at", "created_at", "title"),
		}, nil),
		tool("note_search", "Search visible notes", gin.H{"q": maxStr(200), "page": pageInt, "page_size": pageSize}, []string{"q"}),
		tool("note_recent", "List recently updated visible notes", gin.H{"limit": pageSize}, nil),
		tool("note_get", "Read a note", gin.H{"id": integer}, []string{"id"}),
		tool("folder_list", "List folders", gin.H{}, nil),
		tool("tag_list", "List tags", gin.H{}, nil),
		tool("history_list", "List a note's history versions", gin.H{"id": integer, "page": pageInt, "page_size": pageSize}, []string{"id"}),
		tool("history_get", "Read one note history version", gin.H{"id": integer, "history_id": integer}, []string{"id", "history_id"}),
		tool("trash_list", "List trashed notes", gin.H{"page": pageInt, "page_size": pageSize}, nil),
		tool("attachment_download", "Download an owned attachment as base64, maximum 8 MiB", gin.H{"filename": maxStr(255)}, []string{"filename"}),
		tool("attachment_list", "List owned attachments with pagination, metadata and note associations", gin.H{
			"page": pageInt, "page_size": pageSize, "note_id": integer,
		}, nil),
		tool("attachment_link", "Append an owned attachment link to a note using its current version", gin.H{
			"id": integer, "version": integer, "filename": maxStr(255), "label": maxStr(200),
		}, []string{"id", "version", "filename", "label"}),
		tool("attachment_upload", "Upload a file (base64, maximum 8 MiB); returns a link and metadata for note content", gin.H{
			"filename": maxStr(255), "data": gin.H{"type": "string", "maxLength": 12 << 20},
		}, []string{"filename", "data"}),
		tool("attachment_delete", "Delete an unreferenced owned attachment", gin.H{"filename": maxStr(255)}, []string{"filename"}),
		tool("note_create", "Create a note with HTML content", gin.H{
			"title": maxStr(200), "content": str, "tags": maxStr(4000), "folder_id": nonNegInt,
		}, []string{"title"}),
		tool("note_update", "Replace note content using current version", gin.H{
			"id": integer, "title": maxStr(200), "content": str, "tags": maxStr(4000), "version": integer,
		}, []string{"id", "title", "content", "tags", "version"}),
		tool("note_append", "Append plain text without replacing existing content; requires current version", gin.H{
			"id": integer, "text": gin.H{"type": "string", "maxLength": 1 << 20}, "version": integer,
		}, []string{"id", "text", "version"}),
		tool("note_move", "Move a note to a folder (folder_id 0 means default folder)", gin.H{
			"id": integer, "folder_id": nonNegInt,
		}, []string{"id", "folder_id"}),
		tool("note_trash", "Move note to trash", gin.H{"id": integer}, []string{"id"}),
		tool("note_restore", "Restore note from trash", gin.H{"id": integer}, []string{"id"}),
		tool("note_delete_permanent", "Permanently delete a note from trash", gin.H{"id": integer}, []string{"id"}),
		tool("note_batch_delete", "Move multiple notes to trash", gin.H{
			"ids": gin.H{"type": "array", "minItems": 1, "maxItems": 100, "items": gin.H{"type": "integer", "minimum": 1}},
		}, []string{"ids"}),
		tool("note_batch_move", "Move multiple notes to a folder", gin.H{
			"ids":       gin.H{"type": "array", "minItems": 1, "maxItems": 100, "items": gin.H{"type": "integer", "minimum": 1}},
			"folder_id": nonNegInt,
		}, []string{"ids", "folder_id"}),
		tool("trash_empty", "Permanently delete all notes in trash", gin.H{}, nil),
		tool("folder_create", "Create a folder (optional parent_id for up to 3 levels)", gin.H{
			"name": maxStr(64), "parent_id": integer,
		}, []string{"name"}),
		tool("folder_update", "Rename or reorder a folder", gin.H{
			"id": integer, "name": maxStr(64), "position": positionProp,
		}, []string{"id"}),
		tool("folder_delete", "Delete an empty folder", gin.H{"id": integer}, []string{"id"}),
		tool("tag_create", "Create a tag", gin.H{"name": maxStr(32)}, []string{"name"}),
		tool("tag_rename", "Rename a tag across visible notes", gin.H{"old_tag": maxStr(32), "new_tag": maxStr(32)}, []string{"old_tag", "new_tag"}),
		tool("tag_move", "Reorder a tag", gin.H{"tag": maxStr(32), "position": positionProp}, []string{"tag", "position"}),
		tool("tag_delete", "Delete a tag from visible notes", gin.H{"tag": maxStr(32)}, []string{"tag"}),
		tool("history_restore", "Restore a note to a history version using current note version", gin.H{
			"id": integer, "history_id": integer, "version": integer,
		}, []string{"id", "history_id", "version"}),
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := "2025-03-26"
		if p.ProtocolVersion == "2025-06-18" || p.ProtocolVersion == "2025-11-25" || p.ProtocolVersion == "2025-03-26" {
			version = p.ProtocolVersion
		}
		serverVersion := Version
		if serverVersion == "" {
			serverVersion = "dev"
		}
		reply(gin.H{"protocolVersion": version, "capabilities": gin.H{"tools": gin.H{}}, "serverInfo": gin.H{"name": "stickynote-personal", "version": serverVersion}})
	case "ping":
		reply(gin.H{})
	case "tools/list":
		reply(gin.H{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string                     `json:"name"`
			Arguments map[string]json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &p) != nil {
			fail(-32602, "Invalid arguments")
			return
		}
		if p.Arguments == nil {
			p.Arguments = map[string]json.RawMessage{}
		}
		if err := validateMCPArguments(tools, p.Name, p.Arguments); err != "" {
			fail(-32602, err)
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
			fail(-32602, "Unknown or disabled tool")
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
		addition = "<a href=\"/uploads/" + html.EscapeString(url.PathEscape(name)) + "?download=1\" class=\"sn-attachment-card\">📎 " + html.EscapeString(label) + "</a>"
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

// validateMCPArguments enforces the advertised schema before any handler is called.
func validateMCPArguments(tools []gin.H, name string, args map[string]json.RawMessage) string {
	for _, tool := range tools {
		if tool["name"] != name {
			continue
		}
		schema := tool["inputSchema"].(gin.H)
		props := schema["properties"].(gin.H)
		for _, key := range schema["required"].([]string) {
			if _, ok := args[key]; !ok {
				return "Missing required argument: " + key
			}
		}
		for key, raw := range args {
			prop, ok := props[key]
			if !ok {
				return "Unknown argument: " + key
			}
			if string(raw) == "null" {
				return "Null argument: " + key
			}
			if msg := validateMCPValue(prop, raw, key); msg != "" {
				return msg
			}
		}
		return ""
	}
	return "Unknown or disabled tool"
}

func validateMCPValue(propAny any, raw json.RawMessage, key string) string {
	prop, ok := propAny.(gin.H)
	if !ok {
		return "Invalid schema for: " + key
	}
	typ, _ := prop["type"].(string)
	switch typ {
	case "string":
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return "Expected string: " + key
		}
		if maxLen, ok := prop["maxLength"].(int); ok && utf8.RuneCountInString(value) > maxLen {
			return "String too long: " + key
		}
		if enumVals, ok := prop["enum"].([]string); ok {
			valid := false
			for _, allowed := range enumVals {
				if value == allowed {
					valid = true
					break
				}
			}
			if !valid {
				return "Invalid value for: " + key
			}
		}
	case "integer":
		var value int64
		if json.Unmarshal(raw, &value) != nil {
			return "Expected integer: " + key
		}
		if min, ok := toInt64(prop["minimum"]); ok && value < min {
			return "Integer below minimum: " + key
		}
		if max, ok := toInt64(prop["maximum"]); ok && value > max {
			return "Integer above maximum: " + key
		}
	case "array":
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return "Expected array: " + key
		}
		if min, ok := toInt64(prop["minItems"]); ok && int64(len(items)) < min {
			return "Array too short: " + key
		}
		if max, ok := toInt64(prop["maxItems"]); ok && int64(len(items)) > max {
			return "Array too long: " + key
		}
		for _, item := range items {
			if string(item) == "null" {
				return "Null array item: " + key
			}
			if msg := validateMCPValue(prop["items"], item, key); msg != "" {
				return msg
			}
		}
	case "boolean":
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return "Expected boolean: " + key
		}
	default:
		return "Unsupported argument type: " + key
	}
	return ""
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	default:
		return 0, false
	}
}

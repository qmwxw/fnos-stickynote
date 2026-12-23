package model

import (
	"strings"
	"time"
	"unicode/utf8"

	"stickynote/database"
	"stickynote/logger"
)

const mcpCallLogKeep = 500

// MCPCallLog stores only redacted metadata. Arguments, note content and
// attachment payloads/filenames are never persisted here.
type MCPCallLog struct {
	ID         int64     `json:"id"`
	Method     string    `json:"method"`
	ToolName   string    `json:"tool_name"`
	Result     string    `json:"result"`
	DurationMS int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

func clampLogLabel(v string, max int) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if utf8.RuneCountInString(v) > max {
		v = string([]rune(v)[:max])
	}
	return v
}

// LogMCPCall appends one redacted call record and trims history to the latest
// mcpCallLogKeep rows. Failures are logged and never break the MCP response.
func LogMCPCall(method, toolName, result string, durationMS int64) {
	if database.DB == nil {
		return
	}
	method = clampLogLabel(method, 64)
	if method == "" {
		method = "unknown"
	}
	toolName = clampLogLabel(toolName, 64)
	result = clampLogLabel(result, 32)
	if result == "" {
		result = "success"
	}
	if durationMS < 0 {
		durationMS = 0
	}
	if _, err := database.DB.Exec(
		"INSERT INTO mcp_call_logs (method, tool_name, result, duration_ms) VALUES (?, ?, ?, ?)",
		method, toolName, result, durationMS,
	); err != nil {
		logger.Error("LogMCPCall insert failed: %v", err)
		return
	}
	if _, err := database.DB.Exec(
		"DELETE FROM mcp_call_logs WHERE id NOT IN (SELECT id FROM mcp_call_logs ORDER BY id DESC LIMIT ?)",
		mcpCallLogKeep,
	); err != nil {
		logger.Error("LogMCPCall retention failed: %v", err)
	}
}

func ListMCPCallLogs(page, pageSize int) ([]MCPCallLog, int, error) {
	if database.DB == nil {
		return []MCPCallLog{}, 0, ErrDBUnavailable
	}
	var total int
	if err := database.DB.QueryRow("SELECT COUNT(*) FROM mcp_call_logs").Scan(&total); err != nil {
		return nil, 0, err
	}
	const maxPage = 100000
	if page < 1 {
		page = 1
	} else if page > maxPage {
		page = maxPage
	}
	if pageSize < 1 {
		pageSize = 20
	} else if pageSize > 100 {
		pageSize = 100
	}
	rows, err := database.DB.Query(
		"SELECT id, method, tool_name, result, duration_ms, created_at FROM mcp_call_logs ORDER BY id DESC LIMIT ? OFFSET ?",
		pageSize, (page-1)*pageSize,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	logs := make([]MCPCallLog, 0, pageSize)
	for rows.Next() {
		var item MCPCallLog
		if err := rows.Scan(&item.ID, &item.Method, &item.ToolName, &item.Result, &item.DurationMS, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		logs = append(logs, item)
	}
	return logs, total, rows.Err()
}

func ClearMCPCallLogs() (int64, error) {
	if database.DB == nil {
		return 0, ErrDBUnavailable
	}
	res, err := database.DB.Exec("DELETE FROM mcp_call_logs")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

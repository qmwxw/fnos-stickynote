package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
	"stickynote/personalpolicy"
)

func mcpStatusValue() string {
	if !personalModeEnabled() {
		return "standard_mode"
	}
	if !mcpEnabled() {
		return "disabled"
	}
	return "running"
}

func buildMCPStatus(c *gin.Context) gin.H {
	personal := personalModeEnabled()
	enabled := mcpEnabled()
	readOnly := mcpReadOnlyMode()
	tools := mcpTools()
	effectiveTools := len(tools)
	if readOnly {
		effectiveTools = mcpReadOnlyToolCount()
	}
	endpoints := mcpServerEndpoints(c)
	currentURL := ""
	for _, ep := range endpoints {
		if ep.Current {
			currentURL = ep.URL
			break
		}
	}
	settings := personalpolicy.CurrentSettings()
	modeLabel := "可信网络模式（默认）"
	if settings.Mode == personalpolicy.ModeAll {
		modeLabel = "全部来源放行模式"
	}
	configFileError := ""
	if settings.ConfigFileError != nil {
		configFileError = settings.ConfigFileError.Error()
	}
	policySummary := "仅允许可信局域网 / VPN / 飞牛网关等可信来源访问，默认拒绝公网来源"
	if settings.Mode == personalpolicy.ModeAll {
		policySummary = "全部来源放行（仍保留 Origin / CSRF / DNS Rebinding 与网关身份校验）"
	}
	warnings := []string{
		"个人版 MCP 无需 Token / API Key，任何能访问该地址的客户端都拥有与个人账号相同的笔记与附件读写权限；请仅在可信网络内使用，切勿将端口直接暴露到公网。",
	}
	if settings.Mode == personalpolicy.ModeAll {
		warnings = append(warnings, "当前为「全部来源放行模式」：跳过来源 IP 限制，任何能连接服务的人都可能读写全部笔记与附件（仍保留跨站/Origin/DNS Rebinding 与网关身份校验）。请确认网络环境可信，或改回可信网络模式。")
	}
	if !personal {
		warnings = append(warnings, "当前为标准登录模式（PERSONAL_MODE=0），MCP 服务不可用；如需使用请恢复个人模式。")
	}
	if readOnly {
		warnings = append(warnings, "当前已启用 MCP 只读模式：tools/list 仅暴露只读工具，后端会拒绝所有写入、删除、分享与历史恢复调用。")
	}

	return gin.H{
		"enabled":              enabled,
		"running":              personal && enabled,
		"status":               mcpStatusValue(),
		"personal_mode":        personal,
		"read_only":            readOnly,
		"server":               gin.H{"name": mcpServerName, "version": mcpServerVersion()},
		"protocol":             gin.H{"default": mcpDefaultProtocol, "supported": append([]string(nil), mcpSupportedProtocols...)},
		"transport":            gin.H{"name": mcpTransportName, "detail": mcpTransportDetail, "method": http.MethodPost, "endpoint_path": "/mcp"},
		"auth":                 gin.H{"mode": "none", "summary": mcpAuthSummary()},
		"tool_count":           len(tools),
		"read_only_tool_count": mcpReadOnlyToolCount(),
		"effective_tool_count": effectiveTools,
		"tools":                mcpAdminToolViews(),
		"categories":           mcpCategoryViews(),
		"current_url":          currentURL,
		"endpoints":            endpoints,
		"manual_endpoints":     mcpManualEndpoints(),
		"network_policy": gin.H{
			"mode":                    settings.Mode,
			"mode_label":              modeLabel,
			"all_sources":             settings.Mode == personalpolicy.ModeAll,
			"trusted_cidrs":           settings.TrustedCIDRStrings,
			"default_trusted_cidrs":   personalpolicy.DefaultTrustedCIDRStrings(),
			"allowed_origins":         settings.AllowedOrigins,
			"trusted_gateway_origins": settings.TrustedGatewayOrigins,
			"trusted_proxies":         settings.TrustedProxyStrings,
			"allow_loopback":          settings.AllowLoopback,
			"config_file":             settings.ConfigFile,
			"config_file_loaded":      settings.ConfigFileLoaded,
			"config_file_error":       configFileError,
			"summary":                 policySummary,
		},
		"warnings": warnings,
	}
}

// GetMCPStatus returns the live MCP status, registry-derived tool list, and
// auto-detected connection endpoints.
func GetMCPStatus(c *gin.Context) {
	c.JSON(http.StatusOK, buildMCPStatus(c))
}

type updateMCPConfigRequest struct {
	Enabled         *bool     `json:"enabled"`
	ReadOnly        *bool     `json:"read_only"`
	ManualEndpoints *[]string `json:"manual_endpoints"`
}

// UpdateMCPConfig persists enable/read-only switches and optional manual endpoint URLs.
func UpdateMCPConfig(c *gin.Context) {
	var req updateMCPConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if req.Enabled == nil && req.ReadOnly == nil && req.ManualEndpoints == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有需要更新的 MCP 配置"})
		return
	}
	if req.ManualEndpoints != nil {
		normalized, err := normalizeManualMCPEndpoints(*req.ManualEndpoints)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "手动地址无效：" + err.Error()})
			return
		}
		req.ManualEndpoints = &normalized
	}
	if err := saveMCPConfig(req.Enabled, req.ReadOnly, req.ManualEndpoints); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新 MCP 配置失败"})
		return
	}
	detail := ""
	if req.Enabled != nil {
		detail += fmt.Sprintf("enabled=%v ", *req.Enabled)
	}
	if req.ReadOnly != nil {
		detail += fmt.Sprintf("read_only=%v ", *req.ReadOnly)
	}
	if req.ManualEndpoints != nil {
		detail += fmt.Sprintf("manual_endpoints=%d", len(*req.ManualEndpoints))
	}
	username := c.GetString("username")
	ip := c.ClientIP()
	logger.AuditEvent("mcp_config_update", username, ip, "success", detail)
	model.LogAdminAction(c.GetInt64("userID"), username, "修改 MCP 配置", "mcp", detail, ip)
	c.JSON(http.StatusOK, gin.H{
		"message": "MCP 配置已更新",
		"status":  buildMCPStatus(c),
	})
}

// TestMCPConnection executes real read-only MCP initialize and tools/list
// requests against the selected discovered endpoint (or the current in-process handler).
func TestMCPConnection(c *gin.Context) {
	var req struct {
		Target string `json:"target"`
		URL    string `json:"url"`
	}
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
	}
	target := req.Target
	if target == "" {
		target = req.URL
	}
	if target == "" {
		target = c.Query("target")
	}
	result, status, errMsg := runMCPProbe(c, target)
	if errMsg != "" {
		c.JSON(status, gin.H{"error": errMsg})
		return
	}
	username := c.GetString("username")
	ip := c.ClientIP()
	logger.AuditEvent("mcp_connection_test", username, ip, "success", fmt.Sprintf("mode=%s ok=%v tools=%d", result.Mode, result.OK, result.ToolCount))
	model.LogAdminAction(c.GetInt64("userID"), username, "测试 MCP 连接", "mcp", fmt.Sprintf("mode=%s ok=%v", result.Mode, result.OK), ip)
	c.JSON(http.StatusOK, result)
}

// GetMCPCallLogs returns paginated redacted MCP call metadata.
func GetMCPCallLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	logs, total, err := model.ListMCPCallLogs(page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询 MCP 调用记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"logs":            logs,
		"total":           total,
		"page":            page,
		"page_size":       pageSize,
		"retention_limit": mcpToolLogRetentionLimit,
	})
}

// ClearMCPCallLogs clears the redacted MCP call history.
func ClearMCPCallLogs(c *gin.Context) {
	deleted, err := model.ClearMCPCallLogs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清除 MCP 调用记录失败"})
		return
	}
	username := c.GetString("username")
	ip := c.ClientIP()
	logger.AuditEvent("mcp_call_logs_clear", username, ip, "success", fmt.Sprintf("deleted=%d", deleted))
	model.LogAdminAction(c.GetInt64("userID"), username, "清除 MCP 调用记录", "mcp_call_logs", fmt.Sprintf("清除 %d 条记录", deleted), ip)
	c.JSON(http.StatusOK, gin.H{
		"message": "MCP 调用记录已清除",
		"deleted": deleted,
	})
}

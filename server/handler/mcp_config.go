package handler

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"stickynote/model"
)

const (
	mcpEnabledConfigKey         = "mcp_enabled"
	mcpReadOnlyConfigKey        = "mcp_read_only"
	mcpManualEndpointsConfigKey = "mcp_manual_endpoints"
	maxMCPManualEndpoints       = 10
	maxMCPEndpointURLLength     = 512
)

func mcpEnabled() bool {
	raw, err := model.GetConfig(mcpEnabledConfigKey)
	if err != nil {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "false", "0", "off":
		return false
	default:
		return true
	}
}

func mcpReadOnlyMode() bool {
	raw, err := model.GetConfig(mcpReadOnlyConfigKey)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(raw), "true")
}

func normalizeMCPEndpointURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("地址不能为空")
	}
	if len([]rune(v)) > maxMCPEndpointURLLength {
		return "", fmt.Errorf("地址长度不能超过 %d 个字符", maxMCPEndpointURLLength)
	}
	u, err := url.Parse(v)
	if err != nil {
		return "", fmt.Errorf("地址格式无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("仅支持 http:// 或 https:// 地址")
	}
	if u.User != nil {
		return "", fmt.Errorf("地址不能包含用户信息")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("地址必须包含主机名")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("MCP 地址不能包含查询参数或片段")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/mcp") {
		return "", fmt.Errorf("MCP 地址路径必须以 /mcp 结尾")
	}
	if idx := strings.LastIndex(u.Path, "/"); idx < 0 || strings.Contains(u.Path[:idx], "//") {
		return "", fmt.Errorf("MCP 地址路径无效")
	}
	u.RawPath = ""
	return u.String(), nil
}

func normalizeManualMCPEndpoints(values []string) ([]string, error) {
	if len(values) > maxMCPManualEndpoints {
		return nil, fmt.Errorf("手动地址最多配置 %d 个", maxMCPManualEndpoints)
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		normalized, err := normalizeMCPEndpointURL(trimmed)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", trimmed, err)
		}
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		out = append(out, normalized)
	}
	return out, nil
}

func mcpManualEndpoints() []string {
	raw, err := model.GetConfig(mcpManualEndpointsConfigKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var values []string
	if json.Unmarshal([]byte(raw), &values) != nil {
		return []string{}
	}
	normalized, err := normalizeManualMCPEndpoints(values)
	if err != nil {
		return []string{}
	}
	return normalized
}

func saveMCPConfig(enabled, readOnly *bool, manualEndpoints *[]string) error {
	var endpointJSON string
	if manualEndpoints != nil {
		normalized, err := normalizeManualMCPEndpoints(*manualEndpoints)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(normalized)
		if err != nil {
			return err
		}
		endpointJSON = string(raw)
	}
	if enabled != nil {
		value := "false"
		if *enabled {
			value = "true"
		}
		if err := model.SetConfig(mcpEnabledConfigKey, value); err != nil {
			return err
		}
	}
	if readOnly != nil {
		value := "false"
		if *readOnly {
			value = "true"
		}
		if err := model.SetConfig(mcpReadOnlyConfigKey, value); err != nil {
			return err
		}
	}
	if manualEndpoints != nil {
		if err := model.SetConfig(mcpManualEndpointsConfigKey, endpointJSON); err != nil {
			return err
		}
	}
	return nil
}

func mcpAuthSummary() string {
	if !personalModeEnabled() {
		return "标准登录模式未启用 MCP（仅个人模式免 Token/API Key 可用）"
	}
	return "个人模式免登录、免 Token / API Key"
}

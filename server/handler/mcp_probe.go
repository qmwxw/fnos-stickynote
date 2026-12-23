package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"stickynote/appbase"
	"stickynote/personalpolicy"
)

const (
	mcpEndpointKindCurrent      = "current"
	mcpEndpointKindLAN          = "lan"
	mcpEndpointKindVPN          = "vpn"
	mcpEndpointKindFnosGateway  = "fnos_gateway"
	mcpEndpointKindCustomDomain = "custom_domain"
	mcpEndpointKindManual       = "manual"
	mcpProbeMaxBodyBytes        = 2 << 20
)

var cgnatNet = func() *net.IPNet {
	_, n, err := net.ParseCIDR("100.64.0.0/10")
	if err != nil {
		panic(err)
	}
	return n
}()

var (
	mcpServerPortMu sync.RWMutex
	mcpServerPort   int
)

// SetServerPort records the effective TCP port used for discovered MCP URLs.
func SetServerPort(port int) {
	mcpServerPortMu.Lock()
	if port > 0 {
		mcpServerPort = port
	}
	mcpServerPortMu.Unlock()
}

func effectiveServerPort() int {
	mcpServerPortMu.RLock()
	port := mcpServerPort
	mcpServerPortMu.RUnlock()
	if port > 0 {
		return port
	}
	if env := strings.TrimSpace(os.Getenv("PORT")); env != "" {
		if n, err := strconv.Atoi(env); err == nil && n > 0 && n <= 65535 {
			return n
		}
	}
	return 13390
}

type mcpInterfaceInfo struct {
	Name  string
	Flags net.Flags
	Addrs []net.Addr
}

var mcpListInterfaces = func() ([]mcpInterfaceInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]mcpInterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		out = append(out, mcpInterfaceInfo{Name: iface.Name, Flags: iface.Flags, Addrs: addrs})
	}
	return out, nil
}

type mcpEndpoint struct {
	URL     string `json:"url"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Source  string `json:"source"`
	Current bool   `json:"current"`
	Detail  string `json:"detail,omitempty"`
}

func mcpEndpointLabel(kind string) string {
	switch kind {
	case mcpEndpointKindLAN:
		return "局域网地址"
	case mcpEndpointKindVPN:
		return "VPN / 异地组网地址"
	case mcpEndpointKindFnosGateway:
		return "飞牛网关 / FN Connect 地址"
	case mcpEndpointKindCustomDomain:
		return "自定义域名地址"
	case mcpEndpointKindManual:
		return "手动补充地址"
	default:
		return "当前访问地址"
	}
}

func isVPNInterfaceName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, token := range []string{"tailscale", "wireguard", "wg", "tun", "tap", "utun", "ppp", "vpn", "zerotier", "zt", "nebula", "headscale"} {
		if strings.Contains(name, token) {
			return true
		}
	}
	return false
}

func isVirtualBridgeName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "lo" || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") ||
		strings.HasPrefix(name, "virbr") || strings.HasPrefix(name, "cni") ||
		strings.HasPrefix(name, "flannel") || strings.HasPrefix(name, "calico") ||
		strings.HasPrefix(name, "podman") || strings.HasPrefix(name, "br-") {
		return true
	}
	return false
}

func isPrivateV4(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && (v4[0] == 10 || (v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31) || (v4[0] == 192 && v4[1] == 168))
}

func classifyInterfaceIP(ifaceName string, ip net.IP) string {
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return ""
	}
	if ip.To4() != nil && cgnatNet.Contains(ip) {
		return mcpEndpointKindVPN
	}
	if isVPNInterfaceName(ifaceName) {
		return mcpEndpointKindVPN
	}
	if isPrivateV4(ip) {
		return mcpEndpointKindLAN
	}
	if v4 := ip.To4(); v4 == nil && ip.IsPrivate() {
		return mcpEndpointKindLAN
	}
	return ""
}

func discoveredMCPEndpoints(port int) []mcpEndpoint {
	ifaces, err := mcpListInterfaces()
	if err != nil {
		return []mcpEndpoint{}
	}
	seen := map[string]bool{}
	var combined []mcpEndpoint
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || isVirtualBridgeName(iface.Name) {
			continue
		}
		for _, addr := range iface.Addrs {
			var ip net.IP
			switch a := addr.(type) {
			case *net.IPNet:
				ip = a.IP
			case *net.IPAddr:
				ip = a.IP
			default:
				host := addr.String()
				if h, _, err := net.SplitHostPort(host); err == nil {
					host = h
				}
				host = strings.Trim(host, "[]")
				if i := strings.IndexByte(host, '%'); i >= 0 {
					host = host[:i]
				}
				if i := strings.IndexByte(host, '/'); i >= 0 {
					host = host[:i]
				}
				ip = net.ParseIP(host)
			}
			kind := classifyInterfaceIP(iface.Name, ip)
			if kind == "" {
				continue
			}
			urlStr := "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(port)) + "/mcp"
			if seen[urlStr] {
				continue
			}
			seen[urlStr] = true
			combined = append(combined, mcpEndpoint{
				URL:    urlStr,
				Kind:   kind,
				Label:  mcpEndpointLabel(kind),
				Source: "interface",
				Detail: iface.Name + " · " + ip.String(),
			})
		}
	}
	sort.SliceStable(combined, func(i, j int) bool {
		if combined[i].Kind != combined[j].Kind {
			return combined[i].Kind == mcpEndpointKindLAN
		}
		return combined[i].URL < combined[j].URL
	})
	return combined
}

func currentMCPRequestURL(c *gin.Context) (string, string, string) {
	settings := personalpolicy.CurrentSettings()
	scheme, host := personalpolicy.EffectiveTarget(c.Request, settings)
	gateway := personalpolicy.IsGatewayRequest(c.Request)
	if gateway {
		// The unix-socket gateway may present Host=localhost while the browser-facing
		// origin is the fnOS gateway domain in Origin.
		if h, _, _ := splitHostForMCP(host); h == "localhost" || h == "127.0.0.1" || h == "::1" {
			if origin := strings.TrimSpace(c.Request.Header.Get("Origin")); origin != "" && origin != "null" {
				if u, err := url.Parse(origin); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
					scheme, host = u.Scheme, u.Host
				}
			}
		}
	}
	if host == "" {
		host = strings.TrimSpace(c.Request.Host)
	}
	if host == "" {
		host = "localhost"
	}
	prefix := appbase.FromContext(c.Request.Context())
	if prefix == "" && c.Request.URL != nil {
		prefix = appbase.Prefix(c.Request.URL.Path, c.Request.Header)
	}
	prefix = strings.TrimRight(prefix, "/")
	hostName, _, _ := splitHostForMCP(host)
	kind := mcpEndpointKindCurrent
	detail := "来自当前请求"
	switch {
	case gateway || strings.HasSuffix(hostName, ".fnos.net") || hostName == "fnos.net":
		kind = mcpEndpointKindFnosGateway
		detail = "经飞牛网关 / FN Connect 访问"
	case hostName == "localhost" || strings.HasSuffix(hostName, ".local"):
		kind = mcpEndpointKindCurrent
		detail = "本机 / 本地网络访问"
	default:
		if ip := net.ParseIP(hostName); ip != nil {
			switch classifyInterfaceIP("", ip) {
			case mcpEndpointKindVPN:
				kind = mcpEndpointKindVPN
				detail = "当前通过 VPN / 异地组网地址访问"
			case mcpEndpointKindLAN:
				kind = mcpEndpointKindLAN
				detail = "当前通过局域网地址访问"
			default:
				detail = "当前通过直连 IP 访问（请确认未暴露公网）"
			}
		} else {
			kind = mcpEndpointKindCustomDomain
			detail = "当前通过自定义域名访问"
		}
	}
	return scheme + "://" + host + prefix + "/mcp", kind, detail
}

func splitHostForMCP(raw string) (string, string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	if h, p, err := net.SplitHostPort(raw); err == nil {
		return strings.ToLower(strings.Trim(h, "[]")), p, true
	}
	return strings.ToLower(strings.Trim(raw, "[]")), "", false
}

func mcpServerEndpoints(c *gin.Context) []mcpEndpoint {
	currentURL, currentKind, currentDetail := currentMCPRequestURL(c)
	endpoints := []mcpEndpoint{{
		URL:     currentURL,
		Kind:    currentKind,
		Label:   mcpEndpointLabel(currentKind),
		Source:  "request",
		Current: true,
		Detail:  currentDetail,
	}}
	seen := map[string]bool{currentURL: true}
	port := effectiveServerPort()
	for _, item := range discoveredMCPEndpoints(port) {
		if seen[item.URL] {
			continue
		}
		seen[item.URL] = true
		endpoints = append(endpoints, item)
	}
	for _, raw := range mcpManualEndpoints() {
		if seen[raw] {
			continue
		}
		seen[raw] = true
		endpoints = append(endpoints, mcpEndpoint{
			URL:    raw,
			Kind:   mcpEndpointKindManual,
			Label:  mcpEndpointLabel(mcpEndpointKindManual),
			Source: "manual",
			Detail: "手动配置（自动识别不到时补充）",
		})
	}
	return endpoints
}

type mcpProbeStep struct {
	Name       string `json:"name"`
	Label      string `json:"label"`
	OK         bool   `json:"ok"`
	DurationMS int64  `json:"duration_ms"`
	Details    string `json:"details,omitempty"`
	Error      string `json:"error,omitempty"`
}

type mcpProbeResult struct {
	OK                bool           `json:"ok"`
	Target            string         `json:"target"`
	Mode              string         `json:"mode"`
	Steps             []mcpProbeStep `json:"steps"`
	ProtocolVersion   string         `json:"protocol_version,omitempty"`
	ServerInfo        gin.H          `json:"server_info,omitempty"`
	ToolCount         int            `json:"tool_count"`
	RegistryToolCount int            `json:"registry_tool_count"`
	ReadOnlyRequests  []string       `json:"read_only_requests"`
	CheckedAt         string         `json:"checked_at"`
}

func mcpProbeHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func mcpProbeRequestPayload(method string, id int, params any) []byte {
	payload := gin.H{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	data, _ := json.Marshal(payload)
	return data
}

func probeMCPInProcess(c *gin.Context, body []byte) (int, []byte, error) {
	recorder := httptest.NewRecorder()
	inner, _ := gin.CreateTestContext(recorder)
	cloned := c.Request.Clone(c.Request.Context())
	cloned.Method = http.MethodPost
	cloned.URL = &url.URL{Path: "/mcp"}
	cloned.Header = make(http.Header)
	cloned.Header.Set("Content-Type", "application/json")
	cloned.Header.Set("Accept", "application/json")
	cloned.Body = io.NopCloser(bytes.NewReader(body))
	cloned.ContentLength = int64(len(body))
	inner.Request = cloned
	MCP(inner)
	status := recorder.Code
	if status == 200 && recorder.Body.Len() == 0 {
		status = http.StatusInternalServerError
	}
	return status, recorder.Body.Bytes(), nil
}

func probeMCPOverHTTP(client *http.Client, target string, body []byte) (int, []byte, error) {
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "stickynote-personal-admin-probe/"+mcpServerVersion())
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, mcpProbeMaxBodyBytes+1))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if len(data) > mcpProbeMaxBodyBytes {
		return resp.StatusCode, nil, fmt.Errorf("响应体超过 %d 字节上限", mcpProbeMaxBodyBytes)
	}
	return resp.StatusCode, data, nil
}

type mcpRPCEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeMCPProbeEnvelope(status int, data []byte, expectedID int) (*mcpRPCEnvelope, error) {
	if status != http.StatusOK {
		return nil, fmt.Errorf("HTTP 状态码为 %d（期望 200）", status)
	}
	var env mcpRPCEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("响应不是合法 JSON-RPC：%v", err)
	}
	if env.JSONRPC != "2.0" {
		return nil, fmt.Errorf("jsonrpc 字段不是 2.0")
	}
	if strings.TrimSpace(string(env.ID)) != strconv.Itoa(expectedID) {
		return nil, fmt.Errorf("JSON-RPC 响应 id 不匹配（期望 %d，实际 %s）", expectedID, strings.TrimSpace(string(env.ID)))
	}
	if env.Error != nil {
		return nil, fmt.Errorf("JSON-RPC 返回错误 %d: %s", env.Error.Code, env.Error.Message)
	}
	if len(env.Result) == 0 || string(env.Result) == "null" {
		return nil, fmt.Errorf("JSON-RPC 响应缺少 result")
	}
	return &env, nil
}

func validateMCPInitializeResult(env *mcpRPCEnvelope) (string, gin.H, error) {
	var result struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Capabilities    map[string]json.RawMessage `json:"capabilities"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(env.Result, &result); err != nil {
		return "", nil, fmt.Errorf("initialize result 解析失败: %v", err)
	}
	if result.ProtocolVersion == "" || !mcpProtocolSupported(result.ProtocolVersion) {
		return "", nil, fmt.Errorf("服务端协议版本不受支持: %q", result.ProtocolVersion)
	}
	if _, ok := result.Capabilities["tools"]; !ok {
		return "", nil, fmt.Errorf("initialize 结果缺少 capabilities.tools")
	}
	if result.ServerInfo.Name != mcpServerName {
		return "", nil, fmt.Errorf("serverInfo.name 不匹配（期望 %s，实际 %q）", mcpServerName, result.ServerInfo.Name)
	}
	if strings.TrimSpace(result.ServerInfo.Version) == "" {
		return "", nil, fmt.Errorf("serverInfo.version 为空")
	}
	if result.ServerInfo.Version != mcpServerVersion() {
		return "", nil, fmt.Errorf("服务端版本与当前应用不一致（远程 %s，本地 %s）", result.ServerInfo.Version, mcpServerVersion())
	}
	info := gin.H{"name": result.ServerInfo.Name, "version": result.ServerInfo.Version}
	return result.ProtocolVersion, info, nil
}

func validateMCPToolsListResult(env *mcpRPCEnvelope) (int, error) {
	var result struct {
		Tools []struct {
			Name        string                     `json:"name"`
			Description string                     `json:"description"`
			InputSchema map[string]json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(env.Result, &result); err != nil {
		return 0, fmt.Errorf("tools/list result 解析失败: %v", err)
	}
	if len(result.Tools) == 0 {
		return 0, fmt.Errorf("tools/list 返回空工具列表")
	}
	seen := map[string]bool{}
	for _, tool := range result.Tools {
		if strings.TrimSpace(tool.Name) == "" {
			return 0, fmt.Errorf("tools/list 返回了空工具名")
		}
		if seen[tool.Name] {
			return 0, fmt.Errorf("tools/list 返回重复工具: %s", tool.Name)
		}
		seen[tool.Name] = true
		if strings.TrimSpace(tool.Description) == "" {
			return 0, fmt.Errorf("工具 %s 缺少 description", tool.Name)
		}
		var schemaType string
		if raw, ok := tool.InputSchema["type"]; !ok || json.Unmarshal(raw, &schemaType) != nil || schemaType != "object" {
			return 0, fmt.Errorf("工具 %s 的 inputSchema.type 不是 object", tool.Name)
		}
	}
	return len(result.Tools), nil
}

func runMCPProbe(c *gin.Context, target string) (mcpProbeResult, int, string) {
	normalizedTarget := ""
	isCurrentTarget := strings.TrimSpace(target) == ""
	endpoints := mcpServerEndpoints(c)
	currentURL := ""
	for _, ep := range endpoints {
		if ep.Current {
			currentURL = ep.URL
			break
		}
	}
	if isCurrentTarget {
		normalizedTarget = currentURL
	} else {
		var err error
		normalizedTarget, err = normalizeMCPEndpointURL(target)
		if err != nil {
			return mcpProbeResult{}, http.StatusBadRequest, "测试地址无效：" + err.Error()
		}
		allowed := false
		for _, ep := range endpoints {
			if ep.URL == normalizedTarget {
				allowed = true
				if ep.Current {
					isCurrentTarget = true
				}
				break
			}
		}
		if !allowed {
			return mcpProbeResult{}, http.StatusBadRequest, "仅允许测试系统已识别的 MCP 连接地址；自定义域名请先添加到允许域名或手动地址"
		}
	}

	result := mcpProbeResult{
		Target:            normalizedTarget,
		Mode:              "http",
		Steps:             []mcpProbeStep{},
		RegistryToolCount: len(mcpTools()),
		ReadOnlyRequests:  []string{"initialize", "tools/list"},
		CheckedAt:         time.Now().Format(time.RFC3339),
	}
	run := func(body []byte) (int, []byte, error) {
		if isCurrentTarget {
			return probeMCPInProcess(c, body)
		}
		return probeMCPOverHTTP(mcpProbeHTTPClient(), normalizedTarget, body)
	}
	if isCurrentTarget {
		result.Mode = "in_process"
	}

	initParams := gin.H{
		"protocolVersion": mcpDefaultProtocol,
		"capabilities":    gin.H{},
		"clientInfo":      gin.H{"name": "stickynote-admin-probe", "version": mcpServerVersion()},
	}
	initBody := mcpProbeRequestPayload("initialize", 1, initParams)
	start := time.Now()
	status, data, err := run(initBody)
	step := mcpProbeStep{Name: "initialize", Label: "initialize（协议握手）", DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		step.Error = err.Error()
	} else if env, derr := decodeMCPProbeEnvelope(status, data, 1); derr != nil {
		step.Error = derr.Error()
	} else if proto, serverInfo, verr := validateMCPInitializeResult(env); verr != nil {
		step.Error = verr.Error()
	} else {
		step.OK = true
		step.Details = "protocolVersion=" + proto + " · server=" + fmt.Sprint(serverInfo["name"]) + " " + fmt.Sprint(serverInfo["version"])
		result.ProtocolVersion = proto
		result.ServerInfo = serverInfo
	}
	result.Steps = append(result.Steps, step)
	if !step.OK {
		return result, http.StatusOK, ""
	}

	listBody := mcpProbeRequestPayload("tools/list", 2, nil)
	start = time.Now()
	status, data, err = run(listBody)
	listStep := mcpProbeStep{Name: "tools/list", Label: "tools/list（工具列表）", DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		listStep.Error = err.Error()
	} else if env, derr := decodeMCPProbeEnvelope(status, data, 2); derr != nil {
		listStep.Error = derr.Error()
	} else if count, verr := validateMCPToolsListResult(env); verr != nil {
		listStep.Error = verr.Error()
	} else {
		listStep.OK = true
		result.ToolCount = count
		listStep.Details = fmt.Sprintf("实际返回 %d 个工具（本地注册表 %d 个）", count, result.RegistryToolCount)
	}
	result.Steps = append(result.Steps, listStep)
	result.OK = listStep.OK
	return result, http.StatusOK, ""
}

package handler

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/model"
	"stickynote/personalpolicy"
)

type fakeMCPAddr struct{ ip string }

func (f fakeMCPAddr) Network() string { return "ip+net" }
func (f fakeMCPAddr) String() string  { return f.ip }

func probeContext(host string, gateway bool, origin string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/mcp/test", nil)
	req.RemoteAddr = "192.168.1.20:4567"
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if gateway {
		req = personalpolicy.WithGatewayRequest(req)
	}
	c.Request = req
	c.Set("userID", int64(1))
	c.Set("username", "admin")
	c.Set("role", "admin")
	return c, w
}

func TestMCPEndpointDiscoveryAndClassification(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)
	_ = saveMCPConfig(nil, nil, &[]string{"https://manual.example.com/app/stickynote-personal/mcp"})

	mcpServerPortMu.Lock()
	oldPort := mcpServerPort
	mcpServerPort = 13390
	mcpServerPortMu.Unlock()
	t.Cleanup(func() {
		mcpServerPortMu.Lock()
		mcpServerPort = oldPort
		mcpServerPortMu.Unlock()
	})

	oldList := mcpListInterfaces
	t.Cleanup(func() { mcpListInterfaces = oldList })
	mcpListInterfaces = func() ([]mcpInterfaceInfo, error) {
		lan := &net.IPNet{IP: net.ParseIP("192.168.1.50"), Mask: net.CIDRMask(24, 32)}
		lan2 := &net.IPNet{IP: net.ParseIP("10.0.0.8"), Mask: net.CIDRMask(8, 32)}
		vpn := &net.IPNet{IP: net.ParseIP("100.101.102.103"), Mask: net.CIDRMask(32, 32)}
		pub := &net.IPNet{IP: net.ParseIP("203.0.113.9"), Mask: net.CIDRMask(24, 32)}
		loop := &net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)}
		docker := &net.IPNet{IP: net.ParseIP("172.17.0.1"), Mask: net.CIDRMask(16, 32)}
		v6ula := &net.IPNet{IP: net.ParseIP("fd12:3456::1"), Mask: net.CIDRMask(64, 128)}
		return []mcpInterfaceInfo{
			{Name: "lo", Flags: net.FlagUp | net.FlagLoopback, Addrs: []net.Addr{loop}},
			{Name: "eth0", Flags: net.FlagUp, Addrs: []net.Addr{lan, &net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}}},
			{Name: "eth1", Flags: net.FlagUp, Addrs: []net.Addr{lan2}},
			{Name: "tailscale0", Flags: net.FlagUp, Addrs: []net.Addr{vpn}},
			{Name: "wg0", Flags: net.FlagUp, Addrs: []net.Addr{fakeMCPAddr{ip: "198.51.100.5/24"}}},
			{Name: "eth2", Flags: net.FlagUp, Addrs: []net.Addr{pub}},
			{Name: "docker0", Flags: net.FlagUp, Addrs: []net.Addr{docker}},
			{Name: "eth3", Flags: 0, Addrs: []net.Addr{fakeMCPAddr{ip: "192.168.50.5/24"}}},
			{Name: "eth4", Flags: net.FlagUp, Addrs: []net.Addr{v6ula}},
		}, nil
	}

	c, _ := probeContext("192.168.1.50:13390", false, "")
	endpoints := mcpServerEndpoints(c)
	byURL := map[string]mcpEndpoint{}
	for _, ep := range endpoints {
		if _, dup := byURL[ep.URL]; dup {
			t.Fatalf("duplicate endpoint URL: %s", ep.URL)
		}
		byURL[ep.URL] = ep
	}
	expect := map[string]string{
		"http://192.168.1.50:13390/mcp":                          mcpEndpointKindLAN,
		"http://10.0.0.8:13390/mcp":                              mcpEndpointKindLAN,
		"http://100.101.102.103:13390/mcp":                       mcpEndpointKindVPN,
		"http://[fd12:3456::1]:13390/mcp":                        mcpEndpointKindLAN,
		"https://manual.example.com/app/stickynote-personal/mcp": mcpEndpointKindManual,
	}
	for url, kind := range expect {
		ep, ok := byURL[url]
		if !ok {
			t.Fatalf("expected endpoint %s in %+v", url, endpoints)
		}
		if ep.Kind != kind || ep.Label == "" {
			t.Fatalf("endpoint %s kind=%s label=%s, want kind=%s", url, ep.Kind, ep.Label, kind)
		}
	}
	for url := range byURL {
		if strings.Contains(url, "203.0.113.9") || strings.Contains(url, "172.17.0.1") ||
			strings.Contains(url, "127.0.0.1") || strings.Contains(url, "fe80") ||
			strings.Contains(url, "192.168.50.5") {
			t.Fatalf("public/loopback/docker/down address must not be advertised: %s", url)
		}
	}
	current := byURL["http://192.168.1.50:13390/mcp"]
	if !current.Current || current.Source != "request" {
		t.Fatalf("current endpoint not marked: %+v", current)
	}

	// Gateway request with Host localhost and Origin fnOS domain + prefix -> fnos gateway URL.
	gw, _ := probeContext("localhost", true, "https://author.fnos.net")
	gw.Request.URL.Path = "/app/stickynote-personal/api/mcp/test"
	gw.Request = gw.Request.WithContext(gw.Request.Context())
	// appbase middleware normally injects prefix into context; test via header fallback path anchor.
	gw.Request.Header.Set("X-Forwarded-Prefix", "/app/stickynote-personal")
	gwEndpoints := mcpServerEndpoints(gw)
	if !gwEndpoints[0].Current || gwEndpoints[0].Kind != mcpEndpointKindFnosGateway ||
		gwEndpoints[0].URL != "https://author.fnos.net/app/stickynote-personal/mcp" {
		t.Fatalf("gateway endpoint mismatch: %+v", gwEndpoints[0])
	}

	custom, _ := probeContext("notes.example.com", false, "")
	customEndpoints := mcpServerEndpoints(custom)
	if customEndpoints[0].Kind != mcpEndpointKindCustomDomain || customEndpoints[0].URL != "http://notes.example.com/mcp" {
		t.Fatalf("custom domain endpoint mismatch: %+v", customEndpoints[0])
	}

	vpnCurrent, _ := probeContext("100.101.102.103:13390", false, "")
	if ep := mcpServerEndpoints(vpnCurrent)[0]; ep.Kind != mcpEndpointKindVPN || !ep.Current {
		t.Fatalf("current VPN endpoint mismatch: %+v", ep)
	}

	// Manual duplicate of discovered endpoint is deduped.
	_ = saveMCPConfig(nil, nil, &[]string{"http://192.168.1.50:13390/mcp", "https://manual.example.com/mcp"})
	dedup := mcpServerEndpoints(c)
	count := 0
	for _, ep := range dedup {
		if ep.URL == "http://192.168.1.50:13390/mcp" {
			count++
			if ep.Kind != mcpEndpointKindLAN {
				t.Fatalf("auto endpoint should win over manual duplicate: %+v", ep)
			}
		}
	}
	if count != 1 {
		t.Fatalf("duplicate endpoint not deduped: %+v", dedup)
	}
}

func TestMCPProbeRealJSONRPCValidation(t *testing.T) {
	_, _ = setupPersonalHandlerDB(t)
	_ = model.SetConfig("mcp_enabled", "true")
	_ = model.SetConfig("mcp_read_only", "false")
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "1")

	c, _ := probeContext("notes.local:13390", false, "")
	result, status, errMsg := runMCPProbe(c, "")
	if status != http.StatusOK || errMsg != "" {
		t.Fatalf("in-process probe failed: status=%d err=%s", status, errMsg)
	}
	if !result.OK || result.Mode != "in_process" || result.ToolCount != 38 ||
		result.RegistryToolCount != 38 || result.ProtocolVersion != mcpDefaultProtocol {
		t.Fatalf("in-process probe result mismatch: %+v", result)
	}
	if len(result.Steps) != 2 || !result.Steps[0].OK || !result.Steps[1].OK {
		t.Fatalf("probe steps mismatch: %+v", result.Steps)
	}
	if result.ServerInfo["name"] != mcpServerName || result.ServerInfo["version"] != mcpServerVersion() {
		t.Fatalf("probe serverInfo mismatch: %+v", result.ServerInfo)
	}
	if len(result.ReadOnlyRequests) != 2 || result.ReadOnlyRequests[0] != "initialize" || result.ReadOnlyRequests[1] != "tools/list" {
		t.Fatalf("probe should only issue initialize/tools/list: %+v", result.ReadOnlyRequests)
	}

	// Real HTTP probe against a live MCP endpoint on loopback.
	r := gin.New()
	r.POST("/mcp", MCP)
	live := httptest.NewServer(r)
	defer live.Close()
	manualLive := live.URL + "/mcp"
	if err := saveMCPConfig(nil, nil, &[]string{manualLive}); err != nil {
		t.Fatal(err)
	}
	result, status, errMsg = runMCPProbe(c, manualLive)
	if status != http.StatusOK || errMsg != "" {
		t.Fatalf("http probe rejected: status=%d err=%s", status, errMsg)
	}
	if !result.OK || result.Mode != "http" || result.ToolCount != 38 {
		t.Fatalf("http probe result mismatch: %+v", result)
	}

	// HTTP 200 with non-JSON-RPC content must NOT pass.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>ok</html>"))
	}))
	defer fake.Close()
	manualFake := fake.URL + "/mcp"
	if err := saveMCPConfig(nil, nil, &[]string{manualFake}); err != nil {
		t.Fatal(err)
	}
	result, status, errMsg = runMCPProbe(c, manualFake)
	if status != http.StatusOK || errMsg != "" {
		t.Fatalf("fake probe call failed: status=%d err=%s", status, errMsg)
	}
	if result.OK || len(result.Steps) != 1 || result.Steps[0].OK || result.Steps[0].Error == "" {
		t.Fatalf("HTTP 200 HTML must fail real JSON-RPC validation: %+v", result)
	}

	// Non-allowlisted target is rejected (SSRF guard).
	_, status, errMsg = runMCPProbe(c, "https://evil.example.com/mcp")
	if status != http.StatusBadRequest || errMsg == "" {
		t.Fatalf("unlisted probe target must be rejected: status=%d err=%s", status, errMsg)
	}

	// HTTP 200 JSON-RPC error envelope must fail.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"bad"}}`))
	}))
	defer errSrv.Close()
	manualErr := errSrv.URL + "/mcp"
	if err := saveMCPConfig(nil, nil, &[]string{manualErr}); err != nil {
		t.Fatal(err)
	}
	result, _, _ = runMCPProbe(c, manualErr)
	if result.OK || result.Steps[0].OK || !strings.Contains(result.Steps[0].Error, "-32600") {
		t.Fatalf("JSON-RPC error envelope should fail: %+v", result)
	}
}

func TestMCPProbeEnvelopeValidationDetails(t *testing.T) {
	env, err := decodeMCPProbeEnvelope(200, []byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"stickynote-personal","version":"`+mcpServerVersion()+`"}}}`), 1)
	if err != nil {
		t.Fatalf("valid initialize envelope rejected: %v", err)
	}
	if _, _, err := validateMCPInitializeResult(env); err != nil {
		t.Fatalf("valid initialize result rejected: %v", err)
	}
	cases := []struct {
		name string
		body string
	}{
		{"http status", ""},
		{"wrong jsonrpc", `{"jsonrpc":"1.0","id":1,"result":{}}`},
		{"wrong id", `{"jsonrpc":"2.0","id":2,"result":{}}`},
		{"null id", `{"jsonrpc":"2.0","id":null,"result":{}}`},
		{"missing result", `{"jsonrpc":"2.0","id":1}`},
		{"rpc error", `{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"boom"}}`},
	}
	for _, tc := range cases {
		status := 200
		if tc.body == "" {
			status = 500
		}
		if _, err := decodeMCPProbeEnvelope(status, []byte(tc.body), 1); err == nil {
			t.Fatalf("%s should be rejected", tc.name)
		}
	}
	initCases := []struct {
		name   string
		result string
	}{
		{"unsupported protocol", `{"protocolVersion":"1999-01-01","capabilities":{"tools":{}},"serverInfo":{"name":"stickynote-personal","version":"` + mcpServerVersion() + `"}}`},
		{"missing tools capability", `{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"stickynote-personal","version":"` + mcpServerVersion() + `"}}`},
		{"wrong server name", `{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"other","version":"` + mcpServerVersion() + `"}}`},
		{"wrong version", `{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"stickynote-personal","version":"0.0.1-other"}}`},
		{"empty version", `{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"stickynote-personal","version":""}}`},
	}
	for _, tc := range initCases {
		env := mcpRPCEnvelope{Result: json.RawMessage(tc.result)}
		if _, _, err := validateMCPInitializeResult(&env); err == nil {
			t.Fatalf("%s should be rejected", tc.name)
		}
	}

	toolsCases := []struct {
		name   string
		result string
	}{
		{"empty tools", `{"tools":[]}`},
		{"duplicate names", `{"tools":[{"name":"a","description":"d","inputSchema":{"type":"object"}},{"name":"a","description":"d","inputSchema":{"type":"object"}}]}`},
		{"missing description", `{"tools":[{"name":"a","description":"","inputSchema":{"type":"object"}}]}`},
		{"bad schema type", `{"tools":[{"name":"a","description":"d","inputSchema":{"type":"array"}}]}`},
		{"empty name", `{"tools":[{"name":"","description":"d","inputSchema":{"type":"object"}}]}`},
	}
	for _, tc := range toolsCases {
		env := mcpRPCEnvelope{Result: json.RawMessage(tc.result)}
		if _, err := validateMCPToolsListResult(&env); err == nil {
			t.Fatalf("%s should be rejected", tc.name)
		}
	}
	okEnv := mcpRPCEnvelope{Result: json.RawMessage(`{"tools":[{"name":"a","description":"d","inputSchema":{"type":"object"}}]}`)}
	if n, err := validateMCPToolsListResult(&okEnv); err != nil || n != 1 {
		t.Fatalf("valid tools list rejected: n=%d err=%v", n, err)
	}
}

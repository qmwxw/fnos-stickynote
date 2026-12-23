package personalpolicy

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stickynote/appbase"
)

func clearPolicyEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"PERSONAL_NETWORK_MODE", "PERSONAL_ACCESS_MODE",
		"PERSONAL_TRUSTED_CIDRS", "LOCAL_AUTH_CIDRS",
		"PERSONAL_ALLOWED_ORIGINS", "PERSONAL_ALLOWED_DOMAINS",
		"PERSONAL_TRUSTED_PROXIES", "PERSONAL_ALLOW_LOOPBACK",
		"PERSONAL_TRUSTED_GATEWAY_ORIGINS",
		"TRUSTED_PROXIES", "PERSONAL_DATA_DIR", "PERSONAL_NETWORK_CONFIG",
		"wizard_personal_network_mode", "wizard_personal_trusted_cidrs",
		"wizard_personal_allowed_origins", "wizard_personal_trusted_proxies",
		"wizard_personal_trusted_gateway_origins",
		"wizard_personal_allow_loopback",
	} {
		t.Setenv(key, "")
	}
	SetDataDir("")
	t.Cleanup(func() { SetDataDir("") })
}

func req(method, url, remote, host string) *http.Request {
	r := httptest.NewRequest(method, url, nil)
	r.RemoteAddr = remote
	if host != "" {
		r.Host = host
	}
	return r
}

func TestTrustedNetworksAndModes(t *testing.T) {
	clearPolicyEnv(t)
	cases := []struct {
		name   string
		remote string
		want   bool
	}{
		{"vpn cgnat/tailscale", "100.95.143.49:1234", true},
		{"cgnat lower bound", "100.64.0.1:1234", true},
		{"cgnat upper bound", "100.127.255.254:1234", true},
		{"cgnat edge excluded", "100.128.0.1:1234", false},
		{"rfc1918", "10.2.3.4:1234", true},
		{"rfc1918 172", "172.20.1.2:1234", true},
		{"rfc1918 192", "192.168.31.7:1234", true},
		{"ula v6", "[fd00::1]:1234", true},
		{"link local v6", "[fe80::1]:1234", true},
		{"public v4 denied", "203.0.113.9:1234", false},
		{"public v6 denied", "[2001:db8::1]:1234", false},
		{"loopback default denied", "127.0.0.1:1234", false},
		{"loopback v6 default denied", "[::1]:1234", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := req("GET", "http://notes.local/api/notes", tc.remote, "notes.local:13390")
			if got := AccessAllowed(r); got != tc.want {
				t.Fatalf("AccessAllowed(%s) = %v, want %v", tc.remote, got, tc.want)
			}
		})
	}

	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "1")
	if !AccessAllowed(req("GET", "http://notes.local/", "127.0.0.1:1234", "notes.local")) {
		t.Fatal("loopback should be allowed when explicitly enabled")
	}
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "")

	t.Setenv("PERSONAL_TRUSTED_CIDRS", "198.51.100.0/24, 2001:db8:1::/48, 203.0.113.7")
	if !AccessAllowed(req("GET", "http://notes.local/", "198.51.100.8:1234", "notes.local")) {
		t.Fatal("configured IPv4 CIDR should be allowed")
	}
	if !AccessAllowed(req("GET", "http://notes.local/", "203.0.113.7:1234", "notes.local")) {
		t.Fatal("configured single IPv4 should be allowed")
	}
	if !AccessAllowed(req("GET", "http://notes.local/", "[2001:db8:1::5]:1234", "notes.local")) {
		t.Fatal("configured IPv6 CIDR should be allowed")
	}

	t.Run("all sources mode skips ip filter but keeps origin checks", func(t *testing.T) {
		t.Setenv("PERSONAL_NETWORK_MODE", "all")
		r := req("GET", "http://notes.local/api/notes", "203.0.113.9:1234", "notes.local")
		if !AccessAllowed(r) {
			t.Fatal("mode all should allow public source IP")
		}
		r.Header.Set("Origin", "https://evil.example")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		v := EvaluateOrigin(r)
		if v.Allowed || v.Reason != ReasonOriginMismatch {
			t.Fatalf("mode all must still reject foreign origin: %+v", v)
		}
		r.Header.Set("Origin", "http://notes.local")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		if EvaluateOrigin(r).Allowed {
			t.Fatal("mode all must still reject cross-site requests")
		}
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Origin", "http://evil.example")
		r.Host = "evil.example"
		if v := EvaluateOrigin(r); v.Allowed || v.Reason != ReasonDNSRebinding {
			t.Fatalf("mode all must still reject DNS-rebinding host, got %+v", v)
		}
	})
}

func TestGatewayRequestCompatibilityAndSpoofRejection(t *testing.T) {
	clearPolicyEnv(t)
	base := func() *http.Request {
		r := req("POST", "http://localhost/api/auth/personal-session", "203.0.113.9:1234", "localhost")
		r.Header.Set("Origin", "https://author.fnos.net")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("X-Forwarded-Proto", "https")
		return r
	}

	// A normal TCP request with the same browser headers must not be treated as gateway.
	direct := base()
	if AccessAllowed(direct) {
		t.Fatal("unmarked public TCP request must not be allowed")
	}
	if v := EvaluateOrigin(direct); v.Allowed {
		t.Fatalf("unmarked localhost/author.fnos.net mismatch must be rejected: %+v", v)
	}

	gw := WithGatewayRequest(base())
	if !IsGatewayRequest(gw) || !AccessAllowed(gw) {
		t.Fatal("marked gateway request should be allowed")
	}
	if v := EvaluateOrigin(gw); !v.Allowed || !v.Gateway {
		t.Fatalf("real gateway same-origin request should be allowed: %+v", v)
	}
	if !IsHTTPSRequest(gw) {
		t.Fatal("gateway X-Forwarded-Proto=https should mark request HTTPS")
	}

	evil := WithGatewayRequest(base())
	evil.Header.Set("Origin", "https://evil.example")
	evil.Header.Del("Sec-Fetch-Site")
	if EvaluateOrigin(evil).Allowed {
		t.Fatal("gateway request with foreign origin and no same-origin metadata must be rejected")
	}
	cross := WithGatewayRequest(base())
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if EvaluateOrigin(cross).Allowed {
		t.Fatal("gateway cross-site request must be rejected")
	}
	nullOrigin := WithGatewayRequest(base())
	nullOrigin.Header.Set("Origin", "null")
	if EvaluateOrigin(nullOrigin).Allowed {
		t.Fatal("gateway null origin must be rejected")
	}

	// Header-only spoofing cannot set the unix-socket marker.
	spoof := base()
	spoof.Header.Set("X-Gateway", "1")
	spoof.Header.Set("X-FnOS-Gateway", "true")
	if IsGatewayRequest(spoof) {
		t.Fatal("plain headers must not create gateway marker")
	}
}

func TestTrustedProxyForwardingAndSpoofing(t *testing.T) {
	clearPolicyEnv(t)
	t.Setenv("PERSONAL_TRUSTED_PROXIES", "192.0.2.10/32")
	t.Setenv("PERSONAL_TRUSTED_CIDRS", "203.0.113.0/24")
	t.Setenv("PERSONAL_ALLOWED_ORIGINS", "notes.example.com")

	// Untrusted direct peer ignores all forwarding headers.
	r := req("GET", "http://10.0.0.5:13390/api/notes", "198.51.100.9:1234", "10.0.0.5:13390")
	r.Header.Set("X-Forwarded-For", "192.168.1.2")
	r.Header.Set("X-Forwarded-Host", "notes.example.com")
	r.Header.Set("X-Forwarded-Proto", "https")
	if AccessAllowed(r) {
		t.Fatal("spoofed XFF from untrusted peer must be ignored")
	}
	if IsHTTPSRequest(r) {
		t.Fatal("spoofed XFP from untrusted peer must be ignored")
	}
	if sch, host := EffectiveTarget(r, CurrentSettings()); sch != "http" || host != "10.0.0.5:13390" {
		t.Fatalf("untrusted forwarding headers changed target: %s %s", sch, host)
	}

	// Trusted reverse proxy: client IP, target host and scheme come from validated headers.
	p := req("GET", "http://localhost/api/notes", "192.0.2.10:1234", "localhost")
	p.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.50")
	p.Header.Set("X-Forwarded-Host", "notes.example.com")
	p.Header.Set("X-Forwarded-Proto", "https")
	if !AccessAllowed(p) {
		t.Fatal("client from configured trusted CIDR behind trusted proxy should be allowed")
	}
	if !IsHTTPSRequest(p) {
		t.Fatal("trusted proxy XFP=https should be trusted")
	}
	p.Header.Set("Origin", "https://notes.example.com")
	p.Header.Set("Sec-Fetch-Site", "same-origin")
	if v := EvaluateOrigin(p); !v.Allowed {
		t.Fatalf("trusted proxy custom domain should be allowed: %+v", v)
	}

	// Malformed XFF chain fails closed.
	bad := req("GET", "http://localhost/api/notes", "192.0.2.10:1234", "localhost")
	bad.Header.Set("X-Forwarded-For", "203.0.113.50, not-an-ip")
	if _, ok := ClientIP(bad, CurrentSettings()); ok {
		t.Fatal("malformed XFF chain must fail closed")
	}

	// Direct public peer cannot claim a trusted client via XFF.
	spoof := req("GET", "http://localhost/api/notes", "198.51.100.9:1234", "localhost")
	spoof.Header.Set("X-Forwarded-For", "203.0.113.50")
	if AccessAllowed(spoof) {
		t.Fatal("direct untrusted peer must not bypass access via XFF")
	}

	// Global TRUSTED_PROXIES=none must not add trust.
	t.Setenv("PERSONAL_TRUSTED_PROXIES", "")
	t.Setenv("TRUSTED_PROXIES", "none")
	none := req("GET", "http://localhost/api/notes", "192.0.2.10:1234", "localhost")
	none.Header.Set("X-Forwarded-For", "203.0.113.50")
	if AccessAllowed(none) {
		t.Fatal("TRUSTED_PROXIES=none must not trust proxy headers")
	}
}

func TestOriginDNSRebindingAndAllowedEntries(t *testing.T) {
	clearPolicyEnv(t)

	t.Run("same host ip and local names", func(t *testing.T) {
		r := req("POST", "http://10.0.0.248:13390/api/notes", "10.0.0.9:1234", "10.0.0.248:13390")
		r.Header.Set("Origin", "http://10.0.0.248:13390")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if v := EvaluateOrigin(r); !v.Allowed {
			t.Fatalf("LAN IP same-origin rejected: %+v", v)
		}
		r6 := req("POST", "http://[fd00::5]:13390/api/notes", "[fd00::9]:1234", "[fd00::5]:13390")
		r6.Header.Set("Origin", "http://[fd00::5]:13390")
		if v := EvaluateOrigin(r6); !v.Allowed {
			t.Fatalf("IPv6 same-origin rejected: %+v", v)
		}
	})
	t.Run("custom domain requires explicit allow list", func(t *testing.T) {
		r := req("POST", "https://notes.example.com/api/notes", "10.0.0.9:1234", "notes.example.com")
		r.Header.Set("Origin", "https://notes.example.com")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if v := EvaluateOrigin(r); v.Allowed || v.Reason != ReasonDNSRebinding {
			t.Fatalf("unconfigured custom domain should fail DNS-rebinding guard: %+v", v)
		}
		t.Setenv("PERSONAL_ALLOWED_ORIGINS", "https://notes.example.com")
		if v := EvaluateOrigin(r); !v.Allowed {
			t.Fatalf("configured origin should be allowed: %+v", v)
		}
		// Explicit origin allow-list matching for CORS stays exact on scheme and port.
		if OriginAllowedByConfig("http://notes.example.com") {
			t.Fatal("full-origin entry must match scheme and port")
		}
		if !OriginAllowedByConfig("https://notes.example.com") {
			t.Fatal("configured full origin should match exactly")
		}
	})
	t.Run("wildcard domain does not match apex", func(t *testing.T) {
		t.Setenv("PERSONAL_ALLOWED_ORIGINS", "*.example.org")
		sub := req("POST", "https://a.example.org/api/notes", "10.0.0.9:1234", "a.example.org")
		sub.Header.Set("Origin", "https://a.example.org")
		if !EvaluateOrigin(sub).Allowed {
			t.Fatal("wildcard subdomain should be allowed")
		}
		apex := req("POST", "https://example.org/api/notes", "10.0.0.9:1234", "example.org")
		apex.Header.Set("Origin", "https://example.org")
		if EvaluateOrigin(apex).Allowed {
			t.Fatal("wildcard must not match apex")
		}
	})
	t.Run("same host evil.example is dns rebinding", func(t *testing.T) {
		r := req("POST", "http://evil.example/api/notes", "10.0.0.9:1234", "evil.example")
		r.Header.Set("Origin", "http://evil.example")
		if v := EvaluateOrigin(r); v.Allowed || v.Reason != ReasonDNSRebinding {
			t.Fatalf("expected dns_rebinding, got %+v", v)
		}
	})
	t.Run("origin port mismatch rejected", func(t *testing.T) {
		r := req("POST", "http://notes.local:13390/api/notes", "10.0.0.9:1234", "notes.local:13390")
		r.Header.Set("Origin", "http://notes.local:13391")
		if EvaluateOrigin(r).Allowed {
			t.Fatal("origin port mismatch must be rejected")
		}
	})
	t.Run("origin with path rejected", func(t *testing.T) {
		r := req("POST", "http://notes.local:13390/api/notes", "10.0.0.9:1234", "notes.local:13390")
		r.Header.Set("Origin", "http://notes.local:13390/evil")
		if v := EvaluateOrigin(r); v.Allowed || v.Reason != ReasonInvalidOrigin {
			t.Fatalf("origin with path should be invalid: %+v", v)
		}
	})
}

func TestConfigFilePriorityAndValidation(t *testing.T) {
	clearPolicyEnv(t)
	dir := t.TempDir()
	SetDataDir(dir)
	cfgPath := filepath.Join(dir, NetworkConfigFilename)

	if got := CurrentSettings(); got.Mode != ModeTrusted || got.ConfigFileLoaded {
		t.Fatalf("defaults unexpected: %+v", got)
	}

	// Wizard env feeds defaults before a file exists.
	t.Setenv("wizard_personal_network_mode", "all")
	t.Setenv("wizard_personal_trusted_cidrs", "198.51.100.0/24")
	t.Setenv("wizard_personal_allowed_origins", "wizard.example.com")
	t.Setenv("wizard_personal_trusted_proxies", "192.0.2.1")
	t.Setenv("wizard_personal_allow_loopback", "true")
	s := CurrentSettings()
	if s.Mode != ModeAll || len(s.TrustedCIDRs) != 1 || len(s.AllowedOrigins) != 1 || len(s.TrustedProxies) != 1 || !s.AllowLoopback {
		t.Fatalf("wizard env not applied: %+v", s)
	}

	// Persistent file overrides wizard env.
	if err := WriteConfigFile(cfgPath, ConfigInput{
		Mode:           "trusted",
		TrustedCIDRs:   "203.0.113.0/24\n2001:db8:2::/48",
		AllowedOrigins: "notes.example.com, https://app.example.com",
		TrustedProxies: "192.0.2.10/32",
		AllowLoopback:  false,
	}); err != nil {
		t.Fatalf("WriteConfigFile: %v", err)
	}
	s = CurrentSettings()
	if !s.ConfigFileLoaded || s.Mode != ModeTrusted || len(s.TrustedCIDRs) != 2 || len(s.AllowedOrigins) != 2 || s.AllowLoopback {
		t.Fatalf("file override not applied: %+v", s)
	}
	if err := ValidateConfigFile(cfgPath); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	// Explicit canonical env overrides the file.
	t.Setenv("PERSONAL_NETWORK_MODE", "all")
	t.Setenv("PERSONAL_TRUSTED_CIDRS", "10.9.0.0/16")
	t.Setenv("PERSONAL_ALLOWED_ORIGINS", "env.example.com")
	t.Setenv("PERSONAL_TRUSTED_PROXIES", "198.51.100.10")
	t.Setenv("PERSONAL_ALLOW_LOOPBACK", "1")
	s = CurrentSettings()
	if s.Mode != ModeAll || len(s.TrustedCIDRs) != 1 || s.TrustedCIDRStrings[0] != "10.9.0.0/16" ||
		len(s.AllowedOrigins) != 1 || s.AllowedOrigins[0] != "env.example.com" ||
		len(s.TrustedProxies) != 1 || !s.AllowLoopback {
		t.Fatalf("canonical env override not applied: %+v", s)
	}

	// Invalid entries are rejected by write/validate.
	badInputs := []ConfigInput{
		{Mode: "open"},
		{Mode: "trusted", TrustedCIDRs: "not-a-cidr"},
		{Mode: "trusted", TrustedProxies: "999.1.1.1"},
		{Mode: "trusted", AllowedOrigins: "*"},
		{Mode: "trusted", AllowedOrigins: "http://evil.example/path"},
	}
	for i, in := range badInputs {
		if err := WriteConfigFile(filepath.Join(dir, "bad.json"), in); err == nil {
			t.Fatalf("bad input %d should be rejected: %+v", i, in)
		}
	}
	if err := os.WriteFile(cfgPath, []byte(`{"mode":"trusted","trusted_cidrs":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfigFile(cfgPath); err == nil || !strings.Contains(err.Error(), "trusted CIDR") {
		t.Fatalf("ValidateConfigFile should reject bad CIDR, got %v", err)
	}
}

func TestTrustedGatewayWebViewOrigins(t *testing.T) {
	clearPolicyEnv(t)
	t.Setenv("PERSONAL_TRUSTED_GATEWAY_ORIGINS", "office.app.5ddd.com")

	gatewayReq := func(origin, host string, port string) *http.Request {
		r := req("POST", "http://localhost/api/auth/personal-session", "203.0.113.9:1234", "localhost")
		r = r.WithContext(appbase.WithPrefix(r.Context(), "/app/stickynote-personal"))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-Host", "author.fnos.net")
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set(GatewayAppHeader, GatewayAppID)
		return WithGatewayRequest(r)
	}

	// Real failing mobile WebView shape: dynamic HTTPS port + no Sec-Fetch-Site.
	for _, port := range []string{"53158", "58017", "58042", "58056", "443"} {
		origin := "https://office.app.5ddd.com"
		if port != "443" {
			origin += ":" + port
		}
		if v := EvaluateOrigin(gatewayReq(origin, "localhost", port)); !v.Allowed || !v.Gateway || !v.GatewayWebView {
			t.Fatalf("trusted gateway WebView origin port %s should pass: %+v", port, v)
		}
	}
	// Explicitly scoped to the Unix Socket gateway: plain TCP cannot spoof headers or context.
	direct := gatewayReq("https://office.app.5ddd.com:53158", "localhost", "53158")
	direct = direct.WithContext(appbase.WithPrefix(direct.Context(), "/app/stickynote-personal")) // keep ctx but drop marker
	directMarker := req("POST", "http://localhost/api/auth/personal-session", "203.0.113.9:1234", "localhost")
	directMarker.Header = gatewayReq("https://office.app.5ddd.com:53158", "localhost", "53158").Header.Clone()
	directMarker.Header.Set("X-Gateway", "1")
	if v := EvaluateOrigin(directMarker); v.Allowed || v.Gateway {
		t.Fatalf("TCP request with gateway headers/context must be rejected: %+v", v)
	}
	// Context header is mandatory for the configured gateway origin.
	noCtx := gatewayReq("https://office.app.5ddd.com:53158", "localhost", "53158")
	noCtx.Header.Del(GatewayAppHeader)
	if EvaluateOrigin(noCtx).Allowed {
		t.Fatal("gateway trusted origin without app context header must be rejected")
	}
	wrongCtx := gatewayReq("https://office.app.5ddd.com:53158", "localhost", "53158")
	wrongCtx.Header.Set(GatewayAppHeader, "other-app")
	if EvaluateOrigin(wrongCtx).Allowed {
		t.Fatal("gateway trusted origin with wrong app context header must be rejected")
	}
	// Preflight only advertises the header and carries no actual request header.
	pre := req("OPTIONS", "http://localhost/api/notes", "203.0.113.9:1234", "localhost")
	pre.Header.Set("Origin", "https://office.app.5ddd.com:53158")
	pre.Header.Set("X-Forwarded-Host", "author.fnos.net")
	pre.Header.Set("X-Forwarded-Proto", "https")
	pre.Header.Set("Access-Control-Request-Method", "POST")
	pre.Header.Set("Access-Control-Request-Headers", "content-type,x-stickynote-app")
	pre = pre.WithContext(appbase.WithPrefix(pre.Context(), "/app/stickynote-personal"))
	pre = WithGatewayRequest(pre)
	if !GatewayWebViewOriginAllowed(pre) || !EvaluateOrigin(pre).Allowed {
		t.Fatal("gateway trusted preflight should pass when it requests the app context header")
	}
	// Cross-site and invalid origins stay rejected even on configured host.
	for _, bad := range []*http.Request{
		func() *http.Request {
			r := gatewayReq("https://office.app.5ddd.com:53158", "", "")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			return r
		}(),
		gatewayReq("http://office.app.5ddd.com:53158", "", ""),
		gatewayReq("https://evil.office.app.5ddd.com:53158", "", ""),
		gatewayReq("https://office.app.5ddd.com.evil.example:53158", "", ""),
		gatewayReq("https://5ddd.com:53158", "", ""),
		gatewayReq("null", "", ""),
	} {
		if EvaluateOrigin(bad).Allowed {
			t.Fatalf("unsafe gateway origin must be rejected: %s", bad.Header.Get("Origin"))
		}
	}
	// A gateway route for another app is not accepted, nor is a route without this app's prefix.
	other := gatewayReq("https://office.app.5ddd.com:53158", "", "")
	other = other.WithContext(appbase.WithPrefix(other.Context(), "/app/other-app"))
	if EvaluateOrigin(other).Allowed {
		t.Fatal("gateway prefix for another app must be rejected")
	}
	noPrefix := req("POST", "http://localhost/api/auth/personal-session", "203.0.113.9:1234", "localhost")
	noPrefix.Header = gatewayReq("https://office.app.5ddd.com:53158", "", "").Header.Clone()
	noPrefix = WithGatewayRequest(noPrefix)
	if EvaluateOrigin(noPrefix).Allowed {
		t.Fatal("gateway trusted origin without this app mount prefix must be rejected")
	}
	// Unconfigured host still rejected.
	if EvaluateOrigin(gatewayReq("https://unlisted.example.com:53158", "", "")).Allowed {
		t.Fatal("unconfigured gateway host must be rejected")
	}
}

func TestTrustedGatewayConfigValidationAndPersistence(t *testing.T) {
	clearPolicyEnv(t)
	dir := t.TempDir()
	SetDataDir(dir)
	cfgPath := filepath.Join(dir, NetworkConfigFilename)
	if err := WriteConfigFile(cfgPath, ConfigInput{
		Mode:                  "trusted",
		AllowedOrigins:        "https://notes.example.com",
		TrustedGatewayOrigins: "office.app.5ddd.com, GATEWAY.Example.ORG",
	}); err != nil {
		t.Fatalf("WriteConfigFile: %v", err)
	}
	if err := ValidateConfigFile(cfgPath); err != nil {
		t.Fatalf("ValidateConfigFile: %v", err)
	}
	s := CurrentSettings()
	if len(s.TrustedGatewayOrigins) != 2 || s.TrustedGatewayOrigins[0] != "office.app.5ddd.com" || s.TrustedGatewayOrigins[1] != "gateway.example.org" {
		t.Fatalf("trusted gateway origins not loaded: %+v", s.TrustedGatewayOrigins)
	}
	if !strings.Contains(s.Summary(), "trusted_gateway_origins=2") {
		t.Fatalf("summary missing gateway count: %s", s.Summary())
	}
	for _, bad := range []string{"*", "*.app.5ddd.com", "https://office.app.5ddd.com", "office.app.5ddd.com:53158", "office.app.5ddd.com/path", "127.0.0.1", "localhost", "bad host"} {
		if err := WriteConfigFile(cfgPath, ConfigInput{Mode: "trusted", TrustedGatewayOrigins: bad}); err == nil {
			t.Fatalf("invalid trusted gateway host %q must be rejected", bad)
		}
	}
	// Backward-compatible old config without the new field remains valid.
	old := `{"mode":"trusted","allowed_origins":"https://notes.example.com"}`
	if err := os.WriteFile(cfgPath, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfigFile(cfgPath); err != nil {
		t.Fatalf("legacy config without trusted_gateway_origins must remain valid: %v", err)
	}
	if len(CurrentSettings().TrustedGatewayOrigins) != 0 {
		t.Fatalf("legacy config should default to no trusted gateway hosts")
	}
}

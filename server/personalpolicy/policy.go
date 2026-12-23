package personalpolicy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"stickynote/appbase"
)

const (
	ReasonCrossSite      = "cross_site"
	ReasonInvalidOrigin  = "invalid_origin"
	ReasonOriginMismatch = "origin_mismatch"
	ReasonDNSRebinding   = "dns_rebinding"
)

// GatewayAppHeader/ID bind a trusted gateway WebView origin to this application's
// client context. Ordinary cross-site forms cannot send this custom header; in a
// real WebView our axios client sends it on every API request (preflights advertise
// it through Access-Control-Request-Headers instead).
const (
	GatewayAppHeader = "X-StickyNote-App"
	GatewayAppID     = "stickynote-personal"
)

type gatewayContextKey struct{}

// MarkGatewayRequest marks requests accepted over the fnOS gateway unix socket.
// Only the gateway listener wraps its handler with this marker; no HTTP header can set it.
func MarkGatewayRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, WithGatewayRequest(r))
	})
}

// WithGatewayRequest returns a request carrying the trusted gateway marker.
func WithGatewayRequest(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), gatewayContextKey{}, true))
}

// IsGatewayRequest reports whether the request arrived via the marked unix-socket listener.
func IsGatewayRequest(r *http.Request) bool {
	v, _ := r.Context().Value(gatewayContextKey{}).(bool)
	return v
}

var defaultTrustedNets = []*net.IPNet{
	mustCIDR("10.0.0.0/8"),
	mustCIDR("172.16.0.0/12"),
	mustCIDR("192.168.0.0/16"),
	mustCIDR("100.64.0.0/10"), // RFC 6598 carrier-grade NAT / VPN (Tailscale, etc.)
	mustCIDR("fc00::/7"),
	mustCIDR("fe80::/10"),
}

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// DefaultTrustedCIDRStrings lists the built-in trusted private/VPN ranges for admin display.
func DefaultTrustedCIDRStrings() []string {
	out := make([]string, 0, len(defaultTrustedNets))
	for _, n := range defaultTrustedNets {
		out = append(out, n.String())
	}
	return out
}

// IsDefaultTrustedIP reports whether ip falls in built-in LAN/VPN/link-local ranges.
func IsDefaultTrustedIP(ip net.IP) bool {
	return ipInNets(ip, defaultTrustedNets)
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip.To16()
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func peerIP(r *http.Request) net.IP {
	if r == nil {
		return nil
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.Trim(strings.TrimSpace(r.RemoteAddr), "[]")
	}
	return normalizeIP(net.ParseIP(host))
}

func directPeerInTrustedProxies(r *http.Request, s Settings) bool {
	ip := peerIP(r)
	return ip != nil && ipInNets(ip, s.TrustedProxies)
}

func firstHeaderToken(raw string) string {
	if i := strings.IndexByte(raw, ','); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

// ClientIP returns the effective client IP. Forwarded chains are parsed only when
// the direct TCP peer is an explicitly configured trusted proxy (or explicit TRUSTED_PROXIES).
func ClientIP(r *http.Request, s Settings) (net.IP, bool) {
	direct := peerIP(r)
	if direct == nil {
		return nil, false
	}
	if !ipInNets(direct, s.TrustedProxies) {
		return direct, true
	}
	xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if xff == "" {
		return direct, true
	}
	parts := strings.Split(xff, ",")
	chain := make([]net.IP, 0, len(parts))
	for _, part := range parts {
		ip := normalizeIP(net.ParseIP(strings.TrimSpace(part)))
		if ip == nil {
			return nil, false
		}
		chain = append(chain, ip)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if !ipInNets(chain[i], s.TrustedProxies) {
			return chain[i], true
		}
	}
	return chain[0], true
}

// AccessAllowed enforces source-network access for personal mode.
// Mode "all" deliberately skips source-IP filtering, but origin/CSRF/DNS-rebinding
// checks in EvaluateOrigin still apply.
func AccessAllowed(r *http.Request) bool {
	if IsGatewayRequest(r) {
		return true
	}
	s := CurrentSettings()
	if s.Mode == ModeAll {
		return true
	}
	ip, ok := ClientIP(r, s)
	if !ok || ip == nil {
		return false
	}
	if ipInNets(ip, s.TrustedCIDRs) {
		return true
	}
	if ip.IsLoopback() {
		return s.AllowLoopback
	}
	return ipInNets(ip, defaultTrustedNets)
}

// TrustedForwardingRequest reports whether forwarding headers may be processed.
func TrustedForwardingRequest(r *http.Request) bool {
	if IsGatewayRequest(r) {
		return true
	}
	s := CurrentSettings()
	return directPeerInTrustedProxies(r, s)
}

// IsHTTPSRequest reports whether the browser-facing request is HTTPS. It trusts
// X-Forwarded-Proto only from the real gateway marker or an explicit trusted proxy.
func IsHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !TrustedForwardingRequest(r) {
		return false
	}
	return strings.EqualFold(firstHeaderToken(r.Header.Get("X-Forwarded-Proto")), "https")
}

func defaultPort(scheme string) string {
	switch strings.ToLower(scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}

func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

func validHostHeader(raw string) bool {
	if raw == "" || len(raw) > 255 {
		return false
	}
	return !strings.ContainsAny(raw, " \t\r\n/\\")
}

// splitHostHeader returns a normalized hostname and optional port from Host/X-Forwarded-Host.
func splitHostHeader(raw string) (host, port string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !validHostHeader(raw) {
		return "", "", false
	}
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host, port = h, p
	} else if strings.HasPrefix(raw, "[") {
		if !strings.HasSuffix(raw, "]") {
			return "", "", false
		}
		host = strings.Trim(raw, "[]")
	} else if strings.Count(raw, ":") == 1 {
		return "", "", false
	} else {
		host = raw
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" {
		return "", "", false
	}
	if port != "" {
		if !validPort(port) {
			return "", "", false
		}
		if n, err := strconv.Atoi(port); err == nil {
			port = strconv.Itoa(n)
		}
	}
	return host, port, true
}

func parseOrigin(origin string) (scheme, host, port string, ok bool) {
	origin = strings.TrimSpace(origin)
	if origin == "" || strings.EqualFold(origin, "null") {
		return "", "", "", false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil {
		return "", "", "", false
	}
	scheme = strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", "", false
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", "", "", false
	}
	host, port, ok = splitHostHeader(u.Host)
	if !ok {
		return "", "", "", false
	}
	if port == "" {
		port = defaultPort(scheme)
	}
	return scheme, host, port, true
}

// EffectiveTarget resolves the browser-facing scheme and host. Forwarding headers
// are honored only for the gateway marker or explicitly configured trusted proxies.
func gatewayOriginHostAllowed(host string, entries []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, entry := range entries {
		e, ok := normalizeGatewayOriginHost(entry)
		if ok && e == host {
			return true
		}
	}
	return false
}

func gatewayAppContextMatches(r *http.Request) bool {
	v := strings.TrimSpace(r.Header.Get(GatewayAppHeader))
	if v == "" && r.Method == http.MethodOptions {
		for _, h := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
			if strings.EqualFold(strings.TrimSpace(h), GatewayAppHeader) {
				v = GatewayAppID
				break
			}
		}
	}
	if !strings.EqualFold(v, GatewayAppID) {
		return false
	}
	// WebView origins can be shared by several fnOS apps on the same gateway host.
	// This rule is only for requests mounted at this app's own gateway prefix; a
	// missing/other prefix is not accepted (ordinary same-origin desktop gateway
	// access continues through EvaluateOrigin's same-origin path without this rule).
	if appbase.FromContext(r.Context()) != "/app/"+GatewayAppID {
		return false
	}
	return true
}

// GatewayWebViewOriginAllowed reports whether r is a real Unix-Socket gateway
// request from an explicitly configured HTTPS WebView origin host (any port),
// carrying this application's client context header. It never applies to ordinary
// TCP requests and never matches subdomains or sibling hosts.
func GatewayWebViewOriginAllowed(r *http.Request) bool {
	if r == nil || !IsGatewayRequest(r) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || strings.EqualFold(origin, "null") {
		return false
	}
	oSch, oHost, _, ok := parseOrigin(origin)
	if !ok || oSch != "https" {
		return false
	}
	if !gatewayOriginHostAllowed(oHost, CurrentSettings().TrustedGatewayOrigins) {
		return false
	}
	return gatewayAppContextMatches(r)
}

func EffectiveTarget(r *http.Request, s Settings) (scheme, host string) {
	scheme = "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host = strings.TrimSpace(r.Host)
	if IsGatewayRequest(r) || directPeerInTrustedProxies(r, s) {
		if proto := strings.ToLower(firstHeaderToken(r.Header.Get("X-Forwarded-Proto"))); proto == "http" || proto == "https" {
			scheme = proto
		}
		if xfh := firstHeaderToken(r.Header.Get("X-Forwarded-Host")); validHostHeader(xfh) {
			host = xfh
		}
	}
	return scheme, host
}

func originMatchesTarget(oScheme, oHost, oPort, tScheme, tHost string) bool {
	tHostName, tPort, ok := splitHostHeader(tHost)
	if !ok {
		return false
	}
	tScheme = strings.ToLower(tScheme)
	if tPort == "" {
		tPort = defaultPort(tScheme)
	}
	return oScheme == tScheme && oHost == tHostName && oPort == tPort
}

func parseDomainEntry(entry string) (host, port string, hasPort, wildcard bool, ok bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" || entry == "*" || strings.Contains(entry, "://") || strings.ContainsAny(entry, "/\\ \t\r\n") {
		return "", "", false, false, false
	}
	if strings.HasPrefix(entry, "*.") {
		wildcard = true
		entry = entry[2:]
		if entry == "" || strings.Contains(entry, "*") {
			return "", "", false, false, false
		}
	} else if strings.Contains(entry, "*") {
		return "", "", false, false, false
	}
	h, p, ok := splitHostHeader(entry)
	if !ok || h == "" {
		return "", "", false, false, false
	}
	if wildcard && net.ParseIP(h) != nil {
		return "", "", false, false, false
	}
	return h, p, p != "", wildcard, true
}

func hostMatchesEntry(hostName, hostPort string, entry string) bool {
	eHost, ePort, hasPort, wildcard, ok := parseDomainEntry(entry)
	if !ok {
		return false
	}
	if wildcard {
		if !strings.HasSuffix(hostName, "."+eHost) || hostName == eHost {
			return false
		}
	} else if hostName != eHost {
		return false
	}
	return !hasPort || hostPort == ePort
}

func originAllowedByEntries(scheme, host, port string, entries []string) bool {
	for _, entry := range entries {
		if strings.Contains(entry, "://") {
			eScheme, eHost, ePort, ok := parseOrigin(entry)
			if ok && eScheme == scheme && eHost == host && ePort == port {
				return true
			}
			continue
		}
		if hostMatchesEntry(host, port, entry) {
			return true
		}
	}
	return false
}

// OriginAllowedByConfig reports whether origin is explicitly listed in allowed_origins/domains.
func OriginAllowedByConfig(origin string) bool {
	oSch, oHost, oPort, ok := parseOrigin(origin)
	if !ok {
		return false
	}
	return originAllowedByEntries(oSch, oHost, oPort, CurrentSettings().AllowedOrigins)
}

func hostAllowedByConfig(hostName string, hostPort string, entries []string) bool {
	for _, entry := range entries {
		if strings.Contains(entry, "://") {
			_, eHost, _, ok := parseOrigin(entry)
			if ok && eHost == hostName {
				return true
			}
			continue
		}
		eHost, ePort, hasPort, wildcard, ok := parseDomainEntry(entry)
		if !ok {
			continue
		}
		if wildcard {
			if strings.HasSuffix(hostName, "."+eHost) && hostName != eHost && (!hasPort || hostPort == ePort) {
				return true
			}
			continue
		}
		if eHost == hostName && (!hasPort || hostPort == ePort) {
			return true
		}
	}
	return false
}

func safeBrowserHost(effectiveHost string, s Settings) bool {
	hostName, hostPort, ok := splitHostHeader(effectiveHost)
	if !ok {
		return false
	}
	if net.ParseIP(hostName) != nil {
		return true
	}
	if hostName == "localhost" {
		return true
	}
	if !strings.Contains(hostName, ".") || strings.HasSuffix(hostName, ".local") {
		return true
	}
	return hostAllowedByConfig(hostName, hostPort, s.AllowedOrigins)
}

type OriginVerdict struct {
	Allowed         bool
	Reason          string
	Gateway         bool
	Origin          string
	EffectiveScheme string
	EffectiveHost   string
	SameOrigin      bool
	GatewayWebView  bool
}

// EvaluateOrigin applies unified browser origin/CSRF/DNS-rebinding policy.
func EvaluateOrigin(r *http.Request) OriginVerdict {
	s := CurrentSettings()
	gateway := IsGatewayRequest(r)
	scheme, host := EffectiveTarget(r, s)
	v := OriginVerdict{Gateway: gateway, EffectiveScheme: scheme, EffectiveHost: host}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	v.Origin = origin
	sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	if sfs == "cross-site" {
		v.Reason = ReasonCrossSite
		return v
	}
	if origin == "" {
		v.Allowed = true
		return v
	}
	if strings.EqualFold(origin, "null") {
		v.Reason = ReasonInvalidOrigin
		return v
	}
	oSch, oHost, oPort, ok := parseOrigin(origin)
	if !ok {
		v.Reason = ReasonInvalidOrigin
		return v
	}
	v.SameOrigin = originMatchesTarget(oSch, oHost, oPort, scheme, host)
	allowedByConfig := originAllowedByEntries(oSch, oHost, oPort, s.AllowedOrigins)
	gatewayWebView := false
	if gateway && oSch == "https" && gatewayOriginHostAllowed(oHost, s.TrustedGatewayOrigins) && gatewayAppContextMatches(r) {
		gatewayWebView = true
	}
	v.GatewayWebView = gatewayWebView
	if gateway {
		if v.SameOrigin || allowedByConfig || sfs == "same-origin" || gatewayWebView {
			v.Allowed = true
			return v
		}
		v.Reason = ReasonOriginMismatch
		return v
	}
	if v.SameOrigin || allowedByConfig {
		if !safeBrowserHost(host, s) {
			v.Reason = ReasonDNSRebinding
			return v
		}
		v.Allowed = true
		return v
	}
	v.Reason = ReasonOriginMismatch
	return v
}

// OriginAllowed is the boolean form used by personal endpoints and tests.
func OriginAllowed(r *http.Request) bool {
	return EvaluateOrigin(r).Allowed
}

// Summary describes effective policy for startup logs.
func (s Settings) Summary() string {
	file := s.ConfigFile
	if file == "" {
		file = "(none)"
	}
	loaded := s.ConfigFileLoaded
	errPart := ""
	if s.ConfigFileError != nil {
		errPart = fmt.Sprintf(" error=%v", s.ConfigFileError)
	}
	return fmt.Sprintf("mode=%s file=%s loaded=%v trusted_cidrs=%d allowed_origins=%d trusted_proxies=%d trusted_gateway_origins=%d allow_loopback=%v%s",
		s.Mode, file, loaded, len(s.TrustedCIDRs), len(s.AllowedOrigins), len(s.TrustedProxies), len(s.TrustedGatewayOrigins), s.AllowLoopback, errPart)
}

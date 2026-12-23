package personalpolicy

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	dataDirMu sync.RWMutex
	dataDir   string
)

func setPackageDataDir(dir string) {
	dataDirMu.Lock()
	dataDir = dir
	dataDirMu.Unlock()
}

func packageDataDir() string {
	dataDirMu.RLock()
	defer dataDirMu.RUnlock()
	return dataDir
}

const (
	NetworkConfigFilename = "personal-network.json"
	ModeTrusted           = "trusted"
	ModeAll               = "all"
)

// Settings is the effective personal-mode network policy.
// Priority: explicit PERSONAL_* env > persistent config file > fnOS wizard_* env > built-in defaults.
type Settings struct {
	Mode                  string
	TrustedCIDRs          []*net.IPNet
	TrustedCIDRStrings    []string
	AllowedOrigins        []string
	TrustedProxies        []*net.IPNet
	TrustedProxyStrings   []string
	TrustedGatewayOrigins []string
	AllowLoopback         bool
	ConfigFile            string
	ConfigFileLoaded      bool
	ConfigFileError       error
}

type fileConfig struct {
	Mode                  string          `json:"mode"`
	TrustedCIDRs          json.RawMessage `json:"trusted_cidrs"`
	AllowedOrigins        json.RawMessage `json:"allowed_origins"`
	AllowedDomains        json.RawMessage `json:"allowed_domains"`
	TrustedProxies        json.RawMessage `json:"trusted_proxies"`
	TrustedGatewayOrigins json.RawMessage `json:"trusted_gateway_origins"`
	AllowLoopback         *bool           `json:"allow_loopback"`
}

// ConfigInput is validated and persisted to the data directory by the FPK lifecycle scripts.
type ConfigInput struct {
	Mode                  string
	TrustedCIDRs          string
	AllowedOrigins        string
	TrustedProxies        string
	TrustedGatewayOrigins string
	AllowLoopback         bool
}

func normalizeMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "all", "open", "any", "allow_all", "allow-all":
		return ModeAll
	case "", "trusted", "default", "private":
		return ModeTrusted
	default:
		// Unknown mode fails closed to the trusted-network default.
		return ModeTrusted
	}
}

func validMode(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "trusted":
		return ModeTrusted, true
	case "all":
		return ModeAll, true
	default:
		return "", false
	}
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func splitList(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
}

func rawList(raw json.RawMessage) ([]string, bool) {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return nil, false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return splitList(s), true
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		var out []string
		for _, item := range arr {
			out = append(out, splitList(item)...)
		}
		return out, true
	}
	return nil, true
}

func parseNetEntry(entry string) (*net.IPNet, string, bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return nil, "", false
	}
	if strings.Contains(entry, "/") {
		if _, n, err := net.ParseCIDR(entry); err == nil {
			return n, entry, true
		}
		return nil, "", false
	}
	ip := net.ParseIP(entry)
	if ip == nil {
		return nil, "", false
	}
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)}, entry, true
	}
	return &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(128, 128)}, entry, true
}

func parseNets(entries []string) ([]*net.IPNet, []string) {
	var nets []*net.IPNet
	var raw []string
	for _, entry := range entries {
		if n, s, ok := parseNetEntry(entry); ok {
			nets = append(nets, n)
			raw = append(raw, s)
		}
	}
	return nets, raw
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func configuredDataDir() string {
	if v := strings.TrimSpace(os.Getenv("PERSONAL_DATA_DIR")); v != "" {
		return v
	}
	return packageDataDir()
}

func configFilePath() string {
	if v := strings.TrimSpace(os.Getenv("PERSONAL_NETWORK_CONFIG")); v != "" {
		return v
	}
	if dir := configuredDataDir(); dir != "" {
		return filepath.Join(dir, NetworkConfigFilename)
	}
	return ""
}

// ConfigPath returns the effective persistent network config path (empty when no data dir is known).
func ConfigPath() string {
	return configFilePath()
}

// SetDataDir sets the data directory used to locate personal-network.json.
func SetDataDir(dir string) {
	setPackageDataDir(strings.TrimSpace(dir))
}

// CurrentSettings loads the effective settings. The file is read each time so a
// changed/removed file is observed immediately and tests can isolate env changes.
func CurrentSettings() Settings {
	s := Settings{Mode: ModeTrusted}

	// Lowest env layer: fnOS wizard values are passed as wizard_* environment variables.
	if v := firstNonEmptyEnv("wizard_personal_network_mode"); v != "" {
		s.Mode = normalizeMode(v)
	}
	var trustedEntries []string
	if v := firstNonEmptyEnv("wizard_personal_trusted_cidrs"); v != "" {
		trustedEntries = splitList(v)
	}
	var allowedEntries []string
	if v := firstNonEmptyEnv("wizard_personal_allowed_origins"); v != "" {
		allowedEntries = splitList(v)
	}
	var proxyEntries []string
	if v := firstNonEmptyEnv("wizard_personal_trusted_proxies"); v != "" {
		proxyEntries = splitList(v)
	}
	var gatewayOriginEntries []string
	if v := firstNonEmptyEnv("wizard_personal_trusted_gateway_origins"); v != "" {
		gatewayOriginEntries = splitList(v)
	}
	if v := firstNonEmptyEnv("wizard_personal_allow_loopback"); v != "" {
		s.AllowLoopback = parseBool(v)
	}

	// Persistent config file (data directory).
	if path := configFilePath(); path != "" {
		s.ConfigFile = path
		if data, err := os.ReadFile(path); err == nil {
			var fc fileConfig
			if jerr := json.Unmarshal(data, &fc); jerr != nil {
				s.ConfigFileError = jerr
			} else {
				s.ConfigFileLoaded = true
				if strings.TrimSpace(fc.Mode) != "" {
					s.Mode = normalizeMode(fc.Mode)
				}
				if items, ok := rawList(fc.TrustedCIDRs); ok {
					trustedEntries = items
				}
				var originItems []string
				if items, ok := rawList(fc.AllowedOrigins); ok {
					originItems = append(originItems, items...)
				}
				if items, ok := rawList(fc.AllowedDomains); ok {
					originItems = append(originItems, items...)
				}
				if len(originItems) > 0 || fc.AllowedOrigins != nil || fc.AllowedDomains != nil {
					allowedEntries = originItems
				}
				if items, ok := rawList(fc.TrustedProxies); ok {
					proxyEntries = items
				}
				if items, ok := rawList(fc.TrustedGatewayOrigins); ok {
					gatewayOriginEntries = items
				}
				if fc.AllowLoopback != nil {
					s.AllowLoopback = *fc.AllowLoopback
				}
			}
		} else if !os.IsNotExist(err) {
			s.ConfigFileError = err
		}
	}

	// Explicit canonical env overrides file values.
	if v := firstNonEmptyEnv("PERSONAL_NETWORK_MODE", "PERSONAL_ACCESS_MODE"); v != "" {
		s.Mode = normalizeMode(v)
	}
	var envTrusted []string
	envTrusted = append(envTrusted, splitList(os.Getenv("PERSONAL_TRUSTED_CIDRS"))...)
	envTrusted = append(envTrusted, splitList(os.Getenv("LOCAL_AUTH_CIDRS"))...)
	if len(envTrusted) > 0 {
		trustedEntries = envTrusted
	}
	var envOrigins []string
	envOrigins = append(envOrigins, splitList(os.Getenv("PERSONAL_ALLOWED_ORIGINS"))...)
	envOrigins = append(envOrigins, splitList(os.Getenv("PERSONAL_ALLOWED_DOMAINS"))...)
	if len(envOrigins) > 0 {
		allowedEntries = envOrigins
	}
	if v := firstNonEmptyEnv("PERSONAL_TRUSTED_PROXIES"); v != "" {
		proxyEntries = splitList(v)
	}
	if v := firstNonEmptyEnv("PERSONAL_TRUSTED_GATEWAY_ORIGINS"); v != "" {
		gatewayOriginEntries = splitList(v)
	}
	if v := firstNonEmptyEnv("PERSONAL_ALLOW_LOOPBACK"); v != "" {
		s.AllowLoopback = parseBool(v)
	}

	s.TrustedCIDRs, s.TrustedCIDRStrings = parseNets(trustedEntries)
	for _, entry := range allowedEntries {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			s.AllowedOrigins = append(s.AllowedOrigins, entry)
		}
	}
	for _, entry := range gatewayOriginEntries {
		if host, ok := normalizeGatewayOriginHost(entry); ok {
			s.TrustedGatewayOrigins = append(s.TrustedGatewayOrigins, host)
		}
	}

	// Global TRUSTED_PROXIES is an explicit operator setting; unlike Gin's default
	// loopback listener trust, it only applies when actually set and not "none".
	globalProxies := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if globalProxies != "" && !strings.EqualFold(globalProxies, "none") {
		proxyEntries = append(proxyEntries, splitList(globalProxies)...)
	}
	s.TrustedProxies, s.TrustedProxyStrings = parseNets(proxyEntries)
	return s
}

func validHostToken(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '.' || r == '_':
		default:
			return false
		}
	}
	return true
}

func validateAllowedOriginEntry(entry string) error {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return fmt.Errorf("empty allowed origin entry")
	}
	if entry == "*" || entry == "http://*" || entry == "https://*" {
		return fmt.Errorf("wildcard-all origin is not allowed; use network mode 'all' explicitly")
	}
	if strings.Contains(entry, "://") {
		if _, _, _, ok := parseOrigin(entry); !ok {
			return fmt.Errorf("invalid origin %q (expected http(s)://host[:port])", entry)
		}
		return nil
	}
	if strings.ContainsAny(entry, "/\\ \t\r\n") {
		return fmt.Errorf("invalid domain %q", entry)
	}
	host := entry
	if strings.HasPrefix(host, "*.") {
		host = host[2:]
		if host == "" || strings.Contains(host, "*") {
			return fmt.Errorf("invalid wildcard domain %q", entry)
		}
	} else if strings.Contains(host, "*") {
		return fmt.Errorf("invalid wildcard domain %q", entry)
	}
	h, _, ok := splitHostHeader(host)
	if !ok || h == "" {
		return fmt.Errorf("invalid domain %q", entry)
	}
	if net.ParseIP(h) == nil && !validHostToken(h) {
		return fmt.Errorf("invalid domain %q", entry)
	}
	return nil
}

// normalizeGatewayOriginHost validates an exact HTTPS gateway WebView origin host.
// Scheme, port, paths and wildcards are intentionally rejected: one host entry covers
// dynamically changing ports on that exact host only (never sibling/subdomains).
func normalizeGatewayOriginHost(entry string) (string, bool) {
	e := strings.TrimSpace(entry)
	if e == "" || len(e) > 253 || strings.ContainsAny(e, "*/\\ \t\r\n:@?#") || strings.Contains(e, "://") {
		return "", false
	}
	host, _, ok := splitHostHeader(e)
	if !ok || host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") || !validHostToken(host) {
		return "", false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return "", false
	}
	return host, true
}

// ValidateConfigFile strictly validates a persisted network config file.
func ValidateConfigFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) > 64*1024 {
		return fmt.Errorf("config file exceeds 64 KiB")
	}
	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if strings.TrimSpace(fc.Mode) != "" {
		if _, ok := validMode(fc.Mode); !ok {
			return fmt.Errorf("invalid mode %q (expected trusted or all)", fc.Mode)
		}
	}
	if items, ok := rawList(fc.TrustedCIDRs); ok {
		for _, entry := range items {
			if _, _, ok := parseNetEntry(entry); !ok {
				return fmt.Errorf("invalid trusted CIDR/IP %q", entry)
			}
		}
	}
	if items, ok := rawList(fc.TrustedProxies); ok {
		for _, entry := range items {
			if _, _, ok := parseNetEntry(entry); !ok {
				return fmt.Errorf("invalid trusted proxy IP/CIDR %q", entry)
			}
		}
	}
	var origins []string
	if items, ok := rawList(fc.AllowedOrigins); ok {
		origins = append(origins, items...)
	}
	if items, ok := rawList(fc.AllowedDomains); ok {
		origins = append(origins, items...)
	}
	for _, entry := range origins {
		if err := validateAllowedOriginEntry(entry); err != nil {
			return err
		}
	}
	if items, ok := rawList(fc.TrustedGatewayOrigins); ok {
		for _, entry := range items {
			if _, ok := normalizeGatewayOriginHost(entry); !ok {
				return fmt.Errorf("invalid trusted gateway origin host %q (expected exact HTTPS hostname without scheme/port/wildcard)", entry)
			}
		}
	}
	return nil
}

// WriteConfigFile validates input, then atomically writes the persistent config file.
func WriteConfigFile(path string, in ConfigInput) error {
	mode, ok := validMode(in.Mode)
	if !ok {
		return fmt.Errorf("invalid mode %q (expected trusted or all)", in.Mode)
	}
	for _, entry := range splitList(in.TrustedCIDRs) {
		if _, _, ok := parseNetEntry(entry); !ok {
			return fmt.Errorf("invalid trusted CIDR/IP %q", entry)
		}
	}
	for _, entry := range splitList(in.TrustedProxies) {
		if _, _, ok := parseNetEntry(entry); !ok {
			return fmt.Errorf("invalid trusted proxy IP/CIDR %q", entry)
		}
	}
	for _, entry := range splitList(in.AllowedOrigins) {
		if err := validateAllowedOriginEntry(entry); err != nil {
			return err
		}
	}
	gatewayHosts := splitList(in.TrustedGatewayOrigins)
	for _, entry := range gatewayHosts {
		if _, ok := normalizeGatewayOriginHost(entry); !ok {
			return fmt.Errorf("invalid trusted gateway origin host %q (expected exact HTTPS hostname without scheme/port/wildcard)", entry)
		}
	}
	payload := struct {
		Mode                  string `json:"mode"`
		TrustedCIDRs          string `json:"trusted_cidrs"`
		AllowedOrigins        string `json:"allowed_origins"`
		TrustedProxies        string `json:"trusted_proxies"`
		TrustedGatewayOrigins string `json:"trusted_gateway_origins"`
		AllowLoopback         bool   `json:"allow_loopback"`
	}{
		Mode:                  mode,
		TrustedCIDRs:          strings.Join(splitList(in.TrustedCIDRs), ","),
		AllowedOrigins:        strings.Join(splitList(in.AllowedOrigins), ","),
		TrustedProxies:        strings.Join(splitList(in.TrustedProxies), ","),
		TrustedGatewayOrigins: strings.Join(gatewayHosts, ","),
		AllowLoopback:         in.AllowLoopback,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
)

const personalUserConfigKey = "personal_user_id"

// Personal mode is the product default. It can be disabled explicitly with
// PERSONAL_MODE=0/false/off or AUTH_MODE=standard to restore the original login flow.
func personalModeEnabled() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("PERSONAL_MODE"))); v != "" {
		switch v {
		case "0", "false", "off", "no":
			return false
		default:
			return true
		}
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE"))); v != "" {
		return v == "local" || v == "personal"
	}
	return true
}

type gatewayContextKey struct{}

// MarkGatewayRequest marks requests accepted over the fnOS gateway unix socket.
// Only the gateway listener wraps its handler with this marker.
func MarkGatewayRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), gatewayContextKey{}, true)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isGatewayRequest(r *http.Request) bool {
	v, _ := r.Context().Value(gatewayContextKey{}).(bool)
	return v
}

var personalTrustedNets = []*net.IPNet{
	mustCIDR("10.0.0.0/8"),
	mustCIDR("172.16.0.0/12"),
	mustCIDR("192.168.0.0/16"),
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

func personalLoopbackAllowed() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("PERSONAL_ALLOW_LOOPBACK")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func personalConfiguredCIDRs() []*net.IPNet {
	var nets []*net.IPNet
	for _, key := range []string{"PERSONAL_TRUSTED_CIDRS", "LOCAL_AUTH_CIDRS"} {
		for _, entry := range strings.Split(os.Getenv(key), ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if _, n, err := net.ParseCIDR(entry); err == nil {
				nets = append(nets, n)
			}
		}
	}
	return nets
}

func personalPeerIP(remote string) net.IP {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = strings.Trim(remote, "[]")
	}
	return net.ParseIP(host)
}

// personalAccessAllowed never trusts forwarded headers. It uses the direct TCP peer
// or the gateway unix-socket marker. Loopback is denied by default so a local reverse
// proxy cannot accidentally expose the personal account to the public internet.
func personalAccessAllowed(c *gin.Context) bool {
	if isGatewayRequest(c.Request) {
		return true
	}
	ip := personalPeerIP(c.Request.RemoteAddr)
	if ip == nil {
		return false
	}
	for _, n := range personalConfiguredCIDRs() {
		if n.Contains(ip) {
			return true
		}
	}
	if ip.IsLoopback() {
		return personalLoopbackAllowed()
	}
	for _, n := range personalTrustedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// personalSameOrigin rejects explicit cross-site browser requests while allowing
// CLI/API clients that omit browser fetch metadata and same-origin browser requests.
func personalSameOrigin(c *gin.Context) bool {
	if strings.EqualFold(strings.TrimSpace(c.GetHeader("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	origin := strings.TrimSpace(c.GetHeader("Origin"))
	if origin == "" || strings.EqualFold(origin, "null") {
		return origin == ""
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	reqHost := c.Request.Host
	if h, _, err := net.SplitHostPort(reqHost); err == nil {
		reqHost = h
	}
	reqHost = strings.Trim(reqHost, "[]")
	return strings.EqualFold(u.Hostname(), reqHost)
}

var personalAccountMu sync.Mutex

var (
	errPersonalAmbiguous   = errors.New("multiple users exist; set PERSONAL_USER_ID to choose the personal account")
	errPersonalUnavailable = errors.New("configured personal account is missing or disabled")
)

func parsePositiveID(v string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func activePersonalUser(id int64) (*model.User, error) {
	if id <= 0 {
		return nil, errPersonalUnavailable
	}
	u, err := model.GetUserByID(id)
	if err != nil || u == nil || u.Status == "disabled" {
		return nil, errPersonalUnavailable
	}
	return u, nil
}

// resolvePersonalUser resolves a stable personal account without guessing when
// more than one account exists or migrating data between accounts.
func resolvePersonalUser() (*model.User, error) {
	personalAccountMu.Lock()
	defer personalAccountMu.Unlock()

	saved := parsePositiveID(mustConfig(personalUserConfigKey))
	if envID := parsePositiveID(os.Getenv("PERSONAL_USER_ID")); envID > 0 {
		u, err := activePersonalUser(envID)
		if err != nil {
			return nil, err
		}
		if saved != envID {
			_ = model.SetConfig(personalUserConfigKey, strconv.FormatInt(envID, 10))
		}
		return u, nil
	}
	if saved > 0 {
		u, err := activePersonalUser(saved)
		if err != nil {
			return nil, err
		}
		return u, nil
	}

	count, err := model.CountUsers()
	if err != nil {
		return nil, err
	}
	switch {
	case count == 0:
		var secret [32]byte
		if _, err := rand.Read(secret[:]); err != nil {
			return nil, err
		}
		u, err := model.RegisterUser("personal", hex.EncodeToString(secret[:]), "", "")
		if err != nil {
			return nil, err
		}
		if err := model.SetConfig(personalUserConfigKey, strconv.FormatInt(u.ID, 10)); err != nil {
			return nil, err
		}
		logger.Info("Personal mode: created stable account id=%d username=%s", u.ID, u.Username)
		return activePersonalUser(u.ID)
	case count == 1:
		users, err := model.ListUsers()
		if err != nil || len(users) != 1 {
			return nil, errPersonalUnavailable
		}
		u, err := activePersonalUser(users[0].ID)
		if err != nil {
			return nil, err
		}
		if err := model.SetConfig(personalUserConfigKey, strconv.FormatInt(u.ID, 10)); err != nil {
			return nil, err
		}
		logger.Info("Personal mode: adopted existing account id=%d username=%s", u.ID, u.Username)
		return u, nil
	default:
		return nil, errPersonalAmbiguous
	}
}

func mustConfig(key string) string {
	v, _ := model.GetConfig(key)
	return v
}

// InitPersonalAccount resolves and logs the personal account during startup.
// Multi-user ambiguity is logged and returned by the session/MCP endpoints as 503.
func InitPersonalAccount() {
	if !personalModeEnabled() {
		logger.Info("Personal mode disabled; standard authentication enabled")
		return
	}
	u, err := resolvePersonalUser()
	if err != nil {
		logger.Error("Personal mode initialization failed: %v", err)
		return
	}
	logger.Info("Personal mode enabled: account id=%d username=%s", u.ID, u.Username)
}

// currentPersonalUser enforces mode, trusted network and same-origin policy.
func currentPersonalUser(c *gin.Context) (*model.User, int, string) {
	if !personalModeEnabled() {
		return nil, http.StatusOK, ""
	}
	if !personalAccessAllowed(c) {
		return nil, http.StatusForbidden, "personal mode is unavailable from this network"
	}
	if !personalSameOrigin(c) {
		return nil, http.StatusForbidden, "cross-site request rejected"
	}
	u, err := resolvePersonalUser()
	if err != nil {
		if errors.Is(err, errPersonalAmbiguous) {
			return nil, http.StatusServiceUnavailable, err.Error()
		}
		return nil, http.StatusServiceUnavailable, "personal user unavailable"
	}
	return u, http.StatusOK, ""
}

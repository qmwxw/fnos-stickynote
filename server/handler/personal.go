package handler

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
	"stickynote/personalpolicy"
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

// MarkGatewayRequest marks requests accepted over the fnOS gateway unix socket.
// Only the gateway listener wraps its handler with this marker.
func MarkGatewayRequest(next http.Handler) http.Handler {
	return personalpolicy.MarkGatewayRequest(next)
}

func isGatewayRequest(r *http.Request) bool {
	return personalpolicy.IsGatewayRequest(r)
}

// ConfigurePersonalNetwork binds the persistent config directory and logs the
// effective policy once at startup.
func ConfigurePersonalNetwork(dataDir string) {
	personalpolicy.SetDataDir(dataDir)
	logger.Info("Personal network policy: %s", personalpolicy.CurrentSettings().Summary())
}

func personalAccessAllowed(c *gin.Context) bool {
	return personalpolicy.AccessAllowed(c.Request)
}

func personalSameOrigin(c *gin.Context) bool {
	return personalpolicy.OriginAllowed(c.Request)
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

// currentPersonalUserWithCode enforces mode, trusted network and origin policy and
// reports a stable machine-readable code for the frontend retry view.
func logPersonalOriginRejection(c *gin.Context, verdict personalpolicy.OriginVerdict) {
	ua := c.GetHeader("User-Agent")
	if len(ua) > 80 {
		ua = ua[:80]
	}
	logger.InfoS("personal-origin-rejected",
		"path", c.Request.URL.Path,
		"method", c.Request.Method,
		"reason", verdict.Reason,
		"gateway", verdict.Gateway,
		"gateway_webview", verdict.GatewayWebView,
		"origin", verdict.Origin,
		"host", c.Request.Host,
		"effective_scheme", verdict.EffectiveScheme,
		"effective_host", verdict.EffectiveHost,
		"x_forwarded_host", c.GetHeader("X-Forwarded-Host"),
		"x_forwarded_proto", c.GetHeader("X-Forwarded-Proto"),
		"x_forwarded_prefix", c.GetHeader("X-Forwarded-Prefix"),
		"sec_fetch_site", c.GetHeader("Sec-Fetch-Site"),
		"referer", c.GetHeader("Referer"),
		"request_id", c.GetString("requestID"),
		"ua", ua)
}

func currentPersonalUserWithCode(c *gin.Context) (*model.User, int, string, string) {
	if !personalModeEnabled() {
		return nil, http.StatusOK, "", ""
	}
	if !personalAccessAllowed(c) {
		return nil, http.StatusForbidden, "personal mode is unavailable from this network address; check trusted networks or enable all-sources mode", "personal_network_forbidden"
	}
	verdict := personalpolicy.EvaluateOrigin(c.Request)
	if !verdict.Allowed {
		logPersonalOriginRejection(c, verdict)
		msg := "request origin is not allowed"
		switch verdict.Reason {
		case personalpolicy.ReasonCrossSite:
			msg = "cross-site request rejected"
		case personalpolicy.ReasonInvalidOrigin:
			msg = "request origin is invalid"
		case personalpolicy.ReasonDNSRebinding:
			msg = "request host is not trusted; add this domain to allowed origins/domains"
		default:
			if verdict.Gateway {
				msg = "gateway WebView origin is not trusted; configure its exact HTTPS host in trusted gateway origins"
			}
		}
		return nil, http.StatusForbidden, msg, "personal_origin_rejected"
	}
	u, err := resolvePersonalUser()
	if err != nil {
		if errors.Is(err, errPersonalAmbiguous) {
			return nil, http.StatusServiceUnavailable, err.Error(), "personal_account_ambiguous"
		}
		return nil, http.StatusServiceUnavailable, "personal user unavailable", "personal_account_unavailable"
	}
	return u, http.StatusOK, "", ""
}

// currentPersonalUser keeps the legacy three-value signature for existing callers/tests.
func currentPersonalUser(c *gin.Context) (*model.User, int, string) {
	u, status, msg, _ := currentPersonalUserWithCode(c)
	return u, status, msg
}

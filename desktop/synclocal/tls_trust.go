package synclocal

// tls_trust.go —— 2.7.3-1 Windows 桌面端自签/异常 HTTPS 证书按站按指纹信任（TOFU / Certificate Pinning）。
//
// 安全模型：
//   1. 默认严格系统根证书校验（Fail-Closed），绝不全局关闭 TLS 校验；
//   2. 仅作用于用户自建服务器同步/登录通道（CheckForUpdates 等非同步外联不走此配置）；
//   3. 握手阶段校验失败时，在发送任何 HTTP 请求体（含账密/令牌）之前中止连接，
//      提取叶子证书详情（主体/颁发者/有效期/SHA-256 指纹/全部具体异常类型）交 UI 显式提示；
//   4. 用户确认后仅对该 (host:port, sha256_fingerprint) 精确放行，落盘至 <profileDir>/trusted-certs.json
//      （权限 0600、原子替换），跨 Bootstrap 换代与重启持久生效；
//   5. 若服务器后续更换新证书导致指纹不匹配，立即拒绝并标记 changed=true，绝不静默信任新证书。

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const trustedCertsFileName = "trusted-certs.json"

// ErrCertVerify 表示 TLS 服务端证书校验失败（未信任或已变更），需 UI 向用户展示安全风险并确认。
var ErrCertVerify = errors.New("CERT_VERIFY_FAILED")

// TrustedCertRecord 落盘保存的单条受信任自签证书记录（按 host:port 键控）。
type TrustedCertRecord struct {
	HostPort    string `json:"host_port"`
	Fingerprint string `json:"fingerprint"`
	Subject     string `json:"subject,omitempty"`
	Issuer      string `json:"issuer,omitempty"`
	NotBefore   string `json:"not_before,omitempty"`
	NotAfter    string `json:"not_after,omitempty"`
	TrustedAt   string `json:"trusted_at,omitempty"`
}

// CertInfo 传给前端安全提示弹窗的结构化证书详情。
type CertInfo struct {
	HostPort            string   `json:"host_port"`
	ReasonCode          string   `json:"reason_code"`
	Reason              string   `json:"reason"`
	Reasons             []string `json:"reasons"`
	Changed             bool     `json:"changed"`
	PreviousFingerprint string   `json:"previous_fingerprint,omitempty"`
	Subject             string   `json:"subject"`
	Issuer              string   `json:"issuer"`
	DNSNames            []string `json:"dns_names,omitempty"`
	IPAddresses         []string `json:"ip_addresses,omitempty"`
	NotBefore           string   `json:"not_before"`
	NotAfter            string   `json:"not_after"`
	Fingerprint         string   `json:"fingerprint"`
}

// CertVerifyError 携带证书详情与具体异常类型的结构化 TLS 校验错误。
type CertVerifyError struct {
	Cert CertInfo
	Err  error
}

func (e *CertVerifyError) Error() string {
	if e == nil {
		return ErrCertVerify.Error()
	}
	return fmt.Sprintf("%s: %s", ErrCertVerify.Error(), e.UserSummary())
}

func (e *CertVerifyError) Unwrap() error { return e.Err }

func (e *CertVerifyError) Is(target error) bool { return target == ErrCertVerify }

// Info 返回副本供绑定层序列化给前端。
func (e *CertVerifyError) Info() CertInfo {
	if e == nil {
		return CertInfo{}
	}
	out := e.Cert
	out.Reasons = append([]string(nil), e.Cert.Reasons...)
	out.DNSNames = append([]string(nil), e.Cert.DNSNames...)
	out.IPAddresses = append([]string(nil), e.Cert.IPAddresses...)
	return out
}

// UserSummary 生成面向同步状态栏与后台错误横幅的可执行中文摘要。
func (e *CertVerifyError) UserSummary() string {
	if e == nil {
		return "服务器证书校验失败"
	}
	if e.Cert.Changed {
		return "服务器证书已变更（与本机已信任证书指纹不一致），为防安全风险已暂停连接，请核实后在「账号与设备」重新登录确认"
	}
	if e.Cert.Reason != "" {
		return fmt.Sprintf("服务器证书不受信任（%s），请在登录界面核对指纹并确认信任", e.Cert.Reason)
	}
	return "服务器证书校验失败，请在登录界面核对指纹并确认信任"
}

type trustedCertStore struct {
	mu      sync.RWMutex
	dir     string
	records map[string]TrustedCertRecord
}

var certStore = &trustedCertStore{
	records: map[string]TrustedCertRecord{},
}

// InitTrustedCertStore 在桌面端启动（NewLocalService）时从档案目录加载受信任证书指纹表。
func InitTrustedCertStore(profileDir string) error {
	certStore.mu.Lock()
	defer certStore.mu.Unlock()
	certStore.dir = strings.TrimSpace(profileDir)
	certStore.records = map[string]TrustedCertRecord{}
	if certStore.dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(certStore.dir, trustedCertsFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var list []TrustedCertRecord
	if err := json.Unmarshal(b, &list); err != nil {
		log.Printf("[tls] 忽略损坏的受信任证书文件 %s: %v", trustedCertsFileName, err)
		return nil
	}
	for _, r := range list {
		hp := normalizeHostPortKey(r.HostPort)
		fp, ferr := NormalizeFingerprint(r.Fingerprint)
		if hp == "" || ferr != nil {
			continue
		}
		r.HostPort = hp
		r.Fingerprint = fp
		certStore.records[hp] = r
	}
	return nil
}

// ResetTrustedCertStoreForTest 仅用于单测隔离，清空内存并切换临时目录。
func ResetTrustedCertStoreForTest(profileDir string) {
	_ = InitTrustedCertStore(profileDir)
}

// NormalizeServerHostPort 从服务器地址解析标准化的 host:port 与 host；非 https 返回 isHTTPS=false。
func NormalizeServerHostPort(rawURL string) (hostPort, host string, isHTTPS bool, err error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", false, errors.New("服务器地址不能为空")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", "", false, errors.New("服务器地址格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" {
		return "", strings.ToLower(u.Hostname()), false, nil
	}
	h := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if h == "" {
		return "", "", false, errors.New("服务器地址缺少主机名")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return net.JoinHostPort(h, port), h, true, nil
}

func normalizeHostPortKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		hp, _, isHTTPS, err := NormalizeServerHostPort(s)
		if err == nil && isHTTPS {
			return hp
		}
		return ""
	}
	h, p, err := net.SplitHostPort(s)
	if err != nil {
		return strings.ToLower(s) + ":443"
	}
	return net.JoinHostPort(strings.ToLower(strings.TrimSpace(h)), strings.TrimSpace(p))
}

// CertFingerprintSHA256 计算 X.509 证书 DER 字节的 SHA-256 指纹（AA:BB:... 大写十六进制）。
func CertFingerprintSHA256(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	sum := sha256.Sum256(cert.Raw)
	return formatFingerprintBytes(sum[:])
}

func formatFingerprintBytes(sum []byte) string {
	hexStr := strings.ToUpper(hex.EncodeToString(sum))
	parts := make([]string, 0, len(sum))
	for i := 0; i < len(hexStr); i += 2 {
		parts = append(parts, hexStr[i:i+2])
	}
	return strings.Join(parts, ":")
}

// NormalizeFingerprint 校验并标准化 SHA-256 证书指纹（支持带冒号/空格或纯 64 位十六进制）。
func NormalizeFingerprint(raw string) (string, error) {
	cleaned := strings.NewReplacer(":", "", " ", "", "-", "", "\t", "", "\n", "", "\r", "").Replace(strings.TrimSpace(raw))
	b, err := hex.DecodeString(cleaned)
	if err != nil || len(b) != sha256.Size {
		return "", errors.New("无效的证书 SHA-256 指纹")
	}
	return formatFingerprintBytes(b), nil
}

// TrustCert 登记并持久化某台 HTTPS 服务器的受信任证书指纹。
func TrustCert(rawURL string, rec TrustedCertRecord) error {
	hp, _, isHTTPS, err := NormalizeServerHostPort(rawURL)
	if err != nil {
		return err
	}
	if !isHTTPS {
		return errors.New("仅 HTTPS 服务器支持证书信任")
	}
	fp, err := NormalizeFingerprint(rec.Fingerprint)
	if err != nil {
		return err
	}
	rec.HostPort = hp
	rec.Fingerprint = fp
	if strings.TrimSpace(rec.TrustedAt) == "" {
		rec.TrustedAt = time.Now().UTC().Format(time.RFC3339)
	}

	certStore.mu.Lock()
	defer certStore.mu.Unlock()
	if certStore.records == nil {
		certStore.records = map[string]TrustedCertRecord{}
	}
	certStore.records[hp] = rec
	return persistTrustedCertsLocked()
}

// LookupTrustedCert 查询指定服务器 URL 是否存在已信任的自签证书记录。
func LookupTrustedCert(rawURL string) (TrustedCertRecord, bool) {
	hp, _, isHTTPS, err := NormalizeServerHostPort(rawURL)
	if err != nil || !isHTTPS {
		return TrustedCertRecord{}, false
	}
	return LookupTrustedCertByHostPort(hp)
}

// LookupTrustedCertByHostPort 按标准化 host:port 查询受信任证书记录。
func LookupTrustedCertByHostPort(hostPort string) (TrustedCertRecord, bool) {
	key := normalizeHostPortKey(hostPort)
	if key == "" {
		return TrustedCertRecord{}, false
	}
	certStore.mu.RLock()
	defer certStore.mu.RUnlock()
	rec, ok := certStore.records[key]
	return rec, ok
}

// ListTrustedCerts 返回全部已信任证书记录（按 host_port 排序）。
func ListTrustedCerts() []TrustedCertRecord {
	certStore.mu.RLock()
	defer certStore.mu.RUnlock()
	out := make([]TrustedCertRecord, 0, len(certStore.records))
	for _, r := range certStore.records {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].HostPort < out[j].HostPort })
	return out
}

// RevokeTrustedCert 撤销指定服务器（支持 URL 或 host:port）的自签证书信任。
func RevokeTrustedCert(serverOrHostPort string) error {
	key := normalizeHostPortKey(serverOrHostPort)
	if key == "" {
		return errors.New("缺少服务器地址")
	}
	certStore.mu.Lock()
	defer certStore.mu.Unlock()
	delete(certStore.records, key)
	return persistTrustedCertsLocked()
}

// ClearAllTrustedCerts 清空本机保存的全部受信任自签证书记录。
func ClearAllTrustedCerts() error {
	certStore.mu.Lock()
	defer certStore.mu.Unlock()
	certStore.records = map[string]TrustedCertRecord{}
	return persistTrustedCertsLocked()
}

func persistTrustedCertsLocked() error {
	if certStore.dir == "" {
		return nil
	}
	if err := os.MkdirAll(certStore.dir, 0700); err != nil {
		return err
	}
	list := make([]TrustedCertRecord, 0, len(certStore.records))
	for _, r := range certStore.records {
		list = append(list, r)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].HostPort < list[j].HostPort })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	dst := filepath.Join(certStore.dir, trustedCertsFileName)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// buildTLSConfigForURL 为同步/登录的 HTTPS 目标构造带系统校验优先 + 按指纹放行的 TLS 配置。
// 非 HTTPS 或空 URL 返回 nil（沿用 Go 默认传输层行为）。
func buildTLSConfigForURL(baseURL string) *tls.Config {
	hp, host, isHTTPS, err := NormalizeServerHostPort(baseURL)
	if err != nil || !isHTTPS {
		return nil
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// Go stdlib 官方模式：VerifyConnection 内先执行完整 x509 系统根校验 + 主机名校验，
		// 仅在系统校验失败且命中用户显式信任的 (host:port, sha256) 指纹时才放行。
		InsecureSkipVerify: true, //nolint:gosec // full verification executed in VerifyConnection
		VerifyConnection: func(cs tls.ConnectionState) error {
			return verifyPeerConnection(hp, host, cs)
		},
	}
	if net.ParseIP(host) == nil {
		cfg.ServerName = host
	}
	return cfg
}

func verifyPeerConnection(hostPort, host string, cs tls.ConnectionState) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("服务器未返回 TLS 证书")
	}
	leaf := cs.PeerCertificates[0]
	intermediates := x509.NewCertPool()
	for _, ic := range cs.PeerCertificates[1:] {
		intermediates.AddCert(ic)
	}
	opts := x509.VerifyOptions{
		DNSName:       host,
		Intermediates: intermediates,
	}
	if _, err := leaf.Verify(opts); err == nil {
		return nil
	} else {
		fp := CertFingerprintSHA256(leaf)
		if rec, ok := LookupTrustedCertByHostPort(hostPort); ok {
			if strings.EqualFold(rec.Fingerprint, fp) {
				return nil
			}
			return buildCertVerifyError(hostPort, host, leaf, err, true, rec.Fingerprint)
		}
		return buildCertVerifyError(hostPort, host, leaf, err, false, "")
	}
}

func buildCertVerifyError(hostPort, host string, leaf *x509.Certificate, verifyErr error, changed bool, prevFP string) *CertVerifyError {
	code, primary, reasons := classifyCertReasons(host, leaf, verifyErr, changed)
	ips := make([]string, 0, len(leaf.IPAddresses))
	for _, ip := range leaf.IPAddresses {
		ips = append(ips, ip.String())
	}
	subject := strings.TrimSpace(leaf.Subject.CommonName)
	if subject == "" {
		subject = strings.TrimSpace(leaf.Subject.String())
	}
	issuer := strings.TrimSpace(leaf.Issuer.CommonName)
	if issuer == "" {
		issuer = strings.TrimSpace(leaf.Issuer.String())
	}
	return &CertVerifyError{
		Cert: CertInfo{
			HostPort:            hostPort,
			ReasonCode:          code,
			Reason:              primary,
			Reasons:             reasons,
			Changed:             changed,
			PreviousFingerprint: prevFP,
			Subject:             subject,
			Issuer:              issuer,
			DNSNames:            append([]string(nil), leaf.DNSNames...),
			IPAddresses:         ips,
			NotBefore:           leaf.NotBefore.UTC().Format(time.RFC3339),
			NotAfter:            leaf.NotAfter.UTC().Format(time.RFC3339),
			Fingerprint:         CertFingerprintSHA256(leaf),
		},
		Err: verifyErr,
	}
}

func classifyCertReasons(host string, leaf *x509.Certificate, verifyErr error, changed bool) (code, primary string, reasons []string) {
	now := time.Now()
	add := func(c, r string) {
		if code == "" {
			code = c
			primary = r
		}
		for _, ex := range reasons {
			if ex == r {
				return
			}
		}
		reasons = append(reasons, r)
	}
	if changed {
		add("CERT_CHANGED", "服务器证书已变更（与此前本机信任的证书指纹不一致）")
	}
	if leaf != nil {
		var uaErr x509.UnknownAuthorityError
		if errors.As(verifyErr, &uaErr) || isSelfSignedCert(leaf) {
			if isSelfSignedCert(leaf) {
				add("SELF_SIGNED", "自签名证书（不受系统信任）")
			} else {
				add("UNTRUSTED_CA", "证书颁发机构（CA）不受系统信任")
			}
		}
		if host != "" && leaf.VerifyHostname(host) != nil {
			add("HOSTNAME_MISMATCH", "证书域名/IP 与当前访问地址不匹配")
		}
		if now.After(leaf.NotAfter) {
			add("CERT_EXPIRED", "证书已过期")
		} else if now.Before(leaf.NotBefore) {
			add("CERT_NOT_YET_VALID", "证书尚未生效")
		}
	}
	if len(reasons) == 0 {
		msg := "证书校验未通过"
		if verifyErr != nil {
			msg = "证书校验未通过：" + verifyErr.Error()
		}
		add("CERT_INVALID", msg)
	}
	return code, primary, reasons
}

func isSelfSignedCert(leaf *x509.Certificate) bool {
	if leaf == nil {
		return false
	}
	if leaf.CheckSignatureFrom(leaf) == nil {
		return true
	}
	return leaf.Issuer.String() != "" && leaf.Issuer.String() == leaf.Subject.String()
}

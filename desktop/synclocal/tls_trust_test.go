package synclocal

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makeSelfSignedTLSCert(t *testing.T, cn string, dnsNames []string, ips []net.IP, notBefore, notAfter time.Time) (tls.Certificate, *x509.Certificate) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              dnsNames,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv, Leaf: parsed}, parsed
}

func startCustomTLSServer(t *testing.T, cert tls.Certificate, handler http.Handler) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(handler)
	ts.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts
}

func TestSelfSignedCertRejectedThenTrustedAndPersisted(t *testing.T) {
	dir := t.TempDir()
	ResetTrustedCertStoreForTest(dir)
	t.Cleanup(func() { ResetTrustedCertStoreForTest("") })

	var hitCount atomic.Int32
	cert, leaf := makeSelfSignedTLSCert(
		t,
		"nas.local",
		[]string{"nas.local"},
		[]net.IP{net.ParseIP("127.0.0.1")},
		time.Now().Add(-time.Hour),
		time.Now().Add(24*time.Hour),
	)
	ts := startCustomTLSServer(t, cert, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-1",
				"refresh_token": "ref-1",
			})
		case "/api/auth/refresh":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-2",
				"refresh_token": "ref-2",
			})
		case "/api/sync/state":
			_ = json.NewEncoder(w).Encode(StateResp{
				ProtocolVersion:  1,
				ServerInstanceID: "inst-1",
				ServerEpoch:      1,
				CurrentChangeSeq: 5,
			})
		default:
			http.NotFound(w, r)
		}
	}))

	// 1) 未信任前：握手阶段即拦截，服务端不得收到任何 HTTP 请求（账密未发往网络）
	_, _, err := Login(ts.URL, "alice", "secret")
	if err == nil {
		t.Fatal("未信任自签证书时 Login 必须失败")
	}
	if hitCount.Load() != 0 {
		t.Fatalf("TLS 握手拒绝后不应发送任何 HTTP 请求，实际 hit=%d", hitCount.Load())
	}
	var certErr *CertVerifyError
	if !errors.As(err, &certErr) {
		t.Fatalf("应返回 *CertVerifyError，实际: %T %v", err, err)
	}
	info := certErr.Info()
	wantFP := CertFingerprintSHA256(leaf)
	if info.Fingerprint != wantFP {
		t.Fatalf("指纹不匹配: got %s want %s", info.Fingerprint, wantFP)
	}
	if info.Changed {
		t.Fatal("首次未信任不应标记 changed=true")
	}
	if info.ReasonCode != "SELF_SIGNED" {
		t.Fatalf("reason_code=%s want SELF_SIGNED (reasons=%v)", info.ReasonCode, info.Reasons)
	}

	// 2) 用户确认信任后：Login / Refresh / Client.State 全链路放行
	if err := TrustCert(ts.URL, TrustedCertRecord{
		Fingerprint: info.Fingerprint,
		Subject:     info.Subject,
		Issuer:      info.Issuer,
		NotBefore:   info.NotBefore,
		NotAfter:    info.NotAfter,
	}); err != nil {
		t.Fatalf("TrustCert: %v", err)
	}
	acc, ref, err := Login(ts.URL, "alice", "secret")
	if err != nil || acc != "acc-1" || ref != "ref-1" {
		t.Fatalf("信任后 Login 应成功，实际 acc=%q ref=%q err=%v", acc, ref, err)
	}
	// 模拟重启后从档案目录重新加载 trusted-certs.json
	if err := InitTrustedCertStore(dir); err != nil {
		t.Fatalf("reload trusted cert store: %v", err)
	}
	cl := NewClient(ts.URL, acc, "dev-1")
	st, err := cl.State()
	if err != nil || st.ServerEpoch != 1 {
		t.Fatalf("重启重载后 State 应成功，实际 st=%+v err=%v", st, err)
	}
	if a2, r2, err := Refresh(ts.URL, ref); err != nil || a2 != "acc-2" || r2 != "ref-2" {
		t.Fatalf("Refresh 应成功，实际 a2=%q r2=%q err=%v", a2, r2, err)
	}

	// 3) 撤销信任并关空闲连接后：再次请求立即恢复拒绝
	if err := RevokeTrustedCert(ts.URL); err != nil {
		t.Fatalf("RevokeTrustedCert: %v", err)
	}
	cl.CloseIdleConnections()
	if _, err := cl.State(); !errors.Is(err, ErrCertVerify) {
		t.Fatalf("撤销信任后应立即拒绝，实际 err=%v", err)
	}
}

func TestCertAnomaliesHostnameMismatchAndExpired(t *testing.T) {
	ResetTrustedCertStoreForTest(t.TempDir())
	t.Cleanup(func() { ResetTrustedCertStoreForTest("") })

	// 构造同时「自签名 + 域名不匹配 + 已过期」的证书
	cert, _ := makeSelfSignedTLSCert(
		t,
		"other.example.com",
		[]string{"other.example.com"},
		nil,
		time.Now().Add(-48*time.Hour),
		time.Now().Add(-24*time.Hour),
	)
	ts := startCustomTLSServer(t, cert, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	_, _, err := Login(ts.URL, "u", "p")
	var certErr *CertVerifyError
	if !errors.As(err, &certErr) {
		t.Fatalf("应返回 *CertVerifyError，实际: %v", err)
	}
	joined := strings.Join(certErr.Cert.Reasons, " | ")
	for _, kw := range []string{"自签名", "不匹配", "已过期"} {
		if !strings.Contains(joined, kw) {
			t.Fatalf("reasons 应包含 %q，实际: %v", kw, certErr.Cert.Reasons)
		}
	}
}

func TestCertRotationDetectedAsChanged(t *testing.T) {
	ResetTrustedCertStoreForTest(t.TempDir())
	t.Cleanup(func() { ResetTrustedCertStoreForTest("") })

	cert1, leaf1 := makeSelfSignedTLSCert(
		t, "nas.local", []string{"nas.local"}, []net.IP{net.ParseIP("127.0.0.1")},
		time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour),
	)
	cert2, leaf2 := makeSelfSignedTLSCert(
		t, "nas.local", []string{"nas.local"}, []net.IP{net.ParseIP("127.0.0.1")},
		time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour),
	)
	if CertFingerprintSHA256(leaf1) == CertFingerprintSHA256(leaf2) {
		t.Fatal("两张证书指纹不应相同")
	}

	// 启动使用 cert2 的服务器，但本地信任的是 cert1 的指纹（模拟服务端换证或 MITM）
	ts := startCustomTLSServer(t, cert2, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	if err := TrustCert(ts.URL, TrustedCertRecord{Fingerprint: CertFingerprintSHA256(leaf1)}); err != nil {
		t.Fatalf("TrustCert: %v", err)
	}
	_, _, err := Login(ts.URL, "u", "p")
	var certErr *CertVerifyError
	if !errors.As(err, &certErr) {
		t.Fatalf("换证后应返回 *CertVerifyError，实际: %v", err)
	}
	if !certErr.Cert.Changed || certErr.Cert.ReasonCode != "CERT_CHANGED" {
		t.Fatalf("换证应标记 changed=true & CERT_CHANGED，实际: %+v", certErr.Cert)
	}
	if certErr.Cert.PreviousFingerprint != CertFingerprintSHA256(leaf1) {
		t.Fatalf("previous_fingerprint 不匹配: got %s", certErr.Cert.PreviousFingerprint)
	}
	if !strings.Contains(certErr.UserSummary(), "已变更") {
		t.Fatalf("UserSummary 应提示已变更，实际: %s", certErr.UserSummary())
	}
	_ = cert1
}

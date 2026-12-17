//go:build windows

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"stickynote-desktop/synclocal"
)

func makeTestSelfSignedServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "selfsigned.local"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-selfsigned",
				"refresh_token": "ref-selfsigned-1",
			})
		case "/api/auth/refresh":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-selfsigned-2",
				"refresh_token": "ref-selfsigned-2",
			})
		case "/api/sync/state":
			_ = json.NewEncoder(w).Encode(synclocal.StateResp{
				ProtocolVersion:  1,
				ServerInstanceID: "inst-tls",
				ServerEpoch:      1,
				CurrentChangeSeq: 0,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	ts.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv, Leaf: leaf}}}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts, synclocal.CertFingerprintSHA256(leaf)
}

// TestRemoteLoginSelfSignedCertFlow —— 端到端验证桌面端自签 HTTPS 登录链：
// 未信任 → RemoteLogin 返回 cert_untrusted + cert_info → TrustServerCert → RemoteLogin 成功
// → AuthStatus 回显 trusted_cert → RevokeTrustedCert 撤销后 AuthStatus 不再包含。
func TestRemoteLoginSelfSignedCertFlow(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ts, wantFP := makeTestSelfSignedServer(t)

	// 1) 未信任：返回 cert_untrusted 载荷而非裸错
	res, err := ls.RemoteLogin(ts.URL, "alice", "pw123456")
	if err != nil {
		t.Fatalf("未信任自签证书应返回 cert_untrusted 载荷，实际 err=%v", err)
	}
	if res["cert_untrusted"] != true {
		t.Fatalf("期望 cert_untrusted=true，实际: %#v", res)
	}
	info, ok := res["cert_info"].(synclocal.CertInfo)
	if !ok || info.Fingerprint != wantFP {
		t.Fatalf("cert_info 指纹不符: got %#v want %s", res["cert_info"], wantFP)
	}

	// 2) 用户确认信任后重新登录成功
	if err := ls.TrustServerCert(ts.URL, info.Fingerprint, info.Subject, info.Issuer, info.NotBefore, info.NotAfter); err != nil {
		t.Fatalf("TrustServerCert: %v", err)
	}
	res2, err := ls.RemoteLogin(ts.URL, "alice", "pw123456")
	if err != nil {
		t.Fatalf("信任后 RemoteLogin 应成功，实际 err=%v", err)
	}
	if res2["logged_in"] != true || res2["state_probed"] != true {
		t.Fatalf("期望 logged_in & state_probed 均为 true，实际: %#v", res2)
	}

	// 3) AuthStatus 回显当前服务器已信任自签证书
	st, err := ls.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus: %v", err)
	}
	tc, ok := st["trusted_cert"].(synclocal.TrustedCertRecord)
	if !ok || tc.Fingerprint != wantFP {
		t.Fatalf("AuthStatus 应包含 trusted_cert=%s，实际: %#v", wantFP, st["trusted_cert"])
	}

	// 4) 撤销信任后不再回显，且 ListTrustedCerts 为空
	if err := ls.RevokeTrustedCert(ts.URL); err != nil {
		t.Fatalf("RevokeTrustedCert: %v", err)
	}
	if list := ls.ListTrustedCerts(); len(list) != 0 {
		t.Fatalf("撤销后列表应为空，实际: %#v", list)
	}
	st2, err := ls.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus after revoke: %v", err)
	}
	if _, exists := st2["trusted_cert"]; exists {
		t.Fatalf("撤销后 AuthStatus 不应再含 trusted_cert: %#v", st2["trusted_cert"])
	}
}

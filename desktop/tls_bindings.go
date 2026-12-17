package main

// tls_bindings.go —— 2.7.3-1 桌面端自签 HTTPS 证书信任与撤销 Wails 绑定面。
//
// 与 synclocal/tls_trust.go 配合：
//   - RemoteLogin / RemoteLoginTOTP 遇到自签/异常证书时返回 {cert_untrusted: true, cert_info}；
//   - 前端弹出安全提示框并经用户明确确认后，调 TrustServerCert 登记该 (host:port, sha256) 指纹，再重试登录；
//   - 账号与设备页可通过 RevokeTrustedCert 随时撤销信任，撤销后立即关闭空闲 TLS 连接并恢复严格校验。

import (
	"log"
	"strings"

	"stickynote-desktop/synclocal"
)

// TrustServerCert 登记用户显式确认信任的服务器证书指纹（按 host:port 持久化到档案目录）。
func (l *LocalService) TrustServerCert(baseURL, fingerprint, subject, issuer, notBefore, notAfter string) error {
	rec := synclocal.TrustedCertRecord{
		Fingerprint: fingerprint,
		Subject:     strings.TrimSpace(subject),
		Issuer:      strings.TrimSpace(issuer),
		NotBefore:   strings.TrimSpace(notBefore),
		NotAfter:    strings.TrimSpace(notAfter),
	}
	if err := synclocal.TrustCert(baseURL, rec); err != nil {
		return err
	}
	if w := workerPtr(); w != nil {
		w.CloseIdleConnections()
	}
	log.Printf("[tls] 用户确认信任服务器证书: url=%s fp=%s", strings.TrimSpace(baseURL), rec.Fingerprint)
	return nil
}

// RevokeTrustedCert 撤销指定服务器的自签证书信任并立即断开空闲连接。
func (l *LocalService) RevokeTrustedCert(serverURL string) error {
	if err := synclocal.RevokeTrustedCert(serverURL); err != nil {
		return err
	}
	if w := workerPtr(); w != nil {
		w.CloseIdleConnections()
	}
	log.Printf("[tls] 用户撤销服务器证书信任: url=%s", strings.TrimSpace(serverURL))
	return nil
}

// ListTrustedCerts 返回本机已信任的自签证书列表（只读）。
func (l *LocalService) ListTrustedCerts() []synclocal.TrustedCertRecord {
	return synclocal.ListTrustedCerts()
}

// ClearAllTrustedCerts 清空本机全部已信任自签证书记录并断开空闲连接。
func (l *LocalService) ClearAllTrustedCerts() error {
	if err := synclocal.ClearAllTrustedCerts(); err != nil {
		return err
	}
	if w := workerPtr(); w != nil {
		w.CloseIdleConnections()
	}
	log.Printf("[tls] 用户清空全部受信任服务器证书")
	return nil
}

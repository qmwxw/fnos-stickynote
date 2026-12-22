package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"stickynote/logger"
	"stickynote/model"
)

// ipv6ListenerManager 管理独立的 IPv6 TCP 监听（IPV6_V6ONLY=1）。
// 默认关闭，避免应用在具备公网 IPv6 的 NAS 上直接暴露 TCP 端口；
// 管理员在【系统配置-全部配置项】主动开启或关闭时可实时热切换，无需重启应用。
type ipv6ListenerManager struct {
	port      int
	newServer func() *http.Server

	mu      sync.Mutex
	ln      net.Listener
	srv     *http.Server
	active  bool
	closing bool
}

func newIPv6ListenerManager(port int, newServer func() *http.Server) *ipv6ListenerManager {
	return &ipv6ListenerManager{
		port:      port,
		newServer: newServer,
	}
}

func listenIPv6Only(port int) (net.Listener, error) {
	lc := net.ListenConfig{
		Control: setIPv6OnlySocketOption,
	}
	return lc.Listen(context.Background(), "tcp6", fmt.Sprintf("[::]:%d", port))
}

// SetEnabled 热开启或热关闭 IPv6 TCP 监听（幂等）。
// 关闭时先同步释放监听端口，再异步优雅排空已建立连接，避免经由 IPv6 调用关闭接口时自死锁。
func (m *ipv6ListenerManager) SetEnabled(enabled bool) error {
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return errors.New("服务正在关闭，无法变更 IPv6 监听状态")
	}

	if enabled {
		if m.active {
			m.mu.Unlock()
			return nil
		}
		ln, err := listenIPv6Only(m.port)
		if err != nil {
			m.mu.Unlock()
			return fmt.Errorf("无法绑定 IPv6 端口 [::]:%d（请确认系统已启用 IPv6 且端口未被占用）：%w", m.port, err)
		}
		srv := m.newServer()
		m.ln = ln
		m.srv = srv
		m.active = true
		addr := ln.Addr().String()
		m.mu.Unlock()

		go func(localSrv *http.Server, localLn net.Listener) {
			err := localSrv.Serve(localLn)
			m.mu.Lock()
			stillCurrent := m.srv == localSrv
			if stillCurrent {
				m.srv = nil
				m.ln = nil
				m.active = false
			}
			m.mu.Unlock()
			if stillCurrent && err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("TCP IPv6 listener exited unexpectedly: %v", err)
			}
		}(srv, ln)

		logger.Info("TCP IPv6 listener enabled on %s (IPV6_V6ONLY=1)", addr)
		return nil
	}

	if !m.active {
		m.mu.Unlock()
		return nil
	}
	ln := m.ln
	srv := m.srv
	m.ln = nil
	m.srv = nil
	m.active = false
	if ln != nil {
		_ = ln.Close()
	}
	m.mu.Unlock()

	if srv != nil {
		go func(localSrv *http.Server) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := localSrv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("TCP IPv6 server graceful shutdown warning: %v", err)
			}
		}(srv)
	}

	logger.Info("TCP IPv6 listener disabled")
	return nil
}

// SyncFromDB 从数据库读取 listen_ipv6 配置并同步运行态监听。
// 启动或在线恢复换库后调用；开启失败仅记错并降级保留 IPv4，绝不阻断主服务运行。
func (m *ipv6ListenerManager) SyncFromDB() {
	val, err := model.GetConfig("listen_ipv6")
	enabled := err == nil && strings.TrimSpace(val) == "true"
	if serr := m.SetEnabled(enabled); serr != nil {
		logger.Error("Sync IPv6 listener (want=%v) failed, continuing with IPv4 only: %v", enabled, serr)
	}
}

// Shutdown 在进程优雅退出时同步排空 IPv6 HTTP 服务。
func (m *ipv6ListenerManager) Shutdown(ctx context.Context) {
	m.mu.Lock()
	m.closing = true
	srv := m.srv
	ln := m.ln
	m.srv = nil
	m.ln = nil
	m.active = false
	m.mu.Unlock()

	if srv != nil {
		if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("TCP IPv6 server shutdown error: %v", err)
		}
		return
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (m *ipv6ListenerManager) IsActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func (m *ipv6ListenerManager) Addr() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ln == nil {
		return ""
	}
	return m.ln.Addr().String()
}

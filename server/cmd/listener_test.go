package cmd

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stickynote/database"
	"stickynote/model"
)

func TestIPv6ListenerManagerHotToggleWithIPv4(t *testing.T) {
	// 启动独立 IPv4 监听，模拟生产常驻 tcp4 0.0.0.0:<port>
	v4Ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen tcp4: %v", err)
	}
	defer v4Ln.Close()

	port := v4Ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	})
	newSrv := func() *http.Server {
		return &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	}

	v4Srv := newSrv()
	go func() { _ = v4Srv.Serve(v4Ln) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = v4Srv.Shutdown(ctx)
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	checkHTTP := func(url string) error {
		resp, err := client.Get(url)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("status=%d", resp.StatusCode)
		}
		return nil
	}

	v4URL := fmt.Sprintf("http://127.0.0.1:%d/ping", port)
	v6URL := fmt.Sprintf("http://[::1]:%d/ping", port)

	if err := checkHTTP(v4URL); err != nil {
		t.Fatalf("IPv4 初始应可访问: %v", err)
	}

	mgr := newIPv6ListenerManager(port, newSrv)
	if mgr.IsActive() {
		t.Fatal("默认状态下 IPv6 监听应关闭")
	}

	// 尝试开启 IPv6；若宿主机内核禁用 IPv6 则跳过后续实连断言
	if err := mgr.SetEnabled(true); err != nil {
		t.Skipf("当前测试环境不支持 IPv6 监听，跳过实连校验: %v", err)
	}
	if !mgr.IsActive() || mgr.Addr() == "" {
		t.Fatal("开启后 IsActive 应为 true 且 Addr 非空")
	}
	// 幂等开启
	if err := mgr.SetEnabled(true); err != nil {
		t.Fatalf("重复开启应幂等成功: %v", err)
	}
	if err := checkHTTP(v6URL); err != nil {
		// 部分 Windows 开发机防火墙/TUN 会以 WSAEACCES 拦截本机 IPv6 环回出站连接；
		// 此场景下通过内核级端口占用探针（再次绑定 tcp6 必失败/关闭后必成功）验证监听实态。
		if !strings.Contains(err.Error(), "forbidden by its access permissions") && !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("开启后 IPv6 应可访问: %v", err)
		}
		t.Logf("环境拦截 IPv6 环回拨号，改用内核端口占用探针校验: %v", err)
	}
	if probeLn, perr := listenIPv6Only(port); perr == nil {
		_ = probeLn.Close()
		t.Fatal("IPv6 开启态下，重复绑定同一 tcp6 端口应当失败")
	}
	if err := checkHTTP(v4URL); err != nil {
		t.Fatalf("开启 IPv6 后 IPv4 应继续可访问: %v", err)
	}

	// 热关闭后：IPv6 应立即释放监听端口，IPv4 零中断
	if err := mgr.SetEnabled(false); err != nil {
		t.Fatalf("热关闭失败: %v", err)
	}
	if mgr.IsActive() {
		t.Fatal("关闭后 IsActive 应为 false")
	}
	if probeLn, perr := listenIPv6Only(port); perr != nil {
		t.Fatalf("关闭 IPv6 后端口应立即释放，可被重新绑定: %v", perr)
	} else {
		_ = probeLn.Close()
	}
	if err := checkHTTP(v6URL); err == nil {
		t.Fatal("关闭后 IPv6 不应继续接受连接")
	}
	if err := checkHTTP(v4URL); err != nil {
		t.Fatalf("关闭 IPv6 后 IPv4 必须保持可用: %v", err)
	}

	// 再次热开启，验证端口已干净释放不会报 address already in use
	if err := mgr.SetEnabled(true); err != nil {
		t.Fatalf("关闭后再次开启应成功: %v", err)
	}
	if err := checkHTTP(v6URL); err != nil {
		if !strings.Contains(err.Error(), "forbidden by its access permissions") && !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("再次开启后 IPv6 应可访问: %v", err)
		}
	}

	// 优雅退出后拒绝再开启
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	mgr.Shutdown(ctx)
	if mgr.IsActive() {
		t.Fatal("Shutdown 后 IsActive 应为 false")
	}
	if err := mgr.SetEnabled(true); err == nil {
		t.Fatal("Shutdown 后应拒绝再次开启")
	}
}

func TestIPv6ListenerManagerSyncFromDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sync_ipv6.db")
	if err := database.Init(dbPath, "99.0.0"); err != nil {
		t.Fatalf("db init: %v", err)
	}
	t.Cleanup(func() {
		if database.DB != nil {
			_ = database.DB.Close()
			database.DB = nil
		}
	})

	v4Ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen tcp4: %v", err)
	}
	defer v4Ln.Close()
	port := v4Ln.Addr().(*net.TCPAddr).Port

	mgr := newIPv6ListenerManager(port, func() *http.Server {
		return &http.Server{Handler: http.NewServeMux(), ReadHeaderTimeout: 2 * time.Second}
	})
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		mgr.Shutdown(ctx)
	}()

	// 默认种子为 false：SyncFromDB 不开启
	mgr.SyncFromDB()
	if mgr.IsActive() {
		t.Fatal("默认配置下 SyncFromDB 不应开启 IPv6")
	}

	// DB 改为 true 后同步开启（宿主机无 IPv6 时跳过激活断言）
	if err := model.SetConfig("listen_ipv6", "true"); err != nil {
		t.Fatal(err)
	}
	mgr.SyncFromDB()
	if !mgr.IsActive() {
		t.Skip("当前测试环境无可用 IPv6 栈，SyncFromDB 已安全降级")
	}

	// 改回 false 后同步关闭
	if err := model.SetConfig("listen_ipv6", "false"); err != nil {
		t.Fatal(err)
	}
	mgr.SyncFromDB()
	if mgr.IsActive() {
		t.Fatal("DB 切回 false 后 SyncFromDB 应关闭 IPv6")
	}
}

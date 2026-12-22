//go:build unix

package cmd

import "syscall"

// setIPv6OnlySocketOption 显式启用 IPV6_V6ONLY=1，确保 tcp6 [::]:port 与常驻 tcp4 0.0.0.0:port 严格隔离共存，
// 关闭 IPv6 监听时不影响 IPv4 连接，且避免 Linux 双栈套接字隐式暴露公网 IPv6。
func setIPv6OnlySocketOption(network, address string, c syscall.RawConn) error {
	var sockErr error
	if err := c.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_V6ONLY, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

//go:build windows

package cmd

import "syscall"

// setIPv6OnlySocketOption 在 Windows 上显式启用 IPV6_V6ONLY=1，与常驻 tcp4 0.0.0.0:port 独立共存。
func setIPv6OnlySocketOption(network, address string, c syscall.RawConn) error {
	var sockErr error
	if err := c.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IPV6, syscall.IPV6_V6ONLY, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

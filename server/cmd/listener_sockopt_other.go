//go:build !unix && !windows

package cmd

import "syscall"

func setIPv6OnlySocketOption(network, address string, c syscall.RawConn) error {
	return nil
}

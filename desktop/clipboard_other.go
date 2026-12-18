//go:build !windows

package main

func readNativeClipboard(maxBytes int64) (*nativeClipboardData, error) {
	return nil, nil
}

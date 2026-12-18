package main

import (
	"errors"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// clipboardGetText 可注入：生产 = Wails 原生读取系统剪贴板文本；测试可替身。
var clipboardGetText = wailsRuntime.ClipboardGetText

// ReadClipboardText v2.7.4：供 Windows 桌面端编辑器自绘右键菜单「粘贴为纯文本」调用，
// 绕开 WebView2 中 navigator.clipboard.readText() 受安全上下文/权限限制的问题。
func (l *LocalService) ReadClipboardText() (string, error) {
	if l.ctx == nil {
		return "", errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	return clipboardGetText(l.ctx)
}

package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadClipboardText_NotReady(t *testing.T) {
	svc := &LocalService{}
	_, err := svc.ReadClipboardText()
	if err == nil {
		t.Fatal("expected error when ctx is nil")
	}
}

func TestReadClipboardText_SuccessAndError(t *testing.T) {
	orig := clipboardGetText
	t.Cleanup(func() { clipboardGetText = orig })

	svc := &LocalService{ctx: context.Background()}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "hello clipboard", nil
	}
	got, err := svc.ReadClipboardText()
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != "hello clipboard" {
		t.Fatalf("want 'hello clipboard', got %q", got)
	}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "", errors.New("clip unavailable")
	}
	if _, err := svc.ReadClipboardText(); err == nil {
		t.Fatal("expected error from clipboard provider")
	}
}

func makeDesktopAnimGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2.SetColorIndex(0, 0, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{8, 8}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadClipboardPayload_FilesAndFallback(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	origText := clipboardGetText
	origNative := clipboardGetNative
	t.Cleanup(func() {
		clipboardGetText = origText
		clipboardGetNative = origNative
	})

	dir := t.TempDir()
	gifBytes := makeDesktopAnimGIF(t)
	gifPath := filepath.Join(dir, "anim.gif")
	txtPath := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(gifPath, gifBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("not image"), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. CF_HDROP 混合合法 GIF 与非图片 .txt：仅上传合法 GIF，.txt 被安全跳过
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{FilePaths: []string{gifPath, txtPath}}, nil
	}
	res, err := ls.ReadClipboardPayload()
	if err != nil {
		t.Fatalf("ReadClipboardPayload files: %v", err)
	}
	if res.Kind != "images" || len(res.URLs) != 1 || !strings.HasSuffix(res.URLs[0], ".gif") || res.SkippedFiles != 1 {
		t.Fatalf("unexpected files payload: %+v", res)
	}
	// 验证落盘字节与原动图完全一致
	stored, err := os.ReadFile(filepath.Join(ls.uploader.Dir, filepath.Base(res.URLs[0])))
	if err != nil || !bytes.Equal(stored, gifBytes) {
		t.Fatalf("stored gif mismatch: err=%v len=%d", err, len(stored))
	}

	// 2. 原生字节流 GIF
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{ImageName: "clipboard.gif", ImageData: gifBytes}, nil
	}
	res2, err := ls.ReadClipboardPayload()
	if err != nil || res2.Kind != "images" || len(res2.URLs) != 1 {
		t.Fatalf("unexpected raw image payload: %+v err=%v", res2, err)
	}

	// 3. 回退到纯文本
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) { return nil, nil }
	clipboardGetText = func(_ context.Context) (string, error) { return "剪贴板文字", nil }
	res3, err := ls.ReadClipboardPayload()
	if err != nil || res3.Kind != "text" || res3.Text != "剪贴板文字" {
		t.Fatalf("unexpected text fallback payload: %+v err=%v", res3, err)
	}
}

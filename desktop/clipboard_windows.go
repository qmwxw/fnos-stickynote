//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"stickynote/app"
)

const (
	cfDIB   = 8
	cfHDROP = 15
)

var (
	cbUser32          = windows.NewLazySystemDLL("user32.dll")
	cbKernel32        = windows.NewLazySystemDLL("kernel32.dll")
	cbShell32         = windows.NewLazySystemDLL("shell32.dll")
	procOpenCB        = cbUser32.NewProc("OpenClipboard")
	procCloseCB       = cbUser32.NewProc("CloseClipboard")
	procIsFmtAvail    = cbUser32.NewProc("IsClipboardFormatAvailable")
	procGetCBData     = cbUser32.NewProc("GetClipboardData")
	procRegCBFmtW     = cbUser32.NewProc("RegisterClipboardFormatW")
	procGlobalLock    = cbKernel32.NewProc("GlobalLock")
	procGlobalUnlock  = cbKernel32.NewProc("GlobalUnlock")
	procGlobalSize    = cbKernel32.NewProc("GlobalSize")
	procRtlMoveMemory = cbKernel32.NewProc("RtlMoveMemory")
	procDragQueryFile = cbShell32.NewProc("DragQueryFileW")
)

func registerClipFormat(name string) uintptr {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	r, _, _ := procRegCBFmtW.Call(uintptr(unsafe.Pointer(p)))
	return r
}

func readClipGlobalBytes(fmtID uintptr, maxBytes int64) []byte {
	if fmtID == 0 {
		return nil
	}
	avail, _, _ := procIsFmtAvail.Call(fmtID)
	if avail == 0 {
		return nil
	}
	hMem, _, _ := procGetCBData.Call(fmtID)
	if hMem == 0 {
		return nil
	}
	sz, _, _ := procGlobalSize.Call(hMem)
	if sz == 0 || int64(sz) > maxBytes {
		return nil
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(hMem)
	out := make([]byte, sz)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&out[0])), ptr, sz)
	return out
}

func readNativeClipboard(maxBytes int64) (*nativeClipboardData, error) {
	opened, _, _ := procOpenCB.Call(0)
	if opened == 0 {
		return nil, nil
	}
	defer procCloseCB.Call()

	// 1. 优先读取 CF_HDROP（Windows 资源管理器复制的 .gif/.webp/.png 等文件）
	if avail, _, _ := procIsFmtAvail.Call(cfHDROP); avail != 0 {
		if hDrop, _, _ := procGetCBData.Call(cfHDROP); hDrop != 0 {
			cnt, _, _ := procDragQueryFile.Call(hDrop, 0xFFFFFFFF, 0, 0)
			if cnt > 0 {
				n := int(cnt)
				if n > maxClipboardFiles+1 {
					n = maxClipboardFiles + 1
				}
				paths := make([]string, 0, n)
				for i := 0; i < n; i++ {
					need, _, _ := procDragQueryFile.Call(hDrop, uintptr(i), 0, 0)
					if need == 0 || need > 32768 {
						continue
					}
					buf := make([]uint16, need+1)
					procDragQueryFile.Call(hDrop, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), need+1)
					paths = append(paths, syscall.UTF16ToString(buf))
				}
				if len(paths) > 0 {
					return &nativeClipboardData{FilePaths: paths}, nil
				}
			}
		}
	}

	// 2. 次优读取注册格式中的原始 GIF / WebP / PNG 字节流
	for _, cand := range []struct {
		fmtName string
		ext     string
	}{
		{"GIF", ".gif"},
		{"image/gif", ".gif"},
		{"image/webp", ".webp"},
		{"PNG", ".png"},
		{"image/png", ".png"},
	} {
		if data := readClipGlobalBytes(registerClipFormat(cand.fmtName), maxBytes); len(data) > 0 {
			return &nativeClipboardData{ImageName: "clipboard" + cand.ext, ImageData: data}, nil
		}
	}

	// 3. 兜底读取 CF_DIB 位图（系统截图/画图复制）并编码为标准 PNG
	if dib := readClipGlobalBytes(cfDIB, maxBytes); len(dib) >= 40 {
		if pngData := dibToPNG(dib); len(pngData) > 0 {
			return &nativeClipboardData{ImageName: "clipboard.png", ImageData: pngData}, nil
		}
	}
	return nil, nil
}

// dibToPNG 将常见 24/32 位无压缩 CF_DIB 转码为 PNG（仅接受受控分辨率，防 OOM）。
func dibToPNG(dib []byte) []byte {
	hdrSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	if hdrSize < 40 || hdrSize > len(dib) {
		return nil
	}
	width := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bitCount := binary.LittleEndian.Uint16(dib[14:16])
	compression := binary.LittleEndian.Uint32(dib[16:20])

	topDown := rawHeight < 0
	height := rawHeight
	if height < 0 {
		height = -height
	}
	if width <= 0 || height <= 0 || width > app.MaxImageDimension || height > app.MaxImageDimension || int64(width)*int64(height) > app.MaxImagePixels {
		return nil
	}
	if (bitCount != 24 && bitCount != 32) || (compression != 0 && compression != 3) {
		return nil
	}
	pixelOffset := hdrSize
	if compression == 3 && hdrSize == 40 {
		pixelOffset += 12 // BI_BITFIELDS 3 个 DWORD 掩码
	}
	stride := ((width*int(bitCount) + 31) / 32) * 4
	if pixelOffset+stride*height > len(dib) {
		return nil
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	bpp := int(bitCount) / 8
	for y := 0; y < height; y++ {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		rowOff := pixelOffset + srcY*stride
		for x := 0; x < width; x++ {
			off := rowOff + x*bpp
			b := dib[off]
			g := dib[off+1]
			r := dib[off+2]
			a := byte(255)
			if bpp == 4 {
				// 某些 Windows 截图程序在 32bpp CF_DIB 中将 alpha 字节留 0，非零才使用
				if dib[off+3] != 0 {
					a = dib[off+3]
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}

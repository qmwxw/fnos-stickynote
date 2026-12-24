package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
)

const (
	// MaxImageDimension 单图宽高上限（防超高分辨率像素解压炸弹导致客户端 OOM 崩溃）。
	MaxImageDimension = 8192
	// MaxImagePixels 单图总像素上限（约 4000 万像素）。
	MaxImagePixels int64 = 40_000_000
	// maxWebPHeaderScan WebP 解析器跳过未知 chunk 的最大扫描字节，防止恶意畸形流消耗 CPU/IO。
	maxWebPHeaderScan int64 = 2 << 20
)

var (
	// ErrImageTooLargeDim 图片分辨率超限（像素炸弹防护）。
	ErrImageTooLargeDim = errors.New("image dimensions exceed limit")
	// ErrImageCorrupt 图片文件头损坏或无法解析尺寸。
	ErrImageCorrupt = errors.New("corrupt or invalid image header")
)

// AllowedUploadExts 全仓统一的图片扩展名 → 期望 MIME 白名单。
// 供 app/upload_service、handler/upload 与 sync/upload 共用，消除多处漂移。
var AllowedUploadExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".apng": "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
}

// ValidateImageBytes 对内存中的完整图片字节执行扩展名、magic number 与零重编码尺寸头校验。
func ValidateImageBytes(ext string, data []byte) (string, error) {
	return ValidateImageStream(ext, bytes.NewReader(data))
}

// ValidateImageStream 对图片流执行扩展名、magic number 交叉嗅探与轻量 DecodeConfig 头校验。
// 不做像素解码与重编码，100% 保留 GIF / 动态 WebP / APNG 动画帧，同时拦截伪装文件、截断文件与像素炸弹。
func ValidateImageStream(ext string, r io.Reader) (string, error) {
	wantMIME, ok := AllowedUploadExts[strings.ToLower(ext)]
	if !ok {
		return "", ErrFileTypeRejected
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", ErrImageCorrupt
	}
	if n == 0 {
		return "", ErrFileTypeRejected
	}
	if gotMIME := http.DetectContentType(head[:n]); gotMIME != wantMIME {
		return "", ErrFileTypeRejected
	}

	fullR := io.MultiReader(bytes.NewReader(head[:n]), r)
	var w, h int
	switch wantMIME {
	case "image/jpeg":
		cfg, derr := jpeg.DecodeConfig(fullR)
		if derr != nil {
			return "", ErrImageCorrupt
		}
		w, h = cfg.Width, cfg.Height
	case "image/png":
		cfg, derr := png.DecodeConfig(fullR)
		if derr != nil {
			return "", ErrImageCorrupt
		}
		w, h = cfg.Width, cfg.Height
	case "image/gif":
		cfg, derr := gif.DecodeConfig(fullR)
		if derr != nil {
			return "", ErrImageCorrupt
		}
		w, h = cfg.Width, cfg.Height
	case "image/webp":
		var derr error
		w, h, derr = decodeWebPConfig(fullR)
		if derr != nil {
			return "", ErrImageCorrupt
		}
	default:
		return "", ErrFileTypeRejected
	}

	if w <= 0 || h <= 0 {
		return "", ErrImageCorrupt
	}
	if w > MaxImageDimension || h > MaxImageDimension || int64(w)*int64(h) > MaxImagePixels {
		return "", ErrImageTooLargeDim
	}
	return wantMIME, nil
}

// decodeWebPConfig 零依赖纯 Go WebP 尺寸头解析，覆盖 VP8（有损）、VP8L（无损）与 VP8X（扩展/动图）。
func decodeWebPConfig(r io.Reader) (int, int, error) {
	lr := io.LimitReader(r, maxWebPHeaderScan)
	var riff [12]byte
	if _, err := io.ReadFull(lr, riff[:]); err != nil {
		return 0, 0, err
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WEBP" {
		return 0, 0, ErrImageCorrupt
	}

	for {
		var hdr [8]byte
		if _, err := io.ReadFull(lr, hdr[:]); err != nil {
			return 0, 0, ErrImageCorrupt
		}
		fourCC := string(hdr[0:4])
		size := int64(binary.LittleEndian.Uint32(hdr[4:8]))
		padded := size + (size & 1)

		switch fourCC {
		case "VP8X":
			if size < 10 {
				return 0, 0, ErrImageCorrupt
			}
			var buf [10]byte
			if _, err := io.ReadFull(lr, buf[:]); err != nil {
				return 0, 0, ErrImageCorrupt
			}
			w := (int(buf[4]) | int(buf[5])<<8 | int(buf[6])<<16) + 1
			h := (int(buf[7]) | int(buf[8])<<8 | int(buf[9])<<16) + 1
			return w, h, nil
		case "VP8 ":
			if size < 10 {
				return 0, 0, ErrImageCorrupt
			}
			var buf [10]byte
			if _, err := io.ReadFull(lr, buf[:]); err != nil {
				return 0, 0, ErrImageCorrupt
			}
			// 仅关键帧（bit 0 == 0）且携带 0x9d 0x01 0x2a 起始码
			if buf[0]&1 != 0 || buf[3] != 0x9d || buf[4] != 0x01 || buf[5] != 0x2a {
				return 0, 0, ErrImageCorrupt
			}
			w := int(binary.LittleEndian.Uint16(buf[6:8]) & 0x3fff)
			h := int(binary.LittleEndian.Uint16(buf[8:10]) & 0x3fff)
			return w, h, nil
		case "VP8L":
			if size < 5 {
				return 0, 0, ErrImageCorrupt
			}
			var buf [5]byte
			if _, err := io.ReadFull(lr, buf[:]); err != nil {
				return 0, 0, ErrImageCorrupt
			}
			if buf[0] != 0x2f {
				return 0, 0, ErrImageCorrupt
			}
			bits := binary.LittleEndian.Uint32(buf[1:5])
			w := int(bits&0x3fff) + 1
			h := int((bits>>14)&0x3fff) + 1
			return w, h, nil
		default:
			if padded < 0 {
				return 0, 0, ErrImageCorrupt
			}
			if _, err := io.CopyN(io.Discard, lr, padded); err != nil {
				return 0, 0, ErrImageCorrupt
			}
		}
	}
}

// AllowedAttachmentExts contains non-executable document, media and source-text formats.
// HTML/SVG/JS/CSS are deliberately excluded because they can execute in a same-origin context.
var AllowedAttachmentExts = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".key": true,
	".zip": true, ".7z": true, ".rar": true, ".txt": true, ".md": true, ".csv": true, ".json": true,
	".log": true, ".xml": true, ".yaml": true, ".yml": true, ".ini": true, ".conf": true, ".toml": true,
	".sql": true, ".py": true, ".go": true, ".java": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true,
	".cs": true, ".rb": true, ".rs": true, ".php": true, ".ts": true, ".tsx": true, ".jsx": true,
	".sh": true, ".bat": true, ".ps1": true,
	".mp3": true, ".wav": true, ".mp4": true, ".mov": true, ".m4a": true, ".webm": true,
}

// AttachmentMIME returns the canonical MIME type stored for generic attachments.
func AttachmentMIME(ext string) string {
	ext = strings.ToLower(ext)
	if mime, ok := AllowedUploadExts[ext]; ok {
		return mime
	}
	if mime := mimeByExt[ext]; mime != "" {
		return mime
	}
	return "application/octet-stream"
}

var mimeByExt = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".zip":  "application/zip", ".7z": "application/x-7z-compressed", ".rar": "application/vnd.rar",
	".txt": "text/plain; charset=utf-8", ".md": "text/markdown; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".json": "application/json; charset=utf-8",
	".log": "text/plain; charset=utf-8", ".xml": "application/xml; charset=utf-8",
	".yaml": "application/yaml; charset=utf-8", ".yml": "application/yaml; charset=utf-8",
	".ini": "text/plain; charset=utf-8", ".conf": "text/plain; charset=utf-8",
	".toml": "application/toml; charset=utf-8", ".sql": "text/plain; charset=utf-8",
	".py": "text/x-python; charset=utf-8", ".go": "text/x-go; charset=utf-8",
	".java": "text/x-java; charset=utf-8", ".c": "text/x-c; charset=utf-8",
	".h": "text/x-c; charset=utf-8", ".cpp": "text/x-c++; charset=utf-8",
	".hpp": "text/x-c++; charset=utf-8", ".cs": "text/x-csharp; charset=utf-8",
	".rb": "text/x-ruby; charset=utf-8", ".rs": "text/x-rust; charset=utf-8",
	".php": "text/x-php; charset=utf-8", ".ts": "text/plain; charset=utf-8",
	".tsx": "text/plain; charset=utf-8", ".jsx": "text/plain; charset=utf-8",
	".sh": "text/x-shellscript; charset=utf-8", ".bat": "text/plain; charset=utf-8",
	".ps1": "text/plain; charset=utf-8",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".mp4": "video/mp4",
	".mov": "video/quicktime", ".m4a": "audio/mp4", ".webm": "video/webm",
}

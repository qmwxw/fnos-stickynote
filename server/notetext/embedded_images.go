package notetext

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
)

const (
	// MaxEmbeddedImagesPerImport 单篇导入文档最多提取的内嵌 Base64 图片数（防 DoS 放大）。
	MaxEmbeddedImagesPerImport = 150
	// MaxEmbeddedImageBytes 单张内嵌图片解码后的硬上限（30MB，对齐默认 UPLOAD_MAX_MB）。
	MaxEmbeddedImageBytes = 30 << 20
)

// EmbeddedImageSaver 宿主提供的图片落盘回调（服务端走 handler 校验+配额落盘；桌面走 UploadBytes）。
// 返回前端引用 URL（如 /uploads/<uuid>.gif）与受控文件名（用于建笔记失败时事务回滚）。
type EmbeddedImageSaver func(ext string, data []byte) (url string, filename string, err error)

// ConvertResult 带内嵌图片提取结果的导入转换产出。
type ConvertResult struct {
	Title         string
	HTML          string
	SavedFiles    []string
	SavedImages   int
	SkippedImages int
}

var (
	imgTagRe      = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	imgSrcAttrRe  = regexp.MustCompile(`(?is)(\bsrc\s*=\s*)(?:"([^"]*)"|'([^']*)')`)
	dataImgMimeTo = map[string]string{
		"image/png":  ".png",
		"image/apng": ".apng",
		"image/jpeg": ".jpg",
		"image/jpg":  ".jpg",
		"image/gif":  ".gif",
		"image/webp": ".webp",
	}
)

// extractEmbeddedImages 在白名单消毒前扫描 HTML 中的 <img src="data:image/...;base64,...">，
// 解码后回调 saver 落盘为 /uploads/<uuid>.<ext> 并原位替换 src。
// 同一文档内字节完全相同的图片按 SHA256 去重，仅落盘一次；损坏/超限/不支持的图片安全跳过，
// 交由后续 Content() 白名单统一剥除。
func extractEmbeddedImages(rawHTML string, saver EmbeddedImageSaver) (outHTML string, savedFiles []string, savedCount, skippedCount int) {
	if saver == nil || !strings.Contains(strings.ToLower(rawHTML), "data:image/") {
		return rawHTML, nil, 0, 0
	}
	type dedupKey struct {
		ext string
		sum [32]byte
	}
	dedup := make(map[dedupKey]string)
	processed := 0

	outHTML = imgTagRe.ReplaceAllStringFunc(rawHTML, func(tag string) string {
		loc := imgSrcAttrRe.FindStringSubmatchIndex(tag)
		if loc == nil {
			return tag
		}
		// group 1: "src=", group 2: double-quoted value, group 3: single-quoted value
		var srcVal string
		if loc[4] >= 0 {
			srcVal = tag[loc[4]:loc[5]]
		} else if loc[6] >= 0 {
			srcVal = tag[loc[6]:loc[7]]
		}
		trimmed := strings.TrimSpace(srcVal)
		lower := strings.ToLower(trimmed)
		if !strings.HasPrefix(lower, "data:image/") {
			return tag
		}
		semiIdx := strings.Index(lower, ";base64,")
		if semiIdx < 0 {
			skippedCount++
			return tag
		}
		mime := strings.TrimSpace(lower[len("data:"):semiIdx])
		ext, ok := dataImgMimeTo[mime]
		if !ok {
			skippedCount++
			return tag
		}
		if processed >= MaxEmbeddedImagesPerImport {
			skippedCount++
			return tag
		}
		processed++

		b64Raw := trimmed[semiIdx+len(";base64,"):]
		b64Clean := stripASCIIWhitespace(b64Raw)
		if b64Clean == "" {
			skippedCount++
			return tag
		}
		// 解码前预估体积，超限直接拒绝避免内存放大 DoS。
		if base64.StdEncoding.DecodedLen(len(b64Clean)) > MaxEmbeddedImageBytes {
			skippedCount++
			return tag
		}
		decoded, err := base64.StdEncoding.DecodeString(b64Clean)
		if err != nil {
			// 兼容省略尾部 '=' 的无填充 base64
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64Clean, "="))
		}
		if err != nil || len(decoded) == 0 || len(decoded) > MaxEmbeddedImageBytes {
			skippedCount++
			return tag
		}

		dk := dedupKey{ext: ext, sum: sha256.Sum256(decoded)}
		uploadURL, hit := dedup[dk]
		if !hit {
			u, fname, serr := saver(ext, decoded)
			if serr != nil || !strings.HasPrefix(u, "/uploads/") {
				skippedCount++
				return tag
			}
			uploadURL = u
			dedup[dk] = uploadURL
			if fname != "" {
				savedFiles = append(savedFiles, fname)
			}
		}
		savedCount++
		prefix := tag[:loc[0]]
		attrPrefix := tag[loc[2]:loc[3]]
		suffix := tag[loc[1]:]
		return prefix + attrPrefix + `"` + uploadURL + `"` + suffix
	})

	return outHTML, savedFiles, savedCount, skippedCount
}

func stripASCIIWhitespace(s string) string {
	if !strings.ContainsAny(s, " \t\r\n") {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
			continue
		default:
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}

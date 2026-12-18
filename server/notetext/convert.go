package notetext

import (
	"errors"
	"strings"
)

// ErrUnsupportedExt 扩展名不在导入白名单（.md/.txt/.html/.htm）内。
var ErrUnsupportedExt = errors.New("notetext: unsupported file extension")

// MaxTitleRunes 标题最大字符数（与 POST/PUT /notes 的 sanitizeNoteTitle 截断口径一致）。
const MaxTitleRunes = 200

// FallbackTitle 标题为空时的兜底标题。
const FallbackTitle = "未命名"

// SizeLimitForConfig 按【单篇笔记上限】配置换算导入文件硬上限（字节）。
//
// v21.55 口径（在线导入原实现）：跟随 max_note_content_kb（0=不限）。
// 导入文件内容 ≈ 笔记内容大小（无 JSON 转义余量），故 X>0 直接用 X 字节；
// X=0 → 100MB 兜底（与业务硬上限一致）。范围收敛到 [16MB, 128MB]（v21.90 N-04）。
//
// 下沉理由：服务端与桌面离线导入必须用同一个上限，否则同一份文件在线能导、离线报错。
func SizeLimitForConfig(maxNoteContentKB int) int64 {
	const (
		defaultLimit = 100 << 20
		minLimit     = 16 << 20
		maxLimit     = 128 << 20
	)
	if maxNoteContentKB <= 0 {
		return defaultLimit
	}
	limit := int64(maxNoteContentKB) * 1024
	if limit < minLimit {
		return minLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

// Convert 把「文件名 + 原始字节」转成可入库的 (标题, 已消毒 HTML 内容)。
// 不做内嵌 Base64 图片解包（无落盘宿主时兼容旧调用与纯逻辑单测）。
func Convert(filename string, raw []byte) (title string, htmlContent string, err error) {
	res, err := ConvertWithImages(filename, raw, nil)
	if err != nil {
		return "", "", err
	}
	return res.Title, res.HTML, nil
}

// ConvertWithImages 把「文件名 + 原始字节」转成可入库内容；当提供 saver 时，
// 在 HTML 白名单消毒前自动提取 Markdown/HTML 内嵌的 data:image/...;base64,... 图片
// （含静图与 GIF/WebP/APNG 动图）并交由宿主落盘为 /uploads/<uuid>.<ext>。
func ConvertWithImages(filename string, raw []byte, saver EmbeddedImageSaver) (ConvertResult, error) {
	ext := ExtOf(filename)
	if !AllowedExt(ext) {
		return ConvertResult{}, ErrUnsupportedExt
	}

	text := string(raw)

	// v21.90 P0（M-02 审计核对）：导入标题与创建路径（note.go sanitizeNoteTitle）对齐——
	// 此前 Markdown 首个 # 标题 / 原始文件名未经消毒直接入库，绕过 v21.79 标题 XSS 修复；
	// 且标题不受 max=200 约束。现补消毒 + 200 字符截断。
	title := Title(ExtractTitle(text, filename))
	if strings.TrimSpace(title) == "" {
		title = Title(FallbackTitle)
	}
	if runes := []rune(title); len(runes) > MaxTitleRunes {
		title = string(runes[:MaxTitleRunes])
	}

	res := ConvertResult{Title: title}
	switch ext {
	case ".md":
		rawHTML := MarkdownToHTML(text)
		rawHTML, res.SavedFiles, res.SavedImages, res.SkippedImages = extractEmbeddedImages(rawHTML, saver)
		res.HTML = Content(rawHTML)
	case ".txt":
		res.HTML = TextToHTML(text) // EscapeHTML 已转义，安全
	default: // .html / .htm
		rawHTML, savedFiles, savedCnt, skippedCnt := extractEmbeddedImages(text, saver)
		res.SavedFiles = savedFiles
		res.SavedImages = savedCnt
		res.SkippedImages = skippedCnt
		res.HTML = Content(rawHTML) // 复用站内统一策略
	}
	return res, nil
}

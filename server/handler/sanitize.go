package handler

import (
	"github.com/microcosm-cc/bluemonday"

	"stickynote/notetext"
)

// 笔记内容/标题消毒策略实现位于零 gin 依赖的 `stickynote/notetext` 包，
// 供 handler 在线导入与导出等路径复用。本文件保留同名薄封装，
// 既有调用点、单测断言与语义保持不变。

// buildNoteContentPolicy 保留原签名供既有单测与调用点使用；实现见 notetext.BuildContentPolicy。
//   - allowExternalImg=false（在役）：img src 仅 /uploads/
//   - allowExternalImg=true（仅测试口径）：img src 不限
func buildNoteContentPolicy(allowExternalImg bool) *bluemonday.Policy {
	return notetext.BuildContentPolicy(allowExternalImg)
}

// sanitizeNoteContent 按白名单消毒笔记 HTML 内容，入库前调用。
func sanitizeNoteContent(content string) string {
	return notetext.Content(content)
}

// sanitizeNoteTitle 消毒笔记标题（v21.105 口径：仅剥离控制字符，保持原文，不做实体转义）。
func sanitizeNoteTitle(title string) string {
	return notetext.Title(title)
}

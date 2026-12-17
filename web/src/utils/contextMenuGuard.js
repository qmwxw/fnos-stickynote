/**
 * contextMenuGuard.js —— v2.7.3-3 全局浏览器原生右键菜单守卫（方案 A，Web + Windows 桌面统一生效）。
 *
 * 设计原则：
 * - 在冒泡阶段拦截浏览器默认右键菜单（不 stopPropagation），确保应用内自绘右键菜单
 *   （文件夹、标签、笔记、用户、表格）与外部右键收起（capture 阶段）完全零冲突；
 * - 仅对 4 类必要内容操作场景放行原生右键菜单（复制/粘贴/复制图片/图片另存为）：
 *   1. 可输入文本的原生表单控件（<input> / <textarea>）；
 *   2. 富文本编辑器（contenteditable）内的非表格区域（表格内文字/空白由自绘 TableContextMenu 接管）；
 *   3. 笔记正文与全屏大图预览中的内容图片（常规预览/编辑内预览/编辑态含表格内插图/大图查看器主图/分享页/历史预览）；
 *   4. 当前存在非空划词选区且右键目标命中该选区（方便阅读态/分享页/代码块右键复制）。
 */

const NOTE_IMAGE_CONTAINER_SELECTOR = [
  '.view-content',
  '.note-preview-content',
  '.ProseMirror',
  '.share-content',
  '.history-preview-content'
].join(', ')

const NON_TEXT_INPUT_TYPES = new Set([
  'button',
  'submit',
  'reset',
  'checkbox',
  'radio',
  'file',
  'range',
  'color',
  'image',
  'hidden'
])

function resolveElement(target) {
  if (!target) return null
  if (target.nodeType === 1) return target
  return target.parentElement || null
}

function isEditableFormControl(el) {
  if (!el) return false
  const tag = (el.tagName || '').toUpperCase()
  if (tag === 'TEXTAREA') return !el.disabled
  if (tag === 'INPUT') {
    if (el.disabled) return false
    const type = (el.getAttribute?.('type') || el.type || 'text').toLowerCase()
    return !NON_TEXT_INPUT_TYPES.has(type)
  }
  return false
}

function isNoteImageTarget(el) {
  if (!el || (el.tagName || '').toUpperCase() !== 'IMG') return false
  if (typeof el.closest !== 'function') return false
  // 全屏图片查看器（NoteImagePreview）主图放行原生右键（复制图片/图片另存为），遮罩/按钮/缩略图区仍屏蔽
  if (el.classList?.contains('iv-img') && el.closest('.image-viewer')) return true
  // 笔记预览/编辑内预览/编辑态（含表格内插图）/分享页/历史版本预览正文中的图片放行原生右键；
  // 侧边栏与顶栏应用 Logo 图标不在此容器内，继续屏蔽浏览器右键。
  return Boolean(el.closest(NOTE_IMAGE_CONTAINER_SELECTOR))
}

function isEditableRichTextNonTable(el) {
  if (!el || typeof el.closest !== 'function') return false
  const editableRoot = el.closest('[contenteditable="true"], [contenteditable=""], .ProseMirror')
  if (!editableRoot) return false
  if (editableRoot.getAttribute?.('contenteditable') === 'false') return false
  // 表格单元格内由自绘 TableContextMenu 接管，不放行浏览器原生菜单
  if (el.closest('td, th, table')) return false
  return true
}

function isRightClickOnTextSelection(target, win) {
  const getSelection = win?.getSelection || (typeof window !== 'undefined' ? window.getSelection : null)
  if (typeof getSelection !== 'function') return false
  const sel = getSelection.call(win || window)
  if (!sel || sel.isCollapsed) return false
  if (!String(sel.toString() || '').trim()) return false
  if (typeof sel.containsNode === 'function' && target) {
    try {
      return sel.containsNode(target, true)
    } catch {
      return false
    }
  }
  return true
}

export function shouldAllowNativeContextMenu(event, win = typeof window !== 'undefined' ? window : null) {
  if (!event || event.defaultPrevented) return false
  const el = resolveElement(event.target)
  if (el && typeof el.closest === 'function' && el.closest('.sn-ctx-menu')) {
    return false
  }
  if (isEditableFormControl(el)) return true
  if (isNoteImageTarget(el)) return true
  if (isEditableRichTextNonTable(el)) return true
  if (isRightClickOnTextSelection(event.target, win)) return true
  return false
}

export function installContextMenuGuard(doc = typeof document !== 'undefined' ? document : null, win = typeof window !== 'undefined' ? window : null) {
  if (!doc || typeof doc.addEventListener !== 'function') return () => {}
  const onContextMenu = (event) => {
    if (event.defaultPrevented) return
    if (!shouldAllowNativeContextMenu(event, win)) {
      event.preventDefault()
    }
  }
  doc.addEventListener('contextmenu', onContextMenu, false)
  return () => {
    doc.removeEventListener('contextmenu', onContextMenu, false)
  }
}

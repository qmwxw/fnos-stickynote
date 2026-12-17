/**
 * contextMenuGuard.js —— v2.7.3-3 全局浏览器原生右键菜单守卫（方案 A，Web + Windows 桌面统一生效）。
 *
 * 设计原则：
 * - 在冒泡阶段拦截浏览器默认右键菜单（不 stopPropagation），确保应用内自绘右键菜单
 *   （文件夹、标签、笔记、用户、表格）与外部右键收起（capture 阶段）完全零冲突；
 * - 仅对 3 类必要文本操作场景放行原生右键菜单（复制/粘贴）：
 *   1. 可输入文本的原生表单控件（<input> / <textarea>）；
 *   2. 富文本编辑器（contenteditable）内的非表格区域（表格内继续由自绘 TableContextMenu 接管）；
 *   3. 当前存在非空划词选区且右键目标命中该选区（方便阅读态/分享页/代码块右键复制）。
 */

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

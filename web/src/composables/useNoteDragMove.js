import { reactive } from 'vue'
import { useFolderStore } from '@/stores/folder'

/**
 * useNoteDragMove — v2.7.2 PC 端笔记长按拖拽至左侧文件夹移动控制器（跨路由视图共享）。
 *
 * 采用 Mouse/Pointer 长按（200ms）+ 轻量标题浮标，避免原生 HTML5 DnD 在 Windows WebView2 下
 * 的闪烁、整卡残影及无法定时展开折叠父文件夹的问题。
 */
const HOLD_MS = 200
const CANCEL_MOVE_PX = 6
const AUTO_EXPAND_MS = 500

export const noteDragState = reactive({
  active: false,
  note: null,
  x: 0,
  y: 0,
  overFolderId: null, // 'default' | number | null
  overFolderGroup: false
})

let holdTimer = null
let expandTimer = null
let expandTargetKey = null
let pending = null
let activeOnDrop = null
let activeOnExpandGroup = null
let suppressNextClick = false
let suppressClickTimer = null

const INTERACTIVE_SELECTOR = 'button, a, input, textarea, select, .note-actions, .el-button'

function clearHoldTimer() {
  if (holdTimer) {
    clearTimeout(holdTimer)
    holdTimer = null
  }
}

function clearExpandTimer() {
  if (expandTimer) {
    clearTimeout(expandTimer)
    expandTimer = null
  }
  expandTargetKey = null
}

function scheduleSuppressClickReset() {
  if (suppressClickTimer) clearTimeout(suppressClickTimer)
  suppressClickTimer = setTimeout(() => {
    suppressNextClick = false
    suppressClickTimer = null
  }, 80)
}

function onCaptureClick(e) {
  if (!suppressNextClick) return
  suppressNextClick = false
  if (suppressClickTimer) {
    clearTimeout(suppressClickTimer)
    suppressClickTimer = null
  }
  e.preventDefault()
  e.stopPropagation()
}

function hitTestTarget(clientX, clientY) {
  if (typeof document === 'undefined' || typeof document.elementFromPoint !== 'function') {
    return { folderId: null, folderGroup: false }
  }
  const el = document.elementFromPoint(clientX, clientY)
  if (!el) return { folderId: null, folderGroup: false }
  const folderEl = el.closest('[data-drop-folder-id]')
  if (folderEl) {
    const raw = folderEl.getAttribute('data-drop-folder-id')
    if (raw === 'default') return { folderId: 'default', folderGroup: false }
    const num = Number(raw)
    if (Number.isFinite(num) && num > 0) return { folderId: num, folderGroup: false }
  }
  const groupEl = el.closest('[data-drop-folder-group]')
  if (groupEl) {
    return { folderId: null, folderGroup: true }
  }
  return { folderId: null, folderGroup: false }
}

function scheduleAutoExpand(folderId, folderGroup) {
  const key = folderGroup ? '__group__' : (typeof folderId === 'number' ? String(folderId) : null)
  if (!key) {
    clearExpandTimer()
    return
  }
  if (key === expandTargetKey) return
  clearExpandTimer()
  if (folderGroup) {
    expandTargetKey = key
    expandTimer = setTimeout(() => {
      if (noteDragState.active && noteDragState.overFolderGroup && typeof activeOnExpandGroup === 'function') {
        activeOnExpandGroup()
      }
      clearExpandTimer()
    }, AUTO_EXPAND_MS)
    return
  }
  const folderStore = useFolderStore()
  const node = folderStore.flattenedTreeFolders.find(f => f.id === folderId)
  if (!node || !node.children?.length || folderStore.isFolderLocked(node) || folderStore.isFolderExpanded(folderId)) {
    return
  }
  expandTargetKey = key
  expandTimer = setTimeout(() => {
    if (noteDragState.active && noteDragState.overFolderId === folderId) {
      folderStore.expandFolder(folderId)
    }
    clearExpandTimer()
  }, AUTO_EXPAND_MS)
}

function cleanupListeners() {
  if (typeof window === 'undefined') return
  window.removeEventListener('mousemove', onWindowMouseMove, true)
  window.removeEventListener('mouseup', onWindowMouseUp, true)
  window.removeEventListener('keydown', onWindowKeyDown, true)
  window.removeEventListener('blur', cancelNoteDrag)
  if (typeof document !== 'undefined' && document.body) {
    document.body.classList.remove('sn-note-dragging')
  }
}

export function cancelNoteDrag() {
  clearHoldTimer()
  clearExpandTimer()
  pending = null
  activeOnDrop = null
  noteDragState.active = false
  noteDragState.note = null
  noteDragState.overFolderId = null
  noteDragState.overFolderGroup = false
  cleanupListeners()
}

function onWindowMouseMove(e) {
  if (!noteDragState.active) {
    if (!pending) return
    const dx = e.clientX - pending.startX
    const dy = e.clientY - pending.startY
    if (Math.hypot(dx, dy) > CANCEL_MOVE_PX) {
      cancelNoteDrag()
    }
    return
  }
  noteDragState.x = e.clientX
  noteDragState.y = e.clientY
  const hit = hitTestTarget(e.clientX, e.clientY)
  noteDragState.overFolderId = hit.folderId
  noteDragState.overFolderGroup = hit.folderGroup
  scheduleAutoExpand(hit.folderId, hit.folderGroup)
}

function onWindowKeyDown(e) {
  if (e.key === 'Escape') {
    cancelNoteDrag()
  }
}

function onWindowMouseUp(e) {
  if (!noteDragState.active) {
    cancelNoteDrag()
    return
  }
  const note = noteDragState.note
  const hit = hitTestTarget(e.clientX, e.clientY)
  const overFolderId = hit.folderId !== null ? hit.folderId : noteDragState.overFolderId
  const cb = activeOnDrop
  suppressNextClick = true
  scheduleSuppressClickReset()
  cancelNoteDrag()
  if (!note || overFolderId === null || typeof cb !== 'function') return
  const targetFolderId = overFolderId === 'default' ? null : overFolderId
  const currentFolderId = note.folder_id == null ? null : Number(note.folder_id)
  if (targetFolderId === currentFolderId) return
  cb(note, targetFolderId)
}

let captureClickInstalled = false
function ensureCaptureClickInstalled() {
  if (captureClickInstalled || typeof window === 'undefined') return
  captureClickInstalled = true
  window.addEventListener('click', onCaptureClick, true)
}

export function registerFolderGroupExpander(fn) {
  activeOnExpandGroup = fn
}

export function unregisterFolderGroupExpander(fn) {
  if (activeOnExpandGroup === fn) activeOnExpandGroup = null
}

/**
 * 在笔记列表项/卡片的 @mousedown 上绑定：长按 200ms 启动拖拽。
 * @param {MouseEvent} e
 * @param {object} note
 * @param {{ disabled?: boolean, onDrop: (note: object, folderId: number|null) => void }} options
 */
export function startNoteDragMouseDown(e, note, options = {}) {
  if (!e || e.button !== 0 || !note || options.disabled) return
  const target = e.target
  if (target instanceof Element && target.closest(INTERACTIVE_SELECTOR)) return
  ensureCaptureClickInstalled()
  cancelNoteDrag()
  pending = {
    note,
    startX: e.clientX,
    startY: e.clientY
  }
  activeOnDrop = options.onDrop || null
  window.addEventListener('mousemove', onWindowMouseMove, true)
  window.addEventListener('mouseup', onWindowMouseUp, true)
  window.addEventListener('keydown', onWindowKeyDown, true)
  window.addEventListener('blur', cancelNoteDrag)

  holdTimer = setTimeout(() => {
    holdTimer = null
    if (!pending) return
    noteDragState.active = true
    noteDragState.note = pending.note
    noteDragState.x = pending.startX
    noteDragState.y = pending.startY
    noteDragState.overFolderId = null
    noteDragState.overFolderGroup = false
    if (typeof document !== 'undefined' && document.body) {
      document.body.classList.add('sn-note-dragging')
    }
    try {
      window.getSelection?.()?.removeAllRanges?.()
    } catch { /* ignore */ }
  }, HOLD_MS)
}

export function isNoteDragClickSuppressed() {
  return suppressNextClick
}

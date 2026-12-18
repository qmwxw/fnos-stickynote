import { ref, computed, nextTick, onBeforeUnmount, getCurrentInstance } from 'vue'
import { filterSlashItems } from './slashItems'

/**
 * useSlashMenu — 2.4.0 斜杠命令状态与键盘编排（v2.7.4 抽离自 TiptapEditor.vue；
 * v2.7.5-2 增加视口底部防遮挡自动上翻、滚动/缩放随动定位与滚出可视区自动收起）。
 */
export function useSlashMenu (editor, scrollHostRef = null, getMenuHeight = null) {
  const slashOpen = ref(false)
  const slashQuery = ref('')
  const slashIndex = ref(0)
  const slashRange = ref({ from: 0, to: 0 })
  const slashPos = ref({ top: 0, left: 0 })
  const slashItems = computed(() => filterSlashItems(slashQuery.value))

  let listening = false
  let rafId = 0

  function unbindTracking () {
    if (rafId) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    if (!listening) return
    listening = false
    window.removeEventListener('scroll', scheduleReposition, true)
    window.removeEventListener('resize', scheduleReposition)
  }

  function bindTracking () {
    if (listening) return
    listening = true
    window.addEventListener('scroll', scheduleReposition, { passive: true, capture: true })
    window.addEventListener('resize', scheduleReposition, { passive: true })
  }

  function closeSlash () {
    slashOpen.value = false
    slashQuery.value = ''
    slashIndex.value = 0
    unbindTracking()
  }

  function estimateMenuHeight () {
    const measured = typeof getMenuHeight === 'function' ? getMenuHeight() : 0
    if (measured > 0) return measured
    return 36 + slashItems.value.length * 29
  }

  function caretMenuPos (ed, pos) {
    try {
      const coords = ed.view.coordsAtPos(pos)
      const menuH = estimateMenuHeight()
      const vw = window.innerWidth || 1024
      const vh = window.innerHeight || 768
      const margin = 8
      let top = coords.bottom + 6
      if (top + menuH > vh - margin) {
        top = coords.top - menuH - 6
      }
      top = Math.max(margin, Math.min(top, Math.max(margin, vh - menuH - margin)))
      const left = Math.max(margin, Math.min(coords.left, Math.max(margin, vw - 220)))
      return {
        top: Math.round(top),
        left: Math.round(left)
      }
    } catch {
      return { top: 80, left: 80 }
    }
  }

  function repositionSlash () {
    if (!slashOpen.value) return
    const ed = editor.value
    if (!ed || ed.isDestroyed) {
      closeSlash()
      return
    }
    try {
      const pos = slashRange.value.to
      const coords = ed.view.coordsAtPos(pos)
      const host = scrollHostRef?.value
      if (host) {
        const rect = host.getBoundingClientRect()
        if (rect.height > 0 && rect.width > 0 && (coords.bottom < rect.top || coords.top > rect.bottom)) {
          closeSlash()
          return
        }
      }
      slashPos.value = caretMenuPos(ed, pos)
    } catch {
      // jsdom 或瞬态重排时 coordsAtPos 可能抛错，保持当前菜单位置不误关
    }
  }

  function scheduleReposition () {
    if (!slashOpen.value || rafId) return
    rafId = requestAnimationFrame(() => {
      rafId = 0
      repositionSlash()
    })
  }

  function updateSlashState () {
    const ed = editor.value
    if (!ed) return
    const { $from, empty } = ed.state.selection
    if (!empty || $from.parent.type.name !== 'paragraph') {
      closeSlash()
      return
    }
    const text = $from.parent.textContent
    if (!text.startsWith('/') || text.length > 21) {
      closeSlash()
      return
    }
    const query = text.slice(1)
    if (/\s/.test(query) || filterSlashItems(query).length === 0) {
      closeSlash()
      return
    }
    slashQuery.value = query
    slashRange.value = { from: $from.start(), to: $from.pos }
    slashIndex.value = 0
    slashPos.value = caretMenuPos(ed, $from.pos)
    slashOpen.value = true
    bindTracking()
    nextTick(() => {
      if (slashOpen.value) repositionSlash()
    })
  }

  function applySlashItem (item) {
    const ed = editor.value
    if (!ed || !item) return
    const { from, to } = slashRange.value
    closeSlash()
    let chain = ed.chain().focus()
    if (to > from) chain = chain.deleteRange({ from, to })
    item.run(chain).run()
  }

  function handleSlashKeyDown (event) {
    if (!slashOpen.value) return false
    const items = slashItems.value
    if (event.key === 'ArrowDown') {
      slashIndex.value = (slashIndex.value + 1) % items.length
      event.preventDefault()
      return true
    }
    if (event.key === 'ArrowUp') {
      slashIndex.value = (slashIndex.value - 1 + items.length) % items.length
      event.preventDefault()
      return true
    }
    if (event.key === 'Enter') {
      const item = items[slashIndex.value]
      if (!item) return false
      event.preventDefault()
      applySlashItem(item)
      return true
    }
    if (event.key === 'Escape') {
      event.preventDefault()
      closeSlash()
      return true
    }
    return false
  }

  if (getCurrentInstance()) {
    onBeforeUnmount(() => {
      unbindTracking()
    })
  }

  return {
    slashOpen,
    slashIndex,
    slashPos,
    slashItems,
    closeSlash,
    repositionSlash,
    updateSlashState,
    applySlashItem,
    handleSlashKeyDown
  }
}

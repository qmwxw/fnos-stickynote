import { ref, computed } from 'vue'
import { filterSlashItems } from './slashItems'

/**
 * useSlashMenu — 2.4.0 斜杠命令状态与键盘编排（v2.7.4 抽离自 TiptapEditor.vue，零行为变化）。
 */
export function useSlashMenu (editor) {
  const slashOpen = ref(false)
  const slashQuery = ref('')
  const slashIndex = ref(0)
  const slashRange = ref({ from: 0, to: 0 })
  const slashPos = ref({ top: 0, left: 0 })
  const slashItems = computed(() => filterSlashItems(slashQuery.value))

  function closeSlash () {
    slashOpen.value = false
    slashQuery.value = ''
    slashIndex.value = 0
  }

  function caretMenuPos (ed, pos) {
    try {
      const coords = ed.view.coordsAtPos(pos)
      return {
        top: Math.max(8, coords.bottom + 6),
        left: Math.max(8, Math.min(coords.left, window.innerWidth - 224))
      }
    } catch {
      return { top: 80, left: 80 }
    }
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

  return {
    slashOpen,
    slashIndex,
    slashPos,
    slashItems,
    closeSlash,
    updateSlashState,
    applySlashItem,
    handleSlashKeyDown
  }
}

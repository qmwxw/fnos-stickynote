/**
 * v2.7.5-2 编辑器交互增强单元测试：
 * 1. domSearch.js：阅读态 DOM 高亮、当前命中切换、无损清理
 * 2. EditorShortcutsPanel.vue：单列双栏展示、鼠标拖拽定位、外部点击/Esc 不关闭、仅点 X 关闭
 * 3. useSlashMenu.js：视口底部自动上翻、滚出可视区自动关闭
 */
import { describe, it, expect } from 'vitest'
import { ref, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import {
  buildViewSearchRegex,
  highlightDomMatches,
  activateDomMatch,
  clearDomHighlights
} from '@/utils/domSearch'
import EditorShortcutsPanel from '@/components/editor/EditorShortcutsPanel.vue'
import { useSlashMenu } from '@/components/editor/useSlashMenu'

describe('domSearch 阅读态只读查找', () => {
  it('高亮多处命中、切换激活项并无损还原 DOM', () => {
    const root = document.createElement('div')
    root.innerHTML = '<p>Alpha beta alpha</p><p>Gamma ALPHA</p>'
    const origHtml = root.innerHTML

    const { regex, invalidRegex } = buildViewSearchRegex({ query: 'alpha', caseSensitive: false })
    expect(invalidRegex).toBe(false)
    expect(regex).toBeInstanceOf(RegExp)
    const res = highlightDomMatches(root, { query: 'alpha', caseSensitive: false })
    expect(res.marks).toHaveLength(3)
    expect(root.querySelectorAll('mark.sn-view-search-match')).toHaveLength(3)

    activateDomMatch(res.marks, 1, false)
    expect(res.marks[1].classList.contains('sn-view-search-match-active')).toBe(true)
    expect(res.marks[0].classList.contains('sn-view-search-match-active')).toBe(false)

    clearDomHighlights(root)
    expect(root.querySelectorAll('mark.sn-view-search-match')).toHaveLength(0)
    expect(root.innerHTML).toBe(origHtml)
  })

  it('非法正则安全降级不抛异常', () => {
    const { regex, invalidRegex } = buildViewSearchRegex({ query: '[unclosed', useRegex: true })
    expect(invalidRegex).toBe(true)
    expect(regex).toBeNull()
  })
})

describe('EditorShortcutsPanel 快捷键说明浮层', () => {
  it('渲染两列（功能说明-快捷键）、支持拖拽、外部点击/Esc 不关闭、仅点击关闭按钮触发 close', async () => {
    const wrapper = mount(EditorShortcutsPanel, {
      props: { visible: true },
      attachTo: document.body
    })
    await nextTick()

    const panel = document.body.querySelector('.sn-shortcuts-panel')
    expect(panel).toBeTruthy()
    expect(panel.classList.contains('sn-ctx-menu')).toBe(true)

    const rows = panel.querySelectorAll('.sn-sp-row')
    expect(rows.length).toBeGreaterThanOrEqual(18)
    expect(rows[0].querySelector('.sn-sp-desc')?.textContent).toBe('保存笔记')
    expect(rows[0].querySelector('.sn-sp-kbd')?.textContent).toBe('Ctrl+S')

    // 拖拽标题栏改变 left / top
    const initLeft = parseInt(panel.style.left, 10)
    const initTop = parseInt(panel.style.top, 10)
    const header = panel.querySelector('.sn-sp-header')
    header.dispatchEvent(new MouseEvent('mousedown', { button: 0, clientX: 400, clientY: 120, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mousemove', { clientX: 300, clientY: 180, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }))
    await nextTick()
    expect(parseInt(panel.style.left, 10)).not.toBe(initLeft)
    expect(parseInt(panel.style.top, 10)).not.toBe(initTop)

    // 点击外部或按 Escape 不应关闭
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.emitted('close')).toBeFalsy()

    // 仅手动点击右上角 X 按钮触发 close
    panel.querySelector('.sn-sp-close').click()
    await nextTick()
    expect(wrapper.emitted('close')).toBeTruthy()

    wrapper.unmount()
  })
})

describe('useSlashMenu 底部防遮挡与滚动随动', () => {
  it('光标靠近视口底部时自动向上翻转，滚出容器后自动关闭', async () => {
    let caretCoords = { left: 120, top: 690, bottom: 710 }
    const mockEd = {
      isDestroyed: false,
      state: {
        selection: {
          empty: true,
          $from: {
            parent: { type: { name: 'paragraph' }, textContent: '/' },
            start: () => 1,
            pos: 2
          }
        }
      },
      view: {
        coordsAtPos: () => caretCoords
      }
    }
    const hostEl = document.createElement('div')
    hostEl.getBoundingClientRect = () => ({ top: 100, bottom: 720, left: 0, right: 800, width: 800, height: 620 })
    const hostRef = ref(hostEl)
    const editorRef = ref(mockEd)

    // 模拟 720px 视口与 300px 菜单高度
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 720 })
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })

    const slash = useSlashMenu(editorRef, hostRef, () => 300)
    slash.updateSlashState()
    expect(slash.slashOpen.value).toBe(true)
    // 光标 bottom=710 放不下 300px 菜单 → 自动翻到光标上方 (690 - 300 - 6 = 384)
    expect(slash.slashPos.value.top).toBeLessThan(caretCoords.top)
    expect(slash.slashPos.value.top + 300).toBeLessThanOrEqual(720 - 8)

    // 模拟滚动导致光标上移至 260 → 菜单随动
    caretCoords = { left: 120, top: 260, bottom: 280 }
    slash.repositionSlash()
    expect(slash.slashPos.value.top).toBe(286)

    // 光标滚出可视容器上方 → 自动关闭
    caretCoords = { left: 120, top: 40, bottom: 60 }
    slash.repositionSlash()
    expect(slash.slashOpen.value).toBe(false)
  })
})

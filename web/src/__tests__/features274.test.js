/**
 * v2.7.4 五项编辑器增强功能单测：
 * 1. 前后端口径一致的前端消毒白名单（line-height、colspan/rowspan）；
 * 2. 行距扩展（默认 / 1.0 / 1.5 / 2.0 / 2.5 + Ctrl 多选批量应用）；
 * 3. 查找和替换（Decoration 不污染文档 HTML、大小写/整词/正则、替换保留格式、全部替换一步撤销）；
 * 4. 可视化 8×10 表格行列选择器（TableGridPicker）；
 * 5. 表格合并/拆分单元格（CellSelection 保留 + TableContextMenu 不含删除表格）；
 * 6. 非表格编辑区自绘右键菜单（四路分流、块转换、删除块、Shift+右键放行、桌面粘贴桥接）及工具栏末位查找按钮。
 */
import { describe, it, expect, vi, beforeAll, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { CellSelection } from '@tiptap/pm/tables'
import TiptapEditor from '@/components/TiptapEditor.vue'
import TableGridPicker from '@/components/editor/TableGridPicker.vue'
import LockIcon from '@/components/LockIcon.vue'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { LINE_HEIGHTS } from '@/components/editor/constants'
import { normalizeLineHeight, getActiveLineHeight, resolveLineHeightPreset } from '@/components/editor/lineHeight'
import { setMultiRanges, applyMultiLineHeight } from '@/components/editor/multiSelection'
import {
  setSearchParams,
  getSearchState,
  replaceCurrentMatch,
  replaceAllMatches,
  clearSearchState
} from '@/components/editor/searchReplace'
import { getTableCellContext, isDomCellInCellSelection } from '@/components/editor/tableOps'

vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), info: vi.fn(), warning: vi.fn(), error: vi.fn(), errorOnce: vi.fn() }
}))

const mounted = []

function mountEditor (html) {
  const w = mount(TiptapEditor, {
    props: { modelValue: html },
    attachTo: document.body
  })
  mounted.push(w)
  return w
}

describe('v2.7.4 编辑器增强五项功能', () => {
  beforeAll(() => {
    // jsdom 缺少 Range.getClientRects，Tiptap 异步 focus/scrollIntoView 会调用 coordsAtPos
    if (typeof Range !== 'undefined' && !Range.prototype.getClientRects) {
      Range.prototype.getClientRects = () => ({
        length: 0,
        item: () => null,
        [Symbol.iterator]: function * () {}
      })
    }
    if (typeof Range !== 'undefined' && !Range.prototype.getBoundingClientRect) {
      Range.prototype.getBoundingClientRect = () => ({
        top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0
      })
    }
  })

  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    while (mounted.length) mounted.pop().unmount()
  })

  it('1. sanitizeNoteHtml 放行合法 line-height 与 colspan/rowspan，剥离非法值', () => {
    const valid = sanitizeNoteHtml(
      '<p style="margin-left: 2em; line-height: 2.0">正文</p>' +
      '<table><tbody><tr><th colspan="2" rowspan="1">表头</th></tr><tr><td colspan="1" rowspan="2">格</td></tr></tbody></table>'
    )
    expect(valid).toContain('line-height: 2.0')
    expect(valid).toContain('margin-left: 2em')
    expect(valid).toContain('colspan="2"')
    expect(valid).toContain('rowspan="2"')

    const invalid = sanitizeNoteHtml(
      '<p style="line-height: 99">bad</p>' +
      '<p style="line-height: 24px">bad2</p>' +
      '<table><tbody><tr><td colspan="0" rowspan="120">bad3</td></tr></tbody></table>'
    )
    expect(invalid).not.toContain('line-height')
    expect(invalid).not.toContain('colspan')
    expect(invalid).not.toContain('rowspan')
  })

  it('2. 行距预设档位与多选批量应用生效，默认=2.0、1.0实写1.2且兼容历史值', () => {
    expect(LINE_HEIGHTS).toEqual([
      { label: '默认', value: '' },
      { label: '1.0', value: '1.2' },
      { label: '1.5', value: '1.5' },
      { label: '2.5', value: '2.5' }
    ])
    expect(normalizeLineHeight('1')).toBe('1.0')
    expect(normalizeLineHeight('1.2')).toBe('1.2')
    expect(normalizeLineHeight('2')).toBe('2.0')
    expect(normalizeLineHeight('1.5')).toBe('1.5')
    expect(normalizeLineHeight('9.9')).toBeNull()

    // 历史行高向后兼容映射：''/'2.0' → 默认，'1.0'/'1.2' → 1.0('1.2')
    expect(resolveLineHeightPreset('')).toEqual({ label: '默认', value: '' })
    expect(resolveLineHeightPreset('2.0')).toEqual({ label: '默认', value: '' })
    expect(resolveLineHeightPreset('1.0')).toEqual({ label: '1.0', value: '1.2' })
    expect(resolveLineHeightPreset('1.2')).toEqual({ label: '1.0', value: '1.2' })
    expect(resolveLineHeightPreset('1.5')).toEqual({ label: '1.5', value: '1.5' })
    expect(resolveLineHeightPreset('2.5')).toEqual({ label: '2.5', value: '2.5' })

    const w = mountEditor('<p>第一段</p><p>第二段</p>')
    const ed = w.vm.editor
    ed.commands.setTextSelection(2)
    ed.chain().focus().setLineHeight('1.2').run()
    expect(getActiveLineHeight(ed)).toBe('1.2')
    expect(ed.getHTML()).toMatch(/line-height:\s*1\.2/)

    // Ctrl 多选两段批量设为 1.5
    setMultiRanges(ed.view, [{ from: 1, to: 4 }, { from: 6, to: 9 }], false)
    expect(applyMultiLineHeight(ed, '1.5')).toBe(true)
    const html = ed.getHTML()
    expect((html.match(/line-height:\s*1\.5/g) || []).length).toBe(2)

    // 恢复默认清除行距
    ed.commands.setTextSelection(2)
    ed.chain().focus().unsetLineHeight().run()
    expect(getActiveLineHeight(ed)).toBe('')
  })

  it('2b. LockIcon 渲染线性 SVG 锁图标（非彩色 emoji）', () => {
    const w = mount(LockIcon, { props: { size: 20 } })
    mounted.push(w)
    const svg = w.find('svg')
    expect(svg.exists()).toBe(true)
    expect(svg.attributes('width')).toBe('20')
    expect(svg.attributes('fill')).toBe('none')
    expect(svg.attributes('stroke')).toBe('currentColor')
    expect(w.text()).not.toContain('🔒')
  })

  it('3. 查找和替换不污染文档 HTML，支持大小写/整词/正则、保留样式与全部替换一步撤销', async () => {
    const w = mountEditor('<p><strong>Foo</strong> foo foobar Foo</p>')
    const ed = w.vm.editor
    const beforeHtml = ed.getHTML()

    // 查找不改文档、不产生 update:modelValue
    setSearchParams(ed, { query: 'foo', caseSensitive: false, wholeWord: false, useRegex: false, scroll: false })
    expect(getSearchState(ed).matches.length).toBe(4)
    expect(ed.getHTML()).toBe(beforeHtml)
    expect(w.emitted('update:modelValue')).toBeFalsy()

    // 区分大小写 + 全字匹配
    setSearchParams(ed, { query: 'Foo', caseSensitive: true, wholeWord: true, useRegex: false, scroll: false })
    expect(getSearchState(ed).matches.length).toBe(2)

    // 非法正则安全降级不抛错
    setSearchParams(ed, { query: '[unclosed', useRegex: true, scroll: false })
    expect(getSearchState(ed).invalidRegex).toBe(true)
    expect(getSearchState(ed).matches.length).toBe(0)

    // 单处替换保留 <strong>
    setSearchParams(ed, { query: 'Foo', caseSensitive: true, wholeWord: true, useRegex: false, scroll: false })
    expect(replaceCurrentMatch(ed, 'Bar', null)).toBe(true)
    expect(ed.getHTML()).toContain('<strong>Bar</strong>')

    // 全部替换 + 一步撤销
    setSearchParams(ed, { query: 'foo', caseSensitive: false, wholeWord: false, useRegex: false, scroll: false })
    const replaced = replaceAllMatches(ed, 'baz')
    expect(replaced).toBe(3)
    expect(ed.getText()).toBe('Bar baz bazbar baz')
    ed.commands.undo()
    expect(ed.getText()).toBe('Bar foo foobar Foo')
    clearSearchState(ed)
  })

  it('4. 可视化 8×10 表格行列选择器渲染 80 格、悬停更新尺寸、点击插入并关闭', async () => {
    const w = mount(TableGridPicker, { attachTo: document.body })
    mounted.push(w)

    await w.find('button.tb-btn').trigger('click')
    await flushPromises()

    const cells = document.body.querySelectorAll('.sn-tgp-cell')
    expect(cells.length).toBe(80)

    // 第 3 行第 4 列（索引 = 2*10 + 3 = 23）
    cells[23].dispatchEvent(new MouseEvent('mouseenter', { bubbles: true }))
    await flushPromises()
    expect(document.body.querySelector('.sn-tgp-size')?.textContent?.trim()).toBe('3 行 × 4 列')
    expect(document.body.querySelectorAll('.sn-tgp-cell.active').length).toBe(12)

    cells[23].click()
    await flushPromises()
    expect(w.emitted('select')?.[0]?.[0]).toEqual({ rows: 3, cols: 4, withHeaderRow: true })
    expect(document.body.querySelector('.sn-table-grid-picker')).toBeNull()
  })

  it('5. 表格多格拖选右键保留 CellSelection，支持合并单元格与解除合并，且右键菜单不含删除表格', async () => {
    const w = mountEditor(
      '<table><tbody>' +
      '<tr><th>H1</th><th>H2</th><th>H3</th></tr>' +
      '<tr><td>A1</td><td>A2</td><td>A3</td></tr>' +
      '</tbody></table>'
    )
    await flushPromises()
    const ed = w.vm.editor

    // 在第二行选中 A1 与 A2 构成 CellSelection
    const tdPositions = []
    ed.state.doc.descendants((node, pos) => {
      if (node.type.name === 'tableCell') tdPositions.push(pos)
    })
    expect(tdPositions.length).toBe(3)

    const cellSel = CellSelection.create(ed.state.doc, tdPositions[0], tdPositions[1])
    ed.view.dispatch(ed.state.tr.setSelection(cellSel))
    expect(ed.can().mergeCells()).toBe(true)

    const domCell0 = ed.view.nodeDOM(tdPositions[0])
    expect(isDomCellInCellSelection(ed, domCell0)).toBe(true)
    expect(getTableCellContext(ed.state)?.isMultiCellSelection).toBe(true)

    // 模拟右键命中已选单元格，验证右键菜单保留多格选区并展示「合并单元格」且不含「删除表格」
    domCell0.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 80, clientY: 80 }))
    await flushPromises()

    const menuItems = Array.from(document.body.querySelectorAll('.sn-table-ctx-menu .sn-ctx-item')).map((el) => el.textContent.trim())
    expect(menuItems).toContain('合并单元格')
    expect(menuItems).not.toContain('删除表格')

    // 点击合并单元格 → colspan="2"
    const mergeBtn = Array.from(document.body.querySelectorAll('.sn-table-ctx-menu .sn-ctx-item')).find((el) => el.textContent.trim() === '合并单元格')
    mergeBtn.click()
    await flushPromises()
    expect(ed.getHTML()).toContain('colspan="2"')
    expect(ed.can().splitCell()).toBe(true)

    // 再右键合并后的单元格 → 显示「解除合并」并可还原
    const mergedTd = w.element.querySelector('td[colspan="2"]')
    expect(mergedTd).toBeTruthy()
    mergedTd.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 80, clientY: 80 }))
    await flushPromises()
    const splitBtn = Array.from(document.body.querySelectorAll('.sn-table-ctx-menu .sn-ctx-item')).find((el) => el.textContent.trim() === '解除合并')
    expect(splitBtn).toBeTruthy()
    splitBtn.click()
    await flushPromises()
    expect(ed.getHTML()).not.toContain('colspan="2"')
  })

  it('6. 工具栏最后一项为查找按钮；非表格正文右键弹出自绘菜单，Shift+右键与图片右键放行', async () => {
    const w = mountEditor('<p>第一段正文</p><p>第二段正文</p>')
    await flushPromises()

    // 工具栏末尾依次为查找和替换按钮、快捷键说明按钮（v2.7.5-2 新增快捷键按钮）
    const toolbarBtns = w.findAll('.editor-toolbar .tb-btn')
    expect(toolbarBtns[toolbarBtns.length - 2].classes()).toContain('tb-search-btn')
    expect(toolbarBtns[toolbarBtns.length - 1].classes()).toContain('tb-shortcuts-btn')

    const firstP = w.element.querySelector('.ProseMirror p')
    // Shift + 右键不弹自绘菜单
    firstP.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, shiftKey: true, clientX: 60, clientY: 60 }))
    await flushPromises()
    expect(document.body.querySelector('.sn-editor-ctx-menu')).toBeNull()

    // 普通右键弹出自绘菜单
    firstP.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 60, clientY: 60 }))
    await flushPromises()
    const items = Array.from(document.body.querySelectorAll('.sn-editor-ctx-menu .sn-ctx-item')).map((el) => el.textContent.trim())
    expect(items.some((t) => t.startsWith('粘贴为纯文本'))).toBe(true)
    expect(items.some((t) => t.startsWith('转换为'))).toBe(true)
    expect(items.some((t) => t.startsWith('查找和替换'))).toBe(true)
    expect(items.some((t) => t.startsWith('删除当前块'))).toBe(true)

    // 展开「转换为」并转为标题 1
    const convBtn = Array.from(document.body.querySelectorAll('.sn-editor-ctx-menu .sn-ctx-item')).find((el) => el.textContent.includes('转换为'))
    convBtn.click()
    await flushPromises()
    const h1Btn = Array.from(document.body.querySelectorAll('.sn-editor-ctx-menu .sn-ctx-item')).find((el) => el.textContent.includes('标题 1'))
    h1Btn.click()
    await flushPromises()
    expect(w.vm.editor.getHTML()).toContain('<h1>第一段正文</h1>')
  })
})

import { Extension } from '@tiptap/core'
import { Plugin, PluginKey, TextSelection } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'

/**
 * multiSelection.js — v2.7.2 笔记编辑器 Ctrl 多选文本与批量操作扩展。
 *
 * 原理：ProseMirror 与 Chromium 原生仅维持单一选区。本插件在 state 中维护多段不连续区间
 * `ranges: Array<{ from, to }>`，经 Decoration.inline 持续高亮（松开 Ctrl / 点击工具栏不丢高亮），
 * 并在单事务内对全部区间批量应用行内格式、段落样式/对齐/缩进/列表、退格删除与 Ctrl+C 换行拼接复制。
 */
export const multiSelectionPluginKey = new PluginKey('stickyMultiSelection')

/**
 * 归一化多选区间：过滤空区间、钳制到文档范围、升序排序并合并重叠/相邻区间。
 * @param {Array<{from:number,to:number}>} ranges
 * @param {number} maxPos
 * @returns {Array<{from:number,to:number}>}
 */
export function normalizeRanges (ranges, maxPos) {
  if (!Array.isArray(ranges) || !ranges.length) return []
  const max = Math.max(0, Number(maxPos) || 0)
  const valid = []
  for (const r of ranges) {
    if (!r) continue
    const from = Math.max(0, Math.min(max, Math.round(r.from)))
    const to = Math.max(0, Math.min(max, Math.round(r.to)))
    if (to > from) valid.push({ from, to })
  }
  if (!valid.length) return []
  valid.sort((a, b) => a.from - b.from || a.to - b.to)
  const merged = [valid[0]]
  for (let i = 1; i < valid.length; i++) {
    const prev = merged[merged.length - 1]
    const cur = valid[i]
    if (cur.from <= prev.to) {
      prev.to = Math.max(prev.to, cur.to)
    } else {
      merged.push(cur)
    }
  }
  return merged
}

export function getMultiRanges (state) {
  const st = state ? multiSelectionPluginKey.getState(state) : null
  return st && Array.isArray(st.ranges) ? st.ranges : []
}

export function hasMultiSelection (state) {
  return getMultiRanges(state).length >= 2
}

/**
 * 把多选区文本按换行符拼接（供 Ctrl+C 复制）。
 * @param {import('@tiptap/pm/state').EditorState} state
 * @returns {string}
 */
export function extractMultiSelectionText (state) {
  const ranges = getMultiRanges(state)
  if (!ranges.length) return ''
  return ranges
    .map((r) => state.doc.textBetween(r.from, r.to, '\n'))
    .join('\n')
}

export function setMultiRanges (view, ranges, capturing = false) {
  if (!view) return
  const tr = view.state.tr.setMeta(multiSelectionPluginKey, { type: 'set', ranges, capturing })
  tr.setMeta('addToHistory', false)
  view.dispatch(tr)
}

export function clearMultiRanges (view) {
  if (!view || !getMultiRanges(view.state).length) return
  const tr = view.state.tr.setMeta(multiSelectionPluginKey, { type: 'clear' })
  tr.setMeta('addToHistory', false)
  view.dispatch(tr)
}

let keepMultiDepth = 0

/**
 * 提交批量事务并聚焦编辑器，同时防止 appendTransaction（如 TrailingNode 补尾段）
 * 或节点替换后 view.focus() 触发的选区同步事务意外清空多选高亮。
 */
function dispatchKeepingMulti (view, tr) {
  tr.setMeta(multiSelectionPluginKey, { type: 'keep' })
  keepMultiDepth++
  try {
    view.dispatch(tr)
    view.focus()
  } finally {
    keepMultiDepth--
  }
}

/**
 * 判断所有选区是否全部已具备指定 mark（有文本节点且均含该 mark）。
 */
function allRangesHaveMark (doc, ranges, markType) {
  let sawText = false
  for (const r of ranges) {
    let rangeHasMissing = false
    doc.nodesBetween(r.from, r.to, (node) => {
      if (node.isText) {
        sawText = true
        if (!markType.isInSet(node.marks)) {
          rangeHasMissing = true
          return false
        }
      }
      return true
    })
    if (rangeHasMissing) return false
  }
  return sawText
}

/**
 * 批量切换行内 mark（粗体/斜体/下划线/删除线）：全部已有则取消，否则全部应用；执行后保留多选高亮。
 */
export function applyMultiToggleMark (editor, markName, attrs = null) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const markType = state.schema.marks[markName]
  if (!markType) return false
  const tr = state.tr
  const remove = allRangesHaveMark(state.doc, ranges, markType)
  for (const r of ranges) {
    if (remove) tr.removeMark(r.from, r.to, markType)
    else tr.addMark(r.from, r.to, markType.create(attrs || undefined))
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量设置/取消 textStyle 扩展属性（color / fontFamily / fontSize），保留同节点上已有的其他 textStyle 属性。
 */
export function applyMultiTextStyleAttr (editor, attrName, attrValue) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const markType = state.schema.marks.textStyle
  if (!markType) return false
  const tr = state.tr
  for (const r of ranges) {
    state.doc.nodesBetween(r.from, r.to, (node, pos) => {
      if (!node.isText) return true
      const segFrom = Math.max(r.from, pos)
      const segTo = Math.min(r.to, pos + node.nodeSize)
      if (segTo <= segFrom) return true
      const existing = markType.isInSet(node.marks)
      const nextAttrs = { ...(existing ? existing.attrs : {}), [attrName]: attrValue || null }
      const hasAny = Object.values(nextAttrs).some((v) => v !== null && v !== undefined && v !== '')
      tr.removeMark(segFrom, segTo, markType)
      if (hasAny) {
        tr.addMark(segFrom, segTo, markType.create(nextAttrs))
      }
      return true
    })
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量设置或取消背景高亮（highlight）。
 */
export function applyMultiHighlight (editor, color) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const markType = state.schema.marks.highlight
  if (!markType) return false
  const tr = state.tr
  for (const r of ranges) {
    if (color) tr.addMark(r.from, r.to, markType.create({ color }))
    else tr.removeMark(r.from, r.to, markType)
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量设置/取消链接。
 */
export function applyMultiLink (editor, href) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const markType = state.schema.marks.link
  if (!markType) return false
  const tr = state.tr
  for (const r of ranges) {
    if (href) tr.addMark(r.from, r.to, markType.create({ href }))
    else tr.removeMark(r.from, r.to, markType)
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 收集多选区间覆盖到的所有唯一文本块（paragraph / heading）。
 */
function collectTouchedTextblocks (doc, ranges) {
  const seen = new Set()
  const blocks = []
  for (const r of ranges) {
    doc.nodesBetween(r.from, r.to, (node, pos) => {
      if (node.type.name === 'paragraph' || node.type.name === 'heading') {
        if (!seen.has(pos)) {
          seen.add(pos)
          blocks.push({ node, pos })
        }
        return false
      }
      return true
    })
  }
  return blocks
}

/**
 * 批量清除格式（移除多选区间内所有行内 mark，并将所涉标题重置为正文）。
 */
export function applyMultiClearFormat (editor) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const tr = state.tr
  for (const r of ranges) {
    tr.removeMark(r.from, r.to, null)
  }
  const paraType = state.schema.nodes.paragraph
  if (paraType) {
    const blocks = collectTouchedTextblocks(state.doc, ranges)
    for (const { node, pos } of blocks) {
      if (node.type.name === 'heading') {
        tr.setNodeMarkup(pos, paraType, { indent: 0, textAlign: null })
      } else if (node.attrs.indent || node.attrs.textAlign) {
        tr.setNodeMarkup(pos, undefined, { ...node.attrs, indent: 0, textAlign: null })
      }
    }
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量段落样式切换（正文 / 标题 1~3）。
 */
export function applyMultiBlockType (editor, cmd) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const blocks = collectTouchedTextblocks(state.doc, ranges)
  if (!blocks.length) return false
  const paraType = state.schema.nodes.paragraph
  const headingType = state.schema.nodes.heading
  const tr = state.tr
  if (cmd === 'paragraph') {
    for (const { node, pos } of blocks) {
      if (node.type !== paraType) {
        tr.setNodeMarkup(pos, paraType, { textAlign: node.attrs.textAlign || null })
      }
    }
  } else {
    const level = Number(cmd[1])
    if (!headingType || !level) return false
    const allAlready = blocks.every(({ node }) => node.type === headingType && node.attrs.level === level)
    for (const { node, pos } of blocks) {
      if (allAlready) {
        tr.setNodeMarkup(pos, paraType, { textAlign: node.attrs.textAlign || null })
      } else {
        tr.setNodeMarkup(pos, headingType, { level, textAlign: node.attrs.textAlign || null })
      }
    }
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量对齐方式（left / center / right）。
 */
export function applyMultiTextAlign (editor, align) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const blocks = collectTouchedTextblocks(state.doc, ranges)
  if (!blocks.length) return false
  const tr = state.tr
  for (const { node, pos } of blocks) {
    tr.setNodeMarkup(pos, undefined, { ...node.attrs, textAlign: align })
  }
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量增减段落缩进。
 */
export function applyMultiIndent (editor, delta) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const blocks = collectTouchedTextblocks(state.doc, ranges)
  if (!blocks.length) return false
  const tr = state.tr
  let changed = false
  for (const { node, pos } of blocks) {
    if (node.type.name === 'paragraph') {
      const cur = node.attrs.indent || 0
      const next = Math.max(0, Math.min(5, cur + delta))
      if (next !== cur) {
        tr.setNodeMarkup(pos, undefined, { ...node.attrs, indent: next })
        changed = true
      }
    }
  }
  if (!changed) return true
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量设置/清除多选段落行距（v2.7.4）。
 */
export function applyMultiLineHeight (editor, value) {
  if (!editor) return false
  const { state, view } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const blocks = collectTouchedTextblocks(state.doc, ranges)
  if (!blocks.length) return false
  const next = value || null
  const tr = state.tr
  let changed = false
  for (const { node, pos } of blocks) {
    if (node.type.name === 'paragraph' || node.type.name === 'heading') {
      const cur = node.attrs?.lineHeight ?? null
      if (cur !== next) {
        tr.setNodeMarkup(pos, undefined, { ...node.attrs, lineHeight: next })
        changed = true
      }
    }
  }
  if (!changed) return true
  dispatchKeepingMulti(view, tr)
  return true
}

/**
 * 批量切换列表/引用（按受影响唯一段落逆序执行，再按映射坐标恢复多选高亮）。
 */
export function applyMultiListOrQuote (editor, kind) {
  if (!editor) return false
  const { state } = editor
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false

  // 按文档块去重，避免同段内两处多选被反复 toggle 抵消
  const blocks = collectTouchedTextblocks(state.doc, ranges)
  if (!blocks.length) return false

  // 记录相对块起点的偏移，用于在块结构变换后恢复多选区间
  const anchored = ranges.map((r) => ({
    text: state.doc.textBetween(r.from, r.to, '\n'),
    from: r.from,
    to: r.to
  }))

  let tracked = ranges.map((r) => ({ ...r }))
  const cmdNameMap = {
    bulletList: 'toggleBulletList',
    orderedList: 'toggleOrderedList',
    taskList: 'toggleTaskList',
    blockquote: 'toggleBlockquote'
  }
  const cmdName = cmdNameMap[kind]
  if (!cmdName) return false

  // 从后往前对每个独立段落应用切换，避免前方位置偏移影响后方目标
  const sortedBlocks = [...blocks].sort((a, b) => b.pos - a.pos)
  const blockPositions = sortedBlocks.map((b) => b.pos)
  for (const pos of blockPositions) {
    const curDoc = editor.state.doc
    const clampedPos = Math.min(pos + 1, curDoc.content.size)
    const beforeState = editor.state
    const trSel = beforeState.tr.setSelection(TextSelection.create(curDoc, clampedPos))
    trSel.setMeta(multiSelectionPluginKey, { type: 'keep' })
    trSel.setMeta('addToHistory', false)
    editor.view.dispatch(trSel)
    const prevDoc = editor.state.doc
    if (typeof editor.commands[cmdName] === 'function') {
      editor.commands[cmdName]()
    }
    // 根据文本长度变化粗略重定位或若变换失败保持有效边界
    const afterDoc = editor.state.doc
    const delta = afterDoc.content.size - prevDoc.content.size
    tracked = tracked.map((r) => {
      if (r.from >= pos) {
        return {
          from: Math.max(0, Math.min(afterDoc.content.size, r.from + delta)),
          to: Math.max(0, Math.min(afterDoc.content.size, r.to + delta))
        }
      }
      return r
    })
  }

  // 校正映射后的选区（优先匹配原文本片段，保证结构包裹后高亮精确对齐）
  const finalDoc = editor.state.doc
  const restored = tracked.map((r, idx) => {
    const expected = anchored[idx]?.text
    if (!expected) return r
    if (r.to <= finalDoc.content.size && finalDoc.textBetween(r.from, r.to, '\n') === expected) {
      return r
    }
    // 小窗口回找（处理 listItem/blockquote 边界 +2/+4 偏移）
    for (let shift = -6; shift <= 6; shift++) {
      const f = r.from + shift
      const t = r.to + shift
      if (f >= 0 && t <= finalDoc.content.size && t > f && finalDoc.textBetween(f, t, '\n') === expected) {
        return { from: f, to: t }
      }
    }
    return r
  })
  setMultiRanges(editor.view, restored, false)
  keepMultiDepth++
  try {
    editor.view.focus()
  } finally {
    keepMultiDepth--
  }
  return true
}

/**
 * 批量删除所有多选区间文本（单事务，支持一次 Ctrl+Z 撤销）。
 */
export function applyMultiDelete (view) {
  if (!view) return false
  const { state } = view
  const ranges = getMultiRanges(state)
  if (ranges.length < 2) return false
  const tr = state.tr
  const desc = [...ranges].sort((a, b) => b.from - a.from)
  for (const r of desc) {
    tr.delete(r.from, r.to)
  }
  const firstPos = Math.min(ranges[0].from, tr.doc.content.size)
  try {
    tr.setSelection(TextSelection.near(tr.doc.resolve(firstPos)))
  } catch { /* fallback */ }
  tr.setMeta(multiSelectionPluginKey, { type: 'clear' })
  view.dispatch(tr)
  return true
}

export const MultiSelection = Extension.create({
  name: 'stickyMultiSelection',

  addProseMirrorPlugins () {
    const editor = this.editor
    let pendingBase = null
    let mouseUpHandler = null

    const detachMouseUp = () => {
      if (mouseUpHandler && typeof window !== 'undefined') {
        window.removeEventListener('mouseup', mouseUpHandler, true)
        mouseUpHandler = null
      }
    }

    return [
      new Plugin({
        key: multiSelectionPluginKey,
        state: {
          init: () => ({ ranges: [], capturing: false }),
          apply (tr, prev, oldState, newState) {
            const meta = tr.getMeta(multiSelectionPluginKey)
            if (meta?.type === 'clear') {
              return { ranges: [], capturing: false }
            }
            if (meta?.type === 'set') {
              return {
                ranges: normalizeRanges(meta.ranges, newState.doc.content.size),
                capturing: !!meta.capturing
              }
            }
            if (meta?.type === 'keep' || keepMultiDepth > 0) {
              const mapped = prev.ranges.map((r) => ({
                from: tr.mapping.map(r.from, 1),
                to: tr.mapping.map(r.to, -1)
              }))
              return {
                ranges: normalizeRanges(mapped, newState.doc.content.size),
                capturing: prev.capturing
              }
            }
            if (prev.capturing) {
              return prev
            }
            if (tr.docChanged) {
              return { ranges: [], capturing: false }
            }
            if (tr.selectionSet && !tr.selection.eq(oldState.selection)) {
              return { ranges: [], capturing: false }
            }
            return prev
          }
        },
        props: {
          decorations (state) {
            const st = multiSelectionPluginKey.getState(state)
            if (!st || !st.ranges.length) return DecorationSet.empty
            if (!st.capturing && st.ranges.length < 2) return DecorationSet.empty
            const decos = st.ranges
              .filter((r) => r.to > r.from && r.to <= state.doc.content.size)
              .map((r) => Decoration.inline(r.from, r.to, { class: 'pm-multi-selection' }))
            return DecorationSet.create(state.doc, decos)
          },
          handleKeyDown (view, event) {
            const ranges = getMultiRanges(view.state)
            if (ranges.length < 2) return false
            const key = (event.key || '').toLowerCase()
            const mod = event.ctrlKey || event.metaKey

            if (event.key === 'Escape') {
              event.preventDefault()
              clearMultiRanges(view)
              return true
            }
            if (event.key === 'Backspace' || event.key === 'Delete') {
              event.preventDefault()
              return applyMultiDelete(view)
            }
            if (mod && !event.altKey) {
              if (!event.shiftKey && key === 'b') {
                event.preventDefault()
                return applyMultiToggleMark(editor, 'bold')
              }
              if (!event.shiftKey && key === 'i') {
                event.preventDefault()
                return applyMultiToggleMark(editor, 'italic')
              }
              if (!event.shiftKey && key === 'u') {
                event.preventDefault()
                return applyMultiToggleMark(editor, 'underline')
              }
              if (event.shiftKey && (key === 's' || key === 'x')) {
                event.preventDefault()
                return applyMultiToggleMark(editor, 'strike')
              }
              if (!event.shiftKey && key === 'c') {
                const joined = extractMultiSelectionText(view.state)
                if (joined && view.state.selection.empty && navigator?.clipboard?.writeText) {
                  event.preventDefault()
                  navigator.clipboard.writeText(joined).catch(() => {})
                  return true
                }
                return false
              }
              return false
            }
            if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) {
              clearMultiRanges(view)
              return false
            }
            return false
          },
          handleDOMEvents: {
            mousedown (view, event) {
              if (event.button !== 0) return false
              detachMouseUp()
              if (event.ctrlKey && !event.altKey) {
                const existing = getMultiRanges(view.state)
                const sel = view.state.selection
                const seed = existing.length >= 2
                  ? [...existing]
                  : (!sel.empty ? [{ from: sel.from, to: sel.to }] : [])
                pendingBase = seed
                setMultiRanges(view, seed, true)
                mouseUpHandler = () => {
                  detachMouseUp()
                  const base = pendingBase || []
                  pendingBase = null
                  if (!view || view.isDestroyed) return
                  const curSel = view.state.selection
                  if (!curSel.empty) {
                    const merged = normalizeRanges(
                      [...base, { from: curSel.from, to: curSel.to }],
                      view.state.doc.content.size
                    )
                    if (merged.length >= 2) {
                      setMultiRanges(view, merged, false)
                    } else {
                      setMultiRanges(view, merged, false)
                    }
                  } else if (base.length >= 2) {
                    setMultiRanges(view, base, false)
                  } else {
                    clearMultiRanges(view)
                  }
                }
                if (typeof window !== 'undefined') {
                  window.addEventListener('mouseup', mouseUpHandler, true)
                }
                return false
              }
              if (getMultiRanges(view.state).length > 0) {
                clearMultiRanges(view)
              }
              return false
            },
            copy (view, event) {
              if (!hasMultiSelection(view.state)) return false
              const joined = extractMultiSelectionText(view.state)
              if (!joined) return false
              if (event.clipboardData) {
                event.clipboardData.setData('text/plain', joined)
                event.preventDefault()
                return true
              }
              return false
            }
          }
        },
        view () {
          return {
            destroy () {
              detachMouseUp()
            }
          }
        }
      })
    ]
  }
})

import { Extension } from '@tiptap/core'

export const LINE_HEIGHT_TYPES = [
  'paragraph',
  'heading',
  'blockquote',
  'listItem',
  'tableCell',
  'tableHeader'
]

const TEXTBLOCK_LINE_HEIGHT_TYPES = new Set(['paragraph', 'heading'])
const SUPPORTED_LINE_HEIGHT_TYPES = new Set(LINE_HEIGHT_TYPES)
const LINE_HEIGHT_RE = /^(?:[12](?:\.\d{1,2})?|3(?:\.0{1,2})?)$/

/**
 * 校验并归一化行距数值：允许 1~3 之间至多两位小数；
 * 整数统一为一位小数形态（1 -> '1.0'、2 -> '2.0'、3 -> '3.0'），
 * 避免浏览器把 '1.0' 读回 '1' 导致工具栏勾选态失配或序列化抖动。
 * @param {string|number|null|undefined} raw
 * @returns {string|null}
 */
export function normalizeLineHeight (raw) {
  if (raw === null || raw === undefined) return null
  const s = String(raw).trim()
  if (!s || !LINE_HEIGHT_RE.test(s)) return null
  const n = Number(s)
  if (!Number.isFinite(n) || n < 1 || n > 3) return null
  if (Number.isInteger(n)) return `${n}.0`
  return String(Number(n.toFixed(2)))
}

export function isValidLineHeight (raw) {
  return normalizeLineHeight(raw) !== null
}

/**
 * 将块节点实际行高值映射到工具栏预设档位（兼顾历史笔记向后兼容）：
 * - 空值或历史 '2.0'（与默认 2.0 视觉一致）-> 匹配「默认」('')
 * - 历史 '1.0' 或新版 '1.2' -> 匹配「1.0」('1.2')
 * - 其余预设直接命中，自定义导入值原样透出用于 tooltip 展示
 * @param {string|number|null|undefined} raw
 * @returns {{ label: string, value: string }}
 */
export function resolveLineHeightPreset (raw) {
  const norm = normalizeLineHeight(raw)
  if (!norm || norm === '2.0') return { label: '默认', value: '' }
  if (norm === '1.0' || norm === '1.2') return { label: '1.0', value: '1.2' }
  if (norm === '1.5') return { label: '1.5', value: '1.5' }
  if (norm === '2.5') return { label: '2.5', value: '2.5' }
  return { label: norm, value: norm }
}

/**
 * 收集当前选区命中的待修改块节点：
 * - 设置行距时优先作用于内部 textblock（paragraph/heading），避免父容器与子段落双写重复 style；
 * - 清除行距时同时清理祖先支持的块容器，防止导入 HTML 的父级行距残留。
 */
function findTargetBlocks (state, includeAncestors) {
  const { from, to, ranges } = state.selection
  const textblocks = new Map()
  const allBlocks = new Map()

  state.doc.nodesBetween(from, to, (node, pos) => {
    const name = node.type.name
    if (TEXTBLOCK_LINE_HEIGHT_TYPES.has(name)) {
      textblocks.set(pos, node)
    }
    if (SUPPORTED_LINE_HEIGHT_TYPES.has(name)) {
      allBlocks.set(pos, node)
    }
    return true
  })

  for (const range of ranges || []) {
    for (const $pos of [range.$from, range.$to]) {
      for (let depth = $pos.depth; depth > 0; depth--) {
        const node = $pos.node(depth)
        const name = node.type.name
        const before = $pos.before(depth)
        if (TEXTBLOCK_LINE_HEIGHT_TYPES.has(name)) {
          textblocks.set(before, node)
        }
        if (SUPPORTED_LINE_HEIGHT_TYPES.has(name)) {
          allBlocks.set(before, node)
        }
      }
    }
  }

  if (includeAncestors) return allBlocks
  return textblocks.size > 0 ? textblocks : allBlocks
}

function applyLineHeight (state, dispatch, value) {
  const targets = findTargetBlocks(state, value === null)
  if (targets.size === 0) return false
  const tr = state.tr
  let changed = false
  targets.forEach((node, pos) => {
    const cur = node.attrs?.lineHeight ?? null
    if (cur === value) return
    tr.setNodeMarkup(pos, undefined, { ...node.attrs, lineHeight: value })
    changed = true
  })
  if (changed && dispatch) dispatch(tr.scrollIntoView())
  return changed
}

/**
 * 读取当前光标所在块的有效行距（就近向祖先查找），未设置返回 ''。
 * @param {object} editor
 * @returns {string}
 */
export function getActiveLineHeight (editor) {
  if (!editor || !editor.state) return ''
  const { $from } = editor.state.selection
  for (let depth = $from.depth; depth > 0; depth--) {
    const node = $from.node(depth)
    if (SUPPORTED_LINE_HEIGHT_TYPES.has(node.type.name)) {
      const lh = normalizeLineHeight(node.attrs?.lineHeight)
      if (lh) return lh
    }
  }
  return ''
}

export const LineHeight = Extension.create({
  name: 'lineHeight',

  addGlobalAttributes () {
    return [
      {
        types: [...LINE_HEIGHT_TYPES],
        attributes: {
          lineHeight: {
            default: null,
            parseHTML: (element) => normalizeLineHeight(element.style?.lineHeight),
            renderHTML: (attrs) => {
              const norm = normalizeLineHeight(attrs.lineHeight)
              if (!norm) return {}
              return { style: `line-height: ${norm}` }
            }
          }
        }
      }
    ]
  },

  addCommands () {
    return {
      setLineHeight:
        (value) =>
          ({ state, dispatch }) => {
            const norm = normalizeLineHeight(value)
            if (!norm) return false
            return applyLineHeight(state, dispatch, norm)
          },
      unsetLineHeight:
        () =>
          ({ state, dispatch }) => applyLineHeight(state, dispatch, null)
    }
  }
})

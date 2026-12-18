import { Extension } from '@tiptap/core'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'

/**
 * searchReplace.js — v2.7.4 笔记编辑器查找与替换扩展（自研 ProseMirror Decoration 插件，零第三方依赖）。
 *
 * 原则：
 * - 全部高亮通过 Decoration.inline（.search-match / .search-match-active）渲染，绝不改动文档节点，
 *   不会误触发 scheduleEmit() / 自动保存 / 更新 updated_at；
 * - 支持区分大小写、全字匹配、正则表达式与零宽正则防死循环保护；
 * - 命中上限 MAX_SEARCH_MATCHES = 500，防止超大文档卡顿；
 * - 替换时尽量保留命中起点文本节点的 inline marks；全部替换在单事务内逆序执行，支持一步 Ctrl+Z 撤销。
 */
export const searchReplacePluginKey = new PluginKey('stickySearchReplace')
export const MAX_SEARCH_MATCHES = 500

const EMPTY_STATE = {
  query: '',
  caseSensitive: false,
  wholeWord: false,
  useRegex: false,
  activeIndex: -1,
  matches: [],
  truncated: false,
  invalidRegex: false,
  deco: DecorationSet.empty
}

export function buildSearchRegex ({ query, caseSensitive, wholeWord, useRegex }) {
  if (!query) return { regex: null, invalid: false }
  let pattern = useRegex ? query : query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  if (wholeWord) pattern = `\\b${pattern}\\b`
  try {
    return { regex: new RegExp(pattern, caseSensitive ? 'g' : 'gi'), invalid: false }
  } catch {
    return { regex: null, invalid: true }
  }
}

export function findSearchMatches (doc, regex, limit = MAX_SEARCH_MATCHES) {
  if (!doc || !regex) return { matches: [], truncated: false }
  const matches = []
  let truncated = false
  doc.descendants((node, pos) => {
    if (truncated || !node.isText) return !truncated
    const text = node.text || ''
    if (!text) return true
    regex.lastIndex = 0
    let m
    while ((m = regex.exec(text)) !== null) {
      if (m[0].length === 0) {
        if (m.index === regex.lastIndex) regex.lastIndex += 1
        continue
      }
      matches.push({ from: pos + m.index, to: pos + m.index + m[0].length })
      if (matches.length >= limit) {
        truncated = true
        return false
      }
    }
    return true
  })
  return { matches, truncated }
}

function buildSearchDeco (doc, matches, activeIndex) {
  if (!matches.length) return DecorationSet.empty
  const decos = matches.map((m, idx) =>
    Decoration.inline(m.from, m.to, {
      class: idx === activeIndex ? 'search-match search-match-active' : 'search-match'
    })
  )
  return DecorationSet.create(doc, decos)
}

function recomputeState (doc, opts, prevActiveIndex) {
  const { query, caseSensitive, wholeWord, useRegex } = opts
  if (!query) return EMPTY_STATE
  const { regex, invalid } = buildSearchRegex(opts)
  if (invalid) {
    return {
      query,
      caseSensitive,
      wholeWord,
      useRegex,
      activeIndex: -1,
      matches: [],
      truncated: false,
      invalidRegex: true,
      deco: DecorationSet.empty
    }
  }
  const { matches, truncated } = findSearchMatches(doc, regex)
  let activeIndex = -1
  if (matches.length > 0) {
    if (typeof opts.activeIndex === 'number' && opts.activeIndex >= 0) {
      activeIndex = ((opts.activeIndex % matches.length) + matches.length) % matches.length
    } else if (prevActiveIndex >= 0) {
      activeIndex = Math.min(prevActiveIndex, matches.length - 1)
    } else {
      activeIndex = 0
    }
  }
  return {
    query,
    caseSensitive,
    wholeWord,
    useRegex,
    activeIndex,
    matches,
    truncated,
    invalidRegex: false,
    deco: buildSearchDeco(doc, matches, activeIndex)
  }
}

export function getSearchState (editor) {
  if (!editor || !editor.state) return EMPTY_STATE
  return searchReplacePluginKey.getState(editor.state) || EMPTY_STATE
}

export function scrollMatchIntoView (editor, match, scrollContainer) {
  if (!editor || !editor.view || !match) return
  try {
    const view = editor.view
    const coords = view.coordsAtPos(match.from)
    const host = scrollContainer || view.dom.closest('.editor-content')
    if (host && typeof host.getBoundingClientRect === 'function') {
      const rect = host.getBoundingClientRect()
      const targetTop = host.scrollTop + (coords.top - rect.top) - host.clientHeight / 2
      if (typeof host.scrollTo === 'function') {
        host.scrollTo({ top: Math.max(0, targetTop), behavior: 'smooth' })
      } else {
        host.scrollTop = Math.max(0, targetTop)
      }
      return
    }
    const activeEl = view.dom.querySelector('.search-match-active')
    if (activeEl && typeof activeEl.scrollIntoView === 'function') {
      activeEl.scrollIntoView({ block: 'center', inline: 'nearest' })
    }
  } catch { /* jsdom / detached view ignore */ }
}

export function setSearchParams (editor, params, scrollContainer) {
  if (!editor || !editor.view) return EMPTY_STATE
  const cur = getSearchState(editor)
  const nextOpts = {
    query: params.query !== undefined ? params.query : cur.query,
    caseSensitive: params.caseSensitive !== undefined ? params.caseSensitive : cur.caseSensitive,
    wholeWord: params.wholeWord !== undefined ? params.wholeWord : cur.wholeWord,
    useRegex: params.useRegex !== undefined ? params.useRegex : cur.useRegex,
    activeIndex: params.activeIndex
  }
  const tr = editor.state.tr.setMeta(searchReplacePluginKey, { type: 'update', params: nextOpts })
  tr.setMeta('addToHistory', false)
  editor.view.dispatch(tr)
  const updated = getSearchState(editor)
  if (params.scroll !== false && updated.activeIndex >= 0 && updated.matches[updated.activeIndex]) {
    scrollMatchIntoView(editor, updated.matches[updated.activeIndex], scrollContainer)
  }
  return updated
}

export function clearSearchState (editor) {
  if (!editor || !editor.view) return
  const cur = getSearchState(editor)
  if (!cur.query && !cur.matches.length && !cur.invalidRegex) return
  const tr = editor.state.tr.setMeta(searchReplacePluginKey, { type: 'clear' })
  tr.setMeta('addToHistory', false)
  editor.view.dispatch(tr)
}

export function navigateSearchMatch (editor, delta, scrollContainer) {
  const cur = getSearchState(editor)
  if (!cur.matches.length) return cur
  const total = cur.matches.length
  const base = cur.activeIndex >= 0 ? cur.activeIndex : 0
  const nextIndex = ((base + delta) % total + total) % total
  return setSearchParams(editor, { activeIndex: nextIndex, scroll: true }, scrollContainer)
}

function marksAtPos (doc, pos) {
  try {
    const $pos = doc.resolve(pos)
    const after = $pos.nodeAfter
    if (after && after.isText) return after.marks
    return $pos.marks()
  } catch {
    return []
  }
}

export function replaceCurrentMatch (editor, replacement, scrollContainer) {
  if (!editor || !editor.view) return false
  const cur = getSearchState(editor)
  if (cur.activeIndex < 0 || !cur.matches[cur.activeIndex]) return false
  const target = cur.matches[cur.activeIndex]
  const text = String(replacement ?? '')
  const { state, view } = editor
  const tr = state.tr
  if (text.length > 0) {
    const marks = marksAtPos(state.doc, target.from)
    tr.replaceWith(target.from, target.to, state.schema.text(text, marks))
  } else {
    tr.delete(target.from, target.to)
  }
  view.dispatch(tr)
  const next = getSearchState(editor)
  if (next.activeIndex >= 0 && next.matches[next.activeIndex]) {
    scrollMatchIntoView(editor, next.matches[next.activeIndex], scrollContainer)
  }
  return true
}

export function replaceAllMatches (editor, replacement) {
  if (!editor || !editor.view) return 0
  const cur = getSearchState(editor)
  if (!cur.matches.length) return 0
  const text = String(replacement ?? '')
  const { state, view } = editor
  const tr = state.tr
  const desc = [...cur.matches].sort((a, b) => b.from - a.from)
  for (const m of desc) {
    if (text.length > 0) {
      const marks = marksAtPos(state.doc, m.from)
      tr.replaceWith(m.from, m.to, state.schema.text(text, marks))
    } else {
      tr.delete(m.from, m.to)
    }
  }
  view.dispatch(tr)
  return desc.length
}

export const SearchReplace = Extension.create({
  name: 'stickySearchReplace',

  addProseMirrorPlugins () {
    return [
      new Plugin({
        key: searchReplacePluginKey,
        state: {
          init () {
            return EMPTY_STATE
          },
          apply (tr, prev, _oldState, newState) {
            const meta = tr.getMeta(searchReplacePluginKey)
            if (meta?.type === 'clear') {
              return EMPTY_STATE
            }
            if (meta?.type === 'update') {
              return recomputeState(newState.doc, meta.params, prev.activeIndex)
            }
            if (tr.docChanged && prev.query) {
              return recomputeState(newState.doc, prev, prev.activeIndex)
            }
            return prev
          }
        },
        props: {
          decorations (state) {
            return searchReplacePluginKey.getState(state)?.deco || DecorationSet.empty
          }
        }
      })
    ]
  }
})

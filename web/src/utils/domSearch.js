/**
 * domSearch.js — v2.7.5-2 阅读态/预览态只读全文查找与纯 DOM 高亮工具。
 *
 * 与编辑态 searchReplace.js 保持一致的匹配规则（区分大小写 / 全字匹配 / 正则表达式 / 500 项上限），
 * 在关闭查找栏或切换笔记时通过 clearDomHighlights 无损还原所有文本节点，不污染正文 HTML。
 */

const MAX_MATCHES = 500
const MATCH_CLASS = 'sn-view-search-match'
const ACTIVE_CLASS = 'sn-view-search-match-active'

function escapeRegex (str) {
  return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

export function buildViewSearchRegex ({ query, caseSensitive, wholeWord, useRegex }) {
  if (!query) return { regex: null, invalidRegex: false }
  let source = useRegex ? query : escapeRegex(query)
  if (wholeWord) source = `\\b(?:${source})\\b`
  const flags = caseSensitive ? 'g' : 'gi'
  try {
    return { regex: new RegExp(source, flags), invalidRegex: false }
  } catch {
    return { regex: null, invalidRegex: true }
  }
}

/** 还原容器内所有查找高亮 <mark> 为原始文本节点并合并相邻文本。 */
export function clearDomHighlights (container) {
  if (!container) return
  const marks = container.querySelectorAll(`mark.${MATCH_CLASS}`)
  if (!marks.length) return
  const touchedParents = new Set()
  for (const mark of marks) {
    const parent = mark.parentNode
    if (!parent) continue
    while (mark.firstChild) {
      parent.insertBefore(mark.firstChild, mark)
    }
    parent.removeChild(mark)
    touchedParents.add(parent)
  }
  for (const p of touchedParents) {
    if (typeof p.normalize === 'function') p.normalize()
  }
}

function shouldSkipTextNode (node) {
  const parent = node.parentElement
  if (!parent) return true
  const tag = parent.tagName
  if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'NOSCRIPT') return true
  if (parent.closest('.code-copy-btn, .sr-only')) return true
  return false
}

/**
 * 在只读正文容器内查找并包裹高亮 <mark>，返回 { marks, invalidRegex, truncated }。
 */
export function highlightDomMatches (container, opts) {
  clearDomHighlights(container)
  if (!container || !opts?.query) {
    return { marks: [], invalidRegex: false, truncated: false }
  }
  const { regex, invalidRegex } = buildViewSearchRegex(opts)
  if (invalidRegex || !regex) {
    return { marks: [], invalidRegex, truncated: false }
  }

  const textNodes = []
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT)
  let cur = walker.nextNode()
  while (cur) {
    if (cur.nodeValue && !shouldSkipTextNode(cur)) {
      textNodes.push(cur)
    }
    cur = walker.nextNode()
  }

  const marks = []
  let truncated = false

  for (const textNode of textNodes) {
    if (marks.length >= MAX_MATCHES) {
      truncated = true
      break
    }
    const text = textNode.nodeValue
    regex.lastIndex = 0
    const ranges = []
    let m
    while ((m = regex.exec(text)) !== null) {
      if (m[0].length === 0) {
        regex.lastIndex++
        if (regex.lastIndex > text.length) break
        continue
      }
      ranges.push([m.index, m.index + m[0].length])
      if (marks.length + ranges.length >= MAX_MATCHES) {
        truncated = true
        break
      }
    }
    if (!ranges.length) continue

    const frag = document.createDocumentFragment()
    let lastIdx = 0
    for (const [start, end] of ranges) {
      if (start > lastIdx) {
        frag.appendChild(document.createTextNode(text.slice(lastIdx, start)))
      }
      const mark = document.createElement('mark')
      mark.className = MATCH_CLASS
      mark.textContent = text.slice(start, end)
      frag.appendChild(mark)
      marks.push(mark)
      lastIdx = end
    }
    if (lastIdx < text.length) {
      frag.appendChild(document.createTextNode(text.slice(lastIdx)))
    }
    textNode.parentNode?.replaceChild(frag, textNode)
  }

  return { marks, invalidRegex: false, truncated }
}

/** 激活指定索引的高亮项并平滑滚动到视口居中位置。 */
export function activateDomMatch (marks, index, scroll = true) {
  if (!Array.isArray(marks) || !marks.length) return -1
  const safeIdx = ((index % marks.length) + marks.length) % marks.length
  for (let i = 0; i < marks.length; i++) {
    marks[i].classList.toggle(ACTIVE_CLASS, i === safeIdx)
  }
  if (scroll) {
    const el = marks[safeIdx]
    if (el && typeof el.scrollIntoView === 'function') {
      try {
        el.scrollIntoView({ block: 'center', behavior: 'smooth' })
      } catch {
        try { el.scrollIntoView() } catch { /* jsdom fallback */ }
      }
    }
  }
  return safeIdx
}

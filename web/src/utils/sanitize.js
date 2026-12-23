import DOMPurify from 'dompurify'
import { isUploadUrl, toDisplayUrl } from './uploadUrl'
import { stripLegacyColWidthArtifacts } from '@/components/editor/tableColWidth'
import { projectColPercentsInHtml } from './tableColPct'
import { buildAttachmentMeta, renderAttachmentCardHtml, isUploadUrl as isUploadHref } from './attachmentMeta'

// 评审 P2 / Wave 2 W2-F4：笔记 HTML 消毒使用独立 DOMPurify 实例，不污染全局单例；
// 对 style 实施严格属性白名单过滤，对 input 严格限定 taskItem 内 checkbox。
const ALLOWED_STYLE_PROPS = new Set([
  'color',
  'background-color',
  'font-family',
  'font-size',
  'text-align',
  'margin-left',
  'line-height',
  'width',
  'min-width'
])
const LINE_HEIGHT_VAL_RE = /^(?:[12](?:\.\d{1,2})?|3(?:\.0{1,2})?)$/
const TABLE_SPAN_VAL_RE = /^[1-9]\d?$/
const DANGEROUS_STYLE_VAL_RE = /(?:url\s*\(|expression\s*\(|@import|javascript:|behavior\s*:|-moz-binding)/i

function filterSafeStyle(rawStyle) {
  if (!rawStyle) return ''
  const kept = []
  for (const decl of rawStyle.split(';')) {
    const idx = decl.indexOf(':')
    if (idx <= 0) continue
    const prop = decl.slice(0, idx).trim().toLowerCase()
    const val = decl.slice(idx + 1).trim()
    if (!ALLOWED_STYLE_PROPS.has(prop) || !val || DANGEROUS_STYLE_VAL_RE.test(val)) continue
    if (prop === 'line-height' && !LINE_HEIGHT_VAL_RE.test(val)) continue
    kept.push(`${prop}: ${val}`)
  }
  return kept.join('; ')
}

let notePurify = null
function getNotePurify() {
  if (notePurify) return notePurify
  const inst = typeof window !== 'undefined' && typeof DOMPurify === 'function'
    ? DOMPurify(window)
    : DOMPurify
  inst.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'IMG') {
      const src = node.getAttribute('src') || ''
      if (!isUploadUrl(src)) {
        node.remove()
        return
      }
      node.setAttribute('src', toDisplayUrl(src))
    }
    if (node.tagName === 'INPUT') {
      const isCheckbox = (node.getAttribute('type') || '').toLowerCase() === 'checkbox'
      const inTaskItem = typeof node.closest === 'function' && !!node.closest('li[data-type="taskItem"]')
      if (!isCheckbox || !inTaskItem) {
        node.remove()
        return
      }
    }
    if (node.hasAttribute && node.hasAttribute('style')) {
      const safe = filterSafeStyle(node.getAttribute('style') || '')
      if (safe) {
        node.setAttribute('style', safe)
      } else {
        node.removeAttribute('style')
      }
    }
    if (node.tagName === 'A' && node.getAttribute('href')) {
      const href = node.getAttribute('href') || ''
      if (isUploadUrl(href)) {
        node.setAttribute('href', toDisplayUrl(href))
        node.setAttribute('class', 'sn-attachment-card')
        for (const attr of ['data-attachment-name', 'data-attachment-size', 'data-attachment-mime']) {
          const val = node.getAttribute(attr)
          if (val !== null && val.length > 512) node.removeAttribute(attr)
        }
      } else if (node.hasAttribute('class')) {
        node.removeAttribute('class')
      }
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer')
    } else if (node.hasAttribute && node.hasAttribute('class')) {
      node.removeAttribute('class')
    }
    if (node.tagName === 'TD' || node.tagName === 'TH') {
      for (const attr of ['colspan', 'rowspan']) {
        if (node.hasAttribute(attr) && !TABLE_SPAN_VAL_RE.test((node.getAttribute(attr) || '').trim())) {
          node.removeAttribute(attr)
        }
      }
    }
    if (node.tagName === 'TABLE' && node.querySelector('colgroup')) {
      const cols = node.querySelectorAll('col')
      for (const c of cols) {
        if (c.style && c.style.width) {
          node.setAttribute('data-has-colwidth', 'true')
          break
        }
      }
    }
  })
  notePurify = inst
  return notePurify
}

const ALLOWED_TAGS = ['p', 'br', 'hr', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'strong', 'b', 'em', 'i', 'u', 's', 'del', 'strike', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'span', 'mark', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'colgroup', 'col', 'a', 'img', 'div', 'label', 'input']
const ALLOWED_ATTR = ['href', 'src', 'alt', 'title', 'width', 'height', 'style', 'type', 'checked', 'disabled', 'target', 'rel', 'colspan', 'rowspan', 'class', 'data-attachment-name', 'data-attachment-size', 'data-attachment-mime']

// 历史附件链接（含 v2.7.6~v2.7.8 的 📎 文本与 MCP 链接）与新版附件节点统一渲染为文件卡片。
// 在 DOMPurify 消毒之后仅对已通过白名单的 /uploads/ 链接做结构增强；所有文件名与属性均转义。
function enhanceAttachmentCards(html) {
  if (!html || !html.includes('sn-attachment-card')) return html
  if (typeof DOMParser === 'undefined') return html
  const doc = new DOMParser().parseFromString(`<div id="sn-att-root">${html}</div>`, 'text/html')
  const root = doc.getElementById('sn-att-root')
  if (!root) return html
  for (const anchor of Array.from(root.querySelectorAll('a.sn-attachment-card'))) {
    const href = anchor.getAttribute('href') || ''
    if (!isUploadHref(href)) continue
    const meta = buildAttachmentMeta({
      href,
      filename: anchor.getAttribute('data-attachment-filename') || '',
      name: anchor.getAttribute('data-attachment-name') || '',
      size: anchor.getAttribute('data-attachment-size') || null,
      mime: anchor.getAttribute('data-attachment-mime') || '',
      text: anchor.textContent || ''
    })
    const tpl = doc.createElement('template')
    tpl.innerHTML = renderAttachmentCardHtml(meta)
    const card = tpl.content.firstElementChild
    if (card) anchor.replaceWith(card)
  }
  return root.innerHTML
}

export function sanitizeNoteHtml(html) {
  const cleaned = stripLegacyColWidthArtifacts(getNotePurify().sanitize(html || '', {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto):|[^a-z]|[a-z+.-]+(?:[^a-z+.\-:]|$))/i
  }))
  return enhanceAttachmentCards(projectColPercentsInHtml(cleaned))
}

// 列表搜索高亮片段：仅放行 <mark>（不经过笔记 hook）
export function sanitizeHighlight(html) {
  return DOMPurify.sanitize(html || '', { ALLOWED_TAGS: ['mark'] })
}

import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { lowlight } from 'lowlight/lib/common.js'
import { escapeHtml } from '@/utils/attachmentMeta'

const LANG_BY_EXT = {
  '.js': 'javascript', '.jsx': 'javascript', '.ts': 'typescript', '.tsx': 'typescript',
  '.py': 'python', '.go': 'go', '.java': 'java', '.c': 'c', '.h': 'c', '.cpp': 'cpp', '.hpp': 'cpp',
  '.cs': 'csharp', '.rb': 'ruby', '.rs': 'rust', '.php': 'php', '.sh': 'bash', '.bat': 'dos', '.ps1': 'powershell',
  '.sql': 'sql', '.json': 'json', '.xml': 'xml', '.yaml': 'yaml', '.yml': 'yaml', '.toml': 'ini', '.ini': 'ini', '.conf': 'ini',
  '.md': 'markdown', '.csv': 'plaintext', '.txt': 'plaintext', '.log': 'plaintext'
}

export function languageForExt(ext = '') {
  const candidate = LANG_BY_EXT[String(ext).toLowerCase()] || 'plaintext'
  try {
    if (lowlight.registered(candidate)) return candidate
  } catch { /* fall through */ }
  return 'plaintext'
}

function renderHastNode(node) {
  if (!node) return ''
  if (node.type === 'text') return escapeHtml(node.value || '')
  if (node.type === 'root') return renderChildren(node)
  if (node.type !== 'element') return ''
  const tag = String(node.tagName || 'span').toLowerCase()
  if (tag !== 'span' && tag !== 'br') return renderChildren(node)
  if (tag === 'br') return '\n'
  const classes = Array.isArray(node.properties?.className)
    ? node.properties.className
    : String(node.properties?.className || '').split(/\s+/)
  const safeClass = classes.filter(c => /^[a-zA-Z0-9_-]+$/.test(c)).join(' ')
  return `<span${safeClass ? ` class="${safeClass}"` : ''}>${renderChildren(node)}</span>`
}

function renderChildren(node) {
  return (node.children || []).map(renderHastNode).join('')
}

export function highlightCode(code, ext = '') {
  const text = String(code ?? '')
  const lang = languageForExt(ext)
  try {
    const tree = lowlight.highlight(lang, text)
    const html = renderHastNode(tree)
    return html || escapeHtml(text)
  } catch {
    return escapeHtml(text)
  }
}

export function formatStructuredText(text, ext = '') {
  const raw = String(text ?? '')
  const lower = String(ext).toLowerCase()
  if (lower === '.json') {
    try {
      return JSON.stringify(JSON.parse(raw), null, 2)
    } catch {
      return raw
    }
  }
  return raw
}

let mdPurify = null
function getMdPurify() {
  if (mdPurify) return mdPurify
  const inst = typeof window !== 'undefined' && typeof DOMPurify === 'function' ? DOMPurify(window) : DOMPurify
  inst.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'A' && node.getAttribute('href')) {
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer')
    }
    if (node.tagName === 'INPUT') node.remove()
    if (node.tagName === 'IMG') {
      const src = node.getAttribute('src') || ''
      if (!/^(?:https?:\/\/|\/)/i.test(src)) node.remove()
    }
  })
  mdPurify = inst
  return inst
}

export function renderMarkdownSafe(source) {
  const html = marked.parse(String(source || ''), { gfm: true, breaks: false, async: false })
  return getMdPurify().sanitize(html, {
    ALLOWED_TAGS: ['h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'p', 'br', 'hr', 'strong', 'em', 'del', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'a', 'img'],
    ALLOWED_ATTR: ['href', 'title', 'alt', 'src', 'target', 'rel'],
    ALLOW_DATA_ATTR: false,
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto):|\/(?!\/)|#|[^a-z]|[a-z+.-]+(?:[^a-z+.\-:]|$))/i
  })
}

export function splitLinesWithNumbers(code, maxLines = 3000) {
  const lines = String(code ?? '').split(/\r?\n/)
  const clipped = lines.length > maxLines
  return { text: lines.slice(0, maxLines).join('\n'), totalLines: lines.length, clipped }
}

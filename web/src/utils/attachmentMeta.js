import { IC } from '@/components/editor/icons'
import { isUploadUrl, toDisplayUrl } from '@/utils/uploadUrl'

export const ATTACHMENT_TYPE_META = {
  pdf: { label: 'PDF 文档', icon: 'filePdf', color: '#dc2626' },
  word: { label: 'Word 文档', icon: 'fileWord', color: '#2563eb' },
  excel: { label: 'Excel 表格', icon: 'fileExcel', color: '#16a34a' },
  ppt: { label: 'PPT 演示文稿', icon: 'filePpt', color: '#ea580c' },
  image: { label: '图片', icon: 'fileImage', color: '#0891b2' },
  text: { label: '文本文件', icon: 'fileText', color: '#475569' },
  markdown: { label: 'Markdown 文档', icon: 'fileText', color: '#475569' },
  data: { label: '数据文件', icon: 'fileCode', color: '#7c3aed' },
  source: { label: '源码文件', icon: 'fileCode', color: '#7c3aed' },
  audio: { label: '音频', icon: 'fileAudio', color: '#db2777' },
  video: { label: '视频', icon: 'fileVideo', color: '#9333ea' },
  archive: { label: '压缩包', icon: 'fileArchive', color: '#b45309' },
  unknown: { label: '未知文件', icon: 'fileUnknown', color: '#64748b' }
}

const EXT_TYPES = {
  '.pdf': 'pdf',
  '.doc': 'word', '.docx': 'word',
  '.xls': 'excel', '.xlsx': 'excel',
  '.ppt': 'ppt', '.pptx': 'ppt',
  '.jpg': 'image', '.jpeg': 'image', '.png': 'image', '.apng': 'image', '.gif': 'image', '.webp': 'image', '.bmp': 'image',
  '.txt': 'text', '.log': 'text', '.csv': 'text', '.ini': 'text', '.conf': 'text',
  '.md': 'markdown',
  '.json': 'data', '.xml': 'data', '.yaml': 'data', '.yml': 'data', '.toml': 'data',
  '.sql': 'source', '.py': 'source', '.go': 'source', '.java': 'source', '.c': 'source', '.h': 'source',
  '.cpp': 'source', '.hpp': 'source', '.cs': 'source', '.rb': 'source', '.rs': 'source', '.php': 'source',
  '.ts': 'source', '.tsx': 'source', '.jsx': 'source', '.js': 'source', '.sh': 'source', '.bat': 'source', '.ps1': 'source',
  '.mp3': 'audio', '.wav': 'audio', '.m4a': 'audio', '.ogg': 'audio', '.flac': 'audio', '.aac': 'audio',
  '.mp4': 'video', '.mov': 'video', '.webm': 'video', '.m4v': 'video', '.mkv': 'video',
  '.zip': 'archive', '.7z': 'archive', '.rar': 'archive', '.tar': 'archive', '.gz': 'archive'
}

export const SOURCE_EXTS = ['.sql', '.py', '.go', '.java', '.c', '.h', '.cpp', '.hpp', '.cs', '.rb', '.rs', '.php', '.ts', '.tsx', '.jsx', '.js', '.sh', '.bat', '.ps1']
export const TEXT_EXTS = ['.txt', '.log', '.csv', '.ini', '.conf']
export const DATA_EXTS = ['.json', '.xml', '.yaml', '.yml', '.toml']

export function extOfName(name = '') {
  const clean = String(name).split(/[?#]/)[0]
  const idx = clean.lastIndexOf('.')
  return idx >= 0 ? clean.slice(idx).toLowerCase() : ''
}

export function formatFileSize(bytes) {
  const n = Number(bytes)
  if (!Number.isFinite(n) || n <= 0) return '0 B'
  if (n < 1024) return `${Math.round(n)} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export function attachmentCategory(ext = '', mime = '') {
  const e = String(ext || '').toLowerCase()
  if (EXT_TYPES[e]) return EXT_TYPES[e]
  const m = String(mime || '').toLowerCase().split(';')[0].trim()
  if (m === 'application/pdf') return 'pdf'
  if (m.includes('word') || m === 'application/msword') return 'word'
  if (m.includes('excel') || m.includes('spreadsheet') || m === 'application/vnd.ms-excel') return 'excel'
  if (m.includes('powerpoint') || m.includes('presentation') || m === 'application/vnd.ms-powerpoint') return 'ppt'
  if (m.startsWith('image/')) return 'image'
  if (m === 'text/markdown') return 'markdown'
  if (m === 'application/json' || m === 'application/xml' || m === 'application/yaml' || m === 'application/toml') return 'data'
  if (m.startsWith('text/')) return 'text'
  if (m.startsWith('audio/')) return 'audio'
  if (m.startsWith('video/')) return 'video'
  if (m.includes('zip') || m.includes('7z') || m.includes('rar') || m.includes('tar') || m.includes('gzip')) return 'archive'
  return 'unknown'
}

export function metaForType(category) {
  return ATTACHMENT_TYPE_META[category] || ATTACHMENT_TYPE_META.unknown
}

export function parseAttachmentFilename(href = '') {
  const raw = String(href || '').split(/[?#]/)[0]
  const idx = raw.lastIndexOf('/')
  const seg = idx >= 0 ? raw.slice(idx + 1) : raw
  try {
    return decodeURIComponent(seg)
  } catch {
    return seg
  }
}

function stripLegacyCardText(text = '') {
  return String(text || '').replace(/^[\s\u{1F4CE}]+/u, '').replace(/\s+/g, ' ').trim()
}

function parseLegacyNameAndSize(text = '') {
  const clean = stripLegacyCardText(text)
  const m = clean.match(/^(.*?)\s*\(([^()]*)\)\s*$/)
  if (m && /\b(?:B|KB|MB|GB|TB)$/i.test(m[2].trim())) {
    return { name: m[1].trim(), sizeText: m[2].trim() }
  }
  return { name: clean, sizeText: '' }
}

export function buildAttachmentMeta(input = {}) {
  const {
    href = '',
    url = '',
    filename = '',
    name = '',
    originalName = '',
    size = null,
    sizeText = '',
    mime = '',
    text = ''
  } = input
  const sourceHref = href || url || (filename ? `/uploads/${encodeURIComponent(filename)}?download=1` : '')
  const parsedFilename = filename || parseAttachmentFilename(sourceHref)
  const legacy = parseLegacyNameAndSize(text)
  const ext = extOfName(name || originalName || legacy.name || parsedFilename)
  const category = attachmentCategory(ext, mime)
  const typeMeta = metaForType(category)
  const numericSize = Number.isFinite(Number(size)) && size !== null && size !== '' ? Number(size) : null
  const cleanName = String(originalName || name || legacy.name || parsedFilename || '未命名附件')
  return {
    href: toDisplayUrl(sourceHref),
    storageHref: sourceHref.startsWith('/uploads/') ? sourceHref : `/uploads/${encodeURIComponent(parsedFilename)}${sourceHref.includes('?download=1') ? '?download=1' : ''}`,
    filename: parsedFilename,
    name: cleanName,
    ext,
    category,
    typeLabel: typeMeta.label,
    icon: typeMeta.icon,
    color: typeMeta.color,
    size: numericSize,
    sizeText: numericSize !== null && numericSize >= 0 ? formatFileSize(numericSize) : (legacy.sizeText || sizeText || ''),
    mime: String(mime || '')
  }
}

export function downloadHrefFor(href = '') {
  const base = toDisplayUrl(String(href || '').split('#')[0])
  const clean = base.split('?')[0]
  return `${clean}?download=1`
}

export function previewHrefFor(href = '') {
  const clean = toDisplayUrl(String(href || '').split('#')[0].split('?')[0])
  return `${clean}?preview=1`
}

export function escapeHtml(value = '') {
  return String(value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

export function attachmentDownloadName(filename = '', fallback = 'attachment') {
  const name = String(filename || '').trim()
  if (!name) return fallback
  return name.replace(/[\r\n/\\]/g, '_')
}

export function copyText(text) {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    return navigator.clipboard.writeText(text)
  }
  return Promise.reject(new Error('clipboard unavailable'))
}

export function openDownload(meta) {
  if (typeof document === 'undefined') return
  const a = document.createElement('a')
  a.href = downloadHrefFor(meta.href || meta.url || meta.storageHref)
  const display = attachmentDownloadName(meta.name || '')
  const stored = attachmentDownloadName(meta.filename || '')
  if (display && extOfName(display)) a.download = display
  else if (display && extOfName(stored)) a.download = `${display}${extOfName(stored)}`
  else if (stored) a.download = stored
  a.rel = 'noopener'
  a.style.display = 'none'
  document.body.appendChild(a)
  a.click()
  a.remove()
}

export function renderAttachmentCardHtml(input = {}) {
  const meta = buildAttachmentMeta(input)
  const iconSvg = IC[meta.icon] || IC.fileUnknown
  const name = escapeHtml(meta.name)
  const typeLabel = escapeHtml(meta.typeLabel)
  const sizeHtml = meta.sizeText ? `<span class="sn-att-size">${escapeHtml(meta.sizeText)}</span>` : ''
  const title = escapeHtml(`${meta.typeLabel}${meta.sizeText ? ' · ' + meta.sizeText : ''}`)
  return `<span class="sn-attachment-card sn-attachment-static" role="button" tabindex="0" data-attachment-href="${escapeHtml(meta.href)}" data-attachment-filename="${escapeHtml(meta.filename)}" data-attachment-name="${escapeHtml(meta.name)}" data-attachment-size="${meta.size !== null ? meta.size : ''}" data-attachment-mime="${escapeHtml(meta.mime)}" title="${title}">` +
    `<span class="sn-att-icon" style="color:${meta.color}" aria-hidden="true">${iconSvg}</span>` +
    `<span class="sn-att-main"><span class="sn-att-name">${name}</span><span class="sn-att-meta"><span class="sn-att-type">${typeLabel}</span>${sizeHtml}</span></span>` +
    `<span class="sn-att-actions">` +
    `<button type="button" class="sn-att-action sn-att-download" data-attachment-action="download" title="下载附件" aria-label="下载附件">${IC.download}</button>` +
    `<button type="button" class="sn-att-action sn-att-more" data-attachment-action="menu" title="更多操作" aria-label="更多操作">${IC.more}</button>` +
    `</span>` +
    `<span class="sn-att-menu" role="menu">` +
    `<button type="button" role="menuitem" data-attachment-action="preview">打开预览</button>` +
    `<button type="button" role="menuitem" data-attachment-action="copy-name">复制文件名</button>` +
    `<button type="button" role="menuitem" data-attachment-action="copy-link">复制附件链接</button>` +
    `</span>` +
    `</span>`
}

export function parseCardElement(card) {
  if (!card) return buildAttachmentMeta({})
  const href = card.getAttribute?.('data-attachment-href') || card.getAttribute?.('href') || card.querySelector?.('a')?.getAttribute?.('href') || ''
  const text = card.textContent || ''
  return buildAttachmentMeta({
    href,
    filename: card.getAttribute?.('data-attachment-filename') || '',
    name: card.getAttribute?.('data-attachment-name') || '',
    size: card.getAttribute?.('data-attachment-size') || null,
    mime: card.getAttribute?.('data-attachment-mime') || '',
    text
  })
}

export { isUploadUrl, toDisplayUrl }

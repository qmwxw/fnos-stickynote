import api from '@/api/request'
import { buildAttachmentMeta, escapeHtml, formatFileSize } from '@/utils/attachmentMeta'

export { formatFileSize }

export const ATTACHMENT_EXTS = [
  '.pdf', '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx', '.key',
  '.zip', '.7z', '.rar', '.txt', '.md', '.csv', '.json', '.log', '.xml',
  '.yaml', '.yml', '.ini', '.conf', '.toml', '.sql', '.py', '.go', '.java',
  '.c', '.h', '.cpp', '.hpp', '.cs', '.rb', '.rs', '.php', '.ts', '.tsx',
  '.jsx', '.sh', '.bat', '.ps1',
  '.mp3', '.wav', '.mp4', '.mov', '.m4a', '.webm',
  '.jpg', '.jpeg', '.png', '.apng', '.gif', '.webp'
]

export const ATTACHMENT_ACCEPT = ATTACHMENT_EXTS.join(',')
export const MAX_ATTACHMENT_BYTES = 30 * 1024 * 1024

function extOf (name) {
  const m = /\.([a-zA-Z0-9]+)$/.exec(String(name || ''))
  return m ? '.' + m[1].toLowerCase() : ''
}

export function isSupportedAttachmentFile (file) {
  if (!file) return false
  return ATTACHMENT_EXTS.includes(extOf(file.name))
}

export async function uploadAttachmentFile (file, { onProgress, signal } = {}) {
  if (!file) throw new Error('未选择附件')
  if (!isSupportedAttachmentFile(file)) throw new Error('不支持该文件类型')
  if (file.size > MAX_ATTACHMENT_BYTES) {
    throw new Error(`文件过大：单文件最大 ${Math.round(MAX_ATTACHMENT_BYTES / 1024 / 1024)}MB`)
  }
  const form = new FormData()
  form.append('file', file)
  const { data } = await api.post('/upload', form, {
    signal,
    headers: { 'Content-Type': 'multipart/form-data' },
    onUploadProgress: (evt) => {
      if (!onProgress) return
      const total = evt.total || file.size || 0
      const percent = total > 0 ? Math.min(100, Math.round((evt.loaded / total) * 100)) : 0
      onProgress(percent)
    }
  })
  if (!/^\/uploads\/[A-Za-z0-9][A-Za-z0-9._-]*\.[A-Za-z0-9]{1,10}$/.test(data?.url || '')) {
    throw new Error('附件上传失败')
  }
  return {
    url: data.url,
    filename: data.filename || data.url.slice('/uploads/'.length),
    originalName: data.original_name || file.name,
    size: data.size ?? file.size,
    mime: data.mime || file.type || 'application/octet-stream',
    sha256: data.sha256 || ''
  }
}

export function attachmentCardHtml (meta = {}) {
  const filename = meta.filename || ''
  const built = buildAttachmentMeta({
    href: `/uploads/${encodeURIComponent(filename)}?download=1`,
    filename,
    originalName: meta.originalName || filename || '附件',
    size: meta.size,
    mime: meta.mime || ''
  })
  const attrs = [
    `href="/uploads/${escapeHtml(encodeURIComponent(built.filename))}?download=1"`,
    'class="sn-attachment-card"',
    `data-attachment-name="${escapeHtml(built.name)}"`,
    `data-attachment-size="${built.size !== null ? built.size : ''}"`,
    `data-attachment-mime="${escapeHtml(built.mime)}"`
  ].join(' ')
  return `<a ${attrs}>${escapeHtml(built.name)}</a>`
}

export function isEditorUsableForUpload (editor) {
  return Boolean(editor && !editor.isDestroyed)
}

export function insertAttachmentCard (editor, meta) {
  if (!isEditorUsableForUpload(editor)) return false
  editor.chain().focus().insertContent(attachmentCardHtml(meta)).run()
  return true
}

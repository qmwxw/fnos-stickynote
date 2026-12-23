import { getAccessToken, PERSONAL_APP_HEADER, PERSONAL_APP_ID } from '@/api/request'
import { previewHrefFor, downloadHrefFor } from '@/utils/attachmentMeta'

export function attachmentAuthHeaders(extra = {}) {
  const headers = { [PERSONAL_APP_HEADER]: PERSONAL_APP_ID, ...extra }
  const token = getAccessToken()
  if (token) headers.Authorization = `Bearer ${token}`
  return headers
}

export async function fetchAttachmentResponse(href, { preview = true, signal } = {}) {
  const url = preview ? previewHrefFor(href) : downloadHrefFor(href)
  return fetch(url, {
    method: 'GET',
    credentials: 'same-origin',
    headers: attachmentAuthHeaders(),
    signal
  })
}

export async function fetchAttachmentBuffer(href, { maxBytes = 30 * 1024 * 1024, signal } = {}) {
  const res = await fetchAttachmentResponse(href, { preview: true, signal })
  if (!res.ok) throw new Error(res.status === 403 || res.status === 404 ? '无权限访问或附件不存在' : `加载失败（HTTP ${res.status}）`)
  const len = Number(res.headers.get('content-length') || 0)
  if (len > maxBytes) throw new Error(`文件过大（超过 ${Math.round(maxBytes / 1024 / 1024)} MB 预览上限），请下载查看`)
  if (!res.body) {
    const buf = await res.arrayBuffer()
    if (buf.byteLength > maxBytes) throw new Error('文件过大，请下载查看')
    return buf
  }
  const reader = res.body.getReader()
  const chunks = []
  let total = 0
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    total += value.byteLength
    if (total > maxBytes) {
      try { await reader.cancel() } catch { /* ignore */ }
      throw new Error(`文件过大（超过 ${Math.round(maxBytes / 1024 / 1024)} MB 预览上限），请下载查看`)
    }
    chunks.push(value)
  }
  const out = new Uint8Array(total)
  let offset = 0
  for (const chunk of chunks) {
    out.set(chunk, offset)
    offset += chunk.byteLength
  }
  return out.buffer
}

export async function fetchAttachmentText(href, { maxBytes = 2 * 1024 * 1024, signal } = {}) {
  const buf = await fetchAttachmentBuffer(href, { maxBytes, signal })
  return new TextDecoder('utf-8', { fatal: false }).decode(buf)
}

/**
 * imageDetect.js — v2.7.5 动图二进制帧探测与剪贴板/HTML 内嵌图片识别工具（零外部依赖）。
 *
 * 覆盖格式：GIF（GIF87a/89a）、动态 WebP（VP8X 动画标记位 / ANIM chunk）、APNG（IDAT 前 acTL chunk）。
 * 用于在前端压缩前精准保护动图不被 Canvas 拍扁为单帧静图，同时处理无后缀/空 MIME 剪贴板文件。
 */

export const MAX_IMAGE_UPLOAD_BYTES = 30 * 1024 * 1024

export const ALLOWED_IMAGE_EXTS = ['.jpg', '.jpeg', '.png', '.apng', '.gif', '.webp']

export const MIME_TO_EXT = {
  'image/jpeg': '.jpg',
  'image/jpg': '.jpg',
  'image/png': '.png',
  'image/apng': '.apng',
  'image/gif': '.gif',
  'image/webp': '.webp'
}

function asciiAt(bytes, offset, len) {
  if (!bytes || offset + len > bytes.length) return ''
  let s = ''
  for (let i = 0; i < len; i++) {
    s += String.fromCharCode(bytes[offset + i])
  }
  return s
}

/** 从文件头魔数嗅探真实图片 MIME（仅限白名单位图/动图，排除 SVG）。 */
export function detectImageMimeFromBytes(bytes) {
  if (!bytes || bytes.length < 12) return ''
  const head6 = asciiAt(bytes, 0, 6)
  if (head6 === 'GIF87a' || head6 === 'GIF89a') return 'image/gif'
  if (
    bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47 &&
    bytes[4] === 0x0d && bytes[5] === 0x0a && bytes[6] === 0x1a && bytes[7] === 0x0a
  ) {
    return 'image/png'
  }
  if (bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'image/jpeg'
  }
  if (asciiAt(bytes, 0, 4) === 'RIFF' && asciiAt(bytes, 8, 4) === 'WEBP') {
    return 'image/webp'
  }
  return ''
}

/** 检查 WebP 字节头是否携带动画标记（VP8X bit 1 或 ANIM/ANMF chunk）。 */
export function isAnimatedWebPBytes(bytes) {
  if (!bytes || bytes.length < 21) return false
  if (asciiAt(bytes, 0, 4) !== 'RIFF' || asciiAt(bytes, 8, 4) !== 'WEBP') return false
  let pos = 12
  while (pos + 8 <= bytes.length) {
    const fourCC = asciiAt(bytes, pos, 4)
    const size = (bytes[pos + 4] | (bytes[pos + 5] << 8) | (bytes[pos + 6] << 16) | (bytes[pos + 7] << 24)) >>> 0
    if (fourCC === 'VP8X' && pos + 9 <= bytes.length) {
      if ((bytes[pos + 8] & 0x02) !== 0) return true
    }
    if (fourCC === 'ANIM' || fourCC === 'ANMF') return true
    const step = 8 + size + (size & 1)
    if (step <= 8) break
    pos += step
  }
  return false
}

/** 检查 PNG 字节流在 IDAT 之前是否存在 APNG 动画控制块 acTL。 */
export function isAnimatedPNGBytes(bytes) {
  if (!bytes || bytes.length < 24) return false
  if (detectImageMimeFromBytes(bytes) !== 'image/png') return false
  let pos = 8
  while (pos + 8 <= bytes.length) {
    const len = ((bytes[pos] << 24) | (bytes[pos + 1] << 16) | (bytes[pos + 2] << 8) | bytes[pos + 3]) >>> 0
    const type = asciiAt(bytes, pos + 4, 4)
    if (type === 'acTL') return true
    if (type === 'IDAT' || type === 'IEND') return false
    const next = pos + 12 + len
    if (next <= pos) break
    pos = next
  }
  return false
}

/** 判断字节序列是否属于动图（GIF / 动态 WebP / APNG）。 */
export function isAnimatedBytes(bytes, mimeHint = '') {
  const mime = detectImageMimeFromBytes(bytes) || (mimeHint || '').toLowerCase()
  if (mime === 'image/gif' || mime === 'image/apng') return true
  if (mime === 'image/webp') return isAnimatedWebPBytes(bytes)
  if (mime === 'image/png') return isAnimatedPNGBytes(bytes)
  return false
}

/** 异步检测 File/Blob 是否为动图（仅读取前 64KB 头部，开销极低）。 */
export async function isAnimatedImage(file) {
  if (!file) return false
  const mime = (file.type || '').toLowerCase()
  const name = (file.name || '').toLowerCase()
  if (mime === 'image/gif' || mime === 'image/apng' || name.endsWith('.gif') || name.endsWith('.apng')) {
    return true
  }
  if (mime === 'image/jpeg' || mime === 'image/jpg' || name.endsWith('.jpg') || name.endsWith('.jpeg')) {
    return false
  }
  try {
    const headBlob = typeof file.slice === 'function' ? file.slice(0, 65536) : file
    const buf = typeof headBlob.arrayBuffer === 'function'
      ? await headBlob.arrayBuffer()
      : await new Response(headBlob).arrayBuffer()
    return isAnimatedBytes(new Uint8Array(buf), mime)
  } catch {
    return false
  }
}

/** 判断文件是否为可上传图片（兼容空 MIME 仅凭扩展名，明确排除 SVG）。 */
export function isUploadableImageFile(file) {
  if (!file) return false
  const mime = (file.type || '').toLowerCase()
  if (mime === 'image/svg+xml') return false
  if (mime && MIME_TO_EXT[mime]) return true
  const name = (file.name || '').toLowerCase()
  return ALLOWED_IMAGE_EXTS.some(ext => name.endsWith(ext))
}

/**
 * 规范化待上传图片的 File 名称与 MIME：
 * - 剪贴板粘贴的 Blob 常缺少后缀（如 "blob" / "image"）或 MIME 为空；
 * - 后端按扩展名与文件头交叉校验，此处确保扩展名与真实类型一致。
 */
export async function normalizeUploadImageFile(file) {
  if (!file) return file
  let mime = (file.type || '').toLowerCase()
  if (mime === 'image/jpg') mime = 'image/jpeg'

  let sniffed = ''
  try {
    const headBlob = typeof file.slice === 'function' ? file.slice(0, 64) : file
    const buf = typeof headBlob.arrayBuffer === 'function'
      ? await headBlob.arrayBuffer()
      : await new Response(headBlob).arrayBuffer()
    sniffed = detectImageMimeFromBytes(new Uint8Array(buf))
  } catch { /* ignore */ }

  const effectiveMime = sniffed || mime
  const name = file.name || ''
  const dot = name.lastIndexOf('.')
  const curExt = dot >= 0 ? name.slice(dot).toLowerCase() : ''

  // APNG 扩展名与 image/png 兼容；其余按有效 MIME 补齐或修正缺失后缀
  let wantExt = curExt
  if (!ALLOWED_IMAGE_EXTS.includes(curExt)) {
    wantExt = MIME_TO_EXT[effectiveMime] || '.png'
  } else if (curExt === '.apng' && effectiveMime === 'image/png') {
    wantExt = '.apng'
  } else if (sniffed && MIME_TO_EXT[sniffed] && curExt !== MIME_TO_EXT[sniffed] && !(curExt === '.jpeg' && sniffed === 'image/jpeg')) {
    wantExt = MIME_TO_EXT[sniffed]
  }

  const baseName = (dot > 0 ? name.slice(0, dot) : name) || 'pasted-image'
  const finalName = baseName + wantExt
  const finalMime = effectiveMime || file.type || 'image/png'

  if (file instanceof File && file.name === finalName && (file.type || '').toLowerCase() === finalMime) {
    return file
  }
  return new File([file], finalName, { type: finalMime })
}

/** 将 data:image/...;base64,... 字符串解码为可上传的 File；不支持或无效返回 null。 */
export function dataUriToImageFile(dataUri, index = 0) {
  if (!dataUri || typeof dataUri !== 'string') return null
  const m = dataUri.trim().match(/^data:(image\/[a-z0-9.+-]+);base64,([\s\S]+)$/i)
  if (!m) return null
  const mime = m[1].toLowerCase()
  const ext = MIME_TO_EXT[mime]
  if (!ext) return null
  const b64 = m[2].replace(/\s+/g, '')
  if (!b64) return null
  const estimated = Math.floor((b64.length * 3) / 4)
  if (estimated <= 0 || estimated > MAX_IMAGE_UPLOAD_BYTES) return null
  try {
    const bin = atob(b64)
    const bytes = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
    const finalMime = mime === 'image/jpg' ? 'image/jpeg' : mime
    return new File([bytes], `pasted-${index + 1}${ext}`, { type: finalMime })
  } catch {
    return null
  }
}

/** 检测 HTML 字符串中是否包含 data:image/ 内嵌图（含是否含动图）或外链图片。 */
export function inspectHtmlImages(html) {
  const result = { hasDataImage: false, hasAnimatedDataImage: false, hasExternalImage: false, imgCount: 0 }
  if (!html || typeof html !== 'string' || !/<img\b/i.test(html)) return result
  if (typeof DOMParser === 'undefined') return result
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const imgs = doc.querySelectorAll('img')
    result.imgCount = imgs.length
    for (const img of imgs) {
      const src = (img.getAttribute('src') || '').trim()
      if (!src) continue
      const lower = src.toLowerCase()
      if (lower.startsWith('data:image/')) {
        result.hasDataImage = true
        if (lower.startsWith('data:image/gif;') || lower.startsWith('data:image/apng;')) {
          result.hasAnimatedDataImage = true
        } else if (lower.startsWith('data:image/webp;') || lower.startsWith('data:image/png;')) {
          // 仅解码头部检测是否动图 WebP / APNG
          const comma = src.indexOf(',')
          if (comma > 0) {
            const headB64 = src.slice(comma + 1, comma + 1 + 4096).replace(/\s+/g, '')
            const aligned = headB64.slice(0, headB64.length - (headB64.length % 4))
            try {
              const bin = atob(aligned)
              const bytes = new Uint8Array(bin.length)
              for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
              if (isAnimatedBytes(bytes, lower.startsWith('data:image/webp;') ? 'image/webp' : 'image/png')) {
                result.hasAnimatedDataImage = true
              }
            } catch { /* ignore */ }
          }
        }
      } else if (/^https?:\/\//i.test(src)) {
        result.hasExternalImage = true
      }
    }
  } catch { /* ignore */ }
  return result
}

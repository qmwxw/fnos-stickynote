import { unzipSync, strFromU8 } from 'fflate'

export const OFFICE_LIMITS = {
  maxArchiveBytes: 25 * 1024 * 1024,
  maxEntries: 2000,
  maxTotalUncompressed: 120 * 1024 * 1024,
  maxExtractEntries: 600,
  maxExtractBytes: 40 * 1024 * 1024,
  maxSingleEntryBytes: 12 * 1024 * 1024,
  maxRatio: 200,
  maxSheets: 20,
  maxRows: 2000,
  maxCols: 100,
  maxSlides: 200,
  maxMediaFiles: 60,
  maxMediaBytes: 20 * 1024 * 1024,
  maxBlocks: 5000,
  maxCellChars: 500
}

export const OFFICE_SUPPORT_NOTE = {
  docx: '支持正文段落、标题、简单表格与内嵌 PNG/JPEG/GIF/WebP 图片；复杂分栏、页眉页脚、批注、修订与精确分页不还原。',
  xlsx: '支持工作表切换与前 100 列 × 2000 行单元格值（含共享字符串）；不计算公式，不还原图表、样式与宏。',
  pptx: '支持幻灯片切换、文本框文字与内嵌位图图片；不还原动画、切换、精确排版与图表。',
  zip: '仅安全列出压缩包内目录、名称与大小，不在浏览器中解压或执行内容。',
  legacy: '旧版二进制 Office 格式（.doc/.xls/.ppt）暂不支持浏览器内预览，请下载后使用本地 Office 查看。',
  unsupported: '该压缩格式暂不支持浏览器内在线预览，请下载后使用本地工具查看。'
}

function readU16(view, off) { return view.getUint16(off, true) }
function readU32(view, off) { return view.getUint32(off, true) }

export function parseZipDirectory(u8) {
  if (!u8 || u8.byteLength < 22) throw new Error('压缩包损坏或不是有效 ZIP')
  const view = new DataView(u8.buffer, u8.byteOffset, u8.byteLength)
  const text = (start, len) => {
    const bytes = u8.subarray(start, start + len)
    return new TextDecoder('utf-8', { fatal: false }).decode(bytes)
  }
  let eocd = -1
  const min = Math.max(0, u8.byteLength - 65557)
  for (let i = u8.byteLength - 22; i >= min; i--) {
    if (readU32(view, i) === 0x06054b50) { eocd = i; break }
  }
  if (eocd < 0) throw new Error('压缩包目录损坏')
  const totalEntries = readU16(view, eocd + 10)
  const cdOffset = readU32(view, eocd + 16)
  if (totalEntries > OFFICE_LIMITS.maxEntries) throw new Error(`压缩包条目过多（超过 ${OFFICE_LIMITS.maxEntries}）`)
  if (cdOffset < 0 || cdOffset >= u8.byteLength) throw new Error('压缩包目录偏移非法')
  let off = cdOffset
  const entries = []
  let totalUncompressed = 0
  let totalCompressed = 0
  for (let i = 0; i < totalEntries; i++) {
    if (off + 46 > u8.byteLength || readU32(view, off) !== 0x02014b50) {
      throw new Error('压缩包目录结构损坏')
    }
    const flags = readU16(view, off + 8)
    const compression = readU16(view, off + 10)
    const compressedSize = readU32(view, off + 20)
    const uncompressedSize = readU32(view, off + 24)
    const nameLen = readU16(view, off + 28)
    const extraLen = readU16(view, off + 30)
    const commentLen = readU16(view, off + 32)
    if (off + 46 + nameLen + extraLen + commentLen > u8.byteLength) throw new Error('压缩包目录越界')
    if (flags & 0x1) throw new Error('不支持加密 ZIP 压缩包')
    if (compression !== 0 && compression !== 8) throw new Error('压缩包使用了不支持的压缩算法')
    const name = text(off + 46, nameLen).replace(/\\/g, '/')
    if (name.length > 512) throw new Error('压缩包内文件名过长')
    const isDir = name.endsWith('/')
    const ratio = uncompressedSize > 0 && compressedSize > 0 ? uncompressedSize / compressedSize : 1
    if (uncompressedSize > OFFICE_LIMITS.maxSingleEntryBytes) throw new Error('压缩包内单个文件超过安全上限')
    if (ratio > OFFICE_LIMITS.maxRatio && uncompressedSize > 2 * 1024 * 1024) throw new Error('压缩包疑似异常高压缩比（zip bomb 防护）')
    totalUncompressed += uncompressedSize
    totalCompressed += compressedSize
    if (totalUncompressed > OFFICE_LIMITS.maxTotalUncompressed) throw new Error('压缩包解压总大小超过安全上限')
    entries.push({ name, isDir, compressedSize, uncompressedSize, compression })
    off += 46 + nameLen + extraLen + commentLen
  }
  if (totalUncompressed > 0 && totalCompressed > 0 && totalUncompressed / totalCompressed > OFFICE_LIMITS.maxRatio * 2 && totalUncompressed > 5 * 1024 * 1024) {
    throw new Error('压缩包整体压缩比异常（zip bomb 防护）')
  }
  return entries
}

export function extractZipSafely(u8, filterFn) {
  parseZipDirectory(u8)
  let count = 0
  let total = 0
  const extracted = unzipSync(u8, {
    filter: (file) => {
      if (file.name.endsWith('/')) return false
      if (!filterFn(file.name, file)) return false
      if (!Number.isFinite(file.originalSize) || file.originalSize > OFFICE_LIMITS.maxSingleEntryBytes) {
        throw new Error('压缩包内文件超过安全上限')
      }
      count += 1
      total += file.originalSize
      if (count > OFFICE_LIMITS.maxExtractEntries || total > OFFICE_LIMITS.maxExtractBytes) {
        throw new Error('压缩包提取内容超过安全上限')
      }
      return true
    }
  })
  const out = {}
  for (const [name, bytes] of Object.entries(extracted)) out[name] = bytes
  return out
}

function parseXml(text, label = 'XML') {
  const doc = new DOMParser().parseFromString(text, 'application/xml')
  if (doc.getElementsByTagName('parsererror').length) throw new Error(`${label} 解析失败`)
  return doc
}

function byTag(doc, tag) {
  const list = doc.getElementsByTagName(tag)
  return Array.from(list)
}

function xmlText(el) {
  return byTag(el, 'w:t').map(n => n.textContent || '').join('')
}

function attr(el, name) {
  if (!el) return ''
  for (const a of Array.from(el.attributes || [])) {
    if (a.name === name) return a.value
  }
  for (const a of Array.from(el.attributes || [])) {
    if (a.localName === name) return a.value
  }
  return ''
}

function attrExact(el, name) {
  if (!el) return ''
  for (const a of Array.from(el.attributes || [])) {
    if (a.name === name) return a.value
  }
  return ''
}

function readRels(bytes, baseDir) {
  if (!bytes) return {}
  const doc = parseXml(strFromU8(bytes), '关系定义')
  const out = {}
  for (const rel of Array.from(doc.getElementsByTagName('*'))) {
    if ((rel.localName || rel.tagName) !== 'Relationship') continue
    const id = attr(rel, 'Id')
    const target = attr(rel, 'Target').replace(/\\/g, '/')
    if (!id || !target || /^https?:/i.test(target)) continue
    const parts = (baseDir ? baseDir.split('/') : []).filter(Boolean)
    for (const seg of target.split('/')) {
      if (!seg || seg === '.') continue
      if (seg === '..') parts.pop()
      else parts.push(seg)
    }
    out[id] = parts.join('/')
  }
  return out
}

function safeBlobUrl(bytes, path) {
  const ext = (path.split('.').pop() || '').toLowerCase()
  const mime = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp', apng: 'image/png' }[ext]
  if (!mime) return ''
  if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') return ''
  return URL.createObjectURL(new Blob([bytes], { type: mime }))
}

export function parseDocx(buffer) {
  const files = extractZipSafely(new Uint8Array(buffer), name => (
    name === 'word/document.xml' || name === 'word/_rels/document.xml.rels' ||
    (/^word\/media\/[^/]+\.(?:png|jpe?g|gif|webp|apng)$/i.test(name))
  ))
  const docBytes = files['word/document.xml']
  if (!docBytes) throw new Error('DOCX 缺少正文内容')
  const doc = parseXml(strFromU8(docBytes), 'DOCX 正文')
  const rels = readRels(files['word/_rels/document.xml.rels'], 'word')
  const mediaUrls = {}
  for (const [name, bytes] of Object.entries(files)) {
    if (!name.startsWith('word/media/')) continue
    mediaUrls[name] = safeBlobUrl(bytes, name)
  }
  const body = byTag(doc, 'w:body')[0] || doc.documentElement
  const blocks = []
  const collectBlips = (el, images) => {
    for (const blip of Array.from(el.getElementsByTagName('*'))) {
      if ((blip.localName || blip.tagName) !== 'blip') continue
      const rid = attr(blip, 'embed')
      const target = rels[rid]
      if (target && mediaUrls[target]) images.push(mediaUrls[target])
    }
  }
  let truncated = false
  for (const child of Array.from(body?.children || body?.childNodes || [])) {
    if (blocks.length >= OFFICE_LIMITS.maxBlocks) { truncated = true; break }
    const local = child.localName || child.tagName
    if (local === 'p') {
      const textVal = xmlText(child).trim()
      const images = []
      collectBlips(child, images)
      if (!textVal && !images.length) continue
      let heading = 0
      const pStyle = byTag(child, 'w:pStyle')[0]
      const styleVal = attr(pStyle, 'val')
      const hm = styleVal.match(/^(?:Heading|heading|标题)\s*(\d)/)
      if (hm) heading = Math.min(6, Number(hm[1]))
      if (textVal) blocks.push({ type: heading ? 'heading' : 'paragraph', level: heading, text: textVal })
      if (images.length) blocks.push({ type: 'images', images: images.slice(0, 6) })
    } else if (local === 'tbl') {
      const rows = []
      for (const tr of byTag(child, 'w:tr').slice(0, 60)) {
        const cells = byTag(tr, 'w:tc').slice(0, 30).map(tc => xmlText(tc).trim())
        if (cells.length) rows.push(cells)
      }
      if (rows.length) blocks.push({ type: 'table', rows })
    }
  }
  return { kind: 'docx', blocks, truncated, note: OFFICE_SUPPORT_NOTE.docx }
}

export function parseXlsx(buffer) {
  const files = extractZipSafely(new Uint8Array(buffer), name => (
    name === 'xl/workbook.xml' || name === 'xl/_rels/workbook.xml.rels' || name === 'xl/sharedStrings.xml' ||
    /^xl\/worksheets\/[^/]+\.xml$/i.test(name)
  ))
  const wbBytes = files['xl/workbook.xml']
  if (!wbBytes) throw new Error('XLSX 缺少工作簿定义')
  const wbDoc = parseXml(strFromU8(wbBytes), '工作簿')
  const rels = readRels(files['xl/_rels/workbook.xml.rels'], 'xl')
  const shared = []
  if (files['xl/sharedStrings.xml']) {
    const ssDoc = parseXml(strFromU8(files['xl/sharedStrings.xml']), '共享字符串')
    for (const si of byTag(ssDoc, 'si')) {
      if (shared.length >= 50000) break
      shared.push(Array.from(si.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 't').map(t => t.textContent || '').join(''))
    }
  }
  const sheetNodes = Array.from(wbDoc.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 'sheet').slice(0, OFFICE_LIMITS.maxSheets)
  const sheets = []
  let truncated = false
  for (const sheet of sheetNodes) {
    const name = attr(sheet, 'name') || `Sheet${sheets.length + 1}`
    const rid = attrExact(sheet, 'r:id') || attr(sheet, 'id')
    const path = rels[rid]
    const bytes = path && files[path]
    const rows = []
    let rowCount = 0
    if (bytes) {
      const sdoc = parseXml(strFromU8(bytes), '工作表')
      for (const row of byTag(sdoc, 'row')) {
        if (rowCount >= OFFICE_LIMITS.maxRows) { truncated = true; break }
        const values = []
        let fallbackCol = 0
        for (const cell of Array.from(row.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 'c').slice(0, OFFICE_LIMITS.maxCols)) {
          const ref = attr(cell, 'r')
          const letters = (ref.match(/^[A-Z]+/i) || [''])[0].toUpperCase()
          let col = fallbackCol
          if (letters) {
            col = 0
            for (const ch of letters) col = col * 26 + (ch.charCodeAt(0) - 64)
            col -= 1
          }
          if (col >= OFFICE_LIMITS.maxCols) continue
          fallbackCol = col + 1
          const type = attr(cell, 't')
          let val
          if (type === 'inlineStr') {
            val = Array.from(cell.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 't').map(n => n.textContent || '').join('')
          } else {
            const v = Array.from(cell.getElementsByTagName('*')).find(n => (n.localName || n.tagName) === 'v')
            val = v?.textContent || ''
            if (type === 's') val = shared[Number(val)] ?? ''
            else if (type === 'b') val = val === '1' ? 'TRUE' : 'FALSE'
          }
          if (String(val).length > OFFICE_LIMITS.maxCellChars) val = String(val).slice(0, OFFICE_LIMITS.maxCellChars) + '…'
          values[col] = val
        }
        if (values.some(v => v !== undefined && v !== '')) {
          rows.push(Array.from({ length: OFFICE_LIMITS.maxCols }, (_, i) => values[i] ?? ''))
          rowCount++
        }
      }
    }
    sheets.push({ name, rows })
  }
  if (!sheets.length) throw new Error('XLSX 未找到工作表')
  return { kind: 'xlsx', sheets, truncated, note: OFFICE_SUPPORT_NOTE.xlsx }
}

export function parsePptx(buffer) {
  const files = extractZipSafely(new Uint8Array(buffer), name => (
    name === 'ppt/presentation.xml' || name === 'ppt/_rels/presentation.xml.rels' ||
    /^ppt\/slides\/slide\d+\.xml$/i.test(name) || /^ppt\/slides\/_rels\/slide\d+\.xml\.rels$/i.test(name) ||
    (/^ppt\/media\/[^/]+\.(?:png|jpe?g|gif|webp|apng)$/i.test(name))
  ))
  const presBytes = files['ppt/presentation.xml']
  if (!presBytes) throw new Error('PPTX 缺少演示文稿定义')
  const presDoc = parseXml(strFromU8(presBytes), '演示文稿')
  const presRels = readRels(files['ppt/_rels/presentation.xml.rels'], 'ppt')
  const mediaUrls = {}
  for (const [name, bytes] of Object.entries(files)) {
    if (!name.startsWith('ppt/media/')) continue
    mediaUrls[name] = safeBlobUrl(bytes, name)
  }
  const slidePaths = []
  for (const node of Array.from(presDoc.getElementsByTagName('*'))) {
    const local = node.localName || node.tagName
    if (local !== 'sldId') continue
    const rid = attrExact(node, 'r:id') || attr(node, 'embed')
    const target = presRels[rid]
    if (target && files[target]) slidePaths.push(target)
  }
  if (!slidePaths.length) {
    for (const name of Object.keys(files).filter(n => /^ppt\/slides\/slide\d+\.xml$/i.test(n)).sort((a, b) => {
      const na = Number((a.match(/slide(\d+)/) || [])[1] || 0)
      const nb = Number((b.match(/slide(\d+)/) || [])[1] || 0)
      return na - nb
    })) slidePaths.push(name)
  }
  const slides = []
  let truncated = false
  for (const path of slidePaths.slice(0, OFFICE_LIMITS.maxSlides)) {
    const bytes = files[path]
    if (!bytes) continue
    const doc = parseXml(strFromU8(bytes), '幻灯片')
    const relPath = path.replace(/slides\/(slide\d+\.xml)$/, 'slides/_rels/$1.rels')
    const rels = readRels(files[relPath], 'ppt/slides')
    const lines = []
    for (const p of Array.from(doc.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 'p')) {
      const txt = Array.from(p.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 't').map(n => n.textContent || '').join('').trim()
      if (txt) lines.push(txt)
    }
    const images = []
    for (const blip of Array.from(doc.getElementsByTagName('*')).filter(n => (n.localName || n.tagName) === 'blip')) {
      const target = rels[attrExact(blip, 'r:embed') || attr(blip, 'embed')]
      if (target && mediaUrls[target]) images.push(mediaUrls[target])
    }
    if (lines.length > 200) truncated = true
    slides.push({ lines: lines.slice(0, 200), images: images.slice(0, 8) })
  }
  if (!slides.length) throw new Error('PPTX 未找到幻灯片')
  return { kind: 'pptx', slides, truncated, note: OFFICE_SUPPORT_NOTE.pptx }
}

export async function parseOfficeFile(buffer, ext) {
  const lower = String(ext || '').toLowerCase()
  if (buffer.byteLength > OFFICE_LIMITS.maxArchiveBytes) throw new Error('文件过大，超过在线预览安全上限')
  if (lower === '.docx') return parseDocx(buffer)
  if (lower === '.xlsx') return parseXlsx(buffer)
  if (lower === '.pptx') return parsePptx(buffer)
  if (lower === '.zip') {
    const entries = parseZipDirectory(new Uint8Array(buffer)).map(e => ({ ...e }))
    return { kind: 'zip', entries, note: OFFICE_SUPPORT_NOTE.zip }
  }
  if (['.7z', '.rar', '.tar', '.gz'].includes(lower)) throw new Error(OFFICE_SUPPORT_NOTE.unsupported)
  throw new Error(OFFICE_SUPPORT_NOTE.legacy)
}

export function revokeObjectUrls(result) {
  if (!result || typeof URL === 'undefined' || typeof URL.revokeObjectURL !== 'function') return
  const urls = []
  if (result.kind === 'docx') {
    for (const b of result.blocks || []) if (b.type === 'images') urls.push(...b.images)
  } else if (result.kind === 'pptx') {
    for (const s of result.slides || []) urls.push(...s.images)
  }
  for (const u of urls) {
    try { URL.revokeObjectURL(u) } catch { /* ignore */ }
  }
}

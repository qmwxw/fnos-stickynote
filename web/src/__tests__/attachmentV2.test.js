import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { zipSync, strToU8 } from 'fflate'
import TiptapEditor from '@/components/TiptapEditor.vue'
import EditorToolbar from '@/components/editor/EditorToolbar.vue'
import MediaPreview from '@/components/attachment/MediaPreview.vue'
import TextPreview from '@/components/attachment/TextPreview.vue'
import ImagePreview from '@/components/attachment/ImagePreview.vue'
import AttachmentPreviewBody from '@/components/attachment/AttachmentPreviewBody.vue'
import { useAttachmentPreviewStore, closeAttachmentPreview } from '@/components/attachment/previewStore'
import { handleStaticAttachmentClick } from '@/components/attachment/attachmentActions'
import { buildAttachmentMeta, renderAttachmentCardHtml } from '@/utils/attachmentMeta'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { highlightCode, renderMarkdownSafe, formatStructuredText, splitLinesWithNumbers } from '@/components/attachment/attachmentText'
import { parseOfficeFile, parseZipDirectory, OFFICE_SUPPORT_NOTE } from '@/components/attachment/officeParser'
import { message } from '@/utils/message'
import { deleteAttachment } from '@/api/attachment'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

vi.mock('@/api/request', () => ({
  default: { post: vi.fn(), delete: vi.fn(), get: vi.fn(), put: vi.fn() },
  setTokens: vi.fn(),
  clearTokens: vi.fn(),
  refreshSession: vi.fn(),
  getAccessToken: vi.fn(() => 'test-token'),
  PERSONAL_APP_HEADER: 'X-StickyNote-App',
  PERSONAL_APP_ID: 'stickynote-personal'
}))
vi.mock('@/api/attachment', () => ({ deleteAttachment: vi.fn() }))
vi.mock('@/utils/message', () => ({
  message: {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
    errorOnce: vi.fn(),
    confirm: vi.fn(() => Promise.resolve(true))
  }
}))

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
async function waitEditor(wrapper) {
  await flushPromises()
  let t = 0
  while (!wrapper.vm.editor && t++ < 100) { await sleep(10); await flushPromises() }
  return wrapper.vm.editor
}
function zipBuffer(files) {
  const map = {}
  for (const [name, text] of Object.entries(files)) map[name] = strToU8(text)
  const bytes = zipSync(map)
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength)
}
function jsonResponse(text) {
  const buf = new TextEncoder().encode(text).buffer
  return {
    ok: true,
    status: 200,
    headers: { get: (h) => (h.toLowerCase() === 'content-length' ? String(buf.byteLength) : null) },
    body: null,
    arrayBuffer: async () => buf
  }
}

describe('v2.7.9 附件图标/卡片/元数据', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.head.innerHTML = ''
    document.body.innerHTML = ''
    window.history.replaceState({}, '', '/')
    closeAttachmentPreview()
  })
  afterEach(() => { closeAttachmentPreview(); vi.restoreAllMocks() })

  it('工具栏附件入口使用统一 SVG 图标而非 emoji', () => {
    const src = readFileSync(resolve('src/components/editor/EditorToolbar.vue'), 'utf8')
    expect(src).toContain('v-html="IC.attach"')
    expect(src).not.toContain('📎')
    const fakeEditor = {
      isActive: () => false,
      getAttributes: () => ({}),
      on: vi.fn(),
      off: vi.fn(),
      can: () => ({ undo: () => false, redo: () => false, sinkListItem: () => false, liftListItem: () => false }),
      chain: () => ({ focus: () => ({}) })
    }
    const wrapper = mount(EditorToolbar, { props: { editor: fakeEditor, tick: 0 } })
    const btn = wrapper.find('.tb-attach-btn')
    expect(btn.exists()).toBe(true)
    expect(btn.find('svg').exists()).toBe(true)
    expect(btn.text()).not.toContain('📎')
    wrapper.unmount()
  })

  it('各优先类型均有统一分类/图标/中文类型标签', () => {
    const cases = {
      'a.pdf': 'pdf', 'b.docx': 'word', 'c.xlsx': 'excel', 'd.pptx': 'ppt',
      'e.jpg': 'image', 'f.txt': 'text', 'g.md': 'markdown', 'h.json': 'data',
      'i.go': 'source', 'j.mp3': 'audio', 'k.mp4': 'video', 'l.zip': 'archive', 'm.bin': 'unknown'
    }
    for (const [name, cat] of Object.entries(cases)) {
      const meta = buildAttachmentMeta({ filename: name, originalName: name, size: 2048 })
      expect(meta.category).toBe(cat)
      expect(meta.icon).toMatch(/^file/)
      expect(meta.typeLabel.length).toBeGreaterThan(0)
      expect(meta.sizeText).toBe('2.0 KB')
    }
  })

  it('历史卡片文本自动解析 emoji/文件名/大小并保留可下载链接', () => {
    const html = sanitizeNoteHtml('<p><a href="/uploads/old.pdf?download=1" class="sn-attachment-card">📎 历史报告.pdf (1.5 KB)</a></p>')
    expect(html).not.toContain('📎')
    expect(html).toContain('sn-attachment-static')
    expect(html).toContain('历史报告.pdf')
    expect(html).toContain('data-attachment-href="/uploads/old.pdf?download=1"')
    expect(html).toContain('data-attachment-action="download"')
    expect(html).toContain('data-attachment-action="menu"')
    expect(html).toContain('sn-att-download')
  })

  it('长文件名使用省略号样式，卡片/预览样式含暗色与移动端适配', () => {
    const css = readFileSync(resolve('src/styles/attachment.css'), 'utf8')
    expect(css).toMatch(/\.sn-att-name[\s\S]*text-overflow:\s*ellipsis/)
    expect(css).toMatch(/\.sn-attachment-card\s*\{[\s\S]*max-width:/)
    expect(css).toContain('@media (max-width: 768px)')
    expect(css).toContain('var(--bg-primary')
    expect(css).toContain('100dvh')
    const meta = buildAttachmentMeta({ filename: 'x.pdf', originalName: '这是一个非常非常长'.repeat(10) + '.pdf', size: 1024 })
    const html = renderAttachmentCardHtml(meta)
    expect(html).toContain('sn-att-name')
    expect(html).toContain(meta.name)
  })

  it('静态历史卡片：点击主体打开预览不下载，下载按钮才下载，菜单可复制链接', async () => {
    const host = document.createElement('div')
    host.innerHTML = sanitizeNoteHtml('<p><a href="/uploads/static.pdf?download=1" class="sn-attachment-card">历史文档.pdf</a></p>')
    document.body.appendChild(host)
    const card = host.querySelector('.sn-attachment-static')
    expect(card).toBeTruthy()
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const writeText = vi.fn(() => Promise.resolve())
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })

    const bodyEvt = { target: card.querySelector('.sn-att-name'), preventDefault: vi.fn(), stopPropagation: vi.fn() }
    expect(handleStaticAttachmentClick(bodyEvt)).toBe(true)
    expect(useAttachmentPreviewStore().visible).toBe(true)
    expect(useAttachmentPreviewStore().meta.filename).toBe('static.pdf')
    expect(clickSpy).not.toHaveBeenCalled()

    handleStaticAttachmentClick({ target: card.querySelector('.sn-att-download'), preventDefault: vi.fn(), stopPropagation: vi.fn() })
    expect(clickSpy).toHaveBeenCalledTimes(1)
    const anchor = clickSpy.mock.instances[0]
    expect(anchor.href).toContain('/uploads/static.pdf?download=1')
    expect(anchor.download).toContain('static.pdf')

    handleStaticAttachmentClick({ target: card.querySelector('.sn-att-more'), preventDefault: vi.fn(), stopPropagation: vi.fn() })
    expect(card.classList.contains('is-menu-open')).toBe(true)
    await handleStaticAttachmentClick({ target: card.querySelector('[data-attachment-action="copy-link"]'), preventDefault: vi.fn(), stopPropagation: vi.fn() })
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('/uploads/static.pdf?download=1'))
    expect(message.success).toHaveBeenCalled()
  })

  it('未知文件仅显示详情与下载提示，不自动请求或下载', async () => {
    const fetchSpy = vi.fn()
    global.fetch = fetchSpy
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const meta = buildAttachmentMeta({ filename: 'raw.bin', originalName: '未知数据.bin', size: 123, mime: 'application/octet-stream' })
    const wrapper = mount(AttachmentPreviewBody, { props: { meta } })
    await flushPromises()
    expect(wrapper.find('.sn-pv-detail').exists()).toBe(true)
    expect(wrapper.text()).toContain('未知数据.bin')
    expect(wrapper.text()).toContain('暂不支持在线预览')
    expect(wrapper.text()).toContain('下载')
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(clickSpy).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('v2.7.9 编辑态附件 NodeView 交互', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.head.innerHTML = ''
    closeAttachmentPreview()
  })
  afterEach(() => { closeAttachmentPreview(); vi.restoreAllMocks() })

  const cardHtml = '<p>前文</p><p><a href="/uploads/edit-file.pdf?download=1" class="sn-attachment-card" data-attachment-name="编辑文件.pdf" data-attachment-size="2048" data-attachment-mime="application/pdf">编辑文件.pdf</a></p>'

  it('卡片包含图标/类型/大小/独立下载与更多菜单，点击主体打开预览不下载', async () => {
    const anchorClick = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const wrapper = mount(TiptapEditor, { props: { modelValue: cardHtml } })
    await waitEditor(wrapper)
    const card = wrapper.find('.sn-attachment-node')
    expect(card.exists()).toBe(true)
    expect(card.find('.sn-att-icon svg').exists()).toBe(true)
    expect(card.text()).toContain('PDF 文档')
    expect(card.text()).toContain('2.0 KB')
    expect(card.find('.sn-att-download').exists()).toBe(true)
    expect(card.find('.sn-att-more').exists()).toBe(true)
    expect(wrapper.html()).not.toContain('📎')
    await card.trigger('click')
    await flushPromises()
    expect(useAttachmentPreviewStore().visible).toBe(true)
    expect(anchorClick).not.toHaveBeenCalled()
    await card.find('.sn-att-download').trigger('click')
    expect(anchorClick).toHaveBeenCalledTimes(1)
    expect(anchorClick.mock.instances[0].href).toContain('/uploads/edit-file.pdf?download=1')
    wrapper.unmount()
  })

  it('移除附件引用只删除节点不调用永久删除接口', async () => {
    const wrapper = mount(TiptapEditor, { props: { modelValue: cardHtml } })
    const ed = await waitEditor(wrapper)
    await wrapper.find('.sn-att-more').trigger('click')
    const items = wrapper.findAll('.sn-att-menu button[role="menuitem"]')
    const unlink = items.find(b => b.text().includes('移除附件引用'))
    expect(unlink).toBeTruthy()
    await unlink.trigger('click')
    await flushPromises()
    expect(ed.getHTML()).not.toContain('sn-attachment-card')
    expect(ed.getHTML()).toContain('前文')
    expect(deleteAttachment).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('永久删除需确认，接口 409 引用冲突时提示且保留节点', async () => {
    deleteAttachment.mockRejectedValueOnce({ response: { data: { code: 'ATTACHMENT_IN_USE', error: 'in use' } } })
    const wrapper = mount(TiptapEditor, { props: { modelValue: cardHtml } })
    const ed = await waitEditor(wrapper)
    await wrapper.find('.sn-att-more').trigger('click')
    const del = wrapper.findAll('.sn-att-menu button[role="menuitem"]').find(b => b.text().includes('永久删除附件'))
    await del.trigger('click')
    await flushPromises()
    expect(message.confirm).toHaveBeenCalled()
    expect(deleteAttachment).toHaveBeenCalledWith('edit-file.pdf')
    expect(message.error).toHaveBeenCalledWith(expect.stringContaining('引用'))
    expect(ed.getHTML()).toContain('sn-attachment-card')
    wrapper.unmount()
  })
})

describe('v2.7.9 预览组件能力', () => {
  beforeEach(() => { vi.clearAllMocks() })
  afterEach(() => { vi.restoreAllMocks() })

  it('图片预览使用预览地址并支持缩放/适应窗口', async () => {
    const meta = buildAttachmentMeta({ filename: 'pic.png', originalName: 'pic.png' })
    const wrapper = mount(ImagePreview, { props: { meta } })
    const img = wrapper.find('img')
    expect(img.attributes('src')).toContain('/uploads/pic.png?preview=1')
    await wrapper.find('button[title="放大"]').trigger('click')
    expect(wrapper.text()).toContain('125%')
    await wrapper.find('button[title="适应窗口"]').trigger('click')
    expect(wrapper.text()).toContain('100%')
    wrapper.unmount()
  })

  it('文本/Markdown：渲染安全、可切源码、源码高亮、复制按钮', async () => {
    global.fetch = vi.fn(async () => jsonResponse('# 标题\n\n<script>alert(1)</script>\n\n**粗体** [x](javascript:alert(1))'))
    const writeText = vi.fn(() => Promise.resolve())
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const meta = buildAttachmentMeta({ filename: 'doc.md', originalName: 'doc.md' })
    const wrapper = mount(TextPreview, { props: { meta } })
    await flushPromises()
    expect(global.fetch.mock.calls[0][0]).toContain('/uploads/doc.md?preview=1')
    expect(wrapper.find('.sn-markdown-body h1').text()).toBe('标题')
    expect(wrapper.html()).not.toContain('<script>')
    expect(wrapper.html()).not.toContain('href="javascript:')
    expect(wrapper.find('.sn-markdown-body strong').text()).toBe('粗体')
    const buttons = wrapper.findAll('.sn-pv-btn')
    await buttons.find(b => b.text() === '源码视图').trigger('click')
    expect(wrapper.find('.sn-code-body').exists()).toBe(true)
    await wrapper.findAll('.sn-pv-btn').find(b => b.text().includes('复制全部')).trigger('click')
    expect(writeText).toHaveBeenCalled()
    wrapper.unmount()

    expect(highlightCode('const x = 1', '.js')).toContain('hljs-keyword')
    expect(highlightCode('<img src=x onerror=1>', '.txt')).toContain('&lt;img')
    expect(formatStructuredText('{"b":1,"a":2}', '.json')).toBe('{\n  "b": 1,\n  "a": 2\n}')
    expect(splitLinesWithNumbers('a\nb\nc', 2).clipped).toBe(true)
    expect(renderMarkdownSafe('<img src="javascript:x" onerror="x"><a href="https://e.com">ok</a>')).toContain('rel="noopener noreferrer"')
  })

  it('音频/视频在线播放标签与进度状态', async () => {
    const audio = mount(MediaPreview, { props: { meta: buildAttachmentMeta({ filename: 'a.mp3', originalName: '录音.mp3' }) } })
    const audioEl = audio.find('audio')
    expect(audioEl.exists()).toBe(true)
    expect(audioEl.attributes('controls')).toBeDefined()
    expect(audioEl.attributes('src')).toContain('/uploads/a.mp3?preview=1')
    await audioEl.trigger('loadedmetadata')
    expect(audio.text()).toContain('可在线播放')
    audio.unmount()

    const video = mount(MediaPreview, { props: { meta: buildAttachmentMeta({ filename: 'v.mp4', originalName: '视频.mp4' }) } })
    expect(video.find('video').exists()).toBe(true)
    expect(video.find('video').attributes('src')).toContain('/uploads/v.mp4?preview=1')
    expect(video.find('video').attributes('playsinline')).toBeDefined()
    await video.find('video').trigger('error')
    expect(video.text()).toContain('加载或解码失败')
    video.unmount()
  })

  it('旧版二进制 Office 明确降级为详情，不伪装成功', async () => {
    const meta = buildAttachmentMeta({ filename: 'old.doc', originalName: '旧文档.doc' })
    const wrapper = mount(AttachmentPreviewBody, { props: { meta } })
    await vi.waitFor(() => {
      expect(wrapper.text()).toContain(OFFICE_SUPPORT_NOTE.legacy.slice(0, 8))
      expect(wrapper.text()).toContain('下载')
    })
    wrapper.unmount()
  })
})

describe('v2.7.9 轻量 Office/ZIP 解析与安全限制', () => {
  it('解析 DOCX 段落/标题/表格', async () => {
    const doc = zipBuffer({
      'word/document.xml': '<?xml version="1.0"?><w:document xmlns:w="w"><w:body>' +
        '<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>年度总结</w:t></w:r></w:p>' +
        '<w:p><w:r><w:t>正文内容</w:t></w:r></w:p>' +
        '<w:tbl><w:tr><w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>' +
        '</w:body></w:document>'
    })
    const res = await parseOfficeFile(doc, '.docx')
    expect(res.kind).toBe('docx')
    expect(res.blocks.some(b => b.type === 'heading' && b.text === '年度总结')).toBe(true)
    expect(res.blocks.some(b => b.type === 'paragraph' && b.text === '正文内容')).toBe(true)
    expect(res.blocks.find(b => b.type === 'table').rows[0]).toEqual(['A1', 'B1'])
    expect(res.note).toContain('支持')
  })

  it('解析 XLSX 多工作表与共享字符串', async () => {
    const xlsx = zipBuffer({
      'xl/workbook.xml': '<?xml version="1.0"?><workbook xmlns:r="r"><sheets>' +
        '<sheet name="销售" sheetId="1" r:id="rId1"/><sheet name="库存" sheetId="2" r:id="rId2"/></sheets></workbook>',
      'xl/_rels/workbook.xml.rels': '<?xml version="1.0"?><Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>',
      'xl/sharedStrings.xml': '<?xml version="1.0"?><sst><si><t>商品</t></si><si><t>数量</t></si></sst>',
      'xl/worksheets/sheet1.xml': '<?xml version="1.0"?><worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>笔</t></is></c><c r="B2"><v>12</v></c></row></sheetData></worksheet>',
      'xl/worksheets/sheet2.xml': '<?xml version="1.0"?><worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>余量</t></is></c></row></sheetData></worksheet>'
    })
    const res = await parseOfficeFile(xlsx, '.xlsx')
    expect(res.kind).toBe('xlsx')
    expect(res.sheets.map(s => s.name)).toEqual(['销售', '库存'])
    expect(res.sheets[0].rows[0].slice(0, 2)).toEqual(['商品', '数量'])
    expect(res.sheets[0].rows[1].slice(0, 2)).toEqual(['笔', '12'])
    expect(res.sheets[1].rows[0][0]).toBe('余量')
  })

  it('解析 PPTX 幻灯片文本与内嵌图片关系', async () => {
    const pptx = zipBuffer({
      'ppt/presentation.xml': '<?xml version="1.0"?><p:presentation xmlns:p="p" xmlns:r="r"><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>',
      'ppt/_rels/presentation.xml.rels': '<?xml version="1.0"?><Relationships><Relationship Id="rId1" Target="slides/slide1.xml"/></Relationships>',
      'ppt/slides/slide1.xml': '<?xml version="1.0"?><p:sld xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>演示标题</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>'
    })
    const res = await parseOfficeFile(pptx, '.pptx')
    expect(res.kind).toBe('pptx')
    expect(res.slides).toHaveLength(1)
    expect(res.slides[0].lines).toContain('演示标题')
  })

  it('ZIP 仅安全列目录并拒绝损坏包', async () => {
    const zip = zipBuffer({ 'docs/readme.txt': 'hello', 'assets/': '' })
    const entries = parseZipDirectory(new Uint8Array(zip))
    expect(entries.some(e => e.name === 'docs/readme.txt' && !e.isDir)).toBe(true)
    expect(entries.some(e => e.name === 'assets/' && e.isDir)).toBe(true)
    const res = await parseOfficeFile(zip, '.zip')
    expect(res.kind).toBe('zip')
    expect(() => parseZipDirectory(new Uint8Array([1, 2, 3]))).toThrow(/压缩包/)
  })

  it('旧版格式与超限 Office 给出明确降级说明', async () => {
    await expect(parseOfficeFile(new ArrayBuffer(10), '.doc')).rejects.toThrow(/旧版二进制/)
    await expect(parseOfficeFile(new ArrayBuffer(10), '.rar')).rejects.toThrow(/压缩格式/)
    await expect(parseOfficeFile(new ArrayBuffer(26 * 1024 * 1024), '.docx')).rejects.toThrow(/安全上限/)
  })
})

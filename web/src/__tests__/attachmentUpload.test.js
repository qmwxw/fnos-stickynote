import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/api/request'
import {
  ATTACHMENT_EXTS,
  MAX_ATTACHMENT_BYTES,
  attachmentCardHtml,
  formatFileSize,
  insertAttachmentCard,
  isEditorUsableForUpload,
  isSupportedAttachmentFile,
  uploadAttachmentFile
} from '@/components/editor/attachmentUpload'
import AttachmentUploadQueue from '@/components/editor/AttachmentUploadQueue.vue'
import TiptapEditor from '@/components/TiptapEditor.vue'
import EditorToolbar from '@/components/editor/EditorToolbar.vue'
import UserContextMenu from '@/components/UserContextMenu.vue'
import { useAuthStore } from '@/stores/auth'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { toDisplayUrl, isUploadUrl } from '@/utils/uploadUrl'
import { APP_BASE_META } from '@/utils/appBase'
import { readFileSync } from 'node:fs'
import { useAttachmentPreviewStore, closeAttachmentPreview } from '@/components/attachment/previewStore'

vi.mock('@/api/request', () => ({
  default: { post: vi.fn() },
  setTokens: vi.fn(),
  clearTokens: vi.fn(),
  refreshSession: vi.fn()
}))

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
async function waitEditor(wrapper) {
  await flushPromises()
  let t = 0
  while (!wrapper.vm.editor && t++ < 100) { await sleep(10); await flushPromises() }
  return wrapper.vm.editor
}

function fileOf(name, type = '', size = 4) {
  const f = new File(['data'], name, { type })
  Object.defineProperty(f, 'size', { value: size })
  return f
}

describe('通用附件：扩展名白名单、上传与卡片', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    sessionStorage.clear()
    document.head.innerHTML = ''
    window.history.replaceState({}, '', '/')
  })

  it('允许文档/归档/文本/源码/音视频/图片，排除同源可执行类型', () => {
    for (const ext of ['.pdf', '.docx', '.xlsx', '.pptx', '.key', '.zip', '.7z', '.rar', '.txt', '.md', '.csv', '.json', '.go', '.py', '.mp4', '.mp3', '.png', '.jpg', '.gif', '.webp']) {
      expect(ATTACHMENT_EXTS).toContain(ext)
    }
    for (const ext of ['.html', '.htm', '.svg', '.js', '.css']) {
      expect(ATTACHMENT_EXTS).not.toContain(ext)
    }
    expect(isSupportedAttachmentFile(fileOf('REPORT.PDF'))).toBe(true)
    expect(isSupportedAttachmentFile(fileOf('notes.md'))).toBe(true)
    expect(isSupportedAttachmentFile(fileOf('evil.svg'))).toBe(false)
    expect(isSupportedAttachmentFile(fileOf('evil.HTML'))).toBe(false)
    expect(isSupportedAttachmentFile(fileOf('evil.js'))).toBe(false)
    expect(isSupportedAttachmentFile(fileOf('noext'))).toBe(false)
  })

  it('文件大小格式化', () => {
    expect(formatFileSize(0)).toBe('0 B')
    expect(formatFileSize(512)).toBe('512 B')
    expect(formatFileSize(1536)).toBe('1.5 KB')
    expect(formatFileSize(2 * 1024 * 1024)).toBe('2.0 MB')
  })

  it('附件卡片转义文件名与路径，使用存储态 /uploads/ 下载链接', () => {
    const html = attachmentCardHtml({
      originalName: '<img src=x onerror=alert(1)>.pdf',
      filename: 'abc-123.pdf',
      size: 2048
    })
    expect(html).toContain('class="sn-attachment-card"')
    expect(html).toContain('href="/uploads/abc-123.pdf?download=1"')
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;.pdf')
    expect(html).not.toContain('<img')
  })

  it('uploadAttachmentFile 校验类型/大小/返回 URL，并传递进度', async () => {
    await expect(uploadAttachmentFile(fileOf('x.html'))).rejects.toThrow('不支持该文件类型')
    await expect(uploadAttachmentFile(fileOf('big.pdf', 'application/pdf', MAX_ATTACHMENT_BYTES + 1))).rejects.toThrow('文件过大')

    api.post.mockImplementationOnce(async (_url, _form, cfg) => {
      cfg.onUploadProgress?.({ loaded: 50, total: 100 })
      cfg.onUploadProgress?.({ loaded: 200, total: 100 })
      return {
        data: {
          url: '/uploads/uuid-1.pdf',
          filename: 'uuid-1.pdf',
          original_name: '原始文件.pdf',
          size: 123,
          mime: 'application/pdf',
          sha256: 'abc'
        }
      }
    })
    const seen = []
    const meta = await uploadAttachmentFile(fileOf('原始文件.pdf', 'application/pdf', 123), { onProgress: p => seen.push(p) })
    expect(seen).toEqual([50, 100])
    expect(meta).toEqual({
      url: '/uploads/uuid-1.pdf',
      filename: 'uuid-1.pdf',
      originalName: '原始文件.pdf',
      size: 123,
      mime: 'application/pdf',
      sha256: 'abc'
    })
  })

  it('uploadAttachmentFile 拒绝非法返回 URL', async () => {
    api.post.mockResolvedValueOnce({ data: { url: 'https://evil.example/x.pdf' } })
    await expect(uploadAttachmentFile(fileOf('a.pdf'))).rejects.toThrow('附件上传失败')
  })

  it('insertAttachmentCard 对已销毁编辑器不插入', () => {
    const chain = { focus: vi.fn(() => ({ insertContent: vi.fn(() => ({ run: vi.fn() })) })) }
    expect(isEditorUsableForUpload({ isDestroyed: true, chain })).toBe(false)
    expect(insertAttachmentCard({ isDestroyed: true, chain }, { filename: 'a.pdf', originalName: 'a.pdf', size: 1 })).toBe(false)
    expect(chain.focus).not.toHaveBeenCalled()
    expect(insertAttachmentCard(null, { filename: 'a.pdf' })).toBe(false)
  })
})

describe('附件上传队列 UI', () => {
  beforeEach(() => { vi.clearAllMocks() })

  it('显示进度/完成/失败与重试，并发出重试和清空事件', async () => {
    const tasks = [
      { id: 1, name: 'a.pdf', size: 1024, status: 'uploading', progress: 42 },
      { id: 2, name: 'b.txt', size: 2048, status: 'done', progress: 100 },
      { id: 3, name: 'c.zip', size: 3072, status: 'error', progress: 0, error: '网络失败', retryable: true },
      { id: 4, name: 'd.png', size: 100, status: 'error', progress: 0, error: '已切换', retryable: false }
    ]
    const canRetry = (task) => task.status === 'error' && task.retryable
    const wrapper = mount(AttachmentUploadQueue, {
      props: { tasks, doneCount: 1, canRetry },
      global: { stubs: { teleport: true } }
    })
    const text = wrapper.text()
    expect(text).toContain('附件上传（1/4）')
    expect(text).toContain('上传中 42%')
    expect(text).toContain('已插入')
    expect(text).toContain('网络失败')
    expect(wrapper.findAll('.sn-aq-retry')).toHaveLength(1)
    await wrapper.find('.sn-aq-retry').trigger('click')
    expect(wrapper.emitted('retry')[0][0].id).toBe(3)
    expect(wrapper.findAll('.sn-aq-cancel')).toHaveLength(1)
    await wrapper.find('.sn-aq-cancel').trigger('click')
    expect(wrapper.emitted('cancel')[0][0].id).toBe(1)
    await wrapper.find('.sn-aq-close').trigger('click')
    expect(wrapper.emitted('clear')).toHaveLength(1)
  })

  it('无任务时不渲染队列', () => {
    const wrapper = mount(AttachmentUploadQueue, {
      props: { tasks: [], doneCount: 0, canRetry: () => false },
      global: { stubs: { teleport: true } }
    })
    expect(wrapper.find('.sn-attachment-queue').exists()).toBe(false)
  })
})

describe('工具栏附件上传与笔记切换保护', () => {
  beforeEach(() => { vi.clearAllMocks(); api.post.mockReset() })

  it('选择附件上传成功后插入轻量卡片并保留存储态链接', async () => {
    api.post.mockResolvedValueOnce({
      data: {
        url: '/uploads/pdf-uuid.pdf',
        filename: 'pdf-uuid.pdf',
        original_name: '项目报告.pdf',
        size: 2048,
        mime: 'application/pdf',
        sha256: 'deadbeef'
      }
    })
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' } })
    const ed = await waitEditor(wrapper)
    const toolbar = wrapper.findComponent(EditorToolbar)
    await toolbar.vm.enqueueAttachmentFiles([fileOf('项目报告.pdf', 'application/pdf', 2048)])
    await flushPromises()
    const html = ed.getHTML()
    expect(html).toContain('class="sn-attachment-card"')
    expect(html).toContain('href="/uploads/pdf-uuid.pdf?download=1"')
    expect(html).toContain('项目报告.pdf')
    expect(api.post).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('多附件与拖拽上传均插入统一卡片', async () => {
    api.post.mockResolvedValueOnce({
      data: { url: '/uploads/a.pdf', filename: 'a.pdf', original_name: '拖入一.pdf', size: 10, mime: 'application/pdf', sha256: 'a' }
    }).mockResolvedValueOnce({
      data: { url: '/uploads/b.txt', filename: 'b.txt', original_name: '拖入二.txt', size: 20, mime: 'text/plain', sha256: 'b' }
    })
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' } })
    const ed = await waitEditor(wrapper)
    const event = {
      dataTransfer: { files: [fileOf('拖入一.pdf', 'application/pdf', 10), fileOf('拖入二.txt', 'text/plain', 20)] },
      preventDefault: vi.fn(),
      clientX: 0,
      clientY: 0
    }
    const handled = ed.view.someProp('handleDrop', f => f(ed.view, event, null, false))
    expect(handled).toBe(true)
    await flushPromises()
    await sleep(0)
    await flushPromises()
    const html = ed.getHTML()
    expect(html).toContain('拖入一.pdf')
    expect(html).toContain('拖入二.txt')
    expect((html.match(/class="sn-attachment-card"/g) || []).length).toBe(2)
    wrapper.unmount()
  })

  it('上传失败后可重试并最终插入卡片', async () => {
    api.post.mockRejectedValueOnce(new Error('网络中断')).mockResolvedValueOnce({
      data: { url: '/uploads/retry.pdf', filename: 'retry.pdf', original_name: '重试.pdf', size: 10, mime: 'application/pdf', sha256: 'r' }
    })
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' }, global: { stubs: { teleport: true } } })
    const ed = await waitEditor(wrapper)
    const toolbar = wrapper.findComponent(EditorToolbar)
    await toolbar.vm.enqueueAttachmentFiles([fileOf('重试.pdf', 'application/pdf', 10)])
    await flushPromises()
    expect(wrapper.find('.sn-aq-retry').exists()).toBe(true)
    await wrapper.find('.sn-aq-retry').trigger('click')
    await flushPromises()
    await sleep(0)
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(2)
    expect(ed.getHTML()).toContain('重试.pdf')
    wrapper.unmount()
  })

  it('上传中可取消，中断上传且不插入卡片', async () => {
    let capturedSignal
    api.post.mockImplementationOnce((_url, _form, cfg) => new Promise((_resolve, reject) => {
      capturedSignal = cfg.signal
      cfg.signal.addEventListener('abort', () => reject(Object.assign(new Error('canceled'), { code: 'ERR_CANCELED', name: 'AbortError' })))
    }))
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' }, global: { stubs: { teleport: true } } })
    const ed = await waitEditor(wrapper)
    const toolbar = wrapper.findComponent(EditorToolbar)
    const pending = toolbar.vm.enqueueAttachmentFiles([fileOf('取消.pdf', 'application/pdf', 10)])
    await flushPromises()
    expect(capturedSignal).toBeTruthy()
    await wrapper.find('.sn-aq-cancel').trigger('click')
    await pending
    await flushPromises()
    expect(capturedSignal.aborted).toBe(true)
    expect(wrapper.text()).toContain('已取消上传')
    expect(ed.getHTML()).not.toContain('取消.pdf')
    wrapper.unmount()
  })

  it('上传期间切换笔记（旧编辑器销毁）后拒绝插入，避免误插入新笔记', async () => {
    let resolveUpload
    api.post.mockImplementationOnce(() => new Promise((resolve) => { resolveUpload = resolve }))
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>旧笔记</p>' } })
    const ed = await waitEditor(wrapper)
    const chainSpy = vi.spyOn(ed, 'chain')
    const toolbar = wrapper.findComponent(EditorToolbar)
    const pending = toolbar.vm.enqueueAttachmentFiles([fileOf('切换.pdf', 'application/pdf', 1024)])
    await flushPromises()
    expect(resolveUpload).toBeTypeOf('function')
    wrapper.unmount()
    await flushPromises()
    resolveUpload({
      data: {
        url: '/uploads/switch-uuid.pdf',
        filename: 'switch-uuid.pdf',
        original_name: '切换.pdf',
        size: 1024,
        mime: 'application/pdf',
        sha256: 'x'
      }
    })
    await pending
    await flushPromises()
    expect(chainSpy).not.toHaveBeenCalled()
  })

  it('不支持的类型不发起上传请求', async () => {
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' } })
    await waitEditor(wrapper)
    const toolbar = wrapper.findComponent(EditorToolbar)
    await toolbar.vm.enqueueAttachmentFiles([fileOf('x.svg', 'image/svg+xml', 10)])
    await flushPromises()
    expect(api.post).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('粘贴剪贴板非图片文件时走附件上传队列并插入附件卡片', async () => {
    api.post.mockResolvedValueOnce({
      data: {
        url: '/uploads/paste-uuid.pdf',
        filename: 'paste-uuid.pdf',
        original_name: '粘贴文档.pdf',
        size: 2048,
        mime: 'application/pdf',
        sha256: 'paste-sha'
      }
    })
    const wrapper = mount(TiptapEditor, { props: { modelValue: '<p>正文</p>' } })
    const ed = await waitEditor(wrapper)
    const event = {
      clipboardData: {
        files: [fileOf('粘贴文档.pdf', 'application/pdf', 2048)],
        items: [],
        getData: () => ''
      },
      preventDefault: vi.fn()
    }
    const handled = ed.view.someProp('handlePaste', f => f(ed.view, event))
    expect(handled).toBe(true)
    expect(event.preventDefault).toHaveBeenCalled()
    await flushPromises()
    await sleep(0)
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    const html = ed.getHTML()
    expect(html).toContain('class="sn-attachment-card"')
    expect(html).toContain('href="/uploads/paste-uuid.pdf?download=1"')
    expect(html).toContain('粘贴文档.pdf')
    wrapper.unmount()
  })
})

describe('网关子路径下的附件卡片与链接', () => {
  beforeEach(() => {
    document.head.innerHTML = ''
    window.history.replaceState({}, '', '/app/stickynote-personal/')
  })

  it('阅读态消毒将 /uploads 链接换算为挂载点前缀且保留卡片样式', () => {
    document.head.innerHTML = `<meta name="${APP_BASE_META}" content="/app/stickynote-personal">`
    const html = sanitizeNoteHtml('<p><a href="/uploads/a.pdf?download=1" class="bad">📎 附件 (2 KB)</a></p>')
    expect(html).toContain('data-attachment-href="/app/stickynote-personal/uploads/a.pdf?download=1"')
    expect(html).toContain('class="sn-attachment-card sn-attachment-static"')
    expect(html).toContain('data-attachment-name="附件"')
    expect(html).not.toContain('📎')
    expect(isUploadUrl('/uploads/a.pdf?download=1')).toBe(true)
    expect(toDisplayUrl('/uploads/a.pdf?download=1')).toBe('/app/stickynote-personal/uploads/a.pdf?download=1')
  })

  it('编辑态模型保留存储态 href，点击附件卡片打开带前缀地址', async () => {
    document.head.innerHTML = `<meta name="${APP_BASE_META}" content="/app/stickynote-personal">`
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)
    const wrapper = mount(TiptapEditor, {
      props: { modelValue: '<p><a href="/uploads/a.pdf?download=1" class="sn-attachment-card" target="_blank" rel="noopener noreferrer">附件</a></p>' }
    })
    const ed = await waitEditor(wrapper)
    expect(ed.getHTML()).toContain('href="/uploads/a.pdf?download=1"')
    const card = wrapper.element.querySelector('.sn-attachment-card')
    expect(card).toBeTruthy()
    expect(card.tagName).toBe('SPAN')
    const click = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })
    Object.defineProperty(click, 'target', { value: card })
    const handled = ed.view.someProp('handleClick', f => f(ed.view, 0, click))
    expect(handled).toBe(true)
    expect(click.defaultPrevented).toBe(true)
    expect(openSpy).not.toHaveBeenCalled()
    const store = useAttachmentPreviewStore()
    expect(store.visible).toBe(true)
    expect(store.meta.href).toBe('/app/stickynote-personal/uploads/a.pdf?download=1')
    closeAttachmentPreview()
    openSpy.mockRestore()
    wrapper.unmount()
  })

  it('编辑态点击普通外链不被附件拦截逻辑改写', async () => {
    document.head.innerHTML = `<meta name="${APP_BASE_META}" content="/app/stickynote-personal">`
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)
    const wrapper = mount(TiptapEditor, {
      props: { modelValue: '<p><a href="https://example.com/x" target="_blank" rel="noopener noreferrer">外链</a></p>' }
    })
    const ed = await waitEditor(wrapper)
    const anchor = wrapper.element.querySelector('a')
    const click = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })
    Object.defineProperty(click, 'target', { value: anchor })
    ed.view.someProp('handleClick', f => f(ed.view, 0, click))
    expect(openSpy).toHaveBeenCalled()
    expect(openSpy.mock.calls[0][0]).toBe('https://example.com/x')
    expect(click.defaultPrevented).toBe(false)
    openSpy.mockRestore()
    wrapper.unmount()
  })
})

describe('个人模式前端适配', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    sessionStorage.clear()
  })

  it('auth store 持久化个人模式标记', () => {
    const auth = useAuthStore()
    expect(auth.personalMode).toBe(false)
    auth.setPersonalMode(true)
    expect(auth.personalMode).toBe(true)
    expect(localStorage.getItem('personal_mode')).toBe('true')
    auth.setPersonalMode(false)
    expect(localStorage.getItem('personal_mode')).toBe('false')
  })

  it('个人模式隐藏退出登录，标准模式保留', async () => {
    const auth = useAuthStore()
    auth.user = { id: 1, username: 'personal', role: 'admin' }
    auth.setPersonalMode(true)
    const personal = mount(UserContextMenu, {
      props: { visible: true, user: auth.user },
      global: { stubs: { teleport: true, 'el-icon': true } }
    })
    expect(personal.text()).not.toContain('退出登录')
    personal.unmount()

    auth.setPersonalMode(false)
    const standard = mount(UserContextMenu, {
      props: { visible: true, user: auth.user },
      global: { stubs: { teleport: true, 'el-icon': true } }
    })
    expect(standard.text()).toContain('退出登录')
    standard.unmount()
  })

  it('个人模式前端遵循免登录启动与 401 自动恢复约束', () => {
    const routerSrc = readFileSync('src/router/index.js', 'utf8')
    const requestSrc = readFileSync('src/api/request.js', 'utf8')
    const authApiSrc = readFileSync('src/api/auth.js', 'utf8')
    const authStoreSrc = readFileSync('src/stores/auth.js', 'utf8')
    expect(authApiSrc).toContain('/auth/personal-session')
    expect(authStoreSrc).toContain('initPersonalSession')
    expect(authStoreSrc).toContain('retryPersonalSession')
    expect(routerSrc).toContain("name: 'PersonalUnavailable'")
    expect(routerSrc).toContain('initPersonalSession()')
    expect(requestSrc).toContain('/auth/personal-session')
    expect(requestSrc).toContain('X-Personal-Session')
    expect(requestSrc).toContain('redirectToPersonalUnavailable')
  })
})

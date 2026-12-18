/**
 * NotesView Web 端导入按钮回归测试 + 全仓 Vue 模板 ref 绑定护栏：
 * 1. 点击侧栏「导入」按钮时，Web 端必须真实触发隐藏 <input ref="fileInput" type="file"> 的 click()；
 * 2. 选中文件触发 change 时：在文件夹视图上传 folder_id，在标签筛选态下不传 folder_id（与桌面/列表页一致）；
 * 3. 全仓扫描所有 <script setup> .vue 文件，拦截“模板声明了 ref 但未在 script setup 解构/声明”的同类回归。
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive } from 'vue'
import { createPinia } from 'pinia'
import { mount, flushPromises } from '@vue/test-utils'
import NotesView from '../views/NotesView.vue'

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  useRoute: () => ({ query: {} }),
  onBeforeRouteLeave: vi.fn()
}))

vi.mock('@/api/request', () => ({
  default: {
    post: vi.fn().mockResolvedValue({
      data: { id: 88, title: '导入笔记', content: '<p>正文</p>', tags: '', is_pinned: false }
    })
  }
}))

vi.mock('@/api/note', () => ({
  getNotes: vi.fn().mockResolvedValue({ data: { notes: [], total: 0, pinned_total: 0 } }),
  getNote: vi.fn(),
  createNote: vi.fn(),
  updateNote: vi.fn(),
  deleteNote: vi.fn(),
  exportNote: vi.fn(),
  moveNoteToFolder: vi.fn(),
  copyNoteToFolder: vi.fn(),
  pinNote: vi.fn(),
  encryptNote: vi.fn(),
  decryptNote: vi.fn(),
  verifyNotePassword: vi.fn()
}))

vi.mock('@/api/local/desktopApi', () => ({
  installSyncRefreshPolling: vi.fn(() => () => {})
}))

vi.mock('@/api/local/transport', () => ({
  IS_DESKTOP: false
}))

vi.mock('@/utils/autoContrast', () => ({
  installAutoContrast: vi.fn(() => () => {})
}))

vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), errorOnce: vi.fn(), info: vi.fn() }
}))

const folderStore = reactive({
  folders: [],
  activeFolderId: 'all',
  activeFolder: null,
  customFolders: [],
  flattenedTreeFolders: [],
  listParam: undefined,
  notesRefreshTick: 0,
  isFolderLocked: () => false,
  folderBreadcrumb: () => '',
  loadFolders: vi.fn().mockResolvedValue([]),
  setNoteFolderHint: vi.fn()
})

const tagStore = reactive({
  tags: ['工作'],
  activeTag: '',
  tagRefreshTick: 0,
  loadTags: vi.fn().mockResolvedValue(['工作']),
  selectTag: vi.fn((t) => { tagStore.activeTag = t || '' }),
  clearActiveTag: vi.fn(() => { tagStore.activeTag = '' })
})

vi.mock('@/stores/folder', () => ({
  useFolderStore: () => folderStore
}))

vi.mock('@/stores/folderSecurity', () => ({
  useFolderSecurityStore: () => ({
    openUnlock: vi.fn(),
    openEncrypt: vi.fn(),
    openDecrypt: vi.fn()
  })
}))

vi.mock('@/stores/tag', () => ({
  useTagStore: () => tagStore
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ user: { id: 1, username: 'tester' } })
}))

import api from '@/api/request'

const mounted = []

function mountNotesView() {
  const w = mount(NotesView, {
    global: {
      plugins: [createPinia()],
      stubs: {
        'el-button': { emits: ['click'], template: '<button @click="$emit(\'click\', $event)"><slot /></button>' },
        'el-input': { template: '<input />' },
        'el-icon': { template: '<i><slot /></i>' },
        'el-skeleton': { template: '<div />' },
        'el-empty': { template: '<div />' },
        DragResizer: true,
        NoteSidebar: true,
        SyncInitBanner: true,
        NoteContextMenu: true,
        FolderPickerDialog: true,
        NoteHistoryDialog: true,
        ShareDialog: true,
        NoteTagDialog: true,
        NotePasswordDialog: true,
        NoteImagePreview: true,
        TiptapEditor: true
      }
    }
  })
  mounted.push(w)
  return w
}

describe('NotesView Web 导入功能与全仓模板 ref 绑定护栏', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    folderStore.activeFolderId = 'all'
    folderStore.listParam = undefined
    tagStore.activeTag = ''
  })

  afterEach(() => {
    while (mounted.length) mounted.pop().unmount()
  })

  it('Web 端点击导入按钮会触发隐藏 file input 的 click()', async () => {
    const w = mountNotesView()
    await flushPromises()

    const inputEl = w.find('input[type="file"]').element
    expect(inputEl).toBeTruthy()
    const clickSpy = vi.spyOn(inputEl, 'click').mockImplementation(() => {})

    await w.find('.import-btn').trigger('click')
    expect(clickSpy).toHaveBeenCalledTimes(1)
  })

  it('Web 端选中文件导入：文件夹视图透传 folder_id，标签筛选态不传 folder_id', async () => {
    const w = mountNotesView()
    await flushPromises()

    const inputWrapper = w.find('input[type="file"]')
    const file = new File(['# hello'], 'demo.md', { type: 'text/markdown' })
    Object.defineProperty(inputWrapper.element, 'files', {
      configurable: true,
      value: [file]
    })

    // 1. 自定义文件夹视图 → 传入 folder_id
    folderStore.activeFolderId = '12'
    folderStore.listParam = '12'
    tagStore.activeTag = ''
    await inputWrapper.trigger('change')
    await flushPromises()

    expect(api.post).toHaveBeenCalledTimes(1)
    const firstForm = api.post.mock.calls[0][1]
    expect(firstForm.get('folder_id')).toBe('12')

    // 2. 标签筛选态 → 与桌面/列表页一致，不传 folder_id（落默认「我的笔记」）
    api.post.mockClear()
    tagStore.activeTag = '工作'
    await inputWrapper.trigger('change')
    await flushPromises()

    expect(api.post).toHaveBeenCalledTimes(1)
    const secondForm = api.post.mock.calls[0][1]
    expect(secondForm.get('folder_id')).toBeNull()

    // 3. v2.7.5：「我的笔记」视图（activeFolderId='default' / listParam='default'）不传 'default'，防止旧端 400
    api.post.mockClear()
    tagStore.activeTag = ''
    folderStore.activeFolderId = 'default'
    folderStore.listParam = 'default'
    await inputWrapper.trigger('change')
    await flushPromises()

    expect(api.post).toHaveBeenCalledTimes(1)
    const thirdForm = api.post.mock.calls[0][1]
    expect(thirdForm.get('folder_id')).toBeNull()
  })

  it('静态护栏：全仓所有 <script setup> 组件的模板静态 ref 均存在有效绑定', () => {
    const srcRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
    const walk = (dir) => {
      const list = []
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) list.push(...walk(full))
        else if (entry.name.endsWith('.vue')) list.push(full)
      }
      return list
    }

    const vueFiles = walk(srcRoot)
    expect(vueFiles.length).toBeGreaterThan(20)

    const missing = []
    for (const filePath of vueFiles) {
      const content = fs.readFileSync(filePath, 'utf8')
      const tplMatch = content.match(/<template>([\s\S]*?)<\/template>/)
      const scriptMatch = content.match(/<script[^>]*setup[^>]*>([\s\S]*?)<\/script>/)
      if (!tplMatch || !scriptMatch) continue
      const tpl = tplMatch[1]
      const script = scriptMatch[1]
      const refRe = /\bref="([A-Za-z_][A-Za-z0-9_]*)"/g
      let m
      while ((m = refRe.exec(tpl))) {
        const name = m[1]
        const usedViaDollarRefs = new RegExp(`\\$refs\\.${name}\\b`).test(tpl)
        const inScript = new RegExp(`\\b${name}\\b`).test(script)
        if (!inScript && !usedViaDollarRefs) {
          missing.push(`${path.relative(srcRoot, filePath)} -> ref="${name}"`)
        }
      }
    }

    expect(missing).toEqual([])
  })
})

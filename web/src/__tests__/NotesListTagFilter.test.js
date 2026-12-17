/**
 * NotesListView 移动端标签筛选单测（v2.7.3-1 需求）：
 * 1. 文件夹筛选按钮右侧展示标签筛选按钮；
 * 2. 点击标签后，最左侧标题同步展示「[标签图标] 标签名」，列表按标签全局筛选（与文件夹互斥）；
 * 3. 切换文件夹或清除标签筛选后，自动清空标签并恢复文件夹标题与筛选；
 * 4. 标签筛选态下新建笔记行为与 PC 端 2.7.2 一致（落默认「我的笔记」且不自动预填标签）。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import NotesListView from '../views/NotesListView.vue'

const mockPush = vi.fn()
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mockPush })
}))

vi.mock('@/api/note', () => ({
  getNotes: vi.fn().mockResolvedValue({ data: { notes: [], total: 0 } }),
  getNote: vi.fn(),
  createNote: vi.fn().mockResolvedValue({ data: { id: 101 } }),
  deleteNote: vi.fn(),
  exportNote: vi.fn(),
  exportAllNotes: vi.fn(),
  batchDeleteNotes: vi.fn(),
  batchExportNotes: vi.fn(),
  pinNote: vi.fn(),
  moveNoteToFolder: vi.fn(),
  copyNoteToFolder: vi.fn(),
  encryptNote: vi.fn(),
  decryptNote: vi.fn()
}))

vi.mock('@/api/request', () => ({
  default: { get: vi.fn().mockResolvedValue({ data: {} }) }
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
  folderBreadcrumb: (id) => (id === 9 ? '工作夹' : ''),
  loadFolders: vi.fn().mockResolvedValue([]),
  selectFolder: vi.fn((id) => {
    folderStore.activeFolderId = id
    folderStore.listParam = id === 'all' ? undefined : String(id)
  })
})

const tagStore = reactive({
  tags: ['工作', '生活'],
  activeTag: '',
  tagRefreshTick: 0,
  loadTags: vi.fn().mockResolvedValue(['工作', '生活']),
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

vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), errorOnce: vi.fn() }
}))

import { getNotes, createNote } from '@/api/note'

const ElDropdownStub = {
  name: 'ElDropdown',
  template: '<div class="el-dropdown" :class="$attrs.class"><slot /><slot name="dropdown" /></div>'
}

const mounted = []

function mountList() {
  const w = mount(NotesListView, {
    global: {
      stubs: {
        'el-dropdown': ElDropdownStub,
        'el-dropdown-menu': { template: '<div class="dd-menu"><slot /></div>' },
        'el-dropdown-item': { props: ['disabled'], template: '<div class="dd-item" :data-disabled="disabled"><slot /></div>' },
        'el-dialog': { props: ['modelValue'], template: '<div v-if="modelValue"><slot /></div>' },
        'el-input': { template: '<input />' },
        'el-select': { template: '<select><slot /></select>' },
        'el-option': { template: '<option />' },
        'el-button': { template: '<button @click="$emit(\'click\')"><slot /></button>' },
        'el-icon': { template: '<i class="el-icon"><slot /></i>' },
        'el-skeleton': { template: '<div />' },
        SyncInitBanner: true,
        NotePager: true,
        NoteContextMenu: true,
        FolderPickerDialog: true,
        FolderBranchIcon: true,
        NoteHistoryDialog: true,
        ShareDialog: true,
        NotePasswordDialog: true
      }
    }
  })
  mounted.push(w)
  return w
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
})

beforeEach(() => {
  vi.clearAllMocks()
  folderStore.activeFolderId = 'all'
  folderStore.listParam = undefined
  folderStore.folders = [{ id: 9, name: '工作夹', is_default: false }]
  folderStore.customFolders = [{ id: 9, name: '工作夹', is_default: false }]
  folderStore.flattenedTreeFolders = [{ id: 9, name: '工作夹', depth: 1, is_default: false }]
  tagStore.tags = ['工作', '生活']
  tagStore.activeTag = ''
  getNotes.mockResolvedValue({ data: { notes: [], total: 0 } })
})

describe('NotesListView 移动端标签筛选（v2.7.3-1）', () => {
  it('标签筛选按钮位于文件夹筛选按钮右侧，默认最左侧显示「全部笔记」', async () => {
    const w = mountList()
    await flushPromises()
    const triggers = w.find('.nl-filter-triggers')
    expect(triggers.exists()).toBe(true)
    const children = triggers.findAll('.el-dropdown')
    expect(children.length).toBe(2)
    expect(children[0].classes()).toContain('nl-folder-dropdown')
    expect(children[1].classes()).toContain('nl-tag-dropdown')
    expect(w.find('.page-title-text').text()).toBe('全部笔记')
    expect(w.find('.page-title-tag-icon').exists()).toBe(false)
  })

  it('点击标签「工作」后最左侧同步展示「[标签图标] 工作」并按标签全局筛选', async () => {
    folderStore.selectFolder(9)
    const w = mountList()
    await flushPromises()
    getNotes.mockClear()

    const tagDropdown = w.findAllComponents(ElDropdownStub)[1]
    tagDropdown.vm.$emit('command', '工作')
    await flushPromises()

    expect(tagStore.activeTag).toBe('工作')
    expect(w.find('.page-title-tag-icon').exists()).toBe(true)
    expect(w.find('.page-title-text').text()).toBe('工作')
    expect(w.find('.nl-tag-trigger').classes()).toContain('active')
    expect(getNotes).toHaveBeenCalledTimes(1)
    const params = getNotes.mock.calls[0][0]
    expect(params.tag).toBe('工作')
    expect(params.folder_id).toBeUndefined()
  })

  it('处于标签筛选态时切换文件夹或清除筛选，清空标签并恢复文件夹标题', async () => {
    tagStore.activeTag = '工作'
    const w = mountList()
    await flushPromises()
    expect(w.find('.page-title-text').text()).toBe('工作')

    // 1) 点击「清除标签筛选」
    const tagDropdown = w.findAllComponents(ElDropdownStub)[1]
    tagDropdown.vm.$emit('command', '__clear_tag__')
    await flushPromises()
    expect(tagStore.activeTag).toBe('')
    expect(w.find('.page-title-text').text()).toBe('全部笔记')
    expect(w.find('.page-title-tag-icon').exists()).toBe(false)

    // 2) 重新选标签后切换自定义文件夹
    tagDropdown.vm.$emit('command', '生活')
    await flushPromises()
    expect(w.find('.page-title-text').text()).toBe('生活')

    getNotes.mockClear()
    const folderDropdown = w.findAllComponents(ElDropdownStub)[0]
    folderDropdown.vm.$emit('command', 9)
    await flushPromises()
    expect(tagStore.activeTag).toBe('')
    expect(w.find('.page-title-text').text()).toBe('工作夹')
    expect(getNotes).toHaveBeenCalled()
    expect(getNotes.mock.calls.at(-1)[0].folder_id).toBe('9')
    expect(getNotes.mock.calls.at(-1)[0].tag).toBeUndefined()
  })

  it('无标签时标签下拉展示禁用态「暂无标签」', async () => {
    tagStore.tags = []
    const w = mountList()
    await flushPromises()
    const tagMenu = w.find('.nl-tag-dropdown')
    expect(tagMenu.text()).toContain('暂无标签')
  })

  it('标签筛选态下新建笔记与 PC 端 2.7.2 一致：落默认文件夹且不自动预填标签', async () => {
    folderStore.selectFolder(9)
    tagStore.activeTag = '工作'
    const w = mountList()
    await flushPromises()

    await w.find('.create-btn').trigger('click')
    await flushPromises()

    expect(createNote).toHaveBeenCalledTimes(1)
    const payload = createNote.mock.calls[0][0]
    expect(payload.folder_id).toBeUndefined()
    expect(payload.tags).toBe('')
  })
})

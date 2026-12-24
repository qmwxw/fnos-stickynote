import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import ElementPlus, { ElMessageBox } from 'element-plus'

const apiMocks = vi.hoisted(() => ({
  getTags: vi.fn(),
  createTag: vi.fn(),
  moveTag: vi.fn(),
  renameTag: vi.fn(),
  deleteTag: vi.fn()
}))

const msgMocks = vi.hoisted(() => ({
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn(),
  confirm: vi.fn().mockResolvedValue(true)
}))

vi.mock('@/api/note', () => ({
  getTags: apiMocks.getTags,
  createTag: apiMocks.createTag,
  moveTag: apiMocks.moveTag,
  renameTag: apiMocks.renameTag,
  deleteTag: apiMocks.deleteTag
}))

vi.mock('@/utils/message', () => ({ message: msgMocks }))

import { useTagStore } from '@/stores/tag'
import TagContextMenu from '@/components/TagContextMenu.vue'
import SidebarTagSection from '@/components/SidebarTagSection.vue'
import TagFilterDropdown from '@/components/TagFilterDropdown.vue'
import TagManageDialog from '@/components/TagManageDialog.vue'

describe('v2.7.3-2 标签新建、排序与移动端管理', () => {
  const wrappers = []

  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    apiMocks.getTags.mockResolvedValue({ data: { tags: ['生活', '工作', '学习'] } })
    apiMocks.createTag.mockResolvedValue({ data: { tag: '项目' } })
    apiMocks.moveTag.mockResolvedValue({ data: { tags: ['学习', '生活', '工作'] } })
    apiMocks.renameTag.mockResolvedValue({ data: { updated: 0 } })
    apiMocks.deleteTag.mockResolvedValue({ data: { updated: 0 } })
  })

  afterEach(() => {
    while (wrappers.length) wrappers.pop().unmount()
    document.body.innerHTML = ''
  })

  it('useTagStore.loadTags 保持后端自定义排序，createNewTag / moveTagTo 正确更新状态并提示', async () => {
    const store = useTagStore()
    await store.loadTags()
    expect(store.tags).toEqual(['生活', '工作', '学习'])

    apiMocks.getTags.mockResolvedValueOnce({ data: { tags: ['生活', '工作', '学习', '项目'] } })
    const created = await store.createNewTag(' 项目 ')
    expect(created).toBe('项目')
    expect(apiMocks.createTag).toHaveBeenCalledWith('项目')
    expect(msgMocks.success).toHaveBeenCalledWith('标签创建成功')
    expect(store.tags).toEqual(['生活', '工作', '学习', '项目'])

    const moved = await store.moveTagTo('学习', 'top')
    expect(moved).toBe(true)
    expect(apiMocks.moveTag).toHaveBeenCalledWith('学习', 'top')
    expect(store.tags).toEqual(['学习', '生活', '工作'])
  })

  it('loadTags 并发去重为一次请求，force 刷新绕过去重', async () => {
    const store = useTagStore()
    let resolveFirst
    apiMocks.getTags.mockReset()
    apiMocks.getTags.mockReturnValueOnce(new Promise((r) => { resolveFirst = r }))
    const p1 = store.loadTags()
    const p2 = store.loadTags()
    expect(apiMocks.getTags).toHaveBeenCalledTimes(1)
    resolveFirst({ data: { tags: ['甲', '乙'] } })
    await Promise.all([p1, p2])
    expect(store.tags).toEqual(['甲', '乙'])

    apiMocks.getTags.mockResolvedValueOnce({ data: { tags: ['乙', '甲'] } })
    await store.loadTags({ force: true })
    expect(apiMocks.getTags).toHaveBeenCalledTimes(2)
    expect(store.tags).toEqual(['乙', '甲'])
  })

  it('TagContextMenu 渲染 4 个排序选项并按首尾边界正确禁用', async () => {
    const wFirst = mount(TagContextMenu, {
      props: { visible: true, x: 10, y: 10, tag: '生活', index: 0, total: 3 },
      global: { plugins: [ElementPlus] }
    })
    wrappers.push(wFirst)
    await nextTick()
    const btns = Array.from(document.body.querySelectorAll('.sn-ctx-item'))
    const byText = (t) => btns.find(b => b.textContent.includes(t))
    expect(byText('向上移动').disabled).toBe(true)
    expect(byText('移动至顶部').disabled).toBe(true)
    expect(byText('向下移动').disabled).toBe(false)
    expect(byText('移动至底部').disabled).toBe(false)

    byText('向下移动').click()
    expect(wFirst.emitted('command')?.[0]).toEqual(['down', '生活'])

    await wFirst.setProps({ visible: true, tag: '学习', index: 2, total: 3 })
    await nextTick()
    const btnsLast = Array.from(document.body.querySelectorAll('.sn-ctx-item'))
    const byTextLast = (t) => btnsLast.find(b => b.textContent.includes(t))
    expect(byTextLast('向上移动').disabled).toBe(false)
    expect(byTextLast('移动至顶部').disabled).toBe(false)
    expect(byTextLast('向下移动').disabled).toBe(true)
    expect(byTextLast('移动至底部').disabled).toBe(true)
  })

  it('SidebarTagSection 标签行右侧展示 + 新建按钮，点击后创建标签并发出 ensure-expanded', async () => {
    const promptSpy = vi.spyOn(ElMessageBox, 'prompt').mockResolvedValueOnce({ value: '项目' })
    const w = mount(SidebarTagSection, {
      props: { collapsed: false, expanded: false, isNotesRoute: true, tags: ['生活', '工作'], activeTag: '' },
      global: { plugins: [ElementPlus] }
    })
    wrappers.push(w)
    const addBtn = w.find('button.sb-add-btn[title="新建标签"]')
    expect(addBtn.exists()).toBe(true)
    await addBtn.trigger('click')
    await flushPromises()
    expect(promptSpy).toHaveBeenCalled()
    expect(apiMocks.createTag).toHaveBeenCalledWith('项目')
    expect(w.emitted('ensure-expanded')).toBeTruthy()
    promptSpy.mockRestore()
  })

  it('TagFilterDropdown 顶部呈现「新建标签」和「管理标签」，无标签时隐藏「管理标签」', async () => {
    const w = mount(TagFilterDropdown, {
      props: { tags: ['生活', '工作'], activeTag: '' },
      global: {
        stubs: {
          'el-dropdown': { template: '<div><slot /><slot name="dropdown" /></div>' },
          'el-dropdown-menu': { template: '<div class="menu"><slot /></div>' },
          'el-dropdown-item': {
            props: ['command', 'disabled'],
            template: '<div class="item" :data-cmd="command"><slot /></div>'
          }
        }
      }
    })
    wrappers.push(w)
    const cmds = w.findAll('.item').map(el => el.attributes('data-cmd'))
    expect(cmds).toEqual(['__new_tag__', '__manage_tags__', '生活', '工作'])

    await w.setProps({ tags: [] })
    const emptyCmds = w.findAll('.item').map(el => el.attributes('data-cmd'))
    expect(emptyCmds).toContain('__new_tag__')
    expect(emptyCmds).not.toContain('__manage_tags__')
  })

  it('TagManageDialog 支持移动端新建标签与管理标签（上移/下移/重命名/删除及边界禁用）', async () => {
    const w = mount(TagManageDialog, {
      props: { createVisible: false, manageVisible: true, tags: ['生活', '工作'], isMobile: true },
      global: {
        plugins: [ElementPlus],
        stubs: { teleport: true }
      }
    })
    wrappers.push(w)
    await nextTick()
    const rows = w.findAll('.mt-row')
    expect(rows.length).toBe(2)
    const firstRowBtns = rows[0].findAll('button')
    const secondRowBtns = rows[1].findAll('button')
    expect(firstRowBtns.find(b => b.text().includes('上移')).attributes('disabled')).toBeDefined()
    expect(firstRowBtns.find(b => b.text().includes('下移')).attributes('disabled')).toBeUndefined()
    expect(secondRowBtns.find(b => b.text().includes('下移')).attributes('disabled')).toBeDefined()

    await firstRowBtns.find(b => b.text().includes('下移')).trigger('click')
    expect(apiMocks.moveTag).toHaveBeenCalledWith('生活', 'down')

    await secondRowBtns.find(b => b.text().includes('删除')).trigger('click')
    expect(msgMocks.confirm).toHaveBeenCalled()
    expect(apiMocks.deleteTag).toHaveBeenCalledWith('工作')
  })
})

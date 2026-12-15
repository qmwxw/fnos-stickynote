import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

const openReleasePageMock = vi.fn()
const apiGetMock = vi.fn()

vi.mock('@/api/local/transport', () => ({
  IS_DESKTOP: false
}))

vi.mock('@/api/local/desktopApi', () => ({
  openReleasePage: (...args) => openReleasePageMock(...args)
}))

vi.mock('@/api/request', () => ({
  default: {
    get: (...args) => apiGetMock(...args)
  }
}))

import AboutDialog from '@/components/AboutDialog.vue'
import EditorToolbar from '@/components/editor/EditorToolbar.vue'
import {
  GITHUB_REPO_URL,
  aboutVisible,
  aboutVersion,
  showAbout,
  closeAbout,
  openGithubRepo,
  normalizeVersion
} from '@/composables/useAbout'

const stylesDir = resolve(process.cwd(), 'src/styles')

describe('2.7.1-4 关于弹窗 GitHub 入口与 UI 样式优化', () => {
  beforeEach(() => {
    aboutVisible.value = false
    aboutVersion.value = ''
    vi.clearAllMocks()
  })

  it('showAbout 拉取并规范化版本号后打开弹窗，点击 GitHub 图标跳转公开仓库且保留弹窗开启', async () => {
    apiGetMock.mockResolvedValue({ data: { version: 'v2.7.1-4' } })
    expect(normalizeVersion('v2.7.1-4')).toBe('2.7.1-4')

    const wrapper = mount(AboutDialog, {
      props: { isMobile: false },
      global: {
        stubs: {
          ElDialog: {
            props: ['modelValue', 'title'],
            template: '<div v-if="modelValue" class="el-dialog-stub"><div class="body"><slot /></div><div class="footer"><slot name="footer" /></div></div>'
          },
          ElButton: {
            template: '<button type="button" class="el-button-stub" @click="$emit(\'click\')"><slot /></button>'
          }
        }
      }
    })

    await showAbout()
    await wrapper.vm.$nextTick()

    expect(aboutVisible.value).toBe(true)
    expect(wrapper.text()).toContain('Sticky note v2.7.1-4')
    expect(wrapper.text()).toContain('开源协议：AGPL-3.0-or-later')

    const footer = wrapper.find('.sn-about-footer')
    expect(footer.exists()).toBe(true)
    const githubBtn = footer.find('.sn-about-github-btn')
    expect(githubBtn.exists()).toBe(true)
    expect(githubBtn.attributes('aria-label')).toBe('访问 GitHub 公开仓库')

    await githubBtn.trigger('click')
    expect(openReleasePageMock).toHaveBeenCalledTimes(1)
    expect(openReleasePageMock).toHaveBeenCalledWith(GITHUB_REPO_URL)
    expect(GITHUB_REPO_URL).toBe('https://github.com/yangzhenwei777/fnos-stickynote')
    // 点外链不强制关闭弹窗
    expect(aboutVisible.value).toBe(true)

    // 点击「知道了」关闭弹窗
    await footer.find('.el-button-stub').trigger('click')
    expect(aboutVisible.value).toBe(false)

    // 直接调用 openGithubRepo / closeAbout 契约
    openGithubRepo()
    expect(openReleasePageMock).toHaveBeenCalledTimes(2)
    closeAbout()
    expect(aboutVisible.value).toBe(false)

    wrapper.unmount()
  })

  it('二次确认弹窗宽度自适应文案、按钮等宽分居中线两侧，且左下角用户菜单放大至 14px', () => {
    const ctxCss = readFileSync(resolve(stylesDir, 'ctx-menu.css'), 'utf8')
    const globalCss = readFileSync(resolve(stylesDir, 'global.css'), 'utf8')

    // 取消 210px 固定最小宽，改 max-content 贴合文案
    expect(ctxCss).toContain('width: max-content !important;')
    expect(ctxCss).toContain('min-width: 0 !important;')
    expect(ctxCss).not.toContain('min-width: 210px;')

    // 按钮采用两列等宽居中，分居弹窗中线两侧
    expect(ctxCss).toContain('grid-template-columns: 1fr 1fr;')
    expect(ctxCss).toContain('margin: 0 auto;')
    expect(globalCss).toContain('grid-template-columns: 1fr 1fr;')

    // 左下角用户菜单放大 1 个字号至 14px
    expect(ctxCss).toMatch(/\.sn-user-ctx-menu\s+\.sn-ctx-item[\s\S]*font-size:\s*14px;/)
  })

  it('笔记列表隐藏滚动条、置顶分割线改浅黑色且卡片统一 2 行等高', () => {
    const notesViewCss = readFileSync(resolve(stylesDir, 'notes-view.css'), 'utf8')
    const notesListCss = readFileSync(resolve(stylesDir, 'notes-list-view.css'), 'utf8')

    // 笔记列表隐藏滚动条
    expect(notesViewCss).toMatch(/\.note-list\s*\{[\s\S]*scrollbar-width:\s*none;/)
    expect(notesViewCss).toMatch(/\.note-list::-webkit-scrollbar\s*\{[\s\S]*display:\s*none;/)

    // 置顶分割线保持 2px 粗细，亮色浅黑 / 暗色中性微透灰白
    expect(notesViewCss).toMatch(/\.note-pin-divider\s*\{[\s\S]*height:\s*2px;[\s\S]*background:\s*rgba\(15,\s*23,\s*42,\s*0\.16\);/)
    expect(notesListCss).toMatch(/\.note-grid-pin-divider\s*\{[\s\S]*height:\s*2px;[\s\S]*background:\s*rgba\(15,\s*23,\s*42,\s*0\.16\);/)

    // 卡片列表正文统一最多 2 行并固定 2 行高度（3.2em）
    expect(notesListCss).toMatch(/\.note-preview\s*\{[\s\S]*height:\s*3\.2em;[\s\S]*-webkit-line-clamp:\s*2;/)
  })

  it('v2.7.1-5：右键深蓝边框置顶防遮挡、关于版本行同色增大1号、暗色浅红与藏蓝底纹、预览按钮间距减半', () => {
    const notesViewCss = readFileSync(resolve(stylesDir, 'notes-view.css'), 'utf8')
    const globalCss = readFileSync(resolve(stylesDir, 'global.css'), 'utf8')
    const aboutVue = readFileSync(resolve(process.cwd(), 'src/components/AboutDialog.vue'), 'utf8')

    // 1. 右键高亮边框 z-index 置顶 + 隐藏当前与前一项分隔线
    expect(notesViewCss).toMatch(/\.note-item\.context-active\s*\{[\s\S]*z-index:\s*2;/)
    expect(notesViewCss).toContain('.note-item.context-active::after')
    expect(notesViewCss).toContain('.note-item:has(+ .note-item.context-active)::after')

    // 2. 关于版本行不覆写深黑色，且字号放大 1 号至 15px
    const aboutNameBlock = aboutVue.match(/\.sn-about-name\s*\{[^}]*\}/)?.[0] || ''
    expect(aboutNameBlock).toContain('font-size: 15px;')
    expect(aboutNameBlock).not.toContain('var(--text-primary)')

    // 3 & 4. 暗色模式危险浅红与藏蓝浅底
    const darkBlock = globalCss.slice(globalCss.indexOf('html[data-theme="dark"]'))
    expect(darkBlock).toContain('--el-color-danger-light-9: #fce9e9;')
    expect(darkBlock).toContain('--el-color-error-light-9: #fce9e9;')
    expect(darkBlock).toContain('--el-color-info-light-9: #2a3a54;')
    expect(darkBlock).not.toMatch(/--el-color-danger-light-9:\s*#180707/)

    // 5. 预览区操作按钮清零 EP 默认 margin-left
    expect(notesViewCss).toMatch(/\.view-actions\s+\.el-button\s*\{[\s\S]*margin-left:\s*0;/)
  })

  it('v2.7.1-5：编辑器文字颜色与背景颜色弹框互斥且点击外部区域自动消失', async () => {
    const fakeEditor = {
      isActive: () => false,
      can: () => ({ undo: () => false, redo: () => false, sinkListItem: () => false, liftListItem: () => false }),
      getAttributes: () => ({}),
      on: vi.fn(),
      off: vi.fn(),
      chain: () => ({
        focus: () => ({
          setColor: () => ({ run: vi.fn() }),
          setHighlight: () => ({ run: vi.fn() })
        })
      })
    }

    const wrapper = mount(EditorToolbar, {
      attachTo: document.body,
      props: { editor: fakeEditor, tick: 0 },
      global: {
        stubs: {
          ElPopover: {
            props: ['visible', 'popperClass'],
            template: '<div class="el-popover-stub"><slot name="reference" /><div v-if="visible" :class="popperClass"><slot /></div></div>'
          },
          ElDropdown: { template: '<div><slot /></div>' },
          ElDropdownMenu: { template: '<div><slot /></div>' },
          ElDropdownItem: { template: '<div><slot /></div>' },
          ElButton: { template: '<button type="button"><slot /></button>' }
        }
      }
    })

    const textColorBtn = wrapper.find('button[title="文字颜色"]')
    const bgColorBtn = wrapper.find('button[title="背景颜色"]')

    // 打开文字颜色弹框
    await textColorBtn.trigger('click')
    expect(wrapper.findAll('.tb-color-popper')).toHaveLength(1)

    // 再点背景颜色：前一个自动消失，只剩 1 个弹框
    await bgColorBtn.trigger('click')
    expect(wrapper.findAll('.tb-color-popper')).toHaveLength(1)

    // 点击弹框内部不关闭
    const popperEl = wrapper.find('.tb-color-popper').element
    popperEl.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.findAll('.tb-color-popper')).toHaveLength(1)

    // 点击弹框与按钮外部区域：自动关闭
    const outsideEl = document.createElement('div')
    document.body.appendChild(outsideEl)
    outsideEl.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.findAll('.tb-color-popper')).toHaveLength(0)

    outsideEl.remove()
    wrapper.unmount()
  })
})

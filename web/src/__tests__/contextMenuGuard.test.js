import { describe, it, expect, vi, afterEach } from 'vitest'
import { shouldAllowNativeContextMenu, installContextMenuGuard } from '@/utils/contextMenuGuard'

function dispatchContextMenu(target) {
  const ev = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })
  target.dispatchEvent(ev)
  return ev
}

describe('v2.7.3-3 全局右键菜单守卫（contextMenuGuard）', () => {
  let uninstall = null

  afterEach(() => {
    if (uninstall) {
      uninstall()
      uninstall = null
    }
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('空白区域、普通按钮与自绘右键菜单内默认拦截浏览器右键', () => {
    uninstall = installContextMenuGuard(document, window)
    const blank = document.createElement('div')
    const btn = document.createElement('button')
    const ctxMenu = document.createElement('div')
    ctxMenu.className = 'sn-ctx-menu'
    document.body.append(blank, btn, ctxMenu)

    expect(dispatchContextMenu(blank).defaultPrevented).toBe(true)
    expect(dispatchContextMenu(btn).defaultPrevented).toBe(true)
    expect(dispatchContextMenu(ctxMenu).defaultPrevented).toBe(true)
  })

  it('文本输入框与 textarea 放行原生右键，但 checkbox / button 类 input 仍拦截', () => {
    uninstall = installContextMenuGuard(document, window)
    const textInput = document.createElement('input')
    textInput.type = 'text'
    const pwdInput = document.createElement('input')
    pwdInput.type = 'password'
    const textarea = document.createElement('textarea')
    const checkbox = document.createElement('input')
    checkbox.type = 'checkbox'
    document.body.append(textInput, pwdInput, textarea, checkbox)

    expect(dispatchContextMenu(textInput).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(pwdInput).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(textarea).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(checkbox).defaultPrevented).toBe(true)
  })

  it('富文本编辑区非表格段落放行原生右键，表格单元格内拦截交由自绘表格菜单处理', () => {
    uninstall = installContextMenuGuard(document, window)
    const editor = document.createElement('div')
    editor.className = 'ProseMirror'
    editor.setAttribute('contenteditable', 'true')
    const para = document.createElement('p')
    para.textContent = '正文内容'
    const table = document.createElement('table')
    const tr = document.createElement('tr')
    const td = document.createElement('td')
    td.textContent = '单元格'
    tr.appendChild(td)
    table.appendChild(tr)
    editor.append(para, table)
    document.body.appendChild(editor)

    expect(dispatchContextMenu(para).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(td).defaultPrevented).toBe(true)
  })

  it('笔记常规预览/编辑内预览/编辑态(含表格内)/大图预览/分享页/历史预览中的图片均放行原生右键', () => {
    uninstall = installContextMenuGuard(document, window)

    const cases = [
      { wrapClass: 'view-content' },
      { wrapClass: 'note-preview-content' },
      { wrapClass: 'ProseMirror' },
      { wrapClass: 'share-content' },
      { wrapClass: 'history-preview-content' }
    ]
    for (const { wrapClass } of cases) {
      const wrap = document.createElement('div')
      wrap.className = wrapClass
      const img = document.createElement('img')
      img.src = '/uploads/demo.png'
      wrap.appendChild(img)
      document.body.appendChild(wrap)
      expect(dispatchContextMenu(img).defaultPrevented).toBe(false)
      expect(dispatchContextMenu(wrap).defaultPrevented).toBe(wrapClass !== 'ProseMirror')
    }

    // 编辑态表格内插图：允许原生图片右键，同单元格空白文字仍被拦截交由表格自绘菜单
    const editor = document.createElement('div')
    editor.className = 'ProseMirror'
    editor.setAttribute('contenteditable', 'true')
    const table = document.createElement('table')
    const tr = document.createElement('tr')
    const td = document.createElement('td')
    const tdImg = document.createElement('img')
    tdImg.src = '/uploads/in-table.png'
    td.appendChild(tdImg)
    tr.appendChild(td)
    table.appendChild(tr)
    editor.appendChild(table)
    document.body.appendChild(editor)
    expect(dispatchContextMenu(tdImg).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(td).defaultPrevented).toBe(true)

    // 全屏图片查看器（NoteImagePreview）：主图 .iv-img 放行，遮罩/工具栏按钮/缩略图仍拦截
    const viewer = document.createElement('div')
    viewer.className = 'image-viewer'
    const stage = document.createElement('div')
    stage.className = 'iv-stage'
    const ivImg = document.createElement('img')
    ivImg.className = 'iv-img'
    ivImg.src = '/uploads/full.png'
    const ivBtn = document.createElement('button')
    ivBtn.className = 'iv-btn'
    const ivThumb = document.createElement('img')
    ivThumb.className = 'iv-thumb'
    ivThumb.src = '/uploads/thumb.png'
    stage.appendChild(ivImg)
    viewer.append(stage, ivBtn, ivThumb)
    document.body.appendChild(viewer)
    expect(dispatchContextMenu(ivImg).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(stage).defaultPrevented).toBe(true)
    expect(dispatchContextMenu(ivBtn).defaultPrevented).toBe(true)
    expect(dispatchContextMenu(ivThumb).defaultPrevented).toBe(true)

    // 应用 Logo 等非正文装饰图片仍拦截浏览器右键
    const sidebar = document.createElement('aside')
    sidebar.className = 'app-sidebar'
    const logoImg = document.createElement('img')
    logoImg.className = 'sb-logo-icon-img'
    logoImg.src = '/favicon.png'
    sidebar.appendChild(logoImg)
    document.body.appendChild(sidebar)
    expect(dispatchContextMenu(logoImg).defaultPrevented).toBe(true)
  })

  it('阅读态划词选中文本时仅在选区命中目标上放行原生右键，点空白区仍拦截', () => {
    uninstall = installContextMenuGuard(document, window)
    const article = document.createElement('p')
    article.textContent = '可复制的正文内容'
    const sidebar = document.createElement('aside')
    document.body.append(article, sidebar)

    vi.spyOn(window, 'getSelection').mockReturnValue({
      isCollapsed: false,
      toString: () => '可复制的',
      containsNode: (node) => node === article || article.contains(node)
    })

    expect(dispatchContextMenu(article).defaultPrevented).toBe(false)
    expect(dispatchContextMenu(sidebar).defaultPrevented).toBe(true)
  })

  it('组件自绘菜单在元素层已 preventDefault 时不冲突，且外部 capture 阶段关闭监听正常触发', () => {
    const captureDismiss = vi.fn()
    window.addEventListener('contextmenu', captureDismiss, true)
    uninstall = installContextMenuGuard(document, window)

    const folderRow = document.createElement('div')
    const openCustomMenu = vi.fn((e) => e.preventDefault())
    folderRow.addEventListener('contextmenu', openCustomMenu)
    const blank = document.createElement('div')
    document.body.append(folderRow, blank)

    const ev1 = dispatchContextMenu(folderRow)
    expect(openCustomMenu).toHaveBeenCalledTimes(1)
    expect(ev1.defaultPrevented).toBe(true)

    const ev2 = dispatchContextMenu(blank)
    expect(captureDismiss).toHaveBeenCalledTimes(2)
    expect(ev2.defaultPrevented).toBe(true)
    expect(shouldAllowNativeContextMenu(ev1, window)).toBe(false)

    window.removeEventListener('contextmenu', captureDismiss, true)
  })
})

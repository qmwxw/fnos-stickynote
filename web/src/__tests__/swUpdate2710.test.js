import { describe, it, expect, beforeEach } from 'vitest'
import { canReloadForUpdate, isEditorDirty, setEditorDirty } from '@/utils/swUpdate'

describe('v2.7.10 SW 更新安全重载保护', () => {
  beforeEach(() => {
    setEditorDirty(false)
    document.body.innerHTML = ''
    if (document.activeElement && document.activeElement !== document.body) {
      document.activeElement.blur?.()
    }
  })

  it('编辑脏状态阻止自动重载', () => {
    setEditorDirty(true)
    expect(isEditorDirty()).toBe(true)
    expect(canReloadForUpdate()).toBe(false)
    setEditorDirty(false)
    expect(canReloadForUpdate()).toBe(true)
  })

  it('焦点位于输入控件、select、textarea 或 ProseMirror 时不重载', () => {
    const input = document.createElement('input')
    const select = document.createElement('select')
    const textarea = document.createElement('textarea')
    const pm = document.createElement('div')
    pm.className = 'ProseMirror'
    pm.contentEditable = 'true'
    pm.tabIndex = 0
    const inner = document.createElement('span')
    inner.textContent = 'x'
    pm.appendChild(inner)
    document.body.append(input, select, textarea, pm)

    for (const el of [input, select, textarea, pm, inner]) {
      el.focus()
      expect(canReloadForUpdate()).toBe(false)
    }
    document.activeElement?.blur?.()
    expect(canReloadForUpdate()).toBe(true)
  })
})

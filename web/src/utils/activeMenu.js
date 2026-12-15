// 全局悬浮菜单互斥管理器（v2.7.1-2）：
// 任意时刻全屏最多允许打开一个自定义菜单（文件夹菜单 / 笔记菜单 / 左下角用户菜单）。
let activeCloser = null

export function registerActiveMenu(closeFn) {
  if (activeCloser && activeCloser !== closeFn) {
    const prev = activeCloser
    activeCloser = closeFn
    try {
      prev()
    } catch {}
    return
  }
  activeCloser = closeFn
}

export function unregisterActiveMenu(closeFn) {
  if (activeCloser === closeFn) {
    activeCloser = null
  }
}

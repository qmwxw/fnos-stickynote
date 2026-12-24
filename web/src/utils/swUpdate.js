const UPDATE_CHECK_INTERVAL = 30 * 60 * 1000
let lastCheck = 0
let dirty = false

/** 编辑区持有未保存内容时调用，阻止自动重载/补齐更新打断编辑。 */
export function setEditorDirty(value) {
  dirty = !!value
}

export function isEditorDirty() {
  return dirty
}

export function canReloadForUpdate() {
  if (dirty) return false
  const active = typeof document !== 'undefined' ? document.activeElement : null
  if (!active) return true
  if (active.isContentEditable) return false
  const tag = active.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return false
  return !active.closest?.('.ProseMirror')
}

function reloadIfSafe() {
  if (!canReloadForUpdate()) return false
  window.location.reload()
  return true
}

/**
 * 注册 PWA Service Worker。
 * - 等待型更新：新 SW 不会抢跑接管并强制刷新正在编辑的页面；
 * - 定时/回到前台检查更新（节流），用户自然刷新/下次打开时无缝切换；
 * - 旧页面加载失效动态 chunk 时（部署后旧文件名不存在）仅在安全状态重载。
 */
export function registerAppServiceWorker() {
  if (typeof window === 'undefined') return

  window.addEventListener('vite:preloadError', (event) => {
    if (reloadIfSafe()) event.preventDefault()
  })

  if (!('serviceWorker' in navigator) || !import.meta.env.PROD) return

  const register = async () => {
    try {
      const reg = await navigator.serviceWorker.register('./sw.js', {
        scope: './',
        updateViaCache: 'none'
      })
      lastCheck = Date.now()
      reg.addEventListener('updatefound', () => {
        const installing = reg.installing
        if (!installing) return
        installing.addEventListener('statechange', () => {
          if (installing.state === 'installed' && navigator.serviceWorker.controller) {
            // 新版本处于 waiting：旧页面/旧预缓存继续自洽，不强制刷新丢编辑内容。
          }
        })
      })
    } catch { /* 注册失败不影响应用主流程 */ }
  }

  if (document.readyState === 'complete') register()
  else window.addEventListener('load', register, { once: true })

  const checkForUpdate = () => {
    const now = Date.now()
    if (now - lastCheck < UPDATE_CHECK_INTERVAL) return
    lastCheck = now
    navigator.serviceWorker.getRegistration?.().then((reg) => reg?.update?.()).catch(() => {})
  }

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') checkForUpdate()
  })
  setInterval(checkForUpdate, UPDATE_CHECK_INTERVAL)
}

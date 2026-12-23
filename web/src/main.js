import { createApp } from 'vue'
import { createPinia } from 'pinia'
// Element Plus 组件与样式由 unplugin 按需自动注入（见 vite.config.js），
// 此处仅保留暗色主题的 CSS 变量（按需注入不含主题变量）
import 'element-plus/theme-chalk/dark/css-vars.css'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import App from './App.vue'
import router from './router'
import './styles/global.css'
import './styles/ctx-menu.css'
import './styles/attachment.css'
import { useTheme } from './composables/useTheme'
import { sanitizeLocalStorage } from './utils/storage'
import { clearBootGuard, showBootFailure } from './utils/bootGuard'
import { installContextMenuGuard } from './utils/contextMenuGuard'

// v21.195 存量自愈（必须在任何 store/router 初始化之前）：
// 旧版本会把字面量 "undefined" 写进 localStorage.user（JSON.stringify(undefined) 的
// 退化输出），导致 auth store 初始化抛错 → 根组件渲染中断 → 整个窗口纯白。
// 这里先把确证为毒的键清掉，**老用户升级后无需手工清数据**。
try {
  const { removed, scanned } = sanitizeLocalStorage()
  if (removed.length) {
    console.warn(`[boot] 已清理损坏的本地存储键（扫描 ${scanned} 项）: ${removed.join(', ')}`)
  }
} catch (e) {
  console.warn('[boot] 本地存储自愈跳过:', e)
}

const app = createApp(App)

for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component)
}

app.use(createPinia())
app.use(router)

// Initialize theme
const { initTheme } = useTheme()
initTheme()

// v21.194/v21.195：启动占位三态。挂载成功才移除；挂载失败把占位转失败态
//（展示错误摘要 + 保留纯 HTML 的「重新加载」出口），杜绝「无任何提示的纯白」。
try {
  app.mount('#app')
  clearBootGuard()
} catch (err) {
  showBootFailure(err?.message || String(err))
  throw err
}

// v2.7.3-3：屏蔽空白区浏览器原生右键菜单（仅放行输入框/编辑区非表格/划词选中文本）。
installContextMenuGuard()


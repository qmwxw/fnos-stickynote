import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore, LOGGED_OUT_KEY } from '@/stores/auth'
import { getSetupStatus } from '@/api/auth'
import { message } from '@/utils/message'
import { detectBase } from '@/utils/appBase'
import { canReloadForUpdate } from '@/utils/swUpdate'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/LoginView.vue')
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/RegisterView.vue')
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/views/ForgotPasswordView.vue')
  },
  {
    // 2.6.0 分享链接公开只读页（无需登录；单段路由 + query token，兼容网关子路径）
    path: '/share',
    name: 'Share',
    component: () => import('@/views/ShareView.vue')
  },
  {
    // 个人模式初始化失败（网络来源受限/来源校验失败/服务不可用/账号异常）的明确错误与重试页；
    // 单段路由，兼容飞牛网关子路径，不显示传统登录或注册表单。
    path: '/personal-unavailable',
    name: 'PersonalUnavailable',
    component: () => import('@/views/PersonalUnavailableView.vue')
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      {
        path: '',
        name: 'Notes',
        component: () => import('@/views/NotesView.vue')
      },
      {
        path: 'notes-list',
        name: 'NotesList',
        component: () => import('@/views/NotesListView.vue')
      },
      {
        path: 'trash',
        name: 'Trash',
        component: () => import('@/views/TrashView.vue')
      },
      {
        path: 'profile',
        name: 'Profile',
        component: () => import('@/views/ProfileView.vue')
      },
      // ⭐ v2.1.3：管理后台路由**一律单段**（admin-users 而非 admin/users）。
      //
      // 动因（2.1.2 遗留的已知限制）：fnOS 手机 App 经网关 /app/<appname>/ 加载，
      // 且网关可能**剥掉**前缀转发。此时服务端算不出挂载点，浏览器只能按地址栏
      // 解析 `./assets/…` 这样的相对引用——
      //   单段路由 /app/stickynote/admin-users → 解析到 /app/stickynote/assets/…  ✅
      //   多段路由 /app/stickynote/admin/users → 解析到 /app/stickynote/admin/assets/… ❌
      // 深路由 URL 里的**路由段越多，相对基址就被多吃掉一层**。
      // 把所有路由压成单段后，无论前缀剥不剥、路由多深、是否整页刷新，
      // 相对引用都稳定落在挂载点根上，这条限制从"已知"变成"不存在"。
      //
      // 兼容：旧的 /admin/xxx 由下方 legacyAdminRedirects 永久重定向（保留 query 与 hash）。
      {
        path: 'admin-users',
        name: 'AdminUsers',
        component: () => import('@/views/admin/UsersView.vue'),
        meta: { requiresAdmin: true }
      },
      {
        path: 'admin-logs',
        name: 'AdminLogs',
        component: () => import('@/views/AdminLogsView.vue'),
        meta: { requiresAdmin: true }
      },
      {
        path: 'admin-configs',
        name: 'AdminConfigs',
        component: () => import('@/views/admin/ConfigView.vue'),
        meta: { requiresAdmin: true }
      },
      {
        path: 'admin-limits',
        name: 'AdminLimits',
        component: () => import('@/views/admin/LimitsView.vue'),
        meta: { requiresAdmin: true }
      },
      {
        path: 'admin-backup',
        name: 'AdminBackup',
        component: () => import('@/views/admin/BackupView.vue'),
        meta: { requiresAdmin: true }
      },
      {
        path: 'admin-mcp',
        name: 'AdminMcp',
        component: () => import('@/views/admin/McpView.vue'),
        meta: { requiresAdmin: true }
      }
    ]
  }
]

// v2.1.3 兼容层：2.1.2 及更早版本的 /admin/xxx 深链接仍然可用。
// 放在顶层（不进 MainLayout children）：redirect 在路由匹配阶段就解析成新路径，
// 守卫随后按**新路由**的 meta 判定，权限语义与原来完全一致。
// 用函数式 redirect 保 query 与 hash——备份页带 ?id=… 这类参数时不会丢。
const legacyAdminRedirects = [
  ['/admin/users', '/admin-users'],
  ['/admin/logs', '/admin-logs'],
  ['/admin/configs', '/admin-configs'],
  ['/admin/limits', '/admin-limits'],
  ['/admin/backup', '/admin-backup'],
  ['/admin/mcp', '/admin-mcp']
].map(([from, to]) => ({
  path: from,
  redirect: (route) => ({ path: to, query: route.query, hash: route.hash })
}))

routes.push(...legacyAdminRedirects)

const router = createRouter({
  // v2.1.2 移动端子路径根治：history 基址跟随实际挂载点。
  // 根路径（fnOS Web 桌面直连）→ ''；子路径（/app/<appname>/ 网关）→ '/app/<appname>'。
  history: createWebHistory(detectBase()),
  routes
})

// 自动登录恢复每次应用加载只尝试一次（避免每次导航都请求 refresh）
let refreshAttempted = false

router.beforeEach(async (to, from, next) => {
  const auth = useAuthStore()

  if (to.name !== 'Share') {
    // 个人模式默认开启：首屏自动建立个人会话，不要求注册/登录/输入密码。
    // 错误由 store 分类保存（来源受限、域名/同源校验、账号异常、服务连接失败），
    // 通过 /personal-unavailable 展示并重试；仅后端明确关闭个人模式才进入标准登录。
    if (!auth.isAuthenticated && !auth.hasPersonalError) {
      await auth.initPersonalSession()
    }

    if (!auth.isAuthenticated && auth.hasPersonalError) {
      if (to.name !== 'PersonalUnavailable') {
        const query = to.fullPath && to.fullPath !== '/' ? { from: to.fullPath } : {}
        next({ name: 'PersonalUnavailable', query })
        return
      }
      next()
      return
    }

    if (to.name === 'PersonalUnavailable') {
      if (auth.isAuthenticated) {
        next('/')
      } else if (auth.personalMode === false) {
        next('/login')
      } else {
        next()
      }
      return
    }

    if ((to.name === 'Login' || to.name === 'Register' || to.name === 'ForgotPassword') && auth.personalMode !== false) {
      next(auth.isAuthenticated ? '/' : '/personal-unavailable')
      return
    }
  }

  // 无本地会话状态时，尝试用 refresh cookie 恢复会话（自动登录）；
  // 显式登出后（logged_out 标志）跳过——fnOS 反代/iframe 下残留 cookie 可能未清，
  // 放任 tryRefresh 会把刚登出的会话复活（v18.1 真机退出失效的根因）。
  if (!auth.isAuthenticated && !refreshAttempted && !localStorage.getItem(LOGGED_OUT_KEY) && to.name !== 'Share') {
    refreshAttempted = true
    await auth.tryRefresh()
  }

  // 首次访问检查：仅在未登录时探测是否为首装（个人模式/已登录会话无需重复请求）
  if ((to.path === '/login' || to.path === '/') && !auth.isAuthenticated) {
    try {
      const { data } = await getSetupStatus()
      if (data.needs_setup && to.path !== '/register') {
        next('/register?setup=true')
        return
      }
    } catch (e) {
      // 错误分类：服务异常/断网给出明确反馈，其余情况不阻塞流程
      if (e.response?.status === 503) {
        message.error('服务暂时不可用，请稍后再试')
      } else if (e.code === 'ERR_NETWORK') {
        message.error('无法连接到服务器，请确认应用正在运行')
      } else {
        console.error('Setup status check failed:', e)
      }
    }
  }

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    next(auth.personalMode === false ? '/login' : '/personal-unavailable')
  } else if (to.meta.requiresAdmin && !auth.isAdmin) {
    // v21.107 P2-14：非管理员进后台不再静默弹回首页（此前表现为"点了没反应"）
    message.error('该页面需要管理员权限')
    next('/')
  } else if ((to.path === '/login' || to.path === '/register') && auth.isAuthenticated) {
    next('/')
  } else {
    next()
  }
})

// v21.195 白屏兜底：动态 import（路由懒加载 chunk）失败在 Vue Router 里被吞成
// 导航错误，router-view 保持空白 → 又一次纯白屏且无任何提示。
// 处置：识别 chunk/动态导入类错误 → 整页重载一次；同一会话内不重复重载（防循环）。
const CHUNK_RELOAD_FLAG = 'sn_chunk_reload'
const CHUNK_ERR_RE = /Failed to fetch dynamically imported module|Importing a module script failed|dynamically imported module|ChunkLoadError|Loading chunk/i

router.onError((err, to) => {
  const msg = String((err && err.message) || err || '')
  if (!CHUNK_ERR_RE.test(msg)) return
  // 编辑中不自动重载，避免未保存内容丢失；保存/离开编辑区后再刷新即可恢复新资源
  if (!canReloadForUpdate()) {
    message.warning('页面资源已更新，请先保存当前编辑内容后再刷新')
    return
  }
  try {
    if (sessionStorage.getItem(CHUNK_RELOAD_FLAG) === '1') return
    sessionStorage.setItem(CHUNK_RELOAD_FLAG, '1')
  } catch { /* 隐私模式降级：仍重载一次 */ }
  console.warn('[router] 路由组件加载失败，整页重载一次:', msg, to?.fullPath || '')
  window.location.reload()
})

router.afterEach(() => {
  // 成功导航即解除「已重载过」标记：后续若再遇chunk 失败仍可自愈一次
  try { sessionStorage.removeItem(CHUNK_RELOAD_FLAG) } catch { /* 忽略 */ }
})

export default router

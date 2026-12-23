import axios from 'axios'
import { message } from '@/utils/message'
import { apiBase, withBase } from '@/utils/appBase'
import { grantHeader, clearGrants } from '@/utils/folderGrants'
import {
  classifyPersonalError,
  classifyPersonalResponse,
  savePersonalError,
  clearPersonalError
} from '@/utils/personalError'

// 双通道认证：
// - httpOnly cookie 为主通道（浏览器环境，XSS 无法读取）
// - Authorization 头为兜底通道（cookie 不可用的环境，如部分内嵌 webview），
//   后端中间件本就"头优先、cookie 兜底"，双通道零冲突。
// token 存储遵循"记住我"语义：勾选→localStorage（最长 30 天）；
// 未勾选→sessionStorage（关闭标签页即清），暴露面最小化。
const ACCESS_KEY = 'access_token'
const REFRESH_KEY = 'refresh_token'
// 与 stores/auth.js 的 LOGGED_OUT_KEY 同键（此处不便引 store 防循环依赖）：
// 显式登出后，401 拦截器不得再用残留 refresh cookie 尝试复活会话。
const LOGGED_OUT_KEY = 'logged_out'

export function setTokens(access, refresh, remember) {
  clearTokens()
  const store = remember ? localStorage : sessionStorage
  if (access) store.setItem(ACCESS_KEY, access)
  if (refresh) store.setItem(REFRESH_KEY, refresh)
}

// 仅换新 access（refresh 不动）：remember 状态由 refresh 所在存储推断
export function updateAccessToken(access) {
  if (!access) return
  const store = localStorage.getItem(REFRESH_KEY) ? localStorage : sessionStorage
  store.setItem(ACCESS_KEY, access)
}

// v21.90 N-06：refresh token 轮换后同步更新本地存储（remember 语义由 refresh 所在存储推断）
export function updateRefreshToken(refresh) {
  if (!refresh) return
  const store = localStorage.getItem(REFRESH_KEY) ? localStorage : sessionStorage
  store.setItem(REFRESH_KEY, refresh)
}

export function getAccessToken() {
  return localStorage.getItem(ACCESS_KEY) || sessionStorage.getItem(ACCESS_KEY)
}

export function getRefreshToken() {
  return localStorage.getItem(REFRESH_KEY) || sessionStorage.getItem(REFRESH_KEY)
}

export function clearTokens() {
  localStorage.removeItem(ACCESS_KEY)
  localStorage.removeItem(REFRESH_KEY)
  sessionStorage.removeItem(ACCESS_KEY)
  sessionStorage.removeItem(REFRESH_KEY)
}

const api = axios.create({
  // v2.1.2：API 基址跟随挂载点。根路径 → '/api'（与原口径一致）；
  // 子路径（fnOS 网关 /app/<appname>/）→ '/app/<appname>/api'，
  // 否则请求会落到宿主根、被飞牛主站接管。
  baseURL: apiBase()
})

// 请求拦截：本地有 token 就带 Authorization 头（cookie 环境同样无害，后端头优先）
// 应用上下文标识：仅用于真实飞牛 Unix Socket 网关 + 已配置可信 WebView 来源主机时，
// 验证请求来自本应用前端（普通跨站表单无法附加自定义请求头）。
export const PERSONAL_APP_HEADER = 'X-StickyNote-App'
export const PERSONAL_APP_ID = 'stickynote-personal'

api.interceptors.request.use(config => {
  config.headers[PERSONAL_APP_HEADER] = PERSONAL_APP_ID
  const token = getAccessToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  // v2.3.0：文件夹解锁令牌（随请求头携带，用于加密文件夹访问校验）
  const grants = grantHeader()
  if (grants) {
    config.headers['X-Folder-Grants'] = grants
  }
  return config
})

// 双 token 机制：access token（2h）过期后，业务请求收到 401 时
// 先用 refresh 换取新 access，再透明重试原请求；
// refresh 也失效时才清理本地状态并跳转登录。
// 并发请求共享同一次刷新调用，避免惊群。
let refreshPromise = null

// v21.108 P1-12：跨标签页刷新单飞。remember=true 时 token 存 localStorage 多标签共享，
// 两个标签同时用同一旧 refresh 换票会触发后端一次性轮转的重放检测 → 整个 family 被撤、
// 两标签先后掉线（审查 P1-12）。用 localStorage 锁做跨标签单飞：抢到锁的标签负责刷新，
// 未抢到的等待对方完成（轮询 access token 变化/锁释放），超时则兜底自刷。
const REFRESH_LOCK_KEY = 'refresh_inflight'
const REFRESH_LOCK_TTL = 6000

function tryAcquireRefreshLock() {
  const now = Date.now()
  const raw = Number(localStorage.getItem(REFRESH_LOCK_KEY) || 0)
  if (raw && now - raw < REFRESH_LOCK_TTL) return false
  localStorage.setItem(REFRESH_LOCK_KEY, String(now))
  return true
}

function releaseRefreshLock() {
  localStorage.removeItem(REFRESH_LOCK_KEY)
}

// 等待其他标签刷新完成：access token 相对快照发生变化即视为新票就绪；锁被释放也重试一次
function waitForPeerRefresh(oldAccess, timeoutMs = 5000) {
  return new Promise((resolve) => {
    const start = Date.now()
    const timer = setInterval(() => {
      const cur = getAccessToken()
      if ((cur && cur !== oldAccess) || !localStorage.getItem(REFRESH_LOCK_KEY) || Date.now() - start > timeoutMs) {
        clearInterval(timer)
        resolve(!!(cur && cur !== oldAccess))
      }
    }, 150)
  })
}

export function refreshSession() {
  // 显式登出后禁止复活：直接拒绝，走下方登出清理（清 token + 跳登录页）
  if (localStorage.getItem(LOGGED_OUT_KEY)) {
    return Promise.reject(new Error('logged out'))
  }
  if (!refreshPromise) {
    const doRefresh = () => {
      // 用裸 axios 调用，绕开本实例的拦截器，防止刷新请求自身触发 401 循环。
      // body 带 refresh_token（头通道）；为空对象时后端自动回退读 cookie（cookie 通道）。
      const body = getRefreshToken() ? { refresh_token: getRefreshToken() } : {}
      // v2.1.2：刷新端点同样跟随挂载点（裸 axios 不读实例 baseURL）。
      return axios.post(`${apiBase()}/auth/refresh`, body, { headers: { [PERSONAL_APP_HEADER]: PERSONAL_APP_ID } })
        .then(res => {
          // 刷新成功：本地 access 同步换新（cookie 也已由后端同步下发）
          updateAccessToken(res.data?.access_token)
          // v21.90 N-06：refresh token 轮换——后端每次刷新签发新 refresh，本地同步替换
          updateRefreshToken(res.data?.refresh_token)
          return res
        })
    }
    if (tryAcquireRefreshLock()) {
      // 本标签为刷新者：完成后释放锁
      refreshPromise = doRefresh().finally(() => { refreshPromise = null; releaseRefreshLock() })
    } else {
      // 其他标签在刷：等它完成，直接借用 localStorage 里的新票（getAccessToken 每次实时读取，
      // 重试请求会自动带上）；等待超时/失败则兜底自刷（退化为旧行为，不至于更糟）
      const oldAccess = getAccessToken()
      refreshPromise = waitForPeerRefresh(oldAccess).then(ok => {
        if (ok) return { data: { access_token: getAccessToken(), refresh_token: getRefreshToken() } }
        return doRefresh()
      }).finally(() => { refreshPromise = null })
    }
  }
  return refreshPromise
}

// 这些端点的 401 不代表"access 过期"，不触发刷新（登录失败、刷新失败等）
const NO_REFRESH_PATHS = [
  '/auth/login',
  '/auth/register',
  '/auth/refresh',
  '/auth/personal-session',
  '/auth/forgot-password',
  '/auth/verify-answer'
]

function isExplicitStandardMode() {
  return localStorage.getItem('personal_mode') === 'false'
}

function redirectToPersonalUnavailable(info) {
  savePersonalError(info)
  try { localStorage.setItem('personal_mode', 'true') } catch { /* ignore */ }
  clearTokens()
  clearGrants()
  localStorage.removeItem('user')
  localStorage.removeItem('userId')
  const target = withBase('/personal-unavailable')
  if (window.location.pathname !== target) {
    window.location.replace(target)
  }
}

api.interceptors.response.use(
  res => res,
  async err => {
    const status = err.response?.status
    const url = err.config?.url || ''
    const skipRefresh = NO_REFRESH_PATHS.some(p => url.includes(p))
    const urlIsPersonalSession = url.includes('/auth/personal-session')

    if (status === 401 && !skipRefresh && !err.config.__retried) {
      let renewed = false
      let personalFailure = null
      try {
        await refreshSession()
        renewed = true
      } catch {
        // refresh 失效：免登录个人模式下尝试重新建立个人会话（不要求用户登录）
      }
      if (!renewed && !urlIsPersonalSession) {
        try {
          const { data } = await axios.post(`${apiBase()}/auth/personal-session`, {}, {
            headers: { 'X-Personal-Session': '1', [PERSONAL_APP_HEADER]: PERSONAL_APP_ID }
          })
          if (data?.enabled && data?.access_token) {
            setTokens(data.access_token, data.refresh_token, false)
            if (data.user) {
              localStorage.setItem('user', JSON.stringify(data.user))
              if (data.user.id) localStorage.setItem('userId', String(data.user.id))
            }
            localStorage.setItem('personal_mode', 'true')
            localStorage.removeItem(LOGGED_OUT_KEY)
            clearPersonalError()
            renewed = true
          } else if (data?.enabled === false && !data?.error && data?.personal_mode !== true && !data?.code) {
            // 后端明确关闭个人模式：继续标准登录流程
          } else {
            personalFailure = classifyPersonalResponse(data)
          }
        } catch (e) {
          const explicitStandard = isExplicitStandardMode()
          const hasServerData = !!(e?.response?.data && (e.response.data.personal_mode === true || e.response.data.error || e.response.data.code))
          if (!explicitStandard || hasServerData) {
            personalFailure = classifyPersonalError(e)
          }
        }
      }
      if (renewed) {
        err.config.__retried = true
        return api(err.config)
      }
      if (personalFailure) {
        redirectToPersonalUnavailable(personalFailure)
        return Promise.reject(err)
      }
    }

    if (status === 401 && urlIsPersonalSession && !isExplicitStandardMode()) {
      redirectToPersonalUnavailable(classifyPersonalError(err))
      return Promise.reject(err)
    }

    // v21.107 P1-6：429 统一兜底提示（同文案去重，透传调用点弹相同文案不会双弹）；
    // 登录/注册/找回等自带文案的端点已在 skipRefresh 名单内跳过，由调用点展示。
    if (status === 429 && !skipRefresh) {
      message.errorOnce(err.response?.data?.error || '请求过于频繁，请稍后再试', 3000)
    }

    if (status === 401) {
      // v21.108 P1-10：被动失效（会话过期/他端改密/被管理员处置）跳登录前给出原因，
      // 不再「页面突然就回登录页」零解释。主动登出（logged_out 在位）不弹——调用点已提示。
      const activeLogout = localStorage.getItem(LOGGED_OUT_KEY)
      if (!activeLogout && window.location.pathname !== withBase('/login')) {
        message.errorOnce(err.response?.data?.error || '登录状态已失效，请重新登录', 2000)
      }
      clearTokens()
      clearGrants()
      localStorage.removeItem('user')
      localStorage.removeItem('userId')
      if (window.location.pathname !== withBase('/login')) {
        // v21.107 P2-20：replace 不留历史条目，减轻登出/被踢后浏览器后退看到残留页
        window.location.replace(withBase('/login'))
      }
    }
    return Promise.reject(err)
  }
)

export default api

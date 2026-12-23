import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import {
  classifyPersonalError,
  classifyPersonalResponse,
  readPersonalError,
  clearPersonalError
} from '@/utils/personalError'

const getPersonalSession = vi.fn()

vi.mock('@/api/auth', () => ({
  getPersonalSession: (...args) => getPersonalSession(...args)
}))

import { useAuthStore } from '@/stores/auth'

function rejection (status, data) {
  return { response: { status, data }, message: 'request failed' }
}

describe('utils/personalError', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('按后端错误代码映射明确的中文错误说明', () => {
    const info = classifyPersonalResponse({
      enabled: false,
      personal_mode: true,
      code: 'personal_network_forbidden',
      error: 'blocked by policy'
    }, 403)
    expect(info.code).toBe('personal_network_forbidden')
    expect(info.title).toContain('网络来源')
    expect(info.detail).toBe('blocked by policy')
    expect(info.status).toBe(403)
    expect(info.retryable).toBe(true)
  })

  it('区分账号歧义、账号异常、会话创建失败与来源校验失败', () => {
    expect(classifyPersonalResponse({ code: 'personal_account_ambiguous' }).title).toContain('多个账号')
    expect(classifyPersonalResponse({ code: 'personal_account_unavailable' }).title).toContain('个人账号')
    expect(classifyPersonalResponse({ code: 'personal_session_failed' }).title).toContain('会话创建失败')
    expect(classifyPersonalResponse({ code: 'personal_origin_rejected' }).title).toContain('域名校验')
  })

  it('网络错误与非网络服务端错误可区分', () => {
    expect(classifyPersonalError({ code: 'ERR_NETWORK', message: 'Network Error' }).code).toBe('personal_network_error')
    expect(classifyPersonalError(rejection(503, { error: 'db unavailable' })).code).toBe('personal_server_error')
  })

  it('错误可持久化到 sessionStorage 并清除', () => {
    const info = classifyPersonalResponse({ code: 'personal_network_forbidden' })
    sessionStorage.setItem('personal_session_error', JSON.stringify(info))
    expect(readPersonalError()?.code).toBe('personal_network_forbidden')
    clearPersonalError()
    expect(readPersonalError()).toBeNull()
  })
})

describe('auth store 个人会话初始化与重试', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    sessionStorage.clear()
    getPersonalSession.mockReset()
  })

  it('初始化成功自动建立个人会话并持久化个人模式', async () => {
    localStorage.setItem('logged_out', '1')
    getPersonalSession.mockResolvedValue({
      data: {
        enabled: true,
        user: { id: 7, username: 'personal', role: 'admin' },
        access_token: 'access-1',
        refresh_token: 'refresh-1'
      }
    })
    const auth = useAuthStore()
    const result = await auth.initPersonalSession()
    expect(result.ok).toBe(true)
    expect(auth.isAuthenticated).toBe(true)
    expect(auth.user.id).toBe(7)
    expect(auth.personalMode).toBe(true)
    expect(auth.hasPersonalError).toBe(false)
    expect(localStorage.getItem('personal_mode')).toBe('true')
    expect(localStorage.getItem('logged_out')).toBeNull()
    expect(sessionStorage.getItem('access_token')).toBe('access-1')
  })

  it('仅后端明确返回 enabled=false（无错误信息）才切换到标准模式', async () => {
    getPersonalSession.mockResolvedValue({ data: { enabled: false } })
    const auth = useAuthStore()
    const result = await auth.initPersonalSession()
    expect(result.standard).toBe(true)
    expect(auth.personalMode).toBe(false)
    expect(auth.personalModeKnown).toBe(true)
    expect(auth.hasPersonalError).toBe(false)
  })

  it('403 来源受限不跳标准登录，记录 personal_network_forbidden 错误', async () => {
    getPersonalSession.mockRejectedValue(rejection(403, {
      enabled: false,
      personal_mode: true,
      code: 'personal_network_forbidden',
      error: 'network blocked'
    }))
    const auth = useAuthStore()
    const result = await auth.initPersonalSession()
    expect(result.personal).toBe(true)
    expect(auth.personalMode).toBe(true)
    expect(auth.hasPersonalError).toBe(true)
    expect(auth.personalError.code).toBe('personal_network_forbidden')
    expect(auth.personalError.detail).toBe('network blocked')
    expect(readPersonalError()?.code).toBe('personal_network_forbidden')
  })

  it('账号歧义与账号异常保留明确错误代码', async () => {
    getPersonalSession.mockRejectedValueOnce(rejection(503, { code: 'personal_account_ambiguous', error: 'multi users' }))
    const auth = useAuthStore()
    await auth.initPersonalSession()
    expect(auth.personalError.code).toBe('personal_account_ambiguous')

    getPersonalSession.mockRejectedValueOnce(rejection(503, { code: 'personal_account_unavailable', error: 'disabled' }))
    await auth.retryPersonalSession()
    expect(auth.personalError.code).toBe('personal_account_unavailable')
  })

  it('重试成功后清除错误并进入已认证状态', async () => {
    getPersonalSession
      .mockRejectedValueOnce(rejection(403, { personal_mode: true, code: 'personal_origin_rejected', error: 'origin' }))
      .mockResolvedValueOnce({
        data: {
          enabled: true,
          user: { id: 1, username: 'personal', role: 'admin' },
          access_token: 'a2',
          refresh_token: 'r2'
        }
      })
    const auth = useAuthStore()
    await auth.initPersonalSession()
    expect(auth.hasPersonalError).toBe(true)
    const result = await auth.retryPersonalSession()
    expect(result.ok).toBe(true)
    expect(auth.hasPersonalError).toBe(false)
    expect(auth.isAuthenticated).toBe(true)
    expect(readPersonalError()).toBeNull()
  })

  it('网络不可用记录 network_error 并保留个人模式上下文', async () => {
    getPersonalSession.mockRejectedValue({ code: 'ERR_NETWORK', message: 'Network Error' })
    const auth = useAuthStore()
    const result = await auth.initPersonalSession()
    expect(result.personal).toBe(true)
    expect(auth.personalError.code).toBe('personal_network_error')
    expect(auth.personalMode).toBe(true)
    expect(localStorage.getItem('personal_mode')).toBe('true')
  })

  it('已确认标准模式下网络异常才回退标准流程', async () => {
    localStorage.setItem('personal_mode', 'false')
    getPersonalSession.mockRejectedValue({ code: 'ERR_NETWORK', message: 'Network Error' })
    const auth = useAuthStore()
    const result = await auth.initPersonalSession()
    expect(result.standard).toBe(true)
    expect(auth.hasPersonalError).toBe(false)
  })
})

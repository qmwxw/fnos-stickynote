import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const apiGet = vi.hoisted(() => vi.fn())
vi.mock('@/api/request', () => ({ default: { get: apiGet } }))

import { useConfigStore, DEFAULT_SITE_TITLE } from '@/stores/config'

describe('v2.7.10 站点标题与公共配置加载', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    apiGet.mockReset()
    document.title = ''
  })

  it('默认标题为「个人笔记」，并同步到 document.title', () => {
    const s = useConfigStore()
    expect(DEFAULT_SITE_TITLE).toBe('个人笔记')
    expect(s.siteTitle).toBe('个人笔记')
    expect(document.title).toBe('个人笔记')
  })

  it('并发 fetchPublicConfig 去重为一次请求，保留自定义站点标题', async () => {
    let resolve
    apiGet.mockReturnValue(new Promise((r) => { resolve = r }))
    const s = useConfigStore()
    const p1 = s.fetchPublicConfig()
    const p2 = s.fetchPublicConfig()
    expect(apiGet).toHaveBeenCalledTimes(1)
    resolve({ data: { site_title: '我的私人工作台', allow_register: 'false' } })
    await Promise.all([p1, p2])
    expect(s.siteTitle).toBe('我的私人工作台')
    expect(s.allowRegister).toBe(false)
    expect(document.title).toBe('我的私人工作台')
  })

  it('force 刷新绕过进行中请求，且旧响应不覆盖新响应', async () => {
    const resolvers = []
    apiGet.mockImplementation(() => new Promise((r) => { resolvers.push(r) }))
    const s = useConfigStore()
    const p1 = s.fetchPublicConfig()
    const p2 = s.fetchPublicConfig({ force: true })
    expect(apiGet).toHaveBeenCalledTimes(2)
    // 新请求先返回，旧请求后返回：旧响应必须被序号丢弃
    resolvers[1]({ data: { site_title: '新标题', allow_register: 'true' } })
    await p2
    expect(s.siteTitle).toBe('新标题')
    resolvers[0]({ data: { site_title: '过期旧标题', allow_register: 'false' } })
    await p1
    expect(s.siteTitle).toBe('新标题')
    expect(document.title).toBe('新标题')
  })

  it('分享页路径下不同步覆盖 document.title（由 ShareView 自行维护）', async () => {
    window.history.replaceState({}, '', '/share?t=abc')
    apiGet.mockResolvedValue({ data: { site_title: '我的站点', allow_register: 'true' } })
    const s = useConfigStore()
    document.title = '保留标题'
    s.siteTitle = '其他站点'
    expect(document.title).toBe('保留标题')
    await s.fetchPublicConfig()
    expect(document.title).toBe('保留标题')
    window.history.replaceState({}, '', '/')
  })
})

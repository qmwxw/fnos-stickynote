/**
 * Windows 客户端自签 HTTPS 证书安全提示与确认登录前端单测（v2.7.3-1）：
 * 1. confirmUntrustedCert 展示完整异常类型、指纹与变更告警，取消/确认语义正确；
 * 2. DesktopAccountCard 支持自签 HTTPS（含内网 IP 反代）弹窗确认信任并续跑登录；
 * 3. DesktopAccountCard 展示已信任自签证书摘要并支持撤销信任；
 * 4. LoginView 桌面端入口同样完整接入证书确认与取消中止语义；
 * 5. formatAuthError 正确清理 CERT_VERIFY_FAILED 前缀。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

vi.mock('@/api/local/transport', () => ({ IS_DESKTOP: true }))

const confirmMock = vi.fn()
const promptMock = vi.fn()
const alertMock = vi.fn().mockResolvedValue()
vi.mock('element-plus', () => ({
  ElMessageBox: {
    confirm: (...args) => confirmMock(...args),
    prompt: (...args) => promptMock(...args),
    alert: (...args) => alertMock(...args)
  }
}))

const trustServerCertMock = vi.fn()
const revokeTrustedCertMock = vi.fn()
const listTrustedCertsMock = vi.fn()
const clearAllTrustedCertsMock = vi.fn()
vi.mock('@/api/local/desktopTls', () => ({
  trustServerCert: (...args) => trustServerCertMock(...args),
  revokeTrustedCert: (...args) => revokeTrustedCertMock(...args),
  listTrustedCerts: (...args) => listTrustedCertsMock(...args),
  clearAllTrustedCerts: (...args) => clearAllTrustedCertsMock(...args)
}))

const authStatusMock = vi.fn()
const remoteLoginMock = vi.fn()
const remoteLoginTOTPMock = vi.fn()
vi.mock('@/api/local/desktopApi', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    authStatus: (...args) => authStatusMock(...args),
    syncScheduleStatus: vi.fn().mockResolvedValue({}),
    remoteLogin: (...args) => remoteLoginMock(...args),
    remoteLoginTOTP: (...args) => remoteLoginTOTPMock(...args),
    logoutDesktop: vi.fn(),
    bootstrapNow: vi.fn(),
    forceFullResync: vi.fn(),
    syncPaused: vi.fn().mockResolvedValue(false),
    exportDiagnostics: vi.fn().mockResolvedValue(''),
    fetchRuntimeStatus: vi.fn().mockResolvedValue(null),
    resetRenderSafeMode: vi.fn().mockResolvedValue(),
    checkForUpdates: vi.fn().mockResolvedValue(null),
    openReleasePage: vi.fn().mockResolvedValue(),
    hardReloadHome: vi.fn(),
    installSyncRefreshPolling: vi.fn(() => vi.fn())
  }
})

const routerPushMock = vi.fn()
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPushMock, replace: vi.fn() })
}))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ login: vi.fn().mockResolvedValue({}) })
}))
vi.mock('@/stores/config', () => ({
  useConfigStore: () => ({
    siteTitle: 'Sticky note',
    allowRegister: true,
    fetchPublicConfig: vi.fn().mockResolvedValue()
  })
}))
vi.mock('@/api/auth', () => ({
  getSetupStatus: vi.fn().mockResolvedValue({ data: { needs_setup: false } }),
  verifyTotp: vi.fn()
}))
vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() }
}))

import { confirmUntrustedCert, formatCertFingerprintShort } from '../utils/tlsCertPrompt'
import { formatAuthError } from '../api/local/desktopApi'
import DesktopAccountCard from '../components/DesktopAccountCard.vue'
import LoginView from '../views/LoginView.vue'

const SAMPLE_CERT = {
  host_port: '192.168.31.100:8443',
  reason_code: 'SELF_SIGNED',
  reason: '自签名证书（不受系统信任）',
  reasons: ['自签名证书（不受系统信任）', '证书域名/IP 与当前访问地址不匹配', '证书已过期'],
  changed: false,
  subject: 'nas.local',
  issuer: 'nas.local',
  dns_names: ['nas.local'],
  not_before: '2025-01-01T00:00:00Z',
  not_after: '2026-01-01T00:00:00Z',
  fingerprint: 'AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99'
}

function collectVNodeText (node) {
  if (!node) return ''
  if (typeof node === 'string' || typeof node === 'number') return String(node)
  if (Array.isArray(node)) return node.map(collectVNodeText).join(' ')
  if (node.children) return collectVNodeText(node.children)
  return ''
}

function mountCard () {
  return mount(DesktopAccountCard, {
    global: {
      stubs: {
        'el-alert': { template: '<div class="ea"><slot /></div>' },
        'el-input': {
          props: ['modelValue', 'placeholder', 'disabled'],
          emits: ['update:modelValue'],
          template: '<input class="ei" :placeholder="placeholder" :disabled="disabled" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        },
        'el-button': {
          props: ['disabled'],
          emits: ['click'],
          template: '<button class="eb" :disabled="disabled" @click="$emit(\'click\')"><slot /></button>'
        }
      }
    }
  })
}

function mountLogin () {
  return mount(LoginView, {
    global: {
      stubs: {
        'el-alert': { template: '<div />' },
        'el-icon': { template: '<i />' },
        'el-checkbox': { template: '<input type="checkbox" />' },
        'el-input': {
          props: ['modelValue', 'placeholder'],
          emits: ['update:modelValue'],
          template: '<input class="li" :placeholder="placeholder" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        },
        'el-button': { emits: ['click'], template: '<button class="lb" @click="$emit(\'click\')"><slot /></button>' },
        'router-link': { template: '<a><slot /></a>' }
      }
    }
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  authStatusMock.mockResolvedValue({ logged_in: false })
  confirmMock.mockResolvedValue('confirm')
  trustServerCertMock.mockResolvedValue()
  revokeTrustedCertMock.mockResolvedValue()
  listTrustedCertsMock.mockResolvedValue([])
  clearAllTrustedCertsMock.mockResolvedValue()
})

describe('Desktop TLS 自签证书安全提示与按指纹信任（v2.7.3-1）', () => {
  it('confirmUntrustedCert 展示全部异常类型与完整 SHA-256 指纹，确认返回 true / 取消返回 false', async () => {
    const ok = await confirmUntrustedCert(SAMPLE_CERT)
    expect(ok).toBe(true)
    expect(confirmMock).toHaveBeenCalledTimes(1)
    const [vnode, title, opts] = confirmMock.mock.calls[0]
    expect(title).toBe('服务器证书不受信任')
    expect(opts.confirmButtonText).toBe('信任此证书并继续登录')
    expect(opts.autofocus).toBe(false)
    const text = collectVNodeText(vnode)
    expect(text).toContain('192.168.31.100:8443')
    expect(text).toContain('自签名证书（不受系统信任）')
    expect(text).toContain('证书域名/IP 与当前访问地址不匹配')
    expect(text).toContain('证书已过期')
    expect(text).toContain(SAMPLE_CERT.fingerprint)

    // 变更态展示警告标题与原指纹，取消返回 false
    confirmMock.mockRejectedValueOnce('cancel')
    const ok2 = await confirmUntrustedCert({
      ...SAMPLE_CERT,
      changed: true,
      previous_fingerprint: '11:22:33'
    })
    expect(ok2).toBe(false)
    expect(confirmMock.mock.calls[1][1]).toBe('警告：服务器证书已变更')
    expect(collectVNodeText(confirmMock.mock.calls[1][0])).toContain('11:22:33')
  })

  it('formatCertFingerprintShort 与 formatAuthError 正确格式化证书提示', () => {
    expect(formatCertFingerprintShort(SAMPLE_CERT.fingerprint)).toContain('…')
    expect(formatAuthError(new Error('CERT_VERIFY_FAILED: 服务器证书已变更'))).toBe('服务器证书已变更')
  })

  it('DesktopAccountCard：HTTPS 内网反代地址不禁用登录，确认自签证书后自动信任并完成登录', async () => {
    remoteLoginMock
      .mockResolvedValueOnce({ cert_untrusted: true, cert_info: SAMPLE_CERT })
      .mockResolvedValueOnce({ server_url: 'https://192.168.31.100:8443', first_sync_done: true })

    const w = mountCard()
    await flushPromises()
    const inputs = w.findAll('.ei')
    await inputs[0].setValue('https://192.168.31.100:8443')
    await inputs[1].setValue('alice')
    await inputs[2].setValue('pw-123456')
    await flushPromises()

    const loginBtn = w.findAll('.eb').find(b => b.text() === '登录')
    expect(loginBtn.attributes('disabled')).toBeUndefined()
    await loginBtn.trigger('click')
    await flushPromises()

    expect(confirmMock).toHaveBeenCalledTimes(1)
    expect(trustServerCertMock).toHaveBeenCalledWith('https://192.168.31.100:8443', SAMPLE_CERT)
    expect(remoteLoginMock).toHaveBeenCalledTimes(2)
  })

  it('DesktopAccountCard：展示已信任自签证书摘要，点击撤销证书信任后调用 revokeTrustedCert', async () => {
    authStatusMock.mockResolvedValue({
      logged_in: true,
      online: true,
      server_url: 'https://192.168.31.100:8443',
      username: 'alice',
      trusted_cert: {
        host_port: '192.168.31.100:8443',
        fingerprint: SAMPLE_CERT.fingerprint
      }
    })
    const w = mountCard()
    await flushPromises()
    expect(w.text()).toContain('已信任自签证书')
    const revokeBtn = w.findAll('.eb').find(b => b.text() === '撤销证书信任')
    expect(revokeBtn).toBeTruthy()
    await revokeBtn.trigger('click')
    await flushPromises()

    expect(revokeTrustedCertMock).toHaveBeenCalledWith('https://192.168.31.100:8443')
  })

  it('DesktopAccountCard：HTTP 直连下也可打开「受信任证书」管理全部记录并单条撤销/清空', async () => {
    authStatusMock.mockResolvedValue({
      logged_in: true,
      online: true,
      server_url: 'http://192.168.31.100:13389',
      username: 'alice'
    })
    listTrustedCertsMock.mockResolvedValue([
      { host_port: 'nas1.local:8443', fingerprint: SAMPLE_CERT.fingerprint, subject: 'nas1.local' },
      { host_port: 'nas2.local:8443', fingerprint: '11:22:33:44', subject: 'nas2.local' }
    ])
    const w = mount(DesktopAccountCard, {
      global: {
        stubs: {
          'el-alert': { template: '<div class="ea"><slot /></div>' },
          'el-dialog': {
            props: ['modelValue'],
            template: '<div v-if="modelValue" class="ed"><slot /><slot name="footer" /></div>'
          },
          'el-input': { template: '<input class="ei" />' },
          'el-button': { emits: ['click'], template: '<button class="eb" @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })
    await flushPromises()
    const manageBtn = w.findAll('.eb').find(b => b.text().includes('受信任证书 (2)'))
    expect(manageBtn).toBeTruthy()
    await manageBtn.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('nas1.local:8443')
    expect(w.text()).toContain('nas2.local:8443')

    const revokeBtns = w.findAll('.ed .eb').filter(b => b.text() === '撤销信任')
    await revokeBtns[0].trigger('click')
    await flushPromises()
    expect(revokeTrustedCertMock).toHaveBeenCalledWith('nas1.local:8443')

    const clearAllBtn = w.findAll('.ed .eb').find(b => b.text() === '清空全部')
    await clearAllBtn.trigger('click')
    await flushPromises()
    expect(clearAllTrustedCertsMock).toHaveBeenCalledTimes(1)
  })

  it('LoginView：用户取消证书确认时不调用 trustServerCert、不重试登录；确认后自动续登', async () => {
    confirmMock.mockRejectedValueOnce('cancel')
    remoteLoginMock.mockResolvedValueOnce({ cert_untrusted: true, cert_info: SAMPLE_CERT })

    const w = mountLogin()
    await flushPromises()
    const inputs = w.findAll('.li')
    await inputs[0].setValue('https://nas.local:8443')
    await inputs[1].setValue('alice')
    await inputs[2].setValue('pw-123456')

    const submitBtn = w.findAll('.lb').find(b => b.text().includes('登录并同步'))
    await submitBtn.trigger('click')
    await flushPromises()
    expect(trustServerCertMock).not.toHaveBeenCalled()
    expect(remoteLoginMock).toHaveBeenCalledTimes(1)

    // 再次点击并确认信任
    confirmMock.mockResolvedValueOnce('confirm')
    remoteLoginMock
      .mockResolvedValueOnce({ cert_untrusted: true, cert_info: SAMPLE_CERT })
      .mockResolvedValueOnce({ server_url: 'https://nas.local:8443', first_sync_done: true })
    await inputs[2].setValue('pw-123456')
    await submitBtn.trigger('click')
    await flushPromises()

    expect(trustServerCertMock).toHaveBeenCalledWith('https://nas.local:8443', SAMPLE_CERT)
    expect(remoteLoginMock).toHaveBeenCalledTimes(3)
    expect(routerPushMock).toHaveBeenCalledWith('/')
  })
})

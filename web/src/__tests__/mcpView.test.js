import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { h } from 'vue'

vi.mock('@/api/mcp', () => ({
  getMCPStatus: vi.fn(),
  updateMCPConfig: vi.fn(),
  testMCPConnection: vi.fn(),
  getMCPCallLogs: vi.fn(),
  clearMCPCallLogs: vi.fn()
}))

vi.mock('@/utils/message', () => ({
  message: {
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    info: vi.fn(),
    errorOnce: vi.fn(),
    confirm: vi.fn().mockResolvedValue(true)
  }
}))

vi.mock('@/components/editor/codeBlockCopy', () => ({
  copyCodeText: vi.fn().mockResolvedValue(true)
}))

import McpView from '@/views/admin/McpView.vue'
import {
  getMCPStatus,
  updateMCPConfig,
  testMCPConnection,
  getMCPCallLogs,
  clearMCPCallLogs
} from '@/api/mcp'
import { copyCodeText } from '@/components/editor/codeBlockCopy'
import { message } from '@/utils/message'
import {
  buildClientSnippets,
  browserMcpHref,
  mergeMcpEndpoints,
  preferredMcpEndpointUrl
} from '@/utils/mcpConnect'
import { readFileSync } from 'node:fs'

const ElButtonStub = {
  name: 'ElButton',
  props: { disabled: { type: Boolean, default: false }, loading: { type: Boolean, default: false } },
  emits: ['click'],
  setup(props, { slots, emit }) {
    return () => h('button', {
      disabled: props.disabled || props.loading,
      onClick: () => { if (!props.disabled && !props.loading) emit('click') }
    }, slots.default?.())
  }
}

const ElSwitchStub = {
  name: 'ElSwitch',
  props: {
    modelValue: { type: Boolean, default: false },
    disabled: { type: Boolean, default: false },
    activeText: { type: String, default: '' },
    inactiveText: { type: String, default: '' }
  },
  emits: ['update:modelValue', 'change'],
  setup(props, { emit }) {
    return () => h('button', {
      'data-value': String(props.modelValue),
      disabled: props.disabled,
      onClick: () => emit('change', !props.modelValue)
    }, props.modelValue ? props.activeText : props.inactiveText)
  }
}

const ElInputStub = {
  name: 'ElInput',
  props: { modelValue: { type: String, default: '' }, type: { type: String, default: 'text' } },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () => h(props.type === 'textarea' ? 'textarea' : 'input', {
      value: props.modelValue,
      onInput: e => emit('update:modelValue', e.target.value)
    })
  }
}

const globalStubs = {
  'el-button': ElButtonStub,
  'el-switch': ElSwitchStub,
  'el-input': ElInputStub
}

function sampleStatus(overrides = {}) {
  return {
    enabled: true,
    running: true,
    status: 'running',
    personal_mode: true,
    read_only: false,
    server: { name: 'stickynote-personal', version: '2.7.8' },
    protocol: { default: '2025-03-26', supported: ['2025-11-25', '2025-06-18', '2025-03-26'] },
    transport: { name: 'Streamable HTTP', detail: 'POST /mcp · JSON-RPC 2.0' },
    auth: { mode: 'none', summary: '个人模式无需 Token / API Key' },
    tool_count: 38,
    read_only_tool_count: 13,
    effective_tool_count: 38,
    tools: [
      {
        name: 'note_create',
        title: '创建笔记',
        description: '创建一篇新笔记',
        category: 'notes',
        category_label: '笔记',
        read_only: false,
        destructive: false,
        parameters: [{ name: 'title', description: '笔记标题', required: true, schema: { type: 'string' } }]
      },
      {
        name: 'note_list',
        title: '笔记列表',
        description: '分页读取笔记',
        category: 'notes',
        category_label: '笔记',
        read_only: true,
        destructive: false,
        parameters: [{ name: 'page', description: '页码', required: false, schema: { type: 'integer' } }]
      }
    ],
    categories: [{ id: 'notes', label: '笔记', tool_count: 2 }],
    current_url: 'http://192.168.1.50:13390/mcp',
    endpoints: [
      { url: 'http://192.168.1.50:13390/mcp', kind: 'lan', label: '局域网地址', source: 'request', current: true, detail: '来自当前请求' },
      { url: 'http://100.101.102.103:13390/mcp', kind: 'vpn', label: 'VPN / 异地组网地址', source: 'interface', current: false },
      { url: 'https://author.fnos.net/app/stickynote-personal/mcp', kind: 'fnos_gateway', label: '飞牛网关 / FN Connect 地址', source: 'request', current: false },
      { url: 'https://notes.example.com/mcp', kind: 'custom_domain', label: '自定义域名地址', source: 'request', current: false }
    ],
    manual_endpoints: ['https://manual.example.com/mcp'],
    network_policy: {
      mode: 'trusted',
      mode_label: '可信网络模式（默认）',
      trusted_cidrs: ['192.168.0.0/16', '100.64.0.0/10'],
      default_trusted_cidrs: ['192.168.0.0/16', '100.64.0.0/10'],
      allowed_origins: ['https://author.fnos.net'],
      trusted_proxies: [],
      allow_loopback: false,
      summary: '仅允许可信局域网 / VPN / 飞牛网关访问'
    },
    warnings: [
      '个人版 MCP 无需 Token / API Key，任何能访问该地址的客户端都拥有笔记与附件读写权限，切勿暴露公网。'
    ],
    ...overrides
  }
}

function sampleLogs() {
  return {
    logs: [
      { id: 2, method: 'tools/call', tool_name: 'note_create', result: 'success', duration_ms: 12, created_at: '2026-12-23T10:00:00Z' },
      { id: 1, method: 'tools/call', tool_name: 'note_create', result: 'readonly_denied', duration_ms: 2, created_at: '2026-12-23T09:59:00Z' }
    ],
    total: 2,
    page: 1,
    page_size: 10,
    retention_limit: 500
  }
}

describe('MCP 连接地址与客户端配置工具', () => {
  it('当前浏览器地址跟随挂载前缀，不凭空生成 LAN/VPN 地址', () => {
    const loc = { origin: 'https://author.fnos.net', pathname: '/app/stickynote-personal/admin-mcp' }
    expect(browserMcpHref(loc, '/app/stickynote-personal')).toBe('https://author.fnos.net/app/stickynote-personal/mcp')
    expect(browserMcpHref(null)).toBe('')

    const status = sampleStatus()
    const merged = mergeMcpEndpoints(status, loc, '/app/stickynote-personal')
    expect(merged.some(ep => ep.url === 'https://author.fnos.net/app/stickynote-personal/mcp')).toBe(true)
    expect(merged.filter(ep => ep.url === 'https://author.fnos.net/app/stickynote-personal/mcp')).toHaveLength(1)
    expect(merged.some(ep => ep.url === 'http://10.0.0.99/mcp')).toBe(false)
    expect(preferredMcpEndpointUrl(status, merged)).toBe('http://192.168.1.50:13390/mcp')
  })

  it('为 Codeg、Claude Code、Codex、Cursor 生成可直接复制的配置', () => {
    const snippets = buildClientSnippets('http://192.168.1.50:13390/mcp')
    expect(snippets.map(s => s.id)).toEqual(['codeg', 'claude-code', 'codex', 'cursor'])
    const codeg = snippets.find(s => s.id === 'codeg')
    expect(codeg.code).toContain('"mcpServers"')
    expect(codeg.code).toContain('"url": "http://192.168.1.50:13390/mcp"')
    const claude = snippets.find(s => s.id === 'claude-code')
    expect(claude.code).toContain('claude mcp add --transport http stickynote-personal http://192.168.1.50:13390/mcp')
    const codex = snippets.find(s => s.id === 'codex')
    expect(codex.code).toContain('[mcp_servers.stickynote-personal]')
    expect(codex.code).toContain('url = "http://192.168.1.50:13390/mcp"')
    expect(snippets.find(s => s.id === 'cursor').filename).toBe('.cursor/mcp.json')
  })
})

describe('MCP 可视化管理页', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getMCPStatus.mockResolvedValue({ data: sampleStatus() })
    getMCPCallLogs.mockResolvedValue({ data: sampleLogs() })
    updateMCPConfig.mockResolvedValue({
      data: { message: 'MCP 配置已更新', status: sampleStatus({ enabled: false }) }
    })
    testMCPConnection.mockResolvedValue({
      data: {
        ok: true,
        target: 'http://192.168.1.50:13390/mcp',
        mode: 'http_probe',
        protocol_version: '2025-03-26',
        server_info: { name: 'stickynote-personal', version: '2.7.8' },
        tool_count: 2,
        registry_tool_count: 38,
        read_only_requests: ['initialize', 'tools/list'],
        steps: [
          { name: 'initialize', label: 'initialize（协议握手）', ok: true, duration_ms: 8, details: 'protocolVersion=2025-03-26' },
          { name: 'tools/list', label: 'tools/list（工具列表）', ok: true, duration_ms: 4, details: '2 个工具' }
        ]
      }
    })
    clearMCPCallLogs.mockResolvedValue({ data: { message: 'MCP 调用记录已清除', deleted: 2 } })
  })

  it('展示真实状态、协议/版本、传输、鉴权、动态工具数、地址、警告与工具清单', async () => {
    const wrapper = mount(McpView, { global: { stubs: globalStubs } })
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('MCP 服务')
    expect(text).toContain('运行中')
    expect(text).toContain('2025-03-26')
    expect(text).toContain('stickynote-personal v2.7.8')
    expect(text).toContain('Streamable HTTP')
    expect(text).toContain('免密钥（无 Token / API Key）')
    expect(text).toContain('38 个')
    expect(text).toContain('只读 13 个')
    expect(text).toContain('读写权限')
    expect(text).toContain('http://192.168.1.50:13390/mcp')
    expect(text).toContain('http://100.101.102.103:13390/mcp')
    expect(text).toContain('https://author.fnos.net/app/stickynote-personal/mcp')
    expect(text).toContain('https://notes.example.com/mcp')
    expect(text).toContain('统一网络访问策略')
    expect(text).toContain('可信网络模式（默认）')
    expect(text).toContain('note_create')
    expect(text).toContain('创建一篇新笔记')
    expect(text).toContain('笔记标题')
    expect(text).toContain('note_list')
    expect(text).toContain('note_create')
    expect(wrapper.findAll('.mcp-log-row')).toHaveLength(3) // header + 2 logs
    expect(wrapper.text()).toContain('成功')
    expect(wrapper.text()).toContain('只读已拒绝')
    expect(wrapper.text()).toContain('12 ms')
    wrapper.unmount()
  })

  it('支持复制地址、切换客户端配置并执行真实连接测试', async () => {
    const wrapper = mount(McpView, { global: { stubs: globalStubs } })
    await flushPromises()

    const lanRow = wrapper.findAll('.mcp-endpoint-row').find(row => row.text().includes('局域网地址'))
    await lanRow.find('button').trigger('click')
    await flushPromises()
    expect(copyCodeText).toHaveBeenCalledWith('http://192.168.1.50:13390/mcp')
    expect(message.success).toHaveBeenCalledWith('已复制局域网地址')

    const codexTab = wrapper.findAll('.mcp-snippet-tabs button').find(b => b.text().includes('Codex'))
    await codexTab.trigger('click')
    expect(wrapper.find('.mcp-snippet-code').text()).toContain('[mcp_servers.stickynote-personal]')
    const copySnippet = wrapper.findAll('button').find(b => b.text().includes('复制配置'))
    await copySnippet.trigger('click')
    await flushPromises()
    expect(copyCodeText).toHaveBeenLastCalledWith(expect.stringContaining('url = "http://192.168.1.50:13390/mcp"'))

    const testBtn = wrapper.findAll('button').find(b => b.text().includes('开始连接测试'))
    await testBtn.trigger('click')
    await flushPromises()
    expect(testMCPConnection).toHaveBeenCalledWith('')
    expect(wrapper.text()).toContain('连接通过')
    expect(wrapper.text()).toContain('initialize（协议握手）')
    expect(wrapper.text()).toContain('tools/list（工具列表）')
    wrapper.unmount()
  })

  it('开关和手动地址保存走后端配置接口，清除日志二次确认', async () => {
    const wrapper = mount(McpView, { global: { stubs: globalStubs } })
    await flushPromises()

    await wrapper.find('.mcp-enable-switch').trigger('click')
    await flushPromises()
    expect(updateMCPConfig).toHaveBeenCalledWith({ enabled: false })
    expect(message.success).toHaveBeenCalledWith('MCP 配置已更新')

    const textarea = wrapper.find('textarea')
    await textarea.setValue('https://notes.example.com/mcp\nhttps://extra.example.com/mcp')
    const saveManual = wrapper.findAll('button').find(b => b.text().includes('保存手动地址'))
    await saveManual.trigger('click')
    await flushPromises()
    expect(updateMCPConfig).toHaveBeenCalledWith({
      manual_endpoints: ['https://notes.example.com/mcp', 'https://extra.example.com/mcp']
    })

    const clearBtn = wrapper.findAll('button').find(b => b.text().includes('清空记录'))
    await clearBtn.trigger('click')
    await flushPromises()
    expect(message.confirm).toHaveBeenCalled()
    expect(clearMCPCallLogs).toHaveBeenCalled()
    expect(getMCPCallLogs).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('标准模式显示不可用状态并禁用开关', async () => {
    getMCPStatus.mockResolvedValue({
      data: sampleStatus({ status: 'standard_mode', personal_mode: false, enabled: false, running: false })
    })
    const wrapper = mount(McpView, { global: { stubs: globalStubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('标准模式不可用')
    expect(wrapper.find('.mcp-enable-switch').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })
})

describe('移动端、暗色主题与附件队列适配门禁', () => {
  it('MCP 页/布局使用响应式栅格、主题变量和移动安全区', () => {
    const view = readFileSync('src/views/admin/McpView.vue', 'utf8')
      + readFileSync('src/views/admin/mcp/mcpView.css', 'utf8')
    const layout = readFileSync('src/layouts/MainLayout.vue', 'utf8')
    const queue = readFileSync('src/components/editor/AttachmentUploadQueue.vue', 'utf8')
    expect(view).toContain('@media (max-width: 768px)')
    expect(view).toContain('var(--bg-primary)')
    expect(view).toContain('env(safe-area-inset-bottom')
    expect(layout).toContain('100dvh')
    expect(layout).toContain('env(safe-area-inset-top')
    expect(layout).toContain('env(safe-area-inset-left')
    expect(queue).toContain('env(safe-area-inset-bottom')
    expect(queue).toContain('45dvh')
    expect(queue).toContain('var(--success-color')
    expect(queue).toContain('var(--danger-color')
    expect(queue).toContain('touch-action: manipulation')
  })
})

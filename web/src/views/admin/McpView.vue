<template>
  <div class="admin-container mcp-page">
    <header class="mcp-header">
      <div>
        <h2>MCP 服务</h2>
        <p class="mcp-subtitle">
          个人版免密钥 Streamable HTTP MCP 服务：查看状态、接入地址、工具清单、只读权限与调用记录。
        </p>
      </div>
      <div class="mcp-header-actions">
        <span
          class="mcp-status-pill"
          :class="'pill-' + status.status"
        >
          {{ statusText }}
        </span>
        <el-button
          :loading="loading"
          @click="refreshAll"
        >
          刷新
        </el-button>
      </div>
    </header>

    <div class="mcp-warning-stack">
      <div
        v-for="(warning, idx) in status.warnings"
        :key="idx"
        class="mcp-warning"
        :class="{ 'warning-danger': idx === 0 || warning.includes('全部来源') }"
        role="alert"
      >
        {{ warning }}
      </div>
    </div>

    <section class="mcp-panel mcp-control-panel">
      <div class="mcp-panel-head">
        <div>
          <h3>服务开关与权限模式</h3>
          <p class="mcp-muted">
            配置持久化生效；只读权限由后端强制校验，不只是界面隐藏。
          </p>
        </div>
        <el-button
          size="small"
          type="primary"
          :loading="saving"
          @click="loadStatus"
        >
          同步状态
        </el-button>
      </div>
      <div class="mcp-switch-grid">
        <div class="mcp-switch-card">
          <div>
            <strong>启用 MCP 服务</strong>
            <p class="mcp-muted">
              默认开启；关闭后所有 /mcp 请求返回 403（mcp_disabled）。
            </p>
          </div>
          <el-switch
            :model-value="Boolean(status.enabled)"
            :disabled="saving || !status.personal_mode"
            active-text="已启用"
            inactive-text="已关闭"
            inline-prompt
            class="mcp-enable-switch"
            @change="saveConfig({ enabled: $event })"
          />
        </div>
        <div class="mcp-switch-card">
          <div>
            <strong>只读模式</strong>
            <p class="mcp-muted">
              开启后仅暴露只读工具，写操作返回 JSON-RPC -32003。
            </p>
          </div>
          <el-switch
            :model-value="Boolean(status.read_only)"
            :disabled="saving || !status.personal_mode"
            active-text="只读"
            inactive-text="读写"
            inline-prompt
            class="mcp-readonly-switch"
            @change="saveConfig({ read_only: $event })"
          />
        </div>
      </div>
    </section>

    <section class="mcp-stat-grid">
      <div class="mcp-stat-card">
        <span class="mcp-stat-label">服务状态</span>
        <strong class="mcp-stat-value">{{ statusText }}</strong>
        <span class="mcp-muted">{{ status.personal_mode ? '个人模式（免登录）' : '标准登录模式' }}</span>
      </div>
      <div class="mcp-stat-card">
        <span class="mcp-stat-label">协议与服务版本</span>
        <strong class="mcp-stat-value">{{ status.protocol.default || '—' }}</strong>
        <span class="mcp-muted">
          {{ status.server.name || 'stickynote-personal' }} v{{ status.server.version || '—' }}
        </span>
      </div>
      <div class="mcp-stat-card">
        <span class="mcp-stat-label">传输方式</span>
        <strong class="mcp-stat-value">{{ status.transport.name || '—' }}</strong>
        <span class="mcp-muted">{{ status.transport.detail || '/mcp · JSON-RPC 2.0' }}</span>
      </div>
      <div class="mcp-stat-card">
        <span class="mcp-stat-label">鉴权方式</span>
        <strong class="mcp-stat-value">{{ authModeText }}</strong>
        <span class="mcp-muted">{{ status.auth.summary || '个人模式无需 API Key / Token' }}</span>
      </div>
      <div class="mcp-stat-card">
        <span class="mcp-stat-label">工具数量（动态）</span>
        <strong class="mcp-stat-value">{{ status.tool_count ?? 0 }} 个</strong>
        <span class="mcp-muted">
          只读 {{ status.read_only_tool_count ?? 0 }} 个 · 当前生效 {{ status.effective_tool_count ?? status.tool_count ?? 0 }} 个
        </span>
      </div>
    </section>

    <section class="mcp-panel">
      <div class="mcp-panel-head">
        <div>
          <h3>当前连接地址</h3>
          <p class="mcp-muted">
            自动识别当前访问地址、局域网、VPN、飞牛网关与自定义域名；识别不到时可用下方手动地址补充。
          </p>
        </div>
        <el-button
          size="small"
          type="primary"
          plain
          :disabled="!endpoints.length"
          @click="copyText(currentEndpointUrl, '当前连接地址')"
        >
          复制当前地址
        </el-button>
      </div>

      <div
        v-if="endpoints.length"
        class="mcp-endpoint-list"
      >
        <div
          v-for="ep in endpoints"
          :key="ep.url"
          class="mcp-endpoint-row"
          :class="{ current: ep.current }"
        >
          <div class="mcp-endpoint-main">
            <span class="mcp-endpoint-label">
              {{ ep.kindText }}
              <span
                v-if="ep.current"
                class="mcp-badge badge-ok"
              >当前</span>
            </span>
            <code class="mcp-endpoint-url">{{ ep.url }}</code>
            <span
              v-if="ep.detail"
              class="mcp-muted mcp-endpoint-detail"
            >{{ ep.detail }}</span>
          </div>
          <el-button
            size="small"
            @click="copyText(ep.url, ep.kindText)"
          >
            复制
          </el-button>
        </div>
      </div>
      <p
        v-else
        class="mcp-empty"
      >
        暂未自动识别到可用地址，请在下方补充手动地址
      </p>

      <div class="mcp-manual-box">
        <label class="mcp-manual-label">手动补充地址（自动识别不到时使用，每行一个，最多 10 个，路径需以 /mcp 结尾）</label>
        <el-input
          v-model="manualText"
          type="textarea"
          :rows="3"
          placeholder="https://notes.example.com/mcp"
          class="mcp-manual-input"
        />
        <div class="mcp-manual-actions">
          <span class="mcp-muted">仅允许 http/https，不允许携带账号、查询参数或片段。</span>
          <el-button
            type="primary"
            size="small"
            :loading="saving"
            @click="saveManualEndpoints"
          >
            保存手动地址
          </el-button>
        </div>
      </div>
    </section>

    <section class="mcp-panel">
      <div class="mcp-panel-head">
        <div>
          <h3>客户端接入配置</h3>
          <p class="mcp-muted">
            个人模式直接使用 HTTP 地址，无需 API Key / Token；以下示例可直接复制。
          </p>
        </div>
      </div>
      <div class="mcp-snippet-tabs">
        <button
          v-for="item in snippets"
          :key="item.id"
          type="button"
          class="mcp-chip"
          :class="{ active: activeSnippetId === item.id }"
          @click="activeSnippetId = item.id"
        >
          {{ item.name }}
        </button>
      </div>
      <div
        v-if="activeSnippet"
        class="mcp-snippet-box"
      >
        <div class="mcp-snippet-head">
          <div>
            <strong>{{ activeSnippet.name }}</strong>
            <span class="mcp-muted"> · {{ activeSnippet.filename }}</span>
            <p class="mcp-muted">
              {{ activeSnippet.hint }}
            </p>
          </div>
          <el-button
            size="small"
            type="primary"
            plain
            @click="copyText(activeSnippet.code, activeSnippet.name + ' 配置')"
          >
            复制配置
          </el-button>
        </div>
        <pre class="mcp-snippet-code"><code>{{ activeSnippet.code }}</code></pre>
        <p class="mcp-muted mcp-endpoint-detail">
          当前示例使用地址：{{ currentEndpointUrl || '尚未识别地址' }}
        </p>
      </div>
    </section>

    <section class="mcp-panel">
      <div class="mcp-panel-head">
        <div>
          <h3>真实连接测试</h3>
          <p class="mcp-muted">
            实际发送只读 initialize 与 tools/list JSON-RPC 请求，并校验协议版本、服务身份、工具列表，而非只看 HTTP 200。
          </p>
        </div>
      </div>
      <div class="mcp-test-controls">
        <select
          v-model="testTarget"
          class="mcp-select"
          aria-label="选择测试地址"
        >
          <option value="">
            当前访问地址（本机进程内校验，不依赖外部网络）
          </option>
          <option
            v-for="ep in endpoints"
            :key="'test-' + ep.url"
            :value="ep.url"
          >
            {{ ep.kindText }} · {{ ep.url }}
          </option>
        </select>
        <el-button
          type="primary"
          :loading="testing"
          @click="runProbe"
        >
          开始连接测试
        </el-button>
      </div>
      <div
        v-if="probeResult"
        class="mcp-probe-result"
      >
        <div class="mcp-probe-summary">
          <span
            class="mcp-badge"
            :class="probeResult.ok ? 'badge-ok' : 'badge-danger'"
          >{{ probeResult.ok ? '连接通过' : '连接失败' }}</span>
          <span class="mcp-muted">模式：{{ probeResult.mode === 'in_process' ? '本机进程内' : 'HTTP 真实请求' }}</span>
          <span class="mcp-muted">目标：{{ probeResult.target || '—' }}</span>
        </div>
        <div class="mcp-probe-meta">
          <span>协议：{{ probeResult.protocol_version || '—' }}</span>
          <span>服务端：{{ probeResult.server_info?.name || '—' }} {{ probeResult.server_info?.version || '' }}</span>
          <span>返回工具数：{{ probeResult.tool_count ?? 0 }} / 注册表 {{ probeResult.registry_tool_count ?? 0 }}</span>
          <span>请求：{{ (probeResult.read_only_requests || []).join('、') || '—' }}</span>
        </div>
        <div
          v-for="step in probeResult.steps || []"
          :key="step.name"
          class="mcp-probe-step"
          :class="{ failed: !step.ok }"
        >
          <span class="mcp-probe-step-name">{{ step.label || step.name }}</span>
          <span
            class="mcp-badge"
            :class="step.ok ? 'badge-ok' : 'badge-danger'"
          >
            {{ step.ok ? '通过' : '失败' }}
          </span>
          <span class="mcp-muted">{{ step.duration_ms }} ms</span>
          <span class="mcp-probe-step-detail">{{ step.ok ? step.details : step.error }}</span>
        </div>
      </div>
    </section>

    <section class="mcp-panel">
      <div class="mcp-panel-head">
        <div>
          <h3>统一网络访问策略</h3>
          <p class="mcp-muted">
            {{ status.network_policy.summary || '默认仅可信局域网 / VPN / 网关访问' }}
          </p>
        </div>
        <span class="mcp-badge">{{ status.network_policy.mode_label || status.network_policy.mode }}</span>
      </div>
      <div class="mcp-policy-grid">
        <div>
          <span class="mcp-stat-label">信任网段 / VPN</span>
          <p class="mcp-policy-value">
            {{ (status.network_policy.trusted_cidrs || status.network_policy.default_trusted_cidrs || []).join('、') || '默认值' }}
          </p>
        </div>
        <div>
          <span class="mcp-stat-label">允许来源域名</span>
          <p class="mcp-policy-value">
            {{ (status.network_policy.allowed_origins || []).join('、') || '同源 / 飞牛网关' }}
          </p>
        </div>
        <div>
          <span class="mcp-stat-label">可信反向代理</span>
          <p class="mcp-policy-value">
            {{ (status.network_policy.trusted_proxies || []).join('、') || '未额外配置' }}
          </p>
        </div>
        <div>
          <span class="mcp-stat-label">回环直连</span>
          <p class="mcp-policy-value">
            {{ status.network_policy.allow_loopback ? '已允许（仅受控场景）' : '默认拒绝' }}
          </p>
        </div>
      </div>
      <p
        v-if="status.network_policy.config_file_error"
        class="mcp-inline-error"
      >
        网络策略文件解析异常：{{ status.network_policy.config_file_error }}
      </p>
    </section>

    <McpToolCatalog
      :tools="status.tools || []"
      :categories="status.categories || []"
    />

    <McpCallLogs
      :logs="logs"
      :total="logTotal"
      :page="logPage"
      :page-size="logPageSize"
      :retention="logRetention"
      :loading="logsLoading"
      :clearing="clearingLogs"
      @refresh="loadLogs"
      @clear="handleClearLogs"
      @page-change="changeLogPage"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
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
  mergeMcpEndpoints,
  preferredMcpEndpointUrl,
  buildClientSnippets
} from '@/utils/mcpConnect'
import McpToolCatalog from './mcp/McpToolCatalog.vue'
import McpCallLogs from './mcp/McpCallLogs.vue'

const emptyStatus = () => ({
  enabled: false,
  running: false,
  status: 'loading',
  personal_mode: true,
  read_only: false,
  server: {},
  protocol: { default: '', supported: [] },
  transport: {},
  auth: {},
  tool_count: 0,
  read_only_tool_count: 0,
  effective_tool_count: 0,
  tools: [],
  categories: [],
  current_url: '',
  endpoints: [],
  manual_endpoints: [],
  network_policy: {},
  warnings: []
})

const status = ref(emptyStatus())
const loading = ref(false)
const saving = ref(false)
const manualText = ref('')
const activeSnippetId = ref('codeg')
const testTarget = ref('')
const testing = ref(false)
const probeResult = ref(null)

const logs = ref([])
const logTotal = ref(0)
const logPage = ref(1)
const logPageSize = ref(10)
const logRetention = ref(500)
const logsLoading = ref(false)
const clearingLogs = ref(false)

const statusText = computed(() => {
  if (status.value.status === 'standard_mode') return '标准模式不可用'
  if (!status.value.personal_mode) return '标准模式不可用'
  return status.value.enabled ? '运行中' : '已关闭'
})

const authModeText = computed(() => {
  if (!status.value.personal_mode) return '标准登录'
  return status.value.auth?.mode === 'none' ? '免密钥（无 Token / API Key）' : (status.value.auth?.summary || '免密钥')
})

const endpoints = computed(() => mergeMcpEndpoints(status.value))
const currentEndpointUrl = computed(() => preferredMcpEndpointUrl(status.value, endpoints.value))
const snippets = computed(() => buildClientSnippets(currentEndpointUrl.value))
const activeSnippet = computed(() => snippets.value.find(item => item.id === activeSnippetId.value) || snippets.value[0])

function errorText(err, fallback) {
  return err?.response?.data?.error || fallback
}

async function loadStatus() {
  loading.value = true
  try {
    const { data } = await getMCPStatus()
    status.value = { ...emptyStatus(), ...(data || {}) }
    manualText.value = (status.value.manual_endpoints || []).join('\n')
    if (testTarget.value && !endpoints.value.some(ep => ep.url === testTarget.value)) {
      testTarget.value = ''
    }
  } catch (err) {
    message.error(errorText(err, '加载 MCP 服务状态失败'))
  } finally {
    loading.value = false
  }
}

async function saveConfig(payload) {
  saving.value = true
  try {
    const { data } = await updateMCPConfig(payload)
    if (data?.status) {
      status.value = { ...emptyStatus(), ...data.status }
      manualText.value = (status.value.manual_endpoints || []).join('\n')
    }
    message.success(data?.message || 'MCP 配置已更新')
  } catch (err) {
    message.error(errorText(err, '更新 MCP 配置失败'))
    await loadStatus()
  } finally {
    saving.value = false
  }
}

async function saveManualEndpoints() {
  const list = String(manualText.value || '')
    .split(/\r?\n/)
    .map(line => line.trim())
    .filter(Boolean)
  saving.value = true
  try {
    const { data } = await updateMCPConfig({ manual_endpoints: list })
    if (data?.status) {
      status.value = { ...emptyStatus(), ...data.status }
      manualText.value = (status.value.manual_endpoints || []).join('\n')
    }
    message.success(data?.message || '手动地址已保存')
  } catch (err) {
    message.error(errorText(err, '保存手动地址失败'))
  } finally {
    saving.value = false
  }
}

async function copyText(text, label) {
  if (!text) {
    message.warning('没有可复制的内容')
    return
  }
  const ok = await copyCodeText(String(text))
  if (ok) message.success(`已复制${label || '内容'}`)
  else message.error('复制失败，请手动选择复制')
}

async function runProbe() {
  testing.value = true
  probeResult.value = null
  try {
    const { data } = await testMCPConnection(testTarget.value)
    probeResult.value = data
    if (data?.ok) message.success('MCP 连接测试通过')
    else message.warning('连接测试未通过，请查看步骤详情')
    await loadLogs()
  } catch (err) {
    message.error(errorText(err, 'MCP 连接测试失败'))
  } finally {
    testing.value = false
  }
}

async function loadLogs() {
  logsLoading.value = true
  try {
    const { data } = await getMCPCallLogs({ page: logPage.value, page_size: logPageSize.value })
    logs.value = data?.logs || []
    logTotal.value = data?.total || 0
    logRetention.value = data?.retention_limit || 500
  } catch (err) {
    message.error(errorText(err, '加载 MCP 调用记录失败'))
  } finally {
    logsLoading.value = false
  }
}

function changeLogPage(nextPage) {
  if (nextPage < 1) return
  logPage.value = nextPage
  loadLogs()
}

async function handleClearLogs() {
  const ok = await message.confirm('确定清空全部 MCP 调用记录吗？此操作仅删除调用元数据，不影响笔记与附件。', {
    title: '清空 MCP 调用记录',
    confirmButtonText: '确定清空',
    cancelButtonText: '取消',
    type: 'warning'
  })
  if (!ok) return
  clearingLogs.value = true
  try {
    const { data } = await clearMCPCallLogs()
    message.success(data?.message || 'MCP 调用记录已清除')
    logPage.value = 1
    await loadLogs()
  } catch (err) {
    message.error(errorText(err, '清除 MCP 调用记录失败'))
  } finally {
    clearingLogs.value = false
  }
}

async function refreshAll() {
  await loadStatus()
  await loadLogs()
}

onMounted(() => {
  refreshAll()
})
</script>

<style scoped src="./mcp/mcpView.css"></style>

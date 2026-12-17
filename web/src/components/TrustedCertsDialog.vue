<template>
  <!-- v2.7.3-2 桌面端全部已信任自签 HTTPS 证书集中管理弹窗 -->
  <el-dialog
    :model-value="modelValue"
    title="受信任自签证书管理"
    width="560px"
    append-to-body
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div
      v-if="loading"
      class="tc-empty"
    >
      正在读取本机受信任证书记录…
    </div>
    <div
      v-else-if="!certs.length"
      class="tc-empty"
    >
      <p>本机暂无已信任的自签 HTTPS 证书。</p>
      <small>仅当您手动确认放行自签或异常证书的 HTTPS 服务器后，相关记录才会显示在此处（HTTP 明文直连与正规公网 CA 证书不会记录）。</small>
    </div>
    <div
      v-else
      class="tc-list"
    >
      <div
        v-for="item in certs"
        :key="item.host_port"
        class="tc-card"
      >
        <div class="tc-card-head">
          <div class="tc-host-wrap">
            <strong class="tc-host">{{ item.host_port }}</strong>
            <span
              v-if="isCurrentHost(item.host_port)"
              class="tc-badge"
            >当前连接</span>
          </div>
          <el-button
            size="small"
            type="danger"
            plain
            :loading="busyHost === item.host_port"
            @click="$emit('revoke', item.host_port)"
          >
            撤销信任
          </el-button>
        </div>
        <div class="tc-meta">
          <div v-if="item.subject">
            <span>证书主体：</span>{{ item.subject }}
          </div>
          <div v-if="item.issuer">
            <span>颁发机构：</span>{{ item.issuer }}
          </div>
          <div v-if="item.not_before || item.not_after">
            <span>有效期：</span>{{ formatTime(item.not_before) }} 至 {{ formatTime(item.not_after) }}
          </div>
          <div v-if="item.trusted_at">
            <span>信任时间：</span>{{ formatTime(item.trusted_at) }}
          </div>
          <div class="tc-fp">
            <span>SHA-256：</span><code>{{ item.fingerprint }}</code>
          </div>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="tc-footer">
        <el-button
          v-if="certs.length >= 2"
          type="danger"
          plain
          :loading="busyHost === '__all__'"
          @click="$emit('revoke-all')"
        >
          清空全部
        </el-button>
        <el-button
          type="primary"
          @click="$emit('update:modelValue', false)"
        >
          关闭
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
const props = defineProps({
  modelValue: { type: Boolean, default: false },
  certs: { type: Array, default: () => [] },
  currentServerUrl: { type: String, default: '' },
  loading: { type: Boolean, default: false },
  busyHost: { type: String, default: '' }
})

defineEmits(['update:modelValue', 'revoke', 'revoke-all'])

function normalizeHostPort (raw) {
  const s = String(raw || '').trim()
  if (!s) return ''
  try {
    const u = new URL(s)
    if (u.protocol !== 'https:') return ''
    const port = u.port || '443'
    return `${u.hostname.toLowerCase()}:${port}`
  } catch {
    return ''
  }
}

function isCurrentHost (hostPort) {
  const cur = normalizeHostPort(props.currentServerUrl)
  return !!cur && cur === String(hostPort || '').toLowerCase()
}

function formatTime (raw) {
  const s = String(raw || '').trim()
  if (!s) return '—'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
</script>

<style scoped>
.tc-empty {
  padding: 20px 8px;
  text-align: center;
  color: var(--text-secondary);
  line-height: 1.6;
}
.tc-empty p {
  margin: 0 0 6px;
  font-size: 14px;
  color: var(--text-primary);
}
.tc-empty small {
  font-size: 12px;
  color: var(--text-muted);
}
.tc-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 420px;
  overflow-y: auto;
}
.tc-card {
  padding: 12px;
  border-radius: var(--radius-md, 8px);
  border: 1px solid var(--border-color);
  background: var(--bg-secondary);
}
.tc-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.tc-host-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.tc-host {
  font-size: 13.5px;
  color: var(--text-primary);
  word-break: break-all;
}
.tc-badge {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--primary-tint);
  color: var(--primary-ink, var(--primary-color));
  flex-shrink: 0;
}
.tc-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  color: var(--text-secondary);
  line-height: 1.5;
}
.tc-meta span {
  color: var(--text-muted);
}
.tc-fp code {
  font-family: Consolas, Monaco, monospace;
  font-size: 11.5px;
  word-break: break-all;
  user-select: text;
  color: var(--text-primary);
}
.tc-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>

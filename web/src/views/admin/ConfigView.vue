<template>
  <div class="admin-container">
    <div class="admin-header">
      <h2>系统配置</h2>
    </div>

    <!-- Desktop table -->
    <el-table
      v-if="!isMobile"
      :data="configs"
      stripe
      style="width: 100%"
    >
      <el-table-column
        prop="key"
        label="配置项"
        width="250"
      />
      <el-table-column
        prop="description"
        label="说明"
      />
      <el-table-column
        label="当前值"
        width="200"
      >
        <template #default="{ row }">
          {{ formatValue(row) }}
        </template>
      </el-table-column>
      <el-table-column
        label="操作"
        width="120"
      >
        <template #default="{ row }">
          <el-button
            size="small"
            type="primary"
            @click="showEditDialog(row)"
          >
            编辑
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- Mobile card list -->
    <div
      v-else
      class="mobile-card-list"
    >
      <div
        v-for="cfg in configs"
        :key="cfg.key"
        class="mobile-card"
      >
        <div class="mobile-card-header">
          <span class="mobile-card-title">{{ cfg.description }}</span>
        </div>
        <div class="mobile-card-info">
          <span class="config-key">{{ cfg.key }}</span>
          <span class="config-value">{{ formatValue(cfg) }}</span>
        </div>
        <div class="mobile-card-actions">
          <el-button
            size="small"
            type="primary"
            @click="showEditDialog(cfg)"
          >
            编辑
          </el-button>
        </div>
      </div>
    </div>

    <el-dialog
      v-model="editDialogVisible"
      title="编辑配置"
      :width="isMobile ? '95%' : (editingConfig.key === 'listen_ipv6' ? '480px' : '400px')"
    >
      <el-form :label-width="isMobile ? 'auto' : '80px'">
        <el-form-item label="配置项">
          <el-input
            :model-value="editingConfig.key"
            disabled
          />
        </el-form-item>
        <el-form-item label="说明">
          <el-input
            v-if="editingConfig.key === 'listen_ipv6'"
            type="textarea"
            :rows="3"
            resize="none"
            :model-value="editingConfig.description"
            disabled
          />
          <el-input
            v-else
            :model-value="editingConfig.description"
            disabled
          />
        </el-form-item>
        <el-form-item label="值">
          <el-select
            v-if="editingConfig.key === 'allow_register' || editingConfig.key === 'share_enabled'"
            v-model="editValue"
          >
            <el-option
              label="允许"
              value="true"
            />
            <el-option
              label="禁止"
              value="false"
            />
          </el-select>
          <el-select
            v-else-if="editingConfig.key === 'listen_ipv6'"
            v-model="editValue"
            style="width: 100%"
            @change="ipv6RiskConfirmed = false"
          >
            <el-option
              label="关闭（仅 IPv4，推荐）"
              value="false"
            />
            <el-option
              label="开启（同时监听 IPv6）"
              value="true"
            />
          </el-select>
          <el-input-number
            v-else-if="isHistoryNumericKey(editingConfig.key)"
            :model-value="Number(editValue)"
            :min="historyInputMin(editingConfig.key)"
            :max="historyInputMax(editingConfig.key)"
            :step="1"
            style="width: 100%"
            @update:model-value="editValue = $event === null ? '' : String($event)"
          />
          <el-input
            v-else
            v-model="editValue"
          />
        </el-form-item>
      </el-form>
      <div
        v-if="editingConfig.key === 'listen_ipv6'"
        class="ipv6-risk-box"
        role="alert"
      >
        <div class="ipv6-risk-title">
          <svg
            class="ipv6-risk-icon"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
            <line
              x1="12"
              y1="9"
              x2="12"
              y2="13"
            />
            <line
              x1="12"
              y1="17"
              x2="12.01"
              y2="17"
            />
          </svg>
          <span>安全风险提示</span>
        </div>
        <ul class="ipv6-risk-list">
          <li>飞牛统一网关（浏览器 / 飞牛 App / FN Connect）及局域网 IPv4 直连均不依赖此项，保持默认关闭即可正常使用。</li>
          <li>开启后服务端口将同时监听公网 IPv6，若无防火墙拦截，服务将直接暴露于公网，存在未授权访问、明文流量窃听与暴力破解风险。</li>
          <li>如确有业务需要，建议配合防火墙限制访问来源、通过反向代理启用 HTTPS，并开启两步验证（2FA）。</li>
        </ul>
        <p
          v-if="editingConfig.value === 'true' && editValue === 'false'"
          class="ipv6-close-tip"
        >
          关闭后将立即停止 IPv6 端口监听（无需重启应用）。若当前正通过 IPv6 地址访问，请改用飞牛网关或 IPv4 地址继续访问。
        </p>
        <el-checkbox
          v-if="needsIPv6RiskConfirm"
          v-model="ipv6RiskConfirmed"
          class="ipv6-risk-confirm"
        >
          我已了解公网 IPv6 直接暴露端口的安全风险，确认开启
        </el-checkbox>
      </div>
      <template #footer>
        <el-button @click="editDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          :disabled="needsIPv6RiskConfirm && !ipv6RiskConfirmed"
          @click="handleEdit"
        >
          保存
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { getConfigs, updateConfig } from '../../api/config'
import { message } from '@/utils/message'
import { useConfigStore } from '@/stores/config'

const configs = ref([])
const editDialogVisible = ref(false)
const editingConfig = ref({})
const editValue = ref('')
const ipv6RiskConfirmed = ref(false)
const isMobile = ref(false)
const config = useConfigStore() // F-6：保存后即时刷新全局应用标题（store.siteTitle），实现「改完即时生效」

const needsIPv6RiskConfirm = computed(() => (
  editingConfig.value.key === 'listen_ipv6' &&
  editingConfig.value.value !== 'true' &&
  editValue.value === 'true'
))

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
  loadConfigs()
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})

function checkMobile() {
  isMobile.value = window.innerWidth <= 768
}

async function loadConfigs() {
  // v21.107 P2-13：补 catch（与 UsersView 同口径）——失败不再卡加载态无提示
  try {
    const { data } = await getConfigs()
    configs.value = data.configs
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '系统配置加载失败')
  }
}

function formatValue(config) {
  if (config.key === 'allow_register' || config.key === 'share_enabled') {
    return config.value === 'true' ? '允许' : '禁止'
  }
  if (config.key === 'listen_ipv6') {
    return config.value === 'true' ? '开启（已监听 IPv6）' : '关闭（仅 IPv4，推荐）'
  }
  if (config.key === 'trash_retention_days') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '永久保留' : `${n} 天`
  }
  if (config.key === 'history_max_per_note') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '0 份（已停止生成）' : `${n} 份`
  }
  if (config.key === 'history_retention_days') {
    const n = parseInt(config.value, 10)
    return Number.isFinite(n) ? `${n} 天` : config.value
  }
  if (config.key === 'history_max_total_mb') {
    const n = parseInt(config.value, 10)
    return Number.isFinite(n) ? `${n} MB` : config.value
  }
  if (config.key === 'admin_log_retention_days') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '永久保留' : `${n} 天`
  }
  return config.value
}

function isHistoryNumericKey(key) {
  return [
    'history_max_per_note',
    'history_retention_days',
    'history_max_total_mb',
    'admin_log_retention_days',
  ].includes(key)
}

function historyInputMin(key) {
  if (key === 'history_max_per_note') return 0
  if (key === 'history_retention_days') return 1
  if (key === 'admin_log_retention_days') return 0
  return 64
}

function historyInputMax(key) {
  if (key === 'history_max_per_note') return 1000
  if (key === 'history_retention_days') return 3650
  if (key === 'admin_log_retention_days') return 3650
  return 102400
}

function showEditDialog(config) {
  editingConfig.value = config
  editValue.value = config.value
  ipv6RiskConfirmed.value = false
  editDialogVisible.value = true
}

async function handleEdit() {
  if (needsIPv6RiskConfirm.value && !ipv6RiskConfirmed.value) {
    message.warning('请先勾选确认已了解公网 IPv6 监听的安全风险')
    return
  }
  try {
    await updateConfig(editingConfig.value.key, editValue.value)
    if (editingConfig.value.key === 'listen_ipv6') {
      message.success(editValue.value === 'true' ? '已开启 IPv6 监听（实时生效）' : '已关闭 IPv6 监听（实时生效）')
    } else {
      message.success('配置更新成功')
    }
    editDialogVisible.value = false
    loadConfigs()
    // F-6（Q7 即时生效）：应用标题类配置改完主动刷新公共配置，
    // 使 store.siteTitle 立即更新，页头/登录页标题无需重登即生效。
    await config.fetchPublicConfig({ force: true })
  } catch (e) {
    message.error(e.response?.data?.error || '更新失败')
  }
}
</script>

<style scoped>
.admin-container {
  padding: 24px;
  overflow-y: auto;
  height: 100%;
  -webkit-overflow-scrolling: touch;
  background: var(--bg-primary);
  border-radius: var(--radius-xl);
  border: 1px solid var(--border-color);
}

.admin-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.admin-header h2 {
  margin: 0;
}

.mobile-card-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mobile-card {
  background: var(--card-bg);
  border-radius: var(--radius-lg);
  padding: 14px 16px;
  border: 1px solid var(--border-color);
}

.mobile-card-header {
  margin-bottom: 8px;
}

.mobile-card-title {
  font-weight: 500;
  font-size: 15px;
}

.mobile-card-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 13px;
  margin-bottom: 10px;
}

.config-key {
  color: var(--text-secondary);
  font-family: monospace;
  font-size: 12px;
}

.config-value {
  color: var(--text-primary);
  font-weight: 500;
  /* 2.6.5：CORS 等长 URL 串无断点，放不下时允许任意位置折行，避免撑出横向滚动 */
  overflow-wrap: anywhere;
  word-break: break-word;
  max-width: 100%;
}

.mobile-card-actions {
  display: flex;
  gap: 8px;
}

.ipv6-risk-box {
  margin-top: 4px;
  padding: 12px 14px;
  border-radius: var(--radius-md, 8px);
  border: 1px solid rgba(230, 162, 60, 0.45);
  border-left: 3px solid #e6a23c;
  background: rgba(230, 162, 60, 0.1);
  color: var(--text-primary);
  font-size: 12.5px;
  line-height: 1.6;
}

.ipv6-risk-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  color: #b88230;
  margin-bottom: 6px;
}

.ipv6-risk-icon {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  color: #e6a23c;
}

.ipv6-risk-list {
  margin: 0;
  padding-left: 18px;
  color: var(--text-secondary);
}

.ipv6-risk-list li + li {
  margin-top: 4px;
}

.ipv6-close-tip {
  margin: 8px 0 0;
  color: var(--text-secondary);
}

.ipv6-risk-confirm {
  margin-top: 10px;
  height: auto;
  white-space: normal;
  align-items: flex-start;
}

.ipv6-risk-confirm :deep(.el-checkbox__label) {
  white-space: normal;
  line-height: 1.45;
  color: var(--text-primary);
  font-size: 12.5px;
}

@media (max-width: 768px) {
  .admin-container {
    padding: 16px;
  }

  .admin-header h2 {
    font-size: 18px;
  }
}
</style>

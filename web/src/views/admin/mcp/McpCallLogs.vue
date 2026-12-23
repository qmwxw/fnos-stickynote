<template>
  <section class="mcp-panel mcp-logs-panel">
    <div class="mcp-panel-head">
      <div>
        <h3>最近调用记录</h3>
        <p class="mcp-muted">
          仅记录时间、方法/工具名、结果与耗时，不保存笔记正文或附件敏感参数；最多保留最近 {{ retention || 500 }} 条。
        </p>
      </div>
      <div class="mcp-log-actions">
        <el-button
          size="small"
          :loading="loading"
          @click="$emit('refresh')"
        >
          刷新
        </el-button>
        <el-button
          size="small"
          type="danger"
          plain
          :disabled="!total"
          :loading="clearing"
          @click="$emit('clear')"
        >
          清空记录
        </el-button>
      </div>
    </div>

    <div
      v-if="logs.length"
      class="mcp-log-list"
    >
      <div class="mcp-log-row mcp-log-head">
        <span>时间</span>
        <span>方法 / 工具</span>
        <span>结果</span>
        <span>耗时</span>
      </div>
      <div
        v-for="item in logs"
        :key="item.id"
        class="mcp-log-row"
      >
        <span class="mcp-log-time">{{ formatTime(item.created_at) }}</span>
        <span class="mcp-log-tool">
          <span class="mcp-log-method">{{ item.method || 'unknown' }}</span>
          <code v-if="item.tool_name">{{ item.tool_name }}</code>
        </span>
        <span
          class="mcp-log-result"
          :class="'result-' + (item.result || 'unknown')"
        >{{ resultText(item.result) }}</span>
        <span class="mcp-log-duration">{{ item.duration_ms ?? 0 }} ms</span>
      </div>
    </div>
    <p
      v-else
      class="mcp-empty"
    >
      暂无 MCP 调用记录
    </p>

    <div
      v-if="total > pageSize"
      class="mcp-pager"
    >
      <el-button
        size="small"
        :disabled="page <= 1"
        @click="$emit('page-change', page - 1)"
      >
        上一页
      </el-button>
      <span class="mcp-muted">第 {{ page }} 页 · 共 {{ total }} 条</span>
      <el-button
        size="small"
        :disabled="page * pageSize >= total"
        @click="$emit('page-change', page + 1)"
      >
        下一页
      </el-button>
    </div>
  </section>
</template>

<script setup>
import { mcpLogResultText } from '@/utils/mcpConnect'

defineProps({
  logs: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 10 },
  retention: { type: Number, default: 500 },
  loading: { type: Boolean, default: false },
  clearing: { type: Boolean, default: false }
})

defineEmits(['refresh', 'clear', 'page-change'])

function resultText(result) {
  return mcpLogResultText(result)
}

function formatTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  const pad = n => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}
</script>

<style scoped>
.mcp-log-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.mcp-log-list {
  margin-top: 12px;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  overflow: hidden;
}
.mcp-log-row {
  display: grid;
  grid-template-columns: 170px minmax(180px, 1fr) 120px 90px;
  gap: 10px;
  align-items: center;
  padding: 9px 12px;
  border-top: 1px solid var(--border-light);
  font-size: 12.5px;
  color: var(--text-primary);
}
.mcp-log-row:first-child {
  border-top: none;
}
.mcp-log-head {
  background: var(--bg-secondary);
  color: var(--text-muted);
  font-weight: 600;
}
.mcp-log-time,
.mcp-log-duration {
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}
.mcp-log-tool {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.mcp-log-method {
  color: var(--text-secondary);
}
.mcp-log-tool code {
  font-family: var(--font-code);
  color: var(--primary-ink);
  overflow-wrap: anywhere;
}
.mcp-log-result {
  justify-self: start;
  padding: 2px 8px;
  border-radius: var(--radius-sm);
  background: var(--bg-tertiary);
  color: var(--text-secondary);
}
.result-success {
  background: color-mix(in srgb, var(--success-color) 14%, transparent);
  color: var(--success-color);
}
.result-tool_error,
.result-rpc_error,
.result-invalid_params,
.result-unknown_tool,
.result-readonly_denied,
.result-unknown_method {
  background: color-mix(in srgb, var(--danger-color) 12%, transparent);
  color: var(--danger-text-color);
}
.mcp-pager {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  margin-top: 12px;
}
@media (max-width: 768px) {
  .mcp-panel-head {
    align-items: stretch;
  }
  .mcp-log-head {
    display: none;
  }
  .mcp-log-row {
    grid-template-columns: 1fr auto;
    gap: 4px 10px;
    padding: 10px 12px;
  }
  .mcp-log-time {
    grid-column: 1 / -1;
  }
  .mcp-log-tool {
    grid-column: 1 / -1;
  }
  .mcp-log-result {
    grid-column: 1;
  }
  .mcp-log-duration {
    grid-column: 2;
    justify-self: end;
  }
}
</style>

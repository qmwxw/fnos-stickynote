<template>
  <section class="mcp-panel mcp-tools-panel">
    <div class="mcp-panel-head">
      <div>
        <h3>已注册工具</h3>
        <p class="mcp-muted">
          工具清单与后端注册表实时一致；当前共 {{ tools.length }} 个，只读 {{ readOnlyCount }} 个。
        </p>
      </div>
      <el-input
        v-model="keyword"
        class="mcp-tool-search"
        placeholder="搜索工具名或中文说明"
        clearable
      />
    </div>

    <div class="mcp-category-row">
      <button
        type="button"
        class="mcp-chip"
        :class="{ active: activeCategory === 'all' }"
        @click="activeCategory = 'all'"
      >
        全部 {{ tools.length }}
      </button>
      <button
        v-for="cat in categories"
        :key="cat.id"
        type="button"
        class="mcp-chip"
        :class="{ active: activeCategory === cat.id }"
        @click="activeCategory = cat.id"
      >
        {{ cat.label }} {{ cat.tool_count }}
      </button>
    </div>

    <div
      v-if="filteredTools.length"
      class="mcp-tool-list"
    >
      <details
        v-for="tool in filteredTools"
        :key="tool.name"
        class="mcp-tool-card"
        :data-tool="tool.name"
      >
        <summary class="mcp-tool-summary">
          <span class="mcp-tool-name">{{ tool.name }}</span>
          <span class="mcp-tool-title">{{ tool.title || tool.description }}</span>
          <span class="mcp-tag-group">
            <span class="mcp-badge">{{ tool.category_label || tool.category }}</span>
            <span
              v-if="tool.read_only"
              class="mcp-badge badge-ok"
            >只读</span>
            <span
              v-else
              class="mcp-badge badge-write"
            >可写</span>
            <span
              v-if="tool.destructive"
              class="mcp-badge badge-danger"
            >破坏性</span>
          </span>
        </summary>
        <div class="mcp-tool-body">
          <p class="mcp-tool-desc">
            {{ tool.description }}
          </p>
          <div
            v-if="tool.parameters.length"
            class="mcp-param-table"
          >
            <div
              v-for="param in tool.parameters"
              :key="param.name"
              class="mcp-param-row"
            >
              <div class="mcp-param-head">
                <code>{{ param.name }}</code>
                <span class="mcp-param-type">{{ paramType(param) }}</span>
                <span
                  v-if="param.required"
                  class="mcp-badge badge-write"
                >必填</span>
              </div>
              <span class="mcp-param-desc">{{ param.description || '—' }}</span>
            </div>
          </div>
          <p
            v-else
            class="mcp-muted"
          >
            无参数
          </p>
        </div>
      </details>
    </div>
    <p
      v-else
      class="mcp-empty"
    >
      没有匹配的工具
    </p>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'

const props = defineProps({
  tools: { type: Array, default: () => [] },
  categories: { type: Array, default: () => [] }
})

const keyword = ref('')
const activeCategory = ref('all')
const readOnlyCount = computed(() => props.tools.filter(t => t.read_only).length)

function paramType(param) {
  const schema = param?.schema || {}
  if (schema.type === 'array') {
    const itemType = schema.items?.type || 'any'
    return `array<${itemType}>`
  }
  return schema.type || 'any'
}

const filteredTools = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  return props.tools.filter(tool => {
    if (activeCategory.value !== 'all' && tool.category !== activeCategory.value) return false
    if (!q) return true
    const haystack = [
      tool.name,
      tool.title,
      tool.description,
      tool.category_label,
      ...(tool.parameters || []).map(p => `${p.name} ${p.description || ''}`)
    ].join(' ').toLowerCase()
    return haystack.includes(q)
  })
})
</script>

<style scoped>
.mcp-tools-panel {
  min-width: 0;
}
.mcp-tool-search {
  width: 240px;
  max-width: 100%;
}
.mcp-category-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 12px 0;
}
.mcp-chip {
  min-height: 32px;
  padding: 4px 12px;
  border: 1px solid var(--border-color);
  border-radius: 999px;
  background: var(--bg-secondary);
  color: var(--text-secondary);
  font-size: 12px;
  cursor: pointer;
}
.mcp-chip.active {
  border-color: var(--primary-color);
  background: var(--primary-tint);
  color: var(--primary-ink);
  font-weight: 600;
}
.mcp-tool-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.mcp-tool-card {
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  background: var(--bg-primary);
  overflow: hidden;
}
.mcp-tool-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-height: 44px;
  padding: 10px 12px;
  cursor: pointer;
  list-style: none;
}
.mcp-tool-summary::-webkit-details-marker {
  display: none;
}
.mcp-tool-name {
  font-family: var(--font-code);
  font-size: 13px;
  font-weight: 600;
  color: var(--primary-ink);
}
.mcp-tool-title {
  flex: 1 1 180px;
  min-width: 0;
  color: var(--text-primary);
  font-size: 13px;
}
.mcp-tag-group {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.mcp-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: var(--radius-sm);
  background: var(--bg-tertiary);
  color: var(--text-secondary);
  font-size: 11px;
  white-space: nowrap;
}
.badge-ok {
  background: color-mix(in srgb, var(--success-color) 14%, transparent);
  color: var(--success-color);
}
.badge-write {
  background: color-mix(in srgb, var(--warning-color) 16%, transparent);
  color: var(--warning-color);
}
.badge-danger {
  background: color-mix(in srgb, var(--danger-color) 14%, transparent);
  color: var(--danger-color);
}
.mcp-tool-body {
  padding: 0 12px 12px;
  border-top: 1px solid var(--border-light);
}
.mcp-tool-desc {
  margin: 10px 0;
  color: var(--text-secondary);
  font-size: 13px;
  line-height: 1.65;
}
.mcp-param-table {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.mcp-param-row {
  display: grid;
  grid-template-columns: minmax(140px, 220px) 1fr;
  gap: 10px;
  padding: 6px 8px;
  border-radius: var(--radius-md);
  background: var(--bg-secondary);
  font-size: 12px;
}
.mcp-param-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.mcp-param-head code {
  font-family: var(--font-code);
  color: var(--text-primary);
}
.mcp-param-type {
  color: var(--text-muted);
}
.mcp-param-desc {
  color: var(--text-secondary);
  line-height: 1.55;
}
@media (max-width: 768px) {
  .mcp-panel-head {
    align-items: stretch;
  }
  .mcp-tool-search {
    width: 100%;
  }
  .mcp-param-row {
    grid-template-columns: 1fr;
    gap: 2px;
  }
}
</style>

<template>
  <!-- v2.7.4 非表格富文本编辑区自绘右键菜单（复用 .sn-ctx-menu 视觉体系，支持转换为子面板） -->
  <Teleport to="body">
    <div
      v-if="visible"
      ref="menuRef"
      class="sn-ctx-menu sn-editor-ctx-menu"
      :style="menuStyle"
      role="menu"
      aria-label="编辑右键菜单"
      @mousedown.prevent
      @contextmenu.prevent
    >
      <template v-if="subPanel === 'convert'">
        <button
          type="button"
          class="sn-ctx-item sn-ec-back"
          @click="subPanel = 'main'"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><polyline points="15 18 9 12 15 6" /></svg>
          </span>
          <span>返回</span>
        </button>
        <div class="sn-ctx-divider" />
        <button
          v-for="item in CONVERT_TARGETS"
          :key="item.key"
          type="button"
          class="sn-ctx-item"
          @click="choose(`convert:${item.key}`)"
        >
          <span class="sn-ec-hint">{{ item.hint }}</span>
          <span>{{ item.label }}</span>
        </button>
      </template>

      <template v-else>
        <button
          type="button"
          class="sn-ctx-item"
          :disabled="!hasSelection"
          @click="choose('cut')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><circle
              cx="6"
              cy="6"
              r="3"
            /><circle
              cx="6"
              cy="18"
              r="3"
            /><line
              x1="20"
              y1="4"
              x2="8.12"
              y2="15.88"
            /><line
              x1="14.47"
              y1="14.48"
              x2="20"
              y2="20"
            /><line
              x1="8.12"
              y1="8.12"
              x2="12"
              y2="12"
            /></svg>
          </span>
          <span class="sn-ec-label">剪切</span>
          <span class="sn-ec-kbd">Ctrl+X</span>
        </button>
        <button
          type="button"
          class="sn-ctx-item"
          :disabled="!hasSelection"
          @click="choose('copy')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><rect
              x="9"
              y="9"
              width="13"
              height="13"
              rx="2"
            /><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" /></svg>
          </span>
          <span class="sn-ec-label">复制</span>
          <span class="sn-ec-kbd">Ctrl+C</span>
        </button>
        <button
          type="button"
          class="sn-ctx-item"
          @click="choose('paste')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2" /><rect
              x="8"
              y="2"
              width="8"
              height="4"
              rx="1"
            /></svg>
          </span>
          <span class="sn-ec-label">粘贴</span>
          <span class="sn-ec-kbd">Ctrl+V</span>
        </button>
        <button
          type="button"
          class="sn-ctx-item"
          @click="choose('pastePlain')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><polyline points="14 2 14 8 20 8" /><line
              x1="8"
              y1="13"
              x2="16"
              y2="13"
            /><line
              x1="8"
              y1="17"
              x2="13"
              y2="17"
            /></svg>
          </span>
          <span class="sn-ec-label">粘贴为纯文本</span>
          <span class="sn-ec-kbd">Shift+V</span>
        </button>
        <button
          type="button"
          class="sn-ctx-item"
          @click="choose('selectAll')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><rect
              x="3"
              y="3"
              width="18"
              height="18"
              rx="2"
            /><polyline points="9 11 12 14 16 9" /></svg>
          </span>
          <span class="sn-ec-label">全选</span>
          <span class="sn-ec-kbd">Ctrl+A</span>
        </button>

        <template v-if="hasSelection">
          <div class="sn-ctx-divider" />
          <div class="sn-ec-fmt-row">
            <button
              type="button"
              class="sn-ec-fmt-btn"
              :class="{ active: marks.bold }"
              title="粗体"
              @click="choose('bold')"
            >
              <strong>B</strong>
            </button>
            <button
              type="button"
              class="sn-ec-fmt-btn"
              :class="{ active: marks.italic }"
              title="斜体"
              @click="choose('italic')"
            >
              <em>I</em>
            </button>
            <button
              type="button"
              class="sn-ec-fmt-btn"
              :class="{ active: marks.underline }"
              title="下划线"
              @click="choose('underline')"
            >
              <span style="text-decoration: underline">U</span>
            </button>
            <button
              type="button"
              class="sn-ec-fmt-btn"
              :class="{ active: marks.highlight }"
              title="高亮"
              @click="choose('highlight')"
            >
              H
            </button>
            <button
              type="button"
              class="sn-ec-fmt-btn"
              title="清除格式"
              @click="choose('clearFormat')"
            >
              清
            </button>
          </div>
        </template>

        <div class="sn-ctx-divider" />
        <button
          type="button"
          class="sn-ctx-item"
          @click="subPanel = 'convert'"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><polyline points="17 1 21 5 17 9" /><path d="M3 11V9a4 4 0 0 1 4-4h14" /><polyline points="7 23 3 19 7 15" /><path d="M21 13v2a4 4 0 0 1-4 4H3" /></svg>
          </span>
          <span class="sn-ec-label">转换为</span>
          <span class="sn-ec-arrow">▸</span>
        </button>
        <button
          type="button"
          class="sn-ctx-item"
          @click="choose('search')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><circle
              cx="11"
              cy="11"
              r="7"
            /><line
              x1="21"
              y1="21"
              x2="16.65"
              y2="16.65"
            /></svg>
          </span>
          <span class="sn-ec-label">查找和替换</span>
          <span class="sn-ec-kbd">Ctrl+F</span>
        </button>

        <div class="sn-ctx-divider" />
        <button
          type="button"
          class="sn-ctx-item danger"
          @click="choose('deleteBlock')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            ><polyline points="3 6 5 6 21 6" /><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" /><path d="M10 11v6" /><path d="M14 11v6" /></svg>
          </span>
          <span class="sn-ec-label">删除当前块</span>
        </button>
      </template>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'

const CONVERT_TARGETS = [
  { key: 'paragraph', label: '正文', hint: 'P' },
  { key: 'h1', label: '标题 1', hint: 'H1' },
  { key: 'h2', label: '标题 2', hint: 'H2' },
  { key: 'h3', label: '标题 3', hint: 'H3' },
  { key: 'bulletList', label: '无序列表', hint: '•' },
  { key: 'orderedList', label: '有序列表', hint: '1.' },
  { key: 'taskList', label: '任务清单', hint: '☑' },
  { key: 'blockquote', label: '引用', hint: '❝' },
  { key: 'codeBlock', label: '代码块', hint: '</>' }
]

const props = defineProps({
  visible: { type: Boolean, default: false },
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  hasSelection: { type: Boolean, default: false },
  marks: {
    type: Object,
    default: () => ({ bold: false, italic: false, underline: false, highlight: false })
  }
})

const emit = defineEmits(['close', 'command'])

const menuRef = ref(null)
const subPanel = ref('main')
const pos = ref({ left: 0, top: 0 })

const menuStyle = computed(() => ({
  left: `${pos.value.left}px`,
  top: `${pos.value.top}px`
}))

function updatePosition () {
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const el = menuRef.value
  const w = el ? el.offsetWidth : 206
  const h = el ? el.offsetHeight : 280
  const left = Math.max(8, Math.min(props.x, vw - w - 8))
  const top = Math.max(8, Math.min(props.y, vh - h - 8))
  pos.value = { left, top }
}

function close () {
  emit('close')
}

function choose (cmd) {
  emit('command', cmd)
  emit('close')
}

function onGlobalDismiss (e) {
  if (e.type === 'keydown') {
    if (e.key === 'Escape') close()
    return
  }
  if (e.type === 'mousedown' && menuRef.value?.contains(e.target)) return
  if (e.type === 'contextmenu' && menuRef.value?.contains(e.target)) return
  close()
}

function bindListeners () {
  window.addEventListener('mousedown', onGlobalDismiss, true)
  window.addEventListener('contextmenu', onGlobalDismiss, true)
  window.addEventListener('keydown', onGlobalDismiss, true)
  window.addEventListener('resize', close)
  window.addEventListener('scroll', close, true)
}

function unbindListeners () {
  window.removeEventListener('mousedown', onGlobalDismiss, true)
  window.removeEventListener('contextmenu', onGlobalDismiss, true)
  window.removeEventListener('keydown', onGlobalDismiss, true)
  window.removeEventListener('resize', close)
  window.removeEventListener('scroll', close, true)
}

watch(
  () => [props.visible, props.x, props.y],
  async ([vis]) => {
    if (vis) {
      subPanel.value = 'main'
      registerActiveMenu(close)
      pos.value = { left: props.x, top: props.y }
      await nextTick()
      updatePosition()
      bindListeners()
    } else {
      unregisterActiveMenu(close)
      unbindListeners()
    }
  },
  { immediate: true }
)

watch(subPanel, async () => {
  if (!props.visible) return
  await nextTick()
  updatePosition()
})

onUnmounted(() => {
  unregisterActiveMenu(close)
  unbindListeners()
})
</script>

<style scoped>
.sn-editor-ctx-menu {
  min-width: 196px;
}

.sn-ec-label {
  flex: 1;
}

.sn-ec-kbd {
  font-size: 11px;
  color: var(--text-muted, #94a3b8);
  margin-left: 12px;
}

.sn-ec-arrow {
  font-size: 11px;
  color: var(--text-muted, #94a3b8);
}

.sn-ec-back {
  font-weight: 500;
  color: var(--text-secondary, #64748b);
}

.sn-ec-hint {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  font-size: 11px;
  font-weight: 600;
  color: var(--text-muted, #94a3b8);
}

.sn-ec-fmt-row {
  display: flex;
  align-items: center;
  gap: 3px;
  padding: 2px 4px;
}

.sn-ec-fmt-btn {
  flex: 1;
  height: 26px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--text-secondary, #475569);
  font-size: 12px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background-color 0.12s, color 0.12s;
}

.sn-ec-fmt-btn:hover {
  background: var(--bg-hover, #f3f4f6);
  color: var(--text-primary, #1f2937);
}

.sn-ec-fmt-btn.active {
  background: var(--primary-tint, rgba(37, 99, 235, 0.12));
  color: var(--primary-ink, #2563eb);
}
</style>

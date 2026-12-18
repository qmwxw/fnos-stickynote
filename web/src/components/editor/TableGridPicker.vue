<template>
  <!-- v2.7.4 可视化表格行列选择器（点击表格按钮弹出 8×10 大小选择框，默认勾选含表头） -->
  <div
    ref="wrapRef"
    class="tb-table-picker-wrap"
  >
    <button
      ref="btnRef"
      type="button"
      class="tb-btn"
      :class="{ active: active || open }"
      title="插入表格"
      aria-haspopup="true"
      :aria-expanded="open ? 'true' : 'false'"
      @mousedown.prevent
      @click="toggleOpen"
    >
      <span
        class="tb-ic"
        v-html="IC.table"
      />
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="popupRef"
        class="sn-table-grid-picker"
        :style="popupStyle"
        role="dialog"
        aria-label="选择表格尺寸"
        @mousedown.prevent
      >
        <div
          class="sn-tgp-grid"
          :style="gridStyle"
          @mouseleave="resetHover"
        >
          <template
            v-for="r in maxRows"
            :key="r"
          >
            <button
              v-for="c in maxCols"
              :key="`${r}-${c}`"
              type="button"
              class="sn-tgp-cell"
              :class="{ active: r <= hoverRow && c <= hoverCol }"
              :aria-label="`${r} 行 ${c} 列`"
              @mouseenter="setHover(r, c)"
              @focus="setHover(r, c)"
              @click="pick(r, c)"
            />
          </template>
        </div>
        <div class="sn-tgp-footer">
          <span class="sn-tgp-size">
            {{ hoverRow > 0 ? `${hoverRow} 行 × ${hoverCol} 列` : '选择表格尺寸' }}
          </span>
          <label
            class="sn-tgp-header-toggle"
            @mousedown.stop
          >
            <input
              v-model="withHeaderRow"
              type="checkbox"
            >
            <span>含表头</span>
          </label>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'
import { IC } from './icons'

const props = defineProps({
  active: { type: Boolean, default: false },
  maxRows: { type: Number, default: 8 },
  maxCols: { type: Number, default: 10 }
})

const emit = defineEmits(['select', 'open'])

const open = ref(false)
const hoverRow = ref(0)
const hoverCol = ref(0)
const withHeaderRow = ref(true)
const wrapRef = ref(null)
const btnRef = ref(null)
const popupRef = ref(null)
const pos = ref({ top: 0, left: 0 })

const popupStyle = computed(() => ({
  top: `${pos.value.top}px`,
  left: `${pos.value.left}px`
}))

const gridStyle = computed(() => ({
  gridTemplateColumns: `repeat(${props.maxCols}, var(--tgp-cell, 18px))`,
  gridTemplateRows: `repeat(${props.maxRows}, var(--tgp-cell, 18px))`
}))

function setHover (r, c) {
  hoverRow.value = r
  hoverCol.value = c
}

function resetHover () {
  hoverRow.value = 0
  hoverCol.value = 0
}

function computePos () {
  const btn = btnRef.value
  if (!btn || typeof window === 'undefined') return
  const rect = btn.getBoundingClientRect()
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const cellPx = vw <= 420 ? 15 : 18
  const estW = popupRef.value?.offsetWidth || (props.maxCols * (cellPx + 3) + 20)
  const estH = popupRef.value?.offsetHeight || (props.maxRows * (cellPx + 3) + 46)
  const left = Math.max(8, Math.min(rect.left, vw - estW - 8))
  const spaceBelow = vh - rect.bottom
  const top = spaceBelow < estH + 8 && rect.top > estH + 8
    ? Math.max(8, rect.top - estH - 6)
    : Math.min(rect.bottom + 6, vh - estH - 8)
  pos.value = { top: Math.max(8, top), left }
}

function close () {
  open.value = false
  resetHover()
}

function toggleOpen () {
  if (open.value) {
    close()
    return
  }
  emit('open')
  open.value = true
}

function pick (rows, cols) {
  emit('select', { rows, cols, withHeaderRow: withHeaderRow.value })
  close()
}

function onOutsideMousedown (e) {
  const target = e.target
  if (wrapRef.value?.contains(target) || popupRef.value?.contains(target)) return
  close()
}

function onKeydown (e) {
  if (e.key === 'Escape') close()
}

let listenersBound = false
function bindListeners () {
  if (listenersBound || typeof window === 'undefined') return
  listenersBound = true
  document.addEventListener('mousedown', onOutsideMousedown, true)
  document.addEventListener('keydown', onKeydown, true)
  window.addEventListener('resize', computePos)
  window.addEventListener('scroll', computePos, true)
}

function unbindListeners () {
  if (!listenersBound || typeof window === 'undefined') return
  listenersBound = false
  document.removeEventListener('mousedown', onOutsideMousedown, true)
  document.removeEventListener('keydown', onKeydown, true)
  window.removeEventListener('resize', computePos)
  window.removeEventListener('scroll', computePos, true)
}

watch(open, async (vis) => {
  if (vis) {
    registerActiveMenu(close)
    computePos()
    await nextTick()
    computePos()
    bindListeners()
  } else {
    unregisterActiveMenu(close)
    unbindListeners()
  }
})

onBeforeUnmount(() => {
  unregisterActiveMenu(close)
  unbindListeners()
})

defineExpose({ close })
</script>

<style scoped>
.tb-table-picker-wrap {
  display: inline-flex;
  align-items: center;
}

.tb-btn {
  height: 30px;
  min-width: 30px;
  padding: 0 4px;
  border: none;
  background: transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  color: var(--text-secondary);
  font-size: 13px;
  transition: background-color 0.15s, color 0.15s;
  flex-shrink: 0;
}

.tb-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.tb-btn.active {
  background: var(--primary-tint);
  color: var(--primary-ink);
}

.tb-ic {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 17px;
  height: 17px;
  flex-shrink: 0;
}

.tb-ic :deep(svg) {
  width: 17px;
  height: 17px;
}

:global(.sn-table-grid-picker) {
  position: fixed;
  z-index: 3200;
  padding: 10px;
  background: var(--bg-primary, #fff);
  border: 1px solid var(--border-color, #e5e7eb);
  border-radius: 10px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.14);
  user-select: none;
}

:global(html[data-theme="dark"] .sn-table-grid-picker) {
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
}

:global(.sn-tgp-grid) {
  display: grid;
  gap: 3px;
}

:global(.sn-tgp-cell) {
  width: var(--tgp-cell, 18px);
  height: var(--tgp-cell, 18px);
  padding: 0;
  border: 1px solid var(--border-color, #d1d5db);
  border-radius: 3px;
  background: var(--bg-secondary, #f8fafc);
  cursor: pointer;
  transition: background-color 0.08s, border-color 0.08s;
}

:global(.sn-tgp-cell:hover) {
  border-color: var(--primary-color, #2563eb);
}

:global(.sn-tgp-cell.active) {
  background: color-mix(in srgb, var(--primary-color, #2563eb) 22%, transparent);
  border-color: var(--primary-color, #2563eb);
}

:global(.sn-tgp-footer) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 8px;
  padding-top: 7px;
  border-top: 1px solid var(--border-light, #e5e7eb);
  font-size: 12px;
  color: var(--text-secondary, #64748b);
}

:global(.sn-tgp-size) {
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  color: var(--text-primary, #1f2937);
}

:global(.sn-tgp-header-toggle) {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  font-size: 12px;
  color: var(--text-secondary, #64748b);
}

:global(.sn-tgp-header-toggle input) {
  margin: 0;
  accent-color: var(--primary-color, #2563eb);
  cursor: pointer;
}

@media (max-width: 420px) {
  :global(.sn-table-grid-picker) {
    --tgp-cell: 15px;
    padding: 8px;
  }
}
</style>

<template>
  <!-- v2.7.5-2 阅读态 / 编辑内预览态只读查找悬浮条（视觉对齐编辑态 SearchReplaceBar） -->
  <div
    v-if="visible"
    class="sn-search-bar sn-view-search-bar"
    role="search"
    aria-label="页内查找"
    @keydown.esc.stop.prevent="closeBar"
  >
    <div class="sn-sb-row">
      <div
        class="sn-sb-input-wrap"
        :class="{ invalid: invalidRegex }"
      >
        <input
          ref="findInputRef"
          v-model="query"
          type="text"
          class="sn-sb-input"
          placeholder="查找..."
          aria-label="查找内容"
          @keydown.enter.exact.prevent="goNext"
          @keydown.shift.enter.prevent="goPrev"
        >
        <div class="sn-sb-flags">
          <button
            type="button"
            class="sn-sb-flag"
            :class="{ active: caseSensitive }"
            title="区分大小写"
            aria-label="区分大小写"
            @click="caseSensitive = !caseSensitive"
          >
            Aa
          </button>
          <button
            type="button"
            class="sn-sb-flag"
            :class="{ active: wholeWord }"
            title="全字匹配"
            aria-label="全字匹配"
            @click="wholeWord = !wholeWord"
          >
            W
          </button>
          <button
            type="button"
            class="sn-sb-flag"
            :class="{ active: useRegex }"
            title="使用正则表达式"
            aria-label="使用正则表达式"
            @click="useRegex = !useRegex"
          >
            .*
          </button>
        </div>
      </div>

      <span
        class="sn-sb-count"
        :class="{ invalid: invalidRegex }"
      >
        {{ countLabel }}
      </span>

      <button
        type="button"
        class="sn-sb-icon-btn"
        title="上一项 (Shift+Enter)"
        aria-label="上一项"
        :disabled="matchCount === 0"
        @click="goPrev"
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
        ><polyline points="18 15 12 9 6 15" /></svg>
      </button>
      <button
        type="button"
        class="sn-sb-icon-btn"
        title="下一项 (Enter)"
        aria-label="下一项"
        :disabled="matchCount === 0"
        @click="goNext"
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
        ><polyline points="6 9 12 15 18 9" /></svg>
      </button>
      <button
        type="button"
        class="sn-sb-icon-btn"
        title="关闭 (Esc)"
        aria-label="关闭查找"
        @click="closeBar"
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
        ><line
          x1="18"
          y1="6"
          x2="6"
          y2="18"
        /><line
          x1="6"
          y1="6"
          x2="18"
          y2="18"
        /></svg>
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { clearDomHighlights, highlightDomMatches, activateDomMatch } from '@/utils/domSearch'

const props = defineProps({
  visible: { type: Boolean, default: false },
  targetEl: { type: Object, default: null },
  contentKey: { type: String, default: '' }
})

const emit = defineEmits(['close'])

const query = ref('')
const caseSensitive = ref(false)
const wholeWord = ref(false)
const useRegex = ref(false)
const findInputRef = ref(null)

let marks = []
let lastContainer = null
const matchCount = ref(0)
const activeIndex = ref(0)
const invalidRegex = ref(false)
const truncated = ref(false)

const countLabel = computed(() => {
  if (!query.value) return ''
  if (invalidRegex.value) return '正则无效'
  if (matchCount.value === 0) return '0 / 0'
  const totalText = truncated.value ? `${matchCount.value}+` : String(matchCount.value)
  return `${activeIndex.value + 1} / ${totalText}`
})

function cleanup () {
  if (lastContainer) {
    clearDomHighlights(lastContainer)
    lastContainer = null
  }
  if (props.targetEl) {
    clearDomHighlights(props.targetEl)
  }
  marks = []
  matchCount.value = 0
  activeIndex.value = 0
  invalidRegex.value = false
  truncated.value = false
}

function runSearch (scroll = true) {
  if (!props.visible || !props.targetEl) {
    cleanup()
    return
  }
  if (lastContainer && lastContainer !== props.targetEl) {
    clearDomHighlights(lastContainer)
  }
  lastContainer = props.targetEl
  const res = highlightDomMatches(props.targetEl, {
    query: query.value,
    caseSensitive: caseSensitive.value,
    wholeWord: wholeWord.value,
    useRegex: useRegex.value
  })
  marks = res.marks
  matchCount.value = marks.length
  invalidRegex.value = res.invalidRegex
  truncated.value = res.truncated
  if (marks.length > 0) {
    activeIndex.value = activateDomMatch(marks, 0, scroll)
  } else {
    activeIndex.value = 0
  }
}

function goNext () {
  if (!marks.length) return
  activeIndex.value = activateDomMatch(marks, activeIndex.value + 1, true)
}

function goPrev () {
  if (!marks.length) return
  activeIndex.value = activateDomMatch(marks, activeIndex.value - 1, true)
}

function closeBar () {
  cleanup()
  emit('close')
}

function focusInput () {
  nextTick(() => {
    findInputRef.value?.focus()
    findInputRef.value?.select()
  })
}

watch([query, caseSensitive, wholeWord, useRegex], () => {
  if (props.visible) runSearch(true)
})

watch(() => props.visible, (vis) => {
  if (vis) {
    try {
      const sel = (window.getSelection?.()?.toString() || '').trim()
      if (sel && sel.length <= 80 && !sel.includes('\n')) {
        query.value = sel
      }
    } catch { /* ignore */ }
    nextTick(() => {
      runSearch(true)
      findInputRef.value?.focus()
      findInputRef.value?.select()
    })
  } else {
    cleanup()
  }
})

watch(() => [props.targetEl, props.contentKey], () => {
  if (props.visible) {
    nextTick(() => runSearch(false))
  }
})

onBeforeUnmount(cleanup)

defineExpose({ focusInput })
</script>

<style scoped>
.sn-view-search-bar {
  position: fixed;
  top: 72px;
  right: 24px;
  z-index: 2500;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 10px;
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 10px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.14);
}

:global(html[data-theme="dark"]) .sn-view-search-bar {
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
}

.sn-sb-row {
  display: flex;
  align-items: center;
  gap: 5px;
}

.sn-sb-input-wrap {
  display: flex;
  align-items: center;
  height: 28px;
  padding: 0 4px 0 8px;
  background: var(--bg-secondary, #f6f8fd);
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 6px;
  transition: border-color 0.15s ease;
}

.sn-sb-input-wrap:focus-within {
  border-color: var(--primary-color, #2563eb);
}

.sn-sb-input-wrap.invalid {
  border-color: var(--danger-text-color, #dc2626);
}

.sn-sb-input {
  width: 176px;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text-primary, #0f172a);
  font-size: 13px;
  line-height: 1.4;
}

.sn-sb-input::placeholder {
  color: var(--text-muted, #5b6b82);
}

.sn-sb-flags {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: 4px;
}

.sn-sb-flag {
  min-width: 22px;
  height: 20px;
  padding: 0 4px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--text-secondary, #475569);
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
}

.sn-sb-flag:hover {
  background: var(--bg-hover, #ebf0f9);
}

.sn-sb-flag.active {
  background: var(--primary-tint, #e3ecff);
  color: var(--primary-ink, #1d4ed8);
}

.sn-sb-count {
  min-width: 44px;
  padding: 0 4px;
  font-size: 12px;
  color: var(--text-secondary, #475569);
  text-align: center;
  white-space: nowrap;
}

.sn-sb-count.invalid {
  color: var(--danger-text-color, #dc2626);
}

.sn-sb-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--text-secondary, #475569);
  cursor: pointer;
}

.sn-sb-icon-btn:hover:not(:disabled) {
  background: var(--bg-hover, #ebf0f9);
  color: var(--text-primary, #0f172a);
}

.sn-sb-icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

:global(mark.sn-view-search-match) {
  background: rgba(250, 204, 21, 0.42);
  color: inherit;
  border-radius: 2px;
  padding: 0;
}

:global(mark.sn-view-search-match-active) {
  background: rgba(249, 115, 22, 0.72);
  color: #ffffff;
  border-radius: 2px;
}

:global(html[data-theme="dark"] mark.sn-view-search-match) {
  background: rgba(250, 204, 21, 0.32);
}

:global(html[data-theme="dark"] mark.sn-view-search-match-active) {
  background: rgba(249, 115, 22, 0.85);
  color: #ffffff;
}
</style>

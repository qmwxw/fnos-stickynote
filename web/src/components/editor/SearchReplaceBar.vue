<template>
  <!-- v2.7.4 编辑区右上角查找与替换悬浮条 -->
  <div
    v-if="visible"
    class="sn-search-bar"
    role="search"
    aria-label="查找和替换"
    @keydown.esc.stop.prevent="closeBar"
  >
    <div class="sn-sb-row">
      <button
        type="button"
        class="sn-sb-icon-btn sn-sb-toggle-replace"
        :class="{ expanded: replaceExpanded }"
        :title="replaceExpanded ? '收起替换' : '展开替换'"
        :aria-expanded="replaceExpanded ? 'true' : 'false'"
        @click="replaceExpanded = !replaceExpanded"
      >
        <svg
          viewBox="0 0 24 24"
          width="13"
          height="13"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        ><polyline points="9 6 15 12 9 18" /></svg>
      </button>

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
        aria-label="关闭查找替换"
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

    <div
      v-if="replaceExpanded"
      class="sn-sb-row sn-sb-replace-row"
    >
      <input
        ref="replaceInputRef"
        v-model="replacement"
        type="text"
        class="sn-sb-input sn-sb-replace-input"
        placeholder="替换为..."
        aria-label="替换为"
        @keydown.enter.exact.prevent="doReplace"
      >
      <button
        type="button"
        class="sn-sb-action-btn"
        :disabled="matchCount === 0"
        @click="doReplace"
      >
        替换
      </button>
      <button
        type="button"
        class="sn-sb-action-btn"
        :disabled="matchCount === 0"
        @click="doReplaceAll"
      >
        全部替换
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { message } from '@/utils/message'
import {
  getSearchState,
  setSearchParams,
  clearSearchState,
  navigateSearchMatch,
  replaceCurrentMatch,
  replaceAllMatches
} from './searchReplace'

const props = defineProps({
  editor: { type: Object, required: true },
  visible: { type: Boolean, default: false },
  showReplace: { type: Boolean, default: false },
  scrollHost: { type: Object, default: null },
  tick: { type: Number, default: 0 }
})

const emit = defineEmits(['close'])

const query = ref('')
const replacement = ref('')
const caseSensitive = ref(false)
const wholeWord = ref(false)
const useRegex = ref(false)
const replaceExpanded = ref(false)
const findInputRef = ref(null)
const replaceInputRef = ref(null)

const searchState = computed(() => {
  void props.tick
  return getSearchState(props.editor)
})

const matchCount = computed(() => searchState.value.matches.length)
const activeIndex = computed(() => searchState.value.activeIndex)
const invalidRegex = computed(() => Boolean(searchState.value.invalidRegex))

const countLabel = computed(() => {
  if (!query.value) return ''
  if (invalidRegex.value) return '正则无效'
  if (matchCount.value === 0) return '0 / 0'
  const totalText = searchState.value.truncated ? `${matchCount.value}+` : String(matchCount.value)
  return `${activeIndex.value + 1} / ${totalText}`
})

function syncSearch (scroll = true) {
  if (!props.visible || !props.editor) return
  setSearchParams(
    props.editor,
    {
      query: query.value,
      caseSensitive: caseSensitive.value,
      wholeWord: wholeWord.value,
      useRegex: useRegex.value,
      activeIndex: 0,
      scroll
    },
    props.scrollHost
  )
}

function prefillFromSelection () {
  const ed = props.editor
  if (!ed || !ed.state) return
  const { from, to, empty } = ed.state.selection
  if (empty) return
  const selected = ed.state.doc.textBetween(from, to, '\n')
  if (selected && selected.length <= 100 && !selected.includes('\n')) {
    query.value = selected
  }
}

watch(() => props.visible, async (vis) => {
  if (vis) {
    replaceExpanded.value = Boolean(props.showReplace)
    prefillFromSelection()
    syncSearch(true)
    await nextTick()
    findInputRef.value?.focus()
    findInputRef.value?.select()
  } else {
    clearSearchState(props.editor)
  }
})

watch(() => props.showReplace, async (val) => {
  if (props.visible && val) {
    replaceExpanded.value = true
    await nextTick()
    replaceInputRef.value?.focus()
  }
})

watch([query, caseSensitive, wholeWord, useRegex], () => {
  if (props.visible) syncSearch(true)
})

function goNext () {
  if (!props.editor) return
  navigateSearchMatch(props.editor, 1, props.scrollHost)
}

function goPrev () {
  if (!props.editor) return
  navigateSearchMatch(props.editor, -1, props.scrollHost)
}

function doReplace () {
  if (!props.editor) return
  replaceCurrentMatch(props.editor, replacement.value, props.scrollHost)
}

function doReplaceAll () {
  if (!props.editor) return
  const n = replaceAllMatches(props.editor, replacement.value)
  if (n > 0) message.success(`已替换 ${n} 处`)
}

function closeBar () {
  clearSearchState(props.editor)
  emit('close')
  props.editor?.commands?.focus()
}

function focusFind (prefill = true) {
  if (prefill) prefillFromSelection()
  syncSearch(true)
  nextTick(() => {
    findInputRef.value?.focus()
    findInputRef.value?.select()
  })
}

onBeforeUnmount(() => {
  clearSearchState(props.editor)
})

defineExpose({ focusFind })
</script>

<style scoped>
.sn-search-bar {
  position: absolute;
  top: 54px;
  right: 14px;
  z-index: 40;
  width: min(392px, calc(100% - 24px));
  padding: 8px;
  background: var(--bg-primary, #fff);
  border: 1px solid var(--border-color, #e5e7eb);
  border-radius: 10px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.14);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

html[data-theme="dark"] .sn-search-bar {
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
}

.sn-sb-row {
  display: flex;
  align-items: center;
  gap: 4px;
}

.sn-sb-replace-row {
  padding-left: 26px;
}

.sn-sb-input-wrap {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  border: 1px solid var(--border-color, #d1d5db);
  border-radius: 6px;
  background: var(--bg-secondary, #f8fafc);
  padding-right: 3px;
}

.sn-sb-input-wrap:focus-within {
  border-color: var(--primary-color, #2563eb);
}

.sn-sb-input-wrap.invalid {
  border-color: var(--danger-text-color, #dc2626);
}

.sn-sb-input {
  flex: 1;
  min-width: 0;
  height: 28px;
  padding: 0 8px;
  border: none;
  background: transparent;
  color: var(--text-primary, #1f2937);
  font-size: 13px;
  outline: none;
}

.sn-sb-replace-input {
  border: 1px solid var(--border-color, #d1d5db);
  border-radius: 6px;
  background: var(--bg-secondary, #f8fafc);
}

.sn-sb-replace-input:focus {
  border-color: var(--primary-color, #2563eb);
}

.sn-sb-flags {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.sn-sb-flag {
  height: 22px;
  min-width: 22px;
  padding: 0 4px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--text-secondary, #64748b);
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
}

.sn-sb-flag:hover {
  background: var(--bg-hover, #e5e7eb);
  color: var(--text-primary, #1f2937);
}

.sn-sb-flag.active {
  background: var(--primary-tint, rgba(37, 99, 235, 0.12));
  color: var(--primary-ink, #2563eb);
}

.sn-sb-count {
  min-width: 44px;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--text-secondary, #64748b);
  white-space: nowrap;
}

.sn-sb-count.invalid {
  color: var(--danger-text-color, #dc2626);
}

.sn-sb-icon-btn {
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--text-secondary, #64748b);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
}

.sn-sb-icon-btn:hover:not(:disabled) {
  background: var(--bg-hover, #f3f4f6);
  color: var(--text-primary, #1f2937);
}

.sn-sb-icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.sn-sb-toggle-replace svg {
  transition: transform 0.14s;
}

.sn-sb-toggle-replace.expanded svg {
  transform: rotate(90deg);
}

.sn-sb-action-btn {
  height: 28px;
  padding: 0 9px;
  border: 1px solid var(--border-color, #d1d5db);
  border-radius: 6px;
  background: var(--bg-secondary, #f8fafc);
  color: var(--text-primary, #1f2937);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  flex-shrink: 0;
}

.sn-sb-action-btn:hover:not(:disabled) {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-ink, #2563eb);
}

.sn-sb-action-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>

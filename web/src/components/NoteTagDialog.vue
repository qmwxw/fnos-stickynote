<template>
  <!-- v2.7.2 Joplin 风格独立标签编辑模态弹窗：支持输入新标签、逗号/回车添加、已有标签快速选择与移除 -->
  <el-dialog
    :model-value="modelValue"
    title="标签"
    width="420px"
    class="note-tag-dialog"
    :close-on-click-modal="false"
    append-to-body
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="ntd-body">
      <div class="ntd-input-row">
        <el-input
          ref="inputRef"
          v-model="draftInput"
          placeholder="输入标签名称，按回车或逗号添加"
          maxlength="50"
          clearable
          @keydown.enter.prevent="addFromInput"
          @input="onDraftInput"
        />
        <el-button
          type="primary"
          plain
          :disabled="!draftInput.trim()"
          @click="addFromInput"
        >
          添加
        </el-button>
      </div>

      <div class="ntd-section">
        <div class="ntd-section-title">
          当前标签
        </div>
        <div
          v-if="localTags.length"
          class="ntd-chips"
        >
          <span
            v-for="tag in localTags"
            :key="tag"
            class="ntd-chip"
          >
            <span class="ntd-chip-text">{{ tag }}</span>
            <button
              type="button"
              class="ntd-chip-remove"
              :aria-label="`移除标签 ${tag}`"
              @click="removeTag(tag)"
            >×</button>
          </span>
        </div>
        <div
          v-else
          class="ntd-empty"
        >
          暂无标签
        </div>
      </div>

      <div
        v-if="suggestedTags.length"
        class="ntd-section"
      >
        <div class="ntd-section-title">
          已有标签（点击添加）
        </div>
        <div class="ntd-suggestions">
          <button
            v-for="tag in suggestedTags"
            :key="tag"
            type="button"
            class="ntd-suggest-btn"
            @click="addSingleTag(tag)"
          >
            + {{ tag }}
          </button>
        </div>
      </div>
    </div>

    <template #footer>
      <el-button @click="$emit('update:modelValue', false)">
        取消
      </el-button>
      <el-button
        type="primary"
        :loading="loading"
        @click="submit"
      >
        确定
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { ref, computed, watch, nextTick } from 'vue'
import { message } from '@/utils/message'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  tags: { type: Array, default: () => [] },
  allTags: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue', 'confirm'])

const inputRef = ref(null)
const draftInput = ref('')
const localTags = ref([])

watch(
  () => props.modelValue,
  (visible) => {
    if (visible) {
      localTags.value = Array.from(new Set((props.tags || []).map(t => String(t || '').trim()).filter(Boolean)))
      draftInput.value = ''
      nextTick(() => {
        inputRef.value?.focus?.()
      })
    }
  },
  { immediate: true }
)

const suggestedTags = computed(() => {
  const existing = new Set(localTags.value)
  const kw = draftInput.value.trim().toLowerCase()
  return (props.allTags || []).filter(t => {
    const clean = String(t || '').trim()
    if (!clean || existing.has(clean)) return false
    if (!kw) return true
    return clean.toLowerCase().includes(kw)
  })
})

function addSingleTag(raw) {
  const clean = String(raw || '').trim()
  if (!clean) return false
  if (/[,，]/.test(clean)) {
    message.warning('标签名称不能包含逗号')
    return false
  }
  if (clean.length > 50) {
    message.warning('标签名称不能超过 50 个字')
    return false
  }
  if (!localTags.value.includes(clean)) {
    localTags.value = [...localTags.value, clean]
  }
  return true
}

function consumeTokens(raw) {
  const parts = String(raw || '').split(/[,，]/).map(s => s.trim()).filter(Boolean)
  for (const part of parts) {
    addSingleTag(part)
  }
}

function onDraftInput(val) {
  if (/[,，]/.test(val || '')) {
    consumeTokens(val)
    draftInput.value = ''
  }
}

function addFromInput() {
  if (!draftInput.value.trim()) return
  consumeTokens(draftInput.value)
  draftInput.value = ''
}

function removeTag(tag) {
  localTags.value = localTags.value.filter(t => t !== tag)
}

function submit() {
  if (draftInput.value.trim()) {
    consumeTokens(draftInput.value)
    draftInput.value = ''
  }
  emit('confirm', [...localTags.value])
}
</script>

<style scoped>
:global(.note-tag-dialog .ntd-body) {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

:global(.note-tag-dialog .ntd-input-row) {
  display: flex;
  align-items: center;
  gap: 8px;
}

:global(.note-tag-dialog .ntd-section) {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

:global(.note-tag-dialog .ntd-section-title) {
  font-size: 12px;
  font-weight: 500;
  color: var(--text-muted, #64748b);
}

:global(.note-tag-dialog .ntd-chips) {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

:global(.note-tag-dialog .ntd-chip) {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px 3px 10px;
  border-radius: 999px;
  background: var(--primary-tint, rgba(37, 99, 235, 0.1));
  color: var(--primary-ink, var(--primary-color, #2563eb));
  font-size: 12.5px;
  line-height: 1.4;
}

:global(.note-tag-dialog .ntd-chip-remove) {
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  padding: 0 2px;
  font-size: 14px;
  line-height: 1;
  opacity: 0.72;
}

:global(.note-tag-dialog .ntd-chip-remove:hover) {
  opacity: 1;
}

:global(.note-tag-dialog .ntd-empty) {
  font-size: 12.5px;
  color: var(--text-muted, #94a3b8);
}

:global(.note-tag-dialog .ntd-suggestions) {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-height: 140px;
  overflow-y: auto;
}

:global(.note-tag-dialog .ntd-suggest-btn) {
  border: 1px solid var(--border-light, #e2e8f0);
  background: var(--bg-secondary, #f8fafc);
  color: var(--text-secondary, #475569);
  border-radius: 999px;
  padding: 3px 10px;
  font-size: 12px;
  cursor: pointer;
  transition: border-color 0.15s, color 0.15s, background-color 0.15s;
}

:global(.note-tag-dialog .ntd-suggest-btn:hover) {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
  background: var(--primary-light, rgba(37, 99, 235, 0.06));
}
</style>

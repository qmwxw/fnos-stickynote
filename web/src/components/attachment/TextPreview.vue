<template>
  <div class="sn-pv-viewer sn-text-viewer">
    <div class="sn-pv-toolbar">
      <template v-if="isMarkdown">
        <button
          type="button"
          class="sn-pv-btn"
          :class="{ active: !sourceMode }"
          @click="sourceMode = false"
        >
          渲染视图
        </button>
        <button
          type="button"
          class="sn-pv-btn"
          :class="{ active: sourceMode }"
          @click="sourceMode = true"
        >
          源码视图
        </button>
      </template>
      <span class="sn-pv-spacer" />
      <button
        type="button"
        class="sn-pv-btn"
        :disabled="!text || loading"
        @click="copyAll"
      >
        复制全部
      </button>
    </div>
    <div
      v-if="loading"
      class="sn-pv-state"
    >
      正在加载文本内容…
    </div>
    <div
      v-else-if="error"
      class="sn-pv-state sn-pv-error"
    >
      {{ error }}
    </div>
    <template v-else>
      <div
        v-if="clipped"
        class="sn-pv-notice"
      >
        文件较大，仅预览前 {{ MAX_LINES }} 行（共 {{ totalLines }} 行），完整内容请下载查看。
      </div>
      <div
        v-if="isMarkdown && !sourceMode"
        class="sn-markdown-body"
        v-html="markdownHtml"
      />
      <pre
        v-else
        class="sn-code-body"
      ><code v-html="highlighted" /></pre>
    </template>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted } from 'vue'
import { fetchAttachmentText } from './attachmentFetch'
import { formatStructuredText, highlightCode, renderMarkdownSafe, splitLinesWithNumbers } from './attachmentText'
import { copyText } from '@/utils/attachmentMeta'
import { message } from '@/utils/message'

const MAX_LINES = 3000
const props = defineProps({
  meta: { type: Object, required: true }
})

const text = ref('')
const loading = ref(true)
const error = ref('')
const sourceMode = ref(false)
let seq = 0

const isMarkdown = computed(() => props.meta.category === 'markdown' || props.meta.ext === '.md')
const formatted = computed(() => formatStructuredText(text.value, props.meta.ext))
const lineInfo = computed(() => splitLinesWithNumbers(formatted.value, MAX_LINES))
const clipped = computed(() => lineInfo.value.clipped)
const totalLines = computed(() => lineInfo.value.totalLines)
const highlighted = computed(() => highlightCode(lineInfo.value.text, props.meta.ext))
const markdownHtml = computed(() => renderMarkdownSafe(formatted.value))

async function load() {
  const current = ++seq
  loading.value = true
  error.value = ''
  text.value = ''
  sourceMode.value = false
  if (props.meta.size !== null && props.meta.size > 5 * 1024 * 1024) {
    error.value = '文本文件超过 5 MB，请下载后查看'
    loading.value = false
    return
  }
  try {
    const content = await fetchAttachmentText(props.meta.href, { maxBytes: 2 * 1024 * 1024 })
    if (current !== seq) return
    text.value = content
  } catch (err) {
    if (current !== seq) return
    error.value = err?.message || '文本加载失败'
  } finally {
    if (current === seq) loading.value = false
  }
}

async function copyAll() {
  try {
    await copyText(text.value)
    message.success('已复制文件内容')
  } catch {
    message.error('复制失败，请手动选择文本')
  }
}

watch(() => props.meta.href, load)
onMounted(load)
</script>

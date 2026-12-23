<template>
  <div class="sn-pv-viewer sn-office-viewer">
    <div
      v-if="loading"
      class="sn-pv-state"
    >
      正在解析文档…
    </div>
    <div
      v-else-if="error"
      class="sn-pv-state sn-pv-detail"
    >
      <div class="sn-detail-title">
        该文件暂不支持在线预览
      </div>
      <div class="sn-detail-error">
        {{ error }}
      </div>
      <div class="sn-detail-note">
        {{ supportNote }}
      </div>
      <div class="sn-detail-hint">
        请使用右上角“下载”按钮保存后在本地应用中打开；未自动下载任何文件。
      </div>
    </div>
    <template v-else-if="result">
      <div class="sn-office-note">
        {{ result.note }}<span v-if="result.truncated"> 内容较多，已按安全上限截断显示。</span>
      </div>
      <div
        v-if="result.kind === 'docx'"
        class="sn-docx-pages"
      >
        <template
          v-for="(block, i) in result.blocks"
          :key="i"
        >
          <h3
            v-if="block.type === 'heading'"
            class="sn-docx-h"
          >
            {{ block.text }}
          </h3>
          <p
            v-else-if="block.type === 'paragraph'"
            class="sn-docx-p"
          >
            {{ block.text }}
          </p>
          <div
            v-else-if="block.type === 'images'"
            class="sn-docx-images"
          >
            <img
              v-for="(src, j) in block.images"
              :key="j"
              :src="src"
              alt="文档图片"
              loading="lazy"
            >
          </div>
          <div
            v-else-if="block.type === 'table'"
            class="sn-docx-table-wrap"
          >
            <table class="sn-docx-table">
              <tbody>
                <tr
                  v-for="(row, ri) in block.rows"
                  :key="ri"
                >
                  <td
                    v-for="(cell, ci) in row"
                    :key="ci"
                  >
                    {{ cell }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </div>
      <div
        v-else-if="result.kind === 'xlsx'"
        class="sn-xlsx-view"
      >
        <div
          class="sn-sheet-tabs"
          role="tablist"
        >
          <button
            v-for="(sheet, i) in result.sheets"
            :key="i"
            type="button"
            role="tab"
            class="sn-sheet-tab"
            :class="{ active: i === activeSheet }"
            :aria-selected="i === activeSheet"
            @click="activeSheet = i"
          >
            {{ sheet.name }}
          </button>
        </div>
        <div class="sn-sheet-scroll">
          <table
            v-if="currentSheet"
            class="sn-xlsx-table"
          >
            <tbody>
              <tr
                v-for="(row, ri) in currentSheet.rows"
                :key="ri"
              >
                <th>{{ ri + 1 }}</th>
                <td
                  v-for="(cell, ci) in row"
                  :key="ci"
                >
                  {{ cell }}
                </td>
              </tr>
            </tbody>
          </table>
          <div
            v-if="currentSheet && !currentSheet.rows.length"
            class="sn-pv-state"
          >
            该工作表为空或超出预览范围
          </div>
        </div>
      </div>
      <div
        v-else-if="result.kind === 'pptx'"
        class="sn-pptx-view"
      >
        <div class="sn-slide-stage">
          <button
            type="button"
            class="sn-pv-btn"
            :disabled="activeSlide <= 0"
            @click="activeSlide--"
          >
            上一页
          </button>
          <span class="sn-pv-pager">{{ activeSlide + 1 }} / {{ result.slides.length }}</span>
          <button
            type="button"
            class="sn-pv-btn"
            :disabled="activeSlide >= result.slides.length - 1"
            @click="activeSlide++"
          >
            下一页
          </button>
        </div>
        <div
          v-if="currentSlide"
          class="sn-slide-card"
        >
          <h3
            v-if="currentSlide.lines.length"
            class="sn-slide-title"
          >
            {{ currentSlide.lines[0] }}
          </h3>
          <ul
            v-if="currentSlide.lines.length > 1"
            class="sn-slide-lines"
          >
            <li
              v-for="(line, li) in currentSlide.lines.slice(1)"
              :key="li"
            >
              {{ line }}
            </li>
          </ul>
          <div
            v-if="currentSlide.images.length"
            class="sn-slide-images"
          >
            <img
              v-for="(src, ii) in currentSlide.images"
              :key="ii"
              :src="src"
              alt="幻灯片图片"
              loading="lazy"
            >
          </div>
        </div>
      </div>
      <div
        v-else-if="result.kind === 'zip'"
        class="sn-zip-view"
      >
        <table class="sn-zip-table">
          <thead>
            <tr><th>名称</th><th>类型</th><th>原始大小</th><th>压缩后</th></tr>
          </thead>
          <tbody>
            <tr
              v-for="(entry, i) in result.entries"
              :key="i"
            >
              <td class="sn-zip-name">
                {{ entry.name }}
              </td>
              <td>{{ entry.isDir ? '目录' : '文件' }}</td>
              <td>{{ entry.isDir ? '-' : formatFileSize(entry.uncompressedSize) }}</td>
              <td>{{ entry.isDir ? '-' : formatFileSize(entry.compressedSize) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { fetchAttachmentBuffer } from './attachmentFetch'
import { parseOfficeFile, revokeObjectUrls, OFFICE_SUPPORT_NOTE } from './officeParser'
import { formatFileSize } from '@/utils/attachmentMeta'

const props = defineProps({
  meta: { type: Object, required: true }
})
const loading = ref(true)
const error = ref('')
const result = ref(null)
const activeSheet = ref(0)
const activeSlide = ref(0)
let seq = 0

const SUPPORT_NOTE_KEYS = { word: 'docx', excel: 'xlsx', ppt: 'pptx', archive: 'zip' }
const supportNote = computed(() => {
  const ext = String(props.meta.ext || '').toLowerCase()
  if (['.doc', '.xls', '.ppt'].includes(ext)) return OFFICE_SUPPORT_NOTE.legacy
  if (props.meta.category === 'archive' && ext !== '.zip') return OFFICE_SUPPORT_NOTE.unsupported
  const key = SUPPORT_NOTE_KEYS[props.meta.category] || 'legacy'
  return OFFICE_SUPPORT_NOTE[key] || OFFICE_SUPPORT_NOTE.legacy
})
const currentSheet = computed(() => result.value?.sheets?.[activeSheet.value] || null)
const currentSlide = computed(() => result.value?.slides?.[activeSlide.value] || null)

function cleanup() {
  if (result.value) revokeObjectUrls(result.value)
}

async function load() {
  const current = ++seq
  cleanup()
  result.value = null
  loading.value = true
  error.value = ''
  activeSheet.value = 0
  activeSlide.value = 0
  const ext = String(props.meta.ext || '').toLowerCase()
  if (['.doc', '.xls', '.ppt'].includes(ext)) {
    loading.value = false
    error.value = OFFICE_SUPPORT_NOTE.legacy
    return
  }
  if (props.meta.size !== null && props.meta.size > 25 * 1024 * 1024) {
    loading.value = false
    error.value = '文件超过 25 MB 在线解析上限，请下载查看'
    return
  }
  try {
    const buffer = await fetchAttachmentBuffer(props.meta.href, { maxBytes: 25 * 1024 * 1024 })
    if (current !== seq) return
    const parsed = await parseOfficeFile(buffer, ext)
    if (current !== seq) {
      revokeObjectUrls(parsed)
      return
    }
    result.value = parsed
  } catch (err) {
    if (current !== seq) return
    error.value = err?.message || '文档解析失败'
  } finally {
    if (current === seq) loading.value = false
  }
}

watch(() => props.meta.href, load)
onMounted(load)
onBeforeUnmount(() => {
  seq++
  cleanup()
})
</script>

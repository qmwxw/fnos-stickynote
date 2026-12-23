<template>
  <div class="sn-pv-viewer sn-pdf-viewer">
    <div class="sn-pv-toolbar">
      <button
        type="button"
        class="sn-pv-btn"
        :disabled="page <= 1 || loading"
        title="上一页"
        @click="page--"
      >
        上一页
      </button>
      <span class="sn-pv-pager">{{ page }} / {{ totalPages || '…' }}</span>
      <button
        type="button"
        class="sn-pv-btn"
        :disabled="page >= totalPages || loading"
        title="下一页"
        @click="page++"
      >
        下一页
      </button>
      <span class="sn-pv-divider" />
      <button
        type="button"
        class="sn-pv-btn sn-pv-icon"
        title="缩小"
        @click="setZoom(zoom - 0.25)"
      >
        <span v-html="IC.zoomOut" />
      </button>
      <span class="sn-pv-zoom">{{ Math.round(zoom * 100) }}%</span>
      <button
        type="button"
        class="sn-pv-btn sn-pv-icon"
        title="放大"
        @click="setZoom(zoom + 0.25)"
      >
        <span v-html="IC.zoomIn" />
      </button>
      <button
        type="button"
        class="sn-pv-btn"
        title="适合窗口"
        @click="zoom = 1"
      >
        适合窗口
      </button>
    </div>
    <div class="sn-pdf-stage">
      <div
        v-if="loading"
        class="sn-pv-state"
      >
        正在加载 PDF…
      </div>
      <div
        v-else-if="error"
        class="sn-pv-state sn-pv-error"
      >
        {{ error }}
      </div>
      <canvas
        v-show="!loading && !error"
        ref="canvasRef"
        class="sn-pdf-canvas"
      />
    </div>
  </div>
</template>

<script setup>
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { IC } from '@/components/editor/icons'
import { fetchAttachmentBuffer } from './attachmentFetch'

const props = defineProps({
  meta: { type: Object, required: true }
})

const canvasRef = ref(null)
const loading = ref(true)
const error = ref('')
const page = ref(1)
const totalPages = ref(0)
const zoom = ref(1)
let pdfDoc = null
let renderTask = null
let loadSeq = 0

function setZoom(next) {
  zoom.value = Math.max(0.5, Math.min(3, Math.round(next * 100) / 100))
}

async function renderPage() {
  if (!pdfDoc || !canvasRef.value) return
  try {
    if (renderTask) {
      try { renderTask.cancel() } catch { /* ignore */ }
    }
    const pdfPage = await pdfDoc.getPage(page.value)
    const base = pdfPage.getViewport({ scale: 1 })
    const available = Math.max(320, (canvasRef.value.parentElement?.clientWidth || 760) - 32)
    const fit = Math.min(1.6, available / base.width)
    const viewport = pdfPage.getViewport({ scale: fit * zoom.value })
    const canvas = canvasRef.value
    const ratio = Math.min(2, window.devicePixelRatio || 1)
    canvas.width = Math.floor(viewport.width * ratio)
    canvas.height = Math.floor(viewport.height * ratio)
    canvas.style.width = `${Math.floor(viewport.width)}px`
    canvas.style.height = `${Math.floor(viewport.height)}px`
    const ctx = canvas.getContext('2d')
    const task = pdfPage.render({
      canvasContext: ctx,
      viewport,
      transform: ratio !== 1 ? [ratio, 0, 0, ratio, 0, 0] : undefined
    })
    renderTask = task
    await task.promise
    renderTask = null
  } catch (err) {
    if (err?.name !== 'RenderingCancelledException') {
      error.value = 'PDF 页面渲染失败'
    }
  }
}

async function load() {
  const seq = ++loadSeq
  loading.value = true
  error.value = ''
  try {
    const [pdfjsLib, workerModule, buffer] = await Promise.all([
      import('pdfjs-dist/legacy/build/pdf.mjs'),
      import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'),
      fetchAttachmentBuffer(props.meta.href, { maxBytes: 30 * 1024 * 1024 })
    ])
    if (seq !== loadSeq) return
    const lib = pdfjsLib.default || pdfjsLib
    lib.GlobalWorkerOptions.workerSrc = workerModule.default
    const doc = await lib.getDocument({ data: new Uint8Array(buffer) }).promise
    if (seq !== loadSeq) {
      try { await doc.destroy() } catch { /* ignore */ }
      return
    }
    pdfDoc = doc
    totalPages.value = doc.numPages
    page.value = 1
    loading.value = false
    await nextTick()
    await renderPage()
  } catch (err) {
    if (seq !== loadSeq) return
    loading.value = false
    error.value = err?.message || 'PDF 加载失败'
  }
}

watch(page, () => { renderPage() })
watch(zoom, () => { renderPage() })

onMounted(load)
onBeforeUnmount(() => {
  loadSeq++
  if (renderTask) {
    try { renderTask.cancel() } catch { /* ignore */ }
  }
  if (pdfDoc) {
    try { pdfDoc.destroy() } catch { /* ignore */ }
  }
})
</script>

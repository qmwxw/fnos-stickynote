<template>
  <Teleport to="body">
    <div
      v-if="store.visible && store.meta"
      class="sn-pv-overlay"
      role="presentation"
      @click.self="close"
      @keydown.esc="close"
    >
      <section
        ref="dialogRef"
        class="sn-preview-dialog"
        :class="{ 'is-fullscreen': fullscreen }"
        role="dialog"
        aria-modal="true"
        :aria-label="`附件预览：${store.meta.name}`"
        tabindex="-1"
      >
        <header class="sn-pv-header">
          <span
            class="sn-pv-header-icon"
            :style="{ color: store.meta.color }"
            v-html="headerIcon"
          />
          <div class="sn-pv-title-wrap">
            <div
              class="sn-pv-title"
              :title="store.meta.name"
            >
              {{ store.meta.name }}
            </div>
            <div class="sn-pv-subtitle">
              <span>{{ store.meta.typeLabel }}</span>
              <span v-if="store.meta.sizeText"> · {{ store.meta.sizeText }}</span>
            </div>
          </div>
          <div class="sn-pv-header-actions">
            <button
              type="button"
              class="sn-pv-head-btn sn-pv-fullscreen"
              :title="fullscreen ? '退出全屏' : '全屏预览'"
              :aria-label="fullscreen ? '退出全屏' : '全屏预览'"
              @click="toggleFullscreen"
            >
              <span v-html="IC.fullscreen" />
            </button>
            <button
              type="button"
              class="sn-pv-head-btn sn-pv-download-btn"
              title="下载附件"
              aria-label="下载附件"
              @click="download"
            >
              <span v-html="IC.download" />
              <span class="sn-pv-btn-text">下载</span>
            </button>
            <button
              type="button"
              class="sn-pv-head-btn sn-pv-close-btn"
              title="关闭预览"
              aria-label="关闭预览"
              @click="close"
            >
              <span v-html="IC.close" />
            </button>
          </div>
        </header>
        <div class="sn-pv-content">
          <AsyncBody
            :key="store.seq"
            :meta="store.meta"
          />
        </div>
      </section>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, defineAsyncComponent, watch, onMounted, onBeforeUnmount } from 'vue'
import { IC } from '@/components/editor/icons'
import { openDownload } from '@/utils/attachmentMeta'
import { useAttachmentPreviewStore, closeAttachmentPreview } from './previewStore'

const AsyncBody = defineAsyncComponent(() => import('./AttachmentPreviewBody.vue'))
const store = useAttachmentPreviewStore()
const dialogRef = ref(null)
const fullscreen = ref(false)
const headerIcon = computed(() => IC[store.meta?.icon] || IC.fileUnknown)

function close() {
  if (fullscreen.value) toggleFullscreen(false)
  closeAttachmentPreview()
}

function download() {
  if (store.meta) openDownload(store.meta)
}

async function toggleFullscreen(force) {
  const el = dialogRef.value
  const want = typeof force === 'boolean' ? force : !fullscreen.value
  try {
    if (want) {
      if (el?.requestFullscreen) await el.requestFullscreen()
      else fullscreen.value = true
    } else {
      if (document.fullscreenElement && document.exitFullscreen) await document.exitFullscreen()
      fullscreen.value = false
    }
  } catch {
    fullscreen.value = want
  }
}

function onFullscreenChange() {
  fullscreen.value = Boolean(document.fullscreenElement && dialogRef.value && document.fullscreenElement === dialogRef.value)
}
function onKeydown(e) {
  if (e.key === 'Escape' && store.visible) close()
}

watch(() => store.visible, (visible) => {
  if (typeof document !== 'undefined') {
    document.body.style.overflow = visible ? 'hidden' : ''
  }
})

onMounted(() => {
  document.addEventListener('fullscreenchange', onFullscreenChange)
  document.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  document.removeEventListener('keydown', onKeydown)
  if (typeof document !== 'undefined') document.body.style.overflow = ''
  if (document.fullscreenElement) document.exitFullscreen?.().catch?.(() => {})
})
</script>

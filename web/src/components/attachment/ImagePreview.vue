<template>
  <div class="sn-pv-viewer sn-image-viewer">
    <div class="sn-pv-toolbar">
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
        title="适应窗口"
        @click="zoom = 1"
      >
        适应窗口
      </button>
    </div>
    <div
      class="sn-image-stage"
      :class="{ 'is-fit': zoom === 1 }"
    >
      <div
        v-if="loading"
        class="sn-pv-state"
      >
        正在加载图片…
      </div>
      <div
        v-else-if="error"
        class="sn-pv-state sn-pv-error"
      >
        {{ error }}
      </div>
      <img
        v-show="!loading && !error"
        :src="previewSrc"
        :alt="meta.name"
        class="sn-image-preview-el"
        :style="zoom !== 1 ? { transform: `scale(${zoom})` } : {}"
        @load="loading = false"
        @error="onError"
      >
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted } from 'vue'
import { IC } from '@/components/editor/icons'
import { previewHrefFor } from '@/utils/attachmentMeta'

const props = defineProps({
  meta: { type: Object, required: true }
})
const zoom = ref(1)
const previewSrc = computed(() => previewHrefFor(props.meta.href))
const loading = ref(true)
const error = ref('')

function setZoom(next) {
  zoom.value = Math.max(0.25, Math.min(4, Math.round(next * 100) / 100))
}
function onError() {
  loading.value = false
  error.value = '图片加载失败'
}
watch(() => props.meta.href, () => {
  zoom.value = 1
  loading.value = true
  error.value = ''
})
onMounted(() => { loading.value = true })
</script>

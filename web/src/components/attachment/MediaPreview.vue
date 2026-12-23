<template>
  <div
    class="sn-pv-viewer sn-media-viewer"
    :class="'is-' + mediaKind"
  >
    <div
      v-if="error"
      class="sn-pv-state sn-pv-error"
    >
      {{ error }}
    </div>
    <div
      v-else
      class="sn-media-stage"
    >
      <audio
        v-if="mediaKind === 'audio'"
        ref="mediaRef"
        class="sn-audio-el"
        controls
        preload="metadata"
        :src="src"
        @loadedmetadata="ready = true"
        @error="onError"
      />
      <video
        v-else
        ref="mediaRef"
        class="sn-video-el"
        controls
        playsinline
        preload="metadata"
        :src="src"
        @loadedmetadata="ready = true"
        @error="onError"
      />
    </div>
    <div class="sn-media-status">
      <span>{{ ready ? '可在线播放（支持拖动进度）' : '正在读取媒体信息…' }}</span>
      <span v-if="durationText">时长 {{ durationText }}</span>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { previewHrefFor } from '@/utils/attachmentMeta'

const props = defineProps({
  meta: { type: Object, required: true }
})
const mediaRef = ref(null)
const ready = ref(false)
const error = ref('')
const duration = ref(0)

const mediaKind = computed(() => (props.meta.category === 'audio' ? 'audio' : 'video'))
const src = computed(() => previewHrefFor(props.meta.href))
const durationText = computed(() => {
  const d = duration.value
  if (!Number.isFinite(d) || d <= 0) return ''
  const m = Math.floor(d / 60)
  const s = Math.floor(d % 60)
  return `${m}:${String(s).padStart(2, '0')}`
})

function onError() {
  error.value = '媒体文件加载或解码失败，可尝试下载后使用本地播放器'
}
watch(() => props.meta.href, () => {
  ready.value = false
  error.value = ''
  duration.value = 0
})
watch(mediaRef, (el) => {
  if (!el) return
  const onMeta = () => { ready.value = true; duration.value = el.duration || 0 }
  el.addEventListener('loadedmetadata', onMeta)
  el.addEventListener('durationchange', onMeta)
})
</script>

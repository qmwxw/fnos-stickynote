<template>
  <div class="sn-pv-body">
    <ImagePreview
      v-if="meta.category === 'image'"
      :meta="meta"
    />
    <PdfPreview
      v-else-if="meta.category === 'pdf'"
      :meta="meta"
    />
    <TextPreview
      v-else-if="isTextLike"
      :meta="meta"
    />
    <MediaPreview
      v-else-if="meta.category === 'audio' || meta.category === 'video'"
      :meta="meta"
    />
    <OfficePreview
      v-else-if="isOfficeLike"
      :meta="meta"
    />
    <div
      v-else
      class="sn-pv-detail"
    >
      <div
        class="sn-pv-detail-icon"
        :style="{ color: meta.color }"
        v-html="iconSvg"
      />
      <h3>{{ meta.name }}</h3>
      <dl class="sn-pv-detail-list">
        <div>
          <dt>文件类型</dt><dd>
            {{ meta.typeLabel }}<template v-if="meta.ext">
              （{{ meta.ext }}）
            </template>
          </dd>
        </div>
        <div><dt>文件大小</dt><dd>{{ meta.sizeText || '未知' }}</dd></div>
        <div v-if="meta.mime">
          <dt>MIME 类型</dt><dd>{{ meta.mime }}</dd>
        </div>
        <div v-if="meta.filename">
          <dt>附件标识</dt><dd>{{ meta.filename }}</dd>
        </div>
      </dl>
      <p class="sn-pv-detail-hint">
        该文件类型暂不支持在线预览，可点击右上角“下载”按钮保存后在本地应用中打开。
      </p>
    </div>
  </div>
</template>

<script setup>
import { computed, defineAsyncComponent } from 'vue'
import { IC } from '@/components/editor/icons'
import ImagePreview from './ImagePreview.vue'
import TextPreview from './TextPreview.vue'
import MediaPreview from './MediaPreview.vue'

const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'))
const OfficePreview = defineAsyncComponent(() => import('./OfficePreview.vue'))

const props = defineProps({
  meta: { type: Object, required: true }
})

const isTextLike = computed(() => ['text', 'markdown', 'data', 'source'].includes(props.meta.category))
const isOfficeLike = computed(() => {
  if (['word', 'excel', 'ppt', 'archive'].includes(props.meta.category)) return true
  return ['.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx', '.zip'].includes(String(props.meta.ext || '').toLowerCase())
})
const iconSvg = computed(() => IC[props.meta.icon] || IC.fileUnknown)
</script>

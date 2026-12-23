import { reactive } from 'vue'
import { buildAttachmentMeta, parseCardElement } from '@/utils/attachmentMeta'

const state = reactive({
  visible: false,
  meta: null,
  seq: 0
})

export function useAttachmentPreviewStore() {
  return state
}

export function openAttachmentPreview(input) {
  if (!input) return
  const meta = input.nodeType ? parseCardElement(input) : buildAttachmentMeta(input)
  state.meta = meta
  state.seq += 1
  state.visible = true
}

export function closeAttachmentPreview() {
  state.visible = false
}

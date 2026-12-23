<template>
  <NodeViewWrapper
    as="span"
    class="sn-attachment-node-wrap"
    :data-attachment-node="meta.filename"
    :data-attachment-href="meta.href"
    :data-attachment-filename="meta.filename"
    :data-attachment-name="meta.name"
    :data-attachment-size="meta.size ?? ''"
    :data-attachment-mime="meta.mime"
    contenteditable="false"
  >
    <span
      class="sn-attachment-card sn-attachment-node"
      :class="{ 'is-menu-open': menuOpen }"
      :data-attachment-href="meta.href"
      :data-attachment-filename="meta.filename"
      :data-attachment-name="meta.name"
      :data-attachment-size="meta.size ?? ''"
      :data-attachment-mime="meta.mime"
      role="button"
      tabindex="0"
      :title="`${meta.typeLabel}${meta.sizeText ? ' · ' + meta.sizeText : ''}`"
      @click="onCardClick"
      @keydown.enter.prevent="openPreview"
      @keydown.space.prevent="openPreview"
    >
      <span
        class="sn-att-icon"
        :style="{ color: meta.color }"
        aria-hidden="true"
        v-html="iconSvg"
      />
      <span class="sn-att-main">
        <span class="sn-att-name">{{ meta.name }}</span>
        <span class="sn-att-meta">
          <span class="sn-att-type">{{ meta.typeLabel }}</span>
          <span
            v-if="meta.sizeText"
            class="sn-att-size"
          >{{ meta.sizeText }}</span>
        </span>
      </span>
      <span class="sn-att-actions">
        <button
          type="button"
          class="sn-att-action sn-att-download"
          title="下载附件"
          aria-label="下载附件"
          @click.stop="download"
        >
          <span v-html="IC.download" />
        </button>
        <button
          type="button"
          class="sn-att-action sn-att-more"
          title="更多操作"
          aria-label="更多操作"
          @click.stop="menuOpen = !menuOpen"
        >
          <span v-html="IC.more" />
        </button>
      </span>
      <span
        v-if="menuOpen"
        class="sn-att-menu sn-att-menu-floating"
        role="menu"
        @click.stop
      >
        <button
          type="button"
          role="menuitem"
          @click="runAction('preview')"
        >
          打开预览
        </button>
        <button
          type="button"
          role="menuitem"
          @click="runAction('copy-name')"
        >
          复制文件名
        </button>
        <button
          type="button"
          role="menuitem"
          @click="runAction('copy-link')"
        >
          复制附件链接
        </button>
        <button
          type="button"
          role="menuitem"
          @click="runAction('details')"
        >
          文件详情
        </button>
        <button
          type="button"
          role="menuitem"
          class="sn-att-menu-danger"
          @click="runAction('remove-ref')"
        >
          移除附件引用
        </button>
        <button
          type="button"
          role="menuitem"
          class="sn-att-menu-danger"
          @click="runAction('delete-file')"
        >
          永久删除附件
        </button>
      </span>
    </span>
  </NodeViewWrapper>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { NodeViewWrapper } from '@tiptap/vue-3'
import { IC } from './icons'
import {
  buildAttachmentMeta,
  openDownload,
  copyText,
  downloadHrefFor
} from '@/utils/attachmentMeta'
import { openAttachmentPreview } from '@/components/attachment/previewStore'
import { deleteAttachment } from '@/api/attachment'
import { message } from '@/utils/message'

const props = defineProps({
  node: { type: Object, required: true },
  editor: { type: Object, required: true },
  getPos: { type: Function, required: true }
})

const menuOpen = ref(false)

const meta = computed(() => buildAttachmentMeta({
  href: props.node.attrs.href,
  filename: props.node.attrs.filename,
  name: props.node.attrs.name,
  size: props.node.attrs.size,
  mime: props.node.attrs.mime
}))
const iconSvg = computed(() => IC[meta.value.icon] || IC.fileUnknown)

function openPreview() {
  menuOpen.value = false
  openAttachmentPreview({ ...meta.value })
}

function download() {
  menuOpen.value = false
  openDownload(meta.value)
}

function removeReference() {
  const pos = props.getPos()
  if (typeof pos !== 'number') return
  props.editor.chain().focus().command(({ tr }) => {
    const current = tr.doc.nodeAt(pos)
    if (!current) return false
    tr.delete(pos, pos + current.nodeSize)
    return true
  }).run()
}

async function copyWithFeedback(text, okMsg) {
  try {
    await copyText(text)
    message.success(okMsg)
  } catch {
    message.error('复制失败，请手动复制')
  }
}

async function deleteFile() {
  const filename = meta.value.filename
  if (!filename) return
  const ok = await message.confirm(
    `确认永久删除“${meta.value.name}”？\n系统会检查该附件是否仍被其他笔记、回收站或历史版本引用；若仍被引用将拒绝删除。删除后不可恢复。`,
    { danger: true, confirmButtonText: '永久删除' }
  )
  if (!ok) return
  try {
    await deleteAttachment(filename)
    message.success('附件已永久删除')
    removeReference()
  } catch (err) {
    const code = err?.response?.data?.code
    message.error(code === 'ATTACHMENT_IN_USE'
      ? '附件仍被笔记、回收站或历史版本引用，已先移除引用并保存笔记后再删除'
      : (err?.response?.data?.error || '删除附件失败'))
  }
}

async function runAction(action) {
  if (action !== 'menu') menuOpen.value = false
  if (action === 'preview' || action === 'details') return openPreview()
  if (action === 'copy-name') return copyWithFeedback(meta.value.name, '已复制文件名')
  if (action === 'copy-link') return copyWithFeedback(downloadHrefFor(meta.value.href), '已复制附件链接')
  if (action === 'remove-ref') {
    removeReference()
    message.info('已移除附件引用（不会删除服务器上的附件文件）')
    return
  }
  if (action === 'delete-file') return deleteFile()
}

function onCardClick(event) {
  if (event.target?.closest?.('button')) return
  openPreview()
}

function onDocPointerDown(event) {
  if (!menuOpen.value) return
  if (!event.target?.closest?.('.sn-attachment-node')) menuOpen.value = false
}

onMounted(() => document.addEventListener('pointerdown', onDocPointerDown, true))
onBeforeUnmount(() => document.removeEventListener('pointerdown', onDocPointerDown, true))

</script>

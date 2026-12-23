<template>
  <FolderPasswordDialog />
  <router-view />
  <AttachmentPreviewHost />
</template>

<script setup>
import { onMounted, onBeforeUnmount } from 'vue'
import { useConfigStore } from '@/stores/config'
import FolderPasswordDialog from '@/components/FolderPasswordDialog.vue'
import AttachmentPreviewHost from '@/components/attachment/AttachmentPreviewHost.vue'
import { closeStaticAttachmentMenus } from '@/components/attachment/attachmentActions'

const config = useConfigStore()
function onDocPointerDown(e) {
  if (!e.target?.closest?.('.sn-attachment-static')) closeStaticAttachmentMenus()
}
onMounted(() => {
  config.fetchPublicConfig()
  document.addEventListener('pointerdown', onDocPointerDown, true)
})
onBeforeUnmount(() => document.removeEventListener('pointerdown', onDocPointerDown, true))
</script>

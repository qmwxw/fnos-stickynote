<template>
  <FolderPasswordDialog />
  <router-view />
</template>

<script setup>
import { onMounted } from 'vue'
import { useConfigStore } from '@/stores/config'
import FolderPasswordDialog from '@/components/FolderPasswordDialog.vue'

const config = useConfigStore()
onMounted(() => {
  config.fetchPublicConfig()
})
</script>

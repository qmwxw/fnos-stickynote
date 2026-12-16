<template>
  <!-- v2.7.2 左侧标签栏右键悬浮菜单：重命名 / 删除（复用 .sn-ctx-menu 统一风格） -->
  <Teleport to="body">
    <div
      v-if="visible && tag"
      ref="menuRef"
      class="sn-ctx-menu"
      :style="menuStyle"
      role="menu"
      @contextmenu.prevent
    >
      <button
        type="button"
        class="sn-ctx-item"
        @click="choose('rename')"
      >
        <span class="sn-item-icon"><el-icon><EditPen /></el-icon></span>
        <span>重命名</span>
      </button>
      <div class="sn-ctx-divider" />
      <button
        type="button"
        class="sn-ctx-item danger"
        @click="choose('delete')"
      >
        <span class="sn-item-icon"><el-icon><Delete /></el-icon></span>
        <span>删除</span>
      </button>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import { EditPen, Delete } from '@element-plus/icons-vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'

const props = defineProps({
  visible: { type: Boolean, default: false },
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  tag: { type: String, default: '' }
})

const emit = defineEmits(['close', 'command'])
const menuRef = ref(null)
const pos = ref({ left: 0, top: 0 })

const menuStyle = computed(() => ({
  left: pos.value.left + 'px',
  top: pos.value.top + 'px'
}))

function closeSelf() {
  emit('close')
}

async function updatePosition() {
  pos.value = { left: props.x, top: props.y }
  await nextTick()
  const el = menuRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  let left = props.x
  let top = props.y
  if (left + rect.width > vw - 8) left = Math.max(8, vw - rect.width - 8)
  if (left < 8) left = 8
  if (top + rect.height > vh - 8) top = Math.max(8, vh - rect.height - 8)
  pos.value = { left, top }
}

function choose(cmd) {
  const target = props.tag
  emit('close')
  if (target) emit('command', cmd, target)
}

function onGlobalDismiss(e) {
  if (!props.visible) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (e.type === 'mousedown' && menuRef.value?.contains(e.target)) return
  if (e.type === 'contextmenu' && menuRef.value?.contains(e.target)) return
  emit('close')
}

function attach() {
  window.addEventListener('mousedown', onGlobalDismiss, true)
  window.addEventListener('contextmenu', onGlobalDismiss, true)
  window.addEventListener('keydown', onGlobalDismiss, true)
  window.addEventListener('resize', onGlobalDismiss)
  window.addEventListener('scroll', onGlobalDismiss, true)
}

function detach() {
  window.removeEventListener('mousedown', onGlobalDismiss, true)
  window.removeEventListener('contextmenu', onGlobalDismiss, true)
  window.removeEventListener('keydown', onGlobalDismiss, true)
  window.removeEventListener('resize', onGlobalDismiss)
  window.removeEventListener('scroll', onGlobalDismiss, true)
}

watch(() => [props.visible, props.x, props.y], ([vis]) => {
  if (vis) {
    registerActiveMenu(closeSelf)
    attach()
    updatePosition()
  } else {
    unregisterActiveMenu(closeSelf)
    detach()
  }
}, { immediate: true })

onUnmounted(() => {
  unregisterActiveMenu(closeSelf)
  detach()
})
</script>

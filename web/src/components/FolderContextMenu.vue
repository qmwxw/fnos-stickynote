<template>
  <Teleport to="body">
    <div
      v-if="visible && folder"
      ref="menuRef"
      class="sn-ctx-menu"
      :style="menuStyle"
      role="menu"
      @contextmenu.prevent
    >
      <button
        v-if="(folder.depth || 1) < 3"
        class="sn-ctx-item"
        type="button"
        @click="choose('create-sub')"
      >
        <span class="sn-item-icon"><el-icon><FolderAdd /></el-icon></span>
        <span>新建子文件夹</span>
      </button>
      <button
        class="sn-ctx-item"
        type="button"
        @click="choose('rename')"
      >
        <span class="sn-item-icon"><el-icon><EditPen /></el-icon></span>
        <span>重命名</span>
      </button>
      <button
        v-if="!folder.is_encrypted"
        class="sn-ctx-item"
        type="button"
        @click="choose('encrypt')"
      >
        <span class="sn-item-icon"><el-icon><Lock /></el-icon></span>
        <span>加密</span>
      </button>
      <button
        v-else
        class="sn-ctx-item"
        type="button"
        @click="choose('decrypt')"
      >
        <span class="sn-item-icon"><el-icon><Unlock /></el-icon></span>
        <span>解密</span>
      </button>
      <button
        class="sn-ctx-item danger"
        type="button"
        @click="choose('delete')"
      >
        <span class="sn-item-icon"><el-icon><Delete /></el-icon></span>
        <span>删除</span>
      </button>
      <div class="sn-ctx-divider" />
      <button
        class="sn-ctx-item"
        type="button"
        :disabled="folder.siblingIndex === 0"
        @click="choose('up')"
      >
        <span class="sn-item-icon"><el-icon><Top /></el-icon></span>
        <span>向上移动</span>
      </button>
      <button
        class="sn-ctx-item"
        type="button"
        :disabled="folder.siblingIndex === folder.siblingCount - 1"
        @click="choose('down')"
      >
        <span class="sn-item-icon"><el-icon><Bottom /></el-icon></span>
        <span>向下移动</span>
      </button>
      <button
        class="sn-ctx-item"
        type="button"
        :disabled="folder.siblingIndex === 0"
        @click="choose('top')"
      >
        <span class="sn-item-icon"><el-icon><Upload /></el-icon></span>
        <span>移动至顶部</span>
      </button>
      <button
        class="sn-ctx-item"
        type="button"
        :disabled="folder.siblingIndex === folder.siblingCount - 1"
        @click="choose('bottom')"
      >
        <span class="sn-item-icon"><el-icon><Download /></el-icon></span>
        <span>移动至底部</span>
      </button>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import {
  FolderAdd, EditPen, Lock, Unlock, Delete, Top, Bottom, Upload, Download
} from '@element-plus/icons-vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'

const props = defineProps({
  visible: { type: Boolean, default: false },
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  align: { type: String, default: 'left' }, // 'left' | 'right'
  triggerEl: { type: Object, default: null },
  folder: { type: Object, default: null }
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
  let left = props.align === 'right' ? props.x - rect.width : props.x
  let top = props.y
  if (left + rect.width > vw - 8) left = Math.max(8, vw - rect.width - 8)
  if (left < 8) left = 8
  if (top + rect.height > vh - 8) {
    if (props.triggerEl?.getBoundingClientRect) {
      const tr = props.triggerEl.getBoundingClientRect()
      top = Math.max(8, tr.top - rect.height - 4)
    } else {
      top = Math.max(8, vh - rect.height - 8)
    }
  }
  pos.value = { left, top }
}

function choose(cmd) {
  const f = props.folder
  emit('close')
  if (f) emit('command', cmd, f)
}

function onGlobalDismiss(e) {
  if (!props.visible) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (e.type === 'mousedown') {
    if (menuRef.value?.contains(e.target)) return
    // 左键点同一触发按钮时交由按钮 click 处理收起，避免关闭后立即重开闪烁；右键直接关闭
    if (e.button === 0 && props.triggerEl?.contains?.(e.target)) return
  }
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

watch(() => [props.visible, props.x, props.y, props.align], ([vis]) => {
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

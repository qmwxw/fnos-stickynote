<template>
  <!-- v2.7.3-2 移动端新建标签弹窗 + 管理标签弹窗（设计与「管理文件夹」完全一致） -->
  <el-dialog
    :model-value="createVisible"
    title="新建标签"
    :width="isMobile ? '85%' : '400px'"
    append-to-body
    @update:model-value="$emit('update:createVisible', $event)"
  >
    <el-input
      v-model="newTagName"
      placeholder="请输入标签名称"
      maxlength="50"
      show-word-limit
      clearable
      @keyup.enter="submitNewTag"
    />
    <template #footer>
      <el-button @click="$emit('update:createVisible', false)">
        取消
      </el-button>
      <el-button
        type="primary"
        :loading="creating"
        @click="submitNewTag"
      >
        确定
      </el-button>
    </template>
  </el-dialog>

  <el-dialog
    :model-value="manageVisible"
    title="管理标签"
    :width="isMobile ? '92%' : '480px'"
    append-to-body
    @update:model-value="$emit('update:manageVisible', $event)"
  >
    <div
      v-if="!tags.length"
      class="mt-empty"
    >
      暂无标签
    </div>
    <div
      v-for="(tag, idx) in tags"
      :key="tag"
      class="mt-row"
    >
      <span
        class="mt-name"
        :title="tag"
      >{{ tag }}</span>
      <el-button
        size="small"
        text
        :disabled="idx === 0"
        @click="tagStore.moveTagTo(tag, 'up')"
      >
        上移
      </el-button>
      <el-button
        size="small"
        text
        :disabled="idx === tags.length - 1"
        @click="tagStore.moveTagTo(tag, 'down')"
      >
        下移
      </el-button>
      <el-button
        size="small"
        text
        @click="renameTagPrompt(tag)"
      >
        重命名
      </el-button>
      <el-button
        size="small"
        text
        type="danger"
        @click="removeTagConfirm(tag)"
      >
        删除
      </el-button>
    </div>
    <template #footer>
      <el-button
        type="primary"
        @click="$emit('update:manageVisible', false)"
      >
        完成
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { useTagStore } from '@/stores/tag'
import { message } from '@/utils/message'

const props = defineProps({
  createVisible: { type: Boolean, default: false },
  manageVisible: { type: Boolean, default: false },
  tags: { type: Array, default: () => [] },
  isMobile: { type: Boolean, default: false }
})

const emit = defineEmits(['update:createVisible', 'update:manageVisible'])

const tagStore = useTagStore()
const newTagName = ref('')
const creating = ref(false)

watch(() => props.createVisible, (v) => {
  if (v) newTagName.value = ''
})

function validateTagInput(v) {
  const clean = (v || '').trim()
  if (!clean) return '标签名称不能为空'
  if (/[,，]/.test(clean)) return '标签名称不能包含逗号'
  if (clean.length > 50) return '标签名称不能超过 50 个字'
  return true
}

async function submitNewTag() {
  if (creating.value) return
  const check = validateTagInput(newTagName.value)
  if (check !== true) {
    message.warning(check)
    return
  }
  creating.value = true
  try {
    const created = await tagStore.createNewTag(newTagName.value)
    if (created) {
      emit('update:createVisible', false)
    }
  } finally {
    creating.value = false
  }
}

async function renameTagPrompt(tag) {
  try {
    const { value } = await ElMessageBox.prompt('请输入新的标签名称', '重命名标签', {
      inputValue: tag,
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      inputValidator: validateTagInput
    })
    await tagStore.renameTagByName(tag, value)
  } catch { /* cancel */ }
}

async function removeTagConfirm(tag) {
  const ok = await message.confirm(
    `确定删除标签【${tag}】吗？将从可见笔记中移除该标签，不会删除笔记本身。`,
    { title: '删除标签', confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning', danger: true }
  )
  if (ok) await tagStore.removeTagByName(tag)
}
</script>

<style scoped>
.mt-empty {
  color: var(--el-text-color-secondary);
  text-align: center;
  padding: 12px 0;
}

.mt-row {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 0;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.mt-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>

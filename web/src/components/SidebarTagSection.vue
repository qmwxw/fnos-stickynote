<template>
  <!-- v2.7.2 左侧标签栏目（位于回收站下方，拉高 32px 间距；图标左侧设文件夹同款折叠箭头，支持折叠与右键重命名/删除） -->
  <div class="sb-tags-section">
    <div
      class="sb-item sb-tags-header"
      :class="{ 'active-group': !collapsed && isNotesRoute && !!activeTag }"
      :title="collapsed ? '标签' : ''"
      @click="collapsed ? $emit('expand-from-icon') : $emit('toggle-expand')"
    >
      <button
        v-if="!collapsed"
        type="button"
        class="sb-tree-toggle sb-tags-toggle"
        :title="expanded ? '收起标签' : '展开标签'"
        :aria-label="expanded ? '收起标签' : '展开标签'"
        @click.stop="$emit('toggle-expand')"
      >
        <el-icon
          class="sb-tree-caret"
          :class="{ open: expanded }"
        >
          <CaretRight />
        </el-icon>
      </button>
      <span
        class="sb-item-icon sb-tag-svg-icon"
        aria-hidden="true"
      >
        <svg
          viewBox="0 0 24 24"
          width="17"
          height="17"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M9.5 3H4a1 1 0 0 0-1 1v5.5a1 1 0 0 0 .29.71l8.5 8.5a1.5 1.5 0 0 0 2.12 0l4.8-4.8a1.5 1.5 0 0 0 0-2.12l-8.5-8.5A1 1 0 0 0 9.5 3Z" />
          <circle
            cx="7.25"
            cy="7.25"
            r="1.15"
            fill="currentColor"
            stroke="none"
          />
          <path d="M13.5 3.5l7.2 7.2a1.5 1.5 0 0 1 0 2.12l-4.6 4.6" />
        </svg>
      </span>
      <span
        v-if="!collapsed"
        class="sb-item-text"
      >标签</span>
      <button
        v-if="!collapsed"
        type="button"
        class="sb-add-btn"
        title="新建标签"
        aria-label="新建标签"
        @click.stop="openCreateTagDialog"
      >
        <el-icon><Plus /></el-icon>
      </button>
    </div>

    <div
      v-if="!collapsed && expanded"
      class="sb-tag-list"
    >
      <div
        v-for="(tag, idx) in tags"
        :key="tag"
        class="sb-tag-item"
        :class="{
          active: isNotesRoute && activeTag === tag,
          'context-active': tagCtx.visible && tagCtx.tag === tag
        }"
        :title="tag"
        @click="$emit('select', tag)"
        @contextmenu.prevent.stop="openTagContextMenu($event, tag, idx)"
      >
        <span class="sb-tag-name">{{ tag }}</span>
      </div>
      <div
        v-if="tags.length === 0"
        class="sb-tag-empty"
      >
        暂无标签
      </div>
    </div>

    <TagContextMenu
      :visible="tagCtx.visible"
      :x="tagCtx.x"
      :y="tagCtx.y"
      :tag="tagCtx.tag"
      :index="tagCtx.index"
      :total="tags.length"
      @close="closeTagContextMenu"
      @command="handleTagCmd"
    />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { ElMessageBox } from 'element-plus'
import { CaretRight, Plus } from '@element-plus/icons-vue'
import { useTagStore } from '@/stores/tag'
import { message } from '@/utils/message'
import TagContextMenu from '@/components/TagContextMenu.vue'

defineProps({
  collapsed: { type: Boolean, default: false },
  expanded: { type: Boolean, default: true },
  isNotesRoute: { type: Boolean, default: false },
  tags: { type: Array, default: () => [] },
  activeTag: { type: String, default: '' }
})

const emit = defineEmits(['toggle-expand', 'expand-from-icon', 'select', 'ensure-expanded'])

const tagStore = useTagStore()
const tagCtx = ref({ visible: false, x: 0, y: 0, tag: '', index: -1 })

function validateTagInput(v) {
  const clean = (v || '').trim()
  if (!clean) return '标签名称不能为空'
  if (/[,，]/.test(clean)) return '标签名称不能包含逗号'
  if (clean.length > 50) return '标签名称不能超过 50 个字'
  return true
}

async function openCreateTagDialog() {
  try {
    const { value } = await ElMessageBox.prompt('请输入标签名称', '新建标签', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      inputPlaceholder: '请输入标签名称',
      inputValidator: validateTagInput
    })
    const created = await tagStore.createNewTag(value)
    if (created) emit('ensure-expanded')
  } catch { /* cancel */ }
}

function openTagContextMenu(ev, tag, index) {
  tagCtx.value = { visible: true, x: ev.clientX, y: ev.clientY, tag, index }
}

function closeTagContextMenu() {
  tagCtx.value = { visible: false, x: 0, y: 0, tag: '', index: -1 }
}

async function handleTagCmd(cmd, tag) {
  if (cmd === 'up' || cmd === 'down' || cmd === 'top' || cmd === 'bottom') {
    await tagStore.moveTagTo(tag, cmd)
    return
  }
  if (cmd === 'rename') {
    try {
      const { value } = await ElMessageBox.prompt('请输入新的标签名称', '重命名标签', {
        inputValue: tag,
        confirmButtonText: '确定',
        cancelButtonText: '取消',
        inputValidator: validateTagInput
      })
      await tagStore.renameTagByName(tag, value)
    } catch { /* cancel */ }
  } else if (cmd === 'delete') {
    const ok = await message.confirm(`确定删除标签【${tag}】吗？将从可见笔记中移除该标签，不会删除笔记本身。`, {
      title: '删除标签',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
      danger: true
    })
    if (ok) await tagStore.removeTagByName(tag)
  }
}
</script>

<style scoped>
/* v2.7.2 标签栏目：与回收站之间留白 32px；折叠箭头位于标签图标左侧，样式对齐子文件夹 */
.sb-tags-section {
  margin-top: 32px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex-shrink: 0;
}

.sb-item {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 10px 0 6px;
  border-radius: var(--radius-md);
  cursor: pointer;
  color: var(--text-secondary);
  font-weight: 500;
  white-space: nowrap;
  min-width: 0;
  flex-shrink: 0;
}

.sb-item:hover {
  background: var(--bg-hover);
}

.sb-item.active-group {
  color: var(--primary-ink);
}

.sb-item-icon {
  font-size: 18px;
  flex-shrink: 0;
}

.sb-item-text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 14px;
}

.sb-add-btn {
  width: 22px;
  height: 22px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.sb-add-btn:hover {
  background: var(--primary-color);
  color: #fff;
}

:global(.app-sidebar.collapsed) .sb-tags-header {
  justify-content: center;
  padding: 0;
}

.sb-tags-toggle {
  width: 16px;
  height: 22px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  cursor: pointer;
  flex-shrink: 0;
}

.sb-tags-toggle:hover {
  background: var(--bg-tertiary, rgba(0, 0, 0, 0.05));
  color: var(--text-primary);
}

.sb-tree-caret {
  font-size: 11px;
  transition: transform 0.16s ease;
}

.sb-tree-caret.open {
  transform: rotate(90deg);
}

.sb-tag-svg-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.sb-tag-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 2px 4px 6px 24px;
}

.sb-tag-item {
  display: flex;
  align-items: center;
  height: 30px;
  padding: 0 10px;
  border-radius: var(--radius-md);
  cursor: pointer;
  color: var(--text-secondary);
  font-size: 13.5px;
  min-width: 0;
  flex-shrink: 0;
  transition: background-color 0.15s, box-shadow 0.15s;
}

.sb-tag-item:hover {
  background: var(--bg-hover);
}

.sb-tag-item.active {
  background: var(--primary-tint);
  color: var(--primary-ink);
  font-weight: 600;
}

.sb-tag-item.context-active {
  box-shadow: inset 0 0 0 1.5px var(--primary-color);
  background: var(--bg-hover);
}

.sb-tag-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sb-tag-empty {
  padding: 4px 10px;
  font-size: 12px;
  color: var(--text-muted);
}
</style>

<template>
  <!-- v2.7.3-1 移动端/列表页标签筛选下拉按钮（位于文件夹筛选按钮右侧，风格完全统一） -->
  <el-dropdown
    trigger="click"
    class="nl-tag-dropdown"
    @command="$emit('select', $event)"
  >
    <button
      type="button"
      class="nl-tag-trigger"
      :class="{ active: !!activeTag }"
      :title="activeTag ? `当前标签：${activeTag}` : '按标签筛选'"
      :aria-label="activeTag ? `当前标签：${activeTag}` : '按标签筛选'"
    >
      <span
        class="nl-tag-svg-icon"
        aria-hidden="true"
      >
        <svg
          viewBox="0 0 24 24"
          width="15"
          height="15"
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
      <el-icon class="nl-folder-caret">
        <ArrowDown />
      </el-icon>
    </button>
    <template #dropdown>
      <el-dropdown-menu class="nl-tag-menu">
        <el-dropdown-item
          v-if="activeTag"
          command="__clear_tag__"
          :divided="false"
        >
          <el-icon class="nl-f-new-icon">
            <Files />
          </el-icon>
          <span class="nl-f-item">清除标签筛选</span>
        </el-dropdown-item>
        <!-- v2.7.3-2：移动端新建标签 / 管理标签入口，参考文件夹下拉菜单置顶 -->
        <el-dropdown-item
          command="__new_tag__"
          :divided="!!activeTag"
        >
          <el-icon class="nl-f-new-icon">
            <Plus />
          </el-icon>
          <span class="nl-f-item">新建标签</span>
        </el-dropdown-item>
        <el-dropdown-item
          v-if="tags.length"
          command="__manage_tags__"
        >
          <el-icon class="nl-f-new-icon">
            <Setting />
          </el-icon>
          <span class="nl-f-item">管理标签</span>
        </el-dropdown-item>
        <el-dropdown-item
          v-for="(tag, idx) in tags"
          :key="tag"
          :command="tag"
          :divided="idx === 0"
        >
          <span class="nl-f-item nl-tag-menu-name">{{ tag }}</span>
          <el-icon
            v-if="activeTag === tag"
            class="nl-f-check"
          >
            <Check />
          </el-icon>
        </el-dropdown-item>
        <el-dropdown-item
          v-if="!tags.length"
          divided
          disabled
        >
          <span class="nl-tag-menu-empty">暂无标签</span>
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<script setup>
import { ArrowDown, Check, Files, Plus, Setting } from '@element-plus/icons-vue'

defineProps({
  tags: { type: Array, default: () => [] },
  activeTag: { type: String, default: '' }
})

defineEmits(['select'])
</script>

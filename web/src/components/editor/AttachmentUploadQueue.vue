<template>
  <Teleport to="body">
    <div
      v-if="tasks.length"
      class="sn-attachment-queue"
      role="region"
      aria-label="附件上传队列"
    >
      <div class="sn-aq-head">
        <span>附件上传（{{ doneCount }}/{{ tasks.length }}）</span>
        <button
          type="button"
          class="sn-aq-close"
          title="关闭"
          @click="$emit('clear')"
        >
          ×
        </button>
      </div>
      <div
        v-for="task in tasks"
        :key="task.id"
        class="sn-aq-row"
      >
        <div class="sn-aq-info">
          <span class="sn-aq-name">{{ task.name }}</span>
          <span class="sn-aq-meta">{{ formatFileSize(task.size) }}</span>
        </div>
        <div class="sn-aq-bar">
          <div
            class="sn-aq-progress"
            :class="task.status"
            :style="{ width: (task.status === 'done' ? 100 : task.progress) + '%' }"
          />
        </div>
        <div class="sn-aq-status">
          <template v-if="task.status === 'uploading'">
            <span>上传中 {{ task.progress }}%</span>
            <button
              type="button"
              class="sn-aq-cancel"
              @click="$emit('cancel', task)"
            >
              取消
            </button>
          </template>
          <template v-else-if="task.status === 'done'">
            已插入
          </template>
          <template v-else-if="task.status === 'error'">
            <span class="sn-aq-error">{{ task.error }}</span>
            <button
              v-if="canRetry(task)"
              type="button"
              class="sn-aq-retry"
              @click="$emit('retry', task)"
            >
              重试
            </button>
          </template>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { formatFileSize } from './attachmentUpload'

defineProps({
  tasks: {
    type: Array,
    required: true
  },
  doneCount: {
    type: Number,
    default: 0
  },
  canRetry: {
    type: Function,
    required: true
  }
})

defineEmits(['clear', 'retry', 'cancel'])
</script>

<style>
.sn-attachment-queue {
  position: fixed;
  right: calc(16px + env(safe-area-inset-right, 0px));
  bottom: calc(16px + env(safe-area-inset-bottom, 0px));
  z-index: 3000;
  width: min(360px, calc(100vw - 32px - env(safe-area-inset-left, 0px) - env(safe-area-inset-right, 0px)));
  max-height: 50vh;
  max-height: 50dvh;
  overflow-y: auto;
  padding: 10px 12px;
  border: 1px solid var(--border-color, #dcdfe6);
  border-radius: 10px;
  background: var(--bg-primary, #fff);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.16);
  font-size: 13px;
  color: var(--text-primary, #303133);
}
.sn-aq-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
  font-weight: 600;
}
.sn-aq-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 32px;
  min-height: 32px;
  border: none;
  border-radius: var(--radius-sm, 4px);
  background: transparent;
  cursor: pointer;
  font-size: 18px;
  line-height: 1;
  color: var(--text-secondary, #606266);
  touch-action: manipulation;
}
.sn-aq-close:hover {
  background: var(--bg-hover, #f0f2f5);
}
.sn-aq-row { padding: 6px 0; border-top: 1px solid var(--border-light, #ebeef5); }
.sn-aq-info { display: flex; justify-content: space-between; gap: 8px; }
.sn-aq-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sn-aq-meta { flex-shrink: 0; color: var(--text-secondary, #909399); font-size: 12px; }
.sn-aq-bar {
  height: 4px;
  margin: 5px 0;
  border-radius: 2px;
  background: var(--bg-hover, #f0f2f5);
  overflow: hidden;
}
.sn-aq-progress { height: 100%; background: var(--primary-color, #409eff); transition: width 0.15s; }
.sn-aq-progress.done { background: var(--success-color, #67c23a); }
.sn-aq-progress.error { background: var(--danger-color, #f56c6c); }
.sn-aq-status { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; color: var(--text-secondary, #606266); }
.sn-aq-error { color: var(--danger-text-color, #f56c6c); }
.sn-aq-cancel {
  flex-shrink: 0;
  min-height: 28px;
  border: 1px solid var(--border-color, #dcdfe6);
  border-radius: 4px;
  background: transparent;
  color: var(--text-secondary, #606266);
  padding: 2px 10px;
  cursor: pointer;
  touch-action: manipulation;
}
.sn-aq-retry {
  flex-shrink: 0;
  min-height: 28px;
  border: 1px solid var(--primary-color, #409eff);
  border-radius: 4px;
  background: transparent;
  color: var(--primary-color, #409eff);
  padding: 2px 10px;
  cursor: pointer;
  touch-action: manipulation;
}
@media (max-width: 768px) {
  .sn-attachment-queue {
    left: calc(12px + env(safe-area-inset-left, 0px));
    right: calc(12px + env(safe-area-inset-right, 0px));
    bottom: calc(12px + env(safe-area-inset-bottom, 0px));
    width: auto;
    max-height: 45vh;
    max-height: 45dvh;
    padding: 10px 12px;
  }
  .sn-aq-close {
    min-width: 40px;
    min-height: 40px;
    font-size: 20px;
  }
  .sn-aq-retry,
  .sn-aq-cancel {
    min-height: 36px;
    padding: 4px 12px;
  }
}
</style>

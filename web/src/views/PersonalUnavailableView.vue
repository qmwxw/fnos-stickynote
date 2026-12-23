<template>
  <div class="pu-page">
    <div class="pu-card">
      <div
        class="pu-icon"
        aria-hidden="true"
      >
        !
      </div>
      <h1 class="pu-title">
        {{ info.title }}
      </h1>
      <p class="pu-message">
        {{ info.message }}
      </p>
      <p
        v-if="info.detail"
        class="pu-detail"
      >
        服务端信息：{{ info.detail }}
      </p>
      <p
        v-if="info.code"
        class="pu-code"
      >
        错误代码：{{ info.code }}<span v-if="info.status">（HTTP {{ info.status }}）</span>
      </p>
      <div class="pu-actions">
        <el-button
          type="primary"
          :loading="loading"
          @click="handleRetry"
        >
          重试连接
        </el-button>
      </div>
      <p class="pu-hint">
        个人模式无需注册或登录。若多次重试仍失败，请检查网络访问配置（可信网络/可信代理/允许域名）或查看应用日志。
      </p>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { readPersonalError } from '@/utils/personalError'

const router = useRouter()
const auth = useAuthStore()
const loading = computed(() => auth.personalInitLoading)

const FALLBACK_INFO = {
  title: '个人会话暂时无法建立',
  message: '未能自动建立个人会话。请确认应用正在运行，并检查当前网络来源是否被允许访问。',
  detail: '',
  code: '',
  status: 0
}

const info = computed(() => auth.personalError || readPersonalError() || FALLBACK_INFO)

async function handleRetry() {
  const result = await auth.retryPersonalSession()
  if (result?.ok) {
    router.replace('/')
  }
}

onMounted(() => {
  if (!auth.personalError && !readPersonalError()) {
    handleRetry()
  }
})
</script>

<style scoped>
.pu-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  box-sizing: border-box;
  background: var(--bg-secondary, #f5f6f8);
}

.pu-card {
  width: 100%;
  max-width: 560px;
  padding: 32px 28px;
  border-radius: 14px;
  background: var(--bg-primary, #fff);
  box-shadow: 0 12px 32px rgb(0 0 0 / 8%);
  text-align: center;
}

.pu-icon {
  width: 52px;
  height: 52px;
  margin: 0 auto 16px;
  border-radius: 50%;
  background: #fef0f0;
  color: #f56c6c;
  font-size: 30px;
  font-weight: 700;
  line-height: 52px;
}

.pu-title {
  margin: 0 0 12px;
  font-size: 20px;
  color: var(--text-primary, #303133);
}

.pu-message {
  margin: 0 0 12px;
  line-height: 1.7;
  color: var(--text-regular, #606266);
  text-align: left;
  word-break: break-word;
}

.pu-detail,
.pu-code {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--text-secondary, #909399);
  text-align: left;
  word-break: break-word;
}

.pu-actions {
  margin: 20px 0 14px;
}

.pu-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-secondary, #909399);
}
</style>

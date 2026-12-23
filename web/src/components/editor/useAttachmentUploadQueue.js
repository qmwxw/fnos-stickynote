import { computed, reactive, ref } from 'vue'
import { message } from '@/utils/message'
import {
  insertAttachmentCard,
  isEditorUsableForUpload,
  isSupportedAttachmentFile,
  uploadAttachmentFile
} from './attachmentUpload'

export function useAttachmentUploadQueue (getEditor) {
  const attachmentInput = ref(null)
  const attachmentTasks = ref([])
  let attachmentTaskSeq = 0
  const attachmentBusy = computed(() => attachmentTasks.value.some(t => t.status === 'uploading'))
  const attachmentDoneCount = computed(() => attachmentTasks.value.filter(t => t.status === 'done').length)

  function canRetryAttachmentTask (task) {
    return task.status === 'error' && task.retryable && isEditorUsableForUpload(task.editor)
  }

  async function runAttachmentTask (task) {
    task.status = 'uploading'
    task.progress = 0
    task.error = ''
    task.retryable = false
    const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
    task.abortController = controller
    try {
      const meta = await uploadAttachmentFile(task.file, {
        onProgress: (p) => { task.progress = p },
        signal: controller?.signal
      })
      if (!isEditorUsableForUpload(task.editor)) {
        task.status = 'error'
        task.retryable = false
        task.error = '笔记已切换，未插入'
        message.info('笔记已切换，该附件未插入，请在原笔记中重新上传')
        return
      }
      if (!insertAttachmentCard(task.editor, meta)) {
        task.status = 'error'
        task.retryable = false
        task.error = '编辑器不可用'
        return
      }
      task.progress = 100
      task.status = 'done'
    } catch (err) {
      task.status = 'error'
      task.retryable = true
      if (err?.code === 'ERR_CANCELED' || err?.name === 'CanceledError' || err?.name === 'AbortError') {
        task.progress = 0
        task.error = '已取消上传'
        message.info('已取消上传该附件')
      } else {
        task.error = err?.response?.data?.error || err?.message || '附件上传失败'
        message.errorOnce(task.error)
      }
    } finally {
      task.abortController = null
    }
  }

  function cancelAttachmentTask (task) {
    if (task?.status !== 'uploading') return
    task.abortController?.abort?.()
  }

  async function enqueueAttachmentFiles (files) {
    const list = Array.from(files || [])
    if (!list.length) return
    const editorAtStart = getEditor()
    const tasks = []
    for (const file of list) {
      if (!isSupportedAttachmentFile(file)) {
        message.errorOnce(`不支持该文件类型：${file.name || ''}`)
        continue
      }
      const task = reactive({
        id: ++attachmentTaskSeq,
        file,
        name: file.name || '附件',
        size: file.size || 0,
        status: 'uploading',
        progress: 0,
        error: '',
        retryable: false,
        editor: editorAtStart
      })
      attachmentTasks.value.push(task)
      tasks.push(task)
    }
    for (const task of tasks) {
      if (task.editor !== getEditor()) {
        task.status = 'error'
        task.error = '笔记已切换，未插入'
        task.retryable = false
        continue
      }
      await runAttachmentTask(task)
    }
  }

  async function handleAttachmentSelect (event) {
    const files = Array.from(event.target.files || [])
    event.target.value = ''
    await enqueueAttachmentFiles(files)
  }

  async function retryAttachmentTask (task) {
    if (!canRetryAttachmentTask(task)) {
      task.retryable = false
      task.error = '笔记已切换，无法重试'
      return
    }
    await runAttachmentTask(task)
  }

  function clearFinishedAttachmentTasks () {
    attachmentTasks.value = attachmentTasks.value.filter(t => t.status === 'uploading' || t.status === 'error')
  }

  return {
    attachmentInput,
    attachmentTasks,
    attachmentBusy,
    attachmentDoneCount,
    canRetryAttachmentTask,
    cancelAttachmentTask,
    enqueueAttachmentFiles,
    handleAttachmentSelect,
    retryAttachmentTask,
    clearFinishedAttachmentTasks
  }
}

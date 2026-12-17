import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getTags, createTag, moveTag, renameTag, deleteTag } from '@/api/note'
import { message } from '@/utils/message'

/**
 * useTagStore — v2.7.2 全局标签状态与管理（左侧栏标签列表、当前选中筛选标签、重命名/删除）。
 * 与 folderStore 协同：选中标签时按标签全局筛选可见笔记（含加密笔记，排除锁定未解锁文件夹）；
 * 切换文件夹时清空 activeTag，保证左侧栏单选高亮互斥。
 */
export const useTagStore = defineStore('tag', () => {
  const tags = ref([])
  const activeTag = ref('')
  const loaded = ref(false)
  const tagRefreshTick = ref(0)

  async function loadTags() {
    try {
      const { data } = await getTags()
      const list = Array.isArray(data?.tags) ? data.tags : []
      // v2.7.3：严格保留后端 user_tags.sort_order 顺序，不再强制前端按拼音重排
      tags.value = [...list]
      loaded.value = true
      return tags.value
    } catch {
      return tags.value
    }
  }

  function selectTag(tag) {
    activeTag.value = tag || ''
  }

  function clearActiveTag() {
    if (activeTag.value) activeTag.value = ''
  }

  function bumpTagRefresh() {
    tagRefreshTick.value++
  }

  async function createNewTag(name) {
    const clean = (name || '').trim()
    if (!clean) {
      message.warning('标签名称不能为空')
      return null
    }
    if (/[,，]/.test(clean)) {
      message.warning('标签名称不能包含逗号')
      return null
    }
    if (clean.length > 50) {
      message.warning('标签名称不能超过 50 个字')
      return null
    }
    try {
      const { data } = await createTag(clean)
      const created = data?.tag || clean
      await loadTags()
      message.success('标签创建成功')
      return created
    } catch (e) {
      message.error(e?.response?.data?.error || '新建标签失败')
      return null
    }
  }

  async function moveTagTo(tag, position) {
    const clean = (tag || '').trim()
    if (!clean) return false
    try {
      const { data } = await moveTag(clean, position)
      if (Array.isArray(data?.tags)) {
        tags.value = [...data.tags]
      } else {
        await loadTags()
      }
      return true
    } catch (e) {
      message.error(e?.response?.data?.error || '调整标签排序失败')
      return false
    }
  }

  async function renameTagByName(oldTag, newTag) {
    const cleanOld = (oldTag || '').trim()
    const cleanNew = (newTag || '').trim()
    if (!cleanNew) {
      message.warning('标签名称不能为空')
      return false
    }
    if (/[,，]/.test(cleanNew)) {
      message.warning('标签名称不能包含逗号')
      return false
    }
    if (cleanNew.length > 50) {
      message.warning('标签名称不能超过 50 个字')
      return false
    }
    if (cleanOld === cleanNew) return true
    try {
      await renameTag(cleanOld, cleanNew)
      if (activeTag.value === cleanOld) activeTag.value = cleanNew
      await loadTags()
      bumpTagRefresh()
      message.success('重命名成功')
      return true
    } catch (e) {
      message.error(e?.response?.data?.error || '重命名标签失败')
      return false
    }
  }

  async function removeTagByName(tag) {
    const clean = (tag || '').trim()
    if (!clean) return false
    try {
      await deleteTag(clean)
      if (activeTag.value === clean) activeTag.value = ''
      await loadTags()
      bumpTagRefresh()
      message.success('删除成功')
      return true
    } catch (e) {
      message.error(e?.response?.data?.error || '删除标签失败')
      return false
    }
  }

  return {
    tags,
    activeTag,
    loaded,
    tagRefreshTick,
    loadTags,
    selectTag,
    clearActiveTag,
    bumpTagRefresh,
    createNewTag,
    moveTagTo,
    renameTagByName,
    removeTagByName
  }
})

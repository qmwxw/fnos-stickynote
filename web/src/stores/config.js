import { defineStore } from 'pinia'
import { ref, watch } from 'vue'
import api from '../api/request'

export const DEFAULT_SITE_TITLE = '个人笔记'

export const useConfigStore = defineStore('config', () => {
  const siteTitle = ref(DEFAULT_SITE_TITLE)
  const allowRegister = ref(true)
  let inFlight = null
  let reqSeq = 0

  function syncDocumentTitle(title) {
    if (typeof document === 'undefined') return
    const path = typeof window !== 'undefined' ? window.location.pathname : ''
    if (/(^|\/)share(\/|$)/.test(path)) return
    document.title = title || DEFAULT_SITE_TITLE
  }

  watch(siteTitle, (value) => syncDocumentTitle(value), { immediate: true })

  async function fetchPublicConfig(options = {}) {
    const force = options === true || options?.force === true
    if (inFlight && !force) return inFlight
    const seq = ++reqSeq
    const req = api.get('/public-config')
      .then(({ data }) => {
        if (seq === reqSeq) {
          siteTitle.value = data?.site_title || DEFAULT_SITE_TITLE
          allowRegister.value = data?.allow_register === 'true'
        }
        return data
      })
      .catch(() => {})
      .finally(() => {
        if (inFlight === req) inFlight = null
      })
    inFlight = req
    return req
  }

  return { siteTitle, allowRegister, fetchPublicConfig }
})

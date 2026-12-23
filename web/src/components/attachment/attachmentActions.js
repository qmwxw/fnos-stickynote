import {
  copyText,
  downloadHrefFor,
  openDownload,
  parseCardElement
} from '@/utils/attachmentMeta'
import { openAttachmentPreview } from './previewStore'
import { message } from '@/utils/message'

export function closeStaticAttachmentMenus(except) {
  if (typeof document === 'undefined') return
  document.querySelectorAll('.sn-attachment-static.is-menu-open').forEach((el) => {
    if (el !== except) el.classList.remove('is-menu-open')
  })
}

export function handleStaticAttachmentClick(event) {
  const target = event.target
  const card = target?.closest?.('.sn-attachment-static')
  if (!card) return false
  event.preventDefault?.()
  event.stopPropagation?.()
  const actionEl = target.closest('[data-attachment-action]')
  const action = actionEl?.getAttribute('data-attachment-action') || 'preview'
  const meta = parseCardElement(card)
  if (action === 'menu') {
    const open = !card.classList.contains('is-menu-open')
    closeStaticAttachmentMenus(card)
    card.classList.toggle('is-menu-open', open)
    return true
  }
  closeStaticAttachmentMenus()
  if (action === 'download') {
    openDownload(meta)
    return true
  }
  if (action === 'copy-name') {
    copyText(meta.name).then(() => message.success('已复制文件名')).catch(() => message.error('复制失败，请手动复制'))
    return true
  }
  if (action === 'copy-link') {
    copyText(downloadHrefFor(meta.href)).then(() => message.success('已复制附件链接')).catch(() => message.error('复制失败，请手动复制'))
    return true
  }
  openAttachmentPreview(meta)
  return true
}

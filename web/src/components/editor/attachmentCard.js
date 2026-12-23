import { Node, mergeAttributes } from '@tiptap/core'
import { VueNodeViewRenderer } from '@tiptap/vue-3'
import AttachmentCardNode from './AttachmentCardNode.vue'
import { buildAttachmentMeta } from '@/utils/attachmentMeta'
import { isUploadUrl } from '@/utils/uploadUrl'

export const AttachmentCard = Node.create({
  name: 'attachmentCard',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,
  draggable: false,
  priority: 1000,

  addAttributes() {
    return {
      href: {
        default: '',
        parseHTML: element => element.getAttribute('href') || '',
        renderHTML: attrs => ({ href: attrs.href || '' })
      },
      filename: {
        default: '',
        parseHTML: element => element.getAttribute('data-attachment-filename') || '',
        renderHTML: attrs => (attrs.filename ? { 'data-attachment-filename': attrs.filename } : {})
      },
      name: {
        default: '',
        parseHTML: element => element.getAttribute('data-attachment-name') || element.textContent || '',
        renderHTML: attrs => (attrs.name ? { 'data-attachment-name': attrs.name } : {})
      },
      size: {
        default: null,
        parseHTML: element => {
          const raw = element.getAttribute('data-attachment-size')
          if (raw === null || raw === '') return null
          const n = Number(raw)
          return Number.isFinite(n) ? n : null
        },
        renderHTML: attrs => (attrs.size !== null && attrs.size !== undefined ? { 'data-attachment-size': String(attrs.size) } : {})
      },
      mime: {
        default: '',
        parseHTML: element => element.getAttribute('data-attachment-mime') || '',
        renderHTML: attrs => (attrs.mime ? { 'data-attachment-mime': attrs.mime } : {})
      }
    }
  },

  parseHTML() {
    return [{
      tag: 'a.sn-attachment-card',
      priority: 1000,
      getAttrs: (element) => {
        if (typeof element === 'string') return false
        const href = element.getAttribute('href') || ''
        if (!isUploadUrl(href)) return false
        const built = buildAttachmentMeta({
          href,
          filename: element.getAttribute('data-attachment-filename') || '',
          name: element.getAttribute('data-attachment-name') || '',
          size: element.getAttribute('data-attachment-size') || null,
          mime: element.getAttribute('data-attachment-mime') || '',
          text: element.textContent || ''
        })
        return {
          href: built.storageHref,
          filename: built.filename,
          name: built.name,
          size: built.size,
          mime: built.mime
        }
      }
    }]
  },

  renderHTML({ node, HTMLAttributes }) {
    const attrs = mergeAttributes(HTMLAttributes, {
      class: 'sn-attachment-card',
      href: node.attrs.href || '#'
    })
    return ['a', attrs, node.attrs.name || node.attrs.filename || '附件']
  },

  renderText({ node }) {
    return node.attrs.name || node.attrs.filename || '附件'
  },

  addNodeView() {
    return VueNodeViewRenderer(AttachmentCardNode)
  }
})

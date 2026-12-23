import api from './request'

export function deleteAttachment(filename) {
  return api.delete(`/attachments/${encodeURIComponent(filename)}`)
}

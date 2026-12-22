// 导出结果的「跳过项」文案拼装（响应头口径：X-Encrypted-Skipped + X-Folder-Skipped）。

/** 返回跳过项短语数组，如 ['2 篇加密笔记', '3 条加密文件夹中的笔记']；无跳过返回 [] */
export function buildSkippedParts (encryptedSkipped = 0, folderSkipped = 0) {
  const parts = []
  const enc = Number(encryptedSkipped) || 0
  const folder = Number(folderSkipped) || 0
  if (enc > 0) parts.push(`${enc} 篇加密笔记`)
  if (folder > 0) parts.push(`${folder} 条加密文件夹中的笔记`)
  return parts
}

/** 拼成「跳过 A、B」；无跳过返回空串（调用方走各自的"全部导出/已保存"文案） */
export function joinSkipped (parts) {
  return parts && parts.length ? `跳过 ${parts.join('、')}` : ''
}

/** Web「导出全部」 toast（响应头口径：X-Encrypted-Skipped + X-Folder-Skipped） */
export function buildWebExportAllMessage ({ encryptedSkipped, folderSkipped } = {}) {
  const skipText = joinSkipped(buildSkippedParts(encryptedSkipped, folderSkipped))
  return skipText ? `导出成功，已${skipText}` : '导出成功，已导出全部笔记'
}

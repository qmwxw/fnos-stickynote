// 导出提示文案拼装（Web 响应头口径）。
import { describe, it, expect } from 'vitest'
import { buildSkippedParts, joinSkipped, buildWebExportAllMessage } from '@/utils/exportSummary'

describe('exportSummary 跳过项文案', () => {
  it('两类跳过都拼出（顺序：加密笔记 → 加密文件夹中的笔记）', () => {
    expect(buildSkippedParts(2, 3)).toEqual(['2 篇加密笔记', '3 条加密文件夹中的笔记'])
    expect(joinSkipped(buildSkippedParts(2, 3))).toBe('跳过 2 篇加密笔记、3 条加密文件夹中的笔记')
  })

  it('只有锁定文件夹（加密笔记数 0）也必须出文案 —— 用户报障场景', () => {
    expect(joinSkipped(buildSkippedParts(0, 4))).toBe('跳过 4 条加密文件夹中的笔记')
  })

  it('只有加密笔记（旧行为不回归）', () => {
    expect(joinSkipped(buildSkippedParts(5, 0))).toBe('跳过 5 篇加密笔记')
  })

  it('无跳过 → 空串（调用方走"全部导出/已保存"分支）', () => {
    expect(buildSkippedParts(0, 0)).toEqual([])
    expect(joinSkipped([])).toBe('')
  })

  it('字符串/undefined 归一（header 值来自 HTTP 头，是字符串）', () => {
    expect(joinSkipped(buildSkippedParts('3', undefined))).toBe('跳过 3 篇加密笔记')
    expect(buildSkippedParts('', '')).toEqual([])
    expect(buildSkippedParts(null, null)).toEqual([])
  })
})

describe('Web「导出全部」文案（header 口径）', () => {
  it('两类跳过都在', () => {
    expect(buildWebExportAllMessage({ encryptedSkipped: '2', folderSkipped: '3' }))
      .toBe('导出成功，已跳过 2 篇加密笔记、3 条加密文件夹中的笔记')
  })
  it('无跳过', () => {
    expect(buildWebExportAllMessage({})).toBe('导出成功，已导出全部笔记')
  })
})

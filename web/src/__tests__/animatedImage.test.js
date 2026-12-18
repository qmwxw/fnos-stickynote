import { describe, it, expect, vi, beforeEach } from 'vitest'
import {
  isAnimatedBytes,
  isAnimatedImage,
  isUploadableImageFile,
  normalizeUploadImageFile,
  dataUriToImageFile,
  inspectHtmlImages
} from '@/utils/imageDetect'
import {
  compressImageIfStatic,
  extractClipboardImageFiles,
  pasteHtmlWithEmbeddedImages
} from '@/components/editor/imageUpload'

vi.mock('@/api/request', () => ({
  default: {
    post: vi.fn()
  }
}))

vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), errorOnce: vi.fn(), info: vi.fn() }
}))

import api from '@/api/request'
import { message } from '@/utils/message'

function makeGifBytes() {
  return new Uint8Array([
    0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
    0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00,
    0x01, 0x00, 0x00, 0x02, 0x02, 0x44, 0x01, 0x00, 0x3b
  ])
}

function makeWebpVp8x(animated) {
  // RIFF (12B) + VP8X header (8B) + VP8X payload (10B)
  const buf = new Uint8Array(30)
  buf.set([0x52, 0x49, 0x46, 0x46, 22, 0, 0, 0, 0x57, 0x45, 0x42, 0x50], 0)
  buf.set([0x56, 0x50, 0x38, 0x58, 10, 0, 0, 0], 12)
  buf[20] = animated ? 0x02 : 0x00
  return buf
}

function makePngBytes(withAcTL) {
  const sig = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]
  const ihdr = [0, 0, 0, 13, 0x49, 0x48, 0x44, 0x52, 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0, 0, 0, 0]
  const actl = withAcTL ? [0, 0, 0, 8, 0x61, 0x63, 0x54, 0x4c, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0] : []
  const idat = [0, 0, 0, 4, 0x49, 0x44, 0x41, 0x54, 1, 2, 3, 4, 0, 0, 0, 0]
  return new Uint8Array([...sig, ...ihdr, ...actl, ...idat])
}

describe('v2.7.5 动图二进制检测与防破坏压缩', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('精准区分 GIF / 动态 WebP / APNG 与静态 WebP / PNG', async () => {
    expect(isAnimatedBytes(makeGifBytes(), 'image/gif')).toBe(true)
    expect(isAnimatedBytes(makeWebpVp8x(true), 'image/webp')).toBe(true)
    expect(isAnimatedBytes(makeWebpVp8x(false), 'image/webp')).toBe(false)
    expect(isAnimatedBytes(makePngBytes(true), 'image/png')).toBe(true)
    expect(isAnimatedBytes(makePngBytes(false), 'image/png')).toBe(false)

    const animWebp = new File([makeWebpVp8x(true)], 'demo.webp', { type: 'image/webp' })
    const staticWebp = new File([makeWebpVp8x(false)], 'still.webp', { type: 'image/webp' })
    const apngFile = new File([makePngBytes(true)], 'anim.png', { type: 'image/png' })
    const staticPng = new File([makePngBytes(false)], 'still.png', { type: 'image/png' })

    expect(await isAnimatedImage(animWebp)).toBe(true)
    expect(await isAnimatedImage(staticWebp)).toBe(false)
    expect(await isAnimatedImage(apngFile)).toBe(true)
    expect(await isAnimatedImage(staticPng)).toBe(false)
  })

  it('动图 WebP / APNG / GIF 跳过 Canvas 压缩，保持原文件零重编码', async () => {
    const spyBitmap = vi.fn()
    vi.stubGlobal('createImageBitmap', spyBitmap)
    try {
      const animWebp = new File([makeWebpVp8x(true)], 'anim.webp', { type: 'image/webp' })
      const apng = new File([makePngBytes(true)], 'anim.png', { type: 'image/png' })
      const gif = new File([makeGifBytes()], 'anim.gif', { type: 'image/gif' })

      const r1 = await compressImageIfStatic(animWebp)
      const r2 = await compressImageIfStatic(apng)
      const r3 = await compressImageIfStatic(gif)

      expect(r1.name).toBe('anim.webp')
      expect(r2.name).toBe('anim.png')
      expect(r3.name).toBe('anim.gif')
      expect(spyBitmap).not.toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('无扩展名/空 MIME 剪贴板动图文件自动规范化后缀，排除 SVG', async () => {
    const bareGif = new File([makeGifBytes()], 'blob', { type: 'image/gif' })
    const norm = await normalizeUploadImageFile(bareGif)
    expect(norm.name).toBe('blob.gif')
    expect(norm.type).toBe('image/gif')

    const emptyMimeGif = new File([makeGifBytes()], 'clip.gif', { type: '' })
    expect(isUploadableImageFile(emptyMimeGif)).toBe(true)
    const norm2 = await normalizeUploadImageFile(emptyMimeGif)
    expect(norm2.type).toBe('image/gif')

    const svg = new File(['<svg></svg>'], 'evil.svg', { type: 'image/svg+xml' })
    expect(isUploadableImageFile(svg)).toBe(false)

    const extracted = extractClipboardImageFiles({
      files: [emptyMimeGif, svg],
      items: [{ kind: 'file', type: '', getAsFile: () => emptyMimeGif }]
    })
    expect(extracted).toHaveLength(1)
    expect(extracted[0].name).toBe('clip.gif')
  })

  it('富文本粘贴 HTML 识别内嵌 GIF 动图并上传替换 /uploads/，同时剔除外链图片', async () => {
    const gifB64 = Buffer.from(makeGifBytes()).toString('base64')
    const dataUri = `data:image/gif;base64,${gifB64}`
    const html = `<p>文字</p><img src="${dataUri}" alt="动图"><img src="https://evil.example.com/a.gif">`

    const info = inspectHtmlImages(html)
    expect(info.hasDataImage).toBe(true)
    expect(info.hasAnimatedDataImage).toBe(true)
    expect(info.hasExternalImage).toBe(true)

    expect(dataUriToImageFile(dataUri, 0)?.name).toBe('pasted-1.gif')

    api.post.mockResolvedValueOnce({ data: { url: '/uploads/abc-123.gif' } })
    const inserted = []
    const fakeEditor = {
      chain: () => ({
        focus: () => ({
          insertContent: (h) => {
            inserted.push(h)
            return { run: () => true }
          }
        })
      })
    }

    const ok = await pasteHtmlWithEmbeddedImages(fakeEditor, html)
    expect(ok).toBe(true)
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(inserted[0]).toContain('/uploads/abc-123.gif')
    expect(inserted[0]).not.toContain('data:image/')
    expect(inserted[0]).not.toContain('evil.example.com')
    expect(message.info).toHaveBeenCalledWith(expect.stringContaining('已跳过 1 张外链图片'))
  })
})

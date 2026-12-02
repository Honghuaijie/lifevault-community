import { afterEach, describe, expect, it, vi } from 'vitest'
import { validateMediaFile } from './file'

function file(name: string, type: string, size = 1024): File {
  return { name, type, size } as File
}

describe('validateMediaFile', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('honors container runtime upload limits', () => {
    vi.stubGlobal('__LIFEVAULT_CONFIG__', { maxImageBytes: '1024', maxVideoBytes: '2048' })
    expect(validateMediaFile(file('photo.jpg', 'image/jpeg', 1024)).ok).toBe(true)
    expect(validateMediaFile(file('photo.jpg', 'image/jpeg', 1025)).ok).toBe(false)
    expect(validateMediaFile(file('video.mp4', 'video/mp4', 2049)).ok).toBe(false)
  })
  it.each([
    ['photo.jpg', 'image/jpeg', 'image'],
    ['photo.png', 'image/png', 'image'],
    ['photo.webp', 'image/webp', 'image'],
    ['photo.heic', 'image/heic', 'image'],
    ['video.mp4', 'video/mp4', 'video'],
    ['video.mov', 'video/quicktime', 'video']
  ])('accepts supported %s media', (name, type, mediaType) => {
    expect(validateMediaFile(file(name, type))).toEqual({ ok: true, mediaType })
  })

  it.each([
    ['photo.gif', 'image/gif'],
    ['photo.jpg', 'image/png'],
    ['video.mkv', 'video/x-matroska'],
    ['video.mp4', 'video/quicktime']
  ])('rejects unsupported %s media', (name, type) => {
    expect(validateMediaFile(file(name, type)).ok).toBe(false)
  })

  it('rejects images larger than 50 MiB and videos larger than 500 MiB', () => {
    expect(validateMediaFile(file('large.jpg', 'image/jpeg', 50 * 1024 * 1024 + 1)).ok).toBe(false)
    expect(validateMediaFile(file('large.mp4', 'video/mp4', 500 * 1024 * 1024 + 1)).ok).toBe(false)
  })
})

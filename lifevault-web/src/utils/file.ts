import { publicConfig } from '../config'

export type MediaType = 'image' | 'video'

export type MediaFile = Pick<File, 'name' | 'type' | 'size'>

export type MediaFileValidation =
  | { ok: true; mediaType: MediaType }
  | { ok: false; error: string }

function configuredLimit(raw: string | undefined, ceiling: number): number {
  const value = Number(raw)
  return Number.isSafeInteger(value) && value > 0 ? Math.min(value, ceiling) : ceiling
}

function mediaRules() {
  const config = publicConfig()
  const imageLimit = configuredLimit(config.maxImageBytes, 50 * 1024 * 1024)
  const videoLimit = configuredLimit(config.maxVideoBytes, 500 * 1024 * 1024)
  const imageRules: Record<string, { extension: string; maxSize: number }> = {
    'image/jpeg': { extension: '.jpg', maxSize: imageLimit },
    'image/png': { extension: '.png', maxSize: imageLimit },
    'image/webp': { extension: '.webp', maxSize: imageLimit },
    'image/heic': { extension: '.heic', maxSize: imageLimit }
  }

  const videoRules: Record<string, { extension: string; maxSize: number }> = {
    'video/mp4': { extension: '.mp4', maxSize: videoLimit },
    'video/quicktime': { extension: '.mov', maxSize: videoLimit }
  }
  return { imageRules, videoRules }
}

export function validateMediaFile(file: MediaFile): MediaFileValidation {
  const { imageRules, videoRules } = mediaRules()
  const name = file.name.trim()
  const extension = name.slice(name.lastIndexOf('.')).toLowerCase()
  const rule = imageRules[file.type] || videoRules[file.type]
  if (!rule) return { ok: false, error: '仅支持 JPEG、PNG、WebP、HEIC、MP4 和 MOV 文件' }
  if (extension !== rule.extension && !(file.type === 'image/jpeg' && extension === '.jpeg')) {
    return { ok: false, error: `文件扩展名必须是 ${rule.extension}` }
  }
  if (file.size <= 0) return { ok: false, error: '文件不能为空' }
  if (file.size > rule.maxSize) {
    const limit = `${rule.maxSize / (1024 * 1024)} MiB`
    return { ok: false, error: `文件不能超过 ${limit}` }
  }
  return { ok: true, mediaType: file.type.startsWith('image/') ? 'image' : 'video' }
}

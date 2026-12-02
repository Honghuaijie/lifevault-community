import COS from 'cos-js-sdk-v5'
import sdkRequest from 'cos-js-sdk-v5/lib/request'
import type { UploadCredential } from '../types/api'

export interface UploadCheckpoint { uploadId: string; partSize: number }
export interface ResumeOptions {
  checkpoint?: UploadCheckpoint
  saveCheckpoint: (checkpoint: UploadCheckpoint) => Promise<void>
  refreshCredential?: () => Promise<UploadCredential>
  signal?: AbortSignal
}

// The server owns the object key; the browser persists only the multipart ID.
// COS's part list is authoritative, including a part whose response was lost.
export function uploadFileToCos(file: File, initial: UploadCredential, objectKey: string, onProgress: (percent: number) => void, options: ResumeOptions): Promise<void> {
  const signal = options.signal
  if (signal?.aborted) return Promise.reject(signal.reason)
  return new Promise((resolve, reject) => {
    const abort = () => reject(signal?.reason || new Error('上传已暂停'))
    signal?.addEventListener('abort', abort, { once: true })
    // COS does not settle its Promise when XHR is aborted. Settle our own wait
    // immediately so a signed-out account cannot retain upload slots.
    uploadMultipart(file, initial, objectKey, onProgress, options).then(resolve, reject).finally(() => signal?.removeEventListener('abort', abort))
  })
}

async function uploadMultipart(file: File, initial: UploadCredential, objectKey: string, onProgress: (percent: number) => void, options: ResumeOptions): Promise<void> {
  let credential = initial
  const check = () => options.signal?.throwIfAborted()
  const client = async () => {
    check()
    if (Date.parse(credential.expiredAt) < Date.now() + 120_000 && options.refreshCredential) {
      credential = await options.refreshCredential()
      check()
    }
    const request: typeof sdkRequest = (params, callback) => {
      if (options.signal?.aborted) {
        // Avoid starting a request if authorization finished after logout.
        queueMicrotask(() => callback({ error: options.signal?.reason || new Error('上传已暂停') }))
        return new XMLHttpRequest()
      }
      const xhr = sdkRequest(params, callback)
      const abort = () => xhr.abort()
      const cleanup = () => options.signal?.removeEventListener('abort', abort)
      options.signal?.addEventListener('abort', abort, { once: true })
      xhr.addEventListener('loadend', cleanup, { once: true })
      if (options.signal?.aborted) abort()
      return xhr
    }
    const config: COS.COSOptions & { Request: typeof sdkRequest } = {
      Timeout: 120_000, Request: request, getAuthorization: (_options, callback) => callback({
        TmpSecretId: credential.temporarySecretId, TmpSecretKey: credential.temporarySecretKey,
        SecurityToken: credential.sessionToken, StartTime: Math.floor(Date.now() / 1000) - 60,
        ExpiredTime: Math.floor(Date.parse(credential.expiredAt) / 1000)
      })
    }
    return new COS(config)
  }
  const params = { Bucket: initial.bucket, Region: initial.region, Key: objectKey }
  let checkpoint = options.checkpoint
  const parts = new Map<number, COS.Part>()
  if (checkpoint) {
    let marker: string | undefined
    try {
      do {
        const result = await (await client()).multipartListPart({ ...params, UploadId: checkpoint.uploadId, PartNumberMarker: marker })
        check()
        for (const part of result.Part || []) {
          const number = Number(part.PartNumber)
          const expectedSize = Math.min(checkpoint.partSize, file.size - (number - 1) * checkpoint.partSize)
          if (number > 0 && expectedSize > 0 && Number(part.Size) === expectedSize) parts.set(number, { PartNumber: number, ETag: part.ETag })
        }
        const next = String(result.NextPartNumberMarker)
        if (String(result.IsTruncated) !== 'true') break
        if (next === marker || !Number.isFinite(Number(next))) throw new Error('分片列表无效，请重试')
        marker = next
      } while (true)
    } catch (error) {
      if ((error as { code?: string }).code !== 'NoSuchUpload') throw error
      checkpoint = undefined
      parts.clear()
    }
  }
  if (!checkpoint) {
    const result = await (await client()).multipartInit({ ...params, ContentType: file.type, StorageClass: 'STANDARD' })
    check()
    checkpoint = { uploadId: result.UploadId, partSize: Math.max(8 * 1024 * 1024, Math.ceil(file.size / 10000)) }
    await options.saveCheckpoint(checkpoint)
  }
  const { uploadId, partSize } = checkpoint
  let completed = [...parts.keys()].reduce((sum, n) => sum + Math.min(partSize, file.size - (n - 1) * partSize), 0)
  onProgress(completed / file.size)
  for (let n = 1;n <= Math.ceil(file.size / partSize);n++) {
    check()
    if (parts.has(n)) continue
    const body = file.slice((n - 1) * partSize, Math.min(n * partSize, file.size))
    const result = await (await client()).multipartUpload({
      ...params, UploadId: uploadId, PartNumber: n, Body: body, ContentLength: body.size,
      // The low-level multipart API forwards XHR byte progress, not the
      // percentage supplied by the SDK's high-level upload API.
      onProgress: ({ loaded }) => {
        if (options.signal?.aborted || !Number.isFinite(loaded)) return
        onProgress((completed + Math.min(body.size, Math.max(0, loaded))) / file.size)
      }
    })
    check()
    if (!result.ETag) throw new Error('无法读取分片 ETag，请检查存储服务跨域配置')
    parts.set(n, { PartNumber: n, ETag: result.ETag })
    completed += body.size
    onProgress(completed / file.size)
  }
  check()
  await (await client()).multipartComplete({ ...params, UploadId: uploadId, Parts: [...parts.values()].sort((a, b) => a.PartNumber - b.PartNumber) })
  check()
}

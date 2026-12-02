// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { uploadFileToCos, type UploadCheckpoint } from './cos'

const transport = vi.hoisted(() => ({ send: vi.fn() }))
vi.mock('cos-js-sdk-v5/lib/request', () => ({ default: (...args: unknown[]) => transport.send(...args) }))

// Exercise the actual installed COS SDK, replacing only HTTP transport. This
// catches protocol/adapter assumptions that a mocked COS class cannot catch.
it('aborts the actual SDK transport and resumes its persisted multipart session', async () => {
  const sent: number[] = []
  const parts = new Map<number, number>()
  const aborts: string[] = []
  let holdSecondPart = true
  transport.send.mockImplementation((options, callback) => {
    const xhr = new EventTarget() as XMLHttpRequest
    xhr.abort = () => { aborts.push(options.action); xhr.dispatchEvent(new Event('loadend')) }
    const response = (body: string, headers: Record<string, string> = {}) => queueMicrotask(() => {
      callback({ statusCode: 200, statusMessage: 'OK', headers, body })
      xhr.dispatchEvent(new Event('loadend'))
    })
    switch (options.action) {
      case 'name/cos:InitiateMultipartUpload':
        response('<InitiateMultipartUploadResult><UploadId>multipart-real-sdk</UploadId></InitiateMultipartUploadResult>')
        break
      case 'name/cos:ListParts':
        expect(options.qs.uploadId).toBe('multipart-real-sdk')
        response(`<ListPartsResult><IsTruncated>false</IsTruncated>${[...parts].map(([n, size]) => `<Part><PartNumber>${n}</PartNumber><ETag>etag-${n}</ETag><Size>${size}</Size></Part>`).join('')}</ListPartsResult>`)
        break
      case 'name/cos:UploadPart': {
        const n = Number(options.qs.partNumber)
        sent.push(n)
        options.onProgress(new ProgressEvent('progress', { loaded: options.body.size / 2, total: options.body.size, lengthComputable: true }))
        // Some browser events cannot report a total; invalid byte counts must
        // not overwrite the last usable progress value.
        options.onProgress({ loaded: NaN, total: 0 })
        if (holdSecondPart && n === 2) break
        parts.set(n, options.body.size)
        response('', { etag: `etag-${n}` })
        break
      }
      case 'name/cos:CompleteMultipartUpload':
        response('<CompleteMultipartUploadResult><ETag>complete</ETag></CompleteMultipartUploadResult>')
        break
      default: throw new Error(`unexpected COS action ${options.action}`)
    }
    return xhr
  })
  const file = new File([new Uint8Array(17 * 1024 * 1024)], 'resume.mp4', { type: 'video/mp4' })
  const credential = { temporarySecretId: 'temporary-id', temporarySecretKey: 'temporary-key', sessionToken: 'token', expiredAt: '2099-01-01T00:00:00Z', region: 'ap-shanghai', bucket: 'test-1250000000' }
  let checkpoint: UploadCheckpoint | undefined
  const saveCheckpoint = async (value: UploadCheckpoint) => { checkpoint = value }
  const controller = new AbortController()
  const progress = vi.fn()
  const first = uploadFileToCos(file, credential, 'test/video.mp4', progress, { saveCheckpoint, signal: controller.signal })
  const rejected = expect(first).rejects.toThrow()
  await vi.waitFor(() => expect(sent).toEqual([1, 2]))
  controller.abort()
  await rejected
  expect(aborts).toEqual(['name/cos:UploadPart'])
  expect(parts.has(1)).toBe(true)
  expect(progress.mock.calls.map(([value]) => value)).toEqual([0, 4 / 17, 8 / 17, 12 / 17])
  holdSecondPart = false
  progress.mockClear()
  await uploadFileToCos(file, credential, 'test/video.mp4', progress, { checkpoint, saveCheckpoint })
  expect(progress.mock.calls.map(([value]) => value)).toEqual([8 / 17, 12 / 17, 16 / 17, 16.5 / 17, 1])
  expect(sent).toEqual([1, 2, 2, 3])
  expect([...parts.keys()]).toEqual([1, 2, 3])
})

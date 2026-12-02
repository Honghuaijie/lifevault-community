import { beforeEach, expect, it, vi } from 'vitest'
import { uploadFileToCos } from './cos'

const sdk = vi.hoisted(() => ({ multipartInit: vi.fn(), multipartListPart: vi.fn(), multipartUpload: vi.fn(), multipartComplete: vi.fn() }))
vi.mock('cos-js-sdk-v5', () => ({ default: class { multipartInit = sdk.multipartInit; multipartListPart = sdk.multipartListPart; multipartUpload = sdk.multipartUpload; multipartComplete = sdk.multipartComplete } }))
const credential = { temporarySecretId: 'id', temporarySecretKey: 'key', sessionToken: 'token', expiredAt: '2099-01-01T00:00:00Z', region: 'region', bucket: 'bucket' }
const file = () => new File([new Uint8Array(17 * 1024 * 1024)], 'video.mp4', { type: 'video/mp4' })
beforeEach(() => {
  vi.resetAllMocks()
  sdk.multipartInit.mockResolvedValue({ UploadId: 'new' })
  sdk.multipartListPart.mockResolvedValue({ Part: [], IsTruncated: 'false' })
  sdk.multipartUpload.mockImplementation(async ({ PartNumber }) => ({ ETag: `etag-${PartNumber}` }))
  sdk.multipartComplete.mockResolvedValue({})
})
it('resumes server-confirmed parts and completes in part order', async () => {
  sdk.multipartListPart.mockResolvedValue({ Part: [{ PartNumber: 1, Size: 8388608, ETag: 'old' }], IsTruncated: 'false' })
  const progress = vi.fn()
  await uploadFileToCos(file(), credential, 'key', progress, { checkpoint: { uploadId: 'old-id', partSize: 8388608 }, saveCheckpoint: vi.fn(), signal: new AbortController().signal })
  expect(sdk.multipartInit).not.toHaveBeenCalled()
  expect(sdk.multipartUpload.mock.calls.map(([p]) => p.PartNumber)).toEqual([2, 3])
  expect(sdk.multipartComplete.mock.calls[0][0].Parts).toEqual([{ PartNumber: 1, ETag: 'old' }, { PartNumber: 2, ETag: 'etag-2' }, { PartNumber: 3, ETag: 'etag-3' }])
  expect(progress.mock.calls[0][0]).toBeCloseTo(8 / 17)
})
it('persists the multipart id before sending file bytes', async () => {
  const save = vi.fn().mockRejectedValue(new Error('disk full'))
  await expect(uploadFileToCos(file(), credential, 'key', vi.fn(), { saveCheckpoint: save })).rejects.toThrow('disk full')
  expect(sdk.multipartUpload).not.toHaveBeenCalled()
})
it('does not send another part after logout', async () => {
  const controller = new AbortController()
  sdk.multipartUpload.mockImplementation(async () => { controller.abort(); return { ETag: 'part' } })
  await expect(uploadFileToCos(file(), credential, 'key', vi.fn(), { saveCheckpoint: vi.fn(), signal: controller.signal })).rejects.toThrow()
  expect(sdk.multipartUpload).toHaveBeenCalledTimes(1)
  expect(sdk.multipartComplete).not.toHaveBeenCalled()
})

it('renews expired credentials before requesting a part list', async () => {
  const refresh = vi.fn().mockResolvedValue(credential)
  await uploadFileToCos(file(), { ...credential, expiredAt: '2020-01-01T00:00:00Z' }, 'key', vi.fn(), { checkpoint: { uploadId: 'old', partSize: 8388608 }, saveCheckpoint: vi.fn(), refreshCredential: refresh })
  expect(refresh).toHaveBeenCalledTimes(1)
  expect(refresh.mock.invocationCallOrder[0]).toBeLessThan(sdk.multipartListPart.mock.invocationCallOrder[0])
})

it('reads all part-list pages and retransmits a mismatched part', async () => {
  sdk.multipartListPart.mockResolvedValueOnce({ Part: [{ PartNumber: 1, Size: 8388608, ETag: 'one' }], IsTruncated: 'true', NextPartNumberMarker: 1 }).mockResolvedValueOnce({ Part: [{ PartNumber: 2, Size: 1, ETag: 'bad' }], IsTruncated: 'false' })
  await uploadFileToCos(file(), credential, 'key', vi.fn(), { checkpoint: { uploadId: 'old', partSize: 8388608 }, saveCheckpoint: vi.fn() })
  expect(sdk.multipartListPart.mock.calls[1][0].PartNumberMarker).toBe('1')
  expect(sdk.multipartUpload.mock.calls.map(([p]) => p.PartNumber)).toEqual([2, 3])
})

it('rejects promptly when logout aborts a request that never responds', async () => {
  const controller = new AbortController()
  sdk.multipartUpload.mockReturnValue(new Promise(() => { }))
  const pending = uploadFileToCos(file(), credential, 'key', vi.fn(), { saveCheckpoint: vi.fn(), signal: controller.signal })
  const result = expect(pending).rejects.toThrow()
  await vi.waitFor(() => expect(sdk.multipartUpload).toHaveBeenCalledTimes(1))
  controller.abort()
  await result
})

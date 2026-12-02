import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { IDBFactory } from 'fake-indexeddb'
import { createPinia, setActivePinia } from 'pinia'
import { watchEffect, nextTick } from 'vue'
import * as mediaApi from '../api/media'
import { uploadFileToCos } from '../utils/cos'
import { fingerprintFile } from '../utils/hash'
import { validateMediaFile } from '../utils/file'
import { useMediaStore } from './media'
import { uploadDB } from '../utils/upload-db'
import { ApiError } from '../types/api'

vi.mock('../api/media', () => ({
  prepareUpload: vi.fn(),
  confirmUpload: vi.fn(),
  getMedia: vi.fn(),
  listMedia: vi.fn(),
  deleteMedia: vi.fn(),
  batchDeleteMedia: vi.fn()
}))
vi.mock('../utils/cos', () => ({ uploadFileToCos: vi.fn() }))
vi.mock('../utils/hash', () => ({ fingerprintFile: vi.fn() }))
vi.mock('../utils/file', () => ({ validateMediaFile: vi.fn() }))

function file(name: string): File {
  return new File(['test bytes'], name, { type: 'image/jpeg' })
}

function credential() {
  return { temporarySecretId: 'id', temporarySecretKey: 'key', sessionToken: 'token', expiredAt: '2026-09-06T10:00:00Z', region: 'region', bucket: 'bucket' }
}

describe('media store', () => {
  afterEach(() => { useMediaStore().reset(); vi.restoreAllMocks(); vi.unstubAllGlobals() })
  beforeEach(async () => {
    vi.stubGlobal('indexedDB', new IDBFactory())
    setActivePinia(createPinia())
    vi.resetAllMocks()
    vi.mocked(validateMediaFile).mockReturnValue({ ok: true, mediaType: 'image' })
    vi.mocked(fingerprintFile).mockResolvedValue('fingerprint')
    vi.mocked(mediaApi.prepareUpload).mockResolvedValue({ uploadId: 'upload', objectKey: 'object', credential: credential() })
    vi.mocked(mediaApi.confirmUpload).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'pending' } as never)
    vi.mocked(mediaApi.getMedia).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'ready' } as never)
    vi.mocked(mediaApi.listMedia).mockResolvedValue([])
    vi.mocked(mediaApi.deleteMedia).mockResolvedValue({ id: 1 } as never)
    vi.mocked(mediaApi.batchDeleteMedia).mockResolvedValue([])
    await useMediaStore().restore(7)
  })

  it('persists skipped duplicate uploads separately from new uploads', async () => {
    vi.mocked(mediaApi.prepareUpload).mockResolvedValue({ duplicate: { mediaId: 1, deleted: false } } as never)
    const store = useMediaStore()
    await store.enqueue(2, [file('duplicate.jpg')])
    expect(store.tasks[0]).toMatchObject({ duplicate: true, mediaId: 1, state: 'ready' })
    expect(uploadFileToCos).not.toHaveBeenCalled()
    expect(mediaApi.confirmUpload).not.toHaveBeenCalled()
    store.reset()
    await store.restore(7)
    expect(store.tasks[0]).toMatchObject({ duplicate: true, mediaId: 1, state: 'ready' })
  })

  it('reactively exposes upload failure after the initial hashing render', async () => {
    const store = useMediaStore()
    let rejectHash!: (error: Error) => void
    vi.mocked(fingerprintFile).mockReturnValue(new Promise((_resolve, reject) => { rejectHash = reject }))
    let displayedState = ''
    let displayedError = ''
    const stop = watchEffect(() => {
      displayedState = store.tasks[0]?.state ?? ''
      displayedError = store.tasks[0]?.error ?? ''
    })
    const pending = store.enqueue(2, [file('photo.jpg')])
    await vi.waitFor(() => expect(displayedState).toBe('hashing'))
    expect(displayedState).toBe('hashing')
    rejectHash(new Error('file read failed'))
    await pending
    await nextTick()
    stop()
    expect(displayedState).toBe('failed')
    expect(displayedError).toBe('file read failed')
  })

  it('accepts at most 100 files', async () => {
    const store = useMediaStore()
    const tasks = await store.enqueue(2, Array.from({ length: 101 }, (_, index) => file(`photo-${index}.jpg`)))

    expect(tasks).toHaveLength(100)
    expect(store.tasks).toHaveLength(100)
  })

  it('keeps at most three tasks in the COS upload section concurrently', async () => {
    const store = useMediaStore()
    let active = 0
    let maximum = 0
    vi.mocked(uploadFileToCos).mockImplementation(async () => {
      active += 1
      maximum = Math.max(maximum, active)
      await Promise.resolve()
      active -= 1
    })

    await store.enqueue(2, Array.from({ length: 8 }, (_, index) => file(`photo-${index}.jpg`)))

    expect(maximum).toBeLessThanOrEqual(3)
  })

  it('restores a failed partial upload with its original session and checkpoint after login', async () => {
    const store = useMediaStore()
    vi.mocked(uploadFileToCos).mockImplementationOnce(async (_file, _credential, _key, _progress, options) => {
      await options.saveCheckpoint({ uploadId: 'cos-partial', partSize: 8388608 })
      throw new Error('connection lost')
    })
    const [task] = await store.enqueue(2, [file('restart.jpg')])
    store.reset()
    setActivePinia(createPinia())
    const restored = useMediaStore()
    await restored.restore(7)
    await vi.waitFor(() => expect(restored.tasks[0]?.state).toBe('ready'))
    expect(restored.tasks[0].id).toBe(task.id)
    expect(mediaApi.prepareUpload).toHaveBeenLastCalledWith(expect.objectContaining({ uploadId: 'upload' }))
    expect(vi.mocked(uploadFileToCos).mock.calls[1][4].checkpoint?.uploadId).toBe('cos-partial')
  })

  it('does not restore another accounts queue', async () => {
    await useMediaStore().enqueue(2, [file('private.jpg')])
    useMediaStore().reset()
    await useMediaStore().restore(8)
    expect(useMediaStore().tasks).toEqual([])
  })

  it('confirms an object already completed on COS without uploading again', async () => {
    vi.mocked(mediaApi.prepareUpload).mockResolvedValue({ uploadId: 'upload', objectKey: 'object', uploaded: true })
    const [task] = await useMediaStore().enqueue(2, [file('complete.jpg')])
    expect(task.state).toBe('ready')
    expect(uploadFileToCos).not.toHaveBeenCalled()
    expect(await uploadDB.file(7, task.id)).toBeUndefined()
  })

  it('keeps a quota failure visible without uploading an unpersisted file', async () => {
    vi.spyOn(uploadDB, 'add').mockRejectedValueOnce(new DOMException('Quota exceeded', 'QuotaExceededError'))
    const [task] = await useMediaStore().enqueue(2, [file('large.jpg')])
    expect(task.state).toBe('failed')
    expect(task.error).toContain('无法保存')
    expect(task.durable).toBe(false)
    expect(uploadFileToCos).not.toHaveBeenCalled()
  })

  it('stops old callbacks and waiting tasks when the account changes', async () => {
    const store = useMediaStore()
    let finish!: () => void
    vi.mocked(uploadFileToCos).mockReturnValue(new Promise(resolve => { finish = resolve }))
    const pending = store.enqueue(2, Array.from({ length: 5 }, (_, i) => file(`${i}.jpg`)))
    await vi.waitFor(() => expect(uploadFileToCos).toHaveBeenCalledTimes(3))
    store.reset()
    await store.restore(8)
    finish()
    await pending
    expect(store.tasks).toEqual([])
    expect(mediaApi.confirmUpload).not.toHaveBeenCalled()
    expect(uploadFileToCos).toHaveBeenCalledTimes(3)
  })

  it('shares the upload limit across multiple batches and retries', async () => {
    let active = 0
    let maximum = 0
    vi.mocked(uploadFileToCos).mockImplementation(async () => {
      active++
      maximum = Math.max(maximum, active)
      await new Promise(resolve => setTimeout(resolve, 10))
      active--
    })
    await Promise.all([useMediaStore().enqueue(2, Array.from({ length: 5 }, (_, i) => file(`a${i}.jpg`))), useMediaStore().enqueue(3, Array.from({ length: 5 }, (_, i) => file(`b${i}.jpg`)))])
    expect(maximum).toBe(3)
    expect(useMediaStore().tasks.every(t => t.state === 'ready')).toBe(true)
  })

  it('restarts an expired session using the persisted file and discards its old checkpoint', async () => {
    vi.mocked(uploadFileToCos).mockRejectedValueOnce(new Error('offline'))
    const store = useMediaStore()
    const [task] = await store.enqueue(2, [file('expired.jpg')])
    vi.mocked(mediaApi.prepareUpload).mockRejectedValueOnce(new ApiError('expired', 404, 404)).mockResolvedValueOnce({ uploadId: 'new', objectKey: 'new-key', credential: credential() })
    await store.retry(task.id)
    expect(task.uploadId).toBe('new')
    expect(task.state).toBe('ready')
    expect(vi.mocked(uploadFileToCos).mock.calls[1][2]).toBe('new-key')
    expect(vi.mocked(uploadFileToCos).mock.calls[1][4].checkpoint).toBeUndefined()
  })

  it('recovers when a completed but unconfirmed session was cleaned up', async () => {
    const store = useMediaStore()
    vi.mocked(mediaApi.confirmUpload).mockRejectedValueOnce(new Error('response lost'))
    const [task] = await store.enqueue(2, [file('old-complete.jpg')])
    expect(task.uploadCompleted).toBe(true)
    vi.mocked(mediaApi.confirmUpload).mockRejectedValueOnce(new ApiError('expired', 404, 404))
    vi.mocked(mediaApi.prepareUpload).mockRejectedValueOnce(new ApiError('expired', 404, 404)).mockResolvedValueOnce({ uploadId: 'renewed', objectKey: 'renewed-key', credential: credential() })
    await store.retry(task.id)
    expect(task.state).toBe('ready')
    expect(task.uploadId).toBe('renewed')
  })

  it('does not occupy upload slots while waiting for covers', async () => {
    vi.mocked(mediaApi.getMedia).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'processing' } as never)
    const pending = useMediaStore().enqueue(2, Array.from({ length: 6 }, (_, i) => file(`${i}.jpg`)))
    await vi.waitFor(() => expect(useMediaStore().tasks.filter(t => t.state === 'processing')).toHaveLength(6))
    useMediaStore().reset()
    await pending
  })

  it('marks one failed task without blocking the remaining tasks', async () => {
    const store = useMediaStore()
    vi.mocked(fingerprintFile)
      .mockRejectedValueOnce(new Error('hash failed'))
      .mockResolvedValue('hash')

    const tasks = await store.enqueue(2, [file('bad.jpg'), file('good.jpg')])

    expect(tasks[0].state).toBe('failed')
    expect(tasks[1].state).toBe('ready')
  })

  it('surfaces fingerprint progress before upload starts', async () => {
    const store = useMediaStore()
    let releaseHash!: () => void
    const hashReady = new Promise<void>((resolve) => { releaseHash = resolve })
    vi.mocked(fingerprintFile).mockImplementation(async (_file, onProgress) => {
      onProgress?.(0.5)
      await hashReady
      return 'hash'
    })

    const tasksPromise = store.enqueue(2, [file('video.mp4')])
    await vi.waitFor(() => expect(store.tasks[0]?.progress).toBe(5))
    releaseHash()
    await tasksPromise
    expect(store.tasks[0].state).toBe('ready')
  })

  it('enters processing after confirmation and later becomes ready', async () => {
    const store = useMediaStore()
    vi.mocked(mediaApi.getMedia).mockResolvedValueOnce({ id: 1, eventId: 2, processingStatus: 'processing' } as never).mockResolvedValueOnce({ id: 1, eventId: 2, processingStatus: 'ready' } as never)

    const tasksPromise = store.enqueue(2, [file('photo.jpg')])
    await vi.waitFor(() => expect(store.tasks[0]?.state).toBe('processing'))
    expect(store.tasks[0].mediaId).toBe(1)
    await tasksPromise
    expect(store.tasks[0].state).toBe('ready')
  })
  it('preserves confirmed media when cover processing fails and does not reupload on retry', async () => {
    const store = useMediaStore()
    store.currentEventId = 2
    vi.mocked(mediaApi.getMedia).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'failed' } as never)
    const [task] = await store.enqueue(2, [file('photo.jpg')])
    expect(task.state).toBe('cover_failed')
    expect(store.items[0].id).toBe(1)
    await store.retry(task.id)
    expect(uploadFileToCos).toHaveBeenCalledTimes(1)
  })

  it('keeps processing status after the polling window expires', async () => {
    vi.useFakeTimers()
    try {
      const store = useMediaStore()
      vi.mocked(mediaApi.getMedia).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'processing' } as never)
      const pending = store.enqueue(2, [file('photo.jpg')])
      await vi.advanceTimersByTimeAsync(120_000)
      const [task] = await pending
      expect(task.state).toBe('processing')
      expect(task.mediaId).toBe(1)
      expect(uploadFileToCos).toHaveBeenCalledTimes(1)
    } finally { vi.useRealTimers() }
  })

  it('retries only confirmation when its response was lost', async () => {
    const store = useMediaStore()
    vi.mocked(mediaApi.confirmUpload).mockRejectedValueOnce(new Error('response lost')).mockResolvedValue({ id: 1, eventId: 2, processingStatus: 'pending' } as never)
    const [task] = await store.enqueue(2, [file('photo.jpg')])
    expect(task.state).toBe('failed')
    await store.retry(task.id)
    expect(task.state).toBe('ready')
    expect(uploadFileToCos).toHaveBeenCalledTimes(1)
    expect(mediaApi.confirmUpload).toHaveBeenNthCalledWith(1, 'upload')
    expect(mediaApi.confirmUpload).toHaveBeenNthCalledWith(2, 'upload')
  })

  it('removes one media item through the single-delete endpoint', async () => {
    const store = useMediaStore()
    vi.mocked(mediaApi.listMedia).mockResolvedValue([
      { id: 1, eventId: 2, processingStatus: 'ready' },
      { id: 2, eventId: 2, processingStatus: 'ready' }
    ] as never)
    await store.loadMedia(2)

    await store.remove(1)

    expect(mediaApi.deleteMedia).toHaveBeenCalledWith(1)
    expect(store.items.map((item) => item.id)).toEqual([2])
  })

  it('removes multiple media items with one batch-delete request', async () => {
    const store = useMediaStore()
    vi.mocked(mediaApi.listMedia).mockResolvedValue([
      { id: 1, eventId: 2, processingStatus: 'ready' },
      { id: 2, eventId: 2, processingStatus: 'ready' }
    ] as never)
    await store.loadMedia(2)

    await store.removeMany([1, 2])

    expect(mediaApi.batchDeleteMedia).toHaveBeenCalledTimes(1)
    expect(mediaApi.batchDeleteMedia).toHaveBeenCalledWith([1, 2])
    expect(mediaApi.deleteMedia).not.toHaveBeenCalled()
    expect(store.items).toEqual([])
  })

})

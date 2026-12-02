import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as mediaApi from '../api/media'
import { uploadFileToCos, type UploadCheckpoint } from '../utils/cos'
import { uploadDB } from '../utils/upload-db'
import { fingerprintFile } from '../utils/hash'
import { validateMediaFile } from '../utils/file'
import { ApiError, type Media, type UploadCredential } from '../types/api'

export type MediaTaskState = 'saving' | 'queued' | 'hashing' | 'authorizing' | 'uploading' | 'confirming' | 'processing' | 'ready' | 'failed' | 'cover_failed'

export interface UploadTask {
  id: string
  eventId: number
  eventName?: string
  file?: File
  mimeType: string
  lastModified: number
  createdAt: number
  fingerprint?: string
  checkpoint?: UploadCheckpoint
  objectKey?: string
  durable?: boolean
  fileName: string
  size: number
  progress: number
  state: MediaTaskState
  error: string
  uploadId?: string
  uploadCompleted?: boolean
  duplicate?: boolean
  mediaId?: number
  media?: Media
}

export const MEDIA_POLL_INTERVAL = 2000
export const MEDIA_POLL_ATTEMPTS = 60

function readableError(reason: unknown): string {
  return reason instanceof Error ? reason.message : '媒体上传失败，请重试'
}

function delay(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const finish = () => { clearTimeout(timer); signal.removeEventListener('abort', finish); resolve() }
    const timer = setTimeout(finish, ms)
    signal.addEventListener('abort', finish, { once: true })
    if (signal.aborted) finish()
  })
}

function percentValue(value: number): number {
  return Math.round((value <= 1 ? value * 100 : value) * 100) / 100
}

export const useMediaStore = defineStore('media', () => {
  let generation = 0
  let ownerId: number | undefined
  let controller = new AbortController()
  let restoration: Promise<void> | undefined
  let refreshTimer: ReturnType<typeof setInterval> | undefined
  const running = new Map<string, Promise<void>>()
  let slots = 0
  const slotWaiters: (() => void)[] = []
  const queueError = ref('')
  const restoring = ref(false)
  const tasks = ref<UploadTask[]>([])
  const items = ref<Media[]>([])
  const loading = ref(false)
  const error = ref('')
  const currentEventId = ref<number | null>(null)
  const urlCache = ref<Record<string, { url: string; expiredAt: number }>>({})
  const activeTasks = computed(() => tasks.value.filter((task) => !['ready', 'failed', 'cover_failed'].includes(task.state)))

  function findTask(id: string): UploadTask | undefined {
    return tasks.value.find((task) => task.id === id)
  }

  function updateTask(task: UploadTask, patch: Partial<UploadTask>): void {
    Object.assign(task, patch)
  }

  async function loadMedia(eventId: number): Promise<void> {
    const currentGeneration = generation
    currentEventId.value = eventId
    loading.value = true
    error.value = ''
    try {
      const loaded = await mediaApi.listMedia(eventId)
      if (generation === currentGeneration && currentEventId.value === eventId) items.value = loaded
    } catch (reason) {
      error.value = readableError(reason)
      throw reason
    } finally {
      loading.value = false
    }
  }

  async function remove(mediaId: number): Promise<void> {
    await mediaApi.deleteMedia(mediaId)
    items.value = items.value.filter((item) => item.id !== mediaId)
    clearUrl(mediaId)
  }

  async function removeMany(mediaIds: number[]): Promise<void> {
    const ids = [...new Set(mediaIds)]
    if (!ids.length) return
    await mediaApi.batchDeleteMedia(ids)
    const deleted = new Set(ids)
    items.value = items.value.filter((item) => !deleted.has(item.id))
    ids.forEach((id) => clearUrl(id))
  }

  async function waitForProcessing(task: UploadTask, mediaId: number, signal: AbortSignal): Promise<Media> {
    for (let attempt = 0;attempt < MEDIA_POLL_ATTEMPTS;attempt += 1) {
      signal.throwIfAborted()
      const media = await mediaApi.getMedia(mediaId)
      signal.throwIfAborted()
      updateTask(task, { media })
      if (media.processingStatus === 'ready') return media
      if (media.processingStatus === 'failed') return media
      if (attempt < MEDIA_POLL_ATTEMPTS - 1) await delay(MEDIA_POLL_INTERVAL, signal)
    }
    return task.media!
  }

  async function acquireSlot(signal: AbortSignal): Promise<() => void> {
    while (slots >= 3) {
      await new Promise<void>(resolve => {
        const wake = () => { signal.removeEventListener('abort', wake); const i = slotWaiters.indexOf(wake); if (i >= 0) slotWaiters.splice(i, 1); resolve() }
        slotWaiters.push(wake)
        signal.addEventListener('abort', wake, { once: true })
        if (signal.aborted) wake()
      })
      signal.throwIfAborted()
    }
    signal.throwIfAborted()
    slots++
    let released = false
    return () => { if (released) return; released = true; slots--; slotWaiters.shift()?.() }
  }

  async function runTask(task: UploadTask): Promise<void> {
    const trackedTask = findTask(task.id)
    if (!trackedTask) return
    // Always mutate the reactive task, including tasks newly created by enqueue.
    task = trackedTask
    const account = ownerId
    if (!account) return
    const signal = controller.signal
    const assertCurrent = (): void => signal.throwIfAborted()
    const save = async () => { assertCurrent(); await uploadDB.save(account, task); assertCurrent() }
    let release: (() => void) | undefined
    let credential: UploadCredential | undefined
    try {
      release = await acquireSlot(signal)
      // Re-read after acquiring the cross-tab lock; another tab may have finished.
      const latest = await uploadDB.get(account, task.id)
      assertCurrent()
      if (latest) Object.assign(task, latest)
      if (task.state === 'ready') return
      const transfer = async () => {
        if (!task.uploadCompleted || !task.uploadId) {
          const blob = await uploadDB.file(account, task.id)
          assertCurrent()
          if (!blob) throw new Error('本地文件缓存不存在，无法自动继续；请重新选择原文件上传')
          const file = new File([blob], task.fileName, { type: task.mimeType, lastModified: task.lastModified })
          const validation = validateMediaFile(file)
          if (!validation.ok) throw new Error(validation.error)

          updateTask(task, { state: 'hashing', error: '' })
          const fingerprint = task.fingerprint || await fingerprintFile(file, (progress) => { if (!signal.aborted) updateTask(task, { progress: Math.min(1, Math.max(0, progress)) * 10 }) })
          assertCurrent()
          task.fingerprint = fingerprint
          updateTask(task, { state: 'authorizing', progress: 10 })
          const input = {
            eventId: task.eventId,
            originalName: task.fileName,
            mimeType: task.mimeType,
            sizeBytes: task.size,
            fingerprint
          }
          let prepared: mediaApi.PrepareUploadData
          try { prepared = await mediaApi.prepareUpload({ ...input, uploadId: task.uploadId }) }
          catch (error) {
            assertCurrent()
            if (!(error instanceof ApiError) || error.status !== 404 || !task.uploadId) throw error
            // An expired/deleted session cannot reuse its old parts. The local file remains.
            updateTask(task, { uploadId: undefined, checkpoint: undefined, objectKey: undefined, uploadCompleted: false })
            await save()
            prepared = await mediaApi.prepareUpload(input)
          }
          assertCurrent()
          if (prepared.duplicate) {
            if (prepared.duplicate.deleted) throw new Error('该文件已在回收站中，请先恢复原素材')
            const existing = await mediaApi.getMedia(prepared.duplicate.mediaId)
            assertCurrent()
            updateTask(task, { duplicate: true, mediaId: existing.id, media: existing, uploadCompleted: true, state: 'processing', progress: 100 })
            await save()
          } else {
            if (!prepared.uploadId || !prepared.objectKey || (!prepared.uploaded && !prepared.credential)) throw new Error('服务器没有返回完整上传凭证')
            if (task.objectKey && task.objectKey !== prepared.objectKey) task.checkpoint = undefined
            updateTask(task, { uploadId: prepared.uploadId, objectKey: prepared.objectKey, state: 'uploading' })
            await save()
            if (!prepared.uploaded) {
              credential = prepared.credential!
              await uploadFileToCos(file, credential, prepared.objectKey, progress => { if (!signal.aborted) updateTask(task, { progress: 10 + percentValue(progress) * 0.85 }) }, {
                checkpoint: task.checkpoint, signal,
                saveCheckpoint: async checkpoint => { assertCurrent(); task.checkpoint = checkpoint; await save() },
                refreshCredential: async () => {
                  assertCurrent()
                  const renewed = await mediaApi.prepareUpload({ ...input, uploadId: task.uploadId })
                  assertCurrent()
                  if (!renewed.credential || renewed.objectKey !== task.objectKey) throw new Error('上传授权已变更，请重试以核对上传状态')
                  return renewed.credential
                }
              })
            }
            assertCurrent()
            task.uploadCompleted = true
            await save()
          }
        }
      }
      if (!task.mediaId) {
        await transfer()
        if (!task.mediaId) {
          updateTask(task, { state: 'confirming', progress: 96 })
          assertCurrent()
          let media: Media
          try {
            media = await mediaApi.confirmUpload(task.uploadId!)
          } catch (reason) {
            assertCurrent()
            if (!(reason instanceof ApiError) || ![404, 409].includes(reason.status)) throw reason
            // The session or completed object may have been cleaned up while offline.
            // Keep the old ID for prepareUpload to reconcile before starting a new one.
            task.uploadCompleted = false
            await save()
            await transfer()
            assertCurrent()
            media = task.media || await mediaApi.confirmUpload(task.uploadId!)
          }
          assertCurrent()
          updateTask(task, { state: 'processing', progress: 100, mediaId: media.id, media })
          await save()
        }
      }
      await uploadDB.releaseFile(account, task.id)
      assertCurrent()
      release(); release = undefined
      if (currentEventId.value === task.eventId && task.media) items.value = [...items.value.filter((item) => item.id !== task.mediaId), task.media]
      const processed = await waitForProcessing(task, task.mediaId!, signal)
      assertCurrent()
      updateTask(task, { state: processed.processingStatus === 'ready' ? 'ready' : processed.processingStatus === 'failed' ? 'cover_failed' : 'processing', progress: 100, media: processed, error: processed.processingStatus === 'failed' ? '已上传，封面生成失败' : '' })
      if (currentEventId.value === task.eventId) items.value = [...items.value.filter((item) => item.id !== processed.id), processed]
      await save()
    } catch (reason) {
      if (signal.aborted) return
      updateTask(task, { state: task.mediaId ? 'processing' : 'failed', error: readableError(reason) })
      try { await save() } catch { queueError.value = '上传队列保存失败，请检查浏览器存储空间后重试' }
    } finally {
      release?.()
      credential = undefined
    }
  }

  async function runWithConcurrency(queue: UploadTask[]): Promise<void> {
    await Promise.all(queue.map(schedule))
  }

  function schedule(task: UploadTask): Promise<void> {
    if (running.has(task.id)) return running.get(task.id)!
    if (!ownerId || !task.durable) return Promise.resolve()
    const account = ownerId
    const signal = controller.signal
    const run = async () => {
      if (globalThis.navigator?.locks) {
        await navigator.locks.request(`lifevault-upload:${account}:${task.id}`, { mode: 'exclusive', ifAvailable: true }, async lock => {
          if (signal.aborted) return
          if (lock) await runTask(task)
          else {
            const latest = await uploadDB.get(account, task.id)
            if (latest && !signal.aborted) Object.assign(task, latest)
          }
        })
      } else await runTask(task)
    }
    const pending = run().catch(reason => { if (!signal.aborted) queueError.value = readableError(reason) }).finally(() => { if (running.get(task.id) === pending) running.delete(task.id) })
    running.set(task.id, pending)
    return pending
  }

  function restore(account: number): Promise<void> {
    if (ownerId === account) return restoration || Promise.resolve()
    reset()
    ownerId = account
    const signal = controller.signal
    restoring.value = true
    const pending = (async () => {
      try {
        const saved = await uploadDB.list(account)
        if (signal.aborted) return
        tasks.value = saved.sort((a, b) => a.createdAt - b.createdAt)
        void runWithConcurrency(tasks.value.filter(t => t.state !== 'ready'))
        refreshTimer = setInterval(() => {
          if (signal.aborted) return
          void runWithConcurrency(tasks.value.filter(t => !['saving', 'ready', 'failed', 'cover_failed'].includes(t.state)))
        }, 10_000)
      } catch (reason) { if (!signal.aborted) queueError.value = readableError(reason) }
      finally { if (!signal.aborted) restoring.value = false }
    })()
    restoration = pending
    return pending
  }

  async function enqueue(eventId: number, files: File[], eventName?: string): Promise<UploadTask[]> {
    if (restoration) await restoration
    if (!ownerId) throw new Error('请先登录后上传')
    const account = ownerId
    const signal = controller.signal
    // Persistence is best effort at browser level; quota/write failures remain explicit.
    void globalThis.navigator?.storage?.persist?.().catch(() => false)
    const accepted = files.slice(0, 100)
    const created = accepted.map((file) => ({
      id: crypto.randomUUID(),
      eventId,
      eventName,
      mimeType: file.type,
      lastModified: file.lastModified,
      createdAt: Date.now(),
      durable: false,
      fileName: file.name,
      size: file.size,
      progress: 0,
      state: 'saving' as MediaTaskState,
      error: ''
    }))
    tasks.value.push(...created)
    const tracked = created.map(t => findTask(t.id)!)
    for (let i = 0;i < tracked.length;i++) {
      const task = tracked[i]
      if (signal.aborted) break
      try {
        const validation = validateMediaFile(accepted[i])
        if (!validation.ok) throw new Error(validation.error)
        // Atomic file + task write: a queued task always has recoverable bytes.
        await uploadDB.add(account, { ...task, state: 'queued', durable: true }, accepted[i])
        if (signal.aborted) break
        updateTask(task, { state: 'queued', durable: true })
        void schedule(task)
      } catch (reason) {
        if (signal.aborted) break
        updateTask(task, { state: 'failed', error: `无法保存待上传文件：${readableError(reason)}。请检查浏览器剩余空间并重新选择文件。` })
      }
    }
    await Promise.all(tracked.map(t => running.get(t.id)))
    return tracked
  }

  async function retry(taskId: string): Promise<void> {
    const task = findTask(taskId)
    if (!task || task.mediaId) return
    if (!task.durable) return
    updateTask(task, { state: 'queued', error: '' })
    await schedule(task)
  }

  async function getPreviewFile(taskId: string): Promise<Blob | undefined> {
    const account = ownerId
    const currentGeneration = generation
    if (account === undefined || !findTask(taskId)) return
    const file = await uploadDB.file(account, taskId)
    if (generation === currentGeneration) return file
  }

  async function getUrl(mediaId: number, usage: string): Promise<string> {
    const key = `${mediaId}:${usage}`
    const cached = urlCache.value[key]
    if (cached && cached.expiredAt > Date.now() + 30_000) return cached.url
    const currentGeneration = generation
    const result = await mediaApi.createMediaUrl(mediaId, usage)
    if (generation !== currentGeneration) throw new Error('会话已切换')
    urlCache.value[key] = { url: result.url, expiredAt: new Date(result.expiredAt).getTime() }
    return result.url
  }

  function clearUrl(mediaId: number, usage?: string): void {
    if (usage) delete urlCache.value[`${mediaId}:${usage}`]
    else Object.keys(urlCache.value).filter((key) => key.startsWith(`${mediaId}:`)).forEach((key) => delete urlCache.value[key])
  }

  function reset(): void {
    generation += 1
    controller.abort()
    controller = new AbortController()
    clearInterval(refreshTimer)
    refreshTimer = undefined
    ownerId = undefined
    restoration = undefined
    running.clear()
    restoring.value = false
    queueError.value = ''
    tasks.value = []
    items.value = []
    urlCache.value = {}
    currentEventId.value = null
  }

  function clearTasks(eventId?: number): void {
    if (eventId === undefined) tasks.value = []
    else tasks.value = tasks.value.filter((task) => task.eventId !== eventId)
  }

  return { tasks, items, loading, error, queueError, restoring, currentEventId, activeTasks, restore, loadMedia, remove, removeMany, enqueue, retry, getPreviewFile, getUrl, clearUrl, clearTasks, reset }
})

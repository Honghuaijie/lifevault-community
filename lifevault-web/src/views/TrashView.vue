<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { listEvents } from '../api/events'
import { createMediaUrl, listMedia } from '../api/media'
import { listDeletedEvents, listDeletedMedia, permanentlyDeleteEvent, permanentlyDeleteMedia, restoreEvent, restoreMedia } from '../api/trash'
import { listPlans } from '../api/plans'
import type { DeletedEvent, DeletedMedia, Media } from '../types/api'
import AsyncState from '../components/AsyncState.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import MediaViewer from '../components/MediaViewer.vue'

const events = ref<DeletedEvent[]>([])
const media = ref<DeletedMedia[]>([])
type TrashMedia = Media | DeletedMedia
const eventMediaItems = ref<Record<number, TrashMedia[]>>({})
const expandedEventId = ref<number | null>(null)
const eventMediaLoading = ref<Record<number, boolean>>({})
const eventMediaErrors = ref<Record<number, string>>({})
const eventMediaUrls = ref<Record<number, string>>({})
const eventNames = ref<Record<number, string>>({})
const selectedMedia = ref<TrashMedia | null>(null)
const selectedMediaUrl = ref('')
const selectedMediaIndex = ref(-1)
const selectedMediaEventId = ref<number | null>(null)
let mediaUrlRequest = 0
const loading = ref(false)
const error = ref('')
const message = ref('')
type Confirmation = { kind: 'event'; item: DeletedEvent } | { kind: 'media'; item: DeletedMedia }
const pendingConfirmation = ref<Confirmation | null>(null)
const confirmationOpen = ref(false)
const confirmationTitle = computed(() => pendingConfirmation.value?.kind === 'event' ? `永久删除事件“${pendingConfirmation.value.item.name}”` : `永久删除“${pendingConfirmation.value?.item.originalName || ''}”`)
const deletedEventIds = computed(() => new Set(events.value.map((event) => event.id)))

onMounted(() => void load())

function formatDate(value: string): string {
  if (!value) return '未知时间'
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

function uniqueMedia(items: TrashMedia[]): TrashMedia[] {
  return items.filter((item, index, all) => all.findIndex((candidate) => candidate.id === item.id) === index)
}

function eventMedia(eventId: number): TrashMedia[] {
  return eventMediaItems.value[eventId] || []
}

async function loadMediaUrls(items: TrashMedia[]): Promise<void> {
  await Promise.all(items.filter((item) => item.processingStatus === 'ready').map(async (item) => {
    if (eventMediaUrls.value[item.id]) return
    try {
      const result = await createMediaUrl(item.id, item.mediaType === 'video' ? 'cover' : 'thumbnail')
      eventMediaUrls.value = { ...eventMediaUrls.value, [item.id]: result.url }
    } catch {
      // The item remains visible and can still be opened from its original file.
    }
  }))
}

async function loadEventMedia(eventId: number): Promise<void> {
  eventMediaLoading.value = { ...eventMediaLoading.value, [eventId]: true }
  eventMediaErrors.value = { ...eventMediaErrors.value, [eventId]: '' }
  try {
    const [activeResult, deletedResult] = await Promise.allSettled([listMedia(eventId), listDeletedMedia(eventId)])
    const active = activeResult.status === 'fulfilled' ? activeResult.value : []
    const deleted = deletedResult.status === 'fulfilled' ? deletedResult.value : []
    if (activeResult.status === 'rejected' && deletedResult.status === 'rejected') throw activeResult.reason
    const items = uniqueMedia([...active, ...deleted])
    eventMediaItems.value = { ...eventMediaItems.value, [eventId]: items }
    await loadMediaUrls(items)
  } catch (reason) {
    eventMediaErrors.value = { ...eventMediaErrors.value, [eventId]: reason instanceof Error ? reason.message : '媒体加载失败，请重试' }
  } finally {
    eventMediaLoading.value = { ...eventMediaLoading.value, [eventId]: false }
  }
}

async function toggleEventMedia(item: DeletedEvent): Promise<void> {
  if (expandedEventId.value === item.id) {
    expandedEventId.value = null
    return
  }
  expandedEventId.value = item.id
  if (eventMediaItems.value[item.id]) {
    await loadMediaUrls(eventMediaItems.value[item.id])
    return
  }
  await loadEventMedia(item.id)
}

async function openEventMedia(eventId: number, item: TrashMedia): Promise<void> {
  const items = eventMedia(eventId)
  const index = items.findIndex((candidate) => candidate.id === item.id)
  if (index < 0) return
  selectedMediaEventId.value = eventId
  selectedMediaIndex.value = index
  selectedMedia.value = item
  selectedMediaUrl.value = ''
  const request = ++mediaUrlRequest
  try {
    const result = await createMediaUrl(item.id, 'original')
    if (request === mediaUrlRequest && selectedMedia.value?.id === item.id) selectedMediaUrl.value = result.url
  } catch {
    if (request === mediaUrlRequest) selectedMediaUrl.value = ''
  }
}

async function openDeletedMedia(item: DeletedMedia): Promise<void> {
  selectedMediaEventId.value = null
  selectedMediaIndex.value = 0
  selectedMedia.value = item
  selectedMediaUrl.value = ''
  const request = ++mediaUrlRequest
  try {
    const result = await createMediaUrl(item.id, 'original')
    if (request === mediaUrlRequest && selectedMedia.value?.id === item.id) selectedMediaUrl.value = result.url
  } catch {
    if (request === mediaUrlRequest) selectedMediaUrl.value = ''
  }
}

function closeEventMedia(): void {
  selectedMedia.value = null
  selectedMediaUrl.value = ''
  selectedMediaEventId.value = null
  selectedMediaIndex.value = -1
  mediaUrlRequest += 1
}

async function reloadSelectedMedia(): Promise<void> {
  if (!selectedMedia.value) return
  if (selectedMediaEventId.value === null) {
    await openDeletedMedia(selectedMedia.value as DeletedMedia)
    return
  }
  delete eventMediaUrls.value[selectedMedia.value.id]
  await openEventMedia(selectedMediaEventId.value, selectedMedia.value)
}

async function moveSelectedMedia(delta: number): Promise<void> {
  if (selectedMediaEventId.value === null) return
  const items = eventMedia(selectedMediaEventId.value)
  if (!items.length) return
  const nextIndex = (selectedMediaIndex.value + delta + items.length) % items.length
  await openEventMedia(selectedMediaEventId.value, items[nextIndex])
}

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const deletedEvents = await listDeletedEvents()
    events.value = deletedEvents
    const plans = await listPlans()
    const eventIds = new Set<number>(deletedEvents.map((event) => event.id))
    const activeEvents = await Promise.all(plans.map((plan) => listEvents(plan.id).catch(() => [])))
    activeEvents.flat().forEach((event) => eventIds.add(event.id))
    const names: Record<number, string> = {}
    deletedEvents.forEach((event) => { names[event.id] = event.name })
    activeEvents.flat().forEach((event) => { names[event.id] = event.name })
    eventNames.value = names
    const eventIdList = Array.from(eventIds)
    const deletedMedia = await Promise.all(eventIdList.map((eventId) => listDeletedMedia(eventId).catch(() => [])))
    media.value = deletedMedia.flat().filter((item, index, all) => all.findIndex((candidate) => candidate.id === item.id) === index)
    await loadMediaUrls(media.value)
    deletedEvents.forEach((event) => {
      const items = deletedMedia[eventIdList.indexOf(event.id)]
      if (items?.length) eventMediaItems.value = { ...eventMediaItems.value, [event.id]: items }
    })
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '回收站加载失败，请重试'
  } finally {
    loading.value = false
  }
}

function eventName(eventId: number): string {
  return eventNames.value[eventId] || `事件 #${eventId}`
}

function isMediaRestoreBlocked(item: DeletedMedia): boolean {
  return deletedEventIds.value.has(item.eventId)
}

async function restoreDeletedEvent(item: DeletedEvent): Promise<void> {
  try {
    await restoreEvent(item.id)
    message.value = '事件已恢复'
    await load()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '事件恢复失败，请重试'
  }
}

function askPermanentlyDeleteEvent(item: DeletedEvent): void {
  pendingConfirmation.value = { kind: 'event', item }
  confirmationOpen.value = true
}

function askPermanentlyDeleteMedia(item: DeletedMedia): void {
  pendingConfirmation.value = { kind: 'media', item }
  confirmationOpen.value = true
}

function cancelPermanentDelete(): void {
  pendingConfirmation.value = null
}

async function permanentlyDeletePending(): Promise<void> {
  const pending = pendingConfirmation.value
  pendingConfirmation.value = null
  confirmationOpen.value = false
  if (!pending) return
  try {
    if (pending.kind === 'event') await permanentlyDeleteEvent(pending.item.id)
    else await permanentlyDeleteMedia(pending.item.id)
    message.value = pending.kind === 'event' ? '事件已永久删除' : '媒体已永久删除'
    await load()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : pending.kind === 'event' ? '事件永久删除失败，请先处理其中的媒体' : '媒体永久删除失败，请重试'
  }
}

async function restoreDeletedMedia(item: DeletedMedia): Promise<void> {
  try {
    await restoreMedia(item.id)
    message.value = '媒体已恢复'
    await load()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '媒体恢复失败，请重试'
  }
}

</script>

<template>
  <div>
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <p class="text-sm font-medium text-blue-700">数据管理</p>
        <h1 class="mt-1 text-3xl font-semibold text-slate-900">回收站</h1>
        <p class="mt-2 text-sm text-slate-500">删除内容会保留 30 天，之后由服务端自动清理。</p>
      </div>
      <button class="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-medium text-slate-700 hover:bg-white" type="button" @click="load">刷新</button>
    </header>
    <p v-if="message" class="mt-5 rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700" role="status">{{ message }}</p>
    <p v-if="error" class="mt-5 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700" role="alert">{{ error }} <button class="ml-2 font-medium underline" type="button" @click="load">重试</button></p>
    <section class="mt-8">
      <h2 class="text-xl font-semibold text-slate-900">已删除事件</h2>
      <AsyncState v-if="loading" class="mt-4" state="loading"><template #loading>正在加载回收站…</template></AsyncState>
      <AsyncState v-else-if="!events.length" class="mt-4" state="empty">暂无已删除事件。</AsyncState>
      <div v-else class="mt-4 space-y-3">
        <article v-for="item in events" :key="item.id" class="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div class="min-w-0">
              <h3 class="font-semibold text-slate-900">{{ item.name }}</h3>
              <p class="mt-1 text-sm text-slate-500">删除于 {{ formatDate(item.deletedAt) }} · 保留至 {{ formatDate(item.purgeAt) }}</p>
              <button class="mt-3 text-sm font-medium text-blue-700 hover:underline" type="button" @click="toggleEventMedia(item)">{{ expandedEventId === item.id ? '收起媒体' : '查看媒体' }}</button>
            </div>
            <div class="flex gap-3 text-sm"><button class="font-medium text-blue-700 hover:underline" type="button" @click="restoreDeletedEvent(item)">恢复</button><button class="font-medium text-red-700 hover:underline" type="button" @click="askPermanentlyDeleteEvent(item)">永久删除</button></div>
          </div>
          <div v-if="expandedEventId === item.id" class="mt-4 border-t border-slate-100 pt-4">
            <p v-if="eventMediaLoading[item.id]" class="text-sm text-slate-500">正在加载媒体…</p>
            <p v-else-if="eventMediaErrors[item.id]" class="text-sm text-red-700" role="alert">{{ eventMediaErrors[item.id] }}</p>
            <p v-else-if="!eventMedia(item.id).length" class="text-sm text-slate-500">该事件没有媒体。</p>
            <div v-else class="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <button v-for="mediaItem in eventMedia(item.id)" :key="mediaItem.id" class="overflow-hidden rounded-xl border border-slate-200 bg-slate-50 text-left" type="button" @click="openEventMedia(item.id, mediaItem)">
                <div class="aspect-square">
                  <img v-if="eventMediaUrls[mediaItem.id]" class="h-full w-full object-cover" :src="eventMediaUrls[mediaItem.id]" :alt="mediaItem.originalName" />
                  <div v-else class="flex h-full items-center justify-center px-2 text-center text-xs text-slate-500">{{ mediaItem.mediaType === 'video' ? '视频' : '图片' }}</div>
                </div>
                <p class="truncate px-2 py-2 text-xs text-slate-700">{{ mediaItem.originalName }}</p>
              </button>
            </div>
          </div>
        </article>
      </div>
    </section>

    <section class="mt-8">
      <h2 class="text-xl font-semibold text-slate-900">已删除媒体</h2>
      <AsyncState v-if="loading" class="mt-4" state="loading"><template #loading>正在加载媒体回收站…</template></AsyncState>
      <AsyncState v-else-if="!media.length" class="mt-4" state="empty">暂无已删除媒体。</AsyncState>
      <div v-else class="mt-4 space-y-3">
        <article v-for="item in media" :key="item.id" class="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="flex min-w-0 items-center gap-3">
            <button class="h-16 w-16 shrink-0 overflow-hidden rounded-xl border border-slate-200 bg-slate-50" type="button" :aria-label="`预览媒体 ${item.originalName}`" @click="openDeletedMedia(item)">
              <img v-if="eventMediaUrls[item.id]" class="h-full w-full object-cover" :src="eventMediaUrls[item.id]" :alt="item.originalName" />
              <span v-else class="flex h-full items-center justify-center px-1 text-center text-xs text-slate-500">{{ item.mediaType === 'video' ? '视频' : '图片' }}</span>
            </button>
            <div class="min-w-0">
              <h3 class="truncate font-semibold text-slate-900">{{ item.originalName }}</h3>
              <p class="mt-1 text-sm text-slate-500">所属事件：{{ eventName(item.eventId) }}</p>
              <p class="mt-1 text-sm text-slate-500">删除于 {{ formatDate(item.deletedAt) }} · 保留至 {{ formatDate(item.purgeAt) }}</p>
            </div>
          </div>
          <div class="flex shrink-0 gap-3 text-sm">
            <button class="font-medium text-blue-700 hover:underline disabled:cursor-not-allowed disabled:text-slate-400 disabled:no-underline" type="button" :disabled="isMediaRestoreBlocked(item)" :title="isMediaRestoreBlocked(item) ? '请先恢复所属事件' : undefined" @click="restoreDeletedMedia(item)">恢复</button>
            <button class="font-medium text-red-700 hover:underline" type="button" @click="askPermanentlyDeleteMedia(item)">永久删除</button>
          </div>
          <p v-if="isMediaRestoreBlocked(item)" class="basis-full text-right text-xs text-amber-700">请先恢复所属事件，再恢复媒体</p>
        </article>
      </div>
    </section>
    <MediaViewer v-if="selectedMedia && selectedMediaUrl" :media="selectedMedia" :url="selectedMediaUrl" :poster="selectedMedia ? eventMediaUrls[selectedMedia.id] : undefined" :index="selectedMediaIndex" :total="selectedMediaEventId === null ? 1 : eventMedia(selectedMediaEventId).length" @close="closeEventMedia" @previous="moveSelectedMedia(-1)" @next="moveSelectedMedia(1)" @reload="reloadSelectedMedia" />
    <ConfirmDialog v-model="confirmationOpen" :title="confirmationTitle" message="此操作会同时删除云端对象，且无法恢复。确认继续吗？" confirm-text="永久删除" danger @confirm="permanentlyDeletePending" @cancel="cancelPermanentDelete" />
  </div>
</template>

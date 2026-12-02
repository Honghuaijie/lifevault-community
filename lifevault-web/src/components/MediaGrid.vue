<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useMediaStore } from '../stores/media'
import type { Media } from '../types/api'
import MediaViewer from './MediaViewer.vue'
import AsyncState from './AsyncState.vue'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps<{ eventId: number }>()
const media = useMediaStore()
const thumbnailUrls = ref<Record<number, string>>({})
const selected = ref<Media | null>(null)
const selectedUrl = ref('')
const selectedIndex = ref(-1)
const selectedIds = ref<number[]>([])
const pendingDeleteIds = ref<number[]>([])
const deleteDialogOpen = ref(false)
const deleteError = ref('')
const deleting = ref(false)
const PROCESSING_POLL_INTERVAL = 2000

// Listed media have completed upload confirmation; originals are available before covers.
const viewableItems = computed(() => media.items)
let mounted = true
const refreshed = new Set<number>()
let processingPollTimer: ReturnType<typeof window.setInterval> | undefined
let loadingEvent: number | null = null
let selectionRequest = 0
const refreshedThumbnails = new Set<number>()

onMounted(() => void load())
onUnmounted(() => { mounted = false; stopProcessingPolling() })
watch(() => props.eventId, () => { selected.value = null; selectedIds.value = []; thumbnailUrls.value = {}; stopProcessingPolling(); void load() })
watch(() => media.items, () => void loadThumbnails(), { deep: true })
watch(() => media.items.map((item) => item.id), (ids) => {
  const available = new Set(ids)
  selectedIds.value = selectedIds.value.filter((id) => available.has(id))
}, { deep: true })

async function load(): Promise<void> {
  const eventId = props.eventId
  if (loadingEvent === eventId) return
  loadingEvent = eventId
  try {
    await media.loadMedia(eventId).catch(() => undefined)
    if (mounted && eventId === props.eventId) await loadThumbnails()
  } finally {
    if (loadingEvent === eventId) loadingEvent = null
    if (mounted && eventId === props.eventId) syncProcessingPolling()
  }
}

function hasProcessingItems(): boolean {
  return media.items.some((item) => item.processingStatus === 'pending' || item.processingStatus === 'processing')
}

function syncProcessingPolling(): void {
  if (mounted && hasProcessingItems()) {
    if (!processingPollTimer) processingPollTimer = window.setInterval(() => { if (document.visibilityState !== 'hidden') void load() }, PROCESSING_POLL_INTERVAL)
    return
  }
  stopProcessingPolling()
}

function stopProcessingPolling(): void {
  if (!processingPollTimer) return
  window.clearInterval(processingPollTimer)
  processingPollTimer = undefined
}

async function loadThumbnails(): Promise<void> {
  await Promise.all(media.items.filter((item) => item.processingStatus === 'ready').map(async (item) => {
    if (thumbnailUrls.value[item.id]) return
    try {
      thumbnailUrls.value[item.id] = await media.getUrl(item.id, item.mediaType === 'video' ? 'cover' : 'thumbnail')
    } catch {
      // The card remains available and can be retried from the viewer.
    }
  }))
}

async function open(item: Media): Promise<void> {
  const index = viewableItems.value.findIndex((candidate) => candidate.id === item.id)
  if (index < 0) return
  selected.value = item
  selectedIndex.value = index
  await loadSelectedUrl()
}

async function loadSelectedUrl(): Promise<void> {
  if (!selected.value) return
  const id = selected.value.id
  const request = ++selectionRequest
  selectedUrl.value = ''
  try {
    const url = await media.getUrl(id, 'original')
    if (mounted && request === selectionRequest && selected.value?.id === id) selectedUrl.value = url
  } catch {
    if (request === selectionRequest) selectedUrl.value = ''
  }
}

async function reloadSelected(): Promise<void> {
  if (!selected.value || refreshed.has(selected.value.id)) return
  refreshed.add(selected.value.id)
  media.clearUrl(selected.value.id, 'original')
  await loadSelectedUrl()
}

async function moveSelection(delta: number): Promise<void> {
  const nextIndex = (selectedIndex.value + delta + viewableItems.value.length) % viewableItems.value.length
  selectedIndex.value = nextIndex
  selected.value = viewableItems.value[nextIndex]
  await loadSelectedUrl()
}

async function reloadThumbnail(item: Media): Promise<void> {
  if (refreshedThumbnails.has(item.id)) return
  refreshedThumbnails.add(item.id)
  media.clearUrl(item.id, item.mediaType === 'video' ? 'cover' : 'thumbnail')
  delete thumbnailUrls.value[item.id]
  await loadThumbnails()
}

function stateLabel(item: Media): string {
  if (item.processingStatus === 'failed') return '封面生成失败'
  if (item.processingStatus !== 'ready') return '封面处理中'
  return item.mediaType === 'video' ? '视频' : '图片'
}

function toggleSelected(id: number, checked: boolean): void {
  if (checked) {
    if (!selectedIds.value.includes(id)) selectedIds.value = [...selectedIds.value, id]
    return
  }
  selectedIds.value = selectedIds.value.filter((selectedId) => selectedId !== id)
}

function toggleAll(): void {
  if (selectedIds.value.length === viewableItems.value.length) {
    selectedIds.value = []
    return
  }
  selectedIds.value = viewableItems.value.map((item) => item.id)
}

function askDelete(ids: number[]): void {
  const unique = [...new Set(ids)]
  if (!unique.length) return
  deleteError.value = ''
  pendingDeleteIds.value = unique
  deleteDialogOpen.value = true
}

function cancelDelete(): void {
  pendingDeleteIds.value = []
}

async function deletePending(): Promise<void> {
  const ids = pendingDeleteIds.value
  pendingDeleteIds.value = []
  deleteDialogOpen.value = false
  if (!ids.length) return
  deleting.value = true
  deleteError.value = ''
  try {
    if (ids.length === 1) await media.remove(ids[0])
    else await media.removeMany(ids)
    selectedIds.value = selectedIds.value.filter((id) => !ids.includes(id))
    if (selected.value && ids.includes(selected.value.id)) {
      selected.value = null
      selectedIndex.value = -1
    }
    ids.forEach((id) => { delete thumbnailUrls.value[id] })
  } catch (reason) {
    deleteError.value = reason instanceof Error ? reason.message : '删除影像失败，请重试'
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <section class="mt-5 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex items-center justify-between gap-4">
      <div>
        <h2 class="text-xl font-semibold text-slate-900">影像</h2>
        <p class="mt-1 text-sm text-slate-500">{{ media.items.length }} 项，按上传顺序排列。</p>
      </div>
      <div class="flex items-center gap-3 text-sm">
        <button v-if="media.items.length" class="text-slate-600 hover:underline" type="button" @click="toggleAll">{{ selectedIds.length === media.items.length ? '取消全选' : '全选' }}</button>
        <button class="text-slate-600 hover:underline" type="button" @click="load">刷新</button>
      </div>
    </div>
    <div v-if="media.items.length" class="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg bg-slate-50 px-3 py-2 text-sm">
      <span class="text-slate-600">已选择 {{ selectedIds.length }} 项</span>
      <button data-testid="delete-selected" class="font-medium text-red-700 hover:underline disabled:cursor-not-allowed disabled:text-slate-400" type="button" :disabled="!selectedIds.length || deleting" @click="askDelete(selectedIds)">删除所选</button>
    </div>
    <p v-if="deleteError" class="mt-4 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700" role="alert">{{ deleteError }}</p>
    <AsyncState v-if="media.error && !media.items.length" class="mt-6" state="error" :error="media.error" @retry="load" />
    <AsyncState v-else-if="media.loading && !media.items.length" class="mt-6" state="loading"><template #loading>正在加载影像…</template></AsyncState>
    <AsyncState v-else-if="!media.items.length" class="mt-6" state="empty">还没有影像，选择图片或视频开始上传。</AsyncState>
    <div v-else class="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
      <div v-for="item in media.items" :key="item.id" class="group relative aspect-square overflow-hidden rounded-xl bg-slate-100">
        <button class="absolute inset-0 h-full w-full text-left" type="button" @click="open(item)">
          <img v-if="item.processingStatus === 'ready' && thumbnailUrls[item.id]" class="h-full w-full object-cover transition group-hover:scale-105" :src="thumbnailUrls[item.id]" :alt="item.originalName" @error="reloadThumbnail(item)" />
          <div v-if="item.processingStatus !== 'ready' || !thumbnailUrls[item.id]" class="absolute inset-0 flex flex-col items-center justify-center gap-2 p-3 text-center text-sm text-slate-500">
            <span class="rounded-full bg-white/80 px-2 py-1 text-xs">{{ stateLabel(item) }}</span>
            <span class="max-w-full truncate">{{ item.originalName }}</span>
          </div>
        </button>
        <label class="absolute left-2 top-2 flex cursor-pointer items-center rounded-md bg-white/90 p-1.5 shadow-sm" :aria-label="`选择${item.originalName}`">
          <input class="h-4 w-4 accent-blue-600" type="checkbox" :checked="selectedIds.includes(item.id)" @click.stop @change="toggleSelected(item.id, ($event.target as HTMLInputElement).checked)" />
        </label>
        <button class="absolute right-2 top-2 rounded-md bg-white/90 px-2 py-1 text-sm font-medium text-red-700 opacity-100 shadow-sm transition sm:opacity-0 sm:group-hover:opacity-100 sm:focus:opacity-100" type="button" :aria-label="`删除 ${item.originalName}`" :disabled="deleting" @click.stop="askDelete([item.id])">删除</button>
      </div>
    </div>
    <MediaViewer v-if="selected && selectedUrl" :media="selected" :url="selectedUrl" :poster="thumbnailUrls[selected.id]" :index="selectedIndex" :total="viewableItems.length" @close="selected = null" @previous="moveSelection(-1)" @next="moveSelection(1)" @reload="reloadSelected" />
    <ConfirmDialog
      v-model="deleteDialogOpen"
      :title="pendingDeleteIds.length > 1 ? `删除 ${pendingDeleteIds.length} 项影像` : '删除影像'"
      :message="pendingDeleteIds.length > 1 ? `确认将选中的 ${pendingDeleteIds.length} 项影像移入回收站吗？` : '确认将这项影像移入回收站吗？'"
      confirm-text="移入回收站"
      danger
      @confirm="deletePending"
      @cancel="cancelDelete"
    />
  </section>
</template>

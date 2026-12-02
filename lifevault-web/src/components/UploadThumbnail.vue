<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useMediaStore, type UploadTask } from '../stores/media'

const props = defineProps<{ task: UploadTask }>()
const media = useMediaStore()
const video = computed(() => props.task.mimeType?.startsWith('video/') || props.task.media?.mediaType === 'video')
const source = ref('')
const localVideo = ref(false)
let blobUrl = ''
let request = 0
function release(): void {
  if (blobUrl) URL.revokeObjectURL(blobUrl)
  blobUrl = ''
}
function failed(): void { source.value = ''; release() }
function seek(event: Event): void {
  const element = event.target as HTMLVideoElement
  if (Number.isFinite(element.duration) && element.duration > 0) element.currentTime = Math.min(0.1, element.duration / 2)
}
watch(() => [props.task.id, props.task.durable, props.task.mediaId, props.task.state], async (_value, previous) => {
  const token = ++request
  if (previous && previous[0] !== props.task.id) { source.value = ''; release() }
  const task = props.task
  try {
    if (task.mediaId && task.state === 'ready') {
      const url = await media.getUrl(task.mediaId, video.value ? 'cover' : 'thumbnail')
      if (token !== request) return
      release()
      localVideo.value = false
      source.value = url
    } else if (!source.value && task.durable) {
      const file = await media.getPreviewFile(task.id)
      if (token !== request || !file) return
      blobUrl = URL.createObjectURL(file)
      localVideo.value = !!video.value
      source.value = blobUrl
    }
  } catch { /* Preview failures must not interrupt the upload queue. */ }
}, { immediate: true })
onBeforeUnmount(() => { request++; release() })
</script>

<template>
  <div class="flex h-14 w-14 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-slate-100 text-xs text-slate-500" :aria-label="`${task.fileName} 预览`">
    <video v-if="source && localVideo" :src="source" class="h-full w-full object-cover" muted playsinline preload="metadata" aria-hidden="true" @loadedmetadata="seek" @error="failed" />
    <img v-else-if="source" :src="source" :alt="task.fileName" class="h-full w-full object-cover" loading="lazy" @error="failed" />
    <span v-else>{{ video ? '视频' : '图片' }}</span>
  </div>
</template>

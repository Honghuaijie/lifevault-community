<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Media } from '../types/api'

const props = defineProps<{ media: Media; url: string; index: number; total: number; poster?: string }>()
const formattedCreatedAt = computed(() => {
  const date = new Date(props.media.createdAt)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
})
const loadError = ref(false)
watch(() => props.media.id, () => { loadError.value = false })
function failed(event: Event): void {
  loadError.value = true
  const code = (event.target as HTMLVideoElement)?.error?.code
  if (code !== 3 && code !== 4) emit('reload')
}
const emit = defineEmits<{ close: []; previous: []; next: []; reload: [] }>()

function closeOnEscape(event: KeyboardEvent): void {
  if (event.key === 'Escape') emit('close')
  if (event.key === 'ArrowLeft') emit('previous')
  if (event.key === 'ArrowRight') emit('next')
}

onMounted(() => document.addEventListener('keydown', closeOnEscape))
onBeforeUnmount(() => document.removeEventListener('keydown', closeOnEscape))
</script>

<template>
  <Teleport to="body">
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/95 p-4" role="dialog" aria-modal="true" :aria-label="media.originalName">
      <button class="absolute right-4 top-4 rounded-lg px-3 py-2 text-2xl text-white hover:bg-white/10" type="button" aria-label="关闭预览" @click="emit('close')">×</button>
      <button v-if="total > 1" class="absolute left-3 rounded-lg px-3 py-4 text-3xl text-white hover:bg-white/10" type="button" aria-label="上一项" @click="emit('previous')">‹</button>
      <div class="flex max-h-full max-w-5xl flex-col items-center gap-4">
        <img v-if="media.mediaType === 'image'" class="max-h-[78vh] max-w-full object-contain" :src="url" :alt="media.originalName" @error="failed" />
        <video v-else class="max-h-[78vh] max-w-full" :src="url" :poster="poster" preload="none" controls playsinline @error="failed" />
        <div class="text-center text-sm text-white">
          <p v-if="loadError">无法加载，或当前浏览器不支持此格式。<a :href="url" target="_blank" rel="noopener noreferrer" class="underline">打开原文件</a></p>
          <p>{{ media.originalName }}</p>
          <p class="mt-1 text-white/70">{{ formattedCreatedAt }}</p>
        </div>
      </div>
      <button v-if="total > 1" class="absolute right-3 rounded-lg px-3 py-4 text-3xl text-white hover:bg-white/10" type="button" aria-label="下一项" @click="emit('next')">›</button>
    </div>
  </Teleport>
</template>

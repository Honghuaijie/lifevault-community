<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMediaStore } from '../stores/media'
import UploadTaskList from './UploadTaskList.vue'

const props = defineProps<{ eventId: number; eventName?: string }>()
const media = useMediaStore()
const input = ref<HTMLInputElement | null>(null)
const notice = ref('')
const tasks = computed(() => media.tasks.filter(task => task.eventId === props.eventId))

function selectFiles(): void {
  const files = Array.from(input.value?.files || [])
  if (!files.length) return
  notice.value = files.length > 100 ? '单次最多上传 100 个文件，已只加入前 100 个。' : ''
  if (input.value) input.value.value = ''
  void media.enqueue(props.eventId, files, props.eventName).catch(reason => {
    notice.value = reason instanceof Error ? reason.message : '无法添加上传任务，请重试'
  })
}
</script>

<template>
  <section class="mt-5 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h3 class="text-lg font-semibold text-slate-900">上传影像</h3>
        <p class="mt-1 text-sm text-slate-500">支持 JPEG、PNG、WebP、HEIC、MP4 和 MOV，单次最多 100 个文件。</p>
      </div>
      <label class="cursor-pointer rounded-lg bg-blue-600 px-4 py-2.5 text-sm font-medium text-white hover:bg-blue-700">
        选择文件
        <input ref="input" class="sr-only" type="file" multiple accept="image/jpeg,image/png,image/webp,image/heic,video/mp4,video/quicktime" @change="selectFiles" />
      </label>
    </div>
    <div class="mt-3 flex flex-wrap justify-between gap-2 text-sm">
      <p class="text-slate-500">文件保存到本机后，可刷新页面或下次登录接着上传。</p>
      <RouterLink class="text-blue-700 hover:underline" to="/uploads">查看全部上传任务 →</RouterLink>
    </div>
    <p v-if="notice" class="mt-4 text-sm text-amber-700" role="status">{{ notice }}</p>
    <UploadTaskList class="mt-5" :tasks="tasks" />
  </section>
</template>

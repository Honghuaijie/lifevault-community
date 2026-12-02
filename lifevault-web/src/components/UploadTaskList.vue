<script setup lang="ts">
import { useMediaStore, type UploadTask, type MediaTaskState } from '../stores/media'
import UploadThumbnail from './UploadThumbnail.vue'
defineProps<{ tasks: UploadTask[]; showEvent?: boolean }>()
const media = useMediaStore()
const labels: Record<MediaTaskState,string> = {
  saving:'正在保存到本机', queued:'等待中', hashing:'计算指纹', authorizing:'申请授权', uploading:'上传中',
  confirming:'确认保存', processing:'已上传，封面处理中', ready:'已就绪', cover_failed:'已上传，封面生成失败', failed:'上传失败'
}
function size(value: number): string {
  return value < 1024*1024 ? `${Math.max(1,Math.round(value/1024))} KB` : `${(value/1024/1024).toFixed(1)} MB`
}
</script>

<template>
  <ul v-if="tasks.length" class="space-y-3" aria-label="上传文件列表">
    <li v-for="task in tasks" :key="task.id" class="rounded-xl border border-slate-200 bg-white p-4">
      <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <UploadThumbnail :task="task" />
          <span class="min-w-0 break-all font-medium text-slate-900">{{ task.fileName }}</span>
        </div>
        <span class="shrink-0 rounded-full px-2.5 py-1 text-xs" :class="task.state === 'ready' ? 'bg-emerald-50 text-emerald-700' : ['failed','cover_failed'].includes(task.state) ? 'bg-amber-50 text-amber-800' : 'bg-blue-50 text-blue-700'">{{ task.duplicate ? '文件已存在' : labels[task.state] }}</span>
      </div>
      <RouterLink v-if="showEvent" :to="`/events/${task.eventId}`" class="mt-1 inline-block text-xs text-blue-700 hover:underline">{{ task.eventName || `事件 #${task.eventId}` }}</RouterLink>
      <p v-if="task.duplicate" class="mt-2 text-xs text-slate-600">
        文件已存在，已跳过重复上传。
        <RouterLink :to="`/events/${task.eventId}`" class="font-medium text-blue-700 hover:underline">前往事件查看已有影像</RouterLink>
      </p>
      <div class="mt-3 h-2 overflow-hidden rounded-full bg-slate-100" role="progressbar" :aria-valuenow="task.progress" aria-valuemin="0" aria-valuemax="100" :aria-label="`${task.fileName} 上传进度`">
        <div class="h-full rounded-full transition-all" :class="task.state === 'failed' ? 'bg-red-500' : task.mediaId ? 'bg-emerald-500' : 'bg-blue-600'" :style="{width:`${task.progress}%`}" />
      </div>
      <div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span>{{ size(task.size) }} · {{ Math.round(task.progress) }}%</span>
        <span v-if="task.mediaId">文件：{{ task.duplicate ? '已存在' : '已保存' }} · 封面：{{ task.state === 'ready' ? '已生成' : task.state === 'cover_failed' ? '生成失败' : '处理中' }}</span>
        <span v-else-if="task.state === 'saving'">保存完成前请勿刷新或关闭浏览器</span>
        <span v-else-if="task.durable">任务已保存在本机，可刷新后继续</span>
        <button v-if="task.state === 'failed' && task.durable && !task.mediaId" type="button" class="font-medium text-blue-700 hover:underline" @click="media.retry(task.id)">重试上传</button>
      </div>
      <p v-if="task.error" class="mt-2 text-sm text-red-700" role="alert">{{ task.error }}</p>
    </li>
  </ul>
  <p v-else class="py-8 text-center text-sm text-slate-500">还没有上传任务。</p>
</template>

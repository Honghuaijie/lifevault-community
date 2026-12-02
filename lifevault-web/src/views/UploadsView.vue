<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMediaStore } from '../stores/media'
import UploadTaskList from '../components/UploadTaskList.vue'
const media = useMediaStore()
const filter = ref('all')
const completed = computed(()=>media.tasks.filter(t=>t.mediaId).length)
const failed = computed(()=>media.tasks.filter(t=>['failed','cover_failed'].includes(t.state)).length)
const tasks = computed(()=>media.tasks.filter(t=>filter.value==='all' || (filter.value==='active' && !['ready','failed','cover_failed'].includes(t.state)) || (filter.value==='complete' && !!t.mediaId) || (filter.value==='failed' && ['failed','cover_failed'].includes(t.state))))
</script>
<template>
  <div>
    <h1 class="text-3xl font-semibold text-slate-900">上传队列</h1>
    <p class="mt-2 text-sm leading-6 text-slate-500">任务保存在当前浏览器。可以切换页面或刷新；关闭浏览器后暂停，下次登录自动继续。</p>
    <div class="my-6 grid grid-cols-3 gap-3">
      <div class="rounded-xl border border-slate-200 bg-white p-4"><p class="text-sm text-slate-500">文件已保存</p><p class="mt-1 text-2xl font-semibold text-emerald-700">{{ completed }}</p></div>
      <div class="rounded-xl border border-slate-200 bg-white p-4"><p class="text-sm text-slate-500">进行中</p><p class="mt-1 text-2xl font-semibold text-blue-700">{{ media.activeTasks.length }}</p></div>
      <div class="rounded-xl border border-slate-200 bg-white p-4"><p class="text-sm text-slate-500">需要处理</p><p class="mt-1 text-2xl font-semibold text-amber-700">{{ failed }}</p></div>
    </div>
    <p v-if="media.restoring" class="mb-4 text-sm text-blue-700" role="status">正在恢复本机上传队列…</p>
    <div class="mb-4 flex items-center justify-between gap-3">
      <p class="text-sm text-slate-500">共 {{ media.tasks.length }} 个文件</p>
      <select v-model="filter" aria-label="筛选上传任务" class="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm">
        <option value="all">全部任务</option><option value="active">进行中</option><option value="complete">文件已保存</option><option value="failed">需要处理</option>
      </select>
    </div>
    <UploadTaskList :tasks="tasks" show-event />
    <p class="mt-6 text-xs leading-5 text-slate-500">待上传文件会占用本机存储，文件确认保存后自动释放。清除网站数据、使用隐私窗口或更换浏览器可能导致本地任务无法恢复。</p>
  </div>
</template>

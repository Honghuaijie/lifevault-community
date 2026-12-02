<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { ApiError } from '../types/api'
import { useMediaStore } from '../stores/media'

const router = useRouter()
const auth = useAuthStore()
const media = useMediaStore()
const logoutError = ref('')
watch(()=>auth.user?.id,id=>{ if(id) void media.restore(id) },{immediate:true})
function warnWhileSaving(event: BeforeUnloadEvent) {
  if (!media.tasks.some(task=>task.state==='saving')) return
  event.preventDefault()
  event.returnValue=''
}
function resumeOnline() {
  for (const task of media.tasks) if(task.state==='failed' && task.durable) void media.retry(task.id)
}
onMounted(()=>{ window.addEventListener('beforeunload',warnWhileSaving); window.addEventListener('online',resumeOnline) })
onUnmounted(()=>{ window.removeEventListener('beforeunload',warnWhileSaving); window.removeEventListener('online',resumeOnline) })

async function signOut() {
  logoutError.value = ''
  try {
    await auth.logout()
    await router.replace('/login')
  } catch (error) {
    logoutError.value = error instanceof ApiError ? error.message : '退出失败，请重试'
  }
}
</script>

<template>
  <div class="min-h-screen bg-slate-100 lg:flex">
    <aside class="hidden w-64 shrink-0 flex-col bg-slate-900 p-6 text-white lg:flex">
      <RouterLink class="text-xl font-semibold" to="/plans">LifeVault</RouterLink>
      <nav aria-label="主导航" class="mt-10 flex flex-1 flex-col gap-2">
        <RouterLink class="rounded-lg px-3 py-2 hover:bg-slate-800" to="/plans">计划</RouterLink>
        <RouterLink class="rounded-lg px-3 py-2 hover:bg-slate-800" to="/uploads">上传队列 <span v-if="media.activeTasks.length" class="ml-1 rounded-full bg-blue-600 px-2 text-xs">{{ media.activeTasks.length }}</span></RouterLink>
        <RouterLink class="rounded-lg px-3 py-2 hover:bg-slate-800" to="/trash">回收站</RouterLink>
        <RouterLink class="rounded-lg px-3 py-2 hover:bg-slate-800" to="/settings">设置</RouterLink>
      </nav>
      <button class="rounded-lg px-3 py-2 text-left hover:bg-slate-800 disabled:opacity-60" type="button" :disabled="auth.loading" @click="signOut">
        退出登录
      </button>
    </aside>

    <div class="min-w-0 flex-1 pb-20 lg:pb-0">
      <header class="flex items-center justify-between bg-slate-900 px-4 py-3 text-white lg:hidden">
        <RouterLink class="font-semibold" to="/plans">LifeVault</RouterLink>
        <button type="button" :disabled="auth.loading" @click="signOut">退出</button>
      </header>
      <main class="mx-auto w-full max-w-6xl p-4 sm:p-6 lg:p-8">
        <p v-if="media.queueError" role="alert" class="mb-4 rounded-lg bg-amber-50 px-4 py-3 text-sm text-amber-800">{{ media.queueError }}</p>
        <div v-if="logoutError" role="alert" class="mb-4 flex items-center justify-between gap-4 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">
          <span>{{ logoutError }}</span>
          <button class="shrink-0 font-medium underline" type="button" :disabled="auth.loading" @click="signOut">
            重试退出
          </button>
        </div>
        <slot>
          <RouterView />
        </slot>
      </main>
    </div>

    <nav aria-label="移动端主导航" class="fixed inset-x-0 bottom-0 grid grid-cols-4 border-t border-slate-200 bg-white lg:hidden">
      <RouterLink class="px-2 py-4 text-center" to="/plans">计划</RouterLink>
      <RouterLink class="px-2 py-4 text-center" to="/uploads">上传<span v-if="media.activeTasks.length" class="ml-1 text-xs text-blue-700">{{ media.activeTasks.length }}</span></RouterLink>
      <RouterLink class="px-2 py-4 text-center" to="/trash">回收站</RouterLink>
      <RouterLink class="px-2 py-4 text-center" to="/settings">设置</RouterLink>
    </nav>
  </div>
</template>

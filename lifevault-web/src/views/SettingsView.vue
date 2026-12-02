<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import ConfirmDialog from '../components/ConfirmDialog.vue'

const router = useRouter()
const auth = useAuthStore()
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const validationError = ref('')
const actionError = ref('')
const message = ref('')
const pendingSignOut = ref<boolean | null>(null)
const signOutDialogOpen = computed({
  get: () => pendingSignOut.value !== null,
  set: (open: boolean) => { if (!open) pendingSignOut.value = null }
})

function formatDate(value: string | undefined): string {
  if (!value) return '未知时间'
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

async function savePassword(): Promise<void> {
  validationError.value = ''
  actionError.value = ''
  message.value = ''
  if (newPassword.value.length < 8) {
    validationError.value = '新密码至少需要 8 个字符'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    validationError.value = '两次输入的新密码不一致'
    return
  }
  try {
    await auth.changePassword(currentPassword.value, newPassword.value)
    await auth.logoutAll().catch(() => undefined)
    await router.replace('/login')
  } catch (reason) {
    actionError.value = reason instanceof Error ? reason.message : '修改密码失败，请重试'
  }
}

function askSignOut(all: boolean): void {
  pendingSignOut.value = all
}

async function signOut(): Promise<void> {
  const all = pendingSignOut.value
  pendingSignOut.value = null
  if (all === null) return
  actionError.value = ''
  try {
    if (all) await auth.logoutAll()
    else await auth.logout()
    await router.replace('/login')
  } catch (reason) {
    actionError.value = reason instanceof Error ? reason.message : '退出失败，请重试'
  }
}
</script>

<template>
  <div class="max-w-3xl">
    <header>
      <p class="text-sm font-medium text-blue-700">账户管理</p>
      <h1 class="mt-1 text-3xl font-semibold text-slate-900">账号设置</h1>
    </header>
    <p v-if="message" class="mt-5 rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700" role="status">{{ message }}</p>
    <p v-if="actionError" class="mt-5 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700" role="alert">{{ actionError }}</p>

    <section class="mt-8 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-8">
      <h2 class="text-xl font-semibold text-slate-900">当前账号</h2>
      <dl class="mt-5 grid gap-4 sm:grid-cols-2">
        <div><dt class="text-sm text-slate-500">账号名称</dt><dd class="mt-1 font-medium text-slate-900">{{ auth.user?.username || '未知' }}</dd></div>
        <div><dt class="text-sm text-slate-500">创建时间</dt><dd class="mt-1 font-medium text-slate-900">{{ formatDate(auth.user?.createdAt) }}</dd></div>
      </dl>
    </section>

    <section class="mt-5 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-8">
      <h2 class="text-xl font-semibold text-slate-900">修改密码</h2>
      <form class="mt-5 space-y-4" @submit.prevent="savePassword">
        <label class="block"><span class="text-sm font-medium text-slate-700">当前密码</span><input v-model="currentPassword" class="mt-2 w-full rounded-lg border border-slate-300 px-3 py-2.5" type="password" autocomplete="current-password" required /></label>
        <label class="block"><span class="text-sm font-medium text-slate-700">新密码</span><input v-model="newPassword" class="mt-2 w-full rounded-lg border border-slate-300 px-3 py-2.5" type="password" minlength="8" autocomplete="new-password" required /></label>
        <label class="block"><span class="text-sm font-medium text-slate-700">确认新密码</span><input v-model="confirmPassword" class="mt-2 w-full rounded-lg border border-slate-300 px-3 py-2.5" type="password" minlength="8" autocomplete="new-password" required /></label>
        <p v-if="validationError" class="text-sm text-red-700" role="alert">{{ validationError }}</p>
        <button class="rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700 disabled:opacity-60" type="submit" :disabled="auth.loading">{{ auth.loading ? '提交中…' : '修改密码' }}</button>
      </form>
    </section>

    <section class="mt-5 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-8">
      <h2 class="text-xl font-semibold text-slate-900">会话</h2>
      <div class="mt-5 flex flex-wrap gap-3">
        <button class="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-60" type="button" :disabled="auth.loading" @click="askSignOut(false)">退出当前设备</button>
        <button class="rounded-lg border border-red-200 px-4 py-2.5 text-sm font-medium text-red-700 hover:bg-red-50 disabled:opacity-60" type="button" :disabled="auth.loading" @click="askSignOut(true)">退出所有设备</button>
      </div>
    </section>
    <ConfirmDialog v-model="signOutDialogOpen" :title="pendingSignOut ? '退出所有设备' : '退出当前设备'" :message="pendingSignOut ? '所有设备都需要重新登录，确认继续吗？' : '当前设备将退出登录，确认继续吗？'" :confirm-text="pendingSignOut ? '退出所有设备' : '退出当前设备'" :danger="pendingSignOut === true" @confirm="signOut" />
  </div>
</template>

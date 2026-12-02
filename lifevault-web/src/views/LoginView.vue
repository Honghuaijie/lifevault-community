<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { ApiError } from '../types/api'
import { safeRedirect } from '../router/redirect'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const username = ref('')
const password = ref('')
const errorMessage = ref('')

function redirectTarget(): string {
  return safeRedirect(route.query.redirect) || '/plans'
}

async function submit() {
  errorMessage.value = ''
  try {
    await auth.login(username.value.trim(), password.value)
    await router.replace(redirectTarget())
  } catch (error) {
    password.value = ''
    errorMessage.value = error instanceof ApiError ? error.message : '登录失败，请稍后重试'
  }
}
</script>

<template>
  <div>
    <p class="text-sm font-medium text-blue-600">LifeVault</p>
    <h1 class="mt-2 text-2xl font-semibold text-slate-900">登录人生影像档案</h1>
    <p class="mt-2 text-sm text-slate-500">使用已有账号继续。</p>

    <form class="mt-8 space-y-5" @submit.prevent="submit">
      <label class="block">
        <span class="text-sm font-medium text-slate-700">账号</span>
        <input
          v-model="username"
          class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 text-slate-900"
          name="username"
          autocomplete="username"
          required
        />
      </label>

      <label class="block">
        <span class="text-sm font-medium text-slate-700">密码</span>
        <input
          v-model="password"
          class="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 text-slate-900"
          name="password"
          type="password"
          autocomplete="current-password"
          required
        />
      </label>

      <p v-if="errorMessage" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">
        {{ errorMessage }}
      </p>

      <button
        class="w-full rounded-lg bg-blue-600 px-4 py-2.5 font-medium text-white hover:bg-blue-700 disabled:cursor-not-allowed disabled:opacity-60"
        type="submit"
        :disabled="auth.loading"
      >
        {{ auth.loading ? '登录中…' : '登录' }}
      </button>
    </form>
  </div>
</template>

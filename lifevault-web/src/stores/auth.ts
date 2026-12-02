import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useMediaStore } from './media'
import * as authApi from '../api/auth'
import { ApiError, type Account } from '../types/api'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<Account | null>(null)
  const initialized = ref(false)
  const loading = ref(false)
  let bootstrapRequest: Promise<void> | undefined

  function bootstrap(): Promise<void> {
    if (initialized.value) return Promise.resolve()
    if (bootstrapRequest) return bootstrapRequest

    loading.value = true
    bootstrapRequest = (async () => {
      try {
        user.value = await authApi.getAccount()
        initialized.value = true
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
          useMediaStore().reset()
    user.value = null
          initialized.value = true
          return
        }
        initialized.value = false
        throw error
      } finally {
        loading.value = false
        bootstrapRequest = undefined
      }
    })()
    return bootstrapRequest
  }

  function invalidate(): void {
    useMediaStore().reset()
    user.value = null
    initialized.value = true
  }

  async function login(username: string, password: string): Promise<void> {
    loading.value = true
    try {
      useMediaStore().reset()
      user.value = await authApi.login({ username, password })
      initialized.value = true
    } finally {
      loading.value = false
    }
  }

  async function logout(): Promise<void> {
    loading.value = true
    try {
      await authApi.logout()
      useMediaStore().reset()
    user.value = null
      initialized.value = true
    } finally {
      loading.value = false
    }
  }

  async function logoutAll(): Promise<void> {
    loading.value = true
    try {
      await authApi.logoutAll()
      useMediaStore().reset()
    user.value = null
      initialized.value = true
    } finally {
      loading.value = false
    }
  }

  async function changePassword(currentPassword: string, newPassword: string): Promise<void> {
    loading.value = true
    try {
      await authApi.changePassword({ currentPassword, newPassword })
      useMediaStore().reset()
    user.value = null
      initialized.value = true
    } finally {
      loading.value = false
    }
  }

  return {
    user,
    initialized,
    loading,
    bootstrap,
    invalidate,
    login,
    logout,
    logoutAll,
    changePassword
  }
})

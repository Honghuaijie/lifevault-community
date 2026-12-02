import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { ApiError, type Account } from '../types/api'
import * as authApi from '../api/auth'
import { useAuthStore } from './auth'

vi.mock('../api/auth', () => ({
  getAccount: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  logoutAll: vi.fn(),
  changePassword: vi.fn()
}))

const account: Account = {
  id: 1,
  username: 'owner',
  status: 1,
  createdAt: '2026-09-01T00:00:00Z',
  updatedAt: '2026-09-01T00:00:00Z'
}

describe('auth bootstrap', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
  })

  it('allows retry after a network or server failure', async () => {
    vi.mocked(authApi.getAccount)
      .mockRejectedValueOnce(new ApiError('请求失败（HTTP 503）', 503, -1))
      .mockResolvedValueOnce(account)
    const auth = useAuthStore()

    await expect(auth.bootstrap()).rejects.toMatchObject({ status: 503 })
    expect(auth.initialized).toBe(false)

    await auth.bootstrap()
    expect(authApi.getAccount).toHaveBeenCalledTimes(2)
    expect(auth.user).toEqual(account)
    expect(auth.initialized).toBe(true)
  })

  it('shares one in-flight account request across concurrent callers', async () => {
    let resolveAccount!: (value: Account) => void
    vi.mocked(authApi.getAccount).mockReturnValue(
      new Promise<Account>((resolve) => {
        resolveAccount = resolve
      })
    )
    const auth = useAuthStore()

    const first = auth.bootstrap()
    const second = auth.bootstrap()
    expect(authApi.getAccount).toHaveBeenCalledTimes(1)

    resolveAccount(account)
    await Promise.all([first, second])
    expect(auth.user).toEqual(account)
  })
})

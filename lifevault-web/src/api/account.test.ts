import { afterEach, describe, expect, it, vi } from 'vitest'
import { changePassword } from './account'

describe('account api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('posts password changes through the auth contract', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ code: 0, message: 'ok', data: {} }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    }))
    vi.stubGlobal('fetch', fetchMock)

    await changePassword({ currentPassword: 'old-password', newPassword: 'new-password' })

    expect(fetchMock.mock.calls[0][0]).toBe('/v1/user/account/changePassword')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ currentPassword: 'old-password', newPassword: 'new-password' })
  })
})

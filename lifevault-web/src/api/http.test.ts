import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../types/api'
import { logout, logoutAll } from './auth'
import { registerUnauthorizedHandler, request } from './http'

describe('request', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('uses the container runtime API prefix and preserves /v1', async () => {
    vi.stubGlobal('__LIFEVAULT_CONFIG__', { apiBaseUrl: 'https://api.example.test/api/lifevault/' })
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ code: 0, message: 'ok', data: {} })))
    vi.stubGlobal('fetch', fetchMock)
    await request('/v1/user/account/get')
    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://api.example.test/api/lifevault/v1/user/account/get')
  })

  it('sends cookie credentials and JSON request headers', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 0, message: 'ok', data: { id: 7 } }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      })
    )
    vi.stubGlobal('fetch', fetchMock)

    await request<{ id: number }>('/v1/example', {
      method: 'POST',
      body: JSON.stringify({ name: 'example' })
    })

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    const headers = new Headers(init.headers)
    expect(init.credentials).toBe('include')
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('Content-Type')).toBe('application/json')
  })

  it('throws an ApiError with status 401 for an unauthorized response', async () => {
    let unauthorizedCount = 0
    const unregister = registerUnauthorizedHandler(() => {
      unauthorizedCount += 1
    })
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ code: 40101, message: '请先登录', data: null }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    )

    const error = await request('/v1/user/account/get').catch((reason: unknown) => reason)
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject<ApiError>({
      status: 401,
      code: 40101,
      message: '请先登录'
    })
    expect(unauthorizedCount).toBe(1)
    unregister()
  })

  it('uses the backend message when a successful HTTP response has a business error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ code: 10002, message: '账号或密码错误', data: null }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    )

    await expect(request('/v1/public/auth/login')).rejects.toMatchObject<ApiError>({
      status: 200,
      code: 10002,
      message: '账号或密码错误'
    })
  })

  it('preserves a plan deletion error when the backend omits error data', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ code: 40902, message: '计划下仍有事件，无法删除' }), {
          status: 409,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    )

    await expect(request('/v1/user/plans/delete', { method: 'POST', body: '{"id":3}' })).rejects.toMatchObject<ApiError>({
      status: 409,
      code: 40902,
      message: '计划下仍有事件，无法删除'
    })
  })

  it('normalizes a non-JSON response as an ApiError', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response('<html>gateway failure</html>', {
          status: 502,
          headers: { 'Content-Type': 'text/html' }
        })
      )
    )

    await expect(request('/v1/user/account/get')).rejects.toMatchObject<ApiError>({
      status: 502,
      code: -1
    })
  })

  it('normalizes a fetch rejection as an ApiError without exposing internals', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))

    await expect(request('/v1/user/account/get')).rejects.toMatchObject<ApiError>({
      status: 0,
      code: -1,
      message: '网络请求失败，请稍后重试'
    })
  })

  it.each([
    ['null', null],
    ['a string', 'ok'],
    ['an array', []],
    ['an object without code', { message: 'ok', data: null }],
    ['a non-numeric code', { code: '0', message: 'ok', data: null }]
  ])('normalizes JSON containing %s as an ApiError', async (_description, payload) => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    )

    await expect(request('/v1/example')).rejects.toMatchObject<ApiError>({
      status: 200,
      code: -1,
      message: '服务器返回了无效响应'
    })
  })

  it.each([
    ['a missing data field', { code: 0, message: 'ok' }],
    ['a non-string message', { code: 0, message: 123, data: null }]
  ])('rejects a successful envelope with %s', async (_description, payload) => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    )

    await expect(request('/v1/example')).rejects.toMatchObject<ApiError>({
      status: 200,
      code: -1,
      message: '服务器返回了无效响应'
    })
  })
})

describe('auth empty POST requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it.each([
    ['logout', logout],
    ['logoutAll', logoutAll]
  ])('sends %s as an empty JSON object', async (_name, action) => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 0, message: 'ok', data: {} }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      })
    )
    vi.stubGlobal('fetch', fetchMock)

    await action()

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.body).toBe('{}')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
  })
})

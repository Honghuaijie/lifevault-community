import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { collectPages } from './pagination'

beforeEach(() => {
  const responses = [
    { code: 0, message: 'ok', data: { items: [1], nextPageToken: 'next/token' } },
    { code: 0, message: 'ok', data: { items: [2], nextPageToken: '' } }
  ]
  vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve({ ok: true, status: 200, json: async () => responses.shift() })))
})
afterEach(() => vi.unstubAllGlobals())

it('collects server pages without losing a cursor', async () => {
  await expect(collectPages<number>('/v1/user/media/list?event_id=4')).resolves.toEqual([1, 2])
  const calls = vi.mocked(fetch).mock.calls
  expect(calls[0][0]).toBe('/v1/user/media/list?event_id=4')
  expect(calls[1][0]).toBe('/v1/user/media/list?event_id=4&page_token=next%2Ftoken')
})

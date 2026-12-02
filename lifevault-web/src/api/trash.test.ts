import { afterEach, describe, expect, it, vi } from 'vitest'
import { listDeletedEvents, listDeletedMedia, permanentlyDeleteEvent, restoreMedia } from './trash'

describe('trash api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses the event recycle-bin endpoint without inventing an event query', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ code: 0, message: 'ok', data: { items: [], total: 0 } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    }))
    vi.stubGlobal('fetch', fetchMock)

    await listDeletedEvents()

    expect(fetchMock.mock.calls[0][0]).toBe('/v1/user/events/deletedList')
  })

  it('requires event_id for deleted media and posts restore/delete actions', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => new Response(JSON.stringify({ code: 0, message: 'ok', data: { items: [], total: 0, media: { id: 8 }, id: 8 } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    }))
    vi.stubGlobal('fetch', fetchMock)

    await listDeletedMedia(6)
    await restoreMedia(8)
    await permanentlyDeleteEvent(4)

    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([
      '/v1/user/media/deletedList?event_id=6',
      '/v1/user/media/restore',
      '/v1/user/events/permanentlyDelete'
    ])
    expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ id: 8 })
    expect(JSON.parse(fetchMock.mock.calls[2][1].body)).toEqual({ id: 4 })
  })
})

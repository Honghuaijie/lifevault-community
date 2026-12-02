import { afterEach, describe, expect, it, vi } from 'vitest'
import { createEvent, deleteEvent, getEvent, listEvents, moveEvent, updateEvent } from './events'

describe('event api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('encodes the plan id in the event list query', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 0, message: 'ok', data: { items: [], total: 0 } }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      })
    )
    vi.stubGlobal('fetch', fetchMock)

    await listEvents(9)

    expect(fetchMock.mock.calls[0][0]).toBe('/v1/user/events/list?plan_id=9')
  })

  it('maps event mutations to the documented paths and payloads', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => new Response(JSON.stringify({ code: 0, message: 'ok', data: { event: { id: 4 } } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    }))
    vi.stubGlobal('fetch', fetchMock)

    await createEvent({ planId: 9, name: '晚餐', eventDate: '2026-09-06', location: '', noteJson: '{"type":"doc","content":[]}' })
    await getEvent(4)
    await updateEvent({ id: 4, name: '晚餐 2', eventDate: '2026-09-07', location: '上海', noteJson: '' })
    await moveEvent(4, 10)
    await deleteEvent(4)

    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([
      '/v1/user/events/create',
      '/v1/user/events/get/4',
      '/v1/user/events/update',
      '/v1/user/events/move',
      '/v1/user/events/delete'
    ])
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({
      planId: 9,
      name: '晚餐',
      eventDate: '2026-09-06',
      location: '',
      noteJson: '{"type":"doc","content":[]}'
    })
    expect(JSON.parse(fetchMock.mock.calls[3][1].body)).toEqual({ id: 4, targetPlanId: 10 })
  })
})

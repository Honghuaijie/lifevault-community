import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPlan, deletePlan, getPlan, listPlans, updatePlan } from './plans'

describe('plan api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists plans from the backend envelope', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 0, message: 'ok', data: { items: [{ id: 1, name: '旅行' }], total: 1 } }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      })
    )
    vi.stubGlobal('fetch', fetchMock)

    await expect(listPlans()).resolves.toEqual([{ id: 1, name: '旅行' }])
    expect(fetchMock.mock.calls[0][0]).toBe('/v1/user/plans/list')
  })

  it('maps plan mutations to the documented paths and payloads', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => new Response(JSON.stringify({ code: 0, message: 'ok', data: { plan: { id: 7 } } }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    }))
    vi.stubGlobal('fetch', fetchMock)

    await createPlan({ name: '旅行', description: '记录旅程' })
    await getPlan(7)
    await updatePlan({ id: 7, name: '旅行 2', description: '' })
    await deletePlan(7)

    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([
      '/v1/user/plans/create',
      '/v1/user/plans/get/7',
      '/v1/user/plans/update',
      '/v1/user/plans/delete'
    ])
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ name: '旅行', description: '记录旅程' })
    expect(JSON.parse(fetchMock.mock.calls[2][1].body)).toEqual({ id: 7, name: '旅行 2', description: '' })
    expect(JSON.parse(fetchMock.mock.calls[3][1].body)).toEqual({ id: 7 })
  })
})

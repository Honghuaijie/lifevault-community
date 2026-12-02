import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import * as plansApi from '../api/plans'
import { usePlansStore } from './plans'

vi.mock('../api/plans', () => ({
  listPlans: vi.fn(),
  getPlan: vi.fn(),
  createPlan: vi.fn(),
  updatePlan: vi.fn(),
  deletePlan: vi.fn()
}))

describe('plans store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
  })

  it('loads and exposes plans in backend order', async () => {
    vi.mocked(plansApi.listPlans).mockResolvedValue([
      { id: 2, name: '二', description: '', createdAt: '', updatedAt: '', eventCount: 0 },
      { id: 1, name: '一', description: '', createdAt: '', updatedAt: '', eventCount: 0 }
    ])
    const store = usePlansStore()

    await store.loadPlans()

    expect(store.items.map((plan) => plan.id)).toEqual([2, 1])
    expect(store.loading).toBe(false)
  })

  it('refreshes the list after creating a plan', async () => {
    const created = { id: 3, name: '三', description: '', createdAt: '', updatedAt: '', eventCount: 0 }
    vi.mocked(plansApi.createPlan).mockResolvedValue(created)
    vi.mocked(plansApi.listPlans).mockResolvedValue([created])
    const store = usePlansStore()

    await expect(store.create({ name: '三', description: '' })).resolves.toEqual(created)

    expect(plansApi.createPlan).toHaveBeenCalledWith({ name: '三', description: '' })
    expect(plansApi.listPlans).toHaveBeenCalledTimes(1)
    expect(store.items).toEqual([created])
  })
})

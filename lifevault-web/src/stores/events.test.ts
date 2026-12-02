import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import * as eventsApi from '../api/events'
import { useEventsStore } from './events'

vi.mock('../api/events', () => ({
  listEvents: vi.fn(),
  getEvent: vi.fn(),
  createEvent: vi.fn(),
  updateEvent: vi.fn(),
  moveEvent: vi.fn(),
  deleteEvent: vi.fn()
}))

const event = { id: 4, planId: 9, name: '晚餐', eventDate: '2026-09-06', location: '', noteJson: '', createdAt: '', updatedAt: '' }

describe('events store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
  })

  it('loads events for the selected plan', async () => {
    vi.mocked(eventsApi.listEvents).mockResolvedValue([event])
    const store = useEventsStore()

    await store.loadEvents(9)

    expect(eventsApi.listEvents).toHaveBeenCalledWith(9)
    expect(store.items).toEqual([event])
  })

  it('removes an event and refreshes its plan list', async () => {
    vi.mocked(eventsApi.deleteEvent).mockResolvedValue({ id: 4 })
    vi.mocked(eventsApi.listEvents).mockResolvedValue([])
    const store = useEventsStore()

    await store.remove(4, 9)

    expect(eventsApi.deleteEvent).toHaveBeenCalledWith(4)
    expect(eventsApi.listEvents).toHaveBeenCalledWith(9)
    expect(store.items).toEqual([])
  })
})

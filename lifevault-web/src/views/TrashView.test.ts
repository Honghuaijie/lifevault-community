// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import TrashView from './TrashView.vue'

const {
  listDeletedEvents,
  listDeletedMedia,
  permanentlyDeleteEvent,
  permanentlyDeleteMedia,
  restoreEvent,
  restoreMedia
} = vi.hoisted(() => ({
  listDeletedEvents: vi.fn(),
  listDeletedMedia: vi.fn(),
  permanentlyDeleteEvent: vi.fn(),
  permanentlyDeleteMedia: vi.fn(),
  restoreEvent: vi.fn(),
  restoreMedia: vi.fn()
}))
const { listMedia, createMediaUrl } = vi.hoisted(() => ({
  listMedia: vi.fn(),
  createMediaUrl: vi.fn()
}))
const { listEvents } = vi.hoisted(() => ({ listEvents: vi.fn() }))
const { listPlans } = vi.hoisted(() => ({ listPlans: vi.fn() }))

vi.mock('../api/trash', () => ({
  listDeletedEvents,
  listDeletedMedia,
  permanentlyDeleteEvent,
  permanentlyDeleteMedia,
  restoreEvent,
  restoreMedia
}))
vi.mock('../api/plans', () => ({ listPlans }))
vi.mock('../api/events', () => ({ listEvents }))
vi.mock('../api/media', () => ({ listMedia, createMediaUrl }))

const deletedEvent = {
  id: 9,
  planId: 3,
  name: '事件2',
  eventDate: '2026-09-25',
  location: '',
  noteJson: '',
  createdAt: '2026-09-25T00:00:00Z',
  updatedAt: '2026-09-25T00:00:00Z',
  deletedAt: '2026-09-25T01:00:00Z',
  purgeAt: '2026-10-25T01:00:00Z'
}

describe('TrashView', () => {
  beforeEach(() => {
    listPlans.mockResolvedValue([])
    listEvents.mockResolvedValue([])
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('calls permanent event deletion after confirming the dialog', async () => {
    listDeletedEvents.mockResolvedValue([deletedEvent])
    listDeletedMedia.mockResolvedValue([])
    permanentlyDeleteEvent.mockResolvedValue({ id: deletedEvent.id })

    const wrapper = mount(TrashView, { global: { stubs: { teleport: true } } })
    await flushPromises()

    const deleteButton = wrapper.findAll('button').find((button) => button.text() === '永久删除')
    expect(deleteButton).toBeDefined()
    await deleteButton!.trigger('click')
    await flushPromises()

    const confirmButton = wrapper.findAll('button').filter((button) => button.text() === '永久删除').at(-1)
    expect(confirmButton).toBeDefined()
    await confirmButton!.trigger('click')
    await flushPromises()

    expect(permanentlyDeleteEvent).toHaveBeenCalledWith(deletedEvent.id)
  })

  it('offers media details from a deleted event', async () => {
    listDeletedEvents.mockResolvedValue([deletedEvent])
    listDeletedMedia.mockResolvedValue([{
      id: 41,
      eventId: deletedEvent.id,
      mediaType: 'image',
      uploadStatus: 'confirmed',
      processingStatus: 'ready',
      originalName: '黄山.jpg',
      mimeType: 'image/jpeg',
      sizeBytes: 10,
      sha256: '',
      fingerprint: '',
      processingError: '',
      processedAt: '',
      createdAt: '2026-09-25T00:00:00Z',
      updatedAt: '2026-09-25T00:00:00Z',
      deletedAt: '2026-09-25T01:00:00Z',
      purgeAt: '2026-10-25T01:00:00Z'
    }])
    listMedia.mockResolvedValue([])
    createMediaUrl.mockResolvedValue({ url: 'https://example.test/media', expiredAt: '2026-09-25T02:00:00Z' })

    const wrapper = mount(TrashView, { global: { stubs: { teleport: true } } })
    await flushPromises()

    const viewButton = wrapper.findAll('button').find((button) => button.text().includes('查看媒体'))
    expect(viewButton).toBeDefined()
    await viewButton!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('黄山.jpg')
  })

  it('blocks restoring media while its owning event is deleted', async () => {
    const deletedMedia = {
      id: 41,
      eventId: deletedEvent.id,
      mediaType: 'image',
      uploadStatus: 'confirmed',
      processingStatus: 'pending',
      originalName: '事件图片.jpg',
      mimeType: 'image/jpeg',
      sizeBytes: 10,
      sha256: '',
      fingerprint: '',
      processingError: '',
      processedAt: '',
      createdAt: '2026-09-25T00:00:00Z',
      updatedAt: '2026-09-25T00:00:00Z',
      deletedAt: '2026-09-25T01:00:00Z',
      purgeAt: '2026-10-25T01:00:00Z'
    }
    listDeletedEvents.mockResolvedValue([deletedEvent])
    listDeletedMedia.mockResolvedValue([deletedMedia])

    const wrapper = mount(TrashView, { global: { stubs: { teleport: true } } })
    await flushPromises()

    const restoreButtons = wrapper.findAll('button').filter((button) => button.text() === '恢复')
    expect(restoreButtons).toHaveLength(2)
    expect(restoreButtons.at(1)!.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('请先恢复所属事件')

    await restoreButtons.at(1)!.trigger('click')
    expect(restoreMedia).not.toHaveBeenCalled()
  })

  it('shows the owning event and previews a standalone deleted media item', async () => {
    const activeEvent = { ...deletedEvent, deletedAt: undefined, purgeAt: undefined }
    const deletedMedia = {
      id: 41,
      eventId: activeEvent.id,
      mediaType: 'image',
      uploadStatus: 'confirmed',
      processingStatus: 'ready',
      originalName: '单独删除.jpg',
      mimeType: 'image/jpeg',
      sizeBytes: 10,
      sha256: '',
      fingerprint: '',
      processingError: '',
      processedAt: '',
      createdAt: '2026-09-25T00:00:00Z',
      updatedAt: '2026-09-25T00:00:00Z',
      deletedAt: '2026-09-25T01:00:00Z',
      purgeAt: '2026-10-25T01:00:00Z'
    }
    listDeletedEvents.mockResolvedValue([])
    listPlans.mockResolvedValue([{ id: activeEvent.planId }])
    listEvents.mockResolvedValue([activeEvent])
    listDeletedMedia.mockResolvedValue([deletedMedia])
    createMediaUrl.mockImplementation(async (_id: number, usage: string) => ({
      url: `https://example.test/${usage}`,
      expiredAt: '2026-09-25T02:00:00Z'
    }))

    const wrapper = mount(TrashView, { global: { stubs: { teleport: true } } })
    await flushPromises()

    expect(wrapper.text()).toContain('所属事件：事件2')
    const previewButton = wrapper.get('button[aria-label="预览媒体 单独删除.jpg"]')
    expect(previewButton.get('img').attributes('src')).toBe('https://example.test/thumbnail')

    await previewButton.trigger('click')
    await flushPromises()

    expect(createMediaUrl).toHaveBeenCalledWith(deletedMedia.id, 'original')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.find('img[src="https://example.test/original"]').exists()).toBe(true)
  })
})

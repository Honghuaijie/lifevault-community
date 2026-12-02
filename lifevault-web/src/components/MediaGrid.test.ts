// @vitest-environment jsdom

import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MediaGrid from './MediaGrid.vue'

const mediaMock = vi.hoisted(() => ({
  items: [] as Array<{ id: number; processingStatus: string; mediaType: string; originalName: string }>,
  loading: false,
  error: '',
  loadMedia: vi.fn(),
  getUrl: vi.fn(),
  clearUrl: vi.fn(),
  remove: vi.fn(),
  removeMany: vi.fn()
}))

vi.mock('../stores/media', () => ({ useMediaStore: () => mediaMock }))

describe('MediaGrid', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    mediaMock.items.splice(0, mediaMock.items.length, {
      id: 1,
      processingStatus: 'processing',
      mediaType: 'video',
      originalName: 'video.mp4'
    })
    mediaMock.loadMedia.mockReset().mockResolvedValue(undefined)
    mediaMock.getUrl.mockReset()
    mediaMock.remove.mockReset().mockResolvedValue(undefined)
    mediaMock.removeMany.mockReset().mockResolvedValue(undefined)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('refreshes processing media until the backend reports a terminal state', async () => {
    const wrapper = mount(MediaGrid, { props: { eventId: 1 } })
    await Promise.resolve()
    await Promise.resolve()
    expect(mediaMock.loadMedia).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(2000)
    expect(mediaMock.loadMedia).toHaveBeenCalledTimes(2)

    mediaMock.items[0].processingStatus = 'ready'
    await vi.advanceTimersByTimeAsync(2000)
    expect(mediaMock.loadMedia).toHaveBeenCalledTimes(3)

    await vi.advanceTimersByTimeAsync(4000)
    expect(mediaMock.loadMedia).toHaveBeenCalledTimes(3)
    wrapper.unmount()
  })
  it.each(['pending', 'processing'])('opens confirmed %s media only on click', async (status) => {
    mediaMock.items[0].processingStatus = status
    mediaMock.getUrl.mockResolvedValue('https://example.test/original')
    const wrapper = mount(MediaGrid, { props: { eventId: 1 } })
    await Promise.resolve()
    await Promise.resolve()
    expect(mediaMock.getUrl).not.toHaveBeenCalled()
    const card = wrapper.findAll('button').find(button => button.text().includes('video.mp4'))!
    expect(card.text()).toContain('封面处理中')
    expect(card.attributes('disabled')).toBeUndefined()
    await card.trigger('click')
    expect(mediaMock.getUrl).toHaveBeenCalledWith(1, 'original')
    wrapper.unmount()
  })

  it('opens failed media through original without loading an original in the list', async () => {
    mediaMock.items[0].processingStatus = 'failed'
    mediaMock.getUrl.mockResolvedValue('https://example.test/original')
    const wrapper = mount(MediaGrid, { props: { eventId: 1 } })
    await Promise.resolve(); await Promise.resolve()
    expect(mediaMock.getUrl).not.toHaveBeenCalled()
    const card = wrapper.findAll('button').find(button => button.text().includes('video.mp4'))!
    expect(card.attributes('disabled')).toBeUndefined()
    await card.trigger('click')
    expect(mediaMock.getUrl).toHaveBeenCalledWith(1, 'original')
    wrapper.unmount()
  })

  it('deletes one media item without opening the preview', async () => {
    mediaMock.items[0].processingStatus = 'ready'
    const wrapper = mount(MediaGrid, {
      props: { eventId: 1 },
      global: { stubs: { ConfirmDialog: { template: '<div v-if="modelValue"><button data-testid="confirm-delete" @click="$emit(\'confirm\')">确认</button></div>', props: ['modelValue'] } } }
    })
    await Promise.resolve(); await Promise.resolve()

    mediaMock.getUrl.mockClear()
    await wrapper.get('[aria-label="删除 video.mp4"]').trigger('click')
    expect(mediaMock.getUrl).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="confirm-delete"]').trigger('click')

    expect(mediaMock.remove).toHaveBeenCalledWith(1)
    wrapper.unmount()
  })

  it('deletes selected media items with one batch request', async () => {
    mediaMock.items.splice(0, mediaMock.items.length,
      { id: 1, processingStatus: 'ready', mediaType: 'image', originalName: 'one.jpg' },
      { id: 2, processingStatus: 'ready', mediaType: 'video', originalName: 'two.mp4' })
    const wrapper = mount(MediaGrid, {
      props: { eventId: 1 },
      global: { stubs: { ConfirmDialog: { template: '<div v-if="modelValue"><button data-testid="confirm-delete" @click="$emit(\'confirm\')">确认</button></div>', props: ['modelValue'] } } }
    })
    await Promise.resolve(); await Promise.resolve()

    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    await checkboxes[0].setValue(true)
    await checkboxes[1].setValue(true)
    await wrapper.get('[data-testid="delete-selected"]').trigger('click')
    await wrapper.get('[data-testid="confirm-delete"]').trigger('click')

    expect(mediaMock.removeMany).toHaveBeenCalledWith([1, 2])
    expect(mediaMock.remove).not.toHaveBeenCalled()
    wrapper.unmount()
  })

})

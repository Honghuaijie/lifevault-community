// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import UploadThumbnail from './UploadThumbnail.vue'
import { useMediaStore, type UploadTask } from '../stores/media'

beforeEach(() => {
  setActivePinia(createPinia())
  vi.stubGlobal('URL', { createObjectURL: vi.fn(() => 'blob:local'), revokeObjectURL: vi.fn() })
})
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })
const task = { id:'one', fileName:'photo.jpg', mimeType:'image/jpeg', durable:true, state:'uploading' } as UploadTask

it('shows a local image then switches to the generated thumbnail and releases its blob URL', async () => {
  const store = useMediaStore()
  vi.spyOn(store, 'getPreviewFile').mockResolvedValue(new Blob(['image']))
  vi.spyOn(store, 'getUrl').mockResolvedValue('https://example.com/thumbnail')
  const view = mount(UploadThumbnail, { props:{ task } })
  await flushPromises()
  expect(view.get('img').attributes('src')).toBe('blob:local')
  await view.setProps({ task:{ ...task, mediaId:9, state:'ready' } })
  await flushPromises()
  expect(view.get('img').attributes('src')).toBe('https://example.com/thumbnail')
  expect(store.getUrl).toHaveBeenCalledWith(9, 'thumbnail')
  expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:local')
  view.unmount()
})

it('uses video covers for completed duplicates and falls back when the image cannot load', async () => {
  const store = useMediaStore()
  vi.spyOn(store, 'getUrl').mockResolvedValue('https://example.com/cover')
  const view = mount(UploadThumbnail, { props:{ task:{ ...task, mimeType:'video/mp4', mediaId:9, state:'ready', duplicate:true } } })
  await flushPromises()
  expect(store.getUrl).toHaveBeenCalledWith(9, 'cover')
  await view.get('img').trigger('error')
  expect(view.text()).toContain('视频')
  view.unmount()
})

it('releases a local video on unmount and shows a placeholder on decode failure', async () => {
  vi.spyOn(useMediaStore(), 'getPreviewFile').mockResolvedValue(new Blob(['video']))
  const view = mount(UploadThumbnail, { props:{ task:{ ...task, mimeType:'video/mp4' } } })
  await flushPromises()
  expect(view.get('video').attributes('src')).toBe('blob:local')
  await view.get('video').trigger('error')
  expect(view.text()).toContain('视频')
  view.unmount()
  expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:local')
})

// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { describe, it, expect } from 'vitest'
import MediaViewer from './MediaViewer.vue'
import type { Media } from '../types/api'

describe('MediaViewer', () => {
  it('does not preload videos and shows original fallback for unsupported codecs', async () => {
    const wrapper = mount(MediaViewer, {props:{media:{id:1,mediaType:'video',originalName:'a.mov'} as Media,url:'https://example.test/original',index:0,total:1},global:{stubs:{teleport:true}}})
    const video = wrapper.get('video')
    expect(video.attributes('preload')).toBe('none')
    Object.defineProperty(video.element, 'error', {value:{code:4}})
    await video.trigger('error')
    expect(wrapper.text()).toContain('当前浏览器不支持')
    expect(wrapper.get('a').attributes('href')).toBe('https://example.test/original')
    expect(wrapper.emitted('reload')).toBeUndefined()
    wrapper.unmount()
  })
})

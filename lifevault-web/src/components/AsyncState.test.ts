// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AsyncState from './AsyncState.vue'

describe('AsyncState', () => {
  it('renders the loading state and its slot', () => {
    const wrapper = mount(AsyncState, {
      props: { state: 'loading' },
      slots: { loading: '<span>正在加载</span>' }
    })

    expect(wrapper.text()).toContain('正在加载')
    expect(wrapper.attributes('role')).toBe('status')
  })
})

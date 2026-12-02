// @vitest-environment jsdom

import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import EventCard from './EventCard.vue'

const push = vi.hoisted(() => vi.fn())

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const event = {
  id: 9,
  planId: 7,
  name: '抵达黄山',
  eventDate: '2026-09-25',
  location: '黄山',
  noteJson: '',
  createdAt: '',
  updatedAt: ''
}

describe('EventCard', () => {
  it('navigates to the event when the card body is clicked', async () => {
    const wrapper = mount(EventCard, {
      props: { event },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
    })

    await wrapper.get('article').trigger('click')

    expect(push).toHaveBeenCalledWith('/events/9')
  })

  it('does not navigate when a card action is clicked', async () => {
    push.mockClear()
    const wrapper = mount(EventCard, {
      props: { event },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
    })

    await wrapper.get('button').trigger('click')

    expect(push).not.toHaveBeenCalled()
  })
})

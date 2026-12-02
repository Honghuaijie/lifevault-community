// @vitest-environment jsdom

import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PlanCard from './PlanCard.vue'

const push = vi.hoisted(() => vi.fn())

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const plan = {
  id: 7,
  name: '黄山之旅',
  description: '记录旅途',
  createdAt: '',
  updatedAt: '',
  eventCount: 2
}

describe('PlanCard', () => {
  it('navigates to the plan when the card body is clicked', async () => {
    const wrapper = mount(PlanCard, {
      props: { plan },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
    })

    await wrapper.get('article').trigger('click')

    expect(push).toHaveBeenCalledWith('/plans/7')
  })

  it('does not navigate when an action button is clicked', async () => {
    push.mockClear()
    const wrapper = mount(PlanCard, {
      props: { plan },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
    })

    await wrapper.get('button').trigger('click')

    expect(push).not.toHaveBeenCalled()
  })
})

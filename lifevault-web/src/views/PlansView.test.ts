// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../types/api'
import PlansView from './PlansView.vue'

const { listPlans, deletePlan } = vi.hoisted(() => ({
  listPlans: vi.fn(),
  deletePlan: vi.fn()
}))

vi.mock('../api/plans', () => ({ listPlans, deletePlan }))

describe('PlansView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
  })

  it('explains why a plan with events remains after deletion is rejected', async () => {
    listPlans.mockResolvedValue([{
      id: 3,
      name: '上传测试',
      description: '',
      createdAt: '',
      updatedAt: '',
      eventCount: 1
    }])
    deletePlan.mockRejectedValue(new ApiError('计划下仍有事件，无法删除', 409, 40902))
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/plans', component: { template: '<div />' } },
      { path: '/plans/:id', component: { template: '<div />' } }
    ] })
    await router.push('/plans')
    await router.isReady()
    const wrapper = mount(PlansView, { global: { plugins: [router], stubs: { teleport: true } } })
    await flushPromises()

    await wrapper.findAll('article button').at(-1)!.trigger('click')
    await wrapper.get('[role="dialog"] button:last-child').trigger('click')
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('计划下仍有事件，无法删除')
    expect(wrapper.get('[role="alert"]').text()).toContain('先处理计划中的事件')
    expect(wrapper.text()).toContain('上传测试')
  })
})

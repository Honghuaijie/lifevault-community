// @vitest-environment jsdom
import { defineComponent, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfirmDialog from './ConfirmDialog.vue'

describe('ConfirmDialog', () => {
  it('emits confirm before closing so the parent can finish the action', async () => {
    const wrapper = mount(defineComponent({
      components: { ConfirmDialog },
      setup() {
        const open = ref(true)
        const actions: string[] = []
        return { open, actions }
      },
      template: `<ConfirmDialog v-model="open" title="确认删除" message="不可恢复" @confirm="actions.push('confirm')" @update:model-value="actions.push('update')" />`
    }))

    const confirmButton = Array.from(document.body.querySelectorAll('button')).find((button) => button.textContent === '确认')
    expect(confirmButton).not.toBeUndefined()
    await confirmButton!.click()

    expect(wrapper.vm.actions).toEqual(['confirm', 'update'])
  })

  it('closes on Escape and exposes cancel and confirm actions', async () => {
    const wrapper = mount(ConfirmDialog, {
      props: { modelValue: true, title: '确认删除', message: '不可恢复' }
    })

    const overlay = document.body.querySelector('div.fixed') as HTMLElement
    overlay.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()

    expect(wrapper.emitted('update:modelValue')).toEqual([[false]])
    expect(document.body.querySelector('button')).not.toBeNull()
    expect(Array.from(document.body.querySelectorAll('button')).some((button) => button.textContent === '确认')).toBe(true)
  })
})

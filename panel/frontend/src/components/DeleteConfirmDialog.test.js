import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DeleteConfirmDialog from './DeleteConfirmDialog.vue'

it('allows cancellation during a preview and locks both actions during submission', async () => {
  const wrapper = mount(DeleteConfirmDialog, {
    props: { show: true, confirmDisabled: true },
    global: { stubs: { Teleport: true } }
  })
  const confirm = () => wrapper.get('.delete-dialog__btn--confirm')
  const cancel = () => wrapper.get('.delete-dialog__btn--cancel')
  await confirm().trigger('click')
  await cancel().trigger('click')
  expect(wrapper.emitted('confirm')).toBeUndefined()
  expect(wrapper.emitted('cancel')).toHaveLength(1)
  await wrapper.setProps({ confirmDisabled: false })
  expect(confirm().element.disabled).toBe(false)
  await confirm().trigger('click')
  expect(wrapper.emitted('confirm')).toHaveLength(1)
  await wrapper.setProps({ loading: true })
  expect(cancel().element.disabled).toBe(true)
  expect(confirm().element.disabled).toBe(true)
  await confirm().trigger('click')
  await cancel().trigger('click')
  expect(wrapper.emitted('confirm')).toHaveLength(1)
  expect(wrapper.emitted('cancel')).toHaveLength(1)
  wrapper.unmount()
})

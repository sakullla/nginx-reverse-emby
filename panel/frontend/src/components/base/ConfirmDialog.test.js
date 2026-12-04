import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ConfirmDialog from './ConfirmDialog.vue'
import BaseModal from './BaseModal.vue'
import { useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { resetModalStack } from '../../composables/useModalStack'

const mounted = []
function track(w) {
  mounted.push(w)
  return w
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  resetModalStack()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('ConfirmDialog', () => {
  it('renders an alertdialog, focuses cancel by default, and emits confirm/cancel', async () => {
    const wrapper = track(mount(ConfirmDialog, {
      attachTo: document.body,
      props: {
        modelValue: false,
        title: '确认放弃修改',
        message: '有未保存的修改，确认放弃？',
        detail: '节点：hk-edge-1',
        confirmText: '放弃修改',
        cancelText: '继续编辑',
        tone: 'danger',
      },
    }))

    await wrapper.setProps({ modelValue: true })
    await nextTick()
    await nextTick()

    const dialog = document.querySelector('[role="alertdialog"]')
    expect(dialog).not.toBeNull()
    expect(dialog.textContent).toContain('有未保存的修改，确认放弃？')
    expect(dialog.textContent).toContain('节点：hk-edge-1')

    const cancelBtn = document.querySelector('[data-test="confirm-dialog-cancel"]')
    const confirmBtn = document.querySelector('[data-test="confirm-dialog-confirm"]')
    expect(document.activeElement).toBe(cancelBtn)
    expect(confirmBtn.classList.contains('btn--danger')).toBe(true)

    confirmBtn.click()
    await nextTick()
    expect(wrapper.emitted('confirm')).toHaveLength(1)

    cancelBtn.click()
    await nextTick()
    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.emitted('update:modelValue')).toEqual([[false]])
  })

  it('blocks closing and shows inline error while loading or failed', async () => {
    const wrapper = track(mount(ConfirmDialog, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '确认重试',
        message: '将重新下发配置',
        loading: true,
        error: '节点连接超时',
      },
    }))
    await nextTick()

    expect(document.querySelector('.confirm-dialog__error')?.textContent).toContain('节点连接超时')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(wrapper.emitted('cancel')).toBeUndefined()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('coordinates with BaseModal and useUnsavedGuard when dirty vs clean', async () => {
    let dirty = false
    const onClosed = vi.fn()
    const wrapper = track(mount({
      components: { BaseModal, ConfirmDialog },
      setup() {
        const guard = useUnsavedGuard({ isDirty: () => dirty })
        return { guard, onClosed }
      },
      template: `
        <BaseModal :model-value="true" title="编辑弹窗" :before-close="guard.guardBeforeClose" @update:model-value="onClosed">
          <p>表单内容</p>
        </BaseModal>
        <ConfirmDialog
          v-model="guard.confirmOpen.value"
          :title="guard.confirmTitle.value"
          :message="guard.confirmMessage.value"
          :confirm-text="guard.confirmText.value"
          :cancel-text="guard.cancelText.value"
          @confirm="guard.confirmLeave"
          @cancel="guard.cancelLeave"
        />
      `,
    }, { attachTo: document.body }))
    await nextTick()

    // Dirty: Escape triggers ConfirmDialog, outer modal stays open until confirmed.
    dirty = true
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.querySelector('[role="alertdialog"]')).not.toBeNull()
    expect(onClosed).not.toHaveBeenCalled()

    // Cancel keeps outer modal open
    document.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await nextTick()
    await Promise.resolve()
    expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    expect(onClosed).not.toHaveBeenCalled()

    // Trigger again and confirm leave -> resolves outer modal close
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await nextTick()
    await Promise.resolve()
    expect(onClosed).toHaveBeenCalledWith(false)

    // Clean: requestLeave proceeds immediately
    dirty = false
    const proceed = vi.fn()
    const allowed = await wrapper.vm.guard.requestLeave(proceed)
    expect(allowed).toBe(true)
    expect(proceed).toHaveBeenCalledTimes(1)
  })
})

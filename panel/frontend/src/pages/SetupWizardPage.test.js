import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SetupWizardPage from './SetupWizardPage.vue'

const routerPush = vi.fn()
const routerReplace = vi.fn()
const setToken = vi.fn()
const clearCredentials = vi.fn()
const fetchSetupStatus = vi.fn()
const completeSetup = vi.fn()
const copyText = vi.fn()
const markSetupCompleted = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush, replace: routerReplace })
}))

vi.mock('../api/setup', () => ({
  fetchSetupStatus: (...args) => fetchSetupStatus(...args),
  completeSetup: (...args) => completeSetup(...args)
}))

vi.mock('../router', () => ({
  markSetupCompleted: (...args) => markSetupCompleted(...args)
}))

vi.mock('../context/useAuthState', () => ({
  useAuthState: () => ({ setToken, clearCredentials })
}))

vi.mock('../context/ThemeContext', () => ({
  useOptionalTheme: () => null
}))

vi.mock('../utils/clipboard', () => ({
  copyText: (...args) => copyText(...args)
}))

vi.mock('../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

describe('SetupWizardPage', () => {
  beforeEach(() => {
    routerPush.mockReset().mockResolvedValue()
    routerReplace.mockReset().mockResolvedValue()
    setToken.mockReset()
    clearCredentials.mockReset()
    fetchSetupStatus.mockReset().mockResolvedValue({ ok: true, setup_required: true, completed: false })
    completeSetup.mockReset()
    copyText.mockReset().mockResolvedValue({ ok: true })
    markSetupCompleted.mockReset()
  })

  it('requires setup_code before submitting', async () => {
    const wrapper = mount(SetupWizardPage)
    await flushPromises()

    await wrapper.get('form').trigger('submit')
    expect(completeSetup).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('初始化码')
  })

  it('completes setup with auto-generated tokens, displays them once with copy buttons, and enters dashboard', async () => {
    completeSetup.mockResolvedValue({
      ok: true,
      setup_required: false,
      completed: true,
      panel_token: 'generated-panel-token-abcdefghijklmnopqrstuvwxyz',
      register_token: 'generated-register-token-abcdefghijklmnopqrstuvwxyz'
    })

    const wrapper = mount(SetupWizardPage)
    await flushPromises()

    await wrapper.get('[data-testid="setup-code-input"]').setValue('0123456789abcdef0123456789abcdef')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(completeSetup).toHaveBeenCalledWith({ setup_code: '0123456789abcdef0123456789abcdef' })
    expect(markSetupCompleted).toHaveBeenCalledTimes(1)
    expect(setToken).toHaveBeenCalledWith('generated-panel-token-abcdefghijklmnopqrstuvwxyz')
    expect(wrapper.find('[data-testid="setup-complete-card"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="generated-panel-token"]').text()).toBe('generated-panel-token-abcdefghijklmnopqrstuvwxyz')
    expect(wrapper.get('[data-testid="generated-register-token"]').text()).toBe('generated-register-token-abcdefghijklmnopqrstuvwxyz')

    await wrapper.get('[data-testid="copy-panel-token"]').trigger('click')
    await flushPromises()
    expect(copyText).toHaveBeenCalledWith('generated-panel-token-abcdefghijklmnopqrstuvwxyz')

    await wrapper.get('[data-testid="copy-register-token"]').trigger('click')
    await flushPromises()
    expect(copyText).toHaveBeenCalledWith('generated-register-token-abcdefghijklmnopqrstuvwxyz')

    await wrapper.get('[data-testid="enter-panel-btn"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ name: 'dashboard' })
  })

  it('supports optional custom tokens and validates minimum length', async () => {
    completeSetup.mockResolvedValue({
      ok: true,
      setup_required: false,
      completed: true,
      panel_token: 'custom-panel-token-123456',
      register_token: 'custom-register-token-123456'
    })

    const wrapper = mount(SetupWizardPage)
    await flushPromises()

    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    await wrapper.get('[data-testid="setup-code-input"]').setValue('abcdef0123456789abcdef0123456789')
    await wrapper.get('[data-testid="setup-panel-token-input"]').setValue('too-short')
    await wrapper.get('form').trigger('submit')
    expect(completeSetup).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('16')

    await wrapper.get('[data-testid="setup-panel-token-input"]').setValue('custom-panel-token-123456')
    await wrapper.get('[data-testid="setup-register-token-input"]').setValue('custom-register-token-123456')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(completeSetup).toHaveBeenCalledWith({
      setup_code: 'abcdef0123456789abcdef0123456789',
      panel_token: 'custom-panel-token-123456',
      register_token: 'custom-register-token-123456'
    })
  })

  it('surfaces invalid setup code and throttling errors clearly', async () => {
    const invalidErr = new Error('Invalid setup code')
    invalidErr.code = 'invalid_setup_code'
    completeSetup.mockRejectedValueOnce(invalidErr)

    const wrapper = mount(SetupWizardPage)
    await flushPromises()

    await wrapper.get('[data-testid="setup-code-input"]').setValue('badcode')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('初始化码无效')

    const throttleErr = new Error('Too many attempts')
    throttleErr.code = 'too_many_attempts'
    completeSetup.mockRejectedValueOnce(throttleErr)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('尝试次数过多')
  })

  it('redirects to login if setup is already completed on mount', async () => {
    fetchSetupStatus.mockResolvedValueOnce({ ok: true, setup_required: false, completed: true })
    mount(SetupWizardPage)
    await flushPromises()
    expect(markSetupCompleted).toHaveBeenCalled()
    expect(routerReplace).toHaveBeenCalledWith({ name: 'login' })
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SetupWizardPage from './SetupWizardPage.vue'
import { setLocale } from '../i18n'

const routerPush = vi.fn()
const routerReplace = vi.fn()
const routeState = { query: {} }
const setToken = vi.fn()
const clearCredentials = vi.fn()
const fetchSetupStatus = vi.fn()
const completeSetup = vi.fn()
const verifyToken = vi.fn()
const copyText = vi.fn()
const markSetupCompleted = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({ push: routerPush, replace: routerReplace, resolve: () => ({ matched: [{}], name: 'services' }) })
}))

vi.mock('../api', () => ({
  verifyToken: (...args) => verifyToken(...args)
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
  copyText: (...args) => copyText(...args),
  isCopyableText: (value) => Boolean(String(value || '').trim())
}))

vi.mock('../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

describe('SetupWizardPage', () => {
  beforeEach(() => {
    setLocale('zh-CN', { persist: false })
    routeState.query = {}
    routerPush.mockReset().mockResolvedValue()
    routerReplace.mockReset().mockResolvedValue()
    setToken.mockReset()
    clearCredentials.mockReset()
    fetchSetupStatus.mockReset().mockResolvedValue({ ok: true, setup_required: true, completed: false })
    completeSetup.mockReset()
    verifyToken.mockReset().mockResolvedValue(true)
    copyText.mockReset().mockResolvedValue({ ok: true })
    markSetupCompleted.mockReset()
  })

  afterEach(() => {
    setLocale('zh-CN', { persist: false })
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
    expect(wrapper.text()).not.toContain('generated-panel-token')
    expect(wrapper.text()).not.toContain('generated-register-token')
    await wrapper.get('[data-testid="setup-toggle-secrets"]').trigger('click')
    expect(wrapper.get('[data-testid="generated-panel-token"]').text()).toBe('generated-panel-token-abcdefghijklmnopqrstuvwxyz')
    expect(wrapper.get('[data-testid="generated-register-token"]').text()).toBe('generated-register-token-abcdefghijklmnopqrstuvwxyz')

    await wrapper.get('[data-testid="copy-panel-token"]').trigger('click')
    await flushPromises()
    expect(copyText).toHaveBeenCalledWith('generated-panel-token-abcdefghijklmnopqrstuvwxyz')

    await wrapper.get('[data-testid="copy-register-token"]').trigger('click')
    await flushPromises()
    expect(copyText).toHaveBeenCalledWith('generated-register-token-abcdefghijklmnopqrstuvwxyz')

    // Copy Both button copies both tokens together and checks the save checklist
    await wrapper.get('[data-testid="copy-both-tokens"]').trigger('click')
    await flushPromises()
    const bothPayload = copyText.mock.calls.at(-1)[0]
    expect(bothPayload).toContain('generated-panel-token-abcdefghijklmnopqrstuvwxyz')
    expect(bothPayload).toContain('generated-register-token-abcdefghijklmnopqrstuvwxyz')
    expect(wrapper.get('[data-testid="checklist-panel-saved"]').element.checked).toBe(true)
    expect(wrapper.get('[data-testid="checklist-register-saved"]').element.checked).toBe(true)

    await wrapper.get('[data-testid="enter-panel-btn"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ name: 'dashboard' })
  })

  it('does not sign in or claim success without tokens and ignores a second in-flight submit', async () => {
    const request = Promise.withResolvers()
    completeSetup.mockReturnValueOnce(request.promise)
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('#setup-code-input').setValue('setup-code')
    await wrapper.get('form').trigger('submit')
    await wrapper.get('form').trigger('submit')
    expect(completeSetup).toHaveBeenCalledTimes(1)
    request.resolve({ ok: true })
    await flushPromises()
    expect(markSetupCompleted).not.toHaveBeenCalled()
    expect(setToken).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="setup-complete-card"]').exists()).toBe(false)
    expect(wrapper.get('#setup-error').text()).toContain('令牌')
    wrapper.unmount()
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SetupWizardPage from './SetupWizardPage.vue'
import LoginPage from './LoginPage.vue'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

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

  it('shows a retry when setup status is unavailable and renders the form only after confirmation', async () => {
    fetchSetupStatus.mockResolvedValueOnce({ ok: false, setup_required: false })
    const wrapper = mount(SetupWizardPage)
    expect(wrapper.find('form').exists()).toBe(false)
    await flushPromises()
    expect(wrapper.find('form').exists()).toBe(false)
    expect(markSetupCompleted).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="retry-setup-status"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('form').exists()).toBe(true)
  })

  it('offers sign-in when setup was completed from another browser', async () => {
    completeSetup.mockRejectedValueOnce({ code: 'ERR_BAD_REQUEST', response: { data: { code: 'setup_already_completed' } } })
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('#setup-code-input').setValue('old-code')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="setup-submit"]').exists()).toBe(false)
    expect(wrapper.find('form').exists()).toBe(false)
    await wrapper.get('[data-testid="setup-status"] button').trigger('click')
    expect(routerReplace).toHaveBeenCalledWith({ name: 'login' })
  })

  it('requires setup_code before submitting', async () => {
    const wrapper = mount(SetupWizardPage)
    await flushPromises()

    await wrapper.get('form').trigger('submit')
    expect(completeSetup).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('安装码')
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

  it('hides generated values on demand and keeps copy and manual save status independent', async () => {
    completeSetup.mockResolvedValueOnce({
      ok: true,
      completed: true,
      panel_token: 'sample-console-credential',
      register_token: 'sample-node-credential'
    })
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    const code = wrapper.get('[data-testid="setup-code-input"]')
    expect(code.attributes('type')).toBe('password')
    await wrapper.get('[aria-controls="setup-code-input"]').trigger('click')
    expect(code.attributes('type')).toBe('text')
    await code.setValue('fixture-code')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const toggle = wrapper.get('[data-testid="setup-toggle-secrets"]')
    expect(toggle.attributes('aria-pressed')).toBe('false')
    expect(wrapper.text()).not.toContain('sample-console-credential')
    expect(wrapper.text()).not.toContain('sample-node-credential')
    const status = wrapper.get('.setup-complete [role="status"]')
    expect(status.text()).toContain('0 / 2')
    await wrapper.get('[data-testid="copy-panel-token"]').trigger('click')
    await flushPromises()
    expect(copyText).toHaveBeenCalledWith('sample-console-credential')
    expect(status.text()).toContain('1 / 2')
    await wrapper.get('[data-testid="checklist-register-saved"]').setValue(true)
    expect(status.text()).toContain('2 / 2')
    await toggle.trigger('click')
    expect(wrapper.get('[data-testid="generated-register-token"]').text()).toBe('sample-node-credential')
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(wrapper.text()).not.toContain('sample-node-credential')
    expect(status.text()).toContain('2 / 2')
    hidden.mockRestore()
    wrapper.unmount()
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
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('安装码无效')

    const throttleErr = new Error('Too many attempts')
    throttleErr.code = 'too_many_attempts'
    completeSetup.mockRejectedValueOnce(throttleErr)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain('尝试次数过多')
  })

  it.each([
    [{ response: { data: { code: 'setup_code_expired' } } }, '安装码已过期'],
    [{ code: 'ERR_NETWORK' }, '检查面板连接'],
    [{ response: { status: 502 } }, '检查面板连接']
  ])('preserves the setup draft and distinguishes unavailable servers from expired codes (%j)', async (failure, expected) => {
    completeSetup.mockRejectedValueOnce(failure)
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('#setup-code-input').setValue('fixture-code')
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    await wrapper.get('#setup-panel-token').setValue('sample-panel-credential')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('#setup-error').text()).toContain(expected)
    expect(wrapper.get('#setup-panel-token').element.value).toBe('sample-panel-credential')
    expect(wrapper.get('#setup-panel-token').attributes('type')).toBe('password')
    expect(setToken).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('allows copying the Docker lookup command and revealing only the chosen secret', async () => {
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    const command = wrapper.get('details')
    await command.get('summary').trigger('click')
    await command.get('button').trigger('click')
    expect(copyText).toHaveBeenCalledWith('docker logs nginx-reverse-emby')
    expect(completeSetup).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    const toggles = wrapper.findAll('[data-testid="setup-custom-fields"] button')
    expect(toggles[0].attributes('aria-label')).toContain('控制台登录令牌')
    expect(toggles[1].attributes('aria-label')).toContain('节点加入令牌')
    await toggles[0].trigger('click')
    expect(wrapper.get('#setup-panel-token').attributes('type')).toBe('text')
    expect(wrapper.get('#setup-register-token').attributes('type')).toBe('password')
    await wrapper.get('[data-testid="setup-mode-auto"]').setValue('auto')
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    expect(wrapper.get('#setup-panel-token').attributes('type')).toBe('password')
    wrapper.unmount()
  })

  it('associates a duplicate credential error with the register token, and drops custom values in auto mode', async () => {
    const wrapper = mount(SetupWizardPage, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('#setup-code-input').setValue('setup-code')
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    await wrapper.get('#setup-panel-token').setValue('shared-token-123456')
    await wrapper.get('#setup-register-token').setValue(' shared-token-123456 ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(completeSetup).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(wrapper.get('#setup-register-token').element)
    expect(wrapper.get('#setup-register-token').attributes('aria-describedby')).toBe('setup-error')
    expect(wrapper.get('#setup-error').text()).toContain('相同')
    expect(wrapper.get('#setup-code-input').attributes('aria-invalid')).toBeUndefined()
    await wrapper.get('[data-testid="setup-mode-auto"]').setValue('auto')
    expect(wrapper.find('#setup-error').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    expect(completeSetup).toHaveBeenCalledWith({ setup_code: 'setup-code' })
    wrapper.unmount()
  })

  it('waits for the retry delay reported by the server, including keyboard submit attempts', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
    const wrapper = mount(SetupWizardPage)
    try {
      completeSetup.mockRejectedValueOnce({ response: { status: 429, headers: { 'retry-after': '2' } } })
      await flushPromises()
      await wrapper.get('#setup-code-input').setValue('bad-code')
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      const submit = wrapper.get('[data-testid="setup-submit"]')
      expect(submit.text()).toContain('2 秒')
      expect(submit.element.disabled).toBe(true)
      await wrapper.get('#setup-code-input').setValue('corrected')
      await wrapper.get('form').trigger('submit')
      expect(completeSetup).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(2000)
      expect(submit.element.disabled).toBe(false)
      await wrapper.get('form').trigger('submit')
      expect(completeSetup).toHaveBeenLastCalledWith({ setup_code: 'corrected' })
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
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

  it('keeps the received token copyable when a response is incomplete and never checks a failed copy', async () => {
    completeSetup.mockResolvedValueOnce({ ok: true, panel_token: 'partial-panel-token' })
    copyText.mockRejectedValueOnce(new Error('clipboard unavailable'))
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('#setup-code-input').setValue('setup-code')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('未收到完整的令牌')
    expect(wrapper.find('[data-testid="copy-both-tokens"]').exists()).toBe(false)
    await wrapper.get('[data-testid="copy-panel-token"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="checklist-panel-saved"]').element.checked).toBe(false)
    expect(copyText).toHaveBeenCalledWith('partial-panel-token')
    wrapper.unmount()
  })

  it('redirects to login if setup is already completed on mount', async () => {
    fetchSetupStatus.mockResolvedValueOnce({ ok: true, setup_required: false, completed: true })
    mount(SetupWizardPage)
    await flushPromises()
    expect(markSetupCompleted).toHaveBeenCalled()
    expect(routerReplace).toHaveBeenCalledWith({ name: 'login' })
  })

  it('renders both form and completed states in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    completeSetup.mockResolvedValue({
      ok: true,
      setup_required: false,
      completed: true,
      panel_token: 'tok-en-panel-1234567890',
      register_token: 'tok-en-register-1234567890'
    })

    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="setup-mode-auto"]').setValue('auto')
    await wrapper.get('[data-testid="setup-code-input"]').setValue('0123456789abcdef0123456789abcdef')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[data-testid="setup-complete-card"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

describe('LoginPage', () => {
  beforeEach(() => {
    setLocale('zh-CN', { persist: false })
    routeState.query = {}
    routerPush.mockReset().mockResolvedValue()
    setToken.mockReset()
    clearCredentials.mockReset()
    verifyToken.mockReset()
  })

  afterEach(() => {
    setLocale('zh-CN', { persist: false })
  })

  it('preserves login flow: validates empty token, handles invalid token, and signs in to return path', async () => {
    const wrapper = mount(LoginPage)

    await wrapper.get('form').trigger('submit')
    expect(verifyToken).not.toHaveBeenCalled()
    expect(wrapper.get('#login-error').text()).toContain('请输入访问令牌')

    verifyToken.mockResolvedValueOnce(false)
    await wrapper.get('#token-input').setValue('wrong-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(clearCredentials).toHaveBeenCalledTimes(1)
    expect(setToken).not.toHaveBeenCalled()
    expect(wrapper.get('#login-error').text()).toContain('令牌无效')
    expect(wrapper.get('#token-help-panel').text()).toContain('API_TOKEN')

    routeState.query = { return: '/services' }
    verifyToken.mockResolvedValueOnce(true)
    await wrapper.get('#token-input').setValue('valid-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(setToken).toHaveBeenCalledWith('valid-token')
    expect(routerPush).toHaveBeenCalledWith('/services')
  })

  it('renders LoginPage in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(LoginPage)
    await wrapper.get('.token-help__toggle').trigger('click')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.get('.token-help__docs').attributes('href')).toMatch(/\/en\/getting-started\/deploy$/)
    expect(wrapper.text()).toContain('Sign in to NRE')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

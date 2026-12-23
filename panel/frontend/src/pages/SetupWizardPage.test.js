import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SetupWizardPage from './SetupWizardPage.vue'
import LoginPage from './LoginPage.vue'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'
import loginSource from './LoginPage.vue?raw'
import setupSource from './SetupWizardPage.vue?raw'
import authShellSource from '../components/layout/AuthShell.vue?raw'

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
  useRouter: () => ({ push: routerPush, replace: routerReplace })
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
    await wrapper.get('form .btn--full').trigger('click')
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

describe('Login and setup visual contract', () => {
  beforeEach(() => {
    setLocale('zh-CN', { persist: false })
    fetchSetupStatus.mockReset().mockResolvedValue({ ok: true, setup_required: true, completed: false })
  })

  it('uses design tokens only: no hard-coded hex or rgb colours in login, setup, and AuthShell styles', () => {
    for (const source of [loginSource, setupSource, authShellSource]) {
      const style = source.slice(source.indexOf('<style'))
      expect(style).not.toMatch(/#[0-9a-fA-F]{3,8}\b/)
      expect(style).not.toMatch(/\brgba?\(/)
    }
  })

  it('renders login in the split-console layout with routing schematic and token help disclosure', async () => {
    const wrapper = mount(LoginPage)
    expect(wrapper.find('.auth-shell--login').exists()).toBe(true)
    const schematic = wrapper.get('.auth-showcase .auth-schematic')
    expect(schematic.attributes('aria-hidden')).toBe('true')
    expect(schematic.find('svg').exists()).toBe(true)
    expect(wrapper.findAll('.login-features__item')).toHaveLength(3)
    expect(wrapper.get('.login-card h1').text()).toContain('NRE')

    const reveal = wrapper.get('.reveal-btn')
    expect(reveal.attributes('aria-label')).toBe('显示访问令牌')
    await reveal.trigger('click')
    expect(wrapper.get('#token-input').attributes('type')).toBe('text')
    expect(wrapper.get('.reveal-btn').attributes('aria-label')).toBe('隐藏访问令牌')
  })

  it('renders setup in the same split-console shell with a step indicator and labelled token mode group', async () => {
    const wrapper = mount(SetupWizardPage)
    await flushPromises()
    expect(wrapper.find('.auth-shell--setup').exists()).toBe(true)
    expect(wrapper.get('.auth-showcase .auth-schematic').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAll('.setup-steps__item')).toHaveLength(3)
    const steps = wrapper.findAll('.setup-progress__step')
    expect(steps).toHaveLength(3)
    expect(steps[2].text()).toContain('进入控制台')
    expect(wrapper.get('fieldset.setup-mode legend').text()).toBe('访问令牌')
    expect(wrapper.get('[data-testid="setup-docker-snippet"]').text()).toContain('docker logs nginx-reverse-emby')
    expect(wrapper.get('[data-testid="setup-token-roles"]').text()).toContain('控制台登录令牌')
    expect(wrapper.get('[data-testid="setup-token-roles"]').text()).toContain('节点加入令牌')

    await wrapper.get('[data-testid="setup-mode-custom"]').setValue('custom')
    const reveal = wrapper.get('[data-testid="setup-custom-fields"] .reveal-btn')
    expect(reveal.attributes('aria-label')).toBe('显示')
    await reveal.trigger('click')
    expect(wrapper.get('[data-testid="setup-panel-token-input"]').attributes('type')).toBe('text')
    expect(wrapper.get('[data-testid="setup-register-token-input"]').attributes('type')).toBe('text')
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import LoginPage from './LoginPage.vue'
import { setLocale } from '../i18n'

const { route, verifyToken, fetchPluginUIRoutes, push, setToken } = vi.hoisted(() => ({
  route: { query: { return: '/services' } },
  verifyToken: vi.fn(),
  fetchPluginUIRoutes: vi.fn(),
  push: vi.fn(),
  setToken: vi.fn()
}))

vi.mock('../api', () => ({ verifyToken, fetchPluginUIRoutes }))
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({
    push,
    resolve: (value) => ({ name: value.slice(1).split('?')[0], matched: value === '/missing' ? [] : [{}] })
  })
}))
vi.mock('../context/useAuthState', () => ({
  useAuthState: () => ({ clearCredentials: vi.fn(), setToken })
}))
vi.mock('../context/ThemeContext', () => ({ useOptionalTheme: () => null }))

describe('LoginPage verification failures', () => {
  afterEach(() => {
    vi.resetAllMocks()
    route.query.return = '/services'
    setLocale('zh-CN', { persist: false })
  })

  it.each([
    { status: 401, message: 'Request failed with status code 401' },
    { response: { status: 401, data: { message: 'Unauthorized' } } }
  ])('opens token help for a rejected sign-in and preserves the return path after a retry', async (failure) => {
    setLocale('en-US', { persist: false })
    verifyToken.mockRejectedValueOnce(failure).mockResolvedValueOnce(true)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('incorrect')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('#login-error').text()).toContain('Invalid token')
    expect(wrapper.get('#token-help-panel').text()).toContain('API_TOKEN')
    expect(setToken).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()

    await wrapper.get('#token-input').setValue('corrected')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(setToken).toHaveBeenCalledWith('corrected')
    expect(push).toHaveBeenCalledWith('/services')
    wrapper.unmount()
  })

  it.each([
    new Error('Network Error'),
    { status: 502, response: { data: { message: 'Bad Gateway' } } }
  ])('offers a connection retry without blaming the token on transport or server errors', async (failure) => {
    verifyToken.mockRejectedValueOnce(failure)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('retry-me')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('#login-error').text()).toContain('检查面板连接')
    expect(wrapper.find('#token-help-panel').exists()).toBe(false)
    expect(wrapper.get('#token-input').element.value).toBe('retry-me')
    expect(setToken).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it.each([
    'https://outside.invalid', '//outside.invalid', '/\\outside.invalid', '/\n/outside.invalid',
    '/%2Foutside.invalid', '/panel-api/plugins/allowed/../denied/', '/panel-api/auth/verify',
    '/panel-api/plugins/allowed/api/config', '/login?return=/settings', '/setup', '/missing', ['/services']
  ])('uses the overview when a return target is not a console destination (%j)', async (destination) => {
    route.query.return = destination
    verifyToken.mockResolvedValueOnce(true)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('valid')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(push).toHaveBeenCalledWith({ name: 'dashboard' })
    expect(fetchPluginUIRoutes).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('preserves a known detail and its filters when returning after sign-in', async () => {
    route.query.return = '/services/17?tab=diagnostics&agent_id=edge%201#checks'
    verifyToken.mockResolvedValueOnce(true)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('valid')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(push).toHaveBeenCalledWith(route.query.return)
    wrapper.unmount()
  })

  it.each([
    ['/panel-api/plugins/allowed/reports?range=day', true],
    ['/panel-api/plugins/allowed-other/reports', false],
    ['/panel-api/plugins/private/', false]
  ])('returns only to plugin pages currently available to the signed-in account (%s)', async (target, allowed) => {
    route.query.return = target
    verifyToken.mockResolvedValueOnce(true)
    fetchPluginUIRoutes.mockResolvedValueOnce([{ href: '/panel-api/plugins/allowed/' }])
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('valid')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(fetchPluginUIRoutes).toHaveBeenCalledOnce()
    if (allowed) {
      // The browser takes over for a permitted plugin document.
      expect(wrapper.find('#login-error').exists()).toBe(false)
      expect(push).not.toHaveBeenCalled()
    } else {
      expect(push).toHaveBeenCalledWith({ name: 'dashboard' })
    }
    wrapper.unmount()
  })

  it.each([
    [401, 'token_expired', '已过期'], [403, 'forbidden', '无权登录'], [429, 'rate_limited', '尝试次数过多']
  ])('explains a %s failure without exposing raw server text', async (status, code, message) => {
    verifyToken.mockRejectedValueOnce({ response: { status, data: { code, message: 'hidden-staff-detail' } } })
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('pending')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('#login-error').text()).toContain(message)
    expect(wrapper.text()).not.toContain('hidden-staff-detail')
    expect(setToken).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('opens sign-in instructions without losing the current token or submitting the form', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('pending')
    const toggle = wrapper.get('.token-help__toggle')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-controls')).toBe('token-help-panel')
    expect(wrapper.get('#token-help-panel').text()).toContain('API_TOKEN')
    expect(wrapper.get('#token-help-panel').text()).toContain('sign-in token')
    await toggle.trigger('click')
    expect(wrapper.find('#token-help-panel').exists()).toBe(false)
    expect(wrapper.get('#token-input').element.value).toBe('pending')
    expect(verifyToken).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('conceals the token on submit, ignores duplicate requests and does not sign in after leaving', async () => {
    const verification = Promise.withResolvers()
    verifyToken.mockReturnValueOnce(verification.promise)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue(' one-token ')
    await wrapper.get('.reveal-btn').trigger('click')
    expect(wrapper.get('#token-input').attributes('type')).toBe('text')
    await wrapper.get('form').trigger('submit')
    await wrapper.get('form').trigger('submit')
    expect(verifyToken).toHaveBeenCalledTimes(1)
    expect(verifyToken).toHaveBeenCalledWith('one-token')
    expect(wrapper.get('#token-input').attributes('type')).toBe('password')
    wrapper.unmount()
    verification.resolve(true)
    await flushPromises()
    expect(setToken).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
  })

  it('selects a rejected token for quick replacement, preserving the entered value', async () => {
    verifyToken.mockResolvedValueOnce(false)
    const wrapper = mount(LoginPage, { attachTo: document.body })
    const input = wrapper.get('#token-input')
    await input.setValue('not-valid')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(document.activeElement).toBe(input.element)
    expect(input.element.selectionStart).toBe(0)
    expect(input.element.selectionEnd).toBe('not-valid'.length)
    expect(input.attributes('aria-invalid')).toBe('true')
    await input.setValue('new-token')
    expect(input.attributes('aria-invalid')).toBeUndefined()
    expect(wrapper.find('#login-error').exists()).toBe(false)
    wrapper.unmount()
  })
})

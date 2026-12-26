import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import LoginPage from './LoginPage.vue'
import { setLocale } from '../i18n'

const { verifyToken, push, setToken } = vi.hoisted(() => ({
  verifyToken: vi.fn(),
  push: vi.fn(),
  setToken: vi.fn()
}))

vi.mock('../api', () => ({ verifyToken }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { return: '/services' } }),
  useRouter: () => ({ push })
}))
vi.mock('../context/useAuthState', () => ({
  useAuthState: () => ({ clearCredentials: vi.fn(), setToken })
}))
vi.mock('../context/ThemeContext', () => ({ useOptionalTheme: () => null }))

describe('LoginPage verification failures', () => {
  afterEach(() => {
    vi.resetAllMocks()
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

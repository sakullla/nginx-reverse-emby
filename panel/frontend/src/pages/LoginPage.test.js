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

  it('shows product value chips and visibly accessible token help with a copyable docker logs snippet', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(LoginPage)
    const chips = wrapper.get('[data-testid="login-value-chips"]')
    expect(chips.text()).toContain('Emby / Jellyfin Ready')
    expect(chips.text()).toContain('Auto HTTPS')
    expect(chips.text()).toContain('Multi-Node Relay')

    const tokenHelp = wrapper.get('[data-testid="login-token-help"]')
    expect(tokenHelp.get('[data-testid="command-snippet"]').text()).toContain('docker logs nginx-reverse-emby')
    expect(wrapper.find('#token-help-panel').exists()).toBe(false)

    await wrapper.get('.token-help__toggle').trigger('click')
    expect(wrapper.get('#token-help-panel').text()).toContain('API_TOKEN')
    wrapper.unmount()
  })
})

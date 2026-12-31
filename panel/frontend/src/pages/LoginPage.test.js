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

  it('returns to the original investigation after correcting a rejected token', async () => {
    route.query.return = '/services/17?tab=diagnostics&agent_id=edge%201#checks'
    const failure = { response: { status: 401, data: { message: 'Unauthorized' } } }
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
    expect(wrapper.get('#token-input').element.value).toBe('incorrect')
    expect(wrapper.get('#login-error').text()).not.toContain('Unauthorized')

    await wrapper.get('#token-input').setValue('corrected')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(setToken).toHaveBeenCalledWith('corrected')
    expect(push).toHaveBeenCalledWith(route.query.return)
    wrapper.unmount()
  })

  it('rejects encoded external return paths after a successful sign-in', async () => {
    route.query.return = '/%2Foutside.invalid'
    verifyToken.mockResolvedValueOnce(true)
    const wrapper = mount(LoginPage)
    await wrapper.get('#token-input').setValue('valid')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(push).toHaveBeenCalledWith({ name: 'dashboard' })
    expect(fetchPluginUIRoutes).not.toHaveBeenCalled()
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
})

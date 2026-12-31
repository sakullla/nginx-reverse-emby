import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import LoginPage from '../pages/LoginPage.vue'
import { ThemeProvider } from './ThemeContext'
import { clearCredentials, setSessionToken } from '../api/authState'
import { DOC_LINKS } from '../constants/docLinks'

const { push, login, verifyToken } = vi.hoisted(() => ({
  push: vi.fn(),
  login: vi.fn(),
  verifyToken: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => ({ query: {} })
}))

vi.mock('../api', () => ({ verifyToken }))
vi.mock('../api/access', () => ({ login }))

describe('LoginPage', () => {
  beforeEach(() => {
    clearCredentials()
    localStorage.clear()
    push.mockReset()
    login.mockReset()
    verifyToken.mockReset()
  })

  it('renders a token-only form without account login controls', () => {
    const wrapper = mount(LoginPage)

    expect(wrapper.find('#username-input').exists()).toBe(false)
    expect(wrapper.find('#password-input').exists()).toBe(false)
    expect(wrapper.find('.login-mode').exists()).toBe(false)
    expect(wrapper.findAll('button').some((button) => button.text() === '账号密码')).toBe(false)
    expect(wrapper.get('#token-input').attributes('type')).toBe('password')
    expect(wrapper.get('button[type="submit"]').text()).toBe('登录控制台')
  })

  it('reveals where the access token comes from without changing the login flow', async () => {
    const wrapper = mount(LoginPage)

    const toggle = wrapper.get('.token-help__toggle')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('#token-help-panel').exists()).toBe(false)

    await toggle.trigger('click')

    expect(toggle.attributes('aria-expanded')).toBe('true')
    const panel = wrapper.get('#token-help-panel')
    expect(panel.text()).toContain('Linux 脚本')
    expect(panel.text()).toContain('安装码只在首次设置时使用')
    expect(panel.text()).toContain('.env')
    expect(panel.text()).toContain('API_TOKEN')
    const docsLink = panel.get('a')
    expect(docsLink.attributes('href')).toBe(DOC_LINKS.deploy)
    expect(docsLink.attributes('target')).toBe('_blank')
    expect(docsLink.attributes('rel').split(' ')).toEqual(expect.arrayContaining(['noopener', 'noreferrer']))
    expect(verifyToken).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
  })

  it('enters the panel after a valid access token and does not call account login', async () => {
    setSessionToken('stale-session')
    verifyToken.mockResolvedValue(true)
    const wrapper = mount(LoginPage)

    await wrapper.get('#token-input').setValue('panel-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(login).not.toHaveBeenCalled()
    expect(verifyToken).toHaveBeenCalledWith('panel-token')
    expect(localStorage.getItem('panel_session')).toBeNull()
    expect(localStorage.getItem('panel_token')).toBe('panel-token')
    expect(push).toHaveBeenCalledWith({ name: 'dashboard' })
  })

  it('stays on the login page with a visible error when the token is empty', async () => {
    const wrapper = mount(LoginPage)

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(verifyToken).not.toHaveBeenCalled()
    expect(login).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
    expect(wrapper.get('#login-error').text()).toBe('请输入访问令牌')
  })

  it('stays on the login page with a visible error when the token is invalid', async () => {
    verifyToken.mockResolvedValue(false)
    const wrapper = mount(LoginPage)

    await wrapper.get('#token-input').setValue('bad-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(verifyToken).toHaveBeenCalledWith('bad-token')
    expect(login).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
    expect(localStorage.getItem('panel_token')).toBeNull()
    expect(wrapper.get('#login-error').text()).toContain('令牌无效')
    expect(wrapper.get('.token-help__toggle').attributes('aria-expanded')).toBe('true')
  })

  it.each(['令牌已过期', 'Token expired'])('recognizes the legacy expiration response %s without echoing raw text', async (message) => {
    verifyToken.mockRejectedValue({ response: { data: { message } } })
    const wrapper = mount(LoginPage)

    await wrapper.get('#token-input').setValue('expired-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(push).not.toHaveBeenCalled()
    expect(wrapper.get('#login-error').text()).toContain('已过期')
    expect(wrapper.get('#login-error').text()).toContain('获取新令牌')
    expect(wrapper.get('#token-input').attributes('aria-invalid')).toBe('true')
    expect(localStorage.getItem('panel_token')).toBeNull()
  })

  it('sets aria-describedby on token input only when an error exists', async () => {
    const wrapper = mount(LoginPage)
    const input = wrapper.get('#token-input')

    expect(input.attributes('aria-describedby')).toBeUndefined()
    expect(input.attributes('aria-invalid')).toBeUndefined()

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(input.attributes('aria-describedby')).toBe('login-error')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('#login-error').text()).toBe('请输入访问令牌')
  })

  it('omits ThemeSelector safely without ThemeProvider and enables theme switching inside ThemeProvider', async () => {
    const standalone = mount(LoginPage)
    expect(standalone.find('.theme-selector').exists()).toBe(false)

    const ThemedHost = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(LoginPage) })
      }
    })
    const themed = mount(ThemedHost)

    const trigger = themed.get('.theme-trigger')
    await trigger.trigger('click')
    const darkOption = themed.findAll('[role="menuitemradio"]').find((btn) => btn.text().includes('深色'))
    expect(darkOption).toBeTruthy()

    await darkOption.trigger('click')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')

    await trigger.trigger('click')
    const orangeOption = themed.get('[data-accent-option="orange"]')
    await orangeOption.trigger('click')
    expect(document.documentElement.getAttribute('data-accent')).toBe('orange')
    expect(localStorage.getItem('theme_accent')).toBe('orange')
  })
})

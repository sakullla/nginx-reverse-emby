import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive } from 'vue'
import { parse } from '@vue/compiler-sfc'
import AppShell from './AppShell.vue'
import appShellSource from './AppShell.vue?raw'
import AuthShell from './AuthShell.vue'
import authShellSource from './AuthShell.vue?raw'
import { ThemeProvider } from '../../context/ThemeContext'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const route = reactive({ path: '/', fullPath: '/', name: 'dashboard', meta: {} })
const push = vi.fn()
const startCreate = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
  RouterView: { name: 'RouterView', template: '<div data-test="router-view" />' },
}))

let wrapper

function mountShell() {
  wrapper = mount(AppShell, {
    global: {
      stubs: {
        RouterView: defineComponent({
          setup(_, { slots }) {
            const Component = defineComponent({
              setup(_, { expose }) {
                expose({ startCreate })
                return () => h('div')
              }
            })
            return () => slots.default({ Component })
          }
        }),
        TopBar: { name: 'TopBar', props: ['scrolled', 'helpOpen'], emits: ['open-search', 'open-help'], template: '<header data-test="topbar" :data-scrolled="String(Boolean(scrolled))" />' },
        Sidebar: { name: 'Sidebar', template: '<aside data-test="sidebar"><slot name="search" :collapsed="false" /><slot name="account" :collapsed="false" /></aside>' },
        ShellSearch: { name: 'ShellSearch', props: ['iconOnly'], emits: ['open-search'], template: '<button data-test="search" />' },
        AccountMenu: { name: 'AccountMenu', props: ['placement', 'compact'], template: '<div data-test="account" />' },
        HelpEntry: { name: 'HelpEntry', props: ['open'], emits: ['open'], template: '<div data-test="help" />' },
        ShellHelp: { name: 'ShellHelp', props: ['modelValue'], emits: ['update:modelValue'], template: '<div />' },
        ShellLocation: true,
        BottomNav: true,
        GlobalSearch: { name: 'GlobalSearch', props: ['open'], emits: ['update:open', 'create-resource', 'open-help'], template: '<div />' },
        OperationTracker: true,
        OperationStatusList: { name: 'OperationStatusList', template: '<div data-test="global-operation-status-list" />' },
      },
    },
  })
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  vi.unstubAllGlobals()
  localStorage.removeItem('theme')
  localStorage.removeItem('theme_accent')
  delete document.documentElement.dataset.theme
  delete document.documentElement.dataset.accent
  setLocale('zh-CN', { persist: false })
  route.name = 'dashboard'
  route.path = '/'
  route.fullPath = '/'
  push.mockReset()
  startCreate.mockReset()
})

describe('AppShell global OperationStatusList mounting', () => {
  it('runs a requested creation once, preserves the current list and respects navigation guards', async () => {
    const shell = mountShell()
    const search = shell.findComponent({ name: 'GlobalSearch' })
    push.mockImplementation(async ({ name }) => { route.name = name })
    search.vm.$emit('create-resource', 'agents')
    await flushPromises()
    expect(push).toHaveBeenCalledWith({ name: 'agents' })
    expect(startCreate).toHaveBeenCalledTimes(1)
    search.vm.$emit('create-resource', 'agents')
    await flushPromises()
    expect(startCreate).toHaveBeenCalledTimes(2)
    expect(push).toHaveBeenCalledTimes(1)
    push.mockResolvedValueOnce(new Error('Navigation cancelled'))
    search.vm.$emit('create-resource', 'certs')
    await flushPromises()
    expect(startCreate).toHaveBeenCalledTimes(2)
    route.name = 'certs'
    await nextTick()
    expect(startCreate).toHaveBeenCalledTimes(2)
  })

  it('renders OperationStatusList on routes without a local OperationStatusList', async () => {
    const w = mountShell()

    for (const routeName of ['dashboard', 'services', 'service-detail', 'pki', 'egress-profiles', 'plugins', 'plugin-detail', 'plugin-marketplace', 'settings']) {
      route.name = routeName
      await nextTick()
      expect(w.find('[data-test="global-operation-status-list"]').exists(), routeName).toBe(true)
    }
  })

  it('omits global OperationStatusList on routes that already render a local one', async () => {
    const w = mountShell()

    for (const routeName of ['agents', 'agent-detail', 'certs', 'relay-listeners']) {
      route.name = routeName
      await nextTick()
      expect(w.find('[data-test="global-operation-status-list"]').exists(), routeName).toBe(false)
    }
  })

  it('lets a route opt out with meta.localOperationList', async () => {
    const w = mountShell()
    route.name = 'services'
    route.meta = { localOperationList: true }
    await nextTick()
    expect(w.find('[data-test="global-operation-status-list"]').exists()).toBe(false)
    route.meta = {}
  })

  it('carries search, account and help in the desktop sidebar instead of a top bar', async () => {
    const w = mountShell()
    const sidebar = w.get('[data-test="sidebar"]')
    expect(w.findComponent({ name: 'TopBar' }).exists()).toBe(false)
    expect(sidebar.find('[data-test="account"]').exists()).toBe(true)
    expect(sidebar.find('[data-test="help"]').exists()).toBe(true)
    expect(w.findComponent({ name: 'GlobalSearch' }).props('open')).toBe(false)
    w.findComponent({ name: 'ShellSearch' }).vm.$emit('open-search')
    await nextTick()
    expect(w.findComponent({ name: 'GlobalSearch' }).props('open')).toBe(true)
  })

  it('keeps the same help session across layout changes and accepts help requests from the palette', async () => {
    vi.stubGlobal('innerWidth', 1280)
    const shell = mountShell()
    const help = () => shell.getComponent({ name: 'ShellHelp' })
    const first = help().vm
    shell.getComponent({ name: 'HelpEntry' }).vm.$emit('open')
    await nextTick()
    expect(help().props('modelValue')).toBe(true)
    vi.stubGlobal('innerWidth', 800)
    window.dispatchEvent(new Event('resize'))
    await nextTick()
    expect(help().vm).toBe(first)
    const top = shell.getComponent({ name: 'TopBar' })
    expect(top.props('helpOpen')).toBe(true)
    help().vm.$emit('update:modelValue', false)
    await nextTick()
    expect(top.props('helpOpen')).toBe(false)
    shell.getComponent({ name: 'GlobalSearch' }).vm.$emit('open-help')
    await nextTick()
    expect(help().props('modelValue')).toBe(true)
  })

  it('passes scrolled state to the mobile TopBar as main content scrolls and resets on route change', async () => {
    vi.stubGlobal('innerWidth', 800)
    const w = mountShell()
    expect(w.find('[data-test="sidebar"]').exists()).toBe(false)
    const main = w.get('#main-content')
    const topBar = () => w.findComponent({ name: 'TopBar' })

    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 4
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 12
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(true)

    main.element.scrollTop = 0
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 48
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(true)

    main.element.scrollTop = 0
    route.path = '/services'
    route.fullPath = '/services'
    route.name = 'services'
    await flushPromises()
    expect(topBar().props('scrolled')).toBe(false)
  })

  it('removes the top atmosphere glow layer from .app-main, uses a crisp 1px desktop divider, and exposes a desktop one-click light/dark toggle in the sidebar account area', async () => {
    const css = parse(appShellSource).descriptor.styles.map((style) => style.content).join('\n')
    expect(css).not.toMatch(/\.app-main::before/)
    expect(css).not.toMatch(/--gradient-atmosphere/)
    expect(css).toMatch(/\.app-main\s*\{[^}]*border-left:\s*1px solid var\(--color-sidebar-border\)/)

    localStorage.setItem('theme', 'light')
    wrapper = mount(defineComponent({
      setup: () => () => h(ThemeProvider, null, { default: () => h(AppShell) })
    }), {
      global: {
        stubs: {
          RouterView: { name: 'RouterView', template: '<div />' },
          TopBar: { name: 'TopBar', props: ['scrolled'], template: '<header data-test="topbar" />' },
          Sidebar: { name: 'Sidebar', template: '<aside data-test="sidebar"><slot name="search" :collapsed="false" /><slot name="account" :collapsed="false" /></aside>' },
          ShellSearch: true,
          AccountMenu: true,
          HelpEntry: true,
          ShellLocation: true,
          BottomNav: true,
          GlobalSearch: true,
          OperationTracker: true,
          OperationStatusList: true,
        },
      },
    })

    const toggle = wrapper.get('[data-testid="sidebar-theme-toggle"]')
    expect(toggle.attributes('aria-pressed')).toBe('false')
    expect(toggle.attributes('aria-label')).toBe('切换为深色')

    await toggle.trigger('click')
    await nextTick()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    expect(toggle.attributes('aria-label')).toBe('切换为浅色')

    setLocale('en-US', { persist: false })
    await nextTick()
    expect(toggle.attributes('aria-label')).toBe('Switch to light')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await toggle.trigger('click')
    await nextTick()
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(toggle.attributes('aria-label')).toBe('Switch to dark')
  })
})

describe('AuthShell clean minimalist facade, tools stacking and theme selector', () => {
  it('renders a calm two-column frame without heavy dot-matrix or grid overlays and elevates .auth-tools above .auth-card', async () => {
    const css = parse(authShellSource).descriptor.styles.map((style) => style.content).join('\n')
    const toolsRule = css.match(/\.auth-tools\s*\{([^}]*)\}/)
    const cardRule = css.match(/\.auth-card\s*\{([^}]*)\}/)

    expect(toolsRule?.[1]).toMatch(/position:\s*relative/)
    expect(toolsRule?.[1]).toMatch(/z-index:\s*var\(--z-dropdown\)/)
    expect(cardRule?.[1] || '').not.toMatch(/z-index:/)
    expect(css).not.toMatch(/\.auth-card::before/)
    expect(css).not.toMatch(/\.auth-intro::before/)
    expect(css).not.toMatch(/--gradient-atmosphere/)
    expect(css).not.toMatch(/radial-gradient|linear-gradient/)

    localStorage.setItem('theme', 'light')
    localStorage.setItem('theme_accent', 'blue')

    for (const setup of [false, true]) {
      wrapper = mount(defineComponent({
        setup: () => () => h(ThemeProvider, null, {
          default: () => h(AuthShell, { title: setup ? 'Set up console' : 'Sign in to NRE', setup }, {
            default: () => h('form', { 'data-testid': 'auth-form' }, 'form')
          })
        })
      }), { attachTo: document.body })

      expect(wrapper.find('[data-testid="auth-frame"]').exists()).toBe(true)
      expect(wrapper.text()).toContain('media.example.com')
      expect(wrapper.text()).toContain('Emby')

      const tools = wrapper.get('.auth-tools')
      const trigger = tools.get('.theme-trigger')
      await trigger.trigger('click')
      await nextTick()

      const menu = tools.get('.theme-menu')
      expect(menu.findAll('[data-theme-option]').map((el) => el.attributes('data-theme-option'))).toEqual(['system', 'light', 'dark'])
      expect(menu.findAll('[data-accent-option]').map((el) => el.attributes('data-accent-option'))).toEqual(['blue', 'green', 'violet', 'orange', 'graphite'])

      await menu.get('[data-theme-option="dark"]').trigger('click')
      await nextTick()
      expect(document.documentElement.dataset.theme).toBe('dark')

      await trigger.trigger('click')
      await nextTick()
      await tools.get('[data-accent-option="violet"]').trigger('click')
      await nextTick()
      expect(document.documentElement.dataset.accent).toBe('violet')

      setLocale('en-US', { persist: false })
      await nextTick()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
      setLocale('zh-CN', { persist: false })

      wrapper.unmount()
      wrapper = null
    }
  })
})

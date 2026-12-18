import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive, ref } from 'vue'
import TopBar from './TopBar.vue'
import HelpDrawer from '../help/HelpDrawer.vue'
import { BRAND_NAME } from '../../constants/brand'
import { ThemeProvider } from '../../context/ThemeContext'
import { locale, setLocale } from '../../i18n'

const route = reactive({ name: 'dashboard', path: '/', meta: { title: '概览', titleKey: 'routes.dashboard' } })
const replace = vi.fn()

vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal()),
  useRoute: () => route,
  useRouter: () => ({ replace, push: vi.fn() }),
  RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to?.path"><slot /></a>' }
}))

const apiMocks = vi.hoisted(() => ({
  fetchAgents: vi.fn(async () => []),
  fetchAllServices: vi.fn(async () => [])
}))

vi.mock('../../api', () => ({
  verifyToken: vi.fn(),
  fetchAgents: (...args) => apiMocks.fetchAgents(...args),
  fetchAllServices: (...args) => apiMocks.fetchAllServices(...args)
}))
vi.mock('../../api/access', () => ({ logout: vi.fn(async () => undefined) }))
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: ref({ username: 'admin' }) })
}))

const RouterLinkStub = { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to?.path"><slot /></a>' }
const mounted = []

function mountTopBar(props = {}) {
  const wrapper = mount(TopBar, {
    props,
    attachTo: document.body,
    global: {
      stubs: { BrandMark: true },
      components: { RouterLink: RouterLinkStub }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

function mountThemedTopBar() {
  const wrapper = mount(defineComponent({ setup: () => () => h(ThemeProvider, null, { default: () => h(TopBar) }) }), {
    attachTo: document.body,
    global: { stubs: { BrandMark: true }, components: { RouterLink: RouterLinkStub } }
  })
  mounted.push(wrapper)
  return wrapper
}

function setRoute(next) {
  route.name = next.name
  route.path = next.path
  route.meta = next.meta
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  setRoute({ name: 'dashboard', path: '/', meta: { title: '概览', titleKey: 'routes.dashboard' } })
  setLocale('zh-CN', { persist: false })
  localStorage.removeItem('theme')
  localStorage.removeItem('theme_accent')
  document.body.innerHTML = ''
  replace.mockClear()
  apiMocks.fetchAgents.mockReset().mockImplementation(async () => [])
  apiMocks.fetchAllServices.mockReset().mockImplementation(async () => [])
  vi.restoreAllMocks()
})

describe('TopBar title and breadcrumb', () => {
  it('shows the page title instead of the brand on desktop', () => {
    const wrapper = mountTopBar()
    expect(wrapper.find('.topbar__brand').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(BRAND_NAME)
    expect(wrapper.find('[aria-current="page"]').text()).toBe('概览')
  })

  it('renders only the primary title segment for nested titles', () => {
    setRoute({ name: 'certs', path: '/certs', meta: { title: '证书中心 · 公网证书', titleKey: 'routes.certs' } })
    const wrapper = mountTopBar()
    expect(wrapper.find('.topbar__crumb--muted').exists()).toBe(false)
    expect(wrapper.find('[aria-current="page"]').text()).toBe('证书中心')
  })

  it.each([
    ['pki', '/pki', 'routes.pki', '高级', '内部 PKI'],
    ['egress-profiles', '/egress-profiles', 'routes.egressProfiles', '高级', '出口 Profile'],
    ['relay-listeners', '/relay-listeners', 'routes.relayListeners', '高级', 'Relay 监听器'],
  ])('shows the Advanced group as an unlinked section for %s', (name, path, titleKey, section, title) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountTopBar()
    const muted = wrapper.get('.topbar__crumb--muted')
    expect(muted.text()).toBe(section)
    expect(muted.element.tagName).toBe('SPAN')
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it.each([
    ['notifications', '/notifications', 'routes.notifications', '通知中心'],
    ['plugins', '/plugins', 'routes.plugins', '已安装插件'],
    ['logs', '/logs', 'routes.logs', '日志中心'],
  ])('shows no section for the flat secondary page %s', (name, path, titleKey, title) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountTopBar()
    expect(wrapper.find('.topbar__crumb--muted').exists()).toBe(false)
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it.each([
    ['service-detail', '/services/12', 'routes.serviceDetail', '服务详情', '服务', '/services'],
    ['plugin-repositories', '/plugins/repositories', 'routes.pluginRepositories', '插件仓库', '插件市场', '/plugins/marketplace'],
    ['agent-detail', '/agents/local', 'routes.agentDetail', '节点详情', '节点', '/agents'],
  ])('links the sub-page %s back to its list', (name, path, titleKey, title, section, href) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountTopBar()
    const link = wrapper.get('a.topbar__crumb--muted')
    expect(link.text()).toBe(section)
    expect(link.attributes('href')).toBe(href)
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it('does not fall back to the brand name when a route has no title', () => {
    setRoute({ name: 'unknown', path: '/x', meta: {} })
    const wrapper = mountTopBar()
    expect(wrapper.find('.topbar__crumbs').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(BRAND_NAME)
  })

  it('shows the brand only in compact (mobile) mode', () => {
    const wrapper = mountTopBar({ compact: true })
    expect(wrapper.find('.topbar__name').text()).toBe(BRAND_NAME)
    expect(wrapper.find('.topbar__crumbs').exists()).toBe(false)
  })

  it('every named app route defines a title for the breadcrumb', async () => {
    const { default: router } = await import('../../router/index.js')
    const named = router.getRoutes().filter((r) => r.name && r.name !== 'login')
    expect(named.length).toBeGreaterThan(0)
    for (const r of named) {
      expect(r.meta?.title, `route ${String(r.name)} needs meta.title`).toBeTruthy()
    }
    expect(router.getRoutes().find((r) => r.name === 'dashboard')?.meta?.title).toBe('概览')
  })
})

describe('TopBar actions', () => {
  it('emits open-search from the search button, which advertises Ctrl/Cmd+K and /', async () => {
    const wrapper = mountTopBar()
    const search = wrapper.get('[data-testid="topbar-search"]')
    expect(search.attributes('aria-label')).toBe('全局搜索')
    expect(search.attributes('aria-keyshortcuts')).toContain('Control+K')
    expect(search.attributes('aria-keyshortcuts')).toContain('/')
    await search.trigger('click')
    expect(wrapper.emitted('open-search')).toHaveLength(1)
  })

  it('opens the global help drawer from any page', async () => {
    setRoute({ name: 'services', path: '/services', meta: { title: '服务', titleKey: 'routes.services' } })
    const wrapper = mountTopBar()
    const help = wrapper.get('[data-testid="help-entry-btn"]')
    expect(help.attributes('aria-label')).toBe('帮助')
    await help.trigger('click')
    await flushPromises()
    expect(help.attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[data-testid="help-drawer"]')).toBeTruthy()
  })

  it('shows onboarding progress in the help drawer, loaded when it opens', async () => {
    apiMocks.fetchAgents.mockResolvedValueOnce([{ id: 'local', status: 'online' }])
    apiMocks.fetchAllServices.mockResolvedValueOnce([{ id: 1, kind: 'web', client_check: { confirmed: false } }])
    const wrapper = mountTopBar()
    expect(apiMocks.fetchAgents).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.fetchAgents).toHaveBeenCalledTimes(1)
    const section = document.body.querySelector('[data-testid="help-onboarding-section"]')
    expect(section.textContent).toContain('已完成 2/3')
  })

  it('counts confirmed access as the third onboarding step', async () => {
    apiMocks.fetchAgents.mockResolvedValueOnce([{ id: 'local', status: 'online' }])
    apiMocks.fetchAllServices.mockResolvedValueOnce([{ id: 1, kind: 'web', client_check: { confirmed: true } }])
    const wrapper = mountTopBar()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="help-onboarding-section"]').textContent).toContain('已完成 3/3')
  })

  it('omits onboarding progress when it cannot be loaded', async () => {
    apiMocks.fetchAgents.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountTopBar()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    const section = document.body.querySelector('[data-testid="help-onboarding-section"]')
    expect(section).toBeTruthy()
    expect(section.textContent).not.toContain('/3')
  })
})

describe('TopBar onboarding progress cache', () => {
  const agentsWith = (web) => [{ id: 'local', status: 'online', services_count: { web, port: 0 } }]

  async function toggleHelp(wrapper) {
    const help = wrapper.get('[data-testid="help-entry-btn"]')
    if (help.attributes('aria-expanded') === 'true') {
      wrapper.findComponent(HelpDrawer).vm.$emit('update:modelValue', false)
      await flushPromises()
      expect(help.attributes('aria-expanded')).toBe('false')
    }
    await help.trigger('click')
    await flushPromises()
  }

  function progressText() {
    return document.body.querySelector('[data-testid="help-onboarding-section"]').textContent
  }

  it('reuses the service scan when the drawer reopens with unchanged service totals', async () => {
    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(1))
    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1, client_check: { confirmed: true } }])
    const wrapper = mountTopBar()
    await toggleHelp(wrapper)
    expect(progressText()).toContain('3/3')
    await toggleHelp(wrapper)
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAgents).toHaveBeenCalledTimes(3)
    expect(apiMocks.fetchAllServices).toHaveBeenCalledTimes(1)
    expect(progressText()).toContain('3/3')
  })

  it('rescans services when the per-agent service total changes', async () => {
    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(1))
    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1, client_check: { confirmed: false } }])
    const wrapper = mountTopBar()
    await toggleHelp(wrapper)
    expect(progressText()).toContain('2/3')

    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(2))
    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1 }, { id: 2, client_check: { confirmed: true } }])
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAllServices).toHaveBeenCalledTimes(2)
    expect(progressText()).toContain('3/3')
  })

  it('rescans services once the cached scan is stale', async () => {
    let now = 1_000_000
    vi.spyOn(Date, 'now').mockImplementation(() => now)
    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(1))
    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1, client_check: { confirmed: false } }])
    const wrapper = mountTopBar()
    await toggleHelp(wrapper)
    expect(progressText()).toContain('2/3')

    // Access confirmed without changing the service count: picked up after the TTL.
    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1, client_check: { confirmed: true } }])
    now += 10_000
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAllServices).toHaveBeenCalledTimes(1)
    expect(progressText()).toContain('2/3')
    now += 30_000
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAllServices).toHaveBeenCalledTimes(2)
    expect(progressText()).toContain('3/3')
  })

  it('does not cache a failed service scan', async () => {
    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(1))
    apiMocks.fetchAllServices.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountTopBar()
    await toggleHelp(wrapper)
    expect(progressText()).not.toContain('/3')

    apiMocks.fetchAllServices.mockImplementation(async () => [{ id: 1, client_check: { confirmed: false } }])
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAllServices).toHaveBeenCalledTimes(2)
    expect(progressText()).toContain('2/3')
  })

  it('still counts services from agent totals when the scan returns none', async () => {
    apiMocks.fetchAgents.mockImplementation(async () => agentsWith(3))
    apiMocks.fetchAllServices.mockImplementation(async () => [])
    const wrapper = mountTopBar()
    await toggleHelp(wrapper)
    expect(progressText()).toContain('2/3')
  })
})

describe('TopBar avatar menu', () => {
  async function openMenu(wrapper) {
    const trigger = wrapper.get('[data-testid="topbar-account"]')
    await trigger.trigger('click')
    await flushPromises()
    return { trigger, menu: wrapper.get('[data-testid="topbar-account-menu"]') }
  }

  it('holds theme mode, accent, language, settings and logout', async () => {
    const wrapper = mountThemedTopBar()
    const { trigger, menu } = await openMenu(wrapper)
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(menu.attributes('role')).toBe('menu')
    expect(menu.text()).toContain('admin')
    expect(menu.findAll('[data-theme-option]').map((el) => el.attributes('data-theme-option'))).toEqual(['system', 'light', 'dark'])
    expect(menu.findAll('[data-accent-option]').map((el) => el.attributes('data-accent-option'))).toEqual(['indigo', 'sakura', 'green', 'ocean'])
    expect(menu.find('[data-testid="lang-option-zh-CN"]').exists()).toBe(true)
    expect(menu.find('[data-testid="lang-option-en-US"]').exists()).toBe(true)
    expect(menu.get('[data-testid="topbar-settings"]').attributes('href')).toBe('/settings')
    expect(menu.find('[data-testid="topbar-logout"]').exists()).toBe(true)
    // First item receives focus.
    expect(document.activeElement).toBe(menu.findAll('[role="menuitemradio"], [role="menuitem"]')[0].element)
  })

  it('switches theme mode and accent through ThemeContext and keeps the menu open', async () => {
    const wrapper = mountThemedTopBar()
    const { menu } = await openMenu(wrapper)
    await menu.get('[data-theme-option="dark"]').trigger('click')
    await nextTick()
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(menu.get('[data-theme-option="dark"]').attributes('aria-checked')).toBe('true')
    await menu.get('[data-accent-option="sakura"]').trigger('click')
    await nextTick()
    expect(localStorage.getItem('theme_accent')).toBe('sakura')
    expect(wrapper.find('[data-testid="topbar-account-menu"]').exists()).toBe(true)
  })

  it('switches the language with the lang-option hooks', async () => {
    const wrapper = mountThemedTopBar()
    const { menu } = await openMenu(wrapper)
    await menu.get('[data-testid="lang-option-en-US"]').trigger('click')
    await flushPromises()
    expect(locale.value).toBe('en-US')
    expect(wrapper.get('[data-testid="lang-option-en-US"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="topbar-settings"]').text()).toBe('Settings')
  })

  it('moves focus with arrow keys and closes with Escape back to the trigger', async () => {
    const wrapper = mountThemedTopBar()
    const { trigger, menu } = await openMenu(wrapper)
    const items = menu.findAll('[role="menuitemradio"], [role="menuitem"]')
    await items[0].trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[1].element)
    await items[1].trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(items.at(-1).element)
    await items.at(-1).trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[0].element)
    await items[0].trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[data-testid="topbar-account-menu"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
  })

  it('logs out and returns to the login page', async () => {
    const wrapper = mountThemedTopBar()
    const { menu } = await openMenu(wrapper)
    await menu.get('[data-testid="topbar-logout"]').trigger('click')
    await flushPromises()
    expect(replace).toHaveBeenCalledWith({ name: 'login' })
  })

  it('omits the appearance controls without a ThemeProvider', async () => {
    const wrapper = mountTopBar()
    const { menu } = await openMenu(wrapper)
    expect(menu.find('[data-theme-option]').exists()).toBe(false)
    expect(menu.find('[data-testid="lang-option-en-US"]').exists()).toBe(true)
  })
})

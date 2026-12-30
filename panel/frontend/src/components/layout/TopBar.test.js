import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive, ref } from 'vue'
import TopBar from './TopBar.vue'
import ShellHelp from './ShellHelp.vue'
import ShellLocation from './ShellLocation.vue'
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
  fetchAgentsPage: vi.fn(),
  fetchDashboardAttention: vi.fn(),
  fetchServicesPage: vi.fn()
}))

vi.mock('../../api', () => ({
  verifyToken: vi.fn(),
  fetchAgentsPage: (...args) => apiMocks.fetchAgentsPage(...args),
  fetchDashboardAttention: (...args) => apiMocks.fetchDashboardAttention(...args),
  fetchServicesPage: (...args) => apiMocks.fetchServicesPage(...args)
}))

// Server answers: node counts, the attention summary and one services page.
function serveFleet({ online = 1, services = [], servicesTotal = services.length } = {}) {
  apiMocks.fetchAgentsPage.mockImplementation(async () => ({ items: [], total: 0, page: 1, page_size: 6, counts: { all: online, online, offline: 0 } }))
  apiMocks.fetchDashboardAttention.mockImplementation(async () => ({ ok: true, services: { total: servicesTotal } }))
  apiMocks.fetchServicesPage.mockImplementation(async () => ({ items: services, total: servicesTotal, page: 1, page_size: 20 }))
}
serveFleet({ online: 0 })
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

function mountTopBarWithHelp() {
  const wrapper = mount(defineComponent({
    setup() {
      const open = ref(false)
      return () => [
        h(TopBar, { helpOpen: open.value, onOpenHelp: () => { open.value = true } }),
        h(ShellHelp, { modelValue: open.value, 'onUpdate:modelValue': value => { open.value = value } })
      ]
    }
  }), {
    attachTo: document.body,
    global: { stubs: { BrandMark: true }, components: { RouterLink: RouterLinkStub } }
  })
  mounted.push(wrapper)
  return wrapper
}

function mountLocation() {
  const wrapper = mount(ShellLocation)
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
  apiMocks.fetchAgentsPage.mockReset()
  apiMocks.fetchDashboardAttention.mockReset()
  apiMocks.fetchServicesPage.mockReset()
  serveFleet({ online: 0 })
  vi.restoreAllMocks()
})

describe('Shell location', () => {
  it('announces the page title without the brand', () => {
    const wrapper = mountLocation()
    expect(wrapper.text()).not.toContain(BRAND_NAME)
    expect(wrapper.find('[aria-current="page"]').text()).toBe('概览')
  })

  it.each([
    ['services', '/services', 'routes.services'],
    ['service-detail', '/services/12', 'routes.serviceDetail'],
    ['plugin-repositories', '/plugins/repositories', 'routes.pluginRepositories'],
  ])('announces the location of %s without showing a breadcrumb or hiding focusable links in it', (name, path, titleKey) => {
    setRoute({ name, path, meta: { titleKey } })
    const wrapper = mountLocation()
    const crumbs = wrapper.get('[role="group"]')
    expect(crumbs.classes()).toContain('visually-hidden')
    expect(crumbs.attributes('aria-label')).toBe('当前位置')
    expect(crumbs.findAll('a, button')).toHaveLength(0)
  })

  it('renders the primary title segment under its domain section for nested titles', () => {
    setRoute({ name: 'certs', path: '/certs', meta: { title: '证书中心 · 公网证书', titleKey: 'routes.certs' } })
    const wrapper = mountLocation()
    expect(wrapper.get('.shell-location__parent').text()).toBe('基础设施')
    expect(wrapper.find('[aria-current="page"]').text()).toBe('证书中心')
  })

  it.each([
    ['agents', '/agents', 'routes.agents', '基础设施', '节点管理'],
    ['relay-listeners', '/relay-listeners', 'routes.relayListeners', '基础设施', 'Relay 监听器'],
    ['logs', '/logs', 'routes.logs', '观测与告警', '日志中心'],
    ['notifications', '/notifications', 'routes.notifications', '观测与告警', '告警中心'],
    ['plugins', '/plugins', 'routes.plugins', '扩展生态', '已安装插件'],
  ])('shows the parent domain section as an unlinked crumb for %s', (name, path, titleKey, section, title) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountLocation()
    const muted = wrapper.get('.shell-location__parent')
    expect(muted.text()).toBe(section)
    expect(muted.element.tagName).toBe('SPAN')
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it.each([
    ['services', '/services', 'routes.services', '服务'],
    ['settings', '/settings', 'routes.settings', '设置'],
  ])('shows no parent section for unlabelled top-level page %s', (name, path, titleKey, title) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountLocation()
    expect(wrapper.find('.shell-location__parent').exists()).toBe(false)
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it.each([
    ['service-detail', '/services/12', 'routes.serviceDetail', '服务详情', '服务', null],
    ['agent-detail', '/agents/local', 'routes.agentDetail', '节点详情', '节点', '基础设施'],
    ['pki', '/pki', 'routes.pki', '内部 PKI', '证书中心', '基础设施'],
    ['egress-profiles', '/egress-profiles', 'routes.egressProfiles', '出口 Profile', '网络与中继', '基础设施'],
    ['plugin-detail', '/plugins/waf', 'routes.pluginDetail', '插件详情', '插件中心', '扩展生态'],
    ['plugin-marketplace', '/plugins/marketplace', 'routes.pluginMarketplace', '插件市场', '插件中心', '扩展生态'],
    ['plugin-repositories', '/plugins/repositories', 'routes.pluginRepositories', '插件仓库', '插件中心', '扩展生态'],
  ])('announces the parent list of the sub-page %s (with group ancestor when grouped)', (name, path, titleKey, title, section, group) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountLocation()
    expect(wrapper.findAll('.shell-location__parent').map((crumb) => crumb.text())).toEqual([group, section].filter(Boolean))
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it('does not fall back to the brand name when a route has no title', () => {
    setRoute({ name: 'unknown', path: '/x', meta: {} })
    const wrapper = mountLocation()
    expect(wrapper.find('[role="group"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(BRAND_NAME)
  })
})

describe('TopBar', () => {
  it('keeps search first and focused as a list turns into a detail page', async () => {
    setRoute({ name: 'agents', path: '/agents', meta: { titleKey: 'routes.agents' } })
    const wrapper = mountTopBar()
    const search = wrapper.get('[data-testid="topbar-search"]')
    expect(wrapper.get('.topbar__name').text()).toBe(BRAND_NAME)
    search.element.focus()
    setRoute({ name: 'agent-detail', path: '/agents/local', meta: { titleKey: 'routes.agentDetail' } })
    await nextTick()
    expect(wrapper.get('.topbar__actions').element.firstElementChild).toBe(search.element)
    expect(document.activeElement).toBe(search.element)
    await search.trigger('click')
    expect(wrapper.emitted('open-search')).toHaveLength(1)
  })

  it('toggles the scrolled hairline modifier from the scrolled prop', async () => {
    const wrapper = mountTopBar()
    expect(wrapper.classes()).not.toContain('topbar--scrolled')
    await wrapper.setProps({ scrolled: true })
    expect(wrapper.classes()).toContain('topbar--scrolled')
    await wrapper.setProps({ scrolled: false })
    expect(wrapper.classes()).not.toContain('topbar--scrolled')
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
    const wrapper = mountTopBarWithHelp()
    const help = wrapper.get('[data-testid="help-entry-btn"]')
    expect(help.attributes('aria-label')).toBe('帮助')
    await help.trigger('click')
    await flushPromises()
    expect(help.attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[data-testid="help-drawer"]')).toBeTruthy()
  })

  it('opens help with ? outside editors and respects other active panels', async () => {
    const wrapper = mountTopBarWithHelp()
    const trigger = wrapper.get('[data-testid="help-entry-btn"]')
    const question = (target, options = {}) => target.dispatchEvent(
      new KeyboardEvent('keydown', { key: '?', bubbles: true, cancelable: true, ...options })
    )
    const editor = document.createElement('textarea')
    document.body.append(editor)
    expect(question(editor)).toBe(true)
    expect(question(document, { ctrlKey: true })).toBe(true)
    expect(question(document, { isComposing: true })).toBe(true)
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(question(document)).toBe(false)
    await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(question(document)).toBe(true)
  })

  it('shows onboarding progress in the help drawer, loaded when it opens', async () => {
    serveFleet({ online: 1, services: [{ id: 1, kind: 'web', client_check: { confirmed: false } }] })
    const wrapper = mountTopBarWithHelp()
    expect(apiMocks.fetchAgentsPage).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    // Node counts from one paged request: never the full node list.
    expect(apiMocks.fetchAgentsPage).toHaveBeenCalledTimes(1)
    expect(apiMocks.fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ page: 1, pageSize: 6 }))
    const section = document.body.querySelector('[data-testid="help-onboarding-section"]')
    expect(section.textContent).toContain('已完成 2/3')
  })

  it('counts confirmed access as the third onboarding step', async () => {
    serveFleet({ online: 1, services: [{ id: 1, kind: 'web', client_check: { confirmed: true } }] })
    const wrapper = mountTopBarWithHelp()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="help-onboarding-section"]').textContent).toContain('已完成 3/3')
  })

  it('omits onboarding progress when it cannot be loaded', async () => {
    apiMocks.fetchAgentsPage.mockRejectedValue(new Error('offline'))
    const wrapper = mountTopBarWithHelp()
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await flushPromises()
    const section = document.body.querySelector('[data-testid="help-onboarding-section"]')
    expect(section).toBeTruthy()
    expect(section.textContent).not.toContain('/3')
  })
})

describe('TopBar onboarding progress cache', () => {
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

  it('serves reopened drawers from the query cache', async () => {
    serveFleet({ online: 1, services: [{ id: 1, client_check: { confirmed: true } }] })
    const wrapper = mountTopBarWithHelp()
    await toggleHelp(wrapper)
    expect(progressText()).toContain('3/3')
    await toggleHelp(wrapper)
    await toggleHelp(wrapper)
    expect(apiMocks.fetchAgentsPage).toHaveBeenCalledTimes(1)
    expect(apiMocks.fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(progressText()).toContain('3/3')
  })

  it('skips the services page when no service exists', async () => {
    serveFleet({ online: 1, services: [] })
    const wrapper = mountTopBarWithHelp()
    await toggleHelp(wrapper)
    expect(apiMocks.fetchServicesPage).not.toHaveBeenCalled()
    expect(progressText()).toContain('1/3')
  })

  it('counts services from the attention summary even when the sample has none confirmed', async () => {
    serveFleet({ online: 1, services: [{ id: 1 }], servicesTotal: 3 })
    const wrapper = mountTopBarWithHelp()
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
    expect(menu.findAll('[data-accent-option]').map((el) => el.attributes('data-accent-option'))).toEqual(['blue', 'green', 'violet', 'orange', 'graphite'])
    expect(menu.find('[data-testid="lang-option-zh-CN"]').exists()).toBe(true)
    expect(menu.find('[data-testid="lang-option-en-US"]').exists()).toBe(true)
    expect(menu.get('[data-testid="topbar-settings"]').attributes('href')).toBe('/settings')
    expect(menu.find('[data-testid="topbar-logout"]').exists()).toBe(true)
    // First item receives focus.
    expect(document.activeElement).toBe(menu.findAll('[role="menuitemradio"], [role="menuitem"]')[0].element)
  })

  it('consolidates appearance switching inside the account menu without a duplicate topbar toggle', async () => {
    const wrapper = mountThemedTopBar()
    expect(wrapper.find('[data-testid="topbar-switch-mode"]').exists()).toBe(false)
    const { menu } = await openMenu(wrapper)
    await menu.get('[data-theme-option="dark"]').trigger('click')
    expect(localStorage.getItem('theme')).toBe('dark')
    await menu.get('[data-theme-option="light"]').trigger('click')
    expect(localStorage.getItem('theme')).toBe('light')
    expect(menu.get('[data-theme-option="light"]').attributes('aria-checked')).toBe('true')
  })

  it('switches theme mode and accent through ThemeContext and keeps the menu open', async () => {
    const wrapper = mountThemedTopBar()
    const { menu } = await openMenu(wrapper)
    await menu.get('[data-theme-option="dark"]').trigger('click')
    await nextTick()
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(menu.get('[data-theme-option="dark"]').attributes('aria-checked')).toBe('true')
    await menu.get('[data-accent-option="violet"]').trigger('click')
    await nextTick()
    expect(localStorage.getItem('theme_accent')).toBe('violet')
    expect(menu.get('[data-accent-option="violet"] [data-accent="violet"]').attributes('data-theme')).toBe('dark')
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

  it('leaves focus in the control that handled a shell shortcut when the menu is closed', () => {
    const wrapper = mountThemedTopBar()
    const search = wrapper.get('[data-testid="topbar-search"]').element
    search.focus()
    for (const options of [{ key: '/', ctrlKey: false }, { key: 'k', ctrlKey: true }, { key: '?' }]) {
      const event = new KeyboardEvent('keydown', { ...options, cancelable: true, bubbles: true })
      event.preventDefault()
      search.dispatchEvent(event)
      expect(document.activeElement).toBe(search)
    }
  })

  it('closes an open menu before a document shortcut chooses its focus return target', async () => {
    const wrapper = mountThemedTopBar()
    const { trigger, menu } = await openMenu(wrapper)
    let opener
    document.addEventListener('keydown', () => { opener = document.activeElement }, { once: true })
    await menu.get('[role="menuitemradio"]').trigger('keydown', { key: 'k', ctrlKey: true })
    expect(opener).toBe(trigger.element)
    expect(trigger.attributes('aria-expanded')).toBe('false')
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

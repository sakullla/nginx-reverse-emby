import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import { parse } from '@vue/compiler-sfc'
import Sidebar from './Sidebar.vue'
import sidebarSource from './Sidebar.vue?raw'

const pluginRoutes = ref([])
const route = reactive({ name: 'dashboard', path: '/' })

vi.mock('vue-router', () => ({
  useRoute: () => route,
  RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>' }
}))

vi.mock('../../hooks/usePluginUIRoutes', () => ({
  usePluginUIRoutes: () => ({ routes: pluginRoutes })
}))

vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ refreshActor: async () => undefined })
}))

const mounted = []
function mountSidebar() {
  const wrapper = mount(Sidebar, { attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

const expandedNav = (wrapper) => wrapper.get('.sidebar__nav:not(.sidebar__nav--collapsed)')
const sectionHrefs = (wrapper, key) => expandedNav(wrapper)
  .get(`[data-nav-section="${key}"]`)
  .findAll('a')
  .map((a) => a.attributes('href'))
const groupHeader = (wrapper, key) => expandedNav(wrapper).get(`[data-nav-group-toggle="${key}"]`)

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  route.name = 'dashboard'
  route.path = '/'
  pluginRoutes.value = []
  localStorage.removeItem('sidebar_collapsed')
  localStorage.removeItem('sidebar_collapsed_groups')
  document.body.innerHTML = ''
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('Sidebar navigation (domain-grouped flat sections)', () => {
  it('keeps the brand header minimal without a subtitle', () => {
    const sidebar = mountSidebar()
    expect(sidebar.find('.sidebar__brand').text()).toBeTruthy()
    expect(sidebar.find('.sidebar__brand-sub').exists()).toBe(false)
  })

  it('organizes Core, Network & Nodes, Certificates & Security, Observe and Plugins cleanly above Settings', () => {
    const sidebar = mountSidebar()
    expect(sectionHrefs(sidebar, 'primary')).toEqual(['/', '/services'])
    expect(sectionHrefs(sidebar, 'network')).toEqual(['/agents', '/certs'])
    expect(sectionHrefs(sidebar, 'security')).toEqual(['/relay-listeners', '/egress-profiles', '/pki'])
    expect(sectionHrefs(sidebar, 'observe')).toEqual(['/logs', '/notifications'])
    expect(sectionHrefs(sidebar, 'plugins')).toEqual(['/plugins', '/plugins/marketplace'])
    expect(sidebar.get('.sidebar__footer').find('a').attributes('href')).toBe('/settings')

    const primaryLabels = expandedNav(sidebar).get('[data-nav-section="primary"]').findAll('a').map((a) => a.text())
    expect(primaryLabels).toEqual(['概览', '服务'])
  })

  it('keeps only advanced networking folded by default', () => {
    const sidebar = mountSidebar()
    const headers = expandedNav(sidebar).findAll('button.nav-section__header')
    expect(headers).toHaveLength(4)
    expect(headers.map((h) => h.text())).toEqual(['接入管理', '运维观测', '插件', '高级网络'])
    for (const key of ['network', 'observe', 'plugins']) {
      expect(groupHeader(sidebar, key).attributes('aria-expanded')).toBe('true')
    }
    expect(groupHeader(sidebar, 'security').attributes('aria-expanded')).toBe('false')
  })

  it('no longer offers legacy HTTP rules or L4 rules entries', () => {
    const sidebar = mountSidebar()
    const hrefs = sidebar.findAll('a').map((a) => a.attributes('href'))
    expect(hrefs).not.toContain('/rules')
    expect(hrefs).not.toContain('/l4')
  })

  it('marks the services item active on list, create and detail routes', async () => {
    for (const [name, path] of [['services', '/services'], ['service-create', '/services/new'], ['service-detail', '/services/12']]) {
      route.name = name
      route.path = path
      const sidebar = mountSidebar()
      await flushPromises()
      const link = expandedNav(sidebar).findAll('a').find((a) => a.attributes('href') === '/services')
      expect(link.attributes('aria-current'), name).toBe('page')
      expect(link.classes()).toContain('sidebar__nav-item--active')
      sidebar.unmount()
      mounted.pop()
    }
  })

  it.each([
    ['plugin-marketplace', '/plugins/marketplace'],
    ['plugin-marketplace-detail', '/plugins/marketplace/demo.plugin'],
    ['plugin-repositories', '/plugins/repositories'],
  ])('keeps Marketplace active inside Plugins on %s without activating Installed', async (routeName, routePath) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mountSidebar()
    await flushPromises()
    const links = expandedNav(sidebar).findAll('a')
    expect(links.find((a) => a.attributes('href') === '/plugins/marketplace').attributes('aria-current')).toBe('page')
    expect(links.find((a) => a.attributes('href') === '/plugins').attributes('aria-current')).toBeUndefined()
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')
  })

  it('renders declared plugin UI pages in their own collapsible Plugin Apps section with count badge and >5 overflow toggle', async () => {
    pluginRoutes.value = [
      { id: 'dns', label: '多 DNS 凭证', href: '/panel-api/plugins/dns/' },
      { id: 'docker', label: 'Docker 应用', href: '/panel-api/plugins/docker/' },
      { id: 'l4', label: '四层反向穿透', href: '/panel-api/plugins/l4/' },
      { id: 'ss', label: 'Shadowsocks 账号', href: '/panel-api/plugins/ss/' },
      { id: 'waf', label: 'Web 防火墙', href: '/panel-api/plugins/waf/' },
      { id: 'ddns', label: '动态域名', href: '/panel-api/plugins/ddns/' },
      { id: 'geoip', label: 'GeoIP 库', href: '/panel-api/plugins/geoip/' }
    ]
    const sidebar = mountSidebar()
    await flushPromises()

    expect(sidebar.get('[data-testid="nav-group-count-pluginApps"]').text()).toBe('7')
    expect(groupHeader(sidebar, 'pluginApps').attributes('aria-expanded')).toBe('true')

    const appsGroup = expandedNav(sidebar).get('[data-nav-section="pluginApps"]')
    expect(appsGroup.findAll('a.sidebar__nav-item--app')).toHaveLength(5)

    const toggle = appsGroup.get('[data-testid="plugin-apps-toggle"]')
    expect(toggle.text()).toContain('展开其余 2 项')
    await toggle.trigger('click')
    expect(appsGroup.findAll('a.sidebar__nav-item--app')).toHaveLength(7)
    expect(toggle.text()).toContain('收起部分应用')
  })

  it('omits the Plugin Apps section and count badge when no plugin declares a UI page', () => {
    const sidebar = mountSidebar()
    expect(sidebar.find('[data-nav-section="pluginApps"]').exists()).toBe(false)
    expect(sidebar.find('[data-testid="nav-group-count-pluginApps"]').exists()).toBe(false)
  })

  it('shows a group caret only on hover, focus or while the group is folded, and folds from the keyboard target', async () => {
    const css = parse(sidebarSource).descriptor.styles.map((style) => style.content).join('\n')
    expect(css).toMatch(/\.nav-section__chevron--open \{[^}]*opacity: 0;/)
    expect(css).toMatch(/\.nav-section__header:hover \.nav-section__chevron--open,\s*\.nav-section__header:focus-visible \.nav-section__chevron--open \{\s*opacity: 1;/)
    expect(css.match(/\.nav-section__chevron \{[^}]*\}/)[0]).not.toMatch(/opacity: 0/)

    const sidebar = mountSidebar()
    const header = groupHeader(sidebar, 'observe')
    const caret = () => header.get('.nav-section__chevron').classes()
    // A native button in the tab order: Enter and Space fold the group.
    expect(header.element.tagName).toBe('BUTTON')
    expect(header.attributes('tabindex')).toBeUndefined()
    expect(caret()).toContain('nav-section__chevron--open')
    header.element.focus()
    expect(document.activeElement).toBe(header.element)
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    expect(caret()).not.toContain('nav-section__chevron--open')
  })

  it('persists manual group toggles and ignores legacy group keys', async () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['advanced', 'extend', 'observe']))
    const sidebar = mountSidebar()
    expect(groupHeader(sidebar, 'observe').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')

    await groupHeader(sidebar, 'security').trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual(['observe', 'security'])

    const remount = mountSidebar()
    expect(groupHeader(remount, 'observe').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(remount, 'security').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(remount, 'network').attributes('aria-expanded')).toBe('true')
  })

  it('automatically expands a collapsed domain section when its route is active and shows an active indicator if closed manually', async () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['security']))
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    const header = groupHeader(sidebar, 'security')
    expect(header.attributes('aria-expanded')).toBe('true')
    expect(header.classes()).toContain('nav-section__header--active')
    expect(expandedNav(sidebar).findAll('a').find((a) => a.attributes('href') === '/pki').attributes('aria-current')).toBe('page')

    // Manually collapsing while on /pki marks the section header active-collapsed with an accent dot.
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    expect(header.classes()).toContain('nav-section__header--active-collapsed')
    expect(header.find('.nav-section__active-dot').exists()).toBe(true)
  })

  it('collapses to a direct icon rail for built-in entries and keeps a flyout trigger for plugin apps', async () => {
    pluginRoutes.value = [{ id: 'dns', label: '多 DNS 凭证', href: '/panel-api/plugins/dns/' }]
    const sidebar = mountSidebar()
    await flushPromises()
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    expect(localStorage.getItem('sidebar_collapsed')).toBe('true')
    expect(sidebar.classes()).toContain('sidebar--collapsed')

    const collapsedNav = sidebar.get('.sidebar__nav--collapsed')
    const iconLinks = collapsedNav.findAll('a.sidebar__nav-icon')
    expect(iconLinks.map((a) => a.attributes('href'))).toEqual([
      '/', '/services',
      '/agents', '/certs',
      '/logs', '/notifications',
      '/plugins', '/plugins/marketplace',
      '/relay-listeners', '/egress-profiles', '/pki'
    ])
    expect(collapsedNav.findAll('button[data-nav-group]').map((b) => b.attributes('data-nav-group'))).toEqual(['pluginApps'])
    expect(sidebar.get('.sidebar__footer a.sidebar__nav-icon').attributes('aria-label')).toBe('设置')

    const remount = mountSidebar()
    expect(remount.classes()).toContain('sidebar--collapsed')
  })

  it('uses a compact rail on narrow desktops until an explicit choice is made', async () => {
    vi.stubGlobal('matchMedia', vi.fn(() => ({
      matches: true,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn()
    })))
    const sidebar = mountSidebar()
    await nextTick()
    expect(sidebar.classes()).toContain('sidebar--collapsed')
    expect(localStorage.getItem('sidebar_collapsed')).toBeNull()
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    expect(localStorage.getItem('sidebar_collapsed')).toBe('false')
    expect(mountSidebar().classes()).not.toContain('sidebar--collapsed')
  })

  it('allows in-memory navigation preferences when storage is blocked', async () => {
    const blocked = () => { throw new Error('blocked') }
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked)
    const sidebar = mountSidebar()
    await groupHeader(sidebar, 'network').trigger('click')
    expect(groupHeader(sidebar, 'network').attributes('aria-expanded')).toBe('false')
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    expect(sidebar.classes()).toContain('sidebar--collapsed')
  })

  it('opens the teleported Plugin Apps flyout from the collapsed rail with keyboard & click-outside support', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    pluginRoutes.value = [
      { id: 'dns', label: '多 DNS 凭证', href: '/panel-api/plugins/dns/' },
      { id: 'waf', label: 'Web 防火墙', href: '/panel-api/plugins/waf/' }
    ]
    const sidebar = mountSidebar()
    await flushPromises()

    const appsTrigger = sidebar.get('button[data-nav-group="pluginApps"]')
    expect(appsTrigger.attributes('aria-expanded')).toBe('false')
    await appsTrigger.trigger('click')
    await nextTick()
    expect(appsTrigger.attributes('aria-expanded')).toBe('true')

    const appsFlyout = document.body.querySelector('#sidebar-popup-pluginApps')
    expect(appsFlyout).toBeTruthy()
    expect(appsFlyout.getAttribute('role')).toBe('menu')
    const appLinks = [...appsFlyout.querySelectorAll('a[role="menuitem"]')]
    expect(appLinks.map((a) => a.getAttribute('href'))).toEqual([
      '/panel-api/plugins/dns/',
      '/panel-api/plugins/waf/'
    ])

    // Escape closes and restores focus to trigger.
    appsFlyout.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(document.body.querySelector('#sidebar-popup-pluginApps')).toBeNull()
    expect(appsTrigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(appsTrigger.element)

    // ArrowDown opens flyout and focuses first menuitem; click outside dismisses it.
    await appsTrigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    const reopened = document.body.querySelector('#sidebar-popup-pluginApps')
    const reopenedLinks = [...reopened.querySelectorAll('a[role="menuitem"]')]
    expect(document.activeElement).toBe(reopenedLinks[0])

    reopenedLinks[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(reopenedLinks[1])

    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()
    expect(document.body.querySelector('#sidebar-popup-pluginApps')).toBeNull()
  })
})

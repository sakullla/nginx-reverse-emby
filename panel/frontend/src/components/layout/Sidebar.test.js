import { readFileSync } from 'node:fs'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import { QueryClient } from '@tanstack/vue-query'
import Sidebar from './Sidebar.vue'
import { accents } from '../../context/ThemeContext'
import { AA, contrast, parseThemeTokens } from '../../styles/themeTokens.mjs'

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
function mountSidebar(options = {}) {
  const wrapper = mount(Sidebar, { attachTo: document.body, ...options })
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

  it('organizes Core, Infrastructure, Observe & Alerts, and Extensions cleanly above System Settings', () => {
    const sidebar = mountSidebar()
    expect(sectionHrefs(sidebar, 'primary')).toEqual(['/', '/services'])
    expect(sectionHrefs(sidebar, 'infrastructure')).toEqual(['/agents', '/certs', '/relay-listeners'])
    expect(sectionHrefs(sidebar, 'observe')).toEqual(['/notifications', '/logs'])
    expect(sectionHrefs(sidebar, 'plugins')).toEqual(['/plugins'])
    expect(sidebar.get('.sidebar__footer').find('a').attributes('href')).toBe('/settings')
    expect(sidebar.get('.sidebar__footer').find('a').text()).toBe('系统设置')

    const primaryLabels = expandedNav(sidebar).get('[data-nav-section="primary"]').findAll('a').map((a) => a.text())
    expect(primaryLabels).toEqual(['概览', '服务'])
    const infraLabels = expandedNav(sidebar).get('[data-nav-section="infrastructure"]').findAll('a').map((a) => a.text())
    expect(infraLabels).toEqual(['节点', '证书', '网络与中继'])
    const observeLabels = expandedNav(sidebar).get('[data-nav-section="observe"]').findAll('a').map((a) => a.text())
    expect(observeLabels).toEqual(['告警', '日志'])
    const pluginLabels = expandedNav(sidebar).get('[data-nav-section="plugins"]').findAll('a').map((a) => a.text())
    expect(pluginLabels).toEqual(['插件'])
  })

  it('keeps all streamlined domain sections expanded by default', () => {
    const sidebar = mountSidebar()
    const headers = expandedNav(sidebar).findAll('button.nav-section__header')
    expect(headers).toHaveLength(3)
    expect(headers.map((h) => h.text())).toEqual(['基础设施', '监控', '扩展'])
    for (const key of ['infrastructure', 'observe', 'plugins']) {
      expect(groupHeader(sidebar, key).attributes('aria-expanded')).toBe('true')
    }
  })

  it('retains the selected destination while the user collapses the sidebar and navigates', async () => {
    const sidebar = mountSidebar()
    expect(expandedNav(sidebar).get('[aria-current="page"]').attributes('href')).toBe('/')
    const trigger = sidebar.get('.sidebar__collapse-btn')
    await trigger.trigger('click')
    expect(trigger.attributes('aria-pressed')).toBe('true')
    const rail = sidebar.get('.sidebar__nav--collapsed')
    expect(rail.get('[aria-current="page"]').attributes('href')).toBe('/')

    route.name = 'service-create'
    route.path = '/services/new'
    await nextTick()
    expect(rail.findAll('[aria-current="page"]')).toHaveLength(1)
    expect(rail.get('[aria-current="page"]').attributes('href')).toBe('/services')
    await trigger.trigger('click')
    expect(expandedNav(sidebar).get('[aria-current="page"]').attributes('href')).toBe('/services')
  })

  it('displays on-demand monospace resource counts, anomaly badges and panel version from Vue Query cache without a brand subtitle', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['system-info'], { app_version: '1.2.3' })
    queryClient.setQueryData(['dashboard-attention'], {
      services: { total: 42 },
      expiring_certs: { count: 3 }
    })
    queryClient.setQueryData(['agents', 'page', { page: 1 }], {
      counts: { all: 10, online: 8, offline: 2 }
    })
    queryClient.setQueryData(['alert-rules'], [
      { id: 'r1', enabled: true, firing_count: 2 },
      { id: 'r2', enabled: true, firing_count: 1 },
      { id: 'r3', enabled: false, firing_count: 5 }
    ])

    const sidebar = mountSidebar({
      global: {
        provide: { VUE_QUERY_CLIENT: queryClient }
      }
    })
    await nextTick()

    expect(sidebar.find('.sidebar__brand-sub').exists()).toBe(false)
    expect(sidebar.get('[data-testid="sidebar-version"]').text()).toBe('v1.2.3')
    expect(sidebar.get('[data-testid="nav-item-badge-services"]').text()).toBe('42')
    expect(sidebar.get('[data-testid="nav-item-badge-services"]').classes()).not.toContain('sidebar__nav-badge--danger')
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('8/10')
    expect(sidebar.get('[data-testid="nav-item-badge-certificates"]').text()).toBe('3')
    // Certificates close to expiry still work (warning, triangle); firing alerts are errors (square).
    expect(sidebar.get('[data-testid="nav-item-badge-certificates"]').classes()).toContain('sidebar__nav-badge--warning')
    expect(sidebar.get('[data-testid="nav-item-badge-certificates"] .status-mark').attributes('data-shape')).toBe('triangle')
    expect(sidebar.find('[data-testid="nav-item-badge-services"] .status-mark').exists()).toBe(false)
    expect(sidebar.get('[data-testid="nav-item-badge-notifications"]').text()).toBe('3')
    expect(sidebar.get('[data-testid="nav-item-badge-notifications"]').classes()).toContain('sidebar__nav-badge--danger')
    expect(sidebar.get('[data-testid="nav-item-badge-notifications"] .status-mark').attributes('data-shape')).toBe('square')

    // Collapsing switches to icon rail with compact alert dots on anomaly entries.
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    await nextTick()
    expect(sidebar.find('[data-testid="sidebar-version"]').exists()).toBe(false)
    expect(sidebar.get('[data-testid="nav-icon-alert-certificates"] .status-mark').attributes('data-shape')).toBe('triangle')
    expect(sidebar.get('[data-testid="nav-icon-alert-notifications"] .status-mark').attributes('data-shape')).toBe('square')
    expect(sidebar.find('[data-testid="nav-icon-alert-services"]').exists()).toBe(false)

    // Clearing anomalies removes danger badges reactively.
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    queryClient.setQueryData(['dashboard-attention'], {
      services: { total: 42 },
      expiring_certs: { count: 0 }
    })
    queryClient.setQueryData(['alert-rules'], [{ id: 'r1', enabled: true, firing_count: 0 }])
    await nextTick()
    expect(sidebar.find('[data-testid="nav-item-badge-certificates"]').exists()).toBe(false)
    expect(sidebar.find('[data-testid="nav-item-badge-notifications"]').exists()).toBe(false)
    queryClient.clear()
  })

  it('updates the service total from the latest global snapshot without ever counting a filtered page', async () => {
    const queryClient = new QueryClient()
    const sidebar = mountSidebar({ global: { provide: { VUE_QUERY_CLIENT: queryClient } } })
    const badge = () => sidebar.find('[data-testid="nav-item-badge-services"]')
    for (const scope of [{ q: 'abc' }, { status: 'impaired' }, { via_agent_id: 'a' }, { tag: 'a' }, { relay_listener_id: '3' }]) {
      queryClient.setQueryData(['services', 'page', scope], { counts: { all: 4 } })
    }
    await nextTick()
    expect(badge().exists()).toBe(false)
    const key = ['services', 'page', { page: 2, page_size: 20, sort: 'name', facets: 1 }]
    queryClient.setQueryData(key, { counts: { all: 36 } }, { updatedAt: 100 })
    await nextTick()
    expect(badge().text()).toBe('36')
    queryClient.setQueryData(['dashboard-attention'], { services: { total: 37 } }, { updatedAt: 110 })
    await nextTick()
    expect(badge().text()).toBe('37')
    queryClient.setQueryData(key, { counts: { all: 0 } }, { updatedAt: 120 })
    await nextTick()
    expect(badge().exists()).toBe(false)
    queryClient.clear()
  })

  it('ignores filtered agent page caches and falls back to unfiltered counts, [' + "'agents'" + '], or [' + "'system-info'" + '] for the global fleet ratio', async () => {
    const queryClient = new QueryClient()
    // These query scopes also narrow the aggregate counts.
    for (const params of [{ offline_for: 86400 }, { upgrade: 1 }, { upgrade: 0 }, { sync: 'failed' }, { connection: 'offline' }]) {
      queryClient.setQueryData(['agents', 'page', { page: 1, ...params }], {
        counts: { all: 7, online: 2, offline: 5 }
      })
    }
    // Seed narrowing-filtered agent pages BEFORE any unfiltered page exists.
    queryClient.setQueryData(['agents', 'page', { page: 1, q: 'hk' }], {
      counts: { all: 1, online: 1, offline: 0 }
    })
    queryClient.setQueryData(['agents', 'page', { page: 1, tag: 'media' }], {
      counts: { all: 2, online: 2, offline: 0 }
    })
    queryClient.setQueryData(['agents', 'page', { page: 1, mode: 'remote' }], {
      counts: { all: 3, online: 2, offline: 1 }
    })
    queryClient.setQueryData(['agents', 'page', { page: 1, ids: 'a1,a2' }], {
      counts: { all: 2, online: 1, offline: 1 }
    })
    queryClient.setQueryData(['system-info'], {
      app_version: 'v2.4.0',
      online_agents: 4,
      total_agents: 5
    })

    const sidebar = mountSidebar({
      global: {
        provide: { VUE_QUERY_CLIENT: queryClient }
      }
    })
    await nextTick()

    // Filtered subset pages must not override the global fleet ratio from system-info.
    expect(sidebar.get('[data-testid="sidebar-version"]').text()).toBe('v2.4.0')
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('4/5')

    // Fallback to ['agents'] array takes precedence over ['system-info'] when available.
    queryClient.setQueryData(['agents'], [
      { id: 'a1', status: 'online' },
      { id: 'a2', status: 'online' },
      { id: 'a3', status: 'offline' }
    ])
    await nextTick()
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('2/3')

    // Status-only paged queries (like fleetCountsQueryOptions) carry full fleet counts.
    queryClient.setQueryData(['agents', 'page', { page: 1, page_size: 6, status: 'offline' }], {
      counts: { all: 10, online: 7, offline: 3 }
    })
    await nextTick()
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('7/10')

    // A newer unfiltered page updates the global ratio even though filtered entries remain cached first.
    queryClient.setQueryData(['agents', 'page', { page: 1, page_size: 20 }], {
      counts: { all: 12, online: 11, offline: 1 }
    })
    await nextTick()
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('11/12')
    queryClient.clear()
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
    ['plugin-marketplace', '/plugins/marketplace', '/plugins'],
    ['plugin-marketplace-detail', '/plugins/marketplace/demo.plugin', '/plugins'],
    ['plugin-repositories', '/plugins/repositories', '/plugins'],
    ['pki', '/pki', '/certs'],
    ['egress-profiles', '/egress-profiles', '/relay-listeners'],
  ])('keeps the unified center active on %s (%s -> %s)', async (routeName, routePath, activeHref) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mountSidebar()
    await flushPromises()
    const links = expandedNav(sidebar).findAll('a')
    expect(links.find((a) => a.attributes('href') === activeHref).attributes('aria-current')).toBe('page')
  })

  it('counts connected nodes consistently when some are still syncing or failed to sync', async () => {
    const queryClient = new QueryClient()
    const key = ['agents', 'page', { status: 'offline', page: 1 }]
    queryClient.setQueryData(key, { counts: { all: 33, online: 20, pending: 4, failed: 4, offline: 5 } })
    const sidebar = mountSidebar({ global: { provide: { VUE_QUERY_CLIENT: queryClient } } })
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('28/33')
    queryClient.setQueryData(key, { counts: { all: 33, online: 20, pending: 6, failed: 7, offline: 0 } })
    await nextTick()
    expect(sidebar.get('[data-testid="nav-item-badge-nodes"]').text()).toBe('33/33')
    queryClient.clear()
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

  it('folds and reopens the group from the keyboard target', async () => {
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
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['advanced', 'extend', 'network', 'security', 'observe']))
    const sidebar = mountSidebar()
    expect(groupHeader(sidebar, 'observe').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')
    expect(groupHeader(sidebar, 'infrastructure').attributes('aria-expanded')).toBe('true')

    await groupHeader(sidebar, 'infrastructure').trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual(['observe', 'infrastructure'])

    const remount = mountSidebar()
    expect(groupHeader(remount, 'observe').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(remount, 'infrastructure').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(remount, 'plugins').attributes('aria-expanded')).toBe('true')
  })

  it('automatically expands a collapsed domain section when its route is active and shows an active indicator if closed manually', async () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['infrastructure']))
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    const header = groupHeader(sidebar, 'infrastructure')
    expect(header.attributes('aria-expanded')).toBe('true')
    expect(header.classes()).toContain('nav-section__header--active')
    expect(expandedNav(sidebar).findAll('a').find((a) => a.attributes('href') === '/certs').attributes('aria-current')).toBe('page')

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
      '/agents', '/certs', '/relay-listeners',
      '/notifications', '/logs',
      '/plugins'
    ])
    expect(collapsedNav.findAll('button[data-nav-group]').map((b) => b.attributes('data-nav-group'))).toEqual(['pluginApps'])
    expect(sidebar.get('.sidebar__footer a.sidebar__nav-icon').attributes('aria-label')).toBe('系统设置')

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
    await groupHeader(sidebar, 'infrastructure').trigger('click')
    expect(groupHeader(sidebar, 'infrastructure').attributes('aria-expanded')).toBe('false')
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

describe('Shell colours follow the theme', () => {
  const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replace(/\r\n?/g, '\n')
  const styles = (path) => read(path).split(/<style[^>]*>/).slice(1).join('\n')
  const rule = (css, selector) => {
    const start = css.indexOf(`${selector} {`)
    expect(start, selector).toBeGreaterThanOrEqual(0)
    return css.slice(start, css.indexOf('}', start))
  }

  it.each([
    './Sidebar.vue', './SidebarFlyout.vue', './BottomNav.vue', './TopBar.vue', './AppShell.vue',
    './AuthShell.vue', './AuthRouteMap.vue', './AuthField.vue', '../../pages/LoginPage.vue', '../../pages/SetupWizardPage.vue'
  ])('%s has no fixed colours', (path) => {
    expect(styles(path).match(/#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\(\s*\d[^)]*\)|:\s*(?:white|black)\b/gi) || []).toEqual([])
  })

  it('marks the current item with a light fill and strong text in every navigation surface', () => {
    const items = [
      [styles('./Sidebar.vue'), '.sidebar__nav-icon--active:hover', 'sidebar-active-bg', 'sidebar-active-text'],
      [styles('./SidebarFlyout.vue'), '.sidebar-flyout__item--active:hover', 'nav-selected', 'nav-selected-text'],
      [styles('./BottomNav.vue'), '.nav-item.active .nav-item__icon', 'nav-selected', 'nav-indicator'],
      [styles('./BottomNav.vue'), '.more-sheet__item--active:hover', 'nav-selected', 'nav-selected-text']
    ]
    for (const [css, selector, bg, text] of items) {
      const body = rule(css, selector)
      expect(body).toContain(`background: var(--color-${bg});`)
      expect(body).toContain(`color: var(--color-${text});`)
      expect(body).not.toMatch(/button-bg|shadow-btn/)
    }
  })

  it('keeps sidebar neutral count badges at full opacity so --color-sidebar-muted retains WCAG AA contrast', () => {
    const css = styles('./Sidebar.vue')
    for (const selector of ['.nav-section__badge', '.sidebar__nav-badge', '.sidebar__nav-item--active .sidebar__nav-badge--neutral']) {
      expect(rule(css, selector), selector).not.toMatch(/\bopacity\s*:/)
    }
    expect(css).not.toMatch(/\.sidebar__nav-badge--neutral\s*\{[^}]*\bopacity\s*:/)
  })

  it('keeps rail alert marks and the sign-in panel legible in all themes', () => {
    const themes = parseThemeTokens(read('../../styles/themes.css'))
    for (const scheme of ['light', 'dark']) {
      for (const { id } of accents) {
        const map = themes.tokens(scheme, id)
        for (const bg of ['--color-bg-sidebar', '--color-sidebar-hover', '--color-sidebar-active-bg']) {
          for (const mark of ['--color-warning-text', '--color-danger-text']) {
            expect(contrast(map, mark, bg), `${scheme}/${id} ${mark} on ${bg}`).toBeGreaterThanOrEqual(3)
          }
          expect(contrast(map, '--color-sidebar-muted', bg), `${scheme}/${id} muted on ${bg}`).toBeGreaterThanOrEqual(AA)
        }
        expect(contrast(map, '--color-primary', '--color-bg-sidebar'), `${scheme}/${id} route lines`).toBeGreaterThanOrEqual(3)
      }
    }
  })
})

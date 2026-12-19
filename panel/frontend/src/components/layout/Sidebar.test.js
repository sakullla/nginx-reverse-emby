import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import Sidebar from './Sidebar.vue'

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
})

describe('Sidebar navigation (redesigned IA & secondary trees)', () => {
  it('organizes Primary, Observe, collapsible Plugins and collapsible Advanced cleanly above Settings', () => {
    const sidebar = mountSidebar()
    expect(sectionHrefs(sidebar, 'primary')).toEqual(['/', '/services', '/agents', '/certs'])
    expect(sectionHrefs(sidebar, 'observe')).toEqual(['/logs', '/notifications'])
    expect(sectionHrefs(sidebar, 'plugins')).toEqual(['/plugins', '/plugins/marketplace'])
    expect(sectionHrefs(sidebar, 'advanced')).toEqual(['/relay-listeners', '/egress-profiles', '/pki'])
    expect(sidebar.get('.sidebar__footer').find('a').attributes('href')).toBe('/settings')

    const primaryLabels = expandedNav(sidebar).get('[data-nav-section="primary"]').findAll('a').map((a) => a.text())
    expect(primaryLabels).toEqual(['概览', '服务', '节点', '证书'])
  })

  it('renders exactly two collapsible L1 groups (Plugins and Advanced), both collapsed by default', () => {
    const sidebar = mountSidebar()
    const headers = expandedNav(sidebar).findAll('button.nav-group__header')
    expect(headers).toHaveLength(2)
    expect(headers.map((h) => h.text())).toEqual(['插件', '高级'])
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('false')
    expect(groupHeader(sidebar, 'advanced').attributes('aria-expanded')).toBe('false')
    expect(expandedNav(sidebar).findAll('.sidebar__divider')).toHaveLength(2)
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
  ])('keeps Marketplace active inside Plugins on %s without activating Installed or Advanced', async (routeName, routePath) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mountSidebar()
    await flushPromises()
    const links = expandedNav(sidebar).findAll('a')
    expect(links.find((a) => a.attributes('href') === '/plugins/marketplace').attributes('aria-current')).toBe('page')
    expect(links.find((a) => a.attributes('href') === '/plugins').attributes('aria-current')).toBeUndefined()
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')
    expect(groupHeader(sidebar, 'advanced').attributes('aria-expanded')).toBe('false')
  })

  it('nests declared plugin UI pages inside the Plugins group with a count badge and collapses >5 apps behind a toggle', async () => {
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

    expect(sidebar.get('[data-testid="nav-group-count-plugins"]').text()).toBe('7')
    await groupHeader(sidebar, 'plugins').trigger('click')
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')

    const pluginGroup = expandedNav(sidebar).get('[data-nav-section="plugins"]')
    expect(pluginGroup.find('[data-nav-subsection="pluginApps"]').exists()).toBe(true)
    expect(pluginGroup.findAll('a.sidebar__nav-item--app')).toHaveLength(5)

    const toggle = pluginGroup.get('[data-testid="plugin-apps-toggle"]')
    expect(toggle.text()).toContain('展开其余 2 项')
    await toggle.trigger('click')
    expect(pluginGroup.findAll('a.sidebar__nav-item--app')).toHaveLength(7)
    expect(toggle.text()).toContain('收起部分应用')
  })

  it('omits the pluginApps sub-list and count badge when no plugin declares a UI page', () => {
    const sidebar = mountSidebar()
    expect(sidebar.find('[data-nav-subsection="pluginApps"]').exists()).toBe(false)
    expect(sidebar.find('[data-testid="nav-group-count-plugins"]').exists()).toBe(false)
  })

  it('persists manual group toggles and ignores legacy group keys', async () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['observe', 'extend', 'pluginApps']))
    const sidebar = mountSidebar()
    expect(groupHeader(sidebar, 'plugins').attributes('aria-expanded')).toBe('true')
    expect(groupHeader(sidebar, 'advanced').attributes('aria-expanded')).toBe('true')

    await groupHeader(sidebar, 'advanced').trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual(['advanced'])

    const remount = mountSidebar()
    expect(groupHeader(remount, 'plugins').attributes('aria-expanded')).toBe('true')
    expect(groupHeader(remount, 'advanced').attributes('aria-expanded')).toBe('false')
  })

  it('automatically expands Advanced when one of its pages is active and keeps a collapsed active indicator if closed manually', async () => {
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    const header = groupHeader(sidebar, 'advanced')
    expect(header.attributes('aria-expanded')).toBe('true')
    expect(header.classes()).toContain('nav-group__header--active')
    expect(expandedNav(sidebar).findAll('a').find((a) => a.attributes('href') === '/pki').attributes('aria-current')).toBe('page')

    // Manually collapsing while on /pki marks the parent trigger active-collapsed.
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    expect(header.classes()).toContain('nav-group__header--active-collapsed')
  })

  it('collapses to an icon rail and keeps every top-level entry labelled', async () => {
    const sidebar = mountSidebar()
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    expect(localStorage.getItem('sidebar_collapsed')).toBe('true')
    expect(sidebar.classes()).toContain('sidebar--collapsed')

    const collapsedNav = sidebar.get('.sidebar__nav--collapsed')
    const iconLinks = collapsedNav.findAll('a.sidebar__nav-icon')
    expect(iconLinks.map((a) => a.attributes('href'))).toEqual(['/', '/services', '/agents', '/certs', '/logs', '/notifications'])
    expect(iconLinks.map((a) => a.attributes('aria-label'))).toEqual(['概览', '服务', '节点', '证书', '日志', '通知'])
    expect(collapsedNav.findAll('button[data-nav-group]').map((b) => b.attributes('data-nav-group'))).toEqual(['plugins', 'advanced'])
    expect(sidebar.get('.sidebar__footer a.sidebar__nav-icon').attributes('aria-label')).toBe('设置')

    const remount = mountSidebar()
    expect(remount.classes()).toContain('sidebar--collapsed')
  })

  it('opens the teleported Plugins and Advanced flyouts from the collapsed rail with keyboard & click-outside support', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    pluginRoutes.value = [{ id: 'dns', label: '多 DNS 凭证', href: '/panel-api/plugins/dns/' }]
    const sidebar = mountSidebar()
    await flushPromises()

    const pluginsTrigger = sidebar.get('button[data-nav-group="plugins"]')
    expect(pluginsTrigger.attributes('aria-expanded')).toBe('false')
    await pluginsTrigger.trigger('click')
    await nextTick()
    expect(pluginsTrigger.attributes('aria-expanded')).toBe('true')

    const pluginsFlyout = document.body.querySelector('#sidebar-popup-plugins')
    expect(pluginsFlyout).toBeTruthy()
    expect(pluginsFlyout.getAttribute('role')).toBe('menu')
    const pluginLinks = [...pluginsFlyout.querySelectorAll('a[role="menuitem"]')]
    expect(pluginLinks.map((a) => a.getAttribute('href'))).toEqual([
      '/plugins',
      '/plugins/marketplace',
      '/panel-api/plugins/dns/'
    ])

    // Escape closes and restores focus to trigger.
    pluginsFlyout.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(document.body.querySelector('#sidebar-popup-plugins')).toBeNull()
    expect(pluginsTrigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(pluginsTrigger.element)

    // ArrowDown opens Advanced flyout and focuses first menuitem; click outside dismisses it.
    const advTrigger = sidebar.get('button[data-nav-group="advanced"]')
    await advTrigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    const advFlyout = document.body.querySelector('#sidebar-popup-advanced')
    expect(advFlyout).toBeTruthy()
    const advLinks = [...advFlyout.querySelectorAll('a[role="menuitem"]')]
    expect(advLinks.map((a) => a.getAttribute('href'))).toEqual(['/relay-listeners', '/egress-profiles', '/pki'])
    expect(document.activeElement).toBe(advLinks[0])

    advLinks[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(advLinks[1])

    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()
    expect(document.body.querySelector('#sidebar-popup-advanced')).toBeNull()
  })
})

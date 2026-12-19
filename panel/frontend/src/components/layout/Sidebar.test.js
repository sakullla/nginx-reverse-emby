import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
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
const advancedHeader = (wrapper) => expandedNav(wrapper).get('.nav-group__header')

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  route.name = 'dashboard'
  route.path = '/'
  pluginRoutes.value = []
  localStorage.removeItem('sidebar_collapsed')
  localStorage.removeItem('sidebar_collapsed_groups')
  document.body.innerHTML = ''
})

describe('Sidebar navigation (navigation.js)', () => {
  it('keeps the four everyday tasks on top, then a flat secondary area, Advanced and Settings', () => {
    const sidebar = mountSidebar()
    expect(sectionHrefs(sidebar, 'primary')).toEqual(['/', '/services', '/agents', '/certs'])
    expect(sectionHrefs(sidebar, 'secondary')).toEqual(['/logs', '/notifications', '/plugins'])
    expect(sectionHrefs(sidebar, 'advanced')).toEqual(['/relay-listeners', '/egress-profiles', '/pki', '/plugins/marketplace'])
    expect(sidebar.get('.sidebar__footer').find('a').attributes('href')).toBe('/settings')

    const primaryLabels = expandedNav(sidebar).get('[data-nav-section="primary"]').findAll('a').map((a) => a.text())
    expect(primaryLabels).toEqual(['概览', '服务', '节点', '证书'])
  })

  it('has a single group heading (Advanced); the secondary area has no heading', () => {
    const sidebar = mountSidebar()
    const headers = expandedNav(sidebar).findAll('.nav-group__header')
    expect(headers).toHaveLength(1)
    expect(headers[0].text()).toBe('高级')
    expect(expandedNav(sidebar).get('[data-nav-section="secondary"]').find('.nav-group__header').exists()).toBe(false)
  })

  it('no longer offers HTTP rules or L4 rules entries', () => {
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
  ])('keeps the marketplace active on %s without activating Plugins', async (routeName, routePath) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mountSidebar()
    await flushPromises()
    const links = expandedNav(sidebar).findAll('a')
    expect(links.find((a) => a.attributes('href') === '/plugins/marketplace').attributes('aria-current')).toBe('page')
    expect(links.find((a) => a.attributes('href') === '/plugins').attributes('aria-current')).toBeUndefined()
    expect(advancedHeader(sidebar).attributes('aria-expanded')).toBe('true')
  })

  it('renders declared plugin UI pages in a collapsible Plugin apps group', async () => {
    pluginRoutes.value = [{ id: 'cloudflare-dns', label: '域名 Token', href: '/panel-api/plugins/cloudflare-dns/' }]
    const sidebar = mountSidebar()
    await flushPromises()
    expect(sectionHrefs(sidebar, 'secondary')).toEqual(['/logs', '/notifications', '/plugins'])
    expect(sectionHrefs(sidebar, 'pluginApps')).toEqual(['/panel-api/plugins/cloudflare-dns/'])
    const group = expandedNav(sidebar).get('[data-nav-section="pluginApps"]')
    const header = group.get('.nav-group__header')
    expect(header.text()).toContain('插件应用')
    // Starts open; the toggle collapses it and is persisted next to Advanced.
    expect(header.attributes('aria-expanded')).toBe('true')
    expect(group.text()).toContain('域名 Token')
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups')).sort()).toEqual(['advanced', 'pluginApps'])
  })

  it('hides the Plugin apps group when no plugin declares a UI page', () => {
    const sidebar = mountSidebar()
    expect(sidebar.find('[data-nav-section="pluginApps"]').exists()).toBe(false)
  })

  it('lists plugin apps in their own popup on the collapsed rail', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    pluginRoutes.value = [{ id: 'dns', label: 'DNS', href: '/panel-api/plugins/dns/' }]
    const sidebar = mountSidebar()
    await flushPromises()
    const trigger = sidebar.get('button[data-nav-group="pluginApps"]')
    expect(trigger.attributes('aria-label')).toBe('插件应用')
    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    const popup = sidebar.get('#sidebar-popup-pluginApps')
    expect(popup.findAll('a.sidebar__hover-popup__item').map((a) => a.attributes('href'))).toEqual(['/panel-api/plugins/dns/'])
  })

  it('starts with Advanced collapsed and persists the manual toggle', async () => {
    const sidebar = mountSidebar()
    const header = advancedHeader(sidebar)
    expect(header.attributes('aria-expanded')).toBe('false')
    expect(header.attributes('aria-controls')).toBe('sidebar-group-advanced')

    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('true')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual([])

    const remount = mountSidebar()
    expect(advancedHeader(remount).attributes('aria-expanded')).toBe('true')

    await advancedHeader(remount).trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual(['advanced'])
  })

  it('applies sidebar_collapsed_groups only to Advanced and ignores legacy group keys', () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['observe', 'extend']))
    const sidebar = mountSidebar()
    expect(advancedHeader(sidebar).attributes('aria-expanded')).toBe('true')
    expect(sectionHrefs(sidebar, 'secondary')).toEqual(['/logs', '/notifications', '/plugins'])
  })

  it('automatically expands Advanced when one of its pages is active', async () => {
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    expect(advancedHeader(sidebar).attributes('aria-expanded')).toBe('true')
    expect(advancedHeader(sidebar).classes()).toContain('nav-group__header--active')
    const pki = expandedNav(sidebar).findAll('a').find((a) => a.attributes('href') === '/pki')
    expect(pki.attributes('aria-current')).toBe('page')
  })

  it('collapses with sidebar_collapsed and keeps every entry reachable as labelled icons', async () => {
    const sidebar = mountSidebar()
    await sidebar.get('.sidebar__collapse-btn').trigger('click')
    expect(localStorage.getItem('sidebar_collapsed')).toBe('true')
    expect(sidebar.classes()).toContain('sidebar--collapsed')

    const collapsedNav = sidebar.get('.sidebar__nav--collapsed')
    const iconLinks = collapsedNav.findAll('a.sidebar__nav-icon')
    expect(iconLinks.map((a) => a.attributes('href'))).toEqual(['/', '/services', '/agents', '/certs', '/logs', '/notifications', '/plugins'])
    expect(iconLinks.map((a) => a.attributes('aria-label'))).toEqual(['概览', '服务', '节点', '证书', '日志', '通知', '插件'])
    expect(sidebar.get('.sidebar__footer a.sidebar__nav-icon').attributes('aria-label')).toBe('设置')

    const remount = mountSidebar()
    expect(remount.classes()).toContain('sidebar--collapsed')
  })

  it('opens the Advanced popup from the collapsed rail and releases it with Escape', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    const sidebar = mountSidebar()
    const button = sidebar.get('button.sidebar__nav-icon[aria-label="高级"]')
    expect(button.attributes('aria-expanded')).toBe('false')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(button.element.closest('.sidebar__nav-icon-wrap').classList.contains('sidebar__nav-icon-wrap--pinned')).toBe(true)
    const popupHrefs = sidebar.findAll('a.sidebar__hover-popup__item').map((a) => a.attributes('href'))
    expect(popupHrefs).toEqual(['/relay-listeners', '/egress-profiles', '/pki', '/plugins/marketplace'])

    await button.trigger('keydown', { key: 'Escape' })
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(button.element)
  })
})

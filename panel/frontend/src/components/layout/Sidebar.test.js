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
  usePluginUIRoutes: () => ({ routes: pluginRoutes }),
  pluginChildrenForGroup: (routes, group) => (routes || [])
    .filter((route) => route.group === group)
    .map((route) => ({ label: route.label, href: route.href, id: route.id }))
}))

vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({
    refreshActor: async () => undefined,
    visibleAccessManagement: {
      value: {
        id: 'users-and-resources',
        label: '用户与资源管理',
        children: [
          { id: 'users', label: '用户管理', path: '/access/users', routeName: 'access-users' },
          { id: 'resource-groups', label: '资源组管理', path: '/access/resource-groups', routeName: 'access-resource-groups' }
        ]
      }
    }
  }),
  isAccessManagementChildActive: () => false
}))

const retiredAccessLabels = ['用户与资源管理', '用户管理', '资源组管理']
const retiredAccessHrefs = ['/access', '/access/users', '/access/resource-groups']

describe('Sidebar plugin UI routes', () => {
  it('does not hardcode a Cloudflare mapping page', () => {
    pluginRoutes.value = []
    const sidebar = mount(Sidebar)
    expect(sidebar.findAll('a').some((item) => (item.attributes('href') || '').includes('cloudflare-dns'))).toBe(false)
    expect(sidebar.text()).not.toContain('域名 Token')
    sidebar.unmount()
  })

  it('keeps marketplace and installed plugins in the plugin menu', () => {
    pluginRoutes.value = []
    const sidebar = mount(Sidebar)
    const hrefs = sidebar.findAll('a').map((item) => item.attributes('href'))
    expect(hrefs).toContain('/plugins/marketplace')
    expect(hrefs).toContain('/plugins')
    expect(hrefs).not.toContain('/resource-groups')
    expect(hrefs).not.toContain('/plugins/repositories')
    expect(hrefs).toContain('/settings')
    expect(sidebar.text()).toContain('插件市场')
    expect(sidebar.text()).toContain('已安装插件')
    expect(sidebar.text()).not.toContain('插件资源组')
    expect(sidebar.text()).not.toContain('插件仓库')
    expect(sidebar.text()).toContain('设置')
    sidebar.unmount()
  })

  it('does not show retired access management even when an actor would have been authorized', () => {
    pluginRoutes.value = []
    const sidebar = mount(Sidebar)
    const hrefs = sidebar.findAll('a').map((item) => item.attributes('href'))
    for (const label of retiredAccessLabels) {
      expect(sidebar.text()).not.toContain(label)
    }
    for (const href of retiredAccessHrefs) {
      expect(hrefs).not.toContain(href)
    }
    expect(hrefs).not.toContain('/resource-groups')
    expect(hrefs).toContain('/settings')
    sidebar.unmount()
  })

  it('renders a declared plugin UI route instead of a panel-configured page', async () => {
    pluginRoutes.value = [{
      id: 'cloudflare-dns',
      label: '域名 Token',
      group: '基础设施',
      href: '/panel-api/plugins/cloudflare-dns/'
    }]
    const sidebar = mount(Sidebar)
    await flushPromises()
    const link = sidebar.findAll('a').find((item) => item.attributes('href') === '/panel-api/plugins/cloudflare-dns/')
    expect(link).toBeTruthy()
    expect(link.text()).toContain('域名 Token')
    expect(sidebar.find('[data-testid="mapping-create"]').exists()).toBe(false)
    sidebar.unmount()
  })
})

describe('Sidebar navigation semantics', () => {
  afterEach(() => {
    route.name = 'dashboard'
    route.path = '/'
    localStorage.removeItem('sidebar_collapsed')
    localStorage.removeItem('sidebar_open_groups')
  })

  it('offers the service list as a daily entry', () => {
    pluginRoutes.value = []
    const sidebar = mount(Sidebar)
    const link = sidebar.findAll('a').find((item) => item.attributes('href') === '/services')
    expect(link).toBeTruthy()
    expect(link.text()).toContain('服务')
    sidebar.unmount()
  })

  it('links L4 rules under the traffic management group', () => {
    pluginRoutes.value = []
    const sidebar = mount(Sidebar)
    const trafficGroup = sidebar.findAll('.nav-group')
      .find((group) => group.find('.nav-group__header').text().includes('流量管理'))
    expect(trafficGroup).toBeTruthy()
    const l4Link = trafficGroup.findAll('a').find((a) => a.attributes('href') === '/l4')
    expect(l4Link).toBeTruthy()
    expect(l4Link.text()).toContain('L4 规则')
    sidebar.unmount()
  })

  it('links notifications next to logs under the infrastructure group and marks active state', async () => {
    pluginRoutes.value = []
    route.name = 'notifications'
    route.path = '/notifications'
    const sidebar = mount(Sidebar)
    await flushPromises()
    const infraGroup = sidebar.findAll('.nav-group')
      .find((group) => group.find('.nav-group__header').text().includes('基础设施'))
    expect(infraGroup).toBeTruthy()
    const notifLink = infraGroup.findAll('a').find((a) => a.attributes('href') === '/notifications')
    expect(notifLink).toBeTruthy()
    expect(notifLink.text()).toContain('通知中心')
    expect(notifLink.classes()).toContain('sidebar__nav-item--child-active')
    expect(notifLink.attributes('aria-current')).toBe('page')
    sidebar.unmount()
  })

  it('marks the active top-level item with aria-current', async () => {
    route.name = 'settings'
    route.path = '/settings'
    const sidebar = mount(Sidebar)
    await flushPromises()
    const settingsLink = sidebar.findAll('a.sidebar__nav-item')
      .find((a) => a.attributes('href') === '/settings')
    expect(settingsLink.attributes('aria-current')).toBe('page')
    const homeLink = sidebar.findAll('a.sidebar__nav-item')
      .find((a) => a.attributes('href') === '/')
    expect(homeLink.attributes('aria-current')).toBeUndefined()
    sidebar.unmount()
  })

  it('exposes aria-expanded on group headers and toggles it', async () => {
    const sidebar = mount(Sidebar)
    const header = sidebar.findAll('button.nav-group__header')
      .find((button) => button.text().includes('流量管理'))
    expect(header.attributes('aria-expanded')).toBe('true')
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    sidebar.unmount()
  })

  it('renders collapsed group icons with button semantics', () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    const sidebar = mount(Sidebar)
    const collapsedButton = sidebar.findAll('button.sidebar__nav-icon')
      .find((button) => button.attributes('aria-label') === '流量管理')
    expect(collapsedButton).toBeTruthy()
    expect(collapsedButton.attributes('tabindex')).toBeUndefined()
    const l4Link = sidebar.findAll('a.sidebar__hover-popup__item')
      .find((a) => a.attributes('href') === '/l4')
    expect(l4Link).toBeTruthy()
    expect(l4Link.text()).toContain('L4 规则')
    sidebar.unmount()
  })

  it('pins and releases the collapsed group popup on button clicks', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    const sidebar = mount(Sidebar)
    const collapsedButton = sidebar.findAll('button.sidebar__nav-icon')
      .find((button) => button.attributes('aria-label') === '流量管理')
    expect(collapsedButton.attributes('aria-expanded')).toBe('false')
    const wrap = collapsedButton.element.closest('.sidebar__nav-icon-wrap')
    expect(wrap.classList.contains('sidebar__nav-icon-wrap--pinned')).toBe(false)
    await collapsedButton.trigger('click')
    expect(collapsedButton.attributes('aria-expanded')).toBe('true')
    expect(wrap.classList.contains('sidebar__nav-icon-wrap--pinned')).toBe(true)
    await collapsedButton.trigger('keydown', { key: 'Escape' })
    expect(collapsedButton.attributes('aria-expanded')).toBe('false')
    expect(wrap.classList.contains('sidebar__nav-icon-wrap--pinned')).toBe(false)
    sidebar.unmount()
  })

  it.each([
    ['plugin-marketplace', '/plugins/marketplace'],
    ['plugin-marketplace-detail', '/plugins/marketplace/demo.plugin'],
    ['plugin-repositories', '/plugins/repositories'],
  ])('keeps 插件市场 active on %s (%s) without activating 已安装插件', async (routeName, routePath) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mount(Sidebar)
    await flushPromises()

    const marketplaceLink = sidebar.findAll('a.sidebar__nav-item--child')
      .find((a) => a.attributes('href') === '/plugins/marketplace')
    const installedLink = sidebar.findAll('a.sidebar__nav-item--child')
      .find((a) => a.attributes('href') === '/plugins')
    const collapsedMarketplaceLink = sidebar.findAll('a.sidebar__hover-popup__item')
      .find((a) => a.attributes('href') === '/plugins/marketplace')
    const pluginGroupHeader = sidebar.findAll('button.nav-group__header')
      .find((button) => button.text().includes('插件'))

    expect(marketplaceLink.classes()).toContain('sidebar__nav-item--child-active')
    expect(marketplaceLink.attributes('aria-current')).toBe('page')
    expect(collapsedMarketplaceLink.classes()).toContain('sidebar__hover-popup__item--active')
    expect(collapsedMarketplaceLink.attributes('aria-current')).toBe('page')
    expect(pluginGroupHeader.classes()).toContain('nav-group__header--active')

    expect(installedLink.classes()).not.toContain('sidebar__nav-item--child-active')
    expect(installedLink.attributes('aria-current')).toBeUndefined()
    sidebar.unmount()
  })
})

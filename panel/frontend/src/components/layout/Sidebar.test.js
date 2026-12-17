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
  const wrapper = mount(Sidebar)
  mounted.push(wrapper)
  return wrapper
}

function group(wrapper, label) {
  return wrapper.findAll('.nav-group').find((item) => item.find('.nav-group__header').text().includes(label))
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  route.name = 'dashboard'
  route.path = '/'
  pluginRoutes.value = []
  localStorage.removeItem('sidebar_collapsed')
  localStorage.removeItem('sidebar_collapsed_groups')
})

describe('Sidebar task-oriented navigation', () => {
  it('lists 概览 · 服务 · 节点 · 证书 · 观测 · 扩展 · 高级 · 设置 in order', () => {
    const sidebar = mountSidebar()
    const expanded = sidebar.get('.sidebar__nav:not(.sidebar__nav--collapsed)')
    const entries = expanded.element.querySelectorAll(':scope > .sidebar__nav-item, :scope > .nav-group > .nav-group__header')
    expect([...entries].map((el) => el.textContent.trim())).toEqual([
      '概览', '服务', '节点', '证书', '观测', '扩展', '高级', '设置'
    ])
    const topHrefs = [...expanded.element.querySelectorAll(':scope > a.sidebar__nav-item')].map((a) => a.getAttribute('href'))
    expect(topHrefs).toEqual(['/', '/services', '/agents', '/certs', '/settings'])
  })

  it('places logs/notifications, plugins/marketplace and relay/egress/PKI in their groups', () => {
    const sidebar = mountSidebar()
    const hrefs = (label) => group(sidebar, label).findAll('a').map((a) => a.attributes('href'))
    expect(hrefs('观测')).toEqual(['/logs', '/notifications'])
    expect(hrefs('扩展')).toEqual(['/plugins', '/plugins/marketplace'])
    expect(hrefs('高级')).toEqual(['/relay-listeners', '/egress-profiles', '/pki'])
  })

  it('no longer offers HTTP rules or L4 rules entries', () => {
    const sidebar = mountSidebar()
    const hrefs = sidebar.findAll('a').map((a) => a.attributes('href'))
    expect(hrefs).not.toContain('/rules')
    expect(hrefs).not.toContain('/l4')
    expect(sidebar.text()).not.toContain('HTTP 规则')
    expect(sidebar.text()).not.toContain('L4 规则')
  })

  it('marks the services item active on list, create and detail routes', async () => {
    for (const [name, path] of [['services', '/services'], ['service-create', '/services/new'], ['service-detail', '/services/12']]) {
      route.name = name
      route.path = path
      const sidebar = mountSidebar()
      await flushPromises()
      const link = sidebar.findAll('a.sidebar__nav-item').find((a) => a.attributes('href') === '/services')
      expect(link.attributes('aria-current'), name).toBe('page')
      sidebar.unmount()
      mounted.pop()
    }
  })

  it('marks the active child and its group header', async () => {
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    const advanced = group(sidebar, '高级')
    const pkiLink = advanced.findAll('a').find((a) => a.attributes('href') === '/pki')
    expect(pkiLink.classes()).toContain('sidebar__nav-item--child-active')
    expect(pkiLink.attributes('aria-current')).toBe('page')
    expect(advanced.get('.nav-group__header').classes()).toContain('nav-group__header--active')
  })

  it.each([
    ['plugin-marketplace', '/plugins/marketplace'],
    ['plugin-marketplace-detail', '/plugins/marketplace/demo.plugin'],
    ['plugin-repositories', '/plugins/repositories'],
  ])('keeps 市场 active on %s without activating 插件', async (routeName, routePath) => {
    route.name = routeName
    route.path = routePath
    const sidebar = mountSidebar()
    await flushPromises()
    const marketplace = sidebar.findAll('a.sidebar__nav-item--child').find((a) => a.attributes('href') === '/plugins/marketplace')
    const installed = sidebar.findAll('a.sidebar__nav-item--child').find((a) => a.attributes('href') === '/plugins')
    expect(marketplace.attributes('aria-current')).toBe('page')
    expect(installed.attributes('aria-current')).toBeUndefined()
  })

  it('renders declared plugin UI routes inside the extend group', async () => {
    pluginRoutes.value = [{ id: 'cloudflare-dns', label: '域名 Token', group: '基础设施', href: '/panel-api/plugins/cloudflare-dns/' }]
    const sidebar = mountSidebar()
    await flushPromises()
    const link = group(sidebar, '扩展').findAll('a').find((a) => a.attributes('href') === '/panel-api/plugins/cloudflare-dns/')
    expect(link.text()).toContain('域名 Token')
  })

  it('defaults the advanced group to collapsed while everyday groups start expanded', () => {
    const sidebar = mountSidebar()
    expect(group(sidebar, '观测').get('.nav-group__header').attributes('aria-expanded')).toBe('true')
    expect(group(sidebar, '扩展').get('.nav-group__header').attributes('aria-expanded')).toBe('true')
    expect(group(sidebar, '高级').get('.nav-group__header').attributes('aria-expanded')).toBe('false')
  })

  it('toggles groups with aria-expanded and persists manual preferences', async () => {
    const sidebar = mountSidebar()
    const advancedHeader = group(sidebar, '高级').get('.nav-group__header')
    expect(advancedHeader.attributes('aria-expanded')).toBe('false')

    await advancedHeader.trigger('click')
    expect(advancedHeader.attributes('aria-expanded')).toBe('true')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual([])

    const expandedRemount = mountSidebar()
    expect(group(expandedRemount, '高级').get('.nav-group__header').attributes('aria-expanded')).toBe('true')

    const observeHeader = group(expandedRemount, '观测').get('.nav-group__header')
    await observeHeader.trigger('click')
    expect(observeHeader.attributes('aria-expanded')).toBe('false')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups'))).toEqual(['observe'])

    const persistedRemount = mountSidebar()
    expect(group(persistedRemount, '观测').get('.nav-group__header').attributes('aria-expanded')).toBe('false')
    expect(group(persistedRemount, '高级').get('.nav-group__header').attributes('aria-expanded')).toBe('true')
  })

  it('automatically expands the advanced group when an advanced route is active', async () => {
    route.name = 'pki'
    route.path = '/pki'
    const sidebar = mountSidebar()
    await flushPromises()
    expect(group(sidebar, '高级').get('.nav-group__header').attributes('aria-expanded')).toBe('true')
  })

  it('expands a collapsed group when it holds the current page', async () => {
    localStorage.setItem('sidebar_collapsed_groups', JSON.stringify(['observe']))
    route.name = 'logs'
    route.path = '/logs'
    const sidebar = mountSidebar()
    await flushPromises()
    expect(group(sidebar, '观测').get('.nav-group__header').attributes('aria-expanded')).toBe('true')
  })

  it('renders collapsed group icons as buttons that pin and release their popup', async () => {
    localStorage.setItem('sidebar_collapsed', 'true')
    const sidebar = mountSidebar()
    const button = sidebar.findAll('button.sidebar__nav-icon').find((b) => b.attributes('aria-label') === '高级')
    expect(button.attributes('aria-expanded')).toBe('false')
    const wrap = button.element.closest('.sidebar__nav-icon-wrap')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(wrap.classList.contains('sidebar__nav-icon-wrap--pinned')).toBe(true)
    await button.trigger('keydown', { key: 'Escape' })
    expect(button.attributes('aria-expanded')).toBe('false')
    const relay = sidebar.findAll('a.sidebar__hover-popup__item').find((a) => a.attributes('href') === '/relay-listeners')
    expect(relay.text()).toContain('Relay 监听器')
  })
})

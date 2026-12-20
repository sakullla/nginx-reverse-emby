import { describe, expect, it, vi } from 'vitest'
import {
  BOTTOM_NAV_KEYS,
  COLLAPSIBLE_GROUP_KEYS,
  NAV_FOOTER,
  NAV_SECTIONS,
  NETWORK_GROUP_KEY,
  OBSERVE_GROUP_KEY,
  PLUGIN_APPS_GROUP_KEY,
  PLUGINS_GROUP_KEY,
  PRIMARY_GROUP_KEY,
  SECURITY_GROUP_KEY,
  allNavDestinations,
  buildNavSections,
  isNavItemActive,
  navBreadcrumbs,
  navBreadcrumbSection
} from './navigation'
import { t } from '../../i18n'

vi.mock('../../api', () => ({ verifyToken: vi.fn(async () => true) }))
vi.mock('../../api/setup', () => ({ fetchSetupStatus: vi.fn(async () => ({ ok: true })) }))

const { default: router } = await import('../../router/index.js')

const allItems = [...NAV_SECTIONS.flatMap((section) => section.items), ...NAV_FOOTER]

describe('navigation config', () => {
  it('organizes Core, Network, Security, Observe and Plugins with clear domain boundaries', () => {
    expect(NAV_SECTIONS.map((section) => section.key)).toEqual([
      PRIMARY_GROUP_KEY,
      NETWORK_GROUP_KEY,
      SECURITY_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY
    ])
    expect(NAV_SECTIONS[0].items.map((item) => item.to)).toEqual(['/', '/services'])
    expect(NAV_SECTIONS[1].items.map((item) => item.to)).toEqual(['/agents', '/relay-listeners', '/egress-profiles'])
    expect(NAV_SECTIONS[2].items.map((item) => item.to)).toEqual(['/certs', '/pki'])
    expect(NAV_SECTIONS[3].items.map((item) => item.to)).toEqual(['/logs', '/notifications'])
    expect(NAV_SECTIONS[4].items.map((item) => item.to)).toEqual(['/plugins', '/plugins/marketplace'])
    expect(COLLAPSIBLE_GROUP_KEYS).toEqual([
      NETWORK_GROUP_KEY,
      SECURITY_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY,
      PLUGIN_APPS_GROUP_KEY
    ])
    expect(NAV_FOOTER.map((item) => item.to)).toEqual(['/settings'])
    expect(BOTTOM_NAV_KEYS).toEqual(['overview', 'services', 'nodes'])
  })

  it('makes every named in-app route reachable from a nav entry', () => {
    const skipped = new Set(['login', 'setup', 'design-system'])
    const named = router.getRoutes().filter((record) => record.name && !skipped.has(String(record.name)))
    expect(named.length).toBeGreaterThan(10)
    for (const record of named) {
      const name = String(record.name)
      const owner = allItems.find((item) => item.match.includes(name))
      expect(owner, `route ${name} has no navigation entry`).toBeTruthy()
      expect(router.resolve(owner.to).name, owner.to).toBe(owner.routeName)
    }
  })

  it('links every destination to a resolvable route', () => {
    for (const to of allNavDestinations()) {
      expect(router.resolve(to).matched.length, to).toBeGreaterThan(0)
    }
  })

  it('matches active items by route name, including sub-pages', () => {
    const services = allItems.find((item) => item.key === 'services')
    const marketplace = allItems.find((item) => item.key === 'marketplace')
    const plugins = allItems.find((item) => item.key === 'plugins')
    expect(isNavItemActive(services, { name: 'service-detail', path: '/services/9' })).toBe(true)
    expect(isNavItemActive(marketplace, { name: 'plugin-repositories', path: '/plugins/repositories' })).toBe(true)
    expect(isNavItemActive(plugins, { name: 'plugin-repositories', path: '/plugins/repositories' })).toBe(false)
    expect(isNavItemActive({ href: '/x' }, { name: 'dashboard', path: '/' })).toBe(false)
  })

  it('derives multi-level breadcrumbs mirroring the domain navigation hierarchy', () => {
    expect(navBreadcrumbs('dashboard', t)).toEqual([])
    expect(navBreadcrumbs('services', t)).toEqual([])
    expect(navBreadcrumbs('settings', t)).toEqual([])
    expect(navBreadcrumbs('service-detail', t)).toEqual([{ label: '服务', to: '/services' }])
    expect(navBreadcrumbs('agents', t)).toEqual([{ label: '网络与节点', to: null }])
    expect(navBreadcrumbs('agent-detail', t)).toEqual([
      { label: '网络与节点', to: null },
      { label: '节点', to: '/agents' }
    ])
    expect(navBreadcrumbs('relay-listeners', t)).toEqual([{ label: '网络与节点', to: null }])
    expect(navBreadcrumbs('egress-profiles', t)).toEqual([{ label: '网络与节点', to: null }])
    expect(navBreadcrumbs('certs', t)).toEqual([{ label: '证书与安全', to: null }])
    expect(navBreadcrumbs('pki', t)).toEqual([{ label: '证书与安全', to: null }])
    expect(navBreadcrumbs('logs', t)).toEqual([{ label: '观测', to: null }])
    expect(navBreadcrumbs('notifications', t)).toEqual([{ label: '观测', to: null }])
    expect(navBreadcrumbs('plugins', t)).toEqual([{ label: '插件', to: null }])
    expect(navBreadcrumbs('plugin-detail', t)).toEqual([
      { label: '插件', to: null },
      { label: '已安装', to: '/plugins' }
    ])
    expect(navBreadcrumbs('plugin-marketplace', t)).toEqual([{ label: '插件', to: null }])
    expect(navBreadcrumbs('plugin-repositories', t)).toEqual([
      { label: '插件', to: null },
      { label: '插件市场', to: '/plugins/marketplace' }
    ])
    expect(navBreadcrumbs('unknown', t)).toEqual([])

    // Direct parent helper remains consistent.
    expect(navBreadcrumbSection('plugin-repositories', t)).toEqual({ label: '插件市场', to: '/plugins/marketplace' })
    expect(navBreadcrumbSection('pki', t)).toEqual({ label: '证书与安全', to: null })
    expect(navBreadcrumbSection('dashboard', t)).toBeNull()
  })

  it('appends deduplicated declared plugin UI pages as a dedicated pluginApps section', () => {
    const sections = buildNavSections(t, [
      { id: 'dns', label: 'DNS', href: '/panel-api/plugins/dns/' },
      { id: 'broken' },
      { id: 'dns-dup', label: 'DNS again', href: '/panel-api/plugins/dns/' }
    ])
    expect(sections.map((section) => section.key)).toEqual([
      PRIMARY_GROUP_KEY,
      NETWORK_GROUP_KEY,
      SECURITY_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY,
      PLUGIN_APPS_GROUP_KEY
    ])
    const appsSection = sections.find((section) => section.key === PLUGIN_APPS_GROUP_KEY)
    expect(appsSection).toMatchObject({ label: '插件应用', collapsible: true, externalList: true })
    expect(appsSection.items).toHaveLength(1)
    expect(appsSection.items[0]).toMatchObject({ href: '/panel-api/plugins/dns/', label: 'DNS', external: true })
    expect(sections.find((section) => section.key === NETWORK_GROUP_KEY).label).toBe('网络与节点')
    expect(sections.find((section) => section.key === SECURITY_GROUP_KEY).label).toBe('证书与安全')
  })

  it('omits the pluginApps section when no plugin declares a UI page', () => {
    const empty = buildNavSections(t, [])
    expect(empty.map((section) => section.key)).toEqual([
      PRIMARY_GROUP_KEY,
      NETWORK_GROUP_KEY,
      SECURITY_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY
    ])
    expect(buildNavSections(t, undefined).find((section) => section.key === PLUGIN_APPS_GROUP_KEY)).toBeUndefined()
  })
})

import { describe, expect, it, vi } from 'vitest'
import {
  ADVANCED_GROUP_KEY,
  BOTTOM_NAV_KEYS,
  COLLAPSIBLE_GROUP_KEYS,
  PLUGIN_APPS_GROUP_KEY,
  NAV_FOOTER,
  NAV_SECTIONS,
  allNavDestinations,
  buildNavSections,
  isNavItemActive,
  navBreadcrumbSection
} from './navigation'
import { t } from '../../i18n'

vi.mock('../../api', () => ({ verifyToken: vi.fn(async () => true) }))
vi.mock('../../api/setup', () => ({ fetchSetupStatus: vi.fn(async () => ({ ok: true })) }))

const { default: router } = await import('../../router/index.js')

const allItems = [...NAV_SECTIONS.flatMap((section) => section.items), ...NAV_FOOTER]

describe('navigation config', () => {
  it('puts Overview, Services, Nodes and Certificates first, with Plugin apps and Advanced as the collapsible groups', () => {
    expect(NAV_SECTIONS.map((section) => section.key)).toEqual(['primary', 'secondary', PLUGIN_APPS_GROUP_KEY, ADVANCED_GROUP_KEY])
    expect(NAV_SECTIONS[0].items.map((item) => item.to)).toEqual(['/', '/services', '/agents', '/certs'])
    expect(NAV_SECTIONS[1].items.map((item) => item.to)).toEqual(['/logs', '/notifications', '/plugins'])
    expect(NAV_SECTIONS[2].items).toEqual([])
    expect(NAV_SECTIONS[3].items.map((item) => item.to)).toEqual(['/relay-listeners', '/egress-profiles', '/pki', '/plugins/marketplace'])
    expect(COLLAPSIBLE_GROUP_KEYS).toEqual([PLUGIN_APPS_GROUP_KEY, ADVANCED_GROUP_KEY])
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
      // The entry itself points at a real route.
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

  it('derives the breadcrumb section from the config', () => {
    expect(navBreadcrumbSection('dashboard', t)).toBeNull()
    expect(navBreadcrumbSection('logs', t)).toBeNull()
    expect(navBreadcrumbSection('settings', t)).toBeNull()
    expect(navBreadcrumbSection('service-detail', t)).toEqual({ label: '服务', to: '/services' })
    expect(navBreadcrumbSection('agent-detail', t)).toEqual({ label: '节点', to: '/agents' })
    expect(navBreadcrumbSection('plugin-detail', t)).toEqual({ label: '插件', to: '/plugins' })
    expect(navBreadcrumbSection('plugin-repositories', t)).toEqual({ label: '插件市场', to: '/plugins/marketplace' })
    expect(navBreadcrumbSection('pki', t)).toEqual({ label: '高级', to: null })
    expect(navBreadcrumbSection('unknown', t)).toBeNull()
  })

  it('puts plugin UI pages into the collapsible Plugin apps group only', () => {
    const sections = buildNavSections(t, [
      { id: 'dns', label: 'DNS', href: '/panel-api/plugins/dns/' },
      { id: 'broken' },
      { id: 'dns-dup', label: 'DNS again', href: '/panel-api/plugins/dns/' }
    ])
    expect(sections.map((section) => section.key)).toEqual(['primary', 'secondary', PLUGIN_APPS_GROUP_KEY, ADVANCED_GROUP_KEY])
    const secondary = sections.find((section) => section.key === 'secondary')
    expect(secondary.items.map((item) => item.to)).toEqual(['/logs', '/notifications', '/plugins'])
    const apps = sections.find((section) => section.key === PLUGIN_APPS_GROUP_KEY)
    expect(apps).toMatchObject({ label: '插件应用', collapsible: true })
    expect(apps.items).toHaveLength(1)
    expect(apps.items[0]).toMatchObject({ href: '/panel-api/plugins/dns/', label: 'DNS' })
    expect(sections.find((section) => section.key === ADVANCED_GROUP_KEY).label).toBe('高级')
  })

  it('omits the Plugin apps group when no plugin declares a UI page', () => {
    expect(buildNavSections(t, []).map((section) => section.key)).toEqual(['primary', 'secondary', ADVANCED_GROUP_KEY])
    expect(buildNavSections(t, undefined).map((section) => section.key)).toEqual(['primary', 'secondary', ADVANCED_GROUP_KEY])
  })
})

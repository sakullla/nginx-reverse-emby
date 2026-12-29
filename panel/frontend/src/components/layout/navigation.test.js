import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  BOTTOM_NAV_KEYS,
  COLLAPSIBLE_GROUP_KEYS,
  INFRASTRUCTURE_GROUP_KEY,
  NAV_FOOTER,
  NAV_SECTIONS,
  OBSERVE_GROUP_KEY,
  PLUGIN_APPS_GROUP_KEY,
  PLUGINS_GROUP_KEY,
  PRIMARY_GROUP_KEY,
  allNavDestinations,
  buildNavSections,
  isNavItemActive,
  navBreadcrumbs,
  navBreadcrumbSection
} from './navigation'
import { t } from '../../i18n'

vi.mock('../../api', () => ({ verifyToken: vi.fn(async () => true) }))
vi.mock('../../api/setup', () => ({ fetchSetupStatus: vi.fn(async () => ({ ok: true })) }))

const { default: router, resetAuthVerificationCache, resetSetupStatusCache } = await import('../../router/index.js')

const allItems = [...NAV_SECTIONS.flatMap((section) => section.items), ...NAV_FOOTER]

describe('navigation config', () => {
  it('organizes Core, Infrastructure, Observe & Alerts, and Extensions with clear unified centers', () => {
    expect(NAV_SECTIONS.map((section) => section.key)).toEqual([
      PRIMARY_GROUP_KEY,
      INFRASTRUCTURE_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY
    ])
    expect(NAV_SECTIONS[0].items.map((item) => item.to)).toEqual(['/', '/services'])
    expect(NAV_SECTIONS[1].items.map((item) => item.to)).toEqual(['/agents', '/certs', '/relay-listeners'])
    expect(NAV_SECTIONS[2].items.map((item) => item.to)).toEqual(['/notifications', '/logs'])
    expect(NAV_SECTIONS[3].items.map((item) => item.to)).toEqual(['/plugins'])
    expect(COLLAPSIBLE_GROUP_KEYS).toEqual([
      INFRASTRUCTURE_GROUP_KEY,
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

  it('matches active items by route name, including unified center sub-pages', () => {
    const services = allItems.find((item) => item.key === 'services')
    const certificates = allItems.find((item) => item.key === 'certificates')
    const network = allItems.find((item) => item.key === 'network')
    const plugins = allItems.find((item) => item.key === 'plugins')

    expect(isNavItemActive(services, { name: 'service-detail', path: '/services/9' })).toBe(true)
    expect(isNavItemActive(certificates, { name: 'pki', path: '/pki' })).toBe(true)
    expect(isNavItemActive(network, { name: 'egress-profiles', path: '/egress-profiles' })).toBe(true)
    expect(isNavItemActive(plugins, { name: 'plugin-marketplace', path: '/plugins/marketplace' })).toBe(true)
    expect(isNavItemActive(plugins, { name: 'plugin-repositories', path: '/plugins/repositories' })).toBe(true)
    expect(isNavItemActive({ href: '/x' }, { name: 'dashboard', path: '/' })).toBe(false)
  })

  it('derives multi-level breadcrumbs mirroring the unified domain navigation hierarchy', () => {
    expect(navBreadcrumbs('dashboard', t)).toEqual([])
    expect(navBreadcrumbs('services', t)).toEqual([])
    expect(navBreadcrumbs('settings', t)).toEqual([])
    expect(navBreadcrumbs('service-detail', t)).toEqual([{ label: '服务', to: '/services' }])
    expect(navBreadcrumbs('agents', t)).toEqual([{ label: '基础设施', to: null }])
    expect(navBreadcrumbs('agent-detail', t)).toEqual([
      { label: '基础设施', to: null },
      { label: '节点', to: '/agents' }
    ])
    expect(navBreadcrumbs('certs', t)).toEqual([{ label: '基础设施', to: null }])
    expect(navBreadcrumbs('pki', t)).toEqual([
      { label: '基础设施', to: null },
      { label: '证书中心', to: '/certs' }
    ])
    expect(navBreadcrumbs('relay-listeners', t)).toEqual([{ label: '基础设施', to: null }])
    expect(navBreadcrumbs('egress-profiles', t)).toEqual([
      { label: '基础设施', to: null },
      { label: '网络与中继', to: '/relay-listeners' }
    ])
    expect(navBreadcrumbs('notifications', t)).toEqual([{ label: '观测与告警', to: null }])
    expect(navBreadcrumbs('logs', t)).toEqual([{ label: '观测与告警', to: null }])
    expect(navBreadcrumbs('plugins', t)).toEqual([{ label: '扩展生态', to: null }])
    expect(navBreadcrumbs('plugin-detail', t)).toEqual([
      { label: '扩展生态', to: null },
      { label: '插件中心', to: '/plugins' }
    ])
    expect(navBreadcrumbs('plugin-marketplace', t)).toEqual([
      { label: '扩展生态', to: null },
      { label: '插件中心', to: '/plugins' }
    ])
    expect(navBreadcrumbs('plugin-repositories', t)).toEqual([
      { label: '扩展生态', to: null },
      { label: '插件中心', to: '/plugins' }
    ])
    expect(navBreadcrumbs('unknown', t)).toEqual([])

    // Direct parent helper remains consistent.
    expect(navBreadcrumbSection('plugin-repositories', t)).toEqual({ label: '插件中心', to: '/plugins' })
    expect(navBreadcrumbSection('pki', t)).toEqual({ label: '证书中心', to: '/certs' })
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
      INFRASTRUCTURE_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY,
      PLUGIN_APPS_GROUP_KEY
    ])
    const appsSection = sections.find((section) => section.key === PLUGIN_APPS_GROUP_KEY)
    expect(appsSection).toMatchObject({ label: '插件应用', collapsible: true, externalList: true })
    expect(appsSection.items).toHaveLength(1)
    expect(appsSection.items[0]).toMatchObject({ href: '/panel-api/plugins/dns/', label: 'DNS', external: true })
    expect(sections.find((section) => section.key === INFRASTRUCTURE_GROUP_KEY).label).toBe('基础设施')
    expect(sections.find((section) => section.key === OBSERVE_GROUP_KEY).label).toBe('观测与告警')
    expect(sections.find((section) => section.key === PLUGINS_GROUP_KEY).label).toBe('扩展生态')
  })

  it('omits the pluginApps section when no plugin declares a UI page', () => {
    const empty = buildNavSections(t, [])
    expect(empty.map((section) => section.key)).toEqual([
      PRIMARY_GROUP_KEY,
      INFRASTRUCTURE_GROUP_KEY,
      OBSERVE_GROUP_KEY,
      PLUGINS_GROUP_KEY
    ])
    expect(buildNavSections(t, undefined).find((section) => section.key === PLUGIN_APPS_GROUP_KEY)).toBeUndefined()
  })
})

describe('router backward compatibility and unified navigation redirects', () => {
  beforeEach(() => {
    localStorage.setItem('panel_token', 'test-panel-token')
    resetAuthVerificationCache()
    resetSetupStatusCache()
  })

  afterEach(() => {
    localStorage.removeItem('panel_token')
    resetAuthVerificationCache()
    resetSetupStatusCache()
  })

  it('redirects /settings?tab=alerts to /notifications?view=channels while preserving other query params', async () => {
    await router.push('/settings?tab=alerts')
    expect(router.currentRoute.value.name).toBe('notifications')
    expect(router.currentRoute.value.path).toBe('/notifications')
    expect(router.currentRoute.value.query).toEqual({ view: 'channels' })

    await router.push('/settings?tab=alerts&service_id=42')
    expect(router.currentRoute.value.path).toBe('/notifications')
    expect(router.currentRoute.value.query).toEqual({ view: 'channels', service_id: '42' })

    await router.push('/settings?tab=alerts&view=deliveries&service_id=9')
    expect(router.currentRoute.value.path).toBe('/notifications')
    expect(router.currentRoute.value.query).toEqual({ view: 'deliveries', service_id: '9' })
  })

  it('redirects /settings?tab=egress to /egress-profiles while preserving other query params', async () => {
    await router.push('/settings?tab=egress')
    expect(router.currentRoute.value.name).toBe('egress-profiles')
    expect(router.currentRoute.value.path).toBe('/egress-profiles')
    expect(router.currentRoute.value.query).toEqual({})

    await router.push('/settings?tab=egress&agentId=edge-1')
    expect(router.currentRoute.value.path).toBe('/egress-profiles')
    expect(router.currentRoute.value.query).toEqual({ agentId: 'edge-1' })
  })

  it('supports /alerts alias redirecting to /notifications with query params intact', async () => {
    await router.push('/alerts')
    expect(router.currentRoute.value.name).toBe('notifications')
    expect(router.currentRoute.value.path).toBe('/notifications')

    await router.push('/alerts?view=rules&rule_id=alrl_1')
    expect(router.currentRoute.value.name).toBe('notifications')
    expect(router.currentRoute.value.query).toEqual({ view: 'rules', rule_id: 'alrl_1' })
  })

  it('preserves all legacy routes and query parameters 100%', async () => {
    await router.push('/rules?q=emby')
    expect(router.currentRoute.value.name).toBe('services')
    expect(router.currentRoute.value.query).toEqual({ q: 'emby', kind: 'web' })

    await router.push('/l4?agent=edge-1')
    expect(router.currentRoute.value.name).toBe('services')
    expect(router.currentRoute.value.query).toEqual({ agent: 'edge-1', kind: 'port' })

    const preservedPaths = [
      ['/services/new?kind=web', 'service-create'],
      ['/services/12', 'service-detail'],
      ['/agents?upgrade=1', 'agents'],
      ['/agents/edge-1', 'agent-detail'],
      ['/certs', 'certs'],
      ['/pki', 'pki'],
      ['/relay-listeners', 'relay-listeners'],
      ['/egress-profiles', 'egress-profiles'],
      ['/logs', 'logs'],
      ['/notifications?service_id=42', 'notifications'],
      ['/plugins', 'plugins'],
      ['/plugins/marketplace', 'plugin-marketplace'],
      ['/plugins/marketplace/demo-plugin', 'plugin-marketplace-detail'],
      ['/plugins/repositories', 'plugin-repositories'],
      ['/plugins/demo-plugin', 'plugin-detail'],
      ['/settings?tab=telegram', 'settings'],
      ['/settings?tab=mcp', 'settings'],
      ['/settings?tab=backup', 'settings'],
      ['/settings?tab=about', 'settings']
    ]

    for (const [fullPath, expectedName] of preservedPaths) {
      const resolved = router.resolve(fullPath)
      expect(resolved.name, fullPath).toBe(expectedName)
      expect(resolved.matched.length, fullPath).toBeGreaterThan(0)
    }
  })
})

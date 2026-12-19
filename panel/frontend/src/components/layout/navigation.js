// Single navigation config for the application shell. Sidebar, BottomNav (and
// its "More" drawer) and the TopBar breadcrumb all read this file, so a route
// gets its entry, active state and breadcrumb section in one place.
//
// Structure:
//   primary    – everyday tasks, always on top: Overview, Services, Nodes, Certs
//   secondary  – flat, no heading: Logs, Notifications, Plugins
//   pluginApps – collapsible "插件应用" group holding the external UI pages
//                declared by plugins; only shown when at least one exists
//   advanced   – collapsible: Relay, Egress, PKI, Marketplace
//   footer     – Settings (the sidebar adds the collapse button next to it)
//
// `icon` values are names resolved by NavIcon.vue (Phosphor icons).

export const ADVANCED_GROUP_KEY = 'advanced'
export const PLUGIN_APPS_GROUP_KEY = 'pluginApps'

const ITEMS = {
  overview: { key: 'overview', labelKey: 'shell.nav.overview', to: '/', icon: 'overview', routeName: 'dashboard', match: ['dashboard'] },
  services: {
    key: 'services',
    labelKey: 'shell.nav.services',
    to: '/services',
    icon: 'services',
    routeName: 'services',
    match: ['services', 'service-create', 'service-detail']
  },
  nodes: { key: 'nodes', labelKey: 'shell.nav.nodes', to: '/agents', icon: 'nodes', routeName: 'agents', match: ['agents', 'agent-detail'] },
  certificates: { key: 'certificates', labelKey: 'shell.nav.certificates', to: '/certs', icon: 'certificates', routeName: 'certs', match: ['certs'] },
  logs: { key: 'logs', labelKey: 'shell.nav.logs', to: '/logs', icon: 'logs', routeName: 'logs', match: ['logs'] },
  notifications: {
    key: 'notifications',
    labelKey: 'shell.nav.notifications',
    to: '/notifications',
    icon: 'notifications',
    routeName: 'notifications',
    match: ['notifications']
  },
  plugins: {
    key: 'plugins',
    labelKey: 'shell.nav.plugins',
    titleKey: 'nav.installedPluginsTitle',
    to: '/plugins',
    icon: 'plugins',
    routeName: 'plugins',
    match: ['plugins', 'plugin-detail']
  },
  relayListeners: {
    key: 'relayListeners',
    labelKey: 'shell.nav.relayListeners',
    to: '/relay-listeners',
    icon: 'relay',
    routeName: 'relay-listeners',
    match: ['relay-listeners']
  },
  egressProfiles: {
    key: 'egressProfiles',
    labelKey: 'shell.nav.egressProfiles',
    to: '/egress-profiles',
    icon: 'egress',
    routeName: 'egress-profiles',
    match: ['egress-profiles']
  },
  pki: { key: 'pki', labelKey: 'shell.nav.pki', to: '/pki', icon: 'pki', routeName: 'pki', match: ['pki'] },
  marketplace: {
    key: 'marketplace',
    labelKey: 'shell.nav.marketplace',
    titleKey: 'nav.marketplaceTitle',
    to: '/plugins/marketplace',
    icon: 'marketplace',
    routeName: 'plugin-marketplace',
    match: ['plugin-marketplace', 'plugin-marketplace-detail', 'plugin-repositories']
  },
  settings: { key: 'settings', labelKey: 'shell.nav.settings', to: '/settings', icon: 'settings', routeName: 'settings', match: ['settings'] }
}

export const NAV_SECTIONS = Object.freeze([
  { key: 'primary', items: [ITEMS.overview, ITEMS.services, ITEMS.nodes, ITEMS.certificates] },
  { key: 'secondary', items: [ITEMS.logs, ITEMS.notifications, ITEMS.plugins] },
  {
    key: PLUGIN_APPS_GROUP_KEY,
    labelKey: 'shell.nav.pluginApps',
    collapsible: true,
    icon: 'pluginApps',
    pluginRoutes: true,
    items: []
  },
  {
    key: ADVANCED_GROUP_KEY,
    labelKey: 'shell.nav.advanced',
    collapsible: true,
    icon: 'advanced',
    items: [ITEMS.relayListeners, ITEMS.egressProfiles, ITEMS.pki, ITEMS.marketplace]
  }
])

export const NAV_FOOTER = Object.freeze([ITEMS.settings])

// Collapsible groups, in sidebar order.
export const COLLAPSIBLE_GROUP_KEYS = Object.freeze(
  NAV_SECTIONS.filter((section) => section.collapsible).map((section) => section.key)
)

// The bottom bar keeps these destinations; everything else lives in "More".
export const BOTTOM_NAV_KEYS = Object.freeze(['overview', 'services', 'nodes'])

function resolveItem(item, t) {
  const label = t(item.labelKey)
  const title = item.titleKey ? t(item.titleKey) : ''
  return { ...item, label, title: title && title !== label ? title : '' }
}

function pluginRouteItem(pluginRoute) {
  return {
    key: `plugin-ui:${pluginRoute.id || pluginRoute.href}`,
    label: pluginRoute.label,
    title: '',
    href: pluginRoute.href,
    icon: 'pluginPage',
    match: []
  }
}

/**
 * Resolve the navigation sections with translated labels. Declared plugin UI
 * pages (external hrefs) fill the "Plugin apps" group; a group without items
 * (no plugin pages declared) is left out.
 */
export function buildNavSections(t, pluginRoutes = []) {
  return NAV_SECTIONS.map((section) => {
    const items = section.items.map((item) => resolveItem(item, t))
    if (section.pluginRoutes) {
      const seen = new Set()
      for (const pluginRoute of Array.isArray(pluginRoutes) ? pluginRoutes : []) {
        if (!pluginRoute?.href || seen.has(pluginRoute.href)) continue
        seen.add(pluginRoute.href)
        items.push(pluginRouteItem(pluginRoute))
      }
    }
    return {
      key: section.key,
      label: section.labelKey ? t(section.labelKey) : '',
      collapsible: Boolean(section.collapsible),
      icon: section.icon || '',
      items
    }
  }).filter((section) => section.items.length > 0)
}

export function buildNavFooter(t) {
  return NAV_FOOTER.map((item) => resolveItem(item, t))
}

function routeNameOf(route) {
  return String(route?.name || '')
}

/** Whether a nav item is the current page (or one of its sub-pages). */
export function isNavItemActive(item, route) {
  if (!item || item.href) return false
  const name = routeNameOf(route)
  if (name && Array.isArray(item.match) && item.match.length) return item.match.includes(name)
  const path = String(route?.path || '')
  if (!item.to || !path) return false
  if (item.to === '/') return path === '/'
  return path === item.to || path.startsWith(`${item.to}/`)
}

export function isNavSectionActive(section, route) {
  return Boolean(section?.items?.some((item) => isNavItemActive(item, route)))
}

/**
 * Breadcrumb section for a route, derived from the nav config:
 * - a sub-page (detail, create, repositories) links back to its item;
 * - a page in the Advanced group shows the group name;
 * - top-level pages of the primary/secondary areas and Settings show none.
 * Returns { label, to } or null.
 */
export function navBreadcrumbSection(routeName, t) {
  const name = String(routeName || '')
  if (!name) return null
  for (const section of NAV_SECTIONS) {
    for (const item of section.items) {
      if (!item.match.includes(name)) continue
      if (item.routeName !== name) return { label: t(item.labelKey), to: item.to }
      return section.labelKey ? { label: t(section.labelKey), to: null } : null
    }
  }
  for (const item of NAV_FOOTER) {
    if (item.match.includes(name) && item.routeName !== name) return { label: t(item.labelKey), to: item.to }
  }
  return null
}

/** Every in-app destination of the navigation (for coverage checks). */
export function allNavDestinations() {
  return [...NAV_SECTIONS.flatMap((section) => section.items), ...NAV_FOOTER].map((item) => item.to)
}

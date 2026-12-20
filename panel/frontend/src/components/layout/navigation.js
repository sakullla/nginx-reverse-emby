// Single navigation config for the application shell. Sidebar, BottomNav (and
// its "More" drawer) and the TopBar breadcrumb all read this file, so a route
// gets its entry, active state and breadcrumb hierarchy in one place.
//
// Domain-based flat hierarchy (Linear / Cloudflare style, no 3-level nesting):
//   primary    – core entrypoints always on top: Overview, Services
//   network    – Network & Nodes: Nodes, Relay Listeners, Egress Profiles
//   security   – Certificates & Security: Public Certs, Internal PKI
//   observe    – Observability: Logs, Notifications
//   plugins    – Plugin management: Installed, Marketplace
//   pluginApps – Dedicated section for declared external plugin UI pages
//                (shown only when at least one plugin exposes a UI page)
//   footer     – Settings (the sidebar adds the collapse button next to it)
//
// `icon` values are names resolved by NavIcon.vue (Phosphor icons).

export const PRIMARY_GROUP_KEY = 'primary'
export const NETWORK_GROUP_KEY = 'network'
export const SECURITY_GROUP_KEY = 'security'
export const OBSERVE_GROUP_KEY = 'observe'
export const PLUGINS_GROUP_KEY = 'plugins'
export const PLUGIN_APPS_GROUP_KEY = 'pluginApps'

const ITEMS = {
  overview: {
    key: 'overview',
    labelKey: 'shell.nav.overview',
    to: '/',
    icon: 'overview',
    routeName: 'dashboard',
    match: ['dashboard']
  },
  services: {
    key: 'services',
    labelKey: 'shell.nav.services',
    to: '/services',
    icon: 'services',
    routeName: 'services',
    match: ['services', 'service-create', 'service-detail']
  },
  nodes: {
    key: 'nodes',
    labelKey: 'shell.nav.nodes',
    to: '/agents',
    icon: 'nodes',
    routeName: 'agents',
    match: ['agents', 'agent-detail']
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
  certificates: {
    key: 'certificates',
    labelKey: 'shell.nav.publicCertificates',
    to: '/certs',
    icon: 'certificates',
    routeName: 'certs',
    match: ['certs']
  },
  pki: {
    key: 'pki',
    labelKey: 'shell.nav.pki',
    to: '/pki',
    icon: 'pki',
    routeName: 'pki',
    match: ['pki']
  },
  logs: {
    key: 'logs',
    labelKey: 'shell.nav.logs',
    to: '/logs',
    icon: 'logs',
    routeName: 'logs',
    match: ['logs']
  },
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
    labelKey: 'shell.nav.pluginsInstalled',
    titleKey: 'nav.installedPluginsTitle',
    to: '/plugins',
    icon: 'plugins',
    routeName: 'plugins',
    match: ['plugins', 'plugin-detail']
  },
  marketplace: {
    key: 'marketplace',
    labelKey: 'shell.nav.marketplace',
    titleKey: 'nav.marketplaceTitle',
    to: '/plugins/marketplace',
    icon: 'marketplace',
    routeName: 'plugin-marketplace',
    match: ['plugin-marketplace', 'plugin-marketplace-detail', 'plugin-repositories']
  },
  settings: {
    key: 'settings',
    labelKey: 'shell.nav.settings',
    to: '/settings',
    icon: 'settings',
    routeName: 'settings',
    match: ['settings']
  }
}

export const NAV_SECTIONS = Object.freeze([
  {
    key: PRIMARY_GROUP_KEY,
    items: [ITEMS.overview, ITEMS.services]
  },
  {
    key: NETWORK_GROUP_KEY,
    labelKey: 'shell.nav.network',
    collapsible: true,
    icon: 'nodes',
    items: [ITEMS.nodes, ITEMS.relayListeners, ITEMS.egressProfiles]
  },
  {
    key: SECURITY_GROUP_KEY,
    labelKey: 'shell.nav.security',
    collapsible: true,
    icon: 'certificates',
    items: [ITEMS.certificates, ITEMS.pki]
  },
  {
    key: OBSERVE_GROUP_KEY,
    labelKey: 'shell.nav.observe',
    collapsible: true,
    icon: 'logs',
    items: [ITEMS.logs, ITEMS.notifications]
  },
  {
    key: PLUGINS_GROUP_KEY,
    labelKey: 'shell.nav.plugins',
    collapsible: true,
    icon: 'plugins',
    items: [ITEMS.plugins, ITEMS.marketplace]
  }
])

export const NAV_FOOTER = Object.freeze([ITEMS.settings])

// Collapsible domain groups, in sidebar order (including the dynamic pluginApps section).
export const COLLAPSIBLE_GROUP_KEYS = Object.freeze([
  ...NAV_SECTIONS.filter((section) => section.collapsible).map((section) => section.key),
  PLUGIN_APPS_GROUP_KEY
])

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
    id: String(pluginRoute.id || '').trim(),
    label: String(pluginRoute.label || pluginRoute.id || '').trim(),
    title: String(pluginRoute.label || pluginRoute.id || '').trim(),
    href: pluginRoute.href,
    icon: 'pluginApps',
    external: true,
    match: []
  }
}

/**
 * Deduplicate and normalize declared external plugin UI routes.
 */
export function normalizePluginAppItems(pluginRoutes = []) {
  const apps = []
  const seen = new Set()
  for (const pluginRoute of Array.isArray(pluginRoutes) ? pluginRoutes : []) {
    if (!pluginRoute?.href || seen.has(pluginRoute.href)) continue
    seen.add(pluginRoute.href)
    apps.push(pluginRouteItem(pluginRoute))
  }
  return apps
}

/**
 * Resolve the navigation sections with translated labels. Declared plugin UI
 * pages (external hrefs) appear as their own top-level `pluginApps` section
 * when at least one plugin exposes a UI page.
 */
export function buildNavSections(t, pluginRoutes = []) {
  const sections = NAV_SECTIONS.map((section) => ({
    key: section.key,
    label: section.labelKey ? t(section.labelKey) : '',
    collapsible: Boolean(section.collapsible),
    icon: section.icon || '',
    externalList: false,
    items: section.items.map((item) => resolveItem(item, t))
  })).filter((section) => section.items.length > 0)

  const normalizedApps = normalizePluginAppItems(pluginRoutes)
  if (normalizedApps.length > 0) {
    sections.push({
      key: PLUGIN_APPS_GROUP_KEY,
      label: t('shell.nav.pluginApps'),
      collapsible: true,
      icon: 'pluginApps',
      externalList: true,
      items: normalizedApps
    })
  }

  return sections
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
 * Ordered ancestor breadcrumbs for a route, derived from the nav config:
 * - top-level pages in unlabelled areas (Primary, Settings) -> []
 * - sub-pages in unlabelled areas -> [{ label: item, to: item.to }]
 * - top-level pages inside a labelled domain section -> [{ label: section, to: null }]
 * - sub-pages inside a labelled domain section -> [{ label: section, to: null }, { label: item, to: item.to }]
 */
export function navBreadcrumbs(routeName, t) {
  const name = String(routeName || '')
  if (!name) return []
  for (const section of NAV_SECTIONS) {
    for (const item of section.items) {
      if (!item.match.includes(name)) continue
      const trail = []
      if (section.labelKey) trail.push({ label: t(section.labelKey), to: null })
      if (item.routeName !== name) trail.push({ label: t(item.labelKey), to: item.to })
      return trail
    }
  }
  for (const item of NAV_FOOTER) {
    if (item.match.includes(name) && item.routeName !== name) {
      return [{ label: t(item.labelKey), to: item.to }]
    }
  }
  return []
}

/**
 * Direct parent breadcrumb section for a route (last ancestor crumb), or null.
 */
export function navBreadcrumbSection(routeName, t) {
  const trail = navBreadcrumbs(routeName, t)
  return trail.length ? trail[trail.length - 1] : null
}

/** Every in-app destination of the navigation (for coverage checks). */
export function allNavDestinations() {
  return [...NAV_SECTIONS.flatMap((section) => section.items), ...NAV_FOOTER].map((item) => item.to)
}

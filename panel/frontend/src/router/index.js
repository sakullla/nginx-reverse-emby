import { watch } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import { verifyToken } from '../api'
import { clearCredentials, clearSessionToken, getStoredAuthToken, onCredentialIdentityChange } from '../api/authState'
import { onSetupRequired } from '../api/client'
import { fetchSetupStatus } from '../api/setup'
import { buildDocumentTitle } from '../constants/brand'
import { locale, t } from '../i18n'

const AppShell = () => import('../components/layout/AppShell.vue')
const DashboardPage = () => import('../pages/DashboardPage.vue')

// Final route table of the service-center shell. Pages for /services* are
// owned by the service-center tasks; the bookmarks /rules and /l4 land on the
// matching service kind.
const routes = [
  {
    path: '/setup',
    name: 'setup',
    component: () => import('../pages/SetupWizardPage.vue'),
    meta: { title: '首次初始化', titleKey: 'routes.setup' }
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('../pages/LoginPage.vue'),
    meta: { title: '登录', titleKey: 'routes.login' }
  },
  {
    path: '/',
    component: AppShell,
    children: [
      {
        path: '',
        name: 'dashboard',
        component: DashboardPage,
        meta: { title: '概览', titleKey: 'routes.dashboard' }
      },
      {
        path: 'services',
        name: 'services',
        component: () => import('../pages/services/ServicesListPage.vue'),
        meta: { title: '服务', titleKey: 'routes.services' }
      },
      {
        path: 'services/new',
        name: 'service-create',
        component: () => import('../pages/services/ServiceCreatePage.vue'),
        meta: { title: '发布服务', titleKey: 'routes.serviceCreate' }
      },
      {
        path: 'services/:id(\\d+)',
        name: 'service-detail',
        component: () => import('../pages/services/ServiceDetailPage.vue'),
        meta: { title: '服务详情', titleKey: 'routes.serviceDetail' }
      },
      {
        path: 'rules',
        redirect: (to) => ({ path: '/services', query: { ...to.query, kind: 'web' } })
      },
      {
        path: 'l4',
        redirect: (to) => ({ path: '/services', query: { ...to.query, kind: 'port' } })
      },
      {
        path: 'agents',
        name: 'agents',
        component: () => import('../pages/AgentsPage.vue'),
        meta: { title: '节点管理', titleKey: 'routes.agents' }
      },
      {
        path: 'agents/:id',
        name: 'agent-detail',
        component: () => import('../pages/AgentDetailPage.vue'),
        meta: { title: '节点详情', titleKey: 'routes.agentDetail' }
      },
      {
        path: 'certs',
        name: 'certs',
        component: () => import('../pages/CertsPage.vue'),
        meta: { title: '证书中心 · 公网证书', titleKey: 'routes.certs' }
      },
      {
        path: 'logs',
        name: 'logs',
        component: () => import('../pages/LogsPage.vue'),
        meta: { title: '日志中心', titleKey: 'routes.logs' }
      },
      {
        path: 'notifications',
        name: 'notifications',
        component: () => import('../pages/NotificationsPage.vue'),
        meta: { title: '通知中心', titleKey: 'routes.notifications' }
      },
      {
        path: 'alerts',
        redirect: (to) => ({ path: '/notifications', query: { ...to.query } })
      },
      {
        path: 'plugins',
        name: 'plugins',
        component: () => import('../pages/plugins/PluginsPage.vue'),
        meta: { title: '已安装插件', titleKey: 'routes.plugins' }
      },
      {
        path: 'plugins/marketplace',
        name: 'plugin-marketplace',
        component: () => import('../pages/plugins/PluginMarketplacePage.vue'),
        meta: { title: '插件市场', titleKey: 'routes.pluginMarketplace' }
      },
      {
        path: 'plugins/marketplace/:pluginId',
        name: 'plugin-marketplace-detail',
        component: () => import('../pages/plugins/PluginMarketplaceDetailPage.vue'),
        meta: { title: '插件市场详情', titleKey: 'routes.pluginMarketplaceDetail' }
      },
      {
        path: 'plugins/repositories',
        name: 'plugin-repositories',
        component: () => import('../pages/plugins/PluginRepositoriesPage.vue'),
        meta: { title: '插件仓库', titleKey: 'routes.pluginRepositories' }
      },
      {
        path: 'plugins/:id',
        name: 'plugin-detail',
        component: () => import('../pages/plugins/PluginDetailPage.vue'),
        meta: { title: '插件详情', titleKey: 'routes.pluginDetail' }
      },
      {
        path: 'relay-listeners',
        name: 'relay-listeners',
        component: () => import('../pages/RelayListenersPage.vue'),
        meta: { title: 'Relay 监听器', titleKey: 'routes.relayListeners' }
      },
      {
        path: 'egress-profiles',
        name: 'egress-profiles',
        component: () => import('../components/settings/SettingsNetworkEgress.vue'),
        meta: { title: '出口 Profile', titleKey: 'routes.egressProfiles' }
      },
      {
        path: 'pki',
        name: 'pki',
        component: () => import('../pages/PkiPage.vue'),
        meta: { title: '内部 PKI', titleKey: 'routes.pki' }
      },
      {
        path: 'settings',
        name: 'settings',
        component: () => import('../pages/SettingsPage.vue'),
        meta: { title: '设置', titleKey: 'routes.settings' },
        beforeEnter: (to) => {
          const rawTab = Array.isArray(to.query?.tab) ? to.query.tab[0] : to.query?.tab
          if (rawTab === 'alerts') {
            const { tab: _tab, ...rest } = to.query
            return { path: '/notifications', query: { ...rest, view: rest.view || 'channels' }, replace: true }
          }
          if (rawTab === 'egress') {
            const { tab: _tab, ...rest } = to.query
            return { path: '/egress-profiles', query: rest, replace: true }
          }
          return true
        }
      },
      ...(import.meta.env.DEV
        ? [{
            path: 'design-system',
            name: 'design-system',
            component: () => import('../pages/DesignSystemPreview.vue'),
            meta: { title: '设计系统样张', titleKey: 'routes.designSystem' }
          }]
        : []),
      {
        path: 'resource-groups',
        redirect: { name: 'plugins' }
      },
      {
        path: 'access',
        redirect: { name: 'dashboard' }
      },
      {
        path: 'access/users',
        redirect: { name: 'dashboard' }
      },
      {
        path: 'access/resource-groups',
        redirect: { name: 'dashboard' }
      }
    ]
  }
]

// `.content` (inside AppShell) is the real scroll container — the window never
// scrolls — so we keep per-route scroll positions ourselves and restore them
// on history back/forward.
const CONTENT_SELECTOR = '.app-shell .content'
const contentScrollPositions = new Map()

function storeContentScroll(route) {
  const el = document.querySelector(CONTENT_SELECTOR)
  if (!el) return
  contentScrollPositions.delete(route.fullPath)
  contentScrollPositions.set(route.fullPath, el.scrollTop)
  if (contentScrollPositions.size > 100) contentScrollPositions.delete(contentScrollPositions.keys().next().value)
}

// Vue Router's { el, top } scrolls the window, not the nested panel.
// A returning list may need one more render before it can scroll that far.
let stopRestoring
function restoreContentScroll(el, top) {
  el.scrollTop = top
  if (el.scrollTop >= top || !el.firstElementChild || typeof ResizeObserver === 'undefined') return
  const observer = new ResizeObserver(() => {
    el.scrollTop = top
    if (el.scrollTop >= top) stop()
  })
  const timer = setTimeout(stop, 3000)
  function stop() {
    observer.disconnect()
    clearTimeout(timer)
    for (const event of ['wheel', 'touchstart', 'keydown', 'pointerdown']) el.removeEventListener(event, stop)
    if (stopRestoring === stop) stopRestoring = null
  }
  stopRestoring = stop
  for (const event of ['wheel', 'touchstart', 'keydown', 'pointerdown']) el.addEventListener(event, stop, { passive: true })
  observer.observe(el.firstElementChild)
}

const router = createRouter({
  history: createWebHistory(window.__NRE_PANEL_BASE__ || import.meta.env.BASE_URL || '/'),
  routes,
  scrollBehavior(to, from, savedPosition) {
    // The login/setup pages render outside AppShell — no .content container to scroll.
    if (to.name === 'login' || to.name === 'setup') return false
    const content = document.querySelector(CONTENT_SELECTOR)
    if (!content) return false
    if (savedPosition) {
      restoreContentScroll(content, contentScrollPositions.get(to.fullPath) ?? 0)
    } else if (to.hash) {
      document.getElementById(to.hash.slice(1))?.scrollIntoView({ behavior: 'smooth' })
    } else if (to.path !== from.path) {
      content.scrollTop = 0
    }
    return false
  }
})

let setupCompletedCached = false

export function markSetupCompleted() {
  setupCompletedCached = true
}

export function resetSetupStatusCache() {
  setupCompletedCached = false
}

async function isSetupRequired() {
  if (setupCompletedCached) return false
  try {
    const status = await fetchSetupStatus()
    if (status?.setup_required) {
      return true
    }
    if (status?.ok) {
      setupCompletedCached = true
    }
    return false
  } catch {
    return false
  }
}

onSetupRequired(() => {
  setupCompletedCached = false
  if (router.currentRoute.value?.name !== 'setup') {
    router.replace({ name: 'setup' }).catch(() => {})
  }
})

// /auth/verify runs once per page load: the verified panel token is cached
// and later navigations resolve without waiting for the network. A token
// that later expires is caught by the API client's 401 interceptor, which
// clears the credentials (App.vue then redirects to login). Any credential
// change drops the cache so the next navigation verifies again.
let verifiedToken = null
let pendingVerification = null

export function resetAuthVerificationCache() {
  verifiedToken = null
  pendingVerification = null
}

onCredentialIdentityChange(() => {
  if (getStoredAuthToken() !== verifiedToken) resetAuthVerificationCache()
})

function verifyPanelTokenOnce(token) {
  if (pendingVerification?.token === token) return pendingVerification.promise
  const promise = verifyToken(token).finally(() => {
    if (pendingVerification?.promise === promise) pendingVerification = null
  })
  pendingVerification = { token, promise }
  return promise
}

// Preserve the attempted destination so a successful login returns the user
// to the page they actually wanted instead of always landing on the dashboard.
function loginRedirect(to) {
  return to.fullPath ? { name: 'login', query: { return: to.fullPath } } : { name: 'login' }
}

function prefetchRouteComponents(to) {
  const loaders = [AppShell()]
  for (const record of Array.isArray(to?.matched) ? to.matched : []) {
    const loader = record?.components?.default
    if (typeof loader === 'function') {
      loaders.push(loader())
    }
  }
  if (to?.name === 'dashboard') {
    loaders.push(DashboardPage())
  }
  Promise.all(loaders).catch(() => {})
}

export async function authGuard(to, from) {
  const isInitialLoad = !from?.matched?.length

  // Setup and login routes only depend on setup status (no token check).
  if (to.name === 'setup' || to.name === 'login') {
    const setupRequired = await isSetupRequired()
    if (setupRequired) {
      return to.name === 'setup' ? true : { name: 'setup' }
    }
    if (to.name === 'setup') {
      return getStoredAuthToken() ? { name: 'dashboard' } : { name: 'login' }
    }
    return true
  }

  const token = getStoredAuthToken()
  if (!token) {
    const setupRequired = await isSetupRequired()
    if (setupRequired) return { name: 'setup' }
    return loginRedirect(to)
  }

  // Overlap shell & target route chunk downloads with auth verification on cold loads.
  if (isInitialLoad) {
    prefetchRouteComponents(to)
  }

  // Drop leftover panel_session so the API client cannot attach Authorization
  // Bearer and let the backend authenticate the session before X-Panel-Token.
  clearSessionToken()

  // Run setup status check and token verification in parallel instead of serially,
  // saving a full network round-trip on every cold page load.
  const setupPromise = isSetupRequired()
  const verifyPromise = verifiedToken === token
    ? Promise.resolve(true)
    : verifyPanelTokenOnce(token)

  // Avoid unhandled rejections if setup redirects before verify settles.
  verifyPromise.catch(() => {})

  const setupRequired = await setupPromise
  if (setupRequired) {
    return { name: 'setup' }
  }

  if (verifiedToken === token) {
    return true
  }

  try {
    const valid = await verifyPromise
    if (!valid) {
      clearCredentials()
      return loginRedirect(to)
    }
    if (getStoredAuthToken() === token) verifiedToken = token
    return true
  } catch (err) {
    // Only 401 from /auth/verify means the token is invalid/expired — clear it.
    // Transport errors (network) and 5xx should not destroy a valid panel token.
    if (err?.response?.status === 401) {
      clearCredentials()
      return loginRedirect(to)
    }
    // For any other error (5xx, network), allow navigation to proceed so the
    // page can surface the outage to the user rather than blocking the app entirely.
    return true
  }
}

router.beforeEach((to, from) => {
  stopRestoring?.()
  storeContentScroll(from)
})

router.beforeEach(authGuard)

function syncDocumentTitle(to) {
  const titleKey = to?.meta?.titleKey
  const title = titleKey ? t(titleKey) : to?.meta?.title
  document.title = buildDocumentTitle(title)
}

router.afterEach((to) => {
  syncDocumentTitle(to)
})

watch(locale, () => {
  syncDocumentTitle(router.currentRoute.value)
})

export default router

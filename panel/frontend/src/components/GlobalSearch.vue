<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="global-search-overlay"
      :style="overlayStyle"
      role="dialog"
      aria-modal="true"
      :aria-label="t('globalSearch.dialogAria')"
      @click.self="close"
    >
      <div ref="panelRef" class="global-search-panel" @keydown="handlePanelKeydown">
        <div class="global-search-input-wrap">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
          <input
            ref="inputRef"
            v-model="query"
            name="global-search"
            type="text"
            class="global-search-input"
            :placeholder="t('globalSearch.placeholder')"
            role="combobox"
            :aria-expanded="hasListbox ? 'true' : 'false'"
            :aria-controls="hasListbox ? 'global-search-results' : undefined"
            aria-autocomplete="list"
            :aria-activedescendant="hasListbox && activeIndex >= 0 ? `gs-item-${activeIndex}` : undefined"
          >
          <button
            v-if="query"
            type="button"
            class="clear-btn"
            :aria-label="t('globalSearch.clearAria')"
            @click="clearQuery"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        </div>

        <div class="global-search-body">
          <div v-if="hasFetchFailures" class="global-search-partial" role="status">
            <span class="global-search-partial__text">{{ t('globalSearch.partialWarning') }}</span>
            <button type="button" class="global-search-partial__retry" @click="refreshSearch">
              {{ t('globalSearch.retry') }}
            </button>
          </div>
          <div v-if="isLoading" class="global-search-state" role="status">
            <div class="spinner" aria-hidden="true"></div>
            <span>{{ t('globalSearch.searching') }}</span>
          </div>
          <div
            v-else-if="!hasQuery"
            id="global-search-results"
            class="global-search-results"
            role="listbox"
            :aria-label="t('globalSearch.quickNavAria')"
          >
            <div class="result-group">
              <div class="result-group__title">{{ t('globalSearch.quickNavTitle') }}</div>
              <div
                v-for="(nav, idx) in quickNavItems"
                :key="nav.id"
                :id="`gs-item-${idx}`"
                class="result-item result-item--quick-nav"
                :class="{ 'result-item--active': idx === activeIndex }"
                role="option"
                :aria-selected="idx === activeIndex"
                @click="navigateToQuickNav(nav)"
                @mousemove="activeIndex = idx"
              >
                <div class="result-item__type-badge result-item__type-badge--nav">{{ t('globalSearch.navBadge') }}</div>
                <div class="result-item__info">
                  <div class="result-item__url">{{ nav.label }}</div>
                  <div class="result-item__backend">{{ nav.description }}</div>
                </div>
              </div>
            </div>
            <div v-if="pluginAppItems.length" class="result-group" data-testid="global-search-plugin-apps">
              <div class="result-group__title">{{ t('shell.nav.pluginApps') }}</div>
              <div
                v-for="(app, appIdx) in pluginAppItems"
                :key="app.key"
                :id="`gs-item-${quickNavItems.length + appIdx}`"
                class="result-item result-item--plugin-app"
                :class="{ 'result-item--active': quickNavItems.length + appIdx === activeIndex }"
                role="option"
                :aria-selected="quickNavItems.length + appIdx === activeIndex"
                @click="navigateToPluginApp(app)"
                @mousemove="activeIndex = quickNavItems.length + appIdx"
              >
                <div class="result-item__type-badge result-item__type-badge--plugin">{{ t('globalSearch.types.plugin') }}</div>
                <div class="result-item__info">
                  <div class="result-item__url">{{ app.label }}</div>
                  <div class="result-item__backend">{{ app.href }}</div>
                </div>
                <span class="result-item__ext i-ph-arrow-up-right" aria-hidden="true"></span>
              </div>
            </div>
          </div>
          <div v-else-if="!indexedResults.length" class="global-search-state">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
            <p>{{ t('globalSearch.empty') }}</p>
          </div>
          <div v-else id="global-search-results" class="global-search-results" role="listbox" :aria-label="t('globalSearch.resultsAria')">
            <div v-for="group in indexedResults" :key="group.key" class="result-group">
              <div v-if="group.type === 'quick-nav'" class="result-group__title">{{ group.agentName }}</div>
              <button
                v-else
                type="button"
                class="result-group__header"
                @click="navigateToResult(group)"
              >
                <span
                  v-if="group.online !== null"
                  class="result-group__dot"
                  :class="group.online ? 'result-group__dot--online' : 'result-group__dot--offline'"
                  aria-hidden="true"
                ></span>
                <span class="result-group__name">{{ group.agentName }}</span>
                <span class="result-group__count">{{ t('globalSearch.countSuffix', { count: group.items.length }) }}</span>
              </button>
              <div
                v-for="entry in group.items"
                :key="`${entry.item._type}-${entry.item.id}`"
                :id="`gs-item-${entry.flatIndex}`"
                class="result-item"
                :class="{ 'result-item--active': entry.flatIndex === activeIndex }"
                role="option"
                :aria-selected="entry.flatIndex === activeIndex"
                @click="navigateToItem(group.agentId, entry.item)"
                @mousemove="activeIndex = entry.flatIndex"
              >
                <div class="result-item__type-badge" :class="badgeClass(entry.item)">
                  {{ typeLabel(entry.item) }}
                </div>
                <div class="result-item__info">
                  <div class="result-item__url">{{ itemPrimaryText(entry.item) }}</div>
                  <div class="result-item__backend">{{ itemSecondaryText(entry.item) }}</div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="global-search-footer">
          <span class="gs-hint"><kbd>↑</kbd><kbd>↓</kbd> {{ t('globalSearch.hintSelect') }}</span>
          <span class="gs-hint"><kbd>Enter</kbd> {{ t('globalSearch.hintOpen') }}</span>
          <span class="gs-hint"><kbd>Esc</kbd> {{ t('globalSearch.hintClose') }}</span>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, inject, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { parseIdQuery } from '../hooks/useIdSearch'
import { useModalStack, hasOpenModal } from '../composables/useModalStack'
import { getAgentEndpointLabel } from '../utils/agentHelpers.js'
import { serviceEntryLabel } from '../api/serviceModel'
import * as api from '../api'
import { fetchPlugins } from '../api/plugins'
import { useI18n } from '../i18n'
import { normalizePluginAppItems } from './layout/navigation'

const CACHE_TTL_MS = 30_000
// Each resource type asks its own global endpoint with q for this many rows.
const SEARCH_LIMIT = 5
const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

function makeResult(type, key, agentId, agentName, online, items) {
  return { type, key, agentId, agentName, online, items }
}

const props = defineProps({
  open: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open', 'select'])

const router = useRouter()
const { t } = useI18n()
const { depth, register, unregister, isTopModal } = useModalStack('global-search')
const queryClient = inject('VUE_QUERY_CLIENT', null)
const pluginAppItems = ref([])

const quickNavItems = computed(() => [
  { id: 'overview', label: t('globalSearch.quickNav.overview'), description: t('globalSearch.quickNav.overviewDesc'), to: '/' },
  { id: 'services', label: t('globalSearch.quickNav.services'), description: t('globalSearch.quickNav.servicesDesc'), to: '/services' },
  { id: 'service-create', label: t('globalSearch.quickNav.serviceCreate'), description: t('globalSearch.quickNav.serviceCreateDesc'), to: '/services/new' },
  { id: 'agents', label: t('globalSearch.quickNav.agents'), description: t('globalSearch.quickNav.agentsDesc'), to: '/agents' },
  { id: 'certs', label: t('globalSearch.quickNav.certs'), description: t('globalSearch.quickNav.certsDesc'), to: '/certs' },
  { id: 'logs', label: t('globalSearch.quickNav.logs'), description: t('globalSearch.quickNav.logsDesc'), to: '/logs' },
  { id: 'notifications', label: t('globalSearch.quickNav.notifications'), description: t('globalSearch.quickNav.notificationsDesc'), to: '/notifications' },
  { id: 'plugins', label: t('globalSearch.quickNav.plugins'), description: t('globalSearch.quickNav.pluginsDesc'), to: '/plugins' },
  { id: 'marketplace', label: t('globalSearch.quickNav.marketplace'), description: t('globalSearch.quickNav.marketplaceDesc'), to: '/plugins/marketplace' },
  { id: 'plugin-repositories', label: t('globalSearch.quickNav.pluginRepositories'), description: t('globalSearch.quickNav.pluginRepositoriesDesc'), to: '/plugins/repositories' },
  { id: 'relay-listeners', label: t('globalSearch.quickNav.relayListeners'), description: t('globalSearch.quickNav.relayListenersDesc'), to: '/relay-listeners' },
  { id: 'egress-profiles', label: t('globalSearch.quickNav.egressProfiles'), description: t('globalSearch.quickNav.egressProfilesDesc'), to: '/egress-profiles' },
  { id: 'pki', label: t('globalSearch.quickNav.pki'), description: t('globalSearch.quickNav.pkiDesc'), to: '/pki' },
  { id: 'settings', label: t('globalSearch.quickNav.settings'), description: t('globalSearch.quickNav.settingsDesc'), to: '/settings' }
])

// Keep command matches local and place them after existing resources so a
// search for an app can still open the installed service with Enter.
const taskShortcuts = [
  ['web', '/services/new?kind=web', 'website https 域名'],
  ['media', '/services/new?kind=web&template=webEmby', 'emby jellyfin 影音库'],
  ['port', '/services/new?kind=port', 'tcp udp port forwarding 端口转发'],
  ['game', '/services/new?kind=port&template=portGameTcp', 'game minecraft 游戏'],
  ['proxy', '/services/new?kind=port&template=portProxy', 'socks proxy 代理'],
  ['attention', '/services?status=attention', 'troubleshoot unavailable error 打不开 异常 排查']
]

function navigationMatches(q) {
  const tasks = taskShortcuts.map(([id, to, keywords]) => ({
    id, to, keywords,
    label: t(`globalSearch.quickNav.${id}`),
    description: t(`globalSearch.quickNav.${id}Desc`)
  }))
  return [...tasks, ...quickNavItems.value]
    .filter((nav) => nav.label.toLowerCase().includes(q) || nav.keywords?.includes(q))
    .slice(0, SEARCH_LIMIT)
    .map((nav) => ({ ...nav, _type: 'quick-nav' }))
}

const query = ref('')
const inputRef = ref(null)
const panelRef = ref(null)
const results = ref([])
const isLoading = ref(false)
const searchDebounceTimer = ref(null)
const searchId = ref(0)
const activeIndex = ref(0)
const hasFetchFailures = ref(false)

let searchCache = null
let previousActiveElement = null
let focusTimer = null

const hasQuery = computed(() => Boolean(query.value?.trim()))

const overlayStyle = computed(() => {
  if (depth.value <= 0) return undefined
  return { zIndex: `calc(var(--z-modal) + ${depth.value * 10 + 20})` }
})

const indexedResults = computed(() => {
  let cursor = 0
  return results.value.map((group) => ({
    ...group,
    items: group.items.map((item) => ({ item, flatIndex: cursor++ }))
  }))
})

const flatEntries = computed(() => {
  if (!hasQuery.value) {
    return [
      ...quickNavItems.value.map((nav) => ({ kind: 'quick-nav', item: nav })),
      ...pluginAppItems.value.map((app) => ({ kind: 'plugin-app', item: app }))
    ]
  }
  return results.value.flatMap((group) =>
    group.items.map((item) => ({ kind: 'result', agentId: group.agentId, item }))
  )
})

const hasListbox = computed(() => !isLoading.value && flatEntries.value.length > 0)

watch(flatEntries, (entries) => {
  if (!entries.length) {
    activeIndex.value = -1
  } else if (activeIndex.value < 0 || activeIndex.value >= entries.length) {
    activeIndex.value = 0
  }
}, { immediate: true })

watch(activeIndex, async (index) => {
  if (index < 0) return
  await nextTick()
  document.getElementById(`gs-item-${index}`)?.scrollIntoView?.({ block: 'nearest' })
})

function clearFocusTimer() {
  if (focusTimer !== null) {
    clearTimeout(focusTimer)
    focusTimer = null
  }
}

function invalidateCache() {
  searchCache = null
}

defineExpose({ invalidateCache })

function trapFocusInPanel(e) {
  if (!panelRef.value) return
  const focusables = panelRef.value.querySelectorAll(FOCUSABLE_SELECTOR)
  if (!focusables.length) {
    e.preventDefault()
    return
  }
  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const active = document.activeElement
  if (!panelRef.value.contains(active)) {
    e.preventDefault()
    first.focus()
  } else if (e.shiftKey && active === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && active === last) {
    e.preventDefault()
    first.focus()
  }
}

function handlePanelKeydown(e) {
  if (!isTopModal()) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    close()
    return
  }
  if (e.key === 'Tab') {
    trapFocusInPanel(e)
    return
  }
  const count = flatEntries.value.length
  if (!count) return
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % count
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    activeIndex.value = (activeIndex.value - 1 + count) % count
  } else if (e.key === 'Enter') {
    const isButtonTarget = e.target instanceof HTMLElement && Boolean(e.target.closest('button'))
    if (isButtonTarget) return
    const entry = flatEntries.value[activeIndex.value]
    if (entry) {
      e.preventDefault()
      if (entry.kind === 'quick-nav') {
        navigateToQuickNav(entry.item)
      } else if (entry.kind === 'plugin-app') {
        navigateToPluginApp(entry.item)
      } else {
        navigateToItem(entry.agentId, entry.item)
      }
    }
  }
}

function formatServiceBackend(service) {
  const list = (Array.isArray(service?.backends) ? service.backends : [])
    .map((backend) => {
      const url = String(backend?.url || '').trim()
      if (url) return url
      const host = String(backend?.host || '').trim()
      const port = Number(backend?.port)
      return host && Number.isInteger(port) && port > 0 ? `${host}:${port}` : host
    })
    .filter(Boolean)
  if (list.length === 0) return ''
  if (list.length === 1) return list[0]
  return `${list[0]} +${list.length - 1}`
}

function itemPrimaryText(item) {
  if (item._type === 'quick-nav') return item.label
  if (item._type === 'agent') return item.name || item.id
  if (item._type === 'service') return item.name || serviceEntryLabel(item) || `#${item.id}`
  if (item._type === 'plugin') return item.name || item.manifest?.name || item.plugin_id || item.id
  if (item._type === 'plugin-app') return item.label || item.id
  return item.domain || item.name || `#${item.id}`
}

function itemSecondaryText(item) {
  if (item._type === 'quick-nav') return item.description
  if (item._type === 'plugin-app') return item.href || ''
  if (item._type === 'agent') return item.host || getAgentEndpointLabel(item)
  if (item._type === 'service') {
    const entry = serviceEntryLabel(item)
    const backend = formatServiceBackend(item)
    const node = item.entry_agent_id ? `[${item.entry_agent_id}]` : ''
    const routeText = entry && backend ? `${entry} → ${backend}` : (entry || backend || `#${item.id}`)
    return node ? `${node} ${routeText}` : routeText
  }
  if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    const version = String(item.version || item.active_version || '').trim()
    const parts = [pluginId, version ? `v${version}` : ''].filter(Boolean)
    return parts.join(' · ') || item.description || ''
  }
  if (item._type === 'cert') return [getCertStatus(item), item.agent_name || item.agent_id].filter(Boolean).join(' · ')
  if (item._type === 'relay') {
    const endpoint = `${item.host || item.public_host || item.bind_hosts?.[0] || ''}:${item.port || item.public_port || item.listen_port || ''}`
    const node = item.agent_name || item.agent_id
    return node ? `${endpoint} · ${node}` : endpoint
  }
  return ''
}

async function loadPluginApps({ force = false } = {}) {
  if (typeof api.fetchPluginUIRoutes !== 'function') {
    pluginAppItems.value = []
    return []
  }
  try {
    const routes = queryClient
      ? await queryClient.fetchQuery({
        queryKey: ['plugin-ui-routes'],
        queryFn: api.fetchPluginUIRoutes,
        staleTime: force ? 0 : CACHE_TTL_MS,
        retry: false
      })
      : await api.fetchPluginUIRoutes()
    const normalized = normalizePluginAppItems(routes)
    const prevKey = pluginAppItems.value.map((item) => `${item.key}:${item.label}:${item.href}`).join('|')
    const nextKey = normalized.map((item) => `${item.key}:${item.label}:${item.href}`).join('|')
    if (prevKey !== nextKey) {
      pluginAppItems.value = normalized
    }
    return normalized
  } catch {
    return pluginAppItems.value
  }
}

watch(() => props.open, (isOpen) => {
  if (isOpen) {
    register()
    previousActiveElement = document.activeElement
    activeIndex.value = flatEntries.value.length ? 0 : -1
    void loadPluginApps()
    clearFocusTimer()
    focusTimer = setTimeout(() => {
      focusTimer = null
      if (props.open && isTopModal()) {
        inputRef.value?.focus()
      }
    }, 50)
  } else {
    clearFocusTimer()
    clearTimeout(searchDebounceTimer.value)
    unregister()
    if (previousActiveElement instanceof HTMLElement && document.contains(previousActiveElement)) {
      previousActiveElement.focus()
    }
    previousActiveElement = null
  }
}, { immediate: true })

watch(query, (val) => {
  clearTimeout(searchDebounceTimer.value)
  // Drop the previous query immediately so Enter cannot choose a stale result
  // while the next request is debounced or in flight.
  searchId.value += 1
  results.value = []
  activeIndex.value = flatEntries.value.length ? 0 : -1
  if (!val?.trim()) {
    isLoading.value = false
    hasFetchFailures.value = false
    return
  }
  isLoading.value = true
  searchDebounceTimer.value = setTimeout(() => {
    doSearch(val)
  }, 250)
})

function clearQuery() {
  query.value = ''
  inputRef.value?.focus()
}

function refreshSearch() {
  invalidateCache()
  if (query.value?.trim()) {
    doSearch(query.value, { force: true })
  }
}

// Installed plugins are a short list: one request, kept for 30s.
async function loadPlugins({ force = false } = {}) {
  const now = Date.now()
  if (!force && searchCache && (now - searchCache.fetchedAt) < CACHE_TTL_MS) return searchCache.plugins
  const plugins = await fetchPlugins()
  searchCache = { fetchedAt: Date.now(), plugins: Array.isArray(plugins) ? plugins : [] }
  return searchCache.plugins
}

function itemsOf(page) {
  return Array.isArray(page?.items) ? page.items : (Array.isArray(page) ? page : [])
}

async function fetchServiceMatches(term, idQuery) {
  if (idQuery) {
    try {
      const service = await api.fetchService(idQuery.id)
      return service ? [service] : []
    } catch (error) {
      if (error?.response?.status === 404 || error?.status === 404) return []
      throw error
    }
  }
  return itemsOf(await api.fetchServicesPage({ q: term, page: 1, pageSize: SEARCH_LIMIT }))
}

function matchesPlugin(plugin, q, idQuery) {
  if (idQuery) return String(plugin.plugin_id || plugin.id) === idQuery.id
  return String(plugin.plugin_id || plugin.id || '').toLowerCase().includes(q)
    || String(plugin.name || plugin.manifest?.name || '').toLowerCase().includes(q)
    || String(plugin.description || '').toLowerCase().includes(q)
}

// One request per resource type, all server-side searched (q, 5 rows each):
// no per-node requests and no full lists.
async function doSearch(val, { force = false } = {}) {
  const trimmed = String(val || '').trim()
  if (!trimmed) {
    results.value = []
    hasFetchFailures.value = false
    isLoading.value = false
    return
  }

  const currentSearchId = ++searchId.value
  isLoading.value = true
  hasFetchFailures.value = false
  const idQuery = parseIdQuery(trimmed)
  const q = trimmed.toLowerCase()

  try {
    const settled = await Promise.allSettled([
      fetchServiceMatches(trimmed, idQuery),
      api.fetchAgentOptions({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf),
      loadPlugins({ force }),
      api.fetchCertificatesPage({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf),
      api.fetchRelayListenerOptions({ q: trimmed, page: 1, pageSize: SEARCH_LIMIT }).then(itemsOf)
    ])
    if (currentSearchId !== searchId.value) return
    hasFetchFailures.value = settled.some((entry) => entry.status === 'rejected')
    const [services, agents, plugins, certs, relays] = settled.map((entry) => (
      entry.status === 'fulfilled' && Array.isArray(entry.value) ? entry.value : []
    ))

    const groupResults = []
    if (services.length) {
      groupResults.push(makeResult('service', '__services', null, t('globalSearch.groups.services'), null,
        services.map((service) => ({ ...service, _type: 'service' }))))
    }
    if (agents.length) {
      groupResults.push(makeResult('agent', '__agents', null, t('globalSearch.groups.agents'), null,
        agents.map((agent) => ({ ...agent, _type: 'agent' }))))
    }
    const matchedPlugins = plugins.filter((plugin) => matchesPlugin(plugin, q, idQuery)).slice(0, SEARCH_LIMIT)
    if (matchedPlugins.length) {
      groupResults.push(makeResult('plugin', '__plugins', null, t('globalSearch.groups.plugins'), null,
        matchedPlugins.map((plugin) => ({ ...plugin, id: plugin.plugin_id || plugin.id, _type: 'plugin' }))))
    }
    const matchedPluginApps = pluginAppItems.value
      .filter((app) => !idQuery && (
        app.label.toLowerCase().includes(q)
        || app.id.toLowerCase().includes(q)
        || app.href.toLowerCase().includes(q)
      ))
      .slice(0, SEARCH_LIMIT)
    if (matchedPluginApps.length) {
      groupResults.push(makeResult('plugin-app', '__plugin_apps', null, t('shell.nav.pluginApps'), null,
        matchedPluginApps.map((app) => ({ ...app, id: app.id || app.href, _type: 'plugin-app' }))))
    }
    if (certs.length) {
      groupResults.push(makeResult('cert', '__certs', null, t('globalSearch.groups.certs'), null,
        certs.map((cert) => ({ ...cert, _type: 'cert' }))))
    }
    if (relays.length) {
      groupResults.push(makeResult('relay', '__relays', null, t('globalSearch.groups.relays'), null,
        relays.map((listener) => ({ ...listener, _type: 'relay' }))))
    }
    const commands = idQuery ? [] : navigationMatches(q)
    if (commands.length) {
      groupResults.push(makeResult('quick-nav', '__nav', null, t('globalSearch.quickNavTitle'), null, commands))
    }
    results.value = groupResults
  } finally {
    if (currentSearchId === searchId.value) isLoading.value = false
  }
}

function close() {
  emit('update:open', false)
  query.value = ''
}

function navigateToQuickNav(nav) {
  close()
  router.push(nav.to)
}

function navigateToPluginApp(app) {
  close()
  if (app?.href && typeof window !== 'undefined') {
    window.location.assign(app.href)
  }
}

function navigateToResult(group) {
  if (group.type === 'agent') {
    router.push('/agents')
  } else if (group.type === 'service') {
    router.push('/services')
  } else if (group.type === 'plugin' || group.type === 'plugin-app') {
    router.push('/plugins')
  } else if (group.type === 'cert') {
    router.push('/certs')
  } else if (group.type === 'relay') {
    router.push('/relay-listeners')
  } else if (group.agentId) {
    router.push(`/agents/${encodeURIComponent(group.agentId)}`)
  }
  close()
}

function navigateToItem(agentId, item) {
  if (item._type === 'quick-nav') return navigateToQuickNav(item)
  close()
  if (item._type === 'agent') {
    router.push(`/agents/${encodeURIComponent(item.id)}`)
  } else if (item._type === 'service') {
    router.push(`/services/${encodeURIComponent(item.id)}`)
  } else if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    if (pluginId) router.push(`/plugins/${encodeURIComponent(pluginId)}`)
  } else if (item._type === 'plugin-app') {
    if (item.href && typeof window !== 'undefined') window.location.assign(item.href)
  } else if (item._type === 'cert') {
    router.push({ path: '/certs', query: { agentId: item.agent_id || agentId || '__all__', search: `#id=${item.id}` } })
  } else if (item._type === 'relay') {
    router.push({ path: '/relay-listeners', query: { agentId: item.agent_id || agentId || '__all__', search: `#id=${item.id}` } })
  }
}

function badgeClass(item) {
  if (item._type === 'quick-nav') return 'result-item__type-badge--nav'
  if (item._type === 'service') {
    if (item.kind === 'port') return 'result-item__type-badge--service-port'
    return 'result-item__type-badge--service-web'
  }
  if (item._type === 'plugin-app') return 'result-item__type-badge--plugin'
  return `result-item__type-badge--${item._type}`
}

function typeLabel(item) {
  if (item._type === 'quick-nav') return t('globalSearch.navBadge')
  if (item._type === 'service') {
    if (item.kind === 'web') return t('globalSearch.types.webService')
    if (item.kind === 'port') return t('globalSearch.types.portService')
    return t('globalSearch.types.service')
  }
  if (item._type === 'cert') return t('globalSearch.types.cert')
  if (item._type === 'relay') return t('globalSearch.types.relay')
  if (item._type === 'plugin' || item._type === 'plugin-app') return t('globalSearch.types.plugin')
  return t('globalSearch.types.agent')
}

function getCertStatus(cert) {
  if (cert.status === 'active') return t('globalSearch.certStatus.active')
  if (cert.status === 'pending') return t('globalSearch.certStatus.pending')
  return t('globalSearch.certStatus.inactive')
}

function isEditableTarget(el) {
  return !!el?.closest?.('input, textarea, select, [contenteditable="true"], [role="textbox"]')
}

function handleKeydown(e) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    if (props.open) {
      if (!isTopModal()) return
      e.preventDefault()
      close()
      return
    }
    if (hasOpenModal()) return
    e.preventDefault()
    emit('update:open', true)
    return
  }
  if (!props.open && e.key === '/' && !isEditableTarget(e.target)) {
    if (hasOpenModal()) return
    e.preventDefault()
    emit('update:open', true)
    return
  }
  if (props.open && isTopModal()) {
    if (e.key === 'Escape' && !e.defaultPrevented) {
      e.preventDefault()
      close()
    } else if (e.key === 'Tab' && !e.defaultPrevented) {
      trapFocusInPanel(e)
    }
  }
}

onMounted(() => document.addEventListener('keydown', handleKeydown))
onUnmounted(() => {
  clearFocusTimer()
  clearTimeout(searchDebounceTimer.value)
  unregister()
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.global-search-overlay { position: fixed; inset: 0; background: var(--color-overlay); backdrop-filter: blur(4px); z-index: calc(var(--z-modal) + 20); display: flex; align-items: flex-start; justify-content: center; padding-top: 12vh; }
.global-search-panel { width: min(640px, 92vw); max-height: 80vh; max-height: 80dvh; background: var(--color-bg-surface-raised); border: var(--border-width-thin) solid var(--color-border-default); border-radius: var(--radius-2xl); box-shadow: var(--shadow-modal-deep); display: flex; flex-direction: column; overflow: hidden; }
.global-search-input-wrap { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3-5, 0.875rem) var(--space-4); border-bottom: var(--border-width-thin) solid var(--color-border-subtle); }
.global-search-input-wrap svg { color: var(--color-text-muted); flex-shrink: 0; }
.global-search-input { flex: 1; border: none; background: transparent; font-size: var(--text-base); color: var(--color-text-primary); outline: none; font-family: inherit; }
.global-search-input::placeholder { color: var(--color-text-muted); }
.clear-btn { position: static; transform: none; opacity: 1; pointer-events: auto; display: flex; align-items: center; justify-content: center; width: 20px; height: 20px; flex-shrink: 0; border: none; background: var(--color-bg-hover); border-radius: 50%; color: var(--color-text-secondary); cursor: pointer; }
.clear-btn:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.global-search-body { flex: 1; overflow-y: auto; padding: var(--space-2); }
.global-search-partial { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); margin-bottom: var(--space-2); padding: var(--space-2) var(--space-3); border: var(--border-width-thin) solid var(--color-warning-subtle); border-radius: var(--radius-lg); background: var(--color-warning-subtle); color: var(--color-warning); font-size: var(--text-xs); }
.global-search-partial__text { min-width: 0; }
.global-search-partial__retry { flex-shrink: 0; padding: var(--space-0-5) var(--space-2); border: var(--border-width-thin) solid currentColor; border-radius: var(--radius-sm); background: transparent; color: inherit; font-size: var(--text-xs); font-weight: var(--font-medium); font-family: inherit; cursor: pointer; }
.global-search-partial__retry:hover { background: color-mix(in srgb, currentColor 12%, transparent); }
.global-search-partial__retry:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.global-search-state { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--space-3); padding: var(--space-12) var(--space-4); color: var(--color-text-muted); font-size: var(--text-sm); text-align: center; }
.global-search-results { display: flex; flex-direction: column; gap: var(--space-2); }
.result-group__title { padding: var(--space-1-5) var(--space-2-5) var(--space-1); font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-text-tertiary); }
.result-group__header { width: 100%; display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-2-5); border: 0; border-radius: var(--radius-md); background: transparent; text-align: left; font-family: inherit; cursor: pointer; transition: background var(--duration-fast) var(--ease-default); }
.result-group__header:hover { background: var(--color-bg-hover); }
.result-group__header:focus-visible { outline: none; background: var(--color-bg-hover); box-shadow: var(--shadow-focus); }
.result-group__dot { width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0; }
.result-group__dot--online { background: var(--color-success); }
.result-group__dot--offline { background: var(--color-text-muted); }
.result-group__name { font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-text-tertiary); flex: 1; }
.result-group__count { font-size: var(--text-2xs); color: var(--color-text-muted); }
.result-item { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-2) var(--space-2-5); background: transparent; border: 0; border-radius: var(--radius-md); cursor: pointer; transition: background var(--duration-fast) var(--ease-default); }
.result-item:hover,
.result-item--active { background: var(--color-bg-hover); box-shadow: inset 2px 0 0 var(--color-primary); }
.result-item__type-badge { display: inline-flex; align-items: center; justify-content: center; min-width: 2.75rem; height: 1.375rem; font-size: var(--text-2xs); font-weight: var(--font-semibold); padding: 0 var(--space-1-5); border-radius: var(--radius-xs); flex-shrink: 0; text-transform: uppercase; letter-spacing: 0.03em; }
.result-item__type-badge--service-web { background: var(--color-primary-subtle); color: var(--color-primary); }
.result-item__type-badge--service-port { background: var(--color-accent-subtle); color: var(--color-accent); }
.result-item__type-badge--cert { background: var(--color-success-subtle); color: var(--color-success); }
.result-item__type-badge--agent { background: var(--color-badge-agent-bg); color: var(--color-badge-agent-ink); }
.result-item__type-badge--relay { background: var(--color-warning-subtle); color: var(--color-warning); }
.result-item__type-badge--plugin { background: color-mix(in srgb, var(--color-chart-6) 14%, transparent); color: var(--color-chart-6); }
.result-item__type-badge--nav { background: var(--color-bg-subtle); color: var(--color-text-secondary); }
.result-item__info { flex: 1; min-width: 0; }
.result-item__url { font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.result-item__backend { font-size: var(--text-xs); color: var(--color-text-tertiary); font-family: var(--font-mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.result-item--quick-nav .result-item__backend { font-family: var(--font-sans); }
.result-item__ext { width: 0.875rem; height: 0.875rem; flex-shrink: 0; color: var(--color-text-muted); opacity: 0.65; }
.global-search-footer { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-2) var(--space-5); border-top: var(--border-width-thin) solid var(--color-border-subtle); color: var(--color-text-secondary); font-size: var(--text-xs); }
.gs-hint { display: inline-flex; align-items: center; gap: var(--space-1); }
.gs-hint kbd { display: inline-flex; align-items: center; justify-content: center; min-width: var(--space-5); padding: var(--space-0-5) var(--space-1-5); border: var(--border-width-thin) solid var(--color-border-default); border-bottom-width: var(--focus-outline-width); border-radius: var(--radius-sm); background: var(--color-bg-subtle); font-family: inherit; font-size: var(--text-xs); color: var(--color-text-secondary); }
@media (max-width: 640px) { .global-search-footer { display: none; } }
.spinner { width: 20px; height: 20px; border: 2px solid var(--color-border-default); border-top-color: var(--color-primary); border-radius: 50%; animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>

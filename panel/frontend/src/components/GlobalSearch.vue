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

        <div
          v-if="showScopeBar"
          class="gs-scopes"
          role="group"
          :aria-label="t('globalSearch.scopesAria')"
          data-testid="global-search-scopes"
        >
          <button
            v-for="scope in scopeOptions"
            :key="scope.id"
            type="button"
            class="gs-scope-pill"
            :class="{ 'gs-scope-pill--active': activeScope === scope.id }"
            :aria-pressed="activeScope === scope.id ? 'true' : 'false'"
            :data-testid="`gs-scope-${scope.id}`"
            @click="selectScope(scope.id)"
          >
            <span>{{ scope.label }}</span>
            <span class="gs-scope-pill__count">{{ scope.count }}</span>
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
          <template v-else-if="!hasQuery">
            <div v-if="recentSearches.length" class="gs-recent" data-testid="global-search-recent">
              <div class="gs-recent__head">
                <span class="gs-recent__title">{{ t('globalSearch.recentTitle') }}</span>
                <button
                  type="button"
                  class="gs-recent__clear"
                  data-testid="global-search-recent-clear"
                  @click="clearRecentSearches"
                >
                  {{ t('globalSearch.recentClear') }}
                </button>
              </div>
              <div class="gs-recent__list">
                <button
                  v-for="term in recentSearches"
                  :key="term"
                  type="button"
                  class="gs-recent__chip"
                  data-testid="global-search-recent-chip"
                  @click="applyRecentSearch(term)"
                >
                  {{ term }}
                </button>
              </div>
            </div>

            <div
              class="gs-quick-actions"
              role="group"
              :aria-label="t('globalSearch.quickActionsAria')"
              data-testid="global-search-quick-actions"
            >
              <div class="gs-quick-actions__title">{{ t('globalSearch.quickActionsTitle') }}</div>
              <div class="gs-quick-actions__grid">
                <button
                  v-for="action in quickActions"
                  :key="action.id"
                  type="button"
                  class="gs-quick-action"
                  :class="{ 'gs-quick-action--accent': action.accent }"
                  :data-testid="`gs-quick-action-${action.id}`"
                  @click="runQuickAction(action)"
                >
                  <span class="gs-quick-action__icon" aria-hidden="true">
                    <span :class="action.icon"></span>
                  </span>
                  <span class="gs-quick-action__text">
                    <strong class="gs-quick-action__label">{{ t(`globalSearch.quickActions.${action.id}`) }}</strong>
                    <span class="gs-quick-action__desc">{{ t(`globalSearch.quickActions.${action.id}Desc`) }}</span>
                  </span>
                </button>
              </div>
            </div>

            <div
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
          </template>
          <div v-else-if="!indexedResults.length" class="global-search-state" data-testid="global-search-empty">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
            <p class="global-search-state__title">{{ t('globalSearch.empty') }}</p>
            <p class="global-search-state__hint">{{ t('globalSearch.emptyHint') }}</p>
          </div>
          <div v-else id="global-search-results" class="global-search-results" role="listbox" :aria-label="t('globalSearch.resultsAria')">
            <div v-for="group in indexedResults" :key="group.key" class="result-group">
              <div v-if="group.type === 'quick-nav'" class="result-group__title">{{ group.agentName }}</div>
              <div v-else class="result-group__header-row">
                <button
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
                <button
                  v-if="group.type === 'service' && hasQuery"
                  type="button"
                  class="result-group__filter-btn"
                  data-testid="gs-filter-in-services"
                  @click="filterInServicesPage"
                >
                  {{ t('globalSearch.filterInServices') }} →
                </button>
              </div>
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
                  <div class="result-item__top">
                    <span
                      v-if="itemStatusDot(entry.item)"
                      class="result-item__status-dot"
                      :class="`result-item__status-dot--${itemStatusDot(entry.item).tone}`"
                      :title="itemStatusDot(entry.item).label"
                      data-testid="gs-status-dot"
                      aria-hidden="true"
                    ></span>
                    <div class="result-item__url" :title="itemPrimaryText(entry.item)">
                      <template v-for="(seg, sIdx) in highlightSegments(itemPrimaryText(entry.item))" :key="sIdx">
                        <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                        <template v-else>{{ seg.text }}</template>
                      </template>
                    </div>
                    <span
                      v-if="serviceNodeBadge(entry.item)"
                      class="result-item__node-pill"
                      :title="serviceNodeBadge(entry.item)"
                      data-testid="gs-node-pill"
                    >
                      <template v-for="(seg, sIdx) in highlightSegments(serviceNodeBadge(entry.item))" :key="sIdx">
                        <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                        <template v-else>{{ seg.text }}</template>
                      </template>
                    </span>
                  </div>
                  <div
                    class="result-item__backend"
                    :title="itemSecondaryTitle(entry.item)"
                  >
                    <template v-for="(seg, sIdx) in highlightSegments(itemSecondaryText(entry.item))" :key="sIdx">
                      <mark v-if="seg.match" class="gs-mark">{{ seg.text }}</mark>
                      <template v-else>{{ seg.text }}</template>
                    </template>
                  </div>
                </div>
                <div
                  v-if="entry.item._type === 'service' && (serviceCopyAddress(entry.item) || serviceOpenUrl(entry.item))"
                  class="result-item__actions"
                >
                  <button
                    v-if="serviceCopyAddress(entry.item)"
                    type="button"
                    class="result-item__action"
                    :class="{ 'result-item__action--copied': copiedServiceId === entry.item.id }"
                    :aria-label="copiedServiceId === entry.item.id ? t('globalSearch.actions.copied') : t('globalSearch.actions.copyAddress')"
                    :title="copiedServiceId === entry.item.id ? t('globalSearch.actions.copied') : t('globalSearch.actions.copyAddress')"
                    data-testid="gs-action-copy"
                    @click.stop="handleCopyService(entry.item)"
                  >
                    <svg v-if="copiedServiceId === entry.item.id" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                      <polyline points="20 6 9 17 4 12" />
                    </svg>
                    <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                    </svg>
                  </button>
                  <a
                    v-if="serviceOpenUrl(entry.item)"
                    :href="serviceOpenUrl(entry.item)"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="result-item__action"
                    :aria-label="t('globalSearch.actions.openUrl')"
                    :title="t('globalSearch.actions.openUrl')"
                    data-testid="gs-action-open"
                    @click.stop
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                      <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                      <polyline points="15 3 21 3 21 9" />
                      <line x1="10" y1="14" x2="21" y2="3" />
                    </svg>
                  </a>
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
import { getAgentEndpointLabel, splitDdnsDomains } from '../utils/agentHelpers.js'
import { copyText } from '../utils/clipboard.js'
import { serviceEntryLabel } from '../api/serviceModel'
import * as api from '../api'
import { fetchPlugins } from '../api/plugins'
import { useI18n } from '../i18n'
import { normalizePluginAppItems } from './layout/navigation'

const CACHE_TTL_MS = 30_000
// Each resource type asks its own global endpoint with q for this many rows.
const SEARCH_LIMIT = 5
const RECENT_STORAGE_KEY = 'nre_global_search_recent'
const RECENT_MAX_ITEMS = 4
const RAW_UUID_RE = /^[0-9a-f]{32}$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

const SCOPE_ORDER = ['service', 'agent', 'cert', 'plugin', 'relay']

function makeResult(type, key, agentId, agentName, online, items) {
  return { type, key, agentId, agentName, online, items }
}

function readRecentSearches() {
  try {
    const raw = globalThis.localStorage?.getItem(RECENT_STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .map((item) => String(item || '').trim())
      .filter((item) => item.length >= 2)
      .slice(0, RECENT_MAX_ITEMS)
  } catch {
    return []
  }
}

function writeRecentSearches(items) {
  try {
    if (!items.length) {
      globalThis.localStorage?.removeItem(RECENT_STORAGE_KEY)
    } else {
      globalThis.localStorage?.setItem(RECENT_STORAGE_KEY, JSON.stringify(items))
    }
  } catch {
    // Ignore storage quota or private-mode errors.
  }
}

function extractUrlHost(raw) {
  try {
    const parsed = new URL(String(raw || '').trim())
    return parsed.host.toLowerCase()
  } catch {
    return ''
  }
}

function extractUrlSchemeLabel(raw) {
  try {
    const parsed = new URL(String(raw || '').trim())
    if (parsed.protocol === 'https:') return 'HTTPS'
    if (parsed.protocol === 'http:') return 'HTTP'
  } catch {
    // Not a URL.
  }
  return ''
}

function safeHttpUrl(raw) {
  const value = String(raw || '').trim()
  try {
    const parsed = new URL(value)
    if ((parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.hostname) {
      return value
    }
  } catch {
    // Invalid URL.
  }
  return ''
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

const props = defineProps({
  open: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open', 'select', 'open-help'])

const router = useRouter()
const { t } = useI18n()
const { depth, register, unregister, isTopModal } = useModalStack('global-search')
const queryClient = inject('VUE_QUERY_CLIENT', null)
const pluginAppItems = ref([])
const recentSearches = ref(readRecentSearches())

const quickActions = [
  { id: 'media', icon: 'i-ph-film-strip', accent: true, to: '/services/new?kind=web&template=webEmby' },
  { id: 'web', icon: 'i-ph-globe', accent: false, to: '/services/new?kind=web' },
  { id: 'port', icon: 'i-ph-arrows-left-right', accent: false, to: '/services/new?kind=port' },
  { id: 'node', icon: 'i-ph-hard-drives', accent: false, to: '/agents' },
  { id: 'cert', icon: 'i-ph-shield-check', accent: false, to: '/certs' },
  { id: 'guide', icon: 'i-ph-book-bookmark', accent: false, action: 'help' }
]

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
  ['attention', '/services?status=attention', 'troubleshoot unavailable error 打不开 异常 排查'],
  ['guide', null, 'help guide glossary beginner 新手 指南 帮助 术语 词典', 'help']
]

function navigationMatches(q) {
  const tasks = taskShortcuts.map(([id, to, keywords, action]) => ({
    id, to, keywords, action,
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
const lastMatchedAgents = ref([])
const activeScope = ref('all')
const isLoading = ref(false)
const searchDebounceTimer = ref(null)
const searchId = ref(0)
const activeIndex = ref(0)
const hasFetchFailures = ref(false)
const copiedServiceId = ref(null)

let searchCache = null
let previousActiveElement = null
let focusTimer = null
let copiedResetTimer = null

const hasQuery = computed(() => Boolean(query.value?.trim()))

const overlayStyle = computed(() => {
  if (depth.value <= 0) return undefined
  return { zIndex: `calc(var(--z-modal) + ${depth.value * 10 + 20})` }
})

const highlightTokens = computed(() => {
  const trimmed = String(query.value || '').trim()
  if (!trimmed) return []
  const idQuery = parseIdQuery(trimmed)
  const rawTokens = idQuery ? [idQuery.id] : trimmed.split(/\s+/)
  const unique = [...new Set(rawTokens.map((part) => part.trim()).filter(Boolean))]
  return unique.sort((a, b) => b.length - a.length)
})

function highlightSegments(value) {
  const text = String(value ?? '')
  if (!text) return []
  const tokens = highlightTokens.value
  if (!tokens.length) return [{ text, match: false }]
  const pattern = new RegExp(`(${tokens.map(escapeRegExp).join('|')})`, 'gi')
  const parts = text.split(pattern).filter((part) => part.length > 0)
  const lowerSet = new Set(tokens.map((token) => token.toLowerCase()))
  return parts.map((part) => ({
    text: part,
    match: lowerSet.has(part.toLowerCase())
  }))
}

function groupScopeId(group) {
  if (group.type === 'plugin-app') return 'plugin'
  return group.type
}

const scopeOptions = computed(() => {
  if (!hasQuery.value || isLoading.value || !results.value.length) return []
  const counts = new Map()
  let total = 0
  for (const group of results.value) {
    const count = group.items.length
    total += count
    const scopeId = groupScopeId(group)
    if (SCOPE_ORDER.includes(scopeId)) {
      counts.set(scopeId, (counts.get(scopeId) || 0) + count)
    }
  }
  const options = [{ id: 'all', label: t('globalSearch.scopes.all'), count: total }]
  for (const id of SCOPE_ORDER) {
    const count = counts.get(id) || 0
    if (count > 0) {
      options.push({ id, label: t(`globalSearch.scopes.${id}`), count })
    }
  }
  return options
})

const showScopeBar = computed(() => (
  hasQuery.value
  && !isLoading.value
  && results.value.length > 1
  && scopeOptions.value.length > 1
))

const filteredResults = computed(() => {
  if (activeScope.value === 'all') return results.value
  return results.value.filter((group) => groupScopeId(group) === activeScope.value)
})

const indexedResults = computed(() => {
  let cursor = 0
  return filteredResults.value.map((group) => ({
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
  return filteredResults.value.flatMap((group) =>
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

function clearCopiedTimer() {
  if (copiedResetTimer !== null) {
    clearTimeout(copiedResetTimer)
    copiedResetTimer = null
  }
}

function invalidateCache() {
  searchCache = null
}

defineExpose({ invalidateCache })

function selectScope(scopeId) {
  activeScope.value = scopeId
  activeIndex.value = flatEntries.value.length ? 0 : -1
}

function recordRecentSearch(rawTerm) {
  const term = String(rawTerm || '').trim()
  if (term.length < 2) return
  const next = [
    term,
    ...recentSearches.value.filter((item) => item.toLowerCase() !== term.toLowerCase())
  ].slice(0, RECENT_MAX_ITEMS)
  recentSearches.value = next
  writeRecentSearches(next)
}

function applyRecentSearch(term) {
  query.value = term
  inputRef.value?.focus()
}

function clearRecentSearches() {
  recentSearches.value = []
  writeRecentSearches([])
  inputRef.value?.focus()
}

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
    const isInteractiveTarget = e.target instanceof HTMLElement && Boolean(e.target.closest('button, a[href]'))
    if (isInteractiveTarget) return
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

function resolveNodeDisplayName(service, agentId) {
  const id = String(agentId || '').trim()
  if (!id) return ''
  const nodes = Array.isArray(service?.nodes) ? service.nodes : []
  const matchedNode = nodes.find((node) => String(node?.agent_id || '').trim() === id)
  const nodeName = String(matchedNode?.name || '').trim()
  if (nodeName && !RAW_UUID_RE.test(nodeName)) return nodeName
  const matchedAgent = lastMatchedAgents.value.find((agent) => String(agent?.id || '').trim() === id)
  const agentName = String(matchedAgent?.name || '').trim()
  if (agentName && !RAW_UUID_RE.test(agentName)) return agentName
  if (RAW_UUID_RE.test(id)) return ''
  return id
}

function resolveAgentLabel(agentName, agentId) {
  const explicitName = String(agentName || '').trim()
  if (explicitName && !RAW_UUID_RE.test(explicitName)) return explicitName
  return resolveNodeDisplayName(null, agentId)
}

function serviceNodeBadge(item) {
  if (item._type !== 'service') return ''
  const entryName = resolveNodeDisplayName(item, item.entry_agent_id)
  const serviceName = item.service_agent_id && item.service_agent_id !== item.entry_agent_id
    ? resolveNodeDisplayName(item, item.service_agent_id)
    : ''
  if (entryName && serviceName && entryName !== serviceName) {
    return `${entryName} → ${serviceName}`
  }
  return entryName || serviceName
}

function formatServiceBackend(service) {
  const list = (Array.isArray(service?.backends) ? service.backends : [])
    .map((backend) => {
      if (backend?.kind === 'plugin_provider' || backend?.plugin_provider) {
        const provider = backend.plugin_provider || {}
        const providerId = String(provider.provider_id || '').trim()
        const instanceId = String(provider.instance_id || '').trim()
        return [providerId, instanceId].filter(Boolean).join(' · ')
      }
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

function formatAgentSecondary(item) {
  const explicitHost = String(item?.host || '').trim()
  if (explicitHost) return { display: explicitHost, full: explicitHost }
  const domains = splitDdnsDomains(item?.ddns_domain)
  if (domains.length === 0) {
    const label = getAgentEndpointLabel(item)
    return { display: label, full: label }
  }
  const full = domains.join(', ')
  if (domains.length <= 2) return { display: full, full }
  const tokens = highlightTokens.value.map((token) => token.toLowerCase())
  const matchedDomain = tokens.length
    ? domains.find((domain) => tokens.some((token) => domain.toLowerCase().includes(token)))
    : null
  const primary = matchedDomain || domains[0]
  return { display: `${primary} +${domains.length - 1}`, full }
}

function itemStatusDot(item) {
  if (item._type === 'service') {
    const status = String(item.status || '').trim().toLowerCase()
    if (!status) return null
    if (status === 'active') return { tone: 'ok', label: t('globalSearch.serviceStatus.active') }
    if (status === 'degraded' || status === 'pending' || status === 'deleting') {
      return { tone: 'warn', label: t(`globalSearch.serviceStatus.${status}`) }
    }
    if (status === 'failed' || status === 'blocked') {
      return { tone: 'danger', label: t(`globalSearch.serviceStatus.${status}`) }
    }
    if (status === 'disabled') {
      return { tone: 'muted', label: t('globalSearch.serviceStatus.disabled') }
    }
    return null
  }
  if (item._type === 'agent') {
    const status = String(item.status || '').trim().toLowerCase()
    if (!status) return null
    if (status === 'online') return { tone: 'ok', label: t('globalSearch.agentStatus.online') }
    return { tone: 'muted', label: t('globalSearch.agentStatus.offline') }
  }
  return null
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
  if (item._type === 'agent') return formatAgentSecondary(item).display
  if (item._type === 'service') {
    const entry = serviceEntryLabel(item)
    const backend = formatServiceBackend(item)
    const primary = itemPrimaryText(item).trim().toLowerCase()
    if (item.kind === 'web') {
      const entryHost = extractUrlHost(entry)
      const isDuplicateTitle = Boolean(entry) && (primary === entryHost || primary === entry.toLowerCase())
      if (isDuplicateTitle) {
        if (backend) {
          const scheme = extractUrlSchemeLabel(entry)
          return scheme ? `${scheme} → ${backend}` : `→ ${backend}`
        }
        return entry
      }
    } else if (entry && primary === entry.toLowerCase() && backend) {
      return `→ ${backend}`
    }
    if (entry && backend) return `${entry} → ${backend}`
    return entry || backend || `#${item.id}`
  }
  if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    const version = String(item.version || item.active_version || '').trim()
    const parts = [pluginId, version ? `v${version}` : ''].filter(Boolean)
    return parts.join(' · ') || item.description || ''
  }
  if (item._type === 'cert') {
    return [getCertStatus(item), resolveAgentLabel(item.agent_name, item.agent_id)].filter(Boolean).join(' · ')
  }
  if (item._type === 'relay') {
    const endpoint = `${item.host || item.public_host || item.bind_hosts?.[0] || ''}:${item.port || item.public_port || item.listen_port || ''}`
    const node = resolveAgentLabel(item.agent_name, item.agent_id)
    return node ? `${endpoint} · ${node}` : endpoint
  }
  return ''
}

function itemSecondaryTitle(item) {
  if (item._type === 'agent') return formatAgentSecondary(item).full
  return itemSecondaryText(item)
}

function serviceOpenUrl(item) {
  if (item._type !== 'service' || item.kind !== 'web') return ''
  return safeHttpUrl(item.entry?.frontend_url)
}

function serviceCopyAddress(item) {
  if (item._type !== 'service') return ''
  if (item.kind === 'web') {
    return safeHttpUrl(item.entry?.frontend_url) || serviceEntryLabel(item)
  }
  return serviceEntryLabel(item)
}

async function handleCopyService(item) {
  const address = serviceCopyAddress(item)
  if (!address) return
  const result = await copyText(address)
  if (result?.ok) {
    copiedServiceId.value = item.id
    clearCopiedTimer()
    copiedResetTimer = setTimeout(() => {
      copiedResetTimer = null
      copiedServiceId.value = null
    }, 1500)
  }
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
    recentSearches.value = readRecentSearches()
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
    clearCopiedTimer()
    copiedServiceId.value = null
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
  lastMatchedAgents.value = []
  activeScope.value = 'all'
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
    lastMatchedAgents.value = []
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
    lastMatchedAgents.value = agents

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

function openBeginnerGuide() {
  close()
  emit('open-help')
  void nextTick(() => {
    const trigger = document.querySelector('[data-testid="help-entry-btn"]')
    if (trigger instanceof HTMLElement) {
      trigger.click()
    }
  })
}

function runQuickAction(action) {
  if (action.action === 'help') {
    openBeginnerGuide()
    return
  }
  close()
  if (action.to) {
    router.push(action.to)
  }
}

function navigateToQuickNav(nav) {
  if (nav.action === 'help') {
    openBeginnerGuide()
    return
  }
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

function filterInServicesPage() {
  const q = String(query.value || '').trim()
  if (q) recordRecentSearch(q)
  router.push(q ? { path: '/services', query: { q } } : '/services')
  close()
}

function navigateToItem(agentId, item) {
  if (item._type === 'quick-nav') return navigateToQuickNav(item)
  if (hasQuery.value) recordRecentSearch(query.value)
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
  if (!props.open && e.key === '/' && !e.defaultPrevented && !e.metaKey && !e.ctrlKey && !e.altKey && !isEditableTarget(e.target)) {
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
  clearCopiedTimer()
  clearTimeout(searchDebounceTimer.value)
  unregister()
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.global-search-overlay { position: fixed; inset: 0; background: var(--color-overlay); backdrop-filter: blur(4px); z-index: calc(var(--z-modal) + 20); display: flex; align-items: flex-start; justify-content: center; padding-top: 12vh; }
.global-search-panel { width: min(680px, 92vw); max-height: 80vh; max-height: 80dvh; background: var(--color-bg-surface-raised); border: var(--border-width-thin) solid var(--color-border-default); border-radius: var(--radius-2xl); box-shadow: var(--shadow-modal-deep); display: flex; flex-direction: column; overflow: hidden; }
.global-search-input-wrap { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3-5, 0.875rem) var(--space-4); border-bottom: var(--border-width-thin) solid var(--color-border-subtle); }
.global-search-input-wrap svg { color: var(--color-text-muted); flex-shrink: 0; }
.global-search-input { flex: 1; border: none; background: transparent; font-size: var(--text-base); color: var(--color-text-primary); outline: none; font-family: inherit; }
.global-search-input::placeholder { color: var(--color-text-muted); }
.clear-btn { position: static; transform: none; opacity: 1; pointer-events: auto; display: flex; align-items: center; justify-content: center; width: 20px; height: 20px; flex-shrink: 0; border: none; background: var(--color-bg-hover); border-radius: 50%; color: var(--color-text-secondary); cursor: pointer; }
.clear-btn:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-scopes { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-1-5); padding: var(--space-2) var(--space-4); border-bottom: var(--border-width-thin) solid var(--color-border-subtle); background: var(--color-bg-subtle); }
.gs-scope-pill { display: inline-flex; align-items: center; gap: var(--space-1); padding: 0.1875rem var(--space-2-5); border: var(--border-width-thin) solid var(--color-border-subtle); border-radius: var(--radius-full, 999px); background: var(--color-bg-surface-raised); color: var(--color-text-secondary); font-size: var(--text-xs); font-weight: var(--font-medium); font-family: inherit; cursor: pointer; transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default); }
.gs-scope-pill:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.gs-scope-pill--active { background: var(--color-primary-subtle); border-color: color-mix(in srgb, var(--color-primary) 35%, transparent); color: var(--color-primary); }
.gs-scope-pill:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-scope-pill__count { font-size: var(--text-2xs); opacity: 0.8; font-variant-numeric: tabular-nums; }
.global-search-body { flex: 1; overflow-y: auto; padding: var(--space-2); }
.gs-recent { padding: var(--space-1) var(--space-2-5) var(--space-2); margin-bottom: var(--space-1); border-bottom: var(--border-width-thin) solid var(--color-border-subtle); }
.gs-recent__head { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); margin-bottom: var(--space-1-5); }
.gs-recent__title { font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-text-tertiary); }
.gs-recent__clear { border: 0; background: transparent; padding: 0 var(--space-1); font-size: var(--text-2xs); color: var(--color-text-muted); font-family: inherit; cursor: pointer; border-radius: var(--radius-xs); }
.gs-recent__clear:hover { color: var(--color-text-primary); background: var(--color-bg-hover); }
.gs-recent__clear:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-recent__list { display: flex; flex-wrap: wrap; gap: var(--space-1-5); }
.gs-recent__chip { display: inline-flex; align-items: center; max-width: 14rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0.1875rem var(--space-2-5); border: var(--border-width-thin) solid var(--color-border-subtle); border-radius: var(--radius-full, 999px); background: var(--color-bg-subtle); color: var(--color-text-secondary); font-size: var(--text-xs); font-family: inherit; cursor: pointer; transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default); }
.gs-recent__chip:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.gs-recent__chip:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-quick-actions { padding: var(--space-1-5) var(--space-2) var(--space-2-5); margin-bottom: var(--space-1-5); border-bottom: var(--border-width-thin) solid var(--color-border-subtle); }
.gs-quick-actions__title { padding: 0 var(--space-0-5) var(--space-2); font-size: var(--text-xs); font-weight: var(--font-semibold); color: var(--color-text-tertiary); }
.gs-quick-actions__grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-1-5); }
.gs-quick-action { display: flex; align-items: center; gap: var(--space-2); min-width: 0; padding: var(--space-2) var(--space-2-5); border: var(--border-width-thin) solid var(--color-border-subtle); border-radius: var(--radius-lg); background: var(--color-bg-subtle); color: inherit; font-family: inherit; text-align: left; cursor: pointer; transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default); }
.gs-quick-action:hover { background: var(--color-bg-hover); border-color: var(--color-border-strong); box-shadow: var(--shadow-xs); }
.gs-quick-action:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-quick-action--accent { background: var(--color-primary-50); border-color: color-mix(in srgb, var(--color-primary) 28%, var(--color-border-subtle)); }
.gs-quick-action--accent:hover { border-color: var(--color-primary); background: color-mix(in srgb, var(--color-primary) 10%, var(--color-bg-surface)); }
.gs-quick-action__icon { display: inline-flex; align-items: center; justify-content: center; width: 1.75rem; height: 1.75rem; border-radius: var(--radius-md); border: var(--border-width-thin) solid var(--color-border-subtle); background: var(--color-bg-surface); color: var(--color-primary); font-size: 0.95rem; flex-shrink: 0; }
.gs-quick-action__text { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
.gs-quick-action__label { font-size: var(--text-xs); font-weight: var(--font-semibold); color: var(--color-text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.gs-quick-action__desc { font-size: 0.6875rem; color: var(--color-text-tertiary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 640px) { .gs-quick-actions__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 420px) { .gs-quick-actions__grid { grid-template-columns: minmax(0, 1fr); } }
.global-search-partial { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); margin-bottom: var(--space-2); padding: var(--space-2) var(--space-3); border: var(--border-width-thin) solid var(--color-warning-subtle); border-radius: var(--radius-lg); background: var(--color-warning-subtle); color: var(--color-warning); font-size: var(--text-xs); }
.global-search-partial__text { min-width: 0; }
.global-search-partial__retry { flex-shrink: 0; padding: var(--space-0-5) var(--space-2); border: var(--border-width-thin) solid currentColor; border-radius: var(--radius-sm); background: transparent; color: inherit; font-size: var(--text-xs); font-weight: var(--font-medium); font-family: inherit; cursor: pointer; }
.global-search-partial__retry:hover { background: color-mix(in srgb, currentColor 12%, transparent); }
.global-search-partial__retry:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.global-search-state { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--space-2); padding: var(--space-12) var(--space-4); color: var(--color-text-muted); font-size: var(--text-sm); text-align: center; }
.global-search-state__title { margin: 0; color: var(--color-text-secondary); font-weight: var(--font-medium); }
.global-search-state__hint { margin: 0; max-width: 28rem; font-size: var(--text-xs); color: var(--color-text-muted); line-height: 1.5; }
.global-search-results { display: flex; flex-direction: column; gap: var(--space-2); }
.result-group__title { padding: var(--space-1-5) var(--space-2-5) var(--space-1); font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-text-tertiary); }
.result-group__header-row { display: flex; align-items: center; gap: var(--space-1-5); }
.result-group__header { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-2-5); border: 0; border-radius: var(--radius-md); background: transparent; text-align: left; font-family: inherit; cursor: pointer; transition: background var(--duration-fast) var(--ease-default); }
.result-group__header:hover { background: var(--color-bg-hover); }
.result-group__header:focus-visible { outline: none; background: var(--color-bg-hover); box-shadow: var(--shadow-focus); }
.result-group__filter-btn { flex-shrink: 0; padding: var(--space-1) var(--space-2); border: 0; border-radius: var(--radius-sm); background: transparent; color: var(--color-primary); font-size: var(--text-xs); font-weight: var(--font-medium); font-family: inherit; cursor: pointer; white-space: nowrap; transition: background var(--duration-fast) var(--ease-default); }
.result-group__filter-btn:hover { background: var(--color-primary-subtle); }
.result-group__filter-btn:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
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
.result-item__info { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.result-item__top { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; }
.result-item__status-dot { width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0; }
.result-item__status-dot--ok { background: var(--color-success); }
.result-item__status-dot--warn { background: var(--color-warning); }
.result-item__status-dot--danger { background: var(--color-danger); }
.result-item__status-dot--muted { background: var(--color-text-muted); }
.result-item__url { flex: 0 1 auto; min-width: 0; font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.result-item__node-pill { display: inline-flex; align-items: center; max-width: 14rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex-shrink: 0; padding: 0 var(--space-1-5); height: 1.125rem; border: var(--border-width-thin) solid var(--color-border-subtle); border-radius: var(--radius-sm); background: var(--color-bg-subtle); color: var(--color-text-secondary); font-size: var(--text-2xs); font-weight: var(--font-medium); line-height: 1; }
.result-item__backend { font-size: var(--text-xs); color: var(--color-text-tertiary); font-family: var(--font-mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.result-item--quick-nav .result-item__backend { font-family: var(--font-sans); }
.result-item__actions { display: flex; align-items: center; gap: var(--space-1); flex-shrink: 0; opacity: 0; transition: opacity var(--duration-fast) var(--ease-default); }
.result-item:hover .result-item__actions,
.result-item--active .result-item__actions,
.result-item:focus-within .result-item__actions { opacity: 1; }
.result-item__action { display: inline-flex; align-items: center; justify-content: center; width: 26px; height: 26px; padding: 0; border: var(--border-width-thin) solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--color-text-secondary); cursor: pointer; text-decoration: none; transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default); }
.result-item__action:hover { background: var(--color-bg-surface-raised); border-color: var(--color-border-subtle); color: var(--color-text-primary); }
.result-item__action--copied { color: var(--color-success); }
.result-item__action:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.gs-mark { background: var(--color-primary-subtle); color: var(--color-primary); border-radius: 2px; padding: 0 1px; font-weight: inherit; }
.result-item__ext { width: 0.875rem; height: 0.875rem; flex-shrink: 0; color: var(--color-text-muted); opacity: 0.65; }
.global-search-footer { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-2) var(--space-5); border-top: var(--border-width-thin) solid var(--color-border-subtle); color: var(--color-text-secondary); font-size: var(--text-xs); }
.gs-hint { display: inline-flex; align-items: center; gap: var(--space-1); }
.gs-hint kbd { display: inline-flex; align-items: center; justify-content: center; min-width: var(--space-5); padding: var(--space-0-5) var(--space-1-5); border: var(--border-width-thin) solid var(--color-border-default); border-bottom-width: var(--focus-outline-width); border-radius: var(--radius-sm); background: var(--color-bg-subtle); font-family: inherit; font-size: var(--text-xs); color: var(--color-text-secondary); }
@media (hover: none) { .result-item__actions { opacity: 1; } }
@media (max-width: 640px) { .global-search-footer { display: none; } }
.spinner { width: 20px; height: 20px; border: 2px solid var(--color-border-default); border-top-color: var(--color-primary); border-radius: 50%; animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>

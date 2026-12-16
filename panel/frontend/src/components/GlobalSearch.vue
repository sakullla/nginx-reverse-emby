<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="global-search-overlay"
      :style="overlayStyle"
      role="dialog"
      aria-modal="true"
      aria-label="全局搜索"
      @click.self="close"
    >
      <div ref="panelRef" class="global-search-panel" @keydown="handlePanelKeydown">
        <div class="global-search-input-wrap">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <circle cx="11" cy="11" r="8"/>
            <line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input
            ref="inputRef"
            v-model="query"
            name="global-search"
            type="text"
            class="global-search-input"
            placeholder="跨节点搜索规则 / 服务 / 插件 / 监听器 / 证书 / 节点..."
            role="combobox"
            :aria-expanded="hasListbox ? 'true' : 'false'"
            :aria-controls="hasListbox ? 'global-search-results' : undefined"
            aria-autocomplete="list"
            :aria-activedescendant="hasListbox && activeIndex >= 0 ? `gs-item-${activeIndex}` : undefined"
          >
          <button v-if="query" type="button" class="clear-btn" aria-label="清除搜索" @click="clearQuery">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
          </button>
        </div>

        <div class="global-search-body">
          <div v-if="hasFetchFailures" class="global-search-partial" role="status">
            <span class="global-search-partial__text">部分资源请求失败，结果可能不完整</span>
            <button type="button" class="global-search-partial__retry" @click="refreshSearch">重试</button>
          </div>
          <div v-if="isLoading" class="global-search-state" role="status">
            <div class="spinner" aria-hidden="true"></div>
            <span>搜索中...</span>
          </div>
          <div
            v-else-if="!hasQuery"
            id="global-search-results"
            class="global-search-results"
            role="listbox"
            aria-label="快捷导航"
          >
            <div class="result-group">
              <div class="result-group__title">快捷导航</div>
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
                <div class="result-item__type-badge result-item__type-badge--nav">导航</div>
                <div class="result-item__info">
                  <div class="result-item__url">{{ nav.label }}</div>
                  <div class="result-item__backend">{{ nav.description }}</div>
                </div>
              </div>
            </div>
          </div>
          <div v-else-if="!indexedResults.length" class="global-search-state">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
            </svg>
            <p>未找到匹配结果</p>
          </div>
          <div v-else id="global-search-results" class="global-search-results" role="listbox" aria-label="搜索结果">
            <div v-for="group in indexedResults" :key="group.key" class="result-group">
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
                <span class="result-group__count">{{ group.items.length }} 条</span>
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
                <div class="result-item__type-badge" :class="`result-item__type-badge--${entry.item._type}`">
                  {{ typeLabel(entry.item._type) }}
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
          <span class="gs-hint"><kbd>↑</kbd><kbd>↓</kbd> 选择</span>
          <span class="gs-hint"><kbd>Enter</kbd> 打开</span>
          <span class="gs-hint"><kbd>Esc</kbd> 关闭</span>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAgents } from '../hooks/useAgents'
import { parseIdQuery } from '../hooks/useIdSearch'
import { useModalStack, hasOpenModal } from '../composables/useModalStack'
import { getAgentEndpointLabel } from '../utils/agentHelpers.js'
import * as api from '../api'
import { fetchPlugins } from '../api/plugins'
import { useI18n } from '../i18n'

const CACHE_TTL_MS = 30_000
const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

const STATIC_QUICK_NAV_ITEMS = [
  { id: 'dashboard', label: '首页', description: '集群概览与流量趋势', to: '/' },
  { id: 'services', label: '服务', description: '管理统一接入服务', to: '/services' },
  { id: 'rules', label: 'HTTP 规则', description: 'HTTP/HTTPS 反向代理规则', to: '/rules' },
  { id: 'l4', label: 'L4 规则', description: 'TCP/UDP 四层转发规则', to: '/l4' },
  { id: 'certs', label: '公网证书', description: '管理与签发 TLS 证书', to: '/certs' },
  { id: 'pki', label: '内部 PKI', description: '控制面与节点内部身份证书', to: '/pki' },
  { id: 'relay-listeners', label: 'Relay 监听器', description: '中继监听与链路入口', to: '/relay-listeners' },
  { id: 'agents', label: '节点管理', description: '查看、编辑和接入 Agent 节点', to: '/agents' },
  { id: 'plugins', label: '已安装插件', description: '管理已安装插件及运行状态', to: '/plugins' },
  { id: 'plugin-marketplace', label: '插件市场', description: '浏览与安装扩展插件', to: '/plugins/marketplace' },
  { id: 'settings', label: '系统设置', description: '偏好、备份、出网配置与关于', to: '/settings' }
]

function makeResult(type, key, agentId, agentName, online, items) {
  return { type, key, agentId, agentName, online, items }
}

const props = defineProps({
  open: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open', 'select'])

const router = useRouter()
const { t } = useI18n()
const { data: agentsData } = useAgents()
const { depth, register, unregister, isTopModal } = useModalStack('global-search')

const quickNavItems = computed(() => [
  ...STATIC_QUICK_NAV_ITEMS,
  { id: 'notifications', label: t('routes.notifications'), description: t('quickNav.notificationsDesc'), to: '/notifications' },
  { id: 'logs', label: t('routes.logs'), description: t('quickNav.logsDesc'), to: '/logs' }
])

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

// Flattened navigable entries in display order — keyboard cursor moves through
// either empty-state quick-nav links or search results.
const flatEntries = computed(() => {
  if (!hasQuery.value) {
    return quickNavItems.value.map((nav) => ({ kind: 'quick-nav', item: nav }))
  }
  return results.value.flatMap((group) =>
    group.items.map((item) => ({ kind: 'result', agentId: group.agentId, item }))
  )
})

const hasListbox = computed(() => !isLoading.value && flatEntries.value.length > 0)

watch(flatEntries, (entries) => {
  activeIndex.value = entries.length ? 0 : -1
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
      } else {
        navigateToItem(entry.agentId, entry.item)
      }
    }
  }
}

function httpBackendUrls(rule) {
  if (Array.isArray(rule?.backends) && rule.backends.length > 0) {
    return rule.backends
      .map((backend) => String(backend?.url || '').trim())
      .filter(Boolean)
  }
  return []
}

function formatHttpBackend(rule) {
  const backends = httpBackendUrls(rule)
  if (backends.length === 0) return '-'
  if (backends.length === 1) return backends[0]
  return `${backends[0]} +${backends.length - 1}`
}

function l4BackendAddresses(rule) {
  if (Array.isArray(rule?.backends) && rule.backends.length > 0) {
    return rule.backends
      .map((backend) => {
        const host = String(backend?.host || '').trim()
        const port = Number(backend?.port)
        return host && Number.isInteger(port) && port > 0 ? `${host}:${port}` : ''
      })
      .filter(Boolean)
  }

  return []
}

function formatL4Backend(rule) {
  const backends = l4BackendAddresses(rule)
  if (backends.length === 0) return '-'
  if (backends.length === 1) return backends[0]
  return `${backends[0]} +${backends.length - 1}`
}

function itemPrimaryText(item) {
  if (item._type === 'agent') return item.name || item.id
  if (item._type === 'service') return item.name || item.entry_url || item.id
  if (item._type === 'plugin') return item.name || item.manifest?.name || item.plugin_id || item.id
  return item.frontend_url || item.domain || item.name || `${item.listen_host || ''}:${item.listen_port}` || `#${item.id}`
}

function itemSecondaryText(item) {
  if (item._type === 'agent') return getAgentEndpointLabel(item)
  if (item._type === 'service') {
    if (item.entry_url && item.backend_url) return `${item.entry_url} → ${item.backend_url}`
    return item.entry_url || item.backend_url || item.summary || item.id || ''
  }
  if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    const version = String(item.version || item.active_version || '').trim()
    const parts = [pluginId, version ? `v${version}` : ''].filter(Boolean)
    return parts.join(' · ') || item.description || ''
  }
  if (item._type === 'rule') return `→ ${formatHttpBackend(item)}`
  if (item._type === 'l4') return `${item.protocol?.toUpperCase() || ''} ${item.listen_host || '*'}:${item.listen_port} → ${formatL4Backend(item)}`
  if (item._type === 'cert') return getCertStatus(item)
  if (item._type === 'relay') return `${item.public_host || item.bind_hosts?.[0] || ''}:${item.public_port || item.listen_port || ''}`
  return ''
}

watch(() => props.open, (isOpen) => {
  if (isOpen) {
    register()
    previousActiveElement = document.activeElement
    activeIndex.value = flatEntries.value.length ? 0 : -1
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
  if (!val?.trim()) {
    searchId.value += 1
    isLoading.value = false
    hasFetchFailures.value = false
    results.value = []
    return
  }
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

async function loadResources(agents, { force = false } = {}) {
  const agentIds = agents.map((a) => a.id)
  const cacheKey = agentIds.map(String).sort().join(',')
  const now = Date.now()
  if (!force && searchCache && searchCache.key === cacheKey && (now - searchCache.fetchedAt) < CACHE_TTL_MS) {
    return { data: searchCache.data, failed: false, fromCache: true }
  }

  const settled = await Promise.allSettled([
    agentIds.length ? api.fetchAllAgentsRules(agentIds) : Promise.resolve([]),
    agentIds.length ? api.fetchAllAgentsL4Rules(agentIds) : Promise.resolve([]),
    agentIds.length ? api.fetchAllAgentsCertificates(agentIds) : Promise.resolve([]),
    agentIds.length ? api.fetchAllAgentsRelayListeners(agentIds) : Promise.resolve([]),
    typeof api.fetchAccessServices === 'function' ? api.fetchAccessServices() : Promise.resolve([]),
    typeof fetchPlugins === 'function' ? fetchPlugins() : Promise.resolve([])
  ])

  const [rulesResults, l4Results, certsResults, relayResults, servicesResults, pluginsResults] = settled.map((entry) =>
    entry.status === 'fulfilled' && Array.isArray(entry.value) ? entry.value : []
  )

  const rulesByAgent = Object.fromEntries(rulesResults.map((r) => [String(r.agentId), r.rules || []]))
  const l4ByAgent = Object.fromEntries(l4Results.map((r) => [String(r.agentId), r.l4Rules || []]))
  const certsByAgent = Object.fromEntries(certsResults.map((r) => [String(r.agentId), r.certificates || []]))
  const relayByAgent = Object.fromEntries(relayResults.map((r) => [String(r.agentId), r.listeners || []]))

  // fetchAllAgents* wrap per-agent requests in Promise.allSettled and omit
  // failed agentId entries instead of rejecting, so verify every requested
  // agent is present across all four per-agent resource maps.
  const hasOwn = (obj, key) => Object.prototype.hasOwnProperty.call(obj, key)
  const hasMissingAgent = agentIds.length > 0 && agentIds.some((id) => {
    const key = String(id)
    return !hasOwn(rulesByAgent, key) || !hasOwn(l4ByAgent, key) || !hasOwn(certsByAgent, key) || !hasOwn(relayByAgent, key)
  })
  const failed = settled.some((entry) => entry.status === 'rejected') || hasMissingAgent

  const data = {
    rulesByAgent,
    l4ByAgent,
    certsByAgent,
    relayByAgent,
    services: servicesResults,
    plugins: pluginsResults
  }

  if (!failed) {
    searchCache = { key: cacheKey, fetchedAt: Date.now(), data }
  } else {
    searchCache = null
  }

  return { data, failed, fromCache: false }
}

async function doSearch(val, { force = false } = {}) {
  const trimmed = String(val || '').trim()
  if (!trimmed) {
    results.value = []
    hasFetchFailures.value = false
    isLoading.value = false
    return
  }

  const currentSearchId = ++searchId.value
  const agents = agentsData.value || []
  const agentIds = agents.map((a) => a.id)
  const cacheKey = agentIds.map(String).sort().join(',')
  const hasWarmCache = !force && searchCache && searchCache.key === cacheKey && (Date.now() - searchCache.fetchedAt) < CACHE_TTL_MS

  if (!hasWarmCache) {
    isLoading.value = true
  }
  hasFetchFailures.value = false

  try {
    const { data, failed } = await loadResources(agents, { force })
    if (currentSearchId !== searchId.value) return
    hasFetchFailures.value = failed

    const { rulesByAgent, l4ByAgent, certsByAgent, relayByAgent, services, plugins } = data
    const q = trimmed.toLowerCase()
    const groupResults = []

    // #id= exact match branch: search across services, plugins, and all agents (including Relay)
    const idQuery = parseIdQuery(trimmed)
    if (idQuery) {
      const targetId = idQuery.id
      const matchedServices = services
        .filter((s) => String(s.id) === targetId)
        .map((s) => ({ ...s, _type: 'service' }))
      if (matchedServices.length) {
        groupResults.push(makeResult('service', '__services', null, '服务', null, matchedServices))
      }

      const matchedPlugins = plugins
        .filter((p) => String(p.plugin_id || p.id) === targetId)
        .map((p) => ({ ...p, id: p.plugin_id || p.id, _type: 'plugin' }))
      if (matchedPlugins.length) {
        groupResults.push(makeResult('plugin', '__plugins', null, '已安装插件', null, matchedPlugins))
      }

      for (const agent of agents) {
        const agentKey = String(agent.id)
        const rules = rulesByAgent[agentKey] || []
        const l4Rules = l4ByAgent[agentKey] || []
        const certs = certsByAgent[agentKey] || []
        const relays = relayByAgent[agentKey] || []
        const matchedRules = rules.filter((r) => String(r.id) === targetId)
          .map((r) => ({ ...r, _type: 'rule' }))
        const matchedL4 = l4Rules.filter((r) => String(r.id) === targetId)
          .map((r) => ({ ...r, _type: 'l4' }))
        const matchedCerts = certs.filter((c) => String(c.id) === targetId)
          .map((c) => ({ ...c, _type: 'cert' }))
        const matchedRelays = relays.filter((r) => String(r.id) === targetId)
          .map((r) => ({ ...r, _type: 'relay' }))

        const items = [...matchedRules, ...matchedL4, ...matchedCerts, ...matchedRelays]
        if (items.length) {
          groupResults.push(makeResult('agent-resources', `agent:${agent.id}`, agent.id, agent.name, agent.status === 'online', items))
        }
      }
      if (currentSearchId === searchId.value) results.value = groupResults
      return
    }

    // Agent results
    const matchedAgents = agents.filter((a) =>
      String(a.name || '').toLowerCase().includes(q) ||
      String(a.agent_url || '').toLowerCase().includes(q) ||
      String(a.ddns_domain || '').toLowerCase().includes(q) ||
      String(a.last_seen_ip || '').toLowerCase().includes(q) ||
      (a.tags || []).some((tag) => String(tag).toLowerCase().includes(q))
    )
    if (matchedAgents.length) {
      groupResults.push(makeResult('agent', '__agents', null, '节点', null, matchedAgents.map((a) => ({ ...a, _type: 'agent' }))))
    }

    // Services results
    const matchedServices = services.filter((s) =>
      String(s.name || '').toLowerCase().includes(q) ||
      String(s.id || '').toLowerCase().includes(q) ||
      String(s.entry_url || '').toLowerCase().includes(q) ||
      String(s.backend_url || '').toLowerCase().includes(q) ||
      String(s.summary || '').toLowerCase().includes(q)
    )
    if (matchedServices.length) {
      groupResults.push(makeResult('service', '__services', null, '服务', null, matchedServices.map((s) => ({ ...s, _type: 'service' }))))
    }

    // Installed Plugins results
    const matchedPlugins = plugins.filter((p) =>
      String(p.plugin_id || p.id || '').toLowerCase().includes(q) ||
      String(p.name || p.manifest?.name || '').toLowerCase().includes(q) ||
      String(p.description || '').toLowerCase().includes(q)
    )
    if (matchedPlugins.length) {
      groupResults.push(
        makeResult(
          'plugin',
          '__plugins',
          null,
          '已安装插件',
          null,
          matchedPlugins.map((p) => ({ ...p, id: p.plugin_id || p.id, _type: 'plugin' }))
        )
      )
    }

    for (const agent of agents) {
      const agentKey = String(agent.id)
      const rules = rulesByAgent[agentKey] || []
      const l4Rules = l4ByAgent[agentKey] || []
      const certs = certsByAgent[agentKey] || []
      const relays = relayByAgent[agentKey] || []

      const matchedRules = rules.filter((r) =>
        r.frontend_url?.toLowerCase().includes(q) ||
        httpBackendUrls(r).some((backend) => backend.toLowerCase().includes(q)) ||
        (r.tags || []).some((tag) => tag.toLowerCase().includes(q))
      )
      const matchedL4 = l4Rules.filter((r) =>
        String(r.protocol || '').toLowerCase().includes(q) ||
        String(r.listen_host || '').toLowerCase().includes(q) ||
        l4BackendAddresses(r).some((backend) => backend.toLowerCase().includes(q)) ||
        String(r.listen_port || '').includes(q) ||
        (r.tags || []).some((tag) => tag.toLowerCase().includes(q))
      )
      const matchedCerts = certs.filter((c) =>
        c.domain?.toLowerCase().includes(q) ||
        (c.tags || []).some((tag) => tag.toLowerCase().includes(q))
      )
      const matchedRelays = relays.filter((r) =>
        String(r.name || '').toLowerCase().includes(q) ||
        String(r.public_host || '').toLowerCase().includes(q) ||
        (r.bind_hosts || []).some((h) => String(h).toLowerCase().includes(q)) ||
        String(r.listen_port || '').includes(q) ||
        (r.tags || []).some((tag) => tag.toLowerCase().includes(q))
      )
      const items = [
        ...matchedRules.map((r) => ({ ...r, _type: 'rule' })),
        ...matchedL4.map((r) => ({ ...r, _type: 'l4' })),
        ...matchedCerts.map((c) => ({ ...c, _type: 'cert' })),
        ...matchedRelays.map((r) => ({ ...r, _type: 'relay' }))
      ]
      if (items.length) {
        groupResults.push(makeResult('agent-resources', `agent:${agent.id}`, agent.id, agent.name, agent.status === 'online', items))
      }
    }
    if (currentSearchId === searchId.value) results.value = groupResults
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

function navigateToResult(group) {
  if (group.type === 'agent') {
    router.push('/agents')
  } else if (group.type === 'service') {
    router.push('/services')
  } else if (group.type === 'plugin') {
    router.push('/plugins')
  } else if (group.agentId) {
    router.push(`/agents/${encodeURIComponent(group.agentId)}`)
  }
  close()
}

function navigateToItem(agentId, item) {
  close()
  if (item._type === 'agent') {
    router.push(`/agents/${encodeURIComponent(item.id)}`)
  } else if (item._type === 'service') {
    router.push({ path: '/services', query: { id: item.id } })
  } else if (item._type === 'plugin') {
    const pluginId = String(item.plugin_id || item.id || '').trim()
    if (pluginId) router.push(`/plugins/${encodeURIComponent(pluginId)}`)
  } else if (item._type === 'rule') {
    router.push({ path: '/rules', query: { agentId, search: `#id=${item.id}` } })
  } else if (item._type === 'l4') {
    router.push({ path: '/l4', query: { agentId, search: `#id=${item.id}` } })
  } else if (item._type === 'cert') {
    router.push({ path: '/certs', query: { agentId, search: `#id=${item.id}` } })
  } else if (item._type === 'relay') {
    router.push({ path: '/relay-listeners', query: { agentId, search: `#id=${item.id}` } })
  }
}

function typeLabel(type) {
  if (type === 'rule') return 'HTTP'
  if (type === 'l4') return 'L4'
  if (type === 'cert') return '证书'
  if (type === 'relay') return 'Relay'
  if (type === 'service') return '服务'
  if (type === 'plugin') return '插件'
  return '节点'
}

function getCertStatus(cert) {
  return cert.status === 'active' ? '生效中' : cert.status === 'pending' ? '待签发' : '未激活'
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
.result-item:hover { background: var(--color-bg-hover); }
.result-item__status { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
.result-item__status.on { background: var(--color-success); }
.result-item__status.off { background: var(--color-text-muted); }
.result-item__type-badge { display: inline-flex; align-items: center; justify-content: center; min-width: 2.75rem; height: 1.375rem; font-size: var(--text-2xs); font-weight: var(--font-semibold); padding: 0 var(--space-1-5); border-radius: var(--radius-xs); flex-shrink: 0; text-transform: uppercase; letter-spacing: 0.03em; }
.result-item__type-badge--rule { background: var(--color-primary-subtle); color: var(--color-primary); }
.result-item__type-badge--l4 { background: var(--color-accent-subtle); color: var(--color-accent); }
.result-item__type-badge--cert { background: var(--color-success-subtle); color: var(--color-success); }
.result-item__type-badge--agent { background: var(--color-badge-agent-bg); color: var(--color-badge-agent-ink); }
.result-item__type-badge--relay { background: var(--color-warning-subtle); color: var(--color-warning); }
.result-item__type-badge--service { background: color-mix(in srgb, var(--color-chart-2) 14%, transparent); color: var(--color-chart-2); }
.result-item__type-badge--plugin { background: color-mix(in srgb, var(--color-chart-6) 14%, transparent); color: var(--color-chart-6); }
.result-item__type-badge--nav { background: var(--color-bg-subtle); color: var(--color-text-secondary); }
.result-item__info { flex: 1; min-width: 0; }
.result-item__url { font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-text-primary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.result-item__backend { font-size: var(--text-xs); color: var(--color-text-tertiary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.global-search-footer { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-2) var(--space-5); border-top: var(--border-width-thin) solid var(--color-border-subtle); color: var(--color-text-secondary); font-size: var(--text-xs); }
.gs-hint { display: inline-flex; align-items: center; gap: var(--space-1); }
.gs-hint kbd { display: inline-flex; align-items: center; justify-content: center; min-width: var(--space-5); padding: var(--space-0-5) var(--space-1-5); border: var(--border-width-thin) solid var(--color-border-default); border-bottom-width: var(--focus-outline-width); border-radius: var(--radius-sm); background: var(--color-bg-subtle); font-family: inherit; font-size: var(--text-xs); color: var(--color-text-secondary); }
@media (max-width: 640px) { .global-search-footer { display: none; } }
.spinner { width: 20px; height: 20px; border: 2px solid var(--color-border-default); border-top-color: var(--color-primary); border-radius: 50%; animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { usePluginUIRoutesLoader } from '../../components/plugins/pluginUIRoutesCache.js'
import { fetchPluginDetail, fetchPlugins } from '../../api/plugins'
import { useI18n } from '../../i18n/index.js'
import { formatVersionTag, publishedEntryHref, publishedEntryLabel } from '../../utils/pluginPresentation'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import FilterToolbar from '../../components/base/FilterToolbar.vue'
import PluginCenterChrome from '../../components/plugins/PluginCenterChrome.vue'
import ResourceList from '../../components/base/ResourceList.vue'
import ResourceRow from '../../components/base/ResourceRow.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import StatusPill from '../../components/base/StatusPill.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import ListMoreMenu from '../../components/common/ListMoreMenu.vue'
import { countPluginNodes, pluginChange, pluginCondition } from '../../components/plugins/pluginAgentStatus.js'
import { usePluginListView } from '../../components/plugins/pluginListView.js'
import { CATALOG_PAGE_SIZE as PAGE_SIZE, useCatalogFilters } from '../../components/plugins/useCatalogFilters.js'
import PluginMark from '../../components/plugins/PluginMark.vue'

const { t } = useI18n()
const rawRoute = useRoute()
const route = rawRoute && rawRoute.query ? rawRoute : reactive({ query: {} })
const router = useRouter()
const { view } = usePluginListView('installed-plugins')
const { actor, refreshActor } = useAccessControl()

const urlRouter = {
  replace: (location) => {
    if (typeof router?.replace === 'function') {
      return router.replace(location)
    }
  }
}

const taskStatusOptions = computed(() => [
  { value: '', label: t('plugins.list.statuses.all') },
  { value: 'undeployed', label: t('plugins.list.statuses.undeployed') },
  { value: 'unpublished', label: t('plugins.list.statuses.unpublished') },
  { value: 'available', label: t('plugins.list.statuses.available') },
  { value: 'disabled', label: t('plugins.list.statuses.disabled') },
  { value: 'abnormal', label: t('plugins.list.statuses.abnormal') },
  { value: 'upgrading', label: t('plugins.detail.taskStates.upgrading') },
  { value: 'pending', label: t('plugins.list.pending') }
])

const { urlFilters, setUrlFilter, page, catalogRef, changePage, paginate } = useCatalogFilters({
  route,
  router: urlRouter,
  schema: {
    q: { key: 'q', type: 'string', baseline: '' },
    sort: { key: 'sort', type: 'enum', values: ['default', 'attention', 'name', 'nodes'], baseline: 'default' },
    scope: { key: 'scope', type: 'enum', values: ['all', 'attention', 'updates'], baseline: 'all' },
    status: {
      key: 'status',
      type: 'enum',
      values: ['undeployed', 'unpublished', 'available', 'disabled', 'abnormal', 'upgrading', 'pending'],
      baseline: ''
    }
  }
})

const searchQuery = computed({
  get: () => urlFilters.q ?? '',
  set: (value) => setUrlFilter('q', value)
})

const taskFilter = computed({
  get: () => urlFilters.status ?? '',
  set: (value) => setUrlFilter('status', value, { immediate: true })
})

const sortOptions = computed(() => [
  { value: 'default', label: t('plugins.marketplace.sorts.default') },
  { value: 'attention', label: t('plugins.list.sortIssues') },
  { value: 'name', label: t('plugins.marketplace.sorts.name') },
  { value: 'nodes', label: t('plugins.list.sortNodes') }
])
const sortBy = computed({
  get: () => urlFilters.sort,
  set: value => setUrlFilter('sort', value, { immediate: true })
})

const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const plugins = ref([])
const uiRoutes = ref([])
const loadPluginUIRoutes = usePluginUIRoutesLoader()
const failedDetails = computed(() => plugins.value.filter(item => item.detail_load_error))
const retrying = ref(false)
const scope = computed(() => urlFilters.scope || 'all')
let loadSequence = 0

function removeChip(key) {
  if (key === 'sort') sortBy.value = 'default'
  else setTaskFilter('')
}

function setTaskFilter(value) {
  taskFilter.value = value
}

function clearFilters() {
  setUrlFilter('q', '')
  setUrlFilter('sort', 'default')
  setUrlFilter('status', '')
  setUrlFilter('scope', 'all', { immediate: true })
}

function hasListSummary(item) {
  return Boolean(item?.summary && typeof item.summary === 'object' && !Array.isArray(item.summary))
}

function normalizeAvailableUpdate(raw) {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null
  const version = String(raw.version || '').trim()
  if (!version) return null
  return {
    version,
    source_id: String(raw.source_id || '').trim(),
    source_kind: String(raw.source_kind || '').trim(),
    digest: String(raw.digest || '').trim()
  }
}

function detailHasHTTPBackend(detail) {
  const pkg = detail?.package
  const providers = pkg?.manifest?.http_backend_providers || pkg?.http_backend_providers
  return Array.isArray(providers) && providers.some((provider) => String(provider?.id || '').trim())
}

function actorIsAdmin() {
  return (actor.value?.permissions || []).includes('*')
}

// Same actor-visible projection as PluginDetailPage: admin keeps all; otherwise
// only entries for remaining instance targets/bindings, or none if no instances remain.
function publishedEntriesOf(detail) {
  const entries = Array.isArray(detail?.published_entries) ? detail.published_entries : []
  if (actorIsAdmin()) return entries
  const instances = detail?.instances || []
  if (!instances.length) return []
  const visibleAgents = new Set()
  for (const instance of instances) {
    for (const target of instance.targets || []) {
      if (target) visibleAgents.add(target)
    }
    for (const binding of instance.bindings || []) {
      if (binding?.target_agent_id) visibleAgents.add(binding.target_agent_id)
    }
  }
  return entries.filter((entry) => visibleAgents.has(entry.agent_id))
}

function normalizeSummaryItem(item) {
  const summary = item.summary || {}
  const pluginID = String(item?.plugin_id || '').trim()
  return {
    plugin_id: pluginID,
    name: String(summary.name || item?.name || pluginID).trim() || pluginID,
    description: sanitizePluginText(summary.description).trim(),
    version: String(item?.active_version || item?.version || '').trim() || '—',
    active_source_id: String(item?.active_source_id || '').trim(),
    active_source_kind: String(item?.active_source_kind || '').trim(),
    current_lifecycle: String(item?.current_lifecycle || '').trim(),
    desired_lifecycle: String(item?.desired_lifecycle || '').trim(),
    pending_operation_id: String(item?.pending_operation_id || '').trim(),
    pending_kind: String(item?.pending_kind || '').trim(),
    has_http_backend: Boolean(summary.has_http_backend),
    ui_route_id: String(summary.ui_route_id || '').trim(),
    instance_count: Number(summary.instance_count) || 0,
    target_agent_count: Number(summary.target_agent_count) || 0,
    abnormal_agent_count: Number(summary.abnormal_agent_count) || 0,
    ready_agent_count: Number.isInteger(summary.ready_agent_count) && summary.ready_agent_count >= 0
      && summary.ready_agent_count <= summary.target_agent_count ? summary.ready_agent_count : null,
    published_entry_count: Number(summary.published_entry_count) || 0,
    accessible_entry_count: Number(summary.accessible_entry_count) || 0,
    first_published_url: String(summary.first_published_url || '').trim(),
    available_update: normalizeAvailableUpdate(summary.available_update || item?.available_update),
    detail_load_error: false
  }
}

function normalizeDetailItem(detail) {
  const plugin = detail?.plugin || {}
  const pluginID = String(plugin.plugin_id || '').trim()
  const pkg = detail?.package || {}
  const manifest = pkg?.manifest || {}
  const instances = Array.isArray(detail?.instances) ? detail.instances : []
  const statuses = Array.isArray(detail?.agent_statuses) ? detail.agent_statuses : []
  const entries = publishedEntriesOf(detail)

  const nodes = countPluginNodes(statuses)
  const targetAgents = new Set(statuses.map(status => String(status?.agent_id || '').trim()).filter(Boolean))
  const anonymousAbnormalCount = nodes.issues.filter(status => !String(status.agent_id || '').trim()).length
  for (const instance of instances) {
    for (const target of instance?.targets || []) {
      const id = String(target || '').trim()
      if (id) targetAgents.add(id)
    }
    for (const binding of instance?.bindings || []) {
      const id = String(binding?.target_agent_id || '').trim()
      if (id) targetAgents.add(id)
    }
  }

  let accessibleCount = 0
  let firstAccessibleURL = ''
  let firstAnyURL = ''
  for (const entry of entries) {
    const url = String(entry?.frontend_url || '').trim()
    if (url && !firstAnyURL) firstAnyURL = url
    if (entry?.enabled && entry?.accessible) {
      accessibleCount += 1
      if (url && !firstAccessibleURL) firstAccessibleURL = url
    }
  }

  return {
    plugin_id: pluginID,
    name: String(manifest.name || pluginID).trim() || pluginID,
    description: sanitizePluginText(manifest.description).trim(),
    version: String(pkg.version || plugin.active_version || plugin.version || '').trim() || '—',
    active_source_id: String(plugin.active_source_id || '').trim(),
    active_source_kind: String(plugin.active_source_kind || '').trim(),
    current_lifecycle: String(plugin.current_lifecycle || '').trim(),
    desired_lifecycle: String(plugin.desired_lifecycle || '').trim(),
    pending_operation_id: String(plugin.pending_operation_id || '').trim(),
    pending_kind: String(plugin.pending_kind || '').trim(),
    has_http_backend: detailHasHTTPBackend(detail),
    ui_route_id: String(manifest.ui_route_id || '').trim(),
    instance_count: instances.length,
    target_agent_count: targetAgents.size,
    abnormal_agent_count: nodes.abnormal + anonymousAbnormalCount,
    ready_agent_count: nodes.total && nodes.total === targetAgents.size ? nodes.ready : null,
    published_entry_count: entries.length,
    accessible_entry_count: accessibleCount,
    first_published_url: firstAccessibleURL || firstAnyURL,
    available_update: normalizeAvailableUpdate(detail?.available_update || plugin?.summary?.available_update),
    detail_load_error: Boolean(detail?.detail_load_error)
  }
}

function changeOf(item) {
  return pluginChange({
    lifecycle: item.current_lifecycle,
    desiredLifecycle: item.desired_lifecycle,
    pendingKind: item.pending_kind,
    pendingOperationId: item.pending_operation_id
  })
}

function isUpgrading(item) {
  return changeOf(item) === 'upgrading'
}

function conditionOf(item) {
  return pluginCondition({
    lifecycle: item.current_lifecycle,
    desiredLifecycle: item.desired_lifecycle,
    nodes: item.target_agent_count,
    abnormalNodes: item.abnormal_agent_count
  })
}

function waitingForNodes(item) {
  return item.ready_agent_count != null && item.ready_agent_count < item.target_agent_count && !item.abnormal_agent_count
}

function entryHref(item) {
  if (!item.has_http_backend || !item.accessible_entry_count || pluginTaskStatus(item) !== 'available') return ''
  return publishedEntryHref(item.first_published_url)
}

function nodeProgressLabel(item) {
  if (item.ready_agent_count == null) return t('plugins.list.targets', { count: item.target_agent_count })
  return t('plugins.rollout.ready', { ready: item.ready_agent_count, total: item.target_agent_count })
}

function pluginTaskStatus(item) {
  if (item.detail_load_error) return 'abnormal'
  const change = changeOf(item)
  if (change) return change
  if (item.instance_count <= 0) return 'undeployed'
  const condition = conditionOf(item)
  if (condition === 'disabled') return 'disabled'
  if (condition) return 'abnormal'
  if (waitingForNodes(item)) return 'pending'
  if (item.has_http_backend && item.published_entry_count <= 0) return 'unpublished'
  if (item.has_http_backend && item.accessible_entry_count <= 0) return 'abnormal'
  return 'available'
}

function taskStatusLabel(status) {
  if (status === 'upgrading') return t('plugins.detail.taskStates.upgrading')
  const hit = taskStatusOptions.value.find((option) => option.value === status)
  return hit ? hit.label : (status || t('plugins.common.unknown'))
}

function taskStatusTone(status) {
  if (status === 'available') return 'success'
  if (status === 'abnormal') return 'danger'
  if (['pending', 'upgrading'].includes(status)) return 'info'
  if (['undeployed', 'unpublished'].includes(status)) return 'warning'
  return 'neutral'
}

// "abnormal" also groups degraded plugins for filtering; the row names them as
// the detail page does.
function itemStatus(item) {
  const status = pluginTaskStatus(item)
  if (status === 'abnormal' && !item.detail_load_error && conditionOf(item) === 'degraded') {
    return { tone: 'warning', label: t('plugins.detail.lifecycle.degraded') }
  }
  if (status === 'pending' && !changeOf(item) && waitingForNodes(item)) {
    return { tone: 'info', label: t('plugins.rollout.pending') }
  }
  if (status === 'available' && item.target_agent_count && item.ready_agent_count == null && !item.accessible_entry_count) {
    return { tone: 'neutral', label: t('plugins.rollout.enabled') }
  }
  return { tone: taskStatusTone(status), label: taskStatusLabel(status) }
}

function quickActionLabel(item) {
  if (item.pending_operation_id || isUpgrading(item)) return t('plugins.detail.pendingProgressTitle')
  if (item.abnormal_agent_count) return t('plugins.rollout.inspect')
  if (pluginTaskStatus(item) === 'pending' && waitingForNodes(item)) return t('plugins.rollout.nodeProgress')
  if (pluginTaskStatus(item) === 'abnormal' && item.published_entry_count && !item.accessible_entry_count) return t('plugins.rollout.needsReview')
  if (!actorIsAdmin() && ['undeployed', 'unpublished'].includes(pluginTaskStatus(item))) return t('plugins.list.quickActions.details')
  switch (pluginTaskStatus(item)) {
    case 'undeployed':
      return t('plugins.list.quickActions.deploy')
    case 'unpublished':
      return t('plugins.list.quickActions.publish')
    case 'abnormal':
      return t('plugins.list.quickActions.inspect')
    default:
      return t('plugins.list.quickActions.details')
  }
}

function availableUpdateHref(item) {
  const update = item?.available_update
  const pluginID = String(item?.plugin_id || '').trim()
  if (!update?.version || !pluginID) return ''
  const base = `/plugins/marketplace/${encodeURIComponent(pluginID)}`
  const sourceID = String(update.source_id || item.active_source_id || '').trim()
  return sourceID ? `${base}?source=${encodeURIComponent(sourceID)}` : base
}

// One line per plugin: what is wrong with it, otherwise what it does.
function itemNote(item) {
  if (item.detail_load_error) return t('plugins.list.nextStep.detailError')
  if (item.instance_count > 0 && item.abnormal_agent_count > 0) {
    return t('plugins.list.abnormalNodes', { count: item.abnormal_agent_count })
  }
  if (pluginTaskStatus(item) === 'abnormal' && item.has_http_backend && item.published_entry_count && !item.accessible_entry_count) {
    return t('plugins.list.entryUnavailable')
  }
  if (item.first_published_url && !publishedEntryHref(item.first_published_url)) return t('plugins.list.missingAddress')
  return ''
}

function nodeStatusLink(item, issues = false) {
  const query = issues ? '?tab=nodes&scope=all&state=issues' : '?tab=nodes&scope=all'
  return '/plugins/' + encodeURIComponent(item.plugin_id) + query
}

function actionHref(item) {
  const href = '/plugins/' + encodeURIComponent(item.plugin_id)
  if (item.pending_operation_id || isUpgrading(item)) return href
  if (item.abnormal_agent_count) return nodeStatusLink(item, true)
  const status = pluginTaskStatus(item)
  if (status === 'pending' && waitingForNodes(item)) return nodeStatusLink(item) + '&state=pending'
  if (!actorIsAdmin()) return href
  if (status === 'undeployed') return href + '?action=deploy'
  if (status === 'unpublished') return href + '?action=publish'
  return href
}

function canUpgrade(item) {
  return Boolean(item.available_update && !item.pending_operation_id && !isUpgrading(item))
}

function needsAttention(item) {
  return ['undeployed', 'unpublished', 'abnormal'].includes(pluginTaskStatus(item))
}

function matchesScope(item) {
  if (scope.value === 'updates') return canUpgrade(item)
  if (scope.value === 'attention') return needsAttention(item)
  return true
}

const searchFilteredPlugins = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return plugins.value
  return plugins.value.filter((item) => {
    const name = item.name.toLowerCase()
    const id = item.plugin_id.toLowerCase()
    const description = item.description.toLowerCase()
    return name.includes(q) || id.includes(q) || description.includes(q)
      || publishedEntryLabel(item.first_published_url).toLowerCase().includes(q)
  })
})

const taskStatusOptionsWithCounts = computed(() => {
  const list = searchFilteredPlugins.value.filter(matchesScope)
  const counts = {
    undeployed: 0,
    unpublished: 0,
    available: 0,
    disabled: 0,
    abnormal: 0,
    upgrading: 0,
    pending: 0
  }
  for (const item of list) {
    const status = pluginTaskStatus(item)
    if (Object.hasOwn(counts, status)) counts[status] += 1
  }
  return taskStatusOptions.value.filter(option =>
    !['upgrading', 'pending'].includes(option.value) || counts[option.value] || taskFilter.value === option.value
  ).map((option) => ({
    ...option,
    count: option.value ? (counts[option.value] || 0) : list.length
  }))
})

const statusMatches = computed(() => searchFilteredPlugins.value.filter((item) =>
  !taskFilter.value || pluginTaskStatus(item) === taskFilter.value
))

// Categories without any plugin are left out; the active one always stays.
const summaryOptions = computed(() => {
  const list = statusMatches.value
  const options = [
    { value: 'attention', label: t('plugins.list.summary.attention'), match: needsAttention },
    { value: 'updates', label: t('plugins.list.summary.updates'), match: canUpgrade }
  ].filter(({ value, match }) => scope.value === value || plugins.value.some(match))
  if (!options.length) return []
  return [
    { value: 'all', label: t('plugins.common.all'), count: list.length },
    ...options.map(({ value, label, match }) => ({ value, label, count: list.filter(match).length }))
  ]
})

const filterChips = computed(() => {
  const chips = []
  if (taskFilter.value) chips.push({ key: 'status', label: t('plugins.list.statusChip', { label: taskStatusLabel(taskFilter.value) }) })
  if (sortBy.value !== 'default') {
    const option = sortOptions.value.find(option => option.value === sortBy.value)
    if (option) chips.push({ key: 'sort', label: t('plugins.list.sortChip', { label: option.label }) })
  }
  return chips
})

const filteredPlugins = computed(() => {
  const items = statusMatches.value.filter(matchesScope)
  const byName = (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true })
  if (sortBy.value === 'name') return items.sort(byName)
  if (sortBy.value === 'nodes') return items.sort((a, b) => b.target_agent_count - a.target_agent_count || byName(a, b))
  if (sortBy.value === 'attention') {
    const rank = item => {
      if (pluginTaskStatus(item) === 'abnormal') return 0
      if (needsAttention(item)) return 1
      return canUpgrade(item) ? 2 : 3
    }
    return items.sort((a, b) => rank(a) - rank(b) || byName(a, b))
  }
  return items
})

const pagedPlugins = paginate(filteredPlugins, () => loading.value || Boolean(error.value))

onMounted(() => {
  void load()
})

onBeforeUnmount(() => {
  loadSequence += 1
})

// Older servers omit the list summary. Failed lookups can be retried in place
// without reloading the catalog or showing data outside the current actor's groups.
async function resolveDetails(items) {
  const results = await Promise.allSettled(items.map(item => fetchPluginDetail(item.plugin_id)))
  return results.map((result, index) => {
    if (result.status === 'rejected') {
      const item = items[index]
      return item.detail_load_error ? item : normalizeDetailItem(fallbackPluginDetail(item))
    }
    const visible = filterPluginDetailForActor(result.value, actor.value)
    return visible ? normalizeDetailItem(visible) : null
  })
}

async function retryDetails() {
  if (loading.value || refreshing.value || retrying.value || !failedDetails.value.length) return
  const seq = loadSequence
  const failed = failedDetails.value
  retrying.value = true
  try {
    const details = await resolveDetails(failed)
    if (seq !== loadSequence) return
    const replacements = new Map(failed.map((item, index) => [item.plugin_id, details[index]]))
    plugins.value = plugins.value.map(item => item.detail_load_error ? replacements.get(item.plugin_id) : item).filter(Boolean)
  } finally {
    if (seq === loadSequence) retrying.value = false
  }
}

async function load({ silent = false } = {}) {
  if (silent && (loading.value || refreshing.value || retrying.value)) return
  const seq = ++loadSequence
  if (silent) {
    refreshing.value = true
  } else {
    loading.value = true
  }
  error.value = ''
  try {
    if (!actor.value) await refreshActor()
    const summaries = await fetchPlugins()
    const legacyIndices = []
    const items = new Array(summaries.length)
    for (let index = 0; index < summaries.length; index += 1) {
      const summary = summaries[index]
      if (hasListSummary(summary)) {
        items[index] = normalizeSummaryItem(summary)
      } else {
        legacyIndices.push(index)
      }
    }
    if (legacyIndices.length) {
      const details = await resolveDetails(legacyIndices.map(index => summaries[index]))
      legacyIndices.forEach((index, offset) => {
        items[index] = details[offset]
      })
    }
    if (seq !== loadSequence) return
    plugins.value = items.filter(Boolean)
    // Shared with the Sidebar's cached query: no duplicate request.
    loadPluginUIRoutes().then((routes) => {
      if (seq === loadSequence) uiRoutes.value = routes
    })
  } catch (cause) {
    if (seq !== loadSequence) return
    const fallback = t('plugins.list.loadErrorDefault')
    error.value = sanitizePluginText(cause?.message || fallback).trim() || fallback
  } finally {
    if (seq === loadSequence) {
      loading.value = false
      refreshing.value = false
    }
  }
}

function refresh() {
  if (loading.value || refreshing.value) return
  void load({ silent: plugins.value.length > 0 })
}

function fallbackPluginDetail(summary) {
  const pluginID = String(summary?.plugin_id || '').trim()
  return {
    detail_load_error: true,
    plugin: { ...summary, plugin_id: pluginID },
    package: {
      version: String(summary?.active_version || summary?.version || '').trim() || '—',
      manifest: { name: String(summary?.name || '').trim() || pluginID }
    },
    instances: [],
    agent_statuses: [],
    published_entries: []
  }
}

function manageHref(item) {
  const pluginID = String(item?.plugin_id || '').trim()
  const routeID = String(item?.ui_route_id || '').trim()
  if (!pluginID && !routeID) return ''
  const routeEntry = uiRoutes.value.find((entry) => {
    const id = String(entry?.id || '').trim()
    return id && ((pluginID && id === pluginID) || (routeID && id === routeID))
  })
  return String(routeEntry?.href || '').trim()
}

function openDetail(item) {
  const id = String(item?.plugin_id || '').trim()
  if (id) router.push(`/plugins/${encodeURIComponent(id)}`)
}
</script>

<template>
  <div class="plugins-page plugin-catalog-page">
    <PluginCenterChrome domain="installed" :title="t('plugins.list.title')">
      <template #actions>
        <BaseButton
          variant="ghost"
          class="catalog-refresh"
          data-test="plugins-refresh"
          :loading="refreshing"
          :disabled="loading || retrying"
          :title="t('plugins.common.refresh')"
          :aria-label="t('plugins.common.refresh')"
          @click="refresh"
        >
          <span v-if="!refreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
    </PluginCenterChrome>

    <div ref="catalogRef" class="catalog-body">
      <FilterToolbar
        v-if="plugins.length"
        class="catalog-tools"
        compact
        :search="searchQuery"
        :search-placeholder="t('plugins.list.searchPlaceholder')"
        :search-label="t('plugins.list.searchAria')"
        :segments="summaryOptions"
        :segment="scope"
        :segment-label="t('plugins.list.summary.aria')"
        :chips="filterChips"
        :filter-title="t('plugins.list.filtersTitle')"
        :filter-count="taskFilter ? 1 : 0"
        @update:search="searchQuery = $event"
        @update:segment="setUrlFilter('scope', $event, { immediate: true })"
        @remove-chip="removeChip"
        @clear-all="clearFilters"
      >
        <template #filters>
          <div class="plugins-filter-group" role="group" :aria-label="t('plugins.list.taskStatusAria')">
            <span class="plugins-filter-group__label">{{ t('plugins.list.statusFilterLabel') }}</span>
            <button
              v-for="option in taskStatusOptionsWithCounts"
              :key="option.value || 'all'"
              type="button"
              class="plugins-filter"
              :aria-pressed="taskFilter === option.value"
              :data-test="`plugins-filter-${option.value || 'all'}`"
              @click="setTaskFilter(option.value)"
            >
              <span class="plugins-filter__label">{{ option.label }}</span>
              <span :data-test="`plugins-filter-count-${option.value || 'all'}`">{{ option.count }}</span>
            </button>
          </div>
        </template>
        <template #more>
          <ListMoreMenu v-model:view="view" v-model:sort="sortBy" :sort-options="sortOptions" />
        </template>
      </FilterToolbar>

      <BaseCallout v-if="!loading && failedDetails.length" tone="warning" compact live>
        {{ t('plugins.list.detailFailureWarning', { count: failedDetails.length }) }}
        <template #actions>
          <BaseButton size="sm" variant="secondary" data-test="plugins-retry-details" :loading="retrying" :disabled="refreshing" @click="retryDetails">
            {{ t('plugins.list.retryUnavailable') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <ErrorState
        v-if="error"
        :compact="Boolean(plugins.length)"
        :title="t('plugins.common.loadFailed')"
        :message="error"
        :retrying="refreshing || loading"
        @retry="refresh"
      />

      <SkeletonList
        v-if="loading"
        :variant="view === 'card' ? 'cards' : 'rows'"
        :count="6"
        :label="t('plugins.list.loading')"
      />
      <EmptyState
        v-else-if="!plugins.length && !error"
        data-test="plugins-empty-onboarding"
        illustration="plugins"
        :title="t('plugins.list.emptyTitle')"
        :description="t('plugins.list.emptyDesc')"
      >
        <template #action>
          <BaseButton variant="primary" to="/plugins/marketplace">{{ t('plugins.list.goMarketplaceInstall') }}</BaseButton>
        </template>
      </EmptyState>

      <EmptyState
        v-else-if="plugins.length && !filteredPlugins.length"
        illustration="search"
        compact
        :title="t('plugins.list.filterEmptyTitle')"
        :description="t('plugins.list.filterEmptyDesc')"
        data-test="plugins-filter-empty"
      >
        <template #action>
          <BaseButton variant="secondary" size="sm" data-test="plugins-clear-filters" @click="clearFilters">
            {{ t('plugins.common.clearFilters') }}
          </BaseButton>
        </template>
      </EmptyState>

      <template v-else-if="filteredPlugins.length">
        <ResourceList
          class="catalog-plugins"
          :class="{ 'catalog-grid plugin-grid': view === 'card' }"
          :flush="view === 'card'"
          :aria-label="t('plugins.list.tableAria')"
          :data-test="view === 'list' ? 'installed-plugins-table' : undefined"
          :aria-busy="refreshing || retrying"
        >
          <ResourceRow
            v-for="item in pagedPlugins"
            :key="item.plugin_id"
            :title="item.name"
            clickable
            tabindex="-1"
            :muted="pluginTaskStatus(item) === 'disabled'"
            :class="{ 'resource-row--published': entryHref(item) }"
            :data-test="view === 'list' ? 'plugin-row' : 'plugin-card'"
            @open="openDetail(item)"
          >
            <template #leading>
              <PluginMark :item="item" />
            </template>
            <template #title>
              <RouterLink
                class="catalog-name"
                :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
                :title="item.name"
                data-testid="resource-row-title"
                :data-test="view === 'card' ? 'plugin-card-title-link' : undefined"
              >{{ item.name }}</RouterLink>
            </template>
            <template v-if="formatVersionTag(item.version) || item.active_source_kind !== 'official' || canUpgrade(item)" #badges>
              <span
                v-if="formatVersionTag(item.version)"
                class="catalog-version"
                data-test="plugin-version"
              >{{ formatVersionTag(item.version) }}</span>
              <span
                v-if="item.active_source_kind !== 'official'"
                class="catalog-mark"
                data-tone="warning"
                data-test="plugin-unofficial-source"
              >{{ t('plugins.common.unofficialSource') }}</span>
              <RouterLink
                v-if="canUpgrade(item)"
                class="catalog-update"
                :to="availableUpdateHref(item)"
                data-test="plugin-available-update"
                @click.stop
              >{{ t('plugins.common.updateTo', { version: formatVersionTag(item.available_update.version) }) }}</RouterLink>
            </template>
            <template v-if="itemNote(item) || item.description" #subtitle>
              <RouterLink
                v-if="itemNote(item)"
                class="catalog-issue"
                :to="item.abnormal_agent_count ? nodeStatusLink(item, true) : actionHref(item)"
                data-test="plugin-item-note"
              >{{ itemNote(item) }}</RouterLink>
              <p v-else class="catalog-description" :title="item.description">{{ item.description }}</p>
            </template>
            <template #meta>
              <p class="catalog-facts">
                <StatusPill
                  :status="itemStatus(item).tone"
                  :label="itemStatus(item).label"
                  size="sm"
                  :data-test="'plugin-task-status-' + pluginTaskStatus(item)"
                />
              </p>
              <div v-if="!item.detail_load_error && (item.target_agent_count || item.published_entry_count)" class="catalog-facts">
                <RouterLink
                  v-if="item.target_agent_count"
                  :to="nodeStatusLink(item)"
                  :aria-label="[nodeProgressLabel(item), t('plugins.list.goToNodes', { name: item.name })].join(' · ')"
                  data-test="plugin-nodes"
                >
                  <span class="i-ph-hard-drives" aria-hidden="true"></span>
                  {{ nodeProgressLabel(item) }}
                </RouterLink>
                <RouterLink
                  v-if="item.published_entry_count"
                  :to="'/plugins/' + encodeURIComponent(item.plugin_id)"
                  :aria-label="[t('plugins.list.routes', { available: item.accessible_entry_count, total: item.published_entry_count }), t('plugins.list.seeEntry', { name: item.name })].join(' · ')"
                  data-test="plugin-endpoints"
                >{{ t('plugins.list.routes', { available: item.accessible_entry_count, total: item.published_entry_count }) }}</RouterLink>
              </div>
            </template>
            <template #actions>
              <a
                v-if="entryHref(item)"
                class="catalog-entry"
                :href="entryHref(item)"
                target="_blank"
                rel="noopener noreferrer"
                data-test="plugin-open-entry"
                :title="publishedEntryLabel(item.first_published_url)"
              >
                <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
                <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
              </a>
              <a v-else-if="manageHref(item) && !['pending', 'upgrading', 'disabled'].includes(pluginTaskStatus(item))" class="btn btn--ghost btn--sm" :href="manageHref(item)" data-test="plugin-open-manage">
                {{ t('plugins.common.openManagePage') }}
              </a>
              <RouterLink
                v-else
                class="btn btn--ghost btn--sm plugin-quick-action"
                :to="actionHref(item)"
                :aria-label="quickActionLabel(item) + ' · ' + item.name"
                data-test="plugin-quick-action"
              >{{ quickActionLabel(item) }}</RouterLink>
            </template>
          </ResourceRow>
        </ResourceList>

        <ListPagination
          v-if="filteredPlugins.length > PAGE_SIZE"
          :page="page"
          :page-size="PAGE_SIZE"
          :total="filteredPlugins.length"
          test-prefix="plugins"
          @update:page="changePage"
        />
      </template>
    </div>
  </div>
</template>

<style scoped src="../../components/plugins/plugin-catalog.css"></style>
<style scoped>
.plugins-filter-group { display: grid; gap: var(--space-1); }
.plugins-filter-group__label { color: var(--color-text-secondary); font-size: var(--text-sm); margin-bottom: var(--space-1); }
.plugins-filter {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-inline: var(--space-3);
  min-height: var(--control-height-md);
  color: var(--color-text-secondary);
  background: none;
  border: none;
  border-radius: var(--radius-md);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.plugins-filter:hover { background: var(--color-bg-hover); }
.plugins-filter[aria-pressed="true"] { background: var(--color-primary-50); color: var(--color-primary); font-weight: var(--font-medium); }
.plugins-filter:focus-visible { outline: 2px solid var(--color-focus-ring); }
.plugin-quick-action {
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  font-weight: var(--font-medium);
}
.plugin-quick-action:hover {
  background: var(--color-bg-subtle);
  border-color: var(--color-primary);
  color: var(--color-primary);
}
.catalog-facts a, .catalog-issue {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  max-width: 100%;
  gap: var(--space-1);
  color: var(--color-text-secondary);
  text-decoration: none;
  overflow-wrap: anywhere;
}
.catalog-issue { color: var(--color-danger-text); white-space: normal; }
.catalog-facts a:hover, .catalog-issue:hover { color: var(--color-primary); text-decoration: underline; }
@media (pointer: coarse) {
  .catalog-facts a { min-height: 1.875rem; }
}
</style>

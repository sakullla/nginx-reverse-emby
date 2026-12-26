<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { usePluginUIRoutesLoader } from '../../components/plugins/pluginUIRoutesCache.js'
import { fetchPluginDetail, fetchPlugins } from '../../api/plugins'
import { useI18n } from '../../i18n/index.js'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import InfoTip from '../../components/base/InfoTip.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import FilterToolbar from '../../components/base/FilterToolbar.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import ResourceList from '../../components/base/ResourceList.vue'
import ResourceRow from '../../components/base/ResourceRow.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import ViewToggle from '../../components/common/ViewToggle.vue'
import { usePluginListView } from '../../components/plugins/pluginListView.js'
import { useListFilterUrl } from '../../composables/useListFilterUrl'
import { pluginVisual } from '../../utils/pluginPresentation.js'

const PAGE_SIZE = 20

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
  { value: 'abnormal', label: t('plugins.list.statuses.abnormal') }
])

const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router: urlRouter,
  schema: {
    q: { key: 'q', type: 'string', baseline: '' },
    scope: { key: 'scope', type: 'enum', values: ['all', 'attention', 'updates'], baseline: 'all' },
    status: {
      key: 'status',
      type: 'enum',
      values: ['undeployed', 'unpublished', 'available', 'disabled', 'abnormal'],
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

const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const plugins = ref([])
const uiRoutes = ref([])
const loadPluginUIRoutes = usePluginUIRoutesLoader()
const detailFailureCount = ref(0)
const scope = computed(() => urlFilters.scope || 'all')
const catalogRef = ref(null)
const page = ref(1)
let loadSequence = 0

function setTaskFilter(value) {
  taskFilter.value = value
}

function clearFilters() {
  setUrlFilter('q', '')
  setUrlFilter('status', '')
  setUrlFilter('scope', 'all', { immediate: true })
  page.value = 1
}

function changePage(value) {
  page.value = value
  catalogRef.value?.scrollIntoView?.({ block: 'start' })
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
    description: String(summary.description || '').trim(),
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

  const targetAgents = new Set()
  const abnormalAgents = new Set()
  let anonymousAbnormalCount = 0
  for (const status of statuses) {
    const agentID = String(status?.agent_id || '').trim()
    const state = String(status?.runtime_state || status?.current_state || '').trim().toLowerCase()
    const isAbnormal = status?.available === false || ['failed', 'degraded', 'crashed'].includes(state)
    if (agentID) {
      targetAgents.add(agentID)
      if (isAbnormal) abnormalAgents.add(agentID)
    } else if (isAbnormal) {
      anonymousAbnormalCount += 1
    }
  }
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
    description: String(manifest.description || '').trim(),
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
    abnormal_agent_count: abnormalAgents.size + anonymousAbnormalCount,
    published_entry_count: entries.length,
    accessible_entry_count: accessibleCount,
    first_published_url: firstAccessibleURL || firstAnyURL,
    available_update: normalizeAvailableUpdate(detail?.available_update || plugin?.summary?.available_update),
    detail_load_error: Boolean(detail?.detail_load_error)
  }
}

function isUpgrading(item) {
  if (item.current_lifecycle === 'upgrading') return true
  return item.pending_kind === 'upgrade' && Boolean(item.pending_operation_id)
}

function isDisabled(item) {
  if (isUpgrading(item) || item.current_lifecycle === 'degraded') return false
  return item.current_lifecycle === 'disabled' || item.desired_lifecycle === 'disabled'
}

function pluginTaskStatus(item) {
  if (item.detail_load_error) return 'abnormal'
  if (isUpgrading(item)) return 'upgrading'
  if (item.instance_count <= 0) return 'undeployed'
  if (isDisabled(item)) return 'disabled'
  // Pending publish only applies when the installed package declares an HTTP backend.
  if (item.has_http_backend && item.published_entry_count <= 0) return 'unpublished'
  if (
    (item.has_http_backend && item.published_entry_count > 0 && item.accessible_entry_count <= 0)
    || item.abnormal_agent_count > 0
    || item.current_lifecycle === 'degraded'
  ) {
    return 'abnormal'
  }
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
  if (status === 'unpublished') return 'warning'
  return 'neutral'
}

function sourceLabel(item) {
  return item.active_source_kind === 'official'
    ? t('plugins.common.officialSource')
    : t('plugins.common.unofficialSource')
}

function publishedEntryHref(rawURL) {
  const raw = String(rawURL || '').trim()
  if (!raw) return ''
  return /^https?:\/\//i.test(raw) ? raw : `https://${raw}`
}

function publishedEntryLabel(rawURL) {
  const href = publishedEntryHref(rawURL)
  if (!href) return ''
  try {
    const parsed = new URL(href)
    return parsed.host || href.replace(/^https?:\/\//i, '')
  } catch {
    return href.replace(/^https?:\/\//i, '')
  }
}

function formatVersionTag(version) {
  const text = String(version || '').trim()
  if (!text) return ''
  return /^v/i.test(text) ? text : `v${text}`
}

function displayVersion(version) {
  const text = String(version || '').trim()
  if (!text || text === '—') return '—'
  return formatVersionTag(text)
}

function quickActionLabel(item) {
  if (item.pending_operation_id || isUpgrading(item)) return t('plugins.detail.pendingProgressTitle')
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

function opsSummary(item) {
  if (item.detail_load_error || item.instance_count <= 0) return null
  const parts = []
  if (item.target_agent_count > 0) {
    parts.push(t('plugins.list.opsNodes', { count: item.target_agent_count }))
  } else {
    parts.push(t('plugins.list.opsInstances', { count: item.instance_count }))
  }
  if (item.abnormal_agent_count > 0) {
    parts.push(t('plugins.list.opsAbnormal', { count: item.abnormal_agent_count }))
  }
  return {
    text: parts.join(' · '),
    hasAbnormal: item.abnormal_agent_count > 0
  }
}

function actionHref(item) {
  const href = '/plugins/' + encodeURIComponent(item.plugin_id)
  if (!actorIsAdmin() || item.pending_operation_id || isUpgrading(item)) return href
  const status = pluginTaskStatus(item)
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
    abnormal: 0
  }
  for (const item of list) {
    const status = pluginTaskStatus(item)
    if (Object.hasOwn(counts, status)) counts[status] += 1
  }
  return taskStatusOptions.value.map((option) => ({
    ...option,
    count: option.value ? (counts[option.value] || 0) : list.length
  }))
})

const statusMatches = computed(() => searchFilteredPlugins.value.filter((item) =>
  !taskFilter.value || pluginTaskStatus(item) === taskFilter.value
))

const summaryOptions = computed(() => {
  const list = statusMatches.value
  return [
    { value: 'all', label: t('plugins.common.all'), count: list.length },
    { value: 'attention', label: t('plugins.list.summary.attention'), count: list.filter(needsAttention).length },
    { value: 'updates', label: t('plugins.list.summary.updates'), count: list.filter(canUpgrade).length }
  ]
})

const filterChips = computed(() => taskFilter.value
  ? [{ key: 'status', label: t('plugins.list.statusChip', { label: taskStatusLabel(taskFilter.value) }) }]
  : []
)

const filteredPlugins = computed(() => statusMatches.value.filter(matchesScope))

const pagedPlugins = computed(() => {
  const start = (page.value - 1) * PAGE_SIZE
  return filteredPlugins.value.slice(start, start + PAGE_SIZE)
})

watch([searchQuery, taskFilter, scope], () => {
  page.value = 1
})

watch(() => filteredPlugins.value.length, (total) => {
  const maxPage = Math.max(1, Math.ceil(total / PAGE_SIZE))
  if (page.value > maxPage) page.value = maxPage
})

onMounted(() => {
  void load()
})

async function load({ silent = false } = {}) {
  if (silent && (loading.value || refreshing.value)) return
  const seq = ++loadSequence
  if (silent) {
    refreshing.value = true
  } else {
    loading.value = true
  }
  error.value = ''
  let failures = 0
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
      const details = await Promise.allSettled(
        legacyIndices.map((index) => fetchPluginDetail(summaries[index].plugin_id))
      )
      details.forEach((result, offset) => {
        const index = legacyIndices[offset]
        if (result.status === 'fulfilled') {
          const visible = filterPluginDetailForActor(result.value, actor.value)
          items[index] = visible ? normalizeDetailItem(visible) : null
        } else {
          failures += 1
          items[index] = normalizeDetailItem(fallbackPluginDetail(summaries[index]))
        }
      })
    }
    if (seq !== loadSequence) return
    plugins.value = items.filter(Boolean)
    detailFailureCount.value = failures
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
    <PageHeader :title="t('plugins.list.title')" compact inline-actions>
      <template #badge>
        <InfoTip :label="t('plugins.list.title')" :content="t('plugins.list.subtitle')" />
      </template>
      <template #actions>
        <BaseButton
          variant="ghost"
          class="catalog-refresh"
          data-test="plugins-refresh"
          :loading="refreshing"
          :disabled="loading"
          :title="t('plugins.common.refresh')"
          :aria-label="t('plugins.common.refresh')"
          @click="refresh"
        >
          <span v-if="!refreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton
          variant="primary"
          class="catalog-primary"
          to="/plugins/marketplace"
          data-test="plugins-open-marketplace"
          :title="t('plugins.list.openMarketplace')"
          :aria-label="t('plugins.list.openMarketplace')"
        >
          <span class="i-ph-storefront" aria-hidden="true"></span>
          <span class="catalog-action-text">{{ t('plugins.marketplace.title') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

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
        @update:search="searchQuery = $event"
        @update:segment="setUrlFilter('scope', $event, { immediate: true })"
        @remove-chip="setTaskFilter('')"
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
        <template #actions>
          <ViewToggle v-model:view="view" />
        </template>
      </FilterToolbar>

      <BaseCallout v-if="!loading && detailFailureCount" tone="warning" compact live>
        {{ t('plugins.list.detailFailureWarning', { count: detailFailureCount }) }}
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
          :aria-busy="refreshing"
        >
          <ResourceRow
            v-for="item in pagedPlugins"
            :key="item.plugin_id"
            :title="item.name"
            clickable
            tabindex="-1"
            :muted="pluginTaskStatus(item) === 'disabled'"
            :data-test="view === 'list' ? 'plugin-row' : 'plugin-card'"
            @open="openDetail(item)"
          >
            <template #leading>
              <span class="catalog-icon" :class="pluginVisual(item).icon" :data-tone="pluginVisual(item).tone"></span>
            </template>
            <template #title>
              <RouterLink
                class="catalog-name"
                :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
                :title="item.name"
                data-testid="resource-row-title"
                :data-test="view === 'card' ? 'plugin-card-title-link' : undefined"
              >{{ item.name }}</RouterLink>
              <span class="plugin-row__version">{{ displayVersion(item.version) }}</span>
            </template>
            <template #subtitle>
              <div class="catalog-facts">
                <span
                  :data-tone="taskStatusTone(pluginTaskStatus(item))"
                  :data-test="`plugin-task-status-${pluginTaskStatus(item)}`"
                >{{ taskStatusLabel(pluginTaskStatus(item)) }}</span>
                <span
                  v-if="opsSummary(item)"
                  :data-tone="opsSummary(item).hasAbnormal ? 'danger' : undefined"
                  data-test="plugin-ops-summary"
                >{{ opsSummary(item).text }}</span>
                <span :data-tone="item.active_source_kind === 'official' ? undefined : 'warning'">{{ sourceLabel(item) }}</span>
              </div>
              <p v-if="item.detail_load_error" class="catalog-description">{{ t('plugins.list.nextStep.detailError') }}</p>
              <p v-else-if="view === 'card' && item.description" class="catalog-description">{{ item.description }}</p>
            </template>
            <template v-if="canUpgrade(item)" #meta>
              <RouterLink
                class="catalog-update"
                :to="availableUpdateHref(item)"
                data-test="plugin-available-update"
                @click.stop
              >{{ t('plugins.common.updateTo', { version: formatVersionTag(item.available_update.version) }) }}</RouterLink>
            </template>
            <template #actions>
              <a
                v-if="item.first_published_url"
                class="catalog-entry"
                :href="publishedEntryHref(item.first_published_url)"
                target="_blank"
                rel="noopener noreferrer"
                data-test="plugin-open-entry"
                :title="publishedEntryHref(item.first_published_url)"
              >
                <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
                <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
              </a>
              <a v-else-if="manageHref(item)" class="btn btn--ghost btn--sm" :href="manageHref(item)" data-test="plugin-open-manage">
                {{ t('plugins.common.openManagePage') }}
              </a>
              <RouterLink
                v-else
                class="btn btn--ghost btn--sm plugin-quick-action"
                :to="actionHref(item)"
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
.plugin-row__version {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  max-width: 42%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-quick-action { color: var(--color-primary); }
.catalog-plugins:not(.catalog-grid) :deep(.resource-row__actions) { min-width: min(8rem, 24cqi); }
@container plugin-page (max-width: 40rem) {
  .catalog-plugins:not(.catalog-grid) :deep(.resource-row__actions) { min-width: 0; }
}
</style>

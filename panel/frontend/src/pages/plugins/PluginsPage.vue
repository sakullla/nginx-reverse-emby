<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { usePluginUIRoutesLoader } from '../../components/plugins/pluginUIRoutesCache.js'
import { fetchPluginDetail, fetchPlugins } from '../../api/plugins'
import { useI18n } from '../../i18n/index.js'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import BaseListCard from '../../components/base/BaseListCard.vue'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import BeginnerTip from '../../components/base/BeginnerTip.vue'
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
const updatesOnly = ref(false)
const page = ref(1)
let loadSequence = 0

function setTaskFilter(value) {
  setUrlFilter('status', String(value ?? ''), { immediate: true })
}

function toggleUpdatesOnly(nextValue) {
  updatesOnly.value = typeof nextValue === 'boolean' ? nextValue : !updatesOnly.value
  page.value = 1
}

function removeFilterChip(key) {
  if (key === 'updates') {
    updatesOnly.value = false
    return
  }
  setTaskFilter('')
}

function clearFilters() {
  setUrlFilter('q', '', { immediate: true })
  setUrlFilter('status', '', { immediate: true })
  updatesOnly.value = false
  page.value = 1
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

function nextStepLabel(item) {
  if (item.detail_load_error) return t('plugins.list.nextStep.detailError')
  const entry = item.first_published_url
  switch (pluginTaskStatus(item)) {
    case 'undeployed':
      return t('plugins.list.nextStep.undeployed')
    case 'unpublished':
      return t('plugins.list.nextStep.unpublished')
    case 'disabled':
      return t('plugins.list.nextStep.disabled')
    case 'abnormal':
      return entry ? t('plugins.list.nextStep.abnormalPublished') : t('plugins.list.nextStep.abnormalOther')
    default:
      if (entry) return t('plugins.list.nextStep.accessible')
      return item.has_http_backend ? t('plugins.list.nextStep.availableHttp') : t('plugins.list.nextStep.availableOther')
  }
}

const searchFilteredPlugins = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return plugins.value
  return plugins.value.filter((item) => {
    const name = item.name.toLowerCase()
    const id = item.plugin_id.toLowerCase()
    const description = item.description.toLowerCase()
    return name.includes(q) || id.includes(q) || description.includes(q)
  })
})

const taskStatusOptionsWithCounts = computed(() => {
  const list = searchFilteredPlugins.value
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

const overviewStats = computed(() => {
  let available = 0
  let undeployed = 0
  let unpublished = 0
  let abnormal = 0
  let updates = 0
  for (const item of plugins.value) {
    const status = pluginTaskStatus(item)
    if (status === 'available') available += 1
    else if (status === 'undeployed') undeployed += 1
    else if (status === 'unpublished') unpublished += 1
    else if (status === 'abnormal') abnormal += 1
    if (item.available_update) updates += 1
  }
  return {
    total: plugins.value.length,
    available,
    attention: undeployed + unpublished + abnormal,
    attentionTarget: abnormal > 0 ? 'abnormal' : (unpublished > 0 ? 'unpublished' : 'undeployed'),
    updates
  }
})

function focusAttentionStatus() {
  if (!overviewStats.value.attention) return
  updatesOnly.value = false
  const target = overviewStats.value.attentionTarget
  setTaskFilter(taskFilter.value === target ? '' : target)
}

const filterChips = computed(() => {
  const chips = []
  const status = taskFilter.value
  if (status) {
    chips.push({ key: 'status', label: t('plugins.list.statusChip', { label: taskStatusLabel(status) }) })
  }
  if (updatesOnly.value) {
    chips.push({ key: 'updates', label: t('plugins.list.updatesChip') })
  }
  return chips
})

const filteredPlugins = computed(() => {
  const task = taskFilter.value
  return searchFilteredPlugins.value.filter((item) => {
    if (task && pluginTaskStatus(item) !== task) return false
    if (updatesOnly.value && !item.available_update) return false
    return true
  })
})

const pagedPlugins = computed(() => {
  const start = (page.value - 1) * PAGE_SIZE
  return filteredPlugins.value.slice(start, start + PAGE_SIZE)
})

watch([searchQuery, taskFilter, updatesOnly], () => {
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
  detailFailureCount.value = 0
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
          detailFailureCount.value += 1
          items[index] = normalizeDetailItem(fallbackPluginDetail(summaries[index]))
        }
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
  void load({ silent: plugins.value.length > 0 && !error.value })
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
  <div class="plugins-page">
    <PageHeader :title="t('plugins.list.title')" :description="t('plugins.list.subtitle')">
      <template #actions>
        <BaseButton
          variant="secondary"
          data-test="plugins-refresh"
          :loading="refreshing"
          :disabled="loading || refreshing"
          @click="refresh"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
          <span>{{ t('plugins.common.refresh') }}</span>
        </BaseButton>
        <BaseButton variant="primary" to="/plugins/marketplace" data-test="plugins-open-marketplace">
          <span class="i-ph-storefront" aria-hidden="true"></span>
          <span>{{ t('plugins.list.openMarketplace') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <BeginnerTip
      v-if="!loading && !error"
      :title="t('plugins.list.beginnerTip.title')"
      :description="t('plugins.list.beginnerTip.desc')"
      :badge="true"
      icon="i-ph-puzzle-piece"
      tone="accent"
      compact
      dismissible
      storage-key="nre:tip:plugins"
    />

    <section
      v-if="!loading && !error && plugins.length"
      class="plugins-summary"
      :aria-label="t('plugins.list.summary.aria')"
      data-test="plugins-summary-bar"
    >
      <button
        type="button"
        class="plugins-summary__item"
        :class="{ 'is-active': !taskFilter && !updatesOnly }"
        data-test="plugins-summary-total"
        @click="clearFilters"
      >
        <span class="plugins-summary__label">{{ t('plugins.list.summary.total') }}</span>
        <strong class="plugins-summary__value">{{ overviewStats.total }}</strong>
      </button>
      <button
        type="button"
        class="plugins-summary__item plugins-summary__item--success"
        :class="{ 'is-active': taskFilter === 'available' && !updatesOnly }"
        data-test="plugins-summary-available"
        @click="updatesOnly = false; setTaskFilter(taskFilter === 'available' ? '' : 'available')"
      >
        <span class="plugins-summary__label">{{ t('plugins.list.summary.available') }}</span>
        <strong class="plugins-summary__value">{{ overviewStats.available }}</strong>
      </button>
      <button
        type="button"
        class="plugins-summary__item plugins-summary__item--attention"
        :class="{
          'is-active': ['abnormal', 'unpublished', 'undeployed'].includes(taskFilter) && !updatesOnly,
          'is-muted': overviewStats.attention === 0
        }"
        :disabled="overviewStats.attention === 0"
        data-test="plugins-summary-attention"
        @click="focusAttentionStatus"
      >
        <span class="plugins-summary__label">{{ t('plugins.list.summary.attention') }}</span>
        <strong class="plugins-summary__value">{{ overviewStats.attention }}</strong>
      </button>
      <button
        type="button"
        class="plugins-summary__item plugins-summary__item--warning"
        :class="{ 'is-active': updatesOnly, 'is-muted': overviewStats.updates === 0 }"
        :disabled="overviewStats.updates === 0"
        data-test="plugins-summary-updates"
        @click="toggleUpdatesOnly()"
      >
        <span class="plugins-summary__label">{{ t('plugins.list.summary.updates') }}</span>
        <strong class="plugins-summary__value">{{ overviewStats.updates }}</strong>
      </button>
    </section>

    <BaseCallout
      v-if="!loading && !error && overviewStats.updates > 0 && !updatesOnly"
      tone="warning"
      compact
      class="plugins-updates-banner"
      data-test="plugins-updates-banner"
    >
      {{ t('plugins.list.summary.updateBanner', { count: overviewStats.updates }) }}
      <template #actions>
        <BaseButton
          variant="secondary"
          size="sm"
          data-test="plugins-filter-updates-btn"
          @click="toggleUpdatesOnly(true)"
        >
          {{ t('plugins.list.summary.filterUpdates') }}
        </BaseButton>
        <BaseButton
          variant="ghost"
          size="sm"
          to="/plugins/marketplace?status=updates"
          data-test="plugins-open-marketplace-updates"
        >
          {{ t('plugins.list.summary.openUpdatesInMarket') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <FilterToolbar
      v-if="plugins.length"
      class="plugins-toolbar"
      :search="searchQuery"
      :search-placeholder="t('plugins.list.searchPlaceholder')"
      :search-label="t('plugins.list.searchAria')"
      :chips="filterChips"
      :filter-title="t('plugins.list.filtersTitle')"
      @update:search="searchQuery = $event"
      @remove-chip="removeFilterChip"
      @clear-all="clearFilters"
    >
      <template #filters>
        <div class="plugins-filter-group" role="group" :aria-label="t('plugins.list.taskStatusAria')">
          <span class="plugins-filter-group__label">{{ t('plugins.list.statusFilterLabel') }}</span>
          <div class="plugins-filters">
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
              <span
                class="plugins-filter__count"
                :data-test="`plugins-filter-count-${option.value || 'all'}`"
              >{{ option.count }}</span>
            </button>
          </div>
        </div>
      </template>
      <template #actions>
        <ViewToggle v-model:view="view" />
      </template>
    </FilterToolbar>

    <BaseCallout
      v-if="!loading && detailFailureCount"
      tone="warning"
      compact
      live
      class="plugins-page__warning"
    >
      {{ t('plugins.list.detailFailureWarning', { count: detailFailureCount }) }}
    </BaseCallout>

    <SkeletonList
      v-if="loading"
      :variant="view === 'card' ? 'cards' : 'rows'"
      :count="6"
      :label="t('plugins.list.loading')"
    />

    <ErrorState
      v-else-if="error"
      :title="t('plugins.common.loadFailed')"
      :message="t('plugins.list.loadErrorHint', { error })"
      @retry="load()"
    >
      <template #action>
        <div class="plugins-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load()">{{ t('plugins.common.retry') }}</BaseButton>
          <BaseButton variant="secondary" size="sm" to="/plugins/marketplace">{{ t('plugins.list.goMarketplace') }}</BaseButton>
        </div>
      </template>
    </ErrorState>

    <div v-else-if="!plugins.length" class="plugins-empty-onboarding" data-test="plugins-empty-onboarding">
      <EmptyState
        illustration="plugins"
        :title="t('plugins.list.emptyTitle')"
        :description="t('plugins.list.emptyDesc')"
      >
        <template #action>
          <BaseButton variant="primary" to="/plugins/marketplace">
            <span class="i-ph-storefront" aria-hidden="true"></span>
            <span>{{ t('plugins.list.goMarketplaceInstall') }}</span>
          </BaseButton>
        </template>
      </EmptyState>

      <div class="plugins-unlock">
        <p class="plugins-unlock__title">{{ t('plugins.list.emptyUnlockTitle') }}</p>
        <div class="plugins-unlock__grid">
          <RouterLink to="/plugins/marketplace?category=security" class="plugins-unlock__card">
            <span class="plugins-unlock__icon plugins-unlock__icon--warning" aria-hidden="true">
              <span class="i-ph-shield-check"></span>
            </span>
            <strong class="plugins-unlock__name">{{ t('plugins.list.emptyUnlock.securityTitle') }}</strong>
            <p class="plugins-unlock__desc">{{ t('plugins.list.emptyUnlock.securityDesc') }}</p>
          </RouterLink>
          <RouterLink to="/plugins/marketplace?category=other" class="plugins-unlock__card">
            <span class="plugins-unlock__icon plugins-unlock__icon--info" aria-hidden="true">
              <span class="i-ph-globe-hemisphere-west"></span>
            </span>
            <strong class="plugins-unlock__name">{{ t('plugins.list.emptyUnlock.dnsTitle') }}</strong>
            <p class="plugins-unlock__desc">{{ t('plugins.list.emptyUnlock.dnsDesc') }}</p>
          </RouterLink>
          <RouterLink to="/plugins/marketplace" class="plugins-unlock__card">
            <span class="plugins-unlock__icon plugins-unlock__icon--primary" aria-hidden="true">
              <span class="i-ph-sparkle"></span>
            </span>
            <strong class="plugins-unlock__name">{{ t('plugins.list.emptyUnlock.edgeTitle') }}</strong>
            <p class="plugins-unlock__desc">{{ t('plugins.list.emptyUnlock.edgeDesc') }}</p>
          </RouterLink>
        </div>
      </div>
    </div>

    <EmptyState
      v-else-if="!filteredPlugins.length"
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

    <template v-else>
      <ResourceList
        v-if="view === 'list'"
        class="plugin-rows"
        :aria-label="t('plugins.list.tableAria')"
        data-test="installed-plugins-table"
      >
        <ResourceRow
          v-for="item in pagedPlugins"
          :key="item.plugin_id"
          :title="item.name"
          :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
          clickable
          tabindex="-1"
          :muted="pluginTaskStatus(item) === 'disabled'"
          data-test="plugin-row"
          @open="openDetail(item)"
        >
          <template #leading>
            <span
              class="plugin-leading-icon"
              :class="`plugin-leading-icon--${pluginVisual(item).tone}`"
              aria-hidden="true"
            >
              <span :class="pluginVisual(item).icon"></span>
            </span>
          </template>
          <template #badges>
            <BaseBadge
              :tone="taskStatusTone(pluginTaskStatus(item))"
              :data-test="`plugin-task-status-${pluginTaskStatus(item)}`"
              size="sm"
              dot
            >
              {{ taskStatusLabel(pluginTaskStatus(item)) }}
            </BaseBadge>
          </template>
          <template #subtitle>
            <span class="plugin-row__next">{{ nextStepLabel(item) }}</span>
            <span
              v-if="opsSummary(item)"
              class="plugin-row__ops"
              :class="{ 'plugin-row__ops--abnormal': opsSummary(item).hasAbnormal }"
              data-test="plugin-ops-summary"
            >{{ opsSummary(item).text }}</span>
          </template>
          <template #meta>
            <span class="plugin-row__version">{{ displayVersion(item.version) }}</span>
            <RouterLink
              v-if="item.available_update"
              class="plugin-update-link"
              :to="availableUpdateHref(item)"
              data-test="plugin-available-update"
            >
              {{ t('plugins.common.updateTo', { version: formatVersionTag(item.available_update.version) }) }}
            </RouterLink>
            <BaseBadge :tone="item.active_source_kind === 'official' ? 'success' : 'warning'" size="sm">
              {{ sourceLabel(item) }}
            </BaseBadge>
          </template>
          <template #actions>
            <a
              v-if="item.first_published_url"
              class="plugin-entry-link"
              :href="publishedEntryHref(item.first_published_url)"
              target="_blank"
              rel="noopener noreferrer"
              data-test="plugin-open-entry"
              :title="publishedEntryHref(item.first_published_url)"
            >
              <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </a>
            <a
              v-else-if="manageHref(item)"
              class="btn btn--ghost btn--sm"
              :href="manageHref(item)"
              data-test="plugin-open-manage"
            >{{ t('plugins.common.openManagePage') }}</a>
            <RouterLink
              v-else
              class="btn btn--ghost btn--sm plugin-quick-action"
              :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
              data-test="plugin-quick-action"
              @click.stop
            >{{ quickActionLabel(item) }}</RouterLink>
          </template>
        </ResourceRow>
      </ResourceList>

      <section v-else class="plugin-grid" :aria-label="t('plugins.list.tableAria')">
        <BaseListCard
          v-for="item in pagedPlugins"
          :key="item.plugin_id"
          class="plugin-card"
          data-test="plugin-card"
          :status="taskStatusTone(pluginTaskStatus(item))"
          :disabled="pluginTaskStatus(item) === 'disabled'"
          :clickable="true"
          @click="openDetail(item)"
        >
          <template #header-left>
            <span
              class="plugin-leading-icon plugin-leading-icon--card"
              :class="`plugin-leading-icon--${pluginVisual(item).tone}`"
              aria-hidden="true"
            >
              <span :class="pluginVisual(item).icon"></span>
            </span>
            <RouterLink
              :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
              class="plugin-card__name"
              data-test="plugin-card-title-link"
              @click.stop
            >
              {{ item.name }}
            </RouterLink>
            <BaseBadge
              :tone="taskStatusTone(pluginTaskStatus(item))"
              :data-test="`plugin-task-status-${pluginTaskStatus(item)}`"
              size="sm"
              dot
            >
              {{ taskStatusLabel(pluginTaskStatus(item)) }}
            </BaseBadge>
          </template>
          <template #header-right>
            <span class="plugin-row__version">{{ displayVersion(item.version) }}</span>
          </template>
          <p class="plugin-card__meta">{{ nextStepLabel(item) }}</p>
          <div v-if="opsSummary(item) || item.available_update" class="plugin-card__summary-row">
            <span
              v-if="opsSummary(item)"
              class="plugin-row__ops"
              :class="{ 'plugin-row__ops--abnormal': opsSummary(item).hasAbnormal }"
              data-test="plugin-ops-summary"
            >
              {{ opsSummary(item).text }}
            </span>
            <RouterLink
              v-if="item.available_update"
              class="plugin-update-link"
              :to="availableUpdateHref(item)"
              data-test="plugin-available-update"
              @click.stop
              @keydown.enter.stop
              @keydown.space.stop
            >
              {{ t('plugins.common.updateTo', { version: formatVersionTag(item.available_update.version) }) }}
            </RouterLink>
          </div>
          <template #footer>
            <BaseBadge :tone="item.active_source_kind === 'official' ? 'success' : 'warning'" size="sm">
              {{ sourceLabel(item) }}
            </BaseBadge>
            <a
              v-if="item.first_published_url"
              class="plugin-entry-link plugin-card__end"
              :href="publishedEntryHref(item.first_published_url)"
              target="_blank"
              rel="noopener noreferrer"
              data-test="plugin-open-entry"
              :title="publishedEntryHref(item.first_published_url)"
              @click.stop
            >
              <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </a>
            <a
              v-else-if="manageHref(item)"
              class="btn btn--ghost btn--sm plugin-card__end"
              :href="manageHref(item)"
              data-test="plugin-open-manage"
              @click.stop
            >{{ t('plugins.common.openManagePage') }}</a>
            <RouterLink
              v-else
              class="btn btn--ghost btn--sm plugin-quick-action plugin-card__end"
              :to="`/plugins/${encodeURIComponent(item.plugin_id)}`"
              data-test="plugin-quick-action"
              @click.stop
            >{{ quickActionLabel(item) }}</RouterLink>
          </template>
        </BaseListCard>
      </section>

      <ListPagination
        v-model:page="page"
        :page-size="PAGE_SIZE"
        :total="filteredPlugins.length"
      />
    </template>
  </div>
</template>

<style scoped>
.plugins-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugins-page :deep(.page-header) {
  margin-bottom: 0;
}

.plugins-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.plugins-summary__item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-primary);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.plugins-summary__item:hover:not(:disabled) {
  border-color: var(--color-border-default);
  background: var(--color-bg-hover);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.plugins-summary__item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.plugins-summary__item.is-active {
  border-color: color-mix(in srgb, var(--color-primary) 45%, transparent);
  background: var(--color-primary-50);
}

.plugins-summary__item.is-muted,
.plugins-summary__item:disabled {
  opacity: 0.62;
  cursor: default;
}

.plugins-summary__label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.plugins-summary__value {
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.1;
}

.plugins-summary__item--success .plugins-summary__value {
  color: var(--color-success-text, var(--color-success));
}

.plugins-summary__item--attention:not(.is-muted) .plugins-summary__value {
  color: var(--color-danger-text, var(--color-danger));
}

.plugins-summary__item--warning:not(.is-muted) .plugins-summary__value {
  color: var(--color-warning-text, var(--color-warning));
}

.plugins-updates-banner {
  margin: 0;
}

.plugin-leading-icon {
  display: inline-grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 1.05rem;
}

.plugin-leading-icon--card {
  width: 1.85rem;
  height: 1.85rem;
  font-size: 1rem;
}

.plugin-leading-icon--warning {
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
}

.plugin-leading-icon--success {
  background: var(--color-success-50, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.plugin-leading-icon--info {
  background: color-mix(in srgb, var(--color-info, var(--color-primary)) 12%, transparent);
  color: var(--color-info, var(--color-primary));
}

.plugin-quick-action {
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.plugin-quick-action:hover {
  color: var(--color-primary);
}

.plugins-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.plugins-empty-onboarding {
  display: grid;
  gap: var(--space-5);
}

.plugins-unlock {
  display: grid;
  gap: var(--space-3);
}

.plugins-unlock__title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  text-align: center;
}

.plugins-unlock__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.plugins-unlock__card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  color: inherit;
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.plugins-unlock__card:hover {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.plugins-unlock__card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.plugins-unlock__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-lg);
  font-size: 1.125rem;
}

.plugins-unlock__icon--primary {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.plugins-unlock__icon--warning {
  background: var(--color-warning-50);
  color: var(--color-warning-text, var(--color-warning));
}

.plugins-unlock__icon--info {
  background: var(--color-info-50);
  color: var(--color-info-text, var(--color-primary));
}

.plugins-unlock__name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.plugins-unlock__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.55;
}

.plugins-filter-group {
  display: grid;
  gap: var(--space-2);
}

.plugins-filter-group__label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.plugins-filters {
  display: grid;
  gap: var(--space-1);
}

.plugins-filter {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-height: 2.25rem;
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.plugins-filter:hover {
  background: var(--color-bg-hover);
}

.plugins-filter:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.plugins-filter[aria-pressed="true"] {
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.plugins-filter__count {
  min-width: 1.5rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  line-height: 1.25rem;
  text-align: center;
}

.plugins-filter[aria-pressed="true"] .plugins-filter__count {
  background: var(--color-primary-100);
  color: var(--color-primary);
}

.plugin-row__next {
  min-width: 0;
}

.plugin-row__ops {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.plugin-rows .plugin-row__ops::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-muted);
}

.plugin-row__ops--abnormal {
  color: var(--color-danger-text, var(--color-danger));
  font-weight: var(--font-medium);
}

.plugin-row__version {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.plugin-update-link {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
  text-decoration: none;
  white-space: nowrap;
}

.plugin-update-link:hover {
  background: color-mix(in srgb, var(--color-warning) 18%, var(--color-bg-surface));
}

.plugin-update-link:focus-visible,
.plugin-entry-link:focus-visible,
.plugin-card__name:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.plugin-entry-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 14rem;
  min-width: 0;
  padding: 0.25rem var(--space-2-5);
  border-radius: var(--radius-pill);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.3;
  text-decoration: none;
}

.plugin-entry-link > span:first-child {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-entry-link:hover {
  background: var(--color-primary-100);
}

.plugin-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr));
  gap: var(--space-4);
  align-items: stretch;
}

.plugin-card {
  min-width: 0;
}

.plugin-card__name {
  min-width: 0;
  max-width: min(16rem, 100%);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  line-height: 1.3;
  text-decoration: none;
}

.plugin-card__name:hover {
  color: var(--color-primary);
}

.plugin-card__meta {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-card__summary-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.plugin-card :deep(.base-list-card__footer) {
  align-items: center;
  gap: var(--space-2);
}

.plugin-card__end {
  margin-left: auto;
}

@media (max-width: 760px) {
  .plugins-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2);
  }

  .plugins-summary__item {
    padding: var(--space-2-5, 0.625rem) var(--space-3);
  }

  .plugins-unlock__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .plugin-rows .plugin-row__ops {
    display: block;
  }

  .plugin-rows .plugin-row__ops::before {
    content: none;
  }

  .plugin-entry-link {
    max-width: 11rem;
  }
}
</style>

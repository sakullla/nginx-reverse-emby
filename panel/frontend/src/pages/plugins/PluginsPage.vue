<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchPluginUIRoutes } from '../../api'
import { fetchPluginDetail, fetchPlugins } from '../../api/plugins'
import { locale } from '../../i18n/index.js'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import BaseListCard from '../../components/base/BaseListCard.vue'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import ViewToggle from '../../components/common/ViewToggle.vue'
import { useListFilterUrl } from '../../composables/useListFilterUrl'
import { useViewToggle } from '../../composables/useViewToggle'

const PAGE_SIZE = 20

const rawRoute = useRoute()
const route = rawRoute && rawRoute.query ? rawRoute : reactive({ query: {} })
const router = useRouter()
const { view } = useViewToggle('installed-plugins')
const { actor, refreshActor } = useAccessControl()

const urlRouter = {
  replace: (location) => {
    if (typeof router?.replace === 'function') {
      return router.replace(location)
    }
  }
}

const taskStatusOptions = [
  { value: '', label: '全部' },
  { value: 'undeployed', label: '尚未部署' },
  { value: 'unpublished', label: '待发布' },
  { value: 'available', label: '已可用' },
  { value: 'disabled', label: '已停用' },
  { value: 'abnormal', label: '异常' }
]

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
const detailFailureCount = ref(0)
const page = ref(1)
let loadSequence = 0

function setTaskFilter(value) {
  setUrlFilter('status', String(value ?? ''), { immediate: true })
}

function clearSearch() {
  setUrlFilter('q', '', { immediate: true })
}

function clearFilters() {
  setUrlFilter('q', '', { immediate: true })
  setUrlFilter('status', '', { immediate: true })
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
  const hit = taskStatusOptions.find((option) => option.value === status)
  return hit ? hit.label : (status || '未知')
}

function taskStatusTone(status) {
  if (status === 'available') return 'success'
  if (status === 'abnormal') return 'danger'
  if (status === 'unpublished') return 'warning'
  return 'neutral'
}

function sourceLabel(item) {
  return item.active_source_kind === 'official' ? '官方来源' : '非官方来源'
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
  const en = locale.value === 'en-US'
  const parts = []
  if (item.target_agent_count > 0) {
    parts.push(en ? `${item.target_agent_count} node${item.target_agent_count === 1 ? '' : 's'}` : `${item.target_agent_count} 个节点`)
  } else {
    parts.push(en ? `${item.instance_count} instance${item.instance_count === 1 ? '' : 's'}` : `${item.instance_count} 个实例`)
  }
  if (item.abnormal_agent_count > 0) {
    parts.push(en ? `${item.abnormal_agent_count} abnormal` : `${item.abnormal_agent_count} 个异常`)
  }
  return {
    text: parts.join(' · '),
    hasAbnormal: item.abnormal_agent_count > 0
  }
}

function nextStepLabel(item) {
  if (item.detail_load_error) return '详情读取失败，请打开详情重试'
  const entry = item.first_published_url
  switch (pluginTaskStatus(item)) {
    case 'undeployed':
      return '下一步：打开详情开始部署'
    case 'unpublished':
      return '下一步：打开详情填写入口域名'
    case 'disabled':
      return '已停用，打开详情可重新启用'
    case 'abnormal':
      return entry ? '入口已发布，但现在还不能正常访问' : '下一步：打开详情查看原因'
    default:
      if (entry) return '已可访问'
      return item.has_http_backend ? '已可使用，打开详情查看入口' : '已部署到节点，打开详情查看状态'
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
  return taskStatusOptions.map((option) => ({
    ...option,
    count: option.value ? (counts[option.value] || 0) : list.length
  }))
})

const filteredPlugins = computed(() => {
  const task = taskFilter.value
  if (!task) return searchFilteredPlugins.value
  return searchFilteredPlugins.value.filter((item) => pluginTaskStatus(item) === task)
})

const pagedPlugins = computed(() => {
  const start = (page.value - 1) * PAGE_SIZE
  return filteredPlugins.value.slice(start, start + PAGE_SIZE)
})

watch([searchQuery, taskFilter], () => {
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
    fetchPluginUIRoutes()
      .then((routes) => {
        if (seq === loadSequence) uiRoutes.value = Array.isArray(routes) ? routes : []
      })
      .catch(() => {
        if (seq === loadSequence) uiRoutes.value = []
      })
  } catch (cause) {
    if (seq !== loadSequence) return
    error.value = sanitizePluginText(cause?.message || '读取已安装插件失败').trim() || '读取已安装插件失败'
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
    <header class="page-header">
      <div class="page-header__left">
        <h1 class="page-title">已安装插件</h1>
        <p class="page-subtitle">看每个插件还差部署、发布还是已经能用。点卡片或列表进入详情做下一步；尚未部署的也会列在这里。</p>
      </div>
      <div class="page-header__right">
        <BaseButton
          variant="secondary"
          data-test="plugins-refresh"
          :loading="refreshing"
          :disabled="loading || refreshing"
          @click="refresh"
        >
          刷新
        </BaseButton>
        <RouterLink class="btn btn--primary" to="/plugins/marketplace">打开插件市场</RouterLink>
      </div>
    </header>

    <div v-if="plugins.length" class="plugins-toolbar">
      <div class="search-field">
        <svg class="search-field__icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <circle cx="11" cy="11" r="7" />
          <path d="M20 20l-3.5-3.5" />
        </svg>
        <input
          v-model="searchQuery"
          class="search-field__input"
          type="search"
          placeholder="搜索插件名称"
          aria-label="搜索插件名称"
          @keydown.esc.prevent="clearSearch"
        >
        <button v-if="searchQuery.trim()" type="button" class="search-field__clear" aria-label="清空搜索" @click="clearSearch">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
      <div class="plugins-filters" aria-label="任务状态">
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
      <div class="plugins-toolbar__trailing">
        <ViewToggle v-model:view="view" />
      </div>
    </div>

    <p v-if="!loading && detailFailureCount" class="plugins-page__warning" role="status">
      {{ locale === 'en-US'
        ? `Failed to load details for ${detailFailureCount} plugin(s). They remain listed; open details to retry.`
        : `${detailFailureCount} 个插件的详情读取失败，已保留在列表中；请打开详情重试。` }}
    </p>

    <SkeletonList
      v-if="loading"
      :variant="view === 'card' ? 'cards' : 'rows'"
      :count="6"
      label="正在读取插件状态…"
    />

    <ErrorState
      v-else-if="error"
      title="读取失败"
      :message="`${error} 下一步：重试读取已安装列表，或先去插件市场安装。`"
      @retry="load()"
    >
      <template #action>
        <div class="plugins-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load()">重试</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">去插件市场</RouterLink>
        </div>
      </template>
    </ErrorState>

    <EmptyState
      v-else-if="!plugins.length"
      title="还没有已安装的插件"
      description="下一步：到插件市场安装一个插件，装好后回到这里继续部署。"
    >
      <template #action>
        <RouterLink class="btn btn--primary" to="/plugins/marketplace">去插件市场安装</RouterLink>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if="!filteredPlugins.length"
      title="没有匹配的插件"
      description="下一步：试试全部任务状态，或换一个搜索词。"
      data-test="plugins-filter-empty"
    >
      <template #action>
        <BaseButton variant="secondary" size="sm" data-test="plugins-clear-filters" @click="clearFilters">
          清除筛选
        </BaseButton>
      </template>
    </EmptyState>

    <template v-else>
      <section v-if="view === 'card'" class="plugin-grid" aria-label="已安装插件">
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
              dot
            >
              {{ taskStatusLabel(pluginTaskStatus(item)) }}
            </BaseBadge>
          </template>
          <template #header-right>
            <span class="plugin-card__version">{{ item.version }}</span>
          </template>
          <p class="plugin-card__meta">{{ nextStepLabel(item) }}</p>
          <div v-if="opsSummary(item) || item.available_update" class="plugin-card__summary-row">
            <span
              v-if="opsSummary(item)"
              class="plugin-card__ops"
              :class="{ 'plugin-card__ops--abnormal': opsSummary(item).hasAbnormal }"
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
              {{ locale === 'en-US' ? `Update to ${formatVersionTag(item.available_update.version)}` : `可升级至 ${formatVersionTag(item.available_update.version)}` }}
            </RouterLink>
          </div>
          <template #footer>
            <BaseBadge :tone="item.active_source_kind === 'official' ? 'success' : 'warning'">
              {{ sourceLabel(item) }}
            </BaseBadge>
            <a
              v-if="item.first_published_url"
              class="plugin-card__domain"
              :href="publishedEntryHref(item.first_published_url)"
              target="_blank"
              rel="noopener noreferrer"
              data-test="plugin-open-entry"
              :title="publishedEntryHref(item.first_published_url)"
              @click.stop
            >
              <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                <path d="M14 5h5v5" />
                <path d="M10 14L19 5" />
                <path d="M19 12v6a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h6" />
              </svg>
            </a>
            <a
              v-else-if="manageHref(item)"
              class="btn btn--ghost btn--sm plugin-card__manage"
              :href="manageHref(item)"
              data-test="plugin-open-manage"
              @click.stop
            >打开管理页</a>
          </template>
        </BaseListCard>
      </section>

      <div v-else class="plugin-catalog-table-wrap" data-test="installed-plugins-table">
        <table class="plugin-catalog-table" aria-label="已安装插件">
          <thead>
            <tr>
              <th>插件</th>
              <th class="plugin-catalog-table__col-status">状态</th>
              <th class="plugin-catalog-table__col-version">版本</th>
              <th class="plugin-catalog-table__col-source">来源</th>
              <th class="plugin-catalog-table__col-actions">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in pagedPlugins"
              :key="item.plugin_id"
              tabindex="0"
              @click="openDetail(item)"
              @keydown.enter.prevent="openDetail(item)"
              @keydown.space.prevent="openDetail(item)"
            >
              <td>
                <div class="plugin-catalog-table__name">
                  <strong>{{ item.name }}</strong>
                  <small>{{ item.first_published_url ? publishedEntryLabel(item.first_published_url) : nextStepLabel(item) }}</small>
                  <small
                    v-if="opsSummary(item)"
                    class="plugin-table__ops"
                    :class="{ 'plugin-table__ops--abnormal': opsSummary(item).hasAbnormal }"
                    data-test="plugin-ops-summary"
                  >
                    {{ opsSummary(item).text }}
                  </small>
                </div>
              </td>
              <td data-label="状态">
                <BaseBadge
                  :tone="taskStatusTone(pluginTaskStatus(item))"
                  :data-test="`plugin-task-status-${pluginTaskStatus(item)}`"
                  dot
                >
                  {{ taskStatusLabel(pluginTaskStatus(item)) }}
                </BaseBadge>
              </td>
              <td data-label="版本">
                <div class="plugin-catalog-table__version-cell">
                  <span class="plugin-catalog-table__version">{{ item.version }}</span>
                  <RouterLink
                    v-if="item.available_update"
                    class="plugin-update-link plugin-update-link--table"
                    :to="availableUpdateHref(item)"
                    data-test="plugin-available-update"
                    @click.stop
                    @keydown.enter.stop
                    @keydown.space.stop
                  >
                    {{ locale === 'en-US' ? `Update to ${formatVersionTag(item.available_update.version)}` : `可升级至 ${formatVersionTag(item.available_update.version)}` }}
                  </RouterLink>
                </div>
              </td>
              <td data-label="来源">
                <BaseBadge :tone="item.active_source_kind === 'official' ? 'success' : 'warning'">
                  {{ sourceLabel(item) }}
                </BaseBadge>
              </td>
              <td class="plugin-catalog-table__col-actions">
                <!-- Keydown must stop here: the row's Enter/Space handler would otherwise
                     swallow the inline action's default activation and navigate to detail. -->
                <div
                  class="plugin-catalog-table__actions"
                  @click.stop
                  @keydown.enter.stop
                  @keydown.space.stop
                >
                  <a
                    v-if="item.first_published_url"
                    class="plugin-card__domain plugin-card__domain--table"
                    :href="publishedEntryHref(item.first_published_url)"
                    target="_blank"
                    rel="noopener noreferrer"
                    data-test="plugin-open-entry"
                    :title="publishedEntryHref(item.first_published_url)"
                  >
                    <span>{{ publishedEntryLabel(item.first_published_url) }}</span>
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                      <path d="M14 5h5v5" />
                      <path d="M10 14L19 5" />
                      <path d="M19 12v6a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h6" />
                    </svg>
                  </a>
                  <a
                    v-else-if="manageHref(item)"
                    class="btn btn--ghost btn--sm"
                    :href="manageHref(item)"
                    data-test="plugin-open-manage"
                  >打开管理页</a>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-model:page="page"
        :page-size="PAGE_SIZE"
        :total="filteredPlugins.length"
      />
    </template>
  </div>
</template>

<style scoped>
.plugins-page { max-width: var(--page-max-width); margin: 0 auto; }

.page-header__right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.plugins-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.plugins-page__warning {
  margin: 0 0 var(--space-4);
  padding: 0.65rem 0.8rem;
  border: 1px solid color-mix(in srgb, var(--color-warning) 40%, var(--color-border-default));
  border-radius: var(--radius-lg);
  background: var(--color-warning-subtle);
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
}

.plugin-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(17.5rem, 1fr));
  gap: var(--space-4);
  align-items: stretch;
}

.plugin-card {
  min-width: 0;
}

.plugin-card:hover {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-lg);
  transform: translateY(-2px);
}

.plugin-card__name {
  min-width: 0;
  max-width: min(16rem, 100%);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--color-text-primary);
  text-decoration: none;
  line-height: 1.2;
}

.plugin-card__name:hover {
  color: var(--color-primary);
}

.plugin-card__name:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle));
}

.plugin-card__version {
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--color-text-muted);
}

.plugins-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.65rem 0.85rem;
  margin: 0 0 var(--space-4);
}

.plugins-toolbar .search-field {
  flex: 0 1 20rem;
  width: min(20rem, 100%);
  min-width: 0;
}

.plugins-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  padding: var(--space-1);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  max-width: 100%;
}

.plugins-filter {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  border: 0;
  padding: 0.45rem 0.75rem;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  white-space: nowrap;
  transition: background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.plugins-filter:hover {
  color: var(--color-text-primary);
}

.plugins-filter:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.plugins-filter[aria-pressed="true"] {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  box-shadow: var(--shadow-xs);
}

.plugins-filter__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  height: 1.15rem;
  padding: 0 0.35rem;
  border-radius: var(--radius-full, 999px);
  background: color-mix(in srgb, var(--color-text-muted) 14%, transparent);
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  line-height: 1;
}

.plugins-filter[aria-pressed="true"] .plugins-filter__count {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.plugins-toolbar__trailing {
  margin-left: auto;
  display: flex;
  align-items: center;
}

.plugin-card__meta {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 0.8125rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-card__summary-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem 0.55rem;
  min-width: 0;
}

.plugin-card__ops,
.plugin-table__ops {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.35;
}

.plugin-card__ops--abnormal,
.plugin-table__ops--abnormal {
  color: var(--color-danger);
  font-weight: var(--font-medium);
}

.plugin-update-link {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 0.16rem 0.5rem;
  border: 1px solid color-mix(in srgb, var(--color-warning) 35%, transparent);
  border-radius: var(--radius-full, 999px);
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning);
  font-family: var(--font-mono);
  font-size: 0.72rem;
  font-weight: 600;
  line-height: 1.3;
  text-decoration: none;
  white-space: nowrap;
}

.plugin-update-link:hover {
  border-color: var(--color-warning);
  background: color-mix(in srgb, var(--color-warning) 16%, var(--color-bg-surface));
}

.plugin-update-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle));
}

.plugin-catalog-table__version-cell {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.25rem;
}

.plugin-update-link--table {
  font-size: 0.7rem;
}

.plugin-card :deep(.base-list-card__footer) {
  align-items: center;
  gap: 0.5rem;
  margin-top: 0.15rem;
  padding-top: 0.55rem;
  border-top: 1px solid var(--color-border-subtle);
}

.plugin-card__manage,
.plugin-card__domain {
  margin-left: auto;
}

.plugin-card__domain {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  max-width: min(14rem, 100%);
  min-width: 0;
  padding: 0.28rem 0.6rem;
  border: 1px solid color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  border-radius: var(--radius-full);
  background: color-mix(in srgb, var(--color-primary) 8%, var(--color-bg-surface));
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  line-height: 1.2;
  text-decoration: none;
}

.plugin-card__domain span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.plugin-card__domain svg {
  flex-shrink: 0;
}

.plugin-card__domain:hover {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 14%, var(--color-bg-surface));
}

.plugin-card__domain:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle));
}

.plugin-card__domain--table {
  margin-left: 0;
  max-width: 12.5rem;
}

@media (max-width: 640px) {
  .plugins-toolbar .search-field {
    flex: 1 1 100%;
    width: 100%;
  }

  .plugin-grid {
    grid-template-columns: 1fr;
  }

  .plugin-catalog-table-wrap {
    border: 0;
    background: transparent;
    overflow: visible;
  }

  .plugin-catalog-table, .plugin-catalog-table tbody {
    display: block;
    width: 100%;
    min-width: 0;
  }

  .plugin-catalog-table thead {
    display: none;
  }

  .plugin-catalog-table tbody {
    display: grid;
    gap: 0.75rem;
  }

  .plugin-catalog-table tbody tr {
    display: grid;
    grid-template-columns: 1fr auto;
    padding: 1rem;
    border: 1px solid var(--color-border-subtle);
    border-radius: var(--radius-xl);
    background: var(--color-bg-surface);
  }

  .plugin-catalog-table td {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: auto;
    padding: 0.35rem 0;
    border: 0;
  }

  .plugin-catalog-table td[data-label]::before {
    content: attr(data-label);
    flex-shrink: 0;
    color: var(--color-text-muted);
    font-size: var(--text-xs);
  }

  .plugin-catalog-table td:first-child {
    grid-column: 1 / -1;
    width: auto;
    padding: 0 0 0.5rem;
  }

  .plugin-catalog-table td[data-label="状态"] {
    grid-column: 2;
    grid-row: 2;
    justify-content: flex-end;
  }

  .plugin-catalog-table td[data-label="版本"] {
    grid-column: 1;
    grid-row: 2;
  }

  .plugin-catalog-table td[data-label="来源"] {
    grid-column: 1;
    grid-row: 3;
  }

  .plugin-catalog-table td:last-child {
    grid-column: 2;
    grid-row: 3;
    justify-content: flex-end;
  }

  .plugin-catalog-table__name small {
    white-space: normal;
    line-height: 1.6;
  }

  .plugin-catalog-table__actions .btn {
    min-height: 44px;
  }
}
</style>

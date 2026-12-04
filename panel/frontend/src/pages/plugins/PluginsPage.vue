<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { fetchPluginUIRoutes } from '../../api'
import { fetchPluginDetail, fetchPlugins } from '../../api/plugins'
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
import { useViewToggle } from '../../composables/useViewToggle'

const PAGE_SIZE = 20

const router = useRouter()
const { view } = useViewToggle('installed-plugins')
const { actor, refreshActor } = useAccessControl()
const loading = ref(true)
const error = ref('')
const plugins = ref([])
const uiRoutes = ref([])
const detailFailureCount = ref(0)
const searchQuery = ref('')
const taskFilter = ref('')
const page = ref(1)

const taskStatusOptions = [
  { value: '', label: '全部' },
  { value: 'undeployed', label: '尚未部署' },
  { value: 'unpublished', label: '待发布' },
  { value: 'available', label: '已可用' },
  { value: 'abnormal', label: '异常' }
]

function setTaskFilter(value) {
  taskFilter.value = String(value ?? '')
}

function clearFilters() {
  searchQuery.value = ''
  taskFilter.value = ''
  page.value = 1
}

function pluginName(detail) {
  return String(detail.package?.manifest?.name || detail.plugin?.plugin_id || '')
}

function hasHTTPBackend(detail) {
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

function abnormalAgentCount(detail) {
  return (detail.agent_statuses || []).filter((status) =>
    ['failed', 'degraded', 'crashed'].includes(status.runtime_state || status.current_state)
  ).length
}

function pluginTaskStatus(detail) {
  if (detail.detail_load_error) return 'abnormal'
  if (!(detail.instances || []).length) return 'undeployed'
  // Pending publish only applies when the installed package declares an HTTP backend.
  if (hasHTTPBackend(detail) && !publishedEntriesOf(detail).length) return 'unpublished'
  const entries = publishedEntriesOf(detail)
  const reachable = entries.some((entry) => entry.enabled && entry.accessible)
  if (
    (hasHTTPBackend(detail) && entries.length && !reachable)
    || abnormalAgentCount(detail) > 0
    || detail.plugin?.current_lifecycle === 'degraded'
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

function sourceLabel(detail) {
  return detail.plugin?.active_source_kind === 'official' ? '官方来源' : '非官方来源'
}

function firstPublishedEntry(detail) {
  return publishedEntriesOf(detail).find((entry) => String(entry?.frontend_url || '').trim()) || null
}

function publishedEntryHref(entry) {
  const raw = String(entry?.frontend_url || '').trim()
  if (!raw) return ''
  return /^https?:\/\//i.test(raw) ? raw : `https://${raw}`
}

function publishedEntryLabel(entry) {
  const href = publishedEntryHref(entry)
  if (!href) return ''
  try {
    const parsed = new URL(href)
    return parsed.host || href.replace(/^https?:\/\//i, '')
  } catch {
    return href.replace(/^https?:\/\//i, '')
  }
}

function nextStepLabel(detail) {
  if (detail.detail_load_error) return '详情读取失败，请打开详情重试'
  const entry = firstPublishedEntry(detail)
  switch (pluginTaskStatus(detail)) {
    case 'undeployed':
      return '下一步：打开详情开始部署'
    case 'unpublished':
      return '下一步：打开详情填写入口域名'
    case 'abnormal':
      return entry ? '入口已发布，但现在还不能正常访问' : '下一步：打开详情查看原因'
    default:
      if (entry) return '已可访问'
      return hasHTTPBackend(detail) ? '已可使用，打开详情查看入口' : '已部署到节点，打开详情查看状态'
  }
}

const filteredPlugins = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const task = taskFilter.value
  return plugins.value.filter((detail) => {
    const name = pluginName(detail).toLowerCase()
    const id = String(detail.plugin?.plugin_id || '').toLowerCase()
    if (q && !name.includes(q) && !id.includes(q)) return false
    if (task && pluginTaskStatus(detail) !== task) return false
    return true
  })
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

onMounted(load)

async function load() {
  loading.value = true
  error.value = ''
  detailFailureCount.value = 0
  try {
    if (!actor.value) await refreshActor()
    const summaries = await fetchPlugins()
    const details = await Promise.allSettled(summaries.map((summary) => fetchPluginDetail(summary.plugin_id)))
    plugins.value = details.map((result, index) => {
      if (result.status === 'fulfilled') return filterPluginDetailForActor(result.value, actor.value)
      detailFailureCount.value += 1
      return fallbackPluginDetail(summaries[index])
    }).filter(Boolean)
    fetchPluginUIRoutes()
      .then((routes) => { uiRoutes.value = Array.isArray(routes) ? routes : [] })
      .catch(() => { uiRoutes.value = [] })
  } catch (cause) {
    error.value = sanitizePluginText(cause?.message || '读取已安装插件失败').trim() || '读取已安装插件失败'
  } finally {
    loading.value = false
  }
}

function fallbackPluginDetail(summary) {
  const pluginID = String(summary?.plugin_id || '').trim()
  return {
    detail_load_error: true,
    plugin: { ...summary, plugin_id: pluginID },
    package: {
      version: String(summary?.version || '').trim() || '—',
      manifest: { name: String(summary?.name || '').trim() || pluginID }
    },
    instances: [],
    agent_statuses: [],
    published_entries: []
  }
}

function manageHref(detail) {
  const id = String(detail?.plugin?.plugin_id || '').trim()
  if (!id) return ''
  const route = uiRoutes.value.find((item) => item.id === id)
  return route?.href || ''
}

function openManage(detail, event) {
  event?.preventDefault?.()
  event?.stopPropagation?.()
  const href = manageHref(detail)
  if (href) window.open(href, '_blank', 'noopener')
}

function openDetail(detail) {
  const id = String(detail?.plugin?.plugin_id || '').trim()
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
        <RouterLink class="btn btn--primary" to="/plugins/marketplace">打开插件市场</RouterLink>
      </div>
    </header>

    <div v-if="plugins.length || searchQuery || taskFilter" class="plugins-toolbar">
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
          @keydown.esc.prevent="searchQuery = ''"
        >
        <button v-if="searchQuery.trim()" type="button" class="search-field__clear" aria-label="清空搜索" @click="searchQuery = ''">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
      <div class="plugins-chips" aria-label="任务状态">
        <button
          v-for="option in taskStatusOptions"
          :key="option.value || 'all'"
          type="button"
          class="plugins-chip"
          :class="{ 'plugins-chip--active': taskFilter === option.value }"
          :aria-pressed="taskFilter === option.value"
          :data-test="`plugins-filter-${option.value || 'all'}`"
          @click="setTaskFilter(option.value)"
        >
          {{ option.label }}
        </button>
      </div>
      <div class="plugins-toolbar__trailing">
        <ViewToggle v-model:view="view" />
      </div>
    </div>

    <p v-if="!loading && detailFailureCount" class="plugins-page__warning" role="status">
      {{ detailFailureCount }} 个插件的详情读取失败，已保留在列表中；请打开详情重试。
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
      @retry="load"
    >
      <template #action>
        <div class="plugins-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">重试</BaseButton>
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
          v-for="detail in pagedPlugins"
          :key="detail.plugin.plugin_id"
          class="plugin-card"
          data-test="plugin-card"
          :status="taskStatusTone(pluginTaskStatus(detail))"
          :clickable="true"
          @click="openDetail(detail)"
        >
          <template #header-left>
            <RouterLink
              :to="`/plugins/${encodeURIComponent(detail.plugin.plugin_id)}`"
              class="plugin-card__name"
              data-test="plugin-card-title-link"
              @click.stop
            >
              {{ pluginName(detail) }}
            </RouterLink>
            <BaseBadge
              :tone="taskStatusTone(pluginTaskStatus(detail))"
              :data-test="`plugin-task-status-${pluginTaskStatus(detail)}`"
              dot
            >
              {{ taskStatusLabel(pluginTaskStatus(detail)) }}
            </BaseBadge>
          </template>
          <template #header-right>
            <span class="plugin-card__version">{{ detail.package.version }}</span>
          </template>
          <p class="plugin-card__meta">{{ nextStepLabel(detail) }}</p>
          <template #footer>
            <BaseBadge :tone="detail.plugin?.active_source_kind === 'official' ? 'success' : 'warning'">
              {{ sourceLabel(detail) }}
            </BaseBadge>
            <a
              v-if="firstPublishedEntry(detail)"
              class="plugin-card__domain"
              :href="publishedEntryHref(firstPublishedEntry(detail))"
              target="_blank"
              rel="noopener noreferrer"
              data-test="plugin-open-entry"
              :title="publishedEntryHref(firstPublishedEntry(detail))"
              @click.stop
            >
              <span>{{ publishedEntryLabel(firstPublishedEntry(detail)) }}</span>
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                <path d="M14 5h5v5" />
                <path d="M10 14L19 5" />
                <path d="M19 12v6a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h6" />
              </svg>
            </a>
            <button
              v-else-if="manageHref(detail)"
              type="button"
              class="btn btn--ghost btn--sm plugin-card__manage"
              data-test="plugin-open-manage"
              @click.stop.prevent="openManage(detail, $event)"
            >打开管理页</button>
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
              v-for="detail in pagedPlugins"
              :key="detail.plugin.plugin_id"
              tabindex="0"
              @click="openDetail(detail)"
              @keydown.enter.prevent="openDetail(detail)"
              @keydown.space.prevent="openDetail(detail)"
            >
              <td>
                <div class="plugin-catalog-table__name">
                  <strong>{{ pluginName(detail) }}</strong>
                  <small>{{ firstPublishedEntry(detail) ? publishedEntryLabel(firstPublishedEntry(detail)) : nextStepLabel(detail) }}</small>
                </div>
              </td>
              <td data-label="状态">
                <BaseBadge
                  :tone="taskStatusTone(pluginTaskStatus(detail))"
                  :data-test="`plugin-task-status-${pluginTaskStatus(detail)}`"
                  dot
                >
                  {{ taskStatusLabel(pluginTaskStatus(detail)) }}
                </BaseBadge>
              </td>
              <td data-label="版本">
                <span class="plugin-catalog-table__version">{{ detail.package.version }}</span>
              </td>
              <td data-label="来源">
                <BaseBadge :tone="detail.plugin?.active_source_kind === 'official' ? 'success' : 'warning'">
                  {{ sourceLabel(detail) }}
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
                    v-if="firstPublishedEntry(detail)"
                    class="plugin-card__domain plugin-card__domain--table"
                    :href="publishedEntryHref(firstPublishedEntry(detail))"
                    target="_blank"
                    rel="noopener noreferrer"
                    data-test="plugin-open-entry"
                    :title="publishedEntryHref(firstPublishedEntry(detail))"
                  >
                    <span>{{ publishedEntryLabel(firstPublishedEntry(detail)) }}</span>
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
                      <path d="M14 5h5v5" />
                      <path d="M10 14L19 5" />
                      <path d="M19 12v6a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h6" />
                    </svg>
                  </a>
                  <button
                    v-else-if="manageHref(detail)"
                    type="button"
                    class="btn btn--ghost btn--sm"
                    data-test="plugin-open-manage"
                    @click="openManage(detail, $event)"
                  >打开管理页</button>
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
  flex: 0 1 22rem;
  width: min(22rem, 100%);
}

.plugins-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.plugins-chip {
  padding: 0.3rem 0.7rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-canvas);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: 0.8125rem;
  cursor: pointer;
}

.plugins-chip--active {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-text-inverse);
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

.plugin-card__facts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.5rem 0.75rem;
  margin: 0.5rem 0 0;
}

.plugin-card__facts dt {
  color: var(--color-text-muted);
  font-size: 0.6875rem;
}

.plugin-card__facts dd {
  margin: var(--space-0-5) 0 0;
  font-size: 0.8125rem;
  overflow-wrap: anywhere;
}

@media (max-width: 640px) {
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

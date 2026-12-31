<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import FilterToolbar from '../../components/base/FilterToolbar.vue'
import PluginCenterChrome from '../../components/plugins/PluginCenterChrome.vue'
import ResourceList from '../../components/base/ResourceList.vue'
import ResourceRow from '../../components/base/ResourceRow.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import StatusPill from '../../components/base/StatusPill.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import PluginMarketplaceInspectModal from '../../components/plugins/PluginMarketplaceInspectModal.vue'
import PluginRepositoriesModal from '../../components/plugins/PluginRepositoriesModal.vue'
import ListMoreMenu from '../../components/common/ListMoreMenu.vue'
import { usePluginListView } from '../../components/plugins/pluginListView.js'
import { CATALOG_PAGE_SIZE as PAGE_SIZE, useCatalogFilters } from '../../components/plugins/useCatalogFilters.js'
import PluginMark from '../../components/plugins/PluginMark.vue'
import { useMarketplaceCatalog } from '../../composables/useMarketplaceCatalog'
import { useI18n } from '../../i18n/index.js'
import {
  formatVersionTag,
  packageSizeBytes,
  pluginCatalogCategory,
  pluginCategoryLabel
} from '../../utils/pluginPresentation.js'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { view } = usePluginListView('plugin-marketplace')

const urlRouter = {
  replace: (location) => {
    if (typeof router?.replace === 'function') {
      return router.replace(location)
    }
  }
}

const { urlFilters, setUrlFilter, page, catalogRef, changePage, paginate } = useCatalogFilters({
  route,
  router: urlRouter,
  schema: {
    q: { key: 'q', type: 'string', baseline: '' },
    status: { key: 'status', type: 'enum', values: ['all', 'installed', 'updates'], baseline: 'all' },
    source: { key: 'source', type: 'string', baseline: 'all' },
    category: { key: 'category', type: 'enum', values: ['all', 'http', 'security', 'control', 'network', 'other'], baseline: 'all' },
    sort: { key: 'sort', type: 'enum', values: ['default', 'updates', 'name', 'size'], baseline: 'default' }
  }
})

const query = computed({
  get: () => urlFilters.q ?? '',
  set: (value) => setUrlFilter('q', value)
})

const statusFilter = computed({
  get: () => urlFilters.status || 'all',
  set: (value) => setUrlFilter('status', value, { immediate: true })
})

const sourceFilter = computed({
  get: () => urlFilters.source || 'all',
  set: (value) => setUrlFilter('source', value, { immediate: true })
})

const categoryFilter = computed({
  get: () => urlFilters.category || 'all',
  set: (value) => setUrlFilter('category', value, { immediate: true })
})

const sortBy = computed({
  get: () => urlFilters.sort || 'default',
  set: (value) => setUrlFilter('sort', value, { immediate: true })
})


const repoModalOpen = ref(false)
const inspectVisible = ref(false)

const catalog = useMarketplaceCatalog()
const {
  loading,
  catalogLoading,
  actionError,
  actionBusy,
  detailLoading,
  catalogRefreshing,
  error,
  packages,
  catalogSources,
  selected,
  detail,
  detailPrepared,
  source,
  selectedInstalledVersion,
  isUpgrade,
  requiredPermissions,
  pluginPurpose,
  catalogUpdatedLabel,
  load,
  refreshCatalog,
  preparePackageDetail,
  showCatalogItem,
  startCardAction,
  isSelected,
  installedStatus,
  installedStatusCode,
  statusTone,
  versionComparisonLabel,
  cardActionLabel,
  tableActionClass,
  pluginTitle,
  pluginBlurb,
  sourceKindLabel,
  sourceName,
  packageSizeLabel,
  packageKey,
  marketplaceDetailHref,
} = catalog

const catalogRefreshLabel = computed(() => [
  t(catalogRefreshing.value ? 'plugins.marketplace.updatingCatalog' : 'plugins.marketplace.updateCatalog'),
  catalogUpdatedLabel.value
].join(' · '))

function matchesSearchQuery(item, needle) {
  if (!needle) return true
  const haystack = [
    pluginTitle(item),
    item.plugin?.name,
    item.plugin?.id,
    pluginBlurb(item),
    pluginCategoryLabel(item, t),
    item.plugin?.version,
    item.source?.kind,
    item.source?.name,
    item.source?.id
  ].join(' ').toLowerCase()
  return haystack.includes(needle)
}

function matchesSourceFilter(item, filterValue) {
  const value = String(filterValue || 'all').trim()
  if (!value || value === 'all') return true
  if (value === 'official') return item?.source?.kind === 'official'
  if (value === 'custom') return item?.source?.kind !== 'official'
  const sourceId = value.startsWith('source:') ? value.slice('source:'.length) : value
  return String(item?.source?.id || '').trim() === sourceId
}

const sourceSelectValue = computed({
  get: () => {
    const raw = String(sourceFilter.value || 'all').trim()
    if (!raw || raw === 'all' || raw === 'official' || raw === 'custom') return raw || 'all'
    if (raw.startsWith('source:')) return raw
    if (catalogSources.value.some((src) => src.id === raw)) return `source:${raw}`
    return raw
  },
  set: (value) => {
    sourceFilter.value = value || 'all'
  }
})

const queryFilteredPackages = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return packages.value.filter((item) => matchesSearchQuery(item, needle))
})

const sourceCounts = computed(() => {
  const list = queryFilteredPackages.value.filter((item) => matchesCategory(item) && matchesStatus(item))
  let official = 0
  let custom = 0
  const bySource = new Map()
  for (const item of list) {
    if (item?.source?.kind === 'official') official += 1
    else custom += 1
    const id = String(item?.source?.id || '').trim()
    if (id) bySource.set(id, (bySource.get(id) || 0) + 1)
  }
  return {
    all: list.length,
    official,
    custom,
    bySource
  }
})

const specificSourceOptions = computed(() => {
  const seen = new Set()
  const options = []
  for (const src of catalogSources.value) {
    const id = String(src?.id || '').trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    options.push({
      value: `source:${id}`,
      id,
      label: String(src?.name || id).trim(),
      count: sourceCounts.value.bySource.get(id) || 0
    })
  }
  return options
})

const sourceAndQueryFilteredPackages = computed(() => (
  queryFilteredPackages.value.filter((item) => matchesSourceFilter(item, sourceFilter.value))
))

function matchesStatus(item) {
  const code = installedStatusCode(item)
  if (statusFilter.value === 'installed') return code !== 'not_installed'
  if (statusFilter.value === 'updates') return code === 'upgrade'
  return true
}

function matchesCategory(item) {
  return categoryFilter.value === 'all' || pluginCatalogCategory(item) === categoryFilter.value
}

const statusFilterOptions = computed(() => {
  const list = sourceAndQueryFilteredPackages.value.filter(matchesCategory)
  let installedCount = 0
  let updatesCount = 0
  for (const item of list) {
    const code = installedStatusCode(item)
    if (code !== 'not_installed') installedCount += 1
    if (code === 'upgrade') updatesCount += 1
  }
  const options = [
    { value: 'all', label: t('plugins.marketplace.statusAll'), count: list.length },
    { value: 'installed', label: t('plugins.marketplace.statusInstalled'), count: installedCount }
  ]
  // "Updates" is a category only while there is something to update.
  if (statusFilter.value === 'updates' || packages.value.some((item) => installedStatusCode(item) === 'upgrade')) {
    options.push({ value: 'updates', label: t('plugins.marketplace.statusUpdates'), count: updatesCount })
  }
  return options
})

const categoryOptions = computed(() => {
  const list = sourceAndQueryFilteredPackages.value.filter(matchesStatus)
  const counts = { all: list.length, http: 0, security: 0, control: 0, network: 0, other: 0 }
  for (const item of list) {
    const cat = pluginCatalogCategory(item)
    if (Object.hasOwn(counts, cat)) counts[cat] += 1
  }
  return [
    { value: 'all', label: t('plugins.marketplace.categories.all'), count: counts.all },
    { value: 'http', label: t('plugins.marketplace.categories.http'), count: counts.http },
    { value: 'security', label: t('plugins.marketplace.categories.security'), count: counts.security },
    { value: 'control', label: t('plugins.marketplace.categories.control'), count: counts.control },
    { value: 'network', label: t('plugins.marketplace.categories.network'), count: counts.network },
    { value: 'other', label: t('plugins.marketplace.categories.other'), count: counts.other }
  ]
})

const sortOptions = computed(() => [
  { value: 'default', label: t('plugins.marketplace.sorts.default') },
  { value: 'updates', label: t('plugins.marketplace.sorts.updates') },
  { value: 'name', label: t('plugins.marketplace.sorts.name') },
  { value: 'size', label: t('plugins.marketplace.sorts.size') }
])

const filteredPackages = computed(() => {
  const list = sourceAndQueryFilteredPackages.value.filter((item) => matchesCategory(item) && matchesStatus(item))
  const mode = sortBy.value
  if (!mode || mode === 'default') return list
  const copy = [...list]
  if (mode === 'updates') {
    const rank = (item) => {
      const code = installedStatusCode(item)
      if (code === 'upgrade') return 0
      if (code === 'pending') return 1
      if (code === 'not_installed') return item?.source?.kind === 'official' ? 2 : 3
      return 4
    }
    copy.sort((a, b) => rank(a) - rank(b) || pluginTitle(a).localeCompare(pluginTitle(b)))
  } else if (mode === 'name') {
    copy.sort((a, b) => pluginTitle(a).localeCompare(pluginTitle(b)))
  } else if (mode === 'size') {
    copy.sort((a, b) => packageSizeBytes(b) - packageSizeBytes(a) || pluginTitle(a).localeCompare(pluginTitle(b)))
  }
  return copy
})

const pagedPackages = paginate(filteredPackages, () => catalogLoading.value || loading.value || Boolean(error.value))

function clearFilters() {
  setUrlFilter('q', '')
  setUrlFilter('status', 'all')
  setUrlFilter('source', 'all')
  setUrlFilter('category', 'all')
  setUrlFilter('sort', 'default', { immediate: true })
}

const sourceChipLabel = computed(() => {
  const value = sourceSelectValue.value
  if (!value || value === 'all') return ''
  if (value === 'official') return t('plugins.common.officialSource')
  if (value === 'custom') return t('plugins.common.customSource')
  const id = value.startsWith('source:') ? value.slice('source:'.length) : value
  return specificSourceOptions.value.find((option) => option.id === id)?.label || id
})

const filterChips = computed(() => {
  const chips = []
  if (sourceChipLabel.value) {
    chips.push({ key: 'source', label: t('plugins.marketplace.sourceChip', { label: sourceChipLabel.value }) })
  }
  if (categoryFilter.value !== 'all') {
    chips.push({
      key: 'category',
      label: t('plugins.marketplace.categoryChip', { label: t(`plugins.marketplace.categories.${categoryFilter.value}`) })
    })
  }
  if (sortBy.value !== 'default') {
    chips.push({
      key: 'sort',
      label: t('plugins.marketplace.sortChip', { label: t(`plugins.marketplace.sorts.${sortBy.value}`) })
    })
  }
  return chips
})

// Sorting has its own chip but is not a filter.
const filterCount = computed(() => filterChips.value.filter((chip) => chip.key !== 'sort').length)

function removeChip(key) {
  if (key === 'source') sourceFilter.value = 'all'
  else if (key === 'category') categoryFilter.value = 'all'
  else if (key === 'sort') sortBy.value = 'default'
}

function hasMarks(item) {
  return Boolean(formatVersionTag(item?.plugin?.version))
    || item.source.kind !== 'official'
}

function onInspectPermissions() {
  if (selected.value && !detailLoading.value && !actionBusy.value) {
    void preparePackageDetail(selected.value)
  }
}

function openMarketplaceInspect(item) {
  if (!item?.plugin?.id || actionBusy.value) return
  showCatalogItem(item)
  inspectVisible.value = true
}

function onInspectVisible(open) {
  inspectVisible.value = open
  if (!open) catalog.cancelPreparation()
}

function onInspectAction() {
  inspectVisible.value = false
  if (selected.value) startCardAction(selected.value)
}

function openRepositories() {
  repoModalOpen.value = true
}

function onRepositoriesUpdated() {
  load({ silent: true })
}
</script>

<template>
  <div class="plugin-marketplace-page plugin-catalog-page">
    <PluginCenterChrome domain="marketplace" :title="t('plugins.marketplace.title')">
      <template #actions>
        <span class="catalog-sync" data-test="marketplace-catalog-updated-at">{{ catalogUpdatedLabel }}</span>
        <BaseButton
          variant="ghost"
          class="catalog-refresh"
          data-test="marketplace-catalog-refresh"
          :loading="catalogRefreshing"
          :disabled="catalogLoading || detailLoading || actionBusy"
          :title="catalogRefreshLabel"
          :aria-label="catalogRefreshLabel"
          @click="refreshCatalog"
        >
          <span v-if="!catalogRefreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
          <span class="catalog-refresh-label">{{ t('plugins.marketplace.updateCatalog') }}</span>
        </BaseButton>
      </template>
    </PluginCenterChrome>

    <div ref="catalogRef" class="catalog-body">
      <FilterToolbar
        v-if="packages.length"
        class="catalog-tools"
        compact
        :search="query"
        :search-placeholder="t('plugins.marketplace.searchPlaceholder')"
        :search-label="t('plugins.marketplace.searchAria')"
        :segments="statusFilterOptions"
        :segment="statusFilter"
        :segment-label="t('plugins.marketplace.statusFilterAria')"
        :chips="filterChips"
        :filter-count="filterCount"
        :filter-title="t('plugins.marketplace.filtersTitle')"
        @update:search="query = $event"
        @update:segment="statusFilter = $event"
        @remove-chip="removeChip"
        @clear-all="clearFilters"
      >
        <template #filters>
          <div class="marketplace-filter-stack">
            <label class="marketplace-source-filter">
              <span class="marketplace-source-filter__label">{{ t('plugins.marketplace.sourceFilterAria') }}</span>
              <select
                v-model="sourceSelectValue"
                class="marketplace-source-select"
                :aria-label="t('plugins.marketplace.sourceFilterAria')"
                data-test="marketplace-source-filter"
              >
                <option value="all">{{ t('plugins.marketplace.sourceAll', { count: sourceCounts.all }) }}</option>
                <option value="official">{{ t('plugins.marketplace.sourceOfficial', { count: sourceCounts.official }) }}</option>
                <option value="custom">{{ t('plugins.marketplace.sourceCustom', { count: sourceCounts.custom }) }}</option>
                <optgroup v-if="specificSourceOptions.length" :label="t('plugins.marketplace.sourceGroupSpecific')">
                  <option
                    v-for="src in specificSourceOptions"
                    :key="src.value"
                    :value="src.value"
                  >
                    {{ t('plugins.marketplace.sourceOption', { label: src.label, count: src.count }) }}
                  </option>
                </optgroup>
              </select>
            </label>
            <label class="marketplace-source-filter">
              <span class="marketplace-source-filter__label">{{ t('plugins.marketplace.categoryFilterAria') }}</span>
              <select
                v-model="categoryFilter"
                class="marketplace-source-select"
                :aria-label="t('plugins.marketplace.categoryFilterAria')"
                data-test="marketplace-category-filter"
              >
                <option
                  v-for="cat in categoryOptions"
                  :key="cat.value"
                  :value="cat.value"
                >
                  {{ t('plugins.marketplace.sourceOption', { label: cat.label, count: cat.count }) }}
                </option>
              </select>
            </label>
          </div>
        </template>
        <template #more>
          <ListMoreMenu v-model:view="view" v-model:sort="sortBy" :sort-options="sortOptions" />
        </template>
      </FilterToolbar>

      <SkeletonList
        v-if="loading"
        :variant="view === 'card' ? 'cards' : 'rows'"
        :count="6"
        :label="t('plugins.marketplace.loadingCatalog')"
      />

      <ErrorState
        v-else-if="!packages.length && error"
        :title="t('plugins.common.loadFailed')"
        :message="error"
        @retry="load"
      />

      <EmptyState
        v-else-if="!packages.length"
        illustration="plugins"
        :title="t('plugins.marketplace.emptyTitle')"
        :description="t('plugins.marketplace.emptyDesc')"
      >
        <template #action>
          <BaseButton variant="secondary" data-test="marketplace-repositories-empty" @click="openRepositories">
            {{ t('plugins.marketplace.repositoriesBtn') }}
          </BaseButton>
        </template>
      </EmptyState>

      <template v-else>
        <BaseCallout
          v-if="error"
          tone="danger"
          compact
          live
          class="marketplace-load-error"
        >
          {{ error }}
          <template #actions>
            <BaseButton variant="secondary" size="sm" :loading="catalogLoading" @click="load({ silent: true })">{{ t('plugins.common.retry') }}</BaseButton>
          </template>
        </BaseCallout>

        <EmptyState
          v-if="!filteredPackages.length"
          illustration="search"
          compact
          :title="t('plugins.marketplace.filterEmptyTitle')"
          :description="t('plugins.marketplace.filterEmptyDesc')"
          data-test="marketplace-filter-empty"
        >
          <template #action>
            <BaseButton variant="secondary" size="sm" data-test="marketplace-clear-filters" @click="clearFilters">
              {{ t('plugins.common.clearFilters') }}
            </BaseButton>
          </template>
        </EmptyState>

        <template v-else>
          <ResourceList
            class="catalog-plugins marketplace-rows"
            :class="{ 'catalog-grid plugin-marketplace-catalog': view === 'card' }"
            :flush="view === 'card'"
            :aria-label="t('plugins.marketplace.catalogAria')"
            :data-test="view === 'list' ? 'marketplace-table' : undefined"
            :aria-busy="catalogRefreshing"
          >
            <ResourceRow
              v-for="item in pagedPackages"
              :key="packageKey(item)"
              :class="{ 'marketplace-card': view === 'card' }"
              clickable
              tabindex="-1"
              :selected="inspectVisible && isSelected(item)"
              :data-test="`marketplace-package-${item.plugin.id}`"
              @open="openMarketplaceInspect(item)"
            >
              <template #leading>
                <PluginMark :item="item" />
              </template>
              <template #title>
                <button
                  type="button"
                  class="marketplace-name-button catalog-name"
                  aria-haspopup="dialog"
                  :title="pluginTitle(item)"
                  :aria-label="t('plugins.marketplace.viewDetailsAria', { name: pluginTitle(item) })"
                  @click="openMarketplaceInspect(item)"
                >{{ pluginTitle(item) }}</button>
              </template>
              <template v-if="hasMarks(item)" #badges>
                <span
                  v-if="formatVersionTag(item.plugin?.version)"
                  class="catalog-version"
                  data-test="marketplace-package-version"
                >{{ versionComparisonLabel(item) }}</span>
                <span
                  v-if="item.source.kind !== 'official'"
                  class="catalog-mark"
                  data-tone="warning"
                  :title="sourceName(item.source) || undefined"
                  data-test="marketplace-unofficial-source"
                >{{ sourceKindLabel(item.source.kind) }}</span>
              </template>
              <template v-if="pluginBlurb(item)" #subtitle>
                <p class="catalog-description" :title="pluginBlurb(item)">{{ pluginBlurb(item) }}</p>
              </template>
              <template #meta>
                <p class="catalog-facts">
                  <StatusPill
                    :status="statusTone(item)"
                    :label="installedStatus(item)"
                    size="sm"
                    :data-test="'marketplace-status-' + installedStatusCode(item)"
                  />
                </p>
                <span class="marketplace-category">
                  {{ pluginCategoryLabel(item, t) || t('plugins.marketplace.categories.other') }}
                  <span v-if="sourceName(item.source) || item.source.kind === 'official'">
                    · {{ sourceName(item.source) || sourceKindLabel(item.source.kind) }}
                  </span>
                </span>
              </template>
              <template #actions>
                <button
                  type="button"
                  :class="tableActionClass(item)"
                  :data-test="`marketplace-card-action-${item.plugin.id}`"
                  :aria-label="cardActionLabel(item) + ' · ' + pluginTitle(item)"
                  :disabled="actionBusy || detailLoading"
                  @click.stop="startCardAction(item)"
                >
                  {{ detailLoading && isSelected(item) ? t('plugins.common.downloading') : cardActionLabel(item) }}
                </button>
              </template>
            </ResourceRow>
          </ResourceList>

          <ListPagination
            v-if="filteredPackages.length > PAGE_SIZE"
            :page="page"
            :page-size="PAGE_SIZE"
            :total="filteredPackages.length"
            test-prefix="marketplace"
            @update:page="changePage"
          />
        </template>
      </template>
    </div>

    <PluginMarketplaceInspectModal
      :model-value="inspectVisible"
      :item="selected"
      :detail="detail"
      :detail-prepared="detailPrepared"
      :source="source"
      :title="pluginTitle(selected)"
      :version="selected?.plugin?.version || ''"
      :installed-version="selectedInstalledVersion"
      :package-size="selected ? packageSizeLabel(selected) : ''"
      :detail-href="selected ? marketplaceDetailHref(selected) : ''"
      :status="selected ? installedStatus(selected) : ''"
      :tone="selected ? statusTone(selected) : 'neutral'"
      :category="selected ? pluginCategoryLabel(selected, t) : ''"
      :error="actionError"
      :source-label="sourceKindLabel(source.kind)"
      :purpose="pluginPurpose"
      :is-upgrade="isUpgrade"
      :required-permissions="requiredPermissions"
      :action-busy="actionBusy"
      :detail-loading="detailLoading"
      :action-label="selected ? cardActionLabel(selected) : t('plugins.common.install')"
      @update:model-value="onInspectVisible"
      @action="onInspectAction"
      @inspect-permissions="onInspectPermissions"
    />

    <PluginRepositoriesModal
      v-model="repoModalOpen"
      @updated="onRepositoriesUpdated"
    />

    <PluginMarketplaceConfirmModal :catalog="catalog" />
  </div>
</template>

<style scoped src="../../components/plugins/plugin-catalog.css"></style>
<style scoped>
.marketplace-filter-stack {
  display: grid;
  gap: var(--space-3);
}

.catalog-sync {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.catalog-refresh-label { font-size: var(--text-sm); }
.marketplace-category { min-width: 0; font-size: var(--text-xs); color: var(--color-text-secondary); overflow-wrap: anywhere; }
@media (max-width: 680px) {
  .catalog-sync { display: none; }
}
@media (max-width: 380px) {
  .catalog-refresh-label { display: none; }
}
.marketplace-source-filter {
  display: grid;
  gap: var(--space-1-5);
}

.marketplace-source-filter__label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.marketplace-source-select {
  appearance: none;
  -webkit-appearance: none;
  width: 100%;
  min-height: var(--control-height-md);
  padding: 0 2rem 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background-color: var(--color-bg-surface);
  background-image: linear-gradient(45deg, transparent 50%, var(--color-text-muted) 50%),
    linear-gradient(135deg, var(--color-text-muted) 50%, transparent 50%);
  background-position: calc(100% - 0.9rem) 50%, calc(100% - 0.6rem) 50%;
  background-size: 5px 5px, 5px 5px;
  background-repeat: no-repeat;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.marketplace-source-select:hover {
  border-color: var(--color-border-control-hover);
}

.marketplace-source-select:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.marketplace-rows :deep(.resource-row__actions .btn) {
  min-width: 4.5rem;
  font-weight: var(--font-medium);
}
</style>

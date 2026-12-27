<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import InfoTip from '../../components/base/InfoTip.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import FilterToolbar from '../../components/base/FilterToolbar.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import ResourceList from '../../components/base/ResourceList.vue'
import ResourceRow from '../../components/base/ResourceRow.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import PluginMarketplaceInspectModal from '../../components/plugins/PluginMarketplaceInspectModal.vue'
import PluginRepositoriesModal from '../../components/plugins/PluginRepositoriesModal.vue'
import ViewToggle from '../../components/common/ViewToggle.vue'
import { usePluginListView } from '../../components/plugins/pluginListView.js'
import { useListFilterUrl } from '../../composables/useListFilterUrl'
import { useMarketplaceCatalog } from '../../composables/useMarketplaceCatalog'
import { useI18n } from '../../i18n/index.js'
import {
  packageSizeBytes,
  pluginCategory,
  pluginCategoryLabel,
  pluginVisual
} from '../../utils/pluginPresentation.js'

const PAGE_SIZE = 20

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

const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router: urlRouter,
  schema: {
    q: { key: 'q', type: 'string', baseline: '' },
    status: { key: 'status', type: 'enum', values: ['all', 'installed', 'updates'], baseline: 'all' },
    source: { key: 'source', type: 'string', baseline: 'all' },
    category: { key: 'category', type: 'enum', values: ['all', 'http', 'security', 'control', 'other'], baseline: 'all' },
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

const page = ref(1)
const catalogRef = ref(null)

function changePage(value) {
  page.value = value
  catalogRef.value?.scrollIntoView?.({ block: 'start' })
}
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
  nextStepHint,
  catalogUpdatedLabel,
  load,
  refreshCatalog,
  preparePackageDetail,
  showCatalogItem,
  startCardAction,
  isSelected,
  hasUpgradeVersionDiff,
  versionComparisonLabel,
  installedStatus,
  installedStatusCode,
  statusTone,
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
  return categoryFilter.value === 'all' || pluginCategory(item) === categoryFilter.value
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
  return [
    { value: 'all', label: t('plugins.marketplace.statusAll'), count: list.length },
    { value: 'installed', label: t('plugins.marketplace.statusInstalled'), count: installedCount },
    { value: 'updates', label: t('plugins.marketplace.statusUpdates'), count: updatesCount },
  ]
})

const categoryOptions = computed(() => {
  const list = sourceAndQueryFilteredPackages.value.filter(matchesStatus)
  const counts = { all: list.length, http: 0, security: 0, control: 0, other: 0 }
  for (const item of list) {
    const cat = pluginCategory(item)
    if (Object.hasOwn(counts, cat)) counts[cat] += 1
  }
  return [
    { value: 'all', label: t('plugins.marketplace.categories.all'), count: counts.all },
    { value: 'http', label: t('plugins.marketplace.categories.http'), count: counts.http },
    { value: 'security', label: t('plugins.marketplace.categories.security'), count: counts.security },
    { value: 'control', label: t('plugins.marketplace.categories.control'), count: counts.control },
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

const pagedPackages = computed(() => {
  const start = (page.value - 1) * PAGE_SIZE
  return filteredPackages.value.slice(start, start + PAGE_SIZE)
})

watch([query, statusFilter, sourceFilter, categoryFilter, sortBy], () => {
  page.value = 1
})

watch(() => filteredPackages.value.length, (total) => {
  const maxPage = Math.max(1, Math.ceil(total / PAGE_SIZE))
  if (page.value > maxPage) page.value = maxPage
})

function clearFilters() {
  setUrlFilter('q', '')
  setUrlFilter('status', 'all')
  setUrlFilter('source', 'all')
  setUrlFilter('category', 'all')
  setUrlFilter('sort', 'default', { immediate: true })
  page.value = 1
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

function removeChip(key) {
  if (key === 'source') sourceFilter.value = 'all'
  else if (key === 'category') categoryFilter.value = 'all'
  else if (key === 'sort') sortBy.value = 'default'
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
    <PageHeader :title="t('plugins.marketplace.title')" compact inline-actions>
      <template #leading>
        <RouterLink
          to="/plugins"
          class="back-link"
          :aria-label="t('plugins.list.title')"
          :title="t('plugins.list.title')"
        >
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
        </RouterLink>
      </template>
      <template #badge>
        <InfoTip :label="t('plugins.marketplace.title')" :content="t('plugins.marketplace.subtitle') + ' ' + catalogUpdatedLabel" />
      </template>
      <template #actions>
        <span class="catalog-sync visually-hidden" data-test="marketplace-catalog-updated-at">{{ catalogUpdatedLabel }}</span>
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
        </BaseButton>
        <BaseButton
          variant="secondary"
          class="catalog-primary"
          data-test="marketplace-repositories"
          :aria-label="t('plugins.marketplace.repositoriesBtn')"
          :title="t('plugins.marketplace.repositoriesBtn')"
          @click="openRepositories"
        >
          <span class="i-ph-git-branch" aria-hidden="true"></span>
          <span class="catalog-action-text">{{ t('plugins.marketplace.repositoriesBtn') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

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
            <label class="marketplace-source-filter">
              <span class="marketplace-source-filter__label">{{ t('plugins.marketplace.sortFilterAria') }}</span>
              <select
                v-model="sortBy"
                class="marketplace-source-select"
                :aria-label="t('plugins.marketplace.sortFilterAria')"
                data-test="marketplace-sort-filter"
              >
                <option
                  v-for="opt in sortOptions"
                  :key="opt.value"
                  :value="opt.value"
                >
                  {{ opt.label }}
                </option>
              </select>
            </label>
          </div>
        </template>
        <template #actions>
          <ViewToggle v-model:view="view" />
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
                <span class="catalog-icon" :class="pluginVisual(item).icon" :data-tone="pluginVisual(item).tone"></span>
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
                <span
                  v-if="installedStatusCode(item) === 'pending'"
                  class="catalog-pending"
                >{{ installedStatus(item) }}</span>
              </template>
              <template v-if="pluginBlurb(item) || view === 'card'" #subtitle>
                <p v-if="pluginBlurb(item)" class="catalog-description">{{ pluginBlurb(item) }}</p>
                <div v-if="view === 'card'" class="catalog-facts">
                  <span v-if="installedStatusCode(item) !== 'pending'">{{ installedStatus(item) }}</span>
                  <span v-if="pluginCategoryLabel(item, t)" data-test="marketplace-package-category">{{ pluginCategoryLabel(item, t) }}</span>
                </div>
              </template>
              <template #meta>
                <div class="catalog-facts">
                  <span
                    class="marketplace-version"
                  :class="{ 'marketplace-version--upgrade': hasUpgradeVersionDiff(item) }"
                    :data-test="hasUpgradeVersionDiff(item) ? 'marketplace-version-diff' : undefined"
                  >{{ versionComparisonLabel(item) }}</span>
                  <span v-if="packageSizeLabel(item)" data-test="marketplace-package-size">{{ packageSizeLabel(item) }}</span>
                  <span
                    class="marketplace-source"
                    :data-tone="item.source.kind === 'official' ? undefined : 'warning'"
                    :title="[sourceName(item.source), sourceKindLabel(item.source.kind)].filter(Boolean).join(' · ')"
                  >
                    <span v-if="item.source.kind !== 'official'" class="i-ph-git-branch" aria-hidden="true"></span>
                    <span class="marketplace-source-name" data-test="marketplace-source-name">{{ sourceName(item.source) || sourceKindLabel(item.source.kind) }}</span>
                    <span v-if="item.source.kind !== 'official' && sourceName(item.source)" class="visually-hidden">
                      {{ sourceKindLabel(item.source.kind) }}
                    </span>
                  </span>
                </div>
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
      :error="actionError"
      :source-label="sourceKindLabel(source.kind)"
      :purpose="pluginPurpose"
      :next-step="nextStepHint"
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
.back-link {
  display: inline-grid;
  place-items: center;
  color: var(--color-text-secondary);
  text-decoration: none;
  font-size: var(--text-lg);
  min-width: var(--control-height-md);
  height: var(--control-height-md);
  margin-left: calc(-1 * var(--space-2));
  border-radius: var(--radius-md);
}

.back-link:hover { background: var(--color-bg-hover); color: var(--color-primary); }
.catalog-sync { color: var(--color-text-tertiary); font-size: var(--text-xs); font-variant-numeric: tabular-nums; }
.catalog-pending { color: var(--color-warning); font-size: var(--text-xs); }
.marketplace-version { font-variant-numeric: tabular-nums; }
.marketplace-version--upgrade { color: var(--color-primary); }
.marketplace-source {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  max-width: 14rem;
}

.marketplace-source > [aria-hidden] { flex: none; }
.marketplace-source-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.marketplace-rows .catalog-facts { font-size: var(--text-xs); }
.marketplace-rows:not(.catalog-grid) .catalog-facts { justify-content: end; }
.marketplace-rows:not(.catalog-grid) :deep(.resource-row__actions) { min-width: 4.75rem; }
.marketplace-rows:not(.catalog-grid) :deep(.resource-row__meta) { flex: 0 1 37%; justify-content: end; }
.marketplace-filter-stack {
  display: grid;
  gap: var(--space-3);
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
  border: 1px solid var(--color-border-default);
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
  border-color: var(--color-border-strong);
  background-color: var(--color-bg-subtle);
}

.marketplace-source-select:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

@container plugin-page (max-width: 40rem) {
  .marketplace-rows:not(.catalog-grid) .catalog-facts { width: 100%; justify-content: start; }
  .marketplace-rows:not(.catalog-grid) :deep(.resource-row__actions) { min-width: 0; }
  .marketplace-rows:not(.catalog-grid) :deep(.resource-row__meta) { margin-top: var(--space-2); }
}

@media (max-width: 800px) {
  .catalog-sync { display: none; }
}
</style>

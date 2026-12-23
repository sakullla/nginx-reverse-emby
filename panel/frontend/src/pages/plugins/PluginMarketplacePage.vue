<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import BaseListCard from '../../components/base/BaseListCard.vue'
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
const repoModalOpen = ref(false)
const inspectVisible = ref(false)

const catalog = useMarketplaceCatalog()
const {
  loading,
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

function matchesSearchQuery(item, needle) {
  if (!needle) return true
  const haystack = [
    pluginTitle(item),
    item.plugin?.name,
    item.plugin?.id,
    item.plugin?.description,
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
  const list = queryFilteredPackages.value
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

const statusFilterOptions = computed(() => {
  const list = sourceAndQueryFilteredPackages.value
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
  const list = sourceAndQueryFilteredPackages.value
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

const statusAndCategoryFilteredPackages = computed(() => (
  sourceAndQueryFilteredPackages.value.filter((item) => {
    const code = installedStatusCode(item)
    if (statusFilter.value === 'installed' && code === 'not_installed') return false
    if (statusFilter.value === 'updates' && code !== 'upgrade') return false
    if (categoryFilter.value !== 'all' && pluginCategory(item) !== categoryFilter.value) return false
    return true
  })
))

const filteredPackages = computed(() => {
  const list = statusAndCategoryFilteredPackages.value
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
  setUrlFilter('q', '', { immediate: true })
  setUrlFilter('status', 'all', { immediate: true })
  setUrlFilter('source', 'all', { immediate: true })
  setUrlFilter('category', 'all', { immediate: true })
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
  <div class="plugin-marketplace-page">
    <PageHeader :title="t('plugins.marketplace.title')" :description="t('plugins.marketplace.subtitle')">
      <template #eyebrow>
        <RouterLink to="/plugins" class="back-link">{{ t('plugins.marketplace.backToInstalled') }}</RouterLink>
      </template>
      <template #actions>
        <span class="catalog-sync">
          <span class="i-ph-clock catalog-sync__icon" aria-hidden="true"></span>
          <span class="catalog-sync__time" data-test="marketplace-catalog-updated-at">{{ catalogUpdatedLabel }}</span>
        </span>
        <BaseButton
          variant="secondary"
          data-test="marketplace-catalog-refresh"
          :loading="catalogRefreshing"
          :disabled="catalogRefreshing || loading"
          @click="refreshCatalog"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
          <span>{{ catalogRefreshing ? t('plugins.marketplace.updatingCatalog') : t('plugins.marketplace.updateCatalog') }}</span>
        </BaseButton>
        <BaseButton
          variant="secondary"
          data-test="marketplace-repositories"
          @click="openRepositories"
        >
          <span class="i-ph-git-branch" aria-hidden="true"></span>
          <span>{{ t('plugins.marketplace.repositoriesBtn') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <FilterToolbar
      v-if="packages.length"
      class="marketplace-toolbar"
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
        <span class="marketplace-count" role="status">{{ t('plugins.marketplace.pluginsCount', { count: filteredPackages.length }) }}</span>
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
          <BaseButton variant="secondary" size="sm" @click="load({ silent: true })">{{ t('plugins.common.retry') }}</BaseButton>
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
          v-if="view === 'list'"
          class="marketplace-rows"
          :aria-label="t('plugins.marketplace.catalogAria')"
          data-test="marketplace-table"
        >
          <ResourceRow
            v-for="item in pagedPackages"
            :key="packageKey(item)"
            clickable
            tabindex="-1"
            :selected="isSelected(item)"
            :data-test="`marketplace-package-${item.plugin.id}`"
            @open="openMarketplaceInspect(item)"
          >
            <template #leading>
              <span
                class="marketplace-row__icon"
                :class="`marketplace-icon--${pluginVisual(item).tone}`"
                aria-hidden="true"
              >
                <span :class="pluginVisual(item).icon"></span>
              </span>
            </template>
            <template #title>
              <button
                class="marketplace-name-button"
                type="button"
                :title="pluginTitle(item)"
                :aria-label="t('plugins.marketplace.viewDetailsAria', { name: pluginTitle(item) })"
                @click="openMarketplaceInspect(item)"
              >{{ pluginTitle(item) }}</button>
            </template>
            <template #badges>
              <BaseBadge :tone="statusTone(item)" size="sm" dot>{{ installedStatus(item) }}</BaseBadge>
              <BaseBadge
                v-if="pluginCategoryLabel(item, t)"
                tone="neutral"
                size="sm"
                data-test="marketplace-package-category"
              >{{ pluginCategoryLabel(item, t) }}</BaseBadge>
            </template>
            <template v-if="pluginBlurb(item)" #subtitle>{{ pluginBlurb(item) }}</template>
            <template #meta>
              <span
                class="marketplace-version"
                :class="{ 'marketplace-version--upgrade': hasUpgradeVersionDiff(item) }"
                :data-test="hasUpgradeVersionDiff(item) ? 'marketplace-version-diff' : undefined"
              >{{ versionComparisonLabel(item) }}</span>
              <span
                v-if="packageSizeLabel(item)"
                class="marketplace-size"
                data-test="marketplace-package-size"
              >{{ packageSizeLabel(item) }}</span>
              <span class="marketplace-source">
                <BaseBadge :tone="item.source.kind === 'official' ? 'success' : 'warning'" size="sm">
                  {{ sourceKindLabel(item.source.kind) }}
                </BaseBadge>
                <span
                  v-if="sourceName(item.source)"
                  class="marketplace-source__name"
                  data-test="marketplace-source-name"
                  :title="sourceName(item.source)"
                >{{ sourceName(item.source) }}</span>
              </span>
            </template>
            <template #actions>
              <button
                type="button"
                :class="tableActionClass(item)"
                :data-test="`marketplace-card-action-${item.plugin.id}`"
                :disabled="actionBusy || detailLoading"
                @click="startCardAction(item)"
              >
                {{ detailLoading && isSelected(item) ? t('plugins.common.downloading') : cardActionLabel(item) }}
              </button>
            </template>
          </ResourceRow>
        </ResourceList>

        <section v-else class="plugin-marketplace-catalog" :aria-label="t('plugins.marketplace.catalogAria')">
          <BaseListCard
            v-for="item in pagedPackages"
            :key="packageKey(item)"
            class="marketplace-card"
            :class="{ 'marketplace-card--active': isSelected(item) }"
            clickable
            :data-test="`marketplace-package-${item.plugin.id}`"
            @click="openMarketplaceInspect(item)"
          >
            <template #header-left>
              <span
                class="marketplace-card__icon"
                :class="`marketplace-icon--${pluginVisual(item).tone}`"
                aria-hidden="true"
              >
                <span :class="pluginVisual(item).icon"></span>
              </span>
              <span class="marketplace-card__heading">
                <span class="marketplace-card__name" :title="pluginTitle(item)">{{ pluginTitle(item) }}</span>
                <span class="marketplace-card__meta">
                  <span
                    class="marketplace-version"
                    :class="{ 'marketplace-version--upgrade': hasUpgradeVersionDiff(item) }"
                    :data-test="hasUpgradeVersionDiff(item) ? 'marketplace-version-diff' : undefined"
                  >{{ versionComparisonLabel(item) }}</span>
                  <span
                    v-if="packageSizeLabel(item)"
                    class="marketplace-size"
                    data-test="marketplace-package-size"
                  >{{ packageSizeLabel(item) }}</span>
                  <BaseBadge
                    v-if="pluginCategoryLabel(item, t)"
                    tone="neutral"
                    size="sm"
                    data-test="marketplace-package-category"
                  >{{ pluginCategoryLabel(item, t) }}</BaseBadge>
                </span>
              </span>
            </template>
            <template #header-right>
              <BaseBadge :tone="statusTone(item)" size="sm" dot>{{ installedStatus(item) }}</BaseBadge>
            </template>
            <p v-if="pluginBlurb(item)" class="marketplace-card__blurb">{{ pluginBlurb(item) }}</p>
            <template #footer>
              <div class="marketplace-source">
                <BaseBadge :tone="item.source.kind === 'official' ? 'success' : 'warning'" size="sm">
                  {{ sourceKindLabel(item.source.kind) }}
                </BaseBadge>
                <span
                  v-if="sourceName(item.source)"
                  class="marketplace-source__name"
                  data-test="marketplace-source-name"
                  :title="sourceName(item.source)"
                >{{ sourceName(item.source) }}</span>
              </div>
              <div class="marketplace-card__actions">
                <button
                  type="button"
                  class="btn btn--ghost btn--sm"
                  :aria-label="t('plugins.marketplace.viewDetailsAria', { name: pluginTitle(item) })"
                  @click.stop="openMarketplaceInspect(item)"
                >
                  {{ t('plugins.marketplace.detailsBtn') }}
                </button>
                <button
                  type="button"
                  :class="tableActionClass(item)"
                  :data-test="`marketplace-card-action-${item.plugin.id}`"
                  :disabled="actionBusy || detailLoading"
                  @click.stop.prevent="startCardAction(item)"
                >
                  {{ detailLoading && isSelected(item) ? t('plugins.common.downloading') : cardActionLabel(item) }}
                </button>
              </div>
            </template>
          </BaseListCard>
        </section>

        <ListPagination
          v-model:page="page"
          :page-size="PAGE_SIZE"
          :total="filteredPackages.length"
        />
      </template>
    </template>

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
      :status-tone="selected ? statusTone(selected) : 'neutral'"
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

<style scoped>
.plugin-marketplace-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-marketplace-page :deep(.page-header) {
  margin-bottom: 0;
}

.back-link {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: color var(--duration-fast) var(--ease-default);
}

.back-link:hover {
  color: var(--color-primary);
}

.back-link:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.catalog-sync {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 0.25rem var(--space-2-5);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.catalog-sync__icon {
  font-size: 0.875rem;
  opacity: 0.8;
}

.catalog-sync__time {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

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
  width: 100%;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default);
}

.marketplace-source-select:hover {
  border-color: var(--color-border-strong, var(--color-primary));
}

.marketplace-source-select:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.marketplace-row__icon {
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

.marketplace-icon--warning {
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
}

.marketplace-icon--success {
  background: var(--color-success-50, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.marketplace-icon--info {
  background: color-mix(in srgb, var(--color-info, var(--color-primary)) 12%, transparent);
  color: var(--color-info, var(--color-primary));
}

.marketplace-count {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.marketplace-load-error {
  margin: 0;
}

.marketplace-name-button {
  min-width: 0;
  max-width: 100%;
  padding: 0;
  overflow: hidden;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.marketplace-name-button:hover {
  color: var(--color-primary);
}

.marketplace-name-button:focus-visible {
  outline: none;
  border-radius: var(--radius-xs, 4px);
  box-shadow: var(--shadow-focus);
}

.marketplace-version,
.marketplace-size {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.marketplace-version--upgrade {
  color: var(--color-warning-text, var(--color-warning));
  font-weight: var(--font-semibold);
}

.marketplace-source {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.marketplace-source__name {
  min-width: 0;
  max-width: 10rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.plugin-marketplace-catalog {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 19rem), 1fr));
  gap: var(--space-4);
  align-items: stretch;
}

.marketplace-card {
  min-width: 0;
}

.marketplace-card--active {
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-primary) 45%, transparent), var(--shadow-surface);
}

.marketplace-card :deep(.base-list-card__header-left) {
  flex-wrap: nowrap;
  flex: 1;
  min-width: 0;
  gap: var(--space-2-5);
}

.marketplace-card__icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 1.25rem;
}

.marketplace-card__heading {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.marketplace-card__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.marketplace-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.marketplace-card__blurb {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.marketplace-card :deep(.base-list-card__footer) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.marketplace-card__actions {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

@media (max-width: 640px) {
  .catalog-sync__time {
    flex-basis: 100%;
    order: 10;
  }

  .marketplace-count {
    display: none;
  }

  .marketplace-rows .marketplace-source__name {
    max-width: 8rem;
  }
}
</style>

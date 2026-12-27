<template>
  <div
    ref="pageRef"
    class="services-list-page"
    :class="{ 'services-list-page--selecting': bulkMode }"
    data-testid="services-list-page"
    :aria-busy="isLoading || isRefetching ? 'true' : undefined"
  >
    <!-- One-line header: the page explanation sits behind an InfoTip so the
         list starts higher. -->
    <PageHeader :title="t('serviceShell.list.title')" compact>
      <template #badge>
        <InfoTip
          :label="t('serviceCenter.list.aboutPage')"
          :content="t('serviceCenter.list.pageDescription')"
          placement="bottom"
          data-testid="services-page-info"
        />
      </template>
      <template #actions>
        <BaseButton
          v-if="items.length > 0 || bulkMode"
          :disabled="batchBusy"
          :variant="bulkMode ? 'secondary' : 'ghost'"
          size="md"
          class="services-list-page__bulk-toggle"
          :aria-pressed="bulkMode"
          :aria-label="bulkMode ? t('serviceCenter.actions.exitBulk') : t('serviceCenter.actions.bulkMode')"
          :title="bulkMode ? t('serviceCenter.actions.exitBulk') : t('serviceCenter.actions.bulkMode')"
          data-testid="services-bulk-toggle"
          @click="toggleBulkMode"
        >
          <span :class="bulkMode ? 'i-ph-x' : 'i-ph-checks'" aria-hidden="true"></span>
          <span class="services-list-page__bulk-label">{{ bulkMode ? t('serviceCenter.actions.exitBulk') : t('serviceCenter.actions.bulkMode') }}</span>
        </BaseButton>
        <BaseButton v-if="!trulyEmpty" variant="primary" class="services-list-page__create" data-testid="services-create" @click="openCreateWorkbench()">
          <span class="services-list-page__plus i-ph-plus-bold" aria-hidden="true"></span>
          {{ t('serviceShell.list.create') }}
        </BaseButton>
      </template>
    </PageHeader>

    <!-- Needs-upgrade notice: one thin line, dismissible for this session -->
    <div
      v-if="showUpgradeNotice && !trulyEmpty"
      class="services-list-page__notice"
      role="status"
      data-testid="services-upgrade-banner"
    >
      <span class="services-list-page__notice-icon i-ph-arrow-circle-up" aria-hidden="true"></span>
      <span class="services-list-page__notice-text">
        {{ t('serviceCenter.list.upgradeNotice', { count: upgradeCount }) }}
      </span>
      <RouterLink class="services-list-page__notice-link" to="/agents" data-testid="services-upgrade-link">
        {{ t('serviceCenter.needsUpgrade.viewGuide') }}
      </RouterLink>
      <button
        type="button"
        class="services-list-page__notice-close"
        :aria-label="t('serviceCenter.list.dismissNotice')"
        :title="t('serviceCenter.list.dismissNotice')"
        data-testid="services-upgrade-dismiss"
        @click="dismissUpgradeNotice"
      >
        <span class="i-ph-x" aria-hidden="true"></span>
      </button>
    </div>

    <template v-if="!trulyEmpty">
      <!-- Search, kind segments with filter-aware counts, chips, views, attention, view mode -->
      <FilterToolbar
        :search="searchText"
        class="services-list-page__toolbar"
        :search-placeholder="t('serviceCenter.filters.searchPlaceholder')"
        :search-label="t('serviceCenter.filters.searchAria')"
        :search-hint="t('serviceCenter.filters.searchAria')"
        search-shortcut="/"
        :segment="kind"
        :segments="kindOptions"
        :segment-label="t('serviceShell.list.kindAria')"
        :chips="activeChips"
        data-testid="services-filters"
        @update:search="handleSearchInput"
        @update:segment="setKind"
        @remove-chip="removeChip"
        @clear-all="clearFilters"
      >
        <template #after-segments>
          <button
            v-if="showAttentionPill"
            type="button"
            class="services-list-page__attention-pill"
            :class="{ 'services-list-page__attention-pill--active': isAttentionActive }"
            :aria-pressed="isAttentionActive ? 'true' : 'false'"
            :aria-label="t('serviceCenter.filters.attentionPill', { count: attentionCount })"
            :title="t('serviceCenter.filters.attentionAria')"
            data-testid="services-attention-filter"
            @click="toggleAttentionFilter"
          >
            <span class="services-list-page__attention-icon" :class="isAttentionActive ? 'i-ph-x' : 'i-ph-warning-circle'" aria-hidden="true"></span>
            <span class="services-list-page__attention-label">{{ t('serviceCenter.filters.attentionPill', { count: attentionCount }) }}</span>
            <span class="services-list-page__attention-short" aria-hidden="true">{{ attentionCount }}</span>
          </button>
        </template>
        <template #actions>
          <!-- Active filters remain removable when the full panel is collapsed. -->
          <button
            type="button"
            class="services-list-page__filter-toggle"
            :title="t('serviceCenter.filters.panelTitle')"
            :aria-label="filterButtonLabel"
            :class="{ 'services-list-page__filter-toggle--active': activeChips.length > 0 || filtersOpen }"
            :aria-expanded="filtersOpen ? 'true' : 'false'"
            aria-controls="services-filter-row"
            data-testid="services-filter-toggle"
            @click="filtersOpen = !filtersOpen"
          >
            <span class="i-ph-funnel-simple" aria-hidden="true"></span>
            <span class="services-list-page__filter-toggle-label">{{ t('serviceCenter.filters.toggle') }}</span>
          </button>

          <ServiceSavedViews
            :query="currentViewQuery"
            :labels="nodeLabels"
            :sort-options="sortOptions"
            @apply="applySavedView"
          />

          <ViewToggle
            :view="viewMode"
            card-value="cards"
            test-prefix="services-view"
            data-testid="services-view-toggle"
            @update:view="setViewMode"
          />
        </template>
        <template v-if="showFilterSummary && !isLoading && !isError && items.length" #summary>
          <div class="services-list-page__summary">
            <span role="status" class="services-list-page__summary-text" data-testid="services-search-summary">
              {{ resultsChanging ? t('common.loading') : filterSummaryText }}
            </span>
            <button
              type="button"
              class="services-list-page__summary-reset"
              data-testid="services-summary-reset"
              @click="clearFilters"
            >
              <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
              {{ t('serviceCenter.actions.resetFilters') }}
            </button>
          </div>
        </template>
      </FilterToolbar>

      <!-- Filters: server-side; shown when the 筛选 toggle is open -->
      <div
        id="services-filter-row"
        class="services-list-page__filters"
        :class="{ 'services-list-page__filters--collapsed': !filtersOpen }"
        role="group"
        :aria-label="t('serviceCenter.filters.panelTitle')"
        data-testid="services-filter-row"
        @keydown.escape="closeFilters"
      >
        <div class="services-list-page__filters-grid">
          <div class="services-list-page__filter">
            <span class="services-list-page__filter-label">{{ t('serviceCenter.fields.entryNode') }}</span>
            <NodePicker
              :model-value="agentFilter"
              kind="services_filter_entry"
              :placeholder="t('serviceCenter.filters.allNodes')"
              :aria-label="t('serviceCenter.filters.nodeAria')"
              data-testid="services-filter-agent"
              @update:model-value="setQueryFilter('agent_id', $event)"
            />
          </div>
          <div class="services-list-page__filter">
            <span class="services-list-page__filter-label">{{ t('serviceCenter.filters.viaNode') }}</span>
            <NodePicker
              :model-value="viaAgentFilter"
              kind="services_filter_via"
              :placeholder="t('serviceCenter.filters.allNodes')"
              :aria-label="t('serviceCenter.filters.viaNodeAria')"
              data-testid="services-filter-via"
              @update:model-value="setQueryFilter('via_agent_id', $event)"
            />
          </div>
          <div class="services-list-page__filter">
            <span class="services-list-page__filter-label">{{ t('serviceCenter.fields.status') }}</span>
            <BaseSelect
              :model-value="statusFilter"
              :options="statusOptions"
              :aria-label="t('serviceCenter.filters.statusAria')"
              data-testid="services-filter-status"
              @update:model-value="setQueryFilter('status', $event)"
            />
          </div>
          <div class="services-list-page__filter">
            <span class="services-list-page__filter-label">{{ t('serviceCenter.fields.tags') }}</span>
            <BaseSelect
              :model-value="tagFilter"
              :options="tagOptions"
              :aria-label="t('serviceCenter.filters.tagAria')"
              data-testid="services-filter-tag"
              @update:model-value="setQueryFilter('tag', $event)"
            />
          </div>
          <div class="services-list-page__filter">
            <span class="services-list-page__filter-label">{{ t('serviceCenter.filters.sortLabel') }}</span>
            <BaseSelect
              :model-value="sortKey"
              :options="sortOptions"
              :aria-label="t('serviceCenter.filters.sortAria')"
              data-testid="services-filter-sort"
              @update:model-value="setQueryFilter('sort', $event)"
            />
          </div>
        </div>
      </div>
    </template>

    <!-- Batch partial failure details -->
    <BaseCallout
      v-if="batchFailureNotice"
      ref="batchReport"
      tabindex="-1"
      live
      tone="warning"
      compact
      :title="t('serviceCenter.list.batchPartialTitle', { succeeded: batchFailureNotice.succeeded, failed: batchFailureNotice.failed })"
      data-testid="services-batch-failure-notice"
    >
      <ul class="services-list-page__batch-errors">
        <li v-for="entry in batchFailureNotice.items" :key="entry.id">
          <strong>{{ entry.name }}</strong>
          <span v-if="entry.error"> — {{ entry.error }}</span>
        </li>
      </ul>
      <template #actions>
        <BaseButton
          v-if="retryTargets.length"
          :disabled="batchBusy || resultsChanging"
          variant="secondary"
          size="sm"
          :loading="batchMutation.isPending.value"
          data-testid="services-batch-retry-failed"
          @click="retryFailedBatch"
        >
          {{ t('serviceCenter.actions.retryFailed') }} ({{ retryTargets.length }})
        </BaseButton>
        <BaseButton
          variant="ghost"
          size="sm"
          data-testid="services-batch-dismiss"
          @click="batchFailureNotice = null"
        >
          {{ t('serviceCenter.actions.dismiss') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <ErrorState
      v-if="isError"
      :title="t('serviceCenter.list.loadErrorTitle')"
      :message="loadErrorMessage"
      @retry="refetch"
    />

    <SkeletonList v-else-if="(isLoading || resultsChanging || pageOutOfRange) && !items.length" :rows="8" />

    <ErrorState
      v-else-if="trulyEmpty && failedFleetQueries.length"
      :title="t('overview.onboarding.checkTitle')"
      :message="t('overview.onboarding.checkHint')"
      :retry-label="t('common.retry')"
      data-testid="services-fleet-error"
      @retry="retryFleet"
    />
    <SkeletonList v-else-if="trulyEmpty && (!fleet.loaded.value || !fleet.upgradeKnown.value || starterUpgrades.isLoading.value)" :rows="3" />
    <EmptyState
      v-else-if="trulyEmpty && nodeIssue"
      illustration="nodes"
      :title="t('overview.onboarding.' + nodeIssue + 'Title')"
      :description="t('overview.onboarding.' + nodeIssue + 'Hint')"
      data-testid="services-node-required"
    >
      <template #action>
        <BaseButton
          :to="{ path: '/agents', query: { from: 'services', ...(nodeIssue === 'offline' ? { status: 'offline' } : {}) } }"
        >
          {{ t('overview.onboarding.' + nodeIssue + 'Action') }}
        </BaseButton>
      </template>
    </EmptyState>
    <ServiceStarters
      v-else-if="trulyEmpty"
      data-testid="services-empty"
      @choose="openCreateWorkbench"
    />

    <EmptyState
      v-else-if="!items.length"
      compact
      illustration="search"
      :title="filteredEmptyTitle"
      :description="filteredEmptyDesc"
      data-testid="services-filtered-empty"
    >
      <template #action>
        <div class="services-list-page__empty-actions">
          <BaseButton variant="secondary" size="sm" data-testid="services-empty-clear-btn" @click="clearAllConditions">
            {{ t('serviceCenter.actions.clearFilters') }}
          </BaseButton>
          <BaseButton variant="primary" size="sm" data-testid="services-empty-create-btn" @click="openCreateWorkbench()">
            <span class="services-list-page__plus i-ph-plus-bold" aria-hidden="true"></span>
            {{ t('serviceShell.list.create') }}
          </BaseButton>
        </div>
      </template>
    </EmptyState>

    <template v-else>
      <div
        v-if="viewMode === 'list'"
        ref="listStart"
        tabindex="-1"
        class="services-list-page__list-wrap"
        :class="{
          'services-list-page__list-wrap--no-traffic': !trafficStatsEnabled,
          'services-list-page__list-wrap--fetching': isRefetching
        }"
      >
        <div v-if="isRefetching" class="services-list-page__progress" aria-hidden="true" data-testid="services-refetch-bar"></div>
        <ResourceList
          :aria-label="t('serviceCenter.list.tableAria')"
          class="services-list-page__list"
          data-testid="services-data-table"
        >
          <template #header>
            <div
              class="services-list-page__columns"
              :class="{ 'services-list-page__columns--selectable': bulkMode }"
              data-testid="services-list-columns"
            >
              <span v-if="bulkMode" class="services-list-page__col-check">
                <input
                  type="checkbox"
                  class="services-list-page__select-all-box"
                  :checked="allPageSelected"
                  :disabled="batchBusy || resultsChanging"
                  :indeterminate.prop="somePageSelected && !allPageSelected"
                  :aria-label="t('serviceCenter.list.selectAllAria')"
                  data-testid="services-select-all-checkbox"
                  @change="toggleSelectAllPage"
                />
              </span>
              <button
                v-for="column in sortableColumns"
                :key="column.value"
                type="button"
                class="services-list-page__col-sort"
                :class="{ 'services-list-page__col-sort--active': sortKey === column.value }"
                :aria-label="t('serviceCenter.list.sortColumnAria', { column: column.label })"
                :aria-pressed="sortKey === column.value"
                :data-testid="`services-sort-col-${column.value}`"
                @click="toggleColumnSort(column.value)"
              >
                <span>{{ column.label }}</span>
                <span
                  class="services-list-page__col-sort-icon"
                  :class="sortKey === column.value ? 'i-ph-sort-ascending' : 'i-ph-caret-up-down'"
                  aria-hidden="true"
                ></span>
              </button>
              <span>{{ t('serviceCenter.fields.backends') }}<span class="services-list-page__col-joined"> · {{ t('serviceCenter.fields.entryNode') }}</span></span>
              <span class="services-list-page__col-wide">{{ t('serviceCenter.fields.entryNode') }}</span>
              <span v-if="trafficStatsEnabled" class="services-list-page__col-right">{{ t('serviceCenter.fields.cycleTraffic') }}<span class="services-list-page__col-joined"> · {{ t('serviceCenter.list.shortCert') }}</span></span>
              <span :class="{ 'services-list-page__col-wide': trafficStatsEnabled }">{{ t('serviceCenter.list.columnCertificate') }}</span>
              <span class="services-list-page__col-right">{{ t('serviceCenter.list.columnActions') }}</span>
            </div>
          </template>
          <ServiceListRow
            v-for="service in items"
            :key="service.id"
            :service="service"
            :entry-agents="entryAgents"
            :single-node="singleNode"
            :traffic-stats-enabled="trafficStatsEnabled"
            :selectable="bulkMode"
            :selected="selectedIds.includes(service.id)"
            :toggling="togglingIds.has(service.id) || retryingIds.has(service.id)"
            :retrying="retryingIds.has(service.id)"
            :inert="resultsChanging || batchBusy || undefined"
            @toggle-select="toggleSelectId"
            @toggle-enabled="handleToggleEnabled"
            @edit="openEditWorkbench"
            @clone="openCloneWorkbench"
            @diagnose="goToDiagnostics"
            @retry="handleRetryService"
            @delete="openSingleDelete"
            @select-tag="setQueryFilter('tag', $event)"
            @select-node="setQueryFilter('agent_id', $event)"
            @open-traffic="goToTraffic"
          />
        </ResourceList>
      </div>

      <div
        v-else
        ref="listStart"
        tabindex="-1"
        class="services-list-page__grid"
        :class="{ 'services-list-page__grid--fetching': isRefetching }"
        data-testid="services-cards-grid"
      >
        <ServiceCard
          v-for="service in items"
          :key="service.id"
          :service="service"
          :entry-agents="entryAgents"
          :single-node="singleNode"
          :traffic-stats-enabled="trafficStatsEnabled"
          :selectable="bulkMode"
          :selected="selectedIds.includes(service.id)"
          :toggling="togglingIds.has(service.id) || retryingIds.has(service.id)"
          :retrying="retryingIds.has(service.id)"
          :inert="resultsChanging || batchBusy || undefined"
          @toggle-select="toggleSelectId"
          @toggle-enabled="handleToggleEnabled"
          @edit="openEditWorkbench"
          @clone="openCloneWorkbench"
          @diagnose="goToDiagnostics"
          @retry="handleRetryService"
          @delete="openSingleDelete"
          @select-tag="setQueryFilter('tag', $event)"
          @select-node="setQueryFilter('agent_id', $event)"
          @open-traffic="goToTraffic"
        />
      </div>

      <BulkActionBar
        v-if="bulkMode || selectedIds.length > 0"
        :count="selectedIds.length"
        :busy="batchBusy || resultsChanging"
        :all-selected="allPageSelected"
        :indeterminate="somePageSelected && !allPageSelected"
        show-select-all
        @toggle-all="toggleSelectAllPage"
        @enable="runBatchAction('enable')"
        @disable="runBatchAction('disable')"
        @delete="openBatchDelete()"
        @cancel="exitBulkMode"
      />

      <ListPagination
        class="services-list-page__pagination"
        data-testid="services-pagination"
        test-prefix="services"
        :page="page"
        :page-size="pageSize"
        :total="total"
        :summary="t('serviceCenter.list.summaryCount', { total, page, totalPages })"
        :busy="resultsChanging || batchBusy"
        @update:page="setPage"
      >
        <template #settings>
          <BaseSelect
            :model-value="String(pageSize)"
            :options="pageSizeOptions"
            size="sm"
            :disabled="batchBusy"
            :aria-label="t('serviceCenter.list.pageSizeAria')"
            data-testid="services-page-size"
            @update:model-value="setPageSize"
          />
        </template>
      </ListPagination>
    </template>

    <ServiceActionPreview ref="actionPreview" />
    <ServiceDeleteModal
      :services="deleteTargets"
      :submitting="deleteSubmitting"
      :error="deleteError"
      @cancel="closeDeleteModal"
      @confirm="confirmDelete"
    />

    <ServiceWorkbenchDrawer
      v-if="workbenchMounted"
      v-model="workbenchOpen"
      :mode="workbenchMode"
      :service="workbenchService"
      :initial-kind="workbenchInitialKind"
      :initial-template="workbenchInitialTemplate"
      :initial-entry-agent-id="workbenchInitialEntryAgentId"
    />
  </div>
</template>

<script setup>
import ServiceActionPreview from '../../components/service/editor/ServiceActionPreview.vue'
import { writeOptions, batchInput, serviceActionInput } from '../../components/service/editor/serviceChanges'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  BaseButton,
  BaseCallout,
  BaseSelect,
  EmptyState,
  ErrorState,
  FilterToolbar,
  InfoTip,
  PageHeader,
  ResourceList,
  SkeletonList
} from '../../components/base'
import BulkActionBar from '../../components/common/BulkActionBar.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import NodePicker from '../../components/pickers/NodePicker.vue'
import ServiceCard from '../../components/service/list/ServiceCard.vue'
import ServiceDeleteModal from '../../components/service/list/ServiceDeleteModal.vue'
import ServiceListRow from '../../components/service/list/ServiceListRow.vue'
import ViewToggle from '../../components/common/ViewToggle.vue'
import ServiceSavedViews from '../../components/service/list/ServiceSavedViews.vue'
import { serviceCanDiagnose, serviceDisplayName } from '../../components/service/list/servicePresenter.js'
import { viewQueryFromRoute } from '../../components/service/list/savedViews.js'
import ServiceStarters from '../../components/service/list/ServiceStarters.vue'
import { useQuery } from '@tanstack/vue-query'
import { agentOptionsQueryOptions } from '../../hooks/useAgentOptions'
import { onboardingNodeIssue, ATTENTION_NODES_PAGE_SIZE } from '../../components/dashboard/fleetQueries'
import { agentsFromServices, useAgentFleet, useAgentLookup } from '../../components/service/serviceAgents.js'

const ServiceWorkbenchDrawer = defineAsyncComponent(() => import('../../components/service/workbench/ServiceWorkbenchDrawer.vue'))
import {
  useBatchServices,
  useDeleteService,
  usePatchService,
  useRetryService,
  useServices
} from '../../hooks/useServices.js'
import { useDebouncedRef } from '../../hooks/useDebouncedRef.js'
import { useSystemInfo } from '../../hooks/useSystemInfo.js'
import { hasOpenModal } from '../../composables/useModalStack.js'
import { SERVICE_ATTENTION_STATUS, SERVICE_STATUSES } from '../../api/serviceModel.js'
import { messageStore } from '../../stores/messages.js'
import { useI18n } from '../../i18n'

const KINDS = ['all', 'web', 'port']
const VIEW_MODE_KEY = 'nre_services_view_mode'
const UPGRADE_NOTICE_KEY = 'nre_services_upgrade_notice_dismissed'
const DEFAULT_SORT = 'id'
const DEFAULT_PAGE_SIZE = 50
const PAGE_SIZES = [20, 50, 100]

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const pageRef = ref(null)

function queryString(key) {
  const raw = route.query?.[key]
  const value = Array.isArray(raw) ? raw[0] : raw
  return value == null ? '' : String(value).trim()
}

// ---- Filter state lives in the URL ----

const kind = computed(() => {
  const raw = queryString('kind')
  return KINDS.includes(raw) ? raw : 'all'
})
// agent_id (and the legacy agentId) mean the entry node only.
const agentFilter = computed(() => queryString('agent_id') || queryString('agentId'))
const viaAgentFilter = computed(() => queryString('via_agent_id'))
const statusFilter = computed(() => queryString('status'))
const tagFilter = computed(() => queryString('tag'))
const qParam = computed(() => queryString('q'))
const sortKey = computed(() => queryString('sort') || DEFAULT_SORT)
const page = computed(() => {
  const n = Number(queryString('page'))
  return Number.isInteger(n) && n > 0 ? n : 1
})
const pageSize = computed(() => {
  const n = Number(queryString('page_size'))
  return PAGE_SIZES.includes(n) ? n : DEFAULT_PAGE_SIZE
})

// Search: typed text updates the URL after 250ms; URL changes update the box.
const searchText = ref(qParam.value)
const currentViewQuery = computed(() => viewQueryFromRoute({ ...route.query, q: searchText.value }))
const debouncedSearch = useDebouncedRef(searchText)
watch(debouncedSearch, (next) => {
  const value = String(next || '').trim()
  if (value !== qParam.value) updateQuery({ q: value })
})
watch(qParam, (next) => {
  if (next !== String(searchText.value || '').trim()) searchText.value = next
})

// 'list' (dense rows, default) or 'cards'. The former 'table' value maps to list.
function readViewMode() {
  try {
    return localStorage.getItem(VIEW_MODE_KEY) === 'cards' ? 'cards' : 'list'
  } catch {
    return 'list'
  }
}

const viewMode = ref(readViewMode())

function setViewMode(next) {
  viewMode.value = next === 'cards' ? 'cards' : 'list'
  try {
    localStorage.setItem(VIEW_MODE_KEY, viewMode.value)
  } catch {
    // ignore storage errors
  }
}

// ---- Queries: one paged /services request carries items (with cycle
// traffic and node names), filter-aware counts and tag facets. ----

const servicesQuery = useServices({
  kind: computed(() => (kind.value === 'all' ? '' : kind.value)),
  agentId: agentFilter,
  viaAgentId: viaAgentFilter,
  status: statusFilter,
  tag: tagFilter,
  q: qParam,
  page,
  pageSize,
  sort: sortKey,
  facets: ['tags']
})
const systemInfoQuery = useSystemInfo()
// Fleet size (single-node de-noising) and nodes needing an upgrade: two
// one-row /agents/options pages, never the full /agents list.
const fleet = useAgentFleet({ withUpgrade: true })
// Names for the entry/via node chips (the pickers resolve their own).
const filterNodes = useAgentLookup(computed(() => [agentFilter.value, viaAgentFilter.value]))

const listData = computed(() => servicesQuery.data.value || { items: [], total: 0, page: 1, page_size: DEFAULT_PAGE_SIZE, counts: { all: 0, web: 0, port: 0, attention: 0 } })
const items = computed(() => listData.value.items || [])
// Resolve port hosts with one page-scoped lookup. Never request all agents
// or issue one request per service.
const portNodes = useAgentLookup(computed(() => items.value
  .filter(item => item.kind === 'port')
  .map(item => item.entry_agent_id)))
const entryAgents = portNodes.agents
const total = computed(() => Number(listData.value.total) || 0)
const counts = computed(() => listData.value.counts || { all: 0, web: 0, port: 0, attention: 0 })
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const isLoading = computed(() => servicesQuery.isLoading.value)
const isRefetching = computed(() => Boolean(servicesQuery.isFetching?.value) && !servicesQuery.isLoading.value)
const resultsChanging = computed(() => servicesQuery.isPlaceholderData.value)
const isError = computed(() => servicesQuery.isError.value)
const loadErrorMessage = computed(() => servicesQuery.error.value?.message || '')
const refetch = () => servicesQuery.refetch()

const singleNode = computed(() => fleet.singleNode.value === true)
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)
const upgradeCount = computed(() => fleet.upgradeTotal.value)

const nodeLabels = computed(() => {
  const labels = {}
  for (const agent of [...agentsFromServices(items.value), ...filterNodes.agents.value]) {
    labels[agent.id] = agent.name || agent.id
  }
  return labels
})

// Counts follow every filter except kind (server-side).
const attentionCount = computed(() => {
  const raw = counts.value?.attention
  return raw != null && Number.isFinite(Number(raw)) ? Math.max(0, Number(raw)) : 0
})
const isAttentionActive = computed(() => statusFilter.value === SERVICE_ATTENTION_STATUS)
const showAttentionPill = computed(() => attentionCount.value > 0 || isAttentionActive.value)

// Upgrade notice: dismissed per session for the current number of affected nodes.
function readDismissedNotice() {
  try {
    return sessionStorage.getItem(UPGRADE_NOTICE_KEY) || ''
  } catch {
    return ''
  }
}
const dismissedNotice = ref(readDismissedNotice())
const showUpgradeNotice = computed(() => (
  upgradeCount.value > 0 && dismissedNotice.value !== String(upgradeCount.value)
))

function dismissUpgradeNotice() {
  dismissedNotice.value = String(upgradeCount.value)
  try {
    sessionStorage.setItem(UPGRADE_NOTICE_KEY, dismissedNotice.value)
  } catch {
    // ignore storage errors
  }
}

// ---- Mutations & local UI state ----

const patchMutation = usePatchService()
const retryMutation = useRetryService()
const deleteMutation = useDeleteService({ notify: false })
const batchMutation = useBatchServices()

const togglingIds = ref(new Set())
const retryingIds = ref(new Set())
const listStart = ref(null)
const bulkMode = ref(false)
const actionPreview = ref(null)
const selectedIds = ref([])
const batchFailureNotice = ref(null)
const batchReport = ref(null)
const reviewingBatch = ref(false)
const deleteTargets = ref(null)
const deleteError = ref('')
const deleteSubmitting = ref(false)
const batchBusy = computed(() => reviewingBatch.value || batchMutation.isPending.value || deleteSubmitting.value)
const selectedServices = computed(() => items.value.filter(item => selectedIds.value.includes(item.id)))
const retryTargets = computed(() => {
  const failed = new Set(batchFailureNotice.value?.items.map(item => item.id))
  return selectedServices.value.filter(item => failed.has(item.id))
})

// Workbench drawer (mounted on first open)
const workbenchMounted = ref(false)
const workbenchOpen = ref(false)
const workbenchMode = ref('create')
const workbenchService = ref(null)
const workbenchInitialKind = ref('web')
const workbenchInitialTemplate = ref('')
const workbenchInitialEntryAgentId = ref('')

async function openWorkbench({ mode = 'create', service = null, initialKind = '', initialTemplate = '', initialEntryAgentId = '' } = {}) {
  workbenchMode.value = mode
  workbenchService.value = service
  workbenchInitialKind.value = initialKind || (kind.value === 'all' ? 'web' : kind.value)
  workbenchInitialTemplate.value = initialTemplate || ''
  workbenchInitialEntryAgentId.value = String(initialEntryAgentId || '').trim()
  if (!workbenchMounted.value) {
    workbenchMounted.value = true
    await nextTick()
  }
  workbenchOpen.value = true
}

function openCreateWorkbench({ kind: targetKind = '', templateId = '' } = {}) {
  openWorkbench({
    mode: 'create',
    service: null,
    initialKind: targetKind || (kind.value === 'all' ? 'web' : kind.value),
    initialTemplate: templateId,
    initialEntryAgentId: agentFilter.value
  })
}

function openEditWorkbench(service) {
  if (!service) return
  openWorkbench({ mode: 'edit', service })
}

function openCloneWorkbench(service) {
  if (!service) return
  openWorkbench({ mode: 'clone', service })
}

watch(items, (nextItems) => {
  const valid = new Set(nextItems.map((item) => item.id))
  selectedIds.value = selectedIds.value.filter((id) => valid.has(id))
})

// Selections belong to the current page of results. A delayed response from
// an earlier page must never re-select services under a different filter.
let selectionScope = 0
watch([page, pageSize, kind, agentFilter, viaAgentFilter, statusFilter, tagFilter, qParam, sortKey], () => {
  selectionScope++
  selectedIds.value = []
  batchFailureNotice.value = null
})

// Handle stale deep links and removal of the last item on the last page.
// Previous-page placeholder data cannot tell us where the new list ends.
const pageOutOfRange = computed(() => Boolean(servicesQuery.data.value) &&
  !resultsChanging.value && !isError.value && !items.value.length && page.value > totalPages.value)
watch(pageOutOfRange, (invalid) => {
  if (invalid) setPage(totalPages.value)
}, { immediate: true, flush: 'post' })

// The filter row is folded until opened (all widths).
const filtersOpen = ref(false)
const hasActiveFilters = computed(() => Boolean(
  agentFilter.value || viaAgentFilter.value || statusFilter.value || tagFilter.value || qParam.value
))

// The quick controls already show the active kind and attention count.
const showFilterSummary = computed(() => Boolean(
  qParam.value || activeChips.value.length || (isAttentionActive.value && kind.value !== 'all')
))

const filterButtonLabel = computed(() => {
  const label = t('serviceCenter.filters.panelTitle')
  const count = activeChips.value.length
  return count ? [label, t('serviceCenter.filters.activeCount', { count })].join(' · ') : label
})

const filterSummaryText = computed(() => (
  qParam.value
    ? t('serviceCenter.list.matchedCountWithQuery', { count: total.value, query: qParam.value })
    : t('serviceCenter.list.matchedCount', { count: total.value })
))

const filteredEmptyTitle = computed(() => (
  qParam.value
    ? t('serviceCenter.list.filteredEmptyQueryTitle', { query: qParam.value })
    : t('serviceCenter.list.filteredEmptyTitle')
))

const filteredEmptyDesc = computed(() => {
  const conditions = []
  if (kind.value !== 'all') {
    conditions.push(`${t('serviceCenter.fields.kind')}: ${t(`serviceShell.kinds.${kind.value}`)}`)
  }
  for (const chip of activeChips.value) {
    conditions.push(chip.label)
  }
  if (conditions.length > 0) {
    return t('serviceCenter.list.filteredEmptyConditionsDesc', { conditions: conditions.join(' · ') })
  }
  if (qParam.value) {
    return t('serviceCenter.list.filteredEmptyQueryDesc')
  }
  return t('serviceCenter.list.filteredEmptyDesc')
})

// No services at all (not just none matching the current filters).
const trulyEmpty = computed(() => (
  !isLoading.value &&
  !resultsChanging.value &&
  !pageOutOfRange.value &&
  total.value === 0 &&
  !isError.value &&
  !items.value.length &&
  !hasActiveFilters.value &&
  (kind.value === 'all' || Number(counts.value.all) === 0)
))

// Upgrade overlaps the other statuses. Only fetch a bounded sample when
// the counts alone cannot tell us whether a first service can be published.
const needsUpgradeSample = computed(() => trulyEmpty.value && fleet.loaded.value &&
  fleet.onlineTotal.value > 0 && fleet.onlineTotal.value <= upgradeCount.value &&
  upgradeCount.value < fleet.total.value)
const starterUpgrades = useQuery({
  ...agentOptionsQueryOptions({ status: 'upgrade', page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE }),
  enabled: needsUpgradeSample
})
const failedFleetQueries = computed(() => {
  const queries = [fleet.onlineQuery]
  if (fleet.onlineQuery.data.value && !fleet.onlineQuery.data.value.counts) {
    queries.push(fleet.allQuery, fleet.upgradeQuery)
  }
  if (needsUpgradeSample.value) queries.push(starterUpgrades)
  return queries.filter(query => query.isError.value)
})
function retryFleet() {
  for (const query of failedFleetQueries.value) query.refetch()
}

const nodeIssue = computed(() => onboardingNodeIssue({
  all: fleet.total.value,
  online: fleet.onlineTotal.value,
  offline: fleet.onlineQuery.data.value?.counts?.offline,
  upgrade: upgradeCount.value
}, starterUpgrades.data.value?.items?.filter(node => node.status)))

const kindOptions = computed(() => KINDS.map((value) => ({
  value,
  label: t(`serviceShell.kinds.${value}`),
  count: Number(counts.value[value]) || 0
})))

const statusOptions = computed(() => [
  { value: '', label: t('serviceCenter.filters.allStatuses') },
  { value: SERVICE_ATTENTION_STATUS, label: t('serviceCenter.status.attention') },
  ...SERVICE_STATUSES.map((value) => ({
    value,
    label: t(`serviceCenter.status.${value}`)
  }))
])

// Tag options from the server facets (counts over every filter except tag).
const tagOptions = computed(() => {
  const facetTags = listData.value?.facets?.tags || {}
  const entries = Object.entries(facetTags)
    .map(([tag, count]) => ({ tag, count: Number(count) || 0 }))
    .sort((left, right) => right.count - left.count || left.tag.localeCompare(right.tag))
  if (tagFilter.value && !entries.some((entry) => entry.tag === tagFilter.value)) entries.unshift({ tag: tagFilter.value, count: 0 })
  return [
    { value: '', label: t('serviceCenter.filters.allTags') },
    ...entries.map((entry) => ({ value: entry.tag, label: entry.count ? `#${entry.tag} (${entry.count})` : `#${entry.tag}` }))
  ]
})

const sortableColumns = computed(() => [
  { value: 'name', label: t('serviceCenter.list.columnService') },
  { value: 'status', label: t('serviceCenter.fields.status') }
])
const sortOptions = computed(() => [
  { value: 'id', label: t('serviceCenter.filters.sortIdAsc') },
  { value: '-id', label: t('serviceCenter.filters.sortIdDesc') },
  { value: '-updated_at', label: t('serviceCenter.filters.sortUpdatedDesc') },
  { value: 'name', label: t('serviceCenter.filters.sortNameAsc') },
  { value: 'status', label: t('serviceCenter.filters.sortStatusAsc') }
])

const pageSizeOptions = computed(() => PAGE_SIZES.map((size) => ({
  value: String(size),
  label: t('serviceCenter.list.pageSizeOption', { size })
})))

function nodeLabel(id) {
  return nodeLabels.value[id] || id
}

const activeChips = computed(() => {
  const chips = []
  if (agentFilter.value) {
    chips.push({ key: 'agent_id', label: `${t('serviceCenter.fields.entryNode')}: ${nodeLabel(agentFilter.value)}` })
  }
  if (viaAgentFilter.value) {
    chips.push({ key: 'via_agent_id', label: `${t('serviceCenter.filters.viaNode')}: ${nodeLabel(viaAgentFilter.value)}` })
  }
  if (statusFilter.value && !isAttentionActive.value) {
    const key = `serviceCenter.status.${statusFilter.value}`
    const translated = t(key)
    chips.push({ key: 'status', label: `${t('serviceCenter.fields.status')}: ${translated === key ? statusFilter.value : translated}` })
  }
  if (tagFilter.value) {
    chips.push({ key: 'tag', label: `#${tagFilter.value}` })
  }
  if (sortKey.value !== DEFAULT_SORT) {
    const option = sortOptions.value.find((item) => item.value === sortKey.value)
    chips.push({ key: 'sort', label: `${t('serviceCenter.filters.sortLabel')}: ${option?.label || sortKey.value}` })
  }
  return chips
})

function updateQuery(patch, { resetPage = true } = {}) {
  const query = { ...route.query }
  for (const [k, v] of Object.entries(patch)) {
    if (v === '' || v == null) delete query[k]
    else query[k] = String(v)
  }
  if (resetPage) delete query.page
  // The legacy agentId alias is rewritten to agent_id (same entry-node meaning).
  if (query.agentId) {
    if (!query.agent_id && !('agent_id' in patch)) query.agent_id = query.agentId
    delete query.agentId
  }
  return router.replace({ query })
}

function setKind(next) {
  updateQuery({ kind: next === 'all' ? '' : next })
}

function setQueryFilter(key, value) {
  updateQuery({ [key]: key === 'sort' && value === DEFAULT_SORT ? '' : value })
}

function toggleColumnSort(column) {
  setQueryFilter('sort', sortKey.value === column ? DEFAULT_SORT : column)
}

function toggleAttentionFilter() {
  setQueryFilter('status', isAttentionActive.value ? '' : SERVICE_ATTENTION_STATUS)
}

function removeChip(key) {
  updateQuery({ [key]: '' })
}

function handleSearchInput(value) {
  searchText.value = value
}

function clearFilters() {
  searchText.value = ''
  updateQuery({ agent_id: '', via_agent_id: '', status: '', tag: '', q: '', sort: '' })
}

function clearAllConditions() {
  searchText.value = ''
  updateQuery({ agent_id: '', via_agent_id: '', status: '', tag: '', q: '', kind: '', sort: '' })
}

function applySavedView(viewQuery) {
  const query = {}
  for (const [key, value] of Object.entries(viewQuery || {})) {
    if (value) query[key] = String(value)
  }
  searchText.value = query.q || ''
  router.replace({ query })
}

async function setPage(next) {
  const target = Math.max(1, Math.min(totalPages.value, next))
  if (target === page.value || !Number.isSafeInteger(target)) return
  await updateQuery({ page: target > 1 ? target : '' }, { resetPage: false })
  await focusList()
}

async function focusList() {
  await nextTick()
  listStart.value?.focus({ preventScroll: true })
  listStart.value?.scrollIntoView?.({ block: 'start' })
}

async function setPageSize(next) {
  const size = Number(next)
  if (!PAGE_SIZES.includes(size) || size === pageSize.value) return
  await updateQuery({ page_size: size === DEFAULT_PAGE_SIZE ? '' : size })
  await focusList()
}

// Navigation helpers
function goToDiagnostics(service) {
  const query = { tab: 'diagnostics' }
  if (serviceCanDiagnose(service)) query.run = '1'
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query })
}

function goToTraffic(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'activity' } })
}

async function handleToggleEnabled(service, enabled) {
  if (resultsChanging.value || togglingIds.value.has(service.id) || retryingIds.value.has(service.id)) return
  togglingIds.value.add(service.id)
  try {
    const token = await actionPreview.value.review(service, enabled ? 'enable' : 'disable')
    if (token === null) return
    await patchMutation.mutateAsync({ id: service.id, patch: { enabled }, ...writeOptions(service, token) })
  } catch {
    // usePatchService already shows the error; the row keeps the server state.
  } finally {
    togglingIds.value.delete(service.id)
  }
}

async function handleRetryService(service) {
  if (!service || resultsChanging.value || retryingIds.value.has(service.id) || togglingIds.value.has(service.id)) return
  retryingIds.value.add(service.id)
  try {
    const token = await actionPreview.value.review(service, 'retry')
    if (token !== null) await retryMutation.mutateAsync(serviceActionInput(service, token))
  } catch {
    // useRetryService already shows the error.
  } finally {
    retryingIds.value.delete(service.id)
  }
}

// Bulk selection & actions
function toggleBulkMode() {
  if (batchBusy.value) return
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  bulkMode.value = false
  selectedIds.value = []
  batchFailureNotice.value = null
}

function settleBatch(action, targets, result) {
  const submitted = new Map(targets.map(item => [item.id, item]))
  // A retry can cover only a subset of the current selection.
  const unrelated = selectedIds.value.filter(id => !submitted.has(id))
  const remaining = (result?.items || [])
    .filter(item => !item.ok && submitted.has(item.id))
    .map(item => ({
      id: item.id,
      name: serviceDisplayName(submitted.get(item.id), t),
      error: item.error || ''
    }))
  const failed = Number(result?.failed) || remaining.length
  if (!failed) {
    batchFailureNotice.value = null
    if (!unrelated.length) exitBulkMode()
    else selectedIds.value = unrelated
    return
  }
  const current = new Set(items.value.map(item => item.id))
  selectedIds.value = [...unrelated, ...remaining.map(item => item.id).filter(id => current.has(id))]
  batchFailureNotice.value = {
    action,
    succeeded: Number(result?.succeeded) || 0,
    failed,
    items: remaining
  }
  nextTick(() => batchReport.value?.$el?.scrollIntoView?.({ block: 'nearest' }))
}

function retryFailedBatch() {
  const action = batchFailureNotice.value?.action
  const targets = retryTargets.value
  if (!action || !targets.length || batchBusy.value || resultsChanging.value) return
  if (action === 'delete') openBatchDelete(targets)
  else runBatchAction(action, targets)
}

function closeFilters(event) {
  if (event.isComposing || event.defaultPrevented || !filtersOpen.value) return
  event.preventDefault()
  event.stopPropagation()
  filtersOpen.value = false
  pageRef.value?.querySelector('[data-testid="services-filter-toggle"]')?.focus()
}

function onGlobalKeydown(event) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if (workbenchOpen.value || Boolean(deleteTargets.value) || hasOpenModal()) return
  const target = event.target
  const tag = target?.tagName?.toLowerCase()
  const isEditable = tag === 'input'
    || tag === 'textarea'
    || tag === 'select'
    || Boolean(target?.isContentEditable)
    || Boolean(target?.closest?.('[contenteditable="true"], [role="textbox"]'))
  if (event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !isEditable) {
    const searchEl = pageRef.value?.querySelector('[data-testid="services-filters"] [data-testid="filter-toolbar-search"]')
      || document.querySelector('[data-testid="services-filters"] [data-testid="filter-toolbar-search"]')
    if (searchEl) {
      event.preventDefault()
      event.stopPropagation()
      searchEl.focus()
      if (typeof searchEl.select === 'function' && searchEl.value) {
        searchEl.select()
      }
    }
    return
  }
  // Escape bubbles, so menus, pickers and composition can handle it first.
  if (event.key === 'Escape' && bulkMode.value && !batchBusy.value && !isEditable) {
    exitBulkMode()
  }
}

function onSearchShortcut(event) {
  if (event.key === '/') onGlobalKeydown(event)
}
function onEscape(event) {
  if (event.key === 'Escape') onGlobalKeydown(event)
}

onMounted(() => {
  window.addEventListener('keydown', onSearchShortcut, true)
  window.addEventListener('keydown', onEscape)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onSearchShortcut, true)
  window.removeEventListener('keydown', onEscape)
})

function toggleSelectId(id) {
  if (batchBusy.value || resultsChanging.value) return
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((item) => item !== id)
  } else {
    selectedIds.value = [...selectedIds.value, id]
  }
}

const allPageSelected = computed(() => items.value.length > 0 && items.value.every((item) => selectedIds.value.includes(item.id)))
const somePageSelected = computed(() => items.value.some((item) => selectedIds.value.includes(item.id)))

function toggleSelectAllPage() {
  if (batchBusy.value || resultsChanging.value) return
  if (allPageSelected.value) {
    selectedIds.value = []
  } else {
    selectedIds.value = items.value.map((item) => item.id)
  }
}

async function runBatchAction(action, targets = selectedServices.value) {
  if (batchBusy.value || resultsChanging.value || !targets.length) return
  const scope = selectionScope
  reviewingBatch.value = true
  try {
    const planTokens = await actionPreview.value.review(targets, action)
    if (planTokens === null || selectionScope !== scope) return
    const result = await batchMutation.mutateAsync(batchInput(action, targets, planTokens))
    if (scope === selectionScope) settleBatch(action, targets, result)
  } catch {
    // The mutation reports the error. Keep selection and failed items for retry.
  } finally {
    reviewingBatch.value = false
  }
}

// Delete modal
function openSingleDelete(service) {
  if (batchBusy.value || resultsChanging.value) return
  deleteError.value = ''
  deleteTargets.value = [service]
}

function openBatchDelete(list = selectedServices.value) {
  if (batchBusy.value || resultsChanging.value || !list.length) return
  deleteError.value = ''
  deleteTargets.value = list
}

function closeDeleteModal() {
  deleteTargets.value = null
  deleteError.value = ''
}

async function confirmDelete() {
  const list = Array.isArray(deleteTargets.value) ? deleteTargets.value : []
  if (!list.length || deleteSubmitting.value) return
  const scope = selectionScope
  deleteSubmitting.value = true
  deleteError.value = ''
  try {
    if (list.length === 1) {
      await deleteMutation.mutateAsync(serviceActionInput(list[0]))
      if (bulkMode.value && scope === selectionScope) settleBatch('delete', list)
      messageStore.success(t('serviceCenter.delete.startedToast'))
    } else {
      const result = await batchMutation.mutateAsync(batchInput('delete', list))
      if (scope === selectionScope) settleBatch('delete', list, result)
    }
    closeDeleteModal()
  } catch (err) {
    deleteError.value = err?.message || t('common.failed')
  } finally {
    deleteSubmitting.value = false
  }
}
</script>

<style scoped>
.services-list-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2-5);
  min-width: 0;
}

.services-list-page :deep(.page-header) {
  margin-bottom: 0;
}

@media (min-width: 641px) {
  .services-list-page :deep(.page-header) {
    align-items: center;
  }
}

.services-list-page__plus {
  width: 0.875rem;
  height: 0.875rem;
}

.services-list-page__notice {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2rem;
  padding: 2px var(--space-1) 2px var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
  font-size: var(--text-sm);
}

.services-list-page__notice-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

.services-list-page__notice-text {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.services-list-page__notice-link {
  flex-shrink: 0;
  color: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.services-list-page__notice-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.services-list-page__notice-close:hover {
  background: color-mix(in srgb, currentColor 12%, transparent);
}

.services-list-page__notice-close:focus-visible,
.services-list-page__attention-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0 var(--space-0-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.services-list-page__summary-text {
  min-width: 0;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}

.services-list-page__summary-reset {
  display: inline-flex;
  min-height: 2rem;
  flex: none;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.services-list-page__summary-reset:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.services-list-page__summary-reset:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

/* Filter row (behind the toggle): quiet soft surface separating filters from the list. */
.services-list-page__filters.services-list-page__filters--collapsed {
  display: none;
}

.services-list-page__filters {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border: 0;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  box-shadow: none;
  min-width: 0;
}

.services-list-page__filters-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  gap: var(--space-2-5) var(--space-3);
  min-width: 0;
}

.services-list-page__col-sort:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__batch-errors {
  margin: var(--space-1) 0 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  display: grid;
  gap: 2px;
}

.services-list-page__empty-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
}

/* Label beside the control, so the filter row costs one control height. */
.services-list-page__filter {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.services-list-page__filter > :last-child {
  flex: 1 1 auto;
  min-width: 0;
}

.services-list-page__filter-label {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.services-list-page__filter-toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
}

.services-list-page__filter-toggle > .i-ph-funnel-simple {
  width: 0.875rem;
  height: 0.875rem;
}

.services-list-page__filter-toggle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.services-list-page__filter-toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__filter-toggle--active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.services-list-page__attention-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-warning-text);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.services-list-page__attention-pill:not(.services-list-page__attention-pill--active):hover {
  background: var(--color-warning-soft);
}

.services-list-page__attention-pill--active {
  background: var(--color-warning-soft);
  box-shadow: inset 0 0 0 1px var(--color-warning-border);
}

.services-list-page__attention-short { display: none; }
.services-list-page__attention-icon { flex-shrink: 0; font-size: 1rem; }

/* The row layout responds to available width, including sidebar changes. */
.services-list-page__list-wrap {
  --svc-selection: [check] 1.375rem;
  --svc-gap: var(--space-4);
  --svc-padding: var(--space-4);
  --svc-main-cols: minmax(0, 1.7fr) 5.375rem minmax(0, 1.09fr) minmax(0, 1fr);
  --svc-cols: var(--svc-main-cols) 5rem 5.75rem 6.5rem;
  position: relative;
  container: svc-list / inline-size;
  min-width: 0;
}

.services-list-page__list-wrap--no-traffic { --svc-cols: var(--svc-main-cols) 6.25rem 6.5rem; }

.services-list-page__list-wrap--fetching .services-list-page__list,
.services-list-page__grid--fetching {
  opacity: 0.72;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.services-list-page__progress {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  z-index: 2;
  height: 2px;
  border-radius: var(--radius-card) var(--radius-card) 0 0;
  background: linear-gradient(90deg, transparent 0%, var(--color-primary) 50%, transparent 100%);
  background-size: 40% 100%;
  background-repeat: no-repeat;
  animation: svc-refetch-slide 1.1s var(--ease-default) infinite;
}

@keyframes svc-refetch-slide {
  from { background-position: -40% 0; }
  to { background-position: 140% 0; }
}

/* Allow row action menus on the bottom rows to escape the list container without clipping. */
.services-list-page__list {
  min-width: 0;
  overflow: visible;
}

.services-list-page__list :deep(.resource-list__header) {
  position: sticky;
  top: calc(-1 * var(--content-inset-top, 0px));
  z-index: 3;
  min-height: 1.875rem;
  padding: 0;
  border-radius: var(--radius-card) var(--radius-card) 0 0;
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-subtle);
}

.services-list-page__list :deep(.svc-row) { scroll-margin-block-start: 2.25rem; }
.services-list-page__list :deep(.svc-row :is(button, input, a)) { scroll-margin-block-start: 2.25rem; }
.services-list-page__list :deep(.svc-row:first-child) { border-radius: inherit; }

.services-list-page__list :deep(.resource-list__rows > .svc-row:last-child) {
  border-radius: 0 0 var(--radius-card) var(--radius-card);
}

.services-list-page__columns {
  display: grid;
  grid-template-columns: var(--svc-cols);
  column-gap: var(--svc-gap);
  align-items: center;
  width: 100%;
  box-sizing: border-box;
  min-width: 0;
  padding: 0 var(--svc-padding);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.services-list-page__columns--selectable { grid-template-columns: var(--svc-selection) var(--svc-cols); }

.services-list-page__col-check { display: grid; place-items: center; }
.services-list-page__col-joined { display: none; }

.services-list-page__select-all-box {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.services-list-page__col-sort {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  justify-self: start;
  min-height: 1.875rem;
  padding: 1px var(--space-1);
  margin-left: calc(var(--space-1) * -1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.services-list-page__col-sort:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.services-list-page__col-sort--active {
  color: var(--color-primary);
}

.services-list-page__col-sort-icon {
  width: 0.75rem;
  height: 0.75rem;
  opacity: 0.7;
}

.services-list-page__col-sort--active .services-list-page__col-sort-icon {
  opacity: 1;
}

.services-list-page__col-right {
  text-align: right;
}

@container svc-list (42rem < width < 62rem) {
  .services-list-page__list {
    --svc-padding: var(--space-3);
    --svc-gap: var(--space-2);
    --svc-cols: [service] minmax(0, 1.3fr) [state] 4.75rem [route] minmax(0, 1fr) [usage] 6.75rem [actions] 6.5rem;
  }
  .services-list-page__col-wide { display: none; }
  .services-list-page__col-joined { display: inline; }
  .services-list-page__col-right { white-space: nowrap; }
}

@container svc-list (max-width: 42rem) {
  .services-list-page__list :deep(.resource-list__header) { display: none; }
}

.services-list-page__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
  gap: var(--space-3-5);
  min-width: 0;
}

.services-list-page__pagination {
  margin-top: var(--space-1);
}
.services-list-page__pagination :deep(.base-select) { width: auto; min-width: 7rem; }
.services-list-page__list-wrap:focus,
.services-list-page__grid:focus { outline: none; }
.services-list-page__list-wrap:focus-visible,
.services-list-page__grid:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 3px; }

@media (max-width: 1023px) {
  .services-list-page--selecting { padding-bottom: 8rem; }
  .services-list-page--selecting :deep(.svc-row :is(button, input, a)) { scroll-margin-block-end: 8rem; }
}
@media (max-width: 375px) {
  .services-list-page--selecting { padding-bottom: 10rem; }
}

.services-list-page__toolbar {
  container: service-tools / inline-size;
  position: relative;
  z-index: 4;
}

.services-list-page__toolbar :deep(.filter-toolbar__search) {
  flex: 1 1 0;
  max-width: none;
}

.services-list-page__toolbar :deep(.base-segmented__item) { min-height: 1.75rem; }
.services-list-page__toolbar :deep(.base-segmented__count) { background: none; color: inherit; font-size: inherit; }
.services-list-page__toolbar :deep(.svc-views__trigger) { background: transparent; border-color: transparent; }
.services-list-page__toolbar :deep(.svc-views__trigger:hover),
.services-list-page__toolbar :deep(.svc-views__trigger[aria-expanded="true"]) { background: var(--color-bg-hover); }

@container service-tools (max-width: 62rem) {
  .services-list-page__toolbar :deep(.svc-views__trigger) { max-width: 6.5rem; }
  .services-list-page__toolbar :deep(.base-segmented__item) {
    padding-inline: var(--space-1-5);
    gap: var(--space-1);
  }
  .services-list-page__toolbar :deep(.filter-toolbar__tools) { gap: var(--space-1-5); }
  .services-list-page__attention-pill { padding-inline: var(--space-2); }
}

@container service-tools (max-width: 55rem) {
  .services-list-page__filter-toggle,
  .services-list-page__toolbar :deep(.svc-views__trigger) {
    justify-content: center;
    min-width: 2.25rem;
    padding-inline: var(--space-2);
  }
  .services-list-page__filter-toggle-label,
  .services-list-page__toolbar :deep(.svc-views__trigger-label),
  .services-list-page__toolbar :deep(.svc-views__count) { display: none; }
  .services-list-page__filter-toggle > .i-ph-funnel-simple { width: 1.0625rem; height: 1.0625rem; }
}

@container service-tools (max-width: 46rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__bar) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    align-items: center;
    column-gap: var(--space-1-5);
  }
  .services-list-page__toolbar :deep(.filter-toolbar__search) { grid-column: 1; grid-row: 1; }
  .services-list-page__toolbar :deep(.filter-toolbar__tools) { grid-column: 2 / -1; grid-row: 1; }
  .services-list-page__toolbar :deep(.filter-toolbar__segments) { grid-column: 1 / 3; grid-row: 2; min-width: 0; }
  .services-list-page__toolbar :deep(.base-segmented__item) { flex: 1; padding-inline: 0.25rem; min-height: 1.875rem; }
  .services-list-page__attention-pill { grid-column: 3; grid-row: 2; }
}

@container service-tools (max-width: 26rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__search) {
    padding-inline: var(--space-2) var(--space-1);
    gap: var(--space-1);
  }
  .services-list-page__toolbar :deep(.filter-toolbar__search-input::placeholder) { font-size: var(--text-sm); }
  .services-list-page__toolbar :deep(.base-segmented__count) { padding-inline: 2px; }
  .services-list-page__toolbar :deep(.base-segmented__item) { gap: 2px; }
}

@container service-tools (max-width: 21rem) {
  .services-list-page__attention-label { display: none; }
  .services-list-page__attention-short { display: inline; }
  .services-list-page__toolbar :deep(.filter-toolbar__tools) { gap: var(--space-1); }
}

@container service-tools (max-width: 24rem) {
  .services-list-page__toolbar :deep(.base-segmented__item) { padding-inline: 2px; }
  .services-list-page__attention-pill { padding-inline: var(--space-1-5); gap: var(--space-1); }
}

@media (max-width: 640px) {
  .services-list-page :deep(.page-header) {
    flex-flow: row wrap;
    align-items: center;
    gap: var(--space-2);
  }

  .services-list-page :deep(.page-header__actions) {
    width: auto;
    margin-left: auto;
    gap: var(--space-1);
  }

  .services-list-page__bulk-toggle { padding-inline: var(--space-2); }
  .services-list-page__bulk-label:lang(en) { display: none; }
  .services-list-page__filters-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-2); }
  .services-list-page__filter:last-child { grid-column: 1 / -1; }
  .services-list-page__notice {
    padding-inline: var(--space-2) var(--space-1);
    line-height: 1.4;
    font-size: var(--text-xs);
    gap: var(--space-1-5);
  }
  .services-list-page__notice-close { min-height: 2.125rem; width: 2rem; }

  /* Phones: labels above the controls so the values stay readable. */
  .services-list-page__filter {
    display: grid;
    gap: var(--space-1);
  }

  .services-list-page__notice-text {
    white-space: normal;
  }
}

@media (max-width: 375px) {
  .services-list-page :deep(.page-header__title-row) { gap: var(--space-1); }
  .services-list-page :deep(.page-header__title) { font-size: 1.125rem; }
  .services-list-page__create { font-size: var(--text-sm); padding-inline: var(--space-2); }
  .services-list-page__bulk-toggle { padding-inline: var(--space-2); }
  .services-list-page :deep(.page-header) { gap: var(--space-1); }
}

@media (max-width: 359px) {
  .services-list-page__plus { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .services-list-page__attention-pill,
  .services-list-page__progress {
    transition: none;
    animation: none;
  }
}
</style>

<template>
  <div
    ref="pageRef"
    class="services-list-page"
    :class="{ 'services-list-page--selecting': bulkMode || selectedIds.length > 0 }"
    data-testid="services-list-page"
    :aria-busy="isLoading || isRefetching ? 'true' : undefined"
    @click.capture="keyboardClick = $event.detail === 0"
  >
    <PageHeader :title="t('serviceShell.list.title')" compact>
      <template v-if="showUpgradeNotice && !trulyEmpty && compactUpgrade" #badge>
        <AgentUpgradeNotice compact v-bind="upgradeNotice" @dismiss="dismissUpgradeNotice" />
      </template>
      <template #actions>
        <BaseButton
          v-if="canWrite && items.length"
          class="services-list-page__bulk"
          variant="secondary"
          :disabled="batchBusy || resultsChanging"
          :aria-pressed="bulkMode"
          :title="bulkLabel"
          data-testid="services-select"
          @click="toggleBulkMode"
        >
          <span :class="bulkMode ? 'i-ph-x' : 'i-ph-checks'" aria-hidden="true"></span>
          <span class="services-list-page__bulk-label">{{ bulkLabel }}</span>
        </BaseButton>
        <BaseButton v-if="canWrite && !trulyEmpty" variant="primary" class="services-list-page__create" data-testid="services-create" @click="openCreateWorkbench()">
          <span class="services-list-page__plus i-ph-plus-bold" aria-hidden="true"></span>
          {{ t('serviceShell.list.create') }}
        </BaseButton>
      </template>
    </PageHeader>
    <RecentServicePublish v-if="canRead" :items="items" @open="goToDetail" />

    <AgentUpgradeNotice
      v-if="showUpgradeNotice && !trulyEmpty && !compactUpgrade"
      v-bind="upgradeNotice"
      @dismiss="dismissUpgradeNotice"
    />

    <template v-if="!trulyEmpty">
      <!-- Search, category, filters, more. Active conditions show below. -->
      <FilterToolbar
        :search="searchText"
        class="services-list-page__toolbar"
        compact
        :search-placeholder="t('serviceCenter.filters.searchPlaceholder')"
        :search-label="t('serviceCenter.filters.searchAria')"
        :search-hint="t('serviceCenter.filters.searchAria')"
        search-shortcut="/"
        :filter-title="t('serviceCenter.filters.panelTitle')"
        :filter-count="activeChips.filter(chip => chip.key !== 'sort').length"
        :chips="activeChips"
        data-testid="services-filters"
        @update:search="handleSearchInput"
        @update:segment="setCategory"
        @remove-chip="removeChip"
        @clear-all="clearFilters"
      >
        <template #leading>
          <BaseSegmented
            class="filter-toolbar__segments"
            :model-value="category"
            :options="categoryOptions"
            :aria-label="t('serviceShell.list.kindAria')"
            size="sm"
            @update:model-value="setCategory"
          />
        </template>
        <template #filters>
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
        </template>
        <template #actions>
          <BaseSegmented
            class="services-list-page__view-switch"
            :model-value="viewMode"
            :options="viewOptions"
            :aria-label="t('ui.listMore.view')"
            size="sm"
            data-testid="services-view-switch"
            @update:model-value="setViewMode"
          />
        </template>
        <template #more>
          <div class="services-list-page__more">
            <ListMoreMenu
              ref="moreMenu"
              :can-bulk="canWrite && items.length > 0"
              :bulk-mode="bulkMode"
              :bulk-disabled="batchBusy"
              :view="viewMode"
              card-value="cards"
              :sort="sortKey"
              :sort-options="sortOptions"
              :items="moreItems"
              @toggle-bulk="toggleBulkMode"
              @update:view="setViewMode"
              @update:sort="setQueryFilter('sort', $event)"
              @select="savedViews?.open()"
            />
            <ServiceSavedViews
              ref="savedViews"
              :query="currentViewQuery"
              :labels="nodeLabels"
              :sort-options="sortOptions"
              @apply="applySavedView"
              @close="(restoreFocus) => restoreFocus && moreMenu?.focus()"
            />
          </div>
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
            >{{ t('serviceCenter.actions.resetFilters') }}</button>
          </div>
        </template>
      </FilterToolbar>
    </template>

    <!-- Batch partial failure details -->
    <BaseCallout
      v-if="canWrite && batchFailureNotice"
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

    <SkeletonList v-if="resolving" :rows="8" />
    <ErrorState
      v-else-if="!canRead || isError"
      :show-retry="canRead && !serviceReadBlocked(servicesQuery.error.value)"
      :title="t('serviceCenter.list.loadErrorTitle')"
      :message="loadErrorMessage"
      @retry="refetch"
    />

    <SkeletonList v-else-if="(isLoading || resultsChanging || pageOutOfRange) && !items.length" :rows="8" />

    <EmptyState
      v-else-if="trulyEmpty && !canWrite"
      :title="t('overview.emptyVisible')"
      :description="t('overview.readOnly')"
      data-testid="services-empty-readonly"
    />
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
      :description="t(nodeIssue === 'join' && !canAdmin ? 'overview.joinRequiresAdmin' : 'overview.onboarding.' + nodeIssue + 'Hint')"
      data-testid="services-node-required"
    >
      <template #action>
        <BaseButton
          v-if="nodeIssue !== 'join' || canAdmin"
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
        </div>
      </template>
    </EmptyState>

    <template v-else>
      <div
        class="services-list-page__workspace"
        :class="{ 'services-list-page__workspace--inspecting': inspectOpen && isDesktopInspect }"
      >
        <div class="services-list-page__main">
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
              <span>{{ t('serviceCenter.list.columnRoute') }}</span>
              <button
                v-if="trafficStatsEnabled"
                type="button"
                class="services-list-page__col-sort services-list-page__col-sort--right"
                :class="{ 'services-list-page__col-sort--active': isTrafficSorted }"
                :aria-label="t('serviceCenter.list.sortColumnAria', { column: t('serviceCenter.fields.cycleTraffic') })"
                :aria-pressed="isTrafficSorted"
                data-testid="services-sort-col-traffic"
                @click="toggleTrafficSort"
              >
                <span>{{ t('serviceCenter.fields.cycleTraffic') }}</span>
                <span
                  class="services-list-page__col-sort-icon"
                  :class="trafficSortIcon"
                  aria-hidden="true"
                ></span>
              </button>
              <span class="services-list-page__col-right">{{ t('serviceCenter.list.columnActions') }}</span>
            </div>
          </template>
          <template v-for="entry in listEntries" :key="entry.key">
            <li v-if="entry.skeleton" class="services-list-page__pending" aria-hidden="true"><BaseSkeleton width="40%" height="0.75rem" /></li>
            <li v-else-if="entry.group" class="services-list-page__group" :data-testid="`services-group-${entry.group}`">
              <h2>{{ entry.label }}</h2>
              <button
                v-if="entry.more"
                type="button"
                class="services-list-page__group-all"
                data-testid="services-attention-all"
                @click="showAllAttention"
              >{{ entry.more }}</button>
            </li>
            <ServiceListRow
              v-else
              :service="entry.service"
              :entry-agents="entryAgents"
              :single-node="singleNode"
              :traffic-stats-enabled="trafficStatsEnabled"
              :traffic-peak="trafficPeak"
              :selectable="bulkMode"
              :selected="selectedIds.includes(entry.service.id)"
              :inspected="inspectOpen && String(inspectServiceId) === String(entry.service.id)"
              :toggling="togglingIds.has(entry.service.id) || retryingIds.has(entry.service.id)"
              :retrying="retryingIds.has(entry.service.id)"
              :inert="resultsChanging || batchBusy || undefined"
              @open="handleRowOpen"
              @inspect="handleInspect"
              @toggle-select="toggleSelectId"
              @toggle-enabled="handleToggleEnabled"
              @edit="openEditWorkbench"
              @clone="openCloneWorkbench"
              @diagnose="goToDiagnostics"
              @retry="handleRetryService"
              @delete="openSingleDelete"
              @select-tag="setQueryFilter('tag', $event)"
              @select-node="setQueryFilter('agent_id', $event)"
              @select-via="setQueryFilter('via_agent_id', $event)"
              @open-traffic="goToTraffic"
            />
          </template>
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
        <template v-for="entry in listEntries" :key="entry.key">
          <div v-if="entry.skeleton" class="services-list-page__pending" aria-hidden="true"><BaseSkeleton width="40%" height="0.75rem" /></div>
          <div v-else-if="entry.group" class="services-list-page__group" :data-testid="`services-group-${entry.group}`">
            <h2>{{ entry.label }}</h2>
            <button
              v-if="entry.more"
              type="button"
              class="services-list-page__group-all"
              data-testid="services-attention-all"
              @click="showAllAttention"
            >{{ entry.more }}</button>
          </div>
          <ServiceCard
            v-else
            :service="entry.service"
            :entry-agents="entryAgents"
            :single-node="singleNode"
            :traffic-stats-enabled="trafficStatsEnabled"
            :traffic-peak="trafficPeak"
            :selectable="bulkMode"
            :selected="selectedIds.includes(entry.service.id)"
            :inspected="inspectOpen && String(inspectServiceId) === String(entry.service.id)"
            :toggling="togglingIds.has(entry.service.id) || retryingIds.has(entry.service.id)"
            :retrying="retryingIds.has(entry.service.id)"
            :inert="resultsChanging || batchBusy || undefined"
            @open="handleRowOpen"
            @inspect="handleInspect"
            @toggle-select="toggleSelectId"
            @toggle-enabled="handleToggleEnabled"
            @edit="openEditWorkbench"
            @clone="openCloneWorkbench"
            @diagnose="goToDiagnostics"
            @retry="handleRetryService"
            @delete="openSingleDelete"
            @select-tag="setQueryFilter('tag', $event)"
            @select-node="setQueryFilter('agent_id', $event)"
            @select-via="setQueryFilter('via_agent_id', $event)"
            @open-traffic="goToTraffic"
          />
        </template>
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
      >
        <template #hint>
          <span class="services-list-page__selection-hint">{{ t('serviceCenter.list.rangeHint') }}</span>
        </template>
      </BulkActionBar>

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
        </div>

        <ServiceQuickInspectDrawer
          v-if="inspectMounted"
          v-model="inspectOpen"
          :docked="isDesktopInspect"
          :service-id="inspectServiceId"
          :initial-service="inspectService"
          :focus-request="inspectFocusRequest"
          :page-index="inspectIndex"
          :page-length="items.length"
          :paging-disabled="resultsChanging || batchBusy"
          @step="stepInspector"
          :agents="entryAgents"
          :traffic-stats-enabled="trafficStatsEnabled"
          :toggling="Boolean(inspectService && (togglingIds.has(inspectService.id) || retryingIds.has(inspectService.id)))"
          :retrying="Boolean(inspectService && retryingIds.has(inspectService.id))"
          @open-detail="goToDetail"
          @open-traffic="goToTraffic"
          @open-logs="goToLogs"
          @edit="openEditWorkbench"
          @diagnose="goToDiagnostics"
          @retry="handleRetryService"
          @toggle-enabled="handleToggleEnabled"
        />
      </div>
    </template>

    <ServiceActionPreview v-if="canWrite" ref="actionPreview" />
    <ServiceDeleteModal
      :services="deleteTargets"
      :submitting="deleteSubmitting"
      :error="deleteError"
      @cancel="closeDeleteModal"
      @confirm="confirmDelete"
    />

    <ServiceWorkbenchDrawer
      v-if="canWrite && workbenchMounted"
      v-model="workbenchOpen"
      :mode="workbenchMode"
      :service="workbenchService"
      :initial-kind="workbenchInitialKind"
      :initial-template="workbenchInitialTemplate"
      :focus-field="workbenchFocusField"
      :initial-entry-agent-id="workbenchInitialEntryAgentId"
    />
  </div>
</template>

<script setup>
import { recentPublish } from '../../components/service/workbench/publishFeedback.js'
import RecentServicePublish from '../../components/service/workbench/RecentServicePublish.vue'
import ServiceActionPreview from '../../components/service/editor/ServiceActionPreview.vue'
import { writeOptions, batchInput, serviceActionInput } from '../../components/service/editor/serviceChanges'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import {
  BaseButton,
  BaseCallout,
  BaseSegmented,
  BaseSelect,
  BaseSkeleton,
  EmptyState,
  ErrorState,
  FilterToolbar,
  PageHeader,
  ResourceList,
  SkeletonList
} from '../../components/base'
import AgentUpgradeNotice from '../../components/common/AgentUpgradeNotice.vue'
import BulkActionBar from '../../components/common/BulkActionBar.vue'
import ListMoreMenu from '../../components/common/ListMoreMenu.vue'
import ListPagination from '../../components/common/ListPagination.vue'
import NodePicker from '../../components/pickers/NodePicker.vue'
import ServiceCard from '../../components/service/list/ServiceCard.vue'
import ServiceDeleteModal from '../../components/service/list/ServiceDeleteModal.vue'
import ServiceListRow from '../../components/service/list/ServiceListRow.vue'
import ServiceSavedViews from '../../components/service/list/ServiceSavedViews.vue'
import { serviceCanDiagnose, serviceDisplayName, servicePageTrafficPeak } from '../../components/service/list/servicePresenter.js'
import { returningToServiceList, useListReturn } from '../../components/service/list/useListReturn.js'
import { viewQueryFromRoute } from '../../components/service/list/savedViews.js'
import ServiceStarters from '../../components/service/list/ServiceStarters.vue'
import { useQuery } from '@tanstack/vue-query'
import { agentOptionsQueryOptions } from '../../hooks/useAgentOptions'
import { onboardingNodeIssue, ATTENTION_NODES_PAGE_SIZE } from '../../components/dashboard/fleetQueries'
import { agentsFromServices, useAgentFleet, useAgentLookup } from '../../components/service/serviceAgents.js'

const ServiceWorkbenchDrawer = defineAsyncComponent(() => import('../../components/service/workbench/ServiceWorkbenchDrawer.vue'))
const ServiceQuickInspectDrawer = defineAsyncComponent(() => import('../../components/service/list/ServiceQuickInspectDrawer.vue'))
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
import { serviceReadBlocked } from '../../api/serviceModel.js'
import { useResourceAccess } from '../../context/resourceAccess.js'

const KINDS = ['all', 'web', 'port']
const VIEW_MODE_KEY = 'nre_services_view_mode'
const UPGRADE_NOTICE_KEY = 'nre_services_upgrade_notice_dismissed'
const DEFAULT_SORT = 'id'
const DEFAULT_PAGE_SIZE = 50
const PAGE_SIZES = [20, 50, 100]

const { t } = useI18n()
const { canRead, canWrite, canAdmin, resolving } = useResourceAccess()
const route = useRoute()
const router = useRouter()
const pageRef = ref(null)
defineExpose({ inlineServiceId: computed(() => String(recentPublish.value?.id || '')) })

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
function resourceFilter(key) {
  const value = queryString(key)
  return /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? value : ''
}
const relayFilter = computed(() => resourceFilter('relay_listener_id'))
const egressFilter = computed(() => resourceFilter('egress_profile_id'))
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
  dockScroll = null
  try {
    localStorage.setItem(VIEW_MODE_KEY, viewMode.value)
  } catch {
    // ignore storage errors
  }
}

// ---- Queries: one paged /services request carries items (with cycle
// traffic and node names), filter-aware counts and tag facets. ----

// A service may have disappeared or changed while following a related link.
const refreshOnReturn = returningToServiceList(router, route) ? 'always' : true
const servicesQuery = useServices({
  enabled: canRead,
  refetchOnMount: refreshOnReturn,
  kind: computed(() => (kind.value === 'all' ? '' : kind.value)),
  agentId: agentFilter,
  viaAgentId: viaAgentFilter,
  egressProfileId: egressFilter,
  relayListenerId: relayFilter,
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

const listData = computed(() => (canRead.value && !serviceReadBlocked(servicesQuery.error.value) && servicesQuery.data.value) || { items: [], total: 0, page: 1, page_size: DEFAULT_PAGE_SIZE, counts: { all: 0, web: 0, port: 0, attention: 0 } })
// The server page. `items` below is what the list shows: this page with the
// services that need attention moved, or added, to the top.
const pageItems = computed(() => listData.value.items || [])
const total = computed(() => Number(listData.value.total) || 0)
const counts = computed(() => listData.value.counts || { all: 0, web: 0, port: 0, attention: 0 })
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const isLoading = computed(() => resolving.value || servicesQuery.isLoading.value)
const isRefetching = computed(() => Boolean(servicesQuery.isFetching?.value) && !servicesQuery.isLoading.value)
const resultsChanging = computed(() => servicesQuery.isPlaceholderData.value)

// Counts follow every filter except kind (server-side).
const attentionCount = computed(() => {
  const raw = counts.value?.attention
  return raw != null && Number.isFinite(Number(raw)) ? Math.max(0, Number(raw)) : 0
})

// ---- Pinned problems: only the untouched first page in its default order.
// The counts ignore the kind filter, so the answer can still be empty. ----

const ATTENTION_PIN_SIZE = 5
const pinsWanted = computed(() => (
  page.value === 1 && sortKey.value === DEFAULT_SORT && !statusFilter.value && !qParam.value &&
  !resultsChanging.value && pageItems.value.length > 0 && attentionCount.value > 0
))
const attentionQuery = useServices({
  refetchOnMount: refreshOnReturn,
  kind: computed(() => (kind.value === 'all' ? '' : kind.value)),
  agentId: agentFilter,
  viaAgentId: viaAgentFilter,
  egressProfileId: egressFilter,
  relayListenerId: relayFilter,
  tag: tagFilter,
  status: SERVICE_ATTENTION_STATUS,
  // Failed services first, then partly working ones, then held changes.
  sort: '-status',
  pageSize: ATTENTION_PIN_SIZE,
  enabled: pinsWanted
})
const NO_PINS = Object.freeze({ items: [], total: 0, pending: 0 })
const pins = computed((previous) => {
  // Previous results stay as they were until the new ones arrive.
  if (!pageItems.value.length || !canRead.value) return NO_PINS
  if (resultsChanging.value) return previous || NO_PINS
  if (!pinsWanted.value) return NO_PINS
  const { data, isPlaceholderData, isError } = attentionQuery
  if (data.value && !isPlaceholderData.value) {
    return { items: data.value.items.slice(0, ATTENTION_PIN_SIZE), total: Number(data.value.total) || 0, pending: 0 }
  }
  // Hold the space, so rows do not move under the pointer.
  return isError.value || kind.value !== 'all' ? NO_PINS : { ...NO_PINS, pending: Math.min(ATTENTION_PIN_SIZE, attentionCount.value) }
})
const items = computed(() => {
  if (!pins.value.items.length) return pageItems.value
  const pinned = new Set(pins.value.items.map(item => item.id))
  return [...pins.value.items, ...pageItems.value.filter(item => !pinned.has(item.id))]
})
const listEntries = computed(() => {
  const rows = items.value.map(service => ({ key: service.id, service }))
  const { items: { length }, total: attentionTotal, pending } = pins.value
  if (!length && !pending) return rows
  return [
    {
      key: 'attention',
      group: 'attention',
      label: t('serviceCenter.status.attention'),
      more: attentionTotal > length ? t('serviceCenter.list.viewAll', { count: attentionTotal }) : ''
    },
    ...Array.from({ length: pending }, (_, index) => ({ key: `pending-${index}`, skeleton: true })),
    ...rows.slice(0, length),
    ...(rows.length > length ? [{ key: 'others', group: 'others', label: t('serviceCenter.list.otherServices') }] : []),
    ...rows.slice(length)
  ]
})

// Resolve port hosts with one page-scoped lookup. Never request all agents
// or issue one request per service.
const portNodes = useAgentLookup(computed(() => items.value
  .filter(item => item.kind === 'port')
  .map(item => item.entry_agent_id)))
const entryAgents = portNodes.agents
const isError = computed(() => servicesQuery.isError.value)
const loadErrorMessage = computed(() => !canRead.value ? t('serviceCenter.guide.noAccess') : servicesQuery.error.value?.message || '')
const refetch = () => servicesQuery.refetch()

const singleNode = computed(() => fleet.singleNode.value === true)
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)
const trafficPeak = computed(() => trafficStatsEnabled.value ? servicePageTrafficPeak(items.value) : null)
const upgradeCount = computed(() => fleet.upgradeTotal.value)

const nodeLabels = computed(() => {
  const labels = {}
  for (const agent of [...agentsFromServices(items.value), ...filterNodes.agents.value]) {
    labels[agent.id] = agent.name || agent.id
  }
  return labels
})

const isAttentionActive = computed(() => statusFilter.value === SERVICE_ATTENTION_STATUS)
// "Needs attention" is a category next to All / Web / Port. Links and saved
// views may still combine it with a kind; then the kind stays selected and
// the status shows as a removable chip.
const category = computed(() => (isAttentionActive.value && kind.value === 'all' ? SERVICE_ATTENTION_STATUS : kind.value))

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

const compactUpgrade = useMediaQuery('(min-width: 768px), (min-width: 568px) and (max-width: 1023px) and (max-height: 480px)')
const upgradeNotice = computed(() => ({
  count: upgradeCount.value,
  message: t('serviceCenter.list.upgradeNotice', { count: upgradeCount.value }),
  actionLabel: compactUpgrade.value
    ? t('overview.attentionList.items.upgrade.title', { count: upgradeCount.value })
    : t('serviceCenter.needsUpgrade.viewGuide'),
  dismissLabel: t('serviceCenter.list.dismissNotice'),
  to: '/agents?upgrade=1',
  bannerTestid: 'services-upgrade-banner',
  actionTestid: 'services-upgrade-link',
  dismissTestid: 'services-upgrade-dismiss'
}))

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
const moreMenu = ref(null)
const savedViews = ref(null)
const bulkMode = ref(false)
const bulkLabel = computed(() => t(bulkMode.value ? 'ui.listMore.exitBulk' : 'ui.listMore.bulk'))
const actionPreview = ref(null)
const selectedIds = ref([])
let selectionAnchor = null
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

// Quick inspect contextual panel (docked on wide desktop, slide-over drawer on narrow/mobile)
const isDesktopInspect = ref(false)
let desktopInspectMql = null
function syncDesktopInspect() {
  isDesktopInspect.value = Boolean(desktopInspectMql?.matches)
}

const inspectMounted = ref(false)
const inspectOpen = ref(false)
const inspectServiceId = ref('')
const inspectInitialService = ref(null)
const inspectIndex = computed(() => items.value.findIndex(item => String(item.id) === inspectServiceId.value))
const inspectService = computed(() => items.value[inspectIndex.value] || inspectInitialService.value)
const inspectDocked = computed(() => inspectOpen.value && isDesktopInspect.value)
// Activated from the keyboard: the dock takes the focus. A pointer click
// leaves it where it is, so several rows can be looked at in turn.
let keyboardClick = false
const inspectFocusRequest = ref(0)

async function stepInspector(offset) {
  if (resultsChanging.value || batchBusy.value || inspectIndex.value < 0) return
  const next = items.value[inspectIndex.value + offset]
  if (!next) return
  openQuickInspect(next)
  await nextTick()
  if (inspectDocked.value) itemElement(inspectIndex.value)?.scrollIntoView?.({ block: 'nearest' })
}

// Row or card at an index of `items`.
function itemElement(index) {
  return listStart.value?.querySelectorAll('.svc-row, .svc-card')[index]
}

// Something in view that should not move: the inspected service, else the
// first one on screen.
function visibleItem(area) {
  const { top, bottom } = area.getBoundingClientRect()
  const inView = (element) => {
    const box = element?.getBoundingClientRect()
    return Boolean(box) && box.bottom > top && box.top < bottom
  }
  const inspected = itemElement(inspectIndex.value)
  if (inView(inspected)) return inspected
  return [...(listStart.value?.querySelectorAll('.svc-row, .svc-card') || [])].find(inView)
}

// The dock narrows the list, which can change row heights. Keep the clicked
// row in place, and go back to the exact position on close unless the list was
// scrolled meanwhile. Runs before the render, so it can compare both layouts.
let dockScroll = null
let listScrolled = false
watch(inspectDocked, async (docked) => {
  listScrolled = false
  const area = pageRef.value?.closest('main')
  if (!area) return
  const start = area.scrollTop
  const saved = docked ? null : dockScroll
  dockScroll = null
  const restore = saved && Math.abs(start - saved.docked) < 1
  listScrolled = !docked && !restore
  const item = docked ? itemElement(inspectIndex.value) : visibleItem(area)
  const top = item?.getBoundingClientRect().top
  await nextTick()
  if (inspectDocked.value !== docked) return
  if (restore) area.scrollTop = saved.list
  else if (item?.isConnected) area.scrollTop += item.getBoundingClientRect().top - top
  if (docked) dockScroll = { list: start, docked: area.scrollTop }
})

// Where the panel was opened, and the last known place of its service.
let openedAt = null
let inspectedAt = -1
watch(inspectIndex, (index) => { if (index >= 0) inspectedAt = index })

// A modal normally restores its opener. After paging, return to the service
// being inspected now, or to its neighbour once it has left the list. In the
// dock, leave focus in other controls alone. Keep this watcher below the one
// above: the scroll position is settled first.
watch(inspectOpen, async (open) => {
  if (open) {
    openedAt = { id: inspectServiceId.value, index: inspectIndex.value }
    return
  }
  const active = document.activeElement
  // A click on a row leaves the focus on the list itself.
  const unclaimed = [document.body, listStart.value].includes(active) || active?.closest('.quick-inspect-dock')
  if (isDesktopInspect.value && !unclaimed) return
  await nextTick()
  if (inspectOpen.value || workbenchOpen.value || hasOpenModal()) return
  const index = inspectIndex.value >= 0 ? inspectIndex.value : Math.min(inspectedAt, items.value.length - 1)
  const item = itemElement(index)
  const trigger = item?.querySelector('.svc-row__inspect, .svc-card__inspect')
  const target = trigger?.getClientRects().length ? trigger : item?.querySelector('a')
  const fallback = listStart.value || pageRef.value?.closest('main')
  ;(target || fallback)?.focus({ preventScroll: true })
  const inPlace = openedAt?.id === inspectServiceId.value && openedAt.index === index
  if (!inPlace && !listScrolled) item?.scrollIntoView?.({ block: 'nearest' })
})

async function openQuickInspect(service, { focusPanel = false } = {}) {
  if (!service?.id) return
  const nextId = String(service.id)
  if (inspectOpen.value && inspectServiceId.value === nextId) {
    inspectOpen.value = false
    return
  }
  inspectServiceId.value = nextId
  inspectInitialService.value = service
  if (!inspectMounted.value) {
    inspectMounted.value = true
    await nextTick()
  }
  inspectOpen.value = true
  if (focusPanel && isDesktopInspect.value) inspectFocusRequest.value++
}

// The button and the menu of a row.
function handleInspect(service) {
  openQuickInspect(service, { focusPanel: keyboardClick })
}

function handleRowOpen(service) {
  if (!service?.id) return
  // The row only opens the panel; its button and Escape also close it.
  if (!inspectOpen.value || inspectServiceId.value !== String(service.id)) handleInspect(service)
}

// Workbench drawer (mounted on first open)
const workbenchMounted = ref(false)
const workbenchOpen = ref(false)
const workbenchMode = ref('create')
const workbenchService = ref(null)
const workbenchInitialKind = ref('web')
const workbenchInitialTemplate = ref('')
const workbenchFocusField = ref('')
const workbenchInitialEntryAgentId = ref('')

async function openWorkbench({ mode = 'create', field = '', service = null, initialKind = '', initialTemplate = '', initialEntryAgentId = '' } = {}) {
  if (!canWrite.value) return
  workbenchMode.value = mode
  workbenchFocusField.value = field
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

function openEditWorkbench(service, { field = '' } = {}) {
  if (!service) return
  openWorkbench({ mode: 'edit', service, field })
}

function openCloneWorkbench(service) {
  if (!service) return
  openWorkbench({ mode: 'clone', service })
}

watch(items, (nextItems, previousItems) => {
  if (selectionAnchor !== null && (
    nextItems.length !== previousItems.length ||
    nextItems.some((item, index) => item.id !== previousItems[index].id)
  )) selectionAnchor = null
  const valid = new Set(nextItems.map((item) => item.id))
  selectedIds.value = selectedIds.value.filter((id) => valid.has(id))
  // Resetting access clears the whole page. An ordinary refresh can still
  // keep a readable object in the side panel when it leaves the filter.
  if (inspectOpen.value && isLoading.value && !nextItems.length) {
    inspectOpen.value = false
    inspectInitialService.value = null
    inspectServiceId.value = ''
  }
})

// Selections belong to the current page of results. A delayed response from
// an earlier page must never re-select services under a different filter.
let selectionScope = 0
watch([page, pageSize, kind, agentFilter, viaAgentFilter, relayFilter, egressFilter, statusFilter, tagFilter, qParam, sortKey], () => {
  selectionScope++
  dockScroll = null
  selectionAnchor = null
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

useListReturn({
  router, route, items, pageRef, viewMode, itemElement, t,
  ready: computed(() => !isLoading.value && !isError.value && !isRefetching.value &&
    !resultsChanging.value && !pageOutOfRange.value && !pins.value.pending &&
    !(pinsWanted.value && attentionQuery.isFetching.value))
})

const hasActiveFilters = computed(() => Boolean(
  agentFilter.value || viaAgentFilter.value || relayFilter.value || egressFilter.value || statusFilter.value || tagFilter.value || qParam.value
))

// The active category already shows its own count.
const showFilterSummary = computed(() => Boolean(qParam.value || activeChips.value.length))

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
  if (category.value === SERVICE_ATTENTION_STATUS) conditions.push(t('serviceCenter.status.attention'))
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

// Nothing left to select: leave bulk mode instead of hiding its bar while it
// stays on. Failures of the last batch remain listed.
watch(() => servicesQuery.isSuccess.value && !resultsChanging.value && !pageOutOfRange.value && !batchBusy.value && !items.value.length, (empty) => {
  if (!empty) return
  bulkMode.value = false
  selectionAnchor = null
  selectedIds.value = []
  inspectOpen.value = false
})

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

// Counts include the status filter, so they say nothing about the other
// categories while "Needs attention" is the selected one.
const categoryOptions = computed(() => {
  const attentionSelected = category.value === SERVICE_ATTENTION_STATUS
  const options = KINDS.map((value) => ({
    value,
    label: t(`serviceShell.kinds.${value}`),
    count: attentionSelected ? null : Number(counts.value[value]) || 0
  }))
  if (attentionCount.value > 0 || isAttentionActive.value) {
    options.splice(1, 0, {
      value: SERVICE_ATTENTION_STATUS,
      label: t('serviceCenter.status.attention'),
      count: attentionCount.value,
      testId: 'services-attention-filter'
    })
  }
  return options
})

const moreItems = computed(() => [
  { id: 'saved-views', label: t('serviceCenter.views.panelTitle'), icon: 'i-ph-bookmark-simple' }
])

const viewOptions = computed(() => [
  { value: 'list', label: t('common.listView'), title: t('common.listView'), iconClass: 'i-ph-list-bullets', testId: 'services-view-list' },
  { value: 'cards', label: t('common.cardView'), title: t('common.cardView'), iconClass: 'i-ph-squares-four', testId: 'services-view-cards' }
])

const statusOptions = computed(() => [
  { value: '', label: t('serviceCenter.filters.allStatuses') },
  { value: SERVICE_ATTENTION_STATUS, label: t('serviceCenter.status.attention') },
  { value: 'impaired', label: t('serviceCenter.status.impaired') },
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
  { value: 'status', label: t('serviceCenter.guide.currentStatus') }
])
const isTrafficSorted = computed(() => sortKey.value === '-traffic' || sortKey.value === 'traffic')
const trafficSortIcon = computed(() => {
  if (sortKey.value === '-traffic') return 'i-ph-sort-descending'
  if (sortKey.value === 'traffic') return 'i-ph-sort-ascending'
  return 'i-ph-caret-up-down'
})
const sortOptions = computed(() => {
  const options = [
    { value: 'id', label: t('serviceCenter.filters.sortIdAsc') },
    { value: '-id', label: t('serviceCenter.filters.sortIdDesc') },
    { value: '-updated_at', label: t('serviceCenter.filters.sortUpdatedDesc') },
    { value: 'name', label: t('serviceCenter.filters.sortNameAsc') },
    { value: 'status', label: t('serviceCenter.filters.sortStatusAsc') }
  ]
  if (trafficStatsEnabled.value) {
    options.push(
      { value: '-traffic', label: t('serviceCenter.filters.sortTrafficDesc') },
      { value: 'traffic', label: t('serviceCenter.filters.sortTrafficAsc') }
    )
  }
  return options
})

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
  if (relayFilter.value) chips.push({ key: 'relay_listener_id', label: t('serviceCenter.filters.listenerId', { id: relayFilter.value }) })
  if (egressFilter.value) chips.push({ key: 'egress_profile_id', label: t('serviceCenter.filters.egressId', { id: egressFilter.value }) })
  if (statusFilter.value && category.value !== SERVICE_ATTENTION_STATUS) {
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

function setCategory(next) {
  if (next === SERVICE_ATTENTION_STATUS) return updateQuery({ kind: '', status: SERVICE_ATTENTION_STATUS })
  const leavesAttention = isAttentionActive.value && (next === 'all' || category.value === SERVICE_ATTENTION_STATUS)
  return updateQuery({ kind: next === 'all' ? '' : next, ...(leavesAttention ? { status: '' } : {}) })
}

// Every problem under the current kind, node and tag filters.
function showAllAttention() {
  updateQuery({ status: SERVICE_ATTENTION_STATUS })
}

function setQueryFilter(key, value) {
  updateQuery({ [key]: key === 'sort' && value === DEFAULT_SORT ? '' : value })
}

function toggleColumnSort(column) {
  setQueryFilter('sort', sortKey.value === column ? DEFAULT_SORT : column)
}

function toggleTrafficSort() {
  if (sortKey.value === '-traffic') setQueryFilter('sort', 'traffic')
  else if (sortKey.value === 'traffic') setQueryFilter('sort', DEFAULT_SORT)
  else setQueryFilter('sort', '-traffic')
}

function removeChip(key) {
  updateQuery({ [key]: '' })
}

function handleSearchInput(value) {
  searchText.value = value
}

// Clears the conditions below the toolbar; the selected category stays.
function clearFilters() {
  searchText.value = ''
  const status = category.value === SERVICE_ATTENTION_STATUS ? SERVICE_ATTENTION_STATUS : ''
  updateQuery({ agent_id: '', via_agent_id: '', egress_profile_id: '', relay_listener_id: '', status, tag: '', q: '', sort: '' })
}

function clearAllConditions() {
  searchText.value = ''
  updateQuery({ agent_id: '', via_agent_id: '', egress_profile_id: '', relay_listener_id: '', status: '', tag: '', q: '', kind: '', sort: '' })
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
function goToDetail(service) {
  if (!service?.id) return
  router.push({ name: 'service-detail', params: { id: String(service.id) } })
}

function goToDiagnostics(service) {
  const query = { tab: 'diagnostics' }
  if (canWrite.value && serviceCanDiagnose(service)) query.run = '1'
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query })
}

function goToTraffic(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'activity' } })
}

function goToLogs(service) {
  if (!service?.id) return
  router.push({ path: '/logs', query: { service_id: String(service.id) } })
}

async function handleToggleEnabled(service, enabled) {
  if (!canWrite.value) return
  if (resultsChanging.value || togglingIds.value.has(service.id) || retryingIds.value.has(service.id)) return
  togglingIds.value.add(service.id)
  try {
    const token = await actionPreview.value.review(service, enabled ? 'enable' : 'disable')
    if (!canWrite.value || token === null) return
    await patchMutation.mutateAsync({ id: service.id, patch: { enabled }, ...writeOptions(service, token) })
  } catch {
    // usePatchService already shows the error; the row keeps the server state.
  } finally {
    togglingIds.value.delete(service.id)
  }
}

async function handleRetryService(service) {
  if (!canWrite.value) return
  if (!service || resultsChanging.value || retryingIds.value.has(service.id) || togglingIds.value.has(service.id)) return
  retryingIds.value.add(service.id)
  try {
    const token = await actionPreview.value.review(service, 'retry')
    if (canWrite.value && token !== null) await retryMutation.mutateAsync(serviceActionInput(service, token))
  } catch {
    // useRetryService already shows the error.
  } finally {
    retryingIds.value.delete(service.id)
  }
}

// Bulk selection & actions
watch(canWrite, allowed => {
  if (allowed) return
  selectionScope++
  exitBulkMode()
  closeDeleteModal()
  workbenchOpen.value = false
  workbenchMounted.value = false
  workbenchService.value = null
})

function toggleBulkMode() {
  if (!canWrite.value) return
  if (batchBusy.value) return
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  bulkMode.value = false
  selectionAnchor = null
  selectedIds.value = []
  batchFailureNotice.value = null
  // Keep keyboard users at the same service when its checkbox disappears.
  const focused = document.activeElement
  if (pageRef.value?.contains(focused)) {
    const name = focused.closest('.svc-row, .svc-card')?.querySelector('a')
    nextTick(() => {
      if (focused.isConnected || document.activeElement !== document.body) return
      const fallback = pageRef.value?.querySelector('.services-list-page__bulk')
      const target = name?.isConnected ? name : fallback
      target?.focus()
    })
  }
}

function settleBatch(action, targets, result) {
  selectionAnchor = null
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

function onGlobalKeydown(event) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if (workbenchOpen.value || inspectOpen.value || Boolean(deleteTargets.value) || hasOpenModal()) return
  const target = event.target
  const tag = target?.tagName?.toLowerCase()
  const isEditable = (tag === 'input' && target.type !== 'checkbox')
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
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    desktopInspectMql = window.matchMedia('(min-width: 1200px) and (min-height: 520px)')
    syncDesktopInspect()
    desktopInspectMql.addEventListener?.('change', syncDesktopInspect)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onSearchShortcut, true)
  window.removeEventListener('keydown', onEscape)
  desktopInspectMql?.removeEventListener?.('change', syncDesktopInspect)
})

function toggleSelectId(id, extendRange = false) {
  if (!bulkMode.value || batchBusy.value || resultsChanging.value) return
  const pageIds = items.value.map(item => item.id)
  const end = pageIds.indexOf(id)
  if (end < 0) return
  const start = extendRange ? pageIds.indexOf(selectionAnchor) : -1
  const targets = start < 0 ? [id] : pageIds.slice(Math.min(start, end), Math.max(start, end) + 1)
  const selected = new Set(selectedIds.value)
  const remove = selected.has(id)
  for (const target of targets) {
    if (remove) selected.delete(target)
    else selected.add(target)
  }
  selectedIds.value = pageIds.filter(itemId => selected.has(itemId))
  selectionAnchor = id
}

const allPageSelected = computed(() => items.value.length > 0 && items.value.every((item) => selectedIds.value.includes(item.id)))
const somePageSelected = computed(() => items.value.some((item) => selectedIds.value.includes(item.id)))

function toggleSelectAllPage() {
  if (!bulkMode.value || batchBusy.value || resultsChanging.value) return
  selectionAnchor = null
  if (allPageSelected.value) {
    selectedIds.value = []
  } else {
    selectedIds.value = items.value.map((item) => item.id)
  }
}

async function runBatchAction(action, targets = selectedServices.value) {
  if (!canWrite.value) return
  if (batchBusy.value || resultsChanging.value || !targets.length) return
  const scope = selectionScope
  reviewingBatch.value = true
  try {
    const planTokens = await actionPreview.value.review(targets, action)
    if (!canWrite.value || planTokens === null || selectionScope !== scope) return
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
  if (!canWrite.value) return
  if (batchBusy.value || resultsChanging.value) return
  deleteError.value = ''
  deleteTargets.value = [service]
}

function openBatchDelete(list = selectedServices.value) {
  if (!canWrite.value) return
  if (batchBusy.value || resultsChanging.value || !list.length) return
  deleteError.value = ''
  deleteTargets.value = list
}

function closeDeleteModal() {
  deleteTargets.value = null
  deleteError.value = ''
}

async function confirmDelete() {
  if (!canWrite.value) return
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
  overflow-wrap: break-word;
  word-break: normal;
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

/* Filter fields inside the popover (phones: drawer). */
.services-list-page__filter {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.services-list-page__filter-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

/* Anchor of the saved views popover. */
.services-list-page__more {
  position: relative;
  display: inline-flex;
}

/* Master-detail workspace: full-width list by default; splits smoothly when desktop inspector opens. */
.services-list-page__workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  align-items: start;
  min-width: 0;
}

.services-list-page__workspace--inspecting {
  grid-template-columns: minmax(0, 1fr) clamp(20.5rem, calc(42vw - 13rem), 24rem);
  gap: var(--space-3);
}

.services-list-page__main {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2-5);
  min-width: 0;
}

/* The row layout responds to available width, including sidebar and inspector changes. */
.services-list-page__list-wrap {
  --svc-selection: [check] 1.375rem;
  --svc-gap: var(--space-3-5);
  --svc-main-cols: minmax(0, 1.15fr) minmax(8rem, .75fr) minmax(0, 1fr);
  --svc-traffic-col: minmax(6.25rem, auto);
  --svc-actions-col: 6.5rem;
  --svc-cols: var(--svc-main-cols) var(--svc-traffic-col) var(--svc-actions-col);
  position: relative;
  container: svc-list / inline-size;
  min-width: 0;
}

.services-list-page__list-wrap--no-traffic {
  --svc-cols: var(--svc-main-cols) var(--svc-actions-col);
}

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
  min-height: 2.125rem;
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-subtle);
}

.services-list-page__list :deep(.svc-row) { scroll-margin-block-start: 2.25rem; }
.services-list-page__list :deep(.svc-row :is(button, input, a)) { scroll-margin-block-start: 2.25rem; }
.services-list-page__columns {
  display: grid;
  grid-template-columns: var(--svc-cols);
  column-gap: var(--svc-gap);
  align-items: center;
  width: 100%;
  box-sizing: border-box;
  min-width: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.services-list-page__columns--selectable { grid-template-columns: var(--svc-selection) var(--svc-cols); }

.services-list-page__col-check { display: grid; place-items: center; }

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
  white-space: nowrap;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.services-list-page__col-sort--right {
  justify-self: end;
  margin-left: 0;
  margin-right: calc(var(--space-1) * -1);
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
  flex-shrink: 0;
  opacity: 0.42;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.services-list-page__col-sort:is(:hover, :focus-visible) .services-list-page__col-sort-icon { opacity: 0.85; }

.services-list-page__col-sort--active .services-list-page__col-sort-icon {
  opacity: 1;
}

.services-list-page__col-right {
  text-align: right;
  white-space: nowrap;
}

@container svc-list (width >= 77rem) {
  .services-list-page__list {
    --svc-main-cols: minmax(0, 1.15fr) minmax(9rem, .75fr) minmax(0, 1.1fr);
    --svc-gap: var(--space-5);
    --svc-cols: var(--svc-main-cols) var(--svc-traffic-col) var(--svc-actions-col);
  }
  .services-list-page__list-wrap--no-traffic .services-list-page__list {
    --svc-cols: var(--svc-main-cols) var(--svc-actions-col);
  }
}

@container svc-list (38rem < width < 60rem) {
  .services-list-page__list {
    --svc-gap: var(--space-2-5);
    --svc-main-cols: minmax(0, 1.05fr) minmax(7.5rem, .72fr) minmax(0, 1fr);
    --svc-traffic-col: minmax(5.5rem, auto);
    --svc-actions-col: 6.5rem;
    --svc-cols: var(--svc-main-cols) var(--svc-traffic-col) var(--svc-actions-col);
  }

  .services-list-page__list-wrap--no-traffic .services-list-page__list {
    --svc-cols: var(--svc-main-cols) var(--svc-actions-col);
  }
}

@container svc-list (38rem < width < 49rem) {
  .services-list-page__list {
    --svc-gap: var(--space-1-5);
    --svc-main-cols: minmax(0, 1.15fr) minmax(8rem, .75fr) minmax(0, 1fr);
    --svc-actions-col: 6.5rem;
  }
}

@container svc-list (60rem <= width < 66rem) {
  .services-list-page__list {
    --svc-gap: var(--space-2-5);
    --svc-main-cols: minmax(0, 1.15fr) minmax(8rem, .77fr) minmax(0, 1fr);
    --svc-traffic-col: 5.625rem;
    --svc-actions-col: 6.5rem;
    --svc-cols: var(--svc-main-cols) var(--svc-traffic-col) var(--svc-actions-col);
  }

  .services-list-page__list-wrap--no-traffic .services-list-page__list {
    --svc-cols: var(--svc-main-cols) var(--svc-actions-col);
  }
}

@container svc-list (max-width: 38rem) {
  .services-list-page__list :deep(.resource-list__header) { display: none; }
  .services-list-page__list :deep(.resource-list__header + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
}

.services-list-page__group {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-height: 2rem;
  padding-inline: var(--resource-row-px, var(--space-4));
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}
.services-list-page__group h2 {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.services-list-page__group-all {
  min-height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-primary);
  font: var(--font-medium) var(--text-xs)/1.25 var(--font-sans);
  cursor: pointer;
}
.services-list-page__group-all:hover { text-decoration: underline; text-underline-offset: 2px; }
.services-list-page__group-all:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.services-list-page__pending {
  display: flex;
  align-items: center;
  min-height: 3.25rem;
  padding-inline: var(--resource-row-px, var(--space-4));
  border-bottom: 1px solid var(--color-border-subtle);
}
@container svc-list (38rem < width < 60rem) {
  .services-list-page__pending { min-height: 4.25rem; }
}
@container svc-list (max-width: 38rem) {
  .services-list-page__pending { min-height: 7.5rem; }
}
.services-list-page__grid > .services-list-page__group {
  grid-column: 1 / -1;
  min-height: 0;
  padding: 0;
  border: 0;
  background: transparent;
}
.services-list-page__grid > .services-list-page__pending {
  min-height: 13rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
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

.services-list-page__selection-hint {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
@media (pointer: coarse), (max-width: 1023px) {
  .services-list-page__selection-hint { display: none; }
}

.services-list-page--selecting {
  --inspect-bottom: 5.5rem;
  padding-bottom: 4.5rem;
}

.services-list-page--selecting :deep(.svc-row :is(button, input, a)) {
  scroll-margin-block-end: 5.5rem;
}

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
  flex: 1 1 10rem;
  margin-inline-start: auto;
}

.services-list-page__toolbar :deep(.base-segmented__item) { min-height: 1.75rem; }
.services-list-page__toolbar :deep(.base-segmented__count) { background: none; color: inherit; font-size: inherit; }
.services-list-page__toolbar :deep(.filter-toolbar__tools) { margin-inline-start: 0; }
.services-list-page__toolbar :deep(.filter-toolbar__segments) {
  background: transparent;
  border: 0;
  box-shadow: none;
  padding: 0;
  gap: var(--space-2);
}

.services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item) {
  min-height: 2.5rem;
  padding-inline: var(--space-2);
  background: transparent;
  border-radius: 0;
  box-shadow: none;
  font-size: var(--text-sm);
}

.services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item:first-child) {
  padding-inline-start: 0;
}

.services-list-page__toolbar :deep(.filter-toolbar__segments [aria-checked="true"]) {
  box-shadow: inset 0 -2px var(--color-primary);
  color: var(--color-primary);
}

.services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item:focus-visible) {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
}

.services-list-page__toolbar :deep([data-value="attention"][aria-checked="false"] .base-segmented__count) {
  color: var(--color-warning-text);
}

.services-list-page__view-switch {
  flex-shrink: 0;
}

.services-list-page__view-switch :deep(.base-segmented__item) {
  min-width: 2.125rem;
  padding-inline: var(--space-2);
}

.services-list-page__view-switch :deep(.base-segmented__label),
.services-list-page__bulk-label {
  overflow: hidden;
}

.services-list-page__bulk[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
}

@container service-tools (max-width: 70rem) {
  .services-list-page__view-switch :deep(.base-segmented__label) {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
  }
}

@container service-tools (min-width: 46.01rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__bar) { flex-wrap: nowrap; padding-block: var(--space-1); }
  .services-list-page__toolbar :deep(.filter-toolbar__search) { max-width: 17rem; }
}

@container service-tools (max-width: 60rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item) { padding-inline: var(--space-1-5); font-size: var(--text-xs); }
  .services-list-page__toolbar :deep(.filter-toolbar__search-kbd) { display: none; }
  .services-list-page__toolbar :deep(.filter-toolbar__segments) { gap: var(--space-1); }
}

/* The category buttons lead in both the visual and keyboard order. */
@container service-tools (max-width: 46rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__bar) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    row-gap: var(--space-2);
  }
  .services-list-page__toolbar :deep(.filter-toolbar__search) { max-width: none; width: 100%; grid-row: 2; }
  .services-list-page__toolbar :deep(.filter-toolbar__tools) { grid-column: 2; grid-row: 2; }
  .services-list-page__toolbar :deep(.filter-toolbar__segments) { grid-column: 1 / -1; grid-row: 1; gap: var(--space-1); }
  .services-list-page__toolbar :deep(.base-segmented__item) { flex: 1 0 auto; padding-inline: var(--space-1); gap: var(--space-1); min-height: 1.875rem; }
  .services-list-page__view-switch :deep(.base-segmented__item) { flex: 0 0 auto; padding-inline: var(--space-1-5); }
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
}

@media (568px <= width < 1024px) and (max-height: 480px) {
  .services-list-page { gap: var(--space-1-5); }
  .services-list-page :deep(.page-header__title-row) { flex-wrap: wrap; }
}

@media (max-width: 480px), (568px <= width < 680px) and (max-height: 480px) {
  .services-list-page__bulk-label {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
  }
  .services-list-page__bulk { padding-inline: 0; width: 2.5rem; }
  .services-list-page__toolbar :deep(.filter-toolbar__search-input) { font-size: 1rem; }
  .services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item) { padding-inline: var(--space-1); }
}

@container service-tools (max-width: 21rem) {
  .services-list-page__toolbar :deep(.filter-toolbar__segments .base-segmented__item) {
    flex: 1 1 auto;
    min-width: 0;
    gap: var(--space-0-5);
    flex-direction: column;
    line-height: 1.3;
    padding-block: var(--space-1);
  }
  .services-list-page__toolbar :deep(.base-segmented__count) { font-size: var(--text-2xs); }
}

@media (max-width: 375px) {
  .services-list-page :deep(.page-header__title-row) { gap: var(--space-1); }
  .services-list-page :deep(.page-header__title) { font-size: 1.125rem; }
  .services-list-page__create { font-size: var(--text-sm); padding-inline: var(--space-2); }
  .services-list-page :deep(.page-header) { gap: var(--space-1); }
}

@media (max-width: 359px) {
  .services-list-page__plus { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .services-list-page__progress {
    animation: none;
  }
}
</style>

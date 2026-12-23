<template>
  <div ref="pageRef" class="services-list-page" data-testid="services-list-page" :aria-busy="isLoading ? 'true' : undefined">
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
          v-if="items.length > 0"
          :variant="bulkMode ? 'secondary' : 'ghost'"
          size="md"
          data-testid="services-bulk-toggle"
          @click="toggleBulkMode"
        >
          {{ bulkMode ? t('serviceCenter.actions.exitBulk') : t('serviceCenter.actions.bulkMode') }}
        </BaseButton>
        <BaseButton v-if="!trulyEmpty" variant="primary" data-testid="services-create" @click="openCreateWorkbench()">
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
        :search-placeholder="t('serviceCenter.filters.searchPlaceholder')"
        :search-label="t('serviceCenter.filters.searchAria')"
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
        <template #actions>
          <!-- The filter row folds behind this toggle at every width so the
               list starts right below the toolbar; active filters stay
               visible as chips and as the count on the toggle. -->
          <button
            type="button"
            class="services-list-page__filter-toggle"
            :title="t('serviceCenter.filters.panelTitle')"
            :class="{ 'services-list-page__filter-toggle--active': activeFilterCount > 0 || filtersOpen }"
            :aria-expanded="filtersOpen ? 'true' : 'false'"
            aria-controls="services-filter-row"
            data-testid="services-filter-toggle"
            @click="filtersOpen = !filtersOpen"
          >
            <span class="i-ph-funnel-simple" aria-hidden="true"></span>
            <span class="services-list-page__filter-toggle-label">{{ t('serviceCenter.filters.toggle') }}</span>
            <span
              v-if="activeFilterCount > 0"
              class="services-list-page__filter-toggle-count"
              :aria-label="t('serviceCenter.filters.activeCount', { count: activeFilterCount })"
            >{{ activeFilterCount }}</span>
          </button>

          <button
            v-if="showAttentionPill"
            type="button"
            class="services-list-page__attention-pill"
            :class="{ 'services-list-page__attention-pill--active': isAttentionActive }"
            :aria-pressed="isAttentionActive ? 'true' : 'false'"
            :aria-label="t('serviceCenter.filters.attentionAria')"
            data-testid="services-attention-filter"
            @click="toggleAttentionFilter"
          >
            <span class="services-list-page__attention-dot" aria-hidden="true"></span>
            <span>{{ t('serviceCenter.filters.attentionPill', { count: attentionCount }) }}</span>
          </button>

          <ServiceSavedViews :query="currentViewQuery" :labels="nodeLabels" @apply="applySavedView" />

          <div
            class="services-list-page__view-toggle"
            role="group"
            :aria-label="t('serviceCenter.actions.viewModeAria')"
            data-testid="services-view-toggle"
          >
            <button
              type="button"
              class="services-list-page__view-btn"
              :class="{ 'services-list-page__view-btn--active': viewMode === 'list' }"
              :aria-pressed="viewMode === 'list' ? 'true' : 'false'"
              :aria-label="t('serviceCenter.actions.viewList')"
              :title="t('serviceCenter.actions.viewList')"
              data-testid="services-view-list"
              @click="setViewMode('list')"
            >
              <span class="i-ph-list-bullets" aria-hidden="true"></span>
            </button>
            <button
              type="button"
              class="services-list-page__view-btn"
              :class="{ 'services-list-page__view-btn--active': viewMode === 'cards' }"
              :aria-pressed="viewMode === 'cards' ? 'true' : 'false'"
              :aria-label="t('serviceCenter.actions.viewCards')"
              :title="t('serviceCenter.actions.viewCards')"
              data-testid="services-view-cards"
              @click="setViewMode('cards')"
            >
              <span class="i-ph-squares-four" aria-hidden="true"></span>
            </button>
          </div>
        </template>
      </FilterToolbar>

      <div
        v-if="showFilterSummary && !isLoading && !isError"
        class="services-list-page__summary"
        role="status"
        aria-live="polite"
        data-testid="services-search-summary"
      >
        <span class="services-list-page__summary-text">{{ filterSummaryText }}</span>
        <button
          type="button"
          class="services-list-page__summary-reset"
          data-testid="services-summary-reset"
          @click="clearAllConditions"
        >
          <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
          {{ t('serviceCenter.actions.resetFilters') }}
        </button>
      </div>

      <!-- Filters: server-side; shown when the 筛选 toggle is open -->
      <div
        id="services-filter-row"
        class="services-list-page__filters"
        :class="{ 'services-list-page__filters--collapsed': !filtersOpen }"
        role="group"
        :aria-label="t('serviceCenter.filters.panelTitle')"
        data-testid="services-filter-row"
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
        <div v-if="activeFilterCount > 0" class="services-list-page__filters-foot">
          <button
            type="button"
            class="services-list-page__filters-reset"
            data-testid="services-filters-reset"
            @click="clearFilters"
          >
            <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
            {{ t('serviceCenter.actions.resetFilters') }}
          </button>
        </div>
      </div>
    </template>

    <!-- Batch partial failure details -->
    <BaseCallout
      v-if="batchFailureNotice"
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
          v-if="batchFailureNotice.action && selectedIds.length"
          variant="secondary"
          size="sm"
          :loading="batchMutation.isPending.value"
          data-testid="services-batch-retry-failed"
          @click="retryFailedBatch"
        >
          {{ t('serviceCenter.actions.retryFailed') }}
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

    <SkeletonList v-else-if="isLoading && !items.length" :rows="8" />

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
    <!-- No services at all: spotlight Emby/Jellyfin + scenario starters -->
    <EmptyState
      v-else-if="trulyEmpty"
      illustration="services"
      :title="t('serviceCenter.list.starterTitle')"
      :description="t('serviceCenter.list.emptyDescription')"
      data-testid="services-empty"
    >
      <template #action>
        <div class="services-list-page__starter-wrap">
          <button
            type="button"
            class="services-list-page__example services-list-page__example--featured"
            data-testid="services-example-emby"
            @click="openCreateWorkbench({ kind: 'web', templateId: 'webEmby' })"
          >
            <span class="services-list-page__example-icon-wrap services-list-page__example-icon-wrap--featured" aria-hidden="true">
              <span class="services-list-page__example-icon i-ph-film-strip"></span>
            </span>
            <span class="services-list-page__example-text">
              <span class="services-list-page__example-title-row">
                <span class="services-list-page__example-title">{{ t('serviceCenter.list.starterEmbyTitle') }}</span>
                <span class="services-list-page__example-rec">{{ t('serviceCenter.list.starterRecommended') }}</span>
              </span>
              <span class="services-list-page__example-desc">{{ t('serviceCenter.list.starterEmbyDesc') }}</span>
              <span class="services-list-page__example-pills" aria-hidden="true">
                <span v-for="pill in embyStarterPills" :key="pill" class="services-list-page__example-pill services-list-page__example-pill--accent">{{ pill }}</span>
              </span>
            </span>
            <span class="services-list-page__example-cta">
              <span class="services-list-page__example-hint">{{ t('serviceCenter.list.starterEmbyHint') }}</span>
            </span>
          </button>

          <div class="services-list-page__examples" data-testid="services-starter-grid">
            <button
              v-for="starter in starterCards"
              :key="starter.id"
              type="button"
              class="services-list-page__example"
              :data-testid="`services-example-${starter.id}`"
              @click="openCreateWorkbench({ kind: starter.kind, templateId: starter.templateId })"
            >
              <span class="services-list-page__example-icon-wrap" aria-hidden="true">
                <span class="services-list-page__example-icon" :class="starter.icon"></span>
              </span>
              <span class="services-list-page__example-text">
                <span class="services-list-page__example-title">{{ starter.title }}</span>
                <span class="services-list-page__example-desc">{{ starter.description }}</span>
                <span v-if="starter.pills?.length" class="services-list-page__example-pills" aria-hidden="true">
                  <span v-for="pill in starter.pills" :key="pill" class="services-list-page__example-pill">{{ pill }}</span>
                </span>
                <span class="services-list-page__example-hint">{{ starter.hint }}</span>
              </span>
            </button>
          </div>

          <BeginnerTip
            class="services-list-page__starter-tip"
            tone="info"
            compact
            badge
            :title="t('serviceCenter.list.starterBeginnerTipTitle')"
            :description="t('serviceCenter.list.starterBeginnerTipBody')"
          />
        </div>
      </template>
    </EmptyState>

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
                  :indeterminate.prop="somePageSelected && !allPageSelected"
                  :aria-label="t('serviceCenter.list.selectAllAria')"
                  data-testid="services-select-all-checkbox"
                  @change="toggleSelectAllPage"
                />
              </span>
              <button
                type="button"
                class="services-list-page__col-sort"
                :class="{ 'services-list-page__col-sort--active': sortKey === 'status' }"
                :aria-label="t('serviceCenter.list.sortColumnAria', { column: t('serviceCenter.fields.status') })"
                data-testid="services-sort-col-status"
                @click="toggleColumnSort('status')"
              >
                <span>{{ t('serviceCenter.fields.status') }}</span>
                <span
                  class="services-list-page__col-sort-icon"
                  :class="sortKey === 'status' ? 'i-ph-caret-down-bold' : 'i-ph-caret-up-down'"
                  aria-hidden="true"
                ></span>
              </button>
              <button
                type="button"
                class="services-list-page__col-sort"
                :class="{ 'services-list-page__col-sort--active': sortKey === 'name' }"
                :aria-label="t('serviceCenter.list.sortColumnAria', { column: t('serviceCenter.list.columnService') })"
                data-testid="services-sort-col-name"
                @click="toggleColumnSort('name')"
              >
                <span>{{ t('serviceCenter.list.columnService') }}</span>
                <span
                  class="services-list-page__col-sort-icon"
                  :class="sortKey === 'name' ? 'i-ph-caret-down-bold' : 'i-ph-caret-up-down'"
                  aria-hidden="true"
                ></span>
              </button>
              <span>{{ t('serviceCenter.fields.backends') }}</span>
              <span>{{ t('serviceCenter.fields.entryNode') }}</span>
              <span v-if="trafficStatsEnabled" class="services-list-page__col-right">{{ t('serviceCenter.fields.cycleTraffic') }}</span>
              <span>{{ t('serviceCenter.list.columnCertificate') }}</span>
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
            :toggling="togglingId === service.id"
            :retrying="retryingId === service.id"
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
          :toggling="togglingId === service.id"
          :retrying="retryingId === service.id"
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
        :busy="batchMutation.isPending.value"
        :all-selected="allPageSelected"
        :indeterminate="somePageSelected && !allPageSelected"
        show-select-all
        @toggle-all="toggleSelectAllPage"
        @enable="runBatchAction('enable')"
        @disable="runBatchAction('disable')"
        @delete="openBatchDelete"
        @cancel="exitBulkMode"
      />

      <div class="services-list-page__pagination" data-testid="services-pagination">
        <span class="services-list-page__page-summary">
          {{ t('serviceCenter.list.summaryCount', { total, page, totalPages }) }}
        </span>
        <div class="services-list-page__page-controls">
          <BaseSelect
            :model-value="String(pageSize)"
            :options="pageSizeOptions"
            size="sm"
            :aria-label="t('serviceCenter.list.pageSizeAria')"
            data-testid="services-page-size"
            @update:model-value="setPageSize"
          />
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="page <= 1"
            data-testid="services-prev-page"
            @click="setPage(page - 1)"
          >
            {{ t('serviceCenter.list.prevPage') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="page >= totalPages"
            data-testid="services-next-page"
            @click="setPage(page + 1)"
          >
            {{ t('serviceCenter.list.nextPage') }}
          </BaseButton>
        </div>
      </div>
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
  BeginnerTip,
  EmptyState,
  ErrorState,
  FilterToolbar,
  InfoTip,
  PageHeader,
  ResourceList,
  SkeletonList
} from '../../components/base'
import BulkActionBar from '../../components/common/BulkActionBar.vue'
import NodePicker from '../../components/pickers/NodePicker.vue'
import ServiceCard from '../../components/service/list/ServiceCard.vue'
import ServiceDeleteModal from '../../components/service/list/ServiceDeleteModal.vue'
import ServiceListRow from '../../components/service/list/ServiceListRow.vue'
import ServiceSavedViews from '../../components/service/list/ServiceSavedViews.vue'
import { serviceDisplayName } from '../../components/service/list/servicePresenter.js'
import { viewQueryFromRoute } from '../../components/service/list/savedViews.js'
import { EMPTY_STARTER_CARDS } from '../../components/service/composer/serviceTemplates.js'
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

const STARTER_META = Object.freeze({
  web: {
    icon: 'i-ph-globe-simple',
    titleKey: 'serviceCenter.list.starterWebTitle',
    descKey: 'serviceCenter.list.starterWebDesc',
    hintKey: 'serviceCenter.list.starterWebHint',
    pillKeys: [
      'serviceCenter.list.starterWebPillHttps',
      'serviceCenter.list.starterWebPillProxy',
      'serviceCenter.list.starterWebPillDomain'
    ]
  },
  port: {
    icon: 'i-ph-plugs-connected',
    titleKey: 'serviceCenter.list.starterPortTitle',
    descKey: 'serviceCenter.list.starterPortDesc',
    hintKey: 'serviceCenter.list.starterPortHint',
    pillKeys: [
      'serviceCenter.list.starterPortPillProto',
      'serviceCenter.list.starterPortPillRange',
      'serviceCenter.list.starterPortPillLatency'
    ]
  },
  proxy: {
    icon: 'i-ph-shield-check',
    titleKey: 'serviceCenter.list.starterProxyTitle',
    descKey: 'serviceCenter.list.starterProxyDesc',
    hintKey: 'serviceCenter.list.starterProxyHint',
    pillKeys: [
      'serviceCenter.list.starterProxyPillProto',
      'serviceCenter.list.starterProxyPillAuth',
      'serviceCenter.list.starterProxyPillDynamic'
    ]
  }
})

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
const currentViewQuery = computed(() => viewQueryFromRoute(route.query || {}))

// Search: typed text updates the URL after 250ms; URL changes update the box.
const searchText = ref(qParam.value)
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

const togglingId = ref(null)
const retryingId = ref(null)
const bulkMode = ref(false)
const actionPreview = ref(null)
const selectedIds = ref([])
const batchFailureNotice = ref(null)
const deleteTargets = ref(null)
const deleteError = ref('')
const deleteSubmitting = ref(false)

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

// The filter row is folded until opened (all widths).
const filtersOpen = ref(false)
const activeFilterCount = computed(() => (
  [agentFilter.value, viaAgentFilter.value, statusFilter.value, tagFilter.value].filter(Boolean).length +
  (sortKey.value !== DEFAULT_SORT ? 1 : 0)
))

const hasActiveFilters = computed(() => Boolean(
  agentFilter.value || viaAgentFilter.value || statusFilter.value || tagFilter.value || qParam.value
))

const showFilterSummary = computed(() => hasActiveFilters.value || kind.value !== 'all')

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

const embyStarterPills = computed(() => [
  t('serviceCenter.list.starterEmbyPillHttps'),
  t('serviceCenter.list.starterEmbyPillRedirect'),
  t('serviceCenter.list.starterEmbyPillStream')
])

const starterCards = computed(() => EMPTY_STARTER_CARDS.map((item) => {
  const meta = STARTER_META[item.id] || STARTER_META.web
  return {
    ...item,
    icon: meta.icon,
    title: t(meta.titleKey),
    description: t(meta.descKey),
    hint: t(meta.hintKey),
    pills: (meta.pillKeys || []).map((key) => t(key))
  }
}))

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
  if (statusFilter.value) {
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
  router.replace({ query })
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

function setPage(next) {
  const target = Math.max(1, Math.min(totalPages.value, next))
  updateQuery({ page: target > 1 ? target : '' }, { resetPage: false })
}

function setPageSize(next) {
  const size = Number(next)
  updateQuery({ page_size: size === DEFAULT_PAGE_SIZE ? '' : size })
}

// Navigation helpers
function goToDiagnostics(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'diagnostics', run: '1' } })
}

function goToTraffic(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'activity' } })
}

async function handleToggleEnabled(service, enabled) {
  togglingId.value = service.id
  try {
    const token = await actionPreview.value.review(service, enabled ? 'enable' : 'disable')
    if (token === null) return
    await patchMutation.mutateAsync({ id: service.id, patch: { enabled }, ...writeOptions(service, token) })
  } catch {
    // usePatchService already shows the error; the row keeps the server state.
  } finally {
    togglingId.value = null
  }
}

async function handleRetryService(service) {
  if (!service || retryingId.value === service.id) return
  retryingId.value = service.id
  try {
    const token = await actionPreview.value.review(service, 'retry')
    if (token !== null) await retryMutation.mutateAsync(serviceActionInput(service, token))
  } catch {
    // useRetryService already shows the error.
  } finally {
    if (retryingId.value === service.id) retryingId.value = null
  }
}

// Bulk selection & actions
function toggleBulkMode() {
  bulkMode.value = !bulkMode.value
  if (!bulkMode.value) {
    selectedIds.value = []
    batchFailureNotice.value = null
  }
}

function exitBulkMode() {
  bulkMode.value = false
  selectedIds.value = []
  batchFailureNotice.value = null
}

function buildBatchFailureNotice(action, result) {
  const byId = new Map(items.value.map((svc) => [svc.id, svc]))
  const failedItems = (result?.items || [])
    .filter((item) => !item.ok)
    .map((item) => {
      const svc = byId.get(item.id)
      return {
        id: item.id,
        name: svc ? serviceDisplayName(svc, t) : `#${item.id}`,
        error: item.error || ''
      }
    })
  if (!failedItems.length) return null
  return {
    action,
    succeeded: Number(result?.succeeded) || 0,
    failed: Number(result?.failed) || failedItems.length,
    items: failedItems
  }
}

function retryFailedBatch() {
  const action = batchFailureNotice.value?.action
  if (!action || !selectedIds.value.length) return
  if (action === 'delete') openBatchDelete()
  else runBatchAction(action)
}

function onGlobalKeydown(event) {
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
  if (event.key === 'Escape' && bulkMode.value && !isEditable) {
    exitBulkMode()
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') window.addEventListener('keydown', onGlobalKeydown, true)
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onGlobalKeydown, true)
})

function toggleSelectId(id) {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((item) => item !== id)
  } else {
    selectedIds.value = [...selectedIds.value, id]
  }
}

const allPageSelected = computed(() => items.value.length > 0 && items.value.every((item) => selectedIds.value.includes(item.id)))
const somePageSelected = computed(() => items.value.some((item) => selectedIds.value.includes(item.id)))

function toggleSelectAllPage() {
  if (allPageSelected.value) {
    selectedIds.value = []
  } else {
    selectedIds.value = items.value.map((item) => item.id)
  }
}

async function runBatchAction(action) {
  if (!selectedIds.value.length) return
  batchFailureNotice.value = null
  try {
    const targets = selectedIds.value.map(id => items.value.find(item => item.id === id)).filter(Boolean)
    if (!targets.length) return
    const planTokens = await actionPreview.value.review(targets, action)
    if (planTokens === null) return
    const result = await batchMutation.mutateAsync(batchInput(action, targets, planTokens))
    if (result?.failed > 0) {
      const failedIds = (result.items || []).filter((item) => !item.ok).map((item) => item.id)
      if (failedIds.length) {
        selectedIds.value = failedIds
      }
      batchFailureNotice.value = buildBatchFailureNotice(action, result)
    } else {
      exitBulkMode()
    }
  } catch {
    // Keep filters and selection so the operator can retry.
  }
}

// Delete modal
function openSingleDelete(service) {
  deleteError.value = ''
  deleteTargets.value = [service]
}

function openBatchDelete() {
  const list = items.value.filter((item) => selectedIds.value.includes(item.id))
  if (!list.length) return
  deleteError.value = ''
  deleteTargets.value = list
}

function closeDeleteModal() {
  deleteTargets.value = null
  deleteError.value = ''
}

async function confirmDelete() {
  const list = Array.isArray(deleteTargets.value) ? deleteTargets.value : []
  if (!list.length) return
  deleteSubmitting.value = true
  deleteError.value = ''
  try {
    if (list.length === 1) {
      await deleteMutation.mutateAsync(serviceActionInput(list[0]))
      if (bulkMode.value) exitBulkMode()
      messageStore.success(t('serviceCenter.delete.startedToast'))
      closeDeleteModal()
    } else {
      const result = await batchMutation.mutateAsync(batchInput('delete', list))
      if (result?.failed > 0) {
        const failedIds = (result.items || []).filter((item) => !item.ok).map((item) => item.id)
        if (failedIds.length) selectedIds.value = failedIds
        batchFailureNotice.value = buildBatchFailureNotice('delete', result)
        closeDeleteModal()
      } else {
        exitBulkMode()
        closeDeleteModal()
      }
    }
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
  gap: var(--space-3);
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
.services-list-page__view-btn:focus-visible,
.services-list-page__attention-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: 0 var(--space-0-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.services-list-page__summary-text {
  min-width: 0;
  font-variant-numeric: tabular-nums;
}

.services-list-page__summary-reset {
  display: inline-flex;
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

/* Filter row (behind the toggle): crisp flat panel separating filters from the table. */
.services-list-page__filters.services-list-page__filters--collapsed {
  display: none;
}

.services-list-page__filters {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  min-width: 0;
}

.services-list-page__filters-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  gap: var(--space-2-5) var(--space-3);
  min-width: 0;
}

.services-list-page__filters-foot {
  display: flex;
  justify-content: flex-end;
  padding-top: var(--space-1-5);
  border-top: 1px solid var(--color-border-subtle);
}

.services-list-page__filters-reset {
  display: inline-flex;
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
}

.services-list-page__filters-reset:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.services-list-page__filters-reset:focus-visible,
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
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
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
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.services-list-page__filter-toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__filter-toggle--active {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-default));
  color: var(--color-text-primary);
}

.services-list-page__filter-toggle-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.125rem;
  height: 1.125rem;
  padding: 0 0.3rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.services-list-page__attention-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid color-mix(in srgb, var(--color-warning-text) 28%, var(--color-border-default));
  border-radius: var(--radius-pill);
  background: var(--color-warning-50);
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
  border-color: color-mix(in srgb, var(--color-warning-text) 55%, var(--color-border-default));
}

.services-list-page__attention-pill--active {
  border-color: var(--color-warning-text);
  background: var(--color-warning-text);
  color: var(--color-bg-surface);
}

.services-list-page__attention-dot {
  flex-shrink: 0;
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: var(--radius-full);
  background: currentColor;
}

.services-list-page__view-toggle {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.services-list-page__view-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: calc(var(--control-height-md) - 4px);
  border: 0;
  border-radius: calc(var(--radius-control) - 2px);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.services-list-page__view-btn > span {
  width: 1rem;
  height: 1rem;
}

.services-list-page__view-btn--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

/* Dense list: column sizes shared by the header and every row.
   Balanced for 1360–1440px so IPv4:port backends stay unclipped while service and entry node stay readable. */
.services-list-page__list-wrap {
  --svc-cols: 5.75rem minmax(12rem, 2.2fr) minmax(9.5rem, 1.55fr) minmax(8.5rem, 1.3fr) 5.5rem 6.25rem 5.75rem;
  position: relative;
  container: svc-list / inline-size;
  min-width: 0;
}

.services-list-page__list-wrap--no-traffic {
  --svc-cols: 5.75rem minmax(12rem, 2.2fr) minmax(9.5rem, 1.55fr) minmax(8.5rem, 1.3fr) 6.25rem 5.75rem;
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

/* Compact tinted column header (one text line; kept at 1.75rem to preserve >=14 rows density). */
.services-list-page__list :deep(.resource-list__header) {
  min-height: 1.75rem;
  padding: 0;
  border-radius: var(--radius-card) var(--radius-card) 0 0;
  background: var(--color-bg-subtle);
}

.services-list-page__list :deep(.resource-list__rows > .svc-row:last-child) {
  border-radius: 0 0 var(--radius-card) var(--radius-card);
}

.services-list-page__columns {
  display: grid;
  grid-template-columns: var(--svc-cols);
  column-gap: var(--space-3);
  align-items: center;
  width: 100%;
  padding: 0 var(--space-4);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.025em;
  text-transform: uppercase;
  color: var(--color-text-tertiary);
}

.services-list-page__columns--selectable {
  grid-template-columns: 1.25rem var(--svc-cols);
}

.services-list-page__col-check {
  display: inline-flex;
  align-items: center;
}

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

@container svc-list (max-width: 960px) {
  .services-list-page__columns,
  .services-list-page__list :deep(.resource-list__header) {
    display: none;
  }
}

.services-list-page__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
  gap: var(--space-2-5);
  min-width: 0;
}

.services-list-page__starter-wrap {
  display: grid;
  gap: var(--space-3-5);
  width: 100%;
  max-width: 56rem;
  min-width: 0;
}

.services-list-page__examples {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  width: 100%;
  min-width: 0;
}

.services-list-page__example {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2-5);
  width: 100%;
  box-sizing: border-box;
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  min-width: 0;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.services-list-page__example--featured {
  flex-direction: row;
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-4) var(--space-5);
  border-color: color-mix(in srgb, var(--color-primary) 34%, var(--color-border-default));
  background: linear-gradient(135deg, var(--color-primary-50) 0%, var(--color-bg-surface) 60%);
}

.services-list-page__example:hover {
  border-color: color-mix(in srgb, var(--color-primary) 50%, var(--color-border-strong));
  box-shadow: var(--shadow-surface-hover);
  transform: translateY(-2px);
}

.services-list-page__example:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__example-icon-wrap {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 2.375rem;
  height: 2.375rem;
  border: 1px solid color-mix(in srgb, var(--color-primary) 18%, var(--color-border-subtle));
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.services-list-page__example-icon-wrap--featured {
  width: 2.875rem;
  height: 2.875rem;
  border-color: transparent;
  background: var(--color-primary);
  color: var(--color-on-primary);
}

.services-list-page__example-icon {
  width: 1.25rem;
  height: 1.25rem;
}

.services-list-page__example-icon-wrap--featured .services-list-page__example-icon {
  width: 1.5rem;
  height: 1.5rem;
}

.services-list-page__example-text {
  display: grid;
  flex: 1 1 auto;
  gap: var(--space-1-5);
  min-width: 0;
}

.services-list-page__example-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.services-list-page__example-title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.services-list-page__example--featured .services-list-page__example-title {
  font-size: var(--text-base);
}

.services-list-page__example-rec {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
}

.services-list-page__example-desc {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.services-list-page__example-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-top: 2px;
}

.services-list-page__example-pill {
  display: inline-flex;
  align-items: center;
  padding: 1px var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.35;
}

.services-list-page__example-pill--accent {
  border-color: color-mix(in srgb, var(--color-primary) 24%, var(--color-border-subtle));
  background: var(--color-bg-surface);
  color: var(--color-primary);
}

.services-list-page__example-cta {
  flex-shrink: 0;
  align-self: center;
}

.services-list-page__example-hint {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin-top: var(--space-0-5);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.services-list-page__example--featured .services-list-page__example-hint {
  margin-top: 0;
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  border: 1px solid color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
}

.services-list-page__example-hint::after {
  content: '→';
  transition: transform var(--duration-fast) var(--ease-default);
}

.services-list-page__example:hover .services-list-page__example-hint::after {
  transform: translateX(2px);
}

.services-list-page__starter-tip {
  text-align: left;
}

.services-list-page__pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding-top: var(--space-1);
}

.services-list-page__page-summary {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-tertiary);
}

.services-list-page__page-controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

/* Keep search, kind segments and the tools on one line down to tablets. */
@media (max-width: 1100px) {
  .services-list-page :deep(.filter-toolbar__bar > .filter-toolbar__search) {
    flex-basis: 10rem;
  }
}

@media (max-width: 820px) {
  .services-list-page__examples {
    grid-template-columns: minmax(0, 1fr);
  }

  .services-list-page__example--featured {
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-3);
    padding: var(--space-4);
  }

  .services-list-page__example-cta {
    align-self: flex-start;
  }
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

  /* Longer labels (en-US) wrap the tools instead of pushing them off-screen. */
  .services-list-page :deep(.filter-toolbar__bar > .filter-toolbar__tools) {
    flex-wrap: wrap;
    justify-content: flex-end;
    min-width: 0;
  }

  /* Phones: icon-only filter and saved-view triggers (they keep their
     accessible names) so the tools and the view switch share one line. */
  .services-list-page__filter-toggle {
    padding: 0 var(--space-2-5);
  }

  .services-list-page__filter-toggle-label,
  .services-list-page :deep(.svc-views__trigger-label) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  /* Phones: labels above the controls so the values stay readable. */
  .services-list-page__filter {
    display: grid;
    gap: var(--space-1);
  }

  .services-list-page__notice-text {
    white-space: normal;
  }
}

@media (prefers-reduced-motion: reduce) {
  .services-list-page__attention-pill,
  .services-list-page__example,
  .services-list-page__example-hint::after,
  .services-list-page__progress {
    transition: none;
    animation: none;
  }
}
</style>

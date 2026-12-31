<template>
  <div class="agents-page" :class="{ 'agents-page--bulk-active': bulkBarVisible }">
    <BaseButton
      v-if="router.currentRoute?.value?.query?.from === 'services'"
      to="/services"
      variant="ghost"
      size="sm"
      style="justify-self: start"
      data-testid="agents-resume-publish"
    >
      <span class="i-ph-arrow-left" aria-hidden="true"></span>
      {{ t('serviceWizard.backToServices') }}
    </BaseButton>
    <PageHeader :title="t('agents.page.title')" compact inline-actions>
      <template #actions>
        <BaseButton
          v-if="data && !noAgentsAtAll"
          variant="secondary"
          :loading="isFetching"
          :title="t('agents.page.refreshTitle')"
          :aria-label="t('agents.page.refreshTitle')"
          data-testid="agents-refresh"
          class="agents-page__refresh"
          @click="refreshAgents"
        >
          <span v-if="!isFetching" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton v-if="canJoin && !noAgentsAtAll" variant="primary" data-testid="agents-join-btn" @click="openJoinModal">
          <span class="i-ph-plus" aria-hidden="true" />
          {{ t('agents.page.addNode') }}
        </BaseButton>
      </template>
    </PageHeader>

    <p v-if="data && !noAgentsAtAll" class="visually-hidden" role="status" data-testid="agents-subtitle">
      {{ changingPage ? t('agents.page.updating') : subtitleText }}
    </p>

    <OperationStatusList v-if="!denied" />

    <AgentFilterBar
      v-if="!noAgentsAtAll && !denied"
      ref="filterBar"
      tabindex="-1"
      v-model:view="view"
      v-model:search-query="searchQuery"
      v-model:status-filter="statusFilter"
      v-model:conditions="conditions"
      v-model:mode-filter="modeFilter"
      v-model:tag-filter="tagFilter"
      v-model:sort-field="sortField"
      v-model:sort-order="sortOrder"
      class="agents-page__filters"
      :counts="counts"
      :available-tags="availableTags"
      :can-bulk="canBulk"
      :bulk-mode="bulkMode"
      :refreshing="isFetching"
      @clear-filters="clearFilters"
      @toggle-bulk="toggleBulkMode"
      @refresh="refreshAgents"
    />

    <div v-if="(statusFilter === 'upgrade' || conditions.upgrade === '1') && upgradeCount" class="agents-page__upgrade" data-testid="agents-upgrade-hint">
      <p>{{ t('agents.upgrade.filterHint') }}</p>
      <BaseButton variant="secondary" size="sm" data-testid="agents-upgrade-guide-btn" @click="upgradeGuideOpen = true">
        <span class="i-ph-arrow-circle-up" aria-hidden="true"></span>
        {{ t('agents.upgrade.openGuide') }}
      </BaseButton>
    </div>

    <ErrorState
      v-if="isError && !hasResult && !isLoading"
      data-testid="agents-error"
      :title="t('agents.page.loadErrorTitle')"
      :message="denied ? t('infra.impact.accessLost') : t('agents.page.loadErrorMessage')"
      :retrying="isFetching"
      @retry="refreshAgents"
    />

    <BaseCallout v-if="isError && hasResult" tone="warning" inline-actions live>
      {{ t('agents.page.stale') }}
      <template #actions>
        <BaseButton size="sm" variant="secondary" :loading="isFetching" @click="refreshAgents">{{ t('common.retry') }}</BaseButton>
      </template>
    </BaseCallout>

    <EmptyState
      v-if="filterEmpty"
      illustration="search"
      :title="t('agents.page.filterEmptyTitle')"
      :description="t('agents.page.filterEmptyHint')"
      data-testid="agents-filter-empty"
    >
      <template #action>
        <BaseButton variant="secondary" @click="clearFilters">{{ t('agents.page.clearFilters') }}</BaseButton>
      </template>
    </EmptyState>

    <AgentTable
      v-else-if="view === 'list' && hasResult"
      :agents="pagedAgents"
      :aria-busy="changingPage"
      :busy="changingPage"
      :sort-field="sortField"
      :sort-order="sortOrder"
      :traffic-summaries="trafficSummaries"
      :show-traffic="trafficStatsEnabled"
      :show-actions="canManage"
      :clickable="true"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @sort="sortBy"
      @select="onSelectAgent"
      @select-all="bulk.toggleAll()"
      @click="openNode"
      @related="openNode($event, 'related')"
      @upgrade="showAgentUpgrade"
      @rename="startEdit"
      @delete="canManage && startDelete($event)"
    />

    <transition-group
      v-else-if="view === 'monitor' && hasResult"
      name="agent-list"
      tag="div"
      class="agent-grid"
      data-testid="agent-monitor-grid"
      :aria-busy="changingPage"
      :inert="changingPage"
    >
      <AgentMonitorCard
        v-for="agent in pagedAgents"
        :key="agent.id"
        :agent="agent"
        :show-id="duplicateNames.has(agent.name)"
        show-actions
        :live="monitorStreamActive"
        :traffic-summary="trafficStatsEnabled ? trafficSummaries[String(agent.id)] || null : null"
        :show-traffic="trafficStatsEnabled"
        :selectable="bulkMode"
        :selected="bulkMode && bulk.isSelected(String(agent.id))"
        @details="bulkMode ? onSelectAgent(agent) : openNode(agent)"
        @open-tab="tab => openNode(agent, tab)"
        @upgrade="showAgentUpgrade"
        @rename="startEdit"
        @delete="canManage && startDelete($event)"
      />
    </transition-group>

    <ListPagination
      v-if="filteredTotal > AGENT_PAGE_SIZE"
      :page="page"
      :busy="changingPage"
      test-prefix="agents"
      @update:page="changePage"
      :page-size="AGENT_PAGE_SIZE"
      :total="filteredTotal"
    />

    <BulkActionBar
      v-if="bulkBarVisible"
      :count="bulk.selectedCount.value"
      :busy="bulkBusy"
      :progress="bulkProgress"
      :show-select-all="true"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      :actions="bulkActions"
      @action="onBulkAction"
      @toggle-all="bulk.toggleAll()"
      @cancel="exitBulkMode"
    />

    <EmptyState
      v-if="noAgentsAtAll"
      illustration="nodes"
      :title="t('agents.page.emptyTitle')"
      :description="canJoin ? t('agents.page.emptyDescription') : ''"
      data-testid="agents-empty"
    >
      <template #action>
        <BaseButton v-if="canJoin" variant="primary" data-testid="agents-empty-join" @click="openJoinModal">
          <span class="i-ph-plus" aria-hidden="true"></span>
          {{ t('agents.page.emptyAddCta') }}
        </BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-if="isLoading && !hasResult" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <AgentUpgradeGuideModal
      v-model="upgradeGuideOpen"
      :agents="needsUpgradeAgents"
      :agent="upgradeTarget"
      :total="upgradeTotal"
      :pending="upgradeLoading || changingPage || previousUpgrades || (outdatedUpgrades && updatingUpgrades)"
      :failed="upgradeFailed"
      @retry="retryUpgrades"
      @view-all="showAllUpgrades"
      :show-node-links="true"
      @view-node="openUpgradeNode"
    />

    <!-- Mounted on first use: no token or system-info request before that. -->
    <AgentJoinModal v-if="canJoin && joinModalMounted" v-model="showJoinModal" />

    <AgentEditModal v-if="canManage" :agent="editingAgent" testid-prefix="agents-edit" @close="editingAgent = null" />

    <DeleteConfirmDialog
      :show="canManage && !!deletingAgent"
      :title="t('agents.page.deleteTitle')"
      :message="t('agents.page.deleteMessage')"
      :name="deletingAgent?.name"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    >
      <template #details>
        <AgentRemovalScope v-if="deletingAgent" :agents="[deletingAgent]" @open="reviewRemoval" />
      </template>
    </DeleteConfirmDialog>

    <DeleteConfirmDialog
      :show="canManage && bulkDeleteOpen"
      :title="t('agents.page.bulkDeleteTitle')"
      :message="t('agents.page.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :name="bulkDeleteOpen ? selectedAgentsList().map(item => item.name || item.id).join(', ') : ''"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    >
      <template #details>
        <AgentRemovalScope :agents="selectedAgentsList()" @open="reviewRemoval" />
      </template>
    </DeleteConfirmDialog>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { useResourceAccess, useResourceResult } from '../context/resourceAccess.js'
import { useAgentDeletion } from '../components/agent/useAgentDeletion.js'
import { canDeleteAgent, connectedAgentCount, duplicateAgentNames } from '../utils/agentHelpers.js'
import { useAgentsPage } from '../hooks/useAgentsPage'
import { tagFilterOptions } from '../hooks/useListTagFacets'
import { tagFacetEntries } from '../api/listContracts.js'
import { useAgentMonitorStream } from '../hooks/useAgentMonitorStream'
import { useOptionalSystemInfo } from '../hooks/useSystemInfo'
import { useTrafficSummaries } from '../hooks/useTrafficSummaries'
import { mergeAgentsWithMonitor } from '../utils/agentMonitor.js'
import { useAgentFilters } from '../hooks/useAgentFilters'
import AgentRemovalScope from '../components/agent/AgentRemovalScope.vue'
import AgentFilterBar from '../components/AgentFilterBar.vue'
import AgentMonitorCard from '../components/AgentMonitorCard.vue'
import AgentTable from '../components/AgentTable.vue'
import AgentEditModal from '../components/agent/AgentEditModal.vue'
import AgentJoinModal from '../components/agent/AgentJoinModal.vue'
import AgentUpgradeGuideModal from '../components/agent/AgentUpgradeGuideModal.vue'
import { isAgentNeedsUpgrade } from '../components/agent/agentUpgrade.js'
import ListPagination from '../components/common/ListPagination.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import PageHeader from '../components/base/PageHeader.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import { deleteAgent as apiDeleteAgent } from '../api'
import { messageStore } from '../stores/messages'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

// Filters, sort and view live in the URL; the server filters, sorts and
// pages (GET /agents in paged mode). Only the visible page polls.
const {
  view,
  page,
  statusFilter,
  conditions,
  modeFilter,
  tagFilter,
  sortField,
  sortOrder,
  searchQuery,
  listParams,
  hasActiveFilters,
  clearFilters,
} = useAgentFilters({ defaultView: 'list' })

const AGENT_PAGE_SIZE = 20
const filterBar = ref(null)
const combinedConditions = {
  connection: computed(() => conditions.value.connection),
  offlineFor: computed(() => conditions.value.offline_for),
  sync: computed(() => conditions.value.sync),
  upgrade: computed(() => conditions.value.upgrade)
}

const { canRead, canWrite, canAdmin } = useResourceAccess()
const { data, isLoading, isError: failed, isFetching, isPlaceholderData, refetch, denied } = useResourceResult(useAgentsPage({
  page,
  pageSize: AGENT_PAGE_SIZE,
  q: computed(() => listParams.value.q),
  status: computed(() => listParams.value.status),
  ...combinedConditions,
  mode: computed(() => listParams.value.mode),
  tag: computed(() => listParams.value.tag),
  sort: computed(() => listParams.value.sort),
  facets: ['tags'],
  refetchInterval: 10_000,
  enabled: canRead,
}), canRead)
const isError = computed(() => failed?.value || denied.value)
const canManage = computed(() => canWrite.value && !denied.value)
const canJoin = computed(() => canAdmin.value && !denied.value)
const { deletingAgent, deleting, deleteError, startDelete, cancelDelete, confirmDelete } = useAgentDeletion()

const pageItems = computed(() => data.value?.items ?? [])
const monitorStreamEnabled = computed(() => pageItems.value.length > 0)
const { data: monitorAgents, active: monitorStreamActive } = useAgentMonitorStream({ enabled: monitorStreamEnabled })

const { data: systemInfo } = useOptionalSystemInfo()
const trafficStatsEnabled = computed(() => systemInfo.value?.traffic_stats_enabled !== false)
const visibleAgentIds = computed(() => pageItems.value.map((agent) => String(agent.id)).filter(Boolean))
const { summaries: trafficSummaries } = useTrafficSummaries(visibleAgentIds, {
  enabled: computed(() => visibleAgentIds.value.length > 0),
  trafficStatsEnabled,
  refetchInterval: 30_000,
})

// Rows of the current page, with the live monitor overlay in both list and card views.
const pagedAgents = computed(() => mergeAgentsWithMonitor(pageItems.value, monitorAgents.value, {
  active: monitorStreamActive.value,
}))
const duplicateNames = computed(() => duplicateAgentNames(pagedAgents.value))
const filteredTotal = computed(() => Number(data.value?.total) || 0)
const counts = computed(() => data.value?.counts || {})
const changingPage = computed(() => Boolean(isPlaceholderData?.value || searchQuery.value.trim() !== listParams.value.q))
const hasResult = computed(() => pagedAgents.value.length > 0)
// No node exists at all (not just none matching the filters).
const noAgentsAtAll = computed(() => (
  !changingPage.value && !isLoading.value && !isError.value && !hasActiveFilters.value && Boolean(data.value) && filteredTotal.value === 0
))
const filterEmpty = computed(() => (
  !changingPage.value && !isLoading.value && !isError.value && Boolean(data.value) && hasActiveFilters.value && filteredTotal.value === 0
))

// Tag choices: the tag facet of the whole list (every filter except tag,
// served with the page), plus the active tag.
const availableTags = computed(() => tagFilterOptions(
  tagFacetEntries(data.value?.facets),
  tagFilter.value ? [tagFilter.value] : []
).map((option) => option.value))

watch([filteredTotal, changingPage], ([total, changing]) => {
  if (changing || !data.value) return
  const last = Math.max(1, Math.ceil(total / AGENT_PAGE_SIZE))
  if (page.value > last) page.value = last
}, { immediate: true })

// The upgrade guide opens from the needs-upgrade filter, a node's own hint, or
// the /agents?upgrade=1 link used by other pages.
const upgradeCount = computed(() => Number(counts.value.upgrade) || 0)
const upgradeGuideOpen = ref(false)
const upgradeTarget = ref(null)
const showUpgradeList = computed(() => upgradeGuideOpen.value && !upgradeTarget.value)

function reviewRemoval(agent) {
  if (deleting.value || bulkBusy.value) return
  cancelDelete()
  closeBulkDelete()
  openNode(agent, 'related')
}

function showAgentUpgrade(agent) {
  upgradeTarget.value = agent
  upgradeGuideOpen.value = true
}

const {
  data: upgradeData,
  isPlaceholderData: previousUpgrades,
  isLoading: upgradeLoading,
  isError: upgradeFailed,
  isStale: upgradesStale,
  isFetching: updatingUpgrades,
  refetch: retryUpgrades
} = useResourceResult(useAgentsPage({
  page: 1,
  pageSize: 100,
  status: 'upgrade',
  ...combinedConditions,
  q: computed(() => listParams.value.q),
  mode: modeFilter,
  tag: tagFilter,
  enabled: showUpgradeList,
}), canRead)
// The regular page polls. Refresh the open guide only when its count goes
// out of date or the loaded list is stale.
const outdatedUpgrades = computed(() => Boolean(
  data.value && upgradeData.value && upgradeCount.value !== upgradeData.value.total
))
watch([upgradeCount, showUpgradeList, changingPage], ([, open, changing]) => {
  if (changing || !upgradeData.value || previousUpgrades?.value || updatingUpgrades?.value) return
  if (open && (outdatedUpgrades.value || upgradesStale?.value)) retryUpgrades?.()
}, { flush: 'post' })

const needsUpgradeAgents = computed(() => {
  if (changingPage.value || previousUpgrades?.value || (!upgradeCount.value && !upgradeGuideOpen.value)) return []
  if (outdatedUpgrades.value && updatingUpgrades?.value) return []
  return (upgradeData.value?.items || []).filter(isAgentNeedsUpgrade)
})
// The server count; the loaded page (≤100) only supplies names and links.
const upgradeTotal = computed(() => upgradeCount.value || needsUpgradeAgents.value.length)

let skipUpgradeQueryCleanup = false

function openNode(agent, tab) {
  const path = '/agents/' + encodeURIComponent(agent.id)
  router.push(tab ? { path, query: { tab } } : path)
}

async function showAllUpgrades() {
  skipUpgradeQueryCleanup = true
  upgradeGuideOpen.value = false
  const query = { ...route.query, status: 'upgrade' }
  delete query.upgrade
  delete query.page
  await router.replace({ query })
  await nextTick()
  focusFilters()
}

function openUpgradeNode(item) {
  skipUpgradeQueryCleanup = true
  upgradeGuideOpen.value = false
  openNode(item)
}

watch(() => route?.query?.upgrade, (value) => {
  const raw = Array.isArray(value) ? value[0] : value
  if (raw === '1' || raw === 'true') {
    upgradeGuideOpen.value = true
  }
}, { immediate: true })

watch(upgradeGuideOpen, (open) => {
  if (open) {
    skipUpgradeQueryCleanup = false
    return
  }
  upgradeTarget.value = null
  if (skipUpgradeQueryCleanup) {
    skipUpgradeQueryCleanup = false
    return
  }
  if (route?.query?.upgrade !== undefined) {
    const nextQuery = { ...route.query }
    delete nextQuery.upgrade
    router.replace?.({ query: nextQuery })
  }
})

function refreshAgents() {
  return refetch?.()
}

function sortBy(field, order) {
  sortField.value = field
  sortOrder.value = order
}

async function changePage(next) {
  if (changingPage.value || next === page.value) return
  page.value = next
  await nextTick()
  focusFilters()
}

function focusFilters() {
  const toolbar = filterBar.value?.$el
  toolbar?.focus?.({ preventScroll: true })
  toolbar?.scrollIntoView?.({ block: 'start' })
}

// ---- Bulk actions ----
const bulkMode = ref(false)
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'delete', label: t('agents.page.bulkDeleteAction'), variant: 'danger-soft' },
])
const pageAgentIds = computed(() => pagedAgents.value.filter(canDeleteAgent).map((agent) => String(agent.id)))
const bulk = useBulkSelection(pageAgentIds)
const canBulk = computed(() => canManage.value && !changingPage.value && pageAgentIds.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

function toggleBulkMode() {
  if (!canManage.value) return
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  if (bulkBusy.value) return
  bulkMode.value = false
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
  bulk.clear()
}

function onSelectAgent(agent) {
  if (!bulkMode.value || bulkBusy.value || !canDeleteAgent(agent)) return
  bulk.toggle(String(agent.id))
}

watch([listParams, view, page], () => {
  if (bulkBusy.value) return
  closeBulkDelete()
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageAgentIds, (ids) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(ids)
  const kept = bulk.selectedList.value.filter((id) => visible.has(id))
  if (kept.length !== bulk.selectedCount.value) {
    bulk.setSelection(kept)
    closeBulkDelete()
  }
})

watch(canBulk, (available) => {
  if (!available && bulkMode.value && !bulkBusy.value) exitBulkMode()
})

function selectedAgentsList() {
  const byId = new Map(pagedAgents.value.map((agent) => [String(agent.id), agent]))
  return bulk.selectedList.value.map((id) => byId.get(id)).filter(Boolean)
}

async function executeBulk(items, task) {
  const byId = new Map(items.map((agent) => [String(agent.id), agent]))
  bulkBusy.value = true
  bulkProgress.value = { done: 0, total: byId.size }
  try {
    return await runBulk([...byId.keys()], (id) => task(byId.get(id)), {
      onProgress: (progress) => { bulkProgress.value = progress },
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
    refreshAgents()
  }
}

function onBulkAction(actionId) {
  if (actionId === 'delete') openBulkDelete()
}

function openBulkDelete() {
  if (!bulk.selectedCount.value) return
  bulkDeleteError.value = ''
  bulkDeleteOpen.value = true
}

function closeBulkDelete() {
  if (bulkBusy.value) return
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
}

async function confirmBulkDelete() {
  const targets = selectedAgentsList()
  if (!canManage.value || !bulkDeleteOpen.value || !targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (agent) => {
    if (!canManage.value) throw new Error(t('infra.impact.accessLost'))
    if (!canDeleteAgent(agent)) {
      throw new Error(t('agents.page.localNodeCannotDelete'))
    }
    return apiDeleteAgent(agent.id)
  })
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('agents.page.bulkDeleteAction'))
  if (result.failed.length) {
    bulkDeleteError.value = [
      summary,
      result.succeeded.length && t('agents.impact.doneNodes', { names: result.succeeded.join(', ') }),
      t('agents.impact.retryNodes', { names: result.failed.join(', ') })
    ].filter(Boolean).join('\n')
    return
  }
  exitBulkMode()
  messageStore.success(summary)
}

// ---- Result summary for screen readers (server counts) ----
const subtitleText = computed(() => {
  const params = {
    total: counts.value.all ?? t('agents.impact.unknown'),
    shown: filteredTotal.value,
    online: connectedAgentCount(counts.value) ?? t('agents.impact.unknown'),
  }
  return hasActiveFilters.value
    ? t('agents.page.subtitleFiltered', params)
    : t('agents.page.subtitleTotal', params)
})

// ---- Join / edit / delete ----
const showJoinModal = ref(false)
const editingAgent = ref(null)
const joinModalMounted = ref(false)

watch(canJoin, allowed => {
  if (!allowed) showJoinModal.value = false
})
watch(canManage, allowed => {
  if (allowed) return
  editingAgent.value = null
  deletingAgent.value = null
  bulkDeleteOpen.value = false
  bulkMode.value = false
  bulk.clear()
})
watch(denied, blocked => {
  if (blocked) upgradeGuideOpen.value = false
})

function openJoinModal() {
  if (!canJoin.value) return
  joinModalMounted.value = true
  showJoinModal.value = true
}

defineExpose({ startCreate: openJoinModal })

function startEdit(agent) {
  if (canManage.value) editingAgent.value = agent
}

</script>

<style scoped>
.agents-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
  margin: 0 auto;
}

.agents-page :deep(.page-header) {
  margin-bottom: 0;
}

.agents-page__upgrade {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2) var(--space-3);
}
.agents-page__upgrade p {
  flex: 1 1 14rem;
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.agents-page__refresh { width: var(--control-height-md); padding: 0; font-size: var(--text-lg); }
.agents-page__filters { scroll-margin-top: var(--space-4); }
.agents-page__filters:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; border-radius: var(--radius-control); }
.agents-page > [aria-busy="true"] { opacity: 0.57; cursor: progress; }

.agent-list-move {
  transition: transform 0.3s ease;
}

.agent-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(295px, 100%), 1fr));
  gap: var(--space-4);
  align-items: stretch;
}

@media (min-width: 1200px) and (max-width: 1599px) {
  .agent-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

.agents-page--bulk-active {
  padding-bottom: 4.5rem;
}

@media (max-width: 640px) {
  .agents-page { gap: var(--space-2-5); }
  .agents-page__refresh { display: none; }

  .agent-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
  }
}

@media (max-width: 365px) {
  .agents-page :deep(.page-header__title-row) { flex-wrap: wrap; }
}

@media (min-width: 1920px) {
  .agents-page { max-width: 1600px; }
}
</style>

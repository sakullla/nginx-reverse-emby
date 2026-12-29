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
        <BaseButton v-if="!noAgentsAtAll" variant="primary" data-testid="agents-join-btn" @click="openJoinModal">
          <span class="i-ph-plus" aria-hidden="true" />
          {{ t('agents.page.addNode') }}
        </BaseButton>
      </template>
    </PageHeader>

    <AgentUpgradeNotice
      v-if="showUpgradeNotice"
      :count="upgradeTotal"
      :detail="upgradeBannerNodesText"
      banner-testid="agents-upgrade-banner"
      action-testid="agents-upgrade-guide-btn"
      detail-testid="agents-upgrade-banner-nodes"
      dismiss-testid="agents-upgrade-dismiss"
      @action="upgradeGuideOpen = true"
      @dismiss="dismissUpgradeNotice"
    />

    <p v-if="data && !noAgentsAtAll" class="visually-hidden" role="status" data-testid="agents-subtitle">{{ subtitleText }}</p>

    <OperationStatusList />

    <AgentFilterBar
      v-if="!noAgentsAtAll"
      v-model:view="view"
      v-model:search-query="searchQuery"
      v-model:status-filter="statusFilter"
      v-model:mode-filter="modeFilter"
      v-model:tag-filter="tagFilter"
      v-model:sort-field="sortField"
      v-model:sort-order="sortOrder"
      class="agents-page__filters"
      :available-tags="availableTags"
      :can-bulk="canBulk"
      :bulk-mode="bulkMode"
      :refreshing="isFetching"
      @clear-filters="clearFilters"
      @toggle-bulk="toggleBulkMode"
      @refresh="refreshAgents"
    />

    <ErrorState
      v-if="isError && !hasResult && !isLoading"
      data-testid="agents-error"
      :title="t('agents.page.loadErrorTitle')"
      :message="t('agents.page.loadErrorMessage')"
      :retrying="isFetching"
      @retry="refreshAgents"
    />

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
      :traffic-summaries="trafficSummaries"
      :show-traffic="trafficStatsEnabled"
      :clickable="true"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectAgent"
      @select-all="bulk.toggleAll()"
      @click="agent => router.push(`/agents/${agent.id}`)"
      @rename="startEdit"
      @delete="startDelete"
    />

    <transition-group
      v-else-if="view === 'monitor' && hasResult"
      name="agent-list"
      tag="div"
      class="agent-grid"
      data-testid="agent-monitor-grid"
    >
      <AgentMonitorCard
        v-for="agent in pagedAgents"
        :key="agent.id"
        :agent="agent"
        :traffic-summary="trafficStatsEnabled ? trafficSummaries[String(agent.id)] || null : null"
        :show-traffic="trafficStatsEnabled"
        :selectable="bulkMode"
        :selected="bulkMode && bulk.isSelected(String(agent.id))"
        @details="bulkMode ? onSelectAgent(agent) : router.push(`/agents/${agent.id}`)"
      />
    </transition-group>

    <ListPagination
      v-if="filteredTotal > AGENT_PAGE_SIZE"
      v-model:page="page"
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
      :description="t('agents.page.emptyDescription')"
      data-testid="agents-empty"
    >
      <template #action>
        <BaseButton variant="primary" data-testid="agents-empty-join" @click="openJoinModal">
          <span class="i-ph-plus" aria-hidden="true"></span>
          {{ t('agents.page.emptyAddCta') }}
        </BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-if="isLoading && !hasResult" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <AgentUpgradeGuideModal
      v-model="upgradeGuideOpen"
      :agents="needsUpgradeAgents"
      :show-node-links="true"
      @view-node="openUpgradeNode"
    />

    <!-- Mounted on first use: no token or system-info request before that. -->
    <AgentJoinModal v-if="joinModalMounted" v-model="showJoinModal" />

    <AgentEditModal :agent="editingAgent" testid-prefix="agents-edit" @close="editingAgent = null" />

    <DeleteConfirmDialog
      :show="!!deletingAgent"
      :title="t('agents.page.deleteTitle')"
      :message="t('agents.page.deleteMessage')"
      :name="deletingAgent?.name"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('agents.page.bulkDeleteTitle')"
      :message="t('agents.page.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :name="bulkDeleteOpen ? selectedAgentsList().map(item => item.name || item.id).join(', ') : ''"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { useAgentDeletion } from '../components/agent/useAgentDeletion.js'
import { canDeleteAgent, connectedAgentCount } from '../utils/agentHelpers.js'
import { useAgentsPage } from '../hooks/useAgentsPage'
import { tagFilterOptions } from '../hooks/useListTagFacets'
import { tagFacetEntries } from '../api/listContracts.js'
import { useAgentMonitorStream } from '../hooks/useAgentMonitorStream'
import { useOptionalSystemInfo } from '../hooks/useSystemInfo'
import { useTrafficSummaries } from '../hooks/useTrafficSummaries'
import { mergeAgentsWithMonitor } from '../utils/agentMonitor.js'
import { useAgentFilters } from '../hooks/useAgentFilters'
import AgentFilterBar from '../components/AgentFilterBar.vue'
import AgentMonitorCard from '../components/AgentMonitorCard.vue'
import AgentTable from '../components/AgentTable.vue'
import AgentEditModal from '../components/agent/AgentEditModal.vue'
import AgentJoinModal from '../components/agent/AgentJoinModal.vue'
import AgentUpgradeGuideModal from '../components/agent/AgentUpgradeGuideModal.vue'
import AgentUpgradeNotice from '../components/common/AgentUpgradeNotice.vue'
import { isAgentNeedsUpgrade } from '../components/agent/agentUpgrade.js'
import ListPagination from '../components/common/ListPagination.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import BaseButton from '../components/base/BaseButton.vue'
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
  statusFilter,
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
const page = ref(1)

const { data, isLoading, isError, isFetching, refetch } = useAgentsPage({
  page,
  pageSize: AGENT_PAGE_SIZE,
  q: computed(() => listParams.value.q),
  status: computed(() => listParams.value.status),
  mode: computed(() => listParams.value.mode),
  tag: computed(() => listParams.value.tag),
  sort: computed(() => listParams.value.sort),
  facets: ['tags'],
  refetchInterval: 10_000,
})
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
const filteredTotal = computed(() => Number(data.value?.total) || 0)
const counts = computed(() => data.value?.counts || { all: 0 })
const hasResult = computed(() => pagedAgents.value.length > 0)
// No node exists at all (not just none matching the filters).
const noAgentsAtAll = computed(() => (
  !isLoading.value && !isError.value && !hasActiveFilters.value && Boolean(data.value) && filteredTotal.value === 0
))
const filterEmpty = computed(() => (
  !isLoading.value && Boolean(data.value) && hasActiveFilters.value && filteredTotal.value === 0
))

// Tag choices: the tag facet of the whole list (every filter except tag,
// served with the page), plus the active tag.
const availableTags = computed(() => tagFilterOptions(
  tagFacetEntries(data.value?.facets),
  tagFilter.value ? [tagFilter.value] : []
).map((option) => option.value))

// Reset to page 1 only on user-side input changes, never on background polls.
watch([listParams, view], () => {
  page.value = 1
})
watch(() => Math.ceil(filteredTotal.value / AGENT_PAGE_SIZE), (totalPages) => {
  if (data.value && page.value > totalPages) page.value = Math.max(1, totalPages)
})

// Shared upgrade notice below the page header (dismissible per session),
// plus deep-link support via /agents?upgrade=1 from ServicesListPage.
const UPGRADE_DISMISS_KEY = 'nre:agents-upgrade-notice-dismissed'
const upgradeNoticeDismissed = ref((() => {
  try { return sessionStorage.getItem(UPGRADE_DISMISS_KEY) === '1' } catch { return false }
})())
function dismissUpgradeNotice() {
  upgradeNoticeDismissed.value = true
  try { sessionStorage.setItem(UPGRADE_DISMISS_KEY, '1') } catch { /* ignore */ }
}

const upgradeCount = computed(() => Number(counts.value.upgrade) || 0)
const hasUpgradeStatus = computed(() => upgradeCount.value > 0 && ['', 'upgrade'].includes(statusFilter.value))
const showUpgradeNotice = computed(() => hasUpgradeStatus.value && !upgradeNoticeDismissed.value)
const upgradeGuideOpen = ref(false)
const { data: upgradeData } = useAgentsPage({
  page: 1,
  pageSize: 100,
  status: 'upgrade',
  enabled: computed(() => hasUpgradeStatus.value || upgradeGuideOpen.value),
})
const needsUpgradeAgents = computed(() => {
  if (!upgradeCount.value && !upgradeGuideOpen.value) return []
  return (upgradeData.value?.items || []).filter(isAgentNeedsUpgrade)
})
// The server count; the loaded page (≤100) only supplies names and links.
const upgradeTotal = computed(() => Math.max(upgradeCount.value, needsUpgradeAgents.value.length))
const upgradeBannerNodesText = computed(() => {
  const list = needsUpgradeAgents.value
  if (!list.length) return ''
  const preview = list.slice(0, 3).map((item) => item.name || item.id).join(', ')
  if (upgradeTotal.value <= 3) return t('agents.upgrade.bannerNodes', { names: preview })
  return t('agents.upgrade.bannerNodes', {
    names: t('agents.upgrade.bannerMoreNodes', { names: preview, count: upgradeTotal.value }),
  })
})

let skipUpgradeQueryCleanup = false

function openUpgradeNode(item) {
  skipUpgradeQueryCleanup = true
  upgradeGuideOpen.value = false
  router.push(`/agents/${item.id}`)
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
const canBulk = computed(() => pageAgentIds.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

function toggleBulkMode() {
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
      onSettled: () => {
        refreshAgents()
      },
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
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
  if (!bulkDeleteOpen.value || !targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (agent) => {
    if (!canDeleteAgent(agent)) {
      throw new Error(t('agents.page.localNodeCannotDelete'))
    }
    return apiDeleteAgent(agent.id)
  })
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('agents.page.bulkDeleteAction'))
  if (result.failed.length) {
    bulkDeleteError.value = summary
    return
  }
  exitBulkMode()
  messageStore.success(summary)
}

// ---- Result summary for screen readers (server counts) ----
const subtitleText = computed(() => {
  const params = {
    total: Number(counts.value.all) || 0,
    shown: filteredTotal.value,
    online: connectedAgentCount(counts.value) ?? 0,
  }
  return hasActiveFilters.value
    ? t('agents.page.subtitleFiltered', params)
    : t('agents.page.subtitleTotal', params)
})

// ---- Join / edit / delete ----
const showJoinModal = ref(false)
const editingAgent = ref(null)
const joinModalMounted = ref(false)

function openJoinModal() {
  joinModalMounted.value = true
  showJoinModal.value = true
}

defineExpose({ startCreate: openJoinModal })

function startEdit(agent) {
  editingAgent.value = agent
}

</script>

<style scoped>
.agents-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
  min-width: 0;
  margin: 0 auto;
}

.agents-page :deep(.page-header) {
  margin-bottom: 0;
}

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
  .agents-page { gap: var(--space-3-5); }

  .agent-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
  }
}

@media (min-width: 1920px) {
  .agents-page { max-width: 1600px; }
}
</style>

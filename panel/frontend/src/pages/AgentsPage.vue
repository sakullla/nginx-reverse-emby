<template>
  <div class="agents-page" :class="{ 'agents-page--bulk-active': bulkBarVisible }">
    <BaseButton
      v-if="router.currentRoute?.value?.query?.from === 'services'"
      to="/services"
      variant="ghost"
      size="sm"
      style="align-self: flex-start"
      data-testid="agents-resume-publish"
    >
      <span class="i-ph-arrow-left" aria-hidden="true"></span>
      {{ t('serviceWizard.backToServices') }}
    </BaseButton>
    <PageHeader :title="t('agents.page.title')">
      <template #description>
        <span data-testid="agents-subtitle">{{ subtitleText }}</span>
      </template>
      <template #actions>
        <BaseIconButton
          class="agents-page__refresh"
          data-testid="agents-refresh"
          :disabled="isFetching"
          :title="isFetching ? t('agents.page.refreshing') : t('agents.page.refreshTitle')"
          @click="refreshAgents"
        >
          <span class="i-ph-arrow-clockwise" :class="{ 'agents-page__spin': isFetching }" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseButton
          variant="ghost"
          class="agents-page__docs-link"
          :href="DOC_LINKS.agents"
          target="_blank"
          rel="noopener"
          :title="t('agents.page.docs')"
        >
          <span class="i-ph-book-open" aria-hidden="true"></span>
          <span class="agents-page__btn-text">{{ t('agents.page.docs') }}</span>
        </BaseButton>
        <BaseButton v-if="selectedAgentId" variant="secondary" :disabled="applying" data-testid="agents-push-config" @click="handleApply">
          <span class="i-ph-cloud-arrow-up" aria-hidden="true"></span>
          {{ applying ? t('agents.page.pushing') : t('agents.page.pushConfig') }}
        </BaseButton>
        <BaseButton variant="primary" data-testid="agents-join-btn" @click="openJoinModal">
          <span class="i-ph-plus" aria-hidden="true"></span>
          {{ t('agents.page.addNode') }}
        </BaseButton>
      </template>
    </PageHeader>

    <OperationStatusList />

    <BaseCallout
      v-if="needsUpgradeAgents.length && !upgradeNoticeDismissed"
      tone="warning"
      compact
      dismissible
      class="agents-page__upgrade"
      data-testid="agents-upgrade-banner"
      :title="t('agents.upgrade.bannerTitle', { count: upgradeTotal })"
      @dismiss="dismissUpgradeNotice"
    >
      <p data-testid="agents-upgrade-banner-nodes">{{ upgradeBannerNodesText }}</p>
      <template #actions>
        <BaseButton variant="secondary" size="sm" data-testid="agents-upgrade-guide-btn" @click="upgradeGuideOpen = true">
          {{ t('agents.upgrade.openGuide') }}
        </BaseButton>
        <BaseButton
          v-if="upgradeTotal === 1 && needsUpgradeAgents.length === 1"
          variant="ghost"
          size="sm"
          data-testid="agents-upgrade-view-node"
          @click="router.push(`/agents/${needsUpgradeAgents[0].id}`)"
        >
          {{ t('agents.upgrade.viewNode') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <AgentFilterBar
      v-model:view="view"
      v-model:search-query="searchQuery"
      v-model:status-filter="statusFilter"
      v-model:mode-filter="modeFilter"
      v-model:tag-filter="tagFilter"
      v-model:sort-field="sortField"
      v-model:sort-order="sortOrder"
      class="agents-page__filters"
      :available-tags="availableTags"
      :has-active-filters="hasActiveFilters"
      @clear-filters="clearFilters"
      @toggle-sort-order="toggleSortOrder"
    >
      <template #actions>
        <BaseButton
          v-if="canBulk"
          variant="secondary"
          class="agents-page__bulk-toggle"
          :class="{ 'is-active': bulkMode }"
          :aria-pressed="bulkMode ? 'true' : 'false'"
          :title="t('agents.page.bulkTitle')"
          data-testid="agents-bulk-toggle"
          @click="toggleBulkMode"
        >
          <span class="i-ph-check-square-offset" aria-hidden="true"></span>
          <span class="agents-page__btn-text">{{ bulkMode ? t('agents.page.exitBulk') : t('agents.page.bulk') }}</span>
        </BaseButton>
      </template>
    </AgentFilterBar>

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
      <div
        v-for="agent in pagedAgents"
        :key="agent.id"
        class="agent-grid__item"
        :class="{ 'agent-grid__item--selected': bulkMode && bulk.isSelected(String(agent.id)) }"
      >
        <label v-if="bulkMode" class="agent-grid__select" @click.stop>
          <input
            type="checkbox"
            class="agent-grid__checkbox"
            :aria-label="t('agents.page.selectNodeAria', { name: agent.name })"
            :checked="bulk.isSelected(String(agent.id))"
            @change="onSelectAgent(agent)"
          />
          <span>{{ t('agents.page.selectShort') }}</span>
        </label>
        <AgentMonitorCard
          :agent="agent"
          @details="agent => (bulkMode ? onSelectAgent(agent) : router.push(`/agents/${agent.id}`))"
        />
      </div>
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
      @view-node="item => router.push(`/agents/${item.id}`)"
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
      :loading="deleteAgent.isPending?.value"
      @confirm="confirmDelete"
      @cancel="deletingAgent = null"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('agents.page.bulkDeleteTitle')"
      :message="t('agents.page.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />
  </div>
</template>

<script setup>
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { useDeleteAgent } from '../hooks/useAgents'
import { useAgentsPage } from '../hooks/useAgentsPage'
import { tagFilterOptions } from '../hooks/useListTagFacets'
import { tagFacetEntries } from '../api/listContracts.js'
import { useAgentMonitorStream } from '../hooks/useAgentMonitorStream'
import { mergeAgentsWithMonitor } from '../utils/agentMonitor.js'
import { useAgentFilters } from '../hooks/useAgentFilters'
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
import BaseIconButton from '../components/base/BaseIconButton.vue'
import PageHeader from '../components/base/PageHeader.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import { applyConfig, deleteAgent as apiDeleteAgent } from '../api'
import { useAgent } from '../context/AgentContext'
import { messageStore } from '../stores/messages'
import { DOC_LINKS } from '../constants/docLinks'

const router = useRouter()
const { t } = useI18n()
const { selectedAgentId } = useAgent()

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
  toggleSortOrder,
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
const deleteAgent = useDeleteAgent()

const monitorStreamEnabled = ref(false)
const { data: monitorAgents, active: monitorStreamActive } = useAgentMonitorStream({ enabled: monitorStreamEnabled })

const pageItems = computed(() => data.value?.items ?? [])
// Rows of the current page, with the live monitor overlay in the card view.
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

watch(view, () => {
  monitorStreamEnabled.value = view.value === 'monitor'
}, { immediate: true })

// Reset to page 1 only on user-side input changes, never on background polls.
watch([listParams, view], () => {
  page.value = 1
})
watch(() => Math.ceil(filteredTotal.value / AGENT_PAGE_SIZE), (totalPages) => {
  if (data.value && page.value > totalPages) page.value = Math.max(1, totalPages)
})

// ---- Needs-upgrade notice (dismissible for the session per affected count) ----
// The server counts nodes that need an upgrade; their names come from one
// small status=upgrade page, fetched only when there is any.
const upgradeCount = computed(() => Number(counts.value.upgrade) || 0)
const { data: upgradeData } = useAgentsPage({
  page: 1,
  pageSize: 100,
  status: 'upgrade',
  enabled: computed(() => upgradeCount.value > 0),
})
const needsUpgradeAgents = computed(() => {
  if (!upgradeCount.value) return []
  return (upgradeData.value?.items || []).filter(isAgentNeedsUpgrade)
})
// The server count; the loaded page (≤100) only supplies names and links.
const upgradeTotal = computed(() => Math.max(upgradeCount.value, needsUpgradeAgents.value.length))
const UPGRADE_NOTICE_KEY = 'nre_agents_upgrade_notice_dismissed'
const upgradeGuideOpen = ref(false)
const upgradeNoticeDismissedCount = ref(readDismissedCount())

function readDismissedCount() {
  try {
    return Number(sessionStorage.getItem(UPGRADE_NOTICE_KEY)) || 0
  } catch {
    return 0
  }
}

const upgradeNoticeDismissed = computed(() => (
  upgradeNoticeDismissedCount.value > 0 && upgradeNoticeDismissedCount.value === upgradeTotal.value
))

function dismissUpgradeNotice() {
  upgradeNoticeDismissedCount.value = upgradeTotal.value
  try {
    sessionStorage.setItem(UPGRADE_NOTICE_KEY, String(upgradeTotal.value))
  } catch {
    // Storage unavailable: dismissal lasts for this page only.
  }
}

const upgradeBannerNodesText = computed(() => {
  const list = needsUpgradeAgents.value
  if (!list.length) return ''
  const preview = list.slice(0, 3).map((item) => item.name || item.id).join(', ')
  if (upgradeTotal.value <= 3) return t('agents.upgrade.bannerNodes', { names: preview })
  return t('agents.upgrade.bannerNodes', {
    names: t('agents.upgrade.bannerMoreNodes', { names: preview, count: upgradeTotal.value }),
  })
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
  { id: 'apply', label: t('agents.page.bulkApplyAction'), variant: 'secondary' },
  { id: 'delete', label: t('agents.page.bulkDeleteAction'), variant: 'danger-soft' },
])
const pageAgentIds = computed(() => pagedAgents.value.map((agent) => String(agent.id)))
const bulk = useBulkSelection(pageAgentIds)
const canBulk = computed(() => hasResult.value)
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
  if (!bulkMode.value || !agent?.id) return
  bulk.toggle(String(agent.id))
}

watch([listParams, view, page], () => {
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageAgentIds, (ids) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(ids)
  const kept = bulk.selectedList.value.filter((id) => visible.has(id))
  if (kept.length !== bulk.selectedCount.value) bulk.setSelection(kept)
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
  if (actionId === 'apply') runBulkApply()
  else if (actionId === 'delete') openBulkDelete()
}

async function runBulkApply() {
  const targets = selectedAgentsList()
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (agent) => applyConfig(agent.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('agents.page.bulkApplyAction'))
  if (result.failed.length) messageStore.error(summary, t('agents.page.bulkApplyPartialError'))
  else messageStore.success(summary)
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
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (agent) => {
    if (agent.is_local) {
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
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}

// ---- Header summary (server counts) ----
const subtitleText = computed(() => {
  const params = {
    total: Number(counts.value.all) || 0,
    shown: filteredTotal.value,
    online: Number(counts.value.online) || 0,
  }
  const base = hasActiveFilters.value
    ? t('agents.page.subtitleFiltered', params)
    : t('agents.page.subtitleTotal', params)
  if (upgradeCount.value > 0) {
    return `${base}${t('agents.page.subtitleUpgradeSuffix', { count: upgradeCount.value })}`
  }
  return base
})

// ---- Join / edit / delete / push ----
const showJoinModal = ref(false)
const editingAgent = ref(null)
const deletingAgent = ref(null)
const applying = ref(false)
let disposed = false

onScopeDispose(() => {
  disposed = true
})

const joinModalMounted = ref(false)

function openJoinModal() {
  joinModalMounted.value = true
  showJoinModal.value = true
}

async function handleApply() {
  if (!selectedAgentId.value || applying.value) return
  applying.value = true
  try {
    await applyConfig(selectedAgentId.value)
  } finally {
    if (!disposed) applying.value = false
  }
}

function startEdit(agent) {
  editingAgent.value = agent
}

function startDelete(agent) {
  deletingAgent.value = agent
}

function confirmDelete() {
  if (deletingAgent.value) {
    deleteAgent.mutate(deletingAgent.value.id)
  }
  deletingAgent.value = null
}
</script>

<style scoped>
.agents-page {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  margin: 0 auto;
  animation: fadeInUp var(--duration-normal) var(--ease-default) both;
}

.agents-page :deep(.page-header) {
  margin-bottom: 0;
}

.agents-page__spin {
  animation: agents-page-spin 0.9s linear infinite;
}

@keyframes agents-page-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .agents-page__spin {
    animation: none;
  }
}

.agents-page__bulk-toggle.is-active {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-default));
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.agent-list-move {
  transition: transform 0.3s ease;
}

.agent-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(300px, 100%), 1fr));
  gap: var(--space-4);
  align-items: start;
}

@media (min-width: 1280px) {
  .agent-grid {
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  }
}

.agent-grid__item {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: var(--space-1-5);
  width: 100%;
  min-width: 0;
}

.agent-grid__item--selected {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
  border-radius: var(--radius-card);
}

.agent-grid__select {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-0-5) var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: pointer;
  user-select: none;
}

.agent-grid__checkbox {
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.agents-page--bulk-active {
  padding-bottom: 4.5rem;
}

@media (max-width: 640px) {
  .agents-page__btn-text {
    display: none;
  }

  .agent-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
  }
}

@media (min-width: 1920px) {
  .agents-page { max-width: 1600px; }
}
</style>

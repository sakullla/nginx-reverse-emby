<template>
  <div class="relay-page" :class="{ 'relay-page--bulk-active': bulkBarVisible }">
    <PageHeader
      :title="t('infra.relay.title')"
      :description="subtitleText"
      class="relay-page__header"
    >
      <template #badge>
        <InfoTip
          :label="t('infra.relay.autoManageBannerTitle')"
          :content="t('infra.relay.autoManageBannerBody')"
          :learn-more-href="DOC_LINKS.relay"
          placement="bottom"
          data-testid="relay-auto-manage-callout"
        />
      </template>
      <template #actions>
        <BaseButton
          variant="ghost"
          class="relay-page__docs"
          :href="DOC_LINKS.relay"
          target="_blank"
          rel="noopener"
          :title="t('infra.common.docs')"
          :aria-label="t('infra.common.docs')"
        >
          <span class="i-ph-book-open-text" aria-hidden="true"></span>
        </BaseButton>
        <BaseButton
          v-if="canBulk"
          variant="secondary"
          class="relay-page__bulk-toggle"
          :class="{ 'is-active': bulkMode }"
          :aria-pressed="bulkMode ? 'true' : 'false'"
          :title="t('infra.common.bulkTitle')"
          data-testid="relay-bulk-toggle"
          @click="toggleBulkMode"
        >
          <span class="i-ph-checks" aria-hidden="true"></span>
          <span class="btn-text">{{ bulkMode ? t('infra.common.exitBulk') : t('infra.common.bulk') }}</span>
        </BaseButton>
        <BaseButton
          v-if="canCreate"
          variant="primary"
          :title="t('infra.relay.createBtn')"
          :aria-label="t('infra.relay.createBtn')"
          @click="startCreate"
        >
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          <span class="btn-text">{{ t('infra.relay.createBtn') }}</span>
        </BaseButton>
      </template>
    </PageHeader>

    <OperationStatusList />

    <BeginnerTip
      v-if="hasNodes && !showListError && listeners.length > 0"
      badge
      dismissible
      storage-key="nre.tip.relay.autoManaged"
      icon="i-ph-arrows-left-right"
      tone="accent"
      class="relay-page__tip"
      :title="t('infra.relay.beginnerTipTitle')"
      :description="t('infra.relay.beginnerTipDesc')"
      data-testid="relay-beginner-tip"
    >
      <template #actions>
        <BaseButton variant="secondary" size="sm" to="/services" data-testid="relay-tip-services">
          <span class="i-ph-stack" aria-hidden="true"></span>
          {{ t('infra.relay.goToServicesCta') }}
        </BaseButton>
      </template>
    </BeginnerTip>

    <InfraListToolbar
      v-if="hasNodes"
      :search="searchQuery"
      :search-placeholder="t('infra.relay.searchPlaceholder')"
      :fields="filterFields"
      :values="filterValues"
      :agent-id="agentFilter"
      picker-kind="relay_scope"
      :show-view-toggle="showViewToggle"
      :view="view"
      @update:search="searchQuery = $event"
      @update:filter="onFilterUpdate"
      @update:agent-id="handleAgentSelect"
      @update:view="view = $event"
      @clear-filters="clearFilterFields"
      @filters-open="filterOptionsWanted = true"
    />

    <EmptyState
      v-if="!hasNodes"
      illustration="nodes"
      :title="t('infra.common.noNodesTitle')"
      :description="t('infra.relay.noNodesDesc')"
    >
      <template #action>
        <BaseButton variant="primary" to="/agents">{{ t('infra.common.addNodeCta') }}</BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-else-if="isLoading" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <ErrorState
      v-else-if="showListError"
      :title="t('infra.relay.loadErrorTitle')"
      :message="listErrorMessage"
      :retrying="isListFetching"
      @retry="retryList"
    />

    <EmptyState
      v-else-if="showNoMatch"
      illustration="search"
      :title="t('infra.relay.noMatchTitle')"
      :description="activeFilterDescription"
    >
      <template #action>
        <BaseButton variant="secondary" data-testid="relay-clear-filters" @click="clearAllFilters">
          {{ t('infra.common.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if="!listeners.length"
      illustration="generic"
      :title="t('infra.relay.emptyTitle')"
      :description="!canCreate ? t('infra.common.allNodesSelectFirst') : t('infra.relay.emptyHint')"
      data-testid="relay-empty"
    >
      <template v-if="canCreate" #action>
        <div class="relay-page__empty-actions">
          <BaseButton variant="primary" to="/services" data-testid="relay-empty-services">
            <span class="i-ph-stack" aria-hidden="true"></span>
            {{ t('infra.relay.goToServicesCta') }}
          </BaseButton>
          <BaseButton variant="secondary" data-testid="relay-empty-create" @click="startCreate">
            <span class="i-ph-plus-bold" aria-hidden="true"></span>
            {{ t('infra.relay.emptyCreateCta') }}
          </BaseButton>
        </div>
      </template>
    </EmptyState>

    <div v-show="listeners.length && view === 'card'" class="relay-grid">
      <RelayCard
        v-for="listener in listeners"
        :key="listenerKey(listener)"
        :listener="listener"
        :agent="listAgent"
        :traffic="trafficForListener(listener)"
        :agent-node-total="nodeTotalFor(listener)"
        :selectable="bulkMode"
        :selected="bulk.isSelected(listenerKey(listener))"
        @select="onSelectListener"
        @edit="startEdit"
        @toggle="toggleListener"
        @delete="startDelete"
        @traffic-click="openTrendModal"
      />
    </div>

    <RelayTable
      v-show="listeners.length && view === 'list'"
      :listeners="listeners"
      :agent="listAgent"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectListener"
      @select-all="bulk.toggleAll()"
      @edit="startEdit"
      @toggle="toggleListener"
      @delete="startDelete"
      @traffic-click="openTrendModal"
    />

    <ListPagination
      v-if="hasNodes && listTotal > 0"
      :page="page"
      :page-size="pageSize"
      :total="listTotal"
      @update:page="page = $event"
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

    <BaseModal
      :model-value="showAddForm || !!editingListener"
      :title="editingListener ? t('infra.relay.modalEditTitle') : t('infra.relay.modalCreateTitle')"
      :subtitle="formModalSubtitle"
      size="xl"
      :close-on-click-modal="false"
      :before-close="formGuard.guardBeforeClose"
      @update:model-value="handleFormModalUpdate"
    >
      <RelayListenerForm
        :initial-data="editingListener"
        :agent-id="formAgentId"
        @dirty-change="formDirty = $event"
        @success="closeForm"
        @cancel="requestCloseForm"
      />
    </BaseModal>

    <ConfirmDialog
      v-model="formGuard.confirmOpen.value"
      :title="t('infra.common.unsavedTitle')"
      :message="t('infra.common.unsavedMessage')"
      :confirm-text="t('infra.common.unsavedConfirm')"
      :cancel-text="t('infra.common.unsavedCancel')"
      tone="danger"
      data-test="relay-unsaved-confirm"
      @confirm="formGuard.confirmLeave()"
      @cancel="formGuard.cancelLeave()"
    />

    <DeleteConfirmDialog
      :show="!!deletingListener"
      :title="t('infra.relay.deleteTitle')"
      :message="t('infra.relay.deleteMessage')"
      :name="deletingListener?.name"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteRelayListener.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="deletingListener = null"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('infra.relay.bulkDeleteTitle')"
      :message="t('infra.relay.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />

    <TrafficTrendModal
      v-model:visible="trendModal.visible"
      :agent-id="trendModal.agentId"
      :scope-type="trendModal.scopeType"
      :scope-id="trendModal.scopeId"
      :scope-label="trendModal.scopeLabel"
      :direction="trafficDirection"
    />

    <NodePickDialog
      :visible="showCreateAgentPicker"
      kind="relay_owner"
      @select="confirmCreateAgent"
      @cancel="showCreateAgentPicker = false"
    />
  </div>
</template>

<script setup>
import { computed, markRaw, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { useI18n } from '../i18n/index.js'
import { useRelayListenersList, useDeleteRelayListener, useUpdateRelayListener } from '../hooks/useRelayListeners'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import { useDebouncedRef } from '../hooks/useDebouncedRef'
import { tagFilterOptions, useListTagFacets } from '../hooks/useListTagFacets'
import { useCertificateOptionById } from '../hooks/useCertificateOptions'
import CertificatePicker from '../components/pickers/CertificatePicker.vue'
import * as api from '../api'
import { parseIdQuery } from '../hooks/useIdSearch'
import { useTrafficSummaryForResources } from '../hooks/useTrafficSummaryForResources'
import RelayListenerForm from '../components/RelayListenerForm.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BeginnerTip from '../components/base/BeginnerTip.vue'
import InfoTip from '../components/base/InfoTip.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import PageHeader from '../components/base/PageHeader.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import NodePickDialog from '../components/common/NodePickDialog.vue'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import RelayCard from '../components/relay/RelayCard.vue'
import InfraListToolbar from '../components/certs/InfraListToolbar.vue'
import { useInfraNodeScope } from '../components/certs/useInfraNodeScope.js'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import ListPagination from '../components/common/ListPagination.vue'
import RelayTable from '../components/relay/RelayTable.vue'
import { useListFirstView } from '../components/certs/infraFilters.js'
import { useListFilterUrl } from '../composables/useListFilterUrl'
import TrafficTrendModal from '../components/traffic/TrafficTrendModal.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { ALL_AGENTS_FILTER } from '../utils/agentFilter.js'
import { resolveMutationAgentId } from '../utils/resolveResourceAgent.js'
import { DOC_LINKS } from '../constants/docLinks'
import { messageStore } from '../stores/messages'
import { formatResourceInUseError } from '../components/relay/serviceReferences.js'

const route = useRoute()
const router = useRouter()
const { locale, t } = useI18n()
const { view } = useListFirstView('relay')
const agentContext = useAgent()
const { selectedAgentId } = agentContext
const systemInfo = agentContext.systemInfo || ref(null)

const formAgentId = ref('')
const showCreateAgentPicker = ref(false)

// Node scope without loading every node: the list request starts at once.
const {
  agentFilter: scopeFilter,
  agentId,
  hasNodes,
  selectedAgent,
  agentById,
  resolveCreateOwner
} = useInfraNodeScope({ route, selectedAgentId, extraIds: () => [formAgentId.value] })

const canCreate = computed(() => hasNodes.value)
const formAgent = computed(() => agentById(formAgentId.value))
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? t('infra.common.targetNodeSubtitle', { name }) : ''
})

const page = ref(1)
const pageSize = 20

function isPositiveIntString(value) {
  const num = Number(value)
  return Number.isInteger(num) && num > 0
}

const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router,
  schema: {
    search: { key: 'search', type: 'string', baseline: '' },
    enabled: { key: 'enabled', type: 'enum', values: ['true', 'false'], baseline: '' },
    sync: { key: 'sync', type: 'enum', values: ['applied', 'pending'], baseline: '' },
    ownership: { key: 'ownership', type: 'enum', values: ['managed', 'manual'], baseline: '' },
    tags: { key: 'tags', type: 'list', baseline: [] },
    certificate_id: { key: 'cert', type: 'string', baseline: '', validate: isPositiveIntString }
  }
})

const searchQuery = computed({
  get: () => urlFilters.search ?? '',
  set: (value) => setUrlFilter('search', value)
})
// Search (including "#id=N") runs on the server, debounced; an exact id is
// looked up on every node.
const listQ = useDebouncedRef(() => String(searchQuery.value || '').trim())
const idSearch = computed(() => Boolean(parseIdQuery(listQ.value)))
const agentFilter = computed(() => (idSearch.value ? ALL_AGENTS_FILTER : scopeFilter.value))
// Rows show their node unless the list is scoped to one node.
const listAgent = computed(() => (idSearch.value ? null : selectedAgent.value))

const enabledStatusValue = computed(() => urlFilters.enabled ?? '')
const enabledFilter = computed(() => {
  if (enabledStatusValue.value === 'true') return true
  if (enabledStatusValue.value === 'false') return false
  return undefined
})
const syncValue = computed(() => urlFilters.sync ?? '')
const ownershipValue = computed(() => urlFilters.ownership ?? '')
const tagsValue = computed(() => (Array.isArray(urlFilters.tags) ? urlFilters.tags : []))
const certificateIdValue = computed(() => urlFilters.certificate_id ?? '')

const filterValues = computed(() => ({
  enabled: enabledStatusValue.value,
  ownership: ownershipValue.value,
  sync: syncValue.value,
  tags: tagsValue.value,
  certificate_id: certificateIdValue.value
}))

function onFilterUpdate({ key, value }) {
  setUrlFilter(key, value, { immediate: true })
}

// Tag choices load once the Filters panel opens: the tag facet of the whole
// list (every filter except tags), plus the tags already selected.
const filterOptionsWanted = ref(false)
const optionsEnabled = computed(() => filterOptionsWanted.value && hasNodes.value)
const tagOptions = computed(() => tagFilterOptions(tagFacets.tags.value, tagsValue.value))

// The certificate filter is a searchable, paged picker over /certificates
// (scoped to the selected node); the active certificate is resolved by id
// for its chip.
const selectedCertificate = useCertificateOptionById(certificateIdValue)
const certificateOptions = computed(() => {
  const selected = String(certificateIdValue.value || '')
  if (!selected) return []
  const cert = selectedCertificate.data.value
  return [{ value: selected, label: cert?.domain ? `#${selected} ${cert.domain}` : `#${selected}` }]
})
const certificatePicker = markRaw(CertificatePicker)

const filterFields = computed(() => [
  {
    key: 'enabled',
    label: t('infra.relay.filterEnabled'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'true', label: t('infra.common.enabled') },
      { value: 'false', label: t('infra.common.disabled') }
    ]
  },
  {
    key: 'ownership',
    label: t('infra.relay.filterOwnership'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'managed', label: t('infra.relay.filterOwnershipManaged') },
      { value: 'manual', label: t('infra.relay.filterOwnershipManual') }
    ]
  },
  { key: 'tags', label: t('infra.relay.filterTags'), type: 'multi', options: tagOptions.value },
  {
    key: 'certificate_id',
    label: t('infra.relay.filterCert'),
    type: 'component',
    component: certificatePicker,
    props: { agentId: agentId.value || '', placeholder: t('infra.common.all'), kind: 'relay_certificate_filter' },
    options: certificateOptions.value
  },
  {
    key: 'sync',
    label: t('infra.relay.filterSync'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'applied', label: t('infra.relay.filterSyncApplied') },
      { value: 'pending', label: t('infra.relay.filterSyncPending') }
    ]
  }
])

const hasActiveFilters = computed(() => (
  Boolean(String(searchQuery.value || '').trim())
  || enabledStatusValue.value !== ''
  || ownershipValue.value !== ''
  || syncValue.value !== ''
  || tagsValue.value.length > 0
  || certificateIdValue.value !== ''
))

watch(
  [agentFilter, listQ, enabledStatusValue, ownershipValue, syncValue, tagsValue, certificateIdValue],
  () => { page.value = 1 }
)

// Ownership is filtered server-side, so the total and pages follow it.
const listFilters = computed(() => ({
  tags: tagsValue.value,
  sync: syncValue.value || undefined,
  certificateId: certificateIdValue.value || undefined,
  ownership: ownershipValue.value || undefined
}))

// Tag facet of the list under every active filter except tags.
const tagFacets = useListTagFacets({
  resourceKey: 'relayListeners',
  fetcher: (params) => api.fetchRelayListenersPage(params),
  agentFilter,
  q: listQ,
  enabledFilter,
  filters: listFilters,
  enabled: optionsEnabled
})

const {
  data: listenersPage,
  isLoading,
  isError: isListErrorRef,
  error: listErrorRef,
  isFetching: isListFetchingRef,
  refetch: refetchList
} = useRelayListenersList({
  agentFilter,
  page,
  pageSize,
  q: listQ,
  enabledFilter,
  filters: listFilters,
  enabled: hasNodes
})
const deleteRelayListener = useDeleteRelayListener(agentId)
const updateRelayListener = useUpdateRelayListener(agentId)
const listeners = computed(() => listenersPage.value?.items ?? [])
const listTotal = computed(() => listenersPage.value?.total ?? 0)

const subtitleText = computed(() => {
  if (!hasNodes.value) return t('infra.relay.subtitleNoAgents')
  const count = t('infra.relay.subtitleCount', { total: listTotal.value, page: listeners.value.length })
  return `${count} · ${t('infra.relay.autoManageNote')}`
})

const isListError = computed(() => isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  const error = listErrorRef?.value
  return String(error?.response?.data?.message || error?.message || '').trim() || t('infra.common.networkRetryHint')
})
const showListError = computed(() => (
  isListError.value
  && !listeners.value.length
  && !isLoading.value
))
const showNoMatch = computed(() => (
  hasActiveFilters.value
  && !isLoading.value
  && Boolean(listenersPage.value)
  && !listeners.value.length
))
const showViewToggle = computed(() => (
  listTotal.value > 0 || Boolean(searchQuery.value)
))

function retryList() {
  refetchList?.()
}

watch(isListError, (failed) => {
  if (failed && listeners.value.length) messageStore.error(listErrorRef?.value, t('infra.relay.refreshErrorTitle'))
})

const activeFilterDescription = computed(() => {
  const parts = []
  const search = String(searchQuery.value || '').trim()
  const sep = locale.value === 'en-US' ? ', ' : '、'
  const colon = locale.value === 'en-US' ? ': ' : '：'
  const joiner = locale.value === 'en-US' ? '; ' : '；'
  if (search) parts.push(t('infra.common.searchCondition', { q: search }))
  for (const field of filterFields.value) {
    const value = filterValues.value[field.key]
    if (Array.isArray(value) ? !value.length : value === '' || value == null) continue
    const values = Array.isArray(value) ? value : [value]
    const labels = values.map((item) => field.options?.find((option) => String(option.value) === String(item))?.label || item)
    parts.push(`${field.label}${colon}${labels.join(sep)}`)
  }
  return parts.length ? t('infra.common.activeFiltersPrefix', { parts: parts.join(joiner) }) : ''
})

function clearFilterFields() {
  const keys = ['enabled', 'ownership', 'sync', 'tags', 'certificate_id']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

function clearAllFilters() {
  const keys = ['search', 'enabled', 'ownership', 'sync', 'tags', 'certificate_id']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

const trafficStatsEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)
const { nodeTotalFor, trafficFor: trafficForListener } = useTrafficSummaryForResources({
  agentId: computed(() => (idSearch.value ? null : agentId.value)),
  items: listeners,
  trafficStatsEnabled,
  mapName: 'relay_listeners'
})

const showAddForm = ref(false)
const editingListener = ref(null)
const formDirty = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const deletingListener = ref(null)
const deleteError = ref('')

const trendModal = ref({ visible: false, agentId: '', scopeType: '', scopeId: '', scopeLabel: '' })
const trafficDirection = ref('both')

function openTrendModal(listener) {
  const id = requireMutationAgent(listener, t('infra.relay.actionTraffic'))
  if (!id) return
  trendModal.value = {
    visible: true,
    agentId: id,
    scopeType: 'relay_listener',
    scopeId: String(listener.id),
    scopeLabel: t('infra.relay.trafficScopeLabel', { id: listener.id })
  }
}

function requireMutationAgent(resource, actionLabel) {
  const resolved = resolveMutationAgentId(resource, agentFilter.value, {
    fallbackAgentId: agentId.value,
  })
  if (!resolved.agentId) {
    messageStore.error(resolved.error || t('infra.common.missingNodeOwner', { action: actionLabel }))
    return null
  }
  return resolved.agentId
}

function startCreate() {
  const resolved = resolveCreateOwner()
  if (resolved.agentId) {
    formAgentId.value = resolved.agentId
    formDirty.value = false
    showAddForm.value = true
    return
  }
  if (resolved.needsSelection) {
    showCreateAgentPicker.value = true
    return
  }
  messageStore.error(t('infra.common.selectNodeFirst'))
}

function confirmCreateAgent(agent) {
  const id = String(agent?.id || agent?.agent_id || '').trim()
  if (!id) {
    messageStore.error(t('infra.common.selectValidNode'))
    return
  }
  formAgentId.value = id
  formDirty.value = false
  showCreateAgentPicker.value = false
  showAddForm.value = true
}

function handleAgentSelect(id) {
  router.replace({ query: { ...route.query, agentId: id } })
}

function startEdit(listener) {
  const target = requireMutationAgent(listener, t('infra.relay.actionEdit'))
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingListener.value = listener
}

function startDelete(listener) {
  deletingListener.value = listener
  deleteError.value = ''
}

function closeForm() {
  showAddForm.value = false
  editingListener.value = null
  formDirty.value = false
  formGuard.reset()
}

function handleFormModalUpdate(nextOpen) {
  if (!nextOpen) closeForm()
}

function requestCloseForm() {
  formGuard.requestLeave(() => closeForm())
}

function toggleListener(listener) {
  const target = requireMutationAgent(listener, t('infra.relay.actionToggle'))
  if (!target) return
  updateRelayListener.mutate({ id: listener.id, enabled: !listener.enabled, agentId: target })
}

async function confirmDelete() {
  if (!deletingListener.value) return
  const target = requireMutationAgent(deletingListener.value, t('infra.relay.actionDelete'))
  if (!target) return
  try {
    await deleteRelayListener.mutateAsync({ id: deletingListener.value.id, agentId: target })
    deleteError.value = ''
    deletingListener.value = null
  } catch (err) {
    deleteError.value = formatResourceInUseError(err, t('infra.common.deleteFailed'), t)
  }
}

const queryClient = useQueryClient()
const bulkMode = ref(false)
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'enable', label: t('infra.relay.bulkEnable'), variant: 'secondary' },
  { id: 'disable', label: t('infra.relay.bulkDisable'), variant: 'secondary' },
  { id: 'delete', label: t('infra.relay.bulkDelete'), variant: 'danger-soft' }
])

function listenerKey(listener) {
  return `${listener?.agent_id ?? ''}:${listener?.id ?? ''}`
}

const pageListenerKeys = computed(() => listeners.value.map(listenerKey))
const bulk = useBulkSelection(pageListenerKeys)
const canBulk = computed(() => listeners.value.length > 0)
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

function onSelectListener(listener) {
  if (!bulkMode.value) return
  bulk.toggle(listenerKey(listener))
}

watch([agentFilter, searchQuery, enabledStatusValue, ownershipValue, syncValue, tagsValue, certificateIdValue, page], () => {
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageListenerKeys, (keys) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(keys)
  const kept = bulk.selectedList.value.filter((key) => visible.has(key))
  if (kept.length !== bulk.selectedCount.value) bulk.setSelection(kept)
})

watch(canBulk, (available) => {
  if (!available && bulkMode.value && !bulkBusy.value) exitBulkMode()
})

function selectedListeners() {
  const byKey = new Map(listeners.value.map((listener) => [listenerKey(listener), listener]))
  return bulk.selectedList.value.map((key) => byKey.get(key)).filter(Boolean)
}

function bulkTarget(listener) {
  const resolved = resolveMutationAgentId(listener, agentFilter.value, { fallbackAgentId: agentId.value })
  if (!resolved.agentId) throw new Error(resolved.error || t('infra.common.missingNodeOwnerShort'))
  return resolved.agentId
}

async function executeBulk(items, task) {
  const byKey = new Map(items.map((listener) => [listenerKey(listener), listener]))
  bulkBusy.value = true
  bulkProgress.value = { done: 0, total: byKey.size }
  try {
    return await runBulk([...byKey.keys()], (key) => task(byKey.get(key)), {
      onProgress: (progress) => { bulkProgress.value = progress },
      onSettled: () => {
        invalidateResourceList(queryClient, 'relayListeners')
        queryClient.invalidateQueries({ queryKey: ['agents'] })
      }
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
  }
}

function onBulkAction(actionId) {
  if (actionId === 'enable') runBulkToggle(true)
  else if (actionId === 'disable') runBulkToggle(false)
  else if (actionId === 'delete') openBulkDelete()
}

async function runBulkToggle(enabled) {
  const targets = selectedListeners()
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (listener) => api.updateRelayListener(bulkTarget(listener), listener.id, { enabled }))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, enabled ? t('infra.relay.bulkEnable') : t('infra.relay.bulkDisable'))
  if (result.failed.length) {
    messageStore.error(summary, enabled ? t('infra.relay.bulkEnablePartialTitle') : t('infra.relay.bulkDisablePartialTitle'))
  } else {
    messageStore.success(summary)
  }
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
  const targets = selectedListeners()
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (listener) => api.deleteRelayListener(bulkTarget(listener), listener.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('infra.relay.bulkDelete'))
  if (result.failed.length) {
    bulkDeleteError.value = summary
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}
</script>

<style scoped>
.relay-page {
  max-width: none;
  margin: 0 auto;
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.relay-page--bulk-active {
  padding-bottom: 4.5rem;
}

.relay-page__header {
  margin-bottom: var(--space-4);
}

.relay-page__docs {
  width: var(--control-height-md);
  padding: 0;
}

.relay-page__tip {
  margin-bottom: var(--space-3);
}

.relay-page__empty-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
}

.relay-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: var(--space-3);
}

@media (min-width: 1280px) {
  .relay-grid { grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); }
}

@media (max-width: 640px) {
  .relay-grid {
    grid-template-columns: 1fr;
  }
}

.relay-grid,
.relay-page :deep(.relay-list) {
  animation: viewToggleIn var(--duration-normal) var(--ease-default) both;
}
@keyframes viewToggleIn {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (prefers-reduced-motion: reduce) {
  .relay-grid,
  .relay-page :deep(.relay-list) {
    animation: none;
  }
}
@media (min-width: 1920px) {
  .relay-page { max-width: 1600px; }
}
@media (min-width: 2560px) {
  .relay-page { max-width: 2000px; }
}
</style>

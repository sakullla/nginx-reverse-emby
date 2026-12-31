<template>
  <div
    class="relay-page infra-list-page"
    :class="{ 'infra-list-page--bulk-active': bulkBarVisible }"
    :style="bulkBarVisible ? { '--bulk-height': bulkHeight + 'px' } : undefined"
  >
    <ServiceReturnLink v-if="!denied" />
    <NetworkCenterChrome
      domain="relays"
      :title="t('infra.networkCenter.title')"
    >
      <template #actions>
        <ResourceListActions
          prefix="relay"
          :bulk-mode="bulkMode"
          :can-create="canCreate"
          :create-label="t('infra.relay.createBtn')"
          @create="startCreate"
        />
      </template>
    </NetworkCenterChrome>

    <OperationStatusList v-if="!denied" />

    <InfraListToolbar
      v-if="hasNodes && !denied"
      :inert="bulkBusy"
      :search="searchQuery"
      :search-placeholder="t('infra.relay.searchPlaceholder')"
      :fields="filterFields"
      :values="filterValues"
      :can-bulk="canBulk"
      :bulk-mode="bulkMode"
      :busy="bulkBusy"
      :show-view-toggle="showViewToggle"
      :view="view"
      @update:search="searchQuery = $event"
      @update:filter="onFilterUpdate"
      @update:view="view = $event"
      @toggle-bulk="toggleBulkMode"
      @clear-filters="clearFilters()"
      @filters-open="filterOptionsWanted = true"
    />

    <div v-if="hasNodes && !denied" ref="resultsStart" class="infra-list-page__tools" tabindex="-1">
      <InfraListShortcuts
        v-model:sort="sort"
        prefix="relay"
        :sort-options="sortOptions"
        :options="shortcuts"
        :values="filterValues"
        :total="waiting ? null : listTotal"
        :busy="bulkBusy"
        :exact-lookup="idSearch && !typing"
        :stale="isListError && !!listeners.length"
        :retrying="isListFetching"
        @filter="onFilterUpdate"
        @retry="retryList"
      />
    </div>

    <EmptyState
      v-if="!hasNodes"
      illustration="nodes"
      :title="t('infra.common.noNodesTitle')"
      :description="canAdmin ? t('infra.relay.noNodesDesc') : ''"
    >
      <template #action>
        <BaseButton v-if="canAdmin" variant="primary" to="/agents">{{ t('infra.common.addNodeCta') }}</BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-else-if="waiting" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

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
        <BaseButton variant="secondary" data-testid="relay-clear-filters" @click="clearFilters(true)">
          {{ t('infra.common.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if="!listeners.length"
      illustration="generic"
      :title="t('infra.relay.emptyTitle')"
      :description="canCreate ? t('infra.relay.emptyHint') : ''"
      data-testid="relay-empty"
    >
      <template v-if="canCreate" #action>
        <div class="infra-list-page__empty-actions">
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

    <div v-if="hasNodes && !waiting && listeners.length && view === 'card'" class="relay-grid infra-list-grid" :inert="bulkBusy">
      <RelayCard
        v-for="listener in listeners"
        :key="listenerKey(listener)"
        :listener="listener"
        :agent="listAgent"
        :traffic="trafficForListener(listener)"
        :agent-node-total="nodeTotalFor(listener)"
        :busy="pendingToggles.has(listenerKey(listener))"
        :selectable="bulkMode"
        :selected="bulk.isSelected(listenerKey(listener))"
        @select="onSelectListener"
        @edit="startEdit"
        @toggle="toggleListener"
        @select-tag="filterByTag"
        @delete="startDelete"
        @traffic-click="openTrendModal"
      />
    </div>

    <RelayTable
      v-else-if="hasNodes && !waiting && listeners.length && view === 'list'"
      :inert="bulkBusy"
      :listeners="listeners"
      :pending-toggles="pendingToggles"
      :agent="listAgent"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectListener"
      @select-tag="filterByTag"
      @select-all="bulk.toggleAll()"
      @edit="startEdit"
      @toggle="toggleListener"
      @delete="startDelete"
      @traffic-click="openTrendModal"
    />

    <ListPagination
      v-if="hasNodes && !waiting && listTotal > pageSize"
      :page="page"
      :page-size="pageSize"
      :total="listTotal"
      :busy="bulkBusy || typing"
      @update:page="changePage"
    />

    <BulkActionBar
      v-if="bulkBarVisible"
      ref="bulkBar"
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
      v-if="canManage"
      :model-value="showAddForm || !!editingListener"
      :title="editingListener ? t('infra.relay.modalEditTitle') : t('infra.relay.modalCreateTitle')"
      :subtitle="formModalSubtitle"
      size="lg"
      :prevent-close="formSaving"
      :close-on-click-modal="false"
      :before-close="formGuard.guardBeforeClose"
      @update:model-value="handleFormModalUpdate"
    >
      <RelayListenerForm
        :initial-data="editingListener"
        :agent-id="formAgentId"
        @dirty-change="formDirty = $event"
        @saving-change="formSaving = $event"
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

    <ResourceImpactDialog
      v-if="canManage"
      kind="relay"
      :show="!!deletingListener"
      :items="deletingListener ? [deletingListener] : []"
      :title="t('infra.relay.deleteTitle')"
      :message="t('infra.relay.deleteMessage')"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteRelayListener.isPending?.value"
      :error="deleteError"
      require-unused
      irreversible
      @confirm="confirmDelete"
      @cancel="deletingListener = null"
    />
    <ResourceImpactDialog
      v-if="canManage"
      kind="relay"
      :show="!!disablingListener"
      :items="disablingListener ? [disablingListener] : []"
      :title="t('infra.impact.confirmDisable')"
      :message="t('infra.impact.disable')"
      :confirm-text="t('infra.impact.confirmDisable')"
      :loading="!!disablingListener && pendingToggles.has(listenerKey(disablingListener))"
      :error="toggleError"
      require-unused
      @confirm="changeEnabled(disablingListener, false)"
      @cancel="disablingListener = null"
    />
    <ResourceImpactDialog
      v-if="canManage"
      kind="relay"
      :show="bulkDeleteOpen"
      :items="selected"
      :title="t('infra.relay.bulkDeleteTitle')"
      :message="t('infra.relay.bulkDeleteMessage', { count: selected.length })"
      :confirm-text="t(bulkDeleteError ? 'infra.impact.retryFailed' : 'infra.common.confirmDelete')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      require-unused
      irreversible
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />
    <ResourceImpactDialog
      v-if="canManage"
      kind="relay"
      :show="bulkSwitch !== null"
      :items="switchTargets"
      :title="t(bulkSwitch ? 'infra.relay.bulkEnable' : 'infra.relay.bulkDisable')"
      :message="t('infra.impact.selected', { count: switchTargets.length }) + (bulkSwitch ? '' : ' · ' + t('infra.impact.disable'))"
      :notice="skippedNotice"
      :confirm-text="t(toggleError ? 'infra.impact.retryFailed' : 'infra.impact.confirmChanges')"
      :loading="bulkBusy"
      :error="toggleError"
      :require-unused="bulkSwitch === false"
      @confirm="runBulkToggle"
      @cancel="bulkSwitch = null"
    />

    <TrafficTrendModal
      v-model:visible="trendModal.visible"
      :agent-id="trendModal.agentId"
      :scope-type="trendModal.scopeType"
      :scope-id="trendModal.scopeId"
      :scope-label="trendModal.scopeLabel"
      :direction="trendModal.policy?.direction || 'both'"
      :cycle-start-day="trendModal.policy?.cycle_start_day"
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
import { useResourceAccess, useResourceResult } from '../context/resourceAccess.js'
import { computed, markRaw, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { useI18n } from '../i18n/index.js'
import { useRelayListenersList, useDeleteRelayListener, useUpdateRelayListener } from '../hooks/useRelayListeners'
import { RELAY_LISTENER_OPTIONS_QUERY_KEY } from '../hooks/useRelayListenerOptions'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import { useElementSize } from '@vueuse/core'
import { tagFilterOptions, useListTagFacets } from '../hooks/useListTagFacets'
import { useCertificateOptionById } from '../hooks/useCertificateOptions'
import CertificatePicker from '../components/pickers/CertificatePicker.vue'
import * as api from '../api'
import ResourceImpactDialog from '../components/certs/ResourceImpactDialog.vue'
import { useTrafficSummaryForResources } from '../hooks/useTrafficSummaryForResources'
import RelayListenerForm from '../components/RelayListenerForm.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import NetworkCenterChrome from '../components/relay/NetworkCenterChrome.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import NodePickDialog from '../components/common/NodePickDialog.vue'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import { listenerKey } from '../components/relay/relayPresentation'
import RelayCard from '../components/relay/RelayCard.vue'
import ResourceListActions from '../components/common/ResourceListActions.vue'
import InfraListToolbar from '../components/certs/InfraListToolbar.vue'
import { useInfraNodeScope } from '../components/certs/useInfraNodeScope.js'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import ListPagination from '../components/common/ListPagination.vue'
import RelayTable from '../components/relay/RelayTable.vue'
import { isFilterActive, useListFirstView } from '../components/certs/infraFilters.js'
import { nodeScopeField } from '../components/certs/nodeScopeField.js'
import InfraListShortcuts from '../components/certs/InfraListShortcuts.vue'
import { useInfraListFilters } from '../components/certs/useInfraListFilters.js'
import TrafficTrendModal from '../components/traffic/TrafficTrendModal.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { ALL_AGENTS_FILTER } from '../utils/agentFilter.js'
import { resolveMutationAgentId } from '../utils/resolveResourceAgent.js'
import { messageStore } from '../stores/messages'
import { formatResourceInUseError, isManagedListener } from '../components/relay/serviceReferences.js'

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
  canFilterByNode,
  scopeValue,
  selectedAgent,
  agentById,
  resolveCreateOwner
} = useInfraNodeScope({ route, selectedAgentId, extraIds: () => [formAgentId.value] })

const { canRead, canWrite, canAdmin } = useResourceAccess()
const canCreate = computed(() => canManage.value && hasNodes.value)
const formAgent = computed(() => agentById(formAgentId.value))
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? t('infra.common.targetNodeSubtitle', { name }) : ''
})

function isPositiveIntString(value) {
  const num = Number(value)
  return Number.isInteger(num) && num > 0
}

const {
  urlFilters, setUrlFilter, onFilterUpdate, sort, page, pageSize, changePage,
  resultsStart, followTotal, searchQuery, listQ, idSearch, typing
} = useInfraListFilters({
  route, router,
  sortFields: ['name', 'listen_port', 'agent_name', '-id'],
  fields: {
    enabled: { key: 'enabled', type: 'enum', values: ['true', 'false'], baseline: '' },
    sync: { key: 'sync', type: 'enum', values: ['applied', 'pending'], baseline: '' },
    ownership: { key: 'ownership', type: 'enum', values: ['managed', 'manual'], baseline: '' },
    tags: { key: 'tags', type: 'list', baseline: [] },
    certificate_id: { key: 'cert', type: 'string', baseline: '', validate: isPositiveIntString }
  }
})

const sortOptions = computed(() => [
  { value: '', label: t('infra.common.sortDefault') },
  { value: 'name', label: t('infra.relay.sortName') },
  { value: 'listen_port', label: t('infra.relay.sortPort') },
  { value: 'agent_name', label: t('infra.common.sortByNode') },
  { value: '-id', label: t('infra.relay.sortNewest') }
])
const shortcuts = computed(() => [
  { key: 'sync', value: 'pending', label: t('infra.relay.filterSyncPending'), icon: 'i-ph-clock-clockwise', tone: 'info' },
  { key: 'enabled', value: 'false', label: t('infra.relay.quickDisabled'), icon: 'i-ph-pause-circle' },
  { key: 'ownership', value: 'managed', label: t('infra.relay.quickManaged'), icon: 'i-ph-stack' }
])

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
  agentId: idSearch.value ? '' : scopeValue.value,
  enabled: enabledStatusValue.value,
  ownership: ownershipValue.value,
  sync: syncValue.value,
  tags: tagsValue.value,
  certificate_id: certificateIdValue.value
}))

function filterByTag(tag) {
  if (!bulkMode.value && !tagsValue.value.includes(tag)) {
    setUrlFilter('tags', [...tagsValue.value, tag], { immediate: true })
  }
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
  ...(canFilterByNode.value ? [nodeScopeField(t, 'relay_scope', selectedAgent.value)] : []),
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
  || filterFields.value.some((field) => isFilterActive(field, filterValues.value[field.key]))
))

// Ownership is filtered server-side, so the total and pages follow it.
const listFilters = computed(() => ({
  tags: tagsValue.value,
  sort: sort.value || undefined,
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
  denied,
  isLoading,
  isPlaceholderData,
  isError: isListErrorRef,
  error: listErrorRef,
  isFetching: isListFetchingRef,
  refetch: refetchList
} = useResourceResult(useRelayListenersList({
  agentFilter,
  page,
  pageSize,
  q: listQ,
  enabledFilter,
  filters: listFilters,
  enabled: computed(() => hasNodes.value && canRead.value)
}), canRead)
const canManage = computed(() => canWrite.value && !denied.value)
const deleteRelayListener = useDeleteRelayListener(agentId)
const updateRelayListener = useUpdateRelayListener(agentId)
const listeners = computed(() => listenersPage.value?.items ?? [])
const listTotal = computed(() => listenersPage.value?.total ?? 0)

const waiting = computed(() => Boolean(isLoading.value || isPlaceholderData?.value))
followTotal(listTotal, computed(() => waiting.value || isListErrorRef?.value || !listenersPage.value || !hasNodes.value))

const isListError = computed(() => denied.value || isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  if (denied.value) return t('infra.impact.accessLost')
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

// Resets every condition in one URL update; `search` clears the search as well.
function clearFilters(search = false) {
  if (scopeValue.value) setUrlFilter('agentId', ALL_AGENTS_FILTER)
  if (search) setUrlFilter('search', '')
  const keys = ['enabled', 'ownership', 'sync', 'tags', 'certificate_id']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

const trafficStatsEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)
const { nodeTotalFor, trafficFor: trafficForListener, trafficSummaryData } = useTrafficSummaryForResources({
  agentId: computed(() => (idSearch.value ? null : agentId.value)),
  items: listeners,
  trafficStatsEnabled: computed(() => trafficStatsEnabled.value && view.value === 'card' && Boolean(agentId.value) && !idSearch.value),
  mapName: 'relay_listeners'
})

const showAddForm = ref(false)
const editingListener = ref(null)
const formDirty = ref(false)
const formSaving = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const deletingListener = ref(null)
const deleteError = ref('')

const trendModal = ref({ visible: false, agentId: '', scopeType: '', scopeId: '', scopeLabel: '' })

function openTrendModal(listener) {
  const id = requireMutationAgent(listener, t('infra.relay.actionTraffic'))
  if (!id) return
  trendModal.value = {
    visible: true,
    agentId: id,
    policy: id === agentId.value ? trafficSummaryData?.value?.policy : undefined,
    scopeType: 'relay_listener',
    scopeId: String(listener.id),
    scopeLabel: listener.name || t('infra.relay.trafficScopeLabel', { id: listener.id })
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
  if (!canManage.value) return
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
  if (!canManage.value) return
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

function startEdit(listener) {
  if (!canManage.value) return
  if (isManagedListener(listener)) return
  const target = requireMutationAgent(listener, t('infra.relay.actionEdit'))
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingListener.value = listener
}

function startDelete(listener) {
  if (!canManage.value) return
  if (isManagedListener(listener) || pendingToggles.value.has(listenerKey(listener))) return
  deletingListener.value = listener
  deleteError.value = ''
}

function closeForm() {
  formSaving.value = false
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

const pendingToggles = ref(new Set())

const disablingListener = ref(null)
const toggleError = ref('')

function toggleListener(listener) {
  if (!canManage.value) return
  if (bulkMode.value || isManagedListener(listener) || pendingToggles.value.has(listenerKey(listener))) return
  toggleError.value = ''
  if (listener.enabled) disablingListener.value = listener
  else changeEnabled(listener, true)
}

async function changeEnabled(listener, enabled) {
  if (!canManage.value) return
  if (!listener || isManagedListener(listener)) return
  const key = listenerKey(listener)
  if (pendingToggles.value.has(key)) return
  const target = requireMutationAgent(listener, t('infra.relay.actionToggle'))
  if (!target) return
  pendingToggles.value.add(key)
  toggleError.value = ''
  try {
    await updateRelayListener.mutateAsync({ id: listener.id, enabled, agentId: target })
    if (!enabled) disablingListener.value = null
  } catch (error) {
    if (!enabled) toggleError.value = formatResourceInUseError(error, t('infra.common.saveFailed'), t)
  } finally {
    pendingToggles.value.delete(key)
  }
}

async function confirmDelete() {
  if (!canManage.value) return
  if (!deletingListener.value || isManagedListener(deletingListener.value) || deleteRelayListener.isPending?.value) return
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
const bulkBar = ref(null)
const { height: bulkHeight } = useElementSize(bulkBar, { width: 0, height: 100 }, { box: 'border-box' })
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkSwitch = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'enable', label: t('infra.relay.bulkEnable'), variant: 'secondary', disabled: !selected.value.some(item => !item.enabled) },
  { id: 'disable', label: t('infra.relay.bulkDisable'), variant: 'secondary', disabled: !selected.value.some(item => item.enabled) },
  { id: 'delete', label: t('infra.relay.bulkDelete'), variant: 'danger-soft' }
])

const mutableListeners = computed(() => listeners.value.filter(listener => !isManagedListener(listener)))
const pageListenerKeys = computed(() => mutableListeners.value.map(listenerKey))
const bulk = useBulkSelection(pageListenerKeys)
const canBulk = computed(() => canManage.value && pageListenerKeys.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

watch(canManage, allowed => {
  if (allowed) return
  closeForm()
  showCreateAgentPicker.value = false
  deletingListener.value = null
  bulkDeleteOpen.value = false
  bulkMode.value = false
  bulk.clear()
  disablingListener.value = null
  bulkSwitch.value = null
})
watch(denied, blocked => {
  if (blocked) trendModal.value = { visible: false }
})

function toggleBulkMode() {
  if (!canManage.value) return
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  if (bulkBusy.value) return
  bulkMode.value = false
  bulkSwitch.value = null
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
  bulk.clear()
}

function onSelectListener(listener) {
  if (!bulkMode.value || bulkBusy.value || waiting.value || isManagedListener(listener)) return
  bulk.toggle(listenerKey(listener))
}

watch([agentFilter, searchQuery, enabledStatusValue, ownershipValue, syncValue, tagsValue, certificateIdValue, sort, page], () => {
  bulk.clear()
  bulkSwitch.value = null
  if (!bulkBusy.value) bulkDeleteOpen.value = false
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

const selected = computed(() => mutableListeners.value.filter(listener => bulk.isSelected(listenerKey(listener))))
const switchTargets = computed(() => bulkSwitch.value === null ? [] : selected.value.filter(listener => Boolean(listener.enabled) !== bulkSwitch.value))
const skippedNotice = computed(() => {
  const count = selected.value.length - switchTargets.value.length
  return count > 0 ? t('infra.impact.skipped', { count }) : ''
})

watch(selected, items => {
  if (!items.length && !bulkBusy.value) {
    bulkSwitch.value = null
    closeBulkDelete()
  }
})

function bulkTarget(listener) {
  if (!canManage.value) throw new Error(t('infra.impact.accessLost'))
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
        queryClient.invalidateQueries({ queryKey: [RELAY_LISTENER_OPTIONS_QUERY_KEY] })
        queryClient.invalidateQueries({ queryKey: ['agents'] })
      }
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
  }
}

function onBulkAction(actionId) {
  if (!canManage.value) return
  if (actionId === 'delete') return openBulkDelete()
  if (bulkBusy.value || !selected.value.length) return
  if (actionId === 'enable' || actionId === 'disable') {
    toggleError.value = ''
    bulkSwitch.value = actionId === 'enable'
  }
}

async function runBulkToggle() {
  if (!canManage.value) return
  const enabled = bulkSwitch.value
  const targets = switchTargets.value
  if (!targets.length || bulkBusy.value) return
  toggleError.value = ''
  const result = await executeBulk(targets, (listener) => api.updateRelayListener(bulkTarget(listener), listener.id, { enabled }))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, enabled ? t('infra.relay.bulkEnable') : t('infra.relay.bulkDisable'))
  if (result.failed.length) {
    toggleError.value = failureDetail(summary, result)
    messageStore.error(summary, enabled ? t('infra.relay.bulkEnablePartialTitle') : t('infra.relay.bulkDisablePartialTitle'))
  } else {
    bulkSwitch.value = null
    messageStore.success(summary)
  }
}

function failureDetail(summary, result) {
  return [
    summary,
    result.succeeded.length && t('infra.impact.done', { names: result.succeeded.join(', ') }),
    t('infra.impact.failed', { names: result.failed.join(', ') })
  ].filter(Boolean).join('\n')
}

function openBulkDelete() {
  if (!selected.value.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  bulkDeleteOpen.value = true
}

function closeBulkDelete() {
  if (bulkBusy.value) return
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
}

async function confirmBulkDelete() {
  if (!canManage.value) return
  const targets = selected.value
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (listener) => api.deleteRelayListener(bulkTarget(listener), listener.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('infra.relay.bulkDelete'))
  if (result.failed.length) {
    bulkDeleteError.value = failureDetail(summary, result)
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}
</script>

<style scoped src="../components/certs/infraList.css"></style>

<template>
  <div class="certs-page" :class="{ 'certs-page--bulk-active': bulkBarVisible }">
    <ServiceReturnLink />
    <CertificateCenterChrome
      domain="public"
      :title="t('infra.certs.title')"
    >
      <template #actions>
        <ResourceListActions
          prefix="certs"
          :bulk-mode="bulkMode"
          :can-create="canCreate"
          :create-label="t('infra.certs.createBtn')"
          @create="startCreate()"
        />
      </template>
    </CertificateCenterChrome>

    <OperationStatusList />

    <InfraListToolbar
      v-if="hasNodes"
      :search="searchQuery"
      :search-placeholder="t('infra.certs.searchPlaceholder')"
      :fields="filterFields"
      :values="filterValues"
      :can-bulk="canBulk"
      :bulk-mode="bulkMode"
      :busy="bulkBusy"
      :show-view-toggle="showViewToggle"
      :view="view"
      :more-items="moreMenuItems"
      @update:search="searchQuery = $event"
      @update:filter="onFilterUpdate"
      @update:view="view = $event"
      @toggle-bulk="toggleBulkMode"
      @clear-filters="clearFilters()"
      @filters-open="filterOptionsWanted = true"
      @select-more="startCreate"
    />

    <EmptyState
      v-if="!hasNodes"
      illustration="nodes"
      :title="t('infra.common.noNodesTitle')"
      :description="t('infra.certs.noNodesDesc')"
    >
      <template #action>
        <BaseButton variant="primary" to="/agents">{{ t('infra.common.addNodeCta') }}</BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-else-if="isLoading" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <ErrorState
      v-else-if="showListError"
      :title="t('infra.certs.loadErrorTitle')"
      :message="listErrorMessage"
      :retrying="isListFetching"
      @retry="retryList"
    />

    <EmptyState
      v-else-if="showNoMatch"
      illustration="search"
      :title="t('infra.certs.noMatchTitle')"
      :description="activeFilterDescription"
    >
      <template #action>
        <BaseButton variant="secondary" data-testid="certs-clear-filters" @click="clearFilters(true)">
          {{ t('infra.common.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if="!certificates.length"
      illustration="certs"
      :title="t('infra.certs.emptyTitle')"
      :description="!canCreate ? t('infra.common.allNodesSelectFirst') : t('infra.certs.emptyHint')"
      data-testid="certs-empty"
    >
      <template v-if="canCreate" #action>
        <div class="certs-page__empty-actions">
          <BaseButton variant="primary" data-testid="certs-empty-wildcard" @click="startCreate('https')">
            <span class="i-ph-cloud-check" aria-hidden="true"></span>
            {{ t('infra.certs.quickWildcardCta') }}
          </BaseButton>
          <BaseButton variant="secondary" data-testid="certs-empty-upload" @click="startCreate('uploaded')">
            <span class="i-ph-upload-simple" aria-hidden="true"></span>
            {{ t('infra.certs.quickUploadCta') }}
          </BaseButton>
          <BaseButton variant="ghost" to="/services" data-testid="certs-empty-services">
            {{ t('infra.certs.goToServicesCta') }}
          </BaseButton>
        </div>
      </template>
    </EmptyState>

    <div v-if="certificates.length && view === 'card'" class="cert-grid">
      <CertCard
        v-for="cert in certificates"
        :key="certKey(cert)"
        :cert="cert"
        :agent="listAgent"
        :selectable="bulkMode"
        :selected="bulk.isSelected(certKey(cert))"
        @select="onSelectCert"
        @select-tag="filterByTag"
        @edit="startEdit"
        @delete="startDelete"
        @issue="issueCert"
      />
    </div>

    <CertTable
      v-else-if="certificates.length && view === 'list'"
      :certificates="certificates"
      :agent="listAgent"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectCert"
      @select-all="bulk.toggleAll()"
      @select-tag="filterByTag"
      @edit="startEdit"
      @delete="startDelete"
      @issue="issueCert"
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
      :model-value="showAddForm || !!editingCert"
      :title="formTitle"
      :subtitle="formModalSubtitle"
      size="lg"
      :close-on-click-modal="false"
      :before-close="formGuard.guardBeforeClose"
      :prevent-close="formSaving"
      @update:model-value="handleFormModalUpdate"
    >
      <CertificateForm
        :initial-data="editingCert"
        :initial-preset="createPreset"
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
      data-test="certs-unsaved-confirm"
      @confirm="formGuard.confirmLeave()"
      @cancel="formGuard.cancelLeave()"
    />

    <DeleteConfirmDialog
      :show="!!deletingCert"
      :title="t('infra.certs.deleteTitle')"
      :message="t('infra.certs.deleteMessage')"
      :name="deletingCert?.domain"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteCertificate.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="deletingCert = null"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('infra.certs.bulkDeleteTitle')"
      :message="t('infra.certs.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />

    <NodePickDialog
      :visible="showCreateAgentPicker"
      kind="certs_owner"
      @select="confirmCreateAgent"
      @cancel="showCreateAgentPicker = false"
    />
  </div>
</template>

<script setup>
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { useI18n } from '../i18n/index.js'
import { useCertificatesList, useDeleteCertificate, useIssueCertificate } from '../hooks/useCertificates'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import { useDebouncedRef } from '../hooks/useDebouncedRef'
import { tagFilterOptions, useListTagFacets } from '../hooks/useListTagFacets'
import CertificateForm from '../components/CertificateForm.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import NodePickDialog from '../components/common/NodePickDialog.vue'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import CertCard from '../components/certs/CertCard.vue'
import CertificateCenterChrome from '../components/certs/CertificateCenterChrome.vue'
import ResourceListActions from '../components/common/ResourceListActions.vue'
import InfraListToolbar from '../components/certs/InfraListToolbar.vue'
import { useInfraNodeScope } from '../components/certs/useInfraNodeScope.js'
import ListPagination from '../components/common/ListPagination.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import CertTable from '../components/certs/CertTable.vue'
import { isFilterActive, useListFirstView } from '../components/certs/infraFilters.js'
import { NODE_SCOPE_KEY, nodeScopeField, nodeScopeQuery } from '../components/certs/nodeScopeField.js'
import { useListFilterUrl } from '../composables/useListFilterUrl'
import { ALL_AGENTS_FILTER } from '../utils/agentFilter.js'
import { resolveMutationAgentId } from '../utils/resolveResourceAgent.js'
import { isSystemRelayCA } from '../utils/certificateTemplates'
import {
  fetchCertificatesPage,
  deleteCertificate as apiDeleteCertificate,
  issueCertificate as apiIssueCertificate
} from '../api'
import { parseIdQuery } from '../hooks/useIdSearch'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { messageStore } from '../stores/messages'
import { formatResourceInUseError } from '../components/relay/serviceReferences.js'

// "Expiring soon" = expired or at most 30 days left, filtered server-side so
// the total and the pages agree with the filter.
const EXPIRING_WITHIN_DAYS = 30

const route = useRoute()
const router = useRouter()
const { locale, t } = useI18n()
const { view } = useListFirstView('certs')
const { selectedAgentId } = useAgent()

const bulkMode = ref(false)
const formAgentId = ref('')
const createPreset = ref('')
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

const canCreate = computed(() => hasNodes.value)
const formAgent = computed(() => agentById(formAgentId.value))
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? t('infra.common.targetNodeSubtitle', { name }) : ''
})

const page = ref(1)
const pageSize = 20

const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router,
  schema: {
    search: { key: 'search', type: 'string', baseline: '' },
    agentId: { key: 'agentId', type: 'string', baseline: '' },
    enabled: { key: 'enabled', type: 'enum', values: ['true', 'false'], baseline: '' },
    status: { key: 'status', type: 'enum', values: ['active', 'pending', 'issuing', 'error'], baseline: '' },
    tags: { key: 'tags', type: 'list', baseline: [] },
    referenced: { key: 'referenced', type: 'enum', values: ['true', 'false'], baseline: '' },
    expiring: { key: 'expiring', type: 'enum', values: ['true'], baseline: '' }
  }
})

const searchQuery = computed({
  get: () => urlFilters.search ?? '',
  set: (value) => setUrlFilter('search', value)
})
// Search (including "#id=N") runs on the server, debounced.
const listQ = useDebouncedRef(() => String(searchQuery.value || '').trim())
const idSearch = computed(() => Boolean(parseIdQuery(listQ.value)))
// An exact id is looked up on every node.
const agentFilter = computed(() => (idSearch.value ? ALL_AGENTS_FILTER : scopeFilter.value))
// Rows show their node unless the list is scoped to one node.
const listAgent = computed(() => (idSearch.value ? null : selectedAgent.value))

const enabledStatusValue = computed(() => urlFilters.enabled ?? '')
const certStatusValue = computed(() => urlFilters.status ?? '')
const enabledFilter = computed(() => {
  if (enabledStatusValue.value === 'true') return true
  if (enabledStatusValue.value === 'false') return false
  return undefined
})
const listStatus = computed(() => String(certStatusValue.value || '').trim())
const tagsValue = computed(() => (Array.isArray(urlFilters.tags) ? urlFilters.tags : []))
const referencedValue = computed(() => urlFilters.referenced ?? '')
const referencedFilter = computed(() => {
  if (referencedValue.value === 'true') return true
  if (referencedValue.value === 'false') return false
  return undefined
})
const expiringValue = computed(() => urlFilters.expiring ?? '')
const expiringOnly = computed(() => expiringValue.value === 'true')

const filterValues = computed(() => ({
  agentId: idSearch.value ? '' : scopeValue.value,
  enabled: enabledStatusValue.value,
  status: certStatusValue.value,
  tags: tagsValue.value,
  referenced: referencedValue.value,
  expiring: expiringValue.value
}))

function filterByTag(tag) {
  if (!bulkMode.value && !tagsValue.value.includes(tag)) {
    setUrlFilter('tags', [...tagsValue.value, tag], { immediate: true })
  }
}

function onFilterUpdate({ key, value }) {
  setUrlFilter(key, key === NODE_SCOPE_KEY ? nodeScopeQuery(value) : value, { immediate: true })
}

// Tag choices load once the Filters panel opens: the tag facet of the whole
// list (every filter except tags), plus the tags already selected.
const filterOptionsWanted = ref(false)
const tagOptions = computed(() => tagFilterOptions(tagFacets.tags.value, tagsValue.value))

const filterFields = computed(() => [
  ...(canFilterByNode.value ? [nodeScopeField(t, 'certs_scope', selectedAgent.value)] : []),
  {
    key: 'enabled',
    label: t('infra.certs.filterEnabled'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'true', label: t('infra.common.enabled') },
      { value: 'false', label: t('infra.common.disabled') }
    ]
  },
  {
    key: 'status',
    label: t('infra.certs.filterStatus'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.certs.filterStatusAll') },
      { value: 'active', label: t('infra.certs.statusActive') },
      { value: 'pending', label: t('infra.certs.statusPending') },
      { value: 'issuing', label: t('infra.certs.statusIssuing') },
      { value: 'error', label: t('infra.certs.statusError') }
    ]
  },
  { key: 'tags', label: t('infra.certs.filterTags'), type: 'multi', options: tagOptions.value },
  {
    key: 'referenced',
    label: t('infra.certs.filterReferenced'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'true', label: t('infra.certs.filterReferencedYes') },
      { value: 'false', label: t('infra.certs.filterReferencedNo') }
    ]
  },
  {
    key: 'expiring',
    label: t('infra.certs.filterExpiring'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'true', label: t('infra.certs.filterExpiringSoon') }
    ]
  }
])

const hasActiveFilters = computed(() => (
  Boolean(String(searchQuery.value || '').trim())
  || filterFields.value.some((field) => isFilterActive(field, filterValues.value[field.key]))
))

watch(
  [agentFilter, listQ, enabledStatusValue, certStatusValue, tagsValue, referencedValue, expiringValue],
  () => { page.value = 1 }
)

const listFilters = computed(() => ({
  tags: tagsValue.value,
  referenced: referencedFilter.value,
  expiringWithinDays: expiringOnly.value ? EXPIRING_WITHIN_DAYS : undefined
}))

// Tag facet of the list under every active filter except tags.
const tagFacets = useListTagFacets({
  resourceKey: 'certificates',
  fetcher: (params) => fetchCertificatesPage(params),
  agentFilter,
  q: listQ,
  enabledFilter,
  status: listStatus,
  filters: listFilters,
  enabled: computed(() => filterOptionsWanted.value && hasNodes.value)
})

const {
  data: certsPage,
  isLoading,
  isError: isListErrorRef,
  error: listErrorRef,
  isFetching: isListFetchingRef,
  refetch: refetchList
} = useCertificatesList({
  agentFilter,
  page,
  pageSize,
  q: listQ,
  enabledFilter,
  status: listStatus,
  filters: listFilters,
  enabled: hasNodes
})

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

function startCreate(preset = '') {
  createPreset.value = typeof preset === 'string' ? preset : ''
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

// Quick creation presets live inside the single toolbar More menu.
const moreMenuItems = computed(() => (canCreate.value && !bulkMode.value
  ? [
      { id: 'https', label: t('infra.certs.quickWildcardCta'), icon: 'i-ph-cloud-check' },
      { id: 'uploaded', label: t('infra.certs.quickUploadCta'), icon: 'i-ph-upload-simple' }
    ]
  : []))

defineExpose({ startCreate: () => startCreate('https') })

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

const deleteCertificate = useDeleteCertificate(agentId)
const issueCertificate = useIssueCertificate(agentId)
const certificates = computed(() => certsPage.value?.items ?? [])
const listTotal = computed(() => certsPage.value?.total ?? 0)
const showAddForm = ref(false)
const editingCert = ref(null)
const formSaving = ref(false)
const formTitle = computed(() => {
  if (isSystemRelayCA(editingCert.value)) return t('infra.certs.systemRelayCaBadge')
  return editingCert.value ? t('infra.certs.modalEditTitle') : t('infra.certs.modalCreateTitle')
})
const formDirty = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const deletingCert = ref(null)
const deleteError = ref('')

const isListError = computed(() => isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  const error = listErrorRef?.value
  return String(error?.response?.data?.message || error?.message || '').trim() || t('infra.common.networkRetryHint')
})
const showListError = computed(() => (
  isListError.value
  && !certificates.value.length
  && !isLoading.value
))
const showNoMatch = computed(() => (
  hasActiveFilters.value
  && !isLoading.value
  && Boolean(certsPage.value)
  && !certificates.value.length
))
const showViewToggle = computed(() => (
  listTotal.value > 0 || Boolean(searchQuery.value)
))

function retryList() {
  refetchList?.()
}

watch(isListError, (failed) => {
  if (failed && certificates.value.length) messageStore.error(listErrorRef?.value, t('infra.certs.refreshErrorTitle'))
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
  const keys = ['enabled', 'status', 'tags', 'referenced', 'expiring']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

function issueCert(cert) {
  const target = requireMutationAgent(cert, t('infra.certs.actionIssue'))
  if (!target) return
  issueCertificate.mutate({ id: cert.id, agentId: target })
}

function startEdit(cert) {
  const target = requireMutationAgent(cert, t('infra.certs.actionEdit'))
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingCert.value = cert
}

function startDelete(cert) {
  if (isSystemRelayCA(cert)) {
    messageStore.error(t('infra.certs.systemRelayCaDeleteBlocked'))
    return
  }
  deletingCert.value = cert
  deleteError.value = ''
}

function closeForm() {
  formSaving.value = false
  showAddForm.value = false
  editingCert.value = null
  createPreset.value = ''
  formDirty.value = false
  formGuard.reset()
}

function handleFormModalUpdate(nextOpen) {
  if (!nextOpen) closeForm()
}

function requestCloseForm() {
  formGuard.requestLeave(() => closeForm())
}

async function confirmDelete() {
  if (!deletingCert.value) return
  const target = requireMutationAgent(deletingCert.value, t('infra.certs.actionDelete'))
  if (!target) return
  try {
    await deleteCertificate.mutateAsync({ id: deletingCert.value.id, agentId: target })
    deleteError.value = ''
    deletingCert.value = null
  } catch (error) {
    deleteError.value = formatResourceInUseError(error, t('infra.common.deleteFailed'), t)
  }
}

const queryClient = useQueryClient()
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'issue', label: t('infra.certs.bulkActionIssue'), variant: 'secondary' },
  { id: 'delete', label: t('infra.common.delete'), variant: 'danger-soft' }
])

function certKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

const pageCertKeys = computed(() => certificates.value.map(certKey))
const bulk = useBulkSelection(pageCertKeys)
const canBulk = computed(() => certificates.value.length > 0)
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

function onSelectCert(cert) {
  if (!bulkMode.value) return
  bulk.toggle(certKey(cert))
}

watch([agentFilter, searchQuery, enabledStatusValue, certStatusValue, tagsValue, referencedValue, expiringValue, page], () => {
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageCertKeys, (keys) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(keys)
  const kept = bulk.selectedList.value.filter((key) => visible.has(key))
  if (kept.length !== bulk.selectedCount.value) bulk.setSelection(kept)
})

watch(canBulk, (available) => {
  if (!available && bulkMode.value && !bulkBusy.value) exitBulkMode()
})

function selectedCerts() {
  const byKey = new Map(certificates.value.map((cert) => [certKey(cert), cert]))
  return bulk.selectedList.value.map((key) => byKey.get(key)).filter(Boolean)
}

function bulkTarget(cert) {
  const resolved = resolveMutationAgentId(cert, agentFilter.value, { fallbackAgentId: agentId.value })
  if (!resolved.agentId) throw new Error(resolved.error || t('infra.common.missingNodeOwnerShort'))
  return resolved.agentId
}

async function executeBulk(certs, task) {
  const byKey = new Map(certs.map((cert) => [certKey(cert), cert]))
  bulkBusy.value = true
  bulkProgress.value = { done: 0, total: byKey.size }
  try {
    return await runBulk([...byKey.keys()], (key) => task(byKey.get(key)), {
      onProgress: (progress) => { bulkProgress.value = progress },
      onSettled: () => {
        invalidateResourceList(queryClient, 'certificates')
      }
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
  }
}

function onBulkAction(actionId) {
  if (actionId === 'issue') runBulkIssue()
  else if (actionId === 'delete') openBulkDelete()
}

async function runBulkIssue() {
  const targets = selectedCerts()
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (cert) => apiIssueCertificate(bulkTarget(cert), cert.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('infra.certs.bulkIssueActionVerb'))
  if (result.failed.length) messageStore.error(summary, t('infra.certs.bulkIssuePartialTitle'))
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
  const targets = selectedCerts()
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (cert) => {
    if (isSystemRelayCA(cert)) {
      throw new Error(t('infra.certs.systemRelayCaDeleteBlocked'))
    }
    return apiDeleteCertificate(bulkTarget(cert), cert.id)
  })
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('infra.certs.bulkDeleteVerb'))
  if (result.failed.length) {
    bulkDeleteError.value = summary
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}
</script>

<style scoped>
.certs-page {
  max-width: 1280px;
  margin: 0 auto;
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.certs-page--bulk-active {
  padding-bottom: 4.5rem;
}

.certs-page__empty-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
}

.cert-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: var(--space-4);
}

@media (min-width: 1280px) {
  .cert-grid { grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); }
}

@media (max-width: 640px) {
  .cert-grid { grid-template-columns: 1fr; }
}

.cert-grid,
.certs-page :deep(.cert-list) {
  animation: viewToggleIn var(--duration-normal) var(--ease-default) both;
}
@keyframes viewToggleIn {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (prefers-reduced-motion: reduce) {
  .cert-grid,
  .certs-page :deep(.cert-list) {
    animation: none;
  }
}
@media (min-width: 1920px) {
  .certs-page { max-width: 1440px; }
}
@media (min-width: 2560px) {
  .certs-page { max-width: 1600px; }
}
</style>

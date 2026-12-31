<template>
  <div
    class="certs-page infra-list-page"
    :class="{ 'infra-list-page--bulk-active': bulkBarVisible }"
    :style="bulkBarVisible ? { '--bulk-height': bulkHeight + 'px' } : undefined"
  >
    <ServiceReturnLink v-if="!denied" :agent-id="returnAgentId" />
    <CertificateCenterChrome
      domain="public"
      :title="t('infra.certCenter.eyebrow')"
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

    <OperationStatusList v-if="!denied" />

    <InfraListToolbar
      v-if="hasNodes && !denied"
      :inert="bulkBusy"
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

    <div v-if="hasNodes && !denied" ref="resultsStart" class="infra-list-page__tools" tabindex="-1">
      <InfraListShortcuts
        v-model:sort="sort"
        prefix="certs"
        :sort-options="sortOptions"
        :options="shortcuts"
        :values="filterValues"
        :total="waiting ? null : listTotal"
        :busy="bulkBusy"
        :exact-lookup="idSearch && !typing"
        :stale="isListError && !!certificates.length"
        :retrying="isListFetching"
        @filter="onFilterUpdate"
        @retry="retryList"
      />
    </div>

    <EmptyState
      v-if="!hasNodes"
      illustration="nodes"
      :title="t('infra.common.noNodesTitle')"
      :description="canAdmin ? t('infra.certs.noNodesDesc') : ''"
    >
      <template #action>
        <BaseButton v-if="canAdmin" variant="primary" to="/agents">{{ t('infra.common.addNodeCta') }}</BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-else-if="waiting" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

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
      :description="canCreate ? t('infra.certs.emptyHint') : ''"
      data-testid="certs-empty"
    >
      <template v-if="canCreate" #action>
        <div class="infra-list-page__empty-actions">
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

    <div v-if="hasNodes && !waiting && certificates.length && view === 'card'" class="cert-grid infra-list-grid" :inert="bulkBusy">
      <CertCard
        v-for="cert in certificates"
        :key="certKey(cert)"
        :cert="cert"
        :now="now"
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
      v-else-if="hasNodes && !waiting && certificates.length && view === 'list'"
      :inert="bulkBusy"
      :certificates="certificates"
      :now="now"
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
      v-if="hasNodes && !waiting && listTotal > pageSize"
      :page="page"
      :page-size="pageSize"
      :total="listTotal"
      :busy="bulkBusy || typing"
      test-prefix="certs"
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
    >
      <template #hint>
        <span v-if="selectionHint && !bulkBusy" class="infra-list-page__selection-hint">{{ selectionHint }}</span>
      </template>
    </BulkActionBar>

    <BaseModal
      v-if="canManage"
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

    <ResourceImpactDialog
      v-if="canManage"
      kind="cert"
      irreversible
      :items="deletingCert ? [deletingCert] : []"
      :show="!!deletingCert"
      :title="t('infra.certs.deleteTitle')"
      :message="t('infra.certs.deleteNotice')"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteCertificate.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="deletingCert = null"
    />

    <ResourceImpactDialog
      v-if="canManage"
      kind="cert"
      irreversible
      :show="bulkDeleteOpen"
      :items="deleteTargets"
      :title="t('infra.certs.bulkDeleteTitle')"
      :message="t('infra.certs.bulkDeleteMessage', { count: deleteTargets.length })"
      :notice="protectedCount ? t('infra.certs.bulkDeleteExcluded', { count: protectedCount }) : ''"
      :confirm-text="t(bulkDeleteError ? 'infra.impact.retryFailed' : 'infra.common.confirmDelete')"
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
import { useResourceAccess, useResourceResult } from '../context/resourceAccess.js'
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import { computed, ref, watch } from 'vue'
import { useElementSize, useIntervalFn } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { useI18n } from '../i18n/index.js'
import { useCertificatesList, useDeleteCertificate, useIssueCertificate } from '../hooks/useCertificates'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import { tagFilterOptions, useListTagFacets } from '../hooks/useListTagFacets'
import CertificateForm from '../components/CertificateForm.vue'
import ResourceImpactDialog from '../components/certs/ResourceImpactDialog.vue'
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
import { nodeScopeField } from '../components/certs/nodeScopeField.js'
import InfraListShortcuts from '../components/certs/InfraListShortcuts.vue'
import { useInfraListFilters } from '../components/certs/useInfraListFilters.js'
import { ALL_AGENTS_FILTER } from '../utils/agentFilter.js'
import { resolveMutationAgentId } from '../utils/resolveResourceAgent.js'
import { isSystemRelayCA } from '../utils/certificateTemplates'
import {
  fetchCertificatesPage,
  deleteCertificate as apiDeleteCertificate,
  issueCertificate as apiIssueCertificate
} from '../api'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { messageStore } from '../stores/messages'
import { canIssueCertificate, canSyncCertificate } from '../components/certs/certificatePresentation.js'
import { formatResourceInUseError } from '../components/relay/serviceReferences.js'

// "Expiring soon" = expired or at most 30 days left, filtered server-side so
// the total and the pages agree with the filter.
const EXPIRING_WITHIN_DAYS = 30

const route = useRoute()
const router = useRouter()
const { locale, t } = useI18n()
const { view } = useListFirstView('certs')
const { selectedAgentId } = useAgent()

const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 60000)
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

const { canRead, canWrite, canAdmin } = useResourceAccess()
const canCreate = computed(() => canManage.value && hasNodes.value)
const formAgent = computed(() => agentById(formAgentId.value))
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? t('infra.common.targetNodeSubtitle', { name }) : ''
})

const {
  urlFilters, setUrlFilter, onFilterUpdate, sort, page, pageSize, changePage,
  resultsStart, followTotal, searchQuery, listQ, idSearch, typing
} = useInfraListFilters({
  route, router,
  sortFields: ['not_after', '-last_issue_at', 'domain', 'agent_name'],
  fields: {
    enabled: { key: 'enabled', type: 'enum', values: ['true', 'false'], baseline: '' },
    status: { key: 'status', type: 'enum', values: ['active', 'pending', 'issuing', 'error'], baseline: '' },
    tags: { key: 'tags', type: 'list', baseline: [] },
    referenced: { key: 'referenced', type: 'enum', values: ['true', 'false'], baseline: '' },
    expiring: { key: 'expiring', type: 'enum', values: ['true'], baseline: '' }
  }
})

const sortOptions = computed(() => [
  { value: '', label: t('infra.common.sortDefault') },
  { value: 'not_after', label: t('infra.certs.sortExpiry') },
  { value: '-last_issue_at', label: t('infra.certs.sortIssued') },
  { value: 'domain', label: t('infra.certs.sortDomain') },
  { value: 'agent_name', label: t('infra.common.sortByNode') }
])
const shortcuts = computed(() => [
  {
    key: 'expiring', value: 'true', label: t('infra.certs.quickExpiring'), icon: 'i-ph-clock-countdown',
    hint: t('infra.certs.quickExpiryHint'), tone: 'warning'
  },
  { key: 'status', value: 'error', label: t('infra.certs.quickFailure'), icon: 'i-ph-warning-circle', tone: 'danger' },
  { key: 'referenced', value: 'false', label: t('infra.certs.quickUnused'), icon: 'i-ph-link-break' }
])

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

const listFilters = computed(() => ({
  sort: sort.value || undefined,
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
  denied,
  isLoading,
  isError: isListErrorRef,
  isPlaceholderData,
  error: listErrorRef,
  isFetching: isListFetchingRef,
  refetch: refetchList
} = useResourceResult(useCertificatesList({
  agentFilter,
  page,
  pageSize,
  q: listQ,
  enabledFilter,
  status: listStatus,
  filters: listFilters,
  enabled: computed(() => hasNodes.value && canRead.value)
}), canRead)
const canManage = computed(() => canWrite.value && !denied.value)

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
  if (!canManage.value) return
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

const deleteCertificate = useDeleteCertificate(agentId)
const issueCertificate = useIssueCertificate(agentId)
const certificates = computed(() => certsPage.value?.items ?? [])
const listTotal = computed(() => certsPage.value?.total ?? 0)
const waiting = computed(() => Boolean(isLoading.value || isPlaceholderData?.value))
const returnAgentId = computed(() => {
  const { service_id: serviceId, agent_id: agentId } = route.query || {}
  if (!agentId || !serviceId || !idSearch.value || waiting.value || isListErrorRef?.value || certificates.value.length !== 1) return ''
  const cert = certificates.value[0]
  if (String(cert.agent_id) !== agentId || !cert.used_by_services?.some(service => String(service.id) === serviceId)) return ''
  return agentId
})
followTotal(listTotal, computed(() => waiting.value || isListErrorRef?.value || !certsPage.value || !hasNodes.value))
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

const isListError = computed(() => denied.value || isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  if (denied.value) return t('infra.impact.accessLost')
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
  if (!canManage.value) return
  const sync = canSyncCertificate(cert)
  if (!sync && !canIssueCertificate(cert)) return
  const target = requireMutationAgent(cert, t(sync ? 'infra.certs.resync' : 'infra.certs.actionIssue'))
  if (!target) return
  issueCertificate.mutate({ id: cert.id, agentId: target, sync })
}

function startEdit(cert) {
  if (!canManage.value) return
  const target = requireMutationAgent(cert, t('infra.certs.actionEdit'))
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingCert.value = cert
}

function startDelete(cert) {
  if (!canManage.value) return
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
  if (!canManage.value) return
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
const bulkBar = ref(null)
const { height: bulkHeight } = useElementSize(bulkBar, { width: 0, height: 100 }, { box: 'border-box' })
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
function certKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

const pageCertKeys = computed(() => certificates.value.map(certKey))
const bulk = useBulkSelection(pageCertKeys)
const canBulk = computed(() => canManage.value && !waiting.value && certificates.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

watch(canManage, allowed => {
  if (allowed) return
  closeForm()
  showCreateAgentPicker.value = false
  deletingCert.value = null
  bulkDeleteOpen.value = false
  bulkMode.value = false
  bulk.clear()
})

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

function onSelectCert(cert) {
  if (!bulkMode.value || bulkBusy.value || waiting.value) return
  bulk.toggle(certKey(cert))
}

watch([agentFilter, searchQuery, enabledStatusValue, certStatusValue, tagsValue, referencedValue, expiringValue, sort, page], () => {
  bulk.clear()
  if (!bulkBusy.value) bulkDeleteOpen.value = false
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

const selected = computed(() => certificates.value.filter(cert => bulk.isSelected(certKey(cert))))
const issueTargets = computed(() => selected.value.filter(canIssueCertificate))
const syncTargets = computed(() => selected.value.filter(canSyncCertificate))
const deleteTargets = computed(() => selected.value.filter(cert => !isSystemRelayCA(cert)))
const protectedCount = computed(() => selected.value.length - deleteTargets.value.length)
const selectionHint = computed(() => {
  const parts = []
  if (protectedCount.value) parts.push(t('infra.certs.protectedShort', { count: protectedCount.value }))
  if (syncTargets.value.length) parts.push(t('infra.certs.syncHint'))
  if (issueTargets.value.length + syncTargets.value.length < deleteTargets.value.length) parts.push(t('infra.certs.skipHint'))
  return parts.join(' · ')
})

const bulkActions = computed(() => {
  const actions = []
  function add(id, key, targets, variant = 'secondary') {
    const label = t(key)
    const count = targets.length
    actions.push({
      id, variant, disabled: !count,
      label: selected.value.length > count ? t('infra.certs.bulkWithCount', { label, count }) : label
    })
  }
  if (issueTargets.value.length || !syncTargets.value.length) add('issue', 'infra.certs.bulkActionIssue', issueTargets.value)
  if (syncTargets.value.length) add('sync', 'infra.certs.bulkResync', syncTargets.value)
  add('delete', 'infra.common.delete', deleteTargets.value, 'danger-soft')
  return actions
})

watch(deleteTargets, (targets) => {
  if (!bulkBusy.value && !targets.length) closeBulkDelete()
})

function bulkTarget(cert) {
  if (!canManage.value) throw new Error(t('infra.impact.accessLost'))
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
  if (!canManage.value) return
  if (actionId === 'issue' || actionId === 'sync') runBulkIssue(actionId === 'sync')
  else if (actionId === 'delete') openBulkDelete()
}

function keepUnprocessed(result) {
  const succeeded = new Set(result.succeeded)
  bulk.setSelection(bulk.selectedList.value.filter(key => !succeeded.has(key)))
}

async function runBulkIssue(sync) {
  if (!canManage.value) return
  const targets = sync ? syncTargets.value : issueTargets.value
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (cert) => apiIssueCertificate(bulkTarget(cert), cert.id))
  keepUnprocessed(result)
  const summary = summarizeBulk(result, t(sync ? 'infra.certs.syncVerb' : 'infra.certs.bulkIssueActionVerb'))
  if (result.failed.length) messageStore.error(failureDetail(summary, result), t(sync ? 'infra.certs.bulkSyncPartialTitle' : 'infra.certs.bulkIssuePartialTitle'))
  else messageStore.success(summary)
}

function failureDetail(summary, result) {
  return [
    summary,
    result.succeeded.length && t('infra.impact.done', { names: result.succeeded.join(', ') }),
    t('infra.impact.failed', { names: result.failed.join(', ') })
  ].filter(Boolean).join('\n')
}

function openBulkDelete() {
  if (!deleteTargets.value.length || bulkBusy.value) return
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
  const targets = deleteTargets.value
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (cert) => {
    if (isSystemRelayCA(cert)) {
      throw new Error(t('infra.certs.systemRelayCaDeleteBlocked'))
    }
    return apiDeleteCertificate(bulkTarget(cert), cert.id)
  })
  keepUnprocessed(result)
  const summary = summarizeBulk(result, t('infra.certs.bulkDeleteVerb'))
  if (result.failed.length) {
    bulkDeleteError.value = failureDetail(summary, result)
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}
</script>

<style scoped src="../components/certs/infraList.css"></style>

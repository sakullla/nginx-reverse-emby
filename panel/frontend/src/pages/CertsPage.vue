<template>
  <div class='certs-page' :class="{ 'certs-page--bulk-active': bulkBarVisible }">
    <CertificateCenterChrome
      domain="public"
      title="公网证书"
      :subtitle="publicSubtitle"
    >
      <template #actions>
        <a
          title="查看文档"
          class='btn btn-secondary docs-link cert-center__docs-link'
          :href='DOC_LINKS.certificates'
          target='_blank'
          rel='noopener'
        >
          <svg width='16' height='16' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='2' aria-hidden='true'>
            <path d='M4 19.5A2.5 2.5 0 0 1 6.5 17H20' />
            <path d='M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z' />
          </svg>
          <span class='btn-text'>查看文档</span>
        </a>
        <button
          v-if='canBulk'
          type='button'
          class='btn btn-secondary certs-page__bulk-toggle'
          :class="{ 'is-active': bulkMode }"
          :aria-pressed="bulkMode ? 'true' : 'false'"
          title='批量操作'
          data-testid='certs-bulk-toggle'
          @click='toggleBulkMode'
        >
          <svg width='16' height='16' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='2' aria-hidden='true'>
            <rect x='3' y='3' width='7' height='7' rx='1.5'/><path d='m5 6.5 1.2 1.2L8.5 5'/>
            <line x1='13' y1='6.5' x2='21' y2='6.5'/>
            <rect x='3' y='14' width='7' height='7' rx='1.5'/>
            <line x1='13' y1='17.5' x2='21' y2='17.5'/>
          </svg>
          <span class='btn-text'>{{ bulkMode ? '退出批量' : '批量' }}</span>
        </button>
        <button v-if='canCreate' class='btn btn-primary' title='新建证书' aria-label='新建证书' @click="startCreate">
          <svg width='16' height='16' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='2.5' aria-hidden='true'>
            <line x1='12' y1='5' x2='12' y2='19' />
            <line x1='5' y1='12' x2='19' y2='12' />
          </svg>
          <span class='btn-text'>新建证书</span>
        </button>
      </template>
    </CertificateCenterChrome>

    <OperationStatusList />

    <ResourceListFilterBar
      :agent-id="agentFilter || ALL_AGENTS_FILTER"
      :agent-baseline="ALL_AGENTS_FILTER"
      :agents="allAgents"
      :q="searchQuery"
      search-placeholder="搜索域名 / 标签 / #id=..."
      :filter-fields="filterFields"
      :filter-values="filterValues"
      @update:agent-id="handleAgentSelect"
      @update:q="searchQuery = $event"
      @update:filter="onFilterUpdate"
    >
      <template v-if="showViewToggle" #trailing>
        <ViewToggle v-model:view="view" />
      </template>
    </ResourceListFilterBar>

    <EmptyState
      v-if='!allAgents.length'
      title='暂无可用节点'
      description='请先加入节点后再管理证书'
    >
      <template #icon>
        <svg width='48' height='48' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='1.5'>
          <rect x='3' y='11' width='18' height='11' rx='2' ry='2' />
          <path d='M7 11V7a5 5 0 0 1 10 0v4' />
        </svg>
      </template>
      <template #action>
        <RouterLink to='/agents' class='btn btn-primary'>加入节点</RouterLink>
      </template>
    </EmptyState>

    <SkeletonList v-else-if='isLoading' :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <ErrorState
      v-else-if="showListError"
      title="证书列表加载失败"
      :message="listErrorMessage"
      :retrying="isListFetching"
      @retry="retryList"
    />

    <EmptyState
      v-else-if="showNoMatch"
      title="没有匹配的证书"
      :description="activeFilterDescription"
    >
      <template #icon>
        <svg width='48' height='48' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='1.5'>
          <circle cx='11' cy='11' r='8' />
          <line x1='21' y1='21' x2='16.65' y2='16.65' />
        </svg>
      </template>
      <template #action>
        <button type="button" class="btn btn-secondary" data-testid="certs-clear-filters" @click="clearAllFilters">清除筛选</button>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if='hasAgentFilter && !certificates.length && !exactCertMatch && !_crossSearching'
      title="暂无证书"
      :description="!canCreate ? '全部节点视图下请先选择具体节点再新建' : ''"
    >
      <template #icon>
        <svg width='48' height='48' viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='1.5'>
          <rect x='3' y='11' width='18' height='11' rx='2' ry='2' />
          <path d='M7 11V7a5 5 0 0 1 10 0v4' />
        </svg>
      </template>
      <template v-if='canCreate' #action>
        <button class='btn btn-primary' @click="startCreate">从模板创建第一个证书</button>
      </template>
    </EmptyState>

    <div v-show='hasAgentFilter && filteredCerts.length && view === "card"' class='cert-grid'>
      <CertCard
        v-for='cert in filteredCerts'
        :key='certKey(cert)'
        :cert='cert'
        :agent='selectedAgent'
        :selectable='bulkMode'
        :selected='bulk.isSelected(certKey(cert))'
        @select='onSelectCert'
        @edit='startEdit'
        @delete='startDelete'
        @issue='issueCert'
      />
    </div>

    <CertTable
      v-show='hasAgentFilter && filteredCerts.length && view === "list"'
      :certificates='filteredCerts'
      :agent='selectedAgent'
      :selectable='bulkMode'
      :selected-keys='bulk.selectedIds.value'
      :all-selected='bulk.isAllSelected.value'
      :indeterminate='bulk.isIndeterminate.value'
      @select='onSelectCert'
      @select-all='bulk.toggleAll()'
      @edit='startEdit'
      @delete='startDelete'
    />

    <ListPagination
      v-if="hasAgentFilter && listTotal > 0 && !exactCertMatch"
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
      :title="editingCert ? '编辑证书' : '新建证书'"
      :subtitle="formModalSubtitle"
      size="xl"
      :close-on-click-modal="false"
      :before-close="formGuard.guardBeforeClose"
      @update:model-value="handleFormModalUpdate"
    >
      <CertificateForm
        :initial-data="editingCert"
        :agent-id="formAgentId"
        @dirty-change="formDirty = $event"
        @success="closeForm"
        @cancel="requestCloseForm"
      />
    </BaseModal>

    <ConfirmDialog
      v-model="formGuard.confirmOpen.value"
      :title="formGuard.confirmTitle.value"
      :message="formGuard.confirmMessage.value"
      :confirm-text="formGuard.confirmText.value"
      :cancel-text="formGuard.cancelText.value"
      tone="danger"
      data-test="certs-unsaved-confirm"
      @confirm="formGuard.confirmLeave()"
      @cancel="formGuard.cancelLeave()"
    />

    <DeleteConfirmDialog
      :show='!!deletingCert'
      title='确认删除证书'
      message='删除后该证书将立即失效，相关配置将无法恢复。'
      :name='deletingCert?.domain'
      confirm-text='确认删除'
      :loading='deleteCertificate.isPending?.value'
      :error='deleteError'
      @confirm='confirmDelete'
      @cancel='deletingCert = null'
    />

    <DeleteConfirmDialog
      :show='bulkDeleteOpen'
      title='批量删除证书'
      :message='`确认删除已选的 ${bulk.selectedCount.value} 个证书？删除后相关配置将无法恢复。`'
      confirm-text='确认删除'
      :loading='bulkBusy'
      :error='bulkDeleteError'
      @confirm='confirmBulkDelete'
      @cancel='closeBulkDelete'
    />

    <IdCandidateModal
      v-model:visible="candidateModalVisible"
      :id="candidateModalId"
      :candidates="candidateModalCandidates"
      @select="handleCandidateSelect"
    />

    <CreateAgentPicker
      :visible="showCreateAgentPicker"
      :agents="allAgents"
      @select="confirmCreateAgent"
      @cancel="showCreateAgentPicker = false"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { locale } from '../i18n/index.js'
import { useAgents } from '../hooks/useAgents'
import { useCertificatesList, useDeleteCertificate, useIssueCertificate } from '../hooks/useCertificates'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import CertificateForm from '../components/CertificateForm.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import ResourceListFilterBar from '../components/common/ResourceListFilterBar.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import { certExpiryInfo } from '../utils/certExpiry.js'
import CreateAgentPicker from '../components/common/CreateAgentPicker.vue'
import CertCard from '../components/certs/CertCard.vue'
import CertificateCenterChrome from '../components/certs/CertificateCenterChrome.vue'
import ViewToggle from '../components/common/ViewToggle.vue'
import ListPagination from '../components/common/ListPagination.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import CertTable from '../components/certs/CertTable.vue'
import { useViewToggle } from '../composables/useViewToggle'
import { useListFilterUrl } from '../composables/useListFilterUrl'
import { DOC_LINKS } from '../constants/docLinks'
import { ALL_AGENTS_FILTER, isAllAgentsFilter, normalizeAgentFilter } from '../utils/agentFilter.js'
import { flattenAgentGroupedItems } from '../utils/flattenAgentGroupedItems.js'
import { resolveCreateAgentId, resolveMutationAgentId, resolveCopyTargetAgentId } from '../utils/resolveResourceAgent.js'
import {
  isSystemRelayCA
} from '../utils/certificateTemplates'
import {
  fetchCertificates,
  fetchAllAgentsCertificates,
  deleteCertificate as apiDeleteCertificate,
  issueCertificate as apiIssueCertificate
} from '../api'
import { exactIdItems, findAllMatchesInAgents, parseIdQuery, shouldStartCrossAgentIdSearch } from '../hooks/useIdSearch'
import IdCandidateModal from '../components/IdCandidateModal.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { messageStore } from '../stores/messages'

const route = useRoute()
const router = useRouter()
const { view } = useViewToggle('certs')
const agentContext = useAgent()
const systemInfo = agentContext.systemInfo || ref(null)
const { selectedAgentId } = agentContext
const { data: agentsData } = useAgents()
const allAgents = computed(() => agentsData.value ?? [])
const registeredAgentIds = computed(() => new Set((agentsData.value || []).map((agent) => String(agent.id))))

const agentFilter = computed(() => {
  const raw = normalizeAgentFilter(route.query.agentId || selectedAgentId.value)
  if (!raw) return null
  if (isAllAgentsFilter(raw)) return raw
  return registeredAgentIds.value.has(String(raw)) ? raw : null
})
const agentId = computed(() => {
  const filter = agentFilter.value
  if (!filter || isAllAgentsFilter(filter)) return null
  return filter
})
const hasAgentFilter = computed(() => Boolean(agentFilter.value) && allAgents.value.length > 0)
const createResolve = computed(() => resolveCreateAgentId(
  agentFilter.value,
  allAgents.value,
  { systemInfo: systemInfo?.value }
))
const formAgentId = ref(agentId.value || '')
const showCreateAgentPicker = ref(false)
const canCreate = computed(() => (
  hasAgentFilter.value
  && (Boolean(createResolve.value.agentId) || createResolve.value.needsSelection)
))
const selectedAgent = computed(() => allAgents.value.find((a) => a.id === agentId.value) || null)
const formAgent = computed(() => allAgents.value.find((a) => String(a.id) === String(formAgentId.value)) || null)
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? `目标节点 · ${name}` : ''
})

const page = ref(1)
const pageSize = 20

// Filter state lives in the URL (key-level watchers; do NOT watch the whole
// route.query object — other keys would wipe in-flight typed input).
const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router,
  schema: {
    search: { key: 'search', type: 'string', baseline: '' },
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
const listQ = computed(() => {
  const raw = searchQuery.value.trim()
  if (!raw) return ''
  if (/^#id=\S+$/.test(raw)) return ''
  return raw
})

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
  enabled: enabledStatusValue.value,
  status: certStatusValue.value,
  tags: tagsValue.value,
  referenced: referencedValue.value,
  expiring: expiringValue.value
}))

function onFilterUpdate({ key, value }) {
  setUrlFilter(key, value, { immediate: true })
}

// Option source for the tag dimension.
const optionAgentIds = computed(() => allAgents.value.map((agent) => agent.id))
const { data: certsForTags } = useQuery({
  queryKey: computed(() => ['certs-tag-options', agentFilter.value || 'all']),
  enabled: hasAgentFilter,
  queryFn: () => (agentId.value
    ? fetchCertificates(agentId.value)
    : fetchAllAgentsCertificates(optionAgentIds.value))
})
const tagOptions = computed(() => {
  const collected = new Set(tagsValue.value)
  // Single-agent fetch returns a flat list; all-agents returns [{ agentId, certificates }].
  for (const cert of flattenAgentGroupedItems(certsForTags.value, 'certificates')) {
    for (const tag of cert?.tags || []) collected.add(String(tag))
  }
  return [...collected].sort().map((tag) => ({ value: tag, label: tag }))
})

const filterFields = computed(() => [
  {
    key: 'enabled',
    label: '启用状态',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: 'true', label: '启用' },
      { value: 'false', label: '停用' }
    ]
  },
  {
    key: 'status',
    label: '证书状态',
    type: 'chip',
    options: [
      { value: '', label: '全部状态' },
      { value: 'active', label: '生效中' },
      { value: 'pending', label: '待签发' },
      { value: 'issuing', label: '签发中' },
      { value: 'error', label: '签发失败' }
    ]
  },
  { key: 'tags', label: '标签', type: 'multi', options: tagOptions.value },
  {
    key: 'referenced',
    label: '引用状态（域名近似）',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: 'true', label: '被引用' },
      { value: 'false', label: '未引用' }
    ]
  },
  {
    key: 'expiring',
    label: '到期状态',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: 'true', label: '即将过期（30天内）' }
    ]
  }
])

const hasActiveFilters = computed(() => (
  Boolean(listQ.value)
  || Boolean(String(searchQuery.value || '').trim())
  || enabledStatusValue.value !== ''
  || certStatusValue.value !== ''
  || tagsValue.value.length > 0
  || referencedValue.value !== ''
  || expiringValue.value !== ''
))

watch(
  [agentFilter, listQ, enabledStatusValue, certStatusValue, tagsValue, referencedValue, expiringValue],
  () => { page.value = 1 }
)

const listFilters = computed(() => ({
  tags: tagsValue.value,
  referenced: referencedFilter.value
}))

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
  enabled: hasAgentFilter
})


function requireMutationAgent(resource, actionLabel = '操作') {
  const resolved = resolveMutationAgentId(resource, agentFilter.value, {
    fallbackAgentId: agentId.value,
  })
  if (!resolved.agentId) {
    messageStore.error(resolved.error || `缺少节点归属，无法${actionLabel}`)
    return null
  }
  return resolved.agentId
}

function startCreate() {
  const resolved = resolveCreateAgentId(agentFilter.value, allAgents.value, {
    systemInfo: systemInfo?.value,
  })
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
  messageStore.error('请先选择节点后再新建')
}

function confirmCreateAgent(agent) {
  const id = String(agent?.id || agent?.agent_id || '').trim()
  if (!id) {
    messageStore.error('请选择有效节点')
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
const deleteCertificate = useDeleteCertificate(agentId)
const issueCertificate = useIssueCertificate(agentId)
const certificates = computed(() => certsPage.value?.items ?? [])
const listTotal = computed(() => certsPage.value?.total ?? 0)
const showAddForm = ref(false)
const editingCert = ref(null)
const formDirty = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const deletingCert = ref(null)
const deleteError = ref('')

// Search pre-fill / clear is handled by useListFilterUrl's key-level watcher
// on route.query.search (replaces the old per-page watch; same semantics).

function isExpiringCert(cert) {
  const info = certExpiryInfo(cert?.not_after)
  return Boolean(info && (info.expired || info.daysLeft <= 30))
}

const filteredCerts = computed(() => {
  const raw = searchQuery.value.trim()
  let items = certificates.value
  if (raw && parseIdQuery(raw)) {
    items = exactIdItems({
      search: raw,
      pageItems: certificates.value,
      resolvedMatch: exactCertMatch.value,
      agentFilter: agentFilter.value,
      enabled: enabledFilter.value,
      status: listStatus.value
    })
  }
  if (expiringOnly.value) {
    items = items.filter(isExpiringCert)
  }
  return items
})

// R3: Cross-agent #id= resolution — if not found in current agent, search all agents
const _crossSearching = ref(false)
const lastCrossSearchKey = ref('')
const exactCertMatch = ref(null)
const candidateModalVisible = ref(false)
const candidateModalCandidates = ref([])
const candidateModalId = ref('')

watch([searchQuery, agentFilter], ([search, filter]) => {
  const idQuery = parseIdQuery(search)
  const match = exactCertMatch.value
  if (!idQuery) {
    exactCertMatch.value = null
    lastCrossSearchKey.value = ''
    return
  }
  if (isAllAgentsFilter(filter)) {
    exactCertMatch.value = null
    lastCrossSearchKey.value = ''
    return
  }
  if (match && (String(match.record?.id) !== idQuery.id ||
    (filter && !isAllAgentsFilter(filter) && String(filter) !== String(match.agentId)))) {
    exactCertMatch.value = null
  }
})

watch([filteredCerts, isLoading, _crossSearching, allAgents, enabledFilter, listStatus], ([result]) => {
  const idQuery = shouldStartCrossAgentIdSearch({
    search: searchQuery.value,
    currentMatches: result,
    isLoading: isLoading.value,
    isSearching: _crossSearching.value
  })
  if (!idQuery) return
  const agentIds = allAgents.value.map(a => a.id)
  if (!agentIds.length) return
  const searchKey = `${idQuery.id}\u0000${agentIds.map(String).sort().join('\u0000')}\u0000enabled=${String(enabledFilter.value ?? '')}\u0000status=${listStatus.value}`
  if (lastCrossSearchKey.value === searchKey) return
  lastCrossSearchKey.value = searchKey
  _crossSearching.value = true
  candidateModalId.value = idQuery.id
  fetchAllAgentsCertificates(agentIds).then(allData => {
    if (parseIdQuery(searchQuery.value)?.id !== idQuery.id) return
    const allMatches = findAllMatchesInAgents(
      { certificates: allData },
      idQuery.id,
      { enabled: enabledFilter.value, status: listStatus.value }
    )
    if (allMatches.length === 1) {
      exactCertMatch.value = allMatches[0]
      router.replace({ query: { ...route.query, agentId: allMatches[0].agentId, search: searchQuery.value } })
    } else if (allMatches.length > 1) {
      candidateModalCandidates.value = allMatches
      candidateModalVisible.value = true
    }
  }).finally(() => { _crossSearching.value = false })
})

function handleCandidateSelect(candidate) {
  exactCertMatch.value = candidate
  router.replace({ query: { ...route.query, agentId: candidate.agentId, search: searchQuery.value } })
}

const isListError = computed(() => isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  const error = listErrorRef?.value
  return String(error?.response?.data?.message || error?.message || '').trim() || '请检查网络或稍后重试'
})
const showListError = computed(() => (
  hasAgentFilter.value
  && isListError.value
  && !certificates.value.length
  && !isLoading.value
))
const showNoMatch = computed(() => (
  hasAgentFilter.value
  && hasActiveFilters.value
  && !isLoading.value
  && !_crossSearching.value
  && (
    (!certificates.value.length && !exactCertMatch.value)
    || (certificates.value.length > 0 && !filteredCerts.value.length)
  )
))
const showViewToggle = computed(() => (
  hasAgentFilter.value && (listTotal.value > 0 || Boolean(listQ.value) || Boolean(searchQuery.value))
))

function retryList() {
  refetchList?.()
}

watch(isListError, (failed) => {
  if (failed && certificates.value.length) messageStore.error(listErrorRef?.value, '刷新证书列表失败')
})

const activeFilterDescription = computed(() => {
  const parts = []
  const search = String(searchQuery.value || '').trim()
  if (search) parts.push(`搜索“${search}”`)
  for (const field of filterFields.value) {
    const value = filterValues.value[field.key]
    if (Array.isArray(value) ? !value.length : value === '' || value == null) continue
    const values = Array.isArray(value) ? value : [value]
    const labels = values.map((item) => field.options?.find((option) => String(option.value) === String(item))?.label || item)
    parts.push(`${field.label}：${labels.join('、')}`)
  }
  return parts.length ? `当前条件：${parts.join('；')}` : ''
})

function clearAllFilters() {
  const keys = ['search', 'enabled', 'status', 'tags', 'referenced', 'expiring']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

const activeCount = computed(() => certificates.value.filter((cert) => cert.enabled && cert.status === 'active').length)
const issuingCount = computed(() => certificates.value.filter((cert) => cert.status === 'issuing').length)
const publicSubtitle = computed(() => {
  const en = locale.value === 'en-US'
  if (!hasAgentFilter.value) return en ? 'No nodes available' : '暂无可用节点'
  if (en) {
    const parts = [`${listTotal.value} total`, `${certificates.value.length} on page`, `${activeCount.value} active`]
    if (issuingCount.value) parts.push(`${issuingCount.value} issuing`)
    return parts.join(' · ')
  }
  const parts = [`共 ${listTotal.value} 项`, `本页 ${certificates.value.length} 项`, `${activeCount.value} 生效中`]
  if (issuingCount.value) parts.push(`${issuingCount.value} 签发中`)
  return parts.join(' · ')
})

function issueCert(cert) {
  {
  const target = requireMutationAgent(cert, '签发')
  if (!target) return
  issueCertificate.mutate({ id: cert.id, agentId: target })
}
}

function startEdit(cert) {
  const target = requireMutationAgent(cert, '编辑')
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingCert.value = cert
}

function startDelete(cert) {
  if (isSystemRelayCA(cert)) {
    messageStore.error('系统 Relay CA 证书由面板自动管理，不能手动删除')
    return
  }
  deletingCert.value = cert
  deleteError.value = ''
}

function closeForm() {
  showAddForm.value = false
  editingCert.value = null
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
  const target = requireMutationAgent(deletingCert.value, '删除')
  if (!target) return
  try {
    await deleteCertificate.mutateAsync({ id: deletingCert.value.id, agentId: target })
    deleteError.value = ''
    deletingCert.value = null
  } catch (error) {
    // Keep the dialog open with the failure reason; the hook also toasts.
    deleteError.value = error?.message || '删除失败，请稍后重试'
  }
}

const queryClient = useQueryClient()
const bulkMode = ref(false)
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = [
  { id: 'issue', label: '签发 / 续期', variant: 'secondary' },
  { id: 'delete', label: '删除', variant: 'danger-soft' }
]

function certKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

const pageCertKeys = computed(() => filteredCerts.value.map(certKey))
const bulk = useBulkSelection(pageCertKeys)
const canBulk = computed(() => hasAgentFilter.value && filteredCerts.value.length > 0)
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
  const byKey = new Map(filteredCerts.value.map((cert) => [certKey(cert), cert]))
  return bulk.selectedList.value.map((key) => byKey.get(key)).filter(Boolean)
}

function bulkTarget(cert) {
  const resolved = resolveMutationAgentId(cert, agentFilter.value, { fallbackAgentId: agentId.value })
  if (!resolved.agentId) throw new Error(resolved.error || '缺少节点归属')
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
  const summary = summarizeBulk(result, '提交签发')
  if (result.failed.length) messageStore.error(summary, '批量签发/续期未全部成功')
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
      throw new Error('系统 Relay CA 证书由面板自动管理，不能手动删除')
    }
    return apiDeleteCertificate(bulkTarget(cert), cert.id)
  })
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, '删除')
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
  max-width: none;
  margin: 0 auto;
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.certs-page--bulk-active {
  padding-bottom: 4.5rem;
}

.cert-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 0.75rem;
}

@media (min-width: 1280px) {
  .cert-grid { grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); }
}

@media (max-width: 640px) {
  .cert-grid { grid-template-columns: 1fr; }
}

.cert-grid,
.certs-page :deep(.rule-table) {
  animation: viewToggleIn 200ms var(--ease-default) both;
}
@keyframes viewToggleIn {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (prefers-reduced-motion: reduce) {
  .cert-grid,
  .certs-page :deep(.rule-table) {
    animation: none;
  }
}
/* Wide-screen (2K/4K) width steps */
@media (min-width: 1920px) {
  .certs-page { max-width: 1600px; }
}
@media (min-width: 2560px) {
  .certs-page { max-width: 2000px; }
}
</style>

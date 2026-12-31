<template>
  <div ref="browser" class="plugin-repositories-browser">
    <SkeletonList
      v-if="loading && !sources.length"
      variant="rows"
      :count="4"
      :label="t('plugins.repositories.loading')"
    />
    <ErrorState
      v-else-if="loadError && !sources.length"
      :title="t('plugins.common.loadFailed')"
      :message="loadError"
      :compact="mode === 'modal'"
      @retry="loadSources()"
    />
    <RepositorySourceDetail
      v-else-if="mode === 'modal' && inspectVisible && selectedSource"
      :source="selectedSource"
      :refreshing="refreshingSelected"
      in-modal
    />
    <EmptyState
      v-else-if="!sources.length"
      illustration="plugins"
      :title="t('plugins.repositories.emptyTitle')"
      :description="t('plugins.repositories.emptyDesc')"
    >
      <template v-if="mode === 'page'" #action>
        <BaseButton variant="secondary" to="/plugins/marketplace">{{ t('plugins.repositories.goMarketplaceInstall') }}</BaseButton>
      </template>
    </EmptyState>

    <template v-else>
      <FilterToolbar
        v-model:search="searchQuery"
        class="repository-toolbar"
        compact
        :search-placeholder="t('plugins.repositories.searchPlaceholder')"
        :search-label="t('plugins.repositories.searchPlaceholder')"
        :segments="stateOptions"
        :segment="failedOnly ? 'failed' : 'all'"
        :segment-label="t('plugins.repositories.stateFilterAria')"
        data-test="repository-catalog-bar"
        @update:segment="failedOnly = $event === 'failed'"
      >
        <template #more>
          <ListMoreMenu :items="moreItems" @select="refreshAll" />
        </template>
      </FilterToolbar>

      <BaseCallout v-if="loadError" compact tone="warning" role="alert">
        {{ loadError }}
        <template #actions>
          <BaseButton variant="secondary" size="sm" :loading="loading" @click="loadSources()">{{ t('plugins.common.retry') }}</BaseButton>
        </template>
      </BaseCallout>

      <EmptyState
        v-if="!visibleSources.length"
        illustration="search"
        compact
        :title="t('plugins.repositories.searchEmptyTitle')"
        :description="t('plugins.repositories.searchEmptyDesc')"
        data-test="repository-search-empty"
      >
        <template #action>
          <BaseButton variant="secondary" size="sm" @click="resetSearch">{{ t('plugins.common.clearSearch') }}</BaseButton>
        </template>
      </EmptyState>

      <ResourceList
        v-else
        class="repository-catalog"
        :flush="mode === 'modal'"
        :aria-label="t('plugins.repositories.catalogAria')"
      >
        <ResourceRow
          v-for="source in visibleSources"
          :key="source.id"
          class="repository-card"
          clickable
          tabindex="-1"
          :data-status="statusOf(source).tone"
          @open="openSource(source)"
        >
          <template #leading>
            <span :class="source.purpose === 'plugin' ? 'i-ph-package' : 'i-ph-git-fork'" aria-hidden="true"></span>
          </template>
          <template #title>
            <button
              type="button"
              class="repository-card__name"
              :data-source-id="source.id"
              :title="sourceDisplayName(source)"
              @click="openSource(source)"
            >{{ sourceDisplayName(source) }}</button>
          </template>
          <template #badges>
            <span v-if="!isOfficial(source)" class="repository-card__risk">{{ sourceKindLabel(source) }}</span>
            <span v-if="source.ref_name" class="repository-card__ref" :title="source.ref_name">
              <span :class="source.ref_kind === 'tag' ? 'i-ph-tag' : 'i-ph-git-branch'" aria-hidden="true"></span>
              <span>{{ source.ref_name }}</span>
            </span>
          </template>
          <template #subtitle>
            <span v-if="source.url" class="repository-card__url" :title="source.url"><span class="repository-card__scheme">{{ source.url.slice(0, 8) }}</span>{{ source.url.slice(8) }}</span>
            <span v-else class="repository-card__error">{{ t('plugins.repositories.addressHidden') }}</span>
            <span
              v-if="source.last_error"
              class="repository-card__error"
              :title="sanitizePluginText(source.last_error)"
              data-test="repository-card-error"
            >
              {{ t('plugins.repositories.refreshFailedPrefix', { error: sanitizePluginText(source.last_error) }) }}
            </span>
            <span v-else-if="isFailed(source)" class="repository-card__error" data-test="repository-card-error">
              {{ t('plugins.repositories.reasonUnknown') }}
            </span>
          </template>
          <template #meta>
            <BaseBadge :tone="repositoryStatusBadgeTone(statusOf(source))" dot>{{ statusOf(source).label }}</BaseBadge>
            <time v-if="source.last_completed_at" :datetime="source.last_completed_at" :title="t('plugins.repositories.lastCompleted') + ' · ' + formatPanelDateTime(source.last_completed_at)">
              {{ t('plugins.repositories.lastCompleted') }} {{ formatPanelDateTime(source.last_completed_at).slice(0, 16) }}
            </time>
          </template>
          <template #actions>
            <BaseButton
              variant="ghost"
              class="repository-card__refresh"
              :loading="isRefreshing(source.id)"
              :disabled="isRefreshing(source.id) || refreshingAll || saving"
              :data-test="`repository-card-refresh-${source.id}`"
              :title="t('plugins.repositories.refreshCardAria', { name: sourceDisplayName(source) })"
              :aria-label="t('plugins.repositories.refreshCardAria', { name: sourceDisplayName(source) })"
              @click.stop="refreshOne(source)"
            >
              <span v-if="isFailed(source)" class="repository-card__retry">{{ t('plugins.common.retry') }}</span>
              <span v-else-if="!isRefreshing(source.id)" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
            </BaseButton>
          </template>
        </ResourceRow>
      </ResourceList>

      <BaseModal
        v-if="mode === 'page' && selectedSource"
        :model-value="inspectVisible"
        :title="sourceDisplayName(selectedSource)"
        size="md"
        fit-content-on-mobile
        show-footer
        @update:model-value="closeInspect"
      >
        <RepositorySourceDetail :source="selectedSource" :refreshing="refreshingSelected" />
        <template #footer>
          <RepositorySourceActions
            :source="selectedSource"
            :refreshing="refreshingSelected"
            :disabled="saving || refreshingAll"
            @close="closeInspect"
            @refresh="refreshSelected"
            @edit="openEdit"
            @delete="openDeleteConfirm"
          />
        </template>
      </BaseModal>
    </template>

    <RepositorySourceForm
      v-if="showForm"
      :model-value="showForm"
      :source="editingSource"
      :saving="saving"
      :submit-error="submitError"
      @save="saveSource"
      @cancel="closeForm"
    />

    <DeleteConfirmDialog
      :show="confirmingDelete"
      :title="t('plugins.repositories.deleteDialogTitle')"
      :message="t('plugins.repositories.deleteDialogMessage')"
      :name="selectedSource ? sourceDisplayName(selectedSource) : ''"
      :confirm-text="t('plugins.repositories.deleteDialogConfirm')"
      :loading="saving"
      :error="deleteError"
      @confirm="removeSelected"
      @cancel="confirmingDelete = false"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch, watchEffect } from 'vue'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { useI18n } from '../../i18n'
import {
  createRepositorySource,
  deleteRepositorySource,
  fetchRepositorySources,
  refreshRepositorySource,
  updateRepositorySource
} from '../../api/pluginRepositories'
import RepositorySourceForm from './RepositorySourceForm.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import BaseCallout from '../base/BaseCallout.vue'
import RepositorySourceDetail from './RepositorySourceDetail.vue'
import RepositorySourceActions from './RepositorySourceActions.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import BaseBadge from '../base/BaseBadge.vue'
import { repositoryDisplayURL } from './repositorySourceForm'
import { formatPanelDateTime } from '../../utils/panelDateTime'
import { repositoryStatusBadgeTone, repositorySourceStatus } from '../../utils/pluginSourceStatus'
import { messageStore } from '../../stores/messages'

const { t, locale } = useI18n()

const props = defineProps({
  mode: {
    type: String,
    default: 'page',
    validator: (value) => ['page', 'modal'].includes(value)
  },
  allowPreview: {
    type: Boolean,
    default: false
  },
  active: {
    type: Boolean,
    default: true
  }
})

const emit = defineEmits(['updated', 'state-change'])

const sources = ref([])
const selectedId = ref('')
const loading = ref(false)
const saving = ref(false)
const refreshingAll = ref(false)
const loadError = ref('')
const showForm = ref(false)
const editingSource = ref(null)
const confirmingDelete = ref(false)
const inspectVisible = ref(false)
const browser = ref(null)
const searchQuery = ref('')
const failedOnly = ref(false)
const submitError = ref('')
const deleteError = ref('')
const refreshing = reactive(new Set())
const refreshErrors = reactive(new Map())
let loadToken = 0

const sourceRows = computed(() => sources.value.map(source => ({
  ...source,
  url: repositoryDisplayURL(source.url),
  name: sanitizePluginText(source.name),
  last_error: refreshErrors.get(source.id) || sanitizePluginText(source.last_error)
})))
const selectedSource = computed(() => sourceRows.value.find(source => source.id === selectedId.value) || null)
const hasAnyRefreshing = computed(() => refreshing.size > 0)
const refreshingSelected = computed(() => isRefreshing(selectedSource.value?.id))
const matchingSources = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  if (!needle) return sourceRows.value
  return sourceRows.value.filter(source => [
    sourceDisplayName(source),
    source.id,
    source.url,
    source.ref_name,
    source.current_resolved_oid,
    source.signer_key_id,
    source.last_error,
    purposeLabel(source.purpose),
    sourceKindLabel(source)
  ].join(' ').toLowerCase().includes(needle))
})
const failedSources = computed(() => matchingSources.value.filter(isFailed))
const visibleSources = computed(() => failedOnly.value ? failedSources.value : matchingSources.value)
const hasFailures = computed(() => sourceRows.value.some(isFailed))
const stateOptions = computed(() => hasFailures.value ? [
  { value: 'all', label: t('plugins.common.all'), count: matchingSources.value.length },
  { value: 'failed', label: t('plugins.repositories.failedState'), count: failedSources.value.length, testId: 'repository-filter-failed' }
] : [])
const moreItems = computed(() => {
  const disabled = refreshingAll.value || hasAnyRefreshing.value || saving.value
  const items = [{
    id: 'refresh-all',
    label: refreshingAll.value ? t('plugins.repositories.refreshingAll') : t('plugins.repositories.refreshAll'),
    icon: 'i-ph-arrow-clockwise',
    disabled
  }]
  if (failedSources.value.length) {
    items.push({
      id: 'refresh-failed',
      label: t('plugins.repositories.refreshFailedOnly', { count: failedSources.value.length }),
      icon: 'i-ph-arrow-counter-clockwise',
      disabled
    })
  }
  return items
})

watch(hasFailures, value => {
  if (!value) failedOnly.value = false
})

watchEffect(() => {
  if (props.mode === 'modal') {
    emit('state-change', {
      inspectVisible: inspectVisible.value,
      selectedSource: selectedSource.value,
      refreshingSelected: refreshingSelected.value,
      refreshingAll: refreshingAll.value
    })
  }
})

watch(() => props.active, (isActive) => {
  if (isActive) {
    loadSources()
  } else {
    resetTransientState()
  }
}, { immediate: true })

onBeforeUnmount(() => { loadToken++ })

function resetSearch() {
  searchQuery.value = ''
  failedOnly.value = false
}

function resetTransientState() {
  loadToken++
  refreshErrors.clear()
  resetSearch()
  selectedId.value = ''
  inspectVisible.value = false
  showForm.value = false
  editingSource.value = null
  confirmingDelete.value = false
  loadError.value = ''
  loading.value = false
}

async function loadSources() {
  if (!props.active) return
  const token = ++loadToken
  loading.value = true
  try {
    const nextSources = await fetchRepositorySources()
    if (token !== loadToken) return
    const ids = new Set(nextSources.map(source => source.id))
    for (const id of refreshErrors.keys()) {
      if (!ids.has(id)) refreshErrors.delete(id)
    }
    sources.value = nextSources
    loadError.value = ''
    // Refresh the records without undoing a later selection or reopening a closed detail.
    if (selectedId.value && !selectedSource.value) {
      selectedId.value = ''
      inspectVisible.value = false
    }
  } catch (cause) {
    if (token !== loadToken) return
    if (props.allowPreview && !sources.value.length) {
      applyPreviewSources()
      loadError.value = ''
    } else {
      loadError.value = sanitizePluginText(cause?.message || t('plugins.repositories.loadFailed'))
    }
  } finally {
    if (token === loadToken) loading.value = false
  }
}

function applyPreviewSources() {
  sources.value = [
    {
      id: 'official-market',
      kind: 'official',
      purpose: 'market',
      name: locale.value === 'en-US' ? 'Official Marketplace' : '官方市场',
      url: 'https://git.example.com/official/market.git',
      ref_kind: 'tag',
      ref_name: 'v1.0.0',
      risk_label: 'official',
      last_result: 'succeeded',
      last_error: '',
      current_resolved_oid: 'preview-oid',
      current_snapshot: 'preview-snapshot',
      last_completed_at: new Date().toISOString()
    },
    {
      id: 'team-plugins',
      kind: 'custom',
      purpose: 'plugin',
      name: locale.value === 'en-US' ? 'Team Plugin Repository' : '团队插件仓库',
      url: 'https://git.example.com/team/plugins.git',
      ref_kind: 'branch',
      ref_name: 'main',
      risk_label: locale.value === 'en-US' ? 'review' : '需复核',
      last_result: 'succeeded',
      last_error: '',
      current_resolved_oid: 'preview-team-oid',
      current_snapshot: 'preview-team-snapshot',
      last_completed_at: new Date().toISOString()
    }
  ]
}

function isRefreshing(id) {
  return refreshing.has(id)
}

function isFailed(source) {
  return repositorySourceStatus(source).tone === 'error'
}

function openSource(source) {
  if (!source?.id) return
  selectedId.value = source.id
  inspectVisible.value = true
}

async function closeInspect() {
  inspectVisible.value = false
  if (props.mode === 'modal') {
    const previous = selectedId.value
    selectedId.value = ''
    await nextTick()
    const names = Array.from(browser.value?.querySelectorAll('.repository-card__name') || [])
    const button = names.find(node => node.dataset.sourceId === previous) || names[0]
    button?.focus()
  }
}

function openCreate() {
  if (saving.value) return
  submitError.value = ''
  editingSource.value = null
  showForm.value = true
}

function canModifySelected() {
  return selectedSource.value && !isOfficial(selectedSource.value)
    && !saving.value && !refreshingSelected.value && !refreshingAll.value
}

function openEdit() {
  if (!canModifySelected()) return
  submitError.value = ''
  editingSource.value = selectedSource.value
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editingSource.value = null
  submitError.value = ''
}

function openDeleteConfirm() {
  if (!canModifySelected()) return
  deleteError.value = ''
  confirmingDelete.value = true
}

async function saveSource(payload) {
  if (saving.value || !showForm.value) return
  saving.value = true
  submitError.value = ''
  try {
    const updating = Boolean(editingSource.value)
    const source = updating
      ? await updateRepositorySource(editingSource.value.id, { ...payload, config_revision: editingSource.value.config_revision })
      : await createRepositorySource(payload)
    if (updating) refreshErrors.delete(editingSource.value.id)
    closeForm()
    if (!updating) resetSearch()
    await loadSources()
    if (props.mode === 'modal' && source?.id && sources.value.some(item => item.id === source.id)) {
      selectedId.value = source.id
      inspectVisible.value = true
    }
    messageStore.success(updating ? t('plugins.repositories.toast.updated') : t('plugins.repositories.toast.created'))
    emit('updated')
  } catch (cause) {
    submitError.value = sanitizePluginText(cause?.message || t('plugins.repositories.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function refreshOne(source) {
  const id = String(source?.id || '').trim()
  if (!id || refreshing.has(id) || refreshingAll.value || saving.value) return
  refreshing.add(id)
  try {
    await refreshRepositorySource(id)
    refreshErrors.delete(id)
    await loadSources()
    messageStore.success(t('plugins.repositories.toast.refreshed'))
    emit('updated')
  } catch (cause) {
    const message = sanitizePluginText(cause?.message || t('plugins.repositories.toast.refreshFailed'))
    refreshErrors.set(id, message)
    messageStore.error(message)
  } finally {
    refreshing.delete(id)
  }
}

async function refreshSelected() {
  if (selectedSource.value) await refreshOne(selectedSource.value)
}

async function refreshAll(action = 'refresh-all') {
  if (refreshingAll.value || hasAnyRefreshing.value || saving.value || !sources.value.length) return
  const retryFailed = action === 'refresh-failed'
  const targets = retryFailed ? failedSources.value : [...sources.value]
  if (!targets.length) return
  refreshingAll.value = true
  for (const source of targets) {
    if (source?.id) refreshing.add(source.id)
  }
  try {
    const results = await Promise.allSettled(
      targets.map((source) => refreshRepositorySource(source.id))
    )
    results.forEach((result, index) => {
      const id = targets[index].id
      if (result.status === 'rejected') {
        refreshErrors.set(id, sanitizePluginText(result.reason?.message || t('plugins.repositories.toast.refreshFailed')))
      } else {
        refreshErrors.delete(id)
      }
    })
    const failed = results.filter((item) => item.status === 'rejected')
    const succeededCount = results.length - failed.length
    await loadSources()
    if (failed.length === 0) {
      messageStore.success(retryFailed
        ? t('plugins.repositories.retriedFailed', { count: targets.length })
        : t('plugins.repositories.toast.refreshedAll'))
    } else if (succeededCount > 0) {
      messageStore.warning(t('plugins.repositories.toast.refreshedPartial', { succeeded: succeededCount, failed: failed.length }))
    } else {
      const firstError = sanitizePluginText(failed[0]?.reason?.message || t('plugins.repositories.toast.refreshFailed'))
      messageStore.error(firstError)
    }
    emit('updated')
  } finally {
    for (const source of targets) {
      if (source?.id) refreshing.delete(source.id)
    }
    refreshingAll.value = false
  }
}

async function removeSelected() {
  if (!confirmingDelete.value || !canModifySelected()) return
  const id = selectedSource.value.id
  deleteError.value = ''
  saving.value = true
  try {
    await deleteRepositorySource(id)
    refreshErrors.delete(id)
    confirmingDelete.value = false
    selectedId.value = ''
    inspectVisible.value = false
    sources.value = sources.value.filter(source => source.id !== id)
    await loadSources()
    messageStore.success(t('plugins.repositories.toast.deleted'))
    emit('updated')
  } catch (cause) {
    deleteError.value = sanitizePluginText(cause?.message || t('plugins.repositories.toast.deleteFailed'))
  } finally {
    saving.value = false
  }
}

function isOfficial(source) {
  return source?.kind === 'official'
}

function purposeLabel(purpose) {
  return purpose === 'plugin' ? t('plugins.repositories.purposePlugin') : t('plugins.repositories.purposeMarket')
}

function sourceKindLabel(source) {
  return isOfficial(source) ? t('plugins.common.officialSource') : t('plugins.common.customSource')
}

function sourceDisplayName(source) {
  return String(source?.name || source?.id || t('plugins.repositories.unnamedSource')).trim()
}

function statusOf(source) {
  return repositorySourceStatus(source, { refreshing: isRefreshing(source?.id) })
}

defineExpose({
  loadSources,
  openCreate,
  openEdit,
  closeInspect,
  refreshSelected,
  refreshAll,
  openDeleteConfirm
})
</script>

<style scoped>
.plugin-repositories-browser {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  container: repositories / inline-size;
}

.repository-catalog :deep(.resource-row) {
  --row-leading-size: 2.5rem;
  display: grid;
  grid-template-columns: var(--row-leading-size) minmax(0, 1fr) minmax(12.5rem, 25%) max-content;
  min-width: 0;
  padding-block: var(--space-3-5);
}

.repository-catalog :deep(.resource-row__leading) {
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 1.375rem;
  border-radius: var(--radius-lg);
}
.repository-catalog :deep(.resource-row__main) { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.repository-catalog :deep(.resource-row__title-line),
.repository-catalog :deep(.resource-row__badges) { gap: var(--space-1) var(--space-2); flex-wrap: wrap; }
.repository-catalog :deep(.resource-row__subtitle) { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.repository-catalog :deep(.resource-row__meta) {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  align-items: flex-start;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.repository-catalog :deep(.resource-row__meta time) { color: var(--color-text-secondary); }
.repository-card__name {
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  text-align: start;
  background: none;
  border: 0;
  padding: 0;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  cursor: pointer;
}
.repository-card__name:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.repository-card__name:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.repository-card__url, .repository-card__error {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-text-secondary);
}

.repository-card__ref {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  max-width: 14rem;
  color: var(--color-text-secondary);
  font: var(--text-xs)/1.5 var(--font-mono);
}
.repository-card__ref > span:last-child {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.repository-card__ref > span:first-child { flex-shrink: 0; font-size: 0.9375rem; }
.repository-card__risk { font-size: var(--text-xs); line-height: 1.5; color: var(--color-warning-text); }
.repository-card__error {
  color: var(--color-danger-text);
  white-space: normal;
  overflow-wrap: anywhere;
}
.repository-card__retry { padding-inline: var(--space-1); font-size: var(--text-sm); }
.repository-card__refresh { min-width: var(--control-height-md); padding-inline: var(--space-2); font-size: 1.125rem; }
.repository-card[data-status="error"] .repository-card__refresh {
  color: var(--color-primary);
  border: 1px solid var(--color-border-control);
}
@container repositories (max-width: 650px) {
  .repository-catalog :deep(.resource-row) {
    --row-leading-size: 2.125rem;
    grid-template-columns: var(--row-leading-size) minmax(0, 1fr) max-content;
    gap: var(--space-2);
    align-items: start;
  }
  .repository-card__scheme { display: none; }
  .repository-card__url, .repository-card__error {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .repository-catalog :deep(.resource-row__actions) { grid-row: 1; grid-column: 3; }
  .repository-catalog :deep(.resource-row__meta) {
    grid-row: 2;
    grid-column: 2 / -1;
    flex-flow: row wrap;
    align-items: center;
    gap: var(--space-1) var(--space-2);
    margin-left: 0;
    max-width: 100%;
  }
}
@container repositories (max-width: 320px) {
  .repository-catalog :deep(.resource-row) { grid-template-columns: minmax(0, 1fr) max-content; }
  .repository-catalog :deep(.resource-row__leading) { display: none; }
  .repository-catalog :deep(.resource-row__actions) { grid-column: 2; }
  .repository-catalog :deep(.resource-row__meta) { grid-column: 1 / -1; }
}
</style>

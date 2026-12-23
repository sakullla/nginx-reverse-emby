<template>
  <div class="plugin-repositories-browser">
    <SkeletonList
      v-if="loading"
      variant="cards"
      :count="4"
      :label="t('plugins.repositories.loading')"
    />

    <ErrorState
      v-else-if="loadError && !sources.length"
      :title="t('plugins.common.loadFailed')"
      :message="loadError"
      :compact="mode === 'modal'"
      @retry="loadSources()"
    >
      <template v-if="mode === 'page'" #action>
        <div class="repository-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="loadSources()">{{ t('plugins.common.retry') }}</BaseButton>
          <BaseButton variant="secondary" size="sm" to="/plugins/marketplace">{{ t('plugins.repositories.goMarketplaceInstall') }}</BaseButton>
        </div>
      </template>
    </ErrorState>

    <template v-else-if="mode === 'modal' && inspectVisible && selectedSource">
      <div class="repository-detail" data-test="repository-source-inspect">
        <div class="repository-detail__header">
          <div class="repository-detail__eyebrow">
            <BaseBadge tone="neutral" size="sm">{{ purposeLabel(selectedSource.purpose) }}</BaseBadge>
            <span :class="['repository-risk', { 'repository-risk--official': isOfficial(selectedSource) }]">
              {{ sourceKindLabel(selectedSource) }}<template v-if="detailRiskSuffix(selectedSource)"> · {{ detailRiskSuffix(selectedSource) }}</template>
            </span>
            <BaseButton
              v-if="selectedSource.url"
              variant="ghost"
              size="sm"
              class="repository-detail__copy"
              data-test="repository-copy-url"
              @click="copySourceUrl(selectedSource)"
            >
              <span :class="copiedUrl ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
              <span>{{ copiedUrl ? t('plugins.common.copied') : t('plugins.repositories.copyUrl') }}</span>
            </BaseButton>
          </div>
        </div>

        <p v-if="selectedSource.last_error" class="repository-alert repository-alert--error">
          {{ t('plugins.repositories.lastRefreshFailedPrefix', { error: selectedSource.last_error }) }}
        </p>

        <dl class="repository-detail__facts">
          <div>
            <dt>{{ t('plugins.repositories.currentState') }}</dt>
            <dd>
              <span :class="['repository-state', `repository-state--${statusOf(selectedSource).tone}`]">
                {{ statusOf(selectedSource).label }}
              </span>
            </dd>
          </div>
          <div v-for="fact in selectedSummaryFacts" :key="fact.label">
            <dt>{{ fact.label }}</dt>
            <dd>{{ fact.value }}</dd>
          </div>
        </dl>

        <details class="repository-technical">
          <summary>{{ t('plugins.repositories.technicalDetails') }}</summary>
          <dl class="repository-detail__facts">
            <div
              v-for="fact in selectedTechnicalFacts"
              :key="fact.label"
              :class="{ 'repository-detail__fact-wide': fact.wide }"
            >
              <dt>{{ fact.label }}</dt>
              <dd>
                <code v-if="fact.code">{{ fact.value }}</code>
                <template v-else>{{ fact.value }}</template>
              </dd>
            </div>
          </dl>
        </details>

        <p class="repository-detail__notice">
          {{ t('plugins.repositories.deleteNoticeModal') }}
        </p>
      </div>
    </template>

    <template v-else>
      <EmptyState
        v-if="!sources.length"
        illustration="plugins"
        :title="t('plugins.repositories.emptyTitle')"
        :description="t('plugins.repositories.emptyDesc')"
      >
        <template v-if="mode === 'page'" #action>
          <div class="repository-empty-actions">
            <BaseButton variant="primary" @click="openCreate">{{ t('plugins.repositories.addSource') }}</BaseButton>
            <BaseButton variant="secondary" to="/plugins/marketplace">{{ t('plugins.repositories.goMarketplaceInstall') }}</BaseButton>
          </div>
        </template>
      </EmptyState>

      <template v-else>
        <FilterToolbar
          v-if="mode === 'page'"
          class="repository-toolbar"
          :search="searchQuery"
          :search-placeholder="t('plugins.repositories.searchPlaceholder')"
          :search-label="t('plugins.repositories.searchPlaceholder')"
          data-test="repository-catalog-bar"
          @update:search="searchQuery = $event"
        >
          <template #actions>
            <p class="repository-catalog-bar__summary">
              <span>{{ t('plugins.repositories.summaryCount', { count: sources.length }) }}</span>
              <span v-if="failedCount > 0" class="repository-catalog-bar__failed">
                {{ t('plugins.repositories.summaryFailed', { count: failedCount }) }}
              </span>
            </p>
            <BaseButton
              variant="secondary"
              :loading="refreshingAll"
              :disabled="refreshingAll || hasAnyRefreshing"
              data-test="repository-refresh-all"
              @click="refreshAll"
            >
              <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
              <span>{{ refreshingAll ? t('plugins.repositories.refreshingAll') : t('plugins.repositories.refreshAll') }}</span>
            </BaseButton>
          </template>
        </FilterToolbar>

        <div v-else class="repository-catalog-bar" data-test="repository-catalog-bar">
          <p class="repository-catalog-bar__summary">
            <span>{{ t('plugins.repositories.summaryCount', { count: sources.length }) }}</span>
            <span v-if="failedCount > 0" class="repository-catalog-bar__failed">
              {{ t('plugins.repositories.summaryFailed', { count: failedCount }) }}
            </span>
          </p>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="refreshingAll"
            :disabled="refreshingAll || hasAnyRefreshing"
            data-test="repository-refresh-all"
            @click="refreshAll"
          >
            {{ refreshingAll ? t('plugins.repositories.refreshingAll') : t('plugins.repositories.refreshAll') }}
          </BaseButton>
        </div>

        <EmptyState
          v-if="!visibleSources.length"
          illustration="search"
          compact
          :title="t('plugins.repositories.searchEmptyTitle')"
          :description="t('plugins.repositories.searchEmptyDesc')"
          data-test="repository-search-empty"
        >
          <template #action>
            <BaseButton variant="secondary" size="sm" @click="searchQuery = ''">{{ t('plugins.common.clearSearch') }}</BaseButton>
          </template>
        </EmptyState>

        <ResourceList
          v-else
          class="repository-catalog"
          :class="{ 'repository-catalog--modal': mode === 'modal' }"
          :flush="mode === 'modal'"
          :aria-label="t('plugins.repositories.catalogAria')"
        >
          <ResourceRow
            v-for="source in visibleSources"
            :key="source.id"
            class="repository-card"
            clickable
            tabindex="-1"
            :data-status="statusBadgeTone(source)"
            @open="openSource(source)"
          >
            <template #leading>
              <span class="i-ph-git-branch" aria-hidden="true"></span>
            </template>
            <template #title>
              <button
                type="button"
                class="repository-card__name"
                :title="sourceDisplayName(source)"
                @click="openSource(source)"
              >{{ sourceDisplayName(source) }}</button>
            </template>
            <template #badges>
              <BaseBadge :tone="statusBadgeTone(source)" size="sm" dot>{{ statusOf(source).label }}</BaseBadge>
            </template>
            <template #subtitle>
              <span class="repository-card__url" :title="source.url">{{ source.url }}</span>
              <span
                v-if="source.last_error"
                class="repository-card__error"
                :title="source.last_error"
                data-test="repository-card-error"
              >
                {{ t('plugins.repositories.refreshFailedPrefix', { error: source.last_error }) }}
              </span>
            </template>
            <template #meta>
              <BaseBadge tone="neutral" size="sm">{{ purposeLabel(source.purpose) }}</BaseBadge>
              <span v-if="source.ref_name" class="repository-card__ref">
                {{ source.ref_kind === 'tag' ? t('plugins.repositories.refTag') : t('plugins.repositories.refBranch') }} · {{ source.ref_name }}
              </span>
              <span
                v-if="source.last_completed_at"
                class="repository-card__updated"
                data-test="repository-card-updated"
              >
                {{ t('plugins.repositories.updatedAtPrefix', { time: formatShortDate(source.last_completed_at) }) }}
              </span>
              <span class="repository-card__risk">
                <BaseBadge :tone="isOfficial(source) ? 'success' : 'warning'" size="sm">
                  {{ sourceKindLabel(source) }}
                </BaseBadge>
                <span v-if="rowRiskLabel(source)" class="repository-card__risk-label">{{ rowRiskLabel(source) }}</span>
              </span>
            </template>
            <template #actions>
              <BaseButton
                variant="ghost"
                size="sm"
                class="repository-card__refresh"
                :loading="isRefreshing(source.id)"
                :disabled="isRefreshing(source.id) || refreshingAll"
                :data-test="`repository-card-refresh-${source.id}`"
                :aria-label="t('plugins.repositories.refreshCardAria', { name: sourceDisplayName(source) })"
                @click.stop="refreshOne(source)"
              >
                {{ isRefreshing(source.id) ? t('plugins.common.refreshing') : t('plugins.common.refresh') }}
              </BaseButton>
            </template>
          </ResourceRow>
        </ResourceList>
      </template>

      <BaseModal
        v-if="mode === 'page'"
        :model-value="inspectVisible && !!selectedSource"
        :title="selectedSource ? sourceDisplayName(selectedSource) : t('plugins.repositories.fallbackSourceTitle')"
        :subtitle="selectedSource ? selectedSource.url : ''"
        size="md"
        show-footer
        @update:model-value="onInspectModalUpdate"
      >
        <div v-if="selectedSource" class="repository-detail" data-test="repository-source-inspect">
          <div class="repository-detail__header">
            <div class="repository-detail__eyebrow">
              <BaseBadge tone="neutral" size="sm">{{ purposeLabel(selectedSource.purpose) }}</BaseBadge>
              <span :class="['repository-risk', { 'repository-risk--official': isOfficial(selectedSource) }]">
                {{ sourceKindLabel(selectedSource) }}<template v-if="detailRiskSuffix(selectedSource)"> · {{ detailRiskSuffix(selectedSource) }}</template>
              </span>
              <BaseButton
                v-if="selectedSource.url"
                variant="ghost"
                size="sm"
                class="repository-detail__copy"
                data-test="repository-copy-url"
                @click="copySourceUrl(selectedSource)"
              >
                <span :class="copiedUrl ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
                <span>{{ copiedUrl ? t('plugins.common.copied') : t('plugins.repositories.copyUrl') }}</span>
              </BaseButton>
            </div>
          </div>

          <p v-if="selectedSource.last_error" class="repository-alert repository-alert--error">
            {{ t('plugins.repositories.lastRefreshFailedPrefix', { error: selectedSource.last_error }) }}
          </p>

          <dl class="repository-detail__facts">
            <div>
              <dt>{{ t('plugins.repositories.currentState') }}</dt>
              <dd>
                <span :class="['repository-state', `repository-state--${statusOf(selectedSource).tone}`]">
                  {{ statusOf(selectedSource).label }}
                </span>
              </dd>
            </div>
            <div v-for="fact in selectedSummaryFacts" :key="fact.label">
              <dt>{{ fact.label }}</dt>
              <dd>{{ fact.value }}</dd>
            </div>
          </dl>

          <details class="repository-technical">
            <summary>{{ t('plugins.repositories.technicalDetails') }}</summary>
            <dl class="repository-detail__facts">
              <div
                v-for="fact in selectedTechnicalFacts"
                :key="fact.label"
                :class="{ 'repository-detail__fact-wide': fact.wide }"
              >
                <dt>{{ fact.label }}</dt>
                <dd>
                  <code v-if="fact.code">{{ fact.value }}</code>
                  <template v-else>{{ fact.value }}</template>
                </dd>
              </div>
            </dl>
          </details>

          <p class="repository-detail__notice">
            {{ t('plugins.repositories.deleteNoticePage') }}
            <RouterLink to="/plugins">{{ t('plugins.repositories.goInstalledLink') }}</RouterLink>
          </p>
        </div>
        <template #footer>
          <BaseButton variant="ghost" size="sm" @click="closeInspect">{{ t('plugins.common.close') }}</BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="refreshingSelected"
            :disabled="refreshingSelected || refreshingAll"
            @click="refreshSelected"
          >
            {{ refreshingSelected ? t('plugins.common.refreshing') : t('plugins.repositories.refreshNow') }}
          </BaseButton>
          <BaseButton
            v-if="selectedSource && !isOfficial(selectedSource)"
            variant="ghost"
            size="sm"
            @click="openEdit"
          >
            {{ t('plugins.common.edit') }}
          </BaseButton>
          <BaseButton
            v-if="selectedSource && !isOfficial(selectedSource)"
            variant="danger-soft"
            size="sm"
            @click="openDeleteConfirm"
          >
            {{ t('plugins.repositories.deleteSource') }}
          </BaseButton>
        </template>
      </BaseModal>
    </template>

    <RepositorySourceForm
      v-if="showForm"
      :model-value="showForm"
      :source="editingSource"
      :saving="saving"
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
      @confirm="removeSelected"
      @cancel="confirmingDelete = false"
    />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch, watchEffect } from 'vue'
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
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import { repositorySourceStatus, repositoryStatusBadgeTone } from '../../utils/pluginSourceStatus'
import { repositoryRowRiskLabel } from '../../utils/pluginPresentation.js'
import { formatPanelDateTime } from '../../utils/panelDateTime.js'
import { copyText } from '../../utils/clipboard.js'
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
const refreshingMap = reactive({})
const loadError = ref('')
const showForm = ref(false)
const editingSource = ref(null)
const confirmingDelete = ref(false)
const inspectVisible = ref(false)
const copiedUrl = ref(false)

let loadToken = 0
let copiedUrlTimer = 0

const selectedSource = computed(() => sources.value.find((source) => source.id === selectedId.value) || null)
const hasAnyRefreshing = computed(() => Object.values(refreshingMap).some(Boolean))
const refreshingSelected = computed(() => Boolean(selectedSource.value?.id && refreshingMap[selectedSource.value.id]))
const failedCount = computed(() => sources.value.filter((source) => Boolean(source?.last_error)).length)
const searchQuery = ref('')
const visibleSources = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  if (!needle) return sources.value
  return sources.value.filter((source) => [
    sourceDisplayName(source),
    source?.id,
    source?.url,
    source?.ref_name
  ].join(' ').toLowerCase().includes(needle))
})

const selectedSummaryFacts = computed(() => {
  const source = selectedSource.value
  if (!source) return []
  return [
    { label: t('plugins.repositories.lastCompleted'), value: formatDate(source.last_completed_at) },
    { label: t('plugins.repositories.purpose'), value: purposeLabel(source.purpose) },
    { label: t('plugins.repositories.gitCredential'), value: source.credential_configured ? t('plugins.repositories.configured') : t('plugins.repositories.notConfigured') }
  ]
})

const selectedTechnicalFacts = computed(() => {
  const source = selectedSource.value
  if (!source) return []
  return [
    { label: t('plugins.repositories.configRef'), value: `${source.ref_kind === 'tag' ? t('plugins.repositories.refTag') : t('plugins.repositories.refBranch')} / ${source.ref_name}` },
    { label: t('plugins.repositories.configRevision'), value: source.config_revision || 0 },
    { label: t('plugins.repositories.resolvedOid'), value: source.current_resolved_oid || t('plugins.repositories.notResolved'), wide: true, code: true },
    { label: t('plugins.repositories.currentSnapshot'), value: source.current_snapshot || '—' },
    { label: t('plugins.repositories.signerIdentity'), value: source.signer_key_id || t('plugins.repositories.notConfigured') },
    { label: t('plugins.repositories.signerFingerprint'), value: source.signer_fingerprint || '—', wide: true, code: true },
    { label: t('plugins.repositories.refreshInterval'), value: formatInterval(source.refresh_interval_ns) }
  ]
})

watchEffect(() => {
  emit('state-change', {
    inspectVisible: inspectVisible.value,
    selectedSource: selectedSource.value,
    refreshingSelected: refreshingSelected.value,
    refreshingAll: refreshingAll.value,
    hasSources: sources.value.length > 0
  })
})

watch(() => props.active, (isActive) => {
  if (isActive) {
    loadSources()
  } else {
    resetTransientState()
  }
}, { immediate: true })

onBeforeUnmount(() => {
  loadToken += 1
  if (copiedUrlTimer) window.clearTimeout(copiedUrlTimer)
})

function resetTransientState() {
  loadToken += 1
  selectedId.value = ''
  inspectVisible.value = false
  showForm.value = false
  editingSource.value = null
  confirmingDelete.value = false
  loadError.value = ''
  loading.value = false
}

async function loadSources(preferredId = selectedId.value, { silent = false } = {}) {
  const token = ++loadToken
  if (!silent) {
    loading.value = true
    loadError.value = ''
  }
  try {
    const nextSources = await fetchRepositorySources()
    if (token !== loadToken) return
    sources.value = nextSources
    loadError.value = ''
    const keep = sources.value.some((source) => source.id === preferredId) ? preferredId : ''
    selectedId.value = keep
    if (!keep) inspectVisible.value = false
  } catch (cause) {
    if (token !== loadToken) return
    if (props.allowPreview) {
      applyPreviewSources()
      loadError.value = ''
    } else if (!silent || !sources.value.length) {
      sources.value = []
      loadError.value = sanitizePluginText(cause?.message || t('plugins.repositories.loadFailed'))
    }
  } finally {
    if (token === loadToken && !silent) {
      loading.value = false
    }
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
  return Boolean(id && refreshingMap[id])
}

function openSource(source) {
  if (!source?.id) return
  selectedId.value = source.id
  inspectVisible.value = true
}

function closeInspect() {
  inspectVisible.value = false
  if (props.mode === 'modal') {
    selectedId.value = ''
  }
}

function onInspectModalUpdate(open) {
  inspectVisible.value = open
}

function openCreate() {
  editingSource.value = null
  showForm.value = true
}

function openEdit() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  editingSource.value = selectedSource.value
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editingSource.value = null
}

function openDeleteConfirm() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  confirmingDelete.value = true
}

async function saveSource(payload) {
  saving.value = true
  try {
    const updating = Boolean(editingSource.value)
    const source = updating
      ? await updateRepositorySource(editingSource.value.id, { ...payload, config_revision: editingSource.value.config_revision })
      : await createRepositorySource(payload)
    closeForm()
    await loadSources(source?.id, { silent: sources.value.length > 0 })
    if (props.mode === 'modal' && source?.id) {
      selectedId.value = source.id
      inspectVisible.value = true
    }
    messageStore.success(updating ? t('plugins.repositories.toast.updated') : t('plugins.repositories.toast.created'))
    emit('updated')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || t('plugins.repositories.toast.saveFailed')))
  } finally {
    saving.value = false
  }
}

async function refreshOne(source) {
  const id = String(source?.id || '').trim()
  if (!id || refreshingMap[id] || refreshingAll.value) return
  refreshingMap[id] = true
  try {
    await refreshRepositorySource(id)
    await loadSources(selectedId.value, { silent: true })
    messageStore.success(t('plugins.repositories.toast.refreshed'))
    emit('updated')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || t('plugins.repositories.toast.refreshFailed')))
  } finally {
    delete refreshingMap[id]
  }
}

async function refreshSelected() {
  if (!selectedSource.value) return
  await refreshOne(selectedSource.value)
}

async function refreshAll() {
  if (refreshingAll.value || hasAnyRefreshing.value || !sources.value.length) return
  const targets = [...sources.value]
  refreshingAll.value = true
  for (const source of targets) {
    if (source?.id) refreshingMap[source.id] = true
  }
  try {
    const results = await Promise.allSettled(
      targets.map((source) => refreshRepositorySource(source.id))
    )
    const failed = results.filter((item) => item.status === 'rejected')
    const succeededCount = results.length - failed.length
    await loadSources(selectedId.value, { silent: true })
    if (failed.length === 0) {
      messageStore.success(t('plugins.repositories.toast.refreshedAll'))
    } else if (succeededCount > 0) {
      messageStore.warning(t('plugins.repositories.toast.refreshedPartial', { succeeded: succeededCount, failed: failed.length }))
    } else {
      const firstError = sanitizePluginText(failed[0]?.reason?.message || t('plugins.repositories.toast.refreshFailed'))
      messageStore.error(firstError)
    }
    emit('updated')
  } finally {
    for (const source of targets) {
      if (source?.id) delete refreshingMap[source.id]
    }
    refreshingAll.value = false
  }
}

async function removeSelected() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  const id = selectedSource.value.id
  saving.value = true
  try {
    await deleteRepositorySource(id)
    confirmingDelete.value = false
    selectedId.value = ''
    inspectVisible.value = false
    await loadSources('', { silent: false })
    messageStore.success(t('plugins.repositories.toast.deleted'))
    emit('updated')
  } catch (cause) {
    confirmingDelete.value = false
    messageStore.error(sanitizePluginText(cause?.message || t('plugins.repositories.toast.deleteFailed')))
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

function statusBadgeTone(source) {
  return repositoryStatusBadgeTone(statusOf(source))
}

function formatInterval(value) {
  const nanoseconds = Number(value) || 0
  if (nanoseconds <= 0) return t('plugins.repositories.manualOnly')
  const minutes = nanoseconds / 60_000_000_000
  if (minutes >= 60 && Number.isInteger(minutes / 60)) {
    return t('plugins.repositories.hoursUnit', { count: minutes / 60 })
  }
  if (Number.isInteger(minutes)) {
    return t('plugins.repositories.minutesUnit', { count: minutes })
  }
  return `${nanoseconds} ns`
}

function formatDate(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}

function formatShortDate(value) {
  return formatPanelDateTime(value, formatDate(value))
}

function rowRiskLabel(source) {
  return repositoryRowRiskLabel(source, t)
}

function detailRiskSuffix(source) {
  return String(source?.risk_label || '').trim() || t('plugins.common.riskUnlabeled')
}

async function copySourceUrl(source) {
  const url = String(source?.url || '').trim()
  if (!url) return
  const result = await copyText(url)
  if (result.ok) {
    copiedUrl.value = true
    if (copiedUrlTimer) window.clearTimeout(copiedUrlTimer)
    copiedUrlTimer = window.setTimeout(() => { copiedUrl.value = false }, 2000)
    messageStore.success(t('plugins.repositories.urlCopied'))
  } else {
    messageStore.error(result.error || t('plugins.common.copyFailed'))
  }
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
  min-width: 0;
  display: grid;
  gap: var(--space-4);
}

.repository-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.repository-catalog-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.repository-toolbar :deep(.filter-toolbar__tools) {
  gap: var(--space-3);
}

.repository-catalog-bar__summary {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.repository-catalog-bar__failed {
  color: var(--color-danger-text, var(--color-danger));
  font-weight: var(--font-medium);
}

.repository-catalog--modal {
  border-radius: var(--radius-lg);
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
}

.repository-card__name {
  min-width: 0;
  max-width: 100%;
  padding: 0;
  overflow: hidden;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.repository-card__name:hover {
  color: var(--color-primary);
}

.repository-card__name:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.repository-card__url {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.repository-card__error {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-danger-text, var(--color-danger));
  font-size: var(--text-xs);
}

.repository-card__ref,
.repository-card__updated {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.repository-card__risk {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.repository-card__risk-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.repository-card__refresh {
  flex-shrink: 0;
}

@media (max-width: 640px) {
  .repository-catalog-bar__summary {
    flex-basis: 100%;
  }

  .repository-card__error {
    white-space: normal;
  }
}

.repository-detail { min-width: 0; }
.repository-detail__header { padding-bottom: var(--space-3); border-bottom: 1px solid var(--color-border-subtle); }
.repository-detail__eyebrow { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); color: var(--color-text-muted); font-size: var(--text-xs); }
.repository-detail__copy { margin-left: auto; }
.repository-risk { padding: 2px 8px; border-radius: var(--radius-full); background: var(--color-warning-subtle); color: var(--color-warning); font-weight: var(--font-medium); }
.repository-risk--official { background: var(--color-success-subtle); color: var(--color-success); }

.repository-detail__facts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: var(--space-3) 0 0; }
.repository-detail__facts > div { min-width: 0; padding: 0.45rem 0; border-bottom: 1px solid var(--color-border-subtle); }
.repository-detail__facts > div:nth-child(odd):not(.repository-detail__fact-wide) { padding-right: var(--space-5); }
.repository-detail__facts dt { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.repository-detail__facts dd { margin: 2px 0 0; color: var(--color-text-primary); font-size: var(--text-sm); overflow-wrap: anywhere; }
.repository-detail__facts code { font-size: var(--text-xs); }
.repository-detail__fact-wide { grid-column: 1 / -1; }
.repository-state { color: var(--color-text-secondary); }
.repository-state--current { color: var(--color-success); }
.repository-state--error { color: var(--color-danger); }
.repository-state--pending { color: var(--color-warning); }
.repository-technical { margin-top: var(--space-3); }
.repository-technical summary { cursor: pointer; color: var(--color-text-secondary); font-size: var(--text-sm); }
.repository-detail__notice { margin: var(--space-3) 0 0; color: var(--color-text-muted); font-size: var(--text-xs); }
.repository-detail__notice a { color: var(--color-primary); text-decoration: none; }
.repository-detail__notice a:hover { text-decoration: underline; }

.repository-alert { display: flex; gap: var(--space-2); margin: var(--space-3) 0 0; padding: var(--space-3); border-radius: var(--radius-md); font-size: var(--text-sm); }
.repository-alert--error { background: var(--color-danger-subtle); color: var(--color-danger-text, var(--color-danger)); }

@media (max-width: 760px) {
  .repository-detail__facts { grid-template-columns: 1fr; }
  .repository-detail__fact-wide { grid-column: auto; }
  .repository-detail__facts > div:nth-child(odd):not(.repository-detail__fact-wide) { padding-right: 0; }
}
</style>

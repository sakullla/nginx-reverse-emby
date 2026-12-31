<template>
  <div v-if="canAdmin" class="pki-page">
    <CertificateCenterChrome
      domain="internal"
      :title="t('infra.certCenter.eyebrow')"
    >
      <template #actions>
        <PkiStatusBadge
          v-if="hasLoadedOnce && !healthy"
          data-test="pki-health"
          :status="overview.pki_domain_id ? overview.runtime_status : 'warning'"
          :label="overview.pki_domain_id ? runtimeStatusLabel(overview.runtime_status) : t('infra.pki.statTrustNotInit')"
        />
        <BaseButton
          variant="ghost"
          :disabled="loading || eventLoading"
          :aria-label="t('infra.common.refresh')"
          :title="t('infra.common.refresh')"
          :loading="loading"
          @click="loadAll"
        >
          <span v-if="!loading" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
    </CertificateCenterChrome>

    <SkeletonList
      v-if="loading && !hasLoadedOnce"
      variant="rows"
      :count="3"
      :label="t('infra.pki.loadingLabel')"
      data-test="pki-loading-skeleton"
    />

    <ErrorState
      v-else-if="pageError && !hasLoadedOnce"
      :title="t('infra.pki.errorTitle')"
      :message="pageError"
      :retrying="loading"
      data-test="pki-error-state"
      @retry="loadAll"
    />

    <template v-else>
      <ErrorState
        v-if="pageError"
        compact
        :title="t('infra.pki.errorTitle')"
        :message="pageError"
        :retrying="loading"
        data-test="pki-error-state"
        @retry="loadAll"
      />

      <BaseCallout
        v-if="overview.recovery_blocker"
        tone="danger"
        :title="overview.recovery_blocker.message"
        live
      >
        <p>{{ overview.recovery_blocker.recovery_hint }}</p>
      </BaseCallout>

      <BaseCallout
        v-if="overview.upgrade_state === 'migration_required'"
        data-test="automatic-activation-notice"
        tone="info"
        :title="t('infra.pki.migrationWaitingTitle')"
        live
      >
        <p>{{ t('infra.pki.migrationWaitingBody') }}</p>
      </BaseCallout>

      <BaseTabs
        ref="sectionTabs"
        :model-value="activeTab"
        :tabs="tabs"
        :aria-label="t('infra.pki.title')"
        page-navigation
        @update:model-value="changeTab"
      />

      <section
        :id="'tab-panel-' + activeTab"
        role="tabpanel"
        :aria-label="activeLabel"
        class="pki-content"
      >
        <template v-if="activeTab === 'identities'">
          <button
            v-if="migrationAttention"
            type="button"
            class="pki-attention-link"
            data-test="migration-attention"
            @click="changeTab('trust')"
          >
            <span class="i-ph-warning-circle" aria-hidden="true"></span>
            {{ migrationAttention }}
            <span>{{ t('infra.pki.migrationAttention') }}</span>
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </button>
          <BaseCallout
            v-if="alertFeed.failed.value"
            compact
            inline-actions
            tone="warning"
            :title="t('infra.pki.alertsUnavailable')"
            data-test="pki-alert-error"
          >
            <template #actions>
              <BaseButton size="sm" variant="secondary" :loading="alertFeed.loading.value" @click="alertFeed.load">
                {{ t('common.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>
          <PkiAttentionPanel
            :alerts="pagedAlerts"
            :alert-page="alertPage"
            :alert-total="sortedAlerts.length"
            :operations="pagedOperations"
            :operation-page="operationPage"
            :operation-total="sortedOperations.length"
            :operation-errors="operationErrors"
            :page-size="PKI_PAGE_SIZE"
            :alert-field="alertField"
            :alert-level-label="alertLevelLabel"
            :alert-kind-label="alertKindLabel"
            :operation-label="operationLabel"
            :operation-target-label="operationTargetLabel"
            :operation-state-label="operationStateLabel"
            :phase-label="phaseLabel"
            :reason-label="reasonLabel"
            :format-date="formatDate"
            @inspect="inspectIdentity"
            @trust="changeTab('trust')"
            @refresh-operation="refreshOperation"
            @forget-operation="forgetOperation"
            @update:alert-page="alertPage = $event"
            @update:operation-page="operationPage = $event"
          />

          <PkiIdentityFilters
            v-if="identities.length"
            v-model="identityGroup"
            :counts="identityCounts"
          />
          <PkiIdentityPanel
            v-model:sort="identitySort"
            :filtered="identityGroup !== 'all'"
            :inspected-ids="filteredIdentityIds"
            :identities="pagedIdentityRows"
            :inspected="inspectedIdentity"
            @inspect="inspectIdentity"
            @history="viewIdentityHistory"
            :query="identityQuery"
            :page="identityPage"
            :page-size="PKI_PAGE_SIZE"
            :total="filteredIdentityRows.length"
            :purpose-label="purposeLabel"
            :format-date="formatDate"
            @force-rotate="openIdentityAction('force-rotate', $event)"
            @revoke="openIdentityAction('revoke', $event)"
            @update:page="identityPage = $event"
            @update:query="onIdentityQuery"
            @clear="clearIdentityFilters"
          />
        </template>

        <div v-show="activeTab === 'trust'" class="pki-trust">
          <PkiAutomaticMigration
            ref="migrationRef"
            :agent-display-name="agentDisplayName"
            :identities="identityRows"
            @attention="migrationAttention = $event"
          />
          <BaseCallout
            v-if="authorityFeed.failed.value"
            compact
            inline-actions
            tone="warning"
            :title="t('infra.pki.rootsUnavailable')"
            data-test="pki-root-error"
          >
            <template #actions>
              <BaseButton size="sm" variant="secondary" :loading="authorityFeed.loading.value" @click="authorityFeed.load">
                {{ t('common.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>
          <PkiAuthorityPanel
            v-if="activeTab === 'trust' && !authorityFeed.failed.value"
            :authorities="recentAuthorities"
            :authority-status-label="authorityStatusLabel"
            :format-date="formatDate"
            @rotate-ca="openDomainAction('rotate-ca')"
            @emergency-ca="openDomainAction('emergency-ca')"
          >
            <PkiHealthOverview
              :overview="overview"
              :identity-count="identities.length"
              :certificate-count="certificates.length"
            />
          </PkiAuthorityPanel>
        </div>

        <div v-if="activeTab === 'backup'" class="pki-backup">
          <PkiBackupPanel
            ref="backupPanelRef"
            :busy="backupBusy"
            :message="backupMessage"
            :message-kind="backupMessageKind"
            @clear-message="backupMessage = ''"
            :export-passphrase="exportPassphrase"
            :export-passphrase-confirm="exportPassphraseConfirm"
            :import-passphrase="importPassphrase"
            :import-reason="importReason"
            :has-archive="Boolean(exportArchive)"
            :archive-size="exportArchive?.size"
            :trust-domain="overview.pki_domain_id"
            :identities="identityRows"
            @discard="discardArchive"
            @export="exportBackup"
            @import="importBackup"
            @download="downloadArchive"
            @select-file="selectImportFile"
            @update:export-passphrase="exportPassphrase = $event"
            @update:export-passphrase-confirm="exportPassphraseConfirm = $event"
            @update:import-passphrase="importPassphrase = $event"
            @update:import-reason="importReason = $event"
          />
          <PkiBackupContext :overview="overview" :identities="identities.length" @trust="changeTab('trust')" />
        </div>

        <PkiAuditPanel
          v-if="activeTab === 'audit'"
          :events="pagedEvents"
          v-model:failed-only="failedOnly"
          :failed-count="failedEvents.length"
          :matching-count="matchingEvents.length"
          @inspect="inspectEventIdentity"
          :choices="eventChoices"
          :filters="eventFilters"
          :page="eventPage"
          :page-size="PKI_PAGE_SIZE"
          :total="filteredEvents.length"
          :query="eventQuery"
          @update:query="eventQuery = $event"
          :format-date="formatDate"
          :event-type-label="eventTypeLabel"
          :event-result-label="eventResultLabel"
          :source-label="sourceLabel"
          :reason-label="reasonLabel"
          :loading="eventLoading"
          :identities="identityRows"
          :error="eventError"
          @search="loadEvents"
          @update:page="eventPage = $event"
          @update:filters="applyEventFilters"
        />
      </section>
    </template>

    <BaseModal
      :model-value="Boolean(pendingAction)"
      :title="pendingAction?.label || t('infra.pki.actionDialogTitleFallback')"
      :subtitle="pendingAction ? t('infra.pki.actionDialogSubtitle', { target: pendingAction.targetLabel }) : ''"
      data-test="action-dialog"
      :close-on-click-modal="!actionBusy"
      fit-content-on-mobile
      :prevent-close="actionBusy"
      show-footer
      @update:model-value="onActionModalChange"
    >
      <form class="pki-dialog-form" novalidate @submit.prevent="submitAction">
        <div v-if="pendingAction" class="pki-impact" :class="{ 'is-urgent': ['emergency-ca', 'revoke'].includes(pendingAction.kind) }">
          <span class="i-ph-warning-circle-duotone" aria-hidden="true"></span>
          <div>
            <strong v-if="pendingAction.targetID === 'domain'">
              {{ t('infra.pki.actionAffects', { count: overview.identity_count ?? identities.length }) }}
            </strong>
            <p>{{ t('infra.pki.' + pendingAction.impact) }}</p>
            <PkiImpactScope :identities="pendingAction.targetID === 'domain' ? identityRows : pendingAction.scope" />
          </div>
        </div>
        <div class="pki-field">
          <label for="pki-action-reason" class="pki-field__label">{{ t('infra.pki.actionDialogReasonLabel') }}</label>
          <textarea
            id="pki-action-reason"
            ref="reasonField"
            v-model="actionReason"
            data-test="action-reason"
            class="pki-field__control pki-field__control--textarea"
            :class="{ 'pki-field__control--error': Boolean(actionReasonError) }"
            :disabled="actionBusy"
            :aria-invalid="actionReasonError ? 'true' : undefined"
            :aria-describedby="actionReasonError ? 'pki-action-reason-error' : undefined"
            required
            :placeholder="t('infra.pki.actionDialogReasonPlaceholder')"
            @input="onActionReasonInput"
            @blur="checkReason"
          ></textarea>
          <FieldError v-if="actionReasonError" id="pki-action-reason-error" data-test="action-reason-error">
            {{ actionReasonError }}
          </FieldError>
        </div>
        <div class="pki-field">
          <label for="pki-action-confirmation" class="pki-field__label">{{ t('infra.pki.actionDialogConfirmLabel') }}</label>
          <strong id="pki-confirm-text" class="mono pki-confirm-text">{{ pendingAction?.confirmText }}</strong>
          <input
            id="pki-action-confirmation"
            ref="confirmationField"
            v-model="actionConfirmation"
            data-test="action-confirmation"
            class="pki-field__control mono"
            :disabled="actionBusy"
            autocomplete="off"
            required
            autocapitalize="none"
            spellcheck="false"
            :aria-invalid="confirmationMismatch || undefined"
            :aria-describedby="confirmationMismatch ? 'pki-confirm-text pki-confirm-error' : 'pki-confirm-text'"
            :class="{ 'pki-field__control--error': confirmationMismatch }"
            @blur="confirmationTouched = true"
            @input="actionError = ''"
          >
          <FieldError v-if="confirmationMismatch" id="pki-confirm-error">{{ t('infra.pki.confirmMismatch') }}</FieldError>
          <span v-else-if="confirmationMatched" class="pki-matched" role="status">
            <span class="i-ph-check-circle-bold" aria-hidden="true"></span>
            {{ t('infra.pki.confirmMatched') }}
          </span>
        </div>
        <FieldError v-if="actionError" data-test="pki-action-error">{{ actionError }}</FieldError>
      </form>
      <template #footer>
        <BaseButton variant="secondary" :disabled="actionBusy" @click="closeAction">{{ t('infra.common.cancel') }}</BaseButton>
        <BaseButton
          variant="danger"
          data-test="action-submit"
          :loading="actionBusy"
          :disabled="actionBusy || !canSubmitAction"
          @click="submitAction"
        >
          {{ actionBusy ? t('infra.pki.actionDialogSubmitting') : pendingAction?.submitLabel }}
        </BaseButton>
      </template>
    </BaseModal>
  </div>
  <div v-else class="pki-page">
    <CertificateCenterChrome domain="internal" :title="t('infra.certCenter.eyebrow')" />
    <p role="alert">{{ t('infra.impact.accessLost') }}</p>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useResourceAccess, useResourceResult } from '../context/resourceAccess.js'
import { serviceReadBlocked } from '../api/serviceModel.js'
import { useRoute, useRouter } from 'vue-router'
import { useIntervalFn } from '@vueuse/core'
import { certExpiryInfo } from '../utils/certExpiry.js'
import { formatPanelDateTime } from '../utils/panelDateTime.js'
import { usePkiSection } from '../components/pki/usePkiSection.js'
import PkiIdentityFilters from '../components/pki/PkiIdentityFilters.vue'
import BaseTabs from '../components/base/BaseTabs.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ErrorState from '../components/base/ErrorState.vue'
import FieldError from '../components/base/FieldError.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import CertificateCenterChrome from '../components/certs/CertificateCenterChrome.vue'
import { useI18n } from '../i18n'
import PkiAttentionPanel from '../components/pki/PkiAttentionPanel.vue'
import PkiAuditPanel from '../components/pki/PkiAuditPanel.vue'
import PkiAuthorityPanel from '../components/pki/PkiAuthorityPanel.vue'
import PkiImpactScope from '../components/pki/PkiImpactScope.vue'
import PkiAutomaticMigration from '../components/pki/PkiAutomaticMigration.vue'
import PkiBackupContext from '../components/pki/PkiBackupContext.vue'
import PkiBackupPanel from '../components/pki/PkiBackupPanel.vue'
import PkiHealthOverview from '../components/pki/PkiHealthOverview.vue'
import PkiIdentityPanel from '../components/pki/PkiIdentityPanel.vue'
import PkiStatusBadge from '../components/pki/PkiStatusBadge.vue'
import {
  PKI_CONFIRMATION_ACTION,
  emergencyRotatePkiAuthority,
  exportProtectedPki,
  fetchPkiAlerts,
  fetchPkiAuthorities,
  fetchPkiCertificates,
  fetchPkiEvents,
  fetchPkiIdentities,
  fetchPkiOverview,
  forceRotatePkiIdentity,
  importProtectedPki,
  issuePkiConfirmation,
  protectedArchiveBlob,
  revokePkiIdentity,
  rotatePkiAuthority
} from '../api/pki'
import { useAgentOptionsByIds } from '../hooks/useAgentOptions'
import { recordPkiOperation, resetPkiOperationMemory, usePkiOperations } from '../hooks/usePkiOperations'
import { messageStore } from '../stores/messages'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { canAdmin, canRead } = useResourceAccess()
const loading = ref(true)
const hasLoadedOnce = ref(false)
const pageError = ref('')
const isMockPreview = computed(() => route?.query?.preview === '1')
const PKI_PAGE_SIZE = 5
const overview = ref({})
const healthy = computed(() => Boolean(overview.value.pki_domain_id) && overview.value.runtime_status === 'healthy')
const authorityFeed = usePkiSection(fetchPkiAuthorities)
const authorities = authorityFeed.items
const identities = ref([])
const certificates = ref([])
const alertFeed = usePkiSection(fetchPkiAlerts)
const alerts = alertFeed.items
const events = ref([])
const mockAgents = ref([])
const eventFilters = reactive({ type: '', identity_id: '', source: '', result: '' })
const operationPage = ref(1)
const alertPage = ref(1)
const identityPage = ref(1)
const identityQuery = ref('')
const identityGroup = ref('all')
const identitySort = ref('priority')
const now = ref(Date.now())
useIntervalFn(() => { now.value = Date.now() }, 60000)
const eventChoices = reactive({ type: [], source: [], result: [] })
const eventPage = ref(1)
const eventQuery = ref('')
const failedOnly = ref(false)
const backupPanelRef = ref(null)
const migrationRef = ref(null)
const migrationAttention = ref('')
const selectedId = ref('')
const eventLoading = ref(false)
const eventError = ref('')
const tabs = computed(() => [
  { id: 'identities', label: t('infra.pki.tabIdentity'), shortLabel: t('infra.pki.tabIdentityShort') },
  { id: 'trust', label: t('infra.pki.tabTrust'), shortLabel: t('infra.pki.tabTrustShort') },
  { id: 'backup', label: t('infra.pki.backupSectionTitle'), shortLabel: t('infra.pki.tabBackupShort') },
  { id: 'audit', label: t('infra.pki.auditSectionTitle'), shortLabel: t('infra.pki.tabAuditShort') }
].map(tab => ({ ...tab, dataTest: 'pki-tab-' + tab.id })))
const sectionTabs = ref(null)
const activeSection = computed(() => tabs.value.find(tab => tab.id === route.query.tab) || tabs.value[0])
const activeTab = computed(() => activeSection.value.id)
const activeLabel = computed(() => activeSection.value.label)
const inspectedIdentity = computed(() => selectedId.value
  ? identityRows.value.find(row => row.id === selectedId.value)
  : null
)

function changeTab(id) {
  if (id === activeTab.value) return
  return router.replace({ query: { ...route.query, tab: id === 'identities' ? undefined : id }, hash: route.hash })
}

let identityOpener = null
function inspectIdentity(id) {
  if (id && !selectedId.value) identityOpener = document.activeElement
  if (!id) identityOpener = null
  selectedId.value = id
}

async function inspectEventIdentity(id) {
  if (!identityById.value.has(id)) return
  await changeTab('identities')
  await nextTick()
  if (activeTab.value !== 'identities' || !identityById.value.has(id)) return
  const trigger = sectionTabs.value?.$el?.querySelector('[role="tab"][aria-selected="true"]')
  trigger?.focus({ preventScroll: true })
  inspectIdentity(id)
}

function viewIdentityHistory(id) {
  failedOnly.value = false
  eventQuery.value = ''
  Object.assign(eventFilters, { type: '', identity_id: id, source: '', result: '' })
  changeTab('audit')
}

watch(activeTab, (tab, previous) => {
  selectedId.value = ''
  identityOpener = null
  if (previous === 'backup') {
    backupMessage.value = ''
    exportPassphrase.value = ''
    exportPassphraseConfirm.value = ''
    importPassphrase.value = ''
    importReason.value = ''
    clearImportFile()
  }
  if (tab === 'audit' && hasLoadedOnce.value) loadEvents()
  if (tab === 'trust') migrationRef.value?.refresh()
})

// Node names for the ids PKI rows mention, resolved in one
// /agents/options?ids= lookup (never the full node list). Ids are collected
// as rows ask for names and flushed after render.
const nameLookupIds = ref([])
const pendingNameIds = new Set()
let nameFlushQueued = false
function requestAgentName(id) {
  if (!id || nameLookupIds.value.includes(id) || pendingNameIds.has(id)) return
  pendingNameIds.add(id)
  if (nameFlushQueued) return
  nameFlushQueued = true
  queueMicrotask(() => {
    nameFlushQueued = false
    const next = [...new Set([...nameLookupIds.value, ...pendingNameIds])]
    pendingNameIds.clear()
    if (next.length !== nameLookupIds.value.length) nameLookupIds.value = next
  })
}
const { data: agentNamesData } = useResourceResult(useAgentOptionsByIds(nameLookupIds), canRead)

const {
  operations,
  errors: operationErrors,
  track,
  refresh: refreshOperation,
  forget: forgetOperation,
  stopPolling
} = usePkiOperations({ refreshOnRestore: canAdmin.value })

const agents = computed(() => {
  if (mockAgents.value.length) return mockAgents.value
  return (agentNamesData.value?.items || []).map((item) => ({ ...item, is_local: item.id === 'local' }))
})

const agentNameById = computed(() => {
  const map = new Map()
  for (const agent of agents.value) {
    const id = String(agent?.id || agent?.agent_id || '').trim()
    if (!id) continue
    const name = String(agent?.name || '').trim()
    map.set(id, name || id)
    if (agent?.is_local) map.set('local', name || t('infra.pki.localAgentFallback'))
  }
  if (!map.has('local')) map.set('local', t('infra.pki.localAgentFallback'))
  return map
})

function lookupOrRaw(prefix, raw, fallback = '') {
  const key = String(raw || '').trim().toLowerCase()
  if (!key) return fallback
  const fullKey = `${prefix}.${key}`
  const translated = t(fullKey)
  return translated === fullKey ? (raw || fallback) : translated
}

function kindLabel(kind) {
  return lookupOrRaw('infra.pki.kinds', kind, '')
}

function agentDisplayName(agentID) {
  const id = String(agentID || '').trim()
  if (!id) return ''
  const name = agentNameById.value.get(id)
  if (name) return name
  requestAgentName(id)
  return id
}

function agentOwnerLabel(agentID) {
  const id = String(agentID || '').trim()
  if (!id) return ''
  const name = agentDisplayName(id)
  if (name && name !== id) return `${name} · ${id}`
  return id
}

function identityOwnerParts(identity = {}) {
  const kind = String(identity.kind || '').toLowerCase()
  if (kind === 'listener' || identity.listener_id) {
    const id = String(identity.listener_id || identity.id || '').trim()
    return {
      kind: kindLabel('listener'),
      title: id || t('infra.pki.kinds.listener'),
      subtitle: id && identity.id && id !== identity.id ? identity.id : '',
      label: [kindLabel('listener'), id].filter(Boolean).join(' · ')
    }
  }
  const agentID = String(identity.agent_id || '').trim()
  const name = agentDisplayName(agentID)
  const title = name && name !== agentID ? name : (agentID || identity.id || t('infra.pki.kinds.agent'))
  const subtitle = agentID && name && name !== agentID ? agentID : (agentID && agentID !== title ? agentID : '')
  return {
    kind: kindLabel(kind || 'agent'),
    title,
    subtitle,
    label: [kindLabel(kind || 'agent'), agentOwnerLabel(agentID)].filter(Boolean).join(' · ')
  }
}

function objectRefLabel(objectType, objectID) {
  const type = String(objectType || '').toLowerCase()
  const id = String(objectID || '').trim()
  if (!id) return kindLabel(type) || '—'

  if (type === 'agent' || id === 'local') {
    return agentDisplayName(id) || kindLabel('agent')
  }

  if (type === 'identity' || id.startsWith('identity-')) {
    const identity = identityById.value.get(id)
    if (identity) return identityOwnerParts(identity).title
  }

  if (type === 'certificate') {
    const identity = identityById.value.get(certificatesById.value.get(id)?.identity_id)
    if (identity) return identityOwnerParts(identity).title
  }

  if (type === 'listener' || id.startsWith('listener-')) {
    return id
  }

  if (type === 'authority' || type === 'ca' || id.startsWith('ca-')) {
    const authority = authorities.value.find(item => item.id === id)
    if (authority?.generation != null) {
      return t('infra.pki.trustRootGen', { generation: authority.generation })
    }
    return t('infra.pki.trustRootFallback')
  }

  if (type === 'backup' || id.startsWith('backup-')) {
    return t('infra.pki.kinds.backup')
  }

  if (id === 'domain') return t('infra.pki.entireDomain')
  return kindLabel(type) || t('infra.pki.relatedObjectFallback')
}

function field(value, snake, pascal) {
  return value?.[snake] ?? value?.[pascal] ?? ''
}

function alertField(alert, name) {
  const pascal = name.split('_').map(part => part.charAt(0).toUpperCase() + part.slice(1)).join('')
  return field(alert, name, pascal)
}

function timestamp(value) {
  const parsed = Date.parse(value || '')
  return Number.isFinite(parsed) ? parsed : 0
}

function compareText(left, right) {
  return String(left || '').localeCompare(String(right || ''))
}

function pageSlice(rows, page) {
  const start = (Math.max(1, page) - 1) * PKI_PAGE_SIZE
  return rows.slice(start, start + PKI_PAGE_SIZE)
}

function clampPage(page, total) {
  const lastPage = Math.max(1, Math.ceil(Math.max(0, total) / PKI_PAGE_SIZE))
  if (page.value > lastPage) page.value = lastPage
}

function operationStatusRank(status) {
  return ({ blocked: 0, failed: 0, running: 1, accepted: 1, cancelled: 2, succeeded: 3 })[String(status || '').toLowerCase()] ?? 2
}

function alertLevelRank(level) {
  return ({ failed_closed: 0, critical: 1, warning: 2 })[String(level || '').toLowerCase()] ?? 3
}

function authorityStatusRank(status) {
  return ({ active: 0, prepared: 1, retiring: 2, retired: 3, revoked: 4 })[String(status || '').toLowerCase()] ?? 5
}

function certificateStatusRank(identityState, certificateStatus, revoked) {
  if (revoked) return 4
  if (identityState === 'active' && certificateStatus === 'active') return 0
  if (['enrollment_required', 'pending'].includes(identityState) || ['pending', 'prepared'].includes(certificateStatus)) return 1
  if (['superseded', 'expired'].includes(certificateStatus)) return 2
  return 3
}

function formatDate(value) {
  return formatPanelDateTime(value)
}

function runtimeStatusLabel(status) {
  return lookupOrRaw('infra.pki.runtimeStatus', status, t('infra.pki.runtimeStatus.unknown'))
}

function operationStateLabel(state) {
  return lookupOrRaw('infra.pki.opState', state, '—')
}

function alertLevelLabel(level) {
  return lookupOrRaw('infra.pki.alertLevel', level, t('infra.pki.alertLevel.fallback'))
}

function alertKindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  if (!key) return t('infra.pki.alertKind.fallback')
  const fullKey = `infra.pki.alertKind.${key}`
  const translated = t(fullKey)
  return translated === fullKey ? String(kind).replace(/_/g, ' ') : translated
}

function purposeLabel(purpose) {
  return lookupOrRaw('infra.pki.purpose', purpose, '—')
}

function nextActionLabel(value) {
  const raw = String(value || '').trim()
  if (!raw || raw === '—') return t('infra.pki.nextAction.none')
  const key = raw.toLowerCase()
  if (key === 'renew at one-third lifetime') return t('infra.pki.nextAction.autoRenew')
  if (key === 'force rotate pending' || key.includes('force rotate')) return t('infra.pki.nextAction.rotating')
  if (key.startsWith('renew')) return t('infra.pki.nextAction.scheduled')
  return raw
}

function phaseLabel(value) {
  const raw = String(value || '').trim()
  if (!raw || raw === '—' || raw === 'idle') return ''
  return lookupOrRaw('infra.pki.phase', raw, raw)
}

function eventTypeLabel(type) {
  return lookupOrRaw('infra.pki.eventType', type, '—')
}

function eventResultLabel(result) {
  return lookupOrRaw('infra.pki.eventResult', result, '—')
}

function sourceLabel(source) {
  return lookupOrRaw('infra.pki.source', source, '—')
}

function reasonLabel(reason) {
  const raw = String(reason || '').trim()
  if (!raw) return ''
  const key = raw.toLowerCase()
  if (key.includes('compromised')) return t('infra.pki.reasons.compromised')
  if (key.includes('one-third')) return t('infra.pki.reasons.oneThird')
  if (key.includes('revoked certificate')) return t('infra.pki.reasons.revokedCert')
  if (key.includes('tunnel')) return t('infra.pki.reasons.tunnel')
  if (key.includes('ca generation') || key.includes('overlap')) return t('infra.pki.reasons.overlap')
  if (key.includes('manual renew')) return t('infra.pki.reasons.manualRenew')
  if (key.includes('auto enrollment')) return t('infra.pki.reasons.autoEnrollment')
  if (key.includes('scheduled')) return t('infra.pki.reasons.scheduled')
  return raw
}

function authorityStatusLabel(status) {
  return lookupOrRaw('infra.pki.authorityStatus', status, '—')
}

function operationLabel(kind) {
  return lookupOrRaw('infra.pki.opKind', kind, t('infra.pki.opKind.fallback'))
}

function operationTargetLabel(operation = {}) {
  const target = String(operation.target_id || '').trim()
  if (!target || target === 'domain') return t('infra.pki.entireDomain')
  return objectRefLabel('identity', target) || objectRefLabel('', target) || target
}

const sortedOperations = computed(() => [...operations.value].sort((left, right) => {
  const rank = operationStatusRank(left.state) - operationStatusRank(right.state)
  if (rank !== 0) return rank
  const time = timestamp(right.updated_at || right.created_at) - timestamp(left.updated_at || left.created_at)
  return time || compareText(left.id, right.id)
}))

const pagedOperations = computed(() => pageSlice(sortedOperations.value, operationPage.value))

const identityById = computed(() => new Map(identities.value.map(row => [row.id, row])))

function relatedIdentityId(type, id) {
  if (type === 'identity' && identityById.value.has(id)) return id
  if (type === 'certificate') {
    const owner = certificatesById.value.get(id)?.identity_id
    return identityById.value.has(owner) ? owner : ''
  }
  if (type === 'agent') return identities.value.find(row => row.agent_id === id)?.id || ''
  return ''
}

const sortedAlerts = computed(() => [...alerts.value].map(alert => {
  const objectType = alertField(alert, 'object_type')
  const objectID = alertField(alert, 'object_id')
  return {
    ...alert,
    relatedIdentity: relatedIdentityId(objectType, objectID),
    relatedAuthority: objectType === 'authority' || objectType === 'ca',
    object_type_label: kindLabel(objectType) || objectType || t('infra.pki.relatedObjectFallback'),
    object_label: objectRefLabel(objectType, objectID)
  }
}).sort((left, right) => {
  const rank = alertLevelRank(alertField(left, 'level')) - alertLevelRank(alertField(right, 'level'))
  if (rank !== 0) return rank
  const time = timestamp(alertField(right, 'last_seen')) - timestamp(alertField(left, 'last_seen'))
  return time || compareText(alertField(left, 'id'), alertField(right, 'id'))
}))

const pagedAlerts = computed(() => pageSlice(sortedAlerts.value, alertPage.value))

const recentAuthorities = computed(() => [...authorities.value]
  .sort((left, right) => {
    const rank = authorityStatusRank(left.status) - authorityStatusRank(right.status)
    if (rank !== 0) return rank
    const time = timestamp(right.not_before || right.not_after) - timestamp(left.not_before || left.not_after)
    if (time !== 0) return time
    const generation = Number(right.generation || 0) - Number(left.generation || 0)
    return generation || compareText(left.id, right.id)
  })
  .slice(0, PKI_PAGE_SIZE))

const sortedEvents = computed(() => [...events.value].map(event => {
  const objectType = event.object_type
  const objectID = event.object_id
  return {
    ...event,
    relatedIdentity: relatedIdentityId(objectType, objectID),
    object_type_label: kindLabel(objectType) || objectType || t('infra.pki.relatedObjectFallback'),
    object_label: objectRefLabel(objectType, objectID)
  }
}).sort((left, right) => {
  const time = timestamp(right.occurred_at) - timestamp(left.occurred_at)
  if (time !== 0) return time
  const resultRank = Number(!['failed', 'rejected'].includes(String(left.result || '').toLowerCase()))
    - Number(!['failed', 'rejected'].includes(String(right.result || '').toLowerCase()))
  return resultRank || compareText(left.id, right.id)
}))

const matchingEvents = computed(() => {
  const query = eventQuery.value.trim().toLowerCase()
  if (!query) return sortedEvents.value
  return sortedEvents.value.filter(row => [
    row.id, row.type, row.object_id, row.object_label, row.operator_id, row.source, row.result, row.reason,
    eventTypeLabel(row.type), eventResultLabel(row.result), sourceLabel(row.source), reasonLabel(row.reason)
  ].some(value => String(value || '').toLowerCase().includes(query)))
})
const failedEvents = computed(() => matchingEvents.value.filter(row =>
  ['failed', 'rejected'].includes(String(row.result || '').toLowerCase())))
const filteredEvents = computed(() => failedOnly.value ? failedEvents.value : matchingEvents.value)
const pagedEvents = computed(() => pageSlice(filteredEvents.value, eventPage.value))
watch([eventQuery, failedOnly], () => { eventPage.value = 1 })

function applyEventFilters(filters) {
  if (filters.result) failedOnly.value = false
  Object.assign(eventFilters, filters)
  loadEvents()
}

const certificatesById = computed(() => new Map(certificates.value.map(row => [row.id, row])))
const certificatesByIdentity = computed(() => {
  const grouped = new Map()
  for (const item of certificates.value) {
    if (!grouped.has(item.identity_id)) grouped.set(item.identity_id, [])
    grouped.get(item.identity_id).push(item)
  }
  for (const items of grouped.values()) {
    items.sort((left, right) => {
      const activeRank = Number(right.status === 'active') - Number(left.status === 'active')
      if (activeRank !== 0) return activeRank
      const time = timestamp(right.not_before || right.revoked_at || right.not_after)
        - timestamp(left.not_before || left.revoked_at || left.not_after)
      return time || compareText(left.id, right.id)
    })
  }
  return grouped
})

const identitiesWithAlerts = computed(() => new Set(sortedAlerts.value.map(alert => alert.relatedIdentity).filter(Boolean)))

const identityRows = computed(() => identities.value.map(identity => {
  const candidates = certificatesByIdentity.value.get(identity.id) || []
  const certificate = (identity.current_certificate_id
    ? candidates.find(item => item.id === identity.current_certificate_id)
    : candidates[0]) || {}
  const revoked = identity.state === 'revoked' || certificate.status === 'revoked' || Boolean(identity.revoked_at || certificate.revoked_at)
  const canRotate = !revoked && identity.state === 'active' && certificate.status === 'active'
  const owner = identityOwnerParts(identity)
  const expiry = certExpiryInfo(certificate.not_after, now.value)
  const rotationPhase = identity.rotation_phase || certificate.rotation_phase || ''
  const rotating = !revoked && ['renewing', 'rotating', 'overlapping'].includes(rotationPhase)
  const latestError = identity.latest_error || certificate.latest_error || identity.last_error || certificate.last_error || ''
  const hasAlert = identitiesWithAlerts.value.has(identity.id)
  const missing = Boolean(identity.current_certificate_id && !certificate.id)
  const attention = Boolean(hasAlert || (!revoked && (missing || latestError || expiry?.expired || !canRotate)))
  const revokedReason = reasonLabel(identity.revoked_reason || certificate.revoked_reason)
  return {
    id: identity.id,
    agentId: identity.agent_id,
    listenerId: identity.listener_id,
    isListener: Boolean(identity.listener_id || identity.kind === 'listener'),
    hasAlert,
    expiry,
    missing,
    attention,
    rotating,
    latestError,
    rotationPhase,
    renewDueAt: identity.renew_due_at,
    owner: owner.label || '—',
    ownerKind: owner.kind || '',
    ownerTitle: owner.title || owner.label || '—',
    ownerSubtitle: owner.subtitle || '',
    purpose: certificate.purpose || identity.purpose || identity.eku || '—',
    caGeneration: certificate.ca_generation ?? identity.ca_generation ?? '—',
    serial: certificate.serial_hex || '—',
    fingerprint: certificate.public_key_fingerprint_sha256 || certificate.fingerprint_sha256 || '—',
    notBefore: certificate.not_before,
    notAfter: certificate.not_after,
    nextAction: identity.next_action || certificate.next_action || identity.renew_due_at || '—',
    nextActionLabel: nextActionLabel(identity.next_action || certificate.next_action || ''),
    notAfterLabel: expiry ? expiry.dateLabel.slice(0, 10).replaceAll('/', '-') : '',
    revoked,
    state: identity.state === 'active' ? (certificate.status || 'enrollment_required') : identity.state || certificate.status,
    canRotate,
    canRevoke: !revoked,
    statusRank: certificateStatusRank(identity.state, certificate.status, revoked),
    sortTimestamp: identity.revoked_at || certificate.revoked_at || certificate.not_before || certificate.not_after,
    revocation: revoked
      ? (revokedReason ? t('infra.pki.identityRevokedWithReason', { reason: revokedReason }) : t('infra.pki.identityState.revoked'))
      : (identity.state || certificate.status || '—')
  }
}).sort((left, right) => {
  const rank = left.statusRank - right.statusRank
  if (rank !== 0) return rank
  const time = timestamp(right.sortTimestamp) - timestamp(left.sortTimestamp)
  return time || compareText(left.id, right.id)
}))

const identityCounts = computed(() => {
  const counts = { all: identityRows.value.length, attention: 0, rotating: 0, revoked: 0 }
  for (const row of identityRows.value) {
    if (row.attention) counts.attention += 1
    if (row.rotating) counts.rotating += 1
    if (row.revoked) counts.revoked += 1
  }
  return counts
})

const filteredIdentityRows = computed(() => {
  const needle = identityQuery.value.trim().toLowerCase()
  const rows = identityRows.value.filter((row) => {
    if (identityGroup.value !== 'all' && !row[identityGroup.value]) return false
    if (!needle) return true
    const haystack = [
      row.ownerTitle,
      row.ownerSubtitle,
      row.ownerKind,
      row.purpose,
      purposeLabel(row.purpose),
      row.state,
      lookupOrRaw('infra.pki.identityState', row.state),
      row.expiry?.remainingLabel,
      row.latestError,
      row.nextActionLabel,
      row.caGeneration,
      row.serial,
      row.fingerprint,
      row.nextAction,
      row.rotationPhase,
      row.revocation,
      row.id,
    ].join(' ').toLowerCase()
    if (haystack.includes(needle)) return true
    // Fingerprints copied from other tools often include colons or spaces.
    const hex = needle.replace(/[:\s-]/g, '')
    return /^[a-f\d]{4,}$/.test(hex) && [row.serial, row.fingerprint].some(value =>
      value.toLowerCase().replace(/[:\s-]/g, '').includes(hex))
  })
  if (identitySort.value === 'name') rows.sort((a, b) => compareText(a.ownerTitle, b.ownerTitle))
  if (identitySort.value === 'expiry') {
    const expiryTime = row => !row.revoked && row.expiry ? timestamp(row.notAfter) : Infinity
    rows.sort((a, b) => expiryTime(a) - expiryTime(b))
  }
  return rows
})

const filteredIdentityIds = computed(() => filteredIdentityRows.value.map(row => row.id))

function clearIdentityFilters() {
  identityGroup.value = 'all'
  onIdentityQuery('')
}

watch([identityGroup, identitySort], () => { identityPage.value = 1 })

const pagedIdentityRows = computed(() => pageSlice(filteredIdentityRows.value, identityPage.value))

function onIdentityQuery(value) {
  identityQuery.value = value
  identityPage.value = 1
}

watch(() => sortedOperations.value.length, total => clampPage(operationPage, total))
watch(() => sortedAlerts.value.length, total => clampPage(alertPage, total))
watch(() => filteredIdentityRows.value.length, total => clampPage(identityPage, total))
watch(() => filteredEvents.value.length, total => clampPage(eventPage, total))

let eventRequest = 0
let lastEventFilter = ''
async function loadEvents() {
  if (!canAdmin.value) return
  const request = ++eventRequest
  const filters = { ...eventFilters }
  const query = JSON.stringify(filters)
  const changed = query !== lastEventFilter
  eventError.value = ''
  eventLoading.value = true
  if (changed) {
    eventPage.value = 1
    events.value = []
  }
  try {
    const rows = await fetchPkiEvents(filters)
    if (request !== eventRequest) return
    events.value = rows
    for (const key of Object.keys(eventChoices)) {
      eventChoices[key] = [...new Set([...eventChoices[key], ...rows.map(row => row[key]).filter(Boolean)])]
    }
    lastEventFilter = query
  } catch (error) {
    if (request !== eventRequest) return
    if (serviceReadBlocked(error)) {
      events.value = []
      for (const key of Object.keys(eventChoices)) eventChoices[key] = []
      eventError.value = t('infra.impact.accessLost')
    } else eventError.value = error?.message || t('infra.pki.auditLoadFailed')
  } finally {
    if (request === eventRequest) eventLoading.value = false
  }
}

function applyMockData() {
  mockAgents.value = [
    { id: 'local', name: t('infra.pki.localAgentFallback'), is_local: true },
    { id: 'edge-1', name: 'edge-1' },
    { id: 'offline-2', name: 'offline-2' },
    { id: 'old-node', name: 'old-node' }
  ]
  overview.value = {
    pki_domain_id: 'pki-domain-demo-7f3a',
    pki_epoch: 4,
    security_revision: 11,
    upgrade_state: 'tunnel_mtls_only',
    runtime_status: 'healthy',
    identity_count: 3,
    certificate_count: 3
  }
  authorities.value = [
    {
      id: 'ca-3',
      generation: 3,
      status: 'active',
      fingerprint_sha256: 'a1b2c3d4e5f60718293a4b5c6d7e8f9012345678abcd',
      not_before: '2026-07-01T00:00:00Z',
      not_after: '2036-07-01T00:00:00Z'
    },
    {
      id: 'ca-2',
      generation: 2,
      status: 'retiring',
      fingerprint_sha256: 'f0e1d2c3b4a5968778695a4b3c2d1e0f9988776655',
      not_before: '2026-06-01T00:00:00Z',
      not_after: '2036-06-01T00:00:00Z'
    },
    {
      id: 'ca-1',
      generation: 1,
      status: 'retired',
      fingerprint_sha256: '11223344556677889900aabbccddeeff00112233',
      not_before: '2026-01-01T00:00:00Z',
      not_after: '2036-01-01T00:00:00Z'
    }
  ]
  identities.value = [
    { id: 'identity-agent-local', kind: 'agent', agent_id: 'local', state: 'active', current_certificate_id: 'cert-agent-local', rotation_phase: 'idle' },
    { id: 'identity-agent-edge-1', kind: 'agent', agent_id: 'edge-1', state: 'active', current_certificate_id: 'cert-agent-edge-1', rotation_phase: 'renewing' },
    { id: 'identity-listener-1', kind: 'listener', listener_id: 'listener-1', state: 'active', current_certificate_id: 'cert-listener-1', rotation_phase: 'idle' },
    { id: 'identity-agent-offline', kind: 'agent', agent_id: 'offline-2', state: 'enrollment_required', current_certificate_id: null, rotation_phase: '—' },
    { id: 'identity-revoked-old', kind: 'agent', agent_id: 'old-node', state: 'revoked', current_certificate_id: 'cert-revoked-old', revoked_at: '2026-08-01T10:00:00Z', revoked_reason: 'compromised key material' }
  ]
  certificates.value = [
    { id: 'cert-agent-local', identity_id: 'identity-agent-local', purpose: 'client_auth', ca_generation: 3, serial_hex: '0a1b2c', public_key_fingerprint_sha256: 'pk-local-aa11bb22cc33dd44ee55', status: 'active', not_before: '2026-08-01T00:00:00Z', not_after: '2026-10-30T00:00:00Z', next_action: 'renew at one-third lifetime' },
    { id: 'cert-agent-edge-1', identity_id: 'identity-agent-edge-1', purpose: 'client_auth', ca_generation: 3, serial_hex: '11aa22', public_key_fingerprint_sha256: 'pk-edge-77889900aabbccddeeff', status: 'active', not_before: '2026-07-20T00:00:00Z', not_after: '2026-10-18T00:00:00Z', next_action: 'force rotate pending', rotation_phase: 'renewing' },
    { id: 'cert-listener-1', identity_id: 'identity-listener-1', purpose: 'server_auth', ca_generation: 3, serial_hex: 'ff0011', public_key_fingerprint_sha256: 'pk-listener-0011223344556677', status: 'active', not_before: '2026-08-02T00:00:00Z', not_after: '2026-11-01T00:00:00Z', next_action: 'renew at one-third lifetime' },
    { id: 'cert-revoked-old', identity_id: 'identity-revoked-old', purpose: 'client_auth', ca_generation: 2, serial_hex: 'dead01', public_key_fingerprint_sha256: 'pk-revoked-deadbeefcafe', status: 'revoked', revoked_at: '2026-08-01T10:00:00Z', revoked_reason: 'compromised key material', not_before: '2026-05-01T00:00:00Z', not_after: '2026-08-01T00:00:00Z' }
  ]
  alerts.value = [
    { id: 'alert-1', kind: 'endpoint_renewal_delayed', object_type: 'identity', object_id: 'identity-agent-edge-1', level: 'warning', reason: 'certificate nearing one-third lifetime', last_seen: '2026-08-05T12:10:00Z' },
    { id: 'alert-2', kind: 'enrollment_required', object_type: 'identity', object_id: 'identity-agent-offline', level: 'critical', reason: 'tunnel certificate unavailable', last_seen: '2026-08-05T11:40:00Z' },
    { id: 'alert-3', kind: 'ca_overlap_window', object_type: 'authority', object_id: 'ca-2', level: 'warning', reason: 'ca generation overlap', last_seen: '2026-08-05T09:00:00Z' }
  ]
  events.value = [
    { id: 'event-1', type: 'force_rotate', object_type: 'identity', object_id: 'identity-agent-edge-1', result: 'success', source: 'panel', operator_id: 'admin', reason: 'manual renew for edge path', occurred_at: '2026-08-05T12:05:00Z' },
    { id: 'event-2', type: 'revoke', object_type: 'identity', object_id: 'identity-revoked-old', result: 'success', source: 'panel', operator_id: 'admin', reason: 'compromised key material', occurred_at: '2026-08-01T10:00:00Z' },
    { id: 'event-3', type: 'ca_rotate', object_type: 'authority', object_id: 'ca-3', result: 'success', source: 'scheduler', reason: 'scheduled authority maintenance', occurred_at: '2026-07-01T00:05:00Z' },
    { id: 'event-4', type: 'enrollment', object_type: 'identity', object_id: 'identity-agent-local', result: 'success', source: 'control-plane', reason: 'embedded local agent auto enrollment', occurred_at: '2026-07-01T00:10:00Z' },
    { id: 'event-5', type: 'protected_export', object_type: 'backup', object_id: 'backup-2026-08-03', result: 'success', source: 'panel', operator_id: 'admin', occurred_at: '2026-08-03T18:20:00Z' },
    { id: 'event-6', type: 'handshake_reject', object_type: 'identity', object_id: 'identity-revoked-old', result: 'rejected', source: 'relay', reason: 'revoked certificate presented', occurred_at: '2026-08-02T08:12:00Z' }
  ]
  resetPkiOperationMemory()
  ;[
    { id: 'op-force-1', kind: 'force_rotate', state: 'running', phase: 'awaiting_agent_ack', target_id: 'identity-agent-edge-1', updated_at: '2026-08-05T12:08:00Z', created_at: '2026-08-05T12:05:00Z', terminal: false },
    { id: 'op-export-1', kind: 'protected_export', state: 'succeeded', target_id: 'domain', updated_at: '2026-08-03T18:20:30Z', created_at: '2026-08-03T18:20:00Z', terminal: true },
    { id: 'op-ca-1', kind: 'ca_rotate', state: 'succeeded', target_id: 'domain', updated_at: '2026-07-01T00:08:00Z', created_at: '2026-07-01T00:05:00Z', terminal: true }
  ].forEach(recordPkiOperation)
}

let dataRequest = 0
async function loadAll() {
  if (!canAdmin.value) return
  const request = ++dataRequest
  loading.value = true
  migrationRef.value?.refresh()
  pageError.value = ''
  try {
    const [nextOverview, nextIdentities, nextCertificates] = await Promise.all([
      fetchPkiOverview(),
      fetchPkiIdentities(),
      fetchPkiCertificates(),
      authorityFeed.load(),
      alertFeed.load()
    ])
    if (request !== dataRequest) return
    overview.value = nextOverview
    identities.value = nextIdentities
    certificates.value = nextCertificates
    if (activeTab.value === 'audit') loadEvents()
    mockAgents.value = []
    hasLoadedOnce.value = true
  } catch (error) {
    if (request !== dataRequest) return
    if (serviceReadBlocked(error)) {
      withdrawPki()
    } else if (isMockPreview.value) {
      authorityFeed.reset()
      alertFeed.reset()
      applyMockData()
      hasLoadedOnce.value = true
      pageError.value = ''
    } else {
      mockAgents.value = []
      pageError.value = error?.message || t('infra.pki.loadFailed')
    }
  } finally {
    if (request === dataRequest) loading.value = false
  }
}

const pendingAction = ref(null)
const actionReason = ref('')
const actionReasonError = ref('')
const actionConfirmation = ref('')
const actionBusy = ref(false)
const actionError = ref('')
const reasonField = ref(null)
const confirmationField = ref(null)
const confirmationMatched = computed(() => Boolean(pendingAction.value && actionConfirmation.value === pendingAction.value.confirmText))
const confirmationTouched = ref(false)
const confirmationMismatch = computed(() =>
  Boolean(confirmationTouched.value && actionConfirmation.value && actionConfirmation.value !== pendingAction.value?.confirmText)
)
const canSubmitAction = computed(() =>
  Boolean(actionReason.value.trim() && confirmationMatched.value)
)

function openIdentityAction(kind, identity) {
  if (actionBusy.value || !identity || !(kind === 'revoke' ? identity.canRevoke : identity.canRotate)) return
  selectedId.value = ''
  actionReason.value = ''
  actionReasonError.value = ''
  actionConfirmation.value = ''
  pendingAction.value = kind === 'revoke'
    ? {
        kind,
        label: t('infra.pki.actionRevokeTitle'),
        impact: 'revokeImpact',
        submitLabel: t('infra.pki.identityRevokeBtn'),
        targetID: identity.id,
        scope: [identity],
        targetLabel: identity.ownerTitle || identity.id,
        confirmText: identity.id,
        nonceAction: PKI_CONFIRMATION_ACTION.revoke,
        invoke: options => revokePkiIdentity(identity.id, options)
      }
    : {
        kind,
        label: t('infra.pki.actionForceRotateTitle'),
        impact: 'rotateImpact',
        submitLabel: t('infra.pki.identityRotateBtn'),
        targetID: identity.id,
        scope: [identity],
        targetLabel: identity.ownerTitle || identity.id,
        confirmText: identity.id,
        nonceAction: PKI_CONFIRMATION_ACTION.forceRotate,
        invoke: options => forceRotatePkiIdentity(identity.id, options)
      }
}

function openDomainAction(kind) {
  if (actionBusy.value || pendingAction.value) return
  actionReason.value = ''
  actionReasonError.value = ''
  actionConfirmation.value = ''
  const actions = {
    'rotate-ca': {
      kind,
      label: t('infra.pki.rotateCaBtn'),
      impact: 'caImpact',
      submitLabel: t('infra.pki.confirmRotation'),
      targetID: 'domain',
      targetLabel: overview.value.pki_domain_id || 'domain',
      confirmText: 'ROTATE CA',
      nonceAction: PKI_CONFIRMATION_ACTION.rotateCA,
      invoke: rotatePkiAuthority
    },
    'emergency-ca': {
      kind,
      label: t('infra.pki.emergencyCaBtn'),
      impact: 'emergencyImpact',
      submitLabel: t('infra.pki.confirmRotation'),
      targetID: 'domain',
      targetLabel: overview.value.pki_domain_id || 'domain',
      confirmText: 'EMERGENCY ROTATE',
      nonceAction: PKI_CONFIRMATION_ACTION.emergencyRotateCA,
      invoke: emergencyRotatePkiAuthority
    }
  }
  pendingAction.value = actions[kind]
}

function checkReason() {
  if (!actionBusy.value && pendingAction.value && !actionReason.value.trim()) {
    actionReasonError.value = t('infra.pki.actionDialogReasonRequired')
  }
}

function onActionReasonInput() {
  actionError.value = ''
  if (actionReasonError.value && actionReason.value.trim()) {
    actionReasonError.value = ''
  }
}

function resetAction() {
  const opener = identityOpener
  identityOpener = null
  pendingAction.value = null
  // The immediate opener belonged to the now-closed details dialog.
  if (opener) nextTick(() => {
    if (opener.isConnected && !pendingAction.value && !selectedId.value) opener.focus({ preventScroll: true })
  })
  actionError.value = ''
  confirmationTouched.value = false
  actionReason.value = ''
  actionReasonError.value = ''
  actionConfirmation.value = ''
}

function closeAction() {
  if (actionBusy.value) return
  resetAction()
}

function onActionModalChange(open) {
  if (open) return
  closeAction()
}

async function submitAction() {
  const action = pendingAction.value
  const reason = actionReason.value.trim()
  const confirmationText = actionConfirmation.value
  if (actionBusy.value || !action) return
  if (!reason) {
    checkReason()
    reasonField.value?.focus()
    return
  }
  actionReasonError.value = ''
  confirmationTouched.value = true
  if (confirmationText !== action.confirmText) {
    confirmationField.value?.focus()
    return
  }
  actionError.value = ''
  actionBusy.value = true
  try {
    let confirmationNonce = ''
    if (action.nonceAction) {
      const confirmation = await issuePkiConfirmation(action.nonceAction, action.targetID)
      confirmationNonce = confirmation?.nonce || ''
      if (!confirmationNonce) throw new Error(t('infra.pki.actionNonceError'))
    }
    if (!canAdmin.value || pendingAction.value !== action) return
    const operation = await action.invoke({ reason, confirmationNonce })
    if (!canAdmin.value || pendingAction.value !== action) return
    track(operation)
    operationPage.value = 1
    if (isUnsuccessful(operation)) {
      actionError.value = operation?.last_error || t('infra.pki.actionSubmitFailedToast')
      return
    }
    resetAction()
    await loadAll()
    messageStore.success(t('infra.pki.actionSubmittedToast', { label: action.label }))
  } catch (error) {
    actionError.value = error?.response?.data?.message || error?.message || t('infra.pki.actionSubmitFailedToast')
  } finally {
    actionBusy.value = false
  }
}

const backupBusy = ref(false)
const backupMessage = ref('')
const backupMessageKind = ref('success')
const exportPassphrase = ref('')
const exportPassphraseConfirm = ref('')
const exportArchive = ref(null)
const importPassphrase = ref('')
const importReason = ref('')
let importFile = null

function isUnsuccessful(operation) {
  return ['failed', 'cancelled'].includes(operation?.state)
}

function setBackupMessage(message, kind = 'success') {
  const text = String(message || '').trim()
  if (activeTab.value === 'backup') {
    backupMessage.value = text
    backupMessageKind.value = kind
    return
  }
  if (!text) return
  if (kind === 'error') messageStore.error(text)
  else messageStore.success(text)
}

async function exportBackup() {
  if (!canAdmin.value) return
  const scope = accessVersion
  if (backupBusy.value || exportArchive.value) return
  if (!exportPassphrase.value.trim() || exportPassphrase.value !== exportPassphraseConfirm.value) {
    setBackupMessage(t('infra.pki.backupMismatchError'), 'error')
    return
  }
  const passphrase = exportPassphrase.value
  exportPassphrase.value = ''
  exportPassphraseConfirm.value = ''
  backupBusy.value = true
  setBackupMessage('')
  try {
    const operation = await exportProtectedPki(passphrase)
    if (scope !== accessVersion || !canAdmin.value) return
    // Keep the encrypted file only until download, outside the operation history.
    track({ ...operation, result: null })
    operationPage.value = 1
    if (isUnsuccessful(operation)) {
      setBackupMessage(t('infra.pki.backupExportFailed'), 'error')
      return
    }
    exportArchive.value = protectedArchiveBlob(operation)
    if (!exportArchive.value) {
      const failed = operation?.state === 'succeeded'
      setBackupMessage(t(failed ? 'infra.pki.backupExportFailed' : 'infra.pki.backupExportAccepted'), failed ? 'error' : 'success')
    } else if (activeTab.value !== 'backup') {
      messageStore.success(t('infra.pki.backupExportReady'))
    }
  } catch {
    setBackupMessage(t('infra.pki.backupExportFailed'), 'error')
  } finally {
    backupBusy.value = false
  }
}

function discardArchive() {
  exportArchive.value = null
  backupMessage.value = ''
}

function downloadArchive() {
  if (!exportArchive.value) return
  let url
  const link = document.createElement('a')
  try {
    url = URL.createObjectURL(exportArchive.value)
    link.href = url
    link.download = 'internal-pki-' + new Date().toISOString().slice(0, 10) + '.nre-pki'
    document.body.appendChild(link)
    link.click()
    exportArchive.value = null
    setBackupMessage(t('infra.pki.backupDownloaded'))
  } catch {
    setBackupMessage(t('infra.pki.backupDownloadFailed'), 'error')
  } finally {
    link.remove()
    if (url) URL.revokeObjectURL(url)
  }
}

function selectImportFile(file) {
  importFile = file
}

function clearImportFile() {
  importFile = null
  backupPanelRef.value?.clearFile?.()
}

async function importBackup() {
  if (!canAdmin.value) return
  const scope = accessVersion
  if (backupBusy.value || !importFile || !importPassphrase.value.trim() || !importReason.value.trim()) return
  const archive = importFile
  const passphrase = importPassphrase.value
  importPassphrase.value = ''
  clearImportFile()
  backupBusy.value = true
  setBackupMessage('')
  try {
    const operation = await importProtectedPki({
      archive,
      passphrase,
      reason: importReason.value.trim()
    })
    if (scope !== accessVersion || !canAdmin.value) return
    track(operation)
    operationPage.value = 1
    if (isUnsuccessful(operation)) {
      setBackupMessage(t('infra.pki.backupImportFailed'), 'error')
      return
    }
    importReason.value = ''
    exportArchive.value = null
    setBackupMessage(t(operation.state === 'succeeded' ? 'infra.pki.backupImported' : 'infra.pki.backupImportAccepted'))
    await loadAll()
  } catch {
    setBackupMessage(t('infra.pki.backupImportFailed'), 'error')
  } finally {
    backupBusy.value = false
  }
}

let accessVersion = 0
function withdrawPki() {
  accessVersion++
  dataRequest++
  eventRequest++
  stopPolling?.()
  loading.value = false
  eventLoading.value = false
  hasLoadedOnce.value = false
  pageError.value = t('infra.impact.accessLost')
  overview.value = {}
  identities.value = []
  certificates.value = []
  events.value = []
  for (const key of Object.keys(eventChoices)) eventChoices[key] = []
  mockAgents.value = []
  nameLookupIds.value = []
  pendingNameIds.clear()
  authorityFeed.reset()
  alertFeed.reset()
  selectedId.value = ''
  exportPassphrase.value = ''
  exportPassphraseConfirm.value = ''
  importPassphrase.value = ''
  importReason.value = ''
  clearImportFile()
  discardArchive()
  resetAction()
}

watch(canAdmin, allowed => {
  if (allowed) loadAll()
  else withdrawPki()
})
onMounted(() => {
  if (canAdmin.value) loadAll()
  else stopPolling?.()
})
</script>

<style scoped>
.pki-page {
  max-width: 1280px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding-bottom: var(--space-8);
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
  min-width: 0;
}

.cert-center .i-ph-arrow-clockwise { font-size: 1.125rem; }
.pki-page > .cert-center {
  margin-bottom: 0;
}

.pki-content,
.pki-trust {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-4);
}

.pki-backup {
  display: grid;
  align-items: start;
  grid-template-columns: minmax(0, 1.4fr) minmax(18rem, 0.9fr);
  gap: var(--space-4);
}
@media (max-width: 800px) {
  .pki-backup { grid-template-columns: minmax(0, 1fr); }
}

.pki-attention-link {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  border: none;
  background: transparent;
  font: inherit;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  cursor: pointer;
  text-align: start;
  padding: var(--space-1) 0;
}

.pki-attention-link span { color: var(--color-primary); }
.pki-attention-link .i-ph-warning-circle { color: var(--color-warning-text); }
.pki-attention-link:hover { color: var(--color-primary); }

.pki-dialog-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.pki-impact {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  margin: 0;
  padding: var(--space-3);
  background: var(--color-warning-subtle);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
  line-height: 1.6;
  color: var(--color-warning-text);
}
.pki-impact.is-urgent { color: var(--color-danger-text); background: var(--color-danger-subtle); }
.pki-impact p { margin: 0; }
.pki-impact > span { font-size: 1.25rem; flex: none; margin-top: 1px; }
.pki-matched {
  display: flex;
  gap: var(--space-1);
  align-items: center;
  font-size: var(--text-xs);
  color: var(--color-success-text);
}

.pki-confirm-text {
  align-self: flex-start;
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  padding: var(--space-1) var(--space-1-5);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-sm);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: break-word;
  word-break: normal;
  user-select: all;
}

.pki-field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  min-width: 0;
}

.pki-field__label {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: 600;
}

.pki-field__control {
  width: 100%;
  box-sizing: border-box;
  min-height: 2.5rem;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: 0.55rem 0.75rem;
  font: inherit;
  font-size: var(--text-sm);
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.pki-field__control:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.pki-field__control--error,
.pki-field__control--error:focus {
  border-color: var(--color-danger);
}

.pki-field__control--error:focus {
  box-shadow: var(--shadow-focus-danger);
}

.pki-field__control--textarea {
  min-height: 4.25rem;
  resize: vertical;
  line-height: 1.45;
}

.pki-field__control:disabled {
  opacity: 0.65;
  cursor: not-allowed;
}

.mono {
  font-family: var(--font-mono);
}

@media (min-width: 1920px) {
  .pki-page { max-width: 1440px; }
}

@media (min-width: 2560px) {
  .pki-page { max-width: 1600px; }
}

@media (max-width: 640px) {
  .pki-content, .pki-trust { gap: var(--space-3); }
  .pki-page {
    gap: var(--space-2);
    padding-bottom: var(--space-6);
  }
}
</style>

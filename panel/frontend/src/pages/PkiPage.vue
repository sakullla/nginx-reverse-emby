<template>
  <div class="pki-page">
    <CertificateCenterChrome
      domain="internal"
      :title="t('infra.pki.title')"
      :subtitle="headerSubtitle"
    >
      <template #actions>
        <BaseButton variant="secondary" :disabled="loading" :loading="loading" @click="loadAll">
          <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
          {{ t('infra.common.refresh') }}
        </BaseButton>
      </template>
    </CertificateCenterChrome>

    <SkeletonList
      v-if="loading && !hasLoadedOnce"
      variant="cards"
      :count="4"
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
      <BeginnerTip
        dismissible
        storage-key="nre.tip.pki.overview"
        icon="i-ph-shield-check"
        tone="info"
        :title="t('infra.pki.beginnerTipTitle')"
        :description="t('infra.pki.beginnerTipDesc')"
        data-testid="pki-beginner-tip"
      />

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

      <PkiHealthOverview
        :overview="overview"
        :identity-count="identities.length"
        :certificate-count="certificates.length"
        :runtime-status-label="runtimeStatusLabel"
      />

      <PkiAutomaticMigration :agent-display-name="agentDisplayName" />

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
        @rotate-ca="openDomainAction('rotate-ca')"
        @emergency-ca="openDomainAction('emergency-ca')"
        @refresh-operation="refreshOperation"
        @forget-operation="forgetOperation"
        @update:alert-page="alertPage = $event"
        @update:operation-page="operationPage = $event"
      />

      <PkiIdentityPanel
        :identities="pagedIdentityRows"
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
      />

      <PkiAuthorityPanel
        :authorities="recentAuthorities"
        :authority-status-label="authorityStatusLabel"
        :format-date="formatDate"
      />

      <PkiSection
        :title="t('infra.pki.backupSectionTitle')"
        :description="t('infra.pki.backupSectionDesc')"
        :aria-label="t('infra.pki.backupSectionAria')"
        collapsible
        storage-key="nre.pki.section.backup"
      >
        <PkiBackupPanel
          ref="backupPanelRef"
          :busy="backupBusy"
          :export-passphrase="exportPassphrase"
          :export-passphrase-confirm="exportPassphraseConfirm"
          :import-passphrase="importPassphrase"
          :import-reason="importReason"
          :has-archive="Boolean(exportArchive)"
          :hide-header="true"
          @export="exportBackup"
          @import="importBackup"
          @download="downloadArchive"
          @select-file="selectImportFile"
          @update:export-passphrase="exportPassphrase = $event"
          @update:export-passphrase-confirm="exportPassphraseConfirm = $event"
          @update:import-passphrase="importPassphrase = $event"
          @update:import-reason="importReason = $event"
        />
      </PkiSection>

      <PkiSection
        :title="t('infra.pki.auditSectionTitle')"
        :description="t('infra.pki.auditSectionDesc')"
        :aria-label="t('infra.pki.auditSectionAria')"
        collapsible
        storage-key="nre.pki.section.audit"
      >
        <PkiAuditPanel
          :events="pagedEvents"
          :filters="eventFilters"
          :page="eventPage"
          :page-size="PKI_PAGE_SIZE"
          :total="sortedEvents.length"
          :format-date="formatDate"
          :event-type-label="eventTypeLabel"
          :event-result-label="eventResultLabel"
          :source-label="sourceLabel"
          :reason-label="reasonLabel"
          :hide-header="true"
          @search="loadEvents"
          @update:page="eventPage = $event"
          @update:filters="Object.assign(eventFilters, $event)"
        />
      </PkiSection>
    </template>

    <BaseModal
      :model-value="Boolean(pendingAction)"
      :title="pendingAction?.label || t('infra.pki.actionDialogTitleFallback')"
      :subtitle="pendingAction ? t('infra.pki.actionDialogSubtitle', { target: pendingAction.targetLabel }) : ''"
      data-test="action-dialog"
      :close-on-click-modal="!actionBusy"
      :prevent-close="actionBusy"
      show-footer
      @update:model-value="onActionModalChange"
    >
      <form class="pki-dialog-form" @submit.prevent="submitAction">
        <div class="pki-target-chip">
          <span class="pki-target-chip__label">{{ t('infra.pki.actionDialogTargetLabel') }}</span>
          <code class="mono">{{ pendingAction?.targetLabel }}</code>
        </div>
        <div class="pki-field">
          <label for="pki-action-reason" class="pki-field__label">{{ t('infra.pki.actionDialogReasonLabel') }}</label>
          <textarea
            id="pki-action-reason"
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
          ></textarea>
          <FieldError v-if="actionReasonError" id="pki-action-reason-error" data-test="action-reason-error">
            {{ actionReasonError }}
          </FieldError>
        </div>
        <div class="pki-field">
          <label for="pki-action-confirmation" class="pki-field__label">{{ t('infra.pki.actionDialogConfirmLabel') }}</label>
          <span class="pki-field__hint">
            {{ t('infra.pki.actionDialogConfirmPrefix') }}
            <strong class="mono">{{ pendingAction?.confirmText }}</strong>
            {{ t('infra.pki.actionDialogConfirmSuffix') }}
          </span>
          <input
            id="pki-action-confirmation"
            v-model="actionConfirmation"
            data-test="action-confirmation"
            class="pki-field__control mono"
            :disabled="actionBusy"
            autocomplete="off"
            required
            :placeholder="pendingAction?.confirmText || ''"
          >
        </div>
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
          {{ actionBusy ? t('infra.pki.actionDialogSubmitting') : t('infra.pki.actionDialogSubmit') }}
        </BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseModal from '../components/base/BaseModal.vue'
import BeginnerTip from '../components/base/BeginnerTip.vue'
import ErrorState from '../components/base/ErrorState.vue'
import FieldError from '../components/base/FieldError.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import CertificateCenterChrome from '../components/certs/CertificateCenterChrome.vue'
import { useI18n } from '../i18n'
import PkiAttentionPanel from '../components/pki/PkiAttentionPanel.vue'
import PkiAuditPanel from '../components/pki/PkiAuditPanel.vue'
import PkiAuthorityPanel from '../components/pki/PkiAuthorityPanel.vue'
import PkiAutomaticMigration from '../components/pki/PkiAutomaticMigration.vue'
import PkiBackupPanel from '../components/pki/PkiBackupPanel.vue'
import PkiHealthOverview from '../components/pki/PkiHealthOverview.vue'
import PkiIdentityPanel from '../components/pki/PkiIdentityPanel.vue'
import PkiSection from '../components/pki/PkiSection.vue'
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
const { locale, t } = useI18n()
const loading = ref(true)
const hasLoadedOnce = ref(false)
const pageError = ref('')
const isMockPreview = computed(() => route?.query?.preview === '1')
const PKI_PAGE_SIZE = 5
const overview = ref({})
const authorities = ref([])
const identities = ref([])
const certificates = ref([])
const alerts = ref([])
const events = ref([])
const mockAgents = ref([])
const eventFilters = reactive({ type: '', identity_id: '', source: '', result: '' })
const operationPage = ref(1)
const alertPage = ref(1)
const identityPage = ref(1)
const identityQuery = ref('')
const eventPage = ref(1)
const backupPanelRef = ref(null)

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
const { data: agentNamesData } = useAgentOptionsByIds(nameLookupIds)

const {
  operations,
  errors: operationErrors,
  track,
  refresh: refreshOperation,
  forget: forgetOperation
} = usePkiOperations()

const headerSubtitle = computed(() => {
  const status = overview.value.runtime_status
  if (!overview.value.pki_domain_id && !status) {
    return t('infra.pki.defaultSubtitle')
  }
  const parts = [t('infra.pki.nodeTrustPrefix')]
  if (status) parts.push(runtimeStatusLabel(status))
  return parts.join(' · ')
})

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
    const identity = identities.value.find(item => item.id === id)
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
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return String(value)
  return parsed.toLocaleString(locale.value, { hour12: false })
}

function formatDay(value) {
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return String(value)
  return parsed.toLocaleDateString(locale.value)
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

const sortedAlerts = computed(() => [...alerts.value].map(alert => {
  const objectType = alertField(alert, 'object_type')
  const objectID = alertField(alert, 'object_id')
  return {
    ...alert,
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

const pagedEvents = computed(() => pageSlice(sortedEvents.value, eventPage.value))

const identityRows = computed(() => identities.value.map(identity => {
  const identityCertificates = certificates.value
    .filter(item => item.identity_id === identity.id)
    .sort((left, right) => {
      const activeRank = Number(right.status === 'active') - Number(left.status === 'active')
      if (activeRank !== 0) return activeRank
      const time = timestamp(right.not_before || right.revoked_at || right.not_after)
        - timestamp(left.not_before || left.revoked_at || left.not_after)
      return time || compareText(left.id, right.id)
    })
  const certificate = identityCertificates.find(item => item.id === identity.current_certificate_id)
    || identityCertificates[0]
    || {}
  const revoked = identity.state === 'revoked' || certificate.status === 'revoked' || Boolean(identity.revoked_at || certificate.revoked_at)
  const canRotate = !revoked && identity.state === 'active' && certificate.status === 'active'
  const owner = identityOwnerParts(identity)
  const revokedReason = reasonLabel(identity.revoked_reason || certificate.revoked_reason)
  return {
    id: identity.id,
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
    rotationPhase: identity.rotation_phase || certificate.rotation_phase || '',
    notAfterLabel: formatDay(certificate.not_after),
    revoked,
    canRotate,
    canRevoke: !revoked,
    statusRank: certificateStatusRank(identity.state, certificate.status, revoked),
    sortTimestamp: identity.revoked_at || certificate.revoked_at || certificate.not_before || certificate.not_after,
    revocation: revoked
      ? (revokedReason ? t('infra.pki.identityRevokedWithReason', { reason: revokedReason }) : t('infra.pki.identityState.revoked'))
      : (identity.state || certificate.status || '—'),
    latestError: identity.latest_error || certificate.latest_error || identity.last_error || certificate.last_error || ''
  }
}).sort((left, right) => {
  const rank = left.statusRank - right.statusRank
  if (rank !== 0) return rank
  const time = timestamp(right.sortTimestamp) - timestamp(left.sortTimestamp)
  return time || compareText(left.id, right.id)
}))

const filteredIdentityRows = computed(() => {
  const needle = identityQuery.value.trim().toLowerCase()
  if (!needle) return identityRows.value
  return identityRows.value.filter((row) => {
    const haystack = [
      row.ownerTitle,
      row.ownerSubtitle,
      row.ownerKind,
      row.purpose,
      row.caGeneration,
      row.serial,
      row.fingerprint,
      row.nextAction,
      row.rotationPhase,
      row.revocation,
      row.id,
    ].join(' ').toLowerCase()
    return haystack.includes(needle)
  })
})

const pagedIdentityRows = computed(() => pageSlice(filteredIdentityRows.value, identityPage.value))

function onIdentityQuery(value) {
  identityQuery.value = value
  identityPage.value = 1
}

watch(() => sortedOperations.value.length, total => clampPage(operationPage, total))
watch(() => sortedAlerts.value.length, total => clampPage(alertPage, total))
watch(() => filteredIdentityRows.value.length, total => clampPage(identityPage, total))
watch(() => sortedEvents.value.length, total => clampPage(eventPage, total))

async function loadEvents() {
  eventPage.value = 1
  try {
    events.value = await fetchPkiEvents(eventFilters)
  } catch (error) {
    pageError.value = error?.message || t('infra.pki.auditLoadFailed')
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

async function loadAll() {
  loading.value = true
  pageError.value = ''
  try {
    const [nextOverview, nextAuthorities, nextIdentities, nextCertificates, nextAlerts, nextEvents] = await Promise.all([
      fetchPkiOverview(),
      fetchPkiAuthorities(),
      fetchPkiIdentities(),
      fetchPkiCertificates(),
      fetchPkiAlerts(),
      fetchPkiEvents(eventFilters)
    ])
    overview.value = nextOverview
    authorities.value = nextAuthorities
    identities.value = nextIdentities
    certificates.value = nextCertificates
    alerts.value = nextAlerts
    events.value = nextEvents
    mockAgents.value = []
    hasLoadedOnce.value = true
  } catch (error) {
    if (isMockPreview.value) {
      applyMockData()
      hasLoadedOnce.value = true
      pageError.value = ''
    } else {
      mockAgents.value = []
      pageError.value = error?.message || t('infra.pki.loadFailed')
    }
  } finally {
    loading.value = false
  }
}

const pendingAction = ref(null)
const actionReason = ref('')
const actionReasonError = ref('')
const actionConfirmation = ref('')
const actionBusy = ref(false)
const canSubmitAction = computed(() =>
  Boolean(pendingAction.value && actionReason.value.trim() && actionConfirmation.value === pendingAction.value.confirmText)
)

function openIdentityAction(kind, identity) {
  actionReason.value = ''
  actionReasonError.value = ''
  actionConfirmation.value = ''
  pendingAction.value = kind === 'revoke'
    ? {
        kind,
        label: t('infra.pki.actionRevokeTitle'),
        targetID: identity.id,
        targetLabel: identity.id,
        confirmText: identity.id,
        nonceAction: PKI_CONFIRMATION_ACTION.revoke,
        invoke: options => revokePkiIdentity(identity.id, options)
      }
    : {
        kind,
        label: t('infra.pki.actionForceRotateTitle'),
        targetID: identity.id,
        targetLabel: identity.id,
        confirmText: identity.id,
        nonceAction: PKI_CONFIRMATION_ACTION.forceRotate,
        invoke: options => forceRotatePkiIdentity(identity.id, options)
      }
}

function openDomainAction(kind) {
  actionReason.value = ''
  actionReasonError.value = ''
  actionConfirmation.value = ''
  const actions = {
    'rotate-ca': {
      kind,
      label: t('infra.pki.rotateCaBtn'),
      targetID: 'domain',
      targetLabel: overview.value.pki_domain_id || 'domain',
      confirmText: 'ROTATE CA',
      nonceAction: PKI_CONFIRMATION_ACTION.rotateCA,
      invoke: rotatePkiAuthority
    },
    'emergency-ca': {
      kind,
      label: t('infra.pki.emergencyCaBtn'),
      targetID: 'domain',
      targetLabel: overview.value.pki_domain_id || 'domain',
      confirmText: 'EMERGENCY ROTATE',
      nonceAction: PKI_CONFIRMATION_ACTION.emergencyRotateCA,
      invoke: emergencyRotatePkiAuthority
    }
  }
  pendingAction.value = actions[kind]
}

function onActionReasonInput() {
  if (actionReasonError.value && actionReason.value.trim()) {
    actionReasonError.value = ''
  }
}

function resetAction() {
  pendingAction.value = null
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
    actionReasonError.value = t('infra.pki.actionDialogReasonRequired')
    return
  }
  actionReasonError.value = ''
  if (confirmationText !== action.confirmText) return
  actionBusy.value = true
  try {
    let confirmationNonce = ''
    if (action.nonceAction) {
      const confirmation = await issuePkiConfirmation(action.nonceAction, action.targetID)
      confirmationNonce = confirmation?.nonce || ''
      if (!confirmationNonce) throw new Error(t('infra.pki.actionNonceError'))
    }
    const operation = await action.invoke({ reason, confirmationNonce })
    track(operation)
    operationPage.value = 1
    resetAction()
    await loadAll()
    messageStore.success(t('infra.pki.actionSubmittedToast', { label: action.label }))
  } catch (error) {
    messageStore.error(error?.message || t('infra.pki.actionSubmitFailedToast'))
  } finally {
    actionBusy.value = false
  }
}

const backupBusy = ref(false)
const exportPassphrase = ref('')
const exportPassphraseConfirm = ref('')
const exportArchive = ref(null)
const importPassphrase = ref('')
const importReason = ref('')
let importFile = null

function setBackupMessage(message, kind = 'success') {
  const text = String(message || '').trim()
  if (!text) return
  if (kind === 'error') messageStore.error(text)
  else messageStore.success(text)
}

async function exportBackup() {
  if (!exportPassphrase.value || exportPassphrase.value !== exportPassphraseConfirm.value) {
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
    track(operation)
    operationPage.value = 1
    exportArchive.value = protectedArchiveBlob(operation)
    setBackupMessage(exportArchive.value ? t('infra.pki.backupExportReady') : t('infra.pki.backupExportAccepted'))
  } catch {
    setBackupMessage(t('infra.pki.backupExportFailed'), 'error')
  } finally {
    backupBusy.value = false
  }
}

function downloadArchive() {
  if (!exportArchive.value) return
  const url = URL.createObjectURL(exportArchive.value)
  const link = document.createElement('a')
  link.href = url
  link.download = `internal-pki-${new Date().toISOString().slice(0, 10)}.nre-pki`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
  exportArchive.value = null
  setBackupMessage(t('infra.pki.backupDownloaded'))
}

function selectImportFile(event) {
  importFile = event.target.files?.[0] || null
}

function clearImportFile() {
  importFile = null
  backupPanelRef.value?.clearFile?.()
}

async function importBackup() {
  if (!importFile || !importPassphrase.value || !importReason.value.trim()) return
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
    track(operation)
    operationPage.value = 1
    importReason.value = ''
    setBackupMessage(t('infra.pki.backupImportAccepted'))
    await loadAll()
  } catch {
    setBackupMessage(t('infra.pki.backupImportFailed'), 'error')
  } finally {
    backupBusy.value = false
  }
}

onMounted(loadAll)
</script>

<style scoped>
.pki-page {
  max-width: 1180px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding-bottom: var(--space-8);
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
  min-width: 0;
}

.pki-page > .cert-center {
  margin-bottom: 0;
}

.pki-dialog-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.pki-target-chip {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.pki-target-chip__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.pki-target-chip code {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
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

.pki-field__hint {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.pki-field__control {
  width: 100%;
  box-sizing: border-box;
  min-height: 2.5rem;
  border: 1px solid var(--color-border-default);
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
  min-height: 96px;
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
  .pki-page { max-width: 1600px; }
}

@media (min-width: 2560px) {
  .pki-page { max-width: 2000px; }
}

@media (max-width: 640px) {
  .pki-page {
    gap: var(--space-3);
    padding-bottom: var(--space-6);
  }
}
</style>

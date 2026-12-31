<template>
  <div class="svc-overview" data-testid="service-overview-tab">
    <!-- Conclusion: what is wrong, why, and the buttons that fix it -->
    <ServiceHealthStrip
      :service="service"
      :guidance="guidance"
      :path-healthy="isPathHealthy"
      :traffic-stats-enabled="trafficStatsEnabled"
      @activity="$emit('open-tab', 'activity')"
    >
      <div v-if="visibleIssues.includes('deleting') && service.deletion?.retained?.length" class="svc-overview__reason" data-testid="overview-deleting-banner">
        <p>{{ t('serviceCenter.delete.retainedTitle') }}</p>
        <ul>
          <li v-for="(item, idx) in service.deletion.retained" :key="idx">
            <strong>{{ resourceKindLabel(item.kind) }}</strong>
            <span v-if="item.id"> (#{{ item.id }})</span> · {{ item.reason }}
          </li>
        </ul>
      </div>

      <div
        v-if="hasFailureNotes"
        class="svc-overview__reason"
        :data-testid="failureVisible ? 'overview-status-banner' : undefined"
      >
        <p v-if="failureVisible && listenErrorText" data-testid="overview-listen-error">{{ listenErrorText }}</p>
        <p v-if="failureReason" data-testid="overview-failure-reason">{{ safeChangeText(failureReason) }}</p>
        <CopyField
          v-if="failureVisible && service.listen_error?.command"
          :value="service.listen_error.command"
          :label="t('serviceCenter.diagnostics.actions.copyCommand')"
          wrap
          mono
        />
        <details v-if="failureVisible && troubleshootingGuide">
          <summary>{{ t('serviceCenter.guide.troubleshoot') }}</summary>
          <ol data-testid="overview-troubleshooting-guide">
            <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
          </ol>
          <RouterLink v-if="guideAction" class="svc-overview__link" :to="guideAction.to">
            {{ guideAction.label }}
          </RouterLink>
        </details>
      </div>
      <p v-if="cutoverVisible && service.cutover.last_error" class="svc-overview__reason" data-testid="overview-cutover-error">
        {{ safeChangeText(service.cutover.last_error) }}
      </p>
      <p v-if="certNotice" class="svc-overview__reason" :data-tone="certNotice.tone" data-testid="overview-cert-notice">
        {{ certNotice.reason }}
      </p>

      <div class="svc-overview__actions svc-overview__next">
        <BaseButton
          v-if="['waiting', 'saved', 'deleting'].includes(guidance.key)"
          variant="secondary"
          size="sm"
          data-testid="health-sync-progress"
          @click="$emit('show-check', 'sync')"
        >
          <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
          {{ t('serviceCenter.healthStrip.syncProgress') }}
        </BaseButton>
        <BaseButton
          v-else-if="issuanceRoute"
          variant="secondary"
          size="sm"
          :to="issuanceRoute"
          data-testid="overview-open-issuance"
        >{{ t('serviceCenter.actions.fixCertificate') }}</BaseButton>
        <BaseButton
          v-else-if="certIsPrimary"
          variant="secondary"
          size="sm"
          :to="certificateRoute"
          data-testid="overview-open-certificate"
        >{{ t('serviceCenter.actions.fixCertificate') }}</BaseButton>
        <span v-else-if="['backendHealth', 'backendUnknown'].includes(guidance.key)" class="svc-overview__group" data-testid="health-attention-backend-health">
          <BaseButton v-if="service.options?.health_check" variant="secondary" size="sm" @click="$emit('monitoring')">
            <span class="i-ph-pulse" aria-hidden="true"></span>
            {{ t('serviceCenter.healthStrip.seeReport') }}
          </BaseButton>
          <BaseButton v-else variant="secondary" size="sm" @click="$emit('open-tab', 'diagnostics')">
            {{ t('serviceCenter.detail.tabs.diagnostics') }}
          </BaseButton>
          <BaseButton v-if="canWrite && guidance.key === 'backendHealth'" variant="secondary" size="sm" data-testid="health-edit-backend" @click="$emit('edit', { field: 'backends' })">
            {{ t('serviceCenter.guide.editTarget') }}
          </BaseButton>
        </span>
        <span v-else-if="canWrite && guidance.key === 'probe'" class="svc-overview__group" data-testid="health-attention-probe">
          <BaseButton variant="secondary" size="sm" @click="$emit('edit', { field: 'backends' })">{{ t('serviceCenter.guide.editTarget') }}</BaseButton>
        </span>
        <span v-else-if="guidance.key === 'unverified'" class="svc-overview__group" data-testid="health-attention-verify">
          <BaseButton variant="secondary" size="sm" @click="$emit('show-check', 'client')">
            <span class="i-ph-shield-check" aria-hidden="true"></span>
            {{ t('serviceCenter.guide.verify') }}
          </BaseButton>
        </span>

        <span
          v-if="affectedNodes.length"
          class="svc-overview__group"
          :data-testid="needsUpgrade ? 'overview-needs-upgrade-banner' : undefined"
        >
          <BaseButton
            v-for="(node, index) in affectedNodes"
            :key="node.agent_id || index"
            variant="secondary"
            size="sm"
            :to="node.agent_id ? serviceAgentRoute(service, node.agent_id, timeContext) : '/agents'"
            :data-testid="needsUpgrade ? 'overview-upgrade-link' : 'overview-node-link'"
          >
            <span class="i-ph-hard-drives" aria-hidden="true"></span>
            {{ nodeActionLabel(node) }}
          </BaseButton>
        </span>

        <span v-if="canWrite && cutoverVisible" class="svc-overview__group" data-testid="overview-cutover-banner">
          <!-- A retry publishes the new entry again; the old one keeps serving. -->
          <BaseButton
            v-if="retryPlace === 'cutover'"
            variant="secondary"
            size="sm"
            :loading="retrying"
            :disabled="cancellingCutover"
            data-testid="cutover-retry-btn"
            @click="$emit('retry')"
          >{{ t('serviceCenter.actions.retry') }}</BaseButton>
          <template v-if="isParallelCutover && service.cutover.old_entry_serving">
            <BaseButton
              v-if="canCompleteCutover"
              size="sm"
              :loading="completingCutover"
              :disabled="cancellingCutover"
              data-testid="cutover-complete-btn"
              @click="$emit('complete-cutover')"
            >{{ t('serviceCenter.cutover.completeBtn') }}</BaseButton>
            <BaseButton
              variant="secondary"
              size="sm"
              :loading="cancellingCutover"
              :disabled="completingCutover || retrying"
              data-testid="cutover-cancel-btn"
              @click="$emit('cancel-cutover')"
            >{{ t('serviceCenter.cutover.cancelBtn') }}</BaseButton>
          </template>
        </span>

        <BaseButton
          v-if="clientNeedsCheck"
          variant="secondary"
          size="sm"
          :title="t('serviceCenter.clientCheck.stale')"
          data-testid="health-attention-client-check"
          @click="$emit('show-check', 'client')"
        >{{ t('serviceCenter.healthStrip.recheck') }}</BaseButton>
        <BaseButton
          v-if="retryPlace === 'deleting'"
          variant="secondary"
          size="sm"
          :loading="retrying"
          data-testid="overview-deleting-retry"
          @click="$emit('retry')"
        >{{ t('serviceCenter.actions.retry') }}</BaseButton>
        <BaseButton
          v-else-if="retryPlace === 'failure'"
          variant="secondary"
          size="sm"
          :loading="retrying"
          data-testid="overview-retry-btn"
          @click="$emit('retry')"
        >{{ t('serviceCenter.actions.retry') }}</BaseButton>
        <!-- A second notice adds its fix; it never replaces the one of the headline. -->
        <BaseButton
          v-if="certNotice?.action"
          variant="secondary"
          size="sm"
          :to="certNotice.issuance ? serviceCertificateRoute({ ...service, certificate: certNotice.issuance }, timeContext) : certificateRoute"
          :data-testid="certNotice.issuance ? 'overview-open-issuance' : 'overview-open-certificate'"
        >{{ t('serviceCenter.actions.fixCertificate') }}</BaseButton>
        <BaseButton
          v-if="diagnoseInConclusion"
          variant="secondary"
          size="sm"
          data-testid="overview-open-diagnostics"
          @click="$emit('check')"
        >
          <span class="i-ph-stethoscope" aria-hidden="true"></span>
          {{ t('serviceCenter.actions.runDiagnostics') }}
        </BaseButton>
        <BaseButton
          v-if="issues.length > 1"
          variant="ghost"
          size="sm"
          :aria-expanded="showAllIssues"
          data-testid="overview-more-issues"
          @click="showAllIssues = !showAllIssues"
        >{{ showAllIssues ? t('serviceCenter.overview.fewerIssues') : t('serviceCenter.overview.moreIssues', { count: issues.length - 1 }) }}</BaseButton>
      </div>
    </ServiceHealthStrip>

    <!-- Access route, with the state of every hop -->
    <SectionCard
      :title="t('serviceCenter.overview.runtimeTitle')"
      heading-tag="h3"
      class="svc-overview__runtime"
      data-testid="overview-runtime-card"
    >
      <template #actions>
        <BaseButton variant="ghost" size="sm" :to="{ path: '/logs', query: linkQuery }" data-testid="overview-logs-link">
          <span class="i-ph-list-bullets" aria-hidden="true"></span>
          {{ t('serviceCenter.links.viewAccessLogs') }}
        </BaseButton>
        <BaseButton variant="ghost" size="sm" :to="{ path: '/notifications', query: linkQuery }" data-testid="overview-alerts-link">
          <span class="i-ph-bell" aria-hidden="true"></span>
          {{ t('serviceCenter.links.viewAlerts') }}
        </BaseButton>
        <BaseButton
          v-if="canDiagnose && !diagnoseInConclusion"
          variant="ghost"
          size="sm"
          data-testid="overview-diagnostics-shortcut"
          @click="$emit('check')"
        >
          <span class="i-ph-stethoscope" aria-hidden="true"></span>
          {{ t('serviceCenter.actions.runDiagnostics') }}
        </BaseButton>
      </template>

      <ServiceTopologyDiagram :service="service" :agents="agents" :time-context="timeContext" @diagnose="$emit('check')" />

      <details v-if="performanceHint" class="svc-overview__tuning" data-testid="overview-performance-hint">
        <summary>{{ t('serviceCenter.overview.performanceHintTitle') }}</summary>
        <p>{{ performanceHintText }}</p>
        <div v-if="canTuneRelayListener" class="svc-overview__actions">
          <BaseButton
            v-if="performanceHint.recommended_mode === 'quic'"
            variant="secondary"
            size="sm"
            :loading="tuningRelay === 'quic'"
            :disabled="Boolean(tuningRelay)"
            data-testid="overview-switch-quic-btn"
            @click="applyRelayTuning({ transport_mode: 'quic' }, 'quic')"
          >
            {{ t('serviceCenter.overview.switchToQuic') }}
          </BaseButton>
          <BaseButton
            v-if="performanceHint.recommended_mode === 'quic' || performanceHint.recommended_mode === 'relay_acceleration'"
            variant="secondary"
            size="sm"
            :loading="tuningRelay === 'accel'"
            :disabled="Boolean(tuningRelay)"
            data-testid="overview-enable-accel-btn"
            @click="applyRelayTuning({ relay_acceleration: true }, 'accel')"
          >
            {{ t('serviceCenter.overview.enableAccel') }}
          </BaseButton>
        </div>
      </details>
    </SectionCard>

    <!-- 3. Latest changes  4. Configuration at a glance -->
    <div class="svc-overview__columns">
      <ServiceRecentChanges :service="service" @open-history="$emit('open-tab', 'history')" />
      <ServiceConfigSummary :service="service" />
    </div>

    <!-- 5. Periodic health check, when configured -->
    <slot name="monitoring" />

    <!-- 6. Everything technical, closed by default -->
    <WorkbenchSection
      section-id="service-details"
      :title="t('serviceCenter.overview.detailsTitle')"
      data-testid="overview-details"
    >
      <dl class="svc-overview__facts" data-testid="overview-summary-card">
        <div v-for="fact in facts" :key="fact.id">
          <dt>{{ fact.label }}</dt>
          <dd>{{ fact.value }}</dd>
        </div>
        <div v-if="serviceTags.length">
          <dt>{{ t('serviceCenter.fields.tags') }}</dt>
          <dd class="svc-overview__group">
            <RouterLink
              v-for="tag in serviceTags"
              :key="tag"
              class="svc-overview__link"
              :to="{ name: 'services', query: { tag } }"
              :title="t('serviceCenter.filters.filterByTag', { tag })"
            >#{{ tag }}</RouterLink>
          </dd>
        </div>
        <div v-if="showCertFact" data-testid="overview-cert-status">
          <dt>{{ t('serviceCenter.fields.certificate') }}</dt>
          <dd class="svc-overview__group">
            <span>{{ certInfo.label }}</span>
            <RouterLink class="svc-overview__link" :to="certificateRoute" data-testid="overview-open-certificate">
              {{ t('serviceCenter.guide.viewCert') }}
            </RouterLink>
          </dd>
        </div>
        <div v-if="reachability" data-testid="overview-reachability">
          <dt>{{ t('serviceCenter.overview.reachabilityLabel') }}</dt>
          <dd class="svc-overview__group">
            <span :data-tone="reachability.tone === 'success' ? undefined : reachability.tone">{{ reachability.label }}</span>
            <span v-if="reachability.checkedAt" class="svc-overview__muted">{{ formatServiceTimestamp(reachability.checkedAt, locale) }}</span>
          </dd>
        </div>
        <div data-testid="overview-alerts-card">
          <dt>{{ t('serviceCenter.overview.alertsCard.title') }}</dt>
          <dd class="svc-overview__group">
            <span
              v-if="alertCoverage.known"
              :data-tone="alertCoverage.coveredCount > 0 ? undefined : 'warning'"
              data-testid="overview-alerts-coverage-badge"
            >
              {{ alertCoverage.coveredCount > 0
                ? t('serviceCenter.overview.alertsCard.coveredBadge', { count: alertCoverage.coveredCount })
                : t('serviceCenter.overview.alertsCard.uncoveredBadge') }}
            </span>
            <span v-else data-testid="overview-alerts-desc">{{ t('serviceCenter.overview.alertsCard.fallbackDesc') }}</span>
            <span v-if="alertCoverage.telegramCount" data-testid="overview-alerts-telegram-badge">
              {{ t('serviceCenter.overview.alertsCard.telegramBadge', { count: alertCoverage.telegramCount }) }}
            </span>
            <RouterLink
              class="svc-overview__link"
              :to="{ path: '/notifications', query: { view: 'channels', ...linkQuery } }"
              data-testid="overview-alert-setup-link"
            >
              {{ alertCoverage.known && alertCoverage.coveredCount === 0
                ? t('serviceCenter.overview.alertsCard.setupAlerts')
                : t('serviceCenter.overview.alertsCard.manageAlerts') }}
            </RouterLink>
            <RouterLink
              class="svc-overview__link"
              :to="{ path: '/settings', query: { tab: 'telegram' } }"
              data-testid="overview-telegram-link"
            >{{ t('serviceCenter.overview.alertsCard.openTelegram') }}</RouterLink>
          </dd>
        </div>
      </dl>

      <div v-if="verifyCommand" class="svc-overview__verify">
        <CopyField
          :value="verifyCommand"
          :label="t('serviceCenter.overview.verifyCommandLabel')"
          wrap
          mono
          data-testid="overview-verify-command"
        />
        <p>{{ t('serviceCenter.overview.externalVerifyHint') }}</p>
      </div>
    </WorkbenchSection>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { safeChangeText } from '../../../utils/safeChangeText.js'
import { RouterLink } from 'vue-router'
import { BaseButton, CopyField, SectionCard, WorkbenchSection } from '../../base'
import ServiceConfigSummary from './ServiceConfigSummary.vue'
import ServiceHealthStrip from './ServiceHealthStrip.vue'
import ServiceRecentChanges from './ServiceRecentChanges.vue'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { nodeSyncState, serviceReachability } from './serviceHealth.js'
import { useI18n } from '../../../i18n'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import { updateRelayListener } from '../../../api'
import { messageStore } from '../../../stores/messages.js'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import { formatListenErrorSummary, formatPerformanceHintMessage } from '../serviceBackendMessages.js'
import {
  serviceAgentRoute,
  serviceBackendLatency,
  findAgentName,
  formatServiceTimestamp,
  serviceCanDiagnose,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceCertificateNotice,
  serviceCertificateRoute,
  serviceHeadline,
  serviceConnectivityCommand,
  serviceNeedsUpgradeNodes,
  serviceRelayListenerIds
} from '../list/servicePresenter.js'

const props = defineProps({
  timeContext: { type: Object, default: () => ({}) },
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  alertChannels: { type: Array, default: null },
  trafficStatsEnabled: { type: Boolean, default: true },
  retrying: { type: Boolean, default: false },
  completingCutover: { type: Boolean, default: false },
  cancellingCutover: { type: Boolean, default: false }
})

const emit = defineEmits(['retry', 'complete-cutover', 'cancel-cutover', 'check', 'refresh', 'monitoring', 'open-tab', 'edit', 'show-check'])

const { locale, t } = useI18n()
const { canWrite } = useResourceAccess()

const showAllIssues = ref(false)
const tuningRelay = ref('')

const linkQuery = computed(() => ({ service_id: String(props.service.id), ...props.timeContext }))
const verifyCommand = computed(() => serviceConnectivityCommand(props.service, props.agents))
const reachability = computed(() => serviceReachability(props.service, t))

const guidance = computed(() => serviceHeadline(props.service, t, locale.value))
const needsUpgrade = computed(() => guidance.value.key === 'upgrade')
const affectedNodes = computed(() => {
  if (needsUpgrade.value) {
    const blocked = serviceNeedsUpgradeNodes(props.service)
    return blocked.length ? blocked : [{ agent_id: props.service.entry_agent_id }]
  }
  if (['deleting', 'disabled'].includes(guidance.value.key)) return []
  const nodes = Array.isArray(props.service.nodes) ? props.service.nodes : []
  return nodes.filter(node => node?.agent_id && (node.online === false || ['offline', 'missing', 'failed'].includes(node.state)))
})

function nodeActionLabel(node) {
  const name = node.name || findAgentName(node.agent_id, props.agents)
  if (!name) return t('serviceCenter.healthStrip.openNode')
  return t(needsUpgrade.value ? 'serviceCenter.healthStrip.upgradeNamed' : 'serviceCenter.healthStrip.openNamed', { node: name })
}

const isParallelCutover = computed(() => props.service?.cutover?.mode === 'parallel')
const canCompleteCutover = computed(() => (
  guidance.value.key === 'cutover' || (guidance.value.key === 'oldEntryOffline' && props.service.cutover.awaiting_completion === true)
))
const clientNeedsCheck = computed(() => (
  props.service.client_check?.stale && !['deleting', 'disabled'].includes(guidance.value.key)
))
const canRetry = computed(() => serviceCanRetry(props.service))
const canDiagnose = computed(() => canWrite.value && serviceCanDiagnose(props.service))

const showFailureBanner = computed(() => (
  !needsUpgrade.value
  && ['failed', 'degraded', 'blocked'].includes(props.service?.status)
))

// Match the primary status. The upgrade action lives in the node links above.
const issues = computed(() => {
  if (guidance.value.key === 'deleting') return ['deleting']
  if (guidance.value.key === 'disabled') return []
  const list = []
  if (needsUpgrade.value) list.push('upgrade')
  if (props.service?.cutover) list.push('cutover')
  if (showFailureBanner.value) list.push('failure')
  return list
})

const visibleIssues = computed(() => (
  showAllIssues.value ? issues.value : issues.value.slice(0, 1)
).filter(issue => issue !== 'upgrade'))
const failureVisible = computed(() => visibleIssues.value.includes('failure'))
const cutoverVisible = computed(() => visibleIssues.value.includes('cutover'))

// Retry is one operation for the whole service: show it once, where the text
// asks for it. The page hides its own menu entry meanwhile.
const retryPlace = computed(() => {
  if (!canWrite.value) return ''
  if (visibleIssues.value.includes('deleting')) return 'deleting'
  if (cutoverVisible.value && props.service.cutover.last_error) return 'cutover'
  if (canRetry.value && (failureVisible.value || guidance.value.key === 'applyError')) return 'failure'
  return ''
})
const showsRetry = computed(() => Boolean(retryPlace.value))
defineExpose({ showsRetry })

// One place to run a probe: next to the problem, or on the healthy path.
const diagnoseInConclusion = computed(() => (
  canDiagnose.value && (failureVisible.value || ['danger', 'warning'].includes(guidance.value.tone))
))

// Reported reason of the failure, next to the fix. A failure folded behind
// "more notices" keeps its reason folded as well.
const failureReason = computed(() => {
  const { service } = props
  if (['deleting', 'disabled'].includes(guidance.value.key)) return ''
  if (guidance.value.issuance?.certificate_id) return guidance.value.issuance.message || ''
  if (showFailureBanner.value) {
    if (!failureVisible.value) return ''
    if (service.status_reason) return service.status_reason
  }
  if (service.certificate?.state === 'error' && service.certificate.last_error) return service.certificate.last_error
  const failed = (service.nodes || []).find(node => nodeSyncState(node) === 'failed')
  return failed?.message || formatListenErrorSummary(failed?.listen_error, t) || ''
})

const troubleshootingGuide = computed(() => {
  if (!showFailureBanner.value) return null
  return getTroubleshootingGuide({
    status_reason: props.service?.status_reason,
    error: props.service?.certificate?.last_error || props.service?.cutover?.last_error
  }, { t, locale: locale.value })
})

const listenErrorText = computed(() => formatListenErrorSummary(props.service?.listen_error, t))
const hasFailureNotes = computed(() => Boolean(
  failureReason.value
  || (failureVisible.value && (listenErrorText.value || props.service.listen_error?.command || troubleshootingGuide.value))
))
const performanceHint = computed(() => {
  // The hint quotes the probe latency, so it needs the same evidence.
  if (['deleting', 'disabled'].includes(guidance.value.key) || !serviceBackendLatency(props.service, t)) return null
  return props.service.performance_hint || props.service.path?.performance_hint || null
})
const performanceHintText = computed(() => formatPerformanceHintMessage(performanceHint.value, t))
const canTuneRelayListener = computed(() => canWrite.value && Boolean(performanceHint.value?.listener_id && performanceHint.value?.listener_agent_id))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const certIsPrimary = computed(() => ['certError', 'certificate'].includes(guidance.value.key))
const certificateRoute = computed(() => serviceCertificateRoute(props.service, props.timeContext))
const issuanceRoute = computed(() => {
  const certificate = guidance.value.issuance
  return certificate?.certificate_id ? serviceCertificateRoute({ ...props.service, certificate }, props.timeContext) : null
})
// Expired or about to expire while something else (or nothing) is the headline.
// Either way the conclusion has the certificate link, so the details leave it out.
const certNotice = computed(() => (certIsPrimary.value ? null : serviceCertificateNotice(props.service, t)))
const certNeedsAction = computed(() => certIsPrimary.value || Boolean(certNotice.value))
const showCertFact = computed(() => !certNeedsAction.value && certInfo.value.applicable && certInfo.value.state !== 'unknown')
const guideAction = computed(() => {
  const action = troubleshootingGuide.value?.action
  if (action?.to === '/certs' && certNeedsAction.value) return null
  if (action?.to?.startsWith('/agents') && affectedNodes.value.length) return null
  return action
})

async function applyRelayTuning(patch, key) {
  if (!canTuneRelayListener.value || tuningRelay.value) return
  tuningRelay.value = key
  try {
    await updateRelayListener(performanceHint.value.listener_agent_id, performanceHint.value.listener_id, patch)
    messageStore.success(t('serviceCenter.overview.relayUpdatedToast'))
    emit('refresh')
  } catch {
    messageStore.error(t('serviceCenter.overview.relayUpdateFailedToast'))
  } finally {
    tuningRelay.value = ''
  }
}

const hasUnhealthyNode = computed(() => {
  const nodes = Array.isArray(props.service?.nodes) ? props.service.nodes : []
  return nodes.some((node) => (
    node?.online === false
    || ['failed', 'offline', 'blocked', 'missing'].includes(node?.state)
    || node?.blocked === 'needs_upgrade'
  ))
})

const isPathHealthy = computed(() => (
  props.service?.status === 'active'
  && issues.value.length === 0
  && (!certInfo.value.applicable || certInfo.value.state === 'ready')
  && !hasUnhealthyNode.value
  && guidance.value.tone === 'success'
  && reachability.value?.tone !== 'danger'
))

const serviceTags = computed(() => (
  Array.isArray(props.service?.tags) ? props.service.tags.filter(Boolean) : []
))

const facts = computed(() => {
  const { service } = props
  const rows = [
    { id: 'id', label: t('serviceCenter.fields.id'), value: `#${service.id}` },
    { id: 'revision', label: t('serviceCenter.fields.revision'), value: `r${service.revision || 1}` }
  ]
  const listeners = serviceRelayListenerIds(service)
  if (listeners.length) {
    rows.push({ id: 'relay', label: t('serviceCenter.resources.relayTitle'), value: listeners.map(id => `#${id}`).join(', ') })
  }
  return rows
})

const alertCoverage = computed(() => {
  if (!Array.isArray(props.alertChannels)) {
    return { known: false, coveredCount: 0, telegramCount: 0 }
  }
  const relevantEvents = new Set([
    'service.backend_unhealthy',
    'service.backend_recovered',
    'node.offline',
    'node.recovered'
  ])
  if (props.service?.kind === 'web' && String(props.service?.entry?.frontend_url || '').toLowerCase().startsWith('https://')) {
    relevantEvents.add('cert.expiring')
    relevantEvents.add('cert.renewal_failed')
  }
  const covered = props.alertChannels.filter((ch) => {
    if (!ch || ch.enabled === false) return false
    if (!Array.isArray(ch.events) || ch.events.length === 0) return true
    return ch.events.some((ev) => ev === '*' || relevantEvents.has(ev))
  })
  const telegramCount = covered.filter((ch) => String(ch.type || '').toLowerCase() === 'telegram').length
  return {
    known: true,
    coveredCount: covered.length,
    telegramCount
  }
})

function resourceKindLabel(kind) {
  const key = `serviceCenter.resourceKinds.${kind}`
  const translated = t(key)
  return translated === key ? t('serviceCenter.resourceKinds.resource') : translated
}
</script>

<style scoped>
.svc-overview {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}

.svc-overview__columns {
  display: grid;
  grid-template-columns: minmax(0, 1.75fr) minmax(17.5rem, 1fr);
  gap: var(--space-5);
  min-width: 0;
}

.svc-overview__reason {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: start;
  gap: var(--space-2);
  margin: var(--space-1) 0 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  line-height: 1.6;
}

.svc-overview__reason[data-tone="danger"] {
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-overview__reason[data-tone="warning"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-overview__reason p { margin: 0; }
.svc-overview__reason ul,
.svc-overview__reason ol {
  margin: var(--space-1) 0;
  padding-inline-start: var(--space-5);
  color: var(--color-text-secondary);
}
.svc-overview__reason li + li { margin-top: var(--space-1); }

.svc-overview summary {
  width: fit-content;
  max-width: 100%;
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.svc-overview summary:hover,
.svc-overview summary:focus-visible { color: var(--color-primary); }

.svc-overview__tuning {
  margin-top: var(--space-3);
  padding: var(--space-2-5) var(--space-3-5);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-warning-border);
  background: var(--color-warning-50);
}

.svc-overview__tuning summary {
  color: var(--color-warning-text);
}

.svc-overview__actions,
.svc-overview__group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-overview__actions { margin-top: var(--space-2); }
.svc-overview__actions :deep(.btn) {
  max-width: 100%;
  white-space: normal;
  height: auto;
  overflow-wrap: break-word;
  word-break: normal;
  text-align: start;
}

.svc-overview__next > .btn--secondary:first-child,
.svc-overview__next > .svc-overview__group:first-child > .btn--secondary:first-child {
  border-color: var(--color-primary-200);
  color: var(--color-primary);
  background-color: var(--color-primary-subtle);
  font-weight: var(--font-semibold);
  box-shadow: none;
}

.svc-overview__next .btn--secondary:hover:not(:disabled) {
  border-color: var(--color-primary-300);
  background-color: var(--color-primary-100);
}

/* Only the groups of the action row flow with the other buttons. */
.svc-overview__actions > .svc-overview__group { display: contents; }
.svc-overview__actions:not(:has(> button, > a, > .svc-overview__group > *)) { display: none; }

.svc-overview__link {
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.svc-overview__link:hover { text-decoration: underline; text-underline-offset: 3px; }
.svc-overview__runtime :deep(.section-block__header) { align-items: center; }
.svc-overview__runtime :deep(.section-block__actions) { gap: 0; margin-inline-end: calc(-1 * var(--space-2-5)); }

.svc-overview__facts [data-tone="danger"] { color: var(--color-danger-text); }
.svc-overview__facts [data-tone="warning"] { color: var(--color-warning-text); }

.svc-overview__tuning p,
.svc-overview__verify p {
  margin: var(--space-2) 0 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.svc-overview__facts {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  margin: 0;
}

.svc-overview__facts > div {
  display: grid;
  grid-template-columns: clamp(7rem, 22%, 14rem) minmax(0, 1fr);
  gap: var(--space-4);
  align-items: baseline;
}

.svc-overview dt,
.svc-overview__muted { color: var(--color-text-tertiary); }
.svc-overview dd { margin: 0; }
.svc-overview dd.svc-overview__group { column-gap: var(--space-3); row-gap: var(--space-1); }
.svc-overview__verify { max-width: 44rem; }
.svc-overview__verify p { font-size: var(--text-xs); }

@media (max-width: 1100px) {
  .svc-overview__columns { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 700px) {
  .svc-overview,
  .svc-overview__columns { gap: var(--space-4); }
  .svc-overview__link { padding-block: var(--space-1); }
  .svc-overview summary { padding-block: var(--space-1-5); }
  .svc-overview__runtime :deep(.section-block__header) { gap: 0; }
  .svc-overview__runtime :deep(.section-block__actions) { margin-inline: calc(-1 * var(--space-2-5)); }
  .svc-overview__runtime :deep(.section-block__actions .btn) { padding-inline: var(--space-2); }
  .svc-overview__runtime :deep(.section-block__actions .btn [aria-hidden]) { display: none; }
  .svc-overview__facts > div { grid-template-columns: minmax(0, 1fr); gap: 2px; }
  .svc-overview__facts > div + div { border-top: 1px solid var(--color-border-subtle); padding-top: var(--space-2); }
}

@media (max-width: 430px) {
  .svc-overview__next :deep(.btn) { flex: 1 1 auto; }
}
</style>

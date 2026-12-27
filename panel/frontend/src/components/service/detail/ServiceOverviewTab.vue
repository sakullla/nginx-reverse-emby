<template>
  <div class="svc-overview" data-testid="service-overview-tab">
    <ServiceHealthStrip
      :service="service"
      :guidance="guidance"
      :path-healthy="isPathHealthy"
      :traffic-stats-enabled="trafficStatsEnabled"
      @activity="$emit('open-tab', 'activity')"
    >
      <template #actions>
        <button
          v-if="['waiting', 'saved', 'deleting'].includes(guidance.key)"
          type="button"
          class="svc-overview__link"
          data-testid="health-sync-progress"
          @click="$emit('show-check', 'sync')"
        >
          {{ t('serviceCenter.healthStrip.syncProgress') }}
        </button>
        <RouterLink
          v-else-if="certIsPrimary"
          class="svc-overview__link"
          :to="certificateRoute"
          data-testid="overview-open-certificate"
        >{{ t('serviceCenter.guide.viewCert') }}</RouterLink>
        <span v-else-if="['backendHealth', 'backendUnknown'].includes(guidance.key)" data-testid="health-attention-backend-health">
          <button v-if="service.options?.health_check" type="button" class="svc-overview__link" @click="$emit('monitoring')">
            {{ t('serviceCenter.healthStrip.seeReport') }}
          </button>
          <button v-else type="button" class="svc-overview__link" @click="$emit('open-tab', 'diagnostics')">
            {{ t('serviceCenter.detail.tabs.diagnostics') }}
          </button>
        </span>
        <span v-else-if="guidance.key === 'probe'" data-testid="health-attention-probe">
          <button type="button" class="svc-overview__link" @click="$emit('edit')">{{ t('serviceCenter.guide.editTarget') }}</button>
        </span>
        <span v-else-if="guidance.key === 'unverified'" data-testid="health-attention-verify">
          <button type="button" class="svc-overview__link" @click="$emit('show-check', 'client')">{{ t('serviceCenter.guide.verify') }}</button>
        </span>
        <span v-if="clientNeedsCheck" data-testid="health-attention-client-check">
          <button type="button" class="svc-overview__link" :title="t('serviceCenter.clientCheck.stale')" @click="$emit('show-check', 'client')">
            {{ t('serviceCenter.healthStrip.recheck') }}
          </button>
        </span>
      </template>

      <div
        v-if="affectedNodes.length"
        class="svc-overview__links"
        :data-testid="needsUpgrade ? 'overview-needs-upgrade-banner' : undefined"
      >
        <RouterLink
          v-for="(node, index) in affectedNodes"
          :key="node.agent_id || index"
          class="svc-overview__link"
          :to="node.agent_id ? serviceAgentRoute(service, node.agent_id) : '/agents'"
          :data-testid="needsUpgrade ? 'overview-upgrade-link' : 'overview-node-link'"
        >
          {{ node.name || findAgentName(node.agent_id, agents) || t('serviceCenter.healthStrip.openNode') }}
          <span class="i-ph-arrow-right" aria-hidden="true" />
        </RouterLink>
      </div>
      <div v-if="visibleIssues.length || issues.length > 1" class="svc-overview__issues">
        <template v-for="issue in visibleIssues" :key="issue">
          <div v-if="issue === 'deleting'" class="svc-overview__issue" data-testid="overview-deleting-banner">
            <p v-if="service.deletion?.retained?.length">{{ t('serviceCenter.delete.retainedTitle') }}</p>
            <ul v-if="service.deletion?.retained?.length">
              <li v-for="(item, idx) in service.deletion.retained" :key="idx">
                <strong>{{ resourceKindLabel(item.kind) }}</strong>
                <span v-if="item.id"> (#{{ item.id }})</span> · {{ item.reason }}
              </li>
            </ul>
            <BaseButton
              variant="secondary"
              size="sm"
              :loading="retrying"
              data-testid="overview-deleting-retry"
              @click="$emit('retry')"
            >{{ t('serviceCenter.actions.retry') }}</BaseButton>
          </div>
          <div v-else-if="issue === 'cutover'" class="svc-overview__issue" data-testid="overview-cutover-banner">
            <div class="svc-overview__cutover">
              <span>
                {{ findAgentName(service.cutover.from_agent_id, agents) || '—' }}
                <span class="svc-overview__muted">{{ service.cutover.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}</span>
              </span>
              <span class="i-ph-arrow-right" aria-hidden="true"></span>
              <span>
                {{ findAgentName(service.cutover.to_agent_id, agents) || '—' }}
                <span v-if="['cutover', 'automatic', 'switching'].includes(guidance.key)" class="svc-overview__muted">
                  {{ service.cutover.new_entry_ready ? t('serviceCenter.cutover.newReady') : t('serviceCenter.cutover.newPreparing') }}
                </span>
              </span>
            </div>
            <details v-if="service.cutover.last_error">
              <summary>{{ t('serviceCenter.guide.techReason') }}</summary>
              {{ service.cutover.last_error }}
            </details>
            <div v-if="isParallelCutover && service.cutover.old_entry_serving" class="svc-overview__links">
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
                :disabled="completingCutover"
                data-testid="cutover-cancel-btn"
                @click="$emit('cancel-cutover')"
              >{{ t('serviceCenter.cutover.cancelBtn') }}</BaseButton>
            </div>
            <BaseButton
              v-else-if="service.cutover.last_error"
              variant="secondary"
              size="sm"
              :loading="retrying"
              data-testid="cutover-retry-btn"
              @click="$emit('retry')"
            >{{ t('serviceCenter.actions.retry') }}</BaseButton>
          </div>
          <div v-else-if="issue === 'failure'" class="svc-overview__issue" data-testid="overview-status-banner">
            <p v-if="listenErrorText" data-testid="overview-listen-error">{{ listenErrorText }}</p>
            <details v-if="troubleshootingGuide || technicalReason || service.listen_error?.command">
              <summary>{{ troubleshootingGuide?.title || t('serviceCenter.guide.techReason') }}</summary>
              <p v-if="technicalReason">{{ technicalReason }}</p>
              <CopyField
                v-if="service.listen_error?.command"
                :value="service.listen_error.command"
                :label="t('serviceCenter.diagnostics.actions.copyCommand')"
                mono
              />
              <ol v-if="troubleshootingGuide" data-testid="overview-troubleshooting-guide">
                <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
              </ol>
              <RouterLink v-if="guideAction" class="svc-overview__link" :to="guideAction.to">
                {{ guideAction.label }}
              </RouterLink>
            </details>
            <div class="svc-overview__links">
              <BaseButton
                v-if="canRetry && !hasCutoverRetry"
                variant="secondary"
                size="sm"
                :loading="retrying"
                data-testid="overview-retry-btn"
                @click="$emit('retry')"
              >{{ t('serviceCenter.actions.retry') }}</BaseButton>
              <BaseButton v-if="canDiagnose" variant="ghost" size="sm" data-testid="overview-open-diagnostics" @click="$emit('check')">
                {{ t('serviceCenter.actions.runDiagnostics') }}
              </BaseButton>
            </div>
          </div>
        </template>
        <button
          v-if="issues.length > 1"
          type="button"
          class="svc-overview__link"
          :aria-expanded="showAllIssues"
          data-testid="overview-more-issues"
          @click="showAllIssues = !showAllIssues"
        >
          {{ showAllIssues ? t('serviceCenter.overview.fewerIssues') : t('serviceCenter.overview.moreIssues', { count: issues.length - 1 }) }}
        </button>
      </div>
    </ServiceHealthStrip>

    <SectionCard
      :title="t('serviceCenter.overview.runtimeTitle')"
      heading-tag="h3"
      class="svc-overview__runtime"
      data-testid="overview-runtime-card"
    >
      <template #actions>
        <div class="svc-overview__runtime-actions">
          <span v-if="transportInfo.label" data-testid="overview-transport-badge">{{ transportInfo.label }}</span>
          <span v-else data-testid="overview-path-badge">{{ pathInfo.label }}</span>
          <span
            v-if="transportInfo.rttMs"
            :title="t('serviceCenter.overview.rttLabel')"
            :data-tone="transportInfo.rttMs >= 150 ? 'warning' : undefined"
            data-testid="overview-rtt-badge"
          >{{ transportInfo.rttMs }} ms</span>
          <BaseButton
            v-if="canDiagnose && !visibleIssues.includes('failure')"
            variant="ghost"
            size="sm"
            data-testid="overview-diagnostics-shortcut"
            @click="$emit('check')"
          >
            <span class="i-ph-pulse" aria-hidden="true"></span>
            {{ t('serviceCenter.actions.runDiagnostics') }}
          </BaseButton>
        </div>
      </template>

      <ServiceTopologyDiagram :service="service" :agents="agents" embedded />

      <details
        v-if="performanceHint"
        class="svc-overview__tuning"
        data-testid="overview-performance-hint"
      >
        <summary>{{ t('serviceCenter.overview.performanceHintTitle') }}</summary>
        <p>{{ performanceHintText }}</p>
        <div v-if="canTuneRelayListener" class="svc-overview__links">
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

      <div
        v-if="showCertSignal || reachability"
        class="svc-overview__signals"
        data-testid="overview-health-signals"
      >
        <div v-if="showCertSignal" class="svc-overview__signal" data-testid="overview-cert-status">
          <span class="svc-overview__label">{{ t('serviceCenter.fields.certificate') }}</span>
          <span :data-tone="certInfo.tone">{{ certInfo.label }}</span>
          <RouterLink class="svc-overview__link" :to="certificateRoute" data-testid="overview-open-certificate">
            {{ t('serviceCenter.guide.viewCert') }}
          </RouterLink>
        </div>

        <div v-if="reachability" class="svc-overview__signal" data-testid="overview-reachability">
          <span class="svc-overview__label">{{ t('serviceCenter.overview.reachabilityLabel') }}</span>
          <span :data-tone="reachability.tone">{{ reachability.label }}</span>
          <span v-if="reachability.checkedAt" class="svc-overview__muted">{{ formatServiceTimestamp(reachability.checkedAt, locale) }}</span>
        </div>
      </div>

      <!-- Footer utility bar: Collapsible client verification + quick observability links -->
      <div class="svc-overview__runtime-footer">
        <button
          v-if="verifyCommand"
          type="button"
          class="svc-overview__link"
          :aria-expanded="verifyOpen ? 'true' : 'false'"
          :aria-controls="verifyPanelId"
          data-testid="overview-verify-toggle"
          @click="verifyOpen = !verifyOpen"
        >
          <span
            class="svc-overview__disclosure-icon i-ph-caret-right"
            :class="{ 'svc-overview__disclosure-icon--open': verifyOpen }"
            aria-hidden="true"
          ></span>
          {{ t('serviceCenter.overview.verifyCollapse') }}
        </button>

        <div class="svc-overview__links">
          <BaseButton
            variant="ghost"
            size="sm"
            :to="{ path: '/logs', query: { service_id: String(service.id), ...timeContext } }"
            data-testid="overview-logs-link"
          >
            <span class="i-ph-list-magnifying-glass" aria-hidden="true"></span>
            {{ t('serviceCenter.links.viewAccessLogs') }}
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            :to="{ path: '/notifications', query: { service_id: String(service.id), ...timeContext } }"
            data-testid="overview-alerts-link"
          >
            <span class="i-ph-bell" aria-hidden="true"></span>
            {{ t('serviceCenter.links.viewAlerts') }}
          </BaseButton>
        </div>
      </div>

      <div
        v-if="verifyCommand"
        v-show="verifyOpen"
        :id="verifyPanelId"
        class="svc-overview__verify-body"
      >
        <CopyField
          :value="verifyCommand"
          :label="t('serviceCenter.overview.verifyCommandLabel')"
          mono
          data-testid="overview-verify-command"
        />
        <p class="svc-overview__hint">{{ t('serviceCenter.overview.externalVerifyHint') }}</p>
      </div>
    </SectionCard>

    <slot name="monitoring" />

    <SectionCard
      :title="t('serviceCenter.overview.metaTitle')"
      heading-tag="h3"
      padding="sm"
      class="svc-overview__info"
      data-testid="overview-summary-card"
    >
      <template #actions>
        <span class="svc-overview__ref tabular-nums">
          #{{ service.id }} · {{ t('serviceCenter.overview.revisionShort', { rev: service.revision || 1 }) }}
        </span>
      </template>
      <dl class="svc-overview__facts">
        <div>
          <dt>{{ t('serviceCenter.fields.kind') }}</dt>
          <dd>{{ kindDisplay }}</dd>
        </div>
        <div v-if="serviceTags.length">
          <dt>{{ t('serviceCenter.fields.tags') }}</dt>
          <dd class="svc-overview__tags">
            <RouterLink
              v-for="tag in serviceTags"
              :key="tag"
              class="svc-overview__link"
              :to="{ name: 'services', query: { tag } }"
              :title="t('serviceCenter.filters.filterByTag', { tag })"
            >#{{ tag }}</RouterLink>
          </dd>
        </div>
        <div v-if="service.updated_at">
          <dt>{{ t('serviceCenter.fields.updatedAt') }}</dt>
          <dd class="svc-overview__timestamp">{{ updatedAtDisplay }}</dd>
        </div>
      </dl>
      <section class="svc-overview__alerts" data-testid="overview-alerts-card">
        <div class="svc-overview__coverage">
          <h4>{{ t('serviceCenter.overview.alertsCard.title') }}</h4>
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
        </div>
        <div class="svc-overview__links">
          <RouterLink
            class="svc-overview__link"
            :to="{ path: '/notifications', query: { view: 'channels', service_id: String(service.id), ...timeContext } }"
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
        </div>
      </section>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseButton, CopyField, SectionCard } from '../../base'
import ServiceHealthStrip from './ServiceHealthStrip.vue'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { serviceReachability } from './serviceHealth.js'
import { useI18n } from '../../../i18n'
import { updateRelayListener } from '../../../api'
import { messageStore } from '../../../stores/messages.js'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import { formatListenErrorSummary, formatPerformanceHintMessage } from '../serviceBackendMessages.js'
import {
  serviceAgentRoute,
  findAgentName,
  formatServiceTimestamp,
  serviceCanDiagnose,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceCertificateRoute,
  serviceGuidance,
  serviceConnectivityCommand,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  servicePathInfo,
  servicePortModeLabel,
  serviceTransportInfo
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

const verifyOpen = ref(false)
const verifyPanelId = `svc-overview-verify-${useId()}`
const showAllIssues = ref(false)
const tuningRelay = ref('')

const verifyCommand = computed(() => serviceConnectivityCommand(props.service, props.agents))
const reachability = computed(() => serviceReachability(props.service, t))

const guidance = computed(() => serviceGuidance(props.service, t, locale.value))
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

const isParallelCutover = computed(() => props.service?.cutover?.mode === 'parallel')
const canCompleteCutover = computed(() => guidance.value.key === 'cutover')
const hasCutoverRetry = computed(() => (
  props.service.cutover?.last_error && !(isParallelCutover.value && props.service.cutover.old_entry_serving)
))
const clientNeedsCheck = computed(() => (
  props.service.client_check?.stale && !['deleting', 'disabled'].includes(guidance.value.key)
))
const canRetry = computed(() => serviceCanRetry(props.service))
const canDiagnose = computed(() => serviceCanDiagnose(props.service))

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
const technicalReason = computed(() => props.service.status_reason || props.service.certificate?.last_error || '')

const troubleshootingGuide = computed(() => {
  if (!showFailureBanner.value) return null
  return getTroubleshootingGuide({
    status_reason: props.service?.status_reason,
    error: props.service?.certificate?.last_error || props.service?.cutover?.last_error
  }, { t, locale: locale.value })
})

const pathInfo = computed(() => servicePathInfo(props.service, t))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))
const listenErrorText = computed(() => formatListenErrorSummary(props.service?.listen_error, t))
const performanceHint = computed(() => {
  if (['deleting', 'disabled'].includes(guidance.value.key)) return null
  return props.service.performance_hint || props.service.path?.performance_hint || null
})
const performanceHintText = computed(() => formatPerformanceHintMessage(performanceHint.value, t))
const canTuneRelayListener = computed(() => Boolean(performanceHint.value?.listener_id && performanceHint.value?.listener_agent_id))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const certIsPrimary = computed(() => ['certError', 'certificate'].includes(guidance.value.key))
const certificateRoute = computed(() => serviceCertificateRoute(props.service, props.timeContext))
const showCertSignal = computed(() => !certIsPrimary.value && certInfo.value.applicable && certInfo.value.state !== 'unknown')
const guideAction = computed(() => {
  const action = troubleshootingGuide.value?.action
  if (action?.to === '/certs' && (certIsPrimary.value || showCertSignal.value)) return null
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
  && ['confirmed', 'unverified', 'stale'].includes(guidance.value.key)
  && reachability.value?.tone !== 'danger'
))

const kindDisplay = computed(() => {
  const base = serviceKindLabel(props.service, t)
  const portMode = servicePortModeLabel(props.service, t)
  return portMode ? `${base} · ${portMode}` : base
})

const serviceTags = computed(() => (
  Array.isArray(props.service?.tags) ? props.service.tags.filter(Boolean) : []
))

const updatedAtDisplay = computed(() => formatServiceTimestamp(props.service?.updated_at, locale.value))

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
.svc-overview,
.svc-overview__issues,
.svc-overview__issue {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-overview {
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}

.svc-overview__issues,
.svc-overview__issue {
  justify-items: start;
  gap: var(--space-2);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.svc-overview__issues { margin-top: var(--space-1); }
.svc-overview__issue { width: 100%; }
.svc-overview__issue ul,
.svc-overview__issue ol {
  margin: var(--space-1) 0;
  padding-inline-start: var(--space-5);
}

.svc-overview__issue li + li { margin-top: var(--space-1); }
.svc-overview__issue details { max-width: 100%; }
.svc-overview__issue p,
.svc-overview__tuning p,
.svc-overview__hint {
  margin: var(--space-1) 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.svc-overview summary {
  width: fit-content;
  max-width: 100%;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-overview summary:hover,
.svc-overview summary:focus-visible { color: var(--color-primary); }

.svc-overview__link {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: var(--space-1);
  border: 0;
  padding: 0;
  min-height: 1.625rem;
  margin-block: -2px;
  max-width: 100%;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  overflow-wrap: anywhere;
  cursor: pointer;
}

.svc-overview__link:hover { text-decoration: underline; text-underline-offset: 3px; }
.svc-overview__runtime :deep(.section-block__header) { flex-wrap: wrap; align-items: center; }
.svc-overview__runtime :deep(.section-block__actions) { justify-content: flex-start; }
.svc-overview__runtime-actions,
.svc-overview__cutover,
.svc-overview__signals,
.svc-overview__signal,
.svc-overview__runtime-footer,
.svc-overview__links,
.svc-overview__tags,
.svc-overview__alerts,
.svc-overview__coverage {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  min-width: 0;
}

.svc-overview__cutover {
  display: grid;
  grid-template-columns: minmax(0, auto) auto minmax(0, auto);
  color: var(--color-text-primary);
}

.svc-overview__cutover > span:not([aria-hidden]) { display: flex; flex-wrap: wrap; gap: 0 var(--space-2); align-items: center; }
.svc-overview__cutover [aria-hidden] { color: var(--color-text-muted); }
.svc-overview__runtime-actions,
.svc-overview__coverage,
.svc-overview__signals { color: var(--color-text-secondary); }
.svc-overview__runtime-actions,
.svc-overview__muted,
.svc-overview__label,
.svc-overview__hint,
.svc-overview__ref,
.svc-overview__timestamp { font-size: var(--text-xs); }
.svc-overview__muted,
.svc-overview__label,
.svc-overview dt { color: var(--color-text-tertiary); }
.svc-overview__ref {
  font-family: var(--font-mono);
  color: var(--color-text-muted);
  opacity: 0.78;
}
.svc-overview__timestamp {
  color: var(--color-text-muted);
}

.svc-overview [data-tone="danger"] { color: var(--color-danger); }
.svc-overview [data-tone="warning"] { color: var(--color-warning); }
.svc-overview [data-tone="success"] { color: var(--color-success); }
.svc-overview__tuning p { margin-bottom: var(--space-2); }
.svc-overview__signals { column-gap: var(--space-6); }
.svc-overview__signal { column-gap: var(--space-2); }
.svc-overview__alerts,
.svc-overview__runtime-footer {
  justify-content: space-between;
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-3);
}

.svc-overview__runtime-footer .svc-overview__links { margin-inline-start: auto; column-gap: 0; }
.svc-overview__disclosure-icon { transition: transform var(--duration-fast) var(--ease-default); }
.svc-overview__disclosure-icon--open { transform: rotate(90deg); }
.svc-overview__verify-body { min-width: 0; }

.svc-overview__facts {
  margin: 0;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  gap: var(--space-4);
}

.svc-overview dt { font-size: var(--text-xs); }
.svc-overview dd { margin: var(--space-1) 0 0; }
.svc-overview__coverage h4 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

@media (max-width: 700px) {
  .svc-overview { gap: var(--space-3); }
  .svc-overview__link { min-height: 2.25rem; margin-block: -4px; }
  .svc-overview summary { padding-block: var(--space-1-5); }
  .svc-overview__runtime :deep(.section-block__header) { gap: var(--space-1); }
  .svc-overview__runtime :deep(.section-block__body) { gap: var(--space-3); }
  .svc-overview__runtime-footer .svc-overview__links { margin-inline-start: 0; }
  .svc-overview__facts { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
  .svc-overview__facts > div { display: grid; grid-template-columns: 28% minmax(0, 1fr); align-items: baseline; }
  .svc-overview dd { margin: 0; }
  .svc-overview__alerts { gap: var(--space-2); }
}
</style>

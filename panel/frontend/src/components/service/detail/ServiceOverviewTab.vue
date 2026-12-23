<template>
  <div class="svc-overview" data-testid="service-overview-tab">
    <!-- Prioritized issue banners (one at a time; remaining fold behind "N more") -->
    <div v-if="issues.length" class="svc-overview__issues">
      <template v-for="(issue, index) in issues" :key="issue">
        <template v-if="index === 0 || showAllIssues">
          <!-- Blocked / needs upgrade -->
          <BaseCallout
            v-if="issue === 'upgrade'"
            tone="warning"
            :title="t('serviceCenter.needsUpgrade.bannerTitle')"
            data-testid="overview-needs-upgrade-banner"
          >
            <p class="svc-overview__callout-body">
              {{ t('serviceCenter.needsUpgrade.bannerBody', { nodes: upgradeNodeNames }) }}
            </p>
            <template #actions>
              <BaseButton variant="secondary" size="sm" :to="upgradeGuideRoute" data-testid="overview-upgrade-link">
                {{ t('serviceCenter.needsUpgrade.viewGuide') }}
              </BaseButton>
            </template>
          </BaseCallout>

          <!-- Deleting -->
          <BaseCallout
            v-else-if="issue === 'deleting'"
            tone="warning"
            :title="t('serviceCenter.deleting.bannerTitle')"
            data-testid="overview-deleting-banner"
          >
            <p class="svc-overview__callout-body">{{ t('serviceCenter.deleting.bannerBody') }}</p>
            <ul v-if="service.deletion?.retained?.length" class="svc-overview__bullet-list">
              <li v-for="(item, idx) in service.deletion.retained" :key="idx">
                <strong>{{ resourceKindLabel(item.kind) }}</strong>
                <span v-if="item.id"> ({{ item.id }})</span>: {{ item.reason }}
              </li>
            </ul>
            <template #actions>
              <BaseButton
                variant="secondary"
                size="sm"
                :loading="retrying"
                data-testid="overview-deleting-retry"
                @click="$emit('retry')"
              >
                {{ t('serviceCenter.actions.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>

          <!-- Entry cutover -->
          <BaseCallout
            v-else-if="issue === 'cutover'"
            :tone="guidance.tone"
            :title="cutoverTitle"
            data-testid="overview-cutover-banner"
          >
            <p class="svc-overview__cutover-line">
              <span>{{ findAgentName(service.cutover.from_agent_id, agents) || '—' }}</span>
              <BaseBadge tone="neutral" size="sm">
                {{ service.cutover.old_entry_serving ? t('serviceCenter.cutover.oldServing') : t('serviceCenter.cutover.oldStopping') }}
              </BaseBadge>
              <span class="svc-overview__arrow" aria-hidden="true">→</span>
              <span>{{ findAgentName(service.cutover.to_agent_id, agents) || '—' }}</span>
              <BaseBadge
                v-if="['cutover', 'automatic', 'switching'].includes(guidance.key)"
                :tone="service.cutover.new_entry_ready ? 'success' : 'primary'"
                size="sm"
              >
                {{ service.cutover.new_entry_ready ? t('serviceCenter.cutover.newReady') : t('serviceCenter.cutover.newPreparing') }}
              </BaseBadge>
            </p>
            <details v-if="service.cutover.last_error" class="svc-overview__error-line">
              <summary>{{ t('serviceCenter.guide.techReason') }}</summary>
              {{ service.cutover.last_error }}
            </details>
            <p v-else-if="canCompleteCutover || guidance.key === 'automatic'" class="svc-overview__callout-body">
              {{ canCompleteCutover ? t('serviceCenter.cutover.parallelHelp') : t('serviceCenter.cutover.replaceHelp') }}
            </p>
            <template #actions>
              <template v-if="isParallelCutover && service.cutover.old_entry_serving">
                <BaseButton
                  v-if="canCompleteCutover"
                  variant="primary"
                  size="sm"
                  :loading="completingCutover"
                  :disabled="cancellingCutover"
                  data-testid="cutover-complete-btn"
                  @click="$emit('complete-cutover')"
                >
                  {{ t('serviceCenter.cutover.completeBtn') }}
                </BaseButton>
                <BaseButton
                  variant="secondary"
                  size="sm"
                  :loading="cancellingCutover"
                  :disabled="completingCutover"
                  data-testid="cutover-cancel-btn"
                  @click="$emit('cancel-cutover')"
                >
                  {{ t('serviceCenter.cutover.cancelBtn') }}
                </BaseButton>
              </template>
              <BaseButton
                v-else-if="service.cutover.last_error"
                variant="secondary"
                size="sm"
                :loading="retrying"
                data-testid="cutover-retry-btn"
                @click="$emit('retry')"
              >
                {{ t('serviceCenter.actions.retry') }}
              </BaseButton>
            </template>
          </BaseCallout>

          <!-- Failure / degraded with actionable troubleshooting -->
          <BaseCallout
            v-else-if="issue === 'failure'"
            :tone="service.status === 'failed' ? 'danger' : 'warning'"
            :title="failureBannerTitle"
            data-testid="overview-status-banner"
          >
            <p v-if="listenErrorText" class="svc-overview__callout-body" data-testid="overview-listen-error">
              {{ listenErrorText }}
            </p>
            <CopyField
              v-if="service.listen_error?.command"
              :value="service.listen_error.command"
              :label="t('serviceCenter.diagnostics.actions.copyCommand')"
              mono
            />
            <details v-if="service.status_reason" class="svc-overview__callout-body">
              <summary>{{ t('serviceCenter.guide.techReason') }}</summary>
              <p>{{ service.status_reason }}</p>
            </details>
            <div v-if="troubleshootingGuide" class="svc-overview__guide" data-testid="overview-troubleshooting-guide">
              <div class="svc-overview__guide-title">{{ troubleshootingGuide.title }}</div>
              <ol class="svc-overview__guide-steps">
                <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
              </ol>
            </div>
            <template #actions>
              <BaseButton
                v-if="canRetry"
                variant="secondary"
                size="sm"
                :loading="retrying"
                data-testid="overview-retry-btn"
                @click="$emit('retry')"
              >
                {{ t('serviceCenter.actions.retry') }}
              </BaseButton>
              <BaseButton
                v-if="troubleshootingGuide?.action"
                variant="ghost"
                size="sm"
                :to="troubleshootingGuide.action.to"
              >
                {{ troubleshootingGuide.action.label }}
              </BaseButton>
              <BaseButton variant="ghost" size="sm" data-testid="overview-open-diagnostics" @click="$emit('open-tab', 'diagnostics')">
                {{ t('serviceCenter.actions.runDiagnostics') }}
              </BaseButton>
            </template>
          </BaseCallout>
        </template>
      </template>

      <button
        v-if="issues.length > 1"
        type="button"
        class="svc-overview__more-issues"
        :aria-expanded="showAllIssues ? 'true' : 'false'"
        data-testid="overview-more-issues"
        @click="showAllIssues = !showAllIssues"
      >
        {{ showAllIssues ? t('serviceCenter.overview.fewerIssues') : t('serviceCenter.overview.moreIssues', { count: issues.length - 1 }) }}
      </button>
    </div>

    <!-- Unified Runtime Path & Health Overview (single source of truth for entry, nodes, backends, cert, reachability) -->
    <SectionCard
      :title="t('serviceCenter.overview.runtimeTitle')"
      heading-tag="h3"
      class="svc-overview__runtime"
      data-testid="overview-runtime-card"
    >
      <template #actions>
        <div class="svc-overview__runtime-actions">
          <BaseBadge
            v-if="transportInfo.label"
            :tone="transportInfo.tone"
            size="sm"
            data-testid="overview-transport-badge"
          >
            {{ transportInfo.label }}
          </BaseBadge>
          <BaseBadge
            v-else
            :tone="pathInfo.tone"
            size="sm"
            data-testid="overview-path-badge"
          >
            {{ pathInfo.label }}
          </BaseBadge>
          <BaseBadge
            v-if="transportInfo.rttMs"
            :tone="transportInfo.rttMs >= 150 ? 'warning' : 'neutral'"
            size="sm"
            mono
            data-testid="overview-rtt-badge"
          >
            {{ transportInfo.rttMs }} ms
          </BaseBadge>
          <BaseBadge
            v-if="isPathHealthy"
            tone="success"
            size="sm"
            data-testid="overview-healthy-badge"
          >
            {{ t('serviceCenter.overview.pathHealthy') }}
          </BaseBadge>
          <BaseButton
            v-if="service.status !== 'deleting'"
            variant="ghost"
            size="sm"
            data-testid="overview-diagnostics-shortcut"
            @click="$emit('open-tab', 'diagnostics')"
          >
            {{ t('serviceCenter.actions.runDiagnostics') }}
          </BaseButton>
        </div>
      </template>

      <ServiceTopologyDiagram :service="service" :agents="agents" embedded />

      <!-- Weak-network performance hint with one-click relay transport tuning -->
      <BaseCallout
        v-if="performanceHint"
        :tone="performanceHint.severity === 'warning' ? 'warning' : 'info'"
        compact
        :title="t('serviceCenter.overview.performanceHintTitle')"
        data-testid="overview-performance-hint"
      >
        <p class="svc-overview__callout-body">{{ performanceHintText }}</p>
        <template v-if="canTuneRelayListener" #actions>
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
        </template>
      </BaseCallout>

      <!-- Health signals strip: Certificate + Backend reachability -->
      <div
        v-if="showCertSignal || reachability"
        class="svc-overview__signals"
        data-testid="overview-health-signals"
      >
        <div v-if="showCertSignal" class="svc-overview__signal" data-testid="overview-cert-status">
          <span class="svc-overview__label">{{ t('serviceCenter.fields.certificate') }}</span>
          <BaseBadge :tone="certInfo.tone" size="sm">{{ certInfo.label }}</BaseBadge>
          <RouterLink class="svc-overview__disclosure" :to="serviceCertificateRoute(service, props.timeContext)" data-testid="overview-open-certificate">
            {{ t('serviceCenter.guide.viewCert') }}
          </RouterLink>
        </div>

        <div v-if="reachability" class="svc-overview__signal" data-testid="overview-reachability">
          <span class="svc-overview__label">{{ t('serviceCenter.overview.reachabilityLabel') }}</span>
          <BaseBadge :tone="reachability.tone" size="sm">{{ reachability.label }}</BaseBadge>
          <span v-if="reachability.checkedAt" class="svc-overview__muted">{{ formatServiceTimestamp(reachability.checkedAt, locale) }}</span>
        </div>
      </div>

      <!-- Footer utility bar: Collapsible client verification + quick observability links -->
      <div class="svc-overview__runtime-footer">
        <button
          v-if="verifyCommand"
          type="button"
          class="svc-overview__disclosure"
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

    <!-- Bottom 2-column row: Non-duplicate concise service metadata + Recent traffic mini card -->
    <div
      class="svc-overview__bottom"
      :class="{ 'svc-overview__bottom--single': !hasTrafficSlot }"
    >
      <SectionCard
        :title="t('serviceCenter.overview.metaTitle')"
        heading-tag="h3"
        class="svc-overview__info"
        data-testid="overview-summary-card"
      >
        <template #actions>
          <span class="svc-overview__meta-id svc-overview__mono">
            #{{ service.id }} · {{ t('serviceCenter.overview.revisionShort', { rev: service.revision || 1 }) }}
          </span>
        </template>
        <dl class="svc-overview__facts" :class="{ 'svc-overview__facts--wide': !hasTrafficSlot }">
          <div class="svc-overview__fact">
            <dt>{{ t('serviceCenter.fields.kind') }}</dt>
            <dd :title="kindDisplay">{{ kindDisplay }}</dd>
          </div>
          <div class="svc-overview__fact">
            <dt>{{ t('serviceCenter.fields.tags') }}</dt>
            <dd>
              <div v-if="serviceTags.length" class="svc-overview__tags">
                <RouterLink
                  v-for="tag in serviceTags"
                  :key="tag"
                  class="svc-overview__tag"
                  :to="{ name: 'services', query: { tag } }"
                  :title="t('serviceCenter.filters.filterByTag', { tag })"
                >#{{ tag }}</RouterLink>
              </div>
              <span v-else class="svc-overview__muted">—</span>
            </dd>
          </div>
          <div class="svc-overview__fact">
            <dt>{{ t('serviceCenter.fields.updatedAt') }}</dt>
            <dd class="svc-overview__mono" :title="updatedAtDisplay">{{ updatedAtDisplay }}</dd>
          </div>
        </dl>
      </SectionCard>

      <slot name="traffic" />
    </div>

    <!-- Lightweight Alerts & Telegram notification linkage card -->
    <section
      class="svc-overview__alerts-card"
      :aria-label="t('serviceCenter.overview.alertsCard.title')"
      data-testid="overview-alerts-card"
    >
      <div class="svc-overview__alerts-body">
        <div class="svc-overview__alerts-head">
          <span class="svc-overview__alerts-icon i-ph-bell-ringing" aria-hidden="true" />
          <h3 class="svc-overview__alerts-title">{{ t('serviceCenter.overview.alertsCard.title') }}</h3>
          <BaseBadge
            v-if="alertCoverage.known"
            :tone="alertCoverage.coveredCount > 0 ? 'success' : 'warning'"
            size="sm"
            data-testid="overview-alerts-coverage-badge"
          >
            {{ alertCoverage.coveredCount > 0
              ? t('serviceCenter.overview.alertsCard.coveredBadge', { count: alertCoverage.coveredCount })
              : t('serviceCenter.overview.alertsCard.uncoveredBadge') }}
          </BaseBadge>
          <BaseBadge
            v-if="alertCoverage.known && alertCoverage.telegramCount > 0"
            tone="primary"
            size="sm"
            data-testid="overview-alerts-telegram-badge"
          >
            {{ t('serviceCenter.overview.alertsCard.telegramBadge', { count: alertCoverage.telegramCount }) }}
          </BaseBadge>
        </div>
        <p class="svc-overview__alerts-desc" data-testid="overview-alerts-desc">
          {{ alertCoverageText }}
        </p>
      </div>
      <div class="svc-overview__alerts-actions">
        <BaseButton
          variant="secondary"
          size="sm"
          :to="{ path: '/notifications', query: { view: 'channels', service_id: String(service.id), ...timeContext } }"
          data-testid="overview-alert-setup-link"
        >
          <span class="i-ph-bell" aria-hidden="true" />
          {{ alertCoverage.known && alertCoverage.coveredCount > 0
            ? t('serviceCenter.overview.alertsCard.manageAlerts')
            : t('serviceCenter.overview.alertsCard.setupAlerts') }}
        </BaseButton>
        <BaseButton
          variant="ghost"
          size="sm"
          :to="{ path: '/settings', query: { tab: 'telegram' } }"
          data-testid="overview-telegram-link"
        >
          <span class="i-ph-paper-plane-tilt" aria-hidden="true" />
          {{ t('serviceCenter.overview.alertsCard.openTelegram') }}
        </BaseButton>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, ref, useId, useSlots } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, BaseCallout, CopyField, SectionCard } from '../../base'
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
  serviceCanRetry,
  serviceCertificateInfo,
  serviceCertificateRoute,
  serviceGuidance,
  serviceConnectivityCommand,
  serviceHasNeedsUpgrade,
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
  retrying: { type: Boolean, default: false },
  completingCutover: { type: Boolean, default: false },
  cancellingCutover: { type: Boolean, default: false }
})

const emit = defineEmits(['retry', 'complete-cutover', 'cancel-cutover', 'open-tab', 'refresh'])

const slots = useSlots()
const { locale, t } = useI18n()

const verifyOpen = ref(false)
const verifyPanelId = `svc-overview-verify-${useId()}`
const showAllIssues = ref(false)
const tuningRelay = ref('')

const hasTrafficSlot = computed(() => Boolean(slots.traffic))
const verifyCommand = computed(() => serviceConnectivityCommand(props.service, props.agents))
const reachability = computed(() => serviceReachability(props.service, t))

const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const upgradeNodes = computed(() => serviceNeedsUpgradeNodes(props.service))
const upgradeNodeNames = computed(() => (
  upgradeNodes.value.map((n) => n.name || findAgentName(n.agent_id, props.agents)).join(', ')
  || findAgentName(props.service?.entry_agent_id, props.agents)
))
const upgradeGuideRoute = computed(() => {
  const targetId = upgradeNodes.value[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? serviceAgentRoute(props.service, targetId) : '/agents'
})

const isParallelCutover = computed(() => props.service?.cutover?.mode === 'parallel')
const guidance = computed(() => serviceGuidance(props.service, t, locale.value))
const canCompleteCutover = computed(() => guidance.value.key === 'cutover')
const cutoverTitle = computed(() => (
  canCompleteCutover.value
    ? t('serviceCenter.cutover.parallelTitle')
    : t('serviceCenter.cutover.replaceTitle')
))

const canRetry = computed(() => serviceCanRetry(props.service))

const showFailureBanner = computed(() => (
  !needsUpgrade.value
  && props.service?.status !== 'deleting'
  && ['failed', 'degraded'].includes(props.service?.status)
))

// Priority: needs upgrade, deleting, cutover, failure.
const issues = computed(() => {
  const list = []
  if (needsUpgrade.value) list.push('upgrade')
  if (props.service?.status === 'deleting') list.push('deleting')
  if (props.service?.cutover && props.service?.status !== 'deleting') list.push('cutover')
  if (showFailureBanner.value) list.push('failure')
  return list
})

const failureBannerTitle = computed(() => (
  props.service?.status === 'failed'
    ? t('serviceCenter.overview.failedTitle')
    : t('serviceCenter.overview.degradedTitle')
))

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
const performanceHint = computed(() => props.service?.performance_hint || props.service?.path?.performance_hint || null)
const performanceHintText = computed(() => formatPerformanceHintMessage(performanceHint.value, t))
const canTuneRelayListener = computed(() => Boolean(performanceHint.value?.listener_id && performanceHint.value?.listener_agent_id))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const showCertSignal = computed(() => certInfo.value.applicable && certInfo.value.state !== 'unknown')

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

const alertCoverageText = computed(() => {
  if (!alertCoverage.value.known) {
    return t('serviceCenter.overview.alertsCard.fallbackDesc')
  }
  if (alertCoverage.value.coveredCount === 0) {
    return t('serviceCenter.overview.alertsCard.uncoveredDesc')
  }
  if (alertCoverage.value.telegramCount > 0) {
    return t('serviceCenter.overview.alertsCard.coveredWithTelegram')
  }
  return t('serviceCenter.overview.alertsCard.coveredNoTelegram', { count: alertCoverage.value.coveredCount })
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
  gap: var(--space-4);
  min-width: 0;
}

.svc-overview__issues {
  display: grid;
  gap: var(--space-2);
}

.svc-overview__more-issues {
  justify-self: start;
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.svc-overview__more-issues:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-overview__more-issues:focus-visible,
.svc-overview__disclosure:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-overview__callout-body {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.5;
}

.svc-overview__bullet-list {
  margin: var(--space-2) 0 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  display: grid;
  gap: var(--space-1);
}

.svc-overview__cutover-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0 0 var(--space-1-5);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.svc-overview__arrow {
  color: var(--color-text-tertiary);
}

.svc-overview__guide {
  margin-top: var(--space-2);
}

.svc-overview__guide-title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin-bottom: var(--space-1);
}

.svc-overview__guide-steps {
  margin: 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  display: grid;
  gap: 2px;
}

.svc-overview__runtime-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-overview__signals {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2-5) var(--space-4);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-overview__signal {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-overview__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-overview__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-overview__runtime-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2) var(--space-4);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-overview__disclosure {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1) var(--space-1-5);
  margin-left: calc(var(--space-1-5) * -1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-overview__disclosure:hover {
  color: var(--color-text-primary);
}

.svc-overview__disclosure-icon {
  width: 0.875rem;
  height: 0.875rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-overview__disclosure-icon--open {
  transform: rotate(90deg);
}

.svc-overview__verify-body {
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-overview__hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.svc-overview__links {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.svc-overview__links span {
  width: 0.875rem;
  height: 0.875rem;
}

.svc-overview__bottom {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--space-4);
  align-items: stretch;
  min-width: 0;
}

.svc-overview__bottom--single {
  grid-template-columns: minmax(0, 1fr);
}

.svc-overview__meta-id {
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.svc-overview__facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}

.svc-overview__facts--wide {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.svc-overview__fact {
  display: grid;
  gap: 3px;
  min-width: 0;
}

.svc-overview__fact dt {
  color: var(--color-text-tertiary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.025em;
  text-transform: uppercase;
}

.svc-overview__fact dd {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.svc-overview__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  white-space: normal;
}

.svc-overview__tag {
  display: inline-flex;
  align-items: center;
  padding: 1px var(--space-1-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-overview__tag:hover {
  border-color: color-mix(in srgb, var(--color-primary) 35%, transparent);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-overview__error-line {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
  overflow-wrap: anywhere;
}

.svc-overview__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.svc-overview__alerts-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3) var(--space-4);
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  min-width: 0;
}

.svc-overview__alerts-body {
  display: grid;
  gap: var(--space-1);
  flex: 1 1 18rem;
  min-width: 0;
}

.svc-overview__alerts-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-overview__alerts-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  color: var(--color-primary);
}

.svc-overview__alerts-title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.svc-overview__alerts-desc {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.svc-overview__alerts-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

@media (max-width: 860px) {
  .svc-overview__bottom {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-overview__facts--wide {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 480px) {
  .svc-overview__facts,
  .svc-overview__facts--wide {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (prefers-reduced-motion: reduce) {
  .svc-overview__disclosure-icon {
    transition: none;
  }
}
</style>

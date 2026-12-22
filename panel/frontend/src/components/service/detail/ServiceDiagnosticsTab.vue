<template>
  <div class="svc-diag" data-testid="service-diagnostics-tab">
    <ServiceActionPreview ref="actionPreview" />
    <section class="svc-diag__hero">
      <div class="svc-diag__hero-info">
        <span class="svc-diag__eyebrow">{{ kindTitle }}</span>
        <h4 class="svc-diag__headline">{{ serviceName }}</h4>
        <p class="svc-diag__sub">
          <code class="svc-diag__mono">{{ entryAddress }}</code>
          <span> · {{ t('serviceCenter.diagnostics.entryNode', { node: entryAgentLabel }) }}</span>
        </p>
      </div>

      <div class="svc-diag__hero-actions">
        <StatusPill
          v-if="hasStarted"
          :status="pillStatus"
          :label="stateLabel"
          data-testid="diagnostic-state"
        />
        <BaseButton
          v-if="!busy"
          variant="secondary"
          size="sm"
          data-testid="diagnostic-copy-summary"
          @click="handleCopySummary"
        >
          {{ summaryCopied ? t('serviceCenter.diagnostics.copiedSummary') : t('serviceCenter.diagnostics.summarySafe') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          :loading="busy || starting"
          :disabled="busy || starting || forbidden || isUdpService || service.status === 'deleting'"
          data-testid="diagnostic-run-btn"
          @click="runDiagnostics"
        >
          {{ hasStarted ? t('serviceCenter.diagnostics.rerun') : t('serviceCenter.diagnostics.run') }}
        </BaseButton>
      </div>
    </section>

    <BaseCallout
      v-if="isUdpService"
      tone="info"
      :title="t('serviceCenter.diagnostics.udpUnsupportedTitle')"
      data-testid="diagnostic-udp-notice"
    >
      {{ t('serviceCenter.diagnostics.udpUnsupportedDesc') }}
    </BaseCallout>

    <BaseCallout
      v-else-if="isTcpUdpService"
      tone="info"
      compact
      :title="t('serviceCenter.diagnostics.udpNoteTitle')"
      data-testid="diagnostic-tcp-udp-note"
    >
      {{ t('serviceCenter.diagnostics.udpNoteBody') }}
    </BaseCallout>

    <BaseCallout
      v-if="activeListenError"
      tone="danger"
      :title="t('serviceCenter.diagnostics.listenErrorTitle')"
      data-testid="diagnostic-listen-error"
    >
      <p class="svc-diag__callout-text">{{ activeListenErrorText }}</p>
      <CopyField
        v-if="activeListenError.command"
        :value="activeListenError.command"
        :label="t('serviceCenter.diagnostics.actions.copyCommand')"
        mono
      />
    </BaseCallout>

    <!-- One-click structured remediations (cert retry, re-push, edit field, copy firewall cmd, switch QUIC/accel) -->
    <section
      v-if="remediations.length"
      class="svc-diag__remediations"
      data-testid="diagnostics-remediations"
    >
      <h5 class="svc-diag__section-title">{{ t('serviceCenter.diagnostics.remediationsTitle') }}</h5>
      <div class="svc-diag__remediation-list">
        <div
          v-for="item in remediations"
          :key="item.id"
          class="svc-diag__remediation-item"
          :data-testid="`diagnostic-remediation-${item.id}`"
        >
          <div class="svc-diag__remediation-copy">
            <strong>{{ remediationLabel(item) }}</strong>
            <span v-if="deniedActions.includes(item.id)" class="svc-diag__remediation-desc">{{ t('serviceCenter.guide.forbiddenAction') }}</span>
            <span v-if="remediationDesc(item)" class="svc-diag__remediation-desc">{{ remediationDesc(item) }}</span>
            <code v-if="item.command" class="svc-diag__mono svc-diag__remediation-cmd">{{ item.command }}</code>
          </div>
          <BaseButton
            :variant="item.priority === 'primary' ? 'primary' : 'secondary'"
            size="sm"
            :loading="runningRemediationId === item.id"
            :disabled="Boolean(runningRemediationId) || deniedActions.includes(item.id)"
            :data-testid="`diagnostic-remediation-btn-${item.id}`"
            @click="executeRemediation(item)"
          >
            {{ runningRemediationId === item.id ? t('serviceCenter.diagnostics.actionRunning') : remediationActionText(item) }}
          </BaseButton>
        </div>
      </div>
    </section>

    <BaseCallout
      v-if="!isUdpService && startError"
      tone="danger"
      live
      data-testid="diagnostic-start-error"
    >
      {{ startError }}
    </BaseCallout>

    <EmptyState
      v-if="!hasStarted && !isUdpService && !startError"
      compact
      :title="t('serviceCenter.diagnostics.idleTitle')"
      :description="t('serviceCenter.diagnostics.idleDesc')"
      data-testid="diagnostic-idle"
    />

    <div v-else-if="busy" class="svc-diag__running" role="status" aria-live="polite" data-testid="diagnostic-running">
      <span class="svc-diag__pulse" aria-hidden="true"></span>
      <div>
        <div class="svc-diag__running-title">{{ t('serviceCenter.diagnostics.runningTitle') }}</div>
        <div class="svc-diag__running-desc">{{ t('serviceCenter.diagnostics.runningDesc') }}</div>
      </div>
    </div>

    <template v-else-if="hasStarted">
      <!-- Conclusion Banner -->
      <BaseCallout
        :tone="conclusionTone"
        :title="conclusion.headline"
        data-testid="diagnostic-conclusion"
      >
        <p v-if="conclusion.detail" class="svc-diag__callout-text">{{ conclusion.detail }}</p>
        <ul v-if="conclusion.suggestions?.length" class="svc-diag__suggestions">
          <li v-for="(item, idx) in conclusion.suggestions" :key="idx">{{ item }}</li>
        </ul>
      </BaseCallout>

      <details v-if="task?.error" class="svc-diag__callout-text">
        <summary>{{ t('serviceCenter.guide.techReason') }}</summary>
        {{ task.error }}
      </details>

      <BaseCallout
        v-if="troubleshootingGuide && conclusion.tone === 'danger'"
        tone="warning"
        :title="troubleshootingGuide.title"
        compact
      >
        <ol class="svc-diag__suggestions">
          <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
        </ol>
      </BaseCallout>

      <!-- Stats -->
      <div v-if="summary" class="svc-diag__stats" data-testid="diagnostic-stats">
        <div class="svc-diag__stat">
          <span class="svc-diag__stat-label">{{ hasRelayPaths ? t('serviceCenter.diagnostics.totalPaths') : t('serviceCenter.diagnostics.totalProbes') }}</span>
          <strong class="svc-diag__stat-value">{{ hasRelayPaths ? pathStats.total : (summary.sent ?? 0) }}</strong>
        </div>
        <div class="svc-diag__stat svc-diag__stat--success">
          <span class="svc-diag__stat-label">{{ hasRelayPaths ? t('serviceCenter.diagnostics.successPaths') : t('serviceCenter.diagnostics.succeeded') }}</span>
          <strong class="svc-diag__stat-value">{{ hasRelayPaths ? pathStats.success : (summary.succeeded ?? 0) }}</strong>
        </div>
        <div class="svc-diag__stat svc-diag__stat--danger">
          <span class="svc-diag__stat-label">{{ hasRelayPaths ? t('serviceCenter.diagnostics.failedPaths') : t('serviceCenter.diagnostics.failed') }}</span>
          <strong class="svc-diag__stat-value">{{ hasRelayPaths ? pathStats.failed : (summary.failed ?? 0) }}</strong>
        </div>
        <div class="svc-diag__stat">
          <span class="svc-diag__stat-label">{{ t('serviceCenter.diagnostics.avgLatency') }}</span>
          <strong class="svc-diag__stat-value" :class="latencyToneClass(summary.avg_latency_ms)">{{ formatLatency(summary.avg_latency_ms) }}</strong>
        </div>
      </div>

      <!-- Relay Paths -->
      <section v-if="hasRelayPaths" class="svc-diag__section" data-testid="diagnostic-relay-paths">
        <h5 class="svc-diag__section-title">{{ t('serviceCenter.diagnostics.relayPathsTitle') }}</h5>
        <div v-for="(pathReport, pathIndex) in relayPaths" :key="pathIndex" class="svc-diag__path-card">
          <div class="svc-diag__path-head">
            <strong>{{ t('serviceCenter.diagnostics.pathIndex', { index: pathIndex + 1 }) }}</strong>
            <BaseBadge v-if="pathReport.selected" tone="success" size="sm">{{ t('serviceCenter.diagnostics.selectedPath') }}</BaseBadge>
            <BaseBadge :tone="pathReport.success ? 'success' : 'danger'" size="sm">
              {{ pathReport.success ? t('serviceCenter.diagnostics.ok') : t('serviceCenter.diagnostics.fail') }}
            </BaseBadge>
            <span v-if="pathReport.latency_ms" class="svc-diag__mono">{{ pathReport.latency_ms }} ms</span>
          </div>

          <div class="svc-diag__hops">
            <div
              v-for="(hop, hopIndex) in pathReport.hops || []"
              :key="hopIndex"
              class="svc-diag__hop-row"
              :class="{ 'svc-diag__hop-row--failed': !hopIsOk(hop) }"
            >
              <span class="svc-diag__hop-label">{{ formatHopLabel(hop) }}</span>
              <div class="svc-diag__hop-meta">
                <BaseBadge :tone="hopIsOk(hop) ? 'success' : 'danger'" size="sm">
                  {{ hopIsOk(hop) ? t('serviceCenter.diagnostics.ok') : t('serviceCenter.diagnostics.fail') }}
                </BaseBadge>
                <span class="svc-diag__mono" :class="latencyToneClass(hop.latency_ms)">{{ hopHasLatency(hop) ? `${hop.latency_ms} ms` : '—' }}</span>
              </div>
            </div>
          </div>
          <p v-if="pathReport.error" class="svc-diag__error-text">{{ pathReport.error }}</p>
        </div>
      </section>

      <!-- Backends -->
      <section v-if="backendSummaries.length" class="svc-diag__section" data-testid="diagnostic-backends">
        <button
          type="button"
          class="svc-diag__collapse"
          :aria-expanded="showBackends ? 'true' : 'false'"
          data-testid="diagnostic-toggle-backends"
          @click="showBackends = !showBackends"
        >
          <span>{{ t('serviceCenter.diagnostics.backendsTitle') }} ({{ backendSummaries.length }})</span>
          <span
            class="svc-diag__caret i-ph-caret-down"
            :class="{ 'svc-diag__caret--open': showBackends }"
            aria-hidden="true"
          ></span>
        </button>

        <div v-if="showBackends" class="svc-diag__backend-list">
          <article v-for="backend in backendSummaries" :key="backend.backend" class="svc-diag__backend">
            <div class="svc-diag__backend-head">
              <code class="svc-diag__mono">{{ backend.backend }}</code>
              <div class="svc-diag__backend-badges">
                <BaseBadge v-if="backend.adaptive?.preferred" tone="primary" size="sm">
                  {{ t('serviceCenter.diagnostics.preferred') }}
                </BaseBadge>
                <BaseBadge v-if="backend.summary?.quality" tone="neutral" size="sm" data-testid="diagnostic-backend-quality">
                  {{ qualityLabel(backend.summary.quality) }}
                </BaseBadge>
              </div>
            </div>

            <div class="svc-diag__backend-metrics">
              <span>{{ t('serviceCenter.diagnostics.latency') }}: <strong :class="latencyToneClass(backend.summary?.avg_latency_ms)">{{ formatLatency(backend.summary?.avg_latency_ms) }}</strong></span>
              <span>{{ t('serviceCenter.diagnostics.succeeded') }}: <strong>{{ backend.summary?.succeeded ?? 0 }} / {{ backend.summary?.sent ?? 0 }}</strong></span>
              <span>{{ t('serviceCenter.diagnostics.failed') }}: <strong>{{ backend.summary?.failed ?? 0 }}</strong></span>
            </div>

            <div v-if="backend.adaptive" class="svc-diag__adaptive">
              <span>{{ t('serviceCenter.diagnostics.historyLatency') }}: <strong>{{ formatLatency(backend.adaptive.latency_ms) }}</strong></span>
              <span>{{ t('serviceCenter.diagnostics.stability') }}: <strong>{{ formatPercent(backend.adaptive.stability) }}</strong></span>
              <span>{{ t('serviceCenter.diagnostics.recent24h') }}: <strong>{{ backend.adaptive.recent_succeeded ?? 0 }} / {{ backend.adaptive.recent_failed ?? 0 }}</strong></span>
            </div>
          </article>
        </div>
      </section>

      <!-- Probe Samples -->
      <section v-if="samples.length" class="svc-diag__section" data-testid="diagnostic-samples">
        <button
          type="button"
          class="svc-diag__collapse"
          :aria-expanded="showSamples ? 'true' : 'false'"
          data-testid="diagnostic-toggle-samples"
          @click="showSamples = !showSamples"
        >
          <span>{{ t('serviceCenter.diagnostics.samplesTitle') }} ({{ samples.length }})</span>
          <span
            class="svc-diag__caret i-ph-caret-down"
            :class="{ 'svc-diag__caret--open': showSamples }"
            aria-hidden="true"
          ></span>
        </button>

        <div v-if="showSamples" class="svc-diag__sample-list">
          <div
            v-for="sample in samples"
            :key="`${sample.attempt}-${sample.backend}`"
            class="svc-diag__sample"
            :class="{ 'svc-diag__sample--failed': !sample.success }"
          >
            <div class="svc-diag__sample-left">
              <span class="svc-diag__mono">#{{ sample.attempt }}</span>
              <BaseBadge v-if="isHttp && sample.status_code" :tone="httpStatusTone(sample.status_code)" size="sm" mono>
                {{ sample.status_code }}
              </BaseBadge>
              <code class="svc-diag__mono">{{ sample.backend || '—' }}</code>
            </div>
            <div class="svc-diag__sample-right">
              <span v-if="sample.success" class="svc-diag__mono">{{ sample.latency_ms }} ms</span>
              <span v-else class="svc-diag__error-text">{{ sample.error || t('serviceCenter.diagnostics.fail') }}</span>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<script setup>
import ServiceActionPreview from '../editor/ServiceActionPreview.vue'
import { serviceActionInput } from '../editor/serviceChanges'
import { computed, onUnmounted, ref, watch } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, CopyField, EmptyState, StatusPill } from '../../base'
import {
  diagnosticStateLabel,
  useDiagnoseService,
  useDiagnosticTask
} from '../../../hooks/useDiagnostics.js'
import { useRetryService } from '../../../hooks/useServices.js'
import { issueCertificate, updateRelayListener } from '../../../api'
import { buildDiagnosticConclusion } from '../../../utils/diagnosticConclusion.js'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import { copyText } from '../../../utils/clipboard.js'
import { messageStore } from '../../../stores/messages.js'
import { useI18n } from '../../../i18n'
import {
  formatListenErrorSummary,
  formatRemediationDescription,
  formatRemediationTitle
} from '../serviceBackendMessages.js'
import { serviceIssues } from './serviceHealth.js'
import { findAgentName, serviceDisplayName, serviceClientAddress } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  autoRun: { type: Boolean, default: false }
})

const emit = defineEmits(['edit-service', 'refresh'])

const { locale, t } = useI18n()

const diagnoseMutation = useDiagnoseService({ notify: false })
const retryMutation = useRetryService()
const actionPreview = ref(null)

async function retryApply() {
  const target = props.service
  const token = await actionPreview.value.review(target, 'retry')
  if (token === null) return false
  await retryMutation.mutateAsync(serviceActionInput(target, token))
  return true
}
const activeTaskId = ref('')
const activeAgentId = ref('')
const initialTask = ref(null)
const diagnoseRemediations = ref([])
const diagnoseListenError = ref(null)
const runningRemediationId = ref('')
const forbidden = ref(false)
const deniedActions = ref([])
const startError = ref('')
const showBackends = ref(true)
const showSamples = ref(false)
const summaryCopied = ref(false)
let copyTimer = null

const taskQuery = useDiagnosticTask(activeAgentId, activeTaskId)
const task = computed(() => taskQuery.data.value?.task || initialTask.value)

const isHttp = computed(() => props.service?.kind === 'web')
const portProtocol = computed(() => String(props.service?.entry?.protocol || '').toLowerCase())
const isUdpService = computed(() => props.service?.kind === 'port' && portProtocol.value === 'udp')
const isTcpUdpService = computed(() => props.service?.kind === 'port' && portProtocol.value === 'tcp_udp')
const activeListenError = computed(() => diagnoseListenError.value || props.service?.listen_error || null)
const activeListenErrorText = computed(() => formatListenErrorSummary(activeListenError.value, t))
const activePerformanceHint = computed(() => props.service?.performance_hint || props.service?.path?.performance_hint || null)
const remediations = computed(() => {
  const source = diagnoseRemediations.value.length ? diagnoseRemediations.value : (props.service?.remediations || [])
  return Array.isArray(source) ? source : []
})
const diagnosticKind = computed(() => (isHttp.value ? 'http' : 'l4_tcp'))
const kindTitle = computed(() => (isHttp.value ? t('serviceCenter.diagnostics.httpKind') : t('serviceCenter.diagnostics.tcpKind')))
const serviceName = computed(() => serviceDisplayName(props.service, t))
const entryAddress = computed(() => serviceClientAddress(props.service, props.agents, t).display)
const entryAgentLabel = computed(() => findAgentName(props.service?.entry_agent_id, props.agents) || '—')

const hasStarted = computed(() => Boolean(activeTaskId.value || initialTask.value))
const starting = computed(() => diagnoseMutation.isPending.value)
const taskState = computed(() => task.value?.state || 'pending')
const busy = computed(() => hasStarted.value && !['completed', 'failed'].includes(taskState.value))

const pillStatus = computed(() => {
  if (taskState.value === 'completed') return 'active'
  if (taskState.value === 'failed') return 'failed'
  return 'pending'
})
const stateLabel = computed(() => diagnosticStateLabel(taskState.value))

const summary = computed(() => task.value?.result?.summary || null)
const backendSummaries = computed(() => task.value?.result?.backends || [])
const samples = computed(() => task.value?.result?.samples || [])
const relayPaths = computed(() => task.value?.result?.relay_paths || [])
const hasRelayPaths = computed(() => relayPaths.value.length > 0)
const pathStats = computed(() => {
  const total = relayPaths.value.length
  const success = relayPaths.value.filter((p) => p.success).length
  return { total, success, failed: total - success }
})

const conclusion = computed(() => {
  if (/timed?\s*out|deadline exceeded|超时/i.test(task.value?.error || '')) {
    return {
      tone: 'warning',
      headline: t('serviceCenter.guide.timeoutTitle'),
      detail: t('serviceCenter.guide.recheckTimeout'),
      suggestions: []
    }
  }
  return buildDiagnosticConclusion({
    kind: diagnosticKind.value,
    state: taskState.value,
    error: task.value?.error,
    result: task.value?.result
  })
})

const conclusionTone = computed(() => {
  if (conclusion.value?.tone === 'success') return 'success'
  if (conclusion.value?.tone === 'danger') return 'danger'
  return 'warning'
})

const troubleshootingGuide = computed(() => {
  if (!task.value) return null
  const sampleErr = samples.value.find((s) => !s.success && s.error)?.error || ''
  return getTroubleshootingGuide({
    error: task.value.error || sampleErr || conclusion.value?.detail
  }, { t, locale: locale.value })
})

async function runDiagnostics() {
  if (forbidden.value || isUdpService.value || !props.service?.id || busy.value || starting.value) return
  const serviceId = props.service.id
  startError.value = ''
  summaryCopied.value = false
  try {
    const res = await diagnoseMutation.mutateAsync(serviceId)
    if (props.service.id !== serviceId) return
    activeTaskId.value = res.task_id || res.task?.id || ''
    activeAgentId.value = res.agent_id || props.service.entry_agent_id || ''
    initialTask.value = res.task || { id: activeTaskId.value, agent_id: activeAgentId.value, state: 'pending' }
    diagnoseRemediations.value = Array.isArray(res.remediations) ? res.remediations : []
    diagnoseListenError.value = res.listen_error || null
  } catch (err) {
    if (props.service.id !== serviceId) return
    forbidden.value = err?.status === 403 || err?.forbidden === true
    startError.value = forbidden.value
      ? t('serviceCenter.guide.forbiddenAction')
      : err?.message || t('serviceCenter.diagnostics.startFailed')
  }
}

function remediationActionText(item) {
  switch (item?.action) {
    case 'retry_certificate':
      return t('serviceCenter.diagnostics.actions.retryCertificate')
    case 'retry_apply':
      return t('serviceCenter.diagnostics.actions.retryApply')
    case 'edit_service':
      return t('serviceCenter.diagnostics.actions.editService')
    case 'copy_command':
      return t('serviceCenter.diagnostics.actions.copyCommand')
    case 'switch_relay_transport':
      return t('serviceCenter.diagnostics.actions.switchQuic')
    case 'enable_relay_acceleration':
      return t('serviceCenter.diagnostics.actions.enableAccel')
    default:
      return item?.title || t('common.retry')
  }
}

function remediationLabel(item) {
  return formatRemediationTitle(item, { service: props.service, t }) || remediationActionText(item)
}

function remediationDesc(item) {
  return formatRemediationDescription(item, {
    listenError: activeListenError.value,
    performanceHint: activePerformanceHint.value,
    t
  })
}

async function executeRemediation(item) {
  if (!item || runningRemediationId.value) return
  if (item.action === 'copy_command' && item.command) {
    const res = await copyText(item.command)
    if (res?.ok) messageStore.success(t('serviceCenter.diagnostics.commandCopied'))
    else messageStore.error(t('common.copyFailed'))
    return
  }
  if (item.action === 'edit_service') {
    emit('edit-service', { field: item.target_field || '' })
    return
  }
  runningRemediationId.value = item.id
  try {
    if (item.action === 'retry_certificate') {
      const certId = Number(item.params?.certificate_id || props.service?.certificate?.certificate_id)
      if (certId > 0 && props.service?.entry_agent_id) {
        await issueCertificate(props.service.entry_agent_id, certId)
        messageStore.success(t('serviceCenter.diagnostics.actions.retryCertificate'))
      } else if (props.service?.id) {
        if (!await retryApply()) return
      }
      emit('refresh')
    } else if (item.action === 'retry_apply' && props.service?.id) {
      if (!await retryApply()) return
      messageStore.success(t('serviceCenter.diagnostics.resubmitted'))
      emit('refresh')
    } else if (item.action === 'switch_relay_transport' || item.action === 'enable_relay_acceleration') {
      const listenerId = Number(item.params?.listener_id)
      const agentId = String(item.params?.agent_id || '').trim()
      if (listenerId > 0 && agentId) {
        const patch = item.action === 'switch_relay_transport'
          ? { transport_mode: String(item.params?.transport_mode || 'quic') }
          : { relay_acceleration: true }
        await updateRelayListener(agentId, listenerId, patch)
        messageStore.success(t('serviceCenter.overview.relayUpdatedToast'))
        emit('refresh')
      }
    }
  } catch (err) {
    if (err?.status === 403 || err?.forbidden) deniedActions.value.push(item.id)
    else messageStore.error(err?.message || t('serviceCenter.overview.relayUpdateFailedToast'))
  } finally {
    runningRemediationId.value = ''
  }
}

watch(
  () => props.service?.id,
  () => {
    activeTaskId.value = ''
    activeAgentId.value = ''
    initialTask.value = null
    diagnoseRemediations.value = []
    diagnoseListenError.value = null
    startError.value = ''
    forbidden.value = false
    deniedActions.value = []
  }
)

watch(
  () => props.autoRun,
  (shouldRun) => {
    if (shouldRun && !hasStarted.value && !starting.value && !isUdpService.value) {
      runDiagnostics()
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  if (copyTimer) clearTimeout(copyTimer)
})

const QUALITY_KEY_MAP = {
  '极佳': 'excellent',
  '良好': 'good',
  '一般': 'fair',
  '较差': 'poor',
  '不可用': 'unavailable',
  '未知': 'unknown',
  excellent: 'excellent',
  good: 'good',
  fair: 'fair',
  poor: 'poor',
  unavailable: 'unavailable',
  unknown: 'unknown'
}

function qualityLabel(raw) {
  const value = String(raw || '').trim()
  if (!value) return ''
  const key = QUALITY_KEY_MAP[value] || QUALITY_KEY_MAP[value.toLowerCase()]
  return key ? t(`serviceCenter.diagnostics.quality.${key}`) : value
}

function formatLatency(value) {
  const n = Number(value)
  return Number.isFinite(n) && n > 0 ? `${n} ms` : '—'
}

function latencyToneClass(value) {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return ''
  if (n >= 300) return 'svc-diag__lat--danger'
  if (n >= 100) return 'svc-diag__lat--warning'
  return 'svc-diag__lat--good'
}

function formatPercent(value) {
  if (value == null) return '—'
  const n = Number(value)
  return Number.isFinite(n) ? `${Math.round(n * 100)}%` : '—'
}

function hopHasLatency(hop) {
  return Number.isFinite(Number(hop?.latency_ms))
}

function hopIsOk(hop) {
  return hop?.state ? hop.state === 'success' : Boolean(hop?.success)
}

function formatHopLabel(hop) {
  const from = hop?.from === 'client'
    ? t('serviceCenter.diagnostics.hopEntry')
    : (hop?.from_listener_name || (hop?.from_listener_id ? `#${hop.from_listener_id}` : (hop?.from || '—')))
  const to = hop?.to_listener_name
    || (hop?.to_listener_id ? `#${hop.to_listener_id}` : (hop?.to || '—'))
  return `${from} → ${to}`
}

function httpStatusTone(code) {
  if (code >= 200 && code < 300) return 'success'
  if (code >= 300 && code < 400) return 'primary'
  if (code >= 400 && code < 500) return 'warning'
  return 'danger'
}

async function handleCopySummary() {
  // Deliberately exclude names, URLs, sample text, and backend errors. They
  // can contain authorization material even when the URL itself looks safe.
  const issues = serviceIssues(props.service)
  const pending = issues.filter(issue => issue.state === 'pending').length
  const lines = [
    t('serviceCenter.diagnostics.summaryId', { id: Number(props.service.id), revision: Number(props.service.revision) || 0 }),
    t('serviceCenter.diagnostics.summaryFailures', { failed: issues.length - pending, pending })
  ]
  if (summary.value) {
    lines.push(t('serviceCenter.diagnostics.summaryProbes', {
      ok: Number(summary.value.succeeded) || 0, failed: Number(summary.value.failed) || 0
    }))
  }
  const result = await copyText(lines.join('\n'))
  if (result?.ok) {
    summaryCopied.value = true
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { summaryCopied.value = false }, 1600)
    messageStore.success(t('serviceCenter.diagnostics.copiedSummary'))
  }
}

defineExpose({ runDiagnostics })
</script>

<style scoped>
.svc-diag {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-diag__hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding: 0;
  border-radius: 0;
  background: transparent;
}

.svc-diag__hero-info {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-diag__eyebrow {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  color: var(--color-primary);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.svc-diag__headline {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-diag__sub {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-diag__hero-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-diag__running {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-diag__pulse {
  position: relative;
  width: 10px;
  height: 10px;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  flex-shrink: 0;
}

.svc-diag__pulse::after {
  content: '';
  position: absolute;
  inset: -4px;
  border-radius: inherit;
  background: var(--color-primary);
  opacity: 0.35;
  animation: svc-diag-pulse 1.5s var(--ease-default) infinite;
}

@keyframes svc-diag-pulse {
  0% { transform: scale(0.65); opacity: 0.45; }
  75%, 100% { transform: scale(1.8); opacity: 0; }
}

.svc-diag__running-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-diag__running-desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-diag__callout-text {
  margin: 0;
  font-size: var(--text-sm);
}

.svc-diag__suggestions {
  margin: var(--space-1-5) 0 0;
  padding-left: var(--space-4);
  font-size: var(--text-xs);
  display: grid;
  gap: 2px;
}

.svc-diag__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.svc-diag__stat {
  display: grid;
  gap: 2px;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-diag__stat-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-diag__stat-value {
  font-family: var(--font-mono);
  font-size: var(--text-lg);
  color: var(--color-text-primary);
}

.svc-diag__stat--success .svc-diag__stat-value {
  color: var(--color-success);
}

.svc-diag__stat--danger .svc-diag__stat-value {
  color: var(--color-danger);
}

.svc-diag__section {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-4) 0 0;
  border-radius: 0;
  background: transparent;
  border-top: 1px solid var(--color-border-subtle);
}

.svc-diag__section-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-diag__collapse {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  cursor: pointer;
}

.svc-diag__caret {
  width: 1rem;
  height: 1rem;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-diag__caret--open {
  transform: rotate(180deg);
}

.svc-diag__lat--good { color: var(--color-success-text); }
.svc-diag__lat--warning { color: var(--color-warning-text); }
.svc-diag__lat--danger { color: var(--color-danger-text); }

.svc-diag__path-card,
.svc-diag__backend {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-diag__path-head,
.svc-diag__backend-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-diag__hops,
.svc-diag__backend-list,
.svc-diag__sample-list {
  display: grid;
  gap: var(--space-2);
}

.svc-diag__hop-row,
.svc-diag__sample {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
}

.svc-diag__hop-row--failed,
.svc-diag__sample--failed {
  box-shadow: inset 3px 0 0 var(--color-danger);
}

.svc-diag__hop-meta,
.svc-diag__backend-badges,
.svc-diag__sample-left {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-diag__backend-metrics,
.svc-diag__adaptive {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.svc-diag__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.svc-diag__error-text {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger);
}

.svc-diag__remediations {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.svc-diag__remediation-list {
  display: grid;
  gap: var(--space-2);
}

.svc-diag__remediation-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
}

.svc-diag__remediation-copy {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1 1 14rem;
  font-size: var(--text-xs);
  color: var(--color-text-primary);
}

.svc-diag__remediation-desc {
  color: var(--color-text-secondary);
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.svc-diag__remediation-cmd {
  color: var(--color-text-tertiary);
}

@media (max-width: 760px) {
  .svc-diag__stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (prefers-reduced-motion: reduce) {
  .svc-diag__pulse::after,
  .svc-diag__caret {
    animation: none;
    transition: none;
  }
}
</style>

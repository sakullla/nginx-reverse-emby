<template>
  <div class="svc-diag" data-testid="service-diagnostics-tab">
    <ServiceActionPreview ref="actionPreview" />
    <header class="svc-diag__hero">
      <div class="svc-diag__hero-info">
        <div class="svc-diag__title-row">
          <h3>{{ kindTitle }}</h3>
          <StatusPill
            v-if="task && !readFailed"
            :status="pillStatus"
            :label="stateLabel"
            data-testid="diagnostic-state"
          />
        </div>
        <p class="svc-diag__sub">
          <span>{{ t('serviceCenter.diagnostics.entryNode', { node: entryAgentLabel }) }}</span>
          <time v-if="finished && task.updated_at" :datetime="task.updated_at">{{ formatServiceTimestamp(task.updated_at, locale) }}</time>
        </p>
      </div>

      <div class="svc-diag__hero-actions">
        <CopyButton
          v-if="!busy"
          :value="safeSummary"
          :label="t('serviceCenter.diagnostics.summarySafe')"
          :success-message="t('serviceCenter.diagnostics.copiedSummary')"
          show-label
          data-testid="diagnostic-copy-summary"
        />
        <BaseButton
          variant="primary"
          size="sm"
          :loading="busy"
          :disabled="busy || runBlocked || retryingRead"
          data-testid="diagnostic-run-btn"
          @click="runDiagnostics"
        >
          <span v-if="!busy" :class="task ? 'i-ph-arrow-clockwise' : 'i-ph-pulse'" aria-hidden="true" />
          {{ t(busy ? 'serviceCenter.diagnostics.running' : task ? 'serviceCenter.diagnostics.rerun' : 'serviceCenter.diagnostics.run') }}
        </BaseButton>
      </div>
    </header>

    <BaseCallout
      v-if="unavailableReason"
      tone="neutral"
      compact
      data-testid="diagnostic-unavailable"
    >
      {{ unavailableReason }}
    </BaseCallout>
    <BaseCallout
      v-else-if="isUdpService"
      tone="info"
      compact
      :title="t('serviceCenter.diagnostics.udpUnsupportedTitle')"
      data-testid="diagnostic-udp-notice"
    >
      {{ t('serviceCenter.diagnostics.udpUnsupportedDesc') }}
    </BaseCallout>
    <BaseCallout
      v-else-if="isTcpUdpService"
      tone="info"
      compact
      data-testid="diagnostic-tcp-udp-note"
    >
      {{ t('serviceCenter.diagnostics.udpNoteBody') }}
    </BaseCallout>

    <BaseCallout
      v-if="startError"
      tone="danger"
      live
      data-testid="diagnostic-start-error"
    >
      {{ startError }}
    </BaseCallout>

    <BaseCallout
      v-else-if="readFailed"
      tone="warning"
      live
      :title="t('serviceCenter.diagnostics.readFailed')"
      data-testid="diagnostic-read-error"
    >
      {{ readErrorDescription }}
      <template v-if="canRetryRead" #actions>
        <BaseButton
          variant="secondary"
          size="sm"
          :loading="retryingRead"
          :disabled="retryingRead"
          data-testid="diagnostic-retry-read"
          @click="retryRead"
        >
          {{ t('serviceCenter.diagnostics.retryRead') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <p v-else-if="!busy && !task && !runBlocked && !isTcpUdpService" class="svc-diag__idle" data-testid="diagnostic-idle">
      {{ t('serviceCenter.diagnostics.idleDesc') }}
    </p>

    <div v-else-if="busy" class="svc-diag__running" role="status" data-testid="diagnostic-running">
      <span class="svc-diag__pulse" aria-hidden="true" />
      <div>
        <strong>{{ t('serviceCenter.diagnostics.runningTitle') }}</strong>
        <p>{{ t('serviceCenter.diagnostics.runningDesc') }}</p>
      </div>
    </div>

    <template v-else-if="finished">
      <!-- Conclusion Banner -->
      <BaseCallout
        :tone="conclusionTone"
        live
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
        {{ safeChangeText(task.error) }}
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
        <div class="svc-diag__stat" :class="{ 'svc-diag__stat--danger': (hasRelayPaths ? pathStats.failed : summary.failed) > 0 }">
          <span class="svc-diag__stat-label">{{ hasRelayPaths ? t('serviceCenter.diagnostics.failedPaths') : t('serviceCenter.diagnostics.failed') }}</span>
          <strong class="svc-diag__stat-value">{{ hasRelayPaths ? pathStats.failed : (summary.failed ?? 0) }}</strong>
        </div>
        <div class="svc-diag__stat">
          <span class="svc-diag__stat-label">{{ t('serviceCenter.diagnostics.avgLatency') }}</span>
          <strong class="svc-diag__stat-value" :class="latencyToneClass(summary.avg_latency_ms)">{{ formatLatency(summary.avg_latency_ms) }}</strong>
        </div>
      </div>

    </template>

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

    <details
      v-if="remediations.length"
      class="svc-diag__remediations"
      :open="expandRemediations"
      data-testid="diagnostics-remediations"
    >
      <summary class="svc-diag__collapse">
        <span>{{ t('serviceCenter.diagnostics.remediationsTitle') }}</span>
        <span class="svc-diag__caret i-ph-caret-down" aria-hidden="true" />
      </summary>
      <div class="svc-diag__remediation-list">
        <div
          v-for="item in remediations"
          :key="item.id"
          class="svc-diag__remediation-item"
          :data-testid="`diagnostic-remediation-${item.id}`"
        >
          <div class="svc-diag__remediation-copy">
            <strong>{{ remediationLabel(item) }}</strong>
            <span v-if="deniedActions.includes(item.id)" class="svc-diag__error-text">{{ t('serviceCenter.guide.forbiddenAction') }}</span>
            <span v-else-if="remediationDesc(item)" class="svc-diag__remediation-desc">{{ remediationDesc(item) }}</span>
            <code v-if="item.command" class="svc-diag__mono">{{ item.command }}</code>
          </div>
          <CopyButton
            v-if="item.action === 'copy_command' && item.command"
            :label="remediationActionText(item)"
            :value="item.command"
            :success-message="t('serviceCenter.diagnostics.commandCopied')"
            show-label
            :data-testid="`diagnostic-remediation-btn-${item.id}`"
          />
          <BaseButton
            v-else
            :variant="item.priority === 'primary' ? 'primary' : 'secondary'"
            size="sm"
            :loading="runningRemediationId === item.id"
            :disabled="Boolean(runningRemediationId) || deniedActions.includes(item.id) || busy"
            :data-testid="`diagnostic-remediation-btn-${item.id}`"
            @click="executeRemediation(item)"
          >
            {{ runningRemediationId === item.id ? t('serviceCenter.diagnostics.actionRunning') : remediationActionText(item) }}
          </BaseButton>
        </div>
      </div>
    </details>

    <template v-if="finished">
      <section v-if="hasRelayPaths" class="svc-diag__section" data-testid="diagnostic-relay-paths">
        <h5 class="svc-diag__section-title">{{ t('serviceCenter.diagnostics.relayPathsTitle') }}</h5>
        <div v-for="(pathReport, pathIndex) in relayPaths" :key="pathIndex" class="svc-diag__path-card">
          <div class="svc-diag__path-head">
            <strong>{{ t('serviceCenter.diagnostics.pathIndex', { index: pathIndex + 1 }) }}</strong>
            <span v-if="pathReport.selected" class="svc-diag__tag svc-diag__tag--success">{{ t('serviceCenter.diagnostics.selectedPath') }}</span>
            <span class="svc-diag__status" :class="pathReport.success ? 'svc-diag__status--success' : 'svc-diag__status--danger'">
              <i class="svc-diag__dot" aria-hidden="true" />
              {{ pathReport.success ? t('serviceCenter.diagnostics.ok') : t('serviceCenter.diagnostics.fail') }}
            </span>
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
                <span class="svc-diag__status" :class="hopIsOk(hop) ? 'svc-diag__status--success' : 'svc-diag__status--danger'">
                  <i class="svc-diag__dot" aria-hidden="true" />
                  {{ hopIsOk(hop) ? t('serviceCenter.diagnostics.ok') : t('serviceCenter.diagnostics.fail') }}
                </span>
                <span class="svc-diag__mono" :class="latencyToneClass(hop.latency_ms)">{{ hopHasLatency(hop) ? `${hop.latency_ms} ms` : '—' }}</span>
              </div>
            </div>
          </div>
          <p v-if="pathReport.error" class="svc-diag__error-text">{{ safeChangeText(pathReport.error) }}</p>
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
              <code class="svc-diag__mono">{{ safeChangeText(backend.backend) }}</code>
              <div class="svc-diag__backend-badges">
                <span v-if="backend.adaptive?.preferred" class="svc-diag__tag svc-diag__tag--primary">
                  {{ t('serviceCenter.diagnostics.preferred') }}
                </span>
                <span v-if="backend.summary?.quality" class="svc-diag__quality" data-testid="diagnostic-backend-quality">
                  {{ qualityLabel(backend.summary.quality) }}
                </span>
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
              <span class="svc-diag__mono svc-diag__muted">#{{ sample.attempt }}</span>
              <span v-if="isHttp && sample.status_code" class="svc-diag__mono svc-diag__http-code" :class="`svc-diag__http-code--${httpStatusTone(sample.status_code)}`">
                {{ sample.status_code }}
              </span>
              <code class="svc-diag__mono">{{ safeChangeText(sample.backend) || '—' }}</code>
            </div>
            <div class="svc-diag__sample-right">
              <span v-if="sample.success" class="svc-diag__mono">{{ formatLatency(sample.latency_ms) }}</span>
              <span v-else class="svc-diag__error-text">{{ safeChangeText(sample.error) || t('serviceCenter.diagnostics.fail') }}</span>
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
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseCallout, CopyField, StatusPill } from '../../base'
import CopyButton from '../../common/CopyButton.vue'
import {
  diagnosticFinished,
  diagnosticStateLabel,
  useDiagnoseService,
  useDiagnosticTask
} from '../../../hooks/useDiagnostics.js'
import { useRetryService } from '../../../hooks/useServices.js'
import { issueCertificate, updateRelayListener } from '../../../api'
import { buildDiagnosticConclusion } from '../../../utils/diagnosticConclusion.js'
import { getTroubleshootingGuide } from '../../../utils/troubleshooting.js'
import { safeChangeText } from '../editor/serviceDiff.js'
import { messageStore } from '../../../stores/messages.js'
import { useI18n } from '../../../i18n'
import {
  formatListenErrorSummary,
  formatRemediationDescription,
  formatRemediationTitle
} from '../serviceBackendMessages.js'
import { serviceIssues } from './serviceHealth.js'
import { findAgentName, formatServiceTimestamp, serviceCanDiagnose } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] }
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
const initialTask = ref(null)
const diagnoseRemediations = ref(null)
const diagnoseListenError = ref(null)
const runningRemediationId = ref('')
const forbidden = ref(false)
const deniedActions = ref([])
const startError = ref('')
const showBackends = ref(true)
const showSamples = ref(false)

const isHttp = computed(() => props.service.kind === 'web')
const portProtocol = computed(() => String(props.service.entry?.protocol || '').toLowerCase())
const isUdpService = computed(() => !isHttp.value && portProtocol.value === 'udp')
const isTcpUdpService = computed(() => !isHttp.value && portProtocol.value === 'tcp_udp')
const unavailableReason = computed(() => {
  if (props.service.status === 'deleting' || props.service.deletion?.pending) return t('serviceCenter.diagnostics.deleting')
  if (props.service.enabled === false || props.service.status === 'disabled') return t('serviceCenter.diagnostics.disabled')
  return ''
})
const runBlocked = computed(() => forbidden.value || !serviceCanDiagnose(props.service))
const activeListenError = computed(() => diagnoseListenError.value || props.service.listen_error || null)
const activeListenErrorText = computed(() => formatListenErrorSummary(activeListenError.value, t))
const activePerformanceHint = computed(() => props.service.performance_hint || props.service.path?.performance_hint || null)
const remediations = computed(() => {
  if (unavailableReason.value) return []
  const source = diagnoseRemediations.value ?? props.service.remediations
  return Array.isArray(source) ? source : []
})
const diagnosticKind = computed(() => (isHttp.value ? 'http' : 'l4_tcp'))
const kindTitle = computed(() => {
  if (isUdpService.value) return t('serviceCenter.diagnostics.udpKind')
  return t(isHttp.value ? 'serviceCenter.diagnostics.httpKind' : 'serviceCenter.diagnostics.tcpKind')
})
const entryAgentLabel = computed(() => findAgentName(props.service.entry_agent_id, props.agents) || '—')

// A task may already be terminal in the dispatch response. Only poll pending work.
const pollTaskId = computed(() => diagnosticFinished(initialTask.value) ? '' : initialTask.value?.id)
const taskQuery = useDiagnosticTask(computed(() => initialTask.value?.agent_id), pollTaskId)
const task = computed(() => taskQuery.data.value?.task || initialTask.value)
const finished = computed(() => diagnosticFinished(task.value))
const readFailed = computed(() => Boolean(initialTask.value && !finished.value && taskQuery.isError.value))
const readStatus = computed(() => Number(taskQuery.error.value?.status || taskQuery.error.value?.response?.status))
const canRetryRead = computed(() => ![401, 403, 404, 410].includes(readStatus.value))
const readErrorDescription = computed(() => {
  if ([401, 403].includes(readStatus.value)) return t('serviceCenter.diagnostics.readForbidden')
  if ([404, 410].includes(readStatus.value)) return t('serviceCenter.diagnostics.readExpired')
  return t('serviceCenter.diagnostics.readInterrupted')
})
const retryingRead = computed(() => readFailed.value && taskQuery.isFetching.value)
const starting = computed(() => diagnoseMutation.isPending.value)
const taskState = computed(() => task.value?.state || 'pending')
const busy = computed(() => starting.value || Boolean(task.value && !finished.value && !readFailed.value))

function retryRead() {
  if (readFailed.value && canRetryRead.value && !retryingRead.value) taskQuery.refetch()
}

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

const currentIssues = computed(() => serviceIssues(props.service))
const expandRemediations = computed(() => {
  if (busy.value) return false
  if (activeListenError.value) return true
  if (finished.value) return conclusionTone.value !== 'success'
  return ['failed', 'blocked', 'degraded'].includes(props.service.status)
    || currentIssues.value.some(issue => issue.kind !== 'backend_health' && issue.state === 'failed')
    || remediations.value.some(item => item.priority === 'primary' && item.action !== 'copy_command')
})

const troubleshootingGuide = computed(() => {
  if (!task.value) return null
  const sampleErr = samples.value.find((s) => !s.success && s.error)?.error || ''
  return getTroubleshootingGuide({
    error: task.value.error || sampleErr || conclusion.value?.detail
  }, { t, locale: locale.value })
})

function clearDiagnostic() {
  initialTask.value = null
  diagnoseRemediations.value = null
  diagnoseListenError.value = null
  startError.value = ''
  showBackends.value = true
  showSamples.value = false
}

async function runDiagnostics() {
  if (runBlocked.value || busy.value || retryingRead.value) return
  const serviceId = props.service.id
  clearDiagnostic()
  try {
    const res = await diagnoseMutation.mutateAsync(serviceId)
    if (props.service.id !== serviceId) return
    const id = res?.task_id || res?.task?.id
    const agent = res?.agent_id || res?.task?.agent_id || props.service.entry_agent_id
    if (!diagnosticFinished(res?.task) && (!id || !agent)) {
      startError.value = t('serviceCenter.diagnostics.taskMissing')
      return
    }
    initialTask.value = { state: 'pending', ...res?.task, id, agent_id: agent }
    diagnoseRemediations.value = Array.isArray(res.remediations) ? res.remediations : null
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
  if (!item || runningRemediationId.value || busy.value || deniedActions.value.includes(item.id)) return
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
    clearDiagnostic()
    forbidden.value = false
    deniedActions.value = []
  }
)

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
    || (hop?.to_listener_id ? `#${hop.to_listener_id}` : (safeChangeText(hop?.to) || '—'))
  return `${from} → ${to}`
}

function httpStatusTone(code) {
  if (code >= 200 && code < 300) return 'success'
  if (code >= 300 && code < 400) return 'primary'
  if (code >= 400 && code < 500) return 'warning'
  return 'danger'
}

const safeSummary = computed(() => {
  // Deliberately exclude names, URLs, sample text, and backend errors. They
  // can contain authorization material even when the URL itself looks safe.
  const issues = currentIssues.value
  const pending = issues.filter(issue => issue.state === 'pending').length
  const lines = [
    t('serviceCenter.diagnostics.summaryId', { id: Number(props.service.id), revision: Number(props.service.revision) || 0 }),
    t('serviceCenter.diagnostics.summaryFailures', { failed: issues.length - pending, pending })
  ]
  if (finished.value && summary.value) {
    lines.push(t('serviceCenter.diagnostics.summaryProbes', {
      ok: Number(summary.value.succeeded) || 0, failed: Number(summary.value.failed) || 0
    }))
  }
  return lines.join('\n')
})

defineExpose({ runDiagnostics })
</script>

<style scoped>
.svc-diag {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  container: diagnostics / inline-size;
  overflow-wrap: anywhere;
}

.svc-diag__hero,
.svc-diag__title-row,
.svc-diag__sub,
.svc-diag__hero-actions,
.svc-diag__running {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.svc-diag__hero {
  justify-content: space-between;
  gap: var(--space-3);
}

.svc-diag__hero-info { min-width: 0; }

.svc-diag__title-row h3 {
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
}

.svc-diag__sub,
.svc-diag__idle,
.svc-diag__running p {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
  margin: var(--space-1) 0 0;
}

.svc-diag__sub {
  gap: 0 var(--space-3);
}

.svc-diag__sub time { font-variant-numeric: tabular-nums; color: var(--color-text-muted); }
.svc-diag__idle { margin-top: calc(-1 * var(--space-2)); }

.svc-diag__running {
  flex-wrap: nowrap;
  gap: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  padding: var(--space-3) var(--space-4);
  font-size: var(--text-sm);
}

.svc-diag__pulse {
  flex-shrink: 0;
  width: 0.65rem;
  height: 0.65rem;
  border: 2px solid var(--color-primary);
  border-right-color: transparent;
  border-radius: 50%;
  animation: svc-diag-spin 0.8s linear infinite;
}

@keyframes svc-diag-spin {
  to { transform: rotate(1turn); }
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
  gap: var(--space-3) 0;
}

.svc-diag__stat {
  display: grid;
  align-content: space-between;
  gap: var(--space-1);
  padding-inline: var(--space-4);
  border-inline-start: 1px solid var(--color-border-subtle);
}

.svc-diag__stat:first-child {
  padding-inline-start: 0;
  border: 0;
}

.svc-diag__stat-label {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.svc-diag__stat-value {
  font-size: var(--text-lg);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.svc-diag__stat--success .svc-diag__stat-value { color: var(--color-success-text); }
.svc-diag__stat--danger .svc-diag__stat-value { color: var(--color-danger-text); }

.svc-diag__section,
.svc-diag__remediations {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-diag__section {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.svc-diag__section-title,
.svc-diag__collapse {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  min-height: var(--control-height-sm);
  display: flex;
  align-items: center;
}

.svc-diag__collapse {
  justify-content: space-between;
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  list-style: none;
  text-align: start;
  cursor: pointer;
}

.svc-diag__collapse::-webkit-details-marker { display: none; }
.svc-diag__collapse:hover { color: var(--color-primary); }
.svc-diag__collapse:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 2px;
  border-radius: var(--radius-sm);
}

.svc-diag__caret {
  flex-shrink: 0;
  font-size: 1rem;
  color: var(--color-text-muted);
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-diag__remediations[open] .svc-diag__caret,
.svc-diag__caret--open { transform: rotate(180deg); }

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

.svc-diag__hops,
.svc-diag__sample-list {
  gap: 0;
}

.svc-diag__hop-row,
.svc-diag__sample {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-2) 0;
  background: transparent;
  font-size: var(--text-xs);
}

.svc-diag__hop-row + .svc-diag__hop-row,
.svc-diag__sample + .svc-diag__sample {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-diag__hop-row--failed,
.svc-diag__sample--failed {
  padding-inline-start: var(--space-2);
  box-shadow: inset 2px 0 0 var(--color-danger);
}

.svc-diag__status {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-diag__dot {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex-shrink: 0;
}

.svc-diag__status--success { color: var(--color-success-text); }
.svc-diag__status--danger { color: var(--color-danger-text); }

.svc-diag__tag {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.svc-diag__tag--primary { color: var(--color-primary); }
.svc-diag__tag--success { color: var(--color-success-text); }

.svc-diag__quality,
.svc-diag__muted {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.svc-diag__http-code { font-weight: var(--font-semibold); }
.svc-diag__http-code--success { color: var(--color-success-text); }
.svc-diag__http-code--primary { color: var(--color-primary); }
.svc-diag__http-code--warning { color: var(--color-warning-text); }
.svc-diag__http-code--danger { color: var(--color-danger-text); }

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
  color: var(--color-danger-text);
}

.svc-diag__remediation-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding-block: var(--space-2-5);
}

.svc-diag__remediation-item:last-child { padding-bottom: 0; }
.svc-diag__remediation-item + .svc-diag__remediation-item {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-diag__remediation-copy {
  flex: 1 1 14rem;
  min-width: 0;
  display: grid;
  gap: var(--space-1);
  font-size: var(--text-sm);
}

.svc-diag__remediation-desc {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

@container diagnostics (min-width: 46rem) {
  .svc-diag__section:has(.svc-diag__path-card),
  .svc-diag__backend-list {
    grid-template-columns: repeat(auto-fit, minmax(min(22rem, 100%), 1fr));
  }

  .svc-diag__section-title { grid-column: 1 / -1; }
  .svc-diag__path-card { align-content: start; }
}

@container diagnostics (max-width: 34rem) {
  .svc-diag__hero-actions {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    width: 100%;
  }
  .svc-diag__hero-actions > :only-child { grid-column: 1 / -1; }
  .svc-diag__hero-actions > :deep(.btn) {
    white-space: normal;
    text-align: center;
    padding-inline: var(--space-2);
    line-height: 1.4;
  }
  .svc-diag__backend-metrics,
  .svc-diag__adaptive {
    gap: var(--space-1-5) var(--space-3);
  }
  .svc-diag__stat { padding-inline: var(--space-2); }
  .svc-diag__stat:last-child { padding-inline-end: 0; }
  .svc-diag__stat-value { font-size: var(--text-base); }
  .svc-diag__path-head { justify-content: flex-start; }
}

@container diagnostics (width < 19rem) {
  .svc-diag__stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .svc-diag__stat:nth-child(odd) { padding-inline-start: 0; border: 0; }
  .svc-diag__hero-actions { grid-template-columns: minmax(0, 1fr); }
  .svc-diag__hero-actions > :last-child { grid-row: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .svc-diag__pulse { animation: none; }
  .svc-diag__caret { transition: none; }
}
</style>

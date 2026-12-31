<template>
  <div class="svc-diag" data-testid="service-diagnostics-tab">
    <ServiceActionPreview ref="actionPreview" />
    <header class="svc-diag__hero">
      <div class="svc-diag__hero-info">
        <h2>
          <span class="i-ph-stethoscope" aria-hidden="true"></span>
          {{ kindTitle }}
        </h2>
        <p v-if="finished" class="svc-diag__muted">
          <span>{{ t('serviceCenter.diagnostics.entryNode', { node: entryAgentLabel }) }}</span>
          <time v-if="task.updated_at" :datetime="task.updated_at">{{ formatServiceTimestamp(task.updated_at, locale) }}</time>
        </p>
      </div>

      <div class="svc-diag__hero-actions">
        <CopyButton
          v-if="!busy"
          :value="safeSummary"
          :label="t('serviceCenter.diagnostics.summarySafe')"
          :success-message="t('serviceCenter.diagnostics.copiedSummary')"
          size="sm"
          show-label
          data-testid="diagnostic-copy-summary"
        />
        <BaseButton
          v-if="canWrite"
          variant="primary"
          size="sm"
          :loading="busy"
          :disabled="busy || runBlocked || retryingRead"
          data-testid="diagnostic-run-btn"
          @click="runDiagnostics"
        >
          <span v-if="!busy" :class="task ? 'i-ph-arrow-clockwise' : 'i-ph-play-fill'" aria-hidden="true"></span>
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
      {{ t('serviceCenter.diagnostics.idleDesc', { node: entryAgentLabel }) }}
    </p>

    <div v-else-if="busy" class="svc-diag__running" role="status" data-testid="diagnostic-running">
      <span class="svc-diag__pulse" aria-hidden="true" />
      <div>
        <strong>{{ t('serviceCenter.diagnostics.runningTitle') }}</strong>
        <p>{{ t('serviceCenter.diagnostics.runningDesc') }}</p>
      </div>
    </div>

    <template v-else-if="finished">
      <!-- A success is one line; problems keep the highlighted notice. -->
      <div v-if="conclusionTone === 'success'" class="svc-diag__success" role="status" data-testid="diagnostic-conclusion">
        <strong><span class="i-ph-check-circle" aria-hidden="true"></span>{{ conclusion.headline }}</strong>
        <p v-if="pathStats.failed" class="svc-diag__callout-text">{{ conclusion.detail }}</p>
        <ul v-if="conclusion.suggestions?.length" class="svc-diag__suggestions">
          <li v-for="(item, idx) in conclusion.suggestions" :key="idx">{{ item }}</li>
        </ul>
      </div>
      <BaseCallout
        v-else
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

      <div v-if="troubleshootingGuide && conclusion.tone === 'danger'" class="svc-diag__guide">
        <strong>{{ troubleshootingGuide.title }}</strong>
        <ol class="svc-diag__suggestions">
          <li v-for="(step, idx) in troubleshootingGuide.steps" :key="idx">{{ step }}</li>
        </ol>
      </div>

      <p v-if="remainingIssue" class="svc-diag__muted" data-testid="diagnostic-remaining">
        {{ t('serviceCenter.guide.remainingIssue', { issue: remainingIssue }) }}
      </p>
      <dl v-if="summary" class="svc-diag__stats" data-testid="diagnostic-stats">
        <div v-for="stat in stats" :key="stat.id">
          <dt>{{ stat.label }}</dt>
          <dd :class="stat.tone">{{ stat.value }}</dd>
        </div>
      </dl>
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
        wrap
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
        <span class="svc-diag__caption">
          <span class="i-ph-wrench" aria-hidden="true"></span>
          {{ t('serviceCenter.diagnostics.remediationsTitle') }}
          <span class="svc-diag__count">{{ remediations.length }}</span>
        </span>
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
            v-else-if="canWrite"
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
        <h3 class="svc-diag__section-title svc-diag__caption">
          <span class="i-ph-git-branch" aria-hidden="true"></span>
          {{ t('serviceCenter.diagnostics.relayPathsTitle') }}
        </h3>
        <ul class="svc-diag__rows svc-diag__paths">
          <li
            v-for="(pathReport, pathIndex) in relayPaths"
            :key="pathIndex"
            class="svc-diag__path"
            :data-state="pathReport.success ? 'success' : 'error'"
          >
            <div class="svc-diag__row-main">
              <strong>{{ t('serviceCenter.diagnostics.pathIndex', { index: pathIndex + 1 }) }}</strong>
              <span v-if="pathReport.selected" class="svc-diag__selected">{{ t('serviceCenter.diagnostics.selectedPath') }}</span>
            </div>
            <div class="svc-diag__row-side">
              <span v-if="!pathReport.success" class="svc-diag__error-text">{{ t('serviceCenter.diagnostics.fail') }}</span>
              <span v-if="pathReport.latency_ms" :class="latencyToneClass(pathReport.latency_ms)">{{ pathReport.latency_ms }} ms</span>
              <span v-else-if="pathReport.success">{{ t('serviceCenter.diagnostics.ok') }}</span>
            </div>
            <ul v-if="pathReport.hops?.length" class="svc-diag__hops">
              <li v-for="(hop, hopIndex) in pathReport.hops" :key="hopIndex" :data-failed="!hopIsOk(hop) || undefined">
                <span>{{ formatHopLabel(hop) }}</span>
                <span v-if="!hopIsOk(hop)" class="svc-diag__error-text">{{ t('serviceCenter.diagnostics.fail') }}</span>
                <span v-else :class="latencyToneClass(hop.latency_ms)">{{ hopHasLatency(hop) ? `${hop.latency_ms} ms` : t('serviceCenter.diagnostics.ok') }}</span>
              </li>
            </ul>
            <p v-if="pathReport.error" class="svc-diag__error-text svc-diag__row-wide">{{ safeChangeText(pathReport.error) }}</p>
          </li>
        </ul>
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
          <span class="svc-diag__caption">
            <span class="i-ph-cube" aria-hidden="true"></span>
            {{ t('serviceCenter.diagnostics.backendsTitle') }}
            <span class="svc-diag__count">{{ backendSummaries.length }}</span>
          </span>
          <span
            class="svc-diag__caret i-ph-caret-down"
            :class="{ 'svc-diag__caret--open': showBackends }"
            aria-hidden="true"
          ></span>
        </button>

        <ul v-if="showBackends" class="svc-diag__rows">
          <li v-for="backend in backendSummaries" :key="backend.backend" class="svc-diag__row">
            <div class="svc-diag__row-main">
              <code class="svc-diag__mono">{{ safeChangeText(backend.backend) }}</code>
              <span v-if="backend.adaptive?.preferred" class="svc-diag__selected">{{ t('serviceCenter.diagnostics.preferred') }}</span>
            </div>
            <div class="svc-diag__row-side">
              <span v-if="backendErrors.has(backend.backend)" class="svc-diag__error-text">{{ t('serviceCenter.diagnostics.responseErrors', { count: backendErrors.get(backend.backend) }) }}</span>
              <span v-if="backend.summary?.failed > 0" class="svc-diag__error-text">{{ t('serviceCenter.diagnostics.connectionFailed') }} {{ backend.summary.failed }}</span>
              <span>{{ t('serviceCenter.diagnostics.connected') }} {{ backend.summary?.succeeded ?? 0 }} / {{ backend.summary?.sent ?? 0 }}</span>
              <span v-if="backend.summary?.quality && !backendErrors.has(backend.backend)" data-testid="diagnostic-backend-quality">{{ qualityLabel(backend.summary.quality) }}</span>
              <span :class="latencyToneClass(backend.summary?.avg_latency_ms)">{{ formatLatency(backend.summary?.avg_latency_ms) }}</span>
            </div>
            <div v-if="backend.adaptive" class="svc-diag__row-wide svc-diag__muted">
              <span>{{ t('serviceCenter.diagnostics.historyLatency') }} {{ formatLatency(backend.adaptive.latency_ms) }}</span>
              <span>{{ t('serviceCenter.diagnostics.stability') }} {{ formatPercent(backend.adaptive.stability) }}</span>
              <span>{{ t('serviceCenter.diagnostics.recent24h') }} {{ backend.adaptive.recent_succeeded ?? 0 }} / {{ backend.adaptive.recent_failed ?? 0 }}</span>
            </div>
          </li>
        </ul>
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
          <span class="svc-diag__caption">
            <span class="i-ph-pulse" aria-hidden="true"></span>
            {{ t('serviceCenter.diagnostics.samplesTitle') }}
            <span class="svc-diag__count">{{ samples.length }}</span>
            <span v-if="failedSamples.length" class="svc-diag__error-text">{{ t('serviceCenter.diagnostics.anomalies') }} {{ failedSamples.length }}</span>
          </span>
          <span
            class="svc-diag__caret i-ph-caret-down"
            :class="{ 'svc-diag__caret--open': showSamples }"
            aria-hidden="true"
          ></span>
        </button>

        <BaseSegmented
          v-if="showSamples && failedSamples.length && failedSamples.length < samples.length"
          v-model="sampleScope"
          class="svc-diag__sample-filter"
          :aria-label="t('serviceCenter.diagnostics.samplesTitle')"
          :options="sampleOptions"
          size="sm"
          data-testid="diagnostic-sample-filter"
        />
        <ul v-if="showSamples" class="svc-diag__rows" data-testid="diagnostic-sample-list">
          <li v-for="sample in shownSamples" :key="`${sample.attempt}-${sample.backend}`" class="svc-diag__row">
            <div class="svc-diag__row-main">
              <span class="svc-diag__muted">
                <span :class="sample.success && !serverError(sample) ? 'svc-diag__ok i-ph-check-circle' : 'svc-diag__error-text i-ph-x-circle'" aria-hidden="true"></span>
                #{{ sample.attempt }}
              </span>
              <code class="svc-diag__mono">{{ safeChangeText(sample.backend) || '—' }}</code>
            </div>
            <div class="svc-diag__row-side">
              <span v-if="isHttp && sample.status_code" :class="{ 'svc-diag__error-text': sample.status_code >= 500, 'svc-diag__lat--warning': sample.status_code >= 400 && sample.status_code < 500 }">HTTP {{ sample.status_code }}</span>
              <span v-if="sample.success">{{ formatLatency(sample.latency_ms) }}</span>
              <span v-else class="svc-diag__error-text">{{ safeChangeText(sample.error) || t('serviceCenter.diagnostics.fail') }}</span>
            </div>
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>

<script setup>
import ServiceActionPreview from '../editor/ServiceActionPreview.vue'
import { serviceActionInput } from '../editor/serviceChanges'
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseSegmented, CopyField } from '../../base'
import CopyButton from '../../common/CopyButton.vue'
import {
  diagnosticFinished,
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
import { useResourceAccess } from '../../../context/resourceAccess.js'
import {
  formatListenErrorSummary,
  formatRemediationDescription,
  formatRemediationTitle
} from '../serviceBackendMessages.js'
import { serviceIssues } from './serviceHealth.js'
import { isLoopbackEntry } from '../serviceHosts.js'
import { findAgentName, formatServiceTimestamp, serviceBackendLatency, serviceCanDiagnose, serviceHeadline } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] }
})

const emit = defineEmits(['edit-service', 'refresh'])

const { locale, t } = useI18n()
const { canWrite } = useResourceAccess()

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
const sampleScope = ref('all')

const isHttp = computed(() => props.service.kind === 'web')
const portProtocol = computed(() => String(props.service.entry?.protocol || '').toLowerCase())
const isUdpService = computed(() => !isHttp.value && portProtocol.value === 'udp')
const isTcpUdpService = computed(() => !isHttp.value && portProtocol.value === 'tcp_udp')
const unavailableReason = computed(() => {
  if (!canWrite.value) return t('overview.readOnly')
  if (props.service.status === 'deleting' || props.service.deletion?.pending) return t('serviceCenter.diagnostics.deleting')
  if (props.service.enabled === false || props.service.status === 'disabled') return t('serviceCenter.diagnostics.disabled')
  return ''
})
const runBlocked = computed(() => !canWrite.value || forbidden.value || !serviceCanDiagnose(props.service))
const activeListenError = computed(() => diagnoseListenError.value || props.service.listen_error || null)
const activeListenErrorText = computed(() => formatListenErrorSummary(activeListenError.value, t))
// The hint quotes the probe latency; without evidence the generic text remains.
const activePerformanceHint = computed(() => (
  serviceBackendLatency(props.service, t) ? props.service.performance_hint || props.service.path?.performance_hint || null : null
))
const remediations = computed(() => {
  if (unavailableReason.value) return []
  const source = diagnoseRemediations.value ?? props.service.remediations
  if (!Array.isArray(source)) return []
  return isLoopbackEntry(props.service) ? source.filter(item => item?.id !== 'copy_firewall_command') : source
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
// A diagnostic task and a policy sample are independent observations.
watch(finished, (done) => {
  if (done && initialTask.value) emit('refresh')
})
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

const summary = computed(() => task.value?.result?.summary || null)
const backendSummaries = computed(() => task.value?.result?.backends || [])
const samples = computed(() => task.value?.result?.samples || [])
// A 503 can arrive over a successful HTTP connection. Preserve the
// transport counters and describe the response independently.
function serverError(sample) {
  return sample.status_code >= 500 && sample.status_code <= 599
}
const responseErrors = computed(() => samples.value.filter(serverError))
const backendErrors = computed(() => {
  const counts = new Map()
  for (const sample of responseErrors.value) counts.set(sample.backend, (counts.get(sample.backend) || 0) + 1)
  return counts
})
const failedSamples = computed(() => samples.value.filter(sample => !sample.success || serverError(sample)))
const shownSamples = computed(() => sampleScope.value === 'failed' ? failedSamples.value : samples.value)
const sampleOptions = computed(() => [
  { value: 'all', label: t('common.all'), count: samples.value.length },
  { value: 'failed', label: t('serviceCenter.diagnostics.failedOnly'), count: failedSamples.value.length }
])
const relayPaths = computed(() => task.value?.result?.relay_paths || [])
const hasRelayPaths = computed(() => relayPaths.value.length > 0)
const pathStats = computed(() => {
  const total = relayPaths.value.length
  const success = relayPaths.value.filter((p) => p.success).length
  return { total, success, failed: total - success }
})

const stats = computed(() => {
  const result = summary.value || {}
  const paths = hasRelayPaths.value
  const failed = paths ? pathStats.value.failed : Number(result.failed) || 0
  const rows = [
    { id: 'total', label: t(`serviceCenter.diagnostics.${paths ? 'totalPaths' : 'totalProbes'}`), value: paths ? pathStats.value.total : result.sent ?? 0 },
    { id: 'ok', label: t(`serviceCenter.diagnostics.${paths ? 'successPaths' : 'connected'}`), value: paths ? pathStats.value.success : result.succeeded ?? 0 }
  ]
  if (failed > 0) {
    rows.push({ id: 'failed', label: t(`serviceCenter.diagnostics.${paths ? 'failedPaths' : 'connectionFailed'}`), value: failed, tone: 'svc-diag__lat--danger' })
  }
  if (responseErrors.value.length) {
    rows.push({ id: 'http', label: 'HTTP 5xx', value: responseErrors.value.length, tone: 'svc-diag__lat--danger' })
  }
  rows.push({ id: 'latency', label: t('serviceCenter.diagnostics.avgLatency'), value: formatLatency(result.avg_latency_ms), tone: latencyToneClass(result.avg_latency_ms) })
  return rows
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
  const response = responseErrors.value[0]
  if (response && !summary.value?.failed && taskState.value !== 'failed') {
    return {
      tone: 'warning',
      headline: t('serviceCenter.guide.serverResponse', { code: response.status_code }),
      detail: t('serviceCenter.guide.reviewSamples'),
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

const remainingIssue = computed(() => {
  if (conclusionTone.value !== 'success') return ''
  const state = serviceHeadline(props.service, t, locale.value)
  return ['warning', 'danger'].includes(state.tone) ? state.label : ''
})
const currentIssues = computed(() => serviceIssues(props.service))
const expandRemediations = computed(() => {
  if (busy.value) return false
  if (activeListenError.value) return true
  // The origin replied over HTTP. An entry firewall command cannot
  // resolve a 5xx, so keep that optional reference behind its disclosure.
  if (responseErrors.value.length && remediations.value.every(item => item.id === 'copy_firewall_command')) return false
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
  sampleScope.value = 'all'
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
      : safeChangeText(err?.message) || t('serviceCenter.diagnostics.startFailed')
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
  if (!canWrite.value || !item || runningRemediationId.value || busy.value || deniedActions.value.includes(item.id)) return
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
  return ''
}

function formatPercent(value) {
  if (value == null) return '—'
  const n = Number(value)
  return Number.isFinite(n) ? `${Math.round(n * 100)}%` : '—'
}

function hopHasLatency(hop) {
  return hop?.latency_ms != null && hop.latency_ms !== '' && Number.isFinite(Number(hop.latency_ms))
}

function hopIsOk(hop) {
  return hop?.state ? hop.state === 'success' : Boolean(hop?.success)
}

function formatHopLabel(hop) {
  const from = hop?.from === 'client'
    ? t('serviceCenter.diagnostics.hopEntry')
    : (hop?.from_listener_name || (hop?.from_listener_id ? `#${hop.from_listener_id}` : (safeChangeText(hop?.from) || '—')))
  const to = hop?.to_listener_name
    || (hop?.to_listener_id ? `#${hop.to_listener_id}` : (safeChangeText(hop?.to) || '—'))
  return `${from} → ${to}`
}

const safeSummary = computed(() => {
  // Deliberately exclude names, URLs, sample text, and backend errors. They
  // can contain authorization material even when the URL itself looks safe.
  const issues = currentIssues.value
  const pending = issues.filter(issue => issue.state === 'pending').length
  const failed = issues.filter(issue => issue.state === 'failed').length
  const lines = [
    t('serviceCenter.diagnostics.summaryId', { id: Number(props.service.id), revision: Number(props.service.revision) || 0 }),
    t('serviceCenter.diagnostics.summaryFailures', { failed, pending })
  ]
  if (finished.value && summary.value) {
    lines.push(t('serviceCenter.diagnostics.summaryProbes', {
      ok: Number(summary.value.succeeded) || 0, failed: Number(summary.value.failed) || 0
    }))
  }
  if (responseErrors.value.length) {
    const codes = [...new Set(responseErrors.value.map(sample => 'HTTP ' + sample.status_code))]
    lines.push(t('serviceCenter.diagnostics.responseErrors', { count: responseErrors.value.length }) + ' · ' + codes.join(', '))
  }
  return lines.join('\n')
})

defineExpose({ runDiagnostics })
</script>

<style scoped>
.svc-diag {
  container: diagnostics / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}

.svc-diag__hero,
.svc-diag__hero-info,
.svc-diag__hero-actions,
.svc-diag__running {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-diag__hero { justify-content: space-between; flex-wrap: wrap; gap: var(--space-3); }
.svc-diag__hero-info { flex-wrap: wrap; column-gap: var(--space-3); }
.svc-diag__hero-actions { flex-wrap: wrap; }
.svc-diag__hero-actions :deep(.btn),
.svc-diag__remediation-item :deep(.btn) {
  max-width: 100%;
  white-space: normal;
  height: auto;
  text-align: start;
}

.svc-diag__caption, .svc-diag__hero-info h2 {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.svc-diag__caption > [aria-hidden],
.svc-diag__hero-info h2 > [aria-hidden] {
  color: var(--color-primary);
  font-size: var(--text-base);
}

.svc-diag__count,
.svc-diag__selected {
  padding: 2px var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.svc-diag__selected {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.svc-diag__sample-filter {
  justify-self: start;
  margin-block: var(--space-2);
}


.svc-diag__hero-info h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  font-size: var(--text-base);
}

.svc-diag__idle,
.svc-diag__running p {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}
.svc-diag__idle { margin-top: calc(-1 * var(--space-2)); }

.svc-diag__running { align-items: baseline; gap: var(--space-3); }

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

.svc-diag__success,
.svc-diag__guide { display: grid; gap: var(--space-1); }
.svc-diag__success {
  padding: var(--space-3);
  background: var(--color-success-soft);
  border-radius: var(--radius-md);
}

.svc-diag__ok { color: var(--color-success-text); }

.svc-diag__success strong {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-success-text);
  font-weight: var(--font-semibold);
}
.svc-diag__success strong > span { flex-shrink: 0; width: 1.125rem; height: 1.125rem; }

.svc-diag__callout-text { margin: 0; }

.svc-diag__suggestions {
  margin: var(--space-1) 0 0;
  padding-left: var(--space-5);
  color: var(--color-text-secondary);
  display: grid;
  gap: var(--space-1);
}

.svc-diag__stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 7rem), 1fr));
  gap: var(--space-3);
  margin: 0;
}

.svc-diag__stats > div {
  display: grid;
  align-content: space-between;
  gap: var(--space-1);
  padding-inline-start: var(--space-3);
  border-left: 2px solid var(--color-border-default);
}

.svc-diag__stats dt { font-size: var(--text-xs); color: var(--color-text-secondary); }
.svc-diag__stats dd { margin: 0; font-size: var(--text-lg); font-weight: var(--font-semibold); }

.svc-diag__section,
.svc-diag__remediations {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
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

.svc-diag__lat--warning { color: var(--color-warning-text); }
.svc-diag__lat--danger { color: var(--color-danger-text); }

/* Results are plain rows: subject on the left, figures on the right. */
.svc-diag__rows,
.svc-diag__hops { margin: 0; padding: 0; list-style: none; }

.svc-diag__row {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-1) var(--space-4);
  padding-block: var(--space-2-5);
}
.svc-diag__row + .svc-diag__row { border-top: 1px solid var(--color-border-subtle); }

.svc-diag__row-main,
.svc-diag__row-side,
.svc-diag__row-wide {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 var(--space-3);
  min-width: 0;
}
.svc-diag__row-side { color: var(--color-text-secondary); }
.svc-diag__row-wide { flex-basis: 100%; }

.svc-diag__paths {
  display: grid;
  gap: var(--space-3);
  margin-top: var(--space-2);
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 21rem), 1fr));
}

.svc-diag__path {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-content: start;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
}

.svc-diag__path[data-state="error"] { border-color: var(--color-danger-border); }
.svc-diag__path .svc-diag__row-side { font-weight: var(--font-semibold); }
.svc-diag__path .svc-diag__row-wide { grid-column: 1 / -1; }

.svc-diag__hops {
  grid-column: 1 / -1;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.svc-diag__hops li {
  position: relative;
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: var(--space-2);
  padding: var(--space-1) 0 var(--space-1) var(--space-4);
}

.svc-diag__hops li::before {
  content: '';
  position: absolute;
  top: calc(var(--space-1) + 0.5em);
  left: 1px;
  width: 0.4375rem;
  height: 0.4375rem;
  background: var(--color-success-mark);
  border-radius: var(--radius-full);
}

.svc-diag__hops li[data-failed]::before { background: var(--color-danger-mark); border-radius: 1px; }
.svc-diag__hops li:not(:last-child)::after {
  content: '';
  position: absolute;
  left: 4px;
  top: calc(var(--space-1) + 0.5em + 9px);
  height: calc(100% - 11px);
  border-left: 1px solid var(--color-border-strong);
}

.svc-diag__hops li > :last-child { flex-shrink: 0; }

.svc-diag__hero-info p {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-3);
  margin: 0;
}

.svc-diag__muted {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-diag__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-diag__error-text { margin: 0; color: var(--color-danger-text); }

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
}

.svc-diag__remediation-desc {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

@container diagnostics (width < 36rem) {
  .svc-diag__hero-actions { width: 100%; }
  .svc-diag__hero-actions :deep(.btn) { flex: 1 1 auto; justify-content: center; text-align: center; }
  .svc-diag__collapse { min-height: 2.5rem; }
  .svc-diag__row-side { gap: var(--space-1) var(--space-2); }
}

@container diagnostics (width < 23rem) {
  .svc-diag__stats { gap: var(--space-2); }
  .svc-diag__stats:has(> div:nth-child(3):last-child) { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .svc-diag__stats > div { padding-inline-start: var(--space-2); }
  .svc-diag__stats dd { font-size: var(--text-base); }
}

@media (max-width: 640px) {
  .svc-diag { padding: var(--space-4); gap: var(--space-3); }
}

@media (prefers-reduced-motion: reduce) {
  .svc-diag__pulse { animation: none; }
  .svc-diag__caret { transition: none; }
}
</style>

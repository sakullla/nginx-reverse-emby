<template>
  <BaseModal
    :model-value="modelValue"
    :title="title"
    size="xl"
    :show-footer="true"
    :close-on-click-modal="!busy"
    :prevent-close="busy"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="diagnostic-modal">
      <div class="diagnostic-modal__hero">
        <div class="diagnostic-modal__hero-text">
          <div class="diagnostic-modal__eyebrow">{{ kindLabel }}</div>
          <h3 class="diagnostic-modal__headline">{{ ruleLabel }}</h3>
          <p class="diagnostic-modal__subtitle">{{ endpointLabel }}</p>
          <p v-if="agentLabel" class="diagnostic-modal__meta">{{ locale === 'en-US' ? `Node: ${agentLabel}` : `节点: ${agentLabel}` }}</p>
        </div>
        <span
          class="diagnostic-modal__state"
          :class="`diagnostic-modal__state--${tone}`"
          role="status"
          aria-live="polite"
          data-test="diagnostic-state"
        >
          {{ stateLabel }}
        </span>
      </div>

      <div v-if="busy" class="diagnostic-modal__loading">
        <div class="diagnostic-modal__pulse"></div>
        <div>
          <div class="diagnostic-modal__loading-title">正在从节点执行实探</div>
          <div class="diagnostic-modal__loading-text">这会直接测试实际链路延迟和丢包，不是静态估算。</div>
        </div>
      </div>

      <template v-else>
        <div v-if="task?.error" class="diagnostic-modal__error">
          {{ task.error }}
        </div>

        <div class="diagnostic-conclusion" :class="`diagnostic-conclusion--${conclusion.tone}`">
          <div class="diagnostic-conclusion__headline">{{ conclusion.headline }}</div>
          <p v-if="conclusion.detail" class="diagnostic-conclusion__detail">{{ conclusion.detail }}</p>
          <ul v-if="conclusion.suggestions.length" class="diagnostic-conclusion__suggestions">
            <li v-for="(suggestion, index) in conclusion.suggestions" :key="index">{{ suggestion }}</li>
          </ul>
        </div>

        <template v-if="summary">
        <div class="diagnostic-modal__stats">
          <div class="diagnostic-stat">
            <span class="diagnostic-stat__label">{{ hasRelayPaths ? '总路径数' : '总测试数' }}</span>
            <strong class="diagnostic-stat__value">{{ hasRelayPaths ? pathStats.total : (summary.sent ?? 0) }}</strong>
          </div>
          <div class="diagnostic-stat diagnostic-stat--success">
            <span class="diagnostic-stat__label">{{ hasRelayPaths ? '成功路径' : '成功' }}</span>
            <strong class="diagnostic-stat__value">{{ hasRelayPaths ? pathStats.success : (summary.succeeded ?? 0) }}</strong>
          </div>
          <div class="diagnostic-stat diagnostic-stat--danger">
            <span class="diagnostic-stat__label">{{ hasRelayPaths ? '失败路径' : '失败' }}</span>
            <strong class="diagnostic-stat__value">{{ hasRelayPaths ? pathStats.failed : (summary.failed ?? 0) }}</strong>
          </div>
        </div>

        <!-- Relay Paths -->
        <div v-if="hasRelayPaths" class="diagnostic-section">
          <div class="diagnostic-section__title">Relay 路径探测</div>
          <div v-for="(pathReport, pathIndex) in relayPaths" :key="pathIndex" class="relay-path-card">
            <div class="relay-path-card__header">
              <span class="relay-path-card__name">{{ locale === 'en-US' ? `Path ${pathIndex + 1}` : `路径 ${pathIndex + 1}` }}</span>
              <span v-if="pathReport.selected" class="pill pill--success">已选中</span>
              <span :class="`pill pill--${pathReport.success ? 'success' : 'danger'}`">
                {{ pathReport.success ? '成功' : '失败' }}
              </span>
              <span v-if="pathReport.latency_ms" class="relay-path-card__latency">{{ pathReport.latency_ms }} ms</span>
            </div>
            <div class="diagnostic-table">
              <div class="diagnostic-table__header">
                <span>链路</span>
                <span class="diagnostic-table__header-center">状态</span>
                <span class="diagnostic-table__header-center">延迟</span>
                <span class="diagnostic-table__header-center">质量</span>
              </div>
              <div
                v-for="(hop, hopIndex) in pathReport.hops"
                :key="hopIndex"
                class="diagnostic-table__row"
                :class="{ 'diagnostic-table__row--failed': hopIsFailed(hop) }"
              >
                <div class="diagnostic-table__cell diagnostic-table__cell--hop">
                  <span class="diagnostic-table__status-icon" :class="hopStatusIconClass(hop)" aria-hidden="true">
                    {{ hopStatusIcon(hop) }}
                  </span>
                  <span class="diagnostic-table__hop-label">{{ formatHopLabel(hop) }}</span>
                </div>
                <div class="diagnostic-table__cell diagnostic-table__cell--status">
                  <span class="diagnostic-table__mobile-label">状态</span>
                  <span :class="`pill pill--${hopStatusTone(hop)}`">
                    {{ hopStatusLabel(hop) }}
                  </span>
                </div>
                <div class="diagnostic-table__cell diagnostic-table__cell--latency">
                  <span class="diagnostic-table__mobile-label">延迟</span>
                  <span :class="hopLatencyClass(hop)">
                    {{ hopHasLatency(hop) ? (hop.latency_ms + ' ms') : '—' }}
                  </span>
                </div>
                <div class="diagnostic-table__cell diagnostic-table__cell--quality">
                  <span class="diagnostic-table__mobile-label">质量</span>
                  <span :class="`pill pill--${qualityToneFor(hopQualityLabel(hop))}`">
                    {{ hopQualityLabel(hop) }}
                  </span>
                </div>
              </div>
            </div>
            <div v-if="pathReport.error" class="relay-path-card__error">{{ pathReport.error }}</div>
          </div>
        </div>

        <div v-if="backendSummaries.length" class="diagnostic-modal__backends">
          <button type="button" class="diagnostic-modal__section-title diagnostic-modal__section-title--toggle" @click="showBackends = !showBackends">
            <span>后端延迟</span>
            <span v-if="backendSummaries.length" class="diagnostic-modal__sample-count">{{ locale === 'en-US' ? `${backendSummaries.length} items` : `${backendSummaries.length} 个` }}</span>
            <span class="diagnostic-modal__toggle" :class="{ 'diagnostic-modal__toggle--open': showBackends }">▸</span>
          </button>
          <Transition name="slide-expand">
            <div v-if="showBackends" class="diagnostic-backend-list">
              <article v-for="backend in backendSummaries" :key="backend.backend" class="diagnostic-backend-item">
                <div class="diagnostic-backend-item__header">
                  <code class="diagnostic-backend-item__name">{{ backendDisplayLabel(backend) }}</code>
                  <div class="diagnostic-backend-item__badges">
                    <span v-if="backend.adaptive?.preferred" class="diagnostic-backend-item__preferred">当前优选</span>
                    <span v-if="hasProbeSummary(backend)" class="diagnostic-backend-item__quality" :class="`diagnostic-backend-item__quality--${qualityToneFor(probeSummaryFor(backend)?.quality)}`">
                      {{ qualityLabelFor(probeSummaryFor(backend)?.quality) }}
                    </span>
                  </div>
                </div>

                <div class="diagnostic-backend-item__metrics">
                  <div class="diagnostic-metric">
                    <span class="diagnostic-metric__label">延迟</span>
                    <strong class="diagnostic-metric__value">{{ formatProbeLatency(backend) }}</strong>
                  </div>
                  <div class="diagnostic-metric">
                    <span class="diagnostic-metric__label">成功</span>
                    <strong class="diagnostic-metric__value">{{ formatProbeSuccess(backend) }}</strong>
                  </div>
                  <div class="diagnostic-metric">
                    <span class="diagnostic-metric__label">失败</span>
                    <strong class="diagnostic-metric__value">{{ formatProbeFailed(backend) }}</strong>
                  </div>
                  <div class="diagnostic-metric">
                    <span class="diagnostic-metric__label">质量</span>
                    <strong class="diagnostic-metric__value">{{ formatProbeQuality(backend) }}</strong>
                  </div>
                </div>

                <button type="button" class="diagnostic-backend-item__toggle" @click="toggleAdaptive(backend.backend)">
                  <span>{{ isAdaptiveExpanded(backend.backend) ? '收起历史统计' : '历史统计' }}</span>
                  <span class="diagnostic-backend-item__toggle-icon" :class="{ 'diagnostic-backend-item__toggle-icon--open': isAdaptiveExpanded(backend.backend) }">▸</span>
                </button>

                <Transition name="slide-expand">
                  <div v-if="isAdaptiveExpanded(backend.backend)" class="diagnostic-backend-item__details">
                    <div class="diagnostic-backend-item__details-grid">
                      <div class="diagnostic-factor">
                        <span class="diagnostic-factor__label">历史延迟</span>
                        <strong class="diagnostic-factor__value">{{ formatHistoryLatency(displayAdaptive(backend)) }}</strong>
                      </div>
                      <div class="diagnostic-factor">
                        <span class="diagnostic-factor__label">稳定性</span>
                        <strong class="diagnostic-factor__value">{{ formatPercent(displayAdaptive(backend)?.stability) }}</strong>
                      </div>
                      <div class="diagnostic-factor">
                        <span class="diagnostic-factor__label">近24h成功</span>
                        <strong class="diagnostic-factor__value">{{ displayAdaptive(backend)?.recent_succeeded ?? 0 }}</strong>
                      </div>
                      <div class="diagnostic-factor">
                        <span class="diagnostic-factor__label">近24h失败</span>
                        <strong class="diagnostic-factor__value">{{ displayAdaptive(backend)?.recent_failed ?? 0 }}</strong>
                      </div>
                      <div v-if="showHTTPAdaptiveMetrics" class="diagnostic-factor">
                        <span class="diagnostic-factor__label">持续吞吐</span>
                        <strong class="diagnostic-factor__value">{{ formatThroughput(displayAdaptive(backend)?.sustained_throughput_bps) }}</strong>
                      </div>
                      <div v-if="showHTTPAdaptiveMetrics" class="diagnostic-factor">
                        <span class="diagnostic-factor__label">综合性能</span>
                        <strong class="diagnostic-factor__value">{{ formatScore(displayAdaptive(backend)?.performance_score) }}</strong>
                      </div>
                      <div v-if="showHTTPAdaptiveMetrics" class="diagnostic-factor">
                        <span class="diagnostic-factor__label">异常检测</span>
                        <strong class="diagnostic-factor__value">{{ outlierLabel(displayAdaptive(backend)?.outlier) }}</strong>
                      </div>
                      <div class="diagnostic-factor">
                        <span class="diagnostic-factor__label">流量阶段</span>
                        <strong class="diagnostic-factor__value">{{ trafficShareLabel(displayAdaptive(backend)?.traffic_share_hint) }}</strong>
                      </div>
                    </div>
                    <div v-if="showHTTPAdaptiveMetrics && displayAdaptive(backend)?.reason" class="diagnostic-backend-item__reason">
                      {{ locale === 'en-US' ? `Reason: ${reasonLabel(displayAdaptive(backend)?.reason)}` : `原因: ${reasonLabel(displayAdaptive(backend)?.reason)}` }}
                    </div>
                    <div v-if="backend.children?.length" class="diagnostic-backend-item__children">
                      <div class="diagnostic-backend-item__child-title">已解析候选</div>
                      <div class="diagnostic-child-list">
                        <div v-for="child in backend.children" :key="child.backend" class="diagnostic-child-item">
                          <code class="diagnostic-child-item__name">{{ backendDisplayLabel(child) }}</code>
                          <code v-if="backendDisplayAddress(child)" class="diagnostic-child-item__address">{{ backendDisplayAddress(child) }}</code>
                          <span v-if="child.adaptive?.preferred" class="diagnostic-backend-item__preferred">当前优选</span>
                          <span class="diagnostic-child-item__metric">{{ locale === 'en-US' ? `History Latency ${formatHistoryLatency(child.adaptive)}` : `历史延迟 ${formatHistoryLatency(child.adaptive)}` }}</span>
                          <span class="diagnostic-child-item__metric">{{ locale === 'en-US' ? `Stability ${formatPercent(child.adaptive?.stability)}` : `稳定性 ${formatPercent(child.adaptive?.stability)}` }}</span>
                          <span class="diagnostic-child-item__metric">{{ locale === 'en-US' ? `24h OK ${child.adaptive?.recent_succeeded ?? 0}` : `近24h成功 ${child.adaptive?.recent_succeeded ?? 0}` }}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                </Transition>
              </article>
            </div>
          </Transition>
        </div>

        <div class="diagnostic-modal__samples">
          <button type="button" class="diagnostic-modal__section-title diagnostic-modal__section-title--toggle" @click="showSamples = !showSamples">
            <span>探测样本</span>
            <span v-if="samples.length" class="diagnostic-modal__sample-count">{{ locale === 'en-US' ? `${samples.length} runs` : `${samples.length} 次` }}</span>
            <span class="diagnostic-modal__toggle" :class="{ 'diagnostic-modal__toggle--open': showSamples }">▸</span>
          </button>
          <div v-if="showSamples" class="diagnostic-sample-list">
            <div class="diagnostic-sample" v-for="sample in samples" :key="`${sample.attempt}-${sample.backend}`" :class="{ 'diagnostic-sample--failed': !sample.success }">
              <div class="diagnostic-sample__left">
                <span class="diagnostic-sample__attempt">#{{ sample.attempt }}</span>
                <span v-if="isHTTP && sample.status_code" class="diagnostic-sample__status" :class="`diagnostic-sample__status--${httpStatusTone(sample.status_code)}`">{{ sample.status_code }}</span>
                <div class="diagnostic-sample__backend-wrap">
                  <code class="diagnostic-sample__backend">{{ backendDisplayLabel(sample) || '-' }}</code>
                  <code v-if="backendDisplayAddress(sample)" class="diagnostic-sample__backend-address">{{ backendDisplayAddress(sample) }}</code>
                </div>
              </div>
              <div class="diagnostic-sample__right">
                <span v-if="sample.success">{{ sample.latency_ms }} ms</span>
                <span v-else>{{ sample.error || '失败' }}</span>
              </div>
            </div>
          </div>
        </div>
        </template>
      </template>

    </div>

    <template #footer>
      <BaseButton
        v-if="!busy"
        variant="secondary"
        size="sm"
        data-test="diagnostic-copy-summary"
        @click="handleCopySummary"
      >{{ summaryCopied ? '已复制摘要' : '复制摘要' }}</BaseButton>
      <BaseButton
        v-if="canRetry"
        variant="primary"
        size="sm"
        :disabled="busy"
        :loading="busy"
        data-test="diagnostic-retry"
        @click="$emit('retry')"
      >重新诊断</BaseButton>
      <BaseButton
        variant="secondary"
        size="sm"
        :disabled="busy"
        data-test="diagnostic-close"
        @click="$emit('update:modelValue', false)"
      >关闭</BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import BaseModal from './base/BaseModal.vue'
import BaseButton from './base/BaseButton.vue'
import { diagnosticStateLabel, diagnosticStateTone } from '../hooks/useDiagnostics'
import { buildDiagnosticConclusion } from '../utils/diagnosticConclusion'
import { copyText } from '../utils/clipboard.js'
import { messageStore } from '../stores/messages.js'
import { locale } from '../i18n/index.js'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  task: { type: Object, default: null },
  kind: { type: String, default: 'http' },
  ruleLabel: { type: String, default: '' },
  endpointLabel: { type: String, default: '' },
  agentLabel: { type: String, default: '' },
  canRetry: { type: Boolean, default: false }
})

defineEmits(['update:modelValue', 'retry'])

const state = computed(() => props.task?.state || 'pending')
const busy = computed(() => !['completed', 'failed'].includes(state.value))
const summary = computed(() => props.task?.result?.summary || null)
const title = computed(() => {
  if (locale.value === 'en-US') return props.kind === 'l4_tcp' ? 'L4 Rule Diagnostics' : 'HTTP Rule Diagnostics'
  return props.kind === 'l4_tcp' ? 'L4 规则诊断' : 'HTTP 规则诊断'
})
const kindLabel = computed(() => props.kind === 'l4_tcp' ? 'TCP PATH DIAGNOSIS' : 'HTTP PATH DIAGNOSIS')
const stateLabel = computed(() => diagnosticStateLabel(state.value))
const tone = computed(() => diagnosticStateTone(state.value))
const conclusion = computed(() => buildDiagnosticConclusion({
  kind: props.kind,
  state: state.value,
  error: props.task?.error,
  result: props.task?.result
}))
const agentLabel = computed(() => {
  const explicitLabel = props.agentLabel.trim()
  if (explicitLabel) return explicitLabel
  return props.task?.agent_id || ''
})
const backendSummaries = computed(() => props.task?.result?.backends || [])
const samples = computed(() => props.task?.result?.samples || [])
const relayPaths = computed(() => props.task?.result?.relay_paths || [])
const selectedRelayPath = computed(() => props.task?.result?.selected_relay_path || [])
const hasRelayPaths = computed(() => relayPaths.value.length > 0)
const pathStats = computed(() => {
  const paths = relayPaths.value
  if (!paths.length) return null
  const total = paths.length
  const success = paths.filter(p => p.success).length
  return { total, success, failed: total - success }
})

const isHTTP = computed(() => props.kind === 'http')
const showHTTPAdaptiveMetrics = computed(() => isHTTP.value)
const backendTableGridStyle = computed(() => ({
  gridTemplateColumns: isHTTP.value
    ? '1fr 70px 70px 70px 90px 70px'
    : '1fr 70px 70px 70px 70px'
}))

const showSamples = ref(false)
const showBackends = ref(false)
const expandedAdaptive = ref(new Set())
const summaryCopied = ref(false)
let summaryResetTimer = null

function clearSummaryResetTimer() {
  if (summaryResetTimer) {
    clearTimeout(summaryResetTimer)
    summaryResetTimer = null
  }
}

watch(
  () => [props.modelValue, props.task],
  () => {
    summaryCopied.value = false
    clearSummaryResetTimer()
  }
)

onUnmounted(() => {
  clearSummaryResetTimer()
})

function buildDiagnosticSummary() {
  const lines = []
  lines.push(`[${title.value}] ${props.ruleLabel || '-'}`)
  if (props.endpointLabel) lines.push(`目标: ${props.endpointLabel}`)
  if (agentLabel.value) lines.push(`节点: ${agentLabel.value}`)
  lines.push(`状态: ${stateLabel.value}`)
  if (conclusion.value?.headline) lines.push(`结论: ${conclusion.value.headline}`)
  if (conclusion.value?.detail) lines.push(`详情: ${conclusion.value.detail}`)
  if (props.task?.error && props.task.error !== conclusion.value?.detail) {
    lines.push(`错误: ${props.task.error}`)
  }
  if (summary.value) {
    if (hasRelayPaths.value && pathStats.value) {
      lines.push(`路径统计: 总计 ${pathStats.value.total} / 成功 ${pathStats.value.success} / 失败 ${pathStats.value.failed}`)
    } else {
      lines.push(`探测统计: 总计 ${summary.value.sent ?? 0} / 成功 ${summary.value.succeeded ?? 0} / 失败 ${summary.value.failed ?? 0}`)
    }
    const avgLatency = Number(summary.value.avg_latency_ms)
    if (Number.isFinite(avgLatency) && avgLatency > 0) {
      lines.push(`平均延迟: ${avgLatency} ms`)
    }
  }
  if (hasRelayPaths.value) {
    lines.push('Relay 路径:')
    relayPaths.value.forEach((pathReport, pathIndex) => {
      const statusText = pathReport.success ? '成功' : '失败'
      const selectedText = pathReport.selected ? ' [已选中]' : ''
      const latencyText = Number.isFinite(Number(pathReport.latency_ms)) && Number(pathReport.latency_ms) > 0
        ? ` (${pathReport.latency_ms} ms)`
        : ''
      lines.push(`- 路径 ${pathIndex + 1}${selectedText}: ${statusText}${latencyText}`)
      for (const hop of pathReport.hops || []) {
        const hopLatency = hopHasLatency(hop) ? `${hop.latency_ms} ms` : '—'
        lines.push(`  · ${formatHopLabel(hop)} | ${hopStatusLabel(hop)} | ${hopLatency} | ${hopQualityLabel(hop)}`)
      }
      if (pathReport.error) {
        lines.push(`  · 错误: ${pathReport.error}`)
      }
    })
  }
  return lines.join('\n')
}

async function handleCopySummary() {
  if (busy.value) return
  const result = await copyText(buildDiagnosticSummary())
  if (result.ok) {
    summaryCopied.value = true
    clearSummaryResetTimer()
    summaryResetTimer = setTimeout(() => {
      summaryCopied.value = false
      summaryResetTimer = null
    }, 1600)
    messageStore.success('已复制诊断摘要')
    return
  }
  messageStore.error(result.error || '复制失败，请手动复制', '复制失败')
}

function toggleAdaptive(backendName) {
  const next = new Set(expandedAdaptive.value)
  if (next.has(backendName)) next.delete(backendName)
  else next.add(backendName)
  expandedAdaptive.value = next
}

function isAdaptiveExpanded(backendName) {
  return expandedAdaptive.value.has(backendName)
}

function formatProbeLatency(backend) {
  const summary = probeSummaryFor(backend)
  if (!summary) return '-'
  const latency = Number(summary.avg_latency_ms)
  if (!Number.isFinite(latency) || latency <= 0) return '-'
  return `${latency} ms`
}

function formatProbeSuccess(backend) {
  const summary = probeSummaryFor(backend)
  if (!summary) return '-'
  return `${summary.succeeded ?? 0} / ${summary.sent ?? 0}`
}

function formatProbeFailed(backend) {
  const summary = probeSummaryFor(backend)
  if (!summary) return '-'
  return String(summary.failed ?? 0)
}

function formatProbeQuality(backend) {
  const summary = probeSummaryFor(backend)
  if (!summary) return '-'
  return qualityLabelFor(summary.quality)
}

function formatHistoryLatency(adaptive) {
  const latency = Number(adaptive?.latency_ms)
  if (!Number.isFinite(latency) || latency <= 0) return '-'
  return `${latency} ms`
}

function hasProbeSummary(backend) {
  return Boolean(probeSummaryFor(backend))
}

function probeSummaryFor(backend) {
  if (summaryHasProbeSamples(backend?.summary)) return backend.summary

  const childSummary = mergeProbeSummaries((backend?.children || []).map(child => probeSummaryFor(child)).filter(Boolean))
  if (childSummary) return childSummary

  return summaryFromSamplesForBackend(backend)
}

function summaryHasProbeSamples(summary) {
  return Number(summary?.sent || 0) > 0
}

function mergeProbeSummaries(summaries) {
  const valid = summaries.filter(summaryHasProbeSamples)
  if (!valid.length) return null

  let sent = 0
  let succeeded = 0
  let failed = 0
  let totalLatency = 0
  let minLatency = 0
  let maxLatency = 0
  for (const summary of valid) {
    const currentSent = Number(summary.sent || 0)
    const currentSucceeded = Number(summary.succeeded || 0)
    const currentFailed = Number(summary.failed || 0)
    sent += currentSent
    succeeded += currentSucceeded
    failed += currentFailed
    if (currentSucceeded > 0) {
      const avgLatency = Number(summary.avg_latency_ms || 0)
      totalLatency += avgLatency * currentSucceeded
      const currentMin = Number(summary.min_latency_ms || avgLatency)
      const currentMax = Number(summary.max_latency_ms || avgLatency)
      if (minLatency === 0 || currentMin < minLatency) minLatency = currentMin
      if (currentMax > maxLatency) maxLatency = currentMax
    }
  }

  return finalizeProbeSummary({ sent, succeeded, failed, totalLatency, minLatency, maxLatency })
}

function summaryFromSamplesForBackend(backend) {
  const matched = samples.value.filter(sample => sampleMatchesBackend(sample, backend))
  if (!matched.length) return null

  let succeeded = 0
  let totalLatency = 0
  let minLatency = 0
  let maxLatency = 0
  for (const sample of matched) {
    if (!sample.success) continue
    succeeded += 1
    const latency = Number(sample.latency_ms || 0)
    totalLatency += latency
    if (minLatency === 0 || latency < minLatency) minLatency = latency
    if (latency > maxLatency) maxLatency = latency
  }

  return finalizeProbeSummary({
    sent: matched.length,
    succeeded,
    failed: matched.length - succeeded,
    totalLatency,
    minLatency,
    maxLatency
  })
}

function sampleMatchesBackend(sample, backend) {
  if (!sample || !backend) return false
  const sampleBackend = String(sample.backend || '').trim()
  const sampleAddress = String(sample.address || '').trim()
  const identities = backendProbeIdentities(backend)
  if (sampleBackend && identities.has(sampleBackend)) return true
  if (sampleAddress && identities.has(sampleAddress)) return true

  const sampleBaseLabel = splitBackendIdentity(sampleBackend).label
  return sampleBaseLabel && identities.has(sampleBaseLabel)
}

function backendProbeIdentities(backend) {
  const identities = new Set()
  const add = (value) => {
    const text = String(value || '').trim()
    if (text) identities.add(text)
  }
  const addBackend = (value) => {
    if (!value) return
    add(value.backend)
    add(value.address)
    const identity = splitBackendIdentity(value)
    add(identity.label)
    add(identity.address)
  }
  addBackend(backend)
  for (const child of backend?.children || []) {
    addBackend(child)
  }
  return identities
}

function finalizeProbeSummary(summary) {
  const sent = Number(summary.sent || 0)
  const succeeded = Number(summary.succeeded || 0)
  const failed = Number(summary.failed || Math.max(0, sent - succeeded))
  const avgLatency = succeeded > 0 ? roundMetric(Number(summary.totalLatency || 0) / succeeded) : 0
  const result = {
    sent,
    succeeded,
    failed,
    loss_rate: sent > 0 ? roundMetric(failed / sent) : 0,
    avg_latency_ms: avgLatency,
    min_latency_ms: succeeded > 0 ? roundMetric(Number(summary.minLatency || avgLatency)) : 0,
    max_latency_ms: succeeded > 0 ? roundMetric(Number(summary.maxLatency || avgLatency)) : 0
  }
  result.quality = classifyProbeSummary(result)
  return result
}

function classifyProbeSummary(summary) {
  if (Number(summary.succeeded || 0) <= 0) return '不可用'
  const lossRate = Number(summary.loss_rate || 0)
  const latency = Number(summary.avg_latency_ms || 0)
  if (isHTTP.value) {
    if (lossRate <= 0.05 && latency <= 150) return '极佳'
    if (lossRate <= 0.10 && latency <= 400) return '良好'
    if (lossRate <= 0.20 && latency <= 800) return '一般'
    return '较差'
  }
  if (lossRate <= 0.05 && latency <= 50) return '极佳'
  if (lossRate <= 0.10 && latency <= 120) return '良好'
  if (lossRate <= 0.20 && latency <= 250) return '一般'
  return '较差'
}

function roundMetric(value) {
  return Math.round(Number(value || 0) * 10) / 10
}

function displayAdaptive(backend) {
  const parentAdaptive = backend?.adaptive || null
  const preferredChild = (backend?.children || []).find(child => child?.adaptive?.preferred && adaptiveHasRecentSamples(child.adaptive))
  if (!preferredChild || adaptiveHasRecentSamples(parentAdaptive)) return parentAdaptive
  return mergeAdaptiveForDisplay(parentAdaptive, preferredChild.adaptive)
}

function adaptiveHasRecentSamples(adaptive) {
  return Number(adaptive?.recent_succeeded || 0) > 0 || Number(adaptive?.recent_failed || 0) > 0
}

function mergeAdaptiveForDisplay(parentAdaptive, childAdaptive) {
  if (!parentAdaptive) return childAdaptive || null
  if (!childAdaptive) return parentAdaptive
  return {
    ...parentAdaptive,
    ...childAdaptive,
    preferred: parentAdaptive.preferred,
    reason: parentAdaptive.reason || childAdaptive.reason,
    sustained_throughput_bps: childAdaptive.sustained_throughput_bps || parentAdaptive.sustained_throughput_bps
  }
}

function splitBackendIdentity(value) {
  const explicitAddress = typeof value?.address === 'string' ? value.address.trim() : ''
  const raw = typeof value === 'string' ? value.trim() : typeof value?.backend === 'string' ? value.backend.trim() : ''
  if (explicitAddress) {
    const match = raw.match(/^(.*)\s\[(.+)\]$/)
    return {
      label: match ? match[1].trim() : raw,
      address: explicitAddress
    }
  }
  if (!raw) return { label: '', address: '' }
  const match = raw.match(/^(.*)\s\[(.+)\]$/)
  if (!match) return { label: raw, address: '' }
  return {
    label: match[1].trim(),
    address: match[2].trim()
  }
}

function backendDisplayLabel(value) {
  return splitBackendIdentity(value).label
}

function backendDisplayAddress(value) {
  return splitBackendIdentity(value).address
}

function formatPathRoute(pathReport) {
  if (!pathReport.hops || pathReport.hops.length === 0) {
    return pathReport.path.map(id => '中继器 #' + id).join(' → ')
  }
  const labels = []
  for (const hop of pathReport.hops) {
    if (hop.to_listener_name) {
      const agentLabel = hop.to_agent_name ? ` (${hop.to_agent_name})` : ''
      labels.push(`${hop.to_listener_name}${agentLabel}`)
    } else if (hop.to_listener_id) {
      labels.push(`中继器 #${hop.to_listener_id}`)
    } else if (hop.to) {
      labels.push(`后端(${hop.to})`)
    }
  }
  return labels.join(' → ')
}

function formatHopLabel(hop) {
  const en = locale.value === 'en-US'
  const entry = en ? 'Entry' : '入口'
  const relayPrefix = en ? 'Relay #' : '中继器 #'
  const backendFmt = (v) => en ? `Backend (${v || '-'})` : `后端(${v || '-'})`
  if (hop.from === 'client') {
    if (hop.to_listener_name) {
      const agentLabel = formatRelayAgentLabel(hop.to_agent_name)
      return `${entry} → ${hop.to_listener_name}${agentLabel}`
    }
    if (hop.to_listener_id) return `${entry} → ${relayPrefix}${hop.to_listener_id}`
    return `${entry} → ${backendFmt(hop.to)}`
  }
  const fromAgent = formatRelayAgentLabel(hop.from_agent_name)
  const from = hop.from_listener_name
    ? `${hop.from_listener_name}${fromAgent}`
    : (hop.from_listener_id ? `${relayPrefix}${hop.from_listener_id}` : (hop.from || '-'))
  if (hop.to_listener_name) {
    const toAgent = formatRelayAgentLabel(hop.to_agent_name)
    return `${from} → ${hop.to_listener_name}${toAgent}`
  }
  if (hop.to_listener_id) return `${from} → ${relayPrefix}${hop.to_listener_id}`
  return `${from} → ${backendFmt(hop.to)}`
}

function formatRelayAgentLabel(value) {
  const label = typeof value === 'string' ? value.trim() : ''
  if (!label || isOpaqueAgentIdentifier(label)) return ''
  return ` (${label})`
}

function isOpaqueAgentIdentifier(value) {
  return /^[a-f0-9]{24,}$/i.test(value) || /^[a-f0-9-]{32,}$/i.test(value)
}

const QUALITY_MAP = {
  '极佳': 'success',
  '良好': 'info',
  '一般': 'warning',
  '较差': 'danger',
  '已连通': 'success',
  '未检测': 'muted',
  '不可用': 'danger'
}

function formatPercent(value) {
  if (value == null) return '-'
  return `${Math.round(Number(value) * 100)}%`
}

function formatThroughput(value) {
  if (value == null) return '-'
  const num = Number(value)
  if (!Number.isFinite(num) || num <= 0) return '-'
  if (num >= 1024 * 1024) return `${(num / (1024 * 1024)).toFixed(1)} MB/s`
  if (num >= 1024) return `${(num / 1024).toFixed(1)} KB/s`
  return `${num.toFixed(0)} B/s`
}

function formatScore(value) {
  if (value == null) return '-'
  return Number(value).toFixed(2)
}

function reasonLabel(value) {
  const map = locale.value === 'en-US'
    ? { performance_higher: 'Higher overall performance', stability_higher: 'Higher 24h stability' }
    : { performance_higher: '综合性能更高', stability_higher: '近24h稳定性更高' }
  return map[value] || value || '-'
}

function trafficShareLabel(value) {
  const map = locale.value === 'en-US'
    ? { normal: 'Primary Traffic', cold: 'Cold-Start Probe', recovery: 'Recovery Probe' }
    : { normal: '主流量', cold: '冷启动探索', recovery: '恢复探索' }
  return map[value] || value || '-'
}

function outlierLabel(value) {
  if (value == null) return '-'
  if (locale.value === 'en-US') return value ? 'Demoted' : 'Normal'
  return value ? '已降权' : '正常'
}

function httpStatusTone(code) {
  if (!code) return 'muted'
  if (code >= 200 && code < 300) return 'success'
  if (code >= 300 && code < 400) return 'info'
  if (code >= 400 && code < 500) return 'warning'
  if (code >= 500) return 'danger'
  return 'muted'
}

function classifyHopQuality(latencyMs) {
  if (latencyMs == null) return '不可用'
  if (latencyMs <= 50) return '极佳'
  if (latencyMs <= 150) return '良好'
  if (latencyMs <= 300) return '一般'
  return '较差'
}

function hopHasLatency(hop) {
  return Number.isFinite(Number(hop?.latency_ms))
}

function hopState(hop) {
  if (hop?.state) return hop.state
  return hop?.success ? 'success' : 'failed'
}

function hopIsSuccess(hop) {
  return hopState(hop) === 'success'
}

function hopIsFailed(hop) {
  return hopState(hop) === 'failed'
}

function hopStatusLabel(hop) {
  const en = locale.value === 'en-US'
  const map = en
    ? { success: 'OK', failed: 'Failed', untested: 'Untested' }
    : { success: '成功', failed: '失败', untested: '未检测' }
  return map[hopState(hop)] || (en ? 'Unknown' : '未知')
}

function hopStatusTone(hop) {
  return {
    success: 'success',
    failed: 'danger',
    untested: 'muted'
  }[hopState(hop)] || 'muted'
}

function hopStatusIcon(hop) {
  return {
    success: '✓',
    failed: '✕',
    untested: '—'
  }[hopState(hop)] || '—'
}

function hopStatusIconClass(hop) {
  return `status-icon--${hopStatusTone(hop)}`
}

function hopLatencyClass(hop) {
  if (hopHasLatency(hop)) return 'value-primary'
  if (hopIsSuccess(hop)) return 'value-muted'
  if (hopIsFailed(hop)) return 'value-danger'
  return 'value-muted'
}

function hopQualityLabel(hop) {
  if (hopState(hop) === 'untested') return '未检测'
  if (!hopIsSuccess(hop)) return '不可用'
  if (!hopHasLatency(hop)) return '已连通'
  return classifyHopQuality(Number(hop.latency_ms))
}

function qualityLabelFor(value) {
  if (!value) return '-'
  return {
    excellent: '极佳',
    good: '良好',
    fair: '一般',
    poor: '较差',
    down: '不可用'
  }[value] || value
}

function qualityToneFor(value) {
  return QUALITY_MAP[qualityLabelFor(value)] || 'muted'
}
</script>

<style scoped>
.diagnostic-modal { display: flex; flex-direction: column; gap: 1rem; }

.diagnostic-modal__hero {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 1rem;
  padding: 1rem 1.1rem;
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
}
.diagnostic-modal__hero-text { flex: 1; min-width: 0; }
.diagnostic-modal__eyebrow { font-size: 0.7rem; letter-spacing: 0.08em; color: var(--color-text-tertiary); font-weight: 600; }
.diagnostic-modal__headline {
  margin: 0.2rem 0 0.25rem;
  font-size: 1rem;
  font-weight: 700;
  color: var(--color-text-primary);
  line-height: 1.35;
  overflow-wrap: anywhere;
  word-break: break-word;
}
.diagnostic-modal__subtitle { margin: 0; font-family: var(--font-mono); font-size: 0.78rem; color: var(--color-text-secondary); word-break: break-all; line-height: 1.4; }
.diagnostic-modal__meta { margin: 0.3rem 0 0; font-size: 0.72rem; color: var(--color-text-tertiary); overflow-wrap: anywhere; }
.diagnostic-modal__state {
  flex-shrink: 0;
  white-space: nowrap;
  align-self: flex-start;
  padding: 0.25rem 0.65rem;
  border-radius: var(--radius-full);
  font-size: 0.75rem;
  font-weight: 700;
  border: 1px solid transparent;
}
.diagnostic-modal__state--success { background: var(--color-success-subtle); color: var(--color-success); border-color: var(--color-success-glow); box-shadow: 0 0 10px var(--color-success-glow); }
.diagnostic-modal__state--danger { background: var(--color-danger-subtle); color: var(--color-danger); border-color: var(--color-danger-glow); box-shadow: 0 0 10px var(--color-danger-glow); }
.diagnostic-modal__state--info { background: var(--color-primary-subtle); color: var(--color-primary); border-color: var(--color-primary-300); box-shadow: 0 0 10px var(--color-primary-200); }
.diagnostic-modal__state--muted { background: var(--color-bg-hover); color: var(--color-text-muted); border-color: var(--color-border-subtle); }

.diagnostic-modal__loading, .diagnostic-modal__error {
  display: flex;
  align-items: center;
  gap: 0.875rem;
  padding: 0.875rem 1rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-hover);
  border: 1px solid var(--color-border-subtle);
}
.diagnostic-modal__error { color: var(--color-danger); border-color: var(--color-danger-glow); }
.diagnostic-modal__pulse {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--color-primary);
  box-shadow: 0 0 12px color-mix(in srgb, var(--color-primary) 40%, transparent);
  animation: diag-pulse 1.5s infinite;
}
.diagnostic-modal__loading-title { font-weight: 700; color: var(--color-text-primary); }
.diagnostic-modal__loading-text { font-size: 0.82rem; color: var(--color-text-secondary); }

.diagnostic-conclusion {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
  padding: 0.9rem 1rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
}
.diagnostic-conclusion__headline {
  font-size: 0.9rem;
  font-weight: 700;
  color: var(--color-text-primary);
  line-height: 1.4;
}
.diagnostic-conclusion__detail {
  margin: 0;
  font-size: 0.8rem;
  color: var(--color-text-secondary);
  line-height: 1.5;
  word-break: break-word;
}
.diagnostic-conclusion__suggestions {
  margin: 0;
  padding-left: 1.1rem;
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  font-size: 0.78rem;
  color: var(--color-text-secondary);
  line-height: 1.5;
}
.diagnostic-conclusion__suggestions li::marker { color: var(--color-primary); }
.diagnostic-conclusion--success { background: var(--color-success-50); border-color: var(--color-success); }
.diagnostic-conclusion--success .diagnostic-conclusion__headline { color: var(--color-success); }
.diagnostic-conclusion--danger { background: var(--color-danger-50); border-color: var(--color-danger); }
.diagnostic-conclusion--danger .diagnostic-conclusion__headline { color: var(--color-danger); }
.diagnostic-conclusion--warning { background: var(--color-warning-50); border-color: var(--color-warning); }
.diagnostic-conclusion--warning .diagnostic-conclusion__headline { color: var(--color-warning); }

.diagnostic-modal__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.75rem;
}
.diagnostic-stat {
  padding: 0.875rem 1rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  text-align: center;
}
.diagnostic-stat--success { background: var(--color-success-50); border-color: var(--color-success); }
.diagnostic-stat--success .diagnostic-stat__value { color: var(--color-success); }
.diagnostic-stat--danger { background: var(--color-danger-50); border-color: var(--color-danger); }
.diagnostic-stat--danger .diagnostic-stat__value { color: var(--color-danger); }
.diagnostic-stat__label { font-size: 0.68rem; color: var(--color-primary); font-weight: 500; }
.diagnostic-stat__value { font-size: 0.95rem; color: var(--color-text-primary); font-weight: 700; }

.diagnostic-section { display: flex; flex-direction: column; gap: 0.75rem; }
.diagnostic-section__title {
  font-size: 0.85rem;
  font-weight: 700;
  color: var(--color-text-primary);
  padding-left: 0.25rem;
}

.relay-path-card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}
.relay-path-card__header {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.5rem;
  padding: 0.6rem 0.75rem;
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: 0.82rem;
}
.relay-path-card__name { font-weight: 700; color: var(--color-text-primary); }
.relay-path-card__route { color: var(--color-text-secondary); font-family: var(--font-mono); }
.relay-path-card__latency { margin-left: auto; font-size: 0.75rem; color: var(--color-primary); font-weight: 600; white-space: nowrap; }
.relay-path-card__error {
  padding: 0.5rem 0.75rem;
  font-size: 0.78rem;
  color: var(--color-danger);
  overflow-wrap: anywhere;
  word-break: break-word;
}

.diagnostic-table {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}
.diagnostic-table__header {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px 84px 72px;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  font-size: 0.7rem;
  color: var(--color-text-tertiary);
  font-weight: 600;
  border-bottom: 1px solid var(--color-border-default);
}
.diagnostic-table__header-center {
  text-align: center;
}
.diagnostic-table__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px 84px 72px;
  gap: 0.5rem;
  padding: 0.55rem 0.75rem;
  align-items: center;
  border-bottom: 1px solid var(--color-border-subtle);
}
.diagnostic-table__row:last-child { border-bottom: none; }
.diagnostic-table__row--failed { background: var(--color-danger-50); }
.diagnostic-table__cell {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.82rem;
  min-width: 0;
}
.diagnostic-table__cell--hop {
  align-items: flex-start;
}
.diagnostic-table__status-icon {
  flex-shrink: 0;
  line-height: 1.4;
}
.diagnostic-table__hop-label {
  min-width: 0;
  overflow-wrap: anywhere;
  word-break: break-word;
  line-height: 1.4;
}
.diagnostic-table__cell--status,
.diagnostic-table__cell--latency,
.diagnostic-table__cell--quality {
  justify-content: center;
  text-align: center;
  white-space: nowrap;
}
.diagnostic-table__mobile-label {
  display: none;
}
.status-icon--success { color: var(--color-success); }
.status-icon--danger { color: var(--color-danger); }
.status-icon--muted { color: var(--color-text-muted); }
.value-primary { color: var(--color-primary); font-weight: 600; }
.value-danger { color: var(--color-danger); font-weight: 600; }
.value-muted { color: var(--color-text-muted); }

.pill {
  display: inline-flex;
  align-items: center;
  padding: var(--space-0-5) var(--space-2-5);
  border-radius: var(--radius-full);
  font-size: 0.65rem;
  font-weight: 700;
}
.pill--success { background: var(--color-success-50); color: var(--color-success); border: 1px solid var(--color-success); }
.pill--danger { background: var(--color-danger-50); color: var(--color-danger); border: 1px solid var(--color-danger); }
.pill--warning { background: var(--color-warning-50); color: var(--color-warning); border: 1px solid var(--color-warning); }
.pill--info { background: var(--color-primary-subtle); color: var(--color-primary); border: 1px solid var(--color-primary); }
.pill--preferred { background: var(--color-warning-subtle); color: var(--color-warning); border: 1px solid var(--color-warning-glow); font-size: 0.6rem; padding: var(--space-0-5) var(--space-1-5); }
.pill--muted { background: var(--color-bg-hover); color: var(--color-text-muted); border: 1px solid var(--color-border-subtle); }

.slide-expand-enter-active,
.slide-expand-leave-active {
  transition: opacity var(--duration-normal, 200ms) var(--ease-default, ease),
              transform var(--duration-normal, 200ms) var(--ease-default, ease);
}
.slide-expand-enter-from,
.slide-expand-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
.slide-expand-enter-to,
.slide-expand-leave-from {
  opacity: 1;
  transform: translateY(0);
}

.diagnostic-modal__backends {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}
.diagnostic-backend-list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.diagnostic-backend-item {
  padding: 0.85rem 1rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.diagnostic-backend-item__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}
.diagnostic-backend-item__name {
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--color-text-primary);
  word-break: break-all;
}
.diagnostic-backend-item__badges {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.3rem;
}
.diagnostic-backend-item__preferred {
  display: inline-flex;
  align-items: center;
  padding: var(--space-0-5) var(--space-2-5);
  border-radius: var(--radius-full);
  font-size: 0.62rem;
  font-weight: 700;
  background: var(--color-success-subtle);
  color: var(--color-success);
  border: 1px solid var(--color-success-glow);
}
.diagnostic-backend-item__quality {
  flex-shrink: 0;
  font-size: 0.62rem;
  font-weight: 700;
  padding: var(--space-0-5) var(--space-2-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-hover);
  color: var(--color-text-muted);
}
.diagnostic-backend-item__quality--success { background: var(--color-success-50); color: var(--color-success); }
.diagnostic-backend-item__quality--info { background: var(--color-primary-subtle); color: var(--color-primary); }
.diagnostic-backend-item__quality--warning { background: var(--color-warning-50); color: var(--color-warning); }
.diagnostic-backend-item__quality--danger { background: var(--color-danger-50); color: var(--color-danger); }

.diagnostic-backend-item__metrics {
  display: flex;
  gap: 0.4rem;
}
.diagnostic-metric {
  flex: 1 1 0;
  min-width: 0;
  padding: 0.4rem 0.5rem;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 0.05rem;
}
.diagnostic-metric__label {
  font-size: 0.6rem;
  color: var(--color-primary);
  font-weight: 500;
}
.diagnostic-metric__value {
  font-size: 0.84rem;
  color: var(--color-text-primary);
  font-weight: 700;
}
.diagnostic-backend-item__toggle {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.22rem 0.6rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 0.72rem;
  cursor: pointer;
}
.diagnostic-backend-item__toggle:hover {
  background: var(--color-bg-hover);
}
.diagnostic-backend-item__toggle-icon {
  font-size: 0.7rem;
  color: var(--color-primary);
  transition: transform 0.25s ease;
}
.diagnostic-backend-item__toggle-icon--open {
  transform: rotate(90deg);
}
.diagnostic-backend-item__details {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}
.diagnostic-backend-item__details-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.4rem;
}
@media (max-width: 520px) {
  .diagnostic-backend-item__details-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
.diagnostic-backend-item__reason {
  font-size: 0.72rem;
  color: var(--color-text-secondary);
}
.diagnostic-backend-item__children {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  padding-top: 0.4rem;
  border-top: 1px solid var(--color-border-subtle);
}
.diagnostic-backend-item__child-title {
  font-size: 0.68rem;
  font-weight: 600;
  color: var(--color-text-tertiary);
  margin-bottom: 0.15rem;
}
.diagnostic-child-list {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}
.diagnostic-child-item {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.4rem;
  padding: 0.25rem 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.diagnostic-child-item:last-child {
  border-bottom: none;
}
.diagnostic-child-item__name,
.diagnostic-child-item__address {
  font-family: var(--font-mono);
  word-break: break-all;
}
.diagnostic-child-item__name {
  font-size: 0.72rem;
  color: var(--color-text-primary);
}
.diagnostic-child-item__address {
  font-size: 0.7rem;
  color: var(--color-text-tertiary);
}
.diagnostic-child-item__metric {
  font-size: 0.68rem;
  color: var(--color-text-secondary);
  white-space: nowrap;
}
.diagnostic-factor {
  padding: 0.4rem 0.5rem;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}
.diagnostic-factor__label {
  font-size: 0.6rem;
  color: var(--color-primary);
  font-weight: 500;
}
.diagnostic-factor__value {
  font-size: 0.82rem;
  color: var(--color-text-primary);
}
.diagnostic-modal__section-title {
  font-weight: 700;
  color: var(--color-text-primary);
  margin-bottom: 0.35rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.85rem;
}
.diagnostic-modal__section-title--toggle {
  width: 100%;
  background: transparent;
  border: none;
  padding: 0.3rem 0;
  cursor: pointer;
  font: inherit;
  text-align: left;
  border-radius: var(--radius-sm);
}
.diagnostic-modal__section-title--toggle:hover {
  background: var(--color-bg-hover);
}
.diagnostic-modal__toggle {
  font-size: 0.85rem;
  color: var(--color-text-tertiary);
  transition: transform 0.2s ease;
  margin-left: auto;
}
.diagnostic-modal__toggle--open {
  transform: rotate(90deg);
}
.diagnostic-modal__sample-count {
  font-size: 0.68rem;
  font-weight: 600;
  color: var(--color-text-tertiary);
  background: var(--color-bg-hover);
  padding: var(--space-0-5) var(--space-2);
  border-radius: var(--radius-full);
}
.diagnostic-modal__samples {
  display: flex;
  flex-direction: column;
}
.diagnostic-sample-list {
  max-height: 220px;
  overflow-y: auto;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  padding: 0.3rem 0.4rem;
  background: var(--color-bg-surface);
}
.diagnostic-sample {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.4rem 0.5rem;
  border-bottom: 1px solid var(--color-border-subtle);
}
.diagnostic-sample:last-child {
  border-bottom: none;
}
.diagnostic-sample--failed {
  color: var(--color-danger);
  background: var(--color-danger-50);
}
.diagnostic-sample__left {
  display: flex;
  gap: 0.55rem;
  min-width: 0;
  align-items: flex-start;
}
.diagnostic-sample__attempt {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  min-width: 2.2ch;
  text-align: right;
}
.diagnostic-sample__status {
  font-size: 0.65rem;
  font-weight: 700;
  padding: var(--space-0-5) var(--space-1);
  border-radius: var(--radius-sm);
  font-family: var(--font-mono);
}
.diagnostic-sample__status--success { background: var(--color-success-50); color: var(--color-success); }
.diagnostic-sample__status--info { background: var(--color-primary-subtle); color: var(--color-primary); }
.diagnostic-sample__status--warning { background: var(--color-warning-50); color: var(--color-warning); }
.diagnostic-sample__status--danger { background: var(--color-danger-50); color: var(--color-danger); }
.diagnostic-sample__status--muted { background: var(--color-bg-hover); color: var(--color-text-muted); }
.diagnostic-sample__backend-wrap {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}
.diagnostic-sample__backend,
.diagnostic-sample__backend-address {
  font-family: var(--font-mono);
  word-break: break-all;
}
.diagnostic-sample__backend {
  font-size: 0.78rem;
  color: var(--color-text-secondary);
}
.diagnostic-sample__backend-address {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
}
.diagnostic-sample__right {
  font-size: 0.78rem;
  color: var(--color-text-secondary);
  white-space: nowrap;
  font-family: var(--font-mono);
  flex-shrink: 0;
}
.diagnostic-sample--failed .diagnostic-sample__right {
  font-weight: 500;
  white-space: normal;
  overflow-wrap: anywhere;
  word-break: break-word;
  text-align: right;
  max-width: 55%;
}

.diagnostic-modal__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 0.5rem;
  padding-top: 0.75rem;
  border-top: 1px solid var(--color-border-subtle);
}

.truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 640px) {
  .diagnostic-modal__hero {
    gap: 0.65rem;
    padding: 0.85rem 0.9rem;
  }

  .diagnostic-modal__stats {
    gap: 0.5rem;
  }

  .diagnostic-stat {
    padding: 0.65rem 0.5rem;
  }

  .diagnostic-table__header {
    display: none;
  }

  .diagnostic-table__row {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.45rem 0.5rem;
    padding: 0.65rem 0.75rem;
    align-items: start;
  }

  .diagnostic-table__cell--hop {
    grid-column: 1 / -1;
  }

  .diagnostic-table__cell--status,
  .diagnostic-table__cell--latency,
  .diagnostic-table__cell--quality {
    flex-direction: column;
    align-items: flex-start;
    justify-content: flex-start;
    gap: 0.2rem;
    text-align: left;
    white-space: normal;
    padding-top: 0.35rem;
    border-top: 1px dashed var(--color-border-subtle);
  }

  .diagnostic-table__mobile-label {
    display: block;
    font-size: 0.65rem;
    font-weight: 600;
    color: var(--color-text-tertiary);
    line-height: 1.2;
  }

  .diagnostic-modal__actions {
    justify-content: stretch;
  }

  .diagnostic-modal__actions :deep(.btn) {
    flex: 1 1 auto;
    justify-content: center;
  }
}

@media (max-width: 520px) {
  .diagnostic-backend-item__header {
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .diagnostic-backend-item__metrics {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.4rem;
  }

  .diagnostic-sample {
    flex-direction: column;
    gap: 0.35rem;
  }

  .diagnostic-sample__right,
  .diagnostic-sample--failed .diagnostic-sample__right {
    white-space: normal;
    overflow-wrap: anywhere;
    word-break: break-word;
    text-align: left;
    max-width: none;
    padding-left: calc(2.2ch + 0.55rem);
  }
}

@keyframes diag-pulse {
  0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--color-primary) 40%, transparent); }
  70% { box-shadow: 0 0 14px 8px color-mix(in srgb, var(--color-primary) 0%, transparent); }
  100% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--color-primary) 0%, transparent); }
}

@media (prefers-reduced-motion: reduce) {
  .slide-expand-enter-active,
  .slide-expand-leave-active,
  .diagnostic-modal__toggle,
  .diagnostic-backend-item__toggle-icon {
    transition: none;
  }

  .diagnostic-modal__pulse {
    animation: none;
  }
}
</style>

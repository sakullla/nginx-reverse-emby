<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    data-testid="log-detail-drawer"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template v-if="entry">
      <div class="log-detail">
        <!-- Status / Headline Strip -->
        <div class="log-detail__summary-bar">
          <div class="log-detail__badges">
            <template v-if="kind === 'access'">
              <BaseBadge tone="neutral" size="md" mono>
                {{ (entry.protocol || 'http').toUpperCase() }}
              </BaseBadge>
              <span v-if="entry.method" class="log-detail__method" :class="methodClass(entry.method, 'log-detail__method')">
                {{ entry.method }}
              </span>
              <BaseBadge :tone="accessStatusTone(entry)" size="md" mono>
                {{ entry.status ? String(entry.status) : (entry.outcome || 'ok') }}
              </BaseBadge>
            </template>

            <template v-else-if="kind === 'runtime'">
              <BaseBadge :tone="runtimeLevelTone(entry.level)" size="md" mono>
                {{ (entry.level || 'info').toUpperCase() }}
              </BaseBadge>
              <BaseBadge v-if="entry.source" tone="neutral" size="md" mono>
                {{ entry.source }}
              </BaseBadge>
            </template>

            <template v-else>
              <BaseBadge :tone="auditResultTone(entry.result)" size="md">
                {{ formatAuditResultLabel(entry.result, t) }}
              </BaseBadge>
              <BaseBadge v-if="entry.action" tone="primary" size="md" mono>
                {{ entry.action }}
              </BaseBadge>
            </template>
          </div>
          <span
            v-if="kind === 'access' && entry.duration_ms != null"
            class="log-detail__latency"
            :class="latencyClass(entry.duration_ms, 'log-detail__latency')"
          >
            {{ entry.duration_ms }} ms
          </span>
        </div>

        <!-- Full Error Diagnostic Block -->
        <section v-if="errorText" class="log-detail__section log-detail__section--error" data-testid="log-detail-error">
          <h4 class="log-detail__section-title log-detail__section-title--error">
            {{ t('logs.detailError') }}
          </h4>
          <pre class="log-detail__pre log-detail__pre--error">{{ errorText }}</pre>
        </section>

        <!-- Full Runtime Message Block -->
        <section v-if="kind === 'runtime' && entry.message" class="log-detail__section" data-testid="log-detail-message">
          <h4 class="log-detail__section-title">{{ t('logs.detailMessageTitle') }}</h4>
          <pre
            class="log-detail__pre log-detail__pre--message"
            :class="{ 'log-detail__pre--error': String(entry.level || '').toLowerCase() === 'error' }"
          >{{ entry.message }}</pre>
        </section>

        <!-- Structured Fields Grid -->
        <section class="log-detail__section" data-testid="log-detail-fields">
          <h4 class="log-detail__section-title">{{ t('logs.detailFieldsTitle') }}</h4>
          <dl class="log-detail__grid">
            <div
              v-for="field in structuredFields"
              :key="field.key"
              class="log-detail__field"
              :class="{ 'log-detail__field--wide': field.wide }"
            >
              <dt class="log-detail__label">{{ field.label }}</dt>
              <dd class="log-detail__value" :class="{ 'log-detail__value--mono': field.mono }">
                <a
                  v-if="field.serviceId"
                  class="log-detail__service-link"
                  :href="resolveServiceHref(router, field.serviceId)"
                  :title="t('logs.openServiceHint')"
                  data-testid="log-detail-service-link"
                  @click="handleServiceLinkClick($event, field.serviceId)"
                >
                  <span>{{ field.value }}</span>
                  <span v-if="field.legacyTag" class="log-detail__legacy-tag">{{ field.legacyTag }}</span>
                </a>
                <template v-else>{{ field.value }}</template>
              </dd>
            </div>
          </dl>
        </section>

        <!-- Access Request Headers (if present) -->
        <section v-if="kind === 'access' && prettyHeaders" class="log-detail__section" data-testid="log-detail-headers">
          <h4 class="log-detail__section-title">{{ t('logs.detailHeadersTitle') }}</h4>
          <pre class="log-detail__pre log-detail__pre--json">{{ prettyHeaders }}</pre>
        </section>

        <!-- Audit Full Pretty-Printed Metadata (Untruncated) -->
        <section v-if="kind === 'audit'" class="log-detail__section" data-testid="log-detail-metadata">
          <h4 class="log-detail__section-title">{{ t('logs.detailMetadata') }}</h4>
          <pre v-if="prettyMetadata" class="log-detail__pre log-detail__pre--json">{{ prettyMetadata }}</pre>
          <p v-else class="log-detail__empty-meta">{{ t('logs.detailEmptyMeta') }}</p>
        </section>

        <!-- Raw JSON Record -->
        <details class="log-detail__section log-detail__raw" data-testid="log-detail-raw-json">
          <summary class="log-detail__section-title log-detail__raw-summary">
            <span>{{ t('logs.detailRawJson') }}</span>
            <span class="log-detail__raw-chevron i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <pre class="log-detail__pre log-detail__pre--json">{{ prettyRawJson }}</pre>
        </details>
      </div>
    </template>

    <template #footer>
      <div class="log-detail__footer">
        <div class="log-detail__copy-actions">
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="!entry"
            data-testid="log-detail-copy-summary"
            @click="handleCopySummary"
          >
            {{ copiedKind === 'summary' ? t('logs.copiedSummary') : t('logs.copySummary') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="!entry"
            data-testid="log-detail-copy-json"
            @click="handleCopyJson"
          >
            {{ copiedKind === 'json' ? t('logs.copiedJson') : t('logs.copyJson') }}
          </BaseButton>
        </div>
        <BaseButton
          variant="primary"
          size="sm"
          data-testid="log-detail-close"
          @click="emit('update:modelValue', false)"
        >
          {{ t('common.close') }}
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BaseDrawer from '../base/BaseDrawer.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import { useI18n } from '../../i18n'
import {
  accessStatusTone,
  auditResultTone,
  formatAuditResultLabel,
  formatBytes,
  formatLogTime,
  getEntryServiceId,
  isLegacyRuleAuditTarget,
  latencyClass,
  methodClass,
  navigateToService,
  resolveAuditServiceId,
  resolveServiceHref,
  runtimeLevelTone
} from './logHelpers.js'

const { locale, t } = useI18n()
const router = useRouter()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  kind: {
    type: String,
    default: 'access',
    validator: (v) => ['access', 'runtime', 'audit'].includes(v)
  },
  entry: { type: Object, default: null },
  serviceLabel: { type: String, default: '' },
  /** @deprecated alias for serviceLabel */
  ruleLabel: { type: String, default: '' },
  agentName: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue'])

const copiedKind = ref('')
let copyResetTimer = null

function clearCopyTimer() {
  if (copyResetTimer !== null) {
    clearTimeout(copyResetTimer)
    copyResetTimer = null
  }
}

watch(
  () => [props.modelValue, props.entry],
  () => {
    clearCopyTimer()
    copiedKind.value = ''
  }
)

onUnmounted(() => {
  clearCopyTimer()
})

const resolvedServiceLabel = computed(() => props.serviceLabel || props.ruleLabel || '')

const drawerTitle = computed(() => {
  if (props.kind === 'runtime') return t('logs.detailRuntimeTitle')
  if (props.kind === 'audit') return t('logs.detailAuditTitle')
  return t('logs.detailAccessTitle')
})

const drawerSubtitle = computed(() => {
  if (!props.entry) return ''
  const parts = []
  const ts = props.kind === 'audit' ? props.entry.created_at : props.entry.timestamp
  if (ts) parts.push(formatLogTime(ts, locale.value))
  if (props.kind !== 'audit' && props.agentName) {
    parts.push(props.agentName)
  } else if (props.kind === 'audit' && props.entry.id) {
    parts.push(String(props.entry.id))
  }
  return parts.join(' · ')
})

const errorText = computed(() => {
  const item = props.entry
  if (!item) return ''
  if (typeof item.error === 'string' && item.error.trim()) {
    return item.error.trim()
  }
  if (props.kind === 'audit' && item.metadata && typeof item.metadata === 'object') {
    const candidate = item.metadata.error || item.metadata.reason || item.metadata.error_message
    if (typeof candidate === 'string' && candidate.trim()) {
      return candidate.trim()
    }
  }
  return ''
})

const prettyHeaders = computed(() => {
  const headers = props.entry?.headers
  if (!headers || typeof headers !== 'object' || Object.keys(headers).length === 0) return ''
  return safePrettyJson(headers)
})

const prettyMetadata = computed(() => {
  const meta = props.entry?.metadata
  if (!meta || typeof meta !== 'object' || Object.keys(meta).length === 0) return ''
  return safePrettyJson(meta)
})

const prettyRawJson = computed(() => {
  if (!props.entry) return ''
  return safePrettyJson(props.entry)
})

const structuredFields = computed(() => {
  const item = props.entry
  if (!item) return []

  if (props.kind === 'access') {
    const serviceId = getEntryServiceId(item)
    const serviceText = serviceId
      ? (resolvedServiceLabel.value ? `${resolvedServiceLabel.value} (#${serviceId})` : `#${serviceId}`)
      : '—'
    const fields = [
      { key: 'node', label: t('logs.detailFieldNode'), value: props.agentName || item.agent_id || '—', mono: false },
      { key: 'time', label: t('logs.detailFieldTime'), value: formatLogTime(item.timestamp, locale.value), mono: true },
      { key: 'protocol', label: t('logs.detailFieldProtocol'), value: (item.protocol || 'http').toUpperCase(), mono: true },
      {
        key: 'service',
        label: t('logs.detailFieldService'),
        value: serviceText,
        serviceId,
        mono: !resolvedServiceLabel.value
      },
      { key: 'client_ip', label: t('logs.detailFieldClientIp'), value: item.client_ip || '—', mono: true },
      { key: 'method', label: t('logs.detailFieldMethod'), value: item.method || '—', mono: true },
      { key: 'status', label: t('logs.detailFieldStatus'), value: item.status ? String(item.status) : '—', mono: true },
      { key: 'outcome', label: t('logs.detailFieldOutcome'), value: item.outcome || '—', mono: true },
      { key: 'duration', label: t('logs.detailFieldDuration'), value: item.duration_ms != null ? `${item.duration_ms} ms` : '—', mono: true },
      { key: 'bytes_in', label: t('logs.detailFieldBytesIn'), value: formatBytes(item.bytes_in, { mbDecimals: 2 }), mono: true },
      { key: 'bytes_out', label: t('logs.detailFieldBytesOut'), value: formatBytes(item.bytes_out, { mbDecimals: 2 }), mono: true },
      { key: 'host', label: t('logs.detailFieldHost'), value: item.host || '—', mono: true, wide: true },
      { key: 'path', label: t('logs.detailFieldPath'), value: item.path || '—', mono: true, wide: true },
      { key: 'upstream', label: t('logs.detailFieldUpstream'), value: item.upstream || '—', mono: true, wide: true }
    ]
    if (item.user_agent) {
      fields.push({ key: 'user_agent', label: t('logs.detailFieldUserAgent'), value: item.user_agent, mono: true, wide: true })
    }
    return fields
  }

  if (props.kind === 'runtime') {
    return [
      { key: 'node', label: t('logs.detailFieldNode'), value: props.agentName || '—', mono: false },
      { key: 'time', label: t('logs.detailFieldTime'), value: formatLogTime(item.timestamp, locale.value), mono: true },
      { key: 'level', label: t('logs.detailFieldLevel'), value: (item.level || 'info').toUpperCase(), mono: true },
      { key: 'source', label: t('logs.detailFieldSource'), value: item.source || '—', mono: true }
    ]
  }

  const auditServiceId = resolveAuditServiceId(item)
  const fields = [
    { key: 'id', label: t('logs.detailFieldEventId'), value: item.id || '—', mono: true },
    { key: 'time', label: t('logs.detailFieldTime'), value: formatLogTime(item.created_at, locale.value), mono: true },
    { key: 'actor', label: t('logs.detailFieldActor'), value: item.actor_id || 'bootstrap', mono: true },
    { key: 'action', label: t('logs.detailFieldAction'), value: item.action || '—', mono: true },
    { key: 'target_kind', label: t('logs.detailFieldTargetKind'), value: item.target_kind || '—', mono: true },
    { key: 'target_id', label: t('logs.detailFieldTargetId'), value: item.target_id || '—', mono: true },
    { key: 'result', label: t('logs.detailFieldResult'), value: formatAuditResultLabel(item.result, t), mono: false }
  ]
  if (auditServiceId) {
    const label = resolvedServiceLabel.value
      ? `${resolvedServiceLabel.value} (#${auditServiceId})`
      : t('logs.serviceUnknown', { id: auditServiceId })
    fields.push({
      key: 'related_service',
      label: t('logs.detailFieldRelatedService'),
      value: label,
      serviceId: auditServiceId,
      legacyTag: isLegacyRuleAuditTarget(item) ? t('logs.legacyTargetBadge') : '',
      mono: false
    })
  }
  return fields
})

function handleServiceLinkClick(event, serviceId) {
  if (navigateToService(router, event, serviceId)) {
    emit('update:modelValue', false)
  }
}

function safePrettyJson(obj) {
  try {
    return JSON.stringify(obj, null, 2)
  } catch {
    return String(obj)
  }
}

function buildSummaryText() {
  const item = props.entry
  if (!item) return ''
  if (props.kind === 'access') {
    const target = item.host && item.path ? `${item.host}${item.path}` : (item.host || item.path || item.upstream || '-')
    const status = item.status ? String(item.status) : (item.outcome || 'ok')
    const serviceId = getEntryServiceId(item)
    const pieces = [
      `[${item.timestamp || '-'}]`,
      props.agentName || item.agent_id || '',
      (item.protocol || 'http').toUpperCase(),
      serviceId ? `service=#${serviceId}` : '',
      item.method || '',
      target,
      `-> ${status}`,
      item.duration_ms != null ? `(${item.duration_ms}ms)` : '',
      item.client_ip ? `client=${item.client_ip}` : '',
      item.upstream ? `upstream=${item.upstream}` : '',
      item.error ? `error=${item.error}` : ''
    ].filter(Boolean)
    return pieces.join(' ')
  }
  if (props.kind === 'runtime') {
    const pieces = [
      `[${item.timestamp || '-'}]`,
      `[${(item.level || 'info').toUpperCase()}]`,
      props.agentName ? `[${props.agentName}]` : '',
      item.source ? `[${item.source}]` : '',
      item.message || ''
    ].filter(Boolean)
    return pieces.join(' ')
  }
  const target = item.target_kind && item.target_id ? `${item.target_kind}:${item.target_id}` : (item.target_kind || item.target_id || '-')
  const pieces = [
    `[${item.created_at || '-'}]`,
    item.actor_id || 'bootstrap',
    item.action || '-',
    `target=${target}`,
    `result=${item.result || 'unknown'}`
  ].filter(Boolean)
  return pieces.join(' ')
}

async function copyText(text, kind) {
  if (!text) return
  let copied = false
  if (navigator?.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      copied = true
    } catch {
      copied = false
    }
  }
  if (!copied && typeof document !== 'undefined') {
    let textarea = null
    try {
      textarea = document.createElement('textarea')
      textarea.value = text
      textarea.setAttribute('readonly', '')
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      const result = document.execCommand?.('copy')
      copied = result !== false
    } catch {
      copied = false
    } finally {
      if (textarea && textarea.parentNode) {
        textarea.parentNode.removeChild(textarea)
      }
    }
  }
  if (copied) {
    copiedKind.value = kind
    clearCopyTimer()
    copyResetTimer = setTimeout(() => {
      copiedKind.value = ''
      copyResetTimer = null
    }, 2000)
  } else {
    copiedKind.value = ''
  }
}

function handleCopySummary() {
  copyText(buildSummaryText(), 'summary')
}

function handleCopyJson() {
  copyText(prettyRawJson.value, 'json')
}
</script>

<style scoped>
.log-detail {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.log-detail__summary-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.log-detail__badges {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-width: 0;
}

.log-detail__method {
  display: inline-flex;
  align-items: center;
  height: 1.5rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-xs);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
}

.log-detail__method--get {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.log-detail__method--post {
  background: var(--color-success-50);
  color: var(--color-success);
}

.log-detail__method--put {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.log-detail__method--delete {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.log-detail__method--other {
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
}

.log-detail__latency {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.log-detail__latency--warn {
  color: var(--color-warning);
}

.log-detail__latency--danger {
  color: var(--color-danger);
}

.log-detail__section {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}

.log-detail__section-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.log-detail__raw-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-1) 0;
  list-style: none;
  cursor: pointer;
}

.log-detail__raw-summary::-webkit-details-marker {
  display: none;
}

.log-detail__raw-summary:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.log-detail__raw-chevron {
  width: 1rem;
  height: 1rem;
  color: var(--color-text-tertiary);
  transition: transform var(--duration-fast) var(--ease-default);
}

.log-detail__raw[open] .log-detail__raw-chevron {
  transform: rotate(180deg);
}

.log-detail__section-title--error {
  color: var(--color-danger-text, var(--color-danger));
}

.log-detail__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: var(--space-4);
  margin: 0;
}

.log-detail__field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: var(--space-2) 0;
  border-bottom: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.log-detail__field--wide {
  grid-column: 1 / -1;
}

.log-detail__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.3;
}

.log-detail__value {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  word-break: break-word;
  overflow-wrap: anywhere;
  line-height: 1.45;
}

.log-detail__value--mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.log-detail__service-link {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
  border-radius: var(--radius-xs);
}

.log-detail__service-link:hover {
  text-decoration: underline;
}

.log-detail__service-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.log-detail__legacy-tag {
  display: inline-flex;
  align-items: center;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
}

.log-detail__pre {
  margin: 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.55;
  overflow-x: auto;
  max-width: 100%;
  box-sizing: border-box;
}

.log-detail__pre--message,
.log-detail__pre--error {
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
}

.log-detail__pre--error {
  background: var(--color-danger-50);
  color: var(--color-danger-text, var(--color-danger));
}

.log-detail__pre--json {
  white-space: pre;
  max-height: 24rem;
  overflow-y: auto;
}

.log-detail__empty-meta {
  margin: 0;
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.log-detail__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  flex-wrap: wrap;
}

.log-detail__copy-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

@media (max-width: 520px) {
  .log-detail__grid {
    grid-template-columns: 1fr;
  }

  .log-detail__footer {
    flex-direction: column;
    align-items: stretch;
  }

  .log-detail__copy-actions {
    width: 100%;
  }

  .log-detail__copy-actions > * {
    flex: 1 1 auto;
  }
}
</style>

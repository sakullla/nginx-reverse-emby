<template>
  <BaseDrawer
    ref="drawerRef"
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    data-testid="log-detail-drawer"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template v-if="hasNav" #header-extra>
      <div class="log-detail__nav" role="group" :aria-label="t('logs.detailNavAria')" data-testid="log-detail-nav">
        <button
          type="button"
          class="log-detail__nav-btn"
          :disabled="!canPrev"
          :aria-label="t('logs.detailPrev')"
          :title="t('logs.detailPrevShortcut')"
          data-testid="log-detail-prev"
          @click="emit('prev')"
        >
          <span class="i-ph-caret-up" aria-hidden="true" />
        </button>
        <span
          class="log-detail__nav-pos"
          aria-live="polite"
          :aria-label="t('logs.detailPosition', { current: index + 1, total })"
          data-testid="log-detail-position"
        >{{ index + 1 }} / {{ total }}</span>
        <button
          type="button"
          class="log-detail__nav-btn"
          :disabled="!canNext"
          :aria-label="t('logs.detailNext')"
          :title="t('logs.detailNextShortcut')"
          data-testid="log-detail-next"
          @click="emit('next')"
        >
          <span class="i-ph-caret-down" aria-hidden="true" />
        </button>
      </div>
    </template>

    <template v-if="entry">
      <div class="log-detail">
        <div class="log-detail__headline">
          <template v-if="kind === 'access'">
            <strong class="log-detail__pill" :data-tone="accessStatusTone(entry)">
              {{ entry.status || entry.outcome || (errorText ? t('common.failed') : '—') }}
            </strong>
            <span v-if="entry.method" class="log-detail__method" :class="methodClass(entry.method, 'log-detail__method')">{{ entry.method }}</span>
            <span v-if="entry.protocol" class="log-detail__proto">{{ entry.protocol.toUpperCase() }}</span>
            <span v-if="entry.duration_ms != null" class="log-detail__duration" :class="latencyClass(entry.duration_ms, 'log-detail__latency')">{{ entry.duration_ms }} ms</span>
          </template>
          <template v-else-if="kind === 'runtime'">
            <strong class="log-detail__pill" :data-tone="runtimeLevelTone(entry.level)">{{ (entry.level || 'info').toUpperCase() }}</strong>
            <span v-if="entry.source" class="log-detail__proto">{{ entry.source }}</span>
          </template>
          <template v-else>
            <strong class="log-detail__pill" :data-tone="auditResultTone(entry.result)">{{ formatAuditResultLabel(entry.result, t) }}</strong>
            <span v-if="entry.action">{{ entry.action }}</span>
          </template>
        </div>

        <pre
          v-if="errorText && (kind !== 'runtime' || errorText !== entry.message)"
          class="log-detail__message"
          data-tone="danger"
          data-testid="log-detail-error"
        >{{ errorText }}</pre>
        <pre
          v-if="kind === 'runtime' && entry.message"
          class="log-detail__message"
          data-testid="log-detail-message"
        >{{ entry.message }}</pre>

        <dl v-if="structuredFields.length" class="log-detail__fields" data-testid="log-detail-fields">
          <template v-for="field in structuredFields" :key="field.key">
            <dt>{{ field.label }}</dt>
            <dd :class="{ 'log-detail__mono': field.mono }">
              <a
                v-if="field.serviceId"
                :href="resolveServiceHref(router, field.serviceId)"
                :title="t('logs.openServiceHint')"
                data-testid="log-detail-service-link"
                @click="handleServiceLinkClick($event, field.serviceId)"
              >{{ field.value }}</a>
              <template v-else-if="field.breakable">
                <template v-for="(part, partIdx) in breakableUrl(field.value)" :key="partIdx"><wbr v-if="partIdx > 0" />{{ part }}</template>
              </template>
              <template v-else>{{ field.value }}</template>
              <span v-if="field.legacyTag" class="log-detail__legacy">{{ field.legacyTag }}</span>
            </dd>
          </template>
        </dl>

        <section v-if="kind === 'audit' && prettyMetadata" data-testid="log-detail-metadata">
          <h4>{{ t('logs.detailMetadata') }}</h4>
          <pre class="log-detail__json" tabindex="0">{{ prettyMetadata }}</pre>
        </section>
        <details v-if="kind === 'access' && prettyHeaders" data-testid="log-detail-headers">
          <summary>{{ t('logs.detailHeadersTitle') }}</summary>
          <pre class="log-detail__json" tabindex="0">{{ prettyHeaders }}</pre>
        </details>
        <details data-testid="log-detail-raw-json">
          <summary>{{ t('logs.detailRawJson') }}</summary>
          <pre class="log-detail__json" tabindex="0">{{ prettyRawJson }}</pre>
        </details>
      </div>
    </template>

    <template #footer>
      <div class="log-detail__footer">
        <ManualCopy v-if="failedText" :text="failedText" />
        <BaseButton
          variant="secondary"
          :disabled="!entry"
          data-testid="log-detail-copy-summary"
          @click="copySummary"
        >
          <span aria-live="polite">{{ summaryState === 'copied' ? t('logs.copiedSummary') : t('logs.copySummary') }}</span>
        </BaseButton>
        <BaseButton
          variant="ghost"
          :disabled="!entry"
          data-testid="log-detail-copy-json"
          @click="copyJson"
        >
          <span aria-live="polite">{{ jsonState === 'copied' ? t('logs.copiedJson') : t('logs.copyJson') }}</span>
        </BaseButton>
        <BaseButton variant="ghost" data-testid="log-detail-close" @click="emit('update:modelValue', false)">
          {{ t('common.close') }}
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import ManualCopy from '../common/ManualCopy.vue'
import BaseDrawer from '../base/BaseDrawer.vue'
import { useCopyFeedback } from '../../composables/useCopyFeedback.js'
import BaseButton from '../base/BaseButton.vue'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'
import { breakableUrl } from '../../utils/breakableUrl.js'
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
  index: { type: Number, default: -1 },
  total: { type: Number, default: 0 },
  serviceLabel: { type: String, default: '' },
  /** @deprecated alias for serviceLabel */
  ruleLabel: { type: String, default: '' },
  agentName: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'prev', 'next'])

const drawerRef = ref(null)
const hasNav = computed(() => props.total > 0 && props.index >= 0 && props.index < props.total)
const canPrev = computed(() => hasNav.value && props.index > 0)
const canNext = computed(() => hasNav.value && props.index < props.total - 1)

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
  const node = props.agentName || props.entry.agent_id
  if (props.kind !== 'audit' && node) parts.push(locale.value === 'en-US' ? translateZhText(node) : node)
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
    return [
      { key: 'service', label: t('logs.detailFieldService'), value: serviceText, serviceId, mono: !resolvedServiceLabel.value },
      { key: 'host', label: t('logs.detailFieldHost'), value: item.host, mono: true, breakable: true },
      { key: 'path', label: t('logs.detailFieldPath'), value: item.path, mono: true, breakable: true },
      { key: 'upstream', label: t('logs.detailFieldUpstream'), value: item.upstream, mono: true, breakable: true },
      { key: 'client_ip', label: t('logs.detailFieldClientIp'), value: item.client_ip, mono: true },
      { key: 'outcome', label: t('logs.detailFieldOutcome'), value: item.status ? item.outcome : '', mono: true },
      { key: 'bytes_in', label: t('logs.detailFieldBytesIn'), value: formatBytes(item.bytes_in, { mbDecimals: 2 }) },
      { key: 'bytes_out', label: t('logs.detailFieldBytesOut'), value: formatBytes(item.bytes_out, { mbDecimals: 2 }) },
      { key: 'user_agent', label: t('logs.detailFieldUserAgent'), value: item.user_agent, mono: true }
    ].filter(field => field.value && field.value !== '—')
  }

  if (props.kind === 'runtime') return []

  const auditServiceId = resolveAuditServiceId(item)
  const fields = [
    { key: 'id', label: t('logs.detailFieldEventId'), value: item.id || '—', mono: true },
    { key: 'actor', label: t('logs.detailFieldActor'), value: item.actor_id || 'bootstrap', mono: true },
    { key: 'target_kind', label: t('logs.detailFieldTargetKind'), value: item.target_kind || '—', mono: true },
    { key: 'target_id', label: t('logs.detailFieldTargetId'), value: item.target_id || '—', mono: true }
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
    const status = item.status ? String(item.status) : (item.outcome || (item.error ? 'error' : '-'))
    const serviceId = getEntryServiceId(item)
    const pieces = [
      `[${item.timestamp || '-'}]`,
      props.agentName || item.agent_id || '',
      (item.protocol || '').toUpperCase(),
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

const summary = computed(() => props.modelValue ? buildSummaryText() : '')
const json = computed(() => props.modelValue ? prettyRawJson.value : '')
const { copy: copySummaryText, state: summaryState, reset: resetSummary } = useCopyFeedback(summary)
const { copy: copyJsonText, state: jsonState, reset: resetJson } = useCopyFeedback(json)
const failedText = computed(() => {
  if (summaryState.value === 'error') return summary.value
  if (jsonState.value === 'error') return json.value
  return ''
})

function copySummary() {
  resetJson()
  copySummaryText()
}

function copyJson() {
  resetSummary()
  copyJsonText()
}

watch(
  () => [props.entry, props.index],
  () => {
    resetSummary()
    resetJson()
    if (!props.modelValue) return
    drawerRef.value?.resetBodyScroll?.()
  },
  { flush: 'post' }
)

function isEditableTarget(el) {
  if (!el || typeof el !== 'object') return false
  if (el.isContentEditable) return true
  const tag = String(el.tagName || '').toUpperCase()
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT'
}

function handleNavKeydown(event) {
  if (!props.modelValue || !hasNav.value) return
  if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.isComposing) return
  if (isEditableTarget(event.target) || isEditableTarget(document.activeElement)) return
  const modals = document.querySelectorAll('[aria-modal="true"]')
  const topModal = modals[modals.length - 1]
  const ownModal = drawerRef.value?.drawerRef
  if (topModal && ownModal && topModal !== ownModal) return

  const key = event.key
  if (key === 'ArrowUp' || key === 'k' || key === 'K') {
    event.preventDefault()
    if (canPrev.value) emit('prev')
  } else if (key === 'ArrowDown' || key === 'j' || key === 'J') {
    event.preventDefault()
    if (canNext.value) emit('next')
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') window.addEventListener('keydown', handleNavKeydown)
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', handleNavKeydown)
})
</script>

<style scoped>
.log-detail__nav {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.log-detail__nav-pos {
  min-width: 2.5rem;
  text-align: center;
  color: var(--color-text-tertiary);
}

.log-detail__nav-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.log-detail__nav-btn:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.log-detail__nav-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.log-detail__nav-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.log-detail {
  display: grid;
  gap: var(--space-4);
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.log-detail__headline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  overflow-wrap: break-word;
}

.log-detail__pill,
.log-detail__method,
.log-detail__proto {
  display: inline-flex;
  align-items: center;
  height: 1.375rem;
  padding: 0 0.5rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.log-detail__method {
  border-radius: var(--radius-xs);
  color: var(--color-text-secondary);
}
.log-detail__method--get { border-color: var(--color-info-border); background: var(--color-info-50); color: var(--color-info-text); }
.log-detail__method--post { border-color: var(--color-success-border); background: var(--color-success-50); color: var(--color-success-text); }
.log-detail__method--put { border-color: var(--color-warning-border); background: var(--color-warning-50); color: var(--color-warning-text); }
.log-detail__method--delete { border-color: var(--color-danger-border); background: var(--color-danger-50); color: var(--color-danger-text); }

.log-detail__proto {
  border-radius: var(--radius-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.log-detail__pill[data-tone="success"] { border-color: var(--color-success-border); background: var(--color-success-soft); color: var(--color-success-text); }
.log-detail__pill[data-tone="info"],
.log-detail__pill[data-tone="primary"] { border-color: var(--color-info-border); background: var(--color-info-soft); color: var(--color-info-text); }
.log-detail__pill[data-tone="warning"] { border-color: var(--color-warning-border); background: var(--color-warning-soft); color: var(--color-warning-text); }
.log-detail__pill[data-tone="danger"] { border-color: var(--color-danger-border); background: var(--color-danger-soft); color: var(--color-danger-text); }

.log-detail__duration {
  margin-left: auto;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.log-detail__latency--warn { color: var(--color-warning-text); font-weight: var(--font-semibold); }
.log-detail__latency--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }

.log-detail__message,
.log-detail__json {
  margin: 0;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  line-height: 1.65;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.log-detail__json {
  margin-top: var(--space-2);
  padding: var(--space-3);
  max-height: min(50vh, 25rem);
  overflow: auto;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.log-detail__fields {
  display: grid;
  align-items: baseline;
  grid-template-columns: minmax(4rem, 26%) minmax(0, 1fr);
  gap: var(--space-3);
  margin: 0;
  line-height: 1.5;
  overflow-wrap: break-word;
}

.log-detail__fields dt,
.log-detail__legacy {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.log-detail__fields dd { margin: 0; }
.log-detail__mono { font-family: var(--font-mono); font-size: 0.8125rem; }
.log-detail__fields a { color: var(--color-primary); text-decoration: none; }
.log-detail__fields a:hover { text-decoration: underline; }
.log-detail__legacy { margin-left: var(--space-2); }
.log-detail [data-tone="danger"] { color: var(--color-danger); }
.log-detail [data-tone="warning"] { color: var(--color-warning); }

.log-detail h4,
.log-detail summary {
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  margin: 0;
}

.log-detail summary {
  cursor: pointer;
  padding-block: var(--space-2);
}

.log-detail details + details { margin-top: calc(-1 * var(--space-3)); }
.log-detail summary:focus-visible,
.log-detail a:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }

.log-detail__footer {
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.log-detail__footer > :last-child { margin-left: auto; }

@media (max-width: 480px) {
  .log-detail__footer { gap: var(--space-1); }
  .log-detail__footer .btn { padding-inline: var(--space-2); font-size: var(--text-sm); }
}

@media (max-width: 359px) {
  .log-detail__footer .btn:last-child { display: none; }
}
</style>

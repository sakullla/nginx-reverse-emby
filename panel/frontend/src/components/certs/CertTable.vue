<template>
  <div class="rule-table">
    <table class="rules-table" :class="{ 'rules-table--selectable': selectable }">
      <thead>
        <tr>
          <th v-if="selectable" class="rules-table__col-select">
            <input
              type="checkbox"
              class="rules-table__checkbox"
              :aria-label="t('infra.common.selectAllPage')"
              :checked="allSelected"
              :indeterminate.prop="indeterminate"
              :disabled="!certificates.length"
              data-testid="cert-table-select-all"
              @change="$emit('select-all')"
            />
          </th>
          <th class="rules-table__col-status">{{ t('infra.certs.colStatus') }}</th>
          <th>{{ t('infra.certs.colDomain') }}</th>
          <th>{{ t('infra.certs.colServices') }}</th>
          <th>{{ t('infra.certs.colUsage') }}</th>
          <th>{{ t('infra.certs.colType') }}</th>
          <th>{{ t('infra.certs.colIssuedAt') }}</th>
          <th>{{ t('infra.certs.colExpiresAt') }}</th>
          <th v-if="showAgentColumn">{{ t('infra.certs.colNode') }}</th>
          <th>{{ t('infra.certs.colTags') }}</th>
          <th class="rules-table__col-actions">{{ t('infra.certs.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="cert in certificates"
          :key="itemKey(cert)"
          class="rules-table__row"
          :class="{
            'rules-table__row--disabled': !cert.enabled,
            'rules-table__row--selected': selectable && isSelected(cert)
          }"
          @click="onRowClick(cert)"
        >
          <td v-if="selectable" class="rules-table__cell-select" @click.stop>
            <input
              type="checkbox"
              class="rules-table__checkbox"
              :aria-label="t('infra.certs.selectCertAria', { id: cert.id })"
              :checked="isSelected(cert)"
              @change="$emit('select', cert)"
            />
          </td>
          <td>
            <div class="rules-table__status-cell">
              <BaseBadge :tone="certStatusBadge(cert).tone" dot>
                {{ certStatusBadge(cert).label }}
              </BaseBadge>
              <div v-if="cert.last_error || nextRetryLabel(cert)" class="rules-table__status-detail">
                <span v-if="cert.last_error" class="rules-table__error">{{ cert.last_error }}</span>
                <span v-if="nextRetryLabel(cert)" class="rules-table__retry">{{ nextRetryLabel(cert) }}</span>
              </div>
            </div>
          </td>
          <td>
            <div class="rules-table__url-cell">
              <span class="rules-table__id">#{{ cert.id }}</span>
              <span class="rules-table__url" :title="cert.domain">{{ cert.domain }}</span>
            </div>
          </td>
          <td @click.stop>
            <ServiceRefLinks
              v-if="servicesFor(cert).length"
              :services="servicesFor(cert)"
              :max-visible="2"
              compact
            />
            <span v-else class="rules-table__empty-cell">—</span>
          </td>
          <td>
            <BaseBadge shape="square" mono tone="primary">{{ usageLabel(cert.usage) }}</BaseBadge>
          </td>
          <td>
            <BaseBadge shape="square" mono tone="neutral">{{ sourceLabel(cert.certificate_type) }}</BaseBadge>
          </td>
          <td class="rules-table__mono">{{ formatDate(cert.last_issue_at) }}</td>
          <td>
            <div v-if="expiryInfoFor(cert)" class="rules-table__expiry-cell">
              <span class="rules-table__mono">{{ expiryInfoFor(cert).dateLabel }}</span>
              <BaseBadge :tone="expiryInfoFor(cert).tone" size="sm">
                {{ expiryInfoFor(cert).remainingLabel }}
              </BaseBadge>
            </div>
            <span v-else class="rules-table__empty-cell">—</span>
          </td>
          <td v-if="showAgentColumn">
            <AgentBadge :item="cert" :agent="agent" />
          </td>
          <td>
            <div class="rules-table__tags">
              <span v-for="tag in visibleTags(cert)" :key="tag" class="tag">{{ tag }}</span>
              <span v-if="!visibleTags(cert).length" class="rules-table__empty-cell">—</span>
            </div>
          </td>
          <td @click.stop>
            <div class="rules-table__actions">
              <button type="button" class="btn-icon" :title="t('infra.common.edit')" :disabled="selectable" @click="$emit('edit', cert)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
                  <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
                </svg>
              </button>
              <button v-if="!isSystemRelayCA(cert)" type="button" class="btn-icon btn-icon--danger" :title="t('infra.common.delete')" :disabled="selectable" @click="$emit('delete', cert)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <polyline points="3 6 5 6 21 6"/>
                  <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
                </svg>
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!certificates.length" class="empty-state-row">
          <td :colspan="emptyColspan" class="empty-state">{{ t('infra.common.noData') }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { isSystemRelayCA } from '../../utils/certificateTemplates'
import { certExpiryInfo } from '../../utils/certExpiry.js'
import { useI18n } from '../../i18n'
import BaseBadge from '../base/BaseBadge.vue'
import AgentBadge from '../common/AgentBadge.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { resolveCertificateServiceLinks } from '../relay/serviceReferences.js'

const props = defineProps({
  certificates: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})
const emit = defineEmits(['edit', 'delete', 'select', 'select-all'])
const { locale, t } = useI18n()

const showAgentColumn = computed(() => !props.agent)
const emptyColspan = computed(() => (showAgentColumn.value ? 10 : 9) + (props.selectable ? 1 : 0))

function itemKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

function isSelected(cert) {
  const key = itemKey(cert)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

function onRowClick(cert) {
  if (props.selectable) {
    emit('select', cert)
  }
}

function certStatusBadge(cert) {
  if (!cert.enabled) return { label: t('infra.certs.statusDisabled'), tone: 'neutral' }
  const map = {
    active: { label: t('infra.certs.statusActive'), tone: 'success' },
    pending: { label: t('infra.certs.statusPending'), tone: 'warning' },
    issuing: { label: t('infra.certs.statusIssuing'), tone: 'primary' },
    error: { label: t('infra.certs.statusError'), tone: 'danger' },
  }
  return map[cert.status] || { label: t('infra.common.unknown'), tone: 'neutral' }
}

function usageLabel(usage) {
  if (usage === 'https') return t('infra.certs.usageHttps')
  if (usage === 'relay_tunnel') return t('infra.certs.usageRelay')
  if (usage === 'relay_ca') return t('infra.certs.usageRelayCa')
  if (usage === 'mixed') return t('infra.certs.usageMixed')
  return usage || '—'
}

function sourceLabel(type) {
  if (type === 'acme') return t('infra.certs.issuerAcme')
  if (type === 'uploaded') return t('infra.certs.issuerUpload')
  if (type === 'internal_ca') return t('infra.certs.issuerInternal')
  return type || '—'
}

function servicesFor(cert) {
  return resolveCertificateServiceLinks(cert)
}

function visibleTags(cert) {
  const tags = Array.isArray(cert?.tags) ? cert.tags : []
  return tags.filter((tag) => !String(tag || '').startsWith('system:'))
}

function formatDate(val) {
  if (!val) return '—'
  try { return new Date(val).toLocaleDateString(locale.value) } catch { return val }
}

function expiryInfoFor(cert) {
  return certExpiryInfo(cert?.not_after)
}

function nextRetryLabel(cert) {
  const ts = Number(cert?.next_retry_at_unix)
  if (!ts || ts <= 0) return ''
  let formatted
  try {
    formatted = new Date(ts * 1000).toLocaleString(locale.value, {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return ''
  }
  const retryCount = Number(cert?.retry_count) || 0
  return retryCount > 0
    ? t('infra.certs.nextRetryCount', { time: formatted, count: retryCount })
    : t('infra.certs.nextRetry', { time: formatted })
}
</script>

<style scoped>
.rule-table {
  overflow-x: auto;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-panel, var(--color-bg-surface));
  box-shadow: var(--shadow-xs);
}

.rules-table {
  width: 100%;
  border-collapse: collapse;
  min-width: 820px;
}

.rules-table th {
  text-align: left;
  padding: 0.7rem 1rem;
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.04em;
  color: var(--color-text-muted);
  border-bottom: 1px solid var(--color-border-subtle);
  white-space: nowrap;
}

.rules-table__col-select { width: 2.5rem; }
.rules-table__col-status { width: 7.5rem; }
.rules-table__col-actions { width: 5.25rem; }

.rules-table__checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.rules-table__row--selected {
  background: color-mix(in srgb, var(--color-primary) 7%, transparent);
}

.rules-table__row {
  border-bottom: 1px solid var(--color-border-subtle);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.rules-table__row:last-child {
  border-bottom: none;
}

.rules-table__row:hover {
  background: var(--color-bg-hover);
}

.rules-table__row--disabled {
  opacity: 0.62;
}

.rules-table td {
  padding: 0.75rem 1rem;
  vertical-align: middle;
}

.rules-table__url-cell {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
  max-width: 22rem;
}

.rules-table__id {
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: 650;
  line-height: 1.2;
}

.rules-table__url {
  display: block;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--color-text-primary);
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rules-table__mono {
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.rules-table__tags {
  display: flex;
  gap: 0.25rem;
  flex-wrap: wrap;
  max-width: 12rem;
}

.rules-table__empty-cell {
  color: var(--color-text-muted);
  font-size: 0.8125rem;
}

.rules-table__status-cell {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.rules-table__expiry-cell {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  white-space: nowrap;
}

.rules-table__status-detail {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  max-width: 220px;
}

.rules-table__error {
  font-size: 0.6875rem;
  color: var(--color-danger);
  line-height: 1.4;
  word-break: break-all;
}

.rules-table__retry {
  font-size: 0.6875rem;
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.rules-table__actions {
  display: flex;
  gap: 0.2rem;
}

.rules-table__actions .btn-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-sm);
  border: none;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
}

.rules-table__actions .btn-icon:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.rules-table__actions .btn-icon--danger:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.tag {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  font-size: var(--text-2xs);
  padding: 0 var(--space-1-5);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  border-radius: var(--radius-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  box-sizing: border-box;
}

tbody tr.empty-state-row:hover { background: transparent; }

.empty-state {
  text-align: center;
  padding: 2rem 1rem;
  color: var(--color-text-tertiary);
  font-size: 0.875rem;
}
</style>

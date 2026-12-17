<template>
  <div class="import-report" data-testid="import-report">
    <div class="result-summary">
      <div class="result-card">
        <span class="result-card__label">{{ t('settings.backup.report.imported') }}</span>
        <span class="result-card__value result-card__value--ok">{{ summaryTotal(importResult.summary?.imported) }}</span>
      </div>
      <div v-if="hasConversionSection" class="result-card" data-testid="report-converted-count">
        <span class="result-card__label">{{ t('settings.backup.report.converted') }}</span>
        <span class="result-card__value result-card__value--primary">{{ convertedCount }}</span>
      </div>
      <div v-if="hasConversionSection" class="result-card" data-testid="report-unconvertible-count">
        <span class="result-card__label">{{ t('settings.backup.report.unconvertible') }}</span>
        <span class="result-card__value" :class="{ 'result-card__value--warn': unconvertibleCount > 0 }">
          {{ unconvertibleCount }}
        </span>
      </div>
      <div class="result-card">
        <span class="result-card__label">{{ t('settings.backup.report.skippedConflict') }}</span>
        <span class="result-card__value">{{ summaryTotal(importResult.summary?.skipped_conflict) }}</span>
      </div>
      <div class="result-card">
        <span class="result-card__label">{{ t('settings.backup.report.skippedInvalid') }}</span>
        <span class="result-card__value">{{ summaryTotal(importResult.summary?.skipped_invalid) }}</span>
      </div>
      <div class="result-card">
        <span class="result-card__label">{{ t('settings.backup.report.skippedMissing') }}</span>
        <span class="result-card__value">{{ summaryTotal(importResult.summary?.skipped_missing_material) }}</span>
      </div>
    </div>

    <div class="report-meta">
      <div class="info-row">
        <span class="info-label">{{ t('settings.backup.meta.packageVersion') }}</span>
        <BaseBadge :tone="isV1 ? 'warning' : 'primary'" size="sm">{{ packageVersionLabel }}</BaseBadge>
      </div>
      <div class="info-row">
        <span class="info-label">{{ t('settings.backup.meta.sourceArch') }}</span>
        <span class="info-value info-value--mono">{{ importResult.manifest?.source_architecture || '—' }}</span>
      </div>
      <div class="info-row">
        <span class="info-label">{{ t('settings.backup.meta.exportedAt') }}</span>
        <span class="info-value">{{ formatTimestamp(importResult.manifest?.exported_at) }}</span>
      </div>
    </div>

    <div v-if="packageNotes.length" class="report-notes" data-testid="backup-report-notes">
      <BaseCallout
        v-for="(note, idx) in packageNotes"
        :key="note.code || idx"
        tone="info"
        compact
        :title="idx === 0 ? t('settings.backup.report.notesTitle') : ''"
      >
        {{ noteText(note) }}
      </BaseCallout>
    </div>

    <section
      v-if="hasConversionSection"
      class="conversion-card"
      data-testid="backup-conversion-report"
    >
      <header class="conversion-card__header">
        <h4 class="conversion-card__title">{{ t('settings.backup.report.conversionTitle') }}</h4>
        <div class="conversion-card__badges">
          <BaseBadge tone="primary" size="sm">{{ t('settings.backup.report.converted') }}: {{ convertedItems.length }}</BaseBadge>
          <BaseBadge v-if="mergedItems.length" tone="success" size="sm">{{ t('settings.backup.report.mergedSection') }}: {{ mergedItems.length }}</BaseBadge>
          <BaseBadge :tone="unconvertibleItems.length ? 'warning' : 'neutral'" size="sm">
            {{ t('settings.backup.report.unconvertible') }}: {{ unconvertibleItems.length }}
          </BaseBadge>
        </div>
      </header>

      <div class="report-block" data-testid="conversion-converted-section">
        <div class="report-block__header">
          <span>{{ t('settings.backup.report.convertedSection') }}</span>
          <span class="report-block__count">{{ convertedItems.length }}</span>
        </div>
        <ul v-if="convertedItems.length" class="conversion-list">
          <li
            v-for="(item, idx) in convertedItems"
            :key="`conv-${item.source_kind}-${item.source_id}-${idx}`"
            class="conversion-list__item"
          >
            <div class="conversion-list__top">
              <BaseBadge tone="neutral" size="sm">{{ kindLabel(item.source_kind) }}</BaseBadge>
              <span class="conversion-list__key">{{ item.source_key || `#${item.source_id}` }}</span>
              <span class="conversion-list__arrow" aria-hidden="true">→</span>
              <BaseBadge tone="primary" size="sm">{{ kindLabel(item.service_kind || 'service') }}</BaseBadge>
              <span class="conversion-list__target">{{ item.name || `#${item.service_id}` }}</span>
            </div>
            <div class="conversion-list__meta">
              <span>{{ t('settings.backup.report.sourceToService', { sourceKind: kindLabel(item.source_kind), sourceId: item.source_id ?? '—', serviceKind: kindLabel(item.service_kind || 'service'), serviceId: item.service_id ?? '—' }) }}</span>
              <span v-if="item.entry_agent_id || item.path_mode">
                {{ t('settings.backup.report.agentPath', { agent: item.entry_agent_id || '—', path: item.path_mode || '—' }) }}
              </span>
            </div>
          </li>
        </ul>
        <div v-else class="report-empty">{{ t('settings.backup.report.empty') }}</div>
      </div>

      <div v-if="mergedItems.length" class="report-block" data-testid="conversion-merged-section">
        <div class="report-block__header">
          <span>{{ t('settings.backup.report.mergedSection') }}</span>
          <span class="report-block__count">{{ mergedItems.length }}</span>
        </div>
        <ul class="conversion-list">
          <li
            v-for="(item, idx) in mergedItems"
            :key="`merged-${item.access_service_id || idx}`"
            class="conversion-list__item"
          >
            <div class="conversion-list__top">
              <BaseBadge tone="success" size="sm">{{ item.name || item.access_service_id }}</BaseBadge>
              <span class="conversion-list__target">{{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}</span>
            </div>
            <div v-if="item.rule_ids?.length" class="conversion-list__meta">
              <span>{{ t('settings.backup.migration.mergedRuleIds', { ids: item.rule_ids.join(', ') }) }}</span>
            </div>
          </li>
        </ul>
      </div>

      <div class="report-block" data-testid="conversion-unconvertible-section">
        <div class="report-block__header">
          <span>{{ t('settings.backup.report.unconvertibleSection') }}</span>
          <span class="report-block__count">{{ unconvertibleItems.length }}</span>
        </div>
        <ul v-if="unconvertibleItems.length" class="conversion-list">
          <li
            v-for="(item, idx) in unconvertibleItems"
            :key="`unconv-${item.source_kind}-${item.source_key}-${item.field}-${idx}`"
            class="conversion-list__item"
          >
            <div class="conversion-list__top">
              <BaseBadge tone="neutral" size="sm">{{ kindLabel(item.source_kind) }}</BaseBadge>
              <span class="conversion-list__key">{{ item.source_key || '—' }}</span>
              <BaseBadge :tone="item.preserved ? 'warning' : 'danger'" size="sm">
                {{ item.preserved ? t('settings.backup.report.preservedBadge') : t('settings.backup.report.notRestoredBadge') }}
              </BaseBadge>
            </div>
            <div class="conversion-list__meta">
              <span v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: item.field }) }}</span>
              <code v-if="item.value !== undefined && item.value !== null && item.value !== ''" class="conversion-list__value">{{ formatRawValue(item.value) }}</code>
              <span v-if="item.reason">{{ item.reason }}</span>
            </div>
          </li>
        </ul>
        <div v-else class="report-empty">{{ t('settings.backup.report.empty') }}</div>
      </div>
    </section>

    <details class="report-details" data-testid="backup-import-details">
      <summary class="report-details__summary">{{ t('settings.backup.report.detailSummary') }}</summary>
      <div class="report-group">
        <div v-for="section in reportSections" :key="section.key" class="report-block">
          <div class="report-block__header">
            <span>{{ section.label }}</span>
            <span class="report-block__count">{{ section.items.length }}</span>
          </div>
          <ul v-if="section.items.length" class="report-list">
            <li
              v-for="(item, idx) in section.items"
              :key="`${section.key}-${item.kind}-${item.key}-${idx}`"
              class="report-list__item"
            >
              <span class="report-list__kind">{{ kindLabel(item.kind) }}</span>
              <span class="report-list__key">{{ item.key }}</span>
              <span v-if="item.reason" class="report-list__reason">{{ item.reason }}</span>
            </li>
          </ul>
          <div v-else class="report-empty">{{ t('settings.backup.report.empty') }}</div>
        </div>
      </div>
    </details>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseCallout } from '../../base'
import { BACKUP_NOTE_V1_NO_ACCESS_SERVICES } from '../../../api/serviceReferences'
import { useI18n } from '../../../i18n'

const props = defineProps({
  importResult: { type: Object, required: true }
})

const { locale, t } = useI18n()

const packageVersion = computed(() => Number(props.importResult?.manifest?.package_version) || 0)
const isV1 = computed(() => packageVersion.value === 1)

const packageVersionLabel = computed(() => {
  if (packageVersion.value === 1) return t('settings.backup.meta.versionV1')
  if (packageVersion.value === 2) return t('settings.backup.meta.versionV2')
  if (packageVersion.value > 0) return t('settings.backup.meta.versionUnknown', { version: packageVersion.value })
  return '—'
})

const convertedItems = computed(() => Array.isArray(props.importResult?.report?.converted) ? props.importResult.report.converted : [])
const mergedItems = computed(() => Array.isArray(props.importResult?.report?.merged) ? props.importResult.report.merged : [])
const unconvertibleItems = computed(() => Array.isArray(props.importResult?.report?.unconvertible) ? props.importResult.report.unconvertible : [])
const packageNotes = computed(() => Array.isArray(props.importResult?.report?.notes) ? props.importResult.report.notes : [])

const convertedCount = computed(() => Number(props.importResult?.summary?.converted) || convertedItems.value.length)
const unconvertibleCount = computed(() => Number(props.importResult?.summary?.unconvertible) || unconvertibleItems.value.length)
const hasConversionSection = computed(() => (
  isV1.value ||
  convertedCount.value > 0 ||
  unconvertibleCount.value > 0 ||
  convertedItems.value.length > 0 ||
  mergedItems.value.length > 0 ||
  unconvertibleItems.value.length > 0
))

function kindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  const translated = t(`settings.backup.kinds.${key}`)
  return translated === `settings.backup.kinds.${key}` ? (key || '—') : translated
}

function noteText(note) {
  if (note?.code === BACKUP_NOTE_V1_NO_ACCESS_SERVICES) {
    return t('settings.backup.report.v1NoAccessServicesNote')
  }
  return note?.message || note?.code || ''
}

function formatRawValue(val) {
  if (typeof val === 'string') return val
  try {
    return JSON.stringify(val)
  } catch {
    return String(val)
  }
}

const reportSections = computed(() => {
  const report = props.importResult?.report || {}
  return [
    { key: 'imported', label: t('settings.backup.report.imported'), items: report.imported || [] },
    { key: 'skipped_conflict', label: t('settings.backup.report.skippedConflict'), items: report.skipped_conflict || [] },
    { key: 'skipped_invalid', label: t('settings.backup.report.skippedInvalid'), items: report.skipped_invalid || [] },
    { key: 'skipped_missing_material', label: t('settings.backup.report.skippedMissingFull'), items: report.skipped_missing_material || [] }
  ]
})

function summaryTotal(group = {}) {
  return Object.values(group || {}).reduce((sum, v) => sum + Number(v || 0), 0)
}

function formatTimestamp(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}
</script>

<style scoped>
.import-report {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.result-summary {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(136px, 1fr));
  gap: var(--space-3);
}

.result-card {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  padding: var(--space-3-5);
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-1);
}

.result-card__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.result-card__value {
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.result-card__value--ok {
  color: var(--color-success);
}

.result-card__value--primary {
  color: var(--color-primary);
}

.result-card__value--warn {
  color: var(--color-warning);
}

.report-meta {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: 0 var(--space-4);
  background: var(--color-bg-surface);
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.info-row:last-child {
  border-bottom: none;
}

.info-label {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.info-value {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.info-value--mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.report-notes {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.conversion-card {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  overflow: hidden;
}

.conversion-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
}

.conversion-card__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.conversion-card__badges {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.conversion-list {
  list-style: none;
  margin: 0;
  padding: 0 var(--space-4) var(--space-3-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.conversion-list__item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding-bottom: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
}

.conversion-list__item:last-child {
  padding-bottom: 0;
  border-bottom: none;
}

.conversion-list__top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
}

.conversion-list__key,
.conversion-list__target {
  font-family: var(--font-mono);
  color: var(--color-text-primary);
  word-break: break-all;
}

.conversion-list__arrow {
  color: var(--color-text-muted);
}

.conversion-list__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.conversion-list__value {
  font-family: var(--font-mono);
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  word-break: break-all;
}

.report-details {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  background: var(--color-bg-surface);
}

.report-details__summary {
  padding: var(--space-3-5) var(--space-4);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  cursor: pointer;
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  list-style: none;
}

.report-details__summary::-webkit-details-marker {
  display: none;
}

.report-details__summary::before {
  content: '▸';
  margin-right: var(--space-2);
  display: inline-block;
  transition: transform var(--duration-fast);
}

.report-details[open] .report-details__summary::before {
  transform: rotate(90deg);
}

.report-group {
  padding: 0 var(--space-4) var(--space-4);
}

.report-block + .report-block {
  border-top: 1px solid var(--color-border-subtle);
}

.report-block__header {
  display: flex;
  justify-content: space-between;
  gap: var(--space-4);
  padding: var(--space-3) var(--space-4);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.report-block__count {
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.report-list {
  list-style: none;
  margin: 0;
  padding: 0 var(--space-4) var(--space-4);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.report-list__item {
  display: grid;
  grid-template-columns: 112px 1fr;
  gap: var(--space-1) var(--space-3);
  align-items: start;
  font-size: var(--text-xs);
}

.report-list__kind {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.report-list__key {
  font-family: var(--font-mono);
  color: var(--color-text-primary);
  word-break: break-all;
}

.report-list__reason {
  grid-column: 2;
  color: var(--color-text-tertiary);
}

.report-empty {
  padding: 0 var(--space-4) var(--space-3-5);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 520px) {
  .report-list__item {
    grid-template-columns: 1fr;
  }

  .report-list__reason {
    grid-column: 1;
  }
}
</style>

<template>
  <div class="import-preview" data-testid="import-preview">
    <div class="preview-meta">
      <div class="preview-meta__item">
        <span class="info-label">{{ t('settings.backup.meta.packageVersion') }}</span>
        <span class="info-value">
          <BaseBadge :tone="isV1 ? 'warning' : 'primary'" size="sm">
            {{ packageVersionLabel }}
          </BaseBadge>
        </span>
      </div>
      <div class="preview-meta__item">
        <span class="info-label">{{ t('settings.backup.meta.sourceArch') }}</span>
        <span class="info-value info-value--mono">{{ previewResult.manifest?.source_architecture || '—' }}</span>
      </div>
      <div class="preview-meta__item">
        <span class="info-label">{{ t('settings.backup.meta.exportedAt') }}</span>
        <span class="info-value">{{ formatTimestamp(previewResult.manifest?.exported_at) }}</span>
      </div>
    </div>

    <BaseCallout
      v-if="showConversionSummary"
      :tone="unconvertibleCount > 0 ? 'warning' : 'info'"
      :title="t('settings.backup.preview.v1ConversionTitle')"
      data-testid="import-preview-conversion"
    >
      {{ t('settings.backup.preview.v1ConversionSummary', { converted: convertedCount, unconvertible: unconvertibleCount }) }}
    </BaseCallout>

    <BaseCallout
      v-for="(note, index) in packageNotes"
      :key="note.code || index"
      tone="neutral"
      compact
      data-testid="import-preview-note"
    >
      {{ noteText(note) }}
    </BaseCallout>

    <div class="preview-list">
      <div
        v-for="section in previewSections"
        :key="section.key"
        class="preview-list__item"
        :class="{ 'preview-list__item--ok': section.imported > 0 }"
        :data-preview-resource="section.key"
      >
        <div class="preview-list__main">
          <span class="preview-list__icon" aria-hidden="true">
            <svg v-if="section.key === 'agents'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="2" y="3" width="20" height="14" rx="2" /><path d="M8 21h8M12 17v4" /></svg>
            <svg v-else-if="section.key === 'services' || section.key === 'http_rules' || section.key === 'l4_rules'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="6" rx="2" /><rect x="3" y="14" width="18" height="6" rx="2" /></svg>
            <svg v-else-if="section.key === 'egress_profiles'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M7 17 17 7" /><path d="M8 7h9v9" /></svg>
            <svg v-else-if="section.key === 'relay_listeners'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="2" /><path d="M16.24 7.76a6 6 0 0 1 0 8.49M7.76 16.24a6 6 0 0 1 0-8.49" /></svg>
            <svg v-else-if="section.key === 'certificates'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M12 3 4.5 6v5.5c0 4.6 3.2 8.4 7.5 9.5 4.3-1.1 7.5-4.9 7.5-9.5V6L12 3z" /></svg>
            <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2" /><rect x="9" y="3" width="6" height="4" rx="1" /></svg>
          </span>
          <div class="preview-list__info">
            <span class="preview-list__name">{{ section.label }}</span>
            <span class="preview-list__count">{{ t('settings.backup.preview.itemCount', { count: section.total }) }}</span>
          </div>
        </div>
        <span :class="section.statusClass">{{ section.statusText }}</span>
      </div>
    </div>

    <div v-if="convertedItems.length || unconvertibleItems.length" class="preview-conversion-lists">
      <div v-if="convertedItems.length" class="conversion-block" data-testid="preview-converted-list">
        <div class="conversion-block__head">
          <span>{{ t('settings.backup.report.convertedSection') }}</span>
          <BaseBadge tone="primary" mono size="sm">{{ convertedItems.length }}</BaseBadge>
        </div>
        <ul class="conversion-list">
          <li
            v-for="(item, idx) in convertedItems"
            :key="`prev-conv-${item.source_kind}-${item.source_id}-${idx}`"
            class="conversion-list__item"
          >
            <div class="conversion-list__top">
              <BaseBadge tone="neutral" size="sm">{{ kindLabel(item.source_kind) }}</BaseBadge>
              <span class="conversion-list__key">{{ item.source_key || `#${item.source_id}` }}</span>
              <span class="conversion-list__arrow" aria-hidden="true">→</span>
              <BaseBadge tone="primary" size="sm">{{ kindLabel(item.service_kind || 'service') }}</BaseBadge>
              <span class="conversion-list__target">{{ item.name || `#${item.service_id}` }}</span>
            </div>
            <div v-if="item.entry_agent_id || item.path_mode" class="conversion-list__meta">
              {{ t('settings.backup.report.agentPath', { agent: item.entry_agent_id || '—', path: item.path_mode || '—' }) }}
            </div>
          </li>
        </ul>
      </div>

      <div v-if="unconvertibleItems.length" class="conversion-block" data-testid="preview-unconvertible-list">
        <div class="conversion-block__head">
          <span>{{ t('settings.backup.report.unconvertibleSection') }}</span>
          <BaseBadge tone="warning" mono size="sm">{{ unconvertibleItems.length }}</BaseBadge>
        </div>
        <ul class="conversion-list">
          <li
            v-for="(item, idx) in unconvertibleItems"
            :key="`prev-unconv-${item.source_kind}-${item.source_key}-${item.field}-${idx}`"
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
              <span v-if="item.reason">{{ item.reason }}</span>
            </div>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseCallout } from '../../base'
import { BACKUP_NOTE_V1_NO_ACCESS_SERVICES } from '../../../api/serviceReferences'
import { useI18n } from '../../../i18n'

const props = defineProps({
  previewResult: { type: Object, required: true }
})

const { locale, t } = useI18n()

const PRIMARY_KEYS = [
  'agents',
  'services',
  'egress_profiles',
  'relay_listeners',
  'certificates',
  'version_policies'
]

const LEGACY_SKIPPED_KEYS = ['http_rules', 'l4_rules']

const packageVersion = computed(() => Number(props.previewResult?.manifest?.package_version) || 0)
const isV1 = computed(() => packageVersion.value === 1)

const packageVersionLabel = computed(() => {
  if (packageVersion.value === 1) return t('settings.backup.meta.versionV1')
  if (packageVersion.value === 2) return t('settings.backup.meta.versionV2')
  if (packageVersion.value > 0) return t('settings.backup.meta.versionUnknown', { version: packageVersion.value })
  return '—'
})

const convertedItems = computed(() => Array.isArray(props.previewResult?.report?.converted) ? props.previewResult.report.converted : [])
const unconvertibleItems = computed(() => Array.isArray(props.previewResult?.report?.unconvertible) ? props.previewResult.report.unconvertible : [])
const packageNotes = computed(() => Array.isArray(props.previewResult?.report?.notes) ? props.previewResult.report.notes : [])

const convertedCount = computed(() => Number(props.previewResult?.summary?.converted) || convertedItems.value.length)
const unconvertibleCount = computed(() => Number(props.previewResult?.summary?.unconvertible) || unconvertibleItems.value.length)
const showConversionSummary = computed(() => isV1.value || convertedCount.value > 0 || unconvertibleCount.value > 0)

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

function buildSection(key, summary) {
  const imported = Number(summary.imported?.[key]) || 0
  const conflict = Number(summary.skipped_conflict?.[key]) || 0
  const invalid = Number(summary.skipped_invalid?.[key]) || 0
  const missing = Number(summary.skipped_missing_material?.[key]) || 0
  const total = imported + conflict + invalid + missing
  const parts = []
  if (imported) parts.push(t('settings.backup.preview.addCount', { count: imported }))
  if (conflict) parts.push(t('settings.backup.preview.conflictCount', { count: conflict }))
  if (invalid) parts.push(t('settings.backup.preview.invalidCount', { count: invalid }))
  if (missing) parts.push(t('settings.backup.preview.missingCount', { count: missing }))
  return {
    key,
    label: t(`settings.backup.resources.${key}`),
    imported,
    total,
    statusText: total === 0 ? t('settings.backup.preview.none') : parts.join(' / '),
    statusClass: imported > 0 ? 'preview-status--ok' : 'preview-status--skip'
  }
}

const previewSections = computed(() => {
  if (!props.previewResult) return []
  const s = props.previewResult.summary || {}
  const sections = PRIMARY_KEYS.map((key) => buildSection(key, s))
  for (const legacyKey of LEGACY_SKIPPED_KEYS) {
    const legacySection = buildSection(legacyKey, s)
    if (legacySection.total > 0) sections.push(legacySection)
  }
  return sections
})

function formatTimestamp(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}
</script>

<style scoped>
.import-preview {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.preview-meta {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.preview-meta__item {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: var(--space-3) var(--space-3-5);
  background: var(--color-bg-subtle);
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.info-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.info-value {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  word-break: break-word;
}

.info-value--mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.preview-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.preview-list__item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.preview-list__item--ok {
  border-color: color-mix(in srgb, var(--color-primary) 35%, var(--color-border-default));
  background: var(--color-primary-50);
}

.preview-list__main {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.preview-list__icon {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.preview-list__item--ok .preview-list__icon {
  color: var(--color-primary);
}

.preview-list__info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.preview-list__name {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.preview-list__count {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.preview-status--ok {
  color: var(--color-success);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-align: right;
}

.preview-status--skip {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-align: right;
}

.preview-conversion-lists {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.conversion-block {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  overflow: hidden;
}

.conversion-block__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3-5);
  background: var(--color-bg-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.conversion-list {
  list-style: none;
  margin: 0;
  padding: var(--space-2-5) var(--space-3-5);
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
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 720px) {
  .preview-meta {
    grid-template-columns: 1fr;
  }
}
</style>

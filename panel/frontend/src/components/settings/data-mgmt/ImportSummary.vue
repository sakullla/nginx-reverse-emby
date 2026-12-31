<template>
  <div class="import-summary" :data-testid="preview ? 'import-preview' : 'import-report'">
    <p v-if="preview" class="import-policy">{{ t('settings.backup.preview.policy') }}</p>
    <div v-if="metadata.length" class="archive-meta">
      <span v-for="item in metadata" :key="item.label">
        <span class="meta-label">{{ item.label }}</span>
        {{ item.value }}
      </span>
    </div>

    <p class="import-totals">
      <strong>{{ t(preview ? 'settings.backup.preview.addTotal' : 'settings.backup.report.importTotal', { count: added }) }}</strong>
      <button
        v-if="unconvertibleCount && hasConversions"
        class="review-skips"
        type="button"
        data-testid="backup-review-incompatible"
        @click="openConversions"
      >
        {{ t('settings.backup.preview.incompatible', { count: unconvertibleCount }) }}
        <span class="i-ph-arrow-down" aria-hidden="true" />
      </button>
      <button
        v-if="skipped && hasSkippedDetails"
        type="button"
        class="review-skips"
        :title="t('settings.backup.wizard.reviewSkips')"
        data-testid="backup-review-skips"
        @click="reviewSkipped"
      >
        {{ t('settings.backup.preview.skipTotal', { count: skipped }) }}
        <span class="i-ph-arrow-down" aria-hidden="true" />
      </button>
      <span v-else-if="skipped" class="warning">{{ t('settings.backup.preview.skipTotal', { count: skipped }) }}</span>
    </p>
    <dl v-if="resources.length" class="resource-summary">
      <div v-for="row in resources" :key="row.key" :data-preview-resource="row.key">
        <dt>{{ t('settings.backup.resources.' + row.key) }}</dt>
        <dd>
          <span v-if="row.count">{{ t(preview ? 'settings.backup.preview.addCount' : 'settings.backup.report.importTotal', { count: row.count }) }}</span>
          <span v-for="notice in row.notices" :key="notice" class="warning">{{ notice }}</span>
        </dd>
      </div>
    </dl>
    <div v-if="notes.length" class="archive-notes" :data-testid="!preview ? 'backup-report-notes' : undefined">
      <p v-for="(note, index) in notes" :key="index" :data-testid="preview ? 'import-preview-note' : undefined">
        {{ note }}
      </p>
    </div>

    <details
      v-if="hasConversions"
      ref="conversions"
      :data-testid="preview ? 'import-preview-conversion' : 'backup-conversion-report'"
      @toggle="conversionOpen = $event.target.open"
    >
      <summary>
        {{ t(preview && version === 1 ? 'settings.backup.preview.v1ConversionTitle' : 'settings.backup.report.conversionTitle') }}
        <span v-if="convertedCount" data-testid="report-converted-count">
          {{ t('settings.backup.report.convertedCount', { count: convertedCount }) }}
        </span>
        <span v-if="unconvertibleCount" class="warning" data-testid="report-unconvertible-count">
          {{ t('settings.backup.report.unconvertibleCount', { count: unconvertibleCount }) }}
        </span>
      </summary>
      <template v-if="conversionOpen">
        <div v-if="unconvertible.length" :data-testid="preview ? 'preview-unconvertible-list' : 'conversion-unconvertible-section'">
          <h4>{{ t('settings.backup.report.unconvertibleSection') }}</h4>
          <ul>
            <li v-for="(item, index) in unconvertible.slice(0, conversionLimit)" :key="index">
              {{ kindLabel(item.source_kind) }} {{ redactText(item.source_key) }}
              <span :class="item.preserved ? 'warning' : 'danger'">
                {{ t(item.preserved ? 'settings.backup.report.preservedBadge' : 'settings.backup.report.notRestoredBadge') }}
              </span>
              <small v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: redactText(item.field) }) }}</small>
              <small v-if="item.reason">{{ backupReason(item.reason, t) }}</small>
            </li>
          </ul>
        </div>
        <div v-if="merged.length" data-testid="conversion-merged-section">
          <h4>{{ t('settings.backup.report.mergedSection') }}</h4>
          <ul>
            <li v-for="(item, index) in merged.slice(0, conversionLimit)" :key="index">
              {{ redactText(item.name || item.access_service_id) }} → {{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}
              <small v-if="item.rule_ids?.length">
                {{ t('settings.backup.migration.mergedRuleIds', { ids: item.rule_ids.join(', ') }) }}
              </small>
            </li>
          </ul>
        </div>
        <div v-if="converted.length" :data-testid="preview ? 'preview-converted-list' : 'conversion-converted-section'">
          <h4>{{ t('settings.backup.report.convertedSection') }}</h4>
          <ul>
            <li v-for="(item, index) in converted.slice(0, conversionLimit)" :key="index">
              {{ kindLabel(item.source_kind) }} #{{ item.source_id }} {{ redactText(item.source_key) }}
              → {{ kindLabel(item.service_kind || 'service') }} #{{ item.service_id }} {{ redactText(item.name) }}
              <small v-if="item.entry_agent_id || item.path_mode">
                {{ t('settings.backup.report.agentPath', { agent: redactText(item.entry_agent_id) || '—', path: redactText(item.path_mode) || '—' }) }}
              </small>
            </li>
          </ul>
        </div>
        <BaseButton v-if="remainingConversions" variant="secondary" size="sm" @click="conversionLimit += PAGE_SIZE">
          {{ t('settings.backup.wizard.showMore', { count: remainingConversions }) }}
        </BaseButton>
        <p v-if="!unconvertible.length && !converted.length && !merged.length">{{ t('settings.backup.report.noDetails') }}</p>
      </template>
    </details>

    <details v-if="groups.length" ref="details" data-testid="backup-import-details" @toggle="detailsOpen = $event.target.open">
      <summary>{{ t(preview ? 'settings.backup.preview.details' : 'settings.backup.report.detailSummary') }}</summary>
      <template v-if="detailsOpen">
        <div v-if="manyDetails || hasSkippedDetails" class="report-filters">
          <input
            v-if="manyDetails"
            v-model="search"
            type="search"
            autocomplete="off"
            :placeholder="t('settings.backup.wizard.searchReport')"
            :aria-label="t('settings.backup.wizard.searchReport')"
            data-testid="backup-report-search"
          >
          <label v-if="hasSkippedDetails">
            <input v-model="onlySkipped" type="checkbox" data-testid="backup-skipped-only">
            {{ t('settings.backup.wizard.onlySkipped') }}
          </label>
        </div>
        <p v-if="!visibleGroups.length" role="status" class="import-policy">{{ t('settings.backup.wizard.emptyDetails') }}</p>
        <div v-for="group in visibleGroups" :key="group.key">
          <h4>{{ group.label }} · {{ group.items.length }}</h4>
          <ul>
            <li v-for="(item, index) in group.items.slice(0, limit)" :key="index">
              {{ kindLabel(item.kind) }} {{ redactText(item.key) }}
              <small v-if="item.reason">{{ backupReason(item.reason, t) }}</small>
            </li>
          </ul>
          <BaseButton
            v-if="group.items.length > limit"
            variant="secondary"
            size="sm"
            data-testid="backup-more-details"
            @click="limit += PAGE_SIZE"
          >
            {{ t('settings.backup.wizard.showMore', { count: group.items.length - limit }) }}
          </BaseButton>
        </div>
      </template>
    </details>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { formatPanelDateTime, panelTimeZone } from '../../../utils/panelDateTime'
import { redactText } from '../../../utils/redactText'
import { backupReason } from './backupReason'
import BaseButton from '../../base/BaseButton.vue'
import { BACKUP_EXPORT_KEYS, BACKUP_NOTE_V1_NO_ACCESS_SERVICES } from '../../../api/serviceReferences'
import { useI18n } from '../../../i18n'

const props = defineProps({
  result: { type: Object, required: true },
  preview: Boolean
})

const { t } = useI18n()
const PAGE_SIZE = 50
const details = ref(null)
const conversions = ref(null)
const limit = ref(PAGE_SIZE)
const conversionLimit = ref(PAGE_SIZE)
const onlySkipped = ref(false)
const search = ref('')
watch([search, onlySkipped], () => { limit.value = PAGE_SIZE })
const conversionOpen = ref(false)
const detailsOpen = ref(false)
const version = computed(() => Number(props.result.manifest?.package_version) || 0)
const metadata = computed(() => {
  const manifest = props.result.manifest || {}
  const date = new Date(manifest.exported_at)
  return [
    { label: t('settings.backup.meta.packageVersion'), value: version.value ? 'v' + version.value : '' },
    { label: t('settings.backup.wizard.origin'), value: redactText(manifest.source_app_version) },
    { label: t('settings.backup.meta.sourceArch'), value: redactText(manifest.source_architecture) },
    { label: t('settings.backup.meta.exportedAt'), value: manifest.exported_at && Number.isFinite(date.getTime()) ? formatPanelDateTime(date) + ' · ' + panelTimeZone.value : '' }
  ].filter(item => item.value)
})

const skipGroups = [
  ['skipped_conflict', 'conflictCount', 'skippedConflict'],
  ['skipped_invalid', 'invalidCount', 'skippedInvalid'],
  ['skipped_missing_material', 'missingCount', 'skippedMissingFull']
]

const resources = computed(() => {
  const { summary } = props.result
  return [...BACKUP_EXPORT_KEYS, 'http_rules', 'l4_rules'].map(key => {
    const count = Number(summary.imported?.[key]) || 0
    const notices = []
    let skipped = 0
    for (const [category, text] of skipGroups) {
      const value = Number(summary[category]?.[key]) || 0
      if (!value) continue
      notices.push(t('settings.backup.preview.' + text, { count: value }))
      skipped += value
    }
    return { key, count, notices, skipped }
  }).filter(row => row.count || row.skipped)
})
const added = computed(() => resources.value.reduce((sum, row) => sum + row.count, 0))
const skipped = computed(() => resources.value.reduce((sum, row) => sum + row.skipped, 0))

function list(key) {
  const value = props.result.report?.[key]
  return Array.isArray(value) ? value.filter(item => item && typeof item === 'object') : []
}

const groups = computed(() => [
  ...skipGroups.map(([key, , title]) => ({ key, items: list(key), label: t('settings.backup.report.' + title) })),
  { key: 'imported', items: list('imported'), label: t(props.preview ? 'settings.backup.preview.toAdd' : 'settings.backup.report.imported') }
].filter(group => group.items.length))

const hasSkippedDetails = computed(() => groups.value.some(group => group.key !== 'imported'))
const manyDetails = computed(() => groups.value.reduce((count, group) => count + group.items.length, 0) > 8)
const visibleGroups = computed(() => {
  const term = search.value.trim().toLowerCase()
  return groups.value
    .filter(group => !onlySkipped.value || group.key !== 'imported')
    .map(group => {
      if (!term) return group
      const items = group.items.filter(item => [kindLabel(item.kind), item.key, backupReason(item.reason, t)]
        .some(value => redactText(value).toLowerCase().includes(term)))
      return { ...group, items }
    })
    .filter(group => group.items.length)
})

async function openConversions() {
  conversions.value.open = true
  conversionOpen.value = true
  await nextTick()
  conversions.value?.querySelector('summary')?.focus({ preventScroll: true })
  conversions.value?.scrollIntoView?.({ block: 'nearest' })
}

async function reviewSkipped() {
  onlySkipped.value = true
  search.value = ''
  details.value.open = true
  detailsOpen.value = true
  await nextTick()
  details.value?.querySelector('summary')?.focus({ preventScroll: true })
  details.value?.scrollIntoView?.({ block: 'nearest' })
}

const notes = computed(() => list('notes').map(note => note?.code === BACKUP_NOTE_V1_NO_ACCESS_SERVICES
  ? t('settings.backup.report.v1NoAccessServicesNote')
  : redactText(note?.message || note?.code)
).filter(Boolean))
const converted = computed(() => list('converted'))
const unconvertible = computed(() => list('unconvertible'))
const merged = computed(() => list('merged'))
const convertedCount = computed(() => Number(props.result.summary.converted) || converted.value.length)
const unconvertibleCount = computed(() => Number(props.result.summary.unconvertible) || unconvertible.value.length)
const remainingConversions = computed(() => [unconvertible.value, converted.value, merged.value]
  .reduce((sum, rows) => sum + Math.max(rows.length - conversionLimit.value, 0), 0))
const hasConversions = computed(() => Boolean(convertedCount.value || unconvertibleCount.value || merged.value.length))

function kindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  const path = 'settings.backup.kinds.' + key
  const label = t(path)
  return label === path ? redactText(key) : label
}
</script>

<style scoped>
.import-summary { min-width: 0; container: backup-summary / inline-size; }
p, dl, dd, h4, ul { margin: 0; }
.archive-meta,
.import-totals,
.resource-summary > div,
.resource-summary dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  font-variant-numeric: tabular-nums;
}

.archive-meta,
.archive-notes,
.import-policy,
small {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.65;
}

.import-summary > .import-policy:first-child {
  margin-bottom: var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}
.archive-meta {
  display: grid;
  grid-template-columns: minmax(0, auto) minmax(0, auto) minmax(0, 1fr);
  gap: var(--space-2) var(--space-5);
  font-variant-numeric: tabular-nums;
}
.archive-meta > span { display: grid; gap: var(--space-0-5); min-width: 0; color: var(--color-text-primary); }
.archive-meta > span:nth-child(4) { grid-column: 1 / -1; }
.meta-label { color: var(--color-text-tertiary); }
.import-totals {
  justify-content: space-between;
  margin-block: var(--space-3) var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  background: var(--color-primary-50);
  border-radius: var(--radius-md);
}
.import-totals strong { color: var(--color-primary); font-size: var(--text-base); font-weight: var(--font-semibold); }
.review-skips {
  display: inline-flex;
  gap: var(--space-1-5);
  align-items: center;
  min-height: 2rem;
  padding: 0 var(--space-2);
  font: inherit;
  font-size: var(--text-sm);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  cursor: pointer;
}
.review-skips:hover { border-color: currentColor; }
.report-filters {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-3);
  align-items: center;
  padding-block: 0 var(--space-3);
}
.report-filters label {
  display: inline-flex;
  align-items: center;
  min-height: 2rem;
  gap: var(--space-2);
  cursor: pointer;
}
.report-filters input[type="checkbox"] { width: 1rem; height: 1rem; margin: 0; accent-color: var(--color-primary); }
.report-filters input[type="search"] {
  min-height: 2.375rem;
  flex: 1 1 11rem;
  min-width: 0;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
}
.import-summary :is(summary, input, button):focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 1px; border-radius: var(--radius-sm); }
.warning { color: var(--color-warning-text); }
.danger { color: var(--color-danger-text); }
.resource-summary { margin-bottom: var(--space-3); }
.resource-summary > div {
  padding: var(--space-2) var(--space-1-5);
  justify-content: space-between;
}

.resource-summary > div + div { border-top: 1px solid var(--color-border-subtle); }
.resource-summary dd > span:first-child:not(.warning) { color: var(--color-text-primary); font-weight: var(--font-medium); }
.resource-summary dd { justify-content: flex-end; margin-inline-start: auto; }
.import-policy, .archive-notes { margin-bottom: var(--space-2); }
.archive-notes { padding: var(--space-2) var(--space-3); border-left: 3px solid var(--color-warning-mark); background: var(--color-warning-soft); color: var(--color-warning-text); border-radius: var(--radius-sm); }
details { scroll-margin-top: var(--space-5); border-top: 1px solid var(--color-border-subtle); }
summary {
  cursor: pointer;
  padding-block: var(--space-2-5);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

summary span {
  display: inline-block;
  font-size: var(--text-xs);
  font-weight: 400;
  margin-inline-start: var(--space-2);
}

summary:hover { color: var(--color-primary); }
h4 { font-size: var(--text-sm); font-weight: var(--font-semibold); }
ul {
  display: grid;
  gap: var(--space-2);
  list-style: none;
  padding: var(--space-2) 0 var(--space-4);
}

small { display: block; }
li { padding: var(--space-2) var(--space-3); border-radius: var(--radius-sm); background: var(--color-bg-subtle); }
details[open] :deep(.btn) { margin-bottom: var(--space-3); }

@container backup-summary (max-width: 30rem) {
  .archive-meta { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-2); }
  .archive-meta > span:last-child { grid-column: 1 / -1; }
  .resource-summary > div { align-items: flex-start; gap: var(--space-1); }
  .resource-summary dd { max-width: 62%; text-align: right; gap: var(--space-0-5) var(--space-2); }
}
</style>

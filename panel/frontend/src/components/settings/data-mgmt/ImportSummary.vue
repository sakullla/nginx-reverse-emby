<template>
  <div class="import-summary" :data-testid="preview ? 'import-preview' : 'import-report'">
    <div v-if="metadata.length" class="archive-meta">
      <span v-for="item in metadata" :key="item.label">
        <span class="meta-label">{{ item.label }}</span>
        {{ item.value }}
      </span>
    </div>

    <p class="import-totals">
      <strong>{{ t(preview ? 'settings.backup.preview.addTotal' : 'settings.backup.report.importTotal', { count: added }) }}</strong>
      <span v-if="skipped" class="warning">{{ t('settings.backup.preview.skipTotal', { count: skipped }) }}</span>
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
    <p v-if="preview" class="import-policy">{{ t('settings.backup.preview.policy') }}</p>
    <div v-if="notes.length" class="archive-notes" :data-testid="!preview ? 'backup-report-notes' : undefined">
      <p v-for="(note, index) in notes" :key="index" :data-testid="preview ? 'import-preview-note' : undefined">
        {{ note }}
      </p>
    </div>

    <details
      v-if="hasConversions"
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
            <li v-for="(item, index) in unconvertible" :key="index">
              {{ kindLabel(item.source_kind) }} {{ item.source_key }}
              <span :class="item.preserved ? 'warning' : 'danger'">
                {{ t(item.preserved ? 'settings.backup.report.preservedBadge' : 'settings.backup.report.notRestoredBadge') }}
              </span>
              <small v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: item.field }) }}</small>
              <small v-if="item.reason">{{ item.reason }}</small>
            </li>
          </ul>
        </div>
        <div v-if="merged.length" data-testid="conversion-merged-section">
          <h4>{{ t('settings.backup.report.mergedSection') }}</h4>
          <ul>
            <li v-for="(item, index) in merged" :key="index">
              {{ item.name || item.access_service_id }} → {{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}
              <small v-if="item.rule_ids?.length">
                {{ t('settings.backup.migration.mergedRuleIds', { ids: item.rule_ids.join(', ') }) }}
              </small>
            </li>
          </ul>
        </div>
        <div v-if="converted.length" :data-testid="preview ? 'preview-converted-list' : 'conversion-converted-section'">
          <h4>{{ t('settings.backup.report.convertedSection') }}</h4>
          <ul>
            <li v-for="(item, index) in converted" :key="index">
              {{ kindLabel(item.source_kind) }} #{{ item.source_id }} {{ item.source_key }}
              → {{ kindLabel(item.service_kind || 'service') }} #{{ item.service_id }} {{ item.name }}
              <small v-if="item.entry_agent_id || item.path_mode">
                {{ t('settings.backup.report.agentPath', { agent: item.entry_agent_id || '—', path: item.path_mode || '—' }) }}
              </small>
            </li>
          </ul>
        </div>
        <p v-if="!unconvertible.length && !converted.length && !merged.length">{{ t('settings.backup.report.noDetails') }}</p>
      </template>
    </details>

    <details v-if="groups.length" data-testid="backup-import-details" @toggle="detailsOpen = $event.target.open">
      <summary>{{ t(preview ? 'settings.backup.preview.details' : 'settings.backup.report.detailSummary') }}</summary>
      <template v-if="detailsOpen">
        <div v-for="group in groups" :key="group.key">
          <h4>{{ group.label }} · {{ group.items.length }}</h4>
          <ul>
            <li v-for="(item, index) in group.items" :key="index">
              {{ kindLabel(item.kind) }} {{ item.key }}
              <small v-if="item.reason">{{ item.reason }}</small>
            </li>
          </ul>
        </div>
      </template>
    </details>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BACKUP_EXPORT_KEYS, BACKUP_NOTE_V1_NO_ACCESS_SERVICES } from '../../../api/serviceReferences'
import { useI18n } from '../../../i18n'

const props = defineProps({
  result: { type: Object, required: true },
  preview: Boolean
})

const { locale, t } = useI18n()
const conversionOpen = ref(false)
const detailsOpen = ref(false)
const version = computed(() => Number(props.result.manifest?.package_version) || 0)
const metadata = computed(() => {
  const manifest = props.result.manifest || {}
  const date = new Date(manifest.exported_at)
  return [
    { label: t('settings.backup.meta.packageVersion'), value: version.value ? 'v' + version.value : '' },
    { label: t('settings.backup.meta.sourceArch'), value: manifest.source_architecture },
    { label: t('settings.backup.meta.exportedAt'), value: manifest.exported_at && Number.isFinite(date.getTime()) ? date.toLocaleString(locale.value) : '' }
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
  return Array.isArray(value) ? value : []
}

const groups = computed(() => [
  ...skipGroups.map(([key, , title]) => ({ key, items: list(key), label: t('settings.backup.report.' + title) })),
  { key: 'imported', items: list('imported'), label: t(props.preview ? 'settings.backup.preview.toAdd' : 'settings.backup.report.imported') }
].filter(group => group.items.length))

const notes = computed(() => list('notes').map(note => note?.code === BACKUP_NOTE_V1_NO_ACCESS_SERVICES
  ? t('settings.backup.report.v1NoAccessServicesNote')
  : note?.message || note?.code
).filter(Boolean))
const converted = computed(() => list('converted'))
const unconvertible = computed(() => list('unconvertible'))
const merged = computed(() => list('merged'))
const convertedCount = computed(() => Number(props.result.summary.converted) || converted.value.length)
const unconvertibleCount = computed(() => Number(props.result.summary.unconvertible) || unconvertible.value.length)
const hasConversions = computed(() => Boolean(convertedCount.value || unconvertibleCount.value || merged.value.length))

function kindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  const path = 'settings.backup.kinds.' + key
  const label = t(path)
  return label === path ? key : label
}
</script>

<style scoped>
.import-summary { min-width: 0; }
p, dl, dd, h4, ul { margin: 0; }
.archive-meta,
.import-totals,
.resource-summary > div,
.resource-summary dd {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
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

.meta-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.archive-meta { margin-top: calc(-1 * var(--space-3)); }
.import-totals { margin-block: var(--space-4) var(--space-2); }
.import-totals strong { font-size: var(--text-base); font-weight: var(--font-semibold); }
.warning { color: var(--color-warning-text); }
.danger { color: var(--color-danger-text); }
.resource-summary { margin-bottom: var(--space-3); }
.resource-summary > div {
  padding: var(--space-1-5) 0;
  justify-content: space-between;
}

.resource-summary dd { justify-content: flex-end; margin-inline-start: auto; }
.import-policy, .archive-notes { margin-bottom: var(--space-2); }
details { border-top: 1px solid var(--color-border-subtle); }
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
</style>

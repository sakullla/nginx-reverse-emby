<template>
  <div v-if="failed" class="migration-status" role="alert">
    {{ t('settings.backup.migration.loadFailed') }}
    <BaseButton size="sm" variant="ghost" @click="$emit('retry')">{{ t('common.retry') }}</BaseButton>
  </div>
  <p v-else-if="!record" class="migration-status" data-testid="migration-report-empty">
    {{ t('settings.backup.migration.emptyTitle') }}
  </p>
  <div v-else class="migration-report" data-testid="migration-report-card">
    <button
      type="button"
      class="migration-toggle"
      data-testid="migration-report-toggle"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      <span>{{ t('settings.backup.migration.title') }}</span>
      <time v-if="record.migrated_at">{{ formatTimestamp(record.migrated_at) }}</time>
      <span v-if="totalIssues" class="warning">
        {{ t('settings.backup.migration.issueCount', { count: totalIssues }) }}
      </span>
      <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>

    <div v-if="expanded" class="migration-details" data-testid="migration-report-details">
      <BaseKeyValue :items="stats" :columns="2" dense />
      <BaseKeyValue v-if="backups.length" :items="backups" :columns="1" dense />
      <p
        v-if="record.traffic_scopes_rewritten || record.traffic_scopes_merged"
        data-testid="migration-traffic-note"
      >
        {{ t('settings.backup.migration.trafficRewritten', {
          rewritten: Number(record.traffic_scopes_rewritten) || 0,
          merged: Number(record.traffic_scopes_merged) || 0
        }) }}
      </p>

      <section v-for="group in sections" :key="group.key" :data-testid="'migration-section-' + group.key">
        <h4 :class="{ warning: group.issue }">{{ group.title }} · {{ group.items.length }}</h4>
        <ul>
          <li v-for="(item, index) in group.items" :key="index">
            <template v-if="group.key === 'converted'">
              {{ kindLabel(item.source_kind) }} #{{ item.source_id }}
              <span v-if="item.source_agent_id">({{ item.source_agent_id }})</span>
              → {{ kindLabel(item.kind || 'service') }} #{{ item.service_id }} {{ redactText(item.name) }}
              <small v-if="item.entry_agent_id || item.path_mode">
                {{ t('settings.backup.report.agentPath', { agent: item.entry_agent_id || '—', path: item.path_mode || '—' }) }}
              </small>
            </template>
            <template v-else-if="group.key === 'merged'">
              {{ redactText(item.name || item.access_service_id) }} → {{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}
              <span v-if="item.cutover">{{ t('settings.backup.migration.mergedCutover') }}</span>
              <small v-if="item.rule_ids?.length">{{ t('settings.backup.migration.mergedRuleIds', { ids: item.rule_ids.join(', ') }) }}</small>
              <small v-if="item.managed_listener_id">{{ t('settings.backup.migration.mergedListener', { id: item.managed_listener_id }) }}</small>
            </template>
            <template v-else-if="group.key === 'listeners'">
              {{ t('settings.backup.migration.listenerMapping', { listenerId: item.listener_id, serviceId: item.service_id }) }}
            </template>
            <template v-else-if="group.key === 'reassigned'">
              {{ t('settings.backup.migration.reassignedDetail', {
                sourceKind: kindLabel(item.source_kind), sourceId: item.source_id, serviceId: item.service_id
              }) }}
            </template>
            <template v-else-if="group.key === 'increments'">
              {{ formatTimestamp(item.migrated_at) }} · {{ t('settings.backup.resources.services') }} {{ Number(item.report?.services) || 0 }}
              <small v-if="item.backups?.archive">{{ item.backups.archive }}</small>
              <small v-if="item.backups?.database">{{ item.backups.database }}</small>
            </template>
            <template v-else>
              {{ redactText(item.source) }}
              <span v-if="item.service_id">{{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}</span>
              <small v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: item.field }) }}</small>
            </template>
            <small v-if="item.reason">{{ backupReason(item.reason, t) }}</small>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton, BaseKeyValue } from '../../base'
import { formatPanelDateTime as formatTimestamp } from '../../../utils/panelDateTime'
import { redactText } from '../../../utils/redactText'
import { backupReason } from './backupReason'
import { useI18n } from '../../../i18n'

const props = defineProps({
  record: { type: Object, default: null },
  failed: Boolean
})
defineEmits(['retry'])

const { t } = useI18n()
const expanded = ref(false)
const report = computed(() => props.record?.report || {})
const stats = computed(() => {
  const data = report.value
  return [
    { key: 'source', label: t('settings.backup.migration.summarySourceRules'), value: (Number(data.http_rules) || 0) + ' / ' + (Number(data.l4_rules) || 0) },
    { key: 'access', label: t('settings.backup.migration.summaryAccessServices'), value: Number(data.access_services) || 0 },
    {
      key: 'services',
      label: t('settings.backup.migration.summaryServices'),
      value: `${Number(data.services) || 0} (${Number(data.web_services) || 0} / ${Number(data.port_services) || 0})`
    }
  ]
})

const backups = computed(() => [
  { key: 'archive', label: t('settings.backup.migration.backupArchive'), value: props.record?.backups?.archive, mono: true, copy: true },
  { key: 'database', label: t('settings.backup.migration.backupDatabase'), value: props.record?.backups?.database, mono: true, copy: true }
].filter(item => item.value))

const sections = computed(() => {
  const data = report.value
  return [
    { key: 'warnings', title: t('settings.backup.migration.sectionWarnings'), items: data.warnings, issue: true },
    { key: 'skipped', title: t('settings.backup.migration.sectionSkipped'), items: data.skipped, issue: true },
    { key: 'unmapped', title: t('settings.backup.migration.sectionUnmapped'), items: data.unmapped, issue: true },
    { key: 'reassigned', title: t('settings.backup.migration.sectionReassigned'), items: data.reassigned },
    { key: 'converted', title: t('settings.backup.migration.sectionConverted'), items: data.converted },
    { key: 'merged', title: t('settings.backup.migration.sectionMerged'), items: data.merged },
    { key: 'listeners', title: t('settings.backup.migration.sectionManagedListeners'), items: data.managed_listeners },
    { key: 'increments', title: t('settings.backup.migration.incrementsTitle'), items: props.record?.increments }
  ].filter(group => Array.isArray(group.items) && group.items.length)
})

const totalIssues = computed(() => sections.value.reduce((sum, group) => sum + (group.issue ? group.items.length : 0), 0))

function kindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  const path = 'settings.backup.kinds.' + key
  const label = t(path)
  return label === path ? key : label
}
</script>

<style scoped>
.migration-status,
.migration-report {
  margin: 0;
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.migration-status,
.migration-toggle time,
small {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.migration-toggle {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: 40px;
  gap: var(--space-1) var(--space-3);
  flex-wrap: wrap;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  text-align: start;
}

.migration-toggle:hover { color: var(--color-primary); }
.migration-toggle span:first-child { font-weight: var(--font-semibold); }
.migration-toggle span:last-child { margin-inline-start: auto; }
.warning { color: var(--color-warning-text); }
.migration-details {
  display: grid;
  gap: var(--space-5);
  grid-template-columns: minmax(0, 1fr);
  padding-top: var(--space-3);
  line-height: 1.6;
}

h4, p, ul { margin: 0; }
h4 { font-weight: var(--font-semibold); }
ul {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-2) 0 0;
  list-style: none;
}

small { display: block; }
@media (max-width: 580px) {
  .migration-toggle {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .migration-toggle .warning { grid-column: 1; }
  .migration-toggle span:last-child { grid-column: 2; grid-row: 1; }
}
</style>

<template>
  <SectionCard
    class="migration-report"
    :title="t('settings.backup.migration.title')"
    :description="t('settings.backup.migration.desc')"
    :data-testid="record ? 'migration-report-card' : 'migration-report-empty'"
  >
    <template #actions>
      <StatusPill
        :status="record ? 'success' : 'neutral'"
        :label="record ? t('settings.backup.migration.statusCompleted') : t('settings.backup.migration.statusNone')"
        size="sm"
      />
    </template>

    <div v-if="!record" class="migration-empty-state">
      <p class="migration-empty-state__title">{{ t('settings.backup.migration.emptyTitle') }}</p>
      <p class="migration-empty-state__desc">{{ t('settings.backup.migration.emptyDesc') }}</p>
    </div>

    <div v-else class="migration-body">
      <div class="migration-stats">
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summarySourceRules') }}</span>
          <strong class="migration-stat__value">{{ report.http_rules }} / {{ report.l4_rules }}</strong>
        </div>
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summaryAccessServices') }}</span>
          <strong class="migration-stat__value">{{ report.access_services }}</strong>
        </div>
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summaryServices') }}</span>
          <strong class="migration-stat__value migration-stat__value--primary">
            {{ report.services }} ({{ report.web_services }} / {{ report.port_services }})
          </strong>
        </div>
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summaryMerged') }}</span>
          <strong class="migration-stat__value">{{ merged.length }}</strong>
        </div>
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summaryManagedListeners') }}</span>
          <strong class="migration-stat__value">{{ managedListeners.length }}</strong>
        </div>
        <div class="migration-stat">
          <span class="migration-stat__label">{{ t('settings.backup.migration.summaryIssues') }}</span>
          <strong class="migration-stat__value" :class="{ 'migration-stat__value--warn': totalIssues > 0 }">
            {{ unmapped.length }} / {{ skipped.length }} / {{ warnings.length }}
          </strong>
        </div>
      </div>

      <BaseKeyValue :items="metaItems" :columns="2" dense />

      <p
        v-if="record.traffic_scopes_rewritten || record.traffic_scopes_merged"
        class="migration-traffic-note"
        data-testid="migration-traffic-note"
      >
        {{ t('settings.backup.migration.trafficRewritten', {
          rewritten: Number(record.traffic_scopes_rewritten) || 0,
          merged: Number(record.traffic_scopes_merged) || 0
        }) }}
      </p>

      <div class="migration-actions">
        <BaseButton
          variant="secondary"
          size="sm"
          data-testid="migration-report-toggle"
          :aria-expanded="expanded ? 'true' : 'false'"
          @click="expanded = !expanded"
        >
          {{ expanded ? t('settings.backup.migration.collapseDetails') : t('settings.backup.migration.expandDetails') }}
        </BaseButton>
      </div>

      <div v-if="expanded" class="migration-details" data-testid="migration-report-details">
        <div class="migration-block" data-testid="migration-section-converted">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionConverted') }}</span>
            <BaseBadge tone="primary" mono size="sm">{{ converted.length }}</BaseBadge>
          </div>
          <ul v-if="converted.length" class="migration-list">
            <li
              v-for="(item, idx) in converted"
              :key="`mig-conv-${item.service_id}-${idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <BaseBadge tone="neutral" size="sm">{{ kindLabel(item.source_kind) }}</BaseBadge>
                <span class="migration-list__mono">#{{ item.source_id }} ({{ item.source_agent_id || '—' }})</span>
                <span class="migration-list__arrow" aria-hidden="true">→</span>
                <BaseBadge tone="primary" size="sm">{{ kindLabel(item.kind || 'service') }}</BaseBadge>
                <span class="migration-list__mono">{{ item.name || `#${item.service_id}` }}</span>
              </div>
              <div class="migration-list__meta">
                <span>{{ t('settings.backup.report.agentPath', { agent: item.entry_agent_id || '—', path: item.path_mode || '—' }) }}</span>
              </div>
            </li>
          </ul>
          <p v-else class="migration-empty">{{ t('settings.backup.report.empty') }}</p>
        </div>

        <div class="migration-block" data-testid="migration-section-merged">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionMerged') }}</span>
            <BaseBadge tone="success" mono size="sm">{{ merged.length }}</BaseBadge>
          </div>
          <ul v-if="merged.length" class="migration-list">
            <li
              v-for="(item, idx) in merged"
              :key="`mig-merge-${item.access_service_id || idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <BaseBadge tone="success" size="sm">{{ item.name || item.access_service_id }}</BaseBadge>
                <span class="migration-list__mono">{{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}</span>
                <BaseBadge v-if="item.cutover" tone="warning" size="sm">{{ t('settings.backup.migration.mergedCutover') }}</BaseBadge>
              </div>
              <div class="migration-list__meta">
                <span v-if="item.rule_ids?.length">
                  {{ t('settings.backup.migration.mergedRuleIds', { ids: item.rule_ids.join(', ') }) }}
                </span>
                <span v-if="item.managed_listener_id">
                  {{ t('settings.backup.migration.mergedListener', { id: item.managed_listener_id }) }}
                </span>
              </div>
            </li>
          </ul>
          <p v-else class="migration-empty">{{ t('settings.backup.report.empty') }}</p>
        </div>

        <div v-if="managedListeners.length" class="migration-block" data-testid="migration-section-listeners">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionManagedListeners') }}</span>
            <BaseBadge tone="neutral" mono size="sm">{{ managedListeners.length }}</BaseBadge>
          </div>
          <ul class="migration-list">
            <li
              v-for="(item, idx) in managedListeners"
              :key="`mig-lis-${item.listener_id}-${idx}`"
              class="migration-list__item"
            >
              <span class="migration-list__mono">
                {{ t('settings.backup.migration.listenerMapping', { listenerId: item.listener_id, serviceId: item.service_id }) }}
              </span>
            </li>
          </ul>
        </div>

        <div v-if="reassigned.length" class="migration-block" data-testid="migration-section-reassigned">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionReassigned') }}</span>
            <BaseBadge tone="warning" mono size="sm">{{ reassigned.length }}</BaseBadge>
          </div>
          <ul class="migration-list">
            <li
              v-for="(item, idx) in reassigned"
              :key="`mig-reas-${item.service_id}-${idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <span class="migration-list__mono">
                  {{ t('settings.backup.migration.reassignedDetail', { sourceKind: kindLabel(item.source_kind), sourceId: item.source_id, serviceId: item.service_id }) }}
                </span>
              </div>
              <div v-if="item.reason" class="migration-list__meta">{{ item.reason }}</div>
            </li>
          </ul>
        </div>

        <div class="migration-block" data-testid="migration-section-unmapped">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionUnmapped') }}</span>
            <BaseBadge :tone="unmapped.length ? 'warning' : 'neutral'" mono size="sm">{{ unmapped.length }}</BaseBadge>
          </div>
          <ul v-if="unmapped.length" class="migration-list">
            <li
              v-for="(item, idx) in unmapped"
              :key="`mig-unmap-${item.source}-${item.field}-${idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <span class="migration-list__mono">{{ item.source || '—' }}</span>
                <BaseBadge v-if="item.service_id" tone="neutral" mono size="sm">
                  {{ t('settings.backup.migration.serviceRef', { id: item.service_id }) }}
                </BaseBadge>
                <BaseBadge tone="warning" size="sm">{{ t('settings.backup.report.preservedBadge') }}</BaseBadge>
              </div>
              <div class="migration-list__meta">
                <span v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: item.field }) }}</span>
                <code v-if="item.value !== undefined && item.value !== null && item.value !== ''" class="migration-list__value">{{ formatRawValue(item.value) }}</code>
                <span v-if="item.reason">{{ item.reason }}</span>
              </div>
            </li>
          </ul>
          <p v-else class="migration-empty">{{ t('settings.backup.report.empty') }}</p>
        </div>

        <div v-if="skipped.length" class="migration-block" data-testid="migration-section-skipped">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionSkipped') }}</span>
            <BaseBadge tone="danger" mono size="sm">{{ skipped.length }}</BaseBadge>
          </div>
          <ul class="migration-list">
            <li
              v-for="(item, idx) in skipped"
              :key="`mig-skip-${item.source}-${idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <span class="migration-list__mono">{{ item.source || '—' }}</span>
              </div>
              <div v-if="item.reason" class="migration-list__meta">{{ item.reason }}</div>
            </li>
          </ul>
        </div>

        <div v-if="warnings.length" class="migration-block" data-testid="migration-section-warnings">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.sectionWarnings') }}</span>
            <BaseBadge tone="warning" mono size="sm">{{ warnings.length }}</BaseBadge>
          </div>
          <ul class="migration-list">
            <li
              v-for="(item, idx) in warnings"
              :key="`mig-warn-${item.source}-${idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <span class="migration-list__mono">{{ item.source || '—' }}</span>
              </div>
              <div class="migration-list__meta">
                <span v-if="item.field">{{ t('settings.backup.report.fieldLabel', { field: item.field }) }}</span>
                <span v-if="item.reason">{{ item.reason }}</span>
              </div>
            </li>
          </ul>
        </div>

        <div v-if="increments.length" class="migration-block" data-testid="migration-section-increments">
          <div class="migration-block__head">
            <span>{{ t('settings.backup.migration.incrementsTitle', { count: increments.length }) }}</span>
            <BaseBadge tone="neutral" mono size="sm">{{ increments.length }}</BaseBadge>
          </div>
          <ul class="migration-list">
            <li
              v-for="(inc, idx) in increments"
              :key="`mig-inc-${inc.migrated_at || idx}`"
              class="migration-list__item"
            >
              <div class="migration-list__top">
                <span class="migration-list__mono">{{ formatTimestamp(inc.migrated_at) }}</span>
                <BaseBadge tone="primary" size="sm">
                  {{ t('settings.backup.resources.services') }}: {{ Number(inc.report?.services) || 0 }}
                </BaseBadge>
              </div>
              <div v-if="inc.backups?.archive" class="migration-list__meta">
                <span class="migration-list__mono">{{ inc.backups.archive }}</span>
              </div>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseBadge, BaseButton, BaseKeyValue, SectionCard, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'

const props = defineProps({
  record: { type: Object, default: null }
})

const { locale, t } = useI18n()
const expanded = ref(false)

const report = computed(() => {
  const raw = props.record?.report || {}
  return {
    http_rules: Number(raw.http_rules) || 0,
    l4_rules: Number(raw.l4_rules) || 0,
    access_services: Number(raw.access_services) || 0,
    services: Number(raw.services) || 0,
    web_services: Number(raw.web_services) || 0,
    port_services: Number(raw.port_services) || 0
  }
})

const converted = computed(() => Array.isArray(props.record?.report?.converted) ? props.record.report.converted : [])
const merged = computed(() => Array.isArray(props.record?.report?.merged) ? props.record.report.merged : [])
const managedListeners = computed(() => Array.isArray(props.record?.report?.managed_listeners) ? props.record.report.managed_listeners : [])
const reassigned = computed(() => Array.isArray(props.record?.report?.reassigned) ? props.record.report.reassigned : [])
const unmapped = computed(() => Array.isArray(props.record?.report?.unmapped) ? props.record.report.unmapped : [])
const skipped = computed(() => Array.isArray(props.record?.report?.skipped) ? props.record.report.skipped : [])
const warnings = computed(() => Array.isArray(props.record?.report?.warnings) ? props.record.report.warnings : [])
const increments = computed(() => Array.isArray(props.record?.increments) ? props.record.increments : [])
const totalIssues = computed(() => unmapped.value.length + skipped.value.length + warnings.value.length)

const metaItems = computed(() => {
  const items = [
    {
      key: 'migrated_at',
      label: t('settings.backup.migration.migratedAt'),
      value: formatTimestamp(props.record?.migrated_at)
    }
  ]
  if (props.record?.backups?.archive) {
    items.push({
      key: 'archive',
      label: t('settings.backup.migration.backupArchive'),
      value: props.record.backups.archive,
      mono: true,
      copy: true
    })
  }
  if (props.record?.backups?.database) {
    items.push({
      key: 'database',
      label: t('settings.backup.migration.backupDatabase'),
      value: props.record.backups.database,
      mono: true,
      copy: true
    })
  }
  return items
})

function kindLabel(kind) {
  const key = String(kind || '').trim().toLowerCase()
  const translated = t(`settings.backup.kinds.${key}`)
  return translated === `settings.backup.kinds.${key}` ? (key || '—') : translated
}

function formatRawValue(val) {
  if (typeof val === 'string') return val
  try {
    return JSON.stringify(val)
  } catch {
    return String(val)
  }
}

function formatTimestamp(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}
</script>

<style scoped>
.migration-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.migration-empty-state {
  padding: var(--space-3-5) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.migration-empty-state__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.migration-empty-state__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.6;
}

.migration-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.migration-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.migration-stat__label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.migration-stat__value {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.migration-stat__value--primary {
  color: var(--color-primary);
}

.migration-stat__value--warn {
  color: var(--color-warning-text);
}

.migration-traffic-note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.migration-actions {
  display: flex;
  justify-content: flex-start;
}

.migration-details {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

/* Quiet tinted groups — no bordered cards inside the section card. */
.migration-block {
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
}

.migration-block__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3-5) 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.migration-list {
  list-style: none;
  margin: 0;
  padding: var(--space-2-5) var(--space-3-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.migration-list__item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding-bottom: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
}

.migration-list__item:last-child {
  padding-bottom: 0;
  border-bottom: none;
}

.migration-list__top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
}

.migration-list__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  word-break: break-all;
}

.migration-list__arrow {
  color: var(--color-text-muted);
}

.migration-list__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.migration-list__value {
  font-family: var(--font-mono);
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  word-break: break-all;
}

.migration-empty {
  margin: 0;
  padding: var(--space-3) var(--space-3-5);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 720px) {
  .migration-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 480px) {
  .migration-stats {
    grid-template-columns: 1fr;
  }
}
</style>

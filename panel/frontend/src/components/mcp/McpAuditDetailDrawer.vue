<template>
  <BaseDrawer
    :model-value="Boolean(record)"
    :title="t('mcpCenter.audit.detailTitle')"
    size="md"
    mobile-full
    data-testid="mcp-audit-detail-drawer"
    @update:model-value="$emit('close')"
  >
    <div v-if="record" class="audit-detail">
      <div class="audit-detail__heading">
        <h3>{{ mcpAuditText(record.tool || actionText) }}</h3>
        <span :data-tone="auditStatusTone(record.status)" :title="record.status">
          {{ auditStatusLabel(record.status, t) }}
        </span>
      </div>
      <dl class="record-meta">
        <div v-for="item in metadata" :key="item.key">
          <dt>{{ t('mcpCenter.audit.meta.' + item.key) }}</dt>
          <dd>{{ mcpAuditText(item.value) }}</dd>
        </div>
      </dl>

      <section v-if="fieldTokens.length || record.before || record.after">
        <h4 v-if="record.before || record.after">{{ t('mcpCenter.audit.diffTitle') }}</h4>
        <p v-if="fieldTokens.length" class="field-list">
          {{ t('mcpCenter.audit.fieldsTitle') }} · <code>{{ fieldTokens.join(', ') }}</code>
        </p>
        <template v-if="record.before || record.after">
          <div v-for="side in ['before', 'after']" :key="side" class="diff" :data-side="side">
            <span>{{ t('mcpCenter.audit.' + side) }}</span>
            <pre tabindex="0"><code>{{ mcpAuditText(record[side]) || '—' }}</code></pre>
          </div>
        </template>
      </section>

      <details v-if="traceItems.length" open>
        <summary>{{ t('mcpCenter.audit.traceTitle') }}</summary>
        <dl>
          <div v-for="item in traceItems" :key="item.key">
            <dt>{{ t('mcpCenter.audit.' + item.key) }}</dt>
            <dd class="audit-trace">
              <CopyField :value="item.value" :label="t('mcpCenter.audit.' + item.key)" inline wrap />
              <BaseButton
                size="sm"
                variant="ghost"
                :data-testid="'mcp-trace-' + item.key"
                :aria-label="t('mcpCenter.audit.traceAria', { label: t('mcpCenter.audit.' + item.key), id: item.value })"
                @click="$emit('trace', item.value)"
              >
                <span class="i-ph-magnifying-glass" aria-hidden="true"></span>
                {{ t('mcpCenter.audit.traceBy') }}
              </BaseButton>
            </dd>
          </div>
        </dl>
      </details>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="$emit('close')">{{ t('common.close') }}</BaseButton>
      <BaseButton
        v-if="record?.service_id && record.tool !== 'service_delete'"
        variant="primary"
        :to="{ name: 'service-detail', params: { id: String(record.service_id) }, query: { tab: 'history' } }"
        data-testid="mcp-audit-detail-restore"
      >
        {{ t('mcpCenter.audit.restoreLink', { id: record.service_id }) }}
      </BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseDrawer, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime'
import { ACTION_KEYS, AUDIT_ADMIN_ACTION_KEYS, auditStatusLabel, auditStatusTone, mcpAuditText, splitList } from '../settings/mcpModel'

const props = defineProps({
  record: { type: Object, default: null },
  clientNameMap: { type: Object, default: () => ({}) }
})
defineEmits(['close', 'trace'])

const { t } = useI18n()
const fieldTokens = computed(() => splitList(props.record?.fields || '').map(field => {
  // The audit log stores the field name without its value.
  if (field === 'agent_id' || field === 'agent_ids') return t('mcpCenter.scope.agent_ids.label')
  if (field === 'entry_agent_id') return t('serviceCenter.fields.entryNode')
  if (field === 'service_agent_id') return t('serviceCenter.fields.serviceNode')
  return mcpAuditText(field)
}))
const actionText = computed(() => {
  const key = props.record?.action
  if (ACTION_KEYS.includes(key)) return t('mcpCenter.actions.' + key)
  if (AUDIT_ADMIN_ACTION_KEYS.includes(key)) return t('mcpCenter.audit.adminActions.' + key)
  return key || '—'
})
const metadata = computed(() => {
  const row = props.record || {}
  const name = props.clientNameMap[row.client_id] || row.client_name
  const date = new Date(row.created_at)
  const decision = ['allowed', 'denied'].includes(row.decision) ? t('mcpCenter.audit.' + row.decision) : row.decision
  return [
    { key: 'client', value: name && name !== row.client_id ? name + ' (' + row.client_id + ')' : row.client_id },
    { key: 'time', value: row.created_at && Number.isFinite(date.getTime()) ? formatPanelDateTime(date) + ' · ' + panelTimeZone.value : '' },
    { key: 'action', value: row.tool && row.action ? actionText.value : '' },
    { key: 'decision', value: decision },
    { key: 'actor', value: row.actor_id },
    { key: 'service', value: row.service_id ? '#' + row.service_id : '' }
  ].filter(item => item.value)
})
const traceItems = computed(() => [
  { key: 'receiptId', value: props.record?.receipt_id },
  { key: 'operationId', value: props.record?.operation_id },
  { key: 'sourceReceiptId', value: props.record?.source_receipt_id }
].filter(item => item.value && mcpAuditText(item.value) === String(item.value)))
</script>

<style scoped>
.audit-detail, dl, section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.audit-detail { gap: var(--space-5); }
.audit-detail__heading {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  flex-wrap: wrap;
}

h3, h4 { margin: 0; font-size: var(--text-base); font-weight: var(--font-semibold); }
h3 { font-family: var(--font-mono); }
dt, p, .diff span { font-size: var(--text-xs); color: var(--color-text-secondary); }
dd, p { margin: 0; }
[data-tone="danger"] { color: var(--color-danger-text); }
[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="info"] { color: var(--color-info-text); }
[data-tone="success"] { color: var(--color-success-text); }
.record-meta {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.audit-trace { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); }
.audit-trace .btn { color: var(--color-primary); margin-inline-start: auto; }
.diff[data-side="before"] pre { border-inline-start: 3px solid var(--color-border-default); }
.diff[data-side="after"] pre { border-inline-start: 3px solid var(--color-primary); }
summary { cursor: pointer; font-weight: var(--font-medium); padding-block: var(--space-2); }
summary:hover { color: var(--color-primary); }
details[open] summary { margin-bottom: var(--space-2); }
pre {
  max-height: 16rem;
  overflow: auto;
  margin: var(--space-1) 0 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font: var(--text-xs)/1.65 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 399px) {
  .audit-trace { flex-direction: column; align-items: flex-start; gap: 0; }
  .audit-trace .btn { margin-inline-start: 0; padding-inline: 0; min-height: 2.25rem; }
}

@media (max-width: 365px) {
  .record-meta { grid-template-columns: minmax(0, 1fr); }
}
</style>

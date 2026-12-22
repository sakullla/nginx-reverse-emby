<template>
  <BaseDrawer
    :model-value="Boolean(record)"
    :title="t('mcpCenter.audit.detailTitle')"
    :subtitle="t('mcpCenter.audit.detailSubtitle')"
    size="lg"
    data-testid="mcp-audit-detail-drawer"
    @update:model-value="$emit('close')"
  >
    <template v-if="record">
      <div class="mcp-audit-detail">
        <div class="mcp-audit-detail__summary">
          <code class="mcp-audit-detail__tool">{{ record.tool || record.action }}</code>
          <div class="mcp-audit-detail__badges">
            <BaseBadge :tone="statusTone(record.status)" dot>{{ record.status || '—' }}</BaseBadge>
            <BaseBadge v-if="record.decision" :tone="decisionTone(record.decision)">{{ record.decision }}</BaseBadge>
          </div>
        </div>

        <dl class="mcp-audit-detail__meta">
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.tool') }}</dt>
            <dd><code>{{ record.tool || '—' }}</code></dd>
          </div>
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.action') }}</dt>
            <dd>{{ actionText(record.action) }}</dd>
          </div>
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.client') }}</dt>
            <dd>{{ clientDisplay }}</dd>
          </div>
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.actor') }}</dt>
            <dd><code>{{ record.actor_id || '—' }}</code></dd>
          </div>
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.time') }}</dt>
            <dd>{{ formatDate(record.created_at) }}</dd>
          </div>
          <div class="mcp-audit-detail__meta-item">
            <dt>{{ t('mcpCenter.audit.meta.service') }}</dt>
            <dd>{{ record.service_id ? `#${record.service_id}` : '—' }}</dd>
          </div>
        </dl>

        <section v-if="hasTrace" class="mcp-audit-detail__section">
          <h4 class="mcp-audit-detail__heading">{{ t('mcpCenter.audit.traceTitle') }}</h4>
          <div class="mcp-audit-detail__trace-list">
            <div v-if="record.receipt_id" class="mcp-audit-detail__trace-row">
              <span class="mcp-audit-detail__trace-label">{{ t('mcpCenter.audit.receiptId') }}</span>
              <CopyField :value="record.receipt_id" :label="t('mcpCenter.audit.receiptId')" />
            </div>
            <div v-if="record.operation_id" class="mcp-audit-detail__trace-row">
              <span class="mcp-audit-detail__trace-label">{{ t('mcpCenter.audit.operationId') }}</span>
              <CopyField :value="record.operation_id" :label="t('mcpCenter.audit.operationId')" />
            </div>
            <div v-if="record.source_receipt_id" class="mcp-audit-detail__trace-row">
              <span class="mcp-audit-detail__trace-label">{{ t('mcpCenter.audit.sourceReceiptId') }}</span>
              <CopyField :value="record.source_receipt_id" :label="t('mcpCenter.audit.sourceReceiptId')" />
            </div>
          </div>
        </section>

        <section v-if="fieldTokens.length" class="mcp-audit-detail__section">
          <h4 class="mcp-audit-detail__heading">{{ t('mcpCenter.audit.fieldsTitle') }}</h4>
          <div class="mcp-audit-detail__fields">
            <BaseBadge v-for="field in fieldTokens" :key="field" tone="neutral" mono size="md">
              {{ field }}
            </BaseBadge>
          </div>
        </section>

        <section class="mcp-audit-detail__section">
          <h4 class="mcp-audit-detail__heading">{{ t('mcpCenter.audit.diffTitle') }}</h4>
          <div v-if="record.before || record.after" class="mcp-audit-detail__diff">
            <div class="mcp-audit-detail__diff-box">
              <span class="mcp-audit-detail__diff-label">{{ t('mcpCenter.audit.before') }}</span>
              <pre class="mcp-audit-detail__pre"><code>{{ record.before || '—' }}</code></pre>
            </div>
            <div class="mcp-audit-detail__diff-box mcp-audit-detail__diff-box--after">
              <span class="mcp-audit-detail__diff-label">{{ t('mcpCenter.audit.after') }}</span>
              <pre class="mcp-audit-detail__pre"><code>{{ record.after || '—' }}</code></pre>
            </div>
          </div>
          <p v-else class="mcp-audit-detail__empty">{{ t('mcpCenter.audit.noDiff') }}</p>
        </section>
      </div>
    </template>

    <template #footer>
      <BaseButton
        v-if="record?.service_id"
        variant="primary"
        :to="{ name: 'service-detail', params: { id: String(record.service_id) }, query: { tab: 'history' } }"
        data-testid="mcp-audit-detail-restore"
      >
        {{ t('mcpCenter.audit.restoreLink', { id: record.service_id }) }}
      </BaseButton>
      <BaseButton variant="secondary" @click="$emit('close')">
        {{ t('common.close') }}
      </BaseButton>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton, BaseDrawer, CopyField } from '../base'
import { useI18n } from '../../i18n'
import { auditStatusTone, splitList } from '../settings/mcpModel'

const props = defineProps({
  record: { type: Object, default: null },
  clientNameMap: { type: Object, default: () => ({}) }
})

defineEmits(['close'])

const { t, locale } = useI18n()

const hasTrace = computed(() =>
  Boolean(props.record?.receipt_id || props.record?.operation_id || props.record?.source_receipt_id)
)

const fieldTokens = computed(() => splitList(props.record?.fields || ''))

const clientDisplay = computed(() => {
  const id = props.record?.client_id
  if (!id) return '—'
  const name = props.clientNameMap?.[id]
  return name ? `${name} (${id})` : id
})

function actionText(action) {
  if (!action) return '—'
  const key = `mcpCenter.actions.${action}`
  const translated = t(key)
  if (translated !== key) return translated
  const adminKey = `mcpCenter.audit.adminActions.${action}`
  const adminTranslated = t(adminKey)
  return adminTranslated !== adminKey ? adminTranslated : action
}

function statusTone(status) {
  return auditStatusTone(status)
}

function decisionTone(decision) {
  if (decision === 'allowed') return 'success'
  if (decision === 'denied') return 'danger'
  return 'neutral'
}

function formatDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN')
}
</script>

<style scoped>
.mcp-audit-detail {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-audit-detail__summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.mcp-audit-detail__tool {
  font-family: var(--font-mono);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.mcp-audit-detail__badges {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.mcp-audit-detail__meta {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.mcp-audit-detail__meta-item {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.mcp-audit-detail__meta-item dt {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.mcp-audit-detail__meta-item dd {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.mcp-audit-detail__meta-item code {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.mcp-audit-detail__section {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.mcp-audit-detail__heading {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--color-text-tertiary);
}

.mcp-audit-detail__trace-list {
  display: grid;
  gap: var(--space-2-5);
}

.mcp-audit-detail__trace-row {
  display: grid;
  gap: var(--space-1);
}

.mcp-audit-detail__trace-label {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.mcp-audit-detail__fields {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.mcp-audit-detail__diff {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
  gap: var(--space-3);
}

.mcp-audit-detail__diff-box {
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-audit-detail__diff-box--after {
  border-color: var(--color-primary-subtle);
}

.mcp-audit-detail__diff-label {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
}

.mcp-audit-detail__pre {
  margin: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-primary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.mcp-audit-detail__empty {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}
</style>

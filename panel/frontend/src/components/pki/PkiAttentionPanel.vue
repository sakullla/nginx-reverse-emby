<template>
  <section v-if="alerts.length" :aria-label="t('infra.pki.alertsHeading')" class="pki-attention">
    <ul class="pki-alerts">
      <li v-for="alert in alerts" :key="alertField(alert, 'id')" data-test="alert-row">
        <PkiStatusBadge :status="alertField(alert, 'level')" :label="alertLevelLabel(alertField(alert, 'level'))" />
        <div class="pki-alert__body">
          <strong>{{ alertKindLabel(alertField(alert, 'kind')) }}</strong>
          <span v-if="alertField(alert, 'reason')">{{ reasonLabel(alertField(alert, 'reason')) }}</span>
        </div>
        <button
          v-if="alert.relatedIdentity || alert.relatedAuthority"
          type="button"
          class="pki-alert__link"
          data-test="alert-target"
          @click="alert.relatedIdentity ? $emit('inspect', alert.relatedIdentity) : $emit('trust')"
        >
          {{ alert.object_label }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </button>
        <span v-else>{{ alert.object_label || alert.object_type_label }}</span>
        <time v-if="alertField(alert, 'last_seen')">{{ formatDate(alertField(alert, 'last_seen')) }}</time>
      </li>
    </ul>
    <ListPagination
      v-if="alertTotal > pageSize"
      data-test="alert-pagination"
      :page="alertPage"
      :page-size="pageSize"
      :total="alertTotal"
      @update:page="$emit('update:alertPage', $event)"
    />
  </section>

  <section v-if="operations.length" class="pki-operations">
    <h2>{{ t('infra.pki.inProgressHeading') }}</h2>
    <ResourceList :aria-label="t('infra.pki.inProgressHeading')">
      <ResourceRow
        v-for="operation in operations"
        :key="operation.id"
        data-test="operation-row"
        class="pki-op"
      >
        <template #title>
          <strong class="pki-row__title">{{ operationLabel(operation.kind) }}</strong>
        </template>
        <template #subtitle>
          <span :title="operation.target_id || operation.id">{{ operationTargetLabel(operation) }}</span>
          <span v-if="phaseLabel(operation.phase)"> · {{ phaseLabel(operation.phase) }}</span>
          <span v-if="operation.last_error" class="danger-text"> · {{ operation.last_error }}</span>
          <span v-if="operationErrors[operation.id]" class="danger-text"> · {{ t('infra.pki.opFetchError') }}</span>
        </template>
        <template #status>
          <PkiStatusBadge :status="operation.state" :label="operationStateLabel(operation.state)" />
        </template>
        <template #actions>
          <BaseButton
            variant="ghost"
            size="sm"
            @click="$emit('refresh-operation', operation.id)"
          >{{ t('infra.pki.opRefreshBtn') }}</BaseButton>
          <BaseButton
            v-if="operation.terminal || operationErrors[operation.id]?.status === 404"
            variant="ghost"
            size="sm"
            @click="$emit('forget-operation', operation.id)"
          >{{ t('infra.pki.opForgetBtn') }}</BaseButton>
        </template>
      </ResourceRow>
    </ResourceList>

    <ListPagination
      v-if="operationTotal > pageSize"
      data-test="operation-pagination"
      :page="operationPage"
      :page-size="pageSize"
      :total="operationTotal"
      @update:page="$emit('update:operationPage', $event)"
    />
  </section>
</template>

<script setup>
import BaseButton from '../base/BaseButton.vue'
import ListPagination from '../common/ListPagination.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n'

defineProps({
  alerts: { type: Array, default: () => [] },
  alertPage: { type: Number, default: 1 },
  alertTotal: { type: Number, default: 0 },
  operations: { type: Array, default: () => [] },
  operationPage: { type: Number, default: 1 },
  operationTotal: { type: Number, default: 0 },
  operationErrors: { type: Object, default: () => ({}) },
  pageSize: { type: Number, default: 5 },
  alertField: { type: Function, required: true },
  alertLevelLabel: { type: Function, required: true },
  alertKindLabel: { type: Function, required: true },
  operationLabel: { type: Function, required: true },
  operationTargetLabel: { type: Function, default: (operation) => operation?.target_id || operation?.id || '—' },
  operationStateLabel: { type: Function, required: true },
  phaseLabel: { type: Function, default: (phase) => phase || '' },
  reasonLabel: { type: Function, default: (reason) => reason || '' },
  formatDate: { type: Function, required: true },
})

defineEmits([
  'inspect',
  'trust',
  'refresh-operation',
  'forget-operation',
  'update:alertPage',
  'update:operationPage',
])

const { t } = useI18n()
</script>

<style scoped>
.pki-alerts {
  margin: 0;
  padding: 0 var(--space-4);
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: none;
}

.pki-alerts li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(7rem, 20%) auto;
  align-items: center;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  gap: var(--space-3);
  padding-block: var(--space-3);
  overflow-wrap: anywhere;
}
.pki-alerts li + li { border-top: 1px solid var(--color-border-subtle); }
.pki-alert__body { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-2); }
.pki-alert__body strong { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.pki-alert__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  background: none;
  border: none;
  color: var(--color-primary);
  font: inherit;
  cursor: pointer;
  padding: 0;
  text-align: start;
  min-height: 2rem;
  overflow-wrap: anywhere;
}
.pki-alert__link:hover { text-decoration: underline; }
.pki-alert__link span { flex-shrink: 0; }
.pki-alerts time { font-size: var(--text-xs); font-variant-numeric: tabular-nums; }
.pki-operations, .pki-attention { display: grid; min-width: 0; gap: var(--space-2); }
.pki-operations h2 { margin: 0; font-size: var(--text-base); color: var(--color-text-primary); }
.pki-row__title { font-weight: var(--font-semibold); color: var(--color-text-primary); overflow-wrap: anywhere; }
.pki-op :deep(.resource-row__subtitle) { white-space: normal; display: block; overflow-wrap: anywhere; }
.danger-text { color: var(--color-danger-text); }

@media (max-width: 720px) {
  .pki-alerts { padding-inline: var(--space-3); }
  .pki-alerts li { grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-1) var(--space-2); }
  .pki-alerts li > .status-pill { grid-area: 1 / 2; justify-self: end; }
  .pki-alert__body { display: contents; }
  .pki-alert__body strong { grid-area: 1 / 1; }
  .pki-alert__body span { grid-column: 1 / -1; }
  .pki-alerts time { justify-self: end; font-size: var(--text-xs); }
  .pki-op :deep(.resource-row__actions) { flex-basis: 100%; justify-content: flex-start; }
}
</style>

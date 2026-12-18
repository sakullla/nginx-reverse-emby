<template>
  <PkiSection
    :title="t('infra.pki.attentionTitle')"
    :description="t('infra.pki.attentionDesc')"
    tone="attention"
    :aria-label="t('infra.pki.attentionAria')"
    collapsible
    storage-key="nre.pki.section.attention"
  >
    <template #actions>
      <BaseButton variant="secondary" size="sm" @click="$emit('rotate-ca')">
        <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
        {{ t('infra.pki.rotateCaBtn') }}
      </BaseButton>
      <BaseButton variant="danger-soft" size="sm" @click="$emit('emergency-ca')">
        <span class="i-ph-warning" aria-hidden="true"></span>
        {{ t('infra.pki.emergencyCaBtn') }}
      </BaseButton>
    </template>

    <div class="pki-attention">
      <div class="pki-attention__block">
        <div class="pki-attention__block-head">
          <h3>{{ t('infra.pki.alertsHeading') }}</h3>
          <BaseBadge :tone="alerts.length ? 'warning' : 'neutral'" size="sm">{{ alertTotal || alerts.length }}</BaseBadge>
        </div>

        <ResourceList v-if="alerts.length" :aria-label="t('infra.pki.alertsHeading')">
          <ResourceRow
            v-for="alert in alerts"
            :key="alertField(alert, 'id')"
            data-test="alert-row"
            class="pki-alert"
            :class="`pki-alert--${String(alertField(alert, 'level')).toLowerCase()}`"
          >
            <template #leading>
              <span class="i-ph-warning-circle pki-alert__icon"></span>
            </template>
            <template #title>
              <strong class="pki-row__title" :title="alertKindLabel(alertField(alert, 'kind'))">{{ alertKindLabel(alertField(alert, 'kind')) }}</strong>
            </template>
            <template #badges>
              <PkiStatusBadge :status="alertField(alert, 'level')" :label="alertLevelLabel(alertField(alert, 'level'))" dot />
            </template>
            <template #subtitle>
              {{ reasonLabel(alertField(alert, 'reason')) || t('infra.pki.noReasonProvided') }}
            </template>
            <template #meta>
              <span class="pki-row__object" :title="alert.object_label || ''">
                {{ alert.object_type_label || t('infra.pki.relatedObjectFallback') }} · {{ alert.object_label || '—' }}
              </span>
              <time class="pki-row__time">{{ formatDate(alertField(alert, 'last_seen')) }}</time>
            </template>
          </ResourceRow>
        </ResourceList>
        <p v-else class="pki-attention__clear">
          <span class="i-ph-check-circle" aria-hidden="true"></span>
          {{ t('infra.pki.alertsEmpty') }}
        </p>

        <ListPagination
          v-if="alertTotal > pageSize"
          data-test="alert-pagination"
          :page="alertPage"
          :page-size="pageSize"
          :total="alertTotal"
          @update:page="$emit('update:alertPage', $event)"
        />
      </div>

      <div v-if="operations.length" class="pki-attention__block">
        <div class="pki-attention__block-head">
          <div>
            <h3>{{ t('infra.pki.inProgressHeading') }}</h3>
            <p>{{ t('infra.pki.inProgressDesc') }}</p>
          </div>
          <BaseBadge tone="primary" size="sm">{{ operationTotal }}</BaseBadge>
        </div>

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
      </div>
    </div>
  </PkiSection>
</template>

<script setup>
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import ListPagination from '../common/ListPagination.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import PkiSection from './PkiSection.vue'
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
  'rotate-ca',
  'emergency-ca',
  'refresh-operation',
  'forget-operation',
  'update:alertPage',
  'update:operationPage',
])

const { t } = useI18n()
</script>

<style scoped>
.pki-attention {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.pki-attention__block {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.pki-attention__block-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.pki-attention__block-head h3 {
  margin: 0 0 0.15rem;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.pki-attention__block-head p {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.pki-attention__clear {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-success-soft, var(--color-bg-subtle));
  color: var(--color-success-text, var(--color-text-secondary));
  font-size: var(--text-sm);
}

.pki-alert__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.pki-alert--critical :deep(.resource-row__leading),
.pki-alert--failed_closed :deep(.resource-row__leading) {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.pki-alert--warning :deep(.resource-row__leading) {
  background: var(--color-warning-soft, var(--color-bg-subtle));
  color: var(--color-warning-text, var(--color-warning));
}

.pki-row__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.pki-row__object {
  min-width: 0;
  max-width: 18rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--text-xs);
}

.pki-row__time {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.danger-text {
  color: var(--color-danger-text) !important;
  overflow-wrap: anywhere;
}
</style>

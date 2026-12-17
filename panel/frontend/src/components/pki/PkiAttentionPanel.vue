<template>
  <PkiSection
    :title="t('infra.pki.attentionTitle')"
    :description="t('infra.pki.attentionDesc')"
    :eyebrow="t('infra.pki.attentionEyebrow')"
    tone="attention"
    :aria-label="t('infra.pki.attentionAria')"
    collapsible
    storage-key="nre.pki.section.attention"
  >
    <template #actions>
      <BaseButton variant="secondary" size="sm" @click="$emit('rotate-ca')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <polyline points="23 4 23 10 17 10"/>
          <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/>
        </svg>
        {{ t('infra.pki.rotateCaBtn') }}
      </BaseButton>
      <BaseButton variant="danger-soft" size="sm" @click="$emit('emergency-ca')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
          <line x1="12" y1="9" x2="12" y2="13"/>
          <line x1="12" y1="17" x2="12.01" y2="17"/>
        </svg>
        {{ t('infra.pki.emergencyCaBtn') }}
      </BaseButton>
    </template>

    <div class="pki-attention">
      <div class="pki-attention__block">
        <div class="pki-attention__block-head">
          <h3>{{ t('infra.pki.alertsHeading') }}</h3>
          <BaseBadge :tone="alerts.length ? 'warning' : 'neutral'" size="sm">{{ alerts.length }}</BaseBadge>
        </div>

        <div v-if="alerts.length" class="pki-stack">
          <article
            v-for="alert in alerts"
            :key="alertField(alert, 'id')"
            data-test="alert-row"
            class="pki-alert"
            :class="`pki-alert--${String(alertField(alert, 'level')).toLowerCase()}`"
          >
            <div class="pki-alert__title">
              <PkiStatusBadge :status="alertField(alert, 'level')" :label="alertLevelLabel(alertField(alert, 'level'))" dot />
              <strong :title="alertKindLabel(alertField(alert, 'kind'))">{{ alertKindLabel(alertField(alert, 'kind')) }}</strong>
            </div>
            <p class="pki-alert__reason">{{ reasonLabel(alertField(alert, 'reason')) || t('infra.pki.noReasonProvided') }}</p>
            <div class="pki-alert__meta">
              <BaseBadge tone="neutral" subtone="secondary" size="sm">{{ alert.object_type_label || t('infra.pki.relatedObjectFallback') }}</BaseBadge>
              <span class="pki-alert__object" :title="alert.object_label || ''">{{ alert.object_label || '—' }}</span>
              <time class="pki-alert__time">{{ formatDate(alertField(alert, 'last_seen')) }}</time>
            </div>
          </article>
        </div>
        <div v-else class="pki-empty">
          <div class="pki-empty__icon" aria-hidden="true">✓</div>
          <p>{{ t('infra.pki.alertsEmpty') }}</p>
        </div>

        <ListPagination
          v-if="alertTotal > pageSize"
          data-test="alert-pagination"
          :page="alertPage"
          :page-size="pageSize"
          :total="alertTotal"
          @update:page="$emit('update:alertPage', $event)"
        />
      </div>

      <div v-if="operations.length" class="pki-attention__block pki-attention__block--ops">
        <div class="pki-attention__block-head">
          <div>
            <h3>{{ t('infra.pki.inProgressHeading') }}</h3>
            <p>{{ t('infra.pki.inProgressDesc') }}</p>
          </div>
          <BaseBadge tone="primary" size="sm">{{ operationTotal }}</BaseBadge>
        </div>

        <div class="pki-stack">
          <article v-for="operation in operations" :key="operation.id" data-test="operation-row" class="pki-op">
            <div class="pki-op__top">
              <div class="pki-op__main">
                <strong>{{ operationLabel(operation.kind) }}</strong>
                <span :title="operation.target_id || operation.id">{{ operationTargetLabel(operation) }}</span>
              </div>
              <PkiStatusBadge :status="operation.state" :label="operationStateLabel(operation.state)" />
            </div>
            <div v-if="operation.phase || operation.last_error || operationErrors[operation.id]" class="pki-op__state">
              <span v-if="phaseLabel(operation.phase)" class="pki-op__phase">{{ phaseLabel(operation.phase) }}</span>
              <span v-if="operation.last_error" class="danger-text">{{ operation.last_error }}</span>
              <span v-if="operationErrors[operation.id]" class="danger-text">{{ t('infra.pki.opFetchError') }}</span>
            </div>
            <div class="pki-op__actions">
              <BaseButton
                variant="secondary"
                size="sm"
                @click="$emit('refresh-operation', operation.id)"
              >{{ t('infra.pki.opRefreshBtn') }}</BaseButton>
              <BaseButton
                v-if="operation.terminal || operationErrors[operation.id]?.status === 404"
                variant="ghost"
                size="sm"
                @click="$emit('forget-operation', operation.id)"
              >{{ t('infra.pki.opForgetBtn') }}</BaseButton>
            </div>
          </article>
        </div>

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

.pki-attention__block-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  margin-bottom: var(--space-3);
}

.pki-attention__block-head h3 {
  margin: 0 0 0.15rem;
  font-size: var(--text-base);
  color: var(--color-text-primary);
}

.pki-attention__block-head p {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.pki-attention__block--ops {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.pki-stack {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.pki-alert,
.pki-op {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-bg-subtle) 40%, var(--color-bg-surface));
}

.pki-alert--critical,
.pki-alert--failed_closed {
  border-color: color-mix(in srgb, var(--color-danger) 40%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-danger) 5%, var(--color-bg-surface));
}

.pki-alert--warning {
  border-color: color-mix(in srgb, var(--color-warning) 40%, var(--color-border-default));
}

.pki-alert__title,
.pki-op__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.pki-alert__title {
  justify-content: flex-start;
  flex-wrap: wrap;
}

.pki-alert__title strong,
.pki-op__main strong {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
}

.pki-alert__reason {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.45;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}

.pki-alert__meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.pki-alert__object {
  min-width: 0;
  flex: 1 1 8rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
}

.pki-alert__time {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
  margin-left: auto;
}

.pki-op__main {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
}

.pki-op__main span,
.pki-op__phase {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.pki-op__state {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
}

.pki-op__actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.pki-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  padding: var(--space-6) var(--space-4);
  color: var(--color-text-tertiary);
  text-align: center;
}

.pki-empty__icon {
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-full);
  display: grid;
  place-items: center;
  background: color-mix(in srgb, var(--color-success) 12%, var(--color-bg-subtle));
  color: var(--color-success);
  font-weight: 700;
}

.pki-empty p {
  margin: 0;
  font-size: var(--text-sm);
}

.danger-text {
  color: var(--color-danger) !important;
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

@media (max-width: 760px) {
  .pki-alert__time {
    margin-left: 0;
  }
}
</style>

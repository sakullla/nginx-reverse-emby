<template>
  <div class="attention-list" data-testid="attention-list">
    <ul v-if="items.length" class="attention-list__rows" :aria-label="t('overview.attentionList.ariaLabel')">
      <li
        v-for="item in items"
        :key="item.key"
        class="attention-row"
        :class="`attention-row--${item.severity}`"
        :data-testid="`attention-${item.key}`"
        :data-severity="item.severity"
      >
        <span class="attention-row__icon" aria-hidden="true">
          <span :class="ICONS[item.key] || 'i-ph-warning'"></span>
        </span>
        <span class="attention-row__text">
          <span class="attention-row__severity-tag" aria-hidden="true">{{ t(`overview.attentionList.severity.${item.severity}`) }}</span>
          <span class="visually-hidden">{{ t('overview.attentionList.severityPrefix', { label: t(`overview.attentionList.severity.${item.severity}`) }) }}</span>
          <strong class="attention-row__title tabular-nums">{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</strong>
          <span class="attention-row__impact tabular-nums">{{ impactText(item) }}</span>
        </span>
        <BaseButton
          :to="item.to"
          variant="secondary"
          size="sm"
          class="attention-row__action"
          :aria-label="t(`overview.attentionList.items.${item.key}.action`)"
          :data-testid="`attention-action-${item.key}`"
        >
          <span class="attention-row__action-label">{{ t(`overview.attentionList.items.${item.key}.action`) }}</span>
          <span class="i-ph-arrow-right attention-row__arrow" aria-hidden="true"></span>
        </BaseButton>
      </li>
    </ul>

    <div v-if="error" class="attention-row attention-row--error" data-testid="attention-error" role="alert">
      <span class="attention-row__icon" aria-hidden="true">
        <span class="i-ph-cloud-slash"></span>
      </span>
      <span class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__impact">{{ t('overview.attentionList.errorHint') }}</span>
      </span>
      <BaseButton
        variant="secondary"
        size="sm"
        class="attention-row__action"
        data-testid="attention-retry"
        :loading="retrying"
        @click="emit('retry')"
      >
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div
      v-else-if="loading && !items.length"
      class="attention-list__loading"
      role="status"
      :aria-label="t('overview.attentionList.loading')"
      data-testid="attention-loading"
    >
      <span class="attention-list__shimmer"></span>
      <span class="attention-list__shimmer attention-list__shimmer--short"></span>
    </div>
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

defineProps({
  // Rows from buildAttentionItems(): already sorted by severity.
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()

const ICONS = {
  offline: 'i-ph-wifi-slash',
  blocked: 'i-ph-prohibit',
  sync: 'i-ph-arrows-clockwise',
  services: 'i-ph-warning-circle',
  upgrade: 'i-ph-arrow-circle-up',
  certs: 'i-ph-clock-countdown'
}

function impactText(item) {
  if (item.affected > 0) return t('overview.attentionList.affects', { count: item.affected })
  return t(`overview.attentionList.items.${item.key}.hint`)
}
</script>

<style scoped>
.attention-list__rows {
  margin: 0;
  padding: var(--space-2-5) var(--space-3-5);
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.attention-row {
  --row-tone: var(--color-info-text, var(--color-info));
  --row-tone-soft: var(--color-info-soft, var(--color-info-subtle));
  --row-tone-border: var(--color-info-border);
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 3.25rem;
  padding: var(--space-2) var(--space-3);
  box-sizing: border-box;
  border: 1px solid transparent;
  border-radius: var(--radius-lg);
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.attention-row:hover {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
}

.attention-row--danger {
  --row-tone: var(--color-danger-text, var(--color-danger));
  --row-tone-soft: var(--color-danger-soft, var(--color-danger-subtle));
  --row-tone-border: var(--color-danger-border);
}

.attention-row--warning,
.attention-row--error {
  --row-tone: var(--color-warning-text, var(--color-warning));
  --row-tone-soft: var(--color-warning-soft, var(--color-warning-subtle));
  --row-tone-border: var(--color-warning-border);
}

.attention-row--error {
  margin: var(--space-2-5) var(--space-3-5);
  border-color: var(--row-tone-border);
  background: color-mix(in srgb, var(--row-tone-soft) 50%, var(--color-bg-surface));
}

.attention-row__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  border: 1px solid var(--row-tone-border);
  border-radius: var(--radius-control);
  background: var(--row-tone-soft);
  color: var(--row-tone);
}

.attention-row__icon > span {
  width: 1.2rem;
  height: 1.2rem;
}

.attention-row__text {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  column-gap: var(--space-2);
  row-gap: 2px;
  flex: 1;
  min-width: 0;
}

.attention-row__severity-tag {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 var(--space-2);
  border: 1px solid var(--row-tone-border);
  border-radius: var(--radius-full);
  background: var(--row-tone-soft);
  color: var(--row-tone);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  white-space: nowrap;
  flex-shrink: 0;
}

.attention-row__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.attention-row__impact {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.attention-row__action {
  flex-shrink: 0;
}

.attention-row__arrow {
  width: 0.875rem;
  height: 0.875rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.attention-row:hover .attention-row__arrow {
  transform: translateX(2px);
}

.attention-list__loading {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-4) var(--space-6);
}

.attention-list__shimmer {
  display: block;
  height: 0.875rem;
  width: 60%;
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
}

.attention-list__shimmer--short {
  width: 35%;
}

.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (max-width: 640px) {
  .attention-list__rows {
    padding: var(--space-2);
  }

  .attention-row {
    align-items: flex-start;
    gap: var(--space-2-5);
    padding: var(--space-2-5) var(--space-2);
  }

  .attention-row__text {
    flex-direction: column;
    align-items: flex-start;
  }

  /* Icon-only action on phones; the label stays as aria-label. */
  .attention-row__action-label {
    display: none;
  }

  .attention-row__action {
    align-self: center;
    width: var(--control-height-icon, 2.25rem);
    padding-inline: 0;
    justify-content: center;
  }

  .attention-row--error {
    flex-wrap: wrap;
    margin: var(--space-2);
  }
}
</style>

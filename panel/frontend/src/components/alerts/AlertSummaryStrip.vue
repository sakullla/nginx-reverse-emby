<template>
  <section class="alert-summary-strip" :aria-label="t('settings.alerts.pageTitle')" data-testid="alert-summary-strip">
    <button
      v-for="metric in metrics"
      :key="metric.key"
      type="button"
      class="summary-card"
      :class="{ 'summary-card--danger': metric.tone === 'danger' }"
      :data-tone="metric.tone"
      :data-testid="'alert-summary-' + metric.key"
      :aria-pressed="active === metric.key"
      :aria-busy="metric.loading"
      :title="metric.title"
      @click="emit(metric.event)"
    >
      <span class="summary-card__icon" aria-hidden="true">
        <span :class="metric.icon"></span>
      </span>
      <span class="summary-card__body">
        <span class="summary-card__label">{{ metric.title }}</span>
        <span class="summary-card__numbers">
          <strong class="summary-card__value">{{ metric.count ?? (metric.loading ? '…' : '—') }}</strong>
          <span v-if="metric.count != null && metric.total != null" class="summary-card__total">/ {{ metric.total }}</span>
          <span v-if="metric.hint" class="summary-card__hint">{{ metric.hint }}</span>
        </span>
      </span>
      <span class="i-ph-caret-right summary-card__arrow" aria-hidden="true"></span>
    </button>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  active: { type: String, default: '' },
  enabledRulesCount: { type: Number, default: null },
  totalRulesCount: { type: Number, default: null },
  firingCount: { type: Number, default: null },
  failed24hCount: { type: Number, default: null },
  enabledChannelsCount: { type: Number, default: null },
  totalChannelsCount: { type: Number, default: null },
  rulesLoading: Boolean,
  channelsLoading: Boolean,
  failuresLoading: Boolean,
  failuresError: Boolean,
  serviceId: { type: String, default: '' }
})

const emit = defineEmits(['select-rules', 'select-firing', 'select-failed', 'select-channels', 'retry-failed'])
const { t } = useI18n()
const metrics = computed(() => [
  {
    key: 'rules', event: 'select-rules', title: t('settings.alerts.summary.enabledRules'), icon: 'i-ph-sliders-horizontal',
    count: props.enabledRulesCount, total: props.totalRulesCount, loading: props.rulesLoading
  },
  {
    key: 'firing', event: 'select-firing', title: t('settings.alerts.summary.firingNow'), icon: 'i-ph-bell-ringing',
    count: props.firingCount, tone: props.firingCount > 0 ? 'danger' : '', loading: props.rulesLoading
  },
  {
    key: 'failed', event: props.failuresError ? 'retry-failed' : 'select-failed',
    title: t('settings.alerts.summary.failed24h'), icon: props.failuresError ? 'i-ph-arrow-clockwise' : 'i-ph-warning-circle',
    count: props.failed24hCount, tone: props.failed24hCount > 0 || props.failuresError ? 'warning' : '',
    loading: props.failuresLoading, hint: props.failuresError ? t('common.retry') : (props.serviceId ? '#' + props.serviceId : '')
  },
  {
    key: 'channels', event: 'select-channels', title: t('settings.alerts.summary.activeChannels'), icon: 'i-ph-paper-plane-tilt',
    count: props.enabledChannelsCount, total: props.totalChannelsCount, loading: props.channelsLoading
  }
])
</script>

<style scoped>
.alert-summary-strip {
  container: alert-summary / inline-size;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  min-width: 0;
  overflow: hidden;
  background: var(--color-border-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: none;
}
.summary-card {
  --ink: var(--color-primary);
  --wash: var(--color-primary-50);
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-3-5) var(--space-4);
  border: 0;
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}
.summary-card--danger { --ink: var(--color-danger-text); --wash: var(--color-danger-soft); }
.summary-card[data-tone="warning"] { --ink: var(--color-warning-text); --wash: var(--color-warning-soft); }
.summary-card:hover { background: var(--color-bg-hover); }
.summary-card:focus-visible { z-index: 1; outline: 2px solid var(--color-focus-ring); outline-offset: -3px; }
.summary-card[aria-pressed="true"] { background: var(--wash); box-shadow: inset 0 -2px var(--ink); }
.summary-card__icon {
  flex-shrink: 0;
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-md);
  font-size: 1.125rem;
  color: var(--color-text-secondary);
  background: var(--color-bg-sunken);
}
.summary-card:is(.summary-card--danger, [data-tone="warning"], [aria-pressed="true"]) .summary-card__icon { color: var(--ink); background: var(--wash); }
.summary-card__body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); min-width: 0; }
.summary-card__label { font-size: var(--text-xs); color: var(--color-text-secondary); line-height: 1.35; }
.summary-card__numbers {
  display: flex;
  gap: var(--space-1-5);
  flex-wrap: wrap;
  align-items: baseline;
  min-width: 0;
  font-variant-numeric: tabular-nums;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.1;
}
.summary-card__value { color: var(--color-text-primary); font-size: 1.375rem; font-weight: var(--font-semibold); }
.summary-card:is(.summary-card--danger, [data-tone="warning"]) .summary-card__value { color: var(--ink); }
.summary-card__hint { min-width: 0; max-width: 100%; font-size: var(--text-xs); overflow-wrap: break-word; word-break: normal; }
.summary-card__arrow { margin-inline-start: auto; color: var(--color-text-muted); font-size: var(--text-sm); }
@container alert-summary (max-width: 56rem) {
  .summary-card { gap: var(--space-2); padding: var(--space-3); }
  .summary-card__arrow { display: none; }
}
@container alert-summary (max-width: 42rem) {
  .summary-card { grid-column: span 2; padding: var(--space-2-5) var(--space-3); }
  .summary-card__body { gap: var(--space-0-5); }
  .summary-card__icon { width: 2rem; height: 2rem; font-size: 1.125rem; }
  .summary-card__value { font-size: 1.125rem; }
}
@container alert-summary (max-width: 21rem) {
  .summary-card { gap: var(--space-1-5); padding-inline: var(--space-2); }
  .summary-card__icon { background: transparent; width: 1.25rem; }
  .summary-card__label { font-size: 0.6875rem; }
}
</style>

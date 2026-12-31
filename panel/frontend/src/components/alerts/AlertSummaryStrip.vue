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
      <span :class="metric.icon" aria-hidden="true"></span>
      <span>{{ metric.title }}</span>
      <strong>{{ metric.count ?? (metric.loading ? '…' : '—') }}</strong>
      <span v-if="metric.count != null && metric.total != null">/ {{ metric.total }}</span>
      <span v-if="metric.hint">{{ metric.hint }}</span>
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
    key: 'rules', event: 'select-rules', title: t('settings.alerts.summary.enabledRules'), icon: 'i-ph-sliders-horizontal',
    count: props.enabledRulesCount, total: props.totalRulesCount, loading: props.rulesLoading
  },
  {
    key: 'channels', event: 'select-channels', title: t('settings.alerts.summary.activeChannels'), icon: 'i-ph-paper-plane-tilt',
    count: props.enabledChannelsCount, total: props.totalChannelsCount, loading: props.channelsLoading
  }
])
</script>

<style scoped>
.alert-summary-strip {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-5);
  min-width: 0;
  container: alerts-summary / inline-size;
}
.summary-card {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2.25rem;
  min-width: 0;
  padding: 0;
  background: transparent;
  border: 0;
  color: var(--color-text-secondary);
  text-align: start;
  font: inherit;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.summary-card strong { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.summary-card > :first-child { flex-shrink: 0; margin-inline-end: var(--space-1); font-size: 1rem; }
.summary-card:nth-child(3) { margin-inline-start: auto; }
.summary-card--danger, .summary-card--danger strong { color: var(--color-danger-text); }
.summary-card[data-tone="warning"], .summary-card[data-tone="warning"] strong { color: var(--color-warning-text); }
.summary-card:hover, .summary-card[aria-pressed="true"] { color: var(--color-primary); text-decoration: underline; text-underline-offset: 5px; }
.summary-card:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
@container alerts-summary (max-width: 43rem) {
  .summary-card { flex: 1 0 calc(50% - var(--space-5)); min-height: 2.5rem; font-size: var(--text-xs); }
  .summary-card:nth-child(3) { margin-inline-start: 0; }
  .summary-card > :first-child { display: none; }
}
</style>

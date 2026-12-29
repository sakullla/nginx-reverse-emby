<template>
  <section
    class="alert-summary-strip"
    :aria-label="t('settings.alerts.pageTitle')"
    data-testid="alert-summary-strip"
  >
    <button
      type="button"
      class="summary-card"
      :class="{ 'summary-card--active': activeView === 'rules' }"
      data-testid="alert-summary-rules"
      @click="$emit('select-rules')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.enabledRules') }}</span>
        <span class="summary-card__icon summary-card__icon--primary" aria-hidden="true">
          <span class="i-ph-sliders-horizontal"></span>
        </span>
      </div>
      <div class="summary-card__value">{{ enabledRulesCount }}</div>
      <div class="summary-card__meta">
        {{ t('settings.alerts.summary.enabledRulesMeta', { total: totalRulesCount }) }}
      </div>
    </button>

    <button
      type="button"
      class="summary-card"
      :class="{ 'summary-card--danger': firingCount > 0 }"
      data-testid="alert-summary-firing"
      @click="$emit('select-firing')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.firingNow') }}</span>
        <span
          class="summary-card__icon"
          :class="firingCount > 0 ? 'summary-card__icon--danger' : 'summary-card__icon--success'"
          aria-hidden="true"
        >
          <span :class="firingCount > 0 ? 'i-ph-warning-circle-fill' : 'i-ph-check-circle'"></span>
        </span>
      </div>
      <div class="summary-card__value" :class="{ 'summary-card__value--danger': firingCount > 0 }">
        {{ firingCount }}
      </div>
      <div class="summary-card__meta">
        <span class="summary-dot" :class="firingCount > 0 ? 'summary-dot--danger' : 'summary-dot--success'" aria-hidden="true"></span>
        {{ firingCount > 0
          ? t('settings.alerts.summary.firingTargets', { count: firingCount })
          : t('settings.alerts.summary.allQuiet') }}
      </div>
    </button>

    <button
      type="button"
      class="summary-card"
      :class="{ 'summary-card--warning': failed24hCount > 0 }"
      data-testid="alert-summary-failed"
      @click="$emit('select-failed')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.failed24h') }}</span>
        <span
          class="summary-card__icon"
          :class="failed24hCount > 0 ? 'summary-card__icon--warning' : 'summary-card__icon--neutral'"
          aria-hidden="true"
        >
          <span class="i-ph-paper-plane-tilt"></span>
        </span>
      </div>
      <div class="summary-card__value" :class="{ 'summary-card__value--warning': failed24hCount > 0 }">
        {{ failed24hCount }}
      </div>
      <div class="summary-card__meta">
        {{ failed24hCount > 0
          ? t('settings.alerts.summary.failed24hMeta')
          : t('settings.alerts.summary.noFailures') }}
      </div>
    </button>

    <button
      type="button"
      class="summary-card"
      :class="{ 'summary-card--active': activeView === 'channels' }"
      data-testid="alert-summary-channels"
      @click="$emit('select-channels')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.activeChannels') }}</span>
        <span class="summary-card__icon summary-card__icon--neutral" aria-hidden="true">
          <span class="i-ph-broadcast"></span>
        </span>
      </div>
      <div class="summary-card__value">{{ enabledChannelsCount }}</div>
      <div class="summary-card__meta">
        {{ t('settings.alerts.summary.activeChannelsMeta', { total: totalChannelsCount }) }}
      </div>
    </button>
  </section>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({
  activeView: { type: String, default: 'rules' },
  enabledRulesCount: { type: Number, default: 0 },
  totalRulesCount: { type: Number, default: 0 },
  firingCount: { type: Number, default: 0 },
  failed24hCount: { type: Number, default: 0 },
  enabledChannelsCount: { type: Number, default: 0 },
  totalChannelsCount: { type: Number, default: 0 }
})

defineEmits(['select-rules', 'select-firing', 'select-failed', 'select-channels'])

const { t } = useI18n()
</script>

<style scoped>
/* One panel split by hairlines. Only a cell with a problem takes colour. */
.alert-summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  min-width: 0;
  overflow: hidden;
  background: var(--color-border-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
}

.summary-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-4);
  border: 0;
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.summary-card:hover { background: var(--color-bg-subtle); }

.summary-card:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -3px;
}

.summary-card--active { box-shadow: inset 0 -2px 0 var(--color-primary); }

.summary-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.summary-card__label {
  overflow: hidden;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.summary-card__icon {
  display: inline-flex;
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: 1.0625rem;
}

.summary-card__icon--warning { color: var(--color-warning-text); }
.summary-card__icon--danger { color: var(--color-danger-text); }

.summary-card__value {
  color: var(--color-text-primary);
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  letter-spacing: var(--tracking-tight);
  line-height: 1.15;
}

.summary-card__value--danger { color: var(--color-danger-text); }
.summary-card__value--warning { color: var(--color-warning-text); }

.summary-card__meta {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.summary-dot {
  flex-shrink: 0;
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: var(--radius-full);
}

.summary-dot--success { background: var(--color-success-solid); }
.summary-dot--danger { background: var(--color-danger-solid); }

@media (max-width: 860px) {
  .alert-summary-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 420px) {
  .summary-card { padding: var(--space-3); }
  .summary-card__value { font-size: var(--text-xl); }
}
</style>

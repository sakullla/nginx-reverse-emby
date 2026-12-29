<template>
  <section
    class="alert-summary-strip"
    :aria-label="t('settings.alerts.pageTitle')"
    data-testid="alert-summary-strip"
  >
    <button
      type="button"
      class="summary-card summary-card--rules"
      :class="{ 'summary-card--active': activeView === 'rules' }"
      data-testid="alert-summary-rules"
      @click="$emit('select-rules')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.enabledRules') }}</span>
        <span
          class="summary-card__dot"
          :class="enabledRulesCount > 0 ? 'summary-card__dot--primary' : 'summary-card__dot--neutral'"
          aria-hidden="true"
        ></span>
      </div>
      <div class="summary-card__value">{{ enabledRulesCount }}</div>
      <div class="summary-card__meta">
        {{ t('settings.alerts.summary.enabledRulesMeta', { total: totalRulesCount }) }}
      </div>
    </button>

    <button
      type="button"
      class="summary-card summary-card--firing"
      :class="{ 'summary-card--danger': firingCount > 0, 'summary-card--clear': firingCount === 0 }"
      data-testid="alert-summary-firing"
      @click="$emit('select-firing')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.firingNow') }}</span>
        <span
          class="summary-card__dot"
          :class="firingCount > 0 ? 'summary-card__dot--danger' : 'summary-card__dot--success'"
          aria-hidden="true"
        ></span>
      </div>
      <div class="summary-card__value" :class="{ 'summary-card__value--danger': firingCount > 0 }">
        {{ firingCount }}
      </div>
      <div class="summary-card__meta">
        {{ firingCount > 0
          ? t('settings.alerts.summary.firingTargets', { count: firingCount })
          : t('settings.alerts.summary.allQuiet') }}
      </div>
    </button>

    <button
      type="button"
      class="summary-card summary-card--failed"
      :class="{ 'summary-card--warning': failed24hCount > 0 }"
      data-testid="alert-summary-failed"
      @click="$emit('select-failed')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.failed24h') }}</span>
        <span
          class="summary-card__dot"
          :class="failed24hCount > 0 ? 'summary-card__dot--warning' : 'summary-card__dot--neutral'"
          aria-hidden="true"
        ></span>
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
      class="summary-card summary-card--channels"
      :class="{ 'summary-card--active': activeView === 'channels' }"
      data-testid="alert-summary-channels"
      @click="$emit('select-channels')"
    >
      <div class="summary-card__head">
        <span class="summary-card__label">{{ t('settings.alerts.summary.activeChannels') }}</span>
        <span
          class="summary-card__dot"
          :class="enabledChannelsCount > 0 ? 'summary-card__dot--success' : 'summary-card__dot--neutral'"
          aria-hidden="true"
        ></span>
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
/* Four clean precision telemetry KPI cards (zero pastel washes, top bars or glow shadows). */
.alert-summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3-5);
  min-width: 0;
}

.summary-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.summary-card--danger {
  border-color: var(--color-danger-border);
}

.summary-card--warning {
  border-color: var(--color-warning-border);
}

.summary-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.summary-card--danger:hover {
  border-color: var(--color-danger-solid);
}

.summary-card--warning:hover {
  border-color: var(--color-warning-solid);
}

.summary-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.summary-card--active {
  border-color: var(--color-primary);
  box-shadow:
    0 0 0 1px var(--color-primary-200),
    var(--shadow-surface);
}

.summary-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.summary-card__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.35;
}

.summary-card__dot {
  flex-shrink: 0;
  width: 7px;
  height: 7px;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.summary-card__dot--primary { background: var(--color-primary); }
.summary-card__dot--success { background: var(--color-success-solid); }
.summary-card__dot--warning { background: var(--color-warning-solid); }
.summary-card__dot--danger { background: var(--color-danger-solid); }
.summary-card__dot--neutral { background: var(--color-border-strong); }

.summary-card__value {
  margin-top: var(--space-0-5);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: 1.625rem;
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
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}

@media (max-width: 860px) {
  .alert-summary-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
  }
}

@media (max-width: 420px) {
  .summary-card { padding: var(--space-3) var(--space-3-5); }
  .summary-card__value { font-size: 1.375rem; }
}
</style>

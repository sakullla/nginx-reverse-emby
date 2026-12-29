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
.alert-summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.summary-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  padding: var(--space-3-5) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface), var(--surface-highlight);
  text-align: start;
  color: var(--color-text-primary);
  font: inherit;
  cursor: pointer;
  min-width: 0;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.summary-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover), var(--surface-highlight);
}

.summary-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.summary-card--danger {
  border-color: var(--color-danger-border);
}

.summary-card--warning {
  border-color: var(--color-warning-border);
}

.summary-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.summary-card__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.summary-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border-radius: var(--radius-md);
  font-size: 0.9375rem;
  flex-shrink: 0;
}

.summary-card__icon--primary {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.summary-card__icon--success {
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.summary-card__icon--warning {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

.summary-card__icon--danger {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.summary-card__icon--neutral {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.summary-card__value {
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  line-height: 1.15;
  letter-spacing: var(--tracking-tight);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.summary-card__value--danger {
  color: var(--color-danger-text);
}

.summary-card__value--warning {
  color: var(--color-warning-text);
}

.summary-card__meta {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.summary-dot {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}

.summary-dot--success {
  background: var(--color-success-solid);
}

.summary-dot--danger {
  background: var(--color-danger-solid);
}

@media (max-width: 860px) {
  .alert-summary-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 420px) {
  .summary-card {
    padding: var(--space-3);
  }
  .summary-card__value {
    font-size: var(--text-xl);
  }
}
</style>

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
        <span class="summary-card__icon summary-card__icon--primary" aria-hidden="true">
          <span class="i-ph-sliders-horizontal"></span>
        </span>
        <span class="summary-card__label">{{ t('settings.alerts.summary.enabledRules') }}</span>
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
        <span
          class="summary-card__icon"
          :class="firingCount > 0 ? 'summary-card__icon--danger' : 'summary-card__icon--success'"
          aria-hidden="true"
        >
          <span :class="firingCount > 0 ? 'i-ph-warning-circle-fill' : 'i-ph-check-circle'"></span>
        </span>
        <span class="summary-card__label">{{ t('settings.alerts.summary.firingNow') }}</span>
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
      class="summary-card summary-card--failed"
      :class="{ 'summary-card--warning': failed24hCount > 0 }"
      data-testid="alert-summary-failed"
      @click="$emit('select-failed')"
    >
      <div class="summary-card__head">
        <span
          class="summary-card__icon"
          :class="failed24hCount > 0 ? 'summary-card__icon--warning' : 'summary-card__icon--info'"
          aria-hidden="true"
        >
          <span class="i-ph-paper-plane-tilt"></span>
        </span>
        <span class="summary-card__label">{{ t('settings.alerts.summary.failed24h') }}</span>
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
        <span class="summary-card__icon summary-card__icon--channels" aria-hidden="true">
          <span class="i-ph-broadcast"></span>
        </span>
        <span class="summary-card__label">{{ t('settings.alerts.summary.activeChannels') }}</span>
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
/* Four independent KPI situational cards matching Dashboard HealthHero. */
.alert-summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-4);
  min-width: 0;
}

.summary-card {
  --card-accent: var(--color-chart-1);
  --card-accent-ink: var(--color-primary);
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-4) var(--space-4-5) var(--space-4-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    115% 75% at 100% 0%,
    color-mix(in srgb, var(--card-accent) 10%, transparent) 0%,
    transparent 68%
  );
  box-shadow: var(--shadow-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  overflow: hidden;
  transition:
    transform var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.summary-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 2px;
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--card-accent) 72%, transparent) 0%,
    color-mix(in srgb, var(--card-accent) 18%, transparent) 62%,
    transparent 100%
  );
  opacity: 0.72;
  pointer-events: none;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.summary-card--rules {
  --card-accent: var(--color-chart-1);
  --card-accent-ink: var(--color-primary);
}

.summary-card--firing.summary-card--clear {
  --card-accent: var(--color-success-solid);
  --card-accent-ink: var(--color-success-text);
}

.summary-card--danger {
  --card-accent: var(--color-danger-solid);
  --card-accent-ink: var(--color-danger-text);
  border-color: color-mix(in srgb, var(--color-danger-border) 78%, var(--color-border-default));
}

.summary-card--failed {
  --card-accent: var(--color-chart-2);
  --card-accent-ink: var(--color-info-text);
}

.summary-card--warning {
  --card-accent: var(--color-warning-solid);
  --card-accent-ink: var(--color-warning-text);
  border-color: color-mix(in srgb, var(--color-warning-border) 76%, var(--color-border-default));
}

.summary-card--channels {
  --card-accent: var(--color-chart-3);
  --card-accent-ink: var(--color-proto-tcp-text);
}

.summary-card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--card-accent) 44%, var(--color-border-strong));
  box-shadow: var(--shadow-surface-hover);
}

.summary-card:hover::before {
  opacity: 1;
}

.summary-card:active {
  transform: translateY(0);
}

.summary-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.summary-card--active {
  border-color: color-mix(in srgb, var(--card-accent) 52%, var(--color-border-strong));
  box-shadow:
    0 0 0 1px color-mix(in srgb, var(--card-accent) 22%, transparent),
    var(--shadow-surface);
}

.summary-card--active::before {
  opacity: 1;
}

.summary-card__head {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.summary-card__label {
  overflow: hidden;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.summary-card__icon {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  color: var(--card-accent-ink);
  background: color-mix(in srgb, var(--card-accent) 13%, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--card-accent) 26%, transparent);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.25),
    0 2px 8px -3px color-mix(in srgb, var(--card-accent) 30%, transparent);
  font-size: 1.0625rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.summary-card:hover .summary-card__icon {
  transform: scale(1.04);
}

.summary-card__icon--success {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
}

.summary-card__icon--warning {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
}

.summary-card__icon--danger {
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.summary-card__icon--info {
  color: var(--color-info-text);
  background: var(--color-info-soft);
  border-color: var(--color-info-border);
}

.summary-card__value {
  margin-top: var(--space-1);
  color: var(--color-text-primary);
  font-size: 1.75rem;
  font-weight: var(--font-bold);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.03em;
  line-height: 1.12;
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

.summary-dot--success {
  background: var(--color-success-solid);
  box-shadow: 0 0 0 3px var(--color-success-glow);
}

.summary-dot--danger {
  background: var(--color-danger-solid);
  box-shadow: 0 0 0 3px var(--color-danger-glow);
}

@media (max-width: 860px) {
  .alert-summary-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
  }
}

@media (max-width: 420px) {
  .summary-card { padding: var(--space-3-5); }
  .summary-card__icon { width: 1.75rem; height: 1.75rem; border-radius: var(--radius-md); font-size: 0.9375rem; }
  .summary-card__value { font-size: 1.4375rem; }
}
</style>

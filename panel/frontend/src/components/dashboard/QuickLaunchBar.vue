<template>
  <section class="quick-launch" data-testid="dashboard-quick-launch" :aria-label="t('overview.quickLaunch.ariaLabel')">
    <header class="quick-launch__header">
      <span class="quick-launch__header-icon" aria-hidden="true">
        <span class="i-ph-squares-four"></span>
      </span>
      <div class="quick-launch__header-copy">
        <h2>{{ t('overview.emptyServicesTitle') }}</h2>
        <p>{{ t('overview.emptyServicesDesc') }}</p>
      </div>
    </header>
    <div class="quick-launch__grid">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="item.to"
        class="quick-launch__card"
        :class="`quick-launch__card--${item.id}`"
        :data-testid="`dashboard-empty-add-${item.id}`"
      >
        <span class="quick-launch__icon-box" aria-hidden="true">
          <span class="quick-launch__icon" :class="item.icon"></span>
        </span>
        <span class="quick-launch__text">
          <strong>{{ t(`overview.quickLaunch.${item.id}Title`) }}</strong>
          <span class="quick-launch__hint">{{ t(`overview.quickLaunch.${item.id}Hint`) }}</span>
        </span>
        <span class="quick-launch__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
      </RouterLink>
    </div>
  </section>
</template>

<script setup>
// Publishing templates for a panel without services whose checklist was skipped.
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const items = [
  {
    id: 'media',
    icon: 'i-ph-film-strip',
    to: { path: '/services/new', query: { kind: 'web', template: 'webEmby' } }
  },
  {
    id: 'web',
    icon: 'i-ph-globe',
    to: { path: '/services/new', query: { kind: 'web' } }
  },
  {
    id: 'port',
    icon: 'i-ph-arrows-left-right',
    to: { path: '/services/new', query: { kind: 'port' } }
  },
  {
    id: 'game',
    icon: 'i-ph-game-controller',
    to: { path: '/services/new', query: { kind: 'port', template: 'portGameTcp' } }
  }
]
</script>

<style scoped>
.quick-launch {
  position: relative;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    72% 45% at 100% 0%,
    color-mix(in srgb, var(--color-chart-1) 9%, transparent) 0%,
    transparent 70%
  );
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
  box-sizing: border-box;
  container-type: inline-size;
}

.quick-launch__header {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
}

.quick-launch__header-icon {
  display: grid;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-primary-200);
  color: var(--color-primary);
  font-size: 1.125rem;
}

.quick-launch__header-copy {
  min-width: 0;
}

.quick-launch h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  line-height: 1.35;
}

.quick-launch p {
  margin: var(--space-1) 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.quick-launch__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.quick-launch__card {
  --card-accent: var(--color-chart-1);
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    90% 65% at 100% 0%,
    color-mix(in srgb, var(--card-accent) 10%, transparent) 0%,
    transparent 70%
  );
  border: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-primary);
  text-decoration: none;
  transition:
    transform var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.quick-launch__card--web { --card-accent: var(--color-chart-2); }
.quick-launch__card--port { --card-accent: var(--color-chart-3); }
.quick-launch__card--game { --card-accent: var(--color-chart-4); }

.quick-launch__card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--card-accent) 46%, var(--color-border-strong));
  box-shadow: var(--shadow-surface-hover);
}

.quick-launch__card:active {
  transform: translateY(0);
}

.quick-launch__card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.quick-launch__icon-box {
  display: grid;
  place-items: center;
  width: 2.375rem;
  height: 2.375rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  color: var(--card-accent);
  background: color-mix(in srgb, var(--card-accent) 13%, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--card-accent) 26%, transparent);
  box-shadow: 0 3px 10px -4px color-mix(in srgb, var(--card-accent) 38%, transparent);
}

.quick-launch__icon {
  font-size: 1.125rem;
}

.quick-launch__text {
  display: grid;
  gap: 2px;
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

.quick-launch__text strong {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  transition: color var(--duration-fast) var(--ease-default);
}

.quick-launch__card:hover .quick-launch__text strong {
  color: var(--color-primary);
}

.quick-launch__hint {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.quick-launch__arrow {
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  opacity: 0.4;
  transform: translate(-1px, 1px);
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.quick-launch__card:hover .quick-launch__arrow,
.quick-launch__card:focus-visible .quick-launch__arrow {
  opacity: 1;
  transform: translate(0, 0);
  color: var(--color-primary);
}

@container (max-width: 900px) {
  .quick-launch__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container (max-width: 500px) {
  .quick-launch__card {
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-3-5);
  }
  .quick-launch__arrow { display: none; }
}

@media (max-width: 640px) {
  .quick-launch {
    padding: var(--space-4);
  }
}
</style>

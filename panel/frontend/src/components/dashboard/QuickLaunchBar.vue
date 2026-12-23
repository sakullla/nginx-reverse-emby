<template>
  <section
    class="quick-launch"
    data-testid="dashboard-quick-launch"
    :aria-label="t('overview.quickLaunch.ariaLabel')"
  >
    <div class="quick-launch__header">
      <div class="quick-launch__label">
        <span class="quick-launch__label-icon i-ph-lightning" aria-hidden="true"></span>
        <span>{{ t('overview.quickLaunch.label') }}</span>
      </div>
      <RouterLink to="/services/new" class="quick-launch__more" data-testid="quick-launch-more">
        <span>{{ t('overview.quickLaunch.more') }}</span>
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </RouterLink>
    </div>

    <div class="quick-launch__grid">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="item.to"
        class="quick-launch__card"
        :class="{ 'quick-launch__card--featured': item.featured }"
        :data-testid="`quick-launch-${item.id}`"
      >
        <span class="quick-launch__icon" aria-hidden="true">
          <span :class="item.icon"></span>
        </span>
        <span class="quick-launch__text">
          <span class="quick-launch__title-row">
            <strong class="quick-launch__title">{{ t(`overview.quickLaunch.${item.id}Title`) }}</strong>
            <span v-if="item.featured" class="quick-launch__badge">{{ t('overview.quickLaunch.recommended') }}</span>
          </span>
          <span class="quick-launch__hint">{{ t(`overview.quickLaunch.${item.id}Hint`) }}</span>
        </span>
        <span class="quick-launch__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
      </RouterLink>
    </div>
  </section>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const items = [
  {
    id: 'media',
    icon: 'i-ph-film-strip',
    featured: true,
    to: { path: '/services/new', query: { kind: 'web', template: 'webEmby' } }
  },
  {
    id: 'web',
    icon: 'i-ph-globe',
    featured: false,
    to: { path: '/services/new', query: { kind: 'web' } }
  },
  {
    id: 'port',
    icon: 'i-ph-arrows-left-right',
    featured: false,
    to: { path: '/services/new', query: { kind: 'port' } }
  },
  {
    id: 'game',
    icon: 'i-ph-game-controller',
    featured: false,
    to: { path: '/services/new', query: { kind: 'port', template: 'portGameTcp' } }
  }
]
</script>

<style scoped>
.quick-launch {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  min-width: 0;
}

.quick-launch__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
}

.quick-launch__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
  text-transform: uppercase;
  color: var(--color-text-tertiary);
}

.quick-launch__label-icon {
  color: var(--color-primary);
  font-size: 0.9rem;
}

.quick-launch__more {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  text-decoration: none;
  border-radius: var(--radius-sm);
  padding: 2px var(--space-1-5);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.quick-launch__more:hover {
  background: var(--color-primary-50);
  text-decoration: none;
}

.quick-launch__more:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.quick-launch__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.quick-launch__card {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  text-decoration: none;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.quick-launch__card:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
  box-shadow: var(--shadow-xs);
  transform: translateY(-1px);
}

.quick-launch__card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.quick-launch__card--featured {
  border-color: color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  background: var(--color-primary-50);
}

.quick-launch__card--featured:hover {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 10%, var(--color-bg-surface));
}

.quick-launch__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-size: 1.05rem;
  flex-shrink: 0;
}

.quick-launch__text {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}

.quick-launch__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.quick-launch__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-launch__badge {
  display: inline-flex;
  align-items: center;
  padding: 0 var(--space-1-5);
  height: 1.125rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  white-space: nowrap;
  flex-shrink: 0;
}

.quick-launch__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-launch__arrow {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
  transition: transform var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.quick-launch__card:hover .quick-launch__arrow {
  color: var(--color-primary);
  transform: translate(1px, -1px);
}

@media (max-width: 1024px) {
  .quick-launch__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 540px) {
  .quick-launch {
    padding: var(--space-3);
  }

  .quick-launch__grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2);
  }
}
</style>

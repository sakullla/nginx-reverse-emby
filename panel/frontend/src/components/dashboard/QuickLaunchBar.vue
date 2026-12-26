<template>
  <section
    class="quick-launch"
    data-testid="dashboard-quick-launch"
    :aria-label="t('overview.quickLaunch.ariaLabel')"
  >
    <div class="quick-launch__header">
      <div class="quick-launch__label">
        <span class="quick-launch__label-icon i-ph-lightning" aria-hidden="true"></span>
        <h2>{{ t(firstService ? 'overview.emptyServicesTitle' : 'overview.quickLaunch.label') }}</h2>
      </div>
      <RouterLink to="/services/new" class="quick-launch__more" data-testid="quick-launch-more">
        <span>{{ t('overview.quickLaunch.more') }}</span>
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </RouterLink>
    </div>

    <p v-if="firstService" class="quick-launch__intro">{{ t('overview.emptyServicesDesc') }}</p>
    <div class="quick-launch__grid">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="item.to"
        class="quick-launch__card"
        :class="{ 'quick-launch__card--featured': item.featured }"
        :data-testid="firstService ? `dashboard-empty-add-${item.id}` : `quick-launch-${item.id}`"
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

defineProps({ firstService: { type: Boolean, default: false } })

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
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-4) var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  container-type: inline-size;
}

.quick-launch__header, .quick-launch__label, .quick-launch__more {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}
.quick-launch__header { justify-content: space-between; }
.quick-launch__label h2 { margin: 0; font-size: var(--text-lg); line-height: 1.3; }
.quick-launch__label-icon { color: var(--color-primary); font-size: 1.125rem; }
.quick-launch__more {
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-decoration: none;
  font-weight: var(--font-medium);
  min-height: var(--control-height-sm);
}
.quick-launch__more:hover { color: var(--color-primary); }
.quick-launch__intro { margin: 0 0 var(--space-1); color: var(--color-text-tertiary); }
.quick-launch__grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-2-5); }

.quick-launch__card {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  text-decoration: none;
  transition: background-color var(--duration-fast);
}

.quick-launch__card:hover { background: var(--color-primary-subtle); }
.quick-launch__icon { flex-shrink: 0; display: flex; color: var(--color-primary); font-size: 1.375rem; }
.quick-launch__text { min-width: 0; display: grid; gap: 2px; }
.quick-launch__title-row { display: flex; align-items: center; gap: var(--space-1-5); }
.quick-launch__title { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.quick-launch__hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.quick-launch__badge { color: var(--color-primary); font-size: var(--text-xs); font-weight: var(--font-medium); }
.quick-launch__arrow { margin-left: auto; flex-shrink: 0; font-size: 0.875rem; color: var(--color-text-tertiary); }
.quick-launch__card:hover :is(.quick-launch__arrow, .quick-launch__title) { color: var(--color-primary); }

@container (max-width: 1070px) { .quick-launch__badge { display: none; } }
@container (max-width: 900px) { .quick-launch__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@container (max-width: 500px) {
  .quick-launch__card { gap: var(--space-2); flex-direction: column; align-items: flex-start; }
  .quick-launch__arrow { display: none; }
}
@media (max-width: 640px) {
  .quick-launch { padding: var(--space-3-5); }
  .quick-launch__more { min-height: 2.5rem; }
}
</style>

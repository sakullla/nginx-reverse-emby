<template>
  <section class="quick-launch" data-testid="dashboard-quick-launch" :aria-label="t('overview.quickLaunch.ariaLabel')">
    <header class="quick-launch__header">
      <h2>{{ t('overview.emptyServicesTitle') }}</h2>
      <p>{{ t('overview.emptyServicesDesc') }}</p>
    </header>
    <div class="quick-launch__grid">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="item.to"
        class="quick-launch__card"
        :data-testid="`dashboard-empty-add-${item.id}`"
      >
        <span class="quick-launch__icon" :class="item.icon" aria-hidden="true"></span>
        <span class="quick-launch__text">
          <strong>{{ t(`overview.quickLaunch.${item.id}Title`) }}</strong>
          <span class="quick-launch__hint">{{ t(`overview.quickLaunch.${item.id}Hint`) }}</span>
        </span>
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
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  container-type: inline-size;
}

.quick-launch h2 { margin: 0; font-size: var(--text-lg); font-weight: var(--font-semibold); line-height: 1.35; }
.quick-launch p { margin: var(--space-1) 0 0; color: var(--color-text-tertiary); font-size: var(--text-sm); }
.quick-launch__grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-3); }

.quick-launch__card {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-tile);
  color: var(--color-text-primary);
  text-decoration: none;
  transition: box-shadow var(--duration-fast) var(--ease-default);
}
.quick-launch__card:hover { box-shadow: var(--shadow-tile-hover); }
.quick-launch__card:focus-visible { outline: none; box-shadow: var(--shadow-focus); }

.quick-launch__icon { flex-shrink: 0; color: var(--color-primary); font-size: 1.25rem; }
.quick-launch__text { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
.quick-launch__text strong { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.quick-launch__hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }

@container (max-width: 900px) {
  .quick-launch__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 500px) {
  .quick-launch__card { flex-direction: column; gap: var(--space-2); padding: var(--space-3); }
}
</style>

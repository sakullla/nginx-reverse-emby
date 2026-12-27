<template>
  <section
    class="quick-launch"
    :class="{ 'quick-launch--compact': !firstService }"
    data-testid="dashboard-quick-launch"
    :aria-label="t('overview.quickLaunch.ariaLabel')"
  >
    <div class="quick-launch__header">
      <div class="quick-launch__label">
        <span v-if="firstService" class="quick-launch__label-icon i-ph-lightning" aria-hidden="true"></span>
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
        :class="{ 'quick-launch__card--featured': item.featured && firstService }"
        :data-testid="firstService ? `dashboard-empty-add-${item.id}` : `quick-launch-${item.id}`"
      >
        <span class="quick-launch__icon" aria-hidden="true">
          <span :class="item.icon"></span>
        </span>
        <span class="quick-launch__text">
          <span class="quick-launch__title-row">
            <strong class="quick-launch__title">{{ t(`overview.quickLaunch.${item.id}Title`) }}</strong>
            <span v-if="item.featured && firstService" class="quick-launch__badge">{{ t('overview.quickLaunch.recommended') }}</span>
          </span>
          <span v-if="firstService" class="quick-launch__hint">{{ t(`overview.quickLaunch.${item.id}Hint`) }}</span>
        </span>
        <span v-if="firstService" class="quick-launch__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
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
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  container-type: inline-size;
}

.quick-launch--compact {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-4);
}

.quick-launch__header, .quick-launch__label, .quick-launch__more {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}
.quick-launch__header { justify-content: space-between; }
.quick-launch--compact .quick-launch__header {
  display: contents;
}
.quick-launch__label h2 { margin: 0; font-size: var(--text-base); font-weight: var(--font-semibold); line-height: 1.3; }
.quick-launch--compact .quick-launch__label {
  flex-shrink: 0;
}
.quick-launch--compact .quick-launch__label h2 {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}
.quick-launch__label-icon { color: var(--color-primary); font-size: 1.125rem; }
.quick-launch__more {
  gap: var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-decoration: none;
  font-weight: var(--font-medium);
  min-height: var(--control-height-sm);
  white-space: nowrap;
  flex-shrink: 0;
  transition: color var(--duration-fast) var(--ease-default);
}
.quick-launch--compact .quick-launch__more {
  order: 2;
  margin-left: auto;
}
.quick-launch__more:hover { color: var(--color-primary); }
.quick-launch__intro { margin: 0; color: var(--color-text-tertiary); font-size: var(--text-sm); }
.quick-launch__grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-2-5); }

.quick-launch--compact .quick-launch__grid {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  order: 1;
}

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
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.quick-launch--compact .quick-launch__card {
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
}

.quick-launch__card:hover { background: var(--color-bg-hover); }
.quick-launch--compact .quick-launch__card:hover {
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}
.quick-launch__icon { flex-shrink: 0; display: flex; color: var(--color-primary); font-size: 1.25rem; }
.quick-launch--compact .quick-launch__icon {
  color: var(--color-text-muted);
  font-size: 0.9375rem;
}
.quick-launch--compact .quick-launch__card:hover .quick-launch__icon {
  color: var(--color-primary);
}
.quick-launch__text { min-width: 0; display: grid; gap: 2px; }
.quick-launch__title-row { display: flex; align-items: center; gap: var(--space-1-5); }
.quick-launch__title { font-size: var(--text-sm); font-weight: var(--font-semibold); }
.quick-launch--compact .quick-launch__title {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
}
.quick-launch__hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.quick-launch__badge { color: var(--color-primary); font-size: var(--text-xs); font-weight: var(--font-medium); }
.quick-launch__arrow { margin-left: auto; flex-shrink: 0; font-size: 0.875rem; color: var(--color-text-muted); }
.quick-launch__card:hover :is(.quick-launch__arrow, .quick-launch__title) { color: var(--color-primary); }

@container (max-width: 1070px) { .quick-launch__badge { display: none; } }
@container (max-width: 900px) {
  .quick-launch:not(.quick-launch--compact) .quick-launch__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 680px) {
  .quick-launch--compact {
    flex-wrap: wrap;
    row-gap: var(--space-2);
  }
  .quick-launch--compact .quick-launch__grid {
    order: 3;
    width: 100%;
  }
}
@container (max-width: 500px) {
  .quick-launch:not(.quick-launch--compact) .quick-launch__card { gap: var(--space-2); flex-direction: column; align-items: flex-start; }
  .quick-launch:not(.quick-launch--compact) .quick-launch__arrow { display: none; }
}
@media (max-width: 640px) {
  .quick-launch { padding: var(--space-3-5); }
  .quick-launch--compact { padding: var(--space-3) var(--space-3-5); }
  .quick-launch__more { min-height: 2.25rem; }
}
</style>

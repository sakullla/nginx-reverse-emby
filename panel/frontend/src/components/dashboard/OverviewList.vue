<template>
  <section class="overview-list" :aria-labelledby="headingId">
    <header class="overview-list__header">
      <div class="overview-list__heading">
        <span class="overview-list__icon" :class="icon" aria-hidden="true"></span>
        <h2 :id="headingId">{{ title }}</h2>
        <slot name="meta" />
      </div>
      <BaseSegmented
        v-if="sortable"
        v-model="order"
        size="sm"
        class="overview-list__order"
        :aria-label="t('overview.snapshot.order', { title })"
        :options="orderOptions"
      />
      <RouterLink :to="to" class="overview-list__all" :data-testid="linkTestId">
        {{ linkLabel }}
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </RouterLink>
    </header>
    <slot />
  </section>
</template>

<script setup>
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'
import BaseSegmented from '../base/BaseSegmented.vue'
import { useI18n } from '../../i18n'

defineProps({
  title: { type: String, required: true },
  icon: { type: String, required: true },
  to: { type: String, required: true },
  linkLabel: { type: String, required: true },
  linkTestId: { type: String, required: true },
  sortable: { type: Boolean, default: false }
})

const order = defineModel({ type: String, default: 'priority' })
const { t } = useI18n()
const headingId = `overview-list-${useId()}`
const orderOptions = computed(() => [
  { value: 'priority', label: t('overview.snapshot.priority') },
  { value: 'traffic', label: t('overview.snapshot.traffic') }
])
</script>

<style>
.overview-list {
  --overview-gutter: var(--space-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-4) var(--overview-gutter) var(--space-2);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
  container-type: inline-size;
}

.overview-list__header,
.overview-list__heading,
.overview-list__all {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.overview-list__header {
  flex-wrap: wrap;
  column-gap: var(--space-3);
  min-height: var(--control-height-sm);
}

.overview-list__heading {
  flex-wrap: wrap;
  margin-inline-end: auto;
  min-width: 0;
}

.overview-list__icon {
  width: 1.25rem;
  height: 1.25rem;
  flex-shrink: 0;
  color: var(--color-text-tertiary);
}

.overview-list__heading h2 {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
}

.overview-list__all {
  flex-shrink: 0;
  gap: var(--space-1);
  min-height: var(--control-height-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  border-radius: var(--radius-sm);
}

.overview-list__all:hover { color: var(--color-primary); }

.overview-list__items {
  display: grid;
  grid-auto-rows: minmax(2.875rem, auto);
  flex: 1;
  align-content: start;
  margin: 0 calc(-1 * var(--overview-gutter));
  padding: 0;
  list-style: none;
}

.overview-list__items:has(> :nth-child(5)) { align-content: stretch; }

.overview-list__items > li {
  display: flex;
  min-width: 0;
  border-top: 1px solid var(--color-border-subtle);
}

.overview-list__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  width: 100%;
  padding: var(--space-1-5) var(--overview-gutter);
  box-sizing: border-box;
  color: var(--color-text-primary);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.overview-list__row:is(:hover, :focus-within) { background: var(--color-bg-hover); }
.overview-list__row:focus-visible { outline-offset: -3px; }

.overview-list__glyph {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
}

.overview-list__glyph > span { width: 1.125rem; height: 1.125rem; }

.overview-list__value {
  display: grid;
  justify-items: end;
  flex-shrink: 0;
  gap: var(--space-1);
  min-width: 4.5rem;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.overview-list__bar {
  width: 4.5rem;
  height: 4px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.overview-list__bar-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--color-chart-1);
  transition: width var(--duration-normal) var(--ease-default);
}

.overview-list__bar-fill--success { background: var(--color-health-good); }
.overview-list__bar-fill--warning { background: var(--color-warning-solid); }
.overview-list__bar-fill--danger { background: var(--color-danger-solid); }

.overview-list__chevron {
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
}

.overview-list__row:hover .overview-list__chevron { color: var(--color-primary); }

@container (max-width: 470px) {
  .overview-list__header { column-gap: var(--space-2); }
  .overview-list__heading { gap: var(--space-1-5); }
  .overview-list__heading .overview-list__icon { display: none; }
  .overview-list__row { gap: var(--space-2); }
  .overview-list__value { min-width: 3rem; font-size: var(--text-xs); }
  .overview-list__bar { width: 3.25rem; }
}

@container (max-width: 382px) {
  .overview-list__order {
    order: 1;
    flex: 1 0 100%;
  }

  .overview-list__order .base-segmented__item {
    flex: 1;
    min-height: 1.875rem;
  }

  .overview-list__chevron { display: none; }
  .overview-list__heading .overview-list__icon { display: block; }
}

@container (max-width: 314px) {
  .overview-list__heading .overview-list__icon,
  .overview-list__glyph { display: none; }
  .overview-list__heading h2 { font-size: var(--text-base); }
}

@media (max-width: 640px) {
  .overview-list { --overview-gutter: var(--space-3-5); padding-top: var(--space-3); }
}
</style>

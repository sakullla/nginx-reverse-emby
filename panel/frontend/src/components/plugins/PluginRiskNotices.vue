<script setup>
import { computed } from 'vue'
import { pluginRiskNotices } from '../../api/pluginSecurity'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  packageDetail: { type: Object, default: () => ({}) },
  source: { type: Object, default: () => ({}) }
})
const notices = computed(() => pluginRiskNotices(props.packageDetail, props.source))
</script>

<template>
  <aside class="plugin-risks" :aria-label="t('plugins.riskNotices.aria')">
    <header class="plugin-risks__head">
      <span class="plugin-risks__icon" aria-hidden="true">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
          <line x1="12" y1="9" x2="12" y2="13" />
          <line x1="12" y1="17" x2="12.01" y2="17" />
        </svg>
      </span>
      <div>
        <strong>{{ t('plugins.riskNotices.title') }}</strong>
        <p>{{ t('plugins.riskNotices.subtitle') }}</p>
      </div>
    </header>
    <ul>
      <li v-for="notice in notices" :key="notice">{{ notice }}</li>
    </ul>
  </aside>
</template>

<style scoped>
.plugin-risks {
  min-width: 0;
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  border: 1px solid color-mix(in srgb, var(--color-warning) 32%, var(--color-border-default));
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-warning) 7%, var(--color-bg-surface));
}

.plugin-risks__head {
  display: flex;
  align-items: flex-start;
  gap: 0.7rem;
}

.plugin-risks__icon {
  display: grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: color-mix(in srgb, var(--color-warning) 16%, var(--color-bg-subtle));
  color: var(--color-warning);
}

.plugin-risks strong {
  display: block;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.plugin-risks p {
  margin: 0.15rem 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.plugin-risks ul {
  display: grid;
  gap: var(--space-2);
  margin: var(--space-3) 0 0;
  padding: 0;
  list-style: none;
}

.plugin-risks li {
  position: relative;
  padding: 0.45rem 0.65rem 0.45rem 1.35rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.plugin-risks li::before {
  content: '';
  position: absolute;
  left: 0.55rem;
  top: 0.85rem;
  width: 0.35rem;
  height: 0.35rem;
  border-radius: var(--radius-full);
  background: var(--color-warning);
}
</style>

<template>
  <section ref="panel" class="attention-list" data-testid="attention-list" tabindex="-1" :aria-label="t('overview.attentionList.ariaLabel')">
    <header class="attention-list__header">
      <h2>{{ t('overview.attentionList.title') }}</h2>
      <div v-if="levels.length > 1" class="attention-list__filters" role="group" :aria-label="t('overview.attentionList.ariaLabel')">
        <button
          v-for="level in ['all', ...levels]"
          :key="level"
          type="button"
          :aria-pressed="activeLevel === level"
          :data-testid="`attention-filter-${level}`"
          @click="selectLevel(level)"
        >
          {{ t(level === 'all' ? 'overview.attentionList.all' : `overview.attentionList.severity.${level}`) }}
        </button>
      </div>
    </header>
    <ul v-if="visibleItems.length" :id="listId" class="attention-list__rows" :aria-label="t('overview.attentionList.ariaLabel')">
      <li
        v-for="item in visibleItems"
        :key="item.key"
        class="attention-row"
        :class="`attention-row--${item.severity}`"
        :data-testid="`attention-${item.key}`"
        :data-severity="item.severity"
      >
        <span class="attention-row__icon" aria-hidden="true">
          <span :class="ICONS[item.key] || 'i-ph-warning'"></span>
        </span>
        <span class="attention-row__text">
          <span class="visually-hidden">{{ t('overview.attentionList.severityPrefix', { label: t(`overview.attentionList.severity.${item.severity}`) }) }}</span>
          <strong class="attention-row__title tabular-nums">{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</strong>
          <span class="attention-row__impact tabular-nums">{{ impactText(item) }}</span>
        </span>
        <BaseButton
          :to="item.to"
          variant="ghost"
          size="sm"
          class="attention-row__action"
          :aria-label="actionLabel(item)"
          :title="actionLabel(item)"
          :data-testid="`attention-action-${item.key}`"
        >
          <span class="visually-hidden">{{ t(`overview.attentionList.items.${item.key}.action`) }}</span>
          <span class="i-ph-caret-right attention-row__arrow" aria-hidden="true"></span>
        </BaseButton>
      </li>
    </ul>
    <button
      v-if="compact && filteredItems.length > LIMIT"
      type="button"
      class="attention-list__more"
      :aria-controls="listId"
      :aria-expanded="expanded"
      data-testid="attention-toggle"
      @click="expanded = !expanded"
    >
      {{ expanded ? t('overview.attentionList.collapse') : t('overview.attentionList.more', { count: filteredItems.length - LIMIT }) }}
      <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>

    <div v-if="error" class="attention-row attention-row--error" data-testid="attention-error" role="alert">
      <span class="attention-row__icon" aria-hidden="true">
        <span class="i-ph-cloud-slash"></span>
      </span>
      <span class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__impact">{{ t('overview.attentionList.errorHint') }}</span>
      </span>
      <BaseButton
        variant="secondary"
        size="sm"
        class="attention-row__retry"
        data-testid="attention-retry"
        :loading="retrying"
        @click="emit('retry')"
      >
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div
      v-else-if="loading && !items.length"
      class="attention-list__loading"
      role="status"
      :aria-label="t('overview.attentionList.loading')"
      data-testid="attention-loading"
    >
      <span class="attention-list__shimmer"></span>
      <span class="attention-list__shimmer attention-list__shimmer--short"></span>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

const props = defineProps({
  // Rows from buildAttentionItems(): already sorted by severity.
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()
const listId = useId()
const panel = ref(null)
const compact = useMediaQuery('(max-width: 640px)')
const LIMIT = 3
const activeLevel = ref('all')
const expanded = ref(false)
const levels = computed(() => [...new Set(props.items.map(item => item.severity))])
const filteredItems = computed(() => activeLevel.value === 'all'
  ? props.items
  : props.items.filter(item => item.severity === activeLevel.value))
const visibleItems = computed(() => compact.value && !expanded.value
  ? filteredItems.value.slice(0, LIMIT)
  : filteredItems.value)

function selectLevel(level) {
  activeLevel.value = level
  expanded.value = false
}

watch(levels, (next) => {
  if (activeLevel.value !== 'all' && (next.length < 2 || !next.includes(activeLevel.value))) selectLevel('all')
})

async function reviewAll() {
  selectLevel('all')
  expanded.value = true
  await nextTick()
  panel.value?.focus({ preventScroll: true })
  panel.value?.scrollIntoView?.({ block: 'nearest' })
}

defineExpose({ reviewAll })

const ICONS = {
  offline: 'i-ph-wifi-slash',
  blocked: 'i-ph-prohibit',
  sync: 'i-ph-arrows-clockwise',
  services: 'i-ph-warning-circle',
  upgrade: 'i-ph-arrow-circle-up',
  certs: 'i-ph-clock-countdown'
}

function impactText(item) {
  if (item.affected > 0) return t('overview.attentionList.affects', { count: item.affected })
  return t(`overview.attentionList.items.${item.key}.hint`)
}

function actionLabel(item) {
  const key = `overview.attentionList.items.${item.key}`
  return [t(`${key}.title`, { count: item.count }), t(`${key}.action`)].join(' · ')
}
</script>

<style scoped>
.attention-list {
  min-width: 0;
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  padding: var(--space-4) var(--space-4) var(--space-3);
  box-shadow: var(--shadow-surface);
  container-type: inline-size;
  scroll-margin-block: var(--space-3);
}

.attention-list__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-height: 2rem;
  margin: 0 var(--space-1-5) var(--space-2);
}

.attention-list__header h2 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.attention-list__filters {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.attention-list__filters button {
  min-height: 1.625rem;
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  font-weight: var(--font-medium);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  background: transparent;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.attention-list__filters button:hover { color: var(--color-text-primary); }
.attention-list__filters [aria-pressed=true] {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  box-shadow: 0 0 0 1px var(--color-segment-active-border, var(--color-border-subtle));
}

.attention-list__rows { margin: 0; padding: 0; list-style: none; }
.attention-row {
  --row-tone: var(--color-info);
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  box-sizing: border-box;
  min-height: 3.5rem;
  padding: var(--space-2-5) var(--space-1-5);
  border-radius: var(--radius-md);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.attention-row--danger,
.attention-row--error { --row-tone: var(--color-danger-text); }
.attention-row--warning { --row-tone: var(--color-warning-text); }
.attention-row:hover:not(.attention-row--error) { background: var(--color-bg-subtle); }

.attention-row__icon {
  flex-shrink: 0;
  display: grid;
  place-items: center;
  width: 1.25rem;
  height: 1.5rem;
  color: var(--row-tone);
  font-size: 1.125rem;
}

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 2px;
  overflow-wrap: anywhere;
}

.attention-row__title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.attention-row__impact {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.attention-row .attention-row__action {
  position: static;
  flex-shrink: 0;
  width: 1.25rem;
  min-width: 0;
  padding: 0;
  color: var(--color-text-muted);
  background: none;
  transform: none;
}

.attention-row__arrow { font-size: 0.9375rem; }
.attention-row:hover .attention-row__action { color: var(--color-primary); }
.attention-row__action::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--radius-md);
}
.attention-row .attention-row__action:focus-visible { box-shadow: none; outline: none; }
.attention-row .attention-row__action:focus-visible::after { box-shadow: var(--shadow-focus); }

.attention-list__more {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: 2.625rem;
  border: 0;
  border-top: 1px solid var(--color-border-subtle);
  background: transparent;
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.attention-list__loading { display: grid; gap: var(--space-3); padding: var(--space-2); }
.attention-list__shimmer { height: 2.875rem; border-radius: var(--radius-md); background: var(--color-bg-subtle); }
.attention-list__shimmer--short { width: 75%; }

@container (min-width: 560px) {
  .attention-list__rows { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: var(--space-3); }
}
@media (max-width: 640px), (pointer: coarse) {
  .attention-list__filters button { min-height: 2rem; padding-inline: var(--space-2-5); }
  .attention-row__title { font-size: var(--text-base); }
}
@media (max-width: 360px) {
  .attention-list { padding-inline: var(--space-2); }
  .attention-list__filters button { padding-inline: var(--space-2); }
}
</style>

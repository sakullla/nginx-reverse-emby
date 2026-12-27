<template>
  <button
    type="button"
    class="traffic-table-toggle"
    :aria-label="t('overview.traffic.table')"
    :aria-pressed="showTable"
    :title="t(showTable ? 'overview.traffic.chart' : 'overview.traffic.table')"
    @click="showTable = !showTable"
  >
    <span :class="showTable ? 'i-ph-chart-line' : 'i-ph-table'" aria-hidden="true" />
  </button>
</template>

<script setup>
import { useI18n } from '../../i18n'

const { t } = useI18n()
const showTable = defineModel({ type: Boolean, default: false })
</script>

<style scoped>
.traffic-table-toggle {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: var(--control-height-sm);
  height: var(--control-height-sm);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}
.traffic-table-toggle:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
}
.traffic-table-toggle[aria-pressed=true] {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border-color: transparent;
}

@media (max-width: 640px), (pointer: coarse) {
  .traffic-table-toggle { width: 2.5rem; height: 2.5rem; }
}
</style>

<template>
  <div class="resource-list" :class="{ 'resource-list--flush': flush }">
    <div v-if="$slots.header" class="resource-list__header">
      <slot name="header" />
    </div>
    <ul class="resource-list__rows" role="list" :aria-label="ariaLabel || undefined">
      <slot />
    </ul>
    <div v-if="$slots.footer" class="resource-list__footer">
      <slot name="footer" />
    </div>
  </div>
</template>

<script setup>
// Container for compact ResourceRow items. Renders as a refined layered surface
// card on the page canvas; flattens cleanly when `flush` is set or when placed
// inside a SectionCard or modal/drawer overlay so no nested boxes appear.
defineProps({
  ariaLabel: { type: String, default: '' },
  flush: { type: Boolean, default: false },
})
</script>

<style scoped>
.resource-list {
  --resource-row-px: var(--space-4);
  min-width: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.resource-list__header {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 2.375rem;
  padding: 0 var(--resource-row-px);
  border-bottom: 1px solid var(--color-border-default);
  border-radius: calc(var(--radius-xl) - 1px) calc(var(--radius-xl) - 1px) 0 0;
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.resource-list__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}

.resource-list__rows > :deep(.resource-row + .resource-row) {
  border-top: 1px solid var(--color-border-subtle);
}

/* Lists that hide their column header on narrow screens set
   --resource-list-top-radius on the rows so the first row still follows the panel. */
.resource-list:not(.resource-list--flush) > .resource-list__rows > :deep(.resource-row:first-child) {
  border-top-left-radius: var(--resource-list-top-radius, 0);
  border-top-right-radius: var(--resource-list-top-radius, 0);
}

.resource-list:not(.resource-list--flush) > .resource-list__rows:first-child > :deep(.resource-row:first-child) {
  border-top-left-radius: calc(var(--radius-xl) - 1px);
  border-top-right-radius: calc(var(--radius-xl) - 1px);
}

.resource-list:not(.resource-list--flush) > .resource-list__rows:last-child > :deep(.resource-row:last-child) {
  border-bottom-left-radius: calc(var(--radius-xl) - 1px);
  border-bottom-right-radius: calc(var(--radius-xl) - 1px);
}

.resource-list__footer {
  padding: var(--space-2-5) var(--resource-row-px);
  border-top: 1px solid var(--color-border-subtle);
}

/* Explicit flush mode. */
.resource-list--flush {
  --resource-row-px: 0px;
  background: transparent;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

.resource-list--flush .resource-list__header {
  background: transparent;
  border-bottom-color: var(--color-border-subtle);
  border-radius: 0;
}

@media (max-width: 640px) {
  .resource-list {
    --resource-row-px: var(--space-3-5);
  }
}
</style>

<style>
/* Flatten ResourceList inside SectionCard and modal/drawer overlays. */
:is(.section-block, [role="dialog"], [role="alertdialog"], .modal, .drawer) .resource-list.resource-list {
  --resource-row-px: 0px;
  background: transparent;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

:is(.section-block, [role="dialog"], [role="alertdialog"], .modal, .drawer) .resource-list .resource-list__header {
  background: transparent;
  border-bottom-color: var(--color-border-subtle);
  border-radius: 0;
}
</style>

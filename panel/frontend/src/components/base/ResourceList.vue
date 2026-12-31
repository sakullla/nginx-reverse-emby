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
// Standalone lists own their edge dividers. Embedded lists inherit the parent spacing.
defineProps({
  ariaLabel: { type: String, default: '' },
  flush: { type: Boolean, default: false },
})
</script>

<style scoped>
.resource-list {
  --resource-row-px: var(--space-3);
  min-width: 0;
  background: var(--color-bg-surface);
  border-block: 1px solid var(--color-border-default);
  box-sizing: border-box;
}

.resource-list__header {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 2.5rem;
  padding: 0 var(--resource-row-px);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-size: var(--text-sm);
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
  .resource-list:not(.resource-list--flush) {
    --resource-row-px: var(--space-1);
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

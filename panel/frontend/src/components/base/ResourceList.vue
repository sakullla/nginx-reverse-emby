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
// Container for compact ResourceRow items. It has no frame and no side
// padding: rows line up with the page title and are split by hairlines.
defineProps({
  ariaLabel: { type: String, default: '' },
  // Kept for older call sites; every list is flush now.
  flush: { type: Boolean, default: false },
})
</script>

<style scoped>
.resource-list {
  min-width: 0;
}

.resource-list__header {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 2.375rem;
  padding: 0;
  border-bottom: 1px solid var(--color-border-subtle);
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

.resource-list__footer {
  padding: var(--space-2-5) 0;
  border-top: 1px solid var(--color-border-subtle);
}
</style>

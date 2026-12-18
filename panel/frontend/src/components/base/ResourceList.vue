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
// Single-level container for compact ResourceRow items: one soft surface,
// rows separated by hairlines instead of individual bordered cards.
defineProps({
  ariaLabel: { type: String, default: '' },
  // Drop the surface (e.g. inside a SectionCard or drawer).
  flush: { type: Boolean, default: false },
})
</script>

<style scoped>
.resource-list {
  min-width: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
}

.resource-list--flush {
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

/* Single-level rule: inside a SectionCard the list drops its own surface
   and keeps hairlines between rows only. */
:global(.section-block) .resource-list {
  border-radius: var(--radius-lg);
  background: transparent;
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
}

.resource-list__header {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-height: 2.5rem;
  padding: 0 var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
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
  padding: var(--space-2-5) var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}
</style>
